package app

import (
	"time"

	"block/internal/editor"
	"block/internal/modals"
	"block/internal/model"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

type edgeFloatSide uint8

const (
	edgeSideNone edgeFloatSide = iota
	edgeSideLeft
	edgeSideRight
)

const (
	edgeFloatDwellDuration = theme.EdgeFloatDwellMs * time.Millisecond
	edgeFloatLeaveDuration = theme.EdgeFloatLeaveMs * time.Millisecond
	outlineEdgeCooldownDur = theme.OutlineEdgeCooldownMs * time.Millisecond
	glassDrawerTop         = theme.GlassCapsuleHeight + 2*theme.GlassShellPad
)

// EdgeFloatController drives the left/right window-edge hot-zones,
// left-edge dwell summoning with outline-hover priority, instant right-edge summoning,
// rounded Ocean Paper floating Sidebar / AI cards, and handle-safe editor insets.
type EdgeFloatController struct {
	active                   edgeFloatSide
	leaveStart               time.Time
	leftDwellStart           time.Time
	leftPull                 sidebarPull
	leftOutlineCooldownUntil time.Time
	leftOutlineHovered       bool
	suppressLeftUntilLeave   bool
	suppressRightUntilLeave  bool
	openDocRev               uint64
	primaryDown              bool
	pressedInCard            bool
	cardHovered              bool
	leftZoneHovered          bool
	rightZoneHovered         bool
	openedWithoutHover       bool
	leftCardHandle           ui.Handle
	rightCardHandle          ui.Handle
}

func leftEdgeHotZoneContainsX(x float32, glassShell bool) bool {
	if glassShell {
		pad := theme.GlassShellPad
		return x >= -pad && x <= -pad+theme.EdgeHotZoneGlassWidth
	}
	return x >= 0 && x <= theme.EdgeHotZoneLeftSolid
}

// LeftOpen reports whether the left floating sidebar card is currently open.
func (ef *EdgeFloatController) LeftOpen() bool {
	return ef.active == edgeSideLeft
}

// RightOpen reports whether the right floating AI card is currently open.
func (ef *EdgeFloatController) RightOpen() bool {
	return ef.active == edgeSideRight
}

// DismissAll closes any open floating edge card immediately.
func (ef *EdgeFloatController) DismissAll(w *Workspace) {
	if ef.active == edgeSideNone {
		return
	}
	ef.closeSide(w, ef.active, false)
}

// DismissRightWithCooldown closes the right floating AI card and suppresses hover
// re-opening until the pointer leaves the right edge zone.
func (ef *EdgeFloatController) DismissRightWithCooldown(w *Workspace) {
	if ef.active == edgeSideRight {
		ef.closeSide(w, edgeSideRight, true)
	}
}

func (ef *EdgeFloatController) openSide(side edgeFloatSide, sess *editor.Session, fromHover bool) {
	ef.active = side
	ef.leaveStart = time.Time{}
	if side == edgeSideLeft {
		ef.leftDwellStart = time.Time{}
	}
	ef.openedWithoutHover = !fromHover
	if sess != nil {
		ef.openDocRev = sess.DocRevision()
	}
}

func (ef *EdgeFloatController) closeSide(w *Workspace, side edgeFloatSide, suppressUntilLeave bool) {
	if side == edgeSideLeft {
		ef.leftDwellStart = time.Time{}
		if w != nil && w.sidebarUI != nil {
			w.sidebarUI.ClosePopups()
		}
		if suppressUntilLeave {
			ef.suppressLeftUntilLeave = true
		}
	}
	if side == edgeSideRight {
		if w != nil && w.ai != nil {
			w.ai.CloseTransientPopups()
		}
		if suppressUntilLeave {
			ef.suppressRightUntilLeave = true
		}
	}
	if ef.active == side {
		ef.active = edgeSideNone
		ef.cardHovered = false
		ef.openedWithoutHover = false
	}
	ef.leaveStart = time.Time{}
}

func (ef *EdgeFloatController) cardWidths(vpW float32, w *Workspace) (leftW, rightW float32) {
	leftW = min(ClampSidebarWidth(w.sidebarWidth), max(vpW-40, 1))
	rightW = min(ClampChatWidth(w.ai.PanelWidth()), max(vpW-40, 1))
	return leftW, rightW
}

func (ef *EdgeFloatController) isPointInsideOpenCard(px, bodyW, inset, leftCardW, rightCardW float32) bool {
	switch ef.active {
	case edgeSideLeft:
		return px <= inset+leftCardW+theme.EdgeFloatHoverBuffer
	case edgeSideRight:
		return px >= bodyW-inset-rightCardW-theme.EdgeFloatHoverBuffer
	default:
		return false
	}
}

// PrepareFrame validates active edge-float state against current workspace layout,
// handles Escape dismissal and auto-collapse on editor typing / block dragging,
// and returns the target handle-safe left/right insets for the active editor session.
func (ef *EdgeFloatController) PrepareFrame(
	c *ui.Context,
	w *Workspace,
	vpW float32,
	layout ShellLayout,
	inSettings bool,
	aiImmersive bool,
	activeSess *editor.Session,
) (canLeft, canRight bool, leftInset, rightInset float32) {
	blocked := aiImmersive || w.IsPageHistoryOpen() || w.exportCtrl.IsOpen() || w.modals.HasActiveModal()
	// A manually collapsed sidebar and one that yielded to the editor share the same edge preview.
	canLeft = !blocked && !layout.SidebarDocked && !layout.SidebarDrawer
	canRight = !blocked && !inSettings && w.ai.IsOpen() && !layout.ChatDocked

	if ef.active == edgeSideLeft && !canLeft {
		ef.closeSide(w, edgeSideLeft, false)
	}
	if ef.active == edgeSideRight && !canRight {
		ef.closeSide(w, edgeSideRight, false)
	}

	// Escape closes an open floating edge card when no inner menu/popover or active MindMap/outline owns Escape.
	noteEditorLive := activeSess != nil && w.ActiveSurface() == nil && !w.noteSourceActive(w.ActiveNotePath())
	mindMapOwnsEsc := noteEditorLive && (activeSess.HasOverlayInputFocused(c) || activeSess.HasMindMapEscapeOwner(c) || activeSess.HasOutlineOverlayOpen())
	if ef.active != edgeSideNone && !w.sidebarUI.OwnsEscape(c) && !w.ai.HasActiveOverlay() && !mindMapOwnsEsc {
		if c.Shortcut(0, ui.KeyEscape) {
			ef.closeSide(w, ef.active, true)
			c.Invalidate()
		}
	}

	// Starting a block drag or typing directly in the editor smoothly tucks away the floating card.
	if ef.active != edgeSideNone && activeSess != nil {
		if activeSess.IsDraggingBlock() {
			ef.closeSide(w, ef.active, false)
			c.Invalidate()
		} else if curRev := activeSess.DocRevision(); curRev != ef.openDocRev {
			cardFocused := (ef.active == edgeSideLeft && ef.leftCardHandle.FocusWithin(c)) ||
				(ef.active == edgeSideRight && ef.rightCardHandle.FocusWithin(c))
			// Background reloads, AI edits and tab switches also move the revision; only typing dismisses.
			if cardFocused || !activeSess.HasFocus(c) {
				ef.openDocRev = curRev
			} else {
				ef.closeSide(w, ef.active, false)
				c.Invalidate()
			}
		}
	}

	// Keep the block handles clear of the edge pull without reflowing the
	// editor when the drawer opens or closes.
	if (canLeft || layout.SidebarDrawer) && activeSess != nil {
		naturalMargin := (layout.MainWidth - activeSess.OuterFlowWidth()) * 0.5
		if naturalMargin < theme.EdgeFloatSafeClear {
			leftInset = theme.EdgeFloatSafeClear
		}
	}

	if canRight && activeSess != nil {
		remW := layout.MainWidth - leftInset
		naturalRight := (remW - activeSess.OuterFlowWidth()) * 0.5
		if naturalRight < theme.EdgeFloatSafeClear {
			rightInset = theme.EdgeFloatSafeClear
		}
	}

	return canLeft, canRight, leftInset, rightInset
}

// RenderBodyOverlays tracks edge dwell / leave timing on the workspace split body
// and renders the rounded floating Sidebar / AI cards and the right edge hot-zone.
func (ef *EdgeFloatController) RenderBodyOverlays(
	c *ui.Context,
	body ui.Element,
	w *Workspace,
	vpW float32,
	inSettings bool,
	canLeft, canRight bool,
	stSnap model.AppState,
	activeNB string,
	notebooks []string,
	entries []model.FileEntry,
	activeTab string,
	activeSess *editor.Session,
	fileIcons workspaceFileIcons,
) {
	if !canRight {
		ef.rightZoneHovered = false
		if !canLeft {
			return
		}
	}

	if !c.WindowActive() {
		ef.primaryDown = false
		ef.pressedInCard = false
	}

	leftCardW, rightCardW := ef.cardWidths(vpW, w)
	glassShell := theme.GlassShellEnabled()
	bodyW, cardInset, cardTop := vpW, theme.EdgeFloatInset, float32(0)
	if glassShell {
		bodyW -= 2 * theme.GlassShellPad
		cardInset, cardTop = 0, glassDrawerTop
	}

	body.ObserveInput(func(ev ui.InputEvent) {
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button == 0 {
				ef.primaryDown = true
				ef.pressedInCard = (!glassShell || ev.Y >= cardTop) && ef.isPointInsideOpenCard(ev.X, bodyW, cardInset, leftCardW, rightCardW)
				if ef.active != edgeSideNone && !ef.pressedInCard &&
					!w.sidebarUI.HasActiveOverlay() && !w.ai.HasActiveOverlay() {
					inLeftStrip := canLeft && leftEdgeHotZoneContainsX(ev.X, glassShell)
					inRightStrip := canRight && ev.X >= bodyW-theme.EdgeHotZoneWidth
					if !inLeftStrip && !inRightStrip {
						ef.closeSide(w, ef.active, false)
						c.Invalidate()
					}
				}
			}
		case ui.InputPointerUp:
			if ev.Button == 0 || ev.Canceled {
				ef.primaryDown = false
				ef.pressedInCard = false
			}
		}
	})

	now := c.Now()
	var px, py float32
	var over, inVertBounds bool
	// Only track full-body pointer position while a floating card is open.
	// Calling body.PointerPosition() sets flagTrackPointer on the workspace root,
	// forcing a full-window Metal redraw on every pixel of pointer movement.
	if ef.active != edgeSideNone {
		px, py, over = body.PointerPosition()
		bodyH := body.Bounds().H
		inVertBounds = over && py >= 0 && (bodyH <= 0 || py <= bodyH)
	}

	editorBusy := activeSess != nil && activeSess.IsBusyForEdgeFloat()
	editorScrolling := activeSess != nil && activeSess.IsScrollingRecently(now)

	renderRightZone := func() {
		if canRight {
			prevHover := ef.rightZoneHovered
			rightZone := renderEdgeHotZone(
				c,
				"edge-hotzone-right",
				true,
				theme.Tr("贴边展开 AI 面板", "Show AI panel at edge"),
				func() {
					if ef.active == edgeSideRight {
						ef.closeSide(w, edgeSideRight, true)
					} else {
						ef.openSide(edgeSideRight, activeSess, true)
					}
					c.Invalidate()
				},
			)
			ef.rightZoneHovered = rightZone.Hovered()
			if ef.rightZoneHovered && !prevHover && ef.active != edgeSideRight &&
				!ef.suppressRightUntilLeave && !ef.primaryDown && !editorBusy && !editorScrolling {
				ef.openSide(edgeSideRight, activeSess, true)
				c.Invalidate()
			}
		}
	}

	// When no card is open, render the right hot-zone before the floating
	// cards without attaching flagTrackPointer to the full workspace body.
	rightZoneRendered := false
	if ef.active == edgeSideNone {
		renderRightZone()
		rightZoneRendered = true
	}

	inRightZone := canRight && ((inVertBounds && px >= bodyW-theme.EdgeHotZoneWidth && px <= bodyW) || ef.rightZoneHovered)

	if !inRightZone {
		ef.suppressRightUntilLeave = false
	}

	// Right-edge summoning remains instant.
	if inRightZone && ef.active != edgeSideRight && !ef.suppressRightUntilLeave && !ef.primaryDown && !editorBusy && !editorScrolling {
		ef.openSide(edgeSideRight, activeSess, true)
		c.Invalidate()
	}

	// Active card hold and leave grace.
	switch ef.active {
	case edgeSideLeft:
		inCardCorridor := (inVertBounds && px <= cardInset+leftCardW+theme.EdgeFloatHoverBuffer) || ef.cardHovered || ef.leftZoneHovered
		if inCardCorridor {
			ef.openedWithoutHover = false
		}
		hold := inCardCorridor ||
			(ef.openedWithoutHover && !inVertBounds) ||
			w.sidebarUI.HasActiveOverlay() ||
			ef.leftCardHandle.FocusWithin(c) ||
			(ef.primaryDown && ef.pressedInCard)
		if hold {
			ef.leaveStart = time.Time{}
		} else {
			if ef.leaveStart.IsZero() {
				ef.leaveStart = now
			}
			elapsed := now.Sub(ef.leaveStart)
			if elapsed >= edgeFloatLeaveDuration {
				ef.closeSide(w, edgeSideLeft, false)
				c.Invalidate()
			} else {
				c.After(edgeFloatLeaveDuration - elapsed + 5*time.Millisecond)
			}
		}
	case edgeSideRight:
		inCardCorridor := (inVertBounds && px >= bodyW-cardInset-rightCardW-theme.EdgeFloatHoverBuffer) || ef.cardHovered || ef.rightZoneHovered
		if inCardCorridor {
			ef.openedWithoutHover = false
		}
		hold := inCardCorridor ||
			(ef.openedWithoutHover && !inVertBounds) ||
			w.ai.HasActiveOverlay() ||
			ef.rightCardHandle.FocusWithin(c) ||
			(ef.primaryDown && ef.pressedInCard)
		if hold {
			ef.leaveStart = time.Time{}
		} else {
			if ef.leaveStart.IsZero() {
				ef.leaveStart = now
			}
			elapsed := now.Sub(ef.leaveStart)
			if elapsed >= edgeFloatLeaveDuration {
				ef.closeSide(w, edgeSideRight, false)
				c.Invalidate()
			} else {
				c.After(edgeFloatLeaveDuration - elapsed + 5*time.Millisecond)
			}
		}
	}

	pal := theme.Ocean()
	efPal := pal.EdgeFloat()
	ef.cardHovered = false

	// Floating left sidebar.
	if canLeft && ef.active == edgeSideLeft {
		c.Key("edge-float-sidebar")
		cardBox := ui.Row(c).Absolute().
			Left(cardInset).Top(cardTop).Bottom(cardInset).
			Width(leftCardW).
			Bind(&ef.leftCardHandle)
		if inSettings {
			cardBox.TransformOrigin(0.10, 0).Transition(bui.SettingsDrawerGenieTransition())
		} else if ef.leftPull.enabled {
			cardBox.Transition(sidebarPullTransition())
		} else {
			cardBox.Transition(bui.EdgeFloatCardTransition(false))
		}
		var card ui.Element
		if glassShell {
			card = bui.FloatingSurface(cardBox, bui.FloatingDrawer)
		} else {
			cardBox.Radius(theme.RadiusLG).Clip().Background(pal.Sidebar).Border(1, efPal.CardBorder)
			card = bui.Elevate(cardBox, theme.ElevationDrawer)
		}
		ef.cardHovered = card.Hovered()
		bui.Probe(card, "edge-float-sidebar")
		card.Children(func() {
			if inSettings {
				w.modals.RenderSettingsSidebar(c, true, func() {
					ef.closeSide(w, edgeSideLeft, false)
					w.triggerSidebarExpandCue()
				})
			} else {
				w.renderFloatingSidebarCard(c, leftCardW, stSnap, activeNB, notebooks, entries, activeTab, fileIcons)
			}
		})
		if !inSettings && w.sidebarUI != nil && w.sidebarUI.FileDragOver {
			ef.cardHovered = true
		}
	}

	// Floating right AI card.
	if canRight && ef.active == edgeSideRight {
		c.Key("edge-float-ai")
		aiBox := ui.Column(c).Absolute().
			Right(cardInset).Top(cardTop).Bottom(cardInset).
			Width(rightCardW).
			Bind(&ef.rightCardHandle).
			Transition(bui.EdgeFloatCardTransition(true))
		var card ui.Element
		if glassShell {
			card = bui.FloatingSurface(aiBox, bui.FloatingDrawer)
		} else {
			aiBox.Radius(theme.RadiusLG).Clip().Background(pal.Paper).Border(1, efPal.CardBorder)
			card = bui.Elevate(aiBox, theme.ElevationDrawer)
		}
		ef.cardHovered = card.Hovered()
		bui.Probe(card, "edge-float-ai")
		card.Children(func() {
			w.ai.SetRenderWidth(rightCardW)
			w.ai.RenderPanel(c)
		})
	}

	// Keep the right hot-zone above the open card.
	if !rightZoneRendered {
		renderRightZone()
	}
}

