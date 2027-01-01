package plugins

import (
	"fmt"
	"strings"

	"block/internal/files"
	"block/internal/theme"
)

// Keys include the contribution ID because a single plugin may ship several palettes.
type themePair struct {
	Split bool   `json:"split,omitempty"`
	Light string `json:"light"`
	Dark  string `json:"dark"`
	skins [2]*theme.ThemeSkinSpec
}

func (p *themePair) split() bool { return p != nil && (p.Split || p.Light != p.Dark) }

func (p *themePair) key(dark bool) string {
	if p == nil {
		return ""
	}
	if dark {
		return p.Dark
	}
	return p.Light
}
func (p *themePair) skin(dark bool) *theme.ThemeSkinSpec {
	if p == nil {
		return nil
	}
	if dark {
		return p.skins[1]
	}
	return p.skins[0]
}

func offersThemes(a InstalledApp) bool {
	return !a.NeedsUpdate && a.Manifest.HasPermission(PermUIAppearance) && a.Manifest.Contributes != nil && len(a.Manifest.Contributes.Themes) > 0
}

// Theme-only packages are managed from Appearance, including older packages
// whose settings page just repeats the preset picker. Keep a management path
// when a package cannot offer a tile.
func (s *Supervisor) ManagedInAppearance(a InstalledApp) bool {
	if !offersThemes(a) || a.Manifest.ID == glassShellID || s.hidden(a.Manifest.ID, "themes", "*") {
		return false
	}
	other := *a.Manifest.Contributes
	other.Themes = nil
	return other.empty() || !a.Manifest.HasSettingsPage()
}

// Keep previews with the installed manifest snapshot. Never read plugin files
// while drawing, and never activate a plugin just to show its colors.
func cacheThemePreviews(a InstalledApp) {
	for i := range a.Manifest.Contributes.Themes {
		t := &a.Manifest.Contributes.Themes[i]
		spec, err := readPluginThemeSkin(a.InstallDir, t.File, nil, true)
		if err != nil {
			continue
		}
		t.preview = spec
	}
}

func (s *Supervisor) ThemeChoices() ([]theme.SkinChoice, [2]string) {
	loc := s.Locale()
	s.mu.RLock()
	defer s.mu.RUnlock()
	var vellum, options []theme.SkinChoice
	if !s.hydrated.Load() && s.cfg.FirstRun && s.displayPrefs().Themes.key(false) == vellumKey() {
		vellum = append(vellum, theme.SkinChoice{ID: vellumKey(), Label: solidShellSeed.Entry.Name.Resolve(loc), Skin: solidShellSpec})
	}
	for _, a := range s.installed {
		m := a.Manifest
		if m.ID == glassShellID || !offersThemes(a) || s.hidden(m.ID, "themes", "*") {
			continue
		}
		for _, t := range m.Contributes.Themes {
			label := m.Name.Resolve(loc)
			if m.ID == solidShellID {
				label = solidShellSeed.Entry.Name.Resolve(loc)
			}
			if title := t.Title.Resolve(loc); len(m.Contributes.Themes) > 1 && title != "" && title != label {
				label += theme.Tr("：", ": ") + title
			}
			if !a.Enabled {
				label += theme.Tr("（选择并启用）", " (Enable)")
			}
			choice := theme.SkinChoice{ID: m.ID + "/" + t.ID, Label: label, Skin: t.preview}
			if m.ID == solidShellID {
				vellum = append(vellum, choice)
			} else {
				options = append(options, choice)
			}
		}
	}
	pair := s.displayPrefs().Themes
	vellum = append(vellum, theme.SkinChoice{Label: theme.DefaultThemeLabel()})
	return append(vellum, options...), [2]string{pair.key(false), pair.key(true)}
}

