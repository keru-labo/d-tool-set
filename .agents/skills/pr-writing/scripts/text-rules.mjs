const TITLE_RE = /^(feat|fix|test|refactor|docs|chore)\(([a-z0-9][a-z0-9._/-]*)\):\s+(.+)$/;
const TICKET_ONLY_RE = /^(?:#\d+|[a-z]+-\d+|pr\s*#?\d+)[\s。、,.!?]*$/i;
const JARGON_RE = /\b(?:critical|high|medium|low)-\d+\b|独立再検査/gi;
const STANDALONE_JARGON_RE = new RegExp(`^(?:${JARGON_RE.source})$`, "i");
const URL_CHAR = String.raw`[A-Za-z0-9\-._~:/?#@!$&'*+,;=%]`;
const URL_RE = new RegExp(
  String.raw`https?:\/\/(?:\[[0-9a-f:.]+\])?(?:${URL_CHAR}|\(${URL_CHAR}*\))+`,
  "gi"
);
const INLINE_CODE_RE = /\\[\\`]|(`+)(?!`)([\s\S]*?)(?<!`)\1(?!`)|`+/g;
const QUOTE_PREFIX_RE = /^(?: {0,3}>[ \t]?)+/;
const TABLE_ROW_RE = /^[ \t]*\|.*\|[ \t]*$/;
const TABLE_CELL_RE = /(?:\\.?|[^|\\])+/g;
const SINGLE_LINE_BLOCK_RE = new RegExp(
  [String.raw`^ {0,3}#{1,6}(?:[ \t]|$)`, "^ {0,3}(?:~{3,}|`{3,}[^`]*$)"].join("|")
);
const BLOCK_START_RE = new RegExp(
  [
    String.raw`^[ \t]*$`,
    String.raw`^[ \t]*[-*+](?:[ \t]|$)`,
    String.raw`^[ \t]*\d{1,9}[.)](?:[ \t]|$)`,
    String.raw`^ {0,3}([-*_])(?:[ \t]*\1){2,}[ \t]*$`,
  ].join("|")
);

const TAG_OR_URL_RE = new RegExp(
  [
    String.raw`<\/?[A-Za-z][A-Za-z0-9-]*(?:\s[^>\n]*)?\/?>`,
    String.raw`(?<![\p{L}\p{N}][ \t]*)<[^<>\n]+>(?![ \t]*[\p{L}\p{N}])`,
    String.raw`https?:\/\/\S+`,
  ].join("|"),
  "gu"
);

const PLACEHOLDER_TOKEN_RE = new RegExp(
  `^(?:${[
    "todo",
    "tbd",
    "tba",
    "wip",
    "fixme",
    "xxx",
    "na",
    "none",
    "placeholder",
    "dummy",
    "(?:未記入|未定|未入力|書きかけ|なし|特になし|該当なし|省略)(?:です)?",
    "(?:(?:理由|目的)[をは])?(?:あとで|後で)(?:(?:理由|目的)[をは])?(?:書く|書きます|記入|追記)(?:する|します)?",
  ].join("|")})$`,
  "i"
);

function sanitizeForJargon(text) {
  const blocks = [];
  let prevDepth = -1;
  let prevSingleLine = false;
  for (const line of text.replace(/\r\n?/g, "\n").split("\n")) {
    const quote = line.match(QUOTE_PREFIX_RE)?.[0] ?? "";
    const quoteDepth = (quote.match(/>/g) ?? []).length;
    const content = line.slice(quote.length);
    const isTableRow = TABLE_ROW_RE.test(content);
    const isSingleLine = isTableRow || SINGLE_LINE_BLOCK_RE.test(content);
    if (isTableRow) {
      blocks.push(...(content.match(TABLE_CELL_RE) ?? []));
    } else if (
      quoteDepth !== prevDepth ||
      isSingleLine ||
      prevSingleLine ||
      BLOCK_START_RE.test(content)
    ) {
      blocks.push(content);
    } else {
      blocks[blocks.length - 1] += `\n${content}`;
    }
    prevDepth = quoteDepth;
    prevSingleLine = isSingleLine;
  }
  return blocks
    .map((block) =>
      block.replace(INLINE_CODE_RE, (match, ticks, inner) => {
        if (!ticks) return match;
        const trimmed = inner.trim();
        return STANDALONE_JARGON_RE.test(trimmed) ? ` ${trimmed} ` : " ";
      })
    )
    .join("\n")
    .replace(URL_RE, " ");
}

export function findJargon(text) {
  return [...new Set(sanitizeForJargon(text).match(JARGON_RE) ?? [])];
}

export function stripMarkup(text) {
  return text
    .replace(/`[^`\n]+`|<!--[\s\S]*?(?:-->|$)/g, (m) => (m[0] === "`" ? m : " "))
    .replace(/\[([^\]\n]+)\]\(https?:\/\/[^)\s]+\)/g, "$1")
    .replace(TAG_OR_URL_RE, " ");
}

export function isPlaceholderOnly(text) {
  const core = stripMarkup(text)
    .trim()
    .replace(/^[-*•>\s[(（【]+|[\s\])）】。、,.!?]+$/g, "");
  if (!core || TICKET_ONLY_RE.test(core) || !/\p{L}/u.test(core)) {
    return true;
  }
  return core
    .replace(/\bn\/a\b/gi, "na")
    .split(/[^\p{L}\p{N}]+/u)
    .filter(Boolean)
    .every((token) => PLACEHOLDER_TOKEN_RE.test(token));
}

export function validatePrTitle(title) {
  const trimmed = typeof title === "string" ? title.trim() : "";
  if (!trimmed || /[\r\n]/.test(title)) {
    return ["PR タイトルは 1 行の文字列で指定してください。"];
  }
  const errors = [];
  const match = trimmed.match(TITLE_RE);
  if (!match) {
    errors.push(
      'PR タイトルが "<type>(<scope>): <変更内容>" 形式になっていません（scope は英小文字・数字始まり）。'
    );
  }
  const jargon = findJargon(trimmed);
  if (jargon.length > 0) {
    errors.push(`PR タイトルに内部用語・指摘コード（${jargon.join(", ")}）が含まれています。`);
  }
  const subject = match ? match[3].trim() : trimmed;
  if (TICKET_ONLY_RE.test(subject)) {
    errors.push("PR タイトルをチケット番号だけで済ませず、変更内容を平たい言葉で書いてください。");
  } else if (isPlaceholderOnly(subject)) {
    errors.push("PR タイトルの変更内容にプレースホルダや記号以外の実質的な説明がありません。");
  }
  return errors;
}
