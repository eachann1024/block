<!-- ai-guide:skip-start -->
# Host UI Contributions (`manifest.contributes`)

> [← Protocol, UI & SDK](protocol-and-ui.md) · [Docs Home](../README.md) · [Language Extensions →](languages.md)

---
<!-- ai-guide:skip-end -->

## 7. Host UI Contributions

Plugins extend Block outside their settings page via `manifest.contributes`. Contributions include titlebar buttons, built-in settings sections, commands and shortcuts, context menus, sidebar sections, file tree badges, file icon packs, ignored directories, editor backdrops, block decorators, theme skins, offline WebView stages, per-tab offline file viewers (`file_viewers`), panels, status items, dialogs, and system menu bar items. See [Manifest & Permissions](manifest.md) for defaults and explicit permission requirements.

### 7.1 Multi-Surface Rendering & State Isolation

- Declare `["settings_page"]` in `manifest.surfaces` if your plugin needs a dedicated settings page; `settings_sections`, `panels`, `sidebar_sections`, and `dialogs` automatically expose prefixed surfaces:
  - `"settings_section:<id>"`
  - `"panel:<id>"`
  - `"sidebar_section:<id>"`
  - `"dialog:<id>"`
- The host passes `params.surface` to `plugin.render` and `plugin.action` and isolates loading state, busy/feedback status, form values, polling intervals, and notebook context per `(plugin_id, notebook_root, surface)`.

### 7.2 `manifest.contributes` Fields

Shared validation rules:
- Contribution `id`s must match `^[a-z][a-z0-9_-]{0,31}$` and be unique within each category.
- All `LocalizedText` fields require non-empty `zh` and `en` with zero Emoji. Every `DuoIconSpec` requires `view_box == "0 0 24 24"`, `>= 1` `stroke_paths`, `<= 16` combined paths, and `<= 4096` total path bytes.
- Per-category limits: `titlebar_buttons` 3, `settings_sections` 8, `commands` 64, `page_menu` 16, `editor_menu` 16, `sidebar_menu` 16, `tab_menu` 16, `panels` 8, `sidebar_sections` 4, `file_badges` 4, `file_icons` 1, `backdrops` 8, `block_decorators` 8, `themes` 8, `stages` 8, `file_viewers` 16, `status_items` 4, `dialogs` 16, `menubar_items` 2.

