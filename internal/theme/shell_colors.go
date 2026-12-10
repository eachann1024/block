package theme

import "github.com/egoist/mygo/ui"

// ShellChromeColors holds the T3-inspired floating-card shell tokens:
// quiet window ground, elevated paper card + contour, translucent chrome hover
// over the brand landscape, sidebar search field, and notebook monogram badge.
type ShellChromeColors struct {
	Ground           ui.Color
	Card             ui.Color
	CardBorder       ui.Color
	PathBarBorder    ui.Color // subtle bottom hairline of the external-file breadcrumb bar
	TabBorder        ui.Color // hairline ring of the active titlebar tab
	Hover            ui.Color
	FieldBG          ui.Color
	FieldBorder      ui.Color
	FieldBorderHover ui.Color
	KbdBG            ui.Color
	BadgeFG          ui.Color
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
		badgeFG := ui.Hex("#b9cdf5")
		if skinActive() {
			badgeFG = p.Accent
		}
		return ShellChromeColors{
			Ground:           ui.Hex("#222222"),
			Card:             ui.Hex("#181818"),
			CardBorder:       p.Hairline,
			PathBarBorder:    ui.RGBA(0xff, 0xff, 0xff, 0.09),
			TabBorder:        ui.RGBA(0xff, 0xff, 0xff, 0.10),
			Hover:            p.Hover,
			FieldBG:          ui.Hex("#292929"),
			FieldBorder:      ui.Hex("#3f3f3f"),
			FieldBorderHover: ui.Hex("#545454"),
			KbdBG:            ui.Hex("#303030"),
			BadgeFG:          badgeFG,
		}
	}
	return ShellChromeColors{
		Ground:           ui.Hex("#f1f1f1"),
		Card:             ui.Hex("#ffffff"),
		CardBorder:       p.Hairline,
		PathBarBorder:    ui.RGBA(0, 0, 0, 0.05),
		TabBorder:        ui.RGBA(0, 0, 0, 0.06),
		Hover:            p.Hover,
		FieldBG:          ui.Hex("#ffffff"),
		FieldBorder:      ui.Hex("#e1e4e9"),
		FieldBorderHover: ui.Hex("#d0d0d0"),
		KbdBG:            ui.Hex("#f3f4f6"),
		BadgeFG:          ui.Hex("#2f4f8f"),
	}
}

// SidebarDropColors holds Ocean Paper tokens for the external-folder drag-over
// cue layered over the sidebar while dragging folders from the OS file manager.
type SidebarDropColors struct {
	ScrimBG     ui.Color
	SurfaceBG   ui.Color
	Border      ui.Color
	BadgeBG     ui.Color
	BadgeBorder ui.Color
	Text        ui.Color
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
	BG                 ui.Color
	Border             ui.Color
	HoverBG            ui.Color
	HoverBorder        ui.Color
	IconBG             ui.Color
	IconBorder         ui.Color
	OfficialIconBG     ui.Color
	OfficialIconBorder ui.Color
	Divider            ui.Color
	CategoryBG         ui.Color
	ExtBG              ui.Color
	ExtBorder          ui.Color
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
		officialBG, officialBorder := ui.Hex("#1e2a3f"), ui.Hex("#2f4569")
		if skinActive() {
			officialBG, officialBorder = p.SelectionBG.Alpha(0.55).Over(p.Paper), p.SelectionBG
		}
		return StoreCardColors{
			BG:                 ui.Hex("#1e1e1e"),
			Border:             ui.Hex("#313131"),
			HoverBG:            ui.Hex("#242424"),
			HoverBorder:        ui.Hex("#484848"),
			IconBG:             ui.Hex("#181818"),
			IconBorder:         ui.Hex("#323232"),
			OfficialIconBG:     officialBG,
			OfficialIconBorder: officialBorder,
			Divider:            ui.Hex("#2e2e2e"),
			CategoryBG:         ui.Hex("#2a2a2a"),
			ExtBG:              ui.Hex("#272727"),
			ExtBorder:          ui.Hex("#393939"),
		}
	}
	return StoreCardColors{
		BG:                 ui.Hex("#f8f8f7"),
		Border:             ui.Hex("#e6e6e3"),
		HoverBG:            ui.Hex("#ffffff"),
		HoverBorder:        ui.Hex("#cfd3da"),
		IconBG:             ui.Hex("#ffffff"),
		IconBorder:         ui.Hex("#e4e5e2"),
		OfficialIconBG:     ui.Hex("#eef3fc"),
		OfficialIconBorder: ui.Hex("#d3e0f6"),
		Divider:            ui.Hex("#eaeae7"),
		CategoryBG:         ui.Hex("#ecece9"),
		ExtBG:              ui.Hex("#ffffff"),
		ExtBorder:          ui.Hex("#e2e4e8"),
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
	BGStart           ui.Color
	BGMid             ui.Color
	BGEnd             ui.Color
	GlowPrimary       ui.Color
	GlowSecondary     ui.Color
	Border            ui.Color
	HoverBorder       ui.Color
	AccentBG          ui.Color
	AccentHoverBG     ui.Color
	AccentPressedBG   ui.Color
	AccentFG          ui.Color
	SurfaceBtnBG      ui.Color
	SurfaceBtnHoverBG ui.Color
	SurfaceBtnBorder  ui.Color
}

