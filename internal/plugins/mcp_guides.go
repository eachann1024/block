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

const mcpRecipesRelPath = "templates/06-contributes-recipes.md"

// mcpTypesRelPath is the generated TypeScript declaration of every UI structure,
// control kind and host.* method (scripts/gen_api_reference).
const mcpTypesRelPath = "reference/block-plugin.d.ts"

func isMCPTypesTopic(raw string) bool {
	switch normalizeMCPGuideTopicKey(raw) {
	case "types", "type", "dts", "d.ts", "typescript", "block-plugin.d.ts", "block-plugin.d", "reference/block-plugin.d.ts", "reference/block-plugin.d":
		return true
	}
	return false
}

var mcpGuideTopics = []mcpGuideTopicEntry{
	{Topic: "router", RelPath: "00-architecture-and-router.md", Aliases: []string{"", "router", "overview", "00-architecture-and-router"}},
	{Topic: "README", RelPath: "README.md", Aliases: []string{"readme", "index"}},
	{Topic: "templates/01-single-file-tool", RelPath: "templates/01-single-file-tool.md", Aliases: []string{"ui", "settings", "01-single-file-tool"}},
	{Topic: "templates/02-note-editor-ai", RelPath: "templates/02-note-editor-ai.md", Aliases: []string{"command", "menu", "menus", "editor", "ai", "02-note-editor-ai"}},
	{Topic: "templates/03-file-tree-and-open", RelPath: "templates/03-file-tree-and-open.md", Aliases: []string{"file_tree", "sidebar", "open_file", "03-file-tree-and-open"}},
	{Topic: "templates/04-large-file-viewer", RelPath: "templates/04-large-file-viewer.md", Aliases: []string{"file_viewer", "viewer", "stage", "04-large-file-viewer"}},
	{Topic: "templates/05-language-and-theme", RelPath: "templates/05-language-and-theme.md", Aliases: []string{"language", "theme", "05-language-and-theme"}},
	{Topic: "templates/06-contributes-recipes", RelPath: mcpRecipesRelPath, Aliases: []string{"recipes", "cookbook", "contributes", "06-contributes-recipes"}},
	{Topic: "reference/host-api-reference", RelPath: "reference/host-api-reference.md", Aliases: []string{"host_api", "host", "api", "sdk", "host-api-reference"}},
	{Topic: "reference/manifest-and-ui-schema", RelPath: "reference/manifest-and-ui-schema.md", Aliases: []string{"manifest", "schema", "manifest-and-ui-schema"}},
	{Topic: "reference/install-debug-and-store", RelPath: "reference/install-debug-and-store.md", Aliases: []string{"install", "debug", "store", "install-debug-and-store"}},
}

func normalizeMCPGuideTopicKey(raw string) string {
	key := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	key = strings.TrimPrefix(key, "/")
	key = strings.TrimPrefix(key, "plugins/")
	key = strings.TrimSuffix(key, ".md")
	return strings.ToLower(key)
}

func resolveMCPGuideTopic(raw string) (mcpGuideTopicEntry, bool) {
	lower := normalizeMCPGuideTopicKey(raw)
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

// normalizeContributesRecipeKey turns a raw topic such as "panels", "panel",
// "contributes/panels", or "contributes.panels" into the candidate recipe key.
func normalizeContributesRecipeKey(raw string) string {
	lower := normalizeMCPGuideTopicKey(raw)
	if lower == "" {
		return ""
	}
	switch {
	case strings.HasPrefix(lower, "contributes/"):
		lower = strings.TrimPrefix(lower, "contributes/")
	case strings.HasPrefix(lower, "contributes."):
		lower = strings.TrimPrefix(lower, "contributes.")
	}
	if lower == "panel" {
		return "panels"
	}
	if lower == "" || strings.ContainsAny(lower, "/. \t\r\n") {
		return ""
	}
	return lower
}

// extractEmbeddedRecipeSection scans the embedded 06-contributes-recipes.md for
// <!-- recipe:start <key> --> ... <!-- recipe:end <key> --> without hardcoding
// the list of contributes keys in Go.
func extractEmbeddedRecipeSection(doc, targetKey string) (string, bool) {
	if doc == "" || targetKey == "" {
		return "", false
	}
	lines := strings.Split(doc, "\n")
	capturing := false
	inFence := false
	var fenceChar byte
	fenceLen := 0
	var body []string

	for _, rawLine := range lines {
		line := strings.TrimSuffix(rawLine, "\r")
		trimmed := strings.TrimSpace(line)

		if inFence {
			if len(trimmed) >= fenceLen {
				allFence := true
				for i := 0; i < len(trimmed); i++ {
					if trimmed[i] != fenceChar {
						allFence = false
						break
					}
				}
				if allFence {
					inFence = false
					fenceChar = 0
					fenceLen = 0
				}
			}
			if capturing {
				body = append(body, line)
			}
			continue
		}

		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			ch := trimmed[0]
			n := 0
			for n < len(trimmed) && trimmed[n] == ch {
				n++
			}
			if n >= 3 {
				inFence = true
				fenceChar = ch
				fenceLen = n
			}
			if capturing {
				body = append(body, line)
			}
			continue
		}

		if markerKind, markerKey, ok := parseRecipeMarkerLine(trimmed); ok {
			if markerKind == "start" && markerKey == targetKey {
				capturing = true
				body = body[:0]
				continue
			}
			if markerKind == "end" && capturing && markerKey == targetKey {
				return strings.TrimSpace(strings.Join(body, "\n")), true
			}
		}

		if capturing {
			body = append(body, line)
		}
	}
	return "", false
}

