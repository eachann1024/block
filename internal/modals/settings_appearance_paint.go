package modals

import (
	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

// Each tile frames the top-left corner of a window at half size, where the
// two shells differ. Content uses language-neutral skeleton bars so layout,
// selection and accent colors read at a glance.
const (
	themeTileScale  float32 = 0.5
	themeTileHeight float32 = 136
	themeSideWidth  float32 = 200
)

func paintThemeTile(p *ui.Painter, r ui.Rect, choice theme.SkinChoice, dark bool, deco model.BrandDeco) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	if paintEditorialPostcard(p, r, choice, dark) {
		return
	}
	s := theme.PreviewSkin(dark, choice.Skin)
	glass := choice.Skin == nil || choice.Skin.ShellStyle != "solid"
	if choice.Skin != nil && choice.Skin.UI.Sidebar.Scene != "" {
		deco.Mode = model.BrandDecoOff
	}
	p.Clip(r, theme.RadiusLG, func() {
		// The desk behind the window keeps a dark shell apart from a dark page.
		p.Fill(r, s.Selected.Over(s.Shell), 0)
		win := ui.Rect{X: r.X + theme.Space12, Y: r.Y + theme.Space12, W: r.W, H: r.H}
		p.Clip(win, theme.RadiusMD, func() {
			p.Fill(win, s.Shell, 0)
			t := ui.Scaling(themeTileScale, themeTileScale).Then(ui.Translation(win.X, win.Y))
			p.Transform(t, 0, 0, func() {
				paintThemeWorkspace(p, s, glass, deco, win.W/themeTileScale, win.H/themeTileScale)
			})
		})
		p.Stroke(win, s.SelectedBorder, theme.RadiusMD, 1)
	})
}

