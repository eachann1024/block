<!-- ai-guide:skip-start -->
# Reference 02 · Manifest, Declarative UI & Host Contributions Schema

> [← Full Host API Reference](host-api-reference.md) · [L0 Master Map](../00-architecture-and-router.md) · [Install, Debug & Store →](install-debug-and-store.md)

---
<!-- ai-guide:skip-end -->

Exhaustive field-by-field reference for `manifest.json`, local-dev vs public-store validation tracks, all 16 `UIItem` controls, all `manifest.contributes` surfaces, `plugin.command` context fields, `window.blockView`, and declarative language grammars.

---

## 1. Directory Layout & Complete `manifest.json` Schema

Place `manifest.json` at the plugin root alongside the entry file or static assets (pure declarative language packs omit `entry` and include `grammars/*.json`; pure offline `file_viewers` omit `entry` and include `web/*.html`; single-file tools may embed `/* @block-plugin {...} */` at the top of `main.js` for paste installation).

```json
{
  "app": "blockmd",
  "schema_version": 1,
  "id": "example-sync",
  "category": "tools",
  "name": { "zh": "示例同步", "en": "Example Sync" },
  "version": "1.0.0",
  "author": "Your Name",
  "repo": "your-org/example-sync",
  "summary": {
    "zh": "把笔记同步到网盘或 Git 仓库，换设备也能接着看。",
    "en": "Sync your notes to WebDAV or Git so they stay up to date across devices."
  },
  "entry": { "js": "main.js" },
  "permissions": ["notes:read", "notes:write", "network", "events:note_saved"],
  "network_domains": ["dav.example.com"],
  "permission_reasons": {
    "notes:read": { "zh": "查看哪些笔记有改动，准备同步。", "en": "Check which notes changed for syncing." },
    "notes:write": { "zh": "把同步过来的新内容存进本地笔记本。", "en": "Save synced updates into local notebooks." },
    "network": { "zh": "连接网盘或 Git 仓库上传和拉取笔记。", "en": "Connect to your WebDAV server or Git repo." }
  },
  "surfaces": ["settings_page"],
  "icon": {
    "view_box": "0 0 24 24",
    "fill_paths": ["M12 4a8 8 0 1 0 0 16 8 8 0 0 0 0-16Z"],
    "stroke_paths": ["M7.5 10.5A5 5 0 0 1 16.2 8.5", "M16.5 13.5A5 5 0 0 1 7.8 15.5"],
    "accent_paths": ["M16.5 5.8V8.8H13.5", "M7.5 18.2V15.2H10.5"]
  }
}
```

### 1.1 `manifest.json` Field Constraints

