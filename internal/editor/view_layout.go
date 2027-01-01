package editor

import (
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

// Presentation belongs to this note. Freeze the slot for a whole frame so
// moving a live WebView never attaches it to two elements at once.
type viewLayout struct {
	selected, current *webEmbed
	mode              string
	width             float32
	stacked           bool
}

func (s *Session) present(c *ui.Context, e *webEmbed, mode string) {
	s.viewLayout.selected, s.viewLayout.mode = e, mode
	c.Invalidate()
}
func (s *Session) forgetPlacement(e *webEmbed) {
	if s.viewLayout.selected == e {
		s.viewLayout.selected = nil
		s.viewLayout.mode = ""
	}
	if s.viewLayout.current == e {
		s.viewLayout.current = nil
	}
}
func (s *Session) renderWithView(c *ui.Context, w float32, readOnly bool) {
	v := &s.viewLayout
	if e := v.selected; e != nil && e.preview && s.blockViews.renderers[e.language].PreviewKey != e.inline.Key {
		s.forgetPlacement(e)
		e.close()
	}
	e, mode := v.selected, v.mode
	if e == nil || s.notePreview || s.embedded || s.minimal || s.previewMedia != nil || s.webEmbedFor(e.webTarget) != e {
		v.current = nil
		s.render(c, w, readOnly)
		return
	}
	v.current = e
	draw := func() {
		if v.current == e && s.renderWebEmbed(c, e, mode) {
			s.toggleWebEmbed(e.webTarget)
			c.Invalidate()
		}
	}
	if mode == "full" {
		draw()
		return
	}
	if w <= 0 {
		w, _ = c.Size()
	}
	root := ui.Row(c.Key("view-layout")).Fill().Clip()
	if width := root.LayoutBounds().W; width > 0 {
		w = width
	}
	root.Children(func() {
		if mode == "float" {
			ui.Column(c.Key("note")).Fill().Children(func() { s.render(c, w, readOnly) })
			margin := theme.Space12
			top := margin + bui.PaperToolbarInset(c)
			ui.Column(c.Key("floating")).Absolute().Top(top).Right(margin).Width(min(520, max(1, w-2*margin))).Height(min(400, max(1, root.Bounds().H-top-margin))).ZIndex(2).Children(draw)
			return
		}
		v.stacked = w < 600
		if v.stacked {
			ui.Column(c.Key("stack")).Fill().Children(func() {
				ui.Column(c.Key("note")).Grow(1).MinHeight(0).FillWidth().Clip().Children(func() { s.render(c, w, readOnly) })
				ui.Column(c.Key("preview")).Height(max(1, root.Bounds().H*0.46)).FillWidth().Children(draw)
			})
			return
		}
		maxWidth := w - 300
		if v.width == 0 {
			v.width = min(480, w*0.46)
		}
		width := min(maxWidth, max(280, v.width))
		ui.Column(c.Key("note")).Grow(1).MinWidth(0).FillHeight().Clip().Children(func() { s.render(c, w-width, readOnly) })
		if bui.SeamlessInvertResizeHandle(c, "view-resize", &width, 280, maxWidth, min(480, w*0.46)) {
			v.width = width
			c.Invalidate()
		}
		ui.Column(c.Key("preview")).Width(width).FillHeight().Shrink(0).Padding(bui.PaperToolbarInset(c), 0, 0, 0).Children(draw)
	})
}
