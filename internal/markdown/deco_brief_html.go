package markdown

import (
	"fmt"
	"strings"

	"block/internal/model"
	"block/internal/theme"
)

func init() {
	registerHTMLThemeDeco(model.ExportThemeBrief, htmlThemeDeco{
		CSS:         briefHTMLCSS,
		AfterHeader: briefHTMLAfterHeader,
		Block:       briefHTMLBlock,
	})
}

func briefHTMLCSS(c *htmlDecoCtx) string {
	return fmt.Sprintf(`
.dk-brief-summary{background:#f3f6fa;border-radius:6px;padding:16px 20px;margin:0 0 16px}
.dk-brief-summary-label{font-family:%s;font-size:13px;font-weight:700;line-height:1.3;color:%s;margin:0 0 6px}
.dk-brief-summary p{margin:0;font-size:16px;line-height:1.85;color:#2c3440}
`, htmlFontStack(fontSans), uiColorCSS(c.Pal.Accent))
}

func briefHTMLAfterHeader(c *htmlDecoCtx) string {
	if c.AI == nil || len(c.Blocks) == 0 {
		return ""
	}
	summary := strings.TrimSpace(c.AI.Summary)
	if summary == "" {
		return ""
	}
	label := escapeHTMLText(theme.Tr("摘要", "Summary"))
	return fmt.Sprintf(`<div class="dk-brief-summary"><div class="dk-brief-summary-label">%s</div><p>%s</p></div>`,
		label, escapeHTMLText(summary))
}

func briefHTMLBlock(c *htmlDecoCtx, b *model.Block, idx int, st *htmlRenderState) (before, after string, replaced bool) {
	if c.AI != nil && strings.TrimSpace(c.AI.Summary) != "" {
		return "", "", false
	}
	if st.h2Count > 0 || b.Kind != model.BlockParagraph || len(b.Spans) == 0 || exportQuoteLevels(b) != 0 {
		return "", "", false
	}
	// Match deco_brief.go: only the first non-quoted paragraph before the first H2.
	firstIdx := -1
	for i := range c.Blocks {
		blk := &c.Blocks[i]
		if blk.Kind == model.BlockHeading2 {
			break
		}
		if blk.Kind == model.BlockParagraph && len(blk.Spans) > 0 && exportQuoteLevels(blk) == 0 {
			firstIdx = i
			break
		}
	}
	if idx != firstIdx {
		return "", "", false
	}
	label := escapeHTMLText(theme.Tr("摘要", "Summary"))
	before = fmt.Sprintf(`<div class="dk-brief-summary"><div class="dk-brief-summary-label">%s</div>`, label)
	return before, `</div>`, false
}
