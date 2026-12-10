package theme

import s "github.com/egoist/mygo/style"

// ShellChromeColors holds the T3-inspired floating-card shell tokens:
// quiet window ground, elevated paper card + contour, translucent chrome hover
// over the brand landscape, sidebar search field, and notebook monogram badge.
type ShellChromeColors struct {
	Ground           s.Color
	Card             s.Color
	CardBorder       s.Color
	PathBarBorder    s.Color // subtle bottom hairline of the external-file breadcrumb bar
	TabBorder        s.Color // hairline ring of the active titlebar tab
	Hover            s.Color
	FieldBG          s.Color
	FieldBorder      s.Color
	FieldBorderHover s.Color
	KbdBG            s.Color
	BadgeFG          s.Color
}

// ShellChrome returns the window shell and floating-card token set for p.
func (p Palette) ShellChrome() ShellChromeColors {
	// A plugin theme skin repaints the shell from its own palette so the window
	// ground, sidebar, and titlebar follow the skin instead of fixed greys.
	if p.SkinRepaintsShell() {
		cardBorder := p.Hairline
		pathBorder := p.Hairline
		if p.Dark {
			cardBorder = p.BtnBorder
			pathBorder = p.SidebarBorder
		}
		return ShellChromeColors{
			Ground:           p.Shell,
			Card:             p.Paper,
			CardBorder:       cardBorder,
			PathBarBorder:    pathBorder,
			TabBorder:        p.SelectedBorder,
			Hover:            p.Hover,
			FieldBG:          p.Card,
			FieldBorder:      p.BtnBorder,
			FieldBorderHover: p.SelectedBorder,
			KbdBG:            p.Card,
			BadgeFG:          p.Accent,
		}
	}
	if p.Dark {
		badgeFG := s.Hex("#b9cdf5")
		if skinActive() {
			badgeFG = p.Accent
		}
		return ShellChromeColors{
			Ground:           s.Hex("#222222"),
			Card:             s.Hex("#181818"),
			CardBorder:       p.Hairline,
			PathBarBorder:    s.RGBA(0xff, 0xff, 0xff, 0.09),
			TabBorder:        s.RGBA(0xff, 0xff, 0xff, 0.10),
			Hover:            p.Hover,
			FieldBG:          s.Hex("#292929"),
			FieldBorder:      s.Hex("#3f3f3f"),
			FieldBorderHover: s.Hex("#545454"),
			KbdBG:            s.Hex("#303030"),
			BadgeFG:          badgeFG,
		}
	}
	return ShellChromeColors{
		Ground:           s.Hex("#f1f1f1"),
		Card:             s.Hex("#ffffff"),
		CardBorder:       p.Hairline,
		PathBarBorder:    s.RGBA(0, 0, 0, 0.05),
		TabBorder:        s.RGBA(0, 0, 0, 0.06),
		Hover:            p.Hover,
		FieldBG:          s.Hex("#ffffff"),
		FieldBorder:      s.Hex("#e1e4e9"),
		FieldBorderHover: s.Hex("#d0d0d0"),
		KbdBG:            s.Hex("#f3f4f6"),
		BadgeFG:          s.Hex("#2f4f8f"),
	}
}

// SidebarDropColors holds Ocean Paper tokens for the external-folder drag-over
// cue layered over the sidebar while dragging folders from the OS file manager.
type SidebarDropColors struct {
	ScrimBG     s.Color
	SurfaceBG   s.Color
	Border      s.Color
	BadgeBG     s.Color
	BadgeBorder s.Color
	Text        s.Color
}

