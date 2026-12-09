#!/usr/bin/env node
/**
 * Regression gate verifying single-source-of-truth parity between:
 *   1. internal/files/registry.go (FileTypeRegistry built-in formats)
 *   2. cmd/block-fileassoc + scripts/file-associations.mjs (Windows & Linux lists)
 *   3. scripts/app-bundle.mjs (macOS Info.plist CFBundleDocumentTypes)
 *   4. internal/plugins/fileassoc_darwin.go (macOS helper dedup — prevents double "Block")
 *   5. internal/app/surfaces.go (prevents adding built-in preview formats without FileTypeRegistry)
 */
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { resolve, dirname } from "node:path";
import { fileURLToPath } from "node:url";
import { loadFileAssociations, windowsExtensions, linuxMimeTypeLine } from "./file-associations.mjs";
import { plist } from "./app-bundle.mjs";

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const errors = [];

function fail(msg) {
  errors.push(msg);
}

function cleanHostGoEnv() {
  const env = { ...process.env, CGO_ENABLED: "0" };
  for (const key of [
    "GOOS",
    "GOARCH",
    "GOARM",
    "GOAMD64",
    "GO386",
    "GOMIPS",
    "GOMIPS64",
    "GOPPC64",
    "GORISCV64",
    "GOWASM",
  ]) {
    delete env[key];
  }
  return env;
}

function loadAuditSnapshot() {
  const raw = execFileSync("go", ["run", "./cmd/block-fileassoc", "--audit"], {
    cwd: ROOT,
    encoding: "utf8",
    env: cleanHostGoEnv(),
    maxBuffer: 16 * 1024 * 1024,
  });
  return JSON.parse(raw);
}

function extractBalancedTagBody(xmlText, startIdx, openTag, closeTag) {
  let depth = 0;
  let pos = startIdx;
  let bodyStart = -1;
  while (pos < xmlText.length) {
    const nextOpen = xmlText.indexOf(openTag, pos);
    const nextClose = xmlText.indexOf(closeTag, pos);
    if (nextClose === -1) return null;
    if (nextOpen !== -1 && nextOpen < nextClose) {
      depth += 1;
      if (depth === 1) {
        bodyStart = nextOpen + openTag.length;
      }
      pos = nextOpen + openTag.length;
    } else {
      depth -= 1;
      if (depth === 0) {
        return { body: xmlText.slice(bodyStart, nextClose), end: nextClose + closeTag.length };
      }
      pos = nextClose + closeTag.length;
    }
  }
  return null;
}

function parsePlistDocumentTypes(xmlText) {
  const keyToken = "<key>CFBundleDocumentTypes</key>";
  const keyIdx = xmlText.indexOf(keyToken);
  if (keyIdx === -1) {
    fail("scripts/app-bundle.mjs plist() output is missing CFBundleDocumentTypes");
    return [];
  }
  const arrStart = xmlText.indexOf("<array>", keyIdx + keyToken.length);
  if (arrStart === -1) {
    fail("scripts/app-bundle.mjs plist() output has malformed CFBundleDocumentTypes array");
    return [];
  }
  const arrBlock = extractBalancedTagBody(xmlText, arrStart, "<array>", "</array>");
  if (!arrBlock) {
    fail("scripts/app-bundle.mjs plist() output has unterminated CFBundleDocumentTypes array");
    return [];
  }
  const dicts = [];
  let cursor = 0;
  while (cursor < arrBlock.body.length) {
    const dictStart = arrBlock.body.indexOf("<dict>", cursor);
    if (dictStart === -1) break;
    const dictBlock = extractBalancedTagBody(arrBlock.body, dictStart, "<dict>", "</dict>");
    if (!dictBlock) {
      fail("scripts/app-bundle.mjs plist() output has unterminated CFBundleDocumentTypes dict");
      break;
    }
    cursor = dictBlock.end;
    const body = dictBlock.body;
    const readStr = (k) => {
      const rm = body.match(new RegExp(`<key>${k}</key>\\s*<string>([^<]*)</string>`));
      return rm ? rm[1].trim() : "";
    };
    const readArr = (k) => {
      const kt = `<key>${k}</key>`;
      const ki = body.indexOf(kt);
      if (ki === -1) return [];
      const as = body.indexOf("<array>", ki + kt.length);
      if (as === -1) return [];
      const ab = extractBalancedTagBody(body, as, "<array>", "</array>");
      if (!ab) return [];
      const items = [];
      for (const sm of ab.body.matchAll(/<string>([^<]*)<\/string>/g)) {
        items.push(sm[1].trim());
      }
      return items;
    };
    dicts.push({
      name: readStr("CFBundleTypeName"),
      role: readStr("CFBundleTypeRole"),
      rank: readStr("LSHandlerRank"),
      extensions: readArr("CFBundleTypeExtensions"),
      utis: readArr("LSItemContentTypes"),
      mimeTypes: readArr("CFBundleTypeMIMETypes"),
    });
  }
  return dicts;
}

function isSingleSegmentBare(ext) {
  return /^[a-z0-9][a-z0-9_+-]{0,31}$/.test(ext);
}

