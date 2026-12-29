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
	widths  []float32
	part    *workbookSheet
	wheelX  float32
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

// A single line fills the padded row exactly, so vertical alignment has
// no room to move it. Keep protection and custom row sizes on native cells.
func (part *workbookSheet) fixedRows(t *ui.Theme) bool {
	return part.guard == nil && t.Space(8) == theme.HeightControl &&
		theme.LineBody+2*t.Space(1.5) == theme.HeightControl
}

func (g *csvSheet) prepareColumns(c *ui.Context, enabled bool, part *workbookSheet, edit *csvCellEdit) {
	prev, pressed := g.columnWindow, g.headerPressed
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
	// Desktop builds expose the current offset before layout, including
	// thumb jumps. On plain MyGo project precise input from the old bounds.
	if live, ok := any(&g.list).(interface {
		BlockScrollX(*ui.Context) (float32, bool)
	}); ok {
		if offset, valid := live.BlockScrollX(c); valid {
			x = offset
		}
	} else if prev != nil && prev.wheelX != 0 {
		x = max(0, min(x+prev.wheelX, prev.edges[len(prev.edges)-1]-width))
	}
	pad := max(160, width/5)
	anchor, _ := strconv.Atoi(g.list.Cells.Anchor)
	cursor, _ := strconv.Atoi(g.list.Cells.Cursor)
	w := &csvColumnWindow{
		columns: make([]ui.TableColumn, 0, 24), starts: make([]int, 0, 25),
		edges: make([]float32, len(g.columns)+1), widths: make([]float32, len(g.columns)), part: part,
	}
	start := 0
	emit := func(end int) {
		for start < end {
			col := g.columns[start]
			next := end
			for next > start+1 {
				// A rounded spacer width can move every later column and
				// change the scroll limit. Split until adding it back lands
				// exactly on the same float32 edge as the full row.
				width := w.edges[next] - w.edges[start]
				if w.edges[start]+width == w.edges[next] {
					col = ui.TableColumn{ID: col.ID, Width: width, Fixed: true}
					break
				}
				next = (start + next) / 2
			}
			w.columns = append(w.columns, col)
			w.starts = append(w.starts, start)
			start = next
		}
	}
	for i, col := range g.columns {
		size := col.Width
		if v, ok := g.list.Columns.Widths[col.ID]; ok && !col.Fixed {
			size = v
		}
		if size <= 0 || col.MaxWidth > 0 {
			return
		}
		w.widths[i] = max(size, col.MinWidth, 16)
		left := w.edges[i]
		right := left + w.widths[i]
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
func (w *csvColumnWindow) paint(c *ui.Context, v *csvView, g *csvSheet, pal *theme.Palette, row, slot int) func(*ui.Painter, ui.Rect) {
	lo, hi := w.span(slot)
	selected := row >= 0 && g.list.CellSelected(row, slot)
	return func(p *ui.Painter, r ui.Rect) {
		clip := p.Visible()
		if r.X+r.W <= clip.X || r.X >= clip.X+clip.W || r.Y+r.H <= clip.Y || r.Y >= clip.Y+clip.H {
			return
		}
		// A visible spacer needs a follow-up build for native hit testing.
		// Scrolling inside the prepared columns needs no extra frame.
		if row < 0 {
			c.Invalidate()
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
			// Subtracting distant float32 edges loses enough precision to
			// move centered digits by a subpixel on the first frame.
			cell := ui.Rect{X: left, Y: r.Y, W: w.widths[i], H: r.H}
			value, color := g.columns[i].Title, t.TextMuted
			font := ui.Font{Family: t.Font, Size: t.FontSize, Weight: 600}
			// Stroke snaps its width to whole device pixels like a native
			// border. Move unused edges well outside the clip so rounding at
			// fractional zoom cannot leave a second line in the cell.
			border := func() {
				b := ui.Rect{X: left - 4, Y: r.Y - 4, W: cell.W + 4, H: r.H + 4}
				if row < 0 {
					b.H += 4
				}
				p.Stroke(b, pal.Hairline, 0, 1)
			}
			if row < 0 {
				p.Clip(cell, 0, border)
			} else {
				pos := csvPoint{g.order[row], i - 1}
				value = csvLine(g.displayValue(pos.row, pos.col))
				align := ui.Start
				var face worksheetFace
				if w.part != nil && (w.part.hiddenRows[pos.row] || w.part.hiddenCols[pos.col]) {
					value = ""
				} else if w.part != nil {
					face = w.part.styles.face(pos)
					align = w.part.cellAlignment(pos, face, value)
				}
				ink, bg := face.colors(pal, selected)
				color = ink
				if bg.A != 0 {
					p.Fill(cell, bg, 0)
				}
				p.Clip(cell, 0, border)
				f := v.cellFont(face)
				if face != (worksheetFace{}) {
					f.prepare(t.Font, theme.FontBody)
					p.Clip(cell, 0, func() { f.drawWorksheetText(p, cell, value, inset, color, align, face) })
					continue
				}
				if width, ok := f.measure(value, t.Font, theme.FontBody); ok {
					f.draw(p, cell, value, width, inset, color, align)
					continue
				}
				if dir, ok := csvTextDirection(value); ok && align == ui.Start {
					p.Clip(cell, 0, func() { f.drawShaped(p, cell, value, dir, inset, color) })
					continue
				}
				font = f.font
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
		clear(s.csv.styledFonts[:])
	}
	var part *workbookSheet
	if s.book != nil {
		part = s.book.current()
	}
	plain := part == nil || part.fixedRows(c.Theme())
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
		}
		if end > col+1 {
			cell.ColumnIndex(col + 1).ColumnSpan(end - col).Background(pal.Shell)
			cell.Draw(window.paint(c, s.csv, g, pal, -1, slot))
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
