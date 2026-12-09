<!-- ai-guide:skip-start -->
# Reference 01 · Bidirectional JSON-RPC 2.0 Protocol & Full `host.*` API Dictionary

> [← L0 Master Map](../00-architecture-and-router.md) · [Manifest & UI Schema →](manifest-and-ui-schema.md) · [Install, Debug & Store](install-debug-and-store.md)

---
<!-- ai-guide:skip-end -->

All host ↔ plugin messages are newline-delimited UTF-8 JSON-RPC 2.0 (`\n`). `entry.js` runs as an ES module inside the built-in `wazero` + `quickjs-ng` off-heap sandbox with `/runtime/block-sdk.js` pre-injected (`BlockSDK`, `serve`, `callHost`, `notifyHost`, `send`, `log`, `HostRPCError` on `globalThis`). **`serve()` natively supports both synchronous and `async` handlers** (thrown/rejected errors automatically map to JSON-RPC errors).

---

## 1. Complete `host.*` Method Index (Auto-Synced from Go AST)

The table below is generated and verified automatically by `bun run docs:sync` via `scripts/extract_host_methods` against `internal/plugins/` Go source AST—eliminating method count drift permanently:

<!-- host-methods-table:start -->
> Auto-synced from Go AST (`internal/plugins/`): **82** dispatched `host.*` methods.