function main() {
  const audit = loadAuditSnapshot();
  const assoc = loadFileAssociations(ROOT);
  const winExts = windowsExtensions(ROOT);
  const linuxLine = linuxMimeTypeLine(ROOT);
  const plistXML = plist("0.0.0-check");
  const docTypes = parsePlistDocumentTypes(plistXML);

  // 1. Validate FileTypeRegistry built-in formats
  const requiredBuiltinIDs = [
    "builtin.markdown",
    "builtin.pdf",
    "builtin.image",
    "builtin.svg",
    "builtin.html",
    "builtin.video",
    "builtin.audio",
    "builtin.plaintext",
    "builtin.code",
  ];
  const builtinByID = new Map();
  const registryExtOwner = new Map();
  const osAssocBuiltins = [];

  for (const spec of audit.builtin_formats || []) {
    if (!spec.id) {
      fail("FileTypeRegistry contains built-in spec with empty id");
      continue;
    }
    builtinByID.set(spec.id, spec);
    if (spec.os_assoc) {
      osAssocBuiltins.push(spec);
      if ((!spec.extensions || spec.extensions.length === 0) && (!spec.filenames || spec.filenames.length === 0)) {
        fail(`FileTypeRegistry built-in spec ${spec.id} has os_assoc=true but no extensions/filenames`);
      }
    }
    for (const ext of spec.extensions || []) {
      const prev = registryExtOwner.get(ext);
      if (prev && prev !== spec.id) {
        fail(`FileTypeRegistry duplicate built-in extension ".${ext}" in ${prev} and ${spec.id}`);
      }
      registryExtOwner.set(ext, spec.id);
    }
  }

  for (const reqID of requiredBuiltinIDs) {
    const spec = builtinByID.get(reqID);
    if (!spec) {
      fail(`FileTypeRegistry is missing required built-in format ${reqID}`);
    } else if (!spec.os_assoc) {
      fail(`FileTypeRegistry built-in format ${reqID} must have os_assoc=true`);
    }
  }

  // 2. Validate Info.plist CFBundleDocumentTypes structure, no empty groups, no duplicate extensions
  if (docTypes.length === 0) {
    fail("Info.plist CFBundleDocumentTypes is empty");
  }
  const plistExtOwner = new Map();
  const plistUTIs = new Set();
  const plistMIMEs = new Set();

  for (const dt of docTypes) {
    if (!dt.name) {
      fail("Info.plist CFBundleDocumentTypes contains entry without CFBundleTypeName");
    }
    if (dt.role !== "Editor" && dt.role !== "Viewer") {
      fail(`Info.plist CFBundleDocumentTypes[${dt.name}] has invalid CFBundleTypeRole=${JSON.stringify(dt.role)}`);
    }
    if (dt.rank !== "Owner" && dt.rank !== "Default" && dt.rank !== "Alternate") {
      fail(`Info.plist CFBundleDocumentTypes[${dt.name}] has invalid LSHandlerRank=${JSON.stringify(dt.rank)}`);
    }
    if (dt.extensions.length === 0 && dt.utis.length === 0) {
      fail(`Info.plist CFBundleDocumentTypes[${dt.name}] is an empty group (no extensions or UTIs)`);
    }
    for (const ext of dt.extensions) {
      if (!ext) {
        fail(`Info.plist CFBundleDocumentTypes[${dt.name}] has empty extension`);
        continue;
      }
      const prev = plistExtOwner.get(ext);
      if (prev) {
        fail(`Info.plist CFBundleDocumentTypes duplicate extension "${ext}" in "${prev}" and "${dt.name}"`);
      }
      plistExtOwner.set(ext, dt.name);
    }
    for (const uti of dt.utis) {
      if (uti) plistUTIs.add(uti);
    }
    for (const mt of dt.mimeTypes) {
      if (mt) plistMIMEs.add(mt);
    }
  }

  // Verify every OSAssoc=true built-in format's extensions and UTIs reach Info.plist
  for (const spec of osAssocBuiltins) {
    for (const uti of spec.os_utis || []) {
      if (spec.os_role === "Viewer" && !plistUTIs.has(uti)) {
        fail(`Info.plist is missing built-in viewer UTI "${uti}" declared by ${spec.id}`);
      }
    }
    for (const ext of spec.extensions || []) {
      if (!isSingleSegmentBare(ext)) continue;
      if (spec.id === "builtin.plaintext" && plistUTIs.has("public.plain-text")) {
        // Plain text is declared via public.plain-text UTI + editor document extensions.
        continue;
      }
      if (!plistExtOwner.has(ext)) {
        fail(`Info.plist is missing built-in extension ".${ext}" from FileTypeRegistry (${spec.id})`);
      }
    }
  }

  // Verify viewerGroups match Info.plist Viewer entries with no overlap against editorDocumentExtensions
  const editorExtSet = new Set(assoc.editorDocumentExtensions);
  for (const vg of assoc.viewerGroups) {
    if (!vg.extensions || vg.extensions.length === 0) {
      fail(`block-fileassoc viewer_groups[${vg.id}] is empty`);
    }
    const matching = docTypes.find((dt) => dt.name === vg.name);
    if (!matching) {
      fail(`Info.plist is missing viewer group "${vg.name}" (${vg.id})`);
      continue;
    }
    if (matching.role !== (vg.role || "Viewer")) {
      fail(`Info.plist viewer group "${vg.name}" role mismatch: got ${matching.role}, want ${vg.role || "Viewer"}`);
    }
    for (const ext of vg.extensions) {
      if (editorExtSet.has(ext)) {
        fail(`Extension ".${ext}" appears in both editor_document_extensions and viewer_groups[${vg.id}]`);
      }
      if (!matching.extensions.includes(ext)) {
        fail(`Info.plist viewer group "${vg.name}" is missing extension "${ext}"`);
      }
    }
    for (const uti of vg.utis || []) {
      if (!matching.utis.includes(uti)) {
        fail(`Info.plist viewer group "${vg.name}" is missing UTI "${uti}"`);
      }
    }
  }

  // 3. Validate Windows & Linux association lists cover all OSAssoc=true built-ins
  const winExtSet = new Set(winExts);
  if (winExtSet.size !== winExts.length) {
    fail("windowsExtensions() returned duplicate extensions");
  }
  const linuxMimeSet = new Set(assoc.linuxMimeTypes);
  if (linuxMimeSet.size !== assoc.linuxMimeTypes.length) {
    fail("linux_mime_types contains duplicate MIME entries");
  }
  if (!linuxLine.startsWith("MimeType=") || !linuxLine.endsWith(";")) {
    fail(`Invalid Linux MimeType line: ${linuxLine}`);
  }
  for (const spec of osAssocBuiltins) {
    for (const ext of spec.extensions || []) {
      if (!isSingleSegmentBare(ext)) continue;
      if (!winExtSet.has(`.${ext}`)) {
        fail(`Windows association list is missing ".${ext}" from FileTypeRegistry (${spec.id})`);
      }
    }
    for (const mt of spec.mime_types || []) {
      if (!linuxMimeSet.has(mt)) {
        fail(`Linux desktop MimeType list is missing "${mt}" from FileTypeRegistry (${spec.id})`);
      }
    }
  }

  // 4. Validate macOS helper dedup consistency in internal/plugins/fileassoc_darwin.go
  const darwinSrc = readFileSync(resolve(ROOT, "internal/plugins/fileassoc_darwin.go"), "utf8");
  for (const requiredSymbol of [
    "readMacBundleDeclaredDocumentTypes",
    "LSItemContentTypes",
    "CFBundleTypeExtensions",
    "files.BuiltinPreviewExtensions()",
    "macExtensionHandledByMainApp",
  ]) {
    if (!darwinSrc.includes(requiredSymbol)) {
      fail(`internal/plugins/fileassoc_darwin.go is missing required dedup logic "${requiredSymbol}" (risk of duplicate Block entries in Finder)`);
    }
  }

  // 5. Guard against adding new built-in preview flags in TabSurface without registering in FileTypeRegistry
  const surfacesSrc = readFileSync(resolve(ROOT, "internal/app/surfaces.go"), "utf8");
  const tabSurfaceMatch = surfacesSrc.match(/type TabSurface struct \{([\s\S]*?)\n\}/);
  if (!tabSurfaceMatch) {
    fail("Unable to locate TabSurface struct in internal/app/surfaces.go");
  } else {
    const flagToBuiltinID = {
      IsSVG: "builtin.svg",
      IsHTML: "builtin.html",
      IsVideo: "builtin.video",
      IsAudio: "builtin.audio",
      IsPDF: "builtin.pdf",
    };
    const fieldRe = /^\s*(Is[A-Z][A-Za-z0-9]*)\s+bool\b/gm;
    for (const fm of tabSurfaceMatch[1].matchAll(fieldRe)) {
      const flagName = fm[1];
      const expectedID = flagToBuiltinID[flagName];
      if (!expectedID) {
        fail(
          `TabSurface declares built-in format flag "${flagName}" that is not mapped to FileTypeRegistry; register it in internal/files/registry.go (with OSAssoc: true) and update scripts/check-file-associations.mjs`
        );
      } else if (!builtinByID.has(expectedID) || !builtinByID.get(expectedID).os_assoc) {
        fail(`TabSurface flag "${flagName}" expects FileTypeRegistry format "${expectedID}" with OSAssoc=true`);
      }
    }
  }

  if (errors.length > 0) {
    console.error("[file-assoc-check] FAILED:");
    for (const e of errors) {
      console.error(`  - ${e}`);
    }
    process.exit(1);
  }

  console.log(
    `[file-assoc-check] OK: ${osAssocBuiltins.length} built-in formats, ${docTypes.length} Info.plist groups (${plistExtOwner.size} exts, ${plistUTIs.size} UTIs), ${winExts.length} Windows exts, ${assoc.linuxMimeTypes.length} Linux MIMEs verified.`
  );
}

main();
