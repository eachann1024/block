package app

import (
	"math"
	"time"

	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

const (
	pullTime   = 380 * time.Millisecond
	followTime = 160 * time.Millisecond
	pullReady  = 0.85
)

// Keep the start of each exponential approach so the painter and the dwell
// timer agree even when no layout frames run between pointer movements.
type sidebarPull struct {
	at            time.Time
	level, target float64
	y, targetY    float64
	receding      bool
}

func (s sidebarPull) sample(now time.Time) (level, y float64) {
	tau := pullTime
	if s.receding {
		tau = followTime
	}
	dt := float64(max(now.Sub(s.at), 0))
	level = s.target + (s.level-s.target)*math.Exp(-dt/float64(tau))
	y = s.targetY + (s.y-s.targetY)*math.Exp(-dt/float64(followTime))
	return
}

func (s sidebarPull) untilReady(now time.Time) time.Duration {
	level, _ := s.sample(now)
	if level >= pullReady {
		return 0
	}
	// Inside the hot-zone the target is always 1.
	return time.Duration(math.Ceil(float64(pullTime) * math.Log((1-level)/(1-pullReady))))
}

func (ef *EdgeFloatController) updateLeftPull(c *ui.Context, root, zone ui.Element, textLeft float32, animated, blocked bool) bool {
	s := &ef.leftPull
	if !animated || !c.WindowActive() {
		*s = sidebarPull{}
		return false
	}
	// Only the button tracks the pointer. For the rest of the margin request
	// a frame on approach or departure, without intercepting editing or scroll.
	x, y, _ := zone.PointerPosition()
	b := zone.Bounds()
	start := textLeft - theme.Space20
	near := ef.leftZoneHovered || (root.Hovered() && x >= 0 && x < start && y >= 0 && y < b.H)
	if !ef.LeftOpen() {
		root.HandleInput(func(ev ui.InputEvent) bool {
			return ev.Kind == ui.InputPointerMove && ev.Button < 0 && (near || ev.X < start)
		})
	}
	now := c.Now()
	level, cy := s.sample(now)
	target, targetY := 0.0, s.targetY
	if near && !blocked && !ef.LeftOpen() {
		target = 1
		if !ef.leftZoneHovered {
			q := min(1, max(0, (start-x)/max(1, start-b.W)))
			target = math.Pow(float64(q), 1.35)
		}
		targetY = float64(b.Y + y)
		if level < .01 {
			cy = targetY
		}
	}
	s.at, s.level, s.y = now, level, cy
	s.target, s.targetY, s.receding = target, targetY, ef.LeftOpen()
	return near
}

// The prototype uses critically damped springs with angular frequencies
// 15 (open) and 24 (close). Translate the whole drawer without moving text.
func sidebarPullTransition() ui.ElementTransition {
	offscreen := &ui.Motion{XPercent: -100, X: -theme.Space20, Opacity: 1}
	return ui.ElementTransition{
		Animation:    &ui.Animation{Spring: ui.SpringOptions{Mass: 1, Stiffness: 225, Damping: 30}},
		Colors:       true,
		Shadows:      true,
		Enter:        offscreen,
		Exit:         offscreen,
		ExitDuration: 300 * time.Millisecond,
		ExitEase: func(t float32) float32 {
			const end = 24 * .3
			u := end * float64(t)
			return float32((1 - (1+u)*math.Exp(-u)) / (1 - (1+end)*math.Exp(-end)))
		},
	}
}

func (ef *EdgeFloatController) paintLeftPull(c *ui.Context, pad float32) {
	pal := theme.Ocean()
	inset, top, bottom := theme.SolidShellInset, float32(0), theme.SolidShellInset
	if pad > 0 {
		inset, top, bottom = pad, glassDrawerTop, 0
	}
	ui.Box(c.Key("sidebar-liquid-edge")).Absolute().PassThrough().
		Left(-pad).Top(top).Bottom(bottom).Width(inset + theme.Space24).
		Draw(func(p *ui.Painter, r ui.Rect) {
			s := ef.leftPull
			if s.target == 0 && s.level < .004 {
				return
			}
			level, y := s.sample(p.Now())
			if math.Abs(level-s.target) > .002 || (level >= .004 && math.Abs(y-s.targetY) > .2) {
				p.AnimationFrameRate(60)
			}
			if level < .004 || r.H < 76 {
				return
			}
			// Keep the peak and chevron clear of the rounded corners.
			cy := min(r.Y+r.H-38, max(r.Y+38, float32(y)))
			strength := float32(level)
			sigma := 32 - 8*strength
			start, end := max(r.Y+12, cy-3.5*sigma), min(r.Y+r.H-12, cy+3.5*sigma)
			base := r.X + inset
			var wave ui.Path
			wave.MoveTo(base, start)
			for py := start + 2; py < end; py += 2 {
				d := (py - cy) / sigma
				t := min(1, (min(py-r.Y, r.Y+r.H-py)-12)/26)
				dx := theme.Space20 * strength * float32(math.Exp(-.5*float64(d*d))) * t * t * (3 - 2*t)
				wave.LineTo(base+dx, py)
			}
			wave.LineTo(base, end)
			alpha := min(1, strength*1.5)
			p.StrokePath(&wave, .9, pal.SelectedBorder.Alpha(alpha))
			wave.Close()
			p.FillPath(&wave, pal.Shell.Alpha(alpha))
			if strength > .4 {
				x := r.X + 3 + 10*strength
				var arrow ui.Path
				arrow.MoveTo(x-2, cy-4.5).LineTo(x+2.5, cy).LineTo(x-2, cy+4.5).Cap(ui.RoundCap).Join(ui.RoundJoin)
				p.StrokePath(&arrow, 1.6, pal.TextSecondary.Alpha(min(1, (strength-.4)/.5)))
			}
		})
}
