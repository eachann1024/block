package ui

import (
	"sync"
	"time"

	"block/internal/theme"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	webViewHoleMu   sync.RWMutex
	webViewHoleRect ui.Rect
)

// SetWebViewHole records the active native WebView hole bounds in window DIPs
// so shader-backed glass floating above a WebView avoids sampling the hole's
// transparent black pixels and turning muddy gray.
func SetWebViewHole(r ui.Rect) {
	webViewHoleMu.Lock()
	webViewHoleRect = r
	webViewHoleMu.Unlock()
}

// ClearWebViewHoles clears the recorded WebView hole when no WebView is visible.
func ClearWebViewHoles() {
	webViewHoleMu.Lock()
	webViewHoleRect = ui.Rect{}
	webViewHoleMu.Unlock()
}

func overlapsWebViewHole(box ui.Rect) bool {
	webViewHoleMu.RLock()
	hole := webViewHoleRect
	webViewHoleMu.RUnlock()
	if hole.W <= 0 || hole.H <= 0 || box.W <= 0 || box.H <= 0 {
		return false
	}
	const pad float32 = 4
	return box.X < hole.X+hole.W+pad &&
		box.X+box.W > hole.X-pad &&
		box.Y < hole.Y+hole.H+pad &&
		box.Y+box.H > hole.Y-pad
}

func applyThemeShadows(el ui.Element, shadows []theme.Shadow, topHighlight ...style.Color) ui.Element {
	if attr := ThemeBoxShadows(shadows, topHighlight...); attr != (style.Attr{}) {
		el.Style(attr)
	}
	return el
}

type materialAttacher interface {
	AttachMaterial(el ui.Element) ui.Material
}

// glassSurfaceMaterial paints a tint and optional backdrop effect as one fill.
type glassSurfaceMaterial struct {
	effect        ui.Material
	tint          style.Color
	solid         style.Color
	webViewBG     style.Color
	accessibleRim style.Color
}

func (m glassSurfaceMaterial) AttachMaterial(e ui.Element) ui.Material {
	if a, ok := m.effect.(materialAttacher); ok {
		m.effect = a.AttachMaterial(e)
	}
	return m
}

func (m glassSurfaceMaterial) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	if box.W <= 0 || box.H <= 0 {
		return
	}
	if theme.GlassUsesOpaqueSurface(p.Preferences()) {
		p.FillRadii(box, radii, m.solid)
		p.Border(box, m.accessibleRim, theme.GlassAccessibleBorderWidth, radii[0])
		return
	}
	if m.effect != nil && m.webViewBG.A > 0 && overlapsWebViewHole(box) {
		p.FillRadii(box, radii, m.webViewBG)
		return
	}
	if m.effect != nil {
		m.effect.PaintMaterial(p, box, radii)
	}
	if m.tint.A > 0 {
		p.FillRadii(box, radii, m.tint)
	}
}

func glassSurfaceFill(el ui.Element, effect ui.Material, tint, solid style.Color) ui.Element {
	return glassSurfaceFillWithFallback(el, effect, tint, solid, style.Transparent)
}

func glassSurfaceFillWithFallback(el ui.Element, effect ui.Material, tint, solid, webViewBG style.Color) ui.Element {
	solid.A = 255
	return el.Material(glassSurfaceMaterial{
		effect: effect, tint: tint, solid: solid, webViewBG: webViewBG,
		accessibleRim: theme.Ocean().GlassOutlineOn(solid),
	})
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
	FloatingMediaChrome
	FloatingMediaToolbar
	FloatingMediaTooltip
)

func applyFrostedSurface(el ui.Element, radius, blur float32, tint, solid, border, topHighlight style.Color, shadows []theme.Shadow, clip bool) ui.Element {
	return applyGlassSurface(el, radius, glass.Blur{Radius: blur}, tint, solid, tint, border, topHighlight, shadows, clip)
}

func applyLiquidSurface(el ui.Element, radius float32, g theme.GlassColors, solid style.Color) ui.Element {
	return applyGlassSurface(el, radius, glass.Glass{}, g.MenuTint, solid, g.MenuBG, g.MenuBorder, style.Transparent, g.MenuShadows, false)
}