// paintThemeWorkspace follows the window's own metrics. w and h reach past the tile.
func paintThemeWorkspace(p *ui.Painter, s theme.Palette, glass bool, deco model.BrandDeco, w, h float32) {
	const side = themeSideWidth
	const gap = theme.GlassShellPad
	muted, g := s.TextSecondary, s.Glass(false)

	icon := func(glyph icons.Icon, cx, cy float32, colors theme.IconColors) {
		const size = theme.IconChrome
		icons.PaintLayers(p, glyph, ui.Rect{X: cx - size/2, Y: cy - size/2, W: size, H: size}, colors)
	}
	bar := func(x, cy, bw, bh float32, ink ui.Color) {
		p.Fill(ui.Rect{X: x, Y: cy - bh/2, W: bw, H: bh}, ink, bh/2)
	}
	mutedIcon := s.DuoIconColors(muted)
	activeIcon := s.LitDuoIconColors(s.Accent)
	barMuted := s.TextSecondary.Alpha(0.32)
	barActive := s.Text.Alpha(0.46)
	barTitle := s.Text.Alpha(0.60)
	barHeading := s.Text.Alpha(0.45)

	sideX, barY := float32(0), theme.TitleBarHeight/2
	paper := ui.Rect{X: side, Y: theme.TitleBarHeight, W: w, H: h}
	radius, edge := theme.RadiusLG, s.ShellChrome().CardBorder
	if glass {
		sideX, barY = gap, 2*gap+theme.GlassCapsuleHeight/2
		paper = ui.Rect{X: side + 2*gap, Y: gap, W: w, H: h}
		radius, edge = theme.RadiusSlab, g.PaperBorder
		slab := ui.Rect{X: gap, Y: gap, W: side, H: h}
		p.Clip(slab, radius, func() {
			p.Fill(slab, g.SlabBG, radius)
			bui.PaintBrandSceneSample(p, slab, side, s, deco)
		})
		p.Stroke(slab, g.SlabBorder, radius, theme.Space2)
	} else {
		bui.PaintBrandSceneSample(p, ui.Rect{W: w, H: h}, side, s, deco)
	}
	p.Fill(paper, s.Paper, radius)
	p.Stroke(paper, edge, radius, theme.Space2)

	if theme.IsMacOS() {
		const dot = theme.Space12
		for i, col := range []ui.Color{s.Danger, s.Warning, s.Success} {
			p.Fill(ui.Rect{X: sideX + theme.TrafficX + float32(i)*theme.Space20, Y: barY - dot/2, W: dot, H: dot}, col, dot/2)
		}
	}

	// 玻璃 keeps its actions on the slab. 留白 has a full-width titlebar
	// with a search row below it.
	rowY, rowH, rowR := float32(101), theme.HeightCompact, theme.RadiusSM
	rowBG, rowBD := s.Selected, s.SelectedBorder
	if glass {
		rowY, rowH, rowR, rowBG, rowBD = 67, theme.HeightControl, theme.RadiusListG, g.ListSelectedBG, g.ListSelectedBorder
		icon(icons.FindSearch, sideX+side-76, barY, mutedIcon)
		icon(icons.Plus, sideX+side-48, barY, mutedIcon)
		icon(icons.SidebarCollapse, sideX+side-20, barY, mutedIcon)
	} else {
		icon(icons.SidebarCollapse, 94, barY, mutedIcon)
		icon(icons.ArrowLeft, side-46, barY, mutedIcon)
		icon(icons.ArrowRight, side-18, barY, mutedIcon)
		icon(icons.FindSearch, 28, 76, mutedIcon)
		bar(44, 76, 48, 8, barMuted)
		icon(icons.SortFilter, side-46, 76, mutedIcon)
		icon(icons.NotePlus, side-18, 76, mutedIcon)
	}
	for i, bw := range [4]float32{56, 92, 74, 62} {
		cy := rowY + float32(i)*(rowH+theme.Space2) + rowH/2
		glyph, ic, ink := icons.Note, mutedIcon, barMuted
		if i == 0 {
			glyph = icons.Folder
		}
		if i == 1 {
			row := ui.Rect{X: sideX + theme.Space10, Y: cy - rowH/2, W: side - theme.Space20, H: rowH}
			p.Fill(row, rowBG, rowR)
			p.Stroke(row, rowBD, rowR, 1.5)
			ic, ink = activeIcon, barActive
		}
		icon(glyph, sideX+28, cy, ic)
		bar(sideX+44, cy, bw, 8, ink)
	}

	noteY := paper.Y + theme.HeightCompact
	if glass {
		// Navigation and the open note float over the page.
		capsule := func(x, cw float32) {
			box := ui.Rect{X: x, Y: 2 * gap, W: cw, H: theme.GlassCapsuleHeight}
			p.Fill(box, g.CapsuleTint, box.H/2)
			p.Stroke(box, g.CapsuleBorder, box.H/2, theme.Space2)
		}
		navX := paper.X + gap
		capsule(navX, 64)
		icon(icons.ArrowLeft, navX+19, barY, mutedIcon)
		icon(icons.ArrowRight, navX+45, barY, mutedIcon)
		tabX := navX + 64 + gap
		capsule(tabX, 118)
		icon(icons.Note, tabX+22, barY, mutedIcon)
		bar(tabX+36, barY, 64, 8, barActive)
		noteY = paper.Y + gap + theme.GlassTopOverlayClear + theme.Space8
	} else {
		icon(icons.Folder, side+20, barY, mutedIcon)
		bar(side+36, barY, 38, 8, barMuted)
		p.Line(side+81, barY+5, side+87, barY-5, 1.5, s.TextSecondary.Alpha(0.45))
		bar(side+94, barY, 72, 8, barActive)
	}
	paintThemeNoteSkeleton(p, paper.X+2*theme.Space20, noteY, s, barTitle, barHeading, barMuted, barActive)
}

