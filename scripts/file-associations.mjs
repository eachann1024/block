import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const repoRoot = fileURLToPath(new URL("..", import.meta.url));
const bareExtRe = /^[a-z0-9][a-z0-9_+-]{0,31}$/;
const mimeTypeRe = /^[a-z0-9][a-z0-9.+-]{0,63}\/[a-z0-9][a-z0-9.+-]{0,63}$/;
const utiRe = /^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$/;
const groupIdRe = /^[a-z0-9][a-z0-9._-]{0,63}$/;
const validRoles = new Set(["Editor", "Viewer"]);
const validRanks = new Set(["Owner", "Default", "Alternate"]);

let cached = null;

function cleanHostGoEnv(root) {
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
  const hostPair = execFileSync("go", ["env", "GOHOSTOS", "GOHOSTARCH"], {
    cwd: root,
    encoding: "utf8",
    env,
  })
    .trim()
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean);
  if (hostPair.length >= 2) {
    env.GOOS = hostPair[0];
    env.GOARCH = hostPair[1];
  }
  return env;
}

function validateStringList(value, label, pattern) {
  if (!Array.isArray(value) || value.length === 0) {
    throw new Error(`block-fileassoc returned invalid ${label}`);
  }
  const out = [];
  const seen = new Set();
  for (const item of value) {
    if (typeof item !== "string" || item.trim() === "" || /[\r\n;]/.test(item)) {
      throw new Error(`block-fileassoc returned malformed entry in ${label}: ${JSON.stringify(item)}`);
    }
    const clean = item.trim();
    if (pattern && !pattern.test(clean)) {
      throw new Error(`block-fileassoc returned unsafe entry in ${label}: ${JSON.stringify(clean)}`);
    }
    if (!seen.has(clean)) {
      seen.add(clean);
      out.push(clean);
    }
  }
  return out;
}

function validateOptionalStringList(value, label, pattern) {
  if (value == null) return [];
  if (!Array.isArray(value)) {
    throw new Error(`block-fileassoc returned invalid ${label}`);
  }
  if (value.length === 0) return [];
  return validateStringList(value, label, pattern);
}

function validateViewerGroups(value) {
  if (!Array.isArray(value)) {
    throw new Error("block-fileassoc returned invalid viewer_groups");
  }
  const out = [];
  const seenIds = new Set();
  for (const item of value) {
    if (!item || typeof item !== "object") {
      throw new Error(`block-fileassoc returned malformed viewer_groups entry: ${JSON.stringify(item)}`);
    }
    const id = typeof item.id === "string" ? item.id.trim() : "";
    const name = typeof item.name === "string" ? item.name.trim() : "";
    const role = typeof item.role === "string" ? item.role.trim() : "";
    const handlerRank = typeof item.handler_rank === "string" ? item.handler_rank.trim() : "";
    if (!groupIdRe.test(id) || seenIds.has(id)) {
      throw new Error(`block-fileassoc returned invalid viewer_groups id: ${JSON.stringify(item.id)}`);
    }
    if (!name || /[\r\n<>]/.test(name)) {
      throw new Error(`block-fileassoc returned invalid viewer_groups name: ${JSON.stringify(item.name)}`);
    }
    if (!validRoles.has(role)) {
      throw new Error(`block-fileassoc returned invalid viewer_groups role: ${JSON.stringify(item.role)}`);
    }
    if (!validRanks.has(handlerRank)) {
      throw new Error(`block-fileassoc returned invalid viewer_groups handler_rank: ${JSON.stringify(item.handler_rank)}`);
    }
    seenIds.add(id);
    out.push({
      id,
      name,
      role,
      handlerRank,
      extensions: validateStringList(item.extensions, `viewer_groups[${id}].extensions`, bareExtRe),
      utis: validateOptionalStringList(item.utis, `viewer_groups[${id}].utis`, utiRe),
      mimeTypes: validateOptionalStringList(item.mime_types, `viewer_groups[${id}].mime_types`, mimeTypeRe),
    });
  }
  return out;
}

