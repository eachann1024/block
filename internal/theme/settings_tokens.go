package theme

import "github.com/egoist/mygo/ui"

// Settings, shared control, input, and system modal metrics & colour helpers.
// Kept separate from tokens.go / elevation.go so settings & modal styling stays
// self-contained while referencing the global scale tokens.
const (
	// Settings page canvas & card geometry.
	SettingsCardGap            = Space16
	SettingsCardPadX           = Space16
	SettingsCardPadY           = Space4
	SettingsCardTitlePadTop    = Space12
	SettingsCardTitlePadBottom = Space4
	SettingsPagePad            = Space20
	SettingsPagePadX   float32 = 48
	SettingsPagePadNarrow      = Space16
	SettingsPagePadBottom      = Space24

	// Segmented control track & segment item geometry.
	SegmentTrackHeight         = HeightCompact // 28
	SegmentItemHeight  float32 = 24

	// Standard form input geometry.
	InputHeight          = HeightCompact // 28
	InputPadX            = Space8
	InputMultiLinePadY   = Space6
	InputFocusHaloSpread float32 = 3

	// Compact monospace metadata chip (hostnames, versions, addresses).
	MonoChipPadY = Space2
	MonoChipPadX = Space6

	// Checkbox box dimension.
	CheckboxSize float32 = 16

	// System modal geometry (480px default width, 16px outer radius, 20px padding).
	ModalRadius         float32 = 16
	ModalRadiusInner            = ModalRadius - 1
	ModalDefaultWidth   float32 = 480
	ModalPad                    = Space20
	ModalMargin                 = Space24
	ModalMarginCentered         = Space20
	ModalGroupGap               = Space8
	ModalSectionGap             = Space16
	ModalFooterTopGap           = Space24
	ModalButtonHeight           = HeightCompact // 28
	ModalButtonPadX     float32 = 14
	ModalButtonGap              = Space10

	// Menu & tooltip spacing tokens replacing raw literals in internal/ui.
	MenuSeparatorMarginY float32 = 3
	InlineConfirmPadX            = Space8
	TooltipPadY          float32 = 5
	TooltipPadXCompact           = Space10
	TooltipPadXDefault   float32 = 11
	TooltipGapCompact    float32 = 5
	TooltipGapDefault    float32 = 7
)

// SettingsCardBG returns the card fill for settings sections: crisp Paper in
// light mode and elevated Card above SettingsBG in dark mode.
func (p Palette) SettingsCardBG() ui.Color {
	if p.Dark {
		return p.Card
	}
	return p.Paper
}

// SettingsNavActiveBG returns the selected row fill in the settings sidebar:
// pure Paper in light mode and a gently lifted neutral surface in dark mode.
func (p Palette) SettingsNavActiveBG() ui.Color {
	if p.Dark {
		if p.SkinRepaintsShell() {
			return p.Card
		}
		return ui.Hex("#2c2c2c")
	}
	return p.Paper
}

// SettingsSubtleShadows returns the lightest elevation tier for raised inline
// surfaces such as the active settings sidebar row and active segmented thumb.
func (p Palette) SettingsSubtleShadows() []Shadow {
	if p.Dark {
		return []Shadow{{0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.28)}}
	}
	return []Shadow{{0, 1, 2, 0, ui.RGBA(0, 0, 0, 0.06)}}
}

// InkPrimaryColors returns foreground and background colours for the ink
// primary button: primary text fill with paper ink, inverting cleanly in dark mode.
func (p Palette) InkPrimaryColors(hovered, pressed bool) (fg, bg ui.Color) {
	fg = p.Paper
	bg = p.Text
	if p.Dark {
		if pressed {
			bg = p.Text.Mix(p.Paper, 0.20)
		} else if hovered {
			bg = p.Text.Mix(p.Paper, 0.10)
		}
		return fg, bg
	}
	if pressed {
		bg = p.Text.Mix(ui.Hex("#000000"), 0.28)
	} else if hovered {
		bg = p.Text.Mix(p.Paper, 0.14)
	}
	return fg, bg
}