func applyGlassSurface(el ui.Element, radius float32, effect ui.Material, tint, solid, webViewBG, border, topHighlight style.Color, shadows []theme.Shadow, clip bool) ui.Element {
	attrs := []style.Attr{
		style.Radius(radius),
		style.BorderWidth(theme.GlassBorderWidth),
		style.BorderColor(border),
	}
	if clip {
		attrs = append(attrs, style.Overflow(style.Clip))
	}
	if sh := ThemeBoxShadows(shadows, topHighlight); sh != (style.Attr{}) {
		attrs = append(attrs, sh)
	}
	glassSurfaceFillWithFallback(el, effect, tint, solid, webViewBG).Style(attrs...)
	return el
}

// FloatingSurface is the single entry point for styling floating overlays.
func FloatingSurface(el ui.Element, kind FloatingKind) ui.Element {
	pal := theme.Ocean()
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		switch kind {
		case FloatingTooltip:
			return applyFrostedSurface(el, MenuPx(theme.RadiusMenuG), g.MenuBlurRadius, g.MenuBG, pal.TooltipBG, g.MenuBorder, g.MenuTopHighlight, g.MenuShadows, true)
		case FloatingMenu, FloatingPopover:
			return applyLiquidSurface(el, MenuPx(theme.RadiusMenuG), g, pal.Menu)
		case FloatingModal, FloatingDrawer, FloatingLightboxCard:
			return applyFrostedSurface(el, theme.RadiusSlab, g.ModalBlurRadius, g.ModalBG, pal.Menu, g.ModalBorder, g.ModalTopHighlight, g.ModalShadows, kind == FloatingDrawer)
		case FloatingMediaChrome:
			return applyFrostedSurface(el, theme.RadiusSlab, g.MenuBlurRadius, pal.LightboxChromeBG(), pal.LightboxPopoverBG(), pal.LightboxChromeBorder(), style.Transparent, pal.LightboxPopoverShadows(), false)
		case FloatingMediaToolbar:
			el.Style(style.Height(theme.GlassCapsuleHeight))
			return applyFrostedSurface(el, theme.RadiusPill, g.MenuBlurRadius, pal.LightboxChromeBG(), pal.LightboxPopoverBG(), pal.LightboxChromeBorder(), style.Transparent, g.CapsuleShadows, false)
		case FloatingMediaTooltip:
			return applyFrostedSurface(el, theme.RadiusMenuG, g.MenuBlurRadius, pal.LightboxPopoverBG(), pal.LightboxPopoverBG(), pal.LightboxChromeBorder(), style.Transparent, pal.LightboxPopoverShadows(), true)
		default:
			return applyLiquidSurface(el, theme.RadiusMenuG, g, pal.Menu)
		}
	}
	switch kind {
	case FloatingLightboxCard:
		el.Style(style.Radius(theme.RadiusXL), style.Background(pal.Menu), style.BorderWidth(1), style.BorderColor(pal.MenuBorder))
		return Elevate(el, theme.ElevationDialog)
	case FloatingMediaChrome, FloatingMediaToolbar:
		el.Style(style.Radius(theme.RadiusXL), style.Background(pal.LightboxChromeBG()), style.BorderWidth(1), style.BorderColor(pal.LightboxChromeBorder()))
		return ElevateLightboxPopover(el)
	case FloatingMediaTooltip:
		el.Style(style.Radius(theme.RadiusLG), style.Background(pal.LightboxPopoverBG()), style.BorderWidth(1), style.BorderColor(pal.LightboxChromeBorder()), style.Overflow(style.Clip))
		return ElevateLightboxPopover(el)
	case FloatingTooltip:
		el.Style(style.Radius(MenuPx(theme.RadiusLG)), style.Background(pal.TooltipBG), style.Overflow(style.Clip))
		return Elevate(el, theme.ElevationPopover)
	case FloatingMenu:
		el.Style(style.Radius(MenuPx(theme.RadiusXL)), style.Background(pal.Menu), style.BorderWidth(1), style.BorderColor(pal.MenuBorder))
		return Elevate(el, theme.ElevationPopover)
	case FloatingPopover:
		el.Style(style.Radius(MenuPx(theme.RadiusLG)), style.Background(pal.Menu), style.BorderWidth(1), style.BorderColor(pal.MenuBorder))
		return Elevate(el, theme.ElevationPopover)
	case FloatingFindBar:
		el.Style(style.Radius(theme.RadiusXL), style.Background(pal.Menu), style.BorderWidth(theme.FindBarBorderWidth), style.BorderColor(pal.MenuBorder))
		return Elevate(el, theme.ElevationPopover)
	case FloatingModal:
		el.Style(style.Radius(theme.ModalRadius), style.Background(pal.Menu))
		return Elevate(el, theme.ElevationDialog)
	case FloatingDrawer:
		el.Style(style.Radius(theme.ModalRadius), style.Background(pal.Menu), style.Overflow(style.Clip))
		return Elevate(el, theme.ElevationDialog)
	default:
		el.Style(style.Radius(theme.RadiusLG), style.Background(pal.Menu))
		return Elevate(el, theme.ElevationPopover)
	}
}

