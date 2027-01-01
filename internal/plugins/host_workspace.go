package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"block/internal/files"
)

// The command owns the originals. No plugin-supplied list is ever used as
// move input, even if the plugin mutates its copy of the JSON context.
type SidebarItem struct {
	Path   string      `json:"path"`
	Folder bool        `json:"folder"`
	Info   os.FileInfo `json:"-"`
}

type WorkspaceTab struct {
	ID     string `json:"id"`
	Active bool   `json:"active"`
	Draft  bool   `json:"draft"`
	Path   string `json:"path,omitempty"`
}

type WorkspaceTabs struct {
	Window string         `json:"window_id"`
	Scope  string         `json:"scope_id"`
	Tabs   []WorkspaceTab `json:"tabs"`
}

type WorkspaceLayout struct {
	Sidebar bool `json:"sidebar"`
	Outline bool `json:"outline"`
}

type WorkspaceMove struct {
	Old    string `json:"old_path"`
	New    string `json:"new_path"`
	Folder bool   `json:"folder"`
}

type workspaceHost interface {
	WorkspaceTabs(root string, allowed func() bool) (WorkspaceTabs, error)
	ActivateWorkspaceTab(root, scope, id string, allowed func() bool) error
	RequestWorkspaceLayout(root string, layout *WorkspaceLayout, allowed func() bool) (WorkspaceLayout, error)
	ConfirmWorkspaceMove(root, plugin, dest string, selected []SidebarItem, allowed func() bool) (int, error)
}

// WorkspaceLocal excludes hidden entries and separately registered nested notebooks.
func WorkspaceLocal(root, rel string, notebooks []string) bool {
	if root == "" || rel == "" || rel == "." || !filepath.IsLocal(filepath.FromSlash(rel)) || strings.ContainsAny(rel, ":\\\x00\r\n") {
		return false
	}
	for part := range strings.SplitSeq(rel, "/") {
		if part == "" || strings.HasPrefix(part, ".") {
			return false
		}
	}
	abs := filepath.Join(root, filepath.FromSlash(rel))
	for _, nb := range notebooks {
		if sub, e := filepath.Rel(root, nb); e == nil && sub != "." && filepath.IsLocal(sub) {
			if p, e := filepath.Rel(nb, abs); e == nil && filepath.IsLocal(p) {
				return false
			}
		}
	}
	return true
}

func workspaceItem(root, rel string, notebooks []string) (os.FileInfo, error) {
	if WorkspaceLocal(root, rel, notebooks) {
		if path, err := validatedSystemPath(root, rel, false); err == nil {
			return os.Lstat(path)
		}
	}
	return nil, ErrSystemCanceled
}

func (rt *Runtime) validSidebarSelection(root string, items []SidebarItem) bool {
	if !rt.manifest.HasPermission(PermNotesRead) || len(items) < 2 || len(items) > 256 {
		return false
	}
	if _, err := rt.resolveNotebookRoot(root); err != nil || root == "" || !rt.currentNotebookAllowed() {
		return false
	}
	notebooks := rt.knownNotebooks()
	if rt.cfg.scope != nil {
		notebooks = rt.cfg.scope.host.Notebooks()
	}
	for _, item := range items {
		info, err := workspaceItem(root, item.Path, notebooks)
		if err != nil || item.Info == nil || !os.SameFile(item.Info, info) || item.Folder != info.IsDir() ||
			(!item.Folder && !files.IsMarkdown(item.Path) && !rt.manifest.HasPermission(PermNotesPath)) {
			return false
		}
	}
	return true
}

