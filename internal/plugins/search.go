package plugins

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"block/internal/files"
	"block/internal/model"
	"block/internal/theme"
)

const searchSourceLimit = 20

type SearchSourceContrib struct {
	ID         string        `json:"id"`
	Title      LocalizedText `json:"title"`
	Extensions []string      `json:"extensions,omitempty"`
}

func (c SearchSourceContrib) permission() Permission {
	if len(c.Extensions) > 0 {
		return PermSearchFiles
	}
	return PermNotesRead
}

func (c SearchSourceContrib) validate(m *Manifest) error {
	if len(c.Title.En) > 160 || len(c.Title.Zh) > 160 {
		return fmt.Errorf("search source %q title exceeds 160 bytes", c.ID)
	}
	if !m.HasDeclaredPermission(c.permission()) {
		return fmt.Errorf("contributes.search_sources %q requires %q", c.ID, c.permission())
	}
	for i, ext := range c.Extensions {
		switch ext {
		case "pdf", "png", "jpg", "jpeg", "webp":
		default:
			return fmt.Errorf("unsupported search attachment extension %q", ext)
		}
		if slices.Contains(c.Extensions[:i], ext) {
			return fmt.Errorf("duplicate search extension %q", ext)
		}
	}
	return nil
}

// A source is bound to the installation and notebook that the user saw in
// the picker. Even disabling and re-enabling the same version ends consent.
type SearchSource struct {
	Key, Label              string
	supervisor              *Supervisor
	app                     InstalledApp
	source                  SearchSourceContrib
	root                    string
	notebooks               []string
	revision, notebookEpoch uint64
}

func (s *Supervisor) SearchSources() []SearchSource {
	if s == nil {
		return nil
	}
	revision, epoch := s.ContributionRevision(), s.notebookEpoch.Load()
	root, loc := s.NotebookRoot(), s.Locale()
	if !filepath.IsAbs(root) || theme.IsSearchFolderIgnored(root) {
		return nil
	}
	notebooks := s.Notebooks()
	var out []SearchSource
	for _, app := range s.enabledContribs(func(c *Contributes) bool { return len(c.SearchSources) > 0 }) {
		for _, src := range app.Manifest.Contributes.SearchSources {
			label := src.Title.Resolve(loc) + " (" + app.Manifest.Name.Resolve(loc) + ")"
			if len(src.Extensions) > 0 {
				label = theme.Tr("附件 ", "Files ") + strings.ToUpper(strings.Join(src.Extensions, ", ")) + " / " + label
			}
			x := SearchSource{
				Key: app.Manifest.ID + "/" + src.ID, Label: label, supervisor: s,
				app: app, source: src, root: root, notebooks: notebooks, revision: revision, notebookEpoch: epoch,
			}
			if x.Valid() {
				out = append(out, x)
			}
		}
	}
	return out
}

