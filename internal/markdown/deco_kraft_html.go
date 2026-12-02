package markdown

import (
	"fmt"
	"math"
	"strings"
	"unicode"

	"block/internal/model"
)

func init() {
	registerHTMLThemeDeco(model.ExportThemeKraft, htmlThemeDeco{
		CSS:   kraftHTMLCSS,
		Top:   kraftHTMLTop,
		Block: kraftHTMLBlock,
		End:   kraftHTMLEnd,
	})
}

func kraftHTMLCSS(c *htmlDecoCtx) string {
	return fmt.Sprintf(`
.dk-kraft-stitch{position:absolute;inset:9px;border:1.2px dashed rgba(201,163,82,.48);border-radius:4px;pointer-events:none;z-index:1}
.dk-kraft-ribbon{position:absolute;top:0;right:40px;width:28px;height:104px;pointer-events:none;z-index:2}
.dk-kraft-tag{position:absolute;top:0;left:%.0fpx;pointer-events:none;z-index:2;display:flex;flex-direction:column;align-items:flex-start}
.dk-kraft-tag-line{width:1px;height:16px;background:#c9a352;margin-left:10px}
.dk-kraft-tag-body{position:relative;margin-top:-4px;height:20px;padding:0 10px 0 18px;background:#c9a352;color:#1d1b18;font-family:%s;font-size:11px;font-weight:600;letter-spacing:.05em;line-height:20px;clip-path:polygon(10px 0,100%% 0,100%% 100%%,10px 100%%,0 50%%)}
.dk-kraft-tag-hole{position:absolute;left:7.2px;top:7.2px;width:5.6px;height:5.6px;border-radius:50%%;background:#1d1b18}
.dk-kraft-h2{display:flex;align-items:center;gap:10px;margin:20px 0 8px}
.dk-kraft-h2 h2{margin:0!important}
.dk-kraft-quote{position:relative;margin:18px 0}
.dk-kraft-quote blockquote{background:rgba(201,163,82,.09)!important;border:1px dashed rgba(201,163,82,.55)!important;border-left:3px solid #c9a352!important;border-radius:4px!important;padding:14px 18px!important;margin:0!important}
.dk-kraft-washi{position:absolute;top:-7px;left:50%%;width:64px;height:14px;margin-left:-32px;background:rgba(214,176,92,.32);transform:rotate(-2deg);pointer-events:none;z-index:2}
.dk-kraft-fig{position:relative;margin:16px 0}
.dk-kraft-fig figure{position:relative}
.dk-kraft-fig:not(:has(figure)) .dk-kraft-corner{display:none}
.dk-kraft-corner{position:absolute;width:22px;height:22px;pointer-events:none;z-index:3}
.dk-kraft-corner-tl{top:-3px;left:-3px}
.dk-kraft-corner-tr{top:-3px;right:-3px;transform:scaleX(-1)}
.dk-kraft-corner-bl{bottom:-3px;left:-3px;transform:scaleY(-1)}
.dk-kraft-corner-br{bottom:-3px;right:-3px;transform:scale(-1,-1)}
.dk-kraft-divider{display:flex;align-items:center;justify-content:center;gap:14px;margin:22px 0}
.dk-kraft-divider-line{flex:1;max-width:200px;border-top:1px dashed rgba(201,163,82,.5)}
.dk-kraft-divider-dm{width:6px;height:6px;background:#c9a352;transform:rotate(45deg);flex-shrink:0}
.dk-kraft-seal{position:absolute;width:68px;height:68px;pointer-events:none;z-index:4;transform:rotate(-10deg)}
.dk-kraft-seal-title{top:52px;right:82px}
.dk-kraft-seal-notitle{bottom:30px;right:34px}
`, c.Pal.PadLeft, htmlFontStack(fontMono))
}

func kraftHTMLTop(c *htmlDecoCtx) string {
	var b strings.Builder

	// 1. Gold dashed stitched border inside card.
	b.WriteString(`<div class="dk-kraft-stitch" aria-hidden="true"></div>`)

	// 2. Red swallowtail bookmark ribbon hanging from top edge.
	b.WriteString(`<svg class="dk-kraft-ribbon" viewBox="0 0 28 104" aria-hidden="true"><polygon points="0,0 28,0 28,104 14,89 0,104" fill="#8e2f24"/><line x1="3.5" y1="4" x2="3.5" y2="96" stroke="rgba(214,176,92,0.55)" stroke-width="0.7" stroke-dasharray="4 3"/><line x1="24.5" y1="4" x2="24.5" y2="96" stroke="rgba(214,176,92,0.55)" stroke-width="0.7" stroke-dasharray="4 3"/></svg>`)

	// 3. Date hangtag.
	if dateText := strings.TrimSpace(c.Vars.expand("{date}")); dateText != "" {
		b.WriteString(fmt.Sprintf(`<div class="dk-kraft-tag" aria-hidden="true"><div class="dk-kraft-tag-line"></div><div class="dk-kraft-tag-body"><span class="dk-kraft-tag-hole"></span>%s</div></div>`, htmlAttr(dateText)))
	}

	// 4. Wax seal near title when ShowTitle is true.
	if c.ShowTitle {
		b.WriteString(kraftHTMLWaxSeal(c, "dk-kraft-seal-title"))
	}

	return b.String()
}

