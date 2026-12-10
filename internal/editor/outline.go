package editor

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"block/internal/icons"
	"block/internal/model"
	"block/internal/theme"
	appUi "block/internal/ui"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var outlineFadeAnim = ui.Animation{
	Duration:  theme.OutlineFadeDurationMs * time.Millisecond,
	Ease:      ui.CubicBezier(0.2, 0.8, 0.25, 1),
	NonMotion: true,
}

// sampleOutlineTicks returns sorted original indices into items, capped at maxTicks.
// When downsampling, first, last, activeIdx, and hoverIdx are always preserved.
func sampleOutlineTicks(items []model.OutlineItem, activeIdx, hoverIdx, maxTicks int) []int {
	n := len(items)
	if n == 0 || maxTicks <= 0 {
		return nil
	}
	if n <= maxTicks {
		out := make([]int, n)
		for i := range n {
			out[i] = i
		}
		return out
	}
	if maxTicks == 1 {
		if activeIdx >= 0 && activeIdx < n {
			return []int{activeIdx}
		}
		return []int{0}
	}

	grid := make([]int, maxTicks)
	for k := range maxTicks {
		grid[k] = int(math.Round(float64(k) * float64(n-1) / float64(maxTicks-1)))
	}

	mandatory := []int{0, n - 1}
	if activeIdx >= 0 && activeIdx < n {
		mandatory = append(mandatory, activeIdx)
	}
	if hoverIdx >= 0 && hoverIdx < n {
		mandatory = append(mandatory, hoverIdx)
	}

	locked := make(map[int]bool, len(mandatory))
	for _, m := range mandatory {
		locked[m] = true
	}

	present := make(map[int]bool, maxTicks)
	for _, idx := range grid {
		present[idx] = true
	}

	for _, m := range mandatory {
		if present[m] {
			continue
		}
		bestSlot := -1
		bestDist := n + 1
		for slot, cur := range grid {
			if locked[cur] {
				continue
			}
			dist := cur - m
			if dist < 0 {
				dist = -dist
			}
			if dist < bestDist {
				bestDist = dist
				bestSlot = slot
			}
		}
		if bestSlot >= 0 {
			delete(present, grid[bestSlot])
			grid[bestSlot] = m
			present[m] = true
		}
	}

	slices.Sort(grid)
	return grid
}

func (s *Session) outlineLeftMargin() float32 {
	if s == nil || s.outlineForceNarrow {
		return 0
	}
	editorW := s.viewportWidth
	if editorW <= 0 {
		editorW = s.editorRect.W
	}
	return max((editorW-theme.ScrollGutter-s.outerFlowWidth())*0.5, 0)
}

func (s *Session) outlineVisible() bool {
	if s == nil || s.minimal || s.embedded || s.outlineLeftMargin() < theme.OutlineRailMinLeftMargin {
		return false
	}
	return len(s.Outline()) > 0
}

func (s *Session) resetOutlineState(clearAll bool) {
	if s == nil {
		return
	}
	s.clearOutlineOverlay(0)
	s.outlineSuppressBlockID = 0
	s.outlineRailHovered = false
	if clearAll {
		s.outlineListScroll = ui.NewScrollState()
		s.outlineFilter = ""
		s.outlineSelectedBlockID = 0
		s.outlineLastFilterQuery = ""
		s.outlineRevealPending = false
		s.outlineInputComposing = false
		s.outlineJumpLockID = 0
		s.outlineJumpLockUntil = time.Time{}
		s.outlineLastClickedID = 0
		s.outlineWakeUntil = time.Time{}
		s.outlineIdleFadeAt = time.Time{}
		s.outlineWasAwake = false
		s.outlineLastScrollY = 0
		s.outlineScrollInit = false
		s.outlineLastFocusBlock = 0
		s.outlineLastDocRev = 0
		s.outlinePreferScroll = false
	}
}

func (s *Session) clearOutlineOverlay(suppressBlockID model.BlockID) {
	if s == nil {
		return
	}
	s.outlineMode = outlineModeClosed
	s.outlineHoverBlockID = 0
	s.outlineCardBlockID = 0
	s.outlineLeaveAt = time.Time{}
	s.outlineFocusPending = false
	s.outlineFilter = ""
	s.outlineSelectedBlockID = 0
	s.outlineLastFilterQuery = ""
	s.outlineRevealPending = false
	s.outlineInputComposing = false
	s.outlineScrollState().ScrollTo(0, 0)
	s.outlineSuppressBlockID = suppressBlockID
}

// HasOutlineOverlayOpen reports whether the outline hover card or list panel is visible.
func (s *Session) HasOutlineOverlayOpen() bool {
	return s != nil && s.outlineMode != outlineModeClosed
}

// HasOutlinePanelOpen reports whether the interactive outline list panel is open.
func (s *Session) HasOutlinePanelOpen() bool {
	return s != nil && s.outlineMode == outlineModePanel
}

// HasOutlineInputFocused reports whether the outline filter input owns keyboard focus.
func (s *Session) HasOutlineInputFocused() bool {
	c := ui.Current()
	return s != nil && c != nil && s.outlineInputHandle.Focused()
}

func outlineNavDelta(key ui.Key, mods ui.Modifiers) (int, bool) {
	if (key == ui.KeyUp && mods == 0) || (theme.IsMacOS() && mods == ui.Ctrl && key == ui.KeyP) {
		return -1, true
	}
	if (key == ui.KeyDown && mods == 0) || (theme.IsMacOS() && mods == ui.Ctrl && key == ui.KeyN) {
		return 1, true
	}
	return 0, false
}

func isOutlineNavKey(key ui.Key, mods ui.Modifiers) bool {
	if _, ok := outlineNavDelta(key, mods); ok {
		return true
	}
	return (key == ui.KeyEnter || key == ui.KeyEscape) && mods == 0
}

func (s *Session) outlinePanelCapturesNav() bool {
	c := ui.Current()
	if s == nil || s.outlineMode != outlineModePanel {
		return false
	}
	if s.hasNonOutlineBlockingOverlay() || s.hasMenuPopupOpen() {
		return false
	}
	if s.isAnyInputComposing() || s.frameCodeComposing {
		return false
	}
	if s.HasMindMapFullscreen() || s.hasActiveMindMapLocalModalOrEdit() {
		return false
	}
	if c != nil && s.HasAnnotationInputFocused() {
		return false
	}
	return true
}

