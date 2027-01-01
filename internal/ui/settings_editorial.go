package ui

import (
	"math"

	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

// EditorialSettingsMetrics holds layout metrics shared by the Scheme 4
// Settings views.
const (
	EditorialMountainHeight float32 = 176
	EditorialPostcardHeight float32 = 96
	EditorialFlagW          float32 = 14
	EditorialFlagH          float32 = 10
	EditorialDotSize        float32 = 4
	EditorialTwoColMinW     float32 = 600
	EditorialPigmentH       float32 = 32
	EditorialSwatchSize     float32 = 10
)

// PaintEditorialBackdrop renders the Scheme 4 ("山海画卷") pine-ink / raw-paper
// gradient, corner accent haze, and layered misty mountain silhouettes.
// Falls back to a flat calibrated canvas under high-contrast mode.
func PaintEditorialBackdrop(p *ui.Painter, r ui.Rect, pal theme.Palette, highContrast bool) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	ed := pal.Editorial()
	if highContrast {
		p.Fill(r, ed.CanvasMid, 0)
		return
	}
	p.FillGradient(r, ui.LinearGradient{
		Angle: 165,
		Stops: []ui.GradientStop{
			{At: 0, Color: ed.CanvasTop},
			{At: 0.6, Color: ed.CanvasMid},
			{At: 1, Color: ed.CanvasBot},
		},
	}, 0)

	glowRad := max(r.W*0.48, 280)
	gx, gy := r.X+r.W*0.85, r.Y+r.H*0.92
	p.Clip(r, 0, func() {
		p.FillRadialGradient(ui.Rect{X: gx - glowRad, Y: gy - glowRad, W: 2 * glowRad, H: 2 * glowRad}, ui.RadialGradient{
			Radius: glowRad,
			Stops: []ui.GradientStop{
				{At: 0, Color: ed.Glow},
				{At: 0.68, Color: ed.Glow.Alpha(0)},
				{At: 1, Color: ed.Glow.Alpha(0)},
			},
		}, glowRad)

		// Layered misty mountain silhouettes anchored cleanly along the bottom.
		mh := min(EditorialMountainHeight, r.H*0.36)
		y0 := r.Y + r.H - mh
		sx, sy := r.W/760, mh/156
		pt := func(x, y float32) (float32, float32) {
			return r.X + x*sx, y0 + y*sy
		}
		var far ui.Path
		x, y := pt(0, 92)
		far.MoveTo(x, y)
		cx, cy := pt(120, 42)
		px, py := pt(260, 90)
		far.QuadTo(cx, cy, px, py)
		cx, cy = pt(400, 128)
		px, py = pt(540, 60)
		far.QuadTo(cx, cy, px, py)
		cx, cy = pt(650, 24)
		px, py = pt(760, 98)
		far.QuadTo(cx, cy, px, py)
		p.FillPath(far.LineTo(r.X+r.W, r.Y+r.H).LineTo(r.X, r.Y+r.H).Close(), ed.MountainFar)

		var near ui.Path
		x, y = pt(0, 118)
		near.MoveTo(x, y)
		cx, cy = pt(180, 78)
		px, py = pt(340, 114)
		near.QuadTo(cx, cy, px, py)
		cx, cy = pt(540, 146)
		px, py = pt(760, 88)
		near.QuadTo(cx, cy, px, py)
		near.LineTo(r.X+r.W, r.Y+r.H).LineTo(r.X, r.Y+r.H).Close()
		p.FillPath(&near, ed.MountainNear)
	})
}

// SettingsEditorialSeal draws the compact seal-stamp pill ("松烟夜" / "生宣昼").
func SettingsEditorialSeal(c *ui.Context, text string) ui.Element {
	pal := theme.Ocean()
	ed := pal.Editorial()
	el := ui.Row(c).Padding(theme.Space2, theme.Space8).AlignItems(ui.Center).
		Radius(theme.RadiusXS).Background(ed.SealBG).Border(1, ed.SealBorder).Shrink(0)
	el.Children(func() {
		ui.Text(c, text).Font(theme.EditorialSerifFont()).
			FontSize(theme.FontMeta).FixedLineHeight(theme.LineMeta).
			FontWeight(theme.WeightControl).TextColor(ed.SealFG).SingleLine()
	})
	return el
}

