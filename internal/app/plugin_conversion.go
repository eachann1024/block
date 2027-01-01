package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"block/internal/export"
	"block/internal/files"
	"block/internal/model"
	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (w *Workspace) importFormats(root string) []bui.MenuItemSpec {
	if root == "" {
		return nil
	}
	var items []bui.MenuItemSpec
	for _, v := range w.Plugins().Converters() {
		if v.Kind != "import" {
			continue
		}
		items = append(items, bui.MenuItemSpec{ID: "import-" + v.PluginID + "-" + v.ID, Label: theme.Tr("导入 ", "Import ") + v.Label + "…", Hint: v.PluginID, OnClick: func() {
			w.sidebarUI.ClosePopups()
			if root == w.ActiveNotebook() {
				w.startConversion(v, "", nil)
			}
		}})
	}
	return items
}

func (w *Workspace) pluginExportFormats() []export.PluginFormat {
	var formats []export.PluginFormat
	for _, v := range w.Plugins().Converters() {
		if v.Kind == "export" {
			formats = append(formats, export.PluginFormat{ID: v.PluginID + "-" + v.ID, Label: theme.Tr("导出 ", "Export ") + v.Label + "…", Save: func(path string, doc *model.Doc) { w.startConversion(v, path, doc) }})
		}
	}
	return formats
}

// The UI owns the job and its preview. Workers publish immutable results
// through done. Only progress and the cancellation context are shared.
type conversionJob struct {
	converter plugins.Converter
	ctx       context.Context
	cancel    context.CancelFunc
	root      string
	allowed   func() bool
	done      chan conversionStatus
	status    conversionStatus
	progress  atomic.Int32
	writing   bool
}

type conversionStatus struct {
	preview   *importPreview
	text      string
	cancelled bool
}

func (w *Workspace) startConversion(v plugins.Converter, note string, doc *model.Doc) {
	if w.conversion != nil || !v.Enabled() {
		return
	}
	root, generation, win := w.ActiveNotebook(), w.notebookGeneration.Load(), w.Window()
	ctx, cancel := context.WithCancel(context.Background())
	j := &conversionJob{converter: v, root: root, ctx: ctx, cancel: cancel, done: make(chan conversionStatus, 1)}
	j.allowed = func() bool {
		return ctx.Err() == nil && generation == w.notebookGeneration.Load() && root == w.ActiveNotebook() && v.Enabled() && (doc == nil || w.exportCtrl.IsOpen() && w.ActiveNotePath() == note)
	}
	w.conversion = j
	w.RequestRedraw()
	go func() {
		result := j.chooseFile(win, note, doc)
		j.done <- result
		w.RequestRedraw()
	}()
}

