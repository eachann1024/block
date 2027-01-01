package app

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"block/internal/files"
	"block/internal/plugins"
	"block/internal/theme"
	"github.com/egoist/mygo"
)

// Owned by one Workspace under w.mu. IDs follow a rename, but never a
// close/reopen, another window or a return to a previous notebook.
type pluginTabState struct {
	window, scope, root, active string
	ids                         map[string]string
}

func (t *pluginTabState) rebase(from, to string) {
	if t.root == from {
		t.root = to
	}
	for p, id := range t.ids {
		if next, ok := rebasePath(p, from, to); ok && next != p {
			delete(t.ids, p)
			t.ids[next] = id
		}
	}
}

func (w *Workspace) syncPluginTabs(switched bool) {
	sup := w.Plugins()
	if sup == nil {
		return
	}
	w.mu.Lock()
	state := &w.workspaceTabs
	if state.window == "" {
		state.window = rand.Text()
	}
	reset := state.ids == nil || switched || state.root != w.state.Folder
	if reset {
		state.root, state.scope, state.active = w.state.Folder, rand.Text(), ""
		state.ids = make(map[string]string)
		w.workspaceLayout = nil
	}
	var events []plugins.WorkspaceEvent
	emit := func(name, tab string) {
		events = append(events, plugins.WorkspaceEvent{Event: name, Window: state.window, Scope: state.scope, Tab: tab})
	}
	if switched {
		emit("notebook.switched", "")
	}
	current := make(map[string]string, len(w.state.OpenTabs))
	for _, path := range w.state.OpenTabs {
		checkPath := path
		if w.draftTabs[path] {
			checkPath = filepath.Join(filepath.Dir(path), "draft.md")
		}
		if !plugins.WorkspaceLocal(state.root, notebookRel(state.root, checkPath), w.state.Notebooks) {
			continue
		}
		id := state.ids[path]
		if id == "" {
			id = rand.Text()
		}
		current[path] = id
	}
	for path, id := range state.ids {
		if current[path] == "" {
			emit("tab.closed", id)
		}
	}
	state.ids = current
	if active := current[w.state.ActiveTab]; active != state.active || switched {
		state.active = active
		if !reset || switched {
			emit("tab.active_changed", active)
		}
	}
	w.mu.Unlock()
	for _, event := range events {
		sup.EmitScopedWorkspaceEvent(event)
	}
}

func (w *Workspace) emitWorkspaceMoves(source string, moved []files.MovedPath) {
	sup := w.Plugins()
	if sup == nil || len(moved) == 0 {
		return
	}
	w.mu.RLock()
	t := w.workspaceTabs
	w.mu.RUnlock()
	event := plugins.WorkspaceEvent{Event: "workspace.moved", Window: t.window, Scope: t.scope, Source: source, Batch: rand.Text()}
	for _, m := range moved {
		old, next := notebookRel(t.root, m.OldPath), notebookRel(t.root, m.NewPath)
		if old != "" && next != "" && old != next {
			event.Moves = append(event.Moves, plugins.WorkspaceMove{Old: old, New: next, Folder: m.IsDir})
		}
	}
	if len(event.Moves) > 0 {
		sup.EmitScopedWorkspaceEvent(event)
	}
}

func (h *pluginHostUI) workspaceAction(root string, allowed func() bool, run func(*Workspace) error) error {
	var result error
	if err := h.onMainWait(func() {
		w := h.w
		if !allowed() || mygo.App.IsReady() && w.Window() == nil || root != w.ActiveNotebook() || !h.pluginWorkspaceAvailable() || w.sidebarUI.RenamingNewItem {
			result = plugins.ErrSystemCanceled
			return
		}
		if sess := w.ActiveSession(); sess != nil && (sess.HasMindMapFullscreen() || sess.MindMapBlocksPluginCommands()) {
			result = plugins.ErrSystemCanceled
			return
		}
		result = run(w)
	}); err != nil {
		return err
	}
	return result
}

