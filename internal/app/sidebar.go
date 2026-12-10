package app

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"block/internal/files"
	"block/internal/icons"
	"block/internal/model"
	"block/internal/plugins"
	"block/internal/plugins/pluginui"
	"block/internal/theme"
	blockui "block/internal/ui"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SidebarUIState holds transient sidebar UI state (expanded directories, multi-selection,
// keyboard cursor, in-app file clipboard, inline rename, drag-and-drop reorder state,
// notebook switcher popup, and tree item context menu + Move submenu).
type SidebarUIState struct {
	ExpandedDirs map[string]bool
	FocusDir     string
	// RevealRoot is the folder most recently expanded by the user; its visible
	// descendants unfold top-down as one sequence.
	RevealRoot string
	// RevealNotePath scrolls the sidebar tree once so the auto-selected note is visible.
	RevealNotePath string

	treeFocusHandle ui.Element

	// Multi-selection & keyboard navigation cursor (all paths normalized with filepath.Clean).
	SelectedPaths   map[string]bool
	SelectionAnchor string
	CursorPath      string
	RevealCursor    bool
	KeyboardNav     bool

	// In-app file clipboard for sidebar Copy / Cut / Paste without disturbing editor text clipboard.
	ClipboardPaths []string
	ClipboardCut   bool

	// Spring-loaded folder auto-expand while hovering a drag payload over a collapsed folder.
	HoverExpandDir   string
	HoverExpandSince time.Time

	RenamingPath    string
	RenamingDir     bool
	RenamingNewItem bool
	RenameBuffer    string
	RenameFocus     bool
	renameSig       *ui.Signal[string]
	renameInput     ui.Element

	DropTargetPath string
	DropAfter      bool
	DropIntoDir    bool
	TopDropOver    bool
	RootDropOver   bool
	TreeDragGate   blockui.DragGate
	FileDragOver   bool

	PendingMiddleOpenPath string
	NBDragTarget          string
	NBDragAfter           bool
	NBDragGate            blockui.DragGate
	HoverNBPath           string
	ConfirmForgetNotebook string
	DraggingRowPath       string

	SwitcherOpen     bool
	SwitcherBounds   ui.Rect
	SortFilterOpen   bool
	SortFilterBounds ui.Rect

	MenuCursor        int
	MoveCursor        int
	ContextOpen       bool
	ContextPath       string
	ContextIsDir      bool
	ContextPaths      []string
	ContextX          float32
	ContextY          float32
	ContextRowBounds  ui.Rect
	ContextIconBounds ui.Rect
	MoveSubmenuOpen   bool
	MoveRowBounds     ui.Rect
	// MoveHoverHold blocks hover from reopening the cascade after a keyboard
	// close until the pointer leaves the "Move to…" row.
	MoveHoverHold bool
	// Move picker: search text, folders opened inside it, and the folders
	// recently moved into (newest first).
	MoveQuery      string
	MoveExpanded   map[string]bool
	RecentMoveDirs []string
	moveSeeded     bool

	IconPickerOpen          bool
	IconPickerNotebook      string
	IconPickerPath          string
	IconPickerIsDir         bool
	IconPickerAnchor        string // "tree", "footer", "switcher", "titlebar"
	IconPickerIconBounds    ui.Rect
	IconPickerRowBounds     ui.Rect
	IconPickerTint          theme.IconTint
	IconPickerActiveCat     string
	IconPickerJumpCat       string
	IconPickerRevealCurrent bool
	IconPickerScroll        *ui.ScrollState

	treeScroll    *ui.ScrollState
	treeRows      []flatTreeRow
	treeRowsKey   sidebarRowCacheKey
	treeRowsValid bool
	pinRowPath    string
	pinRowIdx     int

	nbAvail *notebookAvailability
}

func (s *SidebarUIState) getTreeScroll() *ui.ScrollState {
	if s.treeScroll == nil {
		s.treeScroll = ui.NewScrollState()
	}
	return s.treeScroll
}

func (s *SidebarUIState) getIconPickerScroll() *ui.ScrollState {
	if s.IconPickerScroll == nil {
		s.IconPickerScroll = ui.NewScrollState()
	}
	return s.IconPickerScroll
}

func (s *SidebarUIState) getRenameSig() *ui.Signal[string] {
	if s.renameSig == nil {
		s.renameSig = ui.NewSignal(s.RenameBuffer)
	}
	return s.renameSig
}

func (s *SidebarUIState) notebookAvail() *notebookAvailability {
	if s.nbAvail == nil {
		s.nbAvail = &notebookAvailability{}
	}
	return s.nbAvail
}

// NewSidebarUIState initializes transient sidebar UI state.
func NewSidebarUIState() *SidebarUIState {
	return &SidebarUIState{
		ExpandedDirs:     make(map[string]bool),
		SelectedPaths:    make(map[string]bool),
		MenuCursor:       -1,
		MoveCursor:       -1,
		IconPickerScroll: ui.NewScrollState(),
		treeScroll:       ui.NewScrollState(),
	}
}

// ToggleDir expands or collapses a folder, remembering an expansion as the
// reveal root so its rows cascade in tree order.
func (s *SidebarUIState) ToggleDir(path string) {
	expand := !s.ExpandedDirs[path]
	s.ExpandedDirs[path] = expand
	if expand {
		s.RevealRoot = path
	}
}

// OpenBlankContextMenu opens the tree context menu for blank space (no target entry):
// New Note, New Folder and Reveal for the active notebook.
func (s *SidebarUIState) OpenBlankContextMenu(x, y float32) {
	s.ClearDrag()
	s.SwitcherOpen = false
	s.SortFilterOpen = false
	s.MenuCursor, s.MoveCursor = -1, -1
	s.ContextOpen = true
	s.ContextPath = ""
	s.ContextIsDir = false
	s.ContextPaths = nil
	s.ContextX, s.ContextY = x, y
	s.MoveSubmenuOpen = false
	s.MoveHoverHold = false
}

type sidebarContextKey struct {
	open bool
	path string
	x, y float32
}

func sidebarContextSnapshot(s *SidebarUIState) sidebarContextKey {
	return sidebarContextKey{s.ContextOpen, s.ContextPath, s.ContextX, s.ContextY}
}

// CloseIconPicker closes only the floating custom icon picker, leaving any
// parent popup such as the notebook switcher intact.
func (s *SidebarUIState) CloseIconPicker() bool {
	if !s.IconPickerOpen {
		return false
	}
	s.IconPickerOpen = false
	s.IconPickerNotebook = ""
	s.IconPickerPath = ""
	s.IconPickerAnchor = ""
	s.IconPickerJumpCat = ""
	s.IconPickerRevealCurrent = false
	return true
}

// ClosePopups closes switcher, sort/filter, and tree context menus.
func (s *SidebarUIState) ClosePopups() bool {
	had := s.SwitcherOpen || s.SortFilterOpen || s.ContextOpen || s.IconPickerOpen
	s.SwitcherOpen = false
	s.SortFilterOpen = false
	s.ConfirmForgetNotebook = ""
	s.ContextOpen = false
	s.ContextPaths = nil
	s.MoveSubmenuOpen = false
	s.MoveHoverHold = false
	s.MenuCursor, s.MoveCursor = -1, -1
	s.CloseIconPicker()
	return had
}

// OpenIconPicker opens the floating custom file/folder icon picker anchored to
// the sidebar row and its leading icon button.
func (s *SidebarUIState) OpenIconPicker(path string, isDir bool, iconRect, rowRect ui.Rect, curTint theme.IconTint) {
	s.ClearDrag()
	s.ClosePopups()
	s.IconPickerOpen = true
	s.IconPickerNotebook = ""
	s.IconPickerPath = path
	s.IconPickerIsDir = isDir
	s.IconPickerAnchor = "tree"
	s.IconPickerIconBounds = iconRect
	s.IconPickerRowBounds = rowRect
	s.IconPickerTint = theme.NormalizeIconTint(string(curTint))
	s.IconPickerActiveCat = ""
	s.IconPickerJumpCat = ""
	s.IconPickerRevealCurrent = true
	s.getIconPickerScroll().ScrollTo(0, 0)
}

// OpenNotebookIconPicker opens the floating custom icon picker for notebookRoot itself.
// When anchor is "switcher", the notebook switcher menu stays open beside the picker.
func (s *SidebarUIState) OpenNotebookIconPicker(notebookRoot string, iconRect, rowRect ui.Rect, anchor string, curTint theme.IconTint) {
	if notebookRoot == "" {
		return
	}
	s.ClearDrag()
	if anchor == "switcher" {
		s.SortFilterOpen = false
		s.ConfirmForgetNotebook = ""
		s.ContextOpen = false
		s.MoveSubmenuOpen = false
		s.MoveHoverHold = false
		s.CloseIconPicker()
	} else {
		s.ClosePopups()
	}
	s.IconPickerOpen = true
	s.IconPickerNotebook = notebookRoot
	s.IconPickerPath = notebookRoot
	s.IconPickerIsDir = true
	s.IconPickerAnchor = anchor
	s.IconPickerIconBounds = iconRect
	s.IconPickerRowBounds = rowRect
	s.IconPickerTint = theme.NormalizeIconTint(string(curTint))
	s.IconPickerActiveCat = ""
	s.IconPickerJumpCat = ""
	s.IconPickerRevealCurrent = true
	s.getIconPickerScroll().ScrollTo(0, 0)
}

// HasActiveOverlay reports whether a sidebar popup or inline rename is active.
func (s *SidebarUIState) HasActiveOverlay() bool {
	return s != nil && (s.SwitcherOpen || s.SortFilterOpen || s.ContextOpen || s.IconPickerOpen || s.RenamingPath != "")
}

// StartRename enters inline rename mode for path.
func (s *SidebarUIState) StartRename(path string, isDir bool) {
	s.ClosePopups()
	s.RenamingPath = path
	s.RenamingDir = isDir
	s.RenamingNewItem = false
	s.RenameBuffer = noteDisplayTitle(path, isDir)
	s.getRenameSig().Set(s.RenameBuffer)
	s.RenameFocus = true
}

// CancelRename exits inline rename mode without modifying disk.
func (s *SidebarUIState) CancelRename() {
	s.RenamingPath = ""
	s.RenamingNewItem = false
	s.RenameBuffer = ""
	if s.renameSig != nil {
		s.renameSig.Set("")
	}
	s.RenameFocus = false
	s.renameInput = ui.Element{}
}

// ClearDrag resets drag-and-drop tracking.
func (s *SidebarUIState) ClearDrag() {
	s.DropTargetPath = ""
	s.DropAfter = false
	s.DropIntoDir = false
	s.TopDropOver = false
	s.RootDropOver = false
	s.HoverExpandDir = ""
	s.HoverExpandSince = time.Time{}
}

type treeDragItem struct {
	Path      string
	IsDir     bool
	Paths     []string
	FilePaths []string
}

func (d treeDragItem) allPaths() []string {
	if len(d.Paths) > 0 {
		return d.Paths
	}
	if d.Path == "" {
		return nil
	}
	return []string{d.Path}
}

func (d treeDragItem) sameKindSiblingsParent(entries []model.FileEntry) (parentDir string, isDir bool, ok bool) {
	paths := d.allPaths()
	if len(paths) == 0 {
		return "", false, false
	}
	if len(paths) == 1 {
		return filepath.Dir(filepath.Clean(paths[0])), d.IsDir, true
	}
	firstParent := filepath.Dir(filepath.Clean(paths[0]))
	var kindSet bool
	var wantDir bool
	for _, p := range paths {
		cp := filepath.Clean(p)
		if filepath.Dir(cp) != firstParent {
			return "", false, false
		}
		e := findFileEntryByPath(entries, cp)
		if e == nil {
			return "", false, false
		}
		if !kindSet {
			wantDir = e.IsDir
			kindSet = true
		} else if e.IsDir != wantDir {
			return "", false, false
		}
	}
	return firstParent, wantDir, kindSet
}

type nbDragItem struct {
	Path  string
	Index int
}

func isSameOrDescendant(path, ancestor string) bool {
	cp := filepath.Clean(path)
	ca := filepath.Clean(ancestor)
	return cp == ca || strings.HasPrefix(cp, ca+string(filepath.Separator))
}

// SidebarProps supplies current workspace state and callbacks to RenderSidebar.
type SidebarProps struct {
	// DeferPopups, when set, queues the menu overlays so they are built after
	// the editor and stack above its floating toolbars.
	DeferPopups      func(fn func())
	State            *SidebarUIState
	Width            *float32
	MaxWidth         float32
	OnWidthChanged   func(w float32)
	FloatingCard     bool
	Glass            bool
	RenderGlassTop   func()
	RenderGlassBrand func()

	ActiveNotebook string
	Notebooks      []string
	Entries        []model.FileEntry
	ActiveNote     string

	SettingsOpen bool
	SearchOpen   bool

	SortMode        model.TreeSortMode
	HideNonMarkdown bool
	HideAssets      bool
	ShowHiddenFiles bool

	ShortcutSearch    string
	ShortcutNewFolder string
	ShortcutNewNote   string

	OnOpenSearch            func()
	OnSetSortMode           func(mode model.TreeSortMode)
	OnToggleShowNonMD       func()
	OnToggleShowHiddenFiles func()
	OnToggleShowAssets      func()
	OnNewFolder             func()
	OnNewFolderIn           func(dir string)
	OnNewNote               func()
	OnNewNoteIn             func(dir string)
	OnOpenNote              func(path string, inNewTab bool)
	OnOpenNotesInNewTabs    func(paths []string)
	OnRenameItem            func(oldPath, newName string) error
	OnMoveItem              func(srcPath, dstDir string)
	OnMoveItems             func(srcPaths []string, dstDir string)
	OnCopyItems             func(srcPaths []string, dstDir string)
	OnDuplicateItems        func(srcPaths []string)
	OnReorderSibling        func(parentDir, srcPath, targetPath string, after bool)
	OnReorderSiblings       func(parentDir string, srcPaths []string, targetPath string, after bool)
	OnReorderNotebooks      func(fromIdx, toIdx int)
	OnTrashItem             func(path string)
	OnTrashItems            func(paths []string)
	OnUndoTrash             func() bool
	OnRevealItem            func(path string)
	OnNotify                func(msg string)
	OnSwitchNotebook        func(root string)
	OnForgetNotebook        func(root string)
	OnChooseNotebook        func()
	OnDropFiles             func(paths []string)
	RequestRedraw           func()
	OnOpenSettings          func()
	FileBadges              map[string][]plugins.ResolvedFileBadge
	FileIcons               map[string]plugins.ResolvedFileIcon
	NotebookIcons           map[string]plugins.ResolvedFileIcon
	FileIconPack            *plugins.ResolvedFileIconPack
	OnSetFileIcon           func(pluginID, notebookRoot, relPath, iconID, tint string)
	PluginContextMenu       []plugins.ResolvedMenuItem
	OnPluginContextMenu     func(item plugins.ResolvedMenuItem, targetPath string, isDir bool)
	RenderPluginSections    func()
}

type flatTreeRow struct {
	Entry       *model.FileEntry
	Depth       int
	ChildIdx    int
	Expanded    bool
	RevealOrder int
}

func countVisibleDescendants(entries []model.FileEntry, expanded map[string]bool) int {
	n := 0
	for i := range entries {
		e := &entries[i]
		n++
		if e.IsDir && expanded[e.Path] && len(e.Children) > 0 {
			n += countVisibleDescendants(e.Children, expanded)
		}
	}
	return n
}

func sidebarMoveItems(p SidebarProps, srcPaths []string, dstDir string) {
	paths := pruneDescendantPaths(srcPaths)
	if len(paths) == 0 || dstDir == "" {
		return
	}
	if p.OnMoveItems != nil {
		p.OnMoveItems(paths, dstDir)
		return
	}
	if p.OnMoveItem != nil {
		for _, src := range paths {
			p.OnMoveItem(src, dstDir)
		}
	}
}

func sidebarTrashItems(p SidebarProps, paths []string) {
	roots := pruneDescendantPaths(paths)
	if len(roots) == 0 {
		return
	}
	if p.OnTrashItems != nil {
		p.OnTrashItems(roots)
		return
	}
	if p.OnTrashItem != nil {
		for _, path := range roots {
			p.OnTrashItem(path)
		}
	}
}

func sidebarCopyItems(p SidebarProps, srcPaths []string, dstDir string) {
	paths := pruneDescendantPaths(srcPaths)
	if len(paths) == 0 || dstDir == "" || p.OnCopyItems == nil {
		return
	}
	p.OnCopyItems(paths, dstDir)
}

func sidebarDuplicateItems(p SidebarProps, srcPaths []string) {
	paths := pruneDescendantPaths(srcPaths)
	if len(paths) == 0 || p.OnDuplicateItems == nil {
		return
	}
	p.OnDuplicateItems(paths)
}

func sidebarReorderSiblings(p SidebarProps, parentDir string, srcPaths []string, targetPath string, after bool) {
	if len(srcPaths) == 0 || parentDir == "" || targetPath == "" {
		return
	}
	if p.OnReorderSiblings != nil {
		p.OnReorderSiblings(parentDir, srcPaths, targetPath, after)
		return
	}
	if p.OnReorderSibling != nil && len(srcPaths) == 1 {
		p.OnReorderSibling(parentDir, srcPaths[0], targetPath, after)
	}
}

func sidebarOpenNotesInNewTabs(p SidebarProps, paths []string) {
	if len(paths) == 0 {
		return
	}
	if p.OnOpenNotesInNewTabs != nil {
		p.OnOpenNotesInNewTabs(paths)
		return
	}
	if p.OnOpenNote != nil {
		for _, path := range paths {
			p.OnOpenNote(path, true)
		}
	}
}

func renderTreeEntries(p SidebarProps, allRows []flatTreeRow, entries []model.FileEntry, depth int, rowGap float32, treeFocus ui.Element, suppressHover bool, anyDragOver *bool, rowClicked *bool) {
	for idx := range entries {
		e := &entries[idx]
		exp := e.IsDir && p.State.ExpandedDirs[e.Path]
		row := flatTreeRow{
			Entry:    e,
			Depth:    depth,
			ChildIdx: idx,
			Expanded: exp,
		}
		if !e.IsDir || len(e.Children) == 0 {
			if renderTreeRow(p, allRows, row, treeFocus, suppressHover, rowClicked) {
				*anyDragOver = true
			}
			continue
		}

		node := ui.Column().Key("tree-node:" + e.Path).Style(style.Width(style.Fill))
		progress, settled := blockui.TreeDrawerProgress(node, "drawerOpen", exp)
		node.Children(func() {
			if renderTreeRow(p, allRows, row, treeFocus, suppressHover, rowClicked) {
				*anyDragOver = true
			}
			if !exp && (settled || progress <= 0.001) {
				return
			}
			animating := !(exp && settled && progress >= 0.999)
			var drawerH, op, slideY float32
			if animating {
				visCount := countVisibleDescendants(e.Children, p.State.ExpandedDirs)
				if visCount <= 0 {
					return
				}
				drawerH = float32(visCount) * theme.TreeRowPitch * progress
				op = progress
				if !exp {
					op = progress * progress
				}
				slideY = (1 - progress) * -6
			}

			drawer := ui.Box().Key("tree-drawer:" + e.Path).Style(style.Width(style.Fill))
			if animating {
				drawer.Style(style.Height(drawerH), style.Overflow(style.Clip))
			}
			drawer.Children(func() {
				inner := ui.Column().Style(style.Width(style.Fill), style.Padding(rowGap, 0, 0, 0), style.Gap(rowGap))
				if animating {
					inner.Style(style.Opacity(op), style.Y(slideY))
				}
				inner.Children(func() {
					renderTreeEntries(p, allRows, e.Children, depth+1, rowGap, treeFocus, suppressHover || !exp, anyDragOver, rowClicked)
				})
			})
		})
	}
}

func flattenEntries(entries []model.FileEntry, depth int, expanded map[string]bool, out *[]flatTreeRow) {
	for idx := range entries {
		e := &entries[idx]
		exp := e.IsDir && expanded[e.Path]
		*out = append(*out, flatTreeRow{
			Entry:       e,
			Depth:       depth,
			ChildIdx:    idx,
			Expanded:    exp,
			RevealOrder: idx,
		})
		if exp && len(e.Children) > 0 {
			flattenEntries(e.Children, depth+1, expanded, out)
		}
	}
}

// assignRevealOrder numbers the rows under root by their flat position so an
// expansion unfolds top-down as one sequence, nested open folders included.
// Rows elsewhere fall back to their index among siblings.
func assignRevealOrder(rows []flatTreeRow, root string) {
	rootIdx, rootDepth := -1, 0
	for i := range rows {
		r := &rows[i]
		r.RevealOrder = r.ChildIdx
		if root != "" && rootIdx < 0 && r.Entry.Path == root {
			rootIdx, rootDepth = i, r.Depth
			continue
		}
		if rootIdx >= 0 {
			if r.Depth <= rootDepth {
				rootIdx = -2 // left the subtree; stop matching
				continue
			}
			r.RevealOrder = i - rootIdx - 1
		}
	}
}

func findSameKindSiblings(entries []model.FileEntry, targetPath string) []model.FileEntry {
	cleanTarget := filepath.Clean(targetPath)
	parent := filepath.Dir(cleanTarget)
	var search func(items []model.FileEntry, curDir string) []model.FileEntry
	search = func(items []model.FileEntry, curDir string) []model.FileEntry {
		if curDir == parent {
			var targetIsDir bool
			found := false
			for i := range items {
				if items[i].Path == cleanTarget || filepath.Clean(items[i].Path) == cleanTarget {
					targetIsDir = items[i].IsDir
					found = true
					break
				}
			}
			if !found {
				return nil
			}
			var sibs []model.FileEntry
			for i := range items {
				if items[i].IsDir == targetIsDir {
					sibs = append(sibs, items[i])
				}
			}
			return sibs
		}
		for i := range items {
			it := &items[i]
			if !it.IsDir {
				continue
			}
			if !isSameOrDescendant(parent, it.Path) {
				continue
			}
			if got := search(it.Children, filepath.Clean(it.Path)); got != nil {
				return got
			}
		}
		return nil
	}
	return search(entries, filepath.Clean(parentRootOfEntries(entries, parent)))
}

func parentRootOfEntries(entries []model.FileEntry, fallback string) string {
	if len(entries) == 0 {
		return fallback
	}
	return filepath.Dir(filepath.Clean(entries[0].Path))
}

// splitSidebarFileLabel splits an unrecognized non-.md file name into its clean
// stem and a short uppercase extension badge (up to 6 chars) for the sidebar row.
// Canonical ".md" notes, folders, extensionless files, and very long suffixes
// stay badge-free.
func splitSidebarFileLabel(entry model.FileEntry) (title, extBadge string) {
	if entry.IsDir {
		return entry.Name, ""
	}
	raw := entry.RawName
	if raw == "" {
		raw = filepath.Base(entry.Path)
	}
	if files.HasHiddenExtension(raw) {
		return entry.Name, ""
	}
	ext := filepath.Ext(raw)
	tag := strings.TrimPrefix(ext, ".")
	stem := strings.TrimSuffix(raw, ext)
	if stem == "" || tag == "" || len(tag) > 6 {
		return entry.Name, ""
	}
	return stem, strings.ToUpper(tag)
}

// RenderSidebar renders the Ocean Paper notebook sidebar (scrollable file tree with
// inline rename, sibling reorder and a blank-area New Note / New Folder context menu,
// footer notebook switcher + settings,
// right-edge resize handle, and anchored switcher/context/cascading-move popups).
func RenderSidebar(p SidebarProps) {
	if !p.State.ContextOpen || !p.State.MoveSubmenuOpen {
		p.State.moveSeeded = false
	}
	pal := theme.Ocean()
	chrome := pal.ShellChrome()
	glassActive := theme.WindowGlassActive(p.Glass)
	w := SidebarDefaultW
	if p.Width != nil && *p.Width > 0 {
		w = ClampSidebarWidth(*p.Width)
	}

	glassShell := theme.GlassShellEnabled()
	rootAttrs := []style.Attr{style.Height(style.Fill), style.NoShrink(true)}
	if !p.FloatingCard && p.Width != nil {
		wSig := blockui.ResizeWidthSignal("sidebar-resize", w)
		rootAttrs = append(rootAttrs, style.Dynamic(func() style.Attr { return style.Width(wSig.Get()) }))
	} else {
		rootAttrs = append(rootAttrs, style.Width(w))
	}
	root := ui.Row().Key("sidebar").Style(rootAttrs...)
	if p.FloatingCard && !glassShell {
		root.Style(style.Background(pal.Sidebar))
	}
	root.Children(func() {
		col := ui.Column().Key("sidebar-body").Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill))
		if glassShell && !p.FloatingCard {
			blockui.GlassSlabSurface(col, glassActive)
		}
		allowFileDrop := p.OnDropFiles != nil
		fileDragOverSig := ui.NewSignal(allowFileDrop && p.State.FileDragOver)
		if allowFileDrop {
			col.OnFileDragOver(func(over bool) {
				if p.State.FileDragOver != over {
					p.State.FileDragOver = over
					fileDragOverSig.Set(over)
				}
			})
			col.OnFileDrop(func(dropped []string) {
				p.State.FileDragOver = false
				fileDragOverSig.Set(false)
				if len(dropped) > 0 {
					p.OnDropFiles(dropped)
				}
				blockui.Invalidate()
			})
		} else {
			p.State.FileDragOver = false
		}
		col.Children(func() {
			if glassShell && !p.FloatingCard {
				if p.RenderGlassBrand != nil {
					p.RenderGlassBrand()
				}
				if p.RenderGlassTop != nil {
					p.RenderGlassTop()
				}
			}
			// 0. Top action bar: Search field + Sort/Filter + New Folder + New Page.
			renderSidebarHeaderBar(p)

			// 1. Top drop strip: dropping here moves an entry before the first root sibling
			// (or moves nested item(s) back to the notebook root).
			rows := p.State.syncFlatRows(p.Entries)
			p.State.SyncSelectionWithRows(rows)

			topDrop := ui.Box().Key("tree-top-drop").Style(style.Width(style.Fill), style.Height(4), style.NoShrink(true))
			canDropFirst := func(item treeDragItem) bool {
				if p.State.RenamingPath != "" || len(rows) == 0 || p.ActiveNotebook == "" {
					return false
				}
				cleanNB := filepath.Clean(p.ActiveNotebook)
				first := rows[0].Entry
				parentDir, isDir, ok := item.sameKindSiblingsParent(p.Entries)
				if !ok || parentDir != cleanNB || isDir != first.IsDir {
					return false
				}
				cleanFirst := filepath.Clean(first.Path)
				for _, sp := range item.allPaths() {
					if filepath.Clean(sp) == cleanFirst {
						return false
					}
				}
				return true
			}
			canDropToRoot := func(item treeDragItem) bool {
				if p.State.RenamingPath != "" || p.ActiveNotebook == "" {
					return false
				}
				return canMovePathsToDir(item.allPaths(), p.ActiveNotebook)
			}
			topDrop.OnDragOver(func(dragged treeDragItem, over bool) {
				next := over && (canDropFirst(dragged) || canDropToRoot(dragged))
				if p.State.TopDropOver != next {
					p.State.TopDropOver = next
					topDrop.Repaint()
				}
			})
			topDrop.DrawOver(func(pt *ui.Painter, rect ui.Rect) {
				if p.State.TopDropOver {
					pt.Fill(ui.Rect{X: rect.X, Y: rect.Y + rect.H - 2, W: rect.W, H: 2}, pal.Accent, 1)
				}
			})
			topDrop.OnDrop(func(dropped treeDragItem, _ ui.Point) {
				p.State.ClearDrag()
				if canDropFirst(dropped) {
					sidebarReorderSiblings(p, p.ActiveNotebook, dropped.allPaths(), rows[0].Entry.Path, false)
				} else if canDropToRoot(dropped) {
					sidebarMoveItems(p, dropped.allPaths(), p.ActiveNotebook)
				}
				blockui.Invalidate()
			})

			// 2. Scrollable file tree.
			treeContainer := ui.Box().Style(style.Grow(1), style.MinHeight(120), style.Width(style.Fill))
			if glassShell {
				treeContainer.Style(style.MinHeight(0))
			}
			treeContainer.Children(func() {
				treeFocus := ui.Column().Key("file-tree-focus").Style(style.Width(style.Fill), style.Height(style.Fill)).Focusable().FocusRing(false).Ref(&p.State.treeFocusHandle)
				if !treeFocus.FocusWithin() && p.State.KeyboardNav {
					p.State.KeyboardNav = false
				}
				rowClicked := false
				var scrollH float32
				treeFocus.Children(func() {
					treePadX := theme.TreeOuterPadX
					if glassShell {
						treePadX = theme.GlassShellPad
					}
					treeState := p.State.getTreeScroll()
					treeScroll := blockui.Scroll(treeState).Key("file-tree-root").Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(0, treePadX, theme.Space8, treePadX))
					scrollBounds := treeScroll.Bounds()
					scrollH = scrollBounds.H
					blockui.ScrollEdgeFade(treeScroll, treeState, scrollBounds.H)
					treeScroll.Children(func() {
						if p.ActiveNotebook == "" {
							choices := ui.Column().Style(style.Width(style.Fill), style.Padding(theme.Space8, 0, 0, 0))
							choices.Children(func() {
								btn := blockui.GhostRow("sidebar-choose-folder", theme.Tr("选择文件夹…", "Choose Folder…"), icons.FolderOpen)
								if p.OnChooseNotebook != nil {
									btn.OnClick(func() { p.OnChooseNotebook() })
								}
							})
							return
						}
						if len(rows) == 0 {
							choices := ui.Column().Style(style.Width(style.Fill), style.Padding(theme.Space8, 0, 0, 0))
							choices.Children(func() {
								btn := blockui.GhostRow("sidebar-empty-new-note", theme.Tr("新建笔记", "New Note"), icons.NotePlus)
								if p.OnNewNote != nil {
									btn.OnClick(func() { p.OnNewNote() })
								}
							})
							return
						}

						anyDragOver := false
						suppressHover := blockui.IsScrollingForHover(treeScroll)
						rowGap := theme.TreeRowPitch - theme.HeightControl
						canVirtTree := len(rows) > 100
						filesCol := ui.Column().Style(style.Width(style.Fill), style.Gap(rowGap))
						if glassShell {
							filesCol.Style(style.Padding(theme.Space4, 0, theme.Space4, 0))
						}
						filesCol.Children(func() {
							if canVirtTree {
								type treeWin struct{ first, last int }
								ui.DynamicOn(func() treeWin {
									vpH := scrollBounds.H
									if vpH <= 0 {
										vpH = treeScroll.Bounds().H
									}
									if vpH <= 0 {
										vpH = 900
									}
									scrollY := max(treeState.Y(), 0)
									firstIdx := max(int((scrollY-320)/theme.TreeRowPitch), 0)
									lastIdx := min(int((scrollY+vpH+320)/theme.TreeRowPitch)+1, len(rows))
									if firstIdx >= lastIdx {
										firstIdx = max(lastIdx-1, 0)
									}
									return treeWin{first: firstIdx, last: lastIdx}
								}, func(w treeWin) {
									renderVirtualizedTreeRows(p, rows, w.first, w.last, rowGap, treeFocus, blockui.IsScrollingForHover(treeScroll), &anyDragOver, &rowClicked)
								})
							} else {
								renderTreeEntries(p, rows, p.Entries, 0, rowGap, treeFocus, suppressHover, &anyDragOver, &rowClicked)
							}
						})

						// Blank area below rows: drag nested item(s) here to move back to notebook root;
						// plain left-click clears multi-selection while keeping tree focus.
						contentH := float32(len(rows))*theme.TreeRowPitch + theme.Space16
						rootDropMinH := max(scrollBounds.H-contentH, theme.Space24)
						rootDropOverSig := ui.NewSignal(p.State.RootDropOver)
						rootDrop := ui.Box().Key("tree-root-drop").Style(
							style.Width(style.Fill), style.MinHeight(rootDropMinH), style.Radius(theme.RadiusSM),
							style.Align(style.Center), style.Justify(style.Center),
							style.Dynamic(func() style.Attr {
								if rootDropOverSig.Get() {
									return style.Of(
										style.Background(pal.SelectionBG.Alpha(0.28)),
										style.BorderWidth(1),
										style.BorderColor(pal.Accent.Alpha(0.55)),
										style.Padding(theme.Space8),
									)
								}
								return style.Of(
									style.Background(style.Transparent),
									style.BorderWidth(0),
									style.BorderColor(style.Transparent),
									style.Padding(0),
								)
							}),
						)
						rootDrop.OnDragOver(func(dragged treeDragItem, over bool) {
							next := over && canDropToRoot(dragged)
							if p.State.RootDropOver != next {
								p.State.RootDropOver = next
								if next {
									p.State.DropTargetPath = p.ActiveNotebook
									p.State.DropIntoDir = true
									p.State.DropAfter = false
								} else if p.State.DropTargetPath == p.ActiveNotebook {
									p.State.ClearDrag()
								}
								rootDropOverSig.Set(next)
								treeFocus.Repaint()
							}
						})
						if p.State.RootDropOver {
							anyDragOver = true
						}
						rootDrop.Children(func() {
							ui.Show(rootDropOverSig.Get, func() {
								ui.Text(theme.Tr("移至根目录", "Move to Root")).
									Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
										theme.WeightControl)), style.TextColor(pal.SelectionFG), style.SingleLine(true))
							})
						})
						rootDrop.OnDrop(func(dropped treeDragItem, _ ui.Point) {
							p.State.ClearDrag()
							rootDropOverSig.Set(false)
							if canDropToRoot(dropped) {
								treeFocus.Focus()
								sidebarMoveItems(p, dropped.allPaths(), p.ActiveNotebook)
							}
							blockui.Invalidate()
						})
						rootDrop.OnClick(func() {
							mods := ui.Current().Modifiers()
							if (mods & (ui.Shift | ui.Cmd)) == 0 {
								treeFocus.Focus()
								p.State.KeyboardNav = false
								p.State.ClearSelection()
								p.State.ClosePopups()
								blockui.Invalidate()
							}
						})
						rootDrop.OnPointer(func(ev ui.PointerEvent) {
							if ev.Kind == ui.PointerPress && ev.Button == 1 && p.ActiveNotebook != "" {
								treeFocus.Focus()
								p.State.KeyboardNav = false
								b := rootDrop.Bounds()
								p.State.OpenBlankContextMenu(b.X+ev.X, b.Y+ev.Y)
								blockui.Invalidate()
							}
						})

						if p.State.RevealNotePath != "" && p.State.findFlatRowIndex(rows, p.State.RevealNotePath) < 0 {
							p.State.RevealNotePath = ""
						}
						if p.State.RevealCursor && p.State.findFlatRowIndex(rows, p.State.CursorPath) < 0 {
							p.State.RevealCursor = false
						}
						p.State.PendingMiddleOpenPath = ""
					})
				})

				if p.State.RenamingPath == "" && !p.State.HasActiveOverlay() {
					handleTreeKeyAction(p, rows, treeFocus, scrollH)
				}

				// Right-click on blank tree space when tree is empty.
				treeFocus.OnPointer(func(ev ui.PointerEvent) {
					if ev.Kind == ui.PointerPress && ev.Button == 1 && p.ActiveNotebook != "" && !p.State.ContextOpen {
						treeFocus.Focus()
						p.State.KeyboardNav = false
						b := treeFocus.Bounds()
						p.State.OpenBlankContextMenu(b.X+ev.X, b.Y+ev.Y)
						blockui.Invalidate()
					}
				})
			})

			// 2.2. Compact contextual multi-selection action bar (only visible when 2+ items are selected).
			if p.State.HasMultiSelection() {
				renderSidebarSelectionBar(p, rows, pal, glassShell)
			}

			// 2.5. Plugin sidebar sections (contributes.sidebar_sections).
			if p.RenderPluginSections != nil {
				p.RenderPluginSections()
			}

			// 3. Footer: Notebook Switcher + Settings Button.
			footerH := float32(48)
			footerPadL, footerPadR, footerGap := float32(12), float32(8), float32(4)
			if glassShell {
				footerH = theme.GlassFooterCtrlH + theme.Space8
				footerPadL, footerPadR, footerGap = theme.GlassShellPad, theme.GlassShellPad, theme.Space6
			}
			footer := ui.Row().Style(style.Width(style.Fill), style.Height(footerH), style.NoShrink(true), style.Padding(0, footerPadR, theme.Space8, footerPadL), style.Gap(footerGap), style.Align(style.Center))
			if p.FloatingCard && !glassShell {
				footer.Style(style.Background(pal.Sidebar))
				if !glassActive {
					footer.Style(style.BorderWidth(1, 0, 0, 0), style.BorderColor(pal.Hairline))
				}
			}
			footer.Children(func() {
				nbTitle := theme.Tr("选择笔记本", "Select Notebook")
				if p.ActiveNotebook != "" {
					nbTitle = noteDisplayTitle(p.ActiveNotebook, true)
				}
				nbIcon, hasNBIcon := sidebarNotebookIcon(p, p.ActiveNotebook)
				nbPickerEnabled := p.ActiveNotebook != "" && p.FileIconPack != nil && p.FileIconPack.Picker && p.OnSetFileIcon != nil
				nbPickerTarget := nbPickerEnabled && p.State.IconPickerOpen && p.State.IconPickerAnchor == "footer" &&
					filepath.Clean(p.State.IconPickerPath) == filepath.Clean(p.ActiveNotebook)

				// Open state is highlight only: no border, so opening never shifts the content.
				swPadL := float32(8)
				swGap := float32(8)
				if nbPickerEnabled {
					swPadL = 6
					swGap = 6
				}
				swH := float32(32)
				swRad := theme.RadiusSM
				swPadR := float32(8)
				if glassShell {
					swH = theme.GlassFooterCtrlH
					swRad = theme.RadiusPill
					swPadR = theme.Space12
				}
				sw := ui.ButtonBase().Key("notebook-switcher").Style(style.Grow(1), style.MinWidth(0), style.Height(swH), style.Padding(0, swPadR, 0, swPadL), style.Gap(swGap), style.Align(style.Center), style.Radius(swRad), style.Cursor(style.CursorPointer)).
					Label(nbTitle)
				if glassShell {
					g := pal.Glass(false)
					blockui.GlassBareControlSurface(sw, false, false, p.State.SwitcherOpen, false)
					sw.Style(style.Hover(style.Background(g.CapsuleHoverBG)), style.Pressed(style.Background(g.CapsuleActiveBG)))
				} else {
					swBG := style.Transparent
					if p.State.SwitcherOpen {
						swBG = pal.Selected
					}
					blockui.AnimateSurfaceColors(sw, swBG, style.Transparent, false)
					sw.Style(style.Hover(style.Background(chrome.Hover)), style.Pressed(style.Background(chrome.Hover)))
				}
				blockui.TactileCard(sw, false, false, p.State.SwitcherOpen, false)
				var nbIconRect ui.Rect
				drawFooterNBIcon := func(lineHot, accentHot bool) {
					if hasNBIcon {
						lineCol := pal.Text
						if !lineHot {
							lineCol = pal.TextSecondary
						}
						ic := pal.TintedDuoIconColors(theme.NormalizeIconTint(nbIcon.Tint), lineCol, false)
						pluginui.DrawFileIconAnimated(nbIcon.Ref, nbIcon.Spec, theme.IconRow, ic, p.State.SwitcherOpen || accentHot)
						return
					}
					blockui.MonogramBadge(nbTitle)
				}
				sw.Children(func() {
					if p.ActiveNotebook != "" {
						if nbPickerEnabled {
							iconBtn := ui.ButtonBase().Key("notebook-switcher-icon").
								Style(style.Width(theme.IconButtonBox), style.Height(theme.IconButtonBox), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer)).FocusRing(false).
								Label(theme.Tr("更换图标", "Change Icon"))
							tileBG := style.Transparent
							tileBD := style.Transparent
							if nbPickerTarget {
								tileBG, tileBD = pal.IconTileActive()
							}
							blockui.AnimateSurfaceColors(iconBtn, tileBG, tileBD, false)
							iconBtn.Style(style.Hover(style.Background(pal.SidebarIconTileHover())), style.Pressed(style.Background(pal.SidebarIconTileHover())))
							blockui.TactileButton(iconBtn, nbPickerTarget, false, false)
							if !nbPickerTarget {
								blockui.RichTooltip(iconBtn, blockui.TooltipSpec{
									Placement: blockui.TooltipAbove,
									Rows:      []blockui.TooltipRow{{Trigger: theme.Tr("更换图标", "Change Icon")}},
								})
							}
							iconBtn.Children(func() {
								drawFooterNBIcon(true, nbPickerTarget)
							})
							nbIconRect = iconBtn.Bounds()
							iconBtn.OnClick(func() {
								if nbPickerTarget {
									p.State.ClosePopups()
								} else {
									curTint := theme.IconTintNone
									if hasNBIcon {
										curTint = theme.NormalizeIconTint(nbIcon.Tint)
									}
									p.State.OpenNotebookIconPicker(p.ActiveNotebook, iconBtn.Bounds(), sw.Bounds(), "footer", curTint)
								}
								blockui.Invalidate()
							})
						} else {
							drawFooterNBIcon(true, false)
						}
					} else {
						ic := pal.DuoIconColors(pal.Text)
						icons.DrawAnimated(icons.FolderOpen, theme.IconRow, ic, p.State.SwitcherOpen)
					}
					ui.Text(nbTitle).Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.FontWeight(style.Weight(theme.WeightRegular)), style.TextColor(pal.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
					if p.ActiveNotebook != "" && p.State.notebookAvail().Missing(p.ActiveNotebook) {
						status := ui.Box().Style(style.Width(6), style.Height(6), style.NoShrink(true), style.Radius(theme.RadiusPill), style.Background(pal.Warning))
						tip := theme.Tr("当前文件夹已不可用", "Current folder is unavailable")
						if glassShell {
							blockui.Tooltip(status, tip)
						} else {
							status.Tooltip(tip)
						}
					}
					chevWrap := ui.Box().Style(style.Width(theme.IconInline), style.Height(theme.IconInline), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center))
					if p.State.SwitcherOpen {
						chevWrap.Style(style.Rotate(180))
					}
					chevWrap.Children(func() {
						icons.DrawAnimated(icons.ChevronUp, theme.IconInline, pal.DuoIconColors(pal.TextSecondary), p.State.SwitcherOpen)
					})
				})
				sw.Draw(func(_ *ui.Painter, r ui.Rect) {
					if r.W > 0 {
						p.State.SwitcherBounds = r
						if nbPickerTarget {
							p.State.IconPickerRowBounds = r
						}
					}
				})
				if nbPickerTarget && nbIconRect.W > 0 {
					p.State.IconPickerIconBounds = nbIconRect
				}
				sw.OnClick(func() {
					if b := sw.Bounds(); b.W > 0 {
						p.State.SwitcherBounds = b
					}
					next := !p.State.SwitcherOpen
					p.State.ClosePopups()
					p.State.SwitcherOpen = next
					if next {
						p.State.notebookAvail().Check(p.Notebooks, p.RequestRedraw)
					}
					blockui.Invalidate()
				})

				if glassShell {
					g := pal.Glass(false)
					sortBtn := ui.ButtonBase().Key("sidebar-sort-filter").Style(style.Width(theme.GlassFooterCtrlH), style.Height(theme.GlassFooterCtrlH), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Label(theme.Tr("排序与筛选", "Sort & Filter"))
					blockui.GlassBareControlSurface(sortBtn, false, false, p.State.SortFilterOpen, true)
					sortBtn.Style(style.Hover(style.Background(g.CapsuleHoverBG)), style.Pressed(style.Background(g.CapsuleActiveBG)))
					blockui.TactileButton(sortBtn, false, false, false)
					blockui.RichTooltip(sortBtn, blockui.TooltipSpec{
						Placement: blockui.TooltipAbove,
						Rows: []blockui.TooltipRow{{
							Trigger: theme.Tr("排序与筛选", "Sort & Filter"),
						}},
					})
					sortBtn.Children(func() {
						icons.DrawAnimated(icons.SortFilter, theme.IconChrome, pal.DuoIconColors(pal.Text), p.State.SortFilterOpen)
					})
					sortBtn.Draw(func(_ *ui.Painter, r ui.Rect) {
						if r.W > 0 {
							p.State.SortFilterBounds = r
						}
					})
					sortBtn.OnClick(func() {
						if b := sortBtn.Bounds(); b.W > 0 {
							p.State.SortFilterBounds = b
						}
						next := !p.State.SortFilterOpen
						p.State.ClosePopups()
						p.State.SortFilterOpen = next
						blockui.Invalidate()
					})

					setBtn := ui.ButtonBase().Key("settings-button").Style(style.Width(theme.GlassFooterCtrlH), style.Height(theme.GlassFooterCtrlH), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Label(theme.Tr("设置", "Settings"))
					blockui.GlassBareControlSurface(setBtn, false, false, p.SettingsOpen, true)
					setBtn.Style(style.Hover(style.Background(g.CapsuleHoverBG)), style.Pressed(style.Background(g.CapsuleActiveBG)))
					blockui.TactileButton(setBtn, false, false, false)
					blockui.RichTooltip(setBtn, blockui.TooltipSpec{
						Placement: blockui.TooltipAbove,
						Rows: []blockui.TooltipRow{{
							Trigger:  theme.Tr("设置", "Settings"),
							Shortcut: blockui.FormatShortcutDisplay("cmd-,"),
						}},
					})
					setBtn.Children(func() {
						icons.DrawAnimated(icons.Sliders, theme.IconChrome, pal.DuoIconColors(pal.Text), p.SettingsOpen)
					})
					if p.OnOpenSettings != nil {
						setBtn.OnClick(func() { p.OnOpenSettings() })
					}
				} else {
					setBtn := blockui.IconButton(icons.Sliders, blockui.IconButtonOptions{
						ID:          "settings-button",
						Size:        28,
						IconSize:    16,
						Radius:      theme.RadiusSM,
						Tooltip:     theme.Tr("设置", "Settings"),
						Shortcut:    blockui.FormatShortcutDisplay("cmd-,"),
						Active:      p.SettingsOpen,
						ChromeHover: !p.FloatingCard,
					})
					if p.OnOpenSettings != nil {
						setBtn.OnClick(func() { p.OnOpenSettings() })
					}
				}
			})
			ui.Show(fileDragOverSig.Get, func() {
				renderSidebarFileDropOverlay(p, pal, glassShell)
			})
		})

		// Right-edge resize splitter (omitted inside rounded floating edge card).
		if !p.FloatingCard && p.Width != nil {
			blockui.SeamlessResizeHandle("sidebar-resize", p.Width, SidebarMinW, p.MaxWidth, theme.SidebarDefaultWidth, func(nextW float32) {
				if p.OnWidthChanged != nil {
					p.OnWidthChanged(nextW)
				}
			})
		}
	})

	if p.DeferPopups != nil {
		p.DeferPopups(func() { renderSidebarPopups(p) })
		return
	}
	renderSidebarPopups(p)
}

