package mindmap

import (
	"errors"
	"reflect"
	"slices"
	"strings"
)

// A zero NodeID appends a plain child. Moving an existing node retains all
// descendants and decorations. IDs always refer to the original snapshot.
type CanvasEdit struct {
	NodeID, ParentID int
	Text             string
}

func (st *BlockState) EditCanvasNodes(edits []CanvasEdit, cb Callbacks) error {
	if cb.ReadOnly || !st.CanChangeCanvas() || st.isInlineEditing() || st.LinkNodeID != 0 || st.SelectedID == 0 || len(edits) == 0 || len(edits) > 64 {
		return errors.New("mind map is busy or no nodes selected")
	}
	root := st.Root.Clone()
	index := map[int]*Node{}
	walkMap(root, func(n *Node) {
		if !n.Virtual {
			index[n.ID] = n
		}
	})
	selected := func(id int) bool { return id == st.SelectedID || st.SelectedIDs[id] }
	visible := map[int]bool{}
	st.CanvasNodes(func(id, _ int, _ string) bool { visible[id] = true; return true })
	next := st.NextID
	moved := map[int]bool{}
	for _, e := range edits {
		parent := index[e.ParentID]
		if parent == nil || !visible[e.ParentID] || parent.Folded {
			return errors.New("invalid or folded parent")
		}
		var n *Node
		if e.NodeID == 0 {
			if !selected(e.ParentID) || strings.TrimSpace(e.Text) == "" || strings.ContainsAny(e.Text, "\x00\r\n") || strings.Contains(e.Text, "<!--") || len(e.Text) > 4096 {
				return errors.New("expected a selected parent and a plain single-line title")
			}
			next++
			n = &Node{ID: next, Text: e.Text}
		} else {
			n = index[e.NodeID]
			if n == nil || !visible[e.NodeID] || !selected(e.NodeID) || moved[e.NodeID] || n.Parent == nil || n.Parent.Virtual || e.Text != "" || n.Parent == parent {
				return errors.New("expected a selected non-central node and a new parent")
			}
			// Check against the evolving copy, including earlier moves in this batch.
			for p := parent; p != nil; p = p.Parent {
				if p == n {
					return errors.New("mind map cycle")
				}
			}
			moved[e.NodeID] = true
			old := n.Parent
			i := slices.Index(old.Children, n)
			old.Children = slices.Delete(old.Children, i, i+1)
		}
		n.Parent = parent
		parent.Children = append(parent.Children, n)
	}
	src, ok := st.editedSheetSource(root)
	if !ok || src == st.sheetSource() {
		return errors.New("cannot preserve this mind map source or title")
	}
	st.pushUndo()
	st.Root, st.NextID = root, next
	st.scene = nil
	st.EnsureVisiblePending = true
	updateProgress(root)
	st.commitSheetSource(src, cb)
	return nil
}

// Reuse original lines, including future annotations, task markers and exact
// topic positions. Accept the edit only if parsing restores the intended tree.
func (st *BlockState) editedSheetSource(root *Node) (string, bool) {
	source := st.sheetSource()
	if st.joined(source) != st.LastSource {
		return "", false
	}
	type line struct {
		prefix, raw string
		depth       int
	}
	lines := map[int]line{}
	rest := source
	ok := true
	var capture func(*Node, int)
	capture = func(n *Node, depth int) {
		var before strings.Builder
		for {
			if rest == "" {
				ok = false
				return
			}
			var raw string
			raw, rest, _ = strings.Cut(rest, "\n")
			if strings.TrimSpace(raw) != "" {
				lines[n.ID] = line{before.String(), raw, depth}
				break
			}
			before.WriteString(raw + "\n")
		}
		for _, ch := range n.Children {
			capture(ch, depth+1)
		}
	}
	// A list-only source has an implicit central topic with no source line.
	implicit := false
	for line := range strings.Lines(source) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		_, _, implicit = parseListLine(line)
		break
	}
	if implicit {
		for _, child := range st.Root.Children {
			capture(child, 1)
		}
	} else {
		for _, topic := range Topics(st.Root) {
			capture(topic, 0)
		}
	}
	if !ok || strings.TrimSpace(rest) != "" {
		return "", false
	}
	var out strings.Builder
	var emit func(*Node, int)
	emit = func(n *Node, depth int) {
		if !ok || depth > 256 {
			ok = false
			return
		}
		if original, exists := lines[n.ID]; exists {
			out.WriteString(original.prefix)
			raw := original.raw
			if depth != original.depth {
				raw = strings.Repeat("  ", max(0, depth-1)) + strings.TrimLeft(raw, " \t")
			}
			out.WriteString(raw + "\n")
		} else {
			out.WriteString(strings.Repeat("  ", depth-1))
			writeNodeMarkdown(&out, "-", n)
		}
		for _, child := range n.Children {
			emit(child, depth+1)
		}
	}
	if implicit {
		for _, child := range root.Children {
			emit(child, 1)
		}
	} else {
		for _, topic := range Topics(root) {
			emit(topic, 0)
		}
	}
	if !ok {
		return "", false
	}
	out.WriteString(rest)
	result := out.String()
	if !strings.HasSuffix(source, "\n") {
		result = strings.TrimSuffix(result, "\n")
	}
	return result, sameCanvasTree(root, ParseMarkdown(result))
}

func sameCanvasTree(a, b *Node) bool {
	if a.Virtual != b.Virtual || a.Text != b.Text || a.Link != b.Link || a.HasPos != b.HasPos || a.PosX != b.PosX || a.PosY != b.PosY ||
		!reflect.DeepEqual(a.Task, b.Task) || !reflect.DeepEqual(a.Decor, b.Decor) || len(a.Children) != len(b.Children) {
		return false
	}
	for i, child := range a.Children {
		if !sameCanvasTree(child, b.Children[i]) {
			return false
		}
	}
	return true
}