// CapturesOutlineNavKey reports whether the open outline panel currently captures (key, mods).
func (s *Session) CapturesOutlineNavKey(key ui.Key, mods ui.Modifiers) bool {
	return s.outlinePanelCapturesNav() && isOutlineNavKey(key, mods)
}

func (s *Session) reserveOutlineNavKeys() {
	ui.Shortcut(0, ui.KeyUp, func() {})
	ui.Shortcut(0, ui.KeyDown, func() {})
	ui.Shortcut(0, ui.KeyEnter, func() {})
	ui.Shortcut(0, ui.KeyEscape, func() {})
	if theme.IsMacOS() {
		ui.Shortcut(ui.Ctrl, ui.KeyP, func() {})
		ui.Shortcut(ui.Ctrl, ui.KeyN, func() {})
	}
}

func outlineFilteredIndices(items []model.OutlineItem, filter string) []int {
	query := strings.ToLower(strings.TrimSpace(filter))
	filtered := make([]int, 0, len(items))
	for origIdx, it := range items {
		if query != "" && !strings.Contains(strings.ToLower(it.Title), query) {
			continue
		}
		filtered = append(filtered, origIdx)
	}
	return filtered
}

func outlineIndexInFiltered(filtered []int, items []model.OutlineItem, blockID model.BlockID) bool {
	if blockID == 0 {
		return false
	}
	for _, origIdx := range filtered {
		if items[origIdx].BlockID == blockID {
			return true
		}
	}
	return false
}

func (s *Session) selectAndPreviewOutlineItem(item model.OutlineItem) {
	s.outlineSelectedBlockID = item.BlockID
	s.outlineRevealPending = true
	if !s.previewOutlineBlock(item.BlockIndex) {
		s.outlineJumpLockID = item.BlockID
		s.outlineJumpLockUntil = time.Time{}
	}
	appUi.Invalidate()
}

func (s *Session) syncOutlineFilterSelection(items []model.OutlineItem, filtered []int) {
	if s == nil {
		return
	}
	query := strings.ToLower(strings.TrimSpace(s.outlineFilter))
	if query == s.outlineLastFilterQuery {
		if query != "" {
			if len(filtered) == 0 {
				if s.outlineSelectedBlockID != 0 {
					s.outlineSelectedBlockID = 0
					s.outlineRevealPending = false
				}
			} else if !outlineIndexInFiltered(filtered, items, s.outlineSelectedBlockID) {
				s.selectAndPreviewOutlineItem(items[filtered[0]])
			}
		}
		return
	}
	s.outlineLastFilterQuery = query
	s.outlineScrollState().ScrollTo(0, 0)
	if query == "" {
		s.outlineSelectedBlockID = 0
		s.outlineRevealPending = len(filtered) > 0
		return
	}
	if len(filtered) == 0 {
		s.outlineSelectedBlockID = 0
		s.outlineRevealPending = false
		return
	}
	s.selectAndPreviewOutlineItem(items[filtered[0]])
}

func (s *Session) restoreEditorFocusAfterOutline() {
	if s == nil || s.doc == nil || len(s.doc.Blocks) == 0 {
		return
	}
	if s.needsDetachedSelectionFocus() {
		s.multiSelFocusPending = true
		s.focusPending = false
	} else if !s.readOnly {
		s.EnsureEditorFocus()
		s.focusPreventScroll = true
	}
}

func (s *Session) stepOutlineSelection(filter string, delta int) bool {
	if s == nil || s.outlineMode != outlineModePanel {
		return false
	}
	items := s.Outline()
	filtered := outlineFilteredIndices(items, filter)
	if len(filtered) == 0 {
		return false
	}
	query := strings.ToLower(strings.TrimSpace(filter))
	if query != s.outlineLastFilterQuery {
		s.outlineLastFilterQuery = query
		if query != "" {
			s.outlineSelectedBlockID = items[filtered[0]].BlockID
		}
	}

	activeOrigIdx := s.resolveActiveOutlineIndex(items, time.Now())
	pos := -1
	if s.outlineSelectedBlockID != 0 {
		for i, origIdx := range filtered {
			if items[origIdx].BlockID == s.outlineSelectedBlockID {
				pos = i
				break
			}
		}
	}
	if pos < 0 && activeOrigIdx >= 0 {
		for i, origIdx := range filtered {
			if origIdx == activeOrigIdx {
				pos = i
				break
			}
		}
	}
	n := len(filtered)
	if pos < 0 {
		if delta >= 0 {
			pos = 0
		} else {
			pos = n - 1
		}
	} else {
		pos = (pos + delta%n + n) % n
	}

	target := items[filtered[pos]]
	s.outlineSelectedBlockID = target.BlockID
	s.outlineRevealPending = true
	if !s.previewOutlineBlock(target.BlockIndex) {
		s.outlineJumpLockID = target.BlockID
		s.outlineJumpLockUntil = time.Time{}
	}
	appUi.Invalidate()
	return true
}

func (s *Session) confirmOutlineSelection(filter string) bool {
	c := ui.Current()
	if s == nil || s.outlineMode != outlineModePanel {
		return false
	}
	items := s.Outline()
	filtered := outlineFilteredIndices(items, filter)
	if len(filtered) == 0 {
		return false
	}
	query := strings.ToLower(strings.TrimSpace(filter))
	targetIdx := -1
	if query != s.outlineLastFilterQuery {
		s.outlineLastFilterQuery = query
		if query != "" {
			targetIdx = filtered[0]
			s.outlineSelectedBlockID = items[targetIdx].BlockID
		} else {
			s.outlineSelectedBlockID = 0
		}
	}
	if targetIdx < 0 && s.outlineSelectedBlockID != 0 {
		for _, origIdx := range filtered {
			if items[origIdx].BlockID == s.outlineSelectedBlockID {
				targetIdx = origIdx
				break
			}
		}
	}
	if targetIdx < 0 && s.outlineJumpLockID != 0 {
		for _, origIdx := range filtered {
			if items[origIdx].BlockID == s.outlineJumpLockID {
				targetIdx = origIdx
				break
			}
		}
	}
	if targetIdx < 0 {
		if activeOrigIdx := s.resolveActiveOutlineIndex(items, time.Now()); activeOrigIdx >= 0 {
			for _, origIdx := range filtered {
				if origIdx == activeOrigIdx {
					targetIdx = origIdx
					break
				}
			}
		}
	}
	if targetIdx < 0 {
		targetIdx = filtered[0]
	}

	target := items[targetIdx]
	hadPanelFocus := c != nil && (s.outlineInputHandle.Focused() || s.outlinePanelHandle.FocusWithin())
	s.JumpToBlock(target.BlockIndex)
	if hadPanelFocus {
		s.restoreEditorFocusAfterOutline()
	}
	appUi.Invalidate()
	return true
}

