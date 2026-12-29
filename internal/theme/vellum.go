package theme

import "github.com/egoist/mygo/ui"

// VellumEnabled selects the shell's geometry independently of its color mode.
func VellumEnabled() bool {
	skinMu.RLock()
	defer skinMu.RUnlock()
	return isVellum(activeSkin)
}

func isVellum(s *ThemeSkinSpec) bool {
	return s != nil && s.ID == "classic-solid" && s.ShellStyle == "solid" && !s.ChromeDark && len(s.Light)+len(s.Dark)+len(s.Surfaces) == 0
}

func vellumPalette() Palette {
	if pair := builtInAppearance.Load(); pair != nil {
		return pair.vellum
	}
	return defaultVellum
}

var defaultVellum = vellumNight(OceanDark)

func vellumNight(p Palette) Palette {
	p.Paper = ui.Hex("#171a1f")
	p.SettingsBG = p.Paper
	p.Sidebar = ui.Hex("#1d222a")
	p.Shell = p.Sidebar
	p.Card = ui.Hex("#20252d")
	p.Menu = ui.Hex("#252b35")
	p.Text = ui.Hex("#e3e7ed")
	p.TextSecondary = ui.Hex("#a6b0c0")
	p.MenuMuted = p.TextSecondary
	p.MenuIcon = p.TextSecondary
	p.Hairline = ui.RGBA(255, 255, 255, .09)
	p.SidebarBorder, p.MenuSeparator = p.Hairline, p.Hairline
	p.MenuBorder = p.SelectedBorder
	p.MenuHover = p.Accent.Alpha(.12)
	return p
}

// VellumGroupBG keeps the section distinct from the surrounding paper.
func (p Palette) VellumGroupBG() ui.Color {
	if p.Dark {
		return p.Card
	}
	return p.SettingsBG
}

func NavigationHeight() float32 {
	if VellumEnabled() {
		return HeightCompact
	}
	return HeightControl
}

func NavigationPitch() float32 { return NavigationHeight() + (TreeRowPitch - HeightControl) }

func SettingsRowMinHeight() float32 {
	if VellumEnabled() {
		return 34
	}
	return SettingsRowHeight
}