// GlassSlabSurface styles el as a Scheme C floating glass slab.
func GlassSlabSurface(el ui.Element, vibrancy bool) ui.Element {
	pal := theme.Ocean()
	g := pal.Glass(vibrancy)
	glassSurfaceFill(el, nil, g.SlabBG, pal.Sidebar).Style(
		style.Radius(theme.RadiusSlab),
		style.Overflow(style.Clip),
		ThemeBoxShadows(g.SlabShadows, g.SlabTopHighlight),
	)
	return el
}

// GlassDrawerSurface is the compatibility wrapper for floating drawers.
func GlassDrawerSurface(el ui.Element) ui.Element {
	return FloatingSurface(el, FloatingDrawer)
}

// GlassCapsuleSurface styles titlebar and panel capsules with refracting glass.
func GlassCapsuleSurface(el ui.Element) ui.Element {
	pal := theme.Ocean()
	g := pal.Glass(false)
	glassSurfaceFillWithFallback(el, glass.Glass{Tint: g.CapsuleTint}, style.Transparent, pal.Menu, g.MenuBG).Style(
		style.Height(theme.GlassCapsuleHeight),
		style.Radius(theme.RadiusPill),
		ThemeBoxShadows(g.CapsuleShadows),
	)
	return el
}

const toolbarCapsuleHoverDur = 120 * time.Millisecond

type toolbarCapsuleHover struct {
	hovered      bool
	from, target float32
	at           time.Time
}

func (h *toolbarCapsuleHover) value(now time.Time) float32 {
	k := float32(now.Sub(h.at)) / float32(toolbarCapsuleHoverDur)
	if k >= 1 || h.at.IsZero() {
		return h.target
	}
	k = max(k, 0)
	return h.from + (h.target-h.from)*k*(2-k)
}

type hoverGlassMaterial struct {
	glass     ui.Material
	lift, rim style.Color
	soft      bool // 胶囊里是输入框时只留很淡的悬停反馈
	st        *toolbarCapsuleHover
}

func (m hoverGlassMaterial) AttachMaterial(e ui.Element) ui.Material {
	if a, ok := m.glass.(materialAttacher); ok {
		m.glass = a.AttachMaterial(e)
	}
	st := &toolbarCapsuleHover{}
	m.st = st
	e.OnHover(func(in bool) {
		st.hovered = in
		e.Repaint()
	})
	return m
}

func (m hoverGlassMaterial) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	if m.glass != nil {
		m.glass.PaintMaterial(p, box, radii)
	}
	if m.st == nil {
		return
	}
	now := p.Now()
	target := float32(0)
	if m.st.hovered {
		target = 1
	}
	if target != m.st.target {
		m.st.from, m.st.target, m.st.at = m.st.value(now), target, now
	}
	hover := m.st.value(now)
	if hover != m.st.target {
		p.RepaintNext()
	}
	if hover <= 0 {
		return
	}
	if m.soft {
		hover *= 0.35
	}
	p.FillRadii(box, radii, m.lift.Alpha(hover))
	p.Border(box, m.rim.Alpha(hover), 1, radii[0])
}

// GlassToolbarCapsuleSurface styles the window titlebar's capsules.
func GlassToolbarCapsuleSurface(el ui.Element) ui.Element {
	return glassToolbarCapsuleSurface(el, false)
}

// GlassToolbarFieldCapsuleSurface is the titlebar capsule that itself serves
// as a text field: hovering only lifts it slightly instead of whitening it.
func GlassToolbarFieldCapsuleSurface(el ui.Element) ui.Element {
	return glassToolbarCapsuleSurface(el, true)
}

