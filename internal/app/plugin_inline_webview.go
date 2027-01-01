package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"block/internal/editor"
	"block/internal/media"
	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Reuse the offline asset protocol, never the singleton Stage or its user actions.
const pluginInlinePreloadScript = `(() => {
  if (window.blockView) return;
  const call = async (method, body) => {
    const res = await fetch("/.block-inline/" + method, {method:"POST", body: JSON.stringify(body)});
    if (!res.ok) throw new Error(await res.text());
    return res.json();
  };
  window.blockView = Object.freeze({
    getInitState: () => call("init", null),
    invoke: (action, payload) => call("invoke", {action, payload: payload ?? {}}),
    saveState: state => call("save", state),
    onEvent: fn => window.mygo.on("block:stage-event", fn),
  });
})();`

func (w *Workspace) InlineViewsReady() bool { return w.Plugins().InlineViewsReady() }

func (w *Workspace) InlineChoices(host string) []editor.InlineChoice {
	var out []editor.InlineChoice
	for _, v := range w.Plugins().InlineViews(host) {
		out = append(out, editor.InlineChoice{Key: v.Key, Title: v.Title, PluginID: v.PluginID, Height: float32(v.DefaultHeight)})
	}
	return out
}

type inlinePage struct {
	sup                  *plugins.Supervisor
	view                 plugins.InlineView
	link, id             string
	ctx                  context.Context
	cancel               context.CancelFunc
	web                  *mygo.WebView
	page                 *mygo.Page
	offWindow            func()
	handle               ui.Handle
	busy, failed, closed atomic.Bool
	mu                   sync.Mutex
	state                string
	save                 func(string)
	lastCall             time.Time
}

var inlinePages sync.Map // *mygo.Page -> *inlinePage

func unavailableInlinePage() *inlinePage {
	p := &inlinePage{}
	p.failed.Store(true)
	p.closed.Store(true)
	return p
}

func (w *Workspace) NewInlinePreview(link, key, state string, save func(string)) editor.WebPreview {
	sup := w.Plugins()
	for _, v := range sup.InlineViews(media.ReaderHost(link)) {
		if v.Key != key {
			continue
		}
		win := w.Window()
		if win == nil || win.IsDestroyed() || !mygo.App.IsReady() || RegisterPluginStageRuntime() != nil {
			return unavailableInlinePage()
		}
		rules, ready := ensurePluginStageContentRules(w.RequestRedraw)
		if !ready {
			return nil // The content-rule callback schedules another frame.
		}
		var nonce [16]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			return unavailableInlinePage()
		}
		web, err := win.NewWebView(mygo.WebViewOptions{
			BackgroundColor: stagePaletteHex(theme.Ocean().Paper),
			Page: mygo.PageOptions{
				Untrusted: true, Session: mygo.NewEphemeralSession(),
				PreloadScript: pluginInlinePreloadScript, ContentRules: rules, DevTools: mygo.DevToolsDisabled,
			}})
		if err != nil || web == nil {
			return unavailableInlinePage()
		}
		page := web.Page()
		if page == nil || !sup.InlineActive(v) {
			web.Destroy()
			return unavailableInlinePage()
		}
		ctx, cancel := context.WithCancel(context.Background())
		p := &inlinePage{sup: sup, view: v, link: link, id: hex.EncodeToString(nonce[:]), ctx: ctx, cancel: cancel, web: web, page: page, state: state, save: save}
		inlinePages.Store(page, p)
		p.offWindow = win.OnClosed(p.Close)
		page.SetPermissionHandler(func(mygo.PermissionRequest) bool { return false })
		page.SetWindowOpenHandler(func(mygo.WindowOpenRequest) *mygo.WindowOptions { return nil })
		page.OnWillNavigate(func(e *mygo.NavigateEvent) {
			if !isAllowedStageNavigation(e.URL, v.PluginID) {
				e.PreventDefault()
			}
		})
		fail := func() { p.failed.Store(true); p.cancel(); w.RequestRedraw() }
		page.OnDidNavigate(func(raw string) {
			if raw != "about:blank" && !isAllowedStageNavigation(raw, v.PluginID) {
				fail()
			}
		})
		page.OnDidFailLoad(func(e *mygo.LoadError) {
			if e != nil && e.URL != "about:blank" {
				fail()
			}
		})
		page.OnRenderProcessGone(func(string) { fail() })
		target := url.URL{Scheme: pluginStageScheme, Host: v.PluginID, Path: strings.TrimPrefix(v.Entry, "web")}
		if err := page.LoadURL(target.String()); err != nil {
			fail()
		}
		return p
	}
	return unavailableInlinePage()
}

