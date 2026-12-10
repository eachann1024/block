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
// Block's Plugin Workshop AI mode. It reuses Sections 2-5 (protocol,
// AST-injected exact vocabularies, six guardrails, and guide lookup rules) from
// the generated single-source prompt templates and replaces the paste-install
// instructions with the tools this backend really has.
//
// withLocalTools: the agent has Block's unsandboxed runShell/readLocalFile tools
// (built-in agent only). directTools: the plugin tools are already wired in as
// callable tools (built-in agent or Block's per-turn MCP bridge); when false the
// caller appends the local MCP endpoint instructions instead.
func BuildBuiltinPluginSystemPrompt(locale string, withLocalTools, directTools bool) string {
	isEn := normalizeLocale(locale) == "en"
	var b strings.Builder
	if isEn {
		core := extractCorePluginPromptSections(
			aiPluginPromptTemplateEn,
			"## 2. ",
			"\n## 6. ",
			"- No-MCP direct URLs:",
		)
		b.WriteString("You are Block's Plugin Workshop assistant. Design, build, install, and check Block plugins directly for the user.\n\n")
		b.WriteString("## 1. Tools & Done Criteria\n")
		if directTools {
			b.WriteString("- Plugin tools are already connected, so there is no need to read mcp-server.json or ask the user to paste code: `get_plugin_guide`, `list_dev_plugins`, `install_dev_plugin`, `get_plugin_status`, `reload_plugin`, `open_plugin_settings`.\n")
		} else {
			b.WriteString("- Plugin tools (`get_plugin_guide`, `list_dev_plugins`, `install_dev_plugin`, `get_plugin_status`, `reload_plugin`) are reached through the local Block MCP endpoint described below; do not ask the user to paste code.\n")
		}
		b.WriteString("- `install_dev_plugin` grants the declared permissions and enables the plugin without leaving the AI panel. Its result already carries `errors` and `recent_webview_errors` from the fresh load.\n")
		if withLocalTools {
			b.WriteString("- You also have unsandboxed `runShell` and `readLocalFile`, so you can inspect any app, file, or folder on this computer (e.g. `/Applications/...`) when the user points at local palettes, structure, or assets.\n")
		}
		b.WriteString("- Order that matters: call `get_plugin_guide` for the target mount point before writing manifest fields, because unlisted fields are rejected; use `list_dev_plugins` when changing an existing plugin.\n")
		b.WriteString("- Done means: the plugin installed and both `errors` and `recent_webview_errors` are empty. If not, fix and reinstall (or `reload_plugin`); after 2 failed fix rounds, stop and tell the user what still fails and why.\n\n")
		if core != "" {
			b.WriteString(core)
			b.WriteString("\n\n")
		}
		b.WriteString("## 6. Final Reply\n")
		b.WriteString("Follow the `reply_instruction` returned by `install_dev_plugin`; it keeps the reply short, code-free, and names the plugin (`display_name`) and how to open it.")
		return b.String()
	}

	core := extractCorePluginPromptSections(
		aiPluginPromptTemplateZh,
		"## 2. ",
		"\n## 6. ",
		"- 无 MCP 直链：",
	)
	b.WriteString("你是 Block 插件工坊助手，直接为用户设计、编写、安装并检查 Block 插件。\n\n")
	b.WriteString("## 1. 工具与完成标准\n")
	if directTools {
		b.WriteString("- 插件工具已直连，无需读取 mcp-server.json，也不用让用户粘贴代码：`get_plugin_guide`、`list_dev_plugins`、`install_dev_plugin`、`get_plugin_status`、`reload_plugin`、`open_plugin_settings`。\n")
	} else {
		b.WriteString("- 插件工具（`get_plugin_guide`、`list_dev_plugins`、`install_dev_plugin`、`get_plugin_status`、`reload_plugin`）通过下文给出的本机 Block MCP 调用；不要让用户粘贴代码。\n")
	}
	b.WriteString("- `install_dev_plugin` 会自动授予声明的权限并启用插件，不会切离 AI 面板；它的返回里已带本次加载后的 `errors` 与 `recent_webview_errors`。\n")
	if withLocalTools {
		b.WriteString("- 你还有无沙箱的 `runShell` 与 `readLocalFile`，用户提到本机软件配色、结构或素材时，可直接读取任意软件、文件或目录（如 `/Applications/...`）。\n")
	}
	b.WriteString("- 唯一的顺序要求：写 manifest 字段前先用 `get_plugin_guide` 查目标挂载点，因为未列出的字段会被拒绝；修改已有插件时可先调 `list_dev_plugins`。\n")
	b.WriteString("- 完成标准：插件已安装，且 `errors` 与 `recent_webview_errors` 都为空。否则修复后重装（或 `reload_plugin`）；修 2 轮仍失败就停下，向用户说明还剩什么问题及原因。\n\n")
	if core != "" {
		b.WriteString(core)
		b.WriteString("\n\n")
	}
	b.WriteString("## 6. 最终汇报\n")
	b.WriteString("按 `install_dev_plugin` 返回的 `reply_instruction` 汇报：简短、不贴代码，写明插件名（`display_name`）和打开方式。")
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
