import test from 'node:test';
import assert from 'node:assert/strict';

import {
  COMMENT_MARKER,
  buildChangedFileMap,
  buildFileTree,
  findExistingComment,
  normalizePullRequest,
  renderCommentBody,
  renderFileTree,
  renderStackDiagram,
} from './pr-structure-comment.mjs';

test('buildFileTree and renderFileTree sort directories first in ASCII order and mark changed files only', () => {
  const paths = [
    'README.md',
    'LICENSE',
    'plugins/d-tool-set/README.md',
    'plugins/d-tool-set/.claude-plugin/plugin.json',
    'plugins/d-tool-set/skills/transcribe/SKILL.md',
    '.github/workflows/pr-structure-comment.yml',
    '.github/scripts/pr-structure-comment.mjs',
    '.agents/plugins/marketplace.json',
  ];

  const changedFileMap = buildChangedFileMap([
    { filename: '.github/workflows/pr-structure-comment.yml', status: 'added' },
    { filename: 'README.md', status: 'modified' },
    { filename: 'plugins/d-tool-set/README.md', status: 'renamed' },
    { filename: 'LICENSE', status: 'copied' },
    { filename: 'deleted-file.txt', status: 'removed' },
    { filename: 'plugins/d-tool-set/.claude-plugin/plugin.json', status: 'unchanged' },
  ]);

  assert.equal(changedFileMap.has('deleted-file.txt'), false);
  assert.equal(changedFileMap.has('plugins/d-tool-set/.claude-plugin/plugin.json'), false);

  const rendered = renderFileTree(buildFileTree(paths), changedFileMap);
  const expected = [
    '.',
    '├── .agents/',
    '│   └── plugins/',
    '│       └── marketplace.json',
    '├── .github/',
    '│   ├── scripts/',
    '│   │   └── pr-structure-comment.mjs',
    '│   └── workflows/',
    '│       └── pr-structure-comment.yml ◀ [A]',
    '├── plugins/',
    '│   └── d-tool-set/',
    '│       ├── .claude-plugin/',
    '│       │   └── plugin.json',
    '│       ├── skills/',
    '│       │   └── transcribe/',
    '│       │       └── SKILL.md',
    '│       └── README.md ◀ [R]',
    '├── LICENSE ◀ [C]',
    '└── README.md ◀ [M]',
  ].join('\n');

  assert.equal(rendered, expected);
  assert.equal(rendered.includes('deleted-file.txt'), false);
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

test('renderCommentBody starts with hidden marker and includes stack, tree, and legend', () => {
  const body = renderCommentBody({
    stackText: 'main ──▶ #5 (pr-diagram-workflow) ◀ このPR',
    treeText: '.\n└── README.md ◀ [M]',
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
    '```text',
    '.',
    '└── README.md ◀ [M]',
    '```',
    '',
    '印: [A] 追加 / [M] 変更 / [R] 移動 / [C] コピー',
  ].join('\n');

  assert.equal(body, expected);
  assert.equal(body.startsWith(`${COMMENT_MARKER}\n`), true);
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
