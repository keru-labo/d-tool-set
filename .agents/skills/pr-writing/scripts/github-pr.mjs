import { execFileSync } from "node:child_process";
import { computePrFilesDiffStat } from "./diff-stat.mjs";
import { checkAttrGenerated, hasCommit } from "./git-diff.mjs";

export function fetchPrData(prNum, cwd) {
  const fields = "number,title,body,url,headRefOid,changedFiles,files";
  const pr = JSON.parse(
    execFileSync("gh", ["pr", "view", String(prNum), "--json", fields], {
      cwd,
      encoding: "utf8",
    })
  );
  let files = pr.files ?? [];
  if (pr.changedFiles > files.length) {
    const m = typeof pr.url === "string" && pr.url.match(/\/([^/]+)\/([^/]+)\/pull\/(\d+)/);
    if (!m) {
      throw new Error(`PR #${prNum} の全ファイル一覧を取得できませんでした。`);
    }
    const apiArgs = [
      "api",
      "--paginate",
      "--jq",
      ".[] | {path: .filename, additions, deletions} | tojson",
      `repos/${m[1]}/${m[2]}/pulls/${m[3]}/files?per_page=100`,
    ];
    const out = execFileSync("gh", apiArgs, {
      cwd,
      encoding: "utf8",
      maxBuffer: 16 * 1024 * 1024,
    });
    files = out.trim() ? out.trim().split("\n").map((line) => JSON.parse(line)) : [];
  }
  if (files.length > 0 && (!pr.headRefOid || !hasCommit(pr.headRefOid, cwd))) {
    throw new Error(
      `PR #${prNum} のコミット (${pr.headRefOid || "不明"}) がローカルにありません。` +
        `git fetch origin pull/${prNum}/head を実行してから再実行してください。`
    );
  }
  const attrGenerated = checkAttrGenerated(files.map((f) => f.path), pr.headRefOid, cwd);
  return {
    title: pr.title ?? "",
    body: pr.body ?? "",
    diffStat: computePrFilesDiffStat(files, attrGenerated),
  };
}
