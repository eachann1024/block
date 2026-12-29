package app

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"block/internal/editor"
	"block/internal/files"
	"block/internal/media"
	"block/internal/theme"
	"github.com/egoist/mygo"
)

// Track pages across windows so clearing the shared profile closes all writers.
var webProfiles = struct {
	sync.Mutex
	live     map[*readerPage]bool
	hidden   []*readerPage
	clearing bool
}{live: make(map[*readerPage]bool)}

func (w *Workspace) WebNoteActive(s *editor.Session) bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return s != nil && w.sessions[w.state.ActiveTab] == s
}

func (p *readerPage) register() bool {
	webProfiles.Lock()
	defer webProfiles.Unlock()
	if webProfiles.clearing {
		return false
	}
	webProfiles.live[p] = true
	return true
}

func (p *readerPage) Close() {
	if p.closed.Swap(true) {
		return
	}
	webProfiles.Lock()
	delete(webProfiles.live, p)
	webProfiles.hidden = slices.DeleteFunc(webProfiles.hidden, func(q *readerPage) bool { return q == p })
	webProfiles.Unlock()
	if p.offWindow != nil {
		p.offWindow()
	}
	if p.web != nil && !p.web.IsDestroyed() {
		p.web.Destroy()
	}
}

func (p *readerPage) Closed() bool { return p.closed.Load() }

func (p *readerPage) setHidden(hidden bool) {
	if p.hidden == hidden || p.closed.Load() {
		return
	}
	p.hidden = hidden
	const keepHidden = 3
	var oldest *readerPage
	webProfiles.Lock()
	if hidden && webProfiles.live[p] {
		webProfiles.hidden = append(webProfiles.hidden, p)
		if len(webProfiles.hidden) > keepHidden {
			oldest = webProfiles.hidden[0]
			webProfiles.hidden = slices.Delete(webProfiles.hidden, 0, 1)
		}
	} else {
		webProfiles.hidden = slices.DeleteFunc(webProfiles.hidden, func(q *readerPage) bool { return q == p })
	}
	webProfiles.Unlock()
	if oldest != nil {
		oldest.Close()
	}
}

func (w *Workspace) ClearWebData() {
	if !mygo.App.IsReady() {
		return
	}
	webProfiles.Lock()
	if webProfiles.clearing {
		webProfiles.Unlock()
		return
	}
	webProfiles.clearing = true
	var pages []*readerPage
	for p := range webProfiles.live {
		pages = append(pages, p)
	}
	webProfiles.Unlock()
	for _, p := range pages {
		p.Close()
	}
	go func() {
		// Older builds kept opt-in sites in separate stores. Include those
		// profiles only when the user explicitly clears all browsing data.
		legacy := files.LegacyWebProfiles()
		var failed bool
		for _, name := range append(legacy, webProfileName()) {
			if err := mygo.NewSession(name).ClearData(mygo.SiteDataAll); err != nil {
				failed = true
			}
		}
		files.ClearWebViewState(!failed)
		if files.FlushUIState() != nil {
			failed = true
		}
		webProfiles.Lock()
		webProfiles.clearing = false
		webProfiles.Unlock()
		w.RunOnMain(func() {
			w.InvalidateAllWindows()
			if failed {
				w.notify(theme.Tr("未能完全清除网页数据，请重试", "Could not clear all web data. Try again."), "error")
				return
			}
			w.notify(theme.Tr("已清除网页数据和阅读位置", "Web data and reading positions cleared"), "info")
		})
	}()
}

func (p *readerPage) Address() string {
	if p.closed.Load() || !p.ready.Load() || p.web == nil || p.web.IsDestroyed() {
		return ""
	}
	raw := p.web.Page().URL()
	if media.ReaderHost(raw) != media.ReaderHost(p.raw) {
		return ""
	}
	return raw
}

func (p *readerPage) Capture() ([]byte, error) {
	if p.Address() == "" {
		return nil, media.ErrInvalid
	}
	return p.web.CapturePage()
}

// Only the top-level viewport of the exact original URL. Never serialize
// document contents, forms, history, or the URLs visited after loading.
func (p *readerPage) syncScroll(restore bool) {
	if p.note == "" || !p.polling.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer p.polling.Store(false)
		if p.Address() != p.raw {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		const limit = 1 << 26
		if restore {
			v := files.GetNoteViewState(p.note).Embeds[p.key]
			if v.WebSite != p.site || v.WebX < 0 || v.WebY < 0 || v.WebX > limit || v.WebY > limit || (v.WebX == 0 && v.WebY == 0) {
				return
			}
			p.scrollX, p.scrollY = v.WebX, v.WebY
			_, _ = p.web.Page().EvalContext(ctx, fmt.Sprintf("window.scrollX === 0 && window.scrollY === 0 && window.scrollTo(%d,%d)", v.WebX, v.WebY))
			return
		}
		val, err := p.web.Page().EvalContext(ctx, "[Math.round(window.scrollX),Math.round(window.scrollY)]")
		xy, ok := val.([]any)
		if err != nil || !ok || len(xy) != 2 || p.Address() != p.raw {
			return
		}
		x, xok := xy[0].(float64)
		y, yok := xy[1].(float64)
		if !xok || !yok || x < 0 || y < 0 || x > limit || y > limit {
			return
		}
		if p.scrollX == int(x) && p.scrollY == int(y) {
			return
		}
		p.scrollX, p.scrollY = int(x), int(y)
		files.UpdateNoteViewState(p.note, func(n *files.NoteViewState) {
			v, ok := n.Embeds[p.key]
			if !ok || v.WebSite != p.site || p.closed.Load() {
				return
			}
			v.WebX, v.WebY = int(x), int(y)
			n.Embeds[p.key] = v
		})
	}()
}
