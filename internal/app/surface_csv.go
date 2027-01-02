package app

import (
	"cmp"
	"encoding/csv"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	"block/internal/files"
	"block/internal/icons"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
	codeed "github.com/egoist/mygo/ui/editor"
)

// The editor owns the bytes. The sheet only holds a projection of one
// immutable snapshot, including edits that have not finished saving.
type csvView struct {
	gridFont, rowFont csvGridFont
	styledFonts       [3]*csvGridFont
	separator         byte
	fixedSeparator    bool // A plugin-declared separator takes precedence over file preferences.
	manualSeparator   bool
	separatorMenu     bui.DropdownSelectState

	ready    *csvSheet
	target   *csvPoint
	find     csvFind
	noHeader bool
	version  uint64
	buffer   *codeed.Buffer
	pending  <-chan *csvSheet
	sheet    *csvSheet
	edit     *csvCellEdit
	dirty    atomic.Bool
}

func defaultCSVSeparator(path string) byte {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".csv":
		return ','
	case ".tsv":
		return '\t'
	default:
		return 0
	}
}

func newCSVView(path string) *csvView {
	sep := defaultCSVSeparator(path)
	if sep == 0 {
		return nil
	}
	if pref := files.GetNoteViewState(path).CSVSeparator; pref != "" {
		return &csvView{separator: pref[0], manualSeparator: true}
	}
	return &csvView{separator: sep}
}

type csvSheet struct {
	focused          bool
	canSelect        func(csvPoint) bool
	display          map[csvPoint]string // XLSX results only. Source and edit offsets always use rows.
	separator        byte
	quoteSeparators  bool
	reveal           bool
	generation       int
	dragTarget       int
	editHeader       int
	selectedHeader   int // 1-based table column, zero for body cells
	rows             [][]string
	virtualExtent    bool // A spill extended this projection beyond the source.
	delimiters       int
	starts           []int // record starts in the normalized source buffer
	columns          []ui.TableColumn
	rowHeader        ui.Handle
	columnWindow     *csvColumnWindow
	headerPressed    bool
	fitColumn        int
	order            []int
	positions        []int32 // source row to display index, built only for sorted lookups
	header, expanded bool
	list             ui.ListState
	selected         ui.Selection[int]
	cursor           int
	sort, applied    ui.SortOrder
	numericSort      bool
	resort           bool
	tooLarge         bool
	badLine          int
}

func (s *TabSurface) csvSnapshot() *csvSheet {
	v := s.csv
	// CSV field offsets and Buffer.Edit must use the same LF-normalized bytes.
	buf := s.ensureCodeState().Buffer
	if v.edit != nil {
		return v.sheet
	}
	snap := buf.Snapshot()
	next := v.ready
	v.ready = nil
	if v.buffer != buf || v.version != snap.Version() {
		v.buffer, v.version, v.pending = buf, snap.Version(), nil
		next, v.target = nil, nil
		// Detect once per open or manual reset. Edits and undo must keep
		// using the same separator even when a cell gains punctuation.
		sep := v.separator
		detect := v.sheet == nil && !v.manualSeparator && !v.fixedSeparator && s.book == nil
		parse := func() *csvSheet {
			return parseCSVProjection(snap.Slice(0, snap.Len()), sep, detect)
		}
		switch {
		case int64(snap.Len()) > files.PreviewLimit:
			next = &csvSheet{tooLarge: true}
		case snap.Len() > files.HighlightLimit && s.OnRedraw != nil:
			// Each job owns its channel. A new version drops any stale result.
			done, redraw := make(chan *csvSheet, 1), s.OnRedraw
			v.pending = done
			go func() {
				done <- parse()
				redraw()
			}()
		default:
			next = parse()
		}
	}
	if v.pending != nil {
		select {
		case next = <-v.pending:
			v.pending = nil
		default:
			return nil
		}
	}
	if next != nil {
		if next.separator != 0 {
			v.separator = next.separator
		}
		next.header = len(next.rows) > 1 && !v.noHeader
		// An edit can introduce punctuation that would change the detected
		// format on reopen, especially in a one-column or nonstandard file.
		next.quoteSeparators = s.book == nil && !v.fixedSeparator && !v.manualSeparator &&
			(v.separator != defaultCSVSeparator(s.Path) || len(next.columns) == 2)
		if s.book != nil && (s.Source.ReadOnly || s.book.current().guard != nil) {
			part := s.book.current()
			if guard := part.guard; guard != nil && (guard.NoSelectLocked || guard.NoSelectUnlocked) {
				next.canSelect = part.selectionAllowed
			}
			for i := range next.columns {
				next.columns[i].Fixed = true
			}
		}
		if old := v.sheet; old != nil && len(next.rows) > 0 {
			next.expanded = old.expanded
			if len(next.columns) == len(old.columns) {
				next.list.Columns = old.list.Columns
				if len(next.rows) == len(old.rows) {
					next.sort = old.sort
				}
			}
			next.arrange()
			if v.target != nil {
				next.choose(*v.target)
			} else if row, col, ok := old.activeCell(); ok {
				next.choose(csvPoint{row, col})
			}
		} else if v.target != nil && len(next.rows) > 0 {
			next.arrange()
			next.choose(*v.target)
		}
		v.target = nil
		v.find.sheet = nil
		v.sheet = next
	}
	return v.sheet
}

const (
	csvMaxFields    = 1_000_000
	csvMaxRows      = 250_000
	csvMaxColumns   = 256
	csvPreviewBytes = 1024
)

