package app

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

func (w *Workspace) pluginColumnMenu(m *ui.Menu, grid *csvSheet, column int) {
	sup := w.Plugins()
	if sup == nil || grid.canSelect != nil || len(grid.rows) <= grid.headerCount() {
		return
	}
	items := sup.TableColumnMenuItems()
	for _, item := range items {
		if !bui.TableMenuItem(m, item.Title).Chosen() {
			continue
		}
		t, err := w.pluginFileTarget()
		if err != nil || t.grid != grid || column < 1 || column >= len(grid.columns) || t.st.ReadOnly || t.surf.Source.ReadOnly {
			return
		}
		sup.RunCommandAsync(item.PluginID, item.Command, plugins.CommandContext{
			Source: "table_column_menu", File: t.path, Note: t.note,
			TableColumn: &plugins.TableColumnContext{SelectionToken: t.token(), Column: column,
				Row: grid.headerCount() + 1, Rows: len(grid.rows) - grid.headerCount()},
		})
		return
	}
	if len(items) > 0 {
		m.Separator()
	}
}

type tableReview struct {
	options  bui.ConfirmDialogOptions
	decision chan bool
	valid    func() bool
}

func (h *pluginHostUI) renderTableReview(c *ui.Context) {
	r := h.tableReview
	if r == nil {
		return
	}
	open, yes := r.valid(), false
	if open {
		yes, _ = bui.ConfirmDialog(c, &open, r.options)
	}
	if !open {
		h.tableReview = nil
		r.decision <- yes
	}
}

// Only the requesting RPC waits. The main thread remains free to cancel,
// close, revoke access, or change the sheet. PluginTable rechecks after OK.
func (h *pluginHostUI) confirmTableEdit(id string, req plugins.TableRequest, valid func() bool) (bool, error) {
	r := &tableReview{decision: make(chan bool, 1), valid: valid}
	if err := h.onMainWait(func() {
		if !valid() || !h.pluginWorkspaceAvailable() {
			return
		}
		t, err := h.w.pluginFileTarget()
		if err != nil || t.grid == nil || t.st.ReadOnly || t.surf.Source.ReadOnly || t.token() != req.Expected {
			return
		}
		r.options = columnReviewOptions(id, t.grid, req)
		h.tableReview = r
		h.w.RequestRedraw()
	}); err != nil {
		return false, err
	}
	if r.options.ID == "" {
		return false, plugins.ErrNoteConflict
	}
	defer h.onMainWait(func() {
		if h.tableReview == r {
			h.tableReview = nil
			h.w.RequestRedraw()
		}
	})
	timer := time.NewTimer(20 * time.Second)
	defer timer.Stop()
	select {
	case yes := <-r.decision:
		return yes, nil
	case <-timer.C:
		return false, nil
	case <-req.Done:
		return false, plugins.ErrNoteConflict
	case <-h.closing:
		return false, errHostClosing
	}
}

func columnReviewOptions(id string, g *csvSheet, req plugins.TableRequest) bui.ConfirmDialogOptions {
	col := req.Header.Column - 1
	remove := req.Op == "delete_rows"
	title := theme.Tr("修改 %d 个单元格？", "Change %d cells?")
	confirm := theme.Tr("应用修改", "Apply changes")
	n := len(req.Values)
	if remove {
		title, n = theme.Tr("删除 %d 行及其全部内容？", "Delete %d entire rows?"), len(req.DeleteRows)
		confirm = theme.Tr("删除整行", "Delete rows")
	}
	var body strings.Builder
	fmt.Fprintf(&body, theme.Tr("%s，列 %s，按文件行号显示。", "%s, column %s, in file row order."), id, csvLetter(col))
	for i := range n {
		row := req.Row + i
		if remove {
			row = req.DeleteRows[i]
		}
		fmt.Fprintf(&body, "\n%d    %q", row, columnPreview(g.displayValue(row-1, col)))
		if !remove {
			fmt.Fprintf(&body, " → %q", columnPreview(req.Values[i][0]))
		}
	}
	return bui.ConfirmDialogOptions{ID: "plugin-column-review", Title: fmt.Sprintf(title, n), Description: body.String(), ConfirmLabel: confirm, Danger: remove, Width: 460}
}

func columnPreview(value string) string {
	n := 0
	for offset := range value {
		if n == 64 {
			return value[:offset] + "…"
		}
		n++
	}
	return value
}

func (t pluginFileTarget) deletePluginRows(id string, req plugins.TableRequest) error {
	s, g := t.surf, t.grid
	if req.Header == nil || len(req.DeleteRows) == 0 || req.Header.Column < 1 || req.Header.Column >= len(g.columns) {
		return errors.New("invalid column")
	}
	rows := make([]int, len(req.DeleteRows))
	for i, r := range req.DeleteRows {
		if r <= g.headerCount() || r > len(g.rows) || i > 0 && r <= req.DeleteRows[i-1] {
			return errors.New("invalid row")
		}
		rows[i] = r - 1
	}
	s.cancelAndWaitAsyncSave()
	s.pluginEditSource = id
	defer func() { s.pluginEditSource = "" }()
	if s.book != nil {
		return s.changeWorkbookStructureAt("delete_row", "", req.DeleteRows[0], 0, req.DeleteRows[1:]...)
	}
	return s.deleteCSVRows(g, csvPoint{rows[0], req.Header.Column - 1}, rows)
}
