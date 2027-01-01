package ui

import (
	"slices"
	"strings"
	"sync"

	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

// MyGo treats LineHeight as a minimum. It takes the maximum ascent and
// descent of the base font and all runs separately, then centers that box.
// Reserve the same metrics before the first Han character arrives, including
// during IME composition. Taller objects and shifted spans can still grow it.
var richLineCache struct {
	sync.Mutex
	epoch uint64
	fonts map[ui.Font]ui.Font
}

// RichLineHeight returns the multiplier for editor controls that draw
// their own text, and for matching gutters and layout estimates.
func RichLineHeight(font ui.Font) float32 {
	return richLineFont(font).LineHeight
}

func richLineFont(font ui.Font) ui.Font {
	if font.Size <= 0 {
		return font
	}
	requested := font.LineHeight
	font.LineHeight = 0
	richLineCache.Lock()
	defer richLineCache.Unlock()
	epoch := theme.FontEpoch()
	if richLineCache.epoch != epoch || richLineCache.fonts == nil {
		richLineCache.fonts = make(map[ui.Font]ui.Font)
		richLineCache.epoch = epoch
	}
	line, ok := richLineCache.fonts[font]
	if !ok {
		line = measureRichLine(font)
		if len(richLineCache.fonts) >= 128 {
			clear(richLineCache.fonts)
		}
		richLineCache.fonts[font] = line
	}
	line.LineHeight = max(requested, line.LineHeight)
	return line
}

func measureRichLine(font ui.Font) ui.Font {
	line := font
	sample := ui.ShapeText("Ag中", font, 0).Lines()[0]
	line.LineHeight = (sample.Ascent + sample.Descent) / font.Size
	// A matching face in the configured stack can also stabilize the
	// baseline when there is already enough leading. Use it only as the
	// line's base, keeping the original font stack on the actual glyphs.
	if m := font.Metrics(); m.Ascent < sample.Ascent || m.Descent < sample.Descent {
		for family := range strings.SplitSeq(font.Family, ",") {
			candidate := font
			candidate.Family = strings.TrimSpace(family)
			if m := candidate.Metrics(); m.Ascent == sample.Ascent && m.Descent == sample.Descent {
				line.Family = candidate.Family
				break
			}
		}
	}
	return line
}

func richLineRuns(spans []ui.Span, font ui.Font) ([]ui.Span, ui.Font) {
	line := richLineFont(font)
	if line.Family != font.Family {
		spans = slices.Clone(spans)
		for i := range spans {
			if spans[i].Font == "" {
				spans[i].Font = font.Family
			}
		}
	}
	return spans, line
}

// RichLineText and ShapeRichLine apply the same metrics to painting,
// selection, navigation and IME geometry without changing document offsets.
func RichLineText(c *ui.Context, font ui.Font, spans ...ui.Span) ui.Element {
	runs, line := richLineRuns(spans, font)
	var el ui.Element
	if len(runs) == 1 && runs[0] == (ui.Span{Text: runs[0].Text}) {
		el = ui.Text(c, runs[0].Text)
	} else {
		el = ui.RichText(c, runs...)
	}
	return el.Font(line.Family).FontSize(line.Size).FontWeight(line.Weight).LineHeight(line.LineHeight)
}

func ShapeRichLine(spans []ui.Span, font ui.Font, shape ui.TextShape) *ui.TextLayout {
	spans, line := richLineRuns(spans, font)
	return ui.ShapeRichTextWith(spans, line, shape)
}
