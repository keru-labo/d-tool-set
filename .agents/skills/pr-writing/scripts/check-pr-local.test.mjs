import path from "node:path";
import test from "node:test";
import { assertCli, makeBody, runCli, withTempRepo } from "./cli-test-helper.mjs";

test("CLI は引数欠落・競合・未指定時にハングせず終了コード 2 を返す", () => {
  const badArgCases = [
    [],
    ["--base"],
    ["--base", "--stat-only"],
    ["--head"],
    ["--head", "HEAD", "--body-file", "a.md"],
    ["--pr"],
    ["--pr", "abc"],
    ["--pr", "96", "--base", "main"],
    ["--pr", "96", "--body-file", "a.md"],
    ["--stat-only"],
  ];
  for (const args of badArgCases) {
    assertCli(runCli(args, { stdio: ["pipe", "pipe", "pipe"] }), 2);
  }
});

test("CLI の --stat-only・--base <sha>・--title・--body-file 経路が動作する", () => {
  withTempRepo(({ dir, git, write, commit, headSha: baseSha }) => {
    git("update-ref", "refs/remotes/origin/main", "HEAD");
    git("checkout", "-q", "-b", "feat");
    write("app.txt", "1\n2\n3\n");
    write("go.sum", "gen\n");
    git("add", ".");
    commit("feat");

    assertCli(
      runCli(["--stat-only", "--base", baseSha, "--cwd", dir]),
      0,
      /\+2 \/ -0（計 2 行）（生成ファイル除外: go\.sum）/
    );

    write("pr.md", makeBody("+2 / -0（計 2 行）（生成ファイル除外: go.sum）。"));
    assertCli(
      runCli([
        "--base",
        "main",
        "--title",
        "feat(ci): 機能を追加する",
        "--body-file",
        path.join(dir, "pr.md"),
        "--cwd",
        dir,
      ]),
      0
    );

    assertCli(
      runCli(["--base", "main", "--title", "fix(ci): high-1 を直す", "--body-file", "-", "--cwd", dir], {
        input: makeBody("+2 / -0（計 2 行）。"),
      }),
      1,
      /high-1/
    );

    assertCli(
      runCli(["--base", "main", "--title", "fix(ci): TODO", "--body-file", "-", "--cwd", dir], {
        input: `${makeBody("+2 / -0（計 2 行）。")}\n\`\`\`bash\nunclosed\n`,
      }),
      1,
      /プレースホルダ/,
      /閉じられていません/
    );
  });
});