export function loadFileAssociations(root = repoRoot) {
  if (cached && root === repoRoot) return cached;
  const raw = execFileSync("go", ["run", "./cmd/block-fileassoc"], {
    cwd: root,
    encoding: "utf8",
    env: cleanHostGoEnv(root),
    maxBuffer: 16 * 1024 * 1024,
  });
  const parsed = JSON.parse(raw);
  const documentExtensions = validateStringList(parsed.document_extensions, "document_extensions", bareExtRe);
  const editorDocumentExtensions = Array.isArray(parsed.editor_document_extensions)
    ? validateStringList(parsed.editor_document_extensions, "editor_document_extensions", bareExtRe)
    : documentExtensions;
  const viewerGroups = Array.isArray(parsed.viewer_groups) ? validateViewerGroups(parsed.viewer_groups) : [];
  const result = {
    markdownExtensions: validateStringList(parsed.markdown_extensions, "markdown_extensions", bareExtRe),
    documentExtensions,
    editorDocumentExtensions,
    viewerGroups,
    linuxMimeTypes: validateStringList(parsed.linux_mime_types, "linux_mime_types", mimeTypeRe),
  };
  if (root === repoRoot) cached = result;
  return result;
}

export function linuxMimeTypeLine(root = repoRoot) {
  const { linuxMimeTypes } = loadFileAssociations(root);
  return `MimeType=${linuxMimeTypes.join(";")};`;
}

export function windowsExtensions(root = repoRoot) {
  const { markdownExtensions, documentExtensions, editorDocumentExtensions, viewerGroups } = loadFileAssociations(root);
  const viewerExts = viewerGroups.flatMap((g) => g.extensions);
  const combined = new Set([...markdownExtensions, ...documentExtensions, ...editorDocumentExtensions, ...viewerExts]);
  return [...combined].sort().map((ext) => `.${ext}`);
}

export function renderWindowsNsisFileAssociations(root = repoRoot) {
  const exts = windowsExtensions(root);
  // Both per-user (HKCU, default) and per-machine (HKLM, /ALLUSERS or legacy
  // Program Files installs) use per-installation ProgIDs computed in block.nsi
  // so multiple side-by-side installs never overwrite or delete each other's
  // commands or OpenWith registrations.
  const lines = [
    "; Auto-generated by scripts/file-associations.mjs from cmd/block-fileassoc.",
    'StrCmp $BLOCK_INSTALL_SCOPE "machine" inst_assoc_machine inst_assoc_user',
    "inst_assoc_machine:",
    '  DeleteRegKey HKLM "Software\\Block\\MachineAssoc\\$BLOCK_SCOPE_ID\\NewExts"',
    '  WriteRegStr HKLM "Software\\Classes\\$BLOCK_MACHINE_PROGID" "" "Block Document"',
    '  WriteRegStr HKLM "Software\\Classes\\$BLOCK_MACHINE_PROGID" "FriendlyTypeName" "Block Document"',
    '  WriteRegStr HKLM "Software\\Classes\\$BLOCK_MACHINE_PROGID\\DefaultIcon" "" \'"$INSTDIR\\block.exe",0\'',
    '  WriteRegStr HKLM "Software\\Classes\\$BLOCK_MACHINE_PROGID\\Application" "ApplicationName" "Block"',
    '  WriteRegStr HKLM "Software\\Classes\\$BLOCK_MACHINE_PROGID\\Application" "ApplicationDescription" "Block"',
    '  WriteRegStr HKLM "Software\\Classes\\$BLOCK_MACHINE_PROGID\\shell\\open" "FriendlyAppName" "Block"',
    '  WriteRegStr HKLM "Software\\Classes\\$BLOCK_MACHINE_PROGID\\shell\\open\\command" "" \'"$INSTDIR\\block.exe" "%1"\'',
  ];
  for (const ext of exts) {
    lines.push(`  WriteRegStr HKLM "Software\\Classes\\${ext}\\OpenWithProgids" "$BLOCK_MACHINE_PROGID" ""`);
    lines.push(`  WriteRegStr HKLM "Software\\Block\\MachineAssoc\\$BLOCK_SCOPE_ID\\NewExts" "${ext}" "1"`);
  }
  lines.push('  !insertmacro INST_RECONCILE_HKLM_PROGID "$BLOCK_MACHINE_PROGID" "Software\\Block\\MachineAssoc\\$BLOCK_SCOPE_ID\\NewExts" inst_reconcile_hklm');
  lines.push('  DeleteRegKey HKLM "Software\\Block\\MachineAssoc\\$BLOCK_SCOPE_ID"');
  lines.push("  Goto inst_assoc_done");
  lines.push("inst_assoc_user:");
  lines.push('  DeleteRegKey HKCU "Software\\Block\\UserAssoc\\$BLOCK_SCOPE_ID\\NewExts"');
  lines.push('  WriteRegStr HKCU "Software\\Classes\\$BLOCK_USER_PROGID" "" "Block Document"');
  lines.push('  WriteRegStr HKCU "Software\\Classes\\$BLOCK_USER_PROGID" "FriendlyTypeName" "Block Document"');
  lines.push('  WriteRegStr HKCU "Software\\Classes\\$BLOCK_USER_PROGID\\DefaultIcon" "" \'"$INSTDIR\\block.exe",0\'');
  lines.push('  WriteRegStr HKCU "Software\\Classes\\$BLOCK_USER_PROGID\\Application" "ApplicationName" "Block"');
  lines.push('  WriteRegStr HKCU "Software\\Classes\\$BLOCK_USER_PROGID\\Application" "ApplicationDescription" "Block"');
  lines.push('  WriteRegStr HKCU "Software\\Classes\\$BLOCK_USER_PROGID\\shell\\open" "FriendlyAppName" "Block"');
  lines.push('  WriteRegStr HKCU "Software\\Classes\\$BLOCK_USER_PROGID\\shell\\open\\command" "" \'"$INSTDIR\\block.exe" "%1"\'');
  for (const ext of exts) {
    lines.push(`  WriteRegStr HKCU "Software\\Classes\\${ext}\\OpenWithProgids" "$BLOCK_USER_PROGID" ""`);
    lines.push(`  WriteRegStr HKCU "Software\\Block\\UserAssoc\\$BLOCK_SCOPE_ID\\NewExts" "${ext}" "1"`);
  }
  lines.push('  !insertmacro INST_RECONCILE_HKCU_PROGID "$BLOCK_USER_PROGID" "Software\\Block\\UserAssoc\\$BLOCK_SCOPE_ID\\NewExts" inst_reconcile_hkcu');
  lines.push('  DeleteRegKey HKCU "Software\\Block\\UserAssoc\\$BLOCK_SCOPE_ID"');
  lines.push("inst_assoc_done:");
  lines.push("System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'");
  lines.push("");
  return lines.join("\n");
}

