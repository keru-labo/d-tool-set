import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import test from 'node:test';
import assert from 'node:assert/strict';

import {
  COMMENT_MARKER,
  GO_CLASS_COMMENT_MARKER,
  GO_CLASS_DIAGRAM_SCOPE_NOTE,
  GO_DEP_COMMENT_MARKER,
  GO_DIAGRAM_SCOPE_NOTE,
  LEGACY_GO_DIAGRAM_COMMENT_MARKER,
  buildChangedFileMap,
  buildDiffAnchor,
  buildDiffUrl,
  buildFileTree,
  buildPrCommentBodies,
  collectGoDiagrams,
  findExistingComment,
  formatCycle,
  normalizePullRequest,
  planCommentAction,
  planCommentActions,
  readEventContext,
  renderCommentBody,
  renderFileTree,
  renderGoClassCommentBody,
  renderGoDepCommentBody,
  renderStackDiagram,
  syncPrComments,
} from './pr-structure-comment.mjs';

const REPO = 'keru-labo/d-tool-set';
const PR_URL = `https://github.com/${REPO}/pull/5`;
const REPO_ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '../..');

test('buildDiffAnchor and buildDiffUrl compute SHA-256 diff anchors and normalize slashes', () => {
  assert.equal(
    buildDiffAnchor('.github/scripts/pr-structure-comment.mjs'),
    'diff-95c43ac115e54ff43e14ef3b408fe9bd3a028e26b27c83045753000e30c8d5ec',
  );
  assert.equal(
    buildDiffAnchor('.github/scripts/pr-structure-comment.test.mjs'),
    'diff-4025331f64966e180a6fcd1c49985836589df470948c7fb72b480f618a594d95',
  );
  assert.equal(
    buildDiffAnchor('.github/workflows/pr-structure-comment.yml'),
    'diff-e4b10ee2296ae6627b03dae68ec3c1a477f7e273c9609db4d263401792712a51',
  );
  assert.equal(
    buildDiffAnchor('README.md'),
    'diff-b335630551682c19a781afebcf4d07bf978fb1f8ac04c6bf87428ed5106870f5',
  );
  assert.equal(
    buildDiffAnchor('///README.md'),
    'diff-b335630551682c19a781afebcf4d07bf978fb1f8ac04c6bf87428ed5106870f5',
  );
  assert.equal(
    buildDiffAnchor('日本語/説明.md'),
    'diff-f94895effc1a96c9206d986c7d01a07353abb4c9814de44f62e2622ebf8dcdb5',
  );

  assert.equal(
    buildDiffUrl(`${PR_URL}///`, '/README.md'),
    `${PR_URL}/files#diff-b335630551682c19a781afebcf4d07bf978fb1f8ac04c6bf87428ed5106870f5`,
  );
  assert.equal(
    buildDiffUrl('https://ghe.example.com/org/repo/pull/12/', '日本語/説明.md'),
    'https://ghe.example.com/org/repo/pull/12/files#diff-f94895effc1a96c9206d986c7d01a07353abb4c9814de44f62e2622ebf8dcdb5',
  );
});

test('buildChangedFileMap maps all 6 statuses including removed and renamed, filters invalid entries, and deduplicates with last entry winning', () => {
  const prFiles = [
    { filename: 'docs/added.md', status: 'added' },
    { filename: 'README.md', status: 'added' },
    { filename: 'README.md', status: 'modified' },
    { filename: 'docs/new-name.md', previous_filename: 'docs/old-name.md', status: 'renamed' },
    { filename: 'LICENSE', status: 'copied' },
    { filename: 'assets/logo.bin', status: 'changed' },
    { filename: 'obsolete.txt', status: 'removed' },
    { filename: 'untouched.md', status: 'unchanged' },
    { filename: '', status: 'added' },
    { status: 'modified' },
  ];

  const changedFileMap = buildChangedFileMap(prFiles, PR_URL);

  assert.deepEqual(changedFileMap.get('docs/added.md'), {
    marker: '◀ [A]',
    url: `${PR_URL}/files#diff-97e1d4a789a0ccce0baa4bc7d8fbab55397194ae03400ebff908b6617c44fb43`,
  });
  assert.deepEqual(changedFileMap.get('README.md'), {
    marker: '◀ [M]',
    url: `${PR_URL}/files#diff-b335630551682c19a781afebcf4d07bf978fb1f8ac04c6bf87428ed5106870f5`,
  });
  assert.deepEqual(changedFileMap.get('docs/new-name.md'), {
    marker: '◀ [R]',
    url: `${PR_URL}/files#diff-bff1c19bad455dd9c91268b8cc4ceda740b52f3748ebb58f4fb7885fee30cf91`,
  });
  assert.equal(changedFileMap.has('docs/old-name.md'), false);
  assert.deepEqual(changedFileMap.get('LICENSE'), {
    marker: '◀ [C]',
    url: `${PR_URL}/files#diff-c693279643b8cd5d248172d9c22cb7cf4ed163a3c98c8a3f69c2717edd3eacb7`,
  });
  assert.deepEqual(changedFileMap.get('assets/logo.bin'), {
    marker: '◀ [*]',
    url: `${PR_URL}/files#diff-ed3274a5910c5629371fde83e208cc6abd1d3276a0307b5bf8cc86e3b7d336c4`,
  });
  assert.deepEqual(changedFileMap.get('obsolete.txt'), {
    marker: '◀ [D]',
    url: `${PR_URL}/files#diff-16f2028fa6bd0ba07bdcaea477215b45e8722088d609517a8b7aabe55cf99c12`,
  });
  assert.equal(changedFileMap.has('untouched.md'), false);
  assert.equal(changedFileMap.size, 6);
});

