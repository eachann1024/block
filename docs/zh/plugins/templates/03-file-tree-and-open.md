<!-- ai-guide:skip-start -->
# 模板 03 · 文件树识别非 Markdown 文件与原生/外部打开

> [← 模板 02：笔记与 AI](02-note-editor-ai.md) · [模板 04：大文件与 PDF 查看器 →](04-large-file-viewer.md) · [全量 API 字典](../reference/host-api-reference.md)

---
<!-- ai-guide:skip-end -->

本模板解决高频需求：**在文件树或目录里识别 `.pdf`、`.docx`、`.xlsx`、图片等非 Markdown 文件，右键或一键选择「在 Block 内原生预览」或「调用系统默认软件打开」**。

先记住三个核心分工（避免绕远路）：
1. **文件树可见性**：Block 内置已识别 PDF、图片、音视频与常用源码；`contributes.file_viewers` 的文件树显示遵循用户的「显示非 Markdown 文件」设置。同时，Block 文件树右键菜单原生自带 **「用默认应用打开」**。
2. **在 Block 内打开（原生预览/编辑器/文件查看器）**：调用 **`host.workspace.open_file({ path, new_tab })`**。
3. **用系统默认外部软件打开**：调用 **`host.system.open_file({ path })`**（需 `system:open` + `system:fs` + 窗口聚焦的用户动作；仅限已授权目录且强制安全文档/媒体白名单，硬禁 `.exe`/`.bat`/`.cmd`/`.ps1`/`.sh`/`.app` 等可执行脚本以防 RCE）。定位所在文件夹用 **`host.system.reveal({ path })`**。

## 1. 完整可运行代码（多文件直接粘贴安装）

本插件演示：
- 文件树右键菜单（`sidebar_menu`，含笔记/文件与文件夹）与标签页右键菜单（`tab_menu`），通过 `context.file`（需 `notes:path`）拿到目标绝对路径；
- 一键 **「在 Block 内打开」**（`host.workspace.open_file`）、**「用外部默认软件打开」**（`host.system.open_file`）与 **「在文件夹中显示」**（`host.system.reveal`）；
- 在设置页通过 `host.system.open_dialog` 选择任意本地目录（`system:dialogs`，用户选择后授权该路径，枚举还需声明 `system:fs`），并用 `host.fs.list` 分页（`cursor`/`limit`）扫描目录中的 `.pdf`/`.docx`/`.xlsx` 文档列表，点击条目直接打开。

