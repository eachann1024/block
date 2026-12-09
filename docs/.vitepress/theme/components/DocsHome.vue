<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useData, withBase } from "vitepress";
import AiWorkflowStage from "./AiWorkflowStage.vue";
import { AI_PLUGIN_PROMPT_EN, AI_PLUGIN_PROMPT_ZH } from "../aiPrompt";

const { localeIndex, isDark } = useData();
const isEn = computed(() => localeIndex.value !== "zh");

const copyState = ref<"idle" | "copied" | "failed">("idle");
const cardCopyState = ref<"idle" | "copied" | "failed">("idle");
const cmdCopyState = ref<"idle" | "copied" | "failed">("idle");
const stageOpen = ref(false);
const hubRef = ref<HTMLElement | null>(null);
const cardTipId = "bp-card-ai-tip";
const canvasRef = ref<HTMLCanvasElement | null>(null);
const heroRef = ref<HTMLElement | null>(null);

const content = computed(() => {
  if (isEn.value) {
    return {
      heroLine1: "Build native extensions",
      heroLine2: "for Block.",
      heroLeadStrong: "Off-heap 3 GiB QuickJS sandbox, zero-copy file viewers,",
      heroLeadMuted:
        " and 16 native Ocean Paper controls — paste AI code to install locally with zero Git, or publish to the Store with no PR.",
      ctaMerged: "Copy for AI & Start Building",
      ctaMergedCopied: "AI Prompt Copied · Paste to Any AI",
      ctaMergedFailed: "Copy Failed",
      ctaDemoToggle: "Watch Flow",
      ctaDemoClose: "Hide Flow",
      aiCardHint: "Click once to copy the compact ~4 KB prompt, describe your idea to any AI, then let MCP auto-install or paste into Block.",
      aiCopySuccess: "Offline AI prompt copied — paste to any AI with your idea",
      aiCopyFailed: "Clipboard unavailable — open the AI router spec below:",
      aiCardBadgeIdle: "Click to copy prompt",
      aiCardBadgeCopied: "✓ Copied",
      aiCardBadgeFailed: "Copy failed",
      aiCardRaw: "Open router",
      aiCardAria:
        "Copy offline AI plugin prompt. Matches Block App Store Create Plugin button verbatim.",
      aiPrompt: AI_PLUGIN_PROMPT_EN,
      aiSpecUrl: "https://docs.block.cooool.top/plugins/00-architecture-and-router.md",
      aiSpecRel: withBase("/plugin-dev-for-ai.md"),
      llmsRel: withBase("/llms.txt"),
      paths: [
        {
          id: "sandbox",
          title: "Interactive Sandbox Plugins",
          desc: "Write sync or async entry.js (or entry.wasm) inside Block's off-heap 3 GiB QuickJS runtime — paste to install with zero Git.",
          link: withBase("/plugins/templates/01-single-file-tool"),
          tag: "entry.js · entry.wasm",
          icon: "sandbox",
        },
        {
          id: "languages",
          title: "Zero-JS Viewers & Languages",
          desc: "Ship Range-streaming file_viewers (PDF/CSV/media), syntax grammars, or Ocean Paper themes with zero background process.",
          link: withBase("/plugins/templates/04-large-file-viewer"),
          tag: "file_viewers · grammars",
          icon: "language",
        },
        {
          id: "ai-spec",
          title: "AI Prompt & 1+6+3 Router",
          desc: "One compact self-contained prompt aligned with Block's in-app Create Plugin button, backed by 1+6+3 modular raw Markdown links.",
          link: "https://docs.block.cooool.top/plugin-dev-for-ai.md",
          external: true,
          tag: "compact prompt · 1+6+3",
          icon: "ai",
        },
      ],
      metricsTitle: "Built for freedom without risking stability.",
      metricsSub: "Off-heap linear memory, zero-copy Range streaming, and scoped permissions keep large files fast and isolated.",
      metrics: [
        { value: "3 GiB", label: "OFF-HEAP SANDBOX CEILING" },
        { value: "16", label: "NATIVE UI CONTROLS" },
        { value: "1+6+3", label: "MODULAR AI DOCS" },
        { value: "TOP 100", label: "AUTO-CRAWLED STORE" },
      ],
      chaptersStrong: "Block Docs",
      chaptersMuted: " organizes everything into 1 master map, 6 runnable templates & recipes, and 3 exhaustive references.",
      chaptersBtn: "Open AI Router",
      chapters: [
        {
          num: "L0",
          title: "Architecture & Router",
          desc: "End-to-end ASCII map, off-heap 3 GiB & zero-copy streaming model, traffic-light capability table, and 5 zero-error rules.",
          meta: "<= 6 KB · read first",
          link: withBase("/plugins/00-architecture-and-router"),
        },
        {
          num: "T1",
          title: "Single-File Tool",
          desc: "Zero-dependency paste-to-install main.js with /* @block-plugin */, sync/async serve, forms, storage, and toast.",
          meta: "templates/01 · paste-ready",
          link: withBase("/plugins/templates/01-single-file-tool"),
        },
        {
          num: "T2",
          title: "Note, Editor & AI",
          desc: "Safe note read/write with expected_revision, selection replacement, host.ai.complete, and note.saved hooks.",
          meta: "templates/02 · notes + AI",
          link: withBase("/plugins/templates/02-note-editor-ai"),
        },
        {
          num: "T3",
          title: "File Tree & Open",
          desc: "Recognize non-Markdown files (.pdf/.docx), context menus, host.workspace.open_file, and host.system.open_file.",
          meta: "templates/03 · open_file",
          link: withBase("/plugins/templates/03-file-tree-and-open"),
        },
        {
          num: "T4",
          title: "Custom File Viewer (Any Format)",
          desc: "Open docx/xlsx/epub/PDF/media in Block tabs with zero-main.js file_viewers (/__block_file__ Range stream), plus stages.",
          meta: "templates/04 · any format",
          link: withBase("/plugins/templates/04-large-file-viewer"),
        },
        {
          num: "T5",
          title: "Language & Theme Skin",
          desc: "Zero-JS RE2 stateful syntax highlighting grammars and Ocean Paper solid/glass JSON theme skins.",
          meta: "templates/05 · zero-JS",
          link: withBase("/plugins/templates/05-language-and-theme"),
        },
        {
          num: "T6",
          title: "21 Contributes Recipes",
          desc: "Minimal complete runnable plugins for every contributes mount point (panels, status bar, titlebar, dialogs, menubar, badges…).",
          meta: "templates/06 · 21 recipes",
          link: withBase("/plugins/templates/06-contributes-recipes"),
        },
        {
          num: "R1",
          title: "Full Host API Dictionary",
          desc: "Go AST auto-synced host.* method index with permissions, JSON schemas, path rules, error codes, and snippets.",
          meta: "reference/host-api · AST-synced",
          link: withBase("/plugins/reference/host-api-reference"),
        },
        {
          num: "R2",
          title: "Manifest & UI Schema",
          desc: "Complete manifest.json, Local Dev Lenient vs Public Store Strict table, 16 UIItem cards, 21 contributes, and blockView.",
          meta: "reference/schema · 16 UIItem",
          link: withBase("/plugins/reference/manifest-and-ui-schema"),
        },
        {
          num: "R3",
          title: "Install, Debug & Store",
          desc: "Zero-Git paste install, .zip/folder import, Copy Error for AI, plus public Store blockmd-plugin crawling & CLI.",
          meta: "reference/store · zero-Git",
          link: withBase("/plugins/reference/install-debug-and-store"),
        },
      ],
      cliTitle: "Optional: Strict check before public Store release",
      cliSub: "Not needed for local paste/folder development. Run this only before publishing to the public App Store.",
      cliCmd: "CGO_ENABLED=0 go -C /tmp/block run ./cmd/block-plugin-check /path/to/plugin",
      cliCopy: "Copy",
      cliCopied: "Copied",
      refsTitle: "Core References",
      refs: [
        { label: "L0 Master Map (Raw MD)", href: "https://docs.block.cooool.top/plugins/00-architecture-and-router.md", external: true },
        { label: "AI Router Spec (Raw MD)", href: "https://docs.block.cooool.top/plugin-dev-for-ai.md", external: true },
        { label: "Agent Index (llms.txt)", href: "https://docs.block.cooool.top/llms.txt", external: true },
        { label: "Design System (DESIGN.md)", href: "https://github.com/eachann1024/block/blob/main/DESIGN.md", external: true },
        { label: "Block Website", href: "https://block.cooool.top/en/", external: true },
        { label: "GitHub Repository", href: "https://github.com/eachann1024/block", external: true },
      ],
      footerLeft: "Block Docs · Apache-2.0",
      footerSwitchLabel: "简体中文",
      footerSwitchLink: withBase("/zh/"),
    };
  }
  return {
    heroLine1: "为 Block 构建",
    heroLine2: "高自由度原生插件。",
    heroLeadStrong: "堆外 3 GiB QuickJS 沙盒、零拷贝大文件查看器",
    heroLeadMuted: "与 16 种 Ocean Paper 原生控件——零 Git 粘贴 AI 代码即可本地生效，也能独立建仓免 PR 上架商店。",
    ctaMerged: "复制给 AI 开始开发",
    ctaMergedCopied: "已复制提示词 · 发给任意 AI 即可",
    ctaMergedFailed: "复制失败",
    ctaDemoToggle: "查看流程动效",
    ctaDemoClose: "收起动效",
    aiCardHint: "点一下复制约 4 KB 自包含提示词，写下需求发给任意 AI，支持 MCP 直装或粘贴回 Block 生效。",
    aiCopySuccess: "已复制 AI 提示词，粘贴给任意 AI 并补充需求即可",
    aiCopyFailed: "剪贴板不可用，请打开下方 AI 路由规范：",
    aiCardBadgeIdle: "点击复制提示词",
    aiCardBadgeCopied: "✓ 已复制",
    aiCardBadgeFailed: "复制失败",
    aiCardRaw: "查看路由",
    aiCardAria:
      "复制约 4 KB 自包含 AI 插件提示词，与 Block 应用商店内「创建插件」按钮同源一致。",
    aiPrompt: AI_PLUGIN_PROMPT_ZH,
    aiSpecUrl: "https://docs.block.cooool.top/zh/plugins/00-architecture-and-router.md",
    aiSpecRel: withBase("/zh/plugin-dev-for-ai.md"),
    llmsRel: withBase("/zh/llms.txt"),
    paths: [
      {
        id: "sandbox",
        title: "交互式沙盒插件",
        desc: "在堆外 3 GiB QuickJS / WASI 沙盒中写同步或 async entry.js，单文件粘贴即可本地安装并自动启用。",
        link: withBase("/zh/plugins/templates/01-single-file-tool"),
        tag: "entry.js · entry.wasm",
        icon: "sandbox",
      },
      {
        id: "languages",
        title: "零 JS 查看器与语言/主题",
        desc: "用纯声明式 file_viewers（Range 流式大文件/PDF）、RE2 语法包或 Ocean Paper 主题皮肤零进程扩展 Block。",
        link: withBase("/zh/plugins/templates/04-large-file-viewer"),
        tag: "file_viewers · grammars",
        icon: "language",
      },
      {
        id: "ai-spec",
        title: "AI 提示词与 1+6+3 路由",
        desc: "精简自包含提示词（与应用商店「创建插件」同源一致），并配套 1+6+3 模块化原始 Markdown 直链。",
        link: "https://docs.block.cooool.top/zh/plugin-dev-for-ai.md",
        external: true,
        tag: "精简提示词 · 1+6+3",
        icon: "ai",
      },
    ],
    metricsTitle: "高自由度与宿主机稳定兼得。",
    metricsSub: "堆外弹性内存、同源零拷贝 Range 流与分层权限边界，让几十 MB 大文件照样秒开可控。",
    metrics: [
      { value: "3 GiB", label: "堆外沙盒按需上限" },
      { value: "16", label: "原生声明式控件" },
      { value: "1+6+3", label: "模块化 AI 文档体系" },
      { value: "TOP 100", label: "免 PR 自动采集商店" },
    ],
    chaptersStrong: "Block 插件文档",
    chaptersMuted: "，采用 1 份总控地图 + 6 份可运行模板与菜谱 + 3 份权威参考的模块化体系。",
    chaptersBtn: "查看 AI 路由规范",
    chapters: [
      {
        num: "L0",
        title: "架构总览与按需路由",
        desc: "全景 ASCII 架构图、堆外 3 GiB 与零拷贝大文件设计、红绿灯能力速查表与轻量模型 5 条零报错铁律。",
        meta: "≤ 6 KB · 首读总控地图",
        link: withBase("/zh/plugins/00-architecture-and-router"),
      },
      {
        num: "T1",
        title: "零依赖单文件工具",
        desc: "顶部 /* @block-plugin */ 单文件粘贴即装，含同步/async serve、表单、私有存储与通知横幅。",
        meta: "模板 01 · 单文件直出",
        link: withBase("/zh/plugins/templates/01-single-file-tool"),
      },
      {
        num: "T2",
        title: "笔记、选区与 AI 助手",
        desc: "笔记读写（expected_revision 与脏保护）、选区替换、host.ai.complete 与保存自动钩子。",
        meta: "模板 02 · 笔记与 AI",
        link: withBase("/zh/plugins/templates/02-note-editor-ai"),
      },
      {
        num: "T3",
        title: "文件树与原生/外部打开",
        desc: "识别 .pdf/.docx 等非 Markdown 文件、右键菜单、host.workspace.open_file 与 host.system.open_file。",
        meta: "模板 03 · 文件打开",
        link: withBase("/zh/plugins/templates/03-file-tree-and-open"),
      },
      {
        num: "T4",
        title: "自定义文件查看器（任意格式）",
        desc: "让 Block 打开 docx/xlsx/epub/PDF/媒体：零 main.js 纯声明式 file_viewers（Range 流），及 stages。",
        meta: "模板 04 · 任意格式",
        link: withBase("/zh/plugins/templates/04-large-file-viewer"),
      },
      {
        num: "T5",
        title: "零 JS 语言高亮与主题皮肤",
        desc: "零子进程 RE2 有状态行分词语法扩展，以及 Ocean Paper 实心/液态玻璃主题皮肤。",
        meta: "模板 05 · 零 JS 声明式",
        link: withBase("/zh/plugins/templates/05-language-and-theme"),
      },
      {
        num: "T6",
        title: "21 类挂载点菜谱",
        desc: "全部 21 类 contributes 挂载点逐一提供最小完整可运行插件（右侧面板、状态栏、顶栏、弹窗、菜单栏、角标…）。",
        meta: "模板 06 · 21 类菜谱",
        link: withBase("/zh/plugins/templates/06-contributes-recipes"),
      },
      {
        num: "R1",
        title: "全量 host.* API 字典",
        desc: "Go AST 自动提取校验的完整方法总表，逐条写清权限、请求/响应 JSON、相对/绝对路径与错误码。",
        meta: "参考 01 · AST 自动同步",
        link: withBase("/zh/plugins/reference/host-api-reference"),
      },
      {
        num: "R2",
        title: "清单、UI 与扩展点 Schema",
        desc: "完整 manifest.json、本地宽松 vs 商店严格对照表、16 种 UIItem 卡片、21 类扩展点与 window.blockView。",
        meta: "参考 02 · 16 控件与双轨",
        link: withBase("/zh/plugins/reference/manifest-and-ui-schema"),
      },
      {
        num: "R3",
        title: "安装、调试与公开商店",
        desc: "零 Git 粘贴安装、.zip/目录导入、一键复制报错给 AI，以及公开商店 blockmd-plugin 采集与严检。",
        meta: "参考 03 · 零 Git 与上架",
        link: withBase("/zh/plugins/reference/install-debug-and-store"),
      },
    ],
    cliTitle: "可选：上架公开商店前的严格检查",
    cliSub: "本地粘贴或目录开发无需安装 Go/Git；仅准备公开发布到应用商店前运行此协议检查。",
    cliCmd: "CGO_ENABLED=0 go -C /tmp/block run ./cmd/block-plugin-check /path/to/plugin",
    cliCopy: "复制",
    cliCopied: "已复制",
    refsTitle: "核心规范与直链",
    refs: [
      { label: "L0 总控地图原文（Raw MD）", href: "https://docs.block.cooool.top/zh/plugins/00-architecture-and-router.md", external: true },
      { label: "AI 精简路由规范（Raw MD）", href: "https://docs.block.cooool.top/zh/plugin-dev-for-ai.md", external: true },
      { label: "Agent 索引（zh/llms.txt）", href: "https://docs.block.cooool.top/zh/llms.txt", external: true },
      { label: "设计语言规范（DESIGN.md）", href: "https://github.com/eachann1024/block/blob/main/DESIGN.md", external: true },
      { label: "Block 官网", href: "https://block.cooool.top/", external: true },
      { label: "GitHub 仓库", href: "https://github.com/eachann1024/block", external: true },
    ],
    footerLeft: "Block 文档中心 · Apache-2.0",
    footerSwitchLabel: "English",
    footerSwitchLink: withBase("/"),
  };
});

