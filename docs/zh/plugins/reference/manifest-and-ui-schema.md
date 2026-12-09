<!-- ai-guide:skip-start -->
# 参考 02 · 清单、声明式 UI 与宿主扩展点 Schema

> [← 全量 API 字典](host-api-reference.md) · [L0 总控地图](../00-architecture-and-router.md) · [安装、调试与上架 →](install-debug-and-store.md)

---
<!-- ai-guide:skip-end -->

本文是 `manifest.json`、双轨校验规则、16 种 `UIItem` 原生控件、全部 `manifest.contributes` 宿主挂载点、`plugin.command` 上下文、`window.blockView` 与声明式语言语法的逐字段权威参考。

---

## 1. 目录结构与 `manifest.json` 完整 Schema

插件根目录放 `manifest.json` 及入口或静态资产（**仅**纯声明式语言扩展 `languages` 改放 `grammars/*.json` 与纯离线 `file_viewers` 改放 `web/*.html` 可省略 `entry`；`themes` 皮肤插件**必须**包含 `entry`；单文件工具也可用 `/* @block-plugin {...} */` 内嵌清单粘贴安装）。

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

### 1.1 `manifest.json` 逐字段约束

| 字段 | 必填（严格轨） | 类型与精确约束 |
| --- | --- | --- |
| `app` | 是 | 固定字符串 `"blockmd"` |
| `schema_version` | 是 | 固定整数 `1` |
| `id` | 是 | 字符串，匹配 `^[a-z0-9][a-z0-9-]{1,47}$`；不可使用保留 ID `block-diagnostics` |
| `version` | 是 | 同时满足 `^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$` 与标准 SemVer（`golang.org/x/mod/semver`，禁 `+build`、前导零与空预发布段） |
| `name` | 是 | `LocalizedText`（`zh` 与 `en` 均非空，禁 Emoji） |
| `author` | 是 | 非空字符串，禁 Emoji |
| `summary` | 是 | `LocalizedText`（`zh <= 80` 字符，`en <= 140` 字符，禁 Emoji）；说大白话描述解决什么问题，禁写内部实现或免责声明 |
| `category` | 推荐（语言包必填） | 商店 5 个展示分类：`"appearance"`（外观）、`"edit"`（编辑）、`"organize"`（整理）、`"ai"`（AI）、`"tools"`（工具，未填默认）；另有 `"language"`（代码高亮，仅搜索或已安装时可见）。已停用的 `"sync"` / `"publish"` 归入 `"tools"`，官方插件须显式填写现行分类 |
| `entry` | 非纯声明式必填 | `{"js": "main.js"}`（`.js`/`.mjs`，内置 `quickjs-ng` ES module + `/runtime/block-sdk.js`）或 `{"wasm": "plugin.wasm"}`（WASI Preview 1，`.wasm <= 32 MiB`），二选一。**已废弃并拒绝 `entry.command`（含 `null`）**。路径须插件内相对路径、无首尾空白、无任意 `..` 子串、无 `\`/`:`/符号链接。**仅**纯语言扩展与纯离线 `file_viewers` 可省略（`themes` 必填 `entry`） |
| `surfaces` | 否 | 仅允许 `["settings_page"]` 或 `[]`（省略等同 `[]`）；其余表面由 `contributes` 自动派生 |
| `permissions` | 否 | 去重字符串数组，共 **30 项**合法权限（见 §1.2） |
| `network_domains` | 否 | `<= 64` 项（大小写不敏感去重），约束 `host.http.request` 目标主机与重定向：精确主机（`"api.example.com"`）、显式端口（`"127.0.0.1:8080"`）或单前缀通配（`"*.example.com"`，不含裸域），禁协议前缀/路径/空白。运行时始终拦截未指定/链路本地/`0.0.0.0/8`；配置本字段后普通域名解析到私网/回环 IP 也会被拒（显式 IP 与 `localhost`/`*.localhost` 除外） |
| `exec_allowlist` | 否 | `<= 8` 项（区分大小写），限制 `host.exec.run` 从宿主 `PATH` 无 Shell 启动的裸程序名（匹配 `^[a-zA-Z0-9._-]+$`，禁 `.`/`..`/路径分隔符）。硬禁解释器与 Shell（剥 `.exe`/`.cmd`/`.bat`/`.com` 按小写比对）：`sh`、`bash`、`zsh`、`dash`、`fish`、`cmd`、`powershell`、`pwsh`、`python`、`pythonw`、`py`、`pyw`、`node`、`perl`、`ruby`、`osascript` 及 `^(pythonw?\|pyw?)[0-9]+(\.[0-9]+)*$` |
| `contributes` | 否 | 宿主 UI、文件查看器与语法扩展贡献对象（共 **21 类**，见 §4） |
| `icon` | 是 | `DuoIconSpec`：`view_box` 固定 `"0 0 24 24"`，`stroke_paths` 至少 1 条，可选 `fill_paths`、`accent_paths` 与 `accent_fill_paths`（**4 层合计 `<= 16` 条**、`<= 4096` 字节，每条 path `<= 256` 段且须以 `M`/`m` 开头；注：`UIIcon` 仅前 3 层无 `accent_fill_paths`） |
| `repo` | 否 | GitHub 仓库 `"owner/repo"`（`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`），上架商店时须与实际仓库一致 |
| `permission_reasons` | 否 | `map<Permission, LocalizedText>`，键须已声明在 `permissions` 中；每项 `zh <= 80`、`en <= 140` 字符、禁 Emoji；在权限确认卡与商店权限胶囊悬停中展示 |
| `beta` | 否 | 布尔值，默认 `false`（正式版省略；仅当交互/存储仍可能不兼容大改且未完成真机验证时使用） |

### 1.2 全部 30 项权限三层分类

1. **5 类敏感权限（共 15 项，首次安装或升级新增时弹用户确认卡）**：
   - **笔记与编辑（5 项）**：`notes:read`（列举/读取/打开笔记及性能快照）、`notes:write`（写入/按版本移入回收站）、`notes:path`（在 `plugin.command` `context.file` 接收本机绝对路径）、`editor:read`（读取编辑器选区）、`editor:write`（向编辑器插入/替换内容）
   - **系统凭据（1 项）**：`system:secrets`（系统钥匙串/凭据管理器中插件隔离凭据）
   - **剪贴板（2 项）**：`system:clipboard_read`、`system:clipboard_write`
   - **系统文件与外部操作（6 项）**：`system:trash`（经原生确认移入回收站）、`system:open`（打开链接、定位文件或经安全白名单外部打开文档）、`system:dialogs`（系统打开/保存文件与目录选择框）、`system:fs`（`host.fs.*` 授权路径读写与 `create_asset_url`）、`system:exec`（无 Shell 运行 `exec_allowlist` 程序）、`ai:complete`（调用宿主 AI 或打开 AI 面板）
   - **网络访问（1 项）**：`network`（调用 `host.http.request`，配合 `network_domains` 限域）
2. **静默事件订阅（共 3 项，按需声明、不弹确认卡）**：
   - `events:note_saved`（订阅 `note.saved` / `note.deleted`）
   - `events:system`（订阅 `system.wake` / `network.changed` / `app.focus` / `notebook.renamed` / `notebook.removed` 及 `host.scheduler.*`）
   - `events:workspace`（订阅 `note.opened` / `theme.changed` / `locale.changed`，仅投递已运行沙盒）
3. **默认放行权限（共 12 项，全系统统一免显式声明）**：
   - `storage`、`system:notify`、`system:badge`，以及全部 9 项 `ui:*`（`ui:titlebar`、`ui:settings`、`ui:commands`、`ui:panels`、`ui:status`、`ui:notify`、`ui:sidebar`、`ui:appearance`、`ui:menubar`）。
   - **统一免声明**：所有 `ui:*`（含 `stages`、`themes`、`ignored_dirs`、`block_decorators` 对应 UI 权限）在运行期与本地开发轨统一免显式声明；若旧清单已写仍兼容，删除冗余权限时请同步删掉 `permission_reasons` 中对应的键。纯语言扩展必须保持 `permissions: []`。

### 1.3 运行时、超时与体积边界

- **堆外线性内存**：`wazero` 使用 OS 堆外分配器（Unix `mmap`/`mprotect`、Windows `VirtualAlloc`），预留 4 GiB 虚地址按需提交，单实例最高 **3 GiB**（49152 页），仅守 OS 物理防死线（剩余可用物理内存 `>= 1 GiB`）；固定 `--stack-size 1024`（`qjs-wasi.wasm` C 栈 ~2 MiB，**严禁改大或改 `0`**）；QuickJS 单字符串硬顶 `2^30-1`（~1 GiB，Base64+JSON 膨胀 4×–6×）；宿主保持 `GOMEMLIMIT=256 MiB`；普通插件空闲 `50s` 回收，常驻插件堆外 `> 256 MiB` 且空闲 `60s` 静默重建还页（**持有活跃 Stage/Dialog/面板/轮询时受空闲淘汰豁免**，请及时关闭闲置 Stage）。
- **环境变量白名单**：`BLOCK_PLUGIN_ID`、`BLOCK_DATA_DIR`、`BLOCKMD_PLUGIN_ID`、`BLOCKMD_DATA_DIR`、`BLOCKMD_DOWNLOADS_DIR`（均为宿主机绝对路径，供传给 `host.fs.*`，沙盒内无法直接用本地文件 API 打开；宿主仅只读挂载 `/plugin` 与 `/runtime`，`stderr` 保留末 64 KiB）。
- **协议与资源上限**：`stdout` 单行 `128 MiB`；并发在途 `host.*` 上限 `8`（**超限直接 `rt.abort()` 强杀**；无 `id` 的 `host.action.progress` 不占槽位）；`state.json` `32 MiB`；笔记读取/写入 `16 MiB`；`host.editor.insert` `4 MiB`；`host.stage.open/emit` `16 MiB`；`web/` 取消 4 MiB 单文件与 128 文件硬限并采用 `http.ServeContent` 流式直出；`host.fs.read`/`write` 取消 64 MiB 硬限并支持分片，`host.fs.list` 支持游标分页；`manifest.json` 上限 `256 KiB`；安装归档下载 `<= 64 MiB`、单文件 `<= 32 MiB`、解包总计 `<= 256 MiB`（tar 流 `<= 320 MiB`）、条目 `<= 8192`、单路径 `<= 1024` 字节且 `< 32` 级、禁止符号链接。
- **执行超时**：首载 `15s`、编辑预览 `8s`、定时轮询 `5s`、`plugin.command` `30s`、`events:workspace` `5s`、页面 `plugin.action` `120s`（Toast 动作 `30s`）、保存/删除与系统事件 `45s`（`events:note_saved` 含 `network`/`system:fs` 时 `135s`，`events:system` 含 `network`/`system:fs`/`system:exec` 时 `15s+120s`）、宿主回写响应分块写并重置 `5s` 超时、`plugin.shutdown` `2s`（强杀后等管道回收）。

---

## 2. 本地开发轨宽松模式 vs 公开商店严格模式

为消除轻量模型与本地调试的误杀摩擦，Block 在 **本地开发轨**（粘贴安装、`apps-dev/`）启用宽松容错，而在 **公开商店与 `block-plugin-check`** 保持严格门禁：

| 校验项 | 本地开发轨（粘贴安装 / `apps-dev/`） | 公开商店 / `block-plugin-check` |
| --- | --- | --- |
| `manifest.json` 未知字段 / 重复键 / 多余 `permission_reasons` | 降级为 Warning，不拒载 | 严格 `DisallowUnknownFields` 且禁重复键，直接拒载 |
| 静态文案含 Emoji | 降级为 Warning，不拒载 | 严格禁止 Emoji，直接拒载 |
| 单字符串多语言字段 | `name`/`summary`/`contributes.*.title\|tooltip\|text\|empty_placeholder`/`languages[].name`/`permission_reasons` 允许单字符串自动补双语 `{zh: s, en: s}`（单侧缺失自动镜像） | 必须双语对象 `{"zh": "...", "en": "..."}`（`-bilingual` 要求纯英文 `en`） |
| 外部 JSON 资产（`grammars/*.json` / `themes/*.json` / `pack.json`） | **始终严格解码**（`DisallowUnknownFields`，无宽松轨） | 同左，始终严格校验 |
| 缺省元数据与 `entry` 字符串 | 缺 `app`/`schema_version`/`version`/`author`/`summary` 自动补默认；`entry: "main.js"` 自动转 `{js\|wasm}`；缺 `icon` 补内置默认双色图 | 必填全部核心字段，合法 `entry` 对象与 `"0 0 24 24"` SVG 图标 |
| Windows 反斜杠路径（`entry.js`/`web/`） | `\` 自动归一化为 `/` | 严禁出现 `\` 或 `:` |
| `ui:*` 权限声明 | 全部 `ui:*` 统一免显式声明 | 全系统统一免显式声明；删除冗余默认放行权限可消除 `[WARN]` |
| `UIPage` 宽松解码（`DecodePageLenient`） | 忽略未知字段（含 `UIIcon`）；自动补空 `title`/`card.id`/控件默认；按钮缺 `variant` 默认 `"secondary"`；`log_list` 缺 `empty_text` 允许为空；`"true"`/`"false"` 兼容 bool | 严格 `DisallowUnknownFields`，必填字段与 JSON 类型严格匹配 |
| `plugin.action` 返回 `message` | 缺 `status` 时全轨自动将 `message` 回退写入 `status` | 全轨自动回退，但规范仍建议直接写 `status` |
| `serve(async ...)` 异步回调 | 原生支持同步与 `async`（`/runtime/block-sdk.js` 驱动微任务） | 同步与 `async` 均支持 |
| WebView DevTools | `file_viewers` / `stages` 自动开启 DevTools | 禁用 DevTools |
| `README.md` / `README.en.md` | 可省略 | 根目录需 `README.md`（官方/双语同步需 `README.en.md`） |

---

## 3. `UIPage` 与 16 种 `UIItem` 控件独立卡片

### 3.1 `UIPage` 顶层字段

- 同一 `UIPage` 内所有 `card.id`、表单控件 `item.id`、按钮 `button.id`（含 `header_actions` 与 `actions`）均须唯一。**宿主全托管红线（严禁自绘）**：标题栏面包屑、Pluck Switch 启停大开关、报错横幅与「复制报错给 AI」、`⋯` 菜单（含重新加载/查看说明/应用商店/卸载）、`settings_section` 单卡同名标题自动去重、双主题与 `appZoom`（70%–130%）均由宿主自动接管；**严禁自绘启停开关、卸载按钮或 `"已就绪"`/`"已启用"` 占位词**。
- `title`（必填非空字符串，严格轨禁 Emoji）、`status`（可选短文本，闲置传 `""`）、`progress`（可选 `0`–`1` 后台静态进度）、`refresh_interval_ms`（可选 `500`–`60000` 毫秒，`0` 关闭轮询，仅正在查看 `settings_page` 时运行）、`header_actions`（可选 `UIButton[]`，**仅首个 `primary`（无则首个 `danger`）上顶栏幽灵按钮位，其余全部收进 `⋯` 菜单**）、`cards`（必填非空数组，`<= 64` 卡、全部顶层 `items` 合计 `<= 400` 项；每卡含 `id`、可选 `title`/`meta`/`badge`/`collapsible`/`default_collapsed`、非空 `items`）。
- **通用交互属性**：
  - **`autosave: "<action_id>"`**（需 `ui_capabilities` 含 `"form_autosave"`）：可用于 `input`、`secret`、`select`、`segmented`、`switch`、`checklist`、`folder`（含 `group.fields`）。文本失焦或停打 `800ms` 触发，其余即时触发，触发时 `plugin.action` 携带 `"trigger": "autosave"` 与整份 `values`。
  - **`visible_when`**：任意 `UIItem`（含 `group` 与 `group.fields`）支持 `{"control_id": "...", "equals": ...}` 或 `{"control_id": "...", "in": ["a", "b"]}`（非空 `in` 优先于 `equals`，严格区分 JSON 类型）。
  - **`layout`**：`""` | `"stacked"`（`segmented`/`folder`/`input`/`secret`）| `"full"`（仅 `segmented`，可省略 `label`）。
  - **柔和色板键**（`metrics[].tone`、`log_list` `ratio` 条、`treemap.tiles[].color`）：`"assets"`（绿）、`"config"`（蓝）、`"notes"`（靛紫）、`"history"`（紫）、`"recovery"`（青）、`"logs"`（红）、`"ai_sessions"`（琥珀）。
  - **按钮 `UIButton` 字段**：`id`、`label`、`variant`（`"primary"` | `"secondary"` | `"danger"` | `"link"`，`link` 需 `button_link`），可选 `icon`、`busy_label`、`success_label`、`error_label`、`retry_label`。
  - **行首图标 `UIIcon`**（需 `"item_icons"`，用于 `switch.icon`、`kv.rows[].icon`、`icon_strip.icons[]`）：三选一——内置名 `{"name": "refresh"}`（或简写 `"refresh"`）、内联双色 `DuoIconSpec` 对象、或胶囊 `{"chip": "统一发送", "dot": true}`（`chip <= 16` 字）；均可附加 `tooltip`。

### 3.2 16 种 `UIItem` 控件逐个卡片

#### 1. `segmented`（分段切换 · 2–3 项）
- **`values` 类型**：`string`（须命中 `options[].value`）
- **字段**：`id`（必填）、`label`（`layout != "full"` 时必填）、`value`（必填）、`options`（`>= 2` 项：`value`、`label`，需 `segmented_status` 时可选 `tone`/`tooltip`/`channel`）、可选 `layout`/`autosave`/`visible_when`
```json
{ "kind": "segmented", "id": "protocol", "label": "存储目标", "value": "webdav", "options": [{ "value": "local", "label": "本地" }, { "value": "webdav", "label": "WebDAV", "tone": "success" }] }
```

#### 2. `select`（下拉选单）
- **`values` 类型**：`string`（须命中 `options[].value`）
- **字段**：`id`、`label`、`value`、`options`（`>= 1` 项：`value`、`label`），可选 `placeholder`/`autosave`/`visible_when`
```json
{ "kind": "select", "id": "format", "label": "导出格式", "value": "pdf", "options": [{ "value": "pdf", "label": "PDF" }, { "value": "html", "label": "HTML" }] }
```

#### 3. `input`（单行文本输入）
- **`values` 类型**：`string`
- **字段**：`id`、`label`、`value`，可选 `placeholder`/`layout`（`""`|`"stacked"`）/`autosave`/`visible_when`
```json
{ "kind": "input", "id": "endpoint", "label": "服务器地址", "value": "", "placeholder": "https://dav.example.com", "autosave": "save" }
```

#### 4. `folder`（本地目录 / 文件选择器）
- **`values` 类型**：`string`（本机绝对路径或 `""`；选中后自动登记 `system:fs` 授权）
- **字段**：`id`、`label`、`value`，可选 `layout`/`accept_extensions`（如 `[".zip", ".pdf"]`，需 `file_picker`，仅为系统框过滤提示，处理前须自行校验类型）/`autosave`/`visible_when`
```json
{ "kind": "folder", "id": "source", "label": "导入目录或压缩包", "layout": "stacked", "value": "", "accept_extensions": [".zip"] }
```

#### 5. `secret`（密码 / 凭据输入框）
- **`values` 类型**：`string`（宿主自动掩码并支持显示/隐藏）
- **字段**：同 `input`
```json
{ "kind": "secret", "id": "api_key", "label": "访问令牌", "value": "", "placeholder": "sk-..." }
```

#### 6. `switch`（Pluck Switch 布尔开关）
- **`values` 类型**：`boolean`
- **字段**：`id`、`label`、`value`，可选 `icon`（`UIIcon`）/`autosave`/`visible_when`
```json
{ "kind": "switch", "id": "auto_sync", "label": "保存后自动同步", "value": true }
```

#### 7. `actions`（卡片内操作按钮行）
- **`values` 类型**：无（点击触发 `plugin.action`，携带 `action_id: button.id`）
- **字段**：`buttons`（非空 `UIButton[]`），可选 `visible_when`
```json
{ "kind": "actions", "buttons": [{ "id": "save", "label": "保存", "variant": "primary" }, { "id": "help", "label": "说明", "variant": "link" }] }
```

#### 8. `metrics`（1–4 列数据指标宫格）
- **`values` 类型**：无（只读展示）
- **字段**：`metrics`（非空数组：必填 `label`、`value`，可选柔和色板 `tone`），可选 `visible_when`
```json
{ "kind": "metrics", "metrics": [{ "label": "笔记", "value": "128", "tone": "notes" }, { "label": "附件", "value": "14.2 MB", "tone": "assets" }] }
```

#### 9. `kv`（只读状态键值行）
- **`values` 类型**：无（只读展示）
- **字段**：`rows`（非空数组：必填 `label`、`value`，可选 `tooltip`、`icon`），可选 `visible_when`
```json
{ "kind": "kv", "rows": [{ "label": "当前笔记本", "value": "工作区", "tooltip": "/Users/name/Notes/Work" }] }
```

#### 10. `preview`（实时视觉预览卡）
- **`values` 类型**：无（只读展示）
- **字段与截断上限**：必填 `preview` 对象——`variant`（`"article"` | `"cards"` | `"diff"` | `"plan"` 默认）、`palette`（`"ocean"` 默认 | `"paper"` | `"ink"` | `"warm"`，暗色模式 `paper`/`warm` 自动退化为 `Card`）、必填 `title`、可选 `badge`/`subtitle`/`body`/`before`/`after`/`cards[]`（`badge`/`title`/`body`）。**行数硬截断**：`article` 最多 **14** 非空行；`cards` 最多 3 列（`< 820px` 2 列）每卡 `body` 最多 **5** 行；`diff` 的 `before`/`after`/`body` 各最多 **6** 行；`plan` 最多 **10** 行。
```json
{ "kind": "preview", "preview": { "variant": "article", "palette": "paper", "title": "导出预览", "badge": "HTML", "body": "# 标题\n> 正文摘要" } }
```

#### 11. `log_list`（运行记录 / 占比 / 可点击列表 / 垂直时间轴）
- **`values` 类型**：无（条目带 `action_id` 时点击触发 `plugin.action`）
- **字段与媒体上限**：`empty_text`（严格轨必填非空，本地轨默认 `""`）、可选 `label`、`variant`（`"list"` 默认 | `"timeline"` 需 `log_timeline`）、`entries[]`：
  - 每项必填 `title`，可选 `sub_text`、`status`（全行均传 `"→"` 切双栏映射样式）、`time`、`tone`（状态点支持语义色与柔和色板；`ratio` 条仅柔和色板）、`ratio`（渲染钳制 `0.04`–`1.0`）、`tooltip`、`action_id`（`<= 128` 字符，需 `log_actions`）、`media_url`（`<= 16 KiB`，**仅支持 `http://`/`https://` 无 userinfo**，图片 `<= 10 MiB` 且 `<= 8M` 像素，SVG `<= 1 MiB`，总缓存 64 项 / `96M` 像素）、`copy_text`（`<= 16 KiB`，需 `system:clipboard_write`）、`file_name`（`<= 512 B`）；
  - 时间轴模式另支持 `kind`（`"event"` | `"span"`）、`badge`、`span`、`tags`（`<= 24`）、`details`（`<= 64`，点击展开）。
```json
{ "kind": "log_list", "empty_text": "暂无记录", "entries": [{ "title": "welcome.md", "sub_text": "Work", "time": "14:20", "status": "成功", "tone": "success", "action_id": "open_0" }] }
```

#### 12. `checklist`（多选勾选列表 / 添加文件夹列表 · 仅卡片顶层，禁入 `group`）
- **`values` 类型**：`string[]`（**严禁放入 `group`**；选中行仅靠左蓝框表示，不铺灰底）
- **字段**：`id`（必填）、`value`（`string[]`）、`options`（`value` 唯一、`label`、可选 `detail`/`badge`/`tooltip`）、可选 `label`/`empty_text`/`add_folder`（`bool`，需 `checklist_add_folder`，提供右上角 `+` 弹窗选目录并自动登记笔记本，每行带移除按钮）/`autosave`/`visible_when`
```json
{ "kind": "checklist", "id": "folders", "add_folder": true, "value": ["/Users/name/Work"], "empty_text": "点击 + 添加文件夹", "options": [{ "value": "/Users/name/Work", "label": "Work", "detail": "~/Work" }] }
```

#### 13. `group`（并排表单分组）
- **`values` 类型**：由 `fields` 各子控件独立写入 `values[field.id]`
- **字段**：`fields`（至少 2 项，仅允许 `input`、`secret`、`segmented`、`select`、`folder`、`switch`；子项默认 `"stacked"`，`switch` 横排），可选 `visible_when`
```json
{ "kind": "group", "fields": [{ "kind": "input", "id": "host", "label": "主机", "value": "" }, { "kind": "input", "id": "port", "label": "端口", "value": "8080" }] }
```

#### 14. `treemap`（Bento 空间分布图）
- **`values` 类型**：无（只读交互）
- **字段**：`tiles`（非空数组：唯一 `id`、`label`、无符号整数 `bytes`，可选 `detail`/`file_count`/`color`/`entries[{name,path?,bytes,count?}]`），可选 `id`（同页多图必填不同 `id`）、无符号整数 `total_bytes`、`summary`（含必填 `total_value`、可选 `total_label`/`sub_text`/`metrics`）
```json
{ "kind": "treemap", "id": "disk", "total_bytes": 15728640, "summary": { "total_label": "总计", "total_value": "15 MB" }, "tiles": [{ "id": "notes", "label": "笔记", "bytes": 10485760, "color": "notes" }] }
```

#### 15. `icon_strip`（图标条预览 · 仅卡片顶层，需 `item_icons`）
- **`values` 类型**：无
- **字段**：`icons`（`<= 32` 个 `UIIcon`），可选 `label`/`empty_text`/`visible_when`
```json
{ "kind": "icon_strip", "label": "顶栏图标", "icons": [{ "name": "message-square", "tooltip": "反馈" }, { "chip": "同步中", "dot": true }], "empty_text": "无" }
```

#### 16. `progress`（独立通道进度条 · 需 `progress_bar`）
- **`values` 类型**：无
- **字段**：`label` 与 `status` 至少提供一项，可选 `id`、`channel`（绑定同通道 `host.action.progress` 实时更新）、`progress`（`0`–`1`）、`tone`（`""`|`"accent"`|`"info"`|`"success"`|`"warning"`|`"danger"`）、`tooltip`、`visible_when`
```json
{ "kind": "progress", "id": "p_git", "channel": "git", "label": "Git 同步", "status": "已最新", "progress": 1.0, "tone": "success" }
```

---

### 3.3 逐项字典（自动生成）

<!-- ui-reference:start -->
> 由 `bun run docs:sync` 从 Go 类型生成，请勿手改。可用下面任一名字（如 `UIPage`、`segmented`）调 MCP `get_plugin_guide` 只取一条。

### 页面结构

#### `UIPage`

插件页面（settings_page / settings_section / 面板等）的根对象。

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `title` | `string` | ✓ | 非空；严格模式禁 Emoji。 |
| `status` | `string` |  | 短状态文本，闲置传 ""。 |
| `progress` | `number` |  | 0–1 后台静态进度。 |
| `refresh_interval_ms` | `number` |  | 500–60000，0 关闭；只在正在查看 settings_page 时轮询。 |
| `header_actions` | `UIButton[]` |  | 只有第一个 primary（没有就第一个 danger）显示在顶栏，其余收进 ⋯ 菜单。 |
| `cards` | `UICard[]` | ✓ | 非空，最多 64 张卡，全部顶层 items 合计最多 400 项。 |

只认上表字段，其他字段在商店严格模式下会被拒绝。

### 控件（按 `kind` 区分的 `UIItem`）

#### `segmented`

分段切换，2–3 个选项。

提交值类型：`string`

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `kind` | `"segmented"` | ✓ |  |
| `id` | `string` | ✓ |  |
| `label` | `string` |  | layout 不是 "full" 时必填。 |
| `value` | `string` | ✓ | 必须等于某个 options[].value。 |
| `options` | `UIOption[]` | ✓ | 2–3 项。 |

此控件只认上表字段。

```json
{
  "kind": "segmented",
  "id": "protocol",
  "label": "存储目标",
  "value": "webdav",
  "options": [
    {
      "value": "local",
      "label": "本地"
    },
    {
      "value": "webdav",
      "label": "WebDAV"
    }
  ]
}
```
<!-- ui-reference:end -->


## 4. 全部宿主挂载点（`manifest.contributes`）、表面与 `context`

### 4.1 多表面隔离与通用上限

- 表面标识：`"settings_page"`（来自 `manifest.surfaces`）、`"settings_section:<id>"`、`"panel:<id>"`、`"sidebar_section:<id>"`、`"dialog:<id>"`。宿主按 `(plugin_id, notebook_root, surface)` 独立隔离加载态、表单值、忙碌态与定时刷新。
- 所有贡献项 `id` 须匹配 `^[a-z][a-z0-9_-]{0,31}$` 且同类唯一。
- 数量上限：`titlebar_buttons` 3、`settings_sections` 8、`commands` 64、`page_menu` 16、`editor_menu` 16、`sidebar_menu` 16、`tab_menu` 16、`panels` 8、`sidebar_sections` 4、`file_badges` 4、`file_icons` 1、`ignored_dirs` 32、`backdrops` 8、`block_decorators` 8、`themes` 8、`stages` 8、`file_viewers` 16、`status_items` 4、`dialogs` 16、`menubar_items` 2、`languages` 16。

### 4.2 全部 21 类 `contributes` 字段速查

> 每一类都有一个可直接安装的最小插件：见 [模板 06 · 挂载点菜谱](../templates/06-contributes-recipes.md)，或用 MCP `get_plugin_guide("<键名>")` 只取那一类。

| 贡献字段 | 关键字段与行为 |
| --- | --- |
| `titlebar_buttons` | `id`、`icon`、`tooltip`、`command` 与 `panel` **二选一**；可选 `default_pinned`（默认 `true`）、`menu`（`<= 8` 项右键菜单，**仅固定在顶栏时右键弹出，溢出进 `⋯` 时直接触发命令/面板**）。`host.titlebar.set_button` `badge <= 3` 字符（`"."`/`"•"`/`"dot"` 显 6px 圆点） |
| `settings_sections` | `id`、`title`、`tab`（`"ai"`\|`"appearance"`\|`"folders"`\|`"shortcuts"`）、可选 `icon`；派发表面 `settings_section:<id>`（常规设置优先放 `settings_page`） |
| `commands` | `id`、`title`、可选 `icon`、`shortcut`（如 `"cmd-alt-p"`，宿主保留键优先）、`hidden`（`true` 时不可配 `shortcut`，不入命令面板/快捷键设置）。非隐藏命令自动托管到「设置 → 快捷键」与插件页底部 |
| `page_menu` | 页面右上角 `…` 菜单（全页面可见）：`id`、`title`、`command`、可选 `icon`（与可见顶栏按钮同命令时自动去重） |
| `editor_menu` | **仅 Markdown 块编辑器**右键菜单（源码视图与代码文件不挂载）：`id`、`title`、`command`、可选 `icon` |
| `sidebar_menu` | 左侧文件树右键菜单（**仅当前激活笔记本内路径**）：`id`、`title`、`command`、可选 `icon`、`targets`（`["note"]` 默认，或 `["note", "folder"]`） |
| `tab_menu` | 顶部标签页右键菜单（支持笔记本外文件页）：`id`、`title`、`command`、可选 `icon` |
| `panels` | 右侧边栏面板：`id`、`title`、`icon`；表面 `panel:<id>`，经 `host.ui.open_panel`/`toggle_panel` 控开关 |
| `sidebar_sections` | 左侧栏文件树下方折叠卡片：`id`、`title`、`icon`、可选 `collapsible`/`default_collapsed`；表面 `sidebar_section:<id>` |
| `file_badges` | 文件树行尾角标（单行最多显示 2 个，每作用域上限 `512` 条，`text <= 4`、`tooltip <= 120` 禁 Emoji）：`id`、`icon`、可选 `tooltip`；经 `host.sidebar.set_badges` 推送 |
| `file_icons` | 自定义图标包（最多 1 个，每作用域上限 `2048` 条、`recent <= 6`）：`id`、`pack`（相对 `.json <= 512 KiB`，严格解码含 `schema_version: 1`、`categories` 1–16、`icons` 1–256 用 `ref` 或 `spec`、`keywords <= 24`）、可选 `title`、`picker`/`sync_tabs`（默认 `false`）、`context_menu`（默认 `true`） |
| `ignored_dirs` | 目录名字符串数组（`<= 32` 项，1–128 字节，非 `.`/`..` 且无 `/`/`\`/NUL，精确匹配），从文件树/扫描/搜索中排除 |
| `backdrops` | 编辑区或全屏背景（全局单活，最多 640 图元；**只声明不会显示，须调 `host.ui.set_backdrop` 启用**）：`id`、`title`、`icon`，可选 `pattern`（`scatter`\|`grid`\|`watermark`\|`corners`\|`paper_dots`\|`paper_grid`；**任何图案的 `icon` 都必须含 `stroke_paths`**）、`density`、`contrast`、`scope`（`editor`\|`window`，兼容 `fullscreen`）、`opacity`（`0.01`–`0.35`，渲染钳制 `0.03`–`0.25` 默认 `0.09`）、`tint`、`dark_glow` |
| `status_items` | 底部状态栏（`text <= 40` 禁 Emoji、`tooltip <= 200`，空 `text` 隐藏，**不支持自绘复杂图标组合**）：`id`、可选 `text`（`LocalizedText`）、`command`、`icon`；经 `host.status.set` 动态更新 |
| `dialogs` | 模态弹窗：`id`、`title`、可选 `width`（`320`–`720`，默认 `460`）、`icon`；表面 `dialog:<id>`，经 `host.ui.open_dialog` 打开并返回 `dialog_token` |
| `menubar_items` | 系统菜单栏图标（**仅绘制 `stroke_paths`/`accent_paths`，只写 `fill_paths` 会隐形！**）：`id`、`icon`、`tooltip` 及 `command`/`menu`（互斥，`menu <= 16`，支持 `separator: true` 与 `input: "clipboard"` 需 `system:clipboard_read`；动态 `host.menubar.set <= 20` 项、`title <= 16`、`payload <= 4096B` 仅内存态）/`drop`（`command`、`accept`、`extensions <= 32`，**拖放仅 macOS 支持**）至少其一。命令触发显 `…`，结束短显 `status` **4 秒**（后台发系统通知，macOS 裸二进制无法发系统通知） |
| `block_decorators` | 隐藏 HTML 注释签名块装饰：`id`、`signature_prefix`（`^[a-zA-Z0-9][a-zA-Z0-9._:/-]{0,63}$`）、`default_callout`（`note`\|`tip`\|`important`\|`warning`\|`caution`）、可选 `block_kind`（`quote`\|`paragraph`\|`callout`）、`legacy_tag_prefix`、`callout_by_kind`、`empty_placeholder` |
| `themes` | 外部 JSON 主题皮肤（**必须搭配 `entry`**，全局单活互斥）：`id`、`title`、`file`（相对 `.json <= 512 KiB`，严格解码禁未知字段，规范见 §4.5）；经 `host.ui.set_theme_skin` 切换 |
| `stages` | 离线 WebView 舞台（全局单活，不随 `appZoom` 缩放，`Esc` 可关闭）：`id`、`title`、`entry`（`web/` 内 HTML）、`full_window`（`true` 时 `:root` 注入 `--stage-titlebar-height`/`--stage-inset-left`/`--stage-inset-right`，顶栏写 `--app-region: drag`、按钮 `no-drag`） |
| `file_viewers` | 按标签页隔离的离线文件查看器/编辑器（LRU 最多 6 页，独立缩放 `0.25..4.0`；只读零 `main.js` 零权限；启用后扩展名自动显于文件树即使开启隐藏非 MD 文件）：`id`、`title`、`extensions`（1–32 项）、`entry`（`web/` 内路径）、可选 `icon`、`editable`（`true` 需 `notes:write`/`system:fs` 解锁 `markDirty`/`save`）、`os_assoc`（默认 `true`）、`priority`（`-1000`..`1000`，默认 `85` 高于通用源码 `80`、低于内置 MD/PDF/媒体 `100`） |
| `languages` | 零进程零权限语法高亮（`category: "language"`、`permissions: []`），单行正则超时 `15ms`，详见 §6 |

### 4.3 `plugin.command` 的 `context` 全量字段表

| 字段 | 出现条件 | 说明 |
| --- | --- | --- |
| `source` | 始终存在 | `"palette"` \| `"shortcut"` \| `"titlebar"` \| `"page_menu"` \| `"editor_menu"` \| `"sidebar_menu"` \| `"tab_menu"` \| `"status"` \| `"menubar"` \| `"menubar_drop"` |
| `note` | 活动笔记或右键笔记本内文件时 | 相对当前笔记本的 `/` 路径（笔记本外文件或文件夹时为空） |
| `folder` | `sidebar_menu` 右键文件夹时 | 文件夹相对路径（此时 `note` 为空） |
| `file` | 需声明 `"notes:path"` | 目标本机绝对路径（含非 Markdown 文件与笔记本外文件；无打开标签时为空） |
| `selection` | 需声明 `"editor:read"` | 编辑器当前选中文本 |
| `menubar_item` | 菜单栏来源 | 触发的 `menubar_items[].id` |
| `payload` | 动态菜单栏项触发时 | `host.menubar.set` 写入的载荷字符串（`<= 4096` 字节） |
| `kind` | 菜单栏拖放或 `input: "clipboard"` | `"files"` \| `"image"` \| `"text"`（一次只下发一种，按文件 > 图片 > 文本优先） |
| `files` | `kind` 为 `"files"` 或 `"image"` | 本机绝对路径数组（`<= 50` 项；剪贴板图片存为临时 PNG，24 小时后自动清理） |
| `text` | `kind` 为 `"text"` | 文本内容（`<= 64 KiB`） |

`plugin.command` 返回 `result`（均可选）：`ok`、`tone`、`status`（非空时弹右上角 Toast，菜单栏后台态改发系统通知并在图标旁短显 4s）、`body`、`action`、`show_plugin_icon`、`copy_text`（需 `system:clipboard_write`，后台态也能安全写剪贴板）。

### 4.4 统一菜单、缩放托管边界与保留快捷键黑名单

- **全托管菜单与缩放边界**：
  - 原生 UI 与 5 类应用内菜单（`editor_menu`、`page_menu`、`sidebar_menu`、`tab_menu`、`titlebar_buttons[].menu`）均由宿主统一渲染，**自动随全局窗口缩放 `appZoom`（`70%–130%`）等比缩放**。
  - 当用户在编辑器内调整正文缩放（`70%–130%`）时，**`editor_menu` 会随正文自动同步缩放**，插件无需任何适配。
  - **3 个不随 `appZoom` 缩放的例外**：① `stages` WebView（独立于 `appZoom`，`full_window: true` 时注入 DIP 尺寸 CSS 变量）；② `file_viewers` WebView（按标签页保存独立缩放 `0.25..4.0` + 双指捏合）；③ `menubar_items`（OS 原生系统菜单）。
  - **应用内菜单硬性限制**：不支持多级子菜单、分组分隔线（仅 `menubar_items` 支持 `separator: true`）、禁用态或自定义材质/字号/颜色样式；`page_menu`/`editor_menu`/`sidebar_menu`/`tab_menu` 均**不显示快捷键提示**（仅固定在顶栏的 `titlebar_buttons[].menu` 右键显示快捷键）。
- **宿主保留快捷键黑名单**（命中以下组合键时插件 `commands[].shortcut` 运行期直接被忽略）：
  - 固定应用键：`cmd-,`/`o`/`q`/`s`/`w`、`cmd-shift-p`/`t`、macOS `cmd-alt-f`、非 mac `cmd-h`/`ctrl-f4`；
  - 编辑器与窗口保留键：`f2`、非 mac `f1`/`f3`/`f11`/`shift-f3`、`cmd-a/b/c/d/e/f/g/i/u/v/x/y/z/1..9/=/−/0/\ /[/]`、`cmd-shift-s/v/x/z/=/−/[/]/g`、`cmd-shift-alt-v`、`cmd-alt-c/left/right`、`ctrl-tab`、`ctrl-shift-tab`、`ctrl-pageup/pagedown`。
  - 任意文本输入框聚焦时，无 `Cmd`/`Ctrl`/`Alt` 的裸键、光标/删除键及常用文本编辑键优先归输入框；导图/大纲键盘导航激活时优先截取方向键。

### 4.5 主题皮肤完整规范（`themes/*.json`）

- **全局单活与严格校验**：全应用同一时刻最多激活 1 套皮肤（启用新皮肤自动关闭旧皮肤）；文件 `<= 512 KiB` 且始终严格解码禁未知字段。
- **字段清单**：`id`（必填 `^[a-z][a-z0-9_-]{0,63}$`）、`shell_style`（`""` 默认玻璃 / `"glass"` / `"solid"`；为空时 `light`/`dark`/`surfaces` 至少填一）、`chrome_dark`（bool：浅色下强行用 `OceanDark` 外壳）、`fonts`（`{ "serif": "...", "display": "..." }`，各 `<= 512` 字符无换行/NUL）、`light`/`dark`/`surfaces`（`#rrggbb` 或 `#rrggbbaa`；**暗色模式下若 `surfaces.paper` 感知亮度 `> 0.5` 将自动跳过改用 `dark` 色板**）、`quick_note`（`{ border_accent, header_tint, badge_text: {zh, en}, flash_accent }`）、`ai_indicator`（`{ style, accent, label: {zh, en} }`）。
- **全部 100 个合法 PascalCase 配色 Token 键名**（**严格区分大小写，严禁写小写如 `paper`/`muted`**，否则运行期静默忽略）：
  - **基础与表面（9）**：`Shell`、`Sidebar`、`SettingsBG`、`Paper`、`Card`、`Menu`、`Text`、`TextSecondary`、`Placeholder`
  - **强调与交互（12）**：`Accent`、`AccentHover`、`AccentPressed`、`AccentText`、`Hover`、`Selected`、`SelectedBorder`、`Hairline`、`SidebarBorder`、`BtnBorder`、`ScrollThumb`、`ScrollThumbHover`
  - **图标层（6）**：`IconFill`、`IconShade`、`IconDetail`、`IconLitFill`、`IconLitShade`、`IconLitDetail`
  - **开关（7）**：`SwitchTrackOff`、`SwitchTrackHover`、`SwitchTrackPressed`、`SwitchKnob`、`SwitchKnobOff`、`SwitchKnobBorder`、`SwitchKnobShadow`
  - **菜单与气泡（18）**：`MenuBorder`、`MenuIcon`、`MenuMuted`、`MenuHover`、`MenuSeparator`、`MenuDangerFG`、`MenuDangerHoverBG`、`MenuDangerHoverFG`、`TooltipBG`、`TooltipBorder`、`TooltipDivider`、`TooltipMuted`、`TooltipAccent`、`TooltipDanger`、`TooltipDangerBorder`、`TooltipPillBG`、`TooltipPillBorder`、`TooltipPillFG`
  - **状态与 Diff（10）**：`Danger`、`DangerSurface`、`Warning`、`WarningSurface`、`Success`、`SuccessSurface`、`DiffAddBG`、`DiffAddFG`、`DiffDelBG`、`DiffDelFG`
  - **编辑器正文与语法（38）**：`CodeBG`、`QuoteBar`、`SelectionBG`、`SelectionFG`、`Link`、`InlineCodeFG`、`InlineCodeBG`、`InlineCodeHoverBG`、`InlineCodeEditBG`、`CodeBlockBG`、`HintBand`、`ListGuide`、`ListBullet`、`TodoBG`、`TodoRing`、`TodoRingHover`、`AnnotationBG`、`AnnotationActive`、`AnnotationDone`、`AnnotSendFG`、`AnnotSendDot`、`FindMatch`、`FindActive`、`FindRing`、`SearchHighlight`、`OutlineBarLit`、`OutlineBarDim`、`CodeLine`、`GutterText`、`SyntaxKeyword`、`SyntaxString`、`SyntaxComment`、`SyntaxNumber`、`SyntaxFunction`、`SyntaxType`、`SyntaxKey`、`SyntaxTag`、`SyntaxLiteral`

---

## 5. `window.blockView` 完整方法表与离线 WebView 安全模型

`file_viewers`（按标签页隔离，LRU 缓存最多 6 个活跃页，**同样支持 `/__asset/<token>/<name>`**）与 `stages` 均运行在同源离线协议上（macOS `block-plugin://<id>/`，Windows `http://<id>.block-plugin.localhost/`）：

- **现代离线安全策略**：
  - 已移除误杀 SVG 命名空间与库注释的源码 `https?://` 正则扫描；
  - WebView `ContentRules` + 导航锁（`OnWillNavigate` / 禁弹窗）+ 严格离线 CSP：死锁 **`connect-src 'self' data: blob:`**（彻底封死 Windows WebView2 WebSocket 外泄），放开 `script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval'; worker-src 'self' blob:; frame-src 'self' blob:; object-src 'self' blob:; media-src 'self' data: blob:`；
  - 同源流响应（`/__block_file__`、`/web/*`、`/__asset/<token>/<name>`）采用 `http.ServeContent` 原生支持 HTTP `Range`，严禁加 `Content-Disposition: attachment`；
  - 自动采集前端 `window.onerror`、`unhandledrejection` 与 `console.error`（每页最多 30 条）上报宿主供「复制报错给 AI」使用；`apps-dev` 插件自动开启 DevTools。
  - `stages` 在 `full_window: true` 时自动往 `:root` 注入 `--stage-titlebar-height`、`--stage-inset-left`、`--stage-inset-right` 三个 CSS 变量（顶栏拖动手柄写 `--app-region: drag`、按钮 `no-drag`）；`Esc` 在无弹窗时直接关闭 Stage。注意 `stages` 不会自动注入 `palette` 或 `dataset.theme`，需自行通过 `getInitState()` 与 `onEvent("theme.changed")` 适配主题。

### 5.1 `window.blockView` 方法全表

| 方法 | 适用表面 | 参数与返回值 | 说明 |
| --- | --- | --- | --- |
| `getFileInfo()` | `file_viewers` | `() => Promise<{ plugin_id, viewer_id, path, name, ext, size, editable, readonly, theme, dark, locale, palette }>` | 笔记本内 `path` 为相对路径，笔记本外仅返回文件名；`palette` 含 `{ theme, dark, bg, fg, cardBg, border }` |
| `getFileUrl()` | `file_viewers` | `() => Promise<string>` | **异步 Promise（必 `await`）**，返回同源 Range 流 URL（`"/__block_file__?v=<rev>"`），大文件/PDF/媒体首选 |
| `readText()` | `file_viewers` | `() => Promise<string>` | 读取当前绑定文件的 UTF-8 文本（已取消 16 MiB 截断，大文件仍建议用 `getFileUrl()` 流式读） |
| `readBase64()` | `file_viewers` | `() => Promise<string>` | 读取当前绑定文件的 Base64 编码（已取消 32 MiB 截断，大二进制仍应走 `getFileUrl()`） |
| `markDirty(bool)` | `file_viewers` | `(dirty: boolean) => Promise<{ ok, dirty }>` | 标记标签页未保存状态（需 `editable: true` + `notes:write` 或 `system:fs`） |
| `save(content)` | `file_viewers` | `(content: string \| { base64: string }) => Promise<{ ok, size }>` | 校验路径与非符号链接后原子写回绑定文件（需 `editable: true` + 写权限） |
| `openWithDefaultApp()` | `file_viewers` | `() => Promise<{ ok: true }>` | 窗口聚焦态下用系统默认软件打开当前绑定文件（硬禁可执行与脚本文件；Stage 中请通过 `invoke` 调用 `host.system.open_file`） |
| `revealInFolder()` | `file_viewers` | `() => Promise<{ ok: true }>` | 窗口聚焦态下在 Finder / 资源管理器中高亮定位当前绑定文件（Stage 中请通过 `invoke` 调用 `host.system.reveal`） |
| `reportError(detail)` | `file_viewers` / `stages` | `(detail: string) => Promise<void>` | 主动上报前端错误到宿主（返回 `Promise<void>`，单页自动捕获最多 30 条） |
| `onThemeChange(fn)` | `file_viewers` | `(fn: (palette) => void) => unsub` | 监听亮/暗主题切换；同时支持定义全局回调 `window.__blockSetTheme = (mode, palette) => ...` 与 `document.documentElement.dataset.theme` |
| `getInitState()` | `stages` | `() => Promise<{ plugin_id, stage_id, route, locale, dark, ...stateFields }>` | **将 `host.stage.open` 传入的 `state` 对象直接铺平到顶层**（非对象时放 `value`），并附加 `plugin_id`/`stage_id`/`route`/`locale`/`dark`（**无 `state` 包装层，无 `theme` 字段**） |
| `invoke(action, payload)` | `stages` | `(action: string, payload?: any) => Promise<any>` | 调用后端 `main.js` 的 `plugin.stage_action` 并返回结果 |
| `onEvent(fn)` | `stages` | `(fn: (ev) => void) => unsub` | 监听 `"stage.state"`、`"theme.changed"`、`"locale.changed"` 及 `host.stage.emit` 推送事件 |
| `close()` | `stages` | `() => Promise<void>` | 请求宿主关闭当前舞台 WebView |

---

## 6. 声明式语言语法（`grammars/*.json`）

- **`contributes.languages` 单条字段**（最多 16 条）：`id`（必填 `^[a-z][a-z0-9_-]{0,31}$`）、`name`（必填 `LocalizedText`）、`extensions`（与 `filenames` 至少其一，`<= 16` 项匹配 `^\.[a-z0-9][a-z0-9._-]{0,23}$`，最长后缀优先）、`filenames`（`<= 16` 项基本名 `<= 64` 字节）、`aliases`（`<= 16` 项，代码块围栏标识）、`display_tags`（`<= 8` 项，`<= 24` 字节，禁 Emoji）、`grammar`（必填插件内相对 `.json <= 256 KiB`）。
- **`grammars/*.json` 顶层字段**（严格解码禁未知字段；**Go RE2 引擎无正负前瞻/后顾，且单行分词超时硬限 `15ms` 超时降级纯文本**）：必填 `schema_version: 1` 与 `states`（1–63 个状态 `^[a-zA-Z_][a-zA-Z0-9_-]{0,31}$`，每状态 `<= 128` 规则，总计 `<= 512` 规则，栈深上限 9）；可选 `line_comment`、`block_comment: [open, close]`、`word_chars`、`tab_size`（0–16）、`hard_tabs`、`brackets`、`auto_close`、`initial_state`（默认 `"root"`）、`sample`。
- **`GrammarRule` 字段**：必填 `match`（RE2，自动 `\A(?:...)` 锚定到当前 `line[pos:]`）；可选 `line_start`（仅第 0 列匹配）、`token`（下表 25 合法值之一）、`captures`（`"1"`–`"16"` 映射 token）、`next` / `push` / `pop`（三者至多其一；与 `token`/`captures` 五者至少其一；零宽匹配须伴状态转移且连续上限 8 次）。空行直接返回且行尾不触发零宽 `$` 退栈，单行结构勿压栈，标识符规则请置于关键字规则之后。
- **全部 25 个合法 `token` 名称**：`text`、`keyword`、`type`、`function`、`variable`、`property`、`constant`、`number`、`string`、`escape`、`regexp`、`comment`、`operator`、`punctuation`、`tag`、`attribute`、`meta`、`heading`、`emphasis`、`strong`、`link`、`code`、`inserted`、`deleted`、`invalid`。
- **内置常用语言**（无需重复造轮子，重名时插件优先）：C/C++/C#、Java/Kotlin/Scala/Groovy/Gradle、Swift/Dart、Go（含 `go.mod`/`go.sum`）、Rust、Python、Ruby、PHP、Lua、R、Elixir/HEEx、JS/TS/HTML/Vue/Svelte/Astro/Handlebars/EJS/Go-Helm 模板、CSS/SCSS/Less、JSON/JSONC/JSONL、YAML/TOML/INI/Dotenv、Surge/Nginx/Apache/HAProxy/Caddyfile/SSH/Crontab/Procfile/Ignore/Hosts/HTTP、XML/Plist、SQL/Prisma/GraphQL/Protobuf/Thrift、Shell/PowerShell/Batch、Dockerfile/Makefile/CMake/Justfile/HCL/Nix/Zig、ERB/Jinja/Diff/Markdown。
