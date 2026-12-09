import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const GO_DIAGRAMS_DIR = join(dirname(fileURLToPath(import.meta.url)), 'go-diagrams');

export const COMMENT_MARKER = '<!-- pr-structure-diagram -->';

export const GO_DIAGRAM_SCOPE_NOTE =
  '範囲: 差分ファイルと、差分ファイルが参照する依存先・差分ファイルを参照する依存元（各1ホップ）のみ表示します（差分ファイル名は Files changed へリンク、`[影響]` は差分外）。';

export const MAX_EDGE_SYMBOLS = 5;

const STRUCT_RELATION_LEGEND = '関係: *-- フィールド保持 / ..> メソッド・関数参照';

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

export function formatEdgeSymbols(symbols) {
  if (!Array.isArray(symbols) || symbols.length === 0) {
    return '';
  }
  if (symbols.length <= MAX_EDGE_SYMBOLS) {
    return symbols.join(', ');
  }
  const visibleCount = MAX_EDGE_SYMBOLS - 1;
  return `${symbols.slice(0, visibleCount).join(', ')}, ... (+${symbols.length - visibleCount})`;
}

function formatFileNodeHtml(file, changedFileMap) {
  if (!file.inDiff) {
    return `${escapeHtml(file.label)} [影響]`;
  }
  const change = changedFileMap?.get(file.path);
  if (change) {
    return `<a href="${escapeHtml(change.url)}">${escapeHtml(file.label)}</a>`;
  }
  return escapeHtml(file.label);
}

function formatCycleFile(label, fileByLabel, changedFileMap) {
  if (fileByLabel && changedFileMap) {
    const file = fileByLabel.get(label);
    if (file?.inDiff) {
      const change = changedFileMap.get(file.path);
      if (change) {
        return `[\`${label}\`](${change.url})`;
      }
    }
  }
  return `\`${label}\``;
}

export function formatCycle(cycle, fileByLabel = null, changedFileMap = null) {
  if (!Array.isArray(cycle) || cycle.length === 0) {
    return '';
  }
  if (cycle.length === 2) {
    return `${formatCycleFile(cycle[0], fileByLabel, changedFileMap)} ⇄ ${formatCycleFile(cycle[1], fileByLabel, changedFileMap)}`;
  }
  return [...cycle, cycle[0]]
    .map((file) => formatCycleFile(file, fileByLabel, changedFileMap))
    .join(' → ');
}

function renderPreCodeBlock(html) {
  return `<pre><code>${html}\n</code></pre>`;
}

function renderCycleBlock(cycles, fileByLabel = null, changedFileMap = null) {
  if (!Array.isArray(cycles) || cycles.length === 0) {
    return '';
  }
  if (cycles.length === 1) {
    return `循環依存を検出: ${formatCycle(cycles[0], fileByLabel, changedFileMap)}`;
  }
  return [
    '循環依存を検出:',
    ...cycles.map((cycle) => `- ${formatCycle(cycle, fileByLabel, changedFileMap)}`),
  ].join('\n');
}

export function renderDepGraphHtml(pkg, changedFileMap = new Map()) {
  const files = Array.isArray(pkg?.files) ? pkg.files : [];
  const edges = Array.isArray(pkg?.edges) ? pkg.edges : [];
  const fileByLabel = new Map(files.map((file) => [file.label, file]));

  const edgesByFrom = new Map();
  const connectedLabels = new Set();
  for (const edge of edges) {
    connectedLabels.add(edge.from);
    connectedLabels.add(edge.to);
    const list = edgesByFrom.get(edge.from);
    if (list) {
      list.push(edge);
    } else {
      edgesByFrom.set(edge.from, [edge]);
    }
  }

  const lines = [];
  for (const file of files) {
    const outgoing = edgesByFrom.get(file.label) ?? [];
    const sourceHtml = formatFileNodeHtml(file, changedFileMap);
    if (outgoing.length > 0) {
      lines.push(sourceHtml);
      for (let i = 0; i < outgoing.length; i += 1) {
        const edge = outgoing[i];
        const connector = i === outgoing.length - 1 ? '└──▶ ' : '├──▶ ';
        const targetFile = fileByLabel.get(edge.to);
        const targetHtml = targetFile
          ? formatFileNodeHtml(targetFile, changedFileMap)
          : escapeHtml(edge.to);
        const symbolsText = formatEdgeSymbols(edge.symbols);
        const suffix = symbolsText ? ` (${escapeHtml(symbolsText)})` : '';
        lines.push(`${connector}${targetHtml}${suffix}`);
      }
    } else if (!connectedLabels.has(file.label)) {
      lines.push(`${sourceHtml} (依存なし)`);
    }
  }

  return lines.join('\n');
}