func (j *conversionJob) chooseFile(win *mygo.Window, note string, doc *model.Doc) conversionStatus {
	v := j.converter
	filters := []mygo.FileFilter{{Name: v.Label, Extensions: []string{v.Extension}}}
	failed := conversionStatus{text: theme.Tr("转换失败。请检查文件格式、大小和插件授权。", "Conversion failed. Check the format, size and plugin permissions.")}
	if !j.allowed() || !v.AllowsFiles(note) {
		return failed
	}
	if doc != nil {
		stem := strings.TrimSuffix(filepath.Base(note), filepath.Ext(note))
		path, err := files.SaveDialogGuarded(j.ctx, win, mygo.SaveDialogOptions{Title: theme.Tr("导出 ", "Export ") + v.Label, DefaultPath: stem + "." + v.Extension, Filters: filters, CreateDirectories: true}, j.allowed)
		if err != nil {
			return failed
		}
		if path == "" {
			return conversionStatus{cancelled: true}
		}
		if filepath.Ext(path) == "" {
			path += "." + v.Extension
		}
		if !strings.EqualFold(filepath.Ext(path), "."+v.Extension) || !j.allowed() || !v.AllowsFiles(path) {
			return failed
		}
		destDir, err := os.Stat(filepath.Dir(path))
		if err != nil {
			return failed
		}
		data, err := convertExport(j.ctx, v, doc, note)
		if err != nil || !j.allowed() || !v.AllowsFiles(note, path) {
			return failed
		}
		if err := createConvertedFile(filepath.Dir(path), destDir, filepath.Base(path), data); err != nil {
			return conversionStatus{text: theme.Tr("保存失败。请选择未使用的文件名。", "Could not save. Choose an unused file name.")}
		}
		return conversionStatus{text: theme.Tr("已保存 ", "Saved ") + filepath.Base(path)}
	}
	rootInfo, err := os.Stat(j.root)
	if err != nil {
		return failed
	}
	paths, err := files.OpenDialogGuarded(j.ctx, win, mygo.OpenDialogOptions{Title: theme.Tr("导入 ", "Import ") + v.Label, Filters: filters}, j.allowed)
	if err != nil {
		return failed
	}
	if len(paths) == 0 {
		return conversionStatus{cancelled: true}
	}
	if !strings.EqualFold(filepath.Ext(paths[0]), "."+v.Extension) || !j.allowed() || !v.AllowsFiles(paths[0]) {
		return failed
	}
	f, info, err := files.OpenRegularNonBlockNoFollow(paths[0])
	if err != nil {
		return failed
	}
	defer f.Close()
	out, err := v.Run(j.ctx, plugins.Conversion{Files: []plugins.ConversionStream{{Path: paths[0], Name: filepath.Base(paths[0]), Size: info.Size(), Reader: f}}})
	if err != nil || !j.allowed() {
		return failed
	}
	after, err := f.Stat()
	if err != nil || info.Size() != after.Size() || !info.ModTime().Equal(after.ModTime()) {
		return failed
	}
	preview, err := previewImport(j.root, rootInfo, out)
	if err != nil {
		return failed
	}
	return conversionStatus{text: preview.description, preview: preview}
}

func (w *Workspace) renderConversion(c *ui.Context) {
	j := w.conversion
	if j == nil {
		return
	}
	closeJob := func() { j.cancel(); w.conversion = nil; w.RequestRedraw() }
	select {
	case j.status = <-j.done:
		if j.status.cancelled {
			closeJob()
			return
		}
		if j.writing {
			w.RescanNotebook()
		}
	default:
	}
	if !j.allowed() {
		closeJob()
		return
	}
	open := true
	opt := bui.ConfirmDialogOptions{ID: "file-conversion", Width: 460, Title: j.converter.Label + " (" + j.converter.PluginID + ")", Description: j.status.text}
	switch {
	case j.writing && j.status.text == "":
		opt.Description = fmt.Sprintf(theme.Tr("正在写入 %d / %d", "Writing %d / %d"), j.progress.Load(), len(j.status.preview.items))
		opt.ConfirmDisabled = true
		opt.Description += theme.Tr("。取消会保留已完成项。", ". Cancelling keeps completed files.")
	case j.status.preview != nil:
		opt.ConfirmLabel = theme.Tr("确认导入", "Import")
		opt.ConfirmDisabled = len(j.status.preview.items) == 0
	case j.status.text == "":
		opt.Description = theme.Tr("正在转换…", "Converting…")
		opt.ConfirmDisabled = true
	default:
		opt.CancelLabel = theme.Tr("关闭", "Close")
	}
	yes, no := bui.ConfirmDialog(c, &open, opt)
	if no {
		closeJob()
		if j.writing && j.status.preview != nil {
			w.RescanNotebook()
		}
		return
	}
	if !yes {
		return
	}
	if j.status.preview == nil {
		closeJob()
		return
	}
	preview := j.status.preview
	j.writing = true
	j.status.text = ""
	go func() {
		result := preview.write(j.root, func() bool { return j.allowed() && j.converter.AllowsFiles(j.root) }, func(n int) { j.progress.Store(int32(n)); w.RequestRedraw() })
		j.done <- conversionStatus{text: result}
		w.RequestRedraw()
	}()
}