func (h *pluginHostUI) WorkspaceTabs(root string, allowed func() bool) (plugins.WorkspaceTabs, error) {
	var snapshot plugins.WorkspaceTabs
	err := h.onMainWait(func() {
		if !allowed() {
			return
		}
		w := h.w
		w.mu.RLock()
		defer w.mu.RUnlock()
		t := w.workspaceTabs
		if t.root != root || w.state.Folder != root {
			return
		}
		snapshot = plugins.WorkspaceTabs{Window: t.window, Scope: t.scope, Tabs: []plugins.WorkspaceTab{}}
		for _, p := range w.state.OpenTabs {
			if id := t.ids[p]; id != "" {
				snapshot.Tabs = append(snapshot.Tabs, plugins.WorkspaceTab{ID: id, Path: notebookRel(root, p), Draft: w.draftTabs[p], Active: p == w.state.ActiveTab})
			}
		}
	})
	if err != nil || snapshot.Scope == "" {
		return plugins.WorkspaceTabs{}, plugins.ErrSystemCanceled
	}
	return snapshot, nil
}

func (h *pluginHostUI) ActivateWorkspaceTab(root, scope, id string, allowed func() bool) error {
	return h.workspaceAction(root, allowed, func(w *Workspace) error {
		w.mu.RLock()
		var path string
		if t := w.workspaceTabs; t.scope == scope && t.root == root {
			for _, p := range w.state.OpenTabs {
				if t.ids[p] == id {
					path = p
					break
				}
			}
		}
		draft := w.draftTabs[path]
		w.mu.RUnlock()
		if path == "" || !draft && !plugins.WorkspaceTargetAvailable(root, notebookRel(root, path), w.Notebooks()) {
			return plugins.ErrSystemCanceled
		}
		// Preserve even a blank draft if loading or settling changes the tab set.
		return w.openNoteInternal(path, true, true, 0)
	})
}

// The preset is an in-memory override. The user's saved layout remains the
// fallback through repeated requests, resizing and plugin removal.
func (w *Workspace) resolveWorkspaceLayoutLocked(in ShellInput) ShellLayout {
	out := ResolveShellLayout(in)
	if preset := w.workspaceLayout; preset != nil && !in.InSettings {
		out.ShowOutline = out.ShowOutline && preset.Outline && out.MainWidth >= NoteFloor
	}
	return out
}

func (w *Workspace) restoreLayoutAction() func() {
	w.mu.RLock()
	preset := w.workspaceLayout
	w.mu.RUnlock()
	if preset == nil {
		return nil
	}
	return func() {
		w.mu.Lock()
		if w.workspaceLayout == preset {
			w.workspaceLayout = nil
		}
		w.mu.Unlock()
		w.RequestRedraw()
	}
}

func (h *pluginHostUI) RequestWorkspaceLayout(root string, preset *plugins.WorkspaceLayout, allowed func() bool) (plugins.WorkspaceLayout, error) {
	var result plugins.WorkspaceLayout
	err := h.workspaceAction(root, allowed, func(w *Workspace) error {
		w.mu.Lock()
		w.workspaceLayout = preset
		in := w.shellInputLocked(w.effectiveViewportWidthLocked(0))
		resolved := w.resolveWorkspaceLayoutLocked(in)
		w.mu.Unlock()
		result = plugins.WorkspaceLayout{Sidebar: resolved.SidebarDocked || resolved.SidebarDrawer, Outline: resolved.ShowOutline}
		w.RequestRedraw()
		return nil
	})
	return result, err
}

func sidebarSnapshot(root string, paths []string, item plugins.ResolvedMenuItem) ([]plugins.SidebarItem, bool) {
	if len(paths) < 2 || len(paths) > 256 {
		return nil, false
	}
	selected := make([]plugins.SidebarItem, 0, len(paths))
	for _, path := range paths {
		rel := notebookRel(root, path)
		info, err := os.Lstat(path)
		if rel == "" || err != nil || (info.IsDir() && !item.OnFolder) || (!info.IsDir() && !item.OnNote) {
			return nil, false
		}
		selected = append(selected, plugins.SidebarItem{Path: rel, Folder: info.IsDir(), Info: info})
	}
	return selected, true
}

