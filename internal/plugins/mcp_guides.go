package plugins

import "strings"

// mcpPluginGuide returns offline-embedded, compact plugin development guides
// for the MCP `get_plugin_guide` tool so packaged desktop builds work 100%
// offline without fetching remote docs.
func mcpPluginGuide(topic string) (string, string) {
	switch strings.ToLower(strings.TrimSpace(topic)) {
	case "", "router", "overview":
		return "router", mcpGuideRouter
	case "file_viewer", "file_viewers", "viewer":
		return "file_viewer", mcpGuideFileViewer
	case "panel", "panels", "ui", "uipage", "settings":
		return "panel", mcpGuidePanel
	case "command", "commands", "menu", "menus":
		return "command", mcpGuideCommand
	case "host_api", "host", "api", "sdk":
		return "host_api", mcpGuideHostAPI
	case "manifest", "schema":
		return "manifest", mcpGuideManifest
	default:
		return "router", "Unknown topic `" + strings.TrimSpace(topic) + "`. Available topics: router, file_viewer, panel, command, host_api, manifest.\n\n" + mcpGuideRouter
	}
}

const mcpGuideRouter = `# Block Plugin Development Router (Offline MCP Guide)

## Architecture
- Sandbox logic: entry.js (ES module importing '/runtime/block-sdk.js', sync or async serve()) or entry.wasm inside embedded wazero + quickjs-ng.
- Offline WebViews: contributes.file_viewers and contributes.stages run at block-plugin://<id>/ with NO external network / CDN / WebSocket. Bundle all JS/CSS inside web/.
- Local dev track (apps-dev/<id>/): lenient manifest validation (single-string name/summary allowed, default icon allowed, ui:* permissions optional). First install enables automatically after any sensitive permission confirmation.

## Choose Your Topic (call get_plugin_guide with topic)
- "file_viewer": Declarative custom file viewers (zero main.js, zero permissions read-only, window.blockView.getFileUrl() Range streaming for large files/PDFs).
- "panel": UIPage declarative settings_page & right sidebar panels (16 controls, actions, values, storage).
- "command": Commands, shortcuts, titlebar_buttons, sidebar_menu, tab_menu, editor_menu, page_menu, status_items, menubar_items.
- "host_api": All high-frequency host.* RPC methods, permissions, path rules, large-file streaming, native vs external file open.
- "manifest": Complete manifest.json schema, permissions list, lenient vs strict rules.

## Hard Rules
1. Never use external CDNs (<script src="https://...">) in web/ HTML.
2. Stream large files/PDFs via window.blockView.getFileUrl() (file_viewers) or host.fs.create_asset_url({path}) (stages). Never Base64-read multi-MB files into JS.
3. Native Block preview: host.workspace.open_file({path, new_tab}). OS default app: host.system.open_file({path}).
4. Strict valid JSON in manifest.json (no comments, no trailing commas). id must match ^[a-z0-9][a-z0-9-]{1,47}$.
5. Workflow with Block MCP: install_dev_plugin(id, files) -> get_plugin_status(id) -> fix errors if any -> reload_plugin(id).
`

const mcpGuideFileViewer = `# Block File Viewer Guide (contributes.file_viewers)

Declarative file_viewers need NO main.js and NO permissions for read-only viewing.
Matching extensions automatically appear in the file tree (even when HideNonMarkdownFiles is on) and register in OS "Open With".

## Minimal manifest.json
{
  "app": "blockmd",
  "id": "csv-viewer",
  "name": { "zh": "CSV 查看器", "en": "CSV Viewer" },
  "version": "0.1.0",
  "summary": { "zh": "表格预览 CSV 文件", "en": "Preview CSV files as tables" },
  "permissions": [],
  "contributes": {
    "file_viewers": [
      {
        "id": "csv-table",
        "title": { "zh": "表格视图", "en": "Table View" },
        "extensions": [".csv", ".tsv"],
        "entry": "web/viewer.html",
        "editable": false
      }
    ]
  }
}

## Offline WebView API (window.blockView)
- window.blockView.getFileUrl(): string -> same-origin /__block_file__ URL supporting HTTP Range streaming (ideal for PDF, video, audio, large binaries).
- window.blockView.getFileInfo(): Promise<{ path, name, size, ext, mtime, editable }>
- window.blockView.readText(): Promise<string> (convenient for small/medium text files).
- window.blockView.writeText(content): Promise<void> (requires editable: true + notes:write or fs:write permission).
- window.blockView.openWithDefaultApp(): Promise<void>
- window.blockView.revealInFolder(): Promise<void>
- Theme: document.documentElement.dataset.theme is "light" or "dark"; listen to 'block:theme' custom event.

## Rules
- Put all CSS/JS/fonts inside web/. No external CDN URLs.
- For PDFs/media/large files, always fetch(window.blockView.getFileUrl()) or pass it to <video>/<audio>/PDF.js.
`

