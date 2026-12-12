import assert from "node:assert/strict";

export const EN_TITLE = "## English";
export const ZH_TITLE = "## 中文";
export const EN_SECTIONS = ["### New", "### Improvements", "### Fixes", "### Other"];
export const ZH_SECTIONS = ["### 新功能", "### 改进", "### 修复", "### 其他"];
export const WEBSITE = "https://block.cooool.top";
export const MAX_PER_SECTION = 200;

const CJK = /[\u3400-\u9fff]/;
// 允许中文行自然保留 1～3 个单词的产品/界面专有名词（如 Ocean Paper、AI Chat、Mac App Store），只拦明显的英文长句混入。
const EN_CLAUSE = /[A-Za-z]{2,}(?:['’][A-Za-z]+)?(?:\s+[A-Za-z]+(?:['’][A-Za-z]+)?){3,}/;
const BANNED = /#\d+|\b(?=[0-9a-f]*\d)[0-9a-f]{7,40}\b|\b(?:gpui|wgpu|wasm|ipc|debounce|typecheck)\b/i;
// 每条以「功能位置：」开头，告诉读者去哪里看变化。
const ZH_AREA = /^[^：:。\n]{2,18}：\S/;
// 允许 macOS、iOS、Import/Export、AI (Chat) 等常见英文功能位置名。
const EN_AREA = /^[A-Za-z0-9][A-Za-z0-9&'()/+\- ]{0,40}: \S/;
const DATE_LINE = /^(?:📅|\d{4}-\d{2}-\d{2}\b|##\s+\d{4})/;

export const EN_FOOTER = [
  "### Download",
  "",
  "Download the macOS, Windows, or Linux installer from the files attached to this release.",
  "",
  `Website: ${WEBSITE}`,
].join("\n");

export const ZH_FOOTER = [
  "### 下载",
  "",
  "macOS、Windows 和 Linux 的安装包可以在本页附件里下载。",
  "",
  `官网：${WEBSITE}`,
].join("\n");

export function lineMixesLanguages(line) {
  const plain = String(line).replace(/https?:\/\/\S+/g, " ");
  const cjk = CJK.test(plain);
  const clause = EN_CLAUSE.test(plain);
  if (cjk && clause) return true;
  if (!cjk && /[A-Za-z]/.test(plain) && /[。！？]/.test(plain)) return true;
  if (cjk && /[.!?]\s*$/.test(plain.trim())) return true;
  return false;
}

function stripFence(text) {
  const trimmed = String(text ?? "").replace(/\r\n?/g, "\n").trim();
  return trimmed.replace(/^```(?:markdown|md)?\n([\s\S]*?)\n```$/i, "$1").trim();
}

function changelogLines(half, footerHeading) {
  const lines = half.split("\n").map((line) => line.trim()).filter(Boolean);
  const cut = lines.findIndex((line) => line === footerHeading || line.startsWith("Website:") || line.startsWith("官网："));
  return cut >= 0 ? lines.slice(0, cut) : lines;
}

function normalizeBullet(raw, cjk) {
  let item = String(raw).replace(/\*\*/g, "").replace(/`+/g, "").trim();
  if (cjk) {
    item = item.replace(/^([^：:。\n]{2,18})\s*[：:](?![/\\])\s*(\S)/, (_, area, first) => `${area.trim()}：${first}`);
    item = item.replace(/[.!?]+$/, "。");
    if (!/[。！？]$/.test(item)) item += "。";
  } else {
    item = item.replace(/^([A-Za-z0-9][A-Za-z0-9&'()/+\- ]{0,40})\s*[:：](?![/\\])\s*(\S)/, (_, area, first) => `${area.trim()}: ${first}`);
    item = item.replace(/[。！？]+$/, ".");
    if (!/[.!?]$/.test(item)) item += ".";
  }
  return item;
}

function rebuildHalf(half, { title, sections, footerHeading, footer, cjk }) {
  const lines = changelogLines(half, footerHeading);
  assert.equal(lines[0], title, `expected ${title}`);
  const buckets = sections.map(() => []);
  let index = -1;
  for (const line of lines.slice(1)) {
    assert.ok(!DATE_LINE.test(line), `dated section is not allowed: ${line}`);
    const section = sections.indexOf(line);
    if (section >= 0) {
      index = section;
      continue;
    }
    const bullet = /^[-*•]\s+(.+)$/.exec(line);
    assert.ok(bullet && index >= 0, `invalid line: ${line}`);
    const item = normalizeBullet(bullet[1], cjk);
    assert.ok(!BANNED.test(item), `technical wording: ${item}`);
    const rendered = `- ${item}`;
    assert.ok(!lineMixesLanguages(rendered), `mixed language line: ${rendered}`);
    if (cjk) assert.ok(ZH_AREA.test(item), `Chinese bullet needs "功能位置：" prefix: ${item}`);
    else assert.ok(EN_AREA.test(item), `English bullet needs "Area: " prefix: ${item}`);
    if (cjk) assert.ok(CJK.test(item), `Chinese bullet has no Chinese: ${item}`);
    else assert.ok(!CJK.test(item), `English bullet has Chinese: ${item}`);
    buckets[index].push(rendered);
    assert.ok(buckets[index].length <= MAX_PER_SECTION, `more than ${MAX_PER_SECTION} bullets`);
  }
  const out = [title, ""];
  const present = [];
  const counts = [];
  for (let i = 0; i < sections.length; i += 1) {
    if (!buckets[i].length) continue;
    if (present.length) out.push("");
    out.push(sections[i], ...buckets[i]);
    present.push(sections[i]);
    counts.push(buckets[i].length);
  }
  assert.ok(present.length > 0, `${title} has no changes`);
  out.push("", footer);
  return { text: out.join("\n"), present, counts };
}

export function validateReleaseNotes(raw) {
  const text = stripFence(raw);
  if (!text || /^[（(]?(?:无|none)[)）]?[.。]?$/i.test(text)) return "";
  const parts = text.split(/\n\s*---\s*\n/);
  assert.equal(parts.length, 2, "English, a --- line, then Chinese");
  assert.ok(!DATE_LINE.test(text), "dated sections are not allowed");
  const en = rebuildHalf(parts[0], {
    title: EN_TITLE,
    sections: EN_SECTIONS,
    footerHeading: "### Download",
    footer: EN_FOOTER,
    cjk: false,
  });
  const zh = rebuildHalf(parts[1], {
    title: ZH_TITLE,
    sections: ZH_SECTIONS,
    footerHeading: "### 下载",
    footer: ZH_FOOTER,
    cjk: true,
  });
  assert.deepEqual(en.present.map((h) => EN_SECTIONS.indexOf(h)), zh.present.map((h) => ZH_SECTIONS.indexOf(h)), "English and Chinese sections differ");
  assert.deepEqual(en.counts, zh.counts, "English and Chinese bullet counts differ");
  const body = `${en.text}\n\n---\n\n${zh.text}`;
  for (const line of body.split("\n")) {
    if (line.trim()) assert.ok(!lineMixesLanguages(line), `mixed language line: ${line}`);
  }
  assert.ok(body.includes(`Website: ${WEBSITE}`) && body.includes(`官网：${WEBSITE}`), "missing website");
  assert.ok(body.includes("### Download") && body.includes("### 下载"), "missing download section");
  return body;
}