func (s *Session) escapeOutlinePanel(restoreFocus bool) bool {
	if s == nil || s.outlineMode != outlineModePanel {
		return false
	}
	if s.outlineFilter != "" {
		s.outlineFilter = ""
		s.outlineLastFilterQuery = ""
		s.outlineSelectedBlockID = 0
		s.outlineScrollState().ScrollTo(0, 0)
		s.outlineRevealPending = true
		appUi.Invalidate()
		return true
	}
	s.clearOutlineOverlay(s.outlineHoverBlockID)
	if restoreFocus {
		s.restoreEditorFocusAfterOutline()
	}
	appUi.Invalidate()
	return true
}

func (s *Session) handleOutlinePanelKey(key ui.Key, mods ui.Modifiers) bool {
	c := ui.Current()
	if !s.outlinePanelCapturesNav() {
		return false
	}
	if delta, ok := outlineNavDelta(key, mods); ok {
		return s.stepOutlineSelection(s.outlineFilter, delta)
	}
	if key == ui.KeyEnter && mods == 0 {
		return s.confirmOutlineSelection(s.outlineFilter)
	}
	if key == ui.KeyEscape && mods == 0 {
		hadPanelFocus := c != nil && (s.HasOutlineInputFocused() || s.outlinePanelHandle.FocusWithin())
		return s.escapeOutlinePanel(hadPanelFocus)
	}
	return false
}

func (s *Session) closeOutline(suppressBlockID model.BlockID) {
	if s == nil {
		return
	}
	s.clearOutlineOverlay(suppressBlockID)
}

func (s *Session) outlinePrefersList(itemCount int) bool {
	if s == nil {
		return false
	}
	switch s.outlineViewMode {
	case model.OutlineViewCard:
		return false
	case model.OutlineViewList:
		return true
	default:
		return itemCount > theme.OutlineMaxTicks
	}
}

func (s *Session) switchOutlineView(next model.OutlineViewMode, now time.Time) {
	if s == nil {
		return
	}
	next = normalizeOutlineViewMode(next)
	s.outlineViewMode = next
	s.outlineSuppressBlockID = 0
	s.outlineFocusPending = false

	switch next {
	case model.OutlineViewList:
		s.outlineMode = outlineModePanel
		s.outlineLeaveAt = time.Time{}
		s.outlineRevealPending = true
	case model.OutlineViewCard:
		s.outlineMode = outlineModeHoverCard
		s.outlineFilter = ""
		s.outlineSelectedBlockID = 0
		s.outlineLastFilterQuery = ""
		s.outlineRevealPending = false
		s.outlineInputComposing = false
		s.outlineScrollState().ScrollTo(0, 0)
		if s.outlineCardBlockID == 0 && s.outlineHoverBlockID != 0 {
			s.outlineCardBlockID = s.outlineHoverBlockID
		}
		if !testing.Testing() {
			// Switching from the tall list panel to the shorter centered card often places
			// the cursor temporarily outside the card's top edge; give a brief grace window.
			s.outlineLeaveAt = now.Add(650 * time.Millisecond)
		} else {
			s.outlineLeaveAt = time.Time{}
		}
	default:
		s.outlineLeaveAt = time.Time{}
	}

	if s.OnOutlineViewModeChange != nil {
		s.OnOutlineViewModeChange(next)
	}
	appUi.Invalidate()
}

func outlineIndexByBlockID(items []model.OutlineItem, id model.BlockID) int {
	if id == 0 {
		return -1
	}
	for i := range items {
		if items[i].BlockID == id {
			return i
		}
	}
	return -1
}

func (s *Session) resolveActiveOutlineIndex(items []model.OutlineItem, now time.Time) int {
	if len(items) == 0 {
		return -1
	}
	if s.outlineMode == outlineModePanel && s.outlineSelectedBlockID != 0 {
		if idx := outlineIndexByBlockID(items, s.outlineSelectedBlockID); idx >= 0 {
			return idx
		}
	}
	if s.outlineJumpLockID != 0 && (s.outlineJumpLockUntil.IsZero() || now.Before(s.outlineJumpLockUntil)) {
		if idx := outlineIndexByBlockID(items, s.outlineJumpLockID); idx >= 0 {
			return idx
		}
	}
	if s.outlinePreferScroll {
		bs := s.bodyScrollState()
		if bs.MaxY() > 0 && bs.Y() >= bs.MaxY()-4 {
			return len(items) - 1
		}
		vpTop := s.scrollRect.Y + max(s.jumpTopClearance(), theme.Space24)
		sawRect := false
		scrollIdx := 0
		for i, it := range items {
			if r, ok := s.blockRect(it.BlockID); ok {
				sawRect = true
				if r.Y <= vpTop {
					scrollIdx = i
				}
			}
		}
		if sawRect {
			return scrollIdx
		}
	}
	if s.outlineLastClickedID != 0 {
		if idx := outlineIndexByBlockID(items, s.outlineLastClickedID); idx >= 0 {
			return idx
		}
	}

	anchorIdx := s.focusedBlock
	if s.jump.block != 0 {
		if hi := s.blockIndexByID(s.jump.block); hi >= 0 {
			anchorIdx = hi
		}
	}
	activeIdx := 0
	for i, it := range items {
		if it.BlockIndex <= anchorIdx {
			activeIdx = i
		}
	}
	return activeIdx
}

