import path from "node:path";

const GENERATED_BASENAMES = new Set([
  "go.sum",
  "package-lock.json",
  "pnpm-lock.yaml",
  "yarn.lock",
]);
const GENERATED_SUFFIX_RE = /(\.pb\.go|_gen\.go|\.generated\.[^/]+)$/i;

export function isGeneratedFile(filePath, gitAttrGenerated = false) {
  if (gitAttrGenerated) {
    return true;
  }
  const base = path.posix.basename(filePath.replaceAll("\\", "/"));
  return GENERATED_BASENAMES.has(base) || GENERATED_SUFFIX_RE.test(base);
}

export function parseNumstatZEntries(numstatZOutput) {
  const tokens = numstatZOutput.split("\0");
  const entries = [];
  for (let i = 0; i < tokens.length; i++) {
    const token = tokens[i];
    if (!token) {
      continue;
    }
    const parts = token.split("\t");
    if (parts.length < 3) {
      continue;
    }
    const [addStr, delStr, ...rest] = parts;
    const pathPart = rest.join("\t");
    let filePath = pathPart;
    if (pathPart === "") {
      i += 2;
      filePath = tokens[i] ?? "";
    }
    if (filePath) {
      entries.push({ addStr, delStr, filePath });
    }
  }
  return entries;
}

export function computePrFilesDiffStat(files, attrGeneratedFiles = new Set()) {
  let added = 0;
  let deleted = 0;
  const excluded = [];
  for (const f of files) {
    if (isGeneratedFile(f.path, attrGeneratedFiles.has(f.path))) {
      excluded.push(f.path);
      continue;
    }
    added += f.additions ?? 0;
    deleted += f.deletions ?? 0;
  }
  return { added, deleted, total: added + deleted, excluded };
}

export function parseNumstatZ(numstatZOutput, attrGeneratedFiles = new Set()) {
  const files = parseNumstatZEntries(numstatZOutput).map(({ addStr, delStr, filePath }) => ({
    path: filePath,
    additions: addStr === "-" ? 0 : Number.parseInt(addStr, 10),
    deletions: delStr === "-" ? 0 : Number.parseInt(delStr, 10),
  }));
  return computePrFilesDiffStat(files, attrGeneratedFiles);
}
