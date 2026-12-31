package modals

import (
	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

// Each tile frames the top-left corner of a window at half size, where the
// two shells differ. The other edges run past the tile, so labels and icons
// stay legible instead of shrinking with a whole window.
const (
	themeTileScale  float32 = 0.5
	themeTileHeight float32 = 136
	themeSideWidth  float32 = 200
)

func (n *themeNoteSample) paintTile(p *ui.Painter, r ui.Rect, choice theme.SkinChoice, dark bool, deco model.BrandDeco) {
	if r.W <= 0 || r.H <= 0 {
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
				n.paintWorkspace(p, s, glass, deco, win.W/themeTileScale, win.H/themeTileScale)
			})
		})
		p.Stroke(win, s.SelectedBorder, theme.RadiusMD, 1)
	})
}

// paintWorkspace follows the window's own metrics. w and h reach past the tile.
func (n *themeNoteSample) paintWorkspace(p *ui.Painter, s theme.Palette, glass bool, deco model.BrandDeco, w, h float32) {
	const side = themeSideWidth
	const gap = theme.GlassShellPad
	muted, g := s.TextSecondary, s.Glass(false)

	icon := func(glyph icons.Icon, cx, cy float32, colors theme.IconColors) {
		const size = theme.IconChrome
		icons.PaintLayers(p, glyph, ui.Rect{X: cx - size/2, Y: cy - size/2, W: size, H: size}, colors)
	}
	mutedIcon := s.DuoIconColors(muted)
	activeIcon := s.LitDuoIconColors(s.Accent)
	text := func(l *ui.TextLayout, x, cy float32, ink ui.Color) float32 {
		tw, th := l.Size()
		p.TextLayout(l, x, cy-th/2, ink)
		return x + tw
	}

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
		text(n.search, 44, 76, muted)
		icon(icons.SortFilter, side-46, 76, mutedIcon)
		icon(icons.NotePlus, side-18, 76, mutedIcon)
	}
	for i, label := range n.files {
		cy := rowY + float32(i)*(rowH+theme.Space2) + rowH/2
		glyph, ink := icons.Note, mutedIcon
		if i == 0 {
			glyph = icons.Folder
		}
		if i == 1 {
			row := ui.Rect{X: sideX + theme.Space10, Y: cy - rowH/2, W: side - theme.Space20, H: rowH}
			p.Fill(row, rowBG, rowR)
			p.Stroke(row, rowBD, rowR, 1.5)
			ink = activeIcon
		}
		icon(glyph, sideX+28, cy, ink)
		text(label, sideX+44, cy, s.Text)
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
		tw, _ := n.tab.Size()
		capsule(tabX, tw+50)
		icon(icons.Note, tabX+22, barY, mutedIcon)
		text(n.tab, tabX+36, barY, s.Text)
		noteY = paper.Y + gap + theme.GlassTopOverlayClear + theme.Space8
	} else {
		icon(icons.Folder, side+20, barY, mutedIcon)
		x := text(n.notebook, side+34, barY, muted)
		x = text(n.slash, x+theme.Space8, barY, muted)
		text(n.tab, x+theme.Space8, barY, s.Text)
	}
	n.paintNote(p, paper.X+2*theme.Space20, noteY, s)
}

// Cache shaped text on the settings grid. Colors and selection come from
// each tile, so another appearance or accent never needs a second layout.
type themeNoteSample struct {
	font, uiFont string
	lang         model.LanguageMode
	epoch        uint64

	search, notebook, slash, tab    *ui.TextLayout
	files                           [4]*ui.TextLayout
	title, intro, selected, heading *ui.TextLayout
}

func themeNoteFor(grid ui.Element) *themeNoteSample {
	n := ui.Local(grid, "note-sample", func() themeNoteSample { return themeNoteSample{} })
	font, uiFont, lang, epoch := theme.ResolvedEditorFont(), theme.ResolvedUIFont(), theme.Language(), theme.FontEpoch()
	if n.font == font && n.uiFont == uiFont && n.lang == lang && n.epoch == epoch && n.title != nil {
		return n
	}
	n.font, n.uiFont, n.lang, n.epoch = font, uiFont, lang, epoch
	label := func(t string, weight int) *ui.TextLayout {
		return ui.ShapeText(t, ui.Font{Family: uiFont, Size: theme.FontBody, Weight: weight}, 0)
	}
	note := theme.Tr("山间手记", "Field notes")
	n.search = label(theme.Tr("搜索", "Search"), theme.WeightRegular)
	n.notebook = label(theme.Tr("旅行", "Travel"), theme.WeightRegular)
	n.slash = label("/", theme.WeightRegular)
	n.tab = label(note, theme.WeightControl)
	for i, name := range [4]string{
		theme.Tr("随笔", "Journal"), note,
		theme.Tr("路线草图", "Route sketch"), theme.Tr("随身物品", "Packing list"),
	} {
		n.files[i] = label(name, theme.WeightRegular)
	}
	prose := func(t string, size float32, weight int) *ui.TextLayout {
		return ui.ShapeText(t, ui.Font{Family: font, Size: size, Weight: weight, LineHeight: 1.5}, 0)
	}
	n.title = prose(note, theme.FontDisplay, theme.WeightTitle)
	n.intro = prose(theme.Tr("晨光穿过山间薄雾。", "Mist lifts off the trail."), theme.FontEditor, theme.WeightRegular)
	n.selected = prose(theme.Tr("石桥在溪边慢慢浮现。", "A stone bridge appears."), theme.FontEditor, theme.WeightRegular)
	n.heading = prose(theme.Tr("沿途记录", "Along the way"), theme.FontSettingsTitle, theme.WeightTitle)
	return n
}

func (n *themeNoteSample) paintNote(p *ui.Painter, x, y float32, s theme.Palette) {
	p.TextLayout(n.title, x, y, s.Text)
	p.TextLayout(n.intro, x, y+56, s.Text)
	w, h := n.selected.Size()
	p.Fill(ui.Rect{X: x - theme.EditorSelectionPadX, Y: y + 82, W: w + 2*theme.EditorSelectionPadX, H: h}, s.EditorSelectionBG(), theme.EditorSelectionRadius)
	p.TextLayout(n.selected, x, y+82, s.Text)
	p.TextLayout(n.heading, x, y+120, s.Text)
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