func parseRecipeMarkerLine(trimmed string) (kind string, key string, ok bool) {
	if !strings.HasPrefix(trimmed, "<!--") || !strings.HasSuffix(trimmed, "-->") {
		return "", "", false
	}
	inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(trimmed, "<!--"), "-->"))
	fields := strings.Fields(inner)
	if len(fields) != 2 {
		return "", "", false
	}
	switch fields[0] {
	case "recipe:start":
		return "start", strings.ToLower(fields[1]), true
	case "recipe:end":
		return "end", strings.ToLower(fields[1]), true
	default:
		return "", "", false
	}
}

func formatRecipeSlice(locale, key, section string) string {
	if normalizeLocale(locale) == "en" {
		return fmt.Sprintf(
			"> Minimal runnable plugin recipe for mount point `contributes.%s` (sliced from `templates/06-contributes-recipes.md`; copy and adapt directly).\n\n%s\n\n---\nTip: Any other `contributes` key can also be passed as `topic` (or `contributes/<key>`) to fetch its minimal runnable example; see `reference/manifest-and-ui-schema` for the complete field reference.\n",
			key, section,
		)
	}
	return fmt.Sprintf(
		"> 以下为挂载点 `contributes.%s` 的最小可运行插件菜谱（切自 `templates/06-contributes-recipes.md`，可直接照抄再改）。\n\n%s\n\n---\n提示：其他挂载点同样可用键名（或 `contributes/<键>`）当 `topic` 取最小可跑示例；字段全表见 `reference/manifest-and-ui-schema`。\n",
		key, section,
	)
}

