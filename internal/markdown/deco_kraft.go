package markdown

import (
	"math"
	"strings"
	"unicode"

	"block/internal/model"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerThemeDeco(model.ExportThemeKraft, themeDeco{
		Under: paintKraftUnder,
		Block: paintKraftBlock,
		Over:  paintKraftOver,
	})
}

func paintKraftUnder(p *ui.Painter, sc *exportScene, from, to float32) {
	gold := rgbHex(0xc9a352)
	card := sc.cardRect
	if card.W <= 0 || card.H <= 0 {
		return
	}

	// 1. 缝线边框：卡片内侧一圈金色虚线
	const pad = float32(9)
	sx0, sy0 := card.X+pad, card.Y+pad
	sx1, sy1 := card.X+card.W-pad, card.Y+card.H-pad
	stitchCol := rgbaHex(0xc9a352, 0.48)
	if inBand(sy0, sy0, from, to, 4) {
		drawStyledLine(p, sx0+4, sy0, sx1-4, sy0, 1.2, LineDashed, stitchCol)
	}
	if inBand(sy1, sy1, from, to, 4) {
		drawStyledLine(p, sx0+4, sy1, sx1-4, sy1, 1.2, LineDashed, stitchCol)
	}
	vy0 := maxFloat32(sy0+4, from-8)
	vy1 := minFloat32(sy1-4, to+8)
	if vy1 > vy0 {
		drawStyledLine(p, sx0, vy0, sx0, vy1, 1.2, LineDashed, stitchCol)
		drawStyledLine(p, sx1, vy0, sx1, vy1, 1.2, LineDashed, stitchCol)
	}

	// 2. 书签丝带：从卡片顶边垂下来，右侧燕尾形，不挡标题
	const ribW = float32(28)
	const ribH = float32(104)
	ribX := card.X + card.W - 68
	ribY := card.Y
	if inBand(ribY, ribY+ribH, from, to, 12) {
		rib := (&ui.Path{}).
			MoveTo(ribX, ribY).
			LineTo(ribX+ribW, ribY).
			LineTo(ribX+ribW, ribY+ribH).
			LineTo(ribX+ribW*0.5, ribY+ribH-15).
			LineTo(ribX, ribY+ribH).
			Close()
		p.FillPath(rib, rgbHex(0x8e2f24))
		// 丝带内侧细金缝线
		drawStyledLine(p, ribX+3.5, ribY+4, ribX+3.5, ribY+ribH-8, 0.7, LineDashed, rgbaHex(0xd6b05c, 0.55))
		drawStyledLine(p, ribX+ribW-3.5, ribY+4, ribX+ribW-3.5, ribY+ribH-8, 0.7, LineDashed, rgbaHex(0xd6b05c, 0.55))
	}

	// 3. 吊牌标签：从卡片顶边挂着细线的小吊牌，上面写日期
	dateText := ""
	if sc.vars.r != nil {
		dateText = strings.TrimSpace(sc.vars.r.Replace("{date}"))
	}
	if dateText != "" && inBand(card.Y, card.Y+52, from, to, 8) {
		f := exportFont{Family: fontMono, Size: 11, Weight: 600, LineHeight: 1.1}
		lay := shapeRichTextWith([]ui.Span{{
			Text: dateText, Style: style.Of(style.Font(fontMono), style.FontSize(11), style.FontWeight(600), style.LetterSpacing(0.6)),
		}}, f, ui.TextShape{Width: 140})
		tw, th := lay.Size()
		tagX := sc.marginLeft
		tagY := card.Y + 12
		tagH := float32(20)
		tagW := tw + 24

		// 挂线：从卡片顶边连到吊牌圆孔
		holeX := tagX + 10
		holeY := tagY + tagH*0.5
		p.Line(holeX, card.Y, holeX, tagY+4, 1, gold)

		// 五边形吊牌
		tag := (&ui.Path{}).
			MoveTo(tagX+10, tagY).
			LineTo(tagX+tagW, tagY).
			LineTo(tagX+tagW, tagY+tagH).
			LineTo(tagX+10, tagY+tagH).
			LineTo(tagX, holeY).
			Close()
		p.FillPath(tag, gold)
		// 穿线孔
		p.FillPath((&ui.Path{}).Circle(holeX, holeY, 2.8), rgbHex(0x1d1b18))
		paintTextLayout(p, lay, tagX+18, tagY+(tagH-th)*0.5, rgbHex(0x1d1b18))
	}
}

