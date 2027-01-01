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
	edgeFloatDwellDuration  = theme.EdgeFloatDwellMs * time.Millisecond
	edgeFloatLeaveDuration  = theme.EdgeFloatLeaveMs * time.Millisecond
	outlineEdgeCooldownDur  = theme.OutlineEdgeCooldownMs * time.Millisecond
	glassDrawerTop          = theme.GlassCapsuleHeight + 2*theme.GlassShellPad
)

var edgeDwellCueAnim = ui.Animation{
	Duration: theme.EdgeFloatDwellMs * time.Millisecond,
	Ease:     ui.CubicBezier(0.2, 0.8, 0.25, 1),
}

// EdgeFloatController drives Scheme A's left/right window-edge hot-zones,
// left-edge dwell summoning with outline-hover priority, instant right-edge summoning,
// rounded Ocean Paper floating Sidebar / AI cards, and handle-safe editor insets.
type EdgeFloatController struct {
	active                   edgeFloatSide
	leaveStart               time.Time
	leftDwellStart           time.Time
	leftOutlineCooldownUntil time.Time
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
	if !canLeft && !canRight {
		ef.leftZoneHovered = false
		ef.rightZoneHovered = false
		ef.leftDwellStart = time.Time{}
		return
	}
	if !canLeft {
		ef.leftZoneHovered = false
		ef.leftDwellStart = time.Time{}
	}
	if !canRight {
		ef.rightZoneHovered = false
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
	outlineActive := activeSess != nil && activeSess.IsOutlineHovered()
	if outlineActive {
		ef.leftOutlineCooldownUntil = now.Add(outlineEdgeCooldownDur)
	}
	leftOutlineBlocked := outlineActive || (!ef.leftOutlineCooldownUntil.IsZero() && now.Before(ef.leftOutlineCooldownUntil))
	if !ef.leftOutlineCooldownUntil.IsZero() && !now.Before(ef.leftOutlineCooldownUntil) {
		ef.leftOutlineCooldownUntil = time.Time{}
	}

	renderHotZones := func() {
		if canLeft && !glassShell {
			cueActive := ef.active != edgeSideLeft && !ef.leftDwellStart.IsZero() && !leftOutlineBlocked
			ef.leftZoneHovered = renderEdgeHotZoneCue(
				c,
				"edge-hotzone-left",
				false,
				false,
				theme.Tr("贴边展开侧栏", "Show sidebar at edge"),
				cueActive,
				func() {
					ef.leftDwellStart = time.Time{}
					if ef.active == edgeSideLeft {
						ef.closeSide(w, edgeSideLeft, true)
					} else {
						ef.openSide(edgeSideLeft, activeSess, true)
					}
					c.Invalidate()
				},
			)
		}

		if canRight {
			prevHover := ef.rightZoneHovered
			ef.rightZoneHovered = renderEdgeHotZone(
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
			if ef.rightZoneHovered && !prevHover && ef.active != edgeSideRight &&
				!ef.suppressRightUntilLeave && !ef.primaryDown && !editorBusy && !editorScrolling {
				ef.openSide(edgeSideRight, activeSess, true)
				c.Invalidate()
			}
		}
	}

	// When no card is open, render the narrow edge hot-zones before the floating
	// cards without attaching flagTrackPointer to the full workspace body.
	hotZonesRendered := false
	if ef.active == edgeSideNone {
		renderHotZones()
		hotZonesRendered = true
	}

	inLeftZone := canLeft && ((inVertBounds && leftEdgeHotZoneContainsX(px, glassShell)) || ef.leftZoneHovered)
	inRightZone := canRight && ((inVertBounds && px >= bodyW-theme.EdgeHotZoneWidth && px <= bodyW) || ef.rightZoneHovered)

	if !inLeftZone {
		ef.suppressLeftUntilLeave = false
	}
	if !inRightZone {
		ef.suppressRightUntilLeave = false
	}

	// 1. Edge hover summoning: left edge uses a 140ms dwell timer and yields to outline rail hover + cooldown
	// (handled at root level in Glass mode by RenderRootLeftHotZone); right edge remains instant when not scrolling/busy.
	if !glassShell {
		if inLeftZone && ef.active != edgeSideLeft && !ef.suppressLeftUntilLeave && !ef.primaryDown && !editorBusy {
			if leftOutlineBlocked {
				ef.leftDwellStart = time.Time{}
				if !outlineActive && !ef.leftOutlineCooldownUntil.IsZero() {
					c.After(ef.leftOutlineCooldownUntil.Sub(now) + 5*time.Millisecond)
				}
			} else {
				if ef.leftDwellStart.IsZero() {
					ef.leftDwellStart = now
					c.After(edgeFloatDwellDuration + 5*time.Millisecond)
					c.Invalidate()
				} else if elapsed := now.Sub(ef.leftDwellStart); elapsed >= edgeFloatDwellDuration {
					ef.openSide(edgeSideLeft, activeSess, true)
					c.Invalidate()
				} else {
					c.After(edgeFloatDwellDuration - elapsed + 5*time.Millisecond)
				}
			}
		} else {
			ef.leftDwellStart = time.Time{}
		}
	}
	if inRightZone && ef.active != edgeSideRight && !ef.suppressRightUntilLeave && !ef.primaryDown && !editorBusy && !editorScrolling {
		ef.openSide(edgeSideRight, activeSess, true)
		c.Invalidate()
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

	// 3. Rounded Floating Left Sidebar Card.
	if canLeft && ef.active == edgeSideLeft {
		c.Key("edge-float-sidebar")
		cardBox := ui.Row(c).Absolute().
			Left(cardInset).Top(cardTop).Bottom(cardInset).
			Width(leftCardW).
			Bind(&ef.leftCardHandle)
		if inSettings {
			cardBox.TransformOrigin(0.10, 0).Transition(bui.SettingsDrawerGenieTransition())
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

	// 4. Rounded Floating Right AI Card.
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

	// 5. Invisible Left & Right Edge Hot-Zones (rendered here when a card is open).
	if !hotZonesRendered {
		renderHotZones()
	}
}

// RenderRootLeftHotZone renders the Liquid Glass left window-edge sensor directly
// inside root (outside body's GlassShellPad) so window x=0..6px stays live for hover
// and click without bleeding into the paper card.
func (ef *EdgeFloatController) RenderRootLeftHotZone(
	c *ui.Context,
	w *Workspace,
	canLeft bool,
	drawerOpen bool,
	activeSess *editor.Session,
	vpW float32,
) {
	if !theme.GlassShellEnabled() {
		return
	}
	if drawerOpen {
		renderEdgeHotZoneCue(
			c,
			"edge-hotzone-left",
			false,
			true,
			theme.Tr("收起侧栏", "Collapse sidebar"),
			false,
			func() {
				w.ToggleSidebar(vpW)
			},
		)
		return
	}
	if !canLeft {
		return
	}
	now := c.Now()
	editorBusy := activeSess != nil && activeSess.IsBusyForEdgeFloat()
	outlineActive := activeSess != nil && activeSess.IsOutlineHovered()
	if outlineActive {
		ef.leftOutlineCooldownUntil = now.Add(outlineEdgeCooldownDur)
	}
	leftOutlineBlocked := outlineActive || (!ef.leftOutlineCooldownUntil.IsZero() && now.Before(ef.leftOutlineCooldownUntil))
	cueActive := ef.active != edgeSideLeft && !ef.leftDwellStart.IsZero() && !leftOutlineBlocked
	prevHover := ef.leftZoneHovered
	ef.leftZoneHovered = renderEdgeHotZoneCue(
		c,
		"edge-hotzone-left",
		false,
		true,
		theme.Tr("贴边展开侧栏", "Show sidebar at edge"),
		cueActive,
		func() {
			ef.leftDwellStart = time.Time{}
			if ef.active == edgeSideLeft {
				ef.closeSide(w, edgeSideLeft, true)
			} else {
				ef.openSide(edgeSideLeft, activeSess, true)
			}
			c.Invalidate()
		},
	)
	if ef.leftZoneHovered != prevHover {
		c.Invalidate()
	}
	if ef.leftZoneHovered && ef.active != edgeSideLeft && !ef.suppressLeftUntilLeave && !ef.primaryDown && !editorBusy {
		if leftOutlineBlocked {
			ef.leftDwellStart = time.Time{}
			if !outlineActive && !ef.leftOutlineCooldownUntil.IsZero() {
				c.After(ef.leftOutlineCooldownUntil.Sub(now) + 5*time.Millisecond)
			}
		} else if ef.leftDwellStart.IsZero() {
			ef.leftDwellStart = now
			c.After(edgeFloatDwellDuration + 5*time.Millisecond)
			c.Invalidate()
		} else if elapsed := now.Sub(ef.leftDwellStart); elapsed >= edgeFloatDwellDuration {
			ef.openSide(edgeSideLeft, activeSess, true)
			c.Invalidate()
		} else {
			c.After(edgeFloatDwellDuration - elapsed + 5*time.Millisecond)
		}
	} else if !ef.leftZoneHovered {
		ef.leftDwellStart = time.Time{}
	}
}

// renderEdgeHotZone is the invisible window-edge sensor that summons a
// floating card; it draws nothing so the edge stays clean.
func renderEdgeHotZone(c *ui.Context, zoneID string, rightEdge bool, label string, onClick func()) bool {
	return renderEdgeHotZoneCue(c, zoneID, rightEdge, false, label, false, onClick)
}

func renderEdgeHotZoneCue(c *ui.Context, zoneID string, rightEdge bool, inRoot bool, label string, cueActive bool, onClick func()) bool {
	pad := float32(0)
	glass := theme.GlassShellEnabled()
	if glass && !inRoot {
		pad = theme.GlassShellPad
	}
	zoneW := theme.EdgeHotZoneWidth + pad
	if !rightEdge {
		if glass {
			zoneW = theme.EdgeHotZoneGlassWidth
		} else {
			zoneW = theme.EdgeHotZoneLeftSolid
		}
	}
	zone := ui.ButtonBase(c.Key(zoneID)).Absolute().Width(zoneW).Center().
		Cursor(ui.CursorPointer).KeepFocus().Label(label)
	if glass && inRoot {
		zone.Top(theme.GlassShellPad).Bottom(theme.GlassShellPad)
	} else {
		zone.Top(0).Bottom(0)
	}
	if rightEdge {
		zone.Right(-pad)
	} else if inRoot {
		zone.Left(0)
	} else {
		zone.Left(-pad)
	}
	if !rightEdge {
		target := float32(0)
		if cueActive {
			target = 1
		}
		dwellP := min(1, max(0, zone.AnimateTo("dwellCue", target, edgeDwellCueAnim)))
		if dwellP > 0 {
			pal := theme.Ocean()
			zone.Children(func() {
				ui.Box(c.Key("dwell-cue")).
					Width(theme.Space2).
					Height(theme.EdgeDwellCueHeight * dwellP).
					Radius(theme.RadiusPill).
					Background(pal.Accent).
					Opacity(dwellP)
			})
		}
	}
	bui.Probe(zone, zoneID)
	if zone.Clicked() && onClick != nil {
		onClick()
	}
	return zone.Hovered()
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
		PluginContextMenu:    w.pluginSidebarMenuItems(),
		OnPluginContextMenu:  w.onPluginSidebarMenuItem,
		RenderPluginSections: w.renderPluginSidebarSections,
	})
}
