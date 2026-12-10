package ui

import (
	"sync"
	"sync/atomic"
	"testing"

	"block/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Smoke overlay & target bounds probe registry (matching thinkly-fast/src/ui/smoke_overlay.rs).
var (
	smokeActive atomic.Bool
	smokeMu     sync.RWMutex
	boundsMap   = make(map[string]ui.Rect)
	pulseSeq    uint64
	pulsePoint  *ui.Point
	stepText    string
	stepPassed  *bool
)

func EnableSmokeMode() {
	smokeActive.Store(true)
}

func DisableSmokeMode() {
	smokeActive.Store(false)
	smokeMu.Lock()
	clear(boundsMap)
	smokeMu.Unlock()
}

func IsSmokeActive() bool {
	return smokeActive.Load()
}

// IsProbeEnabled reports whether layout probe bounds recording is active
// (enabled only during smoke/automation runs or Go unit tests).
func IsProbeEnabled() bool {
	return smokeActive.Load() || testing.Testing()
}

func RecordBounds(id string, r ui.Rect) {
	if !IsProbeEnabled() || id == "" {
		return
	}
	smokeMu.Lock()
	boundsMap[id] = r
	smokeMu.Unlock()
}

func TargetBounds(id string) (ui.Rect, bool) {
	smokeMu.RLock()
	r, ok := boundsMap[id]
	smokeMu.RUnlock()
	return r, ok && r.W > 0 && r.H > 0
}

func TargetCenter(id string) (ui.Point, bool) {
	r, ok := TargetBounds(id)
	if !ok {
		return ui.Point{}, false
	}
	return ui.Point{X: r.X + r.W*0.5, Y: r.Y + r.H*0.5}, true
}

func AllTargets() map[string]ui.Rect {
	smokeMu.RLock()
	defer smokeMu.RUnlock()
	cp := make(map[string]ui.Rect, len(boundsMap))
	for k, v := range boundsMap {
		cp[k] = v
	}
	return cp
}

func ClearTargets() {
	if !IsProbeEnabled() {
		return
	}
	smokeMu.Lock()
	clear(boundsMap)
	smokeMu.Unlock()
}

func ResetSmoke() {
	smokeMu.Lock()
	clear(boundsMap)
	pulseSeq = 0
	pulsePoint = nil
	stepText = ""
	stepPassed = nil
	smokeMu.Unlock()
}

func SetSmokeStep(pt *ui.Point, text string) {
	smokeMu.Lock()
	pulseSeq++
	if pt != nil {
		cp := *pt
		pulsePoint = &cp
	} else {
		pulsePoint = nil
	}
	stepText = text
	smokeMu.Unlock()
}

func SetSmokeFinished(passed bool, summary string) {
	smokeMu.Lock()
	p := passed
	stepPassed = &p
	pulsePoint = nil
	stepText = summary
	smokeMu.Unlock()
}

// Probe attaches a layout-bounds recorder to `el` under `id` so both in-process
// smoke tests and external automation runners can query exact live bounds.
func Probe(el ui.Element, id string) ui.Element {
	if !IsProbeEnabled() || !el.Valid() || id == "" {
		return el
	}
	el.DrawOver(func(_ *ui.Painter, r ui.Rect) {
		RecordBounds(id, r)
	})
	return el
}

// RenderSmokeHUD draws the non-interactive click ripple and bottom step HUD pill
// when smoke mode is active.
func RenderSmokeHUD() {
	if !IsSmokeActive() {
		return
	}
	smokeMu.RLock()
	pt := pulsePoint
	txt := stepText
	passed := stepPassed
	smokeMu.RUnlock()

	if pt == nil && txt == "" {
		return
	}
	pal := theme.Ocean()
	ui.Overlay(func() {
		layer := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0)).IgnoreInput(true).AccessHidden(true)
		ApplyUIFontFeatures(layer)
		layer.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if pt != nil {
				r := float32(22)
				// TODO(mygo 1.0): .Left(pt.X - r) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Top(pt.Y - r) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(pal.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(pal.Accent.Alpha(0.16)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Position(s.Absolute), s.Left(pt.X-r), s.Top(pt.Y-r), s.Width(r*2), s.Height(r*2), s.Radius(theme.RadiusPill), s.BorderWidth(2), s.BorderColor(pal.Accent), s.Background(pal.Accent.Alpha(0.16))).IgnoreInput(true)
				// TODO(mygo 1.0): .Left(pt.X - 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Top(pt.Y - 4) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(pal.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(s.Position(s.Absolute), s.Left(pt.X-4), s.Top(pt.Y-4), s.Width(8), s.Height(8), s.Radius(theme.RadiusPill), s.Background(pal.Accent)).IgnoreInput(true)
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if txt != "" {
				dotColor := pal.Accent
				if passed != nil {
					if *passed {
						dotColor = pal.Success
					} else {
						dotColor = pal.Danger
					}
				}
				ui.Row().Style(s.Position(s.Absolute), s.Bottom(20), s.Left(0), s.Right(0), s.Justify(s.Center)).IgnoreInput(true).Children(func() {
					// TODO(mygo 1.0): .Background(pal.Paper) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(dotColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					banner := ui.Row().Style(s.Height(theme.HeightLarge), s.Padding(0, theme.Space16, 0, theme.Space16), s.Gap(theme.Space8), s.Align(s.Center), s.Radius(theme.RadiusMD), s.Background(pal.Paper), s.BorderWidth(1), s.BorderColor(dotColor)).
						IgnoreInput(true).
						Children(func() {
							// TODO(mygo 1.0): .Background(dotColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(s.Width(8), s.Height(8), s.NoShrink(true), s.Radius(theme.RadiusPill), s.Background(dotColor))
							// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(txt).Style(s.FontSize(theme.FontBody), s.FontWeight(s.Weight(theme.WeightControl)), s.TextColor(pal.Text), s.SingleLine(true))
						})
					Elevate(banner, theme.ElevationPopover)
				})
			}
		})
	})
}
