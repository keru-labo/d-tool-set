import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { computeGitDiffStat, resolveBaseRef } from "./git-diff.mjs";

function makeTempRepo() {
  const dir = mkdtempSync(path.join(os.tmpdir(), "git-diff-test-"));
  const git = (...args) => execFileSync("git", args, { cwd: dir, encoding: "utf8" }).trim();
  git("init", "-q", "-b", "main");
  git("config", "user.email", "test@example.com");
  git("config", "user.name", "Test");
  writeFileSync(path.join(dir, "app.go"), "package app\n");
  writeFileSync(path.join(dir, "old.go"), "package old\n// keep\n");
  git("add", ".");
  git("commit", "-q", "-m", "init");
  const baseSha = git("rev-parse", "HEAD");

  git("checkout", "-q", "-b", "feature");
  mkdirSync(path.join(dir, "sub"), { recursive: true });
  mkdirSync(path.join(dir, "docs"), { recursive: true });
  writeFileSync(path.join(dir, ".gitattributes"), "docs/auto.txt linguist-generated=true\n");
  writeFileSync(path.join(dir, "app.go"), "package app\n// 1\n// 2\n");
  git("mv", "old.go", "sub/renamed.go");
  writeFileSync(path.join(dir, "sub", "go.sum"), "a\nb\nc\n");
  writeFileSync(path.join(dir, "sub", "api.pb.go"), "x\ny\n");
  writeFileSync(path.join(dir, "docs", "auto.txt"), "gen1\ngen2\n");
  git("add", ".");
  git("commit", "-q", "-m", "feature");
  const featSha = git("rev-parse", "HEAD");

  git("checkout", "-q", "main");
  writeFileSync(path.join(dir, "main-only.txt"), "m1\nm2\nm3\n");
  git("add", ".");
  git("commit", "-q", "-m", "main advances");
  git("update-ref", "refs/remotes/origin/main", "HEAD");
  return { dir, git, baseSha, featSha };
}

test("3ドット比較で生成ファイルを除外し --head の .gitattributes と --base <sha> を使う", () => {
  const { dir, baseSha, featSha } = makeTempRepo();
  try {
    writeFileSync(path.join(dir, ".gitattributes"), "app.go linguist-generated=true\n");

    const byBranch = computeGitDiffStat({ base: "main", head: featSha, cwd: dir });
    assert.deepEqual(
      { added: byBranch.added, deleted: byBranch.deleted, total: byBranch.total },
      { added: 3, deleted: 0, total: 3 }
    );
    assert.deepEqual(byBranch.excluded.sort(), ["docs/auto.txt", "sub/api.pb.go", "sub/go.sum"]);

    const byFullSha = computeGitDiffStat({ base: baseSha, head: featSha, cwd: dir });
    const byShortSha = computeGitDiffStat({ base: baseSha.slice(0, 7), head: featSha, cwd: dir });
    mkdirSync(path.join(dir, "sub"), { recursive: true });
    const fromSubdir = computeGitDiffStat({ base: "main", head: featSha, cwd: path.join(dir, "sub") });
    assert.equal(byFullSha.total, 3);
    assert.equal(byShortSha.total, 3);
    assert.deepEqual(fromSubdir.excluded.sort(), ["docs/auto.txt", "sub/api.pb.go", "sub/go.sum"]);

    assert.throws(() => computeGitDiffStat({ base: "no-such-ref", head: featSha, cwd: dir }), /見つかりません/);
    assert.throws(() => computeGitDiffStat({ base: "main", head: "no-such-head", cwd: dir }), /見つかりません/);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test("origin/HEAD があるリポジトリでも HEAD 系や @ を origin/HEAD へ誤解決しない", () => {
  const { dir, git } = makeTempRepo();
  try {
    git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main");
    git("checkout", "-q", "feature");
    writeFileSync(path.join(dir, "extra.txt"), "e1\n");
    git("add", "extra.txt");
    git("commit", "-q", "-m", "second feature commit");
    for (const ref of ["HEAD", "HEAD~1", "HEAD^", "HEAD@{0}", "@", "@~1", "origin/HEAD"]) {
      assert.equal(resolveBaseRef(ref, dir), ref);
    }
    assert.equal(resolveBaseRef("main", dir), "origin/main");
    for (const [base, expected] of [
      ["HEAD", 0],
      ["HEAD~1", 1],
      ["HEAD^", 1],
    ]) {
      assert.equal(computeGitDiffStat({ base, cwd: dir }).total, expected, base);
    }
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});
