package ui

import (
	"block/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// MenuListHeight is the height of rows stacked menu rows of height rowH with the
// standard MenuGap between them. rowH <= 0 uses MenuRowHeight(). Every picker that
// sizes or scrolls a list of menu rows derives its geometry from here, so the gap
// between rows can never be forgotten.
func MenuListHeight(rows int, rowH float32) float32 {
	if rows <= 0 {
		return 0
	}
	if rowH <= 0 {
		rowH = menuItemHeight()
	}
	return float32(rows)*rowH + float32(rows-1)*MenuPx(theme.MenuGap)
}

// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// VirtualMenuListOptions configures VirtualMenuList.
type VirtualMenuListOptions struct {
	// ID keys the scroll container.
	ID string
	// Scroll tracks the list's offset; required.
	Scroll *ui.ScrollState
	// Count is the total number of rows.
	Count int
	// RowHeight is the height Row draws each row at; 0 uses MenuRowHeight().
	RowHeight float32
	// Height is the viewport height.
	Height float32
	// Cursor is the keyboard-highlighted row, or negative for none.
	Cursor int
	// RevealCursor, when set and true, scrolls Cursor into view once and is cleared.
	RevealCursor *bool
	// EmptyText shows in place of the rows when Count is 0.
	EmptyText string
	// Row draws row i (a MenuRow, or any element RowHeight tall).
	Row func(i int)
}

const (
	virtualMenuListThreshold = 24
	virtualMenuListOverscan  = 4
)

// VirtualMenuList renders a searchable picker's scrollable row list: rows spaced by
// MenuGap, only the rows in view built once the list is long, the keyboard cursor
// kept in view, and the Liquid Glass scroll-edge fade. It owns the row pitch, so
// callers only say how many rows there are and draw each one.
func VirtualMenuList(opts VirtualMenuListOptions) ui.Element {
	rowH := opts.RowHeight
	if rowH <= 0 {
		rowH = menuItemHeight()
	}
	gap := MenuPx(theme.MenuGap)
	pitch := rowH + gap
	scroll := opts.Scroll
	if scroll == nil {
		scroll = ui.NewScrollState()
	}

	if opts.RevealCursor != nil && *opts.RevealCursor {
		if opts.Cursor >= 0 && opts.Cursor < opts.Count {
			top := float32(opts.Cursor) * pitch
			curY := scroll.Y()
			if bot := top + rowH; top < curY {
				scroll.ScrollTo(scroll.X(), top)
			} else if bot > curY+opts.Height {
				scroll.ScrollTo(scroll.X(), bot-opts.Height)
			}
		}
		*opts.RevealCursor = false
	}

	list := Scroll(scroll).Style(s.Width(s.Fill), s.Height(opts.Height), s.Gap(gap))
	if opts.ID != "" {
		list.Key(opts.ID)
	}
	ScrollEdgeFade(list, scroll, opts.Height)
	list.Children(func() {
		if opts.Count <= 0 {
			if opts.EmptyText != "" {
				ui.Row().Style(s.Width(s.Fill), s.Height(opts.Height), s.Padding(0, MenuPx(theme.Space10), 0, MenuPx(theme.Space10)), s.Align(s.Center)).Children(func() {
					ui.Text(opts.EmptyText).Style(s.FontSize(MenuPx(theme.FontBody)), s.TextColor(theme.Ocean().MenuMuted))
				})
			}
			return
		}
		if opts.Count <= virtualMenuListThreshold {
			for i := 0; i < opts.Count; i++ {
				opts.Row(i)
			}
			return
		}
		type windowKey struct{ start, end int }
		ui.DynamicOn(func() windowKey {
			y := max(scroll.Y(), 0)
			start := max(int(y/pitch)-virtualMenuListOverscan, 0)
			end := min(int((y+opts.Height)/pitch)+1+virtualMenuListOverscan, opts.Count)
			return windowKey{start: start, end: end}
		}, func(w windowKey) {
			if w.start > 0 {
				ui.Box().Key("menu-list-spacer-top").Style(s.Width(s.Fill), s.Height(float32(w.start)*pitch-gap), s.NoShrink(true))
			}
			for i := w.start; i < w.end; i++ {
				opts.Row(i)
			}
			if w.end < opts.Count {
				ui.Box().Key("menu-list-spacer-bot").Style(s.Width(s.Fill), s.Height(float32(opts.Count-w.end)*pitch-gap), s.NoShrink(true))
			}
		})
	})
	return list
}
