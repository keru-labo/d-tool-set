import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const REQUIRED_HEADINGS = ["なんのため", "何を変えたか", "差分サイズ", "検証"];
const ALLOWED_HEADINGS = [...REQUIRED_HEADINGS, "見てほしい点"];
const GENERATED_BASENAMES = new Set([
  "go.sum",
  "package-lock.json",
  "pnpm-lock.yaml",
  "yarn.lock",
]);
const GENERATED_SUFFIX_RE = /(\.pb\.go|_gen\.go|\.generated\.[^/]+)$/i;
const FINDING_CODE_RE = /\b(?:Critical|High|Medium|Low)-\d+\b|独立再検査/g;

export function isGeneratedFile(filePath, gitAttrGenerated = false) {
  if (gitAttrGenerated) return true;
  const base = path.posix.basename(filePath.replaceAll("\\", "/"));
  return GENERATED_BASENAMES.has(base) || GENERATED_SUFFIX_RE.test(base);
}

export function parseNumstatZ(numstatZOutput, attrGeneratedFiles = new Set()) {
  const entries = parseNumstatZEntries(numstatZOutput);
  let added = 0;
  let deleted = 0;
  const excluded = [];
  for (const { addStr, delStr, filePath } of entries) {
    if (isGeneratedFile(filePath, attrGeneratedFiles.has(filePath))) {
      excluded.push(filePath);
      continue;
    }
    if (addStr === "-" || delStr === "-") continue;
    added += Number.parseInt(addStr, 10);
    deleted += Number.parseInt(delStr, 10);
  }
  return { added, deleted, total: added + deleted, excluded };
}

function parseNumstatZEntries(numstatZOutput) {
  const tokens = numstatZOutput.split("\0");
  const entries = [];
  for (let i = 0; i < tokens.length; i++) {
    const token = tokens[i];
    if (!token) continue;
    const parts = token.split("\t");
    if (parts.length < 3) continue;
    const [addStr, delStr, pathPart] = parts;
    let filePath = pathPart;
    if (pathPart === "") {
      // Rename/copy entry in -z format: "<add>\t<del>\t\0<old>\0<new>\0"
      i += 2;
      filePath = tokens[i] ?? "";
    }
    if (filePath) entries.push({ addStr, delStr, filePath });
  }
  return entries;
}

