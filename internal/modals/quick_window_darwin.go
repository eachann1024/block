//go:build darwin

package modals

import (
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
