<!-- ai-guide:skip-start -->
# 00 · 架构总览与按需路由（L0）

> [← 插件文档](README.md) · [模板 01 →](templates/01-single-file-tool.md) · [API 字典](reference/host-api-reference.md)

---
<!-- ai-guide:skip-end -->

## 1. 全景架构与零手动开发流

```text
用户操作（文件树 / 标签页 / 右键 / 命令面板 / 顶栏 / 侧栏 / 设置 / 菜单栏）
                             |
                             v
+-------------------------------------------------------------+
| Block 宿主（Go · Ocean Paper）：类型注册 · 授权 · 原生预览   |
+-------------+---------------------------------+-------------+
              | 双向 JSON-RPC 2.0               | 离线 block-plugin://<id>/
              v                                 v
+---------------------------+  +------------------------------+
| entry.js / entry.wasm     |  | file_viewers / stages        |
| wazero+quickjs-ng 堆外沙盒|<>| 离线 WebView（禁外网与 WS）  |
| - 按需增至 3 GiB          |  | - file_viewers: __block_file |
| - 同步/async serve() 均行 |  |   Range 流（零 main.js）     |
| - 只读 /plugin、/runtime  |  | - stages: create_asset_url() |
+---------------------------+  +------------------------------+
```

- **零手动开发三通道**：
  1. **本机 MCP**：启动即运行 `127.0.0.1` HTTP MCP（Bearer 鉴权），提供 `get_plugin_guide`（直读同源原文）、`list_dev_plugins`、`install_dev_plugin`、`get_plugin_status`、`reload_plugin`、`open_plugin_settings`。
  2. **无 MCP 兜底**：本机 AI 读 `<BlockAppData>/mcp-server.json`（**严禁打印 token**）直调 HTTP MCP，或写入 `<BlockAppData>/apps-dev/<id>/` 由宿主自动接管；网页 AI 兜底输出 `/* @block-plugin */` 或 `=== FILE: ... ===`。
  3. **极简汇报**：装完或触发确认后，回复 **≤200 字、每行 ≤50 字、零代码**，带具体插件名（`display_name`）与设置入口。
- **双轨与启用**：本地轨宽松校验且首装默认启用（敏感权限唤窗 1 键确认）；商店轨严检双语与 0 Emoji。

## 2. 内存与大文件设计

- **堆外弹性内存**：OS 堆外分配（`mmap`/`VirtualAlloc`），宿主 `GOMEMLIMIT=256 MiB`，单插件按需至 **3 GiB**（守住 `>= 1 GiB` 可用物理内存线）。固定 `--stack-size 1024`；空闲 `50s` 回收，常驻 `>256 MiB` 空闲 `60s` 重建还页（开着 Stage/面板豁免）。
- **零拷贝流**：`stdout` 单行 `128 MiB`、`state.json` `32 MiB`、`stage.open/emit` `16 MiB`、`web/` 流式直出。大文件禁 Base64 进 JS：`file_viewers` 用 `await getFileUrl()`，`stages` 用 `create_asset_url()`，后台用分片读写。

## 3. 能力边界与红绿灯速查表

| 灯色 | 场景 / 边界 | 正确方式与红线 |
| --- | --- | --- |
| 绿灯 | 纯声明式（可省 `entry`） | **仅** `file_viewers`（Range 流）与 `languages`（RE2 语法）可省 `entry` |
| 绿灯 | 表单、笔记、AI、菜单、主题、舞台 | `entry.js`（同步/`async`）+ 16 控件 + 21 扩展点（**`themes` 须带 `entry`**）+ `host.*` |
| 绿灯 | 内开 vs 系统默认软件 | `host.workspace.open_file`（内开）vs `host.system.open_file`（安全白名单） |
| 黄灯 | 外网 HTTP / 本机 CLI | `host.http.request`（`network`+`network_domains`）；`host.exec.run`（`system:exec`+`exec_allowlist`） |
| **红灯** | **禁改文件树与拦截单击** | **不能**改原生树布局/排序或拦截单击（仅 `file_viewers` 接管自声明扩展名） |
| **红灯** | **无 `plugin.change` 回调** | 表单改动走防抖 `plugin.render`（`values`），保存走 `plugin.action`（含 `autosave`） |
| **红灯** | **菜单与设置页全由宿主托管** | **不能**改菜单样式/缩放（5 类应用内菜单无子菜单/分隔线/禁用态），**不能**自绘设置页启停开关与卸载按钮 |
| **红灯** | **WebView 外链/WS、WASI、Shell** | **禁止**：CSP 锁 `connect-src 'self' data: blob:`；禁读宿主路径；禁 Shell/解释器与 `entry.command` |

## 4. 需求 → 模块精准路由（单跳直达）

AI 原文根地址：`https://docs.block.cooool.top/zh/plugins/`

| 需求 | 目标文件 |
| --- | --- |
| 单文件工具、表单、存储、Toast | [templates/01-single-file-tool.md](templates/01-single-file-tool.md) |
| 笔记读写、选区、AI 助手、保存钩子 | [templates/02-note-editor-ai.md](templates/02-note-editor-ai.md) |
| 文件树显示非 MD、右键、原生/外部打开 | [templates/03-file-tree-and-open.md](templates/03-file-tree-and-open.md) |
| 大文件 / PDF / 媒体查看器（`file_viewers` & `stages`） | [templates/04-large-file-viewer.md](templates/04-large-file-viewer.md) |
| 零 JS 语言高亮与 `themes` 皮肤（须 `entry`） | [templates/05-language-and-theme.md](templates/05-language-and-theme.md) |
| 全量 `host.*` 签名、权限、硬上限与错误码 | [reference/host-api-reference.md](reference/host-api-reference.md) |
| `manifest.json`、16 控件、21 扩展点、100 主题键、`blockView` | [reference/manifest-and-ui-schema.md](reference/manifest-and-ui-schema.md) |
| 本机 MCP、`apps-dev/` 自动接管、粘贴安装与商店 | [reference/install-debug-and-store.md](reference/install-debug-and-store.md) |

## 5. 5 条零报错铁律

1. **零 Git 交付**：走 MCP `install_dev_plugin`、`apps-dev/<id>/`、`/* @block-plugin */` 或 `=== FILE: 路径 ===`，严禁让用户装 Git/Go/Node。
2. **用真 API、禁外链**：不编造未核验权限/回调/接口（文件用 `system:fs`，无 `plugin.change`）；WebView 禁外网 CDN。
3. **交互权限与图标**：剪贴板/弹窗/`open_*`/`reveal`/`trash` 仅在 `action`/`command`/`stage_action` 调用；菜单栏图标必有 `stroke_paths`。
4. **大文件走流**：`file_viewers` 用 `await getFileUrl()`，`stages` 用 `create_asset_url()`。
5. **极简汇报**：装完回复 ≤200 字（每行 ≤50 字）、零代码、写明插件名与设置入口。
