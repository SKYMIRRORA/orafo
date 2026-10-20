import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { PassThrough, Writable } from 'node:stream';
import Ajv2020 from 'ajv/dist/2020.js';
import addFormats from 'ajv-formats';
import { components, operations, findOperation, resolveReference } from '../src/catalog.mjs';
import { prepareOperationRequest } from '../src/contracts.mjs';
import { createClient } from '../src/client.mjs';
import { runCli } from '../src/main.mjs';
import { serveMcp } from '../src/mcp.mjs';

const baseline = JSON.parse(await readFile(new URL('./fixtures/previously-supplemented.json', import.meta.url), 'utf8'));
const id = '11111111-1111-4111-8111-111111111111';
const ajv = new Ajv2020({ strict: false, inlineRefs: false, code: { optimize: false }, formats: { binary: true, password: true, int64: { type: 'number', validate: Number.isSafeInteger } } });
addFormats(ajv);
const base = 'urn:orafo:complete-contract';
ajv.addSchema({ $id: base, components });
function externalRefs(value) {
  if (Array.isArray(value)) return value.map(externalRefs);
  if (!value || typeof value !== 'object') return value;
  return Object.fromEntries(Object.entries(value).map(([key, item]) => [key, key === '$ref' && typeof item === 'string' && item.startsWith('#/') ? base + item : externalRefs(item)]));
}
const compiled = new Map();
function compile(schema) {
  const key = JSON.stringify(schema);
  if (!compiled.has(key)) compiled.set(key, ajv.compile(externalRefs(schema)));
  return compiled.get(key);
}

function parameterExample(parameter) {
  const schema = parameter.schema ?? {};
  const check = compile(schema);
  const candidates = [parameter.example, schema.example, ...(schema.examples ?? []), schema.const, ...(schema.enum ?? []), schema.default];
  if (schema.type === 'integer' || schema.type === 'number') candidates.push(Math.max(schema.minimum ?? 0, 0), 1);
  else if (schema.type === 'boolean') candidates.push(false, true);
  else candidates.push(id, 'a'.repeat(64), 'fixture', 'control', 'A', '0', '');
  const value = candidates.find(candidate => candidate !== undefined && check(candidate));
  assert.notEqual(value, undefined, `Supply an explicit parameter example for ${parameter.name}`);
  return value;
}

function requestFixture(operation) {
  const args = { operationId: operation.operationId, pathParameters: {}, query: {}, headers: {}, dryRun: true };
  for (const parameter of operation.parameters) {
    if (!parameter.required) continue;
    const destination = { path: args.pathParameters, query: args.query, header: args.headers }[parameter.in];
    assert.ok(destination, `${operation.operationId}: supported parameter location`);
    destination[parameter.name] = parameterExample(parameter);
  }
  if (operation.requestBody) {
    const media = operation.requestBody.content['application/json'];
    assert.ok(media, `${operation.operationId}: new body is documented JSON`);
    assert.ok(Object.hasOwn(media, 'example'), `${operation.operationId}: source-verified request example`);
    args.body = structuredClone(media.example);
  }
  return args;
}

const completed = baseline.missingContracts.map(({ method, path }) => {
  const operation = findOperation(`${method} ${path}`);
  assert.ok(operation, `${method} ${path}`);
  return operation;
});

test('the complete catalog has closed local references and every request/response schema compiles', () => {
  const seen = new Set();
  const walk = value => {
    if (!value || typeof value !== 'object') return;
    if (typeof value.$ref === 'string') {
      assert.ok(value.$ref.startsWith('#/components/'), `No network schema resolution: ${value.$ref}`);
      assert.notEqual(resolveReference(value.$ref), undefined, value.$ref);
    }
    for (const child of Object.values(value)) walk(child);
  };
  walk({ operations, components });
  let requestSchemas = 0, responseSchemas = 0;
  for (const operation of operations) {
    for (const parameter of operation.parameters) compile(parameter.schema);
    for (const media of Object.values(operation.requestBody?.content ?? {})) {
      compile(media.schema); requestSchemas++;
    }
    for (const response of Object.values(operation.responses)) for (const media of Object.values(response.content ?? {})) {
      const signature = JSON.stringify(media.schema);
      if (!seen.has(signature)) { compile(media.schema); seen.add(signature); }
      responseSchemas++;
    }
  }
  assert.ok(requestSchemas > 240);
  assert.ok(responseSchemas > operations.length);
});

