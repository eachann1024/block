package editor

import (
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"block/internal/codepreview"
	"block/internal/icons"
	"block/internal/media"
	"block/internal/model"
	"block/internal/plugins"
	"block/internal/theme"
	appUi "block/internal/ui"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	editorHandleWidth        float32 = 54
	editorRowGap             float32 = 14
	editorRightInset         float32 = editorHandleWidth + editorRowGap
	editorMarkerWidth        float32 = 29.68
	editorIndentStep         float32 = editorMarkerWidth / 2
	editorTopPad             float32 = 64
	editorBottomPad          float32 = 160
	virtualizeBlockThreshold         = 80
)

type virtBlockSpanKey struct {
	first model.BlockID
}

type virtBlockEntry struct {
	id model.BlockID
	h  float32
}

// Render draws the block editor, its inline blocks, and all floating overlays/rails.
func (s *Session) Render(viewportWidth float32, readOnly bool) {
	appUi.WithMenuScale(s.menuScale(), func() {
		s.render(viewportWidth, readOnly)
	})
}

func (s *Session) render(viewportWidth float32, readOnly bool) {
	c := ui.Current()
	readOnly = readOnly || s.previewMedia != nil
	if s.doc == nil || len(s.doc.Blocks) == 0 {
		s.doc = model.NewEmptyDoc()
		s.bumpDocRev()
	}
	s.pruneOrphanVideoPlayers()
	s.imageMu.Lock()
	s.imageFrameGen++
	s.trimImageCacheLocked("")
	s.imageMu.Unlock()
	// A pending AI plan must be accepted before the note can be edited.
	s.planBaseReadOnly = readOnly
	s.syncPlanReview()
	readOnly = readOnly || s.planReview != nil
	s.readOnly = readOnly
	s.framePathHover = nil
	s.frameTabChildFocused = false
	s.frameCodeComposing = false
	s.frameImageToolbarBlock = 0
	s.frameDeferredMutations = s.frameDeferredMutations[:0]
	if s.lastPressCmdIntact && (!c.WindowActive().Peek() || c.Modifiers() != ui.Cmd) {
		s.lastPressCmdIntact = false
	}
	s.ensureAnnotationsLoaded()
	s.pollInlineAI()

	winW, winH := appUi.WindowSize(c)
	if viewportWidth <= 0 {
		viewportWidth = winW
	}
	if viewportWidth <= 0 {
		viewportWidth = 1024
	}
	if winH <= 0 {
		winH = 720
	}
	s.viewportWidth = viewportWidth
	s.viewportHeight = winH

	s.jumpAlpha = s.jumpHighlight()
	s.annotFlashAlpha = s.annotationFlashAlpha()
	s.commentBtnPressed = false

	s.handleGlobalShortcuts(readOnly)

	pal := theme.Ocean()
	var root ui.Element
	if s.embedded {
		root = ui.Column().Key("editor-root").Style(style.Width(style.Fill), style.MinWidth(0), style.FontFeatures("")).Ref(&s.rootHandle)
	} else {
		root = ui.Box().Key("editor-root").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(pal.Paper), style.FontFeatures("")).Ref(&s.rootHandle)
	}
	if rb := root.Bounds(); rb.W > 0 && rb.H > 0 {
		s.editorRect = rb
	}
	root.ObserveInput(s.onGutterInput)
	root.OnPointerMove(func(x, y float32) {
		s.lastPointerWin = ui.Point{X: s.editorRect.X + x, Y: s.editorRect.Y + y}
		s.lastPointerInside = true
		if s.typingHidePending {
			s.typingHidePending = false
			s.typingPointer = &ui.Point{X: x, Y: y}
		} else if s.typingPointer != nil && *s.typingPointer != (ui.Point{X: x, Y: y}) {
			s.typingPointer = nil
			if !s.isAnyPointerDragging() {
				appUi.Invalidate()
			}
		}
	})
	root.OnHover(func(in bool) {
		s.lastPointerInside = in
		if !in && s.hoveredBlockRow >= 0 {
			s.hoveredBlockRow = -1
		}
	})
	var ptrX, ptrY float32
	var ptrOver bool
	if s.needsRootPointer() {
		if s.lastPointerInside {
			ptrX = s.lastPointerWin.X - s.editorRect.X
			ptrY = s.lastPointerWin.Y - s.editorRect.Y
			ptrOver = true
		}
		if s.typingHidePending {
			s.typingHidePending = false
			if ptrOver {
				s.typingPointer = &ui.Point{X: ptrX, Y: ptrY}
			} else {
				s.typingPointer = &ui.Point{X: -1, Y: -1}
			}
		} else if s.typingPointer != nil && ptrOver && *s.typingPointer != (ui.Point{X: ptrX, Y: ptrY}) {
			s.typingPointer = nil
		}
	}
	s.frameRoot = root
	defer func() { s.frameRoot = ui.Element{} }()

	animEdgeL, animEdgeR := s.animatedEdgeInsets(root, ptrX, ptrY, ptrOver)
	canvasWidth := max(viewportWidth-animEdgeL-animEdgeR, 0)
	s.viewportWidth = max(canvasWidth, 240)
	editorBounds := s.editorRect
	if editorBounds.W > 0 {
		canvasWidth = min(canvasWidth, max(editorBounds.W-animEdgeL-animEdgeR, 0))
	}
	s.frameAnnotations = s.placeAnnotations(editorBounds.X+animEdgeL, canvasWidth)

	root.Draw(func(p *ui.Painter, r ui.Rect) {
		s.editorRect = r
		s.paintLiveDragOverlay(p, r, pal, true)
	})
	root.DrawOver(func(p *ui.Painter, r ui.Rect) {
		s.editorRect = r
		if len(s.annotations) > 0 && appUi.RectMoved(r, editorBounds, 0.5) && !s.isAnyPointerDragging() {
			s.bumpAnnotRail(c)
		}
		s.paintLiveDragOverlay(p, r, pal, false)
	})

	s.preUpdateBlockDrag()
	s.preUpdateTableExtend()
	s.preUpdateFocusedDrag(root)

	root.Children(func() {
		topPad := s.canvasTopPad()
		bottomPad := s.scale(editorBottomPad)
		bottomMinH := s.scale(120)
		if s.embedded {
			bottomPad = 0
			bottomMinH = 0
		} else if s.minimal {
			bottomPad = minimalBottomPad
			bottomMinH = 36
		}
		if s.dragActive && s.dragSavedHeight > 0 {
			bottomMinH += s.dragSavedHeight
		}
		if savedTableH := s.tableExtendSavedHeight(); savedTableH > 0 {
			bottomMinH += savedTableH
		}

		renderCanvas := func() {
			// Center column: max 672px body + symmetric 68px left/right gutters (54px handle gutter + 14px gap) = 808px (scaled by editor zoom).
			outerMaxW := s.outerFlowWidth()
			// 可编辑时底部留白改成一个占位块，悬停它即可知道指针进了「末尾空白区」，
			// 不必每帧读指针位置（那会让鼠标每动一下就整窗重建）。
			colBottomPad := bottomPad
			if !readOnly {
				colBottomPad = 0
			}
			// TODO(mygo 1.0): .Padding(topPad) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			col := ui.Column().Key("editor-canvas").Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(topPad, animEdgeR, colBottomPad, animEdgeL))
			if s.embedded {
				col.ObserveInput(s.onScrollObserveInput)
				if sb := col.Bounds(); sb.W > 0 && sb.H > 0 {
					s.scrollRect = sb
				}
				col.Draw(func(_ *ui.Painter, r ui.Rect) {
					s.scrollRect = r
				})
				col.DrawOver(func(_ *ui.Painter, r ui.Rect) {
					s.scrollRect = r
				})
			}
			if cb := col.Bounds(); cb.W > 0 && cb.H > 0 {
				s.canvasLayoutOrigin = ui.Point{X: cb.X, Y: cb.Y}
				s.hasCanvasOrigin = true
			} else {
				s.hasCanvasOrigin = false
			}
			if !s.embedded {
				scrollRectSig := s.scrollRectSignal()
				minCanvasBase := s.minCanvasHeight
				col.Style(style.Dynamic(func() style.Attr {
					if minCanvasH := max(minCanvasBase, scrollRectSig.Get().H); minCanvasH > 0 {
						return style.MinHeight(minCanvasH)
					}
					return style.Attr{}
				}))
			}
			if !readOnly {
				col.Style(style.Cursor(style.CursorText))
			}
			svcCanvas := appUi.CurrentServices()
			buildContextMenu := func(m *ui.Menu) {
				canCopy := s.hasNonEmptySelection() || s.hasFocusedAtomicBlock()
				canSelectAll := s.doc != nil && len(s.doc.Blocks) > 0
				if !readOnly {
					m.Item(theme.Tr("剪切", "Cut")).Disabled(!canCopy).OnClick(func() {
						s.CutSelection(svcCanvas)
					})
					m.Item(theme.Tr("拷贝", "Copy")).Disabled(!canCopy).OnClick(func() {
						s.CopySelection(svcCanvas)
					})
					m.Item(theme.Tr("粘贴", "Paste")).OnClick(func() {
						s.PasteFromClipboard(svcCanvas, svcCanvas.ReadClipboard(), false)
					})
					m.Item(theme.Tr("粘贴并匹配样式", "Paste and Match Style")).OnClick(func() {
						s.PastePlainFromClipboard(svcCanvas, svcCanvas.ReadClipboard(), false)
					})
					m.Item(theme.Tr("删除", "Delete")).Disabled(!canCopy).OnClick(func() {
						if s.hasNonEmptySelection() {
							s.DeleteSelection()
						} else if s.hasFocusedAtomicBlock() {
							s.deleteBlock(s.focusedBlock)
						}
					})
					m.Separator()
					m.Item(theme.Tr("全选", "Select All")).Disabled(!canSelectAll).OnClick(func() {
						s.SelectAllBlocks()
					})
				} else {
					m.Item(theme.Tr("拷贝", "Copy")).Disabled(!canCopy).OnClick(func() {
						s.CopySelection(svcCanvas)
					})
					m.Separator()
					m.Item(theme.Tr("全选", "Select All")).Disabled(!canSelectAll).OnClick(func() {
						s.SelectAllBlocks()
					})
				}
				s.appendInlinePathContextMenu(m, svcCanvas, "canvas")
				if s.ExtraContextItems != nil {
					if extra := s.ExtraContextItems(); len(extra) > 0 {
						sepAdded := false
						for _, ex := range extra {
							if ex.Label == "" {
								continue
							}
							if !sepAdded {
								m.Separator()
								sepAdded = true
							}
							it := m.Item(ex.Label)
							if ex.Icon != nil {
								it.Icon(ex.Icon)
							}
							if ex.OnChoose != nil {
								fn := ex.OnChoose
								it.OnClick(func() {
									fn()
									appUi.Invalidate()
								})
							}
						}
					}
				}
			}
			appUi.ContextMenu(col, buildContextMenu)
			s.updateCanvasMouseSelection(root, col, readOnly)

			col.Children(func() {
				// Top margin spacer preserved for layout symmetry; clicks & marquee drags handled by editor-canvas.
				if !readOnly {
					ui.Box().Key("editor-top-margin").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Height(topPad), style.Cursor(style.CursorText))
				}

				s.renderInlineTitle(readOnly)

				scrolling := false
				nextHover := -1
				flow := ui.Column().Key("editor-flow").Style(style.Width(style.Fill))
				if !s.embedded {
					flow.Style(style.MaxWidth(outerMaxW))
				}
				flow.Children(func() {
					s.inBlockFlow = true
					defer func() { s.inBlockFlow = false }()
					virtSig := viewportWidth*1000 + s.zoom()
					nBlocks := len(s.doc.Blocks)
					canVirt := !s.embedded && !s.minimal && nBlocks > virtualizeBlockThreshold
					if !canVirt {
						s.settleVirtDebt()
					}
					s.lastVirtSig = virtSig
					s.virtReady = true

					scrolling = s.IsScrollingForHover(c.Now())
					var frameMeta []frameBlockMeta
					if !canVirt || len(s.folded) > 0 || s.currentDragVirtKey() != 0 {
						frameMeta = s.prepareFrameBlocks()
					}
					renderIdx := func(i int) {
						if s.doc == nil || i < 0 || i >= len(s.doc.Blocks) {
							appUi.Invalidate()
							return
						}
						if frameMeta != nil && i < len(frameMeta) && frameMeta[i].Hidden {
							return
						}
						if handled, hov := s.renderInlineAIPreviewRow(i, readOnly); handled {
							if hov {
								nextHover = i
							}
							return
						}
						if canVirt {
							s.virtIndex.drawing[s.doc.Blocks[i].ID] = struct{}{}
						}
						meta := s.frameBlockMetaAt(i, frameMeta)
						if handled, hov := s.renderPlanReviewRow(i, meta); handled {
							if hov {
								nextHover = i
							}
							return
						}
						hovered := s.renderBlockRowMeta(i, readOnly, meta)
						if hovered {
							nextHover = i
						}
					}

					if canVirt {
						vi := s.ensureVirtIndex(virtSig, frameMeta)
						vi.flowTop = topPad + s.inlineTitleHeight
						if fb := flow.Bounds(); fb.W > 0 {
							vi.flowW = fb.W
							if s.hasCanvasOrigin {
								vi.flowX = fb.X - s.canvasLayoutOrigin.X
								vi.flowTop = fb.Y - s.canvasLayoutOrigin.Y
							}
						} else if vi.flowW <= 0 {
							vi.flowW = min(s.viewportWidth, outerMaxW)
						}

						scrollRectSig := s.scrollRectSignal()
						if s.scrollInputSeen {
							s.scrollInputSeen = false
							s.lastScrollInputAt = c.Now()
						}
						if vi.debt != 0 && s.canSettleVirtDebt(c.Now()) {
							s.settleVirtDebt()
						}
						bodyScroll := s.bodyScrollState()
						pinned := s.collectPinnedVirtIndices(nBlocks)
						type editorVirtWin struct{ start, end int }
						ui.DynamicOn(func() editorVirtWin {
							viewH := scrollRectSig.Get().H
							if viewH <= 0 {
								viewH = s.viewportHeight
							}
							overscan := max(viewH*0.5, 400)
							logicalY := bodyScroll.Y() + vi.debt
							visTopY := max(logicalY-vi.flowTop-overscan, 0)
							visBotY := max(logicalY-vi.flowTop+viewH+overscan, 0)
							visStart := vi.findIndexAtY(visTopY)
							visEnd := vi.findIndexAtY(visBotY)
							if visEnd < visStart {
								visEnd = visStart
							}
							if visEnd >= nBlocks {
								visEnd = nBlocks - 1
							}
							return editorVirtWin{start: visStart, end: visEnd}
						}, func(win editorVirtWin) {
							vi.beginFrame()
							visStart, visEnd := win.start, win.end
							cursor := 0
							emitGap := func(lo, hi int) {
								curLen := len(s.doc.Blocks)
								if hi > curLen {
									hi = curLen
								}
								if hi <= lo || lo < 0 || lo >= curLen {
									return
								}
								h := vi.rangeHeight(lo, hi)
								if h > 0 {
									ui.Box().Key(virtBlockSpanKey{first: s.doc.Blocks[lo].ID}).Style(style.Width(style.Fill), style.Height(h))
								}
							}
							emitIdx := func(idx int) {
								if idx < cursor {
									return
								}
								if idx > cursor {
									emitGap(cursor, idx)
								}
								renderIdx(idx)
								cursor = idx + 1
							}

							p := 0
							for p < len(pinned) && pinned[p] < visStart {
								emitIdx(pinned[p])
								p++
							}
							// The gap right above the rendered window absorbs the height
							// blocks above the viewport gained since their estimate.
							gapH := vi.rangeHeight(cursor, visStart)
							if vi.debt != 0 && (visStart <= cursor || gapH-vi.debt < 0) {
								s.settleVirtDebt()
							}
							vi.debtFrom = visStart
							vi.gapped = visStart > cursor && gapH > 0
							vi.debtRoom = 0
							if vi.gapped && cursor >= 0 && cursor < len(s.doc.Blocks) {
								vi.debtRoom = gapH - vi.debt
								ui.Box().Key(virtBlockSpanKey{first: s.doc.Blocks[cursor].ID}).Style(style.Width(style.Fill), style.Height(vi.debtRoom))
								cursor = visStart
							} else if visStart > cursor {
								cursor = visStart
							}
							for i := visStart; i <= visEnd; i++ {
								renderIdx(i)
							}
							if visEnd+1 > cursor {
								cursor = visEnd + 1
							}
							for p < len(pinned) {
								if pinned[p] >= cursor {
									emitIdx(pinned[p])
								}
								p++
							}
							if cursor < nBlocks {
								emitGap(cursor, nBlocks)
							}
							vi.endFrame()
						})
					} else {
						for i := 0; i < nBlocks; i++ {
							renderIdx(i)
						}
					}
				})
				s.flushPendingBlockDrop()
				s.flushDeferredFlowMutations()

				// Bottom blank space: clicking creates/focuses a trailing paragraph; dragging box-selects blocks.
				blankHovered, tailHovered := false, false
				if !readOnly {
					margin := ui.Box().Key("editor-bottom-margin").Style(style.Width(style.Fill), style.MaxWidth(outerMaxW), style.MinHeight(bottomMinH), style.Grow(1), style.Cursor(style.CursorText))
					if !s.minimal {
						margin.OnHover(func(in bool) {
							if appUi.IsScrollingForHover(ui.Element{}) || (!in && s.hasAnyOverlayOpen()) {
								return
							}
							if s.blankMarginHovered != in {
								s.blankMarginHovered = in
								appUi.Invalidate()
							}
						})
						blankHovered = s.blankMarginHovered
					}
				}
				if s.annotExtraBottom > 0 {
					tail := ui.Box().Key("editor-annotation-tail").Style(style.Width(style.Fill), style.Height(s.annotExtraBottom), style.NoShrink(true))
					if !s.minimal {
						tail.OnHover(func(in bool) {
							if appUi.IsScrollingForHover(ui.Element{}) || (!in && s.hasAnyOverlayOpen()) {
								return
							}
							if s.tailMarginHovered != in {
								s.tailMarginHovered = in
								appUi.Invalidate()
							}
						})
						tailHovered = s.tailMarginHovered
					}
				}
				if !readOnly && bottomPad > 0 {
					pad := ui.Box().Key("editor-bottom-pad").Style(style.Width(style.Fill), style.Height(bottomPad), style.NoShrink(true))
					if !s.embedded {
						pad.Style(style.MaxWidth(outerMaxW))
					}
					if !s.minimal {
						pad.OnHover(func(in bool) {
							if appUi.IsScrollingForHover(ui.Element{}) || (!in && s.hasAnyOverlayOpen()) {
								return
							}
							if s.bottomPadHovered != in {
								s.bottomPadHovered = in
								appUi.Invalidate()
							}
						})
						blankHovered = s.bottomPadHovered || blankHovered
					}
				}
				if scrolling {
					s.hoveredBlock = -1
					s.trailingPlus = false
				} else if !s.minimal {
					nextHover = s.updateTrailingAddHover(root, nextHover, readOnly, blankHovered, tailHovered)
					if nextHover != s.hoveredBlock {
						s.hoveredBlock = nextHover
						appUi.Invalidate()
					}
				}
			})
		}

		if s.embedded {
			col := ui.Box().Key("embedded-input-obs").Style(style.Width(style.Fill), style.Height(style.Auto)).ObserveInput(s.onScrollObserveInput)
			col.OnScroll(func(_ ui.ScrollEvent) bool {
				appUi.NotifyScrollActivity()
				s.scrollInputSeen = true
				return false
			})
			col.Children(renderCanvas)
		} else {
			// Main scrollable document body
			scroll := appUi.Scroll(s.bodyScrollState()).Key("editor-scroll").Style(style.Width(style.Fill), style.Height(style.Fill)).
				ObserveInput(s.onScrollObserveInput)
			scroll.OnScroll(func(_ ui.ScrollEvent) bool {
				appUi.NotifyScrollActivity()
				s.scrollInputSeen = true
				return false
			})
			if sb := scroll.Bounds(); sb.W > 0 && sb.H > 0 {
				s.scrollRect = sb
			}
			renderedScrollRect := s.scrollRect
			scrollRectSig := s.scrollRectSignal()
			scroll.Draw(func(p *ui.Painter, r ui.Rect) {
				s.scrollRect = r
				s.paintBackground(p, r, pal, animEdgeL, animEdgeR)
			})
			scroll.DrawOver(func(_ *ui.Painter, r ui.Rect) {
				s.scrollRect = r
				if appUi.RectMoved(r, renderedScrollRect, 0.5) && appUi.RectMoved(r, scrollRectSig.Peek(), 0.5) {
					renderedScrollRect = r
					appUi.PostSignalSet(c, scrollRectSig, r)
					if s.IsSelectionToolbarOpen() || s.inlineAI != nil || s.blockMenu != nil || s.calloutMenuBlock != 0 || s.codeLangMenuBlock != 0 || s.frameImageToolbarBlock != 0 {
						s.bumpOverlayAnchor(c)
					}
					if len(s.frameAnnotations.right) > 0 {
						s.bumpAnnotRail(c)
					}
				}
			})
			scroll.Children(renderCanvas)
		}

		if s.needsDetachedSelectionFocus() {
			svc := appUi.CurrentServices()
			caret := s.detachedCaretRect()
			multiFocus := ui.Box().Key("multi-sel-focus:"+s.notePath).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(0), style.Height(0)).
				Ref(&s.detachedFocus).Focusable().TabStop(false).FocusRing(false)
			multiFocus.OnKey(func(ev ui.KeyEvent) bool {
				if s.handleMultiSelectionInput(svc, ui.InputEvent{
					Kind:     ui.InputKeyDown,
					Key:      ev.Key,
					Physical: ev.Physical,
					Code:     ev.Code,
					Mods:     ev.Mods,
					Repeat:   ev.Repeat,
				}) {
					appUi.Invalidate()
					return true
				}
				return false
			})
			multiFocus.ObserveInput(func(ev ui.InputEvent) {
				if ev.Kind == ui.InputKeyDown {
					return
				}
				if s.handleMultiSelectionInput(svc, ev) {
					appUi.Invalidate()
				}
			})
			if s.multiSelFocusPending {
				multiFocus.AutoFocus(ui.FocusOptions{PreventScroll: true})
				s.multiSelFocusPending = false
			}
			multiFocused := multiFocus.Focused()
			if multiFocused {
				s.frameTabChildFocused = true
			}
			if !multiFocused && !s.multiSelFocusPending {
				s.detachedCompose = ""
			}
			if !readOnly && s.detachedCompose != "" && multiFocused && c.WindowActive().Peek() {
				ui.Box().Key("multi-sel-compose").Style(style.Position(style.Absolute), style.Left(caret.X), style.Top(caret.Y), style.Padding(appUi.MenuPx(theme.Space2), appUi.MenuPx(theme.Space6)), style.Radius(appUi.MenuPx(theme.RadiusXS)), style.Background(pal.Paper), style.BorderWidth(1), style.BorderColor(pal.Accent)).IgnoreInput(true).
					Children(func() {
						ui.Text(s.detachedCompose).Style(style.FontSize(appUi.MenuPx(theme.FontBody)), style.TextColor(pal.Text), style.SingleLine(true))
					})
			}
		} else {
			s.detachedCompose = ""
		}

		// Render floating overlays
		s.renderTrailingAddOverlay(readOnly)
		s.renderFindBar()
		s.renderImageToolbarOverlay()
		s.renderSelectionToolbar()
		s.renderBlockMenuOverlay()
		s.renderCodeLangMenuOverlay()
		s.renderCalloutMenuOverlay()
		s.renderTableMenuOverlay()
		s.renderInlineAIPanel()
		s.pollAnnotationGeneration()
		s.renderAnnotationRail()
		// The outline floats above the document and annotation rail, below window popups.
		s.renderOutlineRail()
		s.renderAnnotationReactionPicker()
		if s.frameAnnotations.hovered != s.hoveredAnnotID {
			s.hoveredAnnotID = s.frameAnnotations.hovered
			appUi.Invalidate()
		}
		s.renderPlanReviewBar()
		s.renderMediaLightbox()
		s.renderMindMapFullscreen(readOnly)
		s.renderMindMapTutorialOverlay(readOnly)
		s.renderHoveredPathTooltip()
		// MindMaps rendered this frame report Tab ownership via frameTabChildFocused;
		// a MindMap that stopped rendering cannot leave a stale claim behind.
		if s.rootHandle.FocusWithin() && !s.frameTabChildFocused {
			root.OnShortcut(0, ui.KeyTab, func() {})
			root.OnShortcut(ui.Shift, ui.KeyTab, func() {})
		}
		if s.hasMenuPopupOpen() && !s.outlineInputHandle.Focused() {
			appUi.ReserveMenuNavKeys()
			ui.Shortcut(0, ui.KeyTab, func() {})
			ui.Shortcut(ui.Shift, ui.KeyTab, func() {})
		} else if s.outlinePanelCapturesNav() && !s.outlineInputHandle.Focused() {
			s.reserveOutlineNavKeys()
		}
	})
}

func (s *Session) focusOrInsertBottomParagraph() {
	s.insertOrFocusBottomParagraph()
}

// HasAnnotationInputFocused reports whether the floating annotation composer or
// an in-place annotation card editor currently holds keyboard focus.
func (s *Session) HasAnnotationInputFocused() bool {
	return s.commentHandle.Focused() || s.editingHandle.Focused()
}

var findShortcut = func() *atomic.Value { v := &atomic.Value{}; v.Store("cmd-f"); return v }()

// SetFindShortcut sets the chord that opens find-in-note for every editor session.
func SetFindShortcut(spec string) {
	if strings.TrimSpace(spec) == "" {
		spec = "cmd-f"
	}
	findShortcut.Store(spec)
}

// FindShortcut returns the active find chord shared by note and source editors.
func FindShortcut() string {
	return findShortcut.Load().(string)
}

func (s *Session) isFindShortcut(mods ui.Modifiers, key ui.Key) bool {
	m, k, ok := appUi.ParseShortcut(FindShortcut())
	return ok && m == mods && k == key
}

