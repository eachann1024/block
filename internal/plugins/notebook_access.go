package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"block/internal/files"
)

// Missing key = legacy access. A present empty list explicitly revokes every
// notebook, including future ones. Only the host writes this file.
type notebookAccess map[string][]string

var errNotebookAccess = errors.New("notebook access denied or expired")

func notebookAccessPath(dir string) string {
	return filepath.Join(dir, "plugins", "notebook-access.json")
}

func loadNotebookAccess(dir string) notebookAccess {
	a := notebookAccess{}
	raw, err := os.ReadFile(notebookAccessPath(dir))
	if errors.Is(err, os.ErrNotExist) {
		return a
	}
	if err != nil || json.Unmarshal(raw, &a) != nil || a == nil {
		return nil
	}
	for k, ids := range a {
		if !pluginIDRe.MatchString(k) || ids == nil {
			return nil
		}
		for _, id := range ids {
			if !files.IsSafeNotebookID(id) {
				return nil
			}
		}
	}
	return a
}

// NotebookAccess returns durable notebook IDs. A nil slice means unrestricted.
func (s *Supervisor) NotebookAccess(plugin string) ([]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.access == nil {
		return []string{}, errNotebookAccess
	}
	return slices.Clone(s.access[plugin]), nil
}

// SetNotebookAccess accepts only the user's registered notebooks. An empty
// non-nil slice revokes all. Invalidate even a busy guest before returning.
func (s *Supervisor) SetNotebookAccess(plugin string, ids []string) error {
	if !s.IsInstalled(plugin) || !pluginIDRe.MatchString(plugin) {
		return errNotebookAccess
	}
	ids = slices.Clone(ids)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if len(ids) > 0 {
		known := map[string]bool{}
		for _, path := range s.Notebooks() {
			if rec, ok := files.LookupSnapshotNotebookIn(s.cfg.AppDataDir, path); ok && rec.IsActive() {
				known[rec.ID] = true
			}
		}
		for _, id := range ids {
			if !known[id] || !files.IsSafeNotebookID(id) {
				return errNotebookAccess
			}
		}
	}
	s.mu.Lock()
	if s.access == nil || s.stopping || s.replacingID == plugin {
		s.mu.Unlock()
		return errNotebookAccess
	}
	if prev := s.access[plugin]; (prev == nil) == (ids == nil) && slices.Equal(prev, ids) {
		s.mu.Unlock()
		return nil
	}
	next := maps.Clone(s.access)
	if ids == nil {
		delete(next, plugin)
	} else {
		next[plugin] = ids
	}
	raw, err := json.Marshal(next)
	path := notebookAccessPath(s.cfg.AppDataDir)
	if err == nil {
		err = os.MkdirAll(filepath.Dir(path), 0700)
	}
	if err == nil {
		err = files.WriteFileAtomic(path, raw, 0600)
	}
	if err != nil {
		s.mu.Unlock()
		return err
	}
	s.access = next
	delete(s.workspaceResidents, plugin)
	s.installEpoch[plugin]++
	s.invalidateLocalWorkLocked()
	rt := s.runtimes[plugin]
	if rt != nil {
		rt.shuttingDown.Store(true)
		rt.closed.Store(true)
		delete(s.runtimes, plugin)
	}
	s.deleteViewsForPluginLocked(plugin)
	s.revokePluginAssets(plugin)
	s.mu.Unlock()
	if rt != nil {
		rt.abort()
	}
	s.closeStageForPlugin(plugin)
	if s.cfg.UI != nil {
		s.cfg.UI.CloseDialog(plugin, "")
	}
	s.notifyChanged()
	s.warmupPluginAsync(plugin)
	return nil
}

// Standalone guests are not in runtimes. Stop their reads and VM calls
// on a scope change, including a revoke immediately followed by a grant.
func (s *Supervisor) invalidateLocalWorkLocked() {
	s.contributionEpoch.Add(1)
	if s.cancelLocalWork != nil {
		s.cancelLocalWork()
		s.localWork, s.cancelLocalWork = nil, nil
	}
}

