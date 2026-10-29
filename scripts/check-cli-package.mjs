import assert from 'node:assert/strict';
import { access, mkdtemp, mkdir, realpath, readFile, writeFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';

const exec = promisify(execFile);
const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const pkg = JSON.parse(await readFile(join(root, 'packages/cli/package.json'), 'utf8'));
let npmCli;
for (const candidate of [process.env.npm_execpath, join(dirname(process.execPath), 'node_modules/npm/bin/npm-cli.js')].filter(Boolean)) {
  try { await access(candidate); npmCli = candidate; break; } catch {}
}
assert.ok(npmCli, 'A local npm CLI is required.');
const temporaryRoot = await realpath(tmpdir());
const temporary = await mkdtemp(join(temporaryRoot, 'orafo-cli-package-'));
const destination = join(root, '.local/cli-complete-package');
await mkdir(destination, { recursive: true });
const invoke = (args, cwd = temporary) => exec(process.execPath, args, {
  cwd, windowsHide: true, timeout: 120000, maxBuffer: 1024 * 1024,
  env: { ...process.env, ORAFO_API_TOKEN: '', ORAFO_BASE_URL: 'http://127.0.0.1:1', ORAFO_SESSION_FILE: join(temporary, 'no-session.json') },
});
try {
  const packed = await invoke([npmCli, 'pack', './packages/cli', '--pack-destination', destination, '--json', '--ignore-scripts'], root);
  const manifest = JSON.parse(packed.stdout)[0];
  const archive = join(destination, manifest.filename);
  await writeFile(join(temporary, 'package.json'), '{"private":true,"type":"module"}\n');
  await invoke([npmCli, 'install', archive, '--offline', '--ignore-scripts', '--no-audit', '--no-fund', '--prefix', temporary]);
  const bin = join(temporary, 'node_modules/@orafo/cli/bin/orafo.mjs');
  const version = JSON.parse((await invoke([bin, '--version'])).stdout);
  assert.equal(version.data.version, pkg.version);
  const workflows = JSON.parse((await invoke([bin, 'workflows', 'list', '--all'])).stdout);
  for (const command of ['tasks prepare', 'tasks submit', 'image-batches prepare', 'image-batches submit', 'developer-media admit', 'uploads resume', 'assets download', 'exports create', 'exports download', 'events read']) assert.ok(workflows.data.items.some(item => item.command === command), command);
  const registry = JSON.parse((await invoke(['--input-type=module', '-e', "import {createIntentStore,defaultIntentDirectory} from '@orafo/cli/intent-store';import {discoverWorkflows,workflowCoverage} from '@orafo/cli/workflow-registry';console.log(JSON.stringify({sdk:[createIntentStore,defaultIntentDirectory,discoverWorkflows,workflowCoverage].every(value=>typeof value==='function'),coverage:workflowCoverage()}));"])).stdout);
  assert.equal(registry.sdk, true);
  assert.deepEqual([...registry.coverage.streaming.operations].sort(), [
    'get.projects.by-projectID.collaboration.events',
    'get.projects.by-projectID.events',
    'get.runtime.runs.by-runID.events',
  ].sort());
  assert.equal(registry.coverage.streaming.bounded, true);
  const dryRun = JSON.parse((await invoke([bin, 'api', 'call', 'post.billing.orders', '--data', '{"requestKey":"11111111-1111-4111-8111-111111111111","kind":"subscription","tier":"chenghuai","cycle":"month"}', '--dry-run'])).stdout);
  assert.equal(dryRun.data.dryRun, true);
  assert.equal(dryRun.data.request.path, '/api/v1/billing/orders');
  const exports = JSON.parse((await invoke(['--input-type=module', '-e', "import {mcpTools} from '@orafo/cli/mcp';import {prepareOperationRequest} from '@orafo/cli/contracts';import {commandDefinitions} from '@orafo/cli/commands';import {operations,catalogInfo} from '@orafo/cli/catalog';import {createWorkflowClient,executeCreativeWorkflow} from '@orafo/cli/workflow-client';import {prepareGenerationPlan} from '@orafo/cli/generation-prepare';const call=mcpTools.find(t=>t.name==='orafo_call'),read=mcpTools.find(t=>t.name==='orafo_read');console.log(JSON.stringify({toolNames:mcpTools.map(t=>t.name).sort(),commands:commandDefinitions.length,method:prepareOperationRequest('get.auth.status').method,allOpenAPI:operations.every(o=>o.source==='openapi'&&o.registeredRoute),workflowExports:[createWorkflowClient,executeCreativeWorkflow,prepareGenerationPlan].every(fn=>typeof fn==='function'),workflowReadOnly:mcpTools.find(t=>t.name==='orafo_workflow_read').annotations.readOnlyHint,workflowWrite:mcpTools.find(t=>t.name==='orafo_workflow_write').annotations.readOnlyHint===false,fileArguments:['form','files','bodyFile','contentType','output','dryRun'].every(k=>Object.hasOwn(call.inputSchema.properties,k)),readOnly:read.annotations.readOnlyHint&&!Object.hasOwn(read.inputSchema.properties,'output'),catalogInfo}));"])).stdout);
  assert.deepEqual(exports.toolNames, ['orafo_operations', 'orafo_operation_schema', 'orafo_schema', 'orafo_workflows', 'orafo_workflow_read', 'orafo_workflow_write', 'orafo_read', 'orafo_call', 'orafo_request'].sort());
  assert.ok(exports.workflowExports && exports.workflowReadOnly && exports.workflowWrite);
  assert.equal(exports.method, 'GET');
  assert.ok(exports.commands > 30);
  assert.equal(exports.allOpenAPI, true);
  assert.equal(exports.fileArguments, true);
  assert.equal(exports.readOnly, true);
  const result = { package: manifest.name, version: manifest.version, archive, bytes: manifest.size, entries: manifest.entryCount, installedOutsideWorkspace: true, offlineInstall: true, generationRequests: 0, catalog: exports.catalogInfo, checks: ['version', 'complete offline catalog', 'formerly undocumented billing schema dry-run', 'MCP file-transfer contract', 'read-only tool has no local output', 'nine MCP tools and shared workflow SDK exports', 'durable intent and workflow registry SDK imports', 'advanced domain commands and all three exact bounded event streams'], result: 'passed' };
  const evidence = join(root, 'evidence/cli-complete-20261018');
  await mkdir(evidence, { recursive: true });
  await writeFile(join(evidence, 'package-verification.json'), `${JSON.stringify(result, null, 2)}\n`);
  console.log(JSON.stringify(result));
} finally {
  assert.equal(dirname(resolve(temporary)), resolve(temporaryRoot));
  assert.ok(temporary.startsWith(join(temporaryRoot, 'orafo-cli-package-')));
  await rm(temporary, { recursive: true, force: true });
}
