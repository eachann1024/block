package ui

import (
	"math"
	"strings"
	"unicode"

	"block/internal/icons"
	"block/internal/theme"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ShortcutLabelStyle configures typography and tint for ShortcutLabel.
type ShortcutLabelStyle struct {
	Font       string
	FontSize   float32
	LineHeight float32
	FontWeight int
	Color      mygostyle.Color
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
			segs = append(segs, shortcutSegment{key: icons.KeyPlus})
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
	const (
		targetInkEm float32 = 0.75
		plusInkEm   float32 = 0.56
	)
	switch glyph {
	case icons.KeyPlus:
		// key-plus spans 15.5 / 24 units; 0.56em matches compact connector proportions.
		inkW = fontSize * plusInkEm
		svgSize = inkW / (15.5 / 24.0)
	case icons.ArrowUp, icons.ArrowDown:
		// Vertical arrow icons span 16.75 / 24 tall and 13.0 / 24 wide.
		svgSize = fontSize * (targetInkEm / (16.75 / 24.0))
		inkW = svgSize * (13.0 / 24.0)
	case icons.ArrowLeft, icons.ArrowRight:
		// Horizontal arrow icons span 16.75 / 24 wide and 13.0 / 24 tall.
		inkW = fontSize * targetInkEm
		svgSize = inkW / (16.75 / 24.0)
	default:
		// key-command, key-option, key-shift, key-control, key-return, key-backspace
		// are all normalized onto one 16.5 / 24 optical ink grid (1.5 stroke).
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

func needsLatinCapNudge(s string) bool {
	hasAlnum := false
	for _, r := range s {
		if r >= 0x2E80 {
			return false
		}
		switch r {
		case 'g', 'j', 'p', 'q', 'y', 'Q', ',', ';', '(', ')', '[', ']', '{', '}', '|', '_':
			return false
		}
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			hasAlnum = true
		}
	}
	return hasAlnum
}

// ShortcutLabel renders text with embedded keycap glyphs (`⌘`, `⌥`, `↩`, `⇧`, `⌃`, `⌫`, `↑`, `↓`, `←`, `→`, `+`)
// as centered vector icons sharing one vertical center with surrounding text (thinkly-fast ui/shortcut_label.rs).
func ShortcutLabel(text string, style ShortcutLabelStyle) ui.Element {
	lineH := style.LineHeight
	if lineH <= 0 {
		lineH = style.FontSize * 1.4
	}
	segs, hasKey := parseShortcutSegments(text, style.IsShortcut)
	if !hasKey {
		attrs := []mygostyle.Attr{mygostyle.FontSize(style.FontSize), mygostyle.FixedLineHeight(lineH), mygostyle.TextColor(style.Color), mygostyle.SingleLine(true)}
		if style.Font != "" {
			attrs = append(attrs, mygostyle.Font(style.Font))
		}
		if style.FontWeight > 0 {
			attrs = append(attrs, mygostyle.FontWeight(mygostyle.Weight(style.FontWeight)))
		}
		if style.IsShortcut && needsLatinCapNudge(text) {
			attrs = append(attrs, mygostyle.Y(-0.5))
		}
		return ui.Text(text).Style(attrs...)
	}
	pal := theme.Ocean()

	rowAttrs := []mygostyle.Attr{mygostyle.Height(lineH), mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center)}
	if style.IsShortcut {
		rowAttrs = append(rowAttrs, mygostyle.Gap(shortcutTokenGap(style.FontSize)))
	}
	row := ui.Row().Style(rowAttrs...)
	row.Children(func() {
		for _, seg := range segs {
			if seg.key != "" {
				svgSize, inkW := keyGlyphMetrics(seg.key, style.FontSize)
				slotW := float32(math.Round(float64(inkW)))
				if !style.IsShortcut {
					slotW += 2
				}
				slot := ui.Box().Style(mygostyle.Width(slotW), mygostyle.Height(lineH), mygostyle.NoShrink(true))
				slot.Children(func() {
					icons.Draw(seg.key, svgSize, pal.MinimalIconColors(style.Color)).
						Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left((slotW-svgSize)/2), mygostyle.Top((lineH-svgSize)/2))
				})
				continue
			}
			attrs := []mygostyle.Attr{mygostyle.FontSize(style.FontSize), mygostyle.FixedLineHeight(lineH), mygostyle.TextColor(style.Color), mygostyle.SingleLine(true), mygostyle.NoShrink(true)}
			if style.Font != "" {
				attrs = append(attrs, mygostyle.Font(style.Font))
			}
			if style.FontWeight > 0 {
				attrs = append(attrs, mygostyle.FontWeight(mygostyle.Weight(style.FontWeight)))
			}
			if style.IsShortcut && needsLatinCapNudge(seg.text) {
				attrs = append(attrs, mygostyle.Y(-0.5))
			}
			ui.Text(seg.text).Style(attrs...)
		}
	})
	return row
}

// Keycap renders a shortcut chip.
func Keycap(label string) ui.Element {
	c := ui.Current()
	pal := theme.Ocean()
	key := ui.Row().Style(mygostyle.Height(theme.KeycapHeight), mygostyle.Padding(0, theme.KeycapPadX, 0, theme.KeycapPadX), mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center))
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		applyGlassControlColors(key.Style(mygostyle.Radius(theme.RadiusSM)), pal, c.Preferences(), g.SegmentTrackBG, g.ControlBorder)
	} else {
		key.Style(mygostyle.Radius(theme.RadiusXS), mygostyle.Background(pal.Shell))
	}
	return key.Children(func() {
		ShortcutLabel(label, ShortcutLabelStyle{
			FontSize:   theme.KeycapFontSize,
			LineHeight: theme.LineMeta,
			FontWeight: theme.WeightRegular,
			Color:      pal.TextSecondary,
			IsShortcut: true,
		})
	})
}

// ShortcutKeycap formats a shortcut spec (e.g. "cmd-k") and renders it as a Keycap.
func ShortcutKeycap(spec string) ui.Element {
	return Keycap(FormatShortcutDisplay(spec))
}