func (s *Session) syncOutlineTracking(now time.Time) {
	if s.outlineJumpLockID != 0 {
		if s.outlineJumpLockUntil.IsZero() {
			s.outlineJumpLockUntil = now.Add(theme.OutlineJumpLockMs * time.Millisecond)
			s.outlineWakeUntil = now.Add(theme.OutlineScrollWakeMs * time.Millisecond)
			s.outlineIdleFadeAt = time.Time{}
		}
		if now.Before(s.outlineJumpLockUntil) {
			if !testing.Testing() {
				appUi.ScheduleInvalidate(s.outlineJumpLockUntil.Sub(now) + 5*time.Millisecond)
			}
		} else {
			s.outlineJumpLockID = 0
			s.outlineJumpLockUntil = time.Time{}
		}
	}

	jumpLocked := s.outlineJumpLockID != 0 && now.Before(s.outlineJumpLockUntil)
	scrollY := s.bodyScrollState().Y()
	if !s.outlineScrollInit {
		s.outlineScrollInit = true
		s.outlineLastScrollY = scrollY
		s.outlineLastFocusBlock = s.focusedBlock
		s.outlineLastDocRev = s.docRev
	} else if math.Abs(float64(scrollY-s.outlineLastScrollY)) > 0.5 {
		s.outlineLastScrollY = scrollY
		s.outlineWakeUntil = now.Add(theme.OutlineScrollWakeMs * time.Millisecond)
		s.outlineIdleFadeAt = time.Time{}
		if !jumpLocked {
			s.outlinePreferScroll = true
			s.outlineLastClickedID = 0
		}
	}

	if s.docRev != s.outlineLastDocRev {
		s.outlineLastDocRev = s.docRev
		s.outlineJumpLockID = 0
		s.outlineJumpLockUntil = time.Time{}
		jumpLocked = false
		s.outlinePreferScroll = false
		s.outlineLastClickedID = 0
	}
	if !jumpLocked && s.focusedBlock != s.outlineLastFocusBlock {
		s.outlineLastFocusBlock = s.focusedBlock
		s.outlinePreferScroll = false
		s.outlineLastClickedID = 0
	}
}

func (s *Session) outlineOpacity(el ui.Element, now time.Time) float32 {
	_ = el
	hoverOrOpen := s.outlineRailHovered || s.outlineMode != outlineModeClosed
	scrollingWake := !s.outlineWakeUntil.IsZero() && now.Before(s.outlineWakeUntil)
	if scrollingWake && !testing.Testing() {
		appUi.ScheduleInvalidate(s.outlineWakeUntil.Sub(now) + 5*time.Millisecond)
	} else if !s.outlineWakeUntil.IsZero() && !now.Before(s.outlineWakeUntil) {
		s.outlineWakeUntil = time.Time{}
	}

	target := theme.OutlineIdleOpacity
	if hoverOrOpen {
		s.outlineWasAwake = true
		s.outlineIdleFadeAt = time.Time{}
		target = 1.0
	} else if scrollingWake {
		s.outlineIdleFadeAt = time.Time{}
		target = 1.0
	} else if testing.Testing() {
		s.outlineWasAwake = false
		s.outlineIdleFadeAt = time.Time{}
	} else {
		if s.outlineWasAwake {
			s.outlineWasAwake = false
			s.outlineIdleFadeAt = now.Add(theme.OutlineIdleFadeDelayMs * time.Millisecond)
		}
		if !s.outlineIdleFadeAt.IsZero() {
			if rem := s.outlineIdleFadeAt.Sub(now); rem > 0 {
				target = 1.0
				appUi.ScheduleInvalidate(rem + 5*time.Millisecond)
			} else {
				s.outlineIdleFadeAt = time.Time{}
			}
		}
	}
	return target
}

func (s *Session) renderOutlineRail() {
	c := ui.Current()
	if !s.outlineVisible() {
		s.closeOutline(0)
		s.outlineRailHovered = false
		s.outlineWasAwake = false
		s.outlineIdleFadeAt = time.Time{}
		return
	}
	items := s.Outline()
	if len(items) == 0 {
		s.closeOutline(0)
		s.outlineRailHovered = false
		s.outlineWasAwake = false
		s.outlineIdleFadeAt = time.Time{}
		return
	}

	now := c.Now()
	s.syncOutlineTracking(now)

	activeIdx := s.resolveActiveOutlineIndex(items, now)
	hoverIdx := outlineIndexByBlockID(items, s.outlineHoverBlockID)

	pal := theme.Ocean()
	vp, _, winH := s.overlayViewport()
	maxTicks := theme.OutlineMaxTicks
	if vp.H > 0 {
		maxTicks = min(theme.OutlineMaxTicks, max(1, int((vp.H-theme.Space24)/theme.OutlineTickHitHeight)))
	}
	ticks := sampleOutlineTicks(items, activeIdx, hoverIdx, maxTicks)
	preferList := s.outlinePrefersList(len(items))

	panelMargin := appUi.MenuPx(theme.Space8)
	panelMinH := appUi.MenuPx(theme.OutlinePanelMinHeight)
	panelMaxCap := appUi.MenuPx(theme.OutlinePanelMaxHeight)
	panelMaxH := clampFloat32(vp.H*theme.OutlinePanelViewportRatio, panelMinH, panelMaxCap)
	if vp.H > 0 {
		panelMaxH = min(panelMaxH, max(vp.H-2*panelMargin, 0))
	}

	railH := float32(len(ticks)) * theme.OutlineTickHitHeight

	var (
		popupEl            ui.Element
		rail               ui.Element
		popupHovered       bool
		popupPendingLayout bool
		bridgeHovered      bool
		railHovered        bool
		hoveredTickID      model.BlockID
		listHoveredID      model.BlockID
		inputFocused       bool
		switchRequested    bool
		switchTarget       model.OutlineViewMode
	)

	winW, _ := appUi.WindowSize(c)
	leftEdge := max(winW-theme.OutlineRailWidth-theme.OutlineRailLeftOffset, 0)
	bottomEdge := max(winH-(vp.Y+vp.H), 0)
	bridgeW := appUi.MenuPx(theme.OutlineBridgeWidth)
	availPopupW := max(min(leftEdge-bridgeW-panelMargin, vp.W-2*panelMargin), 0)
	hoverCardW := min(appUi.MenuPx(theme.OutlineHoverCardWidth), availPopupW)
	panelW := min(appUi.MenuPx(theme.OutlinePanelWidth), availPopupW)
	popupStageW := max(hoverCardW, panelW)
	popupLeft := max(leftEdge-bridgeW-popupStageW, panelMargin)
	if winW > 0 && popupLeft+popupStageW > winW-panelMargin {
		popupLeft = max(winW-panelMargin-popupStageW, 0)
	}

	ui.Overlay(func() {
		outer := ui.Column().Key("outline-overlay-root").
			Style(style.Position(style.Absolute), style.Top(vp.Y), style.Bottom(bottomEdge), style.Left(leftEdge), style.Justify(style.Center), style.Align(style.Start)).
			PassThrough(true)
		outer.Children(func() {
			rail, railHovered, hoveredTickID = s.renderOutlineTicks(pal, items, ticks, activeIdx, hoverIdx)
			rail.Style(style.Opacity(s.outlineOpacity(rail, now)))
		})

		if s.outlineMode != outlineModeClosed {
			bridgeH := max(railH, appUi.MenuPx(96))
			if s.outlineMode == outlineModePanel {
				estPanelH := min(panelMaxH, float32(len(items))*appUi.MenuPx(theme.HeightCompact)+appUi.MenuPx(60))
				bridgeH = max(railH, estPanelH*0.5)
			}
			bridgeStage := ui.Column().Key("outline-bridge-stage").
				Style(style.Position(style.Absolute), style.Top(vp.Y), style.Bottom(bottomEdge), style.Left(max(leftEdge-bridgeW, 0)), style.Width(bridgeW), style.Justify(style.Center), style.Align(style.Center)).
				PassThrough(true)
			bridgeStage.Children(func() {
				bridge := ui.Box().Key("outline-bridge").Style(style.Width(bridgeW), style.Height(bridgeH)).PassThrough(true)
				bridgeHovered = s.pointerInElement(bridge)
			})
		}

		popupStage := ui.Column().Key("outline-popup-stage").
			Style(style.Position(style.Absolute), style.Top(vp.Y), style.Bottom(bottomEdge), style.Left(popupLeft), style.Width(popupStageW), style.Justify(style.Center), style.Align(style.End)).
			PassThrough(true)
		appUi.Probe(popupStage, "outline-popup-stage")
		popupStage.Children(func() {
			switch s.outlineMode {
			case outlineModeHoverCard:
				card := s.renderOutlineHoverCard(pal, items, activeIdx, hoverCardW, &switchRequested, &switchTarget)
				popupEl = card
				popupPendingLayout = card.Bounds().W <= 0
				popupHovered = s.pointerInElement(card)
			case outlineModePanel:
				var panel ui.Element
				panel, listHoveredID, inputFocused = s.renderOutlinePanel(pal, items, activeIdx, panelW, panelMaxH, &switchRequested, &switchTarget)
				popupEl = panel
				popupPendingLayout = panel.Bounds().W <= 0
				popupHovered = s.pointerInElement(panel)
			}
		})
	})

	if switchRequested {
		s.switchOutlineView(switchTarget, now)
		return
	}

	if (s.outlineMode == outlineModeHoverCard || s.outlineMode == outlineModePanel) && popupEl.Valid() {
		popupEl.OnPressOutside(func() {
			if !rail.Valid() || !s.pointerInElement(rail) {
				s.clearOutlineOverlay(0)
				appUi.Invalidate()
			}
		})
	}

	inHotZone := popupHovered || bridgeHovered || railHovered || hoveredTickID != 0 || listHoveredID != 0
	s.updateOutlineHoverState(now, items, preferList, inHotZone, popupPendingLayout, railHovered, hoveredTickID, listHoveredID, inputFocused)
}

