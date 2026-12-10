package theme

import (
	"runtime"
	"sync/atomic"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Window glass: the main window shows the system material (macOS vibrancy,
// Windows 11 Mica) through the shell ground (sidebar + titlebar), while the
// floating paper card stays opaque for reading.

const (
	GlassBorderWidth           float32 = 0.5
	GlassAccessibleBorderWidth float32 = 2
	GlassBadgeRingWidth        float32 = 1
)

var glassAtLaunch atomic.Bool

// WindowGlassSupported reports whether the OS draws a window material at all.
func WindowGlassSupported() bool {
	return runtime.GOOS == "darwin" || runtime.GOOS == "windows"
}

// GlassUsesOpaqueSurface reports whether desktop accessibility settings call
// for solid glass surfaces and stronger outlines.
func GlassUsesOpaqueSurface(prefs ui.Preferences) bool {
	return prefs.ReduceTransparency || prefs.HighContrast
}

// WindowGlassActive reports whether window translucency is enabled in user
// preferences, backed by a live OS material, and allowed by the current skin
// and desktop accessibility settings.
func WindowGlassActive(prefOn bool) bool {
	c := ui.Current()
	return GlassShellEnabled() && WindowGlassSupported() && prefOn && c != nil && c.Vibrancy().Get() && !GlassUsesOpaqueSurface(c.Preferences())
}

// GlassTextColor keeps semantic text readable over a glass control tint. The
// tint is composited over the menu color unless the caller supplies an opaque
// sample of a different surface, such as a media bar.
func (p Palette) GlassTextColor(fg, bg s.Color) s.Color {
	bg = bg.Over(p.Menu)
	if contrastRatio(fg.Over(bg), bg) >= 4.5 {
		return fg
	}
	ink := readableOn(bg, p.Text, p.Paper, p.Text)
	if contrastRatio(ink.Over(bg), bg) < 4.5 {
		ink = readableOn(bg, ink, s.Hex("#ffffff"), s.Hex("#000000"))
	}
	for mix := float32(0.25); mix < 1; mix += 0.25 {
		col := fg.Mix(ink, mix)
		if contrastRatio(col.Over(bg), bg) >= 4.5 {
			return col
		}
	}
	return ink
}

// GlassOutlineOn supplies a visible edge for an accessibility surface.
func (p Palette) GlassOutlineOn(bg s.Color) s.Color {
	return p.GlassTextColor(p.Text, bg).Alpha(0.65)
}

// GlassColors holds the complete Scheme C Liquid Glass material token set
// for dark and light modes, covering window shell, floating slabs, solid paper,
// floating capsules, glass controls, modals, menus, list selection, and AI inputs.
type GlassColors struct {
	// Outer window shell ground (translucent over OS vibrancy, rich neutral fallback without).
	ShellBG s.Color

	// Floating glass slabs (sidebar, AI panel, floating drawers).
	SlabBG           s.Color
	SlabBorder       s.Color
	SlabTopHighlight s.Color
	SlabShadows      []Shadow

	// Solid paper card hairline border (light mode).
	PaperBorder s.Color

	// Floating titlebar / AI header glass capsules.
	CapsuleBG              s.Color
	CapsuleTint            s.Color
	CapsuleHoverLift       s.Color // tints a titlebar capsule under the pointer
	CapsuleHoverRim        s.Color // hairline rim of a titlebar capsule under the pointer
	CapsuleBorder          s.Color
	CapsuleTopHighlight    s.Color
	CapsuleShadows         []Shadow
	CapsuleActiveBG        s.Color
	CapsuleActiveHighlight s.Color
	CapsuleActiveBorder    s.Color
	CapsuleActiveFG        s.Color
	CapsuleHoverBG         s.Color

	// Glass pill controls on slabs (search field, new note button, footer switcher/settings, secondary buttons).
	ControlBG           s.Color
	ControlHoverBG      s.Color
	ControlBorder       s.Color
	ControlTopHighlight s.Color

	// AI composer glass card & user message bubble.
	AIInputBG             s.Color
	AIInputBorder         s.Color
	AIInputFocusBorder    s.Color
	AIInputTopHighlight   s.Color
	AIUserBubbleBG        s.Color
	AIUserBubbleHighlight s.Color

	// Floating glass overlays (modals, command palette, popovers, menus).
	ModalBG           s.Color
	ModalTint         s.Color
	ModalBorder       s.Color
	ModalTopHighlight s.Color
	ModalShadows      []Shadow

	MenuBG           s.Color
	MenuTint         s.Color // tint over Liquid Glass for menus, popovers and find bars
	MenuBorder       s.Color
	MenuTopHighlight s.Color
	MenuHoverBG      s.Color
	MenuShadows      []Shadow

	// Sidebar & list selection pill on glass slabs.
	ListSelectedBG     s.Color
	ListSelectedBorder s.Color

	// Segmented control glass track & active thumb.
	SegmentTrackBG         s.Color
	SegmentActiveBG        s.Color
	SegmentActiveHighlight s.Color

	// Settings group card over settings canvas.
	SettingsCanvasBG   s.Color
	SettingsCardBG     s.Color
	SettingsCardBorder s.Color
	SettingsRowDivider s.Color

	// Primary solid pill button on glass.
	PrimaryBtnBG      s.Color
	PrimaryBtnHoverBG s.Color
	PrimaryBtnFG      s.Color

	// Backdrop blur radii (DIPs) for shader-backed glass.
	CapsuleBlurRadius float32
	ModalBlurRadius   float32
	MenuBlurRadius    float32
}

// Glass returns the Scheme C Liquid Glass token set for p.
// When vibrancy is true, the window shell and glass slabs let the OS desktop
// material shine through; otherwise they use calibrated opaque-backed tints
// so contrast stays crisp on Linux and with Reduce Transparency.
func (p Palette) Glass(vibrancy bool) GlassColors {
	if p.Dark {
		shellBG := s.Hex("#13151a")
		slabBG := s.RGBA(0x18, 0x1a, 0x20, 0.88)
		if p.SkinRepaintsShell() {
			shellBG = p.Shell
			slabBG = p.Sidebar.Alpha(0.86)
		}
		if vibrancy {
			shellBG = s.RGBA(0x18, 0x19, 0x1c, 0.34)
			slabBG = s.RGBA(0x13, 0x13, 0x13, 0.55)
			if p.SkinRepaintsShell() {
				shellBG = p.Shell.Alpha(0.42)
				slabBG = p.Sidebar.Alpha(0.60)
			}
		}
		if p.SkinRepaintsShell() {
			slabBorder := p.SidebarBorder
			if slabBorder.A == 0 {
				slabBorder = p.Hairline
			}
			return GlassColors{
				ShellBG:                shellBG,
				SlabBG:                 slabBG,
				SlabBorder:             slabBorder,
				SlabTopHighlight:       p.Text.Alpha(0.14),
				SlabShadows:            []Shadow{{0, 8, 24, 0, s.RGBA(0, 0, 0, 0.22)}},
				PaperBorder:            p.Hairline,
				CapsuleBG:              p.Card.Alpha(0.76),
				CapsuleTint:            p.Card.Alpha(0.76),
				CapsuleHoverLift:       p.Text.Alpha(0.055),
				CapsuleHoverRim:        p.Text.Alpha(0.23),
				CapsuleBorder:          p.BtnBorder,
				CapsuleTopHighlight:    p.Text.Alpha(0.14),
				CapsuleShadows:         []Shadow{{0, 2, 10, 0, s.RGBA(0, 0, 0, 0.28)}},
				CapsuleActiveBG:        p.Text.Alpha(0.18),
				CapsuleActiveHighlight: p.Text.Alpha(0.12),
				CapsuleActiveBorder:    s.Transparent,
				CapsuleActiveFG:        p.Text,
				CapsuleHoverBG:         p.Text.Alpha(0.12),
				ControlBG:              p.Card.Alpha(0.74),
				ControlHoverBG:         p.Hover.Over(p.Card).Alpha(0.88),
				ControlBorder:          p.BtnBorder,
				ControlTopHighlight:    p.Text.Alpha(0.12),
				AIInputBG:              p.Card.Alpha(0.80),
				AIInputBorder:          p.BtnBorder,
				AIInputFocusBorder:     p.Text.Alpha(0.24),
				AIInputTopHighlight:    p.Text.Alpha(0.14),
				AIUserBubbleBG:         p.Text.Alpha(0.14),
				AIUserBubbleHighlight:  p.Text.Alpha(0.08),
				ModalBG:                p.Menu.Alpha(0.92),
				ModalTint:              p.Menu.Alpha(0.92),
				ModalBorder:            p.MenuBorder,
				ModalTopHighlight:      p.Text.Alpha(0.14),
				ModalShadows:           []Shadow{{0, 24, 64, 0, s.RGBA(0, 0, 0, 0.48)}},
				MenuBG:                 p.Menu.Alpha(0.96),
				MenuTint:               p.Menu.Alpha(0.78),
				MenuBorder:             p.MenuBorder,
				MenuTopHighlight:       p.Text.Alpha(0.14),
				MenuHoverBG:            p.Text.Alpha(0.12),
				MenuShadows:            []Shadow{{0, 12, 32, 0, s.RGBA(0, 0, 0, 0.42)}},
				ListSelectedBG:         p.Text.Alpha(0.12),
				ListSelectedBorder:     p.Text.Alpha(0.12),
				SegmentTrackBG:         p.Text.Alpha(0.14),
				SegmentActiveBG:        p.Card,
				SegmentActiveHighlight: p.Text.Alpha(0.12),
				SettingsCanvasBG:       p.Paper,
				SettingsCardBG:         darkSettingsCardBG(p),
				SettingsCardBorder:     p.Hairline,
				SettingsRowDivider:     p.Hairline,
				PrimaryBtnBG:           p.Text,
				PrimaryBtnHoverBG:      p.Text.Mix(p.Paper, 0.10),
				PrimaryBtnFG:           p.Paper,
				CapsuleBlurRadius:      14,
				ModalBlurRadius:        24,
				MenuBlurRadius:         18,
			}
		}
		return GlassColors{
			ShellBG:                shellBG,
			SlabBG:                 slabBG,
			SlabBorder:             s.RGBA(0xff, 0xff, 0xff, 0.10),
			SlabTopHighlight:       s.RGBA(0xff, 0xff, 0xff, 0.16),
			SlabShadows:            []Shadow{{0, 8, 24, 0, s.RGBA(0, 0, 0, 0.22)}},
			PaperBorder:            s.RGBA(0xff, 0xff, 0xff, 0.06),
			CapsuleBG:              s.RGBA(0x36, 0x38, 0x3e, 0.62),
			CapsuleTint:            s.RGBA(0x36, 0x38, 0x3e, 0.62),
			CapsuleHoverLift:       s.RGBA(0xff, 0xff, 0xff, 0.055),
			CapsuleHoverRim:        s.RGBA(0xff, 0xff, 0xff, 0.23),
			CapsuleBorder:          s.RGBA(0xff, 0xff, 0xff, 0.12),
			CapsuleTopHighlight:    s.RGBA(0xff, 0xff, 0xff, 0.18),
			CapsuleShadows:         []Shadow{{0, 2, 10, 0, s.RGBA(0, 0, 0, 0.28)}},
			CapsuleActiveBG:        s.RGBA(0xeb, 0xeb, 0xf5, 0.22),
			CapsuleActiveHighlight: s.RGBA(0xff, 0xff, 0xff, 0.14),
			CapsuleActiveBorder:    s.Transparent,
			CapsuleActiveFG:        s.Hex("#ffffff"),
			CapsuleHoverBG:         s.RGBA(0xff, 0xff, 0xff, 0.12),
			ControlBG:              s.RGBA(0x6e, 0x6e, 0x6e, 0.32),
			ControlHoverBG:         s.RGBA(0x82, 0x82, 0x88, 0.42),
			ControlBorder:          s.RGBA(0xff, 0xff, 0xff, 0.10),
			ControlTopHighlight:    s.RGBA(0xff, 0xff, 0xff, 0.16),
			AIInputBG:              s.RGBA(0x6e, 0x6e, 0x6e, 0.34),
			AIInputBorder:          s.RGBA(0xff, 0xff, 0xff, 0.12),
			AIInputFocusBorder:     s.RGBA(0xff, 0xff, 0xff, 0.24),
			AIInputTopHighlight:    s.RGBA(0xff, 0xff, 0xff, 0.18),
			AIUserBubbleBG:         s.RGBA(0xeb, 0xeb, 0xf5, 0.16),
			AIUserBubbleHighlight:  s.RGBA(0xff, 0xff, 0xff, 0.10),
			ModalBG:                s.RGBA(0x20, 0x21, 0x25, 0.90),
			ModalTint:              s.RGBA(0x20, 0x21, 0x25, 0.90),
			ModalBorder:            s.RGBA(0xff, 0xff, 0xff, 0.13),
			ModalTopHighlight:      s.RGBA(0xff, 0xff, 0xff, 0.18),
			ModalShadows:           []Shadow{{0, 24, 64, 0, s.RGBA(0, 0, 0, 0.48)}},
			MenuBG:                 s.RGBA(0x22, 0x23, 0x27, 0.96),
			MenuTint:               s.RGBA(0x22, 0x23, 0x27, 0.72),
			MenuBorder:             s.RGBA(0xff, 0xff, 0xff, 0.13),
			MenuTopHighlight:       s.RGBA(0xff, 0xff, 0xff, 0.18),
			MenuHoverBG:            s.RGBA(0xff, 0xff, 0xff, 0.12),
			MenuShadows:            []Shadow{{0, 12, 32, 0, s.RGBA(0, 0, 0, 0.42)}},
			ListSelectedBG:         s.RGBA(0xff, 0xff, 0xff, 0.12),
			ListSelectedBorder:     s.RGBA(0xff, 0xff, 0xff, 0.12),
			SegmentTrackBG:         s.RGBA(0x6e, 0x6e, 0x6e, 0.28),
			SegmentActiveBG:        s.RGBA(0xeb, 0xeb, 0xf5, 0.22),
			SegmentActiveHighlight: s.RGBA(0xff, 0xff, 0xff, 0.14),
			SettingsCanvasBG:       p.Paper,
			SettingsCardBG:         darkSettingsCardBG(p),
			SettingsCardBorder:     s.RGBA(0xff, 0xff, 0xff, 0.075),
			SettingsRowDivider:     s.RGBA(0xff, 0xff, 0xff, 0.06),
			PrimaryBtnBG:           s.Hex("#ececec"),
			PrimaryBtnHoverBG:      s.Hex("#ffffff"),
			PrimaryBtnFG:           s.Hex("#181818"),
			CapsuleBlurRadius:      14,
			ModalBlurRadius:        24,
			MenuBlurRadius:         18,
		}
	}

	// Light mode Scheme C (calibrated against OceanLight for >= 4.68:1 contrast).
	shellBG := s.Hex("#efefef")
	slabBG := s.RGBA(0xfa, 0xfa, 0xfa, 0.90)
	if p.SkinRepaintsShell() {
		shellBG = p.Shell
		slabBG = p.Sidebar.Alpha(0.90)
	}
	if vibrancy {
		shellBG = s.RGBA(0xf1, 0xf1, 0xf1, 0.46)
		slabBG = s.RGBA(0xfa, 0xfa, 0xfa, 0.80)
		if p.SkinRepaintsShell() {
			shellBG = p.Shell.Alpha(0.50)
			slabBG = p.Sidebar.Alpha(0.80)
		}
	}
	// Settings canvas matches the reading paper so switching workspace ↔ settings
	// keeps one continuous white slab; grouped cards step softly off paper.
	settingsCanvasBG := p.Paper
	settingsCardBG := lightSettingsCardBG(p)
	if p.SkinRepaintsShell() {
		slabBorder := p.SidebarBorder
		if slabBorder.A == 0 {
			slabBorder = p.Hairline
		}
		return GlassColors{
			ShellBG:                shellBG,
			SlabBG:                 slabBG,
			SlabBorder:             slabBorder,
			SlabTopHighlight:       p.Paper.Mix(s.Hex("#ffffff"), 0.45).Alpha(0.72),
			SlabShadows:            []Shadow{{0, 6, 20, 0, s.RGBA(0, 0, 0, 0.07)}},
			PaperBorder:            p.Hairline,
			CapsuleBG:              p.Card.Alpha(0.86),
			CapsuleTint:            p.Card.Alpha(0.86),
			CapsuleHoverLift:       p.Text.Alpha(0.035),
			CapsuleHoverRim:        p.Text.Alpha(0.15),
			CapsuleBorder:          p.BtnBorder,
			CapsuleTopHighlight:    p.Paper.Mix(s.Hex("#ffffff"), 0.50).Alpha(0.80),
			CapsuleShadows:         []Shadow{{0, 1, 3, 0, s.RGBA(0, 0, 0, 0.08)}, {0, 4, 12, 0, s.RGBA(0, 0, 0, 0.05)}},
			CapsuleActiveBG:        p.Text.Alpha(0.07),
			CapsuleActiveHighlight: s.Transparent,
			CapsuleActiveBorder:    p.Text.Alpha(0.07),
			CapsuleActiveFG:        p.Text,
			CapsuleHoverBG:         p.Text.Alpha(0.045),
			ControlBG:              p.Card.Alpha(0.90),
			ControlHoverBG:         p.Paper.Alpha(0.98),
			ControlBorder:          p.BtnBorder,
			ControlTopHighlight:    p.Paper.Mix(s.Hex("#ffffff"), 0.50).Alpha(0.80),
			AIInputBG:              p.Card.Alpha(0.92),
			AIInputBorder:          p.BtnBorder,
			AIInputFocusBorder:     p.Text.Alpha(0.24),
			AIInputTopHighlight:    p.Paper.Mix(s.Hex("#ffffff"), 0.50).Alpha(0.80),
			AIUserBubbleBG:         p.Text.Alpha(0.06),
			AIUserBubbleHighlight:  p.Paper.Mix(s.Hex("#ffffff"), 0.45).Alpha(0.60),
			ModalBG:                p.Menu.Alpha(0.94),
			ModalTint:              p.Menu.Alpha(0.94),
			ModalBorder:            p.MenuBorder,
			ModalTopHighlight:      p.Paper.Mix(s.Hex("#ffffff"), 0.50).Alpha(0.82),
			ModalShadows:           []Shadow{{0, 2, 8, 0, s.RGBA(0, 0, 0, 0.08)}, {0, 16, 40, 0, s.RGBA(0, 0, 0, 0.16)}},
			MenuBG:                 p.Menu.Alpha(0.97),
			MenuTint:               p.Menu.Alpha(0.82),
			MenuBorder:             p.MenuBorder,
			MenuTopHighlight:       p.Paper.Mix(s.Hex("#ffffff"), 0.50).Alpha(0.82),
			MenuHoverBG:            p.Text.Alpha(0.055),
			MenuShadows:            []Shadow{{0, 1, 3, 0, s.RGBA(0, 0, 0, 0.08)}, {0, 8, 24, 0, s.RGBA(0, 0, 0, 0.14)}},
			ListSelectedBG:         p.Text.Alpha(0.065),
			ListSelectedBorder:     p.Text.Alpha(0.06),
			SegmentTrackBG:         p.Text.Alpha(0.07),
			SegmentActiveBG:        p.Paper,
			SegmentActiveHighlight: s.Transparent,
			SettingsCanvasBG:       settingsCanvasBG,
			SettingsCardBG:         settingsCardBG,
			SettingsCardBorder:     p.Hairline,
			SettingsRowDivider:     p.Hairline,
			PrimaryBtnBG:           p.Text,
			PrimaryBtnHoverBG:      p.Text.Mix(p.Paper, 0.14),
			PrimaryBtnFG:           p.Paper,
			CapsuleBlurRadius:      14,
			ModalBlurRadius:        24,
			MenuBlurRadius:         18,
		}
	}
	return GlassColors{
		ShellBG:                shellBG,
		SlabBG:                 slabBG,
		SlabBorder:             s.RGBA(0x11, 0x11, 0x10, 0.08),
		SlabTopHighlight:       s.RGBA(0xff, 0xff, 0xff, 0.78),
		SlabShadows:            []Shadow{{0, 6, 20, 0, s.RGBA(0, 0, 0, 0.07)}},
		PaperBorder:            s.RGBA(0x11, 0x11, 0x10, 0.07),
		CapsuleBG:              s.RGBA(0xff, 0xff, 0xff, 0.82),
		CapsuleTint:            s.RGBA(0xff, 0xff, 0xff, 0.82),
		CapsuleHoverLift:       s.RGBA(0x11, 0x11, 0x10, 0.035),
		CapsuleHoverRim:        s.RGBA(0x11, 0x11, 0x10, 0.15),
		CapsuleBorder:          s.RGBA(0x11, 0x11, 0x10, 0.09),
		CapsuleTopHighlight:    s.RGBA(0xff, 0xff, 0xff, 0.88),
		CapsuleShadows:         []Shadow{{0, 1, 3, 0, s.RGBA(0, 0, 0, 0.08)}, {0, 4, 12, 0, s.RGBA(0, 0, 0, 0.05)}},
		CapsuleActiveBG:        s.RGBA(0x11, 0x11, 0x10, 0.07),
		CapsuleActiveHighlight: s.Transparent,
		CapsuleActiveBorder:    s.RGBA(0, 0, 0, 0.07),
		CapsuleActiveFG:        s.Hex("#111110"),
		CapsuleHoverBG:         s.RGBA(0x11, 0x11, 0x10, 0.045),
		ControlBG:              s.RGBA(0xff, 0xff, 0xff, 0.88),
		ControlHoverBG:         s.RGBA(0xff, 0xff, 0xff, 0.98),
		ControlBorder:          s.RGBA(0x11, 0x11, 0x10, 0.10),
		ControlTopHighlight:    s.RGBA(0xff, 0xff, 0xff, 0.88),
		AIInputBG:              s.RGBA(0xff, 0xff, 0xff, 0.86),
		AIInputBorder:          s.RGBA(0x11, 0x11, 0x10, 0.14),
		AIInputFocusBorder:     s.RGBA(0x11, 0x11, 0x10, 0.24),
		AIInputTopHighlight:    s.RGBA(0xff, 0xff, 0xff, 0.86),
		AIUserBubbleBG:         s.RGBA(0x11, 0x11, 0x10, 0.06),
		AIUserBubbleHighlight:  s.RGBA(0xff, 0xff, 0xff, 0.65),
		ModalBG:                s.RGBA(0xff, 0xff, 0xff, 0.92),
		ModalTint:              s.RGBA(0xff, 0xff, 0xff, 0.92),
		ModalBorder:            s.RGBA(0x11, 0x11, 0x10, 0.10),
		ModalTopHighlight:      s.RGBA(0xff, 0xff, 0xff, 0.88),
		ModalShadows:           []Shadow{{0, 2, 8, 0, s.RGBA(0, 0, 0, 0.08)}, {0, 16, 40, 0, s.RGBA(0, 0, 0, 0.16)}},
		MenuBG:                 s.RGBA(0xff, 0xff, 0xff, 0.97),
		MenuTint:               s.RGBA(0xff, 0xff, 0xff, 0.74),
		MenuBorder:             s.RGBA(0x11, 0x11, 0x10, 0.10),
		MenuTopHighlight:       s.RGBA(0xff, 0xff, 0xff, 0.88),
		MenuHoverBG:            s.RGBA(0x11, 0x11, 0x10, 0.055),
		MenuShadows:            []Shadow{{0, 1, 3, 0, s.RGBA(0, 0, 0, 0.08)}, {0, 8, 24, 0, s.RGBA(0, 0, 0, 0.14)}},
		ListSelectedBG:         s.RGBA(0x11, 0x11, 0x10, 0.065),
		ListSelectedBorder:     s.RGBA(0, 0, 0, 0.06),
		SegmentTrackBG:         s.RGBA(0x11, 0x11, 0x10, 0.07),
		SegmentActiveBG:        s.Hex("#ffffff"),
		SegmentActiveHighlight: s.Transparent,
		SettingsCanvasBG:       settingsCanvasBG,
		SettingsCardBG:         settingsCardBG,
		SettingsCardBorder:     s.RGBA(0x11, 0x11, 0x10, 0.065),
		SettingsRowDivider:     s.RGBA(0x11, 0x11, 0x10, 0.06),
		PrimaryBtnBG:           s.Hex("#111110"),
		PrimaryBtnHoverBG:      s.Hex("#262624"),
		PrimaryBtnFG:           s.Hex("#ffffff"),
		CapsuleBlurRadius:      14,
		ModalBlurRadius:        24,
		MenuBlurRadius:         18,
	}
}

func lightSettingsCardBG(p Palette) s.Color {
	if p.SkinRepaintsShell() {
		if p.CodeBG != p.Paper {
			return p.CodeBG
		}
		return p.Paper.Mix(p.Text, 0.035)
	}
	return s.Hex("#f7f7f6")
}

func darkSettingsCardBG(p Palette) s.Color {
	if p.SkinRepaintsShell() && p.Card != p.Paper {
		return p.Card
	}
	return s.Hex("#222222")
}

// SetWindowGlassAtLaunch records whether the main window was created with a material.
func SetWindowGlassAtLaunch(v bool) { glassAtLaunch.Store(v) }

// WindowGlassNeedsRestart reports whether turning glass on only takes effect after a
// restart: Windows shows a material only in a window created with one.
func WindowGlassNeedsRestart(on bool) bool {
	return runtime.GOOS == "windows" && on && !glassAtLaunch.Load()
}

// GlassGround tints the shell ground over the window material: stock themes stay
// light so the material reads through, skins keep more of their own color.
func (p Palette) GlassGround(ground s.Color) s.Color {
	if p.SkinRepaintsShell() {
		return ground.Alpha(0.45)
	}
	if p.Dark {
		return ground.Alpha(0.28)
	}
	return ground.Alpha(0.16)
}

var glassMaskSolid = s.RGB(0, 0, 0)

func glassMaskStopsFromPx(pts [][2]float32, span float32) []ui.GradientStop {
	if span <= 0 {
		span = 1
	}
	stops := make([]ui.GradientStop, 0, len(pts)+1)
	prevX, prevA := float32(0), pts[0][1]
	for i, pt := range pts {
		x, a := pt[0], pt[1]
		if i > 0 && x <= prevX {
			continue
		}
		if i > 0 && x >= span {
			frac := float32(1)
			if x > prevX {
				frac = (span - prevX) / (x - prevX)
			}
			endA := prevA + (a-prevA)*frac
			stops = append(stops, ui.GradientStop{Color: glassMaskSolid.Alpha(endA), At: 1})
			return stops
		}
		stops = append(stops, ui.GradientStop{Color: glassMaskSolid.Alpha(a), At: x / span})
		prevX, prevA = x, a
	}
	if len(stops) > 0 && stops[len(stops)-1].At < 1 {
		stops = append(stops, ui.GradientStop{Color: glassMaskSolid.Alpha(prevA), At: 1})
	}
	return stops
}

// BrandGlassLayerOpacity returns the sky-wash, artwork-group, and titlebar-spill
// opacities used when compositing the top brand scene band over window glass.
func BrandGlassLayerOpacity(dark, skinChrome bool) (skyScale, artOpacity, spillScale float32) {
	if skinChrome {
		return 0.26, 0.84, 0.86
	}
	if dark {
		return 0.36, 0.92, 0.96
	}
	return 0.32, 0.92, 0.92
}

// BrandGlassVerticalStops returns the vertical alpha-mask stops that dissolve the
// 88px top brand band seamlessly into the frosted shell below without a bottom step.
func BrandGlassVerticalStops() []ui.GradientStop {
	return []ui.GradientStop{
		{Color: glassMaskSolid, At: 0},
		{Color: glassMaskSolid, At: 0.50},
		{Color: glassMaskSolid.Alpha(0.92), At: 0.64},
		{Color: glassMaskSolid.Alpha(0.66), At: 0.76},
		{Color: glassMaskSolid.Alpha(0.30), At: 0.87},
		{Color: glassMaskSolid.Alpha(0.08), At: 0.95},
		{Color: s.Transparent, At: 1},
	}
}

// BrandGlassHorizontalSkyStops returns horizontal alpha-mask stops that blend the
// brand sky wash across the sidebar edge into the translucent titlebar.
func BrandGlassHorizontalSkyStops(artW, bandW float32) []ui.GradientStop {
	if artW <= 0 {
		return glassMaskStopsFromPx([][2]float32{
			{0, 1},
			{60, 0.90},
			{180, 0.38},
			{320, 0},
		}, bandW)
	}
	return glassMaskStopsFromPx([][2]float32{
		{0, 1},
		{max(artW-60, 0), 0.95},
		{max(artW-10, 0), 0.78},
		{artW + 70, 0.44},
		{artW + 190, 0.14},
		{artW + 320, 0},
	}, bandW)
}

// BrandGlassHorizontalArtStops returns horizontal alpha-mask stops that feather the
// sidebar landscape smoothly past artW into the titlebar without a hard vertical cut.
func BrandGlassHorizontalArtStops(artW, boxW float32) []ui.GradientStop {
	return glassMaskStopsFromPx([][2]float32{
		{0, 1},
		{max(artW-56, 0), 1},
		{max(artW-30, 0), 0.72},
		{max(artW-8, 0), 0.36},
		{artW + 10, 0.10},
		{boxW, 0},
	}, boxW)
}

// GlassScrollEdgeMask returns a vertical edge-fade mask for scrollable sidebar lists
// over translucent glass when content overflows past the top or bottom edge.
func GlassScrollEdgeMask(topFade, botFade bool, height float32) (ui.LinearGradient, bool) {
	if (!topFade && !botFade) || height <= 24 {
		return ui.LinearGradient{}, false
	}
	edge := min(float32(14), height*0.25) / height
	stops := make([]ui.GradientStop, 0, 4)
	if topFade {
		stops = append(stops,
			ui.GradientStop{Color: s.Transparent, At: 0},
			ui.GradientStop{Color: glassMaskSolid, At: edge},
		)
	} else {
		stops = append(stops, ui.GradientStop{Color: glassMaskSolid, At: 0})
	}
	if botFade {
		stops = append(stops,
			ui.GradientStop{Color: glassMaskSolid, At: 1 - edge},
			ui.GradientStop{Color: s.Transparent, At: 1},
		)
	} else {
		stops = append(stops, ui.GradientStop{Color: glassMaskSolid, At: 1})
	}
	return ui.LinearGradient{Angle: 180, Stops: stops}, true
}

// ScrollEdgeMaskX is the horizontal edge-fade mask of a sideways-scrolling strip:
// content melts out toward each side that still has more to scroll to.
func ScrollEdgeMaskX(leftFade, rightFade bool, width, edgeW float32) (ui.LinearGradient, bool) {
	if (!leftFade && !rightFade) || width <= edgeW*3 {
		return ui.LinearGradient{}, false
	}
	edge := edgeW / width
	stops := make([]ui.GradientStop, 0, 4)
	if leftFade {
		stops = append(stops, ui.GradientStop{Color: s.Transparent, At: 0}, ui.GradientStop{Color: glassMaskSolid, At: edge})
	} else {
		stops = append(stops, ui.GradientStop{Color: glassMaskSolid, At: 0})
	}
	if rightFade {
		stops = append(stops, ui.GradientStop{Color: glassMaskSolid, At: 1 - edge}, ui.GradientStop{Color: s.Transparent, At: 1})
	} else {
		stops = append(stops, ui.GradientStop{Color: glassMaskSolid, At: 1})
	}
	return ui.LinearGradient{Angle: 90, Stops: stops}, true
}