// Reject an oversized projection as a whole, never show a partial file.
func parseDelimitedSheet(text string, separator byte) *csvSheet {
	base := len(text)
	text = strings.TrimPrefix(text, "\ufeff")
	base -= len(text)
	// An extremely wide record allocates field offsets before Read returns.
	// Bound that allocation even for a file consisting entirely of delimiters.
	delimiters := strings.Count(text, string(separator))
	if delimiters >= csvMaxFields {
		return &csvSheet{tooLarge: true}
	}
	lines := strings.Count(text, "\n")
	if !strings.HasSuffix(text, "\n") {
		lines++
	}
	g := &csvSheet{cursor: -1, separator: separator, delimiters: delimiters}
	normalized := strings.IndexByte(text, '\r') < 0
	if normalized && strings.IndexByte(text, '"') < 0 {
		// Unquoted fields are immutable slices of the input. Bound each row's
		// capacity so extending a short record cannot overwrite the next one.
		if lines > csvMaxRows {
			return &csvSheet{tooLarge: true}
		}
		g.rows = make([][]string, 0, lines)
		g.starts = make([]int, 0, lines)
		pool := make([]string, 0, min(csvMaxFields, lines+delimiters))
		cols := 1
		for len(text) > 0 {
			line, rest, _ := strings.Cut(text, "\n")
			g.starts = append(g.starts, base)
			base += len(line) + 1
			text = rest
			if line == "" {
				g.rows = append(g.rows, nil)
				continue
			}
			first := len(pool)
			for {
				if len(pool)-first >= csvMaxColumns || len(pool) >= csvMaxFields {
					return &csvSheet{tooLarge: true}
				}
				i := strings.IndexByte(line, separator)
				if i < 0 {
					pool = append(pool, line)
					break
				}
				pool = append(pool, line[:i])
				line = line[i+1:]
			}
			g.rows = append(g.rows, pool[first:len(pool):len(pool)])
			cols = max(cols, len(pool)-first)
		}
		return g.withColumns(cols, base)
	}
	if normalized && separator > 0 && separator < utf8.RuneSelf && separator != '"' && separator != '\n' && separator != '\r' {
		if sheet := quotedCSVSheet(text, separator, base, lines, delimiters); sheet != nil {
			return sheet
		}
	}
	// A quoted field can span many lines. Limit speculative allocation.
	n := min(lines, 65536)
	g.rows = make([][]string, 0, n)
	g.starts = make([]int, 0, n)
	r := csv.NewReader(strings.NewReader(text))
	r.Comma = rune(separator)
	r.FieldsPerRecord = -1
	r.ReuseRecord = true
	var pool []string
	cols, fields := 0, 0
	for {
		offset := r.InputOffset()
		row, err := r.Read()
		// encoding/csv skips blank physical lines between records. Restore
		// them without interpreting newlines inside a quoted field as rows.
		skipped := text[offset:r.InputOffset()]
		for len(skipped) > 0 && (skipped[0] == '\n' || strings.HasPrefix(skipped, "\r\n")) {
			if len(g.rows) >= csvMaxRows {
				return &csvSheet{tooLarge: true}
			}
			g.starts = append(g.starts, base+int(offset))
			n := strings.IndexByte(skipped, '\n') + 1
			offset += int64(n)
			skipped = skipped[n:]
			g.rows = append(g.rows, nil)
			cols = max(cols, 1)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			line := 1
			if e, ok := err.(*csv.ParseError); ok {
				line = e.Line
			}
			return &csvSheet{badLine: line}
		}
		cols = max(cols, len(row))
		fields += len(row)
		if cols > csvMaxColumns || fields > csvMaxFields || len(g.rows) >= csvMaxRows {
			return &csvSheet{tooLarge: true}
		}
		g.starts = append(g.starts, base+int(offset))
		if len(pool) < len(row) {
			pool = make([]string, min(4096, max(len(row), n+delimiters-fields)))
		}
		copy(pool, row)
		g.rows = append(g.rows, pool[:len(row):len(row)])
		pool = pool[len(row):]
	}
	return g.withColumns(cols, base)
}

// Quoted records can contain many physical lines. Slice the immutable LF
// snapshot directly, unescaping only fields with doubled quotes. On malformed
// or ambiguous input defer to encoding/csv for its exact error and line.
func quotedCSVSheet(text string, sep byte, base, lines, delimiters int) *csvSheet {
	n := min(lines, 8192)
	g := &csvSheet{cursor: -1, separator: sep, delimiters: delimiters,
		rows: make([][]string, 0, n), starts: make([]int, 0, n)}
	var row []string
	cols, fields := 1, 0
	for i := 0; i < len(text); {
		if len(g.rows) == csvMaxRows {
			return nil
		}
		g.starts = append(g.starts, base+i)
		if text[i] == '\n' {
			g.rows = append(g.rows, nil)
			i++
			continue
		}
		// Keep each record in a single chunk even at a pool boundary.
		remaining := lines + delimiters - fields
		if cap(row) < min(csvMaxColumns, remaining) {
			row = make([]string, 0, min(8192, remaining))
		}
		for {
			if len(row) == csvMaxColumns || fields == csvMaxFields {
				return nil
			}
			var value string
			if i < len(text) && text[i] == '"' {
				i++
				start, escaped := i, false
				for {
					end := strings.IndexByte(text[i:], '"')
					if end < 0 {
						return nil
					}
					i += end + 1
					if i == len(text) || text[i] != '"' {
						break
					}
					i++
					escaped = true
				}
				value = text[start : i-1]
				if escaped {
					value = strings.ReplaceAll(value, "\"\"", "\"")
				}
			} else {
				start := i
				for i < len(text) && text[i] != sep && text[i] != '\n' {
					if text[i] == '"' {
						return nil
					}
					i++
				}
				value = text[start:i]
			}
			fields++
			row = append(row, value)
			if i == len(text) || text[i] == '\n' {
				i++
				break
			}
			if text[i] != sep {
				return nil
			}
			i++
		}
		cols = max(cols, len(row))
		g.rows = append(g.rows, row[:len(row):len(row)])
		row = row[len(row):]
	}
	return g.withColumns(cols, base)
}

