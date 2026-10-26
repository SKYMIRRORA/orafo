#!/usr/bin/env node
import { createHash, randomUUID } from 'node:crypto';
import { realpathSync } from 'node:fs';
import { link, lstat, mkdir, open, readFile, readdir, realpath, rename, rmdir, unlink } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const HASH = /^[a-f0-9]{64}$/;
const SIDECAR = 'web/public/frontend-delivery.json';
const OMIT_DIRECTORIES = new Set(['node_modules', 'dist', 'coverage', 'test-results', 'playwright-report']);
const sha256 = bytes => createHash('sha256').update(bytes).digest('hex');
const encode = value => Buffer.from(JSON.stringify(value, null, 2) + '\n');
const samePath = (a, b) => process.platform === 'win32' ? a.toLowerCase() === b.toLowerCase() : a === b;

export class LiveSourceError extends Error {
  constructor(code, message, receipt) { super(message); this.code = code; if (receipt) this.receipt = receipt; }
}
const fail = (code, message) => { throw new LiveSourceError(code, message); };

function absolute(value, label) {
  if (typeof value !== 'string' || !path.isAbsolute(value) || value.includes('\0')) fail('INVALID_PATH', label + ' must be an absolute path');
  const result = path.resolve(value);
  if (result === path.parse(result).root) fail('INVALID_PATH', label + ' cannot be a filesystem root');
  return result;
}

function inside(parent, child) {
  const relative = path.relative(parent, child);
  return relative === '' || !path.isAbsolute(relative) && relative !== '..' && !relative.startsWith('..' + path.sep);
}

