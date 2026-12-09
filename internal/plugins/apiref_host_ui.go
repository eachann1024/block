package plugins

// Host method spec data, part 2 (ui, sidebar, stage, titlebar, status, menubar,
// system, clipboard, secrets, log, perf, store, action). Owned by the host-ui lane.
// Shapes and checks: apiref.go.

var hostMethodSpecsUI = []HostMethodSpec{
	{
		Method:  "host.ui.toast",
		Summary: APIText{Zh: "弹出一条右下角提示。", En: "Show a toast notification."},
		Params: []APIFieldSpec{
			{Name: "message", Type: "string", Required: true, Note: APIText{Zh: "最多 160 字。", En: "At most 160 chars."}},
			{Name: "body", Type: "string", Note: APIText{Zh: "最多 1000 字。", En: "At most 1000 chars."}},
			{Name: "tone", Type: `"info" | "success" | "warning" | "error"`},
			{Name: "icon", Type: "DuoIconSpec"},
			{Name: "show_plugin_icon", Type: "boolean", Note: APIText{Zh: "默认 true。", En: "Defaults to true."}},
			{Name: "action", Type: "{ id: string; label: string; payload?: unknown }", Note: APIText{Zh: "id ≤ 64、label ≤ 24 且禁 Emoji、payload ≤ 4 KiB；点击回调 plugin.action，surface 为 \"toast\"。", En: "id ≤ 64, label ≤ 24 without Emoji, payload ≤ 4 KiB; clicks call plugin.action with surface \"toast\"."}},
		},
		Returns: "{ ok: true; shown: boolean; queued: boolean }",
		Notes: []APIText{
			{Zh: "info/success 显示 4 秒，warning 6 秒，error 或带 action 时常驻。", En: "info/success last 4s, warning 6s, error or actionable toasts stay."},
		},
	},
}
