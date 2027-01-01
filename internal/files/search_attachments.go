package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"block/internal/model"
	"block/internal/theme"
)

// AttachmentIndex belongs to a single opted-in source in a single window.
// It never enters the shared notebook index, recent notes or on-disk caches.
type AttachmentIndex map[string]indexedAttachment

type indexedAttachment struct {
	info  os.FileInfo
	pages map[int]*indexedFile
	bytes int
}

type AttachmentPage struct {
	Page int    `json:"page"`
	Text string `json:"text"`
}

func (a indexedAttachment) matches(info os.FileInfo) bool {
	return a.info != nil && info != nil && !IsSymlinkOrReparseInfo(info) && os.SameFile(a.info, info) &&
		a.info.Size() == info.Size() && a.info.ModTime().Equal(info.ModTime())
}

// SearchTargetInfo applies the notebook filters also to paths supplied by a plugin.
func SearchTargetInfo(root *os.Root, rel string, opts ScanOptions) os.FileInfo {
	if !filepath.IsLocal(rel) || filepath.Clean(rel) != rel || strings.ContainsAny(rel, ":\x00") ||
		theme.IsSearchFolderIgnored(filepath.Join(root.Name(), rel)) {
		return nil
	}
	opts.ShowHidden = false
	var path string
	var info os.FileInfo
	for part := range strings.SplitSeq(rel, string(filepath.Separator)) {
		path = filepath.Join(path, part)
		var err error
		info, err = root.Lstat(path)
		if err != nil || strings.HasPrefix(part, ".") || IsSymlinkOrReparseInfo(info) || nativeEntryHidden(filepath.Join(root.Name(), path), info) {
			return nil
		}
		if path != rel && (!info.IsDir() || isIgnoredDir(part, opts)) {
			return nil
		}
	}
	if info == nil || !info.Mode().IsRegular() || isIgnoredFile(info.Name(), opts) {
		return nil
	}
	return info
}

func (idx AttachmentIndex) Current(root *os.Root, opts ScanOptions, target string) bool {
	opts.HideAssets = false
	for rel, a := range idx {
		if target != "" && rel != target {
			continue
		}
		if !a.matches(SearchTargetInfo(root, rel, opts)) {
			return false
		}
	}
	return true
}

type ExtractPages func(rel, version string, data []byte) ([]AttachmentPage, error)

// Refresh builds a new snapshot. A missing, changed or invalid file cannot
// keep results from the previous snapshot, even if extraction fails.
func (prev AttachmentIndex) Refresh(ctx context.Context, root *os.Root, opts ScanOptions, extensions []string, local func(string) bool, extract ExtractPages) (AttachmentIndex, error) {
	next := make(AttachmentIndex)
	opts.HideAssets = false
	opts.ShowHidden = false
	budget := 8 << 20
	pageBudget := 4096
	err := fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil || name == "." {
			return nil
		}
		if !local(name) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		rel := filepath.FromSlash(name)
		if d.IsDir() {
			if isIgnoredDir(d.Name(), opts) || strings.HasPrefix(d.Name(), ".") || strings.Count(name, "/") >= maxScanDepth || theme.IsSearchFolderIgnored(filepath.Join(root.Name(), rel)) {
				return fs.SkipDir
			}
			info, e := d.Info()
			if e != nil || IsSymlinkOrReparseInfo(info) || nativeEntryHidden(filepath.Join(root.Name(), rel), info) {
				return fs.SkipDir
			}
			return nil
		}
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".")
		if !slices.Contains(extensions, ext) {
			return nil
		}
		info := SearchTargetInfo(root, rel, opts)
		if info == nil || info.Size() > 8<<20 {
			return nil
		}
		a := prev[rel]
		if !a.matches(info) {
			file, actual, e := OpenRootRegularNonBlockNoFollow(root, rel)
			if e != nil {
				return nil
			}
			defer file.Close()
			a = indexedAttachment{info: info, pages: make(map[int]*indexedFile)}
			if !a.matches(actual) {
				return nil
			}
			raw, e := io.ReadAll(io.LimitReader(file, info.Size()+1))
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if e != nil || int64(len(raw)) != info.Size() {
				return nil
			}
			sum := sha256.Sum256(raw)
			pages, e := extract(name, hex.EncodeToString(sum[:]), raw)
			if e != nil {
				return e
			}
			if !a.matches(SearchTargetInfo(root, rel, opts)) || len(pages) > 512 {
				return nil
			}
			for _, p := range pages {
				if p.Page < 1 || p.Page > 100000 || (!IsPDFPath(rel) && p.Page != 1) || a.pages[p.Page] != nil || len(p.Text) > 256<<10 || strings.ContainsRune(p.Text, 0) {
					return nil
				}
				a.bytes += len(p.Text)
				if a.bytes > 1<<20 {
					return nil
				}
				f := buildIndexedFileFromBytes(filepath.Join(root.Name(), rel), "", "", filepath.Base(root.Name()), info.ModTime().UnixNano(), int64(len(p.Text)), []byte(p.Text), false)
				if !f.hasData {
					return nil
				}
				a.pages[p.Page] = f
			}
		}
		budget -= a.bytes
		pageBudget -= len(a.pages)
		if budget < 0 || pageBudget < 0 {
			return fs.SkipAll
		}
		next[rel] = a
		if len(next) >= 128 {
			return fs.SkipAll
		}
		return nil
	})
	return next, err
}

func (idx AttachmentIndex) Search(ctx context.Context, query string, limit int) []model.SearchHit {
	spec := compileSearchQuery(query)
	var hits []model.SearchHit
	for _, rel := range slices.Sorted(maps.Keys(idx)) {
		a := idx[rel]
		for _, page := range slices.Sorted(maps.Keys(a.pages)) {
			f := a.pages[page]
			h, ok, _, err := inspectIndexedFilePass1(ctx, f, spec, false, nil)
			if err == nil && !ok && f.mayMatchSlow(spec) {
				h, ok, err = inspectIndexedFilePass2(ctx, f, spec, false, nil, nil)
			}
			if err != nil || ctx.Err() != nil {
				return nil
			}
			if !ok {
				continue
			}
			h.hit.Title = filepath.Base(rel)
			h.hit.Page = page
			h.hit.Line, h.hit.Column = 0, 0
			hits = append(hits, h.hit)
			if len(hits) >= limit {
				return hits
			}
		}
	}
	return hits
}
