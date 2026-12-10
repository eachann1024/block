package files

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// SiblingVideos returns the videos just before and after path among the videos of its folder, in
// natural name order and wrapping around at both ends. Both are empty when path is the only video.
func SiblingVideos(path string) (prev, next string) {
	clean := filepath.Clean(path)
	dir, base := filepath.Dir(clean), filepath.Base(clean)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", ""
	}
	names := make([]string, 0, 16)
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") || !IsVideoPath(name) {
			continue
		}
		names = append(names, name)
	}
	if len(names) < 2 {
		return "", ""
	}
	slices.SortFunc(names, func(a, b string) int {
		if d := naturalCmp(a, b); d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
	i := slices.Index(names, base)
	if i < 0 {
		return "", ""
	}
	n := len(names)
	return filepath.Join(dir, names[(i-1+n)%n]), filepath.Join(dir, names[(i+1)%n])
}
