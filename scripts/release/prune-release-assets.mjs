import assert from "node:assert/strict";
import { isAllowedReleaseAsset, isDeltaAsset, RELEASE_ASSETS } from "./allowed-assets.mjs";
import { gh, REPO } from "./select-release.mjs";

function listAssets(tag) {
  const out = gh(["release", "view", tag, "--repo", REPO, "--json", "assets", "--jq", ".assets[].name"]).trim();
  return out ? out.split("\n").map((name) => name.trim()).filter(Boolean) : [];
}

const tag = process.argv[2] || process.env.RELEASE_TAG;
assert.ok(tag, "RELEASE_TAG is required");

let names = listAssets(tag);
console.log(`Release ${tag} assets: ${names.join(", ") || "(none)"}`);
for (const name of names) {
  if (!isAllowedReleaseAsset(name)) {
    console.log(`Deleting ${name}`);
    gh(["release", "delete-asset", tag, name, "--yes", "--repo", REPO]);
  }
}

names = listAssets(tag);
const extra = names.filter((name) => !isAllowedReleaseAsset(name));
const missing = RELEASE_ASSETS.filter((name) => !names.includes(name));
const seen = new Set();
const duplicates = [];
for (const name of names) {
  if (seen.has(name)) duplicates.push(name);
  else seen.add(name);
}
if (extra.length || missing.length || duplicates.length) {
  console.error(`Release ${tag} failed allowlist verification (must contain all ${RELEASE_ASSETS.length} required installers and only allowlisted .bpatch deltas).`);
  console.error(`extra: ${extra.join(", ") || "(none)"}`);
  console.error(`missing: ${missing.join(", ") || "(none)"}`);
  console.error(`duplicates: ${duplicates.join(", ") || "(none)"}`);
  console.error(`actual: ${names.join(", ") || "(none)"}`);
  process.exit(1);
}
const deltaCount = names.filter((name) => isDeltaAsset(name)).length;
console.log(`Release ${tag} verified: ${RELEASE_ASSETS.length} required installers + ${deltaCount} delta patch(es).`);
