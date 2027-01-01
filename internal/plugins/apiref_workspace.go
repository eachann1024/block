package plugins

var hostMethodSpecsWorkspace = []HostMethodSpec{
	{
		Method: "host.workspace.tabs", Permission: "events:workspace",
		Summary: APIText{Zh: "读取当前窗口、当前笔记本的标签摘要，不含正文。", En: "Read tab summaries for this window and notebook without document contents."},
		Returns: "{ window_id: string; scope_id: string; tabs: Array<{ id: string; active: boolean; draft: boolean; path?: string }> }",
		Notes: []APIText{
			{Zh: "检查 workspace_controls。标签按窗口顺序排列。草稿无路径，Markdown 相对路径需 notes:read 或 notes:path，其他文件需 notes:path。切换笔记本或关闭标签后丢弃旧标识。", En: "Check workspace_controls. Tabs follow window order. Drafts have no path. Relative Markdown paths require notes:read or notes:path. Other files require notes:path. Discard expired IDs after switching notebooks or closing a tab."},
			{Zh: "运行中的订阅者通过 plugin.event 接收 window_id 和 scope_id。tab.active_changed 带 tab_id（空串表示没有作用域内活动标签），tab.closed 带已关闭的 tab_id，notebook.switched 在切换完成后给出新 scope_id。", En: "Running subscribers receive window_id and scope_id in plugin.event. tab.active_changed includes tab_id (empty when no in-scope tab is active). tab.closed identifies the closed tab_id. notebook.switched reports the new scope_id once the switch completes."},
		},
		Example: `const snapshot = callHost("host.workspace.tabs", {});`,
	},
	{
		Method: "host.workspace.activate_tab", Permission: "commands:execute",
		Summary: APIText{Zh: "在用户操作中激活现有标签，保留其他标签和草稿。", En: "Activate an existing tab during a user action, preserving other tabs and drafts."},
		Params:  []APIFieldSpec{{Name: "scope_id", Type: "string", Required: true}, {Name: "tab_id", Type: "string", Required: true}},
		Returns: "{ ok: true }",
		Example: `const {scope_id, tabs} = callHost("host.workspace.tabs", {});
if (tabs.length) callHost("host.workspace.activate_tab", {scope_id, tab_id: tabs[0].id});`,
	},
	{
		Method: "host.workspace.request_layout", Permission: "commands:execute",
		Summary: APIText{Zh: "请求临时显示或隐藏文件树和大纲栏。窗口过窄时宿主收起区域。", En: "Temporarily show or hide the file tree and outline rail. The host can hide regions in narrow windows."},
		Params:  []APIFieldSpec{{Name: "sidebar", Type: "boolean"}, {Name: "outline", Type: "boolean"}, {Name: "restore", Type: "boolean"}},
		Returns: "{ sidebar: boolean; outline: boolean }",
		Notes:   []APIText{{Zh: "同时传 sidebar 和 outline，或只传 restore: true。返回布局允许的区域，实际大纲还取决于正文。用户可从页面菜单恢复原布局。", En: "Pass both sidebar and outline, or only restore: true. The result lists allowed regions. Outline availability also depends on the note. Users can restore the layout from the page menu."}},
		Example: `callHost("host.workspace.request_layout", {sidebar:false, outline:false});`,
	},
	{
		Method: "host.workspace.move_selection", Permission: "notes:write",
		Summary: APIText{Zh: "预览本次文件树菜单选中的 2 至 32 篇 Markdown 笔记，用户确认后由 Block 移动并更新链接。", En: "Preview 2–32 Markdown notes selected for this tree command. Block moves them and updates links after confirmation."},
		Params:  []APIFieldSpec{{Name: "destination", Type: "string", Required: true, Note: APIText{Zh: "当前笔记本内已有可见文件夹的相对路径，根目录用 .。", En: "Relative path of an existing visible folder in this notebook. Use . for the root."}}},
		Returns: "{ moved: number; cancelled: boolean; partial?: boolean }",
		Notes: []APIText{
			{Zh: "sidebar_menu 项声明 multi_select: true。notes:read 允许读取 context.sidebar_selection 中的 {path,folder} 快照，最多 256 项，非 Markdown 文件另需 notes:path。只能移动整份原始笔记选区，重名或失效时请重新选择。", En: "Set multi_select: true on a sidebar_menu entry. With notes:read, context.sidebar_selection contains up to 256 read-only {path,folder} items. Non-Markdown files also need notes:path. Move only the original selection of notes. Recheck collisions and stale selections."},
			{Zh: "events:workspace 和 notes:read 订阅 workspace.moved。每次移动只发成功项，含 window_id、scope_id、batch_id、source（user 或 plugin）、end: true 和 moves 中的 {old_path,new_path,folder}。目录只报根项，使用相对路径，不回发给写入者。", En: "With events:workspace and notes:read, workspace.moved reports successful moves once with window_id, scope_id, batch_id, source (user or plugin), end: true and moves of {old_path,new_path,folder}. Paths are relative. Folders report their root only. The writer receives no echo."},
		},
		Example: `if (params.context?.sidebar_selection?.length) callHost("host.workspace.move_selection", {destination:"Archive"});`,
	},
}
