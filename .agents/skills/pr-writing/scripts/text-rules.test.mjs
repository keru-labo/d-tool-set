import assert from "node:assert/strict";
import test from "node:test";
import { findJargon, isPlaceholderOnly, validatePrTitle } from "./text-rules.mjs";

test("PR タイトル規約の適合・scope 仕様・プレースホルダ禁止を判定する", () => {
  const validTitles = [
    "fix(ci): ジェネレータを main 側のコードで実行する",
    "docs(agents): PR の書き方スキルを追加する",
    "test(pr-writing): パーサの境界条件を検証する",
    "feat(tools/transcribe): 音声ファイルを文字起こしする",
    "chore(v1.0_a): 依存設定を更新する",
    "fix(ci): TODO コメントを削除して整理する",
    "fix(ci): a < b の境界条件を修正する",
  ];
  for (const title of validTitles) {
    assert.deepEqual(validatePrTitle(title), [], title);
  }

  const invalidTitles = [
    "transcribe: スコープ無しタイトル",
    "update(ci): 未許可タイプを使う",
    "fix(CI): 大文字のスコープを使う",
    "fix(-ci): ハイフン始まりのスコープを使う",
    "fix(ci!): 記号を含むスコープを使う",
    "fix(): 空のスコープを使う",
    "fix(ci): high-1 を修正する",
    "fix(ci): 独立再検査の指摘を直す",
    "fix(ci): #123",
    "fix(ci): ISSUE-42",
    "fix(ci): TODO",
    "fix(ci): WIP",
    "fix(ci): <変更内容>",
    "fix(ci): 未記入",
    "fix(ci): https://github.com/keru-labo/d-tool-set/issues/1",
    "fix(ci): <!-- メモ -->",
    "fix(ci): ---",
    "fix(ci): 1行目\n2行目",
  ];
  for (const title of invalidTitles) {
    assert.ok(validatePrTitle(title).length > 0, title);
  }
});

test("プレースホルダ判定と指摘コード検出の境界条件を検証する", () => {
  const placeholderInputs = [
    "<!-- ここに目的を書く -->",
    "<!-- 未閉鎖コメント",
    "<これが無いと何が起きて困るか>",
    "TODO",
    "[TBD] 目的はあとで書く",
    "未記入",
    "特になし",
    "https://github.com/keru-labo/d-tool-set/issues/1",
    "- ISSUE-42",
    "[PR #123](https://github.com/keru-labo/d-tool-set/pull/123)",
  ];
  for (const input of placeholderInputs) {
    assert.equal(isPlaceholderOnly(input), true, input);
  }

  const realInputs = [
    "<!-- メモ -->\n終了時刻を省略したとき再生時間を読めるようにします。",
    "`--base <ref>` が SHA で失敗するため修正します。",
    "a < b かつ c > d で落ちる不具合を直します。",
    "TODO コメントを削除して整理します。",
    "なし扱いになる不具合を修正します。",
    "誤字を直します。",
  ];
  for (const input of realInputs) {
    assert.equal(isPlaceholderOnly(input), false, input);
  }

  for (const token of ["high-1", "HIGH-2", "medium-3", "Low-4", "critical-9", "独立再検査"]) {
    assert.deepEqual(findJargon(`${token} に対応した。`), [token]);
  }
});

test("findJargon は URL とインラインコードを除外しつつ通常文とリンク本文の指摘コードは検出する", () => {
  const allowed = [
    "詳細は https://github.com/keru-labo/d-tool-set/tree/fix/high-1 を参照",
    "[変更内容](https://github.com/keru-labo/d-tool-set/tree/fix/low-2)",
    "https://en.wikipedia.org/wiki/Foo_(medium-3)",
    "https://en.wikipedia.org/wiki/Murphy's_law#high-1",
    "http://[::1]:8080/high-1",
    "ブランチ `fix/high-1` を削除した",
    "コマンド ``git branch -D `low-4` `` を実行した",
    "``fix/```high-1``",
    "[`fix/critical-1`](https://example.com/high-2)",
    "`high-1.md` と `https://example.com/high-1`",
    "`git branch\n-D fix/high-1`",
    "`cmd\n| grep fix/high-1`",
    "- コマンド `git branch -D\n  fix/high-1` を実行した",
    "> コマンド `git branch -D\n> fix/high-1` を実行した",
    "エスケープされた \\` の後に `fix/high-1` を削除した",
    "\\\\`fix/high-1`",
    "\\``fix/high-1`",
    "| `fix/high-1\\|bar` | ok |",
  ];
  for (const input of allowed) {
    assert.deepEqual(findJargon(input), [], input);
  }
  assert.deepEqual(validatePrTitle("chore(git): `fix/high-1` ブランチを削除する"), []);

  const detected = [
    ["https://example.com/high-1。独立再検査を直す", "独立再検査"],
    ["[high-1 を直す](https://example.com/low-2)", "high-1"],
    ["(https://example.com/low-2) high-1 を直す", "high-1"],
    ["参照先https://example.com/foo[High-1の修正](https://example.com/bar)", "High-1"],
    ["[https://example.com/a][high-1]", "high-1"],
    ["[https://example.com/foo](high-1)", "high-1"],
    ["`fix/high-1 を直す", "high-1"],
    ["`foo` medium-3 `bar`", "medium-3"],
    ['[説明](https://example.com/low-2 "high-1")', "high-1"],
    ["バッククォート (\\`) の処理で High-1 を直し、別の (\\`) も直した", "High-1"],
    ["`\\` High-1", "High-1"],
  ];
  for (const [input, expected] of detected) {
    assert.deepEqual(findJargon(input), [expected], input);
  }
});

test("findJargon はバッククォートで囲った単体の指摘コードを検出する", () => {
  const cases = [
    ["`High-1`", "High-1"],
    ["`high-1`", "high-1"],
    ["``High-1``", "High-1"],
    ["` High-1 `", "High-1"],
    ["`独立再検査`", "独立再検査"],
    ["foo`High-1`bar", "High-1"],
    ["[`High-1`](https://example.com/low-2)", "High-1"],
  ];
  for (const [input, expected] of cases) {
    assert.deepEqual(findJargon(input), [expected], input);
  }
  assert.ok(validatePrTitle("fix(ci): `High-1` を修正する").some((e) => e.includes("High-1")));
});

test("findJargon は未閉鎖バッククォートの走査をブロック境界で打ち切る", () => {
  for (const input of [
    "- `foo\n- High-1 と `fix/low-2` を修正した",
    "- `foo の説明\n- High-1 を修正した\n- `bar` の説明",
    "- `foo\n  - High-1 と `fix/low-2`",
    "> - `foo\n> - High-1 と `fix/low-2`",
    "1. `foo\n2. High-1 と `fix/low-2`",
    "1) `foo\n  2) High-1 と `fix/low-2`",
    "### `foo\nHigh-1 と `fix/low-2` を修正した",
    "| 1 | `foo |\n| 2 | High-1 と `fix/low-2` |",
    "| `foo | High-1 | `fix/low-2` |",
    "| `foo\\\\| High-1 | `fix/low-2` |",
    "||\nHigh-1",
    "`foo\n```js\nconst x = 1;\n```\nHigh-1 と `fix/low-2`",
    ...["   \n", "# ", "###### ", "> ", "---\n", "***\n", "___\n"].map(
      (b) => `\`foo\n${b}High-1 と \`fix/low-2\``
    ),
  ]) {
    assert.deepEqual(findJargon(input), ["High-1"], input);
  }
});
