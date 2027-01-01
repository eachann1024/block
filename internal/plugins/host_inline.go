package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"block/internal/media"
)

// Inline views are local plugin documents. A match only offers a menu item.
type InlineViewContrib struct {
	ID            string        `json:"id"`
	Title         LocalizedText `json:"title"`
	Entry         string        `json:"entry"`
	Hosts         []string      `json:"hosts"`
	StateVersion  int           `json:"state_version"`
	DefaultHeight int           `json:"default_height,omitempty"`
}

func (v InlineViewContrib) validate(m *Manifest) error {
	if clean, err := validateStageEntryPath(v.Entry); err != nil || clean != v.Entry || strings.ContainsAny(v.Entry, "?#%") || !strings.HasSuffix(v.Entry, ".html") {
		return errors.New("inline_views.entry must be a canonical web/*.html path")
	}
	if len(v.Hosts) == 0 || len(v.Hosts) > 32 {
		return errors.New("inline_views.hosts requires 1–32 exact hosts")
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
	epoch, notebook                       uint64
}

func (s *Supervisor) InlineViewsReady() bool {
	return s == nil || s.hydrated.Load()
}

func (s *Supervisor) InlineViews(host string) []InlineView {
	if s == nil || host == "" {
		return nil
	}
	loc := s.Locale()
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.stopping {
		return nil
	}
	var out []InlineView
	for _, a := range s.installed {
		m := a.Manifest
		if !a.Enabled || a.NeedsUpdate || m.Contributes == nil {
			continue
		}
		for _, v := range m.Contributes.InlineViews {
			if slices.Contains(v.Hosts, host) && !s.hidden(m.ID, "inline_views", v.ID) {
				out = append(out, InlineView{
					PluginID: m.ID, ID: v.ID, Title: v.Title.Resolve(loc), Root: a.InstallDir, Entry: v.Entry,
					Key:          fmt.Sprintf("%s/%s@%d:%d", m.ID, v.ID, a.InstalledAt.UnixNano(), v.StateVersion),
					StateVersion: v.StateVersion, DefaultHeight: v.DefaultHeight,
					epoch: s.installEpoch[m.ID], notebook: s.notebookEpoch.Load(),
				})
			}
		}
	}
	return out
}

func (s *Supervisor) InlineActive(v InlineView) bool {
	if s == nil || s.hidden(v.PluginID, "inline_views", v.ID) {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.stopping || s.installEpoch[v.PluginID] != v.epoch || s.notebookEpoch.Load() != v.notebook {
		return false
	}
	for _, a := range s.installed {
		if a.Manifest.ID != v.PluginID || !a.Enabled || a.NeedsUpdate || a.InstallDir != v.Root || a.Manifest.Contributes == nil {
			continue
		}
		for _, c := range a.Manifest.Contributes.InlineViews {
			if c.ID == v.ID && c.Entry == v.Entry && c.StateVersion == v.StateVersion {
				return true
			}
		}
	}
	return false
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
	if !uriActionRe.MatchString(action) || instance == "" || !s.InlineActive(v) {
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
	if !s.InlineActive(v) {
		return nil, errors.New("inline view changed")
	}
	// Do not grant user-gesture privileges to an embedded document.
	params := map[string]any{"view_id": v.ID, "instance_id": instance, "action": action, "payload": raw}
	var out json.RawMessage
	ctx = context.WithValue(ctx, inlineCallKey{}, &inlineCall{ctx, instance, emit})
	if err := rt.call(ctx, "plugin.inline_action", params, &out); err != nil {
		return nil, err
	}
	if ctx.Err() != nil || !s.InlineActive(v) || len(out) > maxInlineMessage {
		return nil, errors.New("expired or oversized inline result")
	}
	return out, nil
}

type inlineCallKey struct{}
