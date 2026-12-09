package files

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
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

type movedNotePair struct {
	oldPath string
	newPath string
	oldDir  string
	newDir  string
	oldNB   string
	newNB   string
	text    string
	refs    []mdRefSpan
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
	var movedNotes []movedNotePair
	movedNoteNewSet := make(map[string]bool)
	movedStaticFiles := make(map[string]string) // oldAbs -> newAbs

	for _, m := range cleanMoves {
		if m.IsDir {
			_ = filepath.WalkDir(m.NewPath, func(p string, d os.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if d.IsDir() {
					if d.Name() == ".git" {
						return filepath.SkipDir
					}
					return nil
				}
				if !d.Type().IsRegular() {
					return nil
				}
				rel, rerr := filepath.Rel(m.NewPath, p)
				if rerr != nil {
					return nil
				}
				oldP := filepath.Clean(filepath.Join(m.OldPath, rel))
				newP := filepath.Clean(p)
				if IsMarkdown(newP) {
					movedNoteNewSet[newP] = true
					if filepath.Dir(oldP) != filepath.Dir(newP) {
						if pair, ok := loadMovedNotePair(oldP, newP, cleanRoots); ok {
							movedNotes = append(movedNotes, pair)
						}
					}
				} else if !copyOnly && oldP != newP {
					movedStaticFiles[oldP] = newP
				}
				return nil
			})
			continue
		}
		if IsMarkdown(m.NewPath) {
			movedNoteNewSet[m.NewPath] = true
			if filepath.Dir(m.OldPath) != filepath.Dir(m.NewPath) {
				if pair, ok := loadMovedNotePair(m.OldPath, m.NewPath, cleanRoots); ok {
					movedNotes = append(movedNotes, pair)
				}
			}
		} else if !copyOnly && m.OldPath != m.NewPath {
			if info, err := os.Stat(m.NewPath); err == nil && info.Mode().IsRegular() {
				movedStaticFiles[m.OldPath] = m.NewPath
			}
		}
	}

	// 2. Collect candidate source assets that may be relocated away from old locations,
	//    so we only scan unmoved notes for shared references when needed.
	candidateAssets := make(map[string]bool)
	candidateRoots := make(map[string]bool)
	for _, note := range movedNotes {
		for _, ref := range note.refs {
			oldAbs, _, _, ok := resolveLocalStaticRef(note.oldDir, note.oldNB, ref.raw)
			if !ok {
				continue
			}
			if _, wasMoved := mapPathThroughMoves(oldAbs, cleanMoves); wasMoved {
				continue
			}
			if !isRegularFile(oldAbs) {
				continue
			}
			if shouldFollowNote(oldAbs, note.oldDir, note.oldNB, note.newNB, assetsName) {
				candidateAssets[oldAbs] = true
				if note.oldNB != "" {
					candidateRoots[note.oldNB] = true
				} else if note.oldDir != "" {
					candidateRoots[note.oldDir] = true
				}
			}
		}
	}

	// 3. Determine which candidate assets are still referenced by unmoved notes.
	stillReferenced := make(map[string]bool)
	if !copyOnly && len(candidateAssets) > 0 {
		stillReferenced = findStillReferencedAssets(candidateAssets, candidateRoots, cleanRoots, movedNoteNewSet)
	}

	// 4. Relocate assets and rewrite moved notes.
	relocated := make(map[relocatedKey]string) // (dstDir, oldAbs) -> finalDstAbs
	pendingRemove := make(map[string]string)   // oldAbs -> owning oldDir (for safe empty-dir cleanup)
	protectedFiles := make(map[string]bool)    // final destinations that must never be deleted

	for _, note := range movedNotes {
		var edits []mdTextEdit
		for _, ref := range note.refs {
			oldAbs, origPathPart, suffix, ok := resolveLocalStaticRef(note.oldDir, note.oldNB, ref.raw)
			if !ok {
				continue
			}

			var finalAbs string
			if mapped, wasMoved := mapPathThroughMoves(oldAbs, cleanMoves); wasMoved {
				if !isRegularFile(mapped) {
					continue
				}
				finalAbs = mapped
			} else {
				if !isRegularFile(oldAbs) {
					continue
				}
				if shouldFollowNote(oldAbs, note.oldDir, note.oldNB, note.newNB, assetsName) {
					desiredDst := desiredAssetDestination(oldAbs, note.oldDir, note.newDir, assetsName)
					rKey := relocatedKey{dstDir: filepath.Dir(desiredDst), oldAbs: oldAbs}
					if existing, seen := relocated[rKey]; seen {
						finalAbs = existing
					} else {
						placed, copiedNew, err := placeAssetFile(oldAbs, desiredDst)
						if err != nil {
							LogWarnf("relocate asset failed %s -> %s: %v", oldAbs, desiredDst, err)
							continue
						}
						finalAbs = placed
						relocated[rKey] = finalAbs
						protectedFiles[filepath.Clean(finalAbs)] = true
						if copiedNew {
							res.RelocatedCount++
						}
						if !copyOnly && !stillReferenced[oldAbs] && filepath.Clean(finalAbs) != filepath.Clean(oldAbs) {
							if _, exists := pendingRemove[oldAbs]; !exists {
								pendingRemove[oldAbs] = note.oldDir
							}
						}
					}
				} else {
					// Shared non-asset file staying inside the same notebook:
					// keep file in place and recompute relative path from newDir.
					finalAbs = oldAbs
				}
			}

			nextRaw, changed := formatUpdatedRelativeRef(note.newDir, finalAbs, origPathPart, suffix, ref.kind)
			if changed && nextRaw != ref.raw {
				edits = append(edits, mdTextEdit{start: ref.start, end: ref.end, val: nextRaw})
			}
		}

		if len(edits) == 0 {
			continue
		}
		updated := applyReplacements(note.text, edits)
		if updated == note.text {
			continue
		}
		if _, err := WriteNoteAtomic(note.newPath, updated); err != nil {
			LogWarnf("rewrite moved note links failed %s: %v", note.newPath, err)
			continue
		}
		res.RewrittenNotes[note.newPath] = updated
	}

	// 5. Remove exclusively-owned source assets after every note has been processed,
	//    then prune now-empty asset subdirectories without touching normal folders.
	if !copyOnly && len(pendingRemove) > 0 {
		dirsToPrune := make(map[string]string) // dir -> stopBoundary
		for oldAbs, oldDir := range pendingRemove {
			cleanOld := filepath.Clean(oldAbs)
			if protectedFiles[cleanOld] {
				continue
			}
			if err := os.Remove(cleanOld); err != nil && !os.IsNotExist(err) {
				LogWarnf("remove relocated source asset failed %s: %v", cleanOld, err)
				continue
			}
			dirsToPrune[filepath.Dir(cleanOld)] = oldDir
		}
		for dir, stopDir := range dirsToPrune {
			pruneEmptyAssetDirs(dir, stopDir, cleanRoots, assetsName)
		}
	}

	// 6. If static files or folders containing static files were moved directly,
	//    update unmoved Markdown notes within the same notebook that point to them.
	if !copyOnly && len(movedStaticFiles) > 0 {
		updateUnmovedNotesForStaticMoves(movedStaticFiles, cleanRoots, movedNoteNewSet, &res)
	}

	return res
}

