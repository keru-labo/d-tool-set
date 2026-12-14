import { readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { parseArgs, USAGE } from "./cli-args.mjs";
import { computeGitDiffStat } from "./git-diff.mjs";
import { fetchPrData } from "./github-pr.mjs";
import { validatePrTitle } from "./text-rules.mjs";
import { validatePrBody } from "./validate.mjs";

function main() {
  let opts;
  try {
    opts = parseArgs(process.argv.slice(2));
  } catch (err) {
    console.error(`Error: ${err.message}\n${USAGE}`);
    process.exit(2);
  }
  if (opts.help) {
    console.log(USAGE);
    process.exit(0);
  }

  let diffStat = null;
  let body = "";
  let title = null;
  try {
    if (opts.pr) {
      ({ title, body, diffStat } = fetchPrData(opts.pr, opts.cwd));
    } else {
      if (opts.base) {
        diffStat = computeGitDiffStat({ base: opts.base, head: opts.head, cwd: opts.cwd });
      }
      if (!opts.statOnly) {
        body = opts.bodyFile === "-" ? readFileSync(0, "utf8") : readFileSync(opts.bodyFile, "utf8");
        title = opts.title ?? null;
      }
    }
  } catch (err) {
    console.error(`Error: ${err.message}`);
    process.exit(2);
  }

  if (opts.statOnly) {
    const note =
      diffStat.excluded.length > 0 ? `（生成ファイル除外: ${diffStat.excluded.join(", ")}）` : "";
    console.log(`+${diffStat.added} / -${diffStat.deleted}（計 ${diffStat.total} 行）${note}`);
    process.exit(0);
  }

  const errors = [
    ...(title !== null ? validatePrTitle(title) : []),
    ...validatePrBody(body, diffStat),
  ];
  if (errors.length > 0) {
    for (const err of errors) {
      console.error(`NG: ${err}`);
    }
    process.exit(1);
  }
  const suffix = diffStat ? ` (+${diffStat.added} / -${diffStat.deleted}, 計 ${diffStat.total} 行)` : "";
  console.log(`OK: PR チェックを通過しました${suffix}`);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main();
}
