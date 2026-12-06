//go:build darwin

package modals

import (
	"sync"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
	"golang.org/x/sys/unix"
)

const (
	nsEventMaskKeyDown = 1 << 10
	nsShiftKeyMask     = 1 << 17
	nsControlKeyMask   = 1 << 18
	nsOptionKeyMask    = 1 << 19
	nsCommandKeyMask   = 1 << 20
	nsDeviceModMask    = nsShiftKeyMask | nsControlKeyMask | nsOptionKeyMask | nsCommandKeyMask
	macKeyCodeW        = 0x0D
	macKeyCodeEscape   = 0x35
)

type searchWinKeyEntry struct {
	onCmdW func()
	onEsc  func()
}

var searchWinKeyMon struct {
	mu      sync.Mutex
	monitor objc.ID
	block   objc.Block
	windows map[objc.ID]searchWinKeyEntry
}

// EnsureWindowSurfaceFocus makes MyGoSurfaceView the window's first responder
// on macOS. mygo@v0.9.2 calls makeFirstResponder: before setContentView:, so a
// freshly created window keeps the NSWindow itself as first responder until the
// first mouse click, preventing Escape and keyboard shortcuts from reaching the
// surface when a window or panel is summoned via hotkey.
func EnsureWindowSurfaceFocus(win *mygo.Window) {
	if win == nil || !mygo.App.IsReady() {
		return
	}
	mygo.RunOnMain(func() {
		ensureSurfaceFirstResponderMain(win)
	})
}

func findSurfaceView(nsWin objc.ID) objc.ID {
	if nsWin == 0 {
		return 0
	}
	contentView := objc.Send[objc.ID](nsWin, objc.RegisterName("contentView"))
	if contentView == 0 {
		return 0
	}
	surfaceCls := objc.GetClass("MyGoSurfaceView")
	if surfaceCls == 0 {
		return 0
	}
	isKindSel := objc.RegisterName("isKindOfClass:")
	if objc.Send[bool](contentView, isKindSel, uintptr(surfaceCls)) {
		return contentView
	}
	subviews := objc.Send[objc.ID](contentView, objc.RegisterName("subviews"))
	if subviews == 0 {
		return 0
	}
	count := objc.Send[uintptr](subviews, objc.RegisterName("count"))
	objAtSel := objc.RegisterName("objectAtIndex:")
	for i := uintptr(0); i < count; i++ {
		sub := objc.Send[objc.ID](subviews, objAtSel, i)
		if sub != 0 && objc.Send[bool](sub, isKindSel, uintptr(surfaceCls)) {
			return sub
		}
	}
	return 0
}

func ensureSurfaceFirstResponderMain(win *mygo.Window) {
	if win == nil {
		return
	}
	handle := win.NativeHandle()
	if handle == 0 {
		return
	}
	nsWin := objc.ID(handle)
	surfaceView := findSurfaceView(nsWin)
	if surfaceView == 0 {
		return
	}
	objc.Send[objc.ID](nsWin, objc.RegisterName("setInitialFirstResponder:"), surfaceView)
	if objc.Send[objc.ID](nsWin, objc.RegisterName("firstResponder")) != surfaceView {
		objc.Send[bool](nsWin, objc.RegisterName("makeFirstResponder:"), surfaceView)
	}
}

func isSurfaceComposing(nsWin objc.ID) bool {
	if nsWin == 0 {
		return false
	}
	fr := objc.Send[objc.ID](nsWin, objc.RegisterName("firstResponder"))
	if fr == 0 {
		return false
	}
	hasMarkedSel := objc.RegisterName("hasMarkedText")
	if !objc.Send[bool](fr, objc.RegisterName("respondsToSelector:"), hasMarkedSel) {
		return false
	}
	return objc.Send[bool](fr, hasMarkedSel)
}

func nsEventCharsIgnoringMods(ev objc.ID) string {
	str := objc.Send[objc.ID](ev, objc.RegisterName("charactersIgnoringModifiers"))
	if str == 0 {
		return ""
	}
	cstr := objc.Send[*byte](str, objc.RegisterName("UTF8String"))
	if cstr == nil {
		return ""
	}
	return unix.BytePtrToString(cstr)
}

func isMacKeyW(ev objc.ID, keyCode uint16) bool {
	chars := nsEventCharsIgnoringMods(ev)
	if chars == "w" || chars == "W" {
		return true
	}
	if (chars == "" || chars[0] > 127) && keyCode == macKeyCodeW {
		return true
	}
	return false
}

func installSearchWindowKeyMonitor(win *mygo.Window, onCmdW, onEsc func()) {
	if win == nil || !mygo.App.IsReady() {
		return
	}
	mygo.RunOnMain(func() {
		handle := win.NativeHandle()
		if handle == 0 {
			return
		}
		nsWin := objc.ID(handle)
		searchWinKeyMon.mu.Lock()
		if searchWinKeyMon.windows == nil {
			searchWinKeyMon.windows = map[objc.ID]searchWinKeyEntry{}
		}
		searchWinKeyMon.windows[nsWin] = searchWinKeyEntry{onCmdW: onCmdW, onEsc: onEsc}
		needMonitor := searchWinKeyMon.monitor == 0
		searchWinKeyMon.mu.Unlock()
		if !needMonitor {
			return
		}

		blk := objc.NewBlock(func(_ objc.Block, ev objc.ID) objc.ID {
			if ev == 0 {
				return ev
			}
			evWin := objc.Send[objc.ID](ev, objc.RegisterName("window"))
			if evWin == 0 {
				return ev
			}
			searchWinKeyMon.mu.Lock()
			entry, ok := searchWinKeyMon.windows[evWin]
			searchWinKeyMon.mu.Unlock()
			if !ok {
				return ev
			}
			if !objc.Send[bool](evWin, objc.RegisterName("isVisible")) {
				return ev
			}

			mods := objc.Send[uint](ev, objc.RegisterName("modifierFlags")) & nsDeviceModMask
			keyCode := objc.Send[uint16](ev, objc.RegisterName("keyCode"))

			if mods == nsCommandKeyMask && isMacKeyW(ev, keyCode) {
				if entry.onCmdW != nil {
					entry.onCmdW()
				}
				return 0
			}
			if mods == 0 && keyCode == macKeyCodeEscape {
				if isSurfaceComposing(evWin) {
					return ev
				}
				if entry.onEsc != nil {
					entry.onEsc()
				}
				return 0
			}

			// Ensure surface view holds firstResponder for normal typing & shortcuts.
			if surfaceView := findSurfaceView(evWin); surfaceView != 0 {
				if objc.Send[objc.ID](evWin, objc.RegisterName("firstResponder")) == evWin {
					objc.Send[bool](evWin, objc.RegisterName("makeFirstResponder:"), surfaceView)
				}
			}
			return ev
		})

		mon := objc.Send[objc.ID](
			objc.ID(objc.GetClass("NSEvent")),
			objc.RegisterName("addLocalMonitorForEventsMatchingMask:handler:"),
			uintptr(nsEventMaskKeyDown),
			blk,
		)
		if mon != 0 {
			objc.Send[objc.ID](mon, objc.RegisterName("retain"))
		}
		searchWinKeyMon.mu.Lock()
		searchWinKeyMon.block = blk
		searchWinKeyMon.monitor = mon
		searchWinKeyMon.mu.Unlock()
	})
}