func loadMovedNotePair(oldP, newP string, cleanRoots []string) (movedNotePair, bool) {
	raw, err := os.ReadFile(newP)
	if err != nil {
		return movedNotePair{}, false
	}
	text := string(raw)
	refs := scanMarkdownLocalRefs(text)
	if len(refs) == 0 {
		return movedNotePair{}, false
	}
	return movedNotePair{
		oldPath: oldP,
		newPath: newP,
		oldDir:  filepath.Dir(oldP),
		newDir:  filepath.Dir(newP),
		oldNB:   findContainingRoot(oldP, cleanRoots),
		newNB:   findContainingRoot(newP, cleanRoots),
		text:    text,
		refs:    refs,
	}, true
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

func findStillReferencedAssets(
	candidates map[string]bool,
	scanRoots map[string]bool,
	allNotebookRoots []string,
	movedNoteNewSet map[string]bool,
) map[string]bool {
	referenced := make(map[string]bool)
	if len(candidates) == 0 {
		return referenced
	}

	// Build a fast substring needle set (filename and escaped filename) so we
	// only parse notes that can possibly reference a candidate asset.
	needleSet := make(map[string]bool, len(candidates)*2)
	for abs := range candidates {
		base := filepath.Base(abs)
		if base != "" {
			needleSet[base] = true
			if esc := url.PathEscape(base); esc != base {
				needleSet[esc] = true
			}
		}
	}
	needles := make([][]byte, 0, len(needleSet))
	for s := range needleSet {
		needles = append(needles, []byte(s))
	}

	visitedFiles := make(map[string]bool)
	for root := range scanRoots {
		if root == "" {
			continue
		}
		_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				name := d.Name()
				if name == ".git" || name == "node_modules" || (strings.HasPrefix(name, ".") && p != root) {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() || !IsMarkdown(p) {
				return nil
			}
			cleanP := filepath.Clean(p)
			if visitedFiles[cleanP] || movedNoteNewSet[cleanP] {
				return nil
			}
			visitedFiles[cleanP] = true

			raw, rerr := os.ReadFile(cleanP)
			if rerr != nil || !containsAnyNeedle(raw, needles) {
				return nil
			}
			noteDir := filepath.Dir(cleanP)
			noteNB := findContainingRoot(cleanP, allNotebookRoots)
			for _, ref := range scanMarkdownLocalRefs(string(raw)) {
				abs, _, _, ok := resolveLocalStaticRef(noteDir, noteNB, ref.raw)
				if ok && candidates[abs] {
					referenced[abs] = true
				}
			}
			return nil
		})
	}
	return referenced
}

