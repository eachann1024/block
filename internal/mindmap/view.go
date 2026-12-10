package mindmap

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"block/internal/icons"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// NoteCandidate represents a notebook file selectable in the Link-to-Note picker.
type NoteCandidate struct {
	Title       string
	RelPath     string
	DisplayPath string
}

// Callbacks bridges mindmap block actions back to the host editor and workspace.
type Callbacks struct {
	OnChange          func(newMarkdown string)
	OnUndo            func()
	OnRedo            func()
	CanUndo           func() bool
	CanRedo           func() bool
	OnOpenLink        func(target string)
	OnCheckLinkStatus func(target string) LinkStatus
	OnListNotes       func() []NoteCandidate
	OnPickImportFile  func(onImported func(root *Node, report ImportReport))
	OnSaveExportFile  func(defaultName, ext string, data []byte, onDone func(savedPath string, err error))
	OnNotify          func(msg, tone string)
	OnRequestFocus    func()
	OnHostNavKey      func(key ui.Key, mods ui.Modifiers) bool
	OnTutorialSeen    func()
	ReadOnly          bool
}

// TODO(mygo 1.0): ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// TODO(mygo 1.0): a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)
// BlockState keeps all interactive runtime state for one mindmap block.
type BlockState struct {
	Root        *Node
	NextID      int
	LastSource  string
	SelectedID  int
	SelectedIDs map[int]bool
	HoveredID   int
	HoveredHit  HitKind
	View        ViewMode
	Layout      LayoutMode
	LayoutSet   bool
	Fullscreen  bool

	Camera               Camera
	CameraInit           bool
	AutoFitPending       bool
	EnsureVisiblePending bool
	LastCanvasW          float32
	LastCanvasH          float32
	Measure              MeasureCache

	layoutCacheValid       bool
	layoutCacheRoot        *Node
	layoutCacheMode        LayoutMode
	layoutCacheFontEpoch   uint64
	layoutCacheHasMeasurer bool
	layoutCacheOverrideID  int
	layoutCacheOverrideTxt string
	layoutCacheTreeHash    uint64
	layoutCacheNodeCount   int
	layoutCacheBounds      Bounds

	Panning         bool
	PanLastX        float32
	PanLastY        float32
	SpaceHeld       bool
	SpaceUsedForPan bool
	panButton       int
	panStartX       float32
	panStartY       float32

	BoxSelecting bool
	BoxAdditive  bool
	BoxStartX    float32
	BoxStartY    float32
	BoxCurrX     float32
	BoxCurrY     float32

	DragNodeID   int
	DragActive   bool
	DragStartX   float32
	DragStartY   float32
	DragCurrX    float32
	DragCurrY    float32
	DragTargetID int
	DragPos      DragDropPos

	// Central-topic drag on a multi-topic canvas (moves the whole tree).
	TopicDragID     int
	TopicDragActive bool
	topicDrag       topicDragState
	// releaselessMoves counts consecutive button-up moves during a gesture; one can
	// precede a normal release, so only a second one means the release was lost.
	releaselessMoves int

	lastKeyMod        ui.Modifiers
	ComposeText       string
	LastCanvasFocused bool
	lastHasFocus      bool

	EditingID                int
	EditSeq                  int
	EditDraft                string
	EditCompose              string
	editLastLayoutText       string
	EditFresh                bool
	EditSelectAll            bool
	EditFocusPending         bool
	EditInsertNewlinePending bool
	EditHandle               ui.Element

	linkStatusCache   map[string]LinkStatus
	linkStatusChecked time.Time

	LinkNodeID        int
	LinkDraft         string
	LinkFocusPending  bool
	LinkComposing     bool
	LinkActiveIdx     int
	LinkRevealPending bool
	LinkBrokenNotice  bool
	LinkHandle        ui.Element
	LinkPanelHandle   ui.Element
	LinkListScroll    *ui.ScrollState

	FindOpen         bool
	FindQuery        string
	FindFocusPending bool
	FindComposing    bool
	FindMatchIDs     []int
	FindMatchSet     map[int]bool
	FindCurrentIdx   int
	FindHandle       ui.Element
	FindBarHandle    ui.Element

	ExportMenuOpen   bool
	ExportMenuScroll *ui.ScrollState
	ExportTheme      ExportTheme
	ShortcutsOpen    bool
	ShortcutsScroll  *ui.ScrollState
	TutorialOpen     bool
	TutorialFirstRun bool
	tutorial         *tutorialPlayerState
	ImportResult     *ImportReport
	ImportUndoBefore string
	ImportUndoAfter  string

	Undo [][]byte
	Redo [][]byte

	OutlineZoomID             int
	OutlineFocusID            int
	OutlineFocusPending       bool
	OutlineFocusPreventScroll bool
	OutlineCaretPending       bool
	OutlineCaretTarget        int
	OutlineSelNodeID          int
	OutlineSelStart           int
	OutlineSelEnd             int
	OutlineSelRuneLen         int
	OutlineUndoNodeID         int
	OutlineComposing          bool
	OutlineInsertNewlineID    int
	outlinePending            *outlineAction
	outlineDrafts             map[int]*ui.Signal[string]
	outlineHoveredID          int
	outlineDragOverID         int
	outlineDragPos            DragDropPos
	// Mubu-style row range (Shift+↑↓): anchor row keeps the caret, head row moves.
	OutlineRangeAnchor int
	OutlineRangeHead   int
	outlineRangeSet    map[int]bool

	SourceComposing   bool
	SourceCopiedUntil time.Time

	// Block-scoped chords (⌘1/2/3 views, ⌘⇧↵ fullscreen, ⌘⇧/ help) captured inside text
	// fields are queued here and applied by handleBlockShortcuts next frame.
	pendingView              ViewMode
	pendingFSToggle          bool
	pendingShortcuts         bool
	viewFocusPending         bool
	viewFocusPreventScroll   bool
	tabFocusClaimedThisFrame bool

	CanvasHandle  ui.Element
	OutlineHandle ui.Element
	SourceHandle  ui.Element
	HintScroll    *ui.ScrollState
	OutlineScroll *ui.ScrollState
	SourceScroll  *ui.ScrollState
	actionScroll  *ui.ScrollState
	canvasHovered bool

	editDraftSig    *ui.Signal[string]
	findQuerySig    *ui.Signal[string]
	linkDraftSig    *ui.Signal[string]
	sourceDraftSig  *ui.Signal[string]
	zoomPctSig      *ui.Signal[string]
	canvasCursorSig *ui.Signal[style.CursorShape]
	linkTooltipSig  *ui.Signal[int]
	fsAnimProgSig   *ui.Signal[float32]
	fsEscAlphaSig   *ui.Signal[float32]

	editorBounds        ui.Rect
	editorBoundsValid   bool
	inlineCardRect      ui.Rect
	inlineCardRectValid bool
	lastInlineFocused   bool

	inlineBodyMountedThisFrame bool
	inlineRenderedThisFrame    bool
	inlineRenderedLastFrame    bool
	inlineCanvasW              float32
	inlineCanvasH              float32
	lastCfg                    Config
	lastCfgSet                 bool
	reduceMotion               bool

	fsSavedInlineCam      Camera
	fsSavedInlineCamValid bool
	fsSavedInlineSource   string
	fsSavedInlineLayout   LayoutMode
	fsSavedInlineCanvasW  float32
	fsSavedInlineCanvasH  float32

	fsAnimActive           bool
	fsAnimEntering         bool
	fsAnimStart            time.Time
	fsAnimFromProgress     float32
	fsVisualProgress       float32
	fsCamAnimActive        bool
	fsCamProgress          float32
	fsCamFrom              Camera
	fsCamTo                Camera
	fsCamFromValid         bool
	fsCamToValid           bool
	fsCamFromW, fsCamFromH float32
	fsCamToW, fsCamToH     float32
	fsInlineJustLanded     bool
	fsFocusRestorePending  bool
	fsFocusRestoreUntil    time.Time
	fsBorderFocused        bool
	fsWinW, fsWinH         float32
	fsHeaderH              float32
	fsEscHintStart         time.Time
	fsEscHintShown         bool
}

// NewBlockState initializes a new BlockState with defaults from cfg.
func NewBlockState(cfg Config) *BlockState {
	lay := cfg.DefaultLayout
	if lay != LayoutBoth {
		lay = LayoutRight
	}
	return &BlockState{
		View:           ViewMap,
		Layout:         lay,
		AutoFitPending: true,
	}
}

// SyncSource reconciles the in-memory tree with the underlying block Markdown source.
func (st *BlockState) SyncSource(src string, cfg Config) {
	if !st.LayoutSet && cfg.DefaultLayout != "" {
		st.Layout = cfg.DefaultLayout
	}
	if st.Root != nil && st.LastSource == src {
		return
	}
	foldPaths := captureFoldPaths(st.Root)
	root := ParseMarkdown(src)
	restoreFoldPaths(root, foldPaths)
	st.Root = root
	st.NextID = maxNodeID(root)
	st.LastSource = src
	// External source updates (Source tab, Editor Undo/Redo, external reload) supersede local snapshots.
	st.Undo = st.Undo[:0]
	st.Redo = st.Redo[:0]
	st.OutlineUndoNodeID = 0
	st.clearTransientNodeState()
	if st.ImportUndoAfter != "" && src != st.ImportUndoAfter {
		st.ImportUndoBefore = ""
		st.ImportUndoAfter = ""
	}
	st.invalidateLinkStatusCache()
	if st.Root != nil && st.SelectedID != 0 && st.Root.FindByID(st.SelectedID) == nil {
		st.SelectedID = st.rootTopicID()
	}
	if st.OutlineZoomID != 0 && (st.Root == nil || st.Root.FindByID(st.OutlineZoomID) == nil) {
		st.OutlineZoomID = 0
	}
	if st.FindOpen {
		st.recomputeFind(false)
	}
	st.AutoFitPending = true
}

func (st *BlockState) clearTransientNodeState() {
	st.LinkNodeID = 0
	st.LinkFocusPending = false
	st.LinkComposing = false
	st.LinkBrokenNotice = false
	st.FindComposing = false
	st.EditingID = 0
	st.EditFocusPending = false
	st.EditInsertNewlinePending = false
	st.EditSelectAll = false
	st.EditCompose = ""
	st.editLastLayoutText = ""
	st.ComposeText = ""
	st.OutlineInsertNewlineID = 0
	st.SourceComposing = false
	st.Measure.ClearTextOverride()
	st.clearMultiSelect()
	st.Panning = false
	st.SpaceHeld = false
	st.SpaceUsedForPan = false
	st.lastKeyMod = 0
	st.resetBoxSelect()
	st.resetDrag()
	st.HoveredID = 0
	st.HoveredHit = HitNone
}

// HasFocus reports whether any interactive MindMap control currently owns keyboard focus.
func (st *BlockState) HasFocus() bool {
	c := ui.Current()
	if st == nil || c == nil {
		return false
	}
	if st.Fullscreen || st.TutorialOpen || st.ShortcutsOpen || st.ExportMenuOpen || st.ImportResult != nil {
		return true
	}
	if st.LinkNodeID != 0 || st.LinkFocusPending || st.LinkComposing || st.LinkHandle.Focused() || st.LinkPanelHandle.FocusWithin() {
		return true
	}
	if st.viewFocusPending {
		return true
	}
	switch st.View {
	case ViewOutline:
		return st.OutlineFocusPending || st.OutlineComposing || st.OutlineHandle.FocusWithin()
	case ViewSource:
		return st.SourceComposing || st.SourceHandle.Focused()
	default:
		return st.EditingID != 0 ||
			st.EditFocusPending ||
			st.EditCompose != "" ||
			st.FindFocusPending ||
			st.FindComposing ||
			st.ComposeText != "" ||
			st.CanvasHandle.Focused() ||
			st.EditHandle.Focused() ||
			st.FindHandle.Focused() ||
			(st.FindOpen && st.FindBarHandle.FocusWithin())
	}
}

func (st *BlockState) canvasFocusedOrPending() bool {
	return st.CanvasHandle.Focused() ||
		(st.viewFocusPending && !st.EditFocusPending && !st.LinkFocusPending && !st.FindFocusPending)
}

// HasEscapeOwner reports whether this MindMap currently has an active cancelable edit,
// IME preedit, popover, find bar, drag/box-select gesture, multi-selection, outline zoom,
// or fullscreen overlay that must receive Escape before outer window/drawer shortcuts intercept it.
func (st *BlockState) HasEscapeOwner() bool {
	c := ui.Current()
	if st == nil {
		return false
	}
	if st.Fullscreen ||
		st.TutorialOpen ||
		st.ShortcutsOpen ||
		st.ExportMenuOpen ||
		st.ImportResult != nil ||
		st.LinkNodeID != 0 ||
		st.LinkFocusPending ||
		(c != nil && (st.LinkHandle.Focused() || st.LinkPanelHandle.FocusWithin())) {
		return true
	}
	switch st.View {
	case ViewMap:
		if st.EditingID != 0 ||
			st.EditFocusPending ||
			st.EditCompose != "" ||
			st.FindFocusPending ||
			st.FindComposing ||
			st.LinkComposing ||
			st.BoxSelecting ||
			st.Panning ||
			st.DragActive ||
			st.DragNodeID != 0 ||
			st.TopicDragID != 0 ||
			st.ComposeText != "" ||
			(c != nil && (st.EditHandle.Focused() || st.FindHandle.Focused())) {
			return true
		}
		if st.FindOpen {
			if c != nil {
				if st.HasFocus() || st.FindBarHandle.FocusWithin() {
					return true
				}
			} else if st.lastHasFocus || st.LastCanvasFocused {
				return true
			}
		}
		if st.hasMultiSelect() {
			if c != nil {
				return st.canvasFocusedOrPending()
			}
			return st.LastCanvasFocused || st.viewFocusPending
		}
		return false
	case ViewOutline:
		if st.OutlineComposing {
			return c == nil || st.OutlineHandle.FocusWithin()
		}
		if st.OutlineZoomID != 0 {
			if c != nil {
				return st.OutlineHandle.FocusWithin() || st.OutlineFocusPending
			}
			return st.lastHasFocus
		}
		return false
	case ViewSource:
		return st.SourceComposing && (c == nil || st.SourceHandle.Focused())
	default:
		return false
	}
}

// HasZoomOwner reports whether host zoom shortcuts (Cmd/Ctrl+0/=/−) should target this Map.
func (st *BlockState) HasZoomOwner() bool {
	c := ui.Current()
	if st == nil || st.View != ViewMap {
		return false
	}
	if st.Fullscreen {
		return true
	}
	if c != nil {
		return st.HasFocus()
	}
	return st.LastCanvasFocused || st.lastHasFocus
}

// HasFindOwner reports whether host Cmd/Ctrl+F should open this MindMap's Find bar.
func (st *BlockState) HasFindOwner() bool {
	c := ui.Current()
	if st == nil {
		return false
	}
	if st.Fullscreen {
		return true
	}
	if c != nil {
		return st.HasFocus()
	}
	return st.LastCanvasFocused || st.lastHasFocus
}

// HasFindActive reports whether this MindMap has its in-canvas Find bar open and
// currently owns keyboard focus (or fullscreen), so host Cmd+G / F3 should yield to it.
func (st *BlockState) HasFindActive() bool {
	c := ui.Current()
	if st == nil || st.View != ViewMap || !st.FindOpen {
		return false
	}
	if st.Fullscreen {
		return true
	}
	if c != nil {
		return st.HasFocus() || st.FindBarHandle.FocusWithin()
	}
	return st.LastCanvasFocused || st.lastHasFocus
}

// HasCanvasFocus reports whether the Map canvas itself (not a text field) owns focus.
func (st *BlockState) HasCanvasFocus() bool {
	c := ui.Current()
	return st != nil && c != nil && st.View == ViewMap && st.canvasFocusedOrPending() &&
		st.EditingID == 0 && st.LinkNodeID == 0 && !st.FindHandle.Focused() &&
		!st.FindFocusPending && !(st.FindOpen && st.FindBarHandle.FocusWithin())
}

// HasTabFocus reports whether any focused MindMap control should handle Tab / Shift+Tab
// (or use framework focus traversal inside Find / Link / Source) instead of the outer
// editor swallowing Tab.
func (st *BlockState) HasTabFocus() bool {
	c := ui.Current()
	if st == nil || c == nil {
		return false
	}
	return st.tabFocusClaimedThisFrame || st.HasFocus()
}

// CapturesShortcut reports whether this MindMap currently owns keyboard focus and
// handles the given shortcut chord in its active view/state, preventing host plugin
// commands from hijacking active MindMap shortcuts.
func (st *BlockState) CapturesShortcut(mods ui.Modifiers, key ui.Key) bool {
	c := ui.Current()
	if st == nil || c == nil || (!st.Fullscreen && !st.HasFocus()) {
		return false
	}
	// Block-scoped chords active across all MindMap views.
	if isMMPrimaryMod(mods) {
		if _, ok := viewForDigitKey(key); ok {
			return true
		}
	}
	if isMMPrimaryShiftMod(mods) && (key == ui.KeyEnter || key == ui.KeySlash) {
		return true
	}
	if theme.IsMacOS() && mods == 0 && key == ui.KeyF1 {
		return true
	}

	switch st.View {
	case ViewOutline:
		if !st.OutlineHandle.FocusWithin() && !st.OutlineFocusPending && !st.viewFocusPending {
			return false
		}
		if isMMPrimaryMod(mods) {
			switch key {
			case ui.KeyZ, ui.KeyY, ui.KeyPeriod, ui.KeySlash, ui.KeyD, ui.KeyL, ui.KeyEnter:
				return true
			}
		}
		if isMMPrimaryShiftMod(mods) && (key == ui.KeyZ || key == ui.KeyPeriod) {
			return true
		}
		if isMMPrimaryAltMod(mods) && (key == ui.KeySlash || key == ui.KeyT) {
			return true
		}
		if mods == ui.Alt && (key == ui.KeyUp || key == ui.KeyDown || key == ui.KeyEnter) {
			return true
		}
		if key == ui.KeyTab && (mods == 0 || mods == ui.Shift) {
			return true
		}
		if mods == 0 && (key == ui.KeyEnter || key == ui.KeyEscape || key == ui.KeyBackspace || key == ui.KeyUp || key == ui.KeyDown) {
			return true
		}
		return false
	case ViewSource:
		return false
	default: // ViewMap
		if st.LinkNodeID != 0 {
			return (mods == 0 && (key == ui.KeyEnter || key == ui.KeyEscape || key == ui.KeyUp || key == ui.KeyDown)) ||
				(key == ui.KeyTab && (mods == 0 || mods == ui.Shift))
		}
		if st.EditingID != 0 {
			if key == ui.KeyEnter && (mods == 0 || mods == ui.Shift || mods == ui.Alt || isMMPrimaryMod(mods)) {
				return true
			}
			if key == ui.KeyTab && (mods == 0 || mods == ui.Shift) {
				return true
			}
			return mods == 0 && key == ui.KeyEscape
		}
		if st.FindOpen && (st.FindHandle.Focused() || st.FindFocusPending || st.FindBarHandle.FocusWithin()) {
			if theme.IsMacOS() && (isMMPrimaryMod(mods) || isMMPrimaryShiftMod(mods)) && key == ui.KeyG {
				return true
			}
			if !theme.IsMacOS() && (mods == 0 || mods == ui.Shift) && key == ui.KeyF3 {
				return true
			}
			return key == ui.KeyTab && (mods == 0 || mods == ui.Shift)
		}
		if !st.canvasFocusedOrPending() {
			return false
		}
		if isMMPrimaryMod(mods) {
			switch key {
			case ui.KeyZ, ui.KeyY, ui.KeyA, ui.KeyC, ui.KeyX, ui.KeyV, ui.KeyD, ui.KeyE, ui.KeyF, ui.KeyL, ui.KeyEnter, ui.KeySlash, ui.KeyPeriod, ui.Key0, ui.KeyEqual, ui.KeyMinus:
				return true
			case ui.KeyG:
				return theme.IsMacOS() && st.FindOpen
			}
			return false
		}
		if isMMPrimaryShiftMod(mods) {
			switch key {
			case ui.KeyZ, ui.KeyA, ui.Key0, ui.KeyEqual, ui.KeyMinus, ui.KeyL, ui.KeyPeriod:
				return true
			case ui.KeyG:
				return theme.IsMacOS() && st.FindOpen
			}
			return false
		}
		if isMMPrimaryAltMod(mods) {
			switch key {
			case ui.KeyA, ui.Key0, ui.KeyT, ui.KeySlash:
				return true
			}
			return false
		}
		if mods == ui.Alt {
			switch key {
			case ui.KeyUp, ui.KeyDown, ui.KeyLeft, ui.KeyRight, ui.KeyBackspace, ui.KeyDelete, ui.KeyEnter:
				return true
			}
			return false
		}
		if mods == ui.Shift {
			switch key {
			case ui.KeyEnter, ui.KeyTab, ui.KeyBackspace, ui.KeyDelete, ui.KeyUp, ui.KeyDown:
				return true
			case ui.KeyF3:
				return !theme.IsMacOS() && st.FindOpen
			}
			return false
		}
		if mods == 0 {
			switch key {
			case ui.KeyTab, ui.KeyInsert, ui.KeyEnter, ui.KeyBackspace, ui.KeyDelete, ui.KeySpace, ui.KeyF2, ui.KeyHome, ui.KeyEnd, ui.KeyPageUp, ui.KeyPageDown, ui.KeyUp, ui.KeyDown, ui.KeyLeft, ui.KeyRight:
				return true
			case ui.KeyF3:
				return !theme.IsMacOS() && st.FindOpen
			}
		}
		return false
	}
}

// DismissTransient closes the topmost transient edit, popup, find bar, selection,
// or zoom inside this MindMap block and reports whether anything was dismissed.
func (st *BlockState) DismissTransient(cb Callbacks) bool {
	if st == nil {
		return false
	}
	if st.TutorialOpen {
		st.CloseTutorial(cb)
		return true
	}
	if st.ImportResult != nil {
		st.ImportResult = nil
		st.ImportUndoBefore = ""
		st.ImportUndoAfter = ""
		return true
	}
	if st.ShortcutsOpen {
		st.ShortcutsOpen = false
		return true
	}
	if st.LinkNodeID != 0 {
		st.LinkNodeID = 0
		st.LinkBrokenNotice = false
		st.LinkFocusPending = false
		st.restoreCanvasFocusAfterEdit(cb)
		return true
	}
	if st.ExportMenuOpen {
		st.ExportMenuOpen = false
		return true
	}
	if st.EditingID != 0 {
		st.finishEdit(false, cb)
		st.restoreCanvasFocusAfterEdit(cb)
		return true
	}
	if st.ComposeText != "" {
		st.ComposeText = ""
		return true
	}
	if st.BoxSelecting {
		st.resetBoxSelect()
		return true
	}
	if st.Panning {
		st.Panning = false
		return true
	}
	if st.DragActive || st.DragNodeID != 0 {
		st.resetDrag()
		return true
	}
	if st.TopicDragID != 0 {
		st.endTopicDrag(false, Callbacks{})
		return true
	}
	if st.View == ViewMap && st.FindOpen {
		st.CloseFind()
		st.restoreCanvasFocusAfterEdit(cb)
		return true
	}
	if st.View == ViewMap && st.hasMultiSelect() {
		st.clearMultiSelect()
		return true
	}
	if st.View == ViewOutline && st.OutlineZoomID != 0 {
		if cur := st.outlineActiveRoot(); cur != nil && cur != st.Root && !cur.IsTopic() && cur.Parent != st.Root {
			st.OutlineZoomID = cur.Parent.ID
		} else {
			st.OutlineZoomID = 0
		}
		return true
	}
	return false
}

func mmShortcutLabel(mac, other string) string {
	if theme.IsMacOS() {
		return mac
	}
	return other
}

func isMMPrimaryMod(mods ui.Modifiers) bool {
	if theme.IsMacOS() {
		return mods == ui.Cmd
	}
	return mods == ui.Ctrl || mods == ui.Cmd
}

func isMMPrimaryShiftMod(mods ui.Modifiers) bool {
	if theme.IsMacOS() {
		return mods == ui.Cmd|ui.Shift
	}
	return mods == ui.Ctrl|ui.Shift || mods == ui.Cmd|ui.Shift
}

func isMMPrimaryAltMod(mods ui.Modifiers) bool {
	if theme.IsMacOS() {
		return mods == ui.Cmd|ui.Alt
	}
	return mods == ui.Ctrl|ui.Alt || mods == ui.Cmd|ui.Alt
}

// RequestFocus schedules focus restoration into the active MindMap view on next render.
func (st *BlockState) RequestFocus(preventScroll bool) {
	if st == nil {
		return
	}
	st.viewFocusPending = true
	if preventScroll {
		st.viewFocusPreventScroll = true
	}
}

func (st *BlockState) consumeViewFocus() (focus bool, preventScroll bool) {
	if st == nil || !st.viewFocusPending {
		return false, false
	}
	focus = true
	preventScroll = st.viewFocusPreventScroll
	st.viewFocusPending = false
	st.viewFocusPreventScroll = false
	return focus, preventScroll
}

func (st *BlockState) cancelViewFocus() {
	if st == nil {
		return
	}
	st.viewFocusPending = false
	st.viewFocusPreventScroll = false
}

// ClearFocus releases any active or pending keyboard focus inside this MindMap block
// without scrolling the note or discarding node data.
func (st *BlockState) ClearFocus() {
	if st == nil {
		return
	}
	st.cancelViewFocus()
	st.EditFocusPending = false
	st.FindFocusPending = false
	st.LinkFocusPending = false
	st.OutlineFocusPending = false
}

// focusCanvas hands keyboard focus back to the active view (Map canvas,
// outline row, or source) on the next frame, always without scrolling the note.
func (st *BlockState) focusCanvas(cb Callbacks) {
	c := ui.Current()
	if st == nil {
		return
	}
	st.RequestFocus(true)
	if c != nil {
		bui.InvalidateContext(c)
	}
	if cb.OnRequestFocus != nil {
		cb.OnRequestFocus()
	}
}

func (st *BlockState) restoreCanvasFocusAfterEdit(cb Callbacks) {
	if st == nil {
		return
	}
	st.RequestFocus(true)
	if cb.OnRequestFocus != nil {
		cb.OnRequestFocus()
	}
}

// swallowScroll keeps wheel/trackpad scrolling over block chrome (header, status
// bars) from leaking out and scrolling the note around the block.
func swallowScroll(ui.ScrollEvent) bool {
	return true
}

func syncTextSignal(slot **ui.Signal[string], val string) *ui.Signal[string] {
	if *slot == nil || (*slot).Peek() != val {
		*slot = ui.NewSignal(val)
	}
	return *slot
}

func (st *BlockState) keepCanvasButtonFocus(btn ui.Element) ui.Element {
	c := ui.Current()
	if st != nil && c != nil && st.EditingID == 0 && st.LinkNodeID == 0 && !st.FindHandle.Focused() {
		btn.KeepFocus()
	}
	return btn
}

func maxNodeID(n *Node) int {
	if n == nil {
		return 0
	}
	m := n.ID
	for _, ch := range n.Children {
		if cm := maxNodeID(ch); cm > m {
			m = cm
		}
	}
	return m
}

// selectedNode returns the primary selection; nil when the selection is empty
// (SelectedID == 0, e.g. after clicking blank canvas).
func (st *BlockState) selectedNode() *Node {
	if st.Root == nil || st.SelectedID == 0 {
		return nil
	}
	if n := st.Root.FindByID(st.SelectedID); n != nil {
		return n
	}
	top := FirstTopic(st.Root)
	if top == nil {
		return nil
	}
	st.SelectedID = top.ID
	return top
}

// rootTopicID returns the ID of the first central topic (the selection fallback).
func (st *BlockState) rootTopicID() int {
	if top := FirstTopic(st.Root); top != nil {
		return top.ID
	}
	return 0
}

func (st *BlockState) hasMultiSelect() bool {
	return len(st.SelectedIDs) > 1
}

func (st *BlockState) clearMultiSelect() {
	st.SelectedIDs = nil
}

func (st *BlockState) setSingleSelection(id int) {
	st.SelectedID = id
	st.SelectedIDs = nil
}

func (st *BlockState) resetBoxSelect() {
	st.BoxSelecting = false
	st.BoxAdditive = false
}

func (st *BlockState) boxSelectActive() bool {
	if !st.BoxSelecting {
		return false
	}
	return math.Hypot(float64(st.BoxCurrX-st.BoxStartX), float64(st.BoxCurrY-st.BoxStartY)) >= 4
}

