package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"block/internal/editor"
	"block/internal/files"
	"block/internal/markdown"
	"block/internal/media"
	"block/internal/model"
	"block/internal/plugins"
	"block/internal/theme"
)

type importItem struct {
	name string
	data []byte
}
type importPreview struct {
	rootInfo    os.FileInfo
	items       []importItem
	description string
}

func validImportName(name string, attachment bool) bool {
	if name == "" || len(name) > 200 || strings.TrimSpace(name) != name || strings.HasPrefix(name, ".") || !filepath.IsLocal(name) || strings.ContainsAny(name, `/\:*?"<>|`) || strings.ContainsFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) {
		return false
	}
	ext := strings.ToLower(filepath.Ext(name))
	if !attachment {
		return ext == ".md"
	}
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".pdf", ".mp3", ".mp4", ".wav", ".txt", ".csv", ".ogg", ".mov", ".webm":
		return true
	}
	return false
}

func previewImport(root string, info os.FileInfo, out plugins.ConversionResult) (*importPreview, error) {
	if len(out.Documents)+len(out.Attachments) == 0 {
		return nil, os.ErrInvalid
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	p := &importPreview{rootInfo: info}
	seen := map[string]bool{}
	var lines []string
	add := func(name string, data []byte, attachment bool) {
		if !validImportName(name, attachment) || len(data) == 0 {
			lines = append(lines, fmt.Sprintf(theme.Tr("跳过第 %d 项，名称、类型或内容无效", "Skipped item %d (invalid name, type or content)"), len(lines)+1))
			return
		}
		key := strings.ToLower(name)
		if _, err := dir.Lstat(name); !errors.Is(err, os.ErrNotExist) || seen[key] {
			lines = append(lines, theme.Tr("跳过重名或无法访问的文件 ", "Skipped existing or inaccessible file ")+name)
			return
		}
		seen[key] = true
		p.items = append(p.items, importItem{name, data})
		lines = append(lines, fmt.Sprintf("%s (%d B)", name, len(data)))
	}
	for _, a := range out.Attachments {
		add(a.Name, a.Data, true)
	}
	for _, d := range out.Documents {
		add(d.Name, []byte(d.Markdown), false)
	}
	for _, warning := range out.Warnings {
		if len(warning) > 1024 {
			return nil, os.ErrInvalid
		}
		lines = append(lines, theme.Tr("插件警告 ", "Plugin warning ")+strings.Join(strings.Fields(warning), " "))
	}
	p.description = fmt.Sprintf(theme.Tr("在「%s」中新建 %d 个文件。已有文件保持不变。", "In %s, create %d files. Existing files will be kept."), filepath.Base(root), len(p.items)) + "\n" + strings.Join(lines, "\n")
	return p, nil
}

// An empty expected hash means create-only. Reopen through the same root
// without following symlinks and verify every byte, including the last line.
func createConvertedFile(root string, expected os.FileInfo, name string, data []byte) error {
	if len(data) == 0 || name == "." || !filepath.IsLocal(name) || filepath.Base(name) != name {
		return os.ErrInvalid
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	if expected != nil {
		info, err := dir.Stat(".")
		if err != nil || !os.SameFile(info, expected) {
			return os.ErrInvalid
		}
	}
	empty := ""
	written, err := files.WriteNoteConditionalAt(dir, name, string(data), &empty, os.ErrExist)
	if err != nil {
		return err
	}
	if !written {
		return os.ErrExist
	}
	f, _, err := files.OpenRootRegularNonBlockNoFollow(dir, name)
	if err != nil {
		return err
	}
	defer f.Close()
	check, err := io.ReadAll(io.LimitReader(f, int64(len(data))+1))
	if err != nil || !bytes.Equal(check, data) {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func (p *importPreview) write(root string, allowed func() bool, progress func(int)) string {
	var failed []string
	count := 0
	for i, it := range p.items {
		if !allowed() {
			break
		}
		if err := createConvertedFile(root, p.rootInfo, it.name, it.data); err != nil {
			failed = append(failed, it.name)
		} else {
			count++
		}
		progress(i + 1)
	}
	result := fmt.Sprintf(theme.Tr("已导入 %d / %d", "Imported %d of %d"), count, len(p.items))
	if len(failed) > 0 {
		result += "\n" + theme.Tr("失败项", "Failed files") + "\n" + strings.Join(failed, "\n")
	}
	return result
}

// Keep note-local absolute paths and file URLs under the original media
// policy. For references rewritten by a move, use the relocation resolver.
func exportAssetPath(root, dir, ref string) (string, bool) {
	if local, err := media.RelativePath(dir, ref); err == nil && !strings.ContainsAny(ref, "?#") {
		rel, err := filepath.Rel(root, filepath.Join(dir, local))
		return filepath.ToSlash(rel), err == nil && !files.IsMarkdown(local)
	}
	return files.NotebookAssetPath(root, dir, ref)
}

func convertExport(ctx context.Context, v plugins.Converter, doc *model.Doc, note string) ([]byte, error) {
	root, notebooks, ok := v.ExportScope()
	if !ok || !v.AllowsFiles(note) {
		return nil, os.ErrPermission
	}
	dir := filepath.Dir(note)
	if root == "" {
		// Standalone notes never inherit access to their parent directories.
		root = dir
	} else {
		rel, err := filepath.Rel(root, note)
		if err != nil || !plugins.WorkspaceTargetAvailable(root, filepath.ToSlash(rel), notebooks) {
			return nil, os.ErrPermission
		}
	}
	in := plugins.Conversion{Markdown: markdown.SerializeMarkdown(doc)}
	seen := make(map[string]bool)
	var opened []*os.File
	var versions []os.FileInfo
	defer func() {
		for _, f := range opened {
			f.Close()
		}
	}()
	var failure error
	add := func(ref string, link bool) {
		if ref == "" || seen[ref] || failure != nil || ctx.Err() != nil {
			return
		}
		rel, ok := exportAssetPath(root, dir, ref)
		if !ok || !plugins.WorkspaceLocal(root, rel, notebooks) {
			return
		}
		// Only explicit media and Block attachment links are part of the snapshot.
		if !strings.Contains("/"+rel, "/assets/") && (link || !editor.IsSupportedImagePath(rel) && !editor.IsSupportedVideoPath(rel)) {
			return
		}
		if len(opened) >= 64 {
			failure = os.ErrInvalid
			return
		}
		path := filepath.Join(root, filepath.FromSlash(rel))
		if !v.AllowsFiles(path) {
			failure = os.ErrPermission
			return
		}
		f, info, err := files.OpenNotebookAsset(root, rel)
		if err != nil {
			failure = err
			return
		}
		opened = append(opened, f)
		versions = append(versions, info)
		seen[ref] = true
		in.Files = append(in.Files, plugins.ConversionStream{Path: path, Name: ref, Size: info.Size(), Reader: f})
	}
	spans := func(spans []model.Span) {
		for _, s := range spans {
			add(s.ImageSrc, false)
			add(s.Link, true)
		}
	}
	for _, b := range doc.Blocks {
		add(b.ImageSrc, false)
		add(b.ImagePoster, false)
		spans(b.Spans)
		if b.Table != nil {
			for _, row := range b.Table.Rows {
				for _, cell := range row {
					spans(cell.Spans)
				}
			}
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if failure != nil {
		return nil, failure
	}
	out, err := v.Run(ctx, in)
	if err != nil || len(out.Data) == 0 {
		return nil, os.ErrInvalid
	}
	for i, f := range opened {
		after, err := f.Stat()
		if err != nil || after.Size() != versions[i].Size() || !after.ModTime().Equal(versions[i].ModTime()) {
			return nil, os.ErrInvalid
		}
	}
	if !v.Enabled() {
		return nil, os.ErrPermission
	}
	return out.Data, nil
}
