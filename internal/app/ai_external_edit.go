package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"block/internal/ai"
	"block/internal/files"
	"block/internal/theme"
	codeed "github.com/egoist/mygo/ui/editor"
)

func externalChanged() error {
	return errors.New(theme.Tr("文件、标签或选区已变化，请重新发送。", "The file, tab or selection changed. Send again."))
}

// Match both the live buffer and its disk ancestor before invoking the same
// conditional save paths used by the editor. All calls run on the UI thread.
func (w *Workspace) externalEditBuffer(t ai.ExternalTarget) (*TabSurface, error) {
	f := w.ActiveExternalFile()
	if f.Path != t.Path || f.Instance != t.Instance || f.Read == nil {
		return nil, externalChanged()
	}
	full := f.Full
	if full == nil {
		full = f.Read
	}
	if full() != t.Full {
		return nil, externalChanged()
	}
	if t.Rich != nil {
		a := t.Rich
		sess := w.SessionFor(t.Path)
		if sess == nil || a.IsMindMap {
			return nil, externalChanged()
		}
		_, _, start, end, ok := sess.SelectionKey()
		if !ok || start.Block != a.AnchorBlock || start.Offset != a.AnchorOffset || end.Block != a.HeadBlock || end.Offset != a.HeadOffset {
			return nil, externalChanged()
		}
		if text, _, _, _, ok := sess.ExportSelectionSnapshot(); !ok || text != a.Markdown {
			return nil, externalChanged()
		}
	} else if t.Selection != "" && (f.Selection != t.Selection || f.Read() != t.SelectedText) {
		return nil, externalChanged()
	}
	var fp int64
	surf := w.SurfaceFor(t.Path)
	if surf != nil {
		surf.applyPendingSaveResult()
		if surf.Source.ReadOnly {
			return nil, errors.New("Read-only source")
		}
		fp = surf.DiskFingerprint
	} else if sess := w.SessionFor(t.Path); sess != nil && !sess.IsCollabReadOnly() {
		fp = sess.DiskFingerprint()
	} else {
		return nil, externalChanged()
	}
	if b, ok := w.tabBinding(t.Path); ok && b.FileInfo != nil {
		info, err := os.Stat(t.Path)
		if err != nil || !os.SameFile(b.FileInfo, info) {
			return nil, externalChanged()
		}
	}
	return surf, files.CheckTextVersion(t.Path, fp)
}

func (w *Workspace) ApplyExternalChange(t ai.ExternalTarget, action, name, text string) (ai.ExternalWriteResult, error) {
	var change ai.ExternalWriteResult
	surf, err := w.externalEditBuffer(t)
	if err != nil {
		return change, err
	}
	defer w.RequestRedraw()
	path := t.Path
	change.Name = filepath.Base(path)

	switch action {
	case "create":
		if !filepath.IsLocal(name) || name != filepath.Base(name) || name == "." {
			return change, os.ErrInvalid
		}
		dest := filepath.Join(filepath.Dir(path), name)
		if err := files.WriteRecoveryCopy(dest, strings.NewReader(text)); err != nil {
			return change, err
		}
		change.Name, change.Label, change.Bytes = name, theme.Tr("已新建", "Created"), len(text)
		w.RescanNotebook()
		return change, nil
	case "delete":
		if t.Selection != "" {
			return change, externalChanged()
		}
		if surf != nil && surf.IsDirty() {
			if err := surf.saveSource(); err != nil {
				return change, err
			}
		}
		if w.noteSourceActive(path) {
			w.syncNoteSourceBuffer()
		}
		if err := w.trashWorkspaceItems([]string{path}, false); err != nil {
			return change, err
		}
		change.Label = theme.Tr("已移到废纸篓", "Moved to Trash")
		return change, nil
	case "replace", "write", "append", "prepend":
	default:
		return change, os.ErrInvalid
	}
	if t.Selection == "" && t.Full == text {
		change.Label = theme.Tr("内容未变", "Unchanged")
		change.Bytes = len(t.Full)
		return change, nil
	}
	var st *codeed.State
	if surf != nil {
		st = surf.ensureCodeState()
	} else if w.noteSourceActive(path) {
		st = w.noteSource.st
	}
	sess := w.SessionFor(path)

	if st != nil {
		if st.ReadOnly {
			return change, errors.New("Read-only buffer")
		}
		b := st.Buffer
		version := b.Version()
		sels := st.Selections()
		save := func() error {
			if surf != nil {
				if err := surf.saveSource(); err != nil {
					return err
				}
				surf.codeVersion = b.Version()
				if surf.IsHTML {
					surf.BumpHTMLPreviewRev()
				}
				if surf.IsSVG {
					surf.reparseSVG()
				}
				return nil
			}
			w.syncNoteSourceBuffer()
			return w.flushSingleSessionNoRecovery(path, sess.DocRev())
		}
		if t.Selection != "" && surf != nil && surf.csv != nil && !surf.ShowsSource() {
			g := surf.csvSnapshot()
			if g == nil || g.tooLarge || g.badLine != 0 {
				return change, externalChanged()
			}
			target := pluginFileTarget{path: path, st: st, surf: surf, grid: g}
			if err := target.replaceCells("block-ai", "replace", text); err != nil {
				return change, err
			}
		} else {
			if t.Selection != "" {
				if len(sels) != 1 {
					return change, errors.New("Select one contiguous range")
				}
				a, z := sels[0].Anchor, sels[0].Head
				b.Edit(codeed.Edit{Start: min(a, z), End: max(a, z), Text: text})
			} else {
				editCSVRecords(b, codeed.Edit{Start: 0, End: b.Len(), Text: text}, t.Full, text)
			}
		}
		if err := save(); err != nil {
			if b.Version() != version {
				b.Undo()
				st.SetSelections(sels...)
			}
			if surf == nil {
				w.syncNoteSourceBuffer()
			} else {
				surf.codeVersion = b.Version()
				surf.syncBufferToSource()
			}
			return change, err
		}
		if b.Version() == version {
			return change, errors.New("No edit applied")
		}
		if surf != nil {
			change.Bytes = len(surf.CurrentText())
		} else {
			change.Bytes = len(w.noteSourceCurrentText())
		}
	} else {
		if t.Rich != nil {
			ok := false
			if text == "" {
				ok = sess.DeleteSelection()
			} else {
				ok = sess.InsertMarkdown(text, true)
			}
			if !ok {
				return change, externalChanged()
			}
		} else {
			doc := w.codec.Parse(text)
			sess.ApplySourceDoc(doc, true, true)
		}
		change.Bytes = len(sess.Markdown())
		if err := w.flushSingleSessionNoRecovery(path, sess.DocRev()); err != nil {
			sess.RevertLastUndo()
			return change, err
		}
	}
	change.Label = theme.Tr("已修改", "Edited")
	return change, nil
}
