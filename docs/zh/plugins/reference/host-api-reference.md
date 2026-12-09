<!-- ai-guide:skip-start -->
# 参考 01 · 双向 JSON-RPC 2.0 协议与全量 `host.*` API 字典

> [← L0 总控地图](../00-architecture-and-router.md) · [清单、UI 与扩展点 Schema →](manifest-and-ui-schema.md) · [安装、调试与上架](install-debug-and-store.md)

---
<!-- ai-guide:skip-end -->

所有插件与宿主之间的通信均为按行分隔（末尾 `\n`）的 UTF-8 JSON-RPC 2.0。`entry.js` 由内置 `wazero` + `quickjs-ng` 沙盒以 ES module 加载，自动注入 `/runtime/block-sdk.js`（同时挂到 `globalThis`：`BlockSDK`、`serve`、`callHost`、`notifyHost`、`send`、`log`、`HostRPCError`）。**`serve` 原生支持同步与 `async` 处理函数**（`async` 抛错会自动转为 JSON-RPC error）。

---

## 1. 全量 `host.*` 宿主方法总表（Go AST 自动同步校验）

下方总表由 `bun run docs:sync` 调用 `scripts/extract_host_methods` 解析 `internal/plugins/` Go 源码 AST 自动统计并生成，确保与宿主真实分发代码零漂移：

<!-- host-methods-table:start -->
> 由 Go AST（`internal/plugins/`）自动提取并同步：当前宿主实际分发 **82** 个 `host.*` 方法。

