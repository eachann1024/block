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
  2. **No MCP Mounted**: Read `<BlockAppData>/mcp-server.json` (never print token!) to call HTTP MCP directly, or write `<BlockAppData>/apps-dev/<id>/` for host auto-takeover; web AI falls back to `/* @block-plugin */` / `=== FILE: ... ===`.
  3. **Minimal Reply**: Reply in `<= 200` chars (`<= 50`/line), zero code, naming the plugin (`display_name`) and Settings path.
- **Tracks & Auto-Enable**: Local dev is lenient and auto-enables (sensitive perms pop 1-click native card); Store enforces strict bilingual + 0 Emoji.

## 2. Memory & Large-File Design

- **Off-heap memory**: `mmap`/`VirtualAlloc` off-heap linear memory (`GOMEMLIMIT=256 MiB`, plugin cap **3 GiB**, `>= 1 GiB` free OS RAM guard). Keep `--stack-size 1024`; idle `50s` evicts, resident `> 256 MiB` idle `60s` recycles (active Stages/panels exempt).
- **Zero-copy streams**: `stdout` line `128 MiB`, `state.json` `32 MiB`, `stage.open/emit` `16 MiB`, `web/` streams via `http.ServeContent`. Never Base64-read large binaries into JS—use `getFileUrl()`, `create_asset_url()`, or chunked `host.fs.read/write`.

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

## 4. Intent → Module Router (Single Hop)

Raw Markdown base URL: `https://docs.block.cooool.top/plugins/`

| Goal | Target File |
| --- | --- |
| Single-file tool, form, storage, toast | [templates/01-single-file-tool.md](templates/01-single-file-tool.md) |
| Note CRUD, selection, `host.ai.complete`, save hook | [templates/02-note-editor-ai.md](templates/02-note-editor-ai.md) |
| Non-Markdown files, context menu, native/OS open | [templates/03-file-tree-and-open.md](templates/03-file-tree-and-open.md) |
| Large file / PDF / media viewer (`file_viewers`, `stages`) | [templates/04-large-file-viewer.md](templates/04-large-file-viewer.md) |
| Zero-JS language grammar & `themes` (`entry` req) | [templates/05-language-and-theme.md](templates/05-language-and-theme.md) |
| Full `host.*` APIs, perms, hard limits & errors | [reference/host-api-reference.md](reference/host-api-reference.md) |
| `manifest.json`, 16 `UIItem`, 21 `contributes`, 100 tokens, `blockView` | [reference/manifest-and-ui-schema.md](reference/manifest-and-ui-schema.md) |
| MCP automation, `apps-dev/`, paste install, debug & Store | [reference/install-debug-and-store.md](reference/install-debug-and-store.md) |

## 5. Five Zero-Error Rules for AI

1. **Zero-Git delivery**: Use MCP `install_dev_plugin`, `apps-dev/<id>/`, `/* @block-plugin */`, or `=== FILE: path ===`. Never ask users to run `git`/`go`/`node`.
2. **Real APIs & zero CDN**: Never invent unverified permissions/callbacks/methods (use `system:fs`, no `plugin.change`); never emit `<script src="https://...">` in `web/`.
3. **Interactive OS calls & icons**: Call `clipboard`/`dialogs`/`open_*`/`reveal`/`trash` only in `action`/`command`/`stage_action`; `menubar_items` needs `stroke_paths`.
4. **Stream large files**: `await window.blockView.getFileUrl()` in `file_viewers`, `host.fs.create_asset_url()` in `stages`.
5. **Concise reply**: Reply `<= 200` chars (`<= 50`/line), zero code, naming the plugin (`display_name`) and Settings path.
