package ui

import (
	"math"
	"runtime"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Scheme A uses short ease-out transitions with immediate state colors.
var (
	motionEase     = ui.CubicBezier(0.2, 0.8, 0.25, 1)
	treeDrawerEase = ui.CubicBezier(0.22, 1, 0.36, 1)

	// Shared scalar presets for controls and panel layout.
	SpringTactile = ui.Animation{Duration: 100 * time.Millisecond, Ease: motionEase}
	SpringPanel   = ui.Animation{Duration: 150 * time.Millisecond, Ease: motionEase}
	jumpScroll    = ui.Animation{Duration: 160 * time.Millisecond, Ease: motionEase}

	// Sidebar tree damped-drawer presets (Scheme A: smooth open, crisp close).
	TreeDrawerOpen  = ui.Animation{Duration: 220 * time.Millisecond, Ease: treeDrawerEase}
	TreeDrawerClose = ui.Animation{Duration: 150 * time.Millisecond, Ease: treeDrawerEase}
	TreeChevronAnim = ui.Animation{Duration: 180 * time.Millisecond, Ease: treeDrawerEase}

	// FadeColor is used where the moving indicator itself also changes tint.
	FadeColor = ui.Animation{
		Duration:  80 * time.Millisecond,
		Ease:      motionEase,
		Oklab:     true,
		NonMotion: true,
	}

	// HeroSurfaceFade smoothly blends showcase card gradients and ambient glows
	// across featured carousel slides in Oklab space.
	HeroSurfaceFade = ui.Animation{
		Duration:  380 * time.Millisecond,
		Ease:      treeDrawerEase,
		Oklab:     true,
		NonMotion: true,
	}

	dockOpenAnim, dockCloseAnim = nativeDockAnimations(runtime.GOOS)
)

func nativeDockAnimations(goos string) (open, close ui.Animation) {
	switch goos {
	case "darwin":
		ease := ui.CubicBezier(0.25, 0.1, 0.25, 1)
		return ui.Animation{Duration: 250 * time.Millisecond, Ease: ease},
			ui.Animation{Duration: 200 * time.Millisecond, Ease: ease}
	case "windows":
		return ui.Animation{Duration: 250 * time.Millisecond, Ease: ui.CubicBezier(0, 0, 0, 1)},
			ui.Animation{Duration: 167 * time.Millisecond, Ease: ui.CubicBezier(0.7, 0, 1, 0.5)}
	default:
		spring := ui.Animation{Spring: ui.SpringOptions{Mass: 0.5, Stiffness: 500, Damping: 31.6227766}}
		return spring, spring
	}
}

// DockAnimation returns the OS-native open or close animation for docked panels.
func DockAnimation(open bool) ui.Animation {
	if open {
		return dockOpenAnim
	}
	return dockCloseAnim
}

// DockRevealTo returns the immediate reveal factor (0 or 1); reactive callers
// should animate width/opacity via style attributes and ui.Animate.
func DockRevealTo(_ ui.Element, _ string, open bool) float32 {
	if open {
		return 1
	}
	return 0
}

// AIDockMorphTransition is a lightweight no-op transition for the docked AI panel.
func AIDockMorphTransition() s.Attr {
	return s.Attr{}
}

// AIStageMorphTransition animates the full-screen AI stage in and out with pure
// compositor transforms (opacity + subtle slide/scale).
func AIStageMorphTransition() s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	return s.Of(
		s.Enter(s.X(18), s.Scale(0.985), s.Opacity(0.02)),
		s.Exit(s.X(18), s.Scale(0.985), s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 160 * time.Millisecond, Ease: treeDrawerEase},
			ExitDuration: 120 * time.Millisecond,
			ExitEase:     treeDrawerEase,
			Colors:       true,
			Opacity:      true,
			Pose:         true,
		}),
	)
}

