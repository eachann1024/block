#!/usr/bin/env node
/**
 * Single-source synchronization and validation for Block's 1 + 5 + 3 modular
 * bilingual plugin documentation:
 *   1. Extracts every dispatched `host.*` RPC method from `internal/plugins` via
 *      Go AST (`scripts/extract_host_methods`).
 *   2. Auto-generates and verifies the `host.*` method index table (with live
 *      method count) in:
 *      - docs/plugins/reference/host-api-reference.md
 *      - docs/zh/plugins/reference/host-api-reference.md
 *   3. Validates modular structure (all 9 modules + README) and L0 size <= 6 KiB.
 *   4. Generates compact, lightweight-model-friendly AI router specs:
 *      - docs/plugin-dev-for-ai.md
 *      - docs/zh/plugin-dev-for-ai.md
 *   5. Generates modular LLM discovery indexes:
 *      - docs/llms.txt
 *      - docs/zh/llms.txt
 *
 * Usage:
 *   bun scripts/sync_plugin_docs.mjs          # regenerate all outputs
 *   bun scripts/sync_plugin_docs.mjs --check  # exit 1 if any output or gate is out of sync
 */
import { readFile, writeFile, stat } from "node:fs/promises";
import { execFile } from "node:child_process";
import { promisify } from "node:util";
import { resolve, dirname } from "node:path";
import { fileURLToPath } from "node:url";
import { HOST_API_CATALOG, HOST_API_BY_METHOD } from "./host_api_catalog.mjs";

const execFileAsync = promisify(execFile);
const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");

const TABLE_START = "<!-- host-methods-table:start -->";
const TABLE_END = "<!-- host-methods-table:end -->";
const SKIP_BLOCK_RE = /<!--\s*ai-guide:skip-start\s*-->[\s\S]*?<!--\s*ai-guide:skip-end\s*-->/g;
const L0_MAX_BYTES = 6144;

const MODULE_FILES = [
  "README.md",
  "00-architecture-and-router.md",
  "templates/01-single-file-tool.md",
  "templates/02-note-editor-ai.md",
  "templates/03-file-tree-and-open.md",
  "templates/04-large-file-viewer.md",
  "templates/05-language-and-theme.md",
  "reference/host-api-reference.md",
  "reference/manifest-and-ui-schema.md",
  "reference/install-debug-and-store.md",
];

const LOCALES = [
  {
    lang: "en",
    dir: "docs/plugins",
    siteBase: "https://docs.block.cooool.top/plugins",
    aiGuideOutput: "docs/plugin-dev-for-ai.md",
    llmsOutput: "docs/llms.txt",
  },
  {
    lang: "zh",
    dir: "docs/zh/plugins",
    siteBase: "https://docs.block.cooool.top/zh/plugins",
    aiGuideOutput: "docs/zh/plugin-dev-for-ai.md",
    llmsOutput: "docs/zh/llms.txt",
  },
];

async function extractDispatchedHostMethods() {
  const { stdout } = await execFileAsync(
    "go",
    ["run", "./scripts/extract_host_methods"],
    {
      cwd: ROOT,
      env: { ...process.env, CGO_ENABLED: "0" },
    },
  );
  const methods = new Set();
  for (const line of stdout.split("\n")) {
    const trimmed = line.trim();
    if (trimmed) methods.add(trimmed);
  }
  return methods;
}