```text
=== FILE: manifest.json ===
{
  "app": "blockmd",
  "schema_version": 1,
  "id": "doc-launcher",
  "category": "organize",
  "name": {
    "zh": "文档识别与快速打开",
    "en": "Document Scanner & Quick Opener"
  },
  "version": "1.0.0",
  "author": "Your Name",
  "summary": {
    "zh": "扫描笔记本或文件夹中的 PDF 与办公文档，支持在 Block 内原生预览或调用外部默认软件打开。",
    "en": "Scan PDF and office documents in notebooks or folders and open them in Block or external default apps."
  },
  "entry": {
    "js": "main.js"
  },
  "permissions": [
    "notes:read",
    "notes:path",
    "system:fs",
    "system:open",
    "system:dialogs"
  ],
  "permission_reasons": {
    "notes:read": {
      "zh": "列出当前笔记本目录中的文档文件。",
      "en": "List document files inside the active notebook."
    },
    "notes:path": {
      "zh": "在右键文件树或标签页时获知目标文件的本机路径。",
      "en": "Receive the target file path from file tree or tab context menus."
    },
    "system:fs": {
      "zh": "分页扫描你选择的目录并核验待打开的文档路径。",
      "en": "Paginate and scan selected directories for documents."
    },
    "system:open": {
      "zh": "调用系统默认软件打开文档或在文件管理器中定位文件。",
      "en": "Open documents in the OS default app or reveal them in the file manager."
    },
    "system:dialogs": {
      "zh": "弹出系统文件夹选择框让你指定要扫描的文档目录。",
      "en": "Show a native folder picker to choose a document directory."
    }
  },
  "surfaces": ["settings_page"],
  "contributes": {
    "commands": [
      {
        "id": "open_in_block",
        "title": { "zh": "在 Block 新标签页预览", "en": "Preview in New Block Tab" }
      },
      {
        "id": "open_external",
        "title": { "zh": "用外部默认软件打开", "en": "Open in Default External App" }
      },
      {
        "id": "reveal_file",
        "title": { "zh": "在文件管理器中定位", "en": "Reveal in File Manager" }
      }
    ],
    "sidebar_menu": [
      {
        "id": "ctx_open_block",
        "title": { "zh": "在 Block 新标签页打开", "en": "Open in New Block Tab" },
        "command": "open_in_block",
        "targets": ["note"]
      },
      {
        "id": "ctx_open_ext",
        "title": { "zh": "用外部默认软件打开", "en": "Open in External App" },
        "command": "open_external",
        "targets": ["note"]
      }
    ],
    "tab_menu": [
      {
        "id": "tab_open_ext",
        "title": { "zh": "用外部默认软件打开", "en": "Open in External App" },
        "command": "open_external"
      }
    ]
  },
  "icon": {
    "view_box": "0 0 24 24",
    "fill_paths": ["M5 4h9l5 5v11H5z"],
    "stroke_paths": ["M5 4h9l5 5v11H5z", "M14 4v5h5"],
    "accent_paths": ["M10 14l4-4", "M11 10h3v3"]
  }
}

=== FILE: main.js ===
let locale = "zh";
let notebookRoot = "";

const tr = (zh, en) => (locale.toLowerCase().startsWith("en") ? en : zh);
const TARGET_EXTS = new Set([".pdf", ".docx", ".xlsx", ".pptx", ".csv", ".txt", ".epub"]);

function extOf(name) {
  const idx = name.lastIndexOf(".");
  return idx >= 0 ? name.slice(idx).toLowerCase() : "";
}

function loadState() {
  const res = callHost("host.storage.get", { key: "state" });
  return res?.found && res.value
    ? res.value
    : { scan_dir: "", open_mode: "workspace", files: [] };
}

function saveState(st) {
  callHost("host.storage.set", { key: "state", value: st });
}

function scanDocuments(dirPath) {
  if (!dirPath) return [];
  const found = [];
  let cursor = "";
  for (let page = 0; page < 10; page += 1) {
    const params = { path: dirPath, recursive: true, limit: 200 };
    if (cursor) params.cursor = cursor;
    const res = callHost("host.fs.list", params);
    const entries = Array.isArray(res?.entries) ? res.entries : [];
    for (const ent of entries) {
      if (ent.is_dir) continue;
      if (TARGET_EXTS.has(extOf(String(ent.name || "")))) {
        found.push({
          name: ent.name,
          rel: ent.rel_path || ent.name,
          path: ent.path,
          size: Number(ent.size || 0),
        });
      }
    }
    if (!res?.next_cursor || found.length >= 200) break;
    cursor = String(res.next_cursor);
  }
  return found.slice(0, 100);
}

function formatSize(bytes) {
  if (bytes >= 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  if (bytes >= 1024) return `${Math.round(bytes / 1024)} KB`;
  return `${bytes} B`;
}

function openFileByMode(absPath, mode) {
  if (!absPath) {
    return { ok: false, tone: "warning", status: tr("未获取到有效文件路径", "No valid file path") };
  }
  if (mode === "external") {
    callHost("host.system.open_file", { path: absPath });
    return { ok: true, tone: "success", status: tr("已调用外部默认软件打开", "Opened in default external app") };
  }
  if (mode === "reveal") {
    callHost("host.system.reveal", { path: absPath });
    return { ok: true, tone: "info", status: tr("已在文件管理器中定位", "Revealed in file manager") };
  }
  callHost("host.workspace.open_file", { path: absPath, new_tab: true });
  return { ok: true, tone: "success", status: tr("已在 Block 标签页打开", "Opened in Block tab") };
}

function buildPage(st) {
  const activeDir = st.scan_dir || notebookRoot;
  const entries = (st.files || []).map((f, idx) => ({
    title: f.name,
    sub_text: f.rel,
    status: formatSize(f.size),
    tone: extOf(f.name) === ".pdf" ? "logs" : "config",
    tooltip: f.path,
    action_id: `open_idx_${idx}`,
  }));

  return {
    title: tr("文档识别与快速打开", "Document Scanner & Quick Opener"),
    status:
      st.files && st.files.length > 0
        ? tr(`发现 ${st.files.length} 份文档`, `${st.files.length} documents found`)
        : "",
    header_actions: [
      {
        id: "scan_now",
        label: tr("扫描目录", "Scan Folder"),
        busy_label: tr("扫描中...", "Scanning..."),
        variant: "primary",
      },
    ],
    cards: [
      {
        id: "scope",
        title: tr("扫描范围与打开方式", "Scope & Open Mode"),
        items: [
          {
            kind: "kv",
            rows: [
              {
                label: tr("目标目录", "Target Folder"),
                value: activeDir || tr("未选择（默认当前笔记本）", "Not set (active notebook)"),
                tooltip: activeDir,
              },
            ],
          },
          {
            kind: "segmented",
            id: "open_mode",
            label: tr("点击列表项时", "When Clicking a Document"),
            value: st.open_mode || "workspace",
            options: [
              { value: "workspace", label: tr("Block 内原生打开", "Open in Block") },
              { value: "external", label: tr("外部默认软件", "External App") },
              { value: "reveal", label: tr("定位文件夹", "Reveal") },
            ],
          },
          {
            kind: "actions",
            buttons: [
              { id: "pick_dir", label: tr("选择目录...", "Choose Folder..."), variant: "secondary" },
              { id: "save_mode", label: tr("保存打开方式", "Save Mode"), variant: "primary" },
            ],
          },
        ],
      },
      {
        id: "docs-list",
        title: tr("已识别的 PDF 与办公文档（点击直接打开）", "Detected PDFs & Documents (Click to Open)"),
        items: [
          {
            kind: "log_list",
            empty_text: tr("点击顶栏「扫描目录」列出文档", "Click 'Scan Folder' above to list documents"),
            entries,
          },
        ],
      },
    ],
  };
}

serve(async (method, params) => {
  switch (method) {
    case "plugin.initialize":
      locale = String(params?.locale || "zh");
      notebookRoot = String(params?.notebook_root || "");
      return { ready: true };

    case "plugin.render": {
      const st = loadState();
      if (typeof params?.values?.open_mode === "string") {
        st.open_mode = params.values.open_mode;
      }
      return { page: buildPage(st), values: { open_mode: st.open_mode || "workspace" } };
    }

    case "plugin.action": {
      const actionId = String(params?.action_id || "");
      const st = loadState();
      if (typeof params?.values?.open_mode === "string") {
        st.open_mode = params.values.open_mode;
      }

      if (actionId === "pick_dir") {
        const picked = callHost("host.system.open_dialog", {
          title: tr("选择文档目录", "Select Document Folder"),
          directory: true,
        });
        if (!picked?.canceled && Array.isArray(picked?.paths) && picked.paths[0]) {
          st.scan_dir = picked.paths[0];
          st.files = scanDocuments(st.scan_dir);
          saveState(st);
          return {
            ok: true,
            tone: "success",
            status: tr(`已扫描 ${st.files.length} 份文档`, `Scanned ${st.files.length} documents`),
            page: buildPage(st),
          };
        }
        return { ok: false, tone: "info", status: tr("已取消选择", "Canceled") };
      }

      if (actionId === "save_mode") {
        saveState(st);
        return { ok: true, tone: "success", status: tr("已保存默认打开方式", "Saved open mode"), page: buildPage(st) };
      }

      if (actionId === "scan_now") {
        const targetDir = st.scan_dir || notebookRoot;
        if (!targetDir) {
          return { ok: false, tone: "warning", status: tr("请先打开笔记本或选择一个目录", "Open a notebook or pick a folder first") };
        }
        st.files = scanDocuments(targetDir);
        saveState(st);
        return {
          ok: true,
          tone: "success",
          status: tr(`共找到 ${st.files.length} 份文档`, `Found ${st.files.length} documents`),
          page: buildPage(st),
        };
      }

      if (actionId.startsWith("open_idx_")) {
        const idx = Number(actionId.slice("open_idx_".length));
        const item = st.files && st.files[idx];
        if (!item) return { ok: false, tone: "warning", status: tr("文档已过期，请重新扫描", "Stale entry, scan again") };
        return openFileByMode(item.path, st.open_mode || "workspace");
      }

      return { ok: false, status: tr("未知操作", "Unknown action") };
    }

    case "plugin.command": {
      const id = String(params?.command_id || "");
      const filePath = String(params?.context?.file || "");
      if (id === "open_in_block") return openFileByMode(filePath, "workspace");
      if (id === "open_external") return openFileByMode(filePath, "external");
      if (id === "reveal_file") return openFileByMode(filePath, "reveal");
      return { ok: false, status: tr("未知命令", "Unknown command") };
    }

    case "plugin.event":
      if (params?.event === "locale.changed" && params?.locale) locale = String(params.locale);
      return { handled: true };

    case "plugin.shutdown":
      return { ok: true };

    default:
      return {};
  }
});
```