func (s *Session) handleGlobalShortcuts(readOnly bool) {
	c := ui.Current()
	if s.lightbox.Open {
		return
	}
	if s.HasMindMapFullscreen() {
		if s.previewMedia == nil {
			appUi.OnShortcut(FindShortcut(), func() {
				if s.openMindMapFind() {
					appUi.Invalidate()
				}
			})
		}
		return
	}
	svc := appUi.CurrentServices()
	annotInputFocused := s.HasAnnotationInputFocused()
	mindMapFocused := s.HasMindMapFocus()
	inlineTitleFocused := s.InlineTitleFocused()
	if inlineTitleFocused {
		s.frameTabChildFocused = true
	}
	canGlobalClip := !s.externalFocus && s.inlineAI == nil && !s.hasVisibleFindBar() && !s.HasFocus() && !c.FocusTakesText() && !mindMapFocused && !inlineTitleFocused
	if canGlobalClip && (s.hasNonEmptySelection() || s.hasFocusedAtomicBlock()) {
		ui.Shortcut(ui.Cmd, ui.KeyC, func() {
			s.CopySelection(svc)
			appUi.Invalidate()
		})
	}
	if s.previewMedia != nil || s.findBarHidden {
		return
	}
	appUi.OnShortcut(FindShortcut(), func() {
		if s.openMindMapFind() {
			appUi.Invalidate()
			return
		}
		s.ToggleFind()
		appUi.Invalidate()
	})
	appUi.OnShortcut(appUi.FindReplaceShortcut(), func() {
		s.OpenFindReplace()
		appUi.Invalidate()
	})
	if s.findOpen && !s.HasMindMapFindActive() {
		if theme.IsMacOS() {
			ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyG, func() {
				s.FindPrev()
				appUi.Invalidate()
			})
			ui.Shortcut(ui.Cmd, ui.KeyG, func() {
				s.FindNext()
				appUi.Invalidate()
			})
		} else {
			ui.Shortcut(ui.Shift, ui.KeyF3, func() {
				s.FindPrev()
				appUi.Invalidate()
			})
			ui.Shortcut(0, ui.KeyF3, func() {
				s.FindNext()
				appUi.Invalidate()
			})
		}
	}
	outlineInputFocused := s.outlineInputHandle.Focused()
	mindMapOwnsEsc := s.HasMindMapEscapeOwner()
	outlineOwnsEsc := s.outlinePanelCapturesNav() || (s.HasOutlinePanelOpen() && (s.isAnyInputComposing() || s.frameCodeComposing))
	if !annotInputFocused && !outlineInputFocused && !mindMapOwnsEsc && !outlineOwnsEsc && !inlineTitleFocused {
		ui.Shortcut(0, ui.KeyEscape, func() {
			if s.dragBlockID != 0 {
				s.cancelBlockDrag()
			} else if s.isTableExtending() {
				s.cancelTableExtend()
			} else if s.inlineAI != nil {
				s.aiEscape()
			} else if s.findOpen {
				s.CloseFind()
			} else if s.editingAnnotID != "" {
				s.editingAnnotID = ""
				s.editingFocusPending = false
			} else if s.hasAnyOverlayOpen() {
				s.closeTransientOverlays()
			} else if s.hasNonEmptySelection() {
				_, b := s.orderedSelection()
				s.clearRichInputSelections()
				s.mouseMode = mouseSelNone
				s.mouseOriginBlock = -1
				s.mouseDragged = false
				s.selAnchor = b
				s.selHead = b
				s.focusedBlock = b.Block
				s.syncCollapsedTableCellFocus(b)
				s.multiSelFocusPending = false
				s.focusPending = !s.readOnly
				s.selSyncPending = !s.readOnly
			} else {
				s.clearRichInputSelections()
			}
			appUi.Invalidate()
		})
	}
	if !s.externalFocus && (!mindMapFocused || !c.FocusTakesText()) && !inlineTitleFocused {
		s.handlePlanReviewShortcuts(annotInputFocused)
	}
	if readOnly || s.externalFocus {
		return
	}
	if s.rootHandle.FocusWithin() && !s.hasBlockingOverlay() && !mindMapFocused && !inlineTitleFocused {
		for _, mods := range []ui.Modifiers{ui.Alt, ui.Cmd | ui.Alt} {
			m := mods
			ui.Shortcut(m, ui.KeyUp, func() {
				s.rangeShortcut(m, ui.KeyUp)
				appUi.Invalidate()
			})
			ui.Shortcut(m, ui.KeyDown, func() {
				s.rangeShortcut(m, ui.KeyDown)
				appUi.Invalidate()
			})
		}
		ui.Shortcut(ui.Cmd, ui.KeyD, func() {
			s.rangeShortcut(ui.Cmd, ui.KeyD)
			appUi.Invalidate()
		})
	}
	if !mindMapFocused && !inlineTitleFocused {
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, func() {
			s.Redo()
			appUi.Invalidate()
		})
		ui.Shortcut(ui.Cmd, ui.KeyY, func() {
			s.Redo()
			appUi.Invalidate()
		})
		ui.Shortcut(ui.Cmd, ui.KeyZ, func() {
			s.Undo()
			appUi.Invalidate()
		})
	}
	if !annotInputFocused && !mindMapFocused && !inlineTitleFocused {
		for _, sc := range [...]struct {
			mods ui.Modifiers
			key  ui.Key
		}{
			{ui.Cmd, ui.KeyB}, {ui.Cmd, ui.KeyI}, {ui.Cmd, ui.KeyU}, {ui.Cmd, ui.KeyE},
			{ui.Cmd | ui.Shift, ui.KeyX}, {ui.Cmd | ui.Shift, ui.KeyS},
		} {
			sc := sc
			ui.Shortcut(sc.mods, sc.key, func() {
				s.handleInlineFormatShortcut(sc.mods, sc.key)
				appUi.Invalidate()
			})
		}
	}
	if canGlobalClip && (s.hasNonEmptySelection() || s.hasFocusedAtomicBlock()) {
		ui.Shortcut(ui.Cmd, ui.KeyX, func() {
			s.CutSelection(svc)
			appUi.Invalidate()
		})
	}
	if canGlobalClip {
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyV, func() {
			s.PastePlainFromClipboard(svc, svc.ReadClipboard(), false)
			appUi.Invalidate()
		})
		ui.Shortcut(ui.Cmd|ui.Shift|ui.Alt, ui.KeyV, func() {
			s.PastePlainFromClipboard(svc, svc.ReadClipboard(), false)
			appUi.Invalidate()
		})
		ui.Shortcut(ui.Cmd, ui.KeyV, func() {
			s.PasteFromClipboard(svc, svc.ReadClipboard(), false)
			appUi.Invalidate()
		})
	}
	if !s.hasBlockingOverlay() && canGlobalClip {
		ui.Shortcut(ui.Cmd, ui.KeyA, func() {
			s.SelectCurrentBlockOrAll()
			appUi.Invalidate()
		})
	}
	if !mindMapFocused && !inlineTitleFocused {
		s.handleGlobalBlockShortcuts()
	}
}

func blockMargins(b *model.Block) (top, bottom float32) {
	if b == nil {
		return 9.6, 9.6
	}
	switch b.Kind {
	case model.BlockHeading1:
		return 0, 8
	case model.BlockHeading2:
		return 35.2, 11
	case model.BlockHeading3:
		return 25.2, 7.2
	case model.BlockHeading4:
		return 20.8, 4.8
	case model.BlockHeading5, model.BlockHeading6:
		return 16.8, 3.5
	case model.BlockQuote:
		return 12.8, 12.8
	case model.BlockDivider:
		return 16.5, 16.5
	default:
		return 9.6, 9.6
	}
}

func blockGutterSpacing(prev, cur *model.Block) float32 {
	if prev == nil {
		return 0
	}
	if prev.Kind.IsList() && cur.Kind.IsList() {
		return 4
	}
	_, above := blockMargins(prev)
	below, _ := blockMargins(cur)
	if prev.Kind == model.BlockHeading1 && !cur.Kind.IsHeading() && cur.Kind != model.BlockDivider && cur.Kind != model.BlockTable {
		below = 0
	}
	if prev.Kind == model.BlockTable {
		nextMT := below
		if cur.Kind == model.BlockTable {
			nextMT = 18
		}
		return max(10+nextMT-24, 0)
	}
	if cur.Kind == model.BlockTable {
		return max(above, 2) + 16
	}
	return max(above, below)
}

func minimalBlockMargins(b *model.Block) (top, bottom float32) {
	if b == nil {
		return 8, 8
	}
	switch b.Kind {
	case model.BlockHeading1:
		return 0, 6
	case model.BlockHeading2:
		return 18, 6
	case model.BlockHeading3:
		return 14, 5
	case model.BlockHeading4:
		return 12, 4
	case model.BlockHeading5, model.BlockHeading6:
		return 10, 3
	case model.BlockQuote:
		return 10, 10
	case model.BlockDivider:
		return 12, 12
	default:
		return 8, 8
	}
}

func (s *Session) blockGap(prev, cur *model.Block) float32 {
	if !s.minimal {
		return blockGutterSpacing(prev, cur) * s.zoom()
	}
	if prev == nil {
		return 0
	}
	if prev.Kind.IsList() && cur.Kind.IsList() {
		return 4
	}
	_, above := minimalBlockMargins(prev)
	below, _ := minimalBlockMargins(cur)
	if prev.Kind == model.BlockHeading1 && !cur.Kind.IsHeading() && cur.Kind != model.BlockDivider && cur.Kind != model.BlockTable {
		below = 0
	}
	if prev.Kind == model.BlockTable {
		nextMT := below
		if cur.Kind == model.BlockTable {
			nextMT = 14
		}
		return max(10+nextMT-24, 0)
	}
	if cur.Kind == model.BlockTable {
		return max(above, 2) + 12
	}
	return max(above, below)
}

func (s *Session) isInlineAIPreviewIndex(idx int) bool {
	if s.inlineAI == nil {
		return false
	}
	lo := min(s.inlineAI.TargetAnchor.Block, s.inlineAI.TargetHead.Block)
	hi := max(s.inlineAI.TargetAnchor.Block, s.inlineAI.TargetHead.Block)
	return idx >= lo-1 && idx <= hi+1
}

func (s *Session) canVirtualizeBlock(idx int, id model.BlockID) (ui.Rect, bool) {
	if idx == 0 || idx == len(s.doc.Blocks)-1 || idx == s.focusedBlock || idx == s.hoveredBlock {
		return ui.Rect{}, false
	}
	if s.dragBlockID != 0 || s.jump.block == id {
		return ui.Rect{}, false
	}
	if s.isMouseDragging() && idx == s.mouseOriginBlock {
		return ui.Rect{}, false
	}
	if s.hasNonEmptySelection() {
		a, b := s.orderedSelection()
		if (idx >= a.Block-1 && idx <= a.Block+1) || (idx >= b.Block-1 && idx <= b.Block+1) {
			return ui.Rect{}, false
		}
	}
	if s.blockMenu != nil && idx == s.blockMenu.BlockIdx {
		return ui.Rect{}, false
	}
	if s.isInlineAIPreviewIndex(idx) {
		return ui.Rect{}, false
	}
	if s.findOpen && s.findCurrent >= 0 && s.findCurrent < len(s.findMatches) && s.findMatches[s.findCurrent].BlockIdx == idx {
		return ui.Rect{}, false
	}
	if s.calloutMenuBlock == id || s.codeLangMenuBlock == id || s.tableMenuBlock == id || s.imagePopBlock == id || s.imgResizeBlock == id || s.isTableExtendingBlock(id) {
		return ui.Rect{}, false
	}
	r, ok := s.blockRect(id)
	if !ok || r.H <= 0 {
		return ui.Rect{}, false
	}
	overscan := max(s.scrollRect.H*1.5, 900)
	if r.Y+r.H < s.scrollRect.Y-overscan || r.Y > s.scrollRect.Y+s.scrollRect.H+overscan {
		return r, true
	}
	return ui.Rect{}, false
}

func (s *Session) renderBlockRow(idx int, readOnly bool) bool {
	var prev *model.Block
	for p := idx - 1; p >= 0; p-- {
		if !s.isBlockHiddenByFold(p) {
			prev = &s.doc.Blocks[p]
			break
		}
	}
	return s.renderBlockRowMeta(idx, readOnly, frameBlockMeta{
		PrevVisible: prev,
		List:        s.computeListCtx(idx),
	})
}

func (s *Session) renderBlockRowMeta(idx int, readOnly bool, meta frameBlockMeta) bool {
	c := ui.Current()
	pal := theme.Ocean()
	b := &s.doc.Blocks[idx]
	id := b.ID

	isCollapsedDrag := s.isCollapsedDragRow(id)
	topGap := s.blockGap(meta.PrevVisible, b)
	bandBleed := s.bandBleed()
	leftPad := float32(0)
	if s.minimal && !s.embedded {
		leftPad = minimalLeftInset
	}
	rightPad := s.rightContentInset()

	isAtomic := b.Kind == model.BlockImage || b.Kind == model.BlockDivider
	row := ui.Column().Key(id).Style(style.Width(style.Fill), style.Padding(topGap, rightPad, 0, leftPad))
	s.recordBlockLayoutBounds(id, row)
	if rb := row.Bounds(); rb.H > 0 {
		s.recordVirtMeasuredHeight(idx, rb.H)
	}
	if !readOnly {
		if isAtomic {
			row.Style(style.Cursor(style.CursorDefault))
		} else {
			row.Style(style.Cursor(style.CursorText))
		}
	}
	rowIdx := idx
	isHovered := !s.minimal && !s.IsScrollingForHover(c.Now()) && s.hoveredBlockRow == idx
	rowHoverSig := s.rowHoverSignal(id, isHovered)
	if !s.minimal {
		row.OnHover(func(in bool) {
			if appUi.IsScrollingForHover(ui.Element{}) {
				return
			}
			if in {
				s.hoveredBlockRow = rowIdx
				rowHoverSig.Set(true)
			} else {
				if s.hoveredBlockRow == rowIdx {
					s.hoveredBlockRow = -1
				}
				rowHoverSig.Set(false)
			}
		})
	}
	isFocused := s.focusedBlock == idx
	hasBlockFocus := isFocused && isAtomic && (row.FocusWithin() || s.detachedFocus.Focused())
	isHighlighted := s.jump.block == id && s.jump.row < 0
	deleteArmed := idx == 0 && s.firstLineDeleteArmed && s.canArmFirstLineDelete()

	dragTarget := s.dragActive && s.dragOverIdx == idx
	var highlightBand func(ui.Rect) ui.Rect
	if isHighlighted {
		leftGutter := s.leftContentGutter()
		rightInset := s.rightContentInset()
		padY := s.scale(theme.Space2)
		highlightBand = func(r ui.Rect) ui.Rect {
			return ui.Rect{
				X: r.X + leftGutter - bandBleed,
				Y: r.Y + topGap - padY,
				W: max(r.W-leftGutter-rightInset+2*bandBleed, 0),
				H: max(r.H-topGap+2*padY, 0),
			}
		}
		row.Draw(func(p *ui.Painter, r ui.Rect) {
			alpha, fading := s.jumpHighlightAt(p.Now())
			if alpha > 0.005 {
				p.Fill(highlightBand(r), pal.EditorSelectionBG().Alpha(alpha), theme.RadiusSM)
			}
			if fading {
				p.AnimationFrame()
			}
		})
	}
	row.DrawOver(func(p *ui.Painter, r ui.Rect) {
		s.recordVirtMeasuredHeight(idx, r.H)
		if s.recordBlockWinRect(id, r) {
			if s.IsSelectionToolbarOpen() || s.inlineAI != nil || s.blockMenu != nil || s.calloutMenuBlock == id || s.codeLangMenuBlock == id {
				s.bumpOverlayAnchor(c)
			}
			if len(s.frameAnnotations.right) > 0 {
				s.bumpAnnotRail(c)
			}
		}
		if highlightBand != nil {
			alpha, fading := s.jumpHighlightAt(p.Now())
			if alpha > 0.005 {
				band := highlightBand(r)
				p.Border(band, pal.Editor().JumpRing.Alpha(alpha), theme.JumpHighlightBorderW, theme.RadiusSM)
			}
			if fading {
				p.AnimationFrame()
			}
		}
		_ = dragTarget
	})
	if s.dragActive && s.dragBlockID == id {
		row.Style(style.Opacity(0.55))
	}

	overlayBlocking := s.hasAnyOverlayOpen() || s.hoveredAnnotID != "" || s.imgResizeBlock != 0 || s.isTableExtending()
	isDraggingBlock := s.dragActive && s.dragBlockID != 0
	isDraggingAny := isDraggingBlock || s.isMouseActivelyDragging() || s.isTableExtending()
	tableWholeActive := b.Kind == model.BlockTable && s.isTableWholeSelected(id)
	showIdleHandles := !overlayBlocking && !isDraggingAny && !s.handlesSuppressedByPointer()
	// 块菜单从本块手柄打开时，手柄保持可见并高亮，作为菜单的锚点。
	gripMenuOpen := s.blockMenu != nil && s.blockMenu.Mode == menuHandle && s.blockMenu.BlockIdx == idx
	// A document that is just one blank line keeps its add button visible;
	// it enters by playing the hover animation once instead of popping in.
	soloBlank := !s.minimal && !readOnly && len(s.doc.Blocks) == 1 && isPlainEmptyParagraph(b) &&
		!overlayBlocking && !isDraggingAny
	soloIntro := false
	if soloBlank {
		if s.soloAddID != id {
			s.soloAddID, s.soloAddAt = id, time.Now()
		}
		if time.Since(s.soloAddAt) < soloAddIntroDur {
			soloIntro = true
			appUi.ScheduleInvalidate(16 * time.Millisecond)
		}
	} else if s.soloAddID == id {
		s.soloAddID = 0
	}
	isFolded := !s.minimal && !readOnly && b.Kind.IsHeading() && s.folded[id]
	blankPara := isPlainEmptyParagraph(b)
	listCtx := meta.List

	gripHoverBG := pal.Editor().GripHoverBG

	row.Children(func() {
		if s.inlineAI != nil {
			s.paintInlineAIOutline(id, topGap)
		}
		if isHighlighted {
			s.revealJump(topGap + s.matchLineOffsetInBlock(idx, b, topGap))
		}
		var listFontSz, lineH float32
		if b.Kind.IsList() {
			var lh float32
			listFontSz, _, lh = s.textMetrics(b.Kind)
			lineH = listFontSz * lh
		}
		selfStemTop := float32(0)
		showSelfStem := b.Kind.IsList() && listCtx.HasSelfGuide && !isCollapsedDrag
		if showSelfStem {
			selfStemTop = topGap + listStemTopOffset(b.Kind, len(listCtx.Ancestors), listFontSz, lineH, s.zoom())
		}
		drawListGuides(id, listCtx, s.leftContentGutter(), s.zoom(), selfStemTop, showSelfStem)
		line := ui.Row().Key("row-inner").Style(style.Width(style.Fill), style.Align(style.Start))
		line.Children(func() {
			if !s.minimal {
				// Keep the gutter width fixed as controls appear and disappear.
				gutter := ui.Box().Key("gutter").Style(style.Width(s.handleWidth()), style.Height(0), style.NoShrink(true), style.Margin(0, s.rowGap(), 0, 0))
				gutter.Children(func() {
					// The key must stay put during a pointer drag: flipping it rebuilds
					// the gutter, disposing the pressed grip mid-drag (its Bounds go
					// stale and the drop point flies around), and window rebuilds are
					// parked then, so other rows would pop handles from stale state.
					gutterKey := func() bool {
						hov := rowHoverSig.Get()
						if s.dragBlockID != 0 {
							return s.dragBlockID == id
						}
						return hov && !s.isAnyPointerDragging()
					}
					ui.DynamicOn(gutterKey, func(rowHov bool) {
						hoveredForHandles := rowHov
						showHandles := !s.minimal && !readOnly && ((showIdleHandles && (hoveredForHandles || hasBlockFocus)) || (!overlayBlocking && s.dragBlockID == id) || tableWholeActive || gripMenuOpen)
						showBlankAdd := !s.minimal && !readOnly && (soloBlank || (showIdleHandles && (hoveredForHandles || s.hoveredBlock == idx)))
						showDeleteArm := !readOnly && !overlayBlocking && !isDraggingAny && deleteArmed
						showFold := !readOnly && b.Kind.IsHeading() && !overlayBlocking && (!isDraggingBlock || s.dragBlockID == id) && (showHandles || isFolded)
						hasGutterControls := showDeleteArm || (blankPara && showBlankAdd) || (!blankPara && showHandles) || showFold
						if !hasGutterControls {
							return
						}
						btn24 := s.scale(24)
						handleTop := s.blockHandleTopScaled(b, topGap)
						if isCollapsedDrag {
							handleTop = max((s.scale(theme.HeightCompact)-btn24)*0.5, -topGap)
						}
						icGutter := s.scale(theme.IconChrome)
						strip := ui.Row().Key("handle-strip").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(handleTop), style.Height(btn24), style.Justify(style.End), style.Align(style.Center), style.Gap(s.scale(2)), appUi.GutterHandleTransition()).PassThrough(true)
						strip.Children(func() {
							if showDeleteArm {
								delBtn := ui.ButtonBase().Key("first-line-delete-badge").Style(style.Width(btn24), style.Height(btn24), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer), style.Pressed(style.Background(pal.Danger.Alpha(0.22)))).KeepFocus().Label(theme.Tr("删除空行", "Delete empty line"))
								appUi.AnimateSurfaceColors(delBtn, pal.DangerSurface, pal.Danger.Alpha(0.4), true)
								appUi.TactileButton(delBtn, false, false, false)
								delKeyHint := theme.Tr("再按 ⌫ 或点击", "Press ⌫ or click")
								if !theme.IsMacOS() {
									delKeyHint = theme.Tr("再按 Backspace 或点击", "Press Backspace or click")
								}
								appUi.TooltipTrigger(delBtn,
									delKeyHint,
									theme.Tr("删除首行", "to delete first line"),
									true,
								)
								delBtn.Children(func() {
									icons.DrawAnimated(icons.KeyBackspace, s.scale(theme.IconAction), pal.TintedIconColors(pal.Danger), false)
								})
								delBtn.OnClick(func() {
									s.pressJustBegan = false
									s.deferFlowMutation(func() {
										s.ConfirmFirstLineDelete()
									})
									appUi.Invalidate()
								})
							} else if blankPara {
								if showBlankAdd {
									addID := fmt.Sprintf("block-add-%d", id)
									optClick := theme.Tr("⌥ + 点击", "⌥ + Click")
									if !theme.IsMacOS() {
										optClick = theme.Tr("Alt + 点击", "Alt + Click")
									}
									addTip := appUi.TooltipSpec{
										Rows: []appUi.TooltipRow{
											{
												Trigger:     theme.Tr("点击", "Click"),
												TriggerTone: appUi.TooltipToneAccent,
												Detail:      theme.Tr("在下方插入新块", "to insert block"),
											},
											{
												Trigger:     optClick,
												TriggerTone: appUi.TooltipToneAccent,
												Detail:      theme.Tr("在上方插入新块", "to insert block above"),
											},
										},
									}
									addBtn := appUi.IconButton(icons.Plus, appUi.IconButtonOptions{
										ID:          addID,
										Label:       theme.Tr("插入块", "Insert block"),
										TooltipSpec: &addTip,
										Size:        btn24,
										IconSize:    icGutter,
										ForceHover:  soloIntro,
									})
									addBtn.KeepFocus()
									s.recordOverlayBtn(addID, addBtn)
									targetID := id
									targetIdx := idx
									targetTopGap := topGap
									addBtn.OnClick(func() {
										s.pressJustBegan = false
										if (ui.Current().Modifiers()&ui.Alt) != 0 && !(targetIdx == 0 && isFrontmatterBlock(0, &s.doc.Blocks[0])) {
											s.deferFlowMutation(func() {
												curIdx := s.blockIndexByID(targetID)
												if curIdx < 0 || (curIdx == 0 && isFrontmatterBlock(0, &s.doc.Blocks[0])) {
													return
												}
												s.pushUndo()
												s.spliceBlocks(curIdx, curIdx, []model.Block{{ID: model.NewBlockID(), Kind: model.BlockParagraph, Dirty: true}})
												s.FocusBlock(curIdx)
												s.markDirty()
											})
										} else {
											s.FocusBlock(targetIdx)
											trigger := s.blockTextRectValue(targetID)
											if trigger.W <= 0 {
												if r, ok := s.blockRect(targetID); ok && r.W > 0 {
													trigger = ui.Rect{
														X: r.X + s.leftContentGutter(),
														Y: r.Y + targetTopGap,
														W: max(r.W-s.leftContentGutter()-s.rightContentInset(), 120),
														H: max(r.H-targetTopGap, 24),
													}
												}
											}
											s.openSlashMenu(targetIdx, trigger)
										}
										appUi.Invalidate()
									})
								}
							} else if showHandles {
								gripID := fmt.Sprintf("block-grip-%d", id)
								gripActive := (s.dragBlockID == id && !s.dragCanceled) || gripMenuOpen
								gripCursor := style.CursorGrab
								if gripActive {
									gripCursor = style.CursorGrabbing
								}
								grip := ui.ButtonBase().Key(gripID).Style(style.Width(btn24), style.Height(btn24), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusSM), style.Cursor(gripCursor), style.Pressed(style.Cursor(style.CursorGrabbing))).KeepFocus().Label(theme.Tr("块操作", "Block menu"))
								if !gripActive && s.blockMenu == nil && !tableWholeActive {
									clickDetail := theme.Tr("打开块菜单", "to open menu")
									if b.Kind == model.BlockTable {
										clickDetail = theme.Tr("选中整表边框", "to select table")
									} else if !(idx == 0 && isFrontmatterBlock(0, b)) &&
										(b.PlainText() != "" || b.Code != "" || b.Kind == model.BlockImage || b.Kind == model.BlockDivider) {
										clickDetail = theme.Tr("转换块", "to turn into")
									}
									appUi.RichTooltip(grip, appUi.TooltipSpec{
										Rows: []appUi.TooltipRow{
											{
												Trigger:     theme.Tr("拖动", "Drag"),
												TriggerTone: appUi.TooltipToneAccent,
												Detail:      theme.Tr("调整块顺序", "to move"),
											},
											{
												Trigger:     theme.Tr("点击", "Click"),
												TriggerTone: appUi.TooltipToneAccent,
												Detail:      clickDetail,
											},
										},
									})
								}
								gripBG := style.Transparent
								gripBD := style.Transparent
								if tableWholeActive {
									gripBG = pal.Selected
									gripBD = pal.SelectedBorder
								} else if gripActive {
									gripBG = gripHoverBG
								} else {
									grip.Style(style.Hover(style.Background(gripHoverBG)), style.Pressed(style.Background(gripHoverBG)))
								}
								appUi.AnimateSurfaceColors(grip, gripBG, gripBD, tableWholeActive)
								appUi.TactileButton(grip, gripActive || tableWholeActive, false, tableWholeActive)
								gripIcon := pal.DuoIconColors(pal.TextSecondary)
								if tableWholeActive {
									gripIcon = pal.LitDuoIconColors(pal.Text)
								} else if gripActive {
									gripIcon = pal.DuoIconColors(pal.Text)
								}
								grip.Children(func() {
									icons.DrawAnimated(icons.Drag, icGutter, gripIcon, tableWholeActive || gripActive)
								})
								s.recordOverlayBtn(gripID, grip)
								s.handleBlockGripGesture(grip, idx, id)
							}
							if showFold {
								tip := theme.Tr("折叠章节", "Collapse section")
								childCount := s.headingSectionChildCount(idx)
								var detail string
								if childCount > 0 {
									detail = fmt.Sprintf(theme.Tr("收起 %d 项", "Hide %d"), childCount)
								}
								if isFolded {
									tip = theme.Tr("展开章节", "Expand section")
									if childCount > 0 {
										detail = fmt.Sprintf(theme.Tr("展开 %d 项", "Show %d"), childCount)
									}
								}
								foldSpec := appUi.TooltipSpec{
									Rows: []appUi.TooltipRow{{
										Trigger:     tip,
										Detail:      detail,
										SplitDetail: detail != "",
									}},
								}
								foldID := fmt.Sprintf("block-fold-%d", id)
								foldBtn := ui.ButtonBase().Key(foldID).Style(style.Width(btn24), style.Height(btn24), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusMD), style.Cursor(style.CursorPointer), style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Selected))).KeepFocus().
									Label(theme.Tr("折叠章节", "Toggle fold"))
								appUi.RichTooltip(foldBtn, foldSpec)
								appUi.AnimateSurfaceColors(foldBtn, style.Transparent, style.Transparent, false)
								appUi.TactileButton(foldBtn, false, false, false)
								targetDeg := float32(90)
								if isFolded {
									targetDeg = 0
								}
								foldBtn.Children(func() {
									rotWrap := ui.Box().Style(style.Width(icGutter), style.Height(icGutter), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center))
									if targetDeg != 0 {
										rotWrap.Style(style.Rotate(targetDeg))
									}
									rotWrap.Children(func() {
										ic := pal.HoverIconColors(false)
										icons.DrawAnimated(icons.ChevronRight, icGutter, ic, false)
									})
								})
								foldBtn.OnClick(func() {
									s.pressJustBegan = false
									s.toggleFold(id)
									appUi.Invalidate()
								})
							}
						})
					})
				})
			}

			// List / indent marker gutter (depth-aware bullets, accent numbers, paper-tag todo box)
			indentPx := float32(min(max(b.Indent, 0), 12)) * s.indentStep()
			markerW := s.markerWidth()
			if b.Kind.IsList() {
				marker := ui.Row().Key("marker").Style(style.Width(markerW+indentPx), style.NoShrink(true), style.Padding(0, 0, 0, indentPx), style.Align(style.Start))
				if b.Kind != model.BlockTodo {
					marker.Style(style.Justify(style.End))
				}
				marker.Children(func() {
					s.renderListMarker(idx, b, listCtx, listFontSz, lineH, readOnly)
				})
			} else if indentPx > 0 {
				ui.Box().Key("indent-pad").Style(style.Width(indentPx), style.NoShrink(true))
			}

			// Standard 672px body column (scaled by editor zoom); all block kinds align to the paragraph text start.
			stdW := s.standardWidth()
			bodyMaxW := max(stdW-indentPx, s.scale(240))
			if b.Kind.IsList() {
				bodyMaxW = max(stdW-markerW-indentPx, s.scale(240))
			}
			body := ui.Column().Key("body").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.MaxWidth(bodyMaxW))
			body.Children(func() {
				if isCollapsedDrag {
					s.renderCollapsedDragBlock(idx, b)
				} else {
					s.renderBlockBody(idx, b, isFocused, isHovered, readOnly, deleteArmed, rowHoverSig)
				}
			})
		})
	})

	return isHovered
}

