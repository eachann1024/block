package ui

import (
	"sync/atomic"
	"time"

	"block/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ScrollHideDelay is how long an overlay scrollbar stays visible after scroll movement stops.
const ScrollHideDelay = 750 * time.Millisecond

// HoverScrollSuppressDelay is how long transient row hover chrome stays quiet after scrolling.
const HoverScrollSuppressDelay = 140 * time.Millisecond

var lastScrollActivityNs atomic.Int64

// NotifyScrollActivity records user scroll movement so transient hover chrome
// stays quiet for HoverScrollSuppressDelay.
func NotifyScrollActivity() {
	lastScrollActivityNs.Store(time.Now().UnixNano())
}

type scrollAxes uint8

const (
	axisVertical scrollAxes = 1 << iota
	axisHorizontal
)

// PersistScroll returns a window-scoped *ui.ScrollState keyed by key so
// scrollable containers that don't own a dedicated state struct preserve their
// scroll offset across RenderRoot rebuilds.
func PersistScroll(key string) *ui.ScrollState {
	c := ui.Current()
	if c == nil || key == "" {
		return ui.NewScrollState()
	}
	winRevMu.RLock()
	entry := winRevSigs[c]
	winRevMu.RUnlock()
	if entry == nil {
		return ui.NewScrollState()
	}
	entry.scrollsMu.Lock()
	defer entry.scrollsMu.Unlock()
	if entry.scrolls == nil {
		entry.scrolls = map[string]*ui.ScrollState{}
	}
	st := entry.scrolls[key]
	if st == nil {
		st = ui.NewScrollState()
		entry.scrolls[key] = st
	}
	return st
}

// Scroll creates a vertical scroll container whose scrollbar stays hidden when
// idle and appears only while scrolling.
func Scroll(track ...*ui.ScrollState) ui.Element {
	return attachScrollHide(ui.ScrollView(), axisVertical, track...)
}

// ScrollEdgeFade fades the content of scroll area el out toward each edge that
// has more content beyond it, on the Liquid Glass shell.
func ScrollEdgeFade(el ui.Element, scroll *ui.ScrollState, height float32) ui.Element {
	if scroll == nil || !el.Valid() || !theme.GlassShellEnabled() {
		return el
	}
	type edgeState struct {
		top, bottom bool
		hBucket     int
	}
	ui.Watch(func() edgeState {
		y := scroll.Y()
		maxY := scroll.MaxY()
		h := height
		if h <= 0 {
			h = el.Bounds().H
		}
		return edgeState{
			top:     y > 0.5,
			bottom:  maxY > 0.5 && y < maxY-0.5,
			hBucket: int(h + 0.5),
		}
	}, func(st, _ edgeState) {
		if !el.Valid() {
			return
		}
		h := height
		if h <= 0 {
			h = float32(st.hBucket)
		}
		if mask, ok := theme.GlassScrollEdgeMask(st.top, st.bottom, h); ok {
			el.Mask(ui.Mask{Image: mask})
		} else {
			el.Mask()
		}
	})
	return el
}

// ScrollHorizontal creates a horizontal scroll container.
func ScrollHorizontal(track ...*ui.ScrollState) ui.Element {
	return attachScrollHide(ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX)), axisHorizontal, track...)
}

// ScrollBoth creates a 2D scroll container.
func ScrollBoth(track ...*ui.ScrollState) ui.Element {
	return attachScrollHide(ui.ScrollView().Style(s.Overflow(s.ScrollBoth)), axisVertical|axisHorizontal, track...)
}

// AutoHideScrollbars attaches scroll-only scrollbar visibility to an existing scrollable widget.
func AutoHideScrollbars(el ui.Element, track ...*ui.ScrollState) ui.Element {
	return attachScrollHide(el, axisVertical, track...)
}

// IsScrollingForHover reports whether the user recently scrolled (within HoverScrollSuppressDelay).
func IsScrollingForHover(_ ui.Element) bool {
	last := lastScrollActivityNs.Load()
	return last > 0 && time.Now().UnixNano()-last < int64(HoverScrollSuppressDelay)
}

