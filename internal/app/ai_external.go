package app

import (
	"fmt"
	"path/filepath"
	"weak"

	"block/internal/ai"
	"block/internal/theme"
	codeed "github.com/egoist/mygo/ui/editor"
)

// ActiveExternalFile runs on the UI thread. Only offer an already loaded buffer,
// never a path-based reader or a fallback to a different copy on disk.
func (w *Workspace) ActiveExternalFile() ai.ExternalFile {
	w.mu.RLock()
	path, folder, temporary := w.state.ActiveTab, w.state.Folder, w.temporaryNotebook
	sess, surf := w.sessions[path], w.surfaces[path]
	source := w.noteSourceActiveLocked(path)
	w.mu.RUnlock()
	if !filepath.IsAbs(path) || isDraftTabPath(path) || (!temporary && !isExternalFile(path, folder)) {
		return ai.ExternalFile{}
	}
	f := ai.ExternalFile{Path: path}
	var st *codeed.State
	switch {
	case source:
		st = w.noteSource.st
		f.ReadOnly = st.ReadOnly || sess == nil || sess.IsCollabReadOnly()
		f.Instance, f.Read = weak.Make(st), w.noteSourceCurrentText
	case sess != nil:
		f.ReadOnly = sess.IsCollabReadOnly()
		f.Instance, f.Read, f.RichText = weak.Make(sess), sess.Markdown, true
		return f
	case surf == nil:
		f.Unavailable = theme.Tr("文件加载中", "File loading")
		return f
	case !surf.hasTextSource() || surf.uncertainEncoding || surf.Source.BinaryPlist || surf.IsPluginViewer() || surf.book != nil || surf.office != nil:
		f.Unavailable = theme.Tr("无法附上正文，可手动添加附件", "No text available. Attach a file manually.")
		return f
	default:
		f.Instance, f.Read = weak.Make(surf), surf.CurrentText
		f.Full = surf.CurrentText
		f.ReadOnly = surf.Source.ReadOnly
		if surf.ShowsSource() {
			st = surf.code
		} else if v := surf.csv; v != nil {
			if v.edit != nil {
				f.Unavailable = theme.Tr("请先完成单元格编辑", "Finish editing the cell first")
				f.Read = nil
			} else if g := v.sheet; g != nil && (g.headerSelected() || g.selected.Len() > 0) {
				f.Selection = fmt.Sprintf("%v/%d/%d/%d/%v", g.list.Cells, g.cursor, g.selectedHeader, g.selected.Len(), g.sort)
				f.Read = func() string {
					rows, cols := g.selectedCells()
					if len(rows) == 1 && len(cols) == 1 {
						return g.displayValue(rows[0], cols[0])
					}
					return g.selectionText(rows, cols)
				}
			}
		}
	}
	if st != nil && st.Buffer != nil {
		f.Full = f.Read
		selections := st.Selections()
		for _, s := range selections {
			if s.Anchor != s.Head {
				f.Selection = fmt.Sprint(selections)
				f.Read = st.SelectedText
				break
			}
		}
	}
	return f
}