function buildHostMethodsTable(dispatchedSet, lang) {
  const rows = [];
  for (const item of HOST_API_CATALOG) {
    if (!dispatchedSet.has(item.method)) continue;
    if (lang === "zh") {
      rows.push(
        `| \`${item.method}\` | ${item.permZh} | ${item.summaryZh} | [详情](${item.anchorZh}) |`,
      );
    } else {
      rows.push(
        `| \`${item.method}\` | ${item.permEn} | ${item.summaryEn} | [Details](${item.anchorEn}) |`,
      );
    }
  }
  if (lang === "zh") {
    return [
      `> 由 Go AST（\`internal/plugins/\`）自动提取并同步：当前宿主实际分发 **${rows.length}** 个 \`host.*\` 方法。`,
      "",
      "| 方法 | 所需权限或清单条件 | 一句话用途 | 详细说明 |",
      "| --- | --- | --- | --- |",
      ...rows,
    ].join("\n");
  }
  return [
    `> Auto-synced from Go AST (\`internal/plugins/\`): **${rows.length}** dispatched \`host.*\` methods.`,
    "",
    "| Method | Required Permission / Manifest Condition | Purpose | Details |",
    "| --- | --- | --- | --- |",
    ...rows,
  ].join("\n");
}

function replaceMarkerBlock(raw, relPath, replacement) {
  const startIdx = raw.indexOf(TABLE_START);
  const endIdx = raw.indexOf(TABLE_END);
  if (startIdx === -1 || endIdx === -1 || endIdx <= startIdx) {
    throw new Error(`${relPath} is missing ${TABLE_START} ... ${TABLE_END} markers`);
  }
  const before = raw.slice(0, startIdx + TABLE_START.length);
  const after = raw.slice(endIdx);
  return `${before}\n${replacement}\n${after}`;
}

function rewriteRelativeMdLinks(md, siteBase) {
  return md.replace(/\]\(((?:templates|reference)\/[^)\s]+\.md)(#[^)\s]*)?\)/g, (_, rel, hash = "") => {
    return `](${siteBase}/${rel}${hash})`;
  });
}

