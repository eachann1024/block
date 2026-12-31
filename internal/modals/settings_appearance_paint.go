package modals

import (
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

// The two shells use the same sample and reading width at a 16:10 window size.
const (
	themeWindowW float32 = 1024
	themeWindowH float32 = 640
)

func (n *themeNoteSample) paintWindow(p *ui.Painter, r ui.Rect, choice theme.SkinChoice, dark bool, deco model.BrandDeco) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	s := theme.PreviewSkin(dark, choice.Skin)
	glass := choice.Skin == nil || choice.Skin.ShellStyle != "solid"
	if choice.Skin != nil && choice.Skin.UI.Sidebar.Scene != "" {
		deco.Mode = model.BrandDecoOff
	}
	p.Clip(r, theme.RadiusMD, func() {
		p.Fill(r, s.Shell, 0)
		t := ui.Scaling(r.W/themeWindowW, r.H/themeWindowH).Then(ui.Translation(r.X, r.Y))
		p.Transform(t, 0, 0, func() {
			n.paintWorkspace(p, s, glass, deco)
		})
	})
	p.Stroke(r, theme.Ocean().SelectedBorder, theme.RadiusMD, theme.GlassBorderWidth)
}

func (n *themeNoteSample) paintWorkspace(p *ui.Painter, s theme.Palette, glass bool, deco model.BrandDeco) {
	const side = theme.SidebarDefaultWidth
	const gap = theme.GlassShellPad
	muted := s.TextSecondary
	sideX, barY := float32(0), theme.TitleBarHeight/2
	paper := ui.Rect{X: side, Y: theme.TitleBarHeight, W: themeWindowW - side - theme.SolidShellInset, H: themeWindowH - theme.TitleBarHeight - theme.SolidShellInset}
	radius, edge := theme.RadiusLG, s.ShellChrome().CardBorder
	first, pitch := float32(104), theme.HeightCompact+theme.Space2
	selected := s.Selected
	g := s.Glass(false)
	if glass {
		sideX, barY = gap, gap+theme.GlassTitlebarHeight/2
		paper = ui.Rect{X: side + 2*gap, Y: gap, W: themeWindowW - side - 3*gap, H: themeWindowH - 2*gap}
		radius, edge = theme.RadiusSlab, g.PaperBorder
		first, pitch, selected = 68, theme.HeightControl+theme.Space2, g.ListSelectedBG
		slab := ui.Rect{X: gap, Y: gap, W: side, H: paper.H}
		p.Clip(slab, radius, func() {
			p.Fill(slab, g.SlabBG, radius)
			bui.PaintBrandSceneSample(p, slab, s, deco)
		})
		p.Stroke(slab, g.SlabBorder, radius, 4)
	} else {
		bui.PaintBrandSceneSample(p, ui.Rect{W: themeWindowW, H: themeWindowH}, s, deco)
	}
	p.Fill(paper, s.Paper, radius)
	p.Stroke(paper, edge, radius, 3)

	bar := func(x, y, w, h float32, ink ui.Color) {
		p.Fill(ui.Rect{X: x, Y: y - h/2, W: w, H: h}, ink, h/2)
	}
	// Sidebar, notebook switcher and the separate search row in 留白.
	if theme.IsMacOS() {
		for i, col := range []ui.Color{s.Danger, s.Warning, s.Success} {
			bar(sideX+theme.TrafficX+theme.Space4+float32(i)*24, barY+theme.Space2, 15, 15, col)
		}
	}
	if glass {
		bar(sideX+94, barY, 60, 10, muted)
		bar(sideX+side-38, barY, 17, 15, muted)
	} else {
		bar(94, barY, 13, 15, muted)
		bar(118, barY, 45, 9, muted)
		p.Stroke(ui.Rect{X: 22, Y: 66, W: 13, H: 13}, muted, theme.RadiusMD, 3)
		p.Line(33, 77, 39, 83, 3, muted)
		bar(50, 74, 45, 9, muted)
		bar(side-43, 74, 17, 12, muted)
	}
	for i, w := range []float32{80, 109, 82, 124, 68} {
		y := first + float32(i)*pitch
		ink, icon := muted.Alpha(.68), muted
		if i == 1 {
			p.Fill(ui.Rect{X: sideX + 10, Y: y, W: side - 20, H: pitch - 2}, selected, theme.RadiusMD)
			ink, icon = s.Text, s.Accent
		}
		p.Stroke(ui.Rect{X: sideX + 24, Y: y + 7, W: 14, H: 17}, icon, theme.RadiusXS, 3)
		bar(sideX+52, y+15, w, 9, ink)
	}
	if glass {
		bar(sideX+gap, themeWindowH-34, 156, theme.GlassFooterCtrlH, g.ControlBG)
	}
	bar(sideX+22, themeWindowH-34, 16, 16, muted)
	bar(sideX+49, themeWindowH-34, 69, 9, muted)
	bar(sideX+side-38, themeWindowH-34, 16, 12, muted)

	// Glass moves navigation, the current tab and actions onto the paper.
	tabX, navX := side+8, side-70
	if glass {
		navX = paper.X + gap
		tabX = navX + 72 + gap
		for _, capsule := range []ui.Rect{
			{X: navX, Y: 2 * gap, W: 72, H: theme.GlassCapsuleHeight},
			{X: tabX, Y: 2 * gap, W: 124, H: theme.GlassCapsuleHeight},
			{X: themeWindowW - 184, Y: 2 * gap, W: 168, H: theme.GlassCapsuleHeight},
		} {
			p.Fill(capsule, g.CapsuleTint, capsule.H/2)
			p.Stroke(capsule, g.CapsuleBorder, capsule.H/2, 5)
		}
	}
	for i, dir := range []float32{-1, 1} {
		x := navX + 20 + float32(i)*32
		p.Line(x-dir*4, barY-7, x+dir*4, barY, 4, muted)
		p.Line(x+dir*4, barY, x-dir*4, barY+7, 4, muted)
	}
	bar(tabX+14, barY, 13, 15, muted)
	bar(tabX+38, barY, 72, 9, muted)
	if !glass {
		bar(tabX+128, barY, 83, 9, s.Text.Alpha(.85))
	}
	for i := range 5 {
		bar(themeWindowW-166+float32(i)*31, barY, 11, 11, muted)
	}
	noteY := paper.Y + theme.Space24*2
	if glass {
		noteY += theme.GlassTopOverlayClear
	}
	n.paint(p, paper.X+(paper.W-theme.EditorStandardWidth)/2, noteY, s)
}

