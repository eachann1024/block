package ui

import (
	"bytes"
	"math"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"block/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type winRevEntry struct {
	sig               *ui.Signal[uint64]
	pending           atomic.Bool
	inRender          atomic.Bool
	dirtyDuringRender atomic.Bool
	uiGID             uint64
	closed            chan struct{}
	overlays          *overlayHost

	schedMu     sync.Mutex
	schedDue    time.Time
	schedGen    uint64
	schedCancel func()

	scrollsMu sync.Mutex
	scrolls   map[string]*ui.ScrollState
}

type uiThemeCacheKey struct {
	rev     uint64
	surface string
	glass   bool
	dark    bool
}

var (
	uiThemeCacheMu sync.Mutex
	uiThemeCache   = map[uiThemeCacheKey]*ui.Theme{}
)

// CachedUITheme returns a stable *ui.Theme pointer for the current palette and
// surface, reusing the same pointer across frames until theme.Revision(),
// surface, dark mode, or glass shell state changes.
func CachedUITheme(surface string, pal theme.Palette) *ui.Theme {
	key := uiThemeCacheKey{
		rev:     theme.Revision(),
		surface: surface,
		glass:   theme.GlassShellEnabled(),
		dark:    pal.Dark,
	}
	uiThemeCacheMu.Lock()
	if t, ok := uiThemeCache[key]; ok {
		uiThemeCacheMu.Unlock()
		return t
	}
	t := pal.ToUITheme("")
	t.ScrollbarStyle = StandardScrollbarStyle(pal)
	if len(uiThemeCache) > 32 {
		clear(uiThemeCache)
	}
	uiThemeCache[key] = &t
	uiThemeCacheMu.Unlock()
	return &t
}

// ApplyWindowTheme sets c's window theme only when the cached *ui.Theme pointer
// differs from c's current theme, avoiding MyGo's full text-cache invalidation
// and window-dirty side effects on every rebuild.
func ApplyWindowTheme(c *ui.Context, surface string, pal theme.Palette) *ui.Theme {
	t := CachedUITheme(surface, pal)
	if c != nil && c.Theme() != t {
		c.SetTheme(t)
	}
	return t
}

func currentGoroutineID() uint64 {
	var buf [48]byte
	n := runtime.Stack(buf[:], false)
	// Format: "goroutine 123 [running]:\n..."
	line := buf[:n]
	if i := bytes.IndexByte(line, ' '); i >= 0 {
		line = line[i+1:]
	}
	if i := bytes.IndexByte(line, ' '); i >= 0 {
		line = line[:i]
	}
	id, _ := strconv.ParseUint(string(line), 10, 64)
	return id
}

// invalidateHold > 0 (explicit holds) or pointerHold (HoldPointer) parks
// window rebuilds while a pointer drag owns a node: MyGo 1.0 rebuilds the
// whole tree on Invalidate, which would drop the pressed element and its
// pointer capture mid-drag. Parked requests flush on release.
//
// A hold only lasts while the primary button is really down: if a release
// never reaches the handler that began it (its node was rebuilt in between),
// the OS button state ends it, so the window can never stay frozen.
var (
	invalidateHold     atomic.Int32
	pointerHold        atomic.Bool
	invalidateDeferred atomic.Bool
	holdWatchRunning   atomic.Bool
)

// BeginInvalidateHold parks window invalidation until EndInvalidateHold.
func BeginInvalidateHold() { invalidateHold.Add(1) }

// EndInvalidateHold releases one hold and flushes parked invalidations.
func EndInvalidateHold() {
	if invalidateHold.Add(-1) > 0 {
		return
	}
	invalidateHold.Store(0)
	flushHeldInvalidate()
}

func clearInvalidateHolds() {
	invalidateHold.Store(0)
	pointerHold.Store(false)
}

func flushHeldInvalidate() {
	if invalidateHold.Load() > 0 || pointerHold.Load() {
		return
	}
	if invalidateDeferred.Swap(false) {
		InvalidateAll()
	}
}

// HoldPointer wraps a captured-drag pointer handler so window rebuilds wait
// from the primary press to its release: a rebuild mid-drag would drop the
// pressed element and end the drag early. Any wrapped handler's release ends
// the hold, whichever handler (or closure of a rebuilt node) began it.
func HoldPointer(fn func(ui.PointerEvent)) func(ui.PointerEvent) {
	return func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 {
			pointerHold.Store(true)
		}
		defer func() {
			if ev.Kind == ui.PointerCancel || (ev.Kind == ui.PointerRelease && ev.Button == 0) {
				if pointerHold.Swap(false) {
					flushHeldInvalidate()
				}
			}
		}()
		fn(ev)
	}
}

