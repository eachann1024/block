package markdown

import (
	"block/internal/model"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerThemeDeco(model.ExportThemeNight, themeDeco{
		Scene: nightScene,
		Under: nightUnder,
		Block: nightBlock,
	})
}

type nightPosKey struct{ x, y float32 }

type nightStar struct {
	x, y  float32
	r     float32
	alpha float32
}

type nightDecoData struct {
	stars   []nightStar
	h2Phase map[nightPosKey]int
}

func nightScene(sc *exportScene) {
	data := &nightDecoData{
		h2Phase: make(map[nightPosKey]int),
	}

	// Deterministic PRNG (xorshift32) so every export has identical stars.
	seed := uint32(0x4e494748)
	nextF := func() float32 {
		seed ^= seed << 13
		seed ^= seed >> 17
		seed ^= seed << 5
		return float32(seed&0xffff) / 65535.0
	}

	card := sc.cardRect
	addStar := func(x, y float32) {
		// Never place stars inside the card body area.
		if card.W > 0 && x >= card.X-4 && x <= card.X+card.W+4 && y >= card.Y-4 && y <= card.Y+card.H+4 {
			return
		}
		r := 0.7 + nextF()*1.5
		a := 0.22 + nextF()*0.55
		data.stars = append(data.stars, nightStar{x: x, y: y, r: r, alpha: a})
	}

	// Top margin stars (above the card).
	topH := card.Y - 8
	if topH > 16 {
		for i := 0; i < 24; i++ {
			sx := 18 + nextF()*(sc.width-36)
			sy := 10 + nextF()*(topH-14)
			// Keep clear of the top-right moon & constellation area.
			if sx > sc.width-245 && sy < 76 {
				continue
			}
			addStar(sx, sy)
		}
	}

	// Left and right margin stars along the full page height.
	if card.X > 14 {
		for y := float32(60); y < sc.height-20; y += 44 {
			lx := 8 + nextF()*(card.X-16)
			ly := y + nextF()*34
			addStar(lx, ly)

			rx := card.X + card.W + 8 + nextF()*(sc.width-card.X-card.W-16)
			ry := y + nextF()*34
			addStar(rx, ry)
		}
	}

	// Bottom margin stars (below the card).
	botTop := card.Y + card.H + 8
	if sc.height-botTop > 16 {
		for i := 0; i < 14; i++ {
			sx := 24 + nextF()*(sc.width-48)
			sy := botTop + nextF()*(sc.height-botTop-12)
			addStar(sx, sy)
		}
	}

	// Cycle moon phase icons on H2 headings.
	h2Idx := 0
	for i := range sc.blocks {
		b := &sc.blocks[i]
		if b.kind == model.BlockHeading2 {
			b.textX += 28
			data.h2Phase[nightPosKey{b.x, b.y}] = h2Idx % 5
			h2Idx++
		}
	}

	sc.deco = data
}

