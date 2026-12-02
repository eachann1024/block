package markdown

import (
	"fmt"
	"strings"
	"time"

	"block/internal/model"
	"block/internal/theme"
)

func init() {
	registerHTMLThemeDeco(model.ExportThemeMono, htmlThemeDeco{
		CSS:         monoHTMLCSS,
		Top:         monoHTMLTop,
		AfterHeader: monoHTMLAfterHeader,
		Block:       monoHTMLBlock,
		End:         monoHTMLEnd,
	})
}

func monoHTMLCSS(c *htmlDecoCtx) string {
	serif := htmlFontStack(fontSerif)
	return fmt.Sprintf(`
.dk-mono-hdr{display:flex;justify-content:space-between;align-items:baseline;gap:12px;padding-bottom:10px;margin-bottom:24px;border-bottom:0.6px solid #d9d5cc}
.dk-mono-hdr-l{font-family:%s;font-size:11px;letter-spacing:.24em;color:#9a968c;line-height:1.2}
.dk-mono-hdr-r{font-family:%s;font-size:13px;font-style:italic;letter-spacing:.08em;color:#9a968c;line-height:1.2;flex-shrink:0}
.dk-mono-date{display:flex;align-items:center;gap:14px;margin:-18px 0 26px}
.dk-mono-date-rule{width:40px;height:0.8px;background:#111111;flex-shrink:0}
.dk-mono-date-txt{font-family:%s;font-size:13px;letter-spacing:.18em;color:#7a776f;line-height:1.3}
.dk-mono-sub{font-family:%s;font-size:14px;font-style:italic;line-height:1.45;color:#7a776f;margin:-16px 0 24px}
.dk-mono-dropcap p::first-letter{float:left;font-family:%s;font-size:52px;font-weight:700;line-height:.92;color:#111111;margin:4px 10px 0 0}
.dk-mono-dropcap p::after{content:"";display:block;clear:both}
.dk-mono-h2{display:flex;align-items:baseline;gap:10px;margin:22px 0 8px}
.dk-mono-h2-pref{font-family:%s;font-size:17px;font-weight:500;line-height:1.3;color:#9a968c;flex-shrink:0}
.dk-mono-h2 h2{margin:0!important}
.dk-mono-quote{position:relative}
.dk-mono-quote::before{content:"\201C";position:absolute;left:-4px;top:-14px;font-family:%s;font-size:48px;line-height:1;color:#c9c4b8;pointer-events:none}
.dk-mono-fleuron{text-align:center;font-family:%s;font-size:16px;line-height:1.2;color:#8c877c;margin:20px 0 -8px}
.paper .doc-footer{position:relative}
.paper .doc-footer::before{content:"\2014  1  \2014";position:absolute;left:50%%;transform:translateX(-50%%);color:#8c877c;pointer-events:none}
`, serif, serif, serif, serif, serif, serif, serif, serif)
}

func monoHTMLTop(c *htmlDecoCtx) string {
	noteSuffix := theme.Tr("笔记", "Notes")
	left := noteSuffix
	if t := strings.TrimSpace(c.Title); t != "" {
		left = t + " · " + noteSuffix
	}
	return fmt.Sprintf(`<div class="dk-mono-hdr" aria-hidden="true"><span class="dk-mono-hdr-l">%s</span><span class="dk-mono-hdr-r">Chapter I</span></div>`,
		escapeHTMLText(left))
}

func monoHTMLAfterHeader(c *htmlDecoCtx) string {
	if !c.ShowTitle {
		return ""
	}
	now := time.Now()
	dateStr := theme.Tr(formatChineseUpperDate(now), strings.ToUpper(now.Format("Jan 2, 2006")))
	out := fmt.Sprintf(`<div class="dk-mono-date" aria-hidden="true"><span class="dk-mono-date-rule"></span><span class="dk-mono-date-txt">%s</span></div>`,
		escapeHTMLText(dateStr))
	if c.AI != nil {
		if sub := strings.TrimSpace(c.AI.Subtitle); sub != "" {
			out += fmt.Sprintf(`<div class="dk-mono-sub">%s</div>`, escapeHTMLText(sub))
		}
	}
	return out
}

func monoHTMLBlock(c *htmlDecoCtx, b *model.Block, idx int, st *htmlRenderState) (before, after string, replaced bool) {
	if c.ShowTitle && idx == 0 && b.Kind == model.BlockParagraph && len(b.Spans) > 0 {
		return `<div class="dk-mono-dropcap">`, `</div>`, false
	}
	if b.Kind == model.BlockHeading2 {
		pref := "§ " + strings.ToUpper(romanOrdinal(st.h2Count+1))
		return fmt.Sprintf(`<div class="dk-mono-h2"><span class="dk-mono-h2-pref" aria-hidden="true">%s</span>`, escapeHTMLText(pref)), `</div>`, false
	}
	if b.Kind == model.BlockQuote {
		return `<div class="dk-mono-quote">`, `</div>`, false
	}
	return "", "", false
}

func monoHTMLEnd(c *htmlDecoCtx) string {
	if !c.Watermark {
		return ""
	}
	return `<div class="dk-mono-fleuron" aria-hidden="true">❦</div>`
}
