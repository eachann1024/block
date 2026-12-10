package ui

import (
	"math"
	"time"

	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

// VideoTheaterState tracks one player's true fullscreen mode: the video covers the whole window on a
// black stage, the window goes native fullscreen, and the controls and pointer hide while it plays.
type VideoTheaterState struct {
	Active bool

	enteredFullscreen bool
	sawFullscreen     bool
	lastActive        time.Time
	pointerX          float32
	pointerY          float32
	hasPointer        bool
}

// windowFullscreenBusy reports whether a native fullscreen transition may still be animating.
func windowFullscreenBusy() bool {
	windowFullscreenMu.RLock()
	at := windowFullscreenAt
	windowFullscreenMu.RUnlock()
	return !at.IsZero() && time.Since(at) < windowFullscreenCooldown
}

// Enter starts fullscreen playback, taking the window fullscreen unless it already is.
func (t *VideoTheaterState) Enter() {
	if t == nil || t.Active || windowFullscreenBusy() {
		return
	}
	t.Active = true
	t.enteredFullscreen, t.sawFullscreen = false, false
	t.lastActive = time.Time{}
	t.hasPointer = false
	if hasWindowFullscreen() && !isWindowFullscreen() {
		t.enteredFullscreen = true
		setWindowFullscreen(true)
	}
}

// Leave ends fullscreen playback on the user's request; ignored while the window is still animating
// into fullscreen, since leaving mid-transition would strand the window there.
func (t *VideoTheaterState) Leave() {
	if t == nil || !t.Active || (t.enteredFullscreen && windowFullscreenBusy()) {
		return
	}
	t.Exit()
}

// Exit ends fullscreen playback now and restores the window if this player took it fullscreen.
func (t *VideoTheaterState) Exit() {
	if t == nil || !t.Active {
		return
	}
	t.Active = false
	if t.enteredFullscreen && isWindowFullscreen() {
		setWindowFullscreen(false)
	}
	t.enteredFullscreen, t.sawFullscreen = false, false
}

// RenderVideoTheater draws player over the whole window while th is active. opts carries the
// player's identity and callbacks; layout, keyboard and fullscreen fields are set here.
func RenderVideoTheater(c *ui.Context, player *ui.VideoPlayer, st *VideoControlState, th *VideoTheaterState, opts VideoPlayerOptions) {
	if th == nil || !th.Active || player == nil || st == nil {
		return
	}
	// The window left native fullscreen some other way (green button, system shortcut): follow it out.
	if th.enteredFullscreen {
		if isWindowFullscreen() {
			th.sawFullscreen = true
		} else if th.sawFullscreen {
			th.Exit()
			c.Invalidate()
			return
		}
	}
	if opts.ID == "" {
		opts.ID = "video-player"
	}
	ui.Overlay(c, func() {
		pal := theme.Ocean()
		layer := ui.Box(c.Key(opts.ID + "-theater")).
			Absolute().Left(0).Right(0).Top(0).Bottom(0).
			Background(pal.LightboxStageBG()).
			Modal().Role(ui.RoleDialog).Label(opts.Label).
			Transition(lightboxLayerTransition())
		ApplyUIFontFeatures(layer)
		Probe(layer, opts.ID+"-theater")

		now := c.Now()
		wake := func() { th.lastActive = now }
		if th.lastActive.IsZero() {
			wake()
		}
		if px, py, ok := layer.PointerPosition(); ok {
			if !th.hasPointer || math.Abs(float64(px-th.pointerX)) > 1 || math.Abs(float64(py-th.pointerY)) > 1 {
				th.pointerX, th.pointerY, th.hasPointer = px, py, true
				wake()
			}
		}
		if layer.OverlayShortcut(0, ui.KeyEscape) {
			th.Leave()
			c.Invalidate()
			return
		}

		chromeHidden := false
		if player.Playing() && !st.Scrubbing && !st.VolScrubbing && !st.SpeedMenuOpen && !st.DockHovered && !st.menuOpen {
			if idle := now.Sub(th.lastActive); idle >= lightboxChromeIdleHide {
				chromeHidden = true
			} else {
				c.After(lightboxChromeIdleHide - idle + 20*time.Millisecond)
			}
		}

		w, h := c.Size()
		onInteract := opts.OnInteract
		opts.StageWidth, opts.StageHeight = w, h
		opts.InLightbox = true
		opts.FollowTheme = false
		opts.CaptureKeys = false
		opts.HandleKeyboard = true
		opts.AllowVolumeKeys = true
		opts.KeyboardOverlay = &layer
		opts.IsFullscreen = true
		opts.ChromeHidden = chromeHidden
		opts.OnToggleFullscreen = func() {
			th.Leave()
			c.Invalidate()
		}
		opts.OnInteract = func() {
			wake()
			if onInteract != nil {
				onInteract()
			}
		}
		layer.Children(func() {
			RenderVideoPlayer(c, player, st, opts)
		})
	})
}
