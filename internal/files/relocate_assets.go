package files

import (
	"cmp"
	"fmt"
	"html"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"block/internal/markdown/syntax"

	"golang.org/x/text/unicode/norm"
)

// MovedPath records a single file or directory that was moved or copied from
// OldPath to NewPath.
type MovedPath struct {
	OldPath string
	NewPath string
	IsDir   bool
}

// RelocateResult reports Markdown notes whose content was rewritten on disk
// after asset relocation, together with the count of relocated asset files.
type RelocateResult struct {
	RewrittenNotes map[string]string // clean absolute note path -> new markdown text
	RelocatedCount int
}

// RelocateMovedAssets keeps local static assets (images, videos, attachments)
// and their relative links intact after one or more files/folders are moved:
//   - Assets referenced by moved Markdown notes follow them into the destination
//     directory (moved when exclusively referenced, copied when other unmoved
//     notes still reference them).
//   - Relative links in moved notes are rewritten whenever an asset's relative
//     location or deduplicated filename changes.
//   - When static files or folders containing static files are moved directly,
//     unmoved Markdown notes in the same notebook have their relative references
//     updated to point to the new location.
func RelocateMovedAssets(moved []MovedPath, notebookRoots []string, assetsFolder string) RelocateResult {
	return relocateAssets(moved, notebookRoots, assetsFolder, false)
}

// RelocateCopiedAssets copies local static assets referenced by cross-directory
// copied Markdown notes into their new destination without removing any source
// files or touching uncopied notes.
func RelocateCopiedAssets(copied []MovedPath, notebookRoots []string, assetsFolder string) RelocateResult {
	return relocateAssets(copied, notebookRoots, assetsFolder, true)
}

type pendingAssetRemoval struct {
	path, oldDir string
	info         os.FileInfo
	destinations map[string]os.FileInfo
}

func openAssetParent(root, p string, create bool) (*os.Root, error) {
	if root == "" || !isUnderDir(p, root) {
		return nil, os.ErrInvalid
	}
	dir, err := openDirNoSymlinkAbs(root)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(root, filepath.Dir(p))
	if err != nil {
		dir.Close()
		return nil, err
	}
	if rel == "." {
		return dir, nil
	}
	if !create {
		defer dir.Close()
		return openRelDirNoSymlink(dir, rel)
	}
	for _, seg := range strings.Split(filepath.ToSlash(rel), "/") {
		next, err := ensureChildDirNoSymlink(dir, seg, 0o755)
		dir.Close()
		if err != nil {
			return nil, err
		}
		dir = next
	}
	return dir, nil
}

func (src pendingAssetRemoval) verifiedCopies(parent *os.Root, roots []string) bool {
	if len(src.destinations) == 0 || checkBatchSource(src.path, src.info) != nil {
		return false
	}
	_, sum, err := digestInDir(parent, filepath.Base(src.path), src.info)
	if err != nil {
		return false
	}
	for dst, info := range src.destinations {
		if checkBatchSource(dst, info) != nil {
			return false
		}
		dir, err := openAssetParent(findContainingRoot(dst, roots), dst, false)
		if err != nil {
			return false
		}
		_, got, err := digestInDir(dir, filepath.Base(dst), info)
		dir.Close()
		if err != nil || got != sum {
			return false
		}
	}
	// Recheck all identities after the potentially long reads.
	for dst, info := range src.destinations {
		if checkBatchSource(dst, info) != nil {
			return false
		}
	}
	return checkBatchSource(src.path, src.info) == nil
}

// Treat case and Unicode normalization aliases conservatively during cleanup.
func assetRemovalKey(p string) string {
	return norm.NFC.String(strings.ToLower(p))
}

type relocatedKey struct {
	dstDir string
	oldAbs string
}

