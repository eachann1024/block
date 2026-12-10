package ui

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// thinkOrbitCycle is one full orbit + breath period of the thinking indicator.
const thinkOrbitCycle = 1800 * time.Millisecond

type thinkOrbitStartKey struct{}

// ThinkOrbitLoader draws a monochrome orbital ring with a breathing center dot
// for active AI thinking states, matching the 24-grid proportions of tool-think-dot.
func ThinkOrbitLoader(size float32, color s.Color) ui.Element {
	c := ui.Current()
	if size <= 0 {
		return ui.Box().Style(s.Width(0), s.Height(0), s.NoShrink(true))
	}
	staticMode := c.Preferences().ReduceMotion || IsProbeEnabled()
	box := ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true))
	startTime := c.Now()
	start := &startTime
	return box.Draw(func(p *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W*0.5, r.Y+r.H*0.5
		rad := size * (7.5 / 24.0)
		strokeW := max(size*(2.0/24.0), 1.2)
		baseDot := size * (2.2 / 24.0)

		if staticMode {
			var track ui.Path
			track.Circle(cx, cy, rad)
			p.StrokePath(&track, strokeW, color.Alpha(0.24))

			const arcSteps = 18
			const sweep = 115.0 * math.Pi / 180.0
			const startAngle = -math.Pi / 4
			var arc ui.Path
			for i := 0; i <= arcSteps; i++ {
				a := startAngle + sweep*float64(i)/float64(arcSteps)
				px := cx + rad*float32(math.Cos(a))
				py := cy + rad*float32(math.Sin(a))
				if i == 0 {
					arc.MoveTo(px, py)
				} else {
					arc.LineTo(px, py)
				}
			}
			arc.Cap(ui.RoundCap)
			p.StrokePath(&arc, strokeW, color.Alpha(0.88))

			var dot ui.Path
			dot.Circle(cx, cy, baseDot)
			p.FillPath(&dot, color.Alpha(0.85))
			return
		}

		if start != nil && start.IsZero() {
			*start = p.Now()
		}
		var elapsed time.Duration
		if start != nil {
			elapsed = p.Now().Sub(*start)
		}
		if elapsed < 0 {
			elapsed = 0
		}
		t := float32(elapsed.Milliseconds()%thinkOrbitCycle.Milliseconds()) / float32(thinkOrbitCycle.Milliseconds())

		var track ui.Path
		track.Circle(cx, cy, rad)
		p.StrokePath(&track, strokeW, color.Alpha(0.22))

		const arcSteps = 18
		const sweep = 115.0 * math.Pi / 180.0
		startAngle := -math.Pi/2 + 2*math.Pi*float64(t)
		var arc ui.Path
		for i := 0; i <= arcSteps; i++ {
			a := startAngle + sweep*float64(i)/float64(arcSteps)
			px := cx + rad*float32(math.Cos(a))
			py := cy + rad*float32(math.Sin(a))
			if i == 0 {
				arc.MoveTo(px, py)
			} else {
				arc.LineTo(px, py)
			}
		}
		arc.Cap(ui.RoundCap)
		p.StrokePath(&arc, strokeW, color.Alpha(0.90))

		breath := 0.5 - 0.5*float32(math.Cos(float64(t)*2*math.Pi))
		var dot ui.Path
		dot.Circle(cx, cy, baseDot*(0.86+0.18*breath))
		p.FillPath(&dot, color.Alpha(0.55+0.40*breath))

		p.AnimationFrame()
	})
}
