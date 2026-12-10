package theme

import s "github.com/egoist/mygo/style"

// SyntaxColors holds syntax highlighting colours for code blocks.
type SyntaxColors struct {
	Keyword s.Color
	String  s.Color
	Comment s.Color
	Number  s.Color
	Type    s.Color
	Func    s.Color
	Default s.Color
}

// Syntax returns the code block syntax highlighting palette.
func (p Palette) Syntax() SyntaxColors {
	var syn SyntaxColors
	if p.Dark {
		syn = SyntaxColors{
			Keyword: s.Hex("#ff7b72"),
			String:  s.Hex("#a5d6ff"),
			Comment: s.Hex("#8b949e"),
			Number:  s.Hex("#79c0ff"),
			Type:    s.Hex("#ffa657"),
			Func:    s.Hex("#d2a8ff"),
			Default: p.Text,
		}
	} else {
		syn = SyntaxColors{
			Keyword: s.Hex("#cf222e"),
			String:  s.Hex("#0a3069"),
			Comment: s.Hex("#6e7781"),
			Number:  s.Hex("#0550ae"),
			Type:    s.Hex("#953800"),
			Func:    s.Hex("#8250df"),
			Default: p.Text,
		}
	}
	if p.SkinRepaintsShell() {
		if p.SyntaxKeyword.A > 0 {
			syn.Keyword = p.SyntaxKeyword
		}
		if p.SyntaxString.A > 0 {
			syn.String = p.SyntaxString
		}
		if p.SyntaxComment.A > 0 {
			syn.Comment = p.SyntaxComment
		}
		if p.SyntaxNumber.A > 0 {
			syn.Number = p.SyntaxNumber
		}
		if p.SyntaxType.A > 0 {
			syn.Type = p.SyntaxType
		}
		if p.SyntaxFunction.A > 0 {
			syn.Func = p.SyntaxFunction
		}
	}
	return syn
}

// TableColors holds border, header, edge-pill handle, selection ring and tint colours for tables.
type TableColors struct {
	Border          s.Color
	HeaderBG        s.Color
	SelectedTint    s.Color
	OuterSelectRing s.Color
	HandleBG        s.Color
	HandleHoverBG   s.Color
	HandleBorder    s.Color
	HandleFG        s.Color
	HandleActiveBG  s.Color
	HandleActiveFG  s.Color
	TintSlate       s.Color
	TintOcean       s.Color
	TintEmerald     s.Color
	TintAmber       s.Color
	TintRose        s.Color
	SwatchSlate     s.Color
	SwatchOcean     s.Color
	SwatchEmerald   s.Color
	SwatchAmber     s.Color
	SwatchRose      s.Color
}

// CellTint resolves a subtle row/column background fill for a semantic tint name.
func (tc TableColors) CellTint(name string) (s.Color, bool) {
	switch name {
	case "slate":
		return tc.TintSlate, true
	case "ocean":
		return tc.TintOcean, true
	case "emerald":
		return tc.TintEmerald, true
	case "amber":
		return tc.TintAmber, true
	case "rose":
		return tc.TintRose, true
	default:
		return s.Transparent, false
	}
}

// Table returns the table border, header, handle, selection and tint colours.
func (p Palette) Table() TableColors {
	if p.Dark {
		selectedTint := s.Hex("#1f2b40")
		handleActiveFG := s.Hex("#141820")
		if skinActive() {
			selectedTint = p.SelectionBG.Alpha(0.55).Over(p.Paper)
			handleActiveFG = p.AccentText
		}
		return TableColors{
			Border:          p.MenuBorder,
			HeaderBG:        p.CodeBlockBG,
			SelectedTint:    selectedTint,
			OuterSelectRing: p.Accent.Alpha(0.22),
			HandleBG:        p.Menu,
			HandleHoverBG:   p.Hover.Over(p.Menu),
			HandleBorder:    p.BtnBorder,
			HandleFG:        p.TextSecondary,
			HandleActiveBG:  p.Accent,
			HandleActiveFG:  handleActiveFG,
			TintSlate:       s.Hex("#2a2d32"),
			TintOcean:       s.Hex("#1f2d46"),
			TintEmerald:     s.Hex("#1c3329"),
			TintAmber:       s.Hex("#352b1b"),
			TintRose:        s.Hex("#392224"),
			SwatchSlate:     s.Hex("#3a3f47"),
			SwatchOcean:     s.Hex("#314972"),
			SwatchEmerald:   s.Hex("#275340"),
			SwatchAmber:     s.Hex("#5c4824"),
			SwatchRose:      s.Hex("#663438"),
		}
	}
	if skinActive() && !p.Dark {
		return TableColors{
			Border:          p.Hairline,
			HeaderBG:        p.CodeBlockBG,
			SelectedTint:    p.Hover,
			OuterSelectRing: p.Accent.Alpha(0.22),
			HandleBG:        p.Paper,
			HandleHoverBG:   p.Hover.Over(p.Paper),
			HandleBorder:    p.BtnBorder,
			HandleFG:        p.TextSecondary,
			HandleActiveBG:  p.AccentHover,
			HandleActiveFG:  p.AccentText,
			TintSlate:       s.Hex("#e7e2d7"),
			TintOcean:       s.Hex("#dde4eb"),
			TintEmerald:     s.Hex("#dde7dc"),
			TintAmber:       s.Hex("#f1e4c6"),
			TintRose:        s.Hex("#f0dad4"),
			SwatchSlate:     s.Hex("#d5cfbe"),
			SwatchOcean:     s.Hex("#bfd0e4"),
			SwatchEmerald:   s.Hex("#bad2bd"),
			SwatchAmber:     s.Hex("#e6cb8e"),
			SwatchRose:      s.Hex("#e3b9b0"),
		}
	}
	return TableColors{
		Border:          p.Hairline,
		HeaderBG:        s.Hex("#fafaf9"),
		SelectedTint:    p.Hover,
		OuterSelectRing: p.Accent.Alpha(0.20),
		HandleBG:        p.Paper,
		HandleHoverBG:   p.Hover.Over(p.Paper),
		HandleBorder:    p.BtnBorder,
		HandleFG:        p.TextSecondary,
		HandleActiveBG:  p.AccentHover,
		HandleActiveFG:  s.Hex("#ffffff"),
		TintSlate:       s.Hex("#f1f3f6"),
		TintOcean:       s.Hex("#e8f0fe"),
		TintEmerald:     s.Hex("#e7f5ee"),
		TintAmber:       s.Hex("#fef6e4"),
		TintRose:        s.Hex("#fdeeed"),
		SwatchSlate:     s.Hex("#dfe4ec"),
		SwatchOcean:     s.Hex("#c9d8f3"),
		SwatchEmerald:   s.Hex("#bce6d1"),
		SwatchAmber:     s.Hex("#f6dc9c"),
		SwatchRose:      s.Hex("#f6c9c5"),
	}
}

