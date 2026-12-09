<!-- ai-guide:skip-start -->
# 00 · Architecture & Router (L0 Master Map)

> [← Plugin Docs](README.md) · [Template 01 →](templates/01-single-file-tool.md) · [Host API Ref](reference/host-api-reference.md)

---
<!-- ai-guide:skip-end -->

## 1. End-to-End Architecture

```text
User Action (File Tree / Tab / Context Menu / Palette / Titlebar / Settings / Menubar)
                                |
                                v
+-------------------------------------------------------------------+
| Block Host (Go · Ocean Paper): FileTypeRegistry · Grants · Viewer |
+---------------+---------------------------------+-----------------+
                | Bidirectional JSON-RPC 2.0      | Offline block-plugin://<id>/
                v                                 v
+----------------------------+  +-----------------------------------+
| Logic: entry.js/entry.wasm |  | View: file_viewers / stages       |
| wazero+quickjs-ng off-heap |<>| Offline WebView (No Net / No WS)  |
| - Grows on demand to 3 GiB |  | - file_viewers: /__block_file__   |
| - Sync & async serve() OK  |  |   Range stream (zero main.js OK!) |
| - Read-only /plugin,/rt    |  | - stages: create_asset_url()      |
| - host.* for Notes/FS/AI   |  |   /__asset/<token>/<name> stream  |
+----------------------------+  +-----------------------------------+
```

- **Local MCP**: Running Block serves `127.0.0.1` Streamable HTTP MCP (Bearer-auth) with `get_plugin_guide`, `list_dev_plugins`, `install_dev_plugin`, `get_plugin_status`, `reload_plugin`.
- **Two tracks & auto-enable**: Local dev (`apps-dev/`) is lenient and auto-enables after permission confirmation; public Store enforces strict bilingual + zero-Emoji checks.

## 2. Memory & Large-File Design (No Low Caps)

- **Off-heap linear memory**: Sandboxes use OS off-heap memory (`mmap`/`VirtualAlloc`), keeping the host at `GOMEMLIMIT=256 MiB` while letting a plugin grow on demand up to **3 GiB**. Only an **OS physical memory guardrail** (`>= 1 GiB` free headroom) caps growth (clean single-plugin OOM, never stalls host). `--stack-size 1024` stays fixed for C-stack safety; resident plugins above `256 MiB` idle `60s` recycle and return pages to OS.
- **Raised ceilings**: `stdout` line `128 MiB`, `state.json` `32 MiB`, `host.stage.open/emit` `16 MiB`, `web/` streams via `http.ServeContent` with no 4 MiB or 128-file hard cap.
- **Zero-copy large files**: Never Base64-read multi-MB binaries into JS. Use `window.blockView.getFileUrl()` (`/__block_file__` Range) in `file_viewers`, `host.fs.create_asset_url({ path })` in `stages`, or chunked `offset`/`length` in `host.fs.read`/`write`.

## 3. Traffic-Light Capability Matrix

| Status | Scenario | Correct Approach |
| --- | --- | --- |
| Green | Custom format viewer/editor tab (`.csv`, `.epub`, custom PDF) | Declarative `contributes.file_viewers` (zero `main.js`, zero perms read-only, `getFileUrl()` Range; auto-shown in tree & OS "Open With") |
| Green | Open file in Block's built-in preview/editor | `host.workspace.open_file({ path, new_tab })` |
| Green | Open local document/media in OS default app | `host.system.open_file({ path })` (safe allowlist), or tree right-click "Open with Default App" |
| Green | Interactive canvas (graph, whiteboard, media studio) | `contributes.stages` + `host.stage.open` + `host.fs.create_asset_url` |
| Green | Forms, notes, AI, menus, sidebar, menubar | `entry.js` (sync/`async`) + 16 `UIPage` controls + `host.*` |
| Green | Syntax highlighting / theme skin | Declarative `contributes.languages` / `contributes.themes` (zero JS) |
| Yellow | Outbound HTTP / local CLI | `host.http.request` (`network`+`network_domains`); `host.exec.run` (`system:exec`+`exec_allowlist`, no shell) |
| Red | WebView CDN/WS, WASI host I/O, shell/exec launch | **Blocked**: WebView locks `connect-src 'self' data: blob:`; sandbox cannot open host paths; shells/interpreters forbidden; `open_file` blocks executables; `entry.command` retired |

## 4. Intent → Module Router (Single Hop)

Raw Markdown base URL for AI: `https://docs.block.cooool.top/plugins/`

| Goal | Target File |
| --- | --- |
| Single-file tool, form, storage, toast | [templates/01-single-file-tool.md](templates/01-single-file-tool.md) |
| Note CRUD, selection edit, `host.ai.complete`, save hook | [templates/02-note-editor-ai.md](templates/02-note-editor-ai.md) |
| Non-Markdown files in tree, context menu, native/external open | [templates/03-file-tree-and-open.md](templates/03-file-tree-and-open.md) |
| Large file / PDF / media viewer (`file_viewers` & `stages`) | [templates/04-large-file-viewer.md](templates/04-large-file-viewer.md) |
| Zero-JS language grammar & theme skin | [templates/05-language-and-theme.md](templates/05-language-and-theme.md) |
| Full `host.*` signatures, permissions, paths & errors | [reference/host-api-reference.md](reference/host-api-reference.md) |
| `manifest.json`, Lenient vs Strict, 16 `UIItem`s, `blockView` | [reference/manifest-and-ui-schema.md](reference/manifest-and-ui-schema.md) |
| Zero-Git paste install, `.zip`/folder import, debug & Store | [reference/install-debug-and-store.md](reference/install-debug-and-store.md) |

## 5. Five Zero-Error Rules for Lightweight Models

1. **Zero-Git delivery**: Single-file `main.js` with `/* @block-plugin {...} */`, or `=== FILE: path ===` for multi-file. Never tell users to install Git/Go/Node.
2. **Real APIs & zero CDN**: Never invent fields; never emit `<script src="https://...">` in `web/`—bundle libraries locally.
3. **Stream large files & pick the right open API**: `getFileUrl()` in `file_viewers`, `create_asset_url()` in `stages`; `host.workspace.open_file` for native viewer, `host.system.open_file` for OS default app.
4. **Local lenient, Store strict**: Local dev allows single-string `name`/`summary`, default icon, `async serve`, and omits `ui:*`; add bilingual copy, zero Emoji & valid SVG before Store publishing.
5. **Always include 3-step user instructions**: State how to paste/import (auto-enables on install), which permissions to confirm, and where to click to trigger it.