// StageCrossfadeTransition cross-fades primary stages without relayouting children.
func StageCrossfadeTransition() s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	return s.Of(
		s.Enter(s.Opacity(0.02)),
		s.Exit(s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 160 * time.Millisecond, Ease: treeDrawerEase},
			ExitDuration: 120 * time.Millisecond,
			ExitEase:     treeDrawerEase,
			Colors:       true,
			Opacity:      true,
		}),
	)
}

// TreeDrawerProgress returns the settled progress for a sidebar folder drawer.
func TreeDrawerProgress(_ ui.Element, _ string, expanded bool) (float32, bool) {
	if expanded {
		return 1, true
	}
	return 0, true
}

// JumpScrollAnimation returns the scroll animation for in-document jumps,
// snapping immediately during tests or initial tab mount when smooth is false.
func JumpScrollAnimation(smooth bool) *ui.Animation {
	if !smooth || testing.Testing() {
		return nil
	}
	return &jumpScroll
}

func almostZero(v, eps float32) bool {
	return float32(math.Abs(float64(v))) <= eps
}

// TactileButtonStyle returns a declarative press-scale style for buttons.
func TactileButtonStyle(disabled bool) s.Attr {
	if disabled || testing.Testing() {
		return s.Attr{}
	}
	return s.Of(
		s.Pressed(s.Scale(0.98)),
		ui.Animate(&ui.Transition{Pose: true, Animation: SpringTactile}),
	)
}

// TactileCardStyle returns a declarative press-scale style for cards/rows.
func TactileCardStyle(disabled bool) s.Attr {
	if disabled || testing.Testing() {
		return s.Attr{}
	}
	return s.Of(
		s.Pressed(s.Scale(0.99)),
		ui.Animate(&ui.Transition{Pose: true, Animation: SpringTactile}),
	)
}

// TactileButton and TactileCard apply declarative press-scale response to el.
func TactileButton(el ui.Element, _, _, disabled bool) ui.Element {
	if disabled || testing.Testing() {
		return el
	}
	return el.Style(TactileButtonStyle(false))
}

func TactileCard(el ui.Element, _, _, _, disabled bool) ui.Element {
	if disabled || testing.Testing() {
		return el
	}
	return el.Style(TactileCardStyle(false))
}

// AnimateSurfaceColors applies background and optional 1px border attributes to el.
func AnimateSurfaceColors(el ui.Element, bg, border s.Color, hasBorder bool) ui.Element {
	var attrs []s.Attr
	if bg.A > 0 {
		attrs = append(attrs, s.Background(bg))
	}
	if hasBorder {
		attrs = append(attrs, s.BorderWidth(1), s.BorderColor(border))
	}
	if len(attrs) > 0 {
		el.Style(attrs...)
	}
	return el
}

// DockedPanelTransition animates docked side rails inside a surface.
func DockedPanelTransition(fromRight bool) s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	dx := float32(-8)
	if fromRight {
		dx = 8
	}
	return s.Of(
		s.Enter(s.X(dx), s.Opacity(0.02)),
		s.Exit(s.X(dx), s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    SpringPanel,
			ExitDuration: 110 * time.Millisecond,
			ExitEase:     motionEase,
			Colors:       true,
			Opacity:      true,
			Pose:         true,
		}),
	)
}

// PanelContentSwapTransition cross-fades what a persistent panel shows.
func PanelContentSwapTransition() s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	return s.Of(
		s.Enter(s.Opacity(0.02)),
		s.Exit(s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 120 * time.Millisecond, Ease: motionEase},
			ExitDuration: 90 * time.Millisecond,
			Colors:       true,
			Opacity:      true,
		}),
	)
}

// FloatingDrawerTransition animates the narrow-viewport floating sidebar drawer.
func FloatingDrawerTransition() s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	return s.Of(
		s.Enter(s.X(-12), s.Opacity(0.02)),
		s.Exit(s.X(-12), s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    SpringPanel,
			ExitDuration: 110 * time.Millisecond,
			ExitEase:     motionEase,
			Colors:       true,
			Shadow:       true,
			Opacity:      true,
			Pose:         true,
		}),
	)
}

