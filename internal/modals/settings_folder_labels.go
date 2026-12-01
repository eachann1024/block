package modals

import (
	"path/filepath"
	"strings"
)

// searchIgnoreLabels returns display labels for ignored search folders, matching
// folders in length and order. Notebooks start with their own name and nested
// folders start with "parent / name"; colliding distinct paths add parent
// segments until unique or root is reached.
func searchIgnoreLabels(folders, notebooks []string) []string {
	if len(folders) == 0 {
		return nil
	}

	nbSet := make(map[string]struct{}, len(notebooks))
	for _, nb := range notebooks {
		nbSet[filepath.Clean(nb)] = struct{}{}
	}

	cleans := make([]string, len(folders))
	chains := make([][]string, len(folders))
	depths := make([]int, len(folders))
	for i, folder := range folders {
		clean := filepath.Clean(folder)
		cleans[i] = clean
		chains[i] = folderPathChain(clean)
		depth := 2
		if _, isNB := nbSet[clean]; isNB {
			depth = 1
		}
		if depth > len(chains[i]) {
			depth = len(chains[i])
		}
		depths[i] = depth
	}

	labels := make([]string, len(folders))
	for {
		groups := make(map[string][]int, len(folders))
		for i := range folders {
			lbl := formatFolderChain(chains[i], depths[i])
			labels[i] = lbl
			groups[lbl] = append(groups[lbl], i)
		}

		changed := false
		for _, idxs := range groups {
			if len(idxs) < 2 || !hasDistinctPaths(cleans, idxs) {
				continue
			}
			for _, idx := range idxs {
				if depths[idx] < len(chains[idx]) {
					depths[idx]++
					changed = true
				}
			}
		}
		if !changed {
			break
		}
	}
	return labels
}

// folderPathChain splits a cleaned path into leaf-first segments up to its root.
func folderPathChain(clean string) []string {
	var segs []string
	cur := clean
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			segs = append(segs, cur)
			break
		}
		segs = append(segs, filepath.Base(cur))
		cur = parent
	}
	return segs
}

func formatFolderChain(chain []string, depth int) string {
	if depth <= 0 || len(chain) == 0 {
		return ""
	}
	if depth > len(chain) {
		depth = len(chain)
	}
	parts := make([]string, depth)
	for i := 0; i < depth; i++ {
		parts[i] = chain[depth-1-i]
	}
	return strings.Join(parts, " / ")
}

func hasDistinctPaths(cleans []string, idxs []int) bool {
	first := cleans[idxs[0]]
	for _, idx := range idxs[1:] {
		if cleans[idx] != first {
			return true
		}
	}
	return false
}