func relocateAssets(moved []MovedPath, notebookRoots []string, assetsFolder string, copyOnly bool) RelocateResult {
	res := RelocateResult{
		RewrittenNotes: make(map[string]string),
	}
	if len(moved) == 0 {
		return res
	}
	assetsName := strings.TrimSpace(assetsFolder)
	if assetsName == "" {
		assetsName = "assets"
	}
	cleanMoves := normalizeMovedPaths(moved)
	cleanRoots := normalizeRoots(notebookRoots)

	// 1. Enumerate every moved/copied Markdown note whose directory actually changed,
	//    plus every moved non-Markdown static file (for updating unmoved notes).
	complete := len(cleanMoves) == len(moved)
	var movedNotes []MovedPath
	movedNoteNewSet := make(map[string]bool)
	movedStaticFiles := make(map[string]string) // oldAbs -> newAbs
	collect := func(oldPath, newPath string) {
		if IsMarkdown(newPath) {
			if filepath.Dir(oldPath) != filepath.Dir(newPath) {
				movedNoteNewSet[newPath] = true
				movedNotes = append(movedNotes, MovedPath{OldPath: oldPath, NewPath: newPath})
			}
		} else if !copyOnly && oldPath != newPath {
			movedStaticFiles[oldPath] = newPath
		}
	}

	for _, m := range cleanMoves {
		if m.IsDir {
			err := filepath.WalkDir(m.NewPath, func(p string, d os.DirEntry, err error) error {
				if err != nil {
					LogWarnf("scan moved folder failed %s: %v", p, err)
					complete = false
					return nil
				}
				if p == m.NewPath && !d.IsDir() {
					return os.ErrInvalid
				}
				if d.IsDir() {
					if d.Name() == ".git" {
						return filepath.SkipDir
					}
					return nil
				}
				if !d.Type().IsRegular() {
					if IsMarkdown(p) {
						complete = false
					}
					return nil
				}
				rel, err := filepath.Rel(m.NewPath, p)
				if err != nil {
					return err
				}
				collect(filepath.Join(m.OldPath, rel), p)
				return nil
			})
			if err != nil {
				LogWarnf("scan moved folder failed %s: %v", m.NewPath, err)
				complete = false
			}
			continue
		}
		if info, err := os.Lstat(m.NewPath); err != nil || !info.Mode().IsRegular() {
			complete = false
			continue
		}
		collect(m.OldPath, m.NewPath)
	}

	// 2. Copy first. Even an exclusive source must survive until all affected
	// notes have been read, rewritten and checked for remaining references.
	relocated := make(map[relocatedKey]string)
	pendingRemove := make(map[string]pendingAssetRemoval)
	protectedFiles := make(map[string]bool)
	scanRoots := make(map[string]bool)
	recordCopy := func(oldAbs, oldDir string, info os.FileInfo, finalAbs string) {
		key := assetRemovalKey(oldAbs)
		dst, err := os.Lstat(finalAbs)
		if err != nil || !dst.Mode().IsRegular() || dst.Size() != info.Size() || os.SameFile(info, dst) {
			protectedFiles[key] = true
			return
		}
		src, seen := pendingRemove[key]
		if !seen {
			covered := false
			for _, root := range cleanRoots {
				if isUnderDir(oldAbs, root) {
					scanRoots[root] = true
					covered = true
				}
			}
			if !covered {
				return
			}
			src = pendingAssetRemoval{oldAbs, oldDir, info, make(map[string]os.FileInfo)}
			pendingRemove[key] = src
		} else if src.path != oldAbs || !os.SameFile(src.info, info) {
			protectedFiles[key] = true
			return
		}
		src.destinations[finalAbs] = dst
	}
	for _, note := range movedNotes {
		oldDir, newDir := filepath.Dir(note.OldPath), filepath.Dir(note.NewPath)
		oldNB := findContainingRoot(note.OldPath, cleanRoots)
		newNB := findContainingRoot(note.NewPath, cleanRoots)
		text, fp, err := ReadNoteChecked(note.NewPath, nil)
		if err != nil {
			LogWarnf("read moved note failed %s: %v", note.NewPath, err)
			complete = false
			continue
		}
		var edits []mdTextEdit
		refs, ok := scanAssetProse(text, nil)
		if !ok {
			// Confirmed references can still be rewritten, but keep originals.
			complete = false
		}
		for _, ref := range refs {
			oldAbs, origPathPart, suffix, ok := resolveLocalStaticRef(oldDir, oldNB, ref)
			if !ok {
				continue
			}

			var finalAbs string
			if mapped, wasMoved := mapPathThroughMoves(oldAbs, cleanMoves); wasMoved {
				if !isRegularFile(mapped) {
					complete = false
					continue
				}
				finalAbs = mapped
			} else {
				info, err := os.Stat(oldAbs)
				if err != nil || !info.Mode().IsRegular() {
					if err != nil && !os.IsNotExist(err) {
						complete = false
					}
					continue
				}
				if shouldFollowNote(oldAbs, oldDir, oldNB, newNB, assetsName) {
					desiredDst := desiredAssetDestination(oldAbs, oldDir, newDir, assetsName)
					rKey := relocatedKey{dstDir: filepath.Dir(desiredDst), oldAbs: oldAbs}
					if existing, seen := relocated[rKey]; seen {
						finalAbs = existing
					} else {
						placed, copiedNew, err := placeAssetFile(cmp.Or(oldNB, oldDir), oldAbs, cmp.Or(newNB, newDir), desiredDst, info)
						if err != nil {
							complete = false
							LogWarnf("relocate asset failed %s -> %s: %v", oldAbs, desiredDst, err)
							continue
						}
						finalAbs = placed
						relocated[rKey] = finalAbs
						if copiedNew {
							res.RelocatedCount++
						}
						if !copyOnly && finalAbs != oldAbs {
							recordCopy(oldAbs, oldDir, info, finalAbs)
						}
					}
				} else {
					// Shared non-asset file staying inside the same notebook:
					// keep file in place and recompute relative path from newDir.
					finalAbs = oldAbs
				}
			}

			protectedFiles[assetRemovalKey(finalAbs)] = true
			nextRaw, changed, err := formatUpdatedRelativeRef(newDir, finalAbs, origPathPart, suffix, ref.kind)
			if err != nil {
				complete = false
				continue
			}
			if changed && nextRaw != ref.raw {
				edits = append(edits, mdTextEdit{start: ref.start, end: ref.end, val: nextRaw})
			}
		}

		if err := rewriteAssetLinks(note.NewPath, text, fp, edits, &res); err != nil {
			LogWarnf("rewrite moved note links failed %s: %v", note.NewPath, err)
			complete = false
		}
	}
	if copyOnly {
		return res
	}

	// 3. Scan once for shared assets and links to directly moved static files.
	for oldAbs, newAbs := range movedStaticFiles {
		protectedFiles[assetRemovalKey(newAbs)] = true
		if root := findContainingRoot(oldAbs, cleanRoots); root != "" && root == findContainingRoot(newAbs, cleanRoots) {
			scanRoots[root] = true
		}
	}
	if !scanAssetReferences(scanRoots, cleanRoots, movedNoteNewSet, movedStaticFiles, pendingRemove, &res) || !complete {
		return res
	}

	// 4. Verify every copy immediately before removing its source.
	dirsToPrune := make(map[string]string)
	for key, src := range pendingRemove {
		if protectedFiles[key] {
			continue
		}
		parent, err := openAssetParent(findContainingRoot(src.path, cleanRoots), src.path, false)
		if err != nil {
			continue
		}
		if !src.verifiedCopies(parent, cleanRoots) {
			parent.Close()
			continue
		}
		err = removeVerifiedEntryInRoot(parent, filepath.Base(src.path), src.info)
		parent.Close()
		if err != nil {
			LogWarnf("remove relocated source asset failed %s: %v", src.path, err)
			continue
		}
		dirsToPrune[filepath.Dir(src.path)] = src.oldDir
	}
	for dir, stopDir := range dirsToPrune {
		pruneEmptyAssetDirs(dir, stopDir, cleanRoots, assetsName)
	}
	return res
}