// EdgeFloatCardTransition slides the floating Sidebar and AI cards from their edge.
func EdgeFloatCardTransition(fromRight bool) s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	dx := float32(-8)
	if fromRight {
		dx = 8
	}
	return s.Of(
		s.Enter(s.X(dx), s.Opacity(0.02)),
		s.Exit(s.X(dx), s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    SpringPanel,
			ExitDuration: 110 * time.Millisecond,
			ExitEase:     motionEase,
			Colors:       true,
			Shadow:       true,
			Opacity:      true,
			Pose:         true,
		}),
	)
}

// SettingsDrawerGenieTransition pulls the narrow Settings floating navigation card
// toward the top-left sidebar toggle on exit.
func SettingsDrawerGenieTransition() s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	return s.Of(
		s.Enter(s.X(-12), s.Y(-10), s.Scale(0.92), s.Opacity(0.02)),
		s.Exit(s.X(-18), s.Y(-22), s.Scale(0.16), s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 180 * time.Millisecond, Ease: treeDrawerEase},
			ExitDuration: 240 * time.Millisecond,
			ExitEase:     ui.CubicBezier(0.32, 0, 0.2, 1),
			Colors:       true,
			Shadow:       true,
			Opacity:      true,
			Pose:         true,
		}),
	)
}

// SpringPanelTo returns target; in MyGo 1.0, layout scalars animate via
// style attributes and ui.Animate(&ui.Transition{Size: true}) or ui.AnimateTo.
func SpringPanelTo(_ ui.Element, _ string, target float32) float32 {
	return target
}

// ScrimFadeTransition fades modal and drawer backdrop scrims in and out cleanly.
func ScrimFadeTransition() s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	return s.Of(
		s.Enter(s.Opacity(0.02)),
		s.Exit(s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 120 * time.Millisecond, Ease: motionEase},
			ExitDuration: 100 * time.Millisecond,
			Colors:       true,
			Opacity:      true,
		}),
	)
}

// CascadeRowTransition reveals a row with a light staggered delay by index.
func CascadeRowTransition(idx int) s.Attr {
	return rowRevealTransition(idx)
}

// TreeRevealTransition reveals expanded tree rows with a light staggered delay.
func TreeRevealTransition(idx int) s.Attr {
	return rowRevealTransition(idx)
}

// CascadeItemTransition reveals an item with a light staggered delay.
func CascadeItemTransition(idx int, _ bool) s.Attr {
	return rowRevealTransition(idx)
}

func rowRevealTransition(idx int) s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	if idx < 0 {
		idx = 0
	} else if idx > 8 {
		idx = 8
	}
	anim := ui.Animation{
		Duration: 120 * time.Millisecond,
		Ease:     motionEase,
		Delay:    time.Duration(idx) * 16 * time.Millisecond,
	}
	return s.Of(
		s.Enter(s.Opacity(0.01)),
		s.Exit(s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    anim,
			ExitDuration: 70 * time.Millisecond,
			ExitEase:     motionEase,
			ExitDelay:    -1,
			Position:     true,
			Opacity:      true,
		}),
	)
}

// SurfaceStageTransition uses a small rise when switching primary views.
func SurfaceStageTransition() s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	return s.Of(
		s.Enter(s.Y(3), s.Opacity(0.15)),
		s.Exit(s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    SpringPanel,
			ExitDuration: 100 * time.Millisecond,
			ExitEase:     motionEase,
			Colors:       true,
			Opacity:      true,
			Pose:         true,
		}),
	)
}

// ModalSpringTransition gives centered and top-anchored dialogs a short entrance.
func ModalSpringTransition() s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	return s.Of(
		s.Enter(s.Y(-4), s.Scale(0.98), s.Opacity(0.01)),
		s.Exit(s.Y(-3), s.Scale(0.99), s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    SpringPanel,
			ExitDuration: 100 * time.Millisecond,
			ExitEase:     motionEase,
			Colors:       true,
			Shadow:       true,
			Opacity:      true,
			Pose:         true,
		}),
	)
}

