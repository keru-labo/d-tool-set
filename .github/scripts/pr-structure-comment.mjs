import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const GO_DIAGRAMS_DIR = join(dirname(fileURLToPath(import.meta.url)), 'go-diagrams');

export const COMMENT_MARKER = '<!-- pr-structure-diagram -->';
export const GO_DEP_COMMENT_MARKER = '<!-- pr-go-dep-diagram -->';
export const GO_CLASS_COMMENT_MARKER = '<!-- pr-go-class-diagram -->';
export const LEGACY_GO_DIAGRAM_COMMENT_MARKER = '<!-- pr-go-diagrams -->';

export const GO_DIAGRAM_SCOPE_NOTE =
  '範囲: 差分ファイルと、差分ファイルが参照する依存先・差分ファイルを参照する依存元（各1ホップ）のみ表示します（`[影響]` は差分外）。';
export const GO_CLASS_DIAGRAM_SCOPE_NOTE =
  '範囲: 差分ファイルで宣言された struct と、それらのフィールド・メソッド引数・戻り値に現れる struct（1ホップ）のみ表示します。';

export const CHANGE_MARKER_BY_STATUS = Object.freeze({
  added: '◀ [A]',
  modified: '◀ [M]',
  renamed: '◀ [R]',
  copied: '◀ [C]',
  changed: '◀ [*]',
  removed: '◀ [D]',
});

const HTML_ESCAPE_MAP = Object.freeze({
  '&': '&amp;',
  '<': '&lt;',
  '>': '&gt;',
  '"': '&quot;',
  "'": '&#39;',
});

function escapeHtml(value) {
  return value.replace(/[&<>"']/g, (char) => HTML_ESCAPE_MAP[char]);
}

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

export function buildDiffAnchor(filePath) {
  const normalizedPath = filePath.replace(/^\/+/, '');
  const digest = createHash('sha256').update(normalizedPath, 'utf8').digest('hex');
  return `diff-${digest}`;
}

export function buildDiffUrl(prUrl, filePath) {
  const cleanPrUrl = prUrl.replace(/\/+$/, '');
  return `${cleanPrUrl}/files#${buildDiffAnchor(filePath)}`;
}

export function buildChangedFileMap(prFiles, prUrl) {
  const changed = new Map();
  for (const file of prFiles) {
    if (!file?.filename || !Object.hasOwn(CHANGE_MARKER_BY_STATUS, file.status)) {
      continue;
    }
    changed.set(file.filename, {
      marker: CHANGE_MARKER_BY_STATUS[file.status],
      url: buildDiffUrl(prUrl, file.filename),
    });
  }
  return changed;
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
        const dirKey = `dir:${segment}`;
        let next = current.children.get(dirKey);
        if (!next) {
          next = { name: segment, path: nodePath, kind: 'dir', children: new Map() };
          current.children.set(dirKey, next);
        }
        current = next;
      } else {
        const fileKey = `file:${segment}`;
        if (!current.children.has(fileKey)) {
          current.children.set(fileKey, {
            name: segment,
            path: nodePath,
            kind: 'file',
            children: new Map(),
          });
        }
      }
    }
  }

  return root;
}