// boxSelectRect is the marquee clipped to the visible canvas, shared by paint
// and hit-testing so off-screen nodes are never selected.
func (st *BlockState) boxSelectRect() ui.Rect {
	x0 := max(min(st.BoxStartX, st.BoxCurrX), 0)
	y0 := max(min(st.BoxStartY, st.BoxCurrY), 0)
	x1 := max(st.BoxStartX, st.BoxCurrX)
	y1 := max(st.BoxStartY, st.BoxCurrY)
	if st.LastCanvasW > 0 {
		x1 = min(x1, st.LastCanvasW)
	}
	if st.LastCanvasH > 0 {
		y1 = min(y1, st.LastCanvasH)
	}
	if x1 < x0 || y1 < y0 {
		return ui.Rect{X: x0, Y: y0}
	}
	return ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

func (st *BlockState) firstVisibleSelectedID(set map[int]bool) int {
	if st.Root == nil || len(set) == 0 {
		return 0
	}
	var found int
	var walk func(n *Node)
	walk = func(n *Node) {
		if n == nil || found != 0 {
			return
		}
		if set[n.ID] {
			found = n.ID
			return
		}
		if n.Folded {
			return
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(st.Root)
	if found != 0 {
		return found
	}
	for id := range set {
		if st.Root.FindByID(id) != nil {
			return id
		}
	}
	return 0
}

func (st *BlockState) toggleMultiSelectNode(id int) {
	if st.Root == nil || id == 0 || st.Root.FindByID(id) == nil {
		return
	}
	if len(st.SelectedIDs) == 0 {
		if st.SelectedID == 0 || st.Root.FindByID(st.SelectedID) == nil {
			st.SelectedID = id
			return
		}
		if st.SelectedID == id {
			st.SelectedID = 0
			return
		}
		st.SelectedIDs = map[int]bool{
			st.SelectedID: true,
			id:            true,
		}
		st.SelectedID = id
		return
	}
	if st.SelectedIDs[id] {
		if len(st.SelectedIDs) <= 1 {
			st.setSingleSelection(id)
			return
		}
		delete(st.SelectedIDs, id)
		if len(st.SelectedIDs) == 1 {
			for rem := range st.SelectedIDs {
				st.SelectedID = rem
			}
			st.SelectedIDs = nil
			return
		}
		if st.SelectedID == id {
			if next := st.firstVisibleSelectedID(st.SelectedIDs); next != 0 {
				st.SelectedID = next
			}
		}
		return
	}
	if st.SelectedID != 0 && st.Root.FindByID(st.SelectedID) != nil {
		st.SelectedIDs[st.SelectedID] = true
	}
	st.SelectedIDs[id] = true
	st.SelectedID = id
}

func (st *BlockState) boxSelectResult(additive bool) (int, map[int]bool) {
	if st.Root == nil || st.Camera.Scale <= 0 {
		return st.SelectedID, st.SelectedIDs
	}
	sr := st.boxSelectRect()
	wx0, wy0 := st.Camera.ScreenToWorld(sr.X, sr.Y)
	wx1, wy1 := st.Camera.ScreenToWorld(sr.X+sr.W, sr.Y+sr.H)

	var hits []*Node
	var walk func(n *Node)
	walk = func(n *Node) {
		if n == nil {
			return
		}
		if n.X+n.W >= wx0 && n.X <= wx1 && n.Y+n.H/2 >= wy0 && n.Y-n.H/2 <= wy1 {
			hits = append(hits, n)
		}
		if n.Folded {
			return
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(st.Root)

	if !additive {
		switch len(hits) {
		case 0:
			return 0, nil
		case 1:
			return hits[0].ID, nil
		default:
			set := make(map[int]bool, len(hits))
			for _, n := range hits {
				set[n.ID] = true
			}
			primary := st.SelectedID
			if !set[primary] {
				primary = hits[0].ID
			}
			return primary, set
		}
	}

	if len(hits) == 0 {
		return st.SelectedID, st.SelectedIDs
	}
	set := make(map[int]bool, len(st.SelectedIDs)+len(hits)+1)
	for id := range st.SelectedIDs {
		if st.Root.FindByID(id) != nil {
			set[id] = true
		}
	}
	if len(set) == 0 && st.SelectedID != 0 && st.Root.FindByID(st.SelectedID) != nil {
		set[st.SelectedID] = true
	}
	for _, n := range hits {
		set[n.ID] = true
	}
	if len(set) == 1 {
		for id := range set {
			return id, nil
		}
	}
	primary := st.SelectedID
	if primary == 0 || !set[primary] {
		primary = hits[0].ID
	}
	return primary, set
}

func (st *BlockState) applyBoxSelection(additive bool) {
	if st.Root == nil || st.Camera.Scale <= 0 {
		return
	}
	st.SelectedID, st.SelectedIDs = st.boxSelectResult(additive)
}

func (st *BlockState) pruneHiddenMultiSelect() {
	if st.Root == nil || len(st.SelectedIDs) == 0 {
		return
	}
	for id := range st.SelectedIDs {
		n := st.Root.FindByID(id)
		if n == nil || !isNodeVisibleInTree(n) {
			delete(st.SelectedIDs, id)
		}
	}
	switch len(st.SelectedIDs) {
	case 0:
		st.SelectedIDs = nil
	case 1:
		for id := range st.SelectedIDs {
			st.SelectedID = id
		}
		st.SelectedIDs = nil
	default:
		if !st.SelectedIDs[st.SelectedID] {
			if next := st.firstVisibleSelectedID(st.SelectedIDs); next != 0 {
				st.SelectedID = next
			}
		}
	}
}

func (st *BlockState) multiSelectDeletableCount() int {
	if st.Root == nil || len(st.SelectedIDs) == 0 {
		return 0
	}
	count := 0
	for id := range st.SelectedIDs {
		if n := st.Root.FindByID(id); isDeletable(n) {
			count++
		}
	}
	return count
}

func (st *BlockState) topLevelSelectedNodes() []*Node {
	if st.Root == nil {
		return nil
	}
	if !st.hasMultiSelect() {
		if n := st.selectedNode(); n != nil {
			return []*Node{n}
		}
		return nil
	}
	var out []*Node
	var walk func(cur *Node)
	walk = func(cur *Node) {
		if cur == nil {
			return
		}
		if st.SelectedIDs[cur.ID] && isNodeVisibleInTree(cur) {
			out = append(out, cur)
			return
		}
		if cur.Folded {
			return
		}
		for _, ch := range cur.Children {
			walk(ch)
		}
	}
	walk(st.Root)
	if len(out) == 0 {
		if n := st.selectedNode(); n != nil {
			return []*Node{n}
		}
	}
	return out
}

// topLevelSelectedNodesExcludingRoot returns top-level visible selected nodes
// excluding the root, so multi-select cut and duplicate act consistently even
// when both root and branches (e.g. after Select All) are selected.
func (st *BlockState) topLevelSelectedNodesExcludingRoot() []*Node {
	if st.Root == nil {
		return nil
	}
	if !st.hasMultiSelect() {
		if n := st.selectedNode(); n != nil && !n.IsTopic() {
			return []*Node{n}
		}
		return nil
	}
	var out []*Node
	var walk func(cur *Node)
	walk = func(cur *Node) {
		if cur == nil {
			return
		}
		if !cur.IsTopic() && st.SelectedIDs[cur.ID] && isNodeVisibleInTree(cur) {
			out = append(out, cur)
			return
		}
		if cur.Folded {
			return
		}
		for _, ch := range cur.Children {
			walk(ch)
		}
	}
	for _, top := range Topics(st.Root) {
		for _, ch := range top.Children {
			walk(ch)
		}
	}
	return out
}

func (st *BlockState) opSelectAll() {
	if st.Root == nil {
		return
	}
	set := make(map[int]bool)
	var walk func(cur *Node)
	walk = func(cur *Node) {
		if cur == nil {
			return
		}
		if !cur.Virtual {
			set[cur.ID] = true
		}
		if cur.Folded {
			return
		}
		for _, ch := range cur.Children {
			walk(ch)
		}
	}
	walk(st.Root)
	if len(set) <= 1 {
		st.setSingleSelection(st.rootTopicID())
		return
	}
	st.SelectedIDs = set
	if st.SelectedID == 0 || !set[st.SelectedID] {
		st.SelectedID = st.rootTopicID()
	}
}

func (st *BlockState) opSelectSiblings() {
	n := st.selectedNode()
	if n == nil {
		return
	}
	if n.IsTopic() {
		st.setSingleSelection(n.ID)
		return
	}
	kids := n.Parent.Children
	if len(kids) <= 1 {
		st.setSingleSelection(n.ID)
		return
	}
	set := make(map[int]bool, len(kids))
	for _, ch := range kids {
		set[ch.ID] = true
	}
	st.SelectedIDs = set
	st.SelectedID = n.ID
}

func (st *BlockState) opSelectSubtree() {
	n := st.selectedNode()
	if n == nil {
		return
	}
	set := make(map[int]bool)
	var walk func(cur *Node)
	walk = func(cur *Node) {
		if cur == nil {
			return
		}
		set[cur.ID] = true
		if cur.Folded {
			return
		}
		for _, ch := range cur.Children {
			walk(ch)
		}
	}
	walk(n)
	if len(set) <= 1 {
		st.setSingleSelection(n.ID)
		return
	}
	st.SelectedIDs = set
	st.SelectedID = n.ID
}

func (st *BlockState) opExtendSiblingSelection(delta int) {
	n := st.selectedNode()
	if n == nil || n.IsTopic() {
		return
	}
	idx := n.IndexInParent()
	targetIdx := idx + delta
	if targetIdx < 0 || targetIdx >= len(n.Parent.Children) {
		return
	}
	target := n.Parent.Children[targetIdx]
	if len(st.SelectedIDs) == 0 {
		st.SelectedIDs = map[int]bool{n.ID: true, target.ID: true}
	} else {
		st.SelectedIDs[n.ID] = true
		st.SelectedIDs[target.ID] = true
	}
	st.SelectedID = target.ID
	st.EnsureVisiblePending = true
}

func (st *BlockState) pushUndo() {
	if st.Root == nil {
		return
	}
	st.Undo = append(st.Undo, marshalSnapshot(st.Root))
	if len(st.Undo) > 64 {
		st.Undo = st.Undo[len(st.Undo)-64:]
	}
	st.Redo = st.Redo[:0]
}

func (st *BlockState) commitChange(cb Callbacks) {
	if st.Root == nil {
		return
	}
	st.Root = NormalizeForest(st.Root)
	md := SerializeMarkdown(st.Root)
	st.LastSource = md
	if st.ImportUndoAfter != "" && md != st.ImportUndoAfter {
		st.ImportUndoBefore = ""
		st.ImportUndoAfter = ""
	}
	if st.FindOpen {
		st.recomputeFind(false)
	}
	if cb.OnChange != nil {
		cb.OnChange(md)
	}
}

func (st *BlockState) allocID() int {
	st.NextID++
	return st.NextID
}

// --- Core CRUD Operations ---

// topicDragState remembers where a central-topic drag began so moves are absolute
// (no drift) and a click or cancel can put every topic back exactly.
type topicDragState struct {
	startX, startY float32 // pointer, screen space
	origCX, origCY float32 // dragged topic center at press
	lastCX, lastCY float32 // last collision-free center
	bounds         Bounds  // dragged tree extent at press
	others         []Bounds
	undo           []byte
	backup         []topicPosBackup
}

type topicPosBackup struct {
	n    *Node
	x, y float32
	has  bool
}

// beginTopicDrag pins every central topic where it currently sits, so moving one
// never reshuffles the auto-stacked others, and records the pre-drag snapshot.
func (st *BlockState) beginTopicDrag(n *Node, sx, sy float32) {
	if st.Root == nil || !st.Root.Virtual {
		return
	}
	d := topicDragState{startX: sx, startY: sy, undo: marshalSnapshot(st.Root), bounds: n.TopicBounds}
	for _, t := range st.Root.Children {
		d.backup = append(d.backup, topicPosBackup{n: t, x: t.PosX, y: t.PosY, has: t.HasPos})
		t.PosX, t.PosY, t.HasPos = t.X+t.W/2, t.Y, true
		if t != n {
			d.others = append(d.others, t.TopicBounds)
		}
	}
	d.origCX, d.origCY = n.PosX, n.PosY
	d.lastCX, d.lastCY = d.origCX, d.origCY
	st.TopicDragID = n.ID
	st.TopicDragActive = false
	st.topicDrag = d
}

func (st *BlockState) topicDragFits(cx, cy float32) bool {
	d := &st.topicDrag
	b := d.bounds.shifted(cx-d.origCX, cy-d.origCY)
	for _, o := range d.others {
		if b.overlapsWithin(o, topicMinGap) {
			return false
		}
	}
	return true
}

// moveTopicDrag follows the pointer but refuses to enter another topic's space;
// against an obstacle it slides along the free axis instead of stopping dead.
func (st *BlockState) moveTopicDrag(sx, sy float32) {
	n := st.Root.FindByID(st.TopicDragID)
	if n == nil || st.Camera.Scale <= 0 {
		return
	}
	d := &st.topicDrag
	if !st.TopicDragActive {
		if math.Hypot(float64(sx-d.startX), float64(sy-d.startY)) < 4 {
			return
		}
		st.TopicDragActive = true
	}
	cx := d.origCX + (sx-d.startX)/st.Camera.Scale
	cy := d.origCY + (sy-d.startY)/st.Camera.Scale
	switch {
	case st.topicDragFits(cx, cy):
	case st.topicDragFits(cx, d.lastCY):
		cy = d.lastCY
	case st.topicDragFits(d.lastCX, cy):
		cx = d.lastCX
	default:
		cx, cy = d.lastCX, d.lastCY
	}
	d.lastCX, d.lastCY = cx, cy
	n.PosX, n.PosY = cx, cy
}

// endTopicDrag commits a real move as one undo step; a plain click or a cancel
// restores the pins exactly as they were.
func (st *BlockState) endTopicDrag(commit bool, cb Callbacks) {
	if st.TopicDragID == 0 {
		return
	}
	d := st.topicDrag
	moved := st.TopicDragActive && (d.lastCX != d.origCX || d.lastCY != d.origCY)
	if commit && moved && !cb.ReadOnly {
		st.Undo = append(st.Undo, d.undo)
		if len(st.Undo) > 64 {
			st.Undo = st.Undo[len(st.Undo)-64:]
		}
		st.Redo = st.Redo[:0]
		st.commitChange(cb)
	} else {
		for _, b := range d.backup {
			b.n.PosX, b.n.PosY, b.n.HasPos = b.x, b.y, b.has
		}
	}
	st.TopicDragID = 0
	st.TopicDragActive = false
	st.topicDrag = topicDragState{}
}

func (st *BlockState) resetDrag() {
	st.DragNodeID = 0
	st.DragActive = false
	st.DragTargetID = 0
	st.DragPos = DropNone
}

func (st *BlockState) opAddChild(cb Callbacks) {
	if cb.ReadOnly || st.Root == nil {
		return
	}
	n := st.selectedNode()
	if n == nil {
		return
	}
	st.pushUndo()
	n.Folded = false
	child := &Node{
		ID:     st.allocID(),
		Text:   theme.Tr("新节点", "New Topic"),
		Parent: n,
	}
	n.Children = append(n.Children, child)
	st.setSingleSelection(child.ID)
	st.EnsureVisiblePending = true
	st.commitChange(cb)
	st.beginEdit(child, true)
}

func (st *BlockState) opAddSibling(cb Callbacks) {
	if cb.ReadOnly || st.Root == nil {
		return
	}
	n := st.selectedNode()
	if n == nil {
		return
	}
	if n.IsTopic() {
		// A central topic's sibling is another central topic.
		st.opAddTopic(n, false, cb)
		return
	}
	st.pushUndo()
	idx := n.IndexInParent()
	sib := &Node{
		ID:     st.allocID(),
		Text:   theme.Tr("新节点", "New Topic"),
		Parent: n.Parent,
	}
	kids := n.Parent.Children
	kids = append(kids, nil)
	copy(kids[idx+2:], kids[idx+1:])
	kids[idx+1] = sib
	n.Parent.Children = kids
	st.setSingleSelection(sib.ID)
	st.EnsureVisiblePending = true
	st.commitChange(cb)
	st.beginEdit(sib, true)
}

func (st *BlockState) opAddSiblingBefore(cb Callbacks) {
	if cb.ReadOnly || st.Root == nil {
		return
	}
	n := st.selectedNode()
	if n == nil {
		return
	}
	if n.IsTopic() {
		st.opAddTopic(n, true, cb)
		return
	}
	st.pushUndo()
	idx := n.IndexInParent()
	sib := &Node{
		ID:     st.allocID(),
		Text:   theme.Tr("新节点", "New Topic"),
		Parent: n.Parent,
	}
	kids := n.Parent.Children
	kids = append(kids, nil)
	copy(kids[idx+1:], kids[idx:])
	kids[idx] = sib
	n.Parent.Children = kids
	st.setSingleSelection(sib.ID)
	st.EnsureVisiblePending = true
	st.commitChange(cb)
	st.beginEdit(sib, true)
}

// opAddTopic creates a new central topic next to ref (below, or above when before is
// set), turning a single-topic map into a multi-topic canvas on first use.
func (st *BlockState) opAddTopic(ref *Node, before bool, cb Callbacks) {
	if cb.ReadOnly || st.Root == nil {
		return
	}
	st.pushUndo()
	if !st.Root.Virtual {
		only := st.Root
		forest := &Node{ID: st.allocID(), Virtual: true, Children: []*Node{only}}
		only.Parent = forest
		st.Root = forest
	}
	forest := st.Root
	idx := len(forest.Children)
	if ref != nil {
		if t := ref.TopicOf(); t != nil {
			if i := t.IndexInParent(); i >= 0 {
				idx = i + 1
				if before {
					idx = i
				}
			}
		}
	}
	topic := &Node{ID: st.allocID(), Text: theme.Tr("新主题", "New Topic"), Parent: forest}
	kids := append(forest.Children, nil)
	copy(kids[idx+1:], kids[idx:])
	kids[idx] = topic
	forest.Children = kids
	st.setSingleSelection(topic.ID)
	st.EnsureVisiblePending = true
	st.commitChange(cb)
	st.beginEdit(topic, true)
}

func (st *BlockState) opInsertParent(cb Callbacks) {
	if cb.ReadOnly || st.Root == nil {
		return
	}
	n := st.selectedNode()
	if n == nil || n.IsTopic() {
		return
	}
	st.pushUndo()
	oldParent := n.Parent
	idx := n.IndexInParent()
	wrapper := &Node{
		ID:       st.allocID(),
		Text:     theme.Tr("新节点", "New Topic"),
		Parent:   oldParent,
		Children: []*Node{n},
	}
	oldParent.Children[idx] = wrapper
	n.Parent = wrapper
	st.setSingleSelection(wrapper.ID)
	st.EnsureVisiblePending = true
	st.commitChange(cb)
	st.beginEdit(wrapper, true)
}

func (st *BlockState) opPromote(cb Callbacks) {
	if cb.ReadOnly || st.Root == nil {
		return
	}
	n := st.selectedNode()
	if n == nil || n.IsTopic() || n.Parent.IsTopic() {
		return
	}
	st.pushUndo()
	oldParent := n.Parent
	grand := oldParent.Parent
	idx := n.IndexInParent()
	oldParent.Children = append(oldParent.Children[:idx], oldParent.Children[idx+1:]...)
	pIdx := oldParent.IndexInParent()
	kids := grand.Children
	kids = append(kids, nil)
	copy(kids[pIdx+2:], kids[pIdx+1:])
	kids[pIdx+1] = n
	grand.Children = kids
	n.Parent = grand
	st.setSingleSelection(n.ID)
	st.EnsureVisiblePending = true
	st.commitChange(cb)
}

func (st *BlockState) opDemote(cb Callbacks) {
	if cb.ReadOnly || st.Root == nil {
		return
	}
	n := st.selectedNode()
	if n == nil || n.IsTopic() {
		return
	}
	idx := n.IndexInParent()
	if idx <= 0 {
		return
	}
	st.pushUndo()
	oldParent := n.Parent
	newParent := oldParent.Children[idx-1]
	oldParent.Children = append(oldParent.Children[:idx], oldParent.Children[idx+1:]...)
	newParent.Folded = false
	n.Parent = newParent
	newParent.Children = append(newParent.Children, n)
	st.setSingleSelection(n.ID)
	st.EnsureVisiblePending = true
	st.commitChange(cb)
}

func (st *BlockState) opDelete(cb Callbacks) {
	if cb.ReadOnly || st.Root == nil {
		return
	}
	if st.hasMultiSelect() {
		st.opDeleteMulti(cb)
		return
	}
	st.opDeleteBranch(st.selectedNode(), cb)
}

// isDeletable reports whether n can be removed: any branch, or a central topic
// while other central topics remain on the canvas.
func isDeletable(n *Node) bool {
	if n == nil || n.Virtual || n.Parent == nil {
		return false
	}
	return !n.IsTopic() || len(n.Parent.Children) > 1
}

func (st *BlockState) opDeleteBranch(n *Node, cb Callbacks) {
	if cb.ReadOnly || st.Root == nil || !isDeletable(n) {
		return
	}
	st.pushUndo()
	parent := n.Parent
	idx := n.IndexInParent()
	parent.Children = append(parent.Children[:idx], parent.Children[idx+1:]...)
	nextID := parent.ID
	if idx < len(parent.Children) {
		nextID = parent.Children[idx].ID
	} else if idx-1 >= 0 {
		nextID = parent.Children[idx-1].ID
	}
	st.setSingleSelection(nextID)
	st.EnsureVisiblePending = true
	st.commitChange(cb)
}

func (st *BlockState) opDeleteMulti(cb Callbacks) {
	if cb.ReadOnly || st.Root == nil || len(st.SelectedIDs) == 0 {
		return
	}
	targets := st.topLevelSelectedNodesExcludingRoot()
	if st.Root.Virtual {
		// Selected central topics go too (deleteTargetNodes keeps at least one).
		for _, t := range st.Root.Children {
			if st.SelectedIDs[t.ID] {
				targets = append(targets, t)
			}
		}
	}
	if len(targets) == 0 {
		st.clearMultiSelect()
		return
	}
	st.deleteTargetNodes(targets, cb)
}

func (st *BlockState) deleteTargetNodes(targets []*Node, cb Callbacks) {
	if cb.ReadOnly || st.Root == nil || len(targets) == 0 {
		return
	}
	delSet := make(map[int]bool, len(targets))
	topicDel := 0
	for _, n := range targets {
		if isDeletable(n) && !delSet[n.ID] {
			delSet[n.ID] = true
			if n.IsTopic() {
				topicDel++
			}
		}
	}
	if st.Root.Virtual && topicDel > 0 && topicDel >= len(st.Root.Children) {
		// Never wipe every central topic: keep the first one.
		delete(delSet, st.Root.Children[0].ID)
	}
	if len(delSet) == 0 {
		st.clearMultiSelect()
		return
	}
	st.pushUndo()

	nextSelID := st.rootTopicID()
	if cur := st.Root.FindByID(st.SelectedID); cur != nil {
		if !delSet[cur.ID] {
			nextSelID = cur.ID
		} else {
			// Highest deleted ancestor along the full chain: everything above it survives.
			topDel := cur
			for a := cur.Parent; a != nil; a = a.Parent {
				if delSet[a.ID] {
					topDel = a
				}
			}
			if survParent := topDel.Parent; survParent != nil {
				nextSelID = survParent.ID
				idx := topDel.IndexInParent()
				found := false
				for i := idx + 1; i < len(survParent.Children); i++ {
					if !delSet[survParent.Children[i].ID] {
						nextSelID = survParent.Children[i].ID
						found = true
						break
					}
				}
				if !found {
					for i := idx - 1; i >= 0; i-- {
						if !delSet[survParent.Children[i].ID] {
							nextSelID = survParent.Children[i].ID
							break
						}
					}
				}
			}
		}
	}

	var prune func(p *Node)
	prune = func(p *Node) {
		if p == nil || len(p.Children) == 0 {
			return
		}
		kept := p.Children[:0]
		for _, ch := range p.Children {
			if delSet[ch.ID] {
				continue
			}
			kept = append(kept, ch)
			prune(ch)
		}
		clear(p.Children[len(kept):])
		p.Children = kept
	}
	prune(st.Root)

	st.setSingleSelection(nextSelID)
	st.EnsureVisiblePending = true
	st.commitChange(cb)
}

// opDeleteSingle deletes only the selected node and splices its children into its parent.
func (st *BlockState) opDeleteSingle(cb Callbacks) {
	if cb.ReadOnly || st.Root == nil {
		return
	}
	n := st.selectedNode()
	if n == nil || n.IsTopic() {
		return
	}
	if len(n.Children) == 0 {
		st.opDeleteBranch(n, cb)
		return
	}
	st.pushUndo()
	parent := n.Parent
	idx := n.IndexInParent()
	promoted := make([]*Node, len(n.Children))
	for i, ch := range n.Children {
		ch.Parent = parent
		promoted[i] = ch
	}
	nextKids := make([]*Node, 0, len(parent.Children)-1+len(promoted))
	nextKids = append(nextKids, parent.Children[:idx]...)
	nextKids = append(nextKids, promoted...)
	nextKids = append(nextKids, parent.Children[idx+1:]...)
	parent.Children = nextKids
	st.setSingleSelection(promoted[0].ID)
	st.EnsureVisiblePending = true
	st.commitChange(cb)
}

func (st *BlockState) opDuplicate(cb Callbacks) {
	if cb.ReadOnly || st.Root == nil {
		return
	}
	if st.hasMultiSelect() {
		targets := st.topLevelSelectedNodesExcludingRoot()
		if len(targets) == 0 {
			return
		}
		st.pushUndo()
		set := make(map[int]bool, len(targets))
		var firstID int
		for _, n := range targets {
			cp := n.Clone()
			st.NextID = cp.AssignIDs(st.NextID)
			cp.Parent = n.Parent
			idx := n.IndexInParent()
			kids := n.Parent.Children
			kids = append(kids, nil)
			copy(kids[idx+2:], kids[idx+1:])
			kids[idx+1] = cp
			n.Parent.Children = kids
			set[cp.ID] = true
			if firstID == 0 {
				firstID = cp.ID
			}
		}
		if len(set) == 1 {
			st.setSingleSelection(firstID)
		} else {
			st.SelectedIDs = set
			st.SelectedID = firstID
		}
		st.EnsureVisiblePending = true
		st.commitChange(cb)
		return
	}
	n := st.selectedNode()
	if n == nil || (n.IsTopic() && !st.Root.Virtual) {
		return
	}
	st.pushUndo()
	cp := n.Clone()
	cp.HasPos = false // a copied central topic finds its own free spot
	st.NextID = cp.AssignIDs(st.NextID)
	cp.Parent = n.Parent
	idx := n.IndexInParent()
	kids := n.Parent.Children
	kids = append(kids, nil)
	copy(kids[idx+2:], kids[idx+1:])
	kids[idx+1] = cp
	n.Parent.Children = kids
	st.setSingleSelection(cp.ID)
	st.EnsureVisiblePending = true
	st.commitChange(cb)
}

func (st *BlockState) opReparent(dragged, target *Node, pos DragDropPos, cb Callbacks) {
	if cb.ReadOnly || st.Root == nil || dragged == nil || target == nil || dragged.IsTopic() || dragged == target {
		return
	}
	if dragged.IsAncestorOf(target) {
		return
	}
	if (pos == DropBefore || pos == DropAfter) && target.IsTopic() {
		return
	}
	// Skip no-op drops so undo history stays clean.
	switch pos {
	case DropInside:
		if dragged.Parent == target && dragged.IndexInParent() == len(target.Children)-1 {
			return
		}
	case DropBefore:
		if dragged.Parent == target.Parent && dragged.IndexInParent() == target.IndexInParent()-1 {
			return
		}
	case DropAfter:
		if dragged.Parent == target.Parent && dragged.IndexInParent() == target.IndexInParent()+1 {
			return
		}
	default:
		return
	}

	st.pushUndo()
	oldParent := dragged.Parent
	oldIdx := dragged.IndexInParent()
	oldParent.Children = append(oldParent.Children[:oldIdx], oldParent.Children[oldIdx+1:]...)

	if pos == DropInside {
		target.Folded = false
		dragged.Parent = target
		target.Children = append(target.Children, dragged)
	} else {
		newParent := target.Parent
		targetIdx := target.IndexInParent()
		insIdx := targetIdx
		if pos == DropAfter {
			insIdx = targetIdx + 1
		}
		kids := newParent.Children
		kids = append(kids, nil)
		copy(kids[insIdx+1:], kids[insIdx:])
		kids[insIdx] = dragged
		newParent.Children = kids
		dragged.Parent = newParent
	}
	st.setSingleSelection(dragged.ID)
	st.EnsureVisiblePending = true
	st.commitChange(cb)
}

func serializeNodesForClipboard(nodes []*Node) string {
	if len(nodes) == 0 {
		return ""
	}
	if len(nodes) == 1 {
		return SerializeSubtreeMarkdown(nodes[0])
	}
	parts := make([]string, 0, len(nodes))
	for _, n := range nodes {
		if s := SerializeSubtreeListItemMarkdown(n); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n")
}

func (st *BlockState) opCopy() bool {
	c := ui.Current()
	if c == nil || st.Root == nil {
		return false
	}
	if st.hasMultiSelect() {
		nodes := st.topLevelSelectedNodes()
		text := serializeNodesForClipboard(nodes)
		if text == "" {
			return false
		}
		bui.ServicesFrom(c).WriteClipboard(text)
		return true
	}
	n := st.selectedNode()
	if n == nil {
		return false
	}
	text := SerializeSubtreeMarkdown(n)
	if text == "" {
		return false
	}
	bui.ServicesFrom(c).WriteClipboard(text)
	return true
}

func (st *BlockState) opCut(cb Callbacks) bool {
	c := ui.Current()
	if cb.ReadOnly || c == nil || st.Root == nil {
		return false
	}
	if st.hasMultiSelect() {
		targets := st.topLevelSelectedNodesExcludingRoot()
		if len(targets) == 0 {
			return false
		}
		text := serializeNodesForClipboard(targets)
		if text == "" {
			// Single empty-text leaf: encode as a list item so cut still copies what it removes.
			text = SerializeSubtreeListItemMarkdown(targets[0])
		}
		if text == "" {
			return false
		}
		bui.ServicesFrom(c).WriteClipboard(text)
		st.deleteTargetNodes(targets, cb)
		return true
	}
	n := st.selectedNode()
	if n == nil {
		return false
	}
	if !st.opCopy() {
		return false
	}
	if !n.IsTopic() {
		st.opDeleteBranch(n, cb)
	}
	return true
}

func (st *BlockState) opPaste(cb Callbacks) bool {
	c := ui.Current()
	if cb.ReadOnly || c == nil || st.Root == nil {
		return false
	}
	n := st.selectedNode()
	if n == nil {
		return false
	}
	raw := bui.ServicesFrom(c).ReadClipboard()
	nodes := ParseClipboardNodes(raw)
	if len(nodes) == 0 {
		return false
	}
	st.pushUndo()
	n.Folded = false
	for _, ch := range nodes {
		st.NextID = ch.AssignIDs(st.NextID)
		ch.Parent = n
		n.Children = append(n.Children, ch)
	}
	st.setSingleSelection(nodes[0].ID)
	st.EnsureVisiblePending = true
	st.commitChange(cb)
	return true
}

func (st *BlockState) opExpandAll() {
	if st.Root == nil {
		return
	}
	var walk func(n *Node)
	walk = func(n *Node) {
		n.Folded = false
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(st.Root)
}

func (st *BlockState) opCollapseAll() {
	if st.Root == nil {
		return
	}
	var walk func(n *Node)
	walk = func(n *Node) {
		if !n.Virtual && !n.IsTopic() && len(n.Children) > 0 {
			n.Folded = true
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(st.Root)
	// If the currently selected node became hidden, select its nearest visible ancestor.
	if sel := st.selectedNode(); sel != nil {
		cur := sel
		for p := cur.Parent; p != nil; p = p.Parent {
			if p.Folded {
				cur = p
			}
		}
		st.SelectedID = cur.ID
	}
	st.pruneHiddenMultiSelect()
}

func (st *BlockState) hasAnyFolded() bool {
	if st.Root == nil {
		return false
	}
	found := false
	var walk func(n *Node)
	walk = func(n *Node) {
		if found {
			return
		}
		if n.Folded && len(n.Children) > 0 {
			found = true
			return
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(st.Root)
	return found
}

func (st *BlockState) opToggleExpandCollapseAll() {
	if st.hasAnyFolded() {
		st.opExpandAll()
	} else {
		st.opCollapseAll()
	}
}

func (st *BlockState) opToggleFold() {
	if st.hasMultiSelect() {
		var foldable []*Node
		anyExpanded := false
		for _, n := range st.topLevelSelectedNodes() {
			if len(n.Children) > 0 {
				foldable = append(foldable, n)
				if !n.Folded {
					anyExpanded = true
				}
			}
		}
		if len(foldable) == 0 {
			return
		}
		for _, n := range foldable {
			n.Folded = anyExpanded
		}
		if anyExpanded {
			st.pruneHiddenMultiSelect()
		}
		return
	}
	n := st.selectedNode()
	if n == nil || len(n.Children) == 0 {
		return
	}
	n.Folded = !n.Folded
	if n.Folded {
		st.pruneHiddenMultiSelect()
	}
}

func (st *BlockState) opMoveSibling(delta int, cb Callbacks) {
	if cb.ReadOnly || st.Root == nil {
		return
	}
	n := st.selectedNode()
	if n == nil || (n.IsTopic() && !st.Root.Virtual) {
		return
	}
	kids := n.Parent.Children
	i := n.IndexInParent()
	j := i + delta
	if i < 0 || j < 0 || j >= len(kids) {
		return
	}
	st.pushUndo()
	kids[i], kids[j] = kids[j], kids[i]
	st.EnsureVisiblePending = true
	st.commitChange(cb)
}

func (st *BlockState) opToggleTask(n *Node, cb Callbacks) {
	if cb.ReadOnly || n == nil || n.IsTopic() {
		return
	}
	st.pushUndo()
	if n.Task == nil {
		n.Task = BoolPtr(false)
	} else {
		n.Task = nil
	}
	st.commitChange(cb)
}

func (st *BlockState) opFlipTaskDone(n *Node, cb Callbacks) {
	if cb.ReadOnly || n == nil || n.Task == nil {
		return
	}
	st.pushUndo()
	next := !*n.Task
	n.Task = &next
	st.setSingleSelection(n.ID)
	st.commitChange(cb)
}

// opToggleTaskDoneOrCreate converts a non-task topic into an unchecked task,
// or flips completion state if it is already a task (Cmd+Enter).
func (st *BlockState) opToggleTaskDoneOrCreate(n *Node, cb Callbacks) {
	if cb.ReadOnly || n == nil || n.IsTopic() {
		return
	}
	if n.Task == nil {
		st.opToggleTask(n, cb)
		return
	}
	st.opFlipTaskDone(n, cb)
}

func (st *BlockState) opUndo(cb Callbacks) {
	if cb.ReadOnly {
		return
	}
	st.clearTransientNodeState()
	if cb.OnUndo != nil {
		cb.OnUndo()
		return
	}
	if len(st.Undo) == 0 || st.Root == nil {
		return
	}
	st.Redo = append(st.Redo, marshalSnapshot(st.Root))
	snap := st.Undo[len(st.Undo)-1]
	st.Undo = st.Undo[:len(st.Undo)-1]
	if restored := unmarshalSnapshot(snap); restored != nil {
		st.Root = restored
		st.NextID = max(st.NextID, maxNodeID(restored))
		if st.Root.FindByID(st.SelectedID) == nil {
			st.SelectedID = st.rootTopicID()
		}
		st.commitChange(cb)
	}
}

func (st *BlockState) opRedo(cb Callbacks) {
	if cb.ReadOnly {
		return
	}
	st.clearTransientNodeState()
	if cb.OnRedo != nil {
		cb.OnRedo()
		return
	}
	if len(st.Redo) == 0 || st.Root == nil {
		return
	}
	st.Undo = append(st.Undo, marshalSnapshot(st.Root))
	snap := st.Redo[len(st.Redo)-1]
	st.Redo = st.Redo[:len(st.Redo)-1]
	if restored := unmarshalSnapshot(snap); restored != nil {
		st.Root = restored
		st.NextID = max(st.NextID, maxNodeID(restored))
		if st.Root.FindByID(st.SelectedID) == nil {
			st.SelectedID = st.rootTopicID()
		}
		st.commitChange(cb)
	}
}

func (st *BlockState) opNavigate(dir string) {
	n := st.selectedNode()
	if n == nil {
		return
	}
	st.clearMultiSelect()
	prevID := st.SelectedID
	switch dir {
	case "up":
		if n.Parent != nil { // central topics in a multi-topic map step between each other
			if i := n.IndexInParent(); i > 0 {
				st.SelectedID = n.Parent.Children[i-1].ID
			} else if next := st.findVerticalNeighbor(n, -1); next != nil {
				st.SelectedID = next.ID
			}
		}
	case "down":
		if n.Parent != nil {
			if i := n.IndexInParent(); i >= 0 && i+1 < len(n.Parent.Children) {
				st.SelectedID = n.Parent.Children[i+1].ID
			} else if next := st.findVerticalNeighbor(n, 1); next != nil {
				st.SelectedID = next.ID
			}
		}
	case "out":
		if len(n.Children) > 0 && n.Folded {
			n.Folded = false
			st.EnsureVisiblePending = true
			return
		}
		if n.IsOpen() {
			st.SelectedID = n.Children[0].ID
		}
	case "in":
		if !n.IsTopic() {
			st.SelectedID = n.Parent.ID
		}
	case "home":
		st.SelectedID = n.TopicOf().ID
	case "end":
		if st.Root != nil {
			cur := n
			if !cur.IsOpen() {
				cur = n.TopicOf()
			}
			for cur.IsOpen() {
				cur = cur.Children[len(cur.Children)-1]
			}
			st.SelectedID = cur.ID
		}
	}
	if st.SelectedID != prevID {
		st.EnsureVisiblePending = true
	}
}

// findVerticalNeighbor locates the visually nearest visible node strictly above (delta < 0)
// or below (delta > 0) n on the same branch side, preferring nodes at the same depth so
// arrow navigation smoothly crosses branch boundaries like native mind map apps.
func (st *BlockState) findVerticalNeighbor(n *Node, delta int) *Node {
	if st.Root == nil || n == nil {
		return nil
	}
	var bestSame, bestAny *Node
	bestSameDist := float32(1e9)
	bestAnyDist := float32(1e9)
	bestAnyDepthDiff := 1 << 20

	var walk func(cur *Node)
	walk = func(cur *Node) {
		if cur != n && !cur.IsTopic() && cur.Dir == n.Dir {
			dy := cur.Y - n.Y
			if (delta < 0 && dy < -0.5) || (delta > 0 && dy > 0.5) {
				dist := float32(math.Abs(float64(dy)))
				if cur.Depth == n.Depth {
					if dist < bestSameDist {
						bestSameDist = dist
						bestSame = cur
					}
				}
				dDiff := cur.Depth - n.Depth
				if dDiff < 0 {
					dDiff = -dDiff
				}
				if dist < bestAnyDist-0.5 || (math.Abs(float64(dist-bestAnyDist)) <= 0.5 && dDiff < bestAnyDepthDiff) {
					bestAnyDist = dist
					bestAnyDepthDiff = dDiff
					bestAny = cur
				}
			}
		}
		if cur.Folded {
			return
		}
		for _, ch := range cur.Children {
			walk(ch)
		}
	}
	walk(st.Root)
	if bestSame != nil {
		return bestSame
	}
	return bestAny
}

func (st *BlockState) ensureNodeVisible(n *Node, vw, vh float32) {
	if n == nil || st.Camera.Scale <= 0 || vw <= 0 || vh <= 0 {
		return
	}
	visW := vw / st.Camera.Scale
	visH := vh / st.Camera.Scale
	padX := min(float32(36)/st.Camera.Scale, visW*0.3)
	padY := min(float32(30)/st.Camera.Scale, visH*0.3)
	left := n.X
	right := n.X + n.W
	top := n.Y - n.H/2
	bottom := n.Y + n.H/2

	if left < st.Camera.X+padX {
		st.Camera.X = left - padX
	} else if right > st.Camera.X+visW-padX {
		st.Camera.X = right - visW + padX
	}
	if top < st.Camera.Y+padY {
		st.Camera.Y = top - padY
	} else if bottom > st.Camera.Y+visH-padY {
		st.Camera.Y = bottom - visH + padY
	}
}

func (st *BlockState) beginEdit(n *Node, fresh bool) {
	if n == nil {
		return
	}
	st.cancelViewFocus()
	st.clearMultiSelect()
	st.SpaceHeld = false
	st.SpaceUsedForPan = false
	st.lastKeyMod = 0
	st.resetBoxSelect()
	st.EditingID = n.ID
	st.EditSeq++
	st.EditDraft = n.Text
	st.EditCompose = ""
	st.editLastLayoutText = ""
	st.EditFresh = fresh
	st.EditSelectAll = true
	st.EditFocusPending = true
	st.EditInsertNewlinePending = false
	st.EnsureVisiblePending = true
	st.ComposeText = ""
	st.LinkNodeID = 0
}

func (st *BlockState) beginEditWithText(n *Node, initial string) {
	if n == nil {
		return
	}
	st.cancelViewFocus()
	st.clearMultiSelect()
	st.SpaceHeld = false
	st.SpaceUsedForPan = false
	st.lastKeyMod = 0
	st.resetBoxSelect()
	st.EditingID = n.ID
	st.EditSeq++
	st.EditDraft = initial
	st.EditCompose = ""
	st.editLastLayoutText = ""
	st.EditFresh = false
	st.EditSelectAll = false
	st.EditFocusPending = true
	st.EditInsertNewlinePending = false
	st.EnsureVisiblePending = true
	st.ComposeText = ""
	st.LinkNodeID = 0
}

func (st *BlockState) finishEdit(commit bool, cb Callbacks) {
	if st.EditingID == 0 {
		return
	}
	n := st.Root.FindByID(st.EditingID)
	st.EditingID = 0
	st.EditCompose = ""
	st.editLastLayoutText = ""
	st.EditFocusPending = false
	st.EditInsertNewlinePending = false
	st.EditSelectAll = false
	st.ComposeText = ""
	st.lastKeyMod = 0
	st.Measure.ClearTextOverride()
	if commit && n != nil {
		trimmed := normalizeNodeText(st.EditDraft)
		if trimmed != "" && trimmed != n.Text {
			if !st.EditFresh {
				st.pushUndo()
			}
			n.Text = trimmed
			st.commitChange(cb)
		}
	}
	st.EditFresh = false
}

func (st *BlockState) canUndo(cb Callbacks) bool {
	if cb.ReadOnly {
		return false
	}
	if cb.CanUndo != nil {
		return cb.CanUndo()
	}
	return len(st.Undo) > 0
}

func (st *BlockState) canRedo(cb Callbacks) bool {
	if cb.ReadOnly {
		return false
	}
	if cb.CanRedo != nil {
		return cb.CanRedo()
	}
	return len(st.Redo) > 0
}

func (st *BlockState) invalidateLinkStatusCache() {
	if st.linkStatusCache != nil {
		clear(st.linkStatusCache)
	}
	st.linkStatusChecked = time.Time{}
}

func (st *BlockState) resolveLinkStatusCached(now time.Time, target string, cb Callbacks) LinkStatus {
	s := strings.TrimSpace(target)
	if s == "" {
		return LinkStatusNone
	}
	if ClassifyLink(s) == LinkWeb {
		return LinkStatusExternal
	}
	if cb.OnCheckLinkStatus == nil {
		return LinkStatusValid
	}
	if st.linkStatusCache == nil || st.linkStatusChecked.IsZero() || now.Sub(st.linkStatusChecked) >= 2*time.Second {
		st.linkStatusCache = make(map[string]LinkStatus, 8)
		st.linkStatusChecked = now
	}
	if cached, ok := st.linkStatusCache[s]; ok {
		return cached
	}
	status := cb.OnCheckLinkStatus(s)
	st.linkStatusCache[s] = status
	return status
}

func (st *BlockState) checkLinkStatusFresh(now time.Time, target string, cb Callbacks) LinkStatus {
	s := strings.TrimSpace(target)
	if s == "" {
		return LinkStatusNone
	}
	if ClassifyLink(s) == LinkWeb {
		return LinkStatusExternal
	}
	if cb.OnCheckLinkStatus == nil {
		return LinkStatusValid
	}
	status := cb.OnCheckLinkStatus(s)
	if st.linkStatusCache == nil {
		st.linkStatusCache = make(map[string]LinkStatus, 8)
	}
	st.linkStatusCache[s] = status
	st.linkStatusChecked = now
	return status
}

func (st *BlockState) openNodeLink(now time.Time, n *Node, cb Callbacks) {
	if n == nil {
		return
	}
	target := strings.TrimSpace(n.Link)
	if target == "" {
		return
	}
	status := st.checkLinkStatusFresh(now, target, cb)
	if status == LinkStatusBroken {
		if !cb.ReadOnly {
			st.setSingleSelection(n.ID)
			st.beginLinkEditBroken(n)
		} else if cb.OnNotify != nil {
			cb.OnNotify(theme.Tr("目标笔记不存在或已移动", "Linked note is missing or moved"), "warning")
		}
		return
	}
	if st.Fullscreen || st.fsAnimActive {
		st.ExitFullscreen(cb)
	}
	if cb.OnOpenLink != nil {
		cb.OnOpenLink(target)
	}
}

func (st *BlockState) beginLinkEdit(n *Node) {
	if n == nil {
		return
	}
	st.cancelViewFocus()
	st.SpaceHeld = false
	st.SpaceUsedForPan = false
	st.lastKeyMod = 0
	st.resetBoxSelect()
	st.EditingID = 0
	st.ExportMenuOpen = false
	st.ShortcutsOpen = false
	st.ImportResult = nil
	st.LinkNodeID = n.ID
	st.LinkDraft = n.Link
	st.LinkActiveIdx = -1
	st.LinkBrokenNotice = false
	ensureScrollState(&st.LinkListScroll).ScrollTo(0, 0)
	st.LinkComposing = false
	st.LinkFocusPending = true
}

func (st *BlockState) beginLinkEditBroken(n *Node) {
	st.beginLinkEdit(n)
	st.LinkBrokenNotice = true
}

func (st *BlockState) applyLink(target string, cb Callbacks) {
	if cb.ReadOnly || st.LinkNodeID == 0 || st.Root == nil {
		st.LinkNodeID = 0
		st.LinkFocusPending = false
		st.LinkComposing = false
		st.LinkBrokenNotice = false
		return
	}
	n := st.Root.FindByID(st.LinkNodeID)
	st.LinkNodeID = 0
	st.LinkFocusPending = false
	st.LinkComposing = false
	st.LinkBrokenNotice = false
	if n == nil {
		return
	}
	target = strings.TrimSpace(target)
	if target != n.Link {
		st.pushUndo()
		n.Link = target
		st.invalidateLinkStatusCache()
		st.commitChange(cb)
	}
}

// OpenFind opens the in-canvas MindMap find bar (switching to Map view if needed).
func (st *BlockState) OpenFind() {
	if st == nil {
		return
	}
	if st.View != ViewMap {
		st.View = ViewMap
		st.AutoFitPending = true
	}
	st.ExportMenuOpen = false
	st.ShortcutsOpen = false
	st.LinkNodeID = 0
	st.SpaceHeld = false
	st.SpaceUsedForPan = false
	st.lastKeyMod = 0
	st.resetBoxSelect()
	st.FindOpen = true
	st.FindComposing = false
	st.FindFocusPending = true
	st.cancelViewFocus()
	if strings.TrimSpace(st.FindQuery) != "" {
		st.recomputeFind(true)
	}
}

// CloseFind closes the in-canvas MindMap find bar and clears highlights.
func (st *BlockState) CloseFind() {
	if st == nil {
		return
	}
	st.FindOpen = false
	st.FindFocusPending = false
	st.FindComposing = false
	st.FindMatchIDs = nil
	st.FindMatchSet = nil
	st.FindCurrentIdx = 0
}

func (st *BlockState) recomputeFind(expandAndCenter bool) {
	matches := FindMatches(st.Root, st.FindQuery)
	if len(matches) == 0 {
		st.FindMatchIDs = nil
		st.FindMatchSet = nil
		st.FindCurrentIdx = 0
		return
	}
	ids := make([]int, len(matches))
	set := make(map[int]bool, len(matches))
	for i, m := range matches {
		ids[i] = m.ID
		set[m.ID] = true
		if expandAndCenter {
			ExpandAncestors(m)
		}
	}
	st.FindMatchIDs = ids
	st.FindMatchSet = set
	if st.FindCurrentIdx < 0 || st.FindCurrentIdx >= len(ids) {
		st.FindCurrentIdx = 0
	}
	if expandAndCenter {
		curID := ids[st.FindCurrentIdx]
		st.setSingleSelection(curID)
		st.EnsureVisiblePending = true
	}
}

func (st *BlockState) stepFind(delta int) {
	n := len(st.FindMatchIDs)
	if n == 0 || st.Root == nil {
		return
	}
	st.FindCurrentIdx = ((st.FindCurrentIdx+delta)%n + n) % n
	curID := st.FindMatchIDs[st.FindCurrentIdx]
	if node := st.Root.FindByID(curID); node != nil {
		ExpandAncestors(node)
		st.setSingleSelection(node.ID)
		st.EnsureVisiblePending = true
	}
}

// ToggleLayout switches between right-side and balanced layouts.
// viewOrder is the ⌘1 / ⌘2 / ⌘3 order of the header view tabs.
var viewOrder = [...]ViewMode{ViewMap, ViewOutline, ViewSource}

func viewForDigitKey(key ui.Key) (ViewMode, bool) {
	if key >= ui.Key1 && int(key-ui.Key1) < len(viewOrder) {
		return viewOrder[key-ui.Key1], true
	}
	return "", false
}

func viewShortcutLabel(mode ViewMode) string {
	for i, m := range viewOrder {
		if m == mode {
			if theme.IsMacOS() {
				return fmt.Sprintf("⌘%d", i+1)
			}
			return fmt.Sprintf("Ctrl+%d", i+1)
		}
	}
	return ""
}

// SwitchView changes the active view tab. focus moves keyboard focus into the
// new view so chained shortcuts keep working without a mouse click.
func (st *BlockState) SwitchView(mode ViewMode, focus bool, cb Callbacks) {
	if st == nil {
		return
	}
	st.finishEdit(true, cb)
	if mode != ViewMap && st.FindOpen {
		st.CloseFind()
	}
	st.LinkNodeID = 0
	st.LinkBrokenNotice = false
	st.LinkFocusPending = false
	st.LinkComposing = false
	st.FindComposing = false
	st.ExportMenuOpen = false
	st.ShortcutsOpen = false
	st.ImportResult = nil
	st.ImportUndoBefore = ""
	st.ImportUndoAfter = ""
	st.OutlineUndoNodeID = 0
	st.OutlineComposing = false
	st.OutlineInsertNewlineID = 0
	st.SourceComposing = false
	st.ComposeText = ""
	st.lastKeyMod = 0
	st.SpaceHeld = false
	st.SpaceUsedForPan = false
	st.Panning = false
	st.resetBoxSelect()
	st.resetDrag()
	st.clearMultiSelect()
	if st.View != mode {
		ensureScrollState(&st.HintScroll).ScrollTo(0, 0)
	}
	st.View = mode
	st.fsCamAnimActive = false
	if mode == ViewMap {
		st.AutoFitPending = true
	}
	if !focus {
		return
	}
	st.RequestFocus(true)
	if mode == ViewOutline {
		if activeRoot := st.outlineActiveRoot(); activeRoot != nil {
			targetID := outlineVisibleFocusTarget(activeRoot, 0, st.SelectedID)
			if target := activeRoot.FindByID(targetID); target != nil {
				st.focusOutlineNode(target.ID, utf8.RuneCountInString(target.Text))
			}
		}
		st.viewFocusPending = false
		st.viewFocusPreventScroll = false
	}
	if cb.OnRequestFocus != nil {
		cb.OnRequestFocus()
	}
}

// captureBlockTextKey queues block-scoped chords typed inside a text field so
// the field never swallows them.
func (st *BlockState) captureBlockTextKey(k ui.TextKey) bool {
	if isMMPrimaryMod(k.Mods) {
		if mode, ok := viewForDigitKey(k.Key); ok {
			st.pendingView = mode
			return true
		}
	}
	if isMMPrimaryShiftMod(k.Mods) && k.Key == ui.KeyEnter {
		st.pendingFSToggle = true
		return true
	}
	if (isMMPrimaryShiftMod(k.Mods) && k.Key == ui.KeySlash) || (theme.IsMacOS() && k.Mods == 0 && k.Key == ui.KeyF1) {
		st.pendingShortcuts = true
		return true
	}
	return false
}

// handleBlockShortcuts runs chords scoped to this block. They only fire while
// the block owns focus or is fullscreen, so ⌘1-9 still switch editor tabs
// everywhere else.
func (st *BlockState) handleBlockShortcuts(fullscreen bool, cb Callbacks) {
	c := ui.Current()
	view, fsToggle, toggleShortcuts := st.pendingView, st.pendingFSToggle, st.pendingShortcuts
	st.pendingView, st.pendingFSToggle, st.pendingShortcuts = "", false, false
	if fullscreen || st.HasFocus() {
		for _, mode := range viewOrder {
			m := mode
			ui.Shortcut(ui.Cmd, viewDigitKey(m), func() {
				st.SwitchView(m, true, cb)
				bui.InvalidateContext(c)
			})
		}
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyEnter, func() {
			if fullscreen {
				st.ExitFullscreen(cb)
			} else {
				st.EnterFullscreen(cb)
			}
			bui.InvalidateContext(c)
		})
		toggleSC := func() {
			st.ShortcutsOpen = !st.ShortcutsOpen
			if st.ShortcutsOpen {
				st.ExportMenuOpen = false
				st.LinkNodeID = 0
				st.ImportResult = nil
			}
			bui.InvalidateContext(c)
		}
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeySlash, toggleSC)
		if theme.IsMacOS() {
			ui.Shortcut(0, ui.KeyF1, toggleSC)
		}
	}
	if view != "" {
		st.SwitchView(view, true, cb)
		bui.InvalidateContext(c)
	}
	if fsToggle {
		if fullscreen {
			st.ExitFullscreen(cb)
		} else {
			st.EnterFullscreen(cb)
		}
		bui.InvalidateContext(c)
	}
	if toggleShortcuts {
		st.ShortcutsOpen = !st.ShortcutsOpen
		if st.ShortcutsOpen {
			st.ExportMenuOpen = false
			st.LinkNodeID = 0
			st.ImportResult = nil
		}
		bui.InvalidateContext(c)
	}
}

func viewDigitKey(mode ViewMode) ui.Key {
	for i, m := range viewOrder {
		if m == mode {
			return ui.Key1 + ui.Key(i)
		}
	}
	return 0
}

func (st *BlockState) ToggleLayout() {
	if st == nil {
		return
	}
	if st.Layout == LayoutRight {
		st.Layout = LayoutBoth
	} else {
		st.Layout = LayoutRight
	}
	st.LayoutSet = true
	st.fsCamAnimActive = false
	st.AutoFitPending = true
}

// OpenExportMenu opens the MindMap export menu popover.
func (st *BlockState) OpenExportMenu() {
	if st == nil {
		return
	}
	if st.View == ViewSource {
		st.View = ViewMap
		st.AutoFitPending = true
	}
	st.LinkNodeID = 0
	st.ShortcutsOpen = false
	st.ImportResult = nil
	st.ImportUndoBefore = ""
	st.ImportUndoAfter = ""
	ensureScrollState(&st.ExportMenuScroll).ScrollTo(0, 0)
	st.ExportMenuOpen = true
}

func (st *BlockState) applyImportedTree(root *Node, report ImportReport, cb Callbacks) {
	if cb.ReadOnly || root == nil {
		return
	}
	prevSource := st.LastSource
	nextSource := SerializeMarkdown(root)
	changed := nextSource != prevSource
	if changed {
		st.pushUndo()
	}
	st.clearTransientNodeState()
	st.Root = root
	st.NextID = maxNodeID(root)
	st.SelectedID = root.ID
	st.AutoFitPending = true
	st.View = ViewMap
	st.invalidateLinkStatusCache()
	if report.HasDropped() || report.Nodes > 0 {
		rep := report
		st.ImportResult = &rep
	}
	if changed {
		st.ImportUndoBefore = prevSource
		st.ImportUndoAfter = nextSource
		st.commitChange(cb)
	} else {
		st.ImportUndoBefore = ""
		st.ImportUndoAfter = ""
		if st.FindOpen {
			st.recomputeFind(false)
		}
	}
}

func (st *BlockState) canUndoImport(cb Callbacks) bool {
	if cb.ReadOnly || st.ImportUndoBefore == "" || st.ImportUndoAfter == "" {
		return false
	}
	return st.LastSource == st.ImportUndoAfter
}

func (st *BlockState) opUndoImport(cb Callbacks) {
	if !st.canUndoImport(cb) {
		st.ImportResult = nil
		st.ImportUndoBefore = ""
		st.ImportUndoAfter = ""
		return
	}
	before := st.ImportUndoBefore
	st.ImportResult = nil
	st.ImportUndoBefore = ""
	st.ImportUndoAfter = ""
	st.clearTransientNodeState()
	st.pushUndo()
	restored := ParseMarkdown(before)
	st.Root = restored
	st.NextID = max(st.NextID, maxNodeID(restored))
	st.SelectedID = restored.ID
	st.AutoFitPending = true
	st.invalidateLinkStatusCache()
	st.commitChange(cb)
}

func (st *BlockState) triggerImport(cb Callbacks) {
	if cb.ReadOnly || cb.OnPickImportFile == nil {
		return
	}
	st.ExportMenuOpen = false
	st.ShortcutsOpen = false
	cb.OnPickImportFile(func(root *Node, report ImportReport) {
		st.applyImportedTree(root, report, cb)
	})
}

func (st *BlockState) triggerExport(format Format, cb Callbacks) {
	if st.Root == nil || cb.OnSaveExportFile == nil {
		return
	}
	st.ExportMenuOpen = false
	pal := ResolveExportPalette(st.ExportTheme)
	data, err := ExportBytes(st.Root, st.Layout, format, pal)
	if err != nil {
		if cb.OnNotify != nil {
			cb.OnNotify(theme.Tr("导出失败：", "Export failed: ")+err.Error(), "danger")
		}
		return
	}
	base := sanitizeFileBase(FirstTopic(st.Root).Text)
	ext := string(format)
	cb.OnSaveExportFile(base+"."+ext, ext, data, func(savedPath string, saveErr error) {
		if cb.OnNotify == nil {
			return
		}
		if saveErr != nil {
			cb.OnNotify(theme.Tr("导出失败：", "Export failed: ")+saveErr.Error(), "danger")
			return
		}
		displayName := base + "." + ext
		if savedBase := strings.TrimSpace(savedPath); savedBase != "" {
			if idx := strings.LastIndexAny(savedBase, "/\\"); idx >= 0 {
				savedBase = savedBase[idx+1:]
			}
			if savedBase != "" {
				displayName = savedBase
			}
		}
		cb.OnNotify(theme.Tr("已导出 "+displayName, "Exported "+displayName), "success")
	})
}

func (st *BlockState) copyPNGToClipboard(cb Callbacks) {
	c := ui.Current()
	if st.Root == nil || c == nil {
		return
	}
	st.ExportMenuOpen = false
	pal := ResolveExportPalette(st.ExportTheme)
	data, err := ExportPNG(st.Root, st.Layout, pal)
	if err != nil {
		if cb.OnNotify != nil {
			cb.OnNotify(theme.Tr("复制图片失败：", "Copy PNG failed: ")+err.Error(), "danger")
		}
		return
	}
	bui.ServicesFrom(c).WriteClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, data))))
	if cb.OnNotify != nil {
		cb.OnNotify(theme.Tr("已复制 PNG 图片", "Copied PNG image"), "success")
	}
}

func (st *BlockState) copyMarkdownToClipboard(cb Callbacks) {
	c := ui.Current()
	if st.Root == nil || c == nil {
		return
	}
	st.ExportMenuOpen = false
	bui.ServicesFrom(c).WriteClipboard(SerializeMarkdown(st.Root))
	if cb.OnNotify != nil {
		cb.OnNotify(theme.Tr("已复制 Markdown", "Copied Markdown"), "success")
	}
}

func sanitizeFileBase(name string) string {
	s := strings.TrimSpace(name)
	if s == "" {
		return "mindmap"
	}
	replacer := strings.NewReplacer("/", "-", "\\", "-", ":", "-", "*", "-", "?", "-", "\"", "", "<", "", ">", "", "|", "")
	s = strings.TrimSpace(replacer.Replace(s))
	if s == "" {
		return "mindmap"
	}
	return s
}

const (
	fsEnterDuration = 220 * time.Millisecond
	fsExitDuration  = 190 * time.Millisecond
	fsEscHintHold   = 2200 * time.Millisecond
	fsEscHintFade   = 300 * time.Millisecond
	fsEscHintTotal  = fsEscHintHold + fsEscHintFade
)

var fsTransitionEase = ui.CubicBezier(0.22, 1, 0.36, 1)

// SetEditorBounds records the host editor root rectangle in window DIPs so
// fullscreen enter/exit transitions align seamlessly with the inline card.
func (st *BlockState) SetEditorBounds(r ui.Rect) {
	if st == nil {
		return
	}
	if r.W > 0 && r.H > 0 {
		st.editorBounds = r
		st.editorBoundsValid = true
	} else {
		st.editorBounds = ui.Rect{}
		st.editorBoundsValid = false
	}
}

// IsFullscreenOverlayActive reports whether the fullscreen overlay should be
// rendered (either logically open or animating out back to the inline card).
func (st *BlockState) IsFullscreenOverlayActive() bool {
	if st == nil {
		return false
	}
	return st.Fullscreen || st.fsAnimActive
}

func (st *BlockState) effectiveCfg() Config {
	if st.lastCfgSet {
		return st.lastCfg
	}
	cfg := DefaultConfig()
	cfg.Enabled = true
	return cfg
}

func (st *BlockState) inlineRelRect() ui.Rect {
	return ui.Rect{
		X: st.inlineCardRect.X - st.editorBounds.X,
		Y: st.inlineCardRect.Y - st.editorBounds.Y,
		W: st.inlineCardRect.W,
		H: st.inlineCardRect.H,
	}
}

func clipRect(r, bounds ui.Rect) ui.Rect {
	x0 := max(r.X, bounds.X)
	y0 := max(r.Y, bounds.Y)
	x1 := min(r.X+r.W, bounds.X+bounds.W)
	y1 := min(r.Y+r.H, bounds.Y+bounds.H)
	if x1 <= x0 || y1 <= y0 {
		return ui.Rect{}
	}
	return ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

func (st *BlockState) clippedInlineRelRect() ui.Rect {
	if !st.editorBoundsValid || st.editorBounds.W <= 0 || st.editorBounds.H <= 0 {
		return ui.Rect{}
	}
	if !st.inlineCardRectValid || st.inlineCardRect.W <= 0 || st.inlineCardRect.H <= 0 {
		return ui.Rect{}
	}
	return clipRect(st.inlineRelRect(), ui.Rect{W: st.editorBounds.W, H: st.editorBounds.H})
}

func (st *BlockState) isInlineRendered() bool {
	if !st.inlineRenderedThisFrame && !st.inlineRenderedLastFrame {
		return false
	}
	if st.editorBoundsValid && st.inlineCardRectValid {
		clipped := st.clippedInlineRelRect()
		return clipped.W > 0 && clipped.H > 0
	}
	return true
}

func (st *BlockState) hasValidFullscreenTransitionCoords() bool {
	if !st.inlineRenderedThisFrame && !st.inlineRenderedLastFrame {
		return false
	}
	clipped := st.clippedInlineRelRect()
	return clipped.W >= 60 && clipped.H >= 60
}

func (st *BlockState) shouldAnimateFullscreen() bool {
	if st.reduceMotion {
		return false
	}
	return st.hasValidFullscreenTransitionCoords()
}

func (st *BlockState) expectedCanvasSize(fullscreen bool) (float32, float32) {
	cfg := st.effectiveCfg()
	if fullscreen {
		hdrH := mindMapHeaderHeight()
		if st.fsHeaderH > hdrH {
			hdrH = st.fsHeaderH
		}
		if st.fsWinW > 0 && st.fsWinH > 0 {
			h := st.fsWinH - hdrH
			if cfg.ShowHints && st.View != ViewSource {
				h -= mindMapHintBandHeight()
			}
			if h < 1 {
				h = 1
			}
			return st.fsWinW, h
		}
		if st.editorBoundsValid && st.editorBounds.W > 0 && st.editorBounds.H > 0 {
			h := st.editorBounds.H - hdrH
			if cfg.ShowHints && st.View != ViewSource {
				h -= mindMapHintBandHeight()
			}
			if h < 1 {
				h = 1
			}
			return st.editorBounds.W, h
		}
		return 600, 360
	}
	var w float32
	if st.inlineCardRectValid && st.inlineCardRect.W > 2 {
		w = st.inlineCardRect.W - 2
	} else if st.inlineCanvasW > 0 {
		w = st.inlineCanvasW
	}
	if w <= 0 {
		w = 600
	}
	h := st.inlineCanvasHeight(cfg)
	if h <= 0 {
		h = st.inlineCanvasH
	}
	if h <= 0 {
		h = 360
	}
	return w, h
}

func (st *BlockState) canReuseSavedInlineCam() bool {
	if !st.fsSavedInlineCamValid || st.LastSource != st.fsSavedInlineSource || st.Layout != st.fsSavedInlineLayout {
		return false
	}
	if st.fsSavedInlineCanvasW <= 0 || st.fsSavedInlineCanvasH <= 0 {
		return false
	}
	curW, curH := st.expectedCanvasSize(false)
	if curW <= 0 || curH <= 0 {
		return false
	}
	return math.Abs(float64(curW-st.fsSavedInlineCanvasW)) <= 2 &&
		math.Abs(float64(curH-st.fsSavedInlineCanvasH)) <= 2
}

func (st *BlockState) currentInlineCanvasSize() (float32, float32) {
	if st.inlineCanvasW > 0 && st.inlineCanvasH > 0 {
		return st.inlineCanvasW, st.inlineCanvasH
	}
	return st.expectedCanvasSize(false)
}

func (st *BlockState) prepareFullscreenTransition(cb Callbacks) {
	st.finishEdit(true, cb)
	st.ComposeText = ""
	st.LinkNodeID = 0
	st.LinkFocusPending = false
	st.LinkBrokenNotice = false
	st.ExportMenuOpen = false
	st.ShortcutsOpen = false
	st.ImportResult = nil
	st.ImportUndoBefore = ""
	st.ImportUndoAfter = ""
	st.Panning = false
	st.SpaceHeld = false
	st.SpaceUsedForPan = false
	st.lastKeyMod = 0
	st.resetBoxSelect()
	st.resetDrag()
}

// EnterFullscreen enters fullscreen mode cleanly, capturing inline layout and
// camera state for a smooth expansion transition.
func (st *BlockState) EnterFullscreen(cb Callbacks) {
	if st == nil {
		return
	}
	st.prepareFullscreenTransition(cb)
	if st.Fullscreen {
		return
	}
	if !st.fsAnimActive {
		st.fsSavedInlineCam = st.Camera
		st.fsSavedInlineCamValid = st.CameraInit
		st.fsSavedInlineSource = st.LastSource
		st.fsSavedInlineLayout = st.Layout
		st.fsSavedInlineCanvasW, st.fsSavedInlineCanvasH = st.currentInlineCanvasSize()
		st.fsBorderFocused = st.lastInlineFocused
	}
	st.Fullscreen = true
	st.fsInlineJustLanded = false
	st.fsFocusRestorePending = false
	st.fsFocusRestoreUntil = time.Time{}
	st.fsEscHintStart = time.Time{}
	st.fsEscHintShown = false
	st.RequestFocus(true)

	if st.shouldAnimateFullscreen() {
		fromP := float32(0)
		if st.fsAnimActive {
			fromP = clampFloat32(st.fsVisualProgress, 0, 1)
		}
		st.fsAnimActive = true
		st.fsAnimEntering = true
		st.fsAnimFromProgress = fromP
		st.fsVisualProgress = fromP
		st.fsAnimStart = time.Time{}
		st.fsCamProgress = 0
		st.fsCamToValid = false
		if st.View == ViewMap && st.Root != nil {
			st.fsCamAnimActive = true
			if fromP > 0 && st.CameraInit && st.LastCanvasW > 0 && st.LastCanvasH > 0 {
				st.fsCamFrom = st.Camera
				st.fsCamFromW, st.fsCamFromH = st.LastCanvasW, st.LastCanvasH
				st.fsCamFromValid = true
			} else if st.fsSavedInlineCamValid && st.fsSavedInlineCanvasW > 0 && st.fsSavedInlineCanvasH > 0 {
				st.fsCamFrom = st.fsSavedInlineCam
				st.fsCamFromW, st.fsCamFromH = st.fsSavedInlineCanvasW, st.fsSavedInlineCanvasH
				st.fsCamFromValid = true
			} else {
				st.fsCamFromValid = false
			}
		} else {
			st.fsCamAnimActive = false
		}
		st.AutoFitPending = false
		return
	}

	st.fsAnimActive = false
	st.fsAnimEntering = false
	st.fsVisualProgress = 1
	st.fsCamAnimActive = false
	st.AutoFitPending = true
}

func (st *BlockState) finishExitAnimation() {
	st.fsAnimActive = false
	st.fsAnimEntering = false
	st.fsVisualProgress = 0
	st.fsCamAnimActive = false
	st.fsInlineJustLanded = true
	if st.isInlineRendered() {
		st.fsFocusRestorePending = true
		st.fsFocusRestoreUntil = time.Now().Add(150 * time.Millisecond)
	} else {
		st.fsFocusRestorePending = false
		st.fsFocusRestoreUntil = time.Time{}
	}

	unchanged := st.canReuseSavedInlineCam()
	if unchanged {
		st.Camera = st.fsSavedInlineCam
		st.CameraInit = true
		st.AutoFitPending = false
	} else if st.fsCamToValid {
		st.Camera = st.fsCamTo
		st.CameraInit = true
		st.AutoFitPending = false
	} else {
		st.AutoFitPending = true
	}
	if w, h := st.expectedCanvasSize(false); w > 0 && h > 0 {
		st.LastCanvasW, st.LastCanvasH = w, h
	} else {
		st.LastCanvasW, st.LastCanvasH = 0, 0
	}
}

func (st *BlockState) consumeFullscreenFocusRestore() bool {
	if !st.fsFocusRestorePending {
		return false
	}
	st.fsFocusRestorePending = false
	until := st.fsFocusRestoreUntil
	st.fsFocusRestoreUntil = time.Time{}
	if !until.IsZero() && time.Now().After(until) {
		return false
	}
	return true
}

// CancelFullscreen immediately clears fullscreen, animation, edit, and popup states
// without scheduling focus restoration (used when the block is deleted or converted).
func (st *BlockState) CancelFullscreen() {
	if st == nil {
		return
	}
	st.Fullscreen = false
	st.fsAnimActive = false
	st.fsAnimEntering = false
	st.fsAnimStart = time.Time{}
	st.fsAnimFromProgress = 0
	st.fsVisualProgress = 0
	st.fsCamAnimActive = false
	st.fsCamProgress = 0
	st.fsCamFromValid = false
	st.fsCamToValid = false
	st.fsInlineJustLanded = false
	st.fsFocusRestorePending = false
	st.fsFocusRestoreUntil = time.Time{}
	st.fsBorderFocused = false
	st.fsEscHintStart = time.Time{}
	st.fsEscHintShown = false
	st.inlineBodyMountedThisFrame = false
	st.inlineRenderedThisFrame = false
	st.inlineRenderedLastFrame = false
	st.EditingID = 0
	st.EditDraft = ""
	st.EditCompose = ""
	st.editLastLayoutText = ""
	st.EditFocusPending = false
	st.ComposeText = ""
	st.LinkNodeID = 0
	st.LinkFocusPending = false
	st.LinkBrokenNotice = false
	st.ExportMenuOpen = false
	st.ShortcutsOpen = false
	st.ImportResult = nil
	st.ImportUndoBefore = ""
	st.ImportUndoAfter = ""
	st.Panning = false
	st.SpaceHeld = false
	st.SpaceUsedForPan = false
	st.lastKeyMod = 0
	st.resetBoxSelect()
	st.clearMultiSelect()
	st.resetDrag()
	st.Measure.ClearTextOverride()
	st.SetEditorBounds(ui.Rect{})
}

func (st *BlockState) snapFullscreenTransition() {
	st.fsAnimActive = false
	st.fsAnimEntering = false
	if st.Fullscreen {
		st.fsVisualProgress = 1
		st.fsCamAnimActive = false
		st.AutoFitPending = true
		return
	}
	st.finishExitAnimation()
}

// ExitFullscreen exits fullscreen mode cleanly, collapsing smoothly back to the
// inline card and restoring or refitting the inline camera.
func (st *BlockState) ExitFullscreen(cb Callbacks) {
	if st == nil {
		return
	}
	st.prepareFullscreenTransition(cb)
	if !st.Fullscreen && !st.fsAnimActive {
		return
	}
	if !st.Fullscreen && st.fsAnimActive && !st.fsAnimEntering && st.shouldAnimateFullscreen() {
		return
	}
	wasFullscreen := st.Fullscreen
	st.Fullscreen = false
	st.fsFocusRestorePending = false
	st.fsFocusRestoreUntil = time.Time{}
	unchanged := st.canReuseSavedInlineCam()

	if st.shouldAnimateFullscreen() && (wasFullscreen || st.fsVisualProgress > 0) {
		fromP := float32(1)
		if st.fsAnimActive {
			fromP = clampFloat32(st.fsVisualProgress, 0, 1)
		}
		st.fsAnimActive = true
		st.fsAnimEntering = false
		st.fsAnimFromProgress = fromP
		st.fsVisualProgress = fromP
		st.fsAnimStart = time.Time{}
		st.fsCamProgress = 0
		if st.View == ViewMap && st.Root != nil {
			st.fsCamAnimActive = true
			st.fsCamFrom = st.Camera
			st.fsCamFromW, st.fsCamFromH = st.LastCanvasW, st.LastCanvasH
			st.fsCamFromValid = st.CameraInit && st.LastCanvasW > 0 && st.LastCanvasH > 0
			if unchanged && st.fsSavedInlineCanvasW > 0 && st.fsSavedInlineCanvasH > 0 {
				st.fsCamTo = st.fsSavedInlineCam
				st.fsCamToW, st.fsCamToH = st.fsSavedInlineCanvasW, st.fsSavedInlineCanvasH
				st.fsCamToValid = true
			} else {
				st.fsCamToValid = false
			}
		} else {
			st.fsCamAnimActive = false
		}
		st.AutoFitPending = false
		return
	}

	st.fsCamToValid = false
	st.finishExitAnimation()
}

func mindMapHeaderHeight() float32 {
	if theme.GlassShellEnabled() {
		return theme.GlassCapsuleHeight + 2*theme.GlassShellPad
	}
	return theme.HeightLarge
}

func mindMapHintBandHeight() float32 {
	if theme.GlassShellEnabled() {
		return theme.GlassCapsuleHeight + theme.Space4 + theme.GlassShellPad
	}
	return theme.HeightControl
}

func (st *BlockState) inlineCanvasHeight(cfg Config) float32 {
	height := cfg.InlineHeightDIP()
	if theme.GlassShellEnabled() && st.editorBoundsValid && st.editorBounds.H > 0 {
		// Leave room for the title of the note and the card's own controls on short windows.
		maxHeight := st.editorBounds.H * 0.60
		if cfg.ShowHints && st.View != ViewSource {
			maxHeight -= mindMapHintBandHeight()
		}
		height = min(height, max(maxHeight, (Config{Height: HeightCompact}).InlineHeightDIP()))
	}
	return height
}

func (st *BlockState) inlinePlaceholderInnerHeight(cfg Config) float32 {
	h := mindMapHeaderHeight() + st.inlineCanvasHeight(cfg)
	if cfg.ShowHints && st.View != ViewSource {
		h += mindMapHintBandHeight()
	}
	return h
}

func lerpFloat32(a, b, t float32) float32 {
	return a + (b-a)*t
}

func lerpRect(a, b ui.Rect, t float32) ui.Rect {
	return ui.Rect{
		X: lerpFloat32(a.X, b.X, t),
		Y: lerpFloat32(a.Y, b.Y, t),
		W: lerpFloat32(a.W, b.W, t),
		H: lerpFloat32(a.H, b.H, t),
	}
}

func lerpCameraViewport(from, to Camera, fromW, fromH, toW, toH, curW, curH, t float32) Camera {
	t = max(0, min(t, 1))
	fromScale := from.Scale
	if fromScale <= 0 {
		fromScale = 1
	}
	toScale := to.Scale
	if toScale <= 0 {
		toScale = 1
	}
	scale := lerpFloat32(fromScale, toScale, t)
	if scale <= 0 {
		scale = 1
	}
	if fromW > 0 && fromH > 0 && toW > 0 && toH > 0 && curW > 0 && curH > 0 {
		fromCX := from.X + (fromW*0.5)/fromScale
		fromCY := from.Y + (fromH*0.5)/fromScale
		toCX := to.X + (toW*0.5)/toScale
		toCY := to.Y + (toH*0.5)/toScale
		cx := lerpFloat32(fromCX, toCX, t)
		cy := lerpFloat32(fromCY, toCY, t)
		return Camera{
			X:     cx - (curW*0.5)/scale,
			Y:     cy - (curH*0.5)/scale,
			Scale: scale,
		}
	}
	return Camera{
		X:     lerpFloat32(from.X, to.X, t),
		Y:     lerpFloat32(from.Y, to.Y, t),
		Scale: scale,
	}
}

// --- Inline & Fullscreen Render Entry Points ---

// RenderInline renders the interactive Ocean Paper MindMap block inside the note editor.
func (st *BlockState) RenderInline(id string, source string, cfg Config, focused bool, cb Callbacks) {
	c := ui.Current()
	st.tabFocusClaimedThisFrame = false
	st.inlineRenderedThisFrame = true
	st.inlineRenderedLastFrame = true
	st.SyncSource(source, cfg)
	st.lastCfg = cfg
	st.lastCfgSet = true
	st.reduceMotion = c.Preferences().ReduceMotion
	st.lastHasFocus = st.HasFocus()
	st.lastInlineFocused = focused || st.lastHasFocus || st.EditingID != 0
	if !st.IsFullscreenOverlayActive() {
		st.handleBlockShortcuts(false, cb)
	}
	pal := theme.Ocean()
	borderCol := pal.Hairline
	if st.lastInlineFocused {
		borderCol = pal.Accent
	}

	card := ui.Column().Key("mm-card-"+id).Style(style.Width(style.Fill), style.Overflow(style.Clip))
	if theme.GlassShellEnabled() {
		bui.GroupCardSurface(card).Style(style.Background(st.glassSurfaceBG(pal)))
	} else {
		card.Style(style.Radius(theme.RadiusLG), style.Background(pal.Paper), style.BorderWidth(1), style.BorderColor(borderCol))
	}
	if cr := card.LayoutBounds(); cr.W > 0 && cr.H > 0 {
		st.inlineCardRect = cr
		st.inlineCardRectValid = true
	}
	card.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if r.W > 0 && r.H > 0 {
			st.inlineCardRect = r
			st.inlineCardRectValid = true
		}
		if theme.GlassShellEnabled() && st.lastInlineFocused && r.W > 1 && r.H > 1 {
			p.Border(ui.Rect{X: r.X + 0.5, Y: r.Y + 0.5, W: r.W - 1, H: r.H - 1}, pal.Accent, 1, theme.RadiusMenuG)
		}
	})
	card.Children(func() {
		if st.IsFullscreenOverlayActive() {
			// Keep only one active interactive canvas mounted while fullscreen (or its exit
			// animation) is active, preserving the exact inline height to prevent scroll jump.
			placeholderH := st.inlinePlaceholderInnerHeight(cfg)
			box := ui.Column().Key("mm-inline-fs-placeholder-"+id).Style(style.Width(style.Fill), style.Height(placeholderH), style.Padding(theme.Space16), style.Align(style.Center), style.Justify(style.Center), style.Gap(theme.Space10), style.Background(pal.CodeBG))
			box.Children(func() {
				ui.Text(theme.Tr("正在全屏查看思维导图", "Mind map is open in fullscreen")).
					Style(style.FontSize(theme.FontSmall), style.TextColor(pal.TextSecondary), style.SingleLine(true))
				exitBtn := ui.ButtonBase().Key("mm-inline-fs-exit-"+id).
					Style(style.Height(theme.HeightChrome), style.Padding(0, theme.Space12, 0, theme.Space12), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).
					Label(theme.Tr("退出全屏", "Exit Fullscreen"))
				if theme.GlassShellEnabled() {
					bui.GlassControlSurface(exitBtn, false, false, false)
				} else {
					exitBtn.Style(style.Radius(theme.RadiusSM), style.BorderWidth(1), style.BorderColor(pal.BtnBorder), style.Background(pal.Paper),
						style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Hover)))
				}
				exitBtn.Children(func() {
					ui.Text(theme.Tr("退出全屏", "Exit Fullscreen")).
						Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Text), style.SingleLine(true))
				})
				exitBtn.OnClick(func() {
					st.ExitFullscreen(cb)
					bui.InvalidateContext(c)
				})
			})
			return
		}
		st.renderHeader(id, false, cb)
		if st.IsFullscreenOverlayActive() {
			// Fullscreen was just toggled on during header click; defer body/hint rendering
			// to RenderFullscreen in this frame so handles/ScrollState are never bound twice.
			bui.InvalidateContext(c)
			return
		}
		st.inlineBodyMountedThisFrame = true
		st.renderBody(id, st.inlineCanvasHeight(cfg), false, cb)
		if cfg.ShowHints && st.View != ViewSource {
			st.renderHintBar(id, cb)
		}
	})
}