type CopyTargetKey = "hero" | "card" | "cmd";

const copyTargets: Record<CopyTargetKey, typeof copyState> = {
  hero: copyState,
  card: cardCopyState,
  cmd: cmdCopyState,
};
const copyTimers = new Map<CopyTargetKey, number>();
let isUnmounted = false;

function scheduleCopyReset(key: CopyTargetKey, delayMs: number) {
  if (typeof window === "undefined" || isUnmounted) return;
  const prev = copyTimers.get(key);
  if (prev !== undefined) {
    window.clearTimeout(prev);
  }
  const target = copyTargets[key];
  const timerId = window.setTimeout(() => {
    if (!isUnmounted) {
      target.value = "idle";
    }
    copyTimers.delete(key);
  }, delayMs);
  copyTimers.set(key, timerId);
}

async function copyText(text: string, key: CopyTargetKey) {
  const target = copyTargets[key];
  if (
    typeof navigator === "undefined" ||
    !navigator.clipboard ||
    typeof window === "undefined" ||
    !window.isSecureContext
  ) {
    target.value = "failed";
    scheduleCopyReset(key, 6000);
    return;
  }
  try {
    await navigator.clipboard.writeText(text);
    if (isUnmounted) return;
    target.value = "copied";
    scheduleCopyReset(key, 2400);
  } catch {
    if (isUnmounted) return;
    target.value = "failed";
    scheduleCopyReset(key, 6000);
  }
}

