package ui

import (
	"block/internal/icons"
	"block/internal/theme"

	"github.com/egoist/mygo/ui"
)

// FolderTileSpec describes a single folder tile in a settings grid.
type FolderTileSpec struct {
	ID, Name, FullName string
	Shown              bool
	Note               string
}

// Keep the name and its status legible beside one another even in narrow
// settings panes. The viewport alone does not account for a docked sidebar.
func FolderTileGrid(c *ui.Context, id string, children func()) ui.Element {
	grid := ui.Grid(c.Key(id)).Gap(theme.Space12).FillWidth()
	columns := func(width float32) int {
		const minTile = 128
		return min(theme.FolderTileColumns, max(1, int((width+theme.Space12)/(minTile+theme.Space12))))
	}
	width := grid.LayoutBounds().W
	if width <= 0 {
		width, _ = c.Size()
	}
	n := columns(width)
	svc := c.Services()
	grid.DrawOver(func(_ *ui.Painter, bounds ui.Rect) {
		if bounds.W > 0 && columns(bounds.W) != n {
			svc.Invalidate()
		}
	})
	return grid.Columns(n).Children(children)
}

// FolderTile renders a folder card with a hover/focus-revealed remove button.
func FolderTile(c *ui.Context, s FolderTileSpec) (removed bool) {
	pal := theme.Ocean()
	tile := ui.Column(c.Key(s.ID + "-tile")).
		Height(theme.FolderTileHeight).
		FillWidth().
		Padding(theme.Space16).
		Justify(ui.SpaceBetween).
		Radius(theme.RadiusXL)

	hov := tile.Hovered()
	n := pal.SettingsNeutral()
	bg := n.SlipBG
	bd := n.SlipBorder
	hasBorder := true
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		bd = g.SettingsCardBorder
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
		tile.Border(theme.GlassBorderWidth, bd)
	} else {
		if hov {
			bg = n.SlipHoverBG
		}
		tile.Border(1, bd)
	}
	AnimateSurfaceColors(tile, bg, bd, hasBorder)

	if s.FullName != "" {
		WrappedTooltip(c, tile, s.FullName)
	}

	removeOpacity := float32(0)
	if hov || tile.FocusWithin() {
		removeOpacity = 1
	}

	// A fully transparent button is not painted, so its probe is recorded here.
	tile.DrawOver(func(_ *ui.Painter, r ui.Rect) {
		RecordBounds(s.ID, ui.Rect{X: r.X + r.W - theme.Space8 - theme.HeightControl, Y: r.Y + theme.Space8, W: theme.HeightControl, H: theme.HeightControl})
	})

	tile.Children(func() {
		icons.Draw(c, icons.Folder, theme.FolderTileGlyph, pal.LitDuoIconColors(pal.Accent))
		ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(theme.Space6).Children(func() {
			ui.Text(c.Key("ft-name"), s.Name).
				FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).
				FontWeight(theme.WeightRegular).TextColor(pal.Text).
				SingleLine().MinWidth(0).Shrink(1).Ellipsis("…").TruncateMiddle()
			if s.Shown {
				ui.Text(c.Key("ft-shown"), theme.Tr("显示", "Shown")).
					FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
					FontWeight(theme.WeightRegular).TextColor(pal.TextSecondary).
					SingleLine().Shrink(0)
			}
			if s.Note != "" {
				ui.Text(c.Key("ft-note"), s.Note).
					FontSize(theme.FontSmall).FixedLineHeight(theme.LineSmall).
					FontWeight(theme.WeightRegular).TextColor(pal.TextSecondary).
					SingleLine().Shrink(0)
			}
		})
		ui.Box(c).Absolute().Top(theme.Space8).Right(theme.Space8).Opacity(removeOpacity).Children(func() {
			del := IconButton(c, icons.Close, IconButtonOptions{
				ID:       s.ID,
				Size:     theme.HeightControl,
				IconSize: theme.IconInline,
				Label:    theme.Tr("移除", "Remove") + " " + s.Name,
			})
			if del.Clicked() {
				removed = true
			}
		})
	})
	return removed
}

// FolderAddTile renders a dashed add-folder tile and optionally records its bounds into anchor.
func FolderAddTile(c *ui.Context, id, label string, anchor *ui.Rect) (clicked bool) {
	pal := theme.Ocean()
	btn := ui.ButtonBase(c.Key(id)).
		Height(theme.FolderTileHeight).
		FillWidth().
		Padding(theme.Space16).
		Radius(theme.RadiusXL).
		Center().
		Gap(theme.Space6).
		Cursor(ui.CursorPointer).
		Label(label)

	hov := btn.Hovered()
	prs := btn.Pressed()
	bg := ui.Transparent
	if prs {
		bg = pal.Selected
	} else if hov {
		bg = pal.Hover
	}
	AnimateSurfaceColors(btn, bg, ui.Transparent, false)

	// One DrawOver per element: dashed border, probe bounds, and optional menu anchor.
	btn.DrawOver(func(p *ui.Painter, r ui.Rect) {
		p.StrokeDashed(r, pal.SettingsNeutral().SlipAddBorder, theme.RadiusXL, 1)
		RecordBounds(id, r)
		if anchor != nil {
			*anchor = r
		}
	})

	btn.Children(func() {
		icons.DrawAnimated(c, icons.Plus, theme.IconAction, pal.DuoIconColors(pal.Accent), hov || prs)
		ui.Text(c, theme.Tr("添加", "Add")).
			FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).
			FontWeight(theme.WeightControl).TextColor(pal.Accent).
			SingleLine()
	})
	return btn.Clicked()
}

// FolderInputTile renders an inline folder-name input tile and returns the TextInput element.
func FolderInputTile(c *ui.Context, id string, draft *string, placeholder, label string) ui.Element {
	pal := theme.Ocean()
	var in ui.Element
	ui.Column(c.Key(id+"-tile")).
		Height(theme.FolderTileHeight).
		FillWidth().
		Padding(theme.Space16).
		Justify(ui.SpaceBetween).
		Radius(theme.RadiusXL).
		Background(pal.Card).
		Border(1, pal.Accent).
		Children(func() {
			icons.Draw(c, icons.Folder, theme.FolderTileGlyph, pal.LitDuoIconColors(pal.Accent))
			// Unstyled input: the tile itself is the field frame.
			in = ui.TextInputBase(c.Key(id), draft).
				Placeholder(placeholder).
				PlaceholderColor(pal.Placeholder).
				Label(label).
				FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).
				TextColor(pal.Text).CaretColor(pal.Accent).
				Height(theme.LineBody).Padding(0).FocusRing(false).
				FillWidth().MinWidth(0).AutoFocus()
			InputEditMenu(in)
			Probe(in, id)
		})
	return in
}