func (x SearchSource) Valid() bool {
	s := x.supervisor
	if s == nil || s.ContributionRevision() != x.revision || s.notebookEpoch.Load() != x.notebookEpoch || s.NotebookRoot() != x.root || !slices.Equal(x.notebooks, s.Notebooks()) || theme.IsSearchFolderIgnored(x.root) {
		return false
	}
	id := x.app.Manifest.ID
	if !s.PluginHasPermission(id, x.source.permission()) || s.hidden(id, "search_sources", x.source.ID) {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.stopping || s.replacingID == id || !s.notebookSelectedLocked(id, x.root, x.root) {
		return false
	}
	for _, a := range s.installed {
		if a.Manifest.ID != id {
			continue
		}
		if !a.Enabled || a.NeedsUpdate || a.InstallDir != x.app.InstallDir || !a.InstalledAt.Equal(x.app.InstalledAt) || a.Manifest.Contributes == nil {
			return false
		}
		return slices.ContainsFunc(a.Manifest.Contributes.SearchSources, func(src SearchSourceContrib) bool {
			return src.ID == x.source.ID && slices.Equal(src.Extensions, x.source.Extensions)
		})
	}
	return false
}

func (x SearchSource) local(rel string) bool {
	return WorkspaceLocal(x.root, rel, x.notebooks)
}

func (x SearchSource) allowed() bool {
	return x.Valid() && x.supervisor.PluginNotebookAllowed(x.app.Manifest.ID, x.root) && x.Valid()
}

// A separate read-only sandbox keeps cancellation away from the plugin's
// foreground actions. Even a network-capable plugin cannot forward a query.
func (x SearchSource) start(ctx context.Context) (*Runtime, error) {
	if ctx.Err() != nil || !x.allowed() {
		return nil, context.Canceled
	}
	s := x.supervisor
	cfg := HostConfig{PluginDir: x.app.InstallDir, DataDir: x.app.DataDir, LocalDev: x.app.Dev || hasLocalTrackMarker(x.app.InstallDir),
		Locale: s.Locale(), HostVersion: s.cfg.HostVersion, wasmEngine: s.wasmEngine}
	if len(x.source.Extensions) == 0 {
		cfg.NotebookRoot = x.root
	}
	cfg.searchLocal = x.local
	cfg.searchExpired = func() bool {
		return ctx.Err() != nil || s.ContributionRevision() != x.revision || s.notebookEpoch.Load() != x.notebookEpoch
	}
	cfg.accessValid = func() bool { return ctx.Err() == nil && x.allowed() }
	cfg.searchReadAllowed = func(method string) bool {
		return ctx.Err() == nil && x.Valid() && len(x.source.Extensions) == 0 &&
			(method == "host.storage.get" || method == "host.notes.list" || method == "host.notes.read")
	}
	rt, err := StartRuntime(ctx, x.app.Manifest, cfg)
	if err != nil {
		return nil, err
	}
	if err = rt.Initialize(ctx); err != nil {
		rt.abort()
		return nil, err
	}
	return rt, nil
}

func openSearchNotebook(path string) (*os.Root, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || files.IsSymlinkOrReparseInfo(info) {
		return nil, ErrNotebookRootMismatch
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	actual, err := root.Stat(".")
	if err != nil || !os.SameFile(info, actual) {
		root.Close()
		return nil, ErrNotebookRootMismatch
	}
	return root, nil
}

// A later grant may select the same source and file. It must rebuild
// the index instead of accepting a snapshot from an earlier grant.
type searchBinding struct {
	host                    *Supervisor
	root, key               string
	revision, notebookEpoch uint64
}

func (x SearchSource) binding() searchBinding {
	return searchBinding{x.supervisor, x.root, x.Key, x.revision, x.notebookEpoch}
}

type SearchResults struct {
	binding searchBinding
	Hits    []model.SearchHit
	index   files.AttachmentIndex
	info    map[string]os.FileInfo
}

// Revalidate just the selected target on Enter. Full-snapshot checks run off the UI thread.
func (x SearchSource) CanOpen(r SearchResults, hit model.SearchHit, opts files.ScanOptions) bool {
	if hit.Source != x.Key || !slices.ContainsFunc(r.Hits, func(h model.SearchHit) bool {
		return h.Path == hit.Path && hit.Page == h.Page && h.Line == hit.Line && h.Query == hit.Query
	}) {
		return false
	}
	rel, err := filepath.Rel(x.root, hit.Path)
	if err != nil {
		return false
	}
	return x.current(r, opts, rel)
}

func (x SearchSource) Current(r SearchResults, opts files.ScanOptions) bool {
	return x.current(r, opts, "")
}

func (x SearchSource) current(r SearchResults, opts files.ScanOptions, target string) bool {
	if r.binding != x.binding() || !x.allowed() {
		return false
	}
	root, err := openSearchNotebook(x.root)
	if err != nil {
		return false
	}
	defer root.Close()
	if !r.index.Current(root, opts, target) {
		return false
	}
	for rel, info := range r.info {
		if target != "" && rel != target {
			continue
		}
		now := files.SearchTargetInfo(root, rel, opts)
		if now == nil || !os.SameFile(info, now) || now.Size() != info.Size() || !now.ModTime().Equal(info.ModTime()) {
			return false
		}
	}
	return x.Valid()
}

func (x SearchSource) Search(parent context.Context, q string, opts files.ScanOptions, prev SearchResults) (SearchResults, error) {
	var res SearchResults
	if parent.Err() != nil || !x.allowed() || strings.TrimSpace(q) == "" || len(q) > 1024 {
		return res, context.Canceled
	}
	timeout := 1500 * time.Millisecond
	if len(x.source.Extensions) > 0 {
		timeout = 6 * time.Second
	}
	res.binding = x.binding()
	if prev.binding != res.binding {
		prev = SearchResults{}
	}
	work, stop := x.supervisor.localWorkContext(parent, x.revision)
	defer stop()
	ctx, cancel := context.WithTimeout(work, timeout)
	defer cancel()
	root, err := openSearchNotebook(x.root)
	if err != nil {
		return res, err
	}
	defer root.Close()
	var rt *Runtime
	defer func() {
		if rt != nil {
			rt.abort()
		}
	}()
	call := func(method string, params map[string]any, out any) error {
		if rt == nil {
			var e error
			rt, e = x.start(ctx)
			if e != nil {
				return e
			}
		}
		if ctx.Err() != nil || !x.allowed() {
			return context.Canceled
		}
		params["source_id"] = x.source.ID
		if err := rt.call(ctx, method, params, out); err != nil {
			return err
		}
		if ctx.Err() != nil || !x.Valid() {
			return context.Canceled
		}
		return nil
	}
	if len(x.source.Extensions) > 0 {
		res.index, err = prev.index.Refresh(ctx, root, opts, x.source.Extensions, x.local, func(rel, version string, data []byte) ([]files.AttachmentPage, error) {
			var reply struct {
				Version string                 `json:"version"`
				Pages   []files.AttachmentPage `json:"pages"`
			}
			if e := call("plugin.extract_pages", map[string]any{"path": rel, "version": version, "base64": data}, &reply); e != nil {
				return nil, e
			}
			if reply.Version != version {
				return nil, errors.New("stale attachment version")
			}
			return reply.Pages, nil
		})
		if err != nil {
			return SearchResults{}, err
		}
		res.Hits = res.index.Search(ctx, q, searchSourceLimit)
	} else {
		var reply struct {
			Items []struct {
				Path, Title, Snippet string
				Line                 int
			} `json:"items"`
		}
		if err = call("plugin.search", map[string]any{"query": q, "limit": searchSourceLimit}, &reply); err != nil {
			return res, err
		}
		res.info = make(map[string]os.FileInfo)
		for _, item := range reply.Items[:min(len(reply.Items), searchSourceLimit)] {
			if !fs.ValidPath(item.Path) || !x.local(item.Path) || strings.Contains(item.Path, "\\") || !files.IsMarkdown(item.Path) || item.Line < 0 || item.Line > 10000000 || len(item.Title) > 256 || len(item.Snippet) > 1024 {
				continue
			}
			rel := filepath.FromSlash(item.Path)
			info := files.SearchTargetInfo(root, rel, opts)
			if info == nil {
				continue
			}
			res.info[rel] = info
			title := strings.Join(strings.Fields(item.Title), " ")
			if title == "" {
				title = filepath.Base(rel)
			}
			res.Hits = append(res.Hits, model.SearchHit{
				Path: filepath.Join(x.root, rel), Notebook: filepath.Base(x.root),
				Title: title, Line: item.Line, Query: q, Snippet: strings.Join(strings.Fields(item.Snippet), " "),
			})
		}
	}
	for i := range res.Hits {
		res.Hits[i].Source = x.Key
	}
	if ctx.Err() != nil || !x.Current(res, opts) {
		return SearchResults{}, context.Canceled
	}
	return res, nil
}