let openStageTimer: number | null = null;
let closeStageTimer: number | null = null;

function clearStageTimers() {
  if (typeof window === "undefined") return;
  if (openStageTimer !== null) {
    window.clearTimeout(openStageTimer);
    openStageTimer = null;
  }
  if (closeStageTimer !== null) {
    window.clearTimeout(closeStageTimer);
    closeStageTimer = null;
  }
}

function openStage(immediate = false) {
  if (typeof window === "undefined" || isUnmounted) return;
  clearStageTimers();
  if (immediate || stageOpen.value) {
    stageOpen.value = true;
    return;
  }
  openStageTimer = window.setTimeout(() => {
    openStageTimer = null;
    if (!isUnmounted) stageOpen.value = true;
  }, 85);
}

function closeStage(immediate = false) {
  if (typeof window === "undefined" || isUnmounted) return;
  clearStageTimers();
  if (immediate) {
    stageOpen.value = false;
    return;
  }
  closeStageTimer = window.setTimeout(() => {
    closeStageTimer = null;
    if (!isUnmounted) stageOpen.value = false;
  }, 160);
}

function toggleStage() {
  clearStageTimers();
  stageOpen.value = !stageOpen.value;
}

function handleHubFocusOut(event: FocusEvent) {
  const hub = hubRef.value;
  const next = event.relatedTarget as Node | null;
  if (!hub || !next || !hub.contains(next)) {
    closeStage(true);
  }
}

function selectCodeElement(event: Event) {
  if (typeof window === "undefined" || typeof document === "undefined") return;
  const el = event.currentTarget as HTMLElement | null;
  if (!el) return;
  const sel = window.getSelection?.();
  if (!sel) return;
  const range = document.createRange();
  range.selectNodeContents(el);
  sel.removeAllRanges();
  sel.addRange(range);
}

// Subtle Base.org-inspired living pixel-block field in Ocean Paper tones (SSR-safe)
let rafId = 0;
let resizeObserver: ResizeObserver | null = null;
let mediaQuery: MediaQueryList | null = null;
let handleMotionChange: (() => void) | null = null;