func (s *Session) pointerInElement(el ui.Element) bool {
	if !el.Valid() {
		return false
	}
	r := el.Bounds()
	if r.W <= 0 || r.H <= 0 {
		return false
	}
	pt, over := s.windowPointerStatus()
	return over && pt.X >= r.X && pt.X <= r.X+r.W && pt.Y >= r.Y && pt.Y <= r.Y+r.H
}

func (s *Session) renderOutlineHoverCard(pal theme.Palette, items []model.OutlineItem, activeIdx int, cardW float32, switchRequested *bool, switchTarget *model.OutlineViewMode) ui.Element {
	_ = switchRequested
	_ = switchTarget
	c := ui.Current()
	cardIdx := outlineIndexByBlockID(items, s.outlineCardBlockID)
	if cardIdx < 0 {
		cardIdx = max(activeIdx, 0)
		s.outlineCardBlockID = items[cardIdx].BlockID
	}
	cardItem := items[cardIdx]

	space2 := appUi.MenuPx(theme.Space2)
	space4 := appUi.MenuPx(theme.Space4)
	space6 := appUi.MenuPx(theme.Space6)
	space8 := appUi.MenuPx(theme.Space8)
	space10 := appUi.MenuPx(theme.Space10)
	space12 := appUi.MenuPx(theme.Space12)
	fontMeta := appUi.MenuPx(theme.FontMeta)

	glassShell := theme.GlassShellEnabled()
	padY, padX := space10, space12
	if glassShell {
		padY, padX = space6, space8
	}
	card := appUi.MenuShellSurface(ui.Column().Key("outline-hovercard").
		Style(style.Width(cardW), style.Padding(padY, padX), style.Gap(space6), style.Origin(1, 0.5), appUi.OutlinePopoverTransition())).
		OnScroll(s.forwardRailScroll)
	appUi.Probe(card, "outline-hovercard")

	card.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(space6)).Children(func() {
			ui.Box().Style(style.Padding(space2, space6), style.Radius(appUi.MenuPx(theme.RadiusXS)), style.Background(pal.Selected)).Children(func() {
				ui.Textf("H%d", cardItem.Level).
					Style(style.FontSize(fontMeta), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Accent), style.SingleLine(true))
			})
			ui.Textf("%d / %d", cardIdx+1, len(items)).
				Style(style.FontSize(fontMeta), style.TextColor(pal.TextSecondary), style.Grow(1), style.SingleLine(true))

			expandBtn := appUi.IconButton(icons.AiList, appUi.IconButtonOptions{
				ID:       "outline-expand-btn",
				Label:    theme.Tr("切换为目录视图", "Switch to outline list"),
				Tooltip:  theme.Tr("切换为目录视图", "Switch to outline list"),
				Size:     appUi.MenuPx(theme.HeightMicro),
				IconSize: appUi.MenuPx(theme.IconInline),
				Radius:   appUi.MenuPx(theme.RadiusMD),
			})
			expandBtn.OnClick(func() {
				s.switchOutlineView(model.OutlineViewList, c.Now())
			})
		})

		rad := appUi.MenuPx(theme.RadiusMD)
		hoverBG := pal.Hover
		if glassShell {
			rad = appUi.MenuPx(theme.RadiusListG)
			hoverBG = pal.Glass(false).MenuHoverBG
		}
		body := ui.ButtonBase().Key("outline-hovercard-body").
			Style(
				style.Width(style.Fill), style.Padding(space4, space6), style.Radius(rad), style.Cursor(style.CursorPointer),
				style.Hover(style.Background(hoverBG)), style.Pressed(style.Background(pal.Selected)),
			).KeepFocus().FocusRing(false).Label(cardItem.Title)
		appUi.AnimateSurfaceColors(body, style.Transparent, style.Transparent, false)
		body.Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(space4)).Children(func() {
				ui.Text(cardItem.Title).
					Style(style.FontSize(appUi.MenuPx(theme.FontBody)), style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(pal.Text), style.MaxLines(2))
				if cardItem.Preview != "" {
					ui.Text(cardItem.Preview).
						Style(style.FontSize(appUi.MenuPx(theme.FontSmall)), style.FixedLineHeight(appUi.MenuPx(theme.LineSmall)), style.TextColor(pal.TextSecondary), style.MaxLines(3))
				}
			})
		})
		body.OnClick(func() {
			s.JumpToBlock(cardItem.BlockIndex)
			appUi.Invalidate()
		})
	})

	return card
}

