import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";

const SCRIPT = path.join(import.meta.dirname, "check-pr.mjs");

export function runCli(args, opts = {}) {
  return spawnSync(process.execPath, [SCRIPT, ...args], {
    encoding: "utf8",
    timeout: 5000,
    ...opts,
  });
}

export function makeBody(diff) {
  return [
    "## なんのため",
    "",
    "説明です。",
    "",
    "## 何を変えたか",
    "",
    "- 変更した。",
    "",
    "## 差分サイズ",
    "",
    diff,
    "",
    "## 検証",
    "",
    "- テスト通過。",
    "",
  ].join("\n");
}

export function assertCli(res, status, ...patterns) {
  assert.deepEqual([res.signal, res.status], [null, status], res.stderr);
  const output = status === 0 ? res.stdout : res.stderr;
  for (const re of patterns) {
    assert.match(output, re);
  }
}

export function withTempRepo(fn) {
  const dir = mkdtempSync(path.join(os.tmpdir(), "cli-test-"));
  const git = (...a) => execFileSync("git", a, { cwd: dir, encoding: "utf8" }).trim();
  const write = (rel, text, opts) => writeFileSync(path.join(dir, rel), text, opts);
  const commit = (msg) =>
    git("-c", "user.email=t@e.com", "-c", "user.name=T", "commit", "-q", "-m", msg);
  try {
    git("init", "-q", "-b", "main");
    write(".gitattributes", "docs/auto.txt linguist-generated=true\n");
    write("app.txt", "1\n");
    git("add", ".");
    commit("init");
    fn({ dir, git, write, commit, headSha: git("rev-parse", "HEAD") });
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}
