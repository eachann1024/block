# Block plugin development

In **Settings → App Store**, choose **Create Plugin**. This opens the built-in Workshop when available or copies a prompt for an external AI. **Import & Develop** also accepts pasted code and local packages.

- Find [existing plugins and host dependencies](catalog.md).
- [Choose an implementation](00-architecture-and-router.md) and review [lifecycle, workflows and recovery](reference/workflows.md).
- Look up [manifest and controls](reference/manifest-and-ui-schema.md) or [API signatures](reference/host-api-reference.md).
- The [installation guide](reference/install-debug-and-store.md) separates local debugging and public distribution. Request `install` and `publish` independently via MCP.
- AI agents can start with the [quick guide](../plugin-dev-for-ai.md) and [index](../llms.txt).

## Runnable examples

- [Fetch online data](reference/workflows.md#network) with `network` and `host.http.request`. Your Stage can receive results via `plugin.stage_action`.
- To visit a site, call `host.system.open_url` with `system:open` from a button click in a focused window. This opens the default browser.

[Single-file tool](templates/01-single-file-tool.md) · [Notes and AI](templates/02-note-editor-ai.md) · [File tree](templates/03-file-tree-and-open.md) · [Viewers and stages](templates/04-large-file-viewer.md) · [Languages and themes](templates/05-language-and-theme.md) · [Mount-point recipes](templates/06-contributes-recipes.md)