// CodeBlockColors holds foreground and header pill colours for code blocks.
type CodeBlockColors struct {
	TextFG      s.Color
	PillFG      s.Color
	PillHoverFG s.Color
	PillBG      s.Color
	PillHoverBG s.Color
}

// CodeBlock returns the code block text and language/copy pill colours.
func (p Palette) CodeBlock() CodeBlockColors {
	if p.Dark {
		pillBG := s.Hex("#2a2a2a")
		if p.SkinRepaintsShell() {
			pillBG = p.Card
		}
		return CodeBlockColors{
			TextFG:      p.Text,
			PillFG:      p.TextSecondary,
			PillHoverFG: p.Text,
			PillBG:      pillBG,
			PillHoverBG: p.Selected,
		}
	}
	if skinActive() {
		return CodeBlockColors{
			TextFG:      p.Text,
			PillFG:      p.TextSecondary,
			PillHoverFG: p.Text,
			PillBG:      p.Card,
			PillHoverBG: p.Hover.Over(p.Card),
		}
	}
	return CodeBlockColors{
		TextFG:      s.Hex("#393a34"),
		PillFG:      p.MenuMuted,
		PillHoverFG: p.Text,
		PillBG:      s.Hex("#fcfcfb"),
		PillHoverBG: s.Hex("#f4f3f0"),
	}
}

// EditorColors holds editor-specific chrome and overlay colours.
type EditorColors struct {
	GripHoverBG      s.Color
	ResizeHandleBG   s.Color
	InlineAIDiffTint s.Color
	JumpRing         s.Color
	BgDotStandard    s.Color
	BgDotHigh        s.Color
	BgGridStandard   s.Color
	BgGridHigh       s.Color
}

// Editor returns editor-specific chrome and overlay colours.
func (p Palette) Editor() EditorColors {
	if p.Dark {
		diffTint := s.RGBA(43, 53, 72, 0.42)
		if skinActive() {
			diffTint = p.SelectionBG.Alpha(0.42)
		}
		resizeHandleBG := s.RGBA(34, 34, 34, 0.85)
		if p.SkinRepaintsShell() {
			resizeHandleBG = p.Card.Alpha(0.88)
		}
		return EditorColors{
			GripHoverBG:      p.CodeBlockBG,
			ResizeHandleBG:   resizeHandleBG,
			InlineAIDiffTint: diffTint,
			JumpRing:         p.Accent.Alpha(0.68),
			BgDotStandard:    p.Text.Alpha(0.16),
			BgDotHigh:        p.Text.Alpha(0.36),
			BgGridStandard:   p.Text.Alpha(0.08),
			BgGridHigh:       p.Text.Alpha(0.18),
		}
	}
	resizeHandleBG := s.RGBA(255, 255, 255, 0.85)
	if p.SkinRepaintsShell() {
		resizeHandleBG = p.Paper.Alpha(0.88)
	}
	return EditorColors{
		GripHoverBG:      p.CodeBlockBG,
		ResizeHandleBG:   resizeHandleBG,
		InlineAIDiffTint: p.Hover.Over(p.Paper).Alpha(0.72),
		JumpRing:         p.Accent.Alpha(0.58),
		BgDotStandard:    p.Text.Alpha(0.18),
		BgDotHigh:        p.Text.Alpha(0.38),
		BgGridStandard:   p.Text.Alpha(0.08),
		BgGridHigh:       p.Text.Alpha(0.18),
	}
}
