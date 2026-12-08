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
	return float32(rows)*rowH + float32(rows-1)*theme.MenuGap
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
	pitch := rowH + theme.MenuGap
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
	list := Scroll(c, scroll).FillWidth().Height(opts.Height).Gap(theme.MenuGap)
	if theme.GlassShellEnabled() {
		if mask, ok := theme.GlassScrollEdgeMask(scroll.Y > 0.5, scroll.Y < scroll.MaxY-0.5, opts.Height); ok {
			list.MaskLinearGradient(mask)
		}
	}
	list.Children(func() {
		if opts.Count <= 0 {
			if opts.EmptyText != "" {
				ui.Row(c).FillWidth().Height(opts.Height).PaddingX(theme.Space10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, opts.EmptyText).FontSize(theme.FontBody).TextColor(theme.Ocean().MenuMuted)
				})
			}
			return
		}
		start, end := 0, opts.Count
		if opts.Count > virtualMenuListThreshold {
			y := max(scroll.Y, 0)
			start = max(int(y/pitch)-virtualMenuListOverscan, 0)
			end = min(int((y+opts.Height)/pitch)+1+virtualMenuListOverscan, opts.Count)
		}
		// A spacer stands in for the rows scrolled out of view; the list's own gap
		// supplies the one MenuGap between it and the first built row.
		if start > 0 {
			ui.Box(c.Key("menu-list-spacer-top")).FillWidth().Height(float32(start)*pitch - theme.MenuGap).Shrink(0)
		}
		for i := start; i < end; i++ {
			opts.Row(i)
		}
		if end < opts.Count {
			ui.Box(c.Key("menu-list-spacer-bot")).FillWidth().Height(float32(opts.Count-end)*pitch - theme.MenuGap).Shrink(0)
		}
	})
	return list
}