func (s *Supervisor) localWorkContext(parent context.Context, rev uint64) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping || s.ContributionRevision() != rev {
		cancel()
		return ctx, cancel
	}
	if s.localWork == nil {
		s.localWork, s.cancelLocalWork = context.WithCancel(context.Background())
	}
	stop := context.AfterFunc(s.localWork, cancel)
	return ctx, func() { stop(); cancel() }
}

// Runtime scopes are immutable. The registration snapshot supplies IDs, never
// plugin input. Recheck the live directory identity on the worker, not in paint.
type notebookScope struct {
	host  *Supervisor
	ids   []string
	epoch uint64
}

func (sc *notebookScope) selected(root string) bool {
	return slices.Contains(sc.ids, sc.host.NotebookID(root))
}

func (sc *notebookScope) infos() []NotebookInfo {
	if len(sc.ids) == 0 || sc.host.notebookEpoch.Load() != sc.epoch {
		return nil
	}
	roots := sc.host.Notebooks()
	selected := make([]string, 0, len(sc.ids))
	for _, root := range roots {
		if sc.selected(root) && !sc.containsDeniedChild(root, roots) {
			selected = append(selected, root)
		}
	}
	return slices.DeleteFunc(sc.host.notebookInfos(selected), func(nb NotebookInfo) bool {
		return !nb.IdentityVerified || !slices.Contains(sc.ids, nb.ID)
	})
}

// A recursive listing of a parent must not expose an unselected child.
func (sc *notebookScope) containsDeniedChild(root string, roots []string) bool {
	for _, other := range roots {
		if _, inside := pathWithinDir(other, root); inside && !sc.selected(other) {
			return true
		}
	}
	return false
}

func (sc *notebookScope) allows(root string) bool {
	if sc == nil {
		return true
	}
	if root == "" || sc.host.notebookEpoch.Load() != sc.epoch || !sc.selected(root) {
		return false
	}
	roots := sc.host.Notebooks()
	root = filepath.Clean(root)
	if !slices.Contains(roots, root) || sc.containsDeniedChild(root, roots) {
		return false
	}
	infos := sc.host.notebookInfos([]string{root})
	return len(infos) == 1 && infos[0].IdentityVerified && slices.Contains(sc.ids, infos[0].ID)
}

// Broader picker/Downloads grants cannot re-authorize a denied notebook.
// Unrelated grants stay intact and become usable again after restoring access.
func (sc *notebookScope) permitsPath(path string) bool {
	if sc == nil {
		return true
	}
	target, err := resolveCanonicalPath(path)
	if err != nil {
		return false
	}
	target = resolveActualPath(target)
	for _, root := range sc.host.Notebooks() {
		canonical, err := resolveCanonicalPath(root)
		if err != nil {
			canonical = root
		}
		resolved := resolveActualPath(canonical)
		_, below := pathWithinDir(target, resolved)
		_, above := pathWithinDir(resolved, target)
		if (below || above) && !sc.allows(root) {
			return false
		}
	}
	return true
}

func (rt *Runtime) accessExpired() bool {
	sc := rt.cfg.scope
	return rt.closed.Load() || sc != nil && sc.host.notebookEpoch.Load() != sc.epoch || rt.cfg.searchExpired != nil && rt.cfg.searchExpired()
}

func (rt *Runtime) currentNotebookAllowed() bool {
	sc := rt.cfg.scope
	if sc == nil {
		return true
	}
	root := sc.host.NotebookRoot()
	if rt.notebookRoot() != root || !sc.allows(root) {
		return false
	}
	// A tab can point at a file from a different notebook.
	if path := sc.host.rawActiveNote(); filepath.IsAbs(path) {
		if _, inside := pathWithinDir(path, root); !inside || !sc.permitsPath(path) {
			return false
		}
	}
	return sc.host.NotebookRoot() == root
}

func notebookContextMethod(method string) bool {
	return method == "host.ui.open_panel" || method == "host.ui.toggle_panel" || strings.HasPrefix(method, "host.commands.") || method == "host.notes.active" || strings.HasPrefix(method, "host.editor.") ||
		strings.HasPrefix(method, "host.table.") || strings.HasPrefix(method, "host.mindmap.") ||
		strings.HasPrefix(method, "host.workspace.")
}

