package editor

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

// A slash query belongs to exactly one menu and filter. Superseded channels
// are abandoned, never polled by the next menu, even if the text matches.
type slashQuery struct {
	requested bool
	after     time.Time
	result    <-chan []SlashExtension
	items     []SlashExtension
}

func (s *Session) queueSlashQuery(m *blockMenuState) {
	m.query = slashQuery{}
	if s.SlashSuggestions == nil || len(m.Filter) > 256 || strings.TrimSpace(m.Filter) == "" ||
		strings.ContainsAny(m.Filter, " \n\r\t") || !slices.ContainsFunc(m.extensions, func(e SlashExtension) bool { return e.Suggest }) {
		return
	}
	const delay = 90 * time.Millisecond
	m.query.requested = true
	m.query.after = time.Now().Add(delay)
	time.AfterFunc(delay, s.requestRedraw)
}

func (s *Session) pollSlashQuery(m *blockMenuState) {
	q := &m.query
	if !q.requested {
		return
	}
	if s.doc == nil || m.BlockIdx < 0 || m.BlockIdx >= len(s.doc.Blocks) || s.doc.Blocks[m.BlockIdx].ID != m.slashBlock || s.docRev != m.blockRev {
		*q = slashQuery{}
		return
	}
	if !q.after.IsZero() && !time.Now().Before(q.after) {
		q.after = time.Time{}
		q.result = s.SlashSuggestions(m.Filter)
	}
	select {
	case q.items = <-q.result:
		q.result = nil
	default:
	}
}

func (s *Session) executeMenuExtension(m *blockMenuState, id string, r ui.Rect) {
	if m == nil || m != s.blockMenu {
		return
	}
	if m.Mode == menuSlash {
		s.executeSlashExtension(m, id, r)
		return
	}
	s.blockMenu = nil
	if s.PluginBlockKind(m.BlockIdx) == "" || s.docRev != m.blockRev || s.doc.Blocks[m.BlockIdx].ID != m.slashBlock ||
		(s.SlashMenuRevision != nil && s.SlashMenuRevision() != m.slashRevision) {
		return
	}
	for _, ext := range m.extensions {
		if ext.ID == id && ext.OnChoose != nil {
			ext.OnChoose(m.BlockIdx, r)
			return
		}
	}
}

// Only normal text blocks can take part. Native conversion keeps spans, links
// and identity, and records a single independent undo step.
func (s *Session) PluginBlockKind(idx int) string {
	if s.doc == nil || idx < 0 || idx >= len(s.doc.Blocks) || s.readOnly || s.IsCollabReadOnly() {
		return ""
	}
	b := &s.doc.Blocks[idx]
	if _, _, ok := s.matchBlockDecorator(b); ok || b.DecoratorPrefix != "" {
		return ""
	}
	if b.Kind.IsHeading() {
		return "heading"
	}
	switch b.Kind {
	case model.BlockParagraph:
		return "paragraph"
	case model.BlockQuote:
		return "quote"
	case model.BlockBullet:
		return "bullet"
	case model.BlockNumbered:
		return "numbered"
	case model.BlockTodo:
		return "todo"
	}
	return ""
}

func (s *Session) ConvertPluginBlock(idx int, kind string) bool {
	if cur := s.PluginBlockKind(idx); cur == "" || cur == kind {
		return false
	}
	var target model.BlockKind
	switch kind {
	case "paragraph":
		target = model.BlockParagraph
	case "heading":
		target = model.BlockHeading1
	case "bullet":
		target = model.BlockBullet
	case "numbered":
		target = model.BlockNumbered
	case "todo":
		target = model.BlockTodo
	case "quote":
		target = model.BlockQuote
	default:
		return false
	}
	s.changeBlock(idx, func(b *model.Block) {
		convertTextBlock(b, target)
		b.Checked = false
		if target == model.BlockNumbered {
			b.ListIndex = 1
		}
	})
	return true
}

type TextHint struct {
	Start, End int
	Tip        string
}
type textHints struct {
	id                 model.BlockID
	rev, contributions uint64
	ranges             []TextHint
}

func (s *Session) hasTextHints(id model.BlockID) bool {
	h := &s.pluginHints
	return len(h.ranges) > 0 && h.id == id && h.rev == s.docRev && (s.SlashMenuRevision == nil || h.contributions == s.SlashMenuRevision())
}