func (s *Session) renderOutlinePanel(pal theme.Palette, items []model.OutlineItem, activeIdx int, panelW, panelMaxH float32, switchRequested *bool, switchTarget *model.OutlineViewMode) (ui.Element, model.BlockID, bool) {
	_ = switchRequested
	_ = switchTarget
	c := ui.Current()
	glassShell := theme.GlassShellEnabled()
	space2 := appUi.MenuPx(theme.Space2)
	space6 := appUi.MenuPx(theme.Space6)
	space8 := appUi.MenuPx(theme.Space8)
	space10 := appUi.MenuPx(theme.Space10)
	space12 := appUi.MenuPx(theme.Space12)
	heightCompact := appUi.MenuPx(theme.HeightCompact)
	fontSmall := appUi.MenuPx(theme.FontSmall)
	lineSmall := appUi.MenuPx(theme.LineSmall)

	panel := appUi.MenuShellSurface(ui.Column().Key("outline-popover").
		Style(style.Width(panelW), style.MaxHeight(panelMaxH), style.Origin(1, 0.5), appUi.OutlinePopoverTransition()))
	s.outlinePanelHandle = panel
	appUi.Probe(panel, "outline-popover")

	var (
		listHoveredID model.BlockID
		inputFocused  bool
	)

	panel.Children(func() {
		ui.Row().Key("outline-panel-header").Style(style.Width(style.Fill), style.Padding(space8, space8, space6, space8), style.Gap(space6), style.Align(style.Center)).
			Children(func() {
				inFocusNow := s.outlineInputHandle.Focused()
				inBorder := pal.Hairline
				if inFocusNow {
					inBorder = pal.Accent
				}
				inPadX := space8
				if glassShell {
					inPadX = space10
				}
				field := ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Height(heightCompact), style.Padding(0, inPadX, 0, inPadX), style.Gap(space6), style.Align(style.Center))
				if glassShell {
					appUi.GlassControlSurface(field, false, false, false)
					if inFocusNow {
						field.Style(style.BorderWidth(0.5), style.BorderColor(inBorder))
					}
				} else {
					field.Style(style.Radius(appUi.MenuPx(theme.RadiusMD)), style.Background(pal.Paper), style.BorderWidth(1), style.BorderColor(inBorder))
				}
				field.Children(func() {
					icons.DrawAnimated(icons.FindSearch, appUi.MenuPx(theme.IconMicro), pal.DuoIconColors(pal.TextSecondary), s.outlineFilter != "")
					filterSig := ui.NewSignal(s.outlineFilter)
					in := ui.TextInputBase(filterSig).Placeholder(theme.Tr("筛选目录…", "Filter headings…"))
					in.Key("outline-filter-input").
						Style(style.Grow(1), style.MinWidth(0), style.Height(heightCompact), style.Padding(0), style.FontSize(fontSmall), style.FixedLineHeight(lineSmall), style.TextColor(pal.Text), style.CaretColor(pal.Accent), style.PlaceholderColor(pal.Placeholder)).
						Label(theme.Tr("筛选目录", "Filter headings"))
					s.outlineInputHandle = in.Element
					appUi.InputEditMenu(in.Element)
					appUi.Probe(in.Element, "outline-filter-input")
					in.OnChange(func() {
						s.outlineFilter = filterSig.Peek()
						appUi.Invalidate()
					})
					inComposing := in.Composing()
					if s.outlineFocusPending {
						in.Focus()
						s.outlineFocusPending = false
					}
					s.outlineInputComposing = inComposing
					in.ObserveInput(func(ev ui.InputEvent) {
						switch ev.Kind {
						case ui.InputCompose:
							s.outlineInputComposing = ev.Text != ""
						case ui.InputText, ui.InputCommand:
							s.outlineInputComposing = false
						}
					})
					in.OnTextKey(appUi.WithHostChords(func(k ui.TextKey) bool {
						if k.Key == ui.KeyTab && (k.Mods == 0 || k.Mods == ui.Shift) {
							return true
						}
						if !isOutlineNavKey(k.Key, k.Mods) {
							return false
						}
						if (inComposing && k.Text() == s.outlineFilter) || s.outlineInputComposing {
							return false
						}
						if delta, ok := outlineNavDelta(k.Key, k.Mods); ok {
							s.stepOutlineSelection(k.Text(), delta)
							return true
						}
						if k.Key == ui.KeyEnter && k.Mods == 0 {
							s.confirmOutlineSelection(k.Text())
							return true
						}
						if k.Key == ui.KeyEscape && k.Mods == 0 {
							if k.Text() != "" || s.outlineFilter != "" {
								k.SetText("")
								s.outlineFilter = ""
								s.outlineLastFilterQuery = ""
								s.outlineSelectedBlockID = 0
								s.outlineScrollState().ScrollTo(0, 0)
								s.outlineRevealPending = true
								appUi.Invalidate()
								return true
							}
							return s.escapeOutlinePanel(true)
						}
						return false
					}))
					inputFocused = in.Focused()
				})

				toggleTooltip := theme.Tr("切换为卡片视图", "Switch to card preview")
				toggleBtn := appUi.IconButton(icons.WindowRestore, appUi.IconButtonOptions{
					ID:       "outline-view-toggle-btn",
					Label:    toggleTooltip,
					Tooltip:  toggleTooltip,
					Size:     heightCompact,
					IconSize: appUi.MenuPx(theme.IconInline),
					Radius:   appUi.MenuPx(theme.RadiusMD),
					Active:   false,
				})
				toggleBtn.OnClick(func() {
					s.switchOutlineView(model.OutlineViewCard, c.Now())
				})
			})

		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(pal.MenuSeparator))

		filtered := outlineFilteredIndices(items, s.outlineFilter)
		s.syncOutlineFilterSelection(items, filtered)
		if s.outlineSelectedBlockID != 0 {
			if idx := outlineIndexByBlockID(items, s.outlineSelectedBlockID); idx >= 0 {
				activeIdx = idx
			}
		} else if s.outlineJumpLockID != 0 && (s.outlineJumpLockUntil.IsZero() || time.Now().Before(s.outlineJumpLockUntil)) {
			if idx := outlineIndexByBlockID(items, s.outlineJumpLockID); idx >= 0 {
				activeIdx = idx
			}
		}

		headerH := heightCompact + space8 + space6 + 3
		scrollMaxH := max(panelMaxH-headerH, 0)
		appUi.Scroll(s.outlineScrollState()).Key("outline-scroll").Style(style.Width(style.Fill), style.MaxHeight(scrollMaxH)).Children(func() {
			ui.Column().Key("outline-list").Style(style.Width(style.Fill), style.Padding(space6), style.Gap(space2)).Children(func() {
				rowH, rowRad, hoverBG := heightCompact, appUi.MenuPx(theme.RadiusMD), pal.Hover
				if glassShell {
					rowH, rowRad, hoverBG = appUi.MenuPx(theme.GlassMenuItemHeight), appUi.MenuPx(theme.RadiusListG), pal.Glass(false).MenuHoverBG
				}
				activeBarW := appUi.MenuPx(theme.OutlineActiveBarWidth)
				activeBarH := appUi.MenuPx(theme.OutlineActiveBarHeight)
				for _, origIdx := range filtered {
					item := items[origIdx]
					isActive := origIdx == activeIdx
					indent := appUi.MenuPx(outlinePanelIndent(item.Level))
					row := ui.ButtonBase().Key(origIdx).
						Style(style.Width(style.Fill), style.Height(rowH), style.Padding(0, max(space8-1, 0), 0, max(indent-1, 0)), style.Gap(space6), style.Align(style.Center), style.Radius(rowRad), style.Cursor(style.CursorPointer)).
						KeepFocus().FocusRing(false).Label(item.Title)
					rowHovered := s.pointerInElement(row)
					if rowHovered {
						listHoveredID = item.BlockID
					}

					// Hot: under the pointer, or the heading the editor's pointer is over.
					rowHot := rowHovered || (s.outlineHoverBlockID != 0 && item.BlockID == s.outlineHoverBlockID)
					rowBG, rowBD := style.Transparent, style.Transparent
					textCol := pal.TextSecondary
					fontW := theme.WeightRegular
					if isActive {
						rowBG, rowBD = pal.Selected, pal.SelectedBorder
						textCol = pal.Text
						fontW = theme.WeightControl
					} else if rowHot {
						rowBG = hoverBG
						textCol = pal.Text
					}
					slide := glassShell && isActive && appUi.SlidesSelection()
					if glassShell {
						appUi.GlassListRowSurface(row, !slide && isActive, !isActive && rowHot)
					} else {
						appUi.AnimateSurfaceColors(row, rowBG, rowBD, true)
						if !isActive {
							row.Style(style.Hover(style.Background(hoverBG)), style.Pressed(style.Background(pal.Selected)))
						}
					}

					row.Children(func() {
						if slide {
							appUi.SlidingSelectionPill(outlineSelectionMatch{session: s})
						}
						barCol := style.Transparent
						if isActive {
							barCol = pal.Accent
						}
						ui.Box().Style(style.Width(activeBarW), style.Height(activeBarH), style.Radius(theme.RadiusPill), style.Background(barCol), style.NoShrink(true))
						title := ui.Text(item.Title).Style(style.FontSize(fontSmall), style.FontWeight(style.Weight(fontW)), style.TextColor(textCol), style.Grow(1), style.SingleLine(true))
						if glassShell {
							title.Style(style.MinWidth(0), style.Shrink(1), style.Ellipsis("…"))
						}
					})
					appUi.Probe(row, fmt.Sprintf("outline-item-%d", origIdx))
					if isActive && s.outlineRevealPending {
						row.ScrollIntoView(ui.ScrollIntoViewOptions{
							Animation: appUi.JumpScrollAnimation(true),
						})
						s.outlineRevealPending = false
					}
					row.OnClick(func() {
						hadPanelFocus := s.outlineInputHandle.Focused() || s.outlinePanelHandle.FocusWithin()
						s.JumpToBlock(item.BlockIndex)
						if hadPanelFocus {
							s.restoreEditorFocusAfterOutline()
						}
						appUi.Invalidate()
					})
				}
				s.outlineRevealPending = false
				if len(filtered) == 0 {
					ui.Row().Style(style.Width(style.Fill), style.Padding(space12, space8), style.Justify(style.Center)).Children(func() {
						ui.Text(theme.Tr("无匹配标题", "No matching headings")).
							Style(style.FontSize(fontSmall), style.TextColor(pal.TextSecondary), style.SingleLine(true))
					})
				}
			})
		})
	})

	if s.outlinePanelCapturesNav() && !inputFocused {
		panel.OverlayShortcut(0, ui.KeyUp, func() {
			s.stepOutlineSelection(s.outlineFilter, -1)
		})
		panel.OverlayShortcut(0, ui.KeyDown, func() {
			s.stepOutlineSelection(s.outlineFilter, 1)
		})
		if theme.IsMacOS() {
			panel.OverlayShortcut(ui.Ctrl, ui.KeyP, func() {
				s.stepOutlineSelection(s.outlineFilter, -1)
			})
			panel.OverlayShortcut(ui.Ctrl, ui.KeyN, func() {
				s.stepOutlineSelection(s.outlineFilter, 1)
			})
		}
		panel.OverlayShortcut(0, ui.KeyEnter, func() {
			s.confirmOutlineSelection(s.outlineFilter)
		})
		panel.OverlayShortcut(0, ui.KeyEscape, func() {
			s.escapeOutlinePanel(s.outlinePanelHandle.FocusWithin())
		})
	} else if inputFocused && s.outlineInputComposing {
		panel.OverlayShortcut(0, ui.KeyEscape, func() {})
	}

	return panel, listHoveredID, inputFocused
}