var popoverOpenAnim = ui.Animation{Duration: 180 * time.Millisecond, Ease: treeDrawerEase}

type menuHoverMatch struct{}
type scopedMenuHoverMatch struct{ scope string }

var hoverSlideAnim = ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond}}
var selectionSlideAnim = ui.Animation{Spring: ui.SpringOptions{Duration: 300 * time.Millisecond, Bounce: 0.08}}

// MenuHoverPillTransition slides a menu's hover highlight from the previous row.
func MenuHoverPillTransition() s.Attr {
	return MenuHoverPillTransitionFor("")
}

// MenuHoverPillTransitionFor scopes the hover pill match identity.
func MenuHoverPillTransitionFor(scope string) s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	var match any = menuHoverMatch{}
	if scope != "" {
		match = scopedMenuHoverMatch{scope: scope}
	}
	return s.Of(
		s.Enter(s.Opacity(0)),
		s.Exit(s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Match:        match,
			Colors:       true,
			Opacity:      true,
			Animation:    hoverSlideAnim,
			ExitDuration: -1,
			ExitEase:     motionEase,
		}),
	)
}

// SelectionPillTransition slides a list's selection capsule to the newly selected row.
func SelectionPillTransition(match any) s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	return s.Of(
		s.Enter(s.Opacity(0)),
		s.Exit(s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Match:        match,
			Colors:       true,
			Opacity:      true,
			Animation:    selectionSlideAnim,
			ExitDuration: -1,
			ExitEase:     motionEase,
		}),
	)
}

// PopoverSpringTransition animates anchored menus, Model Deck, Font Picker, and toolbars.
func PopoverSpringTransition() s.Attr {
	return PopoverSpringTransitionDir(0, -5)
}

// PopoverSpringTransitionDir animates a popover entering from offset (dx, dy).
func PopoverSpringTransitionDir(dx, dy float32) s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	return s.Of(
		s.Enter(s.X(dx), s.Y(dy), s.Scale(0.96), s.Opacity(0.01)),
		s.Exit(s.X(dx*0.5), s.Y(dy*0.5), s.Scale(0.98), s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    popoverOpenAnim,
			ExitDuration: 120 * time.Millisecond,
			ExitEase:     motionEase,
			Colors:       true,
			Shadow:       true,
			Opacity:      true,
			Pose:         true,
			Flip:         true,
		}),
	)
}

// PopoverTransitionForPlacement returns the directional popover transition.
func PopoverTransitionForPlacement(p ResolvedPlacement) s.Attr {
	return PopoverSpringTransitionDir(p.EnterX, p.EnterY)
}

// TooltipFadeTransition fades tooltips cleanly in and out.
func TooltipFadeTransition() s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	return s.Of(
		s.Enter(s.Opacity(0.01)),
		s.Exit(s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 100 * time.Millisecond, Ease: motionEase},
			ExitDuration: 90 * time.Millisecond,
			Colors:       true,
			Opacity:      true,
		}),
	)
}

// OutlinePopoverTransition blooms the outline card/panel smoothly.
func OutlinePopoverTransition() s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	return s.Of(
		s.Enter(s.X(6), s.Opacity(0.01)),
		s.Exit(s.X(4), s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    SpringPanel,
			ExitDuration: 90 * time.Millisecond,
			ExitEase:     motionEase,
			Colors:       true,
			Shadow:       true,
			Opacity:      true,
			Pose:         true,
		}),
	)
}

var toastEnterAnim = ui.Animation{Duration: 240 * time.Millisecond, Ease: treeDrawerEase}

// ToastBannerTransition floats top-right Liquid Glass notification banners in.
func ToastBannerTransition() s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	return s.Of(
		s.Enter(s.X(4), s.Y(-10), s.Scale(0.96), s.Opacity(0.01)),
		s.Exit(s.Y(-6), s.Scale(0.97), s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    toastEnterAnim,
			ExitDuration: 130 * time.Millisecond,
			ExitEase:     motionEase,
			Colors:       true,
			Shadow:       true,
			Position:     true,
			Opacity:      true,
			Pose:         true,
		}),
	)
}

