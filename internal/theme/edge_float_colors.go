package theme

import s "github.com/egoist/mygo/style"

// EdgeFloatColors holds Ocean Paper tokens for the rounded floating
// Sidebar / AI drawer cards (Scheme A).
type EdgeFloatColors struct {
	CardBorder s.Color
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
			CardBorder: s.Hex("#343944"),
		}
	}
	return EdgeFloatColors{
		CardBorder: s.Hex("#dedede"),
	}
}
