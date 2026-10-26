import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { copyFile, mkdtemp, mkdir, readFile, realpath, rm, unlink, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { applyLiveSource, liveSourceStatus, planLiveSource, rollbackLiveSource } from './frontend-live-source.mjs';

const hash = value => createHash('sha256').update(value).digest('hex');
const hasCode = code => error => error?.code === code;
const at = (root, relative) => path.join(root, ...relative.split('/'));

async function fixture(t) {
  const base = await mkdtemp(path.join(await realpath(os.tmpdir()), 'orafo-live-source-'));
  assert.ok(path.basename(base).startsWith('orafo-live-source-'));
  t.after(() => rm(base, { recursive: true, force: true }));
  const target = path.join(base, 'target');
  const candidate = path.join(target, '.local', 'task', 'candidate');
  const backupRoot = path.join(target, '.local', 'task', 'backups');
  const baseline = path.join(target, '.local', 'task', 'baseline.json');
  const originals = {
    'package.json': '{"private":true}\n',
    'scripts/unchanged.mjs': 'original script\n',
    'web/app/page.tsx': 'original page with uncommitted work\n',
    'web/components/base.css': 'original CSS with uncommitted work\n',
    'web/components/panel.tsx': 'original panel\n',
    'web/vite.config.ts': 'unchanged Vite configuration\n',
  };
  for (const [relative, body] of Object.entries(originals)) {
    await mkdir(path.dirname(at(target, relative)), { recursive: true });
    await writeFile(at(target, relative), body);
    await mkdir(path.dirname(at(candidate, relative)), { recursive: true });
    await writeFile(at(candidate, relative), body);
  }
  await writeFile(at(candidate, 'web/app/page.tsx'), 'updated page\n');
  await writeFile(at(candidate, 'web/components/base.css'), 'updated CSS\n');
  await writeFile(at(candidate, 'web/components/new-panel.tsx'), 'new panel\n');
  await writeFile(at(candidate, 'web/components/new-panel.css'), 'new CSS\n');
  await writeFile(baseline, JSON.stringify({ sourceRoot: target, sourceCommit: '2041f1a5f3b4', createdAt: '2026-10-26T00:00:00Z', files: Object.fromEntries(Object.entries(originals).map(([relative, body]) => [relative, hash(body)])) }, null, 2));
  const options = { target, baseline, candidate, backupRoot, source: 'R-1026-03/04' };
  return { base, ...options, originals, options, plan: () => planLiveSource(options) };
}

test('plan is read-only, verifies the complete baseline, and lists only ordered UI changes', async t => {
  const f = await fixture(t);
  await writeFile(at(f.candidate, 'web/tsconfig.tsbuildinfo'), '{"compiler":"generated output"}');
  const document = await f.plan();
  assert.match(document.planDigest, /^[a-f0-9]{64}$/);
  assert.equal(document.plan.baselineFileCount, Object.keys(f.originals).length);
  assert.deepEqual(document.plan.changes.map(change => change.path), ['web/components/new-panel.css', 'web/components/new-panel.tsx', 'web/components/base.css', 'web/app/page.tsx']);
  assert.equal(document.plan.changes[0].oldSHA256, null);
  assert.equal(document.plan.changes.at(-1).oldSHA256, hash(f.originals['web/app/page.tsx']));
  assert.equal(document.plan.currentDigest, 'none');
  await assert.rejects(readFile(path.join(f.backupRoot, 'current.json')), { code: 'ENOENT' });
  assert.equal((await liveSourceStatus(f.options)).planDigest, null);
  for (const [relative, body] of Object.entries(f.originals)) assert.equal(await readFile(at(f.target, relative), 'utf8'), body);
});

test('apply backs up uncommitted originals and writes the public four-field sidecar in the same update', async t => {
  const f = await fixture(t);
  const document = await f.plan();
  const receipt = await applyLiveSource({ document, expected: document.planDigest });
  assert.equal(receipt.applied, true);
  assert.deepEqual(receipt.appliedPaths.map(item => item.path), [...document.plan.changes.map(change => change.path), 'web/public/frontend-delivery.json']);
  assert.equal(await readFile(at(f.target, 'web/app/page.tsx'), 'utf8'), 'updated page\n');
  assert.equal(await readFile(at(f.target, 'package.json'), 'utf8'), f.originals['package.json']);
  assert.equal(await readFile(at(receipt.backup, 'originals/web/app/page.tsx'), 'utf8'), f.originals['web/app/page.tsx']);
  assert.equal(await readFile(at(receipt.backup, 'displaced/web/app/page.tsx'), 'utf8'), f.originals['web/app/page.tsx']);
  const metadata = JSON.parse(await readFile(at(f.target, 'web/public/frontend-delivery.json'), 'utf8'));
  assert.deepEqual(Object.keys(metadata).sort(), ['format', 'publishedAt', 'release', 'source']);
  assert.equal(metadata.release, document.planDigest);
  assert.equal(metadata.source, 'R-1026-03/04');
  const status = await liveSourceStatus(f.options);
  assert.equal(status.sidecarMatches, true);
  assert.equal(status.locked, false);
  assert.equal(status.planDigest, document.planDigest);
  assert.equal(status.currentDigest, receipt.currentDigest);
});

test('wrong plan digests, target drift and candidate drift never overwrite current work', async t => {
  const f = await fixture(t);
  const document = await f.plan();
  await assert.rejects(applyLiveSource({ document, expected: 'a'.repeat(64) }), hasCode('PLAN_CAS_REQUIRED'));
  const tampered = structuredClone(document);
  tampered.plan.changes[0].path = 'backend/private.go';
  await assert.rejects(applyLiveSource({ document: tampered, expected: document.planDigest }), hasCode('PLAN_CAS_REQUIRED'));
  await writeFile(at(f.target, 'scripts/unchanged.mjs'), 'new external work\n');
  await assert.rejects(applyLiveSource({ document, expected: document.planDigest }), hasCode('BASELINE_DRIFT'));
  assert.equal(await readFile(at(f.target, 'scripts/unchanged.mjs'), 'utf8'), 'new external work\n');
  assert.equal(await readFile(at(f.target, 'web/app/page.tsx'), 'utf8'), f.originals['web/app/page.tsx']);
  await writeFile(at(f.target, 'scripts/unchanged.mjs'), f.originals['scripts/unchanged.mjs']);
  await writeFile(at(f.candidate, 'web/components/new-panel.css'), 'new candidate revision\n');
  await assert.rejects(applyLiveSource({ document, expected: document.planDigest }), hasCode('PLAN_CHANGED'));
  assert.equal((await liveSourceStatus(f.options)).currentDigest, 'none');
});

test('only UI source changes are allowed: no packages, Vite config, arbitrary JSON, deletions or unknown additions', async t => {
  const f = await fixture(t);
  await writeFile(at(f.candidate, 'package.json'), '{"changed":true}\n');
  await assert.rejects(f.plan(), hasCode('UNSUPPORTED_CHANGE'));
  await writeFile(at(f.candidate, 'package.json'), f.originals['package.json']);
  await writeFile(at(f.candidate, 'web/vite.config.ts'), 'restart a server\n');
  await assert.rejects(f.plan(), hasCode('UNSUPPORTED_CHANGE'));
  await writeFile(at(f.candidate, 'web/vite.config.ts'), f.originals['web/vite.config.ts']);
  await writeFile(at(f.candidate, 'web/components/arbitrary.json'), '{"not":"allowed"}');
  await assert.rejects(f.plan(), hasCode('UNSUPPORTED_CHANGE'));
  await unlink(at(f.candidate, 'web/components/arbitrary.json'));
  await unlink(at(f.candidate, 'web/components/panel.tsx'));
  await assert.rejects(f.plan(), hasCode('CANDIDATE_MISSING'));
  await writeFile(at(f.candidate, 'web/components/panel.tsx'), f.originals['web/components/panel.tsx']);
  await writeFile(at(f.target, 'web/components/new-panel.css'), 'untracked external UI work\n');
  await assert.rejects(f.plan(), hasCode('UNTRACKED_TARGET_CHANGE'));
  assert.equal(await readFile(at(f.target, 'web/components/new-panel.css'), 'utf8'), 'untracked external UI work\n');
});

test('the shared target lock cannot be stolen by a second update', async t => {
  const f = await fixture(t);
  const document = await f.plan();
  const lock = path.join(f.target, '.local', 'frontend-live-source', 'apply.lock');
  await mkdir(lock, { recursive: true });
  await writeFile(path.join(lock, 'owner.json'), '{"owner":"other chat"}');
  await assert.rejects(applyLiveSource({ document, expected: document.planDigest }), hasCode('APPLY_LOCKED'));
  assert.equal((await liveSourceStatus(f.options)).locked, true);
  assert.equal(await readFile(at(f.target, 'web/app/page.tsx'), 'utf8'), f.originals['web/app/page.tsx']);
  assert.equal(await readFile(path.join(lock, 'owner.json'), 'utf8'), '{"owner":"other chat"}');
});

test('a real commit failure rolls back applied files and sidecar while preserving all backups', async t => {
  const f = await fixture(t);
  const document = await f.plan();
  // An unknown receipt directory must not be overwritten; this fails after source writes.
  const blocker = path.join(f.target, '.local', 'frontend-live-source', 'receipts', document.planDigest + '.json');
  await mkdir(blocker, { recursive: true });
  let failure;
  try { await applyLiveSource({ document, expected: document.planDigest }); }
  catch (error) { failure = error; }
  assert.ok(failure?.receipt, 'failed transaction must return the persistent recovery receipt');
  const recovery = JSON.parse(await readFile(failure.receipt, 'utf8'));
  assert.equal(recovery.applied, false);
  assert.equal(recovery.rolledBack, true);
  assert.deepEqual(recovery.conflicts, []);
  assert.ok(recovery.changedPaths.includes('web/app/page.tsx'));
  for (const [relative, body] of Object.entries(f.originals)) assert.equal(await readFile(at(f.target, relative), 'utf8'), body);
  await assert.rejects(readFile(at(f.target, 'web/components/new-panel.css')), { code: 'ENOENT' });
  await assert.rejects(readFile(at(f.target, 'web/public/frontend-delivery.json')), { code: 'ENOENT' });
  assert.equal((await liveSourceStatus(f.options)).currentDigest, 'none');
  assert.equal((await liveSourceStatus(f.options)).locked, false);
  assert.equal(await readFile(at(recovery.backup, 'originals/web/components/base.css'), 'utf8'), f.originals['web/components/base.css']);
});

test('rollback keeps concurrent live edits and restores only files still containing this update bytes', async t => {
  const f = await fixture(t);
  const transaction = path.join(f.backupRoot, 'rollback-fixture');
  const entries = [
    { path: 'web/components/base.css', old: f.originals['web/components/base.css'], next: 'our CSS\n', external: 'another chat CSS\n' },
    { path: 'web/app/page.tsx', old: f.originals['web/app/page.tsx'], next: 'our page\n', lateOriginal: 'late work on the original open inode\n' },
  ];
  const records = [];
  for (const entry of entries) {
    const destination = at(f.target, entry.path);
    const displaced = at(transaction, 'displaced/' + entry.path);
    await mkdir(path.dirname(displaced), { recursive: true });
    await copyFile(destination, displaced);
    await writeFile(destination, entry.external ?? entry.next);
    if (entry.lateOriginal) await writeFile(displaced, entry.lateOriginal);
    records.push({ path: entry.path, destination, displaced, installed: true, oldSHA256: hash(entry.old), newSHA256: hash(entry.next) });
  }
  const conflicts = await rollbackLiveSource(records, transaction);
  assert.deepEqual(conflicts.map(item => item.path), ['web/components/base.css']);
  assert.equal(await readFile(at(f.target, 'web/components/base.css'), 'utf8'), 'another chat CSS\n');
  assert.equal(await readFile(at(f.target, 'web/app/page.tsx'), 'utf8'), 'late work on the original open inode\n');
  assert.equal(await readFile(at(transaction, 'displaced/web/components/base.css'), 'utf8'), f.originals['web/components/base.css']);
});

test('private backups must be outside the candidate and baseline root must match the explicit live target', async t => {
  const f = await fixture(t);
  await assert.rejects(planLiveSource({ ...f.options, backupRoot: path.join(f.base, 'outside-backups') }), hasCode('INVALID_BACKUP_ROOT'));
  await assert.rejects(planLiveSource({ ...f.options, backupRoot: path.join(f.candidate, 'backups') }), hasCode('INVALID_BACKUP_ROOT'));
  const baseline = JSON.parse(await readFile(f.baseline, 'utf8'));
  baseline.sourceRoot = f.candidate;
  await writeFile(f.baseline, JSON.stringify(baseline));
  await assert.rejects(f.plan(), hasCode('INVALID_BASELINE'));
});
