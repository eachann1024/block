package markdown

import (
	"fmt"
	"strings"

	"block/internal/model"
)

func init() {
	registerHTMLThemeDeco(model.ExportThemePoster, htmlThemeDeco{
		CSS:         posterHTMLCSS,
		AfterHeader: posterHTMLAfterHeader,
		Block:       posterHTMLBlock,
		End:         posterHTMLEnd,
	})
}

func posterHTMLCSS(c *htmlDecoCtx) string {
	return `
.dk-poster-bgnum-anchor{position:relative;height:0;overflow:visible;pointer-events:none;z-index:0}
.dk-poster-bgnum{position:absolute;top:12px;right:-118px;width:238px;height:208px;pointer-events:none;z-index:0}
.dk-poster-pill{display:inline-block;padding:5px 12px;border:1.5px solid #e2471b;border-radius:999px;font-family:'HarmonyOS Sans SC',-apple-system,BlinkMacSystemFont,'PingFang SC',sans-serif;font-size:13px;font-weight:700;letter-spacing:.08em;line-height:1.2;color:#e2471b;margin:-6px 0 18px}
.dk-poster-h2{display:flex;align-items:baseline;gap:12px;margin:20px 0 8px}
.dk-poster-h2-num{font-family:'HarmonyOS Sans SC',-apple-system,BlinkMacSystemFont,'PingFang SC',sans-serif;font-size:42px;font-weight:900;line-height:1;color:#e2471b;flex-shrink:0}
.dk-poster-h2 h2{margin:0 !important}
.dk-poster-img figure{margin-bottom:28px !important}
.dk-poster-img figure>div{box-shadow:10px 10px 0 #e2471b}
.dk-poster-quote{position:relative}
.dk-poster-quote::before{content:"";position:absolute;left:-16px;top:6px;bottom:6px;min-height:24px;width:6px;background:#e2471b}
.dk-poster-barcode{display:none;position:relative;height:0;overflow:visible;z-index:2}
.dk-poster-barcode:has(+ .doc-footer){display:block}
.dk-poster-barcode-inner{position:absolute;left:0;top:36px;display:flex;flex-direction:column;gap:4px;text-decoration:none;color:inherit}
.dk-poster-barcode-label{font-family:'JetBrains Mono',Menlo,monospace;font-size:9px;font-weight:600;letter-spacing:1.4px;line-height:1.1;color:#141414}
.dk-poster-barcode:has(+ .doc-footer)+.doc-footer{min-height:54px;align-items:flex-end}
.dk-poster-barcode:has(+ .doc-footer)+.doc-footer>span:first-child{visibility:hidden}
`
}

func posterHTMLAfterHeader(c *htmlDecoCtx) string {
	h2Count := 0
	for i := range c.Blocks {
		if c.Blocks[i].Kind == model.BlockHeading2 {
			h2Count++
		}
	}
	digits := "01"
	if h2Count > 0 {
		digits = fmt.Sprintf("%02d", h2Count)
	} else if d := c.Vars.expand("{date}"); len(d) >= 4 {
		digits = d[2:4]
	}

	const digitW, digitH, gap = 110.0, 200.0, 14.0
	var sb strings.Builder
	if c.ShowTitle && c.AI != nil {
		pillText := strings.TrimSpace(c.AI.Sticker)
		if pillText == "" {
			pillText = strings.TrimSpace(c.AI.Subtitle)
		}
		if pillText != "" {
			sb.WriteString(`<div class="dk-poster-pill">` + escapeHTMLText(pillText) + `</div>`)
		}
	}
	sb.WriteString(`<div class="dk-poster-bgnum-anchor" aria-hidden="true"><svg class="dk-poster-bgnum" viewBox="0 0 238 208" fill="none" stroke="rgba(20,20,20,0.09)" stroke-width="2.2">`)
	for i, ch := range strings.TrimSpace(digits) {
		dx := 2.0 + float64(i)*(digitW+gap)
		sb.WriteString(posterOutlineDigitSVG(ch, dx, 4.0, digitW, digitH))
	}
	sb.WriteString(`</svg></div>`)
	return sb.String()
}

