package markdown

import (
	"strings"

	"block/internal/model"
	"block/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerThemeDeco(model.ExportThemeBrief, themeDeco{
		Scene: briefDecoScene,
		Under: briefDecoUnder,
		Block: briefDecoBlock,
	})
}

type briefDecoData struct {
	summaryIdx int
	aiBodyLay  *shapedTextLayout
	aiBodyY    float32
	labelLay   *shapedTextLayout
	labelY     float32
	boxRect    ui.Rect
}

// briefDecoScene prefers an AI summary box above the body when present;
// otherwise turns the first paragraph before the first H2 into a light
// blue-grey summary card with a navy "摘要" / "Summary" label, matching Brief.dc.html.
func briefDecoScene(sc *exportScene) {
	data := &briefDecoData{summaryIdx: -1}
	const padX = float32(20)
	const padY = float32(16)
	const labelGap = float32(6)

	if sc.ai != nil && strings.TrimSpace(sc.ai.Summary) != "" && len(sc.blocks) > 0 {
		boxX := sc.marginLeft
		boxY := sc.blocks[0].y
		boxW := sc.contentWidth
		innerW := maxFloat32(boxW-2*padX, 60)

		labelText := theme.Tr("摘要", "Summary")
		labelFont := exportFont{Family: fontSans, Size: 13, Weight: 700, LineHeight: 1.3}
		labelLay := shapeRichTextWith([]ui.Span{{
			Text: labelText, Style: s.Of(s.Font(fontSans), s.FontSize(13), s.FontWeight(700)),
		}}, labelFont, ui.TextShape{Width: innerW})
		_, labelH := labelLay.Size()

		bodyCol := rgbHex(0x2c3440)
		bodyFont := exportFont{Family: sc.pal.BodyFamily, Size: 16, LineHeight: 1.85}
		bodyLay := shapeRichTextWith([]ui.Span{{
			Text: strings.TrimSpace(sc.ai.Summary),
			Style: s.Of(s.Font(sc.pal.BodyFamily),
				s.FontSize(16),
				s.TextColor(bodyCol)),
		}}, bodyFont, ui.TextShape{Width: innerW})
		_, bodyH := bodyLay.Size()

		boxH := padY + labelH + labelGap + bodyH + padY
		data.labelLay = labelLay
		data.labelY = boxY + padY
		data.aiBodyLay = bodyLay
		data.aiBodyY = boxY + padY + labelH + labelGap
		data.boxRect = ui.Rect{X: boxX, Y: boxY, W: boxW, H: boxH}
		shiftBlocksFrom(sc, 0, boxH+20)
		sc.deco = data
		return
	}

	for i := range sc.blocks {
		b := &sc.blocks[i]
		if b.kind == model.BlockHeading2 {
			break
		}
		if b.kind == model.BlockParagraph && b.layout != nil && b.quoteLevels == 0 {
			data.summaryIdx = i
			break
		}
	}
	if data.summaryIdx < 0 {
		sc.deco = data
		return
	}

	b := &sc.blocks[data.summaryIdx]

	labelText := theme.Tr("摘要", "Summary")
	labelFont := exportFont{Family: fontSans, Size: 13, Weight: 700, LineHeight: 1.3}
	labelLay := shapeRichTextWith([]ui.Span{{
		Text: labelText, Style: s.Of(s.Font(fontSans), s.FontSize(13), s.FontWeight(700)),
	}}, labelFont, ui.TextShape{Width: maxFloat32(b.w-2*padX, 60)})
	_, labelH := labelLay.Size()

	// Re-shape the paragraph to fit inside the padded summary box.
	innerW := maxFloat32(b.w-2*padX, 60)
	bodyCol := rgbHex(0x2c3440)
	if len(b.rawSpans) > 0 {
		font := exportFont{Family: sc.pal.BodyFamily, Size: 16, LineHeight: 1.85}
		spans := toUISpansWith(b.rawSpans, sc.pal, sc.legacy, spanStyleOpts{
			family: sc.pal.BodyFamily, size: 16, defaultFG: bodyCol,
		})
		b.layout = shapeRichTextWith(spans, font, ui.TextShape{Width: innerW})
	}
	_, bodyH := b.layout.Size()
	oldH := b.h
	newH := padY + labelH + labelGap + bodyH + padY
	delta := newH - oldH

	b.h = newH
	b.textX = b.x + padX
	b.textY = b.y + padY + labelH + labelGap
	b.textColor = bodyCol

	data.labelLay = labelLay
	data.labelY = b.y + padY
	data.boxRect = ui.Rect{X: b.x, Y: b.y, W: b.w, H: newH}

	if delta != 0 {
		for i := data.summaryIdx + 1; i < len(sc.blocks); i++ {
			nb := &sc.blocks[i]
			nb.y += delta
			nb.textY += delta
			nb.labelY += delta
			if nb.frame.W > 0 {
				nb.frame.Y += delta
			}
			if nb.img != nil {
				nb.img.dst.Y += delta
			}
			if nb.table != nil {
				for r := range nb.table.rows {
					nb.table.rows[r].y += delta
				}
			}
		}
		sc.bodyBottom += delta
		if sc.footer.present {
			sc.footer.y += delta
			sc.footer.textY += delta
		}
		sc.height += delta
	}
	sc.deco = data
}

func briefDecoUnder(p *ui.Painter, sc *exportScene, from, to float32) {
	data, _ := sc.deco.(*briefDecoData)
	if data == nil || data.aiBodyLay == nil {
		return
	}
	if !inBand(data.boxRect.Y, data.boxRect.Y+data.boxRect.H, from, to, 8) {
		return
	}
	p.Fill(data.boxRect, rgbHex(0xf3f6fa), 6)
	if data.labelLay != nil {
		paintTextLayout(p, data.labelLay, data.boxRect.X+20, data.labelY, sc.pal.Accent)
	}
	paintTextLayout(p, data.aiBodyLay, data.boxRect.X+20, data.aiBodyY, rgbHex(0x2c3440))
}

func briefDecoBlock(p *ui.Painter, sc *exportScene, b *paintedBlock) bool {
	data, _ := sc.deco.(*briefDecoData)
	if data == nil || data.summaryIdx < 0 || data.summaryIdx >= len(sc.blocks) {
		return false
	}
	target := &sc.blocks[data.summaryIdx]
	if b.y != target.y || b.kind != model.BlockParagraph {
		return false
	}
	p.Fill(data.boxRect, rgbHex(0xf3f6fa), 6)
	if data.labelLay != nil {
		paintTextLayout(p, data.labelLay, data.boxRect.X+20, data.labelY, sc.pal.Accent)
	}
	if b.layout != nil {
		paintTextLayout(p, b.layout, b.textX, b.textY, b.textColor)
	}
	return true
}
