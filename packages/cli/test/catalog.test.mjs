import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile, readdir } from 'node:fs/promises';
import { catalogTextSha256 } from '../../../scripts/lib/cli-catalog-text.mjs';
import { buildCatalog, catalogInfo, collectOperationSchemas, components, findOperation, listOperations, operations, resolveReference, schemaRegistry } from '../src/catalog.mjs';
import { prepareOperationRequest } from '../src/contracts.mjs';

const fixture = (paths, schemas = {}) => ({ openapi: '3.1.0', info: { title: 'Test', version: '1' }, security: [{ bearerAuth: [] }], paths, components: { schemas } });

test('the published bundle covers every OpenAPI operation and keeps matching schemas offline', async () => {
  const text = await readFile(new URL('../../../backend/openapi.json', import.meta.url), 'utf8');
  const spec = JSON.parse(text);
  const expected = buildCatalog(spec);
  assert.equal(catalogInfo.sourceSha256, catalogTextSha256(text));
  assert.equal(catalogInfo.openapiOperationCount, expected.operations.length);
  for (const operation of expected.operations) {
    const actual = findOperation(`${operation.method} ${operation.path}`);
    assert.ok(actual, `${operation.method} ${operation.path}`);
    assert.equal(actual.registeredRoute, true, `${operation.method} ${operation.path} is registered`);
    const { registeredRoute, ...metadata } = actual;
    assert.deepEqual(metadata, operation);
  }
  assert.deepEqual(components, spec.components);
  assert.equal(catalogInfo.sourceVerifiedSchemaOverrides, undefined);
  assert.equal(catalogInfo.schemaCount, Object.keys(schemaRegistry).length);
  assert.equal(new Set(operations.map((operation) => operation.operationId)).size, operations.length);
  assert.equal(new Set(operations.map((operation) => `${operation.method} ${operation.path}`)).size, operations.length);
});

test('the bundled runtime source fingerprint survives Git checkout line endings', async () => {
  const directory = new URL('../../../backend/internal/harness/', import.meta.url);
  const files = (await readdir(directory)).filter(name => name.endsWith('.go') && !name.endsWith('_test.go')).sort();
  const sources = await Promise.all(files.map(async name => `${name}\n${await readFile(new URL(name, directory), 'utf8')}`));
  assert.equal(catalogInfo.runtimeSourcesSha256, catalogTextSha256(sources.join('\n')));
});

test('generic runtime schema follows Go defaults without relaxing protected image admission', async () => {
  const request = body => prepareOperationRequest('post.runtime.runs', { body });
  const base = { projectId: 'b2099ba7-9a14-4f22-a55b-3fb9020a07b9', goal: 'a scene' };
  assert.doesNotThrow(() => request(base));
  assert.doesNotThrow(() => request({ ...base, budget: {} }));
  assert.doesNotThrow(() => request({ ...base, modality: 'image', mode: 'delegate', size: '1024x1024', budget: { maxSteps: 1, maxImages: 1 } }));
  assert.doesNotThrow(() => request({ ...base, budget: { maxSteps: 0, maxOutputTokens: 0, maxDurationSeconds: 0 } }));
  const context = { ...base, id: '03677367-6207-47cd-9b7f-f3883fd7f91b', sessionId: 'd0dfc4d4-6714-43f0-89b1-8b38abb2f3dd', branchId: '58327e7d-f1da-4a2c-a622-025e46e78a13', modality: 'text', mode: 'discuss', budget: { maxSteps: 0, maxImages: 0, maxAudio: 0, maxVideos: 0, maxOutputTokens: 0, maxDurationSeconds: 0 }, contextPolicy: { schemaVersion: 1, algorithm: 'context-extractive-v1' } };
  assert.doesNotThrow(() => request(context));
  for (const body of [{ ...base, contextPolicy: context.contextPolicy }, { ...context, budget: { maxSteps: 1 } }, { ...context, referenceAssetIds: [] }]) assert.throws(() => request(body), error => error.code === 'contract_violation');
  for (const body of [{ goal: base.goal }, { ...base, goal: '   ' }, { ...base, budget: { maxImages: 33 } }, { ...base, budget: { maxSteps: -1 } }, { ...base, admissionVersion: 1, modality: 'image', mode: 'delegate', budget: { maxImages: 1 } }]) {
    assert.throws(() => request(body), error => error.code === 'contract_violation');
  }
  assert.deepEqual(schemaRegistry.RuntimeCreateRun.required, ['projectId', 'goal']);
  const spec = JSON.parse(await readFile(new URL('../../../backend/openapi.json', import.meta.url), 'utf8'));
  assert.deepEqual(schemaRegistry.RuntimeCreateRun, spec.components.schemas.RuntimeCreateRun);
  assert.deepEqual(schemaRegistry.ProtectedImageRunRequest, spec.components.schemas.ProtectedImageRunRequest);
  assert.ok(schemaRegistry.ProtectedImageRunRequest.properties.budget.required.includes('maxVideos'));
});