func renderSidebarFileDropOverlay(p SidebarProps, pal theme.Palette, glassShell bool) {
	drop := pal.SidebarDrop()
	outerRad := float32(0)
	switch {
	case glassShell && !p.FloatingCard:
		outerRad = theme.RadiusSlab
	case glassShell && p.FloatingCard:
		outerRad = theme.ModalRadius
	case p.FloatingCard:
		outerRad = theme.RadiusLG
	}
	renderCue := func() {
		ui.Box().Style(style.Width(theme.SettingsRowHeight), style.Height(theme.SettingsRowHeight), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusLG), style.Background(drop.BadgeBG), style.BorderWidth(1), style.BorderColor(drop.BadgeBorder)).Children(func() {
			icons.Draw(icons.FolderPlus, theme.FolderTileGlyph, pal.LitDuoIconColors(pal.Accent))
		})
		ui.Text(theme.Tr("松开以添加并切换文件夹", "Drop to add & switch folder")).
			Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.FontWeight(style.Weight(
				theme.WeightControl)), style.TextColor(drop.Text), style.TextAlign(style.Center))
	}
	overlay := ui.Column().Key("sidebar-file-drop-overlay").
		Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Background(drop.ScrimBG), blockui.ScrimFadeTransition()).PassThrough(true)
	if outerRad > 0 {
		overlay.Style(
			style.Radius(outerRad),
			style.BorderWidth(theme.ImageSelectBorderWidth), style.BorderColor(drop.Border),
			style.Align(style.Center), style.Justify(style.Center),
			style.Padding(theme.Space16), style.Gap(theme.Space10),
		).Children(renderCue)
		return
	}
	overlay.Style(style.Padding(theme.Space8)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(theme.RadiusMD), style.Background(drop.SurfaceBG), style.BorderWidth(theme.ImageSelectBorderWidth), style.BorderColor(drop.Border), style.Align(style.Center), style.Justify(style.Center), style.Padding(theme.Space12), style.Gap(theme.Space10)).Children(renderCue)
	})
}