1. **`titlebar_buttons`** (max 3 per plugin): icon buttons in the plugin extension toolbar. Requires `id`, `icon`, `tooltip`, and **exclusively one** of `command` or `panel`, plus optional boolean `default_pinned` (defaults to `true`; when `false`, the button starts tucked into the "Extensions" section at the bottom of the page `…` menu on first install) and optional `menu` (up to 8 `MenuContrib` items with `id`, `title`, `command`, and optional `icon`, shown in the button's right-click menu above the host "Unpin" item). Users can right-click any button to unpin it, drag to reorder, and drag the extension toolbar to reposition it with no 3-button host limit.
2. **`settings_sections`**: appends a declarative card to a built-in settings tab (`tab`: `"ai"` | `"appearance"` | `"folders"` | `"shortcuts"`). Prefer a dedicated `settings_page` unless a single setting genuinely belongs in a built-in tab.
3. **`commands`**: registers command handlers, command palette entries, and optional default `shortcut` (e.g. `"cmd-alt-p"`; host-reserved shortcuts take precedence). Block automatically surfaces visible plugin commands under **Settings → Shortcuts** and at the bottom of the plugin's settings page—do not build custom shortcut pickers. Set `"hidden": true` (cannot be combined with `shortcut`) for internal commands only triggered by host UI such as `menubar_items` menus or drop targets; hidden commands remain callable via `plugin.command` but do not appear in the command palette or shortcut settings.
4. **`page_menu`**: appends items to the page `…` menu (`id`, `title`, `command`, optional `icon`).
5. **`editor_menu`**: appends items to the editor context menu (`id`, `title`, `command`, optional `icon`).
6. **`sidebar_menu`**: appends items to the file tree context menu (`id`, `title`, `command`, optional `icon`, optional `targets`: subset of `["note", "folder"]`, default `["note"]`). Sets `context.note` for notes or `context.folder` for folders.
6.1. **`tab_menu`**: appends items to tab context menus (`context.source: "tab_menu"`). Targets the right-clicked tab; files outside the notebook have empty `note` and provide `context.file` when holding `"notes:path"`.
7. **`panels`**: right-side panels (`id`, `title`, `icon`; surface `"panel:<id>"`).
8. **`sidebar_sections`** (max 4): compact collapsible cards below the file tree (`id`, `title`, `icon`, optional `collapsible`, `default_collapsed`; surface `"sidebar_section:<id>"`).
9. **`file_badges`** (max 4): trailing file tree badges pushed via `host.sidebar.set_badges` (max 2 shown per row; cleared on disable/uninstall).
9.1. **`file_icons`** (max 1): custom notebook/file/folder icon pack (`id`, `pack` relative `.json <= 512 KiB`, optional `title`, `picker`, `sync_tabs`, `context_menu` default `true`). Pack schema: `schema_version: 1`, `categories` (1–16), `icons` (1–256, each using either host `ref` or inline `spec`).
9.2. **`ignored_dirs`** requires an explicit `"ui:sidebar"` declaration. Each list accepts up to 32 exact directory names of 1–128 bytes each. Names may not contain `/`, `\`, or NUL, or equal `.` or `..`. An enabled plugin can exclude matching directories and their contents from the file tree, workspace scans, and search in every notebook, including when Show Hidden Files is on. Disable or uninstall removes that plugin's exclusions and refreshes the tree.
10. **`backdrops`** (max 8): custom editor or full-window vector or paper-grain backgrounds controlled via `host.ui.set_backdrop` (`pattern`: `"scatter"` | `"grid"` | `"watermark"` | `"corners"` | `"paper_dots"` | `"paper_grid"`; `density`, `contrast`, `scope`: `"editor"` default | `"window"` (`"fullscreen"` alias), `opacity` clamped to `0.03`–`0.25`, `tint`, `dark_glow`).
11. **`status_items`**: bottom status bar entries (`id`, optional `text`, `command`, `icon`).
12. **`dialogs`**: modal dialogs opened via `host.ui.open_dialog` (`id`, `title`, optional `width` `320`–`720` default `460`, `icon`; surface `"dialog:<id>"`).
13. **`menubar_items`** (max 2): OS menu bar icons (`id`, `icon`—template strokes only, `fill_paths` omitted—`tooltip`, and at least one of `command`, `menu` (`<= 16`), or `drop`; `command` and `menu` are mutually exclusive). Menu items with `input: "clipboard"` require `"system:clipboard_read"`. Drag-and-drop (`drop`) is currently macOS-only (`ui_capabilities` includes `"menubar_drop"`).
14. **`block_decorators`** (max 8; requires `"ui:appearance"` or `"editor:write"`): matches hidden HTML comment signatures to render Callout styling and empty placeholders (`id`, `signature_prefix`, `default_callout`, optional `block_kind`, `legacy_tag_prefix`, `callout_by_kind`, `empty_placeholder`).
15. **`themes`** (max 8; requires `"ui:appearance"`): JSON theme skins (`id`, `title`, `file` relative `.json <= 512 KiB`) switched via `host.ui.set_theme_skin`. Each skin JSON may declare `shell_style` (`"glass"` default, or `"solid"` to switch off the Liquid Glass floating shell and restore the classic solid Ocean Paper chrome) alongside optional `light`, `dark`, `surfaces`, `fonts`, `chrome_dark`, `quick_note`, and `ai_indicator` overrides (a skin defining `shell_style` does not need to redefine color maps).
16. **`stages`** (max 8; requires `"ui:appearance"`, `"ui:commands"`, or `"ui:panels"`): offline WebView stages served from `web/` (`<= 128` regular files, `<= 4 MiB` check limit / `<= 16 MiB` serve limit) over `block-plugin://<plugin-id>/...` with `window.blockView` (`getInitState`, `invoke`, `onEvent`, `close`) and 4-layer offline isolation (static `http://`/`https://` literal ban in `web/`, WebView `ContentRules` blocking external HTTP/WS, same-origin navigation lock with no popups, strict CSP `connect-src 'none'; script-src 'self'`). `full_window` stages also cover the title bar: the host sets `--stage-titlebar-height`, `--stage-inset-left`, and `--stage-inset-right` on `:root` and updates them on full-screen changes (all `0px` for other stages). Pad your top bar with the insets to stay clear of the window controls, and mark it `--app-region: drag` (buttons `no-drag`) so it moves the window.
17. **`file_viewers`** (max 16; pure offline viewers require no `entry.js`/`entry.wasm` and no permissions when read-only): registers per-tab offline WebView viewers/editors bound to file extensions. When enabled, Block automatically registers each viewer in `FileTypeRegistry` (opening matching files from the sidebar, tabs, drag-and-drop, and Finder/Explorer/Linux "Open With" in an isolated tab), resolves default file icons, and synchronizes `os_assoc` extensions into OS "Open With" stores (macOS/Windows/Linux, protected by the unsafe executable/package blocklist); disabling or uninstalling automatically unregisters formats and cleans up OS associations.
    - **Fields**:
      - `id` (required): unique within plugin (`^[a-z][a-z0-9_-]{0,31}$`).
      - `title` (required `LocalizedText`): `{"zh": "...", "en": "..."}`, zero Emoji.
      - `extensions` (required array, 1–32 entries): e.g. `[".csv", ".tsv"]` or `["csv", "tsv"]` (normalized to bare lowercase; rejects unsafe system extensions such as `.exe`, `.dmg`, `.app`, `.pkg`, `.dll`, `.so`).
      - `entry` (required string): relative path inside `web/` (e.g. `"web/viewer.html"`; no `..`, no symlinks, static `web/` offline check forbids `http://`/`https://` literals, `<= 128` regular files, `<= 4 MiB` per file).
      - `icon` (optional): either a built-in icon identifier string (e.g. `"file-code"`, `"table"`, `"book"`) or a `DuoIconSpec` object.
      - `editable` (optional bool, default `false`): enables `markDirty` and `save` when the plugin also declares and is granted `"notes:write"` or `"system:fs"`.
      - `os_assoc` (optional bool, default `true`): when `true` or omitted, automatically registers safe extensions into OS "Open With" (`Viewer` role, `Alternate` rank).
      - `priority` (optional integer, `-1000`..`1000`, default `85` when omitted/`0`): higher wins; `85` sits above generic built-in code/text (`80`) and below built-in rich formats like Markdown/PDF/media (`100`).
    - **Per-Tab Sandbox & `window.blockView` API**: Each open file tab runs in its own isolated `block-plugin://<plugin-id>/...` WebView (with LRU tab caching, 4-layer offline isolation, and CSP `script-src 'self' 'wasm-unsafe-eval'; connect-src 'self' data: blob:; frame-src 'none'; object-src 'none'`; put JS in `web/*.js` rather than inline `<script>`). The host strictly binds each WebView page to the single file open in that tab—it can never read or write arbitrary disk paths:
      - `await window.blockView.getFileInfo()` → `{ plugin_id, viewer_id, path, name, ext, size, editable, readonly, theme, dark, locale, palette }` (`path` is notebook-relative when inside an open notebook, or basename only otherwise).
      - `await window.blockView.readText()` → UTF-8 text of the bound file (`<= 16 MiB`).
      - `await window.blockView.readBase64()` → Base64 string of the bound file (`<= 32 MiB`).
      - `await window.blockView.getFileUrl()` → same-origin controlled URL (`"/__block_file__?v=<rev>"`) streaming only the tab's bound file with Range support (usable with `fetch()`, `<img>`, `<audio>`, `<video>`, etc.).
      - `await window.blockView.markDirty(bool)` → marks the tab dirty/clean (requires `editable: true` + write permission).
      - `await window.blockView.save(content)` → atomically writes a UTF-8 `string` or `{ base64: "..." }` back to the bound file after path/symlink verification (`<= 32 MiB`; requires `editable: true` + write permission).
      - `window.blockView.onThemeChange((t) => ...)` and `window.__blockSetTheme = (theme, palette) => ...` → automatically invoked on light/dark theme switches (`theme` is `"light"` or `"dark"`, `palette` has `{ theme, dark, bg, fg, cardBg, border }`; host also updates `document.documentElement.dataset.theme`).
    - **Minimal Copy-Paste Template (Zero-Process `.csv` Viewer)**:
      ```text
      csv-table-viewer/
      ├── manifest.json
      ├── README.md
      ├── README.en.md
      └── web/
          ├── viewer.html
          └── viewer.js
      ```
      `manifest.json`:
      ```json
      {
        "app": "blockmd",
        "schema_version": 1,
        "id": "csv-table-viewer",
        "category": "tools",
        "name": { "zh": "CSV 表格查看器", "en": "CSV Table Viewer" },
        "version": "1.0.0",
        "author": "Your Name",
        "summary": {
          "zh": "在标签页中以清晰表格预览 CSV 文件。",
          "en": "Preview CSV files as clean tables in a dedicated tab."
        },
        "icon": {
          "view_box": "0 0 24 24",
          "stroke_paths": ["M4 5h16v14H4z", "M4 10h16", "M10 5v14"]
        },
        "contributes": {
          "file_viewers": [
            {
              "id": "csv",
              "title": { "zh": "CSV 查看器", "en": "CSV Viewer" },
              "extensions": [".csv"],
              "entry": "web/viewer.html",
              "icon": "file-code",
              "editable": false,
              "os_assoc": true
            }
          ]
        }
      }
      ```
      `web/viewer.html`:
      ```html
      <!doctype html>
      <html>
      <head>
        <meta charset="utf-8" />
        <style>
          body { margin: 0; padding: 16px; font-family: system-ui, sans-serif; }
          table { border-collapse: collapse; width: 100%; font-size: 13px; }
          th, td { border: 1px solid var(--border, #d0d7de); padding: 6px 10px; text-align: left; }
        </style>
      </head>
      <body>
        <h3 id="title"></h3>
        <div id="app"></div>
        <script src="viewer.js"></script>
      </body>
      </html>
      ```
      `web/viewer.js`:
      ```js
      window.__blockSetTheme = (mode, p) => {
        if (!p) return;
        document.body.style.background = p.bg;
        document.body.style.color = p.fg;
        document.documentElement.style.setProperty("--border", p.border);
      };
      (async () => {
        const info = await window.blockView.getFileInfo();
        window.__blockSetTheme(info.theme, info.palette);
        document.getElementById("title").textContent = info.name;
        const text = await window.blockView.readText();
        const rows = text.trim().split(/\r?\n/).map((line) => line.split(","));
        const table = document.createElement("table");
        rows.forEach((cols, rIdx) => {
          const tr = document.createElement("tr");
          cols.forEach((cell) => {
            const el = document.createElement(rIdx === 0 ? "th" : "td");
            el.textContent = cell.trim();
            tr.appendChild(el);
          });
          table.appendChild(tr);
        });
        document.getElementById("app").appendChild(table);
      })();
      ```

### 7.3 `plugin.command` & Workspace `plugin.event`

1. **`plugin.command`** (Host -> Plugin, 30s timeout; auto-starts plugin if stopped):
   - Request `params`: `{"command_id", "context": {"note"?, "folder"?, "file"?, "selection"?, "source", ...}}`.
   - `context.file` requires `"notes:path"`; `context.selection` requires `"editor:read"`. Menubar sources also pass `menubar_item`, `payload`, `kind` (`"files"` | `"image"` | `"text"`), `files` (`<= 50`), and `text` (`<= 64 KiB`). Temporary image drop PNGs live in a plugin temp dir and are cleaned after 24 hours.
   - Return `result`: optional `ok`, `tone`, `status`, `body`, `action`, `show_plugin_icon`, and `copy_text` (requires `"system:clipboard_write"`; works even when Block is in the background).
2. **Workspace `plugin.event`** (`"events:workspace"`, 5s timeout, delivered only to already-running plugins):
   - `"note.opened"` (`{"path"}`), `"theme.changed"` (`{"theme": "light"|"dark"}`), `"locale.changed"` (`{"locale": "zh"|"en"}`).

### 7.4 Host UI RPC Methods (Plugin -> Host)

> Note: Methods marked `"ui:*" (default-allowed)` are checked against that permission in code, which is auto-granted without declaring it in `manifest.permissions`. Methods marked **explicit** or sensitive permissions must be declared in `manifest.permissions`. See the [Host Method Index](protocol-and-ui.md#host-method-index) for all 77 `host.*` methods.

1. **`host.titlebar.set_button`** (checks `"ui:titlebar"`, default-allowed; requires `id` in `contributes.titlebar_buttons`): `{"id", "badge"?, "active"?}` (`badge <= 3` runes).
2. **`host.status.set`** (checks `"ui:status"`, default-allowed; requires `id` in `contributes.status_items`): `{"id", "text"?, "tooltip"?, "icon"?, "show_plugin_icon"?, "clear_icon"?}` (`text <= 40` runes, no Emoji; `tooltip <= 200` runes).
5. **`host.ui.toast`** (no permission check): in-app top-right notification banner (`message` required `<= 160`, optional `body <= 1000`, `tone`, `icon`, `show_plugin_icon`, `action` callback to `plugin.action` with `surface: "toast"`). Returns `{"ok": true, "shown", "queued"}`.
5.1. **`host.ui.open_settings`** (no permission check; requires `"open_settings"` capability and `"settings_page"` surface): opens the plugin's Settings page.
6. **`host.ui.open_dialog` / `host.ui.close_dialog`** (checks `"ui:notify"`, default-allowed; requires `id` in `contributes.dialogs`): `{"id"}`. `open_dialog` returns `{"ok": true, "dialog_token": "dlg-..."}`. Actions from that `dialog:*` surface carry the active dialog instance's `dialog_token` (reused across actions within the same open dialog instance).
7. **`host.ui.open_panel` / `close_panel` / `toggle_panel`** (checks `"ui:panels"`, default-allowed; requires `id` in `contributes.panels`): `{"id"}`; `toggle_panel` returns `{"ok": true, "open": true|false}`. The host slides panels open and shut with the same OS-native motion as its own sidebars (macOS, Windows and Linux curves), however they are opened; plugins do not animate panels themselves.
8. **`host.ui.refresh`** (no permission check; requires declared `surface`): `{"surface"}` asynchronously re-renders an already-opened surface; returns `{"ok": true}` or `{"ok": true, "skipped": true}` if notebook scope does not match.
9. **`host.sidebar.set_badges` / `get_badges`** (checks `"ui:sidebar"`, default-allowed; `set_badges` requires `badge_id` in `contributes.file_badges`): `{"badge_id": "review-mark", "notebook_root"?, "clear"?, "patch"?, "entries": {...}}` (`<= 512` entries, `text <= 4` no Emoji, `tooltip <= 120` no Emoji, `tone` in `accent|success|warning|danger`).
9.1. **`host.sidebar.set_file_icons` / `get_file_icons`** (checks `"ui:sidebar"`, default-allowed; `set_file_icons` requires `contributes.file_icons`): `entries` (`<= 2048`, `"."` for notebook itself), `tint` (`none|blue|teal|green|amber|red|purple`), `prefs` (`picker`, `sync_tabs`, `context_menu`), `clear` (current notebook) or `clear_all: true` (every notebook, also drops recents; returns removed `count`). Icons, prefs, and recents survive uninstall so a reinstall restores them; they render only while the plugin is enabled.
9.2. **`host.sidebar.set_ignored_dirs` / `host.sidebar.get_ignored_dirs`** both require an explicit `"ui:sidebar"` declaration. See the [JSON-RPC protocol](protocol-and-ui.md) for request and response shapes.
10. **`host.editor.selection`** (`"editor:read"`): `{"note", "text", "has_focus"}`.
11. **`host.editor.insert`** (`"editor:write"`): `{"text", "note"?, "mode": "replace"|"insert"}` (`text` required string `<= 4 MiB`; parses Markdown into native blocks and saves immediately; rejects folder/out-of-notebook context menu targets with `-32004`).
12. **`host.menubar.set`** (checks `"ui:menubar"`, default-allowed; requires `id` in `contributes.menubar_items`): `{"id", "title"?, "tooltip"?, "menu"?, "clear_menu"?}` (`title <= 16` no Emoji, `menu <= 20` dynamic items in memory, `payload <= 4096` bytes).
13. **`host.ui.set_background_error` / `clear_background_error`** (no permission check): `{"key", "label", "detail", "retry_action", "retry_label", "retry_payload", "severity": "danger"|"warning"}` (max 32 keys/plugin; omitting `key` on clear clears all).
14. **`host.ui.theme_skin_state` / `host.ui.set_theme_skin`**:
    - **Runtime permission**: both check `"ui:appearance"` (default-allowed at runtime even if omitted from `manifest.permissions`).
    - **Manifest validation**: declaring non-empty `contributes.themes` requires explicit `"ui:appearance"` in `manifest.permissions`.
    - **Per-method contribution requirement**:
      - `host.ui.theme_skin_state` (`{}`): does **not** require `contributes.themes`; plugins without `themes` can call it with default permissions and receive `{"id", "enabled", "skin_id"}` (`skin_id` is optional and only returned while a skin is active; otherwise `enabled` is `false`).
      - `host.ui.set_theme_skin` (`{"id", "enabled": true|false}`): **requires** `contributes.themes`; activates or deactivates a declared theme skin and persists state in `contrib-state.json`.
15. **`host.stage.*`**:
    - **Runtime permission**: all four methods check `"ui:appearance"`, `"ui:commands"`, or `"ui:panels"` (all three are default-allowed at runtime).
    - **Manifest validation**: declaring non-empty `contributes.stages` requires explicitly declaring at least one of `"ui:appearance"`, `"ui:commands"`, or `"ui:panels"` in `manifest.permissions`.
    - **Per-method contribution requirement**:
      - `host.stage.open` (`{"id", "route", "state"}` -> `{"ok": true, "open": true, "stage": {...}}`) and `host.stage.emit` (`{"id", "event", "payload"}` -> `{"ok": true}`): **require** `contributes.stages` (`room` is accepted as a legacy alias of `route`; `state` and `payload` accept any valid JSON up to 2 MiB).
      - `host.stage.close` (`{"id"}`) and `host.stage.state` (`{}`): do **not** require `contributes.stages`; plugins without `stages` (or without an open stage) receive `{"ok": true, "closed": false}` and `{"open": false}` respectively (when open, `state` returns `{"open": true, "stage_id", "route", "state"}`).

### 7.5 Editor Backdrop Methods (`host.ui.backdrop` / `host.ui.set_backdrop`)

Controls editor or full-window vector or paper-grain backdrops declared in `contributes.backdrops` (checks `"ui:appearance"`, default-allowed; `set_backdrop` requires `contributes.backdrops`):

- **`host.ui.backdrop`** (`{}`): returns persisted backdrop state `{"id", "enabled", "pattern", "density", "contrast", "scope", "opacity", "tint", "dark_glow"}` (`scope` defaults to `"editor"`).
- **`host.ui.set_backdrop`**: updates and persists backdrop state in `contrib-state.json` (omitted style fields keep existing or manifest defaults; `scope`: `"editor"` for the centered text column or `"window"`—`"fullscreen"` is accepted as an alias and normalized to `"window"`—to fill the entire editor canvas and empty page stage edge-to-edge without extending into the sidebar or titlebar; treats the canvas border as grid index 0 so the first drawn dot/grid line never sits on the border, automatically clears the left outline rail, and keeps floating panels, menus, tooltips, modals, and toasts isolated above it; disabled automatically when the plugin is turned off) and returns the normalized state object.

<!-- ai-guide:skip-start -->
---

Next: [5. Language Extensions →](languages.md)
<!-- ai-guide:skip-end -->
