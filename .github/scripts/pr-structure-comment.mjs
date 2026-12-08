import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';

export const COMMENT_MARKER = '<!-- pr-structure-diagram -->';

export const FILE_STATUS_META = Object.freeze({
  added: Object.freeze({ code: '[A]', linkable: true }),
  modified: Object.freeze({ code: '[M]', linkable: true }),
  renamed: Object.freeze({ code: '[R]', linkable: true }),
  copied: Object.freeze({ code: '[C]', linkable: true }),
  changed: Object.freeze({ code: '[*]', linkable: true }),
  removed: Object.freeze({ code: '[D]', linkable: false }),
});

export const CHANGE_MARKER_BY_STATUS = Object.freeze(
  Object.fromEntries(
    Object.entries(FILE_STATUS_META)
      .filter(([, meta]) => meta.linkable)
      .map(([status, meta]) => [status, `◀ ${meta.code}`]),
  ),
);

function compareCodePoint(a, b) {
  if (a < b) {
    return -1;
  }
  if (a > b) {
    return 1;
  }
  return 0;
}

function sortTreeNodes(nodes) {
  return [...nodes].sort((a, b) => {
    if (a.kind !== b.kind) {
      return a.kind === 'dir' ? -1 : 1;
    }
    return compareCodePoint(a.name, b.name);
  });
}

export function buildChangedFiles(prFiles) {
  const byFilename = new Map();
  for (const file of prFiles) {
    if (!file?.filename || !Object.hasOwn(FILE_STATUS_META, file.status)) {
      continue;
    }
    const meta = FILE_STATUS_META[file.status];
    byFilename.set(file.filename, {
      filename: file.filename,
      status: file.status,
      code: meta.code,
      linkable: meta.linkable,
      previousFilename: file.previous_filename || null,
    });
  }
  return [...byFilename.values()].sort((a, b) => compareCodePoint(a.filename, b.filename));
}

export function buildChangedFileMap(prFiles) {
  const changed = new Map();
  for (const file of buildChangedFiles(prFiles)) {
    if (file.linkable) {
      changed.set(file.filename, CHANGE_MARKER_BY_STATUS[file.status]);
    }
  }
  return changed;
}

export function buildBlobUrl({ serverUrl = 'https://github.com', repository, headSha, filePath }) {
  const cleanServerUrl = serverUrl.replace(/\/+$/, '');
  const encodedPath = filePath
    .split('/')
    .filter(Boolean)
    .map((segment) => encodeURIComponent(segment).replaceAll('(', '%28').replaceAll(')', '%29'))
    .join('/');
  return `${cleanServerUrl}/${repository}/blob/${headSha}/${encodedPath}`;
}

