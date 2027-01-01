package app

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"block/internal/files"
	"block/internal/theme"
	"github.com/egoist/mygo/ui"
	codeed "github.com/egoist/mygo/ui/editor"
)

type csvPoint struct{ row, col int }

// Only split validated original records. Retain quotes, whitespace, blank
// lines and ragged records. In a quoted field, doubled quotes toggle twice.
func (g *csvSheet) tokens(line string) []string {
	return g.appendTokens(nil, line)
}

// Batch operations can reuse the field slice after joining each record.
func (g *csvSheet) appendTokens(fields []string, line string) []string {
	start, quoted := 0, false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			quoted = !quoted
		case g.separator:
			if !quoted {
				fields = append(fields, line[start:i])
				start = i + 1
			}
		}
	}
	return append(fields, line[start:])
}

func (g *csvSheet) choose(p csvPoint) {
	if len(g.order) == 0 {
		return
	}
	col := min(max(p.col, 0), len(g.columns)-2)
	if g.canSelect != nil && !g.canSelect(csvPoint{min(max(p.row, 0), len(g.rows)-1), col}) {
		return
	}
	id := strconv.Itoa(col)
	g.list.Cells = ui.ColumnRange{Cursor: id, Anchor: id}
	if g.header && p.row == 0 {
		g.cursor = -1
		g.selected.Clear()
		g.selectedHeader = col + 1
		g.list.ScrollIntoView(0)
		g.reveal = true
		return
	}
	row := min(max(p.row, g.headerCount()), len(g.rows)-1)
	i := g.displayRow(row)
	if i < 0 {
		return
	}
	g.cursor = i
	g.selectedHeader = 0
	g.selected.Clear()
	g.selected.Add(i)
	g.list.ScrollIntoView(i)
	g.reveal = true
}

func (g *csvSheet) displayRow(row int) int {
	// In source order, jumping to a search result needs no linear scan.
	i := row - g.headerCount()
	if i < 0 || i >= len(g.order) {
		return -1
	}
	if g.order[i] != row {
		if g.positions == nil {
			g.positions = make([]int32, len(g.rows))
			for index, source := range g.order {
				g.positions[source] = int32(index)
			}
		}
		i = int(g.positions[row])
	}
	return i
}

func (g *csvSheet) point() csvPoint {
	row, col, ok := g.activeCell()
	if !ok {
		return csvPoint{g.headerCount(), 0}
	}
	return csvPoint{row, col}
}

func (g *csvSheet) selectedRows() []int {
	rows := make([]int, 0, g.selected.Len())
	for i := range g.selected.All() {
		rows = append(rows, g.order[i])
	}
	slices.Sort(rows)
	return rows
}

func (g *csvSheet) selectedCols() []int {
	// A search or programmatic selection can precede the next grid layout.
	if g.singleCell() {
		if _, col, ok := g.activeCell(); ok {
			return []int{col}
		}
	}
	if g.columnWindow != nil {
		// A selection can cross any number of unmounted columns.
		lo, hi := 0, len(g.columns)-2
		if !g.list.Cells.All {
			a, errA := strconv.Atoi(g.list.Cells.Anchor)
			b, errB := strconv.Atoi(g.list.Cells.Cursor)
			if errA != nil || errB != nil || min(a, b) < 0 || max(a, b) > hi {
				return nil
			}
			lo, hi = min(a, b), max(a, b)
		}
		cols := make([]int, hi-lo+1)
		for i := range cols {
			cols[i] = lo + i
		}
		return cols
	}
	var cols []int
	for _, id := range g.list.SelectedColumns() {
		if col, err := strconv.Atoi(id); err == nil {
			cols = append(cols, col)
		}
	}
	return cols
}

func (s *TabSurface) csvLimit() {
	if s.OnNotify != nil {
		s.OnNotify(theme.Tr("超出表格容量，文件未变", "Table limit exceeded. File unchanged."), "error")
	}
}

// Convert a byte offset in LF-normalized text to the corresponding
// original offset. A CRLF always consumes exactly one normalized byte.
func csvRawOffset(raw string, n int) int {
	for j := 0; j < n; j++ {
		if raw[j] == '\r' && j+1 < len(raw) && raw[j+1] == '\n' {
			j++
			n++
		}
	}
	return n
}

