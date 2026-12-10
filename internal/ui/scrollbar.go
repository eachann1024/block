package ui

import (
	"time"

	"block/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ScrollHideDelay is how long an overlay scrollbar stays visible after scroll movement stops.
const ScrollHideDelay = 750 * time.Millisecond

// HoverScrollSuppressDelay is how long transient row hover chrome stays quiet after scrolling.
const HoverScrollSuppressDelay = 140 * time.Millisecond

type scrollAxes uint8

const (
	axisVertical scrollAxes = 1 << iota
	axisHorizontal
)

// Scroll creates a vertical scroll container whose scrollbar stays hidden when
// idle and appears only while scrolling.
func Scroll(track ...*ui.ScrollState) ui.Element {
	return attachScrollHide(ui.ScrollView(), axisVertical, track...)
}

// ScrollEdgeFade fades the content of scroll area el out toward each edge that
// has more content beyond it, on the Liquid Glass shell.
func ScrollEdgeFade(el ui.Element, scroll *ui.ScrollState, height float32) ui.Element {
	if scroll == nil || !theme.GlassShellEnabled() {
		return el
	}
	if height <= 0 {
		height = el.Bounds().H
	}
	top := scroll.Y() > 0.5
	maxY := scroll.MaxY()
	bottom := maxY > 0.5 && scroll.Y() < maxY-0.5
	if mask, ok := theme.GlassScrollEdgeMask(top, bottom, height); ok {
		el.Mask(ui.Mask{Image: mask})
	}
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

// IsScrollingForHover reports whether el is currently scrolling.
func IsScrollingForHover(_ ui.Element) bool {
	return false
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

	el.Scrollbars(false)
	el.KeepScrollbars(false)

	ui.Watch(func() bool { return st.Scrolling() }, func(scrolling, _ bool) {
		if hideCancel != nil {
			hideCancel()
			hideCancel = nil
		}
		if scrolling {
			showBars(true)
			return
		}
		if c != nil {
			hideCancel = c.After(ScrollHideDelay, func() {
				showBars(false)
			})
		} else {
			showBars(false)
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
