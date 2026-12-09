#!/usr/bin/env bun
/**
 * Short-lived worktrees for large Block changes.
 *
 *   bun run wt -- new <task>    worktree at ../block-wt/<task> on branch wt/<task>, cut from origin/main
 *   bun run wt -- done <task>   remove it once everything is shipped to origin/main
 *   bun run wt -- list
 *
 * AGENTS.md and .agents/ are git-ignored, so they are symlinked into the worktree.
 * Ship from inside the worktree with the usual `bun run ship`.
 */
import { spawnSync } from "node:child_process";
import { appendFileSync, existsSync, readFileSync, symlinkSync } from "node:fs";
import { resolve, join } from "node:path";

const ROOT = resolve(import.meta.dir, "..");
const WT_ROOT = resolve(ROOT, "..", "block-wt");
const LINKED = ["AGENTS.md", ".agents", ".env.local"];

function fail(msg) {
  console.error(`[wt] ERROR: ${msg}`);
  process.exit(1);
}

function git(args, opts = {}) {
  const res = spawnSync("git", args, { cwd: opts.cwd ?? ROOT, encoding: "utf8", stdio: opts.capture ? ["ignore", "pipe", "pipe"] : "inherit" });
  if (res.status !== 0 && !opts.allowFail) {
    if (opts.capture && res.stderr) console.error(res.stderr.trim());
    fail(`git ${args.join(" ")} exited with ${res.status}`);
  }
  return res;
}

function taskName(raw) {
  const name = (raw ?? "").trim();
  if (!/^[a-z0-9][a-z0-9-]{0,40}$/.test(name)) fail(`Task name must be lower-case letters, digits and "-": "${name}"`);
  return name;
}

const [cmd, raw] = process.argv.slice(2);

if (cmd === "new") {
  const name = taskName(raw);
  const dir = join(WT_ROOT, name);
  if (existsSync(dir)) fail(`${dir} already exists`);
  git(["fetch", "origin", "main"]);
  git(["worktree", "add", "-b", `wt/${name}`, dir, "origin/main"]);
  for (const f of LINKED) {
    if (existsSync(join(ROOT, f))) symlinkSync(join(ROOT, f), join(dir, f));
  }
  // .gitignore's "/.agents/" only matches a directory, not the symlink.
  const common = resolve(ROOT, git(["rev-parse", "--git-common-dir"], { capture: true }).stdout.trim());
  const exclude = join(common, "info", "exclude");
  const have = existsSync(exclude) ? readFileSync(exclude, "utf8") : "";
  const missing = LINKED.filter((f) => !have.split("\n").includes(`/${f}`));
  if (missing.length) appendFileSync(exclude, (have && !have.endsWith("\n") ? "\n" : "") + missing.map((f) => `/${f}\n`).join(""));
  console.log(`[wt] Ready: ${dir} (branch wt/${name})`);
} else if (cmd === "done") {
  const name = taskName(raw);
  const dir = join(WT_ROOT, name);
  const branch = `wt/${name}`;
  if (!existsSync(dir)) fail(`${dir} does not exist`);
  const dirty = git(["status", "--porcelain"], { cwd: dir, capture: true })
    .stdout.split("\n")
    .filter((l) => l.trim() && !LINKED.some((f) => l.slice(3).replace(/\/$/, "") === f))
    .join("\n");
  if (dirty) fail(`Uncommitted changes in ${dir}:\n${dirty}`);
  git(["fetch", "origin", "main"]);
  const ahead = git(["rev-list", "--count", `origin/main..${branch}`], { capture: true }).stdout.trim();
  if (ahead !== "0") fail(`${branch} has ${ahead} commit(s) not on origin/main; ship them first.`);
  git(["worktree", "remove", "--force", dir]);
  git(["branch", "-D", branch]);
  console.log(`[wt] Removed ${dir} and ${branch}`);
} else if (cmd === "list") {
  git(["worktree", "list"]);
} else {
  console.log("Usage: bun run wt -- new <task> | done <task> | list");
  process.exit(cmd ? 1 : 0);
}