function composeAiGuide(locale, l0Raw, methodCount) {
  const l0Body = rewriteRelativeMdLinks(l0Raw.replace(SKIP_BLOCK_RE, "").trim(), locale.siteBase);
  const base = locale.siteBase;

  if (locale.lang === "zh") {
    return `# Block 插件开发 AI 路由规范（1 + 5 + 3 模块化体系 · \`blockmd\`）

> 本文由 \`bun run docs:sync\` 自动生成，与 [\`docs/zh/plugins/\`](https://github.com/eachann1024/block/tree/main/docs/zh/plugins) 及 [docs.block.cooool.top/zh/plugins/](https://docs.block.cooool.top/zh/plugins/) 保持同源同步（当前 Go AST 校验共 **${methodCount}** 个 \`host.*\` 方法）。英文版见 [plugin-dev-for-ai.md](https://docs.block.cooool.top/plugin-dev-for-ai.md)。

为兼顾轻量模型上下文预算与超详尽权威细节，Block 文档已升级为 **L0 总控地图 + 5 份 L1 零删节场景模板 + 3 份 L2 权威参考**。先读下方 L0 地图定位唯一目标模块，再按需单跳拉取对应的原始 Markdown 链接即可，无需一次性灌入整套参考文档。

---

${l0Body}

---

## 6. 快速交付格式与最小起步骨架

- **单文件工具**：输出 1 个 \`main.js\`，顶部写 \`/* @block-plugin {"id":"my-tool","name":{"zh":"工具","en":"Tool"},"summary":{"zh":"简介","en":"Summary"},"permissions":[]} */\`。
- **多文件或带 \`web/\` 资源**：使用严格分隔行 \`=== FILE: manifest.json ===\`、\`=== FILE: main.js ===\`、\`=== FILE: web/viewer.html ===\`（纯声明式 \`file_viewers\` 与 \`languages\` 可省略 \`main.js\`）。

\`\`\`javascript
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
\`\`\`

## 7. 全部模块化原始 Markdown 直链

- L0 总控地图：${base}/00-architecture-and-router.md
- L1 模板 01（单文件工具）：${base}/templates/01-single-file-tool.md
- L1 模板 02（笔记、选区与 AI）：${base}/templates/02-note-editor-ai.md
- L1 模板 03（文件树与原生/外部打开）：${base}/templates/03-file-tree-and-open.md
- L1 模板 04（大文件与 PDF 自定义查看器）：${base}/templates/04-large-file-viewer.md
- L1 模板 05（零 JS 语言高亮与主题皮肤）：${base}/templates/05-language-and-theme.md
- L2 参考 01（全量 \`host.*\` API 字典，${methodCount} 方法）：${base}/reference/host-api-reference.md
- L2 参考 02（清单、宽松/严格对照、16 控件与 \`window.blockView\`）：${base}/reference/manifest-and-ui-schema.md
- L2 参考 03（零 Git 粘贴安装、调试与公开商店上架）：${base}/reference/install-debug-and-store.md
`;
  }

  return `# Block Plugin Developer AI Router Spec (1 + 5 + 3 Modular System · \`blockmd\`)

> Generated automatically by \`bun run docs:sync\` from [\`docs/plugins/\`](https://github.com/eachann1024/block/tree/main/docs/plugins) and kept in sync with [docs.block.cooool.top/plugins/](https://docs.block.cooool.top/plugins/) (**${methodCount}** AST-verified \`host.*\` methods). Chinese version: [zh/plugin-dev-for-ai.md](https://docs.block.cooool.top/zh/plugin-dev-for-ai.md).

To stay lightweight-model friendly while preserving exhaustive technical specs, Block organizes plugin docs into **1 L0 Master Map + 5 Complete L1 Templates + 3 Exhaustive L2 References**. Use the L0 map below to pick the single module you need and fetch its raw Markdown URL directly.

---

${l0Body}

---

## 6. Delivery Protocol & Minimal Starter Skeleton

- **Single-file tool**: Output one \`main.js\` starting with \`/* @block-plugin {"id":"my-tool","name":{"zh":"工具","en":"Tool"},"summary":{"zh":"简介","en":"Summary"},"permissions":[]} */\`.
- **Multi-file or \`web/\` assets**: Use strict delimiter lines \`=== FILE: manifest.json ===\`, \`=== FILE: main.js ===\`, \`=== FILE: web/viewer.html ===\` (pure declarative \`file_viewers\` and \`languages\` may omit \`main.js\`).

\`\`\`javascript
import { serve, callHost } from "/runtime/block-sdk.js";
let loc = "en";
const tr = (z, e) => (String(loc).startsWith("en") ? e : z);

serve(async (method, params) => {
  if (method === "plugin.initialize") {
    loc = params?.locale || "en";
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
\`\`\`

## 7. Direct Raw Markdown URLs (All 9 Modules)

- L0 Master Architecture & Router: ${base}/00-architecture-and-router.md
- L1 Template 01 (Single-File Tool): ${base}/templates/01-single-file-tool.md
- L1 Template 02 (Note, Editor & AI): ${base}/templates/02-note-editor-ai.md
- L1 Template 03 (File Tree & Native/External Open): ${base}/templates/03-file-tree-and-open.md
- L1 Template 04 (Large File & PDF Custom Viewer): ${base}/templates/04-large-file-viewer.md
- L1 Template 05 (Zero-JS Language & Theme Skin): ${base}/templates/05-language-and-theme.md
- L2 Reference 01 (Full \`host.*\` API Dictionary, ${methodCount} methods): ${base}/reference/host-api-reference.md
- L2 Reference 02 (Manifest, Lenient vs Strict, 16 \`UIItem\`s & \`window.blockView\`): ${base}/reference/manifest-and-ui-schema.md
- L2 Reference 03 (Zero-Git Paste Install, Debugging & Public Store): ${base}/reference/install-debug-and-store.md
`;
}