func paintKraftBlock(p *ui.Painter, sc *exportScene, b *paintedBlock) bool {
	gold := rgbHex(0xc9a352)
	switch b.kind {
	case model.BlockHeading2:
		if b.layout == nil {
			return false
		}
		_, th := b.layout.Size()
		// H2 前面加金色空心圆环 + 中心小点（手作针脚/圆环记号）
		cx := b.x + 7
		cy := b.textY + th*0.5
		p.StrokePath((&ui.Path{}).Circle(cx, cy, 6), 1.6, gold)
		p.FillPath((&ui.Path{}).Circle(cx, cy, 2), rgbHex(0xe4bf68))
		paintTextLayout(p, b.layout, b.textX+20, b.textY, b.textColor)
		return true

	case model.BlockQuote:
		// 引用做成贴上去的小纸片：暖棕卡纸底 + 金色虚线边 + 左侧粗金线 + 顶部小胶带
		r := ui.Rect{X: b.x, Y: b.y, W: b.w, H: b.h}
		p.Fill(r, rgbaHex(0xc9a352, 0.09), 4)
		// 四边金色虚线
		drawStyledLine(p, r.X+4, r.Y, r.X+r.W-4, r.Y, 1, LineDashed, rgbaHex(0xc9a352, 0.55))
		drawStyledLine(p, r.X+4, r.Y+r.H, r.X+r.W-4, r.Y+r.H, 1, LineDashed, rgbaHex(0xc9a352, 0.55))
		drawStyledLine(p, r.X+r.W, r.Y+4, r.X+r.W, r.Y+r.H-4, 1, LineDashed, rgbaHex(0xc9a352, 0.55))
		// 左侧实心金线
		p.Fill(ui.Rect{X: r.X, Y: r.Y + 2, W: 3, H: r.H - 4}, gold, 1.5)
		// 顶边居中一小条半透明和纸胶带
		paintWashiStrip(p, r.X+r.W*0.5, r.Y, 64, 14, -2, rgbaHex(0xd6b05c, 0.32))
		if b.layout != nil {
			paintTextLayout(p, b.layout, b.textX, b.textY, b.textColor)
		}
		return true

	case model.BlockImage:
		if b.frame.W <= 0 {
			return false
		}
		paintFigure(p, *b)
		// 四角实心金色三角形相册角
		drawCorners := func() {
			f := b.frame
			const s = float32(22)
			const out = float32(3)
			tl := (&ui.Path{}).MoveTo(f.X-out, f.Y-out).LineTo(f.X-out+s, f.Y-out).LineTo(f.X-out, f.Y-out+s).Close()
			tr := (&ui.Path{}).MoveTo(f.X+f.W+out, f.Y-out).LineTo(f.X+f.W+out-s, f.Y-out).LineTo(f.X+f.W+out, f.Y-out+s).Close()
			bl := (&ui.Path{}).MoveTo(f.X-out, f.Y+f.H+out).LineTo(f.X-out+s, f.Y+f.H+out).LineTo(f.X-out, f.Y+f.H+out-s).Close()
			br := (&ui.Path{}).MoveTo(f.X+f.W+out, f.Y+f.H+out).LineTo(f.X+f.W+out-s, f.Y+f.H+out).LineTo(f.X+f.W+out, f.Y+f.H+out-s).Close()
			p.FillPath(tl, gold)
			p.FillPath(tr, gold)
			p.FillPath(bl, gold)
			p.FillPath(br, gold)
		}
		if b.angle != 0 {
			f := b.frame
			p.Transform(ui.Rotation(b.angle).Around(f.X+f.W*0.5, f.Y+f.H*0.5), drawCorners)
		} else {
			drawCorners()
		}
		return true

	case model.BlockDivider:
		cx := b.x + b.w*0.5
		midY := b.y + b.h*0.5
		halfW := minFloat32(b.w*0.42, 200)
		drawStyledLine(p, cx-halfW, midY, cx-14, midY, 1, LineDashed, rgbaHex(0xc9a352, 0.5))
		drawStyledLine(p, cx+14, midY, cx+halfW, midY, 1, LineDashed, rgbaHex(0xc9a352, 0.5))
		dm := (&ui.Path{}).MoveTo(cx, midY-4).LineTo(cx+4, midY).LineTo(cx, midY+4).LineTo(cx-4, midY).Close()
		p.FillPath(dm, gold)
		return true
	}
	return false
}