// The closed editor exposes the whole pull. Keep only the narrow edge
// sensor over an open drawer so the first row and disclosure buttons work.
func (ef *EdgeFloatController) renderLeftEdge(c *ui.Context, root ui.Element, w *Workspace, canLeft, drawer bool, sess *editor.Session, vpW, textLeft float32) {
	if !canLeft {
		ef.leftZoneHovered = false
		ef.leftDwellStart = time.Time{}
		ef.leftPull = sidebarPull{}
		ef.leftOutlineHovered = false
		ef.leftOutlineCooldownUntil = time.Time{}
		ef.suppressLeftUntilLeave = false
		if drawer {
			renderEdgeHotZone(c, "edge-hotzone-left", false, theme.Tr("收起侧栏", "Collapse sidebar"), func() {
				w.ToggleSidebar(vpW)
			})
		}
		return
	}
	zone := renderEdgeHotZone(c, "edge-hotzone-left", false, theme.Tr("贴边展开侧栏", "Show sidebar at edge"), func() {
		if ef.LeftOpen() {
			ef.closeSide(w, edgeSideLeft, true)
		} else {
			ef.openSide(edgeSideLeft, sess, true)
		}
		c.Invalidate()
	})
	animated := textLeft > 0 && !c.Preferences().ReduceMotion
	if animated && !ef.LeftOpen() {
		zone.Width(sidebarPullReach)
		if theme.GlassShellEnabled() {
			zone.HitTest(func(x, y float32, r ui.Rect) bool {
				return x-r.X < theme.EdgeHotZoneGlassWidth || y-r.Y >= glassDrawerTop
			})
		}
	}
	// Body overlays checked the card corridor before the root was built.
	if hovered := zone.Hovered(); hovered != ef.leftZoneHovered {
		ef.leftZoneHovered = hovered
		if ef.LeftOpen() {
			c.Invalidate()
		}
	}
	if ef.suppressLeftUntilLeave && !ef.leftZoneHovered {
		// On Escape, Hovered still describes the previous narrow sensor.
		x, y, _ := zone.PointerPosition()
		ef.suppressLeftUntilLeave = animated && x >= 0 && x < sidebarPullReach && y >= 0 && y < zone.Bounds().H
	}

	now := c.Now()
	disabled := !c.WindowActive() || ef.suppressLeftUntilLeave || bui.PrimaryPointerDown(c) || (sess != nil && sess.IsBusyForEdgeFloat())
	outline := sess != nil && sess.IsOutlineHovered()
	if ef.leftOutlineHovered && !outline {
		ef.leftOutlineCooldownUntil = now.Add(outlineEdgeCooldownDur)
	}
	ef.leftOutlineHovered = outline
	cooling := outline || now.Before(ef.leftOutlineCooldownUntil)
	near := ef.updateLeftPull(c, root, zone, textLeft, animated, disabled || cooling)
	if cooling && !outline && (near || ef.leftZoneHovered) {
		c.After(ef.leftOutlineCooldownUntil.Sub(now))
	}
	if !ef.leftZoneHovered || ef.LeftOpen() || disabled || cooling {
		ef.leftDwellStart = time.Time{}
		return
	}
	if ef.leftDwellStart.IsZero() {
		ef.leftDwellStart = now
	}
	// Guard against a quick pass without waiting for the visual spring to settle.
	dwell := edgeFloatDwellDuration
	if animated {
		dwell = 120 * time.Millisecond
	}
	wait := dwell - now.Sub(ef.leftDwellStart)
	if wait > 0 {
		c.After(wait)
		return
	}
	ef.openSide(edgeSideLeft, sess, true)
	c.Invalidate()
}