function composeLlmsTxt(locale, methodCount) {
  const base = locale.siteBase;
  if (locale.lang === "zh") {
    return `# Block 文档中心

> Block（https://block.cooool.top）是一款面向 macOS、Windows 与 Linux 的免费开源（Apache 2.0）本地优先 Markdown 块笔记软件。插件运行在内置 \`wazero\` + \`quickjs-ng\` 堆外沙盒（按需增至 3 GiB，支持同步与 \`async\`）或离线同源 WebView（\`file_viewers\` / \`stages\`，Range 零拷贝流）中；首次安装默认启用，支持无 Git 粘贴 AI 代码一键安装，也可通过 \`blockmd-plugin\` Topic 独立建仓免 PR 上架商店。本文件由 \`bun run docs:sync\` 自动生成（当前 AST 校验 **${methodCount}** 个 \`host.*\` 方法）。

## 文档中心与总入口

- [文档中心首页（中文）](https://docs.block.cooool.top/zh/): Block 中文文档入口与 1+5+3 插件模块化体系
- [Documentation Center (English)](https://docs.block.cooool.top/): English documentation home
- [English llms.txt](https://docs.block.cooool.top/llms.txt): English index for LLMs and coding agents
- [AI 精简路由规范（zh/plugin-dev-for-ai.md）](https://docs.block.cooool.top/zh/plugin-dev-for-ai.md): L0 架构地图、最小起步骨架与全部模块原始 Markdown 直链

## L0 · 总控地图（≤ 6 KB，AI 首读入口）

- [00 · 架构总览与按需路由（网页）](${base}/00-architecture-and-router) · [原始 Markdown](${base}/00-architecture-and-router.md): 全景 ASCII 架构图、堆外 3 GiB 与零拷贝流设计、红绿灯能力表、需求路由表与 5 条零报错铁律

## L1 · 完整可运行场景模板（零删节，直接抄用）

- [模板 01 · 零依赖单文件工具](${base}/templates/01-single-file-tool.md): \`/* @block-plugin {...} */\` 粘贴即装、同步/\`async\`、表单、存储、Toast
- [模板 02 · 笔记、选区与 AI 助手](${base}/templates/02-note-editor-ai.md): 笔记读写（\`expected_revision\` 与脏保护）、选区替换、\`host.ai.complete\`、保存钩子
- [模板 03 · 文件树识别与原生/外部打开](${base}/templates/03-file-tree-and-open.md): 非 Markdown 文件识别、右键菜单、\`host.workspace.open_file\`、\`host.system.open_file\` 与目录分页
- [模板 04 · 大文件与 PDF 自定义查看器](${base}/templates/04-large-file-viewer.md): 纯声明式零 \`main.js\` \`contributes.file_viewers\` + \`getFileUrl()\` Range 流 + \`stages\` + \`host.fs.create_asset_url()\`
- [模板 05 · 零 JS 语言高亮与主题皮肤](${base}/templates/05-language-and-theme.md): 声明式 \`contributes.languages\` + \`grammars/*.json\` 与 Ocean Paper \`contributes.themes\`

## L2 · 超详尽权威参考（逐字段写透）

- [参考 01 · 全量 \`host.*\` API 字典（${methodCount} 方法）](${base}/reference/host-api-reference.md): Go AST 自动提取总表、请求/响应 JSON、相对 vs 绝对路径、错误码与最小调用示例
- [参考 02 · 清单、UI 与扩展点 Schema](${base}/reference/manifest-and-ui-schema.md): 完整 \`manifest.json\`、本地宽松 vs 商店严格对照、16 种 \`UIItem\` 卡片、全部 \`contributes\` 与 \`window.blockView\`
- [参考 03 · 安装、调试与公开商店](${base}/reference/install-debug-and-store.md): 无 Git 粘贴安装、\`.zip\`/目录导入、复制报错给 AI、公开商店 \`blockmd-plugin\` 采集与 \`block-plugin-check\`

## 官网与仓库资源

- [Block 官网](https://block.cooool.top/): 产品概览与下载入口
- [官网 llms.txt](https://block.cooool.top/llms.txt): 官网产品摘要
- [最新版本接口 (latest.json)](https://block.cooool.top/api/latest.json): 各平台最新版本号与下载元数据
- [GitHub 仓库](https://github.com/eachann1024/block): Block 桌面端源码与文档源
`;
  }

  return `# Block Documentation

> Block (https://block.cooool.top) is a free, open-source (Apache 2.0), local-first Markdown block note-taking desktop app for macOS, Windows, and Linux. Plugins run inside an off-heap \`wazero\` + \`quickjs-ng\` sandbox (growing on demand up to 3 GiB; supports sync & \`async\`) or offline same-origin WebViews (\`file_viewers\` / \`stages\` with zero-copy HTTP Range streaming). Newly installed plugins enable automatically, support zero-Git paste-to-install directly from AI replies, and publish to the public App Store via independent GitHub repos with the \`blockmd-plugin\` topic (no PR required). Generated automatically by \`bun run docs:sync\` (**${methodCount}** AST-verified \`host.*\` methods).

## Documentation Home & Entry Points

- [Documentation Center (English)](https://docs.block.cooool.top/): Main English entry point and 1+5+3 modular plugin docs
- [文档中心首页（中文）](https://docs.block.cooool.top/zh/): Chinese documentation home
- [Chinese llms.txt](https://docs.block.cooool.top/zh/llms.txt): Chinese index for LLMs and coding agents
- [AI Router Spec (plugin-dev-for-ai.md)](https://docs.block.cooool.top/plugin-dev-for-ai.md): L0 master architecture map, starter skeleton, and direct raw Markdown links to all modules

## L0 · Master Map (<= 6 KB, Read First)

- [00 · Architecture & Router (Web)](${base}/00-architecture-and-router) · [Raw Markdown](${base}/00-architecture-and-router.md): End-to-end ASCII diagram, off-heap 3 GiB & zero-copy streaming model, traffic-light capability matrix, intent router, and 5 zero-error rules

## L1 · Complete Runnable Scenario Templates (Zero Truncation)

- [Template 01 · Zero-Dependency Single-File Tool](${base}/templates/01-single-file-tool.md): \`/* @block-plugin {...} */\` paste-to-install, sync/\`async\`, forms, storage, toast
- [Template 02 · Note Editor & AI Assistant](${base}/templates/02-note-editor-ai.md): Note CRUD (\`expected_revision\` & dirty guard), selection edit, \`host.ai.complete\`, save hook
- [Template 03 · File Tree & Native/External Open](${base}/templates/03-file-tree-and-open.md): Non-Markdown files in tree, context menus, \`host.workspace.open_file\`, \`host.system.open_file\`, paginated \`host.fs.list\`
- [Template 04 · Large File & PDF Custom Viewer](${base}/templates/04-large-file-viewer.md): Zero-\`main.js\` declarative \`contributes.file_viewers\` + \`getFileUrl()\` Range stream + \`stages\` + \`host.fs.create_asset_url()\`
- [Template 05 · Zero-JS Language & Theme Skin](${base}/templates/05-language-and-theme.md): Declarative \`contributes.languages\` + \`grammars/*.json\` and Ocean Paper \`contributes.themes\`

## L2 · Exhaustive Authoritative References

- [Reference 01 · Full \`host.*\` API Dictionary (${methodCount} methods)](${base}/reference/host-api-reference.md): Go AST auto-synced index table, request/response JSON, relative vs absolute path rules, error codes, and minimal call snippets
- [Reference 02 · Manifest, UI & Contributions Schema](${base}/reference/manifest-and-ui-schema.md): Full \`manifest.json\`, Local Dev Lenient vs Public Store Strict table, 16 standalone \`UIItem\` cards, all \`contributes\`, and complete \`window.blockView\` API
- [Reference 03 · Install, Debugging & Public Store](${base}/reference/install-debug-and-store.md): Zero-Git paste install, \`.zip\`/folder import, Copy Error for AI, public Store \`blockmd-plugin\` crawling, and \`block-plugin-check\`

## Website & Repository Resources

- [Block Website](https://block.cooool.top/en/): Product overview and downloads
- [Website llms.txt](https://block.cooool.top/llms.txt): Product overview summary
- [Latest Release Metadata (latest.json)](https://block.cooool.top/api/latest.json): Latest version and download metadata per platform
- [GitHub Repository](https://github.com/eachann1024/block): Desktop source code and documentation source
`;
}

