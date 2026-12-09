package plugins

import (
	"fmt"
	"strings"
)

type mcpGuideTopicEntry struct {
	Topic   string
	RelPath string
	Aliases []string
}

var mcpGuideTopics = []mcpGuideTopicEntry{
	{Topic: "router", RelPath: "00-architecture-and-router.md", Aliases: []string{"", "router", "overview", "00-architecture-and-router"}},
	{Topic: "README", RelPath: "README.md", Aliases: []string{"readme", "index"}},
	{Topic: "templates/01-single-file-tool", RelPath: "templates/01-single-file-tool.md", Aliases: []string{"panel", "panels", "ui", "uipage", "settings", "01-single-file-tool"}},
	{Topic: "templates/02-note-editor-ai", RelPath: "templates/02-note-editor-ai.md", Aliases: []string{"command", "commands", "menu", "menus", "editor", "ai", "02-note-editor-ai"}},
	{Topic: "templates/03-file-tree-and-open", RelPath: "templates/03-file-tree-and-open.md", Aliases: []string{"file_tree", "sidebar", "open_file", "03-file-tree-and-open"}},
	{Topic: "templates/04-large-file-viewer", RelPath: "templates/04-large-file-viewer.md", Aliases: []string{"file_viewer", "file_viewers", "viewer", "stage", "stages", "04-large-file-viewer"}},
	{Topic: "templates/05-language-and-theme", RelPath: "templates/05-language-and-theme.md", Aliases: []string{"language", "languages", "theme", "themes", "05-language-and-theme"}},
	{Topic: "reference/host-api-reference", RelPath: "reference/host-api-reference.md", Aliases: []string{"host_api", "host", "api", "sdk", "host-api-reference"}},
	{Topic: "reference/manifest-and-ui-schema", RelPath: "reference/manifest-and-ui-schema.md", Aliases: []string{"manifest", "schema", "manifest-and-ui-schema"}},
	{Topic: "reference/install-debug-and-store", RelPath: "reference/install-debug-and-store.md", Aliases: []string{"install", "debug", "store", "install-debug-and-store"}},
}

func resolveMCPGuideTopic(raw string) (mcpGuideTopicEntry, bool) {
	key := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	key = strings.TrimPrefix(key, "/")
	key = strings.TrimPrefix(key, "plugins/")
	key = strings.TrimSuffix(key, ".md")
	lower := strings.ToLower(key)
	for _, entry := range mcpGuideTopics {
		if strings.ToLower(entry.Topic) == lower {
			return entry, true
		}
		for _, alias := range entry.Aliases {
			if alias == lower {
				return entry, true
			}
		}
	}
	return mcpGuideTopicEntry{}, false
}

func formatMCPGuideTopicList(locale string) string {
	var sb strings.Builder
	if normalizeLocale(locale) == "en" {
		sb.WriteString("\n\n---\n## Available `get_plugin_guide` Topics\n")
		sb.WriteString("- `router` (default): `00-architecture-and-router.md`\n")
		sb.WriteString("- `templates/01-single-file-tool` (alias: `panel`): Single-file tools, `UIPage`, settings page & side panels\n")
		sb.WriteString("- `templates/02-note-editor-ai` (alias: `command`): Notes, editor, commands, menus & AI\n")
		sb.WriteString("- `templates/03-file-tree-and-open`: File tree, sidebar badges/icons & opening files\n")
		sb.WriteString("- `templates/04-large-file-viewer` (alias: `file_viewer`): Offline `file_viewers` & `stages` WebViews\n")
		sb.WriteString("- `templates/05-language-and-theme`: Declarative syntax grammars & theme skins\n")
		sb.WriteString("- `reference/host-api-reference` (alias: `host_api`): Complete `host.*` RPC reference\n")
		sb.WriteString("- `reference/manifest-and-ui-schema` (alias: `manifest`): Complete `manifest.json`, permissions, `UIPage` & 21 `contributes` schema\n")
		sb.WriteString("- `reference/install-debug-and-store` (alias: `install`): Local dev, MCP, debugging & App Store checks\n")
		sb.WriteString("- `README`: Plugin documentation overview\n")
		sb.WriteString("\nTip: Pass `locale: \"zh\"` or `\"en\"` if needed. MCP clients supporting Resources can also read `block://docs/<zh|en>/<path>.md` directly.\n")
		return sb.String()
	}
	sb.WriteString("\n\n---\n## 可用 `get_plugin_guide` 主题列表\n")
	sb.WriteString("- `router`（默认）：`00-architecture-and-router.md` 架构总览与路由表\n")
	sb.WriteString("- `templates/01-single-file-tool`（别名 `panel`）：单文件工具、`UIPage`、设置页与侧栏面板\n")
	sb.WriteString("- `templates/02-note-editor-ai`（别名 `command`）：笔记读写、编辑器、命令、菜单与 AI\n")
	sb.WriteString("- `templates/03-file-tree-and-open`：文件树、侧栏角标/图标与打开文件\n")
	sb.WriteString("- `templates/04-large-file-viewer`（别名 `file_viewer`）：离线大文件查看器 `file_viewers` 与交互舞台 `stages`\n")
	sb.WriteString("- `templates/05-language-and-theme`：声明式代码高亮语言与主题皮肤\n")
	sb.WriteString("- `reference/host-api-reference`（别名 `host_api`）：全部 `host.*` 宿主接口权威速查\n")
	sb.WriteString("- `reference/manifest-and-ui-schema`（别名 `manifest`）：完整 `manifest.json`、权限、`UIPage` 与 21 类 `contributes` 规范\n")
	sb.WriteString("- `reference/install-debug-and-store`（别名 `install`）：本地开发、MCP 直连、调试与上架校验\n")
	sb.WriteString("- `README`：插件开发文档总入口\n")
	sb.WriteString("\n提示：可传 `locale: \"zh\"` 或 `\"en\"` 切换语言；支持 MCP Resources 的客户端也可直接读取 `block://docs/<zh|en>/<path>.md`。\n")
	return sb.String()
}

// mcpPluginGuide returns the single-source embedded Markdown documentation for
// the requested topic and locale ("zh" or "en").
func mcpPluginGuide(topic, locale string) (string, string) {
	lang := normalizeLocale(locale)
	entry, ok := resolveMCPGuideTopic(topic)
	if !ok {
		routerDoc, _ := readEmbeddedPluginDoc(lang, "00-architecture-and-router.md")
		unknown := strings.TrimSpace(topic)
		var notice string
		if lang == "en" {
			notice = fmt.Sprintf("Unknown topic `%s`. Falling back to `router`.\n\n", unknown)
		} else {
			notice = fmt.Sprintf("未知主题 `%s`，已返回默认 `router` 路由文档。\n\n", unknown)
		}
		return "router", notice + routerDoc + formatMCPGuideTopicList(lang)
	}

	doc, found := readEmbeddedPluginDoc(lang, entry.RelPath)
	if !found {
		routerDoc, _ := readEmbeddedPluginDoc(lang, "00-architecture-and-router.md")
		return "router", routerDoc + formatMCPGuideTopicList(lang)
	}
	if entry.Topic == "router" {
		return "router", doc + formatMCPGuideTopicList(lang)
	}
	return entry.Topic, doc
}
