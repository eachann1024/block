package markdown

import (
	"fmt"
	"strings"

	"block/internal/model"
)

func init() {
	registerHTMLThemeDeco(model.ExportThemeNeon, htmlThemeDeco{
		CSS:   neonHTMLCSS,
		Page:  neonHTMLPage,
		Top:   neonHTMLTop,
		Block: neonHTMLBlock,
	})
}

func neonHTMLCSS(_ *htmlDecoCtx) string {
	return fmt.Sprintf(`
.dk-neon-grid{position:absolute;left:0;width:100%%;pointer-events:none;z-index:0}
.dk-neon-grid-top{top:0;height:170px}
.dk-neon-grid-bot{bottom:0;height:200px}
.page>.paper{z-index:1;counter-reset:dk-neon-img}
.paper .doc-title{display:inline-block;max-width:100%%;position:relative;padding-bottom:18px}
.paper .doc-title::before{content:"";position:absolute;left:0;right:0;bottom:2px;height:6px;border-radius:3px;background:linear-gradient(90deg,rgba(255,61,139,.28),rgba(125,211,252,.18));pointer-events:none}
.paper .doc-title::after{content:"";position:absolute;left:0;right:0;bottom:4px;height:2px;border-radius:1px;background:linear-gradient(90deg,#ff3d8b,#7dd3fc);pointer-events:none}
.dk-neon-live{position:absolute;right:0;top:-34px;display:inline-flex;align-items:center;gap:7px;padding:4px 10px 4px 8px;border-radius:999px;background:rgba(13,12,20,.78);border:1px solid rgba(255,61,139,.65);font-family:%s;font-size:10.5px;font-weight:600;line-height:1.2;letter-spacing:2px;color:#ff6aa6;pointer-events:none;z-index:4}
.dk-neon-live-dot{width:6px;height:6px;border-radius:50%%;background:#ff3d8b;box-shadow:0 0 0 3px rgba(255,61,139,.28)}
.dk-neon-corner{position:absolute;width:18px;height:18px;pointer-events:none;z-index:3}
.dk-neon-tl{top:-1px;left:-1px;border-top:2px solid #7dd3fc;border-left:2px solid #7dd3fc;filter:drop-shadow(0 0 3px rgba(125,211,252,.45))}
.dk-neon-tr{top:-1px;right:-1px;border-top:2px solid #ff3d8b;border-right:2px solid #ff3d8b;filter:drop-shadow(0 0 3px rgba(255,61,139,.45))}
.dk-neon-bl{bottom:-1px;left:-1px;border-bottom:2px solid #ff3d8b;border-left:2px solid #ff3d8b;filter:drop-shadow(0 0 3px rgba(255,61,139,.45))}
.dk-neon-br{bottom:-1px;right:-1px;border-bottom:2px solid #7dd3fc;border-right:2px solid #7dd3fc;filter:drop-shadow(0 0 3px rgba(125,211,252,.45))}
.dk-neon-img figure{counter-increment:dk-neon-img}
.dk-neon-img figure>div:first-of-type{border:1px solid rgba(125,211,252,.65);box-shadow:0 0 0 2px rgba(125,211,252,.22),0 0 12px rgba(125,211,252,.2)}
.dk-neon-img figure>div:first-of-type::after{content:"IMG_" counter(dk-neon-img,decimal-leading-zero);position:absolute;left:10px;top:10px;padding:3px 7px;border-radius:4px;background:rgba(13,12,20,.82);border:1px solid rgba(125,211,252,.6);font-family:%s;font-size:10px;font-weight:600;line-height:1.2;letter-spacing:1.4px;color:#7dd3fc;pointer-events:none;z-index:2}
`, htmlFontStack(fontMono), htmlFontStack(fontMono))
}

func neonHTMLPage(c *htmlDecoCtx) string {
	w := float32(c.Width)
	if w <= 0 {
		w = 720
	}
	return neonHTMLPerspectiveGridSVG(w, 170, true, "dk-neon-grid dk-neon-grid-top") +
		neonHTMLPerspectiveGridSVG(w, 200, false, "dk-neon-grid dk-neon-grid-bot")
}

func neonHTMLPerspectiveGridSVG(width, h float32, topDown bool, cls string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf(`<svg class="%s" viewBox="0 0 %.0f %.0f" preserveAspectRatio="none" aria-hidden="true">`, cls, width, h))
	cx := width * 0.5
	const rows = 8
	for i := 1; i <= rows; i++ {
		t := float32(i) / float32(rows)
		var y, alpha float32
		if topDown {
			y = (1 - t*t) * h
			alpha = 0.03 + 0.11*t
		} else {
			y = (t * t) * h
			alpha = 0.02 + 0.13*t
		}
		b.WriteString(fmt.Sprintf(`<line x1="0" y1="%.1f" x2="%.0f" y2="%.1f" stroke="rgba(255,61,139,%.3f)" stroke-width="0.8"/>`, y, width, y, alpha))
	}
	const cols = 12
	for i := -cols; i <= cols; i++ {
		frac := float32(i) / float32(cols)
		nearX := cx + frac*width*1.35
		farX := cx + frac*width*0.32
		if topDown {
			b.WriteString(fmt.Sprintf(`<line x1="%.1f" y1="0" x2="%.1f" y2="%.0f" stroke="rgba(255,61,139,0.08)" stroke-width="0.75"/>`, nearX, farX, h))
		} else {
			b.WriteString(fmt.Sprintf(`<line x1="%.1f" y1="0" x2="%.1f" y2="%.0f" stroke="rgba(255,61,139,0.09)" stroke-width="0.75"/>`, farX, nearX, h))
		}
	}
	b.WriteString(`</svg>`)
	return b.String()
}

func neonHTMLTop(_ *htmlDecoCtx) string {
	return `<div class="dk-neon-live" aria-hidden="true"><span class="dk-neon-live-dot"></span><span>LIVE</span></div>` +
		`<span class="dk-neon-corner dk-neon-tl" aria-hidden="true"></span>` +
		`<span class="dk-neon-corner dk-neon-tr" aria-hidden="true"></span>` +
		`<span class="dk-neon-corner dk-neon-bl" aria-hidden="true"></span>` +
		`<span class="dk-neon-corner dk-neon-br" aria-hidden="true"></span>`
}

func neonHTMLBlock(_ *htmlDecoCtx, b *model.Block, _ int, _ *htmlRenderState) (before, after string, replaced bool) {
	if b.Kind != model.BlockImage {
		return "", "", false
	}
	return `<div class="dk-neon-img">`, `</div>`, false
}
