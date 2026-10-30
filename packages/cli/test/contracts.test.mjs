import test from 'node:test';
import assert from 'node:assert/strict';
import { prepareOperationRequest, validateOperationRequest, requiresFileOutput } from '../src/contracts.mjs';
import { findOperation } from '../src/catalog.mjs';

const project = 'd8f131b8-b1af-4c39-bb8e-73670916d442';
const rejects = (callback, code = 'contract_violation') => assert.throws(callback, error => error.code === code && error.exitCode === 2);

test('drama defaults validate offline without changing nullable request body values', () => {
  const operation = findOperation('POST /runtime/drama-agents/v1/plans/prepare');
  const body = structuredClone(operation.requestBody.content['application/json'].example);
  for (const field of ['branchId', 'planId', 'candidateArtifactId', 'replaceTaskId', 'reworkReceiptId', 'expectedPlanRevision', 'expectedTaskRevision']) body[field] = null;
  const original = structuredClone(body);
  prepareOperationRequest(operation.operationId, { body });
  assert.deepEqual(body, original);
  body.planId = project;
  rejects(() => prepareOperationRequest(operation.operationId, { body }));
});

test('drama follow-up handoffs require the original offer before any HTTP dispatch', () => {
  const operation = findOperation('POST /runtime/drama-agents/v1/plans/{planID}/handoffs');
  const example = operation.requestBody.content['application/json'].example;
  const options = body => ({ pathParameters: { planID: project }, body });
  prepareOperationRequest(operation.operationId, options({ ...example, offerId: null }));
  for (const action of ['validate', 'accept_for_context', 'reject']) {
    for (const offerId of [undefined, '', null]) {
      const body = { ...example, action };
      if (offerId !== undefined) body.offerId = offerId;
      rejects(() => prepareOperationRequest(operation.operationId, options(body)));
    }
    prepareOperationRequest(operation.operationId, options({ ...example, action, offerId: project }));
  }
});

test('validated operations reject required, unknown and misspelled parameter names before dispatch', () => {
  rejects(() => prepareOperationRequest('get.projects.by-projectID'));
  rejects(() => prepareOperationRequest('get.projects.by-projectID', { pathParameters: { projectID: project }, query: { brachId: project } }));
  rejects(() => prepareOperationRequest('get.projects.by-projectID', { pathParameters: { projectID: 'not-a-uuid' } }));
  const request = prepareOperationRequest('get.projects.by-projectID', { pathParameters: { projectID: project }, query: { branchId: project } });
  assert.equal(request.path, `/api/v1/projects/${project}`);
  assert.equal(request.method, 'GET');
});

test('body schema is enforced without adding defaults or discarding user fields', () => {
  rejects(() => prepareOperationRequest('post.projects'));
  for (const body of [{ name: 'x' }, { name: 'x', kind: 'made-up' }, { name: 'x', kind: 'blank', ignored: true }, { name: 123, kind: 'blank' }]) rejects(() => prepareOperationRequest('post.projects', { body }));
  const body = { name: '测试', kind: 'blank', description: '' };
  const original = structuredClone(body);
  prepareOperationRequest('post.projects', { body, headers: { 'Idempotency-Key': 'stable-request' } });
  assert.deepEqual(body, original);
});

test('request shape and numeric query/path types are validated without changing wire values', () => {
  const options = { pathParameters: { uploadID: project, part: '0' }, query: { sha256: 'abc' }, rawBody: new Blob(['bytes']), contentType: 'application/octet-stream' };
  prepareOperationRequest('put.uploads.by-uploadID.parts.by-part', options);
  assert.equal(options.pathParameters.part, '0');
  rejects(() => prepareOperationRequest('put.uploads.by-uploadID.parts.by-part', { ...options, pathParameters: { uploadID: project, part: '-1' } }));
  rejects(() => prepareOperationRequest('put.uploads.by-uploadID.parts.by-part', { ...options, query: {} }));
  rejects(() => prepareOperationRequest('put.uploads.by-uploadID.parts.by-part', { ...options, rawBody: undefined, body: {} }));
});

test('multipart validates required and duplicate fields while preserving file bytes', async () => {
  rejects(() => prepareOperationRequest('post.projects.import', { form: new FormData() }));
  const form = new FormData(); form.append('file', new Blob(['zip-bytes']), 'test.zip');
  prepareOperationRequest('post.projects.import', { form });
  assert.equal(await form.get('file').text(), 'zip-bytes');
  form.append('file', new Blob(['other']), 'other.zip');
  rejects(() => prepareOperationRequest('post.projects.import', { form }));
});

test('undocumented calls require an explicit raw path and file operations require output before writing', () => {
  const undocumented = { operationId: 'future-undocumented', method: 'POST', path: '/future', schemaStatus: 'undocumented' };
  rejects(() => validateOperationRequest(undocumented), 'schema_unavailable');
  const operation = { operationId: 'file-write', method: 'POST', path: '/file', parameters: [], responses: { 201: { content: { 'application/zip': { schema: { type: 'string', format: 'binary' } } } } } };
  assert.equal(requiresFileOutput(operation), true);
  rejects(() => validateOperationRequest(operation), 'output_required');
  validateOperationRequest(operation, { output: 'new.zip' });
  validateOperationRequest(operation, { dryRun: true });
});