func renderSidebarHeaderBar(p SidebarProps) {
	pal := theme.Ocean()
	chrome := pal.ShellChrome()
	glassShell := theme.GlassShellEnabled()
	scSearch := blockui.FormatShortcutDisplay(nonEmptyOr(p.ShortcutSearch, "cmd-k"))

	if glassShell {
		if !p.FloatingCard {
			return
		}
		ui.Row().Key("sidebar-header-bar").Style(style.Width(style.Fill), style.NoShrink(true), style.Padding(theme.GlassShellPad, theme.GlassShellPad, theme.Space4, theme.GlassShellPad), style.Gap(theme.Space4), style.Align(style.Center)).Children(func() {
			ui.Spacer()
			searchBtn := blockui.IconButton(icons.FindSearch, blockui.IconButtonOptions{
				ID:       "search-button",
				Size:     theme.GlassCapsuleBtnSize,
				IconSize: theme.IconChrome,
				Radius:   theme.RadiusPill,
				Tooltip:  theme.Tr("搜索", "Search"),
				Shortcut: scSearch,
				Active:   p.SearchOpen,
			})
			if p.OnOpenSearch != nil {
				searchBtn.OnClick(func() { p.OnOpenSearch() })
			}

			newBtn := blockui.IconButton(icons.Plus, blockui.IconButtonOptions{
				ID:       "new-note",
				Size:     theme.GlassCapsuleBtnSize,
				IconSize: theme.IconChrome,
				Radius:   theme.RadiusPill,
				Tooltip:  theme.Tr("新建页面", "New Page"),
				Shortcut: blockui.FormatShortcutDisplay(nonEmptyOr(p.ShortcutNewNote, "cmd-n")),
				Disabled: p.ActiveNotebook == "",
			})
			if p.ActiveNotebook != "" && p.OnNewNote != nil {
				newBtn.OnClick(func() {
					p.State.ClosePopups()
					p.OnNewNote()
				})
			}
		})
		return
	}

	hdrPadT, hdrPadL, hdrPadR, hdrGap := theme.Space4, float32(12), float32(8), float32(2)
	ui.Row().Key("sidebar-header-bar").Style(style.Width(style.Fill), style.NoShrink(true), style.Padding(hdrPadT, hdrPadR, theme.Space6, hdrPadL), style.Gap(hdrGap), style.Align(style.Center)).Children(func() {
		searchLabel := theme.Tr("搜索", "Search")
		searchRad := theme.RadiusSM
		searchPadX := theme.Space8
		searchBtn := ui.ButtonBase().Key("search-button").Style(style.Grow(1), style.MinWidth(0), style.Height(theme.HeightControl), style.Padding(0, searchPadX, 0, searchPadX), style.Gap(theme.Space8), style.Align(style.Center), style.Radius(searchRad), style.Cursor(style.CursorPointer)).
			Label(searchLabel)
		hoverBG := chrome.Hover
		if p.FloatingCard {
			hoverBG = pal.Hover
		}
		mutedFG := pal.Text.Alpha(0.55)
		sBG := style.Transparent
		sBD := style.Transparent
		sFG := mutedFG
		sIcon := pal.DuoIconColors(mutedFG)
		if p.SearchOpen {
			sBG = pal.Selected
			sBD = pal.SelectedBorder
			sFG = pal.Text
			sIcon = pal.LitDuoIconColors(pal.Text)
		}
		blockui.AnimateSurfaceColors(searchBtn, sBG, sBD, true)
		searchBtn.Style(style.Hover(style.Background(hoverBG)), style.Pressed(style.Background(hoverBG)))
		blockui.TactileCard(searchBtn, false, false, p.SearchOpen, false)
		blockui.RichTooltip(searchBtn, blockui.TooltipSpec{
			Placement: blockui.TooltipBelow,
			Rows: []blockui.TooltipRow{{
				Trigger:  searchLabel,
				Shortcut: scSearch,
			}},
		})
		searchBtn.Children(func() {
			icons.DrawAnimated(icons.FindSearch, theme.IconChrome, sIcon, p.SearchOpen)
			ui.Text(searchLabel).Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(sFG), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
		})
		if p.OnOpenSearch != nil {
			searchBtn.OnClick(func() { p.OnOpenSearch() })
		}

		sortBtn := blockui.IconButton(icons.SortFilter, blockui.IconButtonOptions{
			ID:          "sidebar-sort-filter",
			Size:        28,
			IconSize:    16,
			Radius:      theme.RadiusSM,
			Tooltip:     theme.Tr("排序与筛选", "Sort & Filter"),
			Active:      p.State.SortFilterOpen,
			ActiveStyle: blockui.ActiveAccent,
			ChromeHover: !p.FloatingCard,
			RestColor:   mutedFG,
		})
		sortBtn.Draw(func(_ *ui.Painter, r ui.Rect) {
			if r.W > 0 {
				p.State.SortFilterBounds = r
			}
		})
		sortBtn.OnClick(func() {
			if b := sortBtn.Bounds(); b.W > 0 {
				p.State.SortFilterBounds = b
			}
			next := !p.State.SortFilterOpen
			p.State.ClosePopups()
			p.State.SortFilterOpen = next
			blockui.Invalidate()
		})

		folderBtn := blockui.IconButton(icons.FolderPlus, blockui.IconButtonOptions{
			ID:          "new-folder",
			Size:        28,
			IconSize:    16,
			Radius:      theme.RadiusSM,
			Tooltip:     theme.Tr("新建文件夹", "New Folder"),
			Shortcut:    blockui.FormatShortcutDisplay(nonEmptyOr(p.ShortcutNewFolder, "cmd-shift-n")),
			Disabled:    p.ActiveNotebook == "",
			ChromeHover: !p.FloatingCard,
			RestColor:   mutedFG,
		})
		if p.ActiveNotebook != "" && p.OnNewFolder != nil {
			folderBtn.OnClick(func() { p.OnNewFolder() })
		}

		noteBtn := blockui.IconButton(icons.NotePlus, blockui.IconButtonOptions{
			ID:          "new-note",
			Size:        28,
			IconSize:    16,
			Radius:      theme.RadiusSM,
			Tooltip:     theme.Tr("新建页面", "New Page"),
			Shortcut:    blockui.FormatShortcutDisplay(nonEmptyOr(p.ShortcutNewNote, "cmd-n")),
			Disabled:    p.ActiveNotebook == "",
			ChromeHover: !p.FloatingCard,
			RestColor:   mutedFG,
		})
		if p.ActiveNotebook != "" && p.OnNewNote != nil {
			noteBtn.OnClick(func() { p.OnNewNote() })
		}
	})
}

