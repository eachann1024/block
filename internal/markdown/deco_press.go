package markdown

import (
	"fmt"
	"strings"

	"block/internal/model"
	"block/internal/theme"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func init() {
	registerThemeDeco(model.ExportThemePress, themeDeco{
		Scene: pressScene,
		Under: pressUnder,
		Block: pressBlock,
	})
}

type pressTOCBox struct {
	rect     ui.Rect
	titleLay *shapedTextLayout
	items    []pressTOCItem
}

type pressTOCItem struct {
	numLay  *shapedTextLayout
	textLay *shapedTextLayout
	y       float32
}

type pressDecoData struct {
	subLay    *shapedTextLayout
	subY      float32
	toc       *pressTOCBox
	quoteMark *shapedTextLayout
}

func pressScene(sc *exportScene) {
	data := &pressDecoData{}
	sc.deco = data

	red := rgbHex(0x9c2b1f)
	ink := rgbHex(0x1f1a12)
	sec := rgbHex(0x5a5244)

	// 1. Optional AI subtitle below title.
	if sc.showTitle && sc.title.present && sc.ai != nil && strings.TrimSpace(sc.ai.Subtitle) != "" {
		sf := exportFont{Family: fontSerif, Size: 15, Italic: true, LineHeight: 1.45}
		data.subLay = shapeRichTextWith([]ui.Span{{
			Text: strings.TrimSpace(sc.ai.Subtitle),
			Style: s.Of(s.Font(fontSerif),
				s.FontSize(15),
				s.Italic(true),
				s.TextColor(sec)),
		}}, sf, ui.TextShape{Width: sc.contentWidth})
		_, sh := data.subLay.Size()
		data.subY = sc.title.textY + sc.title.h + 10
		if sc.title.bottomY > data.subY {
			data.subY = sc.title.bottomY + 4
		}
		if len(sc.blocks) > 0 {
			needY := data.subY + sh + 16
			if needY > sc.blocks[0].y {
				shiftBlocksFrom(sc, 0, needY-sc.blocks[0].y)
			}
		}
	}

	// 3. "要点速览" TOC box: prefer AI keypoints, else fall back to >= 2 H2 headings.
	var h2Texts []string
	firstH2 := -1
	for i := range sc.blocks {
		b := &sc.blocks[i]
		if b.kind.IsHeading() && b.headLevel == 2 {
			if firstH2 < 0 {
				firstH2 = i
			}
			txt := strings.TrimSpace(plainSpansText(b.rawSpans))
			if txt != "" {
				h2Texts = append(h2Texts, txt)
			}
		}
	}
	if sc.ai != nil && len(sc.ai.Keypoints) > 0 && len(sc.blocks) > 0 {
		insertIdx := firstH2
		if insertIdx < 0 {
			insertIdx = 0
		}
		toc := buildPressTOC(sc, insertIdx, sc.ai.Keypoints, red, ink)
		data.toc = toc
		shiftBlocksFrom(sc, insertIdx, toc.rect.H+22)
	} else if firstH2 >= 0 && len(h2Texts) >= 2 {
		toc := buildPressTOC(sc, firstH2, h2Texts, red, ink)
		data.toc = toc
		shiftBlocksFrom(sc, firstH2, toc.rect.H+22)
	}

	// 4. Pull quote: add top space for the large red opening quote mark.
	qf := exportFont{Family: fontSerif, Size: 40, Weight: 900, LineHeight: 0.9}
	data.quoteMark = shapeRichTextWith([]ui.Span{{
		Text: "“",
		Style: s.Of(s.Font(fontSerif),
			s.FontSize(40),
			s.FontWeight(900),
			s.TextColor(red)),
	}}, qf, ui.TextShape{Width: sc.contentWidth, Align: s.Center})

	for i := 0; i < len(sc.blocks); i++ {
		if sc.blocks[i].kind != model.BlockQuote {
			continue
		}
		const extra = float32(22)
		sc.blocks[i].h += extra
		sc.blocks[i].textY += extra
		shiftBlocksFrom(sc, i+1, extra)
	}
}

func buildPressTOC(sc *exportScene, firstH2 int, h2Texts []string, red, ink s.Color) *pressTOCBox {
	boxX := sc.marginLeft
	boxY := sc.blocks[firstH2].y
	boxW := sc.contentWidth
	padX, padY := float32(16), float32(14)

	tf := exportFont{Family: fontSerif, Size: 13, Weight: 700, LineHeight: 1.3}
	titleLay := shapeRichTextWith([]ui.Span{{
		Text: theme.Tr("要点速览", "HIGHLIGHTS"),
		Style: s.Of(s.Font(fontSerif),
			s.FontSize(13),
			s.FontWeight(700),
			s.LetterSpacing(13*0.25),
			s.TextColor(red)),
	}}, tf, ui.TextShape{Width: boxW - padX*2})
	_, th := titleLay.Size()

	curY := boxY + padY + th + 10
	itemFont := exportFont{Family: fontSerif, Size: 15, LineHeight: 1.65}
	numW := float32(34)
	items := make([]pressTOCItem, 0, len(h2Texts))
	for i, txt := range h2Texts {
		numStr := theme.Tr(chineseOrdinal(i+1)+"、", fmt.Sprintf("%d.", i+1))
		nLay := shapeRichTextWith([]ui.Span{{
			Text: numStr,
			Style: s.Of(s.Font(fontSerif),
				s.FontSize(15),
				s.TextColor(red)),
		}}, itemFont, ui.TextShape{Width: numW})
		tLay := shapeRichTextWith([]ui.Span{{
			Text: txt,
			Style: s.Of(s.Font(fontSerif),
				s.FontSize(15),
				s.TextColor(ink)),
		}}, itemFont, ui.TextShape{Width: boxW - padX*2 - numW})
		_, ih := tLay.Size()
		items = append(items, pressTOCItem{
			numLay:  nLay,
			textLay: tLay,
			y:       curY,
		})
		curY += ih + 4
	}
	boxH := (curY - boxY) + padY - 4
	return &pressTOCBox{
		rect:     ui.Rect{X: boxX, Y: boxY, W: boxW, H: boxH},
		titleLay: titleLay,
		items:    items,
	}
}

func pressUnder(p *ui.Painter, sc *exportScene, from, to float32) {
	data, ok := sc.deco.(*pressDecoData)
	if !ok || data == nil {
		return
	}
	red := rgbHex(0x9c2b1f)
	ink := rgbHex(0x1f1a12)

	// Optional AI subtitle below title
	if data.subLay != nil {
		_, sh := data.subLay.Size()
		if inBand(data.subY, data.subY+sh, from, to, 12) {
			paintTextLayout(p, data.subLay, sc.marginLeft, data.subY, rgbHex(0x5a5244))
		}
	}

	// Highlights TOC box
	if data.toc != nil && inBand(data.toc.rect.Y, data.toc.rect.Y+data.toc.rect.H, from, to, 12) {
		r := data.toc.rect
		p.Fill(r, rgbaHex(0xffffff, 0.22), 0)
		p.Border(r, ink, 1, 0)
		paintTextLayout(p, data.toc.titleLay, r.X+16, r.Y+14, red)
		for _, it := range data.toc.items {
			paintTextLayout(p, it.numLay, r.X+16, it.y, red)
			paintTextLayout(p, it.textLay, r.X+16+34, it.y, ink)
		}
	}
}

func pressBlock(p *ui.Painter, sc *exportScene, b *paintedBlock) bool {
	data, ok := sc.deco.(*pressDecoData)
	if !ok || data == nil {
		return false
	}
	ink := rgbHex(0x1f1a12)
	red := rgbHex(0x9c2b1f)

	// H2 thick top rule
	if b.kind.IsHeading() && b.headLevel == 2 {
		p.Fill(ui.Rect{X: b.x, Y: b.y - 8, W: b.w, H: 2}, ink, 0)
		return false
	}

	// Pull quote: 3px top rule, 1px bottom rule, centered large red quote mark.
	if b.kind == model.BlockQuote {
		p.Fill(ui.Rect{X: b.x, Y: b.y, W: b.w, H: 3}, ink, 0)
		p.Fill(ui.Rect{X: b.x, Y: b.y + b.h - 1, W: b.w, H: 1}, ink, 0)
		if data.quoteMark != nil {
			paintTextLayout(p, data.quoteMark, b.x, b.y+8, red)
		}
		if b.layout != nil {
			paintTextLayout(p, b.layout, b.textX, b.textY, b.textColor)
		}
		return true
	}

	return false
}

func plainSpansText(spans []model.Span) string {
	var b strings.Builder
	for _, sp := range spans {
		b.WriteString(sp.Text)
	}
	return b.String()
}