// RenderFullscreen renders the full-window interactive MindMap overlay when Fullscreen is active.
func (st *BlockState) RenderFullscreen(id string, source string, cfg Config, cb Callbacks) {
	c := ui.Current()
	if st == nil {
		return
	}
	if !st.IsFullscreenOverlayActive() {
		st.inlineBodyMountedThisFrame = false
		st.inlineRenderedLastFrame = false
		st.inlineRenderedThisFrame = false
		return
	}
	st.inlineRenderedLastFrame = st.inlineRenderedThisFrame
	st.inlineRenderedThisFrame = false
	if st.inlineBodyMountedThisFrame {
		// RenderInline already mounted live handles in this frame; defer overlay mount to next frame.
		st.inlineBodyMountedThisFrame = false
		bui.InvalidateContext(c)
		return
	}
	st.tabFocusClaimedThisFrame = false
	st.SyncSource(source, cfg)
	st.lastCfg = cfg
	st.lastCfgSet = true
	st.reduceMotion = c.Preferences().ReduceMotion
	pal := theme.Ocean()

	if st.fsAnimActive {
		if st.reduceMotion || !st.hasValidFullscreenTransitionCoords() {
			st.snapFullscreenTransition()
			if !st.Fullscreen {
				bui.InvalidateContext(c)
				return
			}
		} else {
			now := c.Now()
			if now.IsZero() {
				now = time.Now()
			}
			if st.fsAnimStart.IsZero() {
				st.fsAnimStart = now
			}
			if st.fsAnimEntering {
				dur := time.Duration(float64(fsEnterDuration) * float64(max(1-st.fsAnimFromProgress, 0)))
				if dur <= 0 {
					st.fsAnimActive = false
					st.fsVisualProgress = 1
					st.fsCamProgress = 1
				} else {
					rawT := clampFloat32(float32(now.Sub(st.fsAnimStart))/float32(dur), 0, 1)
					eased := fsTransitionEase(rawT)
					st.fsCamProgress = eased
					st.fsVisualProgress = st.fsAnimFromProgress + (1-st.fsAnimFromProgress)*eased
					if rawT >= 1 {
						st.fsAnimActive = false
						st.fsVisualProgress = 1
					}
				}
			} else {
				dur := time.Duration(float64(fsExitDuration) * float64(max(st.fsAnimFromProgress, 0)))
				if dur <= 0 {
					st.fsCamProgress = 1
					st.finishExitAnimation()
					bui.InvalidateContext(c)
				} else {
					rawT := clampFloat32(float32(now.Sub(st.fsAnimStart))/float32(dur), 0, 1)
					eased := fsTransitionEase(rawT)
					st.fsCamProgress = eased
					st.fsVisualProgress = st.fsAnimFromProgress * (1 - eased)
					if rawT >= 1 {
						st.finishExitAnimation()
						bui.InvalidateContext(c)
					}
				}
			}
		}
	}

	st.lastHasFocus = st.HasFocus()
	if st.Fullscreen && !st.fsAnimActive {
		st.handleBlockShortcuts(true, cb)
	}
	if st.Fullscreen && st.View == ViewOutline && st.EditingID == 0 && st.LinkNodeID == 0 && !st.OutlineHandle.FocusWithin() {
		toggleFoldAll := func() {
			st.outlineToggleFoldAll()
			bui.InvalidateContext(c)
		}
		ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyPeriod, toggleFoldAll)
		ui.Shortcut(ui.Cmd|ui.Alt, ui.KeySlash, toggleFoldAll)
		if !cb.ReadOnly {
			doRedo := func() {
				st.opRedo(cb)
				bui.InvalidateContext(c)
			}
			ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, doRedo)
			ui.Shortcut(ui.Cmd, ui.KeyY, doRedo)
			ui.Shortcut(ui.Cmd, ui.KeyZ, func() {
				st.opUndo(cb)
				bui.InvalidateContext(c)
			})
		}
	}

	winW, winH := bui.WindowSize(c)
	if winW > 0 && winH > 0 {
		st.fsWinW, st.fsWinH = winW, winH
	}
	tb := bui.TitleBar()
	st.fsHeaderH = max(tb.Height, mindMapHeaderHeight())

	overlayBG := pal.Paper
	if theme.GlassShellEnabled() {
		overlayBG = st.glassSurfaceBG(pal)
	}
	animatingOverlay := (st.fsAnimActive || !st.Fullscreen) && st.hasValidFullscreenTransitionCoords()
	bui.PersistentOverlayContent("mm-fullscreen-"+id, func() {
		var overlay ui.Element
		if animatingOverlay {
			initP := clampFloat32(st.fsVisualProgress, 0, 1)
			if st.fsAnimProgSig == nil {
				st.fsAnimProgSig = ui.NewSignal(initP)
			} else if st.fsAnimProgSig.Peek() != initP {
				bui.PostSignalSet(c, st.fsAnimProgSig, initP)
			}
			progSig := st.fsAnimProgSig
			inlineWin := st.inlineCardRect
			if !st.Fullscreen {
				targetH := st.inlinePlaceholderInnerHeight(cfg) + 2
				if targetH > 0 {
					inlineWin.H = targetH
				}
			}
			inlineWin = clipRect(inlineWin, st.editorBounds)
			fullWin := ui.Rect{X: 0, Y: 0, W: winW, H: winH}
			if fullWin.W <= 0 || fullWin.H <= 0 {
				fullWin = st.editorBounds
			}
			baseRadius := theme.RadiusLG
			borderCol := pal.Hairline
			if theme.GlassShellEnabled() {
				baseRadius = theme.RadiusMenuG
				borderCol = pal.Glass(false).PaperBorder
			}
			if st.fsBorderFocused {
				borderCol = pal.Accent
			}
			overlay = ui.Column().Key("mm-fullscreen-"+id).Style(
				style.Position(style.Absolute),
				style.Background(overlayBG),
				style.BorderWidth(1),
				style.Overflow(style.Clip),
				style.Dynamic(func() style.Attr {
					p := clampFloat32(progSig.Get(), 0, 1)
					cur := lerpRect(inlineWin, fullWin, p)
					radius := baseRadius * (1 - p)
					borderAlpha := 1 - p
					attrs := []style.Attr{
						style.Left(cur.X), style.Top(cur.Y), style.Width(cur.W), style.Height(cur.H),
						style.BorderColor(borderCol.Alpha(borderAlpha)),
					}
					if radius > 0.05 {
						attrs = append(attrs, style.Radius(radius))
					} else {
						attrs = append(attrs, style.Radius(0))
					}
					return style.Of(attrs...)
				}),
			)
			if st.fsAnimActive {
				overlay.DrawOver(func(pt *ui.Painter, _ ui.Rect) {
					if !st.fsAnimActive {
						return
					}
					tNow := pt.Now()
					if tNow.IsZero() {
						tNow = time.Now()
					}
					if st.fsAnimEntering {
						dur := time.Duration(float64(fsEnterDuration) * float64(max(1-st.fsAnimFromProgress, 0)))
						if dur <= 0 {
							st.fsAnimActive = false
							st.fsVisualProgress = 1
							st.fsCamProgress = 1
							bui.PostSignalSet(c, progSig, 1)
							bui.InvalidateContext(c)
							return
						}
						rawT := clampFloat32(float32(tNow.Sub(st.fsAnimStart))/float32(dur), 0, 1)
						eased := fsTransitionEase(rawT)
						st.fsCamProgress = eased
						st.fsVisualProgress = st.fsAnimFromProgress + (1-st.fsAnimFromProgress)*eased
						bui.PostSignalSet(c, progSig, st.fsVisualProgress)
						if st.CanvasHandle.Valid() {
							st.CanvasHandle.Repaint()
						}
						if rawT >= 1 {
							st.fsAnimActive = false
							st.fsVisualProgress = 1
							bui.InvalidateContext(c)
						} else {
							pt.AnimationFrame()
						}
					} else {
						dur := time.Duration(float64(fsExitDuration) * float64(max(st.fsAnimFromProgress, 0)))
						if dur <= 0 {
							st.fsCamProgress = 1
							st.finishExitAnimation()
							bui.PostSignalSet(c, progSig, 0)
							bui.InvalidateContext(c)
							return
						}
						rawT := clampFloat32(float32(tNow.Sub(st.fsAnimStart))/float32(dur), 0, 1)
						eased := fsTransitionEase(rawT)
						st.fsCamProgress = eased
						st.fsVisualProgress = st.fsAnimFromProgress * (1 - eased)
						bui.PostSignalSet(c, progSig, st.fsVisualProgress)
						if st.CanvasHandle.Valid() {
							st.CanvasHandle.Repaint()
						}
						if rawT >= 1 {
							st.finishExitAnimation()
							bui.InvalidateContext(c)
						} else {
							pt.AnimationFrame()
						}
					}
				})
			}
			if !st.Fullscreen {
				overlay.IgnoreInput(true)
			}
		} else {
			overlay = ui.Column().Key("mm-fullscreen-"+id).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Background(overlayBG), style.Overflow(style.Clip))
			if !st.Fullscreen {
				overlay.IgnoreInput(true)
			}
		}
		hadModalPopup := st.TutorialOpen || st.ShortcutsOpen || st.ExportMenuOpen || st.ImportResult != nil
		overlay.Children(func() {
			st.renderHeader(id+"-fs", true, cb)
			if !st.IsFullscreenOverlayActive() && !animatingOverlay {
				bui.InvalidateContext(c)
				return
			}
			st.renderBody(id+"-fs", 0, true, cb)
			if cfg.ShowHints && st.View != ViewSource {
				st.renderHintBar(id+"-fs", cb)
			}
			if st.Fullscreen && !st.fsAnimActive && !st.fsEscHintShown {
				st.renderFullscreenEscHint(id, cfg)
			}
		})
		overlay.OverlayShortcut(0, ui.KeyEscape, func() {
			if !(st.Fullscreen && !hadModalPopup && st.EditingID == 0 && !st.EditFocusPending && st.EditCompose == "" &&
				st.LinkNodeID == 0 && !st.LinkFocusPending && !st.LinkComposing &&
				st.ComposeText == "" && !st.OutlineComposing && !st.SourceComposing &&
				!st.FindHandle.Focused() && !st.FindFocusPending && !st.FindComposing &&
				!(st.FindOpen && st.FindBarHandle.FocusWithin()) &&
				!st.OutlineHandle.FocusWithin()) {
				return
			}
			switch {
			case st.BoxSelecting:
				st.resetBoxSelect()
			case st.Panning:
				st.Panning = false
			case st.DragActive || st.DragNodeID != 0:
				st.resetDrag()
			case st.FindOpen:
				st.CloseFind()
			case st.View == ViewMap && st.hasMultiSelect():
				st.clearMultiSelect()
			case st.View == ViewOutline && st.OutlineZoomID != 0:
				if cur := st.outlineActiveRoot(); cur != nil && cur != st.Root && !cur.IsTopic() && cur.Parent != st.Root {
					st.OutlineZoomID = cur.Parent.ID
				} else {
					st.OutlineZoomID = 0
				}
			default:
				st.ExitFullscreen(cb)
			}
			bui.InvalidateContext(c)
		})
	})
}

