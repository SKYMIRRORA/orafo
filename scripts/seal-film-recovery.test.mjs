import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import crypto from 'node:crypto';
import { sealFilmRecovery } from './seal-film-recovery.mjs';

const hash = value => crypto.createHash('sha256').update(value).digest('hex');
function fixture(t) {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'orafo-seal-test-'));
  t.after(() => { if (path.dirname(directory) === os.tmpdir() && path.basename(directory).startsWith('orafo-seal-test-')) fs.rmSync(directory, { recursive: true, force: true }); });
  const source = path.join(directory, 'source'), evidence = path.join(directory, 'evidence');
  fs.mkdirSync(source); fs.mkdirSync(evidence);
  function write(root, name, value) { const filename = path.join(root, name); fs.mkdirSync(path.dirname(filename), { recursive: true }); fs.writeFileSync(filename, Buffer.isBuffer(value) ? value : JSON.stringify(value)); }
  const media = Buffer.from('actual immutable media bytes'), digest = hash(media);
  const runs = [
    { id: 'original-success', state: 'succeeded', step: 1, modality: 'image', scope: { projectId: 'project', branchId: 'branch' } },
    { id: 'original-unknown', state: 'waiting_external', step: 1, modality: 'image', scope: { projectId: 'project', branchId: 'branch' } },
  ];
  const snapshot = { project: { id: 'project', branchId: 'branch' }, assets: [{ id: 'asset', sha256: digest, size: media.length }] };
  const checkpoint = { projectId: 'project', branchId: 'branch', runs: Object.fromEntries(runs.map(run => { const body = { goal: run.id }; return [run.id, { id: run.id, projectId: 'project', branchId: 'branch', body, bodyHash: hash(JSON.stringify(body)), state: run.state }]; })) };
  write(evidence, 'snapshot.json', snapshot); write(source, 'checkpoint.json', checkpoint);
  write(evidence, 'handoff.json', { projectId: 'project', branchId: 'branch', counts: { succeeded: 1, waiting_external: 1 }, rows: runs.map(run => ({ id: run.id, state: run.state, step: run.step, modality: run.modality, responseSHA256: hash(JSON.stringify(run)) })) });
  for (const run of runs) write(evidence, `${run.id}.json`, { run });
  write(source, `assets/${digest.slice(0, 2)}/${digest}`, media);
  write(source, 'spool/original-success-step-0001.json', { result: { outcome: 'success' }, files: [] });
  write(evidence, 'review.json', { decision: 'approved', assetId: 'asset', sha256: digest });
  write(source, 'browser-state.json', { cookies: [{ value: 'NEVER_COPY_THIS_AUTH' }] });
  const selection = { schemaVersion: 1, roots: { source, evidence },
    snapshot: { root: 'evidence', path: 'snapshot.json' }, checkpoint: { root: 'source', path: 'checkpoint.json' }, handoff: { root: 'evidence', path: 'handoff.json' },
    assetsRoot: { root: 'source', path: 'assets' }, spoolRoot: { root: 'source', path: 'spool' },
    runRecords: runs.map(run => ({ id: run.id, file: { root: 'evidence', path: `${run.id}.json` }, pointer: '/run' })),
    receiptFiles: runs.map(run => ({ root: 'evidence', path: `${run.id}.json` })), evidenceFiles: [{ root: 'evidence', path: 'review.json' }] };
  return { directory, source, evidence, digest, selection, write, output: path.join(directory, 'sealed') };
}

test('exact originals are sealed, unknown remains pending, unselected auth is excluded', t => {
  const f = fixture(t), result = sealFilmRecovery(f);
  assert.equal(result.complete, true); assert.equal(result.verifiedRuns, 2); assert.equal(result.verifiedAssets, 1); assert.equal(result.verifiedSpools, 1);
  const manifest = JSON.parse(fs.readFileSync(path.join(f.output, 'manifest.json')));
  assert.equal(manifest.databaseRestored, false); assert.equal(manifest.dispatchAllowed, false);
  assert.deepEqual(manifest.pendingReconciliation, [{ runId: 'original-unknown', originalState: 'waiting_external', reconciliation: 'pending', dispatchAllowed: false }]);
  assert.ok(fs.existsSync(path.join(f.output, 'COMPLETE')));
  assert.ok(!manifest.files.some(file => /browser-state|cookie/.test(file.path)));
  for (const file of manifest.files) assert.equal(hash(fs.readFileSync(path.join(f.output, file.path))), file.sha256);
  assert.throws(() => sealFilmRecovery(f), /already exists/);
});

test('missing exact Run response yields an incomplete bundle without COMPLETE', t => {
  const f = fixture(t); f.selection.runRecords.pop();
  const result = sealFilmRecovery(f);
  assert.equal(result.complete, false); assert.equal(result.verifiedRuns, 1);
  assert.ok(result.problems.some(problem => problem.message.includes('missing')));
  assert.ok(fs.existsSync(path.join(f.output, 'INCOMPLETE'))); assert.ok(!fs.existsSync(path.join(f.output, 'COMPLETE')));
});

test('tampered media or final Run response cannot publish COMPLETE', t => {
  const f = fixture(t);
  f.write(f.source, `assets/${f.digest.slice(0, 2)}/${f.digest}`, Buffer.from('tampered'));
  const filename = path.join(f.evidence, 'original-success.json'), run = JSON.parse(fs.readFileSync(filename)); run.run.step = 2; f.write(f.evidence, 'original-success.json', run);
  const result = sealFilmRecovery(f);
  assert.equal(result.complete, false); assert.equal(result.verifiedAssets, 0); assert.equal(result.verifiedRuns, 1);
  assert.equal(result.problems.length, 2); assert.ok(!fs.existsSync(path.join(f.output, 'COMPLETE')));
});

test('path traversal, duplicate Run IDs and explicit auth selection are rejected', t => {
  const f = fixture(t); f.selection.snapshot.path = '../snapshot.json';
  assert.throws(() => sealFilmRecovery(f), /Unsafe/); assert.ok(!fs.existsSync(f.output));
  f.selection.snapshot.path = 'snapshot.json'; f.selection.runRecords.push(f.selection.runRecords[0]);
  assert.throws(() => sealFilmRecovery(f), /Duplicate/); f.selection.runRecords.pop();
  f.selection.checkpoint.path = 'browser-state.json'; assert.throws(() => sealFilmRecovery(f), /forbidden/);
});

test('symlink and secret-bearing selected JSON cannot publish COMPLETE', t => {
  const f = fixture(t);
  fs.symlinkSync(f.evidence, path.join(f.source, 'linked'), process.platform === 'win32' ? 'junction' : 'dir');
  f.selection.evidenceFiles.push({ root: 'source', path: 'linked/review.json' });
  f.write(f.evidence, 'secret-bearing.json', { apiKey: 'NEVER_COPY_THIS_AUTH' });
  f.selection.evidenceFiles.push({ root: 'evidence', path: 'secret-bearing.json' });
  const result = sealFilmRecovery(f); assert.equal(result.complete, false);
  const manifest = fs.readFileSync(path.join(f.output, 'manifest.json'), 'utf8');
  assert.ok(!manifest.includes('NEVER_COPY_THIS_AUTH')); assert.equal(result.problems.length, 2);
  assert.ok(!fs.existsSync(path.join(f.output, 'COMPLETE')));
});