func (s *Session) renderBlockBody(idx int, b *model.Block, isFocused, isHovered, readOnly, deleteArmed bool, rowHoverSig *ui.Signal[bool]) {
	switch b.Kind {
	case model.BlockDivider:
		s.renderDividerBlock(idx, isFocused)
	case model.BlockImage:
		s.renderImageBlock(idx, b, isFocused, readOnly)
	case model.BlockTable:
		s.renderTableBlock(idx, b, isFocused, isHovered, readOnly, rowHoverSig)
	case model.BlockCode, model.BlockRawHTML:
		s.renderCodeBlock(idx, b, isFocused, isHovered, readOnly, rowHoverSig)
	default:
		s.renderRichTextBlock(idx, b, isFocused, isHovered, readOnly, deleteArmed)
	}
	if !s.minimal {
		s.renderBlockAnnotationsFoot(b)
	}
}

func (s *Session) renderDividerBlock(idx int, isFocused bool) {
	pal := theme.Ocean()
	_, _, _, isSel := s.blockSelectionSpanRange(idx)
	box := ui.Row().Key("divider").Style(style.Width(style.Fill), style.Height(s.scale(18)), style.Align(style.Center), style.Cursor(style.CursorPointer))
	lineColor := pal.Hairline
	lineH := float32(1)
	if isFocused || isSel {
		lineColor = pal.Accent
		lineH = 2
	}
	if isSel {
		box.Style(style.Background(pal.SelectionBG.Alpha(0.45)), style.Radius(theme.RadiusXS))
	}
	box.Children(func() {
		ui.Box().Key("hr-line").Style(style.Width(style.Fill), style.Height(lineH), style.Background(lineColor))
	})
}

func resolvedEditorFont() string {
	return theme.ResolvedEditorFont()
}

func resolvedCodeFont() string {
	return theme.ResolvedCodeFont()
}

func blockTextMetrics(kind model.BlockKind) (fontSize float32, weight int, lineHeight float32) {
	switch kind {
	case model.BlockHeading1:
		return 28, theme.WeightTitle, 1.25
	case model.BlockHeading2:
		return 20, theme.WeightTitle, 1.3
	case model.BlockHeading3:
		return 17, theme.WeightTitle, 1.35
	case model.BlockHeading4:
		return 15, theme.WeightTitle, 1.4
	case model.BlockHeading5:
		return 14, theme.WeightTitle, 1.45
	case model.BlockHeading6:
		return 14, 500, 1.45
	default:
		_, _, lhMode := theme.Typography()
		return theme.FontEditor, theme.WeightRegular, lhMode.Factor() // 15px body
	}
}

func (s *Session) textMetrics(kind model.BlockKind) (fontSize float32, weight int, lineHeight float32) {
	if s.minimal {
		switch kind {
		case model.BlockHeading1:
			return 22, theme.WeightTitle, 1.28
		case model.BlockHeading2:
			return 19, theme.WeightTitle, 1.32
		case model.BlockHeading3:
			return 17, theme.WeightTitle, 1.36
		case model.BlockHeading4:
			return 16, theme.WeightTitle, 1.4
		case model.BlockHeading5:
			return 15, theme.WeightTitle, 1.45
		case model.BlockHeading6:
			return 14, 500, 1.45
		}
	}
	fontSize, weight, lh := blockTextMetrics(kind)
	return fontSize * s.zoom(), weight, lh
}

func (s *Session) renderRichTextBlock(idx int, b *model.Block, isFocused, isHovered, readOnly, deleteArmed bool) {
	c := ui.Current()
	pal := theme.Ocean()
	dark := pal.Dark
	fontSize, weight, lh := s.textMetrics(b.Kind)

	wrap := ui.Column().Key("text-wrap").Style(style.Width(style.Fill))
	qDepth := b.QuoteDepth
	if b.Kind == model.BlockQuote && qDepth < 1 {
		qDepth = 1
	}
	if dec, kind, ok := s.matchBlockDecorator(b); ok {
		st := pal.Callout(decoratorCalloutKind(dec, kind))
		wrap.Style(style.Padding(s.scale(6), s.scale(12)), style.Radius(theme.RadiusMD), style.Background(st.BG), style.BorderWidth(1), style.BorderColor(st.Border))
	} else if b.Kind == model.BlockCallout {
		st := calloutTone(b.Callout, dark)
		wrap.Style(style.Padding(s.scale(10), s.scale(16), s.scale(10), s.scale(44)), style.Radius(theme.RadiusMD), style.Background(st.BG), style.BorderWidth(1), style.BorderColor(st.Border))
	} else if qDepth > 0 {
		qStep := s.scale(16)
		qBarW := max(2, s.scale(3))
		wrap.Style(style.Padding(s.scale(2), 0, s.scale(2), float32(qDepth)*qStep), style.BorderWidth(0, 0, 0, qBarW), style.BorderColor(pal.QuoteBar))
		if qDepth > 1 {
			qbCol := pal.QuoteBar
			depth := qDepth
			wrap.Draw(func(p *ui.Painter, r ui.Rect) {
				for d := 1; d < depth; d++ {
					bx := r.X + float32(d)*qStep
					p.Fill(ui.Rect{X: bx, Y: r.Y, W: qBarW, H: r.H}, qbCol, 0)
				}
			})
		}
	}

	wrap.Children(func() {
		if b.Kind == model.BlockCallout {
			st := calloutTone(b.Callout, dark)
			open := s.calloutMenuBlock == b.ID
			curKind := b.Callout
			if curKind == "" {
				curKind = model.CalloutNote
			}
			cBtnSz := s.scale(26)
			hdrTop := s.scale(10) + (fontSize*lh-cBtnSz)/2
			hdr := ui.Row().Key("callout-hdr").Style(style.Position(style.Absolute), style.Top(hdrTop), style.Left(s.scale(10)), style.Height(cBtnSz), style.Align(style.Center))
			hdr.Children(func() {
				toggleMenu := func() {
					if readOnly {
						return
					}
					if s.calloutMenuBlock == b.ID {
						s.calloutMenuBlock = 0
					} else {
						s.calloutMenuBlock = b.ID
						s.calloutMenuIndex = 0
						for i, k := range allCalloutKinds {
							if k == curKind {
								s.calloutMenuIndex = i
								break
							}
						}
					}
					appUi.Invalidate()
				}
				iconID := fmt.Sprintf("callout-icon-%d", b.ID)
				iconBtn := ui.ButtonBase().Key(iconID).Style(style.Width(cBtnSz), style.Height(cBtnSz), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer)).Label(calloutLabel(curKind))
				iconBG, iconBD := style.Transparent, style.Transparent
				if open {
					iconBG, iconBD = pal.Paper, st.Accent
				} else {
					iconBtn.Style(style.Hover(style.Background(pal.Paper), style.BorderColor(st.Border)), style.Pressed(style.Background(pal.Paper), style.BorderColor(st.Border)))
				}
				appUi.AnimateSurfaceColors(iconBtn, iconBG, iconBD, true)
				appUi.TactileButton(iconBtn, false, false, false)
				iconBtn.Children(func() {
					calloutIC := pal.TintedIconColors(st.Accent)
					calloutIC.Fill = st.IconFill
					icons.DrawAnimated(calloutIcon(curKind), s.scale(16), calloutIC, open)
				})
				s.recordOverlayBtn(iconID, iconBtn)
				iconBtn.OnClick(func() {
					toggleMenu()
				})
			})
		}
		inOriginDrag := s.isMouseDragging() && s.mouseOriginBlock == idx
		showInlineDiff := s.blockHasInlineRewrite(idx) && s.annotInlineEditBlock != b.ID
		if isFocused && !readOnly && !s.needsDetachedSelectionFocus() && (!s.hasMultiBlockSelection() || inOriginDrag) && !showInlineDiff {
			s.renderEditableTextBlock(idx, b, fontSize, weight, lh, deleteArmed)
			s.renderInlineSpanImages(b, readOnly)
			return
		}
		textCol := pal.Text
		if b.Kind == model.BlockHeading6 {
			textCol = pal.TextSecondary
		}
		edFont := resolvedEditorFont()
		plain := b.PlainText()
		origPlain := plain
		isDecorated := false
		if dec, _, ok := s.matchBlockDecorator(b); ok {
			isDecorated = true
			plain = decoratorDisplayText(plain, dec)
		}
		var rt ui.Element
		var pathCursor bool
		if isDecorated && plain != "" && (len(b.Spans) == 0 || strings.TrimSpace(origPlain) == "") {
			rt = ui.Text(plain).Key("rt-empty").PreserveSpaces().Style(style.FontSize(fontSize), style.FontWeight(style.Weight(weight)), style.LineHeight(lh), style.MinHeight(fontSize*lh), style.TextColor(pal.Placeholder), style.Width(style.Fill))
		} else if isDecorated && plain != origPlain && plain != "" {
			rt = ui.Text(plain).Key("rt").PreserveSpaces().Style(style.FontSize(fontSize), style.FontWeight(style.Weight(weight)), style.LineHeight(lh), style.MinHeight(fontSize*lh), style.TextColor(textCol), style.Width(style.Fill))
		} else if len(b.Spans) == 0 || plain == "" {
			rt = ui.Text("").Key("rt-empty").PreserveSpaces().Style(style.FontSize(fontSize), style.FontWeight(style.Weight(weight)), style.LineHeight(lh), style.MinHeight(fontSize*lh), style.TextColor(pal.Placeholder), style.Width(style.Fill))
			if _, _, _, selOk := s.blockSelectionSpanRange(idx); selOk && s.hasMultiBlockSelection() {
				selFill := pal.EditorSelectionBG()
				scale := min(fontSize/16, 1)
				chipTargetH := float32(math.Round(float64(fontSize + 5*scale)))
				rt.Draw(func(p *ui.Painter, r ui.Rect) {
					if r.W <= 0 || r.H <= 0 {
						return
					}
					h := max(r.H-1, chipTargetH+2)
					p.Fill(ui.Rect{
						X: r.X - theme.EditorSelectionPadX,
						Y: r.Y + (r.H-h)*0.5,
						W: r.W + 2*theme.EditorSelectionPadX,
						H: h,
					}, selFill, theme.EditorSelectionRadius)
				})
			}
		} else if showInlineDiff {
			rt = ui.Spans(s.buildInlineDiffDisplaySpans(idx, b, fontSize, weight)).Key("rt").PreserveSpaces().Style(style.FontSize(fontSize), style.FontWeight(style.Weight(weight)), style.LineHeight(lh), style.MinHeight(fontSize*lh), style.TextColor(textCol), style.Width(style.Fill))
			if !readOnly {
				diffBlockID := b.ID
				diffIdx := idx
				rt.OnClick(func() {
					s.annotInlineEditBlock = diffBlockID
					s.FocusBlock(diffIdx)
					appUi.Invalidate()
				})
			}
		} else {
			interactiveLinks := isHovered && !s.IsScrollingForHover(c.Now()) && blockHasLink(b)
			if interactiveLinks {
				rt = ui.RichText(func() {}).Key("rt").PreserveSpaces().Style(style.FontSize(fontSize), style.FontWeight(style.Weight(weight)), style.LineHeight(lh), style.MinHeight(fontSize*lh), style.TextColor(textCol), style.Width(style.Fill))
				rt.Children(func() {
					s.renderDisplaySpansChildren(idx, b, fontSize, weight)
				})
			} else {
				rt = ui.Spans(s.buildRenderDisplaySpans(b, fontSize, weight)).Key("rt").PreserveSpaces().Style(style.FontSize(fontSize), style.FontWeight(style.Weight(weight)), style.LineHeight(lh), style.MinHeight(fontSize*lh), style.TextColor(textCol), style.Width(style.Fill))
			}
			bands := s.blockHighlightBands(idx, b, pal, true)
			codeRanges := blockCodeRanges(b, fontSize)
			var pathLinks []appUi.RichLinkRange
			cmdActive := c.WindowActive().Peek() && c.Modifiers() == ui.Cmd && s.previewMedia == nil
			if len(bands) > 0 || len(codeRanges) > 0 {
				blockID := b.ID
				spansCopy := b.Spans
				pureSpans := s.buildPureDisplaySpans(b, fontSize, weight)
				var selRange [2]int
				if selLo, selHi, _, selOk := s.blockSelectionSpanRange(idx); selOk && selHi > selLo {
					selRange = [2]int{selLo, selHi}
				}
				var ptrWin ui.Point
				var hasPtr bool
				if len(codeRanges) > 0 {
					ptrWin, hasPtr = s.windowPointerStatus()
					if cmdActive && hasPtr && isHovered && !s.IsScrollingForHover(c.Now()) {
						if pPlain, lay, origin, ok := s.richBlockTextLayout(idx, b); ok {
							if pr, hit := s.hoveredInlinePathRange(b.Spans, pPlain, lay, origin, ptrWin, true); hit {
								pathLinks = []appUi.RichLinkRange{pr}
								pathCursor = true
							}
						}
					}
				}
				appUi.DrawRichDecorations(rt, plain, func(w float32) *appUi.TextLayout {
					return s.cachedShapeBlock(blockID, plain, spansCopy, idx, edFont, fontSize, weight, lh, w, true)
				}, appUi.RichDecorOptions{
					FontSize:     fontSize,
					Spans:        pureSpans,
					Bands:        bands,
					Links:        pathLinks,
					CodeRanges:   codeRanges,
					CodeBG:       pal.InlineCodeBG,
					CodeHoverBG:  pal.InlineCodeHoverBG,
					CodeEditBG:   pal.InlineCodeEditBG,
					SelRange:     selRange,
					OpaqueRanges: blockOpaqueBGRanges(b),
					LinkColor:    pal.Link,
					CaretPos:     -1,
					HasChipBG:    blockHasChipBG(b),
					PointerWin:   ptrWin,
					HasPointer:   hasPtr,
					CmdActive:    cmdActive,
				})
			}
		}
		if edFont != "" {
			rt.Style(style.Font(edFont))
		}
		if pathCursor {
			rt.Style(style.Cursor(style.CursorPointer))
		} else {
			rt.Style(style.Cursor(style.CursorText))
		}
		s.recordBlockTextLayoutBounds(b.ID, rt)
		rt.DrawOver(func(_ *ui.Painter, r ui.Rect) {
			s.recordBlockTextWinRect(b.ID, r)
		})
		s.renderInlineSpanImages(b, readOnly)
	})
}

func (s *Session) renderInlineSpanImages(b *model.Block, readOnly bool) {
	if b == nil || len(b.Spans) == 0 {
		return
	}
	type inlineImgItem struct {
		src        string
		alt        string
		link       string
		imgSrc     ui.ImageSource
		hasImage   bool
		loading    bool
		isRemote   bool
		natW, natH float32
		isBadge    bool
	}
	var items []inlineImgItem
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, sp := range b.Spans {
		src := strings.TrimSpace(sp.ImageSrc)
		if src == "" || IsSupportedVideoPath(src) {
			continue
		}
		it := inlineImgItem{
			src:  src,
			alt:  strings.TrimSpace(sp.Text),
			link: strings.TrimSpace(sp.Link),
		}
		if s.previewMedia != nil {
			asset := s.previewMedia(src, false, true)
			it.imgSrc = asset.Image
			it.hasImage = asset.Image != nil
			it.loading = asset.Loading
		} else {
			it.imgSrc, it.hasImage = s.resolveImageSource(src)
			if !it.hasImage {
				it.loading = s.isImageLoading(src)
				it.isRemote = isRemoteImageSource(src)
			}
		}
		if it.hasImage {
			it.natW, it.natH = ui.ImageSize(it.imgSrc)
			it.isBadge = it.natW > 0 && it.natH > 0 && it.natH <= 64 && it.natW <= 360
		}
		items = append(items, it)
	}
	if len(items) == 0 {
		return
	}

	pal := theme.Ocean()
	col := ui.Column().Key(fmt.Sprintf("inline-imgs-%d", b.ID)).Style(style.Width(style.Fill), style.Gap(theme.Space8), style.Margin(theme.Space8, 0, 0, 0))
	col.Children(func() {
		for i := 0; i < len(items); {
			if items[i].isBadge {
				start := i
				for i < len(items) && items[i].isBadge {
					i++
				}
				row := ui.Row().Key(fmt.Sprintf("inline-badges-%d-%d", b.ID, start)).Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(theme.Space6))
				row.Children(func() {
					for j := start; j < i; j++ {
						it := items[j]
						bw, bh := it.natW, it.natH
						if bh > 36 {
							scale := 36 / bh
							bw *= scale
							bh = 36
						}
						box := ui.Box().Key(fmt.Sprintf("inline-badge-%d-%d", b.ID, j)).
							Style(style.Width(bw), style.Height(bh), style.Radius(theme.RadiusXS), style.Overflow(style.Clip))
						if it.link != "" {
							box.Style(style.Cursor(style.CursorPointer))
						} else if s.previewMedia != nil && s.onPreviewMediaOpen != nil {
							box.Style(style.Cursor(style.CursorZoomIn))
						}
						box.Children(func() {
							src := themedImageSource(it.imgSrc, pal.Dark)
							ui.Image(func() ui.ImageSource { return src }).Style(style.Width(style.Fill), style.Height(style.Fill))
						})
						badgeItem := it
						badgeBlockID := b.ID
						box.OnClick(func() {
							if badgeItem.link != "" {
								s.openBlockLink(appUi.CurrentServices(), badgeItem.link)
							} else if s.previewMedia != nil && s.onPreviewMediaOpen != nil {
								s.onPreviewMediaOpen(badgeItem.src, false)
							}
							appUi.Invalidate()
						})
						if s.previewMedia == nil {
							box.OnPointer(func(ev ui.PointerEvent) {
								if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks >= 2 {
									s.OpenMediaLightboxBySrc(badgeBlockID, badgeItem.src)
									appUi.Invalidate()
								}
							})
						}
					}
				})
				continue
			}

			it := items[i]
			idxItem := i
			i++
			previewExpandable := s.previewMedia != nil && it.hasImage && s.onPreviewMediaOpen != nil
			docExpandable := s.previewMedia == nil && it.hasImage
			imgKey := fmt.Sprintf("inline-img-%d-%d", b.ID, idxItem)
			box := ui.Box().Key(imgKey).
				Style(style.Width(style.Fill), style.Radius(theme.RadiusSM), style.Overflow(style.Clip), style.BorderWidth(1), style.BorderColor(pal.Hairline))
			if it.hasImage && it.natW > 0 {
				box.Style(style.MaxWidth(it.natW))
			}
			if previewExpandable || (docExpandable && readOnly) {
				box.Style(style.Cursor(style.CursorZoomIn))
			} else if !it.hasImage && !it.loading && it.isRemote && !readOnly {
				box.Style(style.Cursor(style.CursorPointer))
			}
			imgHovSig := s.inlineImgHoverSignal(imgKey, s.hoveredInlineImg == imgKey)
			box.OnHover(func(in bool) {
				if appUi.IsScrollingForHover(ui.Element{}) {
					return
				}
				if in {
					s.hoveredInlineImg = imgKey
				} else if s.hoveredInlineImg == imgKey {
					s.hoveredInlineImg = ""
				}
				imgHovSig.Set(in)
			})
			imgItem := it
			imgBlockID := b.ID
			box.Children(func() {
				if it.hasImage {
					src := themedImageSource(it.imgSrc, pal.Dark)
					img := ui.Image(func() ui.ImageSource { return src }).Style(style.Width(style.Fill))
					if w, h := ui.ImageSize(src); w > 0 && h > 0 {
						img.Style(style.Height(style.Auto), style.AspectRatio(w/h))
					}
					if previewExpandable {
						ui.DynamicOn(imgHovSig.Get, func(hovered bool) {
							appUi.DrawMediaExpandBadge(fmt.Sprintf("inline-img-expand-%d-%d", b.ID, idxItem), theme.Tr("点击放大", "Click to zoom"), hovered, func() {
								s.onPreviewMediaOpen(imgItem.src, false)
								appUi.Invalidate()
							})
						})
					} else if docExpandable {
						ui.DynamicOn(imgHovSig.Get, func(hovered bool) {
							appUi.DrawMediaExpandBadge(fmt.Sprintf("inline-img-expand-%d-%d", b.ID, idxItem), theme.Tr("全屏查看", "Fullscreen"), hovered, func() {
								s.OpenMediaLightboxBySrc(imgBlockID, imgItem.src)
								appUi.Invalidate()
							})
						})
					}
				} else {
					ui.DynamicOn(imgHovSig.Get, func(imgHovered bool) {
						ui.Untrack(func() struct{} {
							phActive := imgHovered && !imgItem.loading && imgItem.isRemote && !readOnly
							phBG := pal.CodeBlockBG
							if phActive {
								phBG = pal.Hover
							}
							phH := s.scale(48)
							if imgItem.loading {
								phH = s.scale(56)
							}
							ph := ui.Row().Key(fmt.Sprintf("inline-img-ph-%d-%d", imgBlockID, idxItem)).
								Style(style.Width(style.Fill), style.Height(phH), style.Align(style.Center), style.Justify(style.Center), style.Gap(theme.Space8), style.Padding(0, theme.Space12, 0, theme.Space12))
							appUi.AnimateSurfaceColors(ph, phBG, style.Transparent, false)
							if !imgItem.loading && imgItem.isRemote && !readOnly {
								ph.Style(style.Hover(style.Background(pal.Hover)))
							}
							ph.Children(func() {
								if imgItem.loading {
									appUi.SparkleLoader(theme.IconAction, pal.Accent, pal.AccentHover)
								} else {
									icons.DrawAnimated(icons.Image, 18, pal.HoverIconColors(phActive), phActive)
								}
								lbl := imgItem.alt
								if lbl == "" {
									lbl = imgItem.src
								}
								if imgItem.loading && lbl == "" {
									lbl = theme.Tr("正在加载图片…", "Loading image…")
								}
								if phActive {
									appUi.SemanticTag(appUi.TagOptions{
										Label:   theme.Tr("点击重试", "Click to retry"),
										Tone:    appUi.TagAccent,
										Pill:    true,
										Compact: true,
									})
								}
								txtCol := pal.TextSecondary
								if phActive {
									txtCol = pal.Text
								}
								if lbl != "" {
									ui.Text(lbl).Style(style.FontSize(theme.FontBody), style.TextColor(txtCol), style.SingleLine(true), style.MinWidth(0), style.Shrink(1), style.Ellipsis("…"))
								}
							})
							return struct{}{}
						})
					})
				}
			})
			box.OnClick(func() {
				if previewExpandable {
					s.onPreviewMediaOpen(imgItem.src, false)
					appUi.Invalidate()
				} else if docExpandable && readOnly {
					s.OpenMediaLightboxBySrc(imgBlockID, imgItem.src)
					appUi.Invalidate()
				} else if !imgItem.hasImage && !imgItem.loading && imgItem.isRemote && !readOnly {
					s.retryImageLoad(imgItem.src)
					appUi.Invalidate()
				}
			})
			if docExpandable {
				box.OnPointer(func(ev ui.PointerEvent) {
					if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks >= 2 {
						s.OpenMediaLightboxBySrc(imgBlockID, imgItem.src)
						appUi.Invalidate()
					}
				})
			}
		}
	})
}

func spanLinkAtOffset(b *model.Block, off int) string {
	pos := 0
	for _, sp := range b.Spans {
		next := pos + len([]rune(sp.Text))
		if off >= pos && off <= next && sp.Link != "" && !strings.HasPrefix(sp.Link, inlinePathLinkPrefix) {
			return sp.Link
		}
		pos = next
	}
	return ""
}