func (g *csvSheet) withColumns(cols, base int) *csvSheet {
	if len(g.rows) == 0 {
		// A first editable cell for an empty file. Opening it writes nothing.
		g.starts = []int{base}
		g.rows = [][]string{nil}
		cols = 1
	}
	g.columns = append(g.columns, ui.TableColumn{ID: "row", Title: "#", RowHeader: true, Fixed: true, Width: 64, Align: ui.End})
	for col := 0; col < cols; col++ {
		width := float32(72)
		for _, row := range g.rows[:min(len(g.rows), 80)] {
			if col >= len(row) {
				continue
			}
			w := float32(32)
			for _, ch := range row[col] {
				w += theme.FontBody * 0.58
				if ch >= utf8.RuneSelf {
					w += theme.FontBody * 0.45
				}
				if w >= 320 {
					break
				}
			}
			width = max(width, min(w, 320))
		}
		g.columns = append(g.columns, ui.TableColumn{ID: strconv.Itoa(col), Width: width, MinWidth: 56, Sortable: true})
	}
	return g
}

func csvLetter(col int) string {
	name := ""
	for col >= 0 {
		name = string(rune('A'+col%26)) + name
		col = col/26 - 1
	}
	return name
}

func (g *csvSheet) value(row, col int) string {
	if row < 0 || row >= len(g.rows) || col < 0 || col >= len(g.rows[row]) {
		return ""
	}
	return g.rows[row][col]
}

// Keep extreme field lengths out of one-line layout. The expanded value
// and clipboard read the complete field, including embedded newlines.
func csvLine(value string) string {
	if len(value) > csvPreviewBytes {
		end := csvPreviewBytes
		for !utf8.RuneStart(value[end]) {
			end--
		}
		value = value[:end] + "…"
	}
	if strings.IndexByte(value, '\r') >= 0 {
		value = strings.ReplaceAll(value, "\r", " ")
	}
	if strings.IndexByte(value, '\n') >= 0 {
		value = strings.ReplaceAll(value, "\n", " ↵ ")
	}
	return value
}

func (g *csvSheet) headerCount() int {
	if g.header {
		return 1
	}
	return 0
}

func (g *csvSheet) arrange() {
	start := g.headerCount()
	if g.resort && g.applied == g.sort && g.sort.Column != "" {
		// A different worksheet changed this sort key. Preserve source rows,
		// even for a range, when the cached sheet becomes visible again.
		g.resort = false
		g.generation++
		selected := g.selectedRows()
		row := -1
		if g.cursor >= 0 && g.cursor < len(g.order) {
			row = g.order[g.cursor]
		}
		g.sortRows(start)
		g.selected.Clear()
		for i, r := range g.order {
			if _, ok := slices.BinarySearch(selected, r); ok {
				g.selected.Add(i)
			}
			if r == row {
				g.cursor = i
				g.list.ScrollIntoView(i)
			}
		}
		return
	}
	g.resort = false
	ordered := len(g.order) == len(g.rows)-start && g.applied == g.sort
	if ordered && g.list.Sort != nil {
		return
	}
	g.generation++
	g.dragTarget = -1
	g.applied = g.sort
	g.selected.Clear()
	g.selectedHeader = 0
	g.cursor = -1
	g.list = ui.ListState{Selection: &g.selected, Selected: &g.cursor, CellSelect: true, Sort: &g.sort, Columns: g.list.Columns}
	for i := range g.columns[1:] {
		title := csvLetter(i)
		if g.header && strings.TrimSpace(g.value(0, i)) != "" {
			title = csvLine(g.value(0, i))
		}
		g.columns[i+1].Title = title
	}
	if !ordered {
		g.sortRows(start)
	}
}

func (g *csvSheet) sortRows(start int) {
	g.positions = nil
	n := len(g.rows) - start
	g.order = slices.Grow(g.order[:0], n)[:n]
	for i := range g.order {
		g.order[i] = i + start
	}
	if g.sort.Column == "" {
		return
	}
	col, _ := strconv.Atoi(g.sort.Column)
	// Keep lookups out of the comparator. If any nonblank value is
	// nonnumeric, use one text order for the whole column, including
	// earlier numbers (whose original spelling may matter).
	var numbers []float64
	var keys []string
	blank := make([]bool, len(g.rows))
	for _, r := range g.order {
		value := g.displayValue(r, col)
		if value == "" {
			blank[r] = true
			continue
		}
		v, err := strconv.ParseFloat(value, 64)
		if err != nil {
			keys = make([]string, len(g.rows))
			for _, row := range g.order {
				keys[row] = g.displayValue(row, col)
				blank[row] = keys[row] == ""
			}
			break
		}
		if numbers == nil {
			numbers = make([]float64, len(g.rows))
		}
		numbers[r] = v
	}
	g.numericSort = keys == nil
	slices.SortStableFunc(g.order, func(a, b int) int {
		// Blank rows stay last in either direction, in source order.
		if blank[a] {
			if blank[b] {
				return 0
			}
			return 1
		}
		if blank[b] {
			return -1
		}
		var result int
		if keys != nil {
			result = strings.Compare(keys[a], keys[b])
		} else {
			result = cmp.Compare(numbers[a], numbers[b])
		}
		if g.sort.Descending {
			return -result
		}
		return result
	})
}

