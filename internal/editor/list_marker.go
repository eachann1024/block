package editor

import (
	"fmt"
	"slices"
	"strconv"

	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

const (
	listMarkerGap           = theme.Space4
	listGuideWidth  float32 = 1
	listNumberScale         = 0.84
	listMaxScan             = 256
)

type listCtx struct {
	Number          int
	AncestorIndents []int
	HasSelfGuide    bool
}

type frameBlockMeta struct {
	Hidden      bool
	PrevVisible *model.Block
	List        listCtx
}

type foldFrameEntry struct {
	level     int
	tailStart int
}

type ancStackEntry struct {
	idx         int
	lastDescIdx int
	indent      int
}

type listGuideUIKey struct {
	id  model.BlockID
	idx int
}

type listSelfGuideUIKey struct {
	id model.BlockID
}

func isPlainEmptyListBridgeBlock(b *model.Block) bool {
	return b.Kind == model.BlockParagraph && b.Indent == 0 && b.QuoteDepth == 0 && len(b.Spans) == 0
}

func ancFitsLeftOfBlock(indent int, b *model.Block) bool {
	// Indentation beyond the last displayed column cannot fit another guide.
	return indent < min(b.Indent, 12)
}

// prepareFrameBlocks computes fold visibility, previous visible sibling, and list
// numbering/guide ancestors for every block, cached by docRev + fold/drag state
// so scrolling frames do zero recomputation.
func (s *Session) prepareFrameBlocks() []frameBlockMeta {
	if s.doc == nil || len(s.doc.Blocks) == 0 {
		return nil
	}
	blocks := s.doc.Blocks
	n := len(blocks)
	foldSig := s.foldFingerprint()
	dragKey := s.currentDragVirtKey()
	if len(s.frameBlocks) == n &&
		s.frameBlocksRev == s.docRev &&
		s.frameBlocksLen == n &&
		s.frameBlocksFoldSig == foldSig &&
		s.frameBlocksDragKey == dragKey {
		return s.frameBlocks
	}
	if cap(s.frameBlocks) < n {
		s.frameBlocks = make([]frameBlockMeta, n)
	} else {
		s.frameBlocks = s.frameBlocks[:n]
	}
	meta := s.frameBlocks

	if len(s.folded) == 0 {
		s.frameLastUnfolded = n - 1
		for i := range meta {
			meta[i].Hidden = false
		}
	} else {
		var idToIdx map[model.BlockID]int
		if len(s.foldTails) > 0 {
			idToIdx = make(map[model.BlockID]int, n)
			for i := range blocks {
				idToIdx[blocks[i].ID] = i
			}
		}
		var foldStack [6]foldFrameEntry
		foldLen := 0
		for i := 0; i < n; i++ {
			b := &blocks[i]
			if b.Kind.IsHeading() {
				lvl := b.Kind.HeadingLevel()
				for foldLen > 0 && foldStack[foldLen-1].level >= lvl {
					foldLen--
				}
			}
			hidden := false
			if i > 0 && foldLen > 0 {
				for k := 0; k < foldLen; k++ {
					ts := foldStack[k].tailStart
					if ts <= 0 || i < ts {
						hidden = true
						break
					}
				}
			}
			meta[i].Hidden = hidden
			if !hidden {
				s.frameLastUnfolded = i
			}
			if b.Kind.IsHeading() && s.folded[b.ID] {
				tailStart := -1
				if idToIdx != nil {
					if tailID, ok := s.foldTails[b.ID]; ok && tailID != 0 {
						if tIdx, exists := idToIdx[tailID]; exists && tIdx > i {
							tailStart = tIdx
						}
					}
				}
				if foldLen < len(foldStack) {
					foldStack[foldLen] = foldFrameEntry{level: b.Kind.HeadingLevel(), tailStart: tailStart}
					foldLen++
				}
			}
		}
	}
	if s.dragActive && s.dragCollapsed && s.dragBlockID != 0 {
		if from := s.blockIndexByID(s.dragBlockID); from >= 0 {
			end := s.dragSubtreeEnd(from)
			for i := from + 1; i <= end && i < n; i++ {
				meta[i].Hidden = true
			}
		}
	}

	var prevVis *model.Block
	var numbering model.NumberedListMarkers
	var ancStack [16]ancStackEntry
	ancLen := 0
	lastBlankIdx := -1

	finalizeAnc := func(e ancStackEntry) {
		if e.lastDescIdx <= e.idx {
			return
		}
		meta[e.idx].List.HasSelfGuide = true
		if lastBlankIdx > e.idx {
			for j := e.idx + 1; j < e.lastDescIdx; j++ {
				if !meta[j].Hidden && isPlainEmptyListBridgeBlock(&blocks[j]) {
					meta[j].List.AncestorIndents = append(meta[j].List.AncestorIndents, e.indent)
				}
			}
		}
	}

	for i := 0; i < n; i++ {
		b := &blocks[i]
		isPlainEmptyZero := isPlainEmptyListBridgeBlock(b)
		num := numbering.Next(b)
		if !isPlainEmptyZero {
			for ancLen > 0 && ancStack[ancLen-1].indent >= b.Indent {
				ancLen--
				finalizeAnc(ancStack[ancLen])
			}
		}

		var ancestors []int
		if !meta[i].Hidden {
			if isPlainEmptyZero {
				lastBlankIdx = i
			} else if b.Indent > 0 && ancLen > 0 {
				for k := ancLen - 1; k >= 0; k-- {
					if i-ancStack[k].idx > listMaxScan {
						break
					}
					if ancFitsLeftOfBlock(ancStack[k].indent, b) {
						ancestors = append(ancestors, ancStack[k].indent)
						ancStack[k].lastDescIdx = i
					}
				}
			}
			if b.Kind.IsList() && ancLen < len(ancStack) {
				ancStack[ancLen] = ancStackEntry{
					idx:         i,
					lastDescIdx: -1,
					indent:      b.Indent,
				}
				ancLen++
			}
			meta[i].PrevVisible = prevVis
			meta[i].List = listCtx{Number: num, AncestorIndents: ancestors}
			prevVis = b
		} else {
			meta[i].PrevVisible = nil
			meta[i].List = listCtx{}
		}
	}

	for ancLen > 0 {
		ancLen--
		finalizeAnc(ancStack[ancLen])
	}

	s.frameBlocksRev = s.docRev
	s.frameBlocksLen = n
	s.frameBlocksFoldSig = foldSig
	s.frameBlocksDragKey = dragKey
	return meta
}

func (s *Session) prevVisibleBlock(idx int) *model.Block {
	if s.doc == nil || idx <= 0 || idx >= len(s.doc.Blocks) {
		return nil
	}
	if len(s.folded) == 0 && s.currentDragVirtKey() == 0 {
		return &s.doc.Blocks[idx-1]
	}
	if idx < len(s.frameBlocks) && s.frameBlocksRev == s.docRev && s.frameBlocksLen == len(s.doc.Blocks) {
		return s.frameBlocks[idx].PrevVisible
	}
	for p := idx - 1; p >= 0; p-- {
		if !s.isBlockHiddenByFold(p) {
			return &s.doc.Blocks[p]
		}
	}
	return nil
}

func (s *Session) frameBlockMetaAt(idx int, frameMeta []frameBlockMeta) frameBlockMeta {
	if frameMeta != nil && idx >= 0 && idx < len(frameMeta) {
		return frameMeta[idx]
	}
	var prev *model.Block
	if idx > 0 && s.doc != nil && idx < len(s.doc.Blocks) {
		prev = &s.doc.Blocks[idx-1]
	}
	// A nested item can look back through hundreds of siblings. Reuse
	// the previous frame's result only within the same unfolded revision.
	if v := s.virtIndex; v != nil && v.renderedRev == s.docRev && s.doc != nil && idx >= 0 && idx < len(s.doc.Blocks) {
		if list, ok := v.rendered[s.doc.Blocks[idx].ID]; ok {
			return frameBlockMeta{PrevVisible: prev, List: list}
		}
	}
	return frameBlockMeta{PrevVisible: prev, List: s.computeListCtx(idx)}
}

func (s *Session) hasVisibleListDescendant(ancIdx, fromIdx, indent int) bool {
	if s.dragActive && s.dragCollapsed && s.dragBlockID == s.doc.Blocks[ancIdx].ID {
		return false
	}
	limit := min(len(s.doc.Blocks)-1, ancIdx+listMaxScan)
	for next := fromIdx; next <= limit; next++ {
		if s.isBlockHiddenByFold(next) {
			continue
		}
		nb := &s.doc.Blocks[next]
		if isPlainEmptyListBridgeBlock(nb) {
			continue
		}
		if nb.Indent <= indent {
			return false
		}
		if ancFitsLeftOfBlock(indent, nb) {
			return true
		}
	}
	return false
}

func (s *Session) listNumber(idx int) int {
	if s.doc.Blocks[idx].Kind != model.BlockNumbered {
		return 0
	}
	if !s.virtIndexActive() {
		return s.numberedListIndex(idx)
	}
	// Share numbering with off-screen parents without revisiting each preceding run.
	v := s.virtIndex
	if len(v.numbers) <= idx {
		if len(v.numbers) == 0 {
			v.markers = model.NumberedListMarkers{}
		}
		start := len(v.numbers)
		v.numbers = slices.Grow(v.numbers, idx+1-start)[:idx+1]
		for i := start; i <= idx; i++ {
			v.numbers[i] = v.markers.Next(&s.doc.Blocks[i])
		}
	}
	return v.numbers[idx]
}

func (s *Session) computeListCtx(idx int) listCtx {
	if s.doc == nil || idx < 0 || idx >= len(s.doc.Blocks) {
		return listCtx{}
	}
	b := &s.doc.Blocks[idx]
	num := s.listNumber(idx)
	if s.isBlockHiddenByFold(idx) {
		return listCtx{Number: num}
	}
	isBridge := isPlainEmptyListBridgeBlock(b)
	if !isBridge && !b.Kind.IsList() && b.Indent <= 0 {
		return listCtx{Number: num}
	}

	var ancestors []int
	threshold := b.Indent
	if isBridge {
		threshold = 13
	}
	start := max(idx-listMaxScan, 0)
	for prev := idx - 1; prev >= start && threshold > 0; prev-- {
		if s.isBlockHiddenByFold(prev) {
			continue
		}
		pb := &s.doc.Blocks[prev]
		if isPlainEmptyListBridgeBlock(pb) {
			continue
		}
		if !pb.Kind.IsList() {
			if pb.Indent < threshold {
				threshold = pb.Indent
			}
			continue
		}
		if pb.Indent < threshold {
			indent := pb.Indent
			if isBridge {
				if s.hasVisibleListDescendant(prev, idx+1, indent) {
					ancestors = append(ancestors, indent)
				}
			} else if ancFitsLeftOfBlock(indent, b) {
				ancestors = append(ancestors, indent)
			}
			threshold = indent
		}
	}

	ctx := listCtx{Number: num, AncestorIndents: ancestors}
	if b.Kind.IsList() {
		ctx.HasSelfGuide = s.hasVisibleListDescendant(idx, idx+1, b.Indent)
	}
	return ctx
}

func listBulletSize(depth int, zoom float32) float32 {
	if depth == 0 {
		return 6 * zoom
	}
	return 5 * zoom
}

// Measure from either edge of the first line. Keep the same clearance above
// and below a marker, even when tight leading limits the available space.
func listStemInset(kind model.BlockKind, depth int, fontSize, lineH, zoom float32) float32 {
	var size float32
	switch kind {
	case model.BlockBullet:
		size = listBulletSize(depth, zoom)
	case model.BlockNumbered:
		size = fontSize * listNumberScale
	case model.BlockTodo:
		size = theme.CheckboxSize * zoom
	}
	space := max((lineH-size)/2, 0)
	return min(space, max(zoom, space-theme.Space4*zoom))
}

// listColumn shares the widest marker across a run, including transitions
// like 999 to 1000. Bound the scan to mounted rows and nearby parents.
func (s *Session) listColumn(c *ui.Context, first, limit int, meta []frameBlockMeta) (width float32, end int) {
	blocks := s.doc.Blocks
	start := first
	for start > max(first-listMaxScan, 0) && (blocks[start].Indent > 0 || isPlainEmptyListBridgeBlock(&blocks[start])) {
		prev := &blocks[start-1]
		if !prev.Kind.IsList() && prev.Indent == 0 && !isPlainEmptyListBridgeBlock(prev) {
			break
		}
		start--
	}
	largest := 0
	limit = min(limit, len(blocks))
	for end = start; end < limit; end++ {
		b := &blocks[end]
		if !b.Kind.IsList() && b.Indent == 0 && !isPlainEmptyListBridgeBlock(b) {
			break
		}
		if b.Kind == model.BlockNumbered {
			if meta != nil {
				largest = max(largest, meta[end].List.Number)
			} else {
				largest = max(largest, s.listNumber(end))
			}
		}
	}
	width = s.markerWidth()
	if largest >= 100 {
		size, _, _ := s.textMetrics(model.BlockNumbered)
		w, _ := c.MeasureText(0, numberMarker(largest, size))
		width = max(width, w+s.scale(listMarkerGap))
	}
	return width, end
}

func (s *Session) drawListGuides(c *ui.Context, idx int, ctx listCtx, markerW, leftPad, topGap float32) {
	b := &s.doc.Blocks[idx]
	showStem := ctx.HasSelfGuide && !s.isCollapsedDragRow(b.ID)
	if len(ctx.AncestorIndents) == 0 && !showStem {
		return
	}
	id := b.ID
	zoom, step := s.zoom(), s.indentStep()
	if !s.minimal {
		leftPad = s.leftContentGutter()
	}
	// Match the centered marker cell. Keep fractional positions until the
	// window transform so the stroke's center, not its left edge, is on axis.
	center := (markerW - listMarkerGap*zoom) / 2
	guideX := func(indent int) float32 {
		return leftPad + float32(min(indent, 12))*step + center - listGuideWidth/2
	}
	color := theme.Ocean().ListGuide
	// Wide numbers and compressed indents can leave too little room for a guide.
	checkRoom := !isPlainEmptyListBridgeBlock(b) && (!b.Kind.IsList() || step < editorIndentStep*zoom)
	minRoom := center + theme.Space2*zoom
	for i, indent := range ctx.AncestorIndents {
		x := guideX(indent)
		if checkRoom && float32(min(b.Indent, 12)-indent)*step < minRoom {
			continue
		}
		// The next row owns the inter-block gap. Continue into it only when
		// this guide returns to a marker at the same indentation.
		bottom := float32(0)
		if idx+1 < len(s.doc.Blocks) {
			next := &s.doc.Blocks[idx+1]
			if next.Kind.IsList() && next.Indent == indent {
				size, _, lh := s.textMetrics(next.Kind)
				depth := len(ctx.AncestorIndents) - 1 - i
				bottom = -s.blockGap(b, next) - listStemInset(next.Kind, depth, size, size*lh, zoom)
			}
		}
		g := ui.Box(c.Key(listGuideUIKey{id: id, idx: i})).Absolute().Top(0).Bottom(bottom).Left(x).Width(listGuideWidth).
			Background(color).IgnoreInput(true)
		if bui.IsProbeEnabled() {
			bui.Probe(g, fmt.Sprintf("list-guide-%d-%d", id, i))
		}
	}
	if showStem {
		size, _, lh := s.textMetrics(b.Kind)
		lineH := size * lh
		top := topGap + lineH - listStemInset(b.Kind, len(ctx.AncestorIndents), size, lineH, zoom)
		x := guideX(b.Indent)
		g := ui.Box(c.Key(listSelfGuideUIKey{id: id})).Absolute().Top(top).Bottom(0).Left(x).Width(listGuideWidth).
			Background(color).IgnoreInput(true)
		if bui.IsProbeEnabled() {
			bui.Probe(g, fmt.Sprintf("list-stem-%d", id))
		}
	}
}

func numberMarker(number int, size float32) ui.Span {
	return ui.Span{Text: strconv.Itoa(max(number, 1)), Font: resolvedCodeFont(), Size: size * listNumberScale, Weight: theme.WeightMono}
}

func (s *Session) renderListMarker(c *ui.Context, idx int, b *model.Block, ctx listCtx, fontSize float32, readOnly bool) {
	pal := theme.Ocean()
	depth := len(ctx.AncestorIndents)
	switch b.Kind {
	case model.BlockBullet:
		z := s.zoom()
		d := listBulletSize(depth, z)
		dot := ui.Box(c.Key(b.ID)).Size(d, d).Radius(d / 2)
		switch depth {
		case 0:
			dot.Background(pal.Accent)
		case 1:
			dot.Background(pal.ListBullet)
		default:
			dot.Border(max(1, 1.25*z), pal.ListBullet)
		}
		if bui.IsProbeEnabled() {
			bui.Probe(dot, fmt.Sprintf("list-bullet-%d", b.ID))
		}
	case model.BlockNumbered:
		col := pal.TextSecondary
		if depth == 0 {
			col = pal.Accent
		}
		number := numberMarker(ctx.Number, fontSize)
		txt := ui.Text(c, number.Text).Font(number.Font).
			FontSize(number.Size).FontWeight(number.Weight).TextColor(col).SingleLine()
		if bui.IsProbeEnabled() {
			bui.Probe(txt, fmt.Sprintf("list-number-%d", b.ID))
		}
	case model.BlockTodo:
		s.renderTodoCheckbox(c, idx, b.Checked, readOnly)
	}
}

func (s *Session) renderTodoCheckbox(c *ui.Context, idx int, checked, readOnly bool) {
	z := s.zoom()
	id := s.doc.Blocks[idx].ID
	cb := ui.ButtonBase(c.Key(id)).
		Cursor(ui.CursorPointer).Disabled(readOnly).
		Label(theme.Tr("待办复选框", "Todo checkbox"))
	bui.TodoBox(c, cb, bui.TodoBoxOptions{
		Checked:  checked,
		Hovered:  cb.Hovered(),
		Pressed:  cb.Pressed(),
		ReadOnly: readOnly,
		Scale:    z,
	})
	if bui.IsProbeEnabled() {
		cb.DrawOver(func(_ *ui.Painter, _ ui.Rect) {
			r := cb.Bounds()
			bui.RecordBounds("todo-checkbox", r)
			bui.RecordBounds(fmt.Sprintf("todo-checkbox-%d", id), r)
		})
	}
	if cb.Clicked() && !readOnly {
		s.ToggleTodo(idx)
	}
}
