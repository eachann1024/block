package mindmap

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"block/internal/icons"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	outlineIndentStep float32 = 22
	outlineFoldSlotW  float32 = 14
	outlineMarkSlotW  float32 = 20
	outlineGuideX     float32 = outlineFoldSlotW + outlineMarkSlotW*0.5
)

type outlineActionKind uint8

const (
	outlineActTitleEnter outlineActionKind = iota + 1
	outlineActTitleDown
	outlineActNodeEnter
	outlineActIndent
	outlineActOutdent
	outlineActBackspaceStart
	outlineActMoveUp
	outlineActMoveDown
	outlineActToggleTask
	outlineActToggleFold
	outlineActToggleFoldAll
	outlineActArrowUp
	outlineActArrowDown
	outlineActUndo
	outlineActRedo
	outlineActZoomTo
	outlineActZoomOut
	outlineActExitFullscreen
	outlineActAddChild
	outlineActDeleteNode
	outlineActDuplicate
	outlineActEditLink
	outlineActToggleTaskProp
	outlineActPaste
	outlineActDrop
	outlineActRangeStart
	outlineActRangeExtendUp
	outlineActRangeExtendDown
	outlineActRangeDelete
	outlineActRangeIndent
	outlineActRangeOutdent
	outlineActRangeMoveUp
	outlineActRangeMoveDown
	outlineActRangeCopy
	outlineActRangeCut
)

type outlineAction struct {
	kind     outlineActionKind
	nodeID   int
	text     string
	selStart int
	selEnd   int
}

func (st *BlockState) outlineActiveRoot() *Node {
	if st.Root == nil {
		return nil
	}
	if st.OutlineZoomID != 0 {
		if n := st.Root.FindByID(st.OutlineZoomID); n != nil {
			return n
		}
		st.OutlineZoomID = 0
	}
	return st.Root
}

func (st *BlockState) outlineHasAnyExpanded() bool {
	root := st.outlineActiveRoot()
	if root == nil {
		return false
	}
	found := false
	var walk func(n *Node)
	walk = func(n *Node) {
		if found {
			return
		}
		for _, ch := range n.Children {
			if len(ch.Children) > 0 && !ch.Folded {
				found = true
				return
			}
			walk(ch)
		}
	}
	walk(root)
	return found
}

func (st *BlockState) outlineToggleFoldAll() {
	root := st.outlineActiveRoot()
	if root == nil {
		return
	}
	collapse := st.outlineHasAnyExpanded()
	var walk func(n *Node)
	walk = func(n *Node) {
		for _, ch := range n.Children {
			if len(ch.Children) > 0 {
				ch.Folded = collapse
			}
			walk(ch)
		}
	}
	walk(root)
	// Keep focus on a visible ancestor if the focused node became hidden.
	if collapse && st.OutlineFocusID != 0 && st.OutlineFocusID != root.ID {
		if cur := root.FindByID(st.OutlineFocusID); cur != nil {
			vis := cur
			for p := cur.Parent; p != nil && p != root; p = p.Parent {
				if p.Folded {
					vis = p
				}
			}
			if vis != cur {
				st.focusOutlineNode(vis.ID, utf8.RuneCountInString(vis.Text))
			}
		}
	}
}

// outlineSection resolves which title row an action came from: the active root, or
// one of several central topics when the outline lists a multi-topic map.
func (st *BlockState) outlineSection(activeRoot *Node, nodeID int) *Node {
	if nodeID != 0 {
		if n := activeRoot.FindByID(nodeID); n != nil {
			return n
		}
	}
	if activeRoot.Virtual {
		return FirstTopic(activeRoot)
	}
	return activeRoot
}

func (st *BlockState) focusOutlineSection(activeRoot *Node) {
	if sec := st.outlineSection(activeRoot, 0); sec != nil {
		st.focusOutlineNode(sec.ID, utf8.RuneCountInString(sec.Text))
	}
}

