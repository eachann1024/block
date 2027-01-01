package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"block/internal/files"
	"block/internal/media"
)

// Views describe content. Only explicit mounts contribute editor actions.
type InlineViewContrib struct {
	ID            string        `json:"id"`
	Title         LocalizedText `json:"title"`
	Entry         string        `json:"entry,omitempty"`
	Source        string        `json:"source,omitempty"`
	Mounts        []string      `json:"mounts,omitempty"`
	Placements    []string      `json:"placements,omitempty"`
	Languages     []string      `json:"languages,omitempty"`
	Hosts         []string      `json:"hosts"`
	StateVersion  int           `json:"state_version"`
	DefaultHeight int           `json:"default_height,omitempty"`
}

func (v InlineViewContrib) validate(m *Manifest) error {
	if v.Source == "link" {
		if v.Entry != "" || len(v.Languages) != 0 || !m.HasDeclaredPermission(PermNetwork) {
			return errors.New("source link requires network, hosts and no entry or languages")
		}
		for _, host := range v.Hosts {
			if !slices.Contains(m.NetworkDomains, host) {
				return errors.New("source link requires each host in network_domains")
			}
		}
	} else if v.Source != "" {
		return errors.New("unknown inline view source")
	} else if clean, err := validateStageEntryPath(v.Entry); err != nil || clean != v.Entry || strings.ContainsAny(v.Entry, "?#%") || !strings.HasSuffix(v.Entry, ".html") {
		return errors.New("inline_views.entry must be a canonical web/*.html path")
	}
	if len(v.Languages) > 16 {
		return errors.New("too many view languages")
	}
	for _, lang := range v.Languages {
		if !blockLanguage.MatchString(lang) {
			return fmt.Errorf("invalid view language %q", lang)
		}
	}
	for i, mount := range v.Mounts {
		valid := (mount == "block_button" && len(v.Languages) > 0) || ((mount == "link_button" || mount == "link_menu") && len(v.Hosts) > 0)
		if !valid || slices.Contains(v.Mounts[:i], mount) {
			return fmt.Errorf("invalid or duplicate view mount %q", mount)
		}
	}
	for i, pos := range v.Placements {
		if (pos != "side" && pos != "float" && pos != "full") || slices.Contains(v.Placements[:i], pos) {
			return fmt.Errorf("invalid or duplicate view placement %q", pos)
		}
	}
	if len(v.Hosts)+len(v.Languages) == 0 || len(v.Hosts) > 32 {
		return errors.New("inline_views.hosts requires hosts (up to 32) or languages")
	}
	for _, h := range v.Hosts {
		if h == "" || strings.ContainsAny(h, "*/?#@\\") || media.ReaderHost("https://"+h+"/") != h {
			return fmt.Errorf("invalid inline view host %q", h)
		}
	}
	if v.StateVersion < 1 || (v.DefaultHeight != 0 && (v.DefaultHeight < 180 || v.DefaultHeight > 1600)) {
		return errors.New("inline_views requires a positive state_version and optional height of 180–1600")
	}
	if m.HasDeclaredPermission(PermNetwork) && len(m.NetworkDomains) == 0 {
		return errors.New("network-enabled inline views require network_domains")
	}
	return nil
}

// InlineView pins a declaration to this installation and notebook generation.
type InlineView struct {
	PluginID, ID, Title, Root, Entry, Key string
	StateVersion, DefaultHeight           int
	Mounts, Placements                    []string
	Remote                                bool
	viewer                                bool
	epoch, notebook                       uint64
}

func (v InlineViewContrib) key(a *InstalledApp) string {
	return fmt.Sprintf("%s/%s@%d:%d", a.Manifest.ID, v.ID, a.InstalledAt.UnixNano(), v.StateVersion)
}

func (s *Supervisor) InlineViewsReady() bool {
	return s == nil || s.hydrated.Load()
}

