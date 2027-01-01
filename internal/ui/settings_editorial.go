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

// PaintEditorialGlyph renders crisp geometric 12-14px bare line icons for
// Settings rows and segmented controls without adding SVG files.
func PaintEditorialGlyph(p *ui.Painter, r ui.Rect, kind string, fg ui.Color) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	s := min(r.W, r.H)
	ox, oy := r.X+(r.W-s)/2, r.Y+(r.H-s)/2
	sw := max(float32(1.15), s*0.095)
	pt := func(x, y float32) (float32, float32) { return ox + x*s/16, oy + y*s/16 }
	rc := func(x, y, w, h float32) ui.Rect { return ui.Rect{X: ox + x*s/16, Y: oy + y*s/16, W: w * s / 16, H: h * s / 16} }

	switch kind {
	case "monitor":
		p.Stroke(rc(2, 3, 12, 8), fg, s*0.1, sw)
		x1, y1 := pt(6, 13.5)
		x2, y2 := pt(10, 13.5)
		p.Line(x1, y1, x2, y2, sw, fg)
		x1, y1 = pt(8, 11)
		x2, y2 = pt(8, 13.5)
		p.Line(x1, y1, x2, y2, sw, fg)
	case "sun":
		p.Fill(rc(5.5, 5.5, 5, 5), fg.Alpha(0.22), s*0.2)
		p.Stroke(rc(5.5, 5.5, 5, 5), fg, s*0.2, sw)
		for _, seg := range [][4]float32{
			{8, 1.8, 8, 3.6}, {8, 12.4, 8, 14.2}, {1.8, 8, 3.6, 8}, {12.4, 8, 14.2, 8},
			{3.6, 3.6, 4.8, 4.8}, {11.2, 11.2, 12.4, 12.4}, {12.4, 3.6, 11.2, 4.8}, {4.8, 11.2, 3.6, 12.4},
		} {
			x1, y1 := pt(seg[0], seg[1])
			x2, y2 := pt(seg[2], seg[3])
			p.Line(x1, y1, x2, y2, sw, fg)
		}
	case "moon":
		var mp ui.Path
		x0, y0 := pt(10.6, 2.6)
		mp.MoveTo(x0, y0)
		cx, cy := pt(2.2, 5.8)
		px, py := pt(5.8, 12.2)
		mp.QuadTo(cx, cy, px, py)
		cx, cy = pt(10.4, 14.4)
		px, py = pt(13.4, 9.6)
		mp.QuadTo(cx, cy, px, py)
		cx, cy = pt(8.2, 10.6)
		px, py = pt(8.2, 6.2)
		mp.QuadTo(cx, cy, px, py)
		cx, cy = pt(8.2, 3.8)
		mp.QuadTo(cx, cy, x0, y0)
		p.FillPath(mp.Close(), fg.Alpha(0.26))
		p.StrokePath(&mp, sw, fg)
	case "dot":
		p.Fill(rc(5.75, 5.75, 4.5, 4.5), fg, 2.25*s/16)
	case "pause":
		x1, y1 := pt(5.8, 4)
		x2, y2 := pt(5.8, 12)
		p.Line(x1, y1, x2, y2, sw, fg)
		x1, y1 = pt(10.2, 4)
		x2, y2 = pt(10.2, 12)
		p.Line(x1, y1, x2, y2, sw, fg)
	case "wind":
		var w1 ui.Path
		x, y := pt(2, 6)
		w1.MoveTo(x, y)
		x, y = pt(9.8, 6)
		w1.LineTo(x, y)
		cx, cy := pt(12.2, 6)
		px, py := pt(10.6, 3.8)
		w1.QuadTo(cx, cy, px, py)
		p.StrokePath(&w1, sw, fg)
		var w2 ui.Path
		x, y = pt(2, 9.5)
		w2.MoveTo(x, y)
		x, y = pt(12.4, 9.5)
		w2.LineTo(x, y)
		cx, cy = pt(14.4, 9.5)
		px, py = pt(12.4, 12.2)
		w2.QuadTo(cx, cy, px, py)
		p.StrokePath(&w2, sw, fg)
		x1, y1 := pt(2, 12.5)
		x2, y2 := pt(7.2, 12.5)
		p.Line(x1, y1, x2, y2, sw, fg)
	case "glass":
		p.Stroke(rc(2.2, 3, 8.2, 7), fg, s*0.1, sw)
		p.Fill(rc(5.6, 6, 8.2, 7), fg.Alpha(0.18), s*0.1)
		p.Stroke(rc(5.6, 6, 8.2, 7), fg, s*0.1, sw)
	case "globe":
		p.Stroke(rc(2.5, 2.5, 11, 11), fg, s*0.4, sw)
		p.Stroke(rc(5.6, 2.5, 4.8, 11), fg, s*0.4, sw*0.88)
		x1, y1 := pt(2.8, 8)
		x2, y2 := pt(13.2, 8)
		p.Line(x1, y1, x2, y2, sw*0.88, fg)
	case "palette":
		p.Fill(rc(2.4, 2.8, 11.2, 10.4), fg.Alpha(0.14), s*0.36)
		p.Stroke(rc(2.4, 2.8, 11.2, 10.4), fg, s*0.36, sw)
		for _, dot := range [][2]float32{{5.6, 7.2}, {8, 5.4}, {10.4, 7.2}} {
			p.Fill(rc(dot[0]-0.9, dot[1]-0.9, 1.8, 1.8), fg, s*0.1)
		}
	case "lh":
		for _, ly := range [3]float32{4.2, 8, 11.8} {
			x1, y1 := pt(6.8, ly)
			x2, y2 := pt(13.4, ly)
			p.Line(x1, y1, x2, y2, sw, fg)
		}
		x1, y1 := pt(3.5, 3.2)
		x2, y2 := pt(3.5, 12.8)
		p.Line(x1, y1, x2, y2, sw, fg)
		xa, ya := pt(2.2, 4.6)
		xb, yb := pt(4.8, 4.6)
		p.Line(xa, ya, x1, y1, sw*0.9, fg)
		p.Line(xb, yb, x1, y1, sw*0.9, fg)
		xc, yc := pt(2.2, 11.4)
		xd, yd := pt(4.8, 11.4)
		p.Line(xc, yc, x2, y2, sw*0.9, fg)
		p.Line(xd, yd, x2, y2, sw*0.9, fg)
	case "expand":
		x1, y1 := pt(2.4, 8)
		x2, y2 := pt(13.6, 8)
		p.Line(x1, y1, x2, y2, sw, fg)
		xa, ya := pt(4.9, 5.4)
		xb, yb := pt(4.9, 10.6)
		p.Line(xa, ya, x1, y1, sw, fg)
		p.Line(xb, yb, x1, y1, sw, fg)
		xc, yc := pt(11.1, 5.4)
		xd, yd := pt(11.1, 10.6)
		p.Line(xc, yc, x2, y2, sw, fg)
		p.Line(xd, yd, x2, y2, sw, fg)
	case "branch":
		p.Stroke(rc(2.8, 2.4, 3.6, 3.6), fg, 1.8*s/16, sw)
		p.Stroke(rc(9.6, 4.2, 3.6, 3.6), fg, 1.8*s/16, sw)
		p.Stroke(rc(2.8, 10.0, 3.6, 3.6), fg, 1.8*s/16, sw)
		x1, y1 := pt(4.6, 6.0)
		x2, y2 := pt(4.6, 10.0)
		p.Line(x1, y1, x2, y2, sw, fg)
		var bp ui.Path
		x1, y1 = pt(9.6, 6.0)
		bp.MoveTo(x1, y1)
		cx, cy := pt(6.3, 6.2)
		px, py := pt(4.6, 9.2)
		bp.QuadTo(cx, cy, px, py)
		p.StrokePath(&bp, sw, fg)
	case "chart":
		x1, y1 := pt(2.6, 12.8)
		x2, y2 := pt(13.4, 12.8)
		p.Line(x1, y1, x2, y2, sw, fg)
		for _, bar := range [3][2]float32{{4.8, 7.6}, {8, 4.4}, {11.2, 8.6}} {
			bx, by := pt(bar[0], bar[1])
			_, bbot := pt(bar[0], 11.4)
			p.Line(bx, by, bx, bbot, sw*1.15, fg)
		}
	case "layout":
		p.Stroke(rc(2.2, 2.8, 11.6, 10.4), fg, s*0.12, sw)
		x1, y1 := pt(6, 2.8)
		x2, y2 := pt(6, 13.2)
		p.Line(x1, y1, x2, y2, sw, fg)
	}
}

// EditorialGlyphBox renders a compact ui.Box painted with PaintEditorialGlyph.
func EditorialGlyphBox(c *ui.Context, kind string, size float32, fg ui.Color) ui.Element {
	return ui.Box(c).Size(size, size).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		PaintEditorialGlyph(p, r, kind, fg)
	})
}