func outlinePathTo(root, target *Node) []*Node {
	if root == nil || target == nil {
		return nil
	}
	var rev []*Node
	for cur := target; cur != nil; cur = cur.Parent {
		if cur.Virtual {
			break
		}
		rev = append(rev, cur)
		if cur == root {
			break
		}
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

func outlineVisibleNodes(root *Node) []*Node {
	if root == nil {
		return nil
	}
	var out []*Node
	var walk func(n *Node)
	walk = func(n *Node) {
		for _, ch := range n.Children {
			out = append(out, ch)
			if !ch.Folded && len(ch.Children) > 0 {
				walk(ch)
			}
		}
	}
	walk(root)
	return out
}

func (st *BlockState) setOutlineFolded(node *Node, folded bool) {
	node.Folded = folded
	if folded && st.OutlineFocusID != node.ID && node.FindByID(st.OutlineFocusID) != nil {
		st.focusOutlineNode(node.ID, utf8.RuneCountInString(node.Text))
	}
}

func (st *BlockState) estimateOutlineSelection(nodeID int, liveText string) (int, int) {
	nRunes := utf8.RuneCountInString(liveText)
	if st.OutlineSelNodeID != nodeID {
		return nRunes, nRunes
	}
	s0, s1 := st.OutlineSelStart, st.OutlineSelEnd
	if delta := nRunes - st.OutlineSelRuneLen; delta != 0 {
		s0 = clampInt(s0+delta, 0, nRunes)
		s1 = clampInt(s1+delta, 0, nRunes)
	}
	return clampInt(s0, 0, nRunes), clampInt(s1, 0, nRunes)
}

func clampInt(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func isOutlineRedoKey(mods ui.Modifiers, key ui.Key) bool {
	if isMMPrimaryShiftMod(mods) && key == ui.KeyZ {
		return true
	}
	return isMMPrimaryMod(mods) && key == ui.KeyY
}

// outlineVisibleFocusTarget picks a row that is actually rendered under the
// zoomed outline root: the remembered row, else the selection, else the root;
// a row hidden inside a folded ancestor falls back to that visible ancestor.
func outlineVisibleFocusTarget(activeRoot *Node, focusID, selectedID int) int {
	target := activeRoot
	for _, id := range []int{focusID, selectedID} {
		if id == 0 {
			continue
		}
		if n := activeRoot.FindByID(id); n != nil {
			target = n
			break
		}
	}
	for p := target.Parent; p != nil && target != activeRoot; p = p.Parent {
		if p.Folded {
			target = p
		}
		if p == activeRoot {
			break
		}
	}
	return target.ID
}

func (st *BlockState) focusOutlineNode(nodeID, caret int) {
	st.OutlineFocusID = nodeID
	st.SelectedID = nodeID
	st.OutlineFocusPending = true
	st.OutlineCaretPending = true
	st.OutlineCaretTarget = caret
}

func (st *BlockState) commitOutlineLiveText(nodeID int, raw string, cb Callbacks) {
	if cb.ReadOnly || st.Root == nil || nodeID == 0 {
		return
	}
	n := st.Root.FindByID(nodeID)
	if n == nil {
		return
	}
	next := normalizeNodeLineEndings(raw)
	if next == n.Text {
		return
	}
	if st.OutlineUndoNodeID != nodeID {
		st.pushUndo()
		st.OutlineUndoNodeID = nodeID
	}
	n.Text = next
	st.commitChange(cb)
}

func ensureScrollState(slot **ui.ScrollState) *ui.ScrollState {
	if *slot == nil {
		*slot = ui.NewScrollState()
	}
	return *slot
}

func (st *BlockState) outlineDraftSignal(nodeID int, text string) *ui.Signal[string] {
	if st.outlineDrafts == nil {
		st.outlineDrafts = make(map[int]*ui.Signal[string])
	}
	sig, ok := st.outlineDrafts[nodeID]
	if !ok || sig.Peek() != text {
		sig = ui.NewSignal(text)
		st.outlineDrafts[nodeID] = sig
	}
	return sig
}

// renderOutlineView renders a Mubu-style direct-edit outliner aligned with Ocean Paper tokens
// and Block's native list bullet, vertical guide, and todo checkbox design language.
func (st *BlockState) renderOutlineView(id string, fullscreen bool, cb Callbacks) {
	c := ui.Current()
	st.LastCanvasFocused = false
	st.OutlineComposing = false
	pal := theme.Ocean()
	activeRoot := st.outlineActiveRoot()
	if activeRoot == nil {
		return
	}

	padY := theme.Space16
	padX := theme.Space20
	if fullscreen {
		padY = theme.Space24
		padX = theme.Space24
	}

	fsRestore := !fullscreen && st.consumeFullscreenFocusRestore()
	reqFocus, reqPreventScroll := st.consumeViewFocus()
	if fsRestore || reqFocus {
		st.OutlineFocusID = outlineVisibleFocusTarget(activeRoot, st.OutlineFocusID, st.SelectedID)
		st.OutlineFocusPending = true
		st.OutlineFocusPreventScroll = fsRestore || reqPreventScroll
		if cb.OnRequestFocus != nil {
			cb.OnRequestFocus()
		}
	}

	focusJustMoved := false
	focusIDAtStart := 0
	if st.OutlineFocusPending {
		focusIDAtStart = st.OutlineFocusID
	}
	glassShell := theme.GlassShellEnabled()
	os := ensureScrollState(&st.OutlineScroll)
	scrAttrs := []style.Attr{style.Width(style.Fill), style.Height(style.Fill), style.Padding(padY, padX)}
	if !glassShell {
		scrAttrs = append(scrAttrs, style.Background(pal.Paper))
	}
	scr := bui.Scroll(os).Key("mm-out-scroll-"+id).Style(scrAttrs...)
	// Keep wheel/trackpad scrolling inside the outline: once it is at an end (or
	// has nothing to scroll), swallow the rest instead of scrolling the note.
	scr.OnScroll(func(ev ui.ScrollEvent) bool {
		bui.NotifyScrollActivity()
		canMove := (ev.DY > 0 && os.Y() < os.MaxY()-0.5) || (ev.DY < 0 && os.Y() > 0.5)
		return !canMove
	})
	scr.Children(func() {
		outerAttrs := []style.Attr{style.Width(style.Fill)}
		if fullscreen {
			outerAttrs = append(outerAttrs, style.Align(style.Center))
		}
		outer := ui.Column().Key("mm-out-outer-" + id).Style(outerAttrs...).Ref(&st.OutlineHandle)
		outer.Children(func() {
			colGap := theme.Space2
			if glassShell {
				colGap = theme.GlassGroupGap
			}
			colAttrs := []style.Attr{style.Width(style.Fill), style.Gap(colGap)}
			if fullscreen {
				colAttrs = append(colAttrs, style.MaxWidth(theme.EditorStandardWidth))
			}
			col := ui.Column().Key("mm-out-col-" + id).Style(colAttrs...)
			col.Children(func() {
				// Zoom breadcrumb bar (only visible when zoomed into a branch).
				if st.OutlineZoomID != 0 && activeRoot != st.Root {
					st.renderOutlineBreadcrumb(id, activeRoot)
				}

				st.computeOutlineRange(activeRoot)
				sections := []*Node{activeRoot}
				if activeRoot.Virtual {
					sections = activeRoot.Children
				}
				for secIdx, section := range sections {
					if secIdx > 0 && !glassShell {
						ui.Box().Key(fmt.Sprintf("mm-out-sec-gap-%s-%d", id, section.ID)).Style(style.Width(style.Fill), style.Height(theme.Space16))
					}
					renderSection := func() {
						// Editable heading for the active root (root topic or zoomed branch).
						st.renderOutlineTitle(id, section, fullscreen, &focusJustMoved, cb)

						// Recursive branch items (or subtle add prompt when branch has no children).
						if len(section.Children) == 0 && !cb.ReadOnly {
							hoverBG := pal.Hover.Over(pal.Paper).Alpha(0.6)
							addBtn := ui.ButtonBase().Key(fmt.Sprintf("mm-out-empty-add-%s-%d", id, section.ID)).
								Style(style.Width(style.Fill), style.Height(theme.HeightChrome), style.Padding(0, theme.Space8), style.Align(style.Center), style.Gap(theme.Space6), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer), style.Hover(style.Background(hoverBG)), style.Pressed(style.Background(hoverBG))).
								Label(theme.Tr("添加分支", "Add item"))
							addBtn.Children(func() {
								icons.DrawAnimated(icons.Plus, theme.IconMicro, pal.MonoIconColors(pal.TextSecondary), false)
								ui.Text(theme.Tr("点击添加第一个分支，或在标题按 ↵", "Click to add first item, or press Enter in title")).
									Style(style.FontSize(theme.FontSmall), style.TextColor(pal.TextSecondary), style.SingleLine(true))
							})
							sec := section
							addBtn.OnClick(func() {
								st.pushUndo()
								st.OutlineUndoNodeID = 0
								created := &Node{ID: st.allocID(), Text: "", Parent: sec}
								sec.Children = append(sec.Children, created)
								st.commitChange(cb)
								st.focusOutlineNode(created.ID, 0)
								bui.InvalidateContext(c)
							})
						} else {
							st.renderOutlineBranch(id, section, 0, fullscreen, &focusJustMoved, cb)
						}
					}
					if glassShell {
						card := ui.Column().Key(fmt.Sprintf("mm-out-section-%s-%d", id, section.ID)).Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(theme.Space4), style.Gap(theme.Space2))
						bui.GroupCardSurface(card).Children(renderSection)
					} else {
						renderSection()
					}
				}
				if !cb.ReadOnly && activeRoot == st.Root {
					st.renderOutlineAddTopic(id, cb)
				}
			})
		})
		if outer.FocusWithin() || st.OutlineFocusPending || focusJustMoved {
			st.tabFocusClaimedThisFrame = true
		}
	})

	if glassShell && !c.Preferences().ReduceTransparency {
		ui.Show(func() bool { return os.Y() > theme.Space2 }, func() {
			bui.GlassTopScrollEdge("mm-outline-top-edge-"+id, pal.Paper).Style(style.Height(theme.Space16), style.ZIndex(0))
		})
		ui.Show(func() bool { return os.MaxY()-os.Y() > theme.Space2 }, func() {
			bui.GlassBottomScrollEdge("mm-outline-bottom-edge-"+id, pal.Paper, theme.Space16)
		})
	}

	// Only discard earlier requests that could not find their target. A click
	// in this pass can change which rows are built in the next pass.
	if st.OutlineFocusPending && st.OutlineFocusID == focusIDAtStart && !focusJustMoved {
		st.OutlineFocusPending = false
		st.OutlineCaretPending = false
	}

	// Apply any structural keyboard action queued during OnTextKey safely outside tree iteration.
	if st.outlinePending != nil {
		act := st.outlinePending
		st.outlinePending = nil
		st.applyOutlineAction(act, fullscreen, cb)
		if st.OutlineFocusPending {
			st.tabFocusClaimedThisFrame = true
		}
	}
}

// renderOutlineAddTopic draws the quiet "new central topic" row under the last topic.
func (st *BlockState) renderOutlineAddTopic(id string, cb Callbacks) {
	c := ui.Current()
	pal := theme.Ocean()
	hoverBG := pal.Hover.Over(pal.Paper).Alpha(0.6)
	btn := ui.ButtonBase().Key("mm-out-add-topic-"+id).
		Style(style.Width(style.Fill), style.Height(theme.HeightChrome), style.Padding(0, theme.Space8), style.Margin(theme.Space12, 0, 0, 0), style.Align(style.Center), style.Gap(theme.Space6), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer), style.Hover(style.Background(hoverBG)), style.Pressed(style.Background(hoverBG))).
		Label(theme.Tr("新建中心主题", "New central topic"))
	btn.Children(func() {
		icons.DrawAnimated(icons.Plus, theme.IconMicro, pal.MonoIconColors(pal.TextSecondary), false)
		ui.Text(theme.Tr("新建中心主题", "New central topic")).
			Style(style.FontSize(theme.FontSmall), style.TextColor(pal.TextSecondary), style.SingleLine(true))
	})
	btn.OnClick(func() {
		last := FirstTopic(st.Root)
		if topics := Topics(st.Root); len(topics) > 0 {
			last = topics[len(topics)-1]
		}
		st.opAddTopic(last, false, cb)
		// Outline edits titles in place instead of the canvas inline editor.
		st.EditingID = 0
		st.EditFocusPending = false
		if sel := st.selectedNode(); sel != nil {
			st.focusOutlineNode(sel.ID, utf8.RuneCountInString(sel.Text))
		}
		bui.InvalidateContext(c)
	})
}

func (st *BlockState) renderOutlineBreadcrumb(id string, activeRoot *Node) {
	c := ui.Current()
	pal := theme.Ocean()
	path := outlinePathTo(st.Root, activeRoot)
	if len(path) <= 1 {
		return
	}
	bar := ui.Row().Key("mm-out-crumb-"+id).Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(theme.Space4), style.Margin(0, 0, theme.Space6, 0), style.Wrap(true))
	bar.Children(func() {
		for idx, p := range path {
			node := p
			label := strings.ReplaceAll(strings.TrimSpace(node.Text), "\n", " ")
			if label == "" {
				label = theme.Tr("无标题", "Untitled")
			}
			if idx > 0 {
				ui.Text("›").Style(style.FontSize(theme.FontMeta), style.TextColor(pal.TextSecondary.Alpha(0.55)), style.SingleLine(true), style.NoShrink(true))
			}
			if idx < len(path)-1 {
				btn := ui.ButtonBase().Key(fmt.Sprintf("mm-out-crumb-%s-%d", id, node.ID)).
					Style(style.Padding(theme.Space2, theme.Space6), style.Radius(theme.RadiusXS), style.Cursor(style.CursorPointer), style.NoShrink(true), style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Hover))).
					Label(label)
				btn.Children(func() {
					ui.Text(label).Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.TextSecondary), style.SingleLine(true))
				})
				btn.OnClick(func() {
					st.outlinePending = &outlineAction{kind: outlineActZoomTo, nodeID: node.ID}
					bui.InvalidateContext(c)
				})
			} else {
				ui.Text(label).Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Text), style.Padding(theme.Space2, theme.Space4), style.SingleLine(true), style.NoShrink(true))
			}
		}
	})
}

