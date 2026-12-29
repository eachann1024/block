package app

import (
	"fmt"
	"sync/atomic"
	"time"

	"block/internal/icons"
	"block/internal/media"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The reader belongs to the window, never to a document or a plugin.
// Only the URL in the original Markdown is durable.
type linkReader struct {
	page     atomic.Pointer[readerPage]
	width    float32 // guarded by Workspace.mu, like the rest of shell geometry
	handle   ui.Handle
	request  string
	replace  string
	notebook string
}

type readerPage struct {
	url, host              string
	web                    *mygo.WebView
	started                time.Time
	ready, failed, blocked atomic.Bool
	muted, shown, notified bool
}

func (r *linkReader) close() {
	if p := r.page.Swap(nil); p != nil && p.web != nil {
		p.web.Destroy()
	}
}

func (r *linkReader) focused(c *ui.Context) bool {
	return r.page.Load() != nil && r.handle.Focused(c)
}

// OpenLinkBeside runs only on an explicit menu choice. Defer the layout
// change until the next frame, outside the editor's context menu.
func (w *Workspace) OpenLinkBeside(raw string) {
	if media.ReaderHost(raw) == "" {
		return
	}
	w.reader.request = raw
	w.reader.notebook = w.ActiveNotebook()
	w.RequestRedraw()
}

func (w *Workspace) syncLinkReader(c *ui.Context) {
	r := &w.reader
	if r.request == "" && r.replace == "" {
		return
	}
	if r.notebook != w.ActiveNotebook() {
		r.request, r.replace = "", ""
		return
	}
	if r.request == "" {
		return
	}
	raw := r.request
	r.request = ""
	old := r.page.Load()
	if old != nil && old.url != raw && !old.failed.Load() {
		r.replace = raw
		return
	}
	if w.ai.IsOpen() {
		w.ai.SetOpen(false)
	}
	if w.pluginUI != nil && w.pluginUI.hasOpenPanel() {
		w.pluginUI.closePanelLocal("", "")
	}
	if w.modals.IsFeedbackOpen() {
		w.modals.CloseFeedback()
	}
	w.edgeFloat.DismissAll(w)
	if old == nil || old.url != raw || old.failed.Load() {
		r.open(w.Window(), raw, c.Now())
	}
}

func (w *Workspace) confirmLinkReplacement(c *ui.Context) {
	r := &w.reader
	if r.replace == "" {
		return
	}
	open := true
	ok, _ := bui.ConfirmDialog(c, &open, bui.ConfirmDialogOptions{
		ID: "replace-web-reader", Title: fmt.Sprintf(theme.Tr("打开 %s？", "Open %s?"), media.ReaderHost(r.replace)),
		Description:  theme.Tr("当前网页将关闭。要保留网页上的更改，请先在网站内保存或复制分享链接。", "The current page will close. Save your work on the site or copy its share link first."),
		ConfirmLabel: theme.Tr("替换网页", "Replace page"),
	})
	if ok {
		r.close()
		r.request = r.replace
		c.Invalidate()
	}
	if !open {
		r.replace = ""
	}
}

func (r *linkReader) open(win *mygo.Window, raw string, now time.Time) {
	host := media.ReaderHost(raw)
	if host == "" {
		return
	}
	r.close()
	p := &readerPage{url: raw, host: host, started: now}
	if win == nil || win.IsDestroyed() || !mygo.App.IsReady() {
		p.failed.Store(true)
		r.page.Store(p)
		return
	}
	// Never reuse the HTML file preview server, its preload scripts, the
	// plugin bridge or the application's default website data store.
	web, err := win.NewWebView(mygo.WebViewOptions{
		BackgroundColor: stagePaletteHex(theme.Ocean().Paper),
		Page:            mygo.PageOptions{Untrusted: true, Session: mygo.NewEphemeralSession(), DevTools: mygo.DevToolsDisabled},
	})
	if err != nil || web == nil {
		p.failed.Store(true)
		r.page.Store(p)
		return
	}
	p.web = web
	r.page.Store(p)
	page := web.Page()
	invalidate := func() {
		if r.page.Load() == p && !win.IsDestroyed() {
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
			p.ready.Store(true)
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
}

// Another tool can borrow the dock. Keep the graph alive, but mute the
// hidden page until the reader is shown again.
func (w *Workspace) syncReaderVisibility(c *ui.Context) {
	p := w.reader.page.Load()
	if p == nil || p.web == nil || p.web.IsDestroyed() {
		return
	}
	if mute := !p.shown || c.WindowHidden(); p.muted != mute {
		p.muted = mute
		p.web.Page().SetAudioMuted(p.muted)
		if mute && !c.WindowHidden() && !p.notified {
			p.notified = true
			w.notify(theme.Tr("网页已静音，仍可联网。关闭当前面板即可返回。", "The page is muted and still online. Close this panel to return."), "info")
		}
	}
	p.shown = false
}

func (w *Workspace) renderLinkDock(c *ui.Context, open bool, layout ShellLayout, gap float32, handoff bui.DockHandoff, wrap func(ui.Element) ui.Element) float32 {
	r := &w.reader
	p := r.page.Load()
	return bui.DockPanelGapHandoff(c, "docked-reader-slot", open, layout.ChatWidth, gap, true, false, handoff, func() {
		if p == nil || !open {
			ui.Box(c.Key("reader-exit")).Width(layout.ChatWidth).FillHeight().Shrink(0)
			return
		}
		bui.DockResizeHandle(c, "reader-resize", layout.ChatWidth, layout.ChatMaxWidth, func(width float32) {
			w.mu.Lock()
			r.width = ClampChatWidth(width)
			w.mu.Unlock()
		})
		slab := ui.Column(c.Key("reader-host")).Width(layout.ChatWidth).FillHeight().Shrink(0).Clip()
		if wrap != nil {
			slab = wrap(slab)
		} else {
			slab.Background(theme.Ocean().Paper)
		}
		bui.Probe(slab, "link-reader")
		slab.Children(func() {
			button := func(id string, icon icons.Icon, label string) bool {
				return bui.IconButton(c, icon, bui.IconButtonOptions{ID: id, Label: label, Tooltip: label}).KeepFocus().Clicked()
			}
			closePage, reload := false, false
			bui.DockHeader(c, "reader-header", false, false).Children(func() {
				bui.DockTitle(c, p.host, false)
				ui.Spacer(c)
				if !p.failed.Load() {
					reload = button("reader-refresh", icons.Refresh, theme.Tr("重新加载原链接", "Reload original link"))
				}
				if button("reader-external", icons.LinkOpen, theme.Tr("在浏览器中打开原链接", "Open original link in browser")) {
					c.OpenURL(p.url)
				}
				closePage = button("reader-close", icons.Close, theme.Tr("关闭网页", "Close web page"))
			})
			if closePage {
				if r.focused(c) {
					if s := w.ActiveSession(); s != nil && !w.noteSourceActive(w.ActiveNotePath()) && s.FocusedBlockIndex() >= 0 {
						s.EnsureEditorFocus()
					}
				}
				r.close()
				c.Invalidate()
				return
			}
			if p.blocked.Swap(false) {
				w.notify(theme.Tr("跨站跳转已停止，可在浏览器中打开原链接", "Cross-site navigation stopped. Open the original link in your browser."), "info")
			}
			remaining := 30*time.Second - c.Now().Sub(p.started)
			if !p.ready.Load() && remaining <= 0 {
				p.failed.Store(true)
			}
			if p.failed.Load() || p.web == nil || p.web.IsDestroyed() {
				if p.web != nil && !p.web.IsDestroyed() {
					p.web.Destroy()
				}
				ui.Column(c.Key("reader-error")).Fill().Padding(theme.Space16).Gap(theme.Space12).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
					ui.Text(c, theme.Tr("无法加载网页", "Couldn’t load the page")).FontSize(theme.FontBody).TextColor(theme.Ocean().Text)
					reload = bui.ActionButton(c, "reader-retry", theme.Tr("重试", "Retry"), nil, bui.ButtonSecondary, false).Clicked()
				})
			} else {
				if !p.ready.Load() {
					c.After(remaining)
					bui.ProgressBarIndeterminate(c, "reader-loading", theme.Space2, theme.Ocean().Accent).Label(theme.Tr("正在加载网页", "Loading page"))
				}
				p.shown = true
				ui.WebView(c.Key(p), p.web).Fill().Bind(&r.handle).DrawOver(func(_ *ui.Painter, rect ui.Rect) { bui.SetWebViewHole(rect) })
			}
			if reload {
				r.open(w.Window(), p.url, c.Now())
				c.Invalidate()
			}
		})
	})
}
