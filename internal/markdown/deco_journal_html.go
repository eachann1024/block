package markdown

import (
	"fmt"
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

func journalHTMLTop(_ *htmlDecoCtx) string {
	return `<svg class="dk-journal-clip" viewBox="0 0 30 86" fill="none" aria-hidden="true">` +
		`<path d="M10 60 V16 a7 7 0 0 1 14 0 v52 a11 11 0 0 1 -22 0 V24" stroke="#8a97a6" stroke-width="3" stroke-linecap="round"/>` +
		`</svg>`
}

func journalHTMLBlock(c *htmlDecoCtx, b *model.Block, _ int, st *htmlRenderState) (before, after string, replaced bool) {
	if b.Kind != model.BlockImage || c.Pal.Style.Image.Frame != ImageFramePolaroid {
		return "", "", false
	}
	ord := st.imageOrd
	cls := fmt.Sprintf("dk-journal-fig dk-journal-fig-%d", ord%4)
	if strings.TrimSpace(exportCaption(b.ImageAlt)) == "" {
		cls += " dk-journal-fig-nocap"
	}
	before = fmt.Sprintf(`<div class="%s">`, cls)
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