function setupPixelField() {
  const canvas = canvasRef.value;
  const host = heroRef.value;
  if (!canvas || !host || typeof window === "undefined") return;
  const ctx = canvas.getContext("2d");
  if (!ctx) return;

  const cell = 10;
  const gap = 3;
  const step = cell + gap;
  let width = 0;
  let height = 0;
  let cols = 0;
  let rows = 0;
  let reducedMotion = window.matchMedia?.("(prefers-reduced-motion: reduce)")?.matches ?? false;

  const resize = () => {
    const rect = host.getBoundingClientRect();
    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    width = Math.max(1, Math.floor(rect.width));
    height = Math.max(1, Math.floor(rect.height));
    canvas.width = Math.floor(width * dpr);
    canvas.height = Math.floor(height * dpr);
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    cols = Math.ceil(width / step) + 1;
    rows = Math.ceil(height / step) + 1;
  };

  const drawFrame = (timeMs: number) => {
    ctx.clearRect(0, 0, width, height);
    const dark = isDark.value;
    const t = timeMs * 0.00045;
    const cx = width * 0.5;
    const cy = height * 0.48;
    const clearRx = Math.min(width * 0.34, 340);
    const clearRy = Math.min(height * 0.36, 175);

    const palette = dark
      ? ["#31456a", "#4e72b8", "#779de8", "#2d333d"]
      : ["#c9d8f3", "#9ab7e8", "#547dd0", "#dfe3ea"];

    for (let r = 0; r < rows; r++) {
      const y = r * step;
      for (let c = 0; c < cols; c++) {
        const x = c * step;
        // Keep central reading zone completely clean and airy
        const dx = (x - cx) / clearRx;
        const dy = (y - cy) / clearRy;
        const dist = dx * dx + dy * dy;
        if (dist < 1.08) continue;

        // Deterministic organic diagonal wave clusters (echoing Base.org's airy pixel ribbons)
        const wave1 = Math.sin(c * 0.21 + r * 0.17 - t * 1.6);
        const wave2 = Math.cos(c * 0.13 - r * 0.24 + t * 1.1);
        const hash = Math.sin(c * 12.9898 + r * 78.233) * 43758.5453;
        const frac = hash - Math.floor(hash);
        const density = wave1 * 0.55 + wave2 * 0.45;

        if (density < 0.64 || frac < 0.36) continue;

        const edgeFade = Math.min(1, (dist - 1.08) * 1.2);
        const alpha = Math.min(dark ? 0.42 : 0.5, (density - 0.6) * 1.15 * edgeFade);
        if (alpha <= 0.03) continue;

        const colorIdx = Math.floor(frac * palette.length) % palette.length;
        ctx.globalAlpha = alpha;
        ctx.fillStyle = palette[colorIdx];
        ctx.fillRect(x, y, cell - 2, cell - 2);
      }
    }
    ctx.globalAlpha = 1;
  };

  const stopLoop = () => {
    if (rafId) {
      window.cancelAnimationFrame(rafId);
      rafId = 0;
    }
  };

  const tick = (now: number) => {
    drawFrame(now);
    if (!reducedMotion) {
      rafId = window.requestAnimationFrame(tick);
    }
  };

  resize();
  drawFrame(1400);
  if (!reducedMotion) {
    rafId = window.requestAnimationFrame(tick);
  }

  if (typeof ResizeObserver !== "undefined") {
    resizeObserver = new ResizeObserver(() => {
      resize();
      if (reducedMotion) drawFrame(1400);
    });
    resizeObserver.observe(host);
  }

  if (typeof window.matchMedia === "function") {
    mediaQuery = window.matchMedia("(prefers-reduced-motion: reduce)");
    handleMotionChange = () => {
      reducedMotion = mediaQuery?.matches ?? false;
      stopLoop();
      drawFrame(1400);
      if (!reducedMotion) {
        rafId = window.requestAnimationFrame(tick);
      }
    };
    mediaQuery.addEventListener?.("change", handleMotionChange);
  }
}

onMounted(() => {
  setupPixelField();
});

watch(isDark, () => {
  if (typeof window === "undefined") return;
  const reduced = window.matchMedia?.("(prefers-reduced-motion: reduce)")?.matches ?? false;
  if (reduced) {
    if (rafId) window.cancelAnimationFrame(rafId);
    resizeObserver?.disconnect();
    setupPixelField();
  }
});

onBeforeUnmount(() => {
  isUnmounted = true;
  clearStageTimers();
  if (typeof window !== "undefined") {
    if (rafId) {
      window.cancelAnimationFrame(rafId);
      rafId = 0;
    }
    for (const timerId of copyTimers.values()) {
      window.clearTimeout(timerId);
    }
    copyTimers.clear();
  }
  resizeObserver?.disconnect();
  resizeObserver = null;
  if (mediaQuery && handleMotionChange) {
    mediaQuery.removeEventListener?.("change", handleMotionChange);
  }
});
</script>

