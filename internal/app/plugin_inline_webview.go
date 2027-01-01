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
const pluginInlinePreloadScript = `((key) => {
  if (window.blockView) return;
  const send = window.fetch.bind(window);
  const call = async (method, body) => {
    const res = await send("/.block-inline/" + method, {method:"POST", body: JSON.stringify(body)});
    if (!res.ok) throw new Error(await res.text());
    return res.json();
  };
  // Capture browser primitives before running plugin code. Never serialize
  // the private key through a page-provided hook, or expose it in init state.
  const stringify = JSON.stringify;
  const phase = Function.call.bind(Object.getOwnPropertyDescriptor(Event.prototype, "eventPhase").get);
  const intent = async target => {
    const body = stringify({__proto__:null, key, target});
    const res = await send("/.block-inline/intent", {__proto__:null, method:"POST", body});
    return res.ok && await res.json();
  };
  const later = window.setTimeout.bind(window);
  const eventKey = Function.call.bind(Object.getOwnPropertyDescriptor(KeyboardEvent.prototype, "key").get);
  let click;
  window.addEventListener("click", e => { click = e.isTrusted && e.button === 0 ? e : null; }, true);
  const requestPlacement = target => {
    if (!click || !click.isTrusted || !phase(click) ||
        (target !== "full" && target !== "side" && target !== "float")) return Promise.resolve(false);
    click = null;
    return intent(target);
  };
  // Listen only inside this document. A menu can consume Esc at its target
  // or on window. Wait for later listeners before testing defaultPrevented.
  window.addEventListener("keydown", e => {
    if (!e.isTrusted || eventKey(e) !== "Escape" || e.repeat || e.isComposing || e.keyCode === 229 ||
        e.altKey || e.ctrlKey || e.metaKey || e.shiftKey || e.defaultPrevented ||
        document.fullscreenElement || document.querySelector("dialog[open]") ||
        (CSS.supports("selector(select:open)") && document.querySelector("select:open")) ||
        (CSS.supports("selector(:popover-open)") && document.querySelector(":popover-open"))) return;
    later(() => {
      if (!e.defaultPrevented && document.hasFocus()) intent("exit").catch(() => {});
    }, 0);
  });
  window.blockView = Object.freeze({
    getInitState: () => call("init", null),
    invoke: (action, payload) => call("invoke", {action, payload: payload ?? {}}),
    saveState: state => call("save", state),
    requestPlacement: target => requestPlacement(target),
    reportError: (category, suggestion) => call("problem", {category, suggestion}),
    onEvent: fn => window.mygo.on("block:stage-event", fn),
  });
})("__BLOCK_GESTURE_KEY__");`

func (w *Workspace) InlineViewsReady() bool { return w.Plugins().InlineViewsReady() }

func (w *Workspace) InlineChoices(host, language string) []editor.InlineChoice {
	var out []editor.InlineChoice
	for _, v := range w.Plugins().InlineViews(host, language) {
		out = append(out, editor.InlineChoice{Mounts: v.Mounts, Placements: v.Placements, Remote: v.Remote, Key: v.Key, Title: v.Title, PluginID: v.PluginID, Height: float32(v.DefaultHeight)})
	}
	return out
}

// A page owns its invocation lifetime and progress stream. No editor,
// file path or window handle is sent to the plugin entry.
type viewChannel struct {
	sup      *plugins.Supervisor
	view     plugins.InlineView
	id       string
	page     *mygo.Page
	ctx      context.Context
	cancel   context.CancelFunc
	busy     atomic.Bool
	lastCall time.Time
}

func newViewChannel(sup *plugins.Supervisor, v plugins.InlineView, page *mygo.Page) *viewChannel {
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &viewChannel{sup: sup, view: v, page: page, id: hex.EncodeToString(nonce[:]), ctx: ctx, cancel: cancel}
}

type inlinePage struct {
	*viewChannel
	link, language, code string
	renderGeneration     uint64
	web                  *mygo.WebView
	offWindow            func()
	handle               ui.Handle
	failed, closed       atomic.Bool
	mu                   sync.Mutex
	state                string
	save                 func(string)
	gestureKey           string
	redraw               func()
	canMove              func() bool
	palette              pluginViewerThemePayload
	layout, sentLayout   editor.InlineLayout
	nextLayout           time.Time
	pending              string
	requestedAt          time.Time
	problem              inlineProblem
}

var inlinePages sync.Map // *mygo.Page -> *inlinePage

func unavailableInlinePage() *inlinePage {
	p := &inlinePage{}
	p.failed.Store(true)
	p.closed.Store(true)
	return p
}

