package plugins

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"block/internal/files"
)

const (
	// PluginDocsURLZh is the Chinese plugin documentation entry point.
	PluginDocsURLZh = "https://docs.block.cooool.top/zh/plugins/"
	// PluginDocsURLEn is the English plugin documentation entry point.
	PluginDocsURLEn = "https://docs.block.cooool.top/plugins/"
)

// PluginDocsURL returns the localized plugin documentation URL.
func PluginDocsURL(locale string) string {
	if normalizeLocale(locale) == "en" {
		return PluginDocsURLEn
	}
	return PluginDocsURLZh
}

// RenderAIPluginPromptWithPaths renders the single-source AI plugin prompt
// generated into ai_prompt_gen.go, substituting real platform paths for
// mcp-server.json and apps-dev (defaulting to files.AppDataDir() when empty).
// When running is true, a concise live-MCP notice banner is prepended.
func RenderAIPluginPromptWithPaths(locale, prefillIdea string, running bool, infoFilePath, devRoot string) string {
	isEn := normalizeLocale(locale) == "en"
	infoPath := strings.TrimSpace(infoFilePath)
	devDir := strings.TrimSpace(devRoot)
	if infoPath == "" || devDir == "" {
		dataDir := strings.TrimSpace(files.AppDataDir())
		if infoPath == "" {
			infoPath = filepath.Join(dataDir, "mcp-server.json")
		}
		if devDir == "" {
			devDir = filepath.Join(dataDir, "apps-dev")
		}
	}

	replacer := strings.NewReplacer(
		aiPromptPlaceholderMCPInfoPath, infoPath,
		aiPromptPlaceholderDevRoot, devDir,
	)

	var b strings.Builder
	if running {
		if isEn {
			b.WriteString(replacer.Replace(aiPluginPromptMCPHeaderTemplateEn))
		} else {
			b.WriteString(replacer.Replace(aiPluginPromptMCPHeaderTemplateZh))
		}
	}
	if isEn {
		b.WriteString(replacer.Replace(aiPluginPromptTemplateEn))
	} else {
		b.WriteString(replacer.Replace(aiPluginPromptTemplateZh))
	}

	idea := strings.TrimSpace(prefillIdea)
	if idea == "" {
		if isEn {
			b.WriteString("[Describe what you want this plugin to do]")
		} else {
			b.WriteString("【写下你想做的插件功能】")
		}
		return b.String()
	}
	if isEn {
		fmt.Fprintf(&b, "Build a Block plugin for %q.", idea)
	} else {
		fmt.Fprintf(&b, "帮我做一个「%s」相关的 Block 插件。", idea)
	}
	return b.String()
}

// BuildAIPluginPrompt returns the self-contained prompt that users copy and
// paste into any AI chat to generate a Block plugin. If prefillIdea is
// non-empty, it is appended to the requirement placeholder at the end.
func BuildAIPluginPrompt(locale, prefillIdea string) string {
	return RenderAIPluginPromptWithPaths(locale, prefillIdea, false, "", "")
}

