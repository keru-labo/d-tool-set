import { execFileSync } from "node:child_process";
import { parseNumstatZ, parseNumstatZEntries } from "./diff-stat.mjs";

function gitOk(args, cwd) {
  try {
    execFileSync("git", args, { cwd, stdio: ["ignore", "pipe", "ignore"] });
    return true;
  } catch {
    return false;
  }
}

export function hasCommit(rev, cwd = process.cwd()) {
  if (!rev || rev.startsWith("-")) {
    return false;
  }
  return gitOk(["rev-parse", "--verify", "--quiet", `${rev}^{commit}`], cwd);
}

export function resolveBaseRef(base, cwd = process.cwd()) {
  const remoteRef = `refs/remotes/origin/${base}`;
  const isBranchName = Boolean(
    base &&
      base !== "HEAD" &&
      !base.startsWith("-") &&
      !base.startsWith("origin/") &&
      !base.startsWith("refs/")
  );
  if (
    isBranchName &&
    gitOk(["show-ref", "--verify", "--quiet", remoteRef], cwd) &&
    hasCommit(remoteRef, cwd)
  ) {
    return `origin/${base}`;
  }
  if (hasCommit(base, cwd)) {
    return base;
  }
  throw new Error(
    `ベース参照 "${base}" が見つかりません。git fetch origin を実行するか、正しいブランチ名・コミット SHA を指定してください。`
  );
}

export function checkAttrGenerated(files, rev = "HEAD", cwd = process.cwd()) {
  const attrGenerated = new Set();
  if (files.length === 0) {
    return attrGenerated;
  }
  const topLevel = execFileSync("git", ["rev-parse", "--show-toplevel"], {
    cwd,
    encoding: "utf8",
  }).trim();
  const attrOut = execFileSync(
    "git",
    ["check-attr", `--source=${rev}`, "--stdin", "-z", "linguist-generated"],
    { cwd: topLevel, encoding: "utf8", input: `${files.join("\0")}\0` }
  );
  const parts = attrOut.split("\0");
  for (let i = 0; i + 2 < parts.length; i += 3) {
    if (parts[i + 2] === "true" || parts[i + 2] === "set") {
      attrGenerated.add(parts[i]);
    }
  }
  return attrGenerated;
}

export function computeGitDiffStat({ base, head = "HEAD", cwd = process.cwd() }) {
  const baseRef = resolveBaseRef(base, cwd);
  if (!hasCommit(head, cwd)) {
    throw new Error(`比較対象参照 "${head}" が見つかりません。`);
  }
  const numstat = execFileSync("git", ["diff", "--numstat", "-z", `${baseRef}...${head}`], {
    cwd,
    encoding: "utf8",
  });
  const files = parseNumstatZEntries(numstat).map((e) => e.filePath);
  return parseNumstatZ(numstat, checkAttrGenerated(files, head, cwd));
}