func (st *BlockState) renderOutlineTitle(id string, activeRoot *Node, fullscreen bool, focusJustMoved *bool, cb Callbacks) {
	c := ui.Current()
	pal := theme.Ocean()
	rootID := activeRoot.ID
	draftSig := st.outlineDraftSignal(rootID, activeRoot.Text)
	titleHovered := st.outlineHoveredID == rootID
	titleDragOver := !cb.ReadOnly && st.outlineDragOverID == rootID
	titleRowAttrs := []style.Attr{style.Width(style.Fill), style.Padding(theme.Space2, theme.Space4, theme.Space8, theme.Space4), style.Align(style.Start), style.Gap(theme.Space6), style.Radius(theme.RadiusSM)}
	if titleDragOver {
		titleRowAttrs = append(titleRowAttrs, style.Background(pal.Accent.Alpha(0.1)))
	}
	titleRow := ui.Row().Key(fmt.Sprintf("mm-out-title-row-%s-%d", id, rootID)).Style(titleRowAttrs...)
	titleRow.OnHover(func(in bool) {
		if bui.IsScrollingForHover(ui.Element{}) {
			return
		}
		if in && st.outlineHoveredID != rootID {
			st.outlineHoveredID = rootID
		} else if !in && st.outlineHoveredID == rootID {
			st.outlineHoveredID = 0
		}
	})
	if !cb.ReadOnly {
		// Dropping a row on the title makes it the first item under it.
		titleRow.OnDragOver(func(dragged outlineDragItem, over bool) {
			if over && outlineCanDrop(st.Root.FindByID(dragged.NodeID), activeRoot) {
				if st.outlineDragOverID != rootID || st.outlineDragPos != DropInside {
					st.outlineDragOverID = rootID
					st.outlineDragPos = DropInside
					bui.InvalidateContext(c)
				}
			} else if !over && st.outlineDragOverID == rootID {
				st.outlineDragOverID = 0
				st.outlineDragPos = DropNone
				bui.InvalidateContext(c)
			}
		})
		if titleDragOver {
			titleRow.DrawOver(func(p *ui.Painter, r ui.Rect) {
				if r.W > 1 && r.H > 1 {
					p.Border(ui.Rect{X: r.X + 0.5, Y: r.Y + 0.5, W: r.W - 1, H: r.H - 1}, pal.Accent.Alpha(0.5), 1, theme.RadiusSM)
				}
			})
		}
		titleRow.OnDrop(func(dropped outlineDragItem, _ ui.Point) {
			st.outlineDragOverID = 0
			st.outlineDragPos = DropNone
			st.outlinePending = &outlineAction{kind: outlineActDrop, nodeID: dropped.NodeID, selStart: rootID, selEnd: int(DropInside)}
			bui.InvalidateContext(c)
		})
	}

	titleRow.Children(func() {
		ta := ui.TextAreaBase(draftSig).
			Lines(1, 20).
			Placeholder(theme.Tr("输入主题…", "Untitled topic…"))
		ta.Key(fmt.Sprintf("mm-out-title-%s-%d", id, rootID)).
			Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Background(style.Transparent), style.BorderWidth(0), style.Padding(0), style.Font(theme.ResolvedEditorFont()), style.FontSize(theme.FontHeading), style.FontWeight(style.Weight(
				theme.WeightTitle)), style.FixedLineHeight(theme.LineHeading), style.TextColor(pal.Text), style.CaretColor(pal.Accent), style.SelectionColor(pal.EditorSelectionBG()), style.PlaceholderColor(pal.Placeholder)).
			Scrollbars(false).
			Label(theme.Tr("中心主题", "Central topic"))
		bui.InputEditMenu(ta.Element)
		if cb.ReadOnly {
			ta.ReadOnly(true)
		}

		if st.OutlineInsertNewlineID == rootID && !cb.ReadOnly {
			st.OutlineInsertNewlineID = 0
			s0, s1 := ta.TextSelection()
			ta.ReplaceText(s0, s1, "\n")
		}
		composing := ta.Composing()
		if composing {
			st.OutlineComposing = true
		}
		liveComposing := composing
		ta.ObserveInput(func(ev ui.InputEvent) {
			switch ev.Kind {
			case ui.InputCompose:
				liveComposing = ev.Text != ""
				st.OutlineComposing = liveComposing
			case ui.InputText, ui.InputCommand:
				liveComposing = false
				st.OutlineComposing = false
			}
		})
		queueAction := func(act *outlineAction) bool {
			st.outlinePending = act
			bui.InvalidateContext(c)
			return true
		}
		ta.OnTextKey(bui.WithHostChords(func(k ui.TextKey) bool {
			if k.Key == ui.KeyUnknown || liveComposing {
				return false
			}
			if st.captureBlockTextKey(k) {
				st.commitOutlineLiveText(rootID, k.Text(), cb)
				bui.InvalidateContext(c)
				return true
			}
			if !st.FindOpen && cb.OnHostNavKey != nil && cb.OnHostNavKey(k.Key, k.Mods) {
				st.commitOutlineLiveText(rootID, k.Text(), cb)
				bui.InvalidateContext(c)
				return true
			}
			live := k.Text()
			s0, s1 := st.estimateOutlineSelection(rootID, live)
			if isMMPrimaryMod(k.Mods) && k.Key == ui.KeyZ {
				if !cb.ReadOnly {
					return queueAction(&outlineAction{kind: outlineActUndo})
				}
			}
			if isOutlineRedoKey(k.Mods, k.Key) {
				if !cb.ReadOnly {
					return queueAction(&outlineAction{kind: outlineActRedo})
				}
			}
			if (isMMPrimaryShiftMod(k.Mods) && k.Key == ui.KeyPeriod) || (isMMPrimaryAltMod(k.Mods) && k.Key == ui.KeySlash) {
				return queueAction(&outlineAction{kind: outlineActToggleFoldAll})
			}
			if isMMPrimaryMod(k.Mods) && k.Key == ui.KeyL {
				if !cb.ReadOnly {
					return queueAction(&outlineAction{kind: outlineActEditLink, nodeID: rootID, text: live, selStart: s0, selEnd: s1})
				}
			}
			if isMMPrimaryMod(k.Mods) && k.Key == ui.KeyEnter {
				if !cb.ReadOnly && !activeRoot.IsTopic() {
					return queueAction(&outlineAction{kind: outlineActToggleTask, nodeID: rootID, text: live, selStart: s0, selEnd: s1})
				}
			}
			if k.Mods == 0 && k.Key == ui.KeyEscape {
				if st.TutorialOpen || st.ShortcutsOpen || st.ExportMenuOpen || st.ImportResult != nil || st.LinkNodeID != 0 {
					return false
				}
				if st.OutlineZoomID != 0 {
					return queueAction(&outlineAction{kind: outlineActZoomOut})
				}
				if fullscreen {
					return queueAction(&outlineAction{kind: outlineActExitFullscreen})
				}
			}
			if k.Key == ui.KeyTab && (k.Mods == 0 || k.Mods == ui.Shift) {
				if k.Mods == 0 && !cb.ReadOnly {
					return queueAction(&outlineAction{kind: outlineActAddChild, nodeID: rootID, text: live, selStart: s0, selEnd: s1})
				}
				return true
			}
			if k.Mods == ui.Alt && k.Key == ui.KeyEnter {
				if !cb.ReadOnly {
					st.OutlineInsertNewlineID = rootID
					bui.InvalidateContext(c)
					return true
				}
			}
			if k.Mods == 0 && k.Key == ui.KeyEnter {
				if !cb.ReadOnly {
					return queueAction(&outlineAction{kind: outlineActTitleEnter, nodeID: rootID})
				}
			}
			if isMMPrimaryMod(k.Mods) && k.Key == ui.KeyV && !cb.ReadOnly &&
				strings.Contains(strings.TrimSpace(bui.ServicesFrom(c).ReadClipboard()), "\n") {
				return queueAction(&outlineAction{kind: outlineActPaste, nodeID: rootID, text: live, selStart: s0, selEnd: s1})
			}
			if activeRoot.IsTopic() && st.Root.Virtual && !cb.ReadOnly {
				// Several central topics: duplicate / reorder them like any other row.
				switch {
				case isMMPrimaryMod(k.Mods) && k.Key == ui.KeyD:
					return queueAction(&outlineAction{kind: outlineActDuplicate, nodeID: rootID, text: live, selStart: s0, selEnd: s1})
				case k.Mods == ui.Alt && k.Key == ui.KeyUp:
					return queueAction(&outlineAction{kind: outlineActMoveUp, nodeID: rootID, text: live, selStart: s0, selEnd: s1})
				case k.Mods == ui.Alt && k.Key == ui.KeyDown:
					return queueAction(&outlineAction{kind: outlineActMoveDown, nodeID: rootID, text: live, selStart: s0, selEnd: s1})
				}
			}
			if k.Mods == 0 && k.Key == ui.KeyBackspace && s0 == 0 && s1 == 0 && live == "" {
				// Empty central topic with nothing under it: Backspace removes it (others remain).
				if !cb.ReadOnly && activeRoot.IsTopic() && len(activeRoot.Children) == 0 && isDeletable(activeRoot) {
					return queueAction(&outlineAction{kind: outlineActDeleteNode, nodeID: rootID})
				}
			}
			if k.Mods == 0 && k.Key == ui.KeyDown {
				runes := []rune(live)
				if !strings.ContainsRune(string(runes[s1:]), '\n') {
					return queueAction(&outlineAction{kind: outlineActTitleDown, nodeID: rootID})
				}
			}
			return false
		}))

		if st.OutlineFocusPending && st.OutlineFocusID == rootID {
			if st.OutlineFocusPreventScroll {
				ta.Focus(ui.FocusOptions{PreventScroll: true})
				st.OutlineFocusPreventScroll = false
			} else {
				ta.Focus()
			}
			st.OutlineFocusPending = false
			*focusJustMoved = true
			if st.OutlineCaretPending {
				pos := clampInt(st.OutlineCaretTarget, 0, utf8.RuneCountInString(draftSig.Peek()))
				ta.SetTextSelection(pos, pos)
				st.OutlineCaretPending = false
				st.OutlineSelNodeID = rootID
				st.OutlineSelStart = pos
				st.OutlineSelEnd = pos
				st.OutlineSelRuneLen = utf8.RuneCountInString(draftSig.Peek())
			}
		}

		taFocused := ta.Focused()
		if !st.OutlineFocusPending && !*focusJustMoved && taFocused {
			if st.OutlineFocusID != rootID {
				bui.InvalidateContext(c)
			}
			st.OutlineFocusID = rootID
			st.SelectedID = rootID
			s0, s1 := ta.TextSelection()
			st.OutlineSelNodeID = rootID
			st.OutlineSelStart = s0
			st.OutlineSelEnd = s1
			st.OutlineSelRuneLen = utf8.RuneCountInString(draftSig.Peek())
		}

		ta.OnChange(func() {
			if cb.ReadOnly {
				return
			}
			next := normalizeNodeLineEndings(draftSig.Peek())
			if next != activeRoot.Text {
				if st.OutlineUndoNodeID != rootID {
					st.pushUndo()
					st.OutlineUndoNodeID = rootID
				}
				activeRoot.Text = next
				st.commitChange(cb)
			}
		})

		hasLink := strings.TrimSpace(activeRoot.Link) != ""
		showActions := !cb.ReadOnly && (titleHovered || st.OutlineFocusID == rootID || taFocused || st.LinkNodeID == rootID)
		if hasLink || showActions {
			trail := ui.Row().Key(fmt.Sprintf("mm-out-title-trail-%s-%d", id, rootID)).
				Style(style.Height(theme.LineHeading), style.Align(style.Center), style.Gap(theme.Space4), style.NoShrink(true))
			trail.Children(func() {
				if hasLink {
					st.renderOutlineLinkBadge(fmt.Sprintf("mm-out-title-link-%s-%d", id, rootID), activeRoot, true, cb)
				}
				if showActions {
					st.renderOutlineNodeQuickActions(fmt.Sprintf("mm-out-title-act-%s-%d", id, rootID), activeRoot, activeRoot.IsTopic() && isDeletable(activeRoot), cb)
				}
			})
		}
	})
}