func handleTreeKeyAction(p SidebarProps, rows []flatTreeRow, treeFocus ui.Element, scrollH float32) {
	claimEsc := p.State.HasSelection() || p.State.HasCutClipboard()
	pageStep := 10
	if scrollH > theme.TreeRowPitch*2 {
		pageStep = max(int(scrollH/theme.TreeRowPitch)-1, 1)
	}
	blockui.OnTreeShortcut(treeFocus, claimEsc, func(act blockui.TreeKeyAction) {
		switch act {
		case blockui.TreeKeyUp:
			p.State.KeyboardNav = true
			p.State.StepCursor(rows, -1, false, p.ActiveNote)
		case blockui.TreeKeyDown:
			p.State.KeyboardNav = true
			p.State.StepCursor(rows, 1, false, p.ActiveNote)
		case blockui.TreeKeyShiftUp:
			p.State.KeyboardNav = true
			p.State.StepCursor(rows, -1, true, p.ActiveNote)
		case blockui.TreeKeyShiftDown:
			p.State.KeyboardNav = true
			p.State.StepCursor(rows, 1, true, p.ActiveNote)
		case blockui.TreeKeyHome:
			p.State.KeyboardNav = true
			p.State.JumpCursor(rows, 0, false, p.ActiveNote)
		case blockui.TreeKeyEnd:
			p.State.KeyboardNav = true
			p.State.JumpCursor(rows, len(rows)-1, false, p.ActiveNote)
		case blockui.TreeKeyShiftHome:
			p.State.KeyboardNav = true
			p.State.JumpCursor(rows, 0, true, p.ActiveNote)
		case blockui.TreeKeyShiftEnd:
			p.State.KeyboardNav = true
			p.State.JumpCursor(rows, len(rows)-1, true, p.ActiveNote)
		case blockui.TreeKeyPageUp:
			p.State.KeyboardNav = true
			p.State.StepCursor(rows, -pageStep, false, p.ActiveNote)
		case blockui.TreeKeyPageDown:
			p.State.KeyboardNav = true
			p.State.StepCursor(rows, pageStep, false, p.ActiveNote)
		case blockui.TreeKeyShiftPageUp:
			p.State.KeyboardNav = true
			p.State.StepCursor(rows, -pageStep, true, p.ActiveNote)
		case blockui.TreeKeyShiftPageDown:
			p.State.KeyboardNav = true
			p.State.StepCursor(rows, pageStep, true, p.ActiveNote)
		case blockui.TreeKeyRight:
			p.State.KeyboardNav = true
			if idx := p.State.cursorRowIndex(rows, p.ActiveNote); idx >= 0 {
				r := rows[idx]
				if r.Entry.IsDir {
					if !r.Expanded {
						p.State.ToggleDir(r.Entry.Path)
						p.State.SelectSingle(r.Entry.Path, true)
					} else if idx+1 < len(rows) && rows[idx+1].Depth > r.Depth {
						p.State.JumpCursor(rows, idx+1, false, p.ActiveNote)
					}
				}
			}
		case blockui.TreeKeyLeft:
			p.State.KeyboardNav = true
			if idx := p.State.cursorRowIndex(rows, p.ActiveNote); idx >= 0 {
				r := rows[idx]
				if r.Entry.IsDir && r.Expanded {
					p.State.ToggleDir(r.Entry.Path)
					p.State.SelectSingle(r.Entry.Path, true)
				} else if r.Depth > 0 {
					for i := idx - 1; i >= 0; i-- {
						if rows[i].Depth < r.Depth {
							p.State.JumpCursor(rows, i, false, p.ActiveNote)
							break
						}
					}
				}
			}
		case blockui.TreeKeyAltRight:
			p.State.KeyboardNav = true
			if idx := p.State.cursorRowIndex(rows, p.ActiveNote); idx >= 0 {
				r := rows[idx]
				if r.Entry.IsDir {
					p.State.SetSubtreeExpanded(p.Entries, r.Entry.Path, true)
				} else if r.Depth > 0 {
					p.State.SetSubtreeExpanded(p.Entries, filepath.Dir(r.Entry.Path), true)
				}
			}
		case blockui.TreeKeyAltLeft:
			p.State.KeyboardNav = true
			if idx := p.State.cursorRowIndex(rows, p.ActiveNote); idx >= 0 {
				r := rows[idx]
				if r.Entry.IsDir {
					p.State.SetSubtreeExpanded(p.Entries, r.Entry.Path, false)
				} else if r.Depth > 0 {
					parentDir := filepath.Dir(r.Entry.Path)
					p.State.SetSubtreeExpanded(p.Entries, parentDir, false)
					p.State.SelectSingle(parentDir, true)
				}
			}
		case blockui.TreeKeySelectAll:
			p.State.SelectAllVisible(rows)
		case blockui.TreeKeyEscape:
			if p.State.HasSelection() {
				p.State.ClearSelection()
			} else if p.State.HasCutClipboard() {
				p.State.ClearClipboard()
			}
		case blockui.TreeKeyRename:
			if p.State.HasMultiSelection() {
				return
			}
			if idx := p.State.cursorRowIndex(rows, p.ActiveNote); idx >= 0 {
				p.State.StartRename(rows[idx].Entry.Path, rows[idx].Entry.IsDir)
			} else if p.State.FocusDir != "" {
				p.State.StartRename(p.State.FocusDir, true)
			} else if p.ActiveNote != "" {
				p.State.StartRename(p.ActiveNote, false)
			}
		case blockui.TreeKeyOpen:
			p.State.KeyboardNav = true
			if p.State.HasMultiSelection() {
				return
			}
			if idx := p.State.cursorRowIndex(rows, p.ActiveNote); idx >= 0 {
				r := rows[idx]
				if r.Entry.IsDir {
					p.State.ToggleDir(r.Entry.Path)
					p.State.SelectSingle(r.Entry.Path, true)
				} else if p.OnOpenNote != nil {
					p.State.SelectSingle(r.Entry.Path, false)
					p.OnOpenNote(r.Entry.Path, false)
				}
			}
		case blockui.TreeKeyOpenNewTab:
			targets := p.State.EffectiveTargets(rows, p.ActiveNote)
			var filePaths []string
			for _, tp := range targets {
				if e := findFileEntryByPath(p.Entries, tp); e != nil && !e.IsDir {
					filePaths = append(filePaths, e.Path)
				}
			}
			if len(filePaths) > 0 {
				sidebarOpenNotesInNewTabs(p, filePaths)
			}
		case blockui.TreeKeyCopy:
			targets := p.State.EffectiveRootTargets(rows, p.ActiveNote)
			if len(targets) > 0 {
				p.State.SetClipboard(targets, false)
				if p.OnNotify != nil {
					if len(targets) == 1 {
						p.OnNotify(theme.Tr("已拷贝：", "Copied: ") + filepath.Base(targets[0]))
					} else {
						p.OnNotify(fmt.Sprintf(theme.Tr("已拷贝 %d 项", "Copied %d items"), len(targets)))
					}
				}
			}
		case blockui.TreeKeyCut:
			targets := p.State.EffectiveRootTargets(rows, p.ActiveNote)
			if len(targets) > 0 {
				p.State.SetClipboard(targets, true)
			}
		case blockui.TreeKeyPaste:
			if !p.State.HasClipboard() || p.ActiveNotebook == "" {
				return
			}
			dst := p.State.PasteTargetDir(rows, p.ActiveNotebook, p.ActiveNote)
			if dst == "" {
				return
			}
			clip := append([]string(nil), p.State.ClipboardPaths...)
			if p.State.ClipboardCut {
				p.State.ClearClipboard()
				sidebarMoveItems(p, clip, dst)
			} else {
				sidebarCopyItems(p, clip, dst)
			}
		case blockui.TreeKeyDuplicate:
			targets := p.State.EffectiveRootTargets(rows, p.ActiveNote)
			if len(targets) > 0 {
				sidebarDuplicateItems(p, targets)
			}
		case blockui.TreeKeyTrash:
			targets := p.State.EffectiveRootTargets(rows, p.ActiveNote)
			if len(targets) > 0 {
				sidebarTrashItems(p, targets)
			}
		case blockui.TreeKeyUndoTrash:
			if p.OnUndoTrash != nil {
				p.OnUndoTrash()
			}
		}
		blockui.Invalidate()
	})
}

