# Block Plugin Developer AI Router Spec (1 + 5 + 3 Modular System · `blockmd`)

> Generated automatically by `bun run docs:sync` from [`docs/plugins/`](https://github.com/eachann1024/block/tree/main/docs/plugins) and kept in sync with [docs.block.cooool.top/plugins/](https://docs.block.cooool.top/plugins/) (**82** AST-verified `host.*` methods). Chinese version: [zh/plugin-dev-for-ai.md](https://docs.block.cooool.top/zh/plugin-dev-for-ai.md).

To stay lightweight-model friendly while preserving exhaustive technical specs, Block organizes plugin docs into **1 L0 Master Map + 5 Complete L1 Templates + 3 Exhaustive L2 References**. Use the L0 map below to pick the single module you need and fetch its raw Markdown URL directly.

---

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
| Single-file tool, form, storage, toast | [templates/01-single-file-tool.md](https://docs.block.cooool.top/plugins/templates/01-single-file-tool.md) |
| Note CRUD, selection edit, `host.ai.complete`, save hook | [templates/02-note-editor-ai.md](https://docs.block.cooool.top/plugins/templates/02-note-editor-ai.md) |
| Non-Markdown files in tree, context menu, native/external open | [templates/03-file-tree-and-open.md](https://docs.block.cooool.top/plugins/templates/03-file-tree-and-open.md) |
| Large file / PDF / media viewer (`file_viewers` & `stages`) | [templates/04-large-file-viewer.md](https://docs.block.cooool.top/plugins/templates/04-large-file-viewer.md) |
| Zero-JS language grammar & theme skin | [templates/05-language-and-theme.md](https://docs.block.cooool.top/plugins/templates/05-language-and-theme.md) |
| Full `host.*` signatures, permissions, paths & errors | [reference/host-api-reference.md](https://docs.block.cooool.top/plugins/reference/host-api-reference.md) |
| `manifest.json`, Lenient vs Strict, 16 `UIItem`s, `blockView` | [reference/manifest-and-ui-schema.md](https://docs.block.cooool.top/plugins/reference/manifest-and-ui-schema.md) |
| Zero-Git paste install, `.zip`/folder import, debug & Store | [reference/install-debug-and-store.md](https://docs.block.cooool.top/plugins/reference/install-debug-and-store.md) |

## 5. Five Zero-Error Rules for Lightweight Models

1. **Zero-Git delivery**: Single-file `main.js` with `/* @block-plugin {...} */`, or `=== FILE: path ===` for multi-file. Never tell users to install Git/Go/Node.
2. **Real APIs & zero CDN**: Never invent fields; never emit `<script src="https://...">` in `web/`—bundle libraries locally.
3. **Stream large files & pick the right open API**: `getFileUrl()` in `file_viewers`, `create_asset_url()` in `stages`; `host.workspace.open_file` for native viewer, `host.system.open_file` for OS default app.
4. **Local lenient, Store strict**: Local dev allows single-string `name`/`summary`, default icon, `async serve`, and omits `ui:*`; add bilingual copy, zero Emoji & valid SVG before Store publishing.
5. **Always include 3-step user instructions**: State how to paste/import (auto-enables on install), which permissions to confirm, and where to click to trigger it.

---

## 6. Delivery Protocol & Minimal Starter Skeleton

- **Single-file tool**: Output one `main.js` starting with `/* @block-plugin {"id":"my-tool","name":{"zh":"工具","en":"Tool"},"summary":{"zh":"简介","en":"Summary"},"permissions":[]} */`.
- **Multi-file or `web/` assets**: Use strict delimiter lines `=== FILE: manifest.json ===`, `=== FILE: main.js ===`, `=== FILE: web/viewer.html ===` (pure declarative `file_viewers` and `languages` may omit `main.js`).

```javascript
import { serve, callHost } from "/runtime/block-sdk.js";
let loc = "en";
const tr = (z, e) => (String(loc).startsWith("en") ? e : z);

serve(async (method, params) => {
  if (method === "plugin.initialize") {
    loc = params?.locale || "en";
    return { ready: true };
  }
  if (method === "plugin.render") {
    const v = params?.values?.k ?? callHost("host.storage.get", { key: "k" })?.value ?? "";
    return {
      page: {
        title: tr("示例", "Demo"),
        cards: [{
          id: "c",
          title: tr("设置", "Settings"),
          items: [
            { kind: "input", id: "k", label: tr("配置", "Config"), value: v },
            { kind: "actions", buttons: [{ id: "run", label: tr("保存并运行", "Save & Run"), variant: "primary" }] },
          ],
        }],
      },
      values: { k: v },
    };
  }
  if (method === "plugin.action" && params?.action_id === "run") {
    callHost("host.storage.set", { key: "k", value: params?.values?.k ?? "" });
    callHost("host.ui.toast", { message: tr("完成", "Done"), tone: "success" });
    return { ok: true, status: tr("完成", "Done") };
  }
  return method === "plugin.shutdown" ? { ok: true } : { handled: false };
});
```

## 7. Direct Raw Markdown URLs (All 9 Modules)

- L0 Master Architecture & Router: https://docs.block.cooool.top/plugins/00-architecture-and-router.md
- L1 Template 01 (Single-File Tool): https://docs.block.cooool.top/plugins/templates/01-single-file-tool.md
- L1 Template 02 (Note, Editor & AI): https://docs.block.cooool.top/plugins/templates/02-note-editor-ai.md
- L1 Template 03 (File Tree & Native/External Open): https://docs.block.cooool.top/plugins/templates/03-file-tree-and-open.md
- L1 Template 04 (Large File & PDF Custom Viewer): https://docs.block.cooool.top/plugins/templates/04-large-file-viewer.md
- L1 Template 05 (Zero-JS Language & Theme Skin): https://docs.block.cooool.top/plugins/templates/05-language-and-theme.md
- L2 Reference 01 (Full `host.*` API Dictionary, 82 methods): https://docs.block.cooool.top/plugins/reference/host-api-reference.md
- L2 Reference 02 (Manifest, Lenient vs Strict, 16 `UIItem`s & `window.blockView`): https://docs.block.cooool.top/plugins/reference/manifest-and-ui-schema.md
- L2 Reference 03 (Zero-Git Paste Install, Debugging & Public Store): https://docs.block.cooool.top/plugins/reference/install-debug-and-store.md
