package theme

import (
	"block/internal/model"
	s "github.com/egoist/mygo/style"
)

// CalloutColors holds the 5-state semantic colour set for callout blocks and menus.
type CalloutColors struct {
	BG       s.Color
	Border   s.Color
	Accent   s.Color
	IconFill s.Color
	Text     s.Color
}

// Callout returns the semantic light/dark colours for a callout kind.
func (p Palette) Callout(kind model.CalloutKind) CalloutColors {
	if p.Dark {
		switch kind {
		case model.CalloutTip:
			return CalloutColors{BG: s.Hex("#182923"), Border: s.Hex("#284d3e"), Accent: s.Hex("#4fd69c"), IconFill: s.Hex("#203d31"), Text: s.Hex("#7ce8b8")}
		case model.CalloutImportant:
			return CalloutColors{BG: s.Hex("#231e34"), Border: s.Hex("#3f3366"), Accent: s.Hex("#a78bfa"), IconFill: s.Hex("#312750"), Text: s.Hex("#c4b5fd")}
		case model.CalloutWarning:
			return CalloutColors{BG: s.Hex("#2b2316"), Border: s.Hex("#544021"), Accent: s.Hex("#f5a623"), IconFill: s.Hex("#3d2f19"), Text: s.Hex("#f8c165")}
		case model.CalloutCaution:
			return CalloutColors{BG: s.Hex("#2d1b1e"), Border: s.Hex("#592e34"), Accent: s.Hex("#f26d6d"), IconFill: s.Hex("#422328"), Text: s.Hex("#ff9b9b")}
		default:
			return CalloutColors{BG: s.Hex("#1b2434"), Border: s.Hex("#2f4368"), Accent: s.Hex("#7aa2f7"), IconFill: s.Hex("#253552"), Text: s.Hex("#9ab8ff")}
		}
	}
	switch kind {
	case model.CalloutTip:
		return CalloutColors{BG: s.Hex("#edf7f2"), Border: s.Hex("#bce3cf"), Accent: s.Hex("#1f8a5b"), IconFill: s.Hex("#d3efe1"), Text: s.Hex("#166541")}
	case model.CalloutImportant:
		return CalloutColors{BG: s.Hex("#f3f0fb"), Border: s.Hex("#d6ccf2"), Accent: s.Hex("#6e56cf"), IconFill: s.Hex("#e4ddf8"), Text: s.Hex("#4c389e")}
	case model.CalloutWarning:
		return CalloutColors{BG: s.Hex("#fdf5e8"), Border: s.Hex("#edd4a8"), Accent: s.Hex("#b86b11"), IconFill: s.Hex("#f7e2be"), Text: s.Hex("#8a4e08")}
	case model.CalloutCaution:
		return CalloutColors{BG: s.Hex("#fceeee"), Border: s.Hex("#f1c4c4"), Accent: s.Hex("#c93b3b"), IconFill: s.Hex("#f8dada"), Text: s.Hex("#962727")}
	default:
		return CalloutColors{BG: s.Hex("#eef3fc"), Border: s.Hex("#c9d8f3"), Accent: s.Hex("#547dd0"), IconFill: s.Hex("#dce7fa"), Text: s.Hex("#2c4c8c")}
	}
}

// ReactionPillColors holds the idle/hover/active colours for annotation reaction pills.
type ReactionPillColors struct {
	FG      s.Color
	BG      s.Color
	HoverBG s.Color
	Border  s.Color
}

// ReactionPill returns the light/dark colours for a reaction pill.
func (p Palette) ReactionPill(active bool) ReactionPillColors {
	if p.Dark {
		c := ReactionPillColors{
			FG:      s.Hex("#9ec3ff"),
			BG:      s.Hex("#212e47"),
			HoverBG: s.Hex("#2d4673"),
			Border:  s.Hex("#33486e"),
		}
		if active {
			c.BG = s.Hex("#283d63")
			c.Border = s.Hex("#6f97e6")
		}
		if skinActive() {
			c = ReactionPillColors{
				FG:      p.AccentHover,
				BG:      p.SelectionBG.Alpha(0.55).Over(p.Paper),
				HoverBG: p.SelectionBG,
				Border:  p.SelectionBG,
			}
			if active {
				c.BG = p.SelectionBG
				c.Border = p.Accent
			}
		}
		return c
	}
	c := ReactionPillColors{
		FG:      s.Hex("#1757ac"),
		BG:      s.Hex("#eaf2fd"),
		HoverBG: s.Hex("#d4e5fb"),
		Border:  s.Hex("#cfe0f8"),
	}
	if active {
		c.BG = s.Hex("#dceafb")
		c.Border = s.Hex("#8cb3ec")
	}
	if skinActive() {
		c = ReactionPillColors{
			FG:      p.Accent,
			BG:      p.SelectionBG.Alpha(0.45).Over(p.Paper),
			HoverBG: p.SelectionBG,
			Border:  p.SelectedBorder,
		}
		if active {
			c.BG = p.SelectionBG
			c.Border = p.Accent
		}
	}
	return c
}