// SettingsEditorialHeader draws a serif display title, concise muted subtitle,
// optional trailing control slot, and bottom editorial hairline rule.
func SettingsEditorialHeader(c *ui.Context, title, subtitle string, trailing func()) ui.Element {
	pal := theme.Ocean()
	ed := pal.Editorial()
	hdr := ui.Row(c).FillWidth().MinWidth(0).Wrap().
		AlignItems(ui.End).Justify(ui.SpaceBetween).Gap(theme.Space12).
		Padding(0, 0, theme.Space12, 0).
		BorderWidth(0, 0, 1, 0).BorderColor(ed.RuleLine)
	hdr.Children(func() {
		ui.Column(c).MinWidth(0).Shrink(1).Gap(theme.Space4).Children(func() {
			FadeText(c, title).Font(theme.EditorialSerifFont()).
				FontSize(theme.FontPage).FixedLineHeight(theme.LinePage).
				FontWeight(theme.WeightControl).TextColor(pal.Text).MinWidth(0)
			if subtitle != "" {
				ControlText(c, subtitle, theme.FontSmall, theme.LineSmall, theme.WeightRegular).
					TextColor(pal.TextSecondary).MinWidth(0)
			}
		})
		if trailing != nil {
			ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(theme.Space8).Children(trailing)
		}
	})
	return hdr
}

// SettingsEditorialSectionRule draws a section header row with optional leading
// icon and trailing badge/action above a delicate hairline divider.
func SettingsEditorialSectionRule(c *ui.Context, leading func(), title string, trailing func()) ui.Element {
	pal := theme.Ocean()
	ed := pal.Editorial()
	hdr := ui.Row(c).FillWidth().MinWidth(0).
		AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(theme.Space8).
		Padding(0, 0, theme.Space6, 0).
		BorderWidth(0, 0, 1, 0).BorderColor(ed.RuleLine)
	hdr.Children(func() {
		ui.Row(c).MinWidth(0).Shrink(1).AlignItems(ui.Center).Gap(theme.Space6).Children(func() {
			if leading != nil {
				leading()
			}
			FadeControlText(c, title, theme.FontSmall, theme.LineSmall, theme.WeightControl).
				TextColor(pal.TextSecondary).MinWidth(0).Shrink(1)
		})
		if trailing != nil {
			ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(theme.Space6).Children(trailing)
		}
	})
	return hdr
}

// SettingsEditorialRow draws a single-line hairline-separated settings row
// with an optional leading icon slot.
func SettingsEditorialRow(c *ui.Context, leading func(), label string, divider bool, control func()) ui.Element {
	pal := theme.Ocean()
	ed := pal.Editorial()
	row := ui.Row(c).FillWidth().MinWidth(0).MinHeight(theme.SettingsRowHeight).
		Wrap().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(theme.Space10).PaddingY(theme.Space6)
	if divider {
		row.BorderWidth(0, 0, 1, 0).BorderColor(ed.RuleLine)
	}
	return row.Children(func() {
		ui.Row(c).MinWidth(0).Shrink(1).AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
			if leading != nil {
				leading()
			}
			ControlText(c, label, theme.FontBody, theme.LineBody, theme.WeightRegular).
				TextColor(pal.Text).MinWidth(0).Shrink(1)
		})
		ui.Row(c).Shrink(0).MinWidth(0).AlignItems(ui.Center).Justify(ui.End).Gap(theme.Space8).Children(control)
	})
}

// SettingsEditorialRowStacked places the label above a full-width control
// (used for 3-option segmented controls inside half-width columns so neither
// Chinese nor English labels ever clip).
func SettingsEditorialRowStacked(c *ui.Context, leading func(), label string, divider bool, control func()) ui.Element {
	pal := theme.Ocean()
	ed := pal.Editorial()
	col := ui.Column(c).FillWidth().MinWidth(0).Gap(theme.Space6).PaddingY(theme.Space8)
	if divider {
		col.BorderWidth(0, 0, 1, 0).BorderColor(ed.RuleLine)
	}
	return col.Children(func() {
		if label != "" || leading != nil {
			ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(theme.Space6).Children(func() {
				if leading != nil {
					leading()
				}
				if label != "" {
					ControlText(c, label, theme.FontSmall, theme.LineSmall, theme.WeightControl).
						TextColor(pal.TextSecondary).MinWidth(0).Shrink(1)
				}
			})
		}
		control()
	})
}

