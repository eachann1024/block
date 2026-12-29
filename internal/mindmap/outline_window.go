package mindmap

import (
	"iter"
	"math"
	"sort"
	"strings"

	"block/internal/theme"

	"github.com/egoist/mygo/ui"
)

// The editable hierarchy (including focus, fold controls, guides and drop
// targets) stays intact. Replace offscreen runs of siblings by a single
// spacer of the same height rather than building thousands of text editors.
type outlineWindow struct {
	root        *Node
	width       float32
	fontEpoch   uint64
	rows        map[int]outlineMetric
	top, bottom float32
	source      string
	height      float32
	pins        [4]float32
	generation  uint64
	padding     float32
	branches    []outlineBranch
	readOnly    bool
	glass       bool
	dirty       bool
}

// Folding only changes the view, so it is not captured by LastSource.
type outlineBranch struct {
	node   *Node
	folded bool
}

type outlineMetric struct {
	y, height, subtree float32
	generation         uint64
}

func (v *outlineWindow) foldsChanged() bool {
	for _, branch := range v.branches {
		if branch.node.Folded != branch.folded {
			return true
		}
	}
	return false
}

// Each sibling spans its full subtree. Jump straight to the first one
// touching the viewport or a pinned editor, including its ancestors.
func (v *outlineWindow) skip(nodes []*Node) (int, float32) {
	if v == nil {
		return 0, 0
	}
	first := v.rows[nodes[0].ID]
	if first.generation != v.generation || (first.y <= v.bottom && first.y+first.subtree >= v.top) {
		return 0, 0
	}
	until := float32(math.MaxFloat32)
	if first.y < v.top {
		until = v.top
	}
	for _, y := range v.pins {
		if y >= first.y {
			until = min(until, y)
		}
	}
	if first.y+first.subtree >= until {
		return 0, 0
	}
	count := 1 + sort.Search(len(nodes)-1, func(i int) bool {
		m := v.rows[nodes[i+1].ID]
		return m.y+m.subtree >= until
	})
	last := v.rows[nodes[count-1].ID]
	return count, last.y + last.subtree - first.y
}

func (v *outlineWindow) visible(c *ui.Context, nodes []*Node, sections bool) iter.Seq2[int, *Node] {
	return func(yield func(int, *Node) bool) {
		for i := 0; i < len(nodes); {
			if count, height := v.skip(nodes[i:]); count > 0 {
				// The solid theme inserts a separate separator before each
				// subsequent topic, with a column gap on either side.
				if sections && !v.glass && i > 0 {
					height += theme.Space16 + theme.Space2
				}
				ui.Box(c).FillWidth().Height(height).Shrink(0)
				i += count
				continue
			}
			if !yield(i, nodes[i]) {
				return
			}
			i++
		}
	}
}

func (st *BlockState) outlineWindow(scr ui.Element, root *Node, sections []*Node, fullscreen, readOnly bool, padding float32) *outlineWindow {
	v := ui.Local(scr, "outline-window", func() outlineWindow { return outlineWindow{} })
	if (v.root != root || v.source != st.LastSource) && root.DescendantCount() < 64 {
		*v = outlineWindow{}
		return nil
	}
	b := scr.LayoutBounds()
	if b.H <= 0 {
		b.W, b.H = st.expectedCanvasSize(fullscreen)
	}
	glass := theme.GlassShellEnabled()
	if v.root != root || v.width != b.W || v.fontEpoch != theme.FontEpoch() || v.glass != glass || v.padding != padding {
		*v = outlineWindow{root: root, width: b.W, fontEpoch: theme.FontEpoch(), glass: glass, padding: padding, rows: make(map[int]outlineMetric), dirty: true}
	}
	if v.dirty || v.source != st.LastSource || v.readOnly != readOnly || v.foldsChanged() {
		v.source, v.readOnly, v.dirty = st.LastSource, readOnly, false
		v.generation++
		clear(v.branches)
		v.branches = v.branches[:0]
		y := padding
		for i, section := range sections {
			if i > 0 {
				if glass {
					y += theme.GlassGroupGap
				} else {
					y += theme.Space16 + 2*theme.Space2
				}
			}
			inset := float32(0)
			if glass {
				inset = theme.Space4 + .5
			}
			m := v.measure(section, y+inset, true)
			y += m.subtree
		}
		v.height = y
	}
	for i, id := range [...]int{st.OutlineFocusID, st.LinkNodeID, st.OutlineInsertNewlineID, st.OutlineRangeHead} {
		v.pins[i] = 0
		if m := v.rows[id]; id != 0 && m.generation == v.generation {
			v.pins[i] = m.y
		}
	}
	// A keyboard move may cross a spacer. Centre distant targets before
	// building the visible rows, without changing the fullscreen restore.
	if st.OutlineFocusPending && !st.OutlineFocusPreventScroll {
		target := v.rows[st.OutlineFocusID]
		if target.generation == v.generation && (target.y < st.OutlineScroll.Y || target.y+target.height > st.OutlineScroll.Y+b.H) {
			st.OutlineScroll.Y = max(0, target.y-(b.H-target.height)*.5)
		}
	}
	// Leave room for rapid wheel ticks, the title and a possible breadcrumb.
	overscan := max(8*theme.LineTitle, b.H*.35)
	scroll := min(st.OutlineScroll.Y, max(0, v.height-b.H))
	v.top = scroll - overscan
	v.bottom = scroll + b.H + overscan
	return v
}

// The initial estimate counts hard line breaks. As rows come into view
// use their wrapped height; never shape offscreen text just to measure it.
func (v *outlineWindow) measure(n *Node, y float32, title bool) outlineMetric {
	m := v.rows[n.ID]
	m.y = y
	if m.height <= 0 {
		lines := strings.Count(n.Text, "\n") + 1
		m.height = float32(min(200, lines))*theme.LineTitle + 2*theme.Space2
		if title {
			m.height = float32(min(20, lines))*theme.LineHeading + theme.Space2 + theme.Space8
		}
	}
	if !title && len(n.Children) > 0 {
		v.branches = append(v.branches, outlineBranch{n, n.Folded})
	}
	m.subtree = m.height
	m.generation = v.generation
	if title || !n.Folded {
		for i, ch := range n.Children {
			if title || i > 0 {
				m.subtree += theme.Space2
			}
			child := v.measure(ch, y+m.subtree, false)
			m.subtree += child.subtree
		}
	}
	if title {
		if len(n.Children) == 0 && !v.readOnly {
			m.subtree += theme.HeightChrome + theme.Space2
		}
		if v.glass {
			m.subtree += 2*theme.Space4 + 1 // GroupCardSurface includes two half-point borders.
		}
	}
	v.rows[n.ID] = m
	return m
}

func (v *outlineWindow) recordHeight(id int, row ui.Element) {
	if v == nil {
		return
	}
	if h := row.LayoutBounds().H; h > 0 {
		m := v.rows[id]
		if h != m.height {
			m.height = h
			v.rows[id] = m
			v.dirty = true
		}
	}
}