func paintKraftOver(p *ui.Painter, sc *exportScene, from, to float32) {
	card := sc.cardRect
	if card.W <= 0 || card.H <= 0 {
		return
	}

	// 红色火漆印：圆形、边缘不规则，中间用标题第一个字或 "B"
	const radius = float32(30)
	var cx, cy float32
	if sc.title.present {
		// 放在右侧丝带左侧，避开标题和丝带
		cx = card.X + card.W - 116
		cy = sc.title.textY + sc.title.h*0.5 + 8
	} else {
		cx = card.X + card.W - 68
		cy = card.Y + card.H - 64
	}

	if !inBand(cy-radius-8, cy+radius+8, from, to, 12) {
		return
	}

	sealChar := kraftSealChar(sc)
	p.Transform(ui.Rotation(-10).Around(cx, cy), func() {
		// 柔和投影
		p.FillPath((&ui.Path{}).Circle(cx+2, cy+4, radius), rgbaHex(0x000000, 0.42))

		// 不规则蜡边（16 瓣微微起伏的火漆外轮廓）
		wax := kraftWaxPath(cx, cy, radius)
		p.FillPath(wax, rgbHex(0x8e2419))
		// 内部亮红高光层
		p.FillPath((&ui.Path{}).Circle(cx-1, cy-1, radius-4), rgbHex(0xa82e20))
		// 压印内环
		p.StrokePath((&ui.Path{}).Circle(cx, cy, radius-7), 1.4, rgbaHex(0x52120b, 0.75))
		p.StrokePath((&ui.Path{}).Circle(cx, cy, radius-8.5), 0.7, rgbaHex(0xf2d2a8, 0.35))

		// 中间印字
		f := exportFont{Family: fontSerif, Size: 22, Weight: 700, LineHeight: 1.1}
		lay := shapeRichTextWith([]ui.Span{{
			Text: sealChar, Style: style.Of(style.Font(fontSerif), style.FontSize(22), style.FontWeight(700)),
		}}, f, ui.TextShape{Width: radius * 2})
		tw, lh := lay.Size()
		paintTextLayout(p, lay, cx-tw*0.5, cy-lh*0.5, rgbHex(0xf6e6c8))
	})
}

func kraftWaxPath(cx, cy, r float32) *ui.Path {
	const steps = 48
	path := &ui.Path{}
	for i := 0; i < steps; i++ {
		ang := float64(i) * 2 * math.Pi / float64(steps)
		// 轻微不规则波动，模拟火漆挤压蜡边
		wobble := float32(1.4*math.Sin(ang*7) + 0.9*math.Cos(ang*11))
		rr := r + wobble
		x := cx + rr*float32(math.Cos(ang))
		y := cy + rr*float32(math.Sin(ang))
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	return path.Close()
}

func kraftSealChar(sc *exportScene) string {
	if sc.showTitle && sc.vars.r != nil {
		title := strings.TrimSpace(sc.vars.r.Replace("{title}"))
		for _, r := range title {
			if !unicode.IsSpace(r) && !unicode.IsPunct(r) {
				if r < 128 {
					return strings.ToUpper(string(r))
				}
				return string(r)
			}
		}
	}
	return "✦"
}