func rewriteAssetLinks(p, text string, fp int64, edits []mdTextEdit, res *RelocateResult) error {
	if len(edits) == 0 {
		return nil
	}
	// Scanner spans are in source order. Never publish a partial rewrite if
	// the replacement helper would have to skip an invalid or overlapping span.
	end := 0
	for _, edit := range edits {
		if edit.start < end || edit.end < edit.start || edit.end > len(text) {
			return os.ErrInvalid
		}
		end = edit.end
	}
	updated := applyReplacements(text, edits)
	if _, _, _, err := WriteNoteConditionalFingerprintChecked(p, updated, fp, nil); err != nil {
		return err
	}
	res.RewrittenNotes[p] = updated
	return nil
}

func normalizeMovedPaths(moved []MovedPath) []MovedPath {
	out := make([]MovedPath, 0, len(moved))
	for _, m := range moved {
		if strings.TrimSpace(m.OldPath) == "" || strings.TrimSpace(m.NewPath) == "" {
			continue
		}
		out = append(out, MovedPath{
			OldPath: filepath.Clean(m.OldPath),
			NewPath: filepath.Clean(m.NewPath),
			IsDir:   m.IsDir,
		})
	}
	return out
}

func normalizeRoots(roots []string) []string {
	seen := make(map[string]bool, len(roots))
	out := make([]string, 0, len(roots))
	for _, r := range roots {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		clean := filepath.Clean(r)
		if seen[clean] {
			continue
		}
		seen[clean] = true
		out = append(out, clean)
	}
	// Longest path first so nested notebook roots match the most specific root.
	sort.Slice(out, func(i, j int) bool {
		return len(out[i]) > len(out[j])
	})
	return out
}

func findContainingRoot(target string, roots []string) string {
	clean := filepath.Clean(target)
	for _, r := range roots {
		if clean == r || isUnderDir(clean, r) {
			return r
		}
	}
	return ""
}

func isUnderDir(target, dir string) bool {
	if target == "" || dir == "" {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(target))
	return err == nil && rel != "." && filepath.IsLocal(rel)
}

func mapPathThroughMoves(oldAbs string, moves []MovedPath) (string, bool) {
	clean := filepath.Clean(oldAbs)
	for _, m := range moves {
		if clean == m.OldPath {
			return m.NewPath, true
		}
		if m.IsDir && isUnderDir(clean, m.OldPath) {
			rel, err := filepath.Rel(m.OldPath, clean)
			if err == nil {
				return filepath.Clean(filepath.Join(m.NewPath, rel)), true
			}
		}
	}
	return "", false
}

func isRegularFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular()
}

func shouldFollowNote(oldAssetAbs, oldDir, oldNB, newNB, assetsName string) bool {
	if oldNB != newNB {
		return true
	}
	if filepath.Dir(filepath.Clean(oldAssetAbs)) == filepath.Clean(oldDir) {
		return true
	}
	return isInsideAssetsFolder(oldAssetAbs, oldNB, assetsName)
}

func isInsideAssetsFolder(fileAbs, nbRoot, assetsName string) bool {
	rel := fileAbs
	if nbRoot != "" {
		if r, err := filepath.Rel(nbRoot, fileAbs); err == nil && filepath.IsLocal(r) {
			rel = r
		}
	}
	parts := strings.Split(filepath.ToSlash(filepath.Dir(rel)), "/")
	for _, seg := range parts {
		if strings.EqualFold(seg, assetsName) || strings.EqualFold(seg, "assets") {
			return true
		}
	}
	return false
}

func desiredAssetDestination(oldAssetAbs, oldDir, newDir, assetsName string) string {
	cleanOld := filepath.Clean(oldAssetAbs)
	cleanOldDir := filepath.Clean(oldDir)
	if filepath.Dir(cleanOld) == cleanOldDir {
		return filepath.Clean(filepath.Join(newDir, filepath.Base(cleanOld)))
	}
	if isUnderDir(cleanOld, cleanOldDir) {
		if rel, err := filepath.Rel(cleanOldDir, cleanOld); err == nil && filepath.IsLocal(rel) {
			firstSeg := strings.SplitN(filepath.ToSlash(rel), "/", 2)[0]
			if strings.EqualFold(firstSeg, assetsName) || strings.EqualFold(firstSeg, "assets") {
				return filepath.Clean(filepath.Join(newDir, rel))
			}
		}
	}
	return filepath.Clean(filepath.Join(newDir, assetsName, filepath.Base(cleanOld)))
}