// Only a plain delimited file has independent columns. In a workbook,
// even an edit outside the sort column may change its formula results.
func (g *csvSheet) carryOrder(next *csvSheet, e *csvCellEdit) {
	if e.header || g.sort.Column == "" || g.applied != g.sort || len(g.order) != len(g.rows)-g.headerCount() {
		return
	}
	next.applied, next.numericSort = g.applied, g.numericSort
	if g.sort.Column != strconv.Itoa(e.col) {
		next.order = slices.Clone(g.order)
		next.positions = g.positions // immutable inverse, discarded on the next sort
		return
	}
	// Removing the last non-number or adding the first one can switch
	// the comparison mode of every row. Let the normal sort decide then.
	number, err := strconv.ParseFloat(e.value, 64)
	if g.numericSort && e.value != "" && err != nil {
		return
	}
	if !g.numericSort && (e.value == "" || err == nil) {
		old := g.value(e.row, e.col)
		if _, err := strconv.ParseFloat(old, 64); old != "" && err != nil {
			return
		}
	}
	// Exclude the changed row before searching. Ties use original record
	// order in either direction, just like the stable full sort.
	order := slices.Clone(g.order)
	i := slices.Index(order, e.row)
	if i < 0 {
		return
	}
	order = slices.Delete(order, i, i+1)
	at, _ := slices.BinarySearchFunc(order, e.row, func(r, target int) int {
		value := g.value(r, e.col)
		var result int
		switch {
		case value == "" && e.value != "":
			return 1
		case value != "" && e.value == "":
			return -1
		case g.numericSort:
			n, _ := strconv.ParseFloat(value, 64)
			result = cmp.Compare(n, number)
		default:
			result = strings.Compare(value, e.value)
		}
		if result == 0 {
			return cmp.Compare(r, target)
		}
		if g.sort.Descending {
			return -result
		}
		return result
	})
	next.order = slices.Insert(order, at, e.row)
}

func (g *csvSheet) copy(svc ui.Services) string {
	rows, cols := g.selectedCells()
	if len(rows) == 0 || len(cols) == 0 {
		return ""
	}
	text := g.selectionText(rows, cols)
	worksheetLatestTextClipboard.Store(nil)
	svc.WriteClipboard(text)
	return text
}

// Keep selection order consistent between clipboard and plugins, including
// sorted records and the optional header.
func (g *csvSheet) selectedCells() ([]int, []int) {
	cols := g.selectedCols()
	rows := slices.Sorted(g.selected.All())
	for i, row := range rows {
		rows[i] = g.order[row]
	}
	if g.headerSelected() {
		rows, cols = []int{0}, []int{g.selectedHeader - 1}
	}
	return rows, cols
}

func (g *csvSheet) selectionText(rows, cols []int) string {
	if len(rows) == 0 || len(cols) == 0 {
		return ""
	}
	if len(rows) == 1 && len(cols) == 1 {
		value := g.displayValue(rows[0], cols[0])
		if !strings.ContainsAny(value, "\n\t") {
			return value
		}
	}
	var out strings.Builder
	w := csv.NewWriter(&out)
	w.Comma = '\t'
	record := make([]string, len(cols))
	for _, r := range rows {
		for i, col := range cols {
			record[i] = g.displayValue(r, col)
		}
		if len(record) == 1 && record[0] == "" {
			// A blank last line is otherwise indistinguishable from a
			// terminating newline when pasted into another range.
			w.Flush()
			out.WriteString("\"\"\n")
		} else {
			_ = w.Write(record)
		}
	}
	w.Flush()
	return strings.TrimSuffix(out.String(), "\n")
}

func (s *TabSurface) pasteClipboardCSV(g *csvSheet, svc ui.Services) {
	if s.book != nil && s.pasteFormula(g, svc) {
		return
	}
	s.pasteCSV(g, svc.ReadClipboard())
}

func (s *TabSurface) cutCSV(g *csvSheet, svc ui.Services) {
	if s.book != nil && s.book.current().guard != nil {
		rows, cols := g.selectedCells()
		for _, r := range rows {
			for _, c := range cols {
				if err := s.book.current().canEditCell(csvPoint{r, c}); err != nil {
					s.setSourceSaveStatus(err.Error())
					return
				}
			}
		}
	}
	if s.book != nil {
		if s.cutFormula(g, svc) {
			return
		}
		rows, cols := g.selectedCells()
		if needsClipboardTextEscape(g, rows, cols) {
			s.copyCSV(g, svc)
			if s.book.clipboard == nil || s.book.clipboard.key == "" {
				s.setSourceSaveStatus(theme.Tr("剪贴板无法保留文本类型，原格未变。", "Clipboard lost text type. Source cell unchanged."))
				return
			}
			s.csvAction(g, csvClear, g.point(), true)
			return
		}
	}
	text := g.copy(svc)
	if text == "" {
		return
	}
	if strings.ReplaceAll(svc.ReadClipboard(), "\r\n", "\n") != text {
		if s.OnNotify != nil {
			s.OnNotify(theme.Tr("复制失败，选区已保留", "Copy failed. Selection kept."), "error")
		}
		return
	}
	s.csvAction(g, csvClear, g.point(), true)
}

