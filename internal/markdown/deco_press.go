package markdown

import (
	"fmt"
	"strings"
	"time"

	"block/internal/model"
	"block/internal/theme"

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
	titleLay *ui.TextLayout
	items    []pressTOCItem
}

type pressTOCItem struct {
	numLay  *ui.TextLayout
	textLay *ui.TextLayout
	y       float32
}

type pressDecoData struct {
	issueLay   *ui.TextLayout
	issueY     float32
	issueRuleY float32
	badgeLay   *ui.TextLayout
	badgeRect  ui.Rect
	badgeRuleY float32
	subLay     *ui.TextLayout
	subY       float32
	toc        *pressTOCBox
	quoteMark  *ui.TextLayout
}

func pressScene(sc *exportScene) {
	data := &pressDecoData{}
	sc.deco = data

	red := rgbHex(0x9c2b1f)
	ink := rgbHex(0x1f1a12)
	sec := rgbHex(0x5a5244)
	paper := rgbHex(0xf5eedc)

	now := sc.now
	if now.IsZero() {
		now = time.Now()
	}

	// 1. Issue line below masthead: "第 N 期 · {dateCN} · 星期几"
	if sc.showTitle && sc.meta.present {
		issueStr := formatPressIssueLine(now)
		isf := ui.Font{Family: fontSerif, Size: 12, LineHeight: 1.3}
		data.issueLay = ui.ShapeRichTextWith([]ui.Span{{
			Text:          issueStr,
			Font:          fontSerif,
			Size:          12,
			LetterSpacing: 12 * 0.1,
			Color:         sec,
		}}, isf, ui.TextShape{Width: sc.contentWidth, Align: ui.Center})
		_, ih := data.issueLay.Size()
		data.issueY = sc.meta.y + sc.meta.h + 8
		data.issueRuleY = data.issueY + ih + 8
		shift := ih + 22
		shiftTitleAndBody(sc, shift)
	}

	// 2. "头条" / "HEADLINE" red badge + horizontal rule above title.
	if sc.showTitle && sc.title.present {
		badgeText := theme.Tr("头条", "HEADLINE")
		bf := ui.Font{Family: fontSerif, Size: 12, Weight: 700, LineHeight: 1.2}
		data.badgeLay = ui.ShapeRichTextWith([]ui.Span{{
			Text:          badgeText,
			Font:          fontSerif,
			Size:          12,
			Weight:        700,
			LetterSpacing: 12 * 0.12,
			Color:         paper,
		}}, bf, ui.TextShape{Width: 160})
		bw, bh := data.badgeLay.Size()
		badgeY := sc.title.y
		data.badgeRect = ui.Rect{X: sc.marginLeft, Y: badgeY, W: bw + 16, H: bh + 6}
		data.badgeRuleY = badgeY + data.badgeRect.H*0.5
		shiftTitleAndBody(sc, data.badgeRect.H+14)

		// 2b. Optional AI subtitle below title.
		if sc.ai != nil && strings.TrimSpace(sc.ai.Subtitle) != "" {
			sf := ui.Font{Family: fontSerif, Size: 15, Italic: true, LineHeight: 1.45}
			data.subLay = ui.ShapeRichTextWith([]ui.Span{{
				Text:   strings.TrimSpace(sc.ai.Subtitle),
				Font:   fontSerif,
				Size:   15,
				Italic: true,
				Color:  sec,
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
	qf := ui.Font{Family: fontSerif, Size: 40, Weight: 900, LineHeight: 0.9}
	data.quoteMark = ui.ShapeRichTextWith([]ui.Span{{
		Text:   "“",
		Font:   fontSerif,
		Size:   40,
		Weight: 900,
		Color:  red,
	}}, qf, ui.TextShape{Width: sc.contentWidth, Align: ui.Center})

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

func buildPressTOC(sc *exportScene, firstH2 int, h2Texts []string, red, ink ui.Color) *pressTOCBox {
	boxX := sc.marginLeft
	boxY := sc.blocks[firstH2].y
	boxW := sc.contentWidth
	padX, padY := float32(16), float32(14)

	tf := ui.Font{Family: fontSerif, Size: 13, Weight: 700, LineHeight: 1.3}
	titleLay := ui.ShapeRichTextWith([]ui.Span{{
		Text:          theme.Tr("要点速览", "HIGHLIGHTS"),
		Font:          fontSerif,
		Size:          13,
		Weight:        700,
		LetterSpacing: 13 * 0.25,
		Color:         red,
	}}, tf, ui.TextShape{Width: boxW - padX*2})
	_, th := titleLay.Size()

	curY := boxY + padY + th + 10
	itemFont := ui.Font{Family: fontSerif, Size: 15, LineHeight: 1.65}
	numW := float32(34)
	items := make([]pressTOCItem, 0, len(h2Texts))
	for i, txt := range h2Texts {
		numStr := theme.Tr(chineseOrdinal(i+1)+"、", fmt.Sprintf("%d.", i+1))
		nLay := ui.ShapeRichTextWith([]ui.Span{{
			Text:  numStr,
			Font:  fontSerif,
			Size:  15,
			Color: red,
		}}, itemFont, ui.TextShape{Width: numW})
		tLay := ui.ShapeRichTextWith([]ui.Span{{
			Text:  txt,
			Font:  fontSerif,
			Size:  15,
			Color: ink,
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
	ruleCol := rgbHex(0x8c826e)
	red := rgbHex(0x9c2b1f)
	ink := rgbHex(0x1f1a12)

	// Issue line
	if data.issueLay != nil && inBand(data.issueY, data.issueRuleY+4, from, to, 12) {
		p.TextLayout(data.issueLay, sc.marginLeft, data.issueY, rgbHex(0x5a5244))
		p.Line(sc.marginLeft, data.issueRuleY, sc.marginLeft+sc.contentWidth, data.issueRuleY, 0.8, ruleCol)
	}

	// Headline badge + rule
	if data.badgeLay != nil && inBand(data.badgeRect.Y, data.badgeRect.Y+data.badgeRect.H, from, to, 8) {
		p.Fill(data.badgeRect, red, 0)
		p.TextLayout(data.badgeLay, data.badgeRect.X+8, data.badgeRect.Y+3, rgbHex(0xf5eedc))
		rx := data.badgeRect.X + data.badgeRect.W + 10
		if rx < sc.marginLeft+sc.contentWidth {
			p.Line(rx, data.badgeRuleY, sc.marginLeft+sc.contentWidth, data.badgeRuleY, 1, ruleCol)
		}
	}

	// Optional AI subtitle below title
	if data.subLay != nil {
		_, sh := data.subLay.Size()
		if inBand(data.subY, data.subY+sh, from, to, 12) {
			p.TextLayout(data.subLay, sc.marginLeft, data.subY, rgbHex(0x5a5244))
		}
	}

	// Highlights TOC box
	if data.toc != nil && inBand(data.toc.rect.Y, data.toc.rect.Y+data.toc.rect.H, from, to, 12) {
		r := data.toc.rect
		p.Fill(r, rgbaHex(0xffffff, 0.22), 0)
		p.Stroke(r, ink, 0, 1)
		p.TextLayout(data.toc.titleLay, r.X+16, r.Y+14, red)
		for _, it := range data.toc.items {
			p.TextLayout(it.numLay, r.X+16, it.y, red)
			p.TextLayout(it.textLay, r.X+16+34, it.y, ink)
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
			p.TextLayout(data.quoteMark, b.x, b.y+8, red)
		}
		if b.layout != nil {
			p.TextLayout(b.layout, b.textX, b.textY, b.textColor)
		}
		return true
	}

	return false
}

func formatPressIssueLine(t time.Time) string {
	weekdaysCN := [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}
	n := t.YearDay()
	cn := fmt.Sprintf("第 %03d 期 · %s · %s", n, t.Format("2006年1月2日"), weekdaysCN[t.Weekday()])
	en := fmt.Sprintf("ISSUE %03d · %s · %s", n, strings.ToUpper(t.Format("Jan 2, 2006")), strings.ToUpper(t.Format("Mon")))
	return theme.Tr(cn, en)
}

func shiftTitleAndBody(sc *exportScene, delta float32) {
	if delta == 0 {
		return
	}
	if sc.title.present {
		sc.title.y += delta
		sc.title.textY += delta
		sc.title.bottomY += delta
		sc.title.factsY += delta
	}
	shiftBlocksFrom(sc, 0, delta)
}

func plainSpansText(spans []model.Span) string {
	var b strings.Builder
	for _, sp := range spans {
		b.WriteString(sp.Text)
	}
	return b.String()
}