func (s *Session) renderEditableTextBlock(idx int, b *model.Block, fontSize float32, weight int, lh float32, deleteArmed bool) {
	c := ui.Current()
	pal := theme.Ocean()
	origPlain := b.PlainText()
	draft := origPlain
	isDecorated := false
	if dec, _, ok := s.matchBlockDecorator(b); ok {
		isDecorated = true
		draft = decoratorDisplayText(draft, dec)
	}
	decoratedOverride := isDecorated && draft != origPlain
	st := s.richInputState(b.ID)

	wrap := ui.Box().Key("edit-wrap").Style(style.Width(style.Fill))
	showEmptyHint := wrap.FocusWithin() || s.focusPending || (idx == 0 && s.isEmptyDocument())
	var hint *emptyHintSpec
	// IME preedit is visible before it becomes part of the block text.
	if showEmptyHint && !st.Composing() {
		hint = s.emptyHintFor(b, deleteArmed)
	}
	s.paintEmptyHintBand(wrap, hint, fontSize, lh)

	wrap.Children(func() {
		textCol := pal.Text
		if b.Kind == model.BlockHeading6 {
			textCol = pal.TextSecondary
		}
		caretCol := pal.Accent
		if deleteArmed {
			caretCol = pal.Danger
		}
		edFont := resolvedEditorFont()
		syncSel := s.selSyncPending && s.selAnchor.Block == idx && s.selHead.Block == idx
		if syncSel {
			s.selSyncPending = false
		}
		carryX, carry := s.takeCarryColumn(syncSel)
		multiSel := s.hasMultiBlockSelection()
		var multiSelRange [2]int
		if multiSel {
			if selLo, selHi, _, selOk := s.blockSelectionSpanRange(idx); selOk && selHi > selLo {
				multiSelRange = [2]int{selLo, selHi}
			}
		}

		svcBlock := appUi.CurrentServices()
		focusBlockID := b.ID
		blockLinks := blockLinkRanges(b)
		if c.WindowActive().Peek() && c.Modifiers() == ui.Cmd && s.previewMedia == nil && !s.IsScrollingForHover(c.Now()) && !st.Composing() {
			if ptrWin, hasPtr := s.windowPointerStatus(); hasPtr {
				if pPlain, lay, origin, ok := s.richBlockTextLayout(idx, b); ok {
					if pr, hit := s.hoveredInlinePathRange(b.Spans, pPlain, lay, origin, ptrWin, true); hit {
						blockLinks = append(blockLinks, pr)
					}
				}
			}
		}

		var richSpans []ui.Span
		var richCodeRanges []appUi.RichCodeRange
		if decoratedOverride {
			blockLinks = nil
		} else {
			richSpans = s.buildPureDisplaySpans(b, fontSize, weight)
			richCodeRanges = blockCodeRanges(b, fontSize)
		}

		in := appUi.RichInput(st, appUi.RichInputOptions{
			Key:               "input",
			Text:              draft,
			Spans:             richSpans,
			Font:              edFont,
			FontSize:          fontSize,
			FontWeight:        weight,
			LineHeight:        lh,
			MinHeight:         fontSize * lh,
			TextColor:         textCol,
			SelectionBG:       pal.EditorSelectionBG(),
			SelectionFG:       textCol,
			CaretColor:        caretCol,
			LinkColor:         pal.Link,
			HideCaret:         s.caretHidden,
			SuppressSelection: multiSel || s.toolbarPop == "comment",
			SuppressNavKeys:   s.hasMenuPopupOpen(),
			SuppressKey: func(key ui.Key, mods ui.Modifiers) bool {
				return s.outlinePanelCapturesNav() && isOutlineNavKey(key, mods)
			},
			SyncSelection: syncSel,
			FocusPending:  s.focusPending,
			Anchor:        s.selAnchor.Offset,
			Caret:         s.selHead.Offset,
			Bands:         s.blockHighlightBands(idx, b, pal, multiSel || s.toolbarPop == "comment"),
			Links:         blockLinks,
			CodeRanges:    richCodeRanges,
			CodeBG:        pal.InlineCodeBG,
			CodeHoverBG:   pal.InlineCodeHoverBG,
			CodeEditBG:    pal.InlineCodeEditBG,
			SelRange:      multiSelRange,
			OpaqueRanges:  blockOpaqueBGRanges(b),
			HasChipBG:     blockHasChipBG(b),
			OnBounds: func(r ui.Rect) {
				s.recordBlockTextWinRect(b.ID, r)
			},
			OnChange: func(newText string, _, caret int) {
				s.caretHidden = false
				s.reactionPickerAnnotID = ""
				st.SetOnDetachedReplace(s.insertDetachedTextIntoFocusedBlock)
				s.applyBlockTextEditWithEdge(idx, newText, caret, st.CodeEdge())
				if s.doc != nil && s.focusedBlock == idx && idx < len(s.doc.Blocks) {
					after := s.doc.Blocks[idx].PlainText()
					if after != newText || s.postEditCodeEdge != appUi.RichCodeEdgeNone {
						st.SyncWithCodeEdge(after, s.selAnchor.Offset, s.selHead.Offset, s.postEditCodeEdge)
						s.postEditCodeEdge = appUi.RichCodeEdgeNone
						s.selSyncPending = false
					}
				}
			},
			OnText: func(text string, anchor, caret int) bool {
				s.caretHidden = false
				s.reactionPickerAnnotID = ""
				return s.handleBlockTextInput(idx, text, anchor, caret)
			},
			OnSelect: func(anchor, caret int) {
				s.caretHidden = false
				prevOff := -1
				if s.selAnchor.Block == idx && s.selHead.Block == idx && s.selAnchor.Offset == s.selHead.Offset {
					prevOff = s.selHead.Offset
				}
				s.clearAutoConvertState()
				crossBlockDrag := s.isMouseDragging() && s.mouseOriginBlock == idx && s.hasMultiBlockSelection()
				if !crossBlockDrag {
					s.selAnchor = Position{Block: idx, Offset: anchor}
					s.selHead = Position{Block: idx, Offset: caret}
					if prevOff >= 0 && s.doc != nil && idx >= 0 && idx < len(s.doc.Blocks) {
						s.recordRightStyleBias(b.ID, false, tableCellKey{}, s.doc.Blocks[idx].Spans, prevOff, anchor, caret)
					}
				}
			},
			OnDragMove: func(winPt ui.Point) {
				s.handleRichInputDragMove(st, idx, winPt)
			},
			OnCopy: func(svc appUi.Services) bool {
				return s.CopySelection(svc)
			},
			OnCut: func(svc appUi.Services) bool {
				if s.hasNonEmptySelection() {
					return s.CutSelection(svc)
				}
				return false
			},
			OnPaste: func(svc appUi.Services, pasted string) bool {
				return s.PasteFromClipboard(svc, pasted, true)
			},
			OnPastePlain: func(svc appUi.Services, pasted string) bool {
				return s.PastePlainFromClipboard(svc, pasted, true)
			},
			OnOpenLink: func(url string) {
				s.openBlockLink(svcBlock, url)
			},
			OnResolveCmdLink: func(pt ui.Point, lay *appUi.TextLayout, text string) string {
				if s.doc == nil || idx < 0 || idx >= len(s.doc.Blocks) || s.doc.Blocks[idx].ID != focusBlockID {
					return ""
				}
				return s.resolveCmdClickPathAtPoint(s.doc.Blocks[idx].Spans, text, lay, pt)
			},
			OnContextMenu: func(m *ui.Menu) {
				s.appendInlinePathContextMenu(m, svcBlock, fmt.Sprintf("block:%d", focusBlockID))
			},
			CarryColumnX: carryX,
			CarryColumn:  carry,
			OnEdge: func(e appUi.RichEdge) bool {
				return s.navigatePastBlock(idx, e)
			},
			OnKey: func(key ui.Key, mods ui.Modifiers, curText string, anchor, caret int) bool {
				s.caretHidden = false
				s.reactionPickerAnnotID = ""
				slashShiftEnter := s.blockMenu != nil && s.blockMenu.Mode == menuSlash && s.blockMenu.BlockIdx == idx && mods == ui.Shift && key == ui.KeyEnter
				if (!slashShiftEnter && s.hasMenuPopupOpen()) || (s.outlinePanelCapturesNav() && isOutlineNavKey(key, mods)) {
					return false
				}
				if s.navigateDocEdge(key, mods) {
					return true
				}
				selLo, selHi := min(anchor, caret), max(anchor, caret)

				if s.rangeShortcut(mods, key) {
					return true
				}
				if s.handleBlockAndFormatShortcut(mods, key) {
					return true
				}
				if s.handleInlineFormatShortcut(mods, key) {
					return true
				}

				switch {
				case mods == ui.Cmd && key == ui.KeyA:
					rlen := len([]rune(curText))
					if s.hasMultipleVisibleBlocks() && (rlen == 0 || (selLo == 0 && selHi >= rlen)) {
						s.SelectAllBlocks()
						return true
					}
				case mods == ui.Cmd && key == ui.KeyZ:
					s.Undo()
					return true
				case (mods == ui.Cmd|ui.Shift && key == ui.KeyZ) || (mods == ui.Cmd && key == ui.KeyY):
					s.Redo()
					return true
				case s.isFindShortcut(mods, key):
					if s.HasMindMapFullscreen() && s.OpenMindMapFind() {
						s.requestRedraw()
						return true
					}
					s.ToggleFind()
					return true
				case mods == 0 && key == ui.KeyEnter:
					if s.handleEnterOnBlock(idx, curText, caret) {
						return true
					}
				case mods == ui.Shift && key == ui.KeyEnter:
					if s.handleShiftEnterOnBlock(idx, curText, caret) {
						return true
					}
				case mods == 0 && (key == ui.KeyBackspace || key == ui.KeyDelete):
					if s.hasMultiBlockSelection() {
						return s.DeleteSelection()
					}
					if key == ui.KeyBackspace && selLo == selHi {
						if s.tryUndoAutoConvertBackspace(idx, curText, caret) {
							return true
						}
						if s.handleBackspaceOnBlock(idx, curText, caret) {
							return true
						}
					}
				case (mods == 0 || mods == ui.Shift) && key == ui.KeyTab:
					if s.hasMultiBlockSelection() {
						s.indentMultiBlockSelection(mods == ui.Shift)
						return true
					}
					if b.Kind.IsList() {
						if mods == 0 && b.Indent < 8 {
							s.pushUndo()
							b.Indent++
							b.Dirty = true
							b.CleanSource = ""
							s.markDirty()
						} else if mods == ui.Shift && b.Indent > 0 {
							s.pushUndo()
							b.Indent--
							b.Dirty = true
							b.CleanSource = ""
							s.markDirty()
						}
					}
					return true
				}
				return false
			},
		})
		if in.Focused() {
			s.frameTabChildFocused = true
		}

		s.recordBlockTextLayoutBounds(b.ID, in)
		_ = s.updateFocusedRichInputDrag(s.frameRoot, st, idx)

		s.applyPendingFocus(in)
		s.renderEmptyHintRow(hint, fontSize, weight, lh)
	})
}

func inlineCodeStyle(baseSize float32) (fg, bg style.Color, padX, padY, radius float32) {
	pal := theme.Ocean()
	fg = pal.InlineCodeFG
	bg = pal.InlineCodeBG
	scale := min(baseSize/16, 1)
	padX = min(baseSize*0.2+0.8*scale, 7)
	targetH := float32(math.Round(float64(baseSize + 5*scale)))
	padY = max((targetH-baseSize*1.32)*0.5, 0)
	radius = max(min(float32(math.Round(float64(4*scale))), 5), 3)
	return
}

func isMacSystemUICJKLeakPunct(r rune) bool {
	switch r {
	case '：', '，', '、', '。', '；', '！', '？',
		'）', '】', '》', '」', '』', '〕', '〉', '｝', '］', '”', '’':
		return true
	default:
		return false
	}
}

// stabilizeSystemUICJKPunctBeforeFontChange works around a macOS CoreText bug where
// trailing fullwidth CJK punctuation shaped with system-ui (.AppleSystemUIFont /
// .PingFangUI) right before a different-font span (such as inline code/math) collapses
// to half-width and leaks its missing advance (+3.75~7.5pt) onto the last glyph of the
// following span. Assigning that trailing punctuation slice to PingFang SC keeps the
// punctuation fullwidth and leaves the following code span's glyph advances exact.
func stabilizeSystemUICJKPunctBeforeFontChange(spans []ui.Span, hasCustomFont []bool, baseFont string) []ui.Span {
	if runtime.GOOS != "darwin" || len(spans) < 2 || !strings.HasPrefix(baseFont, "system-ui") {
		return spans
	}
	var cuts []int
	needBreak := false
	for i := len(spans) - 1; i >= 0; i-- {
		sp := spans[i]
		if sp.Text == "" {
			continue
		}
		if i < len(hasCustomFont) && hasCustomFont[i] {
			needBreak = true
			continue
		}
		if !needBreak {
			continue
		}
		cut := len(sp.Text)
		for cut > 0 {
			r, sz := utf8.DecodeLastRuneInString(sp.Text[:cut])
			if !isMacSystemUICJKLeakPunct(r) {
				break
			}
			cut -= sz
		}
		if cut < len(sp.Text) {
			if cuts == nil {
				cuts = make([]int, len(spans))
				for k := range cuts {
					cuts[k] = -1
				}
			}
			cuts[i] = cut
			needBreak = cut == 0
		} else {
			needBreak = false
		}
	}
	if cuts == nil {
		return spans
	}
	out := make([]ui.Span, 0, len(spans)+2)
	for i, sp := range spans {
		cut := cuts[i]
		if cut < 0 {
			out = append(out, sp)
			continue
		}
		if cut > 0 {
			head := sp
			head.Text = sp.Text[:cut]
			out = append(out, head)
		}
		punct := sp
		punct.Text = sp.Text[cut:]
		punct.Style = style.Of(punct.Style, style.Font("PingFang SC"))
		out = append(out, punct)
	}
	return out
}

// buildPureSpan converts a single model.Span into its layout-invariant ui.Span without
// ever splitting spans on selection, find, or annotations (so PaddingX and ligatures never shift).
func buildPureSpan(sp model.Span, baseSize float32, baseWeight int, codeFG, codeBG style.Color, codePadX, codePadY, codeRadius float32, omitCodeBG bool) (ui.Span, bool, bool) {
	pal := theme.Ocean()
	dark := pal.Dark
	var attrs []style.Attr
	weight := 0
	if sp.Marks&model.MarkBold != 0 {
		weight = max(baseWeight, 600)
	}
	if sp.Marks&model.MarkItalic != 0 {
		attrs = append(attrs, style.Italic(true))
	}
	if sp.Marks&model.MarkUnderline != 0 {
		attrs = append(attrs, style.Underline(true))
	}
	if sp.Marks&model.MarkStrike != 0 {
		attrs = append(attrs, style.Strikethrough(true))
	}
	if sp.Marks&model.MarkSuperscript != 0 {
		attrs = append(attrs, style.FontSize(max(baseSize*0.72, 9)), style.BaselineShift(baseSize*0.34))
	} else if sp.Marks&model.MarkSubscript != 0 {
		attrs = append(attrs, style.FontSize(max(baseSize*0.72, 9)), style.BaselineShift(-baseSize*0.18))
	}
	hasNamedBG := false
	hasCustomFont := false
	var fgColor style.Color
	hasFG := false
	var bgColor style.Color
	hasBG := false
	var radius float32
	if sp.Marks&model.MarkCode != 0 {
		if cf := resolvedCodeFont(); cf != "" {
			attrs = append(attrs, style.Font(cf))
			hasCustomFont = true
		}
		attrs = append(attrs, style.FontSize(baseSize), style.Padding(codePadY, codePadX))
		weight = max(weight, theme.WeightRegular)
		fgColor, hasFG = codeFG, true
		if !omitCodeBG {
			bgColor, hasBG = codeBG, true
			radius = codeRadius
		}
	} else if sp.Marks&model.MarkMath != 0 {
		if cf := resolvedCodeFont(); cf != "" {
			attrs = append(attrs, style.Font(cf))
			hasCustomFont = true
		}
		attrs = append(attrs, style.Italic(true), style.FontSize(baseSize), style.Padding(codePadY, codePadX))
		weight = max(weight, theme.WeightRegular)
		fgColor, hasFG = pal.Accent, true
		if !omitCodeBG {
			bgColor, hasBG = codeBG, true
			radius = codeRadius
		}
	}
	if weight > 0 {
		attrs = append(attrs, style.FontWeight(style.Weight(weight)))
	}
	if sp.Link != "" {
		fgColor, hasFG = pal.Link, true
	}
	if col, ok := theme.ResolveNamedFG(sp.FGColor, dark); ok {
		fgColor, hasFG = col, true
	}
	if hasFG {
		attrs = append(attrs, style.TextColor(fgColor))
	}
	if bg, ok := theme.ResolveNamedBG(sp.BGColor, dark); ok {
		bgColor, hasBG = bg, true
		radius = 3
		hasNamedBG = true
	}
	if hasBG {
		attrs = append(attrs, style.Background(bgColor))
		if radius > 0 {
			attrs = append(attrs, style.Radius(radius))
		}
	}
	u := ui.Span{Text: sp.Text}
	if len(attrs) > 0 {
		u.Style = style.Of(attrs...)
	}
	return u, hasNamedBG, hasCustomFont
}

func blockHasLink(b *model.Block) bool {
	if b == nil {
		return false
	}
	for _, sp := range b.Spans {
		if sp.Link != "" {
			return true
		}
	}
	return false
}

type cachedDisplaySpans struct {
	spansHash    uint64
	baseSize     float32
	baseWeight   int
	dark         bool
	textCol      style.Color
	accentCol    style.Color
	linkCol      style.Color
	inlineCodeFG style.Color
	inlineCodeBG style.Color
	edFont       string
	codeFont     string
	render       []ui.Span
	pure         []ui.Span
}

func hashBlockSpans(spans []model.Span) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	h := uint64(offset64)
	mixByte := func(b byte) {
		h ^= uint64(b)
		h *= prime64
	}
	mixStr := func(str string) {
		for i := 0; i < len(str); i++ {
			h ^= uint64(str[i])
			h *= prime64
		}
		mixByte(0xff)
	}
	for i := range spans {
		sp := &spans[i]
		mixStr(sp.Text)
		m := uint64(sp.Marks)
		h ^= m
		h *= prime64
		if sp.ImageAltEmpty {
			mixByte(1)
		} else {
			mixByte(0)
		}
		mixStr(sp.Link)
		mixStr(sp.LinkTitle)
		mixStr(sp.ImageSrc)
		mixStr(sp.ImageTitle)
		mixStr(sp.FGColor)
		mixStr(sp.BGColor)
	}
	return h
}

func (s *Session) cachedDisplaySpansEntry(b *model.Block, baseSize float32, baseWeight int, forRender bool) []ui.Span {
	if b == nil || len(b.Spans) == 0 {
		return nil
	}
	pal := theme.Ocean()
	edFont := resolvedEditorFont()
	cdFont := resolvedCodeFont()
	sh := hashBlockSpans(b.Spans)
	if s.displaySpansCache == nil {
		s.displaySpansCache = make(map[model.BlockID]cachedDisplaySpans)
	}
	ent, ok := s.displaySpansCache[b.ID]
	sameKey := ok &&
		ent.spansHash == sh &&
		ent.baseSize == baseSize &&
		ent.baseWeight == baseWeight &&
		ent.dark == pal.Dark &&
		ent.textCol == pal.Text &&
		ent.accentCol == pal.Accent &&
		ent.linkCol == pal.Link &&
		ent.inlineCodeFG == pal.InlineCodeFG &&
		ent.inlineCodeBG == pal.InlineCodeBG &&
		ent.edFont == edFont &&
		ent.codeFont == cdFont
	if sameKey {
		if forRender && ent.render != nil {
			return ent.render
		}
		if !forRender && ent.pure != nil {
			return ent.pure
		}
	} else {
		ent = cachedDisplaySpans{
			spansHash:    sh,
			baseSize:     baseSize,
			baseWeight:   baseWeight,
			dark:         pal.Dark,
			textCol:      pal.Text,
			accentCol:    pal.Accent,
			linkCol:      pal.Link,
			inlineCodeFG: pal.InlineCodeFG,
			inlineCodeBG: pal.InlineCodeBG,
			edFont:       edFont,
			codeFont:     cdFont,
		}
	}
	codeFG, codeBG, codePadX, codePadY, codeRadius := inlineCodeStyle(baseSize)
	out := make([]ui.Span, 0, len(b.Spans))
	hasFont := make([]bool, 0, len(b.Spans))
	for _, sp := range b.Spans {
		u, _, cf := buildPureSpan(sp, baseSize, baseWeight, codeFG, codeBG, codePadX, codePadY, codeRadius, forRender)
		out = append(out, u)
		hasFont = append(hasFont, cf)
	}
	built := stabilizeSystemUICJKPunctBeforeFontChange(out, hasFont, edFont)
	if forRender {
		ent.render = built
	} else {
		ent.pure = built
	}
	s.displaySpansCache[b.ID] = ent
	return built
}

func (s *Session) buildRenderDisplaySpans(b *model.Block, baseSize float32, baseWeight int) []ui.Span {
	return s.cachedDisplaySpansEntry(b, baseSize, baseWeight, true)
}

func (s *Session) buildPureDisplaySpans(b *model.Block, baseSize float32, baseWeight int) []ui.Span {
	return s.cachedDisplaySpansEntry(b, baseSize, baseWeight, false)
}

func (s *Session) buildDisplaySpan(idx int, b *model.Block, sp model.Span, start, end int, baseSize float32, baseWeight int, codeFG, codeBG style.Color, codePadX, codePadY, codeRadius float32) (ui.Span, bool, bool) {
	pal := theme.Ocean()
	u, hasNamedBG, cf := buildPureSpan(sp, baseSize, baseWeight, codeFG, codeBG, codePadX, codePadY, codeRadius, false)
	if b != nil {
		if !hasNamedBG {
			if annCol, ok := s.annotationHighlightColor(b.ID, start, end, pal); ok {
				u.Style = style.Of(u.Style, style.Background(annCol), style.Radius(theme.EditorSelectionRadius))
			}
		}
		if findCol, ok := s.findHighlightColor(idx, start, end, pal); ok {
			u.Style = style.Of(u.Style, style.Background(findCol), style.Radius(theme.EditorSelectionRadius))
		}
	}
	if selLo, selHi, _, selOk := s.blockSelectionSpanRange(idx); selOk && end > selLo && start < selHi {
		u.Style = style.Of(u.Style, style.Background(pal.EditorSelectionBG()), style.Radius(theme.EditorSelectionRadius))
	}
	return u, hasNamedBG, cf
}

type spanUIKey struct {
	idx int
}

type tableRowUIKey struct {
	row int
}

type tableRowSkipUIKey struct {
	start int
}

type tableCellPosKey struct {
	row int
	col int
}

type cachedCodeSyntax struct {
	code    string
	canon   string
	dark    bool
	colors  syntaxColorKey
	langGen uint64
	spans   []ui.Span
	ranges  []ui.TextRange
}

type cachedCodePreview struct {
	code         string
	canon        string
	csvRows      [][]string
	csvTruncated bool
	mathText     string
	mathErr      string
	mmdNodes     []string
	mmdLabels    map[string]string
	mmdEdges     []codepreview.MermaidEdge
	mmdErr       string
}

func (s *Session) renderDisplaySpansChildren(_ int, b *model.Block, baseSize float32, baseWeight int) {
	c := ui.Current()
	codeFG, codeBG, codePadX, codePadY, codeRadius := inlineCodeStyle(baseSize)
	raw := make([]ui.Span, 0, len(b.Spans))
	hasFont := make([]bool, 0, len(b.Spans))
	for _, sp := range b.Spans {
		u, _, cf := buildPureSpan(sp, baseSize, baseWeight, codeFG, codeBG, codePadX, codePadY, codeRadius, true)
		raw = append(raw, u)
		hasFont = append(hasFont, cf)
	}
	stabilized := stabilizeSystemUICJKPunctBeforeFontChange(raw, hasFont, resolvedEditorFont())
	spanLinks := make([]string, len(stabilized))
	if len(stabilized) == len(b.Spans) {
		for i, sp := range b.Spans {
			spanLinks[i] = sp.Link
		}
	} else {
		// Map split spans back to their source span's Link by byte progress.
		srcIdx, srcOff := 0, 0
		for i, u := range stabilized {
			for srcIdx < len(b.Spans) && srcOff >= len(b.Spans[srcIdx].Text) {
				srcIdx++
				srcOff = 0
			}
			if srcIdx < len(b.Spans) {
				spanLinks[i] = b.Spans[srcIdx].Link
				srcOff += len(u.Text)
			}
		}
	}
	for i, u := range stabilized {
		el := ui.Spans([]ui.Span{u}).Key(spanUIKey{idx: i})
		if spanLinks[i] != "" {
			el.Style(style.Hover(style.Underline(true)))
			if s.readOnly || c.Modifiers() == ui.Cmd {
				el.Style(style.Cursor(style.CursorPointer))
			}
			linkTrigger := theme.Tr("⌘ + 点击", "⌘ + Click")
			if s.readOnly {
				linkTrigger = theme.Tr("点击", "Click")
			} else if !theme.IsMacOS() {
				linkTrigger = theme.Tr("Ctrl + 点击", "Ctrl + Click")
			}
			appUi.RichTooltip(el, appUi.TooltipSpec{
				Pill:      true,
				Placement: appUi.TooltipAbove,
				Rows: []appUi.TooltipRow{{
					Trigger:     linkTrigger,
					TriggerTone: appUi.TooltipToneAccent,
					Detail:      theme.Tr("访问链接", "open link"),
				}},
			})
		}
	}
}

func (s *Session) blockHasInlineRewrite(idx int) bool {
	if s.aiDisabled || len(s.annotations) == 0 {
		return false
	}
	for _, ann := range s.annotations {
		if !isAnnotationVisible(ann) {
			continue
		}
		if _, _, ok := s.activeInlineRewrite(ann); !ok {
			continue
		}
		if _, _, ok := s.annotationBlockRange(ann, idx); ok {
			return true
		}
	}
	return false
}

func (s *Session) buildInlineDiffDisplaySpans(idx int, b *model.Block, baseSize float32, baseWeight int) []ui.Span {
	if b == nil || len(b.Spans) == 0 {
		return nil
	}
	pal := theme.Ocean()
	type inlineRW struct {
		lo, hi     int
		text       string
		busy       bool
		insertHere bool
		inserted   bool
	}
	var rewrites []inlineRW
	for _, ann := range s.annotations {
		if !isAnnotationVisible(ann) {
			continue
		}
		rwText, busy, ok := s.activeInlineRewrite(ann)
		if !ok {
			continue
		}
		lo, hi, ok := s.annotationBlockRange(ann, idx)
		if !ok {
			continue
		}
		aIdx := s.blockIndexByID(ann.StartBlockID)
		bIdx := s.blockIndexByID(ann.EndBlockID)
		endIdx := max(aIdx, bIdx)
		rewrites = append(rewrites, inlineRW{
			lo:         lo,
			hi:         hi,
			text:       rwText,
			busy:       busy,
			insertHere: idx == endIdx,
		})
	}

	codeFG, codeBG, codePadX, codePadY, codeRadius := inlineCodeStyle(baseSize)
	spans := s.splitSpansForHighlights(idx, b.ID, b.Spans)
	out := make([]ui.Span, 0, len(spans)+len(rewrites))
	hasFont := make([]bool, 0, len(spans)+len(rewrites))
	pos := 0
	for _, sp := range spans {
		n := len([]rune(sp.Text))
		s0, s1 := pos, pos+n
		inRewrite := false
		for i := range rewrites {
			if s1 > rewrites[i].lo && s0 < rewrites[i].hi {
				inRewrite = true
				break
			}
		}
		if inRewrite {
			u, _, cf := buildPureSpan(sp, baseSize, baseWeight, codeFG, codeBG, codePadX, codePadY, codeRadius, true)
			u.Style = style.Of(u.Style, style.Strikethrough(true), style.TextColor(pal.Placeholder), style.Background(style.Transparent))
			out = append(out, u)
			hasFont = append(hasFont, cf)
		} else {
			u, _, cf := s.buildDisplaySpan(idx, b, sp, s0, s1, baseSize, baseWeight, codeFG, codeBG, codePadX, codePadY, codeRadius)
			out = append(out, u)
			hasFont = append(hasFont, cf)
		}
		pos = s1
		for i := range rewrites {
			if rewrites[i].insertHere && !rewrites[i].inserted && rewrites[i].hi == pos {
				rewrites[i].inserted = true
				fg := pal.SelectionFG
				bg := pal.AnnotationDone
				if rewrites[i].busy {
					fg = pal.TextSecondary
					bg = pal.Hover
				}
				out = append(out, ui.Span{
					Text: rewrites[i].text,
					Style: style.Of(style.FontSize(baseSize),
						style.FontWeight(style.Weight(
							baseWeight)),
						style.TextColor(fg),
						style.Background(bg),
						style.Radius(theme.RadiusXS)),
				})
				hasFont = append(hasFont, false)
			}
		}
	}
	return stabilizeSystemUICJKPunctBeforeFontChange(out, hasFont, resolvedEditorFont())
}