// A plain CSV cell is one clipped line. Reuse advances for independent
// characters, including when Table asks for the natural width on auto-fit.
// Contextual scripts use retained, fully shaped text runs instead.
type csvGridFont struct {
	font     ui.Font
	baseline float32
	glyphs   map[rune]ui.Glyph
	ascii    [utf8.RuneSelf]float32
	digits   [100]float32
	scratch  []ui.Glyph
	runs     map[csvTextKey]*csvTextRun
	runBytes int
}

func (f *csvGridFont) glyph(ch rune) (ui.Glyph, bool) {
	if v, ok := f.glyphs[ch]; ok {
		return v, true
	}
	switch {
	case ch >= ' ' && ch <= '~', ch >= 0xff01 && ch <= 0xff5e:
	case ch == '…', ch == '↵', ch == '。', ch == '、', ch == '·', ch >= '‐' && ch <= '‟':
	case unicode.IsLetter(ch) && unicode.In(ch, unicode.Latin, unicode.Han, unicode.Greek, unicode.Cyrillic):
	default:
		return ui.Glyph{}, false
	}
	gs := ui.Shape(string(ch), f.font)
	if len(gs) != 1 || gs[0].Advance <= 0 {
		return ui.Glyph{}, false
	}
	f.glyphs[ch] = gs[0]
	if ch < utf8.RuneSelf {
		f.ascii[ch] = gs[0].Advance
	}
	return gs[0], true
}

func (f *csvGridFont) measure(value, family string, size float32) (float32, bool) {
	f.prepare(family, size)
	if _, ok := f.glyph('…'); !ok {
		return 0, false
	}
	var width float32
	for _, ch := range value {
		if ch < utf8.RuneSelf && f.ascii[ch] > 0 {
			width += f.ascii[ch]
			continue
		}
		gl, ok := f.glyph(ch)
		if !ok {
			return 0, false
		}
		width += gl.Advance
	}
	return width, true
}

func (f *csvGridFont) prepare(family string, size float32) {
	if f.glyphs == nil || f.font.Family != family || f.font.Size != size {
		font := f.font
		font.Family, font.Size = family, size
		*f = csvGridFont{font: font}
		m := f.font.Metrics()
		f.baseline = (m.Ascent - m.Descent) / 2
		f.glyphs = make(map[rune]ui.Glyph)
	}
}

func (f *csvGridFont) cell(c *ui.Context, value string, size float32, color ui.Color, align ui.Align, framed bool) ui.Element {
	width, ok := f.measure(value, c.Theme().Font, size)
	if !ok {
		return ui.Element{}
	}
	line := ui.Box(c).Width(width).MinWidth(0).Height(theme.LineBody).Role(ui.RoleText).Label(value)
	var inset float32
	if framed {
		// Span the Table's horizontal padding so the text and grid lines share
		// a single node. Keep the natural content width for double-click fit.
		inset = c.Theme().Space(2.5)
		line.MarginX(-inset).Width(width + 2*inset).Grow(1).Height(theme.HeightControl)
	} else if align != ui.Start {
		line.Grow(1)
	}
	return line.Draw(func(p *ui.Painter, r ui.Rect) {
		f.draw(p, r, value, width, inset, color, align)
	})
}

func (f *csvGridFont) draw(p *ui.Painter, r ui.Rect, value string, width, inset float32, color ui.Color, align ui.Align) {
	dots := f.glyphs['…']
	room := r.W - 2*inset
	run := f.scratch[:0]
	var x float32
	for _, ch := range value {
		gl := f.glyphs[ch]
		if width > room+0.01 && x+gl.Advance+dots.Advance > room {
			dots.X = x
			run = append(run, dots)
			x += dots.Advance
			break
		}
		gl.X = x
		run = append(run, gl)
		x += gl.Advance
	}
	left := r.X + inset
	switch align {
	case ui.End:
		left += max(0, room-x)
	case ui.Center:
		left += max(0, room-x) / 2
	}
	p.Glyphs(run, left, r.Y+r.H/2+f.baseline, color)
	f.scratch = run
}

// Font metrics and shaping depend on emphasis, but not on cell colors.
func (v *csvView) cellFont(face worksheetFace) *csvGridFont {
	if !face.bold && !face.italic {
		return &v.gridFont
	}
	key := 0
	if face.bold {
		key++
	}
	if face.italic {
		key += 2
	}
	slot := &v.styledFonts[key-1]
	if *slot == nil {
		font := ui.Font{Italic: face.italic, Lang: v.gridFont.font.Lang}
		if face.bold {
			font.Weight = theme.WeightTitle
		}
		*slot = &csvGridFont{font: font}
	}
	return *slot
}

func (s *TabSurface) gridCell(c *ui.Context, g *csvSheet, row, col int, value string, pal *theme.Palette) ui.Element {
	align := ui.Start
	var face worksheetFace
	if s.book != nil {
		part, pos := s.book.current(), csvPoint{g.order[row], col - 1}
		face = part.styles.face(pos)
		if part.hiddenRows[pos.row] || part.hiddenCols[pos.col] || (face != (worksheetFace{}) && g.list.RowHeight == 0) {
			return ui.Element{}
		}
		align = part.cellAlignment(pos, face, value)
	}
	color, bg := face.colors(pal, g.cellSelected(row, col))
	f := s.csv.cellFont(face)
	styled := face != (worksheetFace{})
	if !styled {
		line := f.cell(c, value, theme.FontBody, color, align, g.list.RowHeight > 0)
		if line.Valid() || g.list.RowHeight == 0 || align != ui.Start || c.Direction() == ui.RightToLeft {
			return line
		}
	} else {
		f.prepare(c.Theme().Font, theme.FontBody)
	}
	dir, ok := csvTextDirection(value)
	if (!ok && value != "") || c.Direction() == ui.RightToLeft {
		return ui.Element{}
	}
	inset := c.Theme().Space(2.5)
	line := ui.Box(c).Grow(1).MinWidth(0).MarginX(-inset).Height(theme.HeightControl).Role(ui.RoleText).Label(value)
	if bg.A != 0 {
		line.Background(bg)
	}
	// A header double-click needs the natural width even for clipped rows.
	if g.fitColumn == col && value != "" {
		line.Width(f.shapedRun(value).line.Rect.W + 2*inset)
	}
	return line.Draw(func(p *ui.Painter, r ui.Rect) {
		if styled {
			f.drawWorksheetText(p, r, value, inset, color, align, face)
			return
		}
		f.drawShaped(p, r, value, dir, inset, color)
	})
}

