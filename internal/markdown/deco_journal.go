package markdown

import (
	"math"
	"strconv"
	"strings"

	"block/internal/model"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerThemeDeco(model.ExportThemeJournal, themeDeco{
		Scene: journalDecoScene,
		Block: journalDecoBlock,
		Over:  journalDecoOver,
	})
}

const journalKaiFont = "Kaiti SC, STKaiti, KaiTi, serif"

type journalMarginNote struct {
	lay    *shapedTextLayout
	textX  float32
	textY  float32
	arrowX float32
	arrowY float32
	arrowW float32
	y0, y1 float32
}

type journalSticker struct {
	lay *shapedTextLayout
	cx  float32
	cy  float32
	r   float32
}

type journalDecoData struct {
	firstImgIdx     int
	firstImgHasNote bool
	notes           []journalMarginNote
	sticker         *journalSticker
}

// journalDecoScene alternates Polaroid tilt and washi tape colours across
// consecutive images, gives caption-less Polaroids a proper wide bottom margin,
// and records the first image index for the decorative hand-drawn arrow.
func journalDecoScene(sc *exportScene) {
	data := &journalDecoData{firstImgIdx: -1}
	angles := []float32{-1.6, 1.4, -1.8, 1.2}
	tapes := []s.Color{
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

	if sc.ai != nil {
		buildJournalAIDeco(sc, data)
	}
	sc.deco = data
}

func buildJournalAIDeco(sc *exportScene, data *journalDecoData) {
	orange := rgbHex(0xe08a1e)
	rightEdge := sc.marginLeft + sc.contentWidth

	// Index images and H2 headings (1-based) after all Y shifts are finalized.
	imgBlocks := map[int]int{}
	h2Blocks := map[int]int{}
	imgN, h2N := 0, 0
	for i := range sc.blocks {
		b := &sc.blocks[i]
		if b.kind == model.BlockImage && b.img != nil {
			imgN++
			imgBlocks[imgN] = i
		} else if b.kind.IsHeading() && b.headLevel == 2 {
			h2N++
			h2Blocks[h2N] = i
		}
	}

	// 1. Margin handwritten notes (up to 3), placed only in guaranteed whitespace.
	noteFont := exportFont{Family: journalKaiFont, Size: 13, LineHeight: 1.35}
	for _, n := range sc.ai.Notes {
		if len(data.notes) >= 3 {
			break
		}
		txt := strings.TrimSpace(n.Text)
		if txt == "" {
			continue
		}
		parts := strings.SplitN(strings.ToLower(strings.TrimSpace(n.Anchor)), ":", 2)
		if len(parts) != 2 {
			continue
		}
		ord, err := strconv.Atoi(parts[1])
		if err != nil || ord <= 0 {
			continue
		}
		switch parts[0] {
		case "image":
			idx, ok := imgBlocks[ord]
			if !ok {
				continue
			}
			b := sc.blocks[idx]
			f := b.frame
			if f.W <= 0 {
				f = b.img.dst
			}
			avail := rightEdge - (f.X + f.W)
			if avail < 96 {
				continue
			}
			textW := minFloat32(avail-18, 128)
			lay := shapeRichTextWith([]ui.Span{{
				Text: txt, Style: s.Of(s.Font(journalKaiFont), s.FontSize(13), s.TextColor(orange)),
			}}, noteFont, ui.TextShape{Width: textW})
			_, lh := lay.Size()
			ax := f.X + f.W + 8
			ay := f.Y + f.H*0.24
			data.notes = append(data.notes, journalMarginNote{
				lay:    lay,
				textX:  ax + 6,
				textY:  ay - lh - 4,
				arrowX: ax,
				arrowY: ay,
				arrowW: minFloat32(64, avail-16),
				y0:     ay - lh - 8,
				y1:     ay + 40,
			})
			if idx == data.firstImgIdx {
				data.firstImgHasNote = true
			}
		case "h2":
			idx, ok := h2Blocks[ord]
			if !ok {
				continue
			}
			b := sc.blocks[idx]
			if b.layout == nil {
				continue
			}
			maxRight := b.textX
			for _, ln := range b.layout.Lines() {
				if r := b.textX + ln.Rect.X + ln.Rect.W; r > maxRight {
					maxRight = r
				}
			}
			avail := rightEdge - maxRight
			if avail < 110 {
				continue
			}
			arrowW := float32(28)
			textW := minFloat32(avail-arrowW-18, 140)
			lay := shapeRichTextWith([]ui.Span{{
				Text: txt, Style: s.Of(s.Font(journalKaiFont), s.FontSize(13), s.TextColor(orange)),
			}}, noteFont, ui.TextShape{Width: textW})
			_, lh := lay.Size()
			ax := maxRight + 10
			ay := b.textY + b.h*0.45
			data.notes = append(data.notes, journalMarginNote{
				lay:    lay,
				textX:  ax + arrowW + 6,
				textY:  ay - lh*0.5,
				arrowX: ax,
				arrowY: ay,
				arrowW: arrowW,
				y0:     minFloat32(ay-lh*0.5, b.y) - 6,
				y1:     maxFloat32(ay+lh*0.5, b.y+b.h) + 6,
			})
		}
	}

	// 2. Small circular sticker near the top-right of the title area if whitespace allows.
	if stickerTxt := strings.TrimSpace(sc.ai.Sticker); stickerTxt != "" && sc.title.present && sc.title.layout != nil {
		const r = float32(26)
		cx := rightEdge - r - 6
		cy := sc.title.textY + minFloat32(sc.title.h*0.5, 24)
		maxRight := sc.title.textX
		for _, ln := range sc.title.layout.Lines() {
			if rx := sc.title.textX + ln.Rect.X + ln.Rect.W; rx > maxRight {
				maxRight = rx
			}
		}
		if cx-r > maxRight+14 {
			sf := exportFont{Family: journalKaiFont, Size: 12, Weight: 700, LineHeight: 1.1}
			lay := shapeRichTextWith([]ui.Span{{
				Text: stickerTxt, Style: s.Of(s.Font(journalKaiFont), s.FontSize(12), s.FontWeight(700), s.TextColor(rgbHex(0xb85d19))),
			}}, sf, ui.TextShape{Width: r * 1.8})
			data.sticker = &journalSticker{lay: lay, cx: cx, cy: cy, r: r}
		}
	}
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
		p.Transform(ui.Rotation(b.quoteAngle).Around(cx, cy), func() {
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
		p.Transform(ui.Rotation(tilt).Around(bcx, bcy), func() {
			p.Border(box, b.todoBorder, 1.5, 3)
		})
		if b.checked {
			// Hand-drawn orange checkmark extending slightly past the top-right corner.
			chk := &ui.Path{}
			chk.MoveTo(b.x+4, cy-0.5).LineTo(b.x+8, cy+3.8).LineTo(b.x+17.5, cy-7.5)
			chk.Cap(ui.RoundCap).Join(ui.RoundJoin)
			p.StrokePath(chk, 2.2, b.todoCheck)
		}
		if b.layout != nil {
			paintTextLayout(p, b.layout, b.textX, b.textY, b.textColor)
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

	// 2. Decorative hand-drawn curved arrow pointing to the first Polaroid image
	// (skipped if an AI margin note already annotates it).
	data, _ := sc.deco.(*journalDecoData)
	if data == nil {
		return
	}
	col := rgbHex(0xe08a1e)

	if data.sticker != nil && inBand(data.sticker.cy-data.sticker.r, data.sticker.cy+data.sticker.r, from, to, 12) {
		st := data.sticker
		p.Transform(ui.Rotation(-8).Around(st.cx, st.cy), func() {
			circle := (&ui.Path{}).Circle(st.cx, st.cy, st.r)
			p.FillPath(circle, rgbHex(0xfff3c4))
			p.StrokePath(circle, 1.4, col)
			lw, lh := st.lay.Size()
			paintTextLayout(p, st.lay, st.cx-lw*0.5, st.cy-lh*0.5, rgbHex(0xb85d19))
		})
	}

	for _, mn := range data.notes {
		if !inBand(mn.y0, mn.y1, from, to, 16) {
			continue
		}
		// Small hand-drawn arrow pointing left toward the anchor.
		shaft := (&ui.Path{}).
			MoveTo(mn.arrowX+mn.arrowW, mn.arrowY-4).
			QuadTo(mn.arrowX+mn.arrowW*0.45, mn.arrowY-10, mn.arrowX+4, mn.arrowY+6)
		shaft.Cap(ui.RoundCap)
		p.StrokePath(shaft, 1.8, col)

		head := (&ui.Path{}).
			MoveTo(mn.arrowX+2, mn.arrowY-2).
			LineTo(mn.arrowX+3, mn.arrowY+7).
			LineTo(mn.arrowX+12, mn.arrowY+5)
		head.Cap(ui.RoundCap).Join(ui.RoundJoin)
		p.StrokePath(head, 1.8, col)

		paintTextLayout(p, mn.lay, mn.textX, mn.textY, col)
	}

	if data.firstImgHasNote || data.firstImgIdx < 0 || data.firstImgIdx >= len(sc.blocks) {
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

	p.Transform(ui.Rotation(8).Around(ox+17, oy+43), func() {
		p.StrokePath(path, 3, rgbHex(0x8a97a6))
	})
}