func updateUnmovedNotesForStaticMoves(
	movedStatic map[string]string,
	cleanRoots []string,
	movedNoteNewSet map[string]bool,
	res *RelocateResult,
) {
	if len(movedStatic) == 0 {
		return
	}
	scanRoots := make(map[string]bool)
	needleSet := make(map[string]bool, len(movedStatic)*2)
	for oldAbs, newAbs := range movedStatic {
		oldNB := findContainingRoot(oldAbs, cleanRoots)
		newNB := findContainingRoot(newAbs, cleanRoots)
		if oldNB == "" || oldNB != newNB {
			continue
		}
		scanRoots[oldNB] = true
		base := filepath.Base(oldAbs)
		if base != "" {
			needleSet[base] = true
			if esc := url.PathEscape(base); esc != base {
				needleSet[esc] = true
			}
		}
	}
	if len(scanRoots) == 0 || len(needleSet) == 0 {
		return
	}
	needles := make([][]byte, 0, len(needleSet))
	for s := range needleSet {
		needles = append(needles, []byte(s))
	}

	visited := make(map[string]bool)
	for root := range scanRoots {
		_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				name := d.Name()
				if name == ".git" || name == "node_modules" || (strings.HasPrefix(name, ".") && p != root) {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() || !IsMarkdown(p) {
				return nil
			}
			cleanP := filepath.Clean(p)
			if visited[cleanP] || movedNoteNewSet[cleanP] {
				return nil
			}
			visited[cleanP] = true

			raw, rerr := os.ReadFile(cleanP)
			if rerr != nil || !containsAnyNeedle(raw, needles) {
				return nil
			}
			text := string(raw)
			noteDir := filepath.Dir(cleanP)
			noteNB := findContainingRoot(cleanP, cleanRoots)
			refs := scanMarkdownLocalRefs(text)
			if len(refs) == 0 {
				return nil
			}

			var edits []mdTextEdit
			for _, ref := range refs {
				oldAbs, origPathPart, suffix, ok := resolveLocalStaticRef(noteDir, noteNB, ref.raw)
				if !ok {
					continue
				}
				newAbs, movedHit := movedStatic[oldAbs]
				if !movedHit {
					continue
				}
				if findContainingRoot(newAbs, cleanRoots) != noteNB {
					continue
				}
				nextRaw, changed := formatUpdatedRelativeRef(noteDir, newAbs, origPathPart, suffix, ref.kind)
				if changed && nextRaw != ref.raw {
					edits = append(edits, mdTextEdit{start: ref.start, end: ref.end, val: nextRaw})
				}
			}
			if len(edits) == 0 {
				return nil
			}
			updated := applyReplacements(text, edits)
			if updated == text {
				return nil
			}
			if _, err := WriteNoteAtomic(cleanP, updated); err != nil {
				LogWarnf("rewrite note link after static move failed %s: %v", cleanP, err)
				return nil
			}
			res.RewrittenNotes[cleanP] = updated
			return nil
		})
	}
}

