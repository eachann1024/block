package theme

import "github.com/egoist/mygo/ui"

// SidebarFlow returns the light along the paper edge and its surrounding glow.
func (p Palette) SidebarFlow() (core, glow ui.Color) {
	if p.Dark {
		return ui.Hex("#9ee4d3"), ui.Hex("#82e9cc")
	}
	return ui.Hex("#247963"), ui.Hex("#5fb49d")
}

// EdgeFloatColors holds Ocean Paper tokens for the rounded floating
// Sidebar / AI drawer cards (Scheme A).
type EdgeFloatColors struct {
	CardBorder ui.Color
}

// EdgeFloat returns the floating card colour set for p.
func (p Palette) EdgeFloat() EdgeFloatColors {
	if p.SkinRepaintsShell() {
		if p.Dark {
			return EdgeFloatColors{CardBorder: p.BtnBorder}
		}
		return EdgeFloatColors{CardBorder: p.Hairline}
	}
	if p.Dark {
		return EdgeFloatColors{
			CardBorder: ui.Hex("#343944"),
		}
	}
	return EdgeFloatColors{
		CardBorder: ui.Hex("#dedede"),
	}
}
