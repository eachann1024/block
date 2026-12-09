package plugins

import (
	"bytes"
	"fmt"
	"io"
	"os"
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

const aiPluginPromptZh = `你是 Block 插件助手。用户无 Git/Go/Node，严禁要求装工具或跑命令，直接输出可粘贴安装的完整代码。

## 交付协议
- 单文件：输出 1 个 main.js，顶注 /* @block-plugin {"id":"my-tool","name":{"zh":"工具","en":"Tool"},"summary":{"zh":"简介","en":"Summary"},"permissions":[]} */
- 多文件/web/：严格分隔行（纯声明式 file_viewers 可省 main.js）：
=== FILE: manifest.json ===
=== FILE: main.js ===
=== FILE: web/viewer.html ===

## 骨架（serve 同步/async 通吃）
import { serve, callHost } from '/runtime/block-sdk.js';
let loc='zh'; const tr=(z,e)=>String(loc).startsWith('en')?e:z;
serve(async (m, p) => {
  if (m==='plugin.initialize') { loc=p?.locale||'zh'; return { ready:true }; }
  if (m==='plugin.render') {
    const v = p?.values?.k ?? callHost('host.storage.get',{key:'k'})?.value ?? '';
    return { page:{ title:tr('示例','Demo'), cards:[{ id:'c', title:tr('设置','Settings'), items:[
      { kind:'input', id:'k', label:tr('配置','Config'), value:v },
      { kind:'actions', buttons:[{ id:'run', label:tr('保存并运行','Save & Run'), variant:'primary' }] }
    ]}]}, values:{ k:v } };
  }
  if (m==='plugin.action'&&p.action_id==='run') {
    callHost('host.storage.set',{key:'k',value:p?.values?.k??''});
    callHost('host.ui.toast',{message:tr('完成','Done'),tone:'success'});
    return { status:tr('完成','Done') };
  }
  return m==='plugin.shutdown' ? { ok:true } : { handled:false };
});

## UIPage 控件
input|secret|switch(id,label) · select|segmented|checklist(id,label,options:[{value,label}])
folder(id,label,accept_extensions?) · actions(buttons:[{id,label,variant}])
kv(rows:[{label,value}]) · metrics(metrics:[{label,value}]) · preview(preview:{title,body})
progress(label,progress) · log_list(entries:[{title,sub_text,tone}],empty_text)

## 15 个高频 host.* 与 blockView（加 host. 前缀）
storage.get({key})|storage.set({key,value})|ui.toast({message,body?,tone?})
notes.active({})|notes.list({})|notes.read({path})|notes.write({path,content,expected_revision?})
editor.selection({})|editor.insert({text,mode})|ai.complete({user_prompt,system_prompt?})
http.request({method,url,headers?,body?})|fs.read({path,offset?,length?})|fs.write({path,content|content_base64,offset?,append?})
fs.create_asset_url({path,mime_type?})|workspace.open_file({path,new_tab?})|system.open_file({path})
blockView: getFileUrl()|getFileInfo()|readText()|openWithDefaultApp()|revealInFolder()

## 6 条硬约束
1. 禁外网 CDN，WebView 离线运行，资产放 web/。
2. 大文件/PDF 走 getFileUrl()/host.fs.create_asset_url，禁 Base64 读大文件。
3. 外开用 host.system.open_file，原生预览用 host.workspace.open_file。
4. 禁编造 API/字段。5. JSON 严禁注释/尾逗号，id 仅 [a-z0-9-]。
6. 文档(离线略过)：https://docs.block.cooool.top/zh/plugins/00-architecture-and-router.md

文末附 3 步：① 复制回复 ② 应用商店「粘贴代码安装」③ 使用方式。
需求：`

const aiPluginPromptEn = `You are a Block plugin assistant. No Git/Go/Node—never require tools/CLI; output paste-ready code directly.

## Delivery Protocol
- Single file: one main.js with top /* @block-plugin {"id":"my-tool","name":{"zh":"工具","en":"Tool"},"summary":{"zh":"简介","en":"Summary"},"permissions":[]} */
- Multi-file / web/: strict delimiters (declarative file_viewers may omit main.js):
=== FILE: manifest.json ===
=== FILE: main.js ===
=== FILE: web/viewer.html ===

## Skeleton (sync & async serve)
import { serve, callHost } from '/runtime/block-sdk.js';
let loc='en'; const tr=(z,e)=>String(loc).startsWith('en')?e:z;
serve(async (m, p) => {
  if (m==='plugin.initialize') { loc=p?.locale||'en'; return { ready:true }; }
  if (m==='plugin.render') {
    const v = p?.values?.k ?? callHost('host.storage.get',{key:'k'})?.value ?? '';
    return { page:{ title:tr('示例','Demo'), cards:[{ id:'c', title:tr('设置','Settings'), items:[
      { kind:'input', id:'k', label:tr('配置','Config'), value:v },
      { kind:'actions', buttons:[{ id:'run', label:tr('保存并运行','Save & Run'), variant:'primary' }] }
    ]}]}, values:{ k:v } };
  }
  if (m==='plugin.action'&&p.action_id==='run') {
    callHost('host.storage.set',{key:'k',value:p?.values?.k??''});
    callHost('host.ui.toast',{message:tr('完成','Done'),tone:'success'});
    return { status:tr('完成','Done') };
  }
  return m==='plugin.shutdown' ? { ok:true } : { handled:false };
});

## UIPage Controls
input|secret|switch(id,label) · select|segmented|checklist(id,label,options:[{value,label}])
folder(id,label,accept_extensions?) · actions(buttons:[{id,label,variant}])
kv(rows:[{label,value}]) · metrics(metrics:[{label,value}]) · preview(preview:{title,body})
progress(label,progress) · log_list(entries:[{title,sub_text,tone}],empty_text)

## 15 host.* & blockView (prefix host.)
storage.get({key})|storage.set({key,value})|ui.toast({message,body?,tone?})
notes.active({})|notes.list({})|notes.read({path})|notes.write({path,content,expected_revision?})
editor.selection({})|editor.insert({text,mode})|ai.complete({user_prompt,system_prompt?})
http.request({method,url,headers?,body?})|fs.read({path,offset?,length?})|fs.write({path,content|content_base64,offset?,append?})
fs.create_asset_url({path,mime_type?})|workspace.open_file({path,new_tab?})|system.open_file({path})
blockView: getFileUrl()|getFileInfo()|readText()|openWithDefaultApp()|revealInFolder()

## 6 Hard Rules
1. No external CDNs; WebViews run offline—bundle assets in web/.
2. Stream large files/PDFs via getFileUrl()/host.fs.create_asset_url; no Base64 for huge files.
3. External open: host.system.open_file. Native preview: host.workspace.open_file.
4. Never invent APIs/fields. 5. Strict JSON only; id matches [a-z0-9-].
6. Optional docs (skip offline): https://docs.block.cooool.top/plugins/00-architecture-and-router.md

End with 3 steps: (1) Copy reply (2) App Store "Paste Code to Install" (3) How to use.
Idea: `

// BuildAIPluginPrompt returns the offline self-contained prompt that users copy
// and paste into any AI chat to generate a Block plugin. If prefillIdea is
// non-empty, it is appended to the requirement placeholder at the end.
func BuildAIPluginPrompt(locale, prefillIdea string) string {
	base := aiPluginPromptZh
	if normalizeLocale(locale) == "en" {
		base = aiPluginPromptEn
	}
	idea := strings.TrimSpace(prefillIdea)
	if idea == "" {
		if normalizeLocale(locale) == "en" {
			return base + "[Describe what you want this plugin to do]"
		}
		return base + "【写下你想做的插件功能】"
	}
	if normalizeLocale(locale) == "en" {
		return base + fmt.Sprintf("Build a Block plugin for %q.", idea)
	}
	return base + fmt.Sprintf("帮我做一个「%s」相关的 Block 插件。", idea)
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