func glassToolbarCapsuleSurface(el ui.Element, soft bool) ui.Element {
	pal := theme.Ocean()
	g := pal.Glass(false)
	glassSurfaceFillWithFallback(el, hoverGlassMaterial{
		glass: glass.Glass{Tint: g.CapsuleTint},
		lift:  g.CapsuleHoverLift,
		rim:   g.CapsuleHoverRim,
		soft:  soft,
	}, style.Transparent, pal.Menu, g.MenuBG).Style(
		style.Height(theme.GlassCapsuleHeight),
		style.Radius(theme.RadiusPill),
		ThemeBoxShadows(g.CapsuleShadows),
	)
	return el
}

func glassControlBackground(g theme.GlassColors, hovered, pressed, active bool) style.Color {
	switch {
	case active || pressed:
		return g.CapsuleActiveBG
	case hovered:
		return g.ControlHoverBG
	default:
		return g.ControlBG
	}
}

func glassGhostBackground(g theme.GlassColors, hovered, pressed, active bool) style.Color {
	if !hovered && !pressed && !active {
		return style.Transparent
	}
	if pressed || active {
		return g.CapsuleActiveBG
	}
	return g.MenuHoverBG
}

func glassControlColorAttrs(pal theme.Palette, prefs ui.Preferences, bg, border style.Color) style.Attr {
	borderWidth := theme.GlassBorderWidth
	if theme.GlassUsesOpaqueSurface(prefs) {
		if bg.A > 0 {
			bg = bg.Over(pal.Card)
			bg.A = 255
		}
		if border.A > 0 {
			border = pal.GlassOutlineOn(bg)
			borderWidth = theme.GlassAccessibleBorderWidth
		}
	}
	var attrs []style.Attr
	if bg.A > 0 {
		attrs = append(attrs, style.Background(bg))
	}
	if border.A > 0 {
		attrs = append(attrs, style.BorderWidth(borderWidth), style.BorderColor(border))
	}
	return style.Of(attrs...)
}

func applyGlassControlColors(el ui.Element, pal theme.Palette, prefs ui.Preferences, bg, border style.Color) ui.Element {
	if attr := glassControlColorAttrs(pal, prefs, bg, border); attr != (style.Attr{}) {
		el.Style(attr)
	}
	return el
}

func glassControlFocus(el ui.Element, pal theme.Palette, bg style.Color) ui.Element {
	return el.FocusRing(true).FocusRingOffset(-theme.Space2).FocusRingColor(pal.GlassTextColor(pal.Accent, bg))
}

func glassToneBackground(tone style.Color, hovered, pressed bool) style.Color {
	switch {
	case pressed:
		return tone.Alpha(0.22)
	case hovered:
		return tone.Alpha(0.16)
	default:
		return tone.Alpha(0.11)
	}
}

// GlassControlSurface styles a pill control on a sidebar or panel slab.
func GlassControlSurface(el ui.Element, hovered, pressed, active bool) ui.Element {
	pal := theme.Ocean()
	g := pal.Glass(false)
	bg := glassControlBackground(g, hovered, pressed, active)
	attrs := []style.Attr{
		style.Radius(theme.RadiusPill),
		style.BorderWidth(theme.GlassBorderWidth),
		style.BorderColor(g.ControlBorder),
	}
	if g.ControlTopHighlight.A > 0 {
		attrs = append(attrs, style.Shadow(style.BoxShadow{X: 0, Y: 1, Color: g.ControlTopHighlight, Inset: true}))
	}
	glassSurfaceFill(el, nil, bg, bg.Over(pal.Sidebar)).Style(attrs...)
	glassControlFocus(el, pal, bg)
	return el
}

// GlassBareControlSurface is GlassControlSurface without its outline.
func GlassBareControlSurface(el ui.Element, hovered, pressed, active, ghost bool) ui.Element {
	pal := theme.Ocean()
	g := pal.Glass(false)
	solidBG := glassControlBackground(g, hovered, pressed, active)
	bg := solidBG
	if ghost {
		bg = glassGhostBackground(g, hovered, pressed, active)
	}
	glassSurfaceFill(el, nil, bg, solidBG.Over(pal.Sidebar)).Style(style.Radius(theme.RadiusPill))
	glassControlFocus(el, pal, bg)
	return el
}

