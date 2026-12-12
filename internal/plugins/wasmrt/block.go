package wasmrt

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"time"
)

// RenderBlock uses a fresh JS instance with only the read-only package mounted.
// No Block RPC session, user settings, notebook paths or plugin state are supplied.
func (e *Engine) RenderBlock(ctx context.Context, dir, entry string, input []byte) ([]byte, error) {
	rel, err := ValidateEntryPath(entry, ".js", ".mjs")
	if err != nil {
		return nil, err
	}
	code, err := e.qjsWasm()
	if err != nil {
		return nil, err
	}
	root, _, err := openRegularPluginEntry(dir, rel)
	if err != nil {
		return nil, err
	}
	bootstrap := `import * as std from 'qjs:std'; import render from ` + strconv.Quote("/plugin/"+rel) + `; std.out.puts(JSON.stringify(render(JSON.parse(std.in.getline())))); std.out.flush();`
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	sess, err := e.startWasmSession(ctx, root, code, []string{"qjs", "--stack-size", qjsStackSizeKiB, "--memory-limit", "33554432", "-m", "-e", bootstrap}, StartOptions{}, true)
	if err != nil {
		return nil, err
	}
	defer sess.Kill()
	stop := context.AfterFunc(ctx, func() { _ = sess.Kill() })
	defer stop()
	go func() { _, _ = sess.Stdin().Write(append(input, '\n')); _ = sess.Stdin().Close() }()
	raw, err := io.ReadAll(io.LimitReader(sess.Stdout(), (2<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > 2<<20 {
		return nil, fmt.Errorf("block preview exceeds 2 MiB")
	}
	return raw, sess.Wait()
}
