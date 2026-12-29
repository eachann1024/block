package app

import (
	"slices"
	"sync"

	"block/internal/editor"
)

// Bound the number of hidden pages kept alive across windows.
var webPages = struct {
	sync.Mutex
	hidden []*readerPage
}{}

func (w *Workspace) WebNoteActive(s *editor.Session) bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return s != nil && w.sessions[w.state.ActiveTab] == s
}

func (p *readerPage) Close() {
	if p.closed.Swap(true) {
		return
	}
	webPages.Lock()
	webPages.hidden = slices.DeleteFunc(webPages.hidden, func(q *readerPage) bool { return q == p })
	webPages.Unlock()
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
	webPages.Lock()
	if hidden && !p.closed.Load() {
		webPages.hidden = append(webPages.hidden, p)
		if len(webPages.hidden) > keepHidden {
			oldest = webPages.hidden[0]
			webPages.hidden = slices.Delete(webPages.hidden, 0, 1)
		}
	} else {
		webPages.hidden = slices.DeleteFunc(webPages.hidden, func(q *readerPage) bool { return q == p })
	}
	webPages.Unlock()
	if oldest != nil {
		oldest.Close()
	}
}