// StoreHero returns the themed atmospheric showcase palette for tone.
func (p Palette) StoreHero(tone StoreHeroTone) StoreHeroColors {
	switch tone {
	case StoreHeroToneAmber:
		if p.Dark {
			return StoreHeroColors{
				BGStart:           ui.Hex("#162527"),
				BGMid:             ui.Hex("#132022"),
				BGEnd:             ui.Hex("#182a2c"),
				GlowPrimary:       ui.RGBA(62, 208, 174, 0.18),
				GlowSecondary:     ui.RGBA(64, 160, 210, 0.10),
				Border:            ui.RGBA(86, 208, 182, 0.22),
				HoverBorder:       ui.RGBA(86, 208, 182, 0.42),
				AccentBG:          ui.Hex("#229e8c"),
				AccentHoverBG:     ui.Hex("#2ab29e"),
				AccentPressedBG:   ui.Hex("#1c8f7d"),
				AccentFG:          ui.Hex("#111416"),
				SurfaceBtnBG:      ui.RGBA(255, 255, 255, 0.08),
				SurfaceBtnHoverBG: ui.RGBA(255, 255, 255, 0.14),
				SurfaceBtnBorder:  ui.RGBA(255, 255, 255, 0.14),
			}
		}
		res := StoreHeroColors{
			BGStart:           ui.Hex("#f7fdfb"),
			BGMid:             ui.Hex("#ebf8f4"),
			BGEnd:             ui.Hex("#ddf2ec"),
			GlowPrimary:       ui.RGBA(42, 186, 156, 0.16),
			GlowSecondary:     ui.RGBA(56, 158, 196, 0.10),
			Border:            ui.RGBA(42, 158, 138, 0.26),
			HoverBorder:       ui.RGBA(32, 142, 124, 0.46),
			AccentBG:          ui.Hex("#197d70"),
			AccentHoverBG:     ui.Hex("#147568"),
			AccentPressedBG:   ui.Hex("#106358"),
			AccentFG:          ui.Hex("#ffffff"),
			SurfaceBtnBG:      ui.RGBA(255, 255, 255, 0.78),
			SurfaceBtnHoverBG: ui.RGBA(255, 255, 255, 0.96),
			SurfaceBtnBorder:  ui.RGBA(120, 184, 172, 0.36),
		}
		if p.SkinRepaintsShell() {
			res.SurfaceBtnBG = p.Paper.Alpha(0.82)
			res.SurfaceBtnHoverBG = p.Paper.Alpha(0.96)
		}
		return res
	case StoreHeroToneViolet:
		if p.Dark {
			return StoreHeroColors{
				BGStart:           ui.Hex("#1d2028"),
				BGMid:             ui.Hex("#181b22"),
				BGEnd:             ui.Hex("#20242e"),
				GlowPrimary:       ui.RGBA(76, 210, 156, 0.15),
				GlowSecondary:     ui.RGBA(240, 184, 92, 0.10),
				Border:            ui.RGBA(132, 146, 174, 0.24),
				HoverBorder:       ui.RGBA(132, 146, 174, 0.42),
				AccentBG:          ui.Hex("#2da476"),
				AccentHoverBG:     ui.Hex("#36b886"),
				AccentPressedBG:   ui.Hex("#248e65"),
				AccentFG:          ui.Hex("#111416"),
				SurfaceBtnBG:      ui.RGBA(255, 255, 255, 0.08),
				SurfaceBtnHoverBG: ui.RGBA(255, 255, 255, 0.14),
				SurfaceBtnBorder:  ui.RGBA(255, 255, 255, 0.14),
			}
		}
		res := StoreHeroColors{
			BGStart:           ui.Hex("#f9fafc"),
			BGMid:             ui.Hex("#f1f4f8"),
			BGEnd:             ui.Hex("#e7ecf3"),
			GlowPrimary:       ui.RGBA(62, 192, 138, 0.14),
			GlowSecondary:     ui.RGBA(238, 184, 88, 0.11),
			Border:            ui.RGBA(136, 150, 174, 0.28),
			HoverBorder:       ui.RGBA(108, 126, 154, 0.46),
			AccentBG:          ui.Hex("#21865d"),
			AccentHoverBG:     ui.Hex("#1c7d57"),
			AccentPressedBG:   ui.Hex("#166b49"),
			AccentFG:          ui.Hex("#ffffff"),
			SurfaceBtnBG:      ui.RGBA(255, 255, 255, 0.80),
			SurfaceBtnHoverBG: ui.RGBA(255, 255, 255, 0.96),
			SurfaceBtnBorder:  ui.RGBA(158, 170, 192, 0.36),
		}
		if p.SkinRepaintsShell() {
			res.SurfaceBtnBG = p.Paper.Alpha(0.82)
			res.SurfaceBtnHoverBG = p.Paper.Alpha(0.96)
		}
		return res
	default: // StoreHeroToneOcean
		if p.Dark {
			return StoreHeroColors{
				BGStart:           ui.Hex("#231f2c"),
				BGMid:             ui.Hex("#1e1b26"),
				BGEnd:             ui.Hex("#271f28"),
				GlowPrimary:       ui.RGBA(240, 124, 104, 0.18),
				GlowSecondary:     ui.RGBA(56, 198, 150, 0.11),
				Border:            ui.RGBA(240, 148, 126, 0.22),
				HoverBorder:       ui.RGBA(240, 148, 126, 0.42),
				AccentBG:          ui.Hex("#e06558"),
				AccentHoverBG:     ui.Hex("#eb7467"),
				AccentPressedBG:   ui.Hex("#ce5c4f"),
				AccentFG:          ui.Hex("#111416"),
				SurfaceBtnBG:      ui.RGBA(255, 255, 255, 0.08),
				SurfaceBtnHoverBG: ui.RGBA(255, 255, 255, 0.14),
				SurfaceBtnBorder:  ui.RGBA(255, 255, 255, 0.14),
			}
		}
		res := StoreHeroColors{
			BGStart:           ui.Hex("#fffdf9"),
			BGMid:             ui.Hex("#fdf5eb"),
			BGEnd:             ui.Hex("#f7e8dc"),
			GlowPrimary:       ui.RGBA(238, 126, 102, 0.16),
			GlowSecondary:     ui.RGBA(42, 163, 119, 0.10),
			Border:            ui.RGBA(217, 134, 108, 0.28),
			HoverBorder:       ui.RGBA(217, 110, 88, 0.48),
			AccentBG:          ui.Hex("#cb473d"),
			AccentHoverBG:     ui.Hex("#c8453b"),
			AccentPressedBG:   ui.Hex("#b23a31"),
			AccentFG:          ui.Hex("#ffffff"),
			SurfaceBtnBG:      ui.RGBA(255, 255, 255, 0.78),
			SurfaceBtnHoverBG: ui.RGBA(255, 255, 255, 0.96),
			SurfaceBtnBorder:  ui.RGBA(205, 162, 142, 0.36),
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
	TrackBG          ui.Color
	TrackBorder      ui.Color
	Idle             ui.Color
	Hover            ui.Color
	Core             ui.Color
	CloseHoverBorder ui.Color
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
			TrackBG:          ui.Hex("#24272f"),
			TrackBorder:      ui.Hex("#333844"),
			Idle:             ui.Hex("#4d5565"),
			Hover:            ui.Hex("#8d97ab"),
			Core:             ui.Hex("#eef4ff"),
			CloseHoverBorder: ui.Hex("#6e3232"),
		}
	}
	return DotPagerColors{
		TrackBG:          ui.Hex("#f1f3f7"),
		TrackBorder:      ui.Hex("#e2e6ee"),
		Idle:             ui.Hex("#bcc4d2"),
		Hover:            ui.Hex("#7b869a"),
		Core:             ui.Hex("#eef4ff"),
		CloseHoverBorder: ui.Hex("#f3c7c7"),
	}
}