func (st *BlockState) renderFullscreenEscHint(id string, cfg Config) {
	c := ui.Current()
	now := c.Now()
	if now.IsZero() {
		now = time.Now()
	}
	if st.fsEscHintStart.IsZero() {
		st.fsEscHintStart = now
	}
	elapsed := now.Sub(st.fsEscHintStart)
	if elapsed >= fsEscHintTotal {
		st.fsEscHintShown = true
		return
	}
	initAlpha := float32(1)
	if elapsed > fsEscHintHold {
		initAlpha = clampFloat32(1-float32(elapsed-fsEscHintHold)/float32(fsEscHintFade), 0, 1)
	}
	if st.fsEscAlphaSig == nil {
		st.fsEscAlphaSig = ui.NewSignal(initAlpha)
	} else if st.fsEscAlphaSig.Peek() != initAlpha {
		bui.PostSignalSet(c, st.fsEscAlphaSig, initAlpha)
	}
	alphaSig := st.fsEscAlphaSig
	pal := theme.Ocean()
	bottomOffset := theme.Space20
	if cfg.ShowHints && st.View != ViewSource {
		bottomOffset = mindMapHintBandHeight() + theme.Space12
	}
	hint := ui.Row().Key("mm-fs-esc-hint-"+id).Style(
		style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(bottomOffset), style.Justify(style.Center),
		style.Opacity(alphaSig),
	).IgnoreInput(true)
	if elapsed < fsEscHintHold && c != nil {
		wait := fsEscHintHold - elapsed + 10*time.Millisecond
		cancel := c.After(wait, func() {
			if hint.Valid() {
				hint.Repaint()
			}
		})
		ui.OnCleanup(func() {
			if cancel != nil {
				cancel()
			}
		})
	}
	hint.DrawOver(func(pt *ui.Painter, _ ui.Rect) {
		tNow := pt.Now()
		if tNow.IsZero() {
			tNow = time.Now()
		}
		el := tNow.Sub(st.fsEscHintStart)
		if el >= fsEscHintTotal {
			st.fsEscHintShown = true
			bui.PostSignalSet(c, alphaSig, 0)
			bui.InvalidateContext(c)
			return
		}
		if el > fsEscHintHold {
			a := clampFloat32(1-float32(el-fsEscHintHold)/float32(fsEscHintFade), 0, 1)
			bui.PostSignalSet(c, alphaSig, a)
			pt.AnimationFrame()
		}
	})
	hint.Children(func() {
		ui.Row().Style(style.Padding(theme.Space4, theme.Space12), style.Radius(theme.RadiusPill), style.Background(pal.Menu.Alpha(0.92)), style.BorderWidth(1), style.BorderColor(pal.Hairline), style.Align(style.Center)).Children(func() {
			ui.Text(theme.Tr("Esc 退出全屏", "Esc to exit")).
				Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.TextSecondary), style.SingleLine(true))
		})
	})
}

// --- Header Bar ---

func (st *BlockState) renderHeader(id string, fullscreen bool, cb Callbacks) {
	c := ui.Current()
	pal := theme.Ocean()
	glass := theme.GlassShellEnabled()
	narrow := !fullscreen && st.inlineCardRectValid && st.inlineCardRect.W > 0 && st.inlineCardRect.W < 520
	compact := glass && narrow
	if glass && fullscreen {
		winW, _ := bui.WindowSize(c)
		if winW > 0 {
			compact = winW < 520
		} else if st.editorBoundsValid {
			compact = st.editorBounds.W < 520
		}
	}
	hdrPadX, hdrGap := theme.Space6, theme.Space6
	btnSize, btnRadius := theme.HeightChrome, theme.RadiusSM
	if glass {
		hdrPadX = theme.GlassShellPad
		btnSize, btnRadius = theme.GlassCapsuleBtnSize, theme.RadiusPill
		if compact {
			hdrPadX, hdrGap = theme.Space4, theme.Space4
			btnSize = theme.IconButtonBox
		}
	}
	hdrH := mindMapHeaderHeight()
	var tb ui.TitleBar
	if fullscreen {
		tb = bui.TitleBar()
		hdrH = max(tb.Height, hdrH)
	}
	hdrAttrs := []style.Attr{style.Width(style.Fill), style.Height(hdrH), style.NoShrink(true), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(hdrGap)}
	if fullscreen {
		hdrAttrs = append(hdrAttrs, style.Padding(0, hdrPadX+tb.Right, 0, hdrPadX+tb.Left))
	} else {
		hdrAttrs = append(hdrAttrs, style.Padding(0, hdrPadX))
	}
	if !glass {
		hdrAttrs = append(hdrAttrs, style.Background(pal.Paper))
	}
	hdr := ui.Row().Key("mm-hdr-" + id).Style(hdrAttrs...)
	hdr.OnScroll(swallowScroll)
	if st.View == ViewMap {
		st.keepCanvasButtonFocus(hdr)
	}
	if !glass {
		hdr.DrawOver(func(p *ui.Painter, r ui.Rect) {
			p.Line(r.X, r.Y+r.H-0.5, r.X+r.W, r.Y+r.H-0.5, 1, pal.Hairline)
		})
	}
	renderFullscreenBtn := func() {
		fsIcon := icons.Maximize
		fsTip := theme.Tr("全屏", "Fullscreen")
		fsShortcut := ""
		if fullscreen {
			fsIcon = icons.Close
			fsTip = theme.Tr("退出全屏", "Exit fullscreen")
			fsShortcut = "Esc"
		}
		fsBtn := st.keepCanvasButtonFocus(bui.IconButton(fsIcon, bui.IconButtonOptions{
			ID:       "mm-fs-" + id,
			Label:    fsTip,
			Tooltip:  fsTip,
			Shortcut: fsShortcut,
			Size:     btnSize,
			IconSize: theme.IconAction,
			Radius:   btnRadius,
		}))
		fsBtn.OnClick(func() {
			if fullscreen {
				st.ExitFullscreen(cb)
			} else {
				st.EnterFullscreen(cb)
			}
			bui.InvalidateContext(c)
		})
	}

	hdr.Children(func() {
		renderSegmented := func() {
			// Neutral-ring segmented view switcher (导图 / 大纲 / 源码).
			leftGroup := ui.Row().Key("mm-hdr-left-"+id).Style(style.Align(style.Center), style.Gap(theme.Space6), style.NoShrink(true))
			leftGroup.Children(func() {
				seg := ui.Row().Key("mm-seg-"+id).Style(style.Align(style.Center), style.Gap(theme.Space2), style.NoShrink(true))
				if glass {
					bui.GlassCapsuleSurface(seg).Style(style.Padding(0, theme.Space4))
				}
				// Holding ⌘ while the block owns focus reveals each tab's ⌘1/2/3 keycap,
				// the same way browsers surface tab numbers.
				scoped := fullscreen || st.HasFocus() || st.EditingID != 0
				showDigits := scoped && isMMPrimaryMod(c.Modifiers()) && !compact
				seg.Children(func() {
					tabs := []struct {
						mode  ViewMode
						icon  icons.Icon
						label string
					}{
						{ViewMap, icons.Diagram, theme.Tr("导图", "Map")},
						{ViewOutline, icons.ListBullet, theme.Tr("大纲", "Outline")},
						{ViewSource, icons.Source, theme.Tr("源码", "Source")},
					}
					for _, tab := range tabs {
						t := tab
						active := st.View == t.mode
						btnAttrs := []style.Attr{style.Height(btnSize), style.Radius(btnRadius), style.Align(style.Center), style.Gap(theme.Space4), style.Cursor(style.CursorPointer), style.NoShrink(true)}
						if compact {
							btnAttrs = append(btnAttrs, style.Width(btnSize), style.Padding(0), style.Justify(style.Center))
						} else if narrow {
							btnAttrs = append(btnAttrs, style.Padding(0, theme.Space6))
						} else {
							btnAttrs = append(btnAttrs, style.Padding(0, theme.Space8))
						}
						btn := ui.ButtonBase().Key("mm-tab-" + id + "-" + string(t.mode)).Style(btnAttrs...).Label(t.label)
						fg := pal.TextSecondary
						if active {
							fg = pal.Text
						}
						if glass {
							bui.GlassBareControlSurface(btn, false, false, active, !active)
						} else {
							bg := style.Transparent
							border := style.Transparent
							if active {
								bg = pal.Selected
								border = pal.SelectedBorder
							} else {
								btn.Style(style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Hover)))
							}
							bui.AnimateSurfaceColors(btn, bg, border, active)
						}
						sc := viewShortcutLabel(t.mode)
						if !showDigits {
							bui.TooltipShortcut(btn, t.label, sc)
						}
						st.keepCanvasButtonFocus(btn)
						btn.Children(func() {
							icons.DrawAnimated(t.icon, theme.IconInline, pal.DuoIconColors(fg), active)
							if !compact {
								ui.Text(t.label).Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(fg), style.SingleLine(true))
							}
							if showDigits {
								bui.Keycap(sc)
							}
						})
						btn.OnClick(func() {
							st.SwitchView(t.mode, true, cb)
							bui.InvalidateContext(c)
						})
					}
				})
			})
		}

		if fullscreen {
			fsLeft := ui.Row().Key("mm-hdr-fs-left-"+id).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Height(style.Fill), style.Align(style.Center), style.Gap(theme.Space6)).DragWindow()
			fsLeft.Children(func() {
				if glass {
					exitWrap := ui.Row().Key("mm-fs-exit-wrap-"+id).Style(style.Align(style.Center), style.NoShrink(true))
					bui.GlassCapsuleSurface(exitWrap).Style(style.Padding(0, theme.Space4))
					exitWrap.Children(renderFullscreenBtn)
				} else {
					renderFullscreenBtn()
				}
				if st.Root != nil {
					if title := strings.TrimSpace(st.Root.Text); title != "" {
						ui.Text(title).
							Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.FontWeight(style.Weight(
								theme.WeightControl)), style.TextColor(pal.Text), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
					}
				}
			})
			renderSegmented()
		} else {
			renderSegmented()
		}

		// Right: Context-aware actions tailored to the active view.
		renderRightActions := func() {
			actions := ui.Row().Key("mm-act-"+id).Style(style.Align(style.Center), style.Gap(theme.Space2), style.NoShrink(true))
			if glass {
				bui.GlassCapsuleSurface(actions).Style(style.Padding(0, theme.Space4))
				if compact {
					actions.Style(style.Shrink(1), style.MinWidth(0), style.Overflow(style.Clip))
				}
			}
			renderActions := func() {
				// Undo / Redo chrome buttons in Map and Outline views.
				if st.View != ViewSource && !cb.ReadOnly {
					st.renderHeaderHistoryBtn("mm-undo-"+id, false, st.canUndo(cb), btnSize, btnRadius, theme.Tr("撤销", "Undo"), mmShortcutLabel("⌘Z", "Ctrl+Z"), func() {
						st.opUndo(cb)
						st.focusCanvas(cb)
						bui.InvalidateContext(c)
					})
					st.renderHeaderHistoryBtn("mm-redo-"+id, true, st.canRedo(cb), btnSize, btnRadius, theme.Tr("重做", "Redo"), mmShortcutLabel("⌘⇧Z", "Ctrl+Y"), func() {
						st.opRedo(cb)
						st.focusCanvas(cb)
						bui.InvalidateContext(c)
					})
					ui.Box().Style(style.Width(1), style.Height(theme.Space12), style.Margin(0, theme.Space2), style.Background(pal.Hairline), style.NoShrink(true))
				}

				switch st.View {
				case ViewMap:
					findTip := theme.Tr("查找节点", "Find in map")
					findBtn := bui.IconButton(icons.FindSearch, bui.IconButtonOptions{
						ID:       "mm-find-" + id,
						Label:    findTip,
						Tooltip:  findTip,
						Shortcut: mmShortcutLabel("⌘F", "Ctrl+F"),
						Size:     btnSize,
						IconSize: theme.IconAction,
						Radius:   btnRadius,
						Active:   st.FindOpen,
					})
					findBtn.OnClick(func() {
						if st.FindOpen {
							st.CloseFind()
							st.focusCanvas(cb)
						} else {
							st.OpenFind()
						}
						bui.InvalidateContext(c)
					})

					layIcon := icons.AlignLeft
					layTip := theme.Tr("切换为左右平衡布局", "Switch to balanced layout")
					if st.Layout == LayoutBoth {
						layIcon = icons.Columns
						layTip = theme.Tr("切换为向右布局", "Switch to right-side layout")
					}
					layBtn := st.keepCanvasButtonFocus(bui.IconButton(layIcon, bui.IconButtonOptions{
						ID:       "mm-layout-" + id,
						Label:    layTip,
						Tooltip:  layTip,
						Shortcut: mmShortcutLabel("⌘⇧L", "Ctrl+Shift+L"),
						Size:     btnSize,
						IconSize: theme.IconAction,
						Radius:   btnRadius,
					}))
					layBtn.OnClick(func() {
						st.ToggleLayout()
						st.focusCanvas(cb)
						bui.InvalidateContext(c)
					})

					fitTip := theme.Tr("适配画布", "Fit to view")
					fitBtn := st.keepCanvasButtonFocus(bui.IconButton(icons.TbReset, bui.IconButtonOptions{
						ID:       "mm-fit-" + id,
						Label:    fitTip,
						Tooltip:  fitTip,
						Shortcut: mmShortcutLabel("⌘0", "Ctrl+0"),
						Size:     btnSize,
						IconSize: theme.IconAction,
						Radius:   btnRadius,
					}))
					fitBtn.OnClick(func() {
						st.AutoFitPending = true
						st.focusCanvas(cb)
						bui.InvalidateContext(c)
					})

				case ViewOutline:
					hasExpanded := st.outlineHasAnyExpanded()
					foldIcon := icons.UnfoldAll
					foldTip := theme.Tr("全部展开", "Expand all")
					if hasExpanded {
						foldIcon = icons.FoldAll
						foldTip = theme.Tr("全部折叠", "Collapse all")
					}
					foldBtn := st.keepCanvasButtonFocus(bui.IconButton(foldIcon, bui.IconButtonOptions{
						ID:       "mm-fold-all-" + id,
						Label:    foldTip,
						Tooltip:  foldTip,
						Shortcut: mmShortcutLabel("⌘⇧.", "Ctrl+Shift+."),
						Size:     btnSize,
						IconSize: theme.IconAction,
						Radius:   btnRadius,
					}))
					foldBtn.OnClick(func() {
						st.outlineToggleFoldAll()
						bui.InvalidateContext(c)
					})

				case ViewSource:
					now := c.Now()
					copied := !st.SourceCopiedUntil.IsZero() && now.Before(st.SourceCopiedUntil)
					if copied {
						if rem := st.SourceCopiedUntil.Sub(now); rem > 0 {
							bui.ScheduleInvalidate(rem + 5*time.Millisecond)
						}
					}
					copyIcon := icons.Copy
					copyTip := theme.Tr("复制源码", "Copy source")
					if copied {
						copyIcon = icons.Check
						copyTip = theme.Tr("已复制", "Copied")
					}
					copyBtn := bui.IconButton(copyIcon, bui.IconButtonOptions{
						ID:          "mm-src-copy-" + id,
						Label:       copyTip,
						Tooltip:     copyTip,
						Size:        btnSize,
						IconSize:    theme.IconAction,
						Radius:      btnRadius,
						Active:      copied,
						ActiveStyle: bui.ActiveAccentFlat,
					}).KeepFocus()
					copyBtn.OnClick(func() {
						src := st.LastSource
						if src == "" && st.Root != nil {
							src = SerializeMarkdown(st.Root)
						}
						bui.ServicesFrom(c).WriteClipboard(src)
						st.SourceCopiedUntil = c.Now().Add(1500 * time.Millisecond)
						bui.ScheduleInvalidate(1505 * time.Millisecond)
						bui.InvalidateContext(c)
					})
				}

				// Import & Export apply to structured views (Map & Outline); Source stays clean (Copy + Fullscreen).
				if st.View != ViewSource {
					if !cb.ReadOnly {
						impSpec := bui.TooltipSpec{
							Rows: []bui.TooltipRow{{
								Trigger: theme.Tr("导入", "Import"),
								Detail:  ".md / .opml / .mm / .xmind",
							}},
						}
						impBtn := st.keepCanvasButtonFocus(bui.IconButton(icons.Upload, bui.IconButtonOptions{
							ID:          "mm-import-" + id,
							Label:       theme.Tr("导入 (.md / .opml / .mm / .xmind)", "Import (.md / .opml / .mm / .xmind)"),
							TooltipSpec: &impSpec,
							Size:        btnSize,
							IconSize:    theme.IconAction,
							Radius:      btnRadius,
						}))
						impBtn.OnClick(func() {
							st.triggerImport(cb)
							bui.InvalidateContext(c)
						})
					}

					expTip := theme.Tr("导出", "Export")
					expOpts := bui.IconButtonOptions{
						ID:       "mm-export-" + id,
						Label:    expTip,
						Size:     btnSize,
						IconSize: theme.IconAction,
						Radius:   btnRadius,
						Active:   st.ExportMenuOpen,
					}
					if !st.ExportMenuOpen {
						expOpts.Tooltip = expTip
					}
					expBtn := st.keepCanvasButtonFocus(bui.IconButton(icons.Download, expOpts))
					expBtn.OnClick(func() {
						st.ExportMenuOpen = !st.ExportMenuOpen
						if st.ExportMenuOpen {
							st.ShortcutsOpen = false
							st.LinkNodeID = 0
						}
						st.focusCanvas(cb)
						bui.InvalidateContext(c)
					})
				}

				if st.View != ViewSource && !st.effectiveCfg().ShowHints {
					scOpts := bui.IconButtonOptions{
						ID:       "mm-sc-hdr-" + id,
						Label:    theme.Tr("快捷键速查", "Keyboard shortcuts"),
						Shortcut: mmShortcutLabel("⌘⇧/", "Ctrl+Shift+/"),
						Size:     btnSize,
						IconSize: theme.IconAction,
						Radius:   btnRadius,
						Active:   st.ShortcutsOpen,
					}
					if !st.ShortcutsOpen {
						scOpts.Tooltip = theme.Tr("快捷键速查", "Keyboard shortcuts")
					}
					scBtn := st.keepCanvasButtonFocus(bui.IconButton(icons.HelpCircle, scOpts))
					scBtn.OnClick(func() {
						st.ShortcutsOpen = !st.ShortcutsOpen
						if st.ShortcutsOpen {
							st.ExportMenuOpen = false
							st.LinkNodeID = 0
							st.ImportResult = nil
						}
						if st.View == ViewMap {
							st.focusCanvas(cb)
						}
						bui.InvalidateContext(c)
					})
				}

				if !fullscreen {
					renderFullscreenBtn()
				}
			}
			actions.Children(func() {
				if !compact {
					renderActions()
					return
				}
				state := ensureScrollState(&st.actionScroll)
				strip := ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Height(style.Fill), style.Shrink(1), style.MinWidth(0), style.Gap(theme.Space2), style.Align(style.Center)).Key("mm-act-scroll-" + id).
					Scrollbars(false).TrackScroll(state)
				strip.OnScroll(func(ev ui.ScrollEvent) bool {
					if ev.DY != 0 && math.Abs(float64(ev.DY)) >= math.Abs(float64(ev.DX)) {
						state.ScrollTo(clampFloat32(state.X()+ev.DY, 0, state.MaxX()), state.Y())
						return true
					}
					return false
				})
				if !theme.GlassUsesOpaqueSurface(c.Preferences()) {
					maskHorizontalScrollEdge(strip, state, pal.Text)
				}
				strip.Children(renderActions)
			})
		}

		if fullscreen {
			fsRight := ui.Row().Key("mm-hdr-fs-right-"+id).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.End)).DragWindow()
			fsRight.Children(renderRightActions)
		} else {
			renderRightActions()
		}
	})
}

func maskHorizontalScrollEdge(strip ui.Element, scroll *ui.ScrollState, ink style.Color) {
	if scroll == nil || !strip.Valid() {
		return
	}
	type hEdge struct {
		over, left, right bool
		wBucket           int
	}
	ui.Watch(func() hEdge {
		x, maxX := scroll.X(), scroll.MaxX()
		return hEdge{
			over:    maxX > 1,
			left:    x > 1,
			right:   x < maxX-1,
			wBucket: int(strip.Bounds().W + 0.5),
		}
	}, func(st, _ hEdge) {
		if !strip.Valid() {
			return
		}
		if !st.over || (!st.left && !st.right) {
			strip.Mask()
			return
		}
		edge := min(theme.Space16/max(float32(st.wBucket), 1), 0.25)
		left, right := ink, ink
		if st.left {
			left = style.Transparent
		}
		if st.right {
			right = style.Transparent
		}
		strip.Mask(ui.Mask{Image: ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: left, At: 0}, {Color: ink, At: edge},
			{Color: ink, At: 1 - edge}, {Color: right, At: 1},
		}}})
	})
}

func (st *BlockState) renderHeaderHistoryBtn(key string, isRedo, enabled bool, size, radius float32, label, shortcut string, onClick func()) {
	pal := theme.Ocean()
	btnAttrs := []style.Attr{style.Width(size), style.Height(size), style.Align(style.Center), style.Justify(style.Center), style.Radius(radius), style.NoShrink(true)}
	if enabled {
		btnAttrs = append(btnAttrs, style.Cursor(style.CursorPointer))
		if !theme.GlassShellEnabled() {
			btnAttrs = append(btnAttrs, style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Selected)))
		}
	}
	hotSig := ui.NewSignal(false)
	btn := ui.ButtonBase().Key(key).Style(btnAttrs...).Disabled(!enabled).Label(label)
	st.keepCanvasButtonFocus(btn)
	if enabled {
		btn.OnHover(hotSig.Set)
		if theme.GlassShellEnabled() {
			bui.GlassControlSurface(btn, false, false, false)
		}
		bui.TooltipShortcut(btn, label, shortcut)
	}
	btn.Draw(func(p *ui.Painter, r ui.Rect) {
		fg := pal.TextSecondary.Alpha(0.32)
		if enabled {
			fg = pal.TextSecondary
			if hotSig.Peek() {
				fg = pal.Text
			}
		}
		cx := r.X + r.W*0.5
		cy := r.Y + r.H*0.5
		dir := float32(-1)
		if isRedo {
			dir = 1
		}
		var path ui.Path
		path.Cap(ui.RoundCap).Join(ui.RoundJoin)
		// Curved undo/redo shaft
		path.MoveTo(cx+dir*4.2, cy-2.0)
		path.LineTo(cx-dir*1.4, cy-2.0)
		path.CubeTo(cx-dir*5.0, cy-2.0, cx-dir*5.0, cy+3.5, cx-dir*1.0, cy+3.5)
		path.LineTo(cx+dir*2.4, cy+3.5)
		// Arrowhead at top tip
		path.MoveTo(cx+dir*2.0, cy-4.4)
		path.LineTo(cx+dir*4.6, cy-2.0)
		path.LineTo(cx+dir*2.0, cy+0.4)
		p.StrokePath(&path, 1.4, fg)
	})
	btn.OnClick(func() {
		if enabled && onClick != nil {
			onClick()
		}
	})
}

// --- Body Area (Map / Outline / Source + Floating Overlays) ---

func (st *BlockState) glassSurfaceBG(pal theme.Palette) style.Color {
	if st.View == ViewOutline {
		return pal.Paper
	}
	return pal.CodeBG
}

func (st *BlockState) renderBody(id string, fixedHeight float32, fullscreen bool, cb Callbacks) {
	pal := theme.Ocean()
	bodyAttrs := []style.Attr{style.Width(style.Fill), style.Overflow(style.Clip)}
	if !theme.GlassShellEnabled() {
		bodyBG := pal.CodeBG
		if st.View == ViewOutline {
			bodyBG = pal.Paper
		}
		bodyAttrs = append(bodyAttrs, style.Background(bodyBG))
	}
	if fullscreen {
		bodyAttrs = append(bodyAttrs, style.Grow(1), style.MinHeight(0))
	} else {
		bodyAttrs = append(bodyAttrs, style.Height(fixedHeight), style.Shrink(0))
	}
	body := ui.Box().Key("mm-body-" + id).Style(bodyAttrs...)
	body.Children(func() {
		switch st.View {
		case ViewOutline:
			st.renderOutlineView(id, fullscreen, cb)
		case ViewSource:
			st.renderSourceView(id, fullscreen, cb)
		default:
			st.renderCanvasView(id, fullscreen, cb)
		}

		if st.FindOpen && st.View == ViewMap {
			st.renderFindBar(id, cb)
		}
		if st.ExportMenuOpen {
			st.renderExportMenu(id, fixedHeight, cb)
		}
		if st.LinkNodeID != 0 {
			st.renderLinkPopover(id, cb)
		}
		if st.ShortcutsOpen {
			st.renderShortcutsPopover(id, cb)
		}
		if st.ImportResult != nil {
			st.renderImportResultCard(id, cb)
		}
	})
}

// --- Native GPU MindMap Canvas ---

type canvasTextClient struct {
	st     *BlockState
	cb     Callbacks
	c      *ui.Context
	canvas ui.Element
	cw, ch float32
}

func (tc *canvasTextClient) InsertText(s string, _ bool, _, _ int) {
	st := tc.st
	st.ComposeText = ""
	if st.LinkNodeID != 0 || st.TutorialOpen || st.ShortcutsOpen || st.ExportMenuOpen || st.ImportResult != nil || tc.cb.ReadOnly || st.DragActive {
		return
	}
	if st.EditingID != 0 {
		if st.EditFocusPending && (st.lastKeyMod&(ui.Cmd|ui.Ctrl|ui.Alt)) == 0 && isDirectEditText(s) {
			if st.EditSelectAll {
				st.EditDraft = s
				st.EditSelectAll = false
			} else {
				st.EditDraft += s
			}
			bui.InvalidateContext(tc.c)
		}
		return
	}
	if st.SpaceHeld && s == " " {
		return
	}
	if (st.lastKeyMod & (ui.Cmd | ui.Ctrl | ui.Alt)) != 0 {
		return
	}
	if isDirectEditText(s) {
		if n := st.selectedNode(); n != nil {
			st.beginEditWithText(n, s)
			bui.InvalidateContext(tc.c)
		}
	}
}

