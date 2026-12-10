package editor

import (
	"fmt"
	"math"
	"strings"

	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	appUi "block/internal/ui"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (s *Session) isTableWholeSelected(id model.BlockID) bool {
	return s.tableMenuBlock == id && s.tableMenuKind == "table"
}

func (s *Session) isTableColSelected(id model.BlockID, col int) bool {
	return s.tableMenuBlock == id && s.tableMenuKind == "col" && s.tableMenuIndex == col
}

func (s *Session) isTableRowSelected(id model.BlockID, row int) bool {
	return s.tableMenuBlock == id && s.tableMenuKind == "row" && s.tableMenuIndex == row
}

func (s *Session) toggleTableWholeMenu(idx int, id model.BlockID) {
	s.FocusBlock(idx)
	if s.tableMenuBlock == id && s.tableMenuKind == "table" {
		s.tableMenuBlock = 0
		s.tableMenuKind = ""
		return
	}
	s.closeTransientOverlays()
	s.tableMenuBlock = id
	s.tableMenuKind = "table"
	s.tableMenuIndex = 0
}

func (s *Session) toggleTableColMenu(idx int, id model.BlockID, col int) {
	s.FocusBlock(idx)
	s.tableActiveBlock = id
	s.tableActiveCol = col
	if s.tableMenuBlock == id && s.tableMenuKind == "col" && s.tableMenuIndex == col {
		s.tableMenuBlock = 0
		s.tableMenuKind = ""
		return
	}
	s.closeTransientOverlays()
	s.tableMenuBlock = id
	s.tableMenuKind = "col"
	s.tableMenuIndex = col
}

func (s *Session) toggleTableRowMenu(idx int, id model.BlockID, row int) {
	s.FocusBlock(idx)
	s.tableActiveBlock = id
	s.tableActiveRow = row
	if s.tableMenuBlock == id && s.tableMenuKind == "row" && s.tableMenuIndex == row {
		s.tableMenuBlock = 0
		s.tableMenuKind = ""
		return
	}
	s.closeTransientOverlays()
	s.tableMenuBlock = id
	s.tableMenuKind = "row"
	s.tableMenuIndex = row
}

// --- Table Column / Row / Whole-Table Operations ---

func uniformColTint(tbl *model.TableData, col int) (model.TableTint, bool) {
	if tbl == nil || len(tbl.Rows) == 0 || col < 0 || col >= len(tbl.Rows[0]) {
		return model.TableTintNone, false
	}
	first := tbl.Rows[0][col].Tint
	for r := 1; r < len(tbl.Rows); r++ {
		if col < len(tbl.Rows[r]) && tbl.Rows[r][col].Tint != first {
			return model.TableTintNone, false
		}
	}
	return first, true
}

func uniformRowTint(tbl *model.TableData, row int) (model.TableTint, bool) {
	if tbl == nil || row < 0 || row >= len(tbl.Rows) || len(tbl.Rows[row]) == 0 {
		return model.TableTintNone, false
	}
	first := tbl.Rows[row][0].Tint
	for c := 1; c < len(tbl.Rows[row]); c++ {
		if tbl.Rows[row][c].Tint != first {
			return model.TableTintNone, false
		}
	}
	return first, true
}

func uniformRowAlignOverride(tbl *model.TableData, row int) (model.ColAlign, bool) {
	if tbl == nil || row < 0 || row >= len(tbl.Rows) || len(tbl.Rows[row]) == 0 {
		return model.ColAlignNone, false
	}
	first := tbl.CellEffectiveAlign(row, 0)
	anyOverride := tbl.Rows[row][0].Align != model.ColAlignNone
	for c := 1; c < len(tbl.Rows[row]); c++ {
		if tbl.CellEffectiveAlign(row, c) != first {
			return model.ColAlignNone, false
		}
		if tbl.Rows[row][c].Align != model.ColAlignNone {
			anyOverride = true
		}
	}
	if !anyOverride {
		return model.ColAlignNone, false
	}
	return first, true
}

func tableUniformAlign(tbl *model.TableData, kind string, targetRow, targetCol int) (model.ColAlign, bool) {
	if tbl == nil || len(tbl.Rows) == 0 || len(tbl.Rows[0]) == 0 {
		return model.ColAlignNone, false
	}
	switch kind {
	case "col":
		first := tbl.CellEffectiveAlign(0, targetCol)
		for r := 1; r < len(tbl.Rows); r++ {
			if tbl.CellEffectiveAlign(r, targetCol) != first {
				return model.ColAlignNone, false
			}
		}
		return first, true
	case "row":
		if targetRow < 0 || targetRow >= len(tbl.Rows) {
			return model.ColAlignNone, false
		}
		first := tbl.CellEffectiveAlign(targetRow, 0)
		for c := 1; c < len(tbl.Rows[targetRow]); c++ {
			if tbl.CellEffectiveAlign(targetRow, c) != first {
				return model.ColAlignNone, false
			}
		}
		return first, true
	case "table":
		first := tbl.CellEffectiveAlign(0, 0)
		for r := range tbl.Rows {
			for c := range tbl.Rows[r] {
				if tbl.CellEffectiveAlign(r, c) != first {
					return model.ColAlignNone, false
				}
			}
		}
		return first, true
	default:
		return model.ColAlignNone, false
	}
}

func tableUniformTint(tbl *model.TableData, kind string, targetRow, targetCol int) (model.TableTint, bool) {
	switch kind {
	case "row":
		return uniformRowTint(tbl, targetRow)
	case "col":
		return uniformColTint(tbl, targetCol)
	default:
		return model.TableTintNone, false
	}
}

func (s *Session) tableSetColAlign(blockID model.BlockID, col int, align model.ColAlign) {
	if s.readOnly {
		return
	}
	idx := s.blockIndexByID(blockID)
	if idx < 0 {
		return
	}
	b := &s.doc.Blocks[idx]
	if b.Table == nil || len(b.Table.Rows) == 0 || col < 0 || col >= len(b.Table.Rows[0]) {
		return
	}
	cols := len(b.Table.Rows[0])
	cur := model.ColAlignNone
	if col < len(b.Table.Aligns) {
		cur = b.Table.Aligns[col]
	}
	hasOverride := false
	for r := range b.Table.Rows {
		if col < len(b.Table.Rows[r]) && b.Table.Rows[r][col].Align != model.ColAlignNone {
			hasOverride = true
			break
		}
	}
	if !hasOverride && (cur == align || (cur == model.ColAlignNone && align == model.ColAlignLeft)) {
		return
	}
	s.pushUndo()
	for len(b.Table.Aligns) < cols {
		b.Table.Aligns = append(b.Table.Aligns, model.ColAlignNone)
	}
	b.Table.Aligns[col] = align
	// Last-write-wins: clear any cell-level alignment overrides in this column.
	for r := range b.Table.Rows {
		if col < len(b.Table.Rows[r]) {
			b.Table.Rows[r][col].Align = model.ColAlignNone
		}
	}
	b.Dirty = true
	b.CleanSource = ""
	s.markDirty()
}

func (s *Session) tableSetRowAlign(blockID model.BlockID, row int, align model.ColAlign) {
	if s.readOnly {
		return
	}
	idx := s.blockIndexByID(blockID)
	if idx < 0 {
		return
	}
	b := &s.doc.Blocks[idx]
	if b.Table == nil || row < 0 || row >= len(b.Table.Rows) || len(b.Table.Rows[row]) == 0 {
		return
	}
	if cur, ok := tableUniformAlign(b.Table, "row", row, 0); ok && cur == align {
		return
	}
	s.pushUndo()
	for c := range b.Table.Rows[row] {
		if align == b.Table.ColBaseAlign(c) {
			b.Table.Rows[row][c].Align = model.ColAlignNone
		} else {
			b.Table.Rows[row][c].Align = align
		}
	}
	b.Dirty = true
	b.CleanSource = ""
	s.markDirty()
}

func (s *Session) tableSetAllAlign(blockID model.BlockID, align model.ColAlign) {
	if s.readOnly {
		return
	}
	idx := s.blockIndexByID(blockID)
	if idx < 0 {
		return
	}
	b := &s.doc.Blocks[idx]
	if b.Table == nil || len(b.Table.Rows) == 0 || len(b.Table.Rows[0]) == 0 {
		return
	}
	if cur, ok := tableUniformAlign(b.Table, "table", 0, 0); ok && cur == align {
		return
	}
	s.pushUndo()
	cols := len(b.Table.Rows[0])
	b.Table.Aligns = make([]model.ColAlign, cols)
	for c := 0; c < cols; c++ {
		if align == model.ColAlignLeft {
			b.Table.Aligns[c] = model.ColAlignNone
		} else {
			b.Table.Aligns[c] = align
		}
	}
	for r := range b.Table.Rows {
		for c := range b.Table.Rows[r] {
			b.Table.Rows[r][c].Align = model.ColAlignNone
		}
	}
	b.Dirty = true
	b.CleanSource = ""
	s.markDirty()
}

func (s *Session) tableSetColTint(blockID model.BlockID, col int, tint model.TableTint) {
	if s.readOnly {
		return
	}
	idx := s.blockIndexByID(blockID)
	if idx < 0 {
		return
	}
	b := &s.doc.Blocks[idx]
	if b.Table == nil || len(b.Table.Rows) == 0 || col < 0 || col >= len(b.Table.Rows[0]) {
		return
	}
	if cur, ok := uniformColTint(b.Table, col); ok && cur == tint {
		return
	}
	s.pushUndo()
	for r := range b.Table.Rows {
		if col < len(b.Table.Rows[r]) {
			b.Table.Rows[r][col].Tint = tint
		}
	}
	b.Dirty = true
	b.CleanSource = ""
	s.markDirty()
}

func (s *Session) tableSetRowTint(blockID model.BlockID, row int, tint model.TableTint) {
	if s.readOnly {
		return
	}
	idx := s.blockIndexByID(blockID)
	if idx < 0 {
		return
	}
	b := &s.doc.Blocks[idx]
	if b.Table == nil || row < 0 || row >= len(b.Table.Rows) {
		return
	}
	if cur, ok := uniformRowTint(b.Table, row); ok && cur == tint {
		return
	}
	s.pushUndo()
	for c := range b.Table.Rows[row] {
		b.Table.Rows[row][c].Tint = tint
	}
	b.Dirty = true
	b.CleanSource = ""
	s.markDirty()
}

func (s *Session) tableToggleHeaderRow(blockID model.BlockID) {
	if s.readOnly {
		return
	}
	idx := s.blockIndexByID(blockID)
	if idx < 0 {
		return
	}
	b := &s.doc.Blocks[idx]
	if b.Table == nil {
		return
	}
	s.pushUndo()
	b.Table.NoHeaderRow = !b.Table.NoHeaderRow
	if b.Table.NoHeaderRow && len(b.Table.Rows) > 0 {
		for c := range b.Table.Rows[0] {
			b.Table.Rows[0][c].Header = false
		}
	}
	b.Dirty = true
	b.CleanSource = ""
	s.markDirty()
}

func (s *Session) tableToggleHeaderCol(blockID model.BlockID) {
	if s.readOnly {
		return
	}
	idx := s.blockIndexByID(blockID)
	if idx < 0 {
		return
	}
	b := &s.doc.Blocks[idx]
	if b.Table == nil {
		return
	}
	s.pushUndo()
	b.Table.HeaderCol = !b.Table.HeaderCol
	b.Dirty = true
	b.CleanSource = ""
	s.markDirty()
}

func (s *Session) tableDuplicateRow(blockID model.BlockID, row int) {
	if s.readOnly {
		return
	}
	idx := s.blockIndexByID(blockID)
	if idx < 0 {
		return
	}
	b := &s.doc.Blocks[idx]
	if b.Table == nil || row < 0 || row >= len(b.Table.Rows) {
		return
	}
	s.pushUndo()
	src := b.Table.Rows[row]
	dup := make([]model.TableCell, len(src))
	for c, cell := range src {
		dup[c] = model.TableCell{
			Spans: append([]model.Span(nil), cell.Spans...),
			Align: cell.Align,
			Tint:  cell.Tint,
		}
	}
	at := row + 1
	oldLen := len(b.Table.Rows)
	rows := make([][]model.TableCell, 0, oldLen+1)
	rows = append(rows, b.Table.Rows[:at]...)
	rows = append(rows, dup)
	rows = append(rows, b.Table.Rows[at:]...)
	b.Table.Rows = rows
	b.Dirty = true
	b.CleanSource = ""
	s.markDirty()
}

func (s *Session) tableClearRow(blockID model.BlockID, row int) {
	if s.readOnly {
		return
	}
	idx := s.blockIndexByID(blockID)
	if idx < 0 {
		return
	}
	b := &s.doc.Blocks[idx]
	if b.Table == nil || row < 0 || row >= len(b.Table.Rows) {
		return
	}
	anyNonEmpty := false
	for c := range b.Table.Rows[row] {
		if b.Table.Rows[row][c].PlainText() != "" {
			anyNonEmpty = true
			break
		}
	}
	if !anyNonEmpty {
		return
	}
	s.pushUndo()
	for c := range b.Table.Rows[row] {
		b.Table.Rows[row][c].Spans = nil
	}
	b.Dirty = true
	b.CleanSource = ""
	s.syncTableActiveBounds(idx)
	s.markDirty()
}

func (s *Session) tableClearAll(blockID model.BlockID) {
	if s.readOnly {
		return
	}
	idx := s.blockIndexByID(blockID)
	if idx < 0 {
		return
	}
	b := &s.doc.Blocks[idx]
	if b.Table == nil || len(b.Table.Rows) == 0 {
		return
	}
	startRow := 1
	if b.Table.NoHeaderRow || len(b.Table.Rows) == 1 {
		startRow = 0
	}
	anyNonEmpty := false
	for r := startRow; r < len(b.Table.Rows); r++ {
		for c := range b.Table.Rows[r] {
			if b.Table.Rows[r][c].PlainText() != "" {
				anyNonEmpty = true
				break
			}
		}
	}
	if !anyNonEmpty {
		return
	}
	s.pushUndo()
	for r := startRow; r < len(b.Table.Rows); r++ {
		for c := range b.Table.Rows[r] {
			b.Table.Rows[r][c].Spans = nil
		}
	}
	b.Dirty = true
	b.CleanSource = ""
	s.syncTableActiveBounds(idx)
	s.markDirty()
}

func (s *Session) tableResetColWidths(blockID model.BlockID) {
	if s.readOnly {
		return
	}
	idx := s.blockIndexByID(blockID)
	if idx < 0 {
		return
	}
	b := &s.doc.Blocks[idx]
	if b.Table == nil || len(b.Table.Widths) == 0 {
		return
	}
	s.pushUndo()
	b.Table.Widths = nil
	b.Dirty = true
	b.CleanSource = ""
	s.markDirty()
}

func (s *Session) tableMoveCol(blockID model.BlockID, from, to int) {
	if s.readOnly {
		return
	}
	idx := s.blockIndexByID(blockID)
	if idx < 0 {
		return
	}
	b := &s.doc.Blocks[idx]
	if b.Table == nil || len(b.Table.Rows) == 0 {
		return
	}
	cols := len(b.Table.Rows[0])
	if from < 0 || from >= cols || to < 0 || to >= cols || from == to {
		return
	}
	s.pushUndo()
	for r := range b.Table.Rows {
		row := b.Table.Rows[r]
		if len(row) < cols {
			continue
		}
		moved := row[from]
		without := append(append([]model.TableCell(nil), row[:from]...), row[from+1:]...)
		next := make([]model.TableCell, 0, cols)
		next = append(next, without[:to]...)
		next = append(next, moved)
		next = append(next, without[to:]...)
		b.Table.Rows[r] = next
	}
	if len(b.Table.Aligns) > 0 {
		for len(b.Table.Aligns) < cols {
			b.Table.Aligns = append(b.Table.Aligns, model.ColAlignNone)
		}
		mv := b.Table.Aligns[from]
		wo := append(append([]model.ColAlign(nil), b.Table.Aligns[:from]...), b.Table.Aligns[from+1:]...)
		nx := make([]model.ColAlign, 0, cols)
		nx = append(nx, wo[:to]...)
		nx = append(nx, mv)
		nx = append(nx, wo[to:]...)
		b.Table.Aligns = nx
	}
	if len(b.Table.Widths) > 0 {
		for len(b.Table.Widths) < cols {
			b.Table.Widths = append(b.Table.Widths, 0)
		}
		mv := b.Table.Widths[from]
		wo := append(append([]float32(nil), b.Table.Widths[:from]...), b.Table.Widths[from+1:]...)
		nx := make([]float32, 0, cols)
		nx = append(nx, wo[:to]...)
		nx = append(nx, mv)
		nx = append(nx, wo[to:]...)
		b.Table.Widths = nx
	}
	s.tableActiveCol = to
	if s.tableMenuBlock == blockID && s.tableMenuKind == "col" {
		s.tableMenuIndex = to
	}
	b.Dirty = true
	b.CleanSource = ""
	s.markDirty()
}

func (s *Session) tableMoveRow(blockID model.BlockID, from, to int) {
	if s.readOnly {
		return
	}
	idx := s.blockIndexByID(blockID)
	if idx < 0 {
		return
	}
	b := &s.doc.Blocks[idx]
	if b.Table == nil {
		return
	}
	rows := len(b.Table.Rows)
	if from < 0 || from >= rows || to < 0 || to >= rows || from == to {
		return
	}
	s.pushUndo()
	moved := b.Table.Rows[from]
	without := append(append([][]model.TableCell(nil), b.Table.Rows[:from]...), b.Table.Rows[from+1:]...)
	next := make([][]model.TableCell, 0, rows)
	next = append(next, without[:to]...)
	next = append(next, moved)
	next = append(next, without[to:]...)
	b.Table.Rows = next
	s.tableActiveRow = to
	if s.tableMenuBlock == blockID && s.tableMenuKind == "row" {
		s.tableMenuIndex = to
	}
	b.Dirty = true
	b.CleanSource = ""
	s.markDirty()
}

func (s *Session) tableCopyMarkdown(svc appUi.Services, idx int) {
	if s.doc == nil || idx < 0 || idx >= len(s.doc.Blocks) {
		return
	}
	if s.doc.Blocks[idx].Kind != model.BlockTable || s.doc.Blocks[idx].Table == nil {
		return
	}
	cp := s.doc.Blocks[idx].Clone()
	cp.ID = model.NewBlockID()
	cp.Dirty = true
	cp.CleanSource = ""
	cp.Table.Widths = nil
	cp.Table.NoHeaderRow = false
	cp.Table.HeaderCol = false
	cp.Table.WasHTML = false
	for r := range cp.Table.Rows {
		for col := range cp.Table.Rows[r] {
			cp.Table.Rows[r][col].Align = model.ColAlignNone
			cp.Table.Rows[r][col].Tint = model.TableTintNone
		}
	}
	single := []model.Block{cp}
	if md := strings.TrimSuffix(s.serializeBlocks(single), "\n"); md != "" {
		s.writeRichClipboard(svc, md, &model.Doc{Blocks: single, TrailingLine: "\n"}, true)
	}
}

func tableMaxCols(tbl *model.TableData) int {
	if tbl == nil {
		return 0
	}
	maxCols := 0
	for _, row := range tbl.Rows {
		if len(row) > maxCols {
			maxCols = len(row)
		}
	}
	return maxCols
}

func (s *Session) tableCopyMenuSelection(svc appUi.Services, idx int, kind string, targetRow, targetCol int) bool {
	if s.doc == nil || idx < 0 || idx >= len(s.doc.Blocks) {
		return false
	}
	tbl := s.doc.Blocks[idx].Table
	if tbl == nil || len(tbl.Rows) == 0 {
		return false
	}
	switch kind {
	case "table":
		single := []model.Block{s.doc.Blocks[idx].Clone()}
		md := strings.TrimSuffix(s.serializeBlocks(single), "\n")
		if md == "" {
			return false
		}
		s.writeRichClipboard(svc, md, &model.Doc{Blocks: single, TrailingLine: "\n"}, true)
		return true
	case "row":
		if targetRow < 0 || targetRow >= len(tbl.Rows) || len(tbl.Rows[targetRow]) == 0 {
			return false
		}
		parts := make([]string, len(tbl.Rows[targetRow]))
		plainParts := make([]string, len(tbl.Rows[targetRow]))
		rowCopy := make([]model.TableCell, len(tbl.Rows[targetRow]))
		for cIdx, cell := range tbl.Rows[targetRow] {
			parts[cIdx] = sanitizeTableCellTSV(serializeInlineBlockMarkdown(cell.Spans, s.codec))
			plainParts[cIdx] = sanitizeTableCellTSV(cell.PlainText())
			rowCopy[cIdx] = model.TableCell{
				Spans: append([]model.Span(nil), cell.Spans...),
				Align: cell.Align,
				Tint:  cell.Tint,
			}
		}
		s.writeTableCellsClipboard(svc, strings.Join(plainParts, "\t"), strings.Join(parts, "\t"), [][]model.TableCell{rowCopy})
		return true
	case "col":
		maxCols := tableMaxCols(tbl)
		if maxCols == 0 || targetCol < 0 || targetCol >= maxCols {
			return false
		}
		parts := make([]string, 0, len(tbl.Rows))
		plainParts := make([]string, 0, len(tbl.Rows))
		rows := make([][]model.TableCell, 0, len(tbl.Rows))
		for _, row := range tbl.Rows {
			if targetCol < len(row) {
				cell := row[targetCol]
				parts = append(parts, sanitizeTableCellTSV(serializeInlineBlockMarkdown(cell.Spans, s.codec)))
				plainParts = append(plainParts, sanitizeTableCellTSV(cell.PlainText()))
				rows = append(rows, []model.TableCell{{
					Spans: append([]model.Span(nil), cell.Spans...),
					Align: cell.Align,
					Tint:  cell.Tint,
				}})
			} else {
				parts = append(parts, "")
				plainParts = append(plainParts, "")
				rows = append(rows, []model.TableCell{{}})
			}
		}
		s.writeTableCellsClipboard(svc, strings.Join(plainParts, "\n"), strings.Join(parts, "\n"), rows)
		return true
	}
	return false
}

func (s *Session) tableCutMenuSelection(svc appUi.Services, idx int, kind string, targetRow, targetCol int) bool {
	if !s.tableCopyMenuSelection(svc, idx, kind, targetRow, targetCol) {
		return false
	}
	if s.readOnly {
		return true
	}
	b := &s.doc.Blocks[idx]
	tbl := b.Table
	id := b.ID
	switch kind {
	case "table":
		s.deleteBlock(idx)
		return true
	case "row":
		if targetRow < 0 || targetRow >= len(tbl.Rows) {
			return false
		}
		if len(tbl.Rows) > 1 {
			s.tableDeleteRow(id, targetRow)
		} else {
			s.tableClearRow(id, targetRow)
		}
		return true
	case "col":
		maxCols := tableMaxCols(tbl)
		if maxCols == 0 || targetCol < 0 || targetCol >= maxCols {
			return false
		}
		if maxCols > 1 {
			s.tableDeleteCol(id, targetCol)
			return true
		}
		anyNonEmpty := false
		for r := range tbl.Rows {
			if targetCol < len(tbl.Rows[r]) && tbl.Rows[r][targetCol].PlainText() != "" {
				anyNonEmpty = true
				break
			}
		}
		if anyNonEmpty {
			s.pushUndo()
			for r := range tbl.Rows {
				if targetCol < len(tbl.Rows[r]) {
					tbl.Rows[r][targetCol].Spans = nil
				}
			}
			b.Dirty = true
			b.CleanSource = ""
			s.syncTableActiveBounds(idx)
			s.markDirty()
		}
		return true
	}
	return false
}

func (s *Session) tablePasteMenuSelection(svc appUi.Services, idx int, kind string, targetRow, targetCol int) bool {
	if s.readOnly || s.doc == nil || idx < 0 || idx >= len(s.doc.Blocks) {
		return false
	}
	b := &s.doc.Blocks[idx]
	tbl := b.Table
	if tbl == nil || len(tbl.Rows) == 0 {
		return false
	}
	rows := len(tbl.Rows)
	cols := max(tableMaxCols(tbl), 1)
	s.focusedBlock = idx
	s.tableActiveBlock = b.ID
	switch kind {
	case "row":
		s.tableActiveRow = clampInt(targetRow, 0, rows-1)
		s.tableActiveCol = 0
	case "col":
		s.tableActiveRow = 0
		s.tableActiveCol = clampInt(targetCol, 0, cols-1)
	case "table":
		s.tableActiveRow = 0
		s.tableActiveCol = 0
	default:
		s.tableActiveRow = clampInt(s.tableActiveRow, 0, rows-1)
		s.tableActiveCol = clampInt(s.tableActiveCol, 0, cols-1)
	}
	off := tableCellStartOffset(tbl, s.tableActiveRow, s.tableActiveCol)
	s.selAnchor = Position{Block: idx, Offset: off}
	s.selHead = s.selAnchor
	return s.PasteFromClipboard(svc, svc.ReadClipboard(), false)
}

// --- Cell Fill & Selection Ring Painting ---

func (s *Session) resolveTableCellFill(
	blockID model.BlockID,
	tbl *model.TableData,
	rIdx, cIdx int,
	pal theme.Palette,
	tblCols theme.TableColors,
	isCellFocused, cellSelected bool,
) style.Color {
	bg := pal.Paper
	if tbl.IsHeaderCell(rIdx, cIdx) {
		bg = tblCols.HeaderBG
	}
	if tint := tbl.CellTint(rIdx, cIdx); tint != model.TableTintNone {
		if tc, ok := tblCols.CellTint(string(tint)); ok {
			bg = tc
		}
	}
	if s.isTableWholeSelected(blockID) || s.isTableColSelected(blockID, cIdx) || s.isTableRowSelected(blockID, rIdx) {
		bg = tblCols.SelectedTint
	}
	_ = isCellFocused
	if cellSelected {
		bg = pal.SelectionBG.Alpha(0.42).Over(bg)
	}
	return bg
}

func (s *Session) paintTableSelectionFrames(
	p *ui.Painter,
	gr ui.Rect,
	id model.BlockID,
	tbl *model.TableData,
	colWidths []float32,
	pal theme.Palette,
	tblCols theme.TableColors,
) {
	if s.tableMenuBlock != id || gr.W <= 0 || gr.H <= 0 {
		return
	}
	ruleW := appUi.TableGridRuleWidth
	strokeW := s.scale(theme.TableSelectBorderWidth)
	switch s.tableMenuKind {
	case "table":
		spread := s.scale(theme.TableOuterHaloSpread)
		halo := ui.Rect{X: gr.X - spread, Y: gr.Y - spread, W: gr.W + 2*spread, H: gr.H + 2*spread}
		p.Border(halo, tblCols.OuterSelectRing, spread, theme.RadiusSM+spread)
		p.Border(gr, pal.Accent, strokeW, theme.RadiusSM)
	case "col":
		col := s.tableMenuIndex
		if col < 0 || col >= len(colWidths) {
			return
		}
		var xOff float32
		for c := 0; c < col; c++ {
			xOff += ruleW + colWidths[c]
		}
		colRect := ui.Rect{
			X: gr.X + xOff,
			Y: gr.Y,
			W: colWidths[col] + 2*ruleW,
			H: gr.H,
		}
		p.Border(colRect, pal.Accent, strokeW, theme.RadiusXS)
	case "row":
		row := s.tableMenuIndex
		if row < 0 || row >= len(tbl.Rows) {
			return
		}
		cellR, ok := s.tableCellRect(id, row, 0)
		if !ok || cellR.H <= 0 {
			return
		}
		rowRect := ui.Rect{
			X: gr.X,
			Y: cellR.Y - ruleW,
			W: gr.W,
			H: cellR.H + 2*ruleW,
		}
		p.Border(rowRect, pal.Accent, strokeW, theme.RadiusXS)
	}
}

// --- Notion-Style Edge Pill Handles, Seam Splitters & Intersection '+' Pins ---

func drawPillSixDots(p *ui.Painter, r ui.Rect, horizontal bool, dotR, stepA, stepB float32, col style.Color) {
	cx := r.X + r.W*0.5
	cy := r.Y + r.H*0.5
	d := dotR * 2
	if horizontal {
		for _, ox := range []float32{-stepA, 0, stepA} {
			for _, oy := range []float32{-stepB * 0.5, stepB * 0.5} {
				p.Fill(ui.Rect{X: cx + ox - dotR, Y: cy + oy - dotR, W: d, H: d}, col, dotR)
			}
		}
		return
	}
	for _, oy := range []float32{-stepA, 0, stepA} {
		for _, ox := range []float32{-stepB * 0.5, stepB * 0.5} {
			p.Fill(ui.Rect{X: cx + ox - dotR, Y: cy + oy - dotR, W: d, H: d}, col, dotR)
		}
	}
}

func (s *Session) renderTableBorderChrome(
	idx int,
	id model.BlockID,
	tbl *model.TableData,
	colWidths []float32,
	availGrid float32,
	needHScroll bool,
	isFocused bool,
) {
	_ = isFocused
	if s.isTableExtendingBlock(id) {
		return
	}
	pal := theme.Ocean()
	tblCols := pal.Table()
	rows := len(tbl.Rows)
	cols := len(colWidths)
	if rows == 0 || cols == 0 {
		return
	}

	_, _, tMinRowH, tMinColW, tMaxColW, _, _ := s.tableMetrics()
	ruleW := appUi.TableGridRuleWidth
	scrollX := float32(0)
	if needHScroll {
		scrollX = s.tableHScroll(id).X()
	}

	var totalGridW float32 = ruleW
	colLefts := make([]float32, cols)
	for ci, cw := range colWidths {
		colLefts[ci] = totalGridW
		totalGridW += cw + ruleW
	}
	visW := min(totalGridW, availGrid)
	if !needHScroll {
		visW = totalGridW
	}

	// Compute row vertical offsets & heights relative to gridRow top using recorded cell rects.
	firstCell, hasFirst := s.tableCellRect(id, 0, 0)
	gridWinTop := firstCell.Y - ruleW
	gridWinLeft := firstCell.X - ruleW + scrollX
	if needHScroll {
		gridWinLeft = firstCell.X - colLefts[0] + scrollX
	}

	rowTops := make([]float32, rows)
	rowHeights := make([]float32, rows)
	var curY float32 = ruleW
	for ri := 0; ri < rows; ri++ {
		if hasFirst {
			if cr, ok := s.tableCellRect(id, ri, 0); ok && cr.H > 0 {
				rowTops[ri] = cr.Y - gridWinTop
				rowHeights[ri] = cr.H
				curY = rowTops[ri] + cr.H + ruleW
				continue
			}
		}
		rowTops[ri] = curY
		rowHeights[ri] = tMinRowH
		curY += tMinRowH + ruleW
	}
	gridH := curY
	if geom, ok := s.tableGridGeoms[id]; ok && geom.h > 0 {
		gridH = geom.h
	}

	// Pointer hit-testing in window space (expanded by TableHandleHoverBand so moving onto edge pills never flickers).
	hoverBand := s.scale(theme.TableHandleHoverBand)
	hoverCol, hoverRow := -1, -1
	ptrWin, hasPtr := s.windowPointerStatus()
	if hasPtr && hasFirst {
		relX := ptrWin.X - gridWinLeft
		relY := ptrWin.Y - gridWinTop
		inHoverBox := relX >= -hoverBand*1.6 && relX <= visW+hoverBand &&
			relY >= -hoverBand*1.4 && relY <= gridH+hoverBand
		if inHoverBox {
			docX := relX + scrollX
			for ci := 0; ci < cols; ci++ {
				if docX >= colLefts[ci]-ruleW && docX <= colLefts[ci]+colWidths[ci]+ruleW {
					hoverCol = ci
					break
				}
			}
			for ri := 0; ri < rows; ri++ {
				if relY >= rowTops[ri]-ruleW && relY <= rowTops[ri]+rowHeights[ri]+ruleW {
					hoverRow = ri
					break
				}
			}
		}
	}

	colW := s.scale(theme.TableColHandleW)
	colH := s.scale(theme.TableColHandleH)
	rowW := s.scale(theme.TableRowHandleW)
	rowH := s.scale(theme.TableRowHandleH)
	dotR := s.scale(theme.TableGripDotRadius)
	stepA := s.scale(theme.TableGripDotStepX)
	stepB := s.scale(theme.TableGripDotStepY)

	glassShell := theme.GlassShellEnabled()
	// Minimal-mode whole-table handle at top-left corner (when left gutter block-grip is absent).
	if s.minimal {
		wholeID := fmt.Sprintf("table-whole-handle-%d", id)
		wholeSel := s.isTableWholeSelected(id)
		wb := ui.ButtonBase().Key(wholeID).Style(style.Position(style.Absolute), style.Left(-rowW*0.5), style.Top(-colH*0.5), style.Width(rowW+s.scale(theme.Space2)), style.Height(colH+s.scale(theme.Space2)), style.Radius(theme.RadiusXS), style.Cursor(style.CursorPointer)).KeepFocus().
			Label(theme.Tr("整表操作", "Table options"))
		wBg := tblCols.HandleBG
		wBd := tblCols.HandleBorder
		wFg := tblCols.HandleFG
		if wholeSel {
			wBg, wBd, wFg = tblCols.HandleActiveBG, pal.Accent, tblCols.HandleActiveFG
		}
		if glassShell {
			appUi.GlassControlSurface(wb, false, false, wholeSel)
			if wholeSel {
				wb.Style(style.BorderWidth(0.5), style.BorderColor(pal.Accent))
			}
		} else {
			appUi.AnimateSurfaceColors(wb, wBg, wBd, true)
			if !wholeSel {
				wb.Style(style.Hover(style.Background(tblCols.HandleHoverBG), style.BorderColor(pal.Accent)))
			}
		}
		wb.DrawOver(func(p *ui.Painter, r ui.Rect) {
			drawPillSixDots(p, r, true, dotR*0.9, stepA*0.8, stepB*0.8, wFg)
		})
		s.recordOverlayBtn(wholeID, wb)
		wb.OnClick(func() {
			s.toggleTableWholeMenu(idx, id)
			appUi.Invalidate()
		})
	}

	// 1. Column top-border centered pill handles (click -> column menu, drag -> reorder columns).
	for ci := 0; ci < cols; ci++ {
		cIdx := ci
		centerX := colLefts[cIdx] + colWidths[cIdx]*0.5 - scrollX
		if needHScroll && (centerX < colW*0.45 || centerX > visW-colW*0.45) {
			continue
		}
		selected := s.isTableColSelected(id, cIdx)
		draggingThis := s.tableDragBlock == id && s.tableDragKind == "col" && s.tableDragIndex == cIdx
		btnID := fmt.Sprintf("table-col-handle-%d-%d", id, cIdx)
		showColPill := selected || draggingThis || cIdx == hoverCol || s.isOverlayBtnHovered(btnID)
		if !showColPill || s.tableResizeBlock == id {
			continue
		}

		colName := strings.TrimSpace(tbl.Rows[0][cIdx].PlainText())
		if colName == "" {
			colName = fmt.Sprintf("#%d", cIdx+1)
		}
		cur := style.CursorPointer
		if draggingThis {
			cur = style.CursorGrabbing
		}
		btn := ui.ButtonBase().Key(btnID).Style(style.Position(style.Absolute), style.Left(centerX-colW*0.5), style.Top(-colH*0.5), style.Width(colW), style.Height(colH), style.Radius(theme.RadiusXS), style.Cursor(cur)).KeepFocus().
			Label(fmt.Sprintf(theme.Tr("选中列 %s", "Select column %s"), colName))

		bg, bd, fg := tblCols.HandleBG, tblCols.HandleBorder, tblCols.HandleFG
		if selected || draggingThis {
			bg, bd, fg = tblCols.HandleActiveBG, pal.Accent, tblCols.HandleActiveFG
		}
		if glassShell {
			appUi.GlassControlSurface(btn, false, false, selected || draggingThis)
			if selected || draggingThis {
				btn.Style(style.BorderWidth(0.5), style.BorderColor(pal.Accent))
			}
		} else {
			appUi.AnimateSurfaceColors(btn, bg, bd, true)
			if !selected && !draggingThis {
				btn.Style(style.Hover(style.Background(tblCols.HandleHoverBG), style.BorderColor(pal.Accent)))
			}
		}
		appUi.Elevate(btn, theme.ElevationRaised)
		btn.DrawOver(func(p *ui.Painter, r ui.Rect) {
			drawPillSixDots(p, r, true, dotR, stepA, stepB, fg)
		})
		s.recordOverlayBtn(btnID, btn)

		btn.OnPointer(appUi.HoldPointer(func(ev ui.PointerEvent) {
			b := btn.Bounds()
			wx, wy := b.X+ev.X, b.Y+ev.Y
			s.lastPointerWin = ui.Point{X: wx, Y: wy}
			s.lastPointerInside = true
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 {
					return
				}
				s.tableDragBlock = id
				s.tableDragKind = "col"
				s.tableDragIndex = cIdx
				s.tableDragTarget = cIdx
				s.tableDragStartPt = ui.Point{X: wx, Y: wy}
				s.tableDragActive = false
				s.tableDragMoved = false
			case ui.PointerMove:
				if s.tableDragBlock != id || s.tableDragKind != "col" {
					return
				}
				if !s.tableDragActive && math.Abs(float64(wx-s.tableDragStartPt.X)) >= blockDragThreshold {
					s.tableDragActive = true
					s.tableMenuBlock = 0
					s.tableMenuKind = ""
					s.repaintEditorRoot()
				}
				if s.tableDragActive && hasFirst {
					docX := (wx - gridWinLeft) + scrollX
					nextTarget := s.tableDragTarget
					for targetC := 0; targetC < cols; targetC++ {
						mid := colLefts[targetC] + colWidths[targetC]*0.5
						half := colWidths[targetC] * 0.5
						if docX >= mid-half && docX <= mid+half {
							nextTarget = targetC
							break
						}
					}
					if docX < colLefts[0] {
						nextTarget = 0
					} else if cols > 0 && docX > colLefts[cols-1]+colWidths[cols-1] {
						nextTarget = cols - 1
					}
					if nextTarget != s.tableDragTarget {
						s.tableDragTarget = nextTarget
						s.repaintEditorRoot()
					}
				}
			case ui.PointerRelease, ui.PointerCancel:
				if s.tableDragBlock == id && s.tableDragKind == "col" {
					wasActive := s.tableDragActive
					fromIdx := s.tableDragIndex
					toIdx := s.tableDragTarget
					s.tableDragBlock = 0
					s.tableDragKind = ""
					s.tableDragActive = false
					if ev.Kind == ui.PointerRelease && wasActive && toIdx >= 0 && toIdx < cols && toIdx != fromIdx {
						s.tableMoveCol(id, fromIdx, toIdx)
						s.tableDragMoved = true
					}
					appUi.Invalidate()
				}
			}
		}))
		btn.OnClick(func() {
			if s.tableDragMoved {
				s.tableDragMoved = false
				return
			}
			s.toggleTableColMenu(idx, id, cIdx)
			appUi.Invalidate()
		})
	}

	// 2. Row left-border centered pill handles (click -> row menu, drag -> reorder rows).
	for ri := 0; ri < rows; ri++ {
		rIdx := ri
		centerY := rowTops[rIdx] + rowHeights[rIdx]*0.5
		selected := s.isTableRowSelected(id, rIdx)
		draggingThis := s.tableDragBlock == id && s.tableDragKind == "row" && s.tableDragIndex == rIdx
		btnID := fmt.Sprintf("table-row-handle-%d-%d", id, rIdx)
		showRowPill := selected || draggingThis || rIdx == hoverRow || s.isOverlayBtnHovered(btnID)
		if !showRowPill || s.tableResizeBlock == id {
			continue
		}

		cur := style.CursorPointer
		if draggingThis {
			cur = style.CursorGrabbing
		}
		btn := ui.ButtonBase().Key(btnID).Style(style.Position(style.Absolute), style.Left(-rowW*0.5), style.Top(centerY-rowH*0.5), style.Width(rowW), style.Height(rowH), style.Radius(theme.RadiusXS), style.Cursor(cur)).KeepFocus().
			Label(fmt.Sprintf(theme.Tr("选中第 %d 行", "Select row %d"), rIdx+1))

		bg, bd, fg := tblCols.HandleBG, tblCols.HandleBorder, tblCols.HandleFG
		if selected || draggingThis {
			bg, bd, fg = tblCols.HandleActiveBG, pal.Accent, tblCols.HandleActiveFG
		}
		if glassShell {
			appUi.GlassControlSurface(btn, false, false, selected || draggingThis)
			if selected || draggingThis {
				btn.Style(style.BorderWidth(0.5), style.BorderColor(pal.Accent))
			}
		} else {
			appUi.AnimateSurfaceColors(btn, bg, bd, true)
			if !selected && !draggingThis {
				btn.Style(style.Hover(style.Background(tblCols.HandleHoverBG), style.BorderColor(pal.Accent)))
			}
		}
		appUi.Elevate(btn, theme.ElevationRaised)
		btn.DrawOver(func(p *ui.Painter, r ui.Rect) {
			drawPillSixDots(p, r, false, dotR, stepA, stepB, fg)
		})
		s.recordOverlayBtn(btnID, btn)

		btn.OnPointer(appUi.HoldPointer(func(ev ui.PointerEvent) {
			b := btn.Bounds()
			wx, wy := b.X+ev.X, b.Y+ev.Y
			s.lastPointerWin = ui.Point{X: wx, Y: wy}
			s.lastPointerInside = true
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 {
					return
				}
				s.tableDragBlock = id
				s.tableDragKind = "row"
				s.tableDragIndex = rIdx
				s.tableDragTarget = rIdx
				s.tableDragStartPt = ui.Point{X: wx, Y: wy}
				s.tableDragActive = false
				s.tableDragMoved = false
			case ui.PointerMove:
				if s.tableDragBlock != id || s.tableDragKind != "row" {
					return
				}
				if !s.tableDragActive && math.Abs(float64(wy-s.tableDragStartPt.Y)) >= blockDragThreshold {
					s.tableDragActive = true
					s.tableMenuBlock = 0
					s.tableMenuKind = ""
					s.repaintEditorRoot()
				}
				if s.tableDragActive && hasFirst {
					relY := wy - gridWinTop
					minTarget := 1
					if tbl.NoHeaderRow || s.tableDragIndex == 0 {
						minTarget = 0
					}
					nextTarget := s.tableDragTarget
					for targetR := minTarget; targetR < rows; targetR++ {
						mid := rowTops[targetR] + rowHeights[targetR]*0.5
						half := rowHeights[targetR] * 0.5
						if relY >= mid-half && relY <= mid+half {
							nextTarget = targetR
							break
						}
					}
					if minTarget < rows && relY < rowTops[minTarget] {
						nextTarget = minTarget
					} else if rows > 0 && relY > rowTops[rows-1]+rowHeights[rows-1] {
						nextTarget = rows - 1
					}
					if nextTarget != s.tableDragTarget {
						s.tableDragTarget = nextTarget
						s.repaintEditorRoot()
					}
				}
			case ui.PointerRelease, ui.PointerCancel:
				if s.tableDragBlock == id && s.tableDragKind == "row" {
					wasActive := s.tableDragActive
					fromIdx := s.tableDragIndex
					toIdx := s.tableDragTarget
					s.tableDragBlock = 0
					s.tableDragKind = ""
					s.tableDragActive = false
					if ev.Kind == ui.PointerRelease && wasActive && toIdx >= 0 && toIdx < rows && toIdx != fromIdx {
						s.tableMoveRow(id, fromIdx, toIdx)
						s.tableDragMoved = true
					}
					appUi.Invalidate()
				}
			}
		}))
		btn.OnClick(func() {
			if s.tableDragMoved {
				s.tableDragMoved = false
				return
			}
			s.toggleTableRowMenu(idx, id, rIdx)
			appUi.Invalidate()
		})
	}

	// 3. Vertical column border seams: drag to resize width, double-click to auto-fit.
	splitHitW := s.scale(theme.TableSplitHitSize)
	lineW := s.scale(theme.ResizeLineWidth)
	z := s.zoom()

	for ci := 0; ci < cols-1; ci++ {
		cIdx := ci
		seamX := colLefts[cIdx] + colWidths[cIdx] + ruleW*0.5 - scrollX
		if seamX < 2 || seamX > visW-2 {
			continue
		}
		seamID := fmt.Sprintf("table-col-seam-%d-%d", id, cIdx)
		seam := ui.Box().Key(seamID).Style(style.Position(style.Absolute), style.Left(seamX-splitHitW*0.5), style.Top(0), style.Height(gridH), style.Width(splitHitW), style.Cursor(style.CursorResizeColumn))
		seamHovered := s.pointerInElement(seam)
		seam.OnHover(func(in bool) {
			seamHovered = in
			seam.Repaint()
		})
		seam.DrawOver(func(p *ui.Painter, r ui.Rect) {
			resizingNow := s.tableResizeBlock == id && s.tableResizeCol == cIdx
			if (seamHovered && s.tableMenuBlock != id) || resizingNow {
				lx := r.X + r.W*0.5 - lineW*0.5
				p.Fill(ui.Rect{X: lx, Y: r.Y, W: lineW, H: r.H}, pal.Accent, lineW*0.5)
			}
		})

		seam.OnPointer(appUi.HoldPointer(func(ev ui.PointerEvent) {
			b := seam.Bounds()
			wx, wy := b.X+ev.X, b.Y+ev.Y
			s.lastPointerWin = ui.Point{X: wx, Y: wy}
			s.lastPointerInside = true
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 {
					return
				}
				if ev.Clicks >= 2 {
					if cIdx < len(tbl.Widths) && tbl.Widths[cIdx] > 0 {
						s.pushUndo()
						tbl.Widths[cIdx] = 0
						hasAny := false
						for _, w := range tbl.Widths {
							if w > 0 {
								hasAny = true
								break
							}
						}
						if !hasAny {
							tbl.Widths = nil
						}
						s.doc.Blocks[idx].Dirty = true
						s.doc.Blocks[idx].CleanSource = ""
						s.markDirty()
						appUi.Invalidate()
					}
					return
				}
				s.tableResizeBlock = id
				s.tableResizeCol = cIdx
				baseUnscaled := colWidths[cIdx] / max(z, 0.1)
				s.tableResizeStartW = baseUnscaled
				s.tableResizeStartX = wx
				s.tableResizeCurW = baseUnscaled
				s.tableMenuBlock = 0
				s.tableMenuKind = ""
				s.repaintEditorRoot()
			case ui.PointerMove:
				if s.tableResizeBlock != id || s.tableResizeCol != cIdx {
					return
				}
				dx := wx - s.tableResizeStartX
				minUnscaled := tMinColW / max(z, 0.1)
				maxUnscaled := max(tMaxColW*1.6, 560) / max(z, 0.1)
				nextW := clampFloat32(s.tableResizeStartW+dx/max(z, 0.1), minUnscaled, maxUnscaled)
				if nextW != s.tableResizeCurW {
					s.tableResizeCurW = nextW
					s.repaintEditorRoot()
				}
			case ui.PointerRelease, ui.PointerCancel:
				if s.tableResizeBlock == id && s.tableResizeCol == cIdx {
					rc := s.tableResizeCol
					finalW := float32(math.Round(float64(s.tableResizeCurW)))
					startW := s.tableResizeStartW
					s.tableResizeBlock = 0
					if ev.Kind == ui.PointerRelease && rc >= 0 && rc < cols && math.Abs(float64(finalW-startW)) >= 1 {
						s.pushUndo()
						if len(tbl.Widths) < cols {
							ws := make([]float32, cols)
							for i := 0; i < cols; i++ {
								if i < len(tbl.Widths) && tbl.Widths[i] > 0 {
									ws[i] = tbl.Widths[i]
								} else {
									ws[i] = float32(math.Round(float64(colWidths[i] / max(z, 0.1))))
								}
							}
							tbl.Widths = ws
						}
						tbl.Widths[rc] = finalW
						s.doc.Blocks[idx].Dirty = true
						s.doc.Blocks[idx].CleanSource = ""
						s.markDirty()
					}
					appUi.Invalidate()
				}
			}
		}))
	}
}

