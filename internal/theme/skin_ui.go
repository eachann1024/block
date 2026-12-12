package theme

import "github.com/egoist/mygo/ui"

// SkinUI contains only resources prepared by the host. Lookups capture immutable
// tables owned by this skin, so a switch cannot reuse another pack's geometry.
type SkinUI struct {
	Icon         func(id string) *ProductIcon
	Illustration func(state string, dark bool) ui.ImageSource
	Sidebar      SidebarArt
	StartActions [3]string
}

type ProductIcon struct{ Fill, Line, Accent *ui.SVG }

type SidebarArt struct {
	Scene       string
	Light, Dark ui.ImageSource
	Drift       bool
}

// AvailableSkinUI reports the active theme's contributions before user filtering.
// This keeps hidden entries reachable in Plugin Controls.
func AvailableSkinUI() (string, SkinUI) {
	skinMu.RLock()
	defer skinMu.RUnlock()
	if activeSkin == nil {
		return "", SkinUI{}
	}
	return activeSkinOwner, activeSkin.OfferedUI
}

// RefreshSkinUI re-applies host controls without decoding any images on the UI thread.
func RefreshSkinUI(owner string, filter func(SkinUI) SkinUI) {
	skinMu.Lock()
	defer skinMu.Unlock()
	if activeSkin != nil && activeSkinOwner == owner {
		activeSkin.UI = filter(activeSkin.OfferedUI)
	}
}

func SkinIcon(id string) *ProductIcon {
	if !skinActive() {
		return nil
	}
	skinMu.RLock()
	defer skinMu.RUnlock()
	if activeSkin != nil && activeSkin.UI.Icon != nil {
		return activeSkin.UI.Icon(id)
	}
	return nil
}

// Resolve each surface independently. Hiding a contributed surface also
// suppresses its built-in twin until the user leaves the active preset.
func (p Palette) SidebarArt() SidebarArt {
	skinMu.RLock()
	defer skinMu.RUnlock()
	if activeSkin != nil && activeSkin.OfferedUI.Sidebar.Scene != "" {
		return activeSkin.UI.Sidebar
	}
	if p.OceanStyle {
		return SidebarArt{Scene: "ocean"}
	}
	return SidebarArt{}
}

func (p Palette) StartActions() [3]string {
	skinMu.RLock()
	defer skinMu.RUnlock()
	if activeSkin != nil && activeSkin.OfferedUI.StartActions[0] != "" {
		return activeSkin.UI.StartActions
	}
	if p.OceanStyle {
		return [3]string{"write", "search", "ai"}
	}
	return [3]string{}
}

func (p Palette) SkinIllustration(state string) (ui.ImageSource, bool) {
	skinMu.RLock()
	defer skinMu.RUnlock()
	if activeSkin != nil && activeSkin.OfferedUI.Illustration != nil {
		if activeSkin.UI.Illustration == nil {
			return nil, false
		}
		if img := activeSkin.UI.Illustration(state, p.Dark); img != nil {
			return img, false
		}
	}
	return nil, p.OceanStyle
}
