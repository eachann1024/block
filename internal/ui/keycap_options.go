package ui

import (
	"block/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// KeycapOptions configures an extended Keycap chip (such as shortcut recording chips).
type KeycapOptions struct {
	Recording bool
	Plain     bool
	Accent    bool
	Height    float32
	MinWidth  float32
	PaddingX  float32
	Radius    float32
	Mono      bool
}

// KeycapWithOptions renders a shortcut keycap chip with optional recording-state styling.
func KeycapWithOptions(label string, opts KeycapOptions) ui.Element {
	pal := theme.Ocean()
	h := opts.Height
	if h <= 0 {
		h = theme.KeycapHeight
	}
	if opts.Plain && !opts.Recording {
		attrs := []s.Attr{s.Height(h), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)}
		if opts.MinWidth > 0 {
			attrs = append(attrs, s.MinWidth(opts.MinWidth))
		}
		chip := ui.Row().Style(attrs...)
		return chip.Children(func() {
			ShortcutLabel(label, ShortcutLabelStyle{
				Font:       "monospace",
				FontSize:   theme.KeycapFontSize,
				LineHeight: theme.LineMeta,
				FontWeight: theme.WeightMono,
				Color:      pal.TextSecondary,
				IsShortcut: true,
			})
		})
	}
	padX := opts.PaddingX
	if padX <= 0 {
		padX = theme.KeycapPadX
	}
	rad := opts.Radius
	if rad <= 0 {
		rad = theme.RadiusXS
	}
	bg := pal.Shell
	fg := pal.TextSecondary
	if opts.Mono {
		bg = pal.Keycap().BG
		fg = pal.Text
	}
	if opts.Accent {
		bg = pal.SelectionBG
		fg = pal.SelectionFG
	}
	if opts.Recording {
		bg = pal.Accent.Alpha(0.16)
		fg = pal.Accent
	}
	weight := theme.WeightRegular
	if opts.Mono {
		weight = theme.WeightMono
	}
	attrs := []s.Attr{s.Height(h), s.Padding(0, padX, 0, padX), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(rad), s.Background(bg)}
	if opts.MinWidth > 0 {
		attrs = append(attrs, s.MinWidth(opts.MinWidth))
	}
	chip := ui.Row().Style(attrs...)
	return chip.Children(func() {
		ShortcutLabel(label, ShortcutLabelStyle{
			FontSize:   theme.KeycapFontSize,
			LineHeight: theme.LineMeta,
			FontWeight: weight,
			Color:      fg,
			IsShortcut: true,
		})
	})
}