func (s *Session) paintTableLiveDragPreview(p *ui.Painter, gr ui.Rect, id model.BlockID, tbl *model.TableData, colWidths []float32, pal theme.Palette) {
	if tbl == nil || len(tbl.Rows) == 0 || gr.W <= 0 || gr.H <= 0 {
		return
	}
	ruleW := appUi.TableGridRuleWidth
	cols := len(colWidths)
	colLefts := make([]float32, cols)
	var cx float32 = ruleW
	for i, cw := range colWidths {
		colLefts[i] = cx
		cx += cw + ruleW
	}
	z := s.zoom()

	// 1. Live column width resize preview line + px badge.
	if s.tableResizeBlock == id && s.tableResizeCol >= 0 && s.tableResizeCol < cols {
		rc := s.tableResizeCol
		previewW := s.tableResizeCurW * max(z, 0.1)
		lineX := gr.X + colLefts[rc] + previewW
		lineW := s.scale(theme.ResizeLineWidth)
		p.Fill(ui.Rect{X: lineX - lineW*0.5, Y: gr.Y, W: lineW, H: gr.H}, pal.Accent, lineW*0.5)
		badgeText := fmt.Sprintf("%dpx", int(math.Round(float64(s.tableResizeCurW))))
		st := style.Of(style.FontSize(appUi.MenuPx(theme.FontMeta)), style.FontWeight(style.Weight(theme.WeightMono)))
		if cdFont := resolvedCodeFont(); cdFont != "" {
			st = style.Of(st, style.Font(cdFont))
		}
		lay := p.ShapeText(badgeText, st, 0)
		padX := appUi.MenuPx(theme.Space6)
		bh := appUi.MenuPx(theme.TableResizeBadgeH)
		bw := padX * 2
		if lay != nil {
			bw += lay.Width
		}
		bx := min(lineX+appUi.MenuPx(theme.Space6), max(gr.X+gr.W-bw-4, gr.X+4))
		by := gr.Y + appUi.MenuPx(theme.Space8)
		br := ui.Rect{X: bx, Y: by, W: bw, H: bh}
		p.Fill(br, pal.Menu, appUi.MenuPx(theme.RadiusSM))
		p.Border(br, pal.Accent, 1, appUi.MenuPx(theme.RadiusSM))
		if lay != nil {
			p.Text(lay, bx+padX, by+(bh-lay.Height)*0.5, pal.Text)
		}
	}

	// 2. Live column/row reorder preview highlight + insertion bar.
	if s.tableDragBlock == id && s.tableDragActive {
		switch s.tableDragKind {
		case "col":
			if s.tableDragIndex >= 0 && s.tableDragIndex < cols {
				srcX := gr.X + colLefts[s.tableDragIndex]
				p.Fill(ui.Rect{X: srcX, Y: gr.Y, W: colWidths[s.tableDragIndex], H: gr.H}, pal.Accent.Alpha(0.10), 0)
			}
			if s.tableDragTarget >= 0 && s.tableDragTarget < cols && s.tableDragTarget != s.tableDragIndex {
				var lineX float32
				if s.tableDragTarget < s.tableDragIndex {
					lineX = gr.X + colLefts[s.tableDragTarget]
				} else {
					lineX = gr.X + colLefts[s.tableDragTarget] + colWidths[s.tableDragTarget]
				}
				p.Fill(ui.Rect{X: lineX - 1.5, Y: gr.Y, W: 3, H: gr.H}, pal.Accent, 1.5)
			}
		case "row":
			rows := len(tbl.Rows)
			if s.tableDragIndex >= 0 && s.tableDragIndex < rows {
				if cr, ok := s.tableCellRect(id, s.tableDragIndex, 0); ok && cr.H > 0 {
					p.Fill(ui.Rect{X: gr.X, Y: cr.Y, W: gr.W, H: cr.H}, pal.Accent.Alpha(0.10), 0)
				}
			}
			if s.tableDragTarget >= 0 && s.tableDragTarget < rows && s.tableDragTarget != s.tableDragIndex {
				if tr, ok := s.tableCellRect(id, s.tableDragTarget, 0); ok && tr.H > 0 {
					lineY := tr.Y
					if s.tableDragTarget > s.tableDragIndex {
						lineY = tr.Y + tr.H
					}
					p.Fill(ui.Rect{X: gr.X, Y: lineY - 1.5, W: gr.W, H: 3}, pal.Accent, 1.5)
				}
			}
		}
	}

	// 3. Live table extend (add/remove rows or cols) preview overlay.
	if ext := s.tableExtend; ext != nil && ext.blockID == id && ext.active && !ext.canceled {
		diff := ext.curCount - ext.baseCount()
		if diff == 0 {
			return
		}
		if ext.axis == tableExtendRow {
			if diff > 0 {
				addH := float32(diff) * ext.addStep
				pr := ui.Rect{X: gr.X, Y: gr.Y + gr.H, W: gr.W, H: addH}
				p.Fill(pr, pal.Accent.Alpha(0.09), theme.RadiusXS)
				p.Border(pr, pal.Accent.Alpha(0.7), 1.5, theme.RadiusXS)
				for i := 1; i < diff; i++ {
					ly := gr.Y + gr.H + float32(i)*ext.addStep
					p.Fill(ui.Rect{X: gr.X, Y: ly, W: gr.W, H: 1}, pal.Accent.Alpha(0.35), 0)
				}
			} else {
				var rmH float32
				for r := max(ext.curCount, 1); r < ext.baseRows && r < len(ext.removeSteps); r++ {
					rmH += ext.removeSteps[r]
				}
				rmH = min(rmH, gr.H)
				if rmH > 0 {
					pr := ui.Rect{X: gr.X, Y: gr.Y + gr.H - rmH, W: gr.W, H: rmH}
					p.Fill(pr, pal.Danger.Alpha(0.14), theme.RadiusXS)
					p.Border(pr, pal.Danger.Alpha(0.7), 1.5, theme.RadiusXS)
				}
			}
		} else {
			if diff > 0 {
				addW := float32(diff) * ext.addStep
				pr := ui.Rect{X: gr.X + gr.W, Y: gr.Y, W: addW, H: gr.H}
				p.Fill(pr, pal.Accent.Alpha(0.09), theme.RadiusXS)
				p.Border(pr, pal.Accent.Alpha(0.7), 1.5, theme.RadiusXS)
				for i := 1; i < diff; i++ {
					lx := gr.X + gr.W + float32(i)*ext.addStep
					p.Fill(ui.Rect{X: lx, Y: gr.Y, W: 1, H: gr.H}, pal.Accent.Alpha(0.35), 0)
				}
			} else {
				var rmW float32
				for c := max(ext.curCount, 1); c < ext.baseCols && c < len(ext.removeSteps); c++ {
					rmW += ext.removeSteps[c]
				}
				rmW = min(rmW, gr.W)
				if rmW > 0 {
					pr := ui.Rect{X: gr.X + gr.W - rmW, Y: gr.Y, W: rmW, H: gr.H}
					p.Fill(pr, pal.Danger.Alpha(0.14), theme.RadiusXS)
					p.Border(pr, pal.Danger.Alpha(0.7), 1.5, theme.RadiusXS)
				}
			}
		}
	}
}