func scanAssetReferences(
	scanRoots map[string]bool,
	cleanRoots []string,
	movedNotes map[string]bool,
	movedStatic map[string]string,
	pending map[string]pendingAssetRemoval,
	res *RelocateResult,
) bool {
	complete := true
	visited := make(map[string]bool)
	// Walk parents first. A nested notebook skipped by a parent walk
	// (e.g. under a hidden directory) still needs its own scan.
	for _, root := range slices.Backward(cleanRoots) {
		if !scanRoots[root] {
			continue
		}
		err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				complete = false
				LogWarnf("scan asset references failed %s: %v", p, err)
				return nil
			}
			if d.IsDir() {
				if p != root && (d.Name() == "node_modules" || strings.HasPrefix(d.Name(), ".")) {
					return filepath.SkipDir
				}
				delete(scanRoots, p)
				return nil
			}
			if p == root {
				return os.ErrInvalid
			}
			if !IsMarkdown(p) || visited[p] || movedNotes[p] {
				return nil
			}
			if !d.Type().IsRegular() {
				complete = false
				return nil
			}
			visited[p] = true

			text, fp, err := ReadNoteChecked(p, nil)
			if err != nil {
				LogWarnf("read note for asset references failed %s: %v", p, err)
				complete = false
				return nil
			}
			dir := filepath.Dir(p)
			nb := findContainingRoot(p, cleanRoots)
			var edits []mdTextEdit
			var keep func(string)
			if len(pending) != 0 {
				keep = func(raw string) {
					if raw != "" {
						if abs, _, _, ok := resolveLocalStaticRef(dir, nb, mdRefSpan{raw: raw}); ok {
							delete(pending, assetRemovalKey(abs))
						}
					}
				}
			}
			refs, ok := scanAssetProse(text, keep)
			if !ok {
				// Confirmed references can still be rewritten, but keep originals.
				complete = false
			}
			for _, ref := range refs {
				oldAbs, origPathPart, suffix, ok := resolveLocalStaticRef(dir, nb, ref)
				if !ok {
					continue
				}
				delete(pending, assetRemovalKey(oldAbs))
				newAbs, moved := movedStatic[oldAbs]
				if !moved || nb == "" || findContainingRoot(newAbs, cleanRoots) != nb {
					continue
				}
				nextRaw, changed, err := formatUpdatedRelativeRef(dir, newAbs, origPathPart, suffix, ref.kind)
				if err != nil {
					complete = false
					continue
				}
				if changed && nextRaw != ref.raw {
					edits = append(edits, mdTextEdit{start: ref.start, end: ref.end, val: nextRaw})
				}
			}
			if err := rewriteAssetLinks(p, text, fp, edits, res); err != nil {
				LogWarnf("rewrite note link after static move failed %s: %v", p, err)
				complete = false
			}
			return nil
		})
		if err != nil {
			LogWarnf("scan asset references failed %s: %v", root, err)
			complete = false
		}
	}
	return complete && len(scanRoots) == 0
}

// placeAssetFile places srcAbs at desiredDst, deduplicating identical files and
// allocating a unique suffixed name when desiredDst already holds different data.
func placeAssetFile(srcRoot, srcAbs, dstRoot, desiredDst string, info os.FileInfo) (string, bool, error) {
	cleanSrc := filepath.Clean(srcAbs)
	cleanDst := filepath.Clean(desiredDst)
	if cleanSrc == cleanDst {
		return cleanDst, false, nil
	}
	src, err := openAssetParent(srcRoot, cleanSrc, false)
	if err != nil {
		return "", false, err
	}
	defer src.Close()
	srcName := filepath.Base(cleanSrc)
	if current, err := src.Lstat(srcName); err != nil || isSymlinkOrReparseInfo(current) || !os.SameFile(current, info) {
		return "", false, os.ErrInvalid
	}
	dst, err := openAssetParent(dstRoot, cleanDst, true)
	if err != nil {
		return "", false, err
	}
	defer dst.Close()

	perm := info.Mode().Perm()
	if perm == 0 {
		perm = 0o644
	}

	dstDir := filepath.Dir(cleanDst)
	base := filepath.Base(cleanDst)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)

	candidate := cleanDst
	for n := 2; n < 10000; n++ {
		name := filepath.Base(candidate)
		existing, serr := dst.Lstat(name)
		if os.IsNotExist(serr) {
			in, opened, err := OpenRootRegularNonBlockNoFollow(src, srcName)
			if err != nil {
				return "", false, err
			}
			defer in.Close()
			if !os.SameFile(info, opened) {
				return "", false, os.ErrInvalid
			}
			if err := copyNewFileIn(in, dst, name, perm); err != nil {
				return "", false, err
			}
			return candidate, true, nil
		} else if serr != nil {
			return "", false, serr
		}
		if existing.Mode().IsRegular() && !isSymlinkOrReparseInfo(existing) && info.Size() == existing.Size() {
			if os.SameFile(info, existing) {
				return candidate, false, nil
			}
			_, srcHash, err := digestInDir(src, srcName, info)
			if err != nil {
				return "", false, err
			}
			_, dstHash, err := digestInDir(dst, name, existing)
			if err != nil {
				return "", false, err
			}
			if srcHash == dstHash {
				return candidate, false, nil
			}
		}
		candidate = filepath.Join(dstDir, fmt.Sprintf("%s_%d%s", stem, n, ext))
	}
	return "", false, fmt.Errorf("too many colliding asset files for %s", base)
}