func (st *BlockState) renderOutlineBranch(id string, parent *Node, depth int, fullscreen bool, focusJustMoved *bool, cb Callbacks) {
	c := ui.Current()
	pal := theme.Ocean()
	for _, ch := range parent.Children {
		node := ch
		hasKids := len(node.Children) > 0
		focused := st.OutlineFocusID == node.ID

		item := ui.Column().Key(fmt.Sprintf("mm-out-item-%s-%d", id, node.ID)).Style(style.Width(style.Fill))
		item.Children(func() {
			rowHovered := st.outlineHoveredID == node.ID
			inRange := st.outlineRangeSet[node.ID]
			dropPos := DropNone
			if st.outlineDragOverID == node.ID {
				dropPos = st.outlineDragPos
			}
			rowAttrs := []style.Attr{style.Width(style.Fill), style.Padding(theme.Space2, theme.Space6, theme.Space2, 0), style.Align(style.Start), style.Radius(theme.RadiusSM)}
			glassShell := theme.GlassShellEnabled()
			if inRange && glassShell {
				rowAttrs = append(rowAttrs, style.Background(pal.Glass(false).ListSelectedBG))
			} else if inRange {
				rowAttrs = append(rowAttrs, style.Background(pal.EditorSelectionBG()))
			} else if focused {
				bgAlpha := float32(0.045)
				if pal.Dark {
					bgAlpha = 0.075
				}
				rowAttrs = append(rowAttrs, style.Background(pal.Accent.Alpha(bgAlpha)))
			}
			rowHoverSig := ui.NewSignal(rowHovered)
			if !inRange && !focused {
				hoverCol := pal.Hover.Over(pal.Paper).Alpha(0.55)
				rowAttrs = append(rowAttrs, style.Dynamic(func() style.Attr {
					if rowHoverSig.Get() {
						return style.Background(hoverCol)
					}
					return style.Background(style.Transparent)
				}))
			}
			row := ui.Row().Key(fmt.Sprintf("mm-out-row-%s-%d", id, node.ID)).Style(rowAttrs...)
			row.OnHover(func(in bool) {
				if bui.IsScrollingForHover(ui.Element{}) {
					return
				}
				if in {
					st.outlineHoveredID = node.ID
				} else if st.outlineHoveredID == node.ID {
					st.outlineHoveredID = 0
				}
				rowHoverSig.Set(in)
			})
			if !cb.ReadOnly {
				row.Drag(outlineDragItem{NodeID: node.ID})
				var lastLocalX, lastLocalY float32
				row.OnPointerMove(func(x, y float32) {
					lastLocalX, lastLocalY = x, y
					if st.outlineDragOverID == node.ID {
						b := row.Bounds()
						np := outlineDropPos(node, x, y, b.H)
						if np != st.outlineDragPos {
							st.outlineDragPos = np
							bui.InvalidateContext(c)
						}
					}
				})
				row.OnDragOver(func(dragged outlineDragItem, over bool) {
					if over && outlineCanDrop(st.Root.FindByID(dragged.NodeID), node) {
						b := row.Bounds()
						np := outlineDropPos(node, lastLocalX, lastLocalY, b.H)
						if st.outlineDragOverID != node.ID || st.outlineDragPos != np {
							st.outlineDragOverID = node.ID
							st.outlineDragPos = np
							bui.InvalidateContext(c)
						}
					} else if !over && st.outlineDragOverID == node.ID {
						st.outlineDragOverID = 0
						st.outlineDragPos = DropNone
						bui.InvalidateContext(c)
					}
				})
				row.OnDrop(func(dropped outlineDragItem, at ui.Point) {
					st.outlineDragOverID = 0
					st.outlineDragPos = DropNone
					b := row.Bounds()
					px := at.X - b.X
					py := at.Y - b.Y
					st.outlinePending = &outlineAction{kind: outlineActDrop, nodeID: dropped.NodeID, selStart: node.ID, selEnd: int(outlineDropPos(node, px, py, b.H))}
					bui.InvalidateContext(c)
				})
			}
			if inRange && glassShell {
				g := pal.Glass(false)
				row.DrawOver(func(p *ui.Painter, r ui.Rect) {
					if r.W > 1 && r.H > 1 {
						half := theme.GlassBorderWidth * 0.5
						p.Border(ui.Rect{X: r.X + half, Y: r.Y + half, W: r.W - theme.GlassBorderWidth, H: r.H - theme.GlassBorderWidth}, g.ListSelectedBorder, theme.GlassBorderWidth, theme.RadiusSM)
					}
				})
			}

			row.Children(func() {
				// Leading gutter aligned to first text line (theme.LineTitle = 22px).
				gutter := ui.Row().Key(fmt.Sprintf("mm-out-gut-%s-%d", id, node.ID)).
					Style(style.Height(theme.LineTitle), style.Align(style.Center), style.NoShrink(true))
				gutter.Children(func() {
					// Fold chevron slot (14px).
					if hasKids {
						// Starts 2px right of the parent's guide line so the two never touch.
						foldBtn := ui.ButtonBase().Key(fmt.Sprintf("mm-out-fold-%s-%d", id, node.ID)).
							Style(style.Width(outlineFoldSlotW-2), style.Height(theme.LineTitle), style.Margin(0, 0, 0, 2), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusXS), style.Cursor(style.CursorPointer), style.NoShrink(true)).KeepFocus().
							Label(theme.Tr("折叠或展开分支", "Toggle branch fold"))
						foldBtn.Children(func() {
							ui.Show(func() bool { return node.Folded || focused || rowHoverSig.Get() }, func() {
								iconGlyph := icons.ChevronDown
								if node.Folded {
									iconGlyph = icons.ChevronRight
								}
								fg := pal.TextSecondary.Alpha(0.75)
								if node.Folded {
									fg = pal.Text
								}
								icons.DrawAnimated(iconGlyph, theme.IconMicro, pal.MonoIconColors(fg), false)
							})
						})
						foldBtn.OnClick(func() {
							st.setOutlineFolded(node, !node.Folded)
							bui.InvalidateContext(c)
						})
					} else {
						ui.Box().Style(style.Width(outlineFoldSlotW), style.Height(theme.LineTitle), style.NoShrink(true))
					}

					// Bullet / Todo checkbox slot (20px), aligned with Block editor's list_marker.go.
					markCell := ui.Row().Key(fmt.Sprintf("mm-out-mk-%s-%d", id, node.ID)).
						Style(style.Width(outlineMarkSlotW), style.Height(theme.LineTitle), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true))
					markCell.Children(func() {
						if node.Task != nil {
							st.renderOutlineCheckbox(id, node, cb)
						} else {
							st.renderOutlineBullet(id, node, depth, hasKids, focused)
						}
					})
				})

				// Direct-edit multi-line text area (Mubu flow).
				hasLink := strings.TrimSpace(node.Link) != ""
				linkBroken := hasLink && st.resolveLinkStatusCached(c.Now(), node.Link, cb) == LinkStatusBroken
				draftSig := st.outlineDraftSignal(node.ID, node.Text)
				txtCol := pal.Text
				if hasLink {
					if linkBroken {
						txtCol = pal.Warning
					} else {
						txtCol = pal.Accent
					}
				}
				if node.Task != nil && *node.Task {
					txtCol = pal.TextSecondary.Alpha(0.62)
				}
				weight := theme.WeightRegular
				if depth == 0 {
					weight = theme.WeightControl
				}

				ta := ui.TextAreaBase(draftSig).
					Lines(1, 200).
					Placeholder(theme.Tr("输入内容…", "Type something…"))
				ta.Key(fmt.Sprintf("mm-out-ta-%s-%d", id, node.ID)).
					Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Margin(0, 0, 0, theme.Space4), style.Padding(0, theme.Space2), style.Background(style.Transparent), style.BorderWidth(0), style.Font(theme.ResolvedEditorFont()), style.FontSize(theme.FontBody), style.FontWeight(style.Weight(
						weight)), style.FixedLineHeight(theme.LineTitle), style.TextColor(txtCol), style.CaretColor(pal.Accent), style.SelectionColor(pal.EditorSelectionBG()), style.PlaceholderColor(pal.Placeholder)).
					Scrollbars(false).
					Label(theme.Tr("大纲节点", "Outline item"))
				bui.InputEditMenu(ta.Element)
				if cb.ReadOnly {
					ta.ReadOnly(true)
				}

				nodeID := node.ID
				if st.OutlineInsertNewlineID == nodeID && !cb.ReadOnly {
					st.OutlineInsertNewlineID = 0
					s0, s1 := ta.TextSelection()
					ta.ReplaceText(s0, s1, "\n")
				}
				composing := ta.Composing()
				if composing {
					st.OutlineComposing = true
				}
				liveComposing := composing
				ta.ObserveInput(func(ev ui.InputEvent) {
					switch ev.Kind {
					case ui.InputCompose:
						liveComposing = ev.Text != ""
						st.OutlineComposing = liveComposing
					case ui.InputText, ui.InputCommand:
						liveComposing = false
						st.OutlineComposing = false
					}
				})
				queueNodeAction := func(act *outlineAction) bool {
					st.outlinePending = act
					bui.InvalidateContext(c)
					return true
				}
				ta.OnTextKey(bui.WithHostChords(func(k ui.TextKey) bool {
					if k.Key == ui.KeyUnknown || liveComposing {
						return false
					}
					if st.captureBlockTextKey(k) {
						st.commitOutlineLiveText(nodeID, k.Text(), cb)
						bui.InvalidateContext(c)
						return true
					}
					if !st.FindOpen && cb.OnHostNavKey != nil && cb.OnHostNavKey(k.Key, k.Mods) {
						st.commitOutlineLiveText(nodeID, k.Text(), cb)
						bui.InvalidateContext(c)
						return true
					}
					live := k.Text()
					s0, s1 := st.estimateOutlineSelection(nodeID, live)
					if st.outlineRangeActive() && st.OutlineRangeAnchor == nodeID {
						if st.outlineRangeKey(k, nodeID, cb.ReadOnly) {
							bui.InvalidateContext(c)
							return true
						}
					}
					switch {
					case k.Mods == ui.Shift && k.Key == ui.KeyUp && !strings.ContainsRune(string([]rune(live)[:s0]), '\n'),
						k.Mods == ui.Shift && k.Key == ui.KeyDown && !strings.ContainsRune(string([]rune(live)[s1:]), '\n'):
						// Mubu: Shift+↑↓ past the first / last text line selects whole rows.
						return queueNodeAction(&outlineAction{kind: outlineActRangeStart, nodeID: nodeID})
					case isMMPrimaryMod(k.Mods) && k.Key == ui.KeyV && !cb.ReadOnly:
						if strings.Contains(strings.TrimSpace(bui.ServicesFrom(c).ReadClipboard()), "\n") {
							return queueNodeAction(&outlineAction{kind: outlineActPaste, nodeID: nodeID, text: live, selStart: s0, selEnd: s1})
						}
					case isMMPrimaryMod(k.Mods) && k.Key == ui.KeyZ:
						if !cb.ReadOnly {
							return queueNodeAction(&outlineAction{kind: outlineActUndo})
						}
					case isOutlineRedoKey(k.Mods, k.Key):
						if !cb.ReadOnly {
							return queueNodeAction(&outlineAction{kind: outlineActRedo})
						}
					case (isMMPrimaryShiftMod(k.Mods) && k.Key == ui.KeyPeriod) || (isMMPrimaryAltMod(k.Mods) && k.Key == ui.KeySlash):
						return queueNodeAction(&outlineAction{kind: outlineActToggleFoldAll})
					case (isMMPrimaryMod(k.Mods) && k.Key == ui.KeyPeriod) || (isMMPrimaryMod(k.Mods) && k.Key == ui.KeySlash):
						return queueNodeAction(&outlineAction{kind: outlineActToggleFold, nodeID: nodeID, text: live, selStart: s0, selEnd: s1})
					case isMMPrimaryMod(k.Mods) && k.Key == ui.KeyD:
						if !cb.ReadOnly {
							return queueNodeAction(&outlineAction{kind: outlineActDuplicate, nodeID: nodeID, text: live, selStart: s0, selEnd: s1})
						}
					case isMMPrimaryMod(k.Mods) && k.Key == ui.KeyL:
						if !cb.ReadOnly {
							return queueNodeAction(&outlineAction{kind: outlineActEditLink, nodeID: nodeID, text: live, selStart: s0, selEnd: s1})
						}
					case isMMPrimaryAltMod(k.Mods) && k.Key == ui.KeyT:
						if !cb.ReadOnly {
							return queueNodeAction(&outlineAction{kind: outlineActToggleTaskProp, nodeID: nodeID, text: live, selStart: s0, selEnd: s1})
						}
					case isMMPrimaryMod(k.Mods) && k.Key == ui.KeyEnter:
						if !cb.ReadOnly {
							return queueNodeAction(&outlineAction{kind: outlineActToggleTask, nodeID: nodeID, text: live, selStart: s0, selEnd: s1})
						}
					case k.Mods == ui.Alt && k.Key == ui.KeyUp:
						if !cb.ReadOnly {
							return queueNodeAction(&outlineAction{kind: outlineActMoveUp, nodeID: nodeID, text: live, selStart: s0, selEnd: s1})
						}
					case k.Mods == ui.Alt && k.Key == ui.KeyDown:
						if !cb.ReadOnly {
							return queueNodeAction(&outlineAction{kind: outlineActMoveDown, nodeID: nodeID, text: live, selStart: s0, selEnd: s1})
						}
					case k.Mods == ui.Alt && k.Key == ui.KeyEnter:
						if !cb.ReadOnly {
							st.OutlineInsertNewlineID = nodeID
							bui.InvalidateContext(c)
							return true
						}
					case k.Mods == 0 && k.Key == ui.KeyEnter:
						if !cb.ReadOnly {
							return queueNodeAction(&outlineAction{kind: outlineActNodeEnter, nodeID: nodeID, text: live, selStart: s0, selEnd: s1})
						}
					case k.Mods == ui.Shift && k.Key == ui.KeyEnter:
						// Shift+Enter inserts a line break inside the current outline node.
						return false
					case k.Mods == 0 && k.Key == ui.KeyTab:
						if !cb.ReadOnly {
							return queueNodeAction(&outlineAction{kind: outlineActIndent, nodeID: nodeID, text: live, selStart: s0, selEnd: s1})
						}
						return true
					case k.Mods == ui.Shift && k.Key == ui.KeyTab:
						if !cb.ReadOnly {
							return queueNodeAction(&outlineAction{kind: outlineActOutdent, nodeID: nodeID, text: live, selStart: s0, selEnd: s1})
						}
						return true
					case k.Mods == 0 && k.Key == ui.KeyBackspace:
						if !cb.ReadOnly && s0 == 0 && s1 == 0 {
							return queueNodeAction(&outlineAction{kind: outlineActBackspaceStart, nodeID: nodeID, text: live, selStart: 0, selEnd: 0})
						}
					case k.Mods == 0 && k.Key == ui.KeyUp:
						runes := []rune(live)
						if !strings.ContainsRune(string(runes[:s0]), '\n') {
							return queueNodeAction(&outlineAction{kind: outlineActArrowUp, nodeID: nodeID, text: live, selStart: s0, selEnd: s1})
						}
					case k.Mods == 0 && k.Key == ui.KeyDown:
						runes := []rune(live)
						if !strings.ContainsRune(string(runes[s1:]), '\n') {
							return queueNodeAction(&outlineAction{kind: outlineActArrowDown, nodeID: nodeID, text: live, selStart: s0, selEnd: s1})
						}
					case k.Mods == 0 && k.Key == ui.KeyEscape:
						if st.TutorialOpen || st.ShortcutsOpen || st.ExportMenuOpen || st.ImportResult != nil || st.LinkNodeID != 0 {
							return false
						}
						if st.OutlineZoomID != 0 {
							return queueNodeAction(&outlineAction{kind: outlineActZoomOut})
						}
						if fullscreen {
							return queueNodeAction(&outlineAction{kind: outlineActExitFullscreen})
						}
					}
					return false
				}))

				if st.OutlineFocusPending && st.OutlineFocusID == nodeID {
					if st.OutlineFocusPreventScroll {
						ta.Focus(ui.FocusOptions{PreventScroll: true})
						st.OutlineFocusPreventScroll = false
					} else {
						ta.Focus()
					}
					st.OutlineFocusPending = false
					*focusJustMoved = true
					if st.OutlineCaretPending {
						pos := clampInt(st.OutlineCaretTarget, 0, utf8.RuneCountInString(draftSig.Peek()))
						ta.SetTextSelection(pos, pos)
						st.OutlineCaretPending = false
						st.OutlineSelNodeID = nodeID
						st.OutlineSelStart = pos
						st.OutlineSelEnd = pos
						st.OutlineSelRuneLen = utf8.RuneCountInString(draftSig.Peek())
					}
				}

				taFocused := ta.Focused()
				if !st.OutlineFocusPending && !*focusJustMoved && taFocused {
					if st.OutlineFocusID != nodeID {
						bui.InvalidateContext(c)
					}
					st.OutlineFocusID = nodeID
					st.SelectedID = nodeID
					s0, s1 := ta.TextSelection()
					st.OutlineSelNodeID = nodeID
					st.OutlineSelStart = s0
					st.OutlineSelEnd = s1
					st.OutlineSelRuneLen = utf8.RuneCountInString(draftSig.Peek())
				}

				ta.OnChange(func() {
					if cb.ReadOnly {
						return
					}
					st.clearOutlineRange()
					next := normalizeNodeLineEndings(draftSig.Peek())
					if done, stripped, matched := matchOutlineTodoPrefix(next); node.Task == nil && matched {
						_, caret := ta.TextSelection()
						prefixLen := len(next) - len(stripped)
						st.pushUndo()
						st.OutlineUndoNodeID = 0
						node.Task = BoolPtr(done)
						node.Text = stripped
						draftSig.Set(stripped)
						st.commitChange(cb)
						st.focusOutlineNode(nodeID, max(0, caret-prefixLen))
						bui.InvalidateContext(c)
					} else if next != node.Text {
						if st.OutlineUndoNodeID != nodeID {
							st.pushUndo()
							st.OutlineUndoNodeID = nodeID
						}
						node.Text = next
						st.commitChange(cb)
					}
				})

				// Drop indicator: a line above / below, or an indented line for "as child".
				if dropPos != DropNone {
					left := outlineFoldSlotW + outlineMarkSlotW*0.5
					indAttrs := []style.Attr{style.Position(style.Absolute), style.Right(0), style.Height(2), style.Radius(theme.RadiusPill), style.Background(pal.Accent), style.ZIndex(2)}
					switch dropPos {
					case DropBefore:
						indAttrs = append(indAttrs, style.Top(-2))
					case DropInside:
						indAttrs = append(indAttrs, style.Bottom(-2))
						left += outlineIndentStep
					default:
						indAttrs = append(indAttrs, style.Bottom(-2))
					}
					indAttrs = append(indAttrs, style.Left(left))
					ui.Box().Key(fmt.Sprintf("mm-out-drop-%s-%d", id, node.ID)).Style(indAttrs...)
				}

				// Link jump button stays in-flow; hover/focus quick actions float over the right edge
				// so the TextArea width never shrinks and re-wraps on hover/focus transitions.
				if hasLink {
					linkTrail := ui.Row().Key(fmt.Sprintf("mm-out-trail-%s-%d", id, node.ID)).
						Style(style.Height(theme.LineTitle), style.Align(style.Center), style.Margin(0, 0, 0, theme.Space4), style.NoShrink(true))
					linkTrail.Children(func() {
						st.renderOutlineLinkBadge(fmt.Sprintf("mm-out-link-%s-%d", id, node.ID), node, false, cb)
					})
				}
				showActions := !cb.ReadOnly && (rowHovered || focused || taFocused || st.LinkNodeID == node.ID)
				if showActions {
					rightOffset := theme.Space6
					if hasLink {
						rightOffset += theme.HeightMicro + theme.Space4
					}
					actOverlay := ui.Row().Key(fmt.Sprintf("mm-out-act-wrap-%s-%d", id, node.ID)).
						Style(style.Position(style.Absolute), style.Top(theme.Space2), style.Right(rightOffset), style.Height(theme.LineTitle), style.Align(style.Center), style.Gap(theme.Space2), style.Padding(0, theme.Space2, 0, theme.Space2), style.Radius(theme.RadiusSM), style.Background(pal.Paper.Alpha(0.92)), style.ZIndex(3))
					actOverlay.Children(func() {
						st.renderOutlineNodeQuickActions(fmt.Sprintf("mm-out-act-%s-%d", id, node.ID), node, !node.IsTopic(), cb)
					})
				}
			})

			// Children with vertical Block-style ListGuide aligned to the parent bullet center.
			if hasKids && !node.Folded {
				chWrap := ui.Column().Key(fmt.Sprintf("mm-out-ch-%s-%d", id, node.ID)).
					Style(style.Width(style.Fill), style.Padding(0, 0, 0, outlineIndentStep), style.Gap(theme.Space2))
				chWrap.Children(func() {
					// Plain guide line: decoration only, folding lives on the chevron.
					guide := ui.Box().Key(fmt.Sprintf("mm-out-guide-%s-%d", id, node.ID)).
						Style(style.Position(style.Absolute), style.Top(0), style.Bottom(theme.Space4), style.Left(outlineGuideX-0.5), style.Width(1)).IgnoreInput(true)
					guide.Draw(func(p *ui.Painter, r ui.Rect) {
						cx := float32(math.Round(float64(r.X + r.W*0.5)))
						p.Line(cx, r.Y, cx, r.Y+r.H, 1, pal.ListGuide)
					})
					st.renderOutlineBranch(id, node, depth+1, fullscreen, focusJustMoved, cb)
				})
			}
		})
	}
}