func (tc *canvasTextClient) Compose(s string, _ int, _ bool, _, _ int) {
	st := tc.st
	if st.EditingID != 0 || st.LinkNodeID != 0 || st.TutorialOpen || st.ShortcutsOpen || st.ExportMenuOpen || st.ImportResult != nil || tc.cb.ReadOnly || st.DragActive {
		st.ComposeText = ""
		return
	}
	if s != "" && (st.lastKeyMod&(ui.Cmd|ui.Ctrl|ui.Alt)) != 0 {
		return
	}
	st.ComposeText = s
	bui.InvalidateContext(tc.c)
}

func (tc *canvasTextClient) EndComposition() {
	if tc.st.ComposeText != "" {
		tc.st.ComposeText = ""
		bui.InvalidateContext(tc.c)
	}
}

func (tc *canvasTextClient) TextInputState() ui.TextInputState {
	st := tc.st
	b := tc.canvas.Bounds()
	caretR := ui.Rect{X: b.X + 8, Y: b.Y + 8, W: 2, H: 16}
	if sel := st.selectedNode(); sel != nil && sel.W > 0 && sel.H > 0 {
		sx, sy := st.Camera.WorldToScreen(sel.X, sel.Y-sel.H/2)
		scale := st.Camera.Scale
		if scale <= 0 {
			scale = 1
		}
		caretR = ui.Rect{
			X: b.X + clampFloat32(sx, 0, max(tc.cw-2, 0)),
			Y: b.Y + clampFloat32(sy, 0, max(tc.ch-16, 0)),
			W: 2,
			H: max(sel.H*scale, 16),
		}
	}
	nRunes := utf8.RuneCountInString(st.ComposeText)
	return ui.TextInputState{
		Caret: caretR,
		Text:  st.ComposeText,
		Start: nRunes,
		End:   nRunes,
	}
}

func (tc *canvasTextClient) Command(name string, run bool) bool {
	st := tc.st
	if st.EditingID != 0 || st.LinkNodeID != 0 {
		return false
	}
	switch name {
	case "selectAll":
		if run {
			st.opSelectAll()
			bui.InvalidateContext(tc.c)
		}
		return true
	case "copy":
		if run {
			ok := st.opCopy()
			bui.InvalidateContext(tc.c)
			return ok
		}
		return st.selectedNode() != nil || st.hasMultiSelect()
	case "cut":
		if tc.cb.ReadOnly {
			return false
		}
		if run {
			ok := st.opCut(tc.cb)
			bui.InvalidateContext(tc.c)
			return ok
		}
		return st.selectedNode() != nil || st.hasMultiSelect()
	case "paste", "pasteAndMatchStyle":
		if tc.cb.ReadOnly {
			return false
		}
		if run {
			ok := st.opPaste(tc.cb)
			bui.InvalidateContext(tc.c)
			return ok
		}
		return st.selectedNode() != nil
	case "undo":
		if tc.cb.ReadOnly {
			return false
		}
		if run {
			st.opUndo(tc.cb)
			bui.InvalidateContext(tc.c)
		}
		return st.canUndo(tc.cb)
	case "redo":
		if tc.cb.ReadOnly {
			return false
		}
		if run {
			st.opRedo(tc.cb)
			bui.InvalidateContext(tc.c)
		}
		return st.canRedo(tc.cb)
	case "delete":
		if tc.cb.ReadOnly {
			return false
		}
		if run {
			st.opDelete(tc.cb)
			bui.InvalidateContext(tc.c)
		}
		return st.selectedNode() != nil || st.hasMultiSelect()
	}
	return false
}

func (st *BlockState) renderCanvasView(id string, fullscreen bool, cb Callbacks) {
	c := ui.Current()
	pal := theme.Ocean()
	canvas := ui.Box().Key("mm-canvas-"+id).Style(style.Width(style.Fill), style.Height(style.Fill)).Focusable().FocusRing(false).Ref(&st.CanvasHandle)
	fsRestore := !fullscreen && st.consumeFullscreenFocusRestore()
	reqFocus, reqPreventScroll := st.consumeViewFocus()
	if (fsRestore || reqFocus) && st.EditingID == 0 && st.LinkNodeID == 0 && !(st.FindOpen && st.FindFocusPending) {
		if fsRestore || reqPreventScroll {
			canvas.Focus(ui.FocusOptions{PreventScroll: true})
		} else {
			canvas.Focus()
		}
		if fsRestore && cb.OnRequestFocus != nil {
			cb.OnRequestFocus()
		}
	}

	// Measure viewport size and ensure camera fits initially or after layout/resize.
	bounds := canvas.LayoutBounds()
	cw, ch := bounds.W, bounds.H
	hasMeasuredBounds := cw > 0 && ch > 0
	if !hasMeasuredBounds {
		cw, ch = st.expectedCanvasSize(fullscreen)
	}
	if !st.fsAnimActive && hasMeasuredBounds {
		if st.fsInlineJustLanded {
			if st.LastCanvasW <= 0 || st.LastCanvasH <= 0 ||
				math.Abs(float64(cw-st.LastCanvasW)) > 4 || math.Abs(float64(ch-st.LastCanvasH)) > 4 {
				st.AutoFitPending = true
			}
			st.fsInlineJustLanded = false
		} else if st.LastCanvasW > 0 &&
			(math.Abs(float64(cw-st.LastCanvasW)) > 24 || math.Abs(float64(ch-st.LastCanvasH)) > 24) {
			st.AutoFitPending = true
		}
	}
	if hasMeasuredBounds {
		st.LastCanvasW, st.LastCanvasH = cw, ch
	} else if st.LastCanvasW <= 0 || st.LastCanvasH <= 0 {
		st.LastCanvasW, st.LastCanvasH = cw, ch
	}
	findFocused := st.FindOpen && (st.FindFocusPending || st.FindHandle.Focused() || st.FindBarHandle.FocusWithin())
	canvasFocused := (canvas.Focused() || st.CanvasHandle.Focused()) &&
		st.EditingID == 0 && st.LinkNodeID == 0 && !findFocused
	st.LastCanvasFocused = canvasFocused
	if st.EditingID != 0 || st.EditFocusPending || st.LinkNodeID != 0 || findFocused ||
		(st.EditingID == 0 && st.LinkNodeID == 0 && !findFocused && canvas.Focused()) {
		st.tabFocusClaimedThisFrame = true
	}

	spaceAllowed := st.EditingID == 0 && st.LinkNodeID == 0 && !findFocused &&
		!st.TutorialOpen && !st.ShortcutsOpen && !st.ExportMenuOpen && st.ImportResult == nil && st.ComposeText == "" &&
		(canvasFocused || (fullscreen && !c.FocusTakesText()))
	if st.SpaceHeld && (!spaceAllowed || !c.KeyDown(ui.KeySpace)) {
		st.SpaceHeld = false
		st.SpaceUsedForPan = false
	}
	if (c.Modifiers() & (ui.Cmd | ui.Ctrl | ui.Alt)) == 0 {
		st.lastKeyMod = 0
	}
	spacePanReady := spaceAllowed && (st.SpaceHeld || c.KeyDown(ui.KeySpace))

	// Live-layout during inline editing or direct CJK IME composition using the exact
	// native text measurer so node geometry, Bezier curves, and the transparent inline
	// editor stay in 1:1 sync with zero frame lag.
	activeEditID := 0
	activeEditText := ""
	if !cb.ReadOnly && st.Root != nil {
		if st.EditingID != 0 {
			activeEditID = st.EditingID
			activeEditText = st.EditDraft + st.EditCompose
		} else if st.ComposeText != "" {
			if sel := st.selectedNode(); sel != nil {
				activeEditID = sel.ID
				activeEditText = st.ComposeText
			}
		}
	}
	if st.Root != nil && activeEditID != 0 {
		st.Measure.SetTextOverride(activeEditID, activeEditText)
		wb := st.ensureLayout()
		if !st.CameraInit || st.AutoFitPending {
			st.Camera = FitCamera(wb, cw, ch, 28, 22)
			st.CameraInit = true
			st.AutoFitPending = false
			st.EnsureVisiblePending = false
		} else if en := st.Root.FindByID(activeEditID); en != nil {
			scale := st.Camera.Scale
			if scale <= 0 {
				scale = 1
			}
			textChanged := activeEditText != st.editLastLayoutText
			st.editLastLayoutText = activeEditText
			if st.EnsureVisiblePending {
				st.EnsureVisiblePending = false
				st.ensureNodeVisible(en, cw, ch)
			} else if textChanged && en.W <= (cw-72)/scale {
				st.ensureNodeVisible(en, cw, ch)
			}
		}
	} else {
		st.Measure.ClearTextOverride()
	}

	// Enable direct typing & IME composition on the selected node when canvas owns focus.
	if !cb.ReadOnly && st.EditingID == 0 && st.LinkNodeID == 0 && st.Root != nil {
		canvas.TextClient(&canvasTextClient{st: st, cb: cb, c: c, canvas: canvas, cw: cw, ch: ch})
	}

	// Context menu (right-click on node or canvas).
	buildContextMenu := func(m *ui.Menu) {
		n := st.selectedNode()
		if n == nil {
			if !cb.ReadOnly {
				m.Item(theme.Tr("新建中心主题", "New Central Topic")).OnClick(func() {
					st.opAddTopic(nil, false, cb)
					bui.InvalidateContext(c)
				})
			}
			return
		}
		// 只留高频动作；移动、升降级、插入父节点、副本、全部折叠等
		// 已有快捷键、拖拽、底部提示或右下角按钮，不在菜单里重复。
		if !cb.ReadOnly {
			m.Item(theme.Tr("添加子节点", "Add Child")).Shortcut(0, ui.KeyTab).OnClick(func() {
				st.opAddChild(cb)
				bui.InvalidateContext(c)
			})
			if !n.IsTopic() {
				m.Item(theme.Tr("添加同级", "Add Sibling")).Shortcut(0, ui.KeyEnter).OnClick(func() {
					st.opAddSibling(cb)
					bui.InvalidateContext(c)
				})
			} else {
				m.Item(theme.Tr("新建中心主题", "New Central Topic")).Shortcut(0, ui.KeyEnter).OnClick(func() {
					st.opAddTopic(n, false, cb)
					bui.InvalidateContext(c)
				})
			}
			m.Separator()
		}
		m.Item(theme.Tr("复制", "Copy")).Shortcut(ui.Cmd, ui.KeyC).OnClick(func() {
			st.opCopy()
		})
		if !cb.ReadOnly {
			if !n.IsTopic() {
				m.Item(theme.Tr("剪切", "Cut")).Shortcut(ui.Cmd, ui.KeyX).OnClick(func() {
					st.opCut(cb)
					bui.InvalidateContext(c)
				})
			}
			m.Item(theme.Tr("粘贴", "Paste")).Shortcut(ui.Cmd, ui.KeyV).OnClick(func() {
				st.opPaste(cb)
				bui.InvalidateContext(c)
			})
			m.Separator()
			linkLbl := theme.Tr("链接", "Link")
			if strings.TrimSpace(n.Link) != "" {
				linkLbl = theme.Tr("编辑链接", "Edit Link")
			}
			m.Item(linkLbl).Shortcut(ui.Cmd, ui.KeyL).OnClick(func() {
				st.beginLinkEdit(n)
				bui.InvalidateContext(c)
			})
			if !n.IsTopic() {
				taskLbl := theme.Tr("设为任务", "Convert to Task")
				if n.Task != nil {
					taskLbl = theme.Tr("取消任务", "Remove Task")
				}
				m.Item(taskLbl).Shortcut(ui.Cmd|ui.Alt, ui.KeyT).OnClick(func() {
					st.opToggleTask(n, cb)
					bui.InvalidateContext(c)
				})
			}
		}
		if len(n.Children) > 0 {
			m.Separator()
			foldLbl := theme.Tr("折叠", "Fold")
			if n.Folded {
				foldLbl = theme.Tr("展开", "Unfold")
			}
			m.Item(foldLbl).Shortcut(0, ui.KeySpace).OnClick(func() {
				st.opToggleFold()
				bui.InvalidateContext(c)
			})
		}
		if !cb.ReadOnly && (isDeletable(n) || (st.hasMultiSelect() && st.multiSelectDeletableCount() > 0)) {
			m.Separator()
			delLbl := theme.Tr("删除", "Delete")
			if st.hasMultiSelect() {
				if cnt := st.multiSelectDeletableCount(); cnt > 0 {
					delLbl = theme.Tr(fmt.Sprintf("删除所选 (%d)", cnt), fmt.Sprintf("Delete Selected (%d)", cnt))
				}
			}
			delKey := ui.KeyBackspace
			if !theme.IsMacOS() {
				delKey = ui.KeyDelete
			}
			m.Item(delLbl).Shortcut(0, delKey).OnClick(func() {
				st.opDelete(cb)
				bui.InvalidateContext(c)
			})
		}
	}
	bui.ContextMenu(canvas, buildContextMenu)

	resolveCanvasCursor := func() style.CursorShape {
		cur := style.CursorDefault
		switch {
		case st.Panning || st.DragActive || st.TopicDragActive:
			cur = style.CursorGrabbing
		case st.BoxSelecting:
			cur = style.CursorDefault
		case st.canvasHovered && spacePanReady:
			cur = style.CursorGrab
		case st.canvasHovered && st.HoveredID != 0:
			switch st.HoveredHit {
			case HitLinkBadge, HitFoldBadge:
				cur = style.CursorPointer
			case HitCheckbox, HitHoverFold, HitHoverAdd:
				if !cb.ReadOnly {
					cur = style.CursorPointer
				}
			case HitNode:
				if !cb.ReadOnly && st.Root != nil {
					if hn := st.Root.FindByID(st.HoveredID); hn != nil {
						cur = style.CursorGrab
					}
				}
			}
		}
		return cur
	}
	resolveLinkTooltipID := func() int {
		if st.canvasHovered && st.HoveredID != 0 && st.HoveredHit == HitLinkBadge && st.EditingID == 0 && st.LinkNodeID == 0 && !st.DragActive && !st.Panning && !st.BoxSelecting && !spacePanReady && st.Root != nil {
			if hn := st.Root.FindByID(st.HoveredID); hn != nil && strings.TrimSpace(hn.Link) != "" {
				return st.HoveredID
			}
		}
		return 0
	}
	initCursor := resolveCanvasCursor()
	if st.canvasCursorSig == nil {
		st.canvasCursorSig = ui.NewSignal(initCursor)
	} else if st.canvasCursorSig.Peek() != initCursor {
		bui.PostSignalSet(c, st.canvasCursorSig, initCursor)
	}
	cursorSig := st.canvasCursorSig

	initTipID := resolveLinkTooltipID()
	if st.linkTooltipSig == nil {
		st.linkTooltipSig = ui.NewSignal(initTipID)
	} else if st.linkTooltipSig.Peek() != initTipID {
		bui.PostSignalSet(c, st.linkTooltipSig, initTipID)
	}
	linkTipSig := st.linkTooltipSig

	syncZoomPct := func() {
		pct := int(math.Round(float64(st.Camera.Scale * 100)))
		if pct <= 0 {
			pct = 100
		}
		txt := fmt.Sprintf("%d%%", pct)
		if st.zoomPctSig == nil {
			st.zoomPctSig = ui.NewSignal(txt)
		} else if st.zoomPctSig.Peek() != txt {
			bui.PostSignalSet(c, st.zoomPctSig, txt)
		}
	}
	syncZoomPct()

	syncHoverChrome := func() {
		if cur := resolveCanvasCursor(); cursorSig.Peek() != cur {
			cursorSig.Set(cur)
		}
		if tipID := resolveLinkTooltipID(); linkTipSig.Peek() != tipID {
			linkTipSig.Set(tipID)
		}
	}

	// Pointer, Scroll, Zoom, and Keyboard input handlers.
	canvas.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerMove:
			// A lost release (capture taken by another control) leaves no button
			// down: drop the stale gesture instead of panning / boxing / dragging on hover.
			if (st.Panning || st.BoxSelecting || st.DragNodeID != 0 || st.TopicDragID != 0) && ev.Pointer == ui.PointerMouse && ev.Pressure == 0 {
				st.releaselessMoves++
				if st.releaselessMoves >= 2 {
					st.releaselessMoves = 0
					hadTopicDrag := st.TopicDragID != 0
					st.endTopicDrag(true, cb)
					st.Panning = false
					st.resetBoxSelect()
					st.resetDrag()
					syncHoverChrome()
					if hadTopicDrag {
						bui.InvalidateContext(c)
					} else {
						canvas.Repaint()
					}
				}
			} else {
				st.releaselessMoves = 0
			}
			if st.Panning && st.Camera.Scale > 0 {
				st.fsCamAnimActive = false
				if st.SpaceHeld && math.Hypot(float64(ev.X-st.panStartX), float64(ev.Y-st.panStartY)) >= 4 {
					st.SpaceUsedForPan = true
				}
				dx := ev.X - st.PanLastX
				dy := ev.Y - st.PanLastY
				st.Camera.X -= dx / st.Camera.Scale
				st.Camera.Y -= dy / st.Camera.Scale
				st.PanLastX, st.PanLastY = ev.X, ev.Y
				if st.EditingID != 0 || st.LinkNodeID != 0 {
					bui.InvalidateContext(c)
				} else {
					canvas.Repaint()
				}
				return
			}
			if st.BoxSelecting {
				st.BoxCurrX, st.BoxCurrY = ev.X, ev.Y
				canvas.Repaint()
				return
			}
			if st.TopicDragID != 0 {
				st.moveTopicDrag(ev.X, ev.Y)
				syncHoverChrome()
				canvas.Repaint()
				return
			}
			if st.DragNodeID != 0 {
				st.DragCurrX, st.DragCurrY = ev.X, ev.Y
				if !st.DragActive {
					dx := float64(ev.X - st.DragStartX)
					dy := float64(ev.Y - st.DragStartY)
					if math.Hypot(dx, dy) >= 6 {
						st.DragActive = true
					}
				}
				if st.DragActive {
					outOfCanvas := st.LastCanvasW > 0 && st.LastCanvasH > 0 &&
						(ev.X < 0 || ev.X > st.LastCanvasW || ev.Y < 0 || ev.Y > st.LastCanvasH)
					if outOfCanvas {
						st.DragTargetID = 0
						st.DragPos = DropNone
					} else if dragged := st.Root.FindByID(st.DragNodeID); dragged != nil {
						wx, wy := st.Camera.ScreenToWorld(ev.X, ev.Y)
						target, pos := HitTestDropTarget(st.Root, dragged, wx, wy)
						if target != nil {
							st.DragTargetID = target.ID
							st.DragPos = pos
						} else {
							st.DragTargetID = 0
							st.DragPos = DropNone
						}
					}
				}
				syncHoverChrome()
				canvas.Repaint()
				return
			}
			if spacePanReady {
				if st.HoveredID != 0 || st.HoveredHit != HitNone {
					st.HoveredID = 0
					st.HoveredHit = HitNone
					syncHoverChrome()
					canvas.Repaint()
				}
				return
			}
			prevHovID, prevHovHit := st.HoveredID, st.HoveredHit
			st.refreshHoverAt(ev.X, ev.Y, cb.ReadOnly)
			if st.HoveredID != prevHovID || st.HoveredHit != prevHovHit {
				syncHoverChrome()
				canvas.Repaint()
			}

		case ui.PointerPress:
			// Decide action-button hits with the visibility state the user saw before this click clears it.
			actionsLive := st.canvasActionsLive()
			st.ExportMenuOpen = false
			st.ShortcutsOpen = false
			st.ImportResult = nil
			st.ImportUndoBefore = ""
			st.ImportUndoAfter = ""
			st.LinkNodeID = 0
			st.ComposeText = ""
			st.lastKeyMod = 0
			st.resetDrag()
			st.resetBoxSelect()
			if st.EditingID != 0 {
				st.finishEdit(true, cb)
			}
			wx, wy := st.Camera.ScreenToWorld(ev.X, ev.Y)
			activeID := st.HoveredID
			if !actionsLive {
				activeID = 0
			}
			hit := HitTestWithActions(st.Root, [2]int{activeID, 0}, cb.ReadOnly, wx, wy, st.Camera.Scale)

			if ev.Button == 1 {
				// Right-click selects hit node and focuses canvas before ContextMenu opens.
				st.RequestFocus(true)
				st.CanvasHandle.Focus()
				if cb.OnRequestFocus != nil {
					cb.OnRequestFocus()
				}
				if hit.Node != nil {
					if !st.SelectedIDs[hit.Node.ID] {
						st.setSingleSelection(hit.Node.ID)
					} else {
						st.SelectedID = hit.Node.ID
					}
				}
				bui.InvalidateContext(c)
				return
			}
			if ev.Button == 2 {
				// Middle-mouse drag pans the canvas anywhere, even over a node.
				st.RequestFocus(true)
				st.CanvasHandle.Focus()
				if cb.OnRequestFocus != nil {
					cb.OnRequestFocus()
				}
				if !st.fsAnimActive {
					st.Panning = true
					st.panButton = 2
					st.panStartX, st.panStartY = ev.X, ev.Y
					st.PanLastX, st.PanLastY = ev.X, ev.Y
				}
				canvas.Repaint()
				return
			}
			if ev.Button != 0 {
				return
			}

			// SpaceHeld is set only by an unmodified Space KeyDown the canvas itself
			// received and cleared on KeyUp, so it is live here (no frame-old snapshot).
			wasSpacePan := st.SpaceHeld
			// Space pressed before the canvas had focus (e.g. scrolled into an embedded map):
			// honour the physically held key unless a text field owns it.
			if !wasSpacePan && c.KeyDown(ui.KeySpace) && !c.FocusTakesText() && (ev.Mods&(ui.Cmd|ui.Ctrl|ui.Alt|ui.Shift)) == 0 &&
				st.EditingID == 0 && st.LinkNodeID == 0 && !st.FindHandle.Focused() {
				st.SpaceHeld = true
				wasSpacePan = true
			}
			if wasSpacePan {
				// Any click while Space is held means "pan", never "fold" on release.
				st.SpaceUsedForPan = true
			}
			st.RequestFocus(true)
			st.CanvasHandle.Focus()
			if cb.OnRequestFocus != nil {
				cb.OnRequestFocus()
			}

			if wasSpacePan {
				if !st.fsAnimActive {
					st.Panning = true
					st.panButton = 0
					st.panStartX, st.panStartY = ev.X, ev.Y
					st.PanLastX, st.PanLastY = ev.X, ev.Y
				}
				canvas.Repaint()
				return
			}

			switch hit.Kind {
			case HitLinkBadge:
				st.setSingleSelection(hit.Node.ID)
				st.openNodeLink(c.Now(), hit.Node, cb)
			case HitHoverFold:
				if !cb.ReadOnly {
					st.setSingleSelection(hit.Node.ID)
					hit.Node.Folded = true
					st.HoveredHit = HitNone
				}
			case HitHoverAdd:
				if !cb.ReadOnly {
					st.setSingleSelection(hit.Node.ID)
					st.HoveredHit = HitNone
					st.opAddChild(cb)
				}
			case HitCheckbox:
				st.opFlipTaskDone(hit.Node, cb)
			case HitFoldBadge:
				hit.Node.Folded = false
				st.setSingleSelection(hit.Node.ID)
				st.HoveredHit = HitNone
			case HitNode:
				if (ev.Mods & (ui.Shift | ui.Cmd | ui.Ctrl)) != 0 {
					st.toggleMultiSelectNode(hit.Node.ID)
					bui.InvalidateContext(c)
					return
				}
				st.setSingleSelection(hit.Node.ID)
				if ev.Clicks >= 2 && !cb.ReadOnly {
					st.beginEdit(hit.Node, false)
					bui.InvalidateContext(c)
					return
				}
				if hit.Node.IsTopic() && ev.Clicks <= 1 && !st.fsAnimActive {
					if !cb.ReadOnly && st.Root.Virtual {
						// Several central topics: press-and-drag moves this whole tree.
						st.beginTopicDrag(hit.Node, ev.X, ev.Y)
					} else {
						// A lone central topic has nothing to be arranged against: drag pans.
						st.Panning = true
						st.panButton = 0
						st.panStartX, st.panStartY = ev.X, ev.Y
						st.PanLastX, st.PanLastY = ev.X, ev.Y
					}
					canvas.Repaint()
					return
				}
				if !cb.ReadOnly && !hit.Node.IsTopic() && ev.Clicks <= 1 {
					st.DragNodeID = hit.Node.ID
					st.DragActive = false
					st.DragStartX, st.DragStartY = ev.X, ev.Y
					st.DragCurrX, st.DragCurrY = ev.X, ev.Y
					st.DragTargetID = 0
					st.DragPos = DropNone
					canvas.Repaint()
					return
				}
			default:
				additive := (ev.Mods & (ui.Shift | ui.Cmd | ui.Ctrl)) != 0
				if ev.Clicks >= 2 && !additive {
					st.clearMultiSelect()
					st.FitCanvas()
					bui.InvalidateContext(c)
					return
				}
				if !additive {
					st.setSingleSelection(0)
				}
				if !st.fsAnimActive {
					st.BoxSelecting = true
					st.BoxAdditive = additive
					st.BoxStartX, st.BoxStartY = ev.X, ev.Y
					st.BoxCurrX, st.BoxCurrY = ev.X, ev.Y
				}
				canvas.Repaint()
				return
			}
			bui.InvalidateContext(c)

		case ui.PointerRelease, ui.PointerCancel:
			canceled := ev.Kind == ui.PointerCancel
			if st.Panning {
				if ev.Button == st.panButton || canceled {
					st.Panning = false
				}
				bui.InvalidateContext(c)
				return
			}
			if st.BoxSelecting && (ev.Button == 0 || canceled) {
				if !canceled && st.boxSelectActive() && st.Root != nil && st.Camera.Scale > 0 {
					st.applyBoxSelection(st.BoxAdditive)
				}
				st.resetBoxSelect()
				bui.InvalidateContext(c)
				return
			}
			st.releaselessMoves = 0
			if st.TopicDragID != 0 {
				if ev.Button == 0 || canceled {
					st.endTopicDrag(!canceled, cb)
				}
				bui.InvalidateContext(c)
				return
			}
			if st.DragNodeID != 0 {
				// Re-resolve the drop at the actual release point, not the last move.
				if !canceled && st.DragActive && st.Root != nil {
					st.DragTargetID, st.DragPos = 0, DropNone
					inCanvas := st.LastCanvasW <= 0 || st.LastCanvasH <= 0 ||
						(ev.X >= 0 && ev.X <= st.LastCanvasW && ev.Y >= 0 && ev.Y <= st.LastCanvasH)
					if dragged := st.Root.FindByID(st.DragNodeID); dragged != nil && inCanvas {
						wx, wy := st.Camera.ScreenToWorld(ev.X, ev.Y)
						if target, pos := HitTestDropTarget(st.Root, dragged, wx, wy); target != nil {
							st.DragTargetID, st.DragPos = target.ID, pos
						}
					}
				}
				if !canceled && st.DragActive && st.DragTargetID != 0 && st.DragPos != DropNone && st.Root != nil {
					dragged := st.Root.FindByID(st.DragNodeID)
					target := st.Root.FindByID(st.DragTargetID)
					st.opReparent(dragged, target, st.DragPos, cb)
				}
				st.resetDrag()
				bui.InvalidateContext(c)
			}
		}
	})

	canvas.OnPinch(func(ev ui.Pinch) {
		if ev.Scale > 0 && st.Camera.Scale > 0 {
			st.zoomAt(ev.X, ev.Y, st.Camera.Scale*ev.Scale)
			st.refreshHoverAt(ev.X, ev.Y, cb.ReadOnly)
			syncZoomPct()
			syncHoverChrome()
			if st.EditingID != 0 || st.LinkNodeID != 0 {
				bui.InvalidateContext(c)
			} else {
				canvas.Repaint()
			}
		}
	})

	canvas.OnScroll(func(ev ui.ScrollEvent) bool {
		if st.Camera.Scale <= 0 {
			return false
		}
		// Cmd/Ctrl + Wheel zooms smoothly around pointer.
		if ev.Mods&(ui.Cmd|ui.Ctrl) != 0 {
			factor := float32(math.Exp(float64(-ev.DY) * 0.008))
			st.zoomAt(ev.X, ev.Y, st.Camera.Scale*factor)
			st.refreshHoverAt(ev.X, ev.Y, cb.ReadOnly)
			syncZoomPct()
			syncHoverChrome()
			if st.EditingID != 0 || st.LinkNodeID != 0 {
				bui.InvalidateContext(c)
			} else {
				canvas.Repaint()
			}
			return true
		}
		// In fullscreen or when actively holding Shift/horizontal scroll, pan the canvas.
		if st.Fullscreen || math.Abs(float64(ev.DX)) > 0.5 || st.CanvasHandle.Focused() {
			st.fsCamAnimActive = false
			st.Camera.X += ev.DX / st.Camera.Scale
			st.Camera.Y += ev.DY / st.Camera.Scale
			st.refreshHoverAt(ev.X, ev.Y, cb.ReadOnly)
			syncHoverChrome()
			if st.EditingID != 0 || st.LinkNodeID != 0 {
				bui.InvalidateContext(c)
			} else {
				canvas.Repaint()
			}
			return true
		}
		return false
	})

	canvas.OnKey(func(ev ui.KeyEvent) bool {
		st.lastKeyMod = ev.Mods
		if st.TutorialOpen {
			return false
		}
		if ev.Key == ui.KeyEscape && ev.Mods == 0 && (st.EditingID != 0 || st.LinkNodeID != 0) {
			st.SpaceHeld = false
			st.SpaceUsedForPan = false
			if st.ImportResult != nil {
				st.ImportResult = nil
				st.ImportUndoBefore = ""
				st.ImportUndoAfter = ""
				bui.InvalidateContext(c)
				return true
			}
			if st.ShortcutsOpen {
				st.ShortcutsOpen = false
				bui.InvalidateContext(c)
				return true
			}
			if st.ExportMenuOpen {
				st.ExportMenuOpen = false
				bui.InvalidateContext(c)
				return true
			}
			if st.LinkNodeID != 0 {
				if st.LinkComposing {
					return false
				}
				st.LinkNodeID = 0
				st.LinkBrokenNotice = false
				st.LinkFocusPending = false
				st.LinkComposing = false
				bui.InvalidateContext(c)
				return true
			}
			if st.EditingID != 0 {
				if st.EditCompose != "" {
					return false
				}
				st.finishEdit(false, cb)
				bui.InvalidateContext(c)
				return true
			}
		}
		if st.EditingID != 0 || st.LinkNodeID != 0 {
			st.SpaceHeld = false
			st.SpaceUsedForPan = false
			return false
		}
		if ev.Key == ui.KeyEscape && ev.Mods == 0 {
			if st.ComposeText != "" {
				st.ComposeText = ""
				bui.InvalidateContext(c)
				return true
			}
			if st.BoxSelecting {
				st.resetBoxSelect()
				bui.InvalidateContext(c)
				return true
			}
			if st.Panning {
				st.Panning = false
				bui.InvalidateContext(c)
				return true
			}
			if st.DragActive || st.DragNodeID != 0 {
				st.resetDrag()
				bui.InvalidateContext(c)
				return true
			}
			if st.FindOpen {
				st.CloseFind()
				bui.InvalidateContext(c)
				return true
			}
			if st.ShortcutsOpen {
				st.ShortcutsOpen = false
				bui.InvalidateContext(c)
				return true
			}
			if st.ExportMenuOpen {
				st.ExportMenuOpen = false
				bui.InvalidateContext(c)
				return true
			}
			if st.ImportResult != nil {
				st.ImportResult = nil
				st.ImportUndoBefore = ""
				st.ImportUndoAfter = ""
				bui.InvalidateContext(c)
				return true
			}
			if st.hasMultiSelect() {
				st.clearMultiSelect()
				bui.InvalidateContext(c)
				return true
			}
			if st.Fullscreen {
				st.ExitFullscreen(cb)
				bui.InvalidateContext(c)
				return true
			}
		}
		if st.ComposeText != "" || st.ShortcutsOpen || st.ExportMenuOpen || st.ImportResult != nil {
			return false
		}
		if !st.FindOpen && !st.BoxSelecting && !st.Panning && !st.DragActive && st.DragNodeID == 0 && cb.OnHostNavKey != nil && cb.OnHostNavKey(ev.Key, ev.Mods) {
			bui.InvalidateContext(c)
			return true
		}
		if ev.Key == ui.KeySpace && ev.Mods == 0 {
			if !st.DragActive && !st.BoxSelecting && !st.Panning {
				if !ev.Repeat && !st.SpaceHeld {
					st.SpaceHeld = true
					st.SpaceUsedForPan = false
					bui.InvalidateContext(c)
				}
			}
			return true
		}
		handled := st.handleCanvasKey(ev.Key, ev.Mods, cb)
		if handled {
			bui.InvalidateContext(c)
		}
		return handled
	})

	canvas.OnKeyUp(func(ev ui.KeyEvent) bool {
		st.lastKeyMod = 0
		if ev.Key == ui.KeySpace && st.SpaceHeld {
			shouldFold := !st.SpaceUsedForPan && st.EditingID == 0 && st.LinkNodeID == 0 &&
				st.ComposeText == "" && !st.ShortcutsOpen && !st.ExportMenuOpen &&
				!st.DragActive && !st.BoxSelecting
			st.SpaceHeld = false
			st.SpaceUsedForPan = false
			if shouldFold {
				st.opToggleFold()
			}
			bui.InvalidateContext(c)
			return true
		}
		return false
	})

	canvas.OnHover(func(in bool) {
		if st.canvasHovered != in {
			st.canvasHovered = in
			hadHover := st.HoveredID != 0 || st.HoveredHit != HitNone
			if !in && !st.Panning && !st.BoxSelecting && st.DragNodeID == 0 && hadHover {
				st.HoveredID = 0
				st.HoveredHit = HitNone
			}
			syncHoverChrome()
			if hadHover {
				canvas.Repaint()
			}
		}
	})
	if !st.canvasHovered && !st.Panning && !st.BoxSelecting && st.DragNodeID == 0 && st.HoveredID != 0 {
		st.HoveredID = 0
		st.HoveredHit = HitNone
	}
	canvas.Style(style.Cursor(cursorSig))

	now := c.Now()
	// Paint native vector mindmap.
	canvas.Draw(func(p *ui.Painter, r ui.Rect) {
		if st.Root == nil || r.W <= 0 || r.H <= 0 {
			return
		}
		paintEditID := 0
		if !cb.ReadOnly {
			if st.EditingID != 0 {
				paintEditID = st.EditingID
				st.Measure.SetTextOverride(paintEditID, st.EditDraft+st.EditCompose)
			} else if st.ComposeText != "" {
				if sel := st.selectedNode(); sel != nil {
					paintEditID = sel.ID
					st.Measure.SetTextOverride(paintEditID, st.ComposeText)
				}
			}
		}
		if paintEditID == 0 {
			st.Measure.ClearTextOverride()
		}
		worldBounds := st.ensureLayout(defaultTextMeasurer)
		if !fullscreen && !st.fsAnimActive && st.fsInlineJustLanded {
			if st.LastCanvasW <= 0 || st.LastCanvasH <= 0 ||
				math.Abs(float64(r.W-st.LastCanvasW)) > 4 || math.Abs(float64(r.H-st.LastCanvasH)) > 4 {
				st.AutoFitPending = true
			}
			st.fsInlineJustLanded = false
		}
		st.LastCanvasW, st.LastCanvasH = r.W, r.H
		if !fullscreen && !st.fsAnimActive {
			st.inlineCanvasW, st.inlineCanvasH = r.W, r.H
		}
		if st.fsCamAnimActive {
			if st.fsAnimEntering {
				fullW, fullH := st.expectedCanvasSize(true)
				if !st.fsCamToValid && fullW > 0 && fullH > 0 {
					st.fsCamTo = FitCamera(worldBounds, fullW, fullH, 28, 22)
					st.fsCamToW, st.fsCamToH = fullW, fullH
					st.fsCamToValid = true
				}
				if !st.fsCamFromValid {
					inlineW, inlineH := st.expectedCanvasSize(false)
					if inlineW > 0 && inlineH > 0 {
						st.fsCamFrom = FitCamera(worldBounds, inlineW, inlineH, 28, 22)
						st.fsCamFromW, st.fsCamFromH = inlineW, inlineH
						st.fsCamFromValid = true
					} else if st.fsCamToValid {
						st.fsCamFrom = st.fsCamTo
						st.fsCamFromW, st.fsCamFromH = st.fsCamToW, st.fsCamToH
						st.fsCamFromValid = true
					}
				}
			} else {
				inlineW, inlineH := st.expectedCanvasSize(false)
				if !st.fsCamToValid && inlineW > 0 && inlineH > 0 {
					st.fsCamTo = FitCamera(worldBounds, inlineW, inlineH, 28, 22)
					st.fsCamToW, st.fsCamToH = inlineW, inlineH
					st.fsCamToValid = true
				}
			}
			if st.fsCamFromValid && st.fsCamToValid {
				st.Camera = lerpCameraViewport(st.fsCamFrom, st.fsCamTo, st.fsCamFromW, st.fsCamFromH, st.fsCamToW, st.fsCamToH, r.W, r.H, st.fsCamProgress)
				st.CameraInit = true
				st.AutoFitPending = false
				st.EnsureVisiblePending = false
			}
			if !st.fsAnimActive {
				st.fsCamAnimActive = false
				if st.fsCamToValid {
					if math.Abs(float64(r.W-st.fsCamToW)) > 2 || math.Abs(float64(r.H-st.fsCamToH)) > 2 {
						// Target was fitted for an estimated viewport; refit to the real one so it stays centered.
						st.Camera = FitCamera(worldBounds, r.W, r.H, 28, 22)
					} else if !st.fsAnimEntering {
						st.Camera = st.fsCamTo
					}
					st.CameraInit = true
					st.AutoFitPending = false
				}
			}
		} else if !st.CameraInit || st.AutoFitPending {
			st.Camera = FitCamera(worldBounds, r.W, r.H, 28, 22)
			st.CameraInit = true
			st.AutoFitPending = false
			st.EnsureVisiblePending = false
		} else if st.EnsureVisiblePending {
			st.EnsureVisiblePending = false
			if sel := st.Root.FindByID(st.SelectedID); sel != nil {
				st.ensureNodeVisible(sel, r.W, r.H)
			}
		}
		hoveredID := st.HoveredID
		hoveredHit := st.HoveredHit
		if !st.canvasHovered || st.LinkNodeID != 0 || st.ExportMenuOpen || st.ShortcutsOpen || st.ImportResult != nil || spacePanReady || st.Panning || st.BoxSelecting {
			hoveredID = 0
			hoveredHit = HitNone
		}
		findCurID := 0
		if st.FindOpen && len(st.FindMatchIDs) > 0 && st.FindCurrentIdx >= 0 && st.FindCurrentIdx < len(st.FindMatchIDs) {
			findCurID = st.FindMatchIDs[st.FindCurrentIdx]
		}
		selID := st.SelectedID
		selIDs := st.SelectedIDs
		boxActive := st.boxSelectActive()
		if boxActive && st.Root != nil && st.Camera.Scale > 0 {
			selID, selIDs = st.boxSelectResult(st.BoxAdditive)
		}
		opt := PaintOptions{
			SelectedID:  selID,
			SelectedIDs: selIDs,
			HoveredID:   hoveredID,
			HoveredHit:  hoveredHit,
			EditingID:   paintEditID,
			Palette:     pal,
			Background:  pal.CodeBG,
			ReadOnly:    cb.ReadOnly,
			LinkStatusFn: func(target string) LinkStatus {
				return st.resolveLinkStatusCached(now, target, cb)
			},
			FindActive:      st.FindOpen && strings.TrimSpace(st.FindQuery) != "",
			FindMatchIDs:    st.FindMatchSet,
			FindCurrentID:   findCurID,
			BoxSelectActive: boxActive,
			BoxSelectRect:   st.boxSelectRect(),
		}
		if st.DragActive && st.DragNodeID != 0 {
			opt.DragNodeID = st.DragNodeID
			opt.DragTargetID = st.DragTargetID
			opt.DragPos = st.DragPos
			opt.DragGhostX = st.DragCurrX
			opt.DragGhostY = st.DragCurrY
		}
		PaintScene(p, st.Root, r, st.Camera, opt)
	})

	// Floating link hover tooltip when pointer hovers a node's link badge.
	ui.DynamicOn(linkTipSig.Get, func(tipNodeID int) {
		if tipNodeID == 0 || st.Root == nil {
			return
		}
		if hn := st.Root.FindByID(tipNodeID); hn != nil && strings.TrimSpace(hn.Link) != "" {
			st.renderLinkHoverTooltip(id, hn, cw, ch, cb)
		}
	})

	var quickNode *Node
	if !cb.ReadOnly && st.SelectedID != 0 && st.EditingID == 0 && st.LinkNodeID == 0 && !st.DragActive && !st.Panning && !st.boxSelectActive() && !st.ExportMenuOpen && !st.ShortcutsOpen && st.ImportResult == nil && st.Root != nil {
		quickNode = st.Root.FindByID(st.SelectedID)
	}
	showZoom := st.Root != nil && !st.ShortcutsOpen
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if theme.GlassShellEnabled() && (quickNode != nil || showZoom) {
		if !c.Preferences().ReduceTransparency {
			bui.GlassBottomScrollEdge("mm-canvas-scroll-edge-"+id, pal.CodeBG, theme.GlassCapsuleHeight+2*theme.GlassShellPad)
		}
		controls := ui.Row().Key("mm-canvas-controls-"+id).Style(style.Position(style.Absolute), style.Left(theme.GlassShellPad), style.Right(theme.GlassShellPad), style.Bottom(theme.GlassShellPad), style.Justify(style.SpaceBetween), style.Align(style.End), style.Gap(theme.GlassShellPad), style.Wrap(true)).PassThrough(true)
		controls.Children(func() {
			if quickNode != nil {
				st.renderSelectionQuickBar(id, quickNode, cw < 400, cb)
			} else {
				ui.Spacer()
			}
			if showZoom {
				st.renderZoomHUD(id, cb)
			}
		})
	} else {
		if quickNode != nil {
			st.renderSelectionQuickBar(id, quickNode, false, cb)
		}
		if showZoom {
			st.renderZoomHUD(id, cb)
		}
	}

	// Transparent inline IME composition preview while directly typing CJK on a selected node.
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if st.ComposeText != "" && st.EditingID == 0 && !cb.ReadOnly && st.Root != nil {
		if n := st.selectedNode(); n != nil {
			m := st.inlineEditMetrics(n, pal, st.ComposeText)
			// TODO(mygo 1.0): .Left(m.x) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Top(m.y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Width(m.w) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Height(m.h) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Justify(m.align) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Justify(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			compBox := ui.Row().Key("mm-ime-compose-"+id).
				Style(style.Position(style.Absolute), style.Left(m.x), style.Top(m.y), style.Width(m.w), style.Height(m.h), style.Background(style.Transparent), style.Align(style.Center), style.Justify(m.align)).IgnoreInput(true)

			compBox.Children(func() {
				// TODO(mygo 1.0): .FontSize(m.fontSize) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontSize(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .FontWeight(m.fontWeight) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.FontWeight(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(m.textColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(st.ComposeText).
					Style(style.FontSize(m.fontSize), style.FontWeight(style.Weight(m.fontWeight)), style.TextColor(m.textColor), style.Underline(true), style.SingleLine(true))
			})
		}
	}

	// Transparent multi-line inline node editor aligned 1:1 inside the Scheme C vector node.
	if st.EditingID != 0 && !cb.ReadOnly {
		if n := st.Root.FindByID(st.EditingID); n != nil {
			editSig := syncTextSignal(&st.editDraftSig, st.EditDraft)
			input := ui.TextAreaBase(editSig)
			input.Key(fmt.Sprintf("mm-inline-edit-%s-%d-%d", id, st.EditingID, st.EditSeq))
			bui.InputEditMenu(input.Element)
			if st.EditInsertNewlinePending {
				st.EditInsertNewlinePending = false
				s0, s1 := input.TextSelection()
				input.ReplaceText(s0, s1, "\n")
			}
			input.OnChange(func() {
				st.EditDraft = editSig.Peek()
				bui.InvalidateContext(c)
			})
			if updatedText := st.EditDraft + st.EditCompose; updatedText != activeEditText {
				activeEditText = updatedText
				st.editLastLayoutText = updatedText
				st.Measure.SetTextOverride(st.EditingID, updatedText)
				st.ensureLayout()
				if en := st.Root.FindByID(st.EditingID); en != nil {
					n = en
					scale := st.Camera.Scale
					if scale <= 0 {
						scale = 1
					}
					if en.W <= (cw-72)/scale {
						st.ensureNodeVisible(en, cw, ch)
					}
				}
			}
			m := st.inlineEditMetrics(n, pal, activeEditText)
			input.Style(
				style.Position(style.Absolute), style.Left(m.x), style.Top(m.y), style.Width(m.w), style.Height(m.h),
				style.Padding(m.padTop, 0, 0, 0),
				style.Background(style.Transparent),
				style.FontSize(m.fontSize), style.FontWeight(style.Weight(m.fontWeight)),
				style.FixedLineHeight(m.lineHeight),
				style.NoWrap(true),
				style.TextAlign(m.align), style.TextColor(m.textColor),
				style.CaretColor(m.caretColor), style.CaretWidth(m.caretWidth),
				style.SelectionColor(m.selColor),
			).Scrollbars(false).Ref(&st.EditHandle)
			if st.EditFocusPending {
				st.EditFocusPending = false
				input.Focus(ui.FocusOptions{PreventScroll: true})
				if st.EditSelectAll {
					input.SetTextSelection(0, utf8.RuneCountInString(editSig.Peek()))
				}
			}
			if !input.Composing() {
				st.EditCompose = ""
			}
			if input.Focused() {
				st.tabFocusClaimedThisFrame = true
			}
			input.ObserveInput(func(ev ui.InputEvent) {
				switch ev.Kind {
				case ui.InputCompose:
					st.EditCompose = ev.Text
					bui.InvalidateContext(c)
				case ui.InputText, ui.InputCommand:
					st.EditCompose = ""
				}
			})
			input.OnTextKey(bui.WithHostChords(func(k ui.TextKey) bool {
				if k.Key == ui.KeyUnknown || st.EditCompose != "" {
					return false
				}
				if st.captureBlockTextKey(k) {
					st.EditDraft = k.Text()
					bui.InvalidateContext(c)
					return true
				}
				switch k.Key {
				case ui.KeyEnter:
					if k.Mods == ui.Shift {
						// Shift+Enter inserts a line break inside the topic text.
						return false
					}
					if k.Mods == ui.Alt {
						st.EditInsertNewlinePending = true
						bui.InvalidateContext(c)
						return true
					}
					if isMMPrimaryMod(k.Mods) {
						st.EditDraft = k.Text()
						st.finishEdit(true, cb)
						if target := st.Root.FindByID(st.SelectedID); target != nil {
							st.opToggleTaskDoneOrCreate(target, cb)
						}
						st.restoreCanvasFocusAfterEdit(cb)
						bui.InvalidateContext(c)
						return true
					}
					if k.Mods == 0 {
						st.EditDraft = k.Text()
						st.finishEdit(true, cb)
						st.restoreCanvasFocusAfterEdit(cb)
						bui.InvalidateContext(c)
						return true
					}
				case ui.KeyEscape:
					if k.Mods == 0 {
						// Dismiss topmost popover first without discarding the active rename draft.
						if st.ImportResult != nil {
							st.ImportResult = nil
							st.ImportUndoBefore = ""
							st.ImportUndoAfter = ""
							bui.InvalidateContext(c)
							return true
						}
						if st.ShortcutsOpen {
							st.ShortcutsOpen = false
							bui.InvalidateContext(c)
							return true
						}
						if st.ExportMenuOpen {
							st.ExportMenuOpen = false
							bui.InvalidateContext(c)
							return true
						}
						st.finishEdit(false, cb)
						st.restoreCanvasFocusAfterEdit(cb)
						bui.InvalidateContext(c)
						return true
					}
				case ui.KeyTab:
					if k.Mods == ui.Shift {
						st.EditDraft = k.Text()
						st.finishEdit(true, cb)
						st.opInsertParent(cb)
						if st.EditingID == 0 {
							st.restoreCanvasFocusAfterEdit(cb)
						}
						bui.InvalidateContext(c)
						return true
					}
					if k.Mods == 0 {
						st.EditDraft = k.Text()
						st.finishEdit(true, cb)
						st.opAddChild(cb)
						if st.EditingID == 0 {
							st.restoreCanvasFocusAfterEdit(cb)
						}
						bui.InvalidateContext(c)
						return true
					}
				}
				return false
			}))
			input.OnFocusLeave(func() {
				if !st.ShortcutsOpen && !st.ExportMenuOpen && st.ImportResult == nil {
					st.finishEdit(true, cb)
					bui.InvalidateContext(c)
				}
			})
		}
	}
}