| Field | Required (Strict) | Type & Exact Constraints |
| --- | --- | --- |
| `app` | Yes | Literal `"blockmd"` |
| `schema_version` | Yes | Literal integer `1` |
| `id` | Yes | String matching `^[a-z0-9][a-z0-9-]{1,47}$`; cannot be reserved ID `block-diagnostics` |
| `version` | Yes | Matches `^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$` and valid SemVer (`golang.org/x/mod/semver`; no `+build`, leading zeros, or empty prerelease tags) |
| `name` | Yes | `LocalizedText` (both `zh` and `en` non-empty, zero Emoji) |
| `author` | Yes | Non-empty string, zero Emoji |
| `summary` | Yes | `LocalizedText` (`zh <= 80` runes, `en <= 140` runes, zero Emoji); plain user-facing copy, no internal implementation details or disclaimers |
| `category` | Recommended (required for language) | 5 display tabs: `"appearance"`, `"edit"`, `"organize"`, `"ai"`, `"tools"` (default if omitted); plus `"language"` (hidden from main tabs, shown in search/installed). Retired `"sync"` / `"publish"` map to `"tools"`; official plugins must specify a current category |
| `entry` | Yes for interactive | Exclusively `{"js": "main.js"}` (`.js`/`.mjs`, ES module in embedded `quickjs-ng` + `/runtime/block-sdk.js`) or `{"wasm": "plugin.wasm"}` (WASI Preview 1). **`entry.command` is retired and rejected (including `null`)**. Relative path inside plugin dir, no whitespace, no `..` substring anywhere, no `\`/`:`/symlinks. Omitted for pure `languages` and pure `file_viewers` |
| `surfaces` | No | Only `["settings_page"]` or `[]` (other surfaces derive automatically from `contributes`) |
| `permissions` | No | Deduplicated array of **30 valid permissions** across 3 tiers (see §1.2) |
| `network_domains` | No | `<= 64` entries (case-insensitive dedup) restricting `host.http.request` targets and redirects: exact host (`"api.example.com"`), explicit host:port (`"127.0.0.1:8080"`), or single-label wildcard (`"*.example.com"`, subdomains only). No scheme/path/whitespace. Runtime always blocks unspecified, link-local, and `0.0.0.0/8`; when set, non-literal/non-`localhost` domains resolving to private/loopback IPs are also blocked |
| `exec_allowlist` | No | `<= 8` case-sensitive bare binary names from host `PATH` (`^[a-zA-Z0-9._-]+$`, no `.`/`..`/separators). Forbidden shells/interpreters (checked lowercase after stripping `.exe`/`.cmd`/`.bat`/`.com`): `sh`, `bash`, `zsh`, `dash`, `fish`, `cmd`, `powershell`, `pwsh`, `python`, `pythonw`, `py`, `pyw`, `node`, `perl`, `ruby`, `osascript`, and `^(pythonw?\|pyw?)[0-9]+(\.[0-9]+)*$` |
| `contributes` | No | Host UI, file viewer, and language contributions (see §4) |
| `icon` | Yes | `DuoIconSpec`: `view_box` fixed `"0 0 24 24"`, `>= 1` `stroke_paths`, optional `fill_paths` & `accent_paths` (`<= 16` paths combined, `<= 4096` bytes total) |
| `repo` | No | GitHub slug `"owner/repo"` (`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`), must match actual repo on Store |
| `permission_reasons` | No | `map<Permission, LocalizedText>`, keys must be in `permissions`; `zh <= 80`, `en <= 140` runes, zero Emoji; shown in permission dialogs and Store pills |
| `beta` | No | Boolean, default `false` (omit for stable releases; use only while UX/storage schema is unstable and real-device verification is incomplete) |

### 1.2 All 30 Permissions Across 3 Tiers

1. **5 Sensitive Groups (15 permissions — prompt user on first install or escalation)**:
   - **Notes & Editor (5)**: `notes:read`, `notes:write`, `notes:path` (host absolute path in `plugin.command` `context.file`), `editor:read`, `editor:write`
   - **System Credentials (1)**: `system:secrets` (per-plugin OS keychain / credential store)
   - **Clipboard (2)**: `system:clipboard_read`, `system:clipboard_write`
   - **System Files & External Actions (6)**: `system:trash`, `system:open` (open URLs, reveal files, or open safe allowlisted docs externally), `system:dialogs`, `system:fs` (`host.fs.*` & `create_asset_url`), `system:exec`, `ai:complete`
   - **Network (1)**: `network` (`host.http.request`, paired with `network_domains`)
2. **Silent Event Subscriptions (3 permissions — no consent prompt)**:
   - `events:note_saved` (`note.saved` / `note.deleted`)
   - `events:system` (`system.wake`, `network.changed`, `app.focus`, `notebook.renamed`, `notebook.removed`, and `host.scheduler.*`)
   - `events:workspace` (`note.opened`, `theme.changed`, `locale.changed`; delivered only to already-running sandboxes)
3. **Default-Allowed Permissions (12 permissions — uniformly exempted from explicit declaration)**:
   - `storage`, `system:notify`, `system:badge`, and all 9 `ui:*` permissions (`ui:titlebar`, `ui:settings`, `ui:commands`, `ui:panels`, `ui:status`, `ui:notify`, `ui:sidebar`, `ui:appearance`, `ui:menubar`).
   - **Uniform exemption**: All `ui:*` permissions (including `stages`, `themes`, `ignored_dirs`, and `block_decorators`) are uniformly auto-allowed without requiring explicit declaration in `manifest.permissions` (existing declarations remain valid; remove matching `permission_reasons` keys if removing redundant permissions). Pure language extensions require `permissions: []`.

### 1.3 Runtime, Timeouts & Size Limits

- **Off-heap linear memory**: `wazero` allocates OS off-heap linear memory (Unix `mmap`/`mprotect`, Windows `VirtualAlloc`), reserving 4 GiB virtual address space and committing on demand up to **3 GiB** (49,152 pages) per instance, gated by an OS physical headroom guard (`>= 1 GiB` remaining free RAM). `--stack-size 1024` is preserved for C-stack safety; the host stays at `GOMEMLIMIT=256 MiB`; resident plugins holding `> 256 MiB` off-heap idle for `60s` recycle silently to return physical pages to the OS.
- **Allowed env vars**: `BLOCK_PLUGIN_ID`, `BLOCK_DATA_DIR`, `BLOCKMD_PLUGIN_ID`, `BLOCKMD_DATA_DIR`, `BLOCKMD_DOWNLOADS_DIR` (host absolute paths to pass to `host.fs.*`; WASI mounts only read-only `/plugin` and `/runtime`; last 64 KiB of `stderr` kept).
- **Protocol & asset ceilings**: `stdout` line `128 MiB`; max `8` concurrent in-flight `host.*` calls (notification-only `host.action.progress` excluded); `state.json` `32 MiB`; note read/write `16 MiB`; `host.editor.insert` `4 MiB`; `host.stage.open/emit` `16 MiB`; `web/` streams via `http.ServeContent` with no 4 MiB or 128-file hard cap; `host.fs.read`/`write` remove the 64 MiB cap with chunking and `host.fs.list` supports pagination; `manifest.json <= 256 KiB`; install archive download `<= 64 MiB`, single file `<= 32 MiB`, unpacked total `<= 256 MiB` (`<= 320 MiB` tar stream), `<= 8192` entries, path `<= 1024` bytes / `< 32` depth, no symlinks.
- **Timeouts**: initial render `15s`, edit preview `8s`, polling `5s`, `plugin.command` `30s`, `events:workspace` `5s`, page `plugin.action` `120s` (toast action `30s`), save/delete & system events `45s` (`120s` with `network`/`system:fs`/`system:exec`), host response chunked write resets `5s` write deadline, `plugin.shutdown` `2s` (+ `1s` force reap).

---

## 2. Local Dev Lenient Mode vs Public Store Strict Mode

Block applies lenient decoding on the **local development track** (paste install, `apps-dev/`) while preserving strict gates for the **public Store and `block-plugin-check`**:

| Rule | Local Dev Track (Paste / `apps-dev/`) | Public Store / `block-plugin-check` |
| --- | --- | --- |
| Unknown fields / duplicate keys / extra `permission_reasons` | Downgraded to Warning (does not reject) | Strict `DisallowUnknownFields` & no duplicate keys (rejected) |
| Emoji in static UI copy | Downgraded to Warning | Strictly rejected |
| Single-string localized fields | `name`, `summary`, `contributes.*.title\|tooltip\|text\|empty_placeholder`, `permission_reasons` accept strings → `{zh: s, en: s}` (missing side mirrored) | Bilingual `{zh, en}` required (`-bilingual` enforces pure English `en`) |
| Missing metadata & `entry` shorthand | Auto-fills missing `app`/`schema_version`/`version`/`author`/`summary`; string `entry: "main.js"` → `{js\|wasm}`; missing `icon` → built-in default duo icon | All core fields, object `entry`, and `"0 0 24 24"` SVG icon required |
| Windows `\` paths (`entry.js` / `web/`) | Normalized automatically to `/` | Backslashes `\` and `:` rejected |
| `ui:*` permissions | Uniformly exempted from explicit declaration | Uniformly exempted system-wide; omit redundant entries to clear `[WARN]` |
| `UIPage` lenient decoding (`DecodePageLenient`) | Ignores unknown fields (incl. `UIIcon`); fills empty `title`/`card.id`/control defaults; button missing `variant` → `"secondary"`; `log_list` `empty_text` may be empty; `"true"`/`"false"` coerced to bool | Strict `DisallowUnknownFields`, required fields & exact JSON types enforced |
| `plugin.action` `message` field | Falls back to `status` when `status` is omitted | Must use `status` |
| `serve(async ...)` handlers | Sync and `async` both natively supported | Sync and `async` both supported |
| WebView DevTools | Enabled automatically for `file_viewers` & `stages` | Disabled |
| `README.md` / `README.en.md` | Optional | `README.md` required (+ `README.en.md` for official/bilingual) |

---

## 3. `UIPage` & 16 Standalone `UIItem` Control Cards

### 3.1 `UIPage` Top-Level Schema

- Within one `UIPage`, every `card.id`, form control `item.id`, and `button.id` (`header_actions` + `actions`) must be unique. The host owns breadcrumbs, Pluck Switch enable toggle, primary ghost button, and `⋯` menu.
- Fields: `title` (required non-empty string), `status` (optional short status; pass `""` when idle, never placeholders like `"Ready"`/`"Enabled"`), `progress` (optional `0`–`1` float for polling), `refresh_interval_ms` (`500`–`60000`, `0` disables polling), `header_actions` (`UIButton[]`; first `primary` or `danger` goes in titlebar, rest in `⋯`), `cards` (required non-empty array, `<= 64` cards, `<= 400` total items; each card has unique `id`, optional `title`/`meta`/`badge`/`collapsible`/`default_collapsed`, and non-empty `items`).
- **Shared Attributes**:
  - **`autosave: "<action_id>"`** (check `"form_autosave"`): Supported on `input`, `secret`, `select`, `segmented`, `switch`, `checklist`, `folder` (including inside `group.fields`). Text triggers on blur or 800ms idle; others immediately. Sends `plugin.action` with `"trigger": "autosave"` and full `values`.
  - **`visible_when`**: Supported on any `UIItem` (including `group` and `group.fields`): `{"control_id": "...", "equals": ...}` or `{"control_id": "...", "in": ["a", "b"]}` (non-empty `in` wins over `equals`; strict JSON type equality).
  - **`layout`**: `""` | `"stacked"` (`segmented`/`folder`/`input`/`secret`) | `"full"` (`segmented` only; allows omitting `label`).
  - **Soft Palette Keys** (`metrics[].tone`, `log_list` `ratio` bars, `treemap.tiles[].color`): `"assets"` (green), `"config"` (blue), `"notes"` (indigo), `"history"` (purple), `"recovery"` (cyan), `"logs"` (red), `"ai_sessions"` (amber).
  - **`UIButton`**: `id`, `label`, `variant` (`"primary"` | `"secondary"` | `"danger"` | `"link"`, `link` needs `button_link`), optional `icon`, `busy_label`, `success_label`, `error_label`, `retry_label`.
  - **`UIIcon`** (needs `"item_icons"`, used by `switch.icon`, `kv.rows[].icon`, `icon_strip.icons[]`): one of built-in name `{"name": "refresh"}` (or string `"refresh"`), inline `DuoIconSpec`, or pill `{"chip": "Unified", "dot": true}` (`chip <= 16` chars); all accept optional `tooltip`.

### 3.2 All 16 `UIItem` Control Cards

#### 1. `segmented` (Segmented Control · 2–3 Options)
- **`values` type**: `string` (must match an option `value`)
- **Fields**: `id` (req), `label` (req unless `layout == "full"`), `value` (req), `options` (`>= 2`: `value`, `label`, optional `tone`/`tooltip`/`channel` with `segmented_status`), optional `layout`/`autosave`/`visible_when`
```json
{ "kind": "segmented", "id": "protocol", "label": "Target", "value": "webdav", "options": [{ "value": "local", "label": "Local" }, { "value": "webdav", "label": "WebDAV", "tone": "success" }] }
```

#### 2. `select` (Dropdown Menu)
- **`values` type**: `string` (must match an option `value`)
- **Fields**: `id`, `label`, `value`, `options` (`>= 1`: `value`, `label`), optional `placeholder`/`autosave`/`visible_when`
```json
{ "kind": "select", "id": "format", "label": "Export Format", "value": "pdf", "options": [{ "value": "pdf", "label": "PDF" }, { "value": "html", "label": "HTML" }] }
```

#### 3. `input` (Single-Line Text Field)
- **`values` type**: `string`
- **Fields**: `id`, `label`, `value`, optional `placeholder`/`layout` (`""`|`"stacked"`)/`autosave`/`visible_when`
```json
{ "kind": "input", "id": "endpoint", "label": "Server URL", "value": "", "placeholder": "https://dav.example.com", "autosave": "save" }
```

#### 4. `folder` (Local Folder / Optional File Picker)
- **`values` type**: `string` (host absolute path or `""`; selection auto-registers `system:fs` grant)
- **Fields**: `id`, `label`, `value`, optional `layout`/`accept_extensions` (e.g. `[".zip", ".pdf"]`, needs `file_picker`; dialog hint only—validate selected files in code)/`autosave`/`visible_when`
```json
{ "kind": "folder", "id": "source", "label": "Folder or Archive", "layout": "stacked", "value": "", "accept_extensions": [".zip"] }
```

#### 5. `secret` (Masked Password / Token Input)
- **`values` type**: `string` (masked with show/hide toggle)
- **Fields**: same as `input`
```json
{ "kind": "secret", "id": "api_key", "label": "Access Token", "value": "", "placeholder": "sk-..." }
```

#### 6. `switch` (Ocean Paper Pluck Switch)
- **`values` type**: `boolean`
- **Fields**: `id`, `label`, `value`, optional `icon` (`UIIcon`)/`autosave`/`visible_when`
```json
{ "kind": "switch", "id": "auto_sync", "label": "Sync automatically on save", "value": true }
```

#### 7. `actions` (Card Action Button Row)
- **`values` type**: none (click fires `plugin.action` with `action_id: button.id`)
- **Fields**: `buttons` (non-empty `UIButton[]`), optional `visible_when`
```json
{ "kind": "actions", "buttons": [{ "id": "save", "label": "Save", "variant": "primary" }, { "id": "help", "label": "Guide", "variant": "link" }] }
```

#### 8. `metrics` (1–4 Column Metric Grid)
- **`values` type**: none (display)
- **Fields**: `metrics` (non-empty array: req `label`, `value`, optional soft-palette `tone`), optional `visible_when`
```json
{ "kind": "metrics", "metrics": [{ "label": "Notes", "value": "128", "tone": "notes" }, { "label": "Assets", "value": "14.2 MB", "tone": "assets" }] }
```

#### 9. `kv` (Read-Only Key-Value Rows)
- **`values` type**: none (display)
- **Fields**: `rows` (non-empty array: req `label`, `value`, optional `tooltip`, `icon`), optional `visible_when`
```json
{ "kind": "kv", "rows": [{ "label": "Notebook", "value": "Work", "tooltip": "/Users/name/Notes/Work" }] }
```

#### 10. `preview` (Live Visual Preview Card)
- **`values` type**: none (display)
- **Fields**: required `preview` object — `variant` (`"article"` | `"cards"` | `"diff"` | `"plan"` default), `palette` (`"ocean"` default | `"paper"` | `"ink"` | `"warm"`), req `title`, optional `badge`/`subtitle`/`body`/`before`/`after`/`cards[]` (`badge`/`title`/`body`)
```json
{ "kind": "preview", "preview": { "variant": "article", "palette": "paper", "title": "Export Preview", "badge": "HTML", "body": "# Title\n> Summary" } }
```

#### 11. `log_list` (Activity / Ratio / Clickable / Timeline List)
- **`values` type**: none (rows with `action_id` invoke `plugin.action`)
- **Fields**: `empty_text` (req in strict mode; defaults to `""` in local dev), optional `label`, `variant` (`"list"` default | `"timeline"` needs `log_timeline`), `entries[]`:
  - Req `title`, optional `sub_text`, `status` (all rows `"→"` enables two-column mapping), `time`, `tone` (semantic or soft palette for dot; soft palette only for `ratio` bar), `ratio` (`0`–`1`), `tooltip`, `action_id` (`<= 128` chars, needs `log_actions`), `media_url`/`copy_text`/`file_name` (needs `log_media`; `copy_text` needs `system:clipboard_write`);
  - Timeline mode adds `kind` (`"event"` | `"span"`), `badge`, `span`, `tags` (`<= 24`), `details` (`<= 64`, expandable).
```json
{ "kind": "log_list", "empty_text": "No logs yet", "entries": [{ "title": "welcome.md", "sub_text": "Work", "time": "14:20", "status": "OK", "tone": "success", "action_id": "open_0" }] }
```

#### 12. `checklist` (Multi-Select / Add-Folder List · Card Top-Level Only)
- **`values` type**: `string[]` (cannot be nested in `group`)
- **Fields**: `id` (req), `value` (`string[]`), `options` (unique `value`, `label`, optional `detail`/`badge`/`tooltip`), optional `label`/`empty_text`/`add_folder` (`bool`, needs `checklist_add_folder`, shows `+` folder picker & per-row remove)/`autosave`/`visible_when`
```json
{ "kind": "checklist", "id": "folders", "add_folder": true, "value": ["/Users/name/Work"], "empty_text": "Click + to add folder", "options": [{ "value": "/Users/name/Work", "label": "Work", "detail": "~/Work" }] }
```

#### 13. `group` (Side-by-Side Form Row)
- **`values` type**: each child writes its own `values[field.id]`
- **Fields**: `fields` (`>= 2` items from `input`, `secret`, `segmented`, `select`, `folder`, `switch`; defaults to `"stacked"`, `switch` stays inline), optional `visible_when`
```json
{ "kind": "group", "fields": [{ "kind": "input", "id": "host", "label": "Host", "value": "" }, { "kind": "input", "id": "port", "label": "Port", "value": "8080" }] }
```

#### 14. `treemap` (Bento Storage Distribution Chart)
- **`values` type**: none (display)
- **Fields**: `tiles` (non-empty: unique `id`, `label`, unsigned int `bytes`, optional `detail`/`file_count`/`color`/`entries[{name,path?,bytes,count?}]`), optional `id` (distinct per chart), unsigned int `total_bytes`, `summary` (req `total_value`, optional `total_label`/`sub_text`/`metrics`)
```json
{ "kind": "treemap", "id": "disk", "total_bytes": 15728640, "summary": { "total_label": "Total", "total_value": "15 MB" }, "tiles": [{ "id": "notes", "label": "Notes", "bytes": 10485760, "color": "notes" }] }
```

#### 15. `icon_strip` (Icon Row Preview · Card Top-Level Only, needs `item_icons`)
- **`values` type**: none
- **Fields**: `icons` (`<= 32` `UIIcon`s), optional `label`/`empty_text`/`visible_when`
```json
{ "kind": "icon_strip", "label": "Toolbar Icons", "icons": [{ "name": "message-square", "tooltip": "Feedback" }, { "chip": "Syncing", "dot": true }], "empty_text": "None" }
```

#### 16. `progress` (Per-Channel Progress Bar · needs `progress_bar`)
- **`values` type**: none
- **Fields**: at least one of `label` or `status`, optional `id`, `channel` (binds live `host.action.progress` updates), `progress` (`0`–`1`), `tone` (`""`|`"accent"`|`"info"`|`"success"`|`"warning"`|`"danger"`), `tooltip`, `visible_when`
```json
{ "kind": "progress", "id": "p_git", "channel": "git", "label": "Git Sync", "status": "Up to date", "progress": 1.0, "tone": "success" }
```

---

## 4. Host Contributions (`manifest.contributes`), Surfaces & `context`

### 4.1 Multi-Surface Isolation & Limits

- Surface identifiers: `"settings_page"` (from `manifest.surfaces`), `"settings_section:<id>"`, `"panel:<id>"`, `"sidebar_section:<id>"`, `"dialog:<id>"`. Isolated per `(plugin_id, notebook_root, surface)`.
- Contribution `id` must match `^[a-z][a-z0-9_-]{0,31}$` and be unique within its category.
- Category caps: `titlebar_buttons` 3, `settings_sections` 8, `commands` 64, `page_menu` 16, `editor_menu` 16, `sidebar_menu` 16, `tab_menu` 16, `panels` 8, `sidebar_sections` 4, `file_badges` 4, `file_icons` 1, `ignored_dirs` 32, `backdrops` 8, `block_decorators` 8, `themes` 8, `stages` 8, `file_viewers` 16, `status_items` 4, `dialogs` 16, `menubar_items` 2, `languages` 16.

### 4.2 All 18 `contributes` Types

| Contribution | Fields & Behavior |
| --- | --- |
| `titlebar_buttons` | `id`, `icon`, `tooltip`, **exclusively one** of `command` or `panel`; optional `default_pinned` (default `true`), `menu` (`<= 8` right-click items). Users can unpin/reorder freely |
| `settings_sections` | `id`, `title`, `tab` (`"ai"`\|`"appearance"`\|`"folders"`\|`"shortcuts"`), optional `icon`; surface `settings_section:<id>` (prefer dedicated `settings_page` for normal settings) |
| `commands` | `id`, `title`, optional `icon`, `shortcut` (e.g. `"cmd-alt-p"`, host-reserved wins), `hidden` (`true` forbids `shortcut` and hides from palette/shortcut settings). Visible commands auto-appear in **Settings → Shortcuts** |
| `page_menu` | Top-right `…` page menu (all page types): `id`, `title`, `command`, optional `icon` |
| `editor_menu` | Editor right-click menu: `id`, `title`, `command`, optional `icon` |
| `sidebar_menu` | File tree context menu: `id`, `title`, `command`, optional `icon`, `targets` (subset of `["note", "folder"]`, default `["note"]`) |
| `tab_menu` | Tab bar right-click menu: `id`, `title`, `command`, optional `icon` (targets the right-clicked tab) |
| `panels` | Right sidebar panel: `id`, `title`, `icon`; surface `panel:<id>` toggled via `host.ui.open_panel`/`toggle_panel` |
| `sidebar_sections` | Collapsible card under the file tree: `id`, `title`, `icon`, optional `collapsible`/`default_collapsed`; surface `sidebar_section:<id>` |
| `file_badges` | Trailing file tree badges (max 2 displayed per row): `id`, `icon`, optional `tooltip`; updated via `host.sidebar.set_badges` |
| `file_icons` | Custom icon pack (max 1): `id`, `pack` (relative `.json <= 512 KiB`: `schema_version: 1`, `categories` 1–16, `icons` 1–256 using `ref` or `spec`), optional `title`/`picker`/`sync_tabs`/`context_menu` (default `true`) |
| `ignored_dirs` | Exact directory name strings (`<= 32`, 1–128 bytes, not `.`/`..`, no `/`/`\`/NUL), excluded from tree, scans, and search |
| `backdrops` | Editor/window vector or paper backdrop: `id`, `title`, `icon`, optional `pattern` (`scatter`\|`grid`\|`watermark`\|`corners`\|`paper_dots`\|`paper_grid`), `density`, `contrast` (`standard`\|`high`), `scope` (`editor`\|`window`, alias `fullscreen`), `opacity` (`0.01`–`0.35`, clamped `0.03`–`0.25`), `tint`, `dark_glow` |
| `status_items` | Bottom status bar entry: `id`, optional `text` (`LocalizedText`), `command`, `icon`; updated via `host.status.set` |
| `dialogs` | Modal dialog: `id`, `title`, optional `width` (`320`–`720`, default `460`), `icon`; surface `dialog:<id>`, opened via `host.ui.open_dialog` returning `dialog_token` |
| `menubar_items` | OS menu bar icon (renders `stroke_paths`/`accent_paths` only): `id`, `icon`, `tooltip`, plus at least one of `command`/`menu` (mutually exclusive, `menu <= 16`, supports `separator: true` and `input: "clipboard"` requiring `system:clipboard_read`) or `drop` (`command`, `accept: ["files","image","text"]`, `extensions <= 32`; macOS only) |
| `block_decorators` | Hidden HTML comment signature block styling: `id`, `signature_prefix` (`^[a-zA-Z0-9][a-zA-Z0-9._:/-]{0,63}$`), `default_callout` (`note`\|`tip`\|`important`\|`warning`\|`caution`), optional `block_kind` (`quote`\|`paragraph`\|`callout`), `legacy_tag_prefix`, `callout_by_kind`, `empty_placeholder` |
| `themes` | External JSON skin: `id`, `title`, `file` (relative `.json <= 512 KiB`, defines `id`, optional `shell_style`: `"glass"`\|`"solid"`, plus optional `light`/`dark`/`surfaces`/`fonts`/`chrome_dark`/`quick_note`/`ai_indicator`); switched via `host.ui.set_theme_skin` |
| `stages` | Offline WebView stage: `id` (required), `title` (required `LocalizedText`), `entry` (required relative HTML path under `web/`, e.g. `"web/index.html"`), `full_window` (optional bool; when `true`, host injects `--stage-titlebar-height`, `--stage-inset-left`, `--stage-inset-right` on `:root`; style top bar with `--app-region: drag` and buttons `no-drag`) |
| `file_viewers` | Per-tab offline WebView file viewer/editor (zero `main.js` & zero permissions for read-only; enabled extensions auto-show in file tree even when `HideNonMarkdownFiles` is on): `id` (req), `title` (req `LocalizedText`), `extensions` (req 1–32 bare/dotted lowercase strings, unsafe executables rejected), `entry` (req relative path inside `web/`), `icon` (optional built-in name or `DuoIconSpec`), `editable` (default `false`; requires `notes:write` or `system:fs` to unlock `markDirty`/`save`), `os_assoc` (default `true`), `priority` (`-1000`..`1000`, default `85`, above generic code `80`, below built-in MD/PDF/media `100`) |
| `languages` | Zero-process, zero-permission syntax highlighting (`category: "language"`, `permissions: []`); see §6 |

### 4.3 `plugin.command` `context` Fields

| Field | When Present | Description |
| --- | --- | --- |
| `source` | Always | `"palette"` \| `"shortcut"` \| `"titlebar"` \| `"page_menu"` \| `"editor_menu"` \| `"sidebar_menu"` \| `"tab_menu"` \| `"status"` \| `"menubar"` \| `"menubar_drop"` |
| `note` | Active or right-clicked notebook file | Notebook-relative `/` path (empty for folders or files outside the notebook) |
| `folder` | `sidebar_menu` on a folder row | Notebook-relative folder path (`note` is empty) |
| `file` | Requires `"notes:path"` | Host absolute path (includes non-Markdown and out-of-notebook files; empty if no tab) |
| `selection` | Requires `"editor:read"` | Current editor selection text |
| `menubar_item` | Menubar source | Triggered `menubar_items[].id` |
| `payload` | Dynamic menubar item click | String payload from `host.menubar.set` (`<= 4096` bytes) |
| `kind` | Menubar drop or `input: "clipboard"` | `"files"` \| `"image"` \| `"text"` (one kind per trigger; priority: files > image > text) |
| `files` | `kind` is `"files"` or `"image"` | Host absolute paths (`<= 50`; clipboard images saved as temporary PNGs cleaned after 24h) |
| `text` | `kind` is `"text"` | Text payload (`<= 64 KiB`) |

`plugin.command` optional result fields: `ok`, `tone`, `status` (shows Toast or OS notification when backgrounded, plus 4s menubar label), `body`, `action`, `show_plugin_icon`, `copy_text` (requires `system:clipboard_write`; works even when Block is in the background).

---

## 5. `window.blockView` Complete API & Offline WebView Security

Both `file_viewers` (isolated per tab, LRU cache of 6) and `stages` run on the same-origin offline protocol (`block-plugin://<id>/` on macOS, `http://<id>.block-plugin.localhost/` on Windows):