// NotebookID reads the registry snapshot without disk probes on the UI thread.
func (s *Supervisor) NotebookID(path string) string {
	for _, rec := range files.SnapshotNotebooksIn(s.cfg.AppDataDir) {
		if rec.Path == filepath.Clean(path) {
			return rec.ID
		}
	}
	return ""
}

// PluginNotebookAllowed is for host-originated deliveries outside Runtime.
// Call on a worker before handing notebook data to an extension.
func (s *Supervisor) PluginNotebookAllowed(plugin, root string) bool {
	if s == nil || !s.IsPluginEnabled(plugin) {
		return false
	}
	ids, err := s.NotebookAccess(plugin)
	if err != nil {
		return false
	}
	if ids == nil {
		return true
	}
	return (&notebookScope{host: s, ids: ids, epoch: s.notebookEpoch.Load()}).allows(root)
}

// PanelCurrent keeps hidden dock tabs bound to the original window scope.
func (s *Supervisor) PanelCurrent(plugin string) func() bool {
	s.mu.RLock()
	grant, epoch := s.installEpoch[plugin], s.notebookEpoch.Load()
	s.mu.RUnlock()
	return func() bool {
		s.mu.RLock()
		defer s.mu.RUnlock()
		return !s.stopping && grant == s.installEpoch[plugin] && epoch == s.notebookEpoch.Load()
	}
}

// BindFileAccess pins an open viewer to this grant. Old pages must not regain
// access when a later user decision gives a new page permission.
func (s *Supervisor) BindFileAccess(plugin, path string) (allowed, current func() bool) {
	if s == nil {
		deny := func() bool { return false }
		return deny, deny
	}
	s.mu.RLock()
	version := s.installEpoch[plugin]
	ids, restricted := s.access[plugin]
	restricted = restricted || s.access == nil
	s.mu.RUnlock()
	epoch := s.notebookEpoch.Load()
	current = func() bool {
		s.mu.RLock()
		defer s.mu.RUnlock()
		return !s.stopping && s.installEpoch[plugin] == version && (!restricted || s.notebookEpoch.Load() == epoch)
	}
	if !restricted {
		return current, current
	}
	sc := notebookScope{host: s, ids: ids, epoch: epoch}
	return func() bool { return current() && sc.permitsPath(path) && current() }, current
}

// Read only the registry snapshot while building menus and view state.
// Actual notebook data is checked again on the delivery worker.
func (s *Supervisor) notebookSelectedLocked(plugin, root, path string) bool {
	ids, restricted := s.access[plugin]
	if s.access == nil || !restricted {
		return s.access != nil
	}
	if root == "" || !slices.Contains(ids, s.NotebookID(root)) {
		return false
	}
	if _, inside := pathWithinDir(filepath.Clean(path), filepath.Clean(root)); path != "" && !inside {
		return false
	}
	for _, rec := range files.SnapshotNotebooksIn(s.cfg.AppDataDir) {
		if _, inside := pathWithinDir(rec.Path, root); inside && rec.IsActive() && !slices.Contains(ids, rec.ID) {
			return false
		}
	}
	return true
}

func (s *Supervisor) activeNoteSelected(plugin string) bool {
	root, path := s.NotebookRoot(), s.rawActiveNote()
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.notebookSelectedLocked(plugin, root, path)
}

// Background shares and saves belong to their source note even if a
// different notebook is now in front. A file picker grant is insufficient.
func (sc *notebookScope) allowsNote(path string) bool {
	if sc == nil {
		return true
	}
	root, _, ok := sc.host.resolveNotebookTarget("", path)
	return ok && sc.allows(root) && sc.permitsPath(path)
}

func (sc *notebookScope) permitsCommandFiles(cc CommandContext) bool {
	if cc.File != "" && !sc.permitsPath(cc.File) {
		return false
	}
	for _, path := range cc.Files {
		if !sc.permitsPath(path) {
			return false
		}
	}
	return true
}

func (s *Supervisor) acceptPickedPath(key viewKey, view *PluginViewState, path string) bool {
	allowed, _ := s.BindFileAccess(key.pluginID, path)
	if !allowed() {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.views[key] == view
}
