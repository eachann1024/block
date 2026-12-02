package markdown

import (
	"fmt"
	"strconv"
	"strings"

	"block/internal/model"
)

func init() {
	registerHTMLThemeDeco(model.ExportThemeJournal, htmlThemeDeco{
		CSS:   journalHTMLCSS,
		Top:   journalHTMLTop,
		Block: journalHTMLBlock,
	})
}

func journalHTMLCSS(_ *htmlDecoCtx) string {
	return `
.dk-journal-clip{position:absolute;right:-12px;top:-28px;width:30px;height:86px;pointer-events:none;z-index:4;transform:rotate(8deg);transform-origin:17px 43px}
.dk-journal-sticker{position:absolute;right:44px;top:86px;width:52px;height:52px;border-radius:50%;background:#fff3c4;border:1.4px solid #e08a1e;color:#b85d19;font-family:'LXGW WenKai','Kaiti SC','STKaiti',serif;font-size:12px;font-weight:700;line-height:1.1;display:flex;align-items:center;justify-content:center;text-align:center;padding:4px;box-sizing:border-box;transform:rotate(-8deg);pointer-events:none;z-index:4}
.paper .doc-title::after{content:"★";display:inline-block;margin-left:8px;font-size:.42em;vertical-align:.45em;color:#f0b429;line-height:1}
.dk-journal-fig{position:relative}
.dk-journal-fig-0 figure{transform:rotate(-1.6deg) !important}
.dk-journal-fig-1 figure{transform:rotate(1.4deg) !important}
.dk-journal-fig-2 figure{transform:rotate(-1.8deg) !important}
.dk-journal-fig-3 figure{transform:rotate(1.2deg) !important}
.dk-journal-fig-0 figure>span[aria-hidden="true"]:first-child{background:rgba(159,197,232,.68) !important}
.dk-journal-fig-1 figure>span[aria-hidden="true"]:first-child{background:rgba(242,186,96,.62) !important}
.dk-journal-fig-2 figure>span[aria-hidden="true"]:first-child{background:rgba(159,197,232,.68) !important}
.dk-journal-fig-3 figure>span[aria-hidden="true"]:first-child{background:rgba(242,186,96,.62) !important}
.dk-journal-fig-nocap figure{padding-bottom:30px !important}
.dk-journal-arrow{position:absolute;right:2%;top:24%;width:92px;max-width:24%;height:auto;pointer-events:none;z-index:3}
.dk-journal-img-note{position:absolute;right:0;top:14%;width:128px;max-width:26%;pointer-events:none;z-index:3;display:flex;flex-direction:column;align-items:flex-start;gap:4px}
.dk-journal-img-note-txt{font-family:'LXGW WenKai','Kaiti SC','STKaiti',serif;font-size:13px;line-height:1.35;color:#e08a1e}
.dk-journal-img-note-svg{width:54px;height:22px;overflow:visible}
.dk-journal-h2-wrap{display:flex;align-items:center;gap:10px}
.dk-journal-h2-wrap h2{flex:0 1 auto;min-width:0}
.dk-journal-h2-note{display:inline-flex;align-items:center;gap:6px;flex:0 1 180px;font-family:'LXGW WenKai','Kaiti SC','STKaiti',serif;font-size:13px;line-height:1.35;color:#e08a1e;pointer-events:none}
.dk-journal-h2-note-svg{width:28px;height:18px;flex-shrink:0;overflow:visible}
@media (max-width:520px){.dk-journal-sticker,.dk-journal-img-note,.dk-journal-h2-note{display:none}}
.paper blockquote{position:relative}
.paper blockquote::before{content:"";position:absolute;left:50%;top:-10px;width:16px;height:16px;margin-left:-8px;border-radius:50%;background:#e2554b;box-shadow:0 2px 4px rgba(0,0,0,.25);pointer-events:none;z-index:2}
.paper blockquote::after{content:"";position:absolute;left:50%;top:-6.5px;width:4px;height:4px;margin-left:-4.5px;border-radius:50%;background:rgba(255,255,255,.42);pointer-events:none;z-index:3}
.paper ul.custom-list li>span[style*="display:inline-flex"][style*="width:14px"]{width:15px !important;height:15px !important;overflow:visible;position:relative}
.paper ul.custom-list li:nth-child(4n+1)>span[style*="display:inline-flex"][style*="width:14px"]{transform:translateY(2px) rotate(-3deg) !important}
.paper ul.custom-list li:nth-child(4n+2)>span[style*="display:inline-flex"][style*="width:14px"]{transform:translateY(2px) rotate(2deg) !important}
.paper ul.custom-list li:nth-child(4n+3)>span[style*="display:inline-flex"][style*="width:14px"]{transform:translateY(2px) rotate(-2deg) !important}
.paper ul.custom-list li:nth-child(4n+4)>span[style*="display:inline-flex"][style*="width:14px"]{transform:translateY(2px) rotate(2.5deg) !important}
.paper ul.custom-list li>span[style*="display:inline-flex"][style*="width:14px"] svg{width:17px;height:17px;position:absolute;left:1px;top:-4px;overflow:visible}
`
}