func (s *Supervisor) ThemesSplit() bool { return s.displayPrefs().Themes.split() }
func (s *Supervisor) SplitThemes() error {
	return s.SetDisplayEntry(DisplayEntry{Kind: "themes"}, "theme-split")
}
func (s *Supervisor) SelectSharedTheme(key string) error { return s.selectTheme("theme-both", key) }
func (s *Supervisor) SelectTheme(dark bool, key string) error {
	if dark {
		return s.selectTheme("theme-dark", key)
	}
	return s.selectTheme("theme-light", key)
}
func (s *Supervisor) selectTheme(action, key string) error {
	if id, preset, ok := strings.Cut(key, "/"); ok {
		if a, found := s.GetInstalled(id); found && !a.Enabled && offersThemes(a) && !s.hidden(id, "themes", "*") {
			if _, valid := a.Manifest.Contributes.themeByID(preset); valid {
				s.SetPluginEnabled(id, true)
			}
		}
	}
	return s.SetDisplayEntry(DisplayEntry{Kind: "themes", ID: key}, action)
}

// Resolve once when preferences or plugin files change, never in the render loop.
func (s *Supervisor) loadThemesLocked(next *displayPreferences, strict bool) error {
	return resolveThemes(s.installed, next, strict)
}

// resolveThemes loads theme skin files (including companion SVGs and images)
// from an immutable installed-plugin snapshot without holding Supervisor.mu.
func resolveThemes(installed []InstalledApp, next *displayPreferences, strict bool) error {
	pair := themePair{}
	if next.Themes != nil {
		pair = *next.Themes
	}
	for i, key := range []*string{&pair.Light, &pair.Dark} {
		// The retired glass package is identical to the built-in theme.
		if *key == glassShellID+"/lustre-glass" {
			*key = ""
		}
		if i == 1 && *key == pair.Light {
			pair.skins[1] = pair.skins[0]
			continue
		}
		pair.skins[i] = nil
		if *key == "" {
			continue
		}
		id, preset, _ := strings.Cut(*key, "/")
		for _, a := range installed {
			if a.Manifest.ID != id || !a.Enabled || !offersThemes(a) || next.Hidden[displayKey(id, "themes", "*")] {
				continue
			}
			base, ok := a.Manifest.Contributes.themeByID(preset)
			// Vellum retired its second preset. Keep the chosen theme and
			// leave the independent window translucency preference alone.
			if !ok && id == solidShellSeed.Entry.ID && preset == "classic-solid-contrast" {
				base, ok = a.Manifest.Contributes.themeByID("classic-solid")
				if ok {
					*key = id + "/" + base.ID
				}
			}
			if !ok {
				break
			}
			spec, err := loadPluginThemeSkin(a.InstallDir, base.File)
			if err != nil {
				if strict {
					return err
				}
				files.LogErrorf("load theme %s: %v", *key, err)
				break
			}
			spec.OfferedUI = spec.UI
			pair.skins[i] = spec
			break
		}
		if pair.skins[i] == nil {
			if strict {
				return fmt.Errorf("theme unavailable: %s", *key)
			}
			*key = ""
		}
	}
	next.Themes = &pair
	delete(next.Preferred, "themes")
	return nil
}

func (s *Supervisor) SyncTheme() {
	_ = s.syncTheme()
}

func (s *Supervisor) syncTheme() bool {
	if s == nil {
		return false
	}
	before := theme.SkinGeneration()
	if !s.hydrated.Load() {
		ApplyCachedStartupSkin(s.cfg.AppDataDir)
		return theme.SkinGeneration() != before
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	pair := s.displayPrefs().Themes
	dark := theme.IsDark()
	if skin := pair.skin(dark); skin != nil {
		owner, _, _ := strings.Cut(pair.key(dark), "/")
		s.setDisplaySkin(owner, skin)
	} else {
		theme.ClearActiveSkin("")
	}
	changed := theme.SkinGeneration() != before
	if changed || !s.startupSkinSaved.Load() {
		s.startupSkinSaved.Store(true)
		s.saveStartupSkinCacheLocked()
	}
	return changed
}

func (s *Supervisor) refreshThemes(id string) {
	pair := s.displayPrefs().Themes
	if id != "" && !strings.HasPrefix(pair.key(false), id+"/") && !strings.HasPrefix(pair.key(true), id+"/") {
		return
	}
	if err := s.SetDisplayEntry(DisplayEntry{Kind: "themes"}, "theme-refresh"); err != nil {
		files.LogErrorf("refresh appearance: %v", err)
	}
}
