export const USAGE =
  "Usage: check-pr.mjs [--base <ref>] [--head <ref>] [--title <text>] [--body-file <path|->] [--pr <num>] [--stat-only] [--cwd <dir>]";

function takeValue(argv, index, flag, allowDash = false) {
  const val = argv[index + 1];
  const isFlag = val && (allowDash ? val.startsWith("--") || val === "-h" : val.startsWith("-"));
  if (val === undefined || val === "" || isFlag) {
    throw new Error(`${flag} に値がありません。`);
  }
  return val;
}

export function parseArgs(argv) {
  const opts = { head: "HEAD", headExplicit: false, cwd: process.cwd(), statOnly: false };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--base") {
      opts.base = takeValue(argv, i++, a);
    } else if (a === "--head") {
      opts.head = takeValue(argv, i++, a);
      opts.headExplicit = true;
    } else if (a === "--body-file") {
      opts.bodyFile = takeValue(argv, i++, a, true);
    } else if (a === "--title") {
      opts.title = takeValue(argv, i++, a, true);
    } else if (a === "--pr") {
      opts.pr = takeValue(argv, i++, a);
    } else if (a === "--cwd") {
      opts.cwd = takeValue(argv, i++, a);
    } else if (a === "--stat-only") {
      opts.statOnly = true;
    } else if (a === "--help" || a === "-h") {
      opts.help = true;
    } else {
      throw new Error(`不明な引数です: ${a}`);
    }
  }
  if (opts.help) {
    return opts;
  }
  if (opts.pr && !/^[1-9]\d*$/.test(opts.pr)) {
    throw new Error("--pr には正の整数を指定してください。");
  }
  if (opts.pr && (opts.base || opts.headExplicit || opts.bodyFile || opts.title)) {
    throw new Error("--pr は --base / --head / --body-file / --title と併用できません。");
  }
  if (opts.headExplicit && !opts.base) {
    throw new Error("--head には --base <ref> が必要です。");
  }
  if (opts.statOnly && (opts.bodyFile || opts.title)) {
    throw new Error("--stat-only は --body-file / --title と併用できません。");
  }
  if (opts.statOnly && !opts.base && !opts.pr) {
    throw new Error("--stat-only には --base <ref> または --pr <num> が必要です。");
  }
  if (!opts.statOnly && !opts.pr && !opts.bodyFile) {
    throw new Error(
      "--body-file <path>、--pr <num>、または --stat-only のいずれかを指定してください（標準入力は --body-file -）。"
    );
  }
  return opts;
}
