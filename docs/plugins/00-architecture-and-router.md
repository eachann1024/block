<!-- ai-guide:skip-start -->
# 00 · Architecture & Router (L0 Master Map)

> [← Plugin Docs](README.md) · [Template 01 →](templates/01-single-file-tool.md) · [Host API Ref](reference/host-api-reference.md)

---
<!-- ai-guide:skip-end -->

## 1. Architecture & Zero-Manual Flow

```text
User Action (Tree/Tab/Menu/Palette/Titlebar/Settings/Menubar)
                             |
                             v
+-------------------------------------------------------------+
| Block Host (Go · Ocean Paper): Registry · Grants · Viewer   |
+-------------+---------------------------------+-------------+
              | Bidirectional JSON-RPC 2.0      | Offline block-plugin://<id>/
              v                                 v
+---------------------------+  +------------------------------+
| entry.js / entry.wasm     |  | file_viewers / stages        |
| wazero+quickjs-ng sandbox |<>| Offline WebView (No Net/WS)  |
| - Off-heap up to 3 GiB    |  | - file_viewers: __block_file |
| - Sync & async serve() OK |  |   Range (zero main.js OK)    |
| - Read-only /plugin, /rt  |  | - stages: create_asset_url() |
+---------------------------+  +------------------------------+
```

- **Zero-Manual Flow**:
  1. **Local MCP**: Block auto-serves `127.0.0.1` HTTP MCP (`get_plugin_guide` reads SSOT docs, `list_dev_plugins`, `install_dev_plugin`, `get_plugin_status`, `reload_plugin`, `open_plugin_settings`).
  2. **No MCP Mounted**: Read `<BlockAppData>/mcp-server.json` (don't print its token: it controls local plugins) to call HTTP MCP directly, or write `<BlockAppData>/apps-dev/<id>/` for host auto-takeover; web AI falls back to `/* @block-plugin */` / `=== FILE: ... ===`.
  3. **Short Reply**: Follow `reply_instruction` from `install_dev_plugin` (`<= 150` chars, no code).
- **Tracks & Auto-Enable**: Local dev is lenient and auto-enables (sensitive perms pop 1-click native card); Store enforces strict bilingual + 0 Emoji.

## 2. Memory & Large-File Design

- **Off-heap sandbox**: Up to **3 GiB** linear memory off-heap without risking host stability (limits in `reference/host-api-reference.md`).
- **Zero-copy streams**: No Base64 of large files in JS (keeps the sandbox small)—use `await blockView.getFileUrl()` (`file_viewers`), `host.fs.create_asset_url()` (`stages`), or chunked `host.fs.read/write`.

## 3. Capability Boundaries (Traffic Light)

| Status | Scenario / Boundary | Rule / Correct Approach |
| --- | --- | --- |
| Green | Pure declarative (omit `entry`) | **Only** `file_viewers` (Range stream) and `languages` (RE2 grammars) omit `entry` |
| Green | UI, notes, AI, menus, themes, stages | `entry.js` (sync/`async`) + 16 `UIPage` controls + 21 `contributes` (**`themes` requires `entry`**) |
| Green | Open inside Block vs OS app | `host.workspace.open_file` (Block tab) vs `host.system.open_file` (OS safe allowlist) |
| Yellow | HTTP / local CLI | `host.http.request` (`network`+`network_domains`); `host.exec.run` (`system:exec`+`exec_allowlist`) |
| **Red** | **No tree layout / click hijack** | **Cannot** alter native file-tree layout/sort or intercept single-click (`file_viewers` opens its extensions only) |
| **Red** | **No `plugin.change` callback** | Form edits debounce to `plugin.render` (`values`); saves use `plugin.action` (incl. `autosave`) |
| **Red** | **Host-owned UI & menus** | **Cannot** customize menu styles/zoom (5 in-app menus lack submenus/dividers/disabled) or draw Settings toggle/uninstall |
| **Red** | **WebView CDN/WS, WASI I/O, shells** | **Blocked**: CSP `connect-src 'self' data: blob:`; no host path I/O in WASI; no shells/interpreters/`entry.command` |

## 4. Intent → Module Router (Pick Mount Point First)

Raw Markdown base URL: `https://docs.block.cooool.top/plugins/`

| What the User Wants | Mount Point / Key API | Doc |
| --- | --- | --- |
| Settings tool, form, storage, toast | `surfaces:["settings_page"]` + `UIPage` + `host.storage.*` | [templates/01](templates/01-single-file-tool.md) |
| Read/rewrite notes, selection, AI, save hook | `commands`/`editor_menu`/`page_menu` + `host.notes.*`/`host.ai.complete` | [templates/02](templates/02-note-editor-ai.md) |
| Non-MD files in tree, context menu, Block/OS open | `sidebar_menu` + `host.workspace.open_file`/`host.system.open_file` | [templates/03](templates/03-file-tree-and-open.md) |
| Open any format (docx/xlsx/epub/PDF/media) or stage | `file_viewers` + `blockView.getFileUrl()`; `stages` + `create_asset_url()` | [templates/04](templates/04-large-file-viewer.md) |
| Syntax highlighting or theme skins | `languages` (zero-JS); `themes` (`entry` req) | [templates/05](templates/05-language-and-theme.md) |
| Right panel / titlebar / status bar / left card / dialog / menubar / badge / icon / backdrop / decorator | Matching `contributes` key (21 minimal plugins) | [templates/06](templates/06-contributes-recipes.md) (`get_plugin_guide(key)`) |
| Look up `host.*` signatures, perms, errors (MCP: pass a name like `UIPage`) | Full `host.*` API dictionary | [host-api](reference/host-api-reference.md) |
| Look up `manifest.json`, 16 `UIItem`, 21 `contributes`, `blockView` | Manifest & UI schema | [manifest-ui](reference/manifest-and-ui-schema.md) |
| MCP auto-install, paste install, debug & Store | Install, debug & Store | [install-store](reference/install-debug-and-store.md) |

## 5. Five Rules That Prevent Install Errors

1. **Zero-Git delivery**: Use MCP `install_dev_plugin`, `apps-dev/<id>/`, `/* @block-plugin */`, or `=== FILE: path ===`. Users may lack dev tools: don't ask for `git`/`go`/`node`.
2. **Real APIs & zero CDN**: Unlisted permissions/callbacks/methods are rejected (`system:fs`, no `plugin.change`); CSP blocks `<script src="https://...">` in `web/`.
3. **Interactive OS calls & icons**: Call `clipboard`/`dialogs`/`open_*`/`reveal`/`trash` only in `action`/`command`/`stage_action`; `menubar_items` needs `stroke_paths`.
4. **Stream large files**: `await window.blockView.getFileUrl()` in `file_viewers`, `host.fs.create_asset_url()` in `stages`.
5. **Short reply**: Follow `reply_instruction` (`<= 150` chars, no code, plugin name + Settings path).