// PaintFlagBadge paints a crisp 14x10 vector CN or US flag badge inside r.
func PaintFlagBadge(p *ui.Painter, r ui.Rect, zh bool, pal theme.Palette) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	ed := pal.Editorial()
	rad := float32(2)
	p.Clip(r, rad, func() {
		if zh {
			p.Fill(r, ed.FlagCNRed, 0)
			// Minimal 5-star cluster.
			star := func(cx, cy, rad float32) {
				var sp ui.Path
				for i := range 10 {
					ang := -math.Pi/2 + float64(i)*math.Pi/5
					rr := rad
					if i%2 == 1 {
						rr = rad * 0.42
					}
					px := r.X + cx*r.W + float32(math.Cos(ang))*rr
					py := r.Y + cy*r.H + float32(math.Sin(ang))*rr
					if i == 0 {
						sp.MoveTo(px, py)
					} else {
						sp.LineTo(px, py)
					}
				}
				p.FillPath(sp.Close(), ed.FlagCNGold)
			}
			star(0.22, 0.30, r.H*0.18)
			for _, pt := range [][2]float32{{0.37, 0.16}, {0.43, 0.25}, {0.42, 0.38}, {0.36, 0.47}} {
				p.Fill(ui.Rect{X: r.X + pt[0]*r.W - 0.65, Y: r.Y + pt[1]*r.H - 0.65, W: 1.3, H: 1.3}, ed.FlagCNGold, 0.65)
			}
			return
		}
		p.Fill(r, ed.FlagUSWhite, 0)
		stripeH := r.H / 11
		for i := 0; i < 11; i += 2 {
			p.Fill(ui.Rect{X: r.X, Y: r.Y + float32(i)*stripeH, W: r.W, H: stripeH}, ed.FlagUSRed, 0)
		}
		canton := ui.Rect{X: r.X, Y: r.Y, W: r.W * 0.46, H: r.H * 0.55}
		p.Fill(canton, ed.FlagUSBlue, 0)
		for row := range 3 {
			for col := range 3 {
				dx := canton.X + (float32(col)+0.75)*(canton.W/3.5)
				dy := canton.Y + (float32(row)+0.75)*(canton.H/3.5)
				p.Fill(ui.Rect{X: dx - 0.6, Y: dy - 0.6, W: 1.2, H: 1.2}, ed.FlagUSWhite, 0.6)
			}
		}
	})
	p.Stroke(r, pal.Hairline, rad, 0.5)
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

// PaintEditorialGlyph renders crisp geometric 12-14px line icons used across
// the Scheme 4 Settings rows and segmented controls without adding SVG files.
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
		p.FillPath(mp.Close(), fg.Alpha(0.28))
		p.StrokePath(&mp, sw, fg)
	case "dot":
		p.Fill(rc(5.8, 5.8, 4.4, 4.4), fg.Alpha(0.45), s*0.2)
		p.Stroke(rc(5.8, 5.8, 4.4, 4.4), fg, s*0.2, sw)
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
	case "branch":
		p.Stroke(rc(3, 2.6, 3.2, 3.2), fg, s*0.2, sw)
		p.Stroke(rc(9.8, 4.4, 3.2, 3.2), fg, s*0.2, sw)
		p.Stroke(rc(3, 10.2, 3.2, 3.2), fg, s*0.2, sw)
		x1, y1 := pt(4.6, 5.8)
		x2, y2 := pt(4.6, 10.2)
		p.Line(x1, y1, x2, y2, sw, fg)
		var bp ui.Path
		x1, y1 = pt(9.8, 6)
		bp.MoveTo(x1, y1)
		cx, cy := pt(6.4, 6.2)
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

// EditorialNavActiveSurface applies the fading accent wash and crisp left ink
// dot on the selected Settings sidebar row.
func EditorialNavActiveSurface(btn ui.Element, pal theme.Palette) {
	ed := pal.Editorial()
	btn.Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillGradient(r, ui.LinearGradient{
			Angle: 90,
			Stops: []ui.GradientStop{
				{At: 0, Color: ed.NavActiveStart},
				{At: 1, Color: ed.NavActiveStart.Alpha(0)},
			},
		}, theme.RadiusSM)
		dot := EditorialDotSize
		p.Fill(ui.Rect{X: r.X + theme.Space2, Y: r.Y + (r.H-dot)/2, W: dot, H: dot}, ed.NavDot, dot/2)
	})
}
