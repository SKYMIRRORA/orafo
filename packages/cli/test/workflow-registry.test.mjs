import test from 'node:test';
import assert from 'node:assert/strict';
import { Readable, Writable } from 'node:stream';
import { runCli } from '../src/main.mjs';
import { serveMcp, mcpTools } from '../src/mcp.mjs';
import { operations } from '../src/catalog.mjs';
import { discoverWorkflows, workflowCoverage } from '../src/workflow-registry.mjs';

async function cli(...argv) {
  let output = '';
  const code = await runCli(argv, { env: {}, stdout: { write: value => { output += value; } }, stderr: { write: assert.fail }, fetchImpl: async () => assert.fail('Offline discovery sent HTTP') });
  return { code, body: JSON.parse(output) };
}

test('CLI workflow discovery and MCP list share exact commands, types and caller identities', async () => {
  const found = await cli('workflows', 'list', '--all');
  assert.equal(found.code, 0);
  assert.deepEqual(found.body.data.items, discoverWorkflows());
  const requests = [
    { jsonrpc: '2.0', id: 1, method: 'initialize', params: { protocolVersion: '2025-11-25', capabilities: {}, clientInfo: { name: 'test', version: '1' } } },
    { jsonrpc: '2.0', method: 'notifications/initialized' },
    { jsonrpc: '2.0', id: 2, method: 'tools/call', params: { name: 'orafo_workflows', arguments: { limit: 200 } } },
  ];
  let output = '';
  await serveMcp({ client: { request: assert.fail }, input: Readable.from(requests.map(item => JSON.stringify(item) + '\n')), output: new Writable({ write(chunk, _encoding, done) { output += chunk; done(); } }) });
  const result = output.trim().split('\n').map(line => JSON.parse(line)).find(item => item.id === 2).result.structuredContent;
  assert.deepEqual(result.commands, found.body.data.items);
  for (const definition of result.commands) {
    const tool = mcpTools.find(item => item.name === definition.tool);
    assert.equal(tool.annotations.readOnlyHint, !definition.mutation);
    assert.ok(tool.inputSchema.properties.command.enum.includes(definition.command));
  }
});

test('workflow filtering, pagination and exact schema discovery do not require credentials', async () => {
  const all = discoverWorkflows({ search: 'runtime', mode: 'read' });
  const first = await cli('workflows', 'list', '--search', 'runtime', '--mode', 'read', '--limit', '2');
  assert.equal(first.body.data.total, all.length);
  assert.deepEqual(first.body.data.items, all.slice(0, 2));
  assert.equal(first.body.data.nextOffset, 2);
  const exact = await cli('workflows', 'show', 'generate prepare');
  assert.deepEqual(exact.body.data, discoverWorkflows().find(item => item.command === 'generate prepare'));
  assert.equal((await cli('workflows', 'list', '--mode', 'arbitrary')).code, 2);
  assert.equal((await cli('workflows', 'show', 'shell exec')).code, 2);
});

test('coverage reports every original operation without interpreting catalog presence as live access', async () => {
  const result = await cli('workflows', 'coverage');
  assert.deepEqual(result.body.data, workflowCoverage());
  assert.equal(result.body.data.operations, operations.length);
  assert.equal(result.body.data.registered, operations.length);
  assert.equal(result.body.data.cli.command, 'api call');
  assert.equal(result.body.data.mcp.tool, 'orafo_call');
  assert.equal(result.body.data.liveAvailability, 'not-inferred');
});

test('local file and journal writes are declared on the mutating MCP workflow tool', () => {
  for (const command of ['tasks prepare', 'tasks submit', 'uploads upload', 'uploads resume', 'assets download', 'exports project']) {
    const found = discoverWorkflows().find(item => item.command === command);
    assert.equal(found?.tool, 'orafo_workflow_write', command);
    assert.ok(found.effects.length, command);
  }
  const prepare = discoverWorkflows().find(item => item.command === 'image-batches prepare');
  assert.equal(prepare.tool, 'orafo_workflow_read');
  assert.equal(discoverWorkflows().some(item => item.options.some(option => option.name === 'intent-dir')), false);
});