type pluginMovePreview struct {
	plugin, root, dst string
	dir               os.FileInfo
	sources           map[string]os.FileInfo
	paths             []string
	allowed           func() bool
}

func (p *pluginMovePreview) valid(path string) bool {
	if !p.allowed() {
		return false
	}
	dir, err := os.Lstat(p.dst)
	if err != nil || !os.SameFile(dir, p.dir) {
		return false
	}
	info, err := os.Lstat(path)
	old := p.sources[path]
	return err == nil && old != nil && os.SameFile(info, old) && info.Mode().IsRegular() && info.Size() == old.Size() && info.ModTime().Equal(old.ModTime())
}

func (w *Workspace) previewWorkspaceMove(root, plugin, dest string, selected []plugins.SidebarItem, allowed func() bool) (*pluginMovePreview, string, error) {
	dst := filepath.Join(root, filepath.FromSlash(dest))
	dir, err := os.Lstat(dst)
	if err != nil || !dir.IsDir() || !allowed() {
		return nil, "", plugins.ErrSystemCanceled
	}
	if dst != root {
		if entry := findFileEntryByPath(w.Entries(), dst); entry == nil || !entry.IsDir {
			return nil, "", plugins.ErrSystemCanceled
		}
	}
	p := &pluginMovePreview{plugin: plugin, root: root, dst: dst, dir: dir, sources: make(map[string]os.FileInfo), allowed: allowed}
	names := map[string]bool{}
	var detail strings.Builder
	fmt.Fprintf(&detail, "%s → %s\n", plugin, strconv.Quote(dest))
	for _, item := range selected {
		path := filepath.Join(root, filepath.FromSlash(item.Path))
		name := filepath.Base(path)
		p.sources[path] = item.Info
		if !p.valid(path) || !plugins.WorkspaceTargetAvailable(root, item.Path, w.Notebooks()) || w.isNoteEditorDirty(path) || w.HasActiveCollab(path) {
			return nil, "", plugins.ErrSystemCanceled
		}
		if _, err := os.Lstat(filepath.Join(dst, name)); !errors.Is(err, os.ErrNotExist) || names[strings.ToLower(name)] {
			return nil, "", os.ErrExist
		}
		names[strings.ToLower(name)] = true
		p.paths = append(p.paths, path)
		fmt.Fprintf(&detail, "\n%s", strconv.Quote(item.Path))
	}
	return p, detail.String(), nil
}

func (h *pluginHostUI) ConfirmWorkspaceMove(root, plugin, dest string, selected []plugins.SidebarItem, allowed func() bool) (int, error) {
	if !mygo.App.IsReady() {
		return 0, plugins.ErrSystemUnavailable
	}
	var preview *pluginMovePreview
	var detail string
	if err := h.workspaceAction(root, allowed, func(w *Workspace) error {
		var err error
		preview, detail, err = w.previewWorkspaceMove(root, plugin, dest, selected, allowed)
		return err
	}); err != nil {
		return 0, err
	}
	result, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: h.w.Window(), Type: mygo.MessageWarning, Title: theme.Tr("预览移动", "Preview move"),
		Message: fmt.Sprintf(theme.Tr("移动这 %d 篇笔记并更新链接？", "Move these %d notes and update links?"), len(selected)),
		Detail:  detail, Buttons: []string{theme.Tr("移动", "Move"), theme.Tr("取消", "Cancel")}, DefaultButton: 1, CancelButton: 1,
	})
	if err != nil || result.Button != 0 {
		return 0, plugins.ErrSystemCanceled
	}
	var moved []string
	err = h.workspaceAction(root, allowed, func(w *Workspace) error {
		current, _, err := w.previewWorkspaceMove(root, plugin, dest, selected, allowed)
		if err != nil || !os.SameFile(current.dir, preview.dir) || !slices.Equal(current.paths, preview.paths) {
			return plugins.ErrSystemCanceled
		}
		moved, err = w.moveWorkspaceBatch(preview.paths, preview.dst, nil, preview)
		return err
	})
	return len(moved), err
}