- **Modern Offline Security**:
  - Legacy raw-byte `https?://` static regex scans (which broke SVG namespaces and bundled comments) are removed;
  - Enforced by WebView `ContentRules` + same-origin navigation lock (`OnWillNavigate`, popups blocked) + strict offline CSP: locks **`connect-src 'self' data: blob:`** (eliminating Windows WebView2 WebSocket exfiltration) while permitting `script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval'; worker-src 'self' blob:; frame-src 'self' blob:; object-src 'self' blob:; media-src 'self' data: blob:`;
  - Same-origin streams (`/__block_file__`, `web/*`, `/__asset/<token>/<name>`) use `http.ServeContent` with native HTTP `Range` support and never send `Content-Disposition: attachment`;
  - Captures `window.onerror`, `unhandledrejection`, and `console.error` into the host for "Copy Error for AI"; `apps-dev` plugins automatically enable DevTools.

### 5.1 Complete `window.blockView` Method Table

| Method | Surface | Signature | Notes |
| --- | --- | --- | --- |
| `getFileInfo()` | `file_viewers` | `() => Promise<{ plugin_id, viewer_id, path, name, ext, size, editable, readonly, theme, dark, locale, palette }>` | `path` is notebook-relative inside a notebook, or basename only otherwise; `palette` has `{ theme, dark, bg, fg, cardBg, border }` |
| `getFileUrl()` | `file_viewers` | `() => Promise<string>` | Same-origin Range stream URL (`"/__block_file__?v=<rev>"`); always preferred for large files/PDFs/media |
| `readText()` | `file_viewers` | `() => Promise<string>` | Reads bound file as UTF-8 text (artificial 16 MiB cap removed; still prefer `getFileUrl()` for huge files) |
| `readBase64()` | `file_viewers` | `() => Promise<string>` | Reads bound file as Base64 (artificial 32 MiB cap removed; still prefer `getFileUrl()` for large binaries) |
| `markDirty(bool)` | `file_viewers` | `(dirty: boolean) => Promise<{ ok, dirty }>` | Marks tab dirty/clean (requires `editable: true` + `notes:write` or `system:fs`) |
| `save(content)` | `file_viewers` | `(content: string \| { base64: string }) => Promise<{ ok, size }>` | Atomically writes back after path & symlink verification (32 MiB low cap removed; requires `editable: true` + write perm) |
| `openWithDefaultApp()` | `file_viewers` | `() => Promise<{ ok: true }>` | Opens the bound file in OS default app while focused (blocks executables/scripts; in `stages`, call `host.system.open_file` via `invoke`) |
| `revealInFolder()` | `file_viewers` | `() => Promise<{ ok: true }>` | Highlights the bound file in Finder / Explorer while focused (in `stages`, call `host.system.reveal` via `invoke`) |
| `reportError(detail)` | `file_viewers` / `stages` | `(detail: string) => Promise<{ ok: true }>` | Reports a frontend error string to the host (preload also auto-captures `window.error`, `unhandledrejection`, and `console.error`, up to 30 per page) |
| `onThemeChange(fn)` | `file_viewers` | `(fn: (palette) => void) => unsub` | Fires on light/dark switches; also invokes `window.__blockSetTheme(mode, palette)` and sets `document.documentElement.dataset.theme` |
| `getInitState()` | `stages` | `() => Promise<{ stage_id, route, state, theme, locale }>` | Returns initial state passed to `host.stage.open` plus theme & locale |
| `invoke(action, payload)` | `stages` | `(action: string, payload?: any) => Promise<any>` | Invokes `plugin.stage_action` in `main.js` and resolves with its return value |
| `onEvent(fn)` | `stages` | `(fn: (ev) => void) => unsub` | Receives `"stage.state"`, `"theme.changed"`, `"locale.changed"`, and `host.stage.emit` payloads |
| `close()` | `stages` | `() => Promise<void>` | Requests the host to close the stage WebView |

