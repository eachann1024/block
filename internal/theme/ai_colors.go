package theme

import s "github.com/egoist/mygo/style"

// AISurfaceColors holds surface tokens for the AI chat panel, composer,
// model/agent switcher popovers, cards, and settings controls with strict
// monotonic luminance in both Ocean Light and Ocean Dark.
type AISurfaceColors struct {
	// RailBG is the recessed icon-rail surface inside floating model popovers.
	RailBG s.Color
	// ComposerBG, ComposerBorder, and ComposerFocusBorder style the chat composer input shell.
	ComposerBG          s.Color
	ComposerBorder      s.Color
	ComposerFocusBorder s.Color
	// MediaFrameBG sits behind attachment image thumbnails (and transparent PNGs).
	MediaFrameBG s.Color
	// CapsuleBG and CapsuleBorder style interactive capsules/chips inside
	// the composer or settings cards (resting elevated above ComposerBG/Card).
	CapsuleBG     s.Color
	CapsuleBorder s.Color
	// WellBG styles secondary cards/wells sitting on Paper (process, sources, plan bars).
	WellBG s.Color
	// UserBubbleBG styles the right-aligned user prompt bubble in the chat stream.
	UserBubbleBG s.Color
	// HoverBG and SelectedBG provide monotonic hover/active elevation on menus,
	// rails, capsules, and wells without inverting dark-mode brightness.
	HoverBG    s.Color
	SelectedBG s.Color
	// TintedSelectedBG pairs with a 1px SelectedBorder ring on active capsules and provider cards.
	TintedSelectedBG s.Color
}

// AISurface returns the AI surface colour set for p.
func (p Palette) AISurface() AISurfaceColors {
	if p.SkinRepaintsShell() {
		return AISurfaceColors{
			RailBG:              p.Shell,
			ComposerBG:          p.Card,
			ComposerBorder:      p.BtnBorder,
			ComposerFocusBorder: p.Text.Alpha(0.28),
			MediaFrameBG:        p.CodeBG,
			CapsuleBG:           p.CodeBG,
			CapsuleBorder:       p.BtnBorder,
			WellBG:              p.Card,
			UserBubbleBG:        p.Selected,
			HoverBG:             p.Hover,
			SelectedBG:          p.Selected,
			TintedSelectedBG:    p.SelectionBG,
		}
	}
	if p.Dark {
		userBubble, selected, tintedSelected := s.Hex("#262b36"), s.Hex("#363940"), s.Hex("#233148")
		if skinActive() {
			userBubble, selected, tintedSelected = s.Hex("#2b2b2b"), s.Hex("#3a3a3a"), p.SelectionBG
		}
		return AISurfaceColors{
			RailBG:              s.Hex("#1a1a1a"),
			ComposerBG:          s.Hex("#222222"),
			ComposerBorder:      s.Hex("#3b3b3b"),
			ComposerFocusBorder: p.Text.Alpha(0.28),
			MediaFrameBG:        s.Hex("#1e1e1e"),
			CapsuleBG:           s.Hex("#2a2a2a"),
			CapsuleBorder:       s.Hex("#424242"),
			WellBG:              s.Hex("#222222"),
			UserBubbleBG:        userBubble,
			HoverBG:             s.Hex("#313131"),
			SelectedBG:          selected,
			TintedSelectedBG:    tintedSelected,
		}
	}
	return AISurfaceColors{
		RailBG:              s.Hex("#f6f6f7"),
		ComposerBG:          p.Paper,
		ComposerBorder:      s.Hex("#e8e8e6"),
		ComposerFocusBorder: p.Text.Alpha(0.28),
		MediaFrameBG:        p.CodeBG,
		CapsuleBG:           p.Paper,
		CapsuleBorder:       p.BtnBorder,
		WellBG:              s.Hex("#f6f6f6"),
		UserBubbleBG:        p.Hover,
		HoverBG:             p.Hover,
		SelectedBG:          p.Selected,
		TintedSelectedBG:    p.Selected,
	}
}
