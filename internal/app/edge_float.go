package app

import (
	"time"

	"block/internal/editor"
	"block/internal/modals"
	"block/internal/model"
	"block/internal/theme"
	blockui "block/internal/ui"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type edgeFloatSide uint8

const (
	edgeSideNone edgeFloatSide = iota
	edgeSideLeft
	edgeSideRight
)

const (
	edgeFloatLeaveDuration = theme.EdgeFloatLeaveMs * time.Millisecond
	glassDrawerTop         = theme.GlassCapsuleHeight + 2*theme.GlassShellPad
)

// EdgeFloatController drives Scheme A's colored left/right window-edge hot-zones,
// instant hover summoning, rounded Ocean Paper floating Sidebar / AI cards, and
// synchronized handle-safe editor insets so block handles are never occluded.
type EdgeFloatController struct {
	active                  edgeFloatSide
	leaveStart              time.Time
	suppressLeftUntilLeave  bool
	suppressRightUntilLeave bool
	openDocRev              uint64
	primaryDown             bool
	pressedInCard           bool
	cardHovered             bool
	leftZoneHovered         bool
	rightZoneHovered        bool
	openedWithoutHover      bool
	pointerX                float32
	pointerY                float32
	pointerOver             bool
	leftCardHandle          ui.Element
	rightCardHandle         ui.Element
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
	ef.openedWithoutHover = !fromHover
	if sess != nil {
		ef.openDocRev = sess.DocRevision()
	}
}

func (ef *EdgeFloatController) closeSide(w *Workspace, side edgeFloatSide, suppressUntilLeave bool) {
	if side == edgeSideLeft {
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
	leftW = min(ClampSidebarWidth(w.sidebarWidth), max(vpW-40, SidebarMinW))
	rightW = min(ClampChatWidth(w.ai.PanelWidth()), max(vpW-40, ChatMinW))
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

	w *Workspace,
	vpW float32,
	layout ShellLayout,
	inSettings bool,
	aiImmersive bool,
	activeSess *editor.Session,
) (canLeft, canRight bool, leftInset, rightInset float32) {
	blocked := aiImmersive || w.IsPageHistoryOpen() || w.exportCtrl.IsOpen() || w.modals.HasActiveModal()
	canLeft = !blocked && layout.SidebarYielded && !layout.SidebarDrawer
	canRight = !blocked && !inSettings && w.ai.IsOpen() && !layout.ChatDocked

	if ef.active == edgeSideLeft && !canLeft {
		ef.closeSide(w, edgeSideLeft, false)
	}
	if ef.active == edgeSideRight && !canRight {
		ef.closeSide(w, edgeSideRight, false)
	}

	// Escape closes an open floating edge card when no inner menu/popover or active MindMap/outline owns Escape.
	noteEditorLive := activeSess != nil && w.ActiveSurface() == nil && !w.noteSourceActive(w.ActiveNotePath())
	mindMapOwnsEsc := noteEditorLive && (activeSess.HasAnnotationInputFocused() || activeSess.HasMindMapEscapeOwner() || activeSess.HasOutlineOverlayOpen())
	if ef.active != edgeSideNone && !w.sidebarUI.OwnsEscape() && !w.ai.HasActiveOverlay() && !mindMapOwnsEsc {
		ui.Shortcut(0, ui.KeyEscape, func() {
			ef.closeSide(w, ef.active, true)
			blockui.Invalidate()
		})
	}

	// Starting a block drag or typing directly in the editor smoothly tucks away the floating card.
	if ef.active != edgeSideNone && activeSess != nil {
		if activeSess.IsDraggingBlock() {
			ef.closeSide(w, ef.active, false)
			blockui.Invalidate()
		} else if curRev := activeSess.DocRevision(); curRev != ef.openDocRev {
			cardFocused := (ef.active == edgeSideLeft && ef.leftCardHandle.FocusWithin()) ||
				(ef.active == edgeSideRight && ef.rightCardHandle.FocusWithin())
			// Background reloads, AI edits and tab switches also move the revision; only typing dismisses.
			if cardFocused || !activeSess.HasFocus() {
				ef.openDocRev = curRev
			} else {
				ef.closeSide(w, ef.active, false)
				blockui.Invalidate()
			}
		}
	}

	// Pure floating overlay: opening or closing an edge card never pushes or reflows
	// the main editor column; only keep a static 10px edge clearance when a yielded panel
	// exposes an edge hot-zone so the 54px block-handle gutter never overlaps the 8px hot-zone.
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
// and renders the rounded floating Sidebar / AI cards plus the left/right colored edge hot-zones.
func (ef *EdgeFloatController) RenderBodyOverlays(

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
) {
	c := ui.Current()
	if !canLeft && !canRight {
		ef.leftZoneHovered = false
		ef.rightZoneHovered = false
		return
	}
	if !canLeft {
		ef.leftZoneHovered = false
	}
	if !canRight {
		ef.rightZoneHovered = false
	}

	if !c.WindowActive().Peek() {
		ef.primaryDown = false
		ef.pressedInCard = false
	}
	ui.Watch(c.WindowActive().Get, func(active, _ bool) {
		if !active {
			ef.primaryDown = false
			ef.pressedInCard = false
		}
	})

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
					inLeftStrip := canLeft && ev.X <= theme.EdgeHotZoneWidth
					inRightStrip := canRight && ev.X >= bodyW-theme.EdgeHotZoneWidth
					if !inLeftStrip && !inRightStrip {
						ef.closeSide(w, ef.active, false)
						blockui.Invalidate()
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
	if ef.active != edgeSideNone {
		body.OnPointerMove(func(x, y float32) {
			ef.pointerX = x
			ef.pointerY = y
			ef.pointerOver = true
		})
		body.OnHover(func(in bool) {
			if !in && ef.pointerOver {
				ef.pointerOver = false
				blockui.Invalidate()
			}
		})
		px, py, over = ef.pointerX, ef.pointerY, ef.pointerOver
		bodyH := body.Bounds().H
		inVertBounds = over && py >= 0 && (bodyH <= 0 || py <= bodyH)
	}

	editorBusy := activeSess != nil && activeSess.IsBusyForEdgeFloat()
	editorScrolling := activeSess != nil && activeSess.IsScrollingRecently(now)

	renderHotZones := func() {
		if canLeft {
			renderEdgeHotZone(
				"edge-hotzone-left",
				false,
				theme.Tr("贴边唤出浮动侧栏", "Float Sidebar"),
				func(in bool) {
					prevHover := ef.leftZoneHovered
					prevActive := ef.active
					ef.leftZoneHovered = in
					if !in {
						ef.suppressLeftUntilLeave = false
					} else if !prevHover && ef.active != edgeSideLeft &&
						!ef.suppressLeftUntilLeave && !ef.primaryDown && !editorBusy {
						ef.openSide(edgeSideLeft, activeSess, true)
					}
					if ef.active != prevActive {
						blockui.Invalidate()
					}
				},
				func() {
					if ef.active == edgeSideLeft {
						ef.closeSide(w, edgeSideLeft, true)
					} else {
						ef.openSide(edgeSideLeft, activeSess, true)
					}
					blockui.Invalidate()
				},
			)
		}

		if canRight {
			renderEdgeHotZone(
				"edge-hotzone-right",
				true,
				theme.Tr("贴边唤出浮动 AI", "Float AI Panel"),
				func(in bool) {
					prevHover := ef.rightZoneHovered
					prevActive := ef.active
					ef.rightZoneHovered = in
					if !in {
						ef.suppressRightUntilLeave = false
					} else if !prevHover && ef.active != edgeSideRight &&
						!ef.suppressRightUntilLeave && !ef.primaryDown && !editorBusy && !editorScrolling {
						ef.openSide(edgeSideRight, activeSess, true)
					}
					if ef.active != prevActive {
						blockui.Invalidate()
					}
				},
				func() {
					if ef.active == edgeSideRight {
						ef.closeSide(w, edgeSideRight, true)
					} else {
						ef.openSide(edgeSideRight, activeSess, true)
					}
					blockui.Invalidate()
				},
			)
		}
	}

	hotZonesRendered := false
	if ef.active == edgeSideNone {
		renderHotZones()
		hotZonesRendered = true
	}

	inLeftZone := canLeft && ((inVertBounds && px >= 0 && px <= theme.EdgeHotZoneWidth) || ef.leftZoneHovered)
	inRightZone := canRight && ((inVertBounds && px >= bodyW-theme.EdgeHotZoneWidth && px <= bodyW) || ef.rightZoneHovered)

	if !inLeftZone {
		ef.suppressLeftUntilLeave = false
	}
	if !inRightZone {
		ef.suppressRightUntilLeave = false
	}

	// 1. Instant edge hover summoning (opens floating card as soon as pointer enters outer strip).
	switch {
	case inLeftZone && ef.active != edgeSideLeft && !ef.suppressLeftUntilLeave && !ef.primaryDown && !editorBusy:
		ef.openSide(edgeSideLeft, activeSess, true)
		blockui.Invalidate()
	case inRightZone && ef.active != edgeSideRight && !ef.suppressRightUntilLeave && !ef.primaryDown && !editorBusy && !editorScrolling:
		ef.openSide(edgeSideRight, activeSess, true)
		blockui.Invalidate()
	}

	// 2. Active card hold / 160ms leave-grace state machine.
	switch ef.active {
	case edgeSideLeft:
		inCardCorridor := (inVertBounds && px <= cardInset+leftCardW+theme.EdgeFloatHoverBuffer) || ef.cardHovered || ef.leftZoneHovered
		if inCardCorridor {
			ef.openedWithoutHover = false
		}
		hold := inCardCorridor ||
			(ef.openedWithoutHover && !inVertBounds) ||
			w.sidebarUI.HasActiveOverlay() ||
			ef.leftCardHandle.FocusWithin() ||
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
				blockui.Invalidate()
			} else {
				blockui.ScheduleInvalidate(edgeFloatLeaveDuration - elapsed + 5*time.Millisecond)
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
			ef.rightCardHandle.FocusWithin() ||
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
				blockui.Invalidate()
			} else {
				blockui.ScheduleInvalidate(edgeFloatLeaveDuration - elapsed + 5*time.Millisecond)
			}
		}
	}

	pal := theme.Ocean()
	efPal := pal.EdgeFloat()

	// 3. Rounded Floating Left Sidebar Card.
	if canLeft && ef.active == edgeSideLeft {
		cardBox := ui.Row().Key("edge-float-sidebar").Style(style.Position(style.Absolute), style.Left(cardInset), style.Top(cardTop), style.Bottom(cardInset), style.Width(leftCardW)).
			Ref(&ef.leftCardHandle)
		if inSettings {
			cardBox.Style(style.Origin(0.10, 0), blockui.SettingsDrawerGenieTransition())
		} else {
			cardBox.Style(blockui.EdgeFloatCardTransition(false))
		}
		var card ui.Element
		if glassShell {
			card = blockui.FloatingSurface(cardBox, blockui.FloatingDrawer)
		} else {
			cardBox.Style(style.Radius(theme.RadiusLG), style.Overflow(style.Clip), style.Background(pal.Sidebar), style.BorderWidth(1), style.BorderColor(efPal.CardBorder))
			card = blockui.Elevate(cardBox, theme.ElevationDrawer)
		}
		card.OnHover(func(in bool) {
			if ef.cardHovered == in {
				return
			}
			ef.cardHovered = in
			if !blockui.IsScrollingForHover(ui.Element{}) && (in || w.sidebarUI == nil || (!w.sidebarUI.ContextOpen && !w.sidebarUI.SwitcherOpen && !w.sidebarUI.SortFilterOpen && !w.sidebarUI.IconPickerOpen)) {
				blockui.Invalidate()
			}
		})
		card.Children(func() {
			if inSettings {
				w.modals.RenderSettingsSidebar(true, func() {
					ef.closeSide(w, edgeSideLeft, false)
					w.triggerSidebarExpandCue()
				})
			} else {
				w.renderFloatingSidebarCard(leftCardW, stSnap, activeNB, notebooks, entries, activeTab)
			}
		})
		if !inSettings && w.sidebarUI != nil && w.sidebarUI.FileDragOver {
			ef.cardHovered = true
		}
	}

	// 4. Rounded Floating Right AI Card.
	if canRight && ef.active == edgeSideRight {
		aiBox := ui.Column().Key("edge-float-ai").Style(style.Position(style.Absolute), style.Right(cardInset), style.Top(cardTop), style.Bottom(cardInset), style.Width(rightCardW), blockui.EdgeFloatCardTransition(true)).
			Ref(&ef.rightCardHandle)
		var card ui.Element
		if glassShell {
			card = blockui.FloatingSurface(aiBox, blockui.FloatingDrawer)
		} else {
			aiBox.Style(style.Radius(theme.RadiusLG), style.Overflow(style.Clip), style.Background(pal.Paper), style.BorderWidth(1), style.BorderColor(efPal.CardBorder))
			card = blockui.Elevate(aiBox, theme.ElevationDrawer)
		}
		card.OnHover(func(in bool) {
			if ef.cardHovered == in {
				return
			}
			ef.cardHovered = in
			if !blockui.IsScrollingForHover(ui.Element{}) && (in || w.sidebarUI == nil || (!w.sidebarUI.ContextOpen && !w.sidebarUI.SwitcherOpen && !w.sidebarUI.SortFilterOpen && !w.sidebarUI.IconPickerOpen)) {
				blockui.Invalidate()
			}
		})
		card.Children(func() {
			w.ai.SetRenderWidth(rightCardW)
			w.ai.RenderPanel()
		})
	}

	// 5. Invisible Left & Right Edge Hot-Zones (rendered here when a card is open).
	if !hotZonesRendered {
		renderHotZones()
	}
}

// renderEdgeHotZone is the invisible window-edge sensor that summons a
// floating card; it draws nothing so the edge stays clean.
func renderEdgeHotZone(zoneID string, rightEdge bool, label string, onHover func(bool), onClick func()) {
	pad := float32(0)
	if theme.GlassShellEnabled() {
		pad = theme.GlassShellPad
	}
	zone := ui.ButtonBase().Key(zoneID).Style(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Width(theme.EdgeHotZoneWidth+pad), style.Cursor(style.CursorPointer)).KeepFocus().Label(label)
	if rightEdge {
		zone.Style(style.Right(-pad))
	} else {
		zone.Style(style.Left(-pad))
	}
	if onHover != nil {
		zone.OnHover(onHover)
	}
	if onClick != nil {
		zone.OnClick(onClick)
	}
}

func (w *Workspace) renderFloatingSidebarCard(

	cardWidth float32,
	stSnap model.AppState,
	activeNB string,
	notebooks []string,
	entries []model.FileEntry,
	activeNote string,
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
	RenderSidebar(SidebarProps{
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
		OnReorderSibling:   w.ReorderSibling,
		OnReorderSiblings:  w.ReorderSiblings,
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
		FileIcons:            w.pluginSidebarFileIcons(activeNB),
		FileIconPack:         w.pluginSidebarFileIconPack(),
		OnSetFileIcon:        w.onSetSidebarFileIcon,
		PluginContextMenu:    w.pluginSidebarMenuItems(),
		OnPluginContextMenu:  w.onPluginSidebarMenuItem,
		RenderPluginSections: w.renderPluginSidebarSections,
	})
}
