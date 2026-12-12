//go:build darwin

package app

import (
	"math"
	"sync"

	blockui "block/internal/ui"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

// AppKit keeps the native buttons at a fixed size. Only their center line
// follows the title bar when the shell or the whole-interface zoom changes.

type nsPoint struct{ X, Y float64 }
type nsSize struct{ W, H float64 }
type nsRect struct {
	Origin nsPoint
	Size   nsSize
}

var trafficSync struct {
	mu      sync.Mutex
	win     *mygo.Window
	launch  mygo.Point
	radius  float64
	zoom    float32
	x       float64
	centerY float64
	pending bool
}

// InitTrafficLights records the position MyGo restores on native relayout.
func InitTrafficLights(win *mygo.Window, x, y int) {
	blockui.SetMacLaunchTrafficX(x)
	trafficSync.mu.Lock()
	trafficSync.win = win
	trafficSync.launch = mygo.Point{X: x, Y: y}
	trafficSync.zoom, trafficSync.centerY, trafficSync.radius = 1, 0, 0
	trafficSync.mu.Unlock()
	realign := func() { syncTrafficLights(0) }
	win.OnResize(realign)
	win.OnLeaveFullScreen(realign)
	win.OnShow(realign)
}

// A zero zoom requests a native relayout using the last render's scale.
func syncTrafficLights(zoom float32) {
	_, left, center := blockui.MainTitleBarGeometry()
	trafficSync.mu.Lock()
	force := zoom <= 0
	if !force {
		trafficSync.zoom = zoom
	}
	x, centerY := float64(left), float64(center*trafficSync.zoom)
	changed := x != trafficSync.x || centerY != trafficSync.centerY
	trafficSync.x, trafficSync.centerY = x, centerY
	// MyGo can restore the launch position on appearance changes as well.
	// Skip per-frame work only when the native layout already matches.
	launch := trafficSync.launch
	matchesLaunch := x == float64(launch.X) && centerY == float64(launch.Y)+trafficSync.radius
	if trafficSync.win == nil || trafficSync.pending || (!force && !changed && matchesLaunch) {
		trafficSync.mu.Unlock()
		return
	}
	trafficSync.pending = true
	trafficSync.mu.Unlock()
	go mygo.RunOnMain(func() {
		trafficSync.mu.Lock()
		trafficSync.pending = false
		win, x, centerY := trafficSync.win, trafficSync.x, trafficSync.centerY
		trafficSync.mu.Unlock()
		layoutTrafficLights(win, x, centerY)
	})
}

func layoutTrafficLights(win *mygo.Window, baseX, centerY float64) {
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
	radius := btn.Size.H / 2
	trafficSync.mu.Lock()
	trafficSync.radius = radius
	trafficSync.mu.Unlock()
	y := max(4, math.Round(centerY-radius))
	height := btn.Size.H + 2*y
	winFrame := objc.Send[nsRect](nsWin, frameSel)
	cf := objc.Send[nsRect](container, frameSel)
	if btn.Origin.Y == y && btn.Origin.X == baseX && cf.Size.H == height && cf.Origin.Y == winFrame.Size.H-height {
		return
	}
	gap := objc.Send[nsRect](mini, frameSel).Origin.X - btn.Origin.X
	cf.Size.H = height
	cf.Origin.Y = winFrame.Size.H - height
	objc.Send[objc.ID](container, objc.RegisterName("setFrame:"), cf)
	originSel := objc.RegisterName("setFrameOrigin:")
	for i := uintptr(0); i < 3; i++ {
		b := objc.Send[objc.ID](nsWin, btnSel, i)
		if b != 0 {
			objc.Send[objc.ID](b, originSel, nsPoint{baseX + float64(i)*gap, y})
		}
	}
}