func attachScrollHide(el ui.Element, axes scrollAxes, track ...*ui.ScrollState) ui.Element {
	c := ui.Current()
	if !el.Valid() {
		return el
	}
	var st *ui.ScrollState
	if len(track) > 0 && track[0] != nil {
		st = track[0]
	} else {
		st = ui.NewScrollState()
	}
	el.TrackScroll(st)

	var hideCancel func()
	ui.OnCleanup(func() {
		if hideCancel != nil {
			hideCancel()
			hideCancel = nil
		}
	})

	showBars := func(show bool) {
		if !el.Valid() {
			return
		}
		if show {
			canV := axes&axisVertical != 0 && st.MaxY() > 0.5
			canH := axes&axisHorizontal != 0 && st.MaxX() > 0.5
			if !canV && !canH {
				el.Scrollbars(false)
				el.KeepScrollbars(false)
				return
			}
			el.Scrollbars(true)
			el.ScrollbarAxes(canH, canV)
			el.KeepScrollbars(false)
			if c != nil && theme.GlassShellEnabled() && theme.GlassUsesOpaqueSurface(c.Preferences()) {
				pal := theme.Ocean()
				el.ScrollbarStyle(accessibleScrollbarStyle(StandardScrollbarStyle(pal), pal, c.Preferences()))
			}
		} else {
			el.Scrollbars(false)
			el.KeepScrollbars(false)
		}
	}

	scheduleHide := func() {
		if hideCancel != nil {
			hideCancel()
			hideCancel = nil
		}
		if c != nil {
			hideCancel = c.After(ScrollHideDelay, func() {
				hideCancel = nil
				showBars(false)
			})
		} else {
			showBars(false)
		}
	}

	wakeBars := func() {
		NotifyScrollActivity()
		showBars(true)
		scheduleHide()
	}

	el.Scrollbars(false)
	el.KeepScrollbars(false)
	el.OnScroll(func(_ ui.ScrollEvent) bool {
		wakeBars()
		return false
	})

	type scrollSnap struct {
		x, y      float32
		scrolling bool
	}
	first := true
	ui.Watch(func() scrollSnap {
		return scrollSnap{
			x:         st.X(),
			y:         st.Y(),
			scrolling: st.Scrolling(),
		}
	}, func(cur, prev scrollSnap) {
		if first {
			first = false
			return
		}
		if cur.scrolling {
			NotifyScrollActivity()
			if hideCancel != nil {
				hideCancel()
				hideCancel = nil
			}
			showBars(true)
			return
		}
		if cur.x != prev.x || cur.y != prev.y {
			wakeBars()
		} else if prev.scrolling {
			scheduleHide()
		}
	})

	return el
}

func resolveTrackWidth() float32 {
	return resolveHotScrollbarStyle().TrackWidth
}

func resolveHotScrollbarStyle() ui.ScrollbarStyle {
	c := ui.Current()
	pal := theme.Ocean()
	hot := HotScrollbarStyle(pal)
	if c != nil {
		if th := c.Theme(); th != nil {
			if th.ScrollbarStyle.Thumb != (s.Color{}) {
				hot.Thumb = th.ScrollbarStyle.Thumb
			}
			if th.ScrollbarStyle.Hover != (s.Color{}) {
				hot.Hover = th.ScrollbarStyle.Hover
			}
			if th.ScrollbarStyle.Active != (s.Color{}) {
				hot.Active = th.ScrollbarStyle.Active
			}
		}
		return accessibleScrollbarStyle(hot, pal, c.Preferences())
	}
	return hot
}

func scheduleScrollHideFrame(now, until time.Time) {
	if rem := until.Sub(now); rem > 0 {
		ScheduleInvalidate(rem + 5*time.Millisecond)
	} else {
		ScheduleInvalidate(5 * time.Millisecond)
	}
}