func (s *Supervisor) InlineViews(host, language string) []InlineView {
	if s == nil || (host == "") == (language == "") {
		return nil
	}
	loc := s.Locale()
	root, path := s.NotebookRoot(), s.rawActiveNote()
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.stopping {
		return nil
	}
	var out []InlineView
	for _, a := range s.installed {
		m := a.Manifest
		if !a.Enabled || a.NeedsUpdate || m.Contributes == nil || !s.notebookSelectedLocked(m.ID, root, path) {
			continue
		}
		for _, v := range m.Contributes.InlineViews {
			if (slices.Contains(v.Hosts, host) || slices.Contains(v.Languages, language)) && !s.hidden(m.ID, "inline_views", v.ID) {
				out = append(out, InlineView{
					Mounts: v.Mounts, Placements: v.Placements, Remote: v.Source == "link", PluginID: m.ID, ID: v.ID, Title: v.Title.Resolve(loc), Root: a.InstallDir, Entry: v.Entry,
					Key:          v.key(&a),
					StateVersion: v.StateVersion, DefaultHeight: v.DefaultHeight,
					epoch: s.installEpoch[m.ID], notebook: s.notebookEpoch.Load(),
				})
			}
		}
	}
	return out
}

// File viewers opt in independently. Pin the grant at page creation, never
// look up a replacement runtime on behalf of an old document.
func (s *Supervisor) ViewerGrant(plugin, id, root, entry string) (InlineView, bool) {
	if s == nil {
		return InlineView{}, false
	}
	s.mu.RLock()
	v := InlineView{PluginID: plugin, ID: id, Root: root, Entry: entry, viewer: true, epoch: s.installEpoch[plugin], notebook: s.notebookEpoch.Load()}
	s.mu.RUnlock()
	return v, s.InlineActive(v)
}

func (s *Supervisor) InlineActive(v InlineView) bool {
	kind := "inline_views"
	if v.viewer {
		kind = "file_viewers"
	}
	if s == nil || s.hidden(v.PluginID, kind, v.ID) {
		return false
	}
	root, path := s.NotebookRoot(), s.rawActiveNote()
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.stopping || s.installEpoch[v.PluginID] != v.epoch {
		return false
	}
	// File viewers authorize the bound file independently of the active
	// tab. A scoped viewer must still expire when its notebook changes.
	if s.notebookEpoch.Load() != v.notebook && (!v.viewer || s.access[v.PluginID] != nil) {
		return false
	}
	if !v.viewer && !s.notebookSelectedLocked(v.PluginID, root, path) {
		return false
	}
	for _, a := range s.installed {
		if a.Manifest.ID != v.PluginID || !a.Enabled || a.NeedsUpdate || a.InstallDir != v.Root || a.Manifest.Contributes == nil {
			continue
		}
		if v.viewer {
			for _, fv := range a.Manifest.Contributes.FileViewers {
				if fv.ID == v.ID && fv.Entry == v.Entry && fv.Invoke {
					return true
				}
			}
			return false
		}
		for _, c := range a.Manifest.Contributes.InlineViews {
			if c.ID == v.ID && c.Entry == v.Entry && c.StateVersion == v.StateVersion && v.Remote == (c.Source == "link") {
				return true
			}
		}
	}
	return false
}

// Validate the live notebook identity off the UI thread before the page
// can read its initialization payload or invoke an extension.
func (s *Supervisor) InlineDeliveryAllowed(v InlineView) bool {
	if !s.InlineActive(v) {
		return false
	}
	if v.viewer {
		// The file bridge checks its pinned file grant.
		return true
	}
	ids, err := s.NotebookAccess(v.PluginID)
	if err != nil || ids == nil {
		return err == nil
	}
	sc := notebookScope{host: s, ids: ids, epoch: v.notebook}
	return sc.allowsNote(s.rawActiveNote()) && s.InlineActive(v)
}

const maxInlineMessage = 64 << 10

type inlineCall struct {
	ctx      context.Context
	instance string
	emit     func(string, any)
}

// Only the runtime handling this invocation can reply to its originating page.
func (rt *Runtime) emitInline(raw json.RawMessage) (any, *rpcError) {
	call := rt.inline.Load()
	var p struct {
		Instance string          `json:"instance_id"`
		Event    string          `json:"event"`
		Payload  json.RawMessage `json:"payload"`
	}
	if call == nil || call.emit == nil || call.ctx.Err() != nil || len(raw) > maxInlineMessage || json.Unmarshal(raw, &p) != nil || p.Instance != call.instance || !uriActionRe.MatchString(p.Event) {
		return nil, rpcErr(-32602, "invalid or expired inline event")
	}
	call.emit(p.Event, p.Payload)
	return map[string]bool{"ok": true}, nil
}

