# Block 应用商店插件开发指南（AI 自包含规范 v1 · `blockmd`）

> 本文由 `bun run docs:sync` 自动从 [`docs/zh/plugins/`](https://github.com/eachann1024/block/tree/main/docs/zh/plugins) 各章节拼装生成，与 GitHub 仓库文档及在线文档站 [docs.block.cooool.top/zh/plugins](https://docs.block.cooool.top/zh/plugins/) 保持同源同步。英文版见 [plugin-dev-for-ai.md](https://docs.block.cooool.top/plugin-dev-for-ai.md)。

本文是开发、校验与发布 **Block** 应用商店插件的**唯一权威规范**。AI 或开发者无需阅读 Block 宿主源码，仅凭本文即可从零构建可安装、渲染原生 Ocean Paper 设置页、并通过本地协议检查的插件。

---

## 1. 开发前必读（AI 执行指南）

外部插件**无需向主仓提 PR 或人工审批**，放在独立公开、非 Fork、未归档 GitHub 仓库并添加 `blockmd-plugin` Topic 即可参与商店自动采集（仅抓取 stars 降序前 100 仓库；推荐发布非 Draft / Prerelease 正式 Release，无可用 Release 时采集器会回退到固定提交 SHA 的默认分支源码包，详见 [检查与上架](https://docs.block.cooool.top/zh/plugins/check-and-store) 的「发布到应用商店（`blockmd-plugin` 自动采集）」）；任意阶段均可在桌面端通过「设置 → 应用商店」搜索框旁的代码图标「开发与安装」直接开发，或通过「从链接安装…」「从本地目录安装…」安装。

### 1.1 先定路径（三类开发路径决策表）

| 开发路径 | 适用场景 | 交付结构 | 关键说明 |
| --- | --- | --- | --- |
| 功能 / 社区插件 | 同步、图床、导出、AI 面板、宿主 UI 扩展等交互功能 | 独立仓库 + `manifest.json` + `entry.js`（内置 `wazero` + `quickjs-ng` 沙盒；重计算可用 `entry.wasm`） | 插件入口无需用户预装外部运行时（仅在显式调用 `host.exec.run` 时依赖宿主机器上的白名单程序）；加 `blockmd-plugin` Topic 参与自动采集 |
| 离线文件查看器扩展 | 为自定义格式（如 `.csv`、`.epub`、`.drawio`）提供按标签页隔离的查看/编辑页 | 独立仓库 + `manifest.json`（`contributes.file_viewers`）+ `web/*.html` / `web/*.js` | 零后台子进程，只读模式零权限（`editable: true` 需 `"notes:write"` 或 `"system:fs"`）；自动接入应用内标签页、默认格式图标与系统「打开方式」，详见 [宿主界面扩展](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| 纯语法高亮语言扩展 | 为小众语言提供代码块与源码编辑器高亮 | 独立仓库 + `manifest.json`（`category: "language"`）+ `grammars/*.json` | 零子进程、零权限，安装自动启用，详见 [语言扩展](https://docs.block.cooool.top/zh/plugins/languages) |
| `blockmd-plugins/*` 官方认证 | 官方维护且在 `store/verified.json` 1:1 绑定的插件 | 独立仓库 + `manifest.json` + 入口、文件查看器或语法 | 强制要求中英双语 `README` 与 `locale="en"` 英文界面门禁 |

### 1.2 开发前必须规避的 8 条红线

1. **禁向主仓提 PR 或写进主仓 `plugins/`**：外部插件一律独立建仓发布。
2. **禁自绘启停开关、卸载按钮或越界直写宿主 UI**：设置页与常规扩展优先声明 `UIPage` JSON，启停开关、顶栏控制与卸载菜单由宿主托管（见下文「原生设置挂载、商店展示与 README 渲染」）；确需自定义交互画布或自定义文件格式查看器时，仅可使用 `contributes.stages` 或 `contributes.file_viewers` 声明的离线 `block-plugin://` WebView（禁止加载外网资源，详见 [宿主界面扩展](https://docs.block.cooool.top/zh/plugins/ui-contributions)）。
3. **严禁静态文案出现任何 Emoji**：违规直接拒载；图标仅用 `manifest.icon` 双色 SVG，`view_box` 为 `"0 0 24 24"`，`stroke_paths` 至少 1 条（见下文「进程通信、环境变量与强制校验细则」与 [清单与权限](https://docs.block.cooool.top/zh/plugins/manifest) 的「字段约束」）。
4. **严禁编造未定义字段或非法键值**：`manifest.json`（`<= 256 KiB` 禁重复键）与 `UIPage` 启用 `DisallowUnknownFields`；`id` 须匹配 `^[a-z0-9][a-z0-9-]{1,47}$` 且不得为 `block-diagnostics`；`surfaces` 仅允许 `["settings_page"]` 或空数组；`category` 选 5 个展示分类之一，纯语言扩展必填 `"language"`，禁用已停用的 `sync` / `publish`（见 [清单与权限](https://docs.block.cooool.top/zh/plugins/manifest) 的「字段约束」）。
5. **交互式插件必须使用内置沙盒**。入口字段见 [清单与权限](https://docs.block.cooool.top/zh/plugins/manifest) 的「字段约束」。`stdout` 仅输出按行分隔的 JSON-RPC 2.0，日志写入 `stderr` 并即时刷新；`entry.js` 按 ES module 加载且 `serve` / `callHost` 为同步接口（不得传入返回 Promise 的 `async` 回调）。
6. **读写数据通过宿主 RPC 访问授权路径**：沙盒自身仅挂载只读 `/plugin` 与 `/runtime`，无法直接打开宿主机绝对路径；状态持久化使用 `host.storage.*`，读写 `data_dir`、`downloads_dir`、笔记本或授权目录使用 `host.fs.*` 与 `host.notes.*`。可用环境变量见下文「进程通信、环境变量与强制校验细则」。
7. **禁过度申请权限、禁忽略关闭信号**：仅按需声明 5 类 15 项敏感权限，移除非必需的默认放行权限（`block_decorators`、`themes`、`stages` 仍需显式声明对应 `ui:*` 权限，删权限时同步删对应 `permission_reasons`），敏感权限建议填 `permission_reasons`；收到 `plugin.shutdown` 须在 2s 内退出且不再调 `host.*`（见 [清单与权限](https://docs.block.cooool.top/zh/plugins/manifest) 的「字段约束」与下文「超时与体积上限」）。
8. **禁让初始页按钮在空/默认配置下崩溃或执行破坏性操作**：`block-plugin-check` 会以无参与默认值渲染、逐项切换选项并调用初始页全部 `header_actions` 与顶层 `actions`，且忽略 `visible_when`；配置未齐时应安全返回 `{"ok": false, "status": "..."}`（见 [检查与上架](https://docs.block.cooool.top/zh/plugins/check-and-store) 的「本地协议检查命令」）。

### 1.3 标准开发步骤（标「不可跳过」的严禁省略）

1. **【不可跳过】按路径通读对应规范再写代码**：交互式插件读 [清单与权限](https://docs.block.cooool.top/zh/plugins/manifest) + [协议、UI 与骨架](https://docs.block.cooool.top/zh/plugins/protocol-and-ui)（按需检索 [宿主方法总表](https://docs.block.cooool.top/zh/plugins/protocol-and-ui#宿主方法总表)，涉及顶栏/侧栏/状态栏/命令/内置设置再读 [宿主界面扩展](https://docs.block.cooool.top/zh/plugins/ui-contributions)）；纯语言扩展读 [清单与权限](https://docs.block.cooool.top/zh/plugins/manifest) + [语言扩展](https://docs.block.cooool.top/zh/plugins/languages)。
2. **创建独立仓库结构与清单**：根目录放 `manifest.json` 与 `README.md`（官方或双语插件同步放纯英文 `README.en.md`）。
3. **实现核心逻辑与声明式界面**：交互式插件从 [协议、UI 与骨架](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) 的「`entry.js` + `/runtime/block-sdk.js` 通信骨架」起步实现 `initialize` / `render` / `action` / `shutdown`（及所需 `command` / `event`）；纯语言扩展仅写 `manifest.json` 与 `grammars/*.json`。
4. **【不可跳过】按 `1.4` 逐项完成开发后验收**：静态自查 → `block-plugin-check` `[PASS]` → Block 桌面端实机加载验收，**禁止跳过**直接发版；本地有条件时必须亲自跑完第 1–3 步，若缺少 Go 工具链或桌面端环境，须跑完第 1 步并如实交接未测项，**严禁**伪造通过。
5. **【发布时不可跳过】独立仓打 Topic 与发正式 Release**：推送到公开/非 Fork/未归档仓库、核对 `manifest.repo` 一致、添加 `blockmd-plugin` Topic、发布非 Draft / 非 Prerelease 的 GitHub Release（详见 [检查与上架](https://docs.block.cooool.top/zh/plugins/check-and-store) 的「发布到应用商店（`blockmd-plugin` 自动采集）」）。

#### 在 Block 里直接开发

入口在「设置 → 应用商店」搜索框旁的代码图标「开发与安装」，菜单提供开发中的插件、**新建插件**、**打开开发文件夹**、**从链接安装…** 和 **从本地目录安装…**。

1. **准备开发文件夹**：在 `<BlockAppData>/apps-dev/<文件夹>/` 下放入插件目录（也可在菜单点**新建插件**生成含 `manifest.json` 和 `main.js` 的最小可运行插件，或点**打开开发文件夹**定位）。Block 只识别直接子目录，忽略符号链接和点开头的目录，且只读 `manifest.json`、不运行代码。
2. **首次安装**：在「开发与安装」菜单里点击该插件安装。含敏感权限时弹权限确认；交互式插件首次安装默认停用，需手动打开开关（纯语言扩展自动启用）。
3. **改代码自动重装**：安装过一次后，改代码会自动重装，并保留启停状态与 `apps-data`。若新增敏感权限，或清单里除 `name`、`summary`、`version`、`author`、`icon`、`category`、`repo`、`beta`、`permission_reasons` 以外的字段有变化（如 `network_domains`、`exec_allowlist`、`entry`、`surfaces`、`contributes`），则不自动重装，等用户在菜单里点击。
4. **冲突与换回商店版**：同 `id` 已装商店版或其他来源时不会自动替换，需在菜单点**替换**并确认。开发版不显示商店更新，也不参与一键更新；换回商店版先卸载再安装。
5. **拷贝过滤与替代入口**：拷贝时跳过 `node_modules`、`.git`、`__pycache__`、`.venv`、`.next`，开发安装不计下载数。一次性手动安装请用**从本地目录安装…**（不自动重装）或**从链接安装…**（`owner/repo` 与压缩包 URL）。

### 1.4 开发完成后一步步检查清单（按顺序执行，全部通过才算完成）

**第 1 步：静态与打包自查（无需 Block 源码，必做）**

- [ ] `manifest.json` 为单个合法 JSON 对象（`<= 256 KiB`、无重复键、无未定义字段），`app` 为 `"blockmd"`、`id` 匹配 `^[a-z0-9][a-z0-9-]{1,47}$` 且非 `block-diagnostics`、`category` 合法、`surfaces` 仅 `["settings_page"]` 或 `[]`、`icon` 为 `"0 0 24 24"` 且至少含 1 条 `stroke_paths`。
- [ ] 全量静态文案（`manifest.json` 与 `UIPage` 静态字段）扫描 0 Emoji。
- [ ] 仅声明用到的 5 类敏感权限并为敏感权限填写 `permission_reasons`，已移除 `storage` / `ui:*` / `system:notify` / `system:badge` 等默认放行冗余权限。
- [ ] 交互式插件的入口采用 `entry.js` 或 `entry.wasm`，路径无符号链接或越界。`stdout` 输出按行分隔的 JSON-RPC 2.0，日志写入 `stderr` 并即时刷新。读写使用 `data_dir`、`downloads_dir` 与 `host.fs.*`。`host.http.request` 和 `host.exec.run` 分别受 `network_domains` 与 `exec_allowlist` 约束，包体积符合上限。
- [ ] 根目录已放置 `README.md`（官方或双语插件同步提供纯英文 `README.en.md` 且配图路径各自有效）。

**第 2 步：自动协议检查（`block-plugin-check`，有 Block 源码或克隆后必跑）**

- [ ] 无本地源码时先浅克隆主仓，再运行协议检查（官方仓库或需双语门禁时追加 `-bilingual`）：
  ```bash
  git clone --depth 1 https://github.com/eachann1024/block.git /tmp/block
  CGO_ENABLED=0 go -C /tmp/block run ./cmd/block-plugin-check /绝对路径/到你的插件目录
  # 双语门禁（blockmd-plugins/* 自动开启，社区插件可按需追加）：
  CGO_ENABLED=0 go -C /tmp/block run ./cmd/block-plugin-check -bilingual /绝对路径/到你的插件目录
  ```
- [ ] 退出码为 `0` 且终端输出 `[PASS] Plugin "<id>" passed all Block App Store checks.`，并清理可消除的 `[WARN]`。
- **环境退路规则**：若当前 AI 运行环境缺少 Go 工具链（第 2 步）或未安装 Block 桌面端（第 3 步），**禁止跳过声称已通过或伪造验收结果**，必须在最终汇报中显式标出未执行的步骤与待用户本机执行的精确命令。

**第 3 步：Block 桌面端实机验收（必做，覆盖 CLI 未测边界）**

- [ ] 在桌面端通过「设置 → 应用商店」搜索框旁的「开发与安装」（开发文件夹或「从本地目录安装…」）安装，核对敏感权限确认卡片文案与范围。
- [ ] 验证生命周期：交互式插件首次安装默认停用、手动拨动 Pluck Switch 后正常启动；纯语言扩展首次安装自动启用。
- [ ] 覆盖 CLI 未测边界：`plugin.command`、宿主扩展点（顶栏/侧栏/状态栏/命令面板/菜单）、浅深色主题、`zh`/`en` 语言切换、多笔记本切换、保存/删除事件、编辑器脏状态写保护、详情页 `README` 渲染与媒体展示。
- [ ] 验证重新加载、停用与卸载均能正常回收沙盒。

**第 4 步：发布前与上架后复核（公开发布时必做）**

- [ ] GitHub 仓库已设为公开、非 Fork、未归档，已添加 `blockmd-plugin` Topic，且 `manifest.repo` 与 `owner/repo` 一致。
- [ ] 已发布非 Draft / 非 Prerelease 的正式 Release，包内根目录（或单层顶层目录）含 `manifest.json` 且版本号与 Release 一致。
- [ ] 在桌面端通过「开发与安装 → 从链接安装…」使用 `owner/repo` 实测远端安装流程通过。

---

## 2. 架构与宿主硬边界

### 2.1 进程通信、环境变量与强制校验细则

- **内置沙盒**：宿主使用 `wazero` 运行 WASI Preview 1 模块（线性内存上限 512 页 / 32 MiB），仅以只读方式向沙盒挂载 `/plugin`（插件目录）与 `/runtime`（内置 SDK），不直接挂载宿主机目录。
  - **`entry.js`**：由内置 `quickjs-ng` 以 ES module 加载（默认堆上限 16 MiB、栈上限 1 MiB），自动注入 `/runtime/block-sdk.js`；SDK 的 `serve` 与 `callHost` 均为同步接口（请勿传入返回 Promise 的 `async` 处理函数，否则 Promise 对象会直接进入 JSON 序列化）。
  - **`entry.wasm`**：直接获得 WASI Preview 1 环境，需自行通过 `stdin` / `stdout` 读写按行分隔的 UTF-8 JSON-RPC 2.0。
  - 宿主保留 `stderr` 末尾最多 64 KiB 用于调试。切换笔记本或语言时，宿主会按需在下次调用按新上下文重新初始化沙盒（当前打开的表面以及部分外观/界面类插件会立即重渲染或预热）。
- **环境变量白名单**包含 `BLOCK_PLUGIN_ID`、`BLOCK_DATA_DIR`、`BLOCKMD_PLUGIN_ID`、`BLOCKMD_DATA_DIR` 和 `BLOCKMD_DOWNLOADS_DIR`。注意：这些值均为宿主机绝对路径，沙盒内无法直接用本地文件 API 打开，应作为参数传给 `host.fs.*` 或用于日志与路径拼接。
- **两项强制校验规则（违规直接拒绝加载）**：
  1. **禁止 Emoji**：`manifest.json` 的 `name`、`author`、`summary`、`permission_reasons`、`contributes` 静态文案，以及 `UIPage` 的静态界面文案（`page.title`、`card.title`、控件 `label`、按钮 `label`、`placeholder`、`empty_text`、`kv.rows[].label`、`metrics[].label`、`checklist.options[].badge`、`treemap` 瓦片 `label`/`detail` 与 `summary.total_label`、`preview.badge`/`cards[].badge`）**严禁包含 Emoji**（覆盖标准与扩展 Emoji 区块、变体选择符 `U+FE00–U+FE0F`、区域指示符/标签序列、ZWJ/键帽组合及常见 Emoji 符号如 `⭐`/`⌚`/`‼` 等），图标仅通过 `manifest.icon` 双色 SVG 路径定义。用户笔记内容、路径等动态字段（如 `page.status`、`card.meta`、`options[].label`/`detail`、`kv.rows[].value`、`metrics[].value`、`preview` 标题与正文、`log_list.entries`）放行用户原有字符，但插件自写文案仍应避免 Emoji。
  2. **严格 JSON 解码**：`manifest.json`（上限 256 KiB，须为单个 JSON 对象，且禁止重复键）与 `UIPage` 启用 `DisallowUnknownFields`，**严禁出现未定义字段名**（外层 JSON-RPC 包与 `host.*` 参数使用普通解码；`UIItem` 为共享结构，已知字段仅在消费它的 `kind` 上生效）。

### 2.2 超时与体积上限

- **运行超时与终止**
  - 首载 15s 和编辑预览 8s 在取得插件 RPC 锁后起算。定时轮询 5s 包含锁等待。各自的预算由初始化和渲染共享。
  - `plugin.command` 单次有 30s，含锁等待与按需初始化。`events:workspace`（`note.opened`、`theme.changed`、`locale.changed`）单次有 5s，只投递给已启动的沙盒。
  - 页面按钮触发的 `plugin.action` 排队阶段可取消，获得插件 RPC 锁后起算 120s 预算（包含按需初始化与动作前表单补刷，顶栏运行胶囊提供 `■` 取消按钮）；由通知横幅触发的 `surface: "toast"` 动作另走 30s 预算（含锁等待）。
  - 保存和删除事件在取得插件 RPC 锁后共享 45s。声明 `network` 或 `system:fs` 的插件分别有 15s 初始化预算和 120s 事件预算。系统事件取得锁后有 15s 初始化预算，事件本身有 45s。声明 `network`、`system:fs` 或 `system:exec` 的插件有 120s 事件预算。
  - 宿主回写 `host.*` 响应的 5s 超时在宿主方法执行完成后起算。
  - `plugin.shutdown` 有 2s 正常退出时间。超时后宿主终止沙盒，再等待最多 1s 回收。
  - 本地校验器 `block-plugin-check` 为 `plugin.initialize` 单独执行与桌面一致的 15s 预算，单语言整轮总超时 20s。
- **体积与打包上限（区分宿主上限与沙盒内存）**：
  - 插件发往宿主（`stdout`）的单行 JSON-RPC 扫描上限 **98 MiB**（覆盖 16 MiB 笔记在最坏 6× JSON 转义下的体积与 RPC 信封；宿主发往插件 `stdin` 无此扫描上限）。
  - 同时在途 `host.*` 请求上限 **8** 个（超出将中止插件沙盒；不含无 `id` 的 `host.action.progress` 通知，但带 `id` 的进度请求仍计入槽位）。
  - 私有存储 `state.json` 序列化上限 **8 MiB**。
  - 笔记读取与 `host.notes.write` 单文件上限 **16 MiB**；`host.editor.insert` 单次插入文本上限 **4 MiB**。
  - `host.fs.read`/`write` 与 `host.http.request` 的 64 MiB 上限是宿主侧限额；默认 `entry.js` 的 QuickJS 堆上限为 **16 MiB**（且需同时容纳 JSON 与 Base64 编码副本），大文件传输应优先使用宿主侧流式接口（`host.fs.copy`、`host.http.request` 的 `body_file_path` / `save_to_path`）而非一次性读入 JS 内存。
  - 安装归档下载 <= **64 MiB**、单文件 <= **32 MiB**、解包或本地目录复制总计 <= **256 MiB**（tar 解压流 <= **320 MiB**）、路径/条目数 <= **8192**（含推导父目录）、单路径 <= 1024 字节且 `< 32` 级目录、禁止 `\` 与 `:`、仅允许普通文件与目录（不支持符号链接）。

### 2.3 原生设置挂载、商店展示与 README 渲染

- **侧栏与顶栏控制**：声明了 `settings_page` 的已安装插件统一收拢在「设置」左侧导航栏「已安装」分组下（位于「应用商店」之下），带运行状态指示点；未声明独立设置页的插件（如语言扩展、主题类）不占用侧栏设置页，点击应用商店整张卡片进入详情页即可直接卸载。插件设置页头部与设置窗口标题栏统一采用 Ocean Paper 拨弦开关（Pluck Switch / `PluckDivider`）作为主控开关，并自动提供单行合并状态位、主操作位/实时进度胶囊与「⋯」更多菜单（含次要操作、查看说明/应用商店、重新加载与卸载），插件无需自行绘制启用开关或卸载按钮。
- **分类、筛选与搜索**：应用商店固定提供 5 个分类标签（外观 / 编辑 / 整理 / AI / 工具），代码高亮扩展仅在搜索或已安装时可见，支持按安装状态（全部 / 已安装 / 未安装）与来源筛选，支持中英文名称与摘要联合模糊搜索并高亮命中字符；目录拉取在主源不可达时自动回退 jsDelivr CDN。
- **三级信任标识**：应用商店按来源区分三类状态——`Block 官方`（`blockmd-plugins/*` 且在 `verified.json` 1:1 绑定，展示官方徽章）、`已审核`（`eachann1024/*` 信任作者源）、`社区`（其余仓库，展示中性徽章，说明由第三方开发者维护、非 Block 出品）。安装请求敏感权限的插件前，会弹窗逐项列出权限及其可能造成的效果示例。
- **权限胶囊悬停说明**：商店详情页在元信息行下方以胶囊形式展示该插件申请的 5 类敏感权限（免声明能力与静默事件订阅不展示），鼠标悬停每个权限胶囊时弹出结构化信息卡片：若插件在 `manifest.permission_reasons` 中填写了自定义缘由，优先展示该插件的具体用途并附带系统权限范围说明；未填写时自动展示系统内置的双语权限说明。
- **详情页 README 渲染**：点击卡片在商店内以无嵌套滚动的只读编辑器直排渲染插件说明文档（中文优先，正文上限 512 KiB UTF-8），支持 GitHub 风格 `<picture>` 深浅色自适应图：
  - 本地已安装包按语言查根目录普通文件（不区分大小写）：中文依次查 `README.zh.md` → `README.md` → `README.markdown` → `README.txt` → `README`；英文依次查 `README.en.md` → `README.en.markdown` → `README.en.txt` → `README.md` → `README.markdown` → `README.txt` → `README`。
  - 本地缺失、为空或读取失败且存在有效仓库时优先回退 GitHub API（英文先查 `contents/README.en.md`，404 时再回退 `/readme`；中文直接查 `/readme`），当 GitHub API 不可达或限流时自动回退 jsDelivr CDN（`README.en.md` / `README.md`）；切换界面语言或完成安装/更新时自动刷新详情页说明。
  - 详情页支持相对路径图片、SVG、GIF（超动画预算可降为静态）与受限视频（最多 24 项媒体，其中视频最多 2 项，单张图片 <= 6 MiB，单个视频 <= 24 MiB）。

### 2.4 安装路径、安全替换、深度链接与保留 ID

- **存储路径**
  - 安装路径：`<BlockAppData>/apps/<plugin-id>/`
  - 开发文件夹：`<BlockAppData>/apps-dev/<文件夹>/`（只识别直接子目录，忽略符号链接和点开头目录；拷贝时跳过 `node_modules`、`.git`、`__pycache__`、`.venv`、`.next`）
  - 私有存储：`<BlockAppData>/apps-data/<plugin-id>/state.json`（停用状态与目录缓存位于 `<BlockAppData>/apps-cache/`）
- **生命周期与安全替换**：新安装的交互式插件默认停用，用户手动启用后才会启动；纯声明式语言扩展首次安装自动启用；同 `id` 升级保留原有启用状态。手动安装同 `id` 不要求版本递增。
  - 首次安装请求敏感权限（笔记与编辑、系统凭据、剪贴板、系统文件与外部操作、网络访问）的插件，或更新时新增敏感权限，宿主会先弹出权限确认卡片，用户点击确认后才落盘；「全部更新」会先更新无新增敏感权限的插件，将新增敏感权限的更新留待用户逐项确认。宿主校验候选包与现有包清单、关闭旧沙盒，再通过两步目录重命名配合 `.previous` 备份完成可恢复替换；非交互接口默认拒绝跨来源、旧包无来源记录或新增权限的替换。桌面卸载移除插件程序，并保留私有配置供重新安装。
- **外部深度链接（`block://`、`blockmd://` 的 `store` / `install`）**：按 `repo` → `url` → `id` 顺序取**第一个非空**查询参数，仅用该单一值匹配当前目录中的 `id`、`repo` 或精确 `download_url`（未命中时不会回退尝试后续参数，直接停留在商店列表），不自动安装，也不能安装开发文件夹里的插件。
- **保留 ID**：`block-diagnostics` 对应 Block 内置「性能与占用」窗口，宿主拒绝安装与启用该 ID、设置侧栏不挂载，远程采集器、缓存合并与离线内置索引回退均会过滤该 ID。

### 2.5 运行时变更与旧版插件迁移说明

Block 在 `v1.0.947` 引入内置沙盒入口（`entry.js` / `entry.wasm`），并在 `v1.0.954` 停止支持外部进程入口（`entry.command`）。这一调整将交互式插件的运行环境统一收敛到内置 `wazero` / `quickjs-ng` 沙盒与受控宿主 RPC 上，减少用户环境对 Python 等外部解释器的依赖，并使文件、网络和外部命令权限边界在宿主层统一执行。

- **新安装与校验行为**：新安装、重新导入与 `block-plugin-check` 均会拒绝任何包含 `entry.command` 字段的清单（包括 `"command": null` 或同时声明 `entry.js` 与 `entry.command` 的包）。
- **已安装旧插件的用户侧表现**：升级到新版 Block 后，本机已存在且仅声明 `entry.command`（不含 `js`/`wasm` 且其余清单字段通过兼容校验；已停用包跳过收紧后的 `exec_allowlist` 规则以保证可识别）的旧安装会保留在列表与侧栏中，状态标记为「需要更新 / Update required」：
  - 宿主强制暂停其运行，禁止手动启用并隐藏设置页标题栏开关；
  - `<BlockAppData>/apps-data/<plugin-id>/` 下的私有配置与启停偏好保持不变；
  - 当商店目录提供有效下载地址且版本严格更高（按 SemVer 比较）时，用户可直接点击原有「更新」按钮原地升级到新版沙盒包；也可通过「开发与安装」里的「从本地目录安装…」或「从链接安装…」手动覆盖安装同 `id` 的新版包。
- **开发者迁移清单**：
  1. 保持 `manifest.id` 不变并发布严格更高的 `manifest.version`，确保用户可从商店原地更新并沿用既有配置。
  2. 将 `entry.command` 改为 `entry.js`（由内置 `quickjs-ng` 按 ES module 加载，使用 `/runtime/block-sdk.js` 的同步 `serve` / `callHost`）或 `entry.wasm`（WASI Preview 1，自行处理 stdio JSON-RPC）。
  3. 将原脚本直接访问宿主机文件、发起网络请求或启动子进程的逻辑，逐项迁移至 `host.fs.*`（`system:fs`）、`host.http.request`（`network` + `network_domains`）与 `host.exec.run`（`system:exec` + `exec_allowlist`）。
  4. 核对新增敏感权限及 `permission_reasons`；若插件使用 `host.secrets.*`，需注意宿主按安装来源隔离凭据，正式发布应保持同一商店来源。

---

## 3. 目录结构与 `manifest.json` 规范

插件根目录至少包含 `manifest.json` 与入口程序（纯声明式语言扩展插件可省略入口程序并改放 `grammars/*.json`；纯离线文件查看器插件可省略入口程序并改放 `web/*.html` + `contributes.file_viewers`）；官方插件（`blockmd-plugins/*`）**必须**同时提供 `README.md`（中文）与 `README.en.md`（英文），交互式插件须完整支持 `locale="en"` 英文界面，社区插件也建议一并提供：

```text
example-sync/
├── manifest.json
├── README.md
├── README.en.md
└── main.js
```

### `manifest.json` 完整示例（请替换为你自己的 `id` 与 `repo`，严禁多写未知字段）

```json
{
  "app": "blockmd",
  "schema_version": 1,
  "id": "example-sync",
  "category": "tools",
  "name": {
    "zh": "示例同步",
    "en": "Example Sync"
  },
  "version": "1.0.0",
  "author": "Your Name",
  "repo": "your-org/example-sync",
  "summary": {
    "zh": "把笔记同步到网盘或 Git 仓库，换设备也能接着看。",
    "en": "Sync your notes to WebDAV or Git so they stay up to date across devices."
  },
  "entry": {
    "js": "main.js"
  },
  "permissions": [
    "notes:read",
    "notes:write",
    "network",
    "events:note_saved"
  ],
  "network_domains": [
    "dav.example.com"
  ],
  "permission_reasons": {
    "notes:read": {
      "zh": "查看已选笔记本里哪些笔记有改动，准备同步。",
      "en": "Check which notes in selected notebooks have changed for syncing."
    },
    "notes:write": {
      "zh": "把其他设备同步过来的新内容存进本地笔记本。",
      "en": "Save updated notes synced from other devices into your local notebooks."
    },
    "network": {
      "zh": "连接你设置的网盘或 Git 仓库，上传和拉取笔记。",
      "en": "Connect to your WebDAV server or Git repository to send and fetch notes."
    }
  },
  "surfaces": [
    "settings_page"
  ],
  "icon": {
    "view_box": "0 0 24 24",
    "fill_paths": ["M12 4a8 8 0 1 0 0 16 8 8 0 0 0 0-16Z"],
    "stroke_paths": ["M7.5 10.5A5 5 0 0 1 16.2 8.5", "M16.5 13.5A5 5 0 0 1 7.8 15.5"],
    "accent_paths": ["M16.5 5.8V8.8H13.5", "M7.5 18.2V15.2H10.5"]
  }
}
```

### 字段约束

#### 必填与核心架构字段
- `app`：必填固定字符串 **`"blockmd"`**（用于插件生态识别与自动采集验真）。
- `schema_version`：必填固定整数 `1`。
- `id`：必填，匹配正则 `^[a-z0-9][a-z0-9-]{1,47}$`（不可使用保留 ID `block-diagnostics`）。
- `version`：必填，须同时满足正则 `^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$` 与标准 SemVer 合法性（`golang.org/x/mod/semver`，与商店更新比较共用同一规则；如 `"1.0.0"`、`"1.0.0-beta.1"`，不支持 `+build` 元数据、禁止前导零与空预发布段如 `2.0.0-..`）。
- `name`：`zh` 与 `en` 均必填非空，禁止含 Emoji。
- `author`：必填非空字符串，禁止含 Emoji。
- `summary`：`zh`（<= 80 个 Unicode 字符）与 `en`（<= 140 个 Unicode 字符）均必填，禁止含 Emoji。
  - **插件介绍写作原则**（适用于 `summary`、`permission_reasons` 与 `README`）：面向普通用户说大白话，聚焦能解决什么问题，可类比常见应用（如 Obsidian、Bear）。
  - **禁止写入**内部实现细节（依赖版本、接口名、文件格式细节）与防御性免责声明。
- `category`：可选字符串（声明 `contributes.languages` 时**必填 `"language"`**）。分类只看插件作用在哪里，应用商店按以下 5 个分类与顺序展示标签：
  1. `"appearance"`：外观 / Appearance（改的是界面长什么样：主题、字体、图标、界面布局）
  2. `"edit"`：编辑 / Editing（改的是一篇笔记里面：语法扩展、模板、图片、公式、图表）
  3. `"organize"`：整理 / Organize（管的是笔记和笔记之间：标签、互链、搜索、大纲、归档）
  4. `"ai"`：AI / AI（靠模型完成：润色、总结、问答、生成）
  5. `"tools"`：工具 / Tools（干的是笔记之外的事：同步备份、导入导出、发布分享、系统集成、外部服务）
  - 另有一个不显示标签的值：`"language"`（代码高亮 / Code Highlighting，平时不在列表中出现，仅在搜索或已安装时可见）。
  - **怎么选**：按插件最主要的用途，依次问「靠 AI 模型完成？→ `ai`」「改界面长什么样？→ `appearance`」「改一篇笔记里面？→ `edit`」「管笔记和笔记之间？→ `organize`」，第一个答「是」的就是分类，都不是则选 `tools`。例：AI 润色归 `ai`，图床上传归 `edit`，同步归 `tools`。
  - **谁说了算**：插件出现在哪个标签只由本字段决定，商店与宿主不做人工改判；要换分类，改 `category` 后发布新版本，商店索引下一轮采集即生效。
  - 已停用的 `"sync"` 与 `"publish"` 仍可通过校验，但统一归入 `"tools"`；新插件不要再使用。
  - **未填与校验**：未填 `category` 时默认归入 `"tools"`。`block-plugin-check` 对未填或使用停用值的插件输出 `[WARN]`；**官方插件（`blockmd-plugins/*` 或 `verified.json` 认证）必须显式填写当前分类**，否则检查失败且商店采集拒收。商店索引会自动同步 `category` 与 `file_extensions`。
- 纯声明式插件可省略 `entry`：（1）语言扩展（`category: "language"`、`permissions: []` 且仅声明 `contributes.languages`）；或（2）纯离线文件查看器插件（`surfaces: []`、仅声明 `contributes.file_viewers` 及可选 `contributes.languages`，只读时 `permissions: []`，`editable: true` 时可仅声明 `"notes:write"` 或 `"system:fs"`）。交互式插件必须且只能指定以下一个入口（不再接受 `entry.command`，包括 `"command": null`）；入口须为插件目录内的相对路径，禁止首尾空白、禁止路径中出现**任意 `..` 子串**（例如 `build..prod.js` 也会被拒）、禁止 `\`、`:` 与符号链接。清单阶段校验路径格式，安装阶段校验普通文件与体积上限，运行阶段执行 Wasm 编译或 JS 加载：
  - `entry.js`：指向 `.js` 或 `.mjs`，由内置 `quickjs-ng` 沙盒按 ES module 执行并自动注入 `/runtime/block-sdk.js`。
  - `entry.wasm`：指向 `.wasm` WASI Preview 1 模块（线性内存上限 32 MiB），适合重计算。
- `surfaces`：可选数组；需要独立设置页时声明 `["settings_page"]`（其余设置分区、侧边面板、弹窗表面通过 `contributes` 自动派生，详见 [宿主界面扩展](https://docs.block.cooool.top/zh/plugins/ui-contributions) 的「多表面（Surfaces）渲染与状态隔离」）。语言扩展、主题/外观等无需独立设置页的插件可省略或为空数组 `[]`，安装后不占用侧栏设置页，直接在应用商店详情页管理与卸载。
- `permissions`：可选数组（按需声明），不可重复。有效权限共 **30 项**（5 类 15 项敏感权限 + 3 项静默事件 + 12 项默认放行），按是否涉及用户数据或外部系统分为三层：
  - **5 类敏感权限（需用户安装/更新确认，共 15 项）**：仅当插件用到以下能力时才需声明；首次安装或更新新增其中任一项时，宿主会弹出确认卡片请用户点头：
    1. **笔记与编辑**：`"notes:read"`（列举、读取与打开笔记及性能快照）、`"notes:write"`（写入笔记及按版本号移入回收站）、`"notes:path"`（在 `plugin.command` 的 `context.file` 中接收本机绝对路径，不读内容）、`"editor:read"`（读取编辑器选区）、`"editor:write"`（向编辑器插入/替换内容）
    2. **系统凭据**：`"system:secrets"`（读写系统钥匙串/凭据管理器中该插件隔离的凭据）
    3. **剪贴板**：`"system:clipboard_read"`（读取系统剪贴板）、`"system:clipboard_write"`（写入系统剪贴板）
    4. **系统文件与外部操作**：`"system:trash"`（经原生确认框移入回收站）、`"system:open"`（打开网页链接或在文件管理器定位笔记本、下载目录及已授权路径中的文件）、`"system:dialogs"`（打开系统文件、文件夹或保存位置选择框）、`"system:fs"`（在 `data_dir`、`downloads_dir`、已知笔记本及用户明确授权路径内调用 `host.fs.*`）、`"system:exec"`（通过 `host.exec.run` 无 Shell 运行 `exec_allowlist` 白名单程序）、`"ai:complete"`（通过 `host.ai.*` 调用已配置 AI 模型或打开 AI 面板）
    5. **网络访问**：`"network"`（调用 `host.http.request` 的强制权限；可配合 `network_domains` 进一步限定允许访问的目标主机）
    - 系统集成与 `host.fs.*` / `host.http.request` / `host.exec.run` / `host.ai.*` 细则见 [协议、UI 与骨架](https://docs.block.cooool.top/zh/plugins/protocol-and-ui)。
  - **静默事件订阅（按需声明，不弹窗确认，共 3 项）**：仅作为事件订阅开关，不会触发安装/更新权限弹窗：
    - `"events:note_saved"`：订阅笔记保存事件（`plugin.event`）
    - `"events:system"`：订阅系统唤醒、网络变化、焦点事件、笔记本改名/移除生命周期事件（`notebook.renamed` / `notebook.removed`，须同时具备笔记读取/写入/保存事件权限之一）及 `host.scheduler.*` 后台定时任务
    - `"events:workspace"`：订阅工作区 `note.opened` / `theme.changed` / `locale.changed` 事件（仅投递给已启动的沙盒）
  - **默认放行权限（共 12 项）**：插件私有存储 `"storage"`、9 项 `"ui:*"` 界面权限（`"ui:titlebar"`、`"ui:settings"`、`"ui:commands"`、`"ui:panels"`、`"ui:status"`、`"ui:notify"`、`"ui:sidebar"`、`"ui:appearance"`、`"ui:menubar"`）和系统的 `"system:notify"`、`"system:badge"`。部分扩展需要显式声明权限。`block_decorators` 需要 `"ui:appearance"` 或 `"editor:write"`，`themes` 需要 `"ui:appearance"`，`stages` 需要 `"ui:appearance"`、`"ui:commands"` 或 `"ui:panels"`。`contributes.ignored_dirs` 和 `host.sidebar.*_ignored_dirs` 都需要显式声明 `"ui:sidebar"`，安装和更新时无须确认。删除冗余权限时，同步删除 `permission_reasons` 中对应的键。纯声明式语言扩展的 `permissions` 必须为空数组。
- `network_domains`：可选字符串数组（最多 64 项、不区分大小写去重），限制 `host.http.request` 目标主机与重定向目标：支持精确主机（`"api.example.com"`，允许任意端口）、显式端口形式（`"127.0.0.1:8080"`，匹配 URL 中显式填写的端口）或单前缀通配（`"*.example.com"`，仅匹配子域而不含裸域），禁止协议前缀、路径与空白。无论是否配置本字段，运行时都会拦截未指定地址、链路本地与 `0.0.0.0/8`；配置本字段后，普通域名若解析到私网或回环 IP 同样会被拒绝（显式 IP 字面量与 `localhost` / `*.localhost` 除外）。
- `exec_allowlist`：可选字符串数组（最多 8 项、区分大小写去重与运行时匹配）。`host.exec.run` 仅允许从宿主 `PATH` 启动列表内的裸程序名（如 `"git"` 或 `"rclone"`）。程序名须匹配 `^[a-zA-Z0-9._-]+$`，禁止 `.`、`..`、路径分隔符以及以下禁用名单（剥离 `.exe` / `.cmd` / `.bat` / `.com` 后按小写比对）：`sh`、`bash`、`zsh`、`dash`、`fish`、`cmd`、`powershell`、`pwsh`、`python`、`pythonw`、`py`、`pyw`、`node`、`perl`、`ruby`、`osascript`，以及匹配 `^(pythonw?|pyw?)[0-9]+(\.[0-9]+)*$` 的版本化 Python 解释器名称。
- `contributes`：可选对象，向宿主顶栏、内置设置标签页、命令面板/快捷键、菜单、侧边面板、状态栏、弹窗、按标签页隔离的离线文件查看器（`file_viewers`）或声明式语言语法（`languages`）注入扩展贡献，详见 [宿主界面扩展](https://docs.block.cooool.top/zh/plugins/ui-contributions) 与 [语言扩展](https://docs.block.cooool.top/zh/plugins/languages)。
  - `contributes.ignored_dirs` 接受目录名字符串数组，例如 `[".generated"]`。格式与生效范围见 [宿主界面扩展](https://docs.block.cooool.top/zh/plugins/ui-contributions)。
- `icon`：Ocean Paper 双色矢量图标，`view_box` 固定为 `"0 0 24 24"`，`stroke_paths` 至少含 1 条合法 SVG `d` 路径，`fill_paths` 与 `accent_paths` 可选。商店可选 SVG 见 [应用商店](https://docs.block.cooool.top/zh/plugins/check-and-store)。

#### 低频可选字段
- `repo`：可选，GitHub 仓库标识 `"owner/repo"`（匹配 `^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`）。上架应用商店时若填写，必须与实际 GitHub 仓库一致（不区分大小写）。
- `permission_reasons`：**可选对象**（`map<Permission, LocalizedText>`，非必填；推荐为敏感权限填写以帮助用户在安装或更新确认时理解用途）：
  - 每个键必须是合法权限枚举，且**必须已声明在 `manifest.permissions` 中**（不可为未申请的权限填写缘由）。
  - 每项须提供 `zh` 或 `en` 至少其一非空文本（启用双语门禁的官方或 `-bilingual` 插件必须同时提供纯英文 `en`），长度限制 `zh <= 80` 个 Unicode 字符、`en <= 140` 个 Unicode 字符，**严禁包含 Emoji**。
  - **展示规则**：在安装/更新权限确认卡片以及应用商店详情页权限胶囊中，仅展示上述 5 类敏感权限；若填写了自定义缘由，优先显示该插件的具体用途，未填写时宿主自动展示内置的双语权限说明。商店采集器会将 `permission_reasons` 同步写入 `store-index.json`。
- `beta`：可选布尔值，默认 `false`，**正式版不要写这个字段**。写了 `"beta": true` 后，应用商店、设置侧栏和插件页标题旁会显示 `Beta` 标识，商店采集器也会同步到 `store-index.json`；转正时删掉该字段即可，宿主不做硬编码。
  - **只有同时满足以下两条才标 `beta`**：
    1. 功能还在试验，交互、设置项或存储格式随时可能大改，升级后可能需要用户重新配置；
    2. 依赖的宿主能力尚未稳定，或作者明确还没完成真机验证。
  - **以下情况不标 `beta`**：功能完整且已通过 `block-plugin-check`；只是新上架、版本号小或用户少；只是使用了新增的扩展点或权限；从宿主内置功能拆出来的插件（如复制路径）；涉及用户数据、需要长期可靠的插件（如同步）——这类插件要么达到正式质量再发布，要么不发布，不能用 `beta` 兜底。

---

## 4. 双向 JSON-RPC 2.0 通信协议

所有请求与响应均为单行 UTF-8 JSON（末尾 `\n`）。

### 4.1 宿主调用插件（Host -> Plugin）

1. **`plugin.initialize`**
   - 请求 `params`：
     ```json
     {
       "plugin_id": "example-sync",
       "data_dir": "/abs/path/to/apps-data/example-sync",
       "downloads_dir": "/Users/name/Downloads",
       "notebook_root": "/abs/path/to/notebook",
       "notebooks": ["/abs/path/to/notebook", "/abs/path/to/other-notebook"],
       "locale": "zh",
       "theme": "system",
       "host_version": "1.0.958",
       "ui_capabilities": [
         "kv_tooltip", "treemap", "checklist_add_folder", "action_feedback",
         "action_progress", "note_revision", "sidebar_sections", "open_settings", "form_autosave", "button_link"
       ]
     }
     ```
     - **运行时上下文**：`notebook_root` 仅在声明 `notes:read`、`notes:write` 或 `events:note_saved` 任一权限且目标笔记本非空时传入，否则为 `""`；`notebooks` 仅在声明 `notes:read` 时填充，否则为 `[]`。切换桌面笔记本时，宿主通常在下次调用该插件且目标根目录不同（含后台 `note.saved` 事件）时关闭旧沙盒并按新 `notebook_root` 重新初始化；部分外观或界面扩展类插件会在切本时立即预热。
     - `downloads_dir`（默认 `~/Downloads`，环境变量 `BLOCKMD_DOWNLOADS_DIR`）：**凡涉及导出文件、备份归档或清理转移的目录，一律默认输出到 `downloads_dir`**（单文件直接输出到 `downloads_dir/<文件名>`，多文件收拢到一个干净文件夹内，严禁默认塞进 `apps-data` 隐藏目录或在笔记本内新建 `.trash-*` 等隐藏目录）。
     - `ui_capabilities`：渐进能力声明数组，最多包含 44 项能力键（含按配置与平台追加的键，旧宿主可能省略部分键）；完整清单见下文「兼容性与平台实现说明」。
   - 返回 `result`：`{"ready": true}`。

2. **`plugin.render`**
   - 请求 `params`：例如 `{"surface": "settings_page", "values": {"protocol": "webdav"}}`。
     - 首次打开、切换笔记本/当前笔记/笔记本列表、定时轮询及 `note.saved` 成功后刷新时省略 `values`；动作前表单补刷在存在未同步编辑时可能携带这些 `values`。
     - 用户在界面编辑控件时（离散控件约 25ms 防抖，文本输入约 220ms 防抖），`values` 仅包含用户尚未同步的改动字段。将这些字段合并到持久配置后生成预览；需要显式提交的表单由 `plugin.action` 保存。
   - 返回 `result`：包含必填 `page`（严格解码）与可选 `values`。
     - **值合并规则**：
       - 首次加载、笔记本/活动笔记/笔记本列表变化触发的重载、编辑预览刷新与动作前表单补刷都会消费 `result.values`（更新表单并清除对应字段的未同步标记）。
       - 定时轮询（`refresh_interval_ms`）与 `note.saved` 成功后的刷新忽略 `result.values`，但仍会用新 `page` 的控件默认值更新未被用户编辑的键（`!editedControls`）。
       - 编辑预览刷新中，新 `page` 的控件默认值只补全缓存里尚不存在的新键（已存在的键以用户编辑态或 `result.values` 为准）。

3. **`plugin.action`**
   - 用户点击页面按钮，或点击右上角通知横幅（`host.ui.toast` / `plugin.command`）上的操作按钮时触发（后者 `surface` 为 `"toast"`，`action_id` 为 `action.id`，`values` 为 `action.payload`）。注意：本地校验器会调用初始 `UIPage` 中的**全部** `header_actions` 与卡片顶层 `actions` 按钮（不判断 `visible_when` 与卡片折叠状态），需避免默认配置下触发非预期外部副作用。
   - **自动保存**：表单控件触发 `autosave` 时，`params` 多一个 `"trigger": "autosave"`，仍发送整份 `values`。校验器只执行按钮动作。自动保存复用 `ok`、`tone`、`status`、`page` 和 `values`。`warning` / `danger` 在表单内显示提示，`success` / `info` 静默处理，不弹 Toast、不闪动按钮。宿主保留正在聚焦的输入和光标位置，合并其他字段。
   - 请求 `params`：
     ```json
     {
       "surface": "settings_page",
       "action_id": "save_config",
       "values": {
         "protocol": "local_mirror",
         "mirror_dir": "/Users/name/Sync",
         "selected_notebooks": ["/Users/name/Notes/Work"]
       }
     }
     ```
     `values` 为宿主缓存的整份表单值（覆盖 `segmented`、`select`、`input`、`folder`、`secret`、`switch`、`checklist`，含 `group` 内子控件，也可能残留当前隐藏、已移除或插件此前回传的键）；插件应按当前有效分支读取并合并持久化到 `host.storage.set`。
   - 返回 `result`（字段均可选；`page` 若返回须为完整合法 `UIPage` 对象，见下文「声明式 UI Schema（`UIPage`）精确定义」）：
     ```json
     {
       "ok": true,
       "tone": "success",
       "values": { "protocol": "local_mirror" },
       "status": "已同步 2 篇笔记",
       "busy_label": "同步中...",
       "success_label": "已同步",
       "open_path": "/Users/name/Downloads/欢迎使用 Block.html",
       "reveal_path": "/Users/name/Downloads/欢迎使用 Block.html"
     }
     ```
     - **按钮态标签覆盖与扩展字段**：可选返回 `busy_label`、`success_label`、`error_label`、`retry_label`（均禁 Emoji）动态覆盖按钮在运行、成功、失败与重试态的展示文案；另可选返回 `icon`（自定义状态图标）与 `synced_notebooks`（字符串数组，用于同步完成后通知宿主刷新指定笔记本状态）。错误或提示文案应写入 `status`（宿主不读取 `message` 字段）。
     - **表单更新顺序**：若同时返回 `page` 与 `values`，宿主先用新 `page` 的控件默认值覆盖对应键，再应用 `result.values` 并清除对应字段的未同步标记；若为按钮动作且 `page.status` 为空、`result.status` 非空，宿主将 `result.status` 填入 `page.status`。
     - **动作反馈（`ok` / `tone` / `status`）**：合法 `tone`（`"success"` | `"warning"`/`"warn"` | `"danger"`/`"error"` | `"info"`）优先级最高；未知或空 `tone` 回退按 `ok` 判定（`true` 为 `success`，`false` 为 `danger`）；两者均省略时按 `status` 关键词推断，未命中默认 `"success"`。卡片内按钮返回 `danger`/`warning` 且 `status` 非空时，在按钮上方显示提示条，`success`/`info` 在按钮旁显示单行状态；`header_actions` 在顶栏展示状态。`success` 态按钮会短暂切换为绿色勾选态（2.4s）；`action_id` 为 `test_conn`、以 `test_` 开头或以 `_test` 结尾的连接测试按钮会保持成功态，直到用户修改表单或触发下一次动作。
     - **打开与定位输出文件（`open_path` / `reveal_path`）**：使用 `open_path`、`reveal_path` 请求宿主处理输出文件。宿主会先对路径做 `Clean` 归一化，再验证目标**已存在且位于 `downloads_dir` 内**，且 `downloads_dir` 之下的相对路径组件及目标均不得为符号链接（`downloads_dir` 本身及其祖先不在逐段检查范围内），不满足则静默忽略。`open_path` 禁止打开 `.app` 目录，且普通文件仅允许 `.html`、`.htm`、`.pdf`、`.txt`、`.md`、`.markdown`、`.csv`、`.tsv`、`.png`、`.jpg`、`.jpeg`、`.webp`、`.gif`、`.docx`、`.xlsx`、`.pptx`；其余格式（如 `.zip`）请使用 `reveal_path`（Linux 下对文件打开其父目录）。即便 `ok: false`，宿主仍会处理非空路径，因此失败动作应省略这两个字段。

4. **`plugin.event`**（笔记保存/删除事件需声明 `"events:note_saved"`，系统事件见下文「系统集成」）
   - 请求 `params`：
     - 单笔记保存/删除（`"note.saved"` / `"note.deleted"`）：`{"event": "note.saved", "notebook_root": "/abs/path/to/notebook", "path": "welcome.md", "timestamp": "2026-11-18T10:00:00Z"}`
     - 目录删除（`"note.deleted"`）：`{"event": "note.deleted", "notebook_root": "/abs/path/to/notebook", "path": "", "folder": "notes/archive", "timestamp": "2026-11-18T10:00:00Z"}`（仅目录级删除、重命名或移动触发时附带非空 `folder` 斜杠相对路径，此时 `path` 为 `""`）
   - 仅投递给已启用的订阅插件：`note.saved` 由块编辑保存、重命名/移动后新路径与其他插件通过 `host.notes.write` 产生的实际变更触发；`note.deleted` 由移入废纸篓、重命名/移动（旧路径）与 `host.notes.trash` 触发（均不含写入/删除者自身，不包含源码编辑保存分支）；`timestamp` 为每次派发/重试时的 UTC 时间。插件应以事件参数自带的 `notebook_root`、`path` 与可选 `folder` 为准。
   - 宿主按 `(plugin_id, notebook_root, 路径/dir:目录)` 合并排队：同文件在队/在途时若发生删除会覆盖为 `note.deleted` 并重新派发；目录删除会清除该目录前缀下挂起的单文件错误与后续补发（跨文件无全局顺序保证）。
   - 响应要求：宿主会将 `result` 解码为 `{"handled": <bool>, "outcome": <string>}`（返回 `{"handled": true}`、`{"handled": false}` 或 `{}` 均视为成功；`handled` 为 `false` 且 `outcome` 为空时按 `"skipped"` 处理以兼容未订阅删除事件的旧插件；返回非对象如 `true` 或错误类型如 `{"handled": "false"}` 会因解码失败报错）。业务失败须返回 JSON-RPC `error`，宿主才会在侧栏标错并在空闲、同路径未重新排队且无更高优先错误时展示重试入口（可能来自另一笔记本）。成功后若该笔记本已有缓存页且无忙碌动作，宿主会自动触发 `plugin.render` 刷新（即使当前未停留在插件页）。

5. **`plugin.stage_action`**（舞台 WebView 调用，需声明 `contributes.stages`）
   - 前端调用 `window.blockView.invoke(action, payload)` 时触发，请求 `params` 为 `{"stage_id": "<stage_id>", "action": "<action>", "payload": {...}}`，返回值直接透传给前端 `Promise`。

6. **`plugin.shutdown`**
   - 请求 `params`：`{}`
   - 宿主发出 `plugin.shutdown` 前已将运行时标为关闭并停止受理反向 `host.*` 调用，因此关闭阶段**切勿调用 `host.storage.set` 等宿主 RPC**。推荐直接返回 `{"ok": true}`（宿主不校验响应内容），随后在 2 秒内正常退出。

---

### 宿主方法总表

下表列出当前宿主实际分发的全部 81 个 `host.*` JSON-RPC 方法及权限/清单条件。标记「默认放行，无需声明」的能力在 `manifest.permissions` 中可省略（除非另有显式声明要求）；标记「须显式声明」或敏感权限的能力必须写入 `manifest.permissions`。

<!-- host-methods-table:start -->
| 方法 | 所需权限或清单条件 | 一句话用途 | 详细说明 |
| --- | --- | --- | --- |
| `host.storage.get` | `storage`（默认放行，无需声明） | 读取插件私有持久化键值或全量配置 | [§4.2 · 1](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.storage.set` | `storage`（默认放行，无需声明） | 写入或覆盖单个插件私有持久化键 | [§4.2 · 2](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.storage.set_many` | `storage`（默认放行，无需声明） | 一次原子写入 1–64 个插件私有持久化键 | [§4.2 · 2](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.notes.active` | `notes:read` | 获取当前活动标签相对路径 | [§4.2 · 3](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.notebooks.list` | `notes:read` | 列举已知笔记本 ID、路径与当前激活态 | [§4.2 · 4](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.notebooks.data_dir` | `notes:read` | 获取或创建指定笔记本在插件 `data_dir` 下的专属数据目录 | [§4.2 · 4](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.notes.list` | `notes:read` | 列举指定笔记本内的可见 Markdown 笔记 | [§4.2 · 5](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.notes.read` | `notes:read` | 读取笔记正文与 SHA-256 `revision` | [§4.2 · 6](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.notes.write` | `notes:write` | 写入或更新笔记（支持 `expected_revision` 与可选 `expected_root_identity`） | [§4.2 · 7](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.notes.trash` | `notes:write` | 按 `expected_revision`（可选 `expected_root_identity`）无弹窗移入系统回收站 | [§4.2 · 8](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.notes.open` | `notes:read`（无 UI 环境报 `-32005`） | 在桌面编辑器中切换打开指定笔记 | [§4.2 · 9](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.action.progress` | 无需权限（检查 `action_progress`；分通道需 `progress_bar`） | 上报 `plugin.action` 实时进度与通道状态 | [§4.2 · 10](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.perf.snapshot` | `notes:read`（检查 `host_perf`） | 获取宿主资源占用与 7 类磁盘占用快照 | [§4.2 · 11](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.store.changelog` | 无需权限（检查 `store_changelog`） | 查询应用商店插件更新日志 | [§4.2 · 12](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.log` | 无需权限 | 追加诊断日志到宿主 `logs/block.log` | [§4.2 · 13](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.fs.list_grants` | `system:fs`（附带笔记本列举需 `notes:read`/`notes:write`） | 列举已授权路径、数据/下载目录与可访问笔记本 | [§4.2 · 14](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.fs.stat` | `system:fs` | 查询授权路径元数据与 iCloud 占位状态 | [§4.2 · 14](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.fs.list` | `system:fs` | 列出授权目录内文件与子目录（支持递归） | [§4.2 · 14](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.fs.read` | `system:fs` | 以 UTF-8 或 Base64 读取授权路径文件 | [§4.2 · 14](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.fs.write` | `system:fs` | 向授权路径写入文本或二进制文件（支持原子写） | [§4.2 · 14](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.fs.save_download` | `system:fs`（传 `reveal: true` 时另需 `system:open`） | 直接保存到用户下载目录，重名自动加 ` 2` / ` 3` 后缀并可选在文件管理器中选中 | [§4.2 · 14](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.fs.mkdir` | `system:fs` | 在授权目录下创建目录 | [§4.2 · 14](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.fs.delete` | `system:fs` | 删除授权路径文件或目录 | [§4.2 · 14](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.fs.delete_data` | `system:fs` | 在不跟随符号链接或 junction 的前提下安全删除插件 `data_dir` 内文件或目录 | [§4.2 · 14](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.fs.rename` | `system:fs` | 在授权范围重命名或移动文件/目录 | [§4.2 · 14](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.fs.copy` | `system:fs` | 宿主机流式原子复制普通文件（不经 Wasm 内存） | [§4.2 · 14](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.fs.atomic_swap` | `system:fs` | 同目录下两个授权文件原子交换内容 | [§4.2 · 14](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.crypto.hash` | 无需权限（传 `file_path` 需 `system:fs`） | 计算文本、Base64 或授权文件的 SHA/MD5 哈希 | [§4.2 · 15](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.crypto.hmac` | 无需权限 | 计算 SHA-1 / SHA-256 / SHA-512 HMAC 签名 | [§4.2 · 15](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.http.request` | `network`（受 `network_domains` 约束；文件流转另需 `system:fs`） | 由宿主代发 HTTP(S) 请求并返回或落盘响应 | [§4.2 · 16](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.exec.run` | `system:exec` + 程序须在 `manifest.exec_allowlist` | 无 Shell 运行白名单命令行程序并获取输出 | [§4.2 · 17](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.scheduler.register` | `events:system` | 注册或更新周期/唤醒/联网/聚焦触发的后台任务 | [§4.2 · 18](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.scheduler.unregister` | `events:system` | 注销指定后台定时任务 | [§4.2 · 18](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.scheduler.list` | `events:system` | 列出当前插件已注册的全部后台定时任务 | [§4.2 · 18](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.ai.status` | `ai:complete` | 查询宿主 AI 功能是否启用、就绪及流式状态 | [§4.2 · 19](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.ai.complete` | `ai:complete` | 调用宿主已配置 AI 模型执行单轮文本生成 | [§4.2 · 19](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.ai.open_with_prompt` | `ai:complete` | 预填提示词并打开宿主 AI 面板 | [§4.2 · 19](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.sidebar.get_ignored_dirs` | **须显式声明 `ui:sidebar`**（检查 `sidebar_ignored_dirs`） | 读取本插件当前的运行时目录忽略列表 | [§4.2 · 20](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.sidebar.set_ignored_dirs` | **须显式声明 `ui:sidebar`**（检查 `sidebar_ignored_dirs`） | 替换或清空本插件的运行时目录忽略列表 | [§4.2 · 20](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.system.capabilities` | 无需权限（检查 `system_integration`） | 查询当前平台可用的系统集成能力布尔表 | [§4.3](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.system.notify` | `system:notify`（默认放行，无需声明；笔记跳转需 `notes:read`） | 发送操作系统原生通知中心横幅 | [§4.3](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.system.open_url` | `system:open` + 用户交互动作且窗口聚焦 | 在系统默认浏览器打开 HTTP(S) 链接 | [§4.3](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.system.reveal` | `system:open` +（笔记本内须 `notes:read`，`path` 须在下载目录或同时持 `system:fs`）+ 用户交互动作且窗口聚焦 | 在系统文件管理器中显示笔记本、下载或已授权文件 | [§4.3](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.system.open_dialog` | `system:dialogs` + 用户交互动作且窗口聚焦 | 弹出系统原生文件或文件夹选择框 | [§4.3](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.system.save_dialog` | `system:dialogs` + 用户交互动作且窗口聚焦 | 弹出系统原生保存位置或目录选择框（支持 `directory: true`） | [§4.3](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.system.trash` | `system:trash` + `notes:write` + 用户交互动作且窗口聚焦 | 经原生确认框后将笔记本内普通文件移入回收站 | [§4.3](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.system.badge` | `system:badge`（默认放行，无需声明） | 设置或清除应用图标数字角标 | [§4.3](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.clipboard.read` | `system:clipboard_read` + 用户交互动作且窗口聚焦 | 读取系统剪贴板 UTF-8 文本 | [§4.3](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.clipboard.write` | `system:clipboard_write` + 用户交互动作且窗口聚焦 | 写入系统剪贴板 UTF-8 文本 | [§4.3](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.secrets.get` | `system:secrets` | 从系统凭据库读取插件隔离凭据 | [§4.3](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.secrets.set` | `system:secrets` | 向系统凭据库写入或更新插件隔离凭据 | [§4.3](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.secrets.delete` | `system:secrets` | 从系统凭据库删除指定凭据 | [§4.3](https://docs.block.cooool.top/zh/plugins/protocol-and-ui) |
| `host.titlebar.set_button` | `ui:titlebar`（默认放行，无需声明）+ `contributes.titlebar_buttons` | 更新本插件顶栏按钮的角标文本与激活高亮态 | [§7.4 · 1](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.menubar.set` | `ui:menubar`（默认放行，无需声明）+ `contributes.menubar_items` | 更新系统菜单栏图标标题、提示与动态菜单条目 | [§7.4 · 12](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.status.set` | `ui:status`（默认放行，无需声明）+ `contributes.status_items` | 更新底部状态栏条目的文案、提示与图标 | [§7.4 · 4](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.ui.toast` | 无需权限 | 在窗口右上角弹出应用内通知横幅（可选操作回调） | [§7.4 · 5](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.ui.open_settings` | 无需权限 + `surfaces` 含 `"settings_page"`（检查 `open_settings`） | 跳转打开当前插件的设置页 | [§7.4 · 5.1](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.ui.open_dialog` | `ui:notify`（默认放行，无需声明）+ `contributes.dialogs` | 打开声明的模态对话框并返回 `dialog_token` | [§7.4 · 6](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.ui.close_dialog` | `ui:notify`（默认放行，无需声明）+ `contributes.dialogs` | 关闭指定的插件模态对话框 | [§7.4 · 6](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.ui.open_panel` | `ui:panels`（默认放行，无需声明）+ `contributes.panels` | 打开右侧边栏插件面板 | [§7.4 · 7](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.ui.close_panel` | `ui:panels`（默认放行，无需声明）+ `contributes.panels` | 关闭右侧边栏插件面板 | [§7.4 · 7](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.ui.toggle_panel` | `ui:panels`（默认放行，无需声明）+ `contributes.panels` | 原子切换右侧边栏插件面板并返回开关态 | [§7.4 · 7](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.ui.refresh` | 无需权限 + 目标 `surface` 须已在本插件声明 | 异步触发已打开插件表面的 `plugin.render` 重绘 | [§7.4 · 8](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.ui.set_background_error` | 无需权限 | 注册或更新设置侧栏与顶栏胶囊的后台错误告警 | [§7.4 · 13](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.ui.clear_background_error` | 无需权限 | 清除指定或全部插件后台错误告警 | [§7.4 · 13](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.ui.backdrop` | `ui:appearance`（默认放行，无需声明） | 读取本插件当前持久化的编辑区或全屏背景状态 | [§7.5](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.ui.set_backdrop` | `ui:appearance`（默认放行，无需声明）+ `contributes.backdrops` | 更新并持久化编辑区或全屏矢量/纸纹背景状态 | [§7.5](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.ui.theme_skin_state` | 运行时查 `ui:appearance`（默认放行；无 `contributes.themes` 也可调用，返回 `enabled: false`；声明 `themes` 时清单须显式声明 `ui:appearance`） | 查询当前主题皮肤启用与激活状态 | [§7.4 · 14](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.ui.set_theme_skin` | 运行时查 `ui:appearance`（默认放行）+ 须声明 `contributes.themes`（声明时清单须显式声明 `ui:appearance`） | 应用或关闭声明的主题皮肤 | [§7.4 · 14](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.stage.open` | 运行时查 `ui:appearance` / `ui:commands` / `ui:panels` 之一（默认放行）+ 须声明 `contributes.stages`（声明时清单须显式声明三者之一） | 打开离线 `block-plugin://` WebView 舞台并传入初始状态 | [§7.4 · 15](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.stage.close` | 运行时查 `ui:appearance` / `ui:commands` / `ui:panels` 之一（默认放行；无 `contributes.stages` 也可调用，返回 `closed: false`；声明 `stages` 时清单须显式声明三者之一） | 关闭当前插件打开的 WebView 舞台 | [§7.4 · 15](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.stage.state` | 运行时查 `ui:appearance` / `ui:commands` / `ui:panels` 之一（默认放行；无 `contributes.stages` 也可调用，返回 `open: false`；声明 `stages` 时清单须显式声明三者之一） | 查询当前插件舞台打开态、路由与状态 | [§7.4 · 15](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.stage.emit` | 运行时查 `ui:appearance` / `ui:commands` / `ui:panels` 之一（默认放行）+ 须声明 `contributes.stages`（声明时清单须显式声明三者之一） | 向打开中的舞台 WebView 推送事件载荷 | [§7.4 · 15](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.sidebar.get_badges` | `ui:sidebar`（默认放行，无需声明） | 读取当前插件写入的文件树行角标映射 | [§7.4 · 9](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.sidebar.set_badges` | `ui:sidebar`（默认放行，无需声明）+ `contributes.file_badges` | 写入、局部修补或清空文件树笔记行尾角标 | [§7.4 · 9](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.sidebar.get_file_icons` | `ui:sidebar`（默认放行，无需声明） | 读取当前笔记本自定义文件/文件夹图标映射与偏好 | [§7.4 · 9.1](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.sidebar.set_file_icons` | `ui:sidebar`（默认放行，无需声明）+ `contributes.file_icons` | 更新或清空自定义文件/文件夹/笔记本图标映射与偏好 | [§7.4 · 9.1](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.editor.selection` | `editor:read` | 读取当前编辑器选中文本、笔记路径与聚焦状态 | [§7.4 · 10](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
| `host.editor.insert` | `editor:write` | 按 Markdown 解析并在光标/选区插入或替换正文 | [§7.4 · 11](https://docs.block.cooool.top/zh/plugins/ui-contributions) |
<!-- host-methods-table:end -->

> **已移除方法提示**：早期测试版存在过的 `host.ui.editor_background`、`host.ui.set_editor_background`、`host.ui.mindmap_state`、`host.ui.set_mindmap` 已移除，当前宿主统一返回 `-32601`（分别由通用的 `host.ui.backdrop` / `host.ui.set_backdrop` 与 `contributes.block_decorators` 替代）。

---

### 4.2 插件调用宿主能力（Plugin -> Host）

插件在处理 `plugin.initialize`、`plugin.render`、`plugin.action`、`plugin.command` 或 `plugin.event` 请求期间，可向 `stdout` 发送 JSON-RPC 请求调用 `host.*`，并从 `stdin` 读取匹配 `id` 的响应后再返回外层结果（同时在途不超过 8 个；`plugin.shutdown` 期间宿主不再响应 `host.*`）。

常见错误码：`-32001` 缺少权限、`-32002` 存储失败或超 8 MiB、`-32003` 列举笔记失败（含未注册笔记本）、`-32004` 笔记文件系统错误（含文件打开/读写失败、路径下存在符号链接或超 16 MiB）、`-32005` 性能快照回调不可用或返回错误、`-32006` 编辑器脏状态/虚拟预览或版本冲突、`-32008` 笔记本/目录根身份不匹配（`expected_root_identity`）、`-32601` 未知方法、`-32602` 参数无效（含 `read`/`write` 未注册笔记本或参数路径不合规）。

笔记路径边界：支持扩展名 `.md`、`.markdown`、`.mdown`、`.mkd`、`.mkdn`、`.mdwn`、`.mdtxt`、`.mdtext`、`.mdx`（不区分大小写）。显式 `notebook_root` 会去空白并转绝对路径后与已注册笔记本精确匹配；省略时使用当前运行时上下文根。`host.notes.list` 跳过 `.` 开头项与非普通文件；`host.notes.read`/`write` 先对相对路径做 `Clean` 归一化，参数层校验须位于笔记本内、无 `:`、无 `.` 开头路径段且为支持后缀（不合规则报 `-32602`），文件系统层打开时拒绝符号链接且限制旧文件/读取 <= 16 MiB（失败报 `-32004`）。

1. **`host.storage.get`**（无需声明权限）
   - 参数解码失败按空对象处理。单键：`{"key": "config"}` -> 命中 `{"value": {"auto_sync": true}, "found": true}`，未命中 `{"value": null, "found": false}`；全量：`{}` -> `{"data": {"config": {"auto_sync": true}}}`。
2. **`host.storage.set`**（无需声明权限）
   - `{"key": "config", "value": {"auto_sync": true}}` -> `{"ok": true}`。`key` 须为非空白字符串（否则 `-32602`）；省略 `value` 会存成 `null`。宿主按原始 JSON 保留值（大整数游标等数值不会经浮点数转换而丢精度）。
   - `host.storage.set_many` 同样无需声明权限并受 8 MiB 限制。`{"values": {"config": {...}, "migration": null}}` 一次写入 1–64 个非空白键，成功返回 `{"ok": true}`。
3. **`host.notes.active`**（需 `"notes:read"`，忽略参数）
   - `{}` -> `{"path": "welcome.md"}`（返回宿主缓存的活动标签相对路径，可能为空、非 Markdown 或尚未更新）。
4. **`host.notebooks.list`** / **`host.notebooks.data_dir`**（需 `"notes:read"`）
   - `host.notebooks.list {}` -> `{"notebooks": [{"id": "nb_0123456789abcdef", "path": "/abs/path/to/notebook", "name": "notebook", "active": true, "previous_paths": [], "identity_verified": true, "root_identity": "16777233:123456"}]}`（`id` 为宿主持久维护的笔记本稳定标识，改名/外移后保留；`previous_paths` 记录曾迁移过的旧路径；`active` 反映当前运行时上下文根；`identity_verified` 表示返回前对磁盘目录所做的轻量身份复核——xattr 与/或 `dev:ino` 且不跟随符号链接——是否通过；`root_identity` 返回 `"<dev>:<ino>"`）。
   - `host.notebooks.data_dir`：参数可传 `{"path": "/abs/path/to/notebook"}` 或 `{"id": "nb_..."}`（也兼容 `notebook` / `notebook_id` / `notebook_root`，省略或空串时默认取当前激活笔记本），返回 `{"id": "nb_...", "path": "<data_dir>/notebooks/nb_...", "previous_paths": [], "identity_verified": true, "root_identity": "..."}`（宿主自动创建该目录；笔记本改名后路径不变，笔记本被移除或路径持续缺失超过 30 天后由宿主清理）。
5. **`host.notes.list`**（需 `"notes:read"`）
   - `{"notebook_root": "/abs/path/to/notebook"}`（可选；解码失败按省略处理；省略且运行时根为空时返回 `{"notes": []}`；传未注册笔记本报 `-32003`）-> `{"notes": [{"path": "welcome.md", "size": 42, "mod_time": "2026-11-18T10:00:00Z"}]}`
6. **`host.notes.read`**（需 `"notes:read"`）
   - `{"notebook_root": "/abs/path/to/notebook", "path": "welcome.md"}`（`notebook_root` 可选，省略且运行时根为空报 `-32602`；`path` 必填）-> `{"path": "welcome.md", "content": "# 欢迎...", "revision": "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"}`
7. **`host.notes.write`**（需 `"notes:write"`）
   - `{"notebook_root": "/abs/path/to/notebook", "path": "notes/synced.md", "content": "# 内容", "expected_revision": "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855", "expected_root_identity": "16777233:123456"}` -> `{"ok": true, "changed": true}`（示例哈希须替换为 `host.notes.read` 实际返回的 `revision`，原样传固定值会在实际写入时触发 `-32006`）。
   - 传入可选 `expected_root_identity`（`"<dev>:<ino>"`）时，宿主在同一已打开的笔记本 `os.Root` 句柄上核对 `dev:ino` 并在提交点复核后再写入（不匹配报 `-32008`，格式非法报 `-32602`；省略保持原行为）。
   - **必须显式传入字符串 `content`**（省略或传 `null` 直接返回 `-32602`，不会清空笔记；如需清空请显式传入 `""`）；单文件上限 **16 MiB**。
   - **冲突与幂等判定顺序**：
     1. 桌面端先检查编辑器会话：若目标笔记存在未保存修改或处于虚拟预览，直接返回 `-32006`（即使目标字节相同；此类冲突需用户先保存或退出预览）。
     2. 读取磁盘旧文件并逐字节比较：若文件已存在且内容完全相同，直接返回 `{"ok": true, "changed": false}`（即使 `expected_revision` 为 `""` 或旧哈希，也不报错、不写盘、不记历史、不触发事件）。
     3. 核对 `expected_revision`：省略或传 `null` 跳过校验；传 `""` 要求文件尚不存在；传读取时的 64 位小写 SHA-256 哈希则要求磁盘当前内容匹配，否则返回 `-32006`（不提供对外部写入进程的原子 CAS）。
   - 实际写入时原子落盘、尽力记录「插件保存」版本历史、刷新干净的编辑器标签页并向其他订阅插件派发 `note.saved`。响应不含新 `revision`，连续修改前请重新 `host.notes.read`。
8. **`host.notes.trash`**（需 `"notes:write"`）
   - `{"notebook_root": "/abs/path/to/notebook", "path": "notes/old.md", "expected_revision": "<读取时的 SHA-256>", "expected_root_identity": "16777233:123456"}` -> 移入系统回收站返回 `{"ok": true, "trashed": true}`，文件已不存在返回 `{"ok": true, "trashed": false}`。
   - 供同步类插件把远端删除落到本地，不弹确认框；因此 **`expected_revision` 必填**（省略或空串报 `-32602`），须等于磁盘当前字节的 64 位小写 SHA-256，否则报 `-32006`，插件绝不会删掉自己没读到过的内容；传入可选 `expected_root_identity`（`"<dev>:<ino>"`）时，宿主在同一打开的笔记本 `os.Root` 句柄上核对 `dev:ino` 并在同一句柄下完成哈希校验与移除（不匹配报 `-32008`）。
   - 路径规则同 `read`/`write`，但也允许笔记本内的附件等非 Markdown 普通文件（仍拒绝 `.` 开头路径段与符号链接）。目标笔记在编辑器中有未保存修改或处于虚拟预览时报 `-32006`；成功后宿主关闭对应标签页并重新扫描笔记本。需要用户逐次确认的删除请改用 `host.system.trash`。
9. **`host.notes.open`**（需 `"notes:read"`）
   - `{"notebook_root": "/abs/path/to/notebook", "path": "welcome.md"}`（`notebook_root` 可选；严格校验目标为已注册笔记本内的合法普通 Markdown 文件且非符号链接）-> 在桌面编辑器中切换打开目标笔记（若设置页开着会自动收起）并返回 `{"ok": true, "path": "welcome.md"}`；无 UI 宿主环境（如 CLI 校验）返回 `-32005`。
10. **`host.action.progress`**（无需额外权限；须先在 `plugin.initialize` 的 `ui_capabilities` 中检查 `"action_progress"`，旧宿主不支持时不得发送）
   - 在 `plugin.action` 执行期间实时上报进度，推荐以 JSON-RPC 2.0 通知（省略 `id`，无需等待响应，宿主走内联快速通道以保证顺序且不占并发槽）发送，也支持普通调用（返回 `{"ok": true}`）：
     - 计数模式：`{"done": 12, "total": 48}`（`total > 0`，宿主在标题栏运行胶囊中展示 `12/48`）
     - 百分比模式：`{"progress": 0.32}`（`0.0`–`1.0`，仅在未传 `total` 时生效，宿主在标题栏运行胶囊中展示 `32%`）
     - 可选 `label` 覆盖运行动词（最多 32 字符；默认由宿主按 `action_id` 推断，如 `同步中` / `迁入中` / `上传中`）
     - 分通道模式（需 `"progress_bar"`）：附加可选 `channel`（最多 64 字符，小写字母/数字/`-`/`_`）、`tone`（`""` | `"accent"` | `"info"` | `"success"` | `"warning"` | `"danger"`）与 `running`（布尔值，省略时按是否达终态自动推断），宿主将进度路由至绑定相同 `channel` 的 `progress` 控件与 `segmented` 选项，互不覆盖顶栏总进度。
   - 空载荷或无效参数不会覆盖当前进度；动作结束或取消时宿主自动清空进度，并在内部节流重绘（保留首帧与末帧）。
11. **`host.perf.snapshot`**（需 `"notes:read"`）
   - `{"refresh_disk": false}`（可选，解码失败按 `false`；仅在宿主尚无磁盘扫描缓存时，传 `false` 才会触发首次扫描，内置性能窗口可能已生成缓存）-> 返回宿主资源与 7 类磁盘占用摘要（分类 ID：`notes`、`assets`、`history`、`recovery`、`ai_sessions`、`logs`、`config`；每类 `entries` 最多前 6 条摘要；`scan_error`、`file_count`、`entries` 与明细 `path`/`count` 可省略；磁盘扫描异常写在成功响应的 `scan_error` 中，仅回调不可用或失败时返回 `-32005`）：
     ```json
     {
       "cpu_percent": 1.2,
       "rss_bytes": 125829120,
       "total_bytes": 52428800,
       "last_scan": "01:00:00",
       "categories": [
         {
           "id": "notes",
           "label": "笔记",
           "detail": "Markdown 正文",
           "bytes": 10485760,
           "file_count": 128,
           "entries": [
             { "name": "Work", "path": "/abs/path/Work", "bytes": 5242880, "count": 64 }
           ]
         }
       ]
     }
     ```

12. **`host.store.changelog`**（无需额外权限；须先在 `plugin.initialize` 的 `ui_capabilities` 中检查 `"store_changelog"`）
    - 查询指定插件（省略 `id` 时默认查当前插件自身）的商店更新日志：`{"id": "example-sync", "locale": "zh-CN", "limit": 10}`（`id`、`locale`、`limit` 均可选，`limit` 默认 `10`、上限 `20`）。
    - 宿主按「商店静态 JSON API（`changelogs/<id>.json` + jsDelivr 镜像）→ GitHub Releases API → 商店索引内联 `changelog` → 本地 `CHANGELOG.md`」顺序解析，返回结构化 `PluginChangelog`（含 `id`、`repo`、`latest_version`、`changelog_url`、`source`、`releases[]` 及双语 `zh`/`en` 分组条目；回退到本地 `CHANGELOG.md` 时正文在 `markdown` 字段，`releases` 可能为 `null`）；暂无更新日志返回 `-32004`，拉取失败返回 `-32005`。

13. **`host.log`**（无需额外权限；旧宿主返回 `-32601`，插件应静默停用）
    - `{"entries": [{"level": "info", "event": "delete_remote", "notebook_root": "/abs/path/to/notebook", "path": "notes/old.md", "protocol": "webdav", "detail": "成功"}]}` -> `{"ok": true}`，把插件自己的操作记录写进宿主诊断日志 `logs/block.log`，便于用户反馈时一并导出。
    - `level` 取 `info`（默认）/`warn`/`error`；每次最多 200 条，超出部分丢弃；各字段折叠为单行并截断至 400 字节。合法的笔记本相对 `path` 会被换成绝对路径再脱敏，与宿主自身日志的路径代号一致。**不得传入笔记正文或密钥。**

14. **`host.fs.*`**（需 `"system:fs"`，除 `host.fs.save_download` 传相对文件名外仅接受宿主机绝对路径；解析符号链接后再经 `os.Root` 校验授权范围并拒绝越界。授权范围含 `data_dir`、`downloads_dir`、`granted-paths.json` 登记路径，以及已注册笔记本——读取笔记本还须持 `"notes:read"`，写入笔记本还须持 `"notes:write"`。`data_dir` 下的宿主受保护文件 `granted-paths.json`、`scheduler.json`、`state.json` 禁止直接改写；持 `"system:fs"` 时，经 `host.system.open_dialog`/`save_dialog` 选中的路径也会与表单选择器、菜单栏拖放一并登记文件授权）
    - `host.fs.list_grants`（`{}`）：返回 `{"grants": [...], "data_dir", "downloads_dir", "notebooks": [{"path", "writable"}]}`。
    - `host.fs.stat`（`{"path", "lstat"?}`）：返回 `{"exists", "path", "name", "is_dir", "is_regular", "is_symlink", "size", "mod_time", "mod_time_ms", "is_icloud_placeholder", "root_identity"?}`（现有非符号链接目录在可用时返回 `"root_identity": "<dev>:<ino>"`；传 `"lstat": true` 时不跟随末端符号链接或 Windows junction）。
    - `host.fs.list`（`{"path", "recursive"}`，最多 10000 条）：返回 `{"path", "entries": [...], "truncated": bool}`（每项含 `stat` 同名元数据，递归模式另含 `rel_path`；达到上限截断时 `"truncated"` 为 `true`）。
    - `host.fs.read`（`{"path", "encoding": "utf8"|"base64", "max_bytes"}`，默认 16 MiB、宿主上限 64 MiB）-> `{"path", "encoding", "size", "content"|"content_base64"}`；`host.fs.write`（`{"path", "content"|"content_base64", "atomic", "mkdir_parents", "expected_root"?, "expected_root_identity"?}`，宿主上限 64 MiB）。
    - `host.fs.save_download`（`{"filename", "content"|"content_base64"|"from_path", "reveal"?}`，可检查 `ui_capabilities` 中的 `"save_download"`）：直接以独占创建方式把 UTF-8、Base64 或已授权可读普通文件（上限 64 MiB）写入 `downloads_dir`，重名时在扩展名前自动追加 `" 2"`、`" 3"`（拒绝 `.` / `..` / `\` / `:` 或以 `.` 开头的隐藏段）。传 `"reveal": true`（需额外声明 `"system:open"`）且处于窗口聚焦的用户动作中，会在文件管理器高亮选中新文件；返回 `{"ok": true, "path", "name", "size", "revealed": bool}`（无界面宿主返回 `revealed: false`）。
    - `host.fs.mkdir`（`{"path", "recursive"|"parents"}`） / `host.fs.delete`（`{"path", "recursive", "expected_root"?, "expected_root_identity"?}`） / `host.fs.delete_data`（`{"path", "recursive"?}` -> `{"ok": true, "deleted": bool, "path"}`；严格限定在插件自身 `data_dir` 下并使用启动时缓存的 `os.Root`——不含其他授权目录、下载目录或笔记本——每次调用先通过 `os.SameFile` 比对当前 `data_dir` 路径与启动句柄，不一致中止并报 `-32004`；受保护宿主文件通过 `os.SameFile` 文件身份识别而非仅凭文件名，并沿已打开的目录句柄单趟递归删除，遇符号链接/junction 报错 `-32004`，越界/受保护文件报错 `-32001`） / `host.fs.rename`（`{"from", "to", "overwrite", "mkdir_parents", "expected_root"?, "expected_root_identity"?}`，跨不同授权根时回退为先复制再删除） / `host.fs.copy`（`{"from", "to", "overwrite", "mkdir_parents", "expected_root"?, "expected_root_identity"?}`，宿主流式原子复制普通非符号链接文件，不经过 Wasm 内存；不可同路径，且 `from`/`to` 不可为授权根目录本身；返回 `{"ok": true, "from", "to", "size"}`） / `host.fs.atomic_swap`（`{"path_a", "path_b", "expected_root"?, "expected_root_identity"?}`，同目录两文件交换，平台不支持原子交换时可能成功但返回 `atomic: false`）。上述 `host.fs` 写删类方法应将 `expected_root_identity`（`"<dev>:<ino>"`）与绝对目录路径 `expected_root` 成对传入：宿主打开 `expected_root` 目录句柄并核对 `dev:ino`（不匹配/符号链接/非目录报 `-32008`），随后沿该句柄用相对路径完成写入或删除（目标不在 `expected_root` 下或传了 `expected_root` 却省略 `expected_root_identity` 报 `-32602`）；若旧版调用方仅传 `expected_root_identity` 而未传 `expected_root`，宿主会在所有包含目标路径的已授权可写目录根和已注册笔记本根中查找 `dev:ino` 一致的根（全部不匹配才返回 `-32008`）。

15. **`host.crypto.*`**（内存计算无需额外权限；`host.crypto.hash` 传入 `file_path` 时需 `"system:fs"`）
    - `host.crypto.hash`：`{"algorithm": "sha1"|"sha256"|"sha512"|"md5", "text"|"base64"|"file_path"}`（三选一）-> `{"algorithm", "hex", "base64", "size"}`。
    - `host.crypto.hmac`：`{"algorithm": "sha1"|"sha256"|"sha512", "key_text"|"key_base64", "data_text"|"data_base64"}` -> `{"algorithm", "hex", "base64"}`。

16. **`host.http.request`**（需 `"network"`，受 `manifest.network_domains` 白名单与 SSRF 地址限制约束）
    - 参数：`{"url", "method", "headers", "body"|"body_base64"|"body_file_path", "save_to_path", "mkdir_parents", "response_encoding": "utf8"|"base64"|"none", "timeout_ms", "max_response_bytes"}`。
    - 支持 `GET`/`POST`/`PUT`/`DELETE`/`HEAD`/`PATCH`/`OPTIONS`/`PROPFIND`/`MKCOL`/`MOVE`/`COPY`；超时默认 30s（上限 120s），响应默认 16 MiB（上限 64 MiB），最多 9 次重定向（第 10 个候选跳转即拒绝，跨 origin 自动剥离 `Authorization`、`Cookie` 与 `Proxy-Authorization`）；`body_file_path` / `save_to_path` 额外要求 `"system:fs"`，传 `save_to_path` 时 `response_encoding` 默认为 `"none"`；非 2xx 状态码仍作为正常响应返回且在指定 `save_to_path` 时同样落盘；返回 `{"status", "headers", "bytes", "final_url", "body"|"body_base64", "saved_path"}`。

17. **`host.exec.run`**（需 `"system:exec"`，从宿主 `PATH` 无 Shell 执行 `manifest.exec_allowlist` 白名单程序，匹配区分大小写）
    - 参数：`{"program", "args", "cwd", "env", "stdin", "timeout_ms", "max_output_bytes"}`（`args` 最多 256 项；`cwd` 须为授权目录，默认 `data_dir`；`env` 仅放行安全变量与最多 16 项安全 `GIT_CONFIG_*`，强制 `GIT_TERMINAL_PROMPT=0`；超时默认 30s/上限 120s，`max_output_bytes` 分别作用于 `stdout` 与 `stderr`，默认各 1 MiB/上限各 8 MiB）。
    - 返回：`{"exit_code", "stdout", "stderr", "stdout_truncated", "stderr_truncated", "timed_out"}`。

18. **`host.scheduler.*`**（需 `"events:system"`，持久化于 `scheduler.json`，每插件最多 32 个任务）
    - `host.scheduler.register`：`{"id", "interval_sec", "event", "require_network", "run_on_wake", "run_on_network_restore", "run_on_focus"}`（`interval_sec` 钳制 `60`–`86400`，`event` 默认 `"scheduler.tick"`）-> `{"ok": true, "id"}`。触发时通过 `plugin.event` 下发 `{"event", "job_id", "trigger", "online", "timestamp"}`（持笔记权限时附带 `notebook_root`）。
    - `host.scheduler.unregister`（`{"id"}` -> `{"ok": true}`）与 `host.scheduler.list`（`{}` -> `{"jobs": [...]}`）。

19. **`host.ai.*`**（需 `"ai:complete"`）
    - `host.ai.status`（`{}`）：返回 `{"enabled", "ready", "streaming"}`。
    - `host.ai.complete`：`{"system_prompt", "user_prompt", "max_tokens"}`（`user_prompt` 必填非空、提示词合计 <= 128 KiB、`max_tokens` <= 16384、120s 超时）-> `{"text", "model"}`（`model` 可省略）。
    - `host.ai.open_with_prompt`：`{"prompt", "note_path"}`（`prompt` 上限 128 KiB）-> `{"ok": true}`（预填提示词并打开 AI 面板）。

20. **`host.sidebar.set_ignored_dirs` / `host.sidebar.get_ignored_dirs`** 需要显式声明 `"ui:sidebar"`，无须用户确认。调用前检查 `ui_capabilities` 中是否包含 `"sidebar_ignored_dirs"`。
    - `set_ignored_dirs` 接受 `{"dirs": [".generated"]}`，将本插件的运行时列表整体替换，返回 `{"ok": true}`。传 `{"dirs": []}` 可清空运行时列表。
    - `get_ignored_dirs` 接受 `{}`，返回本插件当前的运行时列表 `{"dirs": [...]}`，初始值为 `{"dirs": []}`。
    - 宿主合并各已启用插件的静态和运行时列表。运行时列表保存在内存中，停用、卸载、更新插件或重启 Block 时清空。目录名约束见 [宿主界面扩展](https://docs.block.cooool.top/zh/plugins/ui-contributions)。

### 4.3 系统集成

桌面宿主在 `plugin.initialize.ui_capabilities` 中提供 `"system_integration"`。`host.system.capabilities {}` 无需额外权限，返回布尔值对象，字段为 `notify`、`notify_click`、`secrets`、`open_url`、`reveal`、`reveal_path`、`open_dialog`、`save_dialog`、`save_dialog_directory`、`save_download`、`clipboard_read`、`clipboard_write`、`trash`、`badge`、`wake`、`network`、`focus`。结果反映当前桌面可用性，实际调用还受清单权限、系统授权和服务状态影响。

| 接口 | 权限 | 参数与返回 |
| --- | --- | --- |
| `host.system.notify` | 无需声明（旧清单 `system:notify` 仍兼容） | `{"title":"同步失败","body":"打开同步设置查看详情。","tone":"error"}`。开放给所有插件，直接发送操作系统原生系统通知（无论 Block 窗口是否聚焦；若需应用内右上角全局横幅，请改用 `host.ui.toast`）。`title` 和 `body` 必填，分别截断至 80 和 240 字符。可传 `notebook_root` 指定已注册笔记本内的插件设置，或同时传 `rel_path` 指定 Markdown 笔记，需 `notes:read`。可用 `timeout_ms` 缩短等待时间，默认 15000 毫秒。可传最长 128 字节的 `dedup_key` 区分文案及目标相同的独立事件，同一事件重试时沿用原值。桌面支持通知点击时，打开目标笔记或插件设置。宿主提交至系统通知服务或识别到同一事件 2 分钟内已经送达时返回 `delivered:true`。需要跨重启补送的插件应保留待发记录，直至收到 `delivered:true`。2 分钟内重复的相同事件返回 `suppressed:true`。每个插件 10 秒内最多投递 5 条不同通知，超出时返回 `-32006`，稍后重试即可。 |
| `host.system.open_url` | `system:open` | `{"url":"https://example.com"}`，仅接受无账号和密码的 HTTP(S) 链接。 |
| `host.system.reveal` | `system:open`；笔记本内文件另须 `notes:read`；`downloads_dir` 以外的 `path` 另须 `system:fs` | 笔记本内文件传 `{"rel_path":"assets/example.png","notebook_root":"/abs/notebook"}`；其他文件传 `{"path":"/abs/file"}`（先检查 `"reveal_path"`），位于 `downloads_dir` 内只需 `system:open`，其余须是 `system:fs` 授权路径。在系统文件管理器里显示文件。 |
| `host.system.open_dialog`、`host.system.save_dialog` | `system:dialogs` | 可传 `title`、`default_path`、`extensions`、`directory`（`save_dialog` 现亦支持，选目录时须省略 `extensions` 并检查 `"save_dialog_directory"`），`open_dialog` 另支持 `multiple`。返回 `{"ok":true,"paths":["/abs/file"],"canceled":false}`，若同时声明 `"system:fs"` 会把选中路径登记为授权：`open_dialog` 只读，`save_dialog` 可写；路径之后变成符号链接，或在文件和文件夹之间变化时，授权失效；用户主动取消时 `canceled` 为 `true` 且 `paths` 为空。发起动作被用户取消或动作超时时返回 `-32007`（若系统原生选择框无法由宿主强制关闭，用户后续关闭时宿主会直接丢弃过期结果）。 |
| `host.clipboard.read`、`host.clipboard.write` | `system:clipboard_read`、`system:clipboard_write` | 读取传 `{}`，返回 `{"ok":true,"text":"..."}`。写入传 `{"text":"..."}`。支持最多 64 KiB UTF-8 文本。 |
| `host.system.trash` | `system:trash`、`notes:write` | 传 `{"rel_path","notebook_root"?,"expected_root_identity"?}`，校验可选的 `expected_root_identity`（不匹配报 `-32008`），仅支持普通文件。用户在原生确认框确认后，宿主移到系统回收站并更新相关标签页。 |
| `host.system.badge` | 无需声明（旧清单 `system:badge` 仍兼容） | `{"count":3}`，范围 0–999，0 清除本插件角标。宿主合计已启用插件的数值，上限 999。 |
| `host.secrets.get`、`host.secrets.set`、`host.secrets.delete` | `system:secrets` | `{"key":"auth.token"}`，写入另传 `value`（1–1536 字节，无 NUL）。键以 ASCII 字母或数字开头，后续允许字母、数字、`.`、`_`、`-`，总长最多 128 字符。读取返回 `{"ok":true,"found":true,"value":"..."}` 或 `{"ok":true,"found":false}`。删除支持重复调用。宿主按应用数据目录、插件 ID 和安装来源隔离凭据。缺少宿主安装来源记录时，凭据接口返回不可用。 |

其余写操作成功返回 `{"ok":true}`。打开网页、定位文件、文件选择、剪贴板和回收站操作需要由用户触发的 `plugin.action` 或 `plugin.command`，且 Block 窗口有焦点。授权随动作结束或切换笔记本而失效。笔记本路径使用 `/` 分隔，相对路径须指向可见项目，路径组件须为真实文件或目录。省略 `notebook_root` 时使用运行时笔记本。系统能力不可用时返回 `-32005`，繁忙时返回 `-32006`，操作取消或失效时返回 `-32007`。系统通知（`host.system.notify`）与右上角全局通知横幅（`host.ui.toast`）均无需声明权限，开放给所有插件直接调用。

`events:system` 通过 `plugin.event` 接收 `system.wake`、`network.changed`、`app.focus`，并在同时持有笔记权限时按顺序接收笔记本生命周期事件 `notebook.renamed`（`{"id", "old_path", "new_path"}`）与 `notebook.removed`（`{"id", "path"}`）。事件包含 `event` 和 UTC `timestamp`，唤醒和网络变化包含系统报告的 `online` 布尔值。需要笔记权限或保存事件权限才能收到 `notebook_root`。宿主可启动已启用的订阅插件，并按插件串行处理，排队中的同类事件只保留最新一条。`network.changed` 涵盖系统报告的状态变化和检测到的网卡地址变化。服务器可达性由插件自行判断。（macOS / Windows / Linux 平台实现及安全回收细节见下文「兼容性与平台实现说明」。）

### 4.4 兼容性与平台实现说明

- **全部 `ui_capabilities` 能力键**（最多 44 项，旧宿主或特定平台/配置可能省略部分键，用于渐进启用特性）：
  `kv_tooltip`（`kv` 行提示）、`treemap`（空间分布图控件）、`host_perf`（`host.perf.snapshot`；注意本地 CLI 校验器尚未注入性能回调，调用会返回 `-32005`，插件应做降级处理）、`checklist`（多选勾选列表）、`checklist_add_folder`（`checklist.add_folder` 加号添加文件夹）、`form_layout`（`layout` 与 `group`）、`multi_notebook`（多笔记本列表与读写）、`card_collapse`（卡片折叠）、`metric_tone`（`metrics[].tone` 柔和色板）、`log_columns`（`log_list` 对齐列、`sub_text`/`ratio`/`tone`/`tooltip` 与 `→` 映射模式）、`file_picker`（`folder.accept_extensions`）、`action_feedback`（`plugin.action` 的 `ok`/`tone` 与内联/按钮反馈）、`action_progress`（`host.action.progress`）、`note_revision`（`revision`/`expected_revision` 乐观并发）、`sidebar_sections`（左侧栏插件分区）、`file_badges`（文件树行尾角标）、`sidebar_menu`（左侧栏文件树右键菜单）、`sidebar_ignored_dirs`（目录忽略 RPC）、`backdrops`（编辑区自定义矢量背景）、`status_icon`（底部状态栏图标）、`toast_icon`（Toast 图标）、`notes_open`（`host.notes.open` 跳转打开笔记）、`log_actions`（`log_list` 条目点击触发 `action_id`）、`log_media`（`log_list` 条目图片缩略图、悬停放大预览、文件图标与点击复制 `media_url` / `copy_text` / `file_name`）、`panel_toggle`（`host.ui.toggle_panel` 原子切换侧栏面板）、`editor_insert_mode`（`host.editor.insert` 支持 `"mode": "insert"|"replace"` 非破坏插入）、`dialog_token`（`host.ui.open_dialog` 返回宿主确认句柄 `dialog_token`）、`item_icons`（`switch` / `kv` 行前置图标 `icon` 与 `icon_strip` 图标条）、`tab_menu`（标签页右键菜单 `contributes.tab_menu` 与 `sidebar_menu.targets` 文件夹行）、`file_path`（`plugin.command` 的 `context.file` / `context.folder`，`file` 需 `"notes:path"`）、`log_timeline`（`log_list` 的 `"variant": "timeline"` 垂直时间轴模式，支持折叠静默区间 `kind: "span"`、`badge`/`span`/`details` 与聚合标签 `tags`）、`progress_bar`（`progress` 内联进度条控件及 `host.action.progress` 的独立通道 `channel` / `tone` / `running`）、`segmented_status`（`segmented` 选项的状态圆点 `tone`、悬停提示 `tooltip` 与通道实时状态绑定 `channel`）、`toast_banner`（右上角全局通知横幅支持 `body`/`action`、`shown` 返回值与默认插件图标）、`open_settings`（`host.ui.open_settings` 打开插件设置页）、`form_autosave`（表单控件自动触发 `plugin.action`）、`button_link`（卡片内文字按钮 `variant: "link"`）、`save_download`（`host.fs.save_download` 自动保存至下载目录并去重改名）、`store_changelog`（`host.store.changelog` 查询应用商店插件更新日志接口）、`system_integration`（`host.system.*` / `host.clipboard.*` / `host.secrets.*` 系统集成能力）、`save_dialog_directory`（`host.system.save_dialog` 支持 `directory: true` 选择目录）、`reveal_path`（`host.system.reveal` 支持按 `path` 显示下载或授权目录中的文件）、`menubar`（系统菜单栏图标 `contributes.menubar_items` 与 `host.menubar.set`）、`menubar_drop`（菜单栏图标接收拖放，目前仅 macOS）。
- **各平台系统集成细节**：
  macOS 使用通知中心、钥匙串和 Dock。macOS 通知的点击目标可跨 Block 重启保留七天，点击时重新检查安装状态和权限。Windows 使用系统通知、凭据管理器和任务栏叠加角标，通知点击依赖系统横幅仍然有效。Linux 使用桌面通知服务、Secret Service 和兼容 Unity Launcher 协议的 Dock，唤醒事件依赖 logind。Linux 需要通知服务支持 `actions` 才能点击通知，`notify_click:false` 时仍可能显示通知。Linux 系统凭据需在系统凭据管理器中先解锁。单次运行最多保留最近 128 条插件原生通知。系统选择框已打开时，原生后端可能需要用户关闭窗口，宿主会丢弃已过期动作的选择结果。缺少相应服务时，插件应根据能力查询或调用错误调整界面和行为。
- **安全回收实现机制**：
  回收确认前，宿主先保存正在编辑的内容。确认后，宿主记录恢复位置，将文件移到同卷的暂存目录并复核文件身份。Block 数据目录与原文件分处不同卷时，暂存目录建在原文件旁。Windows 还需要文件所在卷支持硬链接。条件不满足时保留原文件。回收失败时优先恢复原路径，原路径已被占用时保留暂存文件。系统「还原」会将文件放回暂存目录。Block 会保留原路径记录，启动时提示可恢复文件及其原路径。凭据通过宿主 RPC 访问，受清单权限和安装来源约束。

---

## 5. 声明式 UI Schema（`UIPage`）精确定义

同一 `UIPage` 内：所有 `card.id` 唯一、所有表单控件 `item.id` 唯一、所有按钮 `button.id`（含 `header_actions` 与 `actions` 项）唯一。宿主已在设置窗口标题栏与插件页头部统一提供面包屑、单行合并状态位、主操作位、拨弦启用开关（Pluck Switch）与「⋯」更多菜单（含次要操作、查看说明/应用商店、重新加载与红色卸载），插件无需自己声明开关、取消任务按钮或卸载按钮。

### `UIPage` 顶层最小可复制示例
```json
{
  "title": "示例同步",
  "status": "上次同步 14:20",
  "header_actions": [
    { "id": "sync_now", "label": "立即同步", "variant": "primary" }
  ],
  "cards": [
    {
      "id": "target-card",
      "title": "存储目标",
      "items": [
        {
          "kind": "segmented",
          "id": "protocol",
          "label": "存储目标",
          "value": "local_mirror",
          "options": [
            { "value": "local_mirror", "label": "目录镜像" },
            { "value": "webdav", "label": "WebDAV" }
          ]
        }
      ]
    }
  ]
}
```
- `title`：必填非空字符串（桌面设置标题栏展示 `manifest.name`，但 `UIPage.title` 仍须提供）。
- `status`：可选只读次级状态短文本（仅展示真实执行结果、配置摘要或最近运行时间，闲置或未配置时传 `""`；严禁写 `"已就绪"` / `"已启用"` / `"已停用"` / `"迁入中…"` 等占位或运行中文案）。为保持顶栏克制，宿主在正常闲置时仅展示可提取的极简 `HH:MM` 时间（悬停显示完整原文）或隐藏冗长常规描述，仅在告警/出错时展示完整提示或红色错误详情胶囊。
- `progress`：可选 `0`–`1` 浮点数，用于声明式独立后台任务在空闲轮询刷新时展示百分比进度；`plugin.action` 执行期间请使用 `host.action.progress`。
- `cards`：必填，最多 64 张卡片；所有卡片的 `items` 合计最多 400 项。
- `refresh_interval_ms`：可选定时刷新间隔（`500`–`60000` 毫秒，`0` 或省略表示不自动轮询；仅在最近绘制时间窗口内且空闲时触发）。
- `header_actions`：可选标题栏动作按钮数组；每项含 `id`（必填唯一）、`label`（必填）、`variant`（`"primary"` | `"secondary"` | `"danger"` | `"link"`，`link` 需 `button_link`），并支持可选 `busy_label`、`success_label`、`error_label`、`retry_label`（均禁 Emoji）自定义各阶段按钮文案。宿主将首个 `variant: "primary"`（无 primary 时回退首个 `danger`）放在标题栏主操作位，并**统一强制渲染为轻量幽灵按钮**（`26px` 高、透明底、悬停轻灰底；运行中变为同高轻量进度与 `■` 取消按钮），其余按钮自动收进标题栏 `⋯` 菜单顶部。
- `cards`：必填非空数组；每项含 `id`（必填唯一）、`title`（可选）、`meta`（可选右侧副信息）、`badge`（可选右侧胶囊徽章）、`collapsible` / `default_collapsed`（可选折叠配置卡片，展开状态保存在当前控制器内存中）、`items`（必填非空数组；若卡片内所有顶层项均被 `visible_when` 隐藏，整个卡片自动隐藏）。

### 16 种 `UIItem` 控件（按 `kind` 区分）

**交互与布局准则**

- 选择本地文件夹使用 `folder`，需要同时允许选文件时附加 `accept_extensions`（如 `[".zip"]`）；远端路径和分支等文本使用 `input` 并给合理默认值；单项下拉用 `select`，多选列表（如勾选多个笔记本）用 `checklist`。
- 宿主支持 `form_autosave` 时，给需要自动保存的控件声明 `autosave`。旧宿主应省略该字段，保留可手动提交的按钮。
- 涉及多笔记本同步或批量处理的插件，不要扫描并列出全部笔记本：声明 `ui_capabilities` 含 `"checklist_add_folder"` 时，用 `add_folder: true` 的 `checklist` 只展示用户通过右上角加号主动添加的文件夹，只对列表内的文件夹执行操作；旧宿主缺少该能力时回退为 `host.notebooks.list` 加普通 `checklist` 勾选。
- `layout` 合法值为 `""` | `"stacked"` | `"full"`：`"stacked"` 由 `segmented`/`folder`/`input`/`secret` 消费，`"full"` 仅 `segmented` 消费（且此时可省略 `label`）。
- 柔和色板键（用于 `metrics[].tone`、`log_list` 占比条与 `treemap.tiles[].color`）：`"assets"`（绿）、`"config"`（蓝）、`"notes"`（靛紫）、`"history"`（紫）、`"recovery"`（青）、`"logs"`（红）、`"ai_sessions"`（琥珀），省略或未知值回退中性底色。

`input`（含 URL、数字等以字符串填写的值）、`secret`、`select`、`segmented`、`switch`、`checklist` 和 `folder` 均可声明 `"autosave": "<action_id>"`，包括 `group.fields` 内支持的控件。动作 ID 与按钮 ID 一样须为非空字符串，可供多个控件共用。文本在失焦或停止输入约 800 毫秒后触发，其余控件在值改变时立即触发。值未变时跳过。每页最多同时执行一次自动保存，后续触发合并为一次请求，使用最近触发的动作 ID 和发送时的整份表单值。

```json
[
  { "kind": "input", "id": "endpoint_url", "label": "服务器地址", "value": "", "autosave": "save_config" },
  { "kind": "actions", "buttons": [{ "id": "help", "label": "配置说明", "variant": "link" }] }
]
```

任意 `UIItem`（含 `group.fields` 子项）均支持可选字段 **`visible_when`**，按其他控件当前值**零延迟动态显隐**（`control_id` 必填，至少提供 `equals` 或非空 `in`；`in` 为字符串数组且非空时优先于 `equals`；`equals: true` 与 `equals: "true"` 按 JSON 类型严格区分；未知 `control_id` 视为隐藏；若需按条件隐藏整组避免卡片只剩空标题，请将 `visible_when` 写在 `group` 上）：
```json
{
  "visible_when": { "control_id": "protocol", "equals": "webdav" }
}
```
或匹配多个字符串值：
```json
{
  "visible_when": { "control_id": "provider", "in": ["r2", "s3"] }
}
```

1. **`segmented`（分段切换，适合 2–3 个短选项）**：`id` 必填，`label` 在 `layout != "full"` 时必填，`options` 至少 2 项（每项 `value` 与 `label` 必填非空；需 `"segmented_status"` 时可选 `tone` 显示状态圆点、`tooltip` 显示悬停提示、`channel` 绑定 `host.action.progress` 实时运行/完成状态），`value`（`string`）必须命中某个 `options[].value`，可选 `layout`（`""` | `"stacked"` | `"full"`）：
   ```json
   {
     "kind": "segmented",
     "id": "protocol",
     "label": "存储目标",
     "value": "local_mirror",
     "options": [
       { "value": "local_mirror", "label": "目录镜像" },
       { "value": "webdav", "label": "WebDAV" },
       { "value": "git", "label": "Git 仓库" }
     ]
   }
   ```
2. **`select`（下拉选单）**：`id`、`label` 必填，`options` 至少 1 项（每项 `value` 与 `label` 必填非空），`value`（`string`）必须命中某个 `options[].value`，`placeholder` 可选。
3. **`input`（单行文本输入框）**：`id`、`label` 必填，`value` 必须为 `string`，`placeholder`、`layout`（`""` | `"stacked"`）可选：
   ```json
   {
     "kind": "input",
     "id": "endpoint_url",
     "label": "服务器地址",
     "value": "",
     "placeholder": "https://dav.example.com/dav"
   }
   ```
4. **`folder`（本地文件夹 / 可选文件选择器）**：`id`、`label`、`value` 必填，`value` 传完整路径或 `""`；可选 `layout`（`""` | `"stacked"`）与 `accept_extensions`（非空字符串数组如 `[".zip"]` 且宿主提供文件选择器时，额外显示文件选择按钮）。目录选择器允许新建目录，完整路径通过悬停提示展示；对话框默认打开当前绝对路径或笔记本根，切换笔记本会丢弃旧选择。注意：`accept_extensions` 仅为系统对话框过滤提示，宿主不复核选中路径后缀，插件处理前须自行校验文件类型与内容：
   ```json
   {
     "kind": "folder",
     "id": "source_path",
     "label": "导入目录或压缩包",
     "layout": "stacked",
     "value": "",
     "accept_extensions": [".zip"]
   }
   ```
5. **`secret`（密码/凭证输入框）**：字段同 `input`，`value` 必须为 `string`（宿主自动掩码并支持显示/隐藏切换）。
6. **`switch`（布尔开关）**：`id`、`label` 必填，`value` 必须为 `bool`（宿主统一使用 Ocean Paper Pluck Switch 渲染）：
   ```json
   {
     "kind": "switch",
     "id": "auto_sync",
     "label": "保存笔记后自动同步",
     "value": true
   }
   ```
   - **`icon`（可选，需 `"item_icons"` 能力；`kv` 的每行 `rows[].icon` 同理）**：行首图标。二选一：`{"name": "<宿主内置图标名>"}`（小写字母、数字与 `-`，未知名称渲染为空白），或与 `DuoIconSpec` 同形的内联矢量 `{"view_box": "0 0 24 24", "stroke_paths": [...], "fill_paths": [...], "accent_paths": [...]}`；可加 `tooltip`。第三种为文字胶囊 `{"chip": "统一发送", "dot": true}`（`chip` 最多 16 字，`dot` 加强调圆点，不可与图标字段混用）：行首只绘制圆点，`icon_strip` 中绘制为顶栏同款胶囊。
7. **`actions`（卡片内操作按钮行）**：含非空 `buttons` 数组。支持 `button_link` 时，`variant: "link"` 使用强调色文字、透明底、无边框，点击区至少 28 px 高并提供键盘焦点环。旧宿主可用 `secondary`。按钮的 `id`、`label`、`variant` 为必填，`icon`、`busy_label`、`success_label`、`error_label`、`retry_label` 可选（文案禁 Emoji）：
   ```json
   {
     "kind": "actions",
     "buttons": [
       { "id": "save_config", "label": "保存配置", "busy_label": "保存中...", "success_label": "已保存", "variant": "primary" },
       { "id": "test_conn", "label": "测试连接", "error_label": "连接失败", "retry_label": "重试连接", "variant": "secondary" }
     ]
   }
   ```
8. **`metrics`（多列数据指标宫格）**：不含 `id`/`label`，仅含非空 `metrics` 数组（每项 `label`、`value` 必填非空，`tone` 可选，取值见柔和色板键；宿主按数量与视口宽度自动渲染为 1–4 列等宽卡片）：
   ```json
   {
     "kind": "metrics",
     "metrics": [
       { "label": "笔记篇数", "value": "128", "tone": "notes" },
       { "label": "附件体积", "value": "14.2 MB", "tone": "assets" }
     ]
   }
   ```
9. **`kv`（只读状态键值行）**：`rows` 为非空数组，每行 `label` 与 `value` 均必填非空。若 `ui_capabilities` 包含 `kv_tooltip`，可加 `tooltip` 在悬停时展示补充信息（勿放密码或令牌）：
   ```json
   {
     "kind": "kv",
     "rows": [
       { "label": "当前笔记本", "value": "团队笔记", "tooltip": "/Users/name/Documents/团队笔记" }
     ]
   }
   ```
10. **`preview`（实时视觉预览卡片）**：不含 `id`/`label`，必填 `preview` 对象：
    - `variant`：`"article"`（最多显示 14 条非空行）| `"cards"`（每卡最多 5 条非空行；`cards` 为空时回退 `article`）| `"diff"`（`before`/`after`/`body` 各最多 6 条非空行）| `"plan"`（默认，最多 10 条非空行）
    - `palette`：可选 `"ocean"`（默认）| `"paper"`（浅色纸感）| `"ink"`（暗色墨夜）| `"warm"`（暖纸衬线）。`article` / `cards` / `diff` 按所选纸面绘制；`plan` 在深色主题下若选 `paper` 或 `warm`，列表改跟应用底色，避免浅色字落在白底上。
    - `title`：必填；`badge`、`subtitle` 可选
    - `body`：多行正文（`"article"` 支持 `# `、`## `、`> `、`[1] ` 脚注行）
    - `before` / `after`：用于 `"diff"` 对照文本
    - `cards`：用于 `"cards"` 的卡片数组 `[{"badge": "封面", "title": "...", "body": "..."}]`
    ```json
    {
      "kind": "preview",
      "preview": {
        "variant": "article",
        "palette": "paper",
        "title": "实时排版预览 · 欢迎使用 Block",
        "badge": "海盐纸感 · 单文件 HTML",
        "subtitle": "欢迎使用 Block.html",
        "body": "# 欢迎使用 Block\n## 核心特性\n> 模块化无侵入插件体系"
      }
    }
    ```
11. **`log_list`（运行记录 / 队列 / 占比列表）**：`empty_text` 必填非空，`label` 可选，`entries` 可为空数组。每项 `title` 必填，其余可选：
    - `sub_text`：标题旁的次级说明
    - `status` / `time`：右侧自动对齐的等宽列；若**全部条目**均传 `"status": "→"`，宿主切换为 `title → time` 双栏映射样式（隐藏 `sub_text` 与前导状态点，保留占比条与 `tooltip`）
    - `tone`：前导状态点支持语义色（`"success"` | `"warning"`/`"warn"` | `"danger"`/`"error"` | `"info"`/`"accent"`）与柔和色板键；`ratio` 占比条仅使用柔和色板键（传 `"success"` 等语义色会回退中性底色）
    - `ratio`：约定传 `0`–`1` 浮点数（`<= 0` 不画条，`> 0` 渲染时夹到 `4%`–`100%` 并隐藏前导状态点）
    - `tooltip`：整行悬停提示
    - `action_id`：可选点击动作 ID（`ui_capabilities` 含 `log_actions` 时生效，<= 128 字符、禁止 Emoji；点击该行时触发当前表面的 `plugin.action`，常配合 `host.notes.open` 实现侧栏/面板一键跳转笔记）
    - `media_url` / `copy_text` / `file_name`（需 `ui_capabilities` 含 `log_media`）：可选媒体与快捷复制扩展；`media_url` 为远端图片链接时在行首显示缩略图（悬停缩略图显示放大预览），非图片文件或无缩略图时按 `file_name` 显示对应文件图标；传入 `copy_text`（且插件持有 `"system:clipboard_write"`）时点击缩略图或整行直接复制文本并在行尾短暂显示「已复制」反馈
    - **垂直时间轴模式（需 `ui_capabilities` 含 `log_timeline`）**：控件级传 `"variant": "timeline"`（省略或 `"list"` 为默认列表）。此时每项支持可选扩展字段：
      - `kind`：`""` / `"event"`（圆点事件节点）或 `"span"`（虚线折叠静默区间卡片）
      - `badge`：`span` 卡片左侧胶囊标签（如 `"静默 44 分钟"`）
      - `span`：`span` 卡片右侧等宽时间段（如 `"16:09 → 16:53"`）
      - `tags`：普通事件下方流式排列的紧凑标签数组（最多 24 项，适合聚合展示同批变动的文件/附件）
      - `details`：`span` 卡片点击展开后的时间点/明细数组（最多 64 项，点击卡片自动在前端切换展开与收起）
    ```json
    {
      "kind": "log_list",
      "empty_text": "暂无同步记录",
      "entries": [
        { "title": "welcome.md", "sub_text": "Work", "time": "12:30", "status": "成功", "tone": "success" }
      ]
    }
    ```
12. **`checklist`（多选勾选列表）**：`id` 必填，`label`、`empty_text` 可选，`value` 为已选 `string[]`（省略或 `null` 归一化为 `[]`，不会在解码时过滤旧选项值），`options` 每项含 `value`（必填唯一）、`label`（必填）及可选 `detail` / `badge` / `tooltip`；多于 1 项时宿主自动提供「全选 / 取消全选」。注意 `checklist` 只能放在卡片顶层，不能放入 `group`。
    - **`add_folder`（可选 `bool`，仅限 `checklist`，需 `"checklist_add_folder"` 能力）**：改为「用户添加的文件夹列表」。宿主在卡片标题栏右上角（或控件自身标题行右侧）显示加号按钮，点击弹出系统目录选择器；选中的目录会登记为宿主笔记本（不切换当前笔记本，`host.notes.*` 因此可访问），以绝对路径追加到 `value` 并立即触发 `plugin.render`。列表只渲染 `value` 中存在对应 `options` 的项，每行没有勾选框，行尾提供移除按钮（仅从 `value` 移除，不会删除笔记本或文件）。插件应让 `options` 只包含 `value` 内的路径；`value` 为空时显示 `empty_text`：
      ```json
      {
        "kind": "checklist",
        "id": "selected_notebooks",
        "add_folder": true,
        "value": ["/Users/name/Notes/Work"],
        "empty_text": "点击右上角 + 添加要同步的文件夹",
        "options": [
          { "value": "/Users/name/Notes/Work", "label": "Work", "detail": "~/Notes/Work", "tooltip": "/Users/name/Notes/Work" }
        ]
      }
      ```
    - 普通勾选列表示例：
    ```json
    {
      "kind": "checklist",
      "id": "selected_notebooks",
      "value": ["/Users/name/Notes/Work"],
      "empty_text": "暂无已打开的笔记本",
      "options": [
        {
          "value": "/Users/name/Notes/Work",
          "label": "Work",
          "badge": "当前",
          "detail": "~/Notes/Work",
          "tooltip": "/Users/name/Notes/Work"
        }
      ]
    }
    ```
13. **`group`（并排表单分组）**：`fields` 至少包含 2 个表单项（仅允许 `input`、`secret`、`segmented`、`select`、`folder`、`switch`），宿主自动并排展示；未显式设 `layout`（或 `layout: ""`）的子项默认按 `"stacked"` 排布（`switch` 仍横排），各子项可独立声明 `visible_when`。
14. **`treemap`（磁盘/空间分布图，固定 Bento 布局按字节排序，非严格面积比例）**：`tiles` 为必填非空数组，`id`（同页有多个图时须显式传不同 `id` 以免共享选中状态）、`total_bytes`（非负整数 `uint64`，`0` 或省略时取各瓦片 `bytes` 之和，求和采用 `uint64` 饱和加法防止溢出归零）、`summary` 可选：
    ```json
    {
      "kind": "treemap",
      "id": "storage-map",
      "total_bytes": 15728640,
      "summary": {
        "total_label": "总占用",
        "total_value": "15.0 MB",
        "sub_text": "共 2 类数据",
        "metrics": [{ "label": "文件数", "value": "140" }]
      },
      "tiles": [
        {
          "id": "notes",
          "label": "笔记",
          "detail": "Markdown 正文",
          "bytes": 10485760,
          "file_count": 120,
          "color": "notes",
          "entries": [
            { "name": "Work", "path": "/abs/path/Work", "bytes": 6291456, "count": 72 }
          ]
        },
        {
          "id": "assets",
          "label": "附件",
          "detail": "图片与文档",
          "bytes": 5242880,
          "file_count": 20,
          "color": "assets"
        }
      ]
    }
    ```
    其中 `total_bytes` 与两级 `bytes` 均为无符号整数（负数或小数会解码失败）；`summary` 若存在，`total_value` 必填（`summary.metrics[].tone` 可解码但渲染不消费）；每个 `tile` 的 `id`（唯一）与 `label` 必填，`color` 默认取 `tile.id`（柔和色板键）；每条 `entries` 的 `name` 必填，`path`/`count` 可选（`count <= 0` 汇总时按 `1` 计数）。

15. **`icon_strip`（图标条预览，需 `"item_icons"` 能力）**：不含 `id`，`icons` 为图标数组（格式同 `switch.icon`，最多 32 个，可各带 `tooltip`），宿主按顺序右对齐绘制成顶栏样式的一行；`label` 可选（显示在左侧），`icons` 为空时显示可选的 `empty_text`。不能放入 `group`：
    ```json
    {
      "kind": "icon_strip",
      "icons": [{ "name": "message-square", "tooltip": "反馈" }, { "name": "more", "tooltip": "页面操作" }],
      "empty_text": "未显示任何图标"
    }
    ```

16. **`progress`（独立进度条，需 `"progress_bar"` 能力）**：用于为插件内不同页面或目标展示独立状态与同步/任务进度条；`label` 与 `status` 至少提供一项，`progress` 为可选 `0`–`1` 静态进度，`tone` 为可选状态色（`""` | `"accent"` | `"info"` | `"success"` | `"warning"` | `"danger"`），`tooltip` 为可选悬停详情，`channel` 为可选实时通道 ID（在 `plugin.action` 期间自动接收同通道的 `host.action.progress` 更新并在未定计数阶段展示平滑扫动进度条）：
    ```json
    {
      "kind": "progress",
      "id": "progress_git",
      "channel": "git",
      "label": "Git 仓库同步进度",
      "status": "17:32 · 已是最新",
      "progress": 1.0,
      "tone": "success"
    }
    ```

---

## 6. `entry.js` + `/runtime/block-sdk.js` 通信骨架

宿主内置 `wazero` + `quickjs-ng` 沙盒以 ES module 加载 `entry.js`，并自动注入 `/runtime/block-sdk.js`（同时挂到 `globalThis` 的 `BlockSDK`、`serve`、`callHost`、`notifyHost`、`send`、`log`、`HostRPCError`）。注意：`serve` 与 `callHost` 均为同步调用，请勿传入 `async` 处理函数（Promise 会直接被序列化为空对象）；下例自带 `locale` 切换，可直接通过 `-bilingual` 双语检查：

```javascript
let locale = 'zh';
const tr = (zh, en) => (locale.toLowerCase().startsWith('en') ? en : zh);

serve((method, params) => {
  switch (method) {
    case 'plugin.initialize':
      locale = String(params?.locale || 'zh');
      return { ready: true };
    case 'plugin.render':
      return {
        page: {
          title: tr('示例插件', 'Example Plugin'),
          cards: [
            {
              id: 'main',
              items: [
                {
                  kind: 'kv',
                  rows: [{ label: tr('状态', 'Status'), value: tr('正常', 'OK') }],
                },
              ],
            },
          ],
        },
      };
    case 'plugin.action':
      return { ok: true, tone: 'success', status: tr('已完成', 'Done') };
    case 'plugin.event':
      if (params?.event === 'locale.changed' && params?.locale) {
        locale = String(params.locale);
      }
      return { handled: true };
    case 'plugin.shutdown':
      return { ok: true };
    default:
      return {};
  }
});
```

---

## 7. UI contributions（宿主界面扩展贡献）

插件可通过 `manifest.json` 的 `contributes` 字段在宿主设置页之外挂载顶栏按钮、内置设置标签页分区、命令/快捷键、页面/编辑器/侧栏/标签页右键菜单、左侧栏分区、文件树行角标、文件树自定义图标包、目录忽略项、编辑区矢量/纸纹背景、块装饰器、主题皮肤、离线 WebView 舞台、按标签页隔离的离线文件查看器（`file_viewers`）、右侧边栏面板、状态栏条目、弹窗与系统菜单栏图标。默认放行能力和显式声明要求见 [清单与权限](https://docs.block.cooool.top/zh/plugins/manifest)。

### 7.1 多表面（Surfaces）渲染与状态隔离

- 需要独立设置页时在 `manifest.surfaces` 中填写 `["settings_page"]`（无独立设置页的插件可省略）；`settings_sections`、`panels`、`sidebar_sections`、`dialogs` 会自动启用下列前缀表面：
  - `"settings_section:<id>"`
  - `"panel:<id>"`
  - `"sidebar_section:<id>"`
  - `"dialog:<id>"`
- 宿主调用 `plugin.render` 与 `plugin.action` 时会在 `params.surface` 中传入对应的表面标识，插件按 `surface` 返回各自独立的 `UIPage` 与 `ActionResult`。
- 宿主按 `(plugin_id, notebook_root, surface)` 分别隔离加载态、忙碌/反馈状态、表单值、定时刷新（`refresh_interval_ms`）与笔记本切换感知；停用或卸载插件时会销毁其全部表面视图。

### 7.2 `manifest.contributes` 字段定义

通用校验规则：
- 所有贡献项 `id` 必须匹配正则 `^[a-z][a-z0-9_-]{0,31}$`，且在同一类别内不可重复。
- 所有 `LocalizedText`（`title`、`tooltip` 等）均须同时提供非空 `zh` 与 `en`，且禁止包含 Emoji；所有 `icon`（`DuoIconSpec`）须满足 `view_box == "0 0 24 24"` 且至少包含 1 条 `stroke_paths`；三层路径合计最多 16 条、路径数据合计最多 4096 字节。
- 数量上限：`titlebar_buttons` 3、`settings_sections` 8、`commands` 64、`page_menu` 16、`editor_menu` 16、`sidebar_menu` 16、`tab_menu` 16、`panels` 8、`sidebar_sections` 4、`file_badges` 4、`file_icons` 1、`backdrops` 8、`block_decorators` 8、`themes` 8、`stages` 8、`file_viewers` 16、`status_items` 4、`dialogs` 16、`menubar_items` 2。

1. **`titlebar_buttons`**（最多 **3** 个）：在顶栏拓展工具栏挂载图标按钮。需填写 `id`、`icon`、`tooltip`，且在 `command` 与 `panel` 中**二选一**；可选布尔值 `default_pinned`（默认为 `true`；设为 `false` 时首次安装默认收纳在页面「…」菜单底部的「拓展」区）以及可选右键菜单 `menu`（最多 8 项 `MenuContrib`，含 `id`、`title`、`command` 与可选 `icon`，右键该顶栏按钮时显示在宿主「取消固定」之前）。顶栏不再限制 3 个固定上限，用户可右键取消固定、拖拽排序或拖动拓展工具栏位置。菜单行文字取 `tooltip`（缺省为 `id`），因此务必填写可读的 `tooltip`。
   - `id`（必填）、`icon`（必填 `DuoIconSpec`）、`tooltip`（必填 `LocalizedText`）。
   - `command`（可选）与 `panel`（可选）：**必须且只能二选一**，分别引用同清单 `commands[].id` 或 `panels[].id`（点击时执行命令或切换面板）。
2. **`settings_sections`**：在内置设置标签页末尾追加一张声明式设置分区卡片（单卡片标题与分区标题一致时宿主自动去重）。
   - **允许但不建议**：插件设置应放在插件自己的设置页（`manifest.surfaces: ["settings_page"]`），用户在插件页里就能找到全部选项；只有确实属于宿主某个内置页的单项（极少数）才考虑用本扩展点，且不要把同一组设置在两处重复展示。
   - `id`（必填）、`title`（必填 `LocalizedText`）、`icon`（可选 `DuoIconSpec`，缺省回退 `manifest.icon`）。
   - `tab`（必填）：仅允许 `"ai"` | `"appearance"` | `"folders"` | `"shortcuts"`。
   - 对应渲染表面：`"settings_section:<id>"`。
3. **`commands`**：注册到命令面板并支持默认快捷键。
   - `id`（必填）、`title`（必填 `LocalizedText`）、`icon`（可选 `DuoIconSpec`，缺省回退 `manifest.icon`）。
   - `shortcut`（可选字符串）：例如 `"cmd-alt-p"`。`cmd` 在 macOS 表示 Command，在 Windows/Linux 表示 Ctrl。宿主优先处理内置组合，例如 `cmd-f`、`cmd-,`、`cmd-o`、`cmd-s`、`cmd-shift-p`，以及 Windows/Linux 的 `ctrl-f4`、`f1`、`f2`、`f3`、`shift-f3` 和 `f11`。保留键以 `internal/ui/shortcuts.go` 的 `IsHostReservedShortcut` 为准。
   - `hidden`（可选布尔值，不可与 `shortcut` 同时声明）：设为 `true` 时表示仅用于宿主菜单、按钮或 `menubar_items` 等内部回调，仍可通过 `plugin.command` 正常触发，但不会出现在命令面板、「设置 / 快捷键」及插件设置页底部的「快捷键」分组中，也不参与键盘快捷键监听。
   - **宿主统一快捷键托管**：只要插件声明了非隐藏的 `commands`，宿主会自动将其纳入「设置 / 快捷键」（按插件自动分组，支持按「全部 / 内置 / 插件」筛选），并在该插件独立设置页底部自动注入「快捷键」分组；用户可直接点击录键、按 `Backspace`/`Delete` 清空或一键恢复默认，自定义结果会自动同步到快捷键分发、命令面板以及侧栏/页面/标签页右键菜单，插件无需也不应自行绘制快捷键设置 UI。
4. **`page_menu`**：向页面右上角 `…` 菜单追加条目。Markdown 笔记、代码/HTML/SVG 源码与图片预览等所有页面都会显示。
   - `id`（必填）、`title`（必填 `LocalizedText`）、`command`（必填，须引用已声明的 `commands[].id`）、`icon`（可选 `DuoIconSpec`，缺省回退 `manifest.icon`）。
5. **`editor_menu`**：向编辑器右键菜单追加条目（渲染原生彩色 SVG 图标）。
   - `id`（必填）、`title`（必填 `LocalizedText`）、`command`（必填，须引用已声明的 `commands[].id`）、`icon`（可选 `DuoIconSpec`，缺省回退 `manifest.icon`）。
6. **`sidebar_menu`**（`command` 引用已声明的 `commands[].id`）：向左侧栏文件树右键菜单追加条目。
   - `id`（必填）、`title`（必填 `LocalizedText`）、`command`（必填）、`icon`（可选 `DuoIconSpec`，缺省回退 `manifest.icon`）。
   - `targets`（可选字符串数组，仅 `sidebar_menu` 可用）：`"note"` | `"folder"`，不可重复；省略时为 `["note"]`（只在笔记行显示）。声明 `["note", "folder"]` 可同时出现在文件夹行。
   - 触发时 `context.source` 为 `"sidebar_menu"`；右键笔记时 `context.note` 为其相对路径，右键文件夹时改为 `context.folder`（文件夹相对路径，`note` 为空）。
6.1. **`tab_menu`**（`command` 引用已声明的 `commands[].id`）：向顶栏标签页右键菜单顶部追加条目。
   - `id`（必填）、`title`（必填 `LocalizedText`）、`command`（必填）、`icon`（可选 `DuoIconSpec`，缺省回退 `manifest.icon`）。
   - 触发时 `context.source` 为 `"tab_menu"`，目标是被右键的标签（不一定是当前活动标签）。目标在当前笔记本内时 `context.note` 为其相对路径；笔记本外打开的文件 `note` 为空，只能通过 `context.file`（需 `"notes:path"`）拿到路径。
7. **`panels`**：注册右侧边栏面板（标题栏自动渲染 `icon`）。
   - `id`（必填）、`title`（必填 `LocalizedText`）、`icon`（必填 `DuoIconSpec`）。
   - 对应渲染表面：`"panel:<id>"`。
8. **`sidebar_sections`**（最多 **4** 个）：在左侧栏文件树下方、笔记本切换器上方追加紧凑可折叠声明式卡片。
   - `id`（必填）、`title`（必填 `LocalizedText`）、`icon`（必填 `DuoIconSpec`）、`collapsible`（可选 bool）、`default_collapsed`（可选 bool）。
   - 对应渲染表面：`"sidebar_section:<id>"`。
9. **`file_badges`**（最多 **4** 个）：声明左侧栏文件树笔记行尾角标图标，运行时通过 `host.sidebar.set_badges` 按笔记相对路径推送（单行最多展示 2 个角标，停用或卸载插件立即清除）。
   - `id`（必填）、`icon`（必填 `DuoIconSpec`）、`tooltip`（可选 `LocalizedText`）。
9.1. **`file_icons`**（最多 **1** 个）：声明笔记本、文件与文件夹自定义图标包及原生交互选择器；停用或卸载插件时立即恢复默认图标。
   - `id`（必填）、`pack`（必填，插件目录内相对 `.json` 路径，<= 512 KiB）、`title`（可选 `LocalizedText`）、`picker`（可选 bool，启用点击侧栏/笔记本切换器/顶栏图标打开选择器）、`sync_tabs`（可选 bool，同步在顶栏标签页显示自定义图标）、`context_menu`（可选 bool，默认 `true`，在侧栏文件/文件夹右键菜单显示「更换图标…」）。
   - 图标包 JSON 顶层字段：`schema_version`（固定 `1`）、`categories`（1–16 项，含 `id`、`name`、`icon`）与 `icons`（1–256 项，含 `id`、`category`、`name`、可选 `keywords`，且 `ref` 宿主内置图标名与 `spec` 内联 `DuoIconSpec` 二选一）。
9.2. **`ignored_dirs`** 需要显式声明 `"ui:sidebar"`。列表最多含 32 个目录名，每个 1–128 字节，不能是 `.` 或 `..`，也不能含 `/`、`\` 或 NUL。名字按原样精确匹配。启用的插件可在所有笔记本中将匹配目录及其内容从文件树、工作区扫描和搜索中排除，「显示隐藏文件」开启时同样生效。停用或卸载插件会移除它的忽略项并刷新文件树。
10. **`backdrops`**（最多 **8** 个）：声明编辑区或全屏窗口自定义矢量背景或统一纸纹背景，运行时通过 `host.ui.set_backdrop` 启用、切换或调节（宿主自动钳制透明度在 `0.03`–`0.25` 以保证正文与界面文字清晰可读，停用或卸载插件立即消失）。
    - `id`（必填）、`title`（必填 `LocalizedText`）、`icon`（必填 `DuoIconSpec`）。
    - `pattern`（可选：`"scatter"` | `"grid"` | `"watermark"` | `"corners"` | `"paper_dots"` | `"paper_grid"`，默认 `"scatter"`，其中 `paper_dots` 与 `paper_grid` 为与编辑器行高对齐的纸纹背景）、`density`（可选：`"sparse"` | `"medium"` | `"dense"`，默认 `"medium"`）、`contrast`（可选：`"standard"` | `"high"`，默认 `"standard"`，用于纸纹对比度）、`scope`（可选：`"editor"` | `"window"`，默认 `"editor"`；兼容 `"fullscreen"` 别名并归一化为 `"window"`）、`opacity`（可选：`0.01`–`0.35`，渲染钳制 `0.03`–`0.25`，默认 `0.09`）、`tint`（可选：`"accent"` | `"muted"` | `"warm"` | `"glow"`，默认 `"accent"`）、`dark_glow`（可选 bool，深色主题下提亮为夜光质感）。
11. **`status_items`**：注册底部状态栏条目。
    - `id`（必填）、`text`（可选 `LocalizedText`，作为 `host.status.set` 覆盖前的初始文案；解析后为空白时不显示）、`command`（可选，非空时须引用 `commands[].id`）、`icon`（可选 `DuoIconSpec`）。
12. **`dialogs`**：注册模态弹窗（由 `host.ui.open_dialog` 打开，标题栏渲染图标）。
    - `id`（必填）、`title`（必填 `LocalizedText`）、`width`（可选整数；`0` 或省略默认 `460`，显式指定时须在 `320`–`720` 之间）、`icon`（可选 `DuoIconSpec`，缺省回退 `manifest.icon`）。
    - 对应渲染表面：`"dialog:<id>"`。
13. **`menubar_items`**（最多 **2** 个）：在系统菜单栏放一个图标，Block 窗口不在前台也能用，适合截图上传、快速记录这类随手操作。插件启用后图标出现，停用或卸载后消失。
    - `id`（必填）、`icon`（必填 `DuoIconSpec`）、`tooltip`（必填 `LocalizedText`）。菜单栏图标按系统模板图只画 `stroke_paths` 与 `accent_paths` 的线条，`fill_paths` 不绘制。
    - 点击行为：`command`（点击直接执行，须引用 `commands[].id`）、`menu`（点击弹出菜单，最多 16 条）、`drop`（接收拖放）。`command` 与 `menu` 不能同时声明；三者全省略时校验失败。插件声明了 `settings_page` 且图标有菜单时，菜单末尾自动追加「插件设置…」。
    - `menu[]` 条目：`{"id", "title": LocalizedText, "command", "input"}` 或分隔线 `{"separator": true}`（分隔线不能带其他字段）。`input` 仅接受 `"clipboard"`（须声明 `"system:clipboard_read"` 权限）：点击时宿主读取剪贴板，按 `drop` 的规则过滤后随命令下发（未声明 `drop` 时接收文件、图片与文本）；剪贴板里没有可接收的内容时不执行命令并提示用户。
    - `drop`：`{"command", "accept": ["files", "image", "text"], "extensions": ["png", "jpg"]}`。`command` 必填；`accept` 省略时为 `["files", "image"]`；`extensions` 为小写、不带点的扩展名（最多 32 个），只限制 `files`，省略时接收任意普通文件。拖放目前仅 macOS 支持（以 `ui_capabilities` 含 `menubar_drop` 为准），其余平台图标与菜单照常工作。
    - 被引用的命令同样出现在命令面板，从命令面板触发时没有 `context.files` 等菜单栏字段，插件需自行兜底。
    - 示例：
      ```json
      "menubar_items": [{
        "id": "uploader",
        "icon": {"view_box": "0 0 24 24", "stroke_paths": ["M12 16V5", "M8 9l4-4 4 4", "M5 19h14"]},
        "tooltip": {"zh": "拖入图片即上传", "en": "Drop images to upload"},
        "menu": [{"id": "clipboard", "title": {"zh": "上传剪贴板", "en": "Upload Clipboard"}, "command": "upload", "input": "clipboard"}],
        "drop": {"command": "upload", "accept": ["files", "image"], "extensions": ["png", "jpg", "jpeg", "gif", "webp"]}
      }]
      ```
14. **`block_decorators`**（最多 **8** 个，须在 `manifest.permissions` 中声明 `"ui:appearance"` 或 `"editor:write"`）：按块级隐藏 HTML 注释签名匹配引用/段落/提示块，为其应用通用 Callout 样式与空块占位提示。
    - `id`（必填）、`signature_prefix`（必填，匹配 `^[a-zA-Z0-9][a-zA-Z0-9._:/-]{0,63}$`）、`default_callout`（必填：`"note"` | `"tip"` | `"important"` | `"warning"` | `"caution"`）。
    - `block_kind`（可选：`"quote"` | `"paragraph"` | `"callout"`）、`legacy_tag_prefix`（可选，兼容旧括号前缀）、`callout_by_kind`（可选 `map<string, callout>`）、`empty_placeholder`（可选 `LocalizedText`）。
15. **`themes`**（最多 **8** 个，须在 `manifest.permissions` 中声明 `"ui:appearance"`）：声明外部 JSON 主题皮肤，通过 `host.ui.set_theme_skin` 切换。皮肤 JSON 支持声明 `shell_style`（默认 `"glass"` 液态玻璃浮动外壳，或 `"solid"` 关闭玻璃、切回经典实心 Ocean Paper 外壳），可与 `light`、`dark`、`surfaces`、`fonts`、`chrome_dark`、`quick_note`、`ai_indicator` 组合使用（仅声明 `shell_style` 时无需重复定义配色表）。
    - `id`（必填）、`title`（必填 `LocalizedText`）、`file`（必填，插件目录内相对 `.json` 路径，<= 512 KiB；JSON 须含 `id`、至少定义 `light`/`dark`/`surfaces` 颜色之一，可选 `fonts`、`chrome_dark`、`quick_note`、`ai_indicator`）。
16. **`stages`**（最多 **8** 个，须在 `manifest.permissions` 中声明 `"ui:appearance"`、`"ui:commands"` 或 `"ui:panels"`）：声明全离线插件专属 WebView 舞台（本地资源位于 `web/`，最多 128 个普通文件、单文件校验上限 4 MiB / 服务上限 16 MiB），通过 `host.stage.open` 展示。
    - `id`（必填）、`title`（必填 `LocalizedText`）、`entry`（必填，须为 `web/` 下相对路径，如 `"web/index.html"`）、`full_window`（可选 bool）。
    - **前端运行时与四层外网隔离**：舞台页面运行在只读 `block-plugin://<plugin-id>/...` 协议上，宿主预注入 `window.blockView`（`getInitState()`、`invoke(action, payload)`、`onEvent(fn)`、`close()`，接收 `"stage.state"` / `"theme.changed"` / `"locale.changed"` 及 `host.stage.emit` 事件）并实施四层外网隔离：
      1. 静态校验拒绝 `web/` 内任何文件出现 `http://` 或 `https://` 字面量；
      2. WebView `ContentRules` 拦截所有 `^https?://` 与 `^wss?://` 请求（仅豁免内部 `http://*.block-plugin.localhost/`）；
      3. `OnWillNavigate` 与 `SetWindowOpenHandler` 锁定仅允许当前 `block-plugin://<plugin-id>/` 同源导航且禁止弹窗；
      4. 严格 CSP（`connect-src 'none'; frame-src 'none'; object-src 'none'; script-src 'self'`）并禁用 DevTools。
    - **窗口按钮避让**：`full_window` 舞台会盖住标题栏，宿主在 `:root` 提供 `--stage-titlebar-height`、`--stage-inset-left`、`--stage-inset-right`，并随全屏状态更新（其他舞台均为 `0px`）。顶栏须用左右 inset 避开窗口按钮，并设 `--app-region: drag`（按钮设 `no-drag`）以便拖动窗口。
17. **`file_viewers`**（最多 **16** 个；纯离线查看器无需 `entry.js`/`entry.wasm`，只读时零权限）：声明按标签页隔离的离线 WebView 文件查看器/编辑器。插件启用后，宿主会自动完成三件事：（1）注册进 `FileTypeRegistry`，让侧栏点击、标签页、拖拽及系统「打开方式」打开匹配扩展名的文件时自动进入该插件标签页；（2）接入文件树与标签页的默认格式图标解析；（3）当 `os_assoc` 省略或为 `true` 时，自动同步安全扩展名到 macOS / Windows / Linux 系统「打开方式」（受 `unsafeOSAssocExtensions` 可执行/安装包黑名单保护）；停用或卸载插件时自动注销格式并清理系统「打开方式」。
    - **字段定义**：
      - `id`（必填）：插件内唯一，匹配 `^[a-z][a-z0-9_-]{0,31}$`。
      - `title`（必填 `LocalizedText`）：`{"zh": "...", "en": "..."}`，禁 Emoji。
      - `extensions`（必填数组，1–32 项）：如 `[".csv", ".tsv"]` 或 `["csv", "tsv"]`（自动归一化为小写无点；禁止 `.exe`、`.dmg`、`.app`、`.pkg`、`.dll`、`.so` 等危险系统扩展名）。
      - `entry`（必填字符串）：`web/` 下的相对路径（如 `"web/viewer.html"`；禁止 `..`、符号链接，静态校验禁止 `web/` 中出现 `http://`/`https://` 字面量，最多 128 个普通文件、单文件 <= 4 MiB）。
      - `icon`（可选）：可填内置图标名字符串（如 `"file-code"`、`"table"`、`"book"`）或 Ocean Paper 双色 `DuoIconSpec` 对象。
      - `editable`（可选 bool，默认 `false`）：为 `true` 且插件声明并获批 `"notes:write"` 或 `"system:fs"` 时，解锁 `markDirty` 与 `save`。
      - `os_assoc`（可选 bool，默认 `true`）：开启时自动同步到系统「打开方式」（角色 `Viewer`、等级 `Alternate`）。
      - `priority`（可选整数，`-1000`..`1000`，省略或 `0` 默认 `85`）：数值越大优先级越高；默认 `85` 高于通用内置源码（`80`，如 `.csv`/`.toml`），低于内置富格式（Markdown/PDF/图片/音视频均为 `100`）。
    - **按标签页隔离的 `window.blockView` API**：每个打开的文件标签页独占一个 `block-plugin://<plugin-id>/...` 离线 WebView 实例（LRU 缓存 + 四层外网隔离 + CSP `script-src 'self' 'wasm-unsafe-eval'; connect-src 'self' data: blob:; frame-src 'none'; object-src 'none'`，脚本请写在 `web/*.js` 中并通过 `<script src="viewer.js"></script>` 引入）。宿主将该 WebView 严格锁定到当前标签页绑定的单个文件，**无法越权读写磁盘任意路径**：
      - `await window.blockView.getFileInfo()` -> `{ plugin_id, viewer_id, path, name, ext, size, editable, readonly, theme, dark, locale, palette }`（文件在笔记本内时 `path` 为相对路径，笔记本外仅返回文件名，不泄露本机目录结构）。
      - `await window.blockView.readText()` -> 读取当前绑定文件的 UTF-8 文本（上限 16 MiB）。
      - `await window.blockView.readBase64()` -> 读取当前绑定文件的 Base64 编码内容（上限 32 MiB）。
      - `await window.blockView.getFileUrl()` -> 返回受控同源本地 URL（`"/__block_file__?v=<rev>"`），支持 Range 流式读取当前绑定文件（可用于 `fetch()`、`<img>`、`<audio>`、`<video>` 等）。
      - `await window.blockView.markDirty(bool)` -> 标记当前标签页脏状态（仅 `editable: true` 且具备写权限时可用）。
      - `await window.blockView.save(content)` -> 校验路径与非符号链接后原子写回当前绑定文件，接受 UTF-8 `string` 或 `{ base64: "..." }`（上限 32 MiB；仅 `editable: true` 且具备写权限时可用）。
      - `window.blockView.onThemeChange((t) => ...)` 与 `window.__blockSetTheme = (theme, palette) => ...` -> 亮/暗主题切换时自动回调（`theme` 为 `"light"` 或 `"dark"`，`palette` 含 `{ theme, dark, bg, fg, cardBg, border }`；宿主同时更新 `document.documentElement.dataset.theme`）。
    - **可直接抄用的最小插件模板（零后台进程 `.csv` 查看器）**：
      ```text
      csv-table-viewer/
      ├── manifest.json
      ├── README.md
      ├── README.en.md
      └── web/
          ├── viewer.html
          └── viewer.js
      ```
      `manifest.json`：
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
      `web/viewer.html`：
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
      `web/viewer.js`：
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

### 7.3 `plugin.command` 与工作区 `plugin.event`

1. **`plugin.command`**（Host -> Plugin）
   - 触发来源：命令面板、快捷键、顶栏按钮、页面菜单、编辑器菜单、侧栏右键菜单、标签页右键菜单、状态栏条目或系统菜单栏图标（30 秒超时；若插件未启动，宿主会自动拉起）。
   - 请求 `params`：
     ```json
     {
       "command_id": "toggle_focus",
       "context": {
         "note": "welcome.md",
         "file": "/abs/path/to/notebook/welcome.md",
         "selection": "选中的文本",
         "source": "palette"
       }
     }
     ```
     - `context.note`（可选，缺省时由宿主填充当前活动笔记相对路径；`sidebar_menu` / `tab_menu` 时为右键目标的相对路径，目标不在当前笔记本内时为空）。
     - `context.folder`（可选，仅 `sidebar_menu` 右键文件夹行时下发，文件夹相对路径）。
     - `context.file`（可选，仅当插件持有 `"notes:path"` 时下发）：目标的本机绝对路径。菜单类来源为右键目标，其余来源为当前活动标签；包括代码、图片等非 Markdown 文件与笔记本外打开的文件。没有打开的标签时为空。
     - `context.selection`（可选，仅当插件持有 `"editor:read"` 时下发）。
     - `context.source`（`"palette"` | `"shortcut"` | `"titlebar"` | `"page_menu"` | `"editor_menu"` | `"sidebar_menu"` | `"tab_menu"` | `"status"` | `"menubar"` | `"menubar_drop"`）。`"menubar"` 为点击菜单栏图标或其菜单条目，`"menubar_drop"` 为拖放到图标上。
     - 菜单栏来源额外下发：`context.menubar_item`（图标 `id`）、`context.payload`（动态菜单条目的 `payload`）、`context.kind`（`"files"` | `"image"` | `"text"`，仅拖放或 `input: "clipboard"` 时）、`context.files`（本机绝对路径，最多 50 个）、`context.text`（最多 64 KiB）。
     - 一次拖放或粘贴只下发一种内容，优先级为文件、图片、文本（从 Finder 拖文件时附带的文件名文本会被忽略）。图片数据（截图、网页图片）由宿主存为 PNG 后以 `files` 下发，`kind` 为 `"image"`；这些临时文件位于插件专属目录，超过 24 小时自动清理，需要保留时请自行复制。
   - 返回 `result`：`{"ok": true, "tone": "info", "status": "已执行", "body": "可选正文", "action": {"id": "open_settings", "label": "查看"}, "show_plugin_icon": true, "copy_text": "https://..."}`（字段均可选；`status` 非空时宿主会在右上角弹出对应 `tone` 的通知横幅，`tone` 支持 `"info"` / `"success"` / `"warning"`(`"warn"`) / `"error"`(`"danger"`)，默认 `"info"` 并自动附带插件图标，传 `"show_plugin_icon": false` 改用内置类型图标）。
     - `copy_text`（须声明 `"system:clipboard_write"` 权限）：宿主把这段文本写入系统剪贴板，适合上传后返回链接。命令结束时 Block 可能在后台，插件无法调用需要窗口焦点的剪贴板接口，请用本字段。
     - 菜单栏来源的命令在 Block 窗口处于前台时以 Toast 提示 `status`，否则改为系统通知。
     - 菜单栏来源的命令执行期间，图标旁显示 `…`；结束后 `status` 会在图标旁短暂显示约 4 秒（超长截断，悬停可看全文），系统通知关闭时用户也能看到反馈。命令无 `status` 时直接恢复插件自己的标题。

2. **工作区 `plugin.event`**（Host -> Plugin，需 `"events:workspace"`）
   - 仅向**已启动运行中**的插件派发（5 秒超时），宿主**不会**为这类事件冷启动已停止的插件。
   - 请求 `params`：`{"event": "<事件名>", "timestamp": "2026-11-20T02:00:00Z", ...}`
     - `"note.opened"`：携带 `{"path": "<当前打开笔记相对路径>"}`（申请 `events:workspace` 即可收到当前打开笔记的相对路径，无需 `notes:read`）。
     - `"theme.changed"`：携带当前主题信息（如 `{"theme": "light"|"dark"}`）。
     - `"locale.changed"`：携带当前语言（如 `{"locale": "zh"|"en"}`）。
   - 返回 `result`：`{"handled": true}`（可选）。

### 7.4 通用 UI 贡献宿主方法（Plugin -> Host）

> 注：下述标注「`ui:*`（默认放行，无需声明）」的方法在宿主运行时按对应权限校验，但因属于默认放行权限，通常无需在 `manifest.permissions` 中重复声明；明确标注「须显式声明」或涉及编辑器读写的方法必须声明在 `manifest.permissions` 中。完整 77 个 `host.*` 方法索引见 [宿主方法总表](https://docs.block.cooool.top/zh/plugins/protocol-and-ui#宿主方法总表)。

1. **`host.titlebar.set_button`**（代码检查 `"ui:titlebar"`，默认放行，无需显式声明；需在 `contributes.titlebar_buttons` 中声明 `id`）
   - 参数：`{"id": "<button_id>", "badge": "3", "active": true}`（`id` 必填且须为本插件声明的 `titlebar_buttons[].id`；`badge` 可选，会去首尾空白并截断至最多 3 个 Unicode 字符；`active` 可选布尔值）。
   - 返回：`{"ok": true}`。
2. **`host.status.set`**（代码检查 `"ui:status"`，默认放行，无需显式声明；需在 `contributes.status_items` 中声明 `id`）
   - 参数：`{"id": "<item_id>", "text": "Synced", "tooltip": "上次同步 10:00", "icon": {...}, "show_plugin_icon": true, "clear_icon": false}`（`id` 必填且须为本插件声明的 `status_items[].id`；`text` 禁止含 Emoji 并截断至 40 个字符；`tooltip` 截断至 200 个字符；`icon` / `show_plugin_icon` / `clear_icon` 均为可选）。
   - 返回：`{"ok": true}`。
5. **`host.ui.toast`**（无需权限，开放给所有插件）
   - 在窗口右上角（顶栏下方、固定宽 360px、最多同时叠放 3 条、总队列 6 条、单插件上限 4 条且相同内容自动合并去重）弹出应用内全局通知横幅，与主应用共用同一套视觉与队列。需要操作系统原生通知中心横幅时请使用 `host.system.notify`。
   - **最简调用（只传一句话）**：
     ```json
     {"message": "已复制路径"}
     ```
   - **完整调用（除 `message` 外全部可选）**：
     ```json
     {
       "message": "同步失败",
       "body": "网络超时，30 秒后自动重试。",
       "tone": "error",
       "action": {"id": "open_sync", "label": "查看", "payload": {"tab": "log"}}
     }
     ```
   - 字段与行为：
     - `message`：必填非空白（截断至 160 字符）。仅传 `message` 且一行能放下时呈紧凑单行居中样式，较长时最多显示 2 行；同时传 `body` 或 `action` 时 `message` 作为加粗单行标题，`body`（可选，截断至 1000 字符）作为常规正文最多显示 4 行、超出截断并在悬停时提示全文。
     - `tone`：可选，支持 `"info"`（默认）、`"success"`、`"warning"` / `"warn"`、`"error"` / `"danger"`。
     - **图标保证**：每条横幅必定带图标——优先使用显式传入的 `icon`；否则默认自动使用插件 `manifest.icon`（无需再传 `show_plugin_icon: true`）；显式传 `"show_plugin_icon": false` 时改用宿主内置类型图标（✓ / ! / × / i）。
     - **停留与交互**：`info` / `success` 4 秒自动收起，`warning` 6 秒自动收起，`error` 及带 `action` 的横幅不自动消失（须手动关闭）；鼠标悬停时暂停倒计时。
     - `action`：可选单个按钮（`id` 匹配 `^[a-z][a-z0-9_-]{0,31}$`，`label` 非空、禁 Emoji、截断至 24 字符，可选 `payload` 对象）。用户点击后关闭横幅并回调 `plugin.action`（`surface: "toast"`，`action_id: action.id`，`values: action.payload`）。
   - 返回：`{"ok": true, "shown": true|false, "queued": true|false}`（`shown: true` 表示已立即上屏，`queued: true` 表示已进入等待队列，两者均为 `false` 表示因队列限流被丢弃）。
5.1. **`host.ui.open_settings`**（无需权限；需先检查 `ui_capabilities` 包含 `"open_settings"` 且插件声明了 `"settings_page"`）
   - 参数：`{}`。直接打开当前插件的设置页，适合在 `surface: "toast"` 的动作回调中引导用户查看详情或配置。
   - 返回：`{"ok": true}`（无宿主 UI 时返回 `-32005`）。
6. **`host.ui.open_dialog` / `host.ui.close_dialog`**（代码检查 `"ui:notify"`，默认放行，无需显式声明；需在 `contributes.dialogs` 中声明 `id`）
   - 参数：`{"id": "<dialog_id>"}`（`id` 须为本插件声明的 `dialogs[].id`）。
   - 返回：`open_dialog` 在宿主成功打开后返回 `{"ok": true, "dialog_token": "dlg-..."}`（无宿主 UI 时返回 `-32005`），且用户在对应 `dialog:*` 表面触发 `plugin.action` 时宿主会随参数附带当前活动弹窗实例的 `"dialog_token"`（同一打开实例内的多次动作复用同一个令牌），插件可核对来源表面与当前弹窗实例；`close_dialog` 返回 `{"ok": true}`。
7. **`host.ui.open_panel` / `host.ui.close_panel` / `host.ui.toggle_panel`**（代码检查 `"ui:panels"`，默认放行，无需显式声明；需在 `contributes.panels` 中声明 `id`）
   - 参数：`{"id": "<panel_id>"}`（`id` 须为本插件声明的 `panels[].id`）。
   - 返回：`open_panel` / `close_panel` 返回 `{"ok": true}`；`toggle_panel` 返回 `{"ok": true, "open": true|false}`（由宿主原子切换并回传当前开关态，避免插件自维护状态与宿主关闭按钮失步）。
   - 动画：无论从哪里唤起，面板都由宿主按与自身侧栏一致的系统原生动效（macOS / Windows / Linux 各自曲线）展开与收起，插件无需也无法自行做面板动画。
8. **`host.ui.refresh`**（无需权限，仅要求目标表面属于 `"settings_page"` 或本插件 `contributes` 声明的表面）
   - 参数：`{"surface": "panel:outline"}`（异步触发对应表面的后台 `plugin.render` 重绘；用户在当前笔记本中尚未打开过的表面不会渲染，首次打开时自然加载最新内容）。
   - 返回：`{"ok": true}`；若调用时的笔记本上下文与当前打开笔记本不匹配，可能返回 `{"ok": true, "skipped": true}`。
9. **`host.sidebar.set_badges` / `host.sidebar.get_badges`**（代码检查 `"ui:sidebar"`，默认放行，无需显式声明；`set_badges` 另需在 `contributes.file_badges` 中声明 `badge_id`）
   - `host.sidebar.set_badges` 参数：`{"badge_id": "review-mark", "notebook_root": "/abs/path/to/notebook", "clear": false, "patch": false, "entries": {"welcome.md": {"text": "2", "tooltip": "含 2 处标记", "tone": "accent"}}}`（`notebook_root` 可选，省略时取当前笔记本；`entries` 最多 512 项，相对路径不可包含 `..` 或 `:`，`text` 禁 Emoji 且 <= 4 字符，`tooltip` 禁 Emoji 且 <= 120 字符，`tone` 支持 `"accent"` | `"success"` | `"warning"` | `"danger"`；`patch: true` 时传 `null` 可删除单项，`clear: true` 一键清空；按插件与笔记本持久化于 `contrib-state.json`）。
   - `host.sidebar.get_badges` 参数：`{"badge_id": "review-mark", "notebook_root": "..."}` -> 返回 `{"entries": {...}}`。
9.1. **`host.sidebar.set_file_icons` / `host.sidebar.get_file_icons`**（代码检查 `"ui:sidebar"`，默认放行，无需显式声明；`set_file_icons` 另需声明 `contributes.file_icons`）
   - `host.sidebar.set_file_icons` 参数：`{"notebook_root": "/abs/path/to/notebook", "clear": false, "patch": false, "entries": {".": {"icon": "book", "tint": "blue"}, "welcome.md": {"icon": "wave", "tint": "blue"}}, "prefs": {"picker": true, "sync_tabs": true, "context_menu": true}}`（`notebook_root` 省略时取当前笔记本；`"."` 表示笔记本自身图标，其余为笔记本内相对路径；`entries` 最多 2048 项，`icon` 须存在于图标包，`tint` 支持 `"none"` | `"blue"` | `"teal"` | `"green"` | `"amber"` | `"red"` | `"purple"`；`patch: true` 时传 `null` 删除单项，`clear: true` 清空当前笔记本映射；`prefs` 覆盖选择器、标签页同步与侧栏右键菜单开关；文件重命名/移入回收站时宿主自动同步路径）。
   - `host.sidebar.get_file_icons` 参数：`{"notebook_root": "..."}` -> 返回 `{"notebook_root": "...", "entries": {...}, "recent": [...], "prefs": {"picker": true, "sync_tabs": true, "context_menu": true}}`。
9.2. **`host.sidebar.set_ignored_dirs` / `host.sidebar.get_ignored_dirs`** 需要显式声明 `"ui:sidebar"`。参数和返回值见 [双向 JSON-RPC 2.0 协议](https://docs.block.cooool.top/zh/plugins/protocol-and-ui)。
10. **`host.editor.selection`**（需 `"editor:read"`，参数 `{}`）
    - 返回：`{"note": "welcome.md", "text": "选中文本", "has_focus": true}`（编辑器不可用时返回 `-32005`）。
11. **`host.editor.insert`**（需 `"editor:write"`）
    - 参数：`{"text": "插入内容", "note": "welcome.md", "mode": "replace"|"insert"}`（**`text` 必填字符串**，省略或传 `null` 直接返回 `-32602`，不会误删当前选区；按 Markdown 解析为原生块后插入，并在写入磁盘时保留块级隐藏 HTML 注释签名且立即落盘，避免编辑器未保存状态与 `host.notes.read/write` 竞争；`mode` 默认 `"replace"` 替换当前选区，传 `"insert"` 时将选区折叠到末尾后再插入、不覆盖选中正文；`note` 可选：给定时主线程联合校验运行时存活、笔记本代次与绝对路径；在 `plugin.command` 处理期间省略时默认绑定发起命令的笔记，若右键菜单命令的目标是文件夹或笔记本外文件则直接返回 `-32004` 拒绝写入，不会落入其他活动标签页。`text` 上限 4 MiB，超限返回 `-32602`，宿主没有编辑器返回 `-32005`；没有打开的笔记或插入失败返回 `-32004`）。
    - 返回：`{"ok": true}`。
12. **`host.menubar.set`**（代码检查 `"ui:menubar"`，默认放行，无需显式声明；需在 `contributes.menubar_items` 中声明 `id`）
    - 参数：`{"id": "<item_id>", "title": "3", "tooltip": "上传中", "menu": [{"id": "r1", "title": "shot.png", "subtitle": "https://...", "command": "copy_link", "payload": "https://..."}, {"separator": true}], "clear_menu": false}`（`id` 必填且须为本插件声明的 `menubar_items[].id`，其余字段可选，省略的字段保持原值）。
    - `title`：图标右侧的短文字（禁止 Emoji，截断至 16 个字符，传 `""` 清除）；`tooltip`：覆盖清单里的提示（截断至 200 个字符）。
    - `menu`：动态条目，整体替换上一次的动态条目，显示在静态 `menu` 下方（最多 20 条）。`title` 必填（截断至 60 个字符），`subtitle` 可选（截断至 80 个字符）；`command` 须引用 `commands[].id`，省略时条目置灰；`payload` 为最多 4096 字节的字符串，点击时作为 `context.payload` 随命令下发。`clear_menu: true` 清空动态条目。
    - 动态内容只保存在内存中。宿主按需启动插件，Block 重开后要等插件首次运行（如 `plugin.initialize`）重新推送，动态条目才会恢复。
    - 返回：`{"ok": true}`。
13. **`host.ui.set_background_error` / `host.ui.clear_background_error`**（无需权限）
    - `host.ui.set_background_error`：在设置侧栏插件项与顶栏错误胶囊展示后台告警或错误（每插件最多 32 个 `key`，默认 `"default"`）：`{"key", "label", "detail", "retry_action", "retry_label", "retry_payload", "severity": "danger"|"warning"}`（`label` 必填且 <= 120 字，禁 Emoji）-> `{"ok": true, "key"}`。
    - `host.ui.clear_background_error`：`{"key"}`（省略 `key` 清空本插件全部后台错误）-> `{"ok": true}`。
14. **`host.ui.theme_skin_state` / `host.ui.set_theme_skin`**
    - **运行时权限**：两个方法均检查 `"ui:appearance"`（默认放行权限，未声明时也会在运行时放行）。
    - **清单校验**：仅当插件声明非空 `contributes.themes` 时，清单加载/校验才强制要求在 `manifest.permissions` 中显式声明 `"ui:appearance"`。
    - **各方法对贡献项的要求**：
      - `host.ui.theme_skin_state`（`{}`）：**不要求** `contributes.themes`，未声明 `themes` 的插件也可凭默认权限调用，返回 `{"id", "enabled", "skin_id"}`（`skin_id` 可选，仅在有激活皮肤时返回；无激活皮肤时 `enabled` 为 `false`）。
      - `host.ui.set_theme_skin`（`{"id", "enabled": true|false}`）：**须声明 `contributes.themes`**；应用或关闭声明的主题皮肤并持久化于 `contrib-state.json`，同时停用其他插件皮肤。
15. **`host.stage.*`**
    - **运行时权限**：四个方法均检查 `"ui:appearance"` / `"ui:commands"` / `"ui:panels"` 之一（三者均属默认放行权限，未声明时也会在运行时放行）。
    - **清单校验**：仅当插件声明非空 `contributes.stages` 时，清单加载/校验才强制要求在 `manifest.permissions` 中显式声明 `"ui:appearance"`、`"ui:commands"` 或 `"ui:panels"` 之一。
    - **各方法对贡献项的要求**：
      - `host.stage.open`（`{"id", "route", "state"}` -> `{"ok": true, "open": true, "stage": {...}}`）与 `host.stage.emit`（`{"id", "event", "payload"}` -> `{"ok": true}`）：**须声明 `contributes.stages`**（`route` 兼容别名 `room`；`state` 与 `payload` 均接受合法 JSON 且上限 2 MiB）。
      - `host.stage.close`（`{"id"}`）与 `host.stage.state`（`{}`）：**不要求** `contributes.stages`，未声明 `stages` 的插件也可凭默认权限调用；当前插件没有打开中的舞台时，分别返回 `{"ok": true, "closed": false}` 与 `{"open": false}`（有打开舞台时 `host.stage.state` 返回 `{"open": true, "stage_id", "route", "state"}`）。

### 7.5 编辑区背景能力（`host.ui.backdrop` / `host.ui.set_backdrop`）

以下接口用于控制声明在 `contributes.backdrops` 中的编辑区或全屏窗口矢量/纸纹背景（代码检查 `"ui:appearance"`，默认放行，无需显式声明；`set_backdrop` 需声明 `contributes.backdrops`）：

- **`host.ui.backdrop`**（参数 `{}`）：返回本插件当前持久化的背景状态 `{"id": "...", "enabled": true, "pattern": "scatter"|"grid"|"watermark"|"corners"|"paper_dots"|"paper_grid", "density": "sparse"|"medium"|"dense", "contrast": "standard"|"high", "scope": "editor"|"window", "opacity": 0.09, "tint": "accent", "dark_glow": false}`。
- **`host.ui.set_backdrop`**（参数：`{"id": "...", "enabled": true, "pattern": "paper_dots", "contrast": "standard", "scope": "editor", "density": "medium", "opacity": 0.10, "tint": "accent", "dark_glow": false}`，未传的样式字段保留同 `id` 已有值或清单默认值）：实时更新编辑区矢量或行高对齐纸纹背景并持久化于 `contrib-state.json`，`scope` 支持 `"editor"`（默认，仅居中正文列）或 `"window"`（兼容 `"fullscreen"` 别名，铺满整块编辑区画布与空白页，不侵入侧边栏与顶栏；以画布边框作为第 0 条原点线，首个方格/圆点不压边框，自动避开大纲目录刻度且各类弹窗、菜单、悬浮面板保持隔离），停用插件时自动失效，返回归一化后的状态对象。

---

## 8. 语言扩展规范（`contributes.languages` + `grammars/*.json`）

语言扩展插件用于为 Block 补充代码语法高亮与编辑辅助，采用**纯声明式、零子进程、零权限**模型在宿主机内直接运行：

- **零进程与零权限**：当 `manifest.category` 为 `"language"`、`contributes.languages` 非空、且未声明 `entry`、`permissions`（必须为空数组，即使只填 `"storage"` 也会失去免入口资格）、`surfaces` 以及 `contributes` 中除 `languages` 外的任何运行时贡献（包括 `titlebar_buttons`、`settings_sections`、`commands`、`*_menu`、`panels`、`sidebar_sections`、`file_badges`、`file_icons`、`backdrops`、`block_decorators`、`themes`、`stages`、`status_items`、`dialogs`、`menubar_items`）时，插件以纯声明式模式加载，不启动任何运行时或子进程，安装页也不展示危险权限提示。
- **双场景同步生效**：编译后的语法同时作用于**打开其他文件夹时的源码编辑器**与 **Markdown 代码块**（按 `aliases` 与 `id` 匹配语言标识）。
- **内置语言与覆盖顺序**：主程序已内置 C、C++、C#、Java、Kotlin、Scala、Groovy/Gradle（含 `Jenkinsfile`）、Swift、Dart、Go（含 `go.mod` / `go.sum`）、Rust、Python（含 `requirements.txt`）、Ruby、PHP、Lua、R、Elixir、HEEx/EEx、JavaScript、TypeScript、HTML、Vue、Svelte、Astro、Handlebars/Mustache、EJS、Go/Helm 模板、CSS/SCSS/Less、JSON/JSONC/JSONL、YAML（含 Clash/Stash `.stoverride`）、TOML、INI/Properties/systemd/xcconfig、Dotenv（`.env` / `.env.*`）、Surge/代理规则（`.sgmodule` / `.lpx` / `.plugin` / `.module` / `.list` 及 Surge `.conf`）、Nginx、Apache/htaccess、HAProxy、Caddyfile、SSH Config、Crontab、Procfile、Ignore（`.gitignore` 等）、Hosts、HTTP 请求、XML（含 `.ps1xml`）、Property List（含 `.entitlements` / `.strings` / `.pbxproj`）、SQL、Prisma、GraphQL、Protobuf、Thrift、Shell、PowerShell、Windows Batch、Dockerfile、Makefile、CMake、Justfile、HCL、Nix、Zig、ERB、Jinja、Diff、Markdown 等常用语言，无需安装插件；语言扩展只需覆盖小众语言。已启用插件声明的文件名、后缀或标识与内置语言重名时，**插件优先**。
- **生命周期**：首次安装纯声明式语言扩展时**自动启用**；纯声明式语言扩展不占用侧栏设置页，可在应用商店详情页管理与卸载（卸载或停用后编辑器与代码块高亮**实时生效**，移除对应语言注册）。若插件声明了运行时入口、权限或界面表面，则遵循 [清单与权限](https://docs.block.cooool.top/zh/plugins/manifest) 的「字段约束」与交互式插件生命周期。已安装的旧版 Go Modules 和 Property List 扩展仍可管理，并按安装来源显示认证状态。卸载后由主程序提供高亮。
- **大代码块**：Markdown 代码块含超长单行时会使用基础高亮。整个代码块超过大小上限时会按纯文本显示，以保持编辑响应。
- **系统「打开方式」自动关联**：已启用插件声明的文件后缀会自动同步到 Windows、macOS、Linux 的系统「打开方式」菜单（仅靠 `filenames` 匹配的规则不注册；宿主打包期与运行期关联机制见下文「宿主打包期文件关联集成（主仓维护参考）」）。

### 8.1 `contributes.languages` 字段定义

`contributes.languages` 为对象数组，单插件最多声明 **16** 个语言条目；所有条目均须符合以下字段与约束：

| 字段 | 必填 | 类型与约束 |
| --- | --- | --- |
| `id` | 是 | 字符串，匹配 `^[a-z][a-z0-9_-]{0,31}$`，同一插件内不可重复 |
| `name` | 是 | `LocalizedText`（`zh` 与 `en` 均必填非空，禁止含 Emoji） |
| `extensions` | 与 `filenames` 至少其一 | 字符串数组，最多 **16** 项，不可重复；每项匹配 `^\.[a-z0-9][a-z0-9._-]{0,23}$`（小写点号前缀，如 `".plist"`、`".d.ts"`；匹配文件时按最长后缀优先，例如 `".d.ts"` 优先于 `".ts"`） |
| `filenames` | 与 `extensions` 至少其一 | 字符串数组，最多 **16** 项，不可重复；纯文件基本名（非空、`<= 64` 字节、不含 `/ \ :`，不可为 `.` 或 `..`） |
| `aliases` | 否 | 字符串数组，最多 **16** 项，不可重复；每项匹配 `^[a-z0-9][a-z0-9._+-]{0,31}$`（用于 Markdown 代码块围栏标识） |
| `display_tags` | 否 | 字符串数组，最多 **8** 项；每项去空白后非空且 `<= 24` 字节、禁止含 Emoji。用于商店列表与详情页展示；省略时优先回退 `filenames`，若为空则回退 `extensions`（商店索引 `file_extensions` 跨语言去重后最多保留 **6** 个） |
| `grammar` | 是 | 字符串，插件目录内相对 `/` 分隔路径，须以 `.json` 结尾，禁止以 `/` 开头、禁止含 `\` 或 `:`、禁止 `..` 路径逃逸；单文件大小上限 **256 KiB** |

### 8.2 `grammars/*.json` Schema（RE2 有状态行分词器）

Grammar JSON 采用严格解码：**禁止重复键、禁止未知字段**。

#### 顶层字段

| 字段 | 必填 | 类型与约束 |
| --- | --- | --- |
| `schema_version` | 是 | 固定整数 `1` |
| `line_comment` | 否 | 字符串，单行注释前缀（如 `"//"`、`"#"`） |
| `block_comment` | 否 | 2 元素字符串数组 `[open, close]`（如 `["<!--", "-->"]`） |
| `word_chars` | 否 | 字符串，追加到标识符词边界的额外字符集（如 `".-/"`） |
| `tab_size` | 否 | 整数，`0`–`16`（`0` 表示沿用编辑器默认） |
| `hard_tabs` | 否 | 布尔值，是否优先使用硬制表符 `\t`（默认 `false`） |
| `brackets` | 否 | `[open, close]` 二元组数组，用于括号匹配高亮 |
| `auto_close` | 否 | `[open, close]` 二元组数组，用于输入时自动闭合括号/引号 |
| `initial_state` | 否 | 字符串，初始状态名，省略时默认为 `"root"`；必须存在于 `states` 中 |
| `states` | 是 | 对象（`map[string][]GrammarRule`），至少 **1** 个、最多 **63** 个状态；状态名匹配 `^[a-zA-Z_][a-zA-Z0-9_-]{0,31}$`；每状态最多 **128** 条规则，全部状态合计最多 **512** 条规则；状态栈最大深度 **9** 层（超深时退化为替换当前栈顶） |
| `sample` | 否 | 字符串，用于设置页/详情页的语法高亮预览示例 |

#### `GrammarRule` 字段

| 字段 | 必填 | 类型与约束 |
| --- | --- | --- |
| `match` | 是 | 非空 RE2 正则表达式字符串；编译时自动以 `\A(?:...)` 锚定到当前行扫描位置 |
| `line_start` | 否 | 布尔值，默认 `false`；设为 `true` 时该规则仅在整行第 0 列（`pos == 0`）尝试匹配，用于整行行首定界符（如 frontmatter `---`、PowerShell here-string 结束符）而不改变已有规则的 `^` 语义 |
| `token` | 否 | 字符串，合法 Token 名称之一（见下表，大小写不敏感） |
| `captures` | 否 | 对象（`map[string]string`），键为 `"1"`–`"16"` 的捕获组编号（不可超过 `match` 的子表达式数量），值为合法 Token 名称 |
| `next` | 否 | 字符串，切换到指定状态名（须存在于 `states` 中） |
| `push` | 否 | 字符串，将指定状态名压栈并进入（须存在于 `states` 中） |
| `pop` | 否 | 布尔值，`true` 时弹栈返回上一状态（栈空时回到初始状态） |

规则约束：`token`、`captures`、`next`、`push`、`pop` 至少设置其一；`next`、`push`、`pop` 至多设置其一；零长度匹配仅在发生状态转移时允许，连续零步循环上限为 **8** 次。

扫描器行为说明：
- 每一步仅在当前剩余切片 `line[pos:]` 上匹配 `\A(?:match)`，因此 `^` 等价于当前扫描位置而非整行行首，`\b` 也会把 `line[pos:]` 开头视为词边界；为避免关键字规则误标标识符后缀（如 `untrue` 中的 `true`），请在关键字规则之后放置整词标识符规则（如 `[A-Za-z_][A-Za-z0-9_]*`）。
- 若当前位置无任何规则命中，扫描器消耗 **1 个 UTF-8 字符**并输出 `text`，然后继续前进。
- 当 `pos == len(line)` 到达行尾时循环直接结束，且空行会直接返回而不运行规则；因此行尾不会触发零宽 `$` 退栈，也不要假设单行临时状态能在空行自动弹出。单行结构应在同一条规则内消费完行内内容（不压入跨行状态），仅对真正跨行的块结构（如多行注释、多行字符串）使用 `push`/`pop`。

#### 全部合法 `token` 名称（共 25 个）

- 基础与标识符：`text`、`keyword`、`type`、`function`、`variable`、`property`、`constant`
- 字面量与注释：`number`、`string`、`escape`、`regexp`、`comment`
- 语法符号与标记：`operator`、`punctuation`、`tag`、`attribute`、`meta`
- 文档与差异状态：`heading`、`emphasis`、`strong`、`link`、`code`、`inserted`、`deleted`、`invalid`

### 8.3 可复制的精简示例

目录结构：

```text
example-lang/
├── manifest.json
├── README.md
├── README.en.md
└── grammars/
    └── conf.json
```

`manifest.json`：

```json
{
  "app": "blockmd",
  "schema_version": 1,
  "id": "example-lang",
  "category": "language",
  "name": {
    "zh": "示例配置语言",
    "en": "Example Config"
  },
  "version": "1.0.0",
  "author": "Your Name",
  "repo": "your-org/example-lang",
  "summary": {
    "zh": "为 .conf 配置文件提供语法高亮",
    "en": "Syntax highlighting for .conf configuration files"
  },
  "permissions": [],
  "surfaces": [],
  "contributes": {
    "languages": [
      {
        "id": "example-conf",
        "name": {
          "zh": "示例配置",
          "en": "Example Config"
        },
        "extensions": [".conf"],
        "filenames": ["example.conf"],
        "aliases": ["conf", "example-conf"],
        "display_tags": [".conf"],
        "grammar": "grammars/conf.json"
      }
    ]
  },
  "icon": {
    "view_box": "0 0 24 24",
    "fill_paths": ["M5.5 3.5h8.5l4.5 4.5v12.5a1.5 1.5 0 0 1-1.5 1.5H7a1.5 1.5 0 0 1-1.5-1.5v-17Z"],
    "stroke_paths": [
      "M5.5 3.5h8.5l4.5 4.5v12.5a1.5 1.5 0 0 1-1.5 1.5H7a1.5 1.5 0 0 1-1.5-1.5v-17Z",
      "M14 3.5V8h4.5"
    ],
    "accent_paths": ["M9 12.5h6", "M9 16h4"]
  }
}
```

`grammars/conf.json`：

```json
{
  "schema_version": 1,
  "line_comment": "#",
  "tab_size": 2,
  "brackets": [["[", "]"], ["{", "}"]],
  "auto_close": [["\"", "\""], ["[", "]"]],
  "initial_state": "root",
  "states": {
    "root": [
      { "match": "#.*$", "token": "comment" },
      { "match": "\\[[^\\]]+\\]", "token": "heading" },
      { "match": "\"(?:\\\\.|[^\"\\\\])*\"", "token": "string" },
      { "match": "([A-Za-z_][A-Za-z0-9_.-]*)(\\s*=)", "captures": { "1": "property", "2": "operator" } },
      { "match": "(?:true|false|null)\\b", "token": "constant" },
      { "match": "[A-Za-z_][A-Za-z0-9_]*", "token": "text" },
      { "match": "[0-9]+(?:\\.[0-9]+)?\\b", "token": "number" },
      { "match": "[ \\t]+", "token": "text" }
    ]
  },
  "sample": "# Example config\n[server]\nhost = \"127.0.0.1\"\nport = 8080\ntls = true"
}
```

### 8.4 宿主打包期文件关联集成（主仓维护参考）

主程序内置支持的全部语言与格式，以及已启用/停用/卸载的语言扩展，都会自动汇总并同步到 Windows、macOS、Linux 的系统「打开方式」菜单，均无需人工维护清单；仅靠 `filenames` 匹配的规则不会注册到系统菜单：

- **macOS**：打包期通过 `cmd/block-fileassoc` 自动生成主程序 `Info.plist`；运行期维护按安装路径隔离的隐形中转应用（`dev.eachann.block.associations.<hash>`），原子交换更新并跳过主程序 `Info.plist` 与 `public.plain-text` 已接管的类型。
- **Windows**：打包期通过 `cmd/block-fileassoc` 自动生成 NSIS 机器级 `Block.Machine.Document` 的 `OpenWithProgids`；用户版安装与运行期按安装形态分别注册 `Block.User.Document`、`Block.Machine.User.Document` 或按路径哈希隔离的 `Block.Portable.<hash>`，仅写入 `OpenWithProgids` 而不抢占默认程序。
- **Linux**：`.deb` 安装后在 `postinst` 降权为安装用户执行 `--sync-user-linux-file-associations`，并通过 `/etc/xdg/autostart/block-fileassoc.desktop` 覆盖其他桌面用户，确保首次启动前即可出现在文件管理器「打开方式」中；用户脚本安装通过 `cmd/block-fileassoc -install-linux-desktop` 写入独立 `block-user.desktop`；AppImage 为避免外部集成器在无默认程序保护的情况下写入静态 `MimeType=` 劫持既有默认关联，在首次运行或显式执行 `--sync-user-linux-file-associations` 时完成受保护注册。所有 Linux 注册均按安装路径隔离 `NoDisplay=true` 入口，并在写入前对非 Block 默认程序加钉保护（跨实例共享引用计数、支持 `mimeapps.list` 符号链接保真与断电恢复）。

---

## 9. 本地协议检查命令

```bash
CGO_ENABLED=0 go -C /path/to/block run ./cmd/block-plugin-check [-bilingual] /绝对路径/到你的插件目录
```

`-bilingual` 须放在目录路径之前，单次只接收一个插件目录。终端输出 `[PASS] Plugin "<id>" passed all Block App Store checks.` 且退出码为 `0` 表示本地协议检查通过。若清单声明了已默认放行的权限（如 `storage`、`ui:*`、`system:notify`、`system:badge`），校验器会输出 `[WARN]` 提示删减（不阻断通过；注意 `block_decorators`、`themes`、`stages` 在清单校验阶段仍需要对应 `ui:*` 权限，勿据此误删）。

- **自动检查流水**：在临时笔记本与插件数据目录中执行（目录安装完成后，按语言各自起算 20 秒整轮 RPC 预算，其中 `plugin.initialize` 单独执行与桌面端一致的 **15 秒**预算）：依次校验 `manifest.json`（含 `network_domains`、`exec_allowlist`、`permission_reasons` 键匹配、字数与禁 Emoji 规则，以及 `ignored_dirs` 的权限与目录名约束）、`languages` / `file_icons` / `themes` / `stages` / `file_viewers`（含 `id` 合法性、`extensions` 非空且不含危险系统扩展名、`entry` 位于 `web/` 内防穿越防符号链接、双语 `title`、`web/` 静态外网字面量与体积校验，以及 `editable: true` 写权限告警）、目录安装（含纯声明式语言包与纯离线文件查看器）、初始化、无参初始渲染、携带完整默认值渲染、递归收集卡片顶层与 `group` 内的 `segmented`/`select`/`switch` 并逐项单值切换渲染（不做多控件组合，不遍历 `checklist`）、调用初始页全部 `header_actions` 与顶层 `actions` 按钮（不判断 `visible_when` 与折叠状态；对返回的 `open_path`/`reveal_path` 仅以 `os.Stat` 验证存在性，`ok: false` 仍可通过）、在声明 `"events:note_saved"` 时直接发送 `note.saved` 事件（不走桌面队列）以及 `plugin.shutdown` 回收（纯声明式语言扩展与纯离线文件查看器无运行时入口，只校验清单、目录安装、双语文档与语法/Web 资源校验；`entry.js` / `entry.wasm` 在内置 `wazero` + `quickjs-ng` 沙盒中实跑验证）。
- **双语门禁**：当 `manifest.repo` 属于官方组织（`blockmd-plugins/*`）时，校验器会自动启用双语检查（`verified.json` 1:1 绑定由商店采集器执行；官方仓库 CI 建议显式追加 `-bilingual`，避免清单漏写 `repo` 时跳过检查；社区插件也可追加 `-bilingual` 主动开启）：
  1. 校验清单中 `name.en`、`summary.en`、`contributes.*.en` 及已声明的 `permission_reasons[*].en` 均为非空纯英文且不含中文字符或中文标点；
  2. 校验根目录存在精确命名的普通文件 `README.md`（<= 512 KiB UTF-8，非空且含中文）与 `README.en.md`（<= 512 KiB UTF-8，非空、不含中文字符或中文标点、且与 `README.md` 不同）；若 README 引用了本地图片或 SVG，本地资产须存在，位图与含中文资源须为中英文版本分别提供独立路径，纯英文 UTF-8 `.svg`（零中文字符及全角标点）可由 `README.md` 与 `README.en.md` 共用同一路径（英文版引用的 `.svg` 不得包含中文字符或全角标点）；
  3. 交互式插件分别以 `locale="zh"` 与 `locale="en"` 各运行一轮完整检查，校验英文模式下选定的界面字段及动作返回的 `status`/`page` 零中文残留，并在存在渲染表面时校验中英文初始渲染输出不同（注意：CLI 不扫描按钮动态状态标签或部分时间轴扩展字段，无表面的纯命令插件也没有渲染差异可比，且不自动调用 `plugin.command`，命令返回文案需在桌面端英文模式下复测）。
- **CLI 边界说明**：CLI 仅提供单个临时笔记本、不校验桌面默认停用与编辑器脏状态写保护，且未注入 `ContribHost`、系统集成、AI 或 `GetPerfSnapshot` 后端（`host.perf.snapshot` 返回 `-32005`；`store_changelog` 虽出现在 `ui_capabilities` 中，但在 CLI 下调用会返回 `-32601`；`stages` 仅做静态校验）；上传、同步、迁移与真实桌面交互仍需在 Block 桌面端进一步验证。

---

## 10. 发布到应用商店（`blockmd-plugin` 自动采集）

Block 应用商店采用无审批自动采集机制。**硬门槛与采集上限**：采集器抓取 `topic:blockmd-plugin fork:false archived:false` 按 stars 降序的**前 100 个公开、非 Fork、未归档 GitHub 仓库**（无分页；`verified.json` 中未落入前 100 的官方仓库会单独拉取），并自动跳过内置保留 ID（`block-diagnostics`）；桌面端通过「开发与安装」（开发文件夹、「从本地目录安装…」或「从链接安装…」的 `owner/repo` / HTTPS 压缩包）安装不受此 100 仓库上限限制。

发布步骤：

1. 将插件代码推送到公开、非 Fork、未归档的 GitHub 仓库，确保仓库根目录（或归档内根/唯一单层顶层目录）包含通过「本地协议检查命令」检查的 `manifest.json`（含 `"app": "blockmd"`；若填写 `repo` 须与仓库 `owner/repo` 一致）。**官方插件（`blockmd-plugins/*`，其上架认证以 `verified.json` 为准）必须同时放置 `README.md`（中文）与 `README.en.md`（英文），README 引用的位图及含中文资源须提供独立的中英文版本（纯英文 `.svg` 可共用），交互式插件还须支持 `locale="en"` 英文界面**；已审核作者（`eachann1024/*`）与社区插件同样建议提供双语文档、双语配图与 `permission_reasons`。
2. 在 GitHub 仓库主页右侧 **About -> Topics** 添加标签：**`blockmd-plugin`**。
3. 推荐发布标准 **GitHub Release**（不要标为 Draft 或 Prerelease，建议保持 Release Tag 与包内 `manifest.version` 一致；若暂未发布合适 Release，采集器会回退到固定提交 SHA 的默认分支源码包）：
   - **自动化发布实践**：可在仓库配置定时或手动触发的 GitHub Actions 发布工作流，在打包前执行清单/双语门禁与冒烟检查，通过后按 SemVer 生成新版本号（如基于主次版本基线递增补丁号）写入归档产物并发布 Release，不向 `main` 回写提交。
   - **手动发版**：也可直接推送 `vX.Y.Z` Tag 触发打包并发布对应版本的 Release。

4. **线上采集与校验规则**（由 `blockmd-plugins/store-index` 仓库的采集任务及 `cmd/block-store-crawler` 执行）：
   - **选包顺序**：拉取仓库 `/releases` 列表并筛选首个非草稿（`!draft`）、非预发布（`!prerelease`）的 Release，优先取其首个 `.tar.gz`/`.tgz`/`.zip` 附件，无匹配附件时回退该 Release 的 `tarball_url`（无 `zipball_url` 分支）；仅在尚未选出下载 URL 时才回退默认分支源码包，且会先解析默认分支当前提交 SHA 并固定到不可变归档地址（`codeload.github.com/{repo}/tar.gz/{commit_sha}`），防止后续推送导致索引 `sha256` 失效。已选归档下载或解析失败会直接跳过该仓库，不向低优先级回退重试。
   - **索引校验与同步字段**：采集器先对归档原始字节计算 `sha256` 并提取根或单层顶层目录下的 `manifest.json`（不运行 `block-plugin-check`，版本以包内 `manifest.version` 为准），依次执行 `app == "blockmd"`、非空 `id`、保留 ID 与 `blocklist` 过滤、官方 `verified.json` 1:1 绑定、官方插件双语文档（`README.md` 中文 + `README.en.md` 纯英文）、双语无 Emoji 清单与显式商店分类（`category` 必填且不得为已停用的 `sync` / `publish`）校验、`repo` 匹配、声明式语法文件编译校验与跨仓重复 `id` 处理（若上一版索引中已有归属仓库则保留原归属，否则全部剔除），并将 `category`、`permission_reasons` 与 `file_extensions`（最多 6 个展示标签）同步到商店索引；若任一官方认证条目缺失或校验不通过，整轮索引生成会直接失败。
   - **更新日志采集与对外接口**：采集器在拉取插件 Releases 时，自动提取最近版本的结构化双语更新日志（解析 `## 中文` / `## English` 与 `新增功能` / `体验优化` / `问题修复` / `其他改动`），在 `store-index.json` 的每个插件条目中内联最近 5 条 `changelog` 与 `changelog_url`，同时在 `blockmd-plugins/store-index` 仓库的 `changelogs/<id>.json`（附带 jsDelivr 镜像）对外提供最多 20 条完整版本历史的只读 JSON API。Block 应用商店详情页提供「说明 / 更新日志」标签页展示版本变更，插件亦可通过 `host.store.changelog` RPC 读取同源更新日志。
   - **商店排序规则**：索引 `downloads` 为该仓库各 Release 附件下载次数之和，采集时更新。应用商店列表默认按 `downloads` 从高到低排列并标注名次，下载量相同时按名称、再按 `id` 排列；有搜索词时先按匹配度排列，再按下载量；筛选菜单选「按名称」时不按下载量排列、不标名次。本机安装只计入展示数字，不改变名次，直到下次索引更新。
   - **桌面端不同安装来源的校验力度与权限确认**：从应用商店或手动输入商店插件 `id` 安装时，强制 HTTPS（<= 4096 字节、无凭据与 fragment、限制重定向主机）、核对 `sha256` 及包内清单的 `id`/`version`/`permissions` 集合与（非空时）`repo`；通过「开发与安装」菜单的「从链接安装…」（支持 `owner/repo`、`github:owner/repo`、`https://github.com/owner/repo` 拉取 `HEAD` 源码包，或直接 HTTPS 压缩包 URL，同样受 URL 长度、凭据、fragment 与重定向主机约束；也接受本地路径、`~/` 与 `file://`）、「从本地目录安装…」（选择文件夹）或开发文件夹安装会先暂存并校验清单与打包上限，但不做商店 `sha256`/索引比对。无论商店还是手动来源，首次安装请求 5 类敏感权限任一项或更新新增敏感权限时，桌面端均会先弹出权限确认卡片，用户确认后才落盘；「全部更新」会先自动更新无新增敏感权限的插件，将新增敏感权限的插件留待用户逐项确认（若此时已离开商店页，则通过右上角通知横幅引导返回确认）。

- 索引通过 `system_apps` 提供带系统权限的发行包，通过 `apps` 提供其余发行包。支持 `system_apps` 的 Block 会合并两组条目。
- **商店索引、下架与离线缓存**：桌面端从 GitHub 或 jsDelivr 加载 `store-index.json`，把 `system_apps` 合入 `apps`，并缓存到 `<BlockAppData>/apps-cache/`。桌面商店和采集器都使用 `store/blocklist.json` 按插件 ID 或仓库过滤（商店列表与推荐轮播均会隐藏）。若用户本机已安装已下架插件，设置侧栏「已安装」、详情页标题及插件设置页顶部会显示「已下架」标识并提供一键「卸载」引导。彻底下架远程插件时，需同步更新主仓与 `blockmd-plugins/store-index` 的 `blocklist.json` / `verified.json`（及主仓 `store/featured.json`），移除目标插件仓的 `blockmd-plugin` 标签并归档，再触发 `crawl.yml` 刷新索引。首次离线打开且没有索引缓存时，商店只显示已安装条目。外部插件在独立仓库发布。
- **可选商店美术**：插件仓库根目录放 `store/icon.svg`（图标）和 `store/hero.svg`（轮播图）即可，无需在 manifest 声明，每个文件最多 512 KiB。发版包会带上这两个文件：已安装的插件直接读包内文件，商店和设置侧栏「已安装」都显示同一个图标；未安装时从仓库默认分支获取（GitHub 失败回退 jsDelivr），本次运行内缓存。缺少图标时使用 `manifest.icon`，缺少轮播图时在色调背景上显示放大的 `manifest.icon`。轮播内容由 `store/featured.json` 的插件 ID 列表决定，色调按顺序自动轮换。