func parkInvalidate() bool {
	if invalidateHold.Load() <= 0 && !pointerHold.Load() {
		return false
	}
	if !primaryButtonDown() {
		// The release went somewhere no hold heard it: drop the stale hold.
		clearInvalidateHolds()
		invalidateDeferred.Store(false)
		return false
	}
	invalidateDeferred.Store(true)
	watchHeldInvalidate()
	return true
}

// watchHeldInvalidate polls the button while rebuilds are parked and flushes
// them once it is up, in case no wrapped handler sees the release.
func watchHeldInvalidate() {
	if !holdWatchRunning.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer holdWatchRunning.Store(false)
		for invalidateDeferred.Load() && (invalidateHold.Load() > 0 || pointerHold.Load()) {
			time.Sleep(120 * time.Millisecond)
			if !primaryButtonDown() {
				clearInvalidateHolds()
				if invalidateDeferred.Swap(false) {
					InvalidateAll()
				}
				return
			}
		}
	}()
}

var (
	winRevMu          sync.RWMutex
	winRevSigs        = map[*ui.Context]*winRevEntry{}
	activeWinCtx      *ui.Context
	offscreenRenderMu sync.Mutex
	offscreenOwnerGID atomic.Uint64
)

// RegisterWindowRev binds a per-window reactive revision signal to c and cleans
// it up when the owning view unmounts. It also subscribes to global theme
// revision bumps so dark mode, skin, language, typography, and zoom changes
// immediately refresh the window on the UI thread.
func RegisterWindowRev(c *ui.Context) *ui.Signal[uint64] {
	if c == nil {
		return ui.NewSignal[uint64](0)
	}
	entry := &winRevEntry{sig: ui.NewSignal[uint64](0), uiGID: currentGoroutineID(), closed: make(chan struct{})}
	winRevMu.Lock()
	winRevSigs[c] = entry
	if activeWinCtx == nil {
		activeWinCtx = c
	}
	winRevMu.Unlock()

	unsub := theme.SubscribeRevision(func() {
		InvalidateContext(c)
	})
	ui.OnCleanup(func() {
		unsub()
		entry.schedMu.Lock()
		if entry.schedCancel != nil {
			entry.schedCancel()
			entry.schedCancel = nil
		}
		entry.schedDue = time.Time{}
		entry.schedMu.Unlock()
		winRevMu.Lock()
		if winRevSigs[c] == entry {
			delete(winRevSigs, c)
		}
		if activeWinCtx == c {
			activeWinCtx = nil
			for other := range winRevSigs {
				activeWinCtx = other
				break
			}
		}
		winRevMu.Unlock()
		close(entry.closed)
	})
	return entry.sig
}

// RunOffscreenRender executes an offscreen ui.Render callback safely on the
// active window's UI thread (MyGo 1.0's ui.Render uses process-global context
// state and must not run concurrently with a window frame or another ui.Render).
// When no window is mounted (CLI/headless tests), it serializes directly.
func RunOffscreenRender(fn func()) {
	if fn == nil {
		return
	}
	gid := currentGoroutineID()
	if offscreenOwnerGID.Load() == gid {
		fn()
		return
	}

	winRevMu.RLock()
	target := activeWinCtx
	var entry *winRevEntry
	if target != nil {
		entry = winRevSigs[target]
	}
	if entry == nil {
		for c, e := range winRevSigs {
			target, entry = c, e
			break
		}
	}
	winRevMu.RUnlock()

	runLocked := func() {
		offscreenRenderMu.Lock()
		offscreenOwnerGID.Store(currentGoroutineID())
		defer func() {
			offscreenOwnerGID.Store(0)
			offscreenRenderMu.Unlock()
		}()
		fn()
	}

	if target == nil || entry == nil || entry.uiGID == gid {
		runLocked()
		return
	}
	done := make(chan struct{})
	target.Post(func() {
		defer close(done)
		runLocked()
	})
	select {
	case <-done:
	case <-entry.closed:
	}
}