func posterOutlineDigitSVG(ch rune, x, y, w, h float64) string {
	r := w * 0.28
	midY := y + h*0.5
	switch ch {
	case '0':
		return fmt.Sprintf(`<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="%.1f"/>`, x, y, w, h, r)
	case '1':
		return fmt.Sprintf(`<path d="M%.1f %.1f L%.1f %.1f L%.1f %.1f M%.1f %.1f L%.1f %.1f"/>`,
			x+w*0.25, y+h*0.18, x+w*0.55, y, x+w*0.55, y+h, x+w*0.2, y+h, x+w*0.85, y+h)
	case '2':
		return fmt.Sprintf(`<path d="M%.1f %.1f Q%.1f %.1f %.1f %.1f Q%.1f %.1f %.1f %.1f L%.1f %.1f L%.1f %.1f"/>`,
			x, y+h*0.22, x, y, x+w*0.5, y, x+w, y, x+w, y+h*0.25, x, y+h, x+w, y+h)
	case '3':
		return fmt.Sprintf(`<path d="M%.1f %.1f Q%.1f %.1f %.1f %.1f Q%.1f %.1f %.1f %.1f Q%.1f %.1f %.1f %.1f Q%.1f %.1f %.1f %.1f Q%.1f %.1f %.1f %.1f Q%.1f %.1f %.1f %.1f"/>`,
			x, y+h*0.18, x, y, x+w*0.5, y, x+w, y, x+w, y+h*0.25, x+w, midY, x+w*0.45, midY,
			x+w, midY, x+w, y+h*0.75, x+w, y+h, x+w*0.5, y+h, x, y+h, x, y+h*0.82)
	case '4':
		return fmt.Sprintf(`<path d="M%.1f %.1f L%.1f %.1f L%.1f %.1f L%.1f %.1f"/>`,
			x+w*0.72, y+h, x+w*0.72, y, x, y+h*0.66, x+w, y+h*0.66)
	case '5':
		return fmt.Sprintf(`<path d="M%.1f %.1f L%.1f %.1f L%.1f %.1f Q%.1f %.1f %.1f %.1f Q%.1f %.1f %.1f %.1f Q%.1f %.1f %.1f %.1f"/>`,
			x+w, y, x+w*0.08, y, x+w*0.05, y+h*0.45, x+w, y+h*0.38, x+w, y+h*0.72,
			x+w, y+h, x+w*0.48, y+h, x, y+h, x, y+h*0.82)
	case '6':
		return fmt.Sprintf(`<path d="M%.1f %.1f Q%.1f %.1f %.1f %.1f Q%.1f %.1f %.1f %.1f"/><rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="%.1f"/>`,
			x+w*0.85, y+h*0.12, x+w*0.5, y, x+w*0.18, y+h*0.2, x, y+h*0.5, x, y+h*0.72,
			x, y+h*0.44, w, h*0.56, r)
	case '7':
		return fmt.Sprintf(`<path d="M%.1f %.1f L%.1f %.1f L%.1f %.1f"/>`,
			x, y, x+w, y, x+w*0.35, y+h)
	case '8':
		return fmt.Sprintf(`<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="%.1f"/><rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="%.1f"/>`,
			x+w*0.06, y, w*0.88, h*0.48, r, x, y+h*0.48, w, h*0.52, r)
	case '9':
		return fmt.Sprintf(`<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="%.1f"/><path d="M%.1f %.1f L%.1f %.1f Q%.1f %.1f %.1f %.1f Q%.1f %.1f %.1f %.1f"/>`,
			x, y, w, h*0.54, r,
			x+w, y+h*0.35, x+w, y+h*0.75, x+w, y+h, x+w*0.45, y+h, x+w*0.1, y+h, x+w*0.08, y+h*0.85)
	}
	return ""
}

func posterHTMLBlock(_ *htmlDecoCtx, b *model.Block, _ int, st *htmlRenderState) (string, string, bool) {
	switch b.Kind {
	case model.BlockHeading2:
		num := fmt.Sprintf("%02d", st.h2Count+1)
		return `<div class="dk-poster-h2"><span class="dk-poster-h2-num">` + num + `</span>`, `</div>`, false
	case model.BlockImage:
		return `<div class="dk-poster-img">`, `</div>`, false
	case model.BlockQuote:
		return `<div class="dk-poster-quote">`, `</div>`, false
	}
	return "", "", false
}

func posterHTMLEnd(c *htmlDecoCtx) string {
	if !c.Watermark {
		return ""
	}
	seed := c.Vars.expand("{title}") + "|" + c.Vars.expand("{date}")
	bars, totalW := buildPosterBarcode(seed, 112)
	if len(bars) == 0 {
		return ""
	}
	wm := c.Vars.expand("{watermark}")
	var sb strings.Builder
	sb.WriteString(`<div class="dk-poster-barcode">`)
	if wm == posterSiteLabel {
		sb.WriteString(`<a class="dk-poster-barcode-inner" href="` + posterSiteURL + `" target="_blank" rel="noopener">`)
	} else {
		sb.WriteString(`<div class="dk-poster-barcode-inner">`)
	}
	sb.WriteString(fmt.Sprintf(`<svg width="%.0f" height="18" viewBox="0 0 %.1f 18" fill="#141414" aria-hidden="true">`, totalW, totalW))
	for _, bar := range bars {
		sb.WriteString(fmt.Sprintf(`<rect x="%.1f" y="0" width="%.1f" height="18"/>`, bar.x, bar.w))
	}
	sb.WriteString(`</svg>`)
	sb.WriteString(`<span class="dk-poster-barcode-label">` + escapeHTMLText(wm) + `</span>`)
	if wm == posterSiteLabel {
		sb.WriteString(`</a></div>`)
	} else {
		sb.WriteString(`</div></div>`)
	}
	return sb.String()
}
