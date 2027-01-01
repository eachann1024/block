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
		if buf.Len() > 0 {
			segs = append(segs, shortcutSegment{text: buf.String()})
			buf.Reset()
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

// keyGlyphMetrics returns the SVG render box size and optical ink width for a
// shortcut glyph so every key symbol shares identical ink height, stroke weight,
// vertical centering, and uniform inter-token spacing across macOS, Windows, and Linux.
func keyGlyphMetrics(glyph icons.Icon, fontSize float32) (svgSize, inkW float32) {
	const targetInkEm float32 = 0.75
	switch glyph {
	case icons.ArrowUp, icons.ArrowDown:
		// Vertical arrow icons span 18.28 / 24 tall and 15.48 / 24 wide (stroke 1.885).
		svgSize = fontSize * (targetInkEm / (18.28 / 24.0))
		inkW = svgSize * (15.48 / 24.0)
	case icons.ArrowLeft, icons.ArrowRight:
		// Horizontal arrow icons span 18.28 / 24 wide and 15.48 / 24 tall (stroke 1.885).
		inkW = fontSize * targetInkEm
		svgSize = inkW / (18.28 / 24.0)
	default:
		// Keep the compact modifier slot while centering the larger SVG inside it.
		// Plus stays at the same SVG size as modifiers (16.105 vs ⌘'s 20 units) so
		// the connector reads slightly smaller and lighter than ⌘ instead of towering over it.
		inkW = fontSize * targetInkEm
		svgSize = inkW / (16.5 / 24.0)
	}
	return svgSize, inkW
}

// shortcutTokenGap returns the uniform horizontal gap between adjacent shortcut
// tokens (icons and key labels), matching theme.Space4 (4px) at 12px meta size.
func shortcutTokenGap(fontSize float32) float32 {
	g := float32(math.Round(float64(fontSize * 0.30)))
	if g < 2 {
		return 2
	}
	return g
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
		ApplyOpticalTextCenter(t, text, style.FontSize)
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
				slotW := float32(math.Round(float64(inkW)))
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
			ApplyOpticalTextCenter(t, seg.text, style.FontSize)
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
