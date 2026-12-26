package export

import (
	"block/internal/markdown"
	"block/internal/model"
	"block/internal/theme"
)

var (
	lightThemes = []model.ExportTheme{
		model.ExportThemeMono,
		model.ExportThemeJournal,
		model.ExportThemeRiso,
		model.ExportThemePress,
		model.ExportThemePoster,
		model.ExportThemeMist,
		model.ExportThemeBrief,
	}
	darkThemes = []model.ExportTheme{
		model.ExportThemeInk,
		model.ExportThemeKraft,
		model.ExportThemeNeon,
		model.ExportThemeFilm,
		model.ExportThemeNight,
		model.ExportThemeTerminal,
	}
)

// LightThemes returns the 7 light paper styles in sidebar display order.
func LightThemes() []model.ExportTheme {
	return append([]model.ExportTheme(nil), lightThemes...)
}

// DarkThemes returns the 6 dark paper styles in sidebar display order.
func DarkThemes() []model.ExportTheme {
	return append([]model.ExportTheme(nil), darkThemes...)
}

// AllThemes returns all 13 paper styles (7 light followed by 6 dark).
func AllThemes() []model.ExportTheme {
	out := make([]model.ExportTheme, 0, len(lightThemes)+len(darkThemes))
	out = append(out, lightThemes...)
	out = append(out, darkThemes...)
	return out
}

// ThemeGroup returns either the 6 dark or 7 light paper styles.
func ThemeGroup(dark bool) []model.ExportTheme {
	if dark {
		return DarkThemes()
	}
	return LightThemes()
}

// DefaultThemeFor returns Mono for light mode and Ink for dark mode.
func DefaultThemeFor(dark bool) model.ExportTheme {
	if dark {
		return model.ExportThemeInk
	}
	return model.ExportThemeMono
}

// NormalizeTheme maps empty or unrecognized theme values to Mono.
func NormalizeTheme(t model.ExportTheme) model.ExportTheme {
	return markdown.NormalizeExportTheme(t)
}

// ThemeLabel returns the localized display name for a paper theme.
func ThemeLabel(t model.ExportTheme) string {
	switch NormalizeTheme(t) {
	case model.ExportThemeJournal:
		return theme.Tr("手账便签", "Journal")
	case model.ExportThemeRiso:
		return theme.Tr("孔版双色", "Risograph")
	case model.ExportThemePress:
		return theme.Tr("铅字报刊", "Press")
	case model.ExportThemePoster:
		return theme.Tr("大字海报", "Poster")
	case model.ExportThemeMist:
		return theme.Tr("雾面卡片", "Mist")
	case model.ExportThemeBrief:
		return theme.Tr("正式简报", "Brief")
	case model.ExportThemeInk:
		return theme.Tr("墨黑", "Ink")
	case model.ExportThemeKraft:
		return theme.Tr("黑卡手账", "Kraft")
	case model.ExportThemeNeon:
		return theme.Tr("霓虹夜色", "Neon")
	case model.ExportThemeFilm:
		return theme.Tr("暗房胶片", "Film")
	case model.ExportThemeNight:
		return theme.Tr("夜读卡片", "Night")
	case model.ExportThemeTerminal:
		return theme.Tr("终端绿屏", "Terminal")
	default:
		return theme.Tr("黑白素纸", "Mono")
	}
}