func paintThemeNoteSkeleton(p *ui.Painter, x, y float32, s theme.Palette, titleInk, headingInk, bodyInk, selectedInk ui.Color) {
	bar := func(bx, cy, bw, bh float32, ink ui.Color) {
		p.Fill(ui.Rect{X: bx, Y: cy - bh/2, W: bw, H: bh}, ink, bh/2)
	}
	// Title
	bar(x, y+18, 132, 20, titleInk)
	// First body line
	bar(x, y+56, 212, 9, bodyInk)
	// Selected body line with accent caret
	sel := ui.Rect{X: x - theme.EditorSelectionPadX, Y: y + 74, W: 162, H: 22}
	p.Fill(sel, s.EditorSelectionBG(), theme.EditorSelectionRadius)
	bar(x+2, y+85, 148, 9, selectedInk)
	p.Fill(ui.Rect{X: sel.X + sel.W - 5, Y: sel.Y + 2, W: 2.5, H: sel.H - 4}, s.Accent, 1.25)
	// Subheading + trailing body line
	bar(x, y+122, 92, 13, headingInk)
	bar(x, y+148, 184, 9, bodyInk)
}

func paintSwatch(p *ui.Painter, r ui.Rect, s theme.SkinSwatch, pal theme.Palette, active, hover, dark bool) {
	x, y := r.X+r.W/2, r.Y+r.H/2
	circle := func(x, y, r float32) ui.Rect { return ui.Rect{X: x - r, Y: y - r, W: 2 * r, H: 2 * r} }
	radius := min(r.W, r.H)/2 - theme.Space8
	if radius <= 0 {
		return
	}
	if active || hover {
		col := pal.Accent
		if !active {
			col = col.Alpha(.42)
		}
		p.Stroke(circle(x, y, radius+theme.Space6), col, radius+theme.Space6, theme.Space2)
	}
	p.Fill(circle(x, y, radius+theme.Space2), pal.Paper, radius+theme.Space2)
	disc := circle(x, y, radius)
	p.FillGradient(disc, ui.LinearGradient{Angle: 148, Stops: []ui.GradientStop{
		{At: 0, Color: s.Top}, {At: .44, Color: s.Body},
		{At: .78, Color: s.Depth}, {At: 1, Color: s.Light},
	}}, radius)
	if s.Glass {
		white := theme.OceanLight.Paper
		// Curved window reflection and a narrow refracted rim. Keep both
		// inside the sample so the selection ring stays independent.
		p.Clip(disc, radius, func() {
			rad := radius * 1.52
			p.FillRadialGradient(circle(x-radius*.52, y-radius*1.43, rad), ui.RadialGradient{
				Radius: rad, Stops: []ui.GradientStop{
					{At: 0, Color: white.Alpha(.06)}, {At: .68, Color: white.Alpha(.14)},
					{At: .96, Color: white.Alpha(.42)}, {At: 1, Color: white.Alpha(0)},
				},
			}, rad)
			p.FillRadialGradient(disc, ui.RadialGradient{Radius: radius, Stops: []ui.GradientStop{
				{At: 0, Color: s.Light.Alpha(0)}, {At: .69, Color: s.Light.Alpha(0)},
				{At: .89, Color: s.Light.Alpha(.56)}, {At: .96, Color: white.Alpha(.85)},
				{At: 1, Color: s.Depth.Alpha(.7)},
			}}, radius)
		})
	}
	p.Stroke(disc, pal.Hairline, radius, theme.GlassBorderWidth)
	if !active {
		return
	}
	x += radius * .78
	y += radius * .78
	badge := circle(x, y, theme.Space10)
	p.Fill(badge, pal.Paper, theme.Space10)
	p.Stroke(badge, pal.Hairline, theme.Space10, 1)
	if dark {
		p.Fill(circle(x, y, theme.Space6), pal.Text, theme.Space6)
		p.Fill(circle(x+2, y-2, 5), pal.Paper, 5)
		return
	}
	p.Stroke(circle(x, y, 3), pal.Text, 3, 1)
	for _, dir := range [][2]float32{{0, 1}, {1, 0}, {.707, .707}, {-.707, .707}} {
		for _, sign := range []float32{-1, 1} {
			dx, dy := dir[0]*sign, dir[1]*sign
			p.Line(x+5*dx, y+5*dy, x+7*dx, y+7*dy, 1, pal.Text)
		}
	}
}

