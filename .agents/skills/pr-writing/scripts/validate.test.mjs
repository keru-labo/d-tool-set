import assert from "node:assert/strict";
import test from "node:test";
import { validatePrBody } from "./validate.mjs";

function makeBody(
  diff = "+42 / -3（計 45 行）。",
  extra = "",
  why = "終了時刻を省略したとき再生時間を読めるようにします。"
) {
  return [
    `## なんのため\n\n${why}`,
    "## 何を変えたか\n\n- WAV ヘッダから再生時間を取得する処理を追加した。",
    `## 差分サイズ\n\n${diff}`,
    `## 検証\n\n- \`go test ./...\` が全件通過した。${extra}`,
  ].join("\n\n");
}

test("正当な本文（見てほしい点・インライン3連バッククォート・ネストフェンス・セクション内---・正当なH3）は通過する", () => {
  const diffStat = { added: 42, deleted: 3, total: 45, excluded: [] };
  assert.deepEqual(validatePrBody(makeBody(), diffStat), []);
  assert.deepEqual(validatePrBody(`\n\n${makeBody("+42 / -3 (計 45 行)")}`, diffStat), []);

  const extra = [
    "",
    "## 見てほしい点",
    "",
    "### 境界条件の確認",
    "",
    "```inline``` の扱いです。",
    "ブランチ `fix/high-1` と [参照](https://github.com/keru-labo/d-tool-set/tree/fix/low-2) は許可されます。",
    "",
    "````markdown",
    "```markdown",
    "## Why",
    "high-1",
    "```",
    "````",
    "",
    "---",
    "スタック先端の PR です。",
    "",
  ].join("\n");
  const rich = makeBody("+42 / -3（計 45 行）。\n\n---\n\n補足メモ。", extra);
  assert.deepEqual(validatePrBody(rich, diffStat), []);
});

test("冒頭テキスト・コードフェンス・H3 と未閉鎖フェンスを検出する", () => {
  for (const prefix of ["前置きテキスト", "```\ncode\n```", "### 補足"]) {
    const errors = validatePrBody(`${prefix}\n\n${makeBody()}`);
    assert.ok(errors.some((e) => e.includes("より前のテキスト")), prefix);
  }

  const unclosedVerify = makeBody().replace("- `go test ./...` が全件通過した。", "```bash\nnode --test");
  assert.ok(validatePrBody(unclosedVerify).some((e) => e.includes("閉じられていません")));

  const unclosedTilde = makeBody("+42 / -3（計 45 行）。", "\n## 見てほしい点\n\n確認点です。\n~~~txt\nlog");
  assert.ok(validatePrBody(unclosedTilde).some((e) => e.includes("閉じられていません")));
});

test("プレースホルダ・フェンスのみの本文・指摘コード・他テンプレート見出しを検出する", () => {
  const fenceOnlyWhy = makeBody("+42 / -3（計 45 行）。", "", "```txt\nerror\n```");
  assert.ok(validatePrBody(fenceOnlyWhy).some((e) => e.includes("なんのため")));

  const badChanged = makeBody().replace(
    "- WAV ヘッダから再生時間を取得する処理を追加した。",
    "```diff\n+export const x = 1;\n```"
  );
  assert.ok(validatePrBody(badChanged).some((e) => e.includes("何を変えたか")));
  const placeholderChanged = makeBody().replace(
    "- WAV ヘッダから再生時間を取得する処理を追加した。",
    "- <要点だけ 1〜5 項目>"
  );
  assert.ok(validatePrBody(placeholderChanged).some((e) => e.includes("何を変えたか")));

  const fenceOnlyNotes = makeBody("+42 / -3（計 45 行）。", "\n## 見てほしい点\n\n```js\nfoo()\n```\n");
  assert.ok(validatePrBody(fenceOnlyNotes).some((e) => e.includes("見てほしい点")));
  const emptyNotes = makeBody("+42 / -3（計 45 行）。", "\n## 見てほしい点\n\n特になし\n");
  assert.ok(validatePrBody(emptyNotes).some((e) => e.includes("見てほしい点")));

  const fenceOnlyVerify = makeBody().replace(
    "- `go test ./...` が全件通過した。",
    "<!-- ok -->\n```bash\nnode --test\n```"
  );
  assert.deepEqual(validatePrBody(fenceOnlyVerify), []);

  const bodyWithForbidden = `# 概要\n\n${makeBody(
    "+42 / -3（計 45 行）。",
    "\n### Why\n\n理由。\n\n### 目的\n\nhigh-1 に対応した。\n"
  )}`;
  const errs = validatePrBody(bodyWithForbidden);
  assert.ok(errs.some((e) => e.includes("# 概要")));
  assert.ok(errs.some((e) => e.includes("### Why")));
  assert.ok(errs.some((e) => e.includes("### 目的")));
  assert.ok(errs.some((e) => e.includes("high-1")));

  const beforeFenceBody = makeBody(
    "+42 / -3（計 45 行）。",
    "",
    "`foo\n```js\nconst x = 1;\n```\nHigh-1 と `fix/low-2` を修正した。"
  );
  const beforeFenceErrs = validatePrBody(beforeFenceBody);
  assert.ok(beforeFenceErrs.some((e) => e.includes("High-1")));
  assert.equal(beforeFenceErrs.some((e) => e.includes("low-2")), false);
});