// Cache shaped text on the settings grid. Colors and selection come from
// each tile, so another appearance or accent never needs a second layout.
type themeNoteSample struct {
	font  string
	lang  model.LanguageMode
	epoch uint64

	title, intro            *ui.TextLayout
	heading, body, selected *ui.TextLayout
	listTitle, list         *ui.TextLayout
}

func themeNoteFor(grid ui.Element) *themeNoteSample {
	n := ui.Local(grid, "note-sample", func() themeNoteSample { return themeNoteSample{} })
	font, lang, epoch := theme.ResolvedEditorFont(), theme.Language(), theme.FontEpoch()
	if n.font == font && n.lang == lang && n.epoch == epoch && n.title != nil {
		return n
	}
	shape := func(t string, size float32, weight int) *ui.TextLayout {
		return ui.ShapeText(t, ui.Font{Family: font, Size: size, Weight: weight, LineHeight: 1.5}, 0)
	}
	n.font, n.lang, n.epoch = font, lang, epoch
	n.title = shape(theme.Tr("山间手记", "Field notes"), theme.FontDisplay, theme.WeightTitle)
	n.intro = shape(theme.Tr("晨光穿过薄雾，山路在松林间转了个弯。沿着溪水向上走，\n石桥的轮廓慢慢浮现。", "Morning mist lifts over a bend in the forest trail.\nA stone bridge comes into view."), theme.FontSettingsTitle, theme.WeightRegular)
	n.heading = shape(theme.Tr("沿途记录", "Along the trail"), theme.FontPage, theme.WeightTitle)
	n.body = shape(theme.Tr("六点十二分，第一束光落在对面的山脊上。", "At 6:12 the sun touched the ridge."), theme.FontSettingsTitle, theme.WeightRegular)
	n.selected = shape(theme.Tr("在山顶等云海散开，再沿原路返回。", "We waited for the clouds to clear."), theme.FontSettingsTitle, theme.WeightRegular)
	n.listTitle = shape(theme.Tr("随身物品", "Packing list"), theme.FontPage, theme.WeightTitle)
	n.list = shape(theme.Tr("相机和备用电池\n水壶和轻便的雨衣\n折叠地图", "Camera and spare batteries\nWater and a light raincoat\nTrail map"), theme.FontSettingsTitle, theme.WeightRegular)
	return n
}

func (n *themeNoteSample) paint(p *ui.Painter, x, y float32, s theme.Palette) {
	p.TextLayout(n.title, x, y+16, s.Text)
	p.TextLayout(n.intro, x, y+83, s.Text)
	p.TextLayout(n.heading, x, y+189, s.Text)
	p.TextLayout(n.body, x, y+238, s.Text)
	w, h := n.selected.Size()
	p.Fill(ui.Rect{X: x - theme.EditorSelectionPadX, Y: y + 268, W: w + 2*theme.EditorSelectionPadX, H: h}, s.EditorSelectionBG(), theme.EditorSelectionRadius)
	p.TextLayout(n.selected, x, y+268, s.Text)
	p.TextLayout(n.listTitle, x, y+347, s.Text)
	for i := range 3 {
		p.Fill(ui.Rect{X: x + 6, Y: y + 409 + float32(i)*30, W: 7, H: 7}, s.ListBullet, theme.RadiusXS)
	}
	p.TextLayout(n.list, x+30, y+397, s.Text)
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
