package ui

import (
	"math"
	"testing"
	"time"

	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

const (
	toastFXFPS          float32 = 30
	toastFXTopParticles         = 22
	toastFXSubParticles         = 8
	toastFXSheenDurSec  float64 = 0.75
	toastFXStaticTime   float64 = 1.65
	toastFXMaxDtSec     float64 = 0.08
	toastFXHoverRate    float64 = 8.0
	toastFXCrestSamples         = 36
	toastRingArcSteps           = 36
)

// ToastFXOptions configures the ambient starfall/snowfall micro-particles and
// contoured top frost crest rendered over a floating notification banner.
type ToastFXOptions struct {
	Seed    uint64   // deterministic per-toast seed (toast ID)
	ToneCol ui.Color // semantic tone color (Accent/Success/Warning/Danger)
	IsTop   bool     // full sky-drift snowfall on top card; attenuated rim on stacked cards
	Hovered bool     // calms snowfall speed to ~25% and gently brightens the frost crest
	Radius  float32  // card corner radius used to hug the exact upper rounded contour
}

type toastFXStateKey struct{}

type toastParticle struct {
	uX           float32 // normalized horizontal anchor in [0.05, 0.95]
	phase        float32 // initial lifecycle phase in [0, 1)
	speed        float32 // lifecycle cycles per second
	radius       float32 // core radius in logical px (0.85..2.05)
	skyScale     float32 // vertical start fraction of sky height (0.62..1.0)
	swayAmp      float32 // horizontal sine sway amplitude in px
	swayFreq     float32 // sway angular velocity (rad/s)
	swayPhase    float32
	twinkleFreq  float32
	twinklePhase float32
	toneMix      float32 // blend ratio between tone color and icy highlight
	isStar       bool    // subtle 4-point starlight accent for select flakes
}

type toastFXState struct {
	seed      uint64
	isTop     bool
	bornWall  time.Time
	lastWall  time.Time
	simTime   float64
	hoverEnv  float32
	driftPh1  float32
	driftPh2  float32
	driftPh3  float32
	particles []toastParticle
}

type toastPRNG struct {
	s uint64
}

func newToastPRNG(seed uint64) *toastPRNG {
	s := seed ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &toastPRNG{s: s}
}

func (r *toastPRNG) nextU64() uint64 {
	r.s += 0x9e3779b97f4a7c15
	z := r.s
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *toastPRNG) f32(lo, hi float32) float32 {
	u := float32(r.nextU64()>>40) / float32(1<<24)
	return lo + (hi-lo)*u
}

func initToastFXState(seed uint64, isTop bool, now time.Time) toastFXState {
	rng := newToastPRNG(seed)
	count := toastFXSubParticles
	if isTop {
		count = toastFXTopParticles
	}
	parts := make([]toastParticle, count)
	for i := 0; i < count; i++ {
		// Stratified horizontal distribution keeps snowfall evenly balanced across the card.
		slot := (float32(i) + rng.f32(0.14, 0.86)) / float32(count)
		uX := 0.05 + slot*0.90
		rad := rng.f32(0.85, 2.05)
		if !isTop {
			rad = rng.f32(0.80, 1.45)
		}
		isStar := isTop && i%5 == 2
		if isStar {
			rad = rng.f32(1.65, 2.10)
		}
		parts[i] = toastParticle{
			uX:           uX,
			phase:        rng.f32(0, 1),
			speed:        rng.f32(0.15, 0.30),
			radius:       rad,
			skyScale:     rng.f32(0.62, 1.0),
			swayAmp:      rng.f32(1.8, 5.2),
			swayFreq:     rng.f32(1.0, 2.2),
			swayPhase:    rng.f32(0, 2*math.Pi),
			twinkleFreq:  rng.f32(1.5, 3.2),
			twinklePhase: rng.f32(0, 2*math.Pi),
			toneMix:      rng.f32(0.22, 0.78),
			isStar:       isStar,
		}
	}
	return toastFXState{
		seed:      seed,
		isTop:     isTop,
		bornWall:  now,
		lastWall:  now,
		simTime:   0,
		driftPh1:  rng.f32(0, 2*math.Pi),
		driftPh2:  rng.f32(0, 2*math.Pi),
		driftPh3:  rng.f32(0, 2*math.Pi),
		particles: parts,
	}
}

// ToastAmbientFX attaches an input-transparent ambient canvas over a toast card,
// extending ToastFXSkyHeight above its top edge to paint gentle tone-tinted
// snowfall/starlight particles and a contoured translucent frost crest along
// the card's upper rounded arc.
func ToastAmbientFX(c *ui.Context, opts ToastFXOptions) ui.Element {
	padX := theme.Space4
	skyH := theme.ToastFXSkyHeight
	fx := ui.Box(c.Key("toast-fx")).
		Absolute().
		Left(-padX).
		Right(-padX).
		Top(-skyH).
		Bottom(0).
		IgnoreInput(true).
		ZIndex(2)

	now := c.Now()
	st := ui.Local(fx, toastFXStateKey{}, func() toastFXState {
		return initToastFXState(opts.Seed, opts.IsTop, now)
	})
	if st != nil && (st.seed != opts.Seed || st.isTop != opts.IsTop) {
		*st = initToastFXState(opts.Seed, opts.IsTop, now)
	}

	pal := theme.Ocean()
	return fx.Draw(func(p *ui.Painter, r ui.Rect) {
		if st == nil || r.W <= 2*padX+8 || r.H <= skyH+8 {
			return
		}
		cardX := r.X + padX
		cardY := r.Y + skyH
		cardW := r.W - 2*padX
		cardH := r.H - skyH
		cornerR := min(opts.Radius, min(cardW, cardH)*0.5)
		if cornerR < 0 {
			cornerR = 0
		}

		prefs := p.Preferences()
		opaque := theme.GlassUsesOpaqueSurface(prefs)
		staticMode := prefs.ReduceMotion || testing.Testing()

		var simTime float64
		var hoverEnv float32
		var sheenT float32 = -1

		if staticMode {
			simTime = toastFXStaticTime
			if opts.Hovered {
				hoverEnv = 1
			}
		} else {
			wall := p.Now()
			if st.bornWall.IsZero() {
				st.bornWall = wall
			}
			if st.lastWall.IsZero() {
				st.lastWall = wall
			}
			dt := wall.Sub(st.lastWall).Seconds()
			if dt < 0 {
				dt = 0
			} else if dt > toastFXMaxDtSec {
				dt = toastFXMaxDtSec
			}
			st.lastWall = wall

			targetHover := float32(0)
			if opts.Hovered {
				targetHover = 1
			}
			step := float32(dt * toastFXHoverRate)
			if step > 1 {
				step = 1
			}
			st.hoverEnv += (targetHover - st.hoverEnv) * step

			// Smoothly calm drift speed to 25% when hovered without phase jumps.
			speedScale := 1.0 - 0.75*float64(st.hoverEnv)
			st.simTime += dt * speedScale
			simTime = st.simTime
			hoverEnv = st.hoverEnv

			bornSec := wall.Sub(st.bornWall).Seconds()
			if bornSec >= 0 && bornSec < toastFXSheenDurSec {
				sheenT = float32(bornSec / toastFXSheenDurSec)
			}
			p.AnimationFrameRate(toastFXFPS)
		}

		// icy highlights derive purely from the Ocean Paper palette (no raw color literals).
		icy := pal.Paper
		if pal.Dark {
			icy = pal.Text
		}
		toneCol := opts.ToneCol

		// cardTopY returns the exact Y coordinate along the card's upper rounded contour.
		cardTopY := func(lx float32) float32 {
			if cornerR <= 0 {
				return cardY
			}
			if lx < cornerR {
				dx := cornerR - lx
				sq := cornerR*cornerR - dx*dx
				if sq < 0 {
					sq = 0
				}
				return cardY + cornerR - float32(math.Sqrt(float64(sq)))
			}
			if lx > cardW-cornerR {
				dx := lx - (cardW - cornerR)
				sq := cornerR*cornerR - dx*dx
				if sq < 0 {
					sq = 0
				}
				return cardY + cornerR - float32(math.Sqrt(float64(sq)))
			}
			return cardY
		}

		paintToastFrostCrest(p, st, cardX, cardW, cornerR, cardTopY, toneCol, icy, pal.Dark, opaque, opts.IsTop, simTime, hoverEnv, sheenT)
		paintToastParticles(p, st, cardX, cardY, cardW, skyH, cardTopY, toneCol, icy, pal.Dark, opaque, opts.IsTop, simTime, hoverEnv)
	})
}

func paintToastFrostCrest(
	p *ui.Painter,
	st *toastFXState,
	cardX, cardW, cornerR float32,
	cardTopY func(float32) float32,
	toneCol, icy ui.Color,
	dark, opaque, isTop bool,
	simTime float64,
	hoverEnv, sheenT float32,
) {
	xStart := min(cornerR*0.28, cardW*0.18)
	xEnd := cardW - xStart
	if xEnd <= xStart+6 {
		return
	}

	// Build the contoured upper rim polyline following the card's rounded shoulders.
	var rimPath ui.Path
	for i := 0; i <= toastFXCrestSamples; i++ {
		u := float32(i) / float32(toastFXCrestSamples)
		lx := xStart + (xEnd-xStart)*u
		x := cardX + lx
		y := cardTopY(lx)
		if i == 0 {
			rimPath.MoveTo(x, y)
		} else {
			rimPath.LineTo(x, y)
		}
	}
	rimPath.Cap(ui.RoundCap).Join(ui.RoundJoin)

	// Under Reduce Transparency / High Contrast, omit hazy frost bloom and keep a crisp rim accent.
	if opaque {
		rimAlpha := float32(0.70)
		if !isTop {
			rimAlpha = 0.45
		}
		p.StrokePathGradient(&rimPath, 1.5, ui.LinearGradient{
			Angle: 90,
			Stops: []ui.GradientStop{
				{Color: toneCol.Alpha(0), At: 0},
				{Color: toneCol.Alpha(rimAlpha), At: 0.20},
				{Color: toneCol.Alpha(rimAlpha), At: 0.80},
				{Color: toneCol.Alpha(0), At: 1},
			},
		})
		return
	}

	// Organic contoured frost mound resting along the upper eave (1.5..2.6px on top card).
	thicknessScale := float32(1.0)
	baseOpacity := float32(0.50)
	if !isTop {
		thicknessScale = 0.68
		baseOpacity = 0.28
	}
	if dark {
		baseOpacity = float32(0.48)
		if !isTop {
			baseOpacity = 0.28
		}
	}
	hoverBoost := 1.0 + 0.28*hoverEnv
	crestAlpha := min(baseOpacity*hoverBoost, 0.80)
	crestLift := 1.0 + 0.10*hoverEnv

	var crestPath ui.Path
	for i := 0; i <= toastFXCrestSamples; i++ {
		u := float32(i) / float32(toastFXCrestSamples)
		lx := xStart + (xEnd-xStart)*u
		taper := float32(math.Pow(math.Sin(float64(u)*math.Pi), 0.55))
		wave := float32(1.68) +
			0.48*float32(math.Sin(float64(u)*3.1*math.Pi+float64(st.driftPh1))) +
			0.30*float32(math.Sin(float64(u)*5.7*math.Pi+float64(st.driftPh2))) +
			0.18*float32(math.Cos(float64(u)*8.3*math.Pi+float64(st.driftPh3))) +
			0.12*float32(math.Sin(simTime*0.85+float64(u)*4.2))
		h := max(wave, 0.85) * taper * thicknessScale * crestLift
		x := cardX + lx
		y := cardTopY(lx) - h
		if i == 0 {
			crestPath.MoveTo(x, y)
		} else {
			crestPath.LineTo(x, y)
		}
	}
	for i := toastFXCrestSamples; i >= 0; i-- {
		u := float32(i) / float32(toastFXCrestSamples)
		lx := xStart + (xEnd-xStart)*u
		x := cardX + lx
		y := cardTopY(lx) + 0.85
		crestPath.LineTo(x, y)
	}
	crestPath.Close()

	// Layer 1: translucent tone-tinted frost eave body.
	frostCol := toneCol.Mix(icy, 0.30)
	if dark {
		frostCol = toneCol.Mix(icy, 0.44)
	}
	p.FillPath(&crestPath, frostCol.Alpha(crestAlpha))

	// Layer 2: crisp starlight highlight ridge tracing the upper curve.
	ridgeCol := toneCol.Mix(icy, 0.68)
	ridgeAlpha := min((0.58+0.20*hoverEnv)*thicknessScale, 0.88)
	if dark {
		ridgeAlpha = min((0.68+0.20*hoverEnv)*thicknessScale, 0.92)
	}
	p.StrokePathGradient(&rimPath, 1.25, ui.LinearGradient{
		Angle: 90,
		Stops: []ui.GradientStop{
			{Color: ridgeCol.Alpha(0), At: 0},
			{Color: ridgeCol.Alpha(ridgeAlpha * 0.75), At: 0.16},
			{Color: icy.Alpha(min(ridgeAlpha, 0.85)), At: 0.50},
			{Color: ridgeCol.Alpha(ridgeAlpha * 0.75), At: 0.84},
			{Color: ridgeCol.Alpha(0), At: 1},
		},
	})

	// Layer 3: arrival specular sheen sweep during the first ~750ms.
	if sheenT >= 0 && sheenT < 1 {
		pos := 1.0 - float32(math.Pow(float64(1.0-sheenT), 2.3))
		fade := float32(math.Sin(float64(sheenT) * math.Pi))
		lo := max(pos-0.20, 0)
		hi := min(pos+0.20, 1)
		mid := min(max(pos, lo), hi)
		sheenCol := icy.Mix(toneCol, 0.25).Alpha(0.75 * fade)
		p.StrokePathGradient(&rimPath, 2.2, ui.LinearGradient{
			Angle: 90,
			Stops: []ui.GradientStop{
				{Color: sheenCol.Alpha(0), At: 0},
				{Color: sheenCol.Alpha(0), At: lo},
				{Color: sheenCol, At: mid},
				{Color: sheenCol.Alpha(0), At: hi},
				{Color: sheenCol.Alpha(0), At: 1},
			},
		})
	}
}

func paintToastParticles(
	p *ui.Painter,
	st *toastFXState,
	cardX, cardY, cardW, skyH float32,
	cardTopY func(float32) float32,
	toneCol, icy ui.Color,
	dark, opaque, isTop bool,
	simTime float64,
	hoverEnv float32,
) {
	skySpan := skyH
	alphaScale := float32(1.0)
	if !isTop {
		skySpan = skyH * 0.48
		alphaScale = 0.55
	}
	if opaque {
		alphaScale *= 0.65
	}
	hoverBright := 1.0 + 0.16*hoverEnv

	for _, pt := range st.particles {
		life := float32(math.Mod(float64(pt.phase)+simTime*float64(pt.speed), 1.0))
		if life < 0 {
			life += 1
		}

		const fallEnd float32 = 0.86
		var fallT, settleT float32
		if life <= fallEnd {
			fallT = life / fallEnd
		} else {
			fallT = 1
			settleT = (life - fallEnd) / (1 - fallEnd)
		}

		lxBase := pt.uX * cardW
		sway := float32(math.Sin(simTime*float64(pt.swayFreq)+float64(pt.swayPhase))) * pt.swayAmp * (1.0 - 0.45*fallT)
		lx := min(max(lxBase+sway, 3), cardW-3)

		yStart := cardY - skySpan*pt.skyScale
		yLand := cardTopY(lx) - 0.5
		y := yStart + (yLand-yStart)*fallT
		x := cardX + lx

		fadeIn := float32(1.0)
		if fallT < 0.22 {
			u := fallT / 0.22
			fadeIn = u * u * (3 - 2*u)
		}
		fadeOut := 1.0 - settleT
		twinkle := 0.72 + 0.28*float32(math.Sin(simTime*float64(pt.twinkleFreq)+float64(pt.twinklePhase)))

		baseA := float32(0.58)
		if dark {
			baseA = 0.74
		}
		alpha := min(baseA*fadeIn*fadeOut*twinkle*alphaScale*hoverBright, 0.92)
		if alpha <= 0.02 {
			continue
		}

		rad := pt.radius * (1.0 - 0.28*settleT)
		if rad <= 0.3 {
			continue
		}

		var coreCol ui.Color
		if dark {
			coreCol = toneCol.Mix(icy, 0.34+pt.toneMix*0.48)
		} else {
			// Keep sufficient tone pigment in Light mode so snowflakes read delicately on white Ocean Paper.
			coreCol = toneCol.Mix(icy, pt.toneMix*0.44)
		}

		// Soft luminous halo on larger motes (omitted under opaque/high-contrast).
		if !opaque && rad >= 1.35 {
			haloR := rad * 2.3
			haloA := alpha * 0.22
			if dark {
				haloA = alpha * 0.30
			}
			p.FillRadialGradient(ui.Rect{X: x - haloR, Y: y - haloR, W: 2 * haloR, H: 2 * haloR}, ui.RadialGradient{
				Radius: haloR,
				Stops: []ui.GradientStop{
					{Color: toneCol.Alpha(haloA), At: 0},
					{Color: toneCol.Alpha(0), At: 1},
				},
			}, haloR)
		}

		if pt.isStar {
			var star ui.Path
			sparklePath(&star, x, y, rad*1.25, float32(simTime*0.35)+pt.swayPhase)
			p.FillPath(&star, coreCol.Alpha(alpha))
		} else {
			var dot ui.Path
			dot.Circle(x, y, rad)
			p.FillPath(&dot, coreCol.Alpha(alpha))
		}
	}
}

// ToastCountdownOptions configures the embedded circular countdown progress ring
// drawn around a timed toast's close button.
type ToastCountdownOptions struct {
	TotalDuration time.Duration
	Remaining     time.Duration
	StartedAt     time.Time
	Hovered       bool
	ToneCol       ui.Color
}

type toastCountdownKey struct{}

type toastCountdownState struct {
	lastRemaining time.Duration
	lastStartedAt time.Time
	anchor        time.Time
}

// AttachToastCountdownRing paints a crisp tone-tinted countdown arc around btn
// for timed toasts (TotalDuration > 0), freezing smoothly while hovered and
// rendering nothing for persistent toasts (TotalDuration <= 0).
func AttachToastCountdownRing(c *ui.Context, btn ui.Element, opts ToastCountdownOptions) {
	if opts.TotalDuration <= 0 {
		return
	}
	now := c.Now()
	st := ui.Local(btn, toastCountdownKey{}, func() toastCountdownState {
		return toastCountdownState{
			lastRemaining: opts.Remaining,
			lastStartedAt: opts.StartedAt,
			anchor:        now,
		}
	})
	if st != nil && (st.lastRemaining != opts.Remaining || !st.lastStartedAt.Equal(opts.StartedAt)) {
		st.lastRemaining = opts.Remaining
		st.lastStartedAt = opts.StartedAt
		st.anchor = now
	}

	pal := theme.Ocean()
	btn.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 4 || r.H <= 4 || opts.TotalDuration <= 0 {
			return
		}
		rem := opts.Remaining
		if !opts.Hovered && !opts.StartedAt.IsZero() && st != nil {
			elapsed := p.Now().Sub(st.anchor)
			if elapsed < 0 {
				elapsed = 0
			}
			rem -= elapsed
		}
		if rem < 0 {
			rem = 0
		}
		frac := float32(rem) / float32(opts.TotalDuration)
		if frac > 1 {
			frac = 1
		}

		cx, cy := r.X+r.W*0.5, r.Y+r.H*0.5
		strokeW := theme.ToastBannerCloseRingWidth
		rad := min(r.W, r.H)*0.5 - strokeW*0.65
		if rad <= 2 {
			return
		}

		// Subtle recessed track ring.
		trackAlpha := float32(0.14)
		if pal.Dark {
			trackAlpha = 0.20
		}
		var track ui.Path
		track.Circle(cx, cy, rad)
		p.StrokePath(&track, strokeW*0.85, opts.ToneCol.Alpha(trackAlpha))

		// Clockwise depleting progress arc starting from 12 o'clock.
		if frac > 0.005 {
			steps := int(math.Ceil(float64(toastRingArcSteps) * float64(frac)))
			if steps < 4 {
				steps = 4
			}
			sweep := 2 * math.Pi * float64(frac)
			var arc ui.Path
			for i := 0; i <= steps; i++ {
				a := -math.Pi/2 + sweep*float64(i)/float64(steps)
				px := cx + rad*float32(math.Cos(a))
				py := cy + rad*float32(math.Sin(a))
				if i == 0 {
					arc.MoveTo(px, py)
				} else {
					arc.LineTo(px, py)
				}
			}
			arc.Cap(ui.RoundCap)
			arcAlpha := float32(0.76)
			if opts.Hovered {
				arcAlpha = 0.92
			}
			p.StrokePath(&arc, strokeW, opts.ToneCol.Alpha(arcAlpha))
		}

		if !opts.Hovered && !opts.StartedAt.IsZero() && !p.Preferences().ReduceMotion && !testing.Testing() && frac > 0 {
			p.AnimationFrameRate(toastFXFPS)
		}
	})
}
