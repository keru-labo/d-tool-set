import assert from "node:assert/strict";
import test from "node:test";
import { validateDiffSize } from "./diff-size.mjs";

test("合計行数の欠落・不一致・実測値との不一致を検出する", () => {
  for (const diff of ["+42 / -3", "+42 / -3 計 45 行", "+42 / -3（計 45 行"]) {
    assert.ok(
      validateDiffSize(diff).some((e) => e.includes("計 <合計> 行")),
      diff
    );
  }
  assert.ok(validateDiffSize("+42 / -3（計 99 行）。").some((e) => e.includes("一致しません")));
  assert.ok(
    validateDiffSize("+42 / -3（計 45 行）。", {
      added: 50,
      deleted: 3,
      total: 53,
      excluded: [],
    }).some((e) => e.includes("一致しません"))
  );
  assert.deepEqual(
    validateDiffSize("+95 / -5（計 100 行）。", {
      added: 95,
      deleted: 5,
      total: 100,
      excluded: [],
    }),
    []
  );
});

test("100行超の理由判定で素通りを防ぎ正当な理由の誤検知を起こさない", () => {
  const stat = { added: 120, deleted: 5, total: 125, excluded: ["go.sum", "a.pb.go"] };
  const base = "+120 / -5（計 125 行）";

  const missingReasonCases = [
    `${base}。`,
    `${base}（生成ファイル除外: go.sum (300行), a.pb.go (+50 / -0、計 50 行)）`,
    `${base}（生成ファイル除外: docs/仕様.pb.go cmd/tool/Makefile api/types_gen.go）`,
    `${base}（生成ファイル go.sum, a.pb.go を除外、対象 5 ファイル、テスト込み）`,
    `${base}。<!-- 理由をあとで書く -->`,
    `${base}。<!-- あとで理由を詳しく書く`,
    `${base}。<100 行超なら分割できない理由>`,
    `${base}。TODO: 理由はあとで書く`,
    `${base}。placeholder`,
    `${base}。テストファイルを含みます。`,
    `${base}。1234567890**********`,
    `${base}。3 files changed, 120 insertions(+), 5 deletions(-)`,
    `${base}。\nsrc/app.mjs | 82 ++++++--\nsrc/app.test.mjs | 43 ++++-`,
    `${base}。\n80\t2\tsrc/app.mjs\n40\t3\tsrc/app.test.mjs`,
    `${base}。\n| ファイル | 追加 | 削除 |\n| --- | --- | --- |\n| src/a.mjs | +80行 | -2行 |`,
    `${base}。\n- src/app.mjs: +80行 / -2行\n- Makefile: +40 / -3\n- +10 / -0 (src/c.mjs)`,
    `${base}。対象ファイル: src/app.mjs, src/app.test.mjs`,
    `${base}（origin/main...HEAD で計測）`,
    `${base}（\`git diff --shortstat origin/main...HEAD\`）`,
    `${base}。check-pr.mjs --stat-only --base main で計測`,
    `${base}。https://github.com/keru-labo/d-tool-set/pull/100`,
  ];
  for (const diff of missingReasonCases) {
    assert.ok(
      validateDiffSize(diff, stat).some((e) => e.includes("100 行を超えています")),
      diff
    );
  }

  const validReasonCases = [
    "+120 / -5（計 125 行、本体と回帰テストを一体で検証するため分割できません）",
    `${base}（生成ファイル除外: go.sum）。本体と回帰テストを一体で検証するため分割できません。`,
    "+120 / -5（計 125 行、生成ファイル除外: go.sum、parser と test が不可分）",
    `${base}。生成ファイル除外: go.sum の判定仕様とテストが一体で分割できません。`,
    `${base}。check-pr.mjs の引数解析と実行部が一体のため分割できません。`,
    `${base}。テストを含むため分割できない。`,
    `${base}。変更 1 ファイルのため分割不可。`,
    `${base}。生成ファイルを除外しても分割不可。`,
    `${base}。a < b かつ c > d のため分割不可。`,
    `${base}。単一関数で分割不可。`,
    `<!-- +10 / -0（計 10 行） -->\n${base}。本体とテストが一体で分割できません。`,
    `- src/a.mjs: +80 / -2（計 82 行）\n- src/b.mjs: +40 / -3（計 43 行）\n${base}。単一モジュールで分割不可。`,
    `${base}。\n\n---\n\n本体と回帰テストを一体で検証するため分割できません。`,
    `${base}。\n本体/テストが一体で分割できません。`,
    `${base}。\n- CI/CDの設定とテストが一体で分割できません。`,
    `${base}。\nsrc/app.mjsのリファクタで関数境界が一体のため分割できません。`,
    `${base}。\n単一ファイルで分割できないため変更対象はvalidate.mjs。`,
    `${base}（本体/テストが一体で分割不可）`,
    "+120 / -5（計 125 行、生成ファイル除外: go.sum、本体/テストが一体で分割不可）",
    `${base}。Cannot split parser.mjs into smaller units.`,
    `${base}。\n| 対象 | 差分 | 理由 |\n| --- | --- | --- |\n| \`parser.mjs\` | +120 / -5 | 125行の構文解析が密結合で分割不可 |`,
  ];
  for (const diff of validReasonCases) {
    assert.deepEqual(validateDiffSize(diff, stat), [], diff);
  }
});
