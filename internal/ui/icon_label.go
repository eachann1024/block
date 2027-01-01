package ui

import (
	"unicode"

	"block/internal/icons"
	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

// OpticalTextOffsetY returns the vertical translation (in logical pixels, negative = up)
// that aligns glyph ink optically with centered vector icons inside a Row or badge pill.
// System CJK/Latin fonts sit ~0.5–0.75px below the geometric line-box center at small UI sizes.
func OpticalTextOffsetY(label string, fontSize float32) float32 {
	if label == "" || fontSize <= 0 {
		return 0
	}
	scale := MenuScale()
	if scale <= 0 {
		scale = 1
	}
	base := fontSize / scale
	// At the 11px hint size Han glyphs already sit close to the line center.
	if fontSize == theme.FontMeta*scale {
		for _, r := range label {
			if unicode.Is(unicode.Han, r) {
				return -0.25 * scale
			}
		}
	}
	if base <= 12.2 {
		if hasTextDescender(label) {
			return -0.5 * scale
		}
		return -0.75 * scale
	}
	if base <= 14.5 {
		return -0.5 * scale
	}
	return 0
}

// ApplyOpticalTextCenter vertically nudges a text element so its ink aligns with
// adjacent centered icons or enclosing badge pills.
func ApplyOpticalTextCenter(text ui.Element, label string, fontSize float32) ui.Element {
	return centerIconText(text, label, fontSize, theme.WeightRegular, "")
}

func centerIconText(text ui.Element, label string, fontSize float32, weight int, family string) ui.Element {
	var m controlMetrics
	if family == "" {
		m = controlFont(fontSize, weight)
	}
	return m.center(text, label, fontSize)
}

func hasTextDescender(s string) bool {
	for _, r := range s {
		switch r {
		case 'g', 'j', 'p', 'q', 'y', 'Q', ',', ';', '(', ')', '[', ']', '{', '}', '|', '_':
			return true
		}
	}
	return false
}

// IconLabelOptions configures a shared IconLabel row (icon + optically centered single-line text).
type IconLabelOptions struct {
	Icon        icons.Icon
	IconSize    float32
	IconColors  theme.IconColors
	Animated    bool
	Active      bool
	Label       string
	Font        string
	FontSize    float32
	LineHeight  float32
	FontWeight  int
	Color       ui.Color
	Gap         float32
	Trailing    bool
	Ellipsis    bool
	AllowShrink bool
}

// IconLabel renders an icon and a single-line label sharing one optical vertical center.
func IconLabel(c *ui.Context, opts IconLabelOptions) ui.Element {
	pal := theme.Ocean()
	fontSize := opts.FontSize
	if fontSize <= 0 {
		fontSize = theme.FontSmall
	}
	lineH := opts.LineHeight
	if lineH <= 0 {
		switch {
		case fontSize <= theme.FontMeta:
			lineH = theme.LineMeta
		case fontSize <= theme.FontSmall:
			lineH = theme.LineSmall
		default:
			lineH = theme.LineBody
		}
	}
	iconSize := opts.IconSize
	if iconSize <= 0 {
		iconSize = theme.IconInline
	}
	gap := opts.Gap
	if gap <= 0 {
		gap = theme.Space6
	}
	col := opts.Color
	if col.A == 0 {
		col = pal.Text
	}
	ic := opts.IconColors
	if ic.Line.A == 0 && ic.Accent.A == 0 && ic.Fill.A == 0 {
		ic = pal.MinimalIconColors(col)
	}
	drawIcon := func() {
		if opts.Icon == "" {
			return
		}
		if opts.Animated {
			icons.DrawAnimated(c.Key("icon-label-icon"), opts.Icon, iconSize, ic, opts.Active)
		} else {
			icons.Draw(c.Key("icon-label-icon"), opts.Icon, iconSize, ic)
		}
	}
	drawText := func() {
		if opts.Label == "" {
			return
		}
		t := ui.Text(c.Key("icon-label-text"), opts.Label).
			FontSize(fontSize).
			FixedLineHeight(lineH).
			TextColor(col).
			SingleLine()
		if opts.Font != "" {
			t.Font(opts.Font)
		}
		if opts.FontWeight > 0 {
			t.FontWeight(opts.FontWeight)
		}
		if opts.Ellipsis || opts.AllowShrink {
			t.MinWidth(0).Shrink(1)
			if opts.Ellipsis {
				t.Ellipsis("…")
			}
		} else {
			t.Shrink(0)
		}
		centerIconText(t, opts.Label, fontSize, opts.FontWeight, opts.Font)
	}
	row := ui.Row(c).Height(lineH).Gap(gap).AlignItems(ui.Center)
	if opts.AllowShrink || opts.Ellipsis {
		row.MinWidth(0).Shrink(1)
	} else {
		row.Shrink(0)
	}
	return row.Children(func() {
		if opts.Trailing {
			drawText()
			drawIcon()
		} else {
			drawIcon()
			drawText()
		}
	})
}
