package app

import (
	"fmt"
	"slices"

	"block/internal/editor"
	"block/internal/plugins"
	"block/internal/plugins/pluginui"
	"block/internal/theme"
	"github.com/egoist/mygo/ui"
)

func textCommand(item plugins.ResolvedMenuItem) editor.SlashExtension {
	return editor.SlashExtension{
		ID: item.PluginID + "/" + item.ID + "/" + item.Command, Label: item.Title,
		CustomIcon: func(c *ui.Context, size float32, colors theme.IconColors) {
			pluginui.DrawDuoSpec(c, item.Icon, size, colors)
		},
	}
}

func (w *Workspace) textCommandActive(s *editor.Session) bool {
	return w.pluginUI != nil && w.Plugins() != nil && w.ActiveSession() == s && s.IsMarkdownNote() &&
		!s.HasMindMapFullscreen() && !s.IsCollabReadOnly() && !w.noteSourceActive(w.ActiveNotePath()) &&
		w.pluginUI.pluginWorkspaceAvailable()
}

func (w *Workspace) bindTextCommands(s *editor.Session) {
	s.ToolbarExtensions = func(single bool) []editor.SlashExtension {
		if !w.textCommandActive(s) {
			return nil
		}
		sup := w.Plugins()
		items := sup.EditorItemsAt("toolbar")
		if len(items) == 0 {
			return nil
		}
		token, rev := pluginSelectionToken(s), sup.ContributionRevision()
		var out []editor.SlashExtension
		for _, item := range items {
			if item.When == "single_block" && !single {
				continue
			}
			ext := textCommand(item)
			ext.OnChoose = func(int, ui.Rect) {
				if !w.textCommandActive(s) || pluginSelectionToken(s) != token || rev != sup.ContributionRevision() {
					return
				}
				text := s.SelectedMarkdownForPlugin()
				if text == "" {
					return
				}
				sup.RunCommandAsync(item.PluginID, item.Command, plugins.CommandContext{
					Source: "selection_toolbar", Selection: text, InsertSelection: token,
					EditorTarget: func(_ *plugins.BlockResult, valid func() bool) error {
						var current bool
						err := w.pluginUI.onMainWait(func() {
							current = valid() && rev == sup.ContributionRevision() && w.textCommandActive(s) && token == pluginSelectionToken(s)
						})
						if err != nil || !current {
							return plugins.ErrNoteConflict
						}
						return nil
					},
				})
			}
			out = append(out, ext)
		}
		return out
	}

	s.BlockExtensions = func(idx int, kind string) []editor.SlashExtension {
		if !w.textCommandActive(s) {
			return nil
		}
		sup := w.Plugins()
		rev := sup.ContributionRevision()
		var out []editor.SlashExtension
		for _, item := range sup.EditorItemsAt("block") {
			if !slices.Contains(item.BlockTypes, kind) {
				continue
			}
			ext := textCommand(item)
			ext.OnChoose = func(int, ui.Rect) {
				if !w.textCommandActive(s) || rev != sup.ContributionRevision() || kind != s.PluginBlockKind(idx) {
					return
				}
				w.runTextBlockCommand(s, item, idx, kind, rev)
			}
			out = append(out, ext)
		}
		return out
	}
	s.SlashSuggestions = func(query string) <-chan []editor.SlashExtension {
		if !w.textCommandActive(s) {
			return nil
		}
		sup := w.Plugins()
		ch := make(chan []editor.SlashExtension, 1)
		sup.QuerySlash(query, func(matches []plugins.SlashMatch) {
			var items []editor.SlashExtension
			for _, match := range matches {
				ext := textCommand(match.Item)
				ext.ID += "/suggest/" + match.ID
				ext.Label = match.Title
				ext.Hint = match.Item.PluginName
				ext.OnChoose = func(int, ui.Rect) {
					if !w.textCommandActive(s) || match.Item.Revision != sup.ContributionRevision() {
						return
					}
					sup.RunCommandAsync(match.Item.PluginID, match.Item.Command, plugins.CommandContext{
						Source: "slash_menu", Payload: match.ID, InsertSelection: pluginSelectionToken(s),
					})
				}
				items = append(items, ext)
			}
			ch <- items
			w.RequestRedraw()
		})
		return ch
	}
}

func (w *Workspace) runTextBlockCommand(s *editor.Session, item plugins.ResolvedMenuItem, idx int, kind string, rev uint64) {
	sup := w.Plugins()
	b := &s.Doc().Blocks[idx]
	id, version, path := b.ID, s.DocRev(), s.NotePath()
	block := &plugins.CommandBlock{ID: fmt.Sprint(id), Version: fmt.Sprint(version), Kind: kind, Text: b.PlainText()}
	sup.RunCommandAsync(item.PluginID, item.Command, plugins.CommandContext{
		Source: "block_menu", Block: block,
		EditorTarget: func(reply *plugins.BlockResult, valid func() bool) error {
			return w.pluginUI.applyPluginEditorEdit(item.PluginID, func(out *pluginEditOutcome) {
				if !valid() || rev != sup.ContributionRevision() || !w.textCommandActive(s) ||
					path != s.NotePath() || s.DocRev() != version || s.PluginBlockKind(idx) != kind || s.Doc().Blocks[idx].ID != id {
					out.err = plugins.ErrNoteConflict
					return
				}
				if reply == nil {
					return
				}
				applyTextBlockResult(s, idx, reply, out)
			})
		},
	})
}

func applyTextBlockResult(s *editor.Session, idx int, reply *plugins.BlockResult, out *pluginEditOutcome) {
	if reply.Kind != "" && reply.Hints == nil {
		out.rollback = s.CaptureHostEditRollback()
		if !s.ConvertPluginBlock(idx, reply.Kind) {
			out.err = plugins.ErrNoteConflict
			return
		}
		out.activeTab, out.sess = s.NotePath(), s
		return
	}
	if reply.Kind != "" || reply.Hints == nil || len(reply.Hints) > 8 {
		out.err = plugins.ErrNoteConflict
		return
	}
	hints := make([]editor.TextHint, len(reply.Hints))
	for i, h := range reply.Hints {
		hints[i] = editor.TextHint{Start: h.Start, End: h.End, Tip: h.Tip}
	}
	if !s.SetPluginHints(idx, hints) {
		out.err = plugins.ErrNoteConflict
	}
}
