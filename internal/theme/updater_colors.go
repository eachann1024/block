package theme

import s "github.com/egoist/mygo/style"

// CatMarkColors are the fixed brand colors of the animated Block cat mark.
type CatMarkColors struct {
	Tile  s.Color
	Cat   s.Color
	Eye   s.Color
	Pupil s.Color
	Bolt  s.Color
}

// catMark matches the app icon, so it stays the same in Light and Dark.
var catMark = CatMarkColors{
	Tile:  s.Hex("#eef0f4"),
	Cat:   s.Hex("#2b2f38"),
	Eye:   s.Hex("#2f6fe4"),
	Pupil: s.Hex("#0f1830"),
	Bolt:  s.Hex("#ffffff"),
}

// UpdaterPalette groups semantic surface and badge tokens for the application updater.
type UpdaterPalette struct {
	BadgeDot          s.Color
	VersionPillBG     s.Color
	VersionPillFG     s.Color
	ProgressTrack     s.Color
	ProgressFill      s.Color
	CategoryNewFG     s.Color
	CategoryNewBG     s.Color
	CategoryImpFG     s.Color
	CategoryImpBG     s.Color
	CategoryFixFG     s.Color
	CategoryFixBG     s.Color
	BadgeGoodFG       s.Color
	BadgeGoodBG       s.Color
	BadgeGoodBorder   s.Color
	BadgeWarnFG       s.Color
	BadgeWarnBG       s.Color
	BadgeDangerFG     s.Color
	BadgeDangerBG     s.Color
	BadgeDangerBorder s.Color
	BadgeAccentFG     s.Color
	BadgeAccentBG     s.Color
	SignalBarOff      s.Color
	Mark              CatMarkColors
}

// UpdaterColors returns the Light or Dark semantic colors for the updater UI.
func (p Palette) UpdaterColors() UpdaterPalette {
	if p.Dark {
		signalBarOff := s.Hex("#3d3d3d")
		if p.SkinRepaintsShell() {
			signalBarOff = p.Text.Alpha(0.14)
		}
		return UpdaterPalette{
			BadgeDot:          p.Accent,
			VersionPillBG:     p.SelectionBG,
			VersionPillFG:     p.SelectionFG,
			ProgressTrack:     p.Accent.Alpha(0.18),
			ProgressFill:      p.Accent,
			CategoryNewFG:     p.SelectionFG,
			CategoryNewBG:     p.SelectionBG,
			CategoryImpFG:     p.Success,
			CategoryImpBG:     p.SuccessSurface,
			CategoryFixFG:     p.Warning,
			CategoryFixBG:     p.WarningSurface,
			BadgeGoodFG:       s.Hex("#6fd39b"),
			BadgeGoodBG:       p.SuccessSurface,
			BadgeGoodBorder:   s.Hex("#284d38"),
			BadgeWarnFG:       s.Hex("#f0b866"),
			BadgeWarnBG:       p.WarningSurface,
			BadgeDangerFG:     s.Hex("#f48989"),
			BadgeDangerBG:     p.DangerSurface,
			BadgeDangerBorder: s.Hex("#572d2d"),
			BadgeAccentFG:     p.Accent,
			BadgeAccentBG:     p.Accent.Alpha(0.16),
			SignalBarOff:      signalBarOff,
			Mark:              catMark,
		}
	}
	signalBarOff := s.Hex("#dde0e5")
	if p.SkinRepaintsShell() {
		signalBarOff = p.Text.Alpha(0.14)
	}
	return UpdaterPalette{
		BadgeDot:          p.Accent,
		VersionPillBG:     p.Selected,
		VersionPillFG:     p.SelectionFG,
		ProgressTrack:     p.Accent.Alpha(0.14),
		ProgressFill:      p.Accent,
		CategoryNewFG:     p.SelectionFG,
		CategoryNewBG:     p.Selected,
		CategoryImpFG:     p.Success,
		CategoryImpBG:     p.SuccessSurface,
		CategoryFixFG:     p.Warning,
		CategoryFixBG:     p.WarningSurface,
		BadgeGoodFG:       s.Hex("#1a6139"),
		BadgeGoodBG:       p.SuccessSurface,
		BadgeGoodBorder:   s.Hex("#c5e4d2"),
		BadgeWarnFG:       s.Hex("#9a5b13"),
		BadgeWarnBG:       p.WarningSurface,
		BadgeDangerFG:     s.Hex("#b82e2e"),
		BadgeDangerBG:     p.DangerSurface,
		BadgeDangerBorder: s.Hex("#f2c9c9"),
		BadgeAccentFG:     p.Accent,
		BadgeAccentBG:     p.Accent.Alpha(0.12),
		SignalBarOff:      signalBarOff,
		Mark:              catMark,
	}
}
