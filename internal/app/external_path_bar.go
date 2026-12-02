package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"block/internal/theme"
)

var (
	userHomeOnce sync.Once
	userHomeDir  string

	canonDirMu   sync.Mutex
	canonDirRaw  string
	canonDirReal string
)

func cachedUserHomeDir() string {
	userHomeOnce.Do(func() {
		if h, err := os.UserHomeDir(); err == nil && h != "" {
			userHomeDir = filepath.Clean(h)
		}
	})
	return userHomeDir
}

func canonicalNotebookDir(dir string) string {
	clean := filepath.Clean(dir)
	canonDirMu.Lock()
	defer canonDirMu.Unlock()
	if clean == canonDirRaw {
		return canonDirReal
	}
	realPath := clean
	if resolved, err := filepath.EvalSymlinks(clean); err == nil && resolved != "" {
		realPath = filepath.Clean(resolved)
	}
	canonDirRaw = clean
	canonDirReal = realPath
	return realPath
}

func pathInsideDir(cleanFile, cleanDir string) bool {
	if cleanFile == "" || cleanDir == "" {
		return false
	}
	rel, err := filepath.Rel(cleanDir, cleanFile)
	if err == nil && rel != "." && filepath.IsLocal(rel) {
		return true
	}
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		relLower, errLower := filepath.Rel(strings.ToLower(cleanDir), strings.ToLower(cleanFile))
		if errLower == nil && relLower != "." && filepath.IsLocal(relLower) {
			return true
		}
	}
	return false
}

// isExternalFile reports whether filePath lies outside the active notebook folder.
// Returns false for empty paths; returns true when no notebook folder is active.
func isExternalFile(filePath, notebookDir string) bool {
	if strings.TrimSpace(filePath) == "" {
		return false
	}
	if strings.TrimSpace(notebookDir) == "" {
		return true
	}
	cleanFile := filepath.Clean(filePath)
	cleanDir := filepath.Clean(notebookDir)
	if pathInsideDir(cleanFile, cleanDir) {
		return false
	}
	realDir := canonicalNotebookDir(cleanDir)
	if realDir != cleanDir && pathInsideDir(cleanFile, realDir) {
		return false
	}
	return true
}

// tabDirSuffixes returns a minimal disambiguating directory suffix for each tab
// whose display title collides with another open tab (e.g. "block" vs "~").
// Tabs with unique titles receive an empty suffix.
func tabDirSuffixes(tabs []string) map[string]string {
	groups := make(map[string][]string, len(tabs))
	for _, p := range tabs {
		if isDraftTabPath(p) {
			continue
		}
		title := tabTitle(p)
		groups[title] = append(groups[title], p)
	}
	out := make(map[string]string, len(tabs))
	home := cachedUserHomeDir()
	for _, group := range groups {
		if len(group) < 2 {
			continue
		}
		for depth := 1; depth <= 6; depth++ {
			counts := make(map[string]int, len(group))
			cand := make(map[string]string, len(group))
			for _, p := range group {
				s := dirSuffixAtDepth(p, home, depth)
				cand[p] = s
				counts[s]++
			}
			unique := true
			for _, p := range group {
				if counts[cand[p]] > 1 {
					unique = false
					break
				}
			}
			for _, p := range group {
				out[p] = cand[p]
			}
			if unique {
				break
			}
		}
	}
	return out
}

func dirSuffixAtDepth(absPath, home string, depth int) string {
	dir := filepath.Clean(filepath.Dir(absPath))
	if dir == "" || dir == "." {
		return ""
	}
	if home != "" {
		if dir == home || ((runtime.GOOS == "darwin" || runtime.GOOS == "windows") && strings.EqualFold(dir, home)) {
			return "~"
		}
	}
	var parts []string
	cur := dir
	for i := 0; i < depth; i++ {
		if home != "" && (cur == home || ((runtime.GOOS == "darwin" || runtime.GOOS == "windows") && strings.EqualFold(cur, home))) {
			parts = append([]string{"~"}, parts...)
			break
		}
		base := filepath.Base(cur)
		if base == "" || base == "." || base == string(filepath.Separator) {
			if len(parts) == 0 {
				if vol := filepath.VolumeName(cur); vol != "" {
					return vol
				}
				return "/"
			}
			break
		}
		parts = append([]string{base}, parts...)
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return strings.Join(parts, "/")
}

func openDirInShellLabel() string {
	if theme.IsMacOS() {
		return theme.Tr("在访达中打开", "Open in Finder")
	}
	return theme.Tr("在文件管理器中打开", "Open in File Manager")
}