export function renderFileTree(root, changedFileMap = new Map()) {
  const lines = [escapeHtml(root.name)];

  function visit(dir, prefix) {
    const entries = sortTreeNodes(dir.children.values());
    for (let i = 0; i < entries.length; i += 1) {
      const entry = entries[i];
      const isLast = i === entries.length - 1;
      const connector = isLast ? '└── ' : '├── ';
      const change = entry.kind === 'file' ? changedFileMap.get(entry.path) : undefined;
      if (change) {
        lines.push(
          `${prefix}${connector}<a href="${escapeHtml(change.url)}">${escapeHtml(entry.name)} ${escapeHtml(change.marker)}</a>`,
        );
      } else {
        const label = entry.kind === 'dir' ? `${entry.name}/` : entry.name;
        lines.push(`${prefix}${connector}${escapeHtml(label)}`);
      }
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

export function formatCycle(cycle) {
  if (!Array.isArray(cycle) || cycle.length === 0) {
    return '';
  }
  if (cycle.length === 2) {
    return `\`${cycle[0]}\` ⇄ \`${cycle[1]}\``;
  }
  return [...cycle, cycle[0]].map((file) => `\`${file}\``).join(' → ');
}

function renderCycleBlock(cycles) {
  if (!Array.isArray(cycles) || cycles.length === 0) {
    return '';
  }
  if (cycles.length === 1) {
    return `循環依存を検出: ${formatCycle(cycles[0])}`;
  }
  return ['循環依存を検出:', ...cycles.map((cycle) => `- ${formatCycle(cycle)}`)].join('\n');
}

export const MAX_COMMENT_BODY_LENGTH = 65536;
export const COMMENT_TRUNCATION_NOTE =
  '注記: GitHub コメントの上限（65,536 文字）を超えるため、一部を省略しました。';

function clampCommentBody(body, maxLength = MAX_COMMENT_BODY_LENGTH) {
  if (body.length <= maxLength) return body;
  const suffix = `\n\n${COMMENT_TRUNCATION_NOTE}`;
  if (maxLength <= suffix.length) return body.slice(0, maxLength);
  let cut = maxLength - suffix.length;
  const code = body.charCodeAt(cut - 1);
  if (code >= 0xd800 && code <= 0xdbff) cut -= 1;
  const nl = body.lastIndexOf('\n', cut);
  if (nl > 0) cut = nl;
  return `${body.slice(0, cut)}${suffix}`;
}

function truncateLines(text, budget) {
  if (text.length <= budget) return text;
  const marker = '...（省略）';
  if (budget <= marker.length) return marker;
  const limit = budget - marker.length - 1;
  const kept = [];
  let used = 0;
  for (const line of text.split('\n')) {
    const next = used + (kept.length > 0 ? 1 : 0) + line.length;
    if (next > limit) break;
    kept.push(line);
    used = next;
  }
  return kept.length > 0 ? [...kept, marker].join('\n') : marker;
}

function formatSkippedFiles(files, limit = 5) {
  const clean = files.map((f) => `\`${String(f).replace(/[\r\n`<>]/g, '_')}\``);
  return clean.length <= limit
    ? clean.join(', ')
    : `${clean.slice(0, limit).join(', ')} ほか ${clean.length - limit} 件`;
}

function renderPackageDiagramComment(goReport, { marker, heading, note, field, extra }) {
  const packages = (goReport?.packages ?? []).filter(
    (pkg) => typeof pkg?.[field] === 'string' && pkg[field].trim().length > 0,
  );
  if (packages.length === 0) {
    return null;
  }

  const single = packages.length === 1;
  const blocks = [marker, heading];
  if (single) {
    blocks.push(`対象: \`${packages[0].dir}\``);
  }
  if (note) {
    blocks.push(note);
  }
  let omitted = false;
  for (let i = 0; i < packages.length; i += 1) {
    const pkg = packages[i];
    const section = [];
    if (!single) section.push(`### \`${pkg.dir}\``);
    section.push(`\`\`\`mermaid\n${pkg[field].trim()}\n\`\`\``);
    const suffix = extra?.(pkg);
    if (suffix) section.push(suffix);
    if (Array.isArray(pkg.skippedFiles) && pkg.skippedFiles.length > 0) {
      section.push(`注記: 構文エラー等により省略したファイル: ${formatSkippedFiles(pkg.skippedFiles)}`);
    }
    const candidate = omitted || i < packages.length - 1 ? [...blocks, ...section, COMMENT_TRUNCATION_NOTE] : [...blocks, ...section];
    if (candidate.join('\n\n').length <= MAX_COMMENT_BODY_LENGTH) {
      blocks.push(...section);
    } else {
      omitted = true;
    }
  }
  if (omitted) blocks.push(COMMENT_TRUNCATION_NOTE);
  return clampCommentBody(blocks.join('\n\n'));
}

export function renderGoDepCommentBody(goReport) {
  return renderPackageDiagramComment(goReport, {
    marker: GO_DEP_COMMENT_MARKER,
    heading: '## ファイル依存関係',
    note: GO_DIAGRAM_SCOPE_NOTE,
    field: 'depGraph',
    extra: (pkg) => renderCycleBlock(pkg.cycles),
  });
}

export function renderGoClassCommentBody(goReport) {
  return renderPackageDiagramComment(goReport, {
    marker: GO_CLASS_COMMENT_MARKER,
    heading: '## 型の図',
    note: GO_CLASS_DIAGRAM_SCOPE_NOTE,
    field: 'classDiagram',
  });
}

function formatTreeCommentBody({ treeHtml, stackText, goDiagramNote = null, truncated = false }) {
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
    `<pre><code>${treeHtml}`,
    '</code></pre>',
    '',
    '印: [A] 追加 / [M] 変更 / [R] 移動 / [C] コピー / [D] 削除',
  ];
  if (goDiagramNote) {
    lines.push('', '## Go 図', '', goDiagramNote);
  }
  if (truncated) lines.push('', COMMENT_TRUNCATION_NOTE);
  return lines.join('\n');
}

