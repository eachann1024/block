package app

import (
	"crypto/sha256"
	"fmt"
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

// One named browsing profile for the app's embedded websites. WebViews
// still have separate documents and never share the host or plugin profile.
func webProfileName() string {
	return fmt.Sprintf("block-embeds-%x", sha256.Sum256([]byte(files.AppDataDir())))
}

type readerPage struct {
	active                         func() bool
	renderGeneration               uint64
	offWindow                      func()
	hidden                         bool
	web                            *mygo.WebView
	handle                         ui.Handle
	raw                            string
	started                        time.Time
	ready, failed, blocked, closed atomic.Bool
	committed, redirectBlocked     atomic.Bool
	muted                          bool
	notify                         func()
}

func (p *readerPage) Focused(c *ui.Context) bool {
	return !p.closed.Load() && !p.failed.Load() && p.handle.Focused(c)
}

func (w *Workspace) NewWebPreview(raw string) editor.WebPreview {
	return w.newReaderPage(raw, nil)
}

func (w *Workspace) newReaderPage(raw string, active func() bool) editor.WebPreview {
	win := w.Window()
	host := media.ReaderHost(raw)
	p := &readerPage{active: active, raw: raw, started: time.Now(), notify: func() {
		w.notify(theme.Tr("已阻止跨站跳转。可用浏览器打开原链接", "Cross-site redirect blocked. Open original link in browser."), "info")
	}}
	if host == "" || win == nil || win.IsDestroyed() || !mygo.App.IsReady() {
		p.failed.Store(true)
		return p
	}
	p.offWindow = win.OnClosed(p.Close)
	// Never reuse the HTML file preview server, its preload scripts, the
	// plugin bridge or the application's default website data store.
	var profile *mygo.Session
	if active != nil {
		profile = mygo.NewEphemeralSession()
	} else {
		profile = mygo.NewSession(webProfileName())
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
	blockRedirect := func() {
		p.redirectBlocked.Store(true)
		fail()
	}
	// Installing a navigation handler replaces MyGo's default origin check.
	// Only the original scheme, host and port may replace the main frame.
	page.OnWillNavigate(func(e *mygo.NavigateEvent) {
		if p.active != nil && !p.active() {
			e.PreventDefault()
			fail()
			return
		}
		if !media.SameReaderOrigin(e.URL, raw) {
			e.PreventDefault()
			if !p.committed.Load() {
				// Initial navigation has no page to keep. End the load
				// instead of leaving an empty WebView until the timeout.
				blockRedirect()
				return
			}
			p.blocked.Store(true)
			invalidate()
		}
	})
	page.OnDidNavigate(func(dest string) {
		if dest == "about:blank" {
			return
		}
		if !media.SameReaderOrigin(dest, raw) {
			blockRedirect()
			return
		}
		// A committed, allowed document can already be used while its
		// resources are loading. Do not discard it on a canceled link.
		if !p.failed.Load() && !p.closed.Load() {
			p.committed.Store(true)
			invalidate()
		}
	})
	page.OnDidFinishLoad(func() {
		if media.SameReaderOrigin(page.URL(), p.raw) {
			p.ready.Store(true)
			invalidate()
		}
	})
	page.OnDidFailLoad(func(e *mygo.LoadError) {
		if p.ready.Load() || e == nil || e.URL == "about:blank" {
			return
		}
		if p.committed.Load() {
			// A provisional navigation or a pending resource may fail
			// without replacing the usable, committed page.
			p.ready.Store(true)
			invalidate()
			return
		}
		fail()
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
	if p.active != nil && !p.active() {
		p.failed.Store(true)
	}
	if p.blocked.Swap(false) {
		p.notify()
	}
	remaining := 30*time.Second - time.Since(p.started)
	if !p.committed.Load() && remaining <= 0 {
		p.failed.Store(true)
	}
	if p.failed.Load() || p.web == nil || p.web.IsDestroyed() {
		// A failed document is a terminal placeholder. Invalidate the previous
		// element's unmount callback so it cannot trigger a fresh navigation.
		p.failed.Store(true)
		p.renderGeneration++
		if p.web != nil && !p.web.IsDestroyed() {
			p.web.Destroy()
		}
		p.renderUnavailable(c)
		return
	}
	if !p.ready.Load() && remaining > 0 {
		c.After(remaining)
		bui.ProgressBarIndeterminate(c, "reader-loading", theme.Space2, theme.Ocean().Accent).Label(theme.Tr("正在加载网页", "Loading page"))
	}
	p.setHidden(false)
	p.mute(c.WindowHidden())
	p.renderGeneration++
	gen := p.renderGeneration
	ui.WebView(c.Key(p), p.web).Fill().Bind(&p.handle).OnUnmount(func() {
		if gen != p.renderGeneration || p.failed.Load() {
			return
		}
		if p.active != nil {
			p.Close()
			return
		}
		p.mute(true)
		p.setHidden(true)
	}).DrawOver(func(_ *ui.Painter, rect ui.Rect) { bui.SetWebViewHole(rect) })
}

func (p *readerPage) renderUnavailable(c *ui.Context) {
	message := theme.Tr("加载失败。重试或用浏览器打开", "Page failed to load. Retry or open in browser.")
	if p.redirectBlocked.Load() {
		message = theme.Tr("已阻止跨站跳转，无法在此预览", "Cross-site redirect blocked. This page cannot be previewed here.")
	}
	ui.Column(c.Key("reader-unavailable")).FillWidth().Padding(theme.Space12).
		AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
		ui.Text(c, message).FillWidth().Wrap().TextAlign(ui.Center).
			FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).TextColor(theme.Ocean().TextSecondary)
		if media.ReaderHost(p.raw) != "" && bui.ActionButton(c, "reader-open-original",
			theme.Tr("用浏览器打开原链接", "Open original link in browser"), nil, bui.ButtonSecondary, false).Clicked() {
			c.OpenURL(p.raw)
		}
	})
}