export function renderStructDiagramHtml(pkg, changedFileMap = new Map()) {
  const structs = Array.isArray(pkg?.structs) ? pkg.structs : [];
  if (structs.length === 0) {
    return '';
  }

  const structByName = new Map(structs.map((st) => [st.name, st]));
  const compositionsByFrom = new Map();
  for (const rel of pkg?.compositions ?? []) {
    const list = compositionsByFrom.get(rel.from);
    if (list) {
      list.push(rel);
    } else {
      compositionsByFrom.set(rel.from, [rel]);
    }
  }
  const dependenciesByFrom = new Map();
  for (const dep of pkg?.dependencies ?? []) {
    const list = dependenciesByFrom.get(dep.from);
    if (list) {
      list.push(dep);
    } else {
      dependenciesByFrom.set(dep.from, [dep]);
    }
  }

  function formatTypeNameHtml(name) {
    const st = structByName.get(name);
    if (st?.inDiff) {
      const change = changedFileMap?.get(st.path);
      if (change) {
        return `<a href="${escapeHtml(change.url)}">${escapeHtml(name)}</a>`;
      }
    }
    return escapeHtml(name);
  }

  const blocks = [];
  for (const st of structs) {
    const typeHtml = formatTypeNameHtml(st.name);
    const fileHtml = formatFileNodeHtml(
      { label: st.file, path: st.path, inDiff: st.inDiff },
      changedFileMap,
    );
    const lines = [`struct ${typeHtml} (${fileHtml})`];

    for (const f of st.fields ?? []) {
      lines.push(`  ${f.exported ? '+' : '-'} ${escapeHtml(f.name)} ${escapeHtml(f.type)}`);
    }

    for (const m of st.methods ?? []) {
      const returnsSuffix = m.returns ? ` ${escapeHtml(m.returns)}` : '';
      lines.push(
        `  ${m.exported ? '+' : '-'} ${escapeHtml(m.name)}(${escapeHtml(m.params)})${returnsSuffix}`,
      );
    }

    for (const rel of compositionsByFrom.get(st.name) ?? []) {
      lines.push(`  *-- ${formatTypeNameHtml(rel.to)}`);
    }

    for (const dep of dependenciesByFrom.get(st.name) ?? []) {
      const labelsText = Array.isArray(dep.labels) ? dep.labels.join(', ') : '';
      const labelsSuffix = labelsText ? ` (${escapeHtml(labelsText)})` : '';
      lines.push(`  ..&gt; ${formatTypeNameHtml(dep.to)}${labelsSuffix}`);
    }

    blocks.push(lines.join('\n'));
  }

  return blocks.join('\n\n');
}

function hasStructRelations(pkg) {
  return (
    (Array.isArray(pkg?.compositions) && pkg.compositions.length > 0) ||
    (Array.isArray(pkg?.dependencies) && pkg.dependencies.length > 0)
  );
}

