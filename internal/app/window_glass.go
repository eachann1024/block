package app

import (
	"runtime"
	"sync"

	"block/internal/model"
	"block/internal/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// One worker per main window applies the latest requested material.
var mainGlass struct {
	sync.Mutex
	win      *mygo.Window
	wanted   mygo.Vibrancy
	applying bool
}

// MainWindowVibrancy returns the material the main window should show for st.
func MainWindowVibrancy(st model.AppState) mygo.Vibrancy {
	if !theme.WindowGlassSupported() || !st.WindowGlassOn() {
		return mygo.VibrancyNone
	}
	if runtime.GOOS == "darwin" {
		// Liquid Glass on macOS 26+ (the popover material before it): the desktop
		// reads through vividly, as in Tahoe's own sidebars.
		return mygo.VibrancyGlass
	}
	return mygo.VibrancyMica
}

// InitWindowGlass records the material the main window was created with.
func InitWindowGlass(win *mygo.Window, created mygo.Vibrancy) {
	mainGlass.Lock()
	mainGlass.win, mainGlass.wanted, mainGlass.applying = win, created, false
	mainGlass.Unlock()
	theme.SetWindowGlassAtLaunch(created != mygo.VibrancyNone)
}

// syncWindowGlass applies the glass setting to the main window and reports whether
// the shell ground should let the material read through this frame.
func (w *Workspace) syncWindowGlass(c *ui.Context, st model.AppState) bool {
	want := MainWindowVibrancy(st)
	if win := w.Window(); win != nil {
		mainGlass.Lock()
		if mainGlass.win == win && mainGlass.wanted != want {
			mainGlass.wanted = want
			if !mainGlass.applying {
				mainGlass.applying = true
				go applyWindowGlass(win)
			}
		}
		mainGlass.Unlock()
	}
	return theme.WindowGlassActive(c, st.WindowGlassOn())
}

// SetVibrancy waits on the main loop and invalidates the window itself.
// Never hold the lock across it or apply a replacement window's preference.
func applyWindowGlass(win *mygo.Window) {
	mainGlass.Lock()
	for mainGlass.win == win {
		next := mainGlass.wanted
		mainGlass.Unlock()
		win.SetVibrancy(next)
		mainGlass.Lock()
		if mainGlass.win == win && mainGlass.wanted == next {
			mainGlass.applying = false
			break
		}
	}
	mainGlass.Unlock()
}
