package markdown

import (
	"fmt"
	"strings"

	"block/internal/model"
)

func init() {
	registerHTMLThemeDeco(model.ExportThemeNight, htmlThemeDeco{
		CSS:         nightHTMLCSS,
		Page:        nightHTMLPage,
		AfterHeader: nightHTMLAfterHeader,
		Block:       nightHTMLBlock,
	})
}

func nightHTMLCSS(c *htmlDecoCtx) string {
	return `
.page .paper{z-index:1}
.dk-night-glow{position:absolute;left:-60px;top:-80px;width:440px;height:360px;background:radial-gradient(circle at 35% 25%,rgba(232,166,66,.11) 0,rgba(232,166,66,0) 75%);pointer-events:none;z-index:0}
.dk-night-stars-top{position:absolute;left:0;right:0;top:0;height:86px;pointer-events:none;z-index:0}
.dk-night-stars-bot{position:absolute;left:0;right:0;bottom:0;height:44px;pointer-events:none;z-index:0}
.dk-night-stars-side{position:absolute;top:60px;bottom:20px;width:40px;pointer-events:none;z-index:0;background-repeat:repeat-y}
.dk-night-stars-l{left:0}
.dk-night-stars-r{right:0}
.dk-night-constellation{position:absolute;top:10px;right:20px;width:210px;height:68px;pointer-events:none;z-index:2}
.dk-night-title-accent{display:flex;align-items:center;gap:10px;margin:-20px 0 24px}
.dk-night-title-line{width:64px;height:1.2px;border-radius:1px;background:rgba(232,166,66,.5)}
.dk-night-title-dot{width:6px;height:6px;border-radius:50%;background:#e8a642;box-shadow:0 0 8px rgba(232,166,66,.75)}
.dk-night-h2{display:flex;align-items:center;gap:10px;margin:20px 0 8px}
.dk-night-h2 h2{margin:0!important}
.dk-night-moon-icon{flex-shrink:0;display:block}
`
}

func nightHTMLPage(c *htmlDecoCtx) string {
	var b strings.Builder

	// 1. Soft warm lamp glow at top-left.
	b.WriteString(`<div class="dk-night-glow" aria-hidden="true"></div>`)

	// Deterministic PRNG matching deco_night.go (xorshift32).
	seed := uint32(0x4e494748)
	nextF := func() float64 {
		seed ^= seed << 13
		seed ^= seed >> 17
		seed ^= seed << 5
		return float64(seed&0xffff) / 65535.0
	}

	w := float64(c.Width)
	if w <= 0 {
		w = 720
	}

	// 2. Top margin stars (avoiding top-right moon & constellation area).
	b.WriteString(fmt.Sprintf(`<svg class="dk-night-stars-top" viewBox="0 0 %.0f 86" preserveAspectRatio="none" aria-hidden="true">`, w))
	for i := 0; i < 24; i++ {
		sx := 18 + nextF()*(w-36)
		sy := 10 + nextF()*64
		if sx > w-245 && sy < 76 {
			continue
		}
		r := 0.7 + nextF()*1.5
		a := 0.22 + nextF()*0.55
		b.WriteString(fmt.Sprintf(`<circle cx="%.1f" cy="%.1f" r="%.2f" fill="#ffe6b4" fill-opacity="%.2f"/>`, sx, sy, r, a))
	}
	b.WriteString(`</svg>`)

	// 3. Left and right margin stars tiled vertically along the full page height.
	var leftSVG, rightSVG strings.Builder
	leftSVG.WriteString(`<svg xmlns='http://www.w3.org/2000/svg' width='40' height='440'>`)
	rightSVG.WriteString(`<svg xmlns='http://www.w3.org/2000/svg' width='40' height='440'>`)
	for y := 0.0; y < 440; y += 44 {
		lx := 6 + nextF()*24
		ly := y + nextF()*34
		lr := 0.7 + nextF()*1.5
		la := 0.22 + nextF()*0.55
		leftSVG.WriteString(fmt.Sprintf(`<circle cx='%.1f' cy='%.1f' r='%.2f' fill='#ffe6b4' fill-opacity='%.2f'/>`, lx, ly, lr, la))

		rx := 10 + nextF()*24
		ry := y + nextF()*34
		rr := 0.7 + nextF()*1.5
		ra := 0.22 + nextF()*0.55
		rightSVG.WriteString(fmt.Sprintf(`<circle cx='%.1f' cy='%.1f' r='%.2f' fill='#ffe6b4' fill-opacity='%.2f'/>`, rx, ry, rr, ra))
	}
	leftSVG.WriteString(`</svg>`)
	rightSVG.WriteString(`</svg>`)

	escSVG := func(s string) string {
		return strings.NewReplacer("#", "%23", "<", "%3C", ">", "%3E", " ", "%20").Replace(s)
	}
	b.WriteString(fmt.Sprintf(`<div class="dk-night-stars-side dk-night-stars-l" aria-hidden="true" style="background-image:url(&quot;data:image/svg+xml,%s&quot;)"></div>`, escSVG(leftSVG.String())))
	b.WriteString(fmt.Sprintf(`<div class="dk-night-stars-side dk-night-stars-r" aria-hidden="true" style="background-image:url(&quot;data:image/svg+xml,%s&quot;)"></div>`, escSVG(rightSVG.String())))

	// 4. Bottom margin stars.
	b.WriteString(fmt.Sprintf(`<svg class="dk-night-stars-bot" viewBox="0 0 %.0f 44" preserveAspectRatio="none" aria-hidden="true">`, w))
	for i := 0; i < 14; i++ {
		sx := 24 + nextF()*(w-48)
		sy := 6 + nextF()*30
		r := 0.7 + nextF()*1.5
		a := 0.22 + nextF()*0.55
		b.WriteString(fmt.Sprintf(`<circle cx="%.1f" cy="%.1f" r="%.2f" fill="#ffe6b4" fill-opacity="%.2f"/>`, sx, sy, r, a))
	}
	b.WriteString(`</svg>`)

	// 5. Top-right 4-star constellation + crescent moon.
	b.WriteString(`<svg class="dk-night-constellation" viewBox="0 0 210 68" aria-hidden="true">`)
	b.WriteString(`<polyline points="12,52 48,32 82,46 110,20" fill="none" stroke="rgba(232,166,66,0.45)" stroke-width="1"/>`)
	b.WriteString(`<circle cx="12" cy="52" r="2.0" fill="#f6ecdb"/>`)
	b.WriteString(`<circle cx="48" cy="32" r="2.5" fill="#f6ecdb"/>`)
	b.WriteString(`<circle cx="82" cy="46" r="2.0" fill="#f6ecdb"/>`)
	b.WriteString(`<circle cx="110" cy="20" r="2.5" fill="#f6ecdb"/>`)
	b.WriteString(`<path d="M168 38.5A12 12 0 1 1 153 23.5a9.6 9.6 0 0 0 15 15z" fill="none" stroke="#e8a642" stroke-width="2" stroke-linejoin="round"/>`)
	b.WriteString(`</svg>`)

	return b.String()
}