// SidebarDrop returns the sidebar external-drop overlay palette for p.
func (p Palette) SidebarDrop() SidebarDropColors {
	if p.Dark {
		return SidebarDropColors{
			ScrimBG:     p.Sidebar.Mix(p.Accent, 0.12).Alpha(0.90),
			SurfaceBG:   p.Sidebar.Mix(p.Accent, 0.16).Alpha(0.92),
			Border:      p.Accent.Alpha(0.72),
			BadgeBG:     p.Accent.Alpha(0.18),
			BadgeBorder: p.Accent.Alpha(0.32),
			Text:        p.SelectionFG,
		}
	}
	return SidebarDropColors{
		ScrimBG:     p.Sidebar.Mix(p.SelectionBG, 0.28).Alpha(0.90),
		SurfaceBG:   p.Paper.Mix(p.SelectionBG, 0.35).Alpha(0.92),
		Border:      p.Accent.Alpha(0.65),
		BadgeBG:     p.SelectionBG.Alpha(0.85),
		BadgeBorder: p.Accent.Alpha(0.28),
		Text:        p.SelectionFG,
	}
}

// StoreCardColors holds surface, icon badge, footer, and chip colours for App Store
// tinted paper cards (Scheme A: recessed tile lifting to crisp paper on hover).
type StoreCardColors struct {
	BG                 s.Color
	Border             s.Color
	HoverBG            s.Color
	HoverBorder        s.Color
	IconBG             s.Color
	IconBorder         s.Color
	OfficialIconBG     s.Color
	OfficialIconBorder s.Color
	Divider            s.Color
	CategoryBG         s.Color
	ExtBG              s.Color
	ExtBorder          s.Color
}

// StoreCard returns the tinted App Store card token set for p.
func (p Palette) StoreCard() StoreCardColors {
	if p.SkinRepaintsShell() {
		return StoreCardColors{
			BG:                 p.Card,
			Border:             p.Hairline,
			HoverBG:            p.Hover.Over(p.Card),
			HoverBorder:        p.BtnBorder,
			IconBG:             p.Paper,
			IconBorder:         p.Hairline,
			OfficialIconBG:     p.SelectionBG.Alpha(0.32).Over(p.Card),
			OfficialIconBorder: p.SelectedBorder,
			Divider:            p.Hairline,
			CategoryBG:         p.Hover.Over(p.Card),
			ExtBG:              p.Card,
			ExtBorder:          p.BtnBorder,
		}
	}
	if p.Dark {
		officialBG, officialBorder := s.Hex("#1e2a3f"), s.Hex("#2f4569")
		if skinActive() {
			officialBG, officialBorder = p.SelectionBG.Alpha(0.55).Over(p.Paper), p.SelectionBG
		}
		return StoreCardColors{
			BG:                 s.Hex("#1e1e1e"),
			Border:             s.Hex("#313131"),
			HoverBG:            s.Hex("#242424"),
			HoverBorder:        s.Hex("#484848"),
			IconBG:             s.Hex("#181818"),
			IconBorder:         s.Hex("#323232"),
			OfficialIconBG:     officialBG,
			OfficialIconBorder: officialBorder,
			Divider:            s.Hex("#2e2e2e"),
			CategoryBG:         s.Hex("#2a2a2a"),
			ExtBG:              s.Hex("#272727"),
			ExtBorder:          s.Hex("#393939"),
		}
	}
	return StoreCardColors{
		BG:                 s.Hex("#f8f8f7"),
		Border:             s.Hex("#e6e6e3"),
		HoverBG:            s.Hex("#ffffff"),
		HoverBorder:        s.Hex("#cfd3da"),
		IconBG:             s.Hex("#ffffff"),
		IconBorder:         s.Hex("#e4e5e2"),
		OfficialIconBG:     s.Hex("#eef3fc"),
		OfficialIconBorder: s.Hex("#d3e0f6"),
		Divider:            s.Hex("#eaeae7"),
		CategoryBG:         s.Hex("#ecece9"),
		ExtBG:              s.Hex("#ffffff"),
		ExtBorder:          s.Hex("#e2e4e8"),
	}
}

// StoreHeroTone identifies one curated App Store featured showcase backdrop.
type StoreHeroTone string