func pruneEmptyAssetDirs(dir, stopDir string, roots []string, assetsName string) {
	cur := filepath.Clean(dir)
	cleanStop := ""
	if stopDir != "" {
		cleanStop = filepath.Clean(stopDir)
	}
	rootSet := make(map[string]bool, len(roots))
	for _, r := range roots {
		rootSet[filepath.Clean(r)] = true
	}
	for cur != "" && cur != "." && cur != string(filepath.Separator) {
		if rootSet[cur] || (cleanStop != "" && cur == cleanStop) {
			break
		}
		base := filepath.Base(cur)
		allowPrune := strings.EqualFold(base, assetsName) || strings.EqualFold(base, "assets") ||
			isInsideAssetsFolder(filepath.Join(cur, "_"), cleanStop, assetsName)
		if !allowPrune {
			break
		}
		dir, err := openAssetParent(findContainingRoot(cur, roots), cur, false)
		if err != nil {
			break
		}
		info, err := dir.Lstat(base)
		if err != nil || !info.IsDir() || isSymlinkOrReparseInfo(info) {
			dir.Close()
			break
		}
		err = removeVerifiedEntryInRoot(dir, base, info)
		dir.Close()
		if err != nil {
			break
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
}

// NotebookAssetPath resolves the same references that are rewritten on
// move. The caller must check visibility and attachment type before opening.
func NotebookAssetPath(root, noteDir, ref string) (string, bool) {
	if root == "" || strings.Contains(ref, "\\") || strings.Contains(strings.ToLower(ref), "%5c") {
		return "", false
	}
	target, _, _, ok := resolveLocalStaticRef(noteDir, root, mdRefSpan{raw: ref})
	if !ok {
		return "", false
	}
	rel, err := filepath.Rel(root, target)
	return filepath.ToSlash(rel), err == nil && filepath.IsLocal(rel)
}

// OpenNotebookAsset walks from the notebook root without following symlinks.
func OpenNotebookAsset(root, rel string) (*os.File, os.FileInfo, error) {
	p := filepath.Join(root, filepath.FromSlash(rel))
	parent, err := openAssetParent(root, p, false)
	if err != nil {
		return nil, nil, err
	}
	defer parent.Close()
	name := filepath.Base(p)
	before, err := parent.Lstat(name)
	if err != nil || !before.Mode().IsRegular() || isSymlinkOrReparseInfo(before) {
		return nil, nil, os.ErrInvalid
	}
	f, info, err := OpenRootRegularNonBlockNoFollow(parent, name)
	if err == nil && !os.SameFile(before, info) {
		f.Close()
		return nil, nil, os.ErrInvalid
	}
	return f, info, err
}

func resolveLocalStaticRef(noteDir, nbRoot string, ref mdRefSpan) (absPath, pathPart, suffix string, ok bool) {
	absPath, pathPart, suffix, ok = resolveLocalFileRef(noteDir, nbRoot, ref)
	if IsMarkdown(absPath) {
		return "", "", "", false
	}
	return
}

func resolveLocalFileRef(noteDir, nbRoot string, ref mdRefSpan) (absPath, pathPart, suffix string, ok bool) {
	trimmed := strings.TrimSpace(ref.raw)
	if ref.kind == mdRefHTMLAttr {
		trimmed = html.UnescapeString(trimmed)
	}
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return "", "", "", false
	}
	pathPart = trimmed
	if idx := strings.IndexAny(trimmed, "?#"); idx >= 0 {
		pathPart = trimmed[:idx]
		suffix = trimmed[idx:]
	}
	if pathPart == "" {
		return "", "", "", false
	}
	if hasURIScheme(pathPart) || strings.HasPrefix(pathPart, "//") {
		return "", "", "", false
	}

	decoded := pathPart
	if u, err := url.PathUnescape(pathPart); err == nil {
		decoded = u
	}
	decoded = strings.ReplaceAll(decoded, `\`, "/")
	if decoded == "" || strings.HasPrefix(decoded, "//") || hasURIScheme(decoded) {
		return "", "", "", false
	}

	var candidate string
	if strings.HasPrefix(decoded, "/") {
		if nbRoot == "" {
			return "", "", "", false
		}
		candidate = filepath.Join(nbRoot, filepath.FromSlash(strings.TrimLeft(decoded, "/")))
	} else {
		if noteDir == "" {
			return "", "", "", false
		}
		candidate = filepath.Join(noteDir, filepath.FromSlash(decoded))
	}
	candidate = filepath.Clean(candidate)

	// Stay strictly confined inside the notebook root (or noteDir when unrooted).
	if nbRoot != "" {
		if !isUnderDir(candidate, nbRoot) {
			return "", "", "", false
		}
	} else if !isUnderDir(candidate, noteDir) {
		return "", "", "", false
	}

	return candidate, pathPart, suffix, true
}

func hasURIScheme(s string) bool {
	if strings.Contains(s, "://") {
		return true
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ':' {
			return i > 0
		}
		if c == '/' || c == '\\' || c == '?' || c == '#' {
			return false
		}
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '+' || c == '-' || c == '.') {
			return false
		}
	}
	return false
}

var escapeAssetPath = strings.NewReplacer("%", "%25", "?", "%3F", "#", "%23", "\"", "%22", "'", "%27")

func formatUpdatedRelativeRef(noteDir, targetAbs, origPathPart, suffix string, kind mdRefKind) (string, bool, error) {
	rel, err := filepath.Rel(noteDir, targetAbs)
	if err != nil {
		return "", false, err
	}
	relSlash := filepath.ToSlash(rel)

	// Check if the existing relative reference already resolves cleanly to targetAbs.
	if !strings.HasPrefix(origPathPart, "/") {
		origDecoded := origPathPart
		if u, uerr := url.PathUnescape(origPathPart); uerr == nil {
			origDecoded = u
		}
		origNorm := path.Clean(strings.ReplaceAll(origDecoded, `\`, "/"))
		if origNorm == path.Clean(relSlash) {
			return "", false, nil
		}
	}

	// Preserve leading "./" convention (also default to "./" when rewriting from
	// "../..." or root-relative "/..." so local paths match Block's "./assets/...").
	useDotSlash := strings.HasPrefix(origPathPart, "./") || strings.HasPrefix(origPathPart, "/") || strings.HasPrefix(origPathPart, "../")
	if useDotSlash && !strings.HasPrefix(relSlash, "../") && !strings.HasPrefix(relSlash, "./") {
		relSlash = "./" + relSlash
	}

	encoded := escapeAssetPath.Replace(relSlash)
	if kind == mdRefInline || kind == mdRefDef || kind == mdRefHTMLAttr {
		encoded = encodeMarkdownDestPath(encoded)
	}
	if kind == mdRefHTMLAttr {
		return html.EscapeString(encoded + suffix), true, nil
	}
	return encoded + suffix, true, nil
}

func encodeMarkdownDestPath(p string) string {
	var b strings.Builder
	b.Grow(len(p))
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case ' ':
			b.WriteString("%20")
		case '\t':
			b.WriteString("%09")
		case '(':
			b.WriteString("%28")
		case ')':
			b.WriteString("%29")
		case '<':
			b.WriteString("%3C")
		case '>':
			b.WriteString("%3E")
		default:
			b.WriteByte(p[i])
		}
	}
	return b.String()
}

type mdTextEdit struct {
	start int
	end   int
	val   string
}

func applyReplacements(text string, edits []mdTextEdit) string {
	sort.Slice(edits, func(i, j int) bool {
		return edits[i].start < edits[j].start
	})
	var b strings.Builder
	b.Grow(len(text))
	cursor := 0
	for _, e := range edits {
		if e.start < cursor || e.end < e.start || e.end > len(text) {
			continue
		}
		b.WriteString(text[cursor:e.start])
		b.WriteString(e.val)
		cursor = e.end
	}
	b.WriteString(text[cursor:])
	return b.String()
}

// --- Markdown local reference scanner (code-fence & inline-code aware) ---

type mdRefKind uint8

const (
	mdRefInline mdRefKind = iota
	mdRefInlineAngle
	mdRefDef
	mdRefDefAngle
	mdRefHTMLAttr
)

type mdRefSpan struct {
	start int
	end   int
	raw   string
	kind  mdRefKind
}

func scanMarkdownLocalRefs(text string) []mdRefSpan {
	refs, _ := scanAssetProse(text, nil)
	return refs
}

func scanAssetProse(text string, keep func(string)) ([]mdRefSpan, bool) {
	var refs []mdRefSpan
	ranges, ok := markdownProseRanges(text, keep)
	for _, r := range ranges {
		start, end := r.start, r.end
		first := len(refs)
		refs = r.scanLocalProse(text[start:end], refs)
		for j := first; j < len(refs); j++ {
			refs[j].start += start
			refs[j].end += start
		}
	}
	return refs, ok
}

func (r proseRange) scanLocalProse(text string, refs []mdRefSpan) []mdRefSpan {
	if r.targets != nil {
		for _, t := range r.targets {
			if t.Wiki == "" {
				refs = append(refs, t.span(text))
			}
		}
		return refs
	}
	n := len(text)
	atLineStart := true
	for i := 0; i < n; {
		if atLineStart {
			if span, nextPos, ok := parseMarkdownRefDef(text, i); ok {
				refs = append(refs, span)
				i = nextPos
				atLineStart = i > 0 && text[i-1] == '\n'
				continue
			}
			atLineStart = false
		}

		ch := text[i]
		switch ch {
		case '\n':
			i++
			atLineStart = true
		case '\\':
			if i+1 < n && text[i+1] != '\n' {
				i += 2
			} else {
				i++
			}
		case '`':
			// Skip inline code span.
			ticks := 0
			for i+ticks < n && text[i+ticks] == '`' {
				ticks++
			}
			closePos := findClosingBackticks(text, i+ticks, ticks)
			if closePos >= 0 {
				i = closePos
			} else {
				i += ticks
			}
		case '!':
			if i+1 < n && text[i+1] == '[' {
				if span, _, _, nextPos, ok := parseMarkdownInlineLink(text, i+1); ok {
					refs = append(refs, span)
					i = nextPos
					continue
				}
			}
			i++
		case '[':
			if span, labelStart, labelEnd, nextPos, ok := parseMarkdownInlineLink(text, i); ok {
				if labelEnd > labelStart {
					child := r
					child.start += labelStart
					inner := child.scanLocalProse(text[labelStart:labelEnd], nil)
					for _, in := range inner {
						in.start += labelStart
						in.end += labelStart
						refs = append(refs, in)
					}
				}
				refs = append(refs, span)
				i = nextPos
				continue
			}
			i++
		case '<':
			if strings.HasPrefix(text[i:], "<!--") {
				endRel := strings.Index(text[i+4:], "-->")
				if endRel < 0 {
					return refs
				}
				i += 4 + endRel + 3
				continue
			}
			if attrSpans, nextPos, ok := r.parseHTMLMediaTag(text, i); ok {
				refs = append(refs, attrSpans...)
				i = nextPos
				continue
			}
			i++
		default:
			i++
		}
	}
	return refs
}