test('community and knowledge operations stay in the offline catalog', () => {
  for (const id of ['get.community.feed', 'get.community.me.media.by-id', 'post.community.posts', 'post.community.media', 'post.community.events', 'get.knowledge.memes', 'post.knowledge.memes.import', 'post.knowledge.memes.automation']) {
    assert.ok(operations.some(operation => operation.operationId === id), id);
  }
  const preview = findOperation('GET /api/v1/community/me/media/{id}');
  assert.equal(preview.registeredRoute, true);
  assert.ok(preview.responses['200'].content['image/png']);
  assert.ok(preview.responses['200'].content['video/mp4']);
  const write = findOperation('POST /api/v1/community/posts');
  assert.deepEqual(write.security, [{ sessionCookie: [] }]);
  assert.equal(write.requestBody.content['application/json'].schema.$ref, '#/components/schemas/CommunityMutation');
  const events = findOperation('POST /api/v1/community/events');
  assert.equal(events.requestBody.content['application/json'].schema.properties.events.maxItems, 50);
  assert.equal(events.requestBody.content['application/json'].schema.properties.events.items.$ref, '#/components/schemas/CommunityEvent');
});

test('every registered API route has an OpenAPI contract without inferred parameters or supplements', () => {
  assert.equal(catalogInfo.registeredOperationCount, operations.length);
  assert.equal(catalogInfo.unregisteredOperationCount, 0);
  assert.match(catalogInfo.registeredRoutesSha256, /^[a-f0-9]{64}$/);
  assert.equal(catalogInfo.routeSupplementCount, 0);
  assert.equal(catalogInfo.runtimeSupplementCount, 0);
  for (const operation of operations) {
    assert.equal(operation.source, 'openapi');
    assert.equal(operation.schemaStatus, undefined);
    assert.equal(operation.registeredRoute, true);
    assert.ok(Array.isArray(operation.security));
    assert.ok(operation.parameters.every(parameter => !parameter['x-cli-inferred']));
    assert.ok(operation.deprecated || Object.keys(operation.responses).some(status => /^2\d\d$/.test(status)));
  }
});

test('the runtime surface includes registered reads and omitted input submission', () => {
  for (const path of ['/runtime/capabilities', '/runtime/runs/{runID}/events', '/runtime/runs/{runID}/inputs', '/runtime/usage']) {
    assert.ok(findOperation(`GET ${path}`), path);
  }
  const input = findOperation('POST /runtime/runs/{runID}/inputs');
  assert.equal(input.source, 'openapi');
  assert.equal(input.parameters.find((parameter) => parameter.name === 'runID').in, 'path');
  const bodySchema = resolveReference(input.requestBody.content['application/json'].schema.$ref);
  assert.ok(bodySchema.required.includes('messageId'));
  assert.ok(findOperation('GET /runtime/tools'));
  assert.ok(findOperation('GET /runtime/runs/{runID}/attempts'));
});

test('nested drama operations retain their registered prefix without advertising a root catalog', () => {
  // The Go router walk and registeredRoute metadata prove route coverage.
  // A literal r.Get("/catalog") inside a subrouter is not /runtime/catalog.
  const prefix = '/runtime/drama-agents/v1';
  for (const suffix of [
    'GET /catalog', 'POST /plans/prepare', 'POST /plans',
    'GET /prepares/{commandID}', 'GET /plans/{planID}',
    'POST /plans/{planID}/handoffs', 'POST /plans/{planID}/reworks/prepare',
    'POST /plans/{planID}/inputs',
  ]) {
    const [method, path] = suffix.split(' ');
    const operation = findOperation(`${method} ${prefix}${path}`);
    assert.ok(operation, suffix);
    assert.equal(operation.registeredRoute, true, suffix);
  }
  assert.equal(findOperation('GET /runtime/catalog'), undefined);
});

test('generated IDs are deterministic, preserve path parameter names, and cannot collide', () => {
  const paths = { '/z': { get: { operationId: 'get.items.by-itemID' } }, '/items/{itemID}': { get: {} }, '/items/by-itemID': { get: {} }, '/a': { get: { operationId: 'duplicate' } }, '/b': { get: { operationId: 'duplicate' } } };
  const first = buildCatalog(fixture(paths));
  const reversed = buildCatalog(fixture(Object.fromEntries(Object.entries(paths).reverse())));
  assert.deepEqual(first, reversed);
  assert.equal(new Set(first.operations.map((operation) => operation.operationId)).size, 5);
  assert.equal(findOperation('GET /z', first).operationId, 'get.items.by-itemID');
  assert.match(findOperation('GET /items/{itemID}', first).operationId, /^get\.items\.by-itemID\.[a-f0-9]+$/);
  assert.equal(findOperation('GET /items/{itemID}', first).parameters[0].name, 'itemID');
});