func (p *inlinePage) Close() {
	if p.closed.Swap(true) {
		return
	}
	inlinePages.Delete(p.page)
	p.cancel()
	p.mu.Lock()
	p.save = nil
	p.mu.Unlock()
	if p.offWindow != nil {
		p.offWindow()
	}
	if !p.web.IsDestroyed() {
		p.web.Destroy()
	}
}

// Keep a failed card in place until a manual refresh. Normal unmounts
// allow recreating the page as soon as it is visible again.
func (p *inlinePage) Closed() bool               { return p.closed.Load() && !p.failed.Load() }
func (p *inlinePage) Focused(c *ui.Context) bool { return !p.closed.Load() && p.handle.Focused(c) }
func (p *inlinePage) Render(c *ui.Context) {
	if p.failed.Load() || p.web.IsDestroyed() || !p.sup.InlineActive(p.view) {
		p.failed.Store(true)
		p.Close()
		ui.Text(c, theme.Tr("插件视图不可用，请刷新或收起", "View unavailable. Refresh or collapse.")).FontSize(theme.FontBody).TextColor(theme.Ocean().TextSecondary)
		return
	}
	// An off-screen page must not keep calling the plugin after a tab switch.
	ui.WebView(c.Key(p), p.web).Fill().Bind(&p.handle).OnUnmount(p.Close).DrawOver(func(_ *ui.Painter, r ui.Rect) { bui.SetWebViewHole(r) })
}

// Only the originating offline page can reach its own three operations.
// Untrusted WebViews have no access to application bindings or window controls.
func serveInlineCall(w http.ResponseWriter, r *http.Request, p *inlinePage) {
	setStageOfflineHeaders(w.Header())
	if r.Method != http.MethodPost || !isAllowedStageNavigation(r.URL.String(), p.view.PluginID) {
		http.Error(w, "invalid inline request", http.StatusForbidden)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 66<<10))
	if err != nil || !json.Valid(body) {
		http.Error(w, "invalid or oversized request", http.StatusBadRequest)
		return
	}
	if p.ctx.Err() != nil || !p.sup.InlineActive(p.view) {
		http.Error(w, errInlineExpired.Error(), http.StatusForbidden)
		return
	}
	var result any
	switch r.URL.Path {
	case "/.block-inline/init":
		result = p.initState()
	case "/.block-inline/save":
		err = p.saveState(body)
	case "/.block-inline/invoke":
		var req struct {
			Action  string          `json:"action"`
			Payload json.RawMessage `json:"payload"`
		}
		if err = json.Unmarshal(body, &req); err == nil {
			result, err = p.invoke(r.Context(), req.Action, req.Payload)
		}
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

var errInlineExpired = errors.New("inline view is no longer active")

func currentInline(ctx context.Context) (*inlinePage, error) {
	value, ok := inlinePages.Load(mygo.CallerPage(ctx))
	if !ok {
		return nil, errInlineExpired
	}
	p := value.(*inlinePage)
	if p.ctx.Err() != nil || !p.sup.InlineActive(p.view) {
		return nil, errInlineExpired
	}
	return p, nil
}

func (p *inlinePage) initState() any {
	p.mu.Lock()
	defer p.mu.Unlock()
	var state any
	if p.state != "" {
		state = json.RawMessage(p.state)
	}
	return map[string]any{"view_id": p.view.ID, "instance_id": p.id, "url": p.link, "state": state, "state_version": p.view.StateVersion, "dark": theme.IsDark(), "locale": string(theme.Language())}
}

func (p *inlinePage) saveState(raw []byte) error {
	if len(raw) > 32<<10 {
		return errors.New("inline state exceeds 32 KiB")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.save == nil || p.ctx.Err() != nil {
		return errInlineExpired
	}
	if p.state != string(raw) {
		p.state = string(raw)
		p.save(p.state)
	}
	return nil
}

func (p *inlinePage) invoke(ctx context.Context, action string, payload json.RawMessage) (any, error) {
	if !p.busy.CompareAndSwap(false, true) {
		return nil, errors.New("inline action in progress")
	}
	defer p.busy.Store(false)
	if time.Since(p.lastCall) < 100*time.Millisecond {
		return nil, errors.New("inline action rate limit")
	}
	p.lastCall = time.Now()
	call, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(p.ctx, cancel)
	defer stop()
	raw, err := p.sup.InvokeInline(call, p.view, p.id, action, payload, func(event string, data any) {
		if call.Err() == nil && p.ctx.Err() == nil && p.sup.InlineActive(p.view) {
			emitStageEvent(p.page, event, data)
		}
	})
	if err != nil {
		return nil, err
	}
	if p.ctx.Err() != nil {
		return nil, errInlineExpired
	}
	if len(raw) == 0 {
		return nil, nil
	}
	return raw, nil
}