func (s *Supervisor) dispatchWorkspaceMethod(rt *Runtime, method string, params json.RawMessage, action *systemAction) (any, *rpcError) {
	host, ok := s.cfg.UI.(workspaceHost)
	if !ok {
		return nil, rpcErr(-32005, "workspace unavailable")
	}
	read := method == "host.workspace.tabs"
	root, epoch := s.NotebookRoot(), s.notebookEpoch.Load()
	current := s.systemInteractiveAllowed(rt, action, !read)
	allowed := func() bool {
		if root == "" || root != s.NotebookRoot() || epoch != s.notebookEpoch.Load() || !current() {
			return false
		}
		_, err := rt.resolveNotebookRoot(root)
		return err == nil && rt.currentNotebookAllowed()
	}
	if !allowed() {
		return nil, rpcErr(-32007, "workspace action unavailable or expired")
	}
	invalid := rpcErr(-32602, "invalid workspace parameters")
	failed := rpcErr(-32006, "workspace changed or operation unavailable")
	switch method {
	case "host.workspace.tabs":
		if !rt.manifest.HasPermission(PermEventsUI) {
			return nil, missingPerm(PermEventsUI)
		}
		var p struct{}
		if decodeStrictCryptoParams(params, &p) != nil {
			return nil, invalid
		}
		result, err := host.WorkspaceTabs(root, allowed)
		if err != nil || !allowed() {
			return nil, failed
		}
		notebooks := s.Notebooks()
		for i, t := range result.Tabs {
			if t.Draft || !(rt.manifest.HasPermission(PermNotesPath) || (files.IsMarkdown(t.Path) && rt.manifest.HasPermission(PermNotesRead))) {
				result.Tabs[i].Path = ""
			} else if _, err := workspaceItem(root, t.Path, notebooks); err != nil {
				result.Tabs[i].Path = ""
			}
		}
		if !allowed() {
			return nil, failed
		}
		return result, nil
	case "host.workspace.activate_tab":
		if !rt.manifest.HasPermission(PermCommandsExecute) {
			return nil, missingPerm(PermCommandsExecute)
		}
		var p struct {
			Scope string `json:"scope_id"`
			ID    string `json:"tab_id"`
		}
		if decodeStrictCryptoParams(params, &p) != nil || p.Scope == "" || p.ID == "" {
			return nil, invalid
		}
		if host.ActivateWorkspaceTab(root, p.Scope, p.ID, allowed) != nil {
			return nil, failed
		}
		return map[string]bool{"ok": true}, nil
	case "host.workspace.request_layout":
		if !rt.manifest.HasPermission(PermCommandsExecute) {
			return nil, missingPerm(PermCommandsExecute)
		}
		var p struct {
			Sidebar *bool `json:"sidebar"`
			Outline *bool `json:"outline"`
			Restore bool  `json:"restore"`
		}
		if decodeStrictCryptoParams(params, &p) != nil {
			return nil, invalid
		}
		var layout *WorkspaceLayout
		if p.Restore {
			if p.Sidebar != nil || p.Outline != nil {
				return nil, invalid
			}
		} else {
			if p.Sidebar == nil || p.Outline == nil {
				return nil, invalid
			}
			layout = &WorkspaceLayout{*p.Sidebar, *p.Outline}
		}
		result, err := host.RequestWorkspaceLayout(root, layout, allowed)
		if err != nil {
			return nil, failed
		}
		return result, nil
	case "host.workspace.move_selection":
		if !rt.manifest.HasPermission(PermNotesRead) {
			return nil, missingPerm(PermNotesRead)
		}
		if !rt.manifest.HasPermission(PermNotesWrite) {
			return nil, missingPerm(PermNotesWrite)
		}
		var p struct {
			Destination string `json:"destination"`
		}
		if decodeStrictCryptoParams(params, &p) != nil || len(action.sidebar) > 32 || !rt.validSidebarSelection(root, action.sidebar) {
			return nil, invalid
		}
		for _, item := range action.sidebar {
			if item.Folder || !files.IsMarkdown(item.Path) {
				return nil, invalid
			}
		}
		valid := func() bool {
			if !allowed() {
				return false
			}
			if p.Destination == "." {
				return true
			}
			info, err := workspaceItem(root, p.Destination, s.Notebooks())
			return err == nil && info.IsDir()
		}
		if !valid() {
			return nil, invalid
		}
		n, err := host.ConfirmWorkspaceMove(root, rt.manifest.ID, p.Destination, action.sidebar, valid)
		if errors.Is(err, ErrSystemCanceled) && n == 0 {
			return map[string]any{"moved": 0, "cancelled": true}, nil
		}
		if err != nil && n == 0 {
			return nil, failed
		}
		return map[string]any{"moved": n, "cancelled": false, "partial": err != nil}, nil
	}
	return nil, invalid
}

