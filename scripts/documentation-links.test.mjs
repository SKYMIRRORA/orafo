import { test } from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtemp, mkdir, rm, writeFile, unlink } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { auditMarkdown, classifyDestination, documentationFileIndex, markdownDestinations } from './lib/documentation-links.mjs';
import { checkDocumentation } from './check-docs.mjs';

test('moved source and missing machine contract fail even when a local receipt is retained', () => {
  const docs = new Map([['docs/design/research.md', '[code](../backend/api.go) [cases](cases.json) [receipt](../../evidence/run.json)']]);
  const report = auditMarkdown(docs, ['backend/api.go', 'docs/design/research.md']);
  assert.deepEqual(report.errors.map(x => x.resolved), ['docs/backend/api.go', 'docs/design/cases.json']);
  assert.equal(report.localEvidence.length, 1);
  docs.set('docs/design/research.md', '[code](../../backend/api.go#L12) [cases](cases.json)');
  assert.equal(auditMarkdown(docs, ['backend/api.go', 'docs/design/cases.json']).errors.length, 0);
});

test('real Markdown destinations preserve spaces, parentheses, references and source line numbers', () => {
  const markdown = '[a](<../My File.md#part>) [b](../name(v2).md "title")\n[reference]: ../source.md#L12\n![image](../asset.png)';
  assert.deepEqual(markdownDestinations(markdown).map(x => [x.target, x.line]), [['../My File.md#part', 1], ['../name(v2).md', 1], ['../source.md#L12', 2], ['../asset.png', 3]]);
});

test('examples in both fence forms and inline code do not become active source links', () => {
  const markdown = '`[inline](missing.md)`\n~~~md\n[example](missing.md)\n~~~\n````md\n```\n[example](missing.md)\n````\n[real](real.md)';
  assert.deepEqual(markdownDestinations(markdown), [{ target: 'real.md', line: 9 }]);
});

test('invalid encoding, escaped repository paths and missing files block while existing directories resolve', () => {
  const report = auditMarkdown(new Map([['README.md', '[bad](%ZZ.md) [escape](../private.md) [dir](docs/) [external](https://example.com) [encoded](docs/%E4%B8%AD%E6%96%87.md)']]), ['README.md', 'docs/中文.md']);
  assert.equal(report.errors.length, 2);
  assert.equal(report.errors[0].kind, 'invalid');
  assert.equal(report.errors[1].resolved, '../private.md');
});

test('backticks in destinations and code labels remain real links; escaped open brackets do not', () => {
  const markdown = '`[example](missing.md)` [`name`](real.md) [tick](name`v2`.md) \\[escaped](missing.md)';
  assert.deepEqual(markdownDestinations(markdown).map(x => x.target), ['real.md', 'name`v2`.md']);
});

test('multiline and nested labels retain source lines without accepting incomplete syntax', () => {
  const markdown = '[outer [inner]](real.md)\n[label\ncontinued](\n<other file.md>\n)\n[broken](missing.md\n[bad](missing.md unquoted title)';
  assert.deepEqual(markdownDestinations(markdown), [{ target: 'real.md', line: 1 }, { target: 'other file.md', line: 2 }]);
});

test('reference definitions inside multiline inline code stay examples', () => {
  const markdown = '`example\n[not-a-reference]: missing.md\n`\n[reference]: real.md\n[use][reference]';
  assert.deepEqual(markdownDestinations(markdown), [{ target: 'real.md', line: 4 }]);
});

test('HTML comments do not open fences and literal comments inside code do not hide later links', () => {
  const markdown = '<!--\n```\n[example](missing.md)\n-->\n[real](real.md)\n\n```\n<!--\n```\n`<!--` [next](next.md)';
  assert.deepEqual(markdownDestinations(markdown).map(x => x.target), ['real.md', 'next.md']);
});

test('fences require a clean matching closer, including blockquote and list examples', () => {
  const markdown = '```md\n```js\n[example](missing.md)\n```\n> ~~~md\n> [example](missing.md)\n> ~~~\n- ```md\n  [example](missing.md)\n  ```\n[real](real.md)';
  assert.deepEqual(markdownDestinations(markdown).map(x => x.target), ['real.md']);
});

test('indented examples are ignored while paragraph and list continuations remain visible', () => {
  const markdown = '    [example](missing.md)\n\t[example](missing.md)\n\nparagraph\n    [continued](continued.md)\n\n- item\n  [nested](nested.md)\n\n      [example](missing.md)\n\n[real](real.md)';
  assert.deepEqual(markdownDestinations(markdown).map(x => x.target), ['continued.md', 'nested.md', 'real.md']);
});