func (s *Session) buildDisplaySpans(idx int, b *model.Block, baseSize float32, baseWeight int) []ui.Span {
	if b == nil || len(b.Spans) == 0 {
		return nil
	}
	codeFG, codeBG, codePadX, codePadY, codeRadius := inlineCodeStyle(baseSize)
	spans := s.splitSpansForHighlights(idx, b.ID, b.Spans)
	out := make([]ui.Span, 0, len(spans))
	hasFont := make([]bool, 0, len(spans))
	pos := 0
	for _, sp := range spans {
		n := len([]rune(sp.Text))
		u, _, cf := s.buildDisplaySpan(idx, b, sp, pos, pos+n, baseSize, baseWeight, codeFG, codeBG, codePadX, codePadY, codeRadius)
		out = append(out, u)
		hasFont = append(hasFont, cf)
		pos += n
	}
	return stabilizeSystemUICJKPunctBeforeFontChange(out, hasFont, resolvedEditorFont())
}

func (s *Session) buildInputTextRanges(idx int, b *model.Block) []ui.TextRange {
	pal := theme.Ocean()
	dark := pal.Dark
	var out []ui.TextRange
	pos := 0
	for _, sp := range b.Spans {
		rlen := len([]rune(sp.Text))
		s0, s1 := pos, pos+rlen
		pos = s1
		var tr ui.TextRange
		hasStyle := false
		if sp.Marks&model.MarkBold != 0 {
			tr.Start, tr.End, tr.Weight = s0, s1, style.Weight(600)
			hasStyle = true
		}
		if sp.Marks&model.MarkCode != 0 {
			tr.Start, tr.End, tr.Color = s0, s1, pal.InlineCodeFG
			if tr.Weight == 0 {
				tr.Weight = style.Weight(theme.WeightRegular)
			}
			hasStyle = true
		} else if sp.Marks&model.MarkMath != 0 {
			tr.Start, tr.End, tr.Color = s0, s1, pal.Accent
			if tr.Weight == 0 {
				tr.Weight = style.Weight(theme.WeightRegular)
			}
			hasStyle = true
		}
		if col, ok := theme.ResolveNamedFG(sp.FGColor, dark); ok {
			tr.Start, tr.End, tr.Color = s0, s1, col
			hasStyle = true
		} else if sp.Link != "" {
			tr.Start, tr.End, tr.Color = s0, s1, pal.Link
			hasStyle = true
		}
		if hasStyle {
			out = append(out, tr)
		}
	}
	// Find matches and selections are painted as bands behind glyphs rather than recolored.
	return out
}

func (s *Session) rangeHasAnnotation(id model.BlockID, start, end int) bool {
	idx := s.blockIndexByID(id)
	for _, ann := range s.annotations {
		aIdx := s.blockIndexByID(ann.StartBlockID)
		bIdx := s.blockIndexByID(ann.EndBlockID)
		if aIdx < 0 || bIdx < 0 || idx < aIdx || idx > bIdx {
			continue
		}
		aOff := 0
		if idx == aIdx {
			aOff = ann.StartOffset
		}
		bOff := 1 << 30
		if idx == bIdx {
			bOff = ann.EndOffset
		}
		if end > aOff && start < bOff {
			return true
		}
	}
	return false
}

// tableCellFindBands 把落在这一格里的查找命中换成格内坐标的高亮，当前那处用强调色加描边。
func (s *Session) tableCellFindBands(blockIdx, cellBase, cellLen int) []appUi.RichBand {
	matches, first := s.findMatchesForBlock(blockIdx)
	var out []appUi.RichBand
	pal := theme.Ocean()
	for i, m := range matches {
		lo, hi := max(m.StartRune-cellBase, 0), min(m.EndRune-cellBase, cellLen)
		if hi <= lo {
			continue
		}
		band := appUi.RichBand{Start: lo, End: hi, Fill: pal.FindMatch, Radius: theme.RadiusXS, TintOver: true}
		if first+i == s.findCurrent {
			band.Fill = pal.FindActive
			band.Ring = pal.FindRing
		}
		out = append(out, band)
	}
	return out
}

func (s *Session) rangeHasFindMatch(idx, start, end int) bool {
	if !s.findOpen {
		return false
	}
	i := s.firstFindMatchEndingAfter(idx, start)
	return i < len(s.findMatches) && s.findMatches[i].BlockIdx == idx && s.findMatches[i].StartRune < end
}

// --- Code Block + Syntax Highlight + Preview ---

func (s *Session) renderCodeBlock(idx int, b *model.Block, isFocused, isHovered, readOnly bool, rowHoverSig *ui.Signal[bool]) {
	pal := theme.Ocean()
	dark := pal.Dark
	id := b.ID
	canon := codepreview.CanonicalLanguage(b.Language)
	if canon == "mindmap" {
		s.renderMindMapCodeBlock(idx, b, isFocused, isHovered, readOnly)
		return
	}
	previewable := codepreview.IsPreviewLanguage(canon)
	previewOnly := s.isPreviewOnlyCodeBlock(idx)
	glassShell := theme.GlassShellEnabled()

	cardRadius := theme.RadiusSM
	if glassShell {
		cardRadius = theme.RadiusMenuG
	}
	// Frontmatter has no language to switch, so it skips the 34px header band and
	// floats only a Copy button over its top-right corner on hover.
	frontmatter := isFrontmatterBlock(idx, b)
	padTop, padBottom := s.scale(34), s.scale(10)
	if frontmatter {
		padTop, padBottom = s.scale(12), s.scale(12)
	}
	// TODO(mygo 1.0): .Background(pal.CodeBlockBG) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Padding(padTop) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Gap(s.scale(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	card := ui.Column().Key("code-card").Style(style.Width(style.Fill), style.Radius(cardRadius), style.Background(pal.CodeBlockBG), style.Padding(padTop, s.scale(12), padBottom, s.scale(12)), style.Gap(s.scale(8)))
	_, _, fullCodeSel, codeBlockSelOk := s.blockSelectionSpanRange(idx)
	if (codeBlockSelOk && (s.hasMultiBlockSelection() || (previewOnly && fullCodeSel))) || (isFocused && previewOnly) {
		accent := pal.Accent
		tintFill := codeBlockSelOk && (s.hasMultiBlockSelection() || (previewOnly && fullCodeSel))
		selTint := pal.SelectionBG.Alpha(0.22)
		card.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if r.W > 1 && r.H > 1 {
				if tintFill {
					p.Fill(r, selTint, cardRadius)
				}
				p.Border(ui.Rect{X: r.X + 0.5, Y: r.Y + 0.5, W: r.W - 1, H: r.H - 1}, accent, 1, cardRadius)
			}
		})
	}

	card.Children(func() {
		// Top controls bar: left Source toggle (for Mermaid/LaTeX/CSV), right Copy + Lang pill
		hdrRight := s.scale(theme.Space8)
		buttonH, iconButtonRadius := theme.HeightMicro, float32(0)
		if glassShell {
			hdrRight = s.scale(theme.Space12)
			buttonH, iconButtonRadius = s.scale(theme.HeightMicro), theme.RadiusPill
		}
		// TODO(mygo 1.0): .Top(s.scale(theme.Space6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Left(s.scale(theme.Space12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Right(hdrRight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Right(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(s.scale(theme.HeightMicro)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Gap(s.scale(theme.Space8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		hdr := ui.Row().Key("code-hdr").Style(style.Position(style.Absolute), style.Top(s.scale(theme.Space6)), style.Left(s.scale(theme.Space12)), style.Right(hdrRight), style.Height(s.scale(theme.HeightMicro)), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(s.scale(theme.Space8)))
		hdr.Children(func() {
			left := ui.Row().Key("code-hdr-left").Style(style.Align(style.Center), style.Gap(theme.Space6))
			left.Children(func() {
				if previewable {
					srcOpen := b.ShowSource || strings.TrimSpace(b.Code) == ""
					modeIdx := 0
					if srcOpen {
						modeIdx = 1
					}
					segRad := theme.RadiusXS
					if glassShell {
						segRad = theme.RadiusPill
					}
					appUi.SegmentedControlWithOptions(fmt.Sprintf("cb-view-mode-%d", id), &modeIdx, []appUi.SegmentOption{
						{ID: fmt.Sprintf("cb-preview-toggle-%d", id), Label: theme.Tr("预览", "Preview")},
						{ID: fmt.Sprintf("cb-source-toggle-%d", id), Label: theme.Tr("源码", "Source")},
					}, appUi.SegmentedControlOptions{
						TrackHeight:   buttonH,
						TrackPadding:  theme.Space2,
						SegmentHeight: max(buttonH-2*theme.Space2, 0),
						SegmentRadius: segRad,
						ShellTrack:    true,
						OnChange: func(nextIdx int) {
							b.ShowSource = nextIdx == 1
							if b.ShowSource && !readOnly {
								endOff := len([]rune(b.Code))
								s.focusedBlock = idx
								s.selAnchor = Position{Block: idx, Offset: endOff}
								s.selHead = s.selAnchor
								s.multiSelFocusPending = false
								s.focusPending = true
								s.selSyncPending = true
							} else if !b.ShowSource && s.focusedBlock == idx && s.needsDetachedSelectionFocus() {
								s.multiSelFocusPending = true
								s.focusPending = false
							}
							appUi.Invalidate()
						},
					})
				}
			})

			right := ui.Row().Key("code-hdr-right").Style(style.Align(style.Center), style.Gap(theme.Space4))
			if glassShell {
				right.Style(style.MinWidth(0), style.Shrink(1))
			}
			right.Children(func() {
				showControlsBase := isFocused || s.codeLangMenuBlock == id || previewable
				ui.Show(func() bool {
					return showControlsBase || (rowHoverSig != nil && rowHoverSig.Get()) || isHovered
				}, func() {
					ui.Untrack(func() struct{} {
						copyGlyph := icons.Copy
						if s.codeCopiedBlock == id {
							copyGlyph = icons.Check
						}
						copyBtn := appUi.IconButton(copyGlyph, appUi.IconButtonOptions{
							ID:         fmt.Sprintf("code-copy-%d", id),
							Label:      theme.Tr("复制代码", "Copy code"),
							Size:       buttonH,
							IconSize:   theme.IconInline,
							Radius:     iconButtonRadius,
							CardBorder: glassShell,
						})
						copyBtn.OnClick(func() {
							appUi.CurrentServices().WriteClipboard(b.Code)
							s.codeCopiedBlock = id
							appUi.Invalidate()
						})
						if frontmatter {
							return struct{}{}
						}

						codeCols := pal.CodeBlock()
						pillFG := codeCols.PillFG
						pillHoverFG := codeCols.PillHoverFG
						pillBG := codeCols.PillBG
						pillHoverBG := codeCols.PillHoverBG
						langID := fmt.Sprintf("code-lang-%d", id)
						langBtn := ui.ButtonBase().Key(langID).Style(style.Height(buttonH), style.Padding(0, theme.Space8, 0, theme.Space8), style.Radius(theme.RadiusSM), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Label(languageDisplayLabel(b.Language))
						langActive := s.codeLangMenuBlock == id
						langBG := pillBG
						langFG := pillFG
						if langActive {
							langBG = pillHoverBG
							langFG = pillHoverFG
						}
						if glassShell {
							langBtn.Style(style.MinWidth(0), style.Shrink(1))
							appUi.GlassControlSurface(langBtn, false, false, langActive)
							langFG = pal.TextSecondary
							if langActive {
								langFG = pal.Text
							}
						} else {
							appUi.AnimateSurfaceColors(langBtn, langBG, pal.MenuSeparator, true)
							if !langActive {
								langBtn.Style(style.Hover(style.Background(pillHoverBG)), style.Pressed(style.Background(pillHoverBG)))
							}
						}
						appUi.TactileCard(langBtn, false, false, langActive, false)
						langBtn.Children(func() {
							label := ui.Text(languageDisplayLabel(b.Language)).Style(style.FontSize(theme.FontMeta), style.LineHeight(1.5), style.FontWeight(style.Weight(
								theme.WeightRegular)), style.TextColor(langFG), style.SingleLine(true))
							if glassShell {
								label.Style(style.MinWidth(0), style.Shrink(1), style.Ellipsis("…"))
							}
						})
						s.recordOverlayBtn(langID, langBtn)
						if !readOnly {
							langBtn.OnClick(func() {
								if s.codeLangMenuBlock == id {
									s.codeLangMenuBlock = 0
								} else {
									s.codeLangMenuBlock = id
								}
								appUi.Invalidate()
							})
						}
						return struct{}{}
					})
				})
			})
		})

		// Preview rendering for Mermaid / LaTeX / CSV
		if previewable {
			s.renderCodePreview(id, canon, b.Code)
		}

		// Source code editor or syntax-highlighted view
		if !previewable || b.ShowSource || strings.TrimSpace(b.Code) == "" {
			cdFont := resolvedCodeFont()
			codeFG := pal.CodeBlock().TextFG
			codeFontSz := s.codeFontSize()
			codeMinLineH := s.scale(21)
			codeSelMinH := s.scale(19)
			codePlaceholder := theme.Tr("// 输入代码…", "// Write code…")
			inOriginDrag := s.isMouseDragging() && s.mouseOriginBlock == idx
			if isFocused && !readOnly && !s.needsDetachedSelectionFocus() && (!s.hasMultiBlockSelection() || inOriginDrag) {
				draft := b.Code
				draftSig := s.codeDraftSignal(id, draft)
				handle := *s.blockHandle(id)
				svc := appUi.CurrentServices()
				maxLines := max(500, strings.Count(draft, "\n")+10)
				ta := ui.TextAreaBase(draftSig).Lines(1, maxLines).Placeholder(codePlaceholder)
				ta.Key("code-input").Style(style.Width(style.Fill), style.Padding(0), style.BorderWidth(0), style.Background(style.Transparent), style.Font(cdFont), style.FontSize(codeFontSz), style.LineHeight(1.5), style.MinHeight(codeMinLineH), style.TextColor(codeFG), style.PlaceholderColor(pal.Placeholder), style.SelectionColor(pal.EditorSelectionBG()), style.CaretColor(pal.Accent), style.CaretWidth(2)).Ref(&handle)
				appUi.AutoHideScrollbars(ta.Element)
				appUi.InputEditMenu(ta.Element)
				ta.OnPaste(func(pasted string) bool {
					if len(pasted) > media.MaxPasteBytes {
						return true
					}
					if pasted == "" {
						return s.PasteFromClipboard(svc, "", true)
					}
					return false
				})
				s.recordBlockTextLayoutBounds(id, ta.Element)
				ta.DrawOver(func(_ *ui.Painter, r ui.Rect) {
					s.recordBlockTextWinRect(id, r)
				})
				taDragging := s.updateFocusedInputDrag(s.frameRoot, ta, idx)
				s.recordCodeTextEl(id, ta.Element)
				multiSel := s.hasMultiBlockSelection()
				if selA, selB := ta.TextSelection(); multiSel || selA != selB {
					ta.Style(style.CaretColor(style.Transparent))
				}
				// Paint the selection ourselves, reading the range at paint time:
				// a drag that leaves the block only repaints, so build-time ranges go stale.
				if multiSel || !ta.Composing() {
					ta.Style(style.SelectionColor(style.Transparent))
					selFill := pal.EditorSelectionBG()
					blockID := id
					ta.Draw(func(p *ui.Painter, r ui.Rect) {
						if r.W <= 0 {
							return
						}
						var lo, hi int
						if s.hasMultiBlockSelection() {
							l, h, _, ok := s.blockSelectionSpanRange(idx)
							if !ok {
								return
							}
							lo, hi = l, h
						} else {
							a, b := ta.TextSelection()
							lo, hi = min(a, b), max(a, b)
						}
						if hi <= lo {
							return
						}
						codeText := draftSig.Peek()
						codeLay := s.cachedShapeBlock(blockID, codeText, nil, idx, cdFont, codeFontSz, theme.WeightRegular, 1.5, r.W, false)
						if codeLay == nil {
							return
						}
						u0 := utf8RuneToUTF16(codeText, lo)
						u1 := utf8RuneToUTF16(codeText, hi)
						for _, sr := range codeLay.SelectionRects(ui.TextInputRange{Start: u0, End: u1}) {
							h := max(sr.H-1, codeSelMinH)
							p.Fill(ui.Rect{
								X: r.X + sr.X - 2,
								Y: r.Y + sr.Y + (sr.H-h)*0.5,
								W: sr.W + 4,
								H: h,
							}, selFill, 4)
						}
					})
				}
				_, ranges := s.cachedCodeSyntaxFor(id, draft, canon, dark)
				if len(ranges) > 0 {
					ta.TextRanges(ranges)
				}
				isFullCodeBlockSelected := func(textLen int) bool {
					if textLen <= 0 {
						return true
					}
					a, bSel := s.orderedSelection()
					return a.Block == idx && bSel.Block == idx && a.Offset == 0 && bSel.Offset >= textLen
				}
				codeComposing := ta.Composing()
				if codeComposing {
					s.frameCodeComposing = true
				}
				liveCodeComposing := codeComposing
				ta.ObserveInput(func(ev ui.InputEvent) {
					switch ev.Kind {
					case ui.InputCompose:
						liveCodeComposing = ev.Text != ""
						if liveCodeComposing {
							s.frameCodeComposing = true
						}
					case ui.InputText:
						liveCodeComposing = false
					case ui.InputCommand:
						liveCodeComposing = false
						switch ev.Text {
						case "selectAll":
							if s.hasMultipleVisibleBlocks() && isFullCodeBlockSelected(len([]rune(s.doc.Blocks[idx].Code))) {
								s.SelectAllBlocks()
							}
						case "undo", "redo":
							s.codeUndoCmd = ev.Text
						}
					}
				})
				prevCode := b.Code
				ta.OnTextKey(appUi.WithHostChords(func(k ui.TextKey) bool {
					if !(liveCodeComposing || (codeComposing && k.Text() == prevCode)) && s.outlinePanelCapturesNav() && isOutlineNavKey(k.Key, k.Mods) && s.handleOutlinePanelKey(k.Key, k.Mods) {
						return true
					}
					if k.Key == ui.KeyTab && (k.Mods == 0 || k.Mods == ui.Shift) {
						if !s.readOnly {
							cur := k.Text()
							selA := len([]rune(cur))
							selB := selA
							if s.selAnchor.Block == idx && s.selHead.Block == idx {
								selA, selB = s.selAnchor.Offset, s.selHead.Offset
							}
							nextText, nextA, nextB := applyCodeBlockTab(cur, selA, selB, k.Mods == ui.Shift)
							if nextText != cur {
								k.SetText(nextText)
								s.applyBlockTextEdit(idx, nextText, nextB)
								s.selAnchor = Position{Block: idx, Offset: nextA}
								s.selHead = Position{Block: idx, Offset: nextB}
								s.selSyncPending = true
							}
						}
						return true
					}
					if s.navigateFromCodeKey(idx, k.Key, k.Mods, k.Text()) {
						return true
					}
					if k.Mods == ui.Cmd && k.Key == ui.KeyA {
						if s.hasMultipleVisibleBlocks() && isFullCodeBlockSelected(len([]rune(k.Text()))) {
							s.SelectAllBlocks()
							return true
						}
					}
					if k.Mods == ui.Cmd && k.Key == ui.KeyZ {
						s.Undo()
						return true
					}
					if (k.Mods == ui.Cmd|ui.Shift && k.Key == ui.KeyZ) || (k.Mods == ui.Cmd && k.Key == ui.KeyY) {
						s.Redo()
						return true
					}
					if k.Mods == 0 && (k.Key == ui.KeyBackspace || k.Key == ui.KeyDelete) {
						if s.hasMultiBlockSelection() {
							return s.DeleteSelection()
						}
						if k.Key == ui.KeyBackspace {
							if s.tryUndoCodeAutoConvertBackspace(idx, k.Text()) {
								return true
							}
							if k.Text() == "" {
								return s.handleBackspaceOnBlock(idx, "", 0)
							}
						}
					}
					return false
				}))
				ta.OnChange(func() {
					_, selEnd := ta.TextSelection()
					s.applyBlockTextEdit(idx, draftSig.Peek(), selEnd)
					appUi.Invalidate()
				})
				s.applyPendingFocus(ta.Element)
				if s.selSyncPending && s.selAnchor.Block == idx && s.selHead.Block == idx {
					ta.SetTextSelection(s.selAnchor.Offset, s.selHead.Offset)
					s.selSyncPending = false
				}
				if cmd := s.codeUndoCmd; cmd != "" {
					s.codeUndoCmd = ""
					if cmd == "undo" {
						s.Undo()
					} else {
						s.Redo()
					}
					s.scheduleRebuild()
				} else if !s.selSyncPending && !taDragging && ta.Focused() && s.selAnchor.Block == s.selHead.Block {
					selStart, selEnd := ta.TextSelection()
					s.selAnchor = Position{Block: idx, Offset: selStart}
					s.selHead = Position{Block: idx, Offset: selEnd}
				}
				if ta.Focused() {
					s.frameTabChildFocused = true
				}
				s.setBlockHandle(id, handle)
			} else {
				spans, _ := s.cachedCodeSyntaxFor(id, b.Code, canon, dark)
				var rt ui.Element
				if len(spans) == 0 {
					rt = ui.Text(codePlaceholder).Key("code-empty").PreserveSpaces().Style(style.SingleLine(true), style.Font(cdFont), style.FontSize(codeFontSz), style.LineHeight(1.5), style.MinHeight(codeMinLineH), style.TextColor(pal.Placeholder), style.Width(style.Fill))
					{
						selFill := pal.EditorSelectionBG()
						rt.Draw(func(p *ui.Painter, r ui.Rect) {
							if r.W <= 0 || r.H <= 0 || !s.hasMultiBlockSelection() {
								return
							}
							if _, _, _, selOk := s.blockSelectionSpanRange(idx); !selOk {
								return
							}
							h := max(r.H-1, codeSelMinH)
							p.Fill(ui.Rect{X: r.X - 2, Y: r.Y + (r.H-h)*0.5, W: r.W + 4, H: h}, selFill, theme.RadiusXS)
						})
					}
				} else {
					rt = ui.Spans(spans).Key("code-rt").PreserveSpaces().Style(style.Font(cdFont), style.FontSize(codeFontSz), style.LineHeight(1.5), style.MinHeight(codeMinLineH), style.TextColor(codeFG), style.Width(style.Fill))
					{
						selFill := pal.EditorSelectionBG()
						blockID := id
						codeText := b.Code
						rt.Draw(func(p *ui.Painter, r ui.Rect) {
							if r.W <= 0 {
								return
							}
							lo, hi, _, selOk := s.blockSelectionSpanRange(idx)
							if !selOk || hi <= lo {
								return
							}
							codeLay := s.cachedShapeBlock(blockID, codeText, nil, idx, cdFont, codeFontSz, theme.WeightRegular, 1.5, r.W, false)
							if codeLay == nil {
								return
							}
							u0 := utf8RuneToUTF16(codeText, lo)
							u1 := utf8RuneToUTF16(codeText, hi)
							for _, sr := range codeLay.SelectionRects(ui.TextInputRange{Start: u0, End: u1}) {
								h := max(sr.H-1, codeSelMinH)
								p.Fill(ui.Rect{
									X: r.X + sr.X - 2,
									Y: r.Y + sr.Y + (sr.H-h)*0.5,
									W: sr.W + 4,
									H: h,
								}, selFill, theme.RadiusXS)
							}
						})
					}
				}
				rt.Style(style.Cursor(style.CursorText))
				s.recordCodeTextEl(id, rt)
				s.recordBlockTextLayoutBounds(id, rt)
				rt.DrawOver(func(_ *ui.Painter, r ui.Rect) {
					s.recordBlockTextWinRect(id, r)
				})
			}
		}
	})
}

func (s *Session) cachedCodeSyntaxFor(id model.BlockID, code, canon string, dark bool) ([]ui.Span, []ui.TextRange) {
	if s.codeSyntaxCache == nil {
		s.codeSyntaxCache = make(map[model.BlockID]cachedCodeSyntax)
	}
	// Resolve colors once and key the cache on them, so a skin swap or recolor
	// between reads can never pin stale highlight colors.
	synPal := syntaxPalette(dark)
	colors := syntaxColorKey{syn: synPal.Syntax(), add: synPal.DiffAddFG, del: synPal.DiffDelFG}
	langGen := plugins.LanguageGeneration()
	if entry, ok := s.codeSyntaxCache[id]; ok && entry.code == code && entry.canon == canon && entry.dark == dark && entry.colors == colors && entry.langGen == langGen {
		return entry.spans, entry.ranges
	}
	var spans []ui.Span
	var ranges []ui.TextRange
	if code != "" {
		toks := tokenizeCode(code, canon)
		if len(toks) == 0 {
			spans = []ui.Span{{Text: code}}
		} else {
			ranges = make([]ui.TextRange, len(toks))
			r := []rune(code)
			spans = make([]ui.Span, 0, len(toks)*2+1)
			cursor := 0
			for i, tk := range toks {
				col := colors.color(tk.Kind)
				ranges[i] = ui.TextRange{Start: tk.Start, End: tk.End, Color: col}
				if tk.Start > cursor {
					spans = append(spans, ui.Span{Text: string(r[cursor:tk.Start])})
				}
				spans = append(spans, ui.Span{Text: string(r[tk.Start:tk.End]), Style: style.TextColor(col)})
				cursor = tk.End
			}
			if cursor < len(r) {
				spans = append(spans, ui.Span{Text: string(r[cursor:])})
			}
		}
	}
	s.codeSyntaxCache[id] = cachedCodeSyntax{
		code:    code,
		canon:   canon,
		dark:    dark,
		colors:  colors,
		langGen: langGen,
		spans:   spans,
		ranges:  ranges,
	}
	return spans, ranges
}