// Keep byte offsets relative to the original text even when the first
// logical line starts after a UTF-8 BOM.
func markdownBodyStart(text string) int {
	body := strings.TrimPrefix(text, "\uFEFF")
	return len(text) - len(body) + skipYAMLFrontmatter(body)
}

func skipYAMLFrontmatter(text string) int {
	if !strings.HasPrefix(text, "---") {
		return 0
	}
	open, rest, ok := strings.Cut(text, "\n")
	if !ok || !syntax.IsFrontmatterOpen(open) {
		return 0
	}
	// Relocation also protects the legacy YAML end marker. Check the body
	// in both cases: horizontal rules alone do not make prose metadata.
	offset := 0
	for line := range strings.Lines(rest) {
		if syntax.IsFrontmatterClose(line) || strings.TrimRight(line, " \t\r\n") == "..." {
			if !syntax.LooksLikeFrontmatter(strings.Lines(rest[:offset])) {
				return 0
			}
			return len(text) - len(rest) + offset + len(line)
		}
		offset += len(line)
	}
	return 0
}

func findClosingBackticks(text string, start, ticks int) int {
	n := len(text)
	for j := start; j < n; {
		if text[j] == '`' {
			run := 0
			for j+run < n && text[j+run] == '`' {
				run++
			}
			if run == ticks {
				return j + run
			}
			j += run
			continue
		}
		j++
	}
	return -1
}

