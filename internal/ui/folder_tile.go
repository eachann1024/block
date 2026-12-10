package ui

import (
	"unicode/utf8"

	"block/internal/icons"
	"block/internal/theme"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// FolderTileSpec describes a single folder tile in a settings grid.
type FolderTileSpec struct {
	ID, Name, FullName string
	Shown              bool
	Note               string
	OnRemove           func()
}

// FolderTileGrid renders a 3-column equal-width grid for folder tiles.
func FolderTileGrid(id string, children func()) ui.Element {
	return ui.Box().Key(id).
		Style(style.Columns(style.Repeat(theme.FolderTileColumns, style.Fr(1))), style.Gap(theme.Space12), style.Width(style.Fill)).
		Children(children)
}

// FolderTile renders a folder card with a hover/focus-revealed remove button.
func FolderTile(s FolderTileSpec) (removed bool) {
	pal := theme.Ocean()
	hovSig := ui.NewSignal(false)
	tile := ui.Column().Key(s.ID+"-tile").
		Style(style.Height(theme.FolderTileHeight), style.Width(style.Fill), style.Padding(theme.Space16), style.Justify(style.SpaceBetween), style.Radius(theme.RadiusXL))
	tile.OnHover(func(in bool) { hovSig.Set(in) })

	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		bd := g.SettingsCardBorder
		tile.Style(style.BorderWidth(theme.GlassBorderWidth), style.BorderColor(bd), style.Dynamic(func() style.Attr {
			hov := hovSig.Get()
			var bg style.Color
			if pal.Dark {
				bg = pal.Hover.Over(g.SettingsCardBG)
				if hov {
					bg = pal.Selected.Over(g.SettingsCardBG)
				}
			} else {
				bg = pal.Paper
				if hov {
					bg = pal.Hover.Over(pal.Paper)
				}
			}
			return style.Background(bg)
		}), ui.Animate(&ui.Transition{Animation: FadeColor}))
	} else {
		tile.Style(style.Background(pal.Card), style.Hover(style.Background(pal.Hover)), ui.Animate(&ui.Transition{Animation: FadeColor}))
	}

	if s.FullName != "" && (s.FullName != s.Name || utf8.RuneCountInString(s.Name) > 16) {
		RichTooltip(tile, TooltipSpec{
			Rows: []TooltipRow{{Trigger: s.FullName}},
		})
	}

	// A fully transparent button is not painted, so its probe is recorded here.
	tile.DrawOver(func(_ *ui.Painter, r ui.Rect) {
		RecordBounds(s.ID, ui.Rect{X: r.X + r.W - theme.Space8 - theme.HeightControl, Y: r.Y + theme.Space8, W: theme.HeightControl, H: theme.HeightControl})
	})

	tile.Children(func() {
		icons.Draw(icons.Folder, theme.FolderTileGlyph, pal.LitDuoIconColors(pal.Accent))
		ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Align(style.Center), style.Gap(theme.Space6)).Children(func() {
			ui.Text(s.Name).
				Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.FontWeight(style.Weight(
					theme.WeightRegular)), style.TextColor(pal.Text), style.SingleLine(true), style.MinWidth(0), style.Shrink(1), style.Ellipsis("…")).TruncateMiddle()
			if s.Shown {
				ui.Text(theme.Tr("显示", "Shown")).
					Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
						theme.WeightRegular)), style.TextColor(pal.TextSecondary), style.SingleLine(true), style.NoShrink(true))
			}
			if s.Note != "" {
				ui.Text(s.Note).
					Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
						theme.WeightRegular)), style.TextColor(pal.TextSecondary), style.SingleLine(true), style.NoShrink(true))
			}
		})
		ui.Box().Style(style.Position(style.Absolute), style.Top(theme.Space8), style.Right(theme.Space8), style.Opacity(func() float32 {
			if hovSig.Get() || tile.FocusWithin() {
				return 1
			}
			return 0
		})).Children(func() {
			del := IconButton(icons.Close, IconButtonOptions{
				ID:       s.ID,
				Size:     theme.HeightControl,
				IconSize: theme.IconInline,
				Label:    theme.Tr("移除", "Remove") + " " + s.Name,
			})
			del.OnClick(func() {
				if s.OnRemove != nil {
					s.OnRemove()
				}
			})
		})
	})
	return false
}

// FolderAddTile renders a dashed add-folder tile and optionally records its bounds into anchor.
func FolderAddTile(id, label string, anchor *ui.Rect, onClick ...func()) ui.Element {
	pal := theme.Ocean()
	btn := ui.ButtonBase().Key(id).
		Style(
			style.Height(theme.FolderTileHeight), style.Width(style.Fill), style.Padding(theme.Space16),
			style.Radius(theme.RadiusXL), style.Align(style.Center), style.Justify(style.Center),
			style.Gap(theme.Space6), style.Cursor(style.CursorPointer),
			style.Background(style.Transparent),
			style.Hover(style.Background(pal.Hover)),
			style.Pressed(style.Background(pal.Selected)),
			ui.Animate(&ui.Transition{Animation: FadeColor}),
		).
		Label(label)
	if len(onClick) > 0 && onClick[0] != nil {
		fn := onClick[0]
		btn.OnClick(fn)
	}

	// One DrawOver per element: dashed border, probe bounds, and optional menu anchor.
	btn.DrawOver(func(p *ui.Painter, r ui.Rect) {
		p.StrokeDashed(r, pal.BtnBorder, theme.RadiusXL, 1)
		RecordBounds(id, r)
		if anchor != nil {
			*anchor = r
		}
	})

	btn.Children(func() {
		icons.DrawAnimated(icons.Plus, theme.IconAction, pal.DuoIconColors(pal.Accent), false)
		ui.Text(theme.Tr("添加", "Add")).
			Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.FontWeight(style.Weight(
				theme.WeightControl)), style.TextColor(pal.Accent), style.SingleLine(true))
	})
	return btn
}

// FolderInputTile renders an inline folder-name input tile and returns the TextInput element.
func FolderInputTile(id string, draft *string, placeholder, label string) *ui.TextInputElement {
	pal := theme.Ocean()
	var in *ui.TextInputElement
	initial := ""
	if draft != nil {
		initial = *draft
	}
	sig := ui.NewSignal(initial)
	ui.Column().Key(id+"-tile").
		Style(style.Height(theme.FolderTileHeight), style.Width(style.Fill), style.Padding(theme.Space16), style.Justify(style.SpaceBetween), style.Radius(theme.RadiusXL), style.Background(pal.Card), style.BorderWidth(1), style.BorderColor(pal.Accent)).
		Children(func() {
			icons.Draw(icons.Folder, theme.FolderTileGlyph, pal.LitDuoIconColors(pal.Accent))
			// Unstyled input: the tile itself is the field frame.
			in = ui.TextInputBase(sig).Placeholder(placeholder)
			if draft != nil {
				in.OnChange(func() {
					v := sig.Peek()
					if *draft != v {
						*draft = v
					}
				})
			}
			in.Key(id).
				Style(style.PlaceholderColor(pal.Placeholder), style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.Text), style.CaretColor(pal.Accent), style.Height(theme.LineBody), style.Padding(0), style.Width(style.Fill), style.MinWidth(0)).Label(label).
				FocusRing(false).
				AutoFocus()
			InputEditMenu(in.Element)
			Probe(in.Element, id)
		})
	return in
}
