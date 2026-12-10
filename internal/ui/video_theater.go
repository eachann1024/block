package ui

import (
	"math"
	"time"

	"block/internal/theme"
	s "github.com/egoist/mygo/style"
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

// followWindow ends fullscreen playback when the window left native fullscreen some other way
// (green button, system shortcut); it reports whether it did.
func (t *VideoTheaterState) followWindow() bool {
	if !t.enteredFullscreen {
		return false
	}
	if isWindowFullscreen() {
		t.sawFullscreen = true
		return false
	}
	if !t.sawFullscreen {
		return false
	}
	t.Exit()
	return true
}

// RenderVideoTheaterCurtain keeps the window covered by the black stage while th waits for its next
// video to load, so switching videos in fullscreen never flashes the app underneath. id is the
// player's ID.
func RenderVideoTheaterCurtain(id string, th *VideoTheaterState) {
	c := ui.Current()
	if th == nil || !th.Active {
		return
	}
	if th.followWindow() {
		InvalidateContext(c)
		return
	}
	PersistentOverlayShell(id+"-theater-blank", nil, func(_ *OverlaySlot) {
		ui.Box().Key(id+"-theater").
			Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Background(theme.Ocean().LightboxStageBG()), s.Cursor(s.CursorNone), lightboxLayerTransition()).Modal().TabStop(false).FocusRing(false)
	}, nil)
}

// RenderVideoTheater draws player over the whole window while th is active. opts carries the
// player's identity and callbacks; layout, keyboard and fullscreen fields are set here.
func RenderVideoTheater(player *ui.VideoPlayer, st *VideoControlState, th *VideoTheaterState, opts VideoPlayerOptions) {
	c := ui.Current()
	if th == nil || !th.Active || player == nil || st == nil {
		return
	}
	if th.followWindow() {
		InvalidateContext(c)
		return
	}
	if opts.ID == "" {
		opts.ID = "video-player"
	}
	closeTheater := func() {
		th.Leave()
		InvalidateContext(c)
	}
	PersistentOverlayShell(opts.ID+"-theater", closeTheater, func(slot *OverlaySlot) {
		pal := theme.Ocean()
		layer := ui.Box().Key(opts.ID+"-theater").
			Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Background(pal.LightboxStageBG()), lightboxLayerTransition()).
			Modal().TabStop(false).FocusRing(false).Role(ui.RoleDialog).Label(opts.Label)
		ApplyUIFontFeatures(layer)
		layer.OnPointerMove(func(px, py float32) {
			if !th.hasPointer || math.Abs(float64(px-th.pointerX)) > 1 || math.Abs(float64(py-th.pointerY)) > 1 {
				th.pointerX, th.pointerY, th.hasPointer = px, py, true
				th.lastActive = time.Now()
				if !st.Scrubbing && !st.VolScrubbing {
					InvalidateContext(c)
				}
			}
		})
		layer.OverlayShortcut(0, ui.KeyEscape, slot.Close)
		layer.Children(func() {
			slot.RenderBody()
		})
	}, func(_ *OverlaySlot) {
		now := c.Now()
		wake := func() {
			th.lastActive = time.Now()
			if !st.Scrubbing && !st.VolScrubbing {
				InvalidateContext(c)
			}
		}
		if th.lastActive.IsZero() {
			th.lastActive = now
		}

		chromeHidden := false
		if player.Playing() && !st.Scrubbing && !st.VolScrubbing && !st.SpeedMenuOpen && !st.DockHovered && !st.menuOpen {
			if idle := now.Sub(th.lastActive); idle >= lightboxChromeIdleHide {
				chromeHidden = true
			} else {
				ScheduleInvalidate(lightboxChromeIdleHide - idle + 20*time.Millisecond)
			}
		}

		w, h := WindowSize(c)
		onInteract := opts.OnInteract
		opts.StageWidth, opts.StageHeight = w, h
		opts.InLightbox = true
		opts.FollowTheme = false
		opts.CaptureKeys = true
		opts.HandleKeyboard = true
		opts.AllowVolumeKeys = true
		inner := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill))
		opts.KeyboardOverlay = &inner
		opts.IsFullscreen = true
		opts.ChromeHidden = chromeHidden
		opts.OnToggleFullscreen = func() {
			th.Leave()
			InvalidateContext(c)
		}
		opts.OnInteract = func() {
			wake()
			if onInteract != nil {
				onInteract()
			}
		}
		inner.Children(func() {
			RenderVideoPlayer(player, st, opts)
		})
	})
}
