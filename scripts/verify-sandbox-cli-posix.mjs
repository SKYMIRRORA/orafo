import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash, randomUUID } from 'node:crypto';
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const container = 'orafo-renderer-tests-runner-20261018092755-af699c55';
const owner = 'orafo-cli-mcp-canvas-tests-20261018', id = '20261018092755-af699c55';
const taskId = randomUUID();
const evidence = path.join(root, 'evidence/sandbox-cli-posix-20261018', new Date().toISOString().replaceAll(':', '-'));
mkdirSync(evidence, { recursive: true });
const pattern = '^(a dangling output symlink is refused before a write is sent|session files with public permissions or symbolic links are refused)$';
const commands = [], checks = [];
const summary = { startedAt: new Date().toISOString(), container, expectedOwner: owner, expectedId: id, taskId, pattern, commands, checks, status: 'running', modifiedSharedSnapshot: false, modifiedEnvironmentFiles: false, databaseOperations: 0, dependencyInstalls: 0 };
const sha = bytes => createHash('sha256').update(bytes).digest('hex');
summary.verifierSHA256 = sha(readFileSync(new URL(import.meta.url)));
let temporary;

function docker(args, { timeout = 30000, permitFailure = false } = {}) {
  commands.push({ executable: 'docker', args });
  const result = spawnSync('docker', args, { cwd: root, encoding: 'utf8', windowsHide: true, timeout, maxBuffer: 4 << 20 });
  if (!permitFailure) assert.equal(result.status, 0, `Owned runner command failed: ${args[0]} (${result.status ?? result.error?.code ?? 'unknown'})`);
  return result;
}
function owned() {
  const result = docker(['inspect', '--format', '{{json .Config.Labels}}', container]);
  const labels = JSON.parse(result.stdout);
  assert.equal(labels['orafo.renderer-test-owner'], owner);
  assert.equal(labels['orafo.renderer-test-id'], id);
  return labels;
}
const prepare = `
const fs=require('node:fs'),path=require('node:path');
if(process.platform!=='linux')throw Error('Linux runner required');
const root=fs.mkdtempSync('/tmp/sandbox-cli-posix-');
if(path.dirname(root)!=='/tmp'||fs.realpathSync(root)!==root)throw Error('Unsafe task root');
for(const name of ['src','test','tmp'])fs.mkdirSync(path.join(root,name));
fs.writeFileSync(path.join(root,'task-owner.json'),JSON.stringify({taskId:process.argv[1],uid:process.getuid()}),{mode:0o600});
process.stdout.write(JSON.stringify({root,platform:process.platform,node:process.version,uid:process.getuid()}));
`;
const verify = `
const fs=require('node:fs'),path=require('node:path'),crypto=require('node:crypto');
const root=process.argv[1];
if(path.dirname(root)!=='/tmp'||!path.basename(root).startsWith('sandbox-cli-posix-')||fs.realpathSync(root)!==root||fs.lstatSync(root).isSymbolicLink())throw Error('Unsafe task root');
const marker=JSON.parse(fs.readFileSync(path.join(root,'task-owner.json')));
if(marker.taskId!==process.argv[2]||marker.uid!==process.getuid())throw Error('Task owner mismatch');
const files=['src/client.mjs','test/client.test.mjs'].map(file=>({path:file,sha256:crypto.createHash('sha256').update(fs.readFileSync(path.join(root,file))).digest('hex')}));
process.stdout.write(JSON.stringify({platform:process.platform,node:process.version,uid:process.getuid(),files}));
`;
const cleanup = `
const fs=require('node:fs'),path=require('node:path');
const root=process.argv[1];
if(path.dirname(root)!=='/tmp'||!path.basename(root).startsWith('sandbox-cli-posix-')||fs.realpathSync(root)!==root)throw Error('Refuse unsafe cleanup');
const stat=fs.lstatSync(root),marker=JSON.parse(fs.readFileSync(path.join(root,'task-owner.json')));
if(!stat.isDirectory()||stat.isSymbolicLink()||stat.uid!==process.getuid()||marker.uid!==process.getuid()||marker.taskId!==process.argv[2])throw Error('Refuse foreign task cleanup');
fs.rmSync(root,{recursive:true,force:false});
process.stdout.write(JSON.stringify({removed:root,exists:fs.existsSync(root)}));
`;

