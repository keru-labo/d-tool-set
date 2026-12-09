import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import test from 'node:test';
import assert from 'node:assert/strict';

import {
  COMMENT_MARKER,
  GO_DIAGRAM_SCOPE_NOTE,
  buildChangedFileMap,
  buildDiffAnchor,
  buildDiffUrl,
  buildFileTree,
  collectGoDiagrams,
  findExistingComment,
  formatCycle,
  normalizePullRequest,
  readEventContext,
  renderCommentBody,
  renderDiffLinksLine,
  renderFileTree,
  renderGoDiagramSections,
  renderStackDiagram,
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

test('formatCycle formats 2-node mutual cycles, 3+-node cycles, links diff files, and handles empty input', () => {
  assert.equal(formatCycle(['cache.go', 'pipeline.go']), '`cache.go` ⇄ `pipeline.go`');
  assert.equal(formatCycle(['a.go', 'b.go', 'c.go']), '`a.go` → `b.go` → `c.go` → `a.go`');
  assert.equal(formatCycle([]), '');
  assert.equal(formatCycle(null), '');

  const fileByLabel = new Map([
    ['cache.go', { label: 'cache.go', path: 'pkg/cache.go', inDiff: true }],
    ['pipeline.go', { label: 'pipeline.go', path: 'pkg/pipeline.go', inDiff: false }],
    ['runner.go', { label: 'runner.go', path: 'pkg/runner.go', inDiff: true }],
  ]);
  const changedFileMap = buildChangedFileMap(
    [
      { filename: 'pkg/cache.go', status: 'modified' },
      { filename: 'pkg/runner.go', status: 'added' },
    ],
    PR_URL,
  );
  const cacheUrl = buildDiffUrl(PR_URL, 'pkg/cache.go');
  const runnerUrl = buildDiffUrl(PR_URL, 'pkg/runner.go');

  assert.equal(
    formatCycle(['cache.go', 'pipeline.go'], fileByLabel, changedFileMap),
    `[\`cache.go\`](${cacheUrl}) ⇄ \`pipeline.go\``,
  );
  assert.equal(
    formatCycle(['cache.go', 'pipeline.go', 'runner.go'], fileByLabel, changedFileMap),
    `[\`cache.go\`](${cacheUrl}) → \`pipeline.go\` → [\`runner.go\`](${runnerUrl}) → [\`cache.go\`](${cacheUrl})`,
  );
});

test('renderDiffLinksLine formats diff file links, skips impact and unmapped files, deduplicates, and returns empty when none', () => {
  const changedFileMap = buildChangedFileMap(
    [
      { filename: 'pkg/app/a.go', status: 'modified' },
      { filename: 'pkg/app/b.go', status: 'added' },
    ],
    PR_URL,
  );
  const aUrl = buildDiffUrl(PR_URL, 'pkg/app/a.go');
  const bUrl = buildDiffUrl(PR_URL, 'pkg/app/b.go');

  const files = [
    { label: 'a.go', path: 'pkg/app/a.go', inDiff: true },
    { label: 'impact.go', path: 'pkg/app/impact.go', inDiff: false },
    { label: 'unmapped.go', path: 'pkg/app/unmapped.go', inDiff: true },
    { label: 'a.go', path: 'pkg/app/a.go', inDiff: true },
    { label: 'b.go', path: 'pkg/app/b.go', inDiff: true },
  ];

  assert.equal(
    renderDiffLinksLine(files, changedFileMap),
    `差分へのリンク: [\`a.go\`](${aUrl}) / [\`b.go\`](${bUrl})`,
  );
  assert.equal(
    renderDiffLinksLine([{ label: 'impact.go', path: 'pkg/app/impact.go', inDiff: false }], changedFileMap),
    '',
  );
  assert.equal(renderDiffLinksLine([], changedFileMap), '');
  assert.equal(renderDiffLinksLine(undefined, changedFileMap), '');
  assert.equal(renderDiffLinksLine(files), '');
});

test('renderCommentBody hides Go sections when goReport is undefined, null, or has no packages with depGraph', () => {
  const baseArgs = {
    stackText: 'main ──▶ #5 (pr-diagram-workflow) ◀ このPR',
    treeHtml: '.\n└── README.md',
  };

  const withoutReport = renderCommentBody(baseArgs);
  const withUndefined = renderCommentBody({ ...baseArgs, goReport: undefined });
  const withNull = renderCommentBody({ ...baseArgs, goReport: null });
  const withEmptyPackages = renderCommentBody({ ...baseArgs, goReport: { packages: [] } });
  const withEmptyDepGraphPkg = renderCommentBody({
    ...baseArgs,
    goReport: {
      packages: [
        { dir: 'pkg/empty', depGraph: '   ', classDiagram: '', files: [], structFiles: [], cycles: [] },
      ],
    },
  });

  assert.equal(withUndefined, withoutReport);
  assert.equal(withNull, withoutReport);
  assert.equal(withEmptyPackages, withoutReport);
  assert.equal(withEmptyDepGraphPkg, withoutReport);
  assert.equal(withoutReport.includes('## ファイル依存関係'), false);
  assert.equal(withoutReport.includes('## 型の図'), false);
  assert.equal(renderGoDiagramSections(undefined), '');
  assert.equal(renderGoDiagramSections(null), '');
  assert.equal(renderGoDiagramSections({ packages: [] }), '');
});

test('renderCommentBody and renderGoDiagramSections render a single Go package with Mermaid blocks, diff link rows, scope note, and cycle links', () => {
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
        files: [
          { label: 'cache.go', path: 'plugins/d-tool-set/tools/transcribe/cache.go', inDiff: true },
          {
            label: 'pipeline.go',
            path: 'plugins/d-tool-set/tools/transcribe/pipeline.go',
            inDiff: false,
          },
        ],
        structFiles: [
          { label: 'cache.go', path: 'plugins/d-tool-set/tools/transcribe/cache.go', inDiff: true },
          {
            label: 'pipeline.go',
            path: 'plugins/d-tool-set/tools/transcribe/pipeline.go',
            inDiff: false,
          },
        ],
        cycles: [['cache.go', 'pipeline.go']],
      },
    ],
  };

  const changedFileMap = buildChangedFileMap(
    [{ filename: 'plugins/d-tool-set/tools/transcribe/cache.go', status: 'modified' }],
    PR_URL,
  );
  const cacheUrl = buildDiffUrl(PR_URL, 'plugins/d-tool-set/tools/transcribe/cache.go');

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
    `差分へのリンク: [\`cache.go\`](${cacheUrl})`,
    '',
    `循環依存を検出: [\`cache.go\`](${cacheUrl}) ⇄ \`pipeline.go\``,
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
    '',
    `差分へのリンク: [\`cache.go\`](${cacheUrl})`,
  ].join('\n');

  const renderedSections = renderGoDiagramSections(goReport, changedFileMap);
  assert.equal(renderedSections, expectedSections);
  assert.equal(renderedSections.includes('<pre><code>'), false);
  assert.equal(renderedSections.split('```mermaid').length - 1, 2);
  assert.equal(renderedSections.split(GO_DIAGRAM_SCOPE_NOTE).length - 1, 1);

  const treeHtml = [
    '.',
    `└── <a href="${cacheUrl}">cache.go ◀ [M]</a>`,
  ].join('\n');
  const baseBody = renderCommentBody({
    stackText: 'main ──▶ #5 (pr-diagram-workflow) ◀ このPR',
    treeHtml,
  });
  const extendedBody = renderCommentBody({
    stackText: 'main ──▶ #5 (pr-diagram-workflow) ◀ このPR',
    treeHtml,
    goReport,
    changedFileMap,
  });

  assert.equal(extendedBody, `${baseBody}\n\n${expectedSections}`);
  assert.equal(extendedBody.startsWith(`${COMMENT_MARKER}\n`), true);
  assert.equal(extendedBody.includes(`<pre><code>${treeHtml}`), true);
  assert.deepEqual(
    findExistingComment([
      { id: 42, body: extendedBody, user: { login: 'github-actions[bot]' } },
    ]),
    { id: 42, body: extendedBody },
  );
});

