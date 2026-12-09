# Block 插件开发 AI 路由规范（1 + 5 + 3 模块化体系 · `blockmd`）

> 本文由 `bun run docs:sync` 自动生成，与 [`docs/zh/plugins/`](https://github.com/eachann1024/block/tree/main/docs/zh/plugins) 及 [docs.block.cooool.top/zh/plugins/](https://docs.block.cooool.top/zh/plugins/) 保持同源同步（当前 Go AST 校验共 **82** 个 `host.*` 方法）。英文版见 [plugin-dev-for-ai.md](https://docs.block.cooool.top/plugin-dev-for-ai.md)。

为兼顾轻量模型上下文预算与超详尽权威细节，Block 文档已升级为 **L0 总控地图 + 5 份 L1 零删节场景模板 + 3 份 L2 权威参考**。先读下方 L0 地图定位唯一目标模块，再按需单跳拉取对应的原始 Markdown 链接即可，无需一次性灌入整套参考文档。

---

## 1. 全景模块关系

```text
用户操作（文件树 / 标签页 / 右键菜单 / 命令面板 / 顶栏 / 侧栏 / 设置页 / 菜单栏）
                              |
                              v
+------------------------------------------------------------------+
| Block 宿主（Go · Ocean Paper）：FileTypeRegistry · 授权 · 原生预览 |
+---------------+--------------------------------+-----------------+
                | 双向 JSON-RPC 2.0              | 离线 block-plugin://<id>/
                v                                v
+----------------------------+  +----------------------------------+
| 逻辑层 entry.js/entry.wasm |  | 视图层 file_viewers / stages     |
| wazero+quickjs-ng 堆外沙盒  |<>| 离线 WebView（禁外网与 WebSocket）|
| - 堆外按需增至 3 GiB        |  | - file_viewers: /__block_file__  |
| - 同步与 async serve() 均支持|  |   Range 流（零 main.js 即可运行） |
| - 只读 /plugin 与 /runtime  |  | - stages: create_asset_url()     |
| - host.* 调笔记/FS/AI/HTTP  |  |   /__asset/<token>/<name> 流     |
+----------------------------+  +----------------------------------+
```

- **本机 MCP**：App 启动即运行 `127.0.0.1` Streamable HTTP MCP（Bearer 鉴权），暴露 `get_plugin_guide`、`list_dev_plugins`、`install_dev_plugin`、`get_plugin_status`、`reload_plugin`。
- **双轨与启用**：本地轨（MCP/粘贴/`apps-dev/`）宽松校验且首装默认启用；上架商店前严检。

## 2. 内存与大文件无低限设计

- **堆外弹性内存**：沙盒用 OS 堆外线性内存（`mmap`/`VirtualAlloc`），宿主维持 `GOMEMLIMIT=256 MiB`，单插件按需增至 **3 GiB**；仅当系统可用物理内存将低于 **1 GiB** 时拒绝增长（单插件 OOM 熔断，不拖死宿主）。保留 `--stack-size 1024` 防 C 栈越界；常驻插件堆外 `>256 MiB` 空闲 `60s` 自动重建还页。
- **协议放宽**：`stdout` 单行 `128 MiB`、`state.json` `32 MiB`、`host.stage.open/emit` `16 MiB`、`web/` 取消 4 MiB / 128 文件硬限并流式直出。
- **大文件零拷贝**：严禁把几十 MB 二进制 Base64 读进 JS。`file_viewers` 用 `window.blockView.getFileUrl()`（`/__block_file__` Range 流），`stages` 用 `host.fs.create_asset_url({ path })`，后台分片用 `host.fs.read`/`write` 的 `offset`/`length`。

## 3. 红绿灯能力速查表

| 灯色 | 场景 | 正确方式 |
| --- | --- | --- |
| 绿灯 | 自定义格式查看/编辑页（`.csv`/`.epub`/自定义 PDF） | 纯声明式 `contributes.file_viewers`（零 `main.js`、只读零权限、`getFileUrl()` 流；自动显于文件树并同步「打开方式」） |
| 绿灯 | 用 Block 原生预览/编辑器打开 | `host.workspace.open_file({ path, new_tab })` |
| 绿灯 | 用系统默认软件打开本地文档/媒体 | `host.system.open_file({ path })`（安全白名单），或文件树右键「用默认应用打开」 |
| 绿灯 | 交互画布（脑图/白板/媒体台） | `contributes.stages` + `host.stage.open` + `host.fs.create_asset_url` |
| 绿灯 | 表单、笔记、AI、菜单、侧栏、菜单栏 | `entry.js`（同步/`async`）+ 16 种 `UIPage` + `host.*` |
| 绿灯 | 语法高亮 / 主题皮肤 | 纯声明式 `contributes.languages` / `contributes.themes`（零 JS） |
| 黄灯 | 外网 HTTP / 本机 CLI | `host.http.request`（`network`+`network_domains`）；`host.exec.run`（`system:exec`+`exec_allowlist`，无 Shell） |
| 红灯 | WebView 外链/WS、WASI 直读宿主、启 Shell | **禁止**：WebView 锁 `connect-src 'self' data: blob:`；沙盒禁读宿主绝对路径；禁 `bash`/`cmd`/`powershell`/`python`/`node`；`open_file` 禁可执行文件；`entry.command` 已废弃 |

## 4. 需求 → 模块精准路由（单跳直达）

AI 原文根地址：`https://docs.block.cooool.top/zh/plugins/`

| 需求 | 目标文件 |
| --- | --- |
| 单文件工具、表单、存储、Toast | [templates/01-single-file-tool.md](https://docs.block.cooool.top/zh/plugins/templates/01-single-file-tool.md) |
| 笔记读写、选区编辑、`host.ai.complete`、保存钩子 | [templates/02-note-editor-ai.md](https://docs.block.cooool.top/zh/plugins/templates/02-note-editor-ai.md) |
| 文件树显示非 MD、右键菜单、原生/外部打开 | [templates/03-file-tree-and-open.md](https://docs.block.cooool.top/zh/plugins/templates/03-file-tree-and-open.md) |
| 大文件 / PDF / 媒体查看器（`file_viewers` & `stages`） | [templates/04-large-file-viewer.md](https://docs.block.cooool.top/zh/plugins/templates/04-large-file-viewer.md) |
| 零 JS 语言高亮与主题皮肤 | [templates/05-language-and-theme.md](https://docs.block.cooool.top/zh/plugins/templates/05-language-and-theme.md) |
| 全量 `host.*` 签名、权限、路径规则与错误码 | [reference/host-api-reference.md](https://docs.block.cooool.top/zh/plugins/reference/host-api-reference.md) |
| `manifest.json`、宽松/严格差异、16 控件、`blockView` | [reference/manifest-and-ui-schema.md](https://docs.block.cooool.top/zh/plugins/reference/manifest-and-ui-schema.md) |
| 无 Git 粘贴安装、`.zip`/目录导入、排错、商店上架 | [reference/install-debug-and-store.md](https://docs.block.cooool.top/zh/plugins/reference/install-debug-and-store.md) |

## 5. 轻量模型 5 条零报错铁律

1. **零 Git 交付**：单文件用 `/* @block-plugin {...} */` 单段 `main.js`；多文件用 `=== FILE: 路径 ===` 分段，严禁让用户装 Git/Go/Node。
2. **用真 API、禁外链**：不编造字段；WebView 禁 `<script src="https://...">`，依赖放 `web/`。
3. **大文件走流、开文件分场景**：查看器用 `getFileUrl()`，舞台用 `create_asset_url()`；原生预览用 `host.workspace.open_file`，外部打开用 `host.system.open_file`。
4. **本地宽松、商店严格**：本地允许单语 `name`/`summary`、省 `icon`、`async serve`、免 `ui:*`；上架前补双语、0 Emoji 与合法 SVG。
5. **必附 3 步使用说明**：每次交付写清粘贴安装步骤（首次即启用）、需确认权限、触发入口。

---

## 6. 快速交付格式与最小起步骨架

- **单文件工具**：输出 1 个 `main.js`，顶部写 `/* @block-plugin {"id":"my-tool","name":{"zh":"工具","en":"Tool"},"summary":{"zh":"简介","en":"Summary"},"permissions":[]} */`。
- **多文件或带 `web/` 资源**：使用严格分隔行 `=== FILE: manifest.json ===`、`=== FILE: main.js ===`、`=== FILE: web/viewer.html ===`（纯声明式 `file_viewers` 与 `languages` 可省略 `main.js`）。

```javascript
import { serve, callHost } from "/runtime/block-sdk.js";
let loc = "zh";
const tr = (z, e) => (String(loc).startsWith("en") ? e : z);

serve(async (method, params) => {
  if (method === "plugin.initialize") {
    loc = params?.locale || "zh";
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

## 7. 全部模块化原始 Markdown 直链

- L0 总控地图：https://docs.block.cooool.top/zh/plugins/00-architecture-and-router.md
- L1 模板 01（单文件工具）：https://docs.block.cooool.top/zh/plugins/templates/01-single-file-tool.md
- L1 模板 02（笔记、选区与 AI）：https://docs.block.cooool.top/zh/plugins/templates/02-note-editor-ai.md
- L1 模板 03（文件树与原生/外部打开）：https://docs.block.cooool.top/zh/plugins/templates/03-file-tree-and-open.md
- L1 模板 04（大文件与 PDF 自定义查看器）：https://docs.block.cooool.top/zh/plugins/templates/04-large-file-viewer.md
- L1 模板 05（零 JS 语言高亮与主题皮肤）：https://docs.block.cooool.top/zh/plugins/templates/05-language-and-theme.md
- L2 参考 01（全量 `host.*` API 字典，82 方法）：https://docs.block.cooool.top/zh/plugins/reference/host-api-reference.md
- L2 参考 02（清单、宽松/严格对照、16 控件与 `window.blockView`）：https://docs.block.cooool.top/zh/plugins/reference/manifest-and-ui-schema.md
- L2 参考 03（零 Git 粘贴安装、调试与公开商店上架）：https://docs.block.cooool.top/zh/plugins/reference/install-debug-and-store.md