func kraftHTMLEnd(c *htmlDecoCtx) string {
	if c.ShowTitle {
		return ""
	}
	return kraftHTMLWaxSeal(c, "dk-kraft-seal-notitle")
}

func kraftHTMLBlock(c *htmlDecoCtx, b *model.Block, idx int, st *htmlRenderState) (string, string, bool) {
	switch b.Kind {
	case model.BlockHeading2:
		ring := `<svg width="15" height="15" viewBox="0 0 15 15" style="flex-shrink:0" aria-hidden="true"><circle cx="7.5" cy="7.5" r="6" fill="none" stroke="#c9a352" stroke-width="1.6"/><circle cx="7.5" cy="7.5" r="2" fill="#e4bf68"/></svg>`
		return `<div class="dk-kraft-h2">` + ring, `</div>`, false

	case model.BlockQuote:
		return `<div class="dk-kraft-quote"><div class="dk-kraft-washi" aria-hidden="true"></div>`, `</div>`, false

	case model.BlockImage:
		const tri = `<svg viewBox="0 0 22 22" width="22" height="22" aria-hidden="true"><polygon points="0,0 22,0 0,22" fill="#c9a352"/></svg>`
		corners := `<div class="dk-kraft-corner dk-kraft-corner-tl" aria-hidden="true">` + tri + `</div>` +
			`<div class="dk-kraft-corner dk-kraft-corner-tr" aria-hidden="true">` + tri + `</div>` +
			`<div class="dk-kraft-corner dk-kraft-corner-bl" aria-hidden="true">` + tri + `</div>` +
			`<div class="dk-kraft-corner dk-kraft-corner-br" aria-hidden="true">` + tri + `</div>`
		return `<div class="dk-kraft-fig">` + corners, `</div>`, false

	case model.BlockDivider:
		return `<div class="dk-kraft-divider" role="separator" aria-hidden="true"><span class="dk-kraft-divider-line"></span><span class="dk-kraft-divider-dm"></span><span class="dk-kraft-divider-line"></span></div>` + "\n", "", true
	}
	return "", "", false
}

func kraftHTMLWaxSeal(c *htmlDecoCtx, posClass string) string {
	ch := kraftHTMLSealChar(c)
	// Build 48-step wobbly wax outline matching kraftWaxPath.
	const cx, cy, r = 34.0, 34.0, 30.0
	var pts strings.Builder
	for i := 0; i < 48; i++ {
		ang := float64(i) * 2 * math.Pi / 48.0
		wobble := 1.4*math.Sin(ang*7) + 0.9*math.Cos(ang*11)
		rr := r + wobble
		x := cx + rr*math.Cos(ang)
		y := cy + rr*math.Sin(ang)
		if i > 0 {
			pts.WriteByte(' ')
		}
		pts.WriteString(fmt.Sprintf("%.1f,%.1f", x, y))
	}
	return fmt.Sprintf(`<svg class="dk-kraft-seal %s" viewBox="0 0 70 72" aria-hidden="true"><circle cx="36" cy="38" r="30" fill="rgba(0,0,0,0.42)"/><polygon points="%s" fill="#8e2419"/><circle cx="33" cy="33" r="26" fill="#a82e20"/><circle cx="34" cy="34" r="23" fill="none" stroke="rgba(82,18,11,0.75)" stroke-width="1.4"/><circle cx="34" cy="34" r="21.5" fill="none" stroke="rgba(242,210,168,0.35)" stroke-width="0.7"/><text x="34" y="35" text-anchor="middle" dominant-baseline="central" fill="#f6e6c8" font-family="%s" font-size="22" font-weight="700">%s</text></svg>`,
		posClass, pts.String(), htmlAttr(htmlFontStack(fontSerif)), htmlAttr(ch))
}

func kraftHTMLSealChar(c *htmlDecoCtx) string {
	if c.ShowTitle {
		title := strings.TrimSpace(c.Title)
		for _, r := range title {
			if !unicode.IsSpace(r) && !unicode.IsPunct(r) {
				if r < 128 {
					return strings.ToUpper(string(r))
				}
				return string(r)
			}
		}
	}
	return "B"
}