const mcpGuidePanel = `# Block UIPage & Panels Guide

## Minimal main.js Skeleton (sync or async serve)
import { serve, callHost } from '/runtime/block-sdk.js';

let loc = 'zh';
const tr = (zh, en) => (String(loc).startsWith('en') ? en : zh);

serve(async (method, params) => {
  if (method === 'plugin.initialize') {
    loc = params?.locale || 'zh';
    return { ready: true };
  }
  if (method === 'plugin.render') {
    const val = params?.values?.k ?? callHost('host.storage.get', { key: 'k' })?.value ?? '';
    return {
      page: {
        title: tr('示例插件', 'Demo Plugin'),
        cards: [
          {
            id: 'main',
            title: tr('设置', 'Settings'),
            items: [
              { kind: 'input', id: 'k', label: tr('配置项', 'Setting'), value: val },
              { kind: 'actions', buttons: [{ id: 'run', label: tr('保存并运行', 'Save & Run'), variant: 'primary' }] }
            ]
          }
        ]
      },
      values: { k: val }
    };
  }
  if (method === 'plugin.action' && params?.action_id === 'run') {
    const next = String(params?.values?.k ?? '');
    callHost('host.storage.set', { key: 'k', value: next });
    callHost('host.ui.toast', { message: tr('已保存', 'Saved'), tone: 'success' });
    return { status: tr('完成', 'Done') };
  }
  if (method === 'plugin.shutdown') return { ok: true };
  return { handled: false };
});

## Supported UIPage Controls (items[].kind)
- input / secret / switch: { kind, id, label, placeholder?, value? }
- select / segmented / checklist: { kind, id, label, options: [{ value, label }], value? }
- folder: { kind: 'folder', id, label, accept_extensions?: ['.csv'] }
- actions: { kind: 'actions', buttons: [{ id, label, variant?: 'primary'|'secondary'|'danger' }] }
- kv: { kind: 'kv', rows: [{ label, value }] }
- metrics: { kind: 'metrics', metrics: [{ label, value }] }
- preview: { kind: 'preview', preview: { title, body } }
- progress: { kind: 'progress', label, progress: 0.5 }
- log_list: { kind: 'log_list', entries: [{ title, sub_text?, tone? }], empty_text? }
- notice / divider / group

## Right Sidebar Panel
Declare contributes.panels: [{ "id": "my-panel", "title": { "zh": "面板", "en": "Panel" }, "icon": "sparkles" }]
Handle method === 'plugin.render' with params.surface === 'panel:my-panel'.
`

const mcpGuideCommand = `# Block Commands & Menus Guide

## Declaring Commands & Menus in manifest.json
{
  "contributes": {
    "commands": [
      { "id": "run-tool", "title": { "zh": "执行工具", "en": "Run Tool" }, "shortcut": "CmdOrCtrl+Shift+K" }
    ],
    "titlebar_buttons": [
      { "id": "btn-run", "command": "run-tool", "title": { "zh": "工具", "en": "Tool" }, "icon": "sparkles" }
    ],
    "sidebar_menu": [
      { "command": "run-tool", "title": { "zh": "用插件处理", "en": "Process with Plugin" }, "when": "file" }
    ],
    "editor_menu": [
      { "command": "run-tool", "title": { "zh": "处理选中文本", "en": "Process Selection" } }
    ]
  }
}

## Handling plugin.command in main.js
serve(async (method, params) => {
  if (method === 'plugin.command' && params?.command_id === 'run-tool') {
    const targetPath = params?.path || params?.context?.path || '';
    const active = callHost('host.notes.active', {});
    callHost('host.ui.toast', { message: 'Triggered: ' + (targetPath || active?.path || 'workspace'), tone: 'info' });
    return { ok: true };
  }
  ...
});

## Other Extension Points
- tab_menu, page_menu, sidebar_sections, status_items, menubar_items, stages.
- For interactive HTML canvas, declare contributes.stages: [{ "id": "canvas", "title": {...}, "entry": "web/stage.html" }] and call callHost('host.stage.open', { stage_id: 'canvas', title: '...' }).
`