function formatInlineCode(text) {
  const matches = text.match(/`+/g);
  const maxTicks = matches ? Math.max(...matches.map((run) => run.length)) : 0;
  const fence = '`'.repeat(maxTicks + 1);
  const needsPadding =
    text.startsWith('`') ||
    text.endsWith('`') ||
    (text.startsWith(' ') && text.endsWith(' ') && text.trim().length > 0);
  return needsPadding ? `${fence} ${text} ${fence}` : `${fence}${text}${fence}`;
}

export function renderChangedFilesList(
  changedFiles,
  { serverUrl = 'https://github.com', repository, headSha } = {},
) {
  if (changedFiles.length === 0) {
    return '';
  }

  return changedFiles
    .map((entry) => {
      const codeBadge = `\`${entry.code}\``;
      if (!entry.linkable) {
        return `- ${codeBadge} ${formatInlineCode(entry.filename)}`;
      }
      const url = buildBlobUrl({
        serverUrl,
        repository,
        headSha,
        filePath: entry.filename,
      });
      const linkedName = `[${formatInlineCode(entry.filename)}](${url})`;
      if (entry.status === 'renamed' && entry.previousFilename) {
        return `- ${codeBadge} ${formatInlineCode(entry.previousFilename)} → ${linkedName}`;
      }
      return `- ${codeBadge} ${linkedName}`;
    })
    .join('\n');
}

export function buildFileTree(paths) {
  const root = { name: '.', path: '', kind: 'dir', children: new Map() };

  for (const rawPath of paths) {
    const segments = rawPath.split('/').filter(Boolean);
    if (segments.length === 0) {
      continue;
    }

    let current = root;
    for (let i = 0; i < segments.length; i += 1) {
      const segment = segments[i];
      const isLast = i === segments.length - 1;
      const nodePath = current.path ? `${current.path}/${segment}` : segment;

      if (!isLast) {
        let next = current.children.get(segment);
        if (!next) {
          next = { name: segment, path: nodePath, kind: 'dir', children: new Map() };
          current.children.set(segment, next);
        }
        current = next;
      } else if (!current.children.has(segment)) {
        current.children.set(segment, {
          name: segment,
          path: nodePath,
          kind: 'file',
          children: new Map(),
        });
      }
    }
  }

  return root;
}

export function renderFileTree(root, changedFileMap = new Map()) {
  const lines = [root.name];

  function visit(dir, prefix) {
    const entries = sortTreeNodes(dir.children.values());
    for (let i = 0; i < entries.length; i += 1) {
      const entry = entries[i];
      const isLast = i === entries.length - 1;
      const connector = isLast ? '└── ' : '├── ';
      const label = entry.kind === 'dir' ? `${entry.name}/` : entry.name;
      const marker = entry.kind === 'file' ? changedFileMap.get(entry.path) : undefined;
      lines.push(`${prefix}${connector}${label}${marker ? ` ${marker}` : ''}`);
      if (entry.kind === 'dir') {
        visit(entry, `${prefix}${isLast ? '    ' : '│   '}`);
      }
    }
  }

  visit(root, '');
  return lines.join('\n');
}

function formatPrNode(pr, currentPrNumber) {
  const suffix = pr.number === currentPrNumber ? ' ◀ このPR' : '';
  return `#${pr.number} (${pr.head})${suffix}`;
}

function renderStackFromBranch({
  startLabel,
  startBranch,
  childrenByBase,
  currentPrNumber,
  visited,
  renderedPrNumbers,
  linePrefix,
  childPrefix,
}) {
  const lines = [];
  let currentLine = `${linePrefix}${startLabel}`;
  let currentBranch = startBranch;
  const pathVisited = new Set(visited);

  while (true) {
    const children = childrenByBase.get(currentBranch) ?? [];
    if (children.length === 0) {
      lines.push(currentLine);
      return lines;
    }

    if (children.length === 1) {
      const pr = children[0];
      renderedPrNumbers.add(pr.number);
      currentLine += ` ──▶ ${formatPrNode(pr, currentPrNumber)}`;
      if (pathVisited.has(pr.head)) {
        currentLine += ' ──▶ ... (cycle)';
        lines.push(currentLine);
        return lines;
      }
      pathVisited.add(pr.head);
      currentBranch = pr.head;
      continue;
    }

    lines.push(currentLine);
    for (let i = 0; i < children.length; i += 1) {
      const pr = children[i];
      const isLast = i === children.length - 1;
      const connector = isLast ? '└──▶ ' : '├──▶ ';
      const nextIndent = isLast ? '     ' : '│    ';
      renderedPrNumbers.add(pr.number);
      const nodeLabel = formatPrNode(pr, currentPrNumber);
      if (pathVisited.has(pr.head)) {
        lines.push(`${childPrefix}${connector}${nodeLabel} ──▶ ... (cycle)`);
      } else {
        const nextVisited = new Set(pathVisited);
        nextVisited.add(pr.head);
        const subLines = renderStackFromBranch({
          startLabel: `${connector}${nodeLabel}`,
          startBranch: pr.head,
          childrenByBase,
          currentPrNumber,
          visited: nextVisited,
          renderedPrNumbers,
          linePrefix: childPrefix,
          childPrefix: `${childPrefix}${nextIndent}`,
        });
        lines.push(...subLines);
      }
    }
    return lines;
  }
}

export function renderStackDiagram(openPrs, currentPrNumber, defaultBranch = 'main') {
  if (openPrs.length === 0) {
    return defaultBranch;
  }

  const childrenByBase = new Map();
  const heads = new Set();

  for (const pr of openPrs) {
    heads.add(pr.head);
    const siblings = childrenByBase.get(pr.base);
    if (siblings) {
      siblings.push(pr);
    } else {
      childrenByBase.set(pr.base, [pr]);
    }
  }

  for (const siblings of childrenByBase.values()) {
    siblings.sort((a, b) => a.number - b.number);
  }

  const roots = [...childrenByBase.keys()]
    .filter((base) => !heads.has(base))
    .sort((a, b) => {
      if (a === defaultBranch && b !== defaultBranch) {
        return -1;
      }
      if (b === defaultBranch && a !== defaultBranch) {
        return 1;
      }
      return compareCodePoint(a, b);
    });

  const blocks = [];
  const renderedPrNumbers = new Set();

  for (const rootBranch of roots) {
    const lines = renderStackFromBranch({
      startLabel: rootBranch,
      startBranch: rootBranch,
      childrenByBase,
      currentPrNumber,
      visited: new Set([rootBranch]),
      renderedPrNumbers,
      linePrefix: '',
      childPrefix: '',
    });
    blocks.push(lines.join('\n'));
  }

  const sortedByNumber = [...openPrs].sort((a, b) => a.number - b.number);
  for (const pr of sortedByNumber) {
    if (renderedPrNumbers.has(pr.number)) {
      continue;
    }
    const lines = renderStackFromBranch({
      startLabel: pr.base,
      startBranch: pr.base,
      childrenByBase,
      currentPrNumber,
      visited: new Set([pr.base]),
      renderedPrNumbers,
      linePrefix: '',
      childPrefix: '',
    });
    blocks.push(lines.join('\n'));
  }

  return blocks.join('\n\n');
}

export function renderCommentBody({ treeText, stackText, changedFilesText = '' }) {
  const lines = [
    COMMENT_MARKER,
    '',
    '## PR スタック',
    '',
    '```text',
    stackText,
    '```',
    '',
    '## リポジトリ構成',
    '',
    '```text',
    treeText,
    '```',
    '',
    '印: [A] 追加 / [M] 変更 / [R] 移動 / [C] コピー / [D] 削除',
  ];

  if (changedFilesText) {
    lines.push('', '## 変更ファイル', '', changedFilesText);
  }

  return lines.join('\n');
}

export function findExistingComment(comments, marker = COMMENT_MARKER) {
  const matches = comments.filter(
    (comment) => typeof comment?.body === 'string' && comment.body.includes(marker),
  );
  if (matches.length === 0) {
    return null;
  }
  const preferred =
    matches.find((comment) => comment.user?.login === 'github-actions[bot]') ?? matches[0];
  return { id: preferred.id, body: preferred.body };
}

function requireEnv(name) {
  const value = process.env[name];
  if (!value) {
    throw new Error(`Missing required environment variable: ${name}`);
  }
  return value;
}

export function normalizePullRequest(pr, repository) {
  const head =
    pr.head?.repo?.full_name === repository
      ? pr.head.ref
      : pr.head?.label || pr.head?.ref;
  return {
    number: pr.number,
    head,
    base: pr.base.ref,
  };
}

export function readEventContext(eventPath, repository) {
  const event = JSON.parse(readFileSync(eventPath, 'utf8'));
  const pr = event?.pull_request;
  if (
    !pr ||
    typeof pr.number !== 'number' ||
    !pr.head?.ref ||
    typeof pr.head?.sha !== 'string' ||
    !pr.head.sha.trim() ||
    !pr.base?.ref
  ) {
    throw new Error(`Invalid pull_request payload in ${eventPath}`);
  }
  return {
    currentPr: normalizePullRequest(pr, repository),
    headSha: pr.head.sha,
    defaultBranch: event?.repository?.default_branch || 'main',
  };
}

function readTrackedFiles() {
  const stdout = execFileSync('git', ['ls-tree', '-r', '--name-only', '-z', 'HEAD'], {
    encoding: 'utf8',
    maxBuffer: 64 * 1024 * 1024,
  });
  return stdout.split('\0').filter(Boolean);
}

function parseNextLink(linkHeader) {
  if (!linkHeader) {
    return null;
  }
  for (const part of linkHeader.split(',')) {
    const match = part.match(/<([^>]+)>;\s*rel="([^"]+)"/);
    if (match && match[2] === 'next') {
      return match[1];
    }
  }
  return null;
}

