package plugins

import "slices"

// Contexts are built by the native menu. Keep the original on the action so
// a late or repeated RPC cannot retarget the command to a different selection.
type TableColumnContext struct {
	SelectionToken string `json:"selection_token"`
	Column         int    `json:"column"`
	Row            int    `json:"row"`
	Rows           int    `json:"rows"`
}

type MindMapNodeContext struct {
	SelectionToken string `json:"selection_token"`
	NodeID         int    `json:"node_id"`
}

func (s *Supervisor) TableColumnMenuItems() []ResolvedMenuItem {
	return s.menuItems(func(c *Contributes) []MenuContrib { return c.TableColumnMenu })
}

func (s *Supervisor) MindMapNodeMenuItems() []ResolvedMenuItem {
	return s.menuItems(func(c *Contributes) []MenuContrib { return c.MindMapNodeMenu })
}

func (s *Supervisor) structuredCommandAllowed(rt *Runtime, command string, cc CommandContext) bool {
	var items []ResolvedMenuItem
	switch {
	case cc.TableColumn != nil:
		if cc.MindMapNode != nil || cc.Source != "table_column_menu" || !rt.manifest.HasPermission(PermTableRead) {
			return false
		}
		items = s.TableColumnMenuItems()
	case cc.MindMapNode != nil:
		if cc.Source != "mindmap_node_menu" || !rt.manifest.HasPermission(PermEditorRead) {
			return false
		}
		items = s.MindMapNodeMenuItems()
	default:
		return true
	}
	return slices.ContainsFunc(items, func(it ResolvedMenuItem) bool {
		return it.PluginID == rt.manifest.ID && it.Command == command
	})
}

// In particular, editor.insert and direct file writes cannot skip a review.
func (a *systemAction) allowsStructuredMethod(method string) bool {
	if a == nil || a.column == nil && a.node == nil {
		return true
	}
	switch method {
	case "host.table.read", "host.table.edit":
		return a.column != nil
	case "host.mindmap.selection", "host.mindmap.edit":
		return a.node != nil
	case "host.log", "host.storage.get":
		return true
	}
	return false
}
