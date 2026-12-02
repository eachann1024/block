//go:build darwin

package app

import (
	"math"
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

// macOS draws the traffic lights at a fixed size, so the whole-interface zoom
// cannot shrink them. Instead their row follows the zoomed titlebar: mygo only
// takes TrafficLightPosition at creation and lays them out again (at that Y)
// after resizes and appearance changes, so each render re-checks and moves them
// back onto the zoomed capsule center line.

type nsPoint struct{ X, Y float64 }
type nsSize struct{ W, H float64 }
type nsRect struct {
	Origin nsPoint
	Size   nsSize
}

var trafficSync struct {
	mu      sync.Mutex
	win     *mygo.Window
	baseX   float64
	baseY   float64
	zoom    float64
	pending atomic.Bool
}

// InitTrafficLights records the creation-time traffic light position of win.
func InitTrafficLights(win *mygo.Window, x, y int) {
	trafficSync.mu.Lock()
	trafficSync.win, trafficSync.baseX, trafficSync.baseY, trafficSync.zoom = win, float64(x), float64(y), 1
	trafficSync.mu.Unlock()
	win.OnResize(func() { scheduleTrafficLights(0) })
}

// syncTrafficLights runs each frame: at 100% mygo's own layout is already right,
// otherwise re-check, since mygo may have put them back at the creation Y.
func syncTrafficLights(zoom float32) {
	trafficSync.mu.Lock()
	changed := trafficSync.zoom != float64(zoom)
	trafficSync.mu.Unlock()
	if changed || zoom != 1 {
		scheduleTrafficLights(zoom)
	}
}

// scheduleTrafficLights re-aligns the traffic lights for zoom (0 keeps the last one).
func scheduleTrafficLights(zoom float32) {
	trafficSync.mu.Lock()
	if zoom > 0 {
		trafficSync.zoom = float64(zoom)
	}
	win := trafficSync.win
	trafficSync.mu.Unlock()
	if win == nil || !trafficSync.pending.CompareAndSwap(false, true) {
		return
	}
	go mygo.RunOnMain(func() {
		trafficSync.pending.Store(false)
		trafficSync.mu.Lock()
		x, y, z := trafficSync.baseX, trafficSync.baseY, trafficSync.zoom
		trafficSync.mu.Unlock()
		layoutTrafficLights(win, x, y, z)
	})
}

func layoutTrafficLights(win *mygo.Window, baseX, baseY, zoom float64) {
	handle := win.NativeHandle()
	if handle == 0 || win.IsFullScreen() {
		return
	}
	nsWin := objc.ID(handle)
	btnSel := objc.RegisterName("standardWindowButton:")
	frameSel := objc.RegisterName("frame")
	closeBtn := objc.Send[objc.ID](nsWin, btnSel, uintptr(0))
	mini := objc.Send[objc.ID](nsWin, btnSel, uintptr(1))
	if closeBtn == 0 || mini == 0 {
		return
	}
	container := objc.Send[objc.ID](objc.Send[objc.ID](closeBtn, objc.RegisterName("superview")), objc.RegisterName("superview"))
	if container == 0 {
		return
	}
	btn := objc.Send[nsRect](closeBtn, frameSel)
	half := btn.Size.H / 2
	// Keep the button center on the zoomed center line it had at 100%.
	y := math.Round((baseY+half)*zoom - half)
	if y < 4 {
		y = 4
	}
	height := btn.Size.H + 2*y
	winFrame := objc.Send[nsRect](nsWin, frameSel)
	cf := objc.Send[nsRect](container, frameSel)
	if btn.Origin.Y == y && btn.Origin.X == baseX && cf.Size.H == height {
		return
	}
	cf.Size.H = height
	cf.Origin.Y = winFrame.Size.H - height
	objc.Send[objc.ID](container, objc.RegisterName("setFrame:"), cf)
	gap := objc.Send[nsRect](mini, frameSel).Origin.X - btn.Origin.X
	originSel := objc.RegisterName("setFrameOrigin:")
	for i := uintptr(0); i < 3; i++ {
		b := objc.Send[objc.ID](nsWin, btnSel, i)
		if b != 0 {
			objc.Send[objc.ID](b, originSel, nsPoint{baseX + float64(i)*gap, y})
		}
	}
}
