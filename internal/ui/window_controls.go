package ui

import (
	"runtime"
	"sync"

	"block/internal/icons"
	"block/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Windows' own caption buttons are flat 46×32 rectangles glued to the window
// corner with a square grey hover, out of place next to the floating capsules.
// The main window hides them (mygo.WindowOptions.HideWindowButtons) and draws
// these instead: a capsule in glass shells, plain chrome buttons in solid ones.

// WindowControlHooks connect the drawn controls to the host window.
type WindowControlHooks struct {
	IsMaximized    func() bool
	Minimize       func()
	ToggleMaximize func()
	Close          func()
}

var (
	windowControlsMu    sync.RWMutex
	windowControlsHooks *WindowControlHooks
)

// CustomWindowControls reports whether the main window draws its own
// minimize / maximize / close buttons instead of the system's.
func CustomWindowControls() bool { return runtime.GOOS == "windows" }

// SetWindowControlHooks registers the main window behind the drawn controls.
func SetWindowControlHooks(h WindowControlHooks) {
	windowControlsMu.Lock()
	windowControlsHooks = &h
	windowControlsMu.Unlock()
}

func currentWindowControlHooks() *WindowControlHooks {
	windowControlsMu.RLock()
	defer windowControlsMu.RUnlock()
	return windowControlsHooks
}

// WindowControlsDrawn reports whether the drawn window controls are on screen.
func WindowControlsDrawn() bool { return windowControlsShown() }

func windowControlsShown() bool {
	return CustomWindowControls() && currentWindowControlHooks() != nil && !isWindowFullscreen()
}

func windowControlsGeometry() (btn, padX, gap, top, right, h float32, capsule bool) {
	if theme.GlassShellEnabled() {
		// The titlebar capsules float GlassShellPad inside the paper card, which
		// itself sits GlassShellPad inside the window: match both insets so the
		// controls line up with them instead of straddling the card's corner.
		inset := 2 * theme.GlassShellPad
		return theme.GlassCapsuleBtnSize, theme.Space4, theme.Space2,
			inset, inset, theme.GlassCapsuleHeight, true
	}
	return theme.ChromeBoxSize, 0, theme.Space2,
		(theme.TitleBarHeight - theme.ChromeBoxSize) / 2, theme.Space8, theme.ChromeBoxSize, false
}

// windowControlsInset is the room the drawn controls take from the window's
// right edge, matching what c.TitleBar().Right reports for system buttons.
func windowControlsInset() float32 {
	btn, padX, gap, _, right, _, _ := windowControlsGeometry()
	return right + 2*padX + 3*btn + 2*gap
}

// TitleBar is c.TitleBar() that also keeps clear of the drawn window controls.
func TitleBar() ui.TitleBar {
	c := ui.Current()
	tb := c.TitleBar().Get()
	if tb.Right > 0 || !windowControlsShown() {
		return tb
	}
	tb.Right = windowControlsInset()
	band := theme.TitleBarHeight
	if theme.GlassShellEnabled() {
		band = theme.GlassTitlebarHeight
	}
	tb.Height = max(tb.Height, band)
	tb.Bottom = max(tb.Bottom, band)
	return tb
}

// RenderWindowControls draws the window controls at the top-right corner,
// above every other layer, as the system's buttons sit.
func RenderWindowControls() {
	if !windowControlsShown() {
		return
	}
	h := currentWindowControlHooks()
	btn, padX, gap, top, right, height, capsule := windowControlsGeometry()
	radius := theme.RadiusMD
	if capsule {
		radius = theme.RadiusPill
	}
	maximized := h.IsMaximized != nil && h.IsMaximized()

	PersistentOverlayContent("window-controls", func() {
		row := ui.Row().Key("window-controls").Style(s.Position(s.Absolute), s.Top(top), s.Right(right), s.Height(height), s.Padding(0, padX, 0, padX), s.Gap(gap), s.Align(s.Center), s.ZIndex(100))
		if capsule {
			row = GlassToolbarCapsuleSurface(row)
		}
		row.Children(func() {
			minBtn := IconButton(icons.Minus, IconButtonOptions{
				ID:          "window-minimize",
				Label:       theme.Tr("最小化", "Minimize"),
				Size:        btn,
				Radius:      radius,
				ChromeHover: true,
			})
			if h.Minimize != nil {
				minBtn.OnClick(h.Minimize)
			}

			maxIcon, maxLabel := icons.WindowMax, theme.Tr("最大化", "Maximize")
			if maximized {
				maxIcon, maxLabel = icons.WindowRestore, theme.Tr("还原", "Restore")
			}
			maxBtn := IconButton(maxIcon, IconButtonOptions{
				ID:          "window-maximize",
				Label:       maxLabel,
				Size:        btn,
				Radius:      radius,
				ChromeHover: true,
			}).MaximizeButton()
			if h.ToggleMaximize != nil {
				maxBtn.OnClick(h.ToggleMaximize)
			}

			closeBtn := IconButton(icons.Close, IconButtonOptions{
				ID:     "window-close",
				Label:  theme.Tr("关闭", "Close"),
				Size:   btn,
				Radius: radius,
				Danger: true,
			})
			if h.Close != nil {
				closeBtn.OnClick(h.Close)
			}
		})
	})
}
