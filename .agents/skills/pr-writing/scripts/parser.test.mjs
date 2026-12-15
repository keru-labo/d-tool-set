import assert from "node:assert/strict";
import test from "node:test";
import { parseSections } from "./parser.mjs";

test("インライン3連バッククォートとネストフェンスを誤って開閉しない", () => {
  const body = [
    "## なんのため",
    "```inline``` の動作を確認する。",
    "````markdown",
    "```markdown",
    "## Why",
    "```",
    "````",
    "~~~",
    "```",
    "## 目的",
    "~~~",
    "## 検証",
    "```bash",
    "echo ok",
    "```",
    "",
  ].join("\n");
  const parsed = parseSections(body);
  assert.deepEqual(
    parsed.headings.map((h) => h.title),
    ["なんのため", "検証"]
  );
  assert.match(parsed.headings[0].content, /```inline```/);
  assert.equal(parsed.headings[1].hasFencedContent, true);
  assert.equal(parsed.headings[1].hasAnyContent, true);
  assert.equal(parsed.textOutsideFences.includes("## Why"), false);
  assert.equal(parsed.textOutsideFences.includes("## 目的"), false);
  assert.equal(parsed.unclosedFenceLine, null);
});

test("セクション内 --- を保持しつつ末尾のスタックフッタだけを除く", () => {
  const body = [
    "## 差分サイズ",
    "+120 / -5（計 125 行）。",
    "---",
    "分割できない理由。",
    "## 検証",
    "- テスト1",
    "---",
    "- テスト2",
    "---",
    "次に見る PR → [#97](https://github.com/keru-labo/d-tool-set/pull/97)",
    "",
  ].join("\n");
  const parsed = parseSections(body);
  assert.match(parsed.headings[0].content, /分割できない理由/);
  assert.match(parsed.headings[1].content, /テスト2/);
  assert.equal(parsed.headings[1].content.includes("次に見る PR"), false);

  const emptyLast = parseSections("## 検証\n---\nスタック先端の PR です。\n");
  assert.equal(emptyLast.headings[0].hasAnyContent, false);
});

test("フェンス外の H1 と H3 見出しおよび冒頭コンテンツを検出する", () => {
  const body = [
    "# 概要",
    "## なんのため",
    "### Why ##",
    "```",
    "# Ignored",
    "### Ignored",
    "```",
    "",
  ].join("\n");
  const parsed = parseSections(body);
  assert.deepEqual(
    parsed.otherHeadings.map((h) => [h.level, h.title]),
    [
      [1, "概要"],
      [3, "Why"],
    ]
  );
  assert.equal(parseSections("\n\n## なんのため\n本文\n").hasLeadingContent, false);
  assert.equal(parseSections("前置きテキスト\n\n## なんのため\n本文\n").hasLeadingContent, true);
  assert.equal(parseSections("```\ncode\n```\n## なんのため\n本文\n").hasLeadingContent, true);
  assert.equal(parseSections("### 補足\n## なんのため\n本文\n").hasLeadingContent, true);
});

test("未閉鎖のコードフェンスは開始行番号を返す", () => {
  const unclosedBacktick = ["## 検証", "```bash", "node --test", ""].join("\n");
  assert.equal(parseSections(unclosedBacktick).unclosedFenceLine, 2);

  const unclosedTilde = ["## 検証", "実行例:", "~~~txt", "ok", ""].join("\n");
  assert.equal(parseSections(unclosedTilde).unclosedFenceLine, 3);

  const shorterClose = ["## 検証", "````markdown", "```", "still open", ""].join("\n");
  assert.equal(parseSections(shorterClose).unclosedFenceLine, 2);
});