func (st *BlockState) renderOutlineBullet(id string, node *Node, depth int, hasKids, focused bool) {
	c := ui.Current()
	pal := theme.Ocean()
	foldedHalo := hasKids && node.Folded
	btnAttrs := []style.Attr{style.Width(18), style.Height(18), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusPill), style.Cursor(style.CursorPointer)}
	if foldedHalo {
		alpha := float32(0.16)
		if pal.Dark {
			alpha = 0.24
		}
		btnAttrs = append(btnAttrs, style.Background(pal.Accent.Alpha(alpha)), style.Hover(style.BorderWidth(1), style.BorderColor(pal.Accent)))
	} else {
		btnAttrs = append(btnAttrs, style.Hover(style.Background(pal.Hover)))
	}
	btn := ui.ButtonBase().Key(fmt.Sprintf("mm-out-bul-%s-%d", id, node.ID)).
		Style(btnAttrs...).KeepFocus().
		Label(theme.Tr("聚焦此分支", "Zoom into branch"))
	bui.Tooltip(btn, theme.Tr("点击聚焦此分支", "Zoom into branch"))

	// Mirror Block editor's 3-tier list bullet hierarchy (internal/editor/list_marker.go).
	dotSz := float32(5)
	if depth == 0 {
		dotSz = 6
	}
	btn.Children(func() {
		color := pal.ListBullet
		if depth == 0 || focused || foldedHalo {
			color = pal.Accent
		}
		if depth >= 2 && !foldedHalo {
			ui.Box().Style(style.Width(dotSz), style.Height(dotSz), style.Radius(theme.RadiusPill), style.BorderWidth(1.25), style.BorderColor(color))
		} else {
			ui.Box().Style(style.Width(dotSz), style.Height(dotSz), style.Radius(theme.RadiusPill), style.Background(color))
		}
	})
	btn.OnClick(func() {
		st.outlinePending = &outlineAction{kind: outlineActZoomTo, nodeID: node.ID}
		bui.InvalidateContext(c)
	})
}