const (
	StoreHeroToneOcean  StoreHeroTone = "ocean"
	StoreHeroToneAmber  StoreHeroTone = "amber"
	StoreHeroToneViolet StoreHeroTone = "violet"
)

// StoreHeroColors holds the atmospheric backdrop gradient, ambient blooms,
// border, and action button colours for one App Store featured showcase slide.
type StoreHeroColors struct {
	BGStart           s.Color
	BGMid             s.Color
	BGEnd             s.Color
	GlowPrimary       s.Color
	GlowSecondary     s.Color
	Border            s.Color
	HoverBorder       s.Color
	AccentBG          s.Color
	AccentHoverBG     s.Color
	AccentPressedBG   s.Color
	AccentFG          s.Color
	SurfaceBtnBG      s.Color
	SurfaceBtnHoverBG s.Color
	SurfaceBtnBorder  s.Color
}

// StoreHero returns the themed atmospheric showcase palette for tone.
func (p Palette) StoreHero(tone StoreHeroTone) StoreHeroColors {
	switch tone {
	case StoreHeroToneAmber:
		if p.Dark {
			return StoreHeroColors{
				BGStart:           s.Hex("#162527"),
				BGMid:             s.Hex("#132022"),
				BGEnd:             s.Hex("#182a2c"),
				GlowPrimary:       s.RGBA(62, 208, 174, 0.18),
				GlowSecondary:     s.RGBA(64, 160, 210, 0.10),
				Border:            s.RGBA(86, 208, 182, 0.22),
				HoverBorder:       s.RGBA(86, 208, 182, 0.42),
				AccentBG:          s.Hex("#229e8c"),
				AccentHoverBG:     s.Hex("#2ab29e"),
				AccentPressedBG:   s.Hex("#1c8f7d"),
				AccentFG:          s.Hex("#111416"),
				SurfaceBtnBG:      s.RGBA(255, 255, 255, 0.08),
				SurfaceBtnHoverBG: s.RGBA(255, 255, 255, 0.14),
				SurfaceBtnBorder:  s.RGBA(255, 255, 255, 0.14),
			}
		}
		res := StoreHeroColors{
			BGStart:           s.Hex("#f7fdfb"),
			BGMid:             s.Hex("#ebf8f4"),
			BGEnd:             s.Hex("#ddf2ec"),
			GlowPrimary:       s.RGBA(42, 186, 156, 0.16),
			GlowSecondary:     s.RGBA(56, 158, 196, 0.10),
			Border:            s.RGBA(42, 158, 138, 0.26),
			HoverBorder:       s.RGBA(32, 142, 124, 0.46),
			AccentBG:          s.Hex("#197d70"),
			AccentHoverBG:     s.Hex("#147568"),
			AccentPressedBG:   s.Hex("#106358"),
			AccentFG:          s.Hex("#ffffff"),
			SurfaceBtnBG:      s.RGBA(255, 255, 255, 0.78),
			SurfaceBtnHoverBG: s.RGBA(255, 255, 255, 0.96),
			SurfaceBtnBorder:  s.RGBA(120, 184, 172, 0.36),
		}
		if p.SkinRepaintsShell() {
			res.SurfaceBtnBG = p.Paper.Alpha(0.82)
			res.SurfaceBtnHoverBG = p.Paper.Alpha(0.96)
		}
		return res
	case StoreHeroToneViolet:
		if p.Dark {
			return StoreHeroColors{
				BGStart:           s.Hex("#1d2028"),
				BGMid:             s.Hex("#181b22"),
				BGEnd:             s.Hex("#20242e"),
				GlowPrimary:       s.RGBA(76, 210, 156, 0.15),
				GlowSecondary:     s.RGBA(240, 184, 92, 0.10),
				Border:            s.RGBA(132, 146, 174, 0.24),
				HoverBorder:       s.RGBA(132, 146, 174, 0.42),
				AccentBG:          s.Hex("#2da476"),
				AccentHoverBG:     s.Hex("#36b886"),
				AccentPressedBG:   s.Hex("#248e65"),
				AccentFG:          s.Hex("#111416"),
				SurfaceBtnBG:      s.RGBA(255, 255, 255, 0.08),
				SurfaceBtnHoverBG: s.RGBA(255, 255, 255, 0.14),
				SurfaceBtnBorder:  s.RGBA(255, 255, 255, 0.14),
			}
		}
		res := StoreHeroColors{
			BGStart:           s.Hex("#f9fafc"),
			BGMid:             s.Hex("#f1f4f8"),
			BGEnd:             s.Hex("#e7ecf3"),
			GlowPrimary:       s.RGBA(62, 192, 138, 0.14),
			GlowSecondary:     s.RGBA(238, 184, 88, 0.11),
			Border:            s.RGBA(136, 150, 174, 0.28),
			HoverBorder:       s.RGBA(108, 126, 154, 0.46),
			AccentBG:          s.Hex("#21865d"),
			AccentHoverBG:     s.Hex("#1c7d57"),
			AccentPressedBG:   s.Hex("#166b49"),
			AccentFG:          s.Hex("#ffffff"),
			SurfaceBtnBG:      s.RGBA(255, 255, 255, 0.80),
			SurfaceBtnHoverBG: s.RGBA(255, 255, 255, 0.96),
			SurfaceBtnBorder:  s.RGBA(158, 170, 192, 0.36),
		}
		if p.SkinRepaintsShell() {
			res.SurfaceBtnBG = p.Paper.Alpha(0.82)
			res.SurfaceBtnHoverBG = p.Paper.Alpha(0.96)
		}
		return res
	default: // StoreHeroToneOcean
		if p.Dark {
			return StoreHeroColors{
				BGStart:           s.Hex("#231f2c"),
				BGMid:             s.Hex("#1e1b26"),
				BGEnd:             s.Hex("#271f28"),
				GlowPrimary:       s.RGBA(240, 124, 104, 0.18),
				GlowSecondary:     s.RGBA(56, 198, 150, 0.11),
				Border:            s.RGBA(240, 148, 126, 0.22),
				HoverBorder:       s.RGBA(240, 148, 126, 0.42),
				AccentBG:          s.Hex("#e06558"),
				AccentHoverBG:     s.Hex("#eb7467"),
				AccentPressedBG:   s.Hex("#ce5c4f"),
				AccentFG:          s.Hex("#111416"),
				SurfaceBtnBG:      s.RGBA(255, 255, 255, 0.08),
				SurfaceBtnHoverBG: s.RGBA(255, 255, 255, 0.14),
				SurfaceBtnBorder:  s.RGBA(255, 255, 255, 0.14),
			}
		}
		res := StoreHeroColors{
			BGStart:           s.Hex("#fffdf9"),
			BGMid:             s.Hex("#fdf5eb"),
			BGEnd:             s.Hex("#f7e8dc"),
			GlowPrimary:       s.RGBA(238, 126, 102, 0.16),
			GlowSecondary:     s.RGBA(42, 163, 119, 0.10),
			Border:            s.RGBA(217, 134, 108, 0.28),
			HoverBorder:       s.RGBA(217, 110, 88, 0.48),
			AccentBG:          s.Hex("#cb473d"),
			AccentHoverBG:     s.Hex("#c8453b"),
			AccentPressedBG:   s.Hex("#b23a31"),
			AccentFG:          s.Hex("#ffffff"),
			SurfaceBtnBG:      s.RGBA(255, 255, 255, 0.78),
			SurfaceBtnHoverBG: s.RGBA(255, 255, 255, 0.96),
			SurfaceBtnBorder:  s.RGBA(205, 162, 142, 0.36),
		}
		if p.SkinRepaintsShell() {
			res.SurfaceBtnBG = p.Paper.Alpha(0.82)
			res.SurfaceBtnHoverBG = p.Paper.Alpha(0.96)
		}
		return res
	}
}

