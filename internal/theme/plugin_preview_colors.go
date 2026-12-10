package theme

import s "github.com/egoist/mygo/style"

// PluginPreviewColors holds semantic surface tokens for live plugin previews
// (article theme simulations, multi-card pagination previews, and before/after diffs).
type PluginPreviewColors struct {
	OuterBG      s.Color
	OuterBorder  s.Color
	CanvasBG     s.Color
	CardBG       s.Color
	CardBorder   s.Color
	TitleFG      s.Color
	BodyFG       s.Color
	MutedFG      s.Color
	AccentFG     s.Color
	AccentSoft   s.Color
	CodeBG       s.Color
	BeforeBG     s.Color
	BeforeBorder s.Color
	AfterBG      s.Color
	AfterBorder  s.Color
}

// PluginPreview returns the semantic colour group for a plugin preview surface.
// Supported presets: "ocean" (default), "paper", "ink", "warm".
func (p Palette) PluginPreview(preset string) PluginPreviewColors {
	base := PluginPreviewColors{
		OuterBG:      p.Shell,
		OuterBorder:  p.Hairline,
		CanvasBG:     p.Paper,
		CardBG:       p.Card,
		CardBorder:   p.BtnBorder,
		TitleFG:      p.Text,
		BodyFG:       p.Text,
		MutedFG:      p.TextSecondary,
		AccentFG:     p.Accent,
		AccentSoft:   p.Selected,
		CodeBG:       p.Hover,
		BeforeBG:     p.Shell,
		BeforeBorder: p.Hairline,
		AfterBG:      p.Selected,
		AfterBorder:  p.Accent,
	}

	switch preset {
	case "paper":
		base.CanvasBG = s.Hex("#F5F8FC")
		base.CardBG = s.Hex("#FFFFFF")
		base.CardBorder = s.Hex("#DCE6F2")
		base.TitleFG = s.Hex("#0F172A")
		base.BodyFG = s.Hex("#1E293B")
		base.MutedFG = s.Hex("#64748B")
		base.AccentFG = s.Hex("#2563EB")
		base.AccentSoft = s.Hex("#EFF6FF")
		base.CodeBG = s.Hex("#F1F5F9")
	case "ink":
		base.CanvasBG = s.Hex("#111317")
		base.CardBG = s.Hex("#181B20")
		base.CardBorder = s.Hex("#2A2F38")
		base.TitleFG = s.Hex("#F3F4F6")
		base.BodyFG = s.Hex("#E5E7EB")
		base.MutedFG = s.Hex("#9CA3AF")
		base.AccentFG = s.Hex("#60A5FA")
		base.AccentSoft = s.Hex("#1E293B")
		base.CodeBG = s.Hex("#0D0F12")
	case "warm":
		base.CanvasBG = s.Hex("#FAF6EF")
		base.CardBG = s.Hex("#FFFDF8")
		base.CardBorder = s.Hex("#E6DDD0")
		base.TitleFG = s.Hex("#2B241D")
		base.BodyFG = s.Hex("#3B3128")
		base.MutedFG = s.Hex("#786B5D")
		base.AccentFG = s.Hex("#9A3412")
		base.AccentSoft = s.Hex("#FEF3C7")
		base.CodeBG = s.Hex("#F3ECE1")
	}
	return base
}