// Record starts count LF-normalized bytes, but a quoted field can contain
// its own CR, LF or CRLF. Keep those bytes in the field as it moves. Only
// the separator between records should follow the destination row.
func (g *csvSheet) splitRecords(raw string) (rows, ends []string) {
	rows = make([]string, len(g.starts))
	ends = make([]string, len(rows))
	start := g.starts[0]
	for i := range rows {
		end := len(raw)
		if i+1 < len(rows) {
			end = start + csvRawOffset(raw[start:], g.starts[i+1]-g.starts[i])
		}
		rec := raw[start:end]
		switch {
		case strings.HasSuffix(rec, "\r\n"):
			ends[i] = "\r\n"
		case strings.HasSuffix(rec, "\n"):
			ends[i] = "\n"
		case strings.HasSuffix(rec, "\r"):
			ends[i] = "\r"
		}
		rows[i] = strings.TrimSuffix(rec, ends[i])
		start = end
	}
	return rows, ends
}

func joinCSVRecords(prefix string, rows, ends []string) string {
	var out strings.Builder
	out.WriteString(prefix)
	ending := "\n"
	for i, line := range rows {
		out.WriteString(line)
		if i == len(rows)-1 && ends[len(ends)-1] == "" && (line != "" || i == 0) {
			break
		}
		if i < len(ends) && ends[i] != "" {
			ending = ends[i]
		}
		if line == "" && i > 0 && ending == "\n" && strings.HasSuffix(out.String(), "\r") {
			// Adjacent CR and LF would collapse into one physical break.
			out.WriteString("\r")
		}
		out.WriteString(ending)
	}
	return out.String()
}

// MyGo retains line endings by physical position on Edit, even if the
// inserted string provides explicit endings. On mixed input, verify the
// bytes that WriteTo will actually save. Reinsert from an empty buffer only
// when necessary so it accepts the new ending sequence in one undo step.
func editCSVRecords(buf *codeed.Buffer, edit codeed.Edit, before, raw string) {
	if !strings.ContainsRune(before, '\r') && !strings.ContainsRune(raw, '\r') {
		buf.Edit(edit)
		return
	}
	buf.Transact(func() {
		buf.Edit(edit)
		if buf.LineCount() == 1 {
			return
		}
		var actual strings.Builder
		actual.Grow(len(raw))
		_, _ = buf.WriteTo(&actual)
		if actual.String() != raw {
			buf.Set("")
			buf.Set(raw)
		}
	})
}

// All structural changes go through the same version check and one undo
// step. Slice by logical record, never by physical line (multiline cells).
func (s *TabSurface) changeCSV(g *csvSheet, target csvPoint, resetSort bool, change func([]string) []string) error {
	v := s.csv
	if s.Source.ReadOnly || v.edit != nil || v.sheet != g || v.ready != nil || v.pending != nil || v.buffer != s.code.Buffer || v.version != v.buffer.Version() {
		return errors.New("table is not ready for editing")
	}
	var source strings.Builder
	source.Grow(v.buffer.Len())
	_, _ = v.buffer.WriteTo(&source)
	raw := source.String()
	rows, ends := g.splitRecords(raw)
	rows = change(rows)
	if rows == nil {
		return nil
	}
	nextRaw := joinCSVRecords(raw[:g.starts[0]], rows, ends)
	if int64(len(nextRaw)) > files.PreviewLimit {
		s.csvLimit()
		return worksheetLimit()
	}
	if nextRaw != raw {
		text := raw
		if strings.ContainsRune(raw, '\r') {
			text = v.buffer.Slice(0, v.buffer.Len())
		}
		next := strings.ReplaceAll(strings.ReplaceAll(nextRaw, "\r\n", "\n"), "\r", "\n")
		// Validate the complete projection before committing. Reuse it on the
		// next frame so no input can act on a partially updated selection.
		sheet := parseDelimitedSheet(next, g.separator)
		if sheet.tooLarge || sheet.badLine != 0 || len(sheet.rows) != max(1, len(rows)) {
			s.csvLimit()
			return worksheetLimit()
		}
		if s.book != nil {
			if err := s.book.validateChanges(sheet); err != nil {
				if s.OnNotify != nil {
					s.OnNotify(err.Error(), "error")
				}
				return err
			}
		}
		// Leave unchanged physical lines outside the edit, including their
		// individual line endings and the original BOM.
		start, end, newEnd := g.starts[0], len(text), len(next)
		for start < min(end, newEnd) && text[start] == next[start] {
			start++
		}
		for start > g.starts[0] && text[start-1] != '\n' {
			start--
		}
		for end > start && newEnd > start && text[end-1] == next[newEnd-1] {
			end--
			newEnd--
		}
		for end < len(text) && end > start && text[end-1] != '\n' {
			end++
			newEnd++
		}
		editCSVRecords(v.buffer, codeed.Edit{Start: start, End: end, Text: next[start:newEnd]}, raw, nextRaw)
		v.ready = sheet
		v.version = v.buffer.Version()
		if s.pluginEditSource != "" {
			if err := s.savePluginBuffer(); err != nil {
				v.ready = nil
				v.version = v.buffer.Version()
				return err
			}
		} else {
			s.saveChangedBuffer()
		}
	}
	if len(g.rows) == 1 && len(rows) > 1 {
		v.noHeader = true
	}
	if resetSort {
		g.sort = ui.SortOrder{}
	}
	if v.ready != nil {
		v.target = &target
	} else {
		g.choose(target)
	}
	s.RequestFocus()
	if s.OnRedraw != nil {
		s.OnRedraw()
	}
	return nil
}

