package theme

// VellumEnabled selects the shell's geometry independently of its color mode.
func VellumEnabled() bool {
	skinMu.RLock()
	defer skinMu.RUnlock()
	return isVellum(activeSkin)
}

func isVellum(s *ThemeSkinSpec) bool {
	return s != nil && s.ID == "classic-solid" && s.ShellStyle == "solid" && !s.ChromeDark && len(s.Light)+len(s.Dark)+len(s.Surfaces) == 0
}

func NavigationHeight() float32 {
	if VellumEnabled() {
		return HeightCompact
	}
	return HeightControl
}

func NavigationPitch() float32 { return NavigationHeight() + (TreeRowPitch - HeightControl) }