export function renderGoDiagramSections(goReport, changedFileMap = new Map()) {
  if (!goReport || !Array.isArray(goReport.packages)) {
    return '';
  }

  const packages = goReport.packages.filter(
    (pkg) => Array.isArray(pkg?.files) && pkg.files.length > 0,
  );
  if (packages.length === 0) {
    return '';
  }

  const sections = [];

  if (packages.length === 1) {
    const [pkg] = packages;
    const fileByLabel = new Map(pkg.files.map((file) => [file.label, file]));
    const depBlocks = [
      '## ファイル依存関係',
      `対象: \`${pkg.dir}\``,
      GO_DIAGRAM_SCOPE_NOTE,
      renderPreCodeBlock(renderDepGraphHtml(pkg, changedFileMap)),
    ];
    const cycleBlock = renderCycleBlock(pkg.cycles, fileByLabel, changedFileMap);
    if (cycleBlock) {
      depBlocks.push(cycleBlock);
    }
    sections.push(depBlocks.join('\n\n'));

    const structHtml = renderStructDiagramHtml(pkg, changedFileMap);
    if (structHtml) {
      const structBlocks = ['## 型の図', renderPreCodeBlock(structHtml)];
      if (hasStructRelations(pkg)) {
        structBlocks.push(STRUCT_RELATION_LEGEND);
      }
      sections.push(structBlocks.join('\n\n'));
    }

    return sections.join('\n\n');
  }

  const depBlocks = ['## ファイル依存関係', GO_DIAGRAM_SCOPE_NOTE];
  for (const pkg of packages) {
    const fileByLabel = new Map(pkg.files.map((file) => [file.label, file]));
    depBlocks.push(`### \`${pkg.dir}\``, renderPreCodeBlock(renderDepGraphHtml(pkg, changedFileMap)));
    const cycleBlock = renderCycleBlock(pkg.cycles, fileByLabel, changedFileMap);
    if (cycleBlock) {
      depBlocks.push(cycleBlock);
    }
  }
  sections.push(depBlocks.join('\n\n'));

  const renderedStructPackages = [];
  for (const pkg of packages) {
    const structHtml = renderStructDiagramHtml(pkg, changedFileMap);
    if (structHtml) {
      renderedStructPackages.push({ pkg, structHtml });
    }
  }
  if (renderedStructPackages.length > 0) {
    const structBlocks = ['## 型の図'];
    for (const { pkg, structHtml } of renderedStructPackages) {
      structBlocks.push(`### \`${pkg.dir}\``, renderPreCodeBlock(structHtml));
    }
    if (renderedStructPackages.some(({ pkg }) => hasStructRelations(pkg))) {
      structBlocks.push(STRUCT_RELATION_LEGEND);
    }
    sections.push(structBlocks.join('\n\n'));
  }

  return sections.join('\n\n');
}

export function renderCommentBody({ treeHtml, stackText, goReport, changedFileMap = new Map() }) {
  const base = [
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
  ].join('\n');

  const goSections = renderGoDiagramSections(goReport, changedFileMap);
  return goSections ? `${base}\n\n${goSections}` : base;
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
  const hasNonTestGo = paths.some(
    (p) => typeof p === 'string' && p.endsWith('.go') && !p.endsWith('_test.go'),
  );
  if (!hasNonTestGo) {
    return { packages: [] };
  }

  const stdout = execFileSync('go', ['run', '.', '-root', rootDir, '-changed-stdin'], {
    cwd: GO_DIAGRAMS_DIR,
    input: JSON.stringify(paths),
    encoding: 'utf8',
    maxBuffer: 64 * 1024 * 1024,
  });

  let parsed;
  try {
    parsed = JSON.parse(stdout);
  } catch (error) {
    throw new Error(`Invalid JSON output from go-diagrams: ${error.message}`);
  }

  if (!parsed || typeof parsed !== 'object' || !Array.isArray(parsed.packages)) {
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
  const goReport = collectGoDiagrams(process.cwd(), [...changedFileMap.keys()]);
  const treeHtml = renderFileTree(
    buildFileTree([...trackedFiles, ...changedFileMap.keys()]),
    changedFileMap,
  );
  const stackText = renderStackDiagram(openPrs, currentPr.number, defaultBranch);
  const body = renderCommentBody({ treeHtml, stackText, goReport, changedFileMap });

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