// DotPagerColors holds recessed-track tactile bead and companion header dot colours.
type DotPagerColors struct {
	TrackBG          s.Color
	TrackBorder      s.Color
	Idle             s.Color
	Hover            s.Color
	Core             s.Color
	CloseHoverBorder s.Color
}

// DotPager returns the DotPager colour set for p.
func (p Palette) DotPager() DotPagerColors {
	if p.SkinRepaintsShell() {
		trackBG := p.Shell
		if p.Dark {
			trackBG = p.Card
		}
		return DotPagerColors{
			TrackBG:          trackBG,
			TrackBorder:      p.Hairline,
			Idle:             p.TextSecondary.Alpha(0.45),
			Hover:            p.TextSecondary,
			Core:             p.Paper,
			CloseHoverBorder: p.Danger.Alpha(0.55),
		}
	}
	if p.Dark {
		return DotPagerColors{
			TrackBG:          s.Hex("#24272f"),
			TrackBorder:      s.Hex("#333844"),
			Idle:             s.Hex("#4d5565"),
			Hover:            s.Hex("#8d97ab"),
			Core:             s.Hex("#eef4ff"),
			CloseHoverBorder: s.Hex("#6e3232"),
		}
	}
	return DotPagerColors{
		TrackBG:          s.Hex("#f1f3f7"),
		TrackBorder:      s.Hex("#e2e6ee"),
		Idle:             s.Hex("#bcc4d2"),
		Hover:            s.Hex("#7b869a"),
		Core:             s.Hex("#eef4ff"),
		CloseHoverBorder: s.Hex("#f3c7c7"),
	}
}

