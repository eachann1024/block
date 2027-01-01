package pluginui

import (
	"path/filepath"
	"slices"
	"strconv"

	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
)

func hasNotebookAccessSettings(m plugins.Manifest) bool {
	for _, p := range m.Permissions {
		if cat, _ := plugins.PermissionCategoryOf(p); cat == plugins.PermCategoryNotes || p == plugins.PermConvert || p == plugins.PermSystemFS || p == plugins.PermSystemExec || p == plugins.PermEventNoteSaved || p == plugins.PermEventsUI {
			return true
		}
	}
	c := m.Contributes
	return c != nil && (len(c.AIReferences) > 0 || len(c.Panels) > 0 || len(c.Commands) > 0 || len(c.InlineViews) > 0 || len(c.FileViewers) > 0 || len(c.FileIcons) > 0 || len(c.FileBadges) > 0 || len(c.BlockDecorators) > 0)
}

func (c *Controller) notebookAccessItem(plugin string) bui.MenuItemSpec {
	return bui.MenuItemSpec{
		ID: "plugin-menu-access-" + plugin, Label: theme.Tr("笔记本访问权限", "Notebook access"), HasSubmenu: true,
		OnClick: func() { c.accessMenu = true; c.titlebarMenuCursor = -1 },
	}
}

func (c *Controller) notebookAccessItems(plugin string) []bui.MenuItemSpec {
	ids, err := c.sup.NotebookAccess(plugin)
	items := []bui.MenuItemSpec{
		{ID: "access-back", Label: theme.Tr("返回更多操作", "Back to more actions"), OnClick: func() { c.accessMenu = false; c.titlebarMenuCursor = -1 }},
		{Separator: true},
	}
	if err != nil {
		return append(items, bui.MenuItemSpec{Disabled: true, Label: theme.Tr("无法读取权限，已阻止访问", "Access unavailable. Notebooks blocked.")})
	}
	fail := func() {
		c.sup.NotifyHost(plugins.ToastRequest{Tone: "error", Message: theme.Tr("未能更改笔记本权限，请重试", "Could not change notebook access. Try again.")})
	}
	save := func(next []string) {
		if (next == nil) == (ids == nil) && slices.Equal(next, ids) {
			return
		}
		if err := c.sup.SetNotebookAccess(plugin, next); err != nil {
			fail()
			return
		}
		c.clearPluginState(plugin)
	}
	items = append(items,
		bui.MenuItemSpec{ID: "access-all", Label: theme.Tr("所有笔记本（含以后添加的）", "All notebooks, including future ones"), Checked: ids == nil, OnClick: func() { save(nil) }},
		bui.MenuItemSpec{ID: "access-none", Label: theme.Tr("不允许访问", "No notebook access"), Checked: ids != nil && len(ids) == 0, OnClick: func() { save([]string{}) }},
	)
	if app, ok := c.sup.GetInstalled(plugin); ok && app.Manifest.HasPermission(plugins.PermSystemExec) {
		items = append(items, bui.MenuItemSpec{Disabled: true, Label: theme.Tr("限制访问时无法运行外部程序", "Restrictions disable external programs")})
	}
	roots := c.sup.Notebooks()
	if len(roots) == 0 {
		return items
	}
	items = append(items, bui.MenuItemSpec{Separator: true}, bui.MenuItemSpec{Disabled: true, Label: theme.Tr("仅允许勾选的笔记本", "Allow only selected notebooks")})
	counts := map[string]int{}
	for _, root := range roots {
		counts[filepath.Base(root)]++
	}
	var visible []string
	for _, root := range roots {
		if id := c.sup.NotebookID(root); slices.Contains(ids, id) {
			visible = append(visible, id)
		}
	}
	for i, root := range roots {
		id := c.sup.NotebookID(root)
		name := filepath.Base(root)
		hint := ""
		if counts[name] > 1 {
			hint = filepath.Dir(root)
		}
		items = append(items, bui.MenuItemSpec{
			ID: "access-notebook-" + strconv.Itoa(i), Label: name, Hint: hint, HintFlex: true, Checked: slices.Contains(ids, id),
			OnClick: func() {
				next := slices.Clone(visible)
				if idx := slices.Index(next, id); idx >= 0 {
					save(slices.Delete(next, idx, idx+1))
					return
				}
				nb, ok := c.sup.EnsureNotebookInfo(root)
				if !ok || !nb.IdentityVerified || id != "" && nb.ID != id {
					fail()
					return
				}
				save(append(next, nb.ID))
			},
		})
	}
	return items
}