func (s *Session) renderOutlineTicks(pal theme.Palette, items []model.OutlineItem, ticks []int, activeIdx, hoverIdx int) (ui.Element, bool, model.BlockID) {
	rail := ui.Column().Key("outline-rail").
		Style(style.Width(theme.OutlineRailWidth), style.Align(style.Start), style.Gap(0)).
		OnScroll(s.forwardRailScroll)
	appUi.Probe(rail, "outline-rail")

	var hoveredBlockID model.BlockID
	rail.Children(func() {
		for _, origIdx := range ticks {
			item := items[origIdx]
			isActive := origIdx == activeIdx
			isHover := origIdx == hoverIdx
			tickBtn := ui.ButtonBase().Key(origIdx).
				Style(style.Width(style.Fill), style.Height(theme.OutlineTickHitHeight), style.Padding(0, theme.OutlineTickHitPadX), style.Align(style.Center), style.Justify(style.Start), style.Cursor(style.CursorPointer)).
				KeepFocus().
				FocusRing(false).
				Label(item.Title)

			btnHovered := s.pointerInElement(tickBtn)
			if btnHovered {
				hoveredBlockID = item.BlockID
				isHover = true
			}

			barW := theme.OutlineTickWidthIdle
			barCol := pal.OutlineBarDim
			if isHover {
				barW = theme.OutlineTickWidthLit
				barCol = pal.Text
			} else if isActive {
				barW = theme.OutlineTickWidthLit
				barCol = pal.OutlineBarLit
			}

			tickBtn.Children(func() {
				barBox := ui.Box().Style(style.Height(theme.OutlineTickHeight), style.Radius(theme.RadiusPill))
				w := appUi.SpringTo(barBox, "w", barW)
				barBox.Style(style.Width(w))
				appUi.AnimateSurfaceColors(barBox, barCol, style.Transparent, false)
			})
			appUi.Probe(tickBtn, fmt.Sprintf("outline-bar-%d", origIdx))
			tickBtn.OnClick(func() {
				s.JumpToBlock(item.BlockIndex)
				appUi.Invalidate()
			})
		}
	})

	return rail, s.pointerInElement(rail), hoveredBlockID
}

