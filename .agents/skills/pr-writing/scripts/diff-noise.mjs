const BOUNDARY = String.raw`(?=$|[\s、,。.(（)）;；/])`;
const SEG = String.raw`[^\s,、。()（）:：|` + "`" + String.raw`/\u3040-\u309F]`;
const FILE_TOKEN = [
  "`?(?:",
  String.raw`[A-Za-z0-9_.-]+(?:\/[A-Za-z0-9_.-]+)+`,
  "|",
  String.raw`(?:${SEG}+\/)*${SEG}+\.[A-Za-z][A-Za-z0-9_.-]*`,
  ")`?",
].join("");
const PAREN_COUNT = String.raw`(?:\s*[（(][^）)\n\u3040-\u309F]*行[^）)\n\u3040-\u309F]*[）)])?`;
const FILE_ITEM = `${FILE_TOKEN}${PAREN_COUNT}`;
const FILE_SEP = String.raw`(?:\s*[,、]\s*|\s+(?:[/と]\s+)?)`;
const FILE_LIST = `(?:${FILE_ITEM}(?:${FILE_SEP}${FILE_ITEM})*|なし|該当なし)`;
const FILE_ONLY_RE = new RegExp(`^${FILE_TOKEN}$`);
const FILE_TOKEN_RE = new RegExp(FILE_TOKEN, "g");

const STAT_HEADER_RE = new RegExp(
  "^(?:[-:]+|ファイル|file|path|追加|削除|変更|合計|計|行数|additions?|deletions?|total|lines?)$",
  "i"
);
const COUNT_RE = /[+-]\s*[\d,]+|[\d,]+\s*(?:行|lines?)/i;
const COUNT_STRIP_RE = new RegExp(
  [
    String.raw`[+-]\s*[\d,]+\s*(?:行|lines?)?`,
    String.raw`\b[\d,]+\s*lines?\b`,
    String.raw`(?:合計|計)?\s*[\d,]+\s*行`,
  ].join("|"),
  "gi"
);

const CLI_CMD = String.raw`(?:git\s+diff|(?:node\s+\S*)?check-pr\.mjs)`;
const CLI_ARG = String.raw`(?:--?[A-Za-z0-9-]+(?:\s+[A-Za-z0-9_./:@=~^+-]+)?|[A-Za-z0-9_./-]+\.\.\.?[A-Za-z0-9_./-]+)`;
const DIFF_NOISE_PATTERNS = [
  new RegExp("`" + CLI_CMD + "[^`\\n]*`", "gi"),
  new RegExp(String.raw`(?:^|[\s（(。、])${CLI_CMD}(?:\s+${CLI_ARG})+`, "gi"),
  /\b[A-Za-z0-9_./-]+\.\.\.?[A-Za-z0-9_./-]+\b/g,
  /\b\d+\s+files?\s+changed(?:,\s*\d+\s+(?:insertions?|deletions?)\([+-]\))*/gi,
  new RegExp(
    String.raw`(?:生成|対象|変更|除外)ファイル(?:一覧)?[をは]?(?:除外(?:済み|対象)?)?\s*[:：]\s*${FILE_LIST}`,
    "g"
  ),
  new RegExp(
    String.raw`生成ファイル(?:[はの]?\s*${FILE_LIST})?\s*[をは]?(?:除外(?:済み)?|含まない|対象外|なし)(?:です)?${BOUNDARY}`,
    "g"
  ),
  new RegExp(
    String.raw`\+\s*[\d,]+\s*\/\s*-\s*[\d,]+|(?:追加|削除|変更|合計|計)\s*[:：]?\s*[\d,]+\s*行${BOUNDARY}`,
    "gi"
  ),
  /(?:additions?|deletions?|total)\s*[:：]?\s*[\d,]+(?:\s*lines?)?|\b[\d,]+\s*(?:additions?|deletions?|insertions?)\b/gi,
  new RegExp(String.raw`テスト(?:ファイル)?を?(?:含(?:む|み|みます)|込み)(?:です)?${BOUNDARY}`, "g"),
  new RegExp(String.raw`(?:対象|変更|全)?\s*[\d,]+\s*ファイル(?:変更)?(?:です)?${BOUNDARY}`, "g"),
  new RegExp(String.raw`で?(?:計測|集計|算出)(?:済み)?(?:です)?${BOUNDARY}`, "g"),
];

function isStatCell(cell) {
  if (!cell || STAT_HEADER_RE.test(cell) || /^[\d,+/\-\s]+$/.test(cell) || FILE_ONLY_RE.test(cell)) {
    return true;
  }
  return COUNT_RE.test(cell) && !/\p{L}/u.test(cell.replace(COUNT_STRIP_RE, ""));
}

function isStatOnlyLine(line) {
  const trimmed = line.trim();
  if (!trimmed) {
    return false;
  }
  if (/^\S[^\n|]*\|[ \t]*(?:\d+[ \t]*[+-]*|Bin\b.*)$/.test(trimmed)) {
    return true;
  }
  if (/^(?:\d+|-)\t(?:\d+|-)\t.+$/.test(trimmed)) {
    return true;
  }
  if (/^\|.*\|$/.test(trimmed)) {
    const cells = trimmed.slice(1, -1).split("|").map((c) => c.trim());
    return cells.every(isStatCell);
  }
  const stripped = trimmed.replace(/^(?:[-*]|\d+\.)\s+/, "").replace(/[。.]$/, "");
  const withoutFile = stripped
    .replace(FILE_TOKEN_RE, "")
    .replace(/^`?[A-Za-z0-9_.-]+`?(?=\s*[:：(（])/, "");
  if (!COUNT_RE.test(stripped) || withoutFile === stripped) {
    return false;
  }
  return !/\p{L}/u.test(withoutFile.replace(COUNT_STRIP_RE, ""));
}

export function stripStatLines(text) {
  return text.split("\n").filter((line) => !isStatOnlyLine(line)).join("\n");
}

export function stripDiffNoise(text) {
  return DIFF_NOISE_PATTERNS.reduce((acc, re) => acc.replace(re, " "), text);
}