func (s *Session) isOverlayBtnHovered(btnID string) bool {
	r, ok := s.overlayBtnBounds(btnID)
	if !ok || r.W <= 0 || r.H <= 0 {
		return false
	}
	pt, has := s.windowPointerStatus()
	if !has {
		return false
	}
	pad := s.scale(theme.Space4)
	return pt.X >= r.X-pad && pt.X <= r.X+r.W+pad && pt.Y >= r.Y-pad && pt.Y <= r.Y+r.H+pad
}

// --- Notion-Style Table Border Context Menu Overlay ---

func (s *Session) renderTableBorderMenuOverlay() {
	c := ui.Current()
	if s.tableMenuBlock == 0 || s.tableMenuKind == "" {
		return
	}
	idx := s.blockIndexByID(s.tableMenuBlock)
	if idx < 0 {
		s.tableMenuBlock = 0
		s.tableMenuKind = ""
		return
	}
	b := &s.doc.Blocks[idx]
	if b.Table == nil || len(b.Table.Rows) == 0 || len(b.Table.Rows[0]) == 0 {
		s.tableMenuBlock = 0
		s.tableMenuKind = ""
		return
	}

	pal := theme.Ocean()
	tblCols := pal.Table()
	id := b.ID
	tbl := b.Table
	rows := len(tbl.Rows)
	cols := len(tbl.Rows[0])
	kind := s.tableMenuKind

	targetRow := clampInt(s.tableActiveRow, 0, rows-1)
	targetCol := clampInt(s.tableActiveCol, 0, cols-1)
	if kind == "row" {
		targetRow = clampInt(s.tableMenuIndex, 0, rows-1)
	} else if kind == "col" {
		targetCol = clampInt(s.tableMenuIndex, 0, cols-1)
	}

	vp, winW, winH := s.overlayViewport()
	var trigger ui.Rect
	var hasTrig bool
	alignKind := appUi.AlignLeft
	switch kind {
	case "col":
		trigger, hasTrig = s.overlayBtnBounds(fmt.Sprintf("table-col-handle-%d-%d", id, targetCol))
		if !hasTrig {
			if cr, ok := s.tableCellRect(id, 0, targetCol); ok && cr.W > 0 {
				trigger, hasTrig = ui.Rect{X: cr.X, Y: cr.Y, W: cr.W, H: theme.HeightMicro}, true
			}
		}
		alignKind = appUi.AlignCenter
	case "row":
		trigger, hasTrig = s.overlayBtnBounds(fmt.Sprintf("table-row-handle-%d-%d", id, targetRow))
		if !hasTrig {
			if cr, ok := s.tableCellRect(id, targetRow, 0); ok && cr.H > 0 {
				trigger, hasTrig = ui.Rect{X: cr.X, Y: cr.Y, W: theme.HeightMicro, H: cr.H}, true
			}
		}
	case "table":
		trigger, hasTrig = s.overlayBtnBounds(fmt.Sprintf("block-grip-%d", id))
		if !hasTrig {
			trigger, hasTrig = s.overlayBtnBounds(fmt.Sprintf("table-whole-handle-%d", id))
		}
	default:
		trigger, hasTrig = s.overlayBtnBounds(fmt.Sprintf("table-more-%d", id))
		alignKind = appUi.AlignRight
	}
	if !hasTrig {
		if br, ok := s.blockRect(id); ok && br.W > 0 {
			trigger = ui.Rect{X: br.X + s.leftContentGutter(), Y: max(br.Y, vp.Y), W: theme.HeightCompact, H: theme.HeightCompact}
		} else {
			trigger = ui.Rect{X: vp.X + 160, Y: vp.Y + 120, W: theme.HeightCompact, H: theme.HeightCompact}
		}
	}

	icRowAbove := icons.RowInsertAbove
	icRowBelow := icons.RowInsertBelow
	icRowDel := icons.RowDelete
	icColLeft := icons.ColInsertLeft
	icColRight := icons.ColInsertRight
	icColDel := icons.ColDelete
	icDup := icons.Duplicate
	icEraser := icons.Eraser
	icHeading := icons.Heading
	icCopy := icons.Copy
	icCols := icons.Columns
	icTrash := icons.Trash

	closeMenu := func() {
		s.tableMenuBlock = 0
		s.tableMenuKind = ""
	}

	var headerTitle string
	var entries []appUi.MenuItemSpec
	var showAlignBar, showTintBar bool
	var deleteAction func()

	switch kind {
	case "col":
		colLabel := strings.TrimSpace(tbl.Rows[0][targetCol].PlainText())
		if colLabel == "" {
			colLabel = fmt.Sprintf(theme.Tr("第 %d 列", "Column %d"), targetCol+1)
		}
		headerTitle = colLabel
		showAlignBar = true
		showTintBar = true
		deleteAction = func() {
			if cols > 1 {
				s.tableDeleteCol(id, targetCol)
				closeMenu()
			}
		}
		if targetCol == 0 {
			entries = append(entries, appUi.MenuItemSpec{
				ID:      "tbl-col-header-toggle",
				Label:   theme.Tr("设为标题列", "Header column"),
				Icon:    &icHeading,
				Checked: tbl.HeaderCol,
				OnClick: func() {
					s.tableToggleHeaderCol(id)
				},
			}, appUi.MenuItemSpec{Separator: true})
		}
		entries = append(entries,
			appUi.MenuItemSpec{ID: "tbl-col-left", Label: theme.Tr("左侧插入列", "Insert column left"), Icon: &icColLeft, OnClick: func() {
				s.tableAddCol(id, targetCol)
				closeMenu()
			}},
			appUi.MenuItemSpec{ID: "tbl-col-right", Label: theme.Tr("右侧插入列", "Insert column right"), Icon: &icColRight, OnClick: func() {
				s.tableAddCol(id, targetCol+1)
				closeMenu()
			}},
			appUi.MenuItemSpec{Separator: true},
			appUi.MenuItemSpec{ID: "tbl-col-del", Label: theme.Tr("删除当前列", "Delete column"), Shortcut: "⌫", Icon: &icColDel, Danger: true, Disabled: cols <= 1, OnClick: deleteAction},
		)

	case "row":
		if targetRow == 0 && !tbl.NoHeaderRow {
			headerTitle = theme.Tr("表头行", "Header row")
		} else {
			headerTitle = fmt.Sprintf(theme.Tr("第 %d 行", "Row %d"), targetRow+1)
		}
		showAlignBar = true
		showTintBar = true
		deleteAction = func() {
			if rows > 1 {
				s.tableDeleteRow(id, targetRow)
				closeMenu()
			}
		}
		if targetRow == 0 {
			entries = append(entries, appUi.MenuItemSpec{
				ID:      "tbl-row-header-toggle",
				Label:   theme.Tr("设为标题行", "Header row"),
				Icon:    &icHeading,
				Checked: !tbl.NoHeaderRow,
				OnClick: func() {
					s.tableToggleHeaderRow(id)
				},
			}, appUi.MenuItemSpec{Separator: true})
		}
		entries = append(entries,
			appUi.MenuItemSpec{ID: "tbl-row-above", Label: theme.Tr("上方插入行", "Insert row above"), Icon: &icRowAbove, OnClick: func() {
				s.tableAddRow(id, targetRow)
				closeMenu()
			}},
			appUi.MenuItemSpec{ID: "tbl-row-below", Label: theme.Tr("下方插入行", "Insert row below"), Icon: &icRowBelow, OnClick: func() {
				s.tableAddRow(id, targetRow+1)
				closeMenu()
			}},
			appUi.MenuItemSpec{ID: "tbl-row-dup", Label: theme.Tr("复制当前行到下方", "Duplicate row below"), Icon: &icDup, OnClick: func() {
				s.tableDuplicateRow(id, targetRow)
				closeMenu()
			}},
			appUi.MenuItemSpec{Separator: true},
			appUi.MenuItemSpec{ID: "tbl-row-del", Label: theme.Tr("删除当前行", "Delete row"), Shortcut: "⌫", Icon: &icRowDel, Danger: true, Disabled: rows <= 1, OnClick: deleteAction},
		)

	case "table":
		showAlignBar = true
		deleteAction = func() {
			closeMenu()
			s.deleteBlock(idx)
		}
		entries = []appUi.MenuItemSpec{
			{ID: "tbl-header-toggle", Label: theme.Tr("标题行", "Header row"), Icon: &icHeading, Checked: !tbl.NoHeaderRow, OnClick: func() {
				s.tableToggleHeaderRow(id)
			}},
			{ID: "tbl-header-col-toggle", Label: theme.Tr("标题列", "Header column"), Icon: &icHeading, Checked: tbl.HeaderCol, OnClick: func() {
				s.tableToggleHeaderCol(id)
			}},
			{Separator: true},
			{ID: "tbl-copy-md", Label: theme.Tr("复制为 Markdown 表格", "Copy as Markdown"), Icon: &icCopy, OnClick: func() {
				s.tableCopyMarkdown(appUi.ServicesFrom(c), idx)
				closeMenu()
			}},
			{ID: "tbl-fit-cols", Label: theme.Tr("均分自动列宽", "Auto-fit column widths"), Icon: &icCols, Disabled: len(tbl.Widths) == 0, OnClick: func() {
				s.tableResetColWidths(id)
				closeMenu()
			}},
			{ID: "tbl-clear-all", Label: theme.Tr("清空表格数据", "Clear table data"), Icon: &icEraser, OnClick: func() {
				s.tableClearAll(id)
				closeMenu()
			}},
			{Separator: true},
			{ID: "tbl-delete", Label: theme.Tr("删除整张表格", "Delete table"), Shortcut: "⌫", Icon: &icTrash, Danger: true, OnClick: deleteAction},
		}

	default:
		deleteAction = func() {
			closeMenu()
			s.deleteBlock(idx)
		}
		entries = []appUi.MenuItemSpec{
			{ID: "tbl-row-above", Label: theme.Tr("上方插入行", "Insert row above"), Icon: &icRowAbove, OnClick: func() {
				s.tableAddRow(id, targetRow)
				closeMenu()
			}},
			{ID: "tbl-row-below", Label: theme.Tr("下方插入行", "Insert row below"), Icon: &icRowBelow, OnClick: func() {
				s.tableAddRow(id, targetRow+1)
				closeMenu()
			}},
			{ID: "tbl-row-del", Label: theme.Tr("删除当前行", "Delete row"), Icon: &icRowDel, Disabled: rows <= 1, OnClick: func() {
				s.tableDeleteRow(id, targetRow)
				closeMenu()
			}},
			{Separator: true},
			{ID: "tbl-col-left", Label: theme.Tr("左侧插入列", "Insert column left"), Icon: &icColLeft, OnClick: func() {
				s.tableAddCol(id, targetCol)
				closeMenu()
			}},
			{ID: "tbl-col-right", Label: theme.Tr("右侧插入列", "Insert column right"), Icon: &icColRight, OnClick: func() {
				s.tableAddCol(id, targetCol+1)
				closeMenu()
			}},
			{ID: "tbl-col-del", Label: theme.Tr("删除当前列", "Delete column"), Icon: &icColDel, Disabled: cols <= 1, OnClick: func() {
				s.tableDeleteCol(id, targetCol)
				closeMenu()
			}},
			{Separator: true},
			{ID: "tbl-delete", Label: theme.Tr("删除表格", "Delete table"), Icon: &icTrash, Danger: true, OnClick: deleteAction},
		}
	}

	itemCount, sepCount := 0, 0
	for _, it := range entries {
		if it.Separator {
			sepCount++
		} else {
			itemCount++
		}
	}
	extraRows := 0
	if headerTitle != "" {
		extraRows++
	}
	if showAlignBar {
		extraRows++
	}
	if showTintBar {
		extraRows++
		sepCount++
	}

	margin := appUi.MenuPx(theme.Space8)
	gap := appUi.MenuPx(theme.Space6)
	menuW := min(appUi.MenuPx(theme.TableMenuWidth), max(vp.W-2*margin, 0))
	spec := appUi.PlaceBelow(trigger).WithViewport(vp).WithAlignX(appUi.AlignX{Kind: alignKind}).WithGap(gap).WithMargin(margin)
	maxH := appUi.MaxHeightForSpec(spec, winW, winH, appUi.MenuPx(380))
	_, measH := s.measuredOrEstSize("table-menu", menuW, estimateEditorMenuHeight(itemCount+extraRows, sepCount))
	estH := min(measH, maxH)
	pl := appUi.ResolvePlacement(spec, menuW, estH, winW, winH)

	tblGeom := appUi.OverlayGeom{X: pl.X, Y: pl.Y, Width: menuW, MaxHeight: maxH, Placement: pl}
	onPressOutTbl := func() {
		pt, hasPt := s.windowPointerStatus()
		inTrigger := hasPt && trigger.W > 0 && trigger.H > 0 &&
			pt.X >= trigger.X && pt.X <= trigger.X+trigger.W &&
			pt.Y >= trigger.Y && pt.Y <= trigger.Y+trigger.H
		if !inTrigger {
			closeMenu()
			appUi.Invalidate()
		}
	}
	appUi.PersistentOverlay("table-menu", tblGeom, onPressOutTbl, func(slot *appUi.OverlaySlot) {
		shell := appUi.ApplyPlacementMotion(appUi.MenuSurface(ui.Column().Key("table-menu").Style(style.Position(style.Absolute), style.Dynamic(func() style.Attr {
			g := slot.Geom()
			return style.Of(style.Left(g.X), style.Top(g.Y), style.Width(g.Width), style.MaxHeight(g.MaxHeight))
		})).Role(ui.RoleMenu)), slot.GeomPeek().Placement)
		shell.Focusable().FocusRing(false).AutoFocus()
		shell.OnPressOutside(slot.Close)
		s.recordOverlayPanel("table-menu", shell)
		shell.Children(func() {
			slot.RenderBody()
		})
	}, func(_ *appUi.OverlaySlot) {
		shell := ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(appUi.MenuPx(theme.MenuGap)))
		cur := &s.tableMenuCursor
		appUi.NavigateMenu(shell, entries, cur)
		shell.OverlayShortcut(ui.Cmd, ui.KeyC, func() {
			if s.tableCopyMenuSelection(appUi.ServicesFrom(c), idx, kind, targetRow, targetCol) {
				closeMenu()
				appUi.Invalidate()
			}
		})
		shell.OverlayShortcut(ui.Cmd, ui.KeyX, func() {
			if s.tableCutMenuSelection(appUi.ServicesFrom(c), idx, kind, targetRow, targetCol) {
				closeMenu()
				appUi.Invalidate()
			}
		})
		shell.OverlayShortcut(ui.Cmd, ui.KeyV, func() {
			closeMenu()
			if !s.readOnly {
				s.tablePasteMenuSelection(appUi.ServicesFrom(c), idx, kind, targetRow, targetCol)
			}
			appUi.Invalidate()
		})
		if !s.readOnly && deleteAction != nil {
			shell.OverlayShortcut(0, ui.KeyBackspace, func() {
				deleteAction()
				appUi.Invalidate()
			})
			shell.OverlayShortcut(0, ui.KeyDelete, func() {
				deleteAction()
				appUi.Invalidate()
			})
		}
		shell.OverlayShortcut(0, ui.KeyEscape, func() {
			closeMenu()
			appUi.Invalidate()
		})
		s.recordOverlayPanel("table-menu", shell)

		shell.Children(func() {
			appUi.Scroll(appUi.PersistScroll("table-menu-scroll")).Key("table-menu-scroll").Style(style.Width(style.Fill), style.MaxHeight(appUi.MenuInnerMaxHeight(maxH))).Children(func() {
				ui.Column().Key("table-menu-list").Style(style.Width(style.Fill), style.Gap(appUi.MenuPx(theme.MenuGap))).Children(func() {
					if headerTitle != "" {
						hdr := ui.Row().Key("table-menu-hdr").Style(style.Width(style.Fill), style.Height(appUi.MenuPx(theme.HeightCompact)), style.Padding(0, appUi.MenuPx(theme.Space10), 0, appUi.MenuPx(theme.Space10)), style.Align(style.Center))
						hdr.Children(func() {
							ui.Text(headerTitle).Style(style.FontSize(appUi.MenuPx(theme.FontSmall)), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.MenuMuted), style.Grow(1), style.SingleLine(true))
						})
					}

					if showAlignBar {
						curAlign, uniform := tableUniformAlign(tbl, kind, targetRow, targetCol)
						alignLabel := theme.Tr("对齐方式", "Alignment")
						if kind == "table" {
							alignLabel = theme.Tr("整表对齐", "Alignment")
						}
						alignRow := ui.Row().Key("table-menu-align-row").Style(style.Width(style.Fill), style.Height(appUi.MenuPx(theme.HeightControl)), style.Padding(0, appUi.MenuPx(theme.Space8), 0, appUi.MenuPx(theme.Space10)), style.Align(style.Center), style.Justify(style.SpaceBetween))
						alignRow.Children(func() {
							ui.Text(alignLabel).Style(style.FontSize(appUi.MenuPx(theme.FontBody)), style.TextColor(pal.Text), style.SingleLine(true))
							glassShell := theme.GlassShellEnabled()
							segPad := appUi.MenuPx(theme.Space2)
							seg := ui.Row().Key("table-menu-align-seg").Style(style.Padding(segPad), style.Gap(segPad))
							if glassShell {
								appUi.GlassControlSurface(seg, false, false, false)
							} else {
								seg.Style(style.Radius(appUi.MenuPx(theme.RadiusSM)), style.Background(pal.Shell), style.BorderWidth(1), style.BorderColor(tblCols.Border))
							}
							segBoxW := appUi.MenuPx(theme.TableAlignSegBoxW)
							segBoxH := appUi.MenuPx(theme.TableAlignSegBoxH)
							segBtnRad := appUi.MenuPx(theme.RadiusXS)
							segIconSz := appUi.MenuPx(theme.IconInline)
							seg.Children(func() {
								for _, opt := range []struct {
									id    string
									align model.ColAlign
									icon  icons.Icon
									label string
								}{
									{"tbl-align-left", model.ColAlignLeft, icons.AlignLeft, theme.Tr("左对齐", "Align left")},
									{"tbl-align-center", model.ColAlignCenter, icons.AlignCenter, theme.Tr("居中对齐", "Align center")},
									{"tbl-align-right", model.ColAlignRight, icons.AlignRight, theme.Tr("右对齐", "Align right")},
								} {
									opt := opt
									active := uniform && curAlign == opt.align
									rad := segBtnRad
									if glassShell {
										rad = theme.RadiusPill
									}
									ab := ui.ButtonBase().Key(opt.id).Style(style.Width(segBoxW), style.Height(segBoxH), style.Align(style.Center), style.Justify(style.Center), style.Radius(rad), style.Cursor(style.CursorPointer)).Label(opt.label)
									bg := style.Transparent
									bd := style.Transparent
									fg := pal.TextSecondary
									if active {
										if glassShell {
											g := pal.Glass(false)
											bg, bd, fg = g.SegmentActiveBG, g.ControlBorder, pal.Text
										} else {
											bg, bd, fg = pal.Selected, pal.SelectedBorder, pal.Text
										}
									} else {
										hoverBG := pal.MenuHover
										if glassShell {
											hoverBG = pal.Glass(false).MenuHoverBG
										}
										ab.Style(style.Hover(style.Background(hoverBG)))
									}
									appUi.AnimateSurfaceColors(ab, bg, bd, active)
									ab.Children(func() {
										ic := pal.DuoIconColors(fg)
										if active {
											ic = pal.LitDuoIconColors(pal.Text)
										}
										icons.DrawAnimated(opt.icon, segIconSz, ic, active)
									})
									if !s.readOnly {
										ab.OnClick(func() {
											switch kind {
											case "row":
												s.tableSetRowAlign(id, targetRow, opt.align)
											case "table":
												s.tableSetAllAlign(id, opt.align)
											default:
												s.tableSetColAlign(id, targetCol, opt.align)
											}
											appUi.Invalidate()
										})
									}
								}
							})
						})
					}

					// Render menu entries, injecting the tint swatch bar right before the final separator + delete row.
					lastSepIdx := -1
					if showTintBar {
						for i := len(entries) - 1; i >= 0; i-- {
							if entries[i].Separator {
								lastSepIdx = i
								break
							}
						}
					}

					for i, it := range entries {
						if showTintBar && i == lastSepIdx {
							appUi.MenuRow(appUi.MenuItemSpec{Separator: true}, false)
							s.renderTableMenuTintRow(id, tbl, kind, targetRow, targetCol, pal, tblCols)
						}
						if s.readOnly && it.ID != "tbl-copy-md" && !it.Separator {
							it.Disabled = true
						}
						appUi.MenuRow(it, i == *cur)
					}
				})
			})
		})
	})
}

