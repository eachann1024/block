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
	id             model.BlockID
	link           string
	row, col, run  int
	language, code string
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
			visit(webTarget{id: b.ID, link: sp.Link, row: row, col: col, run: run}, spans, i, j)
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

func blockTarget(b *model.Block) webTarget {
	return webTarget{id: b.ID, language: b.Language, code: b.Code, row: -1, col: -1}
}
func (t webTarget) matches(b *model.Block) bool {
	if t.language != "" {
		return b.Kind == model.BlockCode && blockTarget(b) == t
	}
	return len(t.spans(b)) > 0
}

type viewContent struct{ language, source string }

func (t webTarget) content() viewContent {
	if t.language != "" {
		return viewContent{t.language, t.code}
	}
	return viewContent{source: t.link}
}

// The old URL hash remains valid for unique links. For repeated URLs
// verify context and multiplicity before restoring a placeholder.
func (s *Session) webKeys(visit func(webTarget, string, string)) {
	s.matchingWebKeys(nil, visit)
}

func (s *Session) matchingWebKeys(live map[viewContent]bool, visit func(webTarget, string, string)) {
	counts := make(map[string]int)
	blockKeys := make(map[model.BlockID]string)

	for i := range s.doc.Blocks {
		b := &s.doc.Blocks[i]
		if b.Kind == model.BlockCode && b.Language != "" && (live == nil || live[blockTarget(b).content()]) {
			key := fmt.Sprintf("web:block:%x:%x", sha256.Sum256([]byte(b.Language)), sha256.Sum256([]byte(b.Code)))
			blockKeys[b.ID] = key
			counts[key]++
		}
		webRuns(b, func(t webTarget, _ []model.Span, _, _ int) {
			if live == nil || live[t.content()] {
				counts[t.link]++
			}
		})
	}
	seen := make(map[string]int)
	for i := range s.doc.Blocks {
		b := &s.doc.Blocks[i]
		if key, ok := blockKeys[b.ID]; ok {
			// A distinct namespace prevents a code fence from ever restoring a URL.
			visit(blockTarget(b), fmt.Sprintf("%s:%d", key, seen[key]), fmt.Sprint(counts[key]))
			seen[key]++
		}
		var context string
		webRuns(b, func(t webTarget, _ []model.Span, _, _ int) {
			if counts[t.link] == 0 {
				return
			}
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
		if v, ok := saved[key]; ok && v.Open && v.WebAnchor == anchor && s.webEmbedFor(t) == nil && s.canEmbedTarget(t) && (t.language == "" || v.InlineProvider != "") {
			e := &webEmbed{webTarget: t, key: key, anchor: anchor, height: clampEmbedHeight(v.Height)}
			if v.InlineProvider != "" {
				if h, ok := s.host.(inlineHost); ok && !h.InlineViewsReady() {
					s.pendingInlineRestore = true
					return
				}
				for _, opt := range s.inlineChoices(t) {
					if opt.Key == v.InlineProvider && len(opt.Mounts) > 0 {
						e.inline = newInlineMount(opt, v.InlineState)
						break
					}
				}
				if e.inline == nil {
					return // Never silently substitute a network page.
				}
			}
			s.addWebEmbed(e)
		}
	})
}

func (s *Session) placeWebEmbed(t webTarget) { s.placeWebView(t, nil) }
func (s *Session) placeWebView(t webTarget, mount *inlineMount) {
	if !s.canEmbedTarget(t) || (t.language != "" && mount == nil) || s.webEmbedFor(t) != nil {
		return
	}
	var entry *webEmbed
	s.webKeys(func(candidate webTarget, key, anchor string) {
		if t == candidate {
			entry = &webEmbed{webTarget: t, key: key, anchor: anchor, height: defaultEmbedHeight}
		}
	})
	if entry != nil {
		if mount != nil {
			entry.inline = mount
			entry.height = clampEmbedHeight(mount.Height)
		}
		s.addWebEmbed(entry)
		s.rememberWebEmbed(entry, true)
	}
}
