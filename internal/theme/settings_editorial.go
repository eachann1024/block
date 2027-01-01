package theme

import "github.com/egoist/mygo/ui"

// SettingsNeutralColors holds calm, hue-neutral card and hairline tokens for
// solid/Vellum Settings views so both dark and light modes share the exact
// temperature of the sidebar while keeping clear card hierarchy.
type SettingsNeutralColors struct {
	CardBG        ui.Color
	CardBorder    ui.Color
	RowDivider    ui.Color
	SlipBG        ui.Color
	SlipHoverBG   ui.Color
	SlipBorder    ui.Color
	SlipAddBorder ui.Color
}

// SettingsNeutral returns hue-neutral card, hairline, and tile tokens for p.
func (p Palette) SettingsNeutral() SettingsNeutralColors {
	if p.Dark {
		return SettingsNeutralColors{
			CardBG:        ui.RGBA(255, 255, 255, 0.036),
			CardBorder:    ui.RGBA(255, 255, 255, 0.072),
			RowDivider:    ui.RGBA(255, 255, 255, 0.055),
			SlipBG:        ui.RGBA(255, 255, 255, 0.04),
			SlipHoverBG:   ui.RGBA(255, 255, 255, 0.072),
			SlipBorder:    ui.RGBA(255, 255, 255, 0.08),
			SlipAddBorder: ui.RGBA(255, 255, 255, 0.16),
		}
	}
	return SettingsNeutralColors{
		CardBG:        ui.Hex("#f7f7f6"),
		CardBorder:    ui.RGBA(0, 0, 0, 0.07),
		RowDivider:    ui.RGBA(0, 0, 0, 0.06),
		SlipBG:        ui.Hex("#ffffff"),
		SlipHoverBG:   ui.Hex("#f1f1f0"),
		SlipBorder:    ui.RGBA(0, 0, 0, 0.08),
		SlipAddBorder: ui.RGBA(0, 0, 0, 0.16),
	}
}