// QuickNoteColors holds tokens for the Quick Note Swiss-ruler header, monochrome icons, and floating notice pill.
type QuickNoteColors struct {
	RenameText        ui.Color
	RenameInputBG     ui.Color
	SlotActiveFG      ui.Color
	SlotOccupiedFG    ui.Color
	SlotOccupiedDot   ui.Color
	SlotEmptyFG       ui.Color
	SlotHoverBG       ui.Color
	ActionIconFG      ui.Color
	ActionIconHoverBG ui.Color
	ActionIconHoverFG ui.Color
	SaveSuccessFG     ui.Color
	NoticeBG          ui.Color
	NoticeText        ui.Color
	NoticeBorder      ui.Color
	NoticeDot         ui.Color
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
			RenameText:        ui.Hex("#8e8d87"),
			RenameInputBG:     ui.Hex("#242423"),
			SlotActiveFG:      p.Accent,
			SlotOccupiedFG:    ui.Hex("#c8c8c4"),
			SlotOccupiedDot:   ui.RGBA(0xff, 0xff, 0xff, 0.30),
			SlotEmptyFG:       ui.Hex("#4e4e4a"),
			SlotHoverBG:       ui.RGBA(0xff, 0xff, 0xff, 0.06),
			ActionIconFG:      ui.Hex("#7d7c77"),
			ActionIconHoverBG: ui.RGBA(0xff, 0xff, 0xff, 0.08),
			ActionIconHoverFG: p.Text,
			SaveSuccessFG:     ui.Hex("#3d9970"),
			NoticeBG:          ui.RGBA(0x24, 0x24, 0x23, 0.95),
			NoticeText:        ui.Hex("#d6d6d2"),
			NoticeBorder:      ui.RGBA(0xff, 0xff, 0xff, 0.12),
			NoticeDot:         ui.Hex("#3d9970"),
		}
	}
	return QuickNoteColors{
		RenameText:        ui.Hex("#7e7d78"),
		RenameInputBG:     p.Paper,
		SlotActiveFG:      p.Accent,
		SlotOccupiedFG:    ui.Hex("#2d2d2a"),
		SlotOccupiedDot:   ui.RGBA(17, 17, 16, 0.30),
		SlotEmptyFG:       ui.Hex("#c2c1bc"),
		SlotHoverBG:       ui.RGBA(17, 17, 16, 0.05),
		ActionIconFG:      ui.Hex("#868580"),
		ActionIconHoverBG: ui.RGBA(17, 17, 16, 0.06),
		ActionIconHoverFG: p.Text,
		SaveSuccessFG:     ui.Hex("#3d9970"),
		NoticeBG:          ui.RGBA(0xff, 0xff, 0xff, 0.95),
		NoticeText:        ui.Hex("#3d3d3a"),
		NoticeBorder:      ui.RGBA(17, 17, 16, 0.10),
		NoticeDot:         ui.Hex("#3d9970"),
	}
}

