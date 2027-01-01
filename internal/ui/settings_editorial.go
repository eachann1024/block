package ui

import (
	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

// SettingsCardSurface applies the quiet neutral rounded card surface used by
// solid/Vellum Settings sections so grouped rows read cleanly against the canvas.
func SettingsCardSurface(el ui.Element) ui.Element {
	n := theme.Ocean().SettingsNeutral()
	return el.Radius(theme.RadiusMenuG).Background(n.CardBG).Border(1, n.CardBorder)
}

// SettingsIconRow renders "icon label …… control" on a hairline-separated
// settings card row using bare line icons (no box chrome).
func SettingsIconRow(c *ui.Context, leading func(), label string, control func()) ui.Element {
	pal := theme.Ocean()
	return WrappingSettingsRow(ui.Row(c)).Children(func() {
		ui.Row(c).MinWidth(0).Shrink(1).AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
			if leading != nil {
				leading()
			}
			ControlText(c, label, theme.FontBody, theme.LineBody, theme.WeightRegular).
				TextColor(pal.Text).MinWidth(0).Shrink(1)
		})
		ui.Row(c).Grow(1).MinWidth(0).Wrap().Justify(ui.End).AlignItems(ui.Center).Gap(theme.Space12).Children(control)
	})
}

// PaintLineHeightBars draws 3 horizontal line-spacing bars for tight (0),
// standard (1), or relaxed (2) line-height options.
func PaintLineHeightBars(p *ui.Painter, r ui.Rect, mode int, fg ui.Color) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	gap := float32(2.8)
	if mode == 0 {
		gap = 1.6
	} else if mode == 2 {
		gap = 4.0
	}
	bh := float32(1.3)
	total := 3*bh + 2*gap
	y := r.Y + (r.H-total)/2
	for i, frac := range [3]float32{1.0, 0.80, 0.58} {
		p.Fill(ui.Rect{X: r.X, Y: y + float32(i)*(bh+gap), W: r.W * frac, H: bh}, fg, bh/2)
	}
}
