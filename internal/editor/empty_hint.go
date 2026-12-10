package editor

import (
	"block/internal/model"
	"block/internal/theme"
	appUi "block/internal/ui"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type emptyHintSpec struct {
	Text     string
	MenuKeys bool
	Armed    bool
}

func (s *Session) emptyHintFor(b *model.Block, deleteArmed bool) *emptyHintSpec {
	if b == nil || b.PlainText() != "" || b.Kind == model.BlockTable || b.Kind == model.BlockImage ||
		b.Kind == model.BlockDivider || b.Kind == model.BlockCode || b.Kind == model.BlockRawHTML {
		return nil
	}
	switch b.Kind {
	case model.BlockParagraph:
		if deleteArmed {
			return &emptyHintSpec{
				Text:  theme.Tr("再次按删除键删除此行", "Press Backspace again to delete this line"),
				Armed: true,
			}
		}
		if s.minimal {
			return &emptyHintSpec{
				Text: theme.Tr("记下想法，输入 / 插入块…", "Jot an idea, type / for blocks…"),
			}
		}
		return &emptyHintSpec{
			Text:     theme.Tr("开始输入…", "Start typing…"),
			MenuKeys: true,
		}
	case model.BlockHeading1:
		return &emptyHintSpec{Text: theme.Tr("标题 1", "Heading 1")}
	case model.BlockHeading2:
		return &emptyHintSpec{Text: theme.Tr("标题 2", "Heading 2")}
	case model.BlockHeading3:
		return &emptyHintSpec{Text: theme.Tr("标题 3", "Heading 3")}
	case model.BlockHeading4:
		return &emptyHintSpec{Text: theme.Tr("标题 4", "Heading 4")}
	case model.BlockHeading5:
		return &emptyHintSpec{Text: theme.Tr("标题 5", "Heading 5")}
	case model.BlockHeading6:
		return &emptyHintSpec{Text: theme.Tr("标题 6", "Heading 6")}
	default:
		return nil
	}
}

func (s *Session) paintEmptyHintBand(wrap ui.Element, hint *emptyHintSpec, fontSize, lh float32) {
	if s.minimal || hint == nil || hint.Armed {
		return
	}
	pal := theme.Ocean()
	linePx := fontSize * lh
	bleed := s.bandBleed()
	extraH := s.scale(4)
	wrap.Draw(func(p *ui.Painter, r ui.Rect) {
		bandH := linePx + extraH
		band := ui.Rect{
			X: r.X - bleed,
			Y: r.Y + (linePx-bandH)*0.5,
			W: r.W + 2*bleed,
			H: bandH,
		}
		p.Fill(band, pal.HintBand, theme.RadiusSM)
		appUi.RecordBounds("empty-line-band", band)
	})
}

func (s *Session) renderEmptyHintRow(hint *emptyHintSpec, fontSize float32, weight int, lh float32) {
	if hint == nil {
		return
	}
	pal := theme.Ocean()
	hintCol := pal.Placeholder
	if hint.Armed {
		hintCol = pal.Danger
	}
	linePx := fontSize * lh
	// TODO(mygo 1.0): .Left(s.bandBleed()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	hintRow := ui.Row().Key("empty-hint-row").Style(style.Position(style.Absolute), style.Top(0), style.Left(s.bandBleed()), style.Right(0), style.Height(linePx), style.Align(style.Center), style.Justify(style.SpaceBetween)).IgnoreInput(true)
	hintRow.Children(func() {
		txtAttrs := []style.Attr{style.FontSize(fontSize), style.FontWeight(style.Weight(weight)), style.TextColor(hintCol), style.SingleLine(true)}
		if edFont := resolvedEditorFont(); edFont != "" {
			txtAttrs = append(txtAttrs, style.Font(edFont))
		}
		ui.Text(hint.Text).Style(txtAttrs...)
		stdW := s.standardWidth()
		availBody := stdW
		if s.viewportWidth > 0 {
			availBody = max(s.viewportWidth-s.leftContentGutter()-s.rightContentInset(), 0)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if hint.MenuKeys && min(availBody, stdW) >= s.scale(220) {
			keys := ui.Row().Key("empty-hint-menu-keys").Style(style.Align(style.Center), style.Gap(theme.Space6))
			keys.Children(func() {
				if s.minimal {
					appUi.Keycap("/")
				} else {
					for _, capLbl := range []string{"/", "、"} {
						appUi.Keycap(capLbl)
					}
					// TODO(mygo 1.0): .FontSize(s.scale(theme.FontSmall)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(hintCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(theme.Tr("菜单", "Menu")).Style(style.FontSize(s.scale(theme.FontSmall)), style.TextColor(hintCol), style.SingleLine(true))
				}
			})
			appUi.Probe(keys, "empty-hint-menu-keys")
		}
	})
}