// RenderRoot mounts a Block view inside a MyGo 1.0 reactive window.
// Only window-level invalidation, size, focus, titlebar, theme, preferences,
// and zoom trigger a full tree rebuild; reads of element focus/bounds/scroll
// inside render run untracked so event dispatch (e.g. PointerDown -> PointerUp
// or AutoFocus) never tears down the active subtree mid-event.
func RenderRoot(c *ui.Context, render func(*ui.Context)) {
	rev := RegisterWindowRev(c)
	winRevMu.RLock()
	entry := winRevSigs[c]
	winRevMu.RUnlock()
	var host *overlayHost
	if entry != nil {
		host = newOverlayHost(c)
		entry.overlays = host
	}
	ui.Watch(c.WindowActive().Get, func(active, _ bool) {
		if active {
			winRevMu.Lock()
			if winRevSigs[c] == entry {
				activeWinCtx = c
			}
			winRevMu.Unlock()
		}
	})
	ui.Dynamic(func() {
		_ = rev.Get()
		_ = c.Size().Get()
		_ = c.TitleBar().Get()
		_ = c.Preferences()
		winRevMu.Lock()
		if winRevSigs[c] == entry && (activeWinCtx == nil || c.WindowActive().Peek()) {
			activeWinCtx = c
		}
		winRevMu.Unlock()
		// A rebuild that still happens (window size, theme) drops every pressed
		// node, so no hold can see its release: clear them.
		clearInvalidateHolds()
		invalidateDeferred.Store(false)
		if entry != nil {
			entry.inRender.Store(true)
			defer func() {
				entry.inRender.Store(false)
				entry.pending.Store(false)
				if entry.dirtyDuringRender.Swap(false) {
					InvalidateContext(c)
				}
			}()
		}
		if host != nil {
			host.beginScope("")
		}
		ui.Untrack(func() struct{} {
			render(c)
			return struct{}{}
		})
		if host != nil {
			host.endScope("")
		}
	})
	if host != nil {
		host.mount()
	}
}

// InvalidateNow immediately bumps the window revision signal on the UI thread
// (for timer callbacks inside c.After so the current frame lays out the update
// without waiting an extra frame). Falls back to InvalidateContext if not safe.
func InvalidateNow(c *ui.Context) {
	if c == nil || parkInvalidate() {
		return
	}
	winRevMu.RLock()
	entry := winRevSigs[c]
	winRevMu.RUnlock()
	if entry == nil {
		return
	}
	if entry.inRender.Load() {
		entry.dirtyDuringRender.Store(true)
		return
	}
	if !entry.pending.CompareAndSwap(false, true) {
		return
	}
	if entry.uiGID == currentGoroutineID() {
		entry.sig.Set(entry.sig.Peek() + 1)
		return
	}
	c.Post(func() {
		if !entry.pending.Load() {
			return
		}
		entry.sig.Set(entry.sig.Peek() + 1)
	})
}

// InvalidateContext bumps the reactive revision signal for c via c.Post so it
// is safe to call from both UI event handlers and background goroutines without
// triggering OwnedWrites.
func InvalidateContext(c *ui.Context) {
	if c == nil || parkInvalidate() {
		return
	}
	winRevMu.RLock()
	entry := winRevSigs[c]
	winRevMu.RUnlock()
	if entry == nil {
		return
	}
	if entry.inRender.Load() {
		entry.dirtyDuringRender.Store(true)
		return
	}
	if !entry.pending.CompareAndSwap(false, true) {
		return
	}
	c.Post(func() {
		if !entry.pending.Load() {
			return
		}
		entry.sig.Set(entry.sig.Peek() + 1)
	})
}

// Invalidate bumps the reactive revision signal for the current window when
// called inside a UI context, or falls back to the active window without waking
// hidden secondary windows. Global theme/font/language changes should call
// InvalidateAll explicitly.
func Invalidate() {
	if c := ui.Current(); c != nil {
		winRevMu.RLock()
		_, ok := winRevSigs[c]
		winRevMu.RUnlock()
		if ok {
			InvalidateContext(c)
			return
		}
	}
	winRevMu.RLock()
	target := activeWinCtx
	if target == nil {
		for c := range winRevSigs {
			target = c
			break
		}
	}
	winRevMu.RUnlock()
	if target != nil {
		InvalidateContext(target)
	}
}

// InvalidateAll bumps the reactive revision signal for every registered window.
func InvalidateAll() {
	winRevMu.RLock()
	ctxs := make([]*ui.Context, 0, len(winRevSigs))
	for c := range winRevSigs {
		ctxs = append(ctxs, c)
	}
	winRevMu.RUnlock()
	for _, c := range ctxs {
		InvalidateContext(c)
	}
}

