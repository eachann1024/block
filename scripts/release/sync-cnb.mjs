// The destination is a dedicated public CNB project initialized with a main
// branch. Only repo-release:rw is required. No code or build credentials are copied.
import { createHash } from "node:crypto";
import { readFile } from "node:fs/promises";
import { INSTALLERS, parseDeltaAssetName } from "./allowed-assets.mjs";

const { BLOCK_CNB_REPO: repo, BLOCK_CNB_TOKEN: token } = process.env;
if (!token || !/^[a-zA-Z0-9][a-zA-Z0-9_-]{0,62}\/[a-zA-Z0-9][a-zA-Z0-9_-]{0,62}$/.test(repo || "")) {
  throw new Error("Configure BLOCK_CNB_REPO and a release-only BLOCK_CNB_TOKEN");
}
const api = `https://api.cnb.cool/${repo}/-/releases`;
const github = "https://github.com/eachann1024/block/releases";
const marker = "<!-- block-cnb-sync -->";
const expiresSoon = Date.now() + 2 * 86400_000;

async function cnb(method, url, body) {
  const target = new URL(url, "https://api.cnb.cool/");
  if (!target.href.startsWith(api + "/") && target.href !== api) throw new Error("Invalid CNB API destination");
  const res = await fetch(target, {
    method, redirect: "error", signal: AbortSignal.timeout(30_000),
    headers: { Authorization: `Bearer ${token}`, Accept: "application/vnd.cnb.api+json", "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (method === "GET" && res.status === 404) return null;
  if (!res.ok) throw new Error(`CNB ${method} HTTP ${res.status}`);
  if (target.pathname.includes("/asset-upload-confirmation/")) return;
  return res.json();
}

async function checkedBytes(url, file, origin) {
  const res = await fetch(url, { signal: AbortSignal.timeout(120_000), headers: { "accept-encoding": "identity" } });
  if (res.status !== 200) throw new Error(`${origin} HTTP ${res.status}`);
  if (Number(res.headers.get("content-length")) !== file.size) throw new Error(`${origin} size mismatch`);
  const bytes = new Uint8Array(await res.arrayBuffer());
  if (bytes.length !== file.size || createHash("sha256").update(bytes).digest("hex") !== file.sha256) {
    throw new Error(`${origin} SHA-256 mismatch`);
  }
  return bytes;
}

async function copy(release, file) {
  const old = release.assets?.find(a => a.name === file.name);
  const url = `https://cnb.cool/${repo}/-/releases/download/${release.tag_name}/${file.name}`;
  if (old?.size === file.size && Date.parse(old.expired_at) > expiresSoon) {
    if (old.hash_algo?.toLowerCase().replace("-", "") === "sha256") {
      if (old.hash_value === file.sha256) return;
    } else {
      // Some CNB assets only advertise a different hash algorithm.
      try {
        await checkedBytes(url, file, "CNB");
        return;
      } catch (error) {
        if (!error.message.endsWith("mismatch")) throw error;
      }
    }
  }
  const bytes = await checkedBytes(file.browser_download_url, file, "GitHub");
  const prefix = `${api}/${release.id}`;
  // Expire only copies made by this job. Daily promotion checks refresh
  // current releases even during weeks with no new builds.
  const slot = await cnb("POST", prefix + "/asset-upload-url", {
    asset_name: file.name, size: file.size, overwrite: true, ttl: 7,
  });
  const verify = new URL(slot.verify_url, "https://api.cnb.cool/");
  if (!verify.href.startsWith(prefix + "/asset-upload-confirmation/") ||
      new URL(slot.upload_url).protocol !== "https:") throw new Error("Invalid upload slot");
  const res = await fetch(slot.upload_url, {
    method: "PUT", redirect: "error", signal: AbortSignal.timeout(120_000),
    headers: { "Content-Type": "application/octet-stream" }, body: bytes,
  });
  if (!res.ok) throw new Error(`CNB upload HTTP ${res.status}`);
  await cnb("POST", verify);
  // Only a public, anonymous download proves users can get the same bytes.
  await checkedBytes(url, file, "CNB");
}

async function sync(entry, nightly) {
  const tag = entry.tag;
  const files = [...entry.assets, ...(entry.deltas || [])];
  if (!/^v\d+\.\d+\.\d+$/.test(tag) || !INSTALLERS.every(name => entry.assets.some(a => a.name === name)) ||
      new Set(files.map(f => f.name)).size !== files.length) throw new Error("Incomplete or invalid release");
  for (const file of files) {
    if ((!INSTALLERS.includes(file.name) && parseDeltaAssetName(file.name)?.toVersion !== tag.slice(1)) ||
        file.browser_download_url !== `${github}/download/${tag}/${file.name}` ||
        !Number.isSafeInteger(file.size) || file.size <= 0 || file.size > 128 * 1024 * 1024 ||
        !/^[a-f0-9]{64}$/.test(file.sha256)) throw new Error("Invalid release asset");
  }

  let release = await cnb("GET", api + "/tags/" + tag);
  const fields = { name: "Block " + tag, body: marker + "\n" + github + "/tag/" + tag,
    prerelease: nightly, make_latest: nightly ? "false" : "true", draft: false };
  if (!release) {
    release = await cnb("POST", api, { ...fields, tag_name: tag, target_commitish: "main" });
  } else if (!release.body?.includes(marker)) {
    throw new Error("Existing CNB release is not managed by this workflow");
  } else if (release.prerelease !== nightly || release.draft || (!nightly && !release.is_latest)) {
    await cnb("PATCH", api + "/" + release.id, fields);
  }
  if (release.tag_name !== tag || !release.id) throw new Error("Unexpected CNB release");
  for (const file of files) {
    console.log(`${tag} ${file.name}`);
    await copy(release, file);
  }
  console.log(`${tag}: ${files.length} files available on CNB`);
}

for (const name of ["feed.json", "nightly-feed.json"]) {
  try {
    const feed = JSON.parse(await readFile(new URL("../../updates/" + name, import.meta.url), "utf8"));
    if (feed.repo !== "eachann1024/block" || feed.latest_tag !== feed.releases[0].tag) throw new Error("Bad feed");
    await sync(feed.releases[0], name === "nightly-feed.json" && feed.releases[0].prerelease === true);
  } catch (error) {
    // Do not print fetch causes, signed URLs or request headers.
    const detail = error instanceof TypeError || error instanceof SyntaxError ? "invalid response or request failure" : error.message;
    console.error(`::error::${name}: ${detail}`);
    process.exitCode = 1;
  }
}
