# Block 插件开发

在「设置 → 应用商店」点击「创建插件」。已配置且可用时会打开内置插件工坊，否则复制提示词给外部 AI。在「导入与开发」可粘贴代码，也可导入本地插件。

- 想找现有功能，查[插件目录及源码依赖](catalog.md)。
- 准备开发，先[选实现方式](00-architecture-and-router.md)，再看[生命周期、组合功能与失败恢复](reference/workflows.md)。
- 查字段用[清单和控件](reference/manifest-and-ui-schema.md)，查调用用[接口字典](reference/host-api-reference.md)。
- 安装与排错、公开发布分别见[安装指南](reference/install-debug-and-store.md)上下篇。MCP 可分开查 `install` 和 `publish`。
- 给 AI 的[起步指引](../plugin-dev-for-ai.md)与[按需索引](../llms.txt)。

## 可运行示例

- [取线上数据](reference/workflows.md#network)用 `network` 和 `host.http.request`，自制舞台可通过 `plugin.stage_action` 拿结果。
- 访问网站时，在聚焦的窗口内点击按钮，通过 `system:open` 和 `host.system.open_url` 用系统浏览器打开链接。

[单文件工具](templates/01-single-file-tool.md) · [笔记和 AI](templates/02-note-editor-ai.md) · [文件树](templates/03-file-tree-and-open.md) · [文件查看器和舞台](templates/04-large-file-viewer.md) · [语言和主题](templates/05-language-and-theme.md) · [按扩展点查示例](templates/06-contributes-recipes.md)
