package ui

import (
	"block/internal/theme"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

func applyThemeShadows(el ui.Element, shadows []theme.Shadow) ui.Element {
	for _, s := range shadows {
		el.Shadow(s.X, s.Y, s.Blur, s.Spread, s.Color)
	}
	return el
}

// frostedMaterial composites a real backdrop Gaussian blur with a translucent
// frosted tint fill so modals, menus, drawers, and capsules stay legible over
// vivid photos or dense text while preserving real backdrop blur.
type frostedMaterial struct {
	blur  float32
	tint  ui.Color
	solid ui.Color
}

func (m frostedMaterial) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	if box.W <= 0 || box.H <= 0 {
		return
	}
	if p.Preferences().ReduceTransparency {
		col := m.solid
		if col.A == 0 {
			col = m.tint
			col.A = 255
		}
		p.FillRadii(box, radii, col)
		return
	}
	if m.blur > 0 {
		glass.Blur{Radius: m.blur}.PaintMaterial(p, box, radii)
	}
	if m.tint.A > 0 {
		p.FillRadii(box, radii, m.tint)
	}
}

// FloatingKind identifies the visual tier of a floating overlay surface.
type FloatingKind uint8

const (
	FloatingTooltip FloatingKind = iota
	FloatingMenu
	FloatingPopover
	FloatingFindBar
	FloatingModal
	FloatingDrawer
	FloatingLightboxCard
)

func applyFrostedSurface(el ui.Element, radius, blur float32, tint, solid, border, topHighlight ui.Color, shadows []theme.Shadow, clip bool) ui.Element {
	el.Radius(radius).
		Material(frostedMaterial{blur: blur, tint: tint, solid: solid}).
		Border(0.5, border)
	if clip {
		el.Clip()
	}
	if topHighlight.A > 0 {
		el.InsetShadow(0, 1, 0, 0, topHighlight)
	}
	return applyThemeShadows(el, shadows)
}

// FloatingSurface is the single entry point for styling floating overlays
// (tooltips, menus, popovers, find bars, modals, drawers, and lightbox cards).
// In Liquid Glass mode it applies frosted backdrop blur + calibrated theme
// tokens; in classic solid mode it applies solid palette fills, borders, and
// elevation shadows.
func FloatingSurface(el ui.Element, kind FloatingKind) ui.Element {
	pal := theme.Ocean()
	if kind == FloatingLightboxCard {
		el.Radius(theme.RadiusXL).Background(pal.Menu).Border(1, pal.MenuBorder)
		return Elevate(el, theme.ElevationDialog)
	}
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		switch kind {
		case FloatingTooltip:
			// Frosted like menus: a refracting bezel on a short text bubble bends
			// whatever is underneath into a smeared band along its bottom edge.
			return applyFrostedSurface(el, theme.RadiusMenuG, g.MenuBlurRadius, g.MenuBG, pal.TooltipBG, g.MenuBorder, g.MenuTopHighlight, g.MenuShadows, true)
		case FloatingModal:
			return GlassModalSurface(el)
		case FloatingDrawer:
			return GlassDrawerSurface(el)
		default:
			return GlassMenuSurface(el)
		}
	}
	switch kind {
	case FloatingTooltip:
		el.Radius(theme.RadiusLG).Background(pal.TooltipBG).Clip()
		return Elevate(el, theme.ElevationPopover)
	case FloatingMenu:
		el.Radius(theme.RadiusXL).Background(pal.Menu).Border(1, pal.MenuBorder)
		return Elevate(el, theme.ElevationPopover)
	case FloatingPopover:
		el.Radius(theme.RadiusLG).Background(pal.Menu).Border(1, pal.MenuBorder)
		return Elevate(el, theme.ElevationPopover)
	case FloatingFindBar:
		el.Radius(theme.RadiusXL).Background(pal.Menu).Border(theme.FindBarBorderWidth, pal.MenuBorder)
		return Elevate(el, theme.ElevationPopover)
	case FloatingModal:
		el.Radius(theme.ModalRadius).Background(pal.Menu)
		return Elevate(el, theme.ElevationDialog)
	case FloatingDrawer:
		el.Radius(theme.ModalRadius).Background(pal.Menu).Clip()
		return Elevate(el, theme.ElevationDialog)
	default:
		el.Radius(theme.RadiusLG).Background(pal.Menu)
		return Elevate(el, theme.ElevationPopover)
	}
}

// GlassSlabSurface styles el as a Scheme C floating glass slab (sidebar, AI panel,
// docked settings sidebar) with 18px radius, translucent tint, hairline edge,
// top specular highlight, and elevation shadow.
func GlassSlabSurface(el ui.Element, vibrancy bool) ui.Element {
	g := theme.Ocean().Glass(vibrancy)
	el.Radius(theme.RadiusSlab).Background(g.SlabBG).Border(0.5, g.SlabBorder).Clip()
	if g.SlabTopHighlight.A > 0 {
		el.InsetShadow(0, 1, 0, 0, g.SlabTopHighlight)
	}
	return applyThemeShadows(el, g.SlabShadows)
}

