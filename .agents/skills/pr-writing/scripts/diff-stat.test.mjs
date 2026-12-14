import assert from "node:assert/strict";
import test from "node:test";
import { computePrFilesDiffStat, isGeneratedFile, parseNumstatZ } from "./diff-stat.mjs";

test("computePrFilesDiffStat は生成ファイルと属性指定ファイルを除外して合算する", () => {
  const stat = computePrFilesDiffStat(
    [
      { path: "src/app.mjs", additions: 20, deletions: 4 },
      { path: "pkg/go.sum", additions: 300, deletions: 0 },
      { path: "pkg/types_gen.go", additions: 50, deletions: 10 },
      { path: "docs/auto.txt", additions: 40, deletions: 0 },
    ],
    new Set(["docs/auto.txt"])
  );
  assert.deepEqual(stat, {
    added: 20,
    deleted: 4,
    total: 24,
    excluded: ["pkg/go.sum", "pkg/types_gen.go", "docs/auto.txt"],
  });
  assert.equal(isGeneratedFile("api/schema.generated.ts"), true);
  assert.equal(isGeneratedFile("src/index.ts"), false);
});

test("parseNumstatZ は改名エントリとバイナリ行を含めて集計する", () => {
  const raw = ["10\t2\tsrc/a.mjs", "-\t-\timg.png", "3\t1\t", "old.go", "sub/new.go", ""].join("\0");
  assert.deepEqual(parseNumstatZ(raw), {
    added: 13,
    deleted: 3,
    total: 16,
    excluded: [],
  });
});