test('every formerly supplemented operation has a validated source example and declared auth', () => {
  assert.equal(completed.length, 55);
  for (const operation of completed) {
    assert.equal(operation.source, 'openapi', operation.operationId);
    assert.equal(operation.registeredRoute, true, operation.operationId);
    assert.ok(Array.isArray(operation.security), operation.operationId);
    const args = requestFixture(operation);
    assert.doesNotThrow(() => prepareOperationRequest(operation.operationId, args), operation.operationId);
    assert.throws(() => prepareOperationRequest(operation.operationId, { ...args, query: { ...args.query, misspelled_scope: id } }), error => error.code === 'contract_violation', operation.operationId);
    for (const media of Object.values(operation.requestBody?.content ?? {})) {
      const validate = compile(media.schema);
      assert.equal(validate(media.example), true, `${operation.operationId}: ${JSON.stringify(validate.errors)}`);
    }
  }
});

test('CLI can validate and preview every formerly missing contract without dispatching HTTP', async () => {
  for (const operation of completed) {
    const options = requestFixture(operation);
    const args = ['api', 'call', operation.operationId, '--dry-run'];
    for (const [flag, values] of [['--path', options.pathParameters], ['--query', options.query], ['--header', options.headers]]) for (const [name, value] of Object.entries(values)) args.push(flag, `${name}=${value}`);
    if (options.body !== undefined) args.push('--data', JSON.stringify(options.body));
    let stdout = '', stderr = '';
    const exit = await runCli(args, { env: { ORAFO_API_TOKEN: 'coverage-fixture-token' }, fetchImpl: () => assert.fail('dry-run dispatched HTTP'), stdout: { write: value => { stdout += value; } }, stderr: { write: value => { stderr += value; } } });
    const result = JSON.parse(stdout);
    assert.equal(exit, 0, `${operation.operationId}: ${stdout}`);
    assert.equal(result.data.dryRun, true);
    assert.equal(result.data.request.method, operation.method);
    assert.equal(stderr, '');
    assert.equal(stdout.includes('coverage-fixture-token'), false);
  }
});

test('MCP validates and previews the same complete operation set with zero HTTP dispatch', async () => {
  const input = new PassThrough();
  const waiting = new Map();
  const output = new Writable({ write(chunk, _encoding, done) {
    const reply = JSON.parse(chunk.toString());
    waiting.get(reply.id)?.(reply); waiting.delete(reply.id); done();
  } });
  const client = createClient({ token: 'coverage-fixture-token', fetchImpl: () => assert.fail('MCP dry-run dispatched HTTP') });
  const serving = serveMcp({ client, input, output });
  const send = request => new Promise(resolve => { waiting.set(request.id, resolve); input.write(JSON.stringify({ jsonrpc: '2.0', ...request }) + '\n'); });
  try {
    await send({ id: 1, method: 'initialize', params: { protocolVersion: '2025-11-25', capabilities: {}, clientInfo: { name: 'complete-contract', version: '1' } } });
    input.write(JSON.stringify({ jsonrpc: '2.0', method: 'notifications/initialized' }) + '\n');
    let requestId = 2;
    for (const operation of completed) {
      const reply = await send({ id: requestId++, method: 'tools/call', params: { name: 'orafo_call', arguments: requestFixture(operation) } });
      assert.equal(reply.result?.isError, undefined, `${operation.operationId}: ${JSON.stringify(reply)}`);
      assert.equal(reply.result.structuredContent.dryRun, true, operation.operationId);
      assert.equal(reply.result.structuredContent.request.method, operation.method);
    }
  } finally { input.end(); await serving; }
});