test('multipart binary parts cannot be impersonated by strings and files cannot impersonate text', () => {
  for (const value of ['', 'fake.zip', '@/path/to/file.zip']) {
    const form = new FormData(); form.append('file', value);
    rejects(() => prepareOperationRequest('post.projects.import', { form }));
  }
  const form = new FormData();
  form.append('file', new Blob(['zip']), 'project.zip');
  form.append('name', new Blob(['text']), 'name.txt');
  rejects(() => prepareOperationRequest('post.projects.import', { form }));
  for (const name of ['unexpected', 'orafoBinary', 'orafoNonBinary']) {
    const forged = new FormData(); forged.append('file', new Blob(['zip']), 'project.zip'); forged.append(name, 'fake-field');
    rejects(() => prepareOperationRequest('post.projects.import', { form: forged }));
  }
  rejects(() => validateOperationRequest({ parameters: [], requestBody: { content: {} } }, { form: {} }));
  rejects(() => validateOperationRequest({ parameters: [] }, { form: null }));
  for (const fieldSchema of [{ type: 'object', additionalProperties: false }, {}]) {
    const operation = { parameters: [], requestBody: { content: { 'multipart/form-data': { schema: { type: 'object', properties: { metadata: fieldSchema }, additionalProperties: false } } } } };
    const forged = new FormData(); forged.append('metadata', new Blob(['{}']), 'metadata.json');
    rejects(() => validateOperationRequest(operation, { form: forged }));
  }
});

test('multipart oneOf preserves normal asset and mask upload branches with actual file proof', async () => {
  const ordinary = new FormData();
  ordinary.append('file', new Blob(['image']), 'image.png');
  ordinary.append('entityId', project);
  ordinary.append('branchId', project);
  prepareOperationRequest('post.projects.by-projectID.assets', { pathParameters: { projectID: project }, form: ordinary });
  const mask = new FormData();
  mask.append('file', new Blob(['mask']), 'mask.png');
  mask.append('purpose', 'mask');
  mask.append('sourceAssetId', project);
  prepareOperationRequest('post.projects.by-projectID.assets', { pathParameters: { projectID: project }, form: mask });
  assert.equal(await mask.get('file').text(), 'mask');
  for (const [field, value] of [['file', 'fake-file'], ['purpose', new Blob(['mask'])], ['sourceAssetId', new Blob([project])]]) {
    const forged = new FormData();
    for (const [name, item] of mask) forged.append(name, name === field ? value : item);
    rejects(() => prepareOperationRequest('post.projects.by-projectID.assets', { pathParameters: { projectID: project }, form: forged }));
  }
  mask.append('entityId', project);
  rejects(() => prepareOperationRequest('post.projects.by-projectID.assets', { pathParameters: { projectID: project }, form: mask }));
});

test('binary validation follows local refs and union branches rather than guessing part names', () => {
  const schema = {
    $defs: { bytes: { type: 'string', format: 'binary' }, label: { type: 'string', minLength: 1 } },
    oneOf: [
      { type: 'object', properties: { attachment: { $ref: '#/$defs/bytes' }, mode: { const: 'file' } }, required: ['attachment', 'mode'], additionalProperties: false },
      { type: 'object', properties: { attachment: { $ref: '#/$defs/label' }, mode: { const: 'text' } }, required: ['attachment', 'mode'], additionalProperties: false },
    ],
  };
  const operation = { parameters: [], requestBody: { required: true, content: { 'multipart/form-data': { schema } } } };
  for (const [mode, attachment, valid] of [['file', new Blob(['binary']), true], ['file', 'fake', false], ['text', 'label', true], ['text', new Blob(['fake-label']), false]]) {
    const form = new FormData(); form.append('mode', mode); form.append('attachment', attachment);
    if (valid) validateOperationRequest(operation, { form }); else rejects(() => validateOperationRequest(operation, { form }));
  }
});

test('raw binary validates byte containers through refs without reading or mutating payloads', async () => {
  const schema = { $defs: { payload: { type: 'string', format: 'binary' } }, $ref: '#/$defs/payload' };
  const operation = { parameters: [], requestBody: { required: true, content: { 'application/octet-stream': { schema } } } };
  const blob = new Blob(['exact bytes']);
  for (const rawBody of [blob, new Uint8Array([0, 255]), new ArrayBuffer(8), Buffer.from('bytes')]) validateOperationRequest(operation, { rawBody });
  for (const rawBody of ['fake-file', {}, 123]) rejects(() => validateOperationRequest(operation, { rawBody }));
  assert.equal(await blob.text(), 'exact bytes');
  const text = { parameters: [], requestBody: { content: { 'text/plain': { schema: { type: 'string' } } } } };
  validateOperationRequest(text, { rawBody: 'exact text', contentType: 'text/plain' });
  rejects(() => validateOperationRequest(text, { rawBody: blob, contentType: 'text/plain' }));
  const json = { parameters: [], requestBody: { content: { 'application/json': { schema: { type: 'object', additionalProperties: false } } } } };
  rejects(() => validateOperationRequest(json, { rawBody: blob, contentType: 'application/json' }));
});

