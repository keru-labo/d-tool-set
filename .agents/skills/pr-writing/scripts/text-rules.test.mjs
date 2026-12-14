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