function encodeDesktopExecToken(execPath) {
  const reserved = /[ \t\n"'\\><~|&;$*?#()`]/;
  let quoted = execPath;
  if (execPath === "" || reserved.test(execPath)) {
    let out = '"';
    for (let i = 0; i < execPath.length; i += 1) {
      const c = execPath[i];
      if (c === '"' || c === "`" || c === "$" || c === "\\") {
        out += "\\";
      }
      out += c;
    }
    out += '"';
    quoted = out;
  }
  return quoted.replaceAll("\\", "\\\\");
}

export function buildLinuxDesktopExecLine(execPath) {
  if (/[\r\n\0]/.test(execPath)) {
    throw new Error(`Unsupported control character in Linux desktop Exec path: ${JSON.stringify(execPath)}`);
  }
  let encoded = encodeDesktopExecToken(execPath);
  if (execPath.includes("%")) {
    encoded = encoded.replaceAll("%", "%%");
    const shCmd = encodeDesktopExecToken('target=$1; shift; exec "$target" "$@"');
    return `/bin/sh -c ${shCmd} _ ${encoded} %F`;
  }
  return `${encoded} %F`;
}

export function installLinuxDesktopProtected({
  execPath,
  dataHome,
  configHome,
  appDataDir,
  dataDirs = process.env.XDG_DATA_DIRS || "",
  configDirs = process.env.XDG_CONFIG_DIRS || "",
  currentDesktop = process.env.XDG_CURRENT_DESKTOP || "",
  root = repoRoot,
}) {
  const args = [
    "run",
    "./cmd/block-fileassoc",
    "--install-linux-desktop",
    "--exec",
    execPath,
    "--data-home",
    dataHome,
    "--config-home",
    configHome,
    "--app-data",
    appDataDir,
  ];
  if (dataDirs) {
    args.push("--data-dirs", dataDirs);
  }
  if (configDirs) {
    args.push("--config-dirs", configDirs);
  }
  if (currentDesktop) {
    args.push("--current-desktop", currentDesktop);
  }
  execFileSync("go", args, {
    cwd: root,
    encoding: "utf8",
    env: cleanHostGoEnv(root),
    maxBuffer: 16 * 1024 * 1024,
  });
}