// Only existing subscribers follow a switch. A restricted subscriber needs
// a fresh runtime because the previous one was stopped at the switch.
// Keep host-only scope metadata outside the JSON sent to the runtime.
type WorkspaceEvent struct {
	Event, Window, Scope, Tab, Batch, Source string
	Moves                                    []WorkspaceMove
}

type workspaceDelivery struct {
	WorkspaceEvent
	runtime   *Runtime
	plugin    string
	grant     uint64
	root      string
	epoch     uint64
	timestamp string
}

func (s *Supervisor) EmitScopedWorkspaceEvent(event WorkspaceEvent) {
	root, epoch := s.NotebookRoot(), s.notebookEpoch.Load()
	stamp := time.Now().UTC().Format(time.RFC3339Nano)
	var deliveries []workspaceDelivery
	s.mu.Lock()
	add := func(id string, rt *Runtime) {
		deliveries = append(deliveries, workspaceDelivery{event, rt, id, s.installEpoch[id], root, epoch, stamp})
	}
	for id, rt := range s.runtimes {
		if id == event.Source || rt == nil || !rt.initialized.Load() || rt.closed.Load() || !rt.manifest.HasPermission(PermEventsUI) {
			continue
		}
		add(id, rt)
		delete(s.workspaceResidents, id)
	}
	if event.Event == "notebook.switched" || event.Event == "tab.active_changed" {
		for id, grant := range s.workspaceResidents {
			if grant != s.installEpoch[id] {
				delete(s.workspaceResidents, id)
			} else if s.notebookSelectedLocked(id, root, root) {
				add(id, nil)
			}
		}
	}
	s.mu.Unlock()
	for _, delivery := range deliveries {
		s.queueOrderedSystemEvent(delivery.plugin, map[string]any{"workspaceDelivery": delivery})
	}
}

func (s *Supervisor) deliverWorkspaceEvent(d workspaceDelivery) {
	rt := d.runtime
	current := func() bool {
		s.mu.RLock()
		defer s.mu.RUnlock()
		return s.installEpoch[d.plugin] == d.grant && d.epoch == s.notebookEpoch.Load()
	}
	if !current() || d.root != s.NotebookRoot() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if rt == nil {
		if !s.PluginNotebookAllowed(d.plugin, d.root) || !current() {
			return
		}
		var err error
		rt, err = s.ensureRuntime(ctx, d.plugin, d.root)
		if err != nil || !rt.manifest.HasPermission(PermEventsUI) {
			return
		}
	}
	valid := func() bool {
		return current() && d.root == s.NotebookRoot() &&
			s.systemInteractiveAllowed(rt, nil, false)() && rt.currentNotebookAllowed()
	}
	if !valid() {
		return
	}
	if d.root != "" {
		if _, err := rt.resolveNotebookRoot(d.root); err != nil {
			return
		}
	}
	params := map[string]any{"event": d.Event, "window_id": d.Window, "scope_id": d.Scope, "timestamp": d.timestamp}
	switch d.Event {
	case "tab.active_changed", "tab.closed":
		params["tab_id"] = d.Tab
	case "workspace.moved":
		if !rt.manifest.HasPermission(PermNotesRead) {
			return
		}
		notebooks := s.Notebooks()
		var moves []WorkspaceMove
		for _, m := range d.Moves {
			if !WorkspaceLocal(d.root, m.Old, notebooks) || !WorkspaceLocal(d.root, m.New, notebooks) {
				continue
			}
			if !m.Folder && !files.IsMarkdown(m.New) && !rt.manifest.HasPermission(PermNotesPath) {
				continue
			}
			moves = append(moves, m)
		}
		if len(moves) == 0 {
			return
		}
		params["batch_id"], params["moves"], params["end"] = d.Batch, moves, true
		params["source"] = "user"
		if d.Source != "" {
			params["source"] = "plugin"
		}
	}
	var res struct {
		Handled bool `json:"handled"`
	}
	if valid() {
		_ = rt.call(ctx, "plugin.event", params, &res)
	}
}

// WorkspaceTargetAvailable validates a visible file before the UI reuses it.
func WorkspaceTargetAvailable(root, rel string, notebooks []string) bool {
	info, err := workspaceItem(root, rel, notebooks)
	return err == nil && info.Mode().IsRegular()
}