// QuickNoteColors holds tokens for the Quick Note Swiss-ruler header, monochrome icons, and floating notice pill.
type QuickNoteColors struct {
	RenameText        s.Color
	RenameInputBG     s.Color
	SlotActiveFG      s.Color
	SlotOccupiedFG    s.Color
	SlotOccupiedDot   s.Color
	SlotEmptyFG       s.Color
	SlotHoverBG       s.Color
	ActionIconFG      s.Color
	ActionIconHoverBG s.Color
	ActionIconHoverFG s.Color
	SaveSuccessFG     s.Color
	NoticeBG          s.Color
	NoticeText        s.Color
	NoticeBorder      s.Color
	NoticeDot         s.Color
}

// QuickNote returns the Quick Note colour set for p.
func (p Palette) QuickNote() QuickNoteColors {
	if p.SkinRepaintsShell() {
		return QuickNoteColors{
			RenameText:        p.TextSecondary,
			RenameInputBG:     p.Card,
			SlotActiveFG:      p.Accent,
			SlotOccupiedFG:    p.Text,
			SlotOccupiedDot:   p.Text.Alpha(0.30),
			SlotEmptyFG:       p.TextSecondary.Alpha(0.45),
			SlotHoverBG:       p.Hover,
			ActionIconFG:      p.TextSecondary,
			ActionIconHoverBG: p.Hover,
			ActionIconHoverFG: p.Text,
			SaveSuccessFG:     p.Success,
			NoticeBG:          p.Card.Alpha(0.95),
			NoticeText:        p.TextSecondary,
			NoticeBorder:      p.Hairline,
			NoticeDot:         p.Success,
		}
	}
	if p.Dark {
		return QuickNoteColors{
			RenameText:        s.Hex("#8e8d87"),
			RenameInputBG:     s.Hex("#242423"),
			SlotActiveFG:      p.Accent,
			SlotOccupiedFG:    s.Hex("#c8c8c4"),
			SlotOccupiedDot:   s.RGBA(0xff, 0xff, 0xff, 0.30),
			SlotEmptyFG:       s.Hex("#4e4e4a"),
			SlotHoverBG:       s.RGBA(0xff, 0xff, 0xff, 0.06),
			ActionIconFG:      s.Hex("#7d7c77"),
			ActionIconHoverBG: s.RGBA(0xff, 0xff, 0xff, 0.08),
			ActionIconHoverFG: p.Text,
			SaveSuccessFG:     s.Hex("#3d9970"),
			NoticeBG:          s.RGBA(0x24, 0x24, 0x23, 0.95),
			NoticeText:        s.Hex("#d6d6d2"),
			NoticeBorder:      s.RGBA(0xff, 0xff, 0xff, 0.12),
			NoticeDot:         s.Hex("#3d9970"),
		}
	}
	return QuickNoteColors{
		RenameText:        s.Hex("#7e7d78"),
		RenameInputBG:     p.Paper,
		SlotActiveFG:      p.Accent,
		SlotOccupiedFG:    s.Hex("#2d2d2a"),
		SlotOccupiedDot:   s.RGBA(17, 17, 16, 0.30),
		SlotEmptyFG:       s.Hex("#c2c1bc"),
		SlotHoverBG:       s.RGBA(17, 17, 16, 0.05),
		ActionIconFG:      s.Hex("#868580"),
		ActionIconHoverBG: s.RGBA(17, 17, 16, 0.06),
		ActionIconHoverFG: p.Text,
		SaveSuccessFG:     s.Hex("#3d9970"),
		NoticeBG:          s.RGBA(0xff, 0xff, 0xff, 0.95),
		NoticeText:        s.Hex("#3d3d3a"),
		NoticeBorder:      s.RGBA(17, 17, 16, 0.10),
		NoticeDot:         s.Hex("#3d9970"),
	}
}