func renderSidebarSelectionBar(p SidebarProps, rows []flatTreeRow, pal theme.Palette, glassShell bool) {
	count := p.State.SelectedCount()
	if count < 2 {
		return
	}
	padX := theme.TreeOuterPadX
	if glassShell {
		padX = theme.GlassShellPad
	}
	barWrap := ui.Box().Key("sidebar-selection-bar-wrap").Style(style.Width(style.Fill), style.NoShrink(true), style.Padding(theme.Space4, padX, theme.Space2, padX))
	barWrap.Children(func() {
		bar := ui.Row().Key("sidebar-selection-bar").Style(style.Width(style.Fill), style.Height(theme.HeightControl), style.Padding(0, theme.Space4, 0, theme.Space10), style.Gap(theme.Space2), style.Align(style.Center))
		if glassShell {
			bar.Style(style.Radius(theme.RadiusListG), style.Background(pal.Glass(false).ControlBG), style.BorderWidth(theme.GlassBorderWidth), style.BorderColor(pal.Glass(false).ControlBorder))
		} else {
			bar.Style(style.Radius(theme.RadiusSM), style.Background(pal.Selected), style.BorderWidth(1), style.BorderColor(pal.SelectedBorder))
		}
		bar.Children(func() {
			label := fmt.Sprintf(theme.Tr("已选 %d 项", "%d selected"), count)
			ui.Text(label).Style(style.FontSize(theme.FontSmall), style.FixedLineHeight(theme.LineSmall), style.FontWeight(style.Weight(
				theme.WeightControl)), style.TextColor(pal.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))

			dupBtn := blockui.IconButton(icons.Duplicate, blockui.IconButtonOptions{
				ID:          "sidebar-sel-duplicate",
				Size:        theme.IconButtonBox,
				IconSize:    theme.IconAction,
				Radius:      theme.RadiusSM,
				Tooltip:     theme.Tr("创建副本", "Duplicate"),
				Shortcut:    blockui.FormatShortcutDisplay("cmd-d"),
				ChromeHover: !p.FloatingCard,
			})
			dupBtn.OnClick(func() {
				sidebarDuplicateItems(p, p.State.SelectedRootPaths(rows))
			})

			trashSC := "delete"
			if theme.IsMacOS() {
				trashSC = "cmd-backspace"
			}
			trashBtn := blockui.IconButton(icons.Trash, blockui.IconButtonOptions{
				ID:          "sidebar-sel-trash",
				Size:        theme.IconButtonBox,
				IconSize:    theme.IconAction,
				Radius:      theme.RadiusSM,
				Tooltip:     theme.Tr("移到废纸篓", "Move to Trash"),
				Shortcut:    blockui.FormatShortcutDisplay(trashSC),
				Danger:      true,
				ChromeHover: !p.FloatingCard,
			})
			trashBtn.OnClick(func() {
				sidebarTrashItems(p, p.State.SelectedRootPaths(rows))
			})

			clearBtn := blockui.IconButton(icons.Close, blockui.IconButtonOptions{
				ID:          "sidebar-sel-clear",
				Size:        theme.IconButtonBox,
				IconSize:    theme.IconAction,
				Radius:      theme.RadiusSM,
				Tooltip:     theme.Tr("取消选择", "Clear Selection"),
				Shortcut:    "Esc",
				ChromeHover: !p.FloatingCard,
			})
			clearBtn.OnClick(func() {
				p.State.ClearSelection()
				blockui.Invalidate()
			})
		})
	})
}

func renderTreeRow(p SidebarProps, rows []flatTreeRow, r flatTreeRow, treeFocus ui.Element, suppressHover bool, rowClicked *bool) bool {
	c := ui.Current()
	pal := theme.Ocean()
	entry := *r.Entry
	indent := theme.TreeRowPadLeft + float32(r.Depth)*theme.TreeIndentStep
	rowKey := "tree-row:" + entry.Path
	glassShell := theme.GlassShellEnabled()

	if p.State.RenamingPath == entry.Path {
		finish := func() {
			name := strings.TrimSpace(p.State.RenameBuffer)
			if (name != "" || p.State.RenamingNewItem) && p.OnRenameItem != nil {
				if err := p.OnRenameItem(entry.Path, name); err != nil {
					p.State.RenameFocus = true
					blockui.Invalidate()
					return
				}
			}
			p.State.CancelRename()
			treeFocus.Focus()
			blockui.Invalidate()
		}
		// Mirror the normal row's padding, gap, chevron and icon box so the
		// label does not jump sideways when entering or leaving rename.
		renamePickerOn := p.FileIconPack != nil && p.FileIconPack.Picker && p.OnSetFileIcon != nil && sidebarRelPath(p.ActiveNotebook, entry.Path) != ""
		renamePad, renameGap := indent, theme.Space6
		if renamePickerOn {
			renameGap = theme.Space4
			if !entry.IsDir {
				renamePad = max(indent-3, theme.Space4)
			}
		}
		if !entry.IsDir && r.Depth > 0 {
			renamePad = indent - theme.TreeIndentStep + theme.IconRow + renameGap
		}
		box := ui.Row().Key("tree-rename:"+entry.Path).Style(style.Width(style.Fill), style.Height(theme.HeightControl), style.Padding(0, theme.Space8, 0, renamePad), style.Gap(renameGap), style.Align(style.Center))
		if glassShell {
			blockui.GlassControlSurface(box, false, false, false).Style(style.Radius(theme.RadiusListG), style.BorderWidth(0.5), style.BorderColor(pal.Accent))
		} else {
			box.Style(style.Radius(theme.RadiusSM), style.Background(pal.Paper), style.BorderWidth(1), style.BorderColor(pal.Accent))
		}
		box.Children(func() {
			if entry.IsDir {
				chev := ui.Box().Style(style.Width(theme.IconRow), style.Height(theme.IconRow), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center))
				if r.Expanded {
					chev.Style(style.Rotate(90))
				}
				chev.Children(func() {
					icons.DrawAnimated(icons.TbChevronRight, theme.IconInline, pal.DuoIconColors(pal.TextSecondary), true)
				})
			}
			drawIcon := func() {
				rel := sidebarRelPath(p.ActiveNotebook, entry.Path)
				if customIcon, ok := p.FileIcons[rel]; ok {
					pluginui.DrawFileIconAnimated(customIcon.Ref, customIcon.Spec, theme.IconRow,
						pal.TintedDuoIconColors(theme.NormalizeIconTint(customIcon.Tint), pal.Accent, false), true)
				} else {
					glyph := icons.FileIconOrDefault(filepath.Base(entry.Path))
					if entry.IsDir {
						glyph = icons.FolderIcon(filepath.Base(entry.Path), r.Expanded)
					}
					icons.DrawAnimated(glyph, theme.IconRow, pal.DuoIconColors(pal.Accent), true)
				}
			}
			if renamePickerOn {
				ui.Box().Style(style.Width(theme.IconButtonBox), style.Height(theme.IconButtonBox), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(drawIcon)
			} else {
				drawIcon()
			}
			renameSig := p.State.getRenameSig()
			if renameSig.Peek() != p.State.RenameBuffer {
				blockui.PostSignalSet(ui.Current(), renameSig, p.State.RenameBuffer)
			}
			inp := ui.TextInput(renameSig)
			inp.Key("tree-rename-input").Style(style.Grow(1), style.MinWidth(0), style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.TextColor(pal.Text), style.BorderWidth(0), style.Background(style.Transparent), style.Padding(0))
			inp.Ref(&p.State.renameInput)
			inp.OnChange(func() {
				p.State.RenameBuffer = renameSig.Peek()
			})
			if p.State.RenameFocus {
				inp.AutoFocus()
				inp.SetTextSelection(0, len(p.State.RenameBuffer))
				inp.ScrollIntoView(ui.ScrollIntoViewOptions{})
				p.State.RenameFocus = false
			}
			blockui.InputEditMenu(inp.Element)
			inp.OnSubmit(func() {
				finish()
			})
			inp.OnShortcut(0, ui.KeyEscape, func() {
				p.State.CancelRename()
				treeFocus.Focus()
				blockui.Invalidate()
			})
		})
		box.OnPressOutside(func() {
			if p.State.RenamingPath == entry.Path && !p.State.RenameFocus {
				if p.State.RenamingNewItem {
					p.State.CancelRename()
					blockui.Invalidate()
				} else {
					finish()
				}
			}
		})
		return false
	}

	treeHasFocus := treeFocus.FocusWithin()
	cleanEntry := filepath.Clean(entry.Path)
	isActiveNote := !entry.IsDir && entry.Path == p.ActiveNote
	focusedDir := entry.IsDir && p.State.FocusDir != "" && (p.State.FocusDir == entry.Path || filepath.Clean(p.State.FocusDir) == cleanEntry)
	activeFolder := focusedDir && p.ActiveNote == ""
	inSelection := p.State.IsSelected(cleanEntry)
	multiSelectActive := p.State.HasMultiSelection()
	isCursor := treeHasFocus && p.State.CursorPath != "" && filepath.Clean(p.State.CursorPath) == cleanEntry
	if !isCursor && treeFocus.FocusVisible() && p.State.CursorPath == "" {
		isCursor = isActiveNote || activeFolder
	}
	showCursor := isCursor && (p.State.KeyboardNav || treeFocus.FocusVisible())
	isCut := p.State.IsCutPath(cleanEntry)
	highlighted := isActiveNote || activeFolder
	accessSelected := inSelection || (!multiSelectActive && highlighted)
	menuTarget := p.State.ContextOpen && (p.State.ContextPath == entry.Path || (len(p.State.ContextPaths) > 1 && inSelection))
	iconPickerTarget := p.State.IconPickerOpen && (p.State.IconPickerAnchor == "" || p.State.IconPickerAnchor == "tree") && p.State.IconPickerPath == entry.Path

	relPath := sidebarRelPath(p.ActiveNotebook, entry.Path)
	customIcon, hasCustomIcon := p.FileIcons[relPath]
	pickerEnabled := p.FileIconPack != nil && p.FileIconPack.Picker && p.OnSetFileIcon != nil && relPath != ""

	rowLeftPad := indent
	rowGap := theme.Space6
	if pickerEnabled {
		rowGap = theme.Space4
		if !entry.IsDir {
			rowLeftPad = max(indent-3, theme.Space4)
		}
	}
	// A file inside a folder starts its icon where the folder's icon starts:
	// the folder's own indent plus its chevron and the gap after it.
	if !entry.IsDir && r.Depth > 0 {
		rowLeftPad = indent - theme.TreeIndentStep + theme.IconRow + rowGap
	}

	btn := ui.ButtonBase().Key(rowKey).Style(style.Width(style.Fill), style.Height(theme.HeightControl), style.Padding(0, 8, 0, rowLeftPad), style.Gap(rowGap), style.Align(style.Center), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer)).
		FocusRing(false).Role(ui.RoleTreeItem).AccessSelected(accessSelected).Label(entry.Name)
	if isCut {
		btn.Style(style.Opacity(theme.DisabledOpacity))
	}
	if !entry.IsDir && p.State.RevealNotePath != "" && filepath.Clean(p.State.RevealNotePath) == cleanEntry {
		blockui.RevealActiveItem(btn)
		p.State.RevealNotePath = ""
	}
	if p.State.RevealCursor && p.State.CursorPath != "" && filepath.Clean(p.State.CursorPath) == cleanEntry {
		btn.ScrollIntoView(ui.ScrollIntoViewOptions{})
		p.State.RevealCursor = false
	}

	// Build drag payload: dragging any row inside a multi-selection drags the
	// entire normalized selection; otherwise drags just this single row.
	dragPayload := treeDragItem{Path: entry.Path, IsDir: entry.IsDir}
	if !entry.IsDir {
		dragPayload.FilePaths = []string{entry.Path}
	}
	if multiSelectActive && inSelection {
		roots := p.State.SelectedRootPaths(rows)
		if len(roots) > 1 {
			dragPayload.Paths = roots
			var fps []string
			for _, rp := range p.State.VisibleSelectedPaths(rows) {
				if e := findFileEntryByPath(p.Entries, rp); e != nil && !e.IsDir {
					fps = append(fps, e.Path)
				}
			}
			dragPayload.FilePaths = fps
		}
	}
	draggingSig := ui.NewSignal(p.State.DraggingRowPath == entry.Path)
	p.State.TreeDragGate.Attach(btn, entry.Path, dragPayload, blockui.DefaultDragThreshold, func(dragging bool) {
		if dragging {
			if p.State.DraggingRowPath != entry.Path {
				p.State.DraggingRowPath = entry.Path
			}
			draggingSig.Set(true)
			treeFocus.Repaint()
		} else {
			if p.State.DraggingRowPath == entry.Path {
				p.State.DraggingRowPath = ""
			}
			draggingSig.Set(false)
			treeFocus.Repaint()
		}
	})

	resolveDropModeAt := func(dragged treeDragItem, winY float32, hasPos bool) (ok, intoDir, after bool) {
		paths := dragged.allPaths()
		if len(paths) == 0 {
			return false, false, false
		}
		for _, dp := range paths {
			if filepath.Clean(dp) == cleanEntry {
				return false, false, false
			}
		}
		canMoveInto := entry.IsDir && canMovePathsToDir(paths, entry.Path)
		sameParent, sameDirKind, sameOK := dragged.sameKindSiblingsParent(p.Entries)
		canReorder := sameOK && sameParent == filepath.Dir(cleanEntry) && sameDirKind == entry.IsDir
		if !canMoveInto && !canReorder {
			return false, false, false
		}
		b := btn.Bounds()
		if b.H <= 0 {
			b.H = theme.HeightControl
		}
		if !hasPos && p.State.DropTargetPath == entry.Path {
			return true, p.State.DropIntoDir, p.State.DropAfter
		}
		py := winY - b.Y
		if canMoveInto && (!canReorder || (py > 8 && py < b.H-8)) {
			return true, true, false
		}
		if canReorder {
			return true, false, py >= b.H*0.5
		}
		return false, false, false
	}

	updateRowDrop := func(dragged treeDragItem, winY float32, hasPos bool) {
		ok, into, after := resolveDropModeAt(dragged, winY, hasPos)
		if !ok {
			if p.State.DropTargetPath == entry.Path {
				p.State.ClearDrag()
				treeFocus.Repaint()
			}
			return
		}
		changed := p.State.DropTargetPath != entry.Path || p.State.DropIntoDir != into || p.State.DropAfter != after
		p.State.DropTargetPath = entry.Path
		p.State.DropIntoDir = into
		p.State.DropAfter = after
		if changed {
			treeFocus.Repaint()
		}
	}
	btn.OnDragOver(func(dragged treeDragItem, over bool) {
		if !over {
			if p.State.DropTargetPath == entry.Path {
				p.State.ClearDrag()
				treeFocus.Repaint()
			}
			return
		}
		updateRowDrop(dragged, 0, false)
	})
	btn.OnDragMove(func(dragged treeDragItem, at ui.Point) {
		updateRowDrop(dragged, at.Y, true)
	})
	btn.OnDrop(func(dropped treeDragItem, at ui.Point) {
		valid, into, after := resolveDropModeAt(dropped, at.Y, true)
		p.State.ClearDrag()
		if valid {
			if into {
				sidebarMoveItems(p, dropped.allPaths(), entry.Path)
			} else {
				sidebarReorderSiblings(p, filepath.Dir(cleanEntry), dropped.allPaths(), entry.Path, after)
			}
		}
		blockui.Invalidate()
	})

	dragOverHere := p.State.DropTargetPath == entry.Path
	isDropInto := dragOverHere && p.State.DropIntoDir
	isDropReorder := dragOverHere && !p.State.DropIntoDir
	_ = c

	hoverBG := pal.ShellChrome().Hover
	if p.FloatingCard {
		hoverBG = pal.Hover
	}
	rowRadius := theme.RadiusSM
	if glassShell {
		rowRadius = theme.RadiusListG
		btn.Style(style.Radius(rowRadius))
	}

	rowBG := style.Transparent
	rowBD := style.Transparent
	useSelectionTint := inSelection && (multiSelectActive || !highlighted)
	switch {
	case isDropInto:
		rowBG = pal.Selected
		rowBD = pal.Accent
	case isDropReorder:
		rowBG = hoverBG
	case useSelectionTint:
		if treeHasFocus {
			if glassShell {
				rowBG = pal.SelectionBG.Alpha(0.42)
			} else {
				rowBG = pal.SelectionBG.Alpha(0.52)
			}
			rowBD = pal.Accent.Alpha(0.42)
		} else {
			rowBG = pal.Selected
			if glassShell {
				rowBG = pal.Glass(false).ListSelectedBG
			}
			rowBD = pal.SelectedBorder
		}
	case highlighted:
		rowBG = pal.Selected
		if glassShell {
			rowBG = pal.Glass(false).ListSelectedBG
		}
	case menuTarget || iconPickerTarget:
		rowBG = hoverBG
	}

	slidePill := glassShell && highlighted && !multiSelectActive && !useSelectionTint && !dragOverHere && blockui.SlidesSelection()
	if glassShell {
		if slidePill {
			// The sliding capsule draws the sole selection surface as the row's first child.
			btn.Style(style.Background(style.Transparent), style.BorderWidth(0.5), style.BorderColor(style.Transparent))
		} else if highlighted && !useSelectionTint && !dragOverHere {
			blockui.GlassListSelectedSurface(btn)
		} else {
			bdW := theme.GlassBorderWidth
			if useSelectionTint && treeHasFocus {
				bdW = 1
			}
			btn.Style(style.Background(rowBG), style.BorderWidth(bdW), style.BorderColor(rowBD))
			if !suppressHover && !useSelectionTint && !dragOverHere {
				btn.Style(style.Hover(style.Background(hoverBG)), style.Pressed(style.Background(hoverBG)))
			}
		}
	} else {
		blockui.AnimateSurfaceColors(btn, rowBG, rowBD, true)
		if !suppressHover && !highlighted && !useSelectionTint && !dragOverHere {
			btn.Style(style.Hover(style.Background(hoverBG)), style.Pressed(style.Background(pal.Selected)))
		}
	}

	var iconRect ui.Rect

	litRow := highlighted || inSelection || showCursor
	drawLeadingIcon := func(lineHot, accentHot bool) {
		iconLit := litRow || menuTarget || accentHot
		lineCol := pal.TextSecondary
		if lineHot {
			lineCol = pal.Text
		}
		if hasCustomIcon {
			ic := pal.TintedDuoIconColors(theme.NormalizeIconTint(customIcon.Tint), lineCol, false)
			pluginui.DrawFileIconAnimated(customIcon.Ref, customIcon.Spec, theme.IconRow, ic, iconLit)
			return
		}
		var glyph icons.Icon
		if entry.IsDir {
			glyph = icons.FolderIcon(filepath.Base(entry.Path), r.Expanded)
		} else {
			glyph = icons.FileIconOrDefault(filepath.Base(entry.Path))
		}
		icons.DrawAnimated(glyph, theme.IconRow, pal.DuoIconColors(lineCol), iconLit)
	}

	openContextMenu := func(cx, cy float32) {
		treeFocus.Focus()
		p.State.KeyboardNav = false
		p.State.ClearDrag()
		p.State.ClosePopups()
		if multiSelectActive && inSelection {
			p.State.ContextPaths = p.State.SelectedRootPaths(rows)
		} else {
			p.State.SelectSingle(entry.Path, entry.IsDir)
			p.State.ContextPaths = []string{entry.Path}
		}
		p.State.ContextOpen = true
		p.State.ContextPath = entry.Path
		p.State.ContextIsDir = entry.IsDir
		p.State.ContextX = cx
		p.State.ContextY = cy
		p.State.ContextRowBounds = btn.Bounds()
		p.State.ContextIconBounds = iconRect
		p.State.MoveSubmenuOpen = false
		p.State.MoveRowBounds = ui.Rect{}
		p.State.MoveHoverHold = false
		blockui.Invalidate()
	}

	btn.Children(func() {
		if slidePill {
			blockui.SlidingSelectionPill(sidebarSelectionMatch{})
		}
		if entry.IsDir {
			chevBox := ui.Box().Style(style.Width(theme.IconRow), style.Height(theme.IconRow), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center))
			if r.Expanded {
				chevBox.Style(style.Rotate(90))
			}
			chevBox.Children(func() {
				icons.DrawAnimated(icons.TbChevronRight, theme.IconInline, pal.DuoIconColors(pal.TextSecondary), litRow || menuTarget)
			})
		}
		if pickerEnabled {
			iconBtn := ui.ButtonBase().Key("tree-icon:"+entry.Path).
				Style(style.Width(theme.IconButtonBox), style.Height(theme.IconButtonBox), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer)).FocusRing(false).
				Label(theme.Tr("更换图标", "Change Icon"))
			tileBG := style.Transparent
			tileBD := style.Transparent
			if iconPickerTarget {
				tileBG, tileBD = pal.IconTileActive()
			}
			blockui.AnimateSurfaceColors(iconBtn, tileBG, tileBD, false)
			if !suppressHover && !iconPickerTarget {
				iconBtn.Style(style.Hover(style.Background(pal.SidebarIconTileHover())), style.Pressed(style.Background(pal.SidebarIconTileHover())))
			}
			blockui.TactileButton(iconBtn, iconPickerTarget, false, false)
			if !iconPickerTarget {
				blockui.RichTooltip(iconBtn, blockui.TooltipSpec{
					Placement: blockui.TooltipAbove,
					Rows:      []blockui.TooltipRow{{Trigger: theme.Tr("更换图标", "Change Icon")}},
				})
			}
			iconBtn.Children(func() {
				drawLeadingIcon(litRow || menuTarget || iconPickerTarget, iconPickerTarget)
			})
			iconRect = iconBtn.Bounds()
			iconBtn.OnClick(func() {
				p.State.KeyboardNav = false
				if iconPickerTarget {
					p.State.ClosePopups()
				} else {
					curTint := theme.IconTintNone
					if hasCustomIcon {
						curTint = theme.NormalizeIconTint(customIcon.Tint)
					}
					p.State.OpenIconPicker(entry.Path, entry.IsDir, iconBtn.Bounds(), btn.Bounds(), curTint)
				}
				blockui.Invalidate()
			})
		} else {
			drawLeadingIcon(litRow || menuTarget, false)
		}
		rowTitle, extBadge := splitSidebarFileLabel(entry)
		ui.Text(rowTitle).Style(style.FontSize(theme.FontBody), style.FixedLineHeight(theme.LineBody), style.FontWeight(style.Weight(theme.WeightRegular)), style.TextColor(pal.Text), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
		if len(dragPayload.Paths) > 1 {
			ui.Show(draggingSig.Get, func() {
				ui.Box().Style(style.Padding(0, theme.Space6), style.Height(theme.KeycapHeight), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusPill), style.Background(pal.Accent)).Children(func() {
					ui.Text(strconv.Itoa(len(dragPayload.Paths))).
						Style(style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(
							theme.WeightControl)), style.TextColor(pal.AccentText), style.SingleLine(true))
				})
			})
		}
		if entry.IsDir && !r.Expanded && p.ActiveNote != "" && isSameOrDescendant(p.ActiveNote, entry.Path) {
			ui.Box().Style(style.Width(6), style.Height(6), style.Radius(theme.RadiusPill), style.Background(pal.Accent), style.NoShrink(true))
		}
		if extBadge != "" {
			blockui.FileExtBadge(extBadge, litRow)
		}
		if !entry.IsDir && len(p.FileBadges) > 0 && p.ActiveNotebook != "" && relPath != "" {
			if badges := p.FileBadges[relPath]; len(badges) > 0 {
				renderTreeFileBadges(badges, pal)
			}
		}
	})
	if iconPickerTarget {
		if iconRect.W > 0 {
			p.State.IconPickerIconBounds = iconRect
		}
		if rb := btn.Bounds(); rb.W > 0 {
			p.State.IconPickerRowBounds = rb
		}
	}
	btn.DrawOver(func(pt *ui.Painter, rect ui.Rect) {
		liveOver := p.State.DropTargetPath == entry.Path
		liveInto := liveOver && p.State.DropIntoDir
		liveReorder := liveOver && !p.State.DropIntoDir
		if liveInto {
			pt.Fill(rect, pal.Selected.Alpha(0.55), rowRadius)
			pt.Border(rect, pal.Accent, 1.5, rowRadius)
			return
		}
		if liveReorder {
			pt.Fill(rect, hoverBG.Alpha(0.6), rowRadius)
			y := rect.Y
			if p.State.DropAfter {
				y = rect.Y + rect.H - 2
			}
			pt.Fill(ui.Rect{X: rect.X + indent, Y: y, W: max(rect.W-indent-6, 16), H: 2}, pal.Accent, 1)
			return
		}
		if showCursor {
			pt.Border(rect, pal.Accent, 1.5, rowRadius)
		}
	})

	btn.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind != ui.PointerPress {
			return
		}
		switch ev.Button {
		case 2:
			if !entry.IsDir {
				treeFocus.Focus()
				p.State.KeyboardNav = false
				p.State.ClearDrag()
				p.State.ClosePopups()
				p.State.SelectSingle(entry.Path, false)
				if p.OnOpenNote != nil {
					p.OnOpenNote(entry.Path, true)
				}
				blockui.Invalidate()
			}
		case 1:
			b := btn.Bounds()
			openContextMenu(b.X+ev.X, b.Y+ev.Y)
		}
	})
	btn.OnClick(func() {
		treeFocus.Focus()
		p.State.KeyboardNav = false
		p.State.ClearDrag()
		p.State.ClosePopups()
		mods := ui.Current().Modifiers()
		hasShift := (mods & ui.Shift) != 0
		hasCmd := (mods & ui.Cmd) != 0
		hasAlt := (mods & ui.Alt) != 0
		switch {
		case hasShift:
			p.State.SelectRange(rows, entry.Path, p.ActiveNote, hasCmd)
		case hasCmd:
			p.State.ToggleSelect(rows, entry.Path, p.ActiveNote)
		case hasAlt:
			p.State.SelectSingle(entry.Path, entry.IsDir)
			if entry.IsDir {
				p.State.ToggleDirRecursive(p.Entries, entry.Path)
			} else if p.OnOpenNote != nil {
				p.OnOpenNote(entry.Path, true)
			}
		default:
			p.State.SelectSingle(entry.Path, entry.IsDir)
			if entry.IsDir {
				p.State.ToggleDir(entry.Path)
			} else if p.OnOpenNote != nil {
				p.OnOpenNote(entry.Path, false)
			}
		}
		blockui.Invalidate()
	})
	return dragOverHere
}