type inlineEditMetrics struct {
	x, y, w, h float32
	padTop     float32
	lineHeight float32
	fontSize   float32
	fontWeight int
	textColor  style.Color
	caretColor style.Color
	selColor   style.Color
	caretWidth float32
	align      style.Alignment
}

func (st *BlockState) inlineEditMetrics(n *Node, pal theme.Palette, activeText string) inlineEditMetrics {
	scale := st.Camera.Scale
	if scale <= 0 {
		scale = 1
	}
	sx, sy := st.Camera.WorldToScreen(n.X, n.Y-n.H/2)
	sw := n.W * scale
	sh := n.H * scale
	edY := sy
	edH := sh
	if n.Depth > 1 {
		edY = sy - layoutLeafGap*scale
		edH = (n.H + layoutLeafGap) * scale
	}
	lineCount := strings.Count(activeText, "\n") + 1
	if lineCount < 1 {
		lineCount = 1
	}
	lineH := max(nodeLineHeight(n.Depth)*scale, 8)
	textBlockH := float32(lineCount) * lineH
	_, centerY := st.Camera.WorldToScreen(n.X, nodeTextCenterY(n))
	padTop := max(centerY-textBlockH*0.5-edY, 0)

	insetX := max(float32(2)*scale, 1.5)
	rightReserve := insetX
	if strings.TrimSpace(n.Link) != "" {
		rightReserve = (nodePadRight(n) + layoutLinkBadge + layoutLinkGap) * scale
	}
	edX := sx + insetX
	edW := max(sw-insetX-rightReserve, 24)
	align := style.Center
	if n.Task != nil {
		textLeft := nodeContentLeft(n) + layoutTaskBox + layoutTaskGap
		offX := (textLeft - n.X) * scale
		edX = sx + offX
		edW = max(sw-offX-rightReserve, 24)
		align = style.Start
	}

	branches := pal.MindMapBranchColors()
	branchCol := branches[n.Branch%len(branches)]
	textCol := pal.Text
	caretCol := branchCol
	selCol := branchCol.Alpha(0.24)
	if pal.Dark {
		selCol = branchCol.Alpha(0.34)
	}
	if n.Depth == 0 {
		textCol = pal.Paper
		caretCol = pal.Paper
		if pal.Dark {
			selCol = pal.Accent.Alpha(0.36)
		} else {
			selCol = pal.Accent.Alpha(0.48)
		}
	}

	return inlineEditMetrics{
		x:          edX,
		y:          edY,
		w:          edW,
		h:          edH,
		padTop:     padTop,
		lineHeight: lineH,
		fontSize:   max(nodeFontSize(n.Depth)*scale, 6),
		fontWeight: nodeFontWeight(n.Depth),
		textColor:  textCol,
		caretColor: caretCol,
		selColor:   selCol,
		caretWidth: max(float32(1.6)*scale, 1.2),
		align:      align,
	}
}

func isDirectEditText(s string) bool {
	if s == "" {
		return false
	}
	hasGraphic := false
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
		if !unicode.IsSpace(r) {
			hasGraphic = true
		}
	}
	return hasGraphic
}

// ZoomBy zooms the canvas around its viewport center by factor.
func (st *BlockState) ZoomBy(factor float32) {
	if st == nil || factor <= 0 {
		return
	}
	st.zoomAt(st.LastCanvasW*0.5, st.LastCanvasH*0.5, st.Camera.Scale*factor)
}

// ResetZoom resets the canvas zoom to 100% around the viewport center.
func (st *BlockState) ResetZoom() {
	if st == nil {
		return
	}
	st.zoomAt(st.LastCanvasW*0.5, st.LastCanvasH*0.5, 1.0)
}

// FitCanvas schedules an automatic zoom-to-fit on the next paint pass.
func (st *BlockState) FitCanvas() {
	if st == nil {
		return
	}
	st.fsCamAnimActive = false
	st.AutoFitPending = true
}

// canvasActionsLive reports whether floating −/+ action buttons are currently drawn,
// so hit-testing never triggers a button the user cannot see.
func (st *BlockState) canvasActionsLive() bool {
	return st.EditingID == 0 && st.DragNodeID == 0 && !st.BoxSelecting && !st.Panning &&
		st.LinkNodeID == 0 && !st.ExportMenuOpen && !st.ShortcutsOpen && st.ImportResult == nil
}

// refreshHoverAt recomputes hover state for the pointer at screen (sx, sy),
// e.g. after the camera moved under a stationary pointer.
func (st *BlockState) refreshHoverAt(sx, sy float32, readOnly bool) {
	if st.Root == nil || st.Camera.Scale <= 0 {
		return
	}
	activeID := st.HoveredID
	if !st.canvasActionsLive() {
		activeID = 0
	}
	wx, wy := st.Camera.ScreenToWorld(sx, sy)
	hit := HitTestWithActions(st.Root, [2]int{activeID, 0}, readOnly, wx, wy, st.Camera.Scale)
	if hit.Node != nil {
		st.HoveredID = hit.Node.ID
		st.HoveredHit = hit.Kind
	} else {
		st.HoveredID = 0
		st.HoveredHit = HitNone
	}
}

func (st *BlockState) zoomAt(sx, sy, targetScale float32) {
	st.fsCamAnimActive = false
	targetScale = clampFloat32(targetScale, minCameraScale, maxCameraScale)
	if st.Camera.Scale <= 0 {
		st.Camera.Scale = 1
	}
	wx, wy := st.Camera.ScreenToWorld(sx, sy)
	st.Camera.Scale = targetScale
	st.Camera.X = wx - sx/targetScale
	st.Camera.Y = wy - sy/targetScale
}

func (st *BlockState) handleCanvasKey(key ui.Key, mods ui.Modifiers, cb Callbacks) bool {
	c := ui.Current()
	n := st.selectedNode()
	if n == nil {
		// Empty selection: arrows pick the root again, node-scoped chords are
		// no-ops, and global chords (undo, find, zoom, layout, select-all) still run.
		if st.Root == nil {
			return false
		}
		switch {
		case mods == 0:
			switch key {
			case ui.KeyUp, ui.KeyDown, ui.KeyLeft, ui.KeyRight, ui.KeyHome, ui.KeyEnd:
				st.setSingleSelection(st.rootTopicID())
				st.EnsureVisiblePending = true
				return true
			case ui.KeyF3:
				if !theme.IsMacOS() && st.FindOpen {
					st.stepFind(1)
					return true
				}
			}
			return false
		case mods == ui.Shift:
			if key == ui.KeyF3 && !theme.IsMacOS() && st.FindOpen {
				st.stepFind(-1)
				return true
			}
			return false
		case mods == ui.Alt:
			return false
		case isMMPrimaryMod(mods) &&
			(key == ui.KeyC || key == ui.KeyX || key == ui.KeyD || key == ui.KeyE || key == ui.KeyL || key == ui.KeyEnter || key == ui.KeySlash || key == ui.KeyPeriod):
			return false
		case isMMPrimaryShiftMod(mods) && key == ui.KeyA:
			return false
		case isMMPrimaryAltMod(mods) && (key == ui.KeyT || key == ui.KeyA):
			return false
		}
		n = FirstTopic(st.Root)
		if n == nil {
			return false
		}
	}
	leftSide := n.Dir < 0

	// Primary modifier chords (⌘ on macOS, Ctrl on Windows/Linux).
	if isMMPrimaryMod(mods) {
		switch key {
		case ui.KeyZ:
			st.opUndo(cb)
			return true
		case ui.KeyY:
			st.opRedo(cb)
			return true
		case ui.KeyA:
			st.opSelectAll()
			return true
		case ui.KeyC:
			return st.opCopy()
		case ui.KeyX:
			return st.opCut(cb)
		case ui.KeyV:
			return st.opPaste(cb)
		case ui.KeyD:
			st.opDuplicate(cb)
			return true
		case ui.KeyE:
			if !cb.ReadOnly {
				st.beginEdit(n, false)
				return true
			}
		case ui.KeyF:
			st.OpenFind()
			return true
		case ui.KeyG:
			if theme.IsMacOS() && st.FindOpen {
				st.stepFind(1)
				return true
			}
		case ui.KeyL:
			if !cb.ReadOnly {
				st.beginLinkEdit(n)
				return true
			}
		case ui.KeyEnter:
			if cb.ReadOnly {
				// Read-only (e.g. pending plan review): let ⌘↵ reach the host.
				return false
			}
			st.opToggleTaskDoneOrCreate(n, cb)
			return true
		case ui.KeySlash, ui.KeyPeriod:
			st.opToggleFold()
			return true
		case ui.Key0:
			st.FitCanvas()
			return true
		case ui.KeyEqual:
			st.zoomAt(st.LastCanvasW*0.5, st.LastCanvasH*0.5, st.Camera.Scale*1.15)
			return true
		case ui.KeyMinus:
			st.zoomAt(st.LastCanvasW*0.5, st.LastCanvasH*0.5, st.Camera.Scale/1.15)
			return true
		}
		return false
	}
	if isMMPrimaryShiftMod(mods) {
		switch key {
		case ui.KeyZ:
			st.opRedo(cb)
			return true
		case ui.KeyA:
			st.opSelectSiblings()
			return true
		case ui.KeyG:
			if theme.IsMacOS() && st.FindOpen {
				st.stepFind(-1)
				return true
			}
		case ui.Key0:
			st.ResetZoom()
			return true
		case ui.KeyEqual:
			st.zoomAt(st.LastCanvasW*0.5, st.LastCanvasH*0.5, st.Camera.Scale*1.15)
			return true
		case ui.KeyMinus:
			st.zoomAt(st.LastCanvasW*0.5, st.LastCanvasH*0.5, st.Camera.Scale/1.15)
			return true
		case ui.KeyL:
			st.ToggleLayout()
			return true
		case ui.KeyPeriod:
			st.opToggleExpandCollapseAll()
			return true
		}
		return false
	}
	if isMMPrimaryAltMod(mods) {
		switch key {
		case ui.KeyA:
			st.opSelectSubtree()
			return true
		case ui.Key0:
			st.ResetZoom()
			return true
		case ui.KeyT:
			st.opToggleTask(n, cb)
			return true
		case ui.KeySlash:
			st.opToggleExpandCollapseAll()
			return true
		}
		return false
	}

	// Shift shortcuts: Shift+Enter (sibling above), Shift+Tab (insert parent), Shift+Backspace (delete single), Shift+Up/Down (multi-select siblings)
	if mods == ui.Shift {
		switch key {
		case ui.KeyEnter:
			st.opAddSiblingBefore(cb)
			return true
		case ui.KeyTab:
			st.opInsertParent(cb)
			return true
		case ui.KeyBackspace, ui.KeyDelete:
			st.opDeleteSingle(cb)
			return true
		case ui.KeyUp:
			st.opExtendSiblingSelection(-1)
			return true
		case ui.KeyDown:
			st.opExtendSiblingSelection(1)
			return true
		case ui.KeyF3:
			if !theme.IsMacOS() && st.FindOpen {
				st.stepFind(-1)
				return true
			}
		}
		return false
	}

	// Alt shortcuts: reorder (Up/Down), promote/demote (Left/Right), delete single node (Backspace), open link (Alt+Enter)
	if mods == ui.Alt {
		switch key {
		case ui.KeyUp:
			st.opMoveSibling(-1, cb)
			return true
		case ui.KeyDown:
			st.opMoveSibling(1, cb)
			return true
		case ui.KeyLeft:
			if leftSide {
				st.opDemote(cb)
			} else {
				st.opPromote(cb)
			}
			return true
		case ui.KeyRight:
			if leftSide {
				st.opPromote(cb)
			} else {
				st.opDemote(cb)
			}
			return true
		case ui.KeyBackspace, ui.KeyDelete:
			st.opDeleteSingle(cb)
			return true
		case ui.KeyEnter:
			if strings.TrimSpace(n.Link) != "" {
				st.openNodeLink(c.Now(), n, cb)
				return true
			}
		}
		return false
	}

	if mods != 0 {
		return false
	}

	switch key {
	case ui.KeyTab, ui.KeyInsert:
		st.opAddChild(cb)
		return true
	case ui.KeyEnter:
		st.opAddSibling(cb)
		return true
	case ui.KeyBackspace, ui.KeyDelete:
		st.opDelete(cb)
		return true
	case ui.KeyF2:
		if !cb.ReadOnly {
			st.beginEdit(n, false)
			return true
		}
	case ui.KeyF3:
		if !theme.IsMacOS() && st.FindOpen {
			st.stepFind(1)
			return true
		}
	case ui.KeyHome:
		st.opNavigate("home")
		return true
	case ui.KeyEnd:
		st.opNavigate("end")
		return true
	case ui.KeyPageUp:
		if st.Camera.Scale > 0 {
			st.fsCamAnimActive = false
			st.Camera.Y -= max(st.LastCanvasH*0.65, 120) / st.Camera.Scale
			return true
		}
	case ui.KeyPageDown:
		if st.Camera.Scale > 0 {
			st.fsCamAnimActive = false
			st.Camera.Y += max(st.LastCanvasH*0.65, 120) / st.Camera.Scale
			return true
		}
	case ui.KeyUp:
		st.opNavigate("up")
		return true
	case ui.KeyDown:
		st.opNavigate("down")
		return true
	case ui.KeyRight:
		if leftSide {
			st.opNavigate("in")
		} else {
			st.opNavigate("out")
		}
		return true
	case ui.KeyLeft:
		if n.Depth == 0 && st.Layout == LayoutBoth && n.IsOpen() {
			k := (len(n.Children) + 1) / 2
			if k < len(n.Children) {
				st.SelectedID = n.Children[k].ID
				st.EnsureVisiblePending = true
				return true
			}
		}
		if leftSide {
			st.opNavigate("out")
		} else {
			st.opNavigate("in")
		}
		return true
	}
	return false
}

// --- Canvas Floating HUDs & Tooltips ---

func (st *BlockState) renderLinkHoverTooltip(id string, n *Node, cw, ch float32, cb Callbacks) {
	c := ui.Current()
	pal := theme.Ocean()
	status := st.resolveLinkStatusCached(c.Now(), n.Link, cb)
	scale := st.Camera.Scale
	if scale <= 0 {
		scale = 1
	}
	lb := nodeLinkBadgeCircleAtScale(n, scale)
	sx, sy := st.Camera.WorldToScreen(lb.cx, lb.cy)

	// Split link into a readable title (file name without extension) and a dim directory hint.
	link := strings.TrimSpace(n.Link)
	title := strings.TrimSuffix(filepath.Base(link), filepath.Ext(link))
	if title == "" || title == "." {
		title = link
	}
	dir := filepath.Dir(link)
	for strings.HasPrefix(dir, "../") {
		dir = strings.TrimPrefix(dir, "../")
	}
	if dir == "." || dir == ".." || dir == "/" {
		dir = ""
	}

	glyph := icons.Note
	fg := pal.Text
	sub := pal.TextSecondary
	icCol := pal.Accent
	bg := pal.TooltipBG
	border := pal.TooltipBorder
	hint := dir
	if status == LinkStatusBroken {
		glyph = icons.LinkOff
		fg = pal.Warning
		sub = pal.Warning.Alpha(0.75)
		icCol = pal.Warning
		bg = pal.WarningSurface
		border = pal.Warning.Alpha(0.55)
		hint = theme.Tr("笔记不存在", "Missing note")
	}

	maxTipW := float32(280)
	inset := theme.Space8
	glassShell := theme.GlassShellEnabled()
	if glassShell {
		inset = theme.GlassShellPad
	}
	if cw > 0 {
		maxTipW = min(maxTipW, max(cw-2*inset, 1))
	}
	const tipH float32 = 30
	tx := clampFloat32(sx-40, inset, max(inset, cw-maxTipW-inset))
	ty := sy - lb.r*scale - tipH - inset
	if ty < inset {
		ty = sy + lb.r*scale + inset
	}
	ty = clampFloat32(ty, inset, max(inset, ch-tipH-inset))

	tip := ui.Row().Key("mm-link-tip-"+id).Style(style.Position(style.Absolute), style.Left(tx), style.Top(ty), style.MaxWidth(maxTipW), style.Height(tipH), style.Padding(0, theme.Space8, 0, theme.Space8), style.Align(style.Center), style.Gap(theme.Space6), bui.TooltipFadeTransition()).
		IgnoreInput(true)
	if glassShell {
		bui.FloatingSurface(tip, bui.FloatingTooltip)
		if status == LinkStatusBroken {
			tip.Style(style.BorderWidth(1), style.BorderColor(border))
		}
	} else {
		tip.Style(style.Radius(theme.RadiusMD), style.Background(bg), style.BorderWidth(1), style.BorderColor(border))
		bui.Elevate(tip, theme.ElevationPopover)
	}
	tip.Children(func() {
		icons.Draw(glyph, theme.IconMicro, pal.DuoIconColors(icCol))
		titleAttrs := []style.Attr{style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(fg), style.SingleLine(true), style.Ellipsis("…")}
		if glassShell {
			titleAttrs = append(titleAttrs, style.Shrink(1), style.MinWidth(0))
		} else {
			titleAttrs = append(titleAttrs, style.Shrink(0), style.MaxWidth(maxTipW*0.55))
		}
		ui.Text(title).Style(titleAttrs...)
		if hint != "" {
			ui.Text(hint).Style(style.FontSize(theme.FontMeta), style.TextColor(sub), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
		}
		if status == LinkStatusBroken {
			bui.SemanticTag(bui.TagOptions{
				Label:   theme.Tr("点击重连", "Click to relink"),
				Tone:    bui.TagWarning,
				Pill:    true,
				Compact: true,
			})
		}
	})
}

func (st *BlockState) renderSelectionQuickBar(id string, sel *Node, compact bool, cb Callbacks) {
	c := ui.Current()
	pal := theme.Ocean()
	glassShell := theme.GlassShellEnabled()
	bar := st.keepCanvasButtonFocus(ui.Row().Key("mm-sel-bar-"+id).Style(style.NoShrink(true), style.Padding(0, theme.Space4, 0, theme.Space4), style.Align(style.Center), style.Gap(theme.Space2), style.Origin(0, 1), bui.PopoverSpringTransitionDir(0, 5)))
	buttonH := theme.HeightMicro
	if glassShell {
		bui.GlassCapsuleSurface(bar)
		buttonH = theme.GlassCapsuleBtnSize
	} else {
		bar.Style(style.Position(style.Absolute), style.Left(theme.Space10), style.Bottom(theme.Space10), style.Height(theme.HeightChrome))
		bui.FloatingSurface(bar, bui.FloatingPopover).Style(style.Radius(theme.RadiusPill))
	}
	bar.Children(func() {
		renderPillBtn := func(key string, icon icons.Icon, label string, active, warn bool, onClick func()) {
			btnAttrs := []style.Attr{style.Height(buttonH), style.Radius(theme.RadiusPill), style.Align(style.Center), style.Gap(theme.Space4), style.Cursor(style.CursorPointer), style.NoShrink(true)}
			if compact {
				btnAttrs = append(btnAttrs, style.Width(buttonH), style.Padding(0), style.Justify(style.Center))
			} else {
				btnAttrs = append(btnAttrs, style.Padding(0, theme.Space6))
			}
			bg := style.Transparent
			fg := pal.TextSecondary
			if warn {
				bg = pal.WarningSurface
				fg = pal.Warning
			} else if active {
				bg = pal.SelectionBG
				fg = pal.Accent
			}
			if glassShell {
				if warn {
					btnAttrs = append(btnAttrs, style.Background(pal.Warning.Alpha(0.18)), style.BorderWidth(0.5), style.BorderColor(pal.Warning.Alpha(0.45)))
				}
			} else {
				btnAttrs = append(btnAttrs, style.Background(bg))
				if !warn && !active {
					btnAttrs = append(btnAttrs, style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Hover)))
				}
			}
			btn := ui.ButtonBase().Key(key).Style(btnAttrs...).Label(label)
			if compact {
				bui.Tooltip(btn, label)
			}
			if glassShell && !warn {
				bui.GlassControlSurface(btn, false, false, active)
			}
			st.keepCanvasButtonFocus(btn)
			btn.Children(func() {
				icons.DrawAnimated(icon, theme.IconMicro, pal.MonoIconColors(fg), active || warn)
				if !compact {
					ui.Text(label).Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(fg), style.SingleLine(true))
				}
			})
			btn.OnClick(func() {
				if onClick != nil {
					onClick()
					bui.InvalidateContext(c)
				}
			})
		}

		// One-click task toggle for non-root nodes.
		if !sel.IsTopic() {
			taskLbl := theme.Tr("设任务", "Task")
			if sel.Task != nil {
				taskLbl = theme.Tr("取消任务", "No Task")
			}
			renderPillBtn("mm-qb-task-"+id, icons.Todo, taskLbl, sel.Task != nil, false, func() {
				st.opToggleTask(sel, cb)
				st.focusCanvas(cb)
			})
			if sel.Task != nil {
				doneLbl := theme.Tr("完成", "Done")
				if *sel.Task {
					doneLbl = theme.Tr("未完", "Undone")
				}
				renderPillBtn("mm-qb-done-"+id, icons.Check, doneLbl, *sel.Task, false, func() {
					st.opFlipTaskDone(sel, cb)
					st.focusCanvas(cb)
				})
			}
		}

		// Link button (shows broken state if link is missing).
		hasLink := strings.TrimSpace(sel.Link) != ""
		linkWarn := hasLink && st.resolveLinkStatusCached(c.Now(), sel.Link, cb) == LinkStatusBroken
		linkLbl := theme.Tr("链接", "Link")
		if linkWarn {
			linkLbl = theme.Tr("重连", "Fix Link")
		} else if hasLink {
			linkLbl = theme.Tr("编辑链接", "Edit Link")
		}
		linkIcon := icons.TbLink
		if linkWarn {
			linkIcon = icons.LinkOff
		} else if hasLink {
			linkIcon = icons.LinkEdit
		}
		renderPillBtn("mm-qb-link-"+id, linkIcon, linkLbl, hasLink && !linkWarn, linkWarn, func() {
			if linkWarn {
				st.beginLinkEditBroken(sel)
			} else {
				st.beginLinkEdit(sel)
			}
		})

	})
}

func (st *BlockState) renderZoomHUD(id string, cb Callbacks) {
	c := ui.Current()
	pal := theme.Ocean()
	glassShell := theme.GlassShellEnabled()
	hud := st.keepCanvasButtonFocus(ui.Row().Key("mm-zoom-hud-"+id).Style(style.NoShrink(true), style.Padding(0, theme.Space4, 0, theme.Space4), style.Align(style.Center), style.Gap(theme.Space2), style.Origin(1, 1), bui.PopoverSpringTransitionDir(0, 5)))
	buttonH := theme.HeightMicro + theme.Space4
	if glassShell {
		bui.GlassCapsuleSurface(hud)
		buttonH = theme.GlassCapsuleBtnSize
	} else {
		hud.Style(style.Position(style.Absolute), style.Right(theme.Space10), style.Bottom(theme.Space10), style.Height(theme.HeightChrome))
		bui.FloatingSurface(hud, bui.FloatingPopover).Style(style.Radius(theme.RadiusPill))
	}
	hud.Children(func() {
		anyFolded := st.hasAnyFolded()
		foldIcon := icons.FoldAll
		foldTip := theme.Tr("折叠所有子分支", "Collapse all branches")
		if anyFolded {
			foldIcon = icons.UnfoldAll
			foldTip = theme.Tr("展开所有分支", "Expand all branches")
		}
		foldBtn := st.keepCanvasButtonFocus(bui.IconButton(foldIcon, bui.IconButtonOptions{
			ID:       "mm-hud-fold-" + id,
			Label:    foldTip,
			Tooltip:  foldTip,
			Shortcut: mmShortcutLabel("⌘⌥/", "Ctrl+Alt+/"),
			Size:     buttonH,
			IconSize: theme.IconMicro,
			Radius:   theme.RadiusPill,
		}))
		foldBtn.OnClick(func() {
			st.opToggleExpandCollapseAll()
			st.focusCanvas(cb)
			bui.InvalidateContext(c)
		})

		ui.Box().Style(style.Width(1), style.Height(theme.Space12), style.Background(pal.Hairline), style.NoShrink(true))

		outBtn := st.keepCanvasButtonFocus(bui.IconButton(icons.TbMinus, bui.IconButtonOptions{
			ID:       "mm-hud-zout-" + id,
			Label:    theme.Tr("缩小", "Zoom out"),
			Tooltip:  theme.Tr("缩小", "Zoom out"),
			Shortcut: mmShortcutLabel("⌘-", "Ctrl+-"),
			Size:     buttonH,
			IconSize: theme.IconMicro,
			Radius:   theme.RadiusPill,
		}))
		outBtn.OnClick(func() {
			st.ZoomBy(1.0 / 1.15)
			st.focusCanvas(cb)
			bui.InvalidateContext(c)
		})

		scalePct := int(math.Round(float64(st.Camera.Scale * 100)))
		if scalePct <= 0 {
			scalePct = 100
		}
		pctText := fmt.Sprintf("%d%%", scalePct)
		if st.zoomPctSig == nil {
			st.zoomPctSig = ui.NewSignal(pctText)
		} else if st.zoomPctSig.Peek() != pctText {
			bui.PostSignalSet(c, st.zoomPctSig, pctText)
		}
		zoomPctSig := st.zoomPctSig
		pctBtn := st.keepCanvasButtonFocus(ui.ButtonBase().Key("mm-hud-zpct-"+id).
			Style(style.Height(buttonH), style.MinWidth(42), style.Padding(0, theme.Space4, 0, theme.Space4), style.Radius(theme.RadiusPill), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), style.NoShrink(true)).
			Label(theme.Tr("适配画布", "Fit to view")))
		if glassShell {
			bui.GlassBareControlSurface(pctBtn, false, false, false, true)
		} else {
			pctBtn.Style(style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Hover)))
		}
		bui.TooltipShortcut(pctBtn,
			theme.Tr("点击适配画布（"+mmShortcutLabel("⌘⇧0", "Ctrl+Shift+0")+" 还原 100%）", "Click to fit ("+mmShortcutLabel("⌘⇧0", "Ctrl+Shift+0")+" 100%)"),
			mmShortcutLabel("⌘0", "Ctrl+0"))
		pctBtn.Children(func() {
			bui.ApplyUIFontFeatures(
				ui.Text(zoomPctSig).
					Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightMono)), style.TextColor(pal.Text), style.SingleLine(true)),
				"tnum",
			)
		})
		pctBtn.OnClick(func() {
			st.FitCanvas()
			st.focusCanvas(cb)
			bui.InvalidateContext(c)
		})

		inBtn := st.keepCanvasButtonFocus(bui.IconButton(icons.TbPlus, bui.IconButtonOptions{
			ID:       "mm-hud-zin-" + id,
			Label:    theme.Tr("放大", "Zoom in"),
			Tooltip:  theme.Tr("放大", "Zoom in"),
			Shortcut: mmShortcutLabel("⌘+", "Ctrl+="),
			Size:     buttonH,
			IconSize: theme.IconMicro,
			Radius:   theme.RadiusPill,
		}))
		inBtn.OnClick(func() {
			st.ZoomBy(1.15)
			st.focusCanvas(cb)
			bui.InvalidateContext(c)
		})
	})
}