// GlassModalSurface is the compatibility wrapper for floating modal dialogs.
func GlassModalSurface(el ui.Element) ui.Element {
	return FloatingSurface(el, FloatingModal)
}

// GlassMenuSurface is the compatibility wrapper for floating menus and popovers.
func GlassMenuSurface(el ui.Element) ui.Element {
	return FloatingSurface(el, FloatingMenu)
}

// GlassAIInputSurface styles the AI composer box as a Scheme C 18px glass card.
func GlassAIInputSurface(el ui.Element, focused bool) ui.Element {
	pal := theme.Ocean()
	g := pal.Glass(false)
	bd := g.AIInputBorder
	if focused {
		bd = g.AIInputFocusBorder
	}
	attrs := []style.Attr{
		style.Radius(theme.RadiusSlab),
		style.BorderWidth(theme.GlassBorderWidth),
		style.BorderColor(bd),
	}
	if g.AIInputTopHighlight.A > 0 {
		attrs = append(attrs, style.Shadow(style.BoxShadow{X: 0, Y: 1, Color: g.AIInputTopHighlight, Inset: true}))
	}
	glassSurfaceFill(el, glass.Blur{Radius: g.MenuBlurRadius}, g.AIInputBG, g.AIInputBG.Over(pal.Card)).Style(attrs...)
	return el
}

// GlassUserBubbleSurface styles an AI user message bubble on a glass slab.
func GlassUserBubbleSurface(el ui.Element) ui.Element {
	g := theme.Ocean().Glass(false)
	attrs := []style.Attr{
		style.Radius(theme.RadiusSlab),
		style.Background(g.AIUserBubbleBG),
	}
	if g.AIUserBubbleHighlight.A > 0 {
		attrs = append(attrs, style.Shadow(style.BoxShadow{X: 0, Y: 1, Color: g.AIUserBubbleHighlight, Inset: true}))
	}
	return el.Style(attrs...)
}

// GlassListSelectedSurface highlights a selected row inside a glass slab.
func GlassListSelectedSurface(el ui.Element) ui.Element {
	pal := theme.Ocean()
	g := pal.Glass(false)
	return glassSurfaceFill(el, nil, g.ListSelectedBG, g.ListSelectedBG.Over(pal.Sidebar)).
		Style(style.Radius(MenuPx(theme.RadiusListG)), style.BorderWidth(theme.GlassBorderWidth), style.BorderColor(g.ListSelectedBorder))
}

// GlassListRowSurface paints a selectable row on the Liquid Glass shell.
func GlassListRowSurface(el ui.Element, selected, hovered bool) ui.Element {
	if selected {
		return GlassListSelectedSurface(el)
	}
	g := theme.Ocean().Glass(false)
	attrs := []style.Attr{
		style.Radius(MenuPx(theme.RadiusListG)),
		style.BorderWidth(theme.GlassBorderWidth),
		style.BorderColor(style.Transparent),
		style.Hover(style.Background(g.MenuHoverBG)),
	}
	if hovered {
		attrs = append(attrs, style.Background(g.MenuHoverBG))
	}
	return el.Style(attrs...)
}

// ListRowSurface paints a selectable row for its state on either shell.
func ListRowSurface(el ui.Element, selected, hovered bool) ui.Element {
	if theme.GlassShellEnabled() {
		return GlassListRowSurface(el, selected, hovered)
	}
	pal := theme.Ocean()
	if selected {
		return el.Style(style.Background(pal.Selected))
	}
	attrs := []style.Attr{style.Hover(style.Background(pal.Hover))}
	if hovered {
		attrs = append(attrs, style.Background(pal.Hover))
	}
	return el.Style(attrs...)
}

// SlidesSelection reports whether a selected list row should draw SlidingSelectionPill.
func SlidesSelection() bool {
	c := ui.Current()
	return theme.GlassShellEnabled() && (c == nil || !theme.GlassUsesOpaqueSurface(c.Preferences()))
}

// SlidingSelectionPill paints the selected-row capsule as the row's first child.
func SlidingSelectionPill(match any) ui.Element {
	g := theme.Ocean().Glass(false)
	return ui.Box().Key("selection-pill").Style(
		style.Position(style.Absolute),
		style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
		style.Radius(MenuPx(theme.RadiusListG)),
		style.Background(g.ListSelectedBG),
		style.BorderWidth(theme.GlassBorderWidth),
		style.BorderColor(g.ListSelectedBorder),
		style.ZIndex(-1),
		SelectionPillTransition(match),
	).IgnoreInput(true)
}

