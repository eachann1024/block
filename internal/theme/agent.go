package theme

import "github.com/egoist/mygo/ui"

// AgentMark keeps small, single-colour brand glyphs legible on either paper.
func (p Palette) AgentMark(id string) ui.Color {
	var tint ui.Color
	switch id {
	case "claude":
		tint = ui.Hex("#D97757")
	case "dsh":
		tint = ui.Hex("#4D6BFE")
	case "codebuddy":
		tint = ui.Hex("#6C4DFF")
	case "qwen":
		tint = ui.Hex("#082DFF")
	case "kimi":
		tint = ui.Hex("#2389FF")
	case "agy", "gemini":
		tint = ui.Hex("#3186FF")
	case "kiro":
		tint = ui.Hex("#9046FF")
	case "minimax-code":
		tint = ui.Hex("#DB3558")
	default:
		return p.Text
	}
	if p.Dark {
		return tint.Mix(p.Text, .32)
	}
	return tint
}