// One transient group per editor. Conflicting native link/code interactions
// keep priority. Never merge annotations into spans or serialized Markdown.
func (s *Session) SetPluginHints(idx int, hints []TextHint) bool {
	if s.PluginBlockKind(idx) == "" || len(hints) > 8 {
		return false
	}
	b := &s.doc.Blocks[idx]
	end := 0
	size := utf8.RuneCountInString(b.PlainText())
	for _, h := range hints {
		if h.Start < end || h.End <= h.Start || h.End > size || h.End-h.Start > 128 ||
			strings.TrimSpace(h.Tip) == "" || utf8.RuneCountInString(h.Tip) > 96 || strings.ContainsAny(h.Tip, "\r\n\x00") {
			return false
		}
		pos := 0
		for _, span := range b.Spans {
			if pos >= h.End {
				break
			}
			next := pos + utf8.RuneCountInString(span.Text)
			if next > h.Start && (span.Link != "" || span.ImageSrc != "" || span.Marks&model.MarkCode != 0) {
				return false
			}
			pos = next
		}
		end = h.End
	}
	s.pluginHints = textHints{id: b.ID, rev: s.docRev, ranges: slices.Clone(hints)}
	if s.SlashMenuRevision != nil {
		s.pluginHints.contributions = s.SlashMenuRevision()
	}
	s.requestRedraw()
	return true
}

func (s *Session) renderPluginHints(c *ui.Context, el ui.Element, idx int, b *model.Block) {
	if !s.hasTextHints(b.ID) || s.blockHasInlineRewrite(idx) || s.isMouseDragging() {
		return
	}
	tr, ok := s.blockTextRect(b.ID)
	if !ok || tr.W <= 0 {
		return
	}
	var lines []ui.Rect
	pt, over := s.windowPointerStatus()
	var hit ui.Rect
	tip := ""
	plain := b.PlainText()
	mounted, live := s.paragraphAt(b, tr.W)
	var layout *ui.TextLayout
	if !live {
		_, layout, _, ok = s.richBlockTextLayout(idx, b)
		if !ok {
			return
		}
	}
	for _, hint := range s.pluginHints.ranges {
		var rects []ui.Rect
		if live {
			rects = mounted.layout.SelectionRects(hint.Start, hint.End, 0, tr.H)
		} else {
			rects = layout.SelectionRects(ui.TextInputRange{Start: utf8RuneToUTF16(plain, hint.Start), End: utf8RuneToUTF16(plain, hint.End)})
		}
		for _, r := range rects {
			if over && r.Contains(pt.X-tr.X, pt.Y-tr.Y) {
				hit, tip = r, hint.Tip
			}
			lines = append(lines, r)
		}
	}
	if tip != "" && !s.hasMenuPopupOpen() && !s.hasNonEmptySelection() && !s.IsScrollingForHover(c.Now()) {
		anchor := ui.Box(c.Key("text-hint-anchor")).Absolute().Left(hit.X).Top(hit.Y).Size(hit.W, hit.H).PassThrough().IgnoreInput(true)
		bui.AttachedTooltipCard(c, "text-hint", anchor, bui.TooltipCardSpec{Body: tip, Placement: bui.TooltipAbove}, "text-hint")
	}
	col := theme.Ocean().Accent
	el.DrawOver(func(p *ui.Painter, r ui.Rect) {
		for _, l := range lines {
			for x := float32(0); x < l.W; x += 4 {
				p.Fill(ui.Rect{X: r.X + l.X + x, Y: r.Y + l.Y + l.H - 2, W: min(2, l.W-x), H: 1}, col, 0)
			}
		}
	})
}

func (s *Session) handleExtensions(idx int) []SlashExtension {
	kind := s.PluginBlockKind(idx)
	if kind == "" {
		return nil
	}
	var items []SlashExtension
	if s.BlockExtensions != nil {
		items = s.BlockExtensions(idx, kind)
	}
	if s.hasTextHints(s.doc.Blocks[idx].ID) {
		items = append(items, SlashExtension{
			ID: "hide-text-hints", Icon: icons.Close, Label: theme.Tr("隐藏文字提示", "Hide text hints"),
			OnChoose: func(int, ui.Rect) {
				s.pluginHints = textHints{}
				s.requestRedraw()
			},
		})
	}
	for i := range items {
		items[i].BeforeBuiltins = true
	}
	return items
}
