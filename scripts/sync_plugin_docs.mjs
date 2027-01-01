#!/usr/bin/env node
/**
 * Single-source synchronization and anti-drift verification for Block's plugin
 * documentation, embedded MCP offline guides, and AI developer prompts:
 *   1. Extracts live source-of-truth facts from Go AST (`scripts/extract_plugin_facts`):
 *      - host_methods (all dispatched `host.*` methods)
 *      - permissions (all valid permissions split by sensitive / events / exempt)
 *      - ui_item_kinds (all `ItemKind` values)
 *      - contributes_keys (all `Contributes` JSON fields)
 *      - block_view_methods (`window.blockView` methods for file_viewers & stages)
 *   2. Auto-generates and verifies:
 *      - via `scripts/gen_api_reference` (spec data in internal/plugins/apiref*.go):
 *        host-api-reference.md §1 index table + per-method dictionary,
 *        manifest-and-ui-schema.md UI field dictionary, reference/block-plugin.d.ts
 *      - docs/plugin-dev-for-ai.md (+ zh) compact router with direct links
 *      - docs/llms.txt (+ zh) modular LLM discovery index
 *      - internal/plugins/docs_embed.json.br Brotli-compressed mirror of docs/{,zh/}plugins/**
 *      - internal/plugins/ai_prompt_gen.go (App in-product AI prompt SSOT)
 *      - docs/.vitepress/theme/aiPrompt.ts (Docs site AI prompt SSOT, 100% same source)
 *   3. Enforces anti-drift gates (in both sync and `--check` mode):
 *      - L0 `00-architecture-and-router.md` <= 6 KiB
 *      - Every dispatched `host.*` method, UIPage struct and UIItem kind has a spec
 *        whose fields match the Go types / decode structs (CheckAPIRef)
 *      - Every `contributes` key has a glossary entry and a valid EN/ZH recipe in
 *        `templates/06-contributes-recipes.md` (byte-for-byte code parity, real Go
 *        manifest/resource validator, JS syntax parse, and `host.*` allowlist)
 *      - Zero drift across all generated artifacts & embedded docs mirror
 *      - Zero occurrences of falsified identifiers (`fs:read`, `fs:write`,
 *        `host.storage.delete`, `blockView.writeText`) anywhere in `docs/`
 *
 * Usage:
 *   bun scripts/sync_plugin_docs.mjs          # regenerate all derived outputs
 *   bun scripts/sync_plugin_docs.mjs --check  # exit 1 if any output or gate fails
 */
