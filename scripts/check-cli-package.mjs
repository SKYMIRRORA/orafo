import assert from 'node:assert/strict';
import { access, mkdtemp, mkdir, realpath, readFile, readdir, writeFile, rm } from 'node:fs/promises';
import { createHash } from 'node:crypto';
import { tmpdir } from 'node:os';
import { dirname, isAbsolute, join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';

const exec = promisify(execFile);
const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const sha256 = bytes => createHash('sha256').update(bytes).digest('hex');
export const streamingOperationIds = Object.freeze(['get.projects.by-projectID.events', 'get.projects.by-projectID.collaboration.events', 'get.runtime.runs.by-runID.events'].sort());

export function assertStreamingContracts(coverage, operations) {
  assert.equal(coverage.streaming.bounded, true);
  assert.deepEqual([...coverage.streaming.operations].sort(), streamingOperationIds);
  assert.deepEqual(operations.map(item => item.operationId).sort(), streamingOperationIds);
  for (const operation of operations) {
    const runtime = operation.operationId === 'get.runtime.runs.by-runID.events';
    const collaboration = operation.operationId === 'get.projects.by-projectID.collaboration.events';
    const scope = runtime ? 'runID' : 'projectID';
    assert.equal(operation.method, 'GET');
    assert.equal(operation.path, runtime ? '/api/v1/runtime/runs/{runID}/events' : `/api/v1/projects/{projectID}/${collaboration ? 'collaboration/' : ''}events`);
    assert.equal(operation.source, 'openapi');
    assert.equal(operation.registeredRoute, true);
    assert.equal(operation.requestBody, null);
    const parameters = operation.parameters;
    const names = parameters.map(item => `${item.in}:${item.name}`).sort();
    assert.deepEqual(names, [ `path:${scope}`, ...(runtime ? ['query:after', 'query:stream', 'header:Last-Event-ID'] : collaboration ? ['query:branchId'] : ['query:cursor', 'header:Last-Event-ID']) ].sort());
    const parameter = (location, name) => parameters.find(item => item.in === location && item.name === name);
    assert.equal(parameter('path', scope).required, true);
    assert.equal(parameter('path', scope).schema.type, 'string');
    if (runtime) {
      for (const [location, name] of [['query', 'after'], ['header', 'Last-Event-ID']]) {
        assert.notEqual(parameter(location, name).required, true);
        assert.deepEqual(parameter(location, name).schema, {format: 'int64', type: 'integer'});
      }
      assert.notEqual(parameter('query', 'stream').required, true);
      assert.deepEqual(parameter('query', 'stream').schema, {enum: ['1'], type: 'string'});
    } else if (collaboration) {
      assert.notEqual(parameter('query', 'branchId').required, true);
      assert.deepEqual(parameter('query', 'branchId').schema, {format: 'uuid', type: 'string'});
      assert.equal(operation.responses.default.content['application/json'].schema.$ref, '#/components/schemas/Error');
    } else {
      for (const [location, name] of [['query', 'cursor'], ['header', 'Last-Event-ID']]) {
        assert.notEqual(parameter(location, name).required, true);
        assert.deepEqual(parameter(location, name).schema, {type: 'string'});
      }
    }
    const content = operation.responses['200'].content;
    assert.deepEqual(Object.keys(content).sort(), runtime ? ['application/json', 'text/event-stream'] : ['text/event-stream']);
    assert.deepEqual(content['text/event-stream'].schema, {type: 'string'});
    if (runtime) {
      const schema = content['application/json'].schema;
      assert.equal(schema.type, 'object');
      assert.equal(schema.additionalProperties, false);
      assert.deepEqual([...schema.required].sort(), ['after', 'events']);
      assert.deepEqual(schema.properties.after, {format: 'int64', type: 'integer'});
      assert.deepEqual(schema.properties.events, {items: {$ref: '#/components/schemas/RuntimeEvent'}, type: 'array'});
      for (const status of ['401', '403', '404', '409', '503']) assert.ok(operation.responses[status], `Runtime event ${status} boundary`);
    }
  }
}

export function packageCheckOptions(args) {
  const parsed = {};
  const flags = new Set(['--source-root', '--archive', '--archive-sha256', '--evidence-root']);
  for (let i = 0; i < args.length; i += 2) {
    const flag = args[i], value = args[i + 1];
    assert.ok(flags.has(flag) && !Object.hasOwn(parsed, flag) && typeof value === 'string' && value && !value.startsWith('--'), 'Unknown, duplicate or incomplete package-check option');
    parsed[flag] = value;
  }
  for (const flag of ['--source-root', '--archive', '--evidence-root']) if (parsed[flag]) assert.ok(isAbsolute(parsed[flag]), `${flag} must be absolute`);
  if (args.length) {
    for (const flag of flags) assert.ok(parsed[flag], 'Existing-artifact mode requires four explicit options');
    assert.match(parsed['--archive-sha256'], /^[a-f0-9]{64}$/);
  }
  const sourceRoot = resolve(parsed['--source-root'] ?? root);
  const evidenceRoot = resolve(parsed['--evidence-root'] ?? join(root, 'evidence/cli-complete-20261018'));
  if (sourceRoot !== root || parsed['--archive']) {
    assert.ok(parsed['--evidence-root'], 'External source or archive requires an explicit evidence root');
    const location = relative(sourceRoot, evidenceRoot);
    assert.ok(isAbsolute(location) || location === '..' || location.startsWith(`..${process.platform === 'win32' ? '\\' : '/'}`), 'Evidence must be outside the frozen source root');
  }
  return {sourceRoot, evidenceRoot, archive: parsed['--archive'], archiveSHA256: parsed['--archive-sha256']};
}

export function installedPackageBytes(name, bytes, pkg) {
  const bins = typeof pkg.bin === 'string' ? [pkg.bin] : Object.values(pkg.bin ?? {});
  // npm's bin-links fix-bin changes only CRLF on a declared bin's hashbang.
  // It does not normalize the rest of that file or any other package file.
  if (bins.some(bin => bin.replace(/^\.\//, '').replaceAll('\\', '/') === name.replaceAll('\\', '/')) && /^#![^\n]+\r\n/.test(bytes.toString('utf8'))) {
    return Buffer.from(bytes.toString('utf8').replace(/^(#![^\n]+)\r\n/, '$1\n'));
  }
  return bytes;
}

async function packageFiles(directory, prefix = '') {
  const output = [];
  for (const item of await readdir(join(directory, prefix), {withFileTypes: true})) {
    const name = join(prefix, item.name);
    assert.ok(!item.isSymbolicLink(), 'Package source must not contain symbolic links');
    if (item.isDirectory()) output.push(...await packageFiles(directory, name));
    else { assert.ok(item.isFile()); output.push(name); }
  }
  return output.sort();
}

export async function checkCliPackage(args = process.argv.slice(2)) {
const options = packageCheckOptions(args);
const pkg = JSON.parse(await readFile(join(options.sourceRoot, 'packages/cli/package.json'), 'utf8'));
let npmCli;
for (const candidate of [process.env.npm_execpath, join(dirname(process.execPath), 'node_modules/npm/bin/npm-cli.js')].filter(Boolean)) {
  try { await access(candidate); npmCli = candidate; break; } catch {}
}
assert.ok(npmCli, 'A local npm CLI is required.');
const temporaryRoot = await realpath(tmpdir());
const temporary = await mkdtemp(join(temporaryRoot, 'orafo-cli-package-'));
const destination = join(root, '.local/cli-complete-package');
if (!options.archive) await mkdir(destination, { recursive: true });
const invoke = (args, cwd = temporary) => exec(process.execPath, args, {
  cwd, windowsHide: true, timeout: 120000, maxBuffer: 1024 * 1024,
  env: { ...process.env, ORAFO_API_TOKEN: '', ORAFO_BASE_URL: 'http://127.0.0.1:1', ORAFO_SESSION_FILE: join(temporary, 'no-session.json') },
});
try {
  let manifest, archive;
  if (options.archive) {
    archive = options.archive;
    const bytes = await readFile(archive);
    assert.equal(sha256(bytes), options.archiveSHA256, 'The original archive changed before install');
    manifest = {name: pkg.name, version: pkg.version, size: bytes.length};
  } else {
    const packed = await invoke([npmCli, 'pack', './packages/cli', '--pack-destination', destination, '--json', '--ignore-scripts'], options.sourceRoot);
    manifest = JSON.parse(packed.stdout)[0];
    archive = join(destination, manifest.filename);
  }
  const archiveSHA256 = sha256(await readFile(archive));
  await writeFile(join(temporary, 'package.json'), '{"private":true,"type":"module"}\n');
  await invoke([npmCli, 'install', archive, '--offline', '--ignore-scripts', '--no-audit', '--no-fund', '--prefix', temporary]);
  const installedRoot = join(temporary, 'node_modules/@orafo/cli');
  const files = await packageFiles(installedRoot);
  const sourceFiles = [];
  for (const name of files) {
    const installedBytes = await readFile(join(installedRoot, name)), sourceBytes = await readFile(join(options.sourceRoot, 'packages/cli', name));
    assert.ok(installedBytes.equals(installedPackageBytes(name, sourceBytes, pkg)), `Installed CLI differs from frozen source: ${name}`);
    sourceFiles.push({path: name.replaceAll('\\', '/'), bytes: sourceBytes.length, sha256: sha256(sourceBytes), installedBytes: installedBytes.length, installedSHA256: sha256(installedBytes), installationProjection: installedBytes.equals(sourceBytes) ? 'identical' : 'npm-declared-bin-hashbang-crlf-to-lf'});
  }
  const bin = join(temporary, 'node_modules/@orafo/cli/bin/orafo.mjs');
  const version = JSON.parse((await invoke([bin, '--version'])).stdout);
  assert.equal(version.data.version, pkg.version);
  const workflows = JSON.parse((await invoke([bin, 'workflows', 'list', '--all'])).stdout);
  for (const command of ['tasks prepare', 'tasks submit', 'image-batches prepare', 'image-batches submit', 'developer-media admit', 'uploads resume', 'assets download', 'exports create', 'exports download', 'events read']) assert.ok(workflows.data.items.some(item => item.command === command), command);
  const registry = JSON.parse((await invoke(['--input-type=module', '-e', "import {createIntentStore,defaultIntentDirectory} from '@orafo/cli/intent-store';import {discoverWorkflows,workflowCoverage} from '@orafo/cli/workflow-registry';import {operations} from '@orafo/cli/catalog';console.log(JSON.stringify({sdk:[createIntentStore,defaultIntentDirectory,discoverWorkflows,workflowCoverage].every(value=>typeof value==='function'),coverage:workflowCoverage(),streamingOperations:operations.filter(item=>Object.values(item.responses).some(response=>response?.content?.['text/event-stream']))}));"])).stdout);
  assert.equal(registry.sdk, true);
  assertStreamingContracts(registry.coverage, registry.streamingOperations);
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
  assert.equal(sha256(await readFile(archive)), archiveSHA256, 'The original archive changed during verification');
  const result = { package: manifest.name, version: manifest.version, archive, archiveSHA256, bytes: manifest.size, entries: files.length, checkerRoot: root, sourceRoot: options.sourceRoot, existingArchive: !!options.archive, packageSourceFiles: sourceFiles, sourcePackageManifestSHA256: sha256(await readFile(join(options.sourceRoot, 'packages/cli/package.json'))), npmCli, installedOutsideWorkspace: true, offlineInstall: true, generationRequests: 0, catalog: exports.catalogInfo, streamingOperationIds: registry.coverage.streaming.operations, checks: ['version', 'complete offline catalog', 'formerly undocumented billing schema dry-run', 'MCP file-transfer contract', 'read-only tool has no local output', 'nine MCP tools and shared workflow SDK exports', 'durable intent and workflow registry SDK imports', 'advanced domain commands and three exact bounded event-stream contracts', 'installed CLI matches source bytes with only npm declared-bin hashbang normalization'], result: 'passed' };
  const evidence = options.evidenceRoot;
  await mkdir(evidence, { recursive: true });
  await writeFile(join(evidence, 'package-verification.json'), `${JSON.stringify(result, null, 2)}\n`);
  console.log(JSON.stringify(result));
} finally {
  assert.equal(dirname(resolve(temporary)), resolve(temporaryRoot));
  assert.ok(temporary.startsWith(join(temporaryRoot, 'orafo-cli-package-')));
  await rm(temporary, { recursive: true, force: true });
}
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) await checkCliPackage();
