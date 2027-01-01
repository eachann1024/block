package theme

import "github.com/egoist/mygo/ui"

// EditorialColors holds the Scheme 4 ("山海画卷") palette tokens for the
// Settings experience. Derived from the active Palette so Dark ("松烟夜"),
// Light ("生宣昼"), and all built-in accents (Ocean / Meadow / Clay) stay
// visually coherent without altering editor or file-tree surfaces.
type EditorialColors struct {
	CanvasTop ui.Color
	CanvasMid ui.Color
	CanvasBot ui.Color
	Glow      ui.Color

	MountainFar  ui.Color
	MountainNear ui.Color

	RuleLine       ui.Color
	NavActiveStart ui.Color
	NavDot         ui.Color

	SealBG     ui.Color
	SealBorder ui.Color
	SealFG     ui.Color

	SlipBG        ui.Color
	SlipHoverBG   ui.Color
	SlipBorder    ui.Color
	SlipAddBorder ui.Color

	DetailBG     ui.Color
	DetailBorder ui.Color

	PigmentBG       ui.Color
	PigmentActiveBG ui.Color
	PigmentBorder   ui.Color

	// Theme postcard gradients & motifs (Vellum / Glass / Ocean).
	VellumTop  ui.Color
	VellumBot  ui.Color
	VellumHill ui.Color
	VellumSun  ui.Color
	VellumText ui.Color
	VellumSub  ui.Color

	GlassTop  ui.Color
	GlassBot  ui.Color
	GlassGlow ui.Color
	GlassBox  ui.Color
	GlassRim  ui.Color
	GlassText ui.Color
	GlassSub  ui.Color

	OceanTop   ui.Color
	OceanBot   ui.Color
	OceanWave1 ui.Color
	OceanWave2 ui.Color
	OceanText  ui.Color
	OceanSub   ui.Color

	// Muted vector country-flag badge pigments.
	FlagCNRed   ui.Color
	FlagCNGold  ui.Color
	FlagUSRed   ui.Color
	FlagUSBlue  ui.Color
	FlagUSWhite ui.Color
}

// EditorialSerifFont returns the cross-platform serif font stack used for
// editorial headings on Settings pages.
func EditorialSerifFont() string {
	if sf := ActiveSerifFont(); sf != "" {
		return sf
	}
	return "Georgia, Songti SC, STSong, Noto Serif CJK SC, Source Han Serif SC, SimSun, serif"
}