import { mkdir, mkdtemp, readdir, readFile, rm, stat, writeFile } from "node:fs/promises";
import { agentIndex, pluginIndex } from './plugin_doc_index.mjs';
import { execFile, spawn } from "node:child_process";
import { tmpdir } from "node:os";
import { promisify } from "node:util";
import { dirname, posix, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { brotliCompressSync, brotliDecompressSync, constants as zlibConstants } from "node:zlib";

const execFileAsync = promisify(execFile);
const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");

const TABLE_END = "<!-- host-methods-table:end -->";
const L0_MAX_BYTES = 6144;
const RECIPES_REL_PATH = "templates/06-contributes-recipes.md";

const MODULE_FILES = [
  "README.md",
  "catalog.md",
  "00-architecture-and-router.md",
  "templates/01-single-file-tool.md",
  "templates/02-note-editor-ai.md",
  "templates/03-file-tree-and-open.md",
  "templates/04-large-file-viewer.md",
  "templates/05-language-and-theme.md",
  RECIPES_REL_PATH,
  "reference/host-api-reference.md",
  "reference/manifest-and-ui-schema.md",
  "reference/workflows.md",
  "reference/install-debug-and-store.md",
];

// Plain-language glosses for every contributes key (validated against Go AST facts.contributes_keys).
const CONTRIBUTES_GLOSSARY = {
  commands: { zh: "命令/快捷键", en: "commands/shortcuts" },
  titlebar_buttons: { zh: "顶栏按钮", en: "titlebar button" },
  page_menu: { zh: "页面⋯菜单", en: "page ... menu" },
  editor_menu: { zh: "编辑器右键、选区浮栏与块菜单", en: "editor context menu, selection toolbar and block menu" },
  slash_menu: { zh: "斜杠菜单，order 为负数排在内置项前", en: "slash menu, negative order before built-ins" },
  sidebar_menu: { zh: "文件树右键", en: "file tree context menu" },
  table_column_menu: { zh: "表格列头右键，写前确认受影响行", en: "table column menu with row review" },
  mindmap_node_menu: { zh: "导图节点右键，按版本批量增移节点", en: "mind map node menu with versioned batch edits" },
  tab_menu: { zh: "标签页右键", en: "tab context menu" },
  menubar_items: { zh: "系统菜单栏图标", en: "OS menubar icon" },
  ai_references: { zh: "AI 引用候选，由用户选择", en: "user-selected AI references" },
  panels: { zh: "右侧面板", en: "right side panel" },
  sidebar_sections: { zh: "左栏卡片", en: "left sidebar card" },
  dialogs: { zh: "弹窗", en: "modal dialog" },
  settings_sections: { zh: "设置页区块", en: "settings section" },
  status_items: { zh: "底部状态栏", en: "status bar" },
  file_badges: { zh: "文件树角标", en: "file tree badge" },
  file_icons: { zh: "文件图标包", en: "file icon pack" },
  ignored_dirs: { zh: "隐藏目录", en: "hidden dirs" },
  converters: { zh: "本地导入导出、图片处理与附件缩略图", en: "local import, export, image processing and thumbnails" },
  file_viewers: { zh: "打开某种格式", en: "open a file format in a tab" },
  inline_views: { zh: "链接或围栏交互视图", en: "interactive link or fence view" },
  stages: { zh: "全屏网页舞台", en: "full-screen web stage" },
  languages: { zh: "语法高亮", en: "syntax highlighting" },
  themes: { zh: "主题皮肤", en: "theme skin" },
  backdrops: { zh: "编辑区背景", en: "editor background" },
  block_types: { zh: "原生内容块与斜杠模板", en: "native blocks and slash templates" },
  block_decorators: { zh: "特殊块装饰与跨端渲染", en: "block decorators and cross-platform rendering" },
  search_sources: { zh: "本地搜索与附件分页检索", en: "local search and attachment pages" },
  uri_handlers: { zh: "入站链接路由", en: "inbound URI route" },
};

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

const FORBIDDEN_DOC_IDENTIFIERS = [
  { label: "fs:read", re: /(?<![a-z0-9_:-])fs:read(?![a-z0-9_:-])/i },
  { label: "fs:write", re: /(?<![a-z0-9_:-])fs:write(?![a-z0-9_:-])/i },
  { label: "host.storage.delete", re: /(?<![a-z0-9_.])host\.storage\.delete(?![a-z0-9_])/i },
  { label: "blockView.writeText", re: /(?<![a-z0-9_.])blockView\.writeText(?![a-z0-9_])/i },
];

async function extractPluginFacts() {
  const { stdout } = await execFileAsync(
    "go",
    ["run", "./scripts/extract_plugin_facts"],
    {
      cwd: ROOT,
      env: { ...process.env, CGO_ENABLED: "0" },
    },
  );
  const facts = JSON.parse(stdout);
  if (!Array.isArray(facts.host_methods) || facts.host_methods.length === 0) {
    throw new Error("extract_plugin_facts returned 0 host_methods");
  }
  if (!facts.permissions || !Array.isArray(facts.permissions.all) || facts.permissions.all.length === 0) {
    throw new Error("extract_plugin_facts returned empty permissions");
  }
  if (!Array.isArray(facts.ui_item_kinds) || facts.ui_item_kinds.length === 0) {
    throw new Error("extract_plugin_facts returned empty ui_item_kinds");
  }
  if (!Array.isArray(facts.contributes_keys) || facts.contributes_keys.length === 0) {
    throw new Error("extract_plugin_facts returned empty contributes_keys");
  }
  if (
    !facts.block_view_methods ||
    !Array.isArray(facts.block_view_methods.file_viewers) ||
    !Array.isArray(facts.block_view_methods.stages)
  ) {
    throw new Error("extract_plugin_facts returned invalid block_view_methods");
  }
  return facts;
}

function formatBlockViewList(methods) {
  const syncEvents = new Set(["onThemeChange", "onEvent"]);
  const asyncList = methods.filter((m) => !syncEvents.has(m)).map((m) => `${m}()`);
  const eventList = methods.filter((m) => syncEvents.has(m)).map((m) => `${m}(fn)`);
  const parts = [];
  if (asyncList.length > 0) parts.push(`await ${asyncList.join("|")}`);
  if (eventList.length > 0) parts.push(eventList.join("|"));
  return parts.join(" · ");
}

function formatContributesWithGlossary(keys, lang) {
  const missing = keys.filter((k) => {
    const entry = CONTRIBUTES_GLOSSARY[k];
    return !entry || !entry.zh || !entry.en;
  });
  if (missing.length > 0) {
    throw new Error(
      `contributes-glossary: scripts/sync_plugin_docs.mjs CONTRIBUTES_GLOSSARY is missing gloss(es) for: ${missing.join(", ")}`,
    );
  }
  return keys.map((k) => `${k}(${CONTRIBUTES_GLOSSARY[k][lang]})`).join("|");
}

function buildUnifiedPromptTemplates(facts, blockExample) {
  const sensitivePerms = facts.permissions.sensitive.join("|");
  const eventPerms = facts.permissions.events.join("|");
  const uiKinds = facts.ui_item_kinds.join("|");
  const contribKeysZh = formatContributesWithGlossary(facts.contributes_keys, "zh");
  const contribKeysEn = formatContributesWithGlossary(facts.contributes_keys, "en");
  const fvMethods = formatBlockViewList(facts.block_view_methods.file_viewers);
  const inlineMethods = formatBlockViewList(facts.block_view_methods.inline_views);
  const stageMethods = formatBlockViewList(facts.block_view_methods.stages);
  const methodCount = facts.host_methods.length;
  const docs = (base) => ["reference/workflows", "reference/host-api-reference", "reference/manifest-and-ui-schema", "reference/install-debug-and-store", "templates/06-contributes-recipes"]
    .map((path) => base + "/" + path + ".md").join("\n");

  const mcpHeaderZh = `[本机 Block MCP 运行中] 有本机工具时先查能力与已安装项，按实际返回值处理安装。\n\n`;
  const mcpHeaderEn = `[Local Block MCP running] If local tools are available, check capabilities and installed plugins. Follow the install result.\n\n`;

  const promptTemplateZh = `你是 Block 插件助手。Block 打开时优先走自动通道，尽量零手动。

## 1. 执行通道（按序选用）
① 已连 block MCP：用 get_plugin_guide(topic) 查对应示例。install_dev_plugin(id,files) 后核对 get_plugin_status(id)，修复后 reload_plugin(id)。需要时用 open_plugin_settings(id)。
② 未连 MCP 但能读本机文件+发 HTTP/跑命令：读 {{MCP_INFO_PATH}}（不要在回复中输出 token：它能直接操控本机插件），running=true 时带 Authorization: Bearer <token> 向 url 发 JSON-RPC tools/call 执行 ① 工具；无法发 HTTP 则直接写入 {{DEV_ROOT}}/<id>/ 由 Block 自动接管。
③ 仅纯网页对话 AI：用户多半没有开发工具，不要求装工具/跑命令，按下方协议输出完整代码，文末仅附 3 步：① 复制回复 ② 应用商店「粘贴代码安装」③ 使用方式。

## 2. 协议与骨架（serve 同步/async 通吃）
单文件粘贴：未指定 surfaces 或 contributes 的运行时插件默认提供设置页。main.js 顶注 /* @block-plugin {"id":"my-tool","name":{"zh":"工具","en":"Tool"},"summary":{"zh":"简介","en":"Summary"},"permissions":[]} */
按文件输出时，把 === FILE: 相对路径 === 单独放在每个代码块上方、围栏外。每份文件有自己的代码块，不能用一个代码块包住整条回复。纯 block_types 只需 manifest.json，格式见第 4 节。只读 file_viewers、languages 和独立代码块渲染器也可省 main.js。
项目词典等静态资料用 ai_references，无需入口和权限。用户在 AI 输入框点「引用」选择预览后才加入草稿，插件不得代发。panels 与 AI 在右栏切换，隐藏时的刷新合并到重新显示时。
import { serve, callHost } from '/runtime/block-sdk.js';
let loc='zh'; const tr=(z,e)=>String(loc).startsWith('en')?e:z;
serve(async(m,p)=>{
  if(m==='plugin.initialize'){loc=p?.locale||'zh';return{ready:true};}
  if(m==='plugin.render'){const v=p?.values?.k??callHost('host.storage.get',{key:'k'})?.value??'';return{page:{title:tr('示例','Demo'),cards:[{id:'c',title:tr('设置','Settings'),items:[{kind:'input',id:'k',label:tr('配置','Config'),value:v},{kind:'actions',buttons:[{id:'run',label:tr('保存','Save'),variant:'primary'}]}]}]},values:{k:v}};}
  if(m==='plugin.action'&&p?.action_id==='run'){callHost('host.storage.set',{key:'k',value:p?.values?.k??''});callHost('host.ui.toast',{message:tr('完成','Done'),tone:'success'});return{ok:true};}
  return m==='plugin.shutdown'?{ok:true}:{handled:false};
});

## 3. 权限、控件与扩展点（另有 ${methodCount} 个 host.* 方法，见接口字典）
- 用户可在插件的「更多 → 笔记本访问权限」随时收窄范围。只读时声明 notes:read，每次初始化重新调用 host.notebooks.list，处理空列表和撤权，勿回退到缓存路径。切换笔记本或更改授权会取消搜索和转换。重新选择来源并发起新操作，不复用旧索引、命令或面板。
- 敏权(${facts.permissions.sensitive.length})：${sensitivePerms}
- 事件(${facts.permissions.events.length})：${eventPerms}（storage/ui:*/system:notify/system:badge 免声明）
- 单篇协同经全员同意后，发起人已运行且获该笔记本授权的 events:workspace 插件仅收到 {event:"collab.ended"}。交互块可配 snapshot_renderer，发起人自选分享经验证的静态 SVG 或 PNG，访客不运行脚本。
- UIItem(${facts.ui_item_kinds.length})：${uiKinds}
- contributes(${facts.contributes_keys.length})：${contribKeysZh}
- blockView(file_viewers)：${fvMethods}
- blockView(inline_views)：${inlineMethods}。block_types.preview_view 可引用同插件匹配语言的本地视图，在预览中自动显示。用 mounts 声明 link_menu、link_button 或 block_button，placements 可含 side、float、full。full 由宿主在编辑区放大并处理留白与玻璃外框，页面只画内容。用 getInitState 的 palette、layout 和 onEvent 的 theme.changed、layout.changed 自适应。仅在点击中 requestPlacement 已声明布局，菜单用 preventDefault 消费 Esc。reportError 只传 input/load/render 和可选 retry/source（仅围栏可用 source）。按 hosts 或 languages 匹配。source:link 由宿主隔离打开原站且没有插件桥。离线页面通过 plugin.inline_action 调入口，联网须声明 network 和非空 network_domains，见 get_plugin_guide("inline_views")。
- 文件夹名单击复用唯一可用的 sidebar_menu 命令。仅一项设 targets:["folder"] 和 folder_open:true，申请 notes:read，读取 context.folder，保留右键入口。
- 检查 workspace_controls。文件树多选用 sidebar_menu 的 multi_select 和 context.sidebar_selection。用 host.workspace.move_selection 预览并确认移动。events:workspace 可订阅标签、笔记本切换和批量移动，host.workspace.tabs 读取临时标识。激活标签和请求布局需 commands:execute 与前台用户操作。
- blockView(stages)：${stageMethods}

## 4. 从实际目标选路径
- 笔记内的清单、卡片和字段可以只交付 manifest.json，保留文件分隔行。下面是已校验的清单示例，按需求改写。style 可用 card、checklist、fields。
=== FILE: manifest.json ===
~~~json
${blockExample}
~~~

- 请求 JSON 或本机 API：manifest 顶层声明 "permissions":["network"]，可选但推荐 "network_domains":["api.example.com"] 限制请求和重定向。入口脚本用 host.http.request，默认 GET。先检查状态码再解析正文。
  const r=callHost("host.http.request",{url:"https://api.example.com/status"}); if(r.status===200){const data=JSON.parse(r.body);}
  本机示例用 127.0.0.1:11434 并同步修改 URL。直接传文件用 body_file_path 或 save_to_path，另需 system:fs 和路径授权。
- 文件转换用 converters 和 files:convert。独立模块默认导出同步函数 (request, read)，只处理当次快照和流。查 get_plugin_guide("converters")。
- 自制界面展示在线数据：stages 的 HTML 和脚本随包放 web/。页面 await window.blockView.invoke("refresh",{})，入口在 plugin.stage_action 核对 p.stage_id 和 p.action，向固定服务请求，只返回所需数据。file_viewers 也离线加载资源，声明 invoke:true 和运行时后可调用 plugin.viewer_action，读大文件用 await window.blockView.getFileUrl()，舞台用 host.fs.create_asset_url。
- 系统浏览器：窗口聚焦时由用户点击，以 system:open 调用 callHost("host.system.open_url",{url:"https://example.com"})，仅打开链接无需 network。要在正文中操作网页，写入独占一段的普通 Markdown HTTP 或 HTTPS 链接（如 http://example.com 或 http://localhost:5173），提示用户选「展开」。拖入笔记的 HTML 文件链接也可展开。本机重开笔记自动恢复展开的网页，各笔记共享网站登录状态。不要生成 iframe。网站存储不保证保留未保存作品，提示用户在网站保存作品后把分享链接贴进笔记。插件不能自行加载或控制嵌入的网页，也不能创建原生窗口。回调用 uri_handlers + events:uri 和 plugin.uri。
- 全局搜索在用户勾选 search_sources 后调用 plugin.search（notes:read）或 plugin.extract_pages（search:attachments，声明 extensions，返回 version 和 pages）。只在本机处理，不能联网或写入。
- 跨笔记查询：在清单声明 notes:read，用 host.notes.list、host.notes.read，在 panels 展示。静态代码块渲染器只画当前围栏。多步菜单用命令打开 dialogs。定时任务用 events:system + host.scheduler.register，日历任务指定 calendar、时区和 missed，支持 paused，退出后不运行。后台可 host.system.notify，等用户操作再打开交互界面。开发插件用 simulate_plugin_event({id,event:"note.saved"}) 模拟保存，沙盒仅允许读取虚拟样例。
- 正文选区和块操作复用 commands，editor_menu 的 placement 可选 toolbar 或 block。块命令带原 id、version 返回 block_result.kind 或 hints。slash_menu 的 suggest:true 通过 plugin.slash_suggest 返回候选。均需 editor:read，修改另需 editor:write。
- 表单更新走 plugin.render，保存走 plugin.action。host.ui.toast 的 message 必填，tone 可省。宿主绘制启停与卸载。menubar_items 图标需 stroke_paths。themes 需要 entry 和 PascalCase 配色键。
- 清单用严格 JSON。顶层插件 id 匹配 ^[a-z0-9][a-z0-9-]{1,47}$，命令等挂载项 id 匹配 ^[a-z][a-z0-9_-]{0,31}$，例如 show_status。

## 5. 查证 API 和可运行示例
- 有 MCP 时，先用 list_installed_plugins、get_plugin_status 和 get_plugin_guide("catalog") 查已有入口。run_plugin_command 只请求可见命令，等用户确认。
- 用 get_plugin_guide("patterns") 选方案，联网查 patterns/network、本机服务查 patterns/local-ai。若某种界面受限，检查入口脚本、原生块与其他界面的可行路线。挂载点名（如 panels、block_types）直接返回该插件的必要文件示例。
- 完整场景（get_plugin_guide）：设置页/表单/存储→templates/01-single-file-tool；笔记读写/选区/AI→templates/02-note-editor-ai；文件树右键/内外部打开→templates/03-file-tree-and-open；让 Block 打开任意格式(docx/xlsx/epub/PDF/媒体)→templates/04-large-file-viewer；语法高亮/主题→templates/05-language-and-theme；全部挂载点菜谱→templates/06-contributes-recipes。
- API 名就是 MCP topic。get_plugin_guide("host.notes.read, host.ui.toast, kv") 可合查，types 给完整类型。用当前版本契约核对权限、字段和返回值，额外字段可能被忽略或拒绝。
- 没有 MCP 时用下列实际文档，按接口或主题名在正文查找。无读网工具时按上面的签名和示例实现可确认的功能，标明还需核对的接口。无需用户安装工具。
${docs(LOCALES.find((l) => l.lang === "zh").siteBase)}

## 6. 安装结果
遵循 reply_instruction。检查 installed、enabled、approval_status、errors。待确认时请用户查看 Block 的权限请求，确认后再查状态。同 ID 更新保留原启停状态。settings_opened 仅表示已请求打开界面。has_settings_page 为 false 时打开「设置 → 已安装」中的宿主管理页，需说明实际挂载点。纯 block_types 在空行输入 / 选择块。没有实际安装时只给操作步骤。

需求：`;

  const promptTemplateEn = `You are a Block plugin assistant. While Block is open, prefer automated channels for zero manual steps.

## 1. Execution Channels (Priority Order)
1) Connected to Block MCP: look up get_plugin_guide(topic), call install_dev_plugin(id,files), verify with get_plugin_status(id) and reload_plugin(id) after fixes. Use open_plugin_settings(id) when needed.
2) No MCP, local file-read + HTTP/shell: read {{MCP_INFO_PATH}} (do not print its token: it controls local plugins). If running=true, POST JSON-RPC tools/call to url with Authorization: Bearer <token> using (1) tools. Else write to {{DEV_ROOT}}/<id>/ for auto-install.
3) Pure web AI: users may lack dev tools, so don't require Git/Go/Node/CLI; output complete code via protocol below, ending with 3 brief steps: (1) Copy reply (2) App Store "Paste Code to Install" (3) How to use.

## 2. Protocol & Skeleton (sync/async serve)
Single-file paste: a runtime plugin without surfaces or contributes gets a settings page by default. Start main.js with /* @block-plugin {"id":"my-tool","name":{"zh":"工具","en":"Tool"},"summary":{"zh":"简介","en":"Summary"},"permissions":[]} */
For named files, put === FILE: relative/path === on its own line ABOVE and OUTSIDE each code fence. Fence the contents of each file separately. Never wrap the whole answer in a code block. Pure block_types need only manifest.json as shown in section 4. Read-only file_viewers, languages and standalone code renderers can also omit main.js.
Use ai_references for static glossary entries without an entry point or permissions. Users pick a preview in the AI composer and send it themselves. Panels share the right dock with AI. Hidden refreshes coalesce until the panel returns.
import { serve, callHost } from '/runtime/block-sdk.js';
let loc='en'; const tr=(z,e)=>String(loc).startsWith('en')?e:z;
serve(async(m,p)=>{
  if(m==='plugin.initialize'){loc=p?.locale||'en';return{ready:true};}
  if(m==='plugin.render'){const v=p?.values?.k??callHost('host.storage.get',{key:'k'})?.value??'';return{page:{title:tr('示例','Demo'),cards:[{id:'c',title:tr('设置','Settings'),items:[{kind:'input',id:'k',label:tr('配置','Config'),value:v},{kind:'actions',buttons:[{id:'run',label:tr('保存','Save'),variant:'primary'}]}]}]},values:{k:v}};}
  if(m==='plugin.action'&&p?.action_id==='run'){callHost('host.storage.set',{key:'k',value:p?.values?.k??''});callHost('host.ui.toast',{message:tr('完成','Done'),tone:'success'});return{ok:true};}
  return m==='plugin.shutdown'?{ok:true}:{handled:false};
});

## 3. Permissions, controls and extensions (see the API reference for ${methodCount} host.* methods)
- Users can narrow access at any time under More → Notebook access. For read-only plugins declare notes:read, call host.notebooks.list after each initialization and handle empty results or revocation without falling back to cached paths. A notebook switch or access change cancels searches and conversions. Select sources again and start fresh actions. Discard previous indexes, commands and panels.
- Sensitive(${facts.permissions.sensitive.length}): ${sensitivePerms}
- Events(${facts.permissions.events.length}): ${eventPerms} (storage/ui:*/system:notify/system:badge auto-granted)
- With unanimous consent, running host plugins with events:workspace and access to the shared notebook receive only {event:"collab.ended"} when a note share ends. Interactive blocks can declare snapshot_renderer for host-opted static SVG or PNG sharing. Guests run no plugin scripts.
- UIItem(${facts.ui_item_kinds.length}): ${uiKinds}
- contributes(${facts.contributes_keys.length}): ${contribKeysEn}
- blockView(file_viewers): ${fvMethods}
- blockView(inline_views): ${inlineMethods}. Select hosts or languages. block_types.preview_view can reference a matching local view in this plugin for automatic preview. Declare mounts (link_menu, link_button, block_button) and placements (side, float, full). For full, the host expands in the editor and owns the shell, corners and toolbar insets. Draw content only. Follow initial palette/layout and theme.changed/layout.changed via onEvent. Call requestPlacement for a declared layout only on click. Menus consume Esc with preventDefault. reportError takes input/load/render and optional retry/source (source for fences only). source:link opens an isolated website with no bridge. Offline pages call plugin.inline_action. HTTP requires network and nonempty network_domains. See get_plugin_guide("inline_views").
- For folder name clicks, set targets:["folder"] and folder_open:true on one sidebar_menu entry with notes:read. Read context.folder. Keep the context menu available if multiple plugins opt in.
- Check workspace_controls. Use sidebar_menu multi_select and context.sidebar_selection for tree snapshots. Request preview and confirmation via host.workspace.move_selection. Subscribe to tab, notebook switch and batch move events via events:workspace. Read temporary IDs with host.workspace.tabs. Tab activation and layout requests require commands:execute and a foreground action.
- blockView(stages): ${stageMethods}

## 4. Choose a path by goal
- To insert checklists, cards or fields in notes, adapt this validated manifest-only example. Keep the file delimiter. Supported styles are card, checklist and fields.
=== FILE: manifest.json ===
~~~json
${blockExample}
~~~

- Fetch JSON or call a local API: declare "permissions":["network"] in the manifest. Optional "network_domains":["api.example.com"] is recommended to restrict requests and redirects. In the entry script use host.http.request (defaults to GET). Check the status before parsing the body.
  const r=callHost("host.http.request",{url:"https://api.example.com/status"}); if(r.status===200){const data=JSON.parse(r.body);}
  For local services use e.g. 127.0.0.1:11434 and change the URL too. For direct file transfers use body_file_path or save_to_path with system:fs and path access.
- For local conversions use converters with files:convert. Default-export a synchronous (request, read) function in an isolated module. See get_plugin_guide("converters").
- Live data in custom UI: bundle offline Stage HTML and scripts under web/. Call await window.blockView.invoke("refresh",{}) in the page. In plugin.stage_action check p.stage_id and p.action, fetch from a fixed service and return only the data needed. Offline file_viewers with invoke:true dispatch plugin.viewer_action via a runtime. Use await window.blockView.getFileUrl() for large files in viewers and host.fs.create_asset_url for stages.
- System browser: a click in a focused window can use system:open with callHost("host.system.open_url",{url:"https://example.com"}). Opening a link alone needs no network permission. To show a site inline, write a regular Markdown HTTP or HTTPS link such as http://example.com or http://localhost:5173 in its own paragraph and suggest Expand. HTML file links dropped into the note can also expand. Expanded pages reload when the note reopens. Website sign-ins are shared across notes on this device. Do not generate an iframe. Site storage cannot guarantee recovery of unsaved work. Suggest saving on the site and pasting the share link into the note. Plugins cannot load or control the embedded site or create native windows. For callbacks use uri_handlers, events:uri and plugin.uri.
- Global search calls plugin.search (notes:read) or plugin.extract_pages (search:attachments, declare extensions and return version and pages) after the user enables a search_sources entry. Local only, no network or writes.
- Cross-note queries: declare notes:read and call host.notes.list and host.notes.read, display in panels. Static renderers only draw one fence. Open dialogs from menu commands for multiple steps. Schedule with events:system and host.scheduler.register. Calendar jobs use calendar, timezone, missed and paused. Jobs stop on exit. Use host.system.notify in background and wait for a user action for interactive UI. Test development plugins with simulate_plugin_event({id,event:"note.saved"}) in a fresh sandbox with only sample reads.
- Use commands with editor_menu placement toolbar or block. Echo id and version in block_result with kind or hints. Set suggest:true on slash_menu to answer plugin.slash_suggest. These require editor:read and edits need editor:write.
- Forms update via plugin.render and save via plugin.action. host.ui.toast requires message and accepts an optional tone. Block provides enable and uninstall controls. menubar_items icons need stroke_paths. themes require entry and PascalCase color keys.
- Write strict JSON. Top-level plugin IDs match ^[a-z0-9][a-z0-9-]{1,47}$ and command IDs match ^[a-z][a-z0-9_-]{0,31}$, e.g. show_status.

## 5. Check APIs and runnable recipes
- With MCP check list_installed_plugins, get_plugin_status and get_plugin_guide("catalog") for existing entries. run_plugin_command requests visible commands and awaits approval.
- Use get_plugin_guide("patterns") to choose an approach, patterns/network for HTTP and patterns/local-ai for local services. If a surface has limits, check the plugin entry, native blocks and other surfaces. Mount names such as panels and block_types return recipes with the files required for that plugin.
- Full scenarios (get_plugin_guide): settings/forms/storage -> templates/01-single-file-tool; note edit/selection/AI -> templates/02-note-editor-ai; file-tree menu/native or OS open -> templates/03-file-tree-and-open; open any file format in Block (docx/xlsx/epub/PDF/media) -> templates/04-large-file-viewer; syntax/themes -> templates/05-language-and-theme; all mount-point recipes -> templates/06-contributes-recipes.
- Look up MCP topics by API name or batch them, e.g. get_plugin_guide("host.notes.read, host.ui.toast, kv"). Use types for full types. Check permissions, parameters and return values against the current contract. Extra fields may be ignored or rejected.
- Without MCP, find topics and method names inside these documents. Offline, use the signatures and examples above and flag APIs needing verification. Users need no dev tools.
${docs(LOCALES.find((l) => l.lang === "en").siteBase)}

## 6. Installation result
Follow reply_instruction. Inspect installed, enabled, approval_status and errors. If pending, ask the user to review the permission request in Block and recheck the status afterward. Updates preserve the enabled state. settings_opened records a request to open the UI. If has_settings_page is false, this opens host controls under Settings → Installed. Explain how to use the actual contribution. For block_types type / on a blank line. If installation has not been verified, give instructions only.

Idea: `;

  return {
    mcpHeaderZh,
    mcpHeaderEn,
    promptTemplateZh,
    promptTemplateEn,
  };
}

function goStringLiteral(str) {
  if (!str.includes("`") && !str.includes("\r")) {
    return "`" + str + "`";
  }
  return JSON.stringify(str);
}

function tsTemplateLiteral(str) {
  const escaped = str
    .replace(/\\/g, "\\\\")
    .replace(/`/g, "\\`")
    .replace(/\$\{/g, "\\${");
  return "`" + escaped + "`";
}

function renderGoPromptFile(prompts) {
  return `// Code generated by scripts/sync_plugin_docs.mjs; DO NOT EDIT.
// Source of truth: Go AST facts (scripts/extract_plugin_facts) + scripts/sync_plugin_docs.mjs.

package plugins

const (
	aiPromptPlaceholderMCPInfoPath = "{{MCP_INFO_PATH}}"
	aiPromptPlaceholderDevRoot     = "{{DEV_ROOT}}"
)

const aiPluginPromptMCPHeaderTemplateZh = ${goStringLiteral(prompts.mcpHeaderZh)}

const aiPluginPromptMCPHeaderTemplateEn = ${goStringLiteral(prompts.mcpHeaderEn)}

const aiPluginPromptTemplateZh = ${goStringLiteral(prompts.promptTemplateZh)}

const aiPluginPromptTemplateEn = ${goStringLiteral(prompts.promptTemplateEn)}
`;
}

function renderDocsPromptTsFile(prompts) {
  const mcpInfoPathZh = "~/Library/Application Support/Block/mcp-server.json 或 Windows %APPDATA%\\Block\\mcp-server.json";
  const devPluginPathZh = "~/Library/Application Support/Block/apps-dev/<id>/ 或 Windows %APPDATA%\\Block\\apps-dev\\<id>\\";
  const mcpInfoPathEn = "~/Library/Application Support/Block/mcp-server.json or Windows %APPDATA%\\Block\\mcp-server.json";
  const devPluginPathEn = "~/Library/Application Support/Block/apps-dev/<id>/ or Windows %APPDATA%\\Block\\apps-dev\\<id>\\";

  const fill = (tpl, mcpPath, devPluginPath) =>
    tpl
      .replaceAll("{{MCP_INFO_PATH}}", mcpPath)
      .replaceAll("{{DEV_ROOT}}/<id>/", devPluginPath)
      .replaceAll("{{DEV_ROOT}}", devPluginPath);

  const headerZh = fill(prompts.mcpHeaderZh, mcpInfoPathZh, devPluginPathZh);
  const headerEn = fill(prompts.mcpHeaderEn, mcpInfoPathEn, devPluginPathEn);
  const promptZh = fill(prompts.promptTemplateZh, mcpInfoPathZh, devPluginPathZh) + "【写下你想做的插件功能】";
  const promptEn = fill(prompts.promptTemplateEn, mcpInfoPathEn, devPluginPathEn) + "[Describe what you want this plugin to do]";

  return `/**
 * Code generated by scripts/sync_plugin_docs.mjs; DO NOT EDIT.
 * 100% single-source aligned with internal/plugins/ai_prompt_gen.go.
 */

export const AI_PLUGIN_PROMPT_MCP_HEADER_ZH = ${tsTemplateLiteral(headerZh)};

export const AI_PLUGIN_PROMPT_MCP_HEADER_EN = ${tsTemplateLiteral(headerEn)};

export const AI_PLUGIN_PROMPT_ZH = ${tsTemplateLiteral(promptZh)};

export const AI_PLUGIN_PROMPT_EN = ${tsTemplateLiteral(promptEn)};
`;
}

async function listFilesRecursive(dirAbs, baseAbs = dirAbs) {
  let entries;
  try {
    entries = await readdir(dirAbs, { withFileTypes: true });
  } catch (err) {
    if (err.code === "ENOENT") return [];
    throw err;
  }
  const out = [];
  for (const ent of entries) {
    if (ent.name === ".DS_Store") continue;
    const full = resolve(dirAbs, ent.name);
    if (ent.isDirectory()) {
      out.push(...(await listFilesRecursive(full, baseAbs)));
    } else if (ent.isFile()) {
      out.push(relative(baseAbs, full).split("\\").join("/"));
    }
  }
  out.sort();
  return out;
}

const EMBED_BUNDLE_REL = "internal/plugins/docs_embed.json.br";
const LEGACY_EMBED_DIR_REL = "internal/plugins/docs_embed";

async function syncOrCheckEmbedBundle(locales, checkOnly, errors) {
  const entries = [];
  for (const locale of locales) {
    const srcRoot = resolve(ROOT, locale.dir);
    const srcFiles = await listFilesRecursive(srcRoot);
    for (const rel of srcFiles) {
      const text = await readFile(resolve(srcRoot, rel), "utf8");
      entries.push([posix.join(locale.lang, rel), text]);
    }
  }
  entries.sort((a, b) => (a[0] < b[0] ? -1 : a[0] > b[0] ? 1 : 0));
  const payload = Object.fromEntries(entries);
  const canonicalJSON = JSON.stringify(payload);
  const bundleAbs = resolve(ROOT, EMBED_BUNDLE_REL);
  const legacyDirAbs = resolve(ROOT, LEGACY_EMBED_DIR_REL);

  if (checkOnly) {
    try {
      await stat(legacyDirAbs);
      errors.push(`docs-embed: legacy uncompressed directory ${LEGACY_EMBED_DIR_REL}/ still exists; run \`bun run docs:sync\``);
    } catch (err) {
      if (err.code !== "ENOENT") throw err;
    }
    let existing = null;
    try {
      existing = await readFile(bundleAbs);
    } catch (err) {
      if (err.code !== "ENOENT") throw err;
    }
    if (!existing) {
      errors.push(`docs-embed: missing ${EMBED_BUNDLE_REL}; run \`bun run docs:sync\``);
      return;
    }
    try {
      const decoded = brotliDecompressSync(existing).toString("utf8");
      if (decoded !== canonicalJSON) {
        errors.push(`docs-embed: ${EMBED_BUNDLE_REL} is out of sync with docs/{,zh/}plugins/**; run \`bun run docs:sync\``);
      }
    } catch {
      errors.push(`docs-embed: ${EMBED_BUNDLE_REL} is corrupt; run \`bun run docs:sync\``);
    }
    return;
  }

  const compressed = brotliCompressSync(Buffer.from(canonicalJSON, "utf8"), {
    params: { [zlibConstants.BROTLI_PARAM_QUALITY]: 11 },
  });
  await mkdir(dirname(bundleAbs), { recursive: true });
  await writeFile(bundleAbs, compressed);
  await rm(legacyDirAbs, { recursive: true, force: true });
  console.log(`Synced ${EMBED_BUNDLE_REL} (${entries.length} files, ${(compressed.length / 1024).toFixed(1)} KiB Brotli)`);
}

async function scanDocsForForbiddenIdentifiers(errors) {
  const docsRoot = resolve(ROOT, "docs");
  const skipDirs = new Set(["node_modules", "dist", "cache", ".git"]);

  async function walk(dirAbs) {
    const entries = await readdir(dirAbs, { withFileTypes: true });
    for (const ent of entries) {
      if (skipDirs.has(ent.name)) continue;
      const full = resolve(dirAbs, ent.name);
      if (ent.isDirectory()) {
        await walk(full);
      } else if (ent.isFile() && /\.(md|ts|vue|js|mjs)$/i.test(ent.name)) {
        const text = await readFile(full, "utf8");
        const rel = relative(ROOT, full).split("\\").join("/");
        for (const rule of FORBIDDEN_DOC_IDENTIFIERS) {
          if (rule.re.test(text)) {
            errors.push(`forbidden-identifier-gate: ${rel} contains falsified identifier "${rule.label}"`);
          }
        }
      }
    }
  }

  await walk(docsRoot);
}

const RECIPE_START_RE = /^<!--\s*recipe:start\s+([a-z0-9_]+)\s*-->$/;
const RECIPE_END_RE = /^<!--\s*recipe:end\s+([a-z0-9_]+)\s*-->$/;
const RECIPE_FILE_RE = /^File:\s*`([^`]+)`\s*$/;
const FENCE_OPEN_RE = /^(`{3,}|~{3,})(.*)$/;
const JS_HOST_QUOTED_RE = /['"`](host\.[a-z0-9_]+(?:\.[a-z0-9_]+)?)['"`]/g;
const JS_HOST_THREE_SEG_RE = /(?<![a-z0-9_.])host\.[a-z0-9_]+\.[a-z0-9_]+(?![a-z0-9_])/g;

function isSafeRecipeRelPath(rawPath) {
  if (!rawPath || rawPath !== rawPath.trim()) return false;
  if (rawPath.includes("\\") || rawPath.startsWith("/")) return false;
  const parts = rawPath.split("/");
  return parts.every((seg) => seg !== "" && seg !== "." && seg !== "..");
}

function parseRecipesDoc(markdown, lang, errors) {
  const lines = markdown.split(/\r?\n/);
  const recipes = new Map();

  let current = null;
  let inFence = false;
  let fenceChar = "";
  let fenceLen = 0;
  let fenceLang = "";
  let fenceLines = [];
  let pendingFile = null;

  const isFenceClose = (trimmed) => {
    if (trimmed.length < fenceLen) return false;
    for (let i = 0; i < trimmed.length; i++) {
      if (trimmed[i] !== fenceChar) return false;
    }
    return true;
  };

  for (let i = 0; i < lines.length; i++) {
    const rawLine = lines[i];
    const trimmed = rawLine.trim();

    if (inFence) {
      if (isFenceClose(trimmed)) {
        const content = fenceLines.join("\n");
        if (current) {
          current.codeBlocks.push({ lang: fenceLang, content });
          if (pendingFile !== null) {
            if (!isSafeRecipeRelPath(pendingFile)) {
              errors.push(
                `[recipe-gate][${lang}][${current.key}][file-path] unsafe relative file path "${pendingFile}" (line ${i + 1})`,
              );
            } else if (current.files.has(pendingFile)) {
              errors.push(
                `[recipe-gate][${lang}][${current.key}][file-duplicate] duplicate file block "${pendingFile}" (line ${i + 1})`,
              );
            } else {
              current.files.set(pendingFile, { lang: fenceLang, content });
              current.fileOrder.push(pendingFile);
            }
            pendingFile = null;
          }
        }
        inFence = false;
        fenceChar = "";
        fenceLen = 0;
        fenceLang = "";
        fenceLines = [];
      } else {
        fenceLines.push(rawLine);
      }
      continue;
    }

    const startMatch = trimmed.match(RECIPE_START_RE);
    if (startMatch) {
      const key = startMatch[1];
      if (current) {
        errors.push(
          `[recipe-gate][${lang}][${current.key}][markers] unclosed recipe:start before nested recipe:start "${key}" (line ${i + 1})`,
        );
      }
      if (recipes.has(key)) {
        errors.push(
          `[recipe-gate][${lang}][${key}][markers] duplicate recipe section "${key}" (line ${i + 1})`,
        );
      }
      current = {
        key,
        codeBlocks: [],
        files: new Map(),
        fileOrder: [],
      };
      pendingFile = null;
      continue;
    }

    const endMatch = trimmed.match(RECIPE_END_RE);
    if (endMatch) {
      const key = endMatch[1];
      if (!current) {
        errors.push(
          `[recipe-gate][${lang}][${key}][markers] orphan recipe:end "${key}" with no matching recipe:start (line ${i + 1})`,
        );
        continue;
      }
      if (pendingFile !== null) {
        errors.push(
          `[recipe-gate][${lang}][${current.key}][file-block] File: \`${pendingFile}\` has no fenced code block before recipe:end (line ${i + 1})`,
        );
        pendingFile = null;
      }
      if (current.key !== key) {
        errors.push(
          `[recipe-gate][${lang}][${current.key}][markers] mismatched recipe:end "${key}" (expected "${current.key}", line ${i + 1})`,
        );
      }
      if (!recipes.has(current.key)) {
        recipes.set(current.key, current);
      }
      current = null;
      continue;
    }

    const fenceMatch = trimmed.match(FENCE_OPEN_RE);
    if (fenceMatch) {
      inFence = true;
      fenceChar = fenceMatch[1][0];
      fenceLen = fenceMatch[1].length;
      fenceLang = fenceMatch[2].trim();
      fenceLines = [];
      continue;
    }

    if (!current) continue;

    const fileMatch = trimmed.match(RECIPE_FILE_RE);
    if (fileMatch) {
      if (pendingFile !== null) {
        errors.push(
          `[recipe-gate][${lang}][${current.key}][file-block] File: \`${pendingFile}\` must be followed by a fenced code block before File: \`${fileMatch[1]}\` (line ${i + 1})`,
        );
      }
      pendingFile = fileMatch[1];
      continue;
    }

    if (pendingFile !== null && trimmed !== "") {
      errors.push(
        `[recipe-gate][${lang}][${current.key}][file-block] File: \`${pendingFile}\` must be immediately followed by a fenced code block (found text on line ${i + 1})`,
      );
      pendingFile = null;
    }
  }

  if (inFence) {
    const scope = current ? current.key : "<top-level>";
    errors.push(`[recipe-gate][${lang}][${scope}][fence] unclosed fenced code block at EOF`);
  }
  if (current) {
    errors.push(
      `[recipe-gate][${lang}][${current.key}][markers] missing recipe:end "${current.key}" at EOF`,
    );
  }

  return recipes;
}

function extractJsHostMethods(code) {
  const found = new Set();
  for (const re of [JS_HOST_QUOTED_RE, JS_HOST_THREE_SEG_RE]) {
    re.lastIndex = 0;
    let m;
    while ((m = re.exec(code)) !== null) {
      found.add(m[1] ?? m[0]);
    }
  }
  return [...found].sort();
}

function runGoRecipeValidator(targets) {
  return new Promise((resolvePromise, rejectPromise) => {
    const child = spawn("go", ["run", "./scripts/check_plugin_recipes"], {
      cwd: ROOT,
      env: { ...process.env, CGO_ENABLED: "0" },
      stdio: ["pipe", "pipe", "pipe"],
    });
    let stdout = "";
    let stderr = "";
    child.stdout.setEncoding("utf8");
    child.stderr.setEncoding("utf8");
    child.stdout.on("data", (chunk) => {
      stdout += chunk;
    });
    child.stderr.on("data", (chunk) => {
      stderr += chunk;
    });
    child.on("error", (err) => rejectPromise(err));
    child.on("close", (code) => {
      if (code !== 0) {
        rejectPromise(
          new Error(`check_plugin_recipes exited with code ${code}: ${stderr.trim() || stdout.trim()}`),
        );
        return;
      }
      try {
        resolvePromise(JSON.parse(stdout));
      } catch (err) {
        rejectPromise(new Error(`check_plugin_recipes invalid JSON output: ${err.message}\n${stdout}`));
      }
    });
    child.stdin.end(JSON.stringify(targets));
  });
}

async function validateContributesRecipes(facts, dispatchedSet, errors) {
  const expectedKeys = [...facts.contributes_keys].sort();
  const expectedSet = new Set(expectedKeys);
  const parsedByLang = new Map();

  for (const locale of LOCALES) {
    const rel = `${locale.dir}/${RECIPES_REL_PATH}`;
    let raw;
    try {
      raw = await readFile(resolve(ROOT, rel), "utf8");
    } catch (err) {
      if (err.code === "ENOENT") {
        errors.push(`[recipe-gate][${locale.lang}][*][file-missing] missing ${rel}`);
        continue;
      }
      throw err;
    }

    const recipes = parseRecipesDoc(raw, locale.lang, errors);
    parsedByLang.set(locale.lang, recipes);

    const missingKeys = expectedKeys.filter((k) => !recipes.has(k));
    if (missingKeys.length > 0) {
      errors.push(
        `[recipe-gate][${locale.lang}][*][key-coverage] missing recipe(s) for contributes key(s): ${missingKeys.join(", ")}`,
      );
    }
    const extraKeys = [...recipes.keys()].filter((k) => !expectedSet.has(k)).sort();
    if (extraKeys.length > 0) {
      errors.push(
        `[recipe-gate][${locale.lang}][*][key-coverage] unexpected recipe key(s) not in facts.contributes_keys: ${extraKeys.join(", ")}`,
      );
    }
  }

  // Cross-locale byte-for-byte code block & file list parity
  const enRecipes = parsedByLang.get("en");
  const zhRecipes = parsedByLang.get("zh");
  if (enRecipes && zhRecipes) {
    for (const key of expectedKeys) {
      const enR = enRecipes.get(key);
      const zhR = zhRecipes.get(key);
      if (!enR || !zhR) continue;

      if (enR.fileOrder.join("|") !== zhR.fileOrder.join("|")) {
        errors.push(
          `[recipe-gate][en vs zh][${key}][code-parity] File list mismatch (en=[${enR.fileOrder.join(", ")}], zh=[${zhR.fileOrder.join(", ")}])`,
        );
      }

      if (enR.codeBlocks.length !== zhR.codeBlocks.length) {
        errors.push(
          `[recipe-gate][en vs zh][${key}][code-parity] fenced code block count mismatch (en=${enR.codeBlocks.length}, zh=${zhR.codeBlocks.length})`,
        );
      } else {
        for (let idx = 0; idx < enR.codeBlocks.length; idx++) {
          const enBuf = Buffer.from(enR.codeBlocks[idx].content, "utf8");
          const zhBuf = Buffer.from(zhR.codeBlocks[idx].content, "utf8");
          if (!enBuf.equals(zhBuf)) {
            const label = enR.fileOrder[idx] ? ` (${enR.fileOrder[idx]})` : "";
            errors.push(
              `[recipe-gate][en vs zh][${key}][code-parity] fenced code block #${idx + 1}${label} differs between en and zh`,
            );
          }
        }
      }
    }
  }

  // Per-recipe static JS syntax, host.* method allowlist, and Go real validator
  const jsTranspiler = typeof Bun !== "undefined" ? new Bun.Transpiler({ loader: "js" }) : null;
  const tmpRoot = await mkdtemp(resolve(tmpdir(), "block-recipe-gate-"));
  try {
    const goTargets = [];
    for (const [lang, recipes] of parsedByLang.entries()) {
      for (const [key, recipe] of recipes.entries()) {
        if (!recipe.files.has("manifest.json")) {
          errors.push(
            `[recipe-gate][${lang}][${key}][file-block] missing required File: \`manifest.json\` block`,
          );
          continue;
        }

        const recipeDir = resolve(tmpRoot, lang, key);
        await mkdir(recipeDir, { recursive: true });

        for (const [relPath, fileObj] of recipe.files.entries()) {
          const outPath = resolve(recipeDir, relPath);
          await mkdir(dirname(outPath), { recursive: true });
          await writeFile(outPath, fileObj.content, "utf8");

          if (/\.(m?js)$/i.test(relPath)) {
            if (jsTranspiler) {
              try {
                jsTranspiler.transformSync(fileObj.content);
              } catch (err) {
                errors.push(
                  `[recipe-gate][${lang}][${key}][js-syntax] ${relPath}: ${err.message}`,
                );
              }
            }
            for (const method of extractJsHostMethods(fileObj.content)) {
              if (!dispatchedSet.has(method)) {
                errors.push(
                  `[recipe-gate][${lang}][${key}][host-method] ${relPath} references unknown host method "${method}" (not in facts.host_methods)`,
                );
              }
            }
          }
        }

        goTargets.push({ locale: lang, key, dir: recipeDir });
      }
    }

    if (goTargets.length > 0) {
      const result = await runGoRecipeValidator(goTargets);
      for (const err of result.errors ?? []) {
        errors.push(`[recipe-gate][${err.locale}][${err.key}][${err.rule}] ${err.message}`);
      }
    }
    const manifest = enRecipes?.get("block_types")?.files.get("manifest.json");
    return manifest ? JSON.stringify(JSON.parse(manifest.content)) : "";
  } finally {
    await rm(tmpRoot, { recursive: true, force: true });
  }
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
    await mkdir(dirname(fullPath), { recursive: true });
    await writeFile(fullPath, expected, "utf8");
    console.log(`Synced ${relPath} (${Buffer.byteLength(expected, "utf8")} bytes)`);
  }
}