// KeycapColors holds surface colours for Keycap chips.
type KeycapColors struct {
	BG s.Color
}

// Keycap returns the Keycap colour set for p.
func (p Palette) Keycap() KeycapColors {
	if p.SkinRepaintsShell() {
		bg := p.CodeBG
		if bg == p.Paper {
			bg = p.Paper.Mix(p.Text, 0.05)
		}
		return KeycapColors{BG: bg}
	}
	if p.Dark {
		return KeycapColors{BG: s.Hex("#292b2f")}
	}
	return KeycapColors{BG: s.Hex("#f4f4f2")}
}

// ExportColors holds export preview stage and swatch chip colours.
type ExportColors struct {
	StageBG    s.Color
	ChipBorder s.Color
}

// Export returns the Export modal colour set for p.
func (p Palette) Export() ExportColors {
	if p.SkinRepaintsShell() {
		return ExportColors{
			StageBG:    p.Shell,
			ChipBorder: p.BtnBorder,
		}
	}
	if p.Dark {
		return ExportColors{
			StageBG:    s.Hex("#121316"),
			ChipBorder: s.Hex("#3a3a3a"),
		}
	}
	return ExportColors{
		StageBG:    s.Hex("#e8eaee"),
		ChipBorder: s.Hex("#d8d2c5"),
	}
}

// AIColors holds AI panel informational banner colours.
type AIColors struct {
	InfoBannerBG     s.Color
	InfoBannerBorder s.Color
	InfoBannerFG     s.Color
}

// AI returns the AI panel colour set for p.
func (p Palette) AI() AIColors {
	if p.Dark {
		if skinActive() {
			return AIColors{
				InfoBannerBG:     p.SelectionBG.Alpha(0.55).Over(p.Paper),
				InfoBannerBorder: p.SelectionBG,
				InfoBannerFG:     p.AccentHover,
			}
		}
		return AIColors{
			InfoBannerBG:     s.Hex("#1f2b40"),
			InfoBannerBorder: s.Hex("#31456a"),
			InfoBannerFG:     s.Hex("#9dbcf5"),
		}
	}
	if skinActive() {
		return AIColors{
			InfoBannerBG:     p.SelectionBG.Alpha(0.45).Over(p.Paper),
			InfoBannerBorder: p.SelectedBorder,
			InfoBannerFG:     p.Accent,
		}
	}
	return AIColors{
		InfoBannerBG:     s.Hex("#eef4ff"),
		InfoBannerBorder: s.Hex("#c9d8f3"),
		InfoBannerFG:     s.Hex("#345498"),
	}
}

