package app

import (
	"slices"
	"sync"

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
		if !failed && len(legacy) > 0 {
			files.ForgetLegacyWebProfiles()
			failed = files.FlushUIState() != nil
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
			w.notify(theme.Tr("已清除网页数据", "Web data cleared"), "info")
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
