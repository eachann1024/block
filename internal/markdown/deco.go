package markdown

import (
	"block/internal/model"

	"github.com/egoist/mygo/ui"
)

// themeDeco is one theme's own furniture for the raster (PNG/PDF) export.
// Each theme registers it from deco_<theme>.go in an init func, so themes can
// grow their ornaments without touching the shared layout and painter.
// Every hook is optional and never runs for the legacy Ocean export.
type themeDeco struct {
	// Scene runs once the layout is finished; it may adjust blocks, grow the
	// page, or stash data for the painters in sc.deco.
	Scene func(sc *exportScene)
	// Under paints after the substrate, cards and page ornaments, before the
	// title and body. from/to is the vertical page band being painted.
	Under func(p *ui.Painter, sc *exportScene, from, to float32)
	// Block runs before each body block is painted, for furniture around it.
	// Returning true replaces the default painting of that block.
	Block func(p *ui.Painter, sc *exportScene, b *paintedBlock) bool
	// Over paints after everything else, footer included.
	Over func(p *ui.Painter, sc *exportScene, from, to float32)
}

var themeDecos = map[model.ExportTheme]themeDeco{}

func registerThemeDeco(t model.ExportTheme, d themeDeco) { themeDecos[t] = d }

// inBand reports whether the span [y0, y1] (plus pad for shadows and tilt)
// touches the page band being painted.
func inBand(y0, y1, from, to, pad float32) bool {
	return y1+pad >= from && y0-pad <= to
}
