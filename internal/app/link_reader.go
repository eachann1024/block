package app

import (
	"sync/atomic"
	"time"

	"block/internal/editor"
	"block/internal/files"
	"block/internal/media"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (w *Workspace) webEmbedFocused(c *ui.Context) bool {
	w.mu.RLock()
	s := w.sessions[w.state.ActiveTab]
	w.mu.RUnlock()
	return s.WebEmbedFocused(c)
}

// Web storage is temporary unless the user opts in. A parked editor keeps the
// placeholder and must not load a remote page without another user action.
type readerPage struct {
	offWindow                      func()
	raw, site, note, key           string
	nextPoll                       time.Time
	polling                        atomic.Bool
	hidden                         bool
	scrollX, scrollY               int
	web                            *mygo.WebView
	handle                         ui.Handle
	started                        time.Time
	ready, failed, blocked, closed atomic.Bool
	muted                          bool
	notify                         func()
}

func (p *readerPage) Focused(c *ui.Context) bool {
	return !p.closed.Load() && p.handle.Focused(c)
}

func (w *Workspace) NewWebPreview(raw, note, key string, temporary bool) editor.WebPreview {
	win := w.Window()
	host := media.ReaderHost(raw)
	if temporary {
		note = ""
	}
	p := &readerPage{raw: raw, note: note, key: key, site: editor.WebSiteKey(raw), started: time.Now(), notify: func() {
		w.notify(theme.Tr("跨站跳转已停止，可在浏览器中打开原链接", "Cross-site navigation stopped. Open the original link in your browser."), "info")
	}}
	if host == "" || win == nil || win.IsDestroyed() || !mygo.App.IsReady() || !p.register() {
		p.failed.Store(true)
		return p
	}
	p.offWindow = win.OnClosed(p.Close)
	// Never reuse the HTML file preview server, its preload scripts, the
	// plugin bridge or the application's default website data store.
	var profile *mygo.Session
	if !temporary && files.RememberWebSite(p.site) {
		profile = mygo.NewSession(p.site)
	} else {
		profile = mygo.NewEphemeralSession()
	}
	web, err := win.NewWebView(mygo.WebViewOptions{
		BackgroundColor: stagePaletteHex(theme.Ocean().Paper),
		Page:            mygo.PageOptions{Untrusted: true, Session: profile, DevTools: mygo.DevToolsDisabled},
	})
	if err != nil || web == nil {
		p.failed.Store(true)
		return p
	}
	p.web = web
	page := web.Page()
	if page == nil {
		p.failed.Store(true)
		return p
	}
	page.SetPermissionHandler(func(mygo.PermissionRequest) bool { return false })
	page.SetWindowOpenHandler(func(mygo.WindowOpenRequest) *mygo.WindowOptions { return nil })
	invalidate := func() {
		if !p.closed.Load() && !win.IsDestroyed() {
			win.Invalidate()
		}
	}
	fail := func() { p.failed.Store(true); invalidate() }
	// Installing a navigation handler replaces MyGo's default origin check.
	// Only HTTPS on the original host and port may replace the main frame.
	page.OnWillNavigate(func(e *mygo.NavigateEvent) {
		if media.ReaderHost(e.URL) != host {
			e.PreventDefault()
			p.blocked.Store(true)
			invalidate()
		}
	})
	page.OnDidNavigate(func(dest string) {
		if dest != "about:blank" && media.ReaderHost(dest) != host {
			fail()
		}
	})
	page.OnDidFinishLoad(func() {
		if media.ReaderHost(page.URL()) == host {
			if !p.ready.Swap(true) {
				p.syncScroll(true)
			}
			invalidate()
		}
	})
	page.OnDidFailLoad(func(e *mygo.LoadError) {
		if !p.ready.Load() && e != nil && e.URL != "about:blank" {
			fail()
		}
	})
	page.OnRenderProcessGone(func(string) { fail() })
	if err := page.LoadURL(raw); err != nil {
		fail()
	}

	return p
}

func (p *readerPage) mute(mute bool) {
	if !p.closed.Load() && p.muted != mute && !p.web.IsDestroyed() {
		p.muted = mute
		p.web.Page().SetAudioMuted(mute)
	}
}

func (p *readerPage) Render(c *ui.Context) {
	if p.blocked.Swap(false) {
		p.notify()
	}
	remaining := 30*time.Second - time.Since(p.started)
	if !p.ready.Load() && remaining <= 0 {
		p.failed.Store(true)
	}
	if p.failed.Load() || p.web == nil || p.web.IsDestroyed() {
		if p.web != nil && !p.web.IsDestroyed() {
			p.web.Destroy()
		}
		ui.Text(c, theme.Tr("无法加载网页，请重试或在浏览器中打开", "Couldn’t load the page. Reload or open it in a browser.")).FontSize(theme.FontBody).TextColor(theme.Ocean().TextSecondary)
		return
	}
	if !p.ready.Load() {
		c.After(remaining)
		bui.ProgressBarIndeterminate(c, "reader-loading", theme.Space2, theme.Ocean().Accent).Label(theme.Tr("正在加载网页", "Loading page"))
	}
	p.setHidden(false)
	p.mute(c.WindowHidden())
	if p.ready.Load() && p.note != "" && !c.WindowHidden() {
		if !c.Now().Before(p.nextPoll) {
			p.nextPoll = c.Now().Add(1500 * time.Millisecond)
			p.syncScroll(false)
		}
		c.After(p.nextPoll.Sub(c.Now()))
	}
	ui.WebView(c.Key(p), p.web).Fill().Bind(&p.handle).OnUnmount(func() { p.mute(true); p.syncScroll(false); p.setHidden(true) }).DrawOver(func(_ *ui.Painter, rect ui.Rect) { bui.SetWebViewHole(rect) })
}