try {
  summary.labels = owned();
  temporary = JSON.parse(docker(['exec', container, 'node', '-e', prepare, taskId]).stdout);
  assert.equal(temporary.platform, 'linux');
  summary.isolatedTemporaryDirectory = temporary.root;
  summary.platform = temporary.platform; summary.node = temporary.node; summary.uid = temporary.uid;
  const files = [
    { local: 'packages/cli/src/client.mjs', remote: 'src/client.mjs' },
    { local: 'packages/cli/test/client.test.mjs', remote: 'test/client.test.mjs' },
  ].map(file => ({ ...file, sha256: sha(readFileSync(path.join(root, file.local))) }));
  summary.sourceFiles = files;
  for (const file of files) docker(['cp', path.join(root, file.local), `${container}:${temporary.root}/${file.remote}`]);
  const copied = JSON.parse(docker(['exec', container, 'node', '-e', verify, temporary.root, taskId]).stdout);
  assert.equal(copied.platform, 'linux');
  assert.deepEqual(copied.files, files.map(file => ({ path: file.remote, sha256: file.sha256 })));
  checks.push({ id: 'owned-linux-runner-and-exact-source-copy', status: 'passed', platform: copied.platform, uid: copied.uid });
  const args = ['exec', '--env', `TMPDIR=${temporary.root}/tmp`, container, 'node', '--test', '--test-reporter=tap', `--test-name-pattern=${pattern}`, `${temporary.root}/test/client.test.mjs`];
  const tested = docker(args, { permitFailure: true });
  writeFileSync(path.join(evidence, 'actual.tap'), tested.stdout);
  writeFileSync(path.join(evidence, 'stderr.txt'), tested.stderr);
  summary.testExitCode = tested.status;
  assert.equal(tested.status, 0, 'The original POSIX test assertions must succeed');
  assert.equal(tested.stderr, '');
  assert.match(tested.stdout, /ok \d+ - a dangling output symlink is refused before a write is sent/);
  assert.match(tested.stdout, /ok \d+ - session files with public permissions or symbolic links are refused/);
  assert.match(tested.stdout, /# tests 2(?:\r?\n|$)/);
  assert.match(tested.stdout, /# pass 2(?:\r?\n|$)/);
  assert.match(tested.stdout, /# fail 0(?:\r?\n|$)/);
  assert.match(tested.stdout, /# skipped 0(?:\r?\n|$)/);
  assert.doesNotMatch(tested.stdout, /# SKIP/);
  checks.push({ id: 'two-original-posix-conditions', status: 'passed', tests: 2, passed: 2, skipped: 0, assertionsChanged: false });
  const after = JSON.parse(docker(['exec', container, 'node', '-e', verify, temporary.root, taskId]).stdout);
  assert.deepEqual(after.files, copied.files);
  assert.deepEqual(files.map(file => sha(readFileSync(path.join(root, file.local)))), files.map(file => file.sha256));
  checks.push({ id: 'host-and-copied-sources-remain-unchanged', status: 'passed' });
  summary.status = 'passed';
} catch (error) { summary.status = 'failed'; summary.error = error.message; process.exitCode = 1; }
finally {
  if (temporary?.root) {
    try {
      owned();
      const cleaned = JSON.parse(docker(['exec', container, 'node', '-e', cleanup, temporary.root, taskId]).stdout);
      assert.equal(cleaned.exists, false); summary.cleanup = cleaned;
    } catch (error) { summary.status = 'failed'; summary.cleanupError = error.message; process.exitCode = 1; }
  }
  summary.finishedAt = new Date().toISOString();
  const file = path.join(evidence, 'result.json'); writeFileSync(file, JSON.stringify(summary, null, 2));
  console.log(JSON.stringify({ status: summary.status, tests: checks.find(item => item.id === 'two-original-posix-conditions') ?? null, error: summary.error, cleanupError: summary.cleanupError, evidence: path.relative(root, file).replaceAll('\\', '/') }));
}