<template>
  <div class="bp-home">
    <!-- Hero: airy canvas with floating Ocean Paper pixel ribbons -->
    <section ref="heroRef" class="bp-hero" :class="{ 'is-stage-open': stageOpen }">
      <canvas ref="canvasRef" class="bp-hero-canvas" aria-hidden="true" />
      <div class="bp-container bp-hero-inner">
        <h1 class="bp-hero-title">
          {{ content.heroLine1 }}<br />{{ content.heroLine2 }}
        </h1>
        <p class="bp-hero-lead">
          <span class="bp-lead-strong">{{ content.heroLeadStrong }}</span>
          <span class="bp-lead-muted">{{ content.heroLeadMuted }}</span>
        </p>
        <div class="bp-hero-actions">
          <div
            ref="hubRef"
            class="bp-hero-ai-hub"
            :class="{
              'is-open': stageOpen,
              'is-copied': copyState === 'copied',
              'is-failed': copyState === 'failed',
            }"
            @mouseenter="openStage(false)"
            @mouseleave="closeStage(false)"
            @focusin="openStage(true)"
            @focusout="handleHubFocusOut"
            @keydown.escape="closeStage(true)"
          >
            <div class="bp-hero-btn-row">
              <button
                type="button"
                class="bp-pill bp-pill-primary bp-pill-merged"
                :class="{
                  'is-copied': copyState === 'copied',
                  'is-failed': copyState === 'failed',
                  'is-open': stageOpen,
                }"
                :aria-expanded="stageOpen"
                @click="copyText(content.aiPrompt, 'hero')"
              >
                <span class="bp-pill-mark" aria-hidden="true" />
                <span v-if="copyState === 'copied'">{{ content.ctaMergedCopied }}</span>
                <span v-else-if="copyState === 'failed'">{{ content.ctaMergedFailed }}</span>
                <span v-else>{{ content.ctaMerged }}</span>
                <span class="bp-pill-chevron" aria-hidden="true">
                  <svg viewBox="0 0 16 16" width="13" height="13" fill="none">
                    <path
                      d="M4.5 6.5L8 10l3.5-3.5"
                      stroke="currentColor"
                      stroke-width="1.6"
                      stroke-linecap="round"
                      stroke-linejoin="round"
                    />
                  </svg>
                </span>
              </button>

              <button
                type="button"
                class="bp-pill bp-pill-secondary bp-pill-touch-toggle"
                :aria-expanded="stageOpen"
                @click="toggleStage"
              >
                {{ stageOpen ? content.ctaDemoClose : content.ctaDemoToggle }}
              </button>
            </div>

            <div
              v-if="copyState === 'failed'"
              class="bp-hero-fallback"
              aria-live="polite"
            >
              <span class="bp-tip-dot" aria-hidden="true" />
              <div class="bp-tip-body">
                <span>{{ content.aiCopyFailed }}</span>
                <code
                  class="bp-tip-code"
                  tabindex="0"
                  @click.stop="selectCodeElement"
                  @focus="selectCodeElement"
                >{{ content.aiSpecUrl }}</code>
              </div>
            </div>

            <AiWorkflowStage
              :open="stageOpen"
              :is-dark="isDark"
              :is-en="isEn"
              :copy-state="copyState"
              :ai-spec-url="content.aiSpecUrl"
              @copy="copyText(content.aiPrompt, 'hero')"
            />
          </div>
        </div>
      </div>
    </section>

    <!-- 3-Column Development Paths (Base.org crisp flat card triad) -->
    <section class="bp-section">
      <div class="bp-container">
        <div class="bp-triad">
          <template v-for="item in content.paths" :key="item.id">
            <div
              v-if="item.id === 'ai-spec'"
              class="bp-card-ai-wrap"
              :class="{
                'is-copied': cardCopyState === 'copied',
                'is-failed': cardCopyState === 'failed',
              }"
            >
              <article
                class="bp-card bp-card-ai"
                :class="{
                  'is-copied': cardCopyState === 'copied',
                  'is-failed': cardCopyState === 'failed',
                }"
              >
                <button
                  type="button"
                  class="bp-card-trigger"
                  :aria-label="content.aiCardAria"
                  :aria-describedby="cardTipId"
                  @click="copyText(content.aiPrompt, 'card')"
                />
                <div class="bp-card-top">
                  <span class="bp-duo-icon" aria-hidden="true">
                    <svg viewBox="0 0 24 24" width="22" height="22" fill="none">
                      <rect x="4" y="5" width="16" height="14" rx="3" class="bp-svg-fill" />
                      <rect x="4" y="5" width="16" height="14" rx="3" stroke="currentColor" stroke-width="1.5" />
                      <path d="M8.5 10l2.5 2-2.5 2M12.5 14h3" class="bp-svg-accent" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" />
                    </svg>
                  </span>
                  <span
                    class="bp-card-status"
                    :class="{ 'is-copied': cardCopyState === 'copied', 'is-failed': cardCopyState === 'failed' }"
                    aria-hidden="true"
                  >
                    <span v-if="cardCopyState === 'copied'">{{ content.aiCardBadgeCopied }}</span>
                    <span v-else-if="cardCopyState === 'failed'">{{ content.aiCardBadgeFailed }}</span>
                    <span v-else>{{ content.aiCardBadgeIdle }}</span>
                  </span>
                </div>
                <h2 class="bp-card-title">{{ item.title }}</h2>
                <p class="bp-card-desc">{{ item.desc }}</p>
                <div class="bp-card-meta bp-card-meta-split">
                  <span class="bp-card-tag">{{ item.tag }}</span>
                  <a
                    :href="item.link"
                    target="_blank"
                    rel="noopener noreferrer"
                    class="bp-card-raw-link"
                    @click.stop
                  >
                    <span>{{ content.aiCardRaw }}</span>
                    <span class="bp-raw-arrow" aria-hidden="true">↗</span>
                  </a>
                </div>
              </article>

              <div
                :id="cardTipId"
                class="bp-card-drawer"
                :class="{
                  'is-copied': cardCopyState === 'copied',
                  'is-failed': cardCopyState === 'failed',
                }"
                aria-live="polite"
                @click="cardCopyState !== 'failed' && copyText(content.aiPrompt, 'card')"
              >
                <span class="bp-tip-dot" aria-hidden="true" />
                <div class="bp-tip-body">
                  <span v-if="cardCopyState === 'copied'">{{ content.aiCopySuccess }}</span>
                  <span v-else-if="cardCopyState === 'failed'">{{ content.aiCopyFailed }}</span>
                  <span v-else>{{ content.aiCardHint }}</span>
                  <code
                    v-if="cardCopyState === 'failed'"
                    class="bp-tip-code"
                    tabindex="0"
                    @click.stop="selectCodeElement"
                    @focus="selectCodeElement"
                  >{{ content.aiSpecUrl }}</code>
                </div>
              </div>
            </div>

            <a
              v-else
              :href="item.link"
              :target="item.external ? '_blank' : undefined"
              :rel="item.external ? 'noopener noreferrer' : undefined"
              class="bp-card"
            >
              <div class="bp-card-top">
                <span class="bp-duo-icon" aria-hidden="true">
                  <!-- Scheme A two-tone 24x24 icons -->
                  <svg v-if="item.icon === 'sandbox'" viewBox="0 0 24 24" width="22" height="22" fill="none">
                    <rect x="4" y="4" width="16" height="16" rx="3.5" class="bp-svg-fill" />
                    <rect x="4" y="4" width="16" height="16" rx="3.5" stroke="currentColor" stroke-width="1.5" />
                    <path d="M9 12L11.2 14.2L15.5 9.8" class="bp-svg-accent" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" />
                  </svg>
                  <svg v-else viewBox="0 0 24 24" width="22" height="22" fill="none">
                    <path d="M5.5 3.5h8.5l4.5 4.5v12.5a1.5 1.5 0 0 1-1.5 1.5H7a1.5 1.5 0 0 1-1.5-1.5v-17Z" class="bp-svg-fill" />
                    <path d="M5.5 3.5h8.5l4.5 4.5v12.5a1.5 1.5 0 0 1-1.5 1.5H7a1.5 1.5 0 0 1-1.5-1.5v-17Z" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" />
                    <path d="M14 3.5V8h4.5" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" />
                    <path d="M9 13h6M9 16.5h4" class="bp-svg-accent" stroke-width="1.6" stroke-linecap="round" />
                  </svg>
                </span>
                <span class="bp-card-arrow" aria-hidden="true">↗</span>
              </div>
              <h2 class="bp-card-title">{{ item.title }}</h2>
              <p class="bp-card-desc">{{ item.desc }}</p>
              <div class="bp-card-meta">{{ item.tag }}</div>
            </a>
          </template>
        </div>
      </div>
    </section>

    <!-- Full-Bleed Architectural Metrics Band -->
    <section class="bp-metrics-band">
      <div class="bp-container">
        <div class="bp-metrics-head">
          <h2 class="bp-metrics-title">{{ content.metricsTitle }}</h2>
          <p class="bp-metrics-sub">{{ content.metricsSub }}</p>
        </div>
        <div class="bp-metrics-grid">
          <div v-for="m in content.metrics" :key="m.label" class="bp-metric">
            <div class="bp-metric-value">{{ m.value }}</div>
            <div class="bp-metric-label">{{ m.label }}</div>
          </div>
        </div>
      </div>
    </section>

    <!-- 6-Chapter Editorial Documentation Index -->
    <section id="plugin-docs" class="bp-section bp-section-chapters">
      <div class="bp-container">
        <div class="bp-split-head">
          <h2 class="bp-editorial-h2">
            <span class="bp-h2-strong">{{ content.chaptersStrong }}</span>
            <span class="bp-h2-muted">{{ content.chaptersMuted }}</span>
          </h2>
          <a
            :href="content.aiSpecUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="bp-pill bp-pill-secondary bp-pill-compact"
          >
            <span>{{ content.chaptersBtn }}</span>
            <span aria-hidden="true">›</span>
          </a>
        </div>

        <div class="bp-chapters-grid">
          <a
            v-for="ch in content.chapters"
            :key="ch.num"
            :href="ch.link"
            class="bp-card bp-chapter-card"
          >
            <div class="bp-card-top">
              <span class="bp-chapter-num">{{ ch.num }}</span>
              <span class="bp-card-arrow" aria-hidden="true">↗</span>
            </div>
            <h3 class="bp-card-title">{{ ch.title }}</h3>
            <p class="bp-card-desc">{{ ch.desc }}</p>
            <div class="bp-card-meta">{{ ch.meta }}</div>
          </a>
        </div>
      </div>
    </section>

    <!-- Local Verification Command & Core References -->
    <section class="bp-section bp-section-bottom">
      <div class="bp-container">
        <div class="bp-bottom-grid">
          <div class="bp-panel">
            <h3 class="bp-panel-title">{{ content.cliTitle }}</h3>
            <p class="bp-panel-sub">{{ content.cliSub }}</p>
            <div class="bp-cmd-box">
              <code class="bp-cmd-code">{{ content.cliCmd }}</code>
              <button
                type="button"
                class="bp-cmd-btn"
                :class="{ 'is-copied': cmdCopyState === 'copied' }"
                @click="copyText(content.cliCmd, 'cmd')"
              >
                {{ cmdCopyState === "copied" ? content.cliCopied : content.cliCopy }}
              </button>
            </div>
          </div>

          <div class="bp-panel">
            <h3 class="bp-panel-title">{{ content.refsTitle }}</h3>
            <div class="bp-refs-grid">
              <a
                v-for="r in content.refs"
                :key="r.label"
                :href="r.href"
                :target="r.external ? '_blank' : undefined"
                :rel="r.external ? 'noopener noreferrer' : undefined"
                class="bp-ref-link"
              >
                <span>{{ r.label }}</span>
                <span class="bp-ref-arrow" aria-hidden="true">↗</span>
              </a>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- Minimal Footer -->
    <footer class="bp-footer">
      <div class="bp-container bp-footer-inner">
        <span>{{ content.footerLeft }}</span>
        <a :href="content.footerSwitchLink" class="bp-footer-link">
          {{ content.footerSwitchLabel }}
        </a>
      </div>
    </footer>
  </div>