test('buildFileTree and renderFileTree sort directories first in ASCII order and link changed and deleted files', () => {
  const trackedFiles = [
    'README.md',
    'LICENSE',
    'plugins/d-tool-set/README.md',
    'plugins/d-tool-set/.claude-plugin/plugin.json',
    'plugins/d-tool-set/skills/transcribe/SKILL.md',
    '.github/workflows/pr-structure-comment.yml',
    '.github/scripts/pr-structure-comment.mjs',
    '.agents/plugins/marketplace.json',
  ];

  const changedFileMap = buildChangedFileMap(
    [
      { filename: '.github/workflows/pr-structure-comment.yml', status: 'added' },
      { filename: 'README.md', status: 'modified' },
      { filename: 'plugins/d-tool-set/README.md', previous_filename: 'plugins/OLD.md', status: 'renamed' },
      { filename: 'LICENSE', status: 'copied' },
      { filename: 'deleted-file.txt', status: 'removed' },
      { filename: 'plugins/d-tool-set/.claude-plugin/plugin.json', status: 'unchanged' },
    ],
    PR_URL,
  );

  const rendered = renderFileTree(
    buildFileTree([...trackedFiles, ...changedFileMap.keys()]),
    changedFileMap,
  );
  const expected = [
    '.',
    '├── .agents/',
    '│   └── plugins/',
    '│       └── marketplace.json',
    '├── .github/',
    '│   ├── scripts/',
    '│   │   └── pr-structure-comment.mjs',
    '│   └── workflows/',
    `│       └── <a href="${PR_URL}/files#diff-e4b10ee2296ae6627b03dae68ec3c1a477f7e273c9609db4d263401792712a51">pr-structure-comment.yml ◀ [A]</a>`,
    '├── plugins/',
    '│   └── d-tool-set/',
    '│       ├── .claude-plugin/',
    '│       │   └── plugin.json',
    '│       ├── skills/',
    '│       │   └── transcribe/',
    '│       │       └── SKILL.md',
    `│       └── <a href="${PR_URL}/files#diff-d01ab38f6909999d6d4b1bcbe582adc75a97dd31d045e59f9604446f120a08be">README.md ◀ [R]</a>`,
    `├── <a href="${PR_URL}/files#diff-c693279643b8cd5d248172d9c22cb7cf4ed163a3c98c8a3f69c2717edd3eacb7">LICENSE ◀ [C]</a>`,
    `├── <a href="${PR_URL}/files#diff-b335630551682c19a781afebcf4d07bf978fb1f8ac04c6bf87428ed5106870f5">README.md ◀ [M]</a>`,
    `└── <a href="${PR_URL}/files#diff-6801821fa85f845a3523b1e58f35c45bd26a9e726c7a140c455f79eb4a793dbc">deleted-file.txt ◀ [D]</a>`,
  ].join('\n');

  assert.equal(rendered, expected);
});

test('renderFileTree HTML-escapes special characters in directory names and changed and unchanged filenames', () => {
  const paths = [
    `dir<a&b>/file"'<.txt`,
    `dir<a&b>/plain>&'".txt`,
  ];
  const changedFileMap = buildChangedFileMap(
    [{ filename: `dir<a&b>/file"'<.txt`, status: 'modified' }],
    `${PR_URL}?a=1&b="2"`,
  );

  const rendered = renderFileTree(buildFileTree(paths), changedFileMap);
  const expected = [
    '.',
    '└── dir&lt;a&amp;b&gt;/',
    `    ├── <a href="${PR_URL}?a=1&amp;b=&quot;2&quot;/files#diff-d89ee78b2425e5255ea6a3f6e988a4b76bb9a7d3626cf1d98f2c48c699a1d186">file&quot;&#39;&lt;.txt ◀ [M]</a>`,
    '    └── plain&gt;&amp;&#39;&quot;.txt',
  ].join('\n');

  assert.equal(rendered, expected);
});

test('buildFileTree and renderFileTree allow a removed file and a directory with the same name to coexist', () => {
  const trackedFiles = ['conflict/child.txt'];
  const changedFileMap = buildChangedFileMap(
    [
      { filename: 'conflict', status: 'removed' },
      { filename: 'conflict/child.txt', status: 'added' },
    ],
    PR_URL,
  );

  const rendered = renderFileTree(
    buildFileTree([...trackedFiles, ...changedFileMap.keys()]),
    changedFileMap,
  );
  const expected = [
    '.',
    '├── conflict/',
    `│   └── <a href="${PR_URL}/files#diff-042b7d4565a06d324c40226975a6846d5d8b25861e464660fce049247aac7adc">child.txt ◀ [A]</a>`,
    `└── <a href="${PR_URL}/files#diff-fa9e1d22205ad852b0dc9509ec4e31644e88742c4dfce93c08f011fee1cd8a1a">conflict ◀ [D]</a>`,
  ].join('\n');

  assert.equal(rendered, expected);
});

test('renderStackDiagram renders a single linear PR stack inline', () => {
  const openPrs = [
    { number: 5, head: 'pr-diagram-workflow', base: 'skill' },
    { number: 2, head: 'frame', base: 'main' },
    { number: 4, head: 'skill', base: 'frame' },
  ];

  assert.equal(
    renderStackDiagram(openPrs, 5, 'main'),
    'main ──▶ #2 (frame) ──▶ #4 (skill) ──▶ #5 (pr-diagram-workflow) ◀ このPR',
  );
});

test('renderStackDiagram renders branching from main and from an intermediate branch', () => {
  const openPrs = [
    { number: 2, head: 'frame', base: 'main' },
    { number: 4, head: 'skill', base: 'frame' },
    { number: 5, head: 'pr-diagram-workflow', base: 'skill' },
    { number: 7, head: 'fix-transcribe', base: 'frame' },
    { number: 6, head: 'docs', base: 'main' },
  ];

  const expected = [
    'main',
    '├──▶ #2 (frame)',
    '│    ├──▶ #4 (skill) ──▶ #5 (pr-diagram-workflow) ◀ このPR',
    '│    └──▶ #7 (fix-transcribe)',
    '└──▶ #6 (docs)',
  ].join('\n');

  assert.equal(renderStackDiagram(openPrs, 5, 'main'), expected);
});

