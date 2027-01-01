package app

import (
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

// Keep the full hit area independent of the thin light along the paper edge.
const sidebarPullReach = theme.SolidShellInset + theme.EdgeFloatSafeClear

type sidebarPull struct {
	enabled     bool
	strength, y float32
}

func (ef *EdgeFloatController) updateLeftPull(c *ui.Context, root, zone ui.Element, textLeft float32, animated, blocked bool) bool {
	s := &ef.leftPull
	// Clear the light under the open card so a quick close cannot reveal its fade.
	enabled := animated && c.WindowActive()
	if !enabled || ef.LeftOpen() {
		zone.Jump("sidebar-pull", 0)
		*s = sidebarPull{enabled: enabled}
		return false
	}
	// Only the button tracks the pointer. For the rest of the margin request
	// a frame on approach or departure, without intercepting editing or scroll.
	x, y, _ := zone.PointerPosition()
	b := zone.Bounds()
	start := textLeft - theme.Space20
	near := ef.leftZoneHovered || (root.Hovered() && x >= 0 && x < start && y >= 0 && y < b.H &&
		(!theme.GlassShellEnabled() || y >= glassDrawerTop))
	root.HandleInput(func(ev ui.InputEvent) bool {
		return ev.Kind == ui.InputPointerMove && ev.Button < 0 && (near || ev.X < start)
	})
	// Track height directly, spring only the light's intensity and size.
	s.enabled = true
	var target float32
	if near && !blocked {
		target = 1
		if x > sidebarPullReach {
			target = max(0, (start-x)/max(1, start-sidebarPullReach))
		}
		s.y = b.Y + y
	}
	s.strength = zone.AnimateTo("sidebar-pull", target, bui.PointerFollow)
	return near
}

func sidebarPullTransition() ui.ElementTransition {
	// Enter only. An exit copy slides behind the paper and flashes in its gutter.
	return ui.ElementTransition{
		Animation: &bui.PointerFollow,
		Colors:    true,
		Shadows:   true,
		Enter:     &ui.Motion{XPercent: -100, X: -theme.Space20, Opacity: 1},
	}
}

func (ef *EdgeFloatController) paintLeftPull(c *ui.Context, pad float32) {
	inset, top, bottom := theme.SolidShellInset, float32(0), theme.SolidShellInset
	if pad > 0 {
		inset, top, bottom = pad, glassDrawerTop, 0
	}
	ui.Box(c.Key("sidebar-flow")).Absolute().PassThrough().
		Left(-pad).Top(top).Bottom(bottom).Width(sidebarPullReach).
		Draw(func(p *ui.Painter, r ui.Rect) {
			s := ef.leftPull
			t := min(1, s.strength)
			if t < .004 || r.H < 96 {
				return
			}
			// Keep the light on the straight part of the edge at either corner.
			cx := r.X + inset
			cy := min(r.Y+r.H-48, max(r.Y+48, s.y))
			sx := .52 + .48*t
			sy := min(.72+.28*t, (min(cy-r.Y, r.Y+r.H-cy)-theme.RadiusSlab)/67)
			alpha := min(1, 1.5*t)
			core, glow := theme.Ocean().SidebarFlow()
			if !theme.GlassUsesOpaqueSurface(p.Preferences()) {
				rx, ry := 10*sx, 67*sy
				p.Transform(ui.Scaling(rx/ry, 1), cx, cy, func() {
					p.FillRadialGradient(ui.Rect{X: cx - ry, Y: cy - ry, W: 2 * ry, H: 2 * ry}, ui.RadialGradient{
						Radius: ry, Stops: []ui.GradientStop{
							{Color: glow.Alpha(.36 * alpha)}, {Color: glow.Alpha(0), At: 1},
						},
					}, ry)
				})
			}
			strip := ui.Rect{X: cx - .5*sx, Y: cy - 55*sy, W: 2.2 * sx, H: 110 * sy}
			p.FillGradient(strip, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: glow.Alpha(0)}, {Color: glow.Alpha(.6 * alpha), At: .25},
				{Color: core.Alpha(alpha), At: .44}, {Color: core.Alpha(alpha), At: .58},
				{Color: glow.Alpha(.66 * alpha), At: .79}, {Color: glow.Alpha(0), At: 1},
			}}, 0)
		})
}
