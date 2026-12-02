package markdown

import (
	"math"

	"block/internal/model"

	"github.com/egoist/mygo/ui"
)

func init() {
	registerThemeDeco(model.ExportThemeJournal, themeDeco{
		Scene: journalDecoScene,
		Block: journalDecoBlock,
		Over:  journalDecoOver,
	})
}

type journalDecoData struct {
	firstImgIdx int
}

// journalDecoScene alternates Polaroid tilt and washi tape colours across
// consecutive images, gives caption-less Polaroids a proper wide bottom margin,
// and records the first image index for the decorative hand-drawn arrow.
func journalDecoScene(sc *exportScene) {
	data := &journalDecoData{firstImgIdx: -1}
	angles := []float32{-1.6, 1.4, -1.8, 1.2}
	tapes := []ui.Color{
		rgbaHex(0x9fc5e8, 0.68),
		rgbaHex(0xf2ba60, 0.62),
	}

	imgOrd := 0
	var shiftY float32
	for i := range sc.blocks {
		b := &sc.blocks[i]
		if shiftY > 0 {
			b.y += shiftY
			b.textY += shiftY
			b.labelY += shiftY
			if b.frame.W > 0 {
				b.frame.Y += shiftY
			}
			if b.img != nil {
				b.img.dst.Y += shiftY
			}
			if b.table != nil {
				for r := range b.table.rows {
					b.table.rows[r].y += shiftY
				}
			}
		}
		if b.kind == model.BlockImage && b.img != nil && b.frameKind == ImageFramePolaroid {
			if data.firstImgIdx < 0 {
				data.firstImgIdx = i
			}
			b.angle = angles[imgOrd%len(angles)]
			b.tapeCol = tapes[imgOrd%len(tapes)]
			imgOrd++

			// Polaroids without a caption still have a visibly wider white bottom strip.
			if b.labelLay == nil {
				const extra = float32(16)
				b.frame.H += extra
				b.h += extra
				shiftY += extra
			}
		}
	}
	if shiftY > 0 {
		sc.bodyBottom += shiftY
		if sc.footer.present {
			sc.footer.y += shiftY
			sc.footer.textY += shiftY
		}
		if sc.cardRect.W > 0 {
			sc.cardRect.H += shiftY
		}
		sc.height += shiftY
	}
	sc.deco = data
}

// journalDecoBlock adds the red pushpin on sticky-note quotes and paints
// hand-drawn slightly tilted checkboxes for todo items.
func journalDecoBlock(p *ui.Painter, sc *exportScene, b *paintedBlock) bool {
	switch b.kind {
	case model.BlockQuote:
		if b.quoteKind != QuoteSticky {
			return false
		}
		paintQuoteBlock(p, *b, sc.pal.BlockRadius())
		// Red pushpin centered on the top edge of the tilted sticky note.
		noteRect := ui.Rect{X: b.x, Y: b.y, W: b.w, H: b.h - 8}
		cx, cy := noteRect.X+noteRect.W*0.5, noteRect.Y+noteRect.H*0.5
		p.Transform(ui.Rotation(b.quoteAngle), cx, cy, func() {
			pinX := noteRect.X + noteRect.W*0.5
			pinY := noteRect.Y - 2
			pinRect := ui.Rect{X: pinX - 8, Y: pinY - 8, W: 16, H: 16}
			p.Shadow(pinRect, 8, 0, 2, 4, 0, rgbaHex(0x000000, 0.25))
			p.Fill(pinRect, rgbHex(0xe2554b), 8)
			p.Fill(ui.Rect{X: pinX - 4.5, Y: pinY - 4.5, W: 4, H: 4}, rgbaHex(0xffffff, 0.42), 2)
		})
		return true

	case model.BlockTodo:
		lineH := sc.pal.BodySize * sc.pal.Leading
		cy := b.y + lineH*0.5
		box := ui.Rect{X: b.x + 1, Y: cy - 7.5, W: 15, H: 15}
		bcx, bcy := box.X+box.W*0.5, box.Y+box.H*0.5
		// Slight deterministic hand-drawn tilt per item.
		tilts := []float32{-3, 2, -2, 2.5}
		tilt := tilts[int(math.Abs(float64(b.y/20)))%len(tilts)]
		p.Transform(ui.Rotation(tilt), bcx, bcy, func() {
			p.Stroke(box, b.todoBorder, 3, 1.5)
		})
		if b.checked {
			// Hand-drawn orange checkmark extending slightly past the top-right corner.
			chk := &ui.Path{}
			chk.MoveTo(b.x+4, cy-0.5).LineTo(b.x+8, cy+3.8).LineTo(b.x+17.5, cy-7.5)
			chk.Cap(ui.RoundCap).Join(ui.RoundJoin)
			p.StrokePath(chk, 2.2, b.todoCheck)
		}
		if b.layout != nil {
			p.TextLayout(b.layout, b.textX, b.textY, b.textColor)
		}
		return true
	}
	return false
}