// GroupCardSurface styles el as a Liquid Glass grouped block.
func GroupCardSurface(el ui.Element) ui.Element {
	if !theme.GlassShellEnabled() {
		return el
	}
	g := theme.Ocean().Glass(false)
	return el.Style(
		style.Radius(theme.RadiusMenuG),
		style.Background(g.SettingsCardBG),
		style.BorderWidth(0.5),
		style.BorderColor(g.SettingsCardBorder),
	)
}

// GlassTopScrollEdge returns a soft macOS-style scroll edge overlay element.
func GlassTopScrollEdge(key string, bg style.Color) ui.Element {
	return ui.Box().Key(key).Style(
		style.Position(style.Absolute),
		style.Left(0), style.Top(0), style.Right(0),
		style.Height(theme.GlassTopOverlayClear+theme.Space8),
		style.ZIndex(4),
	).IgnoreInput(true).Material(glass.ScrollEdge{Background: bg})
}

// GlassBottomScrollEdge returns a soft macOS-style scroll edge overlay element.
func GlassBottomScrollEdge(key string, bg style.Color, height float32) ui.Element {
	if height <= 0 {
		height = theme.GlassTopOverlayClear + theme.Space12
	}
	return ui.Box().Key(key).Style(
		style.Position(style.Absolute),
		style.Left(0), style.Bottom(0), style.Right(0),
		style.Height(height),
	).IgnoreInput(true).Material(glass.ScrollEdge{Bottom: true, Background: bg})
}

// Elevate applies the shared shadow stack for level to el.
func Elevate(el ui.Element, level theme.Elevation) ui.Element {
	return applyThemeShadows(el, theme.Ocean().Shadows(level))
}

// ElevateSubtle applies the lightest settings elevation tier to el.
func ElevateSubtle(el ui.Element) ui.Element {
	return applyThemeShadows(el, theme.Ocean().SettingsSubtleShadows())
}

// ApplyInputFocusHalo applies the ~3px translucent accent outer ring to el.
func ApplyInputFocusHalo(el ui.Element) ui.Element {
	return applyThemeShadows(el, theme.Ocean().InputFocusHalo())
}

// ApplyUIFontFeatures attaches theme.UIFontFeatures() (plus any extra tags) to el.
func ApplyUIFontFeatures(el ui.Element, extra ...string) ui.Element {
	if attr := UIFontFeaturesAttr(extra...); attr != (style.Attr{}) {
		el.Style(attr)
	}
	return el
}

// ElevateLightboxPopover applies the dark lightbox popover shadows to el.
func ElevateLightboxPopover(el ui.Element) ui.Element {
	return applyThemeShadows(el, theme.Ocean().LightboxPopoverShadows())
}

// CardSurface styles el as an Ocean Paper card surface.
func CardSurface(el ui.Element) ui.Element {
	pal := theme.Ocean()
	if theme.GlassShellEnabled() {
		g := pal.Glass(false)
		return el.Style(
			style.Padding(theme.CardPadY, theme.CardPadX, theme.CardPadY, theme.CardPadX),
			style.Gap(theme.CardGap),
			style.Radius(theme.RadiusMenuG),
			style.Background(g.SettingsCardBG),
			style.BorderWidth(0.5),
			style.BorderColor(g.SettingsCardBorder),
		)
	}
	return el.Style(
		style.Padding(theme.CardPadY, theme.CardPadX, theme.CardPadY, theme.CardPadX),
		style.Gap(theme.CardGap),
		style.Radius(theme.RadiusLG),
		style.Background(pal.Card),
	)
}

// Card renders a full-width card column holding children.
func Card(children func()) ui.Element {
	return CardSurface(ui.Column().Style(style.Width(style.Fill), style.MinWidth(0))).Children(children)
}

// PopoverSurface styles el as a floating popover.
func PopoverSurface(el ui.Element) ui.Element {
	ApplyUIFontFeatures(el)
	return FloatingSurface(el, FloatingPopover)
}

// FocusedPopoverSurface styles el as a focused floating input popover.
func FocusedPopoverSurface(el ui.Element) ui.Element {
	ApplyUIFontFeatures(el)
	return FloatingSurface(el, FloatingPopover)
}