## 使用示例

1. 按[安装指南](../reference/install-debug-and-store.md)安装上方一组完整代码。
2. **文件树 / 标签页右键直接打开**：在左侧文件树或顶部标签页右键任意 PDF/文档，即可直接点击 **「在 Block 新标签页打开」**（Block 原生 PDF 预览）或 **「用外部默认软件打开」**（如 Adobe Acrobat / Preview / WPS）。
3. **批量扫描外部目录**：打开「设置 → 已安装 → 文档识别与快速打开」，点击 **「选择目录…」** 或顶栏 **「扫描目录」**，点击列表里的任意文档行即可按所选模式一键打开。

## 单击文件夹名

在 `contributes.commands` 声明 `open_folder`，申请 `notes:read`，再给 `sidebar_menu` 添加一项，例如 `{"id":"folder_view","title":{"zh":"查看文件夹","en":"View folder"},"command":"open_folder","targets":["folder"],"folder_open":true}`。

支持此入口的宿主会提供 `folder_open` 能力。单击名称和右键菜单都走 `plugin.command`，`context.source` 为 `sidebar_menu`，`context.folder` 是当前笔记本内的相对路径，`context.note` 为空。箭头仍展开或收起。没有可用项或有多个插件同时匹配时，单击名称也展开或收起，可从右键菜单选择命令。旧版若拒绝该字段，移除它即可只保留右键入口。

