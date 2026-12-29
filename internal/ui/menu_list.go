package ui

import (
	"block/internal/theme"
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
func VirtualMenuList(c *ui.Context, opts VirtualMenuListOptions) ui.Element {
	rowH := opts.RowHeight
	if rowH <= 0 {
		rowH = menuItemHeight()
	}
	gap := MenuPx(theme.MenuGap)
	pitch := rowH + gap
	scroll := opts.Scroll
	if scroll == nil {
		scroll = &ui.ScrollState{}
	}

	if opts.RevealCursor != nil && *opts.RevealCursor {
		if opts.Cursor >= 0 && opts.Cursor < opts.Count {
			top := float32(opts.Cursor) * pitch
			if bot := top + rowH; top < scroll.Y {
				scroll.Y = top
			} else if bot > scroll.Y+opts.Height {
				scroll.Y = bot - opts.Height
			}
		}
		*opts.RevealCursor = false
	}

	if opts.ID != "" {
		c.Key(opts.ID)
	}
	list := Scroll(c, scroll).FillWidth().Height(opts.Height).Gap(gap)
	ScrollEdgeFade(list, scroll, opts.Height)
	list.Children(func() {
		if opts.Count <= 0 {
			if opts.EmptyText != "" {
				ui.Row(c).FillWidth().Height(opts.Height).PaddingX(MenuPx(theme.Space10)).AlignItems(ui.Center).Children(func() {
					ui.Text(c, opts.EmptyText).FontSize(MenuPx(theme.FontBody)).TextColor(theme.Ocean().MenuMuted)
				})
			}
			return
		}
		VirtualMenuRows(c, opts.Count, rowH, scroll.Y, opts.Height, opts.Row)
	})
	return list
}

// VirtualMenuRows keeps the full extent of fixed-height rows in a column
// with MenuGap. The viewport offset is relative to the first row, excluding
// any padding the caller puts inside its scroll container.
func VirtualMenuRows(c *ui.Context, count int, rowH, y, height float32, row func(int)) {
	gap := MenuPx(theme.MenuGap)
	pitch := rowH + gap
	start, end := 0, count
	if count > virtualMenuListThreshold {
		y = min(max(y, 0), max(MenuListHeight(count, rowH)-height, 0))
		start = max(int(y/pitch)-virtualMenuListOverscan, 0)
		end = min(int((y+height)/pitch)+1+virtualMenuListOverscan, count)
	}
	// A spacer stands in for the rows scrolled out of view; the list's own gap
	// supplies the one MenuGap between it and the first built row.
	if start > 0 {
		ui.Box(c.Key("menu-list-spacer-top")).FillWidth().Height(float32(start)*pitch - gap).Shrink(0)
	}
	for i := start; i < end; i++ {
		row(i)
	}
	if end < count {
		ui.Box(c.Key("menu-list-spacer-bot")).FillWidth().Height(float32(count-end)*pitch - gap).Shrink(0)
	}
}