test('renderStackDiagram renders orphan non-default bases after the default branch', () => {
  const openPrs = [
    { number: 9, head: 'hotfix-1', base: 'release/v1' },
    { number: 2, head: 'frame', base: 'main' },
    { number: 10, head: 'backport', base: 'alpha' },
  ];

  const expected = [
    'main ──▶ #2 (frame)',
    '',
    'alpha ──▶ #10 (backport)',
    '',
    'release/v1 ──▶ #9 (hotfix-1) ◀ このPR',
  ].join('\n');

  assert.equal(renderStackDiagram(openPrs, 9, 'main'), expected);
});

test('renderStackDiagram handles cycles without infinite recursion or dropping PRs', () => {
  const pureCycle = [
    { number: 12, head: 'branch-b', base: 'branch-a' },
    { number: 11, head: 'branch-a', base: 'branch-b' },
  ];

  assert.equal(
    renderStackDiagram(pureCycle, 11, 'main'),
    'branch-b ──▶ #11 (branch-a) ◀ このPR ──▶ #12 (branch-b) ──▶ ... (cycle)',
  );

  const attachedCycle = [
    { number: 1, head: 'a', base: 'main' },
    { number: 2, head: 'b', base: 'a' },
    { number: 3, head: 'a', base: 'b' },
  ];

  assert.equal(
    renderStackDiagram(attachedCycle, 3, 'main'),
    'main ──▶ #1 (a) ──▶ #2 (b) ──▶ #3 (a) ◀ このPR ──▶ ... (cycle)',
  );
});

test('renderCommentBody starts with hidden marker, wraps tree in pre/code, keeps stack and legend, and omits changed files section', () => {
  const treeHtml = [
    '.',
    `└── <a href="${PR_URL}/files#diff-b335630551682c19a781afebcf4d07bf978fb1f8ac04c6bf87428ed5106870f5">README.md ◀ [M]</a>`,
  ].join('\n');

  const body = renderCommentBody({
    stackText: 'main ──▶ #5 (pr-diagram-workflow) ◀ このPR',
    treeHtml,
  });

  const expected = [
    COMMENT_MARKER,
    '',
    '## PR スタック',
    '',
    '```text',
    'main ──▶ #5 (pr-diagram-workflow) ◀ このPR',
    '```',
    '',
    '## リポジトリ構成',
    '',
    `<pre><code>${treeHtml}`,
    '</code></pre>',
    '',
    '印: [A] 追加 / [M] 変更 / [R] 移動 / [C] コピー / [D] 削除',
  ].join('\n');

  assert.equal(body, expected);
  assert.equal(body.startsWith(`${COMMENT_MARKER}\n`), true);
  assert.equal(body.includes('## 変更ファイル'), false);
  assert.equal(body.includes(GO_DEP_COMMENT_MARKER), false);
  assert.equal(body.includes(GO_CLASS_COMMENT_MARKER), false);
  assert.equal(body.includes(LEGACY_GO_DIAGRAM_COMMENT_MARKER), false);
  assert.equal(body.includes('## ファイル依存関係'), false);
  assert.equal(body.includes('## 型の図'), false);
});

test('findExistingComment matches only github-actions[bot] comments and ignores human quotes', () => {
  assert.equal(findExistingComment([{ id: 1, body: 'unrelated', user: { login: 'octocat' } }]), null);

  const single = findExistingComment([
    { id: 10, body: `${COMMENT_MARKER}\nold`, user: { login: 'octocat' } },
  ]);
  assert.equal(single, null);

  const preferred = findExistingComment([
    { id: 10, body: `${COMMENT_MARKER}\nhuman copy`, user: { login: 'octocat' } },
    { id: 20, body: `${COMMENT_MARKER}\nbot copy`, user: { login: 'github-actions[bot]' } },
  ]);
  assert.deepEqual(preferred, { id: 20, body: `${COMMENT_MARKER}\nbot copy` });
});

test('normalizePullRequest keeps branch ref for same-repo PRs and qualifies fork PR heads', () => {
  const sameRepo = normalizePullRequest(
    {
      number: 4,
      base: { ref: 'frame' },
      head: { ref: 'skill', label: 'keru-labo:skill', repo: { full_name: 'keru-labo/d-tool-set' } },
    },
    'keru-labo/d-tool-set',
  );
  assert.deepEqual(sameRepo, { number: 4, head: 'skill', base: 'frame' });

  const forkPr = normalizePullRequest(
    {
      number: 9,
      base: { ref: 'main' },
      head: { ref: 'main', label: 'external:main', repo: { full_name: 'external/d-tool-set' } },
    },
    'keru-labo/d-tool-set',
  );
  assert.deepEqual(forkPr, { number: 9, head: 'external:main', base: 'main' });
  assert.equal(
    renderStackDiagram([forkPr], 9, 'main'),
    'main ──▶ #9 (external:main) ◀ このPR',
  );
});