func (s *Session) updateOutlineHoverState(
	now time.Time,
	items []model.OutlineItem,
	preferList bool,
	inHotZone bool,
	popupPendingLayout bool,
	railHovered bool,
	hoveredTickID model.BlockID,
	listHoveredID model.BlockID,
	inputFocused bool,
) {
	busy := s.isMouseDragging() || s.dragBlockID != 0 || s.isTableExtending() || s.imgResizeBlock != 0 || s.tableDragBlock != 0 || s.tableResizeBlock != 0

	if busy {
		s.outlineRailHovered = false
		if s.outlineMode != outlineModeClosed || s.outlineHoverBlockID != 0 || s.outlineCardBlockID != 0 || !s.outlineLeaveAt.IsZero() {
			s.clearOutlineOverlay(0)
			appUi.Invalidate()
		}
		return
	}
	if !inHotZone && popupPendingLayout {
		appUi.Invalidate()
		return
	}
	if s.outlineRailHovered != inHotZone {
		s.outlineRailHovered = inHotZone
		appUi.Invalidate()
	}

	nextHoverID := hoveredTickID
	if nextHoverID == 0 {
		nextHoverID = listHoveredID
	}
	if nextHoverID != s.outlineHoverBlockID {
		s.outlineHoverBlockID = nextHoverID
		appUi.Invalidate()
	}

	if !inHotZone {
		s.outlineSuppressBlockID = 0

		switch s.outlineMode {
		case outlineModeHoverCard:
			if testing.Testing() {
				s.clearOutlineOverlay(0)
				appUi.Invalidate()
				return
			}
			if s.outlineLeaveAt.IsZero() {
				s.outlineLeaveAt = now
			}
			leaveDelay := theme.OutlineCardLeaveCloseMs * time.Millisecond
			if elapsed := now.Sub(s.outlineLeaveAt); elapsed >= leaveDelay {
				s.clearOutlineOverlay(0)
				appUi.Invalidate()
			} else {
				appUi.ScheduleInvalidate(leaveDelay - elapsed + 5*time.Millisecond)
			}
		case outlineModePanel:
			if inputFocused {
				s.outlineLeaveAt = time.Time{}
				return
			}
			if testing.Testing() {
				s.clearOutlineOverlay(0)
				appUi.Invalidate()
				return
			}
			if s.outlineLeaveAt.IsZero() {
				s.outlineLeaveAt = now
			}
			leaveDelay := theme.OutlineListLeaveCloseMs * time.Millisecond
			if elapsed := now.Sub(s.outlineLeaveAt); elapsed >= leaveDelay {
				s.clearOutlineOverlay(0)
				appUi.Invalidate()
			} else {
				appUi.ScheduleInvalidate(leaveDelay - elapsed + 5*time.Millisecond)
			}
		}
		return
	}

	s.outlineLeaveAt = time.Time{}

	switch s.outlineMode {
	case outlineModeClosed:
		if hoveredTickID == 0 && !railHovered {
			return
		}
		if s.outlineSuppressBlockID != 0 {
			if hoveredTickID == 0 || hoveredTickID == s.outlineSuppressBlockID {
				return
			}
			s.outlineSuppressBlockID = 0
		}
		targetID := hoveredTickID
		if targetID == 0 {
			targetID = items[0].BlockID
		}
		s.outlineHoverBlockID = targetID
		if !preferList {
			s.outlineMode = outlineModeHoverCard
			s.outlineCardBlockID = targetID
		} else {
			s.outlineMode = outlineModePanel
			s.outlineCardBlockID = targetID
			s.outlineRevealPending = true
		}
		appUi.Invalidate()

	case outlineModeHoverCard:
		if preferList {
			s.outlineMode = outlineModePanel
			s.outlineRevealPending = true
			appUi.Invalidate()
			return
		}
		if hoveredTickID != 0 && hoveredTickID != s.outlineCardBlockID {
			s.outlineCardBlockID = hoveredTickID
			appUi.Invalidate()
		}

	case outlineModePanel:
		if !preferList {
			s.outlineMode = outlineModeHoverCard
			if hoveredTickID != 0 {
				s.outlineCardBlockID = hoveredTickID
			}
			s.outlineFilter = ""
			s.outlineSelectedBlockID = 0
			s.outlineLastFilterQuery = ""
			s.outlineRevealPending = false
			s.outlineInputComposing = false
			s.outlineScrollState().ScrollTo(0, 0)
			appUi.Invalidate()
		}
	}
}

type outlineSelectionMatch struct{ session *Session }

func outlinePanelIndent(level int) float32 {
	switch {
	case level <= 1:
		return theme.Space8
	case level == 2:
		return theme.Space16
	case level == 3:
		return theme.Space24
	default:
		return theme.Space24 + theme.Space8
	}
}