test('path and operation parameters merge by location/name and missing path variables remain callable', () => {
  const source = fixture({ '/api/v1/items/{id}/{part}': { parameters: [{ $ref: '#/components/parameters/item' }, { name: 'q', in: 'query', required: false }], get: { parameters: [{ name: 'q', in: 'query', required: true, schema: { type: 'integer' } }], requestBody: { $ref: '#/components/requestBodies/body' } } } });
  source.components.parameters = { item: { name: 'id', in: 'path', required: true, schema: { type: 'string', format: 'uuid' } } };
  source.components.requestBodies = { body: { required: true, content: { 'application/json': { schema: { type: 'object' } } } } };
  const operation = buildCatalog(source).operations[0];
  assert.equal(operation.path, '/api/v1/items/{id}/{part}');
  assert.equal(operation.parameters.length, 3);
  assert.equal(operation.parameters.find((parameter) => parameter.name === 'q').required, true);
  assert.equal(operation.parameters.find((parameter) => parameter.name === 'part').required, true);
  assert.equal(operation.requestBody.required, true);
  assert.deepEqual(operation.security, [{ bearerAuth: [] }]);
});

test('response component refs are resolved and route registration is separate from OpenAPI presence', () => {
  const spec = fixture({ '/ghost': { get: { responses: { '200': { $ref: '#/components/responses/Ok' } } } }, '/things/{thingID}': { get: {} } });
  spec.components.responses = { Ok: { description: 'A thing', content: { 'application/json': { schema: { type: 'string' } } } } };
  const source = buildCatalog(spec, { registeredRoutes: [{ method: 'GET', path: '/api/v1/things/{id}' }], routeSupplements: [{ method: 'POST', path: '/new' }] });
  assert.equal(findOperation('GET /ghost', source).registeredRoute, false);
  assert.equal(findOperation('GET /things/{thingID}', source).registeredRoute, true);
  assert.equal(findOperation('GET /ghost', source).responses['200'].description, 'A thing');
  assert.equal(source.info.unregisteredOperationCount, 2);
  assert.equal(source.info.registeredOperationCount, 1);
});

test('schema collection follows transitive and circular local refs without expanding the registry', () => {
  const source = buildCatalog(fixture({ '/nodes': { post: { requestBody: { content: { 'application/json': { schema: { $ref: '#/components/schemas/Node' } } } } } } }, { Node: { type: 'object', properties: { next: { $ref: '#/components/schemas/Node' }, value: { $ref: '#/components/schemas/Value' } } }, Value: { type: 'string' } }));
  const schemas = collectOperationSchemas('post.nodes', source);
  assert.deepEqual(Object.keys(schemas).sort(), ['Node', 'Value']);
  assert.equal(schemas.Node.properties.next.$ref, '#/components/schemas/Node');
  assert.equal(resolveReference('#/components/schemas/Node', source), source.components.schemas.Node);
  assert.equal(resolveReference('https://example.com/schema', source), undefined);
  assert.equal(resolveReference('#/components/schemas/missing', source), undefined);
});

test('metadata search, method/tag filters and limits work without a server', () => {
  const expected = findOperation('GET /runtime/capabilities');
  assert.equal(findOperation(expected.operationId), expected);
  assert.equal(findOperation('get /api/v1/runtime/capabilities'), expected);
  assert.ok(listOperations({ search: 'runtime capabilities', method: 'get' }).includes(expected));
  assert.ok(listOperations({ tag: 'runtime' }).every((operation) => operation.path.startsWith('/api/v1/runtime/')));
  assert.equal(listOperations({ limit: 2 }).length, 2);
  assert.equal(listOperations({ limit: 0 }).length, 0);
  assert.throws(() => listOperations({ limit: -1 }), /non-negative integer/);
  assert.equal(findOperation('missing'), undefined);
  assert.equal(findOperation('GET /missing'), undefined);
});

test('all bundled schema references resolve locally', () => {
  const visited = new Set();
  const walk = (value) => {
    if (!value || typeof value !== 'object' || visited.has(value)) return;
    visited.add(value);
    if (value.$ref?.startsWith('#/')) assert.ok(resolveReference(value.$ref), value.$ref);
    for (const child of Object.values(value)) walk(child);
  };
  walk(operations);
  walk(components);
});

test('two real capabilities routes keep exact identities and rank the requested runtime above incidental prose', () => {
  const runtime = findOperation('GET /runtime/capabilities');
  const animation = findOperation('GET /layer-animations/capabilities');
  assert.ok(runtime?.registeredRoute);
  assert.ok(animation?.registeredRoute);
  assert.notEqual(runtime.operationId, animation.operationId);
  for (const operation of [runtime, animation]) {
    assert.equal(findOperation(operation.operationId), operation);
    assert.equal(findOperation(`${operation.method} ${operation.path}`), operation);
    assert.deepEqual(listOperations({ search: operation.operationId, limit: 1 }), [operation]);
  }
  const results = listOperations({ search: 'runtime capabilities', method: 'GET' });
  assert.equal(results[0], runtime);
  assert.ok(results.includes(animation), 'broad prose search should retain the distinct animation capability');
  assert.deepEqual(listOperations({ search: 'runtime capabilities', method: 'GET', limit: 1 }), [runtime]);
  const reversed = { info: catalogInfo, operations: [...operations].reverse() };
  assert.equal(listOperations({ search: 'runtime capabilities', method: 'GET', limit: 1 }, reversed)[0], runtime);
  assert.equal(findOperation('GET /runtime/capabilities', reversed), runtime);
  assert.equal(findOperation('GET /layer-animations/capabilities', reversed), animation);
});