export function renderCommentBody({ treeHtml, stackText, goDiagramNote = null }) {
  const full = formatTreeCommentBody({ treeHtml, stackText, goDiagramNote });
  if (full.length <= MAX_COMMENT_BODY_LENGTH) return full;
  const safeNote =
    goDiagramNote && goDiagramNote.length > 2000 ? `${goDiagramNote.slice(0, 1990)}...（省略）` : goDiagramNote;
  const safeStack = truncateLines(stackText, Math.floor(MAX_COMMENT_BODY_LENGTH / 2));
  const treeBudget =
    MAX_COMMENT_BODY_LENGTH -
    formatTreeCommentBody({ treeHtml: '', stackText: safeStack, goDiagramNote: safeNote, truncated: true }).length;
  const safeTree = truncateLines(treeHtml, treeBudget);
  return clampCommentBody(
    formatTreeCommentBody({ treeHtml: safeTree, stackText: safeStack, goDiagramNote: safeNote, truncated: true }),
  );
}

export const BOT_LOGIN = 'github-actions[bot]';

function findBotComments(comments, marker) {
  return comments.filter(
    (c) => c?.user?.login === BOT_LOGIN && typeof c?.body === 'string' && c.body.includes(marker),
  );
}

export function findExistingComment(comments, marker = COMMENT_MARKER) {
  const match = findBotComments(comments, marker)[0];
  return match ? { id: match.id, body: match.body } : null;
}

export function planCommentAction(comments, { key, marker, body }) {
  const existing = findExistingComment(comments, marker);
  if (body == null) {
    return existing
      ? { key, marker, action: 'delete', commentId: existing.id }
      : { key, marker, action: 'noop', commentId: null };
  }
  if (!existing) {
    return { key, marker, action: 'create', body };
  }
  return existing.body === body
    ? { key, marker, action: 'noop', commentId: existing.id }
    : { key, marker, action: 'update', commentId: existing.id, body };
}

export function planCommentActions(comments, { treeBody, depBody, classBody }) {
  const specs = [
    { key: 'structure', marker: COMMENT_MARKER, body: treeBody },
    { key: 'go-dep', marker: GO_DEP_COMMENT_MARKER, body: depBody },
    { key: 'go-class', marker: GO_CLASS_COMMENT_MARKER, body: classBody },
    { key: 'go-diagrams-legacy', marker: LEGACY_GO_DIAGRAM_COMMENT_MARKER, body: null },
  ];
  const claimed = new Set();
  const primary = new Map();
  for (const spec of specs) {
    const match =
      spec.body == null ? null : findBotComments(comments, spec.marker).find((c) => !claimed.has(c.id));
    if (match) {
      claimed.add(match.id);
      primary.set(spec.key, match);
    }
  }

  const deleted = new Set();
  const actions = [];
  for (const spec of specs) {
    const extras = findBotComments(comments, spec.marker).filter(
      (c) => !claimed.has(c.id) && !deleted.has(c.id),
    );
    if (spec.body != null) {
      const kept = primary.get(spec.key);
      actions.push(planCommentAction(kept ? [kept] : [], spec));
    } else if (extras.length === 0) {
      actions.push({ key: spec.key, marker: spec.marker, action: 'noop', commentId: null });
    }
    for (const c of extras) {
      deleted.add(c.id);
      actions.push({ key: spec.key, marker: spec.marker, action: 'delete', commentId: c.id });
    }
  }
  return actions;
}

