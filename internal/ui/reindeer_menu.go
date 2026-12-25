package ui

import (
	"math"
	"time"

	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

const (
	reindeerBox        float32 = 28 // grid of the antler and nose paths
	reindeerHalfWidth  float32 = 11.5
	reindeerRoomAt     float32 = 0.625 // preferred centre, as a share of the row width
	reindeerRun                = 220 * time.Millisecond
	hoofprintLimit             = 5
	hoofprintFadeShare float32 = 0.19
)

var (
	reindeerEase  = ui.CubicBezier(0.3, 1.35, 0.5, 1)
	hoofprintFade = ui.Animation{Duration: 420 * time.Millisecond, Ease: motionEase, NonMotion: true}

	antlerPath = ui.MustParsePath("M11 13.5C8.2 12 6.8 8.8 7.2 4.5M7.5 9L3.6 6.4M17 13.5C19.8 12 21.2 8.8 20.8 4.5M20.5 9L24.4 6.4").Cap(ui.RoundCap)
	// Two cloven prints on a 28 x 32 grid, walking up.
	hoofPath = ui.MustParsePath("M7.3 3.2C4.6 4.8 3.6 7.8 4.3 10.9C4.7 12.5 6.9 12.4 7.2 10.8Z" +
		"M8.7 3.2C11.4 4.8 12.4 7.8 11.7 10.9C11.3 12.5 9.1 12.4 8.8 10.8Z" +
		"M19.3 19.2C16.6 20.8 15.6 23.8 16.3 26.9C16.7 28.5 18.9 28.4 19.2 26.8Z" +
		"M20.7 19.2C23.4 20.8 24.4 23.8 23.7 26.9C23.3 28.5 21.1 28.4 20.8 26.8Z")
)

type reindeerKey struct{}

// reindeerRow is what one menu row remembers about the reindeer.
type reindeerRow struct {
	bounds  ui.Rect
	active  bool
	settled bool // the row has asked for the frame that knows its bounds
	seen    int  // last step this row checked itself against

	arriving bool // the run onto this row starts at the next paint
	arrived  time.Time
	runFrom  float32 // where the run starts, relative to this row
	hops     bool    // no previous row: pop in instead of running

	printed bool
	stamp   int
	down    bool
}

func (r *reindeerRow) center() float32 { return r.bounds.Y + r.bounds.H/2 }

func (r *reindeerRow) sameMenu(o *reindeerRow) bool {
	return r.bounds.H > 0 && o.bounds.H > 0 &&
		math.Abs(float64(r.bounds.X-o.bounds.X)) < 1 && math.Abs(float64(r.bounds.W-o.bounds.W)) < 1
}

// reindeerTrail is the last run between two rows. Menus are built on the UI thread only.
var reindeerTrail struct {
	last     *reindeerRow
	step     int
	walked   int // rows walked in total, before is the count when the step began
	before   int
	from, to float32
}

// rowsApart counts the rows of height h between two centres.
func rowsApart(a, b, h float32) int {
	return int(math.Round(math.Abs(float64(a-b)) / float64(h)))
}

// arrive moves the reindeer onto r and reports whether it ran over other rows.
func (r *reindeerRow) arrive() bool {
	t := &reindeerTrail
	last := t.last
	t.last = r
	r.arriving, r.hops, r.runFrom = true, true, 0
	if last == nil || last == r || !r.sameMenu(last) {
		return false
	}
	t.from, t.to = last.center(), r.center()
	r.hops, r.runFrom = false, t.from-t.to
	t.step++
	t.before = t.walked
	t.walked += max(rowsApart(t.from, t.to, r.bounds.H), 1)
	return true
}

// follow leaves hoofprints on r when the latest run started on or passed over it.
func (r *reindeerRow) follow() {
	t := &reindeerTrail
	if r.seen == t.step {
		return
	}
	r.seen = t.step
	if t.last == nil || t.last == r || !r.sameMenu(t.last) {
		return
	}
	slack, y := r.bounds.H/4, r.center()
	down := t.to > t.from
	if (down && y >= t.from-slack && y < t.to-slack) || (!down && y <= t.from+slack && y > t.to+slack) {
		r.printed, r.down = true, down
		r.stamp = t.before + rowsApart(y, t.from, r.bounds.H)
	}
}

// reindeerMark is the Christmas dressing of a menu row: a red-nosed reindeer that runs to
// the current row and leaves fading hoofprints behind. It fills the row, takes no input and
// draws only in the gap between the label and whatever trails it. Out of season it adds nothing.
func reindeerMark(c *ui.Context, label ui.Element, text string, active, pressed bool, onDanger ui.Color) {
	if !theme.ChristmasSeason(time.Now()) {
		return
	}
	mark := ui.Box(c.Key("menu-reindeer")).Absolute().Left(0).Top(0).Right(0).Bottom(0).IgnoreInput(true)
	st := ui.Local(mark, reindeerKey{}, func() reindeerRow { return reindeerRow{seen: reindeerTrail.step} })
	st.bounds = mark.Bounds()
	mark.OnUnmount(func() {
		if reindeerTrail.last == st {
			reindeerTrail.last = nil
		}
	})
	svc := c.Services()
	if active && st.bounds.H <= 0 {
		// Highlighted as the menu opens: wait for the layout, once.
		if !st.settled {
			st.settled = true
			svc.Invalidate()
		}
		return
	}
	if active && !st.active {
		st.printed = false
		if st.arrive() {
			svc.Invalidate() // rows built before this one still have to notice
		}
	}
	st.active = active
	st.follow()

	alpha := float32(0)
	if age := reindeerTrail.walked - st.stamp - 1; st.printed && !active && age < hoofprintLimit {
		alpha = 1 - float32(max(age, 0))*hoofprintFadeShare
	}
	alpha = mark.AnimateTo("hoofprints", alpha, hoofprintFade)
	press := float32(1)
	if pressed {
		press = 1.25
	}
	press = mark.AnimateTo("press", press, SpringTactile)
	if !active && alpha <= 0 {
		return
	}

	k := MenuPx(1)
	textW, _ := c.MeasureText(0, ui.Span{Text: text, Size: MenuPx(theme.FontBody)})
	box, half := label.Bounds(), reindeerHalfWidth*k
	lo := box.X - st.bounds.X + textW + MenuPx(theme.Space4) + half
	hi := box.X - st.bounds.X + box.W - half
	if box.W <= 0 || lo > hi {
		return
	}
	x := min(max(st.bounds.W*reindeerRoomAt, lo), hi)
	colors := theme.Ocean().ReindeerColors()
	still := c.Preferences().ReduceMotion
	mark.Draw(func(p *ui.Painter, r ui.Rect) {
		cx, cy := r.X+x, r.Y+r.H/2
		if !active {
			flip := float32(1)
			if st.down {
				flip = -1
			}
			// The prints are a little taller than a compact row.
			s := min(k, r.H/32)
			p.Transform(ui.Translation(-14, -16).Then(ui.Scaling(s, s*flip)).Then(ui.Translation(cx, cy)), 0, 0, func() {
				p.FillPath(hoofPath, colors.Hoof.Alpha(alpha))
			})
			return
		}
		if st.arriving {
			st.arriving, st.arrived = false, p.Now()
		}
		run := float32(1)
		if passed := p.Now().Sub(st.arrived); !still && passed < reindeerRun {
			run = reindeerEase(float32(max(passed, 0)) / float32(reindeerRun))
			p.AnimationFrame()
		}
		s := k * press
		if st.hops {
			s *= run
		} else {
			cy += st.runFrom * (1 - run)
		}
		if s <= 0 {
			return
		}
		p.Transform(ui.Translation(-reindeerBox/2, -reindeerBox/2).Then(ui.Scaling(s, s)).Then(ui.Translation(cx, cy)), 0, 0, func() {
			antler := colors.Antler
			if onDanger.A > 0 {
				// On solid red the nose needs a ring to stand out.
				antler = onDanger
				p.Fill(ui.Rect{X: 8.6, Y: 14.1, W: 10.8, H: 10.8}, onDanger, 5.4)
			}
			p.StrokePath(antlerPath, 1.8, antler)
			p.Fill(ui.Rect{X: 9.8, Y: 15.3, W: 8.4, H: 8.4}, colors.Nose, 4.2)
			p.Fill(ui.Rect{X: 11.7, Y: 17.2, W: 2, H: 2}, colors.Shine, 1)
		})
	})
}