// GutterHandleTransition shows per-row editor affordances without overshoot.
func GutterHandleTransition() s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	return s.Of(
		s.Enter(s.Opacity(0.02)),
		s.Exit(s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 100 * time.Millisecond, Ease: motionEase},
			ExitDuration: 100 * time.Millisecond,
			ExitEase:     motionEase,
			Colors:       true,
			Opacity:      true,
		}),
	)
}

// LiveStepSwapTransition swaps the live step line of an AI run.
func LiveStepSwapTransition() s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	return s.Of(
		s.Enter(s.Y(14), s.Opacity(0)),
		s.Exit(s.Y(-14), s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 220 * time.Millisecond, Ease: motionEase},
			ExitDuration: 180 * time.Millisecond,
			ExitEase:     motionEase,
			ExitDelay:    -1,
			Position:     true,
			Opacity:      true,
			Pose:         true,
		}),
	)
}

// LiveTrailItemTransition pops a finished-step icon or reference chip into place.
func LiveTrailItemTransition() s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	return s.Of(
		s.Enter(s.Scale(0.7), s.Opacity(0)),
		s.Exit(s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 200 * time.Millisecond, Ease: motionEase},
			ExitDuration: 100 * time.Millisecond,
			Position:     true,
			Opacity:      true,
			Pose:         true,
		}),
	)
}

// RevealTo returns target.
func RevealTo(_ ui.Element, _ string, target float32) float32 {
	return target
}

// SpringTo returns target.
func SpringTo(_ ui.Element, _ string, target float32) float32 {
	return target
}

// ResizeHandleTransition fades an image resize grip in and out.
func ResizeHandleTransition(inward float32) s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	return s.Of(
		s.Enter(s.X(min(max(inward, -3), 3)), s.Opacity(0.3)),
		s.Exit(s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Colors:       true,
			Opacity:      true,
			Pose:         true,
			Animation:    ui.Animation{Duration: 90 * time.Millisecond, Ease: motionEase},
			ExitDuration: 70 * time.Millisecond,
		}),
	)
}

// CarouselSlideExit returns the directional exit attributes for Element.ChildExit.
func CarouselSlideExit(dir int) s.Attr {
	d := float32(1)
	if dir < 0 {
		d = -1
	}
	return s.Of(s.X(-40*d), s.Opacity(0), s.Scale(0.985))
}

// CarouselSlideTransition slides and cross-fades a featured carousel slide.
func CarouselSlideTransition(dir int) s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	d := float32(1)
	if dir < 0 {
		d = -1
	}
	return s.Of(
		s.Enter(s.X(48*d), s.Opacity(0.01), s.Scale(0.985)),
		s.Exit(s.X(-40*d), s.Opacity(0), s.Scale(0.985)),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 360 * time.Millisecond, Ease: treeDrawerEase},
			ExitDuration: 240 * time.Millisecond,
			ExitEase:     ui.CubicBezier(0.32, 0, 0.2, 1),
			Colors:       true,
			Opacity:      true,
			Pose:         true,
		}),
	)
}

// CarouselArtParallaxTransition adds subtle horizontal depth to carousel slide art.
func CarouselArtParallaxTransition(dir int) s.Attr {
	if testing.Testing() {
		return s.Attr{}
	}
	d := float32(1)
	if dir < 0 {
		d = -1
	}
	return s.Of(
		s.Enter(s.X(22*d), s.Scale(0.96), s.Opacity(0.01)),
		s.Exit(s.X(-22*d), s.Scale(0.96), s.Opacity(0)),
		ui.Animate(&ui.Transition{
			Animation:    ui.Animation{Duration: 420 * time.Millisecond, Ease: treeDrawerEase},
			ExitDuration: 240 * time.Millisecond,
			ExitEase:     ui.CubicBezier(0.32, 0, 0.2, 1),
			Opacity:      true,
			Pose:         true,
		}),
	)
}
