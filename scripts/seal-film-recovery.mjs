import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import { pathToFileURL } from 'node:url';

const sha = bytes => crypto.createHash('sha256').update(bytes).digest('hex');
const jsonSHA = value => sha(JSON.stringify(value));
const blockedName = /(?:browser-state|ui-identity|cookie|credential|(?:^|[./_-])(?:auth|config|secrets?|logs?)(?:[./_-]|$)|\.env(?:\.|$)|\.log$)/i;
const secretKey = /^(?:authorization|cookies?|set-cookie|clientToken|editLease|password|api[_-]?key|access[_-]?token|refresh[_-]?token|token|secret|ORAFO_.*(?:API_KEY|SECRET|PASSWORD|TOKEN))$/i;
const hashPattern = /^[a-f0-9]{64}$/;
const fail = message => { throw new Error(message); };
function plain(value) { return value && typeof value === 'object' && !Array.isArray(value); }
function noLinks(absolute) {
  const parsed = path.parse(absolute); let current = parsed.root;
  for (const part of absolute.slice(parsed.root.length).split(path.sep).filter(Boolean)) {
    current = path.join(current, part);
    if (fs.lstatSync(current).isSymbolicLink()) fail('Symbolic links and junctions are forbidden');
  }
}
function relative(value) {
  if (typeof value !== 'string' || !value || value.includes('\\') || value.includes('\0') || path.posix.isAbsolute(value) || path.win32.isAbsolute(value) || value.split('/').some(p => !p || p === '.' || p === '..') || value.includes(':')) fail('Unsafe relative path');
  return value;
}
function rejectSecrets(value) {
  if (!value || typeof value !== 'object') return;
  for (const [key, item] of Object.entries(value)) {
    if (secretKey.test(key) && item != null && item !== '') fail('Credential-bearing JSON is forbidden');
    rejectSecrets(item);
  }
}
function atPointer(value, pointer = '') {
  if (pointer === '') return value;
  if (typeof pointer !== 'string' || !pointer.startsWith('/')) fail('Invalid JSON pointer');
  for (const token of pointer.slice(1).split('/')) {
    const key = token.replaceAll('~1', '/').replaceAll('~0', '~');
    if (!value || typeof value !== 'object' || !Object.hasOwn(value, key)) fail('Missing JSON pointer');
    value = value[key];
  }
  return value;
}
function syncWrite(filename, bytes) {
  fs.mkdirSync(path.dirname(filename), { recursive: true, mode: 0o700 });
  const fd = fs.openSync(filename, 'wx', 0o600);
  try { fs.writeFileSync(fd, bytes); fs.fsyncSync(fd); } finally { fs.closeSync(fd); }
  syncDir(path.dirname(filename));
}
function syncDir(directory) {
  let fd;
  try { fd = fs.openSync(directory, 'r'); fs.fsyncSync(fd); }
  catch (error) { if (!['EPERM', 'EACCES', 'EINVAL', 'EISDIR'].includes(error.code)) throw error; }
  finally { if (fd !== undefined) fs.closeSync(fd); }
}