func (s *Supervisor) InvokeInline(ctx context.Context, v InlineView, instance, action string, payload any, emit func(string, any)) (json.RawMessage, error) {
	if v.Remote || !uriActionRe.MatchString(action) || instance == "" || !s.InlineActive(v) {
		return nil, errors.New("invalid or expired inline action")
	}
	raw, err := json.Marshal(payload)
	if err != nil || len(raw) > maxInlineMessage {
		return nil, errors.New("invalid inline payload")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	unlock, err := s.lockPluginRPCContext(ctx, v.PluginID)
	if err != nil {
		return nil, err
	}
	defer unlock()
	if !s.InlineActive(v) {
		return nil, errors.New("inline view closed")
	}
	rt, err := s.ensureRuntime(ctx, v.PluginID, s.NotebookRoot())
	if err != nil {
		return nil, err
	}
	if !s.InlineDeliveryAllowed(v) {
		return nil, errors.New("inline view changed")
	}
	// Do not grant user-gesture privileges to an embedded document.
	var out json.RawMessage
	ctx = context.WithValue(ctx, inlineCallKey{}, &inlineCall{ctx, instance, emit})
	method, params := viewRequest(v.ID, v.viewer, instance, action, raw)
	started := time.Now()
	err = rt.call(ctx, method, params, &out)
	if s.IsDevPlugin(v.PluginID) {
		files.LogInfof("plugin view: plugin=%s view=%s method=%s elapsed_ms=%d bytes=%d rpc_ok=%t", v.PluginID, v.ID, method, time.Since(started).Milliseconds(), len(out), err == nil)
	}
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil || !s.InlineActive(v) || len(out) > maxInlineMessage {
		return nil, errors.New("expired or oversized inline result")
	}
	return out, nil
}

// Preserve JSON types across the Go -> plugin boundary. A bare []byte
// would be encoded as a base64 string by encoding/json.
func viewRequest(id string, viewer bool, instance, action string, raw json.RawMessage) (string, map[string]any) {
	params := map[string]any{"view_id": id, "instance_id": instance, "action": action, "payload": raw}
	if viewer {
		params["viewer_id"] = id
		return "plugin.viewer_action", params
	}
	return "plugin.inline_action", params
}

type inlineCallKey struct{}

// CheckViewBridges runs only on request in the isolated plugin checker.
// Require a response AND a correlated event, so a default {} cannot pass.
func (rt *Runtime) CheckViewBridges(ctx context.Context) error {
	count := 0
	check := func(id, method string) error {
		count++
		var heard atomic.Bool
		call := &inlineCall{ctx: ctx, instance: fmt.Sprintf("check-%d", count), emit: func(name string, _ any) {
			if name == "ready" {
				heard.Store(true)
			}
		}}
		_, args := viewRequest(id, method == "plugin.viewer_action", call.instance, "check", json.RawMessage(`{"probe":42}`))
		var result struct {
			OK    bool `json:"ok"`
			Probe int  `json:"probe"`
		}
		if err := rt.call(context.WithValue(ctx, inlineCallKey{}, call), method, args, &result); err != nil {
			return fmt.Errorf("%s %s: %w", method, id, err)
		}
		if !result.OK || result.Probe != 42 || !heard.Load() {
			return fmt.Errorf("%s %s: check must emit ready for this instance and return {ok:true,probe:payload.probe}", method, id)
		}
		return nil
	}
	if c := rt.manifest.Contributes; c != nil {
		for _, v := range c.InlineViews {
			if v.Source != "link" {
				if err := check(v.ID, "plugin.inline_action"); err != nil {
					return err
				}
			}
		}
		for _, v := range c.FileViewers {
			if v.Invoke {
				if err := check(v.ID, "plugin.viewer_action"); err != nil {
					return err
				}
			}
		}
	}
	if count == 0 {
		return errors.New("no local views or opted-in viewers to probe")
	}
	return nil
}
