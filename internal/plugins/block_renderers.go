package plugins

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"block/internal/blockview"
	"block/internal/codepreview"
)

var blockLanguage = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,47}$`)

func reservedPreview(tag string) bool {
	lang := codepreview.CanonicalLanguage(tag)
	return lang != tag || lang == "mindmap" || lang == "plaintext" || codepreview.IsPreviewLanguage(lang) || strings.HasPrefix(lang, "yaml-frontmatter")
}

func (s *Supervisor) BlockRenderers() map[string]blockview.Renderer {
	if s == nil {
		return nil
	}
	return s.blockRenderers(s.rawActiveNote(), false, false)
}

// A snapshot is an optional host-side alternative to a native fallback.
// Never send a WebView, its state, a renderer path or the plugin's identity.
func (s *Supervisor) SharedBlockRenderers(path string, snapshots bool) map[string]blockview.Renderer {
	return s.blockRenderers(path, true, snapshots)
}

// Only the host's declarative fallback is safe without notebook access.
// Bind executable renderers to the grant that created them. A cached result
// from a previous grant must not match a new catalog entry.
func (s *Supervisor) rendererGrant(plugin, path string, shared bool) (string, func() bool) {
	root := s.NotebookRoot()
	if shared {
		root, _, _ = s.resolveNotebookTarget("", path)
	}
	s.mu.RLock()
	selected := s.notebookSelectedLocked(plugin, root, path)
	version, epoch := s.installEpoch[plugin], s.notebookEpoch.Load()
	ids := s.access[plugin]
	s.mu.RUnlock()
	if !selected {
		return "", nil
	}
	var sc *notebookScope
	if ids != nil {
		sc = &notebookScope{host: s, ids: ids, epoch: epoch}
	}
	valid := func() bool {
		s.mu.RLock()
		defer s.mu.RUnlock()
		return !s.stopping && version == s.installEpoch[plugin] && epoch == s.notebookEpoch.Load()
	}
	allowed := func() bool {
		return valid() && sc.allowsNote(path) && valid()
	}
	// Catalog requests and cache hits also cross the collaboration boundary.
	if shared && !allowed() {
		return "", nil
	}
	return "/grant/" + strconv.FormatUint(version, 10), allowed
}

func (s *Supervisor) blockRenderers(path string, shared, snapshots bool) map[string]blockview.Renderer {
	if s == nil {
		return nil
	}
	var out map[string]blockview.Renderer
	for app, t := range s.activeBlockTypes {
		if out == nil {
			out = make(map[string]blockview.Renderer)
		}
		r := t.renderer(app, s.Locale())
		// Only the selected block provider may supply the automatic preview.
		var grant string
		var allowed func() bool
		if t.PreviewView != "" {
			grant, allowed = s.rendererGrant(app.Manifest.ID, path, shared)
		}
		if allowed != nil && !app.NeedsUpdate && !s.hidden(app.Manifest.ID, "inline_views", t.PreviewView) {
			for _, v := range app.Manifest.Contributes.InlineViews {
				if v.ID == t.PreviewView {
					r.PreviewKey = v.key(app)
					break
				}
			}
		}
		if snapshots && r.PreviewKey != "" && t.SnapshotRenderer != "" && s.wasmEngine != nil {
			fallback := r.Render
			r.ID += "/snapshot/" + app.Manifest.Version + "/" + t.SnapshotRenderer + "/" + app.InstalledAt.String() + grant
			r.Render = func(ctx context.Context, code string) *blockview.View {
				if len(code) > blockview.MaxCode {
					return nil
				}
				v := s.renderStaticBlock(ctx, app.InstallDir, t.SnapshotRenderer, t.Language, code, allowed)
				if v != nil && (len(v.Image) > 0 || v.SVG != "") {
					return &blockview.View{Image: v.Image, Mime: v.Mime, SVG: v.SVG}
				}
				return fallback(ctx, code)
			}
		}
		out[t.Language] = r
	}
	if s.wasmEngine == nil {
		return out
	}
	for _, app := range s.providerContribs("decorators") {
		for _, d := range app.Manifest.Contributes.BlockDecorators {
			if d.BlockKind != "code" || out[d.Language].Render != nil {
				continue
			}
			if out == nil {
				out = make(map[string]blockview.Renderer)
			}
			grant, allowed := s.rendererGrant(app.Manifest.ID, path, shared)
			if allowed == nil {
				continue
			}
			id := app.Manifest.ID + "/" + app.Manifest.Version + "/" + d.Renderer + "/" + app.InstalledAt.String() + grant
			out[d.Language] = blockview.Renderer{ID: id, Render: func(ctx context.Context, code string) *blockview.View {
				return s.renderStaticBlock(ctx, app.InstallDir, d.Renderer, d.Language, code, allowed)
			}}
		}
	}
	return out
}

func (s *Supervisor) renderStaticBlock(ctx context.Context, dir, entry, language, code string, allowed func() bool) *blockview.View {
	if len(code) > blockview.MaxCode || !allowed() {
		return nil
	}
	input, _ := json.Marshal(map[string]string{"code": code, "language": language})
	raw, err := s.wasmEngine.RenderBlock(ctx, dir, entry, input)
	if err != nil || !allowed() {
		return nil
	}
	return blockview.PluginView(raw, code)
}

func (s *Supervisor) HasSnapshotRenderer() bool {
	if s == nil || s.wasmEngine == nil {
		return false
	}
	for app, t := range s.activeBlockTypes {
		if t.SnapshotRenderer != "" && s.activeNoteSelected(app.Manifest.ID) && !app.NeedsUpdate && !s.hidden(app.Manifest.ID, "inline_views", t.PreviewView) {
			return true
		}
	}
	return false
}