test('raw HTML example attributes and pre blocks are not Markdown destinations', () => {
  const markdown = '<img alt="[example](missing.md)" src="not-inspected.png"> [real](real.md)\n<pre>\n[example](missing.md)\n</pre>\n[next](next.md)';
  assert.deepEqual(markdownDestinations(markdown).map(x => x.target), ['real.md', 'next.md']);
});

test('escaped Markdown punctuation survives URL decoding and directories use exact ancestors', () => {
  const inventory = documentationFileIndex(['docs/名字(v2).md', 'docs/source.go']);
  assert.deepEqual(markdownDestinations('[x](名字\\(v2\\).md)').map(x => x.target), ['名字(v2).md']);
  assert.equal(classifyDestination('README.md', 'docs/', inventory).kind, 'tracked');
  assert.equal(classifyDestination('README.md', '/docs/source.go', inventory).kind, 'tracked');
  assert.equal(classifyDestination('README.md', 'doc/', inventory).kind, 'missing');
  assert.equal(classifyDestination('README.md', 'docs/%E5%90%8D%E5%AD%97(v2).md', inventory).kind, 'tracked');
});

test('only five explicit local boundaries are unverified, never similarly named source folders', () => {
  const inventory = documentationFileIndex(['evidence/already-tracked.md']);
  for (const target of ['evidence/run.json', 'artifacts/run.json', '.local/run.json', 'docs/evidence/run.json', 'docs/design/evidence/run.json', 'evidence/already-tracked.md']) {
    assert.equal(classifyDestination('README.md', target, inventory).kind, 'local-evidence-unverified', target);
  }
  for (const target of ['backend/internal/artifacts/missing.go', 'docs/design/artifacts/missing.md', 'evidence-source/missing.md', 'docs/more/evidence/missing.md']) {
    assert.equal(classifyDestination('README.md', target, inventory).kind, 'missing', target);
  }
  assert.equal(classifyDestination('README.md', 'docs/evidence/run.json', inventory).boundary, 'historical-local-evidence');
  assert.equal(classifyDestination('README.md', 'evidence/run.json', inventory).boundary, 'local-evidence');
});

test('path escape cannot become local evidence and percent encoded separators cannot leave Git', () => {
  const inventory = documentationFileIndex(['README.md']);
  for (const target of ['../evidence/run.json', '%2e%2e/private.md', 'docs/%00.md', 'docs/%5Csecret.md']) assert.equal(classifyDestination('README.md', target, inventory).kind, 'invalid', target);
});

test('a Git submodule entry does not make untracked contents a delivered target', () => {
  const inventory = documentationFileIndex(['vendor/tool', 'docs/README.md']);
  assert.equal(classifyDestination('README.md', 'vendor/tool', inventory).kind, 'tracked');
  assert.equal(classifyDestination('README.md', 'vendor/tool/README.md', inventory).kind, 'missing');
});

test('actual Git inventory excludes untracked targets and untracked Markdown; staging changes the result', async () => {
  const root = await mkdtemp(path.join(os.tmpdir(), 'orafo-doc-links-'));
  try {
    execFileSync('git', ['init', '--quiet', root]);
    await mkdir(path.join(root, 'docs'));
    await writeFile(path.join(root, 'docs', 'tracked.MD'), '[local](../untracked.md)');
    await writeFile(path.join(root, 'untracked.md'), '[not delivered](missing.md)');
    execFileSync('git', ['-C', root, 'add', '--', 'docs/tracked.MD']);
    let report = await checkDocumentation(root);
    assert.equal(report.documents, 1);
    assert.equal(report.inventory, 'git-index-only');
    assert.deepEqual(report.errors.map(x => x.resolved), ['untracked.md']);
    execFileSync('git', ['-C', root, 'add', '--', 'untracked.md']);
    report = await checkDocumentation(root);
    assert.equal(report.documents, 2);
    assert.deepEqual(report.errors.map(x => x.resolved), ['missing.md']);
    await unlink(path.join(root, 'untracked.md'));
    await assert.rejects(checkDocumentation(root), { code: 'ENOENT' });
  } finally {
    assert.ok(path.resolve(root).startsWith(path.resolve(os.tmpdir()) + path.sep + 'orafo-doc-links-'));
    await rm(root, { recursive: true, force: true });
  }
});