// PerfCategoryColor returns the chart series colour for a disk-usage category ID.
func (p Palette) PerfCategoryColor(id string) s.Color {
	return p.PerfTileColors(id).Dot
}

// PerfTileColors defines the low-saturation pastel palette for one storage Bento tile
// and its synchronized breakdown strip (matching D1-PastelMist).
type PerfTileColors struct {
	BG        s.Color
	HotBG     s.Color
	Border    s.Color
	HotBorder s.Color
	BarBG     s.Color
	Dot       s.Color
	TitleText s.Color
	SubText   s.Color
}

// PerfTileColors returns the category-specific low-saturation pastel colour set.
func (p Palette) PerfTileColors(id string) PerfTileColors {
	if p.Dark {
		switch id {
		case "assets":
			return PerfTileColors{
				BG: s.Hex("#1f3029"), HotBG: s.Hex("#284036"),
				Border: s.Hex("#2d433a"), HotBorder: s.Hex("#5da685"),
				BarBG: s.Hex("#23342d"), Dot: s.Hex("#5da685"),
				TitleText: s.Hex("#dceee5"), SubText: s.Hex("#99bba9"),
			}
		case "config":
			return PerfTileColors{
				BG: s.Hex("#202a3c"), HotBG: s.Hex("#293954"),
				Border: s.Hex("#2e3e5c"), HotBorder: s.Hex("#779de8"),
				BarBG: s.Hex("#232f44"), Dot: s.Hex("#779de8"),
				TitleText: s.Hex("#e0e9fa"), SubText: s.Hex("#9bb0d4"),
			}
		case "notes":
			return PerfTileColors{
				BG: s.Hex("#27263a"), HotBG: s.Hex("#33314f"),
				Border: s.Hex("#3b3959"), HotBorder: s.Hex("#8e87d4"),
				BarBG: s.Hex("#2b2a40"), Dot: s.Hex("#8e87d4"),
				TitleText: s.Hex("#e5e3f8"), SubText: s.Hex("#aba7cf"),
			}
		case "history":
			return PerfTileColors{
				BG: s.Hex("#2f2438"), HotBG: s.Hex("#3f2f4d"),
				Border: s.Hex("#4a3757"), HotBorder: s.Hex("#b585cf"),
				BarBG: s.Hex("#33273d"), Dot: s.Hex("#b585cf"),
				TitleText: s.Hex("#efe0f6"), SubText: s.Hex("#be9fcc"),
			}
		case "recovery":
			return PerfTileColors{
				BG: s.Hex("#1f2f33"), HotBG: s.Hex("#284046"),
				Border: s.Hex("#2f474d"), HotBorder: s.Hex("#6db0bd"),
				BarBG: s.Hex("#223337"), Dot: s.Hex("#6db0bd"),
				TitleText: s.Hex("#dcf0f4"), SubText: s.Hex("#99bec4"),
			}
		case "logs":
			return PerfTileColors{
				BG: s.Hex("#352424"), HotBG: s.Hex("#472f2f"),
				Border: s.Hex("#543838"), HotBorder: s.Hex("#d98480"),
				BarBG: s.Hex("#3b2727"), Dot: s.Hex("#d98480"),
				TitleText: s.Hex("#f6e0df"), SubText: s.Hex("#cca09e"),
			}
		case "ai_sessions":
			return PerfTileColors{
				BG: s.Hex("#352b1f"), HotBG: s.Hex("#463827"),
				Border: s.Hex("#52422d"), HotBorder: s.Hex("#d9a45b"),
				BarBG: s.Hex("#392e21"), Dot: s.Hex("#d9a45b"),
				TitleText: s.Hex("#f6e9d6"), SubText: s.Hex("#ccb391"),
			}
		default:
			return PerfTileColors{
				BG: p.Sidebar, HotBG: p.Selected,
				Border: p.Hairline, HotBorder: p.Accent,
				BarBG: p.Hover, Dot: p.Accent,
				TitleText: p.Text, SubText: p.TextSecondary,
			}
		}
	}

	switch id {
	case "assets":
		return PerfTileColors{
			BG: s.Hex("#edf5f1"), HotBG: s.Hex("#dbede3"),
			Border: s.Hex("#cfe2d7"), HotBorder: s.Hex("#5da685"),
			BarBG: s.Hex("#e2f1e9"), Dot: s.Hex("#5da685"),
			TitleText: s.Hex("#1f332a"), SubText: s.Hex("#436154"),
		}
	case "config":
		return PerfTileColors{
			BG: s.Hex("#edf2fa"), HotBG: s.Hex("#dae6f8"),
			Border: s.Hex("#cddcf2"), HotBorder: s.Hex("#547dd0"),
			BarBG: s.Hex("#e3ecfa"), Dot: s.Hex("#547dd0"),
			TitleText: s.Hex("#202d45"), SubText: s.Hex("#45597d"),
		}
	case "notes":
		return PerfTileColors{
			BG: s.Hex("#f1f0fa"), HotBG: s.Hex("#e1def7"),
			Border: s.Hex("#d8d5f0"), HotBorder: s.Hex("#7068ba"),
			BarBG: s.Hex("#e9e7f8"), Dot: s.Hex("#7068ba"),
			TitleText: s.Hex("#2b2847"), SubText: s.Hex("#54507a"),
		}
	case "history":
		return PerfTileColors{
			BG: s.Hex("#f6eff9"), HotBG: s.Hex("#eadbf3"),
			Border: s.Hex("#e0cce9"), HotBorder: s.Hex("#9c6ab5"),
			BarBG: s.Hex("#efe4f5"), Dot: s.Hex("#9c6ab5"),
			TitleText: s.Hex("#3a2444"), SubText: s.Hex("#684b76"),
		}
	case "recovery":
		return PerfTileColors{
			BG: s.Hex("#edf5f6"), HotBG: s.Hex("#daecef"),
			Border: s.Hex("#cce1e5"), HotBorder: s.Hex("#5596a3"),
			BarBG: s.Hex("#e2f0f2"), Dot: s.Hex("#5596a3"),
			TitleText: s.Hex("#1f3539"), SubText: s.Hex("#466368"),
		}
	case "logs":
		return PerfTileColors{
			BG: s.Hex("#fbf0ef"), HotBG: s.Hex("#f6dedc"),
			Border: s.Hex("#ecd0cd"), HotBorder: s.Hex("#c8706c"),
			BarBG: s.Hex("#f7e5e3"), Dot: s.Hex("#c8706c"),
			TitleText: s.Hex("#442424"), SubText: s.Hex("#744949"),
		}
	case "ai_sessions":
		return PerfTileColors{
			BG: s.Hex("#fbf4eb"), HotBG: s.Hex("#f4e4cd"),
			Border: s.Hex("#ebd7ba"), HotBorder: s.Hex("#c68e47"),
			BarBG: s.Hex("#f6ebd9"), Dot: s.Hex("#c68e47"),
			TitleText: s.Hex("#42301b"), SubText: s.Hex("#72593b"),
		}
	default:
		return PerfTileColors{
			BG: p.Sidebar, HotBG: p.Selected,
			Border: p.Hairline, HotBorder: p.Accent,
			BarBG: p.Hover, Dot: p.Accent,
			TitleText: p.Text, SubText: p.TextSecondary,
		}
	}
}
