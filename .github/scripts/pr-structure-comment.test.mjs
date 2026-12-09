import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import test from 'node:test';
import assert from 'node:assert/strict';

import {
  COMMENT_MARKER,
  GO_DIAGRAM_COMMENT_MARKER,
  GO_DIAGRAM_SCOPE_NOTE,
  buildChangedFileMap,
  buildDiffAnchor,
  buildDiffUrl,
  buildFileTree,
  collectGoDiagrams,
  findExistingComment,
  formatCycle,
  normalizePullRequest,
  planCommentAction,
  planCommentActions,
  readEventContext,
  renderCommentBody,
  renderFileTree,
  renderGoDiagramCommentBody,
  renderGoDiagramSections,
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
  assert.equal(body.includes(GO_DIAGRAM_COMMENT_MARKER), false);
  assert.equal(body.includes('## ファイル依存関係'), false);
  assert.equal(body.includes('## 型の図'), false);
});

test('findExistingComment locates matching comment, prefers github-actions[bot], and returns null when absent', () => {
  assert.equal(findExistingComment([{ id: 1, body: 'unrelated', user: { login: 'octocat' } }]), null);

  const single = findExistingComment([
    { id: 10, body: `${COMMENT_MARKER}\nold`, user: { login: 'octocat' } },
  ]);
  assert.deepEqual(single, { id: 10, body: `${COMMENT_MARKER}\nold` });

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

test('formatCycle formats 2-node mutual cycles, 3+-node cycles as plain backticks, and handles empty input', () => {
  assert.equal(formatCycle(['cache.go', 'pipeline.go']), '`cache.go` ⇄ `pipeline.go`');
  assert.equal(formatCycle(['a.go', 'b.go', 'c.go']), '`a.go` → `b.go` → `c.go` → `a.go`');
  assert.equal(formatCycle([]), '');
  assert.equal(formatCycle(null), '');
});

test('renderGoDiagramCommentBody returns null when goReport is undefined, null, or has no packages with depGraph', () => {
  for (const goReport of [
    undefined,
    null,
    { packages: [] },
    { packages: [{ dir: 'pkg/empty', depGraph: '   ', classDiagram: '', cycles: [] }] },
  ]) {
    assert.equal(renderGoDiagramSections(goReport), '');
    assert.equal(renderGoDiagramCommentBody(goReport), null);
  }
});

test('renderGoDiagramCommentBody and renderCommentBody keep tree and Go diagrams in separate marked bodies', () => {
  const goReport = {
    packages: [
      {
        dir: 'plugins/d-tool-set/tools/transcribe',
        depGraph: [
          'graph LR',
          '    f0["cache.go"]',
          '    f1["pipeline.go [影響]"]',
          '    f0 -->|"Pipeline"| f1',
          '    f1 -->|"Load"| f0',
        ].join('\n'),
        classDiagram: [
          'classDiagram',
          '    class Cache {',
          '        -string dir',
          '        +Load(key string) error',
          '    }',
          '    class Pipeline {',
          '        +Run() error',
          '    }',
          '    Pipeline ..> Cache : Run',
        ].join('\n'),
        cycles: [['cache.go', 'pipeline.go']],
      },
    ],
  };

  const expectedSections = [
    '## ファイル依存関係',
    '',
    '対象: `plugins/d-tool-set/tools/transcribe`',
    '',
    GO_DIAGRAM_SCOPE_NOTE,
    '',
    '```mermaid',
    'graph LR',
    '    f0["cache.go"]',
    '    f1["pipeline.go [影響]"]',
    '    f0 -->|"Pipeline"| f1',
    '    f1 -->|"Load"| f0',
    '```',
    '',
    '循環依存を検出: `cache.go` ⇄ `pipeline.go`',
    '',
    '## 型の図',
    '',
    '```mermaid',
    'classDiagram',
    '    class Cache {',
    '        -string dir',
    '        +Load(key string) error',
    '    }',
    '    class Pipeline {',
    '        +Run() error',
    '    }',
    '    Pipeline ..> Cache : Run',
    '```',
  ].join('\n');

  assert.equal(renderGoDiagramSections(goReport), expectedSections);

  const diagramBody = renderGoDiagramCommentBody(goReport);
  assert.equal(diagramBody, `${GO_DIAGRAM_COMMENT_MARKER}\n\n${expectedSections}`);
  assert.equal(diagramBody.startsWith(`${GO_DIAGRAM_COMMENT_MARKER}\n`), true);
  assert.equal(diagramBody.includes(COMMENT_MARKER), false);
  assert.equal(diagramBody.includes('## リポジトリ構成'), false);

  const cacheUrl = buildDiffUrl(PR_URL, 'plugins/d-tool-set/tools/transcribe/cache.go');
  const treeHtml = [
    '.',
    `└── <a href="${cacheUrl}">cache.go ◀ [M]</a>`,
  ].join('\n');
  const treeBody = renderCommentBody({
    stackText: 'main ──▶ #5 (pr-diagram-workflow) ◀ このPR',
    treeHtml,
  });
  assert.equal(treeBody.startsWith(`${COMMENT_MARKER}\n`), true);
  assert.equal(treeBody.includes(GO_DIAGRAM_COMMENT_MARKER), false);
  assert.equal(treeBody.includes('## ファイル依存関係'), false);

  const comments = [
    { id: 41, body: treeBody, user: { login: 'github-actions[bot]' } },
    { id: 42, body: diagramBody, user: { login: 'github-actions[bot]' } },
  ];
  assert.deepEqual(findExistingComment(comments, COMMENT_MARKER), { id: 41, body: treeBody });
  assert.deepEqual(findExistingComment(comments, GO_DIAGRAM_COMMENT_MARKER), {
    id: 42,
    body: diagramBody,
  });
});

test('planCommentAction and planCommentActions model create, update, delete, noop, and legacy combined comment migration', () => {
  const treeBody = `${COMMENT_MARKER}\n\ntree-v2`;
  const diagramBody = `${GO_DIAGRAM_COMMENT_MARKER}\n\ndiagrams-v1`;

  assert.deepEqual(
    planCommentAction([], { key: 'go-diagrams', marker: GO_DIAGRAM_COMMENT_MARKER, body: null }),
    { key: 'go-diagrams', marker: GO_DIAGRAM_COMMENT_MARKER, action: 'noop', commentId: null },
  );
  assert.deepEqual(
    planCommentAction([], { key: 'structure', marker: COMMENT_MARKER, body: treeBody }),
    { key: 'structure', marker: COMMENT_MARKER, action: 'create', body: treeBody },
  );
  assert.deepEqual(
    planCommentAction(
      [{ id: 11, body: treeBody, user: { login: 'github-actions[bot]' } }],
      { key: 'structure', marker: COMMENT_MARKER, body: treeBody },
    ),
    { key: 'structure', marker: COMMENT_MARKER, action: 'noop', commentId: 11 },
  );
  assert.deepEqual(
    planCommentAction(
      [{ id: 11, body: `${COMMENT_MARKER}\n\ntree-v1`, user: { login: 'github-actions[bot]' } }],
      { key: 'structure', marker: COMMENT_MARKER, body: treeBody },
    ),
    { key: 'structure', marker: COMMENT_MARKER, action: 'update', commentId: 11, body: treeBody },
  );
  assert.deepEqual(
    planCommentAction(
      [{ id: 12, body: diagramBody, user: { login: 'github-actions[bot]' } }],
      { key: 'go-diagrams', marker: GO_DIAGRAM_COMMENT_MARKER, body: null },
    ),
    { key: 'go-diagrams', marker: GO_DIAGRAM_COMMENT_MARKER, action: 'delete', commentId: 12 },
  );

  const legacyCombinedComments = [
    {
      id: 99,
      body: `${COMMENT_MARKER}\n\nold-tree\n\n## ファイル依存関係\n\nold-diagram`,
      user: { login: 'github-actions[bot]' },
    },
  ];
  assert.deepEqual(
    planCommentActions(legacyCombinedComments, { treeBody, diagramBody }),
    [
      { key: 'structure', marker: COMMENT_MARKER, action: 'update', commentId: 99, body: treeBody },
      {
        key: 'go-diagrams',
        marker: GO_DIAGRAM_COMMENT_MARKER,
        action: 'create',
        body: diagramBody,
      },
    ],
  );
});

test('renderGoDiagramSections handles multiple cycles, no structs, and single packages without cycles', () => {
  const multiCycleReport = {
    packages: [
      {
        dir: 'tools/sample',
        depGraph: [
          'graph LR',
          '    f0["a.go"]',
          '    f1["b.go [影響]"]',
          '    f2["c.go [影響]"]',
          '    f0 -->|"B"| f1',
          '    f1 -->|"A"| f0',
          '    f1 -->|"C"| f2',
          '    f2 -->|"A"| f0',
        ].join('\n'),
        classDiagram: '',
        cycles: [
          ['a.go', 'b.go'],
          ['a.go', 'b.go', 'c.go'],
        ],
      },
    ],
  };

  const expectedMultiCycle = [
    '## ファイル依存関係',
    '',
    '対象: `tools/sample`',
    '',
    GO_DIAGRAM_SCOPE_NOTE,
    '',
    '```mermaid',
    'graph LR',
    '    f0["a.go"]',
    '    f1["b.go [影響]"]',
    '    f2["c.go [影響]"]',
    '    f0 -->|"B"| f1',
    '    f1 -->|"A"| f0',
    '    f1 -->|"C"| f2',
    '    f2 -->|"A"| f0',
    '```',
    '',
    '循環依存を検出:',
    '- `a.go` ⇄ `b.go`',
    '- `a.go` → `b.go` → `c.go` → `a.go`',
  ].join('\n');

  assert.equal(renderGoDiagramSections(multiCycleReport), expectedMultiCycle);

  const acyclicStructReport = {
    packages: [
      {
        dir: 'tools/clean',
        depGraph: [
          'graph LR',
          '    f0["main.go"]',
          '    f1["types.go [影響]"]',
          '    f0 -->|"Flags"| f1',
        ].join('\n'),
        classDiagram: ['classDiagram', '    class Flags {', '        +bool Verbose', '    }'].join(
          '\n',
        ),
        cycles: [],
      },
    ],
  };

  assert.equal(
    renderGoDiagramSections(acyclicStructReport),
    [
      '## ファイル依存関係',
      '',
      '対象: `tools/clean`',
      '',
      GO_DIAGRAM_SCOPE_NOTE,
      '',
      '```mermaid',
      'graph LR',
      '    f0["main.go"]',
      '    f1["types.go [影響]"]',
      '    f0 -->|"Flags"| f1',
      '```',
      '',
      '## 型の図',
      '',
      '```mermaid',
      'classDiagram',
      '    class Flags {',
      '        +bool Verbose',
      '    }',
      '```',
    ].join('\n'),
  );
});

test('renderGoDiagramSections renders multiple packages with subheadings, single scope note, plain cycles, and omits packages or section without structs', () => {
  const mixedStructsReport = {
    packages: [
      {
        dir: 'cmd/app',
        depGraph: [
          'graph LR',
          '    f0["config.go [影響]"]',
          '    f1["main.go"]',
          '    f1 -->|"LoadConfig"| f0',
        ].join('\n'),
        classDiagram: '',
        cycles: [],
      },
      {
        dir: 'internal/core',
        depGraph: [
          'graph LR',
          '    f0["a.go"]',
          '    f1["b.go [影響]"]',
          '    f0 -->|"B"| f1',
          '    f1 -->|"A"| f0',
        ].join('\n'),
        classDiagram: [
          'classDiagram',
          '    class Engine',
          '    class Store',
          '    Engine *-- Store',
        ].join('\n'),
        cycles: [['a.go', 'b.go']],
      },
    ],
  };

  const expectedMixed = [
    '## ファイル依存関係',
    '',
    GO_DIAGRAM_SCOPE_NOTE,
    '',
    '### `cmd/app`',
    '',
    '```mermaid',
    'graph LR',
    '    f0["config.go [影響]"]',
    '    f1["main.go"]',
    '    f1 -->|"LoadConfig"| f0',
    '```',
    '',
    '### `internal/core`',
    '',
    '```mermaid',
    'graph LR',
    '    f0["a.go"]',
    '    f1["b.go [影響]"]',
    '    f0 -->|"B"| f1',
    '    f1 -->|"A"| f0',
    '```',
    '',
    '循環依存を検出: `a.go` ⇄ `b.go`',
    '',
    '## 型の図',
    '',
    '### `internal/core`',
    '',
    '```mermaid',
    'classDiagram',
    '    class Engine',
    '    class Store',
    '    Engine *-- Store',
    '```',
  ].join('\n');

  assert.equal(renderGoDiagramSections(mixedStructsReport), expectedMixed);

  const noStructsReport = {
    packages: [
      {
        dir: 'pkg/alpha',
        depGraph: 'graph LR\n    f0["a.go"]',
        classDiagram: '',
        cycles: [],
      },
      {
        dir: 'pkg/beta',
        depGraph: 'graph LR\n    f0["b.go"]',
        classDiagram: '',
        cycles: [],
      },
    ],
  };

  const renderedNoStructs = renderGoDiagramSections(noStructsReport);
  assert.equal(renderedNoStructs.includes('## 型の図'), false);
  assert.equal(renderedNoStructs.includes('### `pkg/alpha`'), true);
  assert.equal(renderedNoStructs.includes('### `pkg/beta`'), true);
});

test('collectGoDiagrams returns empty packages without invoking go when no non-test Go files changed', () => {
  assert.deepEqual(collectGoDiagrams('/nonexistent/root', []), { packages: [] });
  assert.deepEqual(collectGoDiagrams('/nonexistent/root', ['README.md', 'docs/guide.md']), {
    packages: [],
  });
  assert.deepEqual(
    collectGoDiagrams('/nonexistent/root', [
      'plugins/d-tool-set/tools/transcribe/main_test.go',
      '.github/scripts/go-diagrams/analyze_test.go',
    ]),
    { packages: [] },
  );
});

function writeFixtureFiles(rootDir, files) {
  for (const [relPath, content] of Object.entries(files)) {
    const fullPath = join(rootDir, relPath);
    mkdirSync(dirname(fullPath), { recursive: true });
    writeFileSync(fullPath, content, 'utf8');
  }
}

function createMockCommentApi() {
  let nextId = 100;
  const comments = [];
  const requests = [];

  async function request(url, { method = 'GET', body } = {}) {
    requests.push({ method, url, body });

    if (method === 'POST') {
      const created = {
        id: nextId++,
        body: body.body,
        user: { login: 'github-actions[bot]' },
      };
      comments.push(created);
      return { ok: true, status: 201 };
    }

    if (method === 'PATCH') {
      const id = Number(url.split('/').pop());
      const target = comments.find((comment) => comment.id === id);
      assert.ok(target, `PATCH target comment ${id} must exist`);
      target.body = body.body;
      return { ok: true, status: 200 };
    }

    if (method === 'DELETE') {
      const id = Number(url.split('/').pop());
      const index = comments.findIndex((comment) => comment.id === id);
      assert.notEqual(index, -1, `DELETE target comment ${id} must exist`);
      comments.splice(index, 1);
      return { ok: true, status: 204 };
    }

    throw new Error(`Unexpected method: ${method}`);
  }

  return { comments, requests, request };
}

test('fixture integration: syncPrComments separates tree and Go diagram comments, stays idempotent, updates independently, and deletes stale diagram comments', async () => {
  const dir = mkdtempSync(join(tmpdir(), 'pr-comment-sync-fixture-'));
  try {
    writeFixtureFiles(dir, {
      'go.mod': 'module example.com/syncfix\n\ngo 1.22\n',
      'README.md': '# Fixture\n',
      'app.go': [
        'package main',
        '',
        'type App struct {',
        '	Helper Helper',
        '}',
        '',
        'func (a App) Run() string {',
        '	return a.Helper.Greet()',
        '}',
      ].join('\n'),
      'helper.go': [
        'package main',
        '',
        'type Helper struct {',
        '	Name string',
        '}',
        '',
        'func (h Helper) Greet() string {',
        '	return h.Name',
        '}',
      ].join('\n'),
      'leaf.go': [
        'package main',
        '',
        'type Leaf struct {',
        '	Count int',
        '}',
      ].join('\n'),
      'app_test.go': 'package main\n',
    });

    const api = createMockCommentApi();
    const baseSync = {
      apiUrl: 'https://api.github.com',
      repository: REPO,
      prNumber: 77,
      token: 'test-token',
      request: api.request,
      log: () => {},
    };

    const treeBodyV1 = renderCommentBody({
      stackText: 'main ──▶ #77 (feat) ◀ このPR',
      treeHtml: renderFileTree(
        buildFileTree(['README.md', 'app.go', 'helper.go', 'leaf.go']),
        buildChangedFileMap([{ filename: 'app.go', status: 'modified' }], PR_URL),
      ),
    });
    const diagramBodyV1 = renderGoDiagramCommentBody(collectGoDiagrams(dir, ['app.go']));
    assert.ok(diagramBodyV1);

    const run1 = await syncPrComments({
      ...baseSync,
      existingComments: [...api.comments],
      treeBody: treeBodyV1,
      diagramBody: diagramBodyV1,
    });
    assert.deepEqual(
      run1.map((a) => `${a.key}:${a.action}`),
      ['structure:create', 'go-diagrams:create'],
    );
    assert.equal(api.requests.length, 2);
    assert.equal(api.comments.length, 2);

    const structureComment = findExistingComment(api.comments, COMMENT_MARKER);
    const diagramComment = findExistingComment(api.comments, GO_DIAGRAM_COMMENT_MARKER);
    assert.ok(structureComment);
    assert.ok(diagramComment);
    assert.notEqual(structureComment.id, diagramComment.id);
    assert.equal(structureComment.body.includes('## リポジトリ構成'), true);
    assert.equal(structureComment.body.includes(GO_DIAGRAM_COMMENT_MARKER), false);
    assert.equal(structureComment.body.includes('## ファイル依存関係'), false);
    assert.equal(structureComment.body.includes('## 型の図'), false);
    assert.equal(diagramComment.body.includes(COMMENT_MARKER), false);
    assert.equal(diagramComment.body.includes('## リポジトリ構成'), false);
    assert.equal(diagramComment.body.includes('```mermaid\ngraph LR'), true);
    assert.equal(diagramComment.body.includes('```mermaid\nclassDiagram'), true);

    api.requests.length = 0;
    const run2 = await syncPrComments({
      ...baseSync,
      existingComments: [...api.comments],
      treeBody: treeBodyV1,
      diagramBody: diagramBodyV1,
    });
    assert.deepEqual(
      run2.map((a) => `${a.key}:${a.action}`),
      ['structure:noop', 'go-diagrams:noop'],
    );
    assert.equal(api.requests.length, 0);
    assert.equal(api.comments.length, 2);

    const treeBodyV2 = renderCommentBody({
      stackText: 'main ──▶ #77 (feat) ◀ このPR',
      treeHtml: renderFileTree(
        buildFileTree(['README.md', 'app.go', 'helper.go', 'leaf.go']),
        buildChangedFileMap(
          [
            { filename: 'README.md', status: 'modified' },
            { filename: 'app.go', status: 'modified' },
          ],
          PR_URL,
        ),
      ),
    });
    api.requests.length = 0;
    const run3 = await syncPrComments({
      ...baseSync,
      existingComments: [...api.comments],
      treeBody: treeBodyV2,
      diagramBody: diagramBodyV1,
    });
    assert.deepEqual(
      run3.map((a) => `${a.key}:${a.action}`),
      ['structure:update', 'go-diagrams:noop'],
    );
    assert.equal(api.requests.length, 1);
    assert.equal(api.requests[0].method, 'PATCH');
    assert.equal(
      api.requests[0].url,
      `https://api.github.com/repos/${REPO}/issues/comments/${structureComment.id}`,
    );
    assert.equal(api.comments.length, 2);

    const diagramBodyV2 = renderGoDiagramCommentBody(collectGoDiagrams(dir, ['leaf.go']));
    assert.ok(diagramBodyV2);
    assert.notEqual(diagramBodyV2, diagramBodyV1);
    api.requests.length = 0;
    const run4 = await syncPrComments({
      ...baseSync,
      existingComments: [...api.comments],
      treeBody: treeBodyV2,
      diagramBody: diagramBodyV2,
    });
    assert.deepEqual(
      run4.map((a) => `${a.key}:${a.action}`),
      ['structure:noop', 'go-diagrams:update'],
    );
    assert.equal(api.requests.length, 1);
    assert.equal(api.requests[0].method, 'PATCH');
    assert.equal(
      api.requests[0].url,
      `https://api.github.com/repos/${REPO}/issues/comments/${diagramComment.id}`,
    );
    assert.equal(api.comments.length, 2);

    const noGoDiagramBody = renderGoDiagramCommentBody(
      collectGoDiagrams(dir, ['README.md', 'app_test.go']),
    );
    assert.equal(noGoDiagramBody, null);
    api.requests.length = 0;
    const run5 = await syncPrComments({
      ...baseSync,
      existingComments: [...api.comments],
      treeBody: treeBodyV2,
      diagramBody: noGoDiagramBody,
    });
    assert.deepEqual(
      run5.map((a) => `${a.key}:${a.action}`),
      ['structure:noop', 'go-diagrams:delete'],
    );
    assert.equal(api.requests.length, 1);
    assert.equal(api.requests[0].method, 'DELETE');
    assert.equal(
      api.requests[0].url,
      `https://api.github.com/repos/${REPO}/issues/comments/${diagramComment.id}`,
    );
    assert.equal(api.comments.length, 1);
    assert.equal(findExistingComment(api.comments, GO_DIAGRAM_COMMENT_MARKER), null);
    assert.ok(findExistingComment(api.comments, COMMENT_MARKER));

    const freshApi = createMockCommentApi();
    const runFreshNoGo = await syncPrComments({
      ...baseSync,
      request: freshApi.request,
      existingComments: [],
      treeBody: treeBodyV2,
      diagramBody: noGoDiagramBody,
    });
    assert.deepEqual(
      runFreshNoGo.map((a) => `${a.key}:${a.action}`),
      ['structure:create', 'go-diagrams:noop'],
    );
    assert.equal(freshApi.requests.length, 1);
    assert.equal(freshApi.requests[0].method, 'POST');
    assert.equal(freshApi.comments.length, 1);
    assert.ok(findExistingComment(freshApi.comments, COMMENT_MARKER));
    assert.equal(findExistingComment(freshApi.comments, GO_DIAGRAM_COMMENT_MARKER), null);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test('fixture integration: scoped Go diagram includes only diff file + 1-hop deps/dependents and reports cycles', () => {
  const dir = mkdtempSync(join(tmpdir(), 'pr-comment-scope-fixture-'));
  try {
    writeFixtureFiles(dir, {
      'chain/go.mod': 'module example.com/chain\n\ngo 1.22\n',
      'chain/caller.go': [
        'package chain',
        '',
        'type Caller struct {',
        '	Target Target',
        '}',
        '',
        'func Call() { RunTarget() }',
      ].join('\n'),
      'chain/target.go': [
        'package chain',
        '',
        'type Target struct {',
        '	Dep Dep',
        '}',
        '',
        'func RunTarget() { RunDep() }',
      ].join('\n'),
      'chain/dep.go': [
        'package chain',
        '',
        'type Dep struct {',
        '	Far Far',
        '}',
        '',
        'func RunDep() { RunFar() }',
      ].join('\n'),
      'chain/far.go': [
        'package chain',
        '',
        'type Far struct {',
        '	Value int',
        '}',
        '',
        'func RunFar() {}',
      ].join('\n'),
      'chain/unrelated.go': [
        'package chain',
        '',
        'type Unrelated struct {',
        '	Note string',
        '}',
      ].join('\n'),
      'cyclepkg/go.mod': 'module example.com/cyclepkg\n\ngo 1.22\n',
      'cyclepkg/cyc_a.go': 'package cyclepkg\n\nfunc CycA() { CycB() }\n',
      'cyclepkg/cyc_b.go': 'package cyclepkg\n\nfunc CycB() { CycA() }\n',
    });

    const targetBody = renderGoDiagramCommentBody(collectGoDiagrams(dir, ['chain/target.go']));
    assert.ok(targetBody);
    assert.equal(targetBody.startsWith(`${GO_DIAGRAM_COMMENT_MARKER}\n`), true);
    assert.equal(targetBody.includes('["target.go"]'), true);
    assert.equal(targetBody.includes('["caller.go [影響]"]'), true);
    assert.equal(targetBody.includes('["dep.go [影響]"]'), true);
    assert.equal(targetBody.includes('far.go'), false);
    assert.equal(targetBody.includes('unrelated.go'), false);
    assert.equal(targetBody.includes('class Caller {'), true);
    assert.equal(targetBody.includes('class Target {'), true);
    assert.equal(targetBody.includes('class Dep {'), true);
    assert.equal(targetBody.includes('class Far'), false);
    assert.equal(targetBody.includes('class Unrelated'), false);
    assert.equal(targetBody.includes('循環依存を検出'), false);

    const cycleBody = renderGoDiagramCommentBody(collectGoDiagrams(dir, ['cyclepkg/cyc_a.go']));
    assert.ok(cycleBody);
    assert.equal(cycleBody.includes('["cyc_a.go"]'), true);
    assert.equal(cycleBody.includes('["cyc_b.go [影響]"]'), true);
    assert.equal(cycleBody.includes('循環依存を検出: `cyc_a.go` ⇄ `cyc_b.go`'), true);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test('collectGoDiagrams + renderGoDiagramCommentBody integration renders real-repo Mermaid blocks without nested tildes', () => {
  const transcribeReport = collectGoDiagrams(REPO_ROOT, [
    'plugins/d-tool-set/tools/transcribe/cache.go',
  ]);
  assert.equal(transcribeReport.packages.length, 1);
  assert.equal(transcribeReport.packages[0].dir, 'plugins/d-tool-set/tools/transcribe');

  const transcribeComment = renderGoDiagramCommentBody(transcribeReport);
  assert.ok(transcribeComment);
  assert.equal(transcribeComment.startsWith(`${GO_DIAGRAM_COMMENT_MARKER}\n`), true);
  assert.equal(transcribeComment.split('```mermaid').length - 1, 2);
  assert.equal(transcribeComment.includes('```mermaid\ngraph LR'), true);
  assert.equal(transcribeComment.includes('```mermaid\nclassDiagram'), true);
  assert.equal(transcribeComment.includes(GO_DIAGRAM_SCOPE_NOTE), true);
  assert.equal(transcribeComment.includes('["cache.go"]'), true);
  assert.equal(transcribeComment.includes('timecode.go'), false);
  assert.equal(transcribeComment.includes('class FileCache {'), true);
  assert.equal(transcribeComment.includes('~~'), false);

  const goDiagramsReport = collectGoDiagrams(REPO_ROOT, [
    '.github/scripts/go-diagrams/main.go',
    '.github/scripts/go-diagrams/analyze.go',
    '.github/scripts/go-diagrams/render.go',
    '.github/scripts/go-diagrams/scope.go',
  ]);
  assert.equal(goDiagramsReport.packages.length, 1);
  assert.equal(goDiagramsReport.packages[0].dir, '.github/scripts/go-diagrams');

  const goDiagramsComment = renderGoDiagramCommentBody(goDiagramsReport);
  assert.ok(goDiagramsComment);
  assert.equal(goDiagramsComment.startsWith(`${GO_DIAGRAM_COMMENT_MARKER}\n`), true);
  assert.equal(goDiagramsComment.split('```mermaid').length - 1, 2);
  assert.equal(goDiagramsComment.includes('analyze.go'), true);
  assert.equal(goDiagramsComment.includes('main.go'), true);
  assert.equal(goDiagramsComment.includes('render.go'), true);
  assert.equal(goDiagramsComment.includes('scope.go'), true);
  assert.equal(goDiagramsComment.includes('transcribe'), false);
  assert.equal(goDiagramsComment.includes('~~'), false);
  assert.equal(goDiagramsComment.includes('class RepoReport {'), true);
  assert.equal(goDiagramsComment.includes('RepoReport *-- PackageReport'), true);
  assert.equal(goDiagramsComment.includes('map~edgeKey, map[string]struct~ edgeSyms'), true);
  assert.equal(goDiagramsComment.includes('... (+'), true);
});