// parseMarkdownInlineLink parses [label](dest ...) starting at '['.
func parseMarkdownInlineLink(text string, openBracket int) (mdRefSpan, int, int, int, bool) {
	n := len(text)
	closeBracket := findMatchingBracket(text, openBracket)
	if closeBracket < 0 || closeBracket+1 >= n || text[closeBracket+1] != '(' {
		return mdRefSpan{}, 0, 0, 0, false
	}
	j := closeBracket + 2
	for j < n && (text[j] == ' ' || text[j] == '\t' || text[j] == '\n' || text[j] == '\r') {
		j++
	}
	if j >= n || text[j] == ')' {
		return mdRefSpan{}, 0, 0, 0, false
	}
	if text[j] == '<' {
		destStart := j + 1
		k := destStart
		for k < n && text[k] != '>' && text[k] != '\n' && text[k] != '\r' {
			if text[k] == '\\' && k+1 < n {
				k += 2
				continue
			}
			k++
		}
		if k >= n || text[k] != '>' {
			return mdRefSpan{}, 0, 0, 0, false
		}
		destEnd := k
		closeParen := findClosingLinkParen(text, k+1)
		if closeParen < 0 {
			return mdRefSpan{}, 0, 0, 0, false
		}
		return mdRefSpan{
			start: destStart,
			end:   destEnd,
			raw:   text[destStart:destEnd],
			kind:  mdRefInlineAngle,
		}, openBracket + 1, closeBracket, closeParen + 1, true
	}

	destStart := j
	depth := 0
	k := destStart
	for k < n {
		c := text[k]
		if c == '\\' && k+1 < n {
			k += 2
			continue
		}
		if c == '(' {
			depth++
			k++
			continue
		}
		if c == ')' {
			if depth == 0 {
				break
			}
			depth--
			k++
			continue
		}
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			break
		}
		k++
	}
	destEnd := k
	if destEnd <= destStart {
		return mdRefSpan{}, 0, 0, 0, false
	}
	closeParen := findClosingLinkParen(text, destEnd)
	if closeParen < 0 {
		return mdRefSpan{}, 0, 0, 0, false
	}
	return mdRefSpan{
		start: destStart,
		end:   destEnd,
		raw:   text[destStart:destEnd],
		kind:  mdRefInline,
	}, openBracket + 1, closeBracket, closeParen + 1, true
}