const maxPreviewCSVDataRows = 100

func (s *Session) cachedCodePreviewFor(id model.BlockID, canon, src string) cachedCodePreview {
	if s.codePreviewCache == nil {
		s.codePreviewCache = make(map[model.BlockID]cachedCodePreview)
	}
	if entry, ok := s.codePreviewCache[id]; ok && entry.code == src && entry.canon == canon {
		return entry
	}
	entry := cachedCodePreview{code: src, canon: canon}
	switch canon {
	case "csv":
		entry.csvRows, entry.csvTruncated = codepreview.ParseCSVLimited(src, maxPreviewCSVDataRows+1)
	case "latex":
		entry.mathText, entry.mathErr = codepreview.FormatMath(src)
	case "mermaid":
		entry.mmdNodes, entry.mmdLabels, entry.mmdEdges, entry.mmdErr = codepreview.ParseMermaid(src)
	}
	s.codePreviewCache[id] = entry
	return entry
}

func (s *Session) renderCodePreview(id model.BlockID, canon, src string) {
	const (
		maxPreviewMermaidEdges = 120
	)
	pal := theme.Ocean()
	f14 := s.scale(14)
	prev := s.cachedCodePreviewFor(id, canon, src)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if canon == "csv" && len(prev.csvRows) > 0 {
		rows := prev.csvRows
		truncated := prev.csvTruncated
		if len(rows) > maxPreviewCSVDataRows+1 {
			rows = rows[:maxPreviewCSVDataRows+1]
			truncated = true
		}
		maxCols := 0
		for _, row := range rows {
			maxCols = max(maxCols, len(row))
		}
		renderCSVTable := func() {
			drawGrid := func(minW float32) {
				grid := appUi.TableGrid(pal.Table().Border).Key("code-preview")
				if minW > 0 {
					grid.Style(style.MinWidth(minW))
				} else {
					grid.Style(style.Width(style.Fill))
				}
				renderPlainTableRows(grid, rows, f14, s.zoom(), func(cell string) string { return cell })
			}
			if maxCols > 6 {
				minW := float32(maxCols) * 80 * s.zoom()
				appUi.ScrollHorizontal().Key("code-preview-csv-scroll").Style(style.Width(style.Fill)).Children(func() {
					drawGrid(minW)
				})
				return
			}
			drawGrid(0)
		}
		if truncated {
			ui.Column().Key("code-preview-csv-wrap").Style(style.Width(style.Fill), style.Gap(theme.Space6)).Children(func() {
				renderCSVTable()
				ui.Textf(theme.Tr("已省略其余行（仅展示前 %d 行）", "Remaining rows omitted (showing first %d rows)"), maxPreviewCSVDataRows).
					Style(style.FontSize(theme.FontSmall), style.TextColor(pal.TextSecondary))
			})
			return
		}
		renderCSVTable()
		return
	}

	box := ui.Column().Key("code-preview").Style(style.Width(style.Fill), style.Padding(s.scale(12), s.scale(14)), style.Gap(s.scale(8)))
	if theme.GlassShellEnabled() {
		appUi.GroupCardSurface(box).Style(style.Radius(theme.RadiusMD))
	} else {
		box.Style(style.Radius(theme.RadiusSM), style.Background(pal.Paper), style.BorderWidth(1), style.BorderColor(pal.Hairline))
	}
	box.Children(func() {
		switch canon {
		case "csv":
			// TODO(mygo 1.0): .FontSize(f14) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(theme.Tr("CSV 内容为空", "Empty CSV")).Style(style.FontSize(f14), style.TextColor(pal.TextSecondary))
		case "latex":
			formatted, errMsg := prev.mathText, prev.mathErr
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if formatted != "" {
				// TODO(mygo 1.0): .Padding(s.scale(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Key("math-paper").Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Padding(s.scale(8), s.scale(12))).Children(func() {
					// TODO(mygo 1.0): .FontSize(s.scale(18)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(formatted).Style(style.FontSize(s.scale(18)), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Text))
				})
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if errMsg != "" {
				// TODO(mygo 1.0): .FontSize(f14) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(pal.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(errMsg).Style(style.FontSize(f14), style.TextColor(pal.Danger))
			}
		case "mermaid":
			nodes, labels, edges, errMsg := prev.mmdNodes, prev.mmdLabels, prev.mmdEdges, prev.mmdErr
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if errMsg != "" {
				// TODO(mygo 1.0): .FontSize(f14) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(pal.Danger) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(errMsg).Style(style.FontSize(f14), style.TextColor(pal.Danger))
				return
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(edges) > 0 {
				renderEdges := edges
				omitted := 0
				if len(renderEdges) > maxPreviewMermaidEdges {
					omitted = len(renderEdges) - maxPreviewMermaidEdges
					renderEdges = renderEdges[:maxPreviewMermaidEdges]
				}
				for eIdx, e := range renderEdges {
					// TODO(mygo 1.0): .Gap(s.scale(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					row := ui.Row().Key(tableRowUIKey{row: eIdx}).Style(style.Align(style.Center), style.Gap(s.scale(8)), style.Wrap(true))
					row.Children(func() {
						mermaidNodeBox(labels[e.From], f14)
						arrow := "→"
						if e.Label != "" {
							arrow = fmt.Sprintf("— %s →", e.Label)
						}
						// TODO(mygo 1.0): .FontSize(f14) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(pal.Accent) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(arrow).Style(style.FontSize(f14), style.TextColor(pal.Accent), style.FontWeight(style.Weight(theme.WeightTitle)))
						mermaidNodeBox(labels[e.To], f14)
					})
				}
				if omitted > 0 {
					// TODO(mygo 1.0): .TextColor(pal.TextSecondary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf(theme.Tr("已省略其余 %d 条连接", "%d more connections omitted"), omitted).
						Style(style.FontSize(theme.FontSmall), style.TextColor(pal.TextSecondary))
				}
			} else {
				// TODO(mygo 1.0): .Gap(s.scale(8)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				row := ui.Row().Key("mmd-nodes").Style(style.Gap(s.scale(8)), style.Wrap(true))
				row.Children(func() {
					for _, n := range nodes {
						mermaidNodeBox(labels[n], f14)
					}
				})
			}
		}
	})
}

func mermaidNodeBox(label string, fontSize float32) {
	pal := theme.Ocean()
	// TODO(mygo 1.0): .Background(pal.Selected) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(style.Padding(6, 12), style.Radius(theme.RadiusSM), style.Background(pal.Selected), style.BorderWidth(1), style.BorderColor(style.Transparent)).Children(func() {
		// TODO(mygo 1.0): .TextColor(pal.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(fontSize), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Text))
	})
}

// syntaxColorKey is the resolved highlight color set; it doubles as a cache key.
type syntaxColorKey struct {
	syn      theme.SyntaxColors
	add, del style.Color
}

func (k syntaxColorKey) color(kind syntaxTokenKind) style.Color {
	syn := k.syn
	switch kind {
	case tokKeyword:
		return syn.Keyword
	case tokString:
		return syn.String
	case tokComment:
		return syn.Comment
	case tokNumber:
		return syn.Number
	case tokType:
		return syn.Type
	case tokFunc:
		return syn.Func
	case tokInserted:
		return k.add
	case tokDeleted:
		return k.del
	default:
		return syn.Default
	}
}

// syntaxPalette returns the current palette, falling back to the stock palette
// when the requested darkness differs from the active surface.
func syntaxPalette(dark bool) theme.Palette {
	pal := theme.Ocean()
	if dark != pal.Dark {
		if dark {
			pal = theme.OceanDark
		} else {
			pal = theme.OceanLight
		}
	}
	return pal
}

func syntaxTokenColor(kind syntaxTokenKind, dark bool) style.Color {
	pal := syntaxPalette(dark)
	syn := pal.Syntax()
	switch kind {
	case tokKeyword:
		return syn.Keyword
	case tokString:
		return syn.String
	case tokComment:
		return syn.Comment
	case tokNumber:
		return syn.Number
	case tokType:
		return syn.Type
	case tokFunc:
		return syn.Func
	case tokInserted:
		return pal.DiffAddFG
	case tokDeleted:
		return pal.DiffDelFG
	default:
		return syn.Default
	}
}

func codeSyntaxRanges(src, lang string) []ui.TextRange {
	toks := tokenizeCode(src, lang)
	if len(toks) == 0 {
		return nil
	}
	dark := theme.Ocean().Dark
	out := make([]ui.TextRange, len(toks))
	for i, tk := range toks {
		out[i] = ui.TextRange{Start: tk.Start, End: tk.End, Color: syntaxTokenColor(tk.Kind, dark)}
	}
	return out
}

func codeSyntaxSpans(src, lang string) []ui.Span {
	if src == "" {
		return nil
	}
	toks := tokenizeCode(src, lang)
	if len(toks) == 0 {
		return []ui.Span{{Text: src}}
	}
	dark := theme.Ocean().Dark
	r := []rune(src)
	var spans []ui.Span
	cursor := 0
	for _, tk := range toks {
		if tk.Start > cursor {
			spans = append(spans, ui.Span{Text: string(r[cursor:tk.Start])})
		}
		spans = append(spans, ui.Span{Text: string(r[tk.Start:tk.End]), Style: style.TextColor(syntaxTokenColor(tk.Kind, dark))})
		cursor = tk.End
	}
	if cursor < len(r) {
		spans = append(spans, ui.Span{Text: string(r[cursor:])})
	}
	return spans
}

// --- Table Block ---

const (
	tableCellFontSize   float32 = 14
	tableCellLineHeight float32 = 21
	tableMinRowHeight   float32 = 34.8
	tableMinColWidth    float32 = 80
	tableMaxColWidth    float32 = 381.5
)

func (s *Session) renderTableBlock(idx int, b *model.Block, isFocused, isHovered, readOnly bool, rowHoverSig *ui.Signal[bool]) {
	pal := theme.Ocean()
	id := b.ID
	if b.Table == nil || len(b.Table.Rows) == 0 || len(b.Table.Rows[0]) == 0 {
		return
	}
	tbl := b.Table
	cols := len(tbl.Rows[0])
	tblCols := pal.Table()
	borderCol := tblCols.Border
	headerBG := tblCols.HeaderBG

	_, _, tMinRowH, tMinColW, _, _, _ := s.tableMetrics()
	// TODO(mygo 1.0): .Gap(s.scale(4)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Gap(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	wrap := ui.Column().Key("table-wrap").Style(style.Width(style.Fill), style.Gap(s.scale(4)))
	showChromeBase := !readOnly && (isFocused || s.tableMenuBlock == id || s.isTableExtendingBlock(id) || s.tableResizeBlock == id || s.tableDragBlock == id)
	showChromeFn := func() bool {
		if readOnly {
			return false
		}
		if showChromeBase {
			return true
		}
		hovered := isHovered
		if rowHoverSig != nil {
			hovered = rowHoverSig.Get()
		}
		return hovered && !s.handlesSuppressedByPointer()
	}
	wrap.Children(func() {
		gridRow := ui.Row().Key("table-grid-row").Style(style.Width(style.Fill), style.Align(style.Stretch))
		gridRow.Children(func() {
			indentPx := float32(min(max(b.Indent, 0), 12)) * s.indentStep()
			availGrid := max(s.standardWidth()-indentPx, s.scale(240))
			if s.viewportWidth > 0 {
				availGrid = min(availGrid, max(s.viewportWidth-s.leftContentGutter()-s.rightContentInset()-indentPx, 0))
			}
			colWidths, needHScroll := s.resolveTableColWidths(id, tbl, availGrid)
			var totalHScrollW float32
			for _, cw := range colWidths {
				totalHScrollW += cw
			}
			totalHScrollW += float32(cols+1) * appUi.TableGridRuleWidth

			buildGrid := func() {
				grid := appUi.TableGrid(borderCol).Key("table-grid")
				if needHScroll {
					grid.Style(style.Width(max(totalHScrollW, float32(cols)*tMinColW)), style.Shrink(0))
				} else {
					grid.Style(style.Width(style.Fill))
				}
				gridC := ui.Current()
				tableHSig := s.tableGeomHeightSignal(id)
				grid.DrawOver(func(p *ui.Painter, gr ui.Rect) {
					docY := gr.Y - s.scrollRect.Y + s.bodyScrollState().Y()
					prev, ok := s.tableGridGeoms[id]
					if !ok || math.Abs(float64(prev.docY-docY)) > 0.5 || math.Abs(float64(prev.h-gr.H)) > 0.5 {
						if s.tableGridGeoms == nil {
							s.tableGridGeoms = make(map[model.BlockID]tableGridGeom)
						}
						wasZero := !ok || prev.h <= 0
						s.tableGridGeoms[id] = tableGridGeom{docY: docY, h: gr.H, rowH: prev.rowH}
						showChromeNow := showChromeBase || (!readOnly && ((rowHoverSig != nil && rowHoverSig.Peek()) || isHovered) && !s.handlesSuppressedByPointer())
						if (wasZero || appUi.FloatMoved(prev.h, gr.H, 0.5)) && showChromeNow {
							appUi.PostSignalSet(gridC, tableHSig, gr.H)
						}
					}
					s.paintTableSelectionFrames(p, gr, id, tbl, colWidths, pal, tblCols)
					s.paintTableLiveDragPreview(p, gr, id, tbl, colWidths, pal)
				})
				cellOffsets := buildTableCellOffsets(tbl)
				grid.Children(func() {
					numRows := len(tbl.Rows)
					geom, hasGeom := s.tableGridGeoms[id]
					virtualize := !s.embedded && numRows > 40 && hasGeom && geom.h > 0 && s.scrollRect.H > 0

					rowHeightAt := func(r int) float32 {
						if r < len(geom.rowH) && geom.rowH[r] > 0 {
							return geom.rowH[r]
						}
						return tMinRowH
					}

					var mountRow []bool
					if virtualize {
						mountRow = make([]bool, numRows)
						relTop := s.bodyScrollState().Y() - geom.docY
						relBot := s.bodyScrollState().Y() + s.scrollRect.H - geom.docY
						visStart := numRows
						visEnd := -1
						var y float32
						for r := 0; r < numRows; r++ {
							rh := rowHeightAt(r)
							if y+rh >= relTop && visStart == numRows {
								visStart = r
							}
							if y <= relBot {
								visEnd = r
							}
							y += rh + appUi.TableGridRuleWidth
						}
						if visStart >= numRows {
							visStart = numRows - 1
						}
						if visEnd < 0 {
							visEnd = 0
						}
						const tableRowOverscan = 8
						visStart = max(0, visStart-tableRowOverscan)
						visEnd = min(numRows-1, visEnd+tableRowOverscan)

						mountRow[0] = true
						for r := visStart; r <= visEnd; r++ {
							mountRow[r] = true
						}
						if s.tableActiveBlock == id && s.tableActiveRow >= 0 && s.tableActiveRow < numRows {
							mountRow[s.tableActiveRow] = true
						}
						if s.jump.block == id && s.jump.row >= 0 && s.jump.row < numRows {
							mountRow[s.jump.row] = true
						}
						if selLo, selHi, _, hasBlockSel := s.blockSelectionSpanRange(idx); hasBlockSel && len(cellOffsets) == numRows {
							rowForOffset := func(off int) int {
								found := 0
								for r := 0; r < numRows; r++ {
									if len(cellOffsets[r]) > 0 && cellOffsets[r][0] <= off {
										found = r
									} else if len(cellOffsets[r]) > 0 {
										break
									}
								}
								return found
							}
							mountRow[rowForOffset(selLo)] = true
							mountRow[rowForOffset(selHi)] = true
						}
					}

					renderRow := func(rIdx int) {
						row := tbl.Rows[rIdx]
						rowEl := appUi.TableGridRow().Key(tableRowUIKey{row: rIdx}).Style(style.MinHeight(tMinRowH))
						if numRows > 40 {
							rowIdx := rIdx
							rowEl.DrawOver(func(_ *ui.Painter, rr ui.Rect) {
								if rr.H <= 0 {
									return
								}
								if s.tableGridGeoms == nil {
									s.tableGridGeoms = make(map[model.BlockID]tableGridGeom)
								}
								g := s.tableGridGeoms[id]
								if len(g.rowH) < numRows {
									grown := make([]float32, numRows)
									copy(grown, g.rowH)
									g.rowH = grown
								}
								if math.Abs(float64(g.rowH[rowIdx]-rr.H)) > 0.5 {
									g.rowH[rowIdx] = rr.H
									s.tableGridGeoms[id] = g
								}
							})
						}
						rowEl.Children(func() {
							for cIdx, colW := range colWidths {
								if cIdx < len(row) {
									cellBase := 0
									if rIdx < len(cellOffsets) && cIdx < len(cellOffsets[rIdx]) {
										cellBase = cellOffsets[rIdx][cIdx]
									}
									s.renderTableCell(idx, id, tbl, rIdx, cIdx, cellBase, colW, headerBG, needHScroll, readOnly, gridRow, grid)
								} else {
									tableGridCell(rIdx, cIdx, colW, needHScroll).Style(style.Background(pal.Paper))
								}
							}
						})
					}

					if !virtualize {
						for rIdx := range tbl.Rows {
							renderRow(rIdx)
						}
						return
					}
					for rIdx := 0; rIdx < numRows; {
						if mountRow[rIdx] {
							renderRow(rIdx)
							rIdx++
							continue
						}
						skipStart := rIdx
						var skippedH float32
						skippedCount := 0
						for rIdx < numRows && !mountRow[rIdx] {
							skippedH += rowHeightAt(rIdx)
							skippedCount++
							rIdx++
						}
						if skippedCount > 1 {
							skippedH += float32(skippedCount-1) * appUi.TableGridRuleWidth
						}
						if skippedH > 0 {
							ui.Box().Key(tableRowSkipUIKey{start: skipStart}).Style(style.Width(style.Fill), style.Height(skippedH), style.Background(pal.Paper))
						}
					}
				})
			}
			if needHScroll {
				hs := appUi.ScrollHorizontal(s.tableHScroll(id)).Key("table-hscroll").Style(style.Grow(1), style.Shrink(1), style.MinWidth(0))
				hs.Children(func() {
					buildGrid()
				})
			} else {
				buildGrid()
			}

			ui.Show(showChromeFn, func() {
				ui.Untrack(func() struct{} {
					s.renderTableBorderChrome(idx, id, tbl, colWidths, availGrid, needHScroll, isFocused)
					return struct{}{}
				})
			})

			// Right add column bar sits in the right gutter so table width aligns 1:1 with other blocks.
			ui.Show(showChromeFn, func() {
				ui.Untrack(func() struct{} {
					colSlot := ui.Box().Key("table-add-col-slot").Style(style.Position(style.Absolute))
					slotInset := float32(0)
					if s.minimal {
						slotInset = s.scale(2)
						colSlot.Style(style.Top(slotInset), style.Bottom(slotInset), style.Right(s.scale(2)), style.Width(s.scale(20)))
					} else {
						colSlot.Style(style.Top(0), style.Bottom(0), style.Right(-s.scale(26)), style.Width(s.scale(22)))
					}
					colSlot.Children(func() {
						iconSz := s.scale(theme.IconAction)
						iconTop, stickyOK := s.tableAddColIconTop(id, slotInset, iconSz)
						isColDrag := s.isTableExtendingAxis(id, tableExtendCol)
						colCursor := style.CursorPointer
						if isColDrag {
							colCursor = style.CursorResizeColumn
						}
						addCol := ui.ButtonBase().Key("table-add-col").Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(theme.RadiusXS), style.Cursor(colCursor), style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Hover))).
							Label(theme.Tr("添加列", "Add column"))
						if !stickyOK {
							addCol.Style(style.Align(style.Center), style.Justify(style.Center))
						}
						addColBG := pal.CodeBlockBG
						if isColDrag {
							addColBG = pal.Hover
						}
						appUi.AnimateSurfaceColors(addCol, addColBG, style.Transparent, false)
						appUi.TactileCard(addCol, false, false, false, isColDrag)
						addCol.Children(func() {
							if stickyOK {
								ui.Box().Key("table-add-col-icon").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(iconTop), style.Height(iconSz), style.Align(style.Center), style.Justify(style.Center)).IgnoreInput(true).Children(func() {
									icons.DrawAnimated(icons.Plus, iconSz, pal.HoverIconColors(isColDrag), isColDrag)
								})
							} else {
								icons.DrawAnimated(icons.Plus, iconSz, pal.HoverIconColors(isColDrag), isColDrag)
							}
						})
						s.handleTableExtendGesture(addCol, idx, id, tableExtendCol, colWidths)
					})
					return struct{}{}
				})
			})
		})

		// Bottom add row bar (reserve 20px height + 4px gap = 24px EXTEND_ROOM so blocks below never jump)
		rowSlot := ui.Box().Key("table-add-row-slot").Style(style.Width(style.Fill), style.Height(s.scale(20)))
		rowSlot.Children(func() {
			ui.Show(showChromeFn, func() {
				ui.Untrack(func() struct{} {
					isRowDrag := s.isTableExtendingAxis(id, tableExtendRow)
					rowCursor := style.CursorPointer
					if isRowDrag {
						rowCursor = style.CursorResizeRow
					}
					addRow := ui.ButtonBase().Key("table-add-row").Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusXS), style.Cursor(rowCursor), style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Hover))).
						Label(theme.Tr("添加行", "Add row"))
					addRowBG := pal.CodeBlockBG
					if isRowDrag {
						addRowBG = pal.Hover
					}
					appUi.AnimateSurfaceColors(addRow, addRowBG, style.Transparent, false)
					appUi.TactileCard(addRow, false, false, false, isRowDrag)
					addRow.Children(func() {
						icons.DrawAnimated(icons.Plus, s.scale(theme.IconAction), pal.HoverIconColors(isRowDrag), isRowDrag)
					})
					s.handleTableExtendGesture(addRow, idx, id, tableExtendRow, nil)
					return struct{}{}
				})
			})
		})
	})
}