func (s *TabSurface) renderCSV(c *ui.Context) {
	s.applyPendingSaveResult()
	pal := theme.Ocean()
	g := s.csvSnapshot()
	if g == nil {
		ui.Box(c).Fill().Center().Children(func() { bui.SparkleLoader(c, theme.IconRow, pal.TextSecondary, pal.Accent) })
		return
	}
	if len(g.rows) == 0 {
		// A queued search on malformed or oversized input belongs in Source.
		if f := &s.csv.find; s.book == nil && f.open && f.focus {
			f.open, f.focus = false, false
			s.OpenFind(f.replace)
			c.Invalidate()
			return
		}
		msg := theme.Tr("空表格", "Empty table")
		if g.tooLarge {
			msg = theme.Tr("切到原文查看全表", "View full table in source")
		}
		if g.badLine > 0 {
			msg = fmt.Sprintf(theme.Tr("第 %d 行引号有误，请核对原文", "Check source quotes on line %d"), g.badLine)
		}
		ui.Column(c).Fill().Children(func() {
			if s.book == nil && !s.csv.fixedSeparator {
				ui.Row(c).FillWidth().Padding(theme.Space4, theme.Space8).Gap(theme.Space4).AlignItems(ui.Center).Justify(ui.End).Children(func() {
					s.renderCSVSeparator(c)
				})
			}
			s.renderFilePreviewError(c, msg)
		})
		return
	}
	if g.editHeader > 0 {
		g.header = false
		g.arrange()
		g.choose(csvPoint{0, g.editHeader - 1})
		if e := s.startCSVEdit(g); e != nil {
			e.header = true
		} else {
			g.header = true
		}
		g.editHeader = 0
	}
	g.arrange()
	g.enforceCellSelection()
	stage := ui.Column(c.Key("csv-sheet:" + s.Path)).Fill().MinWidth(0).Clip().Background(pal.Paper)
	// A switch to an existing tab bypasses the input's usual blur frame.
	grid := s.csv
	stage.OnUnmount(func() {
		if s.csv == grid && grid.edit != nil {
			s.finishCSVEdit()
		}
	})
	stage.Children(func() {
		s.renderCSVTools(c, g)
		if s.csv.sheet != g {
			return // A delimiter change invalidated this projection.
		}
		var activeBounds ui.Rect
		hoverRow := -1
		canDrag := (s.book == nil || s.book.current().guard == nil) && !s.Source.ReadOnly && s.csv.edit == nil && g.sort.Column == ""

		label := theme.Tr("CSV 表格", "CSV table")
		if s.book != nil {
			label = theme.Tr("工作表 ", "Worksheet ") + s.book.active
		} else if g.separator == '\t' {
			label = theme.Tr("TSV 表格", "TSV table")
		}
		if e := s.csv.edit; e != nil {
			// A resize can move the edited row outside the virtualized range.
			if height := g.list.Bounds(c).H; height != e.tableHeight {
				e.tableHeight = height
				g.list.ScrollIntoView(g.cursor)
			}
		}
		window := s.prepareCSVTable(c, g, &pal)
		if window != nil || len(g.order) >= 1000 {
			// Columns can mount as late as the frame after a thumb jump.
			bui.SkipContentArrival(stage)
		}
		cell := func(row, slot int) {
			col, end := window.span(slot)
			if end > col+1 {
				ui.Box(c).Absolute().Top(0).Bottom(0).Left(0).Right(0).IgnoreInput(true).Draw(window.paint(c, grid, g, &pal, row, slot))
				return
			}
			rec := g.order[row]
			e := grid.edit
			editing := e != nil && e.row == rec && e.col == col-1
			var value string
			var line ui.Element
			if col > 0 && !editing {
				value = csvLine(g.displayValue(rec, col-1))
				line = s.gridCell(c, g, row, col, value, &pal)
			}
			box := line
			if !box.Valid() || g.list.RowHeight == 0 {
				box = ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).IgnoreInput(true)
			}
			box.BorderWidth(0, 1, 1, 0).BorderColor(pal.Hairline)
			if canDrag && rec == g.dragTarget {
				box.Background(pal.Accent.Alpha(0.15))
			}
			if col == 0 {
				if canDrag {
					grip := ui.Box(c).Absolute().Left(theme.Space2).Top(0).Bottom(0).Width(theme.Space20).Center().Cursor(ui.CursorGrab).Drag(csvRowDrag{g, rec})
					grip.Children(func() { icons.Duo(c, icons.Drag, theme.IconInline, grip.Dragging()) })
					bui.Tooltip(c, grip, theme.Tr("拖动行排序", "Drag to reorder rows"))
					_, y, _ := box.PointerPosition()
					if y >= 0 && y < box.LayoutBounds().H {
						hoverRow = rec
					}
				}
				number := strconv.Itoa(rec + 1)
				label := grid.rowFont.cell(c, number, theme.FontSmall, pal.TextSecondary, ui.Start, false)
				if !label.Valid() {
					label = ui.Text(c, number).FontSize(theme.FontSmall).TextColor(pal.TextSecondary).SingleLine()
				}
				if e != nil && s.book == nil {
					// Variable-height Table cells add Space(1.5) on each side.
					// Keep the browsing height as a floor while the editor wraps.
					label.MinHeight(theme.HeightControl - 2*c.Theme().Space(1.5))
				}
				return
			}
			// The pinned header follows the body scroller. Reveal its column
			// through the first data row without selecting that row.
			active := row == g.cursor && g.list.Cells.Cursor == g.columns[col].ID
			if active {
				activeBounds = box.LayoutBounds()
			}
			if g.reveal && (active || row == 0 && g.selectedHeader == col && g.headerSelected()) {
				box.ScrollIntoView(ui.ScrollIntoViewOptions{Animation: &bui.SpringTactile})
				g.reveal = false
			}
			if editing {
				e.render(c, box.LayoutBounds().W)
				s.csv.dirty.Store(e.value != e.original)
				return
			}
			if line.Valid() {
				return
			}
			text := ui.Text(c, value).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).SingleLine().Ellipsis("…").MinWidth(0)
			if s.book != nil {
				s.book.current().paintCell(g, row, col, value, box, text, &pal)
			}
		}
		var table ui.Element
		if theme.VellumEnabled() {
			bui.MenuThemed(c).FillWidth().MinHeight(0).Grow(1).Children(func() { table = s.csvGrid(c, g, cell) })
		} else {
			table = s.csvGrid(c, g, cell)
		}
		table.Label(label)
		if window != nil && table.LayoutBounds().W > 0 {
			table.InView()
		}
		if g.enforceCellSelection() {
			c.Invalidate()
		}
		if canDrag {
			old := g.dragTarget
			g.dragTarget = -1
			if drag, over := ui.DragOver[csvRowDrag](table); over && drag.sheet == g && drag.row != hoverRow {
				g.dragTarget = hoverRow
			}
			if drag, ok := ui.Drop[csvRowDrag](table); ok && drag.sheet == g && hoverRow >= 0 {
				s.csvMoveRow(g, drag.row, hoverRow)
			}
			if old != g.dragTarget {
				c.Invalidate()
			}
		}
		g.focused = table.Focused()
		if table.Changed() && len(g.list.Columns.Order) > 0 && !s.Source.ReadOnly {
			if s.book == nil || canDrag {
				s.csvMoveColumns(g)
			} else {
				g.list.Columns.Order = nil
			}
			c.Invalidate()
		}
		// Only a single selected cell accepts typing. Keep the IME candidate
		// window at that cell until the committed text opens the editor.
		if !s.Source.ReadOnly && s.csv.edit == nil && g.singleCell() {
			b := table.LayoutBounds()
			table.TextCaret(ui.Rect{
				X: min(max(0, activeBounds.X-b.X+theme.Space8), max(0, b.W-1)),
				Y: min(max(0, activeBounds.Y-b.Y), max(0, b.H-theme.HeightControl)),
				W: 1, H: theme.HeightControl,
			})
		}
		bui.Probe(table, "csv-grid")
		svc := c.Services()
		table.HandleInput(func(ev ui.InputEvent) bool {
			if window != nil && ev.Kind == ui.InputScroll && ev.Precise {
				dx := ev.DX
				if dx == 0 && ev.Mods&ui.Shift != 0 {
					dx = ev.DY
				}
				window.wheelX += dx
			}
			if filePreviewCopy(ev) {
				s.copyCSV(g, svc)
				return true
			}
			return s.csvTableInput(g, svc, ev)
		})
		if s.focusPending {
			s.focusPending = false
			if s.shortcutsAllowed {
				table.Focus()
			}
		}
		if table.Submitted() {
			if s.Source.ReadOnly {
				g.expanded = !g.expanded
			} else {
				s.startCSVEdit(g)
			}
			c.Invalidate()
		}
		if g.sort != g.applied {
			c.Invalidate()
		}
		bui.Divider(c)
		s.renderCSVBar(c, g, stage.LayoutBounds().W)
		if e := s.csv.edit; e != nil {
			row, col, ok := g.activeCell()
			switch {
			case e.cancel:
				s.csv.clearEdit()
				table.Focus()
				c.Invalidate()
			case e.submit || !ok || row != e.row || col != e.col || g.sort != g.applied || len(g.order) != len(g.rows)-g.headerCount():
				if !s.finishCSVEdit() {
					e.submit = false
					return
				}
				if e.tab != 0 && (s.book == nil || !s.book.current().moveInput(g, e.tab)) {
					g.moveColumn(e.tab)
				}
				if e.refocus || ok && (row != e.row || col != e.col) {
					s.RequestFocus()
				}
				c.Invalidate()
			}
		}
		if len(g.rows) > 1 && (s.csv.edit == nil || !s.csv.edit.header) {
			s.csv.noHeader = !g.header
		}
	})
}

