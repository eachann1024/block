package wasmrt

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/experimental"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
	"github.com/tetratelabs/wazero/sys"
)

const (
	// MemoryLimitPages caps each Wasm instance at 49152 * 64 KiB = 3 GiB,
	// avoiding wazero's 4 GiB uint32 Size() wraparound while keeping linear memory off-heap.
	MemoryLimitPages uint32 = 49152
	// qjsStackSizeKiB must remain at 1024 KiB (never 0 or >=2048) to stay safely
	// inside qjs-wasi.wasm's ~2 MiB C stack guard.
	qjsStackSizeKiB = "1024"
)

type StartOptions struct {
	Env    map[string]string
	Stderr io.Writer
}

type Engine struct {
	cacheDir string
	cache    wazero.CompilationCache

	warmupMu   sync.Mutex
	warmedUp   bool
	warmupErr  error

	rtMu      sync.Mutex
	rt        wazero.Runtime
	wasiReady bool
	compiled  wazero.CompiledModule
	qjsBytes  []byte

	closedOnce sync.Once
	closeErr   error
}

type Session struct {
	stdinW   *memPipeWriter
	stdinR   *memPipeReader
	stdoutR  *memPipeReader
	stdoutW  *memPipeWriter
	cancel   context.CancelFunc
	done     chan struct{}
	memAlloc *sessionMemoryAllocator

	errMu   sync.Mutex
	waitErr error
}

func NewEngine(cacheDir string) (*Engine, error) {
	var cache wazero.CompilationCache
	if dir := strings.TrimSpace(cacheDir); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err == nil {
			if dirCache, err := wazero.NewCompilationCacheWithDir(dir); err == nil {
				cache = dirCache
			}
		}
	}
	if cache == nil {
		cache = wazero.NewCompilationCache()
	}
	return &Engine{
		cacheDir: cacheDir,
		cache:    cache,
	}, nil
}

func (e *Engine) runtimeConfig() wazero.RuntimeConfig {
	return wazero.NewRuntimeConfig().
		WithMemoryLimitPages(MemoryLimitPages).
		WithCloseOnContextDone(true).
		WithDebugInfoEnabled(false).
		WithCompilationCache(e.cache)
}

// qjsWasm returns the embedded QJS binary, loading it only once per engine so
// sessions start without re-reading and re-validating the blob.
func (e *Engine) qjsWasm() ([]byte, error) {
	e.rtMu.Lock()
	defer e.rtMu.Unlock()
	if e.qjsBytes == nil {
		raw, err := LoadQJSWasm()
		if err != nil {
			return nil, err
		}
		e.qjsBytes = raw
	}
	return e.qjsBytes, nil
}

// sharedRuntime returns the engine-wide runtime, instantiated with WASI on first use.
func (e *Engine) sharedRuntime(ctx context.Context) (wazero.Runtime, error) {
	e.rtMu.Lock()
	defer e.rtMu.Unlock()
	if e.rt == nil {
		e.rt = wazero.NewRuntimeWithConfig(context.Background(), e.runtimeConfig())
	}
	if !e.wasiReady {
		if _, err := wasi_snapshot_preview1.Instantiate(ctx, e.rt); err != nil {
			return nil, fmt.Errorf("instantiate wasi: %w", err)
		}
		e.wasiReady = true
	}
	return e.rt, nil
}

// compileShared compiles the QJS module once and reuses it across sessions.
func (e *Engine) compileShared(ctx context.Context, wasmBytes []byte) (wazero.CompiledModule, error) {
	rt, err := e.sharedRuntime(ctx)
	if err != nil {
		return nil, err
	}
	e.rtMu.Lock()
	defer e.rtMu.Unlock()
	if e.compiled != nil {
		return e.compiled, nil
	}
	compiled, err := rt.CompileModule(context.Background(), wasmBytes)
	if err != nil {
		return nil, fmt.Errorf("compile wasm module: %w", err)
	}
	e.compiled = compiled
	return compiled, nil
}

func (e *Engine) Warmup(ctx context.Context) error {
	e.warmupMu.Lock()
	defer e.warmupMu.Unlock()
	if e.warmedUp {
		return e.warmupErr
	}
	wasmBytes, err := e.qjsWasm()
	if err != nil {
		e.warmupErr = err
		return err
	}
	r := wazero.NewRuntimeWithConfig(ctx, e.runtimeConfig())
	compiled, err := r.CompileModule(ctx, wasmBytes)
	if err == nil {
		_ = compiled.Close(ctx)
	}
	_ = r.Close(context.Background())
	if err == nil {
		// Keep a compiled module on the shared runtime so restarts skip compilation.
		_, err = e.compileShared(ctx, wasmBytes)
	}
	if err != nil {
		e.warmupErr = err
		return err
	}
	e.warmedUp = true
	e.warmupErr = nil
	return nil
}

func (e *Engine) Close(ctx context.Context) error {
	e.closedOnce.Do(func() {
		e.rtMu.Lock()
		rt := e.rt
		e.rt = nil
		e.compiled = nil
		e.wasiReady = false
		e.rtMu.Unlock()
		if rt != nil {
			_ = rt.Close(ctx)
		}
		if e.cache != nil {
			e.closeErr = e.cache.Close(ctx)
		}
	})
	return e.closeErr
}

