package pluginui

import (
	"block/internal/icons"
	"block/internal/plugins"
	"block/internal/theme"
	bui "block/internal/ui"
	"github.com/egoist/mygo/ui"
)

// Host-owned controls remain reachable even for plugins with no settings page.
func (c *Controller) RenderExtensionSettings(ctx *ui.Context) {
	if c == nil || c.sup == nil {
		return
	}
	byKind := map[string][]plugins.DisplayEntry{}
	for _, entry := range c.sup.DisplayEntries() {
		byKind[entry.Kind] = append(byKind[entry.Kind], entry)
	}
	pal := theme.Ocean()
	type displayError struct{}
	body := ui.Column(ctx.Key("plugin-controls")).FillWidth().MinWidth(0).Gap(theme.SettingsSectionGap)
	notice := ui.Local(body, displayError{}, func() string { return "" })
	apply := func(e plugins.DisplayEntry, action string) {
		*notice = ""
		if err := c.sup.SetDisplayEntry(e, action); err != nil {
			*notice = theme.Tr("无法保存插件设置", "Could not save plugin controls") + " · " + err.Error()
		}
		ctx.Invalidate()
	}
	body.Children(func() {
		if len(byKind) == 0 {
			ui.Text(ctx, theme.Tr("暂无可管理的插件入口", "No plugin controls available")).FontSize(theme.FontBody).TextColor(pal.TextSecondary)
			return
		}
		if *notice != "" {
			ui.Text(ctx, *notice).FontSize(theme.FontBody).TextColor(pal.Danger)
		}
		for _, group := range []struct {
			key, zh, en string
			provider    bool
		}{
			{"titlebar", "顶栏与工具抽屉", "Titlebar and drawer", false}, {"status", "底部状态栏", "Status bar", false}, {"sidebar", "侧栏卡片", "Sidebar cards", false},
			{"ignored_dirs", "从文件树和搜索中排除的目录", "Folders excluded from the tree and search", false},
			{"file_icons", "文件与笔记本图标", "File and notebook icons", true}, {"badges", "文件徽标", "File badges", false},
			{"themes", "主题", "Themes", false}, {"theme_ui", "当前主题的界面元素", "Active theme elements", false},
			{"quick_note", "速记窗口外观", "Quick note appearance", false}, {"ai_indicator", "AI 状态外观", "AI indicator appearance", false},
			{"backdrops", "编辑器背景", "Editor backgrounds", true}, {"decorators", "内容块样式", "Block styles", true},
			{"languages", "语法高亮", "Syntax highlighting", true}, {"viewers", "文件查看器", "File viewers", true},
			{"commands", "命令面板与快捷键", "Commands and shortcuts", false}, {"page_menu", "页面菜单", "Page menu", false}, {"editor_menu", "编辑器右键菜单", "Editor menu", false}, {"sidebar_menu", "文件树右键菜单", "File tree menu", false}, {"tab_menu", "标签页右键菜单", "Tab menu", false},
			{"panels", "右侧面板", "Side panels", false}, {"dialogs", "弹窗", "Dialogs", false}, {"stages", "工作区页面", "Workspace views", false}, {"settings", "设置区块", "Settings sections", false},
			{"settings_nav", "设置侧栏", "Settings sidebar", false},
			{"notifications", "系统通知", "System notifications", false},
			{"app_badge", "应用图标角标", "App icon badges", false},
			{"menubar", "系统菜单栏与托盘", "Menu bar and tray", false}, {"toast", "应用内提示", "In-app notifications", false}, {"ai", "打开 AI 草稿", "Open AI drafts", false},
		} {
			entries := byKind[group.key]
			if len(entries) == 0 {
				continue
			}
			var trailing func()
			if group.key == "status" {
				trailing = func() {
					label, action := theme.Tr("全部收起", "Hide status bar"), "hide"
					if !c.sup.StatusStripVisible() {
						label, action = theme.Tr("显示状态栏", "Show status bar"), "show"
					}
					if bui.SettingsTextAction(ctx, "plugin-status-collapse", label, nil).Clicked() {
						apply(plugins.DisplayEntry{PluginID: "*", Kind: "status_strip", ID: "*"}, action)
					}
				}
			}
			bui.SettingsGroup(ctx.Key("display-"+group.key), theme.Tr(group.zh, group.en), trailing, func() {
				for i, e := range entries {
					key := "display-" + e.Key()
					label := e.PluginName
					if e.Label != "" && e.Label != label {
						label += " · " + e.Label
					}
					if e.Active {
						label += theme.Tr("（当前使用）", " (active)")
					}
					bui.SettingsRow(ctx.Key(key), label, func() {
						if group.key == "status" && len(entries) > 1 {
							if bui.IconButton(ctx, icons.ArrowUp, bui.IconButtonOptions{ID: key + "-up", Label: theme.Tr("上移", "Move up"), Tooltip: theme.Tr("上移", "Move up"), Disabled: i == 0}).Clicked() {
								apply(e, "up")
							}
							if bui.IconButton(ctx, icons.ArrowDown, bui.IconButtonOptions{ID: key + "-down", Label: theme.Tr("下移", "Move down"), Tooltip: theme.Tr("下移", "Move down"), Disabled: i == len(entries)-1}).Clicked() {
								apply(e, "down")
							}
						}
						if group.provider && (len(entries) > 1 || e.Preferred || group.key == "viewers") {
							tip := theme.Tr("优先使用此插件", "Prefer this plugin")
							if e.Preferred {
								tip = theme.Tr("恢复自动选择", "Use automatic selection")
							}
							if bui.IconButton(ctx, icons.Pin, bui.IconButtonOptions{ID: key + "-priority", Label: tip, Tooltip: tip, Active: e.Preferred, ActiveStyle: bui.ActiveAccentFlat}).Clicked() {
								apply(e, "prefer")
							}
						}
						if group.key == "themes" && !e.Hidden {
							title := theme.Tr("优先使用", "Prefer")
							if e.Preferred {
								title = theme.Tr("恢复自动选择", "Use automatic selection")
							}
							if bui.SettingsTextAction(ctx, key+"-apply", title, nil).Clicked() {
								apply(e, "prefer")
							}
						}
						visible := !e.Hidden
						if bui.Switch(ctx, key+"-switch", label, &visible) {
							if visible {
								apply(e, "show")
							} else {
								apply(e, "hide")
							}
						}
					})
				}
			})
		}
		if bui.SettingsTextAction(ctx, "display-reset", theme.Tr("恢复插件入口默认设置", "Reset plugin controls"), nil).Clicked() {
			apply(plugins.DisplayEntry{}, "reset")
		}
	})
}
