package ui

import (
	"math"
	"time"

	"block/internal/model"
	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

type oceanClock struct {
	last    time.Time
	seconds float64
}

// SidebarScene reserves a host-sized strip above the footer. Plugin artwork is
// clipped to this strip and cannot intercept tree or footer input.
func SidebarScene(c *ui.Context, scene theme.SidebarArt, deco model.BrandDeco, footerH float32, rows int, paused bool) bool {
	if scene.Scene == "" || deco.Mode == model.BrandDecoOff {
		return false
	}
	_, winH := c.Size()
	// A full tree gives up just over one row. Grow into unused space.
	available := winH - float32(rows)*theme.TreeRowPitch - footerH - theme.GlassTopOverlayClear - theme.Space24
	sky := clampF(available, 44, clampF(winH*0.12, 44, 84))
	pal := theme.Ocean()
	paused = paused || !c.WindowActive() || c.Preferences().ReduceMotion
	calm := ResolveBrandMotion(deco).Density == BrandDensityCalm
	if scene.Scene == "image" {
		img := scene.Light
		if pal.Dark {
			img = scene.Dark
		}
		if img == nil {
			return false
		}
		strip := ui.Box(c.Key("skin-sidebar-art")).FillWidth().Height(sky).Shrink(0).Clip().IgnoreInput(true)
		var offset, bleed float32
		if scene.Drift {
			clock := ui.Local(strip, oceanClock{}, func() oceanClock { return oceanClock{} })
			now := c.Now()
			if !paused {
				if dt := now.Sub(clock.last); dt > 0 && dt < time.Second {
					clock.seconds += dt.Seconds()
				}
				strip.Draw(func(p *ui.Painter, _ ui.Rect) { p.AnimationFrameRate(brandSceneMinimalFrameRate) })
			}
			clock.last = now
			bleed = theme.Space4
			if calm {
				bleed = theme.Space8
			}
			offset = bleed * float32(math.Sin(clock.seconds*0.35))
		}
		strip.Children(func() {
			ui.Image(c, img).Absolute().Left(-bleed).Right(-bleed).Top(0).Bottom(0).Translate(offset, 0).Fit(ui.Cover).IgnoreInput(true)
		})
		return true
	}
	ui.Box(c.Key("ocean-shore-space")).FillWidth().Height(sky).Shrink(0).IgnoreInput(true)
	art := ui.Box(c.Key("ocean-shore")).Absolute().Bottom(0).Left(0).Right(0).
		Height(footerH + sky).IgnoreInput(true).Clip().ZIndex(-1)
	clock := ui.Local(art, oceanClock{}, func() oceanClock { return oceanClock{} })
	art.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= footerH {
			return
		}
		now := p.Now()
		if !paused {
			if dt := now.Sub(clock.last); dt > 0 && dt < time.Second {
				clock.seconds += dt.Seconds()
			}
			fps := float32(brandSceneMinimalFrameRate)
			if calm {
				fps = brandSceneFrameRate
			}
			p.AnimationFrameRate(fps)
		}
		clock.last = now
		rc := sceneRenderCtx{p: p, ox: r.X, oy: r.Y, w: r.W, h: r.H - footerH, alpha: 1, t: clock.seconds, showCat: !deco.HideCat}
		rc.paintOcean(r, pal, !deco.HideOrb, calm)
	})
	return true
}

