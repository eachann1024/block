//go:build darwin

package modals

import (
	"sync"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

// keepWindowOnAppHide keeps the window on screen when the app is hidden
// (⌘H, Raycast "Hide App"): Quick Note is a desktop sticky that should
// outlive the editor window, and only its own toggle hides it.
func keepWindowOnAppHide(win *mygo.Window) {
	if win == nil || !mygo.App.IsReady() {
		return
	}
	mygo.RunOnMain(func() {
		handle := win.NativeHandle()
		if handle == 0 {
			return
		}
		objc.ID(handle).Send(objc.RegisterName("setCanHide:"), false)
	})
}

var appUnhide struct {
	once  sync.Once
	block objc.Block
	token objc.ID
}

// OnAppUnhide calls fn every time the app comes back from being hidden.
// A window that stays on screen while the app is hidden (keepWindowOnAppHide)
// keeps the system from bringing the other windows to the front on unhide,
// so the caller raises the main window itself.
func OnAppUnhide(fn func()) {
	if fn == nil || !mygo.App.IsReady() {
		return
	}
	appUnhide.once.Do(func() {
		mygo.RunOnMain(func() {
			// Deferred one turn: AppKit is still restoring windows while it posts.
			appUnhide.block = objc.NewBlock(func(_ objc.Block, _ objc.ID) {
				go mygo.RunOnMain(fn)
			})
			name := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), "NSApplicationDidUnhideNotification")
			center := objc.ID(objc.GetClass("NSNotificationCenter")).Send(objc.RegisterName("defaultCenter"))
			appUnhide.token = center.Send(objc.RegisterName("addObserverForName:object:queue:usingBlock:"), name, uintptr(0), uintptr(0), appUnhide.block)
			if appUnhide.token != 0 {
				appUnhide.token.Send(objc.RegisterName("retain"))
			}
		})
	})
}