export async function syncPrComments({
  apiUrl,
  repository,
  prNumber,
  token,
  existingComments,
  treeBody,
  depBody,
  classBody,
  request = githubRequest,
  log = console.log,
}) {
  const actions = planCommentActions(existingComments, { treeBody, depBody, classBody });
  const issuesUrl = `${apiUrl}/repos/${repository}/issues`;

  for (const plan of actions) {
    if (plan.action === 'noop') {
      log(
        plan.commentId !== null
          ? `PR #${prNumber} ${plan.key} comment ${plan.commentId} is already up to date.`
          : `PR #${prNumber} ${plan.key} comment is not needed.`,
      );
      continue;
    }
    if (plan.action === 'create') {
      await request(`${issuesUrl}/${prNumber}/comments`, {
        token,
        method: 'POST',
        body: { body: plan.body },
      });
      log(`Created PR #${prNumber} ${plan.key} comment.`);
    } else if (plan.action === 'update') {
      await request(`${issuesUrl}/comments/${plan.commentId}`, {
        token,
        method: 'PATCH',
        body: { body: plan.body },
      });
      log(`Updated PR #${prNumber} ${plan.key} comment ${plan.commentId}.`);
    } else {
      await request(`${issuesUrl}/comments/${plan.commentId}`, { token, method: 'DELETE' });
      log(`Deleted PR #${prNumber} ${plan.key} comment ${plan.commentId}.`);
    }
  }

  return actions;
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

export function readEventContext(eventPath, repository, serverUrl = 'https://github.com') {
  const event = JSON.parse(readFileSync(eventPath, 'utf8'));
  const pr = event?.pull_request;
  if (!pr || typeof pr.number !== 'number' || !pr.head?.ref || !pr.base?.ref) {
    throw new Error(`Invalid pull_request payload in ${eventPath}`);
  }
  const prUrl =
    typeof pr.html_url === 'string' && pr.html_url.trim()
      ? pr.html_url.trim()
      : `${serverUrl.replace(/\/+$/, '')}/${repository}/pull/${pr.number}`;
  return {
    currentPr: normalizePullRequest(pr, repository),
    prUrl,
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

export function collectGoDiagrams(rootDir = process.cwd(), changedPaths = []) {
  const paths = Array.isArray(changedPaths) ? changedPaths : [];
  if (!paths.some((p) => typeof p === 'string' && p.endsWith('.go') && !p.endsWith('_test.go'))) {
    return { packages: [] };
  }

  const stdout = execFileSync('go', ['run', '.', '-root', rootDir, '-changed-stdin'], {
    cwd: GO_DIAGRAMS_DIR,
    env: { ...process.env, GOWORK: 'off' },
    input: JSON.stringify(paths),
    encoding: 'utf8',
    maxBuffer: 64 * 1024 * 1024,
  });
  const parsed = JSON.parse(stdout);
  if (!Array.isArray(parsed?.packages)) {
    throw new Error('Invalid go-diagrams output: expected an object with a packages array');
  }
  return parsed;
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

export function buildPrCommentBodies({
  rootDir = process.cwd(), trackedFiles, changedFileMap, openPrs, currentPrNumber, defaultBranch,
  collect = collectGoDiagrams, warn = console.warn,
}) {
  let goReport = { packages: [] };
  let goDiagramFailed = false;
  try {
    goReport = collect(rootDir, [...changedFileMap.keys()]);
  } catch (error) {
    goDiagramFailed = true;
    warn('Go diagram generation failed; omitting diagram comments:', error);
  }

  const depBody = renderGoDepCommentBody(goReport);
  const classBody = renderGoClassCommentBody(goReport);
  const unsurfaced = [...new Set((goReport?.packages ?? []).filter((p) => !p?.depGraph?.trim() && !p?.classDiagram?.trim()).flatMap((p) => p?.skippedFiles ?? []))].sort(compareCodePoint);
  const goDiagramNote = goDiagramFailed
    ? 'Go 依存関係図・型の図の生成に失敗したため省略しました（構文エラー等を確認してください）。'
    : unsurfaced.length > 0
      ? `構文エラー等により Go 依存関係図・型の図を省略しました（対象: ${formatSkippedFiles(unsurfaced)}）。`
      : null;

  const treeHtml = renderFileTree(buildFileTree([...trackedFiles, ...changedFileMap.keys()]), changedFileMap);
  const stackText = renderStackDiagram(openPrs, currentPrNumber, defaultBranch);
  return { treeBody: renderCommentBody({ treeHtml, stackText, goDiagramNote }), depBody, classBody };
}

async function main() {
  const token = requireEnv('GITHUB_TOKEN');
  const repository = requireEnv('GITHUB_REPOSITORY');
  const eventPath = requireEnv('GITHUB_EVENT_PATH');
  const apiUrl = (process.env.GITHUB_API_URL || 'https://api.github.com').replace(/\/+$/, '');
  const serverUrl = (process.env.GITHUB_SERVER_URL || 'https://github.com').replace(/\/+$/, '');

  const { currentPr, prUrl, defaultBranch } = readEventContext(eventPath, repository, serverUrl);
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

  const changedFileMap = buildChangedFileMap(rawPrFiles, prUrl);
  const { treeBody, depBody, classBody } = buildPrCommentBodies({
    rootDir: process.cwd(),
    trackedFiles,
    changedFileMap,
    openPrs,
    currentPrNumber: currentPr.number,
    defaultBranch,
  });

  await syncPrComments({
    apiUrl,
    repository,
    prNumber: currentPr.number,
    token,
    existingComments: rawComments,
    treeBody,
    depBody,
    classBody,
  });
}

const isEntryPoint =
  typeof process.argv[1] === 'string' && pathToFileURL(process.argv[1]).href === import.meta.url;

if (isEntryPoint) {
  main().catch((error) => {
    console.error(error);
    process.exitCode = 1;
  });
}
