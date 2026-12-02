package markdown

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"block/internal/model"
)

func init() {
	registerHTMLThemeDeco(model.ExportThemeFilm, htmlThemeDeco{
		CSS:   filmHTMLCSS,
		Page:  filmHTMLPage,
		Top:   filmHTMLTop,
		Block: filmHTMLBlock,
	})
}

func filmHTMLCSS(c *htmlDecoCtx) string {
	return fmt.Sprintf(`
.dk-film-edge{position:absolute;top:110px;bottom:80px;width:16px;pointer-events:none;z-index:2;overflow:hidden;display:flex;flex-direction:column;gap:180px}
.dk-film-edge-l{left:54px}
.dk-film-edge-r{right:54px}
.dk-film-edge span{writing-mode:vertical-rl;font-family:%s;font-size:9px;font-weight:500;letter-spacing:2.4px;white-space:nowrap;line-height:1.1}
.dk-film-edge-l span{color:rgba(194,116,46,.72)}
.dk-film-edge-r span{color:rgba(194,116,46,.65)}
.dk-film-clap{margin-bottom:14px}
.dk-film-clap-bar{height:11px;background:repeating-linear-gradient(-55deg,#efe4cf 0 10px,#120f0d 10px 22px);border:1px solid rgba(239,228,207,.85)}
.dk-film-clap-grid{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));background:#0d0b09;border:1px solid #3a3029;border-top:0}
.dk-film-clap-cell{padding:4px 8px 5px;min-width:0}
.dk-film-clap-cell+.dk-film-clap-cell{border-left:1px solid #3a3029}
.dk-film-clap-lbl{font-family:%s;font-size:8.5px;font-weight:500;letter-spacing:1.2px;line-height:1.1;color:#9a8f80}
.dk-film-clap-val{font-family:%s;font-size:10.5px;font-weight:700;letter-spacing:.6px;line-height:1.2;color:#efe4cf;margin-top:2px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.dk-film-rec{display:flex;justify-content:flex-end;align-items:center;gap:6px;margin-bottom:8px;font-family:%s;font-size:10.5px;font-weight:600;letter-spacing:1.5px;line-height:1.2;color:#d9482f}
.dk-film-rec-dot{position:relative;width:10px;height:10px;border-radius:50%%;background:rgba(217,72,47,.28);display:inline-flex;align-items:center;justify-content:center;flex-shrink:0}
.dk-film-rec-dot::after{content:"";width:6px;height:6px;border-radius:50%%;background:#d9482f}
.dk-film-frame{position:relative}
.dk-film-frame:has(.file-card)>.dk-film-badge{display:none}
.dk-film-frame figure{position:relative;padding-top:22px!important;padding-bottom:22px!important;background:#120f0d!important;border:1px solid #3a3029!important}
.dk-film-frame figure::before,.dk-film-frame figure::after{content:"";position:absolute;left:8px;right:8px;height:6px;pointer-events:none;background:repeating-linear-gradient(90deg,#2e2620 0 10px,transparent 10px 20px)}
.dk-film-frame figure::before{top:7px}
.dk-film-frame figure::after{bottom:7px}
.dk-film-badge{position:absolute;right:14px;bottom:28px;padding:2px 5px;border-radius:2px;background:rgba(10,8,7,.75);font-family:%s;font-size:10px;font-weight:600;letter-spacing:.8px;line-height:1.1;color:#e8a25a;pointer-events:none;z-index:2}
.dk-film-h2 span:first-child::before{content:"SC."}
`,
		htmlFontStack(fontMono),
		htmlFontStack(fontMono),
		htmlFontStack(fontMonoCJK),
		htmlFontStack(fontMono),
		htmlFontStack(fontMono),
	)
}

func filmFileUpper(c *htmlDecoCtx) string {
	s := strings.TrimSpace(c.Vars.expand("{FILE}"))
	if s == "" {
		return "UNTITLED"
	}
	if runes := []rune(s); len(runes) > 14 {
		return string(runes[:13]) + "…"
	}
	return s
}

func filmHTMLPage(c *htmlDecoCtx) string {
	fileUpper := escapeHTMLText(filmFileUpper(c))
	var left, right strings.Builder
	left.WriteString(`<div class="dk-film-edge dk-film-edge-l" aria-hidden="true">`)
	right.WriteString(`<div class="dk-film-edge dk-film-edge-r" aria-hidden="true">`)
	for i := 0; i < 14; i++ {
		n := 12 + i
		left.WriteString(fmt.Sprintf(`<span>BLOCK 400 · %s · ▸ %dA</span>`, fileUpper, n))
		right.WriteString(fmt.Sprintf(`<span>▸ %d · ▸ %dA · ▸ %d</span>`, n, n, n+1))
	}
	left.WriteString(`</div>`)
	right.WriteString(`</div>`)
	return left.String() + right.String()
}

func filmHTMLTop(c *htmlDecoCtx) string {
	h2Count := 0
	words := 0
	images := 0
	for i := range c.Blocks {
		b := &c.Blocks[i]
		if b.Kind == model.BlockHeading2 {
			h2Count++
		}
		if b.Kind == model.BlockImage {
			images++
		}
		for _, sp := range b.Spans {
			words += utf8.RuneCountInString(sp.Text)
		}
	}
	if h2Count == 0 {
		h2Count = 1
	}

	totalSec := words/4 + images*12
	hh := (totalSec / 3600) % 100
	mm := (totalSec / 60) % 60
	ss := totalSec % 60
	ff := (words + images*7) % 24
	recText := fmt.Sprintf("REC %02d:%02d:%02d:%02d", hh, mm, ss, ff)

	var out strings.Builder
	if c.ShowTitle {
		fileUpper := filmFileUpper(c)
		dateStr := c.Vars.expand("{date}")
		pairs := [4][2]string{
			{"SCENE", fmt.Sprintf("%02d", h2Count)},
			{"TAKE", "01"},
			{"DATE", dateStr},
			{"REEL", fileUpper},
		}
		out.WriteString(`<div class="dk-film-clap" aria-hidden="true"><div class="dk-film-clap-bar"></div><div class="dk-film-clap-grid">`)
		for _, kv := range pairs {
			out.WriteString(fmt.Sprintf(`<div class="dk-film-clap-cell"><div class="dk-film-clap-lbl">%s</div><div class="dk-film-clap-val">%s</div></div>`,
				escapeHTMLText(kv[0]), escapeHTMLText(kv[1])))
		}
		out.WriteString(`</div></div>`)
	}
	out.WriteString(fmt.Sprintf(`<div class="dk-film-rec" aria-hidden="true"><span class="dk-film-rec-dot"></span><span>%s</span></div>`, escapeHTMLText(recText)))
	return out.String()
}

func filmHTMLBlock(c *htmlDecoCtx, b *model.Block, idx int, st *htmlRenderState) (before, after string, replaced bool) {
	if b.Kind == model.BlockHeading2 {
		return `<div class="dk-film-h2">`, `</div>`, false
	}
	if b.Kind == model.BlockImage {
		code := fmt.Sprintf("%dA", 12+st.imageOrd)
		return `<div class="dk-film-frame">`, fmt.Sprintf(`<span class="dk-film-badge" aria-hidden="true">%s</span></div>`, code), false
	}
	return "", "", false
}