func (e *Engine) StartJS(ctx context.Context, pluginDir, entryRel string, opts StartOptions) (*Session, error) {
	cleanRel, err := ValidateEntryPath(entryRel, ".js", ".mjs")
	if err != nil {
		return nil, err
	}
	pluginRoot, _, err := openRegularPluginEntry(pluginDir, cleanRel)
	if err != nil {
		return nil, err
	}
	wasmBytes, err := e.qjsWasm()
	if err != nil {
		_ = pluginRoot.Close()
		return nil, err
	}
	guestEntry := "/plugin/" + cleanRel
	bootstrap := fmt.Sprintf("import '/runtime/block-sdk.js'; import %s;", strconv.Quote(guestEntry))
	args := []string{
		"qjs",
		"--std",
		"--stack-size", qjsStackSizeKiB,
		"-m",
		"-e", bootstrap,
	}
	return e.startWasmSession(ctx, pluginRoot, wasmBytes, args, opts, true)
}

func (e *Engine) StartWasm(ctx context.Context, pluginDir, entryRel string, opts StartOptions) (*Session, error) {
	cleanRel, err := ValidateEntryPath(entryRel, ".wasm")
	if err != nil {
		return nil, err
	}
	pluginRoot, _, err := openRegularPluginEntry(pluginDir, cleanRel)
	if err != nil {
		return nil, err
	}
	wasmBytes, err := readRegularPluginEntry(pluginRoot, cleanRel, maxWasmEntryBytes)
	if err != nil {
		_ = pluginRoot.Close()
		return nil, err
	}
	args := []string{"/plugin/" + cleanRel}
	return e.startWasmSession(ctx, pluginRoot, wasmBytes, args, opts, false)
}

func (e *Engine) startWasmSession(ctx context.Context, pluginRoot *os.Root, wasmBytes []byte, args []string, opts StartOptions, reuseCompiled bool) (*Session, error) {
	sessCtx, cancel := context.WithCancel(ctx)
	cleanupOnErr := true
	defer func() {
		if cleanupOnErr {
			cancel()
			_ = pluginRoot.Close()
		}
	}()

	r, err := e.sharedRuntime(sessCtx)
	if err != nil {
		return nil, err
	}
	var compiled wazero.CompiledModule
	if reuseCompiled {
		compiled, err = e.compileShared(sessCtx, wasmBytes)
	} else if compiled, err = r.CompileModule(sessCtx, wasmBytes); err != nil {
		err = fmt.Errorf("compile wasm module: %w", err)
	}
	if err != nil {
		return nil, err
	}

	stdinR, stdinW := newMemPipe(defaultPipeCapacity)
	stdoutR, stdoutW := newMemPipe(defaultPipeCapacity)
	stderr := opts.Stderr
	if stderr == nil {
		stderr = io.Discard
	}

	// Only expose read-only /plugin (jailed via os.OpenRoot) and read-only /runtime.
	fsCfg := wazero.NewFSConfig().
		WithFSMount(pluginRoot.FS(), "/plugin").
		WithFSMount(runtimeEmbedFS, "/runtime")

	modCfg := wazero.NewModuleConfig().
		WithName("").
		WithArgs(args...).
		WithStdin(stdinR).
		WithStdout(stdoutW).
		WithStderr(stderr).
		WithFSConfig(fsCfg).
		WithSysWalltime().
		WithSysNanotime().
		WithSysNanosleep().
		WithRandSource(rand.Reader)

	if len(opts.Env) > 0 {
		keys := make([]string, 0, len(opts.Env))
		for k := range opts.Env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			modCfg = modCfg.WithEnv(k, opts.Env[k])
		}
	}

	memAlloc := newSessionMemoryAllocator()
	sess := &Session{
		stdinW:   stdinW,
		stdinR:   stdinR,
		stdoutR:  stdoutR,
		stdoutW:  stdoutW,
		cancel:   cancel,
		done:     make(chan struct{}),
		memAlloc: memAlloc,
	}
	cleanupOnErr = false

	go func() {
		defer close(sess.done)
		defer func() {
			memAlloc.FreeAll()
			_ = pluginRoot.Close()
			_ = stdoutW.Close()
			_ = stdinR.Close()
			cancel()
		}()
		instCtx := experimental.WithMemoryAllocator(sessCtx, memAlloc)
		mod, runErr := r.InstantiateModule(instCtx, compiled, modCfg)
		if mod != nil {
			_ = mod.Close(context.Background())
		}
		var exitErr *sys.ExitError
		if errors.As(runErr, &exitErr) && exitErr.ExitCode() == 0 {
			runErr = nil
		}
		sess.setWaitErr(runErr)
	}()
	return sess, nil
}

// CommittedMemoryBytes returns the current off-heap physical bytes committed
// for this session's Wasm linear memory.
func (s *Session) CommittedMemoryBytes() uint64 {
	if s == nil || s.memAlloc == nil {
		return 0
	}
	return s.memAlloc.CommittedBytes()
}

func (s *Session) Stdin() io.WriteCloser {
	return s.stdinW
}

func (s *Session) Stdout() io.ReadCloser {
	return s.stdoutR
}

func (s *Session) Kill() error {
	s.cancel()
	go closePipePair(s.stdinR, s.stdinW, io.ErrClosedPipe)
	go closePipePair(s.stdoutR, s.stdoutW, io.ErrClosedPipe)
	return nil
}

func (s *Session) Wait() error {
	<-s.done
	s.errMu.Lock()
	defer s.errMu.Unlock()
	return s.waitErr
}

func (s *Session) setWaitErr(err error) {
	s.errMu.Lock()
	s.waitErr = err
	s.errMu.Unlock()
}