func nightUnder(p *ui.Painter, sc *exportScene, from, to float32) {
	data, _ := sc.deco.(*nightDecoData)
	if data == nil {
		return
	}

	// Soft warm lamp glow at the top-left of the card edge.
	if inBand(0, 320, from, to, 16) {
		glowRect := ui.Rect{X: -60, Y: -80, W: 440, H: 360}
		p.FillRadialGradient(glowRect, ui.RadialGradient{
			Center: ui.Point{X: 0.35, Y: 0.25},
			Radius: 220,
			Stops: []ui.GradientStop{
				{Color: rgbaHex(0xe8a642, 0.11), At: 0},
				{Color: rgbaHex(0xe8a642, 0), At: 0.75},
			},
		}, 0)
	}

	// Scattered margin stars.
	for _, s := range data.stars {
		if !inBand(s.y-s.r, s.y+s.r, from, to, 4) {
			continue
		}
		col := rgbaHex(0xffe6b4, s.alpha)
		p.Fill(ui.Rect{X: s.x - s.r, Y: s.y - s.r, W: s.r * 2, H: s.r * 2}, col, s.r)
	}

	// Top-right crescent moon + 4-star constellation in the top margin (never overlaps title).
	if inBand(0, 84, from, to, 16) {
		ox := sc.width - 230
		oy := float32(10)
		pts := [4]ui.Point{
			{X: ox + 12, Y: oy + 52},
			{X: ox + 48, Y: oy + 32},
			{X: ox + 82, Y: oy + 46},
			{X: ox + 110, Y: oy + 20},
		}
		lineCol := rgbaHex(0xe8a642, 0.45)
		constPath := &ui.Path{}
		constPath.MoveTo(pts[0].X, pts[0].Y)
		for _, pt := range pts[1:] {
			constPath.LineTo(pt.X, pt.Y)
		}
		p.StrokePath(constPath, 1.0, lineCol)

		starCol := rgbHex(0xf6ecdb)
		radii := [4]float32{2.0, 2.5, 2.0, 2.5}
		for i, pt := range pts {
			r := radii[i]
			p.Fill(ui.Rect{X: pt.X - r, Y: pt.Y - r, W: r * 2, H: r * 2}, starCol, r)
		}

		// Crescent moon to the right of the constellation.
		paintCrescentMoon(p, ox+152, oy+36, 2.2, 2.0, rgbHex(0xe8a642))
	}

	// Warm golden accent line + glowing dot below the title.
	if sc.showTitle && sc.title.present && inBand(sc.title.bottomY-30, sc.title.bottomY+6, from, to, 8) {
		ly := sc.title.textY + sc.title.h + 14
		p.Fill(ui.Rect{X: sc.title.x, Y: ly, W: 64, H: 1.2}, rgbaHex(0xe8a642, 0.5), 0.6)
		dotRect := ui.Rect{X: sc.title.x + 74, Y: ly - 2.4, W: 6, H: 6}
		p.Shadow(dotRect, 3, 0, 0, 8, 0, rgbaHex(0xe8a642, 0.75))
		p.Fill(dotRect, rgbHex(0xe8a642), 3)
	}
}

func nightBlock(p *ui.Painter, sc *exportScene, b *paintedBlock) bool {
	data, _ := sc.deco.(*nightDecoData)
	if data == nil {
		return false
	}

	if b.kind == model.BlockHeading2 {
		if phase, ok := data.h2Phase[nightPosKey{b.x, b.y}]; ok {
			lineH := sc.pal.HeadSizes[1] * 1.35
			cx := b.x + 9
			cy := b.textY + lineH*0.5
			paintMoonPhaseIcon(p, cx, cy, 7.5, phase, rgbHex(0xe8a642), sc.pal.InnerCanvas)
		}
	}
	return false
}

// paintMoonPhaseIcon draws 5 moon phases (0=new, 1=crescent, 2=first quarter, 3=gibbous, 4=full).
func paintMoonPhaseIcon(p *ui.Painter, cx, cy, r float32, phase int, amber, bg style.Color) {
	ring := (&ui.Path{}).Circle(cx, cy, r)
	clipBox := ui.Rect{X: cx - r, Y: cy - r, W: r * 2, H: r * 2}

	switch phase % 5 {
	case 0: // 新月 (New moon)
		p.StrokePath(ring, 1.4, amber)

	case 1: // 峨眉月 (Waxing crescent)
		p.Clip(clipBox, r, func() {
			p.FillPath(ring, amber)
			cut := (&ui.Path{}).Circle(cx-r*0.48, cy, r*0.92)
			p.FillPath(cut, bg)
		})
		p.StrokePath(ring, 1.3, amber)

	case 2: // 上弦月 (First quarter)
		p.Clip(clipBox, r, func() {
			p.Fill(ui.Rect{X: cx, Y: cy - r, W: r, H: r * 2}, amber, 0)
		})
		p.StrokePath(ring, 1.4, amber)

	case 3: // 盈凸月 (Waxing gibbous)
		p.Clip(clipBox, r, func() {
			p.FillPath(ring, amber)
			cut := (&ui.Path{}).Circle(cx-r*1.15, cy, r*0.92)
			p.FillPath(cut, bg)
		})
		p.StrokePath(ring, 1.3, amber)

	default: // 满月 (Full moon)
		p.FillPath(ring, amber)
	}
}
