import assert from 'node:assert/strict';
import test from 'node:test';
import { mkdtemp, readdir, readFile, writeFile, rm, mkdir, lstat, link, symlink, unlink, chmod, truncate } from 'node:fs/promises';
import { join, resolve, basename, toNamespacedPath } from 'node:path';
import { tmpdir } from 'node:os';
import { spawn, execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { once } from 'node:events';
import { pathToFileURL, fileURLToPath } from 'node:url';
import { setTimeout as delay } from 'node:timers/promises';
import { createClient, CliError } from '../src/client.mjs';
import { createIntentStore, MAX_INTENT_BYTES } from '../src/intent-store.mjs';
import { handleIntentWorkflow } from '../src/intent-workflows.mjs';

const ids = { intent: '10000000-0000-4000-8000-000000000001', run: '10000000-0000-4000-8000-000000000002', project: '10000000-0000-4000-8000-000000000003', branch: '10000000-0000-4000-8000-000000000004', target: '10000000-0000-4000-8000-000000000005', workspace: '10000000-0000-4000-8000-000000000006', user: '10000000-0000-4000-8000-000000000007', other: '20000000-0000-4000-8000-000000000008' };
const secret = 'INTENT_TEST_AUTH_MUST_NEVER_BE_STORED';
const request = { id: ids.run, projectId: ids.project, branchId: ids.branch, targetObjectId: ids.target, goal: '  原文🙂\n第二行  ', modality: 'text', mode: 'delegate', budget: { maxSteps: 1 } };
const run = (body = request, state = 'queued') => ({ id: body.id, goal: body.goal, modality: body.modality, mode: body.mode, state, planRevision: 1, scope: { workspaceId: ids.workspace, projectId: body.projectId, branchId: body.branchId, objectIds: body.targetObjectId ? [body.targetObjectId] : [] } });

async function assertPrivateCreatedFiles(files) {
  if (process.platform !== 'win32') return;
  const executable = join(process.env.SystemRoot || 'C:\\Windows', 'System32', 'WindowsPowerShell', 'v1.0', 'powershell.exe');
  const result = await promisify(execFile)(executable, ['-NoLogo', '-NoProfile', '-NonInteractive', '-WindowStyle', 'Hidden', '-Command', `
$ErrorActionPreference = 'Stop'
$user = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
$allowed = @($user, 'S-1-5-18', 'S-1-5-32-544')
$paths = [Environment]::GetEnvironmentVariable('ORAFO_INTENT_TEST_ACL_PATHS', 'Process').Split([char]10)
foreach ($path in $paths) {
  $acl = [IO.File]::GetAccessControl($path)
  if ($acl.GetOwner([Security.Principal.SecurityIdentifier]).Value -ne $user) { throw 'Created intent file owner must be the current user, including elevated tokens.' }
  if (-not $acl.AreAccessRulesProtected) { throw 'Created intent file must have its own protected ACL before publication.' }
  foreach ($rule in $acl.GetAccessRules($true, $true, [Security.Principal.SecurityIdentifier])) {
    if ($rule.AccessControlType -eq 'Allow' -and $allowed -notcontains $rule.IdentityReference.Value) { throw 'Unexpected intent file grant.' }
  }
}
[Console]::Out.Write('private:' + $paths.Length)
`], { windowsHide: true, timeout: 30000, maxBuffer: 1024, env: { ...process.env, ORAFO_INTENT_TEST_ACL_PATHS: files.join('\n') } });
  assert.equal(result.stdout, `private:${files.length}`);
}

async function fixture(t, overrides = {}) {
  const root = await mkdtemp(join(tmpdir(), 'orafo-intent-'));
  assert.ok(resolve(root).startsWith(resolve(tmpdir()) + '\\') || resolve(root).startsWith(resolve(tmpdir()) + '/'));
  assert.ok(basename(root).startsWith('orafo-intent-'));
  t.after(async () => { await rm(root, { recursive: true, force: true }); });
  const state = { user: ids.user, workspace: ids.workspace, revision: 7, posts: 0, runState: 'queued', ...overrides };
  const calls = [];
  const client = createClient({ baseUrl: 'http://127.0.0.1:8791', token: secret, fetchImpl: async (url, init) => {
    const path = new URL(url).pathname, body = init.body ? JSON.parse(init.body) : undefined;
    calls.push({ path, method: init.method, ...(body ? { body } : {}) });
    if (path === '/api/v1/auth/session') return Response.json({ user: { id: state.user }, workspace: { id: state.workspace }, csrfToken: 'MUST_NOT_STORE_SESSION' });
    if (path === `/api/v1/projects/${ids.project}`) {
      if (state.revoked) return Response.json({ error: { code: 'forbidden', message: 'Revoked.' } }, { status: 403 });
      assert.equal(new URL(url).searchParams.get('branchId'), ids.branch);
      return Response.json({ project: { id: ids.project, workspaceId: ids.workspace, branchId: ids.branch }, entities: [{ id: ids.target, revision: state.revision }] });
    }
    if (path === '/api/v1/runtime/runs' && init.method === 'POST') {
      state.posts++; state.originalRequest = body;
      if (state.networkUnknown) throw new Error('private provider diagnostic MUST_NOT_STORE');
      if (state.refused) return Response.json({ error: { code: 'conflict', message: 'The original is not admitted.' } }, { status: 409 });
      const receipt = state.badReceipt ? { id: ids.other, state: 'succeeded' } : run(body, state.runState);
      if (state.extraTarget) receipt.scope.objectIds = [ids.target];
      return Response.json(receipt);
    }
    if (path === `/api/v1/runtime/runs/${ids.run}` && init.method === 'GET') {
      if (state.notFound) return Response.json({ error: { code: 'not_found', message: 'Not visible yet.' } }, { status: 404 });
      return Response.json(state.badReceipt ? { id: ids.other, state: 'succeeded' } : run(state.originalRequest ?? request, state.runState));
    }
    assert.fail(`Unexpected request ${init.method} ${path}`);
  } });
  const directory = join(root, 'intents'), store = createIntentStore({ client, directory });
  const prepare = () => store.prepare({ intentId: ids.intent, request });
  const accountDirectory = async () => join(directory, (await readdir(directory))[0]);
  const recordFile = async () => join(await accountDirectory(), `${ids.intent}.json`);
  return { root, directory, client, store, state, calls, prepare, accountDirectory, recordFile };
}

test('a real SDK client stores the exact contract-valid request privately and does not persist authentication or approval', async t => {
  const f = await fixture(t), prepared = await f.prepare();
  assert.deepEqual(prepared.record.request, request);
  assert.equal(prepared.record.binding.base, 'http://127.0.0.1:8791/api/v1');
  assert.equal(prepared.record.binding.userId, ids.user); assert.equal(prepared.record.binding.workspaceId, ids.workspace);
  assert.equal(prepared.record.scope.targetRevision, 7); assert.match(prepared.record.requestDigest, /^[a-f0-9]{64}$/);
  assert.equal(prepared.record.localState, 'prepared'); assert.equal(prepared.effects.runCreated, false);
  const bytes = await readFile(await f.recordFile(), 'utf8');
  assert.ok(!bytes.includes(secret)); assert.ok(!bytes.includes('MUST_NOT_STORE_SESSION'));
  assert.ok(!bytes.includes('approved')); assert.ok(!bytes.includes('quoteToken'));
  assert.equal((await lstat(await f.recordFile())).nlink, 1);
  if (process.platform !== 'win32') assert.equal((await lstat(await f.recordFile())).mode & 0o077, 0);
  await assertPrivateCreatedFiles([await f.recordFile(), join(await f.accountDirectory(), `run-${ids.run}.json`)]);
  assert.ok(f.calls.every(call => call.method === 'GET'));
  const repeated = await f.prepare(); assert.equal(repeated.existing, true); assert.equal(repeated.record.requestDigest, prepared.record.requestDigest);
});

test('prepare rejects omitted stable identities, unsafe fields and credential-bearing prose before creating a journal', async t => {
  const f = await fixture(t);
  for (const body of [{ ...request, id: undefined }, { ...request, branchId: undefined }, { ...request, targetObjectId: '' }, { ...request, password: 'not-a-run-field' }, { ...request, goal: `do not persist ${secret}` }]) {
    await assert.rejects(f.store.prepare({ intentId: ids.intent, request: body }));
  }
  await assert.rejects(lstat(f.directory), { code: 'ENOENT' });
  assert.equal(f.state.posts, 0); assert.equal(f.calls.length, 0);
});

test('same intent conflicts never overwrite the original and a Run cannot belong to two local intents', async t => {
  const f = await fixture(t), first = await f.prepare(), bytes = await readFile(await f.recordFile());
  await assert.rejects(f.store.prepare({ intentId: ids.intent, request: { ...request, goal: 'different original' } }), error => error.code === 'intent_conflict');
  await assert.rejects(f.store.prepare({ intentId: ids.other, request }), error => error.code === 'intent_conflict');
  assert.deepEqual(await readFile(await f.recordFile()), bytes);
  assert.equal((await f.store.inspect({ intentId: ids.intent })).record.requestDigest, first.record.requestDigest);
  assert.equal(f.state.posts, 0);
});

test('prepare and submit dry-run create neither local files nor a platform Run', async t => {
  const f = await fixture(t), preview = await f.store.prepare({ intentId: ids.intent, request, dryRun: true });
  assert.equal(preview.dryRun, true); await assert.rejects(lstat(f.directory), { code: 'ENOENT' });
  const first = await f.prepare(), bytes = await readFile(await f.recordFile());
  const dry = await f.store.submit({ intentId: ids.intent, expectedRequestDigest: first.record.requestDigest, dryRun: true });
  assert.equal(dry.dryRun, true); assert.deepEqual(dry.request.body, request);
  assert.deepEqual(await readFile(await f.recordFile()), bytes); assert.equal(f.state.posts, 0);
});

test('explicit submission dispatches once and later recovery reads only the original Run without changing the journal', async t => {
  const f = await fixture(t), first = await f.prepare();
  const accepted = await f.store.submit({ intentId: ids.intent, expectedRequestDigest: first.record.requestDigest });
  assert.equal(accepted.run.id, ids.run); assert.equal(accepted.localState, 'receipt_observed'); assert.equal(f.state.posts, 1);
  const file = await f.recordFile(), bytes = await readFile(file);
  await assert.rejects(f.store.submit({ intentId: ids.intent, expectedRequestDigest: first.record.requestDigest }), error => error.code === 'intent_read_only_recovery');
  f.state.runState = 'succeeded'; const before = f.calls.length;
  const recovered = await f.store.recover({ intentId: ids.intent, wait: true, waitTimeout: 0 });
  assert.equal(recovered.run.state, 'succeeded'); assert.equal(recovered.complete, true); assert.equal(recovered.journalUpdated, false);
  assert.ok(f.calls.slice(before).every(call => call.method === 'GET')); assert.equal(f.state.posts, 1);
  assert.deepEqual(await readFile(file), bytes);
});

test('lost responses and malformed write receipts remain unknown and never automatically repeat', async t => {
  const f = await fixture(t, { networkUnknown: true }), prepared = await f.prepare();
  await assert.rejects(f.store.submit({ intentId: ids.intent, expectedRequestDigest: prepared.record.requestDigest }), error => error.code === 'unknown_outcome' && error.exitCode === 3 && error.details.runId === ids.run);
  assert.equal((await f.store.inspect({ intentId: ids.intent })).record.localState, 'unknown');
  f.state.networkUnknown = false;
  await assert.rejects(f.store.submit({ intentId: ids.intent, expectedRequestDigest: prepared.record.requestDigest }), error => error.code === 'intent_read_only_recovery');
  assert.equal(f.state.posts, 1);
  const stored = await readFile(await f.recordFile(), 'utf8'); assert.ok(!stored.includes('MUST_NOT_STORE'));
});

test('fresh account, workspace, server and revoked project checks cannot expose another binding or dispatch its request', async t => {
  const f = await fixture(t), prepared = await f.prepare(), originalBytes = await readFile(await f.recordFile());
  for (const field of ['user', 'workspace']) {
    const originalValue = f.state[field]; f.state[field] = ids.other;
    await assert.rejects(f.store.inspect({ intentId: ids.intent }), error => error.code === 'intent_not_found');
    assert.deepEqual((await f.store.list()).intents, []);
    f.state[field] = originalValue;
  }
  const otherServer = createIntentStore({ directory: f.directory, client: createClient({ baseUrl: 'http://127.0.0.1:8792', token: secret, fetchImpl: async () => Response.json({ user: { id: ids.user }, workspace: { id: ids.workspace } }) }) });
  await assert.rejects(otherServer.inspect({ intentId: ids.intent }), error => error.code === 'intent_not_found');
  await assert.rejects(f.store.inspect({ intentId: ids.intent, branchId: ids.other }), error => error.code === 'intent_scope_mismatch');
  f.state.revoked = true;
  for (const read of [() => f.store.inspect({ intentId: ids.intent }), () => f.store.recover({ intentId: ids.intent }), () => f.store.submit({ intentId: ids.intent, expectedRequestDigest: prepared.record.requestDigest })]) await assert.rejects(read(), error => error.status === 403);
  assert.deepEqual((await f.store.list()).intents, []); assert.equal(f.state.posts, 0);
  assert.deepEqual(await readFile(await f.recordFile()), originalBytes);
});

test('a changed reviewed digest or source revision rejects submission before any POST', async t => {
  const f = await fixture(t), prepared = await f.prepare();
  await assert.rejects(f.store.submit({ intentId: ids.intent, expectedRequestDigest: 'a'.repeat(64) }), error => error.code === 'intent_digest_conflict');
  f.state.revision = 8;
  await assert.rejects(f.store.submit({ intentId: ids.intent, expectedRequestDigest: prepared.record.requestDigest }), error => error.code === 'intent_source_changed');
  assert.equal(f.state.posts, 0);
  assert.equal((await f.store.inspect({ intentId: ids.intent })).record.localState, 'prepared');
});

test('recovery rejects timer-overflow controls before account or original Run reads', async t => {
  const f = await fixture(t);
  for (const settings of [{ waitTimeout: 2147483648 }, { pollInterval: 2147483648 }, { waitTimeout: Number.MAX_SAFE_INTEGER, pollInterval: Number.MAX_SAFE_INTEGER }]) {
    await assert.rejects(f.store.recover({ intentId: ids.intent, wait: true, ...settings }), error => error.code === 'invalid_argument');
    assert.equal(f.calls.length, 0);
    assert.equal(f.state.posts, 0);
  }
});

test('recovery accepts largest timer-safe controls and only reads its original Run', async t => {
  const f = await fixture(t, { runState: 'succeeded' });
  await f.prepare();
  const bytes = await readFile(await f.recordFile());
  f.calls.length = 0;
  const out = await f.store.recover({ intentId: ids.intent, wait: true, waitTimeout: 2147483647, pollInterval: 2147483647 });
  assert.equal(out.runId, ids.run);
  assert.equal(out.complete, true);
  assert.equal(out.journalUpdated, false);
  assert.ok(f.calls.every(call => call.method === 'GET'));
  assert.equal(f.calls.filter(call => call.path === `/api/v1/runtime/runs/${ids.run}`).length, 1);
  assert.equal(f.state.posts, 0);
  assert.deepEqual(await readFile(await f.recordFile()), bytes);
});

test('a bad successful receipt and a known refusal are never treated as successful generation or replayable preparation', async t => {
  for (const mode of ['badReceipt', 'refused']) {
    const f = await fixture(t, { [mode]: true }), prepared = await f.prepare();
    await assert.rejects(f.store.submit({ intentId: ids.intent, expectedRequestDigest: prepared.record.requestDigest }), error => error.code === (mode === 'refused' ? 'intent_submission_refused' : 'unknown_outcome'));
    assert.equal((await f.store.inspect({ intentId: ids.intent })).record.localState, mode === 'refused' ? 'submission_refused' : 'unknown');
    await assert.rejects(f.store.submit({ intentId: ids.intent, expectedRequestDigest: prepared.record.requestDigest }), error => error.code === 'intent_read_only_recovery');
    assert.equal(f.state.posts, 1);
  }
});

test('an untargeted original requires an empty target scope and never accepts an extra target in the acknowledgement', async t => {
  const { targetObjectId, ...untargeted } = request;
  for (const extraTarget of [false, true]) {
    const f = await fixture(t, { extraTarget });
    const prepared = await f.store.prepare({ intentId: ids.intent, request: untargeted });
    const submitting = f.store.submit({ intentId: ids.intent, expectedRequestDigest: prepared.record.requestDigest });
    if (extraTarget) {
      await assert.rejects(submitting, error => error.code === 'unknown_outcome' && error.details.runId === ids.run);
      await assert.rejects(f.store.submit({ intentId: ids.intent, expectedRequestDigest: prepared.record.requestDigest }), error => error.code === 'intent_read_only_recovery');
    } else {
      assert.deepEqual((await submitting).run.scope.objectIds, []);
      assert.deepEqual((await f.store.recover({ intentId: ids.intent })).run.scope.objectIds, []);
    }
    assert.equal(f.state.posts, 1);
  }
});

test('a single original 404 keeps uncertainty and cannot reset the journal to resend', async t => {
  const f = await fixture(t, { networkUnknown: true }), prepared = await f.prepare();
  await assert.rejects(f.store.submit({ intentId: ids.intent, expectedRequestDigest: prepared.record.requestDigest }), error => error.code === 'unknown_outcome');
  f.state.notFound = true;
  await assert.rejects(f.store.recover({ intentId: ids.intent }), error => error.status === 404);
  const repeated = await f.prepare(); assert.equal(repeated.record.localState, 'unknown');
  await assert.rejects(f.store.submit({ intentId: ids.intent, expectedRequestDigest: prepared.record.requestDigest }), error => error.code === 'intent_read_only_recovery');
  assert.equal(f.state.posts, 1);
});

test('corrupt UTF-8, changed request hashes, unknown approval fields and oversized records fail closed without overwriting', async t => {
  const f = await fixture(t); await f.prepare(); const file = await f.recordFile(), valid = await readFile(file), parsed = JSON.parse(valid);
  for (const bytes of [Buffer.from([255]), Buffer.from('null'), Buffer.from(JSON.stringify({ ...parsed, request: { ...request, goal: 'tampered' } })), Buffer.from(JSON.stringify({ ...parsed, approved: true }))]) {
    await writeFile(file, bytes);
    await assert.rejects(f.store.inspect({ intentId: ids.intent }), error => ['intent_corrupt', 'intent_invalid'].includes(error.code));
    await assert.rejects(f.prepare(), error => ['intent_corrupt', 'intent_invalid'].includes(error.code));
    assert.deepEqual(await readFile(file), bytes, 'A corrupt prior record must never be treated as absent');
    await writeFile(file, valid);
  }
  await truncate(file, MAX_INTENT_BYTES + 1);
  await assert.rejects(f.store.inspect({ intentId: ids.intent }), error => error.code === 'intent_file_unsafe');
  assert.equal(f.state.posts, 0);
});

test('missing durable Run indexes cannot reset or overwrite a previously submitted intent', async t => {
  const f = await fixture(t), prepared = await f.prepare();
  await f.store.submit({ intentId: ids.intent, expectedRequestDigest: prepared.record.requestDigest });
  const file = await f.recordFile(), bytes = await readFile(file);
  await unlink(join(await f.accountDirectory(), `run-${ids.run}.json`));
  await assert.rejects(f.prepare(), error => error.code === 'intent_corrupt');
  await assert.rejects(f.store.inspect({ intentId: ids.intent }), error => error.code === 'intent_corrupt');
  assert.deepEqual(await readFile(file), bytes); assert.equal(f.state.posts, 1);
});

test('directory junctions or symlinks and hard-linked records cannot redirect local intent operations', async t => {
  const f = await fixture(t), outside = join(f.root, 'outside'); await mkdir(outside);
  const linkedDirectory = join(f.root, 'redirected'); await symlink(outside, linkedDirectory, process.platform === 'win32' ? 'junction' : 'dir');
  const redirected = createIntentStore({ client: f.client, directory: linkedDirectory });
  await assert.rejects(redirected.prepare({ intentId: ids.intent, request }), error => error.code === 'intent_path_unsafe');
  assert.deepEqual(await readdir(outside), []); await unlink(linkedDirectory);
  await f.prepare(); const file = await f.recordFile(), originalBytes = await readFile(file), mirrored = join(outside, 'mirror.json');
  await link(file, mirrored);
  await assert.rejects(f.store.inspect({ intentId: ids.intent }), error => error.code === 'intent_file_unsafe');
  assert.deepEqual(await readFile(mirrored), originalBytes); await unlink(mirrored); assert.equal(f.state.posts, 0);
});

test('real filesystem permissions reject publicly readable record ACLs or modes', async t => {
  const f = await fixture(t); await f.prepare(); const file = await f.recordFile();
  if (process.platform === 'win32') {
    const execute = promisify(execFile);
    await execute('icacls.exe', [file, '/grant', '*S-1-1-0:(R)'], { windowsHide: true });
    try { await assert.rejects(f.store.inspect({ intentId: ids.intent }), error => error.code === 'intent_permissions'); }
    finally { await execute('icacls.exe', [file, '/remove:g', '*S-1-1-0'], { windowsHide: true }); }
  } else {
    await chmod(file, 0o644);
    try { await assert.rejects(f.store.inspect({ intentId: ids.intent }), error => error.code === 'intent_permissions'); }
    finally { await chmod(file, 0o600); }
  }
});

function longPrivateDirectory(root) {
  assert.ok(root.length < 290);
  let directory = root;
  while (directory.length + 65 < 292) directory = join(directory, 'p'.repeat(63));
  const rest = 292 - directory.length - 1;
  directory = rest ? join(directory, 'p'.repeat(rest)) : directory + 'p';
  assert.equal(directory.length, 292);
  assert.ok(directory.startsWith(root + '\\'));
  return directory;
}
test('Windows 292-character private directory preserves the original durable request and one explicit dispatch', { skip: process.platform !== 'win32' }, async t => {
  const f = await fixture(t), directory = longPrivateDirectory(f.root), store = createIntentStore({ client: f.client, directory });
  const prepared = await store.prepare({ intentId: ids.intent, request });
  assert.equal(prepared.record.intentId, ids.intent); assert.deepEqual(prepared.record.request, request);
  const first = await store.submit({ intentId: ids.intent, expectedRequestDigest: prepared.record.requestDigest });
  assert.equal(first.run.id, ids.run); assert.equal(f.state.posts, 1);
  await store.inspect({ intentId: ids.intent });
  await assert.rejects(store.submit({ intentId: ids.intent, expectedRequestDigest: prepared.record.requestDigest }), error => error.code === 'intent_read_only_recovery');
  assert.equal(f.state.posts, 1);
});
test('Windows 292-character private directory still rejects a real public record ACL without repair or dispatch', { skip: process.platform !== 'win32' }, async t => {
  const f = await fixture(t), directory = longPrivateDirectory(f.root), store = createIntentStore({ client: f.client, directory });
  await store.prepare({ intentId: ids.intent, request });
  const file = join(directory, (await readdir(directory))[0], `${ids.intent}.json`), original = await readFile(file);
  const executable = join(process.env.SystemRoot || 'C:\\Windows', 'System32', 'WindowsPowerShell', 'v1.0', 'powershell.exe');
  const execute = promisify(execFile), native = toNamespacedPath(file);
  const change = `$ErrorActionPreference='Stop';$p=$env:ORAFO_TEST_LONG_RECORD;$a=[IO.File]::GetAccessControl($p);$s=[Security.Principal.SecurityIdentifier]::new('S-1-1-0');$r=[Security.AccessControl.FileSystemAccessRule]::new($s,'Read','Allow');$a.AddAccessRule($r);[IO.File]::SetAccessControl($p,$a);[Console]::Out.Write('public-added');`;
  const options = { windowsHide: true, env: { ...process.env, ORAFO_TEST_LONG_RECORD: native } };
  assert.equal((await execute(executable, ['-NoLogo', '-NoProfile', '-NonInteractive', '-Command', change], options)).stdout, 'public-added');
  await assert.rejects(store.inspect({ intentId: ids.intent }), error => error.code === 'intent_permissions');
  const observe = `$ErrorActionPreference='Stop';$a=[IO.File]::GetAccessControl($env:ORAFO_TEST_LONG_RECORD);if(-not @($a.GetAccessRules($true,$true,[Security.Principal.SecurityIdentifier])|Where-Object{$_.AccessControlType -eq 'Allow' -and $_.IdentityReference.Value -eq 'S-1-1-0'}).Count){throw 'public rule was repaired'};[Console]::Out.Write('public-present');`;
  assert.equal((await execute(executable, ['-NoLogo', '-NoProfile', '-NonInteractive', '-Command', observe], options)).stdout, 'public-present');
  assert.deepEqual(await readFile(file), original); assert.equal(f.state.posts, 0);
});

test('bounded local listing pages remain account-bound and never mutate or restore approval', async t => {
  const f = await fixture(t); await f.prepare();
  await f.store.prepare({ intentId: ids.other, request: { ...request, id: ids.other } });
  const before = await Promise.all((await readdir(await f.accountDirectory())).sort().map(async name => [name, (await readFile(join(await f.accountDirectory(), name))).toString('utf8')]));
  const first = await f.store.list({ limit: 1 }); assert.equal(first.intents.length, 1); assert.ok(first.nextCursor);
  const second = await f.store.list({ limit: 1, cursor: first.nextCursor }); assert.equal(second.intents.length, 1); assert.equal(second.nextCursor, null);
  assert.notEqual(first.intents[0].intentId, second.intents[0].intentId);
  f.state.user = ids.other;
  await assert.rejects(f.store.list({ cursor: first.nextCursor }), error => error.code === 'invalid_argument');
  f.state.user = ids.user;
  const after = await Promise.all((await readdir(await f.accountDirectory())).sort().map(async name => [name, (await readFile(join(await f.accountDirectory(), name))).toString('utf8')]));
  assert.deepEqual(after, before); assert.equal(f.state.posts, 0);
});

test('the local workflow entry uses only the process-configured directory and explicit original digest', async t => {
  const f = await fixture(t), context = { client: f.client, intentDirectory: f.directory, options: { 'intent-id': ids.intent, data: request }, readJSON: async value => value };
  const prepared = await handleIntentWorkflow(['tasks', 'prepare'], context);
  assert.equal(prepared.handled, true); assert.equal(prepared.data.record.request.id, ids.run);
  const inspected = await handleIntentWorkflow(['tasks', 'inspect', ids.intent], { ...context, options: {} });
  assert.equal(inspected.data.approvalRestored, false);
  await assert.rejects(handleIntentWorkflow(['tasks', 'submit', ids.intent], { ...context, options: {} }), error => error.code === 'invalid_argument');
  assert.equal(f.state.posts, 0);
});

const childModule = pathToFileURL(fileURLToPath(new URL('../src/intent-store.mjs', import.meta.url))).href;
const clientModule = pathToFileURL(fileURLToPath(new URL('../src/client.mjs', import.meta.url))).href;
const delayedNativeLockFixture = new URL('./fixtures/intent-delayed-native-lock-check.mjs', import.meta.url).href;
const WINDOWS_OWNED_LOCK_FIXTURE = `
$ErrorActionPreference = 'Stop'
$source = [Environment]::GetEnvironmentVariable('ORAFO_INTENT_LOCK_SOURCE', 'Process')
$target = [Environment]::GetEnvironmentVariable('ORAFO_INTENT_LOCK_TARGET', 'Process')
$user = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
$sourceAcl = [IO.File]::GetAccessControl($source)
if ($sourceAcl.GetOwner([Security.Principal.SecurityIdentifier]).Value -ne $user -or -not $sourceAcl.AreAccessRulesProtected) { throw 'Owned lock fixture source must already be private.' }
# A descriptor read from disk has no modified sections. Import explicit sections
# into a fresh descriptor so SetAccessControl actually persists owner and DACL.
$sections = [Security.AccessControl.AccessControlSections]::Access -bor [Security.AccessControl.AccessControlSections]::Owner
$acl = [Security.AccessControl.FileSecurity]::new()
$acl.SetSecurityDescriptorBinaryForm($sourceAcl.GetSecurityDescriptorBinaryForm(), $sections)
[IO.File]::SetAccessControl($target, $acl)
# Read the target from the OS again before any lock payload or READY signal.
$actual = [IO.File]::GetAccessControl($target)
if ($actual.GetOwner([Security.Principal.SecurityIdentifier]).Value -ne $user -or -not $actual.AreAccessRulesProtected) { throw 'Owned lock fixture native owner or protected DACL was not applied.' }
$descriptor = [Security.AccessControl.RawSecurityDescriptor]::new($actual.GetSecurityDescriptorBinaryForm(), 0)
if ($null -eq $descriptor.DiscretionaryAcl) { throw 'Owned lock fixture has an unrestricted DACL.' }
$allowed = @($user, 'S-1-5-18', 'S-1-5-32-544')
foreach ($rule in $actual.GetAccessRules($true, $true, [Security.Principal.SecurityIdentifier])) {
  if ($rule.AccessControlType -eq 'Allow' -and $allowed -notcontains $rule.IdentityReference.Value) { throw 'Owned lock fixture contains an unexpected grant.' }
}
`;
const childSource = `
import fs from 'node:fs/promises';
import { createClient } from ${JSON.stringify(clientModule)};
const c=JSON.parse(process.env.ORAFO_INTENT_CHILD_CONFIG);
if(c.phase==='acl-delay'||c.phase==='acl-delay-after') (await import(${JSON.stringify(delayedNativeLockFixture)})).delayNextNativeLockCheck({afterCheck:c.phase==='acl-delay-after'});
const {createIntentStore}=await import(${JSON.stringify(childModule)});
const hold=()=>new Promise(()=>{setInterval(()=>{},1000)});
if(c.phase==='lock'||c.phase==='lock-release') {
  const f=await fs.open(c.lock,'wx',0o600);
  if(process.platform==='win32') {
    // This is an intentionally valid owned-lock fixture. Copy the already
    // verified record's native owner/ACL before writing; an elevated token's
    // default group-owned file must not weaken the runtime owner check.
    const {execFile}=await import('node:child_process'); const {promisify}=await import('node:util');
    const {join}=await import('node:path');
    await promisify(execFile)(join(process.env.SystemRoot||'C:\\\\Windows','System32','WindowsPowerShell','v1.0','powershell.exe'),['-NoLogo','-NoProfile','-NonInteractive','-WindowStyle','Hidden','-Command',${JSON.stringify(WINDOWS_OWNED_LOCK_FIXTURE)}],{windowsHide:true,timeout:30000,env:{...process.env,ORAFO_INTENT_LOCK_SOURCE:c.lock.slice(0,-5),ORAFO_INTENT_LOCK_TARGET:c.lock}});
  }
  await f.writeFile(JSON.stringify({version:1,pid:process.pid,token:'owned-test-lock'})); await f.sync();
  if(c.phase==='lock-release') {const released=new Promise(resolve=>process.stdin.once('data',resolve));console.log('READY');await released;await f.close();await fs.unlink(c.lock);}
  else {console.log('READY');await hold();}
} else {
  const client=createClient({baseUrl:'http://127.0.0.1:8791',token:'CHILD_FIXTURE_NOT_A_REAL_KEY',fetchImpl:async(url,init)=>{
    const path=new URL(url).pathname;
    if(path==='/api/v1/auth/session')return Response.json({user:{id:c.ids.user},workspace:{id:c.ids.workspace}});
    if(path==='/api/v1/projects/'+c.ids.project){
      if(c.phase==='before'){console.log('READY');await hold();}
      if(c.phase==='concurrent'){console.log('READY');await new Promise(resolve=>process.stdin.once('data',resolve));}
      return Response.json({project:{id:c.ids.project,branchId:c.ids.branch,workspaceId:c.ids.workspace},entities:[{id:c.ids.target,revision:7}]});
    }
    if(path==='/api/v1/runtime/runs'&&init.method==='POST'){
      await fs.appendFile(c.trace,'POST '+process.pid+'\\n');
      if(c.phase==='after'){console.log('READY');await hold();}
      return Response.json({id:c.request.id,goal:c.request.goal,modality:c.request.modality,mode:c.request.mode,state:'queued',planRevision:1,scope:{workspaceId:c.ids.workspace,projectId:c.ids.project,branchId:c.ids.branch,objectIds:[c.ids.target]}});
    }
    throw new Error('unexpected fixture request');
  }});
  try {const result=await createIntentStore({client,directory:c.directory}).submit({intentId:c.ids.intent,expectedRequestDigest:c.digest}); console.log(JSON.stringify({ok:true,runId:result.runId}));}
  catch(error){
    const messages=['The intent must be one bounded regular private file without links.','The local intent file changed while being checked.','The local intent file exceeds the byte limit.'];
    const frames=String(error.stack??'').split('\\n').slice(1,7).map(line=>line.match(/at (?:async )?([A-Za-z0-9_.<>]+) /)?.[1]?.slice(0,64)).filter(Boolean);
    console.log(JSON.stringify({ok:false,code:error.code,details:error.details,diagnostic:{frames,...(messages.includes(error.message)?{message:error.message}:{})}}));
  }
}
`;

function child(t, config) {
  const env = Object.fromEntries(Object.entries(process.env).filter(([key]) => !key.startsWith('ORAFO_')));
  const processChild = spawn(process.execPath, ['--input-type=module', '-e', childSource], { windowsHide: true, stdio: ['pipe', 'pipe', 'pipe'], env: { ...env, ORAFO_INTENT_CHILD_CONFIG: JSON.stringify({ ...config, ids, request }) } });
  let output = '', errorOutput = '';
  let readyResolve, readyReject;
  const ready = new Promise((resolve, reject) => { readyResolve = resolve; readyReject = reject; });
  const timer = setTimeout(() => readyReject(new Error('Owned journal child did not become ready.')), 45000);
  processChild.stdout.on('data', bytes => { output += bytes; if (output.includes('READY\n') || output.includes('READY\r\n')) { clearTimeout(timer); readyResolve(); } });
  processChild.stderr.on('data', bytes => { errorOutput += bytes; });
  const closed = once(processChild, 'exit').then(result => { clearTimeout(timer); if (!output.includes('READY')) readyResolve(); return result; });
  t.after(() => { clearTimeout(timer); if (processChild.exitCode === null && processChild.signalCode === null) processChild.kill('SIGKILL'); });
  return { process: processChild, ready, closed, output: () => output, error: () => errorOutput };
}
async function killed(item) {
  assert.ok(item.process.pid > 0); assert.equal(item.process.kill('SIGKILL'), true);
  const [code, signal] = await item.closed;
  assert.ok(signal === 'SIGKILL' || process.platform === 'win32' && Number.isInteger(code) && code !== 0, 'Wait must prove the owned child was forcibly terminated');
}

test('two real Node processes with the same original preparation dispatch exactly one Run POST', { timeout: 60000 }, async t => {
  const f = await fixture(t), prepared = await f.prepare(), trace = join(f.root, 'posts.txt');
  const config = { directory: f.directory, digest: prepared.record.requestDigest, phase: 'concurrent', trace };
  const first = child(t, config), second = child(t, config);
  await Promise.all([first.ready, second.ready]);
  first.process.stdin.end('go\n'); second.process.stdin.end('go\n');
  const exits = await Promise.all([first.closed, second.closed]); assert.ok(exits.every(([code]) => code === 0), `${first.error()} ${second.error()}`);
  const results = [first, second].map(item => JSON.parse(item.output().split(/\r?\n/).filter(line => line.startsWith('{')).at(-1)));
  assert.equal(results.filter(result => result.ok).length, 1, JSON.stringify(results)); assert.equal(results.find(result => !result.ok).code, 'intent_read_only_recovery', JSON.stringify(results));
  assert.equal((await readFile(trace, 'utf8')).trim().split(/\r?\n/).length, 1);
});

test('Windows lock release during a real native ACL check retries the stale lock without weakening permissions', { skip: process.platform !== 'win32', timeout: 60000 }, async t => {
  const f = await fixture(t), prepared = await f.prepare(), file = await f.recordFile(), lock = `${file}.lock`, trace = join(f.root, 'posts.txt');
  const holder = child(t, { directory: f.directory, digest: prepared.record.requestDigest, phase: 'lock-release', lock });
  await holder.ready; assert.ok(holder.output().includes('READY'), holder.error());
  const contender = child(t, { directory: f.directory, digest: prepared.record.requestDigest, phase: 'acl-delay', trace });
  await contender.ready; assert.ok(contender.output().includes('NATIVE_LOCK_CHECK_PAUSED'), contender.error());
  const bytes = await readFile(file);
  // Exceed the old three-second partial-lock grace, then let only the actual
  // owner release its valid lock while the native pathname inspection pauses.
  await delay(3100); holder.process.stdin.end('release\n');
  assert.equal((await holder.closed)[0], 0, holder.error()); await assert.rejects(lstat(lock), { code: 'ENOENT' });
  assert.deepEqual(await readFile(file), bytes);
  contender.process.stdin.end('continue\n'); assert.equal((await contender.closed)[0], 0, contender.error());
  const result = JSON.parse(contender.output().split(/\r?\n/).filter(line => line.startsWith('{')).at(-1));
  assert.equal(result.ok, true, JSON.stringify(result)); assert.equal(result.runId, ids.run);
  assert.equal((await readFile(trace, 'utf8')).trim().split(/\r?\n/).length, 1);
  const observed = (await f.store.inspect({ intentId: ids.intent })).record;
  assert.equal(observed.localState, 'receipt_observed'); await assertPrivateCreatedFiles([file]);
});

test('Windows lock replacement after a successful native ACL check revalidates the new inode before its one dispatch', { skip: process.platform !== 'win32', timeout: 60000 }, async t => {
  const f = await fixture(t), prepared = await f.prepare(), file = await f.recordFile(), lock = `${file}.lock`, trace = join(f.root, 'posts.txt');
  const original = child(t, { directory: f.directory, digest: prepared.record.requestDigest, phase: 'lock-release', lock });
  await original.ready; assert.ok(original.output().includes('READY'), original.error());
  const first = await lstat(lock), bytes = await readFile(file);
  const contender = child(t, { directory: f.directory, digest: prepared.record.requestDigest, phase: 'acl-delay-after', trace });
  await contender.ready; assert.ok(contender.output().includes('NATIVE_LOCK_CHECK_PASSED_AND_PAUSED'), contender.error());
  // The real owner/DACL check has succeeded for the old inode. Replace only
  // after that checkpoint and beyond the old partial-lock grace period.
  await delay(3100); original.process.stdin.end('release\n');
  assert.equal((await original.closed)[0], 0, original.error());
  const replacement = child(t, { directory: f.directory, digest: prepared.record.requestDigest, phase: 'lock', lock });
  await replacement.ready; assert.ok(replacement.output().includes('READY'), replacement.error());
  const second = await lstat(lock);
  assert.ok(first.dev !== second.dev || first.ino !== second.ino, 'fixture must replace the exact original lock inode');
  await killed(replacement); // Leaves a valid private dead-owner lock for normal recovery.
  assert.deepEqual(await readFile(file), bytes);
  contender.process.stdin.end('continue\n'); assert.equal((await contender.closed)[0], 0, contender.error());
  const result = JSON.parse(contender.output().split(/\r?\n/).filter(line => line.startsWith('{')).at(-1));
  assert.equal(result.ok, true, JSON.stringify(result)); assert.equal(result.runId, ids.run);
  assert.equal((await readFile(trace, 'utf8')).trim().split(/\r?\n/).length, 1);
  const observed = (await f.store.inspect({ intentId: ids.intent })).record;
  assert.equal(observed.localState, 'receipt_observed'); await assertPrivateCreatedFiles([file]);
});

test('an unchanged live lock with public grants remains a permission failure and is never repaired or dispatched', { timeout: 60000 }, async t => {
  const f = await fixture(t), prepared = await f.prepare(), file = await f.recordFile(), lock = `${file}.lock`;
  const holder = child(t, { directory: f.directory, digest: prepared.record.requestDigest, phase: 'lock-release', lock });
  await holder.ready; assert.ok(holder.output().includes('READY'), holder.error());
  const before = await lstat(lock), recordBytes = await readFile(file), lockBytes = await readFile(lock);
  const execute = promisify(execFile);
  if (process.platform === 'win32') await execute('icacls.exe', [lock, '/grant', '*S-1-1-0:(R)'], { windowsHide: true });
  else await chmod(lock, 0o644);
  try {
    await assert.rejects(f.store.submit({ intentId: ids.intent, expectedRequestDigest: prepared.record.requestDigest }), error => error.code === 'intent_permissions');
    const after = await lstat(lock); assert.equal(after.dev, before.dev); assert.equal(after.ino, before.ino);
    assert.deepEqual(await readFile(lock), lockBytes); assert.deepEqual(await readFile(file), recordBytes); assert.equal(f.state.posts, 0);
  } finally {
    if (process.platform === 'win32') await execute('icacls.exe', [lock, '/remove:g', '*S-1-1-0'], { windowsHide: true });
    else await chmod(lock, 0o600);
    holder.process.stdin.end('release\n'); assert.equal((await holder.closed)[0], 0, holder.error());
  }
});

test('an unchanged hard-linked live lock remains unsafe and never repairs or dispatches its original intent', { timeout: 60000 }, async t => {
  const f = await fixture(t), prepared = await f.prepare(), file = await f.recordFile(), lock = `${file}.lock`, alias = `${file}.hardlink`;
  const holder = child(t, { directory: f.directory, digest: prepared.record.requestDigest, phase: 'lock-release', lock });
  await holder.ready; assert.ok(holder.output().includes('READY'), holder.error());
  await link(lock, alias);
  const before = await lstat(lock), recordBytes = await readFile(file), lockBytes = await readFile(lock);
  assert.equal(before.nlink, 2);
  try {
    await assert.rejects(f.store.submit({ intentId: ids.intent, expectedRequestDigest: prepared.record.requestDigest }), error => error.code === 'intent_file_unsafe');
    const after = await lstat(lock);
    assert.equal(after.dev, before.dev); assert.equal(after.ino, before.ino); assert.equal(after.nlink, 2);
    assert.deepEqual(await readFile(lock), lockBytes); assert.deepEqual(await readFile(file), recordBytes); assert.equal(f.state.posts, 0);
  } finally {
    await unlink(alias);
    holder.process.stdin.end('release\n'); assert.equal((await holder.closed)[0], 0, holder.error());
  }
});

test('real process death before the durable dispatch marker leaves preparation intact and allows its one explicit submission', { timeout: 60000 }, async t => {
  const f = await fixture(t), prepared = await f.prepare(), bytes = await readFile(await f.recordFile()), trace = join(f.root, 'posts.txt');
  const item = child(t, { directory: f.directory, digest: prepared.record.requestDigest, phase: 'before', trace });
  await item.ready; await killed(item);
  await assert.rejects(lstat(trace), { code: 'ENOENT' }); assert.deepEqual(await readFile(await f.recordFile()), bytes);
  await f.store.submit({ intentId: ids.intent, expectedRequestDigest: prepared.record.requestDigest }); assert.equal(f.state.posts, 1);
});

test('real process death after durable dispatch cannot resend; recovery remains GET-only and preserves the original marker', { timeout: 60000 }, async t => {
  const f = await fixture(t), prepared = await f.prepare(), trace = join(f.root, 'posts.txt');
  const item = child(t, { directory: f.directory, digest: prepared.record.requestDigest, phase: 'after', trace });
  await item.ready; await killed(item);
  const record = (await f.store.inspect({ intentId: ids.intent })).record; assert.equal(record.localState, 'dispatch_claimed');
  const bytes = await readFile(await f.recordFile());
  await assert.rejects(f.store.submit({ intentId: ids.intent, expectedRequestDigest: prepared.record.requestDigest }), error => error.code === 'intent_read_only_recovery');
  await f.store.recover({ intentId: ids.intent }); assert.deepEqual(await readFile(await f.recordFile()), bytes);
  assert.equal((await readFile(trace, 'utf8')).trim().split(/\r?\n/).length, 1); assert.equal(f.state.posts, 0);
});

test('a lock left by a genuinely dead owned process is reaped without skipping identity checks or duplicating submission', { timeout: 60000 }, async t => {
  const f = await fixture(t), prepared = await f.prepare(), lock = `${await f.recordFile()}.lock`;
  const item = child(t, { directory: f.directory, digest: prepared.record.requestDigest, phase: 'lock', lock });
  await item.ready; await killed(item);
  await f.store.submit({ intentId: ids.intent, expectedRequestDigest: prepared.record.requestDigest });
  assert.equal(f.state.posts, 1); await assert.rejects(lstat(lock), { code: 'ENOENT' });
});

test('a competing recovery claim fails within a bounded time without deleting another process claim or dispatching', { timeout: 60000 }, async t => {
  const f = await fixture(t), prepared = await f.prepare(), file = await f.recordFile(), lock = `${file}.lock`;
  const item = child(t, { directory: f.directory, digest: prepared.record.requestDigest, phase: 'lock', lock });
  await item.ready; await killed(item);
  const claim = `${lock}.reap`, claimBytes = JSON.stringify({ version: 1, pid: process.pid, token: 'competing-recovery-claim', staleOwner: 'owned-test-lock' });
  await writeFile(claim, claimBytes, { flag: 'wx', mode: 0o600 });
  const bytes = await readFile(file), lockBytes = await readFile(lock), started = Date.now();
  await assert.rejects(f.store.submit({ intentId: ids.intent, expectedRequestDigest: prepared.record.requestDigest }), error => error.code === 'intent_busy');
  assert.ok(Date.now() - started < 30000, 'A stuck recovery claim must not create an unbounded lock loop');
  assert.deepEqual(await readFile(file), bytes); assert.deepEqual(await readFile(lock), lockBytes);
  assert.equal(await readFile(claim, 'utf8'), claimBytes); assert.equal(f.state.posts, 0);
});