async function syncOrCheckFile(relPath, expected, checkOnly, errors) {
  const fullPath = resolve(ROOT, relPath);
  if (checkOnly) {
    let existing = "";
    try {
      existing = await readFile(fullPath, "utf8");
    } catch (err) {
      if (err.code !== "ENOENT") throw err;
    }
    if (existing !== expected) {
      errors.push(`docs-sync: ${relPath} is out of sync; run \`bun run docs:sync\``);
    }
  } else {
    await writeFile(fullPath, expected, "utf8");
    console.log(`Synced ${relPath} (${Buffer.byteLength(expected, "utf8")} bytes)`);
  }
}

async function main() {
  const checkOnly = process.argv.includes("--check");
  const errors = [];

  // 1. Extract live dispatched host.* methods from Go AST
  const dispatched = await extractDispatchedHostMethods();
  if (dispatched.size === 0) {
    throw new Error("extract_host_methods returned 0 methods");
  }

  // Ensure every dispatched Go method has metadata in HOST_API_CATALOG
  const missingCatalog = [...dispatched].filter((m) => !HOST_API_BY_METHOD.has(m)).sort();
  if (missingCatalog.length > 0) {
    errors.push(
      `host-api-catalog: scripts/host_api_catalog.mjs is missing dispatched method(s): ${missingCatalog.join(", ")}`,
    );
  }

  // 2. Validate modular layout & L0 size budget + sync/check per locale
  for (const locale of LOCALES) {
    for (const mod of MODULE_FILES) {
      const rel = `${locale.dir}/${mod}`;
      try {
        const st = await stat(resolve(ROOT, rel));
        if (mod === "00-architecture-and-router.md" && st.size > L0_MAX_BYTES) {
          errors.push(
            `l0-size-gate: ${rel} is ${st.size} bytes (exceeds ${L0_MAX_BYTES} bytes / 6 KiB limit)`,
          );
        }
      } catch {
        errors.push(`modular-docs: missing required module ${rel}`);
      }
    }

    // Sync/check auto-generated host.* index table inside reference/host-api-reference.md
    const apiRefRel = `${locale.dir}/reference/host-api-reference.md`;
    const apiRefRaw = await readFile(resolve(ROOT, apiRefRel), "utf8");
    const generatedTable = buildHostMethodsTable(dispatched, locale.lang);
    const updatedApiRef = replaceMarkerBlock(apiRefRaw, apiRefRel, generatedTable);
    await syncOrCheckFile(apiRefRel, updatedApiRef, checkOnly, errors);

    // Ensure every dispatched method is documented in the detailed reference body below the table
    const bodyAfterTable = updatedApiRef.slice(updatedApiRef.indexOf(TABLE_END) + TABLE_END.length);
    const undocumentedInBody = [...dispatched]
      .filter((m) => !bodyAfterTable.includes(`\`${m}\``))
      .sort();
    if (undocumentedInBody.length > 0) {
      errors.push(
        `host-methods-body-gate: ${apiRefRel} is missing detailed docs for: ${undocumentedInBody.join(", ")}`,
      );
    }

    // Compose compact AI router spec & llms.txt
    const l0Raw = await readFile(resolve(ROOT, `${locale.dir}/00-architecture-and-router.md`), "utf8");
    const aiGuide = composeAiGuide(locale, l0Raw, dispatched.size);
    const llms = composeLlmsTxt(locale, dispatched.size);
    await syncOrCheckFile(locale.aiGuideOutput, aiGuide, checkOnly, errors);
    await syncOrCheckFile(locale.llmsOutput, llms, checkOnly, errors);
  }

  if (errors.length > 0) {
    for (const msg of errors) console.error(msg);
    process.exit(1);
  }
  if (checkOnly) {
    console.log(
      `docs:check passed (${dispatched.size} AST-verified host.* methods across 2 locales × ${MODULE_FILES.length} files).`,
    );
  }
}

await main();