func (s *TabSurface) csvGrid(c *ui.Context, g *csvSheet, cell func(int, int)) ui.Element {
	table := func() ui.Element {
		// The first press on a long sheet must hit the thumb even before
		// the framework has painted a hover frame.
		cols := g.columns
		if g.columnWindow != nil {
			cols = g.columnWindow.columns
		}
		return ui.Table(c.Key("csv-grid"), &g.list, cols, len(g.order), cell).ColumnCount(len(g.columns)).
			KeepScrollbars(s.book == nil && len(g.order) >= 1000).MinHeight(0).Grow(1)
	}
	if !c.Preferences().ReduceMotion || !s.csv.find.open {
		return table().FillWidth().MinWidth(0)
	}
	// MyGo 0.9's immediate List reveal moves vertically only. Let a
	// horizontal scroller reveal wide matches when motion is disabled.
	var width float32
	for _, col := range g.columns {
		w := col.Width
		if custom, ok := g.list.Columns.Widths[col.ID]; ok {
			w = custom
		}
		width += max(w, col.MinWidth)
	}
	var grid ui.Element
	bui.ScrollHorizontal(c).FillWidth().Grow(1).MinHeight(0).MinWidth(0).Children(func() {
		grid = table().MinWidth(width).FillHeight()
	})
	return grid
}

