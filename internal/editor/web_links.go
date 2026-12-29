package editor

import (
	"crypto/sha256"
	"fmt"
	"unicode/utf8"

	"block/internal/files"
	"block/internal/model"
)

// A styled link may cover several spans. The run index is local to its
// cell or paragraph; a URL is not a unique identifier for a link.
type webTarget struct {
	id            model.BlockID
	link          string
	row, col, run int
}

func webRuns(b *model.Block, visit func(webTarget, []model.Span, int, int)) {
	scan := func(spans []model.Span, row, col int) {
		run := 0
		for i := 0; i < len(spans); {
			sp := spans[i]
			if sp.Link == "" || sp.ImageSrc != "" {
				i++
				continue
			}
			j := i + 1
			for j < len(spans) && spans[j].Link == sp.Link && spans[j].ImageSrc == "" && spans[j].LinkTitle == sp.LinkTitle && spans[j].LinkRef == sp.LinkRef {
				j++
			}
			visit(webTarget{b.ID, sp.Link, row, col, run}, spans, i, j)
			run++
			i = j
		}
	}
	if b.Table == nil {
		scan(b.Spans, -1, -1)
		return
	}
	for r, row := range b.Table.Rows {
		for col, cell := range row {
			scan(cell.Spans, r, col)
		}
	}
}

func webTargetAt(b *model.Block, link string, off int) webTarget {
	row, col := -1, -1
	if b.Table != nil {
		var ok bool
		row, col, off, _, ok = tableCellAtRuneRange(b.Table, off, off)
		if !ok {
			return webTarget{}
		}
	}
	var hit webTarget
	pos, prev := 0, 0
	webRuns(b, func(t webTarget, sp []model.Span, i, j int) {
		if t.row != row || t.col != col || t.link != link {
			return
		}
		start := pos + utf8.RuneCountInString(model.PlainTextOfSpans(sp[prev:i]))
		end := start + utf8.RuneCountInString(model.PlainTextOfSpans(sp[i:j]))
		pos, prev = end, j
		if off >= start && off <= end {
			hit = t
		}
	})
	return hit
}

func (t webTarget) spans(b *model.Block) (result []model.Span) {
	webRuns(b, func(candidate webTarget, sp []model.Span, i, j int) {
		if t == candidate {
			result = sp[i:j]
		}
	})
	return
}

// The old URL hash remains valid for unique links. For repeated URLs
// verify context and multiplicity before restoring a placeholder.
func (s *Session) webKeys(visit func(webTarget, string, string)) {
	counts := make(map[string]int)

	for i := range s.doc.Blocks {
		webRuns(&s.doc.Blocks[i], func(t webTarget, _ []model.Span, _, _ int) {
			counts[t.link]++
		})
	}
	seen := make(map[string]int)
	for i := range s.doc.Blocks {
		b := &s.doc.Blocks[i]
		var context string
		webRuns(b, func(t webTarget, _ []model.Span, _, _ int) {
			anchor := ""
			if counts[t.link] > 1 {
				if context == "" {
					context = fmt.Sprintf("%x", sha256.Sum256([]byte(b.PlainText())))
				}
				anchor = fmt.Sprintf("%d/%d/%d/%d/%s", counts[t.link], t.row, t.col, t.run, context)
			}
			visit(t, webKey(t.link, seen[t.link]), anchor)
			seen[t.link]++
		})
	}
}

func (s *Session) restoreWebLinks(saved map[string]files.EmbedViewState) {
	s.webKeys(func(t webTarget, key, anchor string) {
		if v, ok := saved[key]; ok && v.Open && v.WebAnchor == anchor && s.webEmbedFor(t) == nil && s.canEmbedWeb(t.link) {
			s.addWebEmbed(&webEmbed{webTarget: t, key: key, anchor: anchor, height: clampEmbedHeight(v.Height)})
		}
	})
}

func (s *Session) placeWebEmbed(t webTarget, height float32) *webEmbed {
	if !s.canEmbedWeb(t.link) {
		return nil
	}
	var entry *webEmbed
	s.webKeys(func(candidate webTarget, key, anchor string) {
		if t == candidate {
			entry = &webEmbed{webTarget: t, key: key, anchor: anchor, height: height}
		}
	})
	if entry != nil {
		s.addWebEmbed(entry)
		s.rememberWebEmbed(entry, true)
	}
	return entry
}

type webLinkUndo struct {
	before, after webTarget
	height        float32
}

func (s *Session) restoreWebUndo(u *webLinkUndo) {
	if u != nil && s.webEmbedFor(u.before) == nil {
		s.placeWebEmbed(u.before, u.height)
	}
}

func (s *Session) replaceWebLink(e *webEmbed, dest string) bool {
	idx := s.blockIndexByID(e.id)
	if idx < 0 || s.readOnly || !s.canEmbedWeb(dest) || dest == e.link || s.webEmbedFor(e.webTarget) != e {
		return false
	}
	b := s.doc.Blocks[idx].Clone()
	spans := e.spans(&b)
	if len(spans) == 0 {
		return false
	}
	for i := range spans {
		spans[i].Link = dest
		spans[i].LinkRef = ""
	}
	next := e.webTarget
	next.link = dest
	// Do not silently merge two adjacent links into one.
	if len(next.spans(&b)) != len(spans) {
		return false
	}
	undo := &webLinkUndo{before: e.webTarget, after: next, height: e.height}
	s.changeBlock(idx, func(block *model.Block) { *block = b })
	s.undoStack[len(s.undoStack)-1].webLink = undo
	s.placeWebEmbed(next, e.height)
	s.requestRedraw()
	return true
}