func journalHTMLTop(c *htmlDecoCtx) string {
	out := `<svg class="dk-journal-clip" viewBox="0 0 30 86" fill="none" aria-hidden="true">` +
		`<path d="M10 60 V16 a7 7 0 0 1 14 0 v52 a11 11 0 0 1 -22 0 V24" stroke="#8a97a6" stroke-width="3" stroke-linecap="round"/>` +
		`</svg>`
	if c.ShowTitle && c.AI != nil {
		if sticker := strings.TrimSpace(c.AI.Sticker); sticker != "" {
			contentW := float64(c.Width) - float64(c.Pal.PadLeft) - float64(c.Pal.PadRight)
			if risoEstimateTitleWidth(c.Title, float64(c.Pal.TitleSize)) <= contentW-76 {
				out += fmt.Sprintf(`<div class="dk-journal-sticker" aria-hidden="true">%s</div>`, escapeHTMLText(sticker))
			}
		}
	}
	return out
}

func journalHTMLNoteFor(c *htmlDecoCtx, kind string, ord int) string {
	if c.AI == nil || len(c.AI.Notes) == 0 {
		return ""
	}
	count := 0
	for _, n := range c.AI.Notes {
		if count >= 3 {
			break
		}
		txt := strings.TrimSpace(n.Text)
		if txt == "" {
			continue
		}
		parts := strings.SplitN(strings.ToLower(strings.TrimSpace(n.Anchor)), ":", 2)
		if len(parts) != 2 {
			continue
		}
		nOrd, err := strconv.Atoi(parts[1])
		if err != nil || nOrd <= 0 {
			continue
		}
		if parts[0] != "image" && parts[0] != "h2" {
			continue
		}
		count++
		if parts[0] == kind && nOrd == ord {
			return txt
		}
	}
	return ""
}

func journalHTMLBlock(c *htmlDecoCtx, b *model.Block, _ int, st *htmlRenderState) (before, after string, replaced bool) {
	if b.Kind == model.BlockHeading2 {
		if txt := journalHTMLNoteFor(c, "h2", st.h2Count+1); txt != "" {
			contentW := float64(c.Width) - float64(c.Pal.PadLeft) - float64(c.Pal.PadRight)
			if risoEstimateTitleWidth(plainSpansText(b.Spans), 22) <= contentW-110 {
				note := `<span class="dk-journal-h2-note" aria-hidden="true">` +
					`<svg class="dk-journal-h2-note-svg" viewBox="0 0 28 18" fill="none">` +
					`<path d="M27 6 Q13 1 3 12" stroke="#e08a1e" stroke-width="1.8" stroke-linecap="round"/>` +
					`<path d="M2 5 L3 13 L11 11" stroke="#e08a1e" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/>` +
					`</svg><span>` + escapeHTMLText(txt) + `</span></span>`
				return `<div class="dk-journal-h2-wrap">`, note + `</div>`, false
			}
		}
		return "", "", false
	}
	if b.Kind != model.BlockImage || c.Pal.Style.Image.Frame != ImageFramePolaroid {
		return "", "", false
	}
	ord := st.imageOrd
	cls := fmt.Sprintf("dk-journal-fig dk-journal-fig-%d", ord%4)
	if strings.TrimSpace(exportCaption(b.ImageAlt)) == "" {
		cls += " dk-journal-fig-nocap"
	}
	before = fmt.Sprintf(`<div class="%s">`, cls)
	if b.ImageAlign != model.ImageAlignRight {
		if txt := journalHTMLNoteFor(c, "image", ord+1); txt != "" {
			after = `<div class="dk-journal-img-note" aria-hidden="true">` +
				`<span class="dk-journal-img-note-txt">` + escapeHTMLText(txt) + `</span>` +
				`<svg class="dk-journal-img-note-svg" viewBox="0 0 54 22" fill="none">` +
				`<path d="M52 4 Q24 0 4 14" stroke="#e08a1e" stroke-width="1.8" stroke-linecap="round"/>` +
				`<path d="M2 6 L3 15 L12 13" stroke="#e08a1e" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/>` +
				`</svg></div></div>`
			return before, after, false
		}
	}
	if ord == 0 && b.ImageAlign != model.ImageAlignRight {
		after = `<svg class="dk-journal-arrow" viewBox="0 0 110 64" fill="none" aria-hidden="true">` +
			`<path d="M100 10 C70 6 40 20 18 52" stroke="#e08a1e" stroke-width="2.4" stroke-linecap="round"/>` +
			`<path d="M10 40 L17 54 L31 48" stroke="#e08a1e" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"/>` +
			`</svg></div>`
	} else {
		after = `</div>`
	}
	return before, after, false
}