func renderSidebarPopups(p SidebarProps) {
	if !p.State.SwitcherOpen && !p.State.SortFilterOpen && !p.State.ContextOpen && !p.State.IconPickerOpen {
		return
	}
	c := ui.Current()
	pal := theme.Ocean()
	vpW, vpH := blockui.WindowSize(c)

	if p.State.IconPickerOpen && !p.State.SwitcherOpen {
		renderSidebarIconPicker(p, vpW, vpH)
		return
	}

	if p.State.SortFilterOpen {
		items := []blockui.MenuItemSpec{
			{
				ID:      "sort-manual",
				Label:   theme.Tr("手动排序", "Manual Order"),
				Checked: p.SortMode == model.TreeSortManual,
				OnClick: func() {
					p.State.ClosePopups()
					if p.OnSetSortMode != nil {
						p.OnSetSortMode(model.TreeSortManual)
					}
				},
			},
			{
				ID:      "sort-name",
				Label:   theme.Tr("按名称", "By Name"),
				Checked: p.SortMode == model.TreeSortName,
				OnClick: func() {
					p.State.ClosePopups()
					if p.OnSetSortMode != nil {
						p.OnSetSortMode(model.TreeSortName)
					}
				},
			},
			{
				ID:      "sort-modified",
				Label:   theme.Tr("按修改时间", "By Modified Time"),
				Checked: p.SortMode == model.TreeSortModified,
				OnClick: func() {
					p.State.ClosePopups()
					if p.OnSetSortMode != nil {
						p.OnSetSortMode(model.TreeSortModified)
					}
				},
			},
			{Separator: true},
			{
				ID:      "filter-non-md",
				Label:   theme.Tr("显示其他文件", "Show Non-Markdown Files"),
				Checked: !p.HideNonMarkdown,
				OnClick: func() {
					if p.OnToggleShowNonMD != nil {
						p.OnToggleShowNonMD()
					}
				},
			},
			{
				ID:      "filter-hidden-files",
				Label:   theme.Tr("显示隐藏文件和文件夹", "Show Hidden Files & Folders"),
				Checked: p.ShowHiddenFiles,
				OnClick: func() {
					if p.OnToggleShowHiddenFiles != nil {
						p.OnToggleShowHiddenFiles()
					}
				},
			},
			{
				ID:      "filter-assets",
				Label:   theme.Tr("显示附件文件夹", "Show Assets Folder"),
				Checked: !p.HideAssets,
				OnClick: func() {
					if p.OnToggleShowAssets != nil {
						p.OnToggleShowAssets()
					}
				},
			},
		}
		menuW := min(float32(228), max(vpW-16, 1))
		estH := blockui.EstimateMenuHeight(items)
		anchor := p.State.SortFilterBounds
		var spec blockui.PlacementSpec
		if theme.GlassShellEnabled() {
			if anchor.W <= 0 {
				anchor = ui.Rect{X: 168, Y: vpH - 44, W: theme.GlassFooterCtrlH, H: theme.GlassFooterCtrlH}
			}
			spec = blockui.PlaceAbove(anchor)
		} else {
			if anchor.W <= 0 {
				anchor = ui.Rect{X: 168, Y: 44, W: 28, H: 28}
			}
			spec = blockui.PlaceBelow(anchor)
		}
		maxH := blockui.MaxHeightForSpec(spec, vpW, vpH, 304)
		popH := min(estH, maxH)
		pl := blockui.ResolvePlacement(spec, menuW, popH, vpW, vpH)

		blockui.PersistentMenuOverlay(blockui.PersistentMenuSpec{
			ID:            "sidebar-sort-filter-menu",
			Placement:     pl,
			Width:         menuW,
			MaxHeight:     maxH,
			Role:          ui.RoleMenu,
			BackdropPress: true,
			OnClose: func() {
				p.State.ClosePopups()
				blockui.Invalidate()
			},
		}, func(card ui.Element) {
			blockui.NavigateMenu(card, items, &p.State.MenuCursor)
			card.Children(func() {
				for i, it := range items {
					blockui.MenuRow(it, i == p.State.MenuCursor)
				}
			})
		})
		return
	}

	if p.State.SwitcherOpen {
		menuW := SidebarDefaultW
		if p.Width != nil && *p.Width > 0 {
			menuW = ClampSidebarWidth(*p.Width)
		}
		menuW = min(menuW, max(vpW-16, 1))
		avail := p.State.notebookAvail()
		missingCount := 0
		for _, nb := range p.Notebooks {
			if avail.Missing(nb) {
				missingCount++
			}
		}
		rowCount := len(p.Notebooks) + 1
		if missingCount > 0 && p.OnForgetNotebook != nil {
			rowCount++
		}
		estH := theme.MenuPadding*2 + float32(rowCount)*blockui.MenuRowHeight() + float32(max(rowCount-1, 0))*theme.MenuGap
		if len(p.Notebooks) > 0 {
			estH += 7 + theme.MenuGap
		}
		anchor := p.State.SwitcherBounds
		if anchor.W <= 0 {
			anchor = ui.Rect{X: 8, Y: vpH - 42, W: menuW, H: 30}
		}
		spec := blockui.PlaceAbove(anchor)
		maxH := blockui.MaxHeightForSpec(spec, vpW, vpH, 304)
		popH := min(estH, maxH)
		pl := blockui.ResolvePlacement(spec, menuW, popH, vpW, vpH)

		icPlus := icons.FolderPlus
		add := blockui.MenuItemSpec{
			ID:    "add-notebook",
			Label: theme.Tr("选择文件夹…", "Choose Folder…"),
			Icon:  &icPlus,
			OnClick: func() {
				p.State.ClosePopups()
				if p.OnChooseNotebook != nil {
					p.OnChooseNotebook()
				}
			},
		}
		choices := make([]blockui.MenuItemSpec, 0, len(p.Notebooks)+1)
		for _, nb := range p.Notebooks {
			nb := nb
			choices = append(choices, blockui.MenuItemSpec{OnClick: func() {
				if avail.Missing(nb) {
					if p.OnForgetNotebook != nil {
						p.State.ConfirmForgetNotebook = nb
					}
					return
				}
				p.State.ClosePopups()
				if nb != p.ActiveNotebook && p.OnSwitchNotebook != nil {
					p.OnSwitchNotebook(nb)
				}
			}})
		}
		choices = append(choices, add)

		closeSwitcherEsc := func() {
			if p.State.IconPickerOpen {
				p.State.CloseIconPicker()
			} else if p.State.ConfirmForgetNotebook != "" {
				p.State.ConfirmForgetNotebook = ""
			} else {
				p.State.ClosePopups()
			}
			blockui.Invalidate()
		}
		closeSwitcherBackdrop := func() {
			p.State.ClosePopups()
			blockui.Invalidate()
		}

		geom := blockui.OverlayGeom{
			X:         pl.X,
			Y:         pl.Y,
			Width:     menuW,
			MaxHeight: maxH,
			Placement: pl,
		}
		blockui.PersistentOverlay("notebook-switcher-pop", geom, closeSwitcherBackdrop, func(slot *blockui.OverlaySlot) {
			scrim := ui.Box().Key("notebook-switcher-pop-backdrop").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0))
			scrim.OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind == ui.PointerPress {
					slot.Close()
				}
			})
			card := ui.Column().Key("notebook-switcher-pop").Style(style.Position(style.Absolute), style.Dynamic(func() style.Attr {
				g := slot.Geom()
				return style.Of(style.Left(g.X), style.Top(g.Y), style.Width(g.Width), style.MaxHeight(g.MaxHeight))
			})).Role(ui.RoleMenu)
			blockui.MenuSurface(card)
			blockui.ApplyPlacementMotion(card, slot.GeomPeek().Placement)
			card.Children(func() {
				slot.RenderBody()
			})
		}, func(slot *blockui.OverlaySlot) {
			inner := ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.MenuGap))
			inner.OverlayShortcut(0, ui.KeyEscape, closeSwitcherEsc)
			if !p.State.IconPickerOpen {
				blockui.NavigateMenu(inner, choices, &p.State.MenuCursor)
			}
			inner.Children(func() {
				if p.State.ConfirmForgetNotebook != "" {
					stillValid := false
					for _, nb := range p.Notebooks {
						if nb == p.State.ConfirmForgetNotebook {
							stillValid = true
							break
						}
					}
					if !stillValid {
						p.State.ConfirmForgetNotebook = ""
					}
				}
				blockui.Scroll(slot.Scroll()).Style(style.Width(style.Fill), style.MaxHeight(blockui.MenuInnerMaxHeight(maxH))).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(theme.MenuGap)).Children(func() {
						for ix, nb := range p.Notebooks {
							ix := ix
							nb := nb
							checked := nb == p.ActiveNotebook
							confirming := p.State.ConfirmForgetNotebook == nb
							missing := avail.Missing(nb)
							nbIcon, hasNBIcon := sidebarNotebookIcon(p, nb)
							rowPickerEnabled := !missing && !confirming && p.FileIconPack != nil && p.FileIconPack.Picker && p.OnSetFileIcon != nil
							rowPickerTarget := rowPickerEnabled && p.State.IconPickerOpen && p.State.IconPickerAnchor == "switcher" &&
								filepath.Clean(p.State.IconPickerPath) == filepath.Clean(nb)
							rowPadL := float32(10)
							selGap := float32(8)
							if rowPickerEnabled {
								rowPadL = 7
								selGap = 6
							}
							hoverSig := ui.NewSignal(false)
							row := ui.Row().Key("nb-item:"+nb).Style(style.Width(style.Fill), style.Height(theme.MenuItemHeight), style.Padding(0, 7, 0, rowPadL), style.Gap(4), style.Align(style.Center), style.Radius(theme.RadiusMD))
							if theme.GlassShellEnabled() {
								row.Style(style.Radius(theme.RadiusListG))
							}
							row.OnHover(func(in bool) {
								if choices[ix].SuppressHover && in {
									return
								}
								hoverSig.Set(in)
							})
							if len(p.Notebooks) > 1 && p.OnReorderNotebooks != nil {
								updateNBDrop := func(dragged nbDragItem, winY float32, hasPos bool) {
									if dragged.Path == "" || dragged.Path == nb {
										return
									}
									after := p.State.NBDragAfter
									if hasPos {
										b := row.Bounds()
										if b.H > 0 {
											after = (winY - b.Y) >= b.H*0.5
										}
									}
									if p.State.NBDragTarget != nb || p.State.NBDragAfter != after {
										p.State.NBDragTarget = nb
										p.State.NBDragAfter = after
										p.State.ConfirmForgetNotebook = ""
										inner.Repaint()
									}
								}
								row.OnDragOver(func(dragged nbDragItem, over bool) {
									if !over {
										if p.State.NBDragTarget == nb {
											p.State.NBDragTarget = ""
											p.State.NBDragAfter = false
											inner.Repaint()
										}
										return
									}
									updateNBDrop(dragged, 0, false)
								})
								row.OnDragMove(func(dragged nbDragItem, at ui.Point) {
									updateNBDrop(dragged, at.Y, true)
								})
								row.OnDrop(func(dropped nbDragItem, at ui.Point) {
									after := p.State.NBDragAfter
									b := row.Bounds()
									if b.H > 0 {
										after = (at.Y - b.Y) >= b.H*0.5
									}
									p.State.NBDragTarget = ""
									p.State.NBDragAfter = false
									p.State.ConfirmForgetNotebook = ""
									if dropped.Path != "" && dropped.Path != nb {
										slotIdx := ix
										if after {
											slotIdx++
										}
										if dropped.Index < slotIdx {
											slotIdx--
										}
										if slotIdx != dropped.Index {
											p.OnReorderNotebooks(dropped.Index, slotIdx)
										}
									}
									blockui.Invalidate()
								})
								row.DrawOver(func(pt *ui.Painter, rect ui.Rect) {
									if p.State.NBDragTarget != nb {
										return
									}
									y := rect.Y
									if p.State.NBDragAfter {
										y = rect.Y + rect.H - 2
									}
									pt.Fill(ui.Rect{X: rect.X + 6, Y: y, W: max(rect.W-12, 16), H: 2}, pal.Accent, 1)
								})
							}
							kbActive := ix == p.State.MenuCursor
							blockui.RevealOnHighlight(row, kbActive)
							nbBG := style.Transparent
							switch {
							case checked:
								nbBG = pal.Selected
							case confirming || kbActive:
								nbBG = pal.MenuHover
							}
							slidePill := theme.GlassShellEnabled() && checked && blockui.SlidesSelection()
							if theme.GlassShellEnabled() {
								// A sliding capsule, drawn as the row's first child, is the selection surface.
								blockui.GlassListRowSurface(row, checked && !slidePill, !checked && nbBG.A > 0)
							} else {
								blockui.AnimateSurfaceColors(row, nbBG, style.Transparent, false)
								if !checked && !choices[ix].SuppressHover {
									row.Style(style.Hover(style.Background(pal.MenuHover)))
								}
							}
							row.Children(func() {
								if slidePill {
									blockui.SlidingSelectionPill(notebookSwitcherSelectionMatch{})
								}
								sel := ui.ButtonBase().Key("nb-select:"+nb).Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill), style.Gap(selGap), style.Align(style.Center), style.Cursor(style.CursorPointer)).Label(noteDisplayTitle(nb, true))
								if len(p.Notebooks) > 1 && p.OnReorderNotebooks != nil && !confirming {
									p.State.NBDragGate.Attach(sel, nb, nbDragItem{Path: nb, Index: ix}, blockui.DefaultDragThreshold)
								}
								var rowIconRect ui.Rect
								drawNBRowIcon := func(lineHot, accentHot bool) {
									actIco := checked || confirming || kbActive || accentHot
									lineCol := pal.MenuIcon
									if missing {
										lineCol = pal.TextSecondary
									} else if lineHot {
										lineCol = pal.Text
									}
									if hasNBIcon {
										ic := pal.TintedDuoIconColors(theme.NormalizeIconTint(nbIcon.Tint), lineCol, false)
										pluginui.DrawFileIconAnimated(nbIcon.Ref, nbIcon.Spec, theme.IconRow, ic, actIco)
										return
									}
									icons.DrawAnimated(icons.Folder, theme.IconRow, pal.DuoIconColors(lineCol), actIco)
								}
								sel.Children(func() {
									nameColor := pal.Text
									if missing {
										nameColor = pal.TextSecondary
									}
									if rowPickerEnabled {
										iconBtn := ui.ButtonBase().Key("nb-switcher-icon:"+nb).
											Style(style.Width(theme.IconButtonBox), style.Height(theme.IconButtonBox), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center), style.Radius(theme.RadiusSM), style.Cursor(style.CursorPointer)).FocusRing(false).
											Label(theme.Tr("更换图标", "Change Icon"))
										tileBG := style.Transparent
										tileBD := style.Transparent
										if rowPickerTarget {
											tileBG, tileBD = pal.IconTileActive()
										}
										blockui.AnimateSurfaceColors(iconBtn, tileBG, tileBD, false)
										iconBtn.Style(style.Hover(style.Background(pal.SidebarIconTileHover())), style.Pressed(style.Background(pal.SidebarIconTileHover())))
										blockui.TactileButton(iconBtn, rowPickerTarget, false, false)
										if !rowPickerTarget {
											blockui.RichTooltip(iconBtn, blockui.TooltipSpec{
												Placement: blockui.TooltipAbove,
												Rows:      []blockui.TooltipRow{{Trigger: theme.Tr("更换图标", "Change Icon")}},
											})
										}
										iconBtn.Children(func() {
											drawNBRowIcon(checked || kbActive || rowPickerTarget, rowPickerTarget)
										})
										rowIconRect = iconBtn.Bounds()
										iconBtn.OnClick(func() {
											if rowPickerTarget {
												p.State.CloseIconPicker()
											} else {
												curTint := theme.IconTintNone
												if hasNBIcon {
													curTint = theme.NormalizeIconTint(nbIcon.Tint)
												}
												p.State.OpenNotebookIconPicker(nb, iconBtn.Bounds(), row.Bounds(), "switcher", curTint)
											}
											blockui.Invalidate()
										})
									} else {
										drawNBRowIcon(checked || kbActive, false)
									}
									ui.Text(noteDisplayTitle(nb, true)).Style(style.FontSize(theme.FontBody), style.TextColor(nameColor), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
									if missing && !confirming {
										ui.Show(func() bool { return !hoverSig.Get() }, func() {
											ui.Text(theme.Tr("已移动或删除", "Moved or deleted")).Style(style.FontSize(theme.FontSmall), style.TextColor(pal.Warning), style.NoShrink(true), style.SingleLine(true))
										})
									}
									if checked && !confirming {
										if p.OnForgetNotebook != nil {
											ui.Show(func() bool { return !hoverSig.Get() }, func() {
												ui.Box().Style(style.Width(theme.TreeMoreBtnSize), style.Height(theme.TreeMoreBtnSize), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
													icons.DrawAnimated(icons.Check, theme.IconMenuCheck, pal.MinimalIconColors(pal.Text), kbActive)
												})
											})
										} else {
											ui.Box().Style(style.Width(theme.TreeMoreBtnSize), style.Height(theme.TreeMoreBtnSize), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
												icons.DrawAnimated(icons.Check, theme.IconMenuCheck, pal.MinimalIconColors(pal.Text), kbActive)
											})
										}
									}
								})
								if rowPickerTarget {
									if rowIconRect.W > 0 {
										p.State.IconPickerIconBounds = rowIconRect
									}
									if rb := row.Bounds(); rb.W > 0 {
										p.State.IconPickerRowBounds = rb
									}
								}
								if missing {
									sel.Tooltip(nb)
								}
								sel.OnClick(func() {
									if confirming {
										p.State.ConfirmForgetNotebook = ""
									} else {
										choices[ix].OnClick()
									}
									blockui.Invalidate()
								})
								if p.OnForgetNotebook != nil {
									fgID := "nb-forget:" + nb
									if confirming {
										blockui.InlineConfirm(blockui.InlineConfirmOptions{
											ID:           fgID,
											ConfirmLabel: theme.Tr("移除", "Remove"),
											Danger:       true,
											OnCancel: func() {
												p.State.ConfirmForgetNotebook = ""
												blockui.Invalidate()
											},
											OnConfirm: func() {
												p.State.ConfirmForgetNotebook = ""
												avail.Forget(nb)
												p.OnForgetNotebook(nb)
												blockui.Invalidate()
											},
										})
									} else {
										ui.Show(hoverSig, func() {
											fgBtn := blockui.IconButton(icons.Close, blockui.IconButtonOptions{
												ID:       fgID,
												Size:     theme.TreeMoreBtnSize,
												IconSize: theme.IconMenuCheck,
												Radius:   theme.RadiusSM,
												Tooltip:  theme.Tr("从列表移除", "Remove from list"),
												Danger:   true,
											})
											fgBtn.OnClick(func() {
												p.State.ConfirmForgetNotebook = nb
												blockui.Invalidate()
											})
										})
									}
								}
							})
						}
						if missingCount > 0 && p.OnForgetNotebook != nil {
							label := theme.Tr("移除不可用的文件夹", "Remove unavailable folders")
							if missingCount > 1 {
								label = theme.Tr("移除 %d 个不可用的文件夹", "Remove %d unavailable folders")
								label = strings.Replace(label, "%d", strconv.Itoa(missingCount), 1)
							}
							icTrash := icons.Trash
							forgetAllBtn := blockui.GhostRow("nb-forget-missing", label, icTrash)
							forgetAllBtn.OnClick(func() {
								for _, nb := range append([]string(nil), p.Notebooks...) {
									if avail.Missing(nb) {
										avail.Forget(nb)
										p.OnForgetNotebook(nb)
									}
								}
								p.State.ConfirmForgetNotebook = ""
								blockui.Invalidate()
							})
						}
						if len(p.Notebooks) > 0 {
							blockui.MenuDivider(pal.MenuSeparator, theme.MenuSeparatorMarginY)
						}
						blockui.MenuRow(add, p.State.MenuCursor == len(p.Notebooks))
					})
				})
			})
		})
		if p.State.IconPickerOpen {
			renderSidebarIconPicker(p, vpW, vpH)
		}
		return
	}

	if p.State.ContextOpen {
			menuW := min(float32(236), max(vpW-16, 1))
			targetPath := p.State.ContextPath
			targetDir := p.State.ContextIsDir
			contextPaths := p.State.ContextPaths
			if len(contextPaths) == 0 && targetPath != "" {
				contextPaths = []string{targetPath}
			}
			isBatchMenu := len(contextPaths) > 1
			icOpen := icons.NotePlus
			icReveal := icons.FolderReveal
			icRename := icons.Pencil
			icCopy := icons.Copy
			icMove := icons.ArrowRight
			icTrash := icons.Trash

			trashShortcut := blockui.FormatShortcutDisplay("delete")
			if theme.IsMacOS() {
				trashShortcut = blockui.FormatShortcutDisplay("cmd-backspace")
			}

			var items []blockui.MenuItemSpec
			switch {
			case targetPath == "":
				items = blankTreeMenuItems(p)
			case isBatchMenu:
				var batchFiles []string
				rows := p.State.syncFlatRows(p.Entries)
				for _, sp := range p.State.VisibleSelectedPaths(rows) {
					if e := findFileEntryByPath(p.Entries, sp); e != nil && !e.IsDir {
						batchFiles = append(batchFiles, e.Path)
					}
				}
				if len(batchFiles) > 0 {
					filesCopy := append([]string(nil), batchFiles...)
					items = append(items,
						blockui.MenuItemSpec{
							ID:       "batch-open-new-tabs",
							Label:    fmt.Sprintf(theme.Tr("在新标签页打开 (%d)", "Open in New Tabs (%d)"), len(filesCopy)),
							Shortcut: blockui.FormatShortcutDisplay("cmd-enter"),
							Icon:     &icOpen,
							OnClick: func() {
								p.State.ClosePopups()
								sidebarOpenNotesInNewTabs(p, filesCopy)
							},
						},
						blockui.MenuItemSpec{Separator: true},
					)
				}
				rootsCopy := append([]string(nil), contextPaths...)
				items = append(items,
					blockui.MenuItemSpec{
						ID:         "tree-move-row",
						Label:      theme.Tr("移动到…", "Move to…"),
						Icon:       &icMove,
						HasSubmenu: true,
						OnClick: func() {
							if !p.State.MoveSubmenuOpen {
								p.State.MoveSubmenuOpen = true
								p.State.MoveCursor = -1
							}
						},
					},
					blockui.MenuItemSpec{Separator: true},
					blockui.MenuItemSpec{
						ID:       "batch-trash",
						Label:    fmt.Sprintf(theme.Tr("移到废纸篓 (%d 项)", "Move %d Items to Trash"), len(rootsCopy)),
						Shortcut: trashShortcut,
						Icon:     &icTrash,
						Danger:   true,
						OnClick: func() {
							p.State.ClosePopups()
							sidebarTrashItems(p, rootsCopy)
						},
					},
				)
			default:
				if !targetDir {
					openNewTabShortcut := theme.Tr("⌥+点击", "⌥+Click")
					if !theme.IsMacOS() {
						openNewTabShortcut = theme.Tr("Alt+点击", "Alt+Click")
					}
					icOpenDefault := icons.LinkOpen
					items = append(items,
						blockui.MenuItemSpec{
							ID:       "open-new-tab",
							Label:    theme.Tr("新标签页", "Open in New Tab"),
							Shortcut: openNewTabShortcut,
							Icon:     &icOpen,
							OnClick: func() {
								p.State.ClosePopups()
								if p.OnOpenNote != nil {
									p.OnOpenNote(targetPath, true)
								}
							},
						},
						blockui.MenuItemSpec{
							ID:    "open-default-app",
							Label: theme.Tr("用默认应用打开", "Open in Default App"),
							Icon:  &icOpenDefault,
							OnClick: func() {
								p.State.ClosePopups()
								if targetPath != "" && mygo.App.IsReady() {
									go func(target string) {
										if err := mygo.Shell.OpenPath(target); err != nil {
											files.LogWarnf("open file in default app failed: path=%s err=%v", target, err)
										}
									}(targetPath)
								}
							},
						},
						blockui.MenuItemSpec{Separator: true},
					)
				} else {
					if p.OnNewNoteIn != nil {
						items = append(items, blockui.MenuItemSpec{
							ID:    "tree-new-note-in",
							Label: theme.Tr("新建页面", "New Page"),
							Icon:  &icOpen,
							OnClick: func() {
								p.State.ClosePopups()
								p.OnNewNoteIn(targetPath)
							},
						})
					}
					if p.OnNewFolderIn != nil {
						icFolder := icons.FolderPlus
						items = append(items, blockui.MenuItemSpec{
							ID:    "tree-new-folder-in",
							Label: theme.Tr("新建文件夹", "New Folder"),
							Icon:  &icFolder,
							OnClick: func() {
								p.State.ClosePopups()
								p.OnNewFolderIn(targetPath)
							},
						})
					}
					if hasNestedSubdir(p.Entries, targetPath) {
						expNow := p.State.ExpandedDirs[targetPath]
						if expNow {
							icFold := icons.FoldAll
							items = append(items, blockui.MenuItemSpec{
								ID:    "tree-collapse-subtree",
								Label: theme.Tr("折叠全部子文件夹", "Collapse All Subfolders"),
								Icon:  &icFold,
								OnClick: func() {
									p.State.ClosePopups()
									p.State.SetSubtreeExpanded(p.Entries, targetPath, false)
								},
							})
						} else {
							icUnfold := icons.UnfoldAll
							items = append(items, blockui.MenuItemSpec{
								ID:    "tree-expand-subtree",
								Label: theme.Tr("展开全部子文件夹", "Expand All Subfolders"),
								Icon:  &icUnfold,
								OnClick: func() {
									p.State.ClosePopups()
									p.State.SetSubtreeExpanded(p.Entries, targetPath, true)
								},
							})
						}
					}
					if len(items) > 0 {
						items = append(items, blockui.MenuItemSpec{Separator: true})
					}
				}
				renameShortcut := "↵"
				if !theme.IsMacOS() {
					renameShortcut = "F2"
				}
				items = append(items,
					blockui.MenuItemSpec{
						ID:       "rename",
						Label:    theme.Tr("重命名", "Rename"),
						Shortcut: renameShortcut,
						Icon:     &icRename,
						OnClick: func() {
							p.State.StartRename(targetPath, targetDir)
						},
					},
				)
				if p.State.HasClipboard() {
					pasteDst := targetPath
					if !targetDir {
						pasteDst = filepath.Dir(filepath.Clean(targetPath))
					}
					items = append(items, blockui.MenuItemSpec{
						ID:       "paste",
						Label:    theme.Tr("粘贴", "Paste"),
						Shortcut: blockui.FormatShortcutDisplay("cmd-v"),
						Icon:     &icCopy,
						OnClick: func() {
							clip := append([]string(nil), p.State.ClipboardPaths...)
							cut := p.State.ClipboardCut
							p.State.ClosePopups()
							if cut {
								p.State.ClearClipboard()
								sidebarMoveItems(p, clip, pasteDst)
							} else {
								sidebarCopyItems(p, clip, pasteDst)
							}
						},
					})
				}
				if p.FileIconPack != nil && p.FileIconPack.ContextMenu && p.OnSetFileIcon != nil && sidebarRelPath(p.ActiveNotebook, targetPath) != "" {
					icChangeIcon := icons.Sparkles
					rowBounds := p.State.ContextRowBounds
					iconBounds := p.State.ContextIconBounds
					items = append(items, blockui.MenuItemSpec{
						ID:    "change-icon",
						Label: theme.Tr("更换图标…", "Change Icon…"),
						Icon:  &icChangeIcon,
						OnClick: func() {
							curTint := theme.IconTintNone
							if existing, ok := p.FileIcons[sidebarRelPath(p.ActiveNotebook, targetPath)]; ok {
								curTint = theme.NormalizeIconTint(existing.Tint)
							}
							p.State.OpenIconPicker(targetPath, targetDir, iconBounds, rowBounds, curTint)
						},
					})
				}
				items = append(items,
					blockui.MenuItemSpec{
						ID:         "tree-move-row",
						Label:      theme.Tr("移动到…", "Move to…"),
						Icon:       &icMove,
						HasSubmenu: true,
						OnClick: func() {
							// Hover already opens the cascade; a click must not close it again.
							if !p.State.MoveSubmenuOpen {
								p.State.MoveSubmenuOpen = true
								p.State.MoveCursor = -1
							}
						},
					},
				)
				items = append(items, blockui.MenuItemSpec{Separator: true})
				hasPluginItems := false
				for _, pm := range p.PluginContextMenu {
					if (targetDir && pm.OnFolder) || (!targetDir && pm.OnNote) {
						hasPluginItems = true
						pmItem := pm
						spec := blockui.MenuItemSpec{
							ID:    "tree-plugin:" + pmItem.PluginID + "/" + pmItem.ID,
							Label: pmItem.Title,
							OnClick: func() {
								p.State.ClosePopups()
								if p.OnPluginContextMenu != nil {
									p.OnPluginContextMenu(pmItem, targetPath, targetDir)
								}
							},
						}
						if len(pmItem.Icon.StrokePaths) > 0 {
							icSpec := pmItem.Icon
							spec.CustomIcon = func(size float32, colors theme.IconColors) {
								pluginui.DrawDuoSpec(icSpec, size, colors)
							}
						}
						items = append(items, spec)
					}
				}
				if hasPluginItems {
					items = append(items, blockui.MenuItemSpec{Separator: true})
				}
				items = append(items,
					blockui.MenuItemSpec{
						ID:    "reveal",
						Label: revealFileLabel(),
						Icon:  &icReveal,
						OnClick: func() {
							p.State.ClosePopups()
							if p.OnRevealItem != nil {
								p.OnRevealItem(targetPath)
							}
						},
					},
					blockui.MenuItemSpec{Separator: true},
					blockui.MenuItemSpec{
						ID:       "trash",
						Label:    theme.Tr("移到废纸篓", "Move to Trash"),
						Shortcut: trashShortcut,
						Icon:     &icTrash,
						Danger:   true,
						OnClick: func() {
							p.State.ClosePopups()
							sidebarTrashItems(p, []string{targetPath})
						},
					},
				)
			}

		estH := blockui.EstimateMenuHeight(items)
		mainSpec := blockui.PlaceAtPoint(p.State.ContextX, p.State.ContextY)
		maxH := blockui.MaxHeightForSpec(mainSpec, vpW, vpH, 0)
		popH := min(estH, maxH)
		mainPl := blockui.ResolvePlacement(mainSpec, menuW, popH, vpW, vpH)

		closeCtxEsc := func() {
			if p.State.MoveSubmenuOpen {
				p.State.MoveSubmenuOpen = false
				p.State.MoveHoverHold = true
				p.State.MoveCursor = -1
			} else {
				p.State.ClosePopups()
			}
			blockui.Invalidate()
		}
		closeCtxAll := func() {
			p.State.ClosePopups()
			blockui.Invalidate()
		}

		ctxGeom := blockui.OverlayGeom{
			X:         mainPl.X,
			Y:         mainPl.Y,
			Width:     menuW,
			MaxHeight: maxH,
			Placement: mainPl,
		}
		blockui.PersistentOverlay("tree-menu-pop", ctxGeom, closeCtxAll, func(slot *blockui.OverlaySlot) {
			scrim := ui.Box().Key("tree-menu-pop-backdrop").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0))
			scrim.OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind == ui.PointerPress {
					slot.Close()
				}
			})
			mainCard := ui.Column().Key("tree-menu-pop").Style(style.Position(style.Absolute), style.Dynamic(func() style.Attr {
				g := slot.Geom()
				return style.Of(style.Left(g.X), style.Top(g.Y), style.Width(g.Width), style.MaxHeight(g.MaxHeight))
			})).Role(ui.RoleMenu)
			blockui.MenuSurface(mainCard)
			blockui.ApplyPlacementMotion(mainCard, slot.GeomPeek().Placement)
			mainCard.Children(func() {
				slot.RenderBody()
			})
		}, func(slot *blockui.OverlaySlot) {
			inner := ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(theme.MenuGap))
			inner.OverlayShortcut(0, ui.KeyEscape, closeCtxEsc)
			if !p.State.MoveSubmenuOpen {
				blockui.NavigateMenu(inner, items, &p.State.MenuCursor)
			}
			inner.Children(func() {
				blockui.Scroll(slot.Scroll()).Style(style.Width(style.Fill), style.MaxHeight(blockui.MenuInnerMaxHeight(maxH))).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(theme.MenuGap)).Children(func() {
						for i, it := range items {
							it.HoverScope = "sidebar-ctx-main"
							el := blockui.MenuRow(it, i == p.State.MenuCursor || it.ID == "tree-move-row" && p.State.MoveSubmenuOpen)
							if it.ID == "tree-move-row" {
								el.Draw(func(_ *ui.Painter, r ui.Rect) {
									if r.W > 0 {
										p.State.MoveRowBounds = r
									}
								})
								el.OnHover(func(in bool) {
									if b := el.Bounds(); b.W > 0 {
										p.State.MoveRowBounds = b
									}
									if !in {
										p.State.MoveHoverHold = false
									} else if !p.State.MoveSubmenuOpen && !p.State.MoveHoverHold {
										p.State.MoveSubmenuOpen = true
										p.State.MoveCursor = -1
										blockui.Invalidate()
									}
								})
							} else if !it.Separator {
								el.OnHover(func(in bool) {
									if in && p.State.MoveSubmenuOpen {
										p.State.MoveSubmenuOpen = false
										p.State.MoveCursor = -1
										blockui.Invalidate()
									}
								})
							}
						}
					})
				})
			})
		})

		rowRect := p.State.MoveRowBounds
		if p.State.MoveSubmenuOpen && rowRect.W > 0 {
			renderMovePicker(p, contextPaths, rowRect, menuW, vpW, vpH)
		}
	}
}

