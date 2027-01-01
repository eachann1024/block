package plugins

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

func (it MenuContrib) validateEditorOptions(kind string, m *Manifest) error {
	if it.Placement == "" && !it.Suggest && len(it.BlockTypes) == 0 && it.When == "" {
		return nil
	}
	if !m.HasPermission(PermEditorRead) {
		return fmt.Errorf("%s %q requires editor:read", kind, it.ID)
	}
	switch {
	case kind == "slash_menu" && it.Suggest && it.Placement == "" && it.When == "" && len(it.BlockTypes) == 0:
		return nil
	case kind == "editor_menu" && !it.Suggest && it.Placement == "toolbar" && len(it.BlockTypes) == 0 && (it.When == "" || it.When == "selection" || it.When == "single_block"):
		return nil
	case kind == "editor_menu" && !it.Suggest && it.Placement == "block" && it.When == "" && len(it.BlockTypes) > 0:
		seen := map[string]bool{}
		for _, name := range it.BlockTypes {
			if seen[name] || !slices.Contains([]string{"paragraph", "heading", "bullet", "numbered", "todo", "quote"}, name) {
				return fmt.Errorf("editor_menu %q: duplicate or unknown block type %q", it.ID, name)
			}
			seen[name] = true
		}
		return nil
	}
	return fmt.Errorf("%s %q: invalid editor placement, condition, block types or suggestion options", kind, it.ID)
}

func (s *Supervisor) EditorItemsAt(placement string) []ResolvedMenuItem {
	items := s.menuItems(func(c *Contributes) []MenuContrib { return c.EditorMenu })
	return slices.DeleteFunc(items, func(it ResolvedMenuItem) bool { return it.Placement != placement })
}

// Only the clicked block is exposed. IDs and versions are opaque JS strings.
type CommandBlock struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Kind    string `json:"kind"`
	Text    string `json:"text"`
}
type BlockResult struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Kind    string `json:"kind,omitempty"`
	Hints   []struct {
		Start int    `json:"start"`
		End   int    `json:"end"`
		Tip   string `json:"tip"`
	} `json:"hints,omitempty"`
}

type SlashCandidate struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}
type SlashMatch struct {
	Item ResolvedMenuItem
	SlashCandidate
}

// Snapshot the notebook before leaving the UI thread. A suggestion is a
// read-only query, never a foreground command or a way to choose a command ID.
func (s *Supervisor) QuerySlash(query string, deliver func([]SlashMatch)) {
	root, epoch, rev := s.NotebookRoot(), s.notebookEpoch.Load(), s.ContributionRevision()
	valid := func() bool {
		return root == s.NotebookRoot() && epoch == s.notebookEpoch.Load() && rev == s.ContributionRevision()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		var matches []SlashMatch
		defer func() {
			if !valid() {
				matches = nil
			}
			deliver(matches)
		}()
		if query == "" || len(query) > 256 || strings.ContainsAny(query, " \t\r\n\x00") || !valid() {
			return
		}
		for _, it := range s.menuItems(func(c *Contributes) []MenuContrib { return c.SlashMenu }) {
			if !it.Suggest {
				continue
			}
			if !valid() || ctx.Err() != nil {
				return
			}
			items := s.slashCandidates(ctx, root, it, query, valid)
			seen := map[string]bool{}
			for _, row := range items {
				row.Title = strings.TrimSpace(row.Title)
				if !contribIDRe.MatchString(row.ID) || seen[row.ID] || row.Title == "" || utf8.RuneCountInString(row.Title) > 64 || strings.ContainsAny(row.Title, "\n\r\x00") {
					continue
				}
				seen[row.ID] = true
				matches = append(matches, SlashMatch{it, row})
				if len(matches) == 6 {
					return
				}
			}
		}
	}()
}

func (s *Supervisor) slashCandidates(ctx context.Context, root string, it ResolvedMenuItem, query string, valid func() bool) []SlashCandidate {
	unlock, err := s.lockPluginRPCContext(ctx, it.PluginID)
	if err != nil {
		return nil
	}
	defer unlock()
	if !valid() {
		return nil
	}
	rt, err := s.ensureRuntime(ctx, it.PluginID, root)
	if err != nil || !valid() || !rt.manifest.HasPermission(PermEditorRead) || !rt.currentNotebookAllowed() {
		return nil
	}
	var out struct {
		Items []SlashCandidate `json:"items"`
	}
	if err := rt.call(ctx, "plugin.slash_suggest", map[string]string{"id": it.ID, "query": query}, &out); err != nil || ctx.Err() != nil || !valid() || !rt.currentNotebookAllowed() || len(out.Items) > 6 {
		return nil
	}
	return out.Items
}