test('readEventContext extracts pr.html_url, falls back to serverUrl when missing or blank, and validates required fields', (t) => {
  const dir = mkdtempSync(join(tmpdir(), 'pr-structure-comment-'));
  t.after(() => rmSync(dir, { recursive: true, force: true }));

  const withHtmlUrlPath = join(dir, 'with-html-url.json');
  writeFileSync(
    withHtmlUrlPath,
    JSON.stringify({
      pull_request: {
        number: 5,
        html_url: `  ${PR_URL}  `,
        base: { ref: 'skill' },
        head: {
          ref: 'pr-diagram-workflow',
          label: 'keru-labo:pr-diagram-workflow',
          repo: { full_name: REPO },
        },
      },
      repository: { default_branch: 'main' },
    }),
  );

  assert.deepEqual(readEventContext(withHtmlUrlPath, REPO), {
    currentPr: { number: 5, head: 'pr-diagram-workflow', base: 'skill' },
    prUrl: PR_URL,
    defaultBranch: 'main',
  });

  const withoutHtmlUrlPath = join(dir, 'without-html-url.json');
  writeFileSync(
    withoutHtmlUrlPath,
    JSON.stringify({
      pull_request: {
        number: 5,
        base: { ref: 'skill' },
        head: {
          ref: 'pr-diagram-workflow',
          label: 'keru-labo:pr-diagram-workflow',
          repo: { full_name: REPO },
        },
      },
    }),
  );

  assert.deepEqual(readEventContext(withoutHtmlUrlPath, REPO, 'https://ghe.example.com///'), {
    currentPr: { number: 5, head: 'pr-diagram-workflow', base: 'skill' },
    prUrl: `https://ghe.example.com/${REPO}/pull/5`,
    defaultBranch: 'main',
  });

  const blankHtmlUrlPath = join(dir, 'blank-html-url.json');
  writeFileSync(
    blankHtmlUrlPath,
    JSON.stringify({
      pull_request: {
        number: 5,
        html_url: '   ',
        base: { ref: 'skill' },
        head: {
          ref: 'pr-diagram-workflow',
          label: 'keru-labo:pr-diagram-workflow',
          repo: { full_name: REPO },
        },
      },
    }),
  );

  assert.deepEqual(readEventContext(blankHtmlUrlPath, REPO), {
    currentPr: { number: 5, head: 'pr-diagram-workflow', base: 'skill' },
    prUrl: PR_URL,
    defaultBranch: 'main',
  });

  const missingHeadRefPath = join(dir, 'missing-head-ref.json');
  writeFileSync(
    missingHeadRefPath,
    JSON.stringify({
      pull_request: {
        number: 5,
        base: { ref: 'skill' },
        head: {},
      },
    }),
  );
  assert.throws(() => readEventContext(missingHeadRefPath, REPO), Error);

  const missingBaseRefPath = join(dir, 'missing-base-ref.json');
  writeFileSync(
    missingBaseRefPath,
    JSON.stringify({
      pull_request: {
        number: 5,
        base: {},
        head: { ref: 'pr-diagram-workflow' },
      },
    }),
  );
  assert.throws(() => readEventContext(missingBaseRefPath, REPO), Error);

  const missingNumberPath = join(dir, 'missing-number.json');
  writeFileSync(
    missingNumberPath,
    JSON.stringify({
      pull_request: {
        base: { ref: 'skill' },
        head: { ref: 'pr-diagram-workflow' },
      },
    }),
  );
  assert.throws(() => readEventContext(missingNumberPath, REPO), Error);
});

test('formatCycle formats 2-node, 3+-node, and empty cycles', () => {
  assert.equal(formatCycle(['cache.go', 'pipeline.go']), '`cache.go` ⇄ `pipeline.go`');
  assert.equal(formatCycle(['a.go', 'b.go', 'c.go']), '`a.go` → `b.go` → `c.go` → `a.go`');
  assert.equal(formatCycle([]), '');
  assert.equal(formatCycle(null), '');
});

test('renderGoDepCommentBody and renderGoClassCommentBody return null when target diagrams are empty', () => {
  for (const goReport of [
    undefined,
    null,
    { packages: [] },
    { packages: [{ dir: 'pkg/empty', depGraph: '   ', classDiagram: '  ', cycles: [] }] },
  ]) {
    assert.equal(renderGoDepCommentBody(goReport), null);
    assert.equal(renderGoClassCommentBody(goReport), null);
  }
});

test('renderGoDepCommentBody and renderGoClassCommentBody render single-package and multi-package comments separately', () => {
  const singleReport = {
    packages: [
      {
        dir: 'tools/sample',
        depGraph: 'graph LR\n    f0["a.go"]\n    f1["b.go [影響]"]\n    f0 -->|"B"| f1',
        classDiagram: 'classDiagram\n    class Flags {\n        +bool Verbose\n    }',
        cycles: [
          ['a.go', 'b.go'],
          ['a.go', 'b.go', 'c.go'],
        ],
      },
    ],
  };

  const depBody = renderGoDepCommentBody(singleReport);
  assert.equal(
    depBody,
    [
      GO_DEP_COMMENT_MARKER,
      '## ファイル依存関係',
      '対象: `tools/sample`',
      GO_DIAGRAM_SCOPE_NOTE,
      '```mermaid\ngraph LR\n    f0["a.go"]\n    f1["b.go [影響]"]\n    f0 -->|"B"| f1\n```',
      '循環依存を検出:\n- `a.go` ⇄ `b.go`\n- `a.go` → `b.go` → `c.go` → `a.go`',
    ].join('\n\n'),
  );
  assert.equal(depBody.includes(COMMENT_MARKER), false);
  assert.equal(depBody.includes(GO_CLASS_COMMENT_MARKER), false);
  assert.equal(depBody.includes('## 型の図'), false);

  const classBody = renderGoClassCommentBody(singleReport);
  assert.equal(
    classBody,
    [
      GO_CLASS_COMMENT_MARKER,
      '## 型の図',
      '対象: `tools/sample`',
      GO_CLASS_DIAGRAM_SCOPE_NOTE,
      '```mermaid\nclassDiagram\n    class Flags {\n        +bool Verbose\n    }\n```',
    ].join('\n\n'),
  );
  assert.equal(classBody.includes(COMMENT_MARKER), false);
  assert.equal(classBody.includes(GO_DEP_COMMENT_MARKER), false);
  assert.equal(classBody.includes('## ファイル依存関係'), false);

  const multiReport = {
    packages: [
      { dir: 'cmd/app', depGraph: 'graph LR\n    f0["main.go"]', classDiagram: '', cycles: [] },
      {
        dir: 'internal/core',
        depGraph: 'graph LR\n    f0["a.go"]\n    f1["b.go [影響]"]',
        classDiagram: 'classDiagram\n    class Engine',
        cycles: [['a.go', 'b.go']],
      },
      {
        dir: 'internal/store',
        depGraph: 'graph LR\n    f0["store.go"]',
        classDiagram: 'classDiagram\n    class Store',
        cycles: [],
      },
    ],
  };

  const multiDep = renderGoDepCommentBody(multiReport);
  assert.equal(multiDep.includes('### `cmd/app`'), true);
  assert.equal(multiDep.includes('### `internal/core`'), true);
  assert.equal(multiDep.includes('### `internal/store`'), true);
  assert.equal(multiDep.includes('循環依存を検出: `a.go` ⇄ `b.go`'), true);

  const multiClass = renderGoClassCommentBody(multiReport);
  assert.equal(multiClass.includes('### `cmd/app`'), false);
  assert.equal(multiClass.includes('### `internal/core`'), true);
  assert.equal(multiClass.includes('### `internal/store`'), true);

  const noStructs = {
    packages: [{ dir: 'pkg/alpha', depGraph: 'graph LR\n    f0["a.go"]', classDiagram: '', cycles: [] }],
  };
  assert.ok(renderGoDepCommentBody(noStructs));
  assert.equal(renderGoClassCommentBody(noStructs), null);
});