test('renderGoDiagramSections handles multiple cycles, no structs, and impact-only structs without emitting an empty link line', () => {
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
        files: [
          { label: 'a.go', path: 'tools/sample/a.go', inDiff: true },
          { label: 'b.go', path: 'tools/sample/b.go', inDiff: false },
          { label: 'c.go', path: 'tools/sample/c.go', inDiff: false },
        ],
        structFiles: [],
        cycles: [
          ['a.go', 'b.go'],
          ['a.go', 'b.go', 'c.go'],
        ],
      },
    ],
  };

  const changedFileMap = buildChangedFileMap(
    [{ filename: 'tools/sample/a.go', status: 'modified' }],
    PR_URL,
  );
  const aUrl = buildDiffUrl(PR_URL, 'tools/sample/a.go');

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
    `差分へのリンク: [\`a.go\`](${aUrl})`,
    '',
    '循環依存を検出:',
    `- [\`a.go\`](${aUrl}) ⇄ \`b.go\``,
    `- [\`a.go\`](${aUrl}) → \`b.go\` → \`c.go\` → [\`a.go\`](${aUrl})`,
  ].join('\n');

  const renderedMultiCycle = renderGoDiagramSections(multiCycleReport, changedFileMap);
  assert.equal(renderedMultiCycle, expectedMultiCycle);
  assert.equal(renderedMultiCycle.includes('## 型の図'), false);

  const impactOnlyStructReport = {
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
        files: [
          { label: 'main.go', path: 'tools/clean/main.go', inDiff: true },
          { label: 'types.go', path: 'tools/clean/types.go', inDiff: false },
        ],
        structFiles: [{ label: 'types.go', path: 'tools/clean/types.go', inDiff: false }],
        cycles: [],
      },
    ],
  };

  const mainUrl = buildDiffUrl(PR_URL, 'tools/clean/main.go');
  const cleanMap = buildChangedFileMap(
    [{ filename: 'tools/clean/main.go', status: 'added' }],
    PR_URL,
  );
  const renderedImpactStruct = renderGoDiagramSections(impactOnlyStructReport, cleanMap);
  assert.equal(
    renderedImpactStruct,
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
      `差分へのリンク: [\`main.go\`](${mainUrl})`,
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
  assert.equal(renderedImpactStruct.split('差分へのリンク:').length - 1, 1);
  assert.equal(renderedImpactStruct.includes('循環依存を検出'), false);
});