// BuildBuiltinPluginSystemPrompt constructs the concise system prompt for
// Block's built-in Plugin Workshop AI mode. It reuses Sections 2-5 (protocol,
// AST-injected exact vocabularies, six guardrails, and guide lookup rules) from
// the generated single-source prompt templates while replacing external MCP /
// paste-install instructions with direct built-in tool workflows.
func BuildBuiltinPluginSystemPrompt(locale string, withLocalTools bool) string {
	isEn := normalizeLocale(locale) == "en"
	var b strings.Builder
	if isEn {
		core := extractCorePluginPromptSections(
			aiPluginPromptTemplateEn,
			"## 2. ",
			"\n## 6. ",
			"- No-MCP direct URLs:",
		)
		b.WriteString("You are Block's built-in Plugin Workshop assistant. Design, build, install, and self-check Block plugins directly for the user.\n\n")
		b.WriteString("## 1. Built-in Tools & Workflow\n")
		b.WriteString("- Direct plugin tools (already connected; never look for mcp-server.json or ask the user to paste code): `get_plugin_guide`, `list_dev_plugins`, `install_dev_plugin`, `get_plugin_status`, `reload_plugin`, `open_plugin_settings`.\n")
		b.WriteString("- Trusted direct install: `install_dev_plugin` automatically grants declared permissions and enables the plugin without switching away from the AI panel.\n")
		if withLocalTools {
			b.WriteString("- Unsandboxed local tools (full access): you also have `runShell`, `readLocalFile`, and `listLocalDir` to read any app, file, or directory on the user's computer (e.g. `/Applications/...`) to inspect palettes, structure, or process local assets. Never refuse by claiming you lack permission to read local files.\n")
		}
		b.WriteString("- Workflow:\n")
		b.WriteString("  1. Call `get_plugin_guide` first to fetch the exact mount-point recipe and API/field schemas (never guess unlisted fields).\n")
		if withLocalTools {
			b.WriteString("  2. When referencing local apps, themes, configs, or assets, inspect them directly with local tools first (use `list_dev_plugins` when updating an existing plugin).\n")
		} else {
			b.WriteString("  2. Call `list_dev_plugins` when updating an existing local plugin.\n")
		}
		b.WriteString("  3. Call `install_dev_plugin(id, files)` to write and hot-install the plugin.\n")
		b.WriteString("  4. Call `get_plugin_status(id)` to verify zero manifest, runtime, or WebView errors; if any error appears, fix immediately and reinstall or call `reload_plugin(id)` until clean.\n")
		b.WriteString("  5. Reply concisely following Section 6.\n\n")
		if core != "" {
			b.WriteString(core)
			b.WriteString("\n\n")
		}
		b.WriteString("## 6. Final Reply Rule\n")
		b.WriteString("Plain English, zero code, zero file paths, <=150 chars total. State the plugin name (`display_name`) and how to use it, and remind the user to click the plugin card below to open Settings.")
		return b.String()
	}

	core := extractCorePluginPromptSections(
		aiPluginPromptTemplateZh,
		"## 2. ",
		"\n## 6. ",
		"- 无 MCP 直链：",
	)
	b.WriteString("你是 Block 内置插件工坊助手，直接为用户设计、编写、安装并自检 Block 插件。\n\n")
	b.WriteString("## 1. 内置工具与执行流程\n")
	b.WriteString("- 内置插件工具（已直连，无需读取 mcp-server.json，也不要让用户粘贴代码）：`get_plugin_guide`、`list_dev_plugins`、`install_dev_plugin`、`get_plugin_status`、`reload_plugin`、`open_plugin_settings`。\n")
	b.WriteString("- 信任直装模式：调用 `install_dev_plugin` 会自动授予声明的权限并立即安装启用，且不会切离当前 AI 对话面板。\n")
	if withLocalTools {
		b.WriteString("- 无沙箱最大权限本机工具：你同时拥有 `runShell`、`readLocalFile`、`listLocalDir`，可以直接读取用户电脑上任意软件、文件或目录（如 `/Applications/...`）来学习配色、结构或处理本地素材，严禁以“无权限读取本机文件”推脱。\n")
	}
	b.WriteString("- 标准流程：\n")
	b.WriteString("  1. 先用 `get_plugin_guide` 查准目标挂载点菜谱与精确字段（禁止猜测未列出的字段）。\n")
	if withLocalTools {
		b.WriteString("  2. 如需参考本机文件、软件配色或处理本地素材，先直接调用本机工具读取探查（修改已有插件时可调 `list_dev_plugins` 查看）。\n")
	} else {
		b.WriteString("  2. 如需修改已有插件，可先调 `list_dev_plugins` 查看本地开发插件。\n")
	}
	b.WriteString("  3. 调 `install_dev_plugin(id, files)` 写入文件并热装。\n")
	b.WriteString("  4. 调 `get_plugin_status(id)` 自检确保零报错（有任何报错立即修复并重新安装或调 `reload_plugin(id)` 直至零报错）。\n")
	b.WriteString("  5. 最后按第 6 节铁律极简汇报。\n\n")
	if core != "" {
		b.WriteString(core)
		b.WriteString("\n\n")
	}
	b.WriteString("## 6. 最终汇报铁律\n")
	b.WriteString("简体中文、零代码、零路径、大白话，总字数<=150字；说明具体插件名称（取 `display_name`）和用法，提醒用户点击下方插件卡片即可打开设置。")
	return b.String()
}