func (s *Session) renderTableCell(blockIdx int, blockID model.BlockID, tbl *model.TableData, rIdx, cIdx, cellBase int, colW float32, headerBG style.Color, needHScroll, readOnly bool, gridRowElem, gridElem ui.Element) {
	c := ui.Current()
	pal := theme.Ocean()
	tFontSz, tLineH, _, _, _, tPadY, tPadX := s.tableMetrics()
	cell := &tbl.Rows[rIdx][cIdx]
	inOriginDrag := s.isMouseDragging() && s.mouseOriginBlock == blockIdx
	isCellFocused := !readOnly && s.focusedBlock == blockIdx &&
		s.tableActiveBlock == blockID && s.tableActiveRow == rIdx && s.tableActiveCol == cIdx &&
		!s.needsDetachedSelectionFocus() && (!s.hasMultiBlockSelection() || inOriginDrag)

	cellLen := len([]rune(cell.PlainText()))
	selLo, selHi, _, hasBlockSel := s.blockSelectionSpanRange(blockIdx)
	cellSelected := hasBlockSel && (s.hasMultiBlockSelection() || !(selLo >= cellBase && selHi <= cellBase+cellLen)) &&
		((cellLen == 0 && selLo <= cellBase && selHi >= cellBase) || (selHi > cellBase && selLo < cellBase+cellLen))

	jumpTarget := s.jump.block == blockID && s.jump.row == rIdx && s.jump.col == cIdx
	// TODO(mygo 1.0): .Padding(tPadY) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := tableGridCell(rIdx, cIdx, colW, needHScroll).Style(style.Padding(tPadY, tPadX))
	s.recordTableCellLayoutBounds(blockID, rIdx, cIdx, box, gridRowElem, gridElem, needHScroll)
	box.DrawOver(func(p *ui.Painter, r ui.Rect) {
		s.recordTableCellWinRect(blockID, rIdx, cIdx, r, needHScroll)
		if jumpTarget {
			alpha, fading := s.jumpHighlightAt(p.Now())
			if alpha > 0.005 {
				p.Border(r, pal.Editor().JumpRing.Alpha(alpha), theme.JumpHighlightBorderW, theme.RadiusXS)
			}
			if fading {
				p.AnimationFrame()
			}
		}
	})
	box.Style(style.Cursor(style.CursorText))
	_ = headerBG
	bg := s.resolveTableCellFill(blockID, tbl, rIdx, cIdx, pal, pal.Table(), isCellFocused, cellSelected)
	box.Style(style.Background(bg))
	if jumpTarget {
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			alpha, fading := s.jumpHighlightAt(p.Now())
			if alpha > 0.005 {
				p.Fill(r, pal.EditorSelectionBG().Alpha(alpha), theme.RadiusXS)
			}
			if fading {
				p.AnimationFrame()
			}
		})
	}
	weight := tableCellTextWeight(tbl, rIdx, cIdx)
	textCol := pal.Text
	if tbl.IsHeaderCell(rIdx, cIdx) {
		textCol = pal.TextSecondary
	}
	lhFactor := tableCellLineHeight / tableCellFontSize
	edFont := resolvedEditorFont()
	cellAlign := tableCellTextAlign(tbl, rIdx, cIdx)

	box.Children(func() {
		if jumpTarget {
			s.revealJump(0)
		}
		cellBlock := model.Block{ID: blockID, Kind: model.BlockParagraph, Spans: cell.Spans}
		if isCellFocused {
			draft := cell.PlainText()
			cellKey := tableCellKey{BlockID: blockID, Row: rIdx, Col: cIdx}
			st := s.tableInputState(cellKey)
			syncSel := s.selSyncPending && s.selAnchor.Block == blockIdx && s.selHead.Block == blockIdx
			var relA, relB int
			if syncSel {
				relA = clampInt(s.selAnchor.Offset-cellBase, 0, cellLen)
				relB = clampInt(s.selHead.Offset-cellBase, 0, cellLen)
				s.selSyncPending = false
			}
			carryX, carry := s.takeCarryColumn(syncSel)
			multiSel := s.hasMultiBlockSelection() || s.hasMultiCellTableSelection()
			var cellBands []appUi.RichBand
			var cellSelRange [2]int
			if multiSel && hasBlockSel && selHi > cellBase && selLo < cellBase+cellLen {
				relLo := max(selLo-cellBase, 0)
				relHi := min(selHi-cellBase, cellLen)
				if relHi > relLo {
					cellSelRange = [2]int{relLo, relHi}
					cellBands = []appUi.RichBand{{
						Start:        relLo,
						End:          relHi,
						Fill:         pal.EditorSelectionBG(),
						Radius:       theme.EditorSelectionRadius,
						PadX:         theme.EditorSelectionPadX,
						FullLineBand: true,
						TintOver:     true,
					}}
				}
			}
			cellBands = append(cellBands, s.tableCellFindBands(blockIdx, cellBase, cellLen)...)
			if jumpTarget && s.jump.endRune > s.jump.startRune && s.jump.startRune >= 0 && cellLen > 0 {
				jLo := clampInt(s.jump.startRune, 0, cellLen)
				jHi := clampInt(s.jump.endRune, 0, cellLen)
				if jHi > jLo {
					cellBands = append(cellBands, appUi.RichBand{
						Start:    jLo,
						End:      jHi,
						Fill:     pal.Editor().JumpRing.Alpha(s.jumpAlpha * 0.45),
						Radius:   theme.RadiusXS,
						PadX:     1.5,
						TintOver: true,
					})
				}
			}
			svcCell := appUi.CurrentServices()
			cellLinks := blockLinkRanges(&cellBlock)
			if c.WindowActive().Peek() && c.Modifiers() == ui.Cmd && s.previewMedia == nil && !s.IsScrollingForHover(c.Now()) && !st.Composing() {
				if ptrWin, hasPtr := s.windowPointerStatus(); hasPtr {
					if s.doc != nil && blockIdx >= 0 && blockIdx < len(s.doc.Blocks) {
						if _, cPlain, lay, origin, ok := s.tableCellTextLayout(&s.doc.Blocks[blockIdx], rIdx, cIdx); ok {
							if pr, hit := s.hoveredInlinePathRange(cellBlock.Spans, cPlain, lay, origin, ptrWin, true); hit {
								cellLinks = append(cellLinks, pr)
							}
						}
					}
				}
			}
			in := appUi.RichInput(st, appUi.RichInputOptions{
				Key:               "cell-in",
				Text:              draft,
				Spans:             s.buildPureDisplaySpans(&cellBlock, tFontSz, weight),
				Font:              edFont,
				FontSize:          tFontSz,
				FontWeight:        weight,
				LineHeight:        lhFactor,
				MinHeight:         tLineH,
				TextColor:         textCol,
				TextAlign:         cellAlign,
				SelectionBG:       pal.EditorSelectionBG(),
				SelectionFG:       textCol,
				CaretColor:        pal.Accent,
				LinkColor:         pal.Link,
				HideCaret:         s.caretHidden,
				SuppressSelection: multiSel,
				SuppressNavKeys:   s.hasMenuPopupOpen(),
				SuppressKey: func(key ui.Key, mods ui.Modifiers) bool {
					return s.outlinePanelCapturesNav() && isOutlineNavKey(key, mods)
				},
				SyncSelection: syncSel,
				FocusPending:  s.focusPending,
				Anchor:        relA,
				Caret:         relB,
				Bands:         cellBands,
				Links:         cellLinks,
				CodeRanges:    blockCodeRanges(&cellBlock, tFontSz),
				CodeBG:        pal.InlineCodeBG,
				CodeHoverBG:   pal.InlineCodeHoverBG,
				CodeEditBG:    pal.InlineCodeEditBG,
				SelRange:      cellSelRange,
				OpaqueRanges:  blockOpaqueBGRanges(&cellBlock),
				HasChipBG:     blockHasChipBG(&cellBlock),
				CarryColumnX:  carryX,
				CarryColumn:   carry,
				OnEdge: func(e appUi.RichEdge) bool {
					return s.navigateFromTableCell(blockIdx, rIdx, cIdx, e)
				},
				OnChange: func(newText string, anchor, caret int) {
					s.caretHidden = false
					s.applyTableCellTextEdit(blockIdx, rIdx, cIdx, newText, anchor, caret, st.CodeEdge())
				},
				OnText: func(text string, anchor, caret int) bool {
					s.caretHidden = false
					return s.handleTableCellTextInput(blockIdx, rIdx, cIdx, text, anchor, caret)
				},
				OnSelect: func(anchor, caret int) {
					s.caretHidden = false
					curBase := tableCellStartOffset(tbl, rIdx, cIdx)
					prevOff := -1
					if s.selAnchor.Block == blockIdx && s.selHead.Block == blockIdx && s.selAnchor.Offset == s.selHead.Offset {
						prevOff = s.selHead.Offset - curBase
					}
					s.clearAutoConvertState()
					// 跨块/跨格拖选期间由 drag handler 接管选区，普通点击或按键则允许折叠跨块选区。
					crossDrag := s.isMouseDragging() && s.mouseOriginBlock == blockIdx && (s.hasMultiBlockSelection() || s.hasMultiCellTableSelection())
					if !crossDrag {
						s.selAnchor = Position{Block: blockIdx, Offset: curBase + anchor}
						s.selHead = Position{Block: blockIdx, Offset: curBase + caret}
						if prevOff >= 0 {
							s.recordRightStyleBias(blockID, true, tableCellKey{BlockID: blockID, Row: rIdx, Col: cIdx}, cell.Spans, prevOff, anchor, caret)
						}
					}
				},
				OnDragMove: func(winPt ui.Point) {
					s.handleRichTableCellDragMove(st, blockIdx, blockID, rIdx, cIdx, winPt)
				},
				OnCopy: func(svc appUi.Services) bool {
					return s.CopySelection(svc)
				},
				OnCut: func(svc appUi.Services) bool {
					if s.hasNonEmptySelection() {
						return s.CutSelection(svc)
					}
					return false
				},
				OnPaste: func(svc appUi.Services, pasted string) bool {
					return s.PasteFromClipboard(svc, pasted, true)
				},
				OnPastePlain: func(svc appUi.Services, pasted string) bool {
					return s.PastePlainFromClipboard(svc, pasted, true)
				},
				OnOpenLink: func(url string) {
					s.openBlockLink(svcCell, url)
				},
				OnResolveCmdLink: func(pt ui.Point, lay *appUi.TextLayout, text string) string {
					if s.doc == nil || blockIdx < 0 || blockIdx >= len(s.doc.Blocks) || s.doc.Blocks[blockIdx].ID != blockID {
						return ""
					}
					tblNow := s.doc.Blocks[blockIdx].Table
					if tblNow == nil || rIdx < 0 || rIdx >= len(tblNow.Rows) || cIdx < 0 || cIdx >= len(tblNow.Rows[rIdx]) {
						return ""
					}
					return s.resolveCmdClickPathAtPoint(tblNow.Rows[rIdx][cIdx].Spans, text, lay, pt)
				},
				OnContextMenu: func(m *ui.Menu) {
					s.appendInlinePathContextMenu(m, svcCell, fmt.Sprintf("cell:%d:%d:%d", blockID, rIdx, cIdx))
				},
				OnKey: func(key ui.Key, mods ui.Modifiers, curCellText string, cAnchor, cCaret int) bool {
					s.caretHidden = false
					if s.hasMenuPopupOpen() || (s.outlinePanelCapturesNav() && isOutlineNavKey(key, mods)) {
						return false
					}
					if s.navigateDocEdge(key, mods) {
						return true
					}
					if mods == ui.Cmd && key == ui.KeyA {
						cLo, cHi := min(cAnchor, cCaret), max(cAnchor, cCaret)
						rlen := len([]rune(curCellText))
						if rlen == 0 || (cLo == 0 && cHi >= rlen) {
							tblLen := s.blockSelectionLen(blockIdx)
							if tblLen > 0 {
								s.tableActiveBlock = 0
								s.SelectRange(blockIdx, 0, blockIdx, tblLen)
								return true
							}
							if s.hasMultipleVisibleBlocks() {
								s.SelectAllBlocks()
								return true
							}
						}
					}
					if key == ui.KeyBackspace && mods == 0 && cAnchor == cCaret {
						if s.tryUndoCellAutoConvertBackspace(blockIdx, rIdx, cIdx, curCellText, cCaret) {
							return true
						}
					}
					if (mods == 0 || mods == ui.Shift) && key == ui.KeyTab {
						if mods == ui.Shift {
							s.stepTableCell(blockID, tbl, rIdx, cIdx, -1)
						} else {
							s.stepTableCell(blockID, tbl, rIdx, cIdx, 1)
						}
						return true
					}
					if key == ui.KeyEnter && mods == ui.Shift {
						if s.handleShiftEnterOnTableCell(blockIdx, rIdx, cIdx, blockID, curCellText, cCaret) {
							return true
						}
					}
					if key == ui.KeyEnter && mods == 0 {
						if cCaret > 0 {
							if res := tryBareURLAutolinkBefore(cell.Spans, []rune(curCellText), cCaret); res.changed {
								s.pushUndo()
								cell.Spans = res.spans
								s.doc.Blocks[blockIdx].Dirty = true
								s.doc.Blocks[blockIdx].CleanSource = ""
								s.markDirty()
							}
						}
						s.stepTableCell(blockID, tbl, rIdx, cIdx, len(tbl.Rows[0]))
						return true
					}
					if s.handleInlineFormatShortcut(mods, key) {
						return true
					}
					if mods == ui.Cmd && key == ui.KeyZ {
						s.Undo()
						return true
					}
					if (mods == ui.Cmd|ui.Shift && key == ui.KeyZ) || (mods == ui.Cmd && key == ui.KeyY) {
						s.Redo()
						return true
					}
					if s.isFindShortcut(mods, key) {
						if s.HasMindMapFullscreen() && s.OpenMindMapFind() {
							s.requestRedraw()
							return true
						}
						s.ToggleFind()
						return true
					}
					return false
				},
			})
			if in.Focused() {
				s.frameTabChildFocused = true
			}
			_ = s.updateFocusedRichTableCellDrag(s.frameRoot, st, blockIdx, blockID, rIdx, cIdx)
			s.applyPendingFocus(in)
		} else {
			txt := cell.PlainText()
			var t ui.Element
			var cellPathCursor bool
			if txt == "" {
				t = ui.Text("").Key("cell-txt").PreserveSpaces().Style(style.FontSize(tFontSz), style.LineHeight(lhFactor), style.MinHeight(tLineH), style.FontWeight(style.Weight(
					weight)), style.TextColor(textCol), style.Width(style.Fill))
			} else {
				codeRanges := blockCodeRanges(&cellBlock, tFontSz)
				renderSpans := s.buildRenderDisplaySpans(&cellBlock, tFontSz, weight)
				t = ui.Spans(renderSpans).Key("cell-txt").PreserveSpaces().Style(style.FontSize(tFontSz), style.LineHeight(lhFactor), style.MinHeight(tLineH), style.FontWeight(style.Weight(
					weight)), style.TextColor(textCol), style.Width(style.Fill))
				var cellBands []appUi.RichBand
				var cellSelRange [2]int
				if hasBlockSel && selHi > cellBase && selLo < cellBase+cellLen {
					relLo := max(selLo-cellBase, 0)
					relHi := min(selHi-cellBase, cellLen)
					if relHi > relLo {
						cellSelRange = [2]int{relLo, relHi}
						cellBands = []appUi.RichBand{{
							Start:        relLo,
							End:          relHi,
							Fill:         pal.EditorSelectionBG(),
							Radius:       theme.EditorSelectionRadius,
							PadX:         theme.EditorSelectionPadX,
							FullLineBand: true,
							TintOver:     true,
						}}
					}
				}
				cellBands = append(cellBands, s.tableCellFindBands(blockIdx, cellBase, cellLen)...)
				if jumpTarget && s.jump.endRune > s.jump.startRune && s.jump.startRune >= 0 && cellLen > 0 {
					jLo := clampInt(s.jump.startRune, 0, cellLen)
					jHi := clampInt(s.jump.endRune, 0, cellLen)
					if jHi > jLo {
						cellBands = append(cellBands, appUi.RichBand{
							Start:    jLo,
							End:      jHi,
							Fill:     pal.Editor().JumpRing.Alpha(s.jumpAlpha * 0.45),
							Radius:   theme.RadiusXS,
							PadX:     1.5,
							TintOver: true,
						})
					}
				}
				var cellPathLinks []appUi.RichLinkRange
				cmdActive := c.WindowActive().Peek() && c.Modifiers() == ui.Cmd && s.previewMedia == nil
				if len(cellBands) > 0 || len(codeRanges) > 0 {
					spansCopy := s.buildPureDisplaySpans(&cellBlock, tFontSz, weight)
					effFont := edFont
					if effFont == "" {
						effFont = c.Theme().Font
					}
					cellKey := tableCellKey{BlockID: blockID, Row: rIdx, Col: cIdx}
					cellPlain := txt
					var ptrWin ui.Point
					var hasPtr bool
					if len(codeRanges) > 0 {
						ptrWin, hasPtr = s.windowPointerStatus()
						if cmdActive && hasPtr && !s.IsScrollingForHover(c.Now()) && s.doc != nil && blockIdx >= 0 && blockIdx < len(s.doc.Blocks) {
							if cr, ok := s.tableCellRect(blockID, rIdx, cIdx); ok && cr.Contains(ptrWin) {
								if _, cPlain, lay, origin, ok := s.tableCellTextLayout(&s.doc.Blocks[blockIdx], rIdx, cIdx); ok {
									if pr, hit := s.hoveredInlinePathRange(cellBlock.Spans, cPlain, lay, origin, ptrWin, true); hit {
										cellPathLinks = []appUi.RichLinkRange{pr}
										cellPathCursor = true
									}
								}
							}
						}
					}
					appUi.DrawRichDecorations(t, txt, func(w float32) *appUi.TextLayout {
						return s.cachedShapeTableCell(cellKey, cellPlain, spansCopy, effFont, tFontSz, weight, lhFactor, cellAlign, w)
					}, appUi.RichDecorOptions{
						FontSize:     tFontSz,
						Spans:        spansCopy,
						Bands:        cellBands,
						Links:        cellPathLinks,
						CodeRanges:   codeRanges,
						CodeBG:       pal.InlineCodeBG,
						CodeHoverBG:  pal.InlineCodeHoverBG,
						CodeEditBG:   pal.InlineCodeEditBG,
						SelRange:     cellSelRange,
						OpaqueRanges: blockOpaqueBGRanges(&cellBlock),
						LinkColor:    pal.Link,
						CaretPos:     -1,
						HasChipBG:    blockHasChipBG(&cellBlock),
						PointerWin:   ptrWin,
						HasPointer:   hasPtr,
						CmdActive:    cmdActive,
					})
				}
			}
			if edFont != "" {
				t.Style(style.Font(edFont))
			}
			if cellPathCursor {
				t.Style(style.Cursor(style.CursorPointer))
			} else {
				t.Style(style.Cursor(style.CursorText))
			}
			if cellAlign != style.Start {
				t.Style(style.TextAlign(cellAlign))
			}
		}
	})
}

func (s *Session) stepTableCell(id model.BlockID, tbl *model.TableData, r, c, delta int) {
	if len(tbl.Rows) == 0 || len(tbl.Rows[0]) == 0 {
		return
	}
	cols := len(tbl.Rows[0])
	total := len(tbl.Rows) * cols
	pos := r*cols + c + delta
	if pos < 0 {
		pos = 0
	}
	if pos >= total {
		s.tableAddRow(id, len(tbl.Rows))
		pos = (len(tbl.Rows) - 1) * cols
	}
	s.tableActiveBlock = id
	s.tableActiveRow = pos / cols
	s.tableActiveCol = pos % cols
	s.focusPending = true
}

func boolToBorder(v bool) float32 {
	if v {
		return 1
	}
	return 0
}

// --- Image Block & Image Toolbar ---

const (
	maxSessionCachedImages = 64
	maxSessionImagePixels  = 128_000_000
	maxConcurrentImageLoad = 6
)

func (s *Session) touchImageOrderLocked(src string) {
	n := len(s.imageOrder)
	if n > 0 && s.imageOrder[n-1] == src {
		return
	}
	out := s.imageOrder[:0]
	for _, k := range s.imageOrder {
		if k != src {
			out = append(out, k)
		}
	}
	s.imageOrder = append(out, src)
}

func (s *Session) storeCachedImageLocked(src string, decoded ui.ImageSource) {
	if s.imageCache == nil {
		s.imageCache = make(map[string]ui.ImageSource)
	}
	if s.imageAspect == nil {
		s.imageAspect = make(map[string]float32)
	}
	if w, h := ui.ImageSize(decoded); w > 0 && h > 0 {
		s.imageAspect[src] = h / w
	}
	s.imageCache[src] = decoded
	s.touchImageOrderLocked(src)
	s.trimImageCacheLocked(src)
}

// trimImageCacheLocked brings the cache back under budget. It also runs every
// frame, so images kept only because they were on screen go once scrolled away.
func (s *Session) trimImageCacheLocked(keep string) {
	pixels := 0
	for _, img := range s.imageCache {
		w, h := ui.ImageSize(img)
		pixels += int(w * h)
	}
	// Evict least-recently-used images that are not in the active render working set.
	// Never evict an image rendered in the current or previous frame, which prevents
	// cache-thrashing flicker loops when visible/overscan images exceed the pixel budget.
	for i := 0; i < len(s.imageOrder) && (len(s.imageCache) > maxSessionCachedImages || pixels > maxSessionImagePixels); {
		evict := s.imageOrder[i]
		if evict == keep || (s.imageFrameGen > 0 && s.imageLastFrame[evict]+1 >= s.imageFrameGen) {
			i++
			continue
		}
		s.imageOrder = append(s.imageOrder[:i], s.imageOrder[i+1:]...)
		if img, ok := s.imageCache[evict]; ok {
			w, h := ui.ImageSize(img)
			pixels -= int(w * h)
			delete(s.imageCache, evict)
		}
		delete(s.imageLastFrame, evict)
	}
}

func (s *Session) mediaBlockWidth(b *model.Block, widthPct float32) float32 {
	if widthPct <= 0 || widthPct > 100 {
		widthPct = 100
	}
	indent := 0
	if b != nil {
		indent = min(max(b.Indent, 0), 12)
	}
	indentPx := float32(indent) * s.indentStep()
	stdW := max(s.standardWidth()-indentPx, s.scale(240))
	availW := min(max(s.editorRect.W-s.leftContentGutter()-s.rightContentInset()-indentPx, 200), stdW)
	if availW <= 0 {
		availW = stdW
	}
	return availW * (widthPct / 100)
}

func (s *Session) imagePlaceholderHeight(b *model.Block, widthPct float32) float32 {
	const defaultH = float32(120)
	if b == nil || b.ImageSrc == "" {
		return defaultH
	}
	s.imageMu.Lock()
	aspect := s.imageAspect[b.ImageSrc]
	s.imageMu.Unlock()
	if aspect <= 0 {
		return defaultH
	}
	imgW := s.mediaBlockWidth(b, widthPct)
	if imgW <= 0 {
		return defaultH
	}
	return clampFloat32(imgW*aspect, s.scale(24), 2400)
}

func (s *Session) videoPlaceholderHeight(b *model.Block, maxHeight float32, vw, vh int) float32 {
	defaultH := theme.VideoPlaceholderHeight
	if maxHeight > 0 && defaultH > maxHeight {
		defaultH = maxHeight
	}
	var aspect float32
	if vw > 0 && vh > 0 {
		aspect = float32(vh) / float32(vw)
	} else if b != nil && b.ImageSrc != "" {
		aspect = s.videoAspect[b.ImageSrc]
	}
	if aspect <= 0 {
		return defaultH
	}
	widthPct := float32(100)
	if b != nil && b.ImageWidth > 0 && b.ImageWidth <= 100 {
		widthPct = b.ImageWidth
	}
	mediaW := s.mediaBlockWidth(b, widthPct)
	if mediaW <= 0 {
		return defaultH
	}
	h := mediaW * aspect
	if maxHeight > 0 && h > maxHeight {
		h = maxHeight
	}
	return clampFloat32(h, 80, 2400)
}

func (s *Session) peekCachedImage(src string) (ui.ImageSource, bool) {
	if src == "" {
		return nil, false
	}
	s.imageMu.Lock()
	cached, ok := s.imageCache[src]
	s.imageMu.Unlock()
	return cached, ok
}

func (s *Session) isImageLoading(src string) bool {
	if src == "" {
		return false
	}
	s.imageMu.Lock()
	loading := s.imageLoading[src]
	s.imageMu.Unlock()
	return loading
}

func (s *Session) canResolveImageSource(src string) bool {
	if strings.TrimSpace(src) == "" {
		return false
	}
	if isDataImageURI(src) || isRemoteImageSource(src) {
		return true
	}
	return canResolveLocalImageInScope(s.mediaDir(), s.projectRootDir(), src)
}

func (s *Session) retryImageLoad(src string) {
	if src == "" {
		return
	}
	s.imageMu.Lock()
	delete(s.imageFailed, src)
	s.imageMu.Unlock()
	s.requestRedraw()
}

func themedImageSource(src ui.ImageSource, dark bool) ui.ImageSource {
	if svg, ok := src.(*ui.SVG); ok && svg != nil {
		return svg.WithDark(dark)
	}
	return src
}

func (s *Session) resolveImageSource(src string) (ui.ImageSource, bool) {
	if strings.TrimSpace(src) == "" {
		return nil, false
	}
	isData := isDataImageURI(src)
	isRemote := !isData && isRemoteImageSource(src)
	dir := s.mediaDir()
	projectRoot := ""
	if !isData && !isRemote {
		projectRoot = s.projectRootDir()
		if !canResolveLocalImageInScope(dir, projectRoot, src) {
			return nil, false
		}
	}
	s.imageMu.Lock()
	if s.imageLastFrame == nil {
		s.imageLastFrame = make(map[string]uint64)
	}
	if s.imageFrameGen > 0 {
		s.imageLastFrame[src] = s.imageFrameGen
	}
	if cached, ok := s.imageCache[src]; ok {
		s.touchImageOrderLocked(src)
		s.imageMu.Unlock()
		return cached, true
	}
	if s.imageFailed[src] {
		s.imageMu.Unlock()
		return nil, false
	}
	// Never hit live remote hosts synchronously on the UI thread.
	if isRemote && s.host == nil {
		if raw, ct, ok := peekRemoteImageRaw(src); ok {
			s.imageMu.Unlock()
			if decoded, err := decodeEditorImage(raw, src, ct); err == nil {
				s.imageMu.Lock()
				s.storeCachedImageLocked(src, decoded)
				s.imageMu.Unlock()
				return decoded, true
			}
			return nil, false
		}
		s.imageMu.Unlock()
		return nil, false
	}
	loadImg := func() (ui.ImageSource, error) {
		switch {
		case isData:
			return loadDataURIImage(src)
		case isRemote:
			return loadRemoteImage(src)
		default:
			return loadLocalImageInScope(dir, projectRoot, src)
		}
	}
	if s.host != nil {
		if s.imageLoading == nil {
			s.imageLoading = make(map[string]bool)
		}
		if s.imageLoading[src] || len(s.imageLoading) >= maxConcurrentImageLoad {
			s.imageMu.Unlock()
			return nil, false
		}
		s.imageLoading[src] = true
		epoch := s.imageEpoch
		s.imageMu.Unlock()
		go func() {
			decoded, err := loadImg()
			s.imageMu.Lock()
			if s.imageEpoch != epoch {
				s.imageMu.Unlock()
				return
			}
			delete(s.imageLoading, src)
			if err != nil {
				s.imageFailed[src] = true
			} else {
				s.storeCachedImageLocked(src, decoded)
			}
			s.imageMu.Unlock()
			s.requestRedraw()
		}()
		return nil, false
	}
	s.imageMu.Unlock()

	decoded, err := loadImg()
	s.imageMu.Lock()
	defer s.imageMu.Unlock()
	if err != nil {
		s.imageFailed[src] = true
		return nil, false
	}
	s.storeCachedImageLocked(src, decoded)
	return decoded, true
}