async function main() {
  const checkOnly = process.argv.includes("--check");
  const errors = [];

  // 1. Extract live facts from Go AST
  const facts = await extractPluginFacts();
  const dispatched = new Set(facts.host_methods);

  // Generated API reference (single source: internal/plugins/apiref*.go): §1 index
  // table, per-method dictionary, UI field dictionary and block-plugin.d.ts.
  // Also fails when the spec data drifts from the Go types / dispatcher.
  try {
    const { stdout } = await execFileAsync(
      "go",
      ["run", "./scripts/gen_api_reference", ...(checkOnly ? ["--check"] : [])],
      { cwd: ROOT, env: { ...process.env, CGO_ENABLED: "0" }, maxBuffer: 16 * 1024 * 1024 },
    );
    if (!checkOnly) process.stdout.write(stdout);
  } catch (err) {
    errors.push(`${(err.stderr || err.message || "").trim()}`);
  }

  // 2. Validate modular layout & L0 size budget + sync/check per locale + mirror docs_embed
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

    const apiRefRel = `${locale.dir}/reference/host-api-reference.md`;
    const updatedApiRef = await readFile(resolve(ROOT, apiRefRel), "utf8");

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
    const catalogPath = `${locale.dir}/catalog.md`;
    const marker = '<!-- generated:capabilities -->';
    const source = (await readFile(resolve(ROOT,catalogPath),'utf8')).split(marker)[0].trimEnd();
    const index = await pluginIndex(ROOT, locale, facts);
    await syncOrCheckFile(catalogPath, `${source}\n\n${marker}\n${index}`, checkOnly, errors);
    const aiGuide = l0Raw.replace(/\]\(((?:templates\/|reference\/)?[\w./-]+\.md(?:#[^)\s]+)?)\)/g, `](${locale.siteBase}/$1)`);
    const llms = agentIndex(locale, MODULE_FILES);
    await syncOrCheckFile(locale.aiGuideOutput, aiGuide, checkOnly, errors);
    await syncOrCheckFile(locale.llmsOutput, llms, checkOnly, errors);
  }
  // Bundle docs/{,zh/}plugins -> internal/plugins/docs_embed.json.br
  await syncOrCheckEmbedBundle(LOCALES, checkOnly, errors);

  // 3. Reuse the checked bilingual recipe in both versions of the offline prompt.
  const blockExample = await validateContributesRecipes(facts, dispatched, errors);
  const prompts = buildUnifiedPromptTemplates(facts, blockExample);
  const goPromptContent = renderGoPromptFile(prompts);
  const tsPromptContent = renderDocsPromptTsFile(prompts);
  await syncOrCheckFile("internal/plugins/ai_prompt_gen.go", goPromptContent, checkOnly, errors);
  await syncOrCheckFile("docs/.vitepress/theme/aiPrompt.ts", tsPromptContent, checkOnly, errors);

  // 4. Anti-hallucination gate: forbid known falsified identifiers across docs/
  await scanDocsForForbiddenIdentifiers(errors);

  if (errors.length > 0) {
    for (const msg of errors) console.error(msg);
    process.exit(1);
  }
  if (checkOnly) {
    console.log(
      `docs:check passed (${facts.host_methods.length} host.*, ${facts.permissions.all.length} perms, ${facts.ui_item_kinds.length} UIItems, ${facts.contributes_keys.length} contributes, recipes verified, docs_embed & prompts in sync).`,
    );
  }
}

await main();