func pointInRect(r ui.Rect, x, y float32) bool {
	return r.W > 0 && r.H > 0 && x >= r.X && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H
}

// blankTreeMenuItems lists the context menu for blank sidebar space.
func blankTreeMenuItems(p SidebarProps) []blockui.MenuItemSpec {
	icNote := icons.NotePlus
	icFolder := icons.FolderPlus
	icCopy := icons.Copy
	icFold := icons.FoldAll
	icReveal := icons.FolderReveal
	root := p.ActiveNotebook
	items := []blockui.MenuItemSpec{
		{
			ID:       "blank-new-note",
			Label:    theme.Tr("新建页面", "New Page"),
			Shortcut: blockui.FormatShortcutDisplay(nonEmptyOr(p.ShortcutNewNote, "cmd-n")),
			Icon:     &icNote,
			OnClick: func() {
				p.State.ClosePopups()
				if p.OnNewNote != nil {
					p.OnNewNote()
				}
			},
		},
		{
			ID:       "blank-new-folder",
			Label:    theme.Tr("新建文件夹", "New Folder"),
			Shortcut: blockui.FormatShortcutDisplay(nonEmptyOr(p.ShortcutNewFolder, "cmd-shift-n")),
			Icon:     &icFolder,
			OnClick: func() {
				p.State.ClosePopups()
				if p.OnNewFolder != nil {
					p.OnNewFolder()
				}
			},
		},
	}
	if p.State.HasClipboard() && root != "" {
		items = append(items, blockui.MenuItemSpec{
			ID:       "blank-paste",
			Label:    theme.Tr("粘贴到根目录", "Paste into Root"),
			Shortcut: blockui.FormatShortcutDisplay("cmd-v"),
			Icon:     &icCopy,
			OnClick: func() {
				clip := append([]string(nil), p.State.ClipboardPaths...)
				cut := p.State.ClipboardCut
				p.State.ClosePopups()
				if cut {
					p.State.ClearClipboard()
					sidebarMoveItems(p, clip, root)
				} else {
					sidebarCopyItems(p, clip, root)
				}
			},
		})
	}
	if p.State.HasAnyExpandedDir() {
		items = append(items, blockui.MenuItemSpec{
			ID:    "blank-collapse-all",
			Label: theme.Tr("全部折叠", "Collapse All Folders"),
			Icon:  &icFold,
			OnClick: func() {
				p.State.ClosePopups()
				p.State.CollapseAllDirs()
			},
		})
	}
	items = append(items,
		blockui.MenuItemSpec{Separator: true},
		blockui.MenuItemSpec{
			ID:    "blank-reveal",
			Label: revealFileLabel(),
			Icon:  &icReveal,
			OnClick: func() {
				p.State.ClosePopups()
				if p.OnRevealItem != nil && root != "" {
					p.OnRevealItem(root)
				}
			},
		},
	)
	return items
}