</template>

<style scoped>
.bp-home {
  background: var(--bp-bg);
  color: var(--bp-text-1);
  overflow-x: clip;
}

.bp-container {
  max-width: 1180px;
  margin: 0 auto;
  padding: 0 28px;
}

/* Hero */
.bp-hero {
  position: relative;
  z-index: 2;
  min-height: 520px;
  display: flex;
  align-items: center;
  padding: 88px 0 80px;
  overflow-x: clip;
  overflow-y: visible;
}

.bp-hero.is-stage-open {
  z-index: 25;
}

.bp-hero-canvas {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  pointer-events: none;
  z-index: 0;
}

.bp-hero-inner {
  position: relative;
  z-index: 1;
  text-align: center;
  max-width: 780px;
}

.bp-hero-title {
  margin: 0;
  font-size: clamp(40px, 5.6vw, 68px);
  line-height: 1.06;
  font-weight: 500;
  letter-spacing: -0.04em;
  color: var(--bp-text-1);
}

.bp-hero-lead {
  margin: 24px auto 0;
  max-width: 600px;
  font-size: clamp(16px, 1.5vw, 18px);
  line-height: 1.6;
}

.bp-lead-strong {
  color: var(--bp-text-1);
  font-weight: 450;
}

.bp-lead-muted {
  color: var(--bp-text-2);
}

.bp-hero-actions {
  margin-top: 34px;
  display: flex;
  justify-content: center;
}

.bp-hero-ai-hub {
  position: relative;
  display: inline-flex;
  flex-direction: column;
  align-items: center;
}

.bp-hero-btn-row {
  display: inline-flex;
  flex-wrap: wrap;
  justify-content: center;
  align-items: center;
  gap: 10px;
}

.bp-pill-merged {
  height: 48px;
  padding: 0 24px 0 22px;
  font-size: 14.5px;
  box-shadow: 0 8px 24px -12px rgba(15, 23, 42, 0.35);
  transition:
    background-color 0.18s ease,
    border-color 0.18s ease,
    color 0.18s ease,
    transform 0.18s cubic-bezier(0.22, 1, 0.36, 1),
    box-shadow 0.22s ease;
}

.bp-pill-merged:hover,
.bp-pill-merged.is-open {
  transform: translateY(-1px);
  box-shadow:
    0 12px 28px -10px rgba(61, 99, 176, 0.42),
    0 0 0 3px var(--vp-c-brand-soft);
}

.bp-pill-merged:active {
  transform: translateY(0) scale(0.985);
}

.bp-pill-merged.is-copied {
  background: var(--bp-accent-strong);
  border-color: var(--bp-accent-strong);
  color: #ffffff;
}

.dark .bp-pill-merged.is-copied {
  background: var(--bp-accent);
  border-color: var(--bp-accent);
  color: #14171f;
}

.bp-pill-chevron {
  display: inline-flex;
  align-items: center;
  margin-left: -2px;
  opacity: 0.72;
  transition: transform 0.24s cubic-bezier(0.22, 1, 0.36, 1), opacity 0.18s ease;
}

.bp-pill-merged.is-open .bp-pill-chevron {
  transform: rotate(180deg);
  opacity: 1;
}

.bp-pill.bp-pill-touch-toggle {
  display: none;
  height: 48px;
  padding: 0 18px;
}

.bp-hero-fallback {
  margin-top: 12px;
  width: min(420px, calc(100vw - 36px));
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 10px 13px;
  border-radius: 10px;
  border: 1px solid var(--bp-accent);
  background: var(--vp-c-bg-elv);
  color: var(--bp-text-1);
  font-size: 13px;
  line-height: 1.48;
  text-align: left;
}

.bp-tip-dot {
  width: 6px;
  height: 6px;
  margin-top: 6px;
  border-radius: 2px;
  background: var(--bp-accent);
  flex-shrink: 0;
}

.bp-tip-body {
  min-width: 0;
  flex: 1;
}

.bp-tip-code {
  display: block;
  margin-top: 5px;
  padding: 4px 7px;
  border-radius: 6px;
  background: var(--bp-code-bg);
  border: 1px solid var(--bp-border);
  font-family: var(--bp-font-mono);
  font-size: 11.5px;
  line-height: 1.4;
  color: var(--bp-text-1);
  word-break: break-all;
  user-select: all;
  cursor: text;
}

.bp-pill {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  height: 44px;
  padding: 0 22px;
  border-radius: 999px;
  font-size: 14px;
  font-weight: 500;
  text-decoration: none;
  cursor: pointer;
  transition: background-color 0.16s ease, border-color 0.16s ease, color 0.16s ease;
  white-space: nowrap;
}

.bp-pill-primary {
  background: var(--bp-text-1);
  color: var(--bp-bg);
  border: 1px solid var(--bp-text-1);
}

.bp-pill-primary:hover {
  background: var(--bp-accent-strong);
  border-color: var(--bp-accent-strong);
  color: #ffffff;
}

.dark .bp-pill-primary:hover {
  background: var(--bp-accent);
  border-color: var(--bp-accent);
  color: #14171f;
}

.bp-pill-mark {
  width: 10px;
  height: 10px;
  border-radius: 2px;
  background: currentColor;
  flex-shrink: 0;
}

.bp-pill-secondary {
  background: var(--bp-bg);
  color: var(--bp-text-1);
  border: 1px solid var(--bp-btn-border);
}

.bp-pill-secondary:hover {
  background: var(--bp-hover);
  border-color: var(--bp-accent);
}

.bp-pill-secondary.is-copied {
  border-color: var(--bp-accent);
  background: var(--vp-c-brand-soft);
  color: var(--bp-accent-strong);
}

.dark .bp-pill-secondary.is-copied {
  color: var(--bp-accent);
}

.bp-pill-compact {
  height: 38px;
  padding: 0 18px;
}

