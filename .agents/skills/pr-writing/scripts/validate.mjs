import { validateDiffSize } from "./diff-size.mjs";
import { parseSections } from "./parser.mjs";
import { findJargon, isPlaceholderOnly } from "./text-rules.mjs";

export const REQUIRED_HEADINGS = ["なんのため", "何を変えたか", "差分サイズ", "検証"];
export const ALLOWED_HEADINGS = [...REQUIRED_HEADINGS, "見てほしい点"];
const ALLOW_FENCE_ONLY_HEADINGS = new Set(["検証"]);

const FORBIDDEN_SUBHEADINGS = new Set([
  "why", "what changed", "what", "scope", "tradeoffs", "trade-offs",
  "blast radius", "verification", "summary", "test plan", "changes",
  "background", "context", "motivation", "overview",
  "目的", "背景", "変更点", "変更内容", "テスト", "確認事項", "スタックの位置",
  ...ALLOWED_HEADINGS,
]);

function checkOtherHeadings(otherHeadings, errors) {
  for (const h of otherHeadings) {
    if (h.level === 1) {
      errors.push(`H1 見出し "# ${h.title}" は使えません。見出しは "## " を使ってください。`);
    } else if (FORBIDDEN_SUBHEADINGS.has(h.title.toLowerCase())) {
      errors.push(
        `禁止または他テンプレートの見出し "${"#".repeat(h.level)} ${h.title}" が含まれています。`
      );
    }
  }
}

function checkHeadings(headings, errors) {
  const seen = new Set();
  for (const h of headings) {
    if (seen.has(h.title)) {
      errors.push(`見出し "## ${h.title}" が重複しています。`);
    }
    seen.add(h.title);
    if (!ALLOWED_HEADINGS.includes(h.title)) {
      errors.push(`禁止または未定義の見出し "## ${h.title}" が含まれています。`);
    }
    if (!h.hasAnyContent) {
      errors.push(`見出し "## ${h.title}" の本文が空です。`);
    } else if (
      h.title !== "差分サイズ" &&
      (!ALLOW_FENCE_ONLY_HEADINGS.has(h.title) || !h.hasFencedContent) &&
      isPlaceholderOnly(h.content)
    ) {
      errors.push(`見出し "## ${h.title}" にプレースホルダやコメント以外の内容がありません。`);
    }
  }
  for (const req of REQUIRED_HEADINGS) {
    if (!seen.has(req)) {
      errors.push(`必須見出し "## ${req}" がありません。`);
    }
  }
  const order = headings.map((h) => ALLOWED_HEADINGS.indexOf(h.title)).filter((i) => i >= 0);
  if (order.some((idx, i) => i > 0 && idx < order[i - 1])) {
    errors.push(
      `見出しの順序がテンプレートと異なります（期待順: ${ALLOWED_HEADINGS.join(" → ")}）。`
    );
  }
}

export function validatePrBody(body, diffStat = null) {
  const errors = [];
  const { headings, otherHeadings, hasLeadingContent, textOutsideFences, unclosedFenceLine } =
    parseSections(body);

  if (unclosedFenceLine !== null) {
    errors.push(`コードフェンス（${unclosedFenceLine} 行目）が閉じられていません。`);
  }
  checkOtherHeadings(otherHeadings, errors);
  if (headings.length === 0) {
    return [...errors, "`## ` 見出しがありません。冒頭に `## なんのため` を置いてください。"];
  }
  if (hasLeadingContent) {
    errors.push('冒頭に "## なんのため" より前のテキストは置けません。');
  }
  if (headings[0].title !== "なんのため") {
    errors.push(
      `冒頭の見出しが "## ${headings[0].title}" になっています。"## なんのため" を先頭に置いてください。`
    );
  }
  checkHeadings(headings, errors);

  const jargon = findJargon(textOutsideFences);
  if (jargon.length > 0) {
    errors.push(
      `本文に内部用語・指摘コード（${jargon.join(", ")}）が残っています。平たい言葉に書き換えてください。`
    );
  }
  const diffSection = headings.find((h) => h.title === "差分サイズ");
  if (diffSection?.hasAnyContent) {
    errors.push(...validateDiffSize(diffSection.content, diffStat));
  }
  return errors;
}
