package app

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"block/internal/files"
	"block/internal/media"
	"block/internal/model"
	"block/internal/plugins"
	"github.com/egoist/mygo/ui"
)

func (w *Workspace) convertImage(ctx context.Context, raw []byte, ext, path string) []byte {
	for _, v := range w.Plugins().Converters() {
		if v.Kind != "image" || v.Extension != ext {
			continue
		}
		// A cold engine may still be compiling. Bound editor latency independently.
		ctx, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
		defer cancel()
		done := make(chan []byte, 1)
		generation := w.notebookGeneration.Load()
		note := w.ActiveNotePath()
		raw := bytes.Clone(raw)
		go func() {
			if !v.AllowsFiles(note, path) {
				done <- nil
				return
			}
			out, _ := v.Run(ctx, plugins.Conversion{Files: []plugins.ConversionStream{{Path: path, Size: int64(len(raw)), Reader: bytes.NewReader(raw)}}})
			done <- out.Data
		}()
		select {
		case data := <-done:
			if generation == w.notebookGeneration.Load() && v.Enabled() {
				return data
			}
		case <-ctx.Done():
		}
		break
	}
	return nil
}

type thumbnailResult struct {
	key    string
	bitmap *ui.Bitmap
}
type thumbnailCache struct {
	ready      chan thumbnailResult
	generation uint64
	root       string
	revision   uint64
	entries    map[string]*ui.Bitmap
	pending    int
}

const thumbnailSize = 64

func (w *Workspace) fileThumbnailer(root string) func(model.FileEntry) *ui.Bitmap {
	sup := w.Plugins()
	if root == "" || sup == nil || root != sup.NotebookRoot() {
		return nil
	}
	rev := sup.ContributionRevision()
	generation := w.notebookGeneration.Load()
	cache := &w.thumbnails
	if cache.root != root || cache.revision != rev || cache.generation != generation {
		*cache = thumbnailCache{generation: generation, root: root, revision: rev, entries: make(map[string]*ui.Bitmap), ready: make(chan thumbnailResult, 2)}
	}
	ready := cache.ready
	for len(ready) > 0 {
		r := <-ready
		cache.pending--
		cache.entries[r.key] = r.bitmap
	}
	var formats map[string]plugins.Converter
	for _, v := range sup.Converters() {
		if v.Kind == "thumbnail" {
			if formats == nil {
				formats = make(map[string]plugins.Converter)
			}
			if _, ok := formats[v.Extension]; !ok {
				formats[v.Extension] = v
			}
		}
	}
	if len(formats) == 0 {
		return nil
	}
	return func(e model.FileEntry) *ui.Bitmap {
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(e.Path)), ".")
		v, ok := formats[ext]
		if !ok || e.Size <= 0 || e.Size > plugins.MaxConversionBytes || e.IsMarkdown || e.IsDir {
			return nil
		}
		version := fmt.Sprintf("%s-%d-%d", e.Identity, e.Size, e.ModNano)
		key := e.Path + "\x00" + version
		if !v.Enabled() {
			return nil
		}
		if b, ok := cache.entries[key]; ok {
			return b
		}
		if cache.pending >= 2 {
			return nil
		}
		if len(cache.entries) >= 256 {
			clear(cache.entries)
		}
		cache.pending++
		cache.entries[key] = nil
		go func() {
			var bitmap *ui.Bitmap
			if generation == w.notebookGeneration.Load() && v.Enabled() {
				bitmap = convertThumbnail(root, e, v)
			}
			ready <- thumbnailResult{key, bitmap}
			w.RequestRedraw()
		}()
		return nil
	}
}

func convertThumbnail(root string, e model.FileEntry, v plugins.Converter) *ui.Bitmap {
	rel, err := filepath.Rel(root, e.Path)
	if err != nil || !filepath.IsLocal(rel) || !v.AllowsFiles(e.Path) {
		return nil
	}
	ref := (&url.URL{Path: filepath.ToSlash(rel)}).EscapedPath()
	f, info, err := media.OpenLocal(root, ref, plugins.MaxConversionBytes)
	if err != nil {
		return nil
	}
	defer f.Close()
	if info.Size() != e.Size || info.ModTime().Unix() != e.ModUnix || e.ModNano != 0 && info.ModTime().UnixNano() != e.ModNano || e.Identity != "" && files.FileIdentityToken(info, f) != e.Identity {
		return nil
	}
	version := fmt.Sprintf("%d-%d", info.ModTime().UnixNano(), info.Size())
	out, err := v.Run(context.Background(), plugins.Conversion{Size: thumbnailSize, Version: version, Files: []plugins.ConversionStream{{Path: e.Path, Reader: f, Size: info.Size()}}})
	if err != nil {
		return nil
	}
	after, err := f.Stat()
	if err != nil || !info.ModTime().Equal(after.ModTime()) || info.Size() != after.Size() {
		return nil
	}
	cfg, format, err := media.ImageConfig(out.Data)
	if err != nil || cfg.Width > thumbnailSize || cfg.Height > thumbnailSize || format != "jpeg" && format != "png" {
		return nil
	}
	img, _, _, err := media.DecodeRaster(out.Data)
	if err != nil || !v.Enabled() {
		return nil
	}
	return ui.NewBitmap(img)
}
