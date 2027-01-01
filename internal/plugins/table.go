package plugins

import (
	"encoding/json"
	"errors"
	"slices"
)

// Coordinates always refer to the underlying records, including the header.
// In particular, a sorted view does not silently change a command's target.
type TableRequest struct {
	Row, Column, Rows, Columns int
	Op, Expected               string
	Values                     [][]string
	DeleteRows                 []int
	Header                     *TableColumnContext
	Done                       <-chan struct{}
}

type tableHost interface {
	PluginTable(pluginID string, req TableRequest, valid func() bool) (any, error)
}

func (s *Supervisor) dispatchTableMethod(rt *Runtime, method string, params json.RawMessage, action *systemAction) (any, *rpcError) {
	m := rt.manifest
	if !m.HasPermission(PermTableRead) {
		return nil, missingPerm(PermTableRead)
	}
	var req TableRequest
	switch method {
	case "host.table.read":
		var p struct {
			Row      int    `json:"row"`
			Column   int    `json:"column"`
			Rows     int    `json:"rows"`
			Columns  int    `json:"columns"`
			Expected string `json:"expected_selection"`
		}
		if err := decodeStrictCryptoParams(params, &p); err != nil {
			return nil, rpcErr(-32602, "invalid table range")
		}
		req = TableRequest{Row: p.Row, Column: p.Column, Rows: p.Rows, Columns: p.Columns, Expected: p.Expected}
	case "host.table.edit":
		if !m.HasPermission(PermTableWrite) {
			return nil, missingPerm(PermTableWrite)
		}
		var p struct {
			Row        int         `json:"row"`
			Column     int         `json:"column"`
			Op         string      `json:"op"`
			Expected   string      `json:"expected_selection"`
			DeleteRows []int       `json:"row_numbers"`
			Values     [][]*string `json:"values"`
		}
		if len(params) > maxPluginNoteWrite || decodeStrictCryptoParams(params, &p) != nil || p.Op == "" || p.Expected == "" {
			return nil, rpcErr(-32602, "table edit requires op and expected_selection, with at most 4 MiB of data")
		}
		req = TableRequest{Op: p.Op, Row: p.Row, Column: p.Column, Expected: p.Expected}
		if p.Op == "delete_rows" {
			if action == nil || action.column == nil || p.Column != 0 || p.Row != 0 || len(p.DeleteRows) == 0 || len(p.DeleteRows) > 256 {
				return nil, rpcErr(-32602, "delete_rows requires a column command and 1 to 256 row_numbers")
			}
			slices.Sort(p.DeleteRows)
			req.DeleteRows = p.DeleteRows
		} else if p.DeleteRows != nil {
			return nil, rpcErr(-32602, "only delete_rows accepts row_numbers")
		}
		if p.Op == "set" {
			if len(p.Values) == 0 || len(p.Values) > 4096 || len(p.Values[0]) == 0 || len(p.Values[0]) > 4096/len(p.Values) {
				return nil, rpcErr(-32602, "expected 1 to 4096 cells")
			}
			for _, row := range p.Values {
				if len(row) != len(p.Values[0]) {
					return nil, rpcErr(-32602, "expected a rectangular array of strings")
				}
				line := make([]string, len(row))
				for i, cell := range row {
					if cell == nil {
						return nil, rpcErr(-32602, "null is not a cell value")
					}
					line[i] = *cell
				}
				req.Values = append(req.Values, line)
			}
		} else if p.Values != nil {
			return nil, rpcErr(-32602, "only set accepts values")
		}
	default:
		return nil, rpcErr(-32601, "unknown table method")
	}
	ui, ok := s.cfg.UI.(tableHost)
	if !ok {
		return nil, rpcErr(-32005, "no active table")
	}
	if action != nil && action.insertSelection != "" {
		if req.Expected != "" && action.insertSelection != req.Expected {
			return nil, rpcErr(-32006, "command selection changed")
		}
		req.Expected = action.insertSelection
	}
	allowed := s.systemInteractiveAllowed(rt, action, true)
	if !allowed() {
		return nil, rpcErr(-32007, "table access requires a user action")
	}
	if header := action.column; header != nil {
		if req.Expected != "" && req.Expected != header.SelectionToken {
			return nil, rpcErr(-32006, "table selection changed")
		}
		req.Expected, req.Header, req.Done = header.SelectionToken, header, action.ctx.Done()
		if !req.inColumn(*header) {
			return nil, rpcErr(-32602, "operation outside the invoked data column")
		}
	}
	// A command can spend time waiting for its runtime before its first read.
	// Pin that read to the invoking file, even if no selection token exists yet.
	note, pinned := s.contrib.runningCommandNote(m.ID)
	valid := func() bool {
		if !allowed() {
			return false
		}
		if action.commandFile != "" && s.cfg.GetActiveNote != nil {
			return action.commandFile == s.cfg.GetActiveNote()
		}
		return !pinned || note != "" && note == s.ActiveNoteRel()
	}
	res, err := ui.PluginTable(m.ID, req, valid)
	if errors.Is(err, ErrNoteConflict) {
		return nil, rpcErr(-32006, err.Error())
	}
	if err != nil {
		return nil, rpcErr(-32004, err.Error())
	}
	return res, nil
}

// A column menu always operates on data records in file order. In particular
// a sort, a disjoint selection or the header itself cannot extend this range.
func (req TableRequest) inColumn(h TableColumnContext) bool {
	if h.Column < 1 || h.Row < 1 || h.Rows < 1 || h.SelectionToken == "" {
		return false
	}
	switch req.Op {
	case "":
		return req.Column == h.Column && (req.Columns == 0 || req.Columns == 1) && req.Rows >= 0 &&
			req.Row >= h.Row && req.Row-h.Row <= h.Rows-max(1, req.Rows)
	case "set":
		return req.Column == h.Column && len(req.Values) > 0 && len(req.Values) <= 256 && len(req.Values[0]) == 1 &&
			req.Row >= h.Row && req.Row-h.Row <= h.Rows-len(req.Values)
	case "delete_rows":
		last := 0
		for _, r := range req.DeleteRows {
			if r <= last || r < h.Row || r-h.Row >= h.Rows {
				return false
			}
			last = r
		}
		return len(req.DeleteRows) != 0
	}
	return false
}