/* Sections & Flat Cards */
.bp-section {
  padding: 20px 0 72px;
}

.bp-triad {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 16px;
}

.bp-card {
  display: flex;
  flex-direction: column;
  padding: 26px 26px 24px;
  background: var(--bp-bg);
  border: 1px solid var(--bp-border);
  border-radius: 16px;
  text-decoration: none;
  color: inherit;
  transition: border-color 0.16s ease, background-color 0.16s ease;
}

.bp-card:hover {
  border-color: var(--bp-accent);
  background: var(--bp-bg-alt);
}

.bp-card-ai-wrap {
  position: relative;
  display: flex;
  z-index: 1;
}

.bp-card-ai-wrap:hover,
.bp-card-ai-wrap:focus-within,
.bp-card-ai-wrap.is-copied,
.bp-card-ai-wrap.is-failed {
  z-index: 10;
}

.bp-card-ai {
  position: relative;
  z-index: 2;
  width: 100%;
}

.bp-card-ai-wrap:hover .bp-card-ai,
.bp-card-ai-wrap:focus-within .bp-card-ai,
.bp-card-ai.is-copied,
.bp-card-ai.is-failed {
  border-color: var(--bp-accent);
  background: var(--bp-bg-alt);
}

.bp-card-ai > :not(.bp-card-trigger) {
  position: relative;
  z-index: 2;
  pointer-events: none;
}

.bp-card-trigger {
  position: absolute;
  inset: 0;
  z-index: 1;
  width: 100%;
  height: 100%;
  margin: 0;
  padding: 0;
  border: 0;
  border-radius: inherit;
  background: transparent;
  cursor: pointer;
  appearance: none;
}

.bp-card-trigger:focus-visible {
  outline: 2px solid var(--bp-accent);
  outline-offset: -2px;
}

.bp-card-status {
  display: inline-flex;
  align-items: center;
  height: 24px;
  padding: 0 9px;
  border-radius: 999px;
  border: 1px solid var(--bp-border);
  background: var(--bp-bg-alt);
  font-size: 12px;
  font-weight: 500;
  line-height: 1;
  color: var(--bp-text-2);
  white-space: nowrap;
  transition: border-color 0.16s ease, background-color 0.16s ease, color 0.16s ease;
}

.bp-card-ai-wrap:hover .bp-card-status:not(.is-copied),
.bp-card-ai-wrap:focus-within .bp-card-status:not(.is-copied) {
  border-color: var(--bp-btn-border);
  color: var(--bp-text-1);
}

.bp-card-status.is-copied {
  border-color: var(--bp-accent);
  background: var(--vp-c-brand-soft);
  color: var(--bp-accent-strong);
}

.dark .bp-card-status.is-copied {
  color: var(--bp-accent);
}

.bp-card-status.is-failed {
  border-color: var(--bp-accent);
  color: var(--bp-text-1);
}

.bp-card-meta-split {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 6px 12px;
}

.bp-card-tag {
  min-width: 0;
  overflow-wrap: anywhere;
}

.bp-card-raw-link {
  position: relative;
  z-index: 3;
  pointer-events: auto;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 6px;
  margin: -2px -6px;
  border-radius: 6px;
  font-family: var(--bp-font-sans);
  font-size: 12px;
  font-weight: 500;
  color: var(--bp-text-2);
  text-decoration: none;
  white-space: nowrap;
  flex-shrink: 0;
  transition: color 0.14s ease, background-color 0.14s ease;
}

.bp-card-raw-link:hover {
  color: var(--bp-accent-strong);
  background: var(--bp-hover);
}

.dark .bp-card-raw-link:hover {
  color: var(--bp-accent);
}

.bp-card-raw-link:focus-visible {
  outline: 2px solid var(--bp-accent);
  outline-offset: 2px;
}

.bp-raw-arrow {
  font-size: 11px;
  transition: transform 0.14s ease;
}

.bp-card-raw-link:hover .bp-raw-arrow {
  transform: translate(1px, -1px);
}

.bp-card-drawer {
  position: absolute;
  left: 0;
  right: 0;
  top: calc(100% - 16px);
  z-index: 1;
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 26px 22px 14px;
  border: 1px solid var(--bp-accent);
  border-top: 0;
  border-radius: 0 0 16px 16px;
  background: var(--bp-canvas);
  color: var(--bp-text-2);
  font-size: 13px;
  line-height: 1.5;
  opacity: 0;
  visibility: hidden;
  pointer-events: none;
  transform: translateY(-12px);
  transition:
    opacity 0.16s ease,
    transform 0.2s cubic-bezier(0.22, 1, 0.36, 1),
    visibility 0.16s ease,
    border-color 0.16s ease,
    background-color 0.16s ease,
    color 0.16s ease;
}

.bp-card-drawer:not(.is-failed) {
  cursor: pointer;
}

.bp-card-ai-wrap:hover .bp-card-drawer,
.bp-card-ai-wrap:focus-within .bp-card-drawer,
.bp-card-ai-wrap.is-copied .bp-card-drawer,
.bp-card-ai-wrap.is-failed .bp-card-drawer {
  opacity: 1;
  visibility: visible;
  pointer-events: auto;
  transform: translateY(0);
}

.bp-card-drawer.is-copied {
  border-color: var(--bp-accent);
  background: var(--bp-bg-alt);
  background: color-mix(in srgb, var(--bp-accent) 10%, var(--bp-bg-alt));
  color: var(--bp-accent-strong);
}

.dark .bp-card-drawer.is-copied {
  color: var(--bp-accent);
}

.bp-card-drawer.is-failed {
  border-color: var(--bp-accent);
  color: var(--bp-text-1);
}

.bp-card-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 18px;
}

.bp-duo-icon {
  display: inline-flex;
  color: var(--bp-text-1);
}

.bp-svg-fill {
  fill: var(--bp-duo-fill);
}

.bp-svg-accent {
  stroke: var(--bp-accent);
}

.bp-card-arrow {
  font-size: 14px;
  color: var(--bp-text-3);
  transition: transform 0.16s ease, color 0.16s ease;
}

.bp-card:hover .bp-card-arrow {
  color: var(--bp-accent);
  transform: translate(2px, -2px);
}

.bp-card-title {
  margin: 0;
  font-size: 18px;
  line-height: 1.35;
  font-weight: 560;
  letter-spacing: -0.015em;
  color: var(--bp-text-1);
}

.bp-card-desc {
  margin: 10px 0 0;
  font-size: 14px;
  line-height: 1.62;
  color: var(--bp-text-2);
  flex: 1;
}

.bp-card-meta {
  margin-top: 20px;
  padding-top: 14px;
  border-top: 1px solid var(--bp-border);
  font-family: var(--bp-font-mono);
  font-size: 12px;
  color: var(--bp-text-3);
}

/* Metrics Band (Base.org subtle dot-paper band) */
.bp-metrics-band {
  padding: 80px 0;
  background-color: var(--bp-canvas);
  background-image: radial-gradient(var(--bp-dot) 1px, transparent 1px);
  background-size: 20px 20px;
  border-top: 1px solid var(--bp-border);
  border-bottom: 1px solid var(--bp-border);
}

.bp-metrics-head {
  text-align: center;
  max-width: 620px;
  margin: 0 auto 48px;
}