func nightHTMLAfterHeader(c *htmlDecoCtx) string {
	if !c.ShowTitle {
		return ""
	}
	return `<div class="dk-night-title-accent" aria-hidden="true"><span class="dk-night-title-line"></span><span class="dk-night-title-dot"></span></div>`
}

func nightHTMLBlock(c *htmlDecoCtx, b *model.Block, idx int, st *htmlRenderState) (string, string, bool) {
	if b.Kind != model.BlockHeading2 {
		return "", "", false
	}
	phase := st.h2Count % 5
	icon := nightHTMLMoonPhaseSVG(phase, idx, uiColorCSS(c.Pal.InnerCanvas))
	return `<div class="dk-night-h2">` + icon, `</div>`, false
}

func nightHTMLMoonPhaseSVG(phase, uid int, bg string) string {
	const amber = "#e8a642"
	clipID := fmt.Sprintf("dk-nm-%d", uid)
	switch phase % 5 {
	case 0: // 新月
		return fmt.Sprintf(`<svg class="dk-night-moon-icon" width="18" height="18" viewBox="0 0 18 18" aria-hidden="true"><circle cx="9" cy="9" r="7.5" fill="none" stroke="%s" stroke-width="1.4"/></svg>`, amber)
	case 1: // 峨眉月
		return fmt.Sprintf(`<svg class="dk-night-moon-icon" width="18" height="18" viewBox="0 0 18 18" aria-hidden="true"><defs><clipPath id="%s"><circle cx="9" cy="9" r="7.5"/></clipPath></defs><g clip-path="url(#%s)"><circle cx="9" cy="9" r="7.5" fill="%s"/><circle cx="5.4" cy="9" r="6.9" fill="%s"/></g><circle cx="9" cy="9" r="7.5" fill="none" stroke="%s" stroke-width="1.3"/></svg>`, clipID, clipID, amber, bg, amber)
	case 2: // 上弦月
		return fmt.Sprintf(`<svg class="dk-night-moon-icon" width="18" height="18" viewBox="0 0 18 18" aria-hidden="true"><defs><clipPath id="%s"><circle cx="9" cy="9" r="7.5"/></clipPath></defs><rect x="9" y="1.5" width="7.5" height="15" fill="%s" clip-path="url(#%s)"/><circle cx="9" cy="9" r="7.5" fill="none" stroke="%s" stroke-width="1.4"/></svg>`, clipID, amber, clipID, amber)
	case 3: // 盈凸月
		return fmt.Sprintf(`<svg class="dk-night-moon-icon" width="18" height="18" viewBox="0 0 18 18" aria-hidden="true"><defs><clipPath id="%s"><circle cx="9" cy="9" r="7.5"/></clipPath></defs><g clip-path="url(#%s)"><circle cx="9" cy="9" r="7.5" fill="%s"/><circle cx="0.4" cy="9" r="6.9" fill="%s"/></g><circle cx="9" cy="9" r="7.5" fill="none" stroke="%s" stroke-width="1.3"/></svg>`, clipID, clipID, amber, bg, amber)
	default: // 满月
		return fmt.Sprintf(`<svg class="dk-night-moon-icon" width="18" height="18" viewBox="0 0 18 18" aria-hidden="true"><circle cx="9" cy="9" r="7.5" fill="%s"/></svg>`, amber)
	}
}