// SecondaryButtonColors returns foreground, background, and border colours for
// a borderless tonal secondary button.
func (p Palette) SecondaryButtonColors(shellBG, hovered, pressed bool) (fg, bg, bd ui.Color) {
	fg = p.Text
	bd = ui.Transparent
	if p.Dark {
		switch {
		case pressed:
			bg = p.Text.Alpha(0.18)
		case hovered:
			bg = p.Text.Alpha(0.13)
		default:
			bg = p.Text.Alpha(0.08)
		}
		return fg, bg, bd
	}
	switch {
	case pressed:
		bg = p.Text.Alpha(0.14)
	case hovered:
		bg = p.Text.Alpha(0.10)
	default:
		bg = p.Text.Alpha(0.06)
	}
	return fg, bg, bd
}

// DangerButtonColors returns foreground, background, and border colours for a
// borderless soft-tinted danger button.
func (p Palette) DangerButtonColors(hovered, pressed bool) (fg, bg, bd ui.Color) {
	fg = p.Danger
	bd = ui.Transparent
	bg = p.DangerSurface
	if pressed {
		bg = p.DangerSurface.Mix(p.Danger, 0.24)
	} else if hovered {
		bg = p.DangerSurface.Mix(p.Danger, 0.14)
	}
	return fg, bg, bd
}

// ModalCancelColors returns foreground and borderless translucent gray fill for
// cancel pill buttons in modal footers.
func (p Palette) ModalCancelColors(hovered, pressed bool) (fg, bg ui.Color) {
	fg = p.Text
	if p.Dark {
		switch {
		case pressed:
			return fg, p.Text.Alpha(0.20)
		case hovered:
			return fg, p.Text.Alpha(0.14)
		default:
			return fg, p.Text.Alpha(0.09)
		}
	}
	switch {
	case pressed:
		return fg, p.Text.Alpha(0.14)
	case hovered:
		return fg, p.Text.Alpha(0.10)
	default:
		return fg, p.Text.Alpha(0.06)
	}
}

// ModalDangerColors returns white text on solid danger fill for destructive
// modal confirmation pill buttons.
func (p Palette) ModalDangerColors(hovered, pressed bool) (fg, bg ui.Color) {
	fg = p.MenuDangerHoverFG
	bg = p.Danger
	if p.Dark {
		if pressed {
			bg = p.Danger.Mix(ui.Hex("#000000"), 0.16)
		} else if hovered {
			bg = p.Danger.Mix(ui.Hex("#ffffff"), 0.10)
		}
		return fg, bg
	}
	if pressed {
		bg = p.Danger.Mix(ui.Hex("#000000"), 0.18)
	} else if hovered {
		bg = p.Danger.Mix(ui.Hex("#000000"), 0.08)
	}
	return fg, bg
}

// SegmentedTrackBG returns the track fill for segmented controls: translucent
// selected gray in light mode, softly recessed trough in dark mode.
func (p Palette) SegmentedTrackBG() ui.Color {
	if p.Dark {
		return ui.RGBA(0, 0, 0, 0.28)
	}
	return p.Selected
}

// SegmentedActiveBG returns the raised thumb fill for the active segment: pure
// Paper white in light mode, elevated neutral in dark mode.
func (p Palette) SegmentedActiveBG() ui.Color {
	if p.Dark {
		return p.Selected.Over(p.Card)
	}
	return p.Paper
}

// InputSurfaceColors returns borderless tonal background colours for single-line
// and multi-line form inputs.
func (p Palette) InputSurfaceColors(focused, hovered bool) (bg, bd ui.Color) {
	bd = ui.Transparent
	if p.Dark {
		switch {
		case focused:
			bg = ui.RGBA(0xff, 0xff, 0xff, 0.095)
		case hovered:
			bg = ui.RGBA(0xff, 0xff, 0xff, 0.085)
		default:
			bg = ui.RGBA(0xff, 0xff, 0xff, 0.065)
		}
		return bg, bd
	}
	switch {
	case focused:
		bg = ui.RGBA(17, 17, 16, 0.075)
	case hovered:
		bg = ui.RGBA(17, 17, 16, 0.07)
	default:
		bg = ui.RGBA(17, 17, 16, 0.055)
	}
	return bg, bd
}

// InputFocusHalo returns the outer accent focus halo (~3px, 35% opacity) shown
// on focused inputs for both keyboard and pointer focus.
func (p Palette) InputFocusHalo() []Shadow {
	alpha := float32(0.35)
	if p.Dark {
		alpha = 0.38
	}
	return []Shadow{{0, 0, 0, InputFocusHaloSpread, p.Accent.Alpha(alpha)}}
}