type csvAction string

const (
	csvAbove      csvAction = "above"
	csvBelow      csvAction = "below"
	csvLeft       csvAction = "left"
	csvRight      csvAction = "right"
	csvDeleteRows csvAction = "delete-rows"
	csvDeleteCols csvAction = "delete-cols"
	csvClear      csvAction = "clear"
)

// rows must be unique, ascending, zero-based source indices.
func (s *TabSurface) deleteCSVRows(g *csvSheet, p csvPoint, rows []int) error {
	p.row = rows[0]
	return s.changeCSV(g, p, true, func(lines []string) []string {
		dst := lines[:0]
		start := 0
		for _, row := range rows {
			dst = append(dst, lines[start:row]...)
			start = row + 1
		}
		return append(dst, lines[start:]...)
	})
}

func (s *TabSurface) csvAction(g *csvSheet, action csvAction, p csvPoint, selection bool) error {
	rows, cols := []int{p.row}, []int{p.col}
	if selection && g.selected.Len() > 0 {
		if action == csvDeleteRows || action == csvClear {
			rows = g.selectedRows()
		}
		if action == csvDeleteCols || action == csvClear {
			cols = g.selectedCols()
			if len(cols) == 0 {
				return errors.New("no selected column")
			}
		}
	}
	switch action {
	case csvAbove, csvBelow:
		if action == csvBelow {
			p.row++
		}
		line := strings.Repeat(string(g.separator), len(g.columns)-2)
		if line == "" {
			line = `""`
		}
		return s.changeCSV(g, p, true, func(lines []string) []string { return slices.Insert(lines, p.row, line) })
	case csvDeleteRows:
		return s.deleteCSVRows(g, p, rows)
	case csvLeft, csvRight, csvDeleteCols:
		if action == csvRight {
			p.col++
		}
		if action == csvDeleteCols {
			slices.Sort(cols)
			p.col = cols[0]
		} else if len(g.columns) > csvMaxColumns {
			s.csvLimit()
			return worksheetLimit()
		}
		return s.changeCSV(g, p, true, func(lines []string) []string {
			var fields []string
			for i, line := range lines {
				if line == "" && len(lines) > 1 {
					continue
				}
				fields = g.appendTokens(fields[:0], line)
				if action == csvDeleteCols {
					for _, j := range slices.Backward(cols) {
						if j < len(fields) {
							fields = slices.Delete(fields, j, j+1)
						}
					}
				} else if p.col <= len(fields) {
					fields = slices.Insert(fields, p.col, "")
				} else {
					continue
				}
				lines[i] = strings.Join(fields, string(g.separator))
			}
			return lines
		})
	case csvClear:
		return s.changeCSV(g, p, false, func(lines []string) []string {
			var fields []string
			for _, i := range rows {
				if lines[i] == "" {
					continue
				}
				fields = g.appendTokens(fields[:0], lines[i])
				for _, j := range cols {
					if j < len(fields) {
						fields[j] = g.encodeField("", len(fields) == 1)
					}
				}
				lines[i] = strings.Join(fields, string(g.separator))
			}
			return lines
		})
	}
	return errors.New("invalid table operation")
}

