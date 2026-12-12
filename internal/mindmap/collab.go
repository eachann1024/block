package mindmap

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

type PeerSelection struct {
	Target string
	Color  ui.Color
}

// CollabTarget encodes zero-based topic and child indices in document order.
// Starting at Topics keeps the first path stable when a virtual root appears.
func (st *BlockState) CollabTarget() string {
	if st == nil || !st.lastHasFocus || st.Root == nil || st.View == ViewSource {
		return ""
	}
	primary, selected := st.SelectedID, st.SelectedIDs
	if st.View == ViewOutline {
		primary, selected = st.OutlineFocusID, st.outlineRangeSet
	} else if st.EditingID != 0 {
		primary, selected = st.EditingID, nil
	}
	if primary == 0 && len(selected) == 0 {
		return ""
	}
	var out strings.Builder
	var visit func([]*Node, []byte)
	visit = func(nodes []*Node, prefix []byte) {
		for i, n := range nodes {
			if len(selected) == 0 && out.Len() > 0 {
				return
			}
			path := strconv.AppendInt(prefix, int64(i), 10)
			if n.ID == primary || selected[n.ID] {
				if out.Len() == 0 {
					out.WriteString("mm:")
				} else {
					out.WriteByte(',')
				}
				out.Write(path)
			}
			if !n.Folded && len(n.Children) > 0 {
				visit(n.Children, append(path, '.'))
			}
		}
	}
	var buf [64]byte
	visit(Topics(st.Root), buf[:0])
	return out.String()
}

func resolvePeerSelections(root *Node, peers []PeerSelection) map[int][]ui.Color {
	if root == nil || len(peers) == 0 {
		return nil
	}
	topics := Topics(root)
	colors := make(map[int][]ui.Color)
	for _, peer := range peers {
		paths, ok := strings.CutPrefix(peer.Target, "mm:")
		if !ok {
			continue
		}
		for path := range strings.SplitSeq(paths, ",") {
			nodes := topics
			var n *Node
			for part := range strings.SplitSeq(path, ".") {
				i, err := strconv.ParseUint(part, 10, 31)
				if err != nil || int(i) >= len(nodes) {
					n = nil
					break
				}
				n = nodes[i]
				nodes = n.Children
			}
			if n != nil && len(colors[n.ID]) < 3 {
				colors[n.ID] = append(colors[n.ID], peer.Color)
			}
		}
	}
	return colors
}

// Expand around canvas nodes and inset within clipped outline rows.
func strokePeerSelections(p *ui.Painter, r ui.Rect, radius, step float32, colors []ui.Color) {
	for _, color := range colors {
		r.X -= step
		r.Y -= step
		r.W += 2 * step
		r.H += 2 * step
		if r.W <= 1 || r.H <= 1 {
			return
		}
		radius = max(0, radius+step)
		p.Stroke(r, color, radius, 1.5)
	}
}