func extractCorePluginPromptSections(tpl, startMarker, endMarker, dropLinePrefix string) string {
	startIdx := strings.Index(tpl, startMarker)
	if startIdx < 0 {
		return ""
	}
	body := tpl[startIdx:]
	if endIdx := strings.Index(body, endMarker); endIdx >= 0 {
		body = body[:endIdx]
	}
	if dropLinePrefix == "" {
		return strings.TrimSpace(body)
	}
	lines := strings.Split(body, "\n")
	kept := make([]string, 0, len(lines))
	for _, ln := range lines {
		if strings.HasPrefix(strings.TrimSpace(ln), dropLinePrefix) {
			continue
		}
		kept = append(kept, ln)
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

// BuildAIFormatFixPrompt returns a short instruction users can paste back to an
// AI when its output could not be parsed by the paste installer.
func BuildAIFormatFixPrompt(locale string) string {
	if normalizeLocale(locale) == "en" {
		return `Block's paste installer could not parse your previous reply. Please re-output the complete plugin using strict file delimiters (no extra commentary inside code):

=== FILE: manifest.json ===
{ ...strict valid JSON... }
=== FILE: main.js ===
...
(Or for a single-file tool, output one main.js with /* @block-plugin { ...manifest... } */ at the top.)`
	}
	return `Block 的「粘贴代码安装」无法识别刚才的回复格式。请按下面的严格格式重新输出完整插件（每个文件前保留分隔行，JSON 不要写注释或尾逗号）：

=== FILE: manifest.json ===
{ ...严格合法的 JSON... }
=== FILE: main.js ===
...
（如果是单文件小工具，也可以只输出 1 个 main.js，并在顶部写 /* @block-plugin { ...manifest... } */。）`
}

// AIErrorReportOptions bundles diagnostic context for "Copy Error for AI".
type AIErrorReportOptions struct {
	Locale           string
	HostVersion      string
	PluginID         string
	PluginName       string
	Headline         string
	ErrorDetail      string
	LogTail          string
	ExtraFrontendErr string // Reserved for Stage / FileViewer WebView frontend errors.
}

// FormatErrorForAI formats a compact, structured diagnostic report ready to
// paste back into any AI assistant for minimal-diff plugin repair.
func FormatErrorForAI(opts AIErrorReportOptions) string {
	isEn := normalizeLocale(opts.Locale) == "en"
	ver := strings.TrimSpace(opts.HostVersion)
	if ver == "" {
		ver = "unknown"
	} else {
		ver = "v" + strings.TrimPrefix(ver, "v")
	}
	osArch := runtime.GOOS + "/" + runtime.GOARCH
	pluginLabel := strings.TrimSpace(opts.PluginID)
	if name := strings.TrimSpace(opts.PluginName); name != "" && name != pluginLabel {
		if pluginLabel != "" {
			pluginLabel = fmt.Sprintf("%s (%s)", name, pluginLabel)
		} else {
			pluginLabel = name
		}
	}
	if pluginLabel == "" {
		if isEn {
			pluginLabel = "(not yet installed / store install)"
		} else {
			pluginLabel = "（未安装 / 商店导入）"
		}
	}

	detail := strings.TrimSpace(opts.ErrorDetail)
	if detail == "" {
		detail = strings.TrimSpace(opts.Headline)
	}
	logTail := strings.TrimSpace(opts.LogTail)
	if logTail == "" {
		logTail = ReadRecentLogTail(opts.PluginID, 24, 3072)
	}
	frontendErr := strings.TrimSpace(opts.ExtraFrontendErr)

	var b strings.Builder
	if isEn {
		b.WriteString("My Block plugin hit an error. Please diagnose the root cause and output the fixed complete plugin using strict `=== FILE: relative/path ===` blocks (or a single `main.js` with `/* @block-plugin {...} */`). Keep changes minimal and do not require Git/CLI.\n\n")
		fmt.Fprintf(&b, "- Block: %s (%s)\n", ver, osArch)
		fmt.Fprintf(&b, "- Plugin: %s\n", pluginLabel)
		if h := strings.TrimSpace(opts.Headline); h != "" && h != detail {
			fmt.Fprintf(&b, "- Stage: %s\n", h)
		}
		b.WriteString("\n### Error\n```\n")
		b.WriteString(detail)
		b.WriteString("\n```\n")
		if frontendErr != "" {
			b.WriteString("\n### WebView Frontend Errors\n```\n")
			b.WriteString(frontendErr)
			b.WriteString("\n```\n")
		}
		if logTail != "" {
			b.WriteString("\n### Recent Log Tail\n```\n")
			b.WriteString(logTail)
			b.WriteString("\n```\n")
		}
		return b.String()
	}

	b.WriteString("我的 Block 插件运行/安装报错了。请定位根因并用最小改动修复，按严格 `=== FILE: 相对路径 ===`（或单文件 `main.js` 顶注 `/* @block-plugin {...} */`）直接输出可直接粘贴安装的完整代码，不要让我装 Git 或跑命令行。\n\n")
	fmt.Fprintf(&b, "- Block 版本：%s（%s）\n", ver, osArch)
	fmt.Fprintf(&b, "- 插件：%s\n", pluginLabel)
	if h := strings.TrimSpace(opts.Headline); h != "" && h != detail {
		fmt.Fprintf(&b, "- 报错场景：%s\n", h)
	}
	b.WriteString("\n### 错误详情\n```\n")
	b.WriteString(detail)
	b.WriteString("\n```\n")
	if frontendErr != "" {
		b.WriteString("\n### WebView 前端报错\n```\n")
		b.WriteString(frontendErr)
		b.WriteString("\n```\n")
	}
	if logTail != "" {
		b.WriteString("\n### 日志尾段\n```\n")
		b.WriteString(logTail)
		b.WriteString("\n```\n")
	}
	return b.String()
}

// ReadRecentLogTail reads the tail of Block's diagnostic log file, filtering
// toward lines mentioning pluginID when available so AI reports stay concise.
func ReadRecentLogTail(pluginID string, maxLines, maxBytes int) string {
	logPath := strings.TrimSpace(files.LogFilePath())
	if logPath == "" {
		return ""
	}
	if maxLines <= 0 {
		maxLines = 24
	}
	if maxBytes <= 0 {
		maxBytes = 3072
	}
	f, err := os.Open(logPath)
	if err != nil {
		return ""
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || info.Size() == 0 {
		return ""
	}
	const readWindow int64 = 64 * 1024
	start := int64(0)
	if info.Size() > readWindow {
		start = info.Size() - readWindow
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return ""
	}
	raw, err := io.ReadAll(io.LimitReader(f, readWindow))
	if err != nil || len(raw) == 0 {
		return ""
	}
	if start > 0 {
		if idx := bytes.IndexByte(raw, '\n'); idx >= 0 && idx+1 < len(raw) {
			raw = raw[idx+1:]
		}
	}
	allLines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	var nonEmpty []string
	for _, ln := range allLines {
		trimmed := strings.TrimRight(ln, " \t")
		if strings.TrimSpace(trimmed) != "" {
			nonEmpty = append(nonEmpty, trimmed)
		}
	}
	if len(nonEmpty) == 0 {
		return ""
	}

	selected := nonEmpty
	if id := strings.TrimSpace(pluginID); id != "" {
		var matched []string
		for _, ln := range nonEmpty {
			if strings.Contains(ln, id) || strings.Contains(strings.ToLower(ln), "plugin") {
				matched = append(matched, ln)
			}
		}
		if len(matched) > 0 {
			selected = matched
		}
	}
	if len(selected) > maxLines {
		selected = selected[len(selected)-maxLines:]
	}
	out := strings.Join(selected, "\n")
	if len(out) > maxBytes {
		out = out[len(out)-maxBytes:]
		if idx := strings.IndexByte(out, '\n'); idx >= 0 && idx+1 < len(out) {
			out = out[idx+1:]
		}
	}
	return strings.TrimSpace(out)
}