function relativeFile(value) {
  if (typeof value !== 'string' || !value || value.length > 1024 || value.startsWith('/') || value.includes('\\')) return false;
  return value.split('/').every(part => part && part !== '.' && part !== '..' && !part.startsWith('.') && !/[:<>|"*?\x00-\x1f]/.test(part) && !/^(?:CON|PRN|AUX|NUL|COM[1-9]|LPT[1-9])(?:\.|$)/i.test(part));
}

function allowedUI(value) {
  return relativeFile(value) && value.startsWith('web/') && /\.(?:tsx|ts|css)$/.test(value) &&
    !value.split('/').some(part => OMIT_DIRECTORIES.has(part)) &&
    !/(?:^|\/)(?:vite|vitest|playwright|postcss|tailwind)\.config\./.test(value);
}

async function ordinary(file, kind = 'file', maximum = 64 * 1024 * 1024) {
  const info = await lstat(file);
  if (info.isSymbolicLink() || (kind === 'file' ? !info.isFile() : !info.isDirectory()) || !samePath(await realpath(file), path.resolve(file))) fail('UNSAFE_PATH', 'Only ordinary paths without linked parents are allowed');
  if (kind === 'file' && info.size > maximum) fail('SIZE_LIMIT', 'Source or metadata exceeds its size limit');
  return info;
}

async function directory(directory, create = false) {
  directory = absolute(directory, 'Directory');
  let current = path.parse(directory).root;
  for (const part of path.relative(current, directory).split(path.sep).filter(Boolean)) {
    current = path.join(current, part);
    try { await ordinary(current, 'directory'); }
    catch (error) {
      if (error.code !== 'ENOENT' || !create) throw error;
      try { await mkdir(current, { mode: 0o700 }); } catch (created) { if (created.code !== 'EEXIST') throw created; }
      await ordinary(current, 'directory');
    }
  }
  return directory;
}

async function bytes(file, maximum) {
  await ordinary(file, 'file', maximum);
  return readFile(file);
}

async function optionalBytes(file) {
  try { return await bytes(file); } catch (error) { if (error.code === 'ENOENT') return null; throw error; }
}

async function json(file) {
  const raw = await bytes(file, 8 * 1024 * 1024);
  try { return { value: JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(raw)), raw, digest: sha256(raw) }; }
  catch { fail('INVALID_JSON', 'Expected ordinary UTF-8 JSON metadata'); }
}

async function durable(file, value, exclusive = true) {
  const handle = await open(file, exclusive ? 'wx' : 'w', 0o600);
  try { await handle.writeFile(value); await handle.sync(); }
  finally { await handle.close(); }
}

async function atomicMetadata(file, value) {
  const temporary = path.join(path.dirname(file), '.live-metadata-' + randomUUID());
  await durable(temporary, value);
  try { await rename(temporary, file); }
  finally { await unlink(temporary).catch(error => { if (error.code !== 'ENOENT') throw error; }); }
}

const controlRoot = target => path.join(target, '.local', 'frontend-live-source');
const sourcePath = (root, relative) => path.join(root, ...relative.split('/'));

async function currentState(target) {
  const file = path.join(controlRoot(target), 'current.json');
  const raw = await optionalBytes(file);
  if (!raw) return { digest: 'none', value: null };
  let value;
  try { value = JSON.parse(raw.toString('utf8')); } catch { fail('INVALID_CURRENT', 'Shared frontend source state is invalid'); }
  if (value.format !== 1 || !HASH.test(value.planDigest ?? '') || !HASH.test(value.sidecarSHA256 ?? '')) fail('INVALID_CURRENT', 'Shared frontend source state is invalid');
  return { digest: sha256(raw), value };
}

async function baselineInput({ target, baseline }) {
  const manifest = await json(baseline);
  if (!manifest.value || !samePath(absolute(manifest.value.sourceRoot, 'Baseline source root'), target) || !/^[a-f0-9]{7,40}$/i.test(manifest.value.sourceCommit ?? '') || !manifest.value.files || typeof manifest.value.files !== 'object' || Array.isArray(manifest.value.files)) fail('INVALID_BASELINE', 'Baseline source root, commit or file inventory is invalid');
  const files = Object.entries(manifest.value.files).sort(([a], [b]) => a.localeCompare(b, 'en'));
  if (!files.length || files.length > 20_000) fail('INVALID_BASELINE', 'Baseline file inventory is empty or too large');
  for (const [relative, digest] of files) {
    if (!relativeFile(relative) || !HASH.test(digest ?? '') || relative === SIDECAR || relative.split('/').some(part => OMIT_DIRECTORIES.has(part))) fail('INVALID_BASELINE', 'Baseline cannot include private, generated or invalid paths');
  }
  return { ...manifest, files };
}

async function verifyBaseline(target, files, replacements = new Map()) {
  for (const [relative, digest] of files) {
    const actual = await optionalBytes(sourcePath(target, relative));
    if (!actual || sha256(actual) !== (replacements.get(relative) ?? digest)) fail('BASELINE_DRIFT', 'Source changed outside the approved baseline: ' + relative);
  }
}

async function candidateFiles(candidate) {
  const result = [];
  async function walk(full, prefix) {
    await ordinary(full, 'directory');
    for (const entry of (await readdir(full, { withFileTypes: true })).sort((a, b) => a.name.localeCompare(b.name, 'en'))) {
      if (entry.name.startsWith('.') || entry.name.endsWith('.tsbuildinfo') || OMIT_DIRECTORIES.has(entry.name)) continue;
      const relative = prefix + entry.name;
      if (entry.isSymbolicLink()) fail('UNSAFE_PATH', 'Candidate source cannot contain links');
      if (entry.isDirectory()) await walk(path.join(full, entry.name), relative + '/');
      else if (entry.isFile()) result.push(relative);
      else fail('UNSAFE_PATH', 'Candidate source contains an unsupported entry');
    }
  }
  await walk(path.join(candidate, 'web'), 'web/');
  return result;
}

function changeOrder(change) {
  if (change.path === 'web/app/page.tsx') return 100;
  if (change.oldSHA256 === null) return change.path.endsWith('.css') ? 0 : 1;
  return change.path.endsWith('.css') ? 2 : 3;
}

/** Reads source and candidate files only. The returned digest is the apply CAS token. */
export async function planLiveSource({ target, baseline, candidate, backupRoot, source = 'frontend-live-source' } = {}) {
  target = await directory(absolute(target, 'Target root'));
  candidate = await directory(absolute(candidate, 'Candidate root'));
  baseline = absolute(baseline, 'Baseline manifest');
  backupRoot = absolute(backupRoot, 'Backup root');
  if (!inside(path.join(target, '.local'), backupRoot) || samePath(backupRoot, path.join(target, '.local')) || inside(candidate, backupRoot) || inside(candidate, target)) fail('INVALID_BACKUP_ROOT', 'Backup root must be an explicit private .local child outside the candidate');
  if (typeof source !== 'string' || !/^[A-Za-z0-9][A-Za-z0-9/_.+-]{0,127}$/.test(source)) fail('INVALID_SOURCE', 'Source must be a short non-secret task or revision identifier');
  const snapshot = await baselineInput({ target, baseline });
  await verifyBaseline(target, snapshot.files);
  const oldFiles = new Map(snapshot.files);
  const changes = [];
  for (const [relative, digest] of snapshot.files) {
    const next = await optionalBytes(sourcePath(candidate, relative));
    if (!next) fail('CANDIDATE_MISSING', 'Candidate cannot delete baseline files: ' + relative);
    const nextDigest = sha256(next);
    if (nextDigest !== digest) {
      if (!allowedUI(relative)) fail('UNSUPPORTED_CHANGE', 'Only UI TypeScript/TSX/CSS changes may be applied: ' + relative);
      changes.push({ path: relative, oldSHA256: digest, newSHA256: nextDigest, size: next.length });
    }
  }
  for (const relative of await candidateFiles(candidate)) {
    if (oldFiles.has(relative) || relative === SIDECAR) continue;
    if (!allowedUI(relative)) fail('UNSUPPORTED_CHANGE', 'New source is outside the UI whitelist: ' + relative);
    if (await optionalBytes(sourcePath(target, relative))) fail('UNTRACKED_TARGET_CHANGE', 'A candidate addition already exists outside the baseline: ' + relative);
    const next = await bytes(sourcePath(candidate, relative));
    changes.push({ path: relative, oldSHA256: null, newSHA256: sha256(next), size: next.length });
  }
  if (!changes.length) fail('NO_UI_CHANGES', 'Candidate contains no UI changes');
  changes.sort((a, b) => changeOrder(a) - changeOrder(b) || a.path.localeCompare(b.path, 'en'));
  const sidecar = await optionalBytes(sourcePath(target, SIDECAR));
  const current = await currentState(target);
  const plan = { format: 1, target, candidate, baseline, baselineSHA256: snapshot.digest, sourceCommit: snapshot.value.sourceCommit, baselineFileCount: snapshot.files.length, backupRoot, source, currentDigest: current.digest, changes, sidecar: { path: SIDECAR, oldSHA256: sidecar ? sha256(sidecar) : null } };
  return { planDigest: sha256(encode(plan)), plan };
}

async function lock(target) {
  const root = controlRoot(target);
  await directory(root, true);
  await directory(path.join(root, 'receipts'), true);
  const directoryName = path.join(root, 'apply.lock');
  try { await mkdir(directoryName, { mode: 0o700 }); }
  catch (error) { if (error.code === 'EEXIST') fail('APPLY_LOCKED', 'Another source update holds the shared lock; no automatic takeover is allowed'); throw error; }
  const nonce = randomUUID();
  try { await durable(path.join(directoryName, 'owner.json'), encode({ pid: process.pid, nonce, createdAt: new Date().toISOString() })); }
  catch (error) { await rmdir(directoryName).catch(() => {}); throw error; }
  return async () => {
    const owner = await json(path.join(directoryName, 'owner.json'));
    if (owner.value.nonce !== nonce) fail('LOCK_CHANGED', 'Shared source lock ownership changed');
    await unlink(path.join(directoryName, 'owner.json'));
    await rmdir(directoryName);
  };
}

async function restoreExclusive(from, to) {
  try { await link(from, to); return true; }
  catch (error) { if (error.code === 'EEXIST') return false; throw error; }
}

async function installSource(target, transaction, change, next, records) {
  const destination = sourcePath(target, change.path);
  await directory(path.dirname(destination), true);
  const actual = await optionalBytes(destination);
  if ((actual ? sha256(actual) : null) !== change.oldSHA256) fail('CONCURRENT_CHANGE', 'Source changed immediately before apply: ' + change.path);
  const temporary = path.join(path.dirname(destination), '.orafo-live-new-' + randomUUID());
  const displaced = sourcePath(path.join(transaction, 'displaced'), change.path);
  const record = { ...change, destination, displaced: null, installed: false };
  records.push(record);
  await durable(temporary, next);
  try {
    if (actual) {
      await directory(path.dirname(displaced), true);
      await rename(destination, displaced);
      record.displaced = displaced;
      if (sha256(await bytes(displaced)) !== change.oldSHA256) fail('CONCURRENT_CHANGE', 'Concurrent original bytes were preserved in backup: ' + change.path);
    }
    // Hardlink creation is atomic and exclusive: an external new file is never overwritten.
    await link(temporary, destination);
    record.installed = true;
  } finally { await unlink(temporary).catch(error => { if (error.code !== 'ENOENT') throw error; }); }
}

/** Restores only files whose bytes are still this transaction's new value. */
export async function rollbackLiveSource(records, transaction) {
  const conflicts = [];
  for (const record of [...records].reverse()) {
    try {
      const current = await optionalBytes(record.destination);
      if (record.installed) {
        if (!current || sha256(current) !== record.newSHA256) { conflicts.push({ path: record.path, reason: 'current-bytes-changed', displaced: record.displaced }); continue; }
        const removed = sourcePath(path.join(transaction, 'rollback-new'), record.path);
        await directory(path.dirname(removed), true);
        await rename(record.destination, removed);
        if (sha256(await bytes(removed)) !== record.newSHA256) {
          await restoreExclusive(removed, record.destination);
          conflicts.push({ path: record.path, reason: 'bytes-changed-during-rollback', preserved: removed });
          continue;
        }
        if (record.displaced && !await restoreExclusive(record.displaced, record.destination)) conflicts.push({ path: record.path, reason: 'concurrent-new-file', displaced: record.displaced });
      } else if (record.displaced) {
        if (current) { conflicts.push({ path: record.path, reason: 'concurrent-new-file', displaced: record.displaced }); continue; }
        if (!await restoreExclusive(record.displaced, record.destination)) conflicts.push({ path: record.path, reason: 'concurrent-new-file', displaced: record.displaced });
      }
    } catch (error) { conflicts.push({ path: record.path, reason: error.code ?? 'rollback-failed', displaced: record.displaced }); }
  }
  return conflicts;
}

export async function applyLiveSource({ document, expected } = {}) {
  if (!document?.plan || !HASH.test(expected ?? '') || document.planDigest !== expected || sha256(encode(document.plan)) !== expected) fail('PLAN_CAS_REQUIRED', 'Apply requires the exact reviewed plan digest');
  const original = document.plan;
  const before = await planLiveSource(original);
  if (before.planDigest !== expected) fail('PLAN_CHANGED', 'Plan inputs or shared state changed; review a fresh plan');
  const unlock = await lock(original.target);
  let committed = false;
  let transaction;
  const records = [];
  try {
    const fresh = await planLiveSource(original);
    if (fresh.planDigest !== expected) fail('PLAN_CHANGED', 'Plan changed while acquiring the shared lock');
    const snapshot = await baselineInput(original);
    transaction = path.join(original.backupRoot, 'source-' + expected.slice(0, 12) + '-' + randomUUID());
    await directory(transaction, true);
    const publishedAt = new Date().toISOString();
    const publicMetadata = encode({ format: 1, release: expected, source: original.source, publishedAt });
    const entries = [...original.changes, { path: SIDECAR, oldSHA256: original.sidecar.oldSHA256, newSHA256: sha256(publicMetadata), size: publicMetadata.length }];
    const nextBytes = new Map();
    const backupInventory = [];
    for (const entry of entries) {
      const current = await optionalBytes(sourcePath(original.target, entry.path));
      if ((current ? sha256(current) : null) !== entry.oldSHA256) fail('CONCURRENT_CHANGE', 'Source changed before backup: ' + entry.path);
      if (current) {
        const saved = sourcePath(path.join(transaction, 'originals'), entry.path);
        await directory(path.dirname(saved), true);
        await durable(saved, current);
        backupInventory.push({ path: entry.path, sha256: sha256(current), size: current.length });
      }
      const next = entry.path === SIDECAR ? publicMetadata : await bytes(sourcePath(original.candidate, entry.path));
      if (sha256(next) !== entry.newSHA256) fail('CANDIDATE_CHANGED', 'Candidate changed before apply: ' + entry.path);
      nextBytes.set(entry.path, next);
    }
    await durable(path.join(transaction, 'backup-manifest.json'), encode({ format: 1, planDigest: expected, baselineSHA256: original.baselineSHA256, sourceCommit: original.sourceCommit, plan: original, originals: backupInventory }));
    await verifyBaseline(original.target, snapshot.files);
    if ((await currentState(original.target)).digest !== original.currentDigest) fail('PLAN_CHANGED', 'Shared source state changed before apply');
    for (const entry of entries) await installSource(original.target, transaction, entry, nextBytes.get(entry.path), records);
    const replacements = new Map(original.changes.filter(change => change.oldSHA256 !== null).map(change => [change.path, change.newSHA256]));
    await verifyBaseline(original.target, snapshot.files, replacements);
    for (const entry of entries) if (sha256(await bytes(sourcePath(original.target, entry.path))) !== entry.newSHA256) fail('CONCURRENT_CHANGE', 'Applied source changed before commit: ' + entry.path);
    for (const record of records) if (record.displaced && sha256(await bytes(record.displaced)) !== record.oldSHA256) fail('CONCURRENT_CHANGE', 'An original open file changed in its preserved backup: ' + record.path);
    if ((await currentState(original.target)).digest !== original.currentDigest) fail('PLAN_CHANGED', 'Shared source state changed before commit');
    const pointer = { format: 1, planDigest: expected, source: original.source, publishedAt, sidecarSHA256: sha256(publicMetadata), receipt: expected + '.json', backup: transaction };
    const pointerBytes = encode(pointer);
    const currentDigest = sha256(pointerBytes);
    const receipt = { format: 1, planDigest: expected, source: original.source, sourceCommit: original.sourceCommit, baselineSHA256: original.baselineSHA256, previousCurrentDigest: original.currentDigest, currentDigest, publishedAt, appliedPaths: entries.map(entry => ({ path: entry.path, oldSHA256: entry.oldSHA256, newSHA256: entry.newSHA256 })), backup: transaction, authoritativeWhenCurrentDigestMatches: true };
    await durable(path.join(controlRoot(original.target), 'receipts', expected + '.json'), encode(receipt));
    await atomicMetadata(path.join(controlRoot(original.target), 'current.json'), pointerBytes);
    committed = true;
    return { applied: true, ...receipt };
  } catch (error) {
    const conflicts = transaction ? await rollbackLiveSource(records, transaction) : [];
    const failure = { format: 1, applied: false, planDigest: expected, error: error.code ?? 'APPLY_FAILED', changedPaths: records.filter(record => record.installed).map(record => record.path), rolledBack: conflicts.length === 0, conflicts, backup: transaction ?? null };
    if (transaction) await durable(path.join(transaction, 'failed-apply.json'), encode(failure)).catch(() => {});
    throw new LiveSourceError(conflicts.length ? 'APPLY_NEEDS_REVIEW' : error.code ?? 'APPLY_FAILED', conflicts.length ? 'Concurrent bytes were preserved; inspect the backup and failure receipt before continuing' : 'Source apply failed; owned changes were rolled back and the previous shared state was retained', transaction ? path.join(transaction, 'failed-apply.json') : undefined);
  } finally {
    try { await unlock(); }
    catch (error) {
      if (!committed) throw error;
      process.stderr.write('Source updated; shared lock needs inspection: ' + (error.code ?? 'LOCK_RELEASE_FAILED') + '\n');
    }
  }
}

export async function liveSourceStatus({ target } = {}) {
  target = await directory(absolute(target, 'Target root'));
  const current = await currentState(target);
  const raw = await optionalBytes(sourcePath(target, SIDECAR));
  let metadata = null;
  if (raw) {
    try {
      const value = JSON.parse(raw.toString('utf8'));
      if (value.format === 1 && HASH.test(value.release ?? '') && typeof value.source === 'string' && typeof value.publishedAt === 'string' && Object.keys(value).sort().join(',') === 'format,publishedAt,release,source') metadata = value;
    } catch { /* Report an invalid sidecar without exposing its contents. */ }
  }
  let locked = false;
  try { await ordinary(path.join(controlRoot(target), 'apply.lock'), 'directory'); locked = true; } catch (error) { if (error.code !== 'ENOENT') throw error; }
  return { format: 1, currentDigest: current.digest, planDigest: current.value?.planDigest ?? null, source: current.value?.source ?? null, publishedAt: current.value?.publishedAt ?? null, sidecar: metadata, sidecarMatches: Boolean(raw && current.value && sha256(raw) === current.value.sidecarSHA256 && metadata?.release === current.value.planDigest), locked, backup: current.value?.backup ?? null };
}

function argumentsFor(argv) {
  const [command, ...args] = argv;
  const permitted = { plan: ['target', 'baseline', 'candidate', 'backup-root', 'source'], apply: ['plan-file', 'expected'], status: ['target'] };
  if (!permitted[command]) fail('USAGE', 'Use plan --target ABS --baseline ABS --candidate ABS --backup-root ABS [--source TASK], apply --plan-file ABS --expected SHA256, or status --target ABS');
  const options = {};
  for (let index = 0; index < args.length; index += 2) {
    const flag = args[index]?.slice(2);
    if (!args[index]?.startsWith('--') || !permitted[command].includes(flag) || !args[index + 1] || args[index + 1].startsWith('--') || Object.hasOwn(options, flag)) fail('USAGE', 'Unknown, duplicate or incomplete argument');
    options[flag] = args[index + 1];
  }
  const required = { plan: ['target', 'baseline', 'candidate', 'backup-root'], apply: ['plan-file', 'expected'], status: ['target'] };
  if (required[command].some(flag => !options[flag])) fail('USAGE', 'Missing explicit command arguments');
  options.backupRoot = options['backup-root'];
  delete options['backup-root'];
  return { command, options };
}

export async function main(argv = process.argv.slice(2)) {
  const { command, options } = argumentsFor(argv);
  const result = command === 'plan' ? await planLiveSource(options) : command === 'apply' ? await applyLiveSource({ document: (await json(absolute(options['plan-file'], 'Reviewed plan file'))).value, expected: options.expected }) : await liveSourceStatus(options);
  process.stdout.write(JSON.stringify(result, null, 2) + '\n');
  return result;
}

const invoked = process.argv[1] ? realpathSync(process.argv[1]) : '';
if (invoked && invoked === realpathSync(fileURLToPath(import.meta.url))) {
  main().catch(error => {
    process.stderr.write(JSON.stringify({ ok: false, code: error.code ?? 'LIVE_SOURCE_FAILED', message: error instanceof LiveSourceError ? error.message : 'Live source operation failed; current files and backup must be inspected', ...(error.receipt ? { receipt: error.receipt } : {}) }) + '\n');
    process.exitCode = 1;
  });
}