const mcpGuideHostAPI = `# Block Host API Quick Reference (callHost('host.<method>', params))

## Default-Allowed (No sensitive permission needed)
- host.storage.get({ key }) -> { value, exists }
- host.storage.set({ key, value }) -> { ok }
- host.storage.delete({ key }) -> { ok }
- host.ui.toast({ message, body?, tone?: 'info'|'success'|'warning'|'error' })
- host.ui.set_background_error({ key, label, detail?, severity? }) / host.ui.clear_background_error({ key })
- host.log({ level?: 'info'|'warn'|'error', message })
- host.workspace.open_file({ path, new_tab? }) -> opens file in Block native viewer/editor
- host.system.open_file({ path }) -> opens local doc/media in OS default app (safe allowlist, blocks executables)
- host.stage.open({ stage_id, title?, initial_data? }) / host.stage.emit({ stage_id, event, data })

## Permission-Gated APIs
- notes:read:
  - host.notes.active({}) -> { path, notebook_root, title, revision }
  - host.notes.list({ folder? }) -> { notes: [...] }
  - host.notes.read({ path }) -> { content, revision, path }
- notes:write:
  - host.notes.write({ path, content, expected_revision? }) -> { ok, revision }
- editor:read / editor:write:
  - host.editor.selection({}) -> { text, start, end }
  - host.editor.insert({ text, mode?: 'replace'|'insert'|'append' })
- fs:read / fs:write (sensitive):
  - host.fs.read({ path, offset?, length? }) -> { content, content_base64, size, eof }
  - host.fs.write({ path, content|content_base64, offset?, append? })
  - host.fs.list({ path }) / host.fs.stat({ path })
  - host.fs.create_asset_url({ path, mime_type? }) -> { url } (zero-copy /__asset/<token>/<name> for stages)
- ai:complete:
  - host.ai.complete({ user_prompt, system_prompt?, max_tokens? }) -> { text }
- network (sensitive, requires network_domains allowlist in manifest):
  - host.http.request({ method, url, headers?, body?, timeout_ms? }) -> { status, headers, body }
- system:exec (sensitive, requires exec_allowlist in manifest, NO shells):
  - host.exec.run({ program, args?, cwd?, timeout_ms? }) -> { exit_code, stdout, stderr }
`

const mcpGuideManifest = `# Block manifest.json Schema & Permissions

## Minimal Valid Manifest (JS Plugin)
{
  "app": "blockmd",
  "id": "my-tool",
  "name": { "zh": "我的工具", "en": "My Tool" },
  "version": "0.1.0",
  "summary": { "zh": "一句话功能简介", "en": "One-line summary" },
  "entry": { "js": "main.js" },
  "surfaces": ["settings_page"],
  "permissions": []
}

## Key Fields
- app: must be "blockmd".
- id: lowercase slug matching ^[a-z0-9][a-z0-9-]{1,47}$ (never "block-diagnostics").
- entry: { "js": "main.js" } or { "wasm": "plugin.wasm" }. Omit entry for pure declarative file_viewers / languages / themes. NEVER use entry.command (retired).
- surfaces: ["settings_page"] if plugin provides a Settings UIPage.
- permissions:
  - Standard: "notes:read", "notes:write", "editor:read", "editor:write", "ai:complete", "events:note_saved"
  - Sensitive (requires native user confirmation dialog in Block):
    - "fs:read", "fs:write"
    - "network" (must also declare "network_domains": ["api.example.com"])
    - "system:exec" (must also declare "exec_allowlist": ["ffmpeg"], shells like bash/sh/cmd/powershell/python/node are forbidden)
    - "secrets"
- permission_reasons: optional map of permission -> { "zh": "...", "en": "..." }.

## Local Dev Track vs Public Store
- Local dev (apps-dev/): allows single-string name/summary, omitting icon, async serve(), and omits ui:* permissions.
- Public Store (block-plugin-check -bilingual): requires bilingual name/summary, zero Emoji, valid manifest.icon, README.md & README.en.md.
`