// paintEditorialPostcard renders atmospheric postcard artwork for the three
// core themes (Vellum / Glass / Ocean); custom plugin skins keep the mini window.
func paintEditorialPostcard(p *ui.Painter, r ui.Rect, choice theme.SkinChoice, dark bool) bool {
	kind := ""
	switch {
	case choice.ID == "" || choice.Skin == nil:
		kind = "glass"
	case choice.Skin.ID == "classic-solid":
		kind = "vellum"
	case choice.Skin.ID == "ocean-salt":
		kind = "ocean"
	default:
		return false
	}
	pal := theme.OceanLight
	if dark {
		pal = theme.OceanDark
	}
	ed := pal.Editorial()
	p.Clip(r, theme.RadiusLG, func() {
		sx, sy := r.W/160, r.H/92
		pt := func(x, y float32) (float32, float32) { return r.X + x*sx, r.Y + y*sy }
		switch kind {
		case "vellum":
			p.FillGradient(r, ui.LinearGradient{
				Angle: 160,
				Stops: []ui.GradientStop{{At: 0, Color: ed.VellumTop}, {At: 1, Color: ed.VellumBot}},
			}, 0)
			var hill ui.Path
			x, y := pt(0, 56)
			hill.MoveTo(x, y)
			cx, cy := pt(48, 28)
			px, py := pt(96, 52)
			hill.QuadTo(cx, cy, px, py)
			cx, cy = pt(132, 68)
			px, py = pt(160, 40)
			hill.QuadTo(cx, cy, px, py)
			p.FillPath(hill.LineTo(r.X+r.W, r.Y+r.H).LineTo(r.X, r.Y+r.H).Close(), ed.VellumHill)
			sr := 9 * min(sx, sy)
			sx0, sy0 := pt(122, 24)
			p.Fill(ui.Rect{X: sx0 - sr, Y: sy0 - sr, W: 2 * sr, H: 2 * sr}, ed.VellumSun, sr)
		case "glass":
			p.FillGradient(r, ui.LinearGradient{
				Angle: 150,
				Stops: []ui.GradientStop{{At: 0, Color: ed.GlassTop}, {At: 1, Color: ed.GlassBot}},
			}, 0)
			gr := 68 * min(sx, sy)
			gx, gy := pt(38, 16)
			p.FillRadialGradient(ui.Rect{X: gx - gr, Y: gy - gr, W: 2 * gr, H: 2 * gr}, ui.RadialGradient{
				Radius: gr,
				Stops:  []ui.GradientStop{{At: 0, Color: ed.GlassGlow.Alpha(float32(ed.GlassGlow.A) / 255 * 0.72)}, {At: 1, Color: ed.GlassGlow.Alpha(0)}},
			}, gr)
			pane := ui.Rect{X: r.X + 18*sx, Y: r.Y + 18*sy, W: 66 * sx, H: 40 * sy}
			p.Fill(pane, ed.GlassBox, theme.RadiusMD)
			p.Stroke(pane, ed.GlassRim, theme.RadiusMD, 1)
		case "ocean":
			p.FillGradient(r, ui.LinearGradient{
				Angle: 165,
				Stops: []ui.GradientStop{{At: 0, Color: ed.OceanTop}, {At: 1, Color: ed.OceanBot}},
			}, 0)
			var w1, w2 ui.Path
			x, y := pt(0, 50)
			w1.MoveTo(x, y)
			cx, cy := pt(38, 36)
			px, py := pt(78, 52)
			w1.QuadTo(cx, cy, px, py)
			cx, cy = pt(120, 68)
			px, py = pt(160, 44)
			w1.QuadTo(cx, cy, px, py)
			p.FillPath(w1.LineTo(r.X+r.W, r.Y+r.H).LineTo(r.X, r.Y+r.H).Close(), ed.OceanWave1)
			x, y = pt(0, 64)
			w2.MoveTo(x, y)
			cx, cy = pt(44, 52)
			px, py = pt(94, 66)
			w2.QuadTo(cx, cy, px, py)
			cx, cy = pt(128, 76)
			px, py = pt(160, 58)
			w2.QuadTo(cx, cy, px, py)
			p.FillPath(w2.LineTo(r.X+r.W, r.Y+r.H).LineTo(r.X, r.Y+r.H).Close(), ed.OceanWave2)
		}
	})
	return true
}