func (s *Session) renderImageBlock(idx int, b *model.Block, isFocused, readOnly bool) {
	pal := theme.Ocean()
	id := b.ID

	align := style.Start
	switch b.ImageAlign {
	case model.ImageAlignCenter:
		align = style.Center
	case model.ImageAlignRight:
		align = style.End
	}
	widthPct := b.ImageWidth
	if widthPct <= 0 || widthPct > 100 {
		widthPct = 100
	}
	dragging := s.imgResizeBlock == id

	_, _, _, imgSelected := s.blockSelectionSpanRange(idx)
	borderHighlighted := isFocused || dragging || imgSelected
	borderW := s.scale(theme.ImageSelectBorderWidth)
	picBorder := pal.Hairline
	if borderHighlighted {
		picBorder = style.Transparent
	}
	isVideo := IsSupportedVideoPath(b.ImageSrc)
	if s.previewMedia != nil {
		isVideo = IsPreviewVideo(b.ImageSrc) || strings.Contains(strings.ToLower(b.CleanSource), "<video ")
	}
	var imgSrc ui.ImageSource
	var animation *ui.VideoPlayer
	hasImage := false
	imgLoading := false
	isRemoteImg := false
	if !isVideo {
		if s.previewMedia != nil {
			asset := s.previewMedia(b.ImageSrc, false, true)
			imgSrc, animation = asset.Image, asset.Animation
			hasImage = imgSrc != nil || animation != nil
			imgLoading = asset.Loading
			var natW, natH float32
			if imgSrc != nil {
				natW, natH = ui.ImageSize(imgSrc)
			} else if animation != nil {
				aw, ah := animation.Size()
				natW, natH = float32(aw), float32(ah)
			}
			if natW > 0 && natH > 0 {
				s.imageMu.Lock()
				if s.imageAspect == nil {
					s.imageAspect = make(map[string]float32)
				}
				s.imageAspect[b.ImageSrc] = natH / natW
				s.imageMu.Unlock()
			}
		} else {
			imgSrc, hasImage = s.resolveImageSource(b.ImageSrc)
			if !hasImage {
				imgLoading = s.isImageLoading(b.ImageSrc)
				isRemoteImg = isRemoteImageSource(b.ImageSrc)
			}
		}
	}
	previewExpandable := s.previewMedia != nil && !isVideo && hasImage && s.onPreviewMediaOpen != nil
	docExpandable := s.previewMedia == nil && !isVideo && hasImage
	picCursor := style.CursorDefault
	if previewExpandable || (docExpandable && readOnly) {
		picCursor = style.CursorZoomIn
	} else if !readOnly && (isVideo || (!hasImage && !imgLoading)) {
		picCursor = style.CursorPointer
	}

	outer := ui.Column().Key("img-outer").Style(style.Width(style.Fill), style.Align(align))
	pctSig := s.imageResizePctSignal(id, widthPct)
	activeSig := s.imageResizeActiveSignal(id, dragging)
	frameHoverSig := s.imgFrameHoverSignal(id, !readOnly && s.hoveredImgFrame == id)
	picHoverSig := s.imgPicHoverSignal(id, s.hoveredImgPic == id)
	outer.Children(func() {
		frameWrap := ui.Box().Key(fmt.Sprintf("img-wrap-%d", id)).Style(style.Dynamic(func() style.Attr {
			return style.Width(style.Percent(pctSig.Get()))
		}))
		if !readOnly {
			frameWrap.OnHover(func(in bool) {
				if s.imgResizeBlock != 0 {
					return
				}
				if in {
					s.hoveredImgFrame = id
				} else if s.hoveredImgFrame == id {
					s.hoveredImgFrame = 0
				}
				frameHoverSig.Set(in)
			})
		}
		frameWrap.Children(func() {
			picRadius := theme.RadiusSM
			if theme.GlassShellEnabled() && isVideo {
				picRadius = theme.RadiusMD
			}
			if s.embedded && readOnly && !isVideo && hasImage && !borderHighlighted {
				picBorder = style.Transparent
				picRadius = 0
			}
			picBox := ui.Box().Key(fmt.Sprintf("img-frame-%d", id)).Style(style.Width(style.Fill), style.Radius(picRadius), style.Overflow(style.Clip), style.Cursor(picCursor), style.BorderWidth(1), style.BorderColor(picBorder))
			picBox.OnHover(func(in bool) {
				if appUi.IsScrollingForHover(ui.Element{}) || s.imgResizeBlock != 0 {
					return
				}
				if in {
					s.hoveredImgPic = id
				} else if s.hoveredImgPic == id {
					s.hoveredImgPic = 0
				}
				picHoverSig.Set(in)
			})
			if !readOnly {
				picBox.OnClick(func() {
					mods := ui.Current().Modifiers()
					s.pressJustBegan = false
					s.firstLineDeleteArmed = false
					s.closeTransientOverlays()
					if mods&ui.Shift != 0 {
						s.selAnchor = s.clampPos(s.selAnchor)
						s.selHead = Position{Block: idx, Offset: s.blockSelectionLen(idx)}
					} else {
						s.selAnchor = Position{Block: idx, Offset: 0}
						s.selHead = s.selAnchor
					}
					s.focusedBlock = idx
					if s.needsDetachedSelectionFocus() {
						s.multiSelFocusPending = true
						s.focusPending = false
						s.selSyncPending = false
					}
					s.scheduleRebuild()
					if !isVideo && !hasImage && !imgLoading && mods&(ui.Shift|ui.Alt|ui.Cmd) == 0 {
						if isRemoteImg {
							s.retryImageLoad(b.ImageSrc)
						} else {
							s.RequestPickImages(id, true)
						}
					}
					appUi.Invalidate()
				})
			} else if previewExpandable {
				picBox.OnClick(func() {
					s.onPreviewMediaOpen(b.ImageSrc, false)
					appUi.Invalidate()
				})
			}
			if docExpandable {
				picBox.OnPointer(func(ev ui.PointerEvent) {
					if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks >= 2 {
						s.OpenMediaLightbox(id)
						appUi.Invalidate()
					}
				})
			}
			s.recordImageLayoutBounds(id, picBox)
			picC := ui.Current()
			imgAnchorSig := s.imageAnchorSignal()
			picBox.DrawOver(func(p *ui.Painter, r ui.Rect) {
				if s.recordImageWinRect(id, r) && isFocused {
					appUi.PostSignalSet(picC, imgAnchorSig, r)
				}
				if borderHighlighted && r.W > borderW && r.H > borderW {
					p.Border(r, pal.Accent, borderW, picRadius)
				}
				if imgSelected && s.hasMultiBlockSelection() {
					p.Fill(r, pal.SelectionBG.Alpha(0.28), theme.RadiusSM)
				}
			})
			if !isVideo && !b.ImageCrop.IsZero() {
				picBox.Style(style.ClipInset(style.Inset{
					Top:     b.ImageCrop.Top * 100,
					Right:   b.ImageCrop.Right * 100,
					Bottom:  b.ImageCrop.Bottom * 100,
					Left:    b.ImageCrop.Left * 100,
					Percent: true,
					Radius:  theme.RadiusSM,
				}))
			}

			picBox.Children(func() {
				if isVideo {
					s.renderVideoContent(id, b)
				} else if animation != nil {
					if animExpanded, _ := s.previewExpandedState(b.ImageSrc); animExpanded {
						aw, ah := animation.Size()
						animH := s.videoPlaceholderHeight(b, 0, aw, ah)
						ui.Column().Style(style.Width(style.Fill), style.Height(animH), style.Align(style.Center), style.Justify(style.Center), style.Gap(theme.Space8), style.Background(pal.CodeBlockBG)).Children(func() {
							icons.Duo(icons.Image, theme.IconChrome, true)
							ui.Text(theme.Tr("正在放大视图中查看", "Viewing in expanded viewer")).
								Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.TextSecondary), style.SingleLine(true))
						})
					} else {
						ui.Video(animation).Style(style.Width(style.Fill), style.Dynamic(func() style.Attr {
							if aw, ah := animation.Size(); aw > 0 && ah > 0 {
								return style.Of(style.Height(style.Auto), style.AspectRatio(float32(aw)/float32(ah)))
							}
							return style.Attr{}
						})).Label(b.ImageAlt)
					}
				} else if hasImage {
					src := themedImageSource(imgSrc, pal.Dark)
					img := ui.Image(func() ui.ImageSource { return src }).Style(style.Width(style.Fill))
					if w, h := ui.ImageSize(src); w > 0 && h > 0 {
						img.Style(style.Height(style.Auto), style.AspectRatio(w/h))
					}
				} else {
					ui.DynamicOn(picHoverSig.Get, func(picHovered bool) {
						ui.Untrack(func() struct{} {
							phActive := picHovered && !dragging && !imgLoading
							phBG := pal.CodeBlockBG
							if phActive {
								phBG = pal.Hover
							}
							ph := ui.Row().Key("img-ph").Style(style.Width(style.Fill), style.Height(s.imagePlaceholderHeight(b, widthPct)), style.Align(style.Center), style.Justify(style.Center), style.Gap(theme.Space8))
							appUi.AnimateSurfaceColors(ph, phBG, style.Transparent, false)
							ph.Children(func() {
								icCol := pal.HoverIconColors(phActive)
								txtCol := pal.TextSecondary
								if phActive {
									txtCol = pal.Text
								}
								if imgLoading {
									appUi.SparkleLoader(theme.IconAction, pal.Accent, pal.AccentHover)
								} else {
									icons.DrawAnimated(icons.Image, 20, icCol, phActive)
								}
								lbl := b.ImageAlt
								if lbl == "" {
									lbl = b.ImageSrc
								}
								canRetry := isRemoteImg && !imgLoading && phActive && !readOnly && lbl != ""
								if lbl == "" {
									if imgLoading {
										lbl = theme.Tr("正在加载图片…", "Loading image…")
									} else if !readOnly {
										lbl = theme.Tr("上传图片", "Upload image")
									} else {
										lbl = theme.Tr("图片", "Image")
									}
								}
								if canRetry {
									appUi.SemanticTag(appUi.TagOptions{
										Label:   theme.Tr("点击重试", "Click to retry"),
										Tone:    appUi.TagAccent,
										Pill:    true,
										Compact: true,
									})
								}
								ui.Text(lbl).Style(style.FontSize(theme.FontBody), style.TextColor(txtCol), style.MinWidth(0), style.Shrink(1))
							})
							return struct{}{}
						})
					})
				}
				if previewExpandable {
					ui.DynamicOn(picHoverSig.Get, func(picHovered bool) {
						appUi.DrawMediaExpandBadge(fmt.Sprintf("img-expand-%d", id), theme.Tr("点击放大", "Click to zoom"), picHovered, func() {
							s.onPreviewMediaOpen(b.ImageSrc, false)
							appUi.Invalidate()
						})
					})
				} else if docExpandable {
					ui.DynamicOn(picHoverSig.Get, func(picHovered bool) {
						appUi.DrawMediaExpandBadge(fmt.Sprintf("img-expand-%d", id), theme.Tr("全屏查看", "Fullscreen"), picHovered, func() {
							s.OpenMediaLightbox(id)
							appUi.Invalidate()
						})
					})
				}
			})

			if !readOnly && !s.hasMultiBlockSelection() {
				ui.Show(func() bool { return isFocused || activeSig.Get() || frameHoverSig.Get() }, func() {
					ui.Untrack(func() struct{} {
						scale := float32(1)
						if b.ImageAlign == model.ImageAlignCenter {
							scale = 2
						}
						indentPx := float32(min(max(b.Indent, 0), 12)) * s.indentStep()
						stdW := max(s.standardWidth()-indentPx, s.scale(240))
						availW := min(max(s.editorRect.W-s.leftContentGutter()-s.rightContentInset()-indentPx, 200), stdW)
						if availW <= 0 {
							availW = stdW
						}
						hitW := s.scale(theme.ImageResizeHitWidth)
						strokeW := float32(1)
						if borderHighlighted {
							strokeW = borderW
						}
						edgeOffset := -hitW*0.5 + strokeW*0.5

						for _, side := range []struct {
							probe string
							left  bool
							dir   float32
						}{
							{"img-resize-left", true, -1},
							{"img-resize-right", false, 1},
						} {
							rail := ui.Column().Key(fmt.Sprintf("%s-rail-%d", side.probe, id)).Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Width(hitW), style.Align(style.Center), style.Justify(style.Center), style.Overflow(style.ClipY), appUi.ResizeHandleTransition(-side.dir*s.scale(theme.Space8))).PassThrough(true)
							if side.left {
								rail.Style(style.Left(edgeOffset))
							} else {
								rail.Style(style.Right(edgeOffset))
							}
							sideDir := side.dir
							var h ui.Element
							rail.Children(func() {
								h = ui.Box().Key(fmt.Sprintf("%s-%d", side.probe, id)).
									Style(style.Width(hitW), style.Height(style.Percent(theme.ImageResizeHitHeightPct)), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorResizeEW))
								held := s.imgResizeBlock == id
								pillFill := pal.Accent
								if held {
									pillFill = pal.AccentPressed
								}
								targetExpand := float32(0)
								if held {
									targetExpand = 1
								}
								expandT := appUi.RevealTo(h, "resizeExpand", targetExpand)
								pillW := s.scale(theme.ImageResizePillWidth + (theme.ImageResizePillHoverWidth-theme.ImageResizePillWidth)*expandT)
								pillH := s.scale(theme.ImageResizePillHeight + (theme.ImageResizePillHoverHeight-theme.ImageResizePillHeight)*expandT)
								maxHPct := clampFloat32(
									theme.ImageResizePillMaxHeightPct+(theme.ImageResizePillHoverMaxHeightPct-theme.ImageResizePillMaxHeightPct)*expandT,
									0, 100,
								)
								h.Children(func() {
									pill := ui.Box().
										Style(style.Width(pillW), style.Height(pillH), style.MaxHeight(style.Percent(maxHPct)), style.Radius(theme.RadiusPill), style.Background(pillFill)).
										IgnoreInput(true)
									appUi.Elevate(pill, theme.ElevationRaised)
								})
								h.OnPointer(appUi.HoldPointer(func(ev ui.PointerEvent) {
									if ev.Button != 0 && ev.Kind == ui.PointerPress {
										return
									}
									winX := ev.Window.X
									switch ev.Kind {
									case ui.PointerPress:
										curPct := pctSig.Peek()
										if curPct <= 0 {
											curPct = widthPct
										}
										s.imgResizeBlock = id
										s.imgResizeStartPct = curPct
										s.imgResizeCurPct = curPct
										s.imgResizeStartX = winX
										activeSig.Set(true)
									case ui.PointerMove:
										if s.imgResizeBlock == id {
											dx := winX - s.imgResizeStartX
											deltaPct := (dx * sideDir * scale / availW) * 100
											nextPct := clampFloat32(s.imgResizeStartPct+deltaPct, 10, 100)
											s.imgResizeCurPct = nextPct
											pctSig.Set(nextPct)
										}
									case ui.PointerRelease, ui.PointerCancel:
										if s.imgResizeBlock == id {
											finalPct := clampFloat32(s.imgResizeCurPct, 10, 100)
											startPct := s.imgResizeStartPct
											s.imgResizeBlock = 0
											activeSig.Set(false)
											if ev.Kind == ui.PointerCancel {
												pctSig.Set(startPct)
												appUi.Invalidate()
												return
											}
											if math.Abs(float64(finalPct-startPct)) >= 0.5 {
												if bIdx := s.blockIndexByID(id); bIdx >= 0 && bIdx < len(s.doc.Blocks) {
													s.pushUndo()
													rounded := float32(math.Round(float64(finalPct)))
													if rounded == 100 {
														s.doc.Blocks[bIdx].ImageWidth = 0
													} else {
														s.doc.Blocks[bIdx].ImageWidth = rounded
													}
													s.doc.Blocks[bIdx].Dirty = true
													s.doc.Blocks[bIdx].CleanSource = ""
													s.markDirty()
												}
											}
											appUi.Invalidate()
										}
									}
								}))
							})
						}
						return struct{}{}
					})
				})
			}

			ui.Show(activeSig.Get, func() {
				badge := ui.Row().Key(fmt.Sprintf("img-pct-%d", id)).Style(style.Position(style.Absolute), style.Right(appUi.MenuPx(theme.Space12)), style.Bottom(appUi.MenuPx(theme.Space10)), style.Height(appUi.MenuPx(theme.HeightCompact)), style.Padding(0, appUi.MenuPx(theme.Space8), 0, appUi.MenuPx(theme.Space8)), style.Align(style.Center), style.Justify(style.Center), appUi.TooltipFadeTransition()).IgnoreInput(true)
				appUi.FloatingSurface(badge, appUi.FloatingTooltip)
				if !theme.GlassShellEnabled() {
					badge.Style(style.Radius(appUi.MenuPx(theme.RadiusSM)))
				}
				badge.Children(func() {
					ui.Dynamic(func() {
						pctText := fmt.Sprintf("%d%%", int(math.Round(float64(pctSig.Get()))))
						t := ui.Text(pctText).Style(style.FontSize(appUi.MenuPx(theme.FontBody)), style.FontWeight(style.Weight(theme.WeightMono)), style.TextColor(pal.Text), style.SingleLine(true))
						if cdFont := resolvedCodeFont(); cdFont != "" {
							t.Style(style.Font(cdFont))
						}
					})
				})
			})
		})
	})

	// Defer Floating Image Toolbar rendering until after flow.Children finishes,
	// because its delete button mutates s.doc.Blocks and would invalidate the block loop.
	if isFocused && !readOnly && !dragging && !s.hasMultiBlockSelection() && !s.isMouseDragging() && !s.findOpen && s.inlineAI == nil {
		s.frameImageToolbarBlock = id
	}
}

func (s *Session) deferFlowMutation(fn func()) {
	if fn != nil {
		s.frameDeferredMutations = append(s.frameDeferredMutations, fn)
	}
}

func (s *Session) runOrDeferFlowMutation(fn func()) {
	if fn == nil {
		return
	}
	if s.inBlockFlow {
		s.deferFlowMutation(fn)
		return
	}
	fn()
}

func (s *Session) flushDeferredFlowMutations() {
	if len(s.frameDeferredMutations) == 0 {
		return
	}
	fns := make([]func(), len(s.frameDeferredMutations))
	copy(fns, s.frameDeferredMutations)
	s.frameDeferredMutations = s.frameDeferredMutations[:0]
	for _, fn := range fns {
		fn()
	}
	appUi.Invalidate()
}

func (s *Session) renderImageToolbarOverlay() {
	if s.frameImageToolbarBlock == 0 || s.doc == nil {
		return
	}
	idx := s.blockIndexByID(s.frameImageToolbarBlock)
	if idx < 0 || idx >= len(s.doc.Blocks) {
		return
	}
	b := &s.doc.Blocks[idx]
	if b.Kind != model.BlockImage {
		return
	}
	s.renderImageToolbar(idx, b)
}

func (s *Session) overlayBounds() (minX, maxX, winW, winH float32) {
	vp, winW, winH := s.overlayViewport()
	return vp.X + 8, max(vp.X+vp.W-8, vp.X+8), winW, winH
}

func (s *Session) renderImageToolbar(idx int, b *model.Block) {
	pal := theme.Ocean()
	glassShell := theme.GlassShellEnabled()
	id := b.ID
	vp, winW, winH := s.overlayViewport()
	trigger := s.imageRectValue(id)
	if trigger.W <= 0 {
		trigger = s.blockRectValue(id)
	}
	if trigger.W <= 0 {
		trigger = ui.Rect{X: vp.X + 120, Y: vp.Y + 120, W: 400, H: 120}
	}
	margin := appUi.MenuPx(8)
	gap := appUi.MenuPx(6)
	maxBarW := max(vp.W-2*margin, 0)
	spec := appUi.PlaceAbove(trigger).WithViewport(vp).WithAlignX(appUi.AlignX{Kind: appUi.AlignCenter}).WithGap(gap).WithMargin(margin)
	padX, barGap, iconButtonRadius := appUi.MenuPx(theme.Space6), appUi.MenuPx(theme.Space4), appUi.MenuPx(theme.RadiusMD)
	btnSize := appUi.MenuPx(theme.HeightCompact)
	iconActionSize := appUi.MenuPx(theme.IconAction)
	iconRowSize := appUi.MenuPx(theme.IconRow)
	divH, divMarginX := appUi.MenuPx(20), appUi.MenuPx(theme.Space2)
	buttons, dividers := float32(4), float32(1)
	if !s.minimal {
		buttons, dividers = 6, 2
	}
	var barW, barH float32
	if glassShell {
		barH, padX, iconButtonRadius = appUi.MenuPx(theme.GlassCapsuleHeight), appUi.MenuPx(theme.Space4), theme.RadiusPill
		btnSize = appUi.MenuPx(theme.GlassCapsuleBtnSize)
		barW = 2*padX + buttons*btnSize + dividers*(1+2*divMarginX) + (buttons+dividers-1)*barGap
	} else {
		barH = appUi.MenuPx(38)
		estW := 2*padX + buttons*btnSize + dividers*(1+2*divMarginX) + (buttons+dividers-1)*barGap
		barW, _ = s.measuredOrEstSize("image-toolbar", estW, barH)
		if barW <= 0 || math.Abs(float64(barW-estW)) > float64(estW)*0.25 {
			barW = estW
		}
	}
	if maxBarW > 0 && barW > maxBarW {
		fit := maxBarW / barW
		padX *= fit
		barGap *= fit
		btnSize *= fit
		iconActionSize *= fit
		iconRowSize *= fit
		divMarginX *= fit
		barW = maxBarW
	}
	pl := appUi.ResolvePlacement(spec, barW, barH, winW, winH)

	imgBarID := fmt.Sprintf("image-toolbar-%d", id)
	imgGeom := appUi.OverlayGeom{X: pl.X, Y: pl.Y, Width: barW, Height: barH, MaxWidth: maxBarW, Placement: pl}
	appUi.PersistentOverlay(imgBarID, imgGeom, nil, func(slot *appUi.OverlaySlot) {
		bar := appUi.ApplyPlacementMotion(
			ui.Row().Key(imgBarID).Style(style.Position(style.Absolute), style.Dynamic(func() style.Attr {
				g := slot.Geom()
				_ = s.imageAnchorSignal().Get()
				_ = s.overlayAnchorSignal().Get()
				_ = s.bodyScrollState().Y()
				x, y := g.X, g.Y
				curVP, curW, curH := s.overlayViewport()
				tr := s.imageRectValue(id)
				if tr.W <= 0 {
					tr = s.blockRectValue(id)
				}
				if tr.W > 0 {
					curBarW := g.Width
					if curBarW <= 0 {
						curBarW = barW
					}
					sp := appUi.PlaceAbove(tr).WithViewport(curVP).WithAlignX(appUi.AlignX{Kind: appUi.AlignCenter}).WithGap(appUi.MenuPx(6)).WithMargin(appUi.MenuPx(8))
					p := appUi.ResolvePlacement(sp, curBarW, g.Height, curW, curH)
					x, y = p.X, p.Y
				}
				return style.Of(style.Left(x), style.Top(y), style.Height(g.Height), style.MaxWidth(g.MaxWidth))
			}), style.Padding(0, padX, 0, padX), style.Gap(barGap), style.Align(style.Center), style.Cursor(style.CursorDefault)),
			slot.GeomPeek().Placement,
		)
		if glassShell {
			appUi.GlassCapsuleSurface(bar).Style(style.Height(barH))
		} else {
			appUi.FloatingSurface(bar, appUi.FloatingPopover)
		}
		if !glassShell {
			s.recordOverlayPanel("image-toolbar", bar)
		}
		bar.Children(func() {
			slot.RenderBody()
		})
	}, func(_ *appUi.OverlaySlot) {
		ui.Row().Style(style.Gap(barGap), style.Align(style.Center)).Children(func() {
			if !s.minimal {
				commentLbl := theme.Tr("添加批注", "Add annotation")
				commentBtn := appUi.IconButton(icons.TbComment, appUi.IconButtonOptions{
					ID: "img-tb-comment", Label: commentLbl, Tooltip: commentLbl,
					Shortcut:    formatShortcutDisplay("⌥⌘M", "Ctrl+Alt+M"),
					TooltipPill: true, TooltipAbove: true,
					Size: btnSize, IconSize: iconActionSize, Radius: iconButtonRadius,
					Active: s.toolbarPop == "comment",
				})
				s.recordOverlayBtn("img-tb-comment", commentBtn)
				commentBtn.OnPointer(func(ev ui.PointerEvent) {
					if ev.Kind == ui.PointerPress {
						s.commentBtnPressed = true
					}
				})
				commentBtn.OnClick(func() {
					s.FocusBlock(idx)
					s.toggleToolbarPop("comment")
					appUi.Invalidate()
				})

				reactLbl := theme.Tr("添加表情回应", "Add reaction")
				reactBtn := appUi.IconButton(icons.TbReaction, appUi.IconButtonOptions{
					ID: "img-tb-reaction", Label: reactLbl, Tooltip: reactLbl,
					TooltipPill: true, TooltipAbove: true,
					Size: btnSize, IconSize: iconActionSize, Radius: iconButtonRadius,
					Active: s.toolbarPop == "reactions",
				})
				s.recordOverlayBtn("img-tb-reaction", reactBtn)
				reactBtn.OnClick(func() {
					s.FocusBlock(idx)
					s.toggleToolbarPop("reactions")
					appUi.Invalidate()
				})

				ui.Box().Style(style.Width(1), style.Height(divH), style.Margin(0, divMarginX, 0, divMarginX), style.Background(pal.Hairline))
			}

			for _, item := range []struct {
				id    string
				glyph icons.Icon
				align model.ImageAlign
				label string
			}{
				{"img-align-left", icons.AlignLeft, model.ImageAlignLeft, theme.Tr("左对齐", "Align left")},
				{"img-align-center", icons.AlignCenter, model.ImageAlignCenter, theme.Tr("居中对齐", "Align center")},
				{"img-align-right", icons.AlignRight, model.ImageAlignRight, theme.Tr("右对齐", "Align right")},
			} {
				alignVal := item.align
				btn := appUi.IconButton(item.glyph, appUi.IconButtonOptions{
					ID: item.id, Label: item.label, Tooltip: item.label,
					TooltipPill: true, TooltipAbove: true,
					Size: btnSize, IconSize: iconActionSize, Radius: iconButtonRadius, Active: b.ImageAlign == alignVal,
				})
				btn.OnClick(func() {
					s.pushUndo()
					b.ImageAlign = alignVal
					b.Dirty = true
					s.markDirty()
					appUi.Invalidate()
				})
			}

			ui.Box().Style(style.Width(1), style.Height(divH), style.Margin(0, divMarginX, 0, divMarginX), style.Background(pal.Hairline))

			delLbl := theme.Tr("删除图片", "Delete image")
			delBtn := appUi.IconButton(icons.Trash, appUi.IconButtonOptions{
				ID: "img-delete", Label: delLbl, Tooltip: delLbl,
				TooltipPill: true, TooltipAbove: true,
				Size: btnSize, IconSize: iconRowSize, Radius: iconButtonRadius, Danger: true,
			})
			delBtn.OnClick(func() {
				s.closeTransientOverlays()
				s.deleteBlock(idx)
				appUi.Invalidate()
			})
		})
	})
}

// soloAddIntroDur is how long the single-line add button plays its hover intro.
const soloAddIntroDur = 450 * time.Millisecond

const codeBlockTabWidth = 4

// applyCodeBlockTab indents or outdents code block text around [selStart, selEnd] in runes.
func applyCodeBlockTab(text string, selStart, selEnd int, outdent bool) (string, int, int) {
	rs := []rune(text)
	n := len(rs)
	lo := clampInt(min(selStart, selEnd), 0, n)
	hi := clampInt(max(selStart, selEnd), lo, n)

	hasNewline := false
	for i := lo; i < hi; i++ {
		if rs[i] == '\n' {
			hasNewline = true
			break
		}
	}

	if !outdent && !hasNewline {
		unit := []rune(strings.Repeat(" ", codeBlockTabWidth))
		next := make([]rune, 0, n-(hi-lo)+len(unit))
		next = append(next, rs[:lo]...)
		next = append(next, unit...)
		next = append(next, rs[hi:]...)
		pos := lo + len(unit)
		return string(next), pos, pos
	}

	// Find first line start covering lo, and last line end covering hi.
	lineStart := lo
	for lineStart > 0 && rs[lineStart-1] != '\n' {
		lineStart--
	}
	effHi := hi
	if hasNewline && effHi > lo && rs[effHi-1] == '\n' {
		effHi--
	}

	var out []rune
	out = append(out, rs[:lineStart]...)
	newLo, newHi := lo, hi
	pos := lineStart
	for pos <= n {
		end := pos
		for end < n && rs[end] != '\n' {
			end++
		}
		if outdent {
			rem := 0
			if pos < end && rs[pos] == '\t' {
				rem = 1
			} else {
				for rem < codeBlockTabWidth && pos+rem < end && rs[pos+rem] == ' ' {
					rem++
				}
			}
			if rem > 0 {
				if lo > pos {
					newLo -= min(rem, lo-pos)
				}
				if hi > pos {
					newHi -= min(rem, hi-pos)
				}
			}
			out = append(out, rs[pos+rem:end]...)
		} else {
			for k := 0; k < codeBlockTabWidth; k++ {
				out = append(out, ' ')
			}
			if lo >= pos {
				newLo += codeBlockTabWidth
			}
			if hi >= pos {
				newHi += codeBlockTabWidth
			}
			out = append(out, rs[pos:end]...)
		}
		if end >= n {
			break
		}
		out = append(out, '\n')
		pos = end + 1
		if pos > effHi {
			out = append(out, rs[pos:]...)
			break
		}
	}
	nextText := string(out)
	nextLen := len(out)
	newLo = clampInt(newLo, 0, nextLen)
	newHi = clampInt(newHi, newLo, nextLen)
	if selStart > selEnd {
		return nextText, newHi, newLo
	}
	return nextText, newLo, newHi
}

// focusPendingGrace is how long a requested focus keeps being asked for.
const focusPendingGrace = 300 * time.Millisecond

// applyPendingFocus gives el the focus the session asked for (focusPending).
// The request stays until el really has the focus: the window can be rebuilt
// again before it is laid out, which drops el and its AutoFocus with it, so
// the next build has to ask again. It is given up after focusPendingGrace,
// for a focus that cannot land not to be taken back from elsewhere later.
func (s *Session) applyPendingFocus(el ui.Element) {
	if !s.focusPending {
		s.focusPendingSince = time.Time{}
		return
	}
	done := func() {
		s.focusPending = false
		s.focusPreventScroll = false
		s.focusPendingSince = time.Time{}
	}
	el.AutoFocus(ui.FocusOptions{PreventScroll: s.focusPreventScroll})
	now := ui.Current().Now()
	if s.focusPendingSince.IsZero() {
		s.focusPendingSince = now
	} else if now.Sub(s.focusPendingSince) > focusPendingGrace {
		done()
		return
	}
	ui.Effect(func() {
		if el.Focused() && s.focusPending {
			done()
		}
	})
}