async function githubRequest(url, { token, method = 'GET', body } = {}) {
  const headers = {
    Accept: 'application/vnd.github+json',
    'X-GitHub-Api-Version': '2022-11-28',
    Authorization: `Bearer ${token}`,
  };
  if (body !== undefined) {
    headers['Content-Type'] = 'application/json';
  }

  const response = await fetch(url, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  });

  if (!response.ok) {
    const detail = await response.text();
    throw new Error(`GitHub API ${method} ${url} failed (${response.status}): ${detail}`);
  }

  return response;
}

async function fetchPaginated(initialUrl, token) {
  const items = [];
  let nextUrl = initialUrl;

  while (nextUrl) {
    const response = await githubRequest(nextUrl, { token });
    const page = await response.json();
    if (!Array.isArray(page)) {
      throw new Error(`Expected array response from ${nextUrl}`);
    }
    items.push(...page);
    nextUrl = parseNextLink(response.headers.get('link'));
  }

  return items;
}

async function main() {
  const token = requireEnv('GITHUB_TOKEN');
  const repository = requireEnv('GITHUB_REPOSITORY');
  const eventPath = requireEnv('GITHUB_EVENT_PATH');
  const apiUrl = (process.env.GITHUB_API_URL || 'https://api.github.com').replace(/\/+$/, '');
  const serverUrl = (process.env.GITHUB_SERVER_URL || 'https://github.com').replace(/\/+$/, '');

  const { currentPr, headSha, defaultBranch } = readEventContext(eventPath, repository);
  const trackedFiles = readTrackedFiles();

  const [rawPrFiles, rawOpenPrs, rawComments] = await Promise.all([
    fetchPaginated(
      `${apiUrl}/repos/${repository}/pulls/${currentPr.number}/files?per_page=100`,
      token,
    ),
    fetchPaginated(`${apiUrl}/repos/${repository}/pulls?state=open&per_page=100`, token),
    fetchPaginated(
      `${apiUrl}/repos/${repository}/issues/${currentPr.number}/comments?per_page=100`,
      token,
    ),
  ]);

  const openPrs = rawOpenPrs.map((pr) => normalizePullRequest(pr, repository));
  if (!openPrs.some((pr) => pr.number === currentPr.number)) {
    openPrs.push(currentPr);
  }

  const changedFiles = buildChangedFiles(rawPrFiles);
  const changedFileMap = buildChangedFileMap(rawPrFiles);
  const treeText = renderFileTree(buildFileTree(trackedFiles), changedFileMap);
  const stackText = renderStackDiagram(openPrs, currentPr.number, defaultBranch);
  const changedFilesText = renderChangedFilesList(changedFiles, {
    serverUrl,
    repository,
    headSha,
  });
  const body = renderCommentBody({ treeText, stackText, changedFilesText });

  const existing = findExistingComment(rawComments, COMMENT_MARKER);
  if (existing && existing.body === body) {
    console.log(`PR #${currentPr.number} structure comment ${existing.id} is already up to date.`);
    return;
  }

  if (existing) {
    await githubRequest(`${apiUrl}/repos/${repository}/issues/comments/${existing.id}`, {
      token,
      method: 'PATCH',
      body: { body },
    });
    console.log(`Updated PR #${currentPr.number} structure comment ${existing.id}.`);
    return;
  }

  await githubRequest(`${apiUrl}/repos/${repository}/issues/${currentPr.number}/comments`, {
    token,
    method: 'POST',
    body: { body },
  });
  console.log(`Created PR #${currentPr.number} structure comment.`);
}

const isEntryPoint =
  typeof process.argv[1] === 'string' && pathToFileURL(process.argv[1]).href === import.meta.url;

if (isEntryPoint) {
  main().catch((error) => {
    console.error(error);
    process.exitCode = 1;
  });
}