func editorialPostcardText(choice theme.SkinChoice, dark bool) (fg, sub ui.Color, subtitle string, isPostcard bool) {
	pal := theme.OceanLight
	if dark {
		pal = theme.OceanDark
	}
	ed := pal.Editorial()
	switch {
	case choice.ID == "" || choice.Skin == nil:
		return ed.GlassText, ed.GlassSub, theme.Tr("通透毛玻璃外壳", "Liquid translucent shell"), true
	case choice.Skin.ID == "classic-solid":
		return ed.VellumText, ed.VellumSub, theme.Tr("经典通栏与柔和分隔", "Classic bar & dividers"), true
	case choice.Skin.ID == "ocean-salt":
		return ed.OceanText, ed.OceanSub, theme.Tr("海盐蓝与昼夜海景", "Sea Salt Blue & scenery"), true
	default:
		return pal.Text, pal.TextSecondary, "", false
	}
}

// Reserve the ring and paper gap even when inactive so previews stay still on selection.
func appearanceTileFrame(p *ui.Painter, r ui.Rect, ink ui.Color, selected bool, line, radius float32) ui.Rect {
	inset := line + theme.Space2
	if selected {
		p.Stroke(r, ink, radius+inset, line)
	}
	return ui.Rect{X: r.X + inset, Y: r.Y + inset, W: max(0, r.W-2*inset), H: max(0, r.H-2*inset)}
}

// Landscape coordinates use the 100 × 36 design grid inside the selection ring.
func paintAccentTile(p *ui.Painter, r ui.Rect, scene model.AccentColor, ink, paper ui.Color, selected, hovered bool) {
	r = appearanceTileFrame(p, r, ink, selected, 1.5, theme.RadiusMD)
	bg, relief := paper.Mix(ink, .13), ink
	if selected {
		// Keep white lettering legible even when the dark palette has a pastel swatch.
		bg = theme.AccentSwatch(scene, false).Mix(theme.OceanLight.Text, .18)
		relief = theme.OceanLight.Paper.Alpha(.7)
	}
	if hovered {
		bg = bg.Mix(relief, .08)
	}
	p.Fill(r, bg, theme.RadiusMD)
	p.Clip(r, theme.RadiusMD, func() {
		t := ui.Scaling(r.W/accentTileWidth, r.H/theme.HeightLarge).Then(ui.Translation(r.X, r.Y))
		p.Transform(t, 0, 0, func() {
			var far, near ui.Path
			switch scene {
			case model.AccentBlue:
				far.MoveTo(0, 19).QuadTo(11, 11, 24, 22).QuadTo(37, 33, 52, 26).QuadTo(67, 19, 81, 27).LineTo(100, 18)
				near.MoveTo(0, 27).QuadTo(9, 20, 22, 28).QuadTo(35, 36, 49, 31).QuadTo(63, 26, 76, 32).QuadTo(89, 38, 100, 27)
			case model.AccentGreen:
				far.MoveTo(0, 18).LineTo(10, 12).LineTo(27, 25).LineTo(39, 21).LineTo(64, 31).LineTo(87, 22).LineTo(100, 25)
				near.MoveTo(0, 28).LineTo(17, 19).LineTo(35, 30).LineTo(54, 33).LineTo(78, 29).LineTo(86, 31).LineTo(100, 24)
			case model.AccentClay:
				far.MoveTo(0, 23).QuadTo(24, 9, 39, 25).QuadTo(54, 41, 100, 19)
				near.MoveTo(0, 17).QuadTo(12, 19, 22, 27).QuadTo(32, 35, 63, 31).QuadTo(82, 23, 100, 29)
			}
			p.FillPath(far.LineTo(100, 36).LineTo(0, 36).Close(), relief.Alpha(.22))
			p.FillPath(near.LineTo(100, 36).LineTo(0, 36).Close(), relief.Alpha(.45))
		})
	})
}