| 方法 | 所需权限或清单条件 | 一句话用途 | 详细说明 |
| --- | --- | --- | --- |
| `host.storage.get` | `storage`（默认放行，免声明） | 读取插件私有持久化键值或全量配置 | [详情](#私有存储) |
| `host.storage.set` | `storage`（默认放行，免声明） | 写入或覆盖单个插件私有持久化键（上限 32 MiB） | [详情](#私有存储) |
| `host.storage.set_many` | `storage`（默认放行，免声明） | 一次原子写入 1–64 个插件私有持久化键 | [详情](#私有存储) |
| `host.notes.active` | `notes:read` | 获取当前活动标签的笔记本相对路径 | [详情](#笔记笔记本与工作区) |
| `host.notebooks.list` | `notes:read` | 列举已知笔记本 ID、路径、根身份与当前激活态 | [详情](#笔记笔记本与工作区) |
| `host.notebooks.data_dir` | `notes:read` | 获取或创建指定笔记本在插件 `data_dir` 下的专属目录 | [详情](#笔记笔记本与工作区) |
| `host.notes.list` | `notes:read` | 列举已注册笔记本内的可见 Markdown 笔记 | [详情](#笔记笔记本与工作区) |
| `host.notes.read` | `notes:read` | 读取 Markdown 笔记正文与 SHA-256 `revision` | [详情](#笔记笔记本与工作区) |
| `host.notes.write` | `notes:write` | 写入或更新笔记（支持 `expected_revision` 与 `expected_root_identity`） | [详情](#笔记笔记本与工作区) |
| `host.notes.trash` | `notes:write` | 按必填 `expected_revision` 无弹窗将笔记本文件移入回收站 | [详情](#笔记笔记本与工作区) |
| `host.notes.open` | `notes:read`（无 UI 环境报 `-32005`） | 在桌面编辑器中切换打开指定 Markdown 笔记 | [详情](#笔记笔记本与工作区) |
| `host.workspace.open_file` | `notes:read` 或 `system:fs`（按路径归属） | 在 Block 原生预览器、编辑器或已注册文件查看器中打开授权文件 | [详情](#笔记笔记本与工作区) |
| `host.editor.selection` | `editor:read` | 读取当前编辑器选中文本、笔记路径与聚焦状态 | [详情](#编辑器选区与插入) |
| `host.editor.insert` | `editor:write` | 按 Markdown 解析为原生块并在光标/选区替换或插入正文 | [详情](#编辑器选区与插入) |
| `host.fs.list_grants` | `system:fs`（笔记本列表另需 `notes:read`/`notes:write`） | 列举已授权路径、`data_dir`、`downloads_dir` 与可访问笔记本 | [详情](#受控文件系统与零拷贝资源流) |
| `host.fs.stat` | `system:fs` | 查询授权路径元数据、`root_identity` 与 iCloud 占位状态 | [详情](#受控文件系统与零拷贝资源流) |
| `host.fs.list` | `system:fs` | 列出授权目录内文件与子目录（支持递归与 `cursor`/`limit` 分页） | [详情](#受控文件系统与零拷贝资源流) |
| `host.fs.read` | `system:fs` | 以 UTF-8 或 Base64 读取授权文件（支持可选 `offset`/`length` 分片） | [详情](#受控文件系统与零拷贝资源流) |
| `host.fs.write` | `system:fs` | 向授权路径写入文本或二进制（支持原子写、`offset` 分片与 `append` 追加） | [详情](#受控文件系统与零拷贝资源流) |
| `host.fs.create_asset_url` | `system:fs` | 为舞台 WebView 签发同源零拷贝 Range 流路径（`/__asset/<token>/<name>`） | [详情](#受控文件系统与零拷贝资源流) |
| `host.fs.save_download` | `system:fs`（传 `reveal: true` 另需 `system:open`） | 直接保存到下载目录，重名自动加 ` 2`/` 3` 后缀并可选高亮定位 | [详情](#受控文件系统与零拷贝资源流) |
| `host.fs.mkdir` | `system:fs` | 在授权目录下创建目录 | [详情](#受控文件系统与零拷贝资源流) |
| `host.fs.delete` | `system:fs` | 删除授权路径下的文件或目录 | [详情](#受控文件系统与零拷贝资源流) |
| `host.fs.delete_data` | `system:fs` | 在不跟随符号链接/junction 的前提下安全删除插件 `data_dir` 内文件或目录 | [详情](#受控文件系统与零拷贝资源流) |
| `host.fs.rename` | `system:fs` | 在授权范围内重命名或移动文件/目录 | [详情](#受控文件系统与零拷贝资源流) |
| `host.fs.copy` | `system:fs` | 宿主机流式原子复制普通文件（不经过 Wasm 内存） | [详情](#受控文件系统与零拷贝资源流) |
| `host.fs.atomic_swap` | `system:fs` | 同目录下两个授权文件原子交换内容 | [详情](#受控文件系统与零拷贝资源流) |
| `host.crypto.hash` | 无需权限（传 `file_path` 需 `system:fs`） | 计算文本、Base64 或授权文件的 SHA/MD5 哈希 | [详情](#加密网络与命令行) |
| `host.crypto.hmac` | 无需权限 | 计算 SHA-1 / SHA-256 / SHA-512 HMAC 签名 | [详情](#加密网络与命令行) |
| `host.http.request` | `network`（受 `network_domains` 约束；文件流转另需 `system:fs`） | 由宿主代发 HTTP(S) 请求并支持直接流式落盘 | [详情](#加密网络与命令行) |
| `host.exec.run` | `system:exec` + 程序须在 `manifest.exec_allowlist` | 无 Shell 运行白名单命令行程序并获取输出（Windows 接入 Job Object 防孤儿进程） | [详情](#加密网络与命令行) |
| `host.scheduler.register` | `events:system` | 注册或更新周期/唤醒/联网/聚焦后台任务（最多 32 个） | [详情](#后台调度与-ai) |
| `host.scheduler.unregister` | `events:system` | 注销指定后台定时任务 | [详情](#后台调度与-ai) |
| `host.scheduler.list` | `events:system` | 列出当前插件已注册的全部后台定时任务 | [详情](#后台调度与-ai) |
| `host.ai.status` | `ai:complete` | 查询宿主 AI 是否启用、就绪及流式状态 | [详情](#后台调度与-ai) |
| `host.ai.complete` | `ai:complete` | 调用宿主已配置 AI 模型执行单轮文本生成 | [详情](#后台调度与-ai) |
| `host.ai.open_with_prompt` | `ai:complete` | 带提示词打开宿主 AI 面板（AI 就绪且空闲时自动发送） | [详情](#后台调度与-ai) |
| `host.system.capabilities` | 无需权限（检查 `system_integration`） | 查询当前平台 19 项系统集成能力布尔表 | [详情](#系统集成剪贴板与凭据) |
| `host.system.notify` | `system:notify`（默认放行，免声明；笔记跳转需 `notes:read`） | 发送操作系统原生通知中心横幅 | [详情](#系统集成剪贴板与凭据) |
| `host.system.open_url` | `system:open` + 用户交互动作且窗口聚焦 | 在系统默认浏览器打开 HTTP(S) 链接 | [详情](#系统集成剪贴板与凭据) |
| `host.system.open_file` | `system:open` + `system:fs` + 用户交互动作且窗口聚焦 | 用系统默认外部软件打开已授权的安全文档/媒体（硬禁可执行脚本与 `data_dir` 内脚本防 RCE） | [详情](#系统集成剪贴板与凭据) |
| `host.system.reveal` | `system:open`（笔记本内需 `notes:read`，下载目录外需 `system:fs`）+ 窗口聚焦 | 在系统文件管理器中高亮定位笔记本、下载或已授权文件 | [详情](#系统集成剪贴板与凭据) |
| `host.system.open_dialog` | `system:dialogs` + 用户交互动作且窗口聚焦 | 弹出系统原生文件或文件夹选择框（自动授予只读 `system:fs`） | [详情](#系统集成剪贴板与凭据) |
| `host.system.save_dialog` | `system:dialogs` + 用户交互动作且窗口聚焦 | 弹出系统原生保存位置或目录选择框（支持 `directory: true`） | [详情](#系统集成剪贴板与凭据) |
| `host.system.trash` | `system:trash` + `notes:write` + 用户交互动作且窗口聚焦 | 经原生确认框后将笔记本内普通文件移入回收站 | [详情](#系统集成剪贴板与凭据) |
| `host.system.badge` | `system:badge`（默认放行，免声明） | 设置或清除应用图标数字角标（0–999） | [详情](#系统集成剪贴板与凭据) |
| `host.clipboard.read` | `system:clipboard_read` + 用户交互动作且窗口聚焦 | 读取系统剪贴板 UTF-8 文本（上限 64 KiB） | [详情](#系统集成剪贴板与凭据) |
| `host.clipboard.write` | `system:clipboard_write` + 用户交互动作且窗口聚焦 | 写入系统剪贴板 UTF-8 文本（上限 64 KiB） | [详情](#系统集成剪贴板与凭据) |
| `host.secrets.get` | `system:secrets` | 从系统凭据库读取插件隔离凭据 | [详情](#系统集成剪贴板与凭据) |
| `host.secrets.set` | `system:secrets` | 向系统凭据库写入或更新插件隔离凭据（1–1536 字节） | [详情](#系统集成剪贴板与凭据) |
| `host.secrets.delete` | `system:secrets` | 从系统凭据库删除指定凭据 | [详情](#系统集成剪贴板与凭据) |
| `host.action.progress` | 无需权限（检查 `action_progress`；分通道需 `progress_bar`） | 上报 `plugin.action` 实时进度与分通道状态（推荐无 `id` 通知） | [详情](#宿主界面舞台与诊断) |
| `host.perf.snapshot` | `notes:read`（检查 `host_perf`） | 获取宿主 CPU、RSS 与 7 类磁盘占用快照 | [详情](#宿主界面舞台与诊断) |
| `host.store.changelog` | 无需权限（检查 `store_changelog`） | 查询应用商店插件结构化双语更新日志 | [详情](#宿主界面舞台与诊断) |
| `host.log` | 无需权限 | 追加结构化诊断日志到宿主 `logs/block.log` | [详情](#宿主界面舞台与诊断) |
| `host.titlebar.set_button` | `ui:titlebar`（默认放行，免声明）+ `contributes.titlebar_buttons` | 更新顶栏拓展按钮的角标文本（`<= 3` 字）与激活态 | [详情](#宿主界面舞台与诊断) |
| `host.menubar.set` | `ui:menubar`（默认放行，免声明）+ `contributes.menubar_items` | 更新系统菜单栏图标短文字、提示与动态菜单项（最多 20 条） | [详情](#宿主界面舞台与诊断) |
| `host.status.set` | `ui:status`（默认放行，免声明）+ `contributes.status_items` | 更新底部状态栏条目的文案（`<= 40` 字）、提示与图标 | [详情](#宿主界面舞台与诊断) |
| `host.ui.toast` | 无需权限 | 在窗口右上角弹出应用内通知横幅（可选操作回调） | [详情](#宿主界面舞台与诊断) |
| `host.ui.open_settings` | 无需权限 + `surfaces` 含 `settings_page`（检查 `open_settings`） | 跳转打开当前插件的独立设置页 | [详情](#宿主界面舞台与诊断) |
| `host.ui.open_dialog` | `ui:notify`（默认放行，免声明）+ `contributes.dialogs` | 打开声明的模态对话框并返回 `dialog_token` | [详情](#宿主界面舞台与诊断) |
| `host.ui.close_dialog` | `ui:notify`（默认放行，免声明）+ `contributes.dialogs` | 关闭指定的插件模态对话框 | [详情](#宿主界面舞台与诊断) |
| `host.ui.open_panel` | `ui:panels`（默认放行，免声明）+ `contributes.panels` | 打开右侧边栏插件面板（采用系统原生动效） | [详情](#宿主界面舞台与诊断) |
| `host.ui.close_panel` | `ui:panels`（默认放行，免声明）+ `contributes.panels` | 关闭右侧边栏插件面板 | [详情](#宿主界面舞台与诊断) |
| `host.ui.toggle_panel` | `ui:panels`（默认放行，免声明）+ `contributes.panels` | 原子切换右侧边栏插件面板并返回当前开关态 | [详情](#宿主界面舞台与诊断) |
| `host.ui.refresh` | 无需权限 + 目标 `surface` 须已在本插件声明 | 异步触发已打开插件表面的 `plugin.render` 重绘 | [详情](#宿主界面舞台与诊断) |
| `host.ui.set_background_error` | 无需权限 | 注册或更新设置侧栏与顶栏胶囊的后台错误告警（最多 32 个键） | [详情](#宿主界面舞台与诊断) |
| `host.ui.clear_background_error` | 无需权限 | 清除指定或全部插件后台错误告警 | [详情](#宿主界面舞台与诊断) |
| `host.ui.backdrop` | `ui:appearance`（默认放行，免声明） | 读取当前持久化的编辑区或全屏矢量/纸纹背景状态 | [详情](#宿主界面舞台与诊断) |
| `host.ui.set_backdrop` | `ui:appearance`（默认放行，免声明）+ `contributes.backdrops` | 更新并持久化编辑区或全屏矢量/纸纹背景状态 | [详情](#宿主界面舞台与诊断) |
| `host.ui.theme_skin_state` | `ui:appearance`（默认放行，免声明） | 查询当前主题皮肤启用与激活状态 | [详情](#宿主界面舞台与诊断) |
| `host.ui.set_theme_skin` | `ui:appearance`（默认放行，免声明）+ `contributes.themes` | 应用或关闭声明的主题皮肤 | [详情](#宿主界面舞台与诊断) |
| `host.stage.open` | `ui:appearance`/`ui:commands`/`ui:panels`（默认放行，免声明）+ `contributes.stages` | 打开离线 `block-plugin://` WebView 舞台并传入初始状态（上限 16 MiB） | [详情](#宿主界面舞台与诊断) |
| `host.stage.close` | `ui:appearance`/`ui:commands`/`ui:panels`（默认放行，免声明） | 关闭当前插件打开的 WebView 舞台 | [详情](#宿主界面舞台与诊断) |
| `host.stage.state` | `ui:appearance`/`ui:commands`/`ui:panels`（默认放行，免声明） | 查询当前插件舞台的打开态、路由与状态 | [详情](#宿主界面舞台与诊断) |
| `host.stage.emit` | `ui:appearance`/`ui:commands`/`ui:panels`（默认放行，免声明）+ `contributes.stages` | 向打开中的舞台 WebView 推送事件载荷（上限 16 MiB） | [详情](#宿主界面舞台与诊断) |
| `host.sidebar.get_badges` | `ui:sidebar`（默认放行，免声明） | 读取当前插件写入的文件树行角标映射 | [详情](#宿主界面舞台与诊断) |
| `host.sidebar.set_badges` | `ui:sidebar`（默认放行，免声明）+ `contributes.file_badges` | 写入、局部修补或清空文件树笔记行尾角标（最多 512 项） | [详情](#宿主界面舞台与诊断) |
| `host.sidebar.get_file_icons` | `ui:sidebar`（默认放行，免声明） | 读取当前笔记本自定义文件/文件夹图标映射与偏好 | [详情](#宿主界面舞台与诊断) |
| `host.sidebar.set_file_icons` | `ui:sidebar`（默认放行，免声明）+ `contributes.file_icons` | 更新或清空自定义文件/文件夹/笔记本图标映射与偏好（最多 2048 项） | [详情](#宿主界面舞台与诊断) |
| `host.sidebar.get_ignored_dirs` | `ui:sidebar`（默认放行，免声明；检查 `sidebar_ignored_dirs`） | 读取本插件当前的运行时目录忽略列表 | [详情](#宿主界面舞台与诊断) |
| `host.sidebar.set_ignored_dirs` | `ui:sidebar`（默认放行，免声明；检查 `sidebar_ignored_dirs`） | 替换或清空本插件的运行时目录忽略列表（最多 32 项） | [详情](#宿主界面舞台与诊断) |
<!-- host-methods-table:end -->

> **已移除旧接口提示**：早期测试版存在过的 `host.ui.editor_background`、`host.ui.set_editor_background`、`host.ui.mindmap_state`、`host.ui.set_mindmap` 已移除，调用统一返回 `-32601`（分别由 `host.ui.backdrop`/`set_backdrop` 与 `contributes.block_decorators` 替代）。

---

## 2. 通用错误码与路径规范

### 2.1 错误码速查

| 错误码 | 含义与典型触发原因 |
| --- | --- |
| `-32001` | 缺少权限、路径越界、`exec_allowlist`/`network_domains`/`open_file` 白名单拦截或尝试修改受保护宿主文件（`granted-paths.json`、`scheduler.json`、`state.json`） |
| `-32002` | `host.storage.*` 或 `host.scheduler.*` 持久化失败、存储超过 `32 MiB` 上限、`host.clipboard.read` 超 `64 KiB` 或非 UTF-8、或系统操作一般失败 |
| `-32003` | 列举笔记失败或传入未注册笔记本路径 |
| `-32004` | 文件系统错误（不存在、读写失败、遇到符号链接/junction、笔记超 `16 MiB`、无活动笔记、无变更日志等） |
| `-32005` | 宿主后端/UI 回调不可用（如无界面 CLI 环境下调用 `host.notes.open`/`host.perf.snapshot`/`host.ui.open_settings`，或系统服务不可用） |
| `-32006` | 编辑器存在未保存修改或虚拟预览、乐观并发 `expected_revision` 冲突、系统通知限流（10 秒内最多 5 条）、选择框或 `host.secrets.*` 全局单槽正忙 |
| `-32007` | 用户取消原生选择框/回收站确认、Block 窗口未聚焦、或在非交互上下文（非 `plugin.action`/`plugin.command`/`plugin.stage_action`）调用交互式系统 API |
| `-32008` | 笔记本或目录根身份不匹配（`expected_root_identity` `dev:ino` 校验失败；请重调 `host.notebooks.list` 或 `host.fs.stat` 刷新） |
| `-32601` | 未知方法名（或旧宿主不支持的新接口） |
| `-32602` | 参数格式无效（必填缺失、类型错误、非法 UTF-8 或孤立代理转义、非法路径字符、未注册笔记本等） |
| `-32603` | 内部/生命周期错误（运行时已停用或被热重载替换、或执行期间用户切换了笔记本导致作用域失效） |

### 2.2 相对路径 vs 绝对路径铁律（务必分清）

| API 分组 | 路径要求 | 说明 |
| --- | --- | --- |
| `host.notes.*`、`host.editor.insert`、`host.sidebar.set_badges`/`set_file_icons` | **相对当前笔记本的 `/` 路径**（如 `"notes/daily.md"`） | 禁止 `:`、禁止 `.` 开头段、禁止 `..` 与符号链接；`notebook_root` 可选（传时须为已注册笔记本绝对路径，省略用当前笔记本）。笔记后缀支持 `.md`/`.markdown`/`.mdown`/`.mkd`/`.mkdn`/`.mdwn`/`.mdtxt`/`.mdtext`/`.mdx` |
| `host.fs.*`（除 `save_download`）、`host.workspace.open_file`、`host.system.open_file`、`host.system.reveal({ path })` | **宿主机绝对路径**（如 `params.data_dir + "/cache.json"` 或选择器返回路径） | 解析符号链接后经 `os.Root` 校验授权范围：包含 `data_dir`、`downloads_dir`、`granted-paths.json`（含表单 `folder`、`open_dialog`/`save_dialog`、菜单栏拖放自动登记）以及已注册笔记本（读需 `notes:read`，写需 `notes:write`） |
| `host.fs.save_download` | **相对 `downloads_dir` 的文件名或子路径**（如 `"report.pdf"`） | 禁止 `.`/`..`/`\`/`:`/点开头隐藏段；重名自动加 `" 2"`、`" 3"` |
| `host.system.reveal({ rel_path })`、`host.system.trash` | **笔记本相对 `/` 路径**（搭配可选绝对 `notebook_root`） | 指向笔记本内可见普通文件 |

---

## 3. 宿主调用插件（Host -> Plugin）

1. **`plugin.initialize`**
   - 请求 `params`：`{"plugin_id", "data_dir", "downloads_dir", "notebook_root", "notebooks", "locale", "theme", "host_version", "ui_capabilities": [...]}`。
     - `notebook_root` 仅在声明 `notes:read`/`notes:write`/`events:note_saved` 且有打开笔记本时非空；`notebooks` 仅在声明 `notes:read` 时填充。导出与用户可见产物一律默认写入 `downloads_dir`。
   - 返回：`{"ready": true}`。
2. **`plugin.render`**
   - 请求 `params`：`{"surface": "settings_page", "values"?: {...}}`。首次打开/切本/轮询/`note.saved` 刷新时省略 `values`；用户编辑控件（离散 25ms / 文本 220ms 防抖）时仅携带未同步改动字段。**宿主没有 `plugin.change` 回调**，表单联动走 `plugin.render`、保存走 `plugin.action`（8s 超时，定时轮询 5s）。
   - 返回：`{"page": <UIPage>, "values"?: {...}}`。
3. **`plugin.action`**
   - 请求 `params`：`{"surface", "action_id", "values": {...}, "trigger"?: "autosave", "dialog_token"?: "dlg-..."}`（点击 Toast 动作按钮时 `surface: "toast"`，`values: action.payload`；页面动作 120s 超时，Toast 动作 30s 超时）。
   - 返回（均可选）：`{"ok", "tone": "success"|"warning"|"danger"|"info", "values", "page", "status", "busy_label", "success_label", "error_label", "retry_label", "icon", "open_path", "reveal_path", "synced_notebooks"}`。
     - 无论本地开发轨还是商店轨，若省略 `status` 但返回 `message`，宿主都会无条件回退写入 `status`；正式插件仍建议直接写 `status`。
     - `open_path` / `reveal_path` 仅允许位于 `downloads_dir` 内且无符号链接的既有文件；`open_path` 禁 `.app` 且仅允许安全文档/图片后缀，失败动作请省略。
     - `test_conn` / `test_*` / `*_test` 按钮保持成功态直至改表单，其余成功按钮显示绿色勾选 2.4s。
4. **`plugin.command`**
   - 请求 `params`：`{"command_id", "context": {...}}`（30s 超时，未启动时自动拉起；完整 `context` 字段表见 [清单与 UI Schema §4.3](manifest-and-ui-schema.md)）。
   - 返回（均可选）：`{"ok", "tone", "status", "body", "action", "show_plugin_icon", "copy_text"}`。
5. **`plugin.event`**
   - `events:note_saved`（默认 45s 超时；若插件持有 `network` 或 `system:fs` 则为 135s，含 15s 启动 + 120s 事件；不含 `system:exec`）：`note.saved` / `note.deleted`（`{"event", "notebook_root", "path", "folder"?, "timestamp"}`，目录删改时 `path` 为 `""`、`folder` 为斜杠相对路径；不含插件自身写入，源码编辑器保存不触发）。
   - `events:system`（15s 启动 + 45s 事件，持 `network`/`system:fs`/`system:exec` 时事件 120s）：`system.wake`、`network.changed`、`app.focus`、`scheduler.tick`（及自定义事件名）、`notebook.renamed`（`{"id","old_path","new_path"}`）、`notebook.removed`（`{"id","path"}`）。注意 `notebook.renamed`/`notebook.removed` 除了 `events:system` 外，还必须同时持有 `notes:read`、`notes:write` 或 `events:note_saved` 之一才会投递。
   - `events:workspace`（仅投递已运行沙盒，5s 超时）：`note.opened`（`{"path"}`）、`theme.changed`（`{"theme"}`）、`locale.changed`（`{"locale"}`）。
   - 返回：`{"handled": true|false, "outcome"?: "..."}`；业务失败返回 JSON-RPC `error` 触发重试入口。
6. **`plugin.stage_action`**（`contributes.stages`，具备交互式系统调用资格）
   - 请求：`{"stage_id", "action", "payload"}`；返回值直接 resolve 前端 `window.blockView.invoke`。
7. **`plugin.shutdown`**
   - 请求：`{}`；**关闭阶段严禁调用任何 `host.*`**，返回 `{"ok": true}` 并在 2s 内退出（超时强杀并等管道回收）。

---

## 4. 插件调用宿主全量接口详解（Plugin -> Host）

> **并发强杀红线**：同时在途最多 **`8`** 个 `host.*` 请求——**超出 8 个将直接触发 `rt.abort()` 强杀整个插件沙盒**（无 `id` 的 `host.action.progress` 通知不占槽）。另外，`serve(handler)` 原生支持 `async`，但 `callHost()` 本身同步阻塞在 `std.in.getline()`，无需也不应 `await callHost(...)`；而离线网页中的 `window.blockView.*` 全是异步 Promise，必须 `await`。

### 私有存储

- **`host.storage.get`**（默认放行，免声明）
  - 请求：`{"key": "config"}` 或 `{}`（全量）；响应：`{"value": ..., "found": true|false}` 或 `{"data": {...}}`。
  - 调用：`const cfg = callHost("host.storage.get", { key: "config" })?.value ?? {};`
- **`host.storage.set`** / **`host.storage.set_many`**（默认放行，免声明；`state.json` 上限 `32 MiB`，错误 `-32002`/`-32602`）
  - `set` 请求：`{"key": "config", "value": {...}}`（`key` 非空白，保留原始 JSON 数值精度）→ `{"ok": true}`。
  - `set_many` 请求：`{"values": {"k1": 1, "k2": null}}`（1–64 个非空白键，原子写入）→ `{"ok": true}`。
  - 调用：`callHost("host.storage.set_many", { values: { config: cfg, last_run: Date.now() } });`

### 笔记、笔记本与工作区

- **`host.notes.active`**（`notes:read`）
  - 请求：`{}` → 响应：`{"path": "welcome.md"}`（相对路径，可能为空）。
  - 调用：`const cur = callHost("host.notes.active", {}).path;`
- **`host.notebooks.list`**（`notes:read`）
  - 请求：`{}` → 响应：`{"notebooks": [{"id": "nb_...", "path": "/abs/nb", "name": "Work", "active": true, "previous_paths": [], "identity_verified": true, "root_identity": "dev:ino"}]}`。
  - 调用：`const nbs = callHost("host.notebooks.list", {}).notebooks;`
- **`host.notebooks.data_dir`**（`notes:read`）
  - 请求：`{"id"|"path"|"notebook"|"notebook_id"|"notebook_root"?}`（省略取当前笔记本）→ 响应：`{"id", "path": "<data_dir>/notebooks/nb_...", "previous_paths", "identity_verified", "root_identity"}`。
  - 调用：`const nbDir = callHost("host.notebooks.data_dir", {}).path;`
- **`host.notes.list`**（`notes:read`；未注册笔记本报 `-32003`）
  - 请求：`{"notebook_root"?}`（绝对路径，省略用当前）→ 响应：`{"notes": [{"path": "welcome.md", "size": 42, "mod_time": "2026-12-09T08:00:00Z"}]}`（跳过点开头项与非普通文件）。
  - 调用：`const notes = callHost("host.notes.list", {}).notes;`
- **`host.notes.read`**（`notes:read`；错误 `-32004`/`-32602`）
  - 请求：`{"notebook_root"?, "path": "welcome.md"}`（相对路径）→ 响应：`{"path", "content", "revision": "<64位小写SHA-256>"}`（上限 `16 MiB`）。
  - 调用：`const doc = callHost("host.notes.read", { path: "welcome.md" });`
- **`host.notes.write`**（`notes:write`；冲突/脏编辑器报 `-32006`，根不匹配 `-32008`，超 `16 MiB` `-32004`）
  - 请求：`{"notebook_root"?, "path": "notes/a.md", "content": "# Hi", "expected_revision"?: "<sha256或''>", "expected_root_identity"?: "dev:ino"}`（`content` 必填字符串；`expected_revision` 为 `""` 要求文件尚不存在；不返回新 `revision`，连续写前须重读）→ 响应：`{"ok": true, "changed": true|false}`。
  - 调用：`callHost("host.notes.write", { path: doc.path, content: next, expected_revision: doc.revision });`
- **`host.notes.trash`**（`notes:write`；冲突 `-32006`，根不匹配 `-32008`）
  - 请求：`{"notebook_root"?, "path": "notes/old.md", "expected_revision": "<必填SHA-256>", "expected_root_identity"?}`（支持笔记本内附件等普通文件，无弹窗移入回收站）→ 响应：`{"ok": true, "trashed": true|false}`。
  - 调用：`callHost("host.notes.trash", { path: doc.path, expected_revision: doc.revision });`
- **`host.notes.open`**（`notes:read`；无 UI 报 `-32005`）
  - 请求：`{"notebook_root"?, "path": "welcome.md"}`（相对路径，仅合法普通 Markdown）→ 响应：`{"ok": true, "path": "welcome.md"}`。
  - 调用：`callHost("host.notes.open", { path: "welcome.md" });`
- **`host.workspace.open_file`**（笔记本内绝对/相对路径需 `notes:read`，其余绝对路径需 `system:fs`；越界/受保护/缺权 `-32001`，非法 `-32602`，不可读/打开失败 `-32004`，无 UI `-32005`）
  - 请求：`{"path": "/abs/path/to/doc.pdf", "notebook_root"?: "/abs/nb", "new_tab"?: true}`（直通 Block 原生预览/编辑器/已注册 `file_viewers` 标签页打开，覆盖 Markdown、原生 PDF、图片、音视频、源码与插件自定义格式）→ 响应：`{"ok": true, "path": "...", "new_tab": true}`。
  - 调用：`callHost("host.workspace.open_file", { path: absPdfPath, new_tab: true });`

### 编辑器选区与插入

- **`host.editor.selection`**（`editor:read`；无编辑器报 `-32005`）
  - 请求：`{}` → 响应：`{"note": "welcome.md", "text": "选中正文", "has_focus": true}`。
  - 调用：`const sel = callHost("host.editor.selection", {});`
- **`host.editor.insert`**（`editor:write`；`text` 上限 `4 MiB`，无打开笔记/目标为文件夹报 `-32004`，无编辑器 `-32005`）
  - 请求：`{"text": "插入的 Markdown", "note"?: "welcome.md", "mode"?: "replace"|"insert"}`（`text` 必填字符串，默认 `"replace"` 替换选区，`"insert"` 折叠到选区末尾插入，按原生块解析并立即落盘）→ 响应：`{"ok": true}`。
  - 调用：`callHost("host.editor.insert", { text: "新内容", mode: "replace" });`

### 受控文件系统与零拷贝资源流

> 所有 `host.fs.*` 均需 `"system:fs"`，除 `host.fs.save_download` 传相对文件名外**一律接收宿主机绝对路径**。写删类方法支持成对传入 `expected_root`（绝对目录）与 `expected_root_identity`（`dev:ino`，不匹配报 `-32008`）。

- **`host.fs.list_grants`**（`system:fs`；附带笔记本列表另需 `notes:read`/`notes:write`）
  - 请求：`{}` → 响应：`{"grants": [{"path", "is_dir", "source", "granted_at", "read_only", "strict"}], "data_dir", "downloads_dir", "notebooks": [{"path", "writable"}]}`。
  - 调用：`const g = callHost("host.fs.list_grants", {});`
- **`host.fs.stat`**（`system:fs`）
  - 请求：`{"path": "/abs/file", "lstat"?: false}` → 响应：`{"exists", "path", "name", "is_dir", "is_regular", "is_symlink", "size", "mod_time", "mod_time_ms", "is_icloud_placeholder", "root_identity"?}`。
  - 调用：`const st = callHost("host.fs.stat", { path: absPath });`
- **`host.fs.list`**（`system:fs`；已取消 10000 条硬截断，支持游标分页）
  - 请求：`{"path": "/abs/dir", "recursive"?: false, "limit"?: 200, "cursor"?: ""}`（`limit == 0` 返回全量；`cursor` 支持数字起始下标或上一条 `path`）→ 响应：`{"path", "entries": [{...stat字段, "rel_path"?}], "total", "truncated": bool, "has_more": bool, "next_cursor"?: "..."}`。
  - 调用：`const page = callHost("host.fs.list", { path: dir, recursive: true, limit: 200 });`
- **`host.fs.read`**（`system:fs`；已取消 64 MiB 硬限，支持分片读取；错误 `-32602`/`-32001`/`-32004`）
  - 请求：`{"path": "/abs/file", "encoding"?: "utf8"|"base64", "offset"?: 0, "length"?: 65536, "max_bytes"?}` → 响应：`{"path", "encoding", "size", "offset", "total_size", "eof": bool, "content"|"content_base64"}`。单次 RPC 负载安全护栏为 UTF-8 `96 MiB` / Base64 `72 MiB`（匹配 `128 MiB` 行上限）；大文件渲染优先用 `create_asset_url` / `getFileUrl()`，后台解析请按 `offset`/`length` 分块读。
  - 调用：`const chunk = callHost("host.fs.read", { path: absPath, encoding: "base64", offset: 0, length: 65536 });`
- **`host.fs.write`**（`system:fs`；已取消 64 MiB 硬限，支持分片与追加写；错误 `-32602`/`-32001`/`-32004`）
  - 请求：`{"path": "/abs/file", "content"|"content_base64", "atomic"?: true, "mkdir_parents"?: true, "offset"?: 0, "append"?: false, "expected_root"?, "expected_root_identity"?}`（`append` 与 `offset` 互斥，且均不可与 `atomic: true` 同用）→ 响应：`{"ok": true, "path", "size", "total_size"}`。
  - 调用：`callHost("host.fs.write", { path: outPath, content: "hello\n", append: true, mkdir_parents: true });`
- **`host.fs.create_asset_url`**（`system:fs`；供 `stages` 与 `file_viewers` WebView 零拷贝消费本地大文件；错误 `-32602`/`-32001`/`-32004`/`-32005`）
  - 请求：`{"path": "/abs/large.pdf", "mime_type"?: "application/pdf"}`（绝对路径，须在已授权可读范围内且非符号链接与受保护宿主文件）→ 响应：`{"ok": true, "url": "/__asset/<64位hex-token>/<escaped-filename>", "path", "name", "size": 52428800, "mime_type": "application/pdf"}`。
  - 返回同源相对路径，强绑定当前 `CallerPage` 与 `pluginID`，底层走 `http.ServeContent` 原生支持 HTTP `Range` 分片且**绝不加 `Content-Disposition: attachment`**；Stage 关闭或插件卸载自动吊销 token（每插件上限 256 个 FIFO）。
  - 调用：`const { url } = callHost("host.fs.create_asset_url", { path: pdfAbsPath });`
- **`host.fs.save_download`**（`system:fs`；`reveal: true` 另需 `system:open` 且窗口聚焦；检查 `save_download`）
  - 请求：`{"filename"|"name": "export.pdf", "content"|"content_base64"|"from_path", "reveal"?: false}`（相对路径 `<= 512` 字节，禁 `.`/`..`/隐藏段；重名加后缀最多尝试 `9999` 次；`from_path` 宿主机直拷不占 Wasm 内存）→ 响应：`{"ok": true, "path", "name", "size", "revealed": bool}`。
  - 调用：`callHost("host.fs.save_download", { filename: "summary.md", content: md, reveal: true });`
- **`host.fs.mkdir`** / **`host.fs.delete`** / **`host.fs.delete_data`** / **`host.fs.rename`** / **`host.fs.copy`** / **`host.fs.atomic_swap`**（均为 `system:fs`）
  - `mkdir`：`{"path", "recursive"|"parents"?: true}` → `{"ok": true, "path"}`
  - `delete`：`{"path", "recursive"?: false, "expected_root"?, "expected_root_identity"?}` → `{"ok": true, "path"}`（禁删授权根目录本身）
  - `delete_data`：`{"path", "recursive"?: false}` → `{"ok": true, "deleted": bool, "path"}`（严格限定插件自身 `data_dir` 启动 `os.Root` 句柄，拒绝符号链接/junction/受保护宿主文件，递归深度上限 **64 层**，不存在时幂等返回 `deleted: false`）
  - `rename`：`{"from", "to", "overwrite"?: false, "mkdir_parents"?: true, "expected_root"?, "expected_root_identity"?}` → `{"ok": true, "from", "to"}`（跨授权根自动流式复制+删除）
  - `copy`：`{"from", "to", "overwrite"?: false, "mkdir_parents"?: true, "expected_root"?, "expected_root_identity"?}` → `{"ok": true, "from", "to", "size"}`（宿主流式原子复制，不占 Wasm 内存）
  - `atomic_swap`：`{"path_a", "path_b", "expected_root"?, "expected_root_identity"?}` → `{"ok": true, "atomic": bool, "path_a", "path_b"}`（macOS `renameatx_np` / Linux `renameat2`，不支持时三步临时文件回退 `atomic: false`）
  - 调用：`callHost("host.fs.copy", { from: srcPath, to: dstPath, overwrite: true });`

### 加密、网络与命令行

- **`host.crypto.hash`**（内存免权限；传 `file_path` 需 `system:fs`）
  - 请求：`{"algorithm": "sha1"|"sha256"|"sha512"|"md5", "text"|"base64"|"file_path"}` → 响应：`{"algorithm", "hex", "base64", "size"}`。
  - 调用：`const h = callHost("host.crypto.hash", { algorithm: "sha256", text: "abc" }).hex;`
- **`host.crypto.hmac`**（免权限）
  - 请求：`{"algorithm": "sha1"|"sha256"|"sha512", "key_text"|"key_base64", "data_text"|"data_base64"}` → 响应：`{"algorithm", "hex", "base64"}`。
  - 调用：`const sig = callHost("host.crypto.hmac", { algorithm: "sha256", key_text: k, data_text: msg }).hex;`
- **`host.http.request`**（`network` + `network_domains` + SSRF 拦截；传 `body_file_path`/`save_to_path` 另需 `system:fs`）
  - 请求：`{"url", "method", "headers"?, "body"|"body_base64"|"body_file_path"?, "save_to_path"?, "mkdir_parents"?, "response_encoding"?: "utf8"|"base64"|"none", "timeout_ms"?: 30000, "max_response_bytes"?}`。支持 `GET`/`POST`/`PUT`/`DELETE`/`HEAD`/`PATCH`/`OPTIONS`/`PROPFIND`/`MKCOL`/`MOVE`/`COPY`；超时默认 `30s`/上限 `120s`；响应体默认 **`16 MiB`** / 上限 **`64 MiB`**；静默忽略自定义 `Host` 头；传 `save_to_path` 时 `response_encoding` 默认 `"none"` 否则 `"utf8"`；最多 `9` 次重定向（第 10 次失败，跨源剥 `Authorization`/`Cookie`/`Proxy-Authorization`）；非 2xx 仍正常返回并落盘；SSRF 防线（永禁 `0.0.0.0/8`/`169.254/16`/`fe80::/10` 等；有 `network_domains` 时普通域名禁私网/回环 IP，**且在走 macOS 系统代理前先本地预解析校验**，遵守 `NO_PROXY`）。
  - 响应：`{"status", "headers", "bytes", "final_url", "body"|"body_base64", "saved_path"}`。
  - 调用：`const r = callHost("host.http.request", { method: "GET", url: "https://api.example.com/v1/items" });`
- **`host.exec.run`**（`system:exec` + 程序须在 `manifest.exec_allowlist`，区分大小写无 Shell 执行；Windows 已接入 Job Object 防超时孤儿进程并隐藏黑窗）
  - 请求：`{"program", "args"?, "cwd"?, "env"?, "stdin"?, "timeout_ms"?: 30000, "max_output_bytes"?}`（`args <= 256`、`cwd` 须授权目录默认 `data_dir`、安全 `env` + 最多 16 项安全 `GIT_CONFIG_*` 强制 `GIT_TERMINAL_PROMPT=0`、超时上限 `120s`、`stdout`/`stderr` 各默认 1 MiB 上限 8 MiB）。
  - 响应：`{"exit_code", "stdout", "stderr", "stdout_truncated", "stderr_truncated", "timed_out"}`。
  - 调用：`const out = callHost("host.exec.run", { program: "git", args: ["status", "--short"], cwd: repoDir });`

### 后台调度与 AI

- **`host.scheduler.register`** / **`host.scheduler.unregister`** / **`host.scheduler.list`**（`events:system`，持久化于 `scheduler.json` `<= 256 KiB`，最多 32 任务）
  - `host.scheduler.register`：`{"id", "interval_sec": 60..86400, "event"?: "scheduler.tick", "require_network"?, "run_on_wake"?, "run_on_network_restore"?, "run_on_focus"?}`（越界自动钳制至 `60..86400`；宿主每 `1 分钟` 轮询一次）→ `{"ok": true, "id"}`；触发 `plugin.event` 携带 `{"event", "job_id", "trigger", "online", "timestamp"}`。
  - `host.scheduler.unregister`：`{"id"}` → `{"ok": true}`；`host.scheduler.list`：`{}` → `{"jobs": [...]}`。
  - 调用：`callHost("host.scheduler.register", { id: "sync", interval_sec: 900, require_network: true });`
- **`host.ai.status`** / **`host.ai.complete`** / **`host.ai.open_with_prompt`**（`ai:complete`）
  - `host.ai.status`：`{}` → `{"enabled", "ready", "streaming"}`。
  - `host.ai.complete`：`{"system_prompt"?, "user_prompt", "max_tokens"?}`（`user_prompt` 非空、合计 `<= 128 KiB`、`max_tokens` 校验 `0..16384` 但当前实现未透传给底层模型、120s 超时）→ `{"text", "model"?}`。
  - `host.ai.open_with_prompt`：`{"prompt", "note_path"?}`（`<= 128 KiB`；**注意**：若宿主 AI 已就绪且未在流式生成，会直接**自动发送**而非仅预填草稿）→ `{"ok": true}`。
  - 调用：`const ans = callHost("host.ai.complete", { user_prompt: "用一句话总结这段文字：" + txt });`

### 系统集成、剪贴板与凭据

> 除 `capabilities`/`notify`/`badge`/`secrets.*` 外，打开链接/打开文件/定位/选择框/剪贴板/回收站均要求**用户触发的 `plugin.action`、`plugin.command` 或 `plugin.stage_action` 且 Block 窗口处于聚焦态**（不可用 `-32005`、繁忙/限流 `-32006`、取消/失效 `-32007`）。所有 `system.*` / `clipboard.*` / `secrets.*` 单次原始 JSON 入参上限 **`512 KiB`**。

- **`host.system.capabilities`**（免权限；检查 `system_integration`）
  - `{}` → 19 项布尔表（`notify`, `notify_click`, `secrets`, `open_url`, `open_file`, `reveal`, `reveal_path`, `open_dialog`, `save_dialog`, `save_dialog_directory`, `save_download`, `clipboard_read`, `clipboard_write`, `trash`, `badge`, `wake`, `network`, `focus`, `workspace_open_file`）。
- **`host.system.notify`**（默认放行，免声明；跳笔记需 `notes:read`）
  - `{"title", "body", "tone"?, "notebook_root"?, "rel_path"?, "timeout_ms"?: 15000, "dedup_key"?}`（`title <= 80`、`body <= 240`、`dedup_key <= 128` 字节、2 分钟 64 条去重、10 秒最多 5 条、单次运行保留 128 条原生通知；macOS 裸二进制未打包 `.app` 无法发系统通知）→ `{"ok": true, "delivered"?: true, "suppressed"?: true, "queued"?: true}`。
- **`host.system.open_url`**（`system:open` + 交互聚焦）
  - `{"url": "https://example.com"}`（无账号密码的 HTTP/HTTPS，`<= 4096` 字节）→ `{"ok": true}`。
- **`host.system.open_file`**（`system:open` + `system:fs` + 交互聚焦；缺权/越界/拦截 `-32001`，无焦点 `-32007`，非普通文件 `-32602`，打开失败 `-32004`，不可用 `-32005`）
  - 请求：`{"path": "/abs/path/to/file.pdf"}`（绝对路径，须在已授权可读目录内、普通非符号链接、非插件 `data_dir` 内受保护或脚本文件；**强制安全文档/媒体/办公/文本白名单**，硬禁 59 种可执行文件与脚本 `.exe`/`.bat`/`.cmd`/`.ps1`/`.vbs`/`.js`/`.mjs`/`.msi`/`.com`/`.scr`/`.lnk`/`.hta`/`.app`/`.command`/`.sh`/`.py`/`.pkg`/`.dmg` 等防 RCE）→ 响应：`{"ok": true, "path": "..."}`。
  - 调用：`callHost("host.system.open_file", { path: absDocPath });`
- **`host.system.reveal`**（`system:open` + 笔记本需 `notes:read`，下载目录外 `path` 需 `system:fs` + 交互聚焦）
  - 笔记本文件：`{"rel_path": "assets/a.png", "notebook_root"?}`；其他授权文件：`{"path": "/abs/file"}`（两套参数互斥，检查 `reveal_path`）→ `{"ok": true}`。
- **`host.system.open_dialog`** / **`host.system.save_dialog`**（`system:dialogs` + 交互聚焦）
  - 参数：`{"title"?, "default_path"?, "extensions"?, "directory"?: false, "multiple"?: false}`（`title <= 80`、`default_path <= 4096`B、`extensions <= 32`；`directory: true` 时均禁传 `extensions`；`multiple` 仅 `open_dialog`）→ `{"ok": true, "paths": ["/abs/..."], "canceled": false}`。持 `system:fs` 时选中路径自动登记授权（`open_dialog` 只读、`save_dialog` 可写；变符号链接或文件/目录类型反转时自动失效）。
- **`host.system.trash`**（`system:trash` + `notes:write` + 交互聚焦；根不匹配 `-32008`）
  - `{"rel_path": "old.md", "notebook_root"?, "expected_root_identity"?}` → 原生确认后安全移入回收站（先保存脏编辑器、同卷暂存并记录恢复原路径）→ `{"ok": true}`。
- **`host.system.badge`**（默认放行，免声明）
  - `{"count": 0..999}`（`0` 清除；单插件与全宿主合计上限均 `999`，退出自动扣减）→ `{"ok": true}`。
- **`host.clipboard.read`** / **`host.clipboard.write`**（`system:clipboard_read` / `system:clipboard_write` + 交互聚焦；上限 `64 KiB` UTF-8 无 NUL）
  - `read`：`{}` → `{"ok": true, "text": "..."}`；`write`：`{"text": "..."}` → `{"ok": true}`。
- **`host.secrets.get`** / **`host.secrets.set`** / **`host.secrets.delete`**（`system:secrets`；按数据目录 + 插件 ID + 安装来源隔离；全局并发槽 `1`，超时 `30s`）
  - `key` 匹配 `^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`，`value` 1–1536 字节无 NUL；`host.secrets.get` 返回 `{"ok": true, "found": bool, "value"?}`，`host.secrets.set`/`host.secrets.delete` 返回 `{"ok": true}`。

### 宿主界面、舞台与诊断

- **`host.action.progress`**（免权限；检查 `action_progress`，分通道需 `progress_bar`）：推荐 `notifyHost("host.action.progress", { done: 3, total: 10, label: "处理中", channel: "main", tone: "accent" })`（省略 `id` 走内联快通道且不占 8 并发槽；`label <= 32`、`channel <= 64` `[a-z0-9_-]`；UI 重绘节流 `40ms`；亦支持 `progress: 0..1` 与 `running: bool`）。
- **`host.perf.snapshot`**（`notes:read`；检查 `host_perf`，CLI 报 `-32005`）：`{"refresh_disk": false}` → `{"cpu_percent", "rss_bytes", "total_bytes", "last_scan", "scan_error"?, "categories": [{"id", "label", "detail", "bytes", "file_count", "entries"}]}`（7 类：`notes`/`assets`/`history`/`recovery`/`ai_sessions`/`logs`/`config`）。
- **`host.store.changelog`**（免权限；检查 `store_changelog`）：`{"id"?, "locale"?, "limit"?: 10}`（上限 `20`，单阶段 HTTP `4s`/总 `10s`，单文档 `1 MiB`，release body `8192B`）→ 结构化 `PluginChangelog`（无日志 `-32004`，拉取失败 `-32005`）。
- **`host.log`**（免权限）：`{"entries": [{"level": "info"|"warn"|"error", "event", "notebook_root"?, "path"?, "protocol"?, "detail"}]}`（最多 `200` 条、每字段截断 `400` 字节并压单行；**严禁传笔记正文或密钥**）→ `{"ok": true}`。
- **`host.titlebar.set_button`**（`ui:titlebar` 默认放行 + `titlebar_buttons`）：`{"id", "badge"?, "active"?}`（`badge <= 3` 字符，传 `"."`/`"•"`/`"dot"` 显示 6px 圆点，仅内存态切本清空）→ `{"ok": true}`。
- **`host.menubar.set`**（`ui:menubar` 默认放行 + `menubar_items`；入参 `<= 512 KiB`）：`{"id", "title"?, "tooltip"?, "menu"?: [{"id","title","subtitle"?,"disabled"?,"command"?,"payload"?}|{"separator":true}], "clear_menu"?}`（`title <= 16` 禁 Emoji、`tooltip <= 200`、动态 `menu <= 20` 项，项 `title <= 60`/`subtitle <= 80`/`payload <= 4096`B，仅内存态）→ `{"ok": true}`。
- **`host.status.set`**（`ui:status` 默认放行 + `status_items`）：`{"id", "text"?, "tooltip"?, "icon"?, "show_plugin_icon"?, "clear_icon"?}`（`text <= 40` 禁 Emoji、`tooltip <= 200`，切本清空）→ `{"ok": true}`。
- **`host.ui.toast`**（免权限）：`{"message", "body"?, "tone"?: "info"|"success"|"warning"|"error", "icon"?, "show_plugin_icon"?: true, "action"?: {"id","label","payload"?}}`（`message <= 160`、`body <= 1000`、`action.id <= 64`/`label <= 24` 禁 Emoji/`payload <= 4 KiB`；时长 `info`/`success` 4s、`warning` 6s、`error`/带 `action` 常驻；流控 **3-6-4-1-2**：同时可见 `<= 3`、总队 `<= 6`、单插件 `<= 4`、单插件常驻 `<= 1`、常驻总 `<= 2`；点击回调 `plugin.action` `surface: "toast"`）→ `{"ok": true, "shown": bool, "queued": bool}`。
- **`host.ui.open_settings`**（免权限 + `surfaces` 含 `settings_page`）：`{}` → `{"ok": true}`（无 UI `-32005`）。
- **`host.ui.open_dialog`** / **`host.ui.close_dialog`**（`ui:notify` 默认放行 + `dialogs`）：`{"id"}` → `host.ui.open_dialog` 返回 `{"ok": true, "dialog_token": "dlg-..."}`，`host.ui.close_dialog` 返回 `{"ok": true}`。
- **`host.ui.open_panel`** / **`host.ui.close_panel`** / **`host.ui.toggle_panel`**（`ui:panels` 默认放行 + `panels`）：`{"id"}` → `host.ui.toggle_panel` 返回 `{"ok": true, "open": bool}`（宿主自动带系统原生侧栏动效）。
- **`host.ui.refresh`**（免权限 + 已声明 `surface`）：`{"surface": "panel:outline"}` → `{"ok": true, "skipped"?: true}`。
- **`host.ui.set_background_error`** / **`host.ui.clear_background_error`**（免权限；最多 `32` 键）：`{"key"?: "default", "label", "detail"?, "retry_action"?, "retry_label"?, "retry_payload"?, "severity"?: "danger"|"warning"}`（`key <= 1024`B、`label <= 120` 禁 Emoji、`detail <= 2000`、`retry_action <= 128`B、`retry_label <= 64` 禁 Emoji、`retry_payload <= 64` 键）→ `{"ok": true, "key"}`；`host.ui.clear_background_error` 省略 `key` 清空全部。
- **`host.ui.backdrop`** / **`host.ui.set_backdrop`**（`ui:appearance` 默认放行；`host.ui.set_backdrop` 需 `backdrops`）：`{"id", "enabled", "pattern", "density", "contrast", "scope": "editor"|"window", "opacity", "tint", "dark_glow"}`（`opacity` 钳制 `0.03..0.25` 默认 `0.09`）→ 归一化状态对象。
- **`host.ui.theme_skin_state`** / **`host.ui.set_theme_skin`**（`ui:appearance` 默认放行；`host.ui.set_theme_skin` 需 `themes`）：`host.ui.theme_skin_state {}` → `{"id", "enabled", "skin_id"?}`；`host.ui.set_theme_skin {"id", "enabled": true|false}` → 全局单活互斥，自动关闭其他插件皮肤并持久化。
- **`host.stage.open`** / **`host.stage.close`** / **`host.stage.state`** / **`host.stage.emit`**（`ui:appearance`/`ui:commands`/`ui:panels` 默认放行；`host.stage.open`/`host.stage.emit` 需 `stages`，`state`/`payload <= 16 MiB`，`route`/`room <= 256`B 无换行/NUL，`event <= 128`B 无换行/NUL）：
  - `host.stage.open`：`{"id"?, "route"?, "room"?, "state"?}`（单 stage 可省 `id`）→ `{"ok": true, "open": true, "stage": {...}}`
  - `host.stage.emit`：`{"id"?, "event", "payload"?}` → `{"ok": true}`
  - `host.stage.close`：`{"id"?}` → `{"ok": true, "closed": bool}`
  - `host.stage.state`：`{}` → `{"open": bool, "stage_id"?, "route"?, "state"?}`
- **`host.sidebar.get_badges`** / **`host.sidebar.set_badges`**（`ui:sidebar` 默认放行；`host.sidebar.set_badges` 需 `file_badges`）：`{"badge_id"?, "notebook_root"?, "clear"?, "patch"?, "entries": {"a.md": {"text","tooltip"?,"tone"?}}}`（`<= 512` 项，`text <= 4`、`tooltip <= 120` 均禁 Emoji）。
- **`host.sidebar.get_file_icons`** / **`host.sidebar.set_file_icons`**（`ui:sidebar` 默认放行；`host.sidebar.set_file_icons` 需 `file_icons`）：`{"notebook_root"?, "clear"?, "clear_all"?, "patch"?, "entries": {".": {"icon","tint"}, "a.md": ...}, "prefs": {"picker","sync_tabs","context_menu"}}`（`<= 2048` 项，`recent <= 6`，`tint`: `none|blue|teal|green|amber|red|purple`）。
- **`host.sidebar.get_ignored_dirs`** / **`host.sidebar.set_ignored_dirs`**（`ui:sidebar` 默认放行；检查 `sidebar_ignored_dirs`）：`host.sidebar.set_ignored_dirs {"dirs": [".generated"]}` → `{"ok": true}`；`host.sidebar.get_ignored_dirs {}` → `{"dirs": [...]}`（最多 `32` 项，每项 `1..128` 字节，内存态停用/重启清空）。

---

### 逐方法字典（自动生成）

<!-- host-reference:start -->
> 由 `bun run docs:sync` 从 Go 源码生成，请勿手改。可用方法名（如 `host.notes.read`）或命名空间（如 `host.notes`）调 MCP `get_plugin_guide` 只取那部分。

### `host.notes.*`

#### `host.notes.read`

读取一篇 Markdown 笔记的正文和版本号。

权限：`notes:read`

参数：

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `notebook_root` | `string` |  | 笔记本根目录；省略为当前笔记本。 |
| `path` | `string` | ✓ | 相对笔记本根目录的路径。 |

返回：`{ path: string; content: string; revision: string }`

- revision 是正文的 SHA-256，可传给 host.notes.write 防止覆盖别人的改动。

```js
const { content } = await host.call("host.notes.read", { path: "Inbox.md" });
```

### `host.ui.*`

#### `host.ui.toast`

弹出一条右下角提示。

权限：无

参数：

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `message` | `string` | ✓ | 最多 160 字。 |
| `body` | `string` |  | 最多 1000 字。 |
| `tone` | `"info" \| "success" \| "warning" \| "error"` |  |  |
| `icon` | `DuoIconSpec` |  |  |
| `show_plugin_icon` | `boolean` |  | 默认 true。 |
| `action` | `{ id: string; label: string; payload?: unknown }` |  | id ≤ 64、label ≤ 24 且禁 Emoji、payload ≤ 4 KiB；点击回调 plugin.action，surface 为 "toast"。 |

返回：`{ ok: true; shown: boolean; queued: boolean }`

- info/success 显示 4 秒，warning 6 秒，error 或带 action 时常驻。
<!-- host-reference:end -->


## 5. 运行时与能力硬性上限速查表

| 类别 | 约束项 | 硬性数值 / 边界规则 |
| --- | --- | --- |
| **Wasm / JS 内存与栈** | 单实例线性内存 | 堆外按需增至 **3 GiB**（`49152` 页 × `64 KiB`）；虚地址预留 `4 GiB`；宿主机剩余物理内存 **< 1 GiB** 时拒绝增页（单插件干净 OOM）；宿主维持 `GOMEMLIMIT=256 MiB` |
| | JS 栈与体积 | 固定 `--stack-size 1024`（`qjs-wasi.wasm` C 栈 ~2 MiB，**严禁改大或改 `0`**）；独立 `.wasm <= 32 MiB`；QuickJS 单字符串硬顶 `2^30 - 1`（**~1 GiB**，JSON + Base64 膨胀约 4×–6×） |
| **管道与 RPC** | 并发与单行上限 | 在途 `host.*` 最多 **8 个**（超限立即 `rt.abort()` 强杀；无 `id` `host.action.progress` 不占槽）；单行 RPC 上限 **128 MiB**；内存管道上限 `256 KiB`；分片回写每块 `256 KiB` / `5s` 超时；`stderr` 环形缓冲 `64 KiB` |
| **生命周期与超时** | 空闲回收与重建 | 普通空闲 **50s** 回收（10s 巡检）；常驻沙盒（`events:workspace`）堆外 **> 256 MiB** 且空闲 **60s** 重建还页；**持有活跃 Stage / Dialog / 面板 / 轮询时豁免**，请及时关闭闲置 Stage |
| | 回调超时窗口 | `initialize` **15s**、`render` **8s**（轮询 **5s**）、`action` **120s**（Toast **30s**）、`command` **30s**、`events:workspace` **5s**、`events:note_saved` **45s**（含 `network`/`system:fs` **135s**）、`events:system` **15s+45s/120s**、`shutdown` **2s** + 管道回收 |
| **同步 vs `async`** | 调度边界 | `serve(async ...)` 原生支持；宿主→插件严格串行；**`callHost()` 同步阻塞**（无需 `await`，`Promise.all` 仍串行）；**`window.blockView.*` 全异步 Promise**（必 `await`） |
| **UI 与流控** | 高频限流上限 | `host.ui.toast` **3-6-4-1-2**（同屏 `3` / 总队 `6` / 单插件 `4` / 单常驻 `1` / 总常驻 `2`）；`host.system.notify` **10s 最多 5 条**（运行保留 `128` 条）；`create_asset_url` **256 令牌 FIFO 池**；`host.secrets.*` 全局并发 **1** / `30s` |

---

## 6. `ui_capabilities` 渐进能力键与平台细节

- **能力键全表**（`plugin.initialize` 传入，用于渐进降级）：`kv_tooltip`、`treemap`、`host_perf`、`checklist`、`checklist_add_folder`、`form_layout`、`multi_notebook`、`card_collapse`、`metric_tone`、`log_columns`、`file_picker`、`action_feedback`、`action_progress`、`note_revision`、`sidebar_sections`、`file_badges`、`sidebar_menu`、`sidebar_ignored_dirs`、`backdrops`、`status_icon`、`toast_icon`、`notes_open`、`log_actions`、`log_media`、`panel_toggle`、`editor_insert_mode`、`dialog_token`、`item_icons`、`tab_menu`、`file_path`、`log_timeline`、`progress_bar`、`segmented_status`、`toast_banner`、`open_settings`、`form_autosave`、`button_link`、`save_download`、`store_changelog`、`system_integration`、`save_dialog_directory`、`reveal_path`、`menubar`、`menubar_drop`（仅 macOS）、`fs_chunked`、`fs_create_asset_url`、`workspace_open_file`、`system_open_file`。
- **平台系统集成差异**：macOS 走通知中心（点击目标跨重启保留 7 天）、钥匙串与 Dock；Windows 走系统通知、凭据管理器与任务栏角标；Linux 走桌面通知服务（支持 `actions` 才可点击）、Secret Service（需先解锁）、Unity Launcher Dock 与 logind 唤醒事件。单次运行最多保留最近 128 条插件原生通知。