// GlassDrawerSurface styles el as a floating glass drawer hovering over paper content
// (narrow sidebar drawer, edge-summoned sidebar/AI card, AI history drawer) with
// frosted backdrop blur + calibrated tint, 18px radius, top specular rim, and dialog elevation.
func GlassDrawerSurface(el ui.Element) ui.Element {
	pal := theme.Ocean()
	g := pal.Glass(false)
	return applyFrostedSurface(el, theme.RadiusSlab, g.ModalBlurRadius, g.ModalBG, pal.Menu, g.ModalBorder, g.ModalTopHighlight, g.ModalShadows, true)
}

// GlassCapsuleSurface styles el as a Scheme C floating 36px Liquid Glass capsule
// (titlebar nav, tab strip, action cluster, AI panel header actions).
// It uses the system-measured Liquid Glass shader (bezel refraction and rim
// light), not a tinted blur, so content scrolling underneath bends through it.
func GlassCapsuleSurface(el ui.Element) ui.Element {
	g := theme.Ocean().Glass(false)
	el.Height(theme.GlassCapsuleHeight).Radius(theme.RadiusPill).Material(glass.Glass{})
	return applyThemeShadows(el, g.CapsuleShadows)
}

// GlassControlSurface styles el as a pill-shaped glass control sitting on a glass slab
// (sidebar search field, new note button, notebook switcher, settings icon button).
func GlassControlSurface(el ui.Element, hovered, pressed, active bool) ui.Element {
	pal := theme.Ocean()
	g := pal.Glass(false)
	bg := g.ControlBG
	if active {
		bg = g.CapsuleActiveBG
	} else if hovered || pressed {
		bg = g.ControlHoverBG
	}
	el.Radius(theme.RadiusPill).Background(bg).Border(0.5, g.ControlBorder)
	if g.ControlTopHighlight.A > 0 {
		el.InsetShadow(0, 1, 0, 0, g.ControlTopHighlight)
	}
	return el
}

// GlassModalSurface styles el as a Scheme C floating glass modal dialog (18px radius,
// frosted backdrop blur + calibrated tint, specular top rim, and deep dialog shadow).
func GlassModalSurface(el ui.Element) ui.Element {
	pal := theme.Ocean()
	g := pal.Glass(false)
	return applyFrostedSurface(el, theme.RadiusSlab, g.ModalBlurRadius, g.ModalBG, pal.Menu, g.ModalBorder, g.ModalTopHighlight, g.ModalShadows, false)
}

// GlassMenuSurface styles el as a Scheme C floating glass menu or popover (14px radius,
// frosted backdrop blur + calibrated tint, hairline border, top rim highlight, and popover shadow).
func GlassMenuSurface(el ui.Element) ui.Element {
	pal := theme.Ocean()
	g := pal.Glass(false)
	return applyFrostedSurface(el, theme.RadiusMenuG, g.MenuBlurRadius, g.MenuBG, pal.Menu, g.MenuBorder, g.MenuTopHighlight, g.MenuShadows, false)
}

// GlassAIInputSurface styles the AI composer box as a Scheme C 18px glass card.
func GlassAIInputSurface(el ui.Element, focused bool) ui.Element {
	g := theme.Ocean().Glass(false)
	bd := g.AIInputBorder
	if focused {
		bd = g.AIInputFocusBorder
	}
	el.Radius(theme.RadiusSlab).Background(g.AIInputBG).Border(0.5, bd)
	if g.AIInputTopHighlight.A > 0 {
		el.InsetShadow(0, 1, 0, 0, g.AIInputTopHighlight)
	}
	return el
}

// GlassUserBubbleSurface styles an AI user message bubble on a glass slab.
func GlassUserBubbleSurface(el ui.Element) ui.Element {
	g := theme.Ocean().Glass(false)
	el.Radius(theme.RadiusSlab).Background(g.AIUserBubbleBG)
	if g.AIUserBubbleHighlight.A > 0 {
		el.InsetShadow(0, 1, 0, 0, g.AIUserBubbleHighlight)
	}
	return el
}

// GlassListSelectedSurface highlights a selected row inside a glass slab.
func GlassListSelectedSurface(el ui.Element) ui.Element {
	g := theme.Ocean().Glass(false)
	el.Radius(theme.RadiusListG).Background(g.ListSelectedBG).Border(0.5, g.ListSelectedBorder)
	return el
}

// GroupCardSurface styles el as a Liquid Glass grouped block: one solid card per
// group of related rows, floating on the page ground with theme.GlassGroupGap
// between neighbours so the ground shows through as breathing room. Content
// stays solid (glass is reserved for floating layers); callers set padding.
// In classic solid shell mode it is a no-op.
func GroupCardSurface(el ui.Element) ui.Element {
	if !theme.GlassShellEnabled() {
		return el
	}
	g := theme.Ocean().Glass(false)
	el.Radius(theme.RadiusMenuG).Background(g.SettingsCardBG).Border(0.5, g.SettingsCardBorder)
	return el
}