// renderOutlineCheckbox mirrors Block editor's native Ocean Paper todo checkbox
// (16x16, RadiusSM, TodoBG/TodoRing + tactile spring Accent check glyph).
func (st *BlockState) renderOutlineCheckbox(id string, node *Node, cb Callbacks) {
	c := ui.Current()
	pal := theme.Ocean()
	checked := node.Task != nil && *node.Task
	bg := pal.TodoBG
	bd := pal.TodoRing
	if checked {
		bd = pal.TodoRingHover
	}
	hoverAttrs := []style.Attr{style.BorderColor(pal.TodoRingHover)}
	if checked {
		hoverAttrs = append(hoverAttrs, style.Background(pal.Selected))
	}
	cbBtn := ui.ButtonBase().Key(fmt.Sprintf("mm-out-cb-%s-%d", id, node.ID)).
		Style(style.Width(16), style.Height(16), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer), style.Hover(hoverAttrs...)).
		Disabled(cb.ReadOnly).KeepFocus().
		Label(theme.Tr("待办复选框", "Todo checkbox"))
	bui.AnimateSurfaceColors(cbBtn, bg, bd, true)
	bui.TactileButton(cbBtn, false, false, cb.ReadOnly)
	cbBtn.Children(func() {
		if checked {
			ui.Box().Style(style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				icons.DrawAnimated(icons.Check, theme.IconMicro, pal.MinimalIconColors(pal.Accent), true)
			})
		}
	})
	cbBtn.OnClick(func() {
		if !cb.ReadOnly {
			st.opFlipTaskDone(node, cb)
			bui.InvalidateContext(c)
		}
	})
}

func outlineLinkBadgeLabel(target string, status LinkStatus) string {
	s := strings.TrimSpace(target)
	if status == LinkStatusExternal {
		for _, pfx := range []string{"https://", "http://", "mailto:"} {
			if len(s) > len(pfx) && strings.EqualFold(s[:len(pfx)], pfx) {
				s = s[len(pfx):]
				break
			}
		}
		return strings.TrimRight(s, "/")
	}
	s = strings.ReplaceAll(s, "\\", "/")
	if idx := strings.LastIndex(s, "/"); idx >= 0 && idx+1 < len(s) {
		s = s[idx+1:]
	}
	s = strings.TrimSuffix(s, ".md")
	s = strings.TrimSuffix(s, ".MD")
	if s == "" {
		return strings.TrimSpace(target)
	}
	return s
}