// ScheduleInvalidate requests a reactive refresh of the current window after d.
// Requests for the same window are coalesced onto a single earliest timer so
// rapid frames never accumulate duplicate timers in the engine.
func ScheduleInvalidate(d time.Duration) func() {
	c := ui.Current()
	if c == nil {
		return func() {}
	}
	winRevMu.RLock()
	entry := winRevSigs[c]
	winRevMu.RUnlock()
	if entry == nil {
		return c.After(d, func() {
			InvalidateContext(c)
		})
	}
	if d < 0 {
		d = 0
	}
	due := time.Now().Add(d)
	entry.schedMu.Lock()
	if entry.schedCancel != nil && !entry.schedDue.IsZero() && !due.Before(entry.schedDue) {
		entry.schedMu.Unlock()
		return func() {}
	}
	prevCancel := entry.schedCancel
	entry.schedGen++
	gen := entry.schedGen
	entry.schedDue = due
	entry.schedCancel = c.After(d, func() {
		entry.schedMu.Lock()
		if entry.schedGen == gen {
			entry.schedCancel = nil
			entry.schedDue = time.Time{}
		}
		entry.schedMu.Unlock()
		InvalidateContext(c)
	})
	entry.schedMu.Unlock()
	if prevCancel != nil {
		prevCancel()
	}
	return func() {
		entry.schedMu.Lock()
		if entry.schedGen == gen && entry.schedCancel != nil {
			cancel := entry.schedCancel
			entry.schedCancel = nil
			entry.schedDue = time.Time{}
			entry.schedMu.Unlock()
			cancel()
			return
		}
		entry.schedMu.Unlock()
	}
}

// WindowSize returns the current window content width and height.
func WindowSize(c *ui.Context) (float32, float32) {
	if c == nil {
		return 0, 0
	}
	sz := c.Size().Get()
	return sz.Width, sz.Height
}

// WindowSizePeek reads the current window content size without tracking.
func WindowSizePeek(c *ui.Context) (float32, float32) {
	if c == nil {
		return 0, 0
	}
	sz := c.Size().Peek()
	return sz.Width, sz.Height
}

// ThemeBoxShadows converts theme shadows (and an optional inset top highlight)
// into a single style.Shadow attribute.
func ThemeBoxShadows(shadows []theme.Shadow, topHighlight ...s.Color) s.Attr {
	var list []s.BoxShadow
	for _, hi := range topHighlight {
		if hi.A > 0 {
			list = append(list, s.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: hi, Inset: true})
		}
	}
	for _, sh := range shadows {
		list = append(list, s.BoxShadow{X: sh.X, Y: sh.Y, Blur: sh.Blur, Spread: sh.Spread, Color: sh.Color})
	}
	if len(list) == 0 {
		return s.Attr{}
	}
	return s.Shadow(list[0], list[1:]...) // design:allow
}

// UIFontFeaturesAttr builds a style.FontFeatures attribute combining
// theme.UIFontFeatures() with any extra tags.
func UIFontFeaturesAttr(extra ...string) s.Attr {
	base := theme.UIFontFeatures()
	if len(base) == 0 && len(extra) == 0 {
		return s.Attr{}
	}
	merged := make([]string, 0, len(base)+len(extra))
	merged = append(merged, base...)
	merged = append(merged, extra...)
	return s.FontFeatures(strings.Join(merged, ","))
}

// FontFeaturesAttr joins OpenType feature tags into a style.FontFeatures attribute.
func FontFeaturesAttr(tags ...string) s.Attr {
	if len(tags) == 0 {
		return s.Attr{}
	}
	return s.FontFeatures(strings.Join(tags, ","))
}

// RectMoved reports whether two rectangles differ by more than tol pixels on any axis.
func RectMoved(a, b ui.Rect, tol float32) bool {
	return math.Abs(float64(a.X-b.X)) > float64(tol) ||
		math.Abs(float64(a.Y-b.Y)) > float64(tol) ||
		math.Abs(float64(a.W-b.W)) > float64(tol) ||
		math.Abs(float64(a.H-b.H)) > float64(tol)
}

// FloatMoved reports whether two float32 values differ by more than tol.
func FloatMoved(a, b, tol float32) bool {
	return math.Abs(float64(a-b)) > float64(tol)
}

// PostSignalSet updates sig to val via c.Post so Paint/DrawOver callbacks never
// mutate reactive bindings mid-paint and never trigger a full-window RenderRoot
// rebuild. When c is nil, sig is updated directly.
func PostSignalSet[T any](c *ui.Context, sig *ui.Signal[T], val T) {
	if sig == nil {
		return
	}
	if c == nil {
		sig.Set(val)
		return
	}
	c.Post(func() {
		sig.Set(val)
	})
}

// PostSignalBump increments a uint64 revision signal via c.Post, coalescing
// repeated calls within the same paint pass using pending.
func PostSignalBump(c *ui.Context, sig *ui.Signal[uint64], pending *atomic.Bool) {
	if sig == nil {
		return
	}
	if pending != nil && !pending.CompareAndSwap(false, true) {
		return
	}
	if c == nil {
		if pending != nil {
			pending.Store(false)
		}
		sig.Set(sig.Peek() + 1)
		return
	}
	c.Post(func() {
		if pending != nil {
			pending.Store(false)
		}
		sig.Set(sig.Peek() + 1)
	})
}
