import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import assert from 'node:assert/strict';

import {
  COMMENT_MARKER,
  buildBlobUrl,
  buildChangedFileMap,
  buildChangedFiles,
  buildFileTree,
  findExistingComment,
  normalizePullRequest,
  readEventContext,
  renderChangedFilesList,
  renderCommentBody,
  renderFileTree,
  renderStackDiagram,
} from './pr-structure-comment.mjs';

const HEAD_SHA = 'c36df8ce9812dff1319080b22ef64bafd07ae47f338368a28036a9acc51d3150';
const REPO = 'keru-labo/d-tool-set';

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

test('renderCommentBody starts with hidden marker, updates legend, and includes changed files section only when non-empty', () => {
  const withoutChangedFiles = renderCommentBody({
    stackText: 'main ──▶ #5 (pr-diagram-workflow) ◀ このPR',
    treeText: '.\n└── README.md ◀ [M]',
  });

  const expectedWithout = [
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
    '印: [A] 追加 / [M] 変更 / [R] 移動 / [C] コピー / [D] 削除',
  ].join('\n');

  assert.equal(withoutChangedFiles, expectedWithout);
  assert.equal(withoutChangedFiles.startsWith(`${COMMENT_MARKER}\n`), true);
  assert.equal(withoutChangedFiles.includes('## 変更ファイル'), false);

  const changedFilesText = `- \`[M]\` [\`README.md\`](https://github.com/${REPO}/blob/${HEAD_SHA}/README.md)`;
  const withChangedFiles = renderCommentBody({
    stackText: 'main ──▶ #5 (pr-diagram-workflow) ◀ このPR',
    treeText: '.\n└── README.md ◀ [M]',
    changedFilesText,
  });

  assert.equal(
    withChangedFiles,
    `${expectedWithout}\n\n## 変更ファイル\n\n${changedFilesText}`,
  );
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

test('buildChangedFiles and renderChangedFilesList link existing files, render removed as plain text, and exclude unchanged', () => {
  const prFiles = [
    { filename: 'docs/added.md', status: 'added' },
    { filename: 'README.md', status: 'modified' },
    { filename: 'docs/new-name.md', previous_filename: 'docs/old-name.md', status: 'renamed' },
    { filename: 'docs/renamed-without-prev.md', status: 'renamed' },
    { filename: 'LICENSE', status: 'copied' },
    { filename: 'assets/logo.bin', status: 'changed' },
    { filename: 'obsolete.txt', status: 'removed' },
    { filename: 'untouched.md', status: 'unchanged' },
    { filename: '', status: 'added' },
  ];

  const changedFiles = buildChangedFiles(prFiles);
  const rendered = renderChangedFilesList(changedFiles, {
    repository: REPO,
    headSha: HEAD_SHA,
  });

  const expected = [
    `- \`[C]\` [\`LICENSE\`](https://github.com/${REPO}/blob/${HEAD_SHA}/LICENSE)`,
    `- \`[M]\` [\`README.md\`](https://github.com/${REPO}/blob/${HEAD_SHA}/README.md)`,
    `- \`[*]\` [\`assets/logo.bin\`](https://github.com/${REPO}/blob/${HEAD_SHA}/assets/logo.bin)`,
    `- \`[A]\` [\`docs/added.md\`](https://github.com/${REPO}/blob/${HEAD_SHA}/docs/added.md)`,
    `- \`[R]\` \`docs/old-name.md\` → [\`docs/new-name.md\`](https://github.com/${REPO}/blob/${HEAD_SHA}/docs/new-name.md)`,
    `- \`[R]\` [\`docs/renamed-without-prev.md\`](https://github.com/${REPO}/blob/${HEAD_SHA}/docs/renamed-without-prev.md)`,
    '- `[D]` `obsolete.txt`',
  ].join('\n');

  assert.equal(rendered, expected);
  assert.equal(rendered.includes('untouched.md'), false);
  assert.equal(rendered.includes(`blob/${HEAD_SHA}/obsolete.txt`), false);
  assert.equal(buildChangedFileMap(prFiles).has('obsolete.txt'), false);
  assert.equal(buildChangedFileMap(prFiles).has('untouched.md'), false);
});

test('renderChangedFilesList returns empty string when there are no changed files', () => {
  assert.equal(renderChangedFilesList([], { repository: REPO, headSha: HEAD_SHA }), '');
});

test('buildBlobUrl and renderChangedFilesList safely encode special path characters and backticks', () => {
  const customUrl = buildBlobUrl({
    serverUrl: 'https://ghe.example.com///',
    repository: REPO,
    headSha: HEAD_SHA,
    filePath: '/docs/my file (v1) #2 100%/日本語/`note`.md',
  });
  assert.equal(
    customUrl,
    `https://ghe.example.com/${REPO}/blob/${HEAD_SHA}/docs/my%20file%20%28v1%29%20%232%20100%25/%E6%97%A5%E6%9C%AC%E8%AA%9E/%60note%60.md`,
  );

  const changedFiles = buildChangedFiles([
    { filename: 'docs/my file (v1) #2 100%.md', status: 'added' },
    { filename: '日本語/説明.md', status: 'modified' },
    { filename: 'notes/a`b.md', status: 'modified' },
    { filename: '`edge`.md', status: 'added' },
    { filename: 'old `a`.md', status: 'removed' },
  ]);

  const rendered = renderChangedFilesList(changedFiles, {
    repository: REPO,
    headSha: HEAD_SHA,
  });

  const expected = [
    `- \`[A]\` [\`\` \`edge\`.md \`\`](https://github.com/${REPO}/blob/${HEAD_SHA}/%60edge%60.md)`,
    `- \`[A]\` [\`docs/my file (v1) #2 100%.md\`](https://github.com/${REPO}/blob/${HEAD_SHA}/docs/my%20file%20%28v1%29%20%232%20100%25.md)`,
    `- \`[M]\` [\`\`notes/a\`b.md\`\`](https://github.com/${REPO}/blob/${HEAD_SHA}/notes/a%60b.md)`,
    '- `[D]` ``old `a`.md``',
    `- \`[M]\` [\`日本語/説明.md\`](https://github.com/${REPO}/blob/${HEAD_SHA}/%E6%97%A5%E6%9C%AC%E8%AA%9E/%E8%AA%AC%E6%98%8E.md)`,
  ].join('\n');

  assert.equal(rendered, expected);
});

test('buildChangedFiles sorts deterministically regardless of input order and deduplicates with last entry winning', () => {
  const firstOrder = [
    { filename: 'z.md', status: 'added' },
    { filename: 'a.md', status: 'added' },
    { filename: 'm.md', status: 'modified' },
    { filename: 'a.md', status: 'modified' },
  ];
  const reversedOrder = [
    { filename: 'm.md', status: 'modified' },
    { filename: 'a.md', status: 'added' },
    { filename: 'z.md', status: 'added' },
    { filename: 'a.md', status: 'modified' },
  ];

  const firstList = renderChangedFilesList(buildChangedFiles(firstOrder), {
    repository: REPO,
    headSha: HEAD_SHA,
  });
  const secondList = renderChangedFilesList(buildChangedFiles(reversedOrder), {
    repository: REPO,
    headSha: HEAD_SHA,
  });

  assert.equal(firstList, secondList);
  assert.equal(
    firstList,
    [
      `- \`[M]\` [\`a.md\`](https://github.com/${REPO}/blob/${HEAD_SHA}/a.md)`,
      `- \`[M]\` [\`m.md\`](https://github.com/${REPO}/blob/${HEAD_SHA}/m.md)`,
      `- \`[A]\` [\`z.md\`](https://github.com/${REPO}/blob/${HEAD_SHA}/z.md)`,
    ].join('\n'),
  );
});

test('readEventContext extracts headSha and throws when pull_request.head.sha is missing or empty', (t) => {
  const dir = mkdtempSync(join(tmpdir(), 'pr-structure-comment-'));
  t.after(() => rmSync(dir, { recursive: true, force: true }));

  const validPath = join(dir, 'valid.json');
  writeFileSync(
    validPath,
    JSON.stringify({
      pull_request: {
        number: 5,
        base: { ref: 'skill' },
        head: {
          ref: 'pr-diagram-workflow',
          sha: HEAD_SHA,
          label: 'keru-labo:pr-diagram-workflow',
          repo: { full_name: REPO },
        },
      },
      repository: { default_branch: 'main' },
    }),
  );

  assert.deepEqual(readEventContext(validPath, REPO), {
    currentPr: { number: 5, head: 'pr-diagram-workflow', base: 'skill' },
    headSha: HEAD_SHA,
    defaultBranch: 'main',
  });

  const missingShaPath = join(dir, 'missing-sha.json');
  writeFileSync(
    missingShaPath,
    JSON.stringify({
      pull_request: {
        number: 5,
        base: { ref: 'skill' },
        head: { ref: 'pr-diagram-workflow' },
      },
    }),
  );
  assert.throws(() => readEventContext(missingShaPath, REPO), Error);

  const emptyShaPath = join(dir, 'empty-sha.json');
  writeFileSync(
    emptyShaPath,
    JSON.stringify({
      pull_request: {
        number: 5,
        base: { ref: 'skill' },
        head: { ref: 'pr-diagram-workflow', sha: '   ' },
      },
    }),
  );
  assert.throws(() => readEventContext(emptyShaPath, REPO), Error);
});
