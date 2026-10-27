import path from 'node:path';

const localPrefixes = ['evidence/', 'artifacts/', '.local/'];
const historicalPrefixes = ['docs/evidence/', 'docs/design/evidence/'];
const punctuation = /[!"#$%&'()*+,\-./:;<=>?@[\\\]^_`{|}~]/;
const mask = value => value.replace(/[^\n]/g, ' ');
const unescape = value => value.replace(/\\([!"#$%&'()*+,\-./:;<=>?@[\\\]^_`{|}~])/g, '$1');

// Dependency-free Markdown destination scanning, not a full CommonMark/HTML
// renderer. Heading fragments, raw HTML href/src and external URLs are not checked.
function withoutBlockExamples(markdown) {
  let fence, rawTag, indented = false, paragraph = false, listIndent, comment = false;
  return markdown.replace(/\r\n?/g, '\n').split('\n').map(raw => {
    let visible = raw;
    if (!fence && !rawTag) {
      visible = '';
      for (let cursor = 0; cursor < raw.length;) {
        if (comment) {
          const end = raw.indexOf('-->', cursor);
          visible += mask(raw.slice(cursor, end < 0 ? raw.length : end + 3));
          cursor = end < 0 ? raw.length : end + 3;
          comment = end < 0;
        } else if (raw.startsWith('<!--', cursor)) comment = true;
        else if (raw[cursor] === '`') { const end = codeEnd(raw, cursor); visible += raw.slice(cursor, end); cursor = end; }
        else visible += raw[cursor++];
      }
    }
    const line = visible.replace(/^(?: {0,3}>[ \t]?)+/, '');
    const list = /^( {0,3})(?:[-+*]|\d{1,9}[.)])([ \t]+)/.exec(line);
    const content = list ? line.slice(list[0].length) : line;
    const marker = /^ {0,3}(`{3,}|~{3,})(.*)$/.exec(content);
    if (fence) {
      if (marker && marker[1][0] === fence[0] && marker[1].length >= fence.length && !marker[2].trim()) fence = undefined;
      return mask(raw);
    }
    if (marker && !(marker[1][0] === '`' && marker[2].includes('`'))) {
      fence = marker[1]; paragraph = false;
      return mask(raw);
    }
    if (rawTag) {
      if (new RegExp(`</${rawTag}\\s*>`, 'i').test(line)) rawTag = undefined;
      return mask(raw);
    }
    const tag = /^ {0,3}<(pre|script|style|textarea)(?:\s|>)/i.exec(line)?.[1];
    if (tag) {
      if (!new RegExp(`</${tag}\\s*>`, 'i').test(line)) rawTag = tag;
      paragraph = false;
      return mask(raw);
    }
    if (!line.trim()) { paragraph = false; return visible; }
    const indent = /^(?: |\t)*/.exec(line)[0].replace(/\t/g, '    ').length;
    if (list) { listIndent = list[0].length; indented = false; }
    else if (listIndent !== undefined && indent < listIndent) listIndent = undefined;
    const base = listIndent ?? 0;
    if (!list && indent >= base + 4 && (indented || !paragraph)) { indented = true; return mask(raw); }
    indented = false;
    paragraph = !/^ {0,3}(?:#{1,6}(?:\s|$)|(?:[-*_][ \t]*){3,}$)/.test(line);
    return visible;
  }).join('\n');
}

function codeEnd(text, start) {
  let length = 1;
  while (text[start + length] === '`') length++;
  let cursor = start + length;
  while ((cursor = text.indexOf('`', cursor)) !== -1) {
    let end = cursor + 1;
    while (text[end] === '`') end++;
    if (end - cursor === length) return end;
    cursor = end;
  }
  return start + length;
}

function readDestination(text, start, inline) {
  let cursor = start;
  while (/\s/.test(text[cursor] ?? '') && cursor < text.length) cursor++;
  const angle = text[cursor] === '<';
  if (angle) cursor++;
  let target = '', depth = 0, ended = !angle;
  for (; cursor < text.length; cursor++) {
    const char = text[cursor];
    if (char === '\\' && punctuation.test(text[cursor + 1] ?? '')) { target += text.slice(cursor, cursor + 2); cursor++; continue; }
    if (angle && char === '>') { cursor++; ended = true; break; }
    if (angle && (char === '\n' || char === '<')) return;
    if (!angle && (char === ')' && !depth || /\s/.test(char))) break;
    if (!angle && char === '<') return;
    if (!angle && char === '(') depth++;
    if (!angle && char === ')') depth--;
    target += char;
  }
  if (!target || !ended || depth) return;
  if (inline) {
    while (/\s/.test(text[cursor] ?? '') && cursor < text.length) cursor++;
    const quote = text[cursor];
    if (quote === '"' || quote === "'" || quote === '(') {
      const close = quote === '(' ? ')' : quote;
      for (cursor++; cursor < text.length && text[cursor] !== close; cursor++) if (text[cursor] === '\\') cursor++;
      if (text[cursor++] !== close) return;
      while (/\s/.test(text[cursor] ?? '') && cursor < text.length) cursor++;
    }
    if (text[cursor] !== ')') return;
    cursor++;
  }
  return { target: unescape(target), end: cursor };
}

export function markdownDestinations(markdown) {
  const text = withoutBlockExamples(markdown), result = [], starts = [0];
  for (let i = 0; i < text.length; i++) if (text[i] === '\n') starts.push(i + 1);
  const lineAt = offset => {
    let lo = 0, hi = starts.length;
    while (lo + 1 < hi) { const middle = (lo + hi) >>> 1; if (starts[middle] <= offset) lo = middle; else hi = middle; }
    return lo + 1;
  };
  const brackets = [];
  for (let cursor = 0; cursor < text.length; cursor++) {
    if (text[cursor] === '\\') { if (punctuation.test(text[cursor + 1] ?? '')) cursor++; continue; }
    if (text[cursor] === '`') { cursor = codeEnd(text, cursor) - 1; continue; }
    if (text[cursor] === '<' && /^\/?[a-z][\w:-]*(?:\s|\/?>)/i.test(text.slice(cursor + 1))) {
      const end = text.indexOf('>', cursor + 1);
      if (end !== -1) { cursor = end; continue; }
    }
    if (text[cursor] === '[') brackets.push(cursor);
    if (text[cursor] !== ']' || !brackets.length) continue;
    const start = brackets.pop();
    const reference = text[cursor + 1] === ':' && /^ {0,3}$/.test(text.slice(starts[lineAt(start) - 1], start));
    if (text[cursor + 1] !== '(' && !reference) continue;
    const destination = readDestination(text, cursor + 2, !reference);
    if (destination) {
      result.push({ target: destination.target, line: lineAt(start) });
      brackets.length = 0;
      cursor = destination.end - 1;
    }
  }
  return result.sort((a, b) => a.line - b.line);
}

// The inventory is Git's index, never the working filesystem. Build ancestor
// directories once rather than walking every tracked file for every target.
export function documentationFileIndex(fileNames) {
  const files = new Set(fileNames), directories = new Set();
  for (const file of files) {
    let directory = path.posix.dirname(file);
    while (!directories.has(directory)) {
      directories.add(directory);
      if (directory === '.') break;
      directory = path.posix.dirname(directory);
    }
  }
  return { files, directories };
}

export function classifyDestination(file, target, inventory) {
  if (/^(?:[a-z][a-z\d+.-]*:|#|\/\/)/i.test(target)) return { kind: 'external-or-fragment' };
  let decoded;
  try { decoded = decodeURIComponent(target.split(/[?#]/)[0]); }
  catch { return { kind: 'invalid', reason: 'invalid URL encoding' }; }
  if (!decoded) return { kind: 'external-or-fragment' };
  const resolved = path.posix.normalize(decoded.startsWith('/') ? decoded.slice(1) : path.posix.join(path.posix.dirname(file), decoded)).replace(/\/$/, '') || '.';
  if (resolved === '..' || resolved.startsWith('../') || /[\0\\]/.test(resolved)) return { kind: 'invalid', resolved, reason: 'target is outside the Git repository or contains an invalid path separator' };
  const prefix = [...localPrefixes, ...historicalPrefixes].find(value => resolved === value.slice(0, -1) || resolved.startsWith(value));
  if (prefix) return { kind: 'local-evidence-unverified', resolved, boundary: historicalPrefixes.includes(prefix) ? 'historical-local-evidence' : 'local-evidence' };
  const index = inventory instanceof Set ? documentationFileIndex(inventory) : inventory;
  if (index.files.has(resolved) || index.directories.has(resolved)) return { kind: 'tracked', resolved };
  return { kind: 'missing', resolved };
}

export function auditMarkdown(documents, fileNames) {
  const index = documentationFileIndex(fileNames);
  const report = { documents: documents.size, links: 0, localEvidence: [], errors: [], counts: {} };
  for (const [file, content] of documents) {
    for (const destination of markdownDestinations(content)) {
      report.links++;
      const result = classifyDestination(file, destination.target, index);
      report.counts[result.kind] = (report.counts[result.kind] ?? 0) + 1;
      const item = { file, ...destination, ...result };
      if (result.kind === 'missing' || result.kind === 'invalid') report.errors.push(item);
      if (result.kind === 'local-evidence-unverified') report.localEvidence.push(item);
    }
  }
  return report;
}