func findMatchingBracket(text string, open int) int {
	n := len(text)
	depth := 0
	for i := open; i < n; i++ {
		switch text[i] {
		case '\\':
			i++
		case '`':
			ticks := 0
			for i+ticks < n && text[i+ticks] == '`' {
				ticks++
			}
			if closePos := findClosingBackticks(text, i+ticks, ticks); closePos >= 0 {
				i = closePos - 1
			} else {
				i += ticks - 1
			}
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func findClosingLinkParen(text string, start int) int {
	n := len(text)
	i := start
	for i < n && (text[i] == ' ' || text[i] == '\t' || text[i] == '\n' || text[i] == '\r') {
		i++
	}
	if i < n && text[i] == ')' {
		return i
	}
	// Optional link title: "...", '...', or (...)
	if i < n && (text[i] == '"' || text[i] == '\'' || text[i] == '(') {
		endDelim := text[i]
		if endDelim == '(' {
			endDelim = ')'
		}
		i++
		for i < n {
			if text[i] == '\\' && i+1 < n {
				i += 2
				continue
			}
			if text[i] == endDelim {
				i++
				break
			}
			i++
		}
		for i < n && (text[i] == ' ' || text[i] == '\t' || text[i] == '\n' || text[i] == '\r') {
			i++
		}
		if i < n && text[i] == ')' {
			return i
		}
	}
	return -1
}

// parseMarkdownRefDef parses a line-start reference definition `[label]: dest`.
func parseMarkdownRefDef(text string, lineStart int) (mdRefSpan, int, bool) {
	n := len(text)
	i := lineStart
	for i < n && i-lineStart < 3 && text[i] == ' ' {
		i++
	}
	if i >= n || text[i] != '[' {
		return mdRefSpan{}, 0, false
	}
	closeB := -1
	for j := i + 1; j < n && text[j] != '\n'; j++ {
		if text[j] == '\\' && j+1 < n {
			j++
			continue
		}
		if text[j] == ']' {
			closeB = j
			break
		}
	}
	if closeB <= i+1 || closeB+1 >= n || text[closeB+1] != ':' {
		return mdRefSpan{}, 0, false
	}
	j := closeB + 2
	for j < n && (text[j] == ' ' || text[j] == '\t') {
		j++
	}
	if j < n && (text[j] == '\r' || text[j] == '\n') {
		if text[j] == '\r' && j+1 < n && text[j+1] == '\n' {
			j += 2
		} else {
			j++
		}
		for j < n && (text[j] == ' ' || text[j] == '\t') {
			j++
		}
	}
	if j >= n || text[j] == '\n' || text[j] == '\r' {
		return mdRefSpan{}, 0, false
	}
	if text[j] == '<' {
		destStart := j + 1
		k := destStart
		for k < n && text[k] != '>' && text[k] != '\n' && text[k] != '\r' {
			if text[k] == '\\' && k+1 < n {
				k += 2
				continue
			}
			k++
		}
		if k >= n || text[k] != '>' {
			return mdRefSpan{}, 0, false
		}
		endLine := k + 1
		for endLine < n && text[endLine] != '\n' {
			endLine++
		}
		if endLine < n {
			endLine++
		}
		return mdRefSpan{
			start: destStart,
			end:   k,
			raw:   text[destStart:k],
			kind:  mdRefDefAngle,
		}, endLine, true
	}
	destStart := j
	k := destStart
	for k < n && text[k] != ' ' && text[k] != '\t' && text[k] != '\n' && text[k] != '\r' {
		k++
	}
	if k <= destStart {
		return mdRefSpan{}, 0, false
	}
	endLine := k
	for endLine < n && text[endLine] != '\n' {
		endLine++
	}
	if endLine < n {
		endLine++
	}
	return mdRefSpan{
		start: destStart,
		end:   k,
		raw:   text[destStart:k],
		kind:  mdRefDef,
	}, endLine, true
}

// Only skip quote prefixes the editor consumed. A literal '>' on a
// following line still closes the tag. Offsets always refer to raw bytes.
func (r proseRange) htmlSpace(text string, i int) int {
	for i < len(text) {
		switch text[i] {
		case ' ', '\t', '\r':
			i++
		case '\n':
			i++
			if start := r.quotes[r.start+i] - r.start; start > i && start <= len(text) {
				i = start
			}
		default:
			return i
		}
	}
	return i
}

func hasHTMLMediaTag(text string) bool {
	for {
		lt := strings.IndexByte(text, '<')
		if lt < 0 {
			return false
		}
		if name, _ := htmlMediaName(text, lt); name != "" {
			return true
		}
		text = text[lt+1:]
	}
}

func htmlMediaName(text string, lt int) (string, int) {
	n := len(text)
	i := lt + 1
	if i >= n {
		return "", 0
	}
	tagStart := i
	for i < n && ((text[i] >= 'a' && text[i] <= 'z') || (text[i] >= 'A' && text[i] <= 'Z')) {
		i++
	}
	if i == tagStart || i >= n || !(text[i] == ' ' || text[i] == '\t' || text[i] == '\n' || text[i] == '\r') {
		return "", 0
	}
	tag := strings.ToLower(text[tagStart:i])
	switch tag {
	case "img", "video", "audio", "source", "a", "embed", "object":
		return tag, i
	default:
		return "", 0
	}
}

// parseHTMLMediaTag parses HTML tags like <img src="..."> or <video src="..." poster="...">.
func (r proseRange) parseHTMLMediaTag(text string, lt int) ([]mdRefSpan, int, bool) {
	n := len(text)
	tag, i := htmlMediaName(text, lt)
	if tag == "" {
		return nil, 0, false
	}
	var spans []mdRefSpan
	for i < n {
		i = r.htmlSpace(text, i)
		if i >= n {
			return nil, 0, false
		}
		if text[i] == '>' {
			// An opening anchor alone at the end of an independent
			// inline parse cannot attach its href to the next block.
			if tag == "a" && strings.TrimSpace(text[i+1:]) == "" {
				return nil, i + 1, true
			}
			// Even without a URL, alt and title are attribute text.
			return spans, i + 1, true
		}
		if text[i] == '/' && i+1 < n && text[i+1] == '>' {
			return spans, i + 2, true
		}

		attrStart := i
		for i < n && text[i] != '=' && text[i] != '>' && text[i] != ' ' && text[i] != '\t' && text[i] != '\n' && text[i] != '\r' {
			i++
		}
		attrName := strings.ToLower(text[attrStart:i])
		i = r.htmlSpace(text, i)
		if i >= n || text[i] != '=' {
			continue
		}
		i++ // skip '='
		i = r.htmlSpace(text, i)
		if i >= n {
			return nil, 0, false
		}
		var valStart, valEnd int
		if text[i] == '"' || text[i] == '\'' {
			quote := text[i]
			// Keep padding and container prefixes outside the replacement.
			i = r.htmlSpace(text, i+1)
			valStart, valEnd = i, i
			for i < n && text[i] != quote {
				i++
				valEnd = i
				i = r.htmlSpace(text, i)
			}
			if i >= n {
				return nil, 0, false
			}
			i++ // skip closing quote
		} else {
			valStart = i
			for i < n && text[i] != ' ' && text[i] != '\t' && text[i] != '\n' && text[i] != '\r' && text[i] != '>' {
				i++
			}
			valEnd = i
		}
		if valEnd > valStart && isTrackedHTMLAttr(tag, attrName) {
			spans = append(spans, mdRefSpan{
				start: valStart,
				end:   valEnd,
				raw:   text[valStart:valEnd],
				kind:  mdRefHTMLAttr,
			})
		}
	}
	return nil, 0, false
}

func isTrackedHTMLAttr(tag, attr string) bool {
	switch tag {
	case "img", "audio", "source", "embed":
		return attr == "src"
	case "video":
		return attr == "src" || attr == "poster"
	case "a":
		return attr == "href"
	case "object":
		return attr == "data"
	default:
		return false
	}
}