func (w *Workspace) NewInlinePreview(link, language, code, key, state string, layout editor.InlineLayout, save func(string)) editor.WebPreview {
	sup := w.Plugins()
	for _, v := range sup.InlineViews(media.ReaderHost(link), language) {
		if v.Key != key {
			continue
		}
		if v.Remote {
			if language != "" || !sup.InlineActive(v) {
				return unavailableInlinePage()
			}
			return w.newReaderPage(link, func() bool { return sup.InlineActive(v) })
		}
		win := w.Window()
		if win == nil || win.IsDestroyed() || !mygo.App.IsReady() || RegisterPluginStageRuntime() != nil {
			return unavailableInlinePage()
		}
		rules, ready := ensurePluginStageContentRules(w.RequestRedraw)
		if !ready {
			return nil // The content-rule callback schedules another frame.
		}
		gestureKey := rand.Text()
		web, err := win.NewWebView(mygo.WebViewOptions{
			BackgroundColor: stagePaletteHex(theme.Ocean().Paper),
			Page: mygo.PageOptions{
				Untrusted: true, Session: mygo.NewEphemeralSession(),
				PreloadScript: strings.Replace(pluginInlinePreloadScript, "__BLOCK_GESTURE_KEY__", gestureKey, 1), ContentRules: rules, DevTools: mygo.DevToolsDisabled,
			}})
		if err != nil || web == nil {
			return unavailableInlinePage()
		}
		page := web.Page()
		if page == nil || !sup.InlineActive(v) {
			web.Destroy()
			return unavailableInlinePage()
		}
		ch := newViewChannel(sup, v, page)
		if ch == nil {
			web.Destroy()
			return unavailableInlinePage()
		}
		p := &inlinePage{viewChannel: ch, link: link, language: language, code: code, web: web, state: state, save: save,
			gestureKey: gestureKey, palette: pluginViewerThemeFromPalette(theme.Ocean()), layout: layout, sentLayout: layout,
			redraw: w.RequestRedraw, canMove: func() bool {
				return !w.modals.IsSettingsOpen() && !w.modals.HasActiveModal() && !w.modals.IsRecordingShortcut() &&
					!w.hasActivePluginModal() && !w.HasCollabModalOpen() && !w.palette.IsOpen() && !w.exportCtrl.IsOpen() && !w.IsPageHistoryOpen()
			}}
		inlinePages.Store(page, p)
		p.offWindow = win.OnClosed(p.Close)
		page.SetPermissionHandler(func(mygo.PermissionRequest) bool { return false })
		page.SetWindowOpenHandler(func(mygo.WindowOpenRequest) *mygo.WindowOptions { return nil })
		page.OnWillNavigate(func(e *mygo.NavigateEvent) {
			if !isAllowedStageNavigation(e.URL, v.PluginID) {
				e.PreventDefault()
			}
		})
		fail := func() {
			p.mu.Lock()
			if !p.failed.Load() {
				p.problem = inlineProblem{Category: "load", Suggestion: "retry"}
				p.failed.Store(true)
			}
			p.mu.Unlock()
			p.cancel()
			w.RequestRedraw()
		}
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
		ui.Text(c, theme.Tr("插件视图不可用，请刷新重试", "View unavailable. Refresh to retry.")).FontSize(theme.FontBody).TextColor(theme.Ocean().TextSecondary)
		return
	}
	// An off-screen page must not keep calling the plugin after a tab switch.
	p.renderGeneration++
	gen := p.renderGeneration
	ui.WebView(c.Key(p), p.web).Fill().Bind(&p.handle).OnUnmount(func() {
		if p.renderGeneration == gen {
			p.Close()
		}
	}).DrawOver(func(_ *ui.Painter, r ui.Rect) { bui.SetWebViewHole(r) })
}

// Only the originating offline page can reach its own operations.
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
	if p.ctx.Err() != nil || !p.sup.InlineDeliveryAllowed(p.view) {
		http.Error(w, errInlineExpired.Error(), http.StatusForbidden)
		return
	}
	var result any
	switch r.URL.Path {
	case "/.block-inline/init":
		result = p.initState()
	case "/.block-inline/intent":
		accepted := p.requestLayout(body)
		if accepted {
			p.redraw()
		}
		result = accepted
	case "/.block-inline/problem":
		if err = p.reportProblem(body); err == nil {
			p.redraw()
		}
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
	if !p.sup.InlineActive(p.view) {
		http.Error(w, errInlineExpired.Error(), http.StatusForbidden)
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
	return map[string]any{"view_id": p.view.ID, "instance_id": p.id, "url": p.link, "language": p.language, "code": p.code, "state": state, "state_version": p.view.StateVersion, "dark": p.palette.Dark, "locale": string(theme.Language()),
		"palette": p.palette, "layout": p.layout, "placements": p.view.Placements}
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

func (p *viewChannel) invoke(ctx context.Context, action string, payload any) (any, error) {
	if p.ctx.Err() != nil {
		return nil, errInlineExpired
	}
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