func (rc *sceneRenderCtx) paintOcean(r ui.Rect, pal theme.Palette, orb, calm bool) {
	p, x, y, w, h := rc.p, rc.ox, rc.oy, rc.w, rc.h
	colors := dayCoast
	if pal.Dark {
		colors = nightCoast
	}
	p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: colors.sky.Alpha(0), At: 0},
		{Color: colors.sky.Alpha(0.64), At: h * 0.65 / r.H},
		{Color: colors.sky.Alpha(0), At: 1},
	}}, 0)
	cx, cy, radius := x+w*0.77, y+h*0.44, min(h*0.195, 14)
	if orb {
		rc.radialGlow(cx, cy, radius*2.1, colors.sun, 0.20)
		if pal.Dark {
			// Keep the lit half of the crescent over its reflection.
			p.Transform(ui.Rotation(-28), cx, cy, func() { paintCrescentMoon(p, cx+radius*0.43, cy, radius*0.88, colors.sun) })
		} else {
			var disc ui.Path
			disc.Circle(cx, cy, radius)
			p.FillPath(&disc, colors.sun)
		}
	}
	// Small distant gulls and the night sky stay clear of the directory labels.
	if pal.Dark {
		for i, pos := range [][2]float32{{0.10, 0.32}, {0.31, 0.22}, {0.56, 0.4}, {0.89, 0.23}, {0.64, 0.15}, {0.46, 0.27}} {
			s := float32(0.7)
			if i%3 == 0 {
				s = 1.1
			}
			var star ui.Path
			star.Circle(x+pos[0]*w, y+h*pos[1], s)
			p.FillPath(&star, colors.foam.Alpha(0.48+0.33*rc.altWave(rc.t, float32(i), 2.8)))
		}
	} else {
		for i, pos := range [][2]float32{{0.53, 0.34}, {0.61, 0.24}} {
			d := float32(i)
			gx, gy := x+w*pos[0], y+h*pos[1]
			if calm {
				gx += 7 * rc.altWave(rc.t, d, 8)
				gy += 2 * rc.altWave(rc.t, d, 4)
			}
			s := 6 - d*1.8
			var gull ui.Path
			gull.MoveTo(gx-s, gy-1).QuadTo(gx-s*0.35, gy-1.8, gx, gy+1.6).QuadTo(gx+s*0.3, gy-2.6, gx+s, gy-2.4).Cap(ui.RoundCap)
			p.StrokePath(&gull, 1.35, colors.bird)
		}
	}
	// Three independently moving wave crests, scaled to the actual sidebar width.
	bottom := y + r.H
	for i, tint := range colors.water {
		phase := float64(i) * 2.3
		swell := float32(math.Sin(rc.t*(0.48+float64(i)*0.11) + phase))
		rise := (0.072 + swell*0.027) * h
		base := y + h*(0.58+float32(i)*0.165) + swell*1.1
		var wave ui.Path
		wave.MoveTo(x, base).
			CubeTo(x+w*0.17, base-rise*2, x+w*0.31, base+rise, x+w*0.5, base).
			CubeTo(x+w*0.7, base-rise, x+w*0.79, base+rise*1.8, x+w, base-rise*0.5).
			LineTo(x+w, bottom).LineTo(x, bottom).Close()
		p.FillPath(&wave, tint)
	}
	if orb {
		for i, offset := range []float32{0, -0.32, 0.28, -0.06} {
			j := float32(i)
			glint := rc.altWave(rc.t, j*1.6, 3.8)
			length := radius * (1.36 - j*0.24 + glint*0.38)
			p.Fill(ui.Rect{X: cx - length/2 + offset*radius, Y: y + h*(0.66+j*0.075) + glint, W: length, H: 1.2}, colors.foam.Alpha(0.87-j*0.11), 0.6)
		}
	}
	if calm {
		for i, pos := range [][2]float32{{0.32, 0.75}, {0.38, 0.86}, {0.55, 0.71}, {0.59, 0.88}, {0.93, 0.74}} {
			lift := rc.altWave(rc.t, float32(i), 3)
			p.Fill(ui.Rect{X: x + pos[0]*w, Y: y + pos[1]*h + lift, W: 4 + lift*4, H: 1}, colors.foam.Alpha(0.45), 0.5)
		}
	}
	if rc.showCat {
		rc.paintShoreCat(colors)
	}
	// Fade the foreground into the slab so footer labels retain their contrast.
	p.FillGradient(ui.Rect{X: x, Y: y + h*0.86, W: w, H: r.H - h*0.86}, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: pal.Sidebar.Alpha(0), At: 0}, {Color: pal.Sidebar.Alpha(0.64), At: 0.43}, {Color: pal.Sidebar.Alpha(0.83), At: 1},
	}}, 0)
}

// Draw the cat directly at its final size. Scaling the tiny top-band mascot
// softens the tips of the ears and the space inside the curled tail.
func (rc *sceneRenderCtx) paintShoreCat(c coastColors) {
	p := rc.p
	x, y := rc.ox+rc.w*0.21, rc.oy+rc.h*0.85
	s := min(rc.h/59, 1.08)
	var shore ui.Path
	shore.MoveTo(rc.ox, y-4).QuadTo(x-20, y-2, x+9, y-s).
		LineTo(x+17, y+2).LineTo(x+20, y+6).QuadTo(x+27, y+6, x+33, y+11).
		LineTo(rc.ox, y+19).Close()
	p.FillPath(&shore, c.rock)
	var cat ui.Path
	cat.MoveTo(x-6*s, y).CubeTo(x-8*s, y-5*s, x-4*s, y-10*s, x-s, y-12*s).
		QuadTo(x-4*s, y-14*s, x-3*s, y-18*s).
		LineTo(x-3*s, y-23*s).LineTo(x+s, y-20*s).QuadTo(x+3*s, y-20.6*s, x+5*s, y-20*s).
		LineTo(x+8*s, y-23*s).LineTo(x+8*s, y-17*s).
		QuadTo(x+9*s, y-13*s, x+5*s, y-12*s).QuadTo(x+8*s, y-8*s, x+7*s, y).
		QuadTo(x, y+s, x-6*s, y).Close()
	p.FillPath(&cat, c.cat)
	sway := 2 * s * rc.altWave(rc.t, 0, 5)
	var tail ui.Path
	tail.MoveTo(x-4*s, y-2*s).CubeTo(x-15*s, y+s, x-20*s, y-4*s, x-16*s, y-8*s-sway).
		QuadTo(x-13*s, y-11*s-sway, x-11*s, y-7*s-sway).Cap(ui.RoundCap)
	p.StrokePath(&tail, 3.3*s, c.cat)
	var rim ui.Path
	rim.MoveTo(x+5*s, y-12*s).QuadTo(x+8*s, y-8*s, x+7*s, y-3*s).Cap(ui.RoundCap)
	p.StrokePath(&rim, s, c.sun.Alpha(0.55))
}

type coastColors struct {
	sky, sun, foam, bird, rock, cat ui.Color
	water                           [3]ui.Color
}

var dayCoast = coastColors{
	sky: sceneColor("#cce8ff"), sun: sceneColor("#ffcd80"), foam: sceneColor("#fffdf0"), bird: sceneColor("#7394b1"),
	rock: sceneColor("#88aec9"), cat: sceneColor("#29374b"),
	water: [3]ui.Color{sceneColor("#beddf1"), sceneColor("#9ecae6"), sceneColor("#b5d8ed")},
}
var nightCoast = coastColors{
	sky: sceneColor("#344664"), sun: sceneColor("#ffe2ad"), foam: sceneColor("#ffedcc"),
	rock: sceneColor("#324562"), cat: sceneColor("#0b1220"),
	water: [3]ui.Color{sceneColor("#435e82"), sceneColor("#3a5071"), sceneColor("#2e415e")},
}