.bp-metrics-title {
  margin: 0;
  font-size: clamp(26px, 3.2vw, 36px);
  line-height: 1.18;
  font-weight: 500;
  letter-spacing: -0.03em;
  color: var(--bp-text-1);
}

.bp-metrics-sub {
  margin: 12px 0 0;
  font-size: 15px;
  line-height: 1.6;
  color: var(--bp-text-2);
}

.bp-metrics-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
}

.bp-metric {
  text-align: center;
  padding: 12px 16px;
  position: relative;
}

.bp-metric + .bp-metric::before {
  content: "";
  position: absolute;
  left: 0;
  top: 18%;
  bottom: 18%;
  width: 1px;
  background: var(--bp-border);
}

.bp-metric-value {
  font-size: clamp(28px, 3vw, 38px);
  line-height: 1.1;
  font-weight: 500;
  letter-spacing: -0.03em;
  font-variant-numeric: tabular-nums;
  color: var(--bp-text-1);
}

.bp-metric-label {
  margin-top: 10px;
  font-family: var(--bp-font-mono);
  font-size: 11px;
  letter-spacing: 0.06em;
  color: var(--bp-text-2);
}

/* 6 Chapters Editorial Grid */
.bp-section-chapters {
  padding: 84px 0 56px;
}

.bp-split-head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 24px;
  margin-bottom: 40px;
}

.bp-editorial-h2 {
  margin: 0;
  max-width: 660px;
  font-size: clamp(26px, 3.4vw, 40px);
  line-height: 1.16;
  font-weight: 500;
  letter-spacing: -0.032em;
}

.bp-h2-strong {
  color: var(--bp-text-1);
}

.bp-h2-muted {
  color: var(--bp-text-2);
}

.bp-chapters-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 16px;
}

.bp-chapter-num {
  font-family: var(--bp-font-mono);
  font-size: 12px;
  font-weight: 500;
  letter-spacing: 0.04em;
  color: var(--bp-accent-strong);
}

.dark .bp-chapter-num {
  color: var(--bp-accent);
}

/* Bottom CLI & Core Links */
.bp-section-bottom {
  padding: 0 0 80px;
}

.bp-bottom-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.15fr) minmax(0, 1fr);
  gap: 16px;
}

.bp-panel {
  padding: 26px;
  border: 1px solid var(--bp-border);
  border-radius: 16px;
  background: var(--bp-bg-alt);
}

.bp-panel-title {
  margin: 0;
  font-size: 17px;
  font-weight: 560;
  letter-spacing: -0.015em;
  color: var(--bp-text-1);
}

.bp-panel-sub {
  margin: 8px 0 0;
  font-size: 14px;
  color: var(--bp-text-2);
}

.bp-cmd-box {
  margin-top: 18px;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px 14px;
  border-radius: 10px;
  background: var(--bp-code-bg);
  border: 1px solid var(--bp-border);
}

.bp-cmd-code {
  flex: 1;
  min-width: 0;
  overflow-x: auto;
  font-family: var(--bp-font-mono);
  font-size: 13px;
  line-height: 1.5;
  color: var(--bp-text-1);
  white-space: nowrap;
}

.bp-cmd-btn {
  flex-shrink: 0;
  height: 28px;
  padding: 0 10px;
  border-radius: 6px;
  border: 1px solid var(--bp-btn-border);
  background: var(--bp-bg);
  color: var(--bp-text-1);
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  transition: background-color 0.14s ease, border-color 0.14s ease;
}

.bp-cmd-btn:hover {
  background: var(--bp-hover);
  border-color: var(--bp-accent);
}

.bp-cmd-btn.is-copied {
  border-color: var(--bp-accent);
  color: var(--bp-accent-strong);
}

.dark .bp-cmd-btn.is-copied {
  color: var(--bp-accent);
}

.bp-refs-grid {
  margin-top: 16px;
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px 16px;
}

.bp-ref-link {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 9px 10px;
  border-radius: 8px;
  font-size: 14px;
  color: var(--bp-text-1);
  text-decoration: none;
  transition: background-color 0.14s ease, color 0.14s ease;
}

.bp-ref-link:hover {
  background: var(--bp-hover);
  color: var(--bp-accent-strong);
}

.dark .bp-ref-link:hover {
  color: var(--bp-accent);
}

.bp-ref-arrow {
  font-size: 12px;
  color: var(--bp-text-3);
}

/* Footer */
.bp-footer {
  border-top: 1px solid var(--bp-border);
  padding: 24px 0;
  font-size: 13px;
  color: var(--bp-text-2);
}

.bp-footer-inner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}

.bp-footer-link {
  color: var(--bp-text-1);
  text-decoration: none;
  font-weight: 500;
}

.bp-footer-link:hover {
  color: var(--bp-accent-strong);
}

.dark .bp-footer-link:hover {
  color: var(--bp-accent);
}

/* Responsive */
@media (max-width: 960px) {
  .bp-triad,
  .bp-chapters-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .bp-metrics-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 24px 0;
  }

  .bp-metric:nth-child(3)::before {
    display: none;
  }

  .bp-bottom-grid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 640px) {
  .bp-container {
    padding: 0 18px;
  }

  .bp-hero {
    min-height: 420px;
    padding: 64px 0 56px;
  }

  .bp-hero-actions {
    position: relative;
  }

  .bp-hero-ai-hub {
    width: 100%;
  }

  .bp-triad,
  .bp-chapters-grid,
  .bp-refs-grid {
    grid-template-columns: 1fr;
  }

  .bp-split-head {
    flex-direction: column;
    align-items: flex-start;
  }

  .bp-metrics-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (hover: none) and (pointer: coarse) {
  .bp-pill.bp-pill-touch-toggle {
    display: inline-flex;
  }
}

@media (hover: none) {
  .bp-card-ai-wrap {
    flex-direction: column;
  }

  .bp-card-ai {
    flex: 1;
    border-bottom-left-radius: 0;
    border-bottom-right-radius: 0;
  }

  .bp-card-drawer {
    position: static;
    padding: 12px 22px 15px;
    border-color: var(--bp-border);
    border-radius: 0 0 16px 16px;
    opacity: 1;
    visibility: visible;
    transform: none;
    pointer-events: auto;
    transition: border-color 0.16s ease, background-color 0.16s ease, color 0.16s ease;
  }

  .bp-card-ai-wrap:hover .bp-card-drawer,
  .bp-card-ai-wrap:focus-within .bp-card-drawer,
  .bp-card-ai-wrap.is-copied .bp-card-drawer,
  .bp-card-ai-wrap.is-failed .bp-card-drawer {
    border-color: var(--bp-accent);
  }
}

@media (prefers-reduced-motion: reduce) {
  .bp-pill,
  .bp-pill-merged,
  .bp-pill-chevron,
  .bp-card,
  .bp-card-arrow,
  .bp-card-status,
  .bp-card-raw-link,
  .bp-raw-arrow,
  .bp-card-drawer,
  .bp-cmd-btn,
  .bp-ref-link {
    transition: none !important;
  }

  .bp-card-drawer,
  .bp-card-ai-wrap:hover .bp-card-drawer,
  .bp-card-ai-wrap:focus-within .bp-card-drawer,
  .bp-card-ai-wrap.is-copied .bp-card-drawer,
  .bp-card-ai-wrap.is-failed .bp-card-drawer {
    transform: none;
  }
}
</style>
