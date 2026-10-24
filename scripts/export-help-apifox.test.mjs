import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { mkdtemp, readFile, readdir, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { exportHelp, projectRoot, validateHelpProject, validatePublicUrl } from './export-help-apifox.mjs';

async function removeTestDirectory(directory) {
  const resolved = path.resolve(directory);
  assert.equal(path.dirname(resolved), path.resolve(os.tmpdir()));
  assert.match(path.basename(resolved), /^orafo-help-(?:export|stale)-/);
  await rm(resolved, { recursive: true, force: true });
}

test('all help articles have actual source bodies, unique IDs and resolvable related articles', async () => {
  const { articles, config } = await validateHelpProject();
  const catalog = JSON.parse(await readFile(path.join(projectRoot, 'docs/help/catalog.json'), 'utf8'));
  assert.equal(articles.length, catalog.length);
  assert.equal(new Set(articles.map(article => article.id)).size, articles.length);
  assert.equal(typeof config.siteUrl, 'string');
  for (const article of articles) {
    assert.match(article.body, /## 常见问题/);
    assert.match(article.body, /^1\. /m);
    assert.equal(article.body.match(/^# /gm)?.length, 1);
    assert.equal(article.body.split(/\r?\n/)[0], `# ${article.title}`, `Title differs: ${article.id}`);
  }
  const actions = JSON.parse(await readFile(path.join(projectRoot, 'docs/help/actions.json'), 'utf8'));
  const linkedActions = new Set();
  for (const article of articles) {
    const links = [...article.body.matchAll(/\]\(#orafo-open\/([^)]*)\)/g)];
    assert.ok(links.length > 0, `No actual entry: ${article.id}`);
    for (const match of links) {
      assert.ok(Object.prototype.hasOwnProperty.call(actions, match[1]), `Unknown action in ${article.id}`);
      linkedActions.add(match[1]);
    }
  }
  assert.deepEqual([...linkedActions].sort(), Object.keys(actions).sort());
});

test('only public HTTPS URLs without credentials or secret query parameters can be configured', () => {
  for (const value of ['', 'https://help.example.com', 'https://docs.example.com/doc-123#section', 'https://docs.example.com/help?lang=zh']) assert.doesNotThrow(() => validatePublicUrl(value));
  for (const value of [null, 3, 'javascript:alert(1)', 'http://docs.example.com', 'https://user:pass@docs.example.com', 'https://docs.example.com/?access_token=secret', 'https://docs.example.com/?PASSWORD=secret', 'https://docs.example.com/?%61pi_key=secret', 'https://docs.example.com/\nhelp']) assert.throws(() => validatePublicUrl(value));
});

test('exported Markdown is byte-identical to its single source and internal API is opt-in', async () => {
  const temp = await mkdtemp(path.join(os.tmpdir(), 'orafo-help-export-'));
  try {
    const { manifest, outDir } = await exportHelp({ outDir: temp });
    const { articles } = await validateHelpProject();
    assert.equal(manifest.articles.length, articles.length);
    assert.equal('internalApi' in manifest, false);
    assert.equal((await readdir(temp)).includes('internal-api'), false);
    for (const article of manifest.articles) {
      const source = await readFile(path.join(projectRoot, 'docs', 'help', article.file));
      const exported = await readFile(path.join(outDir, article.file));
      assert.deepEqual(exported, source);
      assert.equal(article.sha256, createHash('sha256').update(exported).digest('hex'));
    }
    await exportHelp({ outDir: temp, includeInternalApi: true });
    assert.deepEqual(await readFile(path.join(temp, 'internal-api', 'openapi.json')), await readFile(path.join(projectRoot, 'backend', 'openapi.json')));
  } finally { await removeTestDirectory(temp); }
});

test('export refuses source overwrites and stale articles without deleting any files', async () => {
  await assert.rejects(exportHelp({ outDir: path.join(projectRoot, 'docs', 'help') }), /不能覆盖/);
  const temp = await mkdtemp(path.join(os.tmpdir(), 'orafo-help-stale-'));
  try {
    await exportHelp({ outDir: temp });
    const staleFile = path.join(temp, 'articles', 'old-article.md');
    await writeFile(staleFile, '# Old article\n');
    await assert.rejects(exportHelp({ outDir: temp }), /含旧文章/);
    assert.equal(await readFile(staleFile, 'utf8'), '# Old article\n');
  } finally { await removeTestDirectory(temp); }
});