// renderEdgeHotZone is the invisible window-edge sensor that summons a
// floating card; it draws nothing so the edge stays clean.
func renderEdgeHotZone(c *ui.Context, zoneID string, rightEdge bool, label string, onClick func()) ui.Element {
	zone := ui.ButtonBase(c.Key(zoneID)).Absolute().Cursor(ui.CursorPointer).KeepFocus().Label(label)
	if rightEdge {
		pad := float32(0)
		if theme.GlassShellEnabled() {
			pad = theme.GlassShellPad
		}
		zone.Right(-pad).Top(0).Bottom(0).Width(theme.EdgeHotZoneWidth + pad)
	} else if theme.GlassShellEnabled() {
		zone.Left(0).Top(theme.GlassShellPad).Bottom(theme.GlassShellPad).Width(theme.EdgeHotZoneGlassWidth)
	} else {
		zone.Left(0).Top(TitlebarHeight).Bottom(0).Width(theme.EdgeHotZoneLeftSolid)
	}
	bui.Probe(zone, zoneID)
	if zone.Clicked() && onClick != nil {
		onClick()
	}
	return zone
}

func (w *Workspace) renderFloatingSidebarCard(
	c *ui.Context,
	cardWidth float32,
	stSnap model.AppState,
	activeNB string,
	notebooks []string,
	entries []model.FileEntry,
	activeNote string,
	fileIcons workspaceFileIcons,
) {
	fw := cardWidth
	var deferPopups func(func())
	if theme.GlassShellEnabled() {
		deferPopups = w.deferChromePopup
		w.sidebarPopupsQueued = true
	}
	hideNonMD := true
	if stSnap.HideNonMarkdownFiles != nil {
		hideNonMD = *stSnap.HideNonMarkdownFiles
	}
	hideAssets := true
	if stSnap.HideAssetsFolder != nil {
		hideAssets = *stSnap.HideAssetsFolder
	}
	RenderSidebar(c, SidebarProps{
		DeferPopups:       deferPopups,
		State:             w.sidebarUI,
		Width:             &fw,
		FloatingCard:      true,
		Glass:             stSnap.WindowGlassOn(),
		ActiveNotebook:    activeNB,
		Notebooks:         notebooks,
		Entries:           entries,
		ActiveNote:        activeNote,
		SettingsOpen:      w.modals.IsSettingsOpen(),
		SearchOpen:        w.modals.IsSearchOpen(),
		SortMode:          stSnap.TreeSort,
		HideNonMarkdown:   hideNonMD,
		HideAssets:        hideAssets,
		ShowHiddenFiles:   stSnap.ShowHiddenFiles,
		ShortcutSearch:    modals.EffectiveShortcut(stSnap, "search"),
		ShortcutNewFolder: "cmd-shift-n",
		ShortcutNewNote:   w.shortcutForSidebar(stSnap),
		OnOpenSearch: func() {
			w.edgeFloat.DismissAll(w)
			w.modals.OpenSearch(false)
		},
		OnSetSortMode: func(mode model.TreeSortMode) {
			if w.modals.OnStateChanged != nil {
				w.modals.OnStateChanged(func(s *model.AppState) {
					s.TreeSort = mode
				})
			}
		},
		OnToggleShowNonMD: func() {
			if w.modals.OnStateChanged != nil {
				w.modals.OnStateChanged(func(s *model.AppState) {
					cur := true
					if s.HideNonMarkdownFiles != nil {
						cur = *s.HideNonMarkdownFiles
					}
					next := !cur
					s.HideNonMarkdownFiles = &next
				})
			}
		},
		OnToggleShowHiddenFiles: func() {
			if w.modals.OnStateChanged != nil {
				w.modals.OnStateChanged(func(s *model.AppState) {
					s.ShowHiddenFiles = !s.ShowHiddenFiles
				})
			}
		},
		OnToggleShowAssets: func() {
			if w.modals.OnStateChanged != nil {
				w.modals.OnStateChanged(func(s *model.AppState) {
					cur := true
					if s.HideAssetsFolder != nil {
						cur = *s.HideAssetsFolder
					}
					next := !cur
					s.HideAssetsFolder = &next
				})
			}
		},
		OnNewFolder: func() {
			_, _ = w.CreateNewFolder()
		},
		OnNewFolderIn: func(dir string) {
			_, _ = w.CreateNewFolderIn(dir)
		},
		OnNewNote: func() {
			_, _ = w.CreateNewNote()
		},
		OnNewNoteIn: func(dir string) {
			_, _ = w.CreateNewNoteIn(dir)
		},
		OnOpenNote: func(path string, inNewTab bool) {
			if !inNewTab {
				w.edgeFloat.DismissAll(w)
			}
			_ = w.openNoteInternal(path, inNewTab, true, 0)
		},
		OnPrefetchNote:       w.PrefetchNote,
		OnOpenInDefaultApp:   w.openInDefaultApp,
		OnOpenNotesInNewTabs: w.OpenNotesInNewTabs,
		OnRenameItem:         w.finishSidebarRename,
		OnMoveItem: func(srcPath, dstDir string) {
			_, _ = w.MoveWorkspaceItem(srcPath, dstDir)
		},
		OnMoveItems: func(srcPaths []string, dstDir string) {
			_, _ = w.MoveWorkspaceItems(srcPaths, dstDir)
		},
		OnCopyItems: func(srcPaths []string, dstDir string) {
			_, _ = w.CopyWorkspaceItems(srcPaths, dstDir)
		},
		OnDuplicateItems: func(srcPaths []string) {
			_, _ = w.DuplicateWorkspaceItems(srcPaths)
		},
		OnPlaceItems:       w.PlaceItems,
		OnReorderNotebooks: w.ReorderNotebooks,
		OnTrashItem: func(path string) {
			_ = w.TrashWorkspaceItem(path)
		},
		OnTrashItems: func(paths []string) {
			_ = w.TrashWorkspaceItems(paths)
		},
		OnUndoTrash: w.UndoLastTrashShortcut,
		OnNotify: func(msg string) {
			w.notify(msg, "info")
		},
		OnRevealItem: func(path string) {
			w.revealInShell(path)
		},
		OnSwitchNotebook: func(root string) {
			_ = w.SetNotebook(root)
		},
		OnForgetNotebook: w.ForgetNotebook,
		OnChooseNotebook: w.ChooseNotebookDialog,
		OnDropFiles: func() func([]string) {
			if w.acceptsWorkspaceFileDrop() {
				return w.handleSidebarFileDrop
			}
			return nil
		}(),
		RequestRedraw: w.RequestRedraw,
		OnOpenSettings: func() {
			w.edgeFloat.DismissAll(w)
			w.OpenSettings("appearance")
		},
		FileBadges:           w.pluginSidebarFileBadges(activeNB),
		FileIcons:            fileIcons.files,
		NotebookIcons:        fileIcons.notebooks,
		FileIconPack:         fileIcons.pack,
		OnSetFileIcon:        w.onSetSidebarFileIcon,
		OnOpenFolder:         w.onPluginFolderOpen,
		PluginContextMenu:    w.pluginSidebarMenuItems(),
		OnPluginContextMenu:  w.onPluginSidebarMenuItem,
		RenderPluginSections: w.renderPluginSidebarSections,
	})
}