// Editorial returns calibrated Scheme 4 Settings tokens for p.
func (p Palette) Editorial() EditorialColors {
	if p.Dark {
		baseTop := ui.Hex("#171817")
		baseMid := ui.Hex("#1a1f1d").Mix(p.Accent, 0.03)
		baseBot := ui.Hex("#1d2622").Mix(p.Accent, 0.05)
		return EditorialColors{
			CanvasTop: baseTop,
			CanvasMid: baseMid,
			CanvasBot: baseBot,
			Glow:      p.Accent.Alpha(0.16),

			MountainFar:  p.Accent.Alpha(0.08),
			MountainNear: p.Accent.Alpha(0.12),

			RuleLine:       ui.RGBA(235, 228, 212, 0.10),
			NavActiveStart: p.Accent.Alpha(0.15),
			NavDot:         p.Accent,

			SealBG:     p.Accent.Alpha(0.14),
			SealBorder: p.Accent.Alpha(0.45),
			SealFG:     p.Accent,

			SlipBG:        ui.RGBA(255, 255, 255, 0.042),
			SlipHoverBG:   ui.RGBA(255, 255, 255, 0.075),
			SlipBorder:    ui.RGBA(235, 228, 212, 0.12),
			SlipAddBorder: ui.RGBA(235, 228, 212, 0.24),

			DetailBG:     ui.RGBA(255, 255, 255, 0.04),
			DetailBorder: ui.RGBA(255, 255, 255, 0.08),

			PigmentBG:       ui.Transparent,
			PigmentActiveBG: p.Accent.Alpha(0.15),
			PigmentBorder:   ui.RGBA(235, 228, 212, 0.14),

			VellumTop:  ui.Hex("#2d2924"),
			VellumBot:  ui.Hex("#1c1a17"),
			VellumHill: ui.RGBA(180, 155, 115, 0.22),
			VellumSun:  ui.RGBA(244, 228, 188, 0.24),
			VellumText: ui.Hex("#f4efe4"),
			VellumSub:  ui.RGBA(244, 239, 228, 0.68),

			GlassTop:  ui.Hex("#2c343d"),
			GlassBot:  ui.Hex("#181d22"),
			GlassGlow: ui.RGBA(195, 215, 240, 0.24),
			GlassBox:  ui.RGBA(255, 255, 255, 0.10),
			GlassRim:  ui.RGBA(255, 255, 255, 0.30),
			GlassText: ui.Hex("#f4efe4"),
			GlassSub:  ui.RGBA(244, 239, 228, 0.68),

			OceanTop:   ui.Hex("#214063"),
			OceanBot:   ui.Hex("#102135"),
			OceanWave1: ui.RGBA(110, 165, 240, 0.28),
			OceanWave2: ui.RGBA(155, 200, 255, 0.22),
			OceanText:  ui.Hex("#f4efe4"),
			OceanSub:   ui.RGBA(244, 239, 228, 0.68),

			FlagCNRed:   ui.Hex("#d93b2f"),
			FlagCNGold:  ui.Hex("#fbd447"),
			FlagUSRed:   ui.Hex("#c0393b"),
			FlagUSBlue:  ui.Hex("#2c447a"),
			FlagUSWhite: ui.Hex("#f3f4f6"),
		}
	}

	baseTop := ui.Hex("#faf7f0")
	baseMid := ui.Hex("#f3f1e8").Mix(p.Accent, 0.025)
	baseBot := ui.Hex("#eaece3").Mix(p.Accent, 0.045)
	return EditorialColors{
		CanvasTop: baseTop,
		CanvasMid: baseMid,
		CanvasBot: baseBot,
		Glow:      p.Accent.Alpha(0.10),

		MountainFar:  p.Accent.Alpha(0.08),
		MountainNear: p.Accent.Alpha(0.13),

		RuleLine:       ui.RGBA(45, 40, 32, 0.10),
		NavActiveStart: p.Accent.Alpha(0.11),
		NavDot:         p.Accent,

		SealBG:     p.Accent.Alpha(0.10),
		SealBorder: p.Accent.Alpha(0.42),
		SealFG:     p.Accent,

		SlipBG:        ui.RGBA(255, 255, 255, 0.62),
		SlipHoverBG:   ui.RGBA(255, 255, 255, 0.86),
		SlipBorder:    ui.RGBA(45, 40, 32, 0.12),
		SlipAddBorder: ui.RGBA(45, 40, 32, 0.24),

		DetailBG:     ui.RGBA(45, 40, 32, 0.04),
		DetailBorder: ui.RGBA(45, 40, 32, 0.10),

		PigmentBG:       ui.Transparent,
		PigmentActiveBG: p.Accent.Alpha(0.11),
		PigmentBorder:   ui.RGBA(45, 40, 32, 0.14),

		VellumTop:  ui.Hex("#f8f2e6"),
		VellumBot:  ui.Hex("#e9e0ce"),
		VellumHill: ui.RGBA(180, 155, 115, 0.22),
		VellumSun:  ui.RGBA(212, 174, 108, 0.28),
		VellumText: ui.Hex("#24221d"),
		VellumSub:  ui.RGBA(36, 34, 29, 0.64),

		GlassTop:  ui.Hex("#ffffff"),
		GlassBot:  ui.Hex("#d9e4ef"),
		GlassGlow: ui.RGBA(255, 255, 255, 0.72),
		GlassBox:  ui.RGBA(255, 255, 255, 0.48),
		GlassRim:  ui.RGBA(45, 58, 72, 0.16),
		GlassText: ui.Hex("#24221d"),
		GlassSub:  ui.RGBA(36, 34, 29, 0.64),

		OceanTop:   ui.Hex("#cde0f5"),
		OceanBot:   ui.Hex("#eaf2fb"),
		OceanWave1: ui.RGBA(47, 98, 217, 0.18),
		OceanWave2: ui.RGBA(84, 148, 224, 0.15),
		OceanText:  ui.Hex("#24221d"),
		OceanSub:   ui.RGBA(36, 34, 29, 0.64),

		FlagCNRed:   ui.Hex("#d93b2f"),
		FlagCNGold:  ui.Hex("#fbd447"),
		FlagUSRed:   ui.Hex("#c0393b"),
		FlagUSBlue:  ui.Hex("#2c447a"),
		FlagUSWhite: ui.Hex("#f3f4f6"),
	}
}
