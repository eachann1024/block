package markdown

import (
	"strings"

	"block/internal/model"
)

// htmlThemeDeco is one theme's own furniture for the HTML export, the
// counterpart of themeDeco for the raster export. Each theme registers it from
// deco_<theme>_html.go in an init func; every hook is optional, returns markup
// (inline SVG / absolutely positioned divs, no scripts, images only as data:
// URIs because of the page CSP) and never runs for the legacy Ocean export.
type htmlThemeDeco struct {
	// CSS is appended to the stylesheet; scope selectors with the theme's own
	// class prefix (e.g. .dk-journal-…) to avoid clashing with shared rules.
	CSS func(c *htmlDecoCtx) string
	// Page is written first inside .page (position:relative; overflow:hidden),
	// for page-wide layers: frames, starfields, grids, corner marks.
	Page func(c *htmlDecoCtx) string
	// Top is written at the start of the card (.paper, or the first section),
	// before the meta line / title. The card is position:relative.
	Top func(c *htmlDecoCtx) string
	// AfterHeader is written after the title header (or the no-title bar).
	AfterHeader func(c *htmlDecoCtx) string
	// Block wraps each non-list body block: before/after are written around
	// it; replaced=true skips the default markup (before/after carry it).
	// idx is the block's index in c.Blocks' current slice; st holds the running
	// ordinals before this block renders (st.h2Count+1 is this H2's ordinal).
	Block func(c *htmlDecoCtx, b *model.Block, idx int, st *htmlRenderState) (before, after string, replaced bool)
	// End is written at the end of the card, before the footer.
	End func(c *htmlDecoCtx) string
}

var htmlThemeDecos = map[model.ExportTheme]htmlThemeDeco{}

func registerHTMLThemeDeco(t model.ExportTheme, d htmlThemeDeco) { htmlThemeDecos[t] = d }

// htmlDecoCtx is what an HTML deco hook may read about the export.
type htmlDecoCtx struct {
	Pal       PaperThemeSpec
	Vars      templateVars
	Title     string
	ShowTitle bool
	Watermark bool
	Width     int
	Blocks    []model.Block // projected body blocks, in render order
	d         htmlThemeDeco
	on        bool
	AI        *model.ExportAIDeco
}

func newHTMLDecoCtx(pal PaperThemeSpec, legacy bool, vars templateVars, title string, showTitle bool, width int, blocks []model.Block) *htmlDecoCtx {
	c := &htmlDecoCtx{Pal: pal, Vars: vars, Title: title, ShowTitle: showTitle, Width: width, Blocks: blocks}
	if !legacy {
		c.d, c.on = htmlThemeDecos[pal.Theme]
	}
	return c
}

func (c *htmlDecoCtx) run(f func(*htmlDecoCtx) string) string {
	if c == nil || !c.on || f == nil {
		return ""
	}
	return f(c)
}

func (c *htmlDecoCtx) css() string         { return c.run(c.d.CSS) }
func (c *htmlDecoCtx) page() string        { return c.run(c.d.Page) }
func (c *htmlDecoCtx) top() string         { return c.run(c.d.Top) }
func (c *htmlDecoCtx) afterHeader() string { return c.run(c.d.AfterHeader) }
func (c *htmlDecoCtx) end() string         { return c.run(c.d.End) }

func (c *htmlDecoCtx) block(b *model.Block, idx int, st *htmlRenderState) (string, string, bool) {
	if c == nil || !c.on || c.d.Block == nil {
		return "", "", false
	}
	return c.d.Block(c, b, idx, st)
}

// htmlAttr escapes s for a double-quoted attribute or SVG text node.
func htmlAttr(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}