export function parseSections(body) {
  const lines = body.replace(/\r\n/g, "\n").split("\n");
  let fence = null;
  const headings = [];
  const plainLines = [];

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    const fenceMatch = line.match(/^\s*(`{3,}|~{3,})/);
    if (fenceMatch) {
      const marker = fenceMatch[1][0];
      if (!fence) fence = marker;
      else if (fence === marker) fence = null;
      continue;
    }
    if (fence) continue;

    plainLines.push(line);
    const h2 = line.match(/^##\s+(.+?)\s*$/);
    if (h2) {
      headings.push({ title: h2[1], line: i + 1, bodyLines: [] });
    } else if (headings.length > 0) {
      headings[headings.length - 1].bodyLines.push(line);
    }
  }

  return {
    headings: headings.map((h) => ({
      title: h.title,
      line: h.line,
      content: h.bodyLines.join("\n").replace(/\n---\s*\n[\s\S]*$/, "").trim(),
    })),
    textOutsideFences: plainLines.join("\n"),
  };
}

function parseDiffLineCounts(sectionText) {
  const m = sectionText.match(/\+\s*([\d,]+)\s*\/\s*-\s*([\d,]+)/);
  if (!m) return null;
  const added = Number.parseInt(m[1].replaceAll(",", ""), 10);
  const deleted = Number.parseInt(m[2].replaceAll(",", ""), 10);
  const totalMatch = sectionText.match(/計\s*([\d,]+)\s*行/);
  const declaredTotal = totalMatch
    ? Number.parseInt(totalMatch[1].replaceAll(",", ""), 10)
    : null;
  const remainder = sectionText
    .replace(/\+\s*[\d,]+\s*\/\s*-\s*[\d,]+/g, "")
    .replace(/[（(][^）)]*計\s*[\d,]+\s*行[^）)]*[）)]/g, "")
    .replace(/計\s*[\d,]+\s*行/g, "")
    .replace(/[。、.,\s()（）\-:：]/g, "");
  return { added, deleted, declaredTotal, reasonLength: remainder.length };
}

export function validatePrBody(body, diffStat = null) {
  const errors = [];
  const { headings, textOutsideFences } = parseSections(body);

  if (headings.length === 0) {
    errors.push("`## ` 見出しがありません。冒頭に `## なんのため` を置いてください。");
    return errors;
  }

  if (headings[0].title !== "なんのため") {
    errors.push(
      `冒頭の見出しが "## ${headings[0].title}" になっています。"## なんのため" を先頭に置いてください。`
    );
  }

  const seen = new Set();
  const allowedIndices = [];
  for (const h of headings) {
    if (seen.has(h.title)) {
      errors.push(`見出し "## ${h.title}" が重複しています。`);
    }
    seen.add(h.title);

    const idx = ALLOWED_HEADINGS.indexOf(h.title);
    if (idx === -1) {
      errors.push(
        `禁止または未定義の見出し "## ${h.title}" が含まれています（他テンプレートの見出しを併記・混在させないでください）。`
      );
    } else {
      allowedIndices.push(idx);
    }

    if (!h.content) {
      errors.push(`見出し "## ${h.title}" の本文が空です。`);
    }
  }

  for (const req of REQUIRED_HEADINGS) {
    if (!seen.has(req)) {
      errors.push(`必須見出し "## ${req}" がありません。`);
    }
  }

  for (let i = 1; i < allowedIndices.length; i++) {
    if (allowedIndices[i] < allowedIndices[i - 1]) {
      errors.push(
        `見出しの順序がテンプレートと異なります（期待順: ${ALLOWED_HEADINGS.join(" → ")}）。`
      );
      break;
    }
  }

  const jargonMatches = [...new Set(textOutsideFences.match(FINDING_CODE_RE) ?? [])];
  if (jargonMatches.length > 0) {
    errors.push(
      `本文に内部用語・指摘コード（${jargonMatches.join(", ")}）が残っています。平たい言葉に書き換えてください。`
    );
  }

  const diffSection = headings.find((h) => h.title === "差分サイズ");
  if (diffSection && diffSection.content) {
    const parsed = parseDiffLineCounts(diffSection.content);
    if (!parsed) {
      errors.push(
        '`## 差分サイズ` に `+<追加> / -<削除>` 形式の行数記載がありません。'
      );
    } else {
      const sum = parsed.added + parsed.deleted;
      if (parsed.declaredTotal !== null && parsed.declaredTotal !== sum) {
        errors.push(
          `## 差分サイズ の合計行数（${parsed.declaredTotal}）が +${parsed.added} / -${parsed.deleted} の和（${sum}）と一致しません。`
        );
      }
      if (diffStat) {
        if (parsed.added !== diffStat.added || parsed.deleted !== diffStat.deleted) {
          errors.push(
            `## 差分サイズ（+${parsed.added} / -${parsed.deleted}、計 ${sum} 行）が実測値（+${diffStat.added} / -${diffStat.deleted}、計 ${diffStat.total} 行）と一致しません。`
          );
        }
      }
      const effectiveTotal = diffStat ? diffStat.total : sum;
      if (effectiveTotal > 100 && parsed.reasonLength < 10) {
        errors.push(
          `差分が 100 行を超えています（計 ${effectiveTotal} 行）が、## 差分サイズ に分割できない理由が書かれていません。`
        );
      }
    }
  }

  return errors;
}

export function computeGitDiffStat({ base, head = "HEAD", cwd = process.cwd() }) {
  const baseRef = base.startsWith("origin/") || base.includes("~") || base.includes("^")
    ? base
    : `origin/${base}`;
  const numstat = execFileSync(
    "git",
    ["diff", "--numstat", "-z", `${baseRef}...${head}`],
    { cwd, encoding: "utf8" }
  );
  const files = parseNumstatZEntries(numstat).map((e) => e.filePath);

  const attrGenerated = new Set();
  if (files.length > 0) {
    const attrOut = execFileSync(
      "git",
      ["check-attr", "-z", "linguist-generated", "--", ...files],
      { cwd, encoding: "utf8" }
    );
    const parts = attrOut.split("\0");
    for (let i = 0; i + 2 < parts.length; i += 3) {
      const [filePath, , value] = [parts[i], parts[i + 1], parts[i + 2]];
      if (value === "true" || value === "set") attrGenerated.add(filePath);
    }
  }
  return parseNumstatZ(numstat, attrGenerated);
}

function parseArgs(argv) {
  const opts = { head: "HEAD", cwd: process.cwd(), statOnly: false };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--base") opts.base = argv[++i];
    else if (a === "--head") opts.head = argv[++i];
    else if (a === "--body-file") opts.bodyFile = argv[++i];
    else if (a === "--pr") opts.pr = argv[++i];
    else if (a === "--cwd") opts.cwd = argv[++i];
    else if (a === "--stat-only") opts.statOnly = true;
    else if (a === "--help" || a === "-h") opts.help = true;
    else throw new Error(`不明な引数です: ${a}`);
  }
  return opts;
}

function main() {
  const opts = parseArgs(process.argv.slice(2));
  if (opts.help) {
    console.log(
      "Usage: check-pr.mjs [--base <branch>] [--head <ref>] [--body-file <path> | --pr <num>] [--stat-only] [--cwd <dir>]"
    );
    process.exit(0);
  }

  let diffStat = null;
  if (opts.base) {
    diffStat = computeGitDiffStat({ base: opts.base, head: opts.head, cwd: opts.cwd });
  }

  if (opts.statOnly) {
    if (!diffStat) {
      console.error("--stat-only には --base <branch> が必要です。");
      process.exit(2);
    }
    const note = diffStat.excluded.length > 0
      ? `（生成ファイル除外: ${diffStat.excluded.join(", ")}）`
      : "";
    console.log(`+${diffStat.added} / -${diffStat.deleted}（計 ${diffStat.total} 行）${note}`);
    process.exit(0);
  }

  let body = "";
  if (opts.pr) {
    const out = execFileSync(
      "gh",
      ["pr", "view", String(opts.pr), "--json", "body"],
      { cwd: opts.cwd, encoding: "utf8" }
    );
    body = JSON.parse(out).body ?? "";
  } else if (opts.bodyFile && opts.bodyFile !== "-") {
    body = readFileSync(opts.bodyFile, "utf8");
  } else {
    body = readFileSync(0, "utf8");
  }

  const errors = validatePrBody(body, diffStat);
  if (errors.length > 0) {
    for (const err of errors) console.error(`NG: ${err}`);
    process.exit(1);
  }

  const suffix = diffStat
    ? ` (+${diffStat.added} / -${diffStat.deleted}, 計 ${diffStat.total} 行)`
    : "";
  console.log(`OK: PR 本文の構造チェックを通過しました${suffix}`);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main();
}
