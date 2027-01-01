package ui

import (
	"math"
	"strings"
	"unicode"

	"block/internal/icons"
	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

// ShortcutLabelStyle configures typography and tint for ShortcutLabel.
type ShortcutLabelStyle struct {
	Font       string
	FontSize   float32
	LineHeight float32
	FontWeight int
	Color      ui.Color
	IsShortcut bool
}

type shortcutSegment struct {
	text string
	key  icons.Icon
}

func keyRuneIcon(r rune) (icons.Icon, bool) {
	switch r {
	case '⌘':
		return icons.KeyCommand, true
	case '⌥':
		return icons.KeyOption, true
	case '↩', '↵', '⏎':
		return icons.KeyReturn, true
	case '⇧':
		return icons.KeyShift, true
	case '⌃':
		return icons.KeyControl, true
	case '⌫':
		return icons.KeyBackspace, true
	case '↑':
		return icons.ArrowUp, true
	case '↓':
		return icons.ArrowDown, true
	case '←':
		return icons.ArrowLeft, true
	case '→':
		return icons.ArrowRight, true
	default:
		return "", false
	}
}

func parseShortcutSegments(text string, isShortcut bool) (segs []shortcutSegment, hasKey bool) {
	runes := []rune(text)
	hasKeyGlyph := false
	for _, r := range runes {
		if _, ok := keyRuneIcon(r); ok {
			hasKeyGlyph = true
			break
		}
	}
	isPlusConnector := func(i int) bool {
		if runes[i] != '+' {
			return false
		}
		if isShortcut || hasKeyGlyph {
			return true
		}
		return i > 0 && i+1 < len(runes) && unicode.IsSpace(runes[i-1]) && unicode.IsSpace(runes[i+1])
	}

	var buf strings.Builder
	flushText := func() {
		label := buf.String()
		buf.Reset()
		if isShortcut {
			// The row already separates keys, including in labels like "⌘ + K".
			label = strings.Trim(label, " ")
		}
		if label != "" {
			segs = append(segs, shortcutSegment{text: label})
		}
	}
	for i, r := range runes {
		if glyph, ok := keyRuneIcon(r); ok {
			hasKey = true
			flushText()
			segs = append(segs, shortcutSegment{key: glyph})
			continue
		}
		if isPlusConnector(i) {
			hasKey = true
			flushText()
			segs = append(segs, shortcutSegment{key: icons.Plus})
			continue
		}
		buf.WriteRune(r)
	}
	flushText()
	if hasKey {
		for i := range segs {
			if segs[i].text != "" {
				segs[i].text = strings.ReplaceAll(segs[i].text, " ", "\u00a0")
			}
		}
	}
	return segs, hasKey
}

// keyGlyphInk describes a shortcut glyph's visible ink, stroke included: its
// extent in the 24-unit SVG grid and the height it should render at, in em.
type keyGlyphInk struct {
	w, h     float32
	heightEm float32
}

// keyGlyphInks sizes every key symbol against a capital letter (~0.72em tall).
// Square glyphs match that height. Wide ones (⌥, ⌫) stay lower so they cover a
// similar area instead of looking larger, and the `+` connector stays lighter.
// Update w and h together with the SVG, because the slot width depends on them.
var keyGlyphInks = map[icons.Icon]keyGlyphInk{
	icons.KeyCommand:   {w: 20, h: 20, heightEm: 0.74},
	icons.KeyShift:     {w: 20, h: 18.6, heightEm: 0.72},
	icons.KeyOption:    {w: 20.29, h: 14.69, heightEm: 0.62},
	icons.KeyControl:   {w: 17.09, h: 9.59, heightEm: 0.41},
	icons.KeyReturn:    {w: 19.04, h: 16.98, heightEm: 0.70},
	icons.KeyBackspace: {w: 20.95, h: 15.5, heightEm: 0.64},
	icons.ArrowUp:      {w: 15.48, h: 18.28, heightEm: 0.74},
	icons.ArrowDown:    {w: 15.48, h: 18.28, heightEm: 0.74},
	icons.ArrowLeft:    {w: 18.28, h: 15.48, heightEm: 0.627},
	icons.ArrowRight:   {w: 18.28, h: 15.48, heightEm: 0.627},
	icons.Plus:         {w: 16.1, h: 16.1, heightEm: 0.60},
}

// keyGlyphMetrics returns the SVG render box size and the real ink width of a
// shortcut glyph. Slots use the ink width so glyphs never spill into the gap.
func keyGlyphMetrics(glyph icons.Icon, fontSize float32) (svgSize, inkW float32) {
	ink, ok := keyGlyphInks[glyph]
	if !ok {
		ink = keyGlyphInks[icons.KeyCommand]
	}
	svgSize = fontSize * ink.heightEm * 24 / ink.h
	return svgSize, svgSize * ink.w / 24
}

// Align the gap to half pixels (2.5px at both 11px and 12px).
func shortcutTokenGap(fontSize float32) float32 {
	return max(theme.Space2, float32(math.Round(float64(fontSize*0.22*2))/2))
}

// ShortcutLabel renders text with embedded keycap glyphs (`⌘`, `⌥`, `↩`, `⇧`, `⌃`, `⌫`, `↑`, `↓`, `←`, `→`, `+`)
// as centered vector icons sharing one optical vertical center with surrounding text (thinkly-fast ui/shortcut_label.rs).
func ShortcutLabel(c *ui.Context, text string, style ShortcutLabelStyle) ui.Element {
	lineH := style.LineHeight
	if lineH <= 0 {
		lineH = style.FontSize * 1.4
	}
	segs, hasKey := parseShortcutSegments(text, style.IsShortcut)
	if !hasKey {
		t := ui.Text(c, text).FontSize(style.FontSize).FixedLineHeight(lineH).TextColor(style.Color).SingleLine()
		if style.Font != "" {
			t.Font(style.Font)
		}
		if style.FontWeight > 0 {
			t.FontWeight(style.FontWeight)
		}
		centerIconText(t, text, style.FontSize, style.FontWeight, style.Font)
		return t
	}
	pal := theme.Ocean()

	row := ui.Row(c).Height(lineH).Shrink(0).AlignItems(ui.Center)
	if style.IsShortcut {
		row.Gap(shortcutTokenGap(style.FontSize))
	}
	row.Children(func() {
		for _, seg := range segs {
			if seg.key != "" {
				svgSize, inkW := keyGlyphMetrics(seg.key, style.FontSize)
				// Round up to half a pixel so the slot always contains the ink.
				slotW := float32(math.Ceil(float64(inkW*2)) / 2)
				if !style.IsShortcut {
					// Add 1px breathing room per side when a key glyph sits inline in prose.
					slotW += 2
				}
				slot := ui.Box(c).Size(slotW, lineH).Shrink(0)
				slot.Children(func() {
					icons.Draw(c, seg.key, svgSize, pal.MinimalIconColors(style.Color)).
						Absolute().
						Left((slotW - svgSize) / 2).
						Top((lineH - svgSize) / 2)
				})
				continue
			}
			t := ui.Text(c, seg.text).FontSize(style.FontSize).FixedLineHeight(lineH).TextColor(style.Color).SingleLine().Shrink(0)
			if style.Font != "" {
				t.Font(style.Font)
			}
			if style.FontWeight > 0 {
				t.FontWeight(style.FontWeight)
			}
			centerIconText(t, seg.text, style.FontSize, style.FontWeight, style.Font)
		}
	})
	return row
}

// Keycap renders a shortcut chip (thinkly-fast ui/shortcut_label.rs `kbd`):
// 18px tall, 5px side padding, 4px radius, shell fill with a btn-border ring
// and 11px secondary text. Use it for every inline shortcut hint.
func Keycap(c *ui.Context, label string) ui.Element {
	pal := theme.Ocean()
	key := ui.Row(c).Height(theme.KeycapHeight).Padding(0, theme.KeycapPadX, 0, theme.KeycapPadX).
		Shrink(0).AlignItems(ui.Center).Justify(ui.Center)
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		applyGlassControlColors(key.Radius(theme.RadiusSM), pal, c.Preferences(), g.SegmentTrackBG, g.ControlBorder)
	} else {
		key.Radius(theme.RadiusXS).Background(pal.Shell)
	}
	return key.Children(func() {
		ShortcutLabel(c, label, ShortcutLabelStyle{
			FontSize:   theme.KeycapFontSize,
			LineHeight: theme.LineMeta,
			FontWeight: theme.WeightRegular,
			Color:      pal.TextSecondary,
			IsShortcut: true,
		})
	})
}

// ShortcutKeycap formats a shortcut spec (e.g. "cmd-k") and renders it as a Keycap.
func ShortcutKeycap(c *ui.Context, spec string) ui.Element {
	return Keycap(c, FormatShortcutDisplay(spec))
}
