import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import test from "node:test";
import { computeGitDiffStat, validatePrBody } from "./check-pr.mjs";

const VALID_BODY = `## なんのため

終了時刻を省略したとき、音声の長さが分からず終了時刻を決められません。WAV ヘッダから再生時間を読めるようにします。

## 何を変えたか

- WAV ファイルから再生時間を読む処理を追加した。

## 差分サイズ

+42 / -3（計 45 行）。

## 検証

- \`go test ./...\` が全件通過した。
`;

test("正しい構成の本文と差分サイズは通過する", () => {
  const errors = validatePrBody(VALID_BODY, { added: 42, deleted: 3, total: 45, excluded: [] });
  assert.deepEqual(errors, []);
});

test("任意の ## 見てほしい点 を含む構成は通過する", () => {
  const body = `${VALID_BODY}\n## 見てほしい点\n\n- 空ファイル時のエラー扱い。\n`;
  assert.deepEqual(validatePrBody(body), []);
});

test("他テンプレート見出しの併記と指摘コード残存を違反として検出する", () => {
  const mixed = `## なんのため

図を作るジェネレータを main 側で動かします。

## Why

独立再検査の High-1 を解消します。

## What changed

- ワークフローを分離した。

## Verification

- テストを実行した。
`;
  const errors = validatePrBody(mixed);
  assert.ok(errors.some((e) => e.includes("## Why")));
  assert.ok(errors.some((e) => e.includes("High-1")));
  assert.ok(errors.some((e) => e.includes("## 差分サイズ")));
});

test("差分サイズ不一致と 100 行超の理由欠落を検出する", () => {
  const over100NoReason = VALID_BODY.replace(
    "+42 / -3（計 45 行）。",
    "+120 / -5（計 125 行）。"
  );
  const errorsNoReason = validatePrBody(over100NoReason, {
    added: 120,
    deleted: 5,
    total: 125,
    excluded: [],
  });
  assert.ok(errorsNoReason.some((e) => e.includes("100 行を超えています")));

  const over100WithReason = VALID_BODY.replace(
    "+42 / -3（計 45 行）。",
    "+120 / -5（計 125 行）。本体と回帰テストを一体で検証するため分割できません。"
  );
  assert.deepEqual(
    validatePrBody(over100WithReason, { added: 120, deleted: 5, total: 125, excluded: [] }),
    []
  );

  const mismatch = validatePrBody(VALID_BODY, { added: 50, deleted: 3, total: 53, excluded: [] });
  assert.ok(mismatch.some((e) => e.includes("一致しません")));
});

test("computeGitDiffStat は 3 ドット比較で生成ファイルを除外して数える", () => {
  const dir = mkdtempSync(path.join(os.tmpdir(), "check-pr-test-"));
  try {
    const git = (...args) => execFileSync("git", args, { cwd: dir, encoding: "utf8" });
    git("init", "-q", "-b", "main");
    git("config", "user.email", "test@example.com");
    git("config", "user.name", "Test");
    writeFileSync(path.join(dir, ".gitattributes"), "docs/auto.txt linguist-generated=true\n");
    writeFileSync(path.join(dir, "app.go"), "package app\n");
    writeFileSync(path.join(dir, "old.go"), "package old\n// keep\n");
    git("add", ".");
    git("commit", "-q", "-m", "init");

    git("checkout", "-q", "-b", "feature");
    mkdirSync(path.join(dir, "sub"), { recursive: true });
    mkdirSync(path.join(dir, "docs"), { recursive: true });
    writeFileSync(path.join(dir, "app.go"), "package app\n// 1\n// 2\n");
    git("mv", "old.go", "sub/renamed.go");
    writeFileSync(path.join(dir, "sub", "go.sum"), "a\nb\nc\nd\n");
    writeFileSync(path.join(dir, "docs", "auto.txt"), "gen1\ngen2\n");
    git("add", ".");
    git("commit", "-q", "-m", "feature commit");

    git("checkout", "-q", "main");
    writeFileSync(path.join(dir, "main-only.txt"), "x\ny\nz\n");
    git("add", ".");
    git("commit", "-q", "-m", "main advances");
    git("update-ref", "refs/remotes/origin/main", "HEAD");
    git("checkout", "-q", "feature");

    const stat = computeGitDiffStat({ base: "main", cwd: dir });
    assert.equal(stat.added, 2);
    assert.equal(stat.deleted, 0);
    assert.equal(stat.total, 2);
    assert.deepEqual(stat.excluded.sort(), ["docs/auto.txt", "sub/go.sum"]);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});
