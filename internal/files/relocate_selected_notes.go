package files

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"block/internal/theme"
)

// RelocateSelectedNoteLinks scans once for the whole batch. Resolve links in
// the original tree, then format them relative to each note's final location.
// A selection grants no permission to move assets or edit a nested notebook.
func RelocateSelectedNoteLinks(root string, moves []MovedPath, notebooks []string, ignored map[string]struct{}, writable func(string) bool) (RelocateResult, map[string][]string, error) {
	result := RelocateResult{RewrittenNotes: make(map[string]string)}
	updated := make(map[string][]string)
	oldPath, newPath := map[string]string{}, map[string]string{}
	names := make([]string, 0, len(moves))
	for _, m := range moves {
		names = append(names, filepath.Base(m.OldPath))
		oldPath[m.NewPath] = m.OldPath
		newPath[m.OldPath] = m.NewPath
	}
	nested := map[string]bool{}
	for _, nb := range notebooks {
		if nb != root {
			nested[filepath.Clean(nb)] = true
		}
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		return result, updated, err
	}
	incomplete := false
	err = filepath.WalkDir(root, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			incomplete = true
			return nil
		}
		if p == root {
			return nil
		}
		if d.IsDir() {
			_, skip := ignored[d.Name()]
			if nested[p] || skip || strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !IsMarkdown(p) || strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			incomplete = true
			return nil
		}
		text, fp, err := ReadNoteInRoot(root, rel, rootInfo, info)
		if err != nil || !utf8.ValidString(text) {
			incomplete = true
			return nil
		}
		oldDir, newDir := filepath.Dir(p), filepath.Dir(p)
		if old := oldPath[p]; old != "" {
			oldDir = filepath.Dir(old)
		} else if !mayLinkToSelection(text, names) {
			return nil
		}
		var edits []mdTextEdit
		touched := map[string]bool{}
		for _, ref := range scanMarkdownNoteRefs(text) {
			var next, target string
			if ref.kind == noteRefWiki {
				next, target = selectedWikiLink(root, oldDir, newDir, ref.raw, newPath)
				if next != "" && next != ref.raw {
					next = ref.wikiSpelling(text, next)
				}
			} else {
				kind := mdRefKind(ref.kind) // Both scanners use the same non-wiki span kinds.
				abs, part, suffix, ok := resolveLocalFileRef(oldDir, root, mdRefSpan{raw: ref.raw, kind: kind})
				if !ok {
					continue
				}
				target = newPath[abs]
				if target == "" {
					if oldDir == newDir || strings.HasPrefix(part, "/") {
						continue
					}
					target = abs
				}
				if strings.HasPrefix(part, "/") {
					slash, _ := filepath.Rel(root, target)
					next, _ = formatUpdatedNoteLinkRef(newDir, &noteBacklinkCtx{newRel: filepath.ToSlash(slash), newAbs: target}, part, suffix, ref.kind)
				} else {
					next, _, err = formatUpdatedRelativeRef(newDir, target, part, suffix, kind)
					if err != nil {
						return err
					}
				}
			}
			if next == "" || next == ref.raw {
				continue
			}
			edits = append(edits, mdTextEdit{start: ref.start, end: ref.end, val: next})
			if oldPath[target] != "" && target != p {
				touched[target] = true
			}
		}
		if len(edits) == 0 {
			return nil
		}
		if !writable(p) {
			incomplete = true
			return nil
		}
		content := applyReplacements(text, edits)
		if _, _, _, err = WriteNoteConditionalFingerprintInRoot(root, rel, content, fp, rootInfo, info); err != nil {
			incomplete = true
			return nil
		}
		result.RewrittenNotes[p] = content
		for target := range touched {
			updated[target] = append(updated[target], filepath.ToSlash(rel))
		}
		return nil
	})
	if incomplete || err != nil {
		err = errors.New(theme.Tr("部分链接未更新，请检查移动结果", "Some links could not be updated. Check the moved notes."))
	}
	return result, updated, err
}

// An unmoved note only needs a rewrite if it names a selected file.
// Wiki paths can omit the extension and escapes can split the filename,
// so always parse these cases. Moved notes need every relative link.
func mayLinkToSelection(text string, names []string) bool {
	if strings.Contains(text, "[[") || strings.ContainsAny(text, "%&\\") {
		return true
	}
	for _, name := range names {
		if strings.Contains(text, name) {
			return true
		}
	}
	return false
}

// Bare wiki names do not change on a move. Keep ambiguous suffixes intact.
func selectedWikiLink(root, oldDir, newDir, raw string, moves map[string]string) (string, string) {
	part, suffix := raw, ""
	if i := strings.IndexAny(raw, "#|"); i >= 0 {
		if i > 0 && raw[i-1] == '\\' {
			i--
		}
		part, suffix = raw[:i], raw[i:]
	}
	if !strings.Contains(part, "/") {
		return "", ""
	}
	relative := strings.HasPrefix(part, "./") || strings.HasPrefix(part, "../")
	base := root
	if relative {
		base = oldDir
	}
	abs := filepath.Join(base, filepath.FromSlash(part))
	if !isUnderDir(abs, root) {
		return "", ""
	}
	target := moves[abs]
	if target == "" && !IsMarkdown(abs) {
		target = moves[abs+".md"]
	}
	if target == "" {
		if !relative || oldDir == newDir {
			return "", ""
		}
		target = abs
	}
	dir := root
	if relative {
		dir = newDir
	}
	rel, err := filepath.Rel(dir, target)
	if err != nil {
		return "", ""
	}
	next := filepath.ToSlash(rel)
	if !IsMarkdown(part) {
		next = strings.TrimSuffix(next, markdownExtension(next))
	}
	if relative && !strings.HasPrefix(next, "../") {
		next = "./" + next
	}
	if strings.HasPrefix(part, "/") {
		next = "/" + next
	}
	return next + suffix, target
}