func (st *BlockState) renderOutlineLinkBadge(key string, node *Node, showLabel bool, cb Callbacks) {
	c := ui.Current()
	pal := theme.Ocean()
	target := strings.TrimSpace(node.Link)
	status := st.resolveLinkStatusCached(c.Now(), target, cb)

	glyph := icons.TbLink
	tip := target
	switch status {
	case LinkStatusBroken:
		glyph = icons.LinkOff
		tip = theme.Tr("目标笔记不存在，点击重连：", "Missing note, click to reconnect: ") + target
	case LinkStatusExternal:
		glyph = icons.LinkOpen
	}

	var fg, bg, bd, hovBG, hovBD, prsBG, prsBD style.Color
	hasBorder := false
	switch status {
	case LinkStatusBroken:
		fg = pal.Warning
		bg = pal.WarningSurface
		bd = pal.Warning.Alpha(0.45)
		hovBG = pal.Warning.Alpha(0.20)
		hovBD = pal.Warning
		prsBG = pal.Warning.Alpha(0.26)
		prsBD = pal.Warning
		hasBorder = true
	default:
		fg = pal.Accent
		if showLabel {
			bg = pal.Accent.Alpha(0.10)
			bd = pal.Accent.Alpha(0.32)
			hovBG = pal.SelectionBG
			hovBD = pal.Accent.Alpha(0.65)
			prsBG = pal.SelectionBG
			prsBD = pal.Accent
			hasBorder = true
		} else {
			bg = style.Transparent
			bd = style.Transparent
			hovBG = pal.Hover
			prsBG = pal.Selected
		}
	}

	btnAttrs := []style.Attr{style.Align(style.Center), style.Cursor(style.CursorPointer)}
	if showLabel {
		btnAttrs = append(btnAttrs, style.Height(theme.HeightMicro), style.Padding(0, theme.Space8), style.Radius(theme.RadiusPill), style.Gap(theme.Space4), style.MaxWidth(220), style.Shrink(0))
	} else {
		btnAttrs = append(btnAttrs, style.Width(theme.HeightMicro), style.Height(theme.HeightMicro), style.Justify(style.Center), style.Radius(theme.RadiusXS), style.Shrink(0))
	}
	if hasBorder {
		btnAttrs = append(btnAttrs, style.Hover(style.Background(hovBG), style.BorderColor(hovBD)), style.Pressed(style.Background(prsBG), style.BorderColor(prsBD)))
	} else {
		btnAttrs = append(btnAttrs, style.Hover(style.Background(hovBG)), style.Pressed(style.Background(prsBG)))
	}
	btn := ui.ButtonBase().Key(key).Style(btnAttrs...).Label(tip)
	if status == LinkStatusBroken {
		rows := []bui.TooltipRow{
			{
				Trigger:     theme.Tr("目标笔记不存在", "Missing note"),
				TriggerTone: bui.TooltipToneDanger,
				Badge:       theme.Tr("点击重连", "Click to reconnect"),
			},
		}
		if target != "" {
			rows = append(rows, bui.TooltipRow{Detail: target})
		}
		bui.RichTooltip(btn, bui.TooltipSpec{Rows: rows})
	} else {
		bui.Tooltip(btn, tip)
	}

	bui.AnimateSurfaceColors(btn, bg, bd, hasBorder)
	bui.TactileButton(btn, false, false, false)
	btn.Children(func() {
		icons.DrawAnimated(glyph, theme.IconMicro, pal.DuoIconColors(fg), false)
		if showLabel {
			ui.Text(outlineLinkBadgeLabel(target, status)).
				Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(fg), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
		}
	})
	btn.OnClick(func() {
		st.openNodeLink(c.Now(), node, cb)
		bui.InvalidateContext(c)
	})
}

func (st *BlockState) renderOutlineNodeQuickActions(keyPrefix string, node *Node, allowDelete bool, cb Callbacks) {
	c := ui.Current()
	pal := theme.Ocean()
	bui.IconButton(icons.Plus, bui.IconButtonOptions{
		ID:       keyPrefix + "-add",
		Label:    theme.Tr("添加子节点", "Add child"),
		Tooltip:  theme.Tr("添加子节点", "Add child"),
		Variant:  bui.IconPlain,
		Size:     theme.HeightMicro,
		IconSize: theme.IconMicro,
		Radius:   theme.RadiusXS,
	}).OnClick(func() {
		st.outlinePending = &outlineAction{kind: outlineActAddChild, nodeID: node.ID}
		bui.InvalidateContext(c)
	})

	hasLink := strings.TrimSpace(node.Link) != ""
	linkBroken := hasLink && st.resolveLinkStatusCached(c.Now(), node.Link, cb) == LinkStatusBroken
	linkGlyph := icons.TbLink
	linkTip := theme.Tr("添加链接", "Add link")
	if linkBroken {
		linkGlyph = icons.LinkEdit
		linkTip = theme.Tr("重新选择链接", "Reconnect link")
	} else if hasLink {
		linkGlyph = icons.LinkEdit
		linkTip = theme.Tr("编辑链接", "Edit link")
	}
	linkOpts := bui.IconButtonOptions{
		ID:       keyPrefix + "-link",
		Label:    linkTip,
		Tooltip:  linkTip,
		Variant:  bui.IconPlain,
		Size:     theme.HeightMicro,
		IconSize: theme.IconMicro,
		Radius:   theme.RadiusXS,
	}
	if linkBroken {
		linkOpts.RestColor = pal.Warning
	} else if hasLink {
		linkOpts.RestColor = pal.Accent
	}
	bui.IconButton(linkGlyph, linkOpts).OnClick(func() {
		if linkBroken {
			st.beginLinkEditBroken(node)
		} else {
			st.beginLinkEdit(node)
		}
		bui.InvalidateContext(c)
	})

	if allowDelete {
		bui.IconButton(icons.Trash, bui.IconButtonOptions{
			ID:       keyPrefix + "-del",
			Label:    theme.Tr("删除分支", "Delete branch"),
			Tooltip:  theme.Tr("删除分支", "Delete branch"),
			Variant:  bui.IconPlain,
			Size:     theme.HeightMicro,
			IconSize: theme.IconMicro,
			Radius:   theme.RadiusXS,
			Danger:   true,
		}).OnClick(func() {
			st.outlinePending = &outlineAction{kind: outlineActDeleteNode, nodeID: node.ID}
			bui.InvalidateContext(c)
		})
	}
}

func matchOutlineTodoPrefix(s string) (done bool, rest string, ok bool) {
	switch {
	case strings.HasPrefix(s, "[] "):
		return false, s[3:], true
	case strings.HasPrefix(s, "[ ] "):
		return false, s[4:], true
	case strings.HasPrefix(s, "[x] "), strings.HasPrefix(s, "[X] "):
		return true, s[4:], true
	default:
		return false, s, false
	}
}

