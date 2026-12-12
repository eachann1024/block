package editor

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"block/internal/model"
	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

// Cell coordinates are zero-based. Text ranges follow the table's tab/newline
// order, while handle selections cover a rectangular row, column or table.
func (s *Session) collabTableTarget(idx int) string {
	if s == nil || s.doc == nil || idx < 0 || idx >= len(s.doc.Blocks) {
		return ""
	}
	b := &s.doc.Blocks[idx]
	tbl := b.Table
	if b.Kind != model.BlockTable || tbl == nil || len(tbl.Rows) == 0 || len(tbl.Rows[0]) == 0 {
		return ""
	}
	if s.tableMenuBlock == b.ID {
		i := s.tableMenuIndex
		switch s.tableMenuKind {
		case "table":
			return "table:all"
		case "row":
			if i >= 0 && i < len(tbl.Rows) {
				return fmt.Sprintf("table:row:%d", i)
			}
		case "col":
			if i >= 0 && i < len(tbl.Rows[0]) {
				return fmt.Sprintf("table:col:%d", i)
			}
		}
		return ""
	}
	if s.hasNonEmptySelection() {
		a, z := s.orderedSelection()
		if a.Block != idx || z.Block != idx {
			return ""
		}
		// Match renderTableCell at boundaries, including empty cells.
		firstRow, firstCol, lastRow, lastCol := -1, -1, -1, -1
		pos := 0
		for r, row := range tbl.Rows {
			for c, cell := range row {
				end := pos + utf8.RuneCountInString(cell.PlainText())
				if (a.Offset < end && z.Offset > pos) || (pos == end && a.Offset <= pos && z.Offset >= pos) {
					if firstRow < 0 {
						firstRow, firstCol = r, c
					}
					lastRow, lastCol = r, c
				}
				pos = end + 1
				if pos > z.Offset {
					break
				}
			}
			if pos > z.Offset {
				break
			}
		}
		if firstRow < 0 {
			return ""
		}
		if firstRow != lastRow || firstCol != lastCol {
			return fmt.Sprintf("table:range:%d:%d:%d:%d", firstRow, firstCol, lastRow, lastCol)
		}
		return fmt.Sprintf("table:cell:%d:%d", firstRow, firstCol)
	}
	r, c := s.tableActiveRow, s.tableActiveCol
	if s.focusedBlock != idx || s.tableActiveBlock != b.ID || r < 0 || r >= len(tbl.Rows) || c < 0 || c >= len(tbl.Rows[r]) {
		return ""
	}
	return fmt.Sprintf("table:cell:%d:%d", r, c)
}

type collabTableRange struct {
	r0, c0, r1, c1 int
	flow           bool
}

func parseCollabTableTarget(target string, rows, cols int) (collabTableRange, bool) {
	var area collabTableRange
	parts := strings.SplitN(target, ":", 7)
	if len(parts) < 2 || len(parts) > 6 || parts[0] != "table" {
		return area, false
	}
	var n [4]int
	for i, part := range parts[2:] {
		v, err := strconv.Atoi(part)
		if err != nil || v < 0 {
			return area, false
		}
		n[i] = v
	}
	switch {
	case parts[1] == "all" && len(parts) == 2:
		area.r1, area.c1 = rows-1, cols-1
	case parts[1] == "row" && len(parts) == 3:
		area.r0, area.r1, area.c1 = n[0], n[0], cols-1
	case parts[1] == "col" && len(parts) == 3:
		area.c0, area.c1, area.r1 = n[0], n[0], rows-1
	case parts[1] == "cell" && len(parts) == 4:
		area.r0, area.c0, area.r1, area.c1 = n[0], n[1], n[0], n[1]
	case parts[1] == "range" && len(parts) == 6:
		area.r0, area.c0, area.r1, area.c1 = n[0], n[1], n[2], n[3]
		area.flow = true
	default:
		return area, false
	}
	return area, area.r0 <= area.r1 && area.r1 < rows && area.c0 < cols && area.c1 < cols && (area.r0 != area.r1 || area.c0 <= area.c1)
}

func (s *Session) paintCollabTableSelections(p *ui.Painter, id model.BlockID, tbl *model.TableData, pal theme.Palette) {
	idx := s.blockIndexByID(id)
	if idx < 0 || len(tbl.Rows) == 0 {
		return
	}
	cols := len(tbl.Rows[0])
	for _, peer := range s.collabTargetPeers(idx) {
		area, ok := parseCollabTableTarget(peer.Target, len(tbl.Rows), cols)
		if !ok {
			continue
		}
		fill := theme.CollabSelectionColor(peer.ColorHex, pal)
		border := theme.CollabColor(peer.ColorHex, pal)
		for r := area.r0; r <= area.r1; r++ {
			lo, hi := area.c0, area.c1
			if area.flow && r > area.r0 {
				lo = 0
			}
			if area.flow && r < area.r1 {
				hi = cols - 1
			}
			hi = min(hi, len(tbl.Rows[r])-1)
			if lo > hi {
				continue
			}
			left, ok := s.tableCellRect(id, r, lo)
			if !ok {
				continue
			}
			right, ok := s.tableCellRect(id, r, hi)
			if !ok || right.X+right.W <= left.X {
				continue
			}
			left.W = right.X + right.W - left.X
			p.Fill(left, fill, theme.RadiusXS)
			p.Stroke(left, border, theme.RadiusXS, s.scale(theme.TableSelectBorderWidth))
		}
	}
}