// GlassTopScrollEdge returns a soft macOS-style scroll edge overlay element that
// fades scrolling paper content gently underneath floating titlebar capsules.
func GlassTopScrollEdge(c *ui.Context, key string, bg ui.Color) ui.Element {
	return ui.Box(c.Key(key)).Absolute().Left(0).Top(0).Right(0).
		Height(theme.GlassTopOverlayClear + theme.Space8).
		ZIndex(4).
		IgnoreInput(true).
		Material(glass.ScrollEdge{Background: bg})
}

// GlassBottomScrollEdge returns a soft macOS-style scroll edge overlay element
// that fades scrolling content gently above a floating bottom bar or footer.
func GlassBottomScrollEdge(c *ui.Context, key string, bg ui.Color, height float32) ui.Element {
	if height <= 0 {
		height = theme.GlassTopOverlayClear + theme.Space12
	}
	return ui.Box(c.Key(key)).Absolute().Left(0).Bottom(0).Right(0).
		Height(height).
		IgnoreInput(true).
		Material(glass.ScrollEdge{Bottom: true, Background: bg})
}

// Elevate applies the shared shadow stack for level to el.
func Elevate(el ui.Element, level theme.Elevation) ui.Element {
	for _, s := range theme.Ocean().Shadows(level) {
		el.Shadow(s.X, s.Y, s.Blur, s.Spread, s.Color)
	}
	return el
}

// ElevateSubtle applies the lightest settings elevation tier (active sidebar
// rows, active segmented control thumb) to el.
func ElevateSubtle(el ui.Element) ui.Element {
	for _, s := range theme.Ocean().SettingsSubtleShadows() {
		el.Shadow(s.X, s.Y, s.Blur, s.Spread, s.Color)
	}
	return el
}

// ApplyInputFocusHalo applies the ~3px translucent accent outer ring to a
// focused text input.
func ApplyInputFocusHalo(el ui.Element) ui.Element {
	for _, s := range theme.Ocean().InputFocusHalo() {
		el.Shadow(s.X, s.Y, s.Blur, s.Spread, s.Color)
	}
	return el
}

// ApplyUIFontFeatures attaches theme.UIFontFeatures() (plus any extra tags such
// as "tnum") to el. When the combined feature list is empty it is a no-op so an
// empty call never wipes inherited features.
func ApplyUIFontFeatures(el ui.Element, extra ...string) ui.Element {
	base := theme.UIFontFeatures()
	if len(base) == 0 && len(extra) == 0 {
		return el
	}
	if len(extra) == 0 {
		el.FontFeatures(base...)
		return el
	}
	if len(base) == 0 {
		el.FontFeatures(extra...)
		return el
	}
	merged := make([]string, 0, len(base)+len(extra))
	merged = append(merged, base...)
	merged = append(merged, extra...)
	el.FontFeatures(merged...)
	return el
}

// ElevateLightboxPopover applies the dark lightbox popover shadows to el.
func ElevateLightboxPopover(el ui.Element) ui.Element {
	for _, s := range theme.Ocean().LightboxPopoverShadows() {
		el.Shadow(s.X, s.Y, s.Blur, s.Spread, s.Color)
	}
	return el
}

// CardSurface styles el as an Ocean Paper card surface (14px subtle-bordered card
// in Liquid Glass mode, borderless card in classic solid mode).
func CardSurface(el ui.Element) ui.Element {
	pal := theme.Ocean()
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		el.Padding(theme.CardPadY, theme.CardPadX, theme.CardPadY, theme.CardPadX).Gap(theme.CardGap).
			Radius(theme.RadiusMenuG).Background(g.SettingsCardBG).Border(0.5, g.SettingsCardBorder)
		return el
	}
	el.Padding(theme.CardPadY, theme.CardPadX, theme.CardPadY, theme.CardPadX).Gap(theme.CardGap).
		Radius(theme.RadiusLG).Background(pal.Card)
	return el
}

// Card renders a full-width card column holding children.
func Card(c *ui.Context, children func()) ui.Element {
	return CardSurface(ui.Column(c).FillWidth().MinWidth(0)).Children(children)
}

// PopoverSurface styles el as a floating popover (link card, image menu,
// comment composer): frosted glass menu in Liquid Glass mode, solid card in solid mode.
func PopoverSurface(el ui.Element) ui.Element {
	el.Transition(PopupTransition())
	ApplyUIFontFeatures(el)
	return FloatingSurface(el, FloatingPopover)
}

// FocusedPopoverSurface styles el as a focused floating input popover.
func FocusedPopoverSurface(el ui.Element) ui.Element {
	el.Transition(PopupTransition())
	ApplyUIFontFeatures(el)
	return FloatingSurface(el, FloatingPopover)
}