func containsAnyNeedle(raw []byte, needles [][]byte) bool {
	for _, n := range needles {
		if len(n) > 0 && bytes.Contains(raw, n) {
			return true
		}
	}
	return false
}

// placeAssetFile places srcAbs at desiredDst, deduplicating identical files and
// allocating a unique suffixed name when desiredDst already holds different data.
func placeAssetFile(srcAbs, desiredDst string) (string, bool, error) {
	cleanSrc := filepath.Clean(srcAbs)
	cleanDst := filepath.Clean(desiredDst)
	if cleanSrc == cleanDst {
		return cleanDst, false, nil
	}
	if err := os.MkdirAll(filepath.Dir(cleanDst), 0o755); err != nil {
		return "", false, err
	}

	info, err := os.Stat(cleanSrc)
	if err != nil {
		return "", false, err
	}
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
		if _, serr := os.Lstat(candidate); os.IsNotExist(serr) {
			if err := copySingleFile(cleanSrc, candidate, perm); err != nil {
				return "", false, err
			}
			return candidate, true, nil
		} else if serr != nil {
			return "", false, serr
		}
		if filesHaveSameContent(cleanSrc, candidate) {
			return candidate, false, nil
		}
		candidate = filepath.Join(dstDir, fmt.Sprintf("%s_%d%s", stem, n, ext))
	}
	return "", false, fmt.Errorf("too many colliding asset files for %s", base)
}

func filesHaveSameContent(a, b string) bool {
	ia, err := os.Stat(a)
	if err != nil || !ia.Mode().IsRegular() {
		return false
	}
	ib, err := os.Stat(b)
	if err != nil || !ib.Mode().IsRegular() {
		return false
	}
	if os.SameFile(ia, ib) {
		return true
	}
	if ia.Size() != ib.Size() {
		return false
	}
	ha, err := sha256File(a)
	if err != nil {
		return false
	}
	hb, err := sha256File(b)
	if err != nil {
		return false
	}
	return ha == hb
}

