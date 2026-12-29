package app

import (
	"slices"
	"strconv"

	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

// Each native table cell has its own layout and input state. Collapse
// contiguous columns outside the viewport into a single width-preserving
// spacer. The row header, cursor and range endpoints keep their original IDs.
type csvColumnWindow struct {
	columns []ui.TableColumn
	starts  []int // slot -> source table column (including row header), plus sentinel
	edges   []float32
	part    *workbookSheet
}

func (w *csvColumnWindow) span(slot int) (int, int) {
	if w == nil || slot < 0 {
		return slot, slot + 1
	}
	return w.starts[slot], w.starts[slot+1]
}

func (g *csvSheet) cellSelected(row, col int) bool {
	if !g.selected.Has(row) {
		return false
	}
	if w := g.columnWindow; w != nil {
		slot, found := slices.BinarySearch(w.starts, col)
		return found && g.list.CellSelected(row, slot)
	}
	return g.list.CellSelected(row, col)
}

// The unstyled worksheet uses the same single-line grid as CSV when its
// intrinsic row height matches. Keep custom styles, hidden cells and sheet
// protection on their existing path.
func (part *workbookSheet) plainRows(t *ui.Theme) bool {
	st := &part.styles
	return t.Space(8) == theme.HeightControl && theme.LineBody+2*t.Space(1.5) <= theme.HeightControl &&
		part.guard == nil && len(part.hiddenRows) == 0 && part.hiddenCols == [csvMaxColumns]bool{} &&
		len(st.cells) == 0 && len(st.rows) == 0 && st.columns == [csvMaxColumns]uint16{} &&
		(len(st.faces) == 0 || st.faces[0] == (worksheetFace{}))
}

func (g *csvSheet) prepareColumns(c *ui.Context, enabled bool, part *workbookSheet, edit *csvCellEdit) {
	pressed := g.headerPressed
	g.columnWindow, g.headerPressed = nil, false
	if !enabled || len(g.columns) < 9 || pressed || len(g.list.Columns.Order) > 0 || c.Direction() == ui.RightToLeft {
		return
	}
	head, view := g.rowHeader.Bounds(c), g.list.Bounds(c)
	x := float32(0)
	if head.W > 0 && view.W > 0 {
		x = max(0, view.X-head.X)
	}
	width := view.W
	if width <= 0 {
		width, _ = c.Size()
	}
	if width <= 0 {
		return
	}
	pad := max(160, width/5)
	anchor, _ := strconv.Atoi(g.list.Cells.Anchor)
	cursor, _ := strconv.Atoi(g.list.Cells.Cursor)
	w := &csvColumnWindow{columns: make([]ui.TableColumn, 0, 24), starts: make([]int, 0, 25), edges: make([]float32, len(g.columns)+1), part: part}
	var left, startX float32
	start := 0
	emit := func(end int) {
		if end <= start {
			return
		}
		col := g.columns[start]
		if end > start+1 {
			col = ui.TableColumn{ID: col.ID, Width: left - startX, Fixed: true}
		}
		w.columns = append(w.columns, col)
		w.starts = append(w.starts, start)
		start, startX = end, left
	}
	for i, col := range g.columns {
		size := col.Width
		if v, ok := g.list.Columns.Widths[col.ID]; ok && !col.Fixed {
			size = v
		}
		if size <= 0 || col.MaxWidth > 0 {
			return
		}
		right := left + max(size, col.MinWidth, 16)
		w.edges[i+1] = right
		// Pin the cursor's neighbors for keyboard navigation, even when
		// panning away from a selection. Fitting and moving use the full grid.
		keep := i <= 1 || i == len(g.columns)-1 || i == anchor+1 || i >= cursor && i <= cursor+2 ||
			i == g.selectedHeader || col.ID == g.sort.Column || (right >= x-pad && left <= x+width+pad)
		if edit != nil && i == edit.col+1 {
			keep = true
		}
		if keep {
			emit(i)
		}
		left = right
		if keep {
			emit(i + 1)
		}
	}
	if len(w.columns) < len(g.columns) {
		w.starts = append(w.starts, len(g.columns))
		g.columnWindow = w
	}
}

// On a thumb jump layout can move farther than the overscan before the
// next build observes the offset. Paint the newly exposed cells in the very
// same frame. Native cells take over on the following build.
func (w *csvColumnWindow) paint(v *csvView, g *csvSheet, pal *theme.Palette, row, slot int) func(*ui.Painter, ui.Rect) {
	lo, hi := w.span(slot)
	ink := pal.Text
	if row >= 0 && g.list.CellSelected(row, slot) {
		ink = pal.SelectionFG
	}
	return func(p *ui.Painter, r ui.Rect) {
		clip := p.Visible()
		if r.X+r.W <= clip.X || r.X >= clip.X+clip.W || r.Y+r.H <= clip.Y || r.Y >= clip.Y+clip.H {
			return
		}
		t := p.Theme()
		inset := t.Space(2.5)
		base := r.X - w.edges[lo]
		for i := lo; i < hi; i++ {
			left, right := base+w.edges[i], base+w.edges[i+1]
			if right <= clip.X {
				continue
			}
			if left >= clip.X+clip.W {
				break
			}
			cell := ui.Rect{X: left, Y: r.Y, W: right - left, H: r.H}
			value, color := g.columns[i].Title, t.TextMuted
			font := ui.Font{Family: t.Font, Size: t.FontSize, Weight: 600}
			if row < 0 {
				p.Fill(ui.Rect{X: right - 1, Y: r.Y, W: 1, H: r.H}, pal.Hairline, 0)
			} else {
				// Match the native cells' bottom and right borders, including
				// compositing over alternating row colors.
				p.Clip(cell, 0, func() {
					p.Stroke(ui.Rect{X: left - 1, Y: r.Y - 1, W: cell.W + 1, H: r.H + 1}, pal.Hairline, 0, 1)
				})
				value, color = csvLine(g.displayValue(g.order[row], i-1)), ink
				align := ui.Start
				if w.part != nil {
					align = w.part.cellAlignment(csvPoint{g.order[row], i - 1}, worksheetFace{}, value)
				}
				if width, ok := v.gridFont.measure(value, t.Font, theme.FontBody); ok {
					v.gridFont.draw(p, cell, value, width, inset, color, align)
					continue
				}
				if dir, ok := csvTextDirection(value); ok && align == ui.Start {
					p.Clip(cell, 0, func() { v.gridFont.drawShaped(p, cell, value, dir, inset, color) })
					continue
				}
				font.Size, font.Weight = theme.FontBody, 0
			}
			text := ui.ShapeText(value, font, 0)
			_, h := text.Size()
			p.Clip(cell, 0, func() { p.TextLayout(text, left+inset, r.Y+(r.H-h)/2, color) })
		}
	}
}

// Toolbar actions can change the active sheet, find a far-away cell or
// reorder columns. Project the final selection just before building Table.
func (s *TabSurface) prepareCSVTable(c *ui.Context, g *csvSheet, pal *theme.Palette) *csvColumnWindow {
	if f := &s.csv.gridFont; f.font.Lang != c.Locale() {
		*f = csvGridFont{font: ui.Font{Lang: c.Locale()}}
	}
	var part *workbookSheet
	if s.book != nil {
		part = s.book.current()
	}
	plain := part == nil || part.plainRows(c.Theme())
	// Only the multiline editor or a styled workbook can expand a row.
	g.list.RowHeight = 0
	if plain && s.csv.edit == nil {
		g.list.RowHeight = theme.HeightControl
	}
	g.prepareColumns(c, plain && !(s.csv.find.open && c.Preferences().ReduceMotion), part, s.csv.edit)
	s.csvMenus(g, c.Services())
	g.list.CellsStyle = ui.CellsStyle{Cell: pal.SelectionBG, CellText: pal.SelectionFG, Row: pal.Accent.Alpha(0.05), Stripe: pal.Text.Alpha(0.022)}
	window := g.columnWindow
	g.fitColumn = 0
	g.list.HeaderCell = func(cell ui.Element, slot int) {
		col, end := window.span(slot)
		if col == 0 {
			cell.Bind(&g.rowHeader)
			// Watch for horizontal movement without requesting a second
			// frame on first open, when the header has no previous bounds.
			if window != nil && cell.LayoutBounds().W > 0 {
				cell.InView()
			}
		}
		if end > col+1 {
			cell.ColumnIndex(col + 1).ColumnSpan(end - col).Background(pal.Shell)
			cell.Draw(window.paint(s.csv, g, pal, -1, slot))
			return
		}
		if window != nil {
			cell.ColumnIndex(col + 1)
		}
		// The resize handle consumes the double press itself. Its column
		// still needs the natural text widths when Table measures the rows.
		if _, _, over := cell.PointerPosition(); over {
			g.fitColumn = col
		}
		if cell.PressedInside() {
			g.headerPressed = true
			if window != nil {
				c.Invalidate()
			}
		}
		cell.Background(pal.Shell).BorderWidth(0, 1, 0, 0).BorderColor(pal.Hairline)
		if col > 0 && g.header {
			if g.headerSelected() && g.selectedHeader == col {
				cell.Background(pal.SelectionBG).Border(1, pal.Accent)
			}
			bui.Tooltip(c, cell, g.columns[col].Title)
		}
	}

	return window
}