test('planCommentAction and planCommentActions model 3 separate comments and legacy combined comment deletion', () => {
  const treeBody = `${COMMENT_MARKER}\n\ntree-v2`;
  const depBody = `${GO_DEP_COMMENT_MARKER}\n\ndep-v1`;
  const classBody = `${GO_CLASS_COMMENT_MARKER}\n\nclass-v1`;

  assert.deepEqual(
    planCommentAction([], { key: 'go-dep', marker: GO_DEP_COMMENT_MARKER, body: null }),
    { key: 'go-dep', marker: GO_DEP_COMMENT_MARKER, action: 'noop', commentId: null },
  );
  assert.deepEqual(
    planCommentAction([{ id: 11, body: treeBody, user: { login: 'github-actions[bot]' } }], {
      key: 'structure',
      marker: COMMENT_MARKER,
      body: treeBody,
    }),
    { key: 'structure', marker: COMMENT_MARKER, action: 'noop', commentId: 11 },
  );

  const legacyComments = [
    { id: 98, body: `${COMMENT_MARKER}\n\nold-tree`, user: { login: 'github-actions[bot]' } },
    {
      id: 99,
      body: `${LEGACY_GO_DIAGRAM_COMMENT_MARKER}\n\nold-combined-diagrams`,
      user: { login: 'github-actions[bot]' },
    },
  ];
  assert.deepEqual(planCommentActions(legacyComments, { treeBody, depBody, classBody }), [
    { key: 'structure', marker: COMMENT_MARKER, action: 'update', commentId: 98, body: treeBody },
    { key: 'go-dep', marker: GO_DEP_COMMENT_MARKER, action: 'create', body: depBody },
    { key: 'go-class', marker: GO_CLASS_COMMENT_MARKER, action: 'create', body: classBody },
    {
      key: 'go-diagrams-legacy',
      marker: LEGACY_GO_DIAGRAM_COMMENT_MARKER,
      action: 'delete',
      commentId: 99,
    },
  ]);
});

test('collectGoDiagrams skips invoking go when no non-test Go files changed', () => {
  for (const files of [[], ['README.md'], ['plugins/d-tool-set/tools/transcribe/main_test.go']]) {
    assert.deepEqual(collectGoDiagrams('/nonexistent/root', files), { packages: [] });
  }
});

function writeFixtureFiles(rootDir, files) {
  for (const [relPath, content] of Object.entries(files)) {
    const fullPath = join(rootDir, relPath);
    mkdirSync(dirname(fullPath), { recursive: true });
    writeFileSync(fullPath, content, 'utf8');
  }
}

function createMockCommentApi(initialComments = []) {
  let nextId = 100;
  const comments = [...initialComments];
  const requests = [];

  async function request(url, { method = 'GET', body } = {}) {
    requests.push({ method, url, body });
    if (method === 'POST') {
      comments.push({ id: nextId++, body: body.body, user: { login: 'github-actions[bot]' } });
      return { ok: true, status: 201 };
    }
    const id = Number(url.split('/').pop());
    const index = comments.findIndex((comment) => comment.id === id);
    assert.notEqual(index, -1, `${method} target comment ${id} must exist`);
    if (method === 'PATCH') {
      comments[index].body = body.body;
      return { ok: true, status: 200 };
    }
    if (method === 'DELETE') {
      comments.splice(index, 1);
      return { ok: true, status: 204 };
    }
    throw new Error(`Unexpected method: ${method}`);
  }

  return { comments, requests, request };
}