| Method | Required Permission / Manifest Condition | Purpose | Details |
| --- | --- | --- | --- |
| `host.storage.get` | `storage` (default-allowed) | Read one private storage key or the full key-value map | [Details](#storage) |
| `host.storage.set` | `storage` (default-allowed) | Write or overwrite a single private storage key (up to 32 MiB) | [Details](#storage) |
| `host.storage.set_many` | `storage` (default-allowed) | Atomically write 1–64 private storage keys at once | [Details](#storage) |
| `host.notes.active` | `notes:read` | Get the active tab's notebook-relative note path | [Details](#notes-and-workspace) |
| `host.notebooks.list` | `notes:read` | List known notebook IDs, paths, root identities, and active state | [Details](#notes-and-workspace) |
| `host.notebooks.data_dir` | `notes:read` | Resolve or create a per-notebook data directory under plugin `data_dir` | [Details](#notes-and-workspace) |
| `host.notes.list` | `notes:read` | List visible Markdown notes inside a registered notebook | [Details](#notes-and-workspace) |
| `host.notes.read` | `notes:read` | Read Markdown note content and SHA-256 `revision` | [Details](#notes-and-workspace) |
| `host.notes.write` | `notes:write` | Write or update a note with optional `expected_revision` & `expected_root_identity` | [Details](#notes-and-workspace) |
| `host.notes.trash` | `notes:write` | Trash a notebook file by required `expected_revision` without prompt | [Details](#notes-and-workspace) |
| `host.notes.open` | `notes:read` (`-32005` headless) | Open a Markdown note inside the desktop editor | [Details](#notes-and-workspace) |
| `host.workspace.open_file` | `notes:read` or `system:fs` (per path scope) | Open an authorized file in Block's native preview, editor, or plugin file viewer | [Details](#notes-and-workspace) |
| `host.editor.selection` | `editor:read` | Read the active editor selection text, note path, and focus flag | [Details](#editor) |
| `host.editor.insert` | `editor:write` | Parse Markdown into native blocks and replace or insert at selection | [Details](#editor) |
| `host.fs.list_grants` | `system:fs` (notebooks also need `notes:read`/`notes:write`) | List granted directories, `data_dir`, `downloads_dir`, and accessible notebooks | [Details](#filesystem-and-assets) |
| `host.fs.stat` | `system:fs` | Inspect file metadata, `root_identity`, and iCloud placeholder status | [Details](#filesystem-and-assets) |
| `host.fs.list` | `system:fs` | List entries in a granted directory with optional recursion and `cursor`/`limit` pagination | [Details](#filesystem-and-assets) |
| `host.fs.read` | `system:fs` | Read a granted file as UTF-8 or Base64 with optional `offset`/`length` chunking | [Details](#filesystem-and-assets) |
| `host.fs.write` | `system:fs` | Write UTF-8 or Base64 data with optional atomic write, `offset`, or `append` | [Details](#filesystem-and-assets) |
| `host.fs.create_asset_url` | `system:fs` | Mint a page-scoped same-origin Range stream URL (`/__asset/<token>/<name>`) for zero-copy WebView streaming | [Details](#filesystem-and-assets) |
| `host.fs.save_download` | `system:fs` (`reveal: true` also requires `system:open`) | Save directly to `downloads_dir` with auto-dedup suffixes (` 2`, ` 3`) and optional reveal | [Details](#filesystem-and-assets) |
| `host.fs.mkdir` | `system:fs` | Create a directory under a granted path | [Details](#filesystem-and-assets) |
| `host.fs.delete` | `system:fs` | Delete a granted file or directory | [Details](#filesystem-and-assets) |
| `host.fs.delete_data` | `system:fs` | Safely delete files strictly under plugin `data_dir` without following symlinks/junctions | [Details](#filesystem-and-assets) |
| `host.fs.rename` | `system:fs` | Rename or move a granted file or directory | [Details](#filesystem-and-assets) |
| `host.fs.copy` | `system:fs` | Host-side streaming atomic copy of a regular file bypassing Wasm memory | [Details](#filesystem-and-assets) |
| `host.fs.atomic_swap` | `system:fs` | Atomically exchange two granted files in the same directory | [Details](#filesystem-and-assets) |
| `host.crypto.hash` | None (`system:fs` when `file_path` is passed) | Compute SHA-1 / SHA-256 / SHA-512 / MD5 hash of text, Base64, or a granted file | [Details](#crypto-network-and-exec) |
| `host.crypto.hmac` | None | Compute SHA-1 / SHA-256 / SHA-512 HMAC signature | [Details](#crypto-network-and-exec) |
| `host.http.request` | `network` (`network_domains`; file I/O also needs `system:fs`) | Execute HTTP(S) request on the host with optional streaming to/from files | [Details](#crypto-network-and-exec) |
| `host.exec.run` | `system:exec` + binary in `manifest.exec_allowlist` | Run an allowlisted executable from host `PATH` without a shell | [Details](#crypto-network-and-exec) |
| `host.scheduler.register` | `events:system` | Register or update a periodic/wake/network/focus background job (max 32) | [Details](#scheduler-and-ai) |
| `host.scheduler.unregister` | `events:system` | Unregister a scheduled background job | [Details](#scheduler-and-ai) |
| `host.scheduler.list` | `events:system` | List all registered background jobs for this plugin | [Details](#scheduler-and-ai) |
| `host.ai.status` | `ai:complete` | Query host AI enabled, ready, and streaming status | [Details](#scheduler-and-ai) |
| `host.ai.complete` | `ai:complete` | Run single-turn text completion with the configured host AI model | [Details](#scheduler-and-ai) |
| `host.ai.open_with_prompt` | `ai:complete` | Open the host AI panel with a prompt (auto-sends when AI is ready & idle) | [Details](#scheduler-and-ai) |
| `host.system.capabilities` | None (check `system_integration`) | Query platform availability of 19 OS integration capabilities | [Details](#system-clipboard-and-secrets) |
| `host.system.notify` | `system:notify` (default-allowed; note link needs `notes:read`) | Send a native OS notification banner | [Details](#system-clipboard-and-secrets) |
| `host.system.open_url` | `system:open` + active user action & window focus | Open an HTTP(S) URL in the OS default browser | [Details](#system-clipboard-and-secrets) |
| `host.system.open_file` | `system:open` + `system:fs` + active user action & window focus | Open an authorized safe document/media file in the OS default app (executables & `data_dir` scripts blocked) | [Details](#system-clipboard-and-secrets) |
| `host.system.reveal` | `system:open` (+ `notes:read` for notebook, or `system:fs` outside `downloads_dir`) + focus | Reveal a notebook, Downloads, or granted file in Finder / Explorer | [Details](#system-clipboard-and-secrets) |
| `host.system.open_dialog` | `system:dialogs` + active user action & window focus | Show native OS file or folder picker (auto-grants read-only `system:fs`) | [Details](#system-clipboard-and-secrets) |
| `host.system.save_dialog` | `system:dialogs` + active user action & window focus | Show native OS save-location or directory picker (`directory: true`) | [Details](#system-clipboard-and-secrets) |
| `host.system.trash` | `system:trash` + `notes:write` + active user action & window focus | Show native confirmation and move a regular notebook file to Trash | [Details](#system-clipboard-and-secrets) |
| `host.system.badge` | `system:badge` (default-allowed) | Set or clear this plugin's app icon numeric badge (0–999) | [Details](#system-clipboard-and-secrets) |
| `host.clipboard.read` | `system:clipboard_read` + active user action & window focus | Read UTF-8 text (up to 64 KiB) from OS clipboard | [Details](#system-clipboard-and-secrets) |
| `host.clipboard.write` | `system:clipboard_write` + active user action & window focus | Write UTF-8 text (up to 64 KiB) to OS clipboard | [Details](#system-clipboard-and-secrets) |
| `host.secrets.get` | `system:secrets` | Read a plugin-isolated credential from OS keychain / credential store | [Details](#system-clipboard-and-secrets) |
| `host.secrets.set` | `system:secrets` | Store or update a plugin-isolated credential (1–1536 bytes) | [Details](#system-clipboard-and-secrets) |
| `host.secrets.delete` | `system:secrets` | Delete a stored credential from OS keychain | [Details](#system-clipboard-and-secrets) |
| `host.action.progress` | None (check `action_progress`; channels need `progress_bar`) | Report live `plugin.action` progress and per-channel status (prefer JSON-RPC notification) | [Details](#host-ui-and-diagnostics) |
| `host.perf.snapshot` | `notes:read` (check `host_perf`) | Snapshot host CPU, RSS, and 7 disk usage categories | [Details](#host-ui-and-diagnostics) |
| `host.store.changelog` | None (check `store_changelog`) | Fetch structured bilingual App Store plugin release changelog | [Details](#host-ui-and-diagnostics) |
| `host.log` | None | Append structured diagnostic log entries to `logs/block.log` | [Details](#host-ui-and-diagnostics) |
| `host.titlebar.set_button` | `ui:titlebar` (default-allowed) + `contributes.titlebar_buttons` | Update badge text (`<= 3` chars) and active highlight of a titlebar button | [Details](#host-ui-and-diagnostics) |
| `host.menubar.set` | `ui:menubar` (default-allowed) + `contributes.menubar_items` | Update OS menu bar icon title, tooltip, and dynamic menu items (up to 20) | [Details](#host-ui-and-diagnostics) |
| `host.status.set` | `ui:status` (default-allowed) + `contributes.status_items` | Update bottom status bar entry text (`<= 40` chars), tooltip, and icon | [Details](#host-ui-and-diagnostics) |
| `host.ui.toast` | None | Show an in-app top-right notification banner with optional action callback | [Details](#host-ui-and-diagnostics) |
| `host.ui.open_settings` | None + `surfaces` includes `settings_page` (`open_settings`) | Navigate directly to this plugin's dedicated Settings page | [Details](#host-ui-and-diagnostics) |
| `host.ui.open_dialog` | `ui:notify` (default-allowed) + `contributes.dialogs` | Open a declared modal dialog and return its `dialog_token` | [Details](#host-ui-and-diagnostics) |
| `host.ui.close_dialog` | `ui:notify` (default-allowed) + `contributes.dialogs` | Close a declared modal dialog | [Details](#host-ui-and-diagnostics) |
| `host.ui.open_panel` | `ui:panels` (default-allowed) + `contributes.panels` | Open a declared right-side panel with OS-native slide motion | [Details](#host-ui-and-diagnostics) |
| `host.ui.close_panel` | `ui:panels` (default-allowed) + `contributes.panels` | Close a declared right-side panel | [Details](#host-ui-and-diagnostics) |
| `host.ui.toggle_panel` | `ui:panels` (default-allowed) + `contributes.panels` | Atomically toggle a right-side panel and return its new `open` state | [Details](#host-ui-and-diagnostics) |
| `host.ui.refresh` | None + declared target `surface` | Asynchronously trigger `plugin.render` for an already-open surface | [Details](#host-ui-and-diagnostics) |
| `host.ui.set_background_error` | None | Register or update a background error indicator in Settings & titlebar (max 32 keys) | [Details](#host-ui-and-diagnostics) |
| `host.ui.clear_background_error` | None | Clear one or all background error indicators for this plugin | [Details](#host-ui-and-diagnostics) |
| `host.ui.backdrop` | `ui:appearance` (default-allowed) | Read persisted editor or window vector/paper backdrop state | [Details](#host-ui-and-diagnostics) |
| `host.ui.set_backdrop` | `ui:appearance` (default-allowed) + `contributes.backdrops` | Update and persist editor or window backdrop state | [Details](#host-ui-and-diagnostics) |
| `host.ui.theme_skin_state` | `ui:appearance` (default-allowed) | Query active state of this plugin's theme skin | [Details](#host-ui-and-diagnostics) |
| `host.ui.set_theme_skin` | `ui:appearance` (default-allowed) + `contributes.themes` | Activate or deactivate a declared Ocean Paper theme skin | [Details](#host-ui-and-diagnostics) |
| `host.stage.open` | `ui:appearance`/`ui:commands`/`ui:panels` (default-allowed) + `contributes.stages` | Open an offline `block-plugin://` WebView stage with initial state (up to 16 MiB) | [Details](#host-ui-and-diagnostics) |
| `host.stage.close` | `ui:appearance`/`ui:commands`/`ui:panels` (default-allowed) | Close this plugin's active WebView stage | [Details](#host-ui-and-diagnostics) |
| `host.stage.state` | `ui:appearance`/`ui:commands`/`ui:panels` (default-allowed) | Query open status, route, and state of this plugin's stage | [Details](#host-ui-and-diagnostics) |
| `host.stage.emit` | `ui:appearance`/`ui:commands`/`ui:panels` (default-allowed) + `contributes.stages` | Push an event payload (up to 16 MiB) to an open stage WebView | [Details](#host-ui-and-diagnostics) |
| `host.sidebar.get_badges` | `ui:sidebar` (default-allowed) | Read file tree trailing badge entries written by this plugin | [Details](#host-ui-and-diagnostics) |
| `host.sidebar.set_badges` | `ui:sidebar` (default-allowed) + `contributes.file_badges` | Set, patch, or clear file tree trailing note badges (max 512 entries) | [Details](#host-ui-and-diagnostics) |
| `host.sidebar.get_file_icons` | `ui:sidebar` (default-allowed) | Read custom file/folder/notebook icon mappings and preferences | [Details](#host-ui-and-diagnostics) |
| `host.sidebar.set_file_icons` | `ui:sidebar` (default-allowed) + `contributes.file_icons` | Update or clear custom file/folder/notebook icons (max 2048 entries) | [Details](#host-ui-and-diagnostics) |
| `host.sidebar.get_ignored_dirs` | `ui:sidebar` (default-allowed; check `sidebar_ignored_dirs`) | Read this plugin's runtime ignored directory names | [Details](#host-ui-and-diagnostics) |
| `host.sidebar.set_ignored_dirs` | `ui:sidebar` (default-allowed; check `sidebar_ignored_dirs`) | Replace or clear this plugin's runtime ignored directory names (max 32) | [Details](#host-ui-and-diagnostics) |
<!-- host-methods-table:end -->

> **Removed legacy RPCs**: `host.ui.editor_background`, `host.ui.set_editor_background`, `host.ui.mindmap_state`, and `host.ui.set_mindmap` have been removed and return `-32601` (replaced by `host.ui.backdrop`/`set_backdrop` and `contributes.block_decorators`).

---

## 2. Error Codes & Path Rules

### 2.1 Standard Error Codes

| Code | Meaning & Typical Cause |
| --- | --- |
| `-32001` | Missing permission, path outside authorized scope, `exec_allowlist`/`network_domains`/`open_file` block, or attempt to modify protected host files (`granted-paths.json`, `scheduler.json`, `state.json`) |
| `-32002` | `host.storage.*` or `host.scheduler.*` persistence failure, storage `> 32 MiB`, `host.clipboard.read` `> 64 KiB` / non-UTF-8, or general OS failure |
| `-32003` | Note listing failure or unregistered notebook path |
| `-32004` | Filesystem error (not found, I/O error, symlink/junction rejected, note `> 16 MiB`, no active note, missing changelog) |
| `-32005` | Host backend/UI unavailable (e.g., headless CLI calling `host.notes.open`/`host.perf.snapshot`/`host.ui.open_settings`, or missing OS service) |
| `-32006` | Dirty editor / virtual preview, `expected_revision` conflict, notification rate limit (5 per 10s), native picker busy, or `host.secrets.*` global concurrency slot busy |
| `-32007` | User canceled native picker/trash confirmation, Block window unfocused during interactive call, or called outside interactive context (`plugin.action`/`plugin.command`/`plugin.stage_action`) |
| `-32008` | Notebook or directory root identity mismatch (`expected_root_identity` `dev:ino` failed; refresh via `host.notebooks.list` or `host.fs.stat`) |
| `-32601` | Unknown method (or newer RPC called on an older host) |
| `-32602` | Invalid parameters (missing required field, wrong type, invalid UTF-8 / lone surrogate, illegal path characters, unregistered notebook) |
| `-32603` | Internal/lifecycle error (runtime stopped or replaced by hot-reload, or active notebook switched mid-call invalidating scope) |

### 2.2 Relative vs Absolute Path Rules

| API Group | Path Type | Constraints |
| --- | --- | --- |
| `host.notes.*`, `host.editor.insert`, `host.sidebar.set_badges`/`set_file_icons` | **Notebook-relative `/` path** (e.g. `"notes/daily.md"`) | No `:`, no dot-prefixed segments, no `..`, no symlinks; optional `notebook_root` must be an exact registered notebook absolute path (defaults to active). Supported note extensions: `.md`, `.markdown`, `.mdown`, `.mkd`, `.mkdn`, `.mdwn`, `.mdtxt`, `.mdtext`, `.mdx` |
| `host.fs.*` (except `save_download`), `host.workspace.open_file`, `host.system.open_file`, `host.system.reveal({ path })` | **Host absolute path** (e.g. `data_dir + "/cache.json"` or picker result) | Symlinks resolved and checked via `os.Root` against `data_dir`, `downloads_dir`, `granted-paths.json` (auto-populated by `folder`, `open_dialog`/`save_dialog`, menubar drops), and registered notebooks (`notes:read` for read, `notes:write` for write) |
| `host.fs.save_download` | **Relative filename/subpath under `downloads_dir`** (e.g. `"report.pdf"`) | No `.`/`..`/`\`/`:` or dot-prefixed segments; collisions auto-suffix `" 2"`, `" 3"` |
| `host.system.reveal({ rel_path })`, `host.system.trash` | **Notebook-relative `/` path** (+ optional absolute `notebook_root`) | Visible regular file inside a registered notebook |

---

## 3. Host -> Plugin Requests

1. **`plugin.initialize`**
   - Params: `{"plugin_id", "data_dir", "downloads_dir", "notebook_root", "notebooks", "locale", "theme", "host_version", "ui_capabilities": [...]}`.
     - `notebook_root` is populated only when holding `notes:read`/`notes:write`/`events:note_saved` with an active notebook; `notebooks` only when holding `notes:read`. Default user-facing exports to `downloads_dir`.
   - Result: `{"ready": true}`.
2. **`plugin.render`**
   - Params: `{"surface": "settings_page", "values"?: {...}}`. `values` is omitted on initial open/notebook switch/polling/`note.saved` refresh, and contains only unsynced user edits during interactive editing (25ms discrete / 220ms text debounce). **There is no `plugin.change` callback**—form edits trigger `plugin.render` and saves trigger `plugin.action` (`8s` timeout; `5s` polling).
   - Result: `{"page": <UIPage>, "values"?: {...}}`.
3. **`plugin.action`**
   - Params: `{"surface", "action_id", "values": {...}, "trigger"?: "autosave", "dialog_token"?: "dlg-..."}` (toast actions send `surface: "toast"`, `values: action.payload`; `120s` page timeout, `30s` toast timeout).
   - Result (all optional): `{"ok", "tone": "success"|"warning"|"danger"|"info", "values", "page", "status", "busy_label", "success_label", "error_label", "retry_label", "icon", "open_path", "reveal_path", "synced_notebooks"}`.
     - `message` unconditionally falls back to `status` when `status` is omitted across all tracks; always set `status` explicitly in production plugins.
     - `open_path` / `reveal_path` must exist inside `downloads_dir` with no symlinks; `open_path` blocks `.app` and allows only safe document/image extensions (omit both on failures).
     - `test_conn`, `test_*`, `*_test` buttons stay in success state until the form changes; other buttons show a green check for 2.4s.
4. **`plugin.command`**
   - Params: `{"command_id", "context": {...}}` (30s timeout, auto-starts sandbox; see [Manifest & UI Schema §4.3](manifest-and-ui-schema.md) for all `context` fields).
   - Result (all optional): `{"ok", "tone", "status", "body", "action", "show_plugin_icon", "copy_text"}`.
5. **`plugin.event`**
   - `events:note_saved` (`45s` timeout, or `135s` = `15s` boot + `120s` event when holding `network` or `system:fs`; excludes `system:exec`): `note.saved` / `note.deleted` (`{"event", "notebook_root", "path", "folder"?, "timestamp"}`; directory deletes set `path: ""` and `folder`; excludes plugin's own writes and raw source saves).
   - `events:system` (`15s` boot + `45s` event, or `120s` with `network`/`system:fs`/`system:exec`): `system.wake`, `network.changed`, `app.focus`, `scheduler.tick` (or custom job event), `notebook.renamed` (`{"id","old_path","new_path"}`), `notebook.removed` (`{"id","path"}`). Note: `notebook.renamed` and `notebook.removed` require **both** `events:system` and at least one note permission (`notes:read`, `notes:write`, or `events:note_saved`).
   - `events:workspace` (running sandboxes only, `5s` timeout): `note.opened` (`{"path"}`), `theme.changed` (`{"theme"}`), `locale.changed` (`{"locale"}`).
   - Result: `{"handled": true|false, "outcome"?: "..."}`; return a JSON-RPC `error` for business failures to trigger retry UI.
6. **`plugin.stage_action`** (`contributes.stages`, eligible for interactive system calls)
   - Params: `{"stage_id", "action", "payload"}`; return value resolves frontend `window.blockView.invoke`.
7. **`plugin.shutdown`**
   - Params: `{}`; **never call `host.*` during shutdown**; return `{"ok": true}` and exit within 2s (timeout force-kills and waits for pipe reap).

---

## 4. Plugin -> Host Complete API Dictionary

> **Concurrency abort redline**: max **`8`** in-flight `host.*` requests—**exceeding 8 immediately triggers `rt.abort()` killing the plugin sandbox** (notification-only `host.action.progress` without `id` does not consume a slot). While `serve(handler)` natively supports `async`, `callHost()` blocks synchronously on `std.in.getline()` (do not `await callHost(...)`), whereas **`window.blockView.*` methods are all async Promises** and must be `await`ed.

### Filesystem and Assets

> All `host.fs.*` methods require `"system:fs"` and take **host absolute paths** (except `host.fs.save_download` which takes a relative filename), resolved past symlinks and verified by `os.Root` against `data_dir`, `downloads_dir`, `granted-paths.json`, and registered notebooks. Write/delete methods support `expected_root_identity` (`dev:ino`; mismatch returns `-32008`) or paired `expected_root` + `expected_root_identity`; for large files in Stage or file viewer WebViews, prefer zero-copy same-origin Range streaming (`/__asset/<token>/<name>`) instead of buffering Base64 in Wasm memory.

### System, Clipboard and Secrets

> Except `capabilities`, `notify`, `badge`, and `secrets.*`, interactive system calls (open URL/file, reveal, file pickers, clipboard, trash) require a user-triggered `plugin.action`, `plugin.command`, or `plugin.stage_action` while Block has window focus (unavailable `-32005`, busy/rate-limited `-32006`, canceled/expired `-32007`). Raw JSON params for all `system.*` / `clipboard.*` / `secrets.*` calls are capped at **`512 KiB`**. See the generated Per-Method Dictionary below for each method's params and return type.

---

### Per-Method Dictionary (Generated)

<!-- host-reference:start -->
> Generated from Go source by `bun run docs:sync`. Do not edit by hand. Ask MCP `get_plugin_guide` with a method name (e.g. `host.notes.read`) or a namespace (e.g. `host.notes`) to fetch only that part.

### `host.notes.*`

#### `host.notes.read`

Read a Markdown note's content and revision.

Permission: `notes:read`

Params:

| Field | Type | Required | Notes |
| --- | --- | --- | --- |
| `notebook_root` | `string` |  | Notebook root; defaults to the current notebook. |
| `path` | `string` | ✓ | Path relative to the notebook root. |

Returns: `{ path: string; content: string; revision: string }`

- revision is the SHA-256 of the content; pass it to host.notes.write to avoid overwriting concurrent edits.

```js
const { content } = await host.call("host.notes.read", { path: "Inbox.md" });
```

### `host.ui.*`

#### `host.ui.toast`

Show a toast notification.

Permission: none

Params:

| Field | Type | Required | Notes |
| --- | --- | --- | --- |
| `message` | `string` | ✓ | At most 160 chars. |
| `body` | `string` |  | At most 1000 chars. |
| `tone` | `"info" \| "success" \| "warning" \| "error"` |  |  |
| `icon` | `DuoIconSpec` |  |  |
| `show_plugin_icon` | `boolean` |  | Defaults to true. |
| `action` | `{ id: string; label: string; payload?: unknown }` |  | id ≤ 64, label ≤ 24 without Emoji, payload ≤ 4 KiB; clicks call plugin.action with surface "toast". |

Returns: `{ ok: true; shown: boolean; queued: boolean }`

- info/success last 4s, warning 6s, error or actionable toasts stay.
<!-- host-reference:end -->


## 5. Runtime & Capability Hard-Limits Quick Reference

| Category | Limit Item | Hard Value / Rule |
| --- | --- | --- |
| **Wasm / JS Memory & Stack** | Per-instance linear memory | Off-heap up to **3 GiB** (`49,152` × `64 KiB` pages); `4 GiB` virtual reserve; refuses growth below **1 GiB** free OS RAM (clean single-plugin OOM); host `GOMEMLIMIT=256 MiB` |
| | JS stack & binary size | Fixed `--stack-size 1024` (~2 MiB Wasm C stack; **never raise or set `0`**); standalone `.wasm <= 32 MiB`; QuickJS single string cap `2^30 - 1` (**~1 GiB**; JSON+Base64 inflates 4×–6×) |
| **Pipes & RPC** | Concurrency & line limits | Max **8** in-flight `host.*` calls (exceeding triggers `rt.abort()` killing sandbox; notification `host.action.progress` excluded); RPC line **128 MiB**; pipe `256 KiB`; chunked write `256 KiB` / `5s`; `stderr` `64 KiB` |
| **Lifecycle & Timeouts** | Idle eviction & rebuild | Normal idle **50s** eviction (`10s` sweep); resident (`events:workspace`) **> 256 MiB** idle **60s** rebuild/reclaim; **exempt while Stage / Dialog / panel / polling is open**—close unused Stages |
| | Callback timeouts | `initialize` **15s**, `render` **8s** (polling **5s**), `action` **120s** (Toast **30s**), `command` **30s**, `events:workspace` **5s**, `events:note_saved` **45s** (**135s** with `network`/`system:fs`), `events:system` **15s+45s/120s**, `shutdown` **2s** + pipe reap |
| **Sync vs `async`** | Execution boundary | `serve(async ...)` supported natively; Host→Plugin calls strictly serialized; **`callHost()` blocks synchronously** (no `await`); **`window.blockView.*` are all async Promises** (must `await`) |
| **UI & Rate Limits** | High-frequency caps | `host.ui.toast` **3-6-4-1-2** (`3` visible / `6` total / `4` per plugin / `1` persistent per plugin / `2` persistent total); `notify` **5/10s** (`128` kept); `create_asset_url` **256 FIFO** pool; `secrets` **1** slot / `30s` |

---

## 6. `ui_capabilities` Keys & Platform Notes

- **Complete capability key list** (advertised in `plugin.initialize`): `kv_tooltip`, `treemap`, `host_perf`, `checklist`, `checklist_add_folder`, `form_layout`, `multi_notebook`, `card_collapse`, `metric_tone`, `log_columns`, `file_picker`, `action_feedback`, `action_progress`, `note_revision`, `sidebar_sections`, `file_badges`, `sidebar_menu`, `sidebar_ignored_dirs`, `backdrops`, `status_icon`, `toast_icon`, `notes_open`, `log_actions`, `log_media`, `panel_toggle`, `editor_insert_mode`, `dialog_token`, `item_icons`, `tab_menu`, `file_path`, `log_timeline`, `progress_bar`, `segmented_status`, `toast_banner`, `open_settings`, `form_autosave`, `button_link`, `save_download`, `store_changelog`, `system_integration`, `save_dialog_directory`, `reveal_path`, `menubar`, `menubar_drop` (macOS only), `fs_chunked`, `fs_create_asset_url`, `workspace_open_file`, `system_open_file`.
- **Platform notes**: macOS uses Notification Center (click targets persist 7 days across restarts), Keychain, and Dock; Windows uses native notifications, Credential Manager, and taskbar badge; Linux uses desktop notifications (`actions` needed for click-through), Secret Service (must be unlocked), Unity Launcher Dock, and logind wake events. Up to 128 native notifications are tracked per run.