## 文件树多选与工作区事件

先检查 `workspace_controls`。单选仍沿用原命令上下文。

1. 在 `sidebar_menu` 项加 `"multi_select": true`。有 `notes:read` 时，多选命令收到 `context.sidebar_selection`，包含最多 256 个已选根项的相对路径 `path` 和目录标记 `folder`。非 Markdown 文件另需 `notes:path`。
2. 选中 2 至 32 篇 Markdown 笔记且已有 Archive 目录时，申请 `notes:write`，在该命令内调用 `callHost("host.workspace.move_selection", {destination:"Archive"})`。Block 预览原选区，用户确认后移动并更新链接。核对 `cancelled`、`partial` 和 `moved` 再报告结果。
3. 声明 `events:workspace` 后读取 `host.workspace.tabs`，在 `plugin.event` 处理 `tab.active_changed`、`tab.closed` 和 `notebook.switched`。按 `window_id` 分开记录，收到新 `scope_id` 即丢弃旧标识。有 `notes:read` 时按 `batch_id` 去重 `workspace.moved`，每批带 `end: true`，不回发给写入者。
4. 前台用户操作中，有 `commands:execute` 可调用 `host.workspace.activate_tab` 和 `host.workspace.request_layout`。布局同时传 `sidebar`、`outline`，或传 `{restore:true}`。用户也能从页面菜单恢复原布局。