func sha256File(p string) ([32]byte, error) {
	var zero [32]byte
	f, err := os.Open(p)
	if err != nil {
		return zero, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return zero, err
	}
	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	return sum, nil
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
		entries, err := os.ReadDir(cur)
		if err != nil || len(entries) > 0 {
			break
		}
		if err := os.Remove(cur); err != nil {
			break
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
}

func resolveLocalStaticRef(noteDir, nbRoot, raw string) (absPath, pathPart, suffix string, ok bool) {
	trimmed := strings.TrimSpace(raw)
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

	// Markdown notes are cross-note links, not static assets to relocate.
	if IsMarkdown(candidate) {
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

func formatUpdatedRelativeRef(noteDir, targetAbs, origPathPart, suffix string, kind mdRefKind) (string, bool) {
	rel, err := filepath.Rel(noteDir, targetAbs)
	if err != nil {
		return "", false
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
			return "", false
		}
	}

	// Preserve leading "./" convention (also default to "./" when rewriting from
	// "../..." or root-relative "/..." so local paths match Block's "./assets/...").
	useDotSlash := strings.HasPrefix(origPathPart, "./") || strings.HasPrefix(origPathPart, "/") || strings.HasPrefix(origPathPart, "../")
	if useDotSlash && !strings.HasPrefix(relSlash, "../") && !strings.HasPrefix(relSlash, "./") {
		relSlash = "./" + relSlash
	}

	encoded := relSlash
	if kind == mdRefInline || kind == mdRefDef {
		encoded = encodeMarkdownDestPath(relSlash)
	}
	return encoded + suffix, true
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
	n := len(text)
	if n == 0 {
		return nil
	}
	var refs []mdRefSpan
	i := skipYAMLFrontmatter(text)

	inFence := false
	var fenceChar byte
	fenceLen := 0

	atLineStart := i == 0 || text[i-1] == '\n'

	for i < n {
		if atLineStart {
			lineEnd := i
			for lineEnd < n && text[lineEnd] != '\n' {
				lineEnd++
			}
			line := text[i:lineEnd]
			trimmed := strings.TrimRight(line, "\r")

			if fc, fl, ok := parseFenceLine(trimmed); ok {
				if !inFence {
					inFence = true
					fenceChar = fc
					fenceLen = fl
				} else if fc == fenceChar && fl >= fenceLen && strings.TrimSpace(strings.TrimLeft(strings.TrimLeft(trimmed, " "), string(fc))) == "" {
					inFence = false
				}
				i = lineEnd
				if i < n && text[i] == '\n' {
					i++
				}
				atLineStart = true
				continue
			}

			if inFence {
				i = lineEnd
				if i < n && text[i] == '\n' {
					i++
				}
				atLineStart = true
				continue
			}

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
			if i+1 < n {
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
					inner := scanMarkdownLocalRefs(text[labelStart:labelEnd])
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
			if attrSpans, nextPos, ok := parseHTMLMediaTag(text, i); ok {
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

func skipYAMLFrontmatter(text string) int {
	if !strings.HasPrefix(text, "---\n") && !strings.HasPrefix(text, "---\r\n") {
		return 0
	}
	pos := strings.IndexByte(text, '\n') + 1
	for pos < len(text) {
		end := pos
		for end < len(text) && text[end] != '\n' {
			end++
		}
		line := strings.TrimRight(text[pos:end], "\r")
		if line == "---" || line == "..." {
			if end < len(text) {
				return end + 1
			}
			return end
		}
		if end < len(text) {
			pos = end + 1
		} else {
			break
		}
	}
	return 0
}

func parseFenceLine(line string) (byte, int, bool) {
	i := 0
	for i < len(line) && i < 3 && line[i] == ' ' {
		i++
	}
	if i >= len(line) || (line[i] != '`' && line[i] != '~') {
		return 0, 0, false
	}
	ch := line[i]
	count := 0
	for i+count < len(line) && line[i+count] == ch {
		count++
	}
	if count < 3 {
		return 0, 0, false
	}
	if ch == '`' && strings.IndexByte(line[i+count:], '`') >= 0 {
		return 0, 0, false
	}
	return ch, count, true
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

// parseHTMLMediaTag parses HTML tags like <img src="..."> or <video src="..." poster="...">.
func parseHTMLMediaTag(text string, lt int) ([]mdRefSpan, int, bool) {
	n := len(text)
	i := lt + 1
	if i >= n {
		return nil, 0, false
	}
	tagStart := i
	for i < n && ((text[i] >= 'a' && text[i] <= 'z') || (text[i] >= 'A' && text[i] <= 'Z')) {
		i++
	}
	if i == tagStart || i >= n || !(text[i] == ' ' || text[i] == '\t' || text[i] == '\n' || text[i] == '\r') {
		return nil, 0, false
	}
	tag := strings.ToLower(text[tagStart:i])
	switch tag {
	case "img", "video", "audio", "source", "a", "embed", "object":
	default:
		return nil, 0, false
	}

	var spans []mdRefSpan
	for i < n {
		for i < n && (text[i] == ' ' || text[i] == '\t' || text[i] == '\n' || text[i] == '\r') {
			i++
		}
		if i >= n {
			return nil, 0, false
		}
		if text[i] == '>' {
			return spans, i + 1, len(spans) > 0
		}
		if text[i] == '/' && i+1 < n && text[i+1] == '>' {
			return spans, i + 2, len(spans) > 0
		}

		// Parse attribute name.
		attrStart := i
		for i < n && text[i] != '=' && text[i] != '>' && text[i] != ' ' && text[i] != '\t' && text[i] != '\n' && text[i] != '\r' {
			i++
		}
		attrName := strings.ToLower(text[attrStart:i])
		for i < n && (text[i] == ' ' || text[i] == '\t') {
			i++
		}
		if i >= n || text[i] != '=' {
			continue
		}
		i++ // skip '='
		for i < n && (text[i] == ' ' || text[i] == '\t') {
			i++
		}
		if i >= n {
			return nil, 0, false
		}
		var valStart, valEnd int
		if text[i] == '"' || text[i] == '\'' {
			quote := text[i]
			i++
			valStart = i
			for i < n && text[i] != quote {
				i++
			}
			if i >= n {
				return nil, 0, false
			}
			valEnd = i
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
