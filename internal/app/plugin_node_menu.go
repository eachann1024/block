package app

import (
	"block/internal/editor"
	"block/internal/mindmap"
	"block/internal/plugins"
	"block/internal/plugins/pluginui"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

func (w *Workspace) pluginNodeMenu(sess *editor.Session, st *mindmap.BlockState) []bui.MenuItemSpec {
	sup := w.Plugins()
	if sup == nil || w.ActiveSession() != sess || st.SelectedID == 0 {
		return nil
	}
	var items []bui.MenuItemSpec
	for _, item := range sup.MindMapNodeMenuItems() {
		items = append(items, bui.MenuItemSpec{
			ID: item.PluginID + "/" + item.ID, Label: item.Title,
			CustomIcon: func(c *ui.Context, size float32, colors theme.IconColors) {
				pluginui.DrawDuoSpec(c, item.Icon, size, colors)
			},
			OnClick: func() {
				block, active, err := sess.ActiveMindMapCanvas(true)
				if err != nil || item.Revision != sup.ContributionRevision() || active != st || w.ActiveSession() != sess || w.noteSourceActive(w.ActiveNotePath()) {
					return
				}
				sup.RunCommandAsync(item.PluginID, item.Command, plugins.CommandContext{
					Source: "mindmap_node_menu", File: w.ActiveNotePath(),
					MindMapNode: &plugins.MindMapNodeContext{NodeID: st.SelectedID, SelectionToken: mindMapToken(sess, block, st)},
				})
			},
		})
	}
	return items
}