func (st *BlockState) applyOutlineAction(act *outlineAction, fullscreen bool, cb Callbacks) {
	c := ui.Current()
	if act == nil || st.Root == nil {
		return
	}
	activeRoot := st.outlineActiveRoot()
	if activeRoot == nil {
		return
	}
	if st.applyOutlineExtAction(act, activeRoot, cb) {
		return
	}

	switch act.kind {
	case outlineActUndo:
		st.OutlineUndoNodeID = 0
		st.opUndo(cb)
		// TODO(mygo 1.0): c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)
		bui.InvalidateContext(c)
		return
	case outlineActRedo:
		st.OutlineUndoNodeID = 0
		st.opRedo(cb)
		bui.InvalidateContext(c)
		return
	case outlineActToggleFoldAll:
		st.outlineToggleFoldAll()
		bui.InvalidateContext(c)
		return
	case outlineActZoomTo:
		if target := st.Root.FindByID(act.nodeID); target != nil {
			st.OutlineZoomID = target.ID
			if target == st.Root {
				st.OutlineZoomID = 0
			}
			target.Folded = false
			st.focusOutlineNode(target.ID, utf8.RuneCountInString(target.Text))
			bui.InvalidateContext(c)
		}
		return
	case outlineActZoomOut:
		if activeRoot != st.Root && !activeRoot.IsTopic() {
			if activeRoot.Parent == st.Root {
				st.OutlineZoomID = 0
			} else {
				st.OutlineZoomID = activeRoot.Parent.ID
			}
			activeRoot.Parent.Folded = false
			st.focusOutlineNode(activeRoot.ID, utf8.RuneCountInString(activeRoot.Text))
		} else {
			st.OutlineZoomID = 0
		}
		bui.InvalidateContext(c)
		return
	case outlineActExitFullscreen:
		if fullscreen {
			st.ExitFullscreen(cb)
			bui.InvalidateContext(c)
		}
		return
	case outlineActTitleEnter:
		section := st.outlineSection(activeRoot, act.nodeID)
		if cb.ReadOnly {
			return
		}
		if len(section.Children) == 0 {
			st.pushUndo()
			st.OutlineUndoNodeID = 0
			created := &Node{ID: st.allocID(), Text: "", Parent: section}
			section.Children = append(section.Children, created)
			st.commitChange(cb)
			st.focusOutlineNode(created.ID, 0)
		} else {
			first := section.Children[0]
			st.focusOutlineNode(first.ID, 0)
		}
		bui.InvalidateContext(c)
		return
	case outlineActTitleDown:
		section := st.outlineSection(activeRoot, act.nodeID)
		if len(section.Children) > 0 {
			first := section.Children[0]
			st.focusOutlineNode(first.ID, 0)
			bui.InvalidateContext(c)
		}
		return
	case outlineActAddChild:
		if cb.ReadOnly {
			return
		}
		target := activeRoot.FindByID(act.nodeID)
		if target == nil {
			return
		}
		st.pushUndo()
		st.OutlineUndoNodeID = 0
		target.Folded = false
		created := &Node{ID: st.allocID(), Text: "", Parent: target}
		target.Children = append(target.Children, created)
		st.commitChange(cb)
		st.focusOutlineNode(created.ID, 0)
		bui.InvalidateContext(c)
		return
	case outlineActEditLink:
		if cb.ReadOnly {
			return
		}
		target := activeRoot.FindByID(act.nodeID)
		if target == nil {
			return
		}
		live := normalizeNodeLineEndings(act.text)
		if live != target.Text {
			st.pushUndo()
			target.Text = live
			st.commitChange(cb)
		}
		st.beginLinkEdit(target)
		bui.InvalidateContext(c)
		return
	}

	node := activeRoot.FindByID(act.nodeID)
	if node == nil || node == activeRoot {
		return
	}
	live := normalizeNodeLineEndings(act.text)

	switch act.kind {
	case outlineActDuplicate:
		if cb.ReadOnly || (node.IsTopic() && !st.Root.Virtual) {
			return
		}
		node.Text = live
		st.pushUndo()
		st.OutlineUndoNodeID = 0
		cp := node.Clone()
		cp.HasPos = false // a copied central topic finds its own free spot
		st.NextID = cp.AssignIDs(st.NextID)
		cp.Parent = node.Parent
		idx := node.IndexInParent()
		kids := node.Parent.Children
		kids = append(kids, nil)
		copy(kids[idx+2:], kids[idx+1:])
		kids[idx+1] = cp
		node.Parent.Children = kids
		st.SelectedID = cp.ID
		st.commitChange(cb)
		st.focusOutlineNode(cp.ID, utf8.RuneCountInString(cp.Text))
		bui.InvalidateContext(c)
	case outlineActToggleTaskProp:
		if cb.ReadOnly {
			return
		}
		node.Text = live
		st.OutlineUndoNodeID = 0
		st.opToggleTask(node, cb)
		st.focusOutlineNode(node.ID, act.selStart)
		bui.InvalidateContext(c)
	case outlineActDeleteNode:
		if cb.ReadOnly || !isDeletable(node) {
			return
		}
		wasTopic := node.IsTopic()
		parent := node.Parent
		idx := node.IndexInParent()
		if idx < 0 {
			return
		}
		st.pushUndo()
		st.OutlineUndoNodeID = 0
		if st.LinkNodeID != 0 && (st.LinkNodeID == node.ID || node.FindByID(st.LinkNodeID) != nil) {
			st.LinkNodeID = 0
			st.LinkBrokenNotice = false
		}
		parent.Children = append(parent.Children[:idx], parent.Children[idx+1:]...)
		st.commitChange(cb)
		if st.OutlineFocusID == 0 || st.OutlineFocusID == node.ID || node.FindByID(st.OutlineFocusID) != nil {
			var nextFocus *Node
			if wasTopic && idx-1 >= 0 {
				// Land on the last visible line of the previous central topic.
				prevTopic := parent.Children[idx-1]
				nextFocus = prevTopic
				if flat := outlineVisibleNodes(prevTopic); len(flat) > 0 {
					nextFocus = flat[len(flat)-1]
				}
			} else if idx < len(parent.Children) {
				nextFocus = parent.Children[idx]
			} else if idx-1 >= 0 {
				nextFocus = parent.Children[idx-1]
			} else {
				nextFocus = parent
			}
			if nextFocus != nil {
				st.focusOutlineNode(nextFocus.ID, utf8.RuneCountInString(nextFocus.Text))
			}
		}
		bui.InvalidateContext(c)
	case outlineActToggleFold:
		if len(node.Children) > 0 {
			node.Folded = !node.Folded
			st.focusOutlineNode(node.ID, act.selStart)
			bui.InvalidateContext(c)
		}

	case outlineActToggleTask:
		if cb.ReadOnly {
			return
		}
		node.Text = live
		st.OutlineUndoNodeID = 0
		st.opToggleTaskDoneOrCreate(node, cb)
		st.focusOutlineNode(node.ID, act.selStart)
		bui.InvalidateContext(c)

	case outlineActNodeEnter:
		if cb.ReadOnly || node.IsTopic() {
			return
		}
		st.pushUndo()
		st.OutlineUndoNodeID = 0
		runes := []rune(live)
		s0 := clampInt(act.selStart, 0, len(runes))
		s1 := clampInt(act.selEnd, s0, len(runes))

		var inheritedTask *bool
		if node.Task != nil {
			inheritedTask = BoolPtr(false)
		}

		// At the start of a non-empty node, insert above and keep the caret in place.
		if s0 == 0 && s1 == 0 && len(runes) > 0 {
			node.Text = live
			idx := node.IndexInParent()
			blank := &Node{ID: st.allocID(), Task: inheritedTask, Parent: node.Parent}
			node.Parent.Children = append(node.Parent.Children, nil)
			copy(node.Parent.Children[idx+1:], node.Parent.Children[idx:])
			node.Parent.Children[idx] = blank
			st.commitChange(cb)
			st.focusOutlineNode(node.ID, 0)
			bui.InvalidateContext(c)
			return
		}

		before := string(runes[:s0])
		after := string(runes[s1:])
		node.Text = before

		created := &Node{ID: st.allocID(), Text: after, Task: inheritedTask}

		// Mubu flow: Enter at end of an expanded parent inserts as its first child; otherwise inserts sibling below.
		if after == "" && len(node.Children) > 0 && !node.Folded {
			created.Parent = node
			node.Children = append([]*Node{created}, node.Children...)
		} else {
			idx := node.IndexInParent()
			created.Parent = node.Parent
			node.Parent.Children = append(node.Parent.Children, nil)
			copy(node.Parent.Children[idx+2:], node.Parent.Children[idx+1:])
			node.Parent.Children[idx+1] = created
		}
		st.commitChange(cb)
		st.focusOutlineNode(created.ID, 0)
		bui.InvalidateContext(c)

	case outlineActIndent:
		if cb.ReadOnly || node.IsTopic() {
			return
		}
		idx := node.IndexInParent()
		if idx <= 0 {
			return
		}
		node.Text = live
		st.pushUndo()
		st.OutlineUndoNodeID = 0
		prevSib := node.Parent.Children[idx-1]
		node.Parent.Children = append(node.Parent.Children[:idx], node.Parent.Children[idx+1:]...)
		prevSib.Folded = false
		node.Parent = prevSib
		prevSib.Children = append(prevSib.Children, node)
		st.commitChange(cb)
		st.focusOutlineNode(node.ID, act.selStart)
		bui.InvalidateContext(c)

	case outlineActOutdent:
		if cb.ReadOnly || node.IsTopic() || node.Parent == activeRoot || node.Parent.IsTopic() {
			return
		}
		node.Text = live
		par := node.Parent
		grand := par.Parent
		idx := node.IndexInParent()
		parIdx := par.IndexInParent()
		if idx < 0 || parIdx < 0 {
			return
		}
		st.pushUndo()
		st.OutlineUndoNodeID = 0
		par.Children = append(par.Children[:idx], par.Children[idx+1:]...)
		node.Parent = grand
		grand.Children = append(grand.Children, nil)
		copy(grand.Children[parIdx+2:], grand.Children[parIdx+1:])
		grand.Children[parIdx+1] = node
		st.commitChange(cb)
		st.focusOutlineNode(node.ID, act.selStart)
		bui.InvalidateContext(c)

	case outlineActBackspaceStart:
		if cb.ReadOnly || node.IsTopic() {
			return
		}
		// Match Block editor: Backspace at line start of a todo item converts it back to a bullet first.
		if node.Task != nil {
			node.Text = live
			st.pushUndo()
			st.OutlineUndoNodeID = 0
			node.Task = nil
			st.commitChange(cb)
			st.focusOutlineNode(node.ID, 0)
			bui.InvalidateContext(c)
			return
		}
		if len(node.Children) > 0 {
			return
		}
		flat := outlineVisibleNodes(activeRoot)
		flatIdx := -1
		for i, n := range flat {
			if n.ID == node.ID {
				flatIdx = i
				break
			}
		}
		idx := node.IndexInParent()
		if idx < 0 {
			return
		}
		if live == "" {
			st.pushUndo()
			st.OutlineUndoNodeID = 0
			node.Parent.Children = append(node.Parent.Children[:idx], node.Parent.Children[idx+1:]...)
			st.commitChange(cb)
			if flatIdx > 0 {
				prev := flat[flatIdx-1]
				st.focusOutlineNode(prev.ID, utf8.RuneCountInString(prev.Text))
			} else if len(flat) > 1 {
				st.focusOutlineNode(flat[1].ID, 0)
			} else {
				st.focusOutlineSection(activeRoot)
			}
			bui.InvalidateContext(c)
			return
		}
		if flatIdx > 0 {
			prev := flat[flatIdx-1]
			joinCaret := utf8.RuneCountInString(prev.Text)
			st.pushUndo()
			st.OutlineUndoNodeID = 0
			prev.Text += live
			node.Parent.Children = append(node.Parent.Children[:idx], node.Parent.Children[idx+1:]...)
			st.commitChange(cb)
			st.focusOutlineNode(prev.ID, joinCaret)
			bui.InvalidateContext(c)
		}

	case outlineActMoveUp, outlineActMoveDown:
		if cb.ReadOnly || (node.IsTopic() && !st.Root.Virtual) {
			return
		}
		idx := node.IndexInParent()
		target := idx - 1
		if act.kind == outlineActMoveDown {
			target = idx + 1
		}
		if idx < 0 || target < 0 || target >= len(node.Parent.Children) {
			return
		}
		node.Text = live
		st.pushUndo()
		st.OutlineUndoNodeID = 0
		ch := node.Parent.Children
		ch[idx], ch[target] = ch[target], ch[idx]
		st.commitChange(cb)
		st.focusOutlineNode(node.ID, act.selStart)
		bui.InvalidateContext(c)

	case outlineActArrowUp:
		flat := outlineVisibleNodes(activeRoot)
		for i, n := range flat {
			if n.ID == node.ID {
				if i > 0 {
					prev := flat[i-1]
					st.focusOutlineNode(prev.ID, utf8.RuneCountInString(prev.Text))
				} else {
					st.focusOutlineSection(activeRoot)
				}
				bui.InvalidateContext(c)
				return
			}
		}

	case outlineActArrowDown:
		flat := outlineVisibleNodes(activeRoot)
		for i, n := range flat {
			if n.ID == node.ID && i+1 < len(flat) {
				next := flat[i+1]
				caret := min(act.selStart, utf8.RuneCountInString(next.Text))
				st.focusOutlineNode(next.ID, caret)
				bui.InvalidateContext(c)
				return
			}
		}
	}
}