func (st *BlockState) renderFindBar(id string, cb Callbacks) {
	c := ui.Current()
	pal := theme.Ocean()
	glassShell := theme.GlassShellEnabled()
	insetRight, controlRadius := theme.Space10, theme.RadiusSM
	if glassShell {
		insetRight, controlRadius = theme.GlassShellPad, theme.RadiusPill
	}
	barAttrs := []style.Attr{style.Position(style.Absolute), style.Top(theme.Space8), style.Right(insetRight), style.Height(theme.HeightControl + theme.Space4), style.Padding(0, theme.Space8, 0, theme.Space8), style.Align(style.Center), style.Gap(theme.Space4), style.Origin(1, 0), bui.PopoverSpringTransition()}
	if glassShell && st.LastCanvasW > 0 {
		barAttrs = append(barAttrs, style.Width(min(328, max(st.LastCanvasW-2*theme.GlassShellPad, 1))), style.MinWidth(0))
	}
	bar := ui.Row().Key("mm-find-bar-" + id).Style(barAttrs...).Ref(&st.FindBarHandle)
	bui.FloatingSurface(bar, bui.FloatingFindBar)
	bar.Children(func() {
		icons.DrawAnimated(icons.FindSearch, theme.IconMicro, pal.MonoIconColors(pal.TextSecondary), false)
		findSig := syncTextSignal(&st.findQuerySig, st.FindQuery)
		inp := ui.TextInputBase(findSig).
			Placeholder(theme.Tr("查找节点或链接…", "Find nodes or links…")).
			OnTextKey(bui.TakeHostChord)
		inpAttrs := []style.Attr{style.Height(theme.HeightCompact), style.Padding(0, theme.Space4, 0, theme.Space4), style.Background(style.Transparent), style.BorderWidth(0), style.FontSize(theme.FontSmall), style.TextColor(pal.Text), style.PlaceholderColor(pal.Placeholder), style.CaretColor(pal.Accent)}
		if glassShell && st.LastCanvasW > 0 {
			inpAttrs = append(inpAttrs, style.Grow(1), style.Shrink(1), style.MinWidth(0))
		} else {
			inpAttrs = append(inpAttrs, style.Width(156))
		}
		inp.Key("mm-find-in-" + id).Style(inpAttrs...).Ref(&st.FindHandle)
		bui.InputEditMenu(inp.Element)
		if st.FindFocusPending {
			st.FindFocusPending = false
			inp.Focus(ui.FocusOptions{PreventScroll: true})
			inp.SetTextSelection(0, utf8.RuneCountInString(findSig.Peek()))
		}
		liveFindComposing := inp.Composing()
		st.FindComposing = liveFindComposing
		inp.ObserveInput(func(ev ui.InputEvent) {
			switch ev.Kind {
			case ui.InputCompose:
				liveFindComposing = ev.Text != ""
				st.FindComposing = liveFindComposing
			case ui.InputText, ui.InputCommand:
				liveFindComposing = false
				st.FindComposing = false
			}
		})
		inp.OnKey(func(ev ui.KeyEvent) bool {
			if ev.Key == ui.KeyUnknown || liveFindComposing || st.FindComposing {
				return false
			}
			switch ev.Key {
			case ui.KeyTab:
				if ev.Mods == 0 || ev.Mods == ui.Shift {
					return true
				}
			case ui.KeyEscape:
				if ev.Mods == 0 {
					st.CloseFind()
					st.restoreCanvasFocusAfterEdit(cb)
					bui.InvalidateContext(c)
					return true
				}
			case ui.KeyEnter:
				if (ev.Mods & ui.Shift) != 0 {
					st.stepFind(-1)
				} else if ev.Mods == 0 {
					st.stepFind(1)
				} else {
					return false
				}
				bui.InvalidateContext(c)
				return true
			case ui.KeyDown:
				if ev.Mods == 0 {
					st.stepFind(1)
					bui.InvalidateContext(c)
					return true
				}
			case ui.KeyUp:
				if ev.Mods == 0 {
					st.stepFind(-1)
					bui.InvalidateContext(c)
					return true
				}
			case ui.KeyG:
				if theme.IsMacOS() && isMMPrimaryShiftMod(ev.Mods) {
					st.stepFind(-1)
					bui.InvalidateContext(c)
					return true
				}
				if theme.IsMacOS() && isMMPrimaryMod(ev.Mods) {
					st.stepFind(1)
					bui.InvalidateContext(c)
					return true
				}
			case ui.KeyF3:
				if !theme.IsMacOS() {
					if ev.Mods == ui.Shift {
						st.stepFind(-1)
						bui.InvalidateContext(c)
						return true
					}
					if ev.Mods == 0 {
						st.stepFind(1)
						bui.InvalidateContext(c)
						return true
					}
				}
			}
			return false
		})
		inp.OnChange(func() {
			next := findSig.Peek()
			if next != st.FindQuery {
				st.FindQuery = next
				st.FindCurrentIdx = 0
				st.recomputeFind(true)
				bui.InvalidateContext(c)
			}
		})

		qTrim := strings.TrimSpace(st.FindQuery)
		countText := ""
		countCol := pal.TextSecondary
		if qTrim != "" {
			if len(st.FindMatchIDs) == 0 {
				countText = "0/0"
				countCol = pal.Danger
			} else {
				countText = fmt.Sprintf("%d/%d", st.FindCurrentIdx+1, len(st.FindMatchIDs))
			}
		}
		if countText != "" {
			ui.Text(countText).Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightMono)), style.TextColor(countCol), style.Padding(0, theme.Space4, 0, theme.Space4), style.SingleLine(true), style.NoShrink(true))
		}

		hasMatches := len(st.FindMatchIDs) > 0
		prevBtn := bui.IconButton(icons.ChevronUp, bui.IconButtonOptions{
			ID:       "mm-find-prev-" + id,
			Label:    theme.Tr("上一个", "Previous match"),
			Tooltip:  theme.Tr("上一个", "Previous match"),
			Shortcut: mmShortcutLabel("⌘⇧G", "Shift+F3"),
			Size:     theme.HeightMicro + theme.Space2,
			IconSize: theme.IconMicro,
			Radius:   controlRadius,
			Disabled: !hasMatches,
		}).KeepFocus()
		prevBtn.OnClick(func() {
			if hasMatches {
				st.stepFind(-1)
				bui.InvalidateContext(c)
			}
		})
		nextBtn := bui.IconButton(icons.ChevronDown, bui.IconButtonOptions{
			ID:       "mm-find-next-" + id,
			Label:    theme.Tr("下一个", "Next match"),
			Tooltip:  theme.Tr("下一个", "Next match"),
			Shortcut: mmShortcutLabel("⌘G", "F3"),
			Size:     theme.HeightMicro + theme.Space2,
			IconSize: theme.IconMicro,
			Radius:   controlRadius,
			Disabled: !hasMatches,
		}).KeepFocus()
		nextBtn.OnClick(func() {
			if hasMatches {
				st.stepFind(1)
				bui.InvalidateContext(c)
			}
		})
		closeBtn := bui.IconButton(icons.Close, bui.IconButtonOptions{
			ID:       "mm-find-close-" + id,
			Label:    theme.Tr("关闭查找", "Close find"),
			Shortcut: "Esc",
			Tooltip:  theme.Tr("关闭查找", "Close find"),
			Size:     theme.HeightMicro + theme.Space2,
			IconSize: theme.IconMicro,
			Radius:   controlRadius,
		})
		closeBtn.OnClick(func() {
			st.CloseFind()
			st.focusCanvas(cb)
			bui.InvalidateContext(c)
		})
	})
	bar.OverlayShortcut(0, ui.KeyEscape, func() {
		if !st.FindComposing {
			st.CloseFind()
			st.restoreCanvasFocusAfterEdit(cb)
			bui.InvalidateContext(c)
		}
	})
}

// --- Source View ---

func (st *BlockState) renderSourceView(id string, fullscreen bool, cb Callbacks) {
	c := ui.Current()
	st.LastCanvasFocused = false
	pal := theme.Ocean()
	draft := st.LastSource
	if draft == "" && st.Root != nil {
		draft = SerializeMarkdown(st.Root)
	}
	draftSig := syncTextSignal(&st.sourceDraftSig, draft)
	glassShell := theme.GlassShellEnabled()
	padY, padX := theme.Space12, theme.Space16
	if fullscreen {
		padY, padX = theme.Space20, theme.Space24
	}
	codeFont := theme.ResolvedCodeFont()
	srcScroll := ensureScrollState(&st.SourceScroll)

	col := ui.Column().Key("mm-src-col-"+id).Style(style.Width(style.Fill), style.Height(style.Fill))
	col.Children(func() {
		ta := ui.TextAreaBase(draftSig).
			Placeholder(theme.Tr("# 中心主题\n- 分支一", "# Central Topic\n- Branch 1"))
		ta.Key("mm-src-"+id).Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Padding(padY, padX), style.BorderWidth(0), style.Background(pal.CodeBG), style.Font(codeFont), style.FontSize(theme.FontSmall), style.LineHeight(1.6), style.TextColor(pal.CodeBlock().TextFG), style.PlaceholderColor(pal.Placeholder), style.CaretColor(pal.Accent), style.SelectionColor(pal.EditorSelectionBG())).
			Ref(&st.SourceHandle)
		bui.InputEditMenu(ta.Element)
		if cb.ReadOnly {
			ta.ReadOnly(true)
		}
		fsRestore := !fullscreen && st.consumeFullscreenFocusRestore()
		reqFocus, reqPreventScroll := st.consumeViewFocus()
		if fsRestore || reqFocus {
			if fsRestore || reqPreventScroll {
				ta.Focus(ui.FocusOptions{PreventScroll: true})
			} else {
				ta.Focus()
			}
			if fsRestore && cb.OnRequestFocus != nil {
				cb.OnRequestFocus()
			}
		}
		liveSourceComposing := ta.Composing()
		st.SourceComposing = liveSourceComposing
		ta.ObserveInput(func(ev ui.InputEvent) {
			switch ev.Kind {
			case ui.InputCompose:
				liveSourceComposing = ev.Text != ""
				st.SourceComposing = liveSourceComposing
			case ui.InputText, ui.InputCommand:
				liveSourceComposing = false
				st.SourceComposing = false
			}
		})
		ta.OnTextKey(bui.WithHostChords(func(k ui.TextKey) bool {
			if k.Key == ui.KeyUnknown || liveSourceComposing {
				return false
			}
			flushSource := func() {
				if cb.ReadOnly {
					return
				}
				live := k.Text()
				if live != st.LastSource {
					st.SyncSource(live, Config{})
					if cb.OnChange != nil {
						cb.OnChange(live)
					}
				}
			}
			if cb.OnHostNavKey != nil && cb.OnHostNavKey(k.Key, k.Mods) {
				flushSource()
				bui.InvalidateContext(c)
				return true
			}
			if st.captureBlockTextKey(k) {
				flushSource()
				bui.InvalidateContext(c)
				return true
			}
			return false
		}))
		bui.AutoHideScrollbars(ta.Element, srcScroll)
		ta.OnChange(func() {
			if cb.ReadOnly {
				return
			}
			next := draftSig.Peek()
			if next != st.LastSource {
				st.SyncSource(next, Config{})
				if cb.OnChange != nil {
					cb.OnChange(next)
				}
				bui.InvalidateContext(c)
			}
		})

		// Bottom syntax status bar with live counts, syntax warnings, and quick template inserts.
		issues := CheckSourceSyntax(draft)
		nodes, tasks, links := st.Root.CountStats()
		bar := ui.Row().Key("mm-src-bar-"+id).Style(style.Width(style.Fill), style.Height(theme.HeightControl), style.NoShrink(true), style.Padding(0, theme.Space10, 0, theme.Space10), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(theme.Space8))
		bar.OnScroll(swallowScroll)
		if glassShell {
			bui.GlassCapsuleSurface(bar).Style(style.Width(style.AutoMargin), style.AlignSelf(style.Stretch),
				style.Margin(theme.Space4, theme.GlassShellPad, theme.GlassShellPad, theme.GlassShellPad))
			if !c.Preferences().ReduceTransparency {
				ui.Show(func() bool { return srcScroll.Y() > theme.Space2 }, func() {
					bui.GlassTopScrollEdge("mm-source-top-edge-"+id, pal.CodeBG).Style(style.Height(theme.Space16), style.ZIndex(0))
				})
				ui.Show(func() bool { return srcScroll.MaxY()-srcScroll.Y() > theme.Space2 }, func() {
					bui.GlassBottomScrollEdge("mm-source-bottom-edge-"+id, pal.CodeBG, theme.Space16).
						Style(style.Bottom(theme.GlassCapsuleHeight + theme.Space4 + theme.GlassShellPad))
				})
			}
		} else {
			bar.Style(style.Background(pal.HintBand)).DrawOver(func(p *ui.Painter, r ui.Rect) {
				p.Line(r.X, r.Y+0.5, r.X+r.W, r.Y+0.5, 1, pal.Hairline)
			})
		}
		bar.Children(func() {
			left := ui.Row().Key("mm-src-stat-"+id).Style(style.Align(style.Center), style.Gap(theme.Space8), style.Grow(1), style.Shrink(1), style.MinWidth(0))
			left.Children(func() {
				bui.MetricChip(strconv.Itoa(nodes), theme.Tr("节点", "nodes"))
				bui.MetricChip(strconv.Itoa(tasks), theme.Tr("任务", "tasks"))
				bui.MetricChip(strconv.Itoa(links), theme.Tr("链接", "links"))
				if len(issues) > 0 {
					warnMsg := fmt.Sprintf("L%d: %s", issues[0].Line, issues[0].Message)
					if len(issues) > 1 {
						warnMsg += fmt.Sprintf(" (+%d)", len(issues)-1)
					}
					badge := ui.Row().Key("mm-src-warn-"+id).Style(style.Height(theme.HeightMicro+theme.Space2), style.Padding(0, theme.Space6, 0, theme.Space6), style.Align(style.Center), style.Radius(theme.RadiusSM), style.Background(pal.WarningSurface), style.BorderWidth(1), style.BorderColor(pal.Warning.Alpha(0.45)), style.Shrink(1), style.MinWidth(0))
					badge.Children(func() {
						ui.Text(warnMsg).Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Warning), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
					})
				}
			})

			if !cb.ReadOnly {
				right := ui.Row().Key("mm-src-ins-"+id).Style(style.Align(style.Center), style.Gap(theme.Space4), style.NoShrink(true))
				right.Children(func() {
					insertSnippet := func(snippet string) {
						next := draftSig.Peek()
						if next != "" && !strings.HasSuffix(next, "\n") {
							next += "\n"
						}
						next += snippet
						draftSig.Set(next)
						st.SyncSource(next, Config{})
						if cb.OnChange != nil {
							cb.OnChange(next)
						}
						bui.InvalidateContext(c)
					}
					renderInsBtn := func(key, label, snippet string) {
						btn := ui.ButtonBase().Key(key).Style(style.Height(theme.HeightMicro+theme.Space2), style.Padding(0, theme.Space6, 0, theme.Space6), style.Radius(theme.RadiusSM), style.BorderWidth(1), style.BorderColor(pal.BtnBorder), style.Background(pal.Paper), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), style.NoShrink(true)).Label(label)
						if glassShell {
							bui.GlassControlSurface(btn, false, false, false)
						} else {
							btn.Style(style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Hover)))
						}
						btn.Children(func() {
							ui.Text(label).Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.TextSecondary), style.SingleLine(true))
						})
						btn.OnClick(func() {
							insertSnippet(snippet)
						})
					}
					renderInsBtn("mm-src-ins-task-"+id, theme.Tr("+ 任务", "+ Task"), theme.Tr("- [ ] 待办事项", "- [ ] Todo item"))
					renderInsBtn("mm-src-ins-link-"+id, theme.Tr("+ 内链", "+ Link"), theme.Tr("- [相关笔记](note.md)", "- [Related Note](note.md)"))
				})
			}
		})
	})
}

// --- Export Dropdown Menu ---

func (st *BlockState) restoreFocusAfterPopover(cb Callbacks) {
	if st.EditingID != 0 {
		if st.EditHandle.Valid() {
			st.EditHandle.Focus(ui.FocusOptions{PreventScroll: true})
		}
		return
	}
	st.focusCanvas(cb)
}

func (st *BlockState) renderExportMenu(id string, fixedHeight float32, cb Callbacks) {
	c := ui.Current()
	pal := theme.Ocean()
	closeExport := func() {
		st.ExportMenuOpen = false
		st.restoreFocusAfterPopover(cb)
		bui.InvalidateContext(c)
	}
	// Backdrop to close on outside click or Escape.
	scrim := ui.Box().Key("mm-exp-scrim-"+id).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Background(style.Transparent))
	scrim.OnClick(closeExport)
	scrim.OverlayShortcut(0, ui.KeyEscape, closeExport)

	availH := st.LastCanvasH
	if availH <= 0 {
		availH = fixedHeight
	}
	if availH <= 0 {
		availH = 310
	}
	maxMenuH := max(float32(140), availH-theme.Space12)

	glassShell := theme.GlassShellEnabled()
	menuWidth, menuTop := float32(228), theme.Space6
	menuInset := theme.Space8
	rowRadius, rowHeight := theme.RadiusSM, theme.MenuItemHeight
	if glassShell {
		menuTop, menuInset, rowRadius, rowHeight = theme.GlassShellPad, theme.GlassShellPad, theme.RadiusListG, theme.GlassMenuItemHeight
	}
	if st.LastCanvasW > 0 {
		menuWidth = min(menuWidth, max(st.LastCanvasW-2*menuInset, 1))
	}
	panel := ui.Column().Key("mm-exp-menu-"+id).Style(style.Position(style.Absolute), style.Top(menuTop), style.Right(theme.Space8), style.Width(menuWidth), style.MaxHeight(maxMenuH), style.Padding(theme.MenuPadding), style.Origin(1, 0), bui.PopoverSpringTransition())
	bui.FloatingSurface(panel, bui.FloatingMenu)
	panel.Children(func() {
		scrollMaxH := max(float32(120), maxMenuH-theme.MenuPadding*2)
		scr := bui.Scroll(ensureScrollState(&st.ExportMenuScroll)).Key("mm-exp-scroll-"+id).
			Style(style.Width(style.Fill), style.MaxHeight(scrollMaxH))
		scr.Children(func() {
			content := ui.Column().Key("mm-exp-content-"+id).Style(style.Width(style.Fill), style.Gap(theme.MenuGap))
			content.Children(func() {
				// Background theme selector for raster/PDF exports.
				ui.Text(theme.Tr("导出背景", "Export background")).
					Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(pal.TextSecondary), style.Padding(theme.Space4, theme.Space8, theme.Space2, theme.Space8), style.SingleLine(true))

				curTheme := st.ExportTheme
				if curTheme == "" {
					curTheme = ExportThemeAuto
				}
				themeRow := ui.Row().Key("mm-exp-theme-"+id).Style(style.Width(style.Fill), style.Padding(0, theme.Space4, 0, theme.Space4), style.Gap(theme.Space2))
				themeRow.Children(func() {
					opts := []struct {
						mode  ExportTheme
						label string
					}{
						{ExportThemeAuto, theme.Tr("跟随", "Auto")},
						{ExportThemeLight, theme.Tr("浅色", "Light")},
						{ExportThemeDark, theme.Tr("深色", "Dark")},
					}
					for _, o := range opts {
						opt := o
						active := curTheme == opt.mode
						btn := st.keepCanvasButtonFocus(ui.ButtonBase().Key("mm-exp-th-"+id+"-"+string(opt.mode)).
							Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Height(theme.HeightCompact), style.Radius(theme.RadiusSM), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Label(opt.label))
						if glassShell {
							bui.GlassControlSurface(btn, false, false, active)
						} else if active {
							btn.Style(style.Background(pal.Selected), style.BorderWidth(1), style.BorderColor(pal.SelectedBorder))
						} else {
							btn.Style(style.Hover(style.Background(pal.MenuHover)), style.Pressed(style.Background(pal.MenuHover)))
						}
						fg := pal.TextSecondary
						if active {
							fg = pal.Text
						}
						btn.Children(func() {
							ui.Text(opt.label).Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(fg), style.SingleLine(true))
						})
						btn.OnClick(func() {
							st.ExportTheme = opt.mode
							st.focusCanvas(cb)
							bui.InvalidateContext(c)
						})
					}
				})

				bui.MenuDivider(pal.MenuSeparator, theme.Space4)

				// Quick clipboard copy actions.
				renderClipRow := func(key string, icon icons.Icon, label string, onClick func()) {
					row := st.keepCanvasButtonFocus(ui.ButtonBase().Key(key).
						Style(style.Width(style.Fill), style.Height(rowHeight), style.Padding(0, theme.Space8, 0, theme.Space8), style.Radius(rowRadius), style.Align(style.Center), style.Justify(style.Start), style.Gap(theme.Space8), style.Cursor(style.CursorPointer), style.Hover(style.Background(pal.MenuHover)), style.Pressed(style.Background(pal.MenuHover))).Label(label))
					row.Children(func() {
						icons.DrawAnimated(icon, theme.IconInline, pal.DuoIconColors(pal.TextSecondary), false)
						ui.Text(label).Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Text), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
					})
					row.OnClick(func() {
						if onClick != nil {
							onClick()
							st.focusCanvas(cb)
							bui.InvalidateContext(c)
						}
					})
				}

				renderClipRow("mm-exp-copy-png-"+id, icons.Image, theme.Tr("复制 PNG 图片", "Copy PNG Image"), func() {
					st.copyPNGToClipboard(cb)
				})
				renderClipRow("mm-exp-copy-md-"+id, icons.Copy, theme.Tr("复制 Markdown", "Copy Markdown"), func() {
					st.copyMarkdownToClipboard(cb)
				})

				bui.MenuDivider(pal.MenuSeparator, theme.Space4)

				ui.Text(theme.Tr("导出文件", "Export file")).
					Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(pal.TextSecondary), style.Padding(theme.Space2, theme.Space8, theme.Space2, theme.Space8), style.SingleLine(true))

				renderFmtRow := func(label, ext string, format Format) {
					row := st.keepCanvasButtonFocus(ui.ButtonBase().Key("mm-exp-item-"+id+"-"+ext).
						Style(style.Width(style.Fill), style.Height(rowHeight), style.Padding(0, theme.Space8, 0, theme.Space8), style.Radius(rowRadius), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Cursor(style.CursorPointer), style.Hover(style.Background(pal.MenuHover)), style.Pressed(style.Background(pal.MenuHover))).Label(label))
					row.Children(func() {
						ui.Text(label).Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Text), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
						ui.Text("."+ext).Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightMono)), style.TextColor(pal.TextSecondary), style.SingleLine(true), style.NoShrink(true))
					})
					row.OnClick(func() {
						st.triggerExport(format, cb)
						st.focusCanvas(cb)
						bui.InvalidateContext(c)
					})
				}

				renderFmtRow("Markdown", "md", FormatMarkdown)
				renderFmtRow("OPML", "opml", FormatOPML)
				renderFmtRow("FreeMind", "mm", FormatFreeMind)
				renderFmtRow("XMind", "xmind", FormatXMind)

				bui.MenuDivider(pal.MenuSeparator, theme.Space4)

				renderFmtRow(theme.Tr("PNG 图片", "PNG Image"), "png", FormatPNG)
				renderFmtRow("PDF", "pdf", FormatPDF)

				if !cb.ReadOnly {
					bui.MenuDivider(pal.MenuSeparator, theme.Space4)
					impRow := st.keepCanvasButtonFocus(ui.ButtonBase().Key("mm-exp-imp-"+id).
						Style(style.Width(style.Fill), style.Height(rowHeight), style.Padding(0, theme.Space8, 0, theme.Space8), style.Radius(rowRadius), style.Align(style.Center), style.Justify(style.Start), style.Gap(theme.Space8), style.Cursor(style.CursorPointer), style.Hover(style.Background(pal.MenuHover)), style.Pressed(style.Background(pal.MenuHover))).Label(theme.Tr("导入文件", "Import File")))
					impRow.Children(func() {
						icons.DrawAnimated(icons.Upload, theme.IconInline, pal.DuoIconColors(pal.TextSecondary), false)
						ui.Text(theme.Tr("导入文件", "Import File")).Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Text), style.SingleLine(true))
					})
					impRow.OnClick(func() {
						st.triggerImport(cb)
						st.focusCanvas(cb)
						bui.InvalidateContext(c)
					})
				}
			})
		})
	})
}

// --- Link-to-Note Popover (Anchored to Selected Node with Keyboard Navigation) ---

func (st *BlockState) renderLinkPopover(id string, cb Callbacks) {
	c := ui.Current()
	pal := theme.Ocean()
	closeLink := func() {
		st.LinkNodeID = 0
		st.LinkBrokenNotice = false
		st.LinkFocusPending = false
		st.LinkComposing = false
		st.focusCanvas(cb)
		bui.InvalidateContext(c)
	}
	scrim := ui.Box().Key("mm-link-scrim-"+id).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Background(style.Transparent))
	scrim.OnClick(closeLink)
	scrim.OverlayShortcut(0, ui.KeyEscape, func() {
		if !st.LinkComposing {
			closeLink()
		}
	})

	var targetNode *Node
	if st.Root != nil {
		targetNode = st.Root.FindByID(st.LinkNodeID)
	}
	if targetNode == nil {
		st.LinkNodeID = 0
		st.LinkBrokenNotice = false
		return
	}

	// Filter candidate notes upfront so Up/Down/Enter keyboard navigation and list rendering share exact items.
	var filtered []NoteCandidate
	if cb.OnListNotes != nil {
		notes := cb.OnListNotes()
		q := strings.ToLower(strings.TrimSpace(st.LinkDraft))
		for _, nc := range notes {
			disp := nc.DisplayPath
			if disp == "" {
				disp = nc.RelPath
			}
			if q != "" && !strings.Contains(strings.ToLower(nc.Title), q) &&
				!strings.Contains(strings.ToLower(nc.RelPath), q) &&
				!strings.Contains(strings.ToLower(disp), q) {
				continue
			}
			filtered = append(filtered, nc)
			if len(filtered) >= 30 {
				break
			}
		}
	}
	if st.LinkActiveIdx >= len(filtered) {
		st.LinkActiveIdx = len(filtered) - 1
	}
	if st.LinkActiveIdx < -1 {
		st.LinkActiveIdx = -1
	}

	// Every section is inset by linkGutter; the list alone spans the full panel
	// width so its scrollbar rides in that gutter instead of over the rows.
	const (
		linkCandidateRowH float32 = 44
		linkVisibleRows           = 4
		linkGutter                = theme.Space12
		linkFrameH                = 2*theme.Space12 + theme.HeightControl + theme.Space8 + theme.HeightCompact
	)
	glassShell := theme.GlassShellEnabled()
	popInset := theme.Space8
	if glassShell {
		popInset = theme.GlassShellPad
	}
	frameH := linkFrameH
	if st.LinkBrokenNotice {
		frameH += 34 + theme.Space8
	}
	linkListH := bui.MenuListHeight(min(len(filtered), linkVisibleRows), linkCandidateRowH)
	if st.LastCanvasH > 0 {
		linkListH = min(linkListH, max(linkCandidateRowH, st.LastCanvasH-frameH-theme.Space8-2*popInset))
	}
	linkScroll := ensureScrollState(&st.LinkListScroll)

	popW := float32(320)
	if st.LastCanvasW > 0 {
		popW = min(popW, max(st.LastCanvasW-2*popInset, 1))
	}
	estH := frameH
	if len(filtered) > 0 {
		estH += linkListH + theme.Space8
	}

	panelAttrs := []style.Attr{style.Position(style.Absolute), style.Width(popW), style.Padding(theme.Space12, 0), style.Gap(theme.Space8)}
	if st.LastCanvasH > 0 {
		panelAttrs = append(panelAttrs, style.MaxHeight(max(st.LastCanvasH-2*popInset, 1)), style.Overflow(style.Clip))
	}
	// Anchor popover cleanly near the target node when in Map view, flipping above if near bottom edge.
	if st.View == ViewMap && st.LastCanvasW > 0 && st.LastCanvasH > 0 {
		scale := st.Camera.Scale
		if scale <= 0 {
			scale = 1
		}
		sx, sy := st.Camera.WorldToScreen(targetNode.X, targetNode.Y-targetNode.H/2)
		sh := targetNode.H * scale
		px := clampFloat32(sx, theme.Space8, max(theme.Space8, st.LastCanvasW-popW-theme.Space8))
		py := sy + sh + theme.Space8
		placedAbove := false
		if py+estH > st.LastCanvasH-theme.Space8 {
			above := sy - estH - theme.Space8
			if above >= theme.Space8 {
				py = above
				placedAbove = true
			} else {
				py = clampFloat32(py, theme.Space8, max(theme.Space8, st.LastCanvasH-estH-theme.Space8))
			}
		}
		panelAttrs = append(panelAttrs, style.Left(px), style.Top(py))
		if placedAbove {
			panelAttrs = append(panelAttrs, style.Origin(0, 1), bui.PopoverSpringTransitionDir(0, 5))
		} else {
			panelAttrs = append(panelAttrs, style.Origin(0, 0), bui.PopoverSpringTransition())
		}
	} else {
		panelAttrs = append(panelAttrs, style.Top(theme.Space12), style.Right(theme.Space12), style.Origin(1, 0), bui.PopoverSpringTransition())
	}
	panel := ui.Column().Key("mm-link-pop-" + id).Style(panelAttrs...).Ref(&st.LinkPanelHandle)
	bui.FloatingSurface(panel, bui.FloatingPopover)

	// The wheel stays inside the popover: only a list that can still move takes
	// it, everything else is swallowed instead of scrolling the note behind.
	listTakesScroll := false
	panel.OnScroll(func(ui.ScrollEvent) bool {
		took := !listTakesScroll
		listTakesScroll = false
		return took
	})

	panel.Children(func() {
		if st.LinkBrokenNotice {
			warn := ui.Row().Key("mm-link-warn-"+id).Style(style.Width(style.Fill), style.Margin(0, linkGutter), style.Padding(theme.Space6, theme.Space8), style.Radius(theme.RadiusSM), style.Background(pal.WarningSurface), style.BorderWidth(1), style.BorderColor(pal.Warning.Alpha(0.45)))
			warn.Children(func() {
				ui.Text(theme.Tr("目标笔记不存在或已移动，请重新选择或移除链接", "Target note missing or moved; pick a new target or remove link")).
					Style(style.FontSize(theme.FontMeta), style.TextColor(pal.Warning))
			})
		}

		linkSig := syncTextSignal(&st.linkDraftSig, st.LinkDraft)
		// Same inset as the candidate rows, so the typed text and their icons share one left edge.
		linkPadX := theme.Space10
		var linkInp *ui.TextInputElement
		well, inp := bui.InputWell("mm-link-well-"+id, linkPadX, linkPadX, func() ui.Element {
			linkInp = ui.TextInputBase(linkSig).
				Placeholder(theme.Tr("链接到笔记，或输入 https://…", "Link to a note, or type https://…")).
				OnTextKey(bui.TakeHostChord)
			return linkInp.Key("mm-link-in-"+id).
				Style(style.FontSize(theme.FontSmall), style.TextColor(pal.Text), style.PlaceholderColor(pal.Placeholder), style.CaretColor(pal.Accent)).
				Ref(&st.LinkHandle)
		})
		well.Style(style.Width(style.Fill), style.Margin(0, linkGutter), style.Height(theme.HeightControl),
			style.Radius(theme.RadiusMD), style.Background(pal.Paper), style.BorderWidth(1), style.BorderColor(pal.BtnBorder))
		bui.InputEditMenu(inp)
		if glassShell {
			bui.GlassControlSurface(well, false, false, inp.Focused())
		}
		if st.LinkFocusPending {
			st.LinkFocusPending = false
			inp.Focus(ui.FocusOptions{PreventScroll: true})
		}
		liveLinkComposing := linkInp.Composing()
		st.LinkComposing = liveLinkComposing
		inp.ObserveInput(func(ev ui.InputEvent) {
			switch ev.Kind {
			case ui.InputCompose:
				liveLinkComposing = ev.Text != ""
				st.LinkComposing = liveLinkComposing
			case ui.InputText, ui.InputCommand:
				liveLinkComposing = false
				st.LinkComposing = false
			}
		})
		inp.OnKey(func(ev ui.KeyEvent) bool {
			if ev.Key == ui.KeyUnknown || liveLinkComposing || st.LinkComposing {
				return false
			}
			switch ev.Key {
			case ui.KeyTab:
				if ev.Mods == 0 || ev.Mods == ui.Shift {
					return true
				}
			case ui.KeyDown:
				if ev.Mods == 0 && len(filtered) > 0 {
					st.LinkActiveIdx = (st.LinkActiveIdx + 1) % len(filtered)
					st.LinkRevealPending = true
					bui.InvalidateContext(c)
					return true
				}
			case ui.KeyUp:
				if ev.Mods == 0 && len(filtered) > 0 {
					if st.LinkActiveIdx <= 0 {
						st.LinkActiveIdx = len(filtered) - 1
					} else {
						st.LinkActiveIdx--
					}
					st.LinkRevealPending = true
					bui.InvalidateContext(c)
					return true
				}
			case ui.KeyEnter:
				if ev.Mods == 0 {
					if st.LinkActiveIdx >= 0 && st.LinkActiveIdx < len(filtered) {
						st.applyLink(filtered[st.LinkActiveIdx].RelPath, cb)
					} else {
						st.applyLink(st.LinkDraft, cb)
					}
					st.focusCanvas(cb)
					bui.InvalidateContext(c)
					return true
				}
			case ui.KeyEscape:
				if ev.Mods == 0 {
					closeLink()
					return true
				}
			}
			return false
		})
		linkInp.OnChange(func() {
			next := linkSig.Peek()
			if next != st.LinkDraft {
				st.LinkDraft = next
				st.LinkActiveIdx = -1
				linkScroll.ScrollTo(0, 0)
				bui.InvalidateContext(c)
			}
		})

		// Scrollable candidate list with relative directory path.
		if len(filtered) > 0 {
			listEl := bui.VirtualMenuList(bui.VirtualMenuListOptions{
				ID:           "mm-link-list-" + id,
				Scroll:       linkScroll,
				Count:        len(filtered),
				RowHeight:    linkCandidateRowH,
				Height:       linkListH,
				Cursor:       st.LinkActiveIdx,
				RevealCursor: &st.LinkRevealPending,
				Row: func(idx int) {
					cand := filtered[idx]
					isActive := st.LinkActiveIdx == idx
					row := ui.ButtonBase().Key("mm-link-note-"+id+"-"+cand.RelPath).
						Style(style.Width(style.Fill), style.Height(linkCandidateRowH), style.NoShrink(true), style.Padding(0, theme.Space10), style.Radius(theme.RadiusSM), style.Align(style.Center), style.Justify(style.Start), style.Gap(theme.Space10), style.Cursor(style.CursorPointer)).Label(cand.Title)
					type mindmapLinkPickerSelectionMatch struct{ id string }
					slide := isActive && glassShell && bui.SlidesSelection()
					if glassShell {
						// A sliding capsule, drawn as the row's first child, is the selection surface.
						bui.GlassListRowSurface(row, isActive && !slide, false)
					} else if isActive {
						row.Style(style.Background(pal.SelectionBG))
					} else {
						row.Style(style.Hover(style.Background(pal.MenuHover)), style.Pressed(style.Background(pal.MenuHover)))
					}
					row.Children(func() {
						if slide {
							bui.SlidingSelectionPill(mindmapLinkPickerSelectionMatch{id: id})
						}
						icCol := pal.TextSecondary
						if isActive {
							icCol = pal.Accent
						}
						icons.DrawAnimated(icons.Note, theme.IconRow, pal.DuoIconColors(icCol), isActive)
						infoCol := ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(theme.Space2))
						infoCol.Children(func() {
							titleCol := pal.Text
							if isActive && !glassShell {
								titleCol = pal.SelectionFG
							}
							ui.Text(cand.Title).Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(titleCol), style.SingleLine(true), style.Ellipsis("…"))
							dispPath := cand.DisplayPath
							if dispPath == "" {
								dispPath = cand.RelPath
							}
							dir := filepath.ToSlash(filepath.Dir(dispPath))
							pathLabel := dispPath
							if dir != "." && dir != "" {
								pathLabel = dir + "/"
							}
							ui.Text(pathLabel).Style(style.FontSize(theme.FontMeta), style.TextColor(pal.TextSecondary), style.SingleLine(true), style.Ellipsis("…")).TruncateMiddle()
						})
					})
					row.OnClick(func() {
						st.applyLink(cand.RelPath, cb)
						st.focusCanvas(cb)
						bui.InvalidateContext(c)
					})
				},
			})
			sb := bui.StandardScrollbarStyle(pal)
			sb.TrackWidth, sb.ThumbWidth, sb.Square, sb.Flush = linkGutter, 3, false, false
			listEl.Style(style.Padding(0, linkGutter)).ScrollbarStyle(sb)
			listEl.OnScroll(func(ev ui.ScrollEvent) bool {
				bui.NotifyScrollActivity()
				listTakesScroll = (ev.DY > 0 && linkScroll.Y() < linkScroll.MaxY()-0.5) || (ev.DY < 0 && linkScroll.Y() > 0.5)
				return false
			})
		}

		// Footer action bar: [Remove] [Open] ... [Cancel] [Apply]
		btnRow := ui.Row().Key("mm-link-btns-"+id).Style(style.Width(style.Fill), style.Margin(0, linkGutter), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(theme.Space6))
		btnRow.Children(func() {
			leftBtns := ui.Row().Key("mm-link-lbtns-"+id).Style(style.Align(style.Center), style.Gap(theme.Space4), style.NoShrink(true))
			leftBtns.Children(func() {
				if strings.TrimSpace(targetNode.Link) != "" {
					remBtn := ui.ButtonBase().Key("mm-link-rem-"+id).Style(style.Height(theme.HeightCompact), style.Padding(0, theme.Space8, 0, theme.Space8), style.Radius(theme.RadiusMD), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), style.Hover(style.Background(pal.DangerSurface)), style.Pressed(style.Background(pal.DangerSurface))).
						Label(theme.Tr("移除", "Remove"))
					remBtn.Children(func() {
						ui.Text(theme.Tr("移除", "Remove")).Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.MenuDangerFG), style.SingleLine(true))
					})
					remBtn.OnClick(func() {
						st.applyLink("", cb)
						st.focusCanvas(cb)
						bui.InvalidateContext(c)
					})
				}
				draftTrim := strings.TrimSpace(st.LinkDraft)
				if draftTrim != "" && st.resolveLinkStatusCached(c.Now(), draftTrim, cb) != LinkStatusBroken {
					openBtn := ui.ButtonBase().Key("mm-link-open-"+id).Style(style.Height(theme.HeightCompact), style.Padding(0, theme.Space8, 0, theme.Space8), style.Radius(theme.RadiusMD), style.BorderWidth(1), style.BorderColor(pal.BtnBorder), style.Background(pal.Paper), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).
						Label(theme.Tr("打开", "Open"))
					if glassShell {
						bui.GlassControlSurface(openBtn, false, false, false)
					} else {
						openBtn.Style(style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Hover)))
					}
					openBtn.Children(func() {
						ui.Text(theme.Tr("打开", "Open")).Style(style.FontSize(theme.FontSmall), style.TextColor(pal.Accent), style.SingleLine(true))
					})
					openBtn.OnClick(func() {
						st.applyLink(draftTrim, cb)
						st.openNodeLink(c.Now(), targetNode, cb)
						bui.InvalidateContext(c)
					})
				}
			})

			rightBtns := ui.Row().Key("mm-link-rbtns-"+id).Style(style.Align(style.Center), style.Gap(theme.Space6), style.NoShrink(true))
			rightBtns.Children(func() {
				cancel := ui.ButtonBase().Key("mm-link-cancel-"+id).Style(style.Height(theme.HeightCompact), style.Padding(0, theme.Space10, 0, theme.Space10), style.Radius(theme.RadiusMD), style.BorderWidth(1), style.BorderColor(pal.BtnBorder), style.Background(pal.Paper), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).
					Label(theme.Tr("取消", "Cancel"))
				if glassShell {
					bui.GlassControlSurface(cancel, false, false, false)
				} else {
					cancel.Style(style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Hover)))
				}
				cancel.Children(func() {
					ui.Text(theme.Tr("取消", "Cancel")).Style(style.FontSize(theme.FontSmall), style.TextColor(pal.TextSecondary), style.SingleLine(true))
				})
				cancel.OnClick(func() {
					closeLink()
				})

				okBtn := ui.ButtonBase().Key("mm-link-ok-"+id).Style(style.Height(theme.HeightCompact), style.Padding(0, theme.Space12, 0, theme.Space12), style.Radius(theme.RadiusMD), style.Background(pal.Accent), style.Hover(style.Background(pal.AccentHover)), style.Pressed(style.Background(pal.AccentHover)), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).
					Label(theme.Tr("确定", "Apply"))
				okBtn.Children(func() {
					ui.Text(theme.Tr("确定", "Apply")).Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Paper), style.SingleLine(true))
				})
				okBtn.OnClick(func() {
					if st.LinkActiveIdx >= 0 && st.LinkActiveIdx < len(filtered) {
						st.applyLink(filtered[st.LinkActiveIdx].RelPath, cb)
					} else {
						st.applyLink(st.LinkDraft, cb)
					}
					st.focusCanvas(cb)
					bui.InvalidateContext(c)
				})
			})
		})
	})
}