func (s *TabSurface) csvMoveRow(g *csvSheet, from, to int) {
	if from == to || g.sort.Column != "" {
		return
	}
	if s.book != nil {
		s.book.axis = &worksheetAxis{op: "move_row", at: to + 1, from: from + 1}
		return
	}
	s.changeCSV(g, csvPoint{to, g.point().col}, true, func(lines []string) []string {
		line := lines[from]
		return slices.Insert(slices.Delete(lines, from, from+1), to, line)
	})
}

// MyGo updates TableLayout.Order while the header is being dragged. Apply
// its final permutation once on release, then use source order again.
func (s *TabSurface) csvMoveColumns(g *csvSheet) {
	layout := &g.list.Columns
	order := layout.Order
	layout.Order = nil
	if len(order) != len(g.columns) || order[0] != "row" {
		return
	}
	p := g.point()
	indices := make([]int, len(order)-1)
	widths := make(map[string]float32)
	for i, id := range order[1:] {
		indices[i], _ = strconv.Atoi(id)
		if w, ok := layout.Widths[id]; ok {
			widths[strconv.Itoa(i)] = w
		}
	}
	p.col = slices.Index(indices, p.col)
	if slices.IsSorted(indices) {
		return
	}
	if s.book != nil {
		// MyGo reports the final order, not the dragged ID. Recover the one
		// interval rotated by this gesture; reject any other permutation.
		first, last := 0, len(indices)-1
		for first < len(indices) && indices[first] == first {
			first++
		}
		for last >= 0 && indices[last] == last {
			last--
		}
		if first >= last {
			return
		}
		from, to := first, last
		if indices[first] == last {
			from, to = last, first
		}
		a := worksheetShift{from: from + 1, at: to + 1}
		for i, old := range indices {
			if old < 0 || old >= len(indices) || a.moveIndex(old+1) != i+1 {
				return
			}
		}
		s.book.axis = &worksheetAxis{op: "move_column", from: from + 1, at: to + 1}
		return
	}
	layout.Widths = widths
	s.changeCSV(g, p, true, func(lines []string) []string {
		dest := make([]string, len(indices))
		var fields []string
		for i, line := range lines {
			if line == "" {
				continue
			}
			fields = g.appendTokens(fields[:0], line)
			clear(dest)
			n := 0
			for j, src := range indices {
				if src < len(fields) {
					dest[j] = fields[src]
					n = j + 1
				}
			}
			lines[i] = strings.Join(dest[:n], string(g.separator))
		}
		return lines
	})
}

// A tab-delimited rectangle from a spreadsheet expands into cells. Plain
// text pasted inside the inline editor stays in that one field.
func (s *TabSurface) pasteCSV(g *csvSheet, text string) {
	if text == "" || g.selected.Len() == 0 {
		return
	}
	if int64(len(text)) > files.PreviewLimit {
		s.csvLimit()
		return
	}
	data := [][]string{{text}}
	if strings.ContainsAny(text, "\n\t") {
		tsv := parseDelimitedSheet(text, '\t')
		if tsv.tooLarge {
			s.csvLimit()
			return
		}
		if tsv.badLine == 0 {
			data = tsv.rows
			for i, row := range data {
				if len(row) == 0 {
					data[i] = []string{""}
				}
			}
		}
	}
	p, first := g.pasteOrigin()
	s.pasteCells(g, p, first, data)
}

func (g *csvSheet) pasteOrigin() (csvPoint, int) {
	p := g.point()
	first := g.cursor
	for i := range g.selected.All() {
		first = min(first, i)
	}
	p.row = g.order[first]
	if cols := g.selectedCols(); len(cols) > 0 {
		p.col = cols[0]
	}
	return p, first
}

func (s *TabSurface) pasteCells(g *csvSheet, p csvPoint, first int, data [][]string) {
	width := 0
	for _, record := range data {
		width = max(width, len(record))
	}
	if first+len(data)+g.headerCount() > csvMaxRows || p.col+width > csvMaxColumns || len(data)*(p.col+1) > csvMaxFields {
		s.csvLimit()
		return
	}
	s.changeCSV(g, p, false, func(lines []string) []string {
		var fields []string
		for i, record := range data {
			row := len(lines)
			if first+i < len(g.order) {
				row = g.order[first+i]
			} else {
				lines = append(lines, "")
			}
			fields = g.appendTokens(fields[:0], lines[row])
			for len(fields) < p.col+len(record) {
				fields = append(fields, "")
			}
			for j, value := range record {
				fields[p.col+j] = g.encodeField(value, false)
			}
			lines[row] = strings.Join(fields, string(g.separator))
		}
		return lines
	})
}
