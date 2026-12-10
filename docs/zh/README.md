# Block 文档中心

> 本地优先的 Markdown 块笔记软件 · Ocean Paper 设计语言 · 模块化开放插件生态

本目录是 **Block** 项目的中文文档总源，同时服务于 GitHub 仓库阅读与在线文档站 [docs.block.cooool.top/zh/](https://docs.block.cooool.top/zh/)（推送 `docs/**` 后由 VitePress 自动构建发布；英文主文档见 [English Documentation](../README.md)）。

---

## 文档导航

### 核心规范
- **[设计语言与配色规范（DESIGN.md）](../../DESIGN.md)**：Ocean Paper 色板、字号与几何尺度、全局 Pluck Switch 与 Scheme A 双色图标体系。
- **[项目主介绍（README.zh-CN.md）](../../README.zh-CN.md)** · **[English README](../../README.md)**：产品特性、下载入口与开源许可说明。
- **[隐私政策](https://block.cooool.top/privacy/)**

### 模块化插件开发文档（`docs/zh/plugins/`，1 + 6 + 3）

本地开发无需 Git / Go / Node——在 Block **「设置 → 应用商店 → ✦ 创建插件」** 复制提示词发给任意 AI，再点 **「粘贴代码安装」** 即可立刻启用；准备公开发布时独立建仓并添加 `blockmd-plugin` Topic 即可免 PR 自动上架：

| 层级 | 模块 | 说明 |
| --- | --- | --- |
| 入口 | [plugins/README.md](plugins/README.md) | 模块化插件开发总览 |
| L0 | [plugins/00-architecture-and-router.md](plugins/00-architecture-and-router.md) | 全景 ASCII 架构图、堆外 3 GiB 与零拷贝流设计、红绿灯能力表、用户意图路由与 5 条避免安装报错的规则 |
| L1 | [plugins/templates/01-single-file-tool.md](plugins/templates/01-single-file-tool.md) | 零依赖单文件 `main.js`（`/* @block-plugin */`）、同步/`async`、表单、存储与 Toast |
| L1 | [plugins/templates/02-note-editor-ai.md](plugins/templates/02-note-editor-ai.md) | 笔记读写（`expected_revision` 与脏保护）、选区替换、`host.ai.complete`、保存钩子 |
| L1 | [plugins/templates/03-file-tree-and-open.md](plugins/templates/03-file-tree-and-open.md) | 文件树识别 `.pdf`/`.docx`、右键菜单、`host.workspace.open_file` 与 `host.system.open_file` |
| L1 | [plugins/templates/04-large-file-viewer.md](plugins/templates/04-large-file-viewer.md) | 自定义文件查看器（任意格式 docx/xlsx/epub/PDF/媒体）：零 `main.js` `file_viewers` + `/__block_file__` Range 流，以及 `stages` + `host.fs.create_asset_url` |
| L1 | [plugins/templates/05-language-and-theme.md](plugins/templates/05-language-and-theme.md) | 零 JS 代码高亮语言扩展与 Ocean Paper 主题皮肤 |
| L1 | [plugins/templates/06-contributes-recipes.md](plugins/templates/06-contributes-recipes.md) | 全部 21 类 `contributes` 挂载点最小完整可运行菜谱（支持 MCP 按键名切片读取） |
| L2 | [plugins/reference/host-api-reference.md](plugins/reference/host-api-reference.md) | Go AST 自动同步校验的全量 `host.*` API 字典（权限、请求/响应、路径与错误码） |
| L2 | [plugins/reference/manifest-and-ui-schema.md](plugins/reference/manifest-and-ui-schema.md) | 完整 `manifest.json`、本地宽松 vs 商店严格对照表、16 种 `UIItem` 卡片、全部扩展点与 `window.blockView` |
| L2 | [plugins/reference/install-debug-and-store.md](plugins/reference/install-debug-and-store.md) | 零 Git 粘贴安装、`.zip`/目录导入、复制报错给 AI、公开商店 `blockmd-plugin` 采集与 `block-plugin-check` |

### AI 路由规范与索引（自动同步）
- **[plugin-dev-for-ai.md](plugin-dev-for-ai.md)** · **[English AI Router Spec](../plugin-dev-for-ai.md)** · **[zh/llms.txt](llms.txt)**：由 `bun run docs:sync` 自动生成。请勿只改生成文件，修改源模块后运行 `bun run docs:sync` 即可保持双语严格同步。