// journalDecoOver paints the paperclip clipped to the top-right edge of the
// paper card and a decorative hand-drawn curved arrow pointing at the first Polaroid.
func journalDecoOver(p *ui.Painter, sc *exportScene, from, to float32) {
	// 1. Paperclip on the top-right edge of the paper card.
	if sc.cardRect.W > 0 {
		ox := sc.cardRect.X + sc.cardRect.W - 34
		oy := sc.cardRect.Y - 28
		if inBand(oy, oy+86, from, to, 16) {
			paintJournalPaperclip(p, ox, oy)
		}
	}

	// 2. Decorative hand-drawn curved arrow pointing to the first Polaroid image.
	data, _ := sc.deco.(*journalDecoData)
	if data == nil || data.firstImgIdx < 0 || data.firstImgIdx >= len(sc.blocks) {
		return
	}
	b := sc.blocks[data.firstImgIdx]
	f := b.frame
	rightEdge := sc.marginLeft + sc.contentWidth
	availRight := rightEdge - (f.X + f.W)
	if availRight < 72 || !inBand(f.Y, f.Y+f.H, from, to, 24) {
		return
	}
	aw := minFloat32(92, availRight-16)
	scale := aw / 110
	ax := f.X + f.W + 10
	ay := f.Y + f.H*0.28
	col := rgbHex(0xe08a1e)
	shaft := (&ui.Path{}).
		MoveTo(ax+100*scale, ay+10*scale).
		CubeTo(ax+70*scale, ay+6*scale, ax+40*scale, ay+20*scale, ax+18*scale, ay+52*scale)
	shaft.Cap(ui.RoundCap)
	p.StrokePath(shaft, 2, col)

	head := (&ui.Path{}).
		MoveTo(ax+10*scale, ay+40*scale).
		LineTo(ax+17*scale, ay+54*scale).
		LineTo(ax+31*scale, ay+48*scale)
	head.Cap(ui.RoundCap).Join(ui.RoundJoin)
	p.StrokePath(head, 2, col)
}

func paintJournalPaperclip(p *ui.Painter, ox, oy float32) {
	const k = float32(0.55228475)
	k7 := 7 * k
	k11 := 11 * k
	path := &ui.Path{}
	// Matches Main.dc.html: M10 60 V16 a7 7 0 0 1 14 0 v52 a11 11 0 0 1 -22 0 V24
	path.MoveTo(ox+10, oy+60)
	path.LineTo(ox+10, oy+16)
	path.CubeTo(ox+10, oy+16-k7, ox+17-k7, oy+9, ox+17, oy+9)
	path.CubeTo(ox+17+k7, oy+9, ox+24, oy+16-k7, ox+24, oy+16)
	path.LineTo(ox+24, oy+68)
	path.CubeTo(ox+24, oy+68+k11, ox+13+k11, oy+79, ox+13, oy+79)
	path.CubeTo(ox+13-k11, oy+79, ox+2, oy+68+k11, ox+2, oy+68)
	path.LineTo(ox+2, oy+24)
	path.Cap(ui.RoundCap)

	p.Transform(ui.Rotation(8), ox+17, oy+43, func() {
		p.StrokePath(path, 3, rgbHex(0x8a97a6))
	})
}
