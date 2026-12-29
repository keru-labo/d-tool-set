import { stripDiffNoise, stripStatLines } from "./diff-noise.mjs";
import { isPlaceholderOnly, stripMarkup } from "./text-rules.mjs";

const DIFF_PAIR_RE = /\+\s*([\d,]+)\s*\/\s*-\s*([\d,]+)/;
const DECLARED_TOTAL_RE = /[（(]\s*計\s*([\d,]+)\s*行(?=[^）)\n]*[）)])/;
const PAIR_WITH_TOTAL_RE = new RegExp(`${DIFF_PAIR_RE.source}\\s*${DECLARED_TOTAL_RE.source}`);

export function parseDiffLineCounts(sectionText) {
  const clean = stripMarkup(sectionText);
  const summary = stripStatLines(clean);
  const matchSummary = (re) => summary.match(re) ?? clean.match(re);
  const pair = matchSummary(PAIR_WITH_TOTAL_RE);
  const counts = pair ?? matchSummary(DIFF_PAIR_RE);
  if (!counts) {
    return null;
  }

  const toInt = (s) => Number.parseInt(s.replaceAll(",", ""), 10);
  const totalStr = pair?.[3] ?? matchSummary(DECLARED_TOTAL_RE)?.[1];
  const remainder = stripDiffNoise(summary);
  const reasonLength = isPlaceholderOnly(remainder) ? 0 : (remainder.match(/\p{L}/gu) ?? []).length;

  return {
    added: toInt(counts[1]),
    deleted: toInt(counts[2]),
    declaredTotal: totalStr ? toInt(totalStr) : null,
    reasonLength,
  };
}

export function validateDiffSize(sectionContent, diffStat = null) {
  const parsed = parseDiffLineCounts(sectionContent);
  if (!parsed) {
    return ["`## 差分サイズ` に `+<追加> / -<削除>` 形式の行数記載がありません。"];
  }

  const errors = [];
  const sum = parsed.added + parsed.deleted;
  if (parsed.declaredTotal === null) {
    errors.push("`## 差分サイズ` に `（計 <合計> 行）` 形式の合計行数記載がありません。");
  } else if (parsed.declaredTotal !== sum) {
    errors.push(
      `## 差分サイズ の合計行数（${parsed.declaredTotal}）が +${parsed.added} / -${parsed.deleted} の和（${sum}）と一致しません。`
    );
  }
  if (diffStat && (parsed.added !== diffStat.added || parsed.deleted !== diffStat.deleted)) {
    errors.push(
      `## 差分サイズ（+${parsed.added} / -${parsed.deleted}、計 ${sum} 行）が` +
        `実測値（+${diffStat.added} / -${diffStat.deleted}、計 ${diffStat.total} 行）と一致しません。`
    );
  }
  const total = diffStat?.total ?? sum;
  if (total > 100 && parsed.reasonLength < 8) {
    errors.push(
      `差分が 100 行を超えています（計 ${total} 行）が、## 差分サイズ に分割できない理由が書かれていません。`
    );
  }
  return errors;
}