// KeycapColors holds surface colours for Keycap chips.
type KeycapColors struct {
	BG ui.Color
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
		return KeycapColors{BG: ui.Hex("#292b2f")}
	}
	return KeycapColors{BG: ui.Hex("#f4f4f2")}
}

// ExportColors holds export preview stage and swatch chip colours.
type ExportColors struct {
	StageBG    ui.Color
	ChipBorder ui.Color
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
			StageBG:    ui.Hex("#121316"),
			ChipBorder: ui.Hex("#3a3a3a"),
		}
	}
	return ExportColors{
		StageBG:    ui.Hex("#e8eaee"),
		ChipBorder: ui.Hex("#d8d2c5"),
	}
}

// AIColors holds AI panel informational banner colours.
type AIColors struct {
	InfoBannerBG     ui.Color
	InfoBannerBorder ui.Color
	InfoBannerFG     ui.Color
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
			InfoBannerBG:     ui.Hex("#1f2b40"),
			InfoBannerBorder: ui.Hex("#31456a"),
			InfoBannerFG:     ui.Hex("#9dbcf5"),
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
		InfoBannerBG:     ui.Hex("#eef4ff"),
		InfoBannerBorder: ui.Hex("#c9d8f3"),
		InfoBannerFG:     ui.Hex("#345498"),
	}
}

