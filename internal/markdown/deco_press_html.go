package markdown

import (
	"fmt"
	"strings"
	"time"

	"block/internal/model"
	"block/internal/theme"
)

func init() {
	registerHTMLThemeDeco(model.ExportThemePress, htmlThemeDeco{
		CSS:         pressHTMLCSS,
		Top:         pressHTMLTop,
		AfterHeader: pressHTMLAfterHeader,
		Block:       pressHTMLBlock,
	})
}

func pressHTMLCSS(c *htmlDecoCtx) string {
	serif := htmlFontStack(fontSerif)
	badgeText := escapeHTMLText(theme.Tr("头条", "HEADLINE"))
	var badgeCSS string
	if c.ShowTitle {
		badgeCSS = fmt.Sprintf(`
.paper>header{position:relative;padding-top:34px}
.paper>header::before{content:"%s";position:absolute;left:0;top:0;padding:3px 8px;background:#9c2b1f;color:#f5eedc;font-family:%s;font-size:12px;font-weight:700;letter-spacing:.12em;line-height:1.2}
.paper>header::after{content:"";position:absolute;left:58px;right:0;top:11px;height:1px;background:#8c826e}
`, badgeText, serif)
	}
	return fmt.Sprintf(`
.dk-press-issue{text-align:center;font-family:%s;font-size:12px;letter-spacing:.1em;line-height:1.3;color:#5a5244;padding-bottom:8px;margin-bottom:14px;border-bottom:0.8px solid #8c826e}
%s
.dk-press-sub{font-family:%s;font-size:15px;font-style:italic;line-height:1.45;color:#5a5244;margin:-12px 0 18px}
.dk-press-toc{background:rgba(255,255,255,.22);border:1px solid #1f1a12;padding:14px 16px;margin:0 0 22px}
.dk-press-toc-title{font-family:%s;font-size:13px;font-weight:700;letter-spacing:.25em;line-height:1.3;color:#9c2b1f;margin-bottom:10px}
.dk-press-toc-item{display:flex;align-items:baseline;gap:4px;font-family:%s;font-size:15px;line-height:1.65;color:#1f1a12;margin-bottom:4px}
.dk-press-toc-item:last-child{margin-bottom:0}
.dk-press-toc-num{width:34px;flex-shrink:0;color:#9c2b1f}
.dk-press-h2-rule{height:2px;background:#1f1a12;margin:22px 0 8px}
.dk-press-h2-wrap h2{margin-top:0!important}
.dk-press-quote blockquote{position:relative;padding-top:40px!important}
.dk-press-quote blockquote::before{content:"\201C";position:absolute;left:0;right:0;top:6px;text-align:center;font-family:%s;font-size:40px;font-weight:900;line-height:.9;color:#9c2b1f;pointer-events:none}
.paper .doc-footer{position:relative}
.paper .doc-footer::before{content:"%s";position:absolute;left:50%%;transform:translateX(-50%%);color:#5a5244;pointer-events:none}
`, serif, badgeCSS, serif, serif, serif, serif, escapeHTMLText(theme.Tr("第 1 版 · 共 1 版", "PAGE 1 OF 1")))
}

func pressHTMLTop(c *htmlDecoCtx) string {
	if !c.ShowTitle {
		return ""
	}
	return fmt.Sprintf(`<div class="dk-press-issue" aria-hidden="true">%s</div>`,
		escapeHTMLText(formatPressIssueLine(time.Now())))
}

func pressHTMLAfterHeader(c *htmlDecoCtx) string {
	if !c.ShowTitle || c.AI == nil {
		return ""
	}
	sub := strings.TrimSpace(c.AI.Subtitle)
	if sub == "" {
		return ""
	}
	return fmt.Sprintf(`<div class="dk-press-sub">%s</div>`, escapeHTMLText(sub))
}

func pressHTMLBlock(c *htmlDecoCtx, b *model.Block, idx int, st *htmlRenderState) (before, after string, replaced bool) {
	if idx == 0 && !pressHasH2(c.Blocks) {
		if toc := pressHTMLTOC(c); toc != "" {
			if b.Kind == model.BlockQuote {
				return toc + `<div class="dk-press-quote">`, `</div>`, false
			}
			return toc, "", false
		}
	}
	if b.Kind == model.BlockHeading2 {
		var pre strings.Builder
		if st.h2Count == 0 {
			pre.WriteString(pressHTMLTOC(c))
		}
		pre.WriteString(`<div class="dk-press-h2-wrap"><div class="dk-press-h2-rule" aria-hidden="true"></div>`)
		return pre.String(), `</div>`, false
	}
	if b.Kind == model.BlockQuote {
		return `<div class="dk-press-quote">`, `</div>`, false
	}
	return "", "", false
}

func pressHasH2(blocks []model.Block) bool {
	for i := range blocks {
		if blocks[i].Kind == model.BlockHeading2 {
			return true
		}
	}
	return false
}

func pressHTMLTOC(c *htmlDecoCtx) string {
	var items []string
	if c.AI != nil && len(c.AI.Keypoints) > 0 {
		for _, kp := range c.AI.Keypoints {
			if txt := strings.TrimSpace(kp); txt != "" {
				items = append(items, txt)
			}
		}
	}
	if len(items) == 0 {
		for i := range c.Blocks {
			b := &c.Blocks[i]
			if b.Kind == model.BlockHeading2 {
				if txt := strings.TrimSpace(plainSpansText(b.Spans)); txt != "" {
					items = append(items, txt)
				}
			}
		}
		if len(items) < 2 {
			return ""
		}
	}
	var out strings.Builder
	out.WriteString(fmt.Sprintf(`<div class="dk-press-toc" aria-hidden="true"><div class="dk-press-toc-title">%s</div>`,
		escapeHTMLText(theme.Tr("要点速览", "HIGHLIGHTS"))))
	for i, txt := range items {
		numStr := theme.Tr(chineseOrdinal(i+1)+"、", fmt.Sprintf("%d.", i+1))
		out.WriteString(fmt.Sprintf(`<div class="dk-press-toc-item"><span class="dk-press-toc-num">%s</span><span>%s</span></div>`,
			escapeHTMLText(numStr), escapeHTMLText(txt)))
	}
	out.WriteString(`</div>`)
	return out.String()
}