func (s *TabSurface) renderCSVBar(c *ui.Context, g *csvSheet, width float32) {
	pal := theme.Ocean()
	value, address := "", ""
	editable := !s.Source.ReadOnly
	var hint string
	if row, col, ok := g.activeCell(); ok {
		address = csvLetter(col) + strconv.Itoa(row+1)
		value = g.editValue(row, col)
		if s.book != nil {
			part, p := s.book.current(), csvPoint{row, col}
			if part.hiddenInput(p) || !part.selectionAllowed(p) {
				value = ""
			}
			if part.guard != nil && editable {
				editable = part.formInput(p)
				hint = theme.Tr("已锁定", "Locked")
				if editable {
					hint = theme.Tr("可填写", "Unlocked")
				}
			}
		}
	}
	if e := s.csv.edit; e != nil {
		value = e.value
	}
	ui.Row(c).FillWidth().Height(theme.HeightControl + theme.Space4).Shrink(0).PaddingX(theme.Space10).AlignItems(ui.Center).Gap(theme.Space8).Children(func() {
		if address != "" {
			ui.Text(c, address).FontSize(theme.FontSmall).FontWeight(theme.WeightControl).TextColor(pal.Accent).Shrink(0)
			bui.VDivider(c, theme.LineSmall)
			ui.Text(c, csvLine(value)).FontSize(theme.FontBody).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
			if e := s.csv.edit; e != nil {
				if bui.IconButton(c, icons.Close, bui.IconButtonOptions{ID: "csv-cancel", Tooltip: theme.Tr("取消编辑", "Cancel edit")}).KeepFocus().Clicked() {
					e.cancel = true
				}
				if bui.IconButton(c, icons.Check, bui.IconButtonOptions{ID: "csv-commit", Tooltip: theme.Tr("确认修改", "Apply edit")}).KeepFocus().Clicked() {
					e.submit, e.refocus = true, true
				}
				return
			}
			if hint != "" && width >= 430 {
				ui.Text(c, hint).FontSize(theme.FontSmall).TextColor(pal.TextSecondary).SingleLine().Shrink(0)
			}
			if s.book != nil && editable && g.singleCell() {
				s.renderWorksheetList(c, g, g.point())
			}
			if editable && bui.IconButton(c, icons.Pencil, bui.IconButtonOptions{ID: "csv-edit", Tooltip: theme.Tr("编辑单元格", "Edit cell")}).Clicked() {
				s.startCSVEdit(g)
				c.Invalidate()
			}
			glyph, tip := icons.ChevronUp, theme.Tr("展开单元格", "Expand cell")
			if g.expanded {
				glyph, tip = icons.ChevronDown, theme.Tr("收起单元格", "Collapse cell")
			}
			if bui.IconButton(c, glyph, bui.IconButtonOptions{ID: "csv-expand", Tooltip: tip}).Clicked() {
				g.expanded = !g.expanded
				c.Invalidate()
			}
			if bui.IconButton(c, icons.Copy, bui.IconButtonOptions{ID: "csv-copy", Tooltip: theme.Tr("复制选区", "Copy selection")}).Clicked() {
				s.copyCSV(g, c.Services())
			}
		} else {
			ui.Box(c).Grow(1)
		}
		if g.sort.Column != "" {
			if bui.IconButton(c, icons.Refresh, bui.IconButtonOptions{ID: "csv-unsort", Tooltip: theme.Tr("恢复原序", "Restore original order")}).Clicked() {
				g.sort = ui.SortOrder{}
				c.Invalidate()
			}
		}
		if s.book == nil && len(g.rows) > 1 && bui.Checkbox(c, "csv-header", theme.Tr("首行作表头", "First row as header"), &g.header, false) {
			c.Invalidate()
		}
		if width >= 590 && s.book == nil {
			bui.VDivider(c, theme.LineSmall)
			ui.Text(c, fmt.Sprintf(theme.Tr("%d 行  %d 列", "Rows: %d  Columns: %d"), len(g.rows), len(g.columns)-1)).FontSize(theme.FontSmall).TextColor(pal.TextSecondary).SingleLine().Shrink(0)
		}
		if s.book != nil && s.Source.ReadOnly {
			ui.Text(c, theme.Tr("工作表只读", "Read-only worksheet")).FontSize(theme.FontBody).TextColor(pal.TextSecondary).SingleLine().Shrink(0)
		}
	})
	if g.expanded && address != "" {
		bui.Divider(c)
		bui.Scroll(c.Key("csv-value:" + address)).FillWidth().Height(theme.LineBody*5 + theme.Space16).Shrink(0).Children(func() {
			ui.Text(c, value).FillWidth().Padding(theme.Space8, theme.Space12).FontSize(theme.FontBody).FixedLineHeight(theme.LineBody).Wrap().Selectable()
		})
	}
}