func (s *Session) renderTableMenuTintRow(
	id model.BlockID,
	tbl *model.TableData,
	kind string,
	targetRow, targetCol int,
	pal theme.Palette,
	tblCols theme.TableColors,
) {
	curTint, uniform := tableUniformTint(tbl, kind, targetRow, targetCol)

	tintRow := ui.Row().Key("table-menu-tint-row").Style(style.Width(style.Fill), style.Height(appUi.MenuPx(theme.HeightControl)), style.Padding(0, appUi.MenuPx(theme.Space10), 0, appUi.MenuPx(theme.Space10)), style.Align(style.Center), style.Justify(style.SpaceBetween))
	tintRow.Children(func() {
		ui.Text(theme.Tr("底色标记", "Background")).Style(style.FontSize(appUi.MenuPx(theme.FontBody)), style.TextColor(pal.Text), style.SingleLine(true))
		swatchSz := appUi.MenuPx(theme.TableSwatchSize)
		swRow := ui.Row().Key("table-menu-swatches").Style(style.Align(style.Center), style.Gap(appUi.MenuPx(theme.Space4)))
		swRow.Children(func() {
			for _, sw := range []struct {
				id    string
				tint  model.TableTint
				fill  style.Color
				label string
			}{
				{"tbl-tint-none", model.TableTintNone, pal.Paper, theme.Tr("默认无底色", "Default")},
				{"tbl-tint-slate", model.TableTintSlate, tblCols.SwatchSlate, theme.Tr("中性石墨底色", "Slate")},
				{"tbl-tint-ocean", model.TableTintOcean, tblCols.SwatchOcean, theme.Tr("Ocean 海蓝底色", "Ocean")},
				{"tbl-tint-emerald", model.TableTintEmerald, tblCols.SwatchEmerald, theme.Tr("翠绿标记底色", "Emerald")},
				{"tbl-tint-amber", model.TableTintAmber, tblCols.SwatchAmber, theme.Tr("琥珀提醒底色", "Amber")},
				{"tbl-tint-rose", model.TableTintRose, tblCols.SwatchRose, theme.Tr("珊瑚警示底色", "Rose")},
			} {
				sw := sw
				on := uniform && curTint == sw.tint
				bd := tblCols.HandleBorder
				bw := float32(1)
				if on {
					bd = pal.Accent
					bw = theme.TableSwatchRingWidth
				}
				btn := ui.ButtonBase().Key(sw.id).Style(
					style.Width(swatchSz), style.Height(swatchSz), style.Radius(theme.RadiusPill), style.Cursor(style.CursorPointer),
					style.Background(sw.fill), style.BorderWidth(bw), style.BorderColor(bd),
					style.Hover(style.BorderColor(pal.Accent)),
				).Label(sw.label)
				appUi.TactileButton(btn, false, false, on)
				if !s.readOnly {
					btn.OnClick(func() {
						if kind == "row" {
							s.tableSetRowTint(id, targetRow, sw.tint)
						} else {
							s.tableSetColTint(id, targetCol, sw.tint)
						}
						appUi.Invalidate()
					})
				}
			}
		})
	})
}