func formatMCPGuideTopicList(locale string) string {
	var sb strings.Builder
	if normalizeLocale(locale) == "en" {
		sb.WriteString("\n\n---\n## Available `get_plugin_guide` Topics\n")
		sb.WriteString("- Any `contributes` key (or `contributes/<key>` / `contributes.<key>`, e.g. `panels`, `status_items`, `menubar_items`, `file_viewers`; alias `panel` → `panels`): **Start here when you know the mount point** — returns that mount point's minimal runnable plugin (manifest + main.js + assets).\n")
		sb.WriteString("- Any API name — a host method (`host.notes.read`), a namespace (`host.fs`), a page structure (`UIPage`, `UICard`, `UIButton`) or a control kind (`segmented`, `kv`, `log_list`): **Look up exact fields here before writing code** — returns just that generated entry (permission, every param/field, return type, caveats). Only the listed fields exist.\n")
		sb.WriteString("- `types`: The full generated `block-plugin.d.ts` (all UI structures, controls and host methods as TypeScript).\n")
		sb.WriteString("- `router` (default): Architecture overview & user-intent routing table.\n")
		sb.WriteString("- `templates/01-single-file-tool` (aliases: `ui`, `settings`): Use when building a settings page, form, storage tool, or single-file utility.\n")
		sb.WriteString("- `templates/02-note-editor-ai` (aliases: `command`, `menu`, `editor`, `ai`): Use when reading/writing notes, editing selection, calling AI, or hooking note save.\n")
		sb.WriteString("- `templates/03-file-tree-and-open` (aliases: `file_tree`, `sidebar`, `open_file`): Use when handling non-Markdown files in the tree, sidebar context menus, or opening files in Block / OS apps.\n")
		sb.WriteString("- `templates/04-large-file-viewer` (aliases: `file_viewer`, `viewer`, `stage`): Use when letting Block open any file format in a tab (docx, xlsx, epub, PDF, images, video) or building a full-screen web stage.\n")
		sb.WriteString("- `templates/05-language-and-theme` (aliases: `language`, `theme`): Use when adding syntax highlighting grammars or Ocean Paper theme skins.\n")
		sb.WriteString("- `templates/06-contributes-recipes` (aliases: `recipes`, `cookbook`, `contributes`): Full cookbook with minimal runnable plugins for all 21 `contributes` mount points.\n")
		sb.WriteString("- `reference/host-api-reference` (alias: `host_api`): Look up any `host.*` method signature, permission, path rule, or error code.\n")
		sb.WriteString("- `reference/manifest-and-ui-schema` (alias: `manifest`): Look up `manifest.json` fields, 16 `UIItem` controls, 21 `contributes` schemas, and `window.blockView`.\n")
		sb.WriteString("- `reference/install-debug-and-store` (alias: `install`): Local MCP/paste install, troubleshooting errors, and publishing to the App Store.\n")
		sb.WriteString("- `README`: Plugin documentation overview and module index.\n")
		sb.WriteString("\nTip: Pass `locale: \"zh\"` or `\"en\"` if needed. MCP clients supporting Resources can also read `block://docs/<zh|en>/<path>.md` directly.\n")
		return sb.String()
	}
	sb.WriteString("\n\n---\n## 可用 `get_plugin_guide` 主题列表\n")
	sb.WriteString("- 任一 `contributes` 键名（或 `contributes/<键>` / `contributes.<键>`，如 `panels`、`status_items`、`menubar_items`、`file_viewers`；`panel` 自动指向 `panels`）：**知道要挂在哪里时首选**，直接返回该挂载点的最小可跑插件（manifest + main.js + 资源）。\n")
	sb.WriteString("- 任一接口名：宿主方法（`host.notes.read`）、命名空间（`host.fs`）、页面结构（`UIPage`、`UICard`、`UIButton`）或控件名（`segmented`、`kv`、`log_list`）：**写代码前先在这里查准字段**，只返回那一条生成的字典（权限、每个参数/字段、返回类型、注意事项）；没列出的字段就是不存在。\n")
	sb.WriteString("- `types`：完整的生成版 `block-plugin.d.ts`（全部页面结构、控件和宿主方法的 TypeScript 类型）。\n")
	sb.WriteString("- `router`（默认）：架构总览与按用户意图选文档的路由表。\n")
	sb.WriteString("- `templates/01-single-file-tool`（别名 `ui`、`settings`）：要做设置页小工具、表单、配置存储、弹提示时用。\n")
	sb.WriteString("- `templates/02-note-editor-ai`（别名 `command`、`menu`、`editor`、`ai`）：要读写/改写笔记、处理选区、调 AI 或监听保存时用。\n")
	sb.WriteString("- `templates/03-file-tree-and-open`（别名 `file_tree`、`sidebar`、`open_file`）：要让文件树识别非 MD 文件、加右键菜单、内开或调用系统软件打开时用。\n")
	sb.WriteString("- `templates/04-large-file-viewer`（别名 `file_viewer`、`viewer`、`stage`）：要让 Block 在标签页打开任意格式（docx/xlsx/epub/PDF/图片/视频）或做全屏网页舞台时用。\n")
	sb.WriteString("- `templates/05-language-and-theme`（别名 `language`、`theme`）：要加代码语法高亮或做主题皮肤时用。\n")
	sb.WriteString("- `templates/06-contributes-recipes`（别名 `recipes`、`cookbook`、`contributes`）：一次查看全部 21 类挂载点的最小可跑菜谱。\n")
	sb.WriteString("- `reference/host-api-reference`（别名 `host_api`）：查某个 `host.*` 宿主方法签名、权限、路径规则与错误码时用。\n")
	sb.WriteString("- `reference/manifest-and-ui-schema`（别名 `manifest`）：查 `manifest.json` 全字段、16 种控件、21 类扩展点与 `window.blockView` 时用。\n")
	sb.WriteString("- `reference/install-debug-and-store`（别名 `install`）：本机 MCP/粘贴安装、查错调试与上架商店时用。\n")
	sb.WriteString("- `README`：插件开发文档总入口与模块目录。\n")
	sb.WriteString("\n提示：可传 `locale: \"zh\"` 或 `\"en\"` 切换语言；支持 MCP Resources 的客户端也可直接读取 `block://docs/<zh|en>/<path>.md`。\n")
	return sb.String()
}

// mcpPluginGuide returns the single-source embedded Markdown documentation for
// the requested topic and locale ("zh" or "en"). Any contributes key name (or
// contributes/<key>, contributes.<key>, plus singular "panel") slices the
// matching minimal runnable plugin from templates/06-contributes-recipes.md.
func mcpPluginGuide(topic, locale string) (string, string) {
	lang := normalizeLocale(locale)
	if isMCPTypesTopic(topic) {
		if dts, ok := readEmbeddedPluginDoc("en", mcpTypesRelPath); ok {
			return "types", "```ts\n" + strings.TrimRight(dts, "\n") + "\n```\n"
		}
	}
	if entry, ok := resolveMCPGuideTopic(topic); ok {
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

	if recipeKey := normalizeContributesRecipeKey(topic); recipeKey != "" {
		if recipesDoc, ok := readEmbeddedPluginDoc(lang, mcpRecipesRelPath); ok {
			if section, found := extractEmbeddedRecipeSection(recipesDoc, recipeKey); found {
				return "contributes/" + recipeKey, formatRecipeSlice(lang, recipeKey, section)
			}
		}
	}

	if apiTopic, body, ok := lookupAPIRef(topic, lang); ok {
		return apiTopic, body
	}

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