func renderTreeFileBadges(badges []plugins.ResolvedFileBadge, pal theme.Palette) {
	ui.Row().Style(style.Gap(theme.Space4), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		for _, b := range badges {
			badge := b
			toneCol := pal.Accent
			switch badge.Tone {
			case "success":
				toneCol = pal.Success
			case "warning":
				toneCol = pal.Warning
			case "danger":
				toneCol = pal.Danger
			}
			ic := pal.TintedIconColors(toneCol)
			chip := ui.Row().Key("tree-badge-"+badge.PluginID+"-"+badge.BadgeID).
				Style(style.Gap(theme.Space2), style.Align(style.Center), style.NoShrink(true))
			if badge.Tooltip != "" {
				blockui.RichTooltip(chip, blockui.TooltipSpec{
					Placement: blockui.TooltipAbove,
					Rows:      []blockui.TooltipRow{{Trigger: badge.Tooltip}},
				})
			}
			chip.Children(func() {
				pluginui.DrawDuoSpec(badge.Icon, theme.IconInline, ic)
				if badge.Text != "" {
					// TODO(mygo 1.0): .TextColor(toneCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(badge.Text).
						Style(style.Font("monospace"), style.FontSize(theme.FontMeta), style.FixedLineHeight(theme.LineMeta), style.FontWeight(style.Weight(

							theme.WeightMono)), style.TextColor(toneCol), style.SingleLine(true))
				}
			})
		}
	})
}

// sidebarSelectionMatch is the identity the file tree's selection capsule
// shares between rows, so it slides to the newly opened note.
type sidebarSelectionMatch struct{}

type notebookSwitcherSelectionMatch struct{}