// This is an offline evidence seal. It has no database, network, import, provider,
// or dispatch operation. A selection explicitly lists every non-media input.
export function sealFilmRecovery({ selection, output }) {
  output = path.resolve(output);
  if (fs.existsSync(output)) fail('Output already exists; refusing overwrite');
  noLinks(path.dirname(output));
  if (!plain(selection) || selection.schemaVersion !== 1 || !plain(selection.roots)) fail('Unsupported selection manifest');
  const roots = {};
  for (const [name, value] of Object.entries(selection.roots)) {
    if (!/^[a-z][a-z0-9-]*$/.test(name) || typeof value !== 'string' || !path.isAbsolute(value)) fail('Roots must be explicitly named absolute directories');
    roots[name] = path.resolve(value); noLinks(roots[name]);
    if (!fs.statSync(roots[name]).isDirectory()) fail('Source root is not a directory');
    if (output === roots[name] || output.startsWith(roots[name] + path.sep)) fail('Output must be outside input roots');
  }
  const files = new Map(), problems = [], runProofs = [], mediaProofs = [], pending = [];
  function read(ref, role, parse = true) {
    if (!plain(ref) || !roots[ref.root]) fail('Unknown input root');
    const rel = relative(ref.path), key = `${ref.root}/${rel}`;
    if (blockedName.test(rel)) fail('Authentication/configuration/log input is forbidden');
    const absolute = path.join(roots[ref.root], ...rel.split('/')); noLinks(absolute);
    const stat = fs.statSync(absolute);
    if (!stat.isFile() || stat.size > (parse ? 64 : 256) * 1024 * 1024) fail('Input is not a bounded regular file');
    const bytes = fs.readFileSync(absolute), digest = sha(bytes);
    let data;
    if (parse) { data = JSON.parse(bytes.toString('utf8')); rejectSecrets(data); }
    if (files.has(key)) {
      if (files.get(key).sha256 !== digest) fail('Input changed during verification');
      files.get(key).roles.add(role);
    } else files.set(key, { path: `files/${key}`, source: ref, bytes, size: bytes.length, sha256: digest, roles: new Set([role]) });
    return data ?? bytes;
  }
  const attempt = (label, action) => { try { return action(); } catch (error) { problems.push({ check: label, message: error.message }); return undefined; } };
  const snapshot = read(selection.snapshot, 'snapshot');
  const checkpoint = read(selection.checkpoint, 'checkpoint');
  const handoff = read(selection.handoff, 'handoff');
  if (!plain(snapshot.project) || !Array.isArray(snapshot.assets) || !Array.isArray(handoff.rows) || !plain(checkpoint.runs)) fail('Required source structures are missing');
  const projectId = handoff.projectId, branchId = handoff.branchId;
  if (!projectId || !branchId || snapshot.project.id !== projectId || snapshot.project.branchId !== branchId || checkpoint.projectId !== projectId || checkpoint.branchId !== branchId) fail('Project/branch scope mismatch');
  const rows = new Map();
  for (const row of handoff.rows) {
    if (!plain(row) || typeof row.id !== 'string' || !/^[a-zA-Z0-9_-]+$/.test(row.id) || rows.has(row.id) || !hashPattern.test(row.responseSHA256)) fail('Duplicate or invalid handoff Run');
    rows.set(row.id, row);
  }
  if (Object.keys(checkpoint.runs).length !== rows.size || Object.keys(checkpoint.runs).some(id => !rows.has(id))) fail('Checkpoint/handoff Run sets differ');
  const counts = {};
  for (const [id, row] of rows) {
    counts[row.state] = (counts[row.state] ?? 0) + 1;
    const entry = checkpoint.runs[id];
    if (entry.id !== id || entry.state !== row.state || entry.projectId !== projectId || entry.branchId !== branchId || entry.body?.runId && entry.body.runId !== id || entry.bodyHash !== jsonSHA(entry.body)) fail('Checkpoint Run identity/state/body digest mismatch');
    if (!['succeeded', 'failed', 'cancelled'].includes(row.state)) pending.push({ runId: id, originalState: row.state, reconciliation: 'pending', dispatchAllowed: false });
  }
  if (JSON.stringify(Object.entries(counts).sort()) !== JSON.stringify(Object.entries(handoff.counts ?? {}).sort())) fail('Handoff state counts mismatch');
  const records = new Map();
  for (const record of selection.runRecords ?? []) {
    if (!plain(record) || !rows.has(record.id) || records.has(record.id)) fail('Duplicate or foreign Run selection');
    records.set(record.id, record);
  }
  for (const [id, row] of rows) attempt(`run:${id}`, () => {
    const record = records.get(id); if (!record) fail('Exact final Run response is missing');
    const run = atPointer(read(record.file, 'run-response'), record.pointer);
    if (!plain(run) || run.id !== id || run.state !== row.state || run.step !== row.step || run.modality !== row.modality || run.scope?.projectId !== projectId || run.scope?.branchId !== branchId || jsonSHA(run) !== row.responseSHA256) fail('Exact final Run response digest/state/scope mismatch');
    runProofs.push({ id, state: run.state, responseSHA256: row.responseSHA256, source: record });
  });
  const assetIds = new Set(), assetHashes = new Set();
  for (const asset of snapshot.assets) {
    if (!asset.id || assetIds.has(asset.id) || !hashPattern.test(asset.sha256) || assetHashes.has(asset.sha256) || !Number.isSafeInteger(asset.size) || asset.size <= 0) fail('Duplicate or invalid asset declaration');
    assetIds.add(asset.id); assetHashes.add(asset.sha256);
    attempt(`asset:${asset.id}`, () => {
      const ref = { root: selection.assetsRoot.root, path: `${relative(selection.assetsRoot.path)}/${asset.sha256.slice(0, 2)}/${asset.sha256}` };
      const bytes = read(ref, 'media-original', false);
      if (bytes.length !== asset.size || sha(bytes) !== asset.sha256) fail('Asset bytes/SHA256 mismatch');
      mediaProofs.push({ assetId: asset.id, sha256: asset.sha256, size: bytes.length });
    });
  }
  const spoolProofs = [];
  for (const [id, row] of rows) {
    if (row.state !== 'succeeded' || row.step < 1) continue;
    attempt(`spool:${id}`, () => {
      const ref = { root: selection.spoolRoot.root, path: `${relative(selection.spoolRoot.path)}/${id}-step-${String(row.step).padStart(4, '0')}.json` };
      const spool = read(ref, 'provider-result-spool');
      if (!plain(spool.result) || !Array.isArray(spool.files)) fail('Invalid provider spool');
      spoolProofs.push({ runId: id, source: ref });
    });
  }
  for (const [kind, entries] of [['receipt', selection.receiptFiles ?? []], ['review-adoption', selection.evidenceFiles ?? []]]) {
    const seen = new Set();
    for (const ref of entries) {
      const key = `${ref.root}/${ref.path}`; if (seen.has(key)) fail('Duplicate explicit input'); seen.add(key);
      attempt(`${kind}:${key}`, () => {
        const data = read(ref, kind);
        if (kind === 'receipt' && (!plain(data.run) || !rows.has(data.run.id) || data.run.scope?.projectId !== projectId || data.run.scope?.branchId !== branchId)) fail('Foreign or invalid historical receipt');
      });
    }
  }
  const complete = problems.length === 0;
  const manifest = { schemaVersion: 1, kind: 'film-offline-recovery-evidence', sealedAt: new Date().toISOString(), complete,
    projectId, branchId, databaseRestored: false, imported: false, dispatchAllowed: false,
    limitations: ['Evidence is not a database backup or a recovered Runtime.', 'A new lineage or project import must not impersonate the original database.', 'Original unresolved outcomes remain pending; this bundle authorizes no resubmission.', 'Saved snapshots describe their capture time; later adoption evidence is retained separately.'],
    expectedRuns: rows.size, verifiedRuns: runProofs.length, expectedAssets: snapshot.assets.length, verifiedAssets: mediaProofs.length, verifiedSpools: spoolProofs.length,
    pendingReconciliation: pending, runs: runProofs, assets: mediaProofs, spools: spoolProofs, problems,
    files: [...files.values()].map(({ bytes, roles, ...entry }) => ({ ...entry, roles: [...roles].sort() })).sort((a, b) => a.path.localeCompare(b.path)) };
  const staging = `${output}.partial-${crypto.randomUUID()}`;
  fs.mkdirSync(staging, { mode: 0o700 });
  for (const file of files.values()) {
    const destination = path.join(staging, ...file.path.split('/')); syncWrite(destination, file.bytes);
    if (sha(fs.readFileSync(destination)) !== file.sha256) fail('Published copy digest mismatch');
  }
  const raw = Buffer.from(JSON.stringify(manifest, null, 2) + '\n');
  syncWrite(path.join(staging, 'manifest.json'), raw);
  syncWrite(path.join(staging, complete ? 'COMPLETE' : 'INCOMPLETE'), Buffer.from(JSON.stringify({ manifestSHA256: sha(raw), complete }) + '\n'));
  syncDir(staging); fs.renameSync(staging, output); syncDir(path.dirname(output));
  return { output, complete, expectedRuns: rows.size, verifiedRuns: runProofs.length, expectedAssets: snapshot.assets.length, verifiedAssets: mediaProofs.length, verifiedSpools: spoolProofs.length, pendingReconciliation: pending.length, problems, manifestSHA256: sha(raw) };
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    const args = process.argv.slice(2);
    if (args.length !== 4 || args[0] !== '--selection' || args[2] !== '--output') fail('Usage: node scripts/seal-film-recovery.mjs --selection explicit-selection.json --output NEW_DIRECTORY');
    const selectionPath = path.resolve(args[1]); noLinks(selectionPath);
    const result = sealFilmRecovery({ selection: JSON.parse(fs.readFileSync(selectionPath, 'utf8')), output: args[3] });
    process.stdout.write(JSON.stringify(result, null, 2) + '\n');
    if (!result.complete) process.exitCode = 2;
  } catch (error) { process.stderr.write(`Offline evidence seal rejected: ${error.message}\n`); process.exitCode = 1; }
}