---

## 6. Declarative Language Grammars (`grammars/*.json`)

- **`contributes.languages` entry** (max 16): `id` (req `^[a-z][a-z0-9_-]{0,31}$`), `name` (req `LocalizedText`), `extensions` (at least one of `extensions`/`filenames`; `<= 16` matching `^\.[a-z0-9][a-z0-9._-]{0,23}$`, longest suffix wins), `filenames` (`<= 16`, `<= 64` bytes), `aliases` (`<= 16`), `display_tags` (`<= 8`, `<= 24` bytes, zero Emoji), `grammar` (req relative `.json <= 256 KiB`).
- **`grammars/*.json` top-level** (strict, no unknown fields): req `schema_version: 1` and `states` (1–63 states `^[a-zA-Z_][a-zA-Z0-9_-]{0,31}$`, `<= 128` rules/state, `<= 512` total, max stack depth 9); optional `line_comment`, `block_comment: [open, close]`, `word_chars`, `tab_size` (0–16), `hard_tabs`, `brackets`, `auto_close`, `initial_state` (default `"root"`), `sample`.
- **`GrammarRule`**: req `match` (RE2 anchored `\A(?:...)` at `line[pos:]`); optional `line_start` (column 0 only), `token` (25 valid names below), `captures` (`"1"`–`"16"` → token), `next`/`push`/`pop` (at most one; at least one of the 5 action fields; zero-width matches require a state transition, max 8 consecutive). Empty lines skip rules and end-of-line does not run zero-width `$` pops; place identifier catch-alls after keyword rules.
- **All 25 valid `token` names**: `text`, `keyword`, `type`, `function`, `variable`, `property`, `constant`, `number`, `string`, `escape`, `regexp`, `comment`, `operator`, `punctuation`, `tag`, `attribute`, `meta`, `heading`, `emphasis`, `strong`, `link`, `code`, `inserted`, `deleted`, `invalid`.
- **Built-in languages** (plugins take precedence on overlap): C/C++/C#, Java/Kotlin/Scala/Groovy/Gradle, Swift/Dart, Go (incl. `go.mod`/`go.sum`), Rust, Python, Ruby, PHP, Lua, R, Elixir/HEEx, JS/TS/HTML/Vue/Svelte/Astro/Handlebars/EJS/Go-Helm templates, CSS/SCSS/Less, JSON/JSONC/JSONL, YAML/TOML/INI/Dotenv, Surge/Nginx/Apache/HAProxy/Caddyfile/SSH/Crontab/Procfile/Ignore/Hosts/HTTP, XML/Plist, SQL/Prisma/GraphQL/Protobuf/Thrift, Shell/PowerShell/Batch, Dockerfile/Makefile/CMake/Justfile/HCL/Nix/Zig, ERB/Jinja/Diff/Markdown.