// --- Grouped Shortcut Cheat-Sheet Popover ---

func (st *BlockState) renderShortcutsPopover(id string, cb Callbacks) {
	c := ui.Current()
	pal := theme.Ocean()
	closeShortcuts := func() {
		st.ShortcutsOpen = false
		st.restoreFocusAfterPopover(cb)
		bui.InvalidateContext(c)
	}
	scrim := ui.Box().Key("mm-sc-scrim-"+id).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), style.Background(style.Transparent))
	scrim.OnClick(closeShortcuts)
	scrim.OverlayShortcut(0, ui.KeyEscape, closeShortcuts)

	k := mmShortcutLabel
	type scEntry struct {
		keys  []string
		label string
	}
	type scGroup struct {
		title string
		items []scEntry
	}
	groups := []scGroup{
		{
			title: theme.Tr("视图与全局", "Views & Window"),
			items: []scEntry{
				{[]string{k("⌘1/2/3", "Ctrl+1/2/3")}, theme.Tr("切换导图 / 大纲 / 源码", "Map / Outline / Source")},
				{[]string{k("⌘⇧↵", "Ctrl+Shift+Enter")}, theme.Tr("进入 / 退出全屏", "Toggle fullscreen")},
				{[]string{k("⌘⇧L", "Ctrl+Shift+L")}, theme.Tr("切换左右 / 平衡布局", "Toggle layout")},
				{[]string{k("⌘⇧/", "Ctrl+Shift+/")}, theme.Tr("打开 / 关闭快捷键速查", "Toggle shortcuts")},
				{[]string{"Esc"}, theme.Tr("取消 / 关闭弹窗 / 退全屏", "Cancel / close / exit fullscreen")},
			},
		},
		{
			title: theme.Tr("建树与编辑", "Tree & Editing"),
			items: []scEntry{
				{[]string{k("Tab", "Tab / Ins")}, theme.Tr("添加子节点", "Add child")},
				{[]string{k("↵", "Enter")}, theme.Tr("下方同级节点（中心主题上即新建中心主题）", "Add sibling below (new central topic on a central topic)")},
				{[]string{k("⇧↵", "Shift+Enter")}, theme.Tr("上方同级节点", "Add sibling above")},
				{[]string{k("⇧Tab", "Shift+Tab")}, theme.Tr("插入父节点", "Insert parent")},
				{[]string{"F2", k("⌘E", "Ctrl+E")}, theme.Tr("重命名 / 编辑节点", "Rename / edit topic")},
				{[]string{k("⇧↵", "Shift+Enter"), k("⌥↵", "Alt+Enter")}, theme.Tr("编辑态内换行", "Newline while editing")},
				{[]string{k("⌫", "Del")}, theme.Tr("删除所选分支", "Delete branch")},
				{[]string{k("⇧⌫", "Shift+Del"), k("⌥⌫", "Alt+Del")}, theme.Tr("仅删节点（保留子级）", "Delete single node")},
			},
		},
		{
			title: theme.Tr("层级、选中与历史", "Structure, Selection & History"),
			items: []scEntry{
				{[]string{k("⌥↑↓", "Alt+↑↓")}, theme.Tr("同级上下移动", "Move up / down")},
				{[]string{k("⌥←→", "Alt+←→")}, theme.Tr("升级 / 降级节点", "Promote / demote")},
				{[]string{k("⌘A", "Ctrl+A")}, theme.Tr("全选可见节点", "Select all nodes")},
				{[]string{k("⌘⇧A", "Ctrl+Shift+A")}, theme.Tr("选中同级节点", "Select siblings")},
				{[]string{k("⌘⌥A", "Ctrl+Alt+A")}, theme.Tr("选中当前分支", "Select subtree")},
				{[]string{k("⌘C / X / V", "Ctrl+C / X / V")}, theme.Tr("复制 / 剪切 / 粘贴分支", "Copy / cut / paste")},
				{[]string{k("⌘D", "Ctrl+D")}, theme.Tr("创建分支副本", "Duplicate branch")},
				{[]string{k("⌘Z", "Ctrl+Z")}, theme.Tr("撤销", "Undo")},
				{[]string{k("⌘⇧Z", "Ctrl+Y / Ctrl+Shift+Z")}, theme.Tr("重做", "Redo")},
			},
		},
		{
			title: theme.Tr("大纲", "Outline"),
			items: []scEntry{
				{[]string{k("↵", "Enter"), "Tab", k("⇧Tab", "Shift+Tab")}, theme.Tr("新行 / 缩进 / 反缩进", "New row / indent / outdent")},
				{[]string{k("⇧↑↓", "Shift+↑↓")}, theme.Tr("多行选中（再按 ⌫ Tab ⌥↑↓ ⌘C 批量操作）", "Select rows (then ⌫ Tab ⌥↑↓ ⌘C)")},
				{[]string{theme.Tr("拖圆点", "Drag dot")}, theme.Tr("调整顺序和层级（往右拖成子项）", "Reorder / nest (drag right to nest)")},
				{[]string{theme.Tr("点圆点", "Click dot")}, theme.Tr("聚焦此分支，Esc 返回", "Zoom in, Esc to go back")},
				{[]string{k("⌘V", "Ctrl+V")}, theme.Tr("粘贴多行文本自动拆成多条", "Multi-line paste splits into rows")},
			},
		},
		{
			title: theme.Tr("任务、链接、查找与画布", "Tasks, Links, Find & Canvas"),
			items: []scEntry{
				{[]string{k("⌘⌥T", "Ctrl+Alt+T")}, theme.Tr("设为 / 取消任务", "Toggle task")},
				{[]string{k("⌘↵", "Ctrl+Enter")}, theme.Tr("切换任务完成", "Toggle done")},
				{[]string{k("⌘L", "Ctrl+L")}, theme.Tr("编辑节点链接", "Edit link")},
				{[]string{k("⌥↵", "Alt+Enter")}, theme.Tr("打开节点链接", "Open link")},
				{[]string{theme.Tr("空格", "Space"), k("⌘.", "Ctrl+.")}, theme.Tr("折叠 / 展开分支", "Fold / unfold branch")},
				{[]string{k("⌘⌥/", "Ctrl+Alt+/"), k("⌘⇧.", "Ctrl+Shift+.")}, theme.Tr("全部折叠 / 展开", "Fold / unfold all")},
				{[]string{k("⌘F", "Ctrl+F")}, theme.Tr("画布内查找", "Find in canvas")},
				{[]string{k("⌘G / ⌘⇧G", "F3 / Shift+F3")}, theme.Tr("查找下一个 / 上一个", "Next / previous match")},
				{[]string{k("⌘+ / ⌘-", "Ctrl+= / Ctrl+-")}, theme.Tr("放大 / 缩小画布", "Zoom in / out")},
				{[]string{k("⌘0", "Ctrl+0")}, theme.Tr("适配画布", "Fit to view")},
				{[]string{k("⌘⇧0", "Ctrl+Shift+0")}, theme.Tr("还原 100% 缩放", "Reset zoom 100%")},
				{[]string{"Home / End"}, theme.Tr("跳到中心主题 / 末梢节点", "Central / last topic")},
				{[]string{"PageUp / PageDown"}, theme.Tr("纵向翻页平移画布", "Page canvas up / down")},
				{[]string{theme.Tr("拖动空白", "Drag blank")}, theme.Tr("框选节点", "Box select")},
				{[]string{k("⇧/⌘+单击", "Shift/Ctrl+Click")}, theme.Tr("加选 / 减选节点", "Toggle selection")},
				{[]string{theme.Tr("空格+拖动", "Space+Drag")}, theme.Tr("平移画布", "Pan canvas")},
			},
		},
	}

	availH := st.LastCanvasH
	if availH <= 0 {
		availH = 310
	}
	maxPopH := min(float32(380), max(float32(180), availH-theme.Space16))
	glassShell := theme.GlassShellEnabled()
	panelWidth := float32(356)
	if glassShell && st.LastCanvasW > 0 {
		panelWidth = min(panelWidth, max(st.LastCanvasW-2*theme.GlassShellPad, 1))
	}
	panelRight := theme.Space10
	panelPad := theme.Space12
	if glassShell {
		panelRight = theme.GlassShellPad
		panelPad = theme.Space8
	}
	panelAttrs := []style.Attr{style.Position(style.Absolute), style.Right(panelRight), style.Width(panelWidth), style.MaxHeight(maxPopH), style.Padding(panelPad), style.Gap(theme.Space8)}
	if st.effectiveCfg().ShowHints {
		panelAttrs = append(panelAttrs, style.Bottom(theme.Space8), style.Origin(1, 1), bui.PopoverSpringTransitionDir(0, 5))
	} else {
		panelAttrs = append(panelAttrs, style.Top(theme.Space8), style.Origin(1, 0), bui.PopoverSpringTransition()) // opened from the header ? button
	}
	panel := ui.Column().Key("mm-sc-pop-" + id).Style(panelAttrs...)
	bui.FloatingSurface(panel, bui.FloatingPopover)
	panel.Children(func() {
		hdr := ui.Row().Key("mm-sc-hdr-"+id).Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.NoShrink(true))
		hdr.Children(func() {
			ui.Text(theme.Tr("快捷键速查", "Keyboard Shortcuts")).
				Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(pal.Text), style.SingleLine(true))
			hdrRight := ui.Row().Key("mm-sc-hdr-r-"+id).Style(style.Align(style.Center), style.Gap(theme.Space4), style.NoShrink(true))
			hdrRight.Children(func() {
				tutLink := ui.ButtonBase().Key("mm-sc-tut-"+id).
					Style(style.Height(theme.HeightMicro+theme.Space2), style.Padding(0, theme.Space6, 0, theme.Space6), style.Radius(theme.RadiusSM), style.Align(style.Center), style.Gap(theme.Space4), style.Cursor(style.CursorPointer), style.NoShrink(true)).
					Label(theme.Tr("动画教程", "Guide")).KeepFocus()
				tutFG := pal.Accent
				if glassShell {
					bui.GlassControlSurface(tutLink, false, false, false)
				} else {
					tutLink.Style(style.Hover(style.Background(pal.SelectionBG)), style.Pressed(style.Background(pal.SelectionBG)))
				}
				tutLink.Children(func() {
					icons.DrawAnimated(icons.Video, theme.IconMicro, pal.MonoIconColors(tutFG), false)
					ui.Text(theme.Tr("动画教程", "Guide")).
						Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(tutFG), style.SingleLine(true))
				})
				tutLink.OnClick(func() {
					st.OpenTutorial(false)
					bui.InvalidateContext(c)
				})

				closeBtn := st.keepCanvasButtonFocus(bui.IconButton(icons.Close, bui.IconButtonOptions{
					ID:       "mm-sc-close-" + id,
					Label:    theme.Tr("关闭", "Close"),
					Size:     theme.HeightMicro + theme.Space2,
					IconSize: theme.IconMicro,
					Radius:   theme.RadiusSM,
				}))
				closeBtn.OnClick(closeShortcuts)
			})
		})

		scr := bui.Scroll(ensureScrollState(&st.ShortcutsScroll)).Key("mm-sc-scroll-"+id).Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))
		scr.Children(func() {
			listGap := theme.Space10
			if glassShell {
				listGap = theme.GlassGroupGap
			}
			list := ui.Column().Style(style.Width(style.Fill), style.Gap(listGap))
			list.Children(func() {
				for _, g := range groups {
					grp := ui.Column().Style(style.Width(style.Fill), style.Gap(theme.Space4))
					if glassShell {
						bui.GroupCardSurface(grp).Style(style.Padding(theme.Space8), style.Radius(theme.RadiusSM))
					}
					grp.Children(func() {
						ui.Text(g.title).Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(pal.TextSecondary), style.SingleLine(true))
						for _, it := range g.items {
							row := ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(theme.Space8))
							row.Children(func() {
								lblAttrs := []style.Attr{style.FontSize(theme.FontSmall), style.TextColor(pal.Text), style.Shrink(1), style.MinWidth(0)}
								if glassShell {
									lblAttrs = append(lblAttrs, style.Grow(1), style.MinWidth(0), style.FixedLineHeight(theme.LineSmall))
								} else {
									lblAttrs = append(lblAttrs, style.SingleLine(true))
								}
								ui.Text(it.label).Style(lblAttrs...)
								keysRow := ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space2), style.NoShrink(true))
								keysRow.Children(func() {
									for _, kk := range it.keys {
										bui.Keycap(kk)
									}
								})
							})
						}
					})
				}
			})
		})
	})
}

// --- Import Result Card (with one-click Undo Import) ---

func (st *BlockState) renderImportResultCard(id string, cb Callbacks) {
	c := ui.Current()
	rep := st.ImportResult
	if rep == nil {
		return
	}
	pal := theme.Ocean()
	glassShell := theme.GlassShellEnabled()
	inset := theme.Space12
	if glassShell {
		inset = theme.GlassShellPad
	}
	card := ui.Column().Key("mm-imp-res-"+id).Style(style.Position(style.Absolute), style.Top(inset), style.Right(inset), style.Width(232), style.Padding(theme.Space12, theme.Space16), style.Gap(theme.Space4), style.Origin(1, 0), bui.PopoverSpringTransition())
	bui.FloatingSurface(card, bui.FloatingPopover)
	card.OverlayShortcut(0, ui.KeyEscape, func() {
		st.ImportResult = nil
		st.ImportUndoBefore = ""
		st.ImportUndoAfter = ""
		st.restoreFocusAfterPopover(cb)
		bui.InvalidateContext(c)
	})
	card.Children(func() {
		name := filepath.Base(rep.FileName)
		if name == "" || name == "." {
			name = "mindmap"
		}
		ui.Text(theme.Tr("已导入 ", "Imported ")+name).
			Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightTitle)), style.TextColor(pal.Text), style.SingleLine(true), style.Ellipsis("…"), style.Margin(0, 0, theme.Space4, 0))

		renderStatRow := func(label, val string, dropped bool) {
			row := ui.Row().Style(style.Width(style.Fill), style.Height(theme.HeightCompact), style.Align(style.Center), style.Justify(style.SpaceBetween))
			row.Children(func() {
				lblCol := pal.Text
				if dropped {
					lblCol = pal.TextSecondary
				}
				tAttrs := []style.Attr{style.FontSize(theme.FontSmall), style.TextColor(lblCol), style.SingleLine(true)}
				if dropped {
					tAttrs = append(tAttrs, style.Strikethrough(true))
				}
				ui.Text(label).Style(tAttrs...)
				ui.Text(val).Style(style.FontSize(theme.FontSmall), style.TextColor(pal.TextSecondary), style.SingleLine(true))
			})
		}

		renderStatRow(theme.Tr("节点", "Nodes"), fmt.Sprintf("%d", rep.Nodes), false)
		if rep.Tasks > 0 {
			renderStatRow(theme.Tr("任务", "Tasks"), fmt.Sprintf("%d", rep.Tasks), false)
		}
		if rep.Links > 0 {
			renderStatRow(theme.Tr("链接", "Links"), fmt.Sprintf("%d", rep.Links), false)
		}

		droppedFmt := func(n int) string {
			return fmt.Sprintf("%d %s", n, theme.Tr("未导入", "skipped"))
		}
		if rep.Relationships > 0 {
			renderStatRow(theme.Tr("关联线", "Relationships"), droppedFmt(rep.Relationships), true)
		}
		if rep.Summaries > 0 {
			renderStatRow(theme.Tr("概要", "Summaries"), droppedFmt(rep.Summaries), true)
		}
		if rep.Boundaries > 0 {
			renderStatRow(theme.Tr("外框", "Boundaries"), droppedFmt(rep.Boundaries), true)
		}
		if rep.Notes > 0 {
			renderStatRow(theme.Tr("备注", "Notes"), droppedFmt(rep.Notes), true)
		}
		if rep.Callouts > 0 {
			renderStatRow(theme.Tr("标注", "Callouts"), droppedFmt(rep.Callouts), true)
		}
		if rep.Images > 0 {
			renderStatRow(theme.Tr("图片", "Images"), droppedFmt(rep.Images), true)
		}
		if rep.ExtraSheets > 0 {
			renderStatRow(theme.Tr("其余画布", "Extra Sheets"), droppedFmt(rep.ExtraSheets), true)
		}

		btnRow := ui.Row().Key("mm-imp-btns-"+id).Style(style.Width(style.Fill), style.Margin(theme.Space6, 0, 0, 0), style.Gap(theme.Space6))
		btnRow.Children(func() {
			if st.canUndoImport(cb) {
				undoBtn := st.keepCanvasButtonFocus(ui.ButtonBase().Key("mm-imp-undo-"+id).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Height(theme.HeightCompact), style.Radius(theme.RadiusMD), style.BorderWidth(1), style.BorderColor(pal.BtnBorder), style.Background(pal.Paper), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).
					Label(theme.Tr("撤销导入", "Undo Import")))
				if glassShell {
					bui.GlassControlSurface(undoBtn, false, false, false)
				} else {
					undoBtn.Style(style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Hover)))
				}
				undoBtn.Children(func() {
					ui.Text(theme.Tr("撤销导入", "Undo Import")).Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.TextSecondary), style.SingleLine(true))
				})
				undoBtn.OnClick(func() {
					st.opUndoImport(cb)
					st.focusCanvas(cb)
					bui.InvalidateContext(c)
				})
			}

			okBtn := st.keepCanvasButtonFocus(ui.ButtonBase().Key("mm-imp-ok-"+id).Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Height(theme.HeightCompact), style.Radius(theme.RadiusMD), style.BorderWidth(1), style.BorderColor(pal.BtnBorder), style.Background(pal.Paper), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).
				Label(theme.Tr("知道了", "Got it")))
			if glassShell {
				bui.GlassControlSurface(okBtn, false, false, false)
			} else {
				okBtn.Style(style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Hover)))
			}
			okBtn.Children(func() {
				ui.Text(theme.Tr("知道了", "Got it")).Style(style.FontSize(theme.FontSmall), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(pal.Text), style.SingleLine(true))
			})
			okBtn.OnClick(func() {
				st.ImportResult = nil
				st.ImportUndoBefore = ""
				st.ImportUndoAfter = ""
				st.focusCanvas(cb)
				bui.InvalidateContext(c)
			})
		})
	})
}

// --- Bottom Shortcut Hint Bar (Single-Row Horizontal Scroll + Direct Mouse Wheel Scroll) ---

func (st *BlockState) renderHintBar(id string, cb Callbacks) {
	c := ui.Current()
	pal := theme.Ocean()
	glassShell := theme.GlassShellEnabled()
	hintScroll := ensureScrollState(&st.HintScroll)
	bar := ui.Row().Key("mm-hint-bar-"+id).Style(style.Width(style.Fill), style.Height(theme.HeightControl), style.NoShrink(true), style.Align(style.Center), style.Overflow(style.Clip))
	if glassShell {
		bui.GlassCapsuleSurface(bar).Style(style.Width(style.AutoMargin), style.AlignSelf(style.Stretch),
			style.Margin(theme.Space4, theme.GlassShellPad, theme.GlassShellPad, theme.GlassShellPad), style.Padding(0, theme.Space4))
	} else {
		bar.Style(style.Background(pal.HintBand))
	}

	// Convert vertical mouse wheel directly into horizontal scroll over the bottom hint bar
	// whenever the strip overflows horizontally (no line wrapping!), and keep canvas focused on click.
	handleHintScroll := func(ev ui.ScrollEvent) bool {
		if hintScroll.MaxX() <= 0 {
			return true // nothing to scroll here: don't let it scroll the note either
		}
		if math.Abs(float64(ev.DY)) >= math.Abs(float64(ev.DX)) && math.Abs(float64(ev.DY)) >= 0.1 {
			hintScroll.ScrollTo(clampFloat32(hintScroll.X()+ev.DY, 0, hintScroll.MaxX()), hintScroll.Y())
			return true
		}
		return false // sideways swipe: let the strip scroll natively
	}
	bar.OnScroll(handleHintScroll)

	bar.Children(func() {
		strip := ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Height(style.Fill), style.Align(style.Center), style.Padding(0, theme.Space10, 0, theme.Space10), style.Gap(theme.Space10)).Key("mm-hint-scroll-" + id).
			Scrollbars(false).TrackScroll(hintScroll)
		// Only the scrolling hint strip hands focus back to the canvas on click;
		// the pinned Shortcuts button must still receive its own pointer events.
		strip.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 0 && st.View == ViewMap && st.EditingID == 0 && st.LinkNodeID == 0 {
				st.focusCanvas(cb)
			}
		})
		strip.OnScroll(handleHintScroll)
		if glassShell && !theme.GlassUsesOpaqueSurface(c.Preferences()) {
			maskHorizontalScrollEdge(strip, hintScroll, pal.Text)
		}
		strip.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if glassShell || hintScroll.MaxX() <= 1 {
				return
			}
			fadeAlphas := [3]float32{0.92, 0.58, 0.25}
			const bandW float32 = 7
			if hintScroll.X() > 1 {
				for i, a := range fadeAlphas {
					p.Fill(ui.Rect{X: r.X + float32(i)*bandW, Y: r.Y + 1, W: bandW, H: r.H - 1}, pal.HintBand.Alpha(a), 0)
				}
			}
			if hintScroll.X() < hintScroll.MaxX()-1 {
				for i, a := range fadeAlphas {
					x := r.X + r.W - float32(i+1)*bandW
					p.Fill(ui.Rect{X: x, Y: r.Y + 1, W: bandW, H: r.H - 1}, pal.HintBand.Alpha(a), 0)
				}
			}
		})
		strip.Children(func() {
			type hintItem struct {
				keys      []string
				dotKey    bool
				label     string
				highlight bool
				divider   bool
			}
			k := mmShortcutLabel
			var items []hintItem
			switch {
			case st.View == ViewOutline:
				items = []hintItem{
					{keys: []string{k("↵", "Enter")}, label: theme.Tr("新行", "New")},
					{keys: []string{k("⇧↵", "Shift+Enter"), k("⌥↵", "Alt+Enter")}, label: theme.Tr("换行", "Break")},
					{keys: []string{"Tab", k("⇧Tab", "Shift+Tab")}, label: theme.Tr("缩进", "Indent")},
					{keys: []string{k("⌥↑↓", "Alt+↑↓")}, label: theme.Tr("移动", "Move")},
					{keys: []string{k("⌘↵", "Ctrl+Enter")}, label: theme.Tr("待办", "Todo")},
					{keys: []string{k("⌘.", "Ctrl+.")}, label: theme.Tr("折叠", "Fold")},
					{keys: []string{k("⌘D", "Ctrl+D")}, label: theme.Tr("副本", "Dup")},
					{keys: []string{k("⌘L", "Ctrl+L")}, label: theme.Tr("链接", "Link")},
				}
				if st.OutlineZoomID != 0 {
					items = append(items, hintItem{keys: []string{"Esc"}, label: theme.Tr("返回上级", "Zoom out")})
				} else {
					items = append(items, hintItem{dotKey: true, label: theme.Tr("点圆点聚焦", "Click dot to zoom")})
				}
			case st.EditingID != 0:
				items = []hintItem{
					{keys: []string{k("⇧↵", "Shift+Enter")}, label: theme.Tr("换行", "Newline"), highlight: true, divider: true},
					{keys: []string{"Tab"}, label: theme.Tr("子节点", "Child")},
					{keys: []string{k("↵", "Enter")}, label: theme.Tr("完成", "Done")},
				}
			default:
				items = []hintItem{
					{keys: []string{theme.Tr("空格+拖动", "Space+Drag")}, label: theme.Tr("平移画布", "Pan canvas"), highlight: true, divider: true},
				}
				if !cb.ReadOnly {
					items = append(items,
						hintItem{keys: []string{"Tab"}, label: theme.Tr("子节点", "Child")},
						hintItem{keys: []string{k("⌥↑↓←→", "Alt+↑↓←→")}, label: theme.Tr("移动", "Move")},
					)
				}
				items = append(items,
					hintItem{keys: []string{theme.Tr("空格", "Space")}, label: theme.Tr("折叠", "Fold")},
				)
			}
			for i, it := range items {
				itemRow := ui.Row().Style(style.Align(style.Center), style.Gap(theme.Space4), style.NoShrink(true))
				itemRow.Children(func() {
					if it.dotKey {
						dotKeyAttrs := []style.Attr{style.Width(theme.KeycapHeight), style.Height(theme.KeycapHeight), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)}
						if theme.GlassShellEnabled() {
							g := pal.Glass(false)
							bg := g.SegmentTrackBG
							border := g.ControlBorder
							bw := theme.GlassBorderWidth
							if theme.GlassUsesOpaqueSurface(c.Preferences()) {
								bg = bg.Over(pal.Card)
								bg.A = 255
								border = pal.GlassOutlineOn(bg)
								bw = theme.GlassAccessibleBorderWidth
							}
							dotKeyAttrs = append(dotKeyAttrs, style.Radius(theme.RadiusSM), style.Background(bg), style.BorderWidth(bw), style.BorderColor(border))
						} else {
							dotKeyAttrs = append(dotKeyAttrs, style.Radius(theme.RadiusXS), style.Background(pal.Shell))
						}
						dotKey := ui.Row().Style(dotKeyAttrs...)
						dotKey.Children(func() {
							ui.Box().Style(style.Width(theme.Space6), style.Height(theme.Space6), style.Radius(theme.RadiusPill), style.Background(pal.Accent))
						})
					}
					for _, key := range it.keys {
						if it.highlight {
							bui.KeycapWithOptions(key, bui.KeycapOptions{Accent: true})
						} else {
							bui.Keycap(key)
						}
					}
					lblCol := pal.TextSecondary
					lblWeight := theme.WeightRegular
					if it.highlight {
						lblCol = pal.Text
						lblWeight = theme.WeightControl
					}
					ui.Text(it.label).Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(lblWeight)), style.TextColor(lblCol), style.SingleLine(true), style.NoShrink(true))
				})
				if it.divider && i < len(items)-1 {
					ui.Box().Style(style.Width(1), style.Height(theme.Space12), style.Background(pal.Hairline), style.NoShrink(true))
				}
			}
		})

		// Pinned right-side Tutorial & Shortcuts buttons. 教程按钮只在未看过时露出，看过后永久收进快捷键面板。
		unseen := st.lastCfgSet && !st.lastCfg.TutorialSeen
		if unseen || st.TutorialOpen {
			ui.Box().Style(style.Width(1), style.Height(theme.Space12), style.Background(pal.Hairline), style.NoShrink(true))
			tutBtn := ui.ButtonBase().Key("mm-tut-btn-"+id).
				Style(style.Height(theme.HeightCompact), style.Padding(0, theme.Space10, 0, theme.Space10), style.Margin(0, theme.Space4, 0, theme.Space4), style.Radius(theme.RadiusMD), style.Align(style.Center), style.Gap(theme.Space4), style.Cursor(style.CursorPointer), style.NoShrink(true)).Label(theme.Tr("教程", "Guide")).KeepFocus()
			bui.Tooltip(tutBtn, theme.Tr("观看快捷键动画教程", "Watch animated shortcut guide"))
			tutFG := pal.TextSecondary
			tutBG := style.Transparent
			tutBD := style.Transparent
			if st.TutorialOpen {
				tutBG = pal.Accent
				tutFG = pal.Paper
				tutBD = pal.Accent
			} else if unseen {
				tutBG = pal.SelectionBG
				tutFG = pal.Accent
				tutBD = pal.Accent.Alpha(0.35)
			}
			if glassShell {
				bui.GlassControlSurface(tutBtn, false, false, st.TutorialOpen || unseen)
				if st.TutorialOpen {
					tutFG = pal.Accent
				}
			} else {
				tutBtn.Style(style.Background(tutBG), style.BorderWidth(1), style.BorderColor(tutBD))
				if !st.TutorialOpen && !unseen {
					tutBtn.Style(style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Hover)))
				}
			}
			tutBtn.Children(func() {
				icons.DrawAnimated(icons.Video, theme.IconMicro, pal.MonoIconColors(tutFG), st.TutorialOpen || unseen)
				ui.Text(theme.Tr("教程", "Guide")).Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(tutFG), style.SingleLine(true))
			})
			tutBtn.OnClick(func() {
				if st.TutorialOpen {
					st.CloseTutorial(cb)
				} else {
					st.OpenTutorial(unseen)
				}
				bui.InvalidateContext(c)
			})
		}

		ui.Box().Style(style.Width(1), style.Height(theme.Space12), style.Background(pal.Hairline), style.NoShrink(true))
		scAttrs := []style.Attr{style.Height(theme.HeightControl), style.Padding(0, theme.Space8, 0, theme.Space8), style.Align(style.Center), style.Gap(theme.Space4), style.Cursor(style.CursorPointer), style.NoShrink(true)}
		if glassShell {
			scAttrs = append(scAttrs, style.Height(theme.GlassCapsuleBtnSize), style.Radius(theme.RadiusPill))
		}
		scBtn := ui.ButtonBase().Key("mm-sc-btn-" + id).Style(scAttrs...).Label(theme.Tr("快捷键", "Shortcuts")).KeepFocus()
		bui.TooltipShortcut(scBtn, theme.Tr("快捷键速查", "Keyboard shortcuts"), mmShortcutLabel("⌘⇧/", "Ctrl+Shift+/"))
		scFG := pal.TextSecondary
		if glassShell {
			bui.GlassControlSurface(scBtn, false, false, st.ShortcutsOpen)
		}
		if st.ShortcutsOpen {
			if !glassShell {
				scBtn.Style(style.Background(pal.SelectionBG))
			}
			scFG = pal.Accent
		} else if !glassShell {
			scBtn.Style(style.Hover(style.Background(pal.Hover)), style.Pressed(style.Background(pal.Hover)))
		}
		scBtn.Children(func() {
			icons.DrawAnimated(icons.HelpCircle, theme.IconMicro, pal.MonoIconColors(scFG), st.ShortcutsOpen)
			ui.Text(theme.Tr("快捷键", "Keys")).Style(style.FontSize(theme.FontMeta), style.FontWeight(style.Weight(theme.WeightControl)), style.TextColor(scFG), style.SingleLine(true))
		})
		scBtn.OnClick(func() {
			st.ShortcutsOpen = !st.ShortcutsOpen
			if st.ShortcutsOpen {
				st.ExportMenuOpen = false
				st.LinkNodeID = 0
				st.ImportResult = nil
			}
			if st.EditingID != 0 {
				if st.EditHandle.Valid() {
					st.EditHandle.Focus(ui.FocusOptions{PreventScroll: true})
				}
			} else {
				st.focusCanvas(cb)
			}
			bui.InvalidateContext(c)
		})
	})

	bar.DrawOver(func(p *ui.Painter, r ui.Rect) {
		p.Line(r.X, r.Y+0.5, r.X+r.W, r.Y+0.5, 1, pal.Hairline)
	})
}

func clampFloat32(v, lo, hi float32) float32 {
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
