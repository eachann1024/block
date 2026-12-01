package app

import (
	"block/internal/model"
	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

type sidebarRowCacheKey struct {
	entriesPtr  *model.FileEntry
	entriesLen  int
	expandedCnt int
	expandedXor uint64
	expandedSum uint64
	revealRoot  string
}

func fnv1a64String(s string) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	h := uint64(offset64)
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= prime64
	}
	return h
}

// expandedDirsSignature computes an order-independent signature over the set of
// expanded directory paths. Because ExpandedDirs is mutated directly from other
// files, this lightweight O(|ExpandedDirs|) check guarantees cache invalidation
// without requiring callers to bump a version counter.
func expandedDirsSignature(expanded map[string]bool) (count int, xorHash, sumHash uint64) {
	for k, v := range expanded {
		if !v {
			continue
		}
		count++
		h := fnv1a64String(k)
		xorHash ^= h
		sumHash += h * 0x9e3779b97f4a7c15
	}
	return count, xorHash, sumHash
}

func makeSidebarRowCacheKey(entries []model.FileEntry, expanded map[string]bool, revealRoot string) sidebarRowCacheKey {
	var ptr *model.FileEntry
	if len(entries) > 0 {
		ptr = &entries[0]
	}
	cnt, xorH, sumH := expandedDirsSignature(expanded)
	return sidebarRowCacheKey{
		entriesPtr:  ptr,
		entriesLen:  len(entries),
		expandedCnt: cnt,
		expandedXor: xorH,
		expandedSum: sumH,
		revealRoot:  revealRoot,
	}
}

// syncFlatRows returns the cached flattened tree rows for entries, rebuilding
// only when the entries slice, ExpandedDirs set, or RevealRoot changes.
func (s *SidebarUIState) syncFlatRows(entries []model.FileEntry) []flatTreeRow {
	key := makeSidebarRowCacheKey(entries, s.ExpandedDirs, s.RevealRoot)
	if s.treeRowsValid && s.treeRowsKey == key {
		return s.treeRows
	}
	s.treeRowsKey = key
	s.treeRowsValid = true
	s.pinRowPath = ""
	s.pinRowIdx = -1

	if len(entries) == 0 {
		clear(s.treeRows)
		s.treeRows = s.treeRows[:0]
		return s.treeRows
	}

	rows := s.treeRows[:0]
	if cap(rows) < len(entries) {
		rows = make([]flatTreeRow, 0, len(entries))
	}
	flattenEntries(entries, 0, s.ExpandedDirs, &rows)
	if s.RevealRoot != "" {
		assignRevealOrder(rows, s.RevealRoot)
	}
	// Release oversized backing storage if the tree shrank significantly.
	if cap(rows)/2 > max(len(rows), 128) {
		shrunk := make([]flatTreeRow, len(rows))
		copy(shrunk, rows)
		rows = shrunk
	}
	s.treeRows = rows
	return rows
}

func (s *SidebarUIState) findFlatRowIndex(rows []flatTreeRow, path string) int {
	if path == "" {
		return -1
	}
	if s.pinRowPath == path && s.pinRowIdx >= 0 && s.pinRowIdx < len(rows) && rows[s.pinRowIdx].Entry.Path == path {
		return s.pinRowIdx
	}
	for i := range rows {
		if rows[i].Entry.Path == path {
			s.pinRowPath = path
			s.pinRowIdx = i
			return i
		}
	}
	return -1
}

// renderVirtualizedTreeRows renders the visible [firstIdx, lastIdx) window plus
// any pinned rows (active inline rename or drag-drop target) at their exact
// vertical offsets so focus and drag state survive scrolling on 100k-row trees.
func renderVirtualizedTreeRows(c *ui.Context, p SidebarProps, rows []flatTreeRow, firstIdx, lastIdx int, rowGap float32, treeFocus ui.Element, suppressHover bool, anyDragOver *bool) {
	var pins [2]int
	pinCount := 0
	addPin := func(path string) {
		if path == "" {
			return
		}
		idx := p.State.findFlatRowIndex(rows, path)
		if idx < 0 || (idx >= firstIdx && idx < lastIdx) {
			return
		}
		for i := 0; i < pinCount; i++ {
			if pins[i] == idx {
				return
			}
		}
		pins[pinCount] = idx
		pinCount++
	}
	addPin(p.State.RenamingPath)
	addPin(p.State.DropTargetPath)
	if pinCount == 2 && pins[0] > pins[1] {
		pins[0], pins[1] = pins[1], pins[0]
	}

	emitSpacer := func(key string, count int) {
		if count <= 0 {
			return
		}
		h := float32(count)*theme.TreeRowPitch - rowGap
		ui.Box(c.Key(key)).FillWidth().Height(max(h, 0))
	}

	cursor := 0
	for i := 0; i < pinCount; i++ {
		if pins[i] >= firstIdx {
			break
		}
		if i == 0 {
			emitSpacer("tree-virt-pin-top-0", pins[i]-cursor)
		} else {
			emitSpacer("tree-virt-pin-top-1", pins[i]-cursor)
		}
		if renderTreeRow(c, p, rows[pins[i]], treeFocus, suppressHover) {
			*anyDragOver = true
		}
		cursor = pins[i] + 1
	}

	emitSpacer("tree-virt-top", firstIdx-cursor)
	for i := firstIdx; i < lastIdx; i++ {
		if renderTreeRow(c, p, rows[i], treeFocus, suppressHover) {
			*anyDragOver = true
		}
	}
	cursor = lastIdx

	for i := 0; i < pinCount; i++ {
		if pins[i] < lastIdx {
			continue
		}
		if i == 0 {
			emitSpacer("tree-virt-pin-bot-0", pins[i]-cursor)
		} else {
			emitSpacer("tree-virt-pin-bot-1", pins[i]-cursor)
		}
		if renderTreeRow(c, p, rows[pins[i]], treeFocus, suppressHover) {
			*anyDragOver = true
		}
		cursor = pins[i] + 1
	}

	emitSpacer("tree-virt-bot", len(rows)-cursor)
}
