package plugins

// UI schema spec data (single source). Owned by the UI schema lane.
// Shapes and checks: apiref.go. Every UIPage-family struct and every UIItem kind
// gets one entry; `bun run docs:check` verifies fields against the Go types and
// runs each Example through DecodePageStrict + Validate.

var uiStructSpecs = []UIStructSpec{
	{
		Name:    "UIPage",
		Of:      UIPage{},
		Summary: APIText{Zh: "插件页面（settings_page / settings_section / 面板等）的根对象。", En: "Root object of a plugin page (settings_page, settings_section, panels...)."},
		Fields: []APIFieldSpec{
			{Name: "title", Required: true, Note: APIText{Zh: "非空；严格模式禁 Emoji。", En: "Non-empty; no Emoji in strict mode."}},
			{Name: "status", Note: APIText{Zh: "短状态文本，闲置传 \"\"。", En: "Short status text; \"\" when idle."}},
			{Name: "progress", Note: APIText{Zh: "0–1 后台静态进度。", En: "Static background progress, 0–1."}},
			{Name: "refresh_interval_ms", Note: APIText{Zh: "500–60000，0 关闭；只在正在查看 settings_page 时轮询。", En: "500–60000, 0 disables; polls only while settings_page is visible."}},
			{Name: "header_actions", Note: APIText{Zh: "只有第一个 primary（没有就第一个 danger）显示在顶栏，其余收进 ⋯ 菜单。", En: "Only the first primary (else first danger) shows in the header; the rest go to the ⋯ menu."}},
			{Name: "cards", Required: true, Note: APIText{Zh: "非空，最多 64 张卡，全部顶层 items 合计最多 400 项。", En: "Non-empty, at most 64 cards and 400 top-level items in total."}},
		},
	},
}

var uiKindSpecs = []UIKindSpec{
	{
		Kind:      KindSegmented,
		Summary:   APIText{Zh: "分段切换，2–3 个选项。", En: "Segmented switch with 2–3 options."},
		ValueType: "string",
		Fields: []APIFieldSpec{
			{Name: "id", Required: true},
			{Name: "label", Note: APIText{Zh: "layout 不是 \"full\" 时必填。", En: "Required unless layout is \"full\"."}},
			{Name: "value", Type: "string", Required: true, Note: APIText{Zh: "必须等于某个 options[].value。", En: "Must equal one options[].value."}},
			{Name: "options", Required: true, Note: APIText{Zh: "2–3 项。", En: "2–3 entries."}},
		},
		Example: `{"kind":"segmented","id":"protocol","label":"存储目标","value":"webdav","options":[{"value":"local","label":"本地"},{"value":"webdav","label":"WebDAV"}]}`,
	},
}