test('fixture integration: syncPrComments migrates legacy comment, maintains 3 independent comments, stays idempotent, and deletes obsolete ones', async () => {
  const dir = mkdtempSync(join(tmpdir(), 'pr-comment-sync-fixture-'));
  try {
    writeFixtureFiles(dir, {
      'go.mod': 'module example.com/syncfix\n\ngo 1.22\n',
      'README.md': '# Fixture\n',
      'app.go':
        'package main\n\ntype App struct { Helper Helper }\nfunc (a App) Run() string { return a.Helper.Greet() }\n',
      'helper.go':
        'package main\n\ntype Helper struct { Name string }\nfunc (h Helper) Greet() string { return h.Name }\n',
      'nostruct.go': 'package main\n\nfunc Ping() string { return "ok" }\n',
      'app_test.go': 'package main\n',
    });

    const api = createMockCommentApi([
      {
        id: 50,
        body: `${LEGACY_GO_DIAGRAM_COMMENT_MARKER}\n\nold-bundled`,
        user: { login: 'github-actions[bot]' },
      },
    ]);
    const sync = (bodies) => {
      api.requests.length = 0;
      return syncPrComments({
        apiUrl: 'https://api.github.com',
        repository: REPO,
        prNumber: 77,
        token: 'test-token',
        existingComments: [...api.comments],
        request: api.request,
        log: () => {},
        ...bodies,
      });
    };

    const treeBodyV1 = renderCommentBody({
      stackText: 'main ──▶ #77 (feat) ◀ このPR',
      treeHtml: renderFileTree(
        buildFileTree(['README.md', 'app.go', 'helper.go', 'nostruct.go']),
        buildChangedFileMap([{ filename: 'app.go', status: 'modified' }], PR_URL),
      ),
    });
    const reportV1 = collectGoDiagrams(dir, ['app.go']);
    const depBodyV1 = renderGoDepCommentBody(reportV1);
    const classBodyV1 = renderGoClassCommentBody(reportV1);
    assert.ok(depBodyV1 && classBodyV1);

    const run1 = await sync({ treeBody: treeBodyV1, depBody: depBodyV1, classBody: classBodyV1 });
    assert.deepEqual(
      run1.map((a) => `${a.key}:${a.action}`),
      ['structure:create', 'go-dep:create', 'go-class:create', 'go-diagrams-legacy:delete'],
    );
    assert.equal(api.comments.length, 3);
    assert.equal(findExistingComment(api.comments, LEGACY_GO_DIAGRAM_COMMENT_MARKER), null);

    const structureComment = findExistingComment(api.comments, COMMENT_MARKER);
    const depComment = findExistingComment(api.comments, GO_DEP_COMMENT_MARKER);
    const classComment = findExistingComment(api.comments, GO_CLASS_COMMENT_MARKER);
    assert.ok(structureComment && depComment && classComment);
    assert.equal(new Set([structureComment.id, depComment.id, classComment.id]).size, 3);
    assert.equal(depComment.body.includes('```mermaid\ngraph LR'), true);
    assert.equal(depComment.body.includes('classDiagram'), false);
    assert.equal(classComment.body.includes('```mermaid\nclassDiagram'), true);
    assert.equal(classComment.body.includes('graph LR'), false);

    const run2 = await sync({ treeBody: treeBodyV1, depBody: depBodyV1, classBody: classBodyV1 });
    assert.deepEqual(
      run2.map((a) => `${a.key}:${a.action}`),
      ['structure:noop', 'go-dep:noop', 'go-class:noop', 'go-diagrams-legacy:noop'],
    );
    assert.equal(api.requests.length, 0);

    const noStructReport = collectGoDiagrams(dir, ['nostruct.go']);
    const depBodyNoStruct = renderGoDepCommentBody(noStructReport);
    const classBodyNoStruct = renderGoClassCommentBody(noStructReport);
    assert.ok(depBodyNoStruct);
    assert.equal(classBodyNoStruct, null);
    const run3 = await sync({
      treeBody: treeBodyV1,
      depBody: depBodyNoStruct,
      classBody: classBodyNoStruct,
    });
    assert.deepEqual(
      run3.map((a) => `${a.key}:${a.action}`),
      ['structure:noop', 'go-dep:update', 'go-class:delete', 'go-diagrams-legacy:noop'],
    );
    assert.equal(api.comments.length, 2);
    assert.equal(findExistingComment(api.comments, GO_CLASS_COMMENT_MARKER), null);

    const noGoReport = collectGoDiagrams(dir, ['README.md', 'app_test.go']);
    const run4 = await sync({
      treeBody: treeBodyV1,
      depBody: renderGoDepCommentBody(noGoReport),
      classBody: renderGoClassCommentBody(noGoReport),
    });
    assert.deepEqual(
      run4.map((a) => `${a.key}:${a.action}`),
      ['structure:noop', 'go-dep:delete', 'go-class:noop', 'go-diagrams-legacy:noop'],
    );
    assert.equal(api.comments.length, 1);
    assert.ok(findExistingComment(api.comments, COMMENT_MARKER));
    assert.equal(findExistingComment(api.comments, GO_DEP_COMMENT_MARKER), null);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test('fixture integration: scoped Go diagrams include only diff + 1-hop and report cycles in dep comment only', () => {
  const dir = mkdtempSync(join(tmpdir(), 'pr-comment-scope-fixture-'));
  try {
    writeFixtureFiles(dir, {
      'chain/go.mod': 'module example.com/chain\n\ngo 1.22\n',
      'chain/caller.go': 'package chain\n\ntype Caller struct { Target Target }\nfunc Call() { RunTarget() }\n',
      'chain/target.go': 'package chain\n\ntype Target struct { Dep Dep }\nfunc (t *Target) Use(a DepArg) DepArg { return a }\nfunc RunTarget() { RunDep() }\n',
      'chain/dep.go': 'package chain\n\ntype Dep struct { Far Far }\ntype DepArg struct { ID int }\ntype DepHelper struct { Raw string }\nfunc RunDep() { RunFar() }\n',
      'chain/far.go': 'package chain\n\ntype Far struct { Value int }\nfunc RunFar() {}\n',
      'chain/unrelated.go': 'package chain\n\ntype Unrelated struct { Note string }\n',
      'cyclepkg/go.mod': 'module example.com/cyclepkg\n\ngo 1.22\n',
      'cyclepkg/cyc_a.go': 'package cyclepkg\n\nfunc CycA() { CycB() }\n',
      'cyclepkg/cyc_b.go': 'package cyclepkg\n\nfunc CycB() { CycA() }\n',
    });

    const targetReport = collectGoDiagrams(dir, ['chain/target.go']);
    const depBody = renderGoDepCommentBody(targetReport);
    const classBody = renderGoClassCommentBody(targetReport);
    assert.ok(depBody && classBody);
    for (const want of ['["target.go"]', '["caller.go [影響]"]', '["dep.go [影響]"]']) {
      assert.equal(depBody.includes(want), true);
    }
    for (const unwanted of ['far.go', 'unrelated.go', '循環依存を検出']) {
      assert.equal(depBody.includes(unwanted), false);
    }
    for (const want of [GO_CLASS_DIAGRAM_SCOPE_NOTE, 'class Target {', 'class Dep {', 'class DepArg {']) {
      assert.equal(classBody.includes(want), true);
    }
    for (const unwanted of ['class Caller', 'class DepHelper', 'class Far', 'class Unrelated']) {
      assert.equal(classBody.includes(unwanted), false);
    }

    const cycleReport = collectGoDiagrams(dir, ['cyclepkg/cyc_a.go']);
    const cycleDepBody = renderGoDepCommentBody(cycleReport);
    assert.ok(cycleDepBody);
    assert.equal(cycleDepBody.includes('循環依存を検出: `cyc_a.go` ⇄ `cyc_b.go`'), true);
    assert.equal(renderGoClassCommentBody(cycleReport), null);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test('real-repo integration renders separate dep and class comments without nested tildes', () => {
  const transcribeReport = collectGoDiagrams(REPO_ROOT, [
    'plugins/d-tool-set/tools/transcribe/cache.go',
  ]);
  const transcribeDep = renderGoDepCommentBody(transcribeReport);
  const transcribeClass = renderGoClassCommentBody(transcribeReport);
  assert.ok(transcribeDep && transcribeClass);
  assert.equal(transcribeDep.startsWith(`${GO_DEP_COMMENT_MARKER}\n`), true);
  assert.equal(transcribeDep.split('```mermaid').length - 1, 1);
  assert.equal(transcribeDep.includes('["cache.go"]'), true);
  assert.equal(transcribeDep.includes('timecode.go'), false);
  assert.equal(transcribeClass.startsWith(`${GO_CLASS_COMMENT_MARKER}\n`), true);
  assert.equal(transcribeClass.split('```mermaid').length - 1, 1);
  assert.equal(transcribeClass.includes('class FileCache {'), true);
  assert.equal(transcribeClass.includes('~~'), false);

  const goDiagReport = collectGoDiagrams(REPO_ROOT, [
    '.github/scripts/go-diagrams/main.go',
    '.github/scripts/go-diagrams/analyze.go',
    '.github/scripts/go-diagrams/render.go',
    '.github/scripts/go-diagrams/scope.go',
  ]);
  const goDiagDep = renderGoDepCommentBody(goDiagReport);
  const goDiagClass = renderGoClassCommentBody(goDiagReport);
  assert.ok(goDiagDep && goDiagClass);
  assert.equal(goDiagDep.split('```mermaid').length - 1, 1);
  assert.equal(goDiagDep.includes('循環依存を検出: `analyze.go` ⇄ `render.go`'), true);
  assert.equal(goDiagClass.split('```mermaid').length - 1, 1);
  assert.equal(goDiagClass.includes('map~edgeKey, map[string]struct~ edgeSyms'), true);
  assert.equal(goDiagClass.includes('~~'), false);

  const renderOnly = collectGoDiagrams(REPO_ROOT, ['.github/scripts/go-diagrams/render.go']);
  const renderOnlyDep = renderGoDepCommentBody(renderOnly);
  assert.ok(renderOnlyDep?.includes('["analyze.go [影響]"]'));
  assert.equal(renderGoClassCommentBody(renderOnly), null);
});

test('collectGoDiagrams ignores go.work in target repo and GOWORK env', (t) => {
  const dir = mkdtempSync(join(tmpdir(), 'pr-comment-gowork-'));
  const prevGoWork = process.env.GOWORK;
  t.after(() => {
    if (prevGoWork === undefined) {
      delete process.env.GOWORK;
    } else {
      process.env.GOWORK = prevGoWork;
    }
    rmSync(dir, { recursive: true, force: true });
  });

  writeFixtureFiles(dir, {
    'go.work': 'go 1.22\n\nuse ./nonexistent-module\n',
    'go.mod': 'module example.com/gowork\n\ngo 1.22\n',
    'app.go': 'package main\n\ntype App struct { Name string }\n',
  });
  process.env.GOWORK = join(dir, 'go.work');

  const report = collectGoDiagrams(dir, ['app.go']);
  assert.equal(report.packages.length, 1);
  assert.equal(report.packages[0].depGraph.includes('["app.go"]'), true);
});

test('workflow isolates generator checkout on base branch and cancels superseded runs', () => {
  const workflow = readFileSync(
    join(REPO_ROOT, '.github/workflows/pr-structure-comment.yml'),
    'utf8',
  );
  assert.match(workflow, /concurrency:\s*\n\s+group:\s*pr-structure-comment-\$\{\{\s*github\.event\.pull_request\.number\s*\}\}\s*\n\s+cancel-in-progress:\s*true/);
  assert.match(workflow, /ref:\s*\$\{\{\s*github\.event\.repository\.default_branch\s*\}\}[\s\S]*path:\s*_generator/);
  assert.match(workflow, /ref:\s*refs\/pull\/\$\{\{\s*github\.event\.pull_request\.number\s*\}\}\/head[\s\S]*path:\s*_target/);
  assert.match(workflow, /working-directory:\s*_target/);
  assert.match(workflow, /node\s+"?\$\{\{\s*github\.workspace\s*\}\}\/_generator\/\.github\/scripts\/pr-structure-comment\.mjs"?/);
  assert.match(workflow, /GOWORK:\s*['"]?off['"]?/);
});

test('syncPrComments never modifies human comments, removes duplicate bot comments, and avoids same-ID update/delete collisions', async () => {
  const treeBody = `${COMMENT_MARKER}\n\ntree-new`;
  const depBody = `${GO_DEP_COMMENT_MARKER}\n\ndep-new`;
  const api = createMockCommentApi([
    { id: 1, body: `quote ${COMMENT_MARKER}\n${LEGACY_GO_DIAGRAM_COMMENT_MARKER}`, user: { login: 'octocat' } },
    { id: 2, body: `${COMMENT_MARKER}\n${LEGACY_GO_DIAGRAM_COMMENT_MARKER}\nold`, user: { login: 'github-actions[bot]' } },
    { id: 3, body: `${GO_DEP_COMMENT_MARKER}\ndup-1`, user: { login: 'github-actions[bot]' } },
    { id: 4, body: `${GO_DEP_COMMENT_MARKER}\ndup-2`, user: { login: 'github-actions[bot]' } },
    { id: 5, body: `${GO_CLASS_COMMENT_MARKER}\n${LEGACY_GO_DIAGRAM_COMMENT_MARKER}`, user: { login: 'github-actions[bot]' } },
  ]);

  const actions = await syncPrComments({
    apiUrl: 'https://api.github.com',
    repository: REPO,
    prNumber: 88,
    token: 'test-token',
    existingComments: [...api.comments],
    treeBody,
    depBody,
    classBody: null,
    request: api.request,
    log: () => {},
  });

  const idsTouched = actions.filter((a) => a.action === 'update' || a.action === 'delete').map((a) => a.commentId);
  assert.equal(new Set(idsTouched).size, idsTouched.length);
  assert.equal(api.comments.find((c) => c.id === 1)?.body, `quote ${COMMENT_MARKER}\n${LEGACY_GO_DIAGRAM_COMMENT_MARKER}`);
  assert.equal(api.comments.find((c) => c.id === 2)?.body, treeBody);
  assert.deepEqual(
    api.comments.filter((c) => c.user.login === 'github-actions[bot]').map((c) => c.id),
    [2, 3],
  );
  assert.equal(api.comments.find((c) => c.id === 3)?.body, depBody);
});

test('buildPrCommentBodies keeps tree comment and degrades diagram section on broken Go files or generator failure', (t) => {
  const dir = mkdtempSync(join(tmpdir(), 'pr-comment-broken-go-'));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  writeFixtureFiles(dir, {
    'go.mod': 'module example.com/broken\n\ngo 1.22\n',
    'good.go': 'package broken\n\ntype Good struct { ID int }\n',
    'wip.go': 'package broken\n\nfunc Broken( {\n',
  });
  const base = {
    rootDir: dir, trackedFiles: ['go.mod', 'good.go', 'wip.go'],
    openPrs: [{ number: 9, head: 'wip', base: 'main' }], currentPrNumber: 9, defaultBranch: 'main', warn: () => {},
  };

  const wipOnly = buildPrCommentBodies({ ...base, changedFileMap: buildChangedFileMap([{ filename: 'wip.go', status: 'modified' }], PR_URL) });
  assert.equal(wipOnly.treeBody.includes('wip.go ◀ [M]') && wipOnly.treeBody.includes('## Go 図') && wipOnly.treeBody.includes('`wip.go`'), true);
  assert.equal(wipOnly.depBody, null);
  assert.equal(wipOnly.classBody, null);

  const partial = buildPrCommentBodies({ ...base, changedFileMap: buildChangedFileMap([{ filename: 'good.go', status: 'modified' }], PR_URL) });
  assert.equal(partial.treeBody.includes('## Go 図'), false);
  assert.equal(partial.depBody?.includes('["good.go"]') && partial.depBody?.includes('`wip.go`'), true);

  const failed = buildPrCommentBodies({
    ...base,
    changedFileMap: buildChangedFileMap([{ filename: 'good.go', status: 'modified' }], PR_URL),
    collect: () => { throw new Error('go crashed'); },
  });
  assert.equal(failed.treeBody.includes('good.go ◀ [M]') && failed.treeBody.includes('## Go 図'), true);
  assert.equal(failed.depBody, null);
  assert.equal(failed.classBody, null);

  const mixed = buildPrCommentBodies({
    ...base, changedFileMap: buildChangedFileMap([{ filename: 'good.go', status: 'modified' }], PR_URL),
    collect: () => ({
      packages: [
        { dir: 'modA', depGraph: '', classDiagram: '', cycles: [], skippedFiles: ['modA/wip`<!--.go'] },
        { dir: 'modB', depGraph: 'graph LR\n    f0["ok.go"]', classDiagram: '', cycles: [] },
      ],
    }),
  });
  assert.equal(mixed.treeBody.includes('## Go 図') && mixed.treeBody.includes('`modA/wip__!--.go`'), true);
  assert.equal(mixed.depBody?.includes('["ok.go"]'), true);
});

test('comment renderers clamp oversized diagrams and file trees to GitHub 65536-char limit with note', () => {
  const limit = 65536;
  const bigGraph = `graph LR\n${Array.from({ length: 2000 }, (_, i) => `    f${i}["pkg/very_long_filename_${i}.go"]`).join('\n')}`;

  const singleDep = renderGoDepCommentBody({
    packages: [{ dir: 'pkg/huge', depGraph: bigGraph, classDiagram: '', cycles: [] }],
  });
  assert.ok(singleDep);
  assert.equal(singleDep.length <= limit, true, `expected <= ${limit}, got ${singleDep.length}`);
  assert.equal(singleDep.startsWith(`${GO_DEP_COMMENT_MARKER}\n`), true);
  assert.equal(singleDep.includes('65,536'), true);
  assert.equal((singleDep.match(/```/g) ?? []).length % 2, 0);

  const multiDep = renderGoDepCommentBody({
    packages: [
      { dir: 'pkg/small', depGraph: 'graph LR\n    f0["a.go"]', classDiagram: '', cycles: [] },
      { dir: 'pkg/huge', depGraph: bigGraph, classDiagram: '', cycles: [] },
    ],
  });
  assert.ok(multiDep);
  assert.equal(multiDep.length <= limit, true, `expected <= ${limit}, got ${multiDep.length}`);
  assert.equal(multiDep.includes('### `pkg/small`') && multiDep.includes('65,536'), true);
  assert.equal(multiDep.includes('### `pkg/huge`'), false);
  assert.equal((multiDep.match(/```/g) ?? []).length % 2, 0);

  const bigTreeHtml = ['.', ...Array.from({ length: 1200 }, (_, i) => `├── <a href="${PR_URL}/files#diff-${i}">file_${i}.go ◀ [M]</a>`)].join('\n');
  const treeBody = renderCommentBody({ treeHtml: bigTreeHtml, stackText: 'main ──▶ #1 (big) ◀ このPR' });
  assert.equal(treeBody.length <= limit, true, `expected <= ${limit}, got ${treeBody.length}`);
  assert.equal(treeBody.startsWith(`${COMMENT_MARKER}\n`), true);
  assert.equal(treeBody.includes('</code></pre>') && treeBody.includes('65,536'), true);

  const bigStack = Array.from({ length: 1500 }, (_, i) => `├──▶ #${i} (branch-${'x'.repeat(40)}-${i})`).join('\n');
  const stackBody = renderCommentBody({ treeHtml: '.\n└── a.go', stackText: bigStack, goDiagramNote: 'x'.repeat(3000) });
  assert.equal(stackBody.length <= limit, true, `expected <= ${limit}, got ${stackBody.length}`);
  assert.equal((stackBody.match(/```/g) ?? []).length % 2, 0);
  assert.equal(stackBody.includes('</code></pre>') && stackBody.includes('## Go 図') && stackBody.includes('65,536'), true);
});