test('nested oneOf and referenced run schemas validate a real envelope and reject forged fields', () => {
  const operation = { operationId: 'recursive', method: 'POST', path: '/test', parameters: [], requestBody: { required: true, content: { 'application/json': { schema: { $ref: '#/components/schemas/RuntimeInput' } } } } };
  rejects(() => validateOperationRequest(operation, { body: { messageId: 'x' } }));
  assert.equal(Object.hasOwn(operation.requestBody.content['application/json'].schema, '$ref'), true);
});

test('ordinary run defaults follow Go admission while protected and context-policy envelopes stay closed', () => {
  const body = { id: project, projectId: project, branchId: project, targetObjectId: project, goal: 'A blue cup', modality: 'image', mode: 'delegate', size: '1024x1024', budget: { maxSteps: 1, maxImages: 1 } };
  prepareOperationRequest('post.runtime.runs', { body });
  prepareOperationRequest('post.runtime.runs', { body: { projectId: project, goal: 'Draft an idea' } });
  rejects(() => prepareOperationRequest('post.runtime.runs', { body: { goal: 'Missing project' } }));
  rejects(() => prepareOperationRequest('post.runtime.runs', { body: { projectId: project, goal: 'x', admissionVersion: 1, imageEdit: {} } }));
  rejects(() => prepareOperationRequest('post.runtime.runs', { body: { projectId: project, goal: 'x', contextPolicy: {} } }));
});

test('UTF-8 byte bounds validate JSON, multipart and raw text without rewriting values', () => {
  const password = { type: 'string', minLength: 1, maxLength: 72, 'x-orafo-min-utf8-bytes': 10, 'x-orafo-max-utf8-bytes': 72 };
  const object = { type: 'object', properties: { password }, required: ['password'], additionalProperties: false };
  const operation = (type, schema) => ({ parameters: [], requestBody: { required: true, content: { [type]: { schema } } } });
  const cases = [
    ['ascii-nine', 'a'.repeat(9), false], ['ascii-ten', 'a'.repeat(10), true],
    ['ascii-72', 'a'.repeat(72), true], ['ascii-73', 'a'.repeat(73), false],
    ['chinese-nine-bytes', '密'.repeat(3), false], ['chinese-twelve-bytes', '密'.repeat(4), true],
    ['chinese-72-bytes', '密'.repeat(24), true], ['chinese-75-bytes', '密'.repeat(25), false],
    ['emoji-eight-bytes', '🔑'.repeat(2), false], ['emoji-ten-bytes', '🔑'.repeat(2) + 'aa', true],
    ['emoji-72-bytes', '🔑'.repeat(18), true], ['emoji-73-bytes', '🔑'.repeat(18) + 'a', false],
    ['decomposed-72-bytes', 'e\u0301'.repeat(24), true], ['empty', '', false],
  ];
  for (const [label, value, valid] of cases) {
    const body = Object.freeze({ password: value }), form = new FormData(); form.append('password', value);
    for (const [media, schema, options] of [
      ['application/json', object, { body }],
      ['multipart/form-data', object, { form }],
      ['text/plain', password, { rawBody: value, contentType: 'text/plain' }],
    ]) {
      const run = () => validateOperationRequest(operation(media, schema), options);
      if (valid) assert.doesNotThrow(run, `${media}: ${label}`);
      else rejects(run);
    }
    assert.equal(body.password, value); assert.equal(form.get('password'), value);
  }
});

test('UTF-8 byte keywords reject malformed limits and do not expose rejected data', () => {
  const operation = schema => ({ parameters: [], requestBody: { required: true, content: { 'application/json': { schema } } } });
  for (const keyword of ['x-orafo-min-utf8-bytes', 'x-orafo-max-utf8-bytes']) {
    for (const limit of [-1, 1.5, '10', 2 * 1024 * 1024 + 1]) rejects(() => validateOperationRequest(operation({ type: 'string', [keyword]: limit }), { body: 'fixture' }), 'schema_unavailable');
  }
  const secret = '🔑'.repeat(19);
  assert.throws(() => validateOperationRequest(operation({ type: 'string', 'x-orafo-max-utf8-bytes': 72 }), { body: secret }), error => {
    assert.equal(error.code, 'contract_violation');
    assert.equal(error.details.issues[0].keyword, 'x-orafo-max-utf8-bytes');
    assert.equal(JSON.stringify(error.details).includes(secret), false);
    return true;
  });
  validateOperationRequest(operation({ type: 'object', properties: { password: { type: 'boolean', const: true } }, required: ['password'], additionalProperties: false }), { body: { password: true } });
});
