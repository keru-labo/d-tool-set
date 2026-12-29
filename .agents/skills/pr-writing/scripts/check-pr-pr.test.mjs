import path from "node:path";
import test from "node:test";
import { assertCli, makeBody, runCli, withTempRepo } from "./cli-test-helper.mjs";

const FAKE_GH = `#!${process.execPath}
import { readFileSync } from "node:fs";
const args = process.argv.slice(2);
if (args[0] === "pr") {
  process.stdout.write(readFileSync(process.env.FAKE_PR, "utf8"));
} else if (args[0] === "api") {
  const jq = args.includes("--jq") ? args[args.indexOf("--jq") + 1] : "";
  if (args.includes("--slurp") && (jq || args.includes("--template"))) {
    process.exit(1);
  }
  const pages = JSON.parse(readFileSync(process.env.FAKE_PAGES, "utf8"));
  const rows = pages
    .flat()
    .map((f) => JSON.stringify({ path: f.filename, additions: f.additions, deletions: f.deletions }));
  const output =
    args.includes("--paginate") && jq.includes("tojson")
      ? \`\${rows.join("\\n")}\\n\`
      : JSON.stringify(pages[0]);
  process.stdout.write(output);
}`;

test("CLI の --pr 経路はページング取得・属性除外・未フェッチ検出を行う", () => {
  withTempRepo(({ dir, write, headSha: headRefOid }) => {
    write("gh", FAKE_GH, { mode: 0o755 });
    const env = {
      ...process.env,
      PATH: `${dir}:${process.env.PATH}`,
      FAKE_PR: path.join(dir, "pr.json"),
      FAKE_PAGES: path.join(dir, "pages.json"),
    };
    const runPr = () => runCli(["--pr", "102", "--cwd", dir], { env });
    const writePr = (data) =>
      write(
        "pr.json",
        JSON.stringify({
          number: 102,
          url: "https://github.com/keru-labo/d-tool-set/pull/102",
          headRefOid,
          ...data,
        })
      );

    writePr({
      title: "docs(agents): PRルールを追加する",
      body: makeBody("+2 / -0（計 2 行）。"),
      changedFiles: 3,
      files: [
        { path: "AGENTS.md", additions: 2, deletions: 0 },
        { path: "go.sum", additions: 50, deletions: 0 },
        { path: "docs/auto.txt", additions: 30, deletions: 0 },
      ],
    });
    assertCli(runPr(), 0);

    writePr({
      title: "bad title",
      body: makeBody("+120 / -0（計 120 行）（生成ファイル除外: go.sum）"),
      changedFiles: 1,
      files: [{ path: "AGENTS.md", additions: 150, deletions: 0 }],
    });
    assertCli(runPr(), 1, /<type>\(<scope>\)/, /一致しません/, /100 行を超えています/);

    writePr({
      title: "docs(agents): 未フェッチPR",
      body: makeBody("+2 / -0（計 2 行）。"),
      headRefOid: `${"0".repeat(39)}1`,
      changedFiles: 2,
      files: [
        { path: "AGENTS.md", additions: 2, deletions: 0 },
        { path: "docs/auto.txt", additions: 30, deletions: 0 },
      ],
    });
    assertCli(runPr(), 2, /git fetch origin pull\/102\/head/);

    const page1 = Array.from({ length: 100 }, (_, i) => ({
      filename: `f${i}.txt`,
      additions: 1,
      deletions: 0,
    }));
    const page2 = [
      { filename: "tail.txt", additions: 5, deletions: 0 },
      { filename: "docs/auto.txt", additions: 40, deletions: 0 },
      { filename: "go.sum", additions: 99, deletions: 0 },
    ];
    write("pages.json", JSON.stringify([page1, page2]));
    writePr({
      title: "feat(ci): 100ファイル超のPRを検査する",
      body: makeBody("+105 / -0（計 105 行）。生成物以外の分割単位が最小のため一体で変更します。"),
      changedFiles: 103,
      files: page1.map((f) => ({ path: f.filename, additions: f.additions, deletions: f.deletions })),
    });
    assertCli(runPr(), 0, /\+105 \/ -0, 計 105 行/);
  });
});
