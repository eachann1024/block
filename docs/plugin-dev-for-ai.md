# Block Plugin Developer AI Router Spec (1 + 5 + 3 Modular System · `blockmd`)

> Generated automatically by `bun run docs:sync` from [`docs/plugins/`](https://github.com/eachann1024/block/tree/main/docs/plugins) and kept in sync with [docs.block.cooool.top/plugins/](https://docs.block.cooool.top/plugins/) (**82** AST-verified `host.*` methods, **30** permissions, **16** `UIItem` kinds, **21** `contributes` keys). Chinese version: [zh/plugin-dev-for-ai.md](https://docs.block.cooool.top/zh/plugin-dev-for-ai.md).

To stay lightweight-model friendly while preserving exhaustive technical specs, Block organizes plugin docs into **1 L0 Master Map + 5 Complete L1 Templates + 3 Exhaustive L2 References**. Use the L0 map below to pick the single module you need and fetch its raw Markdown URL directly.

---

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
| Single-file tool, form, storage, toast | [templates/01-single-file-tool.md](https://docs.block.cooool.top/plugins/templates/01-single-file-tool.md) |
| Note CRUD, selection, `host.ai.complete`, save hook | [templates/02-note-editor-ai.md](https://docs.block.cooool.top/plugins/templates/02-note-editor-ai.md) |
| Non-Markdown files, context menu, native/OS open | [templates/03-file-tree-and-open.md](https://docs.block.cooool.top/plugins/templates/03-file-tree-and-open.md) |
| Large file / PDF / media viewer (`file_viewers`, `stages`) | [templates/04-large-file-viewer.md](https://docs.block.cooool.top/plugins/templates/04-large-file-viewer.md) |
| Zero-JS language grammar & `themes` (`entry` req) | [templates/05-language-and-theme.md](https://docs.block.cooool.top/plugins/templates/05-language-and-theme.md) |
| Full `host.*` APIs, perms, hard limits & errors | [reference/host-api-reference.md](https://docs.block.cooool.top/plugins/reference/host-api-reference.md) |
| `manifest.json`, 16 `UIItem`, 21 `contributes`, 100 tokens, `blockView` | [reference/manifest-and-ui-schema.md](https://docs.block.cooool.top/plugins/reference/manifest-and-ui-schema.md) |
| MCP automation, `apps-dev/`, paste install, debug & Store | [reference/install-debug-and-store.md](https://docs.block.cooool.top/plugins/reference/install-debug-and-store.md) |

## 5. Five Zero-Error Rules for AI

1. **Zero-Git delivery**: Use MCP `install_dev_plugin`, `apps-dev/<id>/`, `/* @block-plugin */`, or `=== FILE: path ===`. Never ask users to run `git`/`go`/`node`.
2. **Real APIs & zero CDN**: Never invent unverified permissions/callbacks/methods (use `system:fs`, no `plugin.change`); never emit `<script src="https://...">` in `web/`.
3. **Interactive OS calls & icons**: Call `clipboard`/`dialogs`/`open_*`/`reveal`/`trash` only in `action`/`command`/`stage_action`; `menubar_items` needs `stroke_paths`.
4. **Stream large files**: `await window.blockView.getFileUrl()` in `file_viewers`, `host.fs.create_asset_url()` in `stages`.
5. **Concise reply**: Reply `<= 200` chars (`<= 50`/line), zero code, naming the plugin (`display_name`) and Settings path.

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

## 7. Direct Raw Markdown URLs (All 1 + 5 + 3 Modules)

- Overview Index (README): https://docs.block.cooool.top/plugins/README.md
- L0 Master Architecture & Router: https://docs.block.cooool.top/plugins/00-architecture-and-router.md
- L1 Template 01 (Single-File Tool): https://docs.block.cooool.top/plugins/templates/01-single-file-tool.md
- L1 Template 02 (Note, Editor & AI): https://docs.block.cooool.top/plugins/templates/02-note-editor-ai.md
- L1 Template 03 (File Tree & Native/External Open): https://docs.block.cooool.top/plugins/templates/03-file-tree-and-open.md
- L1 Template 04 (Large File & PDF Custom Viewer): https://docs.block.cooool.top/plugins/templates/04-large-file-viewer.md
- L1 Template 05 (Zero-JS Language & Theme Skin): https://docs.block.cooool.top/plugins/templates/05-language-and-theme.md
- L2 Reference 01 (Full `host.*` API Dictionary, 82 methods): https://docs.block.cooool.top/plugins/reference/host-api-reference.md
- L2 Reference 02 (Manifest, Lenient vs Strict, 16 `UIItem`s, 21 `contributes` & `window.blockView`): https://docs.block.cooool.top/plugins/reference/manifest-and-ui-schema.md
- L2 Reference 03 (Local MCP Zero-Manual Flow, Paste Install, Debugging & Public Store): https://docs.block.cooool.top/plugins/reference/install-debug-and-store.md