test('renderGoDiagramSections renders multiple packages with subheadings, single scope note, and omits packages or section without structs', () => {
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
        files: [
          { label: 'config.go', path: 'cmd/app/config.go', inDiff: false },
          { label: 'main.go', path: 'cmd/app/main.go', inDiff: true },
        ],
        structFiles: [],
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
        files: [
          { label: 'a.go', path: 'internal/core/a.go', inDiff: true },
          { label: 'b.go', path: 'internal/core/b.go', inDiff: false },
        ],
        structFiles: [
          { label: 'a.go', path: 'internal/core/a.go', inDiff: true },
          { label: 'b.go', path: 'internal/core/b.go', inDiff: false },
        ],
        cycles: [['a.go', 'b.go']],
      },
    ],
  };

  const changedFileMap = buildChangedFileMap(
    [
      { filename: 'cmd/app/main.go', status: 'modified' },
      { filename: 'internal/core/a.go', status: 'modified' },
    ],
    PR_URL,
  );
  const mainUrl = buildDiffUrl(PR_URL, 'cmd/app/main.go');
  const aUrl = buildDiffUrl(PR_URL, 'internal/core/a.go');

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
    `差分へのリンク: [\`main.go\`](${mainUrl})`,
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
    `差分へのリンク: [\`a.go\`](${aUrl})`,
    '',
    `循環依存を検出: [\`a.go\`](${aUrl}) ⇄ \`b.go\``,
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
    '',
    `差分へのリンク: [\`a.go\`](${aUrl})`,
  ].join('\n');

  const renderedMixed = renderGoDiagramSections(mixedStructsReport, changedFileMap);
  assert.equal(renderedMixed, expectedMixed);
  assert.equal(renderedMixed.split(GO_DIAGRAM_SCOPE_NOTE).length - 1, 1);
  assert.equal(renderedMixed.includes('<pre><code>'), false);

  const noStructsReport = {
    packages: [
      {
        dir: 'pkg/alpha',
        depGraph: 'graph LR\n    f0["a.go"]',
        classDiagram: '',
        files: [{ label: 'a.go', path: 'pkg/alpha/a.go', inDiff: true }],
        structFiles: [],
        cycles: [],
      },
      {
        dir: 'pkg/beta',
        depGraph: 'graph LR\n    f0["b.go"]',
        classDiagram: '',
        files: [{ label: 'b.go', path: 'pkg/beta/b.go', inDiff: true }],
        structFiles: [],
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

test('collectGoDiagrams + renderGoDiagramSections integration renders Mermaid blocks, 1-hop scoping, exact SHA-256 diff link rows, and balanced generics', () => {
  const transcribeMain = 'plugins/d-tool-set/tools/transcribe/main.go';
  const transcribeReport = collectGoDiagrams(REPO_ROOT, [transcribeMain]);

  assert.equal(transcribeReport.packages.length, 1);
  assert.equal(transcribeReport.packages[0].dir, 'plugins/d-tool-set/tools/transcribe');
  assert.equal(
    transcribeReport.packages[0].files.some((f) => f.label === 'cache.go'),
    false,
  );

  const transcribeMap = buildChangedFileMap(
    [{ filename: transcribeMain, status: 'modified' }],
    PR_URL,
  );
  const transcribeMd = renderGoDiagramSections(transcribeReport, transcribeMap);
  const transcribeMainUrl = buildDiffUrl(PR_URL, transcribeMain);

  assert.equal(transcribeMd.includes('<pre><code>'), false);
  assert.equal(transcribeMd.includes('```mermaid\ngraph LR'), true);
  assert.equal(transcribeMd.includes('```mermaid\nclassDiagram'), true);
  assert.equal(transcribeMd.includes(GO_DIAGRAM_SCOPE_NOTE), true);
  assert.equal(transcribeMd.includes(`差分へのリンク: [\`main.go\`](${transcribeMainUrl})`), true);
  assert.equal(transcribeMd.includes('pipeline.go [影響]'), true);
  assert.equal(transcribeMd.includes('timecode.go [影響]'), true);
  assert.equal(transcribeMd.includes('cache.go'), false);
  assert.equal(transcribeMd.includes('[`pipeline.go`]'), false);
  assert.equal(transcribeMd.includes('[`timecode.go`]'), false);
  assert.equal(transcribeMd.includes('class Config {'), true);
  assert.equal(transcribeMd.includes('~~'), false);

  const goDiagramsFiles = [
    '.github/scripts/go-diagrams/main.go',
    '.github/scripts/go-diagrams/analyze.go',
    '.github/scripts/go-diagrams/render.go',
    '.github/scripts/go-diagrams/scope.go',
  ];
  const goDiagramsReport = collectGoDiagrams(REPO_ROOT, goDiagramsFiles);

  assert.equal(goDiagramsReport.packages.length, 1);
  assert.equal(goDiagramsReport.packages[0].dir, '.github/scripts/go-diagrams');

  const goDiagramsMap = buildChangedFileMap(
    goDiagramsFiles.map((filename) => ({ filename, status: 'modified' })),
    PR_URL,
  );
  const goDiagramsMd = renderGoDiagramSections(goDiagramsReport, goDiagramsMap);

  assert.equal(goDiagramsMd.includes('<pre><code>'), false);
  assert.equal(goDiagramsMd.includes('```mermaid\ngraph LR'), true);
  assert.equal(goDiagramsMd.includes('```mermaid\nclassDiagram'), true);
  assert.equal(goDiagramsMd.includes('transcribe'), false);
  assert.equal(goDiagramsMd.includes('~~'), false);

  const analyzeUrl = buildDiffUrl(PR_URL, '.github/scripts/go-diagrams/analyze.go');
  const mainUrl = buildDiffUrl(PR_URL, '.github/scripts/go-diagrams/main.go');
  const renderUrl = buildDiffUrl(PR_URL, '.github/scripts/go-diagrams/render.go');
  const scopeUrl = buildDiffUrl(PR_URL, '.github/scripts/go-diagrams/scope.go');

  assert.equal(
    goDiagramsMd.includes(
      `差分へのリンク: [\`analyze.go\`](${analyzeUrl}) / [\`main.go\`](${mainUrl}) / [\`render.go\`](${renderUrl}) / [\`scope.go\`](${scopeUrl})`,
    ),
    true,
  );
  assert.equal(goDiagramsMd.includes(`差分へのリンク: [\`analyze.go\`](${analyzeUrl})`), true);
  assert.equal(goDiagramsMd.includes('class RepoReport {'), true);
  assert.equal(goDiagramsMd.includes('RepoReport *-- PackageReport'), true);
  assert.equal(goDiagramsMd.includes('map~edgeKey, map[string]struct~ edgeSyms'), true);
  assert.equal(goDiagramsMd.includes('... (+'), true);
});
