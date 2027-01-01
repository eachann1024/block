package editor

import (
	"slices"

	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

// Only page-local dimensions in logical pixels cross the plugin boundary.
type InlineLayout struct {
	Placement string `json:"placement"`
	Stacked   bool   `json:"stacked"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Available struct {
		X      int `json:"x"`
		Y      int `json:"y"`
		Width  int `json:"width"`
		Height int `json:"height"`
	} `json:"available"`
}

func (s *Session) inlineLayout(c *ui.Context, mode string, r ui.Rect) InlineLayout {
	layout := InlineLayout{Placement: mode, Stacked: mode == "side" && s.viewLayout.stacked, Width: int(r.W), Height: int(r.H)}
	visible := r
	if mode == "" {
		layout.Placement = "inline"
		vp := s.scrollRect
		top := min(vp.H, bui.PaperToolbarInset(c))
		vp.Y += top
		vp.H -= top
		visible.X, visible.Y = max(r.X, vp.X), max(r.Y, vp.Y)
		visible.W = min(r.X+r.W, vp.X+vp.W) - visible.X
		visible.H = min(r.Y+r.H, vp.Y+vp.H) - visible.Y
	}
	if visible.W > 0 && visible.H > 0 {
		layout.Available.X = int(visible.X - r.X)
		layout.Available.Y = int(visible.Y - r.Y)
		layout.Available.Width = int(visible.W)
		layout.Available.Height = int(visible.H)
	}
	return layout
}

// Only offline plugin pages implement this. Never attach a bridge to a website.
type interactivePage interface {
	UpdateInline(*ui.Context, InlineLayout) (request, failure, suggestion string)
}

func (s *Session) renderMountedPage(c *ui.Context, e *webEmbed, mode string, r ui.Rect) {
	page, ok := e.page.(interactivePage)
	if !ok || r.W <= 0 || r.H <= 0 {
		e.page.Render(c)
		return
	}
	layout := s.inlineLayout(c, mode, r)
	request, failure, suggestion := page.UpdateInline(c, layout)
	if failure != "" {
		// The fallback has no live document to forward an unhandled Esc.
		// Beside and floating views still share the keyboard with the note.
		if mode == "full" && s.viewLayout.selected == e && s.viewLayout.mode == mode &&
			!s.hasBlockingOverlay() && !s.isAnyInputComposing() && !c.FocusTakesText() &&
			s.host.(webEmbedHost).WebNoteActive(s) && c.Shortcut(0, ui.KeyEscape) && !c.ShortcutRepeated() {
			s.present(c, nil, "")
			s.EnsureEditorFocus()
		}
		s.renderInlineFailure(c, e, layout, failure, suggestion)
		return
	}
	if request != "" && !s.hasMenuPopupOpen() && e.page.Focused(c) && c.WindowActive() && layout.Available.Width > 0 && layout.Available.Height > 0 &&
		s.host.(webEmbedHost).WebNoteActive(s) && s.webEmbedFor(e.webTarget) == e &&
		((mode == "" && s.viewLayout.selected == nil) || (mode != "" && s.viewLayout.selected == e && s.viewLayout.mode == mode)) {
		if request == "exit" {
			s.present(c, nil, "")
			s.EnsureEditorFocus()
		} else if slices.Contains(e.inline.Placements, request) {
			s.present(c, e, request)
		}
	}
	e.page.Render(c)
}

func (s *Session) renderInlineFailure(c *ui.Context, e *webEmbed, layout InlineLayout, failure, suggestion string) {
	message := theme.Tr("插件视图不可用", "View unavailable")
	switch failure {
	case "input":
		message = theme.Tr("无法解析内容", "Cannot parse the input")
	case "load":
		message = theme.Tr("预览加载失败", "Preview failed to load")
	case "render":
		message = theme.Tr("无法绘制预览", "Cannot render preview")
	}
	if suggestion == "source" && e.language != "" {
		message += theme.Tr("，请检查源码", ". Check the source.")
	} else if suggestion == "retry" {
		message += theme.Tr("，请重试", ". Try again.")
	}
	ui.Text(c, message).FontSize(theme.FontBody).TextColor(theme.Ocean().TextSecondary).MaxWidth(float32(layout.Width))
	ui.Row(c.Key("recover")).MaxWidth(float32(layout.Width)).Wrap().Justify(ui.Center).Gap(theme.Space8).PaddingY(theme.Space8).Children(func() {
		if bui.ActionButton(c, "retry", theme.Tr("重试", "Retry"), nil, bui.ButtonSecondary, false).Clicked() {
			e.close()
			c.Invalidate()
		}
		if e.language != "" && bui.ActionButton(c, "source", theme.Tr("查看源码", "View source"), nil, bui.ButtonSecondary, false).Clicked() {
			idx := s.blockIndexByID(e.id)
			if idx >= 0 && e.matches(&s.doc.Blocks[idx]) {
				s.present(c, nil, "")
				s.doc.Blocks[idx].ShowSource = true
				s.codeFrameBlock = 0
				s.persistCodeShowSource()
				s.virtIndex = nil
				if e.preview {
					e.close()
				} else {
					s.toggleWebEmbed(e.webTarget)
				}
				s.jumpTo(idx, -1, -1)
			}
		}
	})
}