// PerfCategoryColor returns the chart series colour for a disk-usage category ID.
func (p Palette) PerfCategoryColor(id string) ui.Color {
	return p.PerfTileColors(id).Dot
}

// PerfTileColors defines the low-saturation pastel palette for one storage Bento tile
// and its synchronized breakdown strip (matching D1-PastelMist).
type PerfTileColors struct {
	BG        ui.Color
	HotBG     ui.Color
	Border    ui.Color
	HotBorder ui.Color
	BarBG     ui.Color
	Dot       ui.Color
	TitleText ui.Color
	SubText   ui.Color
}

// PerfTileColors returns the category-specific low-saturation pastel colour set.
func (p Palette) PerfTileColors(id string) PerfTileColors {
	if p.Dark {
		switch id {
		case "assets":
			return PerfTileColors{
				BG: ui.Hex("#1f3029"), HotBG: ui.Hex("#284036"),
				Border: ui.Hex("#2d433a"), HotBorder: ui.Hex("#5da685"),
				BarBG: ui.Hex("#23342d"), Dot: ui.Hex("#5da685"),
				TitleText: ui.Hex("#dceee5"), SubText: ui.Hex("#99bba9"),
			}
		case "config":
			return PerfTileColors{
				BG: ui.Hex("#202a3c"), HotBG: ui.Hex("#293954"),
				Border: ui.Hex("#2e3e5c"), HotBorder: ui.Hex("#779de8"),
				BarBG: ui.Hex("#232f44"), Dot: ui.Hex("#779de8"),
				TitleText: ui.Hex("#e0e9fa"), SubText: ui.Hex("#9bb0d4"),
			}
		case "notes":
			return PerfTileColors{
				BG: ui.Hex("#27263a"), HotBG: ui.Hex("#33314f"),
				Border: ui.Hex("#3b3959"), HotBorder: ui.Hex("#8e87d4"),
				BarBG: ui.Hex("#2b2a40"), Dot: ui.Hex("#8e87d4"),
				TitleText: ui.Hex("#e5e3f8"), SubText: ui.Hex("#aba7cf"),
			}
		case "history":
			return PerfTileColors{
				BG: ui.Hex("#2f2438"), HotBG: ui.Hex("#3f2f4d"),
				Border: ui.Hex("#4a3757"), HotBorder: ui.Hex("#b585cf"),
				BarBG: ui.Hex("#33273d"), Dot: ui.Hex("#b585cf"),
				TitleText: ui.Hex("#efe0f6"), SubText: ui.Hex("#be9fcc"),
			}
		case "recovery":
			return PerfTileColors{
				BG: ui.Hex("#1f2f33"), HotBG: ui.Hex("#284046"),
				Border: ui.Hex("#2f474d"), HotBorder: ui.Hex("#6db0bd"),
				BarBG: ui.Hex("#223337"), Dot: ui.Hex("#6db0bd"),
				TitleText: ui.Hex("#dcf0f4"), SubText: ui.Hex("#99bec4"),
			}
		case "logs":
			return PerfTileColors{
				BG: ui.Hex("#352424"), HotBG: ui.Hex("#472f2f"),
				Border: ui.Hex("#543838"), HotBorder: ui.Hex("#d98480"),
				BarBG: ui.Hex("#3b2727"), Dot: ui.Hex("#d98480"),
				TitleText: ui.Hex("#f6e0df"), SubText: ui.Hex("#cca09e"),
			}
		case "ai_sessions":
			return PerfTileColors{
				BG: ui.Hex("#352b1f"), HotBG: ui.Hex("#463827"),
				Border: ui.Hex("#52422d"), HotBorder: ui.Hex("#d9a45b"),
				BarBG: ui.Hex("#392e21"), Dot: ui.Hex("#d9a45b"),
				TitleText: ui.Hex("#f6e9d6"), SubText: ui.Hex("#ccb391"),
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
			BG: ui.Hex("#edf5f1"), HotBG: ui.Hex("#dbede3"),
			Border: ui.Hex("#cfe2d7"), HotBorder: ui.Hex("#5da685"),
			BarBG: ui.Hex("#e2f1e9"), Dot: ui.Hex("#5da685"),
			TitleText: ui.Hex("#1f332a"), SubText: ui.Hex("#436154"),
		}
	case "config":
		return PerfTileColors{
			BG: ui.Hex("#edf2fa"), HotBG: ui.Hex("#dae6f8"),
			Border: ui.Hex("#cddcf2"), HotBorder: ui.Hex("#547dd0"),
			BarBG: ui.Hex("#e3ecfa"), Dot: ui.Hex("#547dd0"),
			TitleText: ui.Hex("#202d45"), SubText: ui.Hex("#45597d"),
		}
	case "notes":
		return PerfTileColors{
			BG: ui.Hex("#f1f0fa"), HotBG: ui.Hex("#e1def7"),
			Border: ui.Hex("#d8d5f0"), HotBorder: ui.Hex("#7068ba"),
			BarBG: ui.Hex("#e9e7f8"), Dot: ui.Hex("#7068ba"),
			TitleText: ui.Hex("#2b2847"), SubText: ui.Hex("#54507a"),
		}
	case "history":
		return PerfTileColors{
			BG: ui.Hex("#f6eff9"), HotBG: ui.Hex("#eadbf3"),
			Border: ui.Hex("#e0cce9"), HotBorder: ui.Hex("#9c6ab5"),
			BarBG: ui.Hex("#efe4f5"), Dot: ui.Hex("#9c6ab5"),
			TitleText: ui.Hex("#3a2444"), SubText: ui.Hex("#684b76"),
		}
	case "recovery":
		return PerfTileColors{
			BG: ui.Hex("#edf5f6"), HotBG: ui.Hex("#daecef"),
			Border: ui.Hex("#cce1e5"), HotBorder: ui.Hex("#5596a3"),
			BarBG: ui.Hex("#e2f0f2"), Dot: ui.Hex("#5596a3"),
			TitleText: ui.Hex("#1f3539"), SubText: ui.Hex("#466368"),
		}
	case "logs":
		return PerfTileColors{
			BG: ui.Hex("#fbf0ef"), HotBG: ui.Hex("#f6dedc"),
			Border: ui.Hex("#ecd0cd"), HotBorder: ui.Hex("#c8706c"),
			BarBG: ui.Hex("#f7e5e3"), Dot: ui.Hex("#c8706c"),
			TitleText: ui.Hex("#442424"), SubText: ui.Hex("#744949"),
		}
	case "ai_sessions":
		return PerfTileColors{
			BG: ui.Hex("#fbf4eb"), HotBG: ui.Hex("#f4e4cd"),
			Border: ui.Hex("#ebd7ba"), HotBorder: ui.Hex("#c68e47"),
			BarBG: ui.Hex("#f6ebd9"), Dot: ui.Hex("#c68e47"),
			TitleText: ui.Hex("#42301b"), SubText: ui.Hex("#72593b"),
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
