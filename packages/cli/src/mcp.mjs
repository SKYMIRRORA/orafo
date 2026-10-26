import { openAsBlob } from 'node:fs';
import { stat } from 'node:fs/promises';
import { CliError, createMultipart, redact, sanitize } from './client.mjs';
import { listOperations, findOperation, collectOperationSchemas, schemaRegistry, catalogInfo } from './catalog.mjs';
import { CLI_VERSION } from './version.mjs';
import { prepareOperationRequest } from './contracts.mjs';
import { validateJSONValue } from './input.mjs';
import { booleanOptions, commandDefinitions, validateCommand } from './commands.mjs';
import { createWorkflowClient, executeCreativeWorkflow } from './workflow-client.mjs';

const PROTOCOLS = ['2025-11-25', '2025-06-18'];
const METHODS = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS'];
const object = (properties, required = []) => ({ type: 'object', properties, required, additionalProperties: false });
const record = value => value !== null && typeof value === 'object' && !Array.isArray(value);
const pathSchema = { type: 'string', minLength: 1, description: 'API-relative path such as /runtime/runs. No origin, query string, fragment or traversal.' };
const querySchema = { type: 'object', additionalProperties: { anyOf: [{ type: ['string', 'number', 'boolean', 'null'] }, { type: 'array', items: { type: ['string', 'number', 'boolean', 'null'] } }] } };
const headersSchema = { type: 'object', additionalProperties: { type: 'string' }, description: 'Operation headers; platform authentication and transport headers remain managed by the client.' };
const outputSchema = { type: 'string', minLength: 1, description: 'New local destination on the MCP server machine. Parent must exist; existing files and links are never overwritten. Binary bytes are streamed to this file, not returned over JSON-RPC.' };
const transferSchema = {
  form: { type: 'array', maxItems: 128, items: { type: 'string', pattern: '^[^=]+=.*$' }, description: 'Multipart text fields as name=value. Choose body, multipart form/files, or bodyFile.' },
  files: { type: 'array', maxItems: 128, items: { type: 'string', pattern: '^[^=]+=.+$' }, description: 'Multipart regular files as field=@local-path on the MCP server machine. Same syntax as CLI --file.' },
  bodyFile: { type: 'string', minLength: 1, description: 'Regular local file for exact binary request bytes, such as an upload chunk. This reads a file on the MCP server machine; do not use it for a JSON body.' },
  contentType: { type: 'string', minLength: 1, description: 'Media type for bodyFile; defaults to application/octet-stream.' },
  output: outputSchema,
  dryRun: { type: 'boolean', description: 'Validate and preview without HTTP dispatch or output-file creation. Local input files are inspected.' },
};
const transferKeys = Object.keys(transferSchema);
const workflowFamilies = new Set(['projects', 'entities', 'runtime', 'generate', 'candidates', 'commands']);
const jsonWorkflowOptions = new Set(['data', 'properties', 'payload', 'scope', 'expected-revisions', 'budget', 'reference-inputs', 'reference-asset-ids', 'image-edit']);
const arrayWorkflowOptions = new Set(['reference-inputs', 'reference-asset-ids']);
const numericWorkflowOptions = new Set(['x', 'y', 'after', 'limit', 'expected-plan-revision', 'duration', 'duration-seconds', 'max-steps', 'max-images', 'max-audio', 'max-videos', 'max-output-tokens', 'max-duration-seconds', 'wait-timeout', 'poll-interval']);
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const workflowDefinitions = () => commandDefinitions.filter(item => workflowFamilies.has(item.command.split(' ')[0]) && item.mutation !== 'dynamic');
const workflowInput = writing => object({
  command: { type: 'string', enum: workflowDefinitions().filter(item => (item.mutation === true) === writing).map(item => item.command), description: 'An exact command name from orafo_workflows for this read/write tool, without shell syntax or flags.' },
  arguments: { type: 'array', maxItems: 64, items: { type: 'string' }, description: 'Positional values only, such as the original Run ID. No command line or shell is executed.' },
  options: { type: 'object', description: 'Only options listed for this command. Use boolean/number values for their declared types and actual JSON objects/arrays for JSON options; @file and stdin indirection are forbidden.' },
}, ['command']);

export const mcpTools = [
  {
    name: 'orafo_operations',
    description: 'Discover the bundled ORAFO API catalog offline. Page with offset; inspect schemaStatus and the operation schema before invoking. Catalog presence is not proof of live availability, account permission, configured providers or generation credit enforcement.',
    inputSchema: object({ search: { type: 'string' }, method: { type: 'string', enum: METHODS }, tag: { type: 'string', minLength: 1 }, limit: { type: 'integer', minimum: 1, maximum: 200, default: 50 }, offset: { type: 'integer', minimum: 0, default: 0 } }),
    annotations: { readOnlyHint: true, idempotentHint: true, openWorldHint: false },
  },
  {
    name: 'orafo_operation_schema',
    description: 'Read one offline operation. Prefer compact or references view for discovery, then orafo_schema for individual definitions. The default full view preserves the operation and transitive schema registry. Security metadata describes the contract, not current account permission.',
    inputSchema: object({ operationId: { type: 'string', minLength: 1 }, view: { type: 'string', enum: ['full', 'compact', 'references'], default: 'full' } }, ['operationId']),
    annotations: { readOnlyHint: true, idempotentHint: true, openWorldHint: false },
  },
  {
    name: 'orafo_read',
    description: 'Read ORAFO JSON with GET without writing local files. Uses the configured platform account and server access checks. For binary downloads use orafo_call with output; that tool declares local file writes.',
    inputSchema: object({ path: pathSchema, query: querySchema, headers: headersSchema, dryRun: transferSchema.dryRun }, ['path']),
    annotations: { readOnlyHint: true, idempotentHint: true, openWorldHint: false },
  },
  {
    name: 'orafo_call',
    description: 'Execute any bundled operation after validating its path, query and JSON/multipart/binary body. Prefer this to raw requests. Can delete data and start paid generation. Files and output paths refer to the MCP server machine; output streams binary downloads without putting bytes in JSON-RPC. dryRun previews without dispatch. Preserve original IDs after uncertain writes.',
    inputSchema: object({ operationId: { type: 'string', minLength: 1 }, pathParameters: { type: 'object', additionalProperties: { type: 'string' } }, query: querySchema, headers: headersSchema, body: { description: 'JSON request body matching the operation schema.' }, ...transferSchema }, ['operationId']),
    annotations: { readOnlyHint: false, destructiveHint: true, idempotentHint: false, openWorldHint: true },
  },
  {
    name: 'orafo_request',
    description: 'Execute an explicit raw HTTP API request using the configured account, including multipart/binary uploads and streamed downloads. Prefer orafo_call for bundled schema validation. Can change projects, delete data and start paid generation. Preserve project/branch scope, reviewed revisions and stable caller IDs. Query the original ID after uncertain writes; never repeat with a new ID. Generated media remains a candidate until adopted. Cancellation only stops HTTP waiting. Local file paths refer to the MCP server machine.',
    inputSchema: object({ method: { type: 'string', enum: METHODS }, path: pathSchema, body: { description: 'JSON request body.' }, query: querySchema, headers: headersSchema, ...transferSchema }, ['method', 'path']),
    annotations: { readOnlyHint: false, destructiveHint: true, idempotentHint: false, openWorldHint: true },
  },
  {
    name: 'orafo_schema',
    description: 'Read one exact bundled schema by name without HTTP. Use the schema references returned by orafo_operation_schema compact/references; referenced definitions remain separate.',
    inputSchema: object({ name: { type: 'string', minLength: 1 } }, ['name']),
    annotations: { readOnlyHint: true, idempotentHint: true, openWorldHint: false },
  },
  {
    name: 'orafo_workflows',
    description: 'Discover shared CLI/MCP creative commands offline, including exact options, read/write classification and required stable caller IDs. A listed command does not prove live capability, access or approval. Generation returns candidates; adoption remains a separate explicit write.',
    inputSchema: object({ search: { type: 'string' }, mode: { type: 'string', enum: ['read', 'write'] }, limit: { type: 'integer', minimum: 1, maximum: 200, default: 50 }, offset: { type: 'integer', minimum: 0, default: 0 } }),
    annotations: { readOnlyHint: true, idempotentHint: true, openWorldHint: false },
  },
  {
    name: 'orafo_workflow_read',
    description: 'Execute an existing read-only creative workflow with the same scope checks as the CLI. Includes project/entity/candidate reads, original Run status/events/receipts and bounded GET-only waiting. Generation preparation may POST a price preview but never submits generation. Cancellation stops this call only; it does not cancel a platform Run.',
    inputSchema: workflowInput(false),
    annotations: { readOnlyHint: true, idempotentHint: true, openWorldHint: false },
  },
  {
    name: 'orafo_workflow_write',
    description: 'Execute an existing mutating CLI workflow with contract, scope, revision and capability checks. Can start paid generation, edit projects, adopt candidates or cancel original Runs. Requires explicit stable run/message/command/operation IDs; command writes also require a stable correlation ID, and entity creation requires its entity ID. Never retries writes or automatically adopts generated candidates. dry-run may read live prerequisites but does not dispatch the business mutation.',
    inputSchema: workflowInput(true),
    annotations: { readOnlyHint: false, destructiveHint: true, idempotentHint: false, openWorldHint: true },
  },
];

class RpcError extends Error {
  constructor(code, message) { super(message); this.code = code; }
}

function toolResult(value, isError = false) {
  const structuredContent = record(value) ? value : { value: value ?? null };
  return { content: [{ type: 'text', text: JSON.stringify(structuredContent) }], structuredContent, ...(isError ? { isError: true } : {}) };
}

function validateArgs(args, keys) {
  if (!record(args) || Object.keys(args).some(key => !keys.includes(key))) throw new CliError('invalid_argument', 'Tool arguments must be an object containing only the documented fields.');
}

function publicError(error) {
  if (!(error instanceof CliError)) return { code: 'internal_error', message: 'The ORAFO operation could not be completed.' };
  return redact(Object.fromEntries(Object.entries({ code: error.code, message: error.message, exitCode: error.exitCode, status: error.status, requestId: error.requestId, currentRevision: error.currentRevision, details: error.details, outcome: error.outcome }).filter(([, value]) => value !== undefined)));
}

function workflowIdentity(command) {
  if (command === 'projects create') return [{ name: 'operationId', sources: ['options.operation-id'] }];
  if (command.startsWith('generate ') && command !== 'generate prepare' || command === 'runtime run') return [{ name: 'runId', sources: ['options.run-id', 'options.id', 'options.data.id'] }];
  if (['runtime input', 'runtime cancel'].includes(command)) return [{ name: 'messageId', sources: ['options.message-id', 'options.data.messageId'] }];
  if (['entities create', 'entities update', 'candidates select', 'candidates clear', 'commands send'].includes(command)) {
    const envelope = command === 'commands send';
    return [
      { name: 'commandId', sources: ['options.command-id', ...(envelope ? ['options.data.commandId'] : [])] },
      { name: 'correlationId', sources: ['options.correlation-id', ...(envelope ? ['options.data.correlationId'] : [])] },
      ...(command === 'entities create' ? [{ name: 'entityId', sources: ['options.entity', 'options.entity-id', 'options.target', 'options.target-object-id', 'options.id', 'options.data.id'] }] : []),
    ];
  }
  return [];
}

function workflowOptionType(name) {
  return jsonWorkflowOptions.has(name) ? arrayWorkflowOptions.has(name) ? 'array' : 'object' : booleanOptions.has(name) ? 'boolean' : numericWorkflowOptions.has(name) ? 'number' : 'string';
}

function workflowDefinition(item) {
  return { command: item.command, tool: item.mutation === true ? 'orafo_workflow_write' : 'orafo_workflow_read', mutation: item.mutation === true, positional: item.positional, options: item.options.map(name => ({ name, type: workflowOptionType(name) })), requiredIdentity: item.mutation === true ? workflowIdentity(item.command) : [] };
}

function pageArguments(args) {
  const { search, limit = 50, offset = 0 } = args;
  if (search !== undefined && typeof search !== 'string' || !Number.isSafeInteger(limit) || limit < 1 || limit > 200 || !Number.isSafeInteger(offset) || offset < 0) throw new CliError('invalid_argument', 'Use an optional search string, integer limit between 1 and 200 and non-negative integer offset.');
  return { search, limit, offset };
}

function validateWorkflow(args, writing) {
  validateArgs(args, ['command', 'arguments', 'options']);
  if (typeof args.command !== 'string') throw new CliError('invalid_argument', 'Supply one exact creative command from orafo_workflows.');
  const definition = workflowDefinitions().find(item => item.command === args.command);
  if (!definition) throw new CliError('invalid_argument', 'Only commands listed by orafo_workflows are accepted; auth, raw API, shell and MCP commands are not workflows.');
  if ((definition.mutation === true) !== writing) throw new CliError('workflow_mode_mismatch', `Use ${definition.mutation === true ? 'orafo_workflow_write' : 'orafo_workflow_read'} for this command.`);
  const positional = args.arguments ?? [];
  const options = args.options ?? {};
  if (!Array.isArray(positional) || positional.length > 64 || positional.some(value => typeof value !== 'string') || !record(options)) throw new CliError('invalid_argument', 'Workflow arguments must be strings and options must be a JSON object.');
  for (const [name, value] of Object.entries(options)) {
    if (!definition.options.includes(name)) throw new CliError('invalid_argument', `Option ${name} does not apply to ${definition.command}; global process and authentication flags are not accepted.`);
    const expected = workflowOptionType(name);
    if (expected === 'object' ? !record(value) : expected === 'array' ? !Array.isArray(value) : typeof value !== expected || expected === 'number' && !Number.isFinite(value)) throw new CliError('invalid_argument', `Option ${name} must be a JSON ${expected}; file and stdin indirection are forbidden.`);
  }
  const command = [...definition.command.split(' '), ...positional];
  validateCommand(command, options);
  if (writing) for (const identity of workflowIdentity(definition.command)) {
    // Resolve options.data.id without accepting files, stdin or generated UUIDs.
    const resolved = identity.sources.map(source => source.split('.').slice(1).reduce((value, key) => value?.[key], options)).filter(value => value !== undefined);
    if (!resolved.length || resolved.some(value => typeof value !== 'string' || !uuid.test(value)) || resolved.some(value => value !== resolved[0])) throw new CliError('stable_identity_required', `Supply one consistent explicit UUID for ${identity.name} before any workflow HTTP request.`, { exitCode: 2, details: { identity: identity.name, sources: identity.sources } });
  }
  return { command, options };
}

async function callWorkflow(client, args, signal, writing) {
  const { command, options } = validateWorkflow(args, writing);
  try {
    const result = await executeCreativeWorkflow(command, { client: createWorkflowClient(client, { dryRun: options['dry-run'] ?? false, signal }), options, signal, readJSON: async value => { validateJSONValue(value); return value; } });
    if (!result.handled) throw new CliError('invalid_argument', 'The creative workflow is not implemented.');
    return publicResult(client, result.data, '', args);
  } catch (error) {
    if (!(error instanceof CliError) && typeof error?.code === 'string' && [1, 2, 3].includes(error.exitCode)) throw new CliError(error.code, error.message, { exitCode: error.exitCode, status: error.status, requestId: error.requestId, currentRevision: error.currentRevision, details: error.details, outcome: error.outcome });
    throw error;
  }
}

function requestSecrets(args) {
  const secrets = [];
  const visit = value => {
    if (!record(value) && !Array.isArray(value)) return;
    for (const [key, item] of Object.entries(value)) {
      if (/^(?:password|csrf[-_]?token|cookie|authorization|x-billing-signature|(?:x[-_])?api[-_]?key|api[-_]?token|access[-_]?token|refresh[-_]?token|client[-_]?secret)$/i.test(key) && typeof item === 'string') secrets.push(item);
      else if (item && typeof item === 'object') visit(item);
    }
  };
  visit(args);
  for (const item of Array.isArray(args.form) ? args.form.filter(item => typeof item === 'string') : []) {
    const at = item.indexOf('=');
    visit({ [item.slice(0, at)]: item.slice(at + 1) });
  }
  return secrets;
}

function publicResult(client, value, path, args = {}) {
  return sanitize(typeof client.sanitizeResult === 'function' ? client.sanitizeResult(value, path) : redact(value), requestSecrets(args));
}

async function requestOptions(args, signal) {
  if (args.query !== undefined && (!record(args.query) || Object.values(args.query).some(value => (Array.isArray(value) ? value : [value]).some(item => item !== null && !['string', 'number', 'boolean'].includes(typeof item))))) throw new CliError('invalid_argument', 'Query values must be scalar JSON values or arrays of scalar values.');
  if (args.headers !== undefined && (!record(args.headers) || Object.values(args.headers).some(value => typeof value !== 'string'))) throw new CliError('invalid_argument', 'Headers must contain string values.');
  if (args.headers && new Set(Object.keys(args.headers).map(name => name.toLowerCase())).size !== Object.keys(args.headers).length) throw new CliError('invalid_argument', 'Each header may be supplied only once, regardless of case.');
  for (const key of ['output', 'bodyFile', 'contentType']) if (args[key] !== undefined && (typeof args[key] !== 'string' || !args[key].trim())) throw new CliError('invalid_argument', `${key} must be a non-empty string.`);
  if (args.dryRun !== undefined && typeof args.dryRun !== 'boolean') throw new CliError('invalid_argument', 'dryRun must be a boolean.');
  for (const key of ['form', 'files']) if (args[key] !== undefined && (!Array.isArray(args[key]) || args[key].length > 128 || args[key].some(item => typeof item !== 'string'))) throw new CliError('invalid_argument', `${key} must contain at most 128 name=value strings.`);
  const multipart = args.form !== undefined || args.files !== undefined;
  if ([args.body !== undefined, multipart, args.bodyFile !== undefined].filter(Boolean).length > 1) throw new CliError('invalid_body', 'Choose JSON body, multipart form/files, or bodyFile.');
  if (args.contentType !== undefined && args.bodyFile === undefined) throw new CliError('invalid_argument', 'contentType requires bodyFile.');
  let rawBody;
  if (args.bodyFile !== undefined) {
    try {
      if (!(await stat(args.bodyFile)).isFile()) throw new Error('not a regular file');
      rawBody = await openAsBlob(args.bodyFile);
    } catch { throw new CliError('invalid_body', 'bodyFile must name a readable regular local file.'); }
  }
  return { body: args.body, query: args.query, headers: args.headers, output: args.output, dryRun: args.dryRun ?? false, rawBody, contentType: args.contentType, form: multipart ? await createMultipart(args.form, args.files) : undefined, signal };
}

async function callTool(client, name, args, signal) {
  validateJSONValue(args);
  switch (name) {
    case 'orafo_operations': {
      validateArgs(args, ['search', 'method', 'tag', 'limit', 'offset']);
      const { search, limit, offset } = pageArguments(args);
      const { method, tag } = args;
      if (method !== undefined && !METHODS.includes(method) || tag !== undefined && (typeof tag !== 'string' || !tag.trim())) throw new CliError('invalid_argument', 'Use a supported HTTP method and a non-empty exact operation tag.');
      const matches = listOperations({ search, method, tag });
      const operations = matches.slice(offset, offset + limit).map(({ operationId, method: verb, path, summary, description, tags, source, schemaStatus = 'openapi', registeredRoute }) => ({ operationId, method: verb, path, summary, description, tags, source, schemaStatus, registeredRoute }));
      const nextOffset = offset + operations.length < matches.length ? offset + operations.length : null;
      return toolResult({ operations, total: matches.length, limit, offset, nextOffset, truncated: nextOffset !== null, availability: 'offline-catalog-only' });
    }
    case 'orafo_operation_schema': {
      validateArgs(args, ['operationId', 'view']);
      if (typeof args.operationId !== 'string' || !args.operationId.trim()) throw new CliError('invalid_argument', 'operationId is required.');
      if (args.view !== undefined && !['full', 'compact', 'references'].includes(args.view)) throw new CliError('invalid_argument', 'Use full, compact or references view.');
      const operation = findOperation(args.operationId);
      if (!operation) throw new CliError('operation_not_found', 'No operation matches this ID. Search with orafo_operations.');
      const schemas = collectOperationSchemas(operation);
      if (args.view === undefined || args.view === 'full') return toolResult({ operation, schemas, availability: 'offline-catalog-only' });
      const references = Object.keys(schemas).sort().map(name => ({ name, reference: `#/components/schemas/${name.replaceAll('~', '~0').replaceAll('/', '~1')}` }));
      const summary = Object.fromEntries(['operationId', 'method', 'path', 'summary', 'description', 'tags', 'security', 'schemaStatus', 'registeredRoute'].filter(key => operation[key] !== undefined).map(key => [key, operation[key]]));
      if (args.view === 'compact') Object.assign(summary, {
        parameters: operation.parameters ?? [],
        requestBody: { required: operation.requestBody?.required ?? false, contentTypes: Object.keys(operation.requestBody?.content ?? {}) },
        responses: Object.entries(operation.responses ?? {}).map(([status, response]) => ({ status, description: response.description, contentTypes: Object.keys(response.content ?? {}) })),
      });
      return toolResult({ operation: args.view === 'references' ? { operationId: operation.operationId } : summary, references, catalogSourceSHA256: catalogInfo.sourceSha256, availability: 'offline-catalog-only' });
    }
    case 'orafo_schema': {
      validateArgs(args, ['name']);
      if (typeof args.name !== 'string' || !args.name.trim()) throw new CliError('invalid_argument', 'An exact schema name is required.');
      if (!Object.hasOwn(schemaRegistry, args.name)) throw new CliError('schema_not_found', 'No schema matches this name. Use orafo_operation_schema references view.');
      return toolResult({ name: args.name, schema: schemaRegistry[args.name], catalogSourceSHA256: catalogInfo.sourceSha256, availability: 'offline-catalog-only' });
    }
    case 'orafo_workflows': {
      validateArgs(args, ['search', 'mode', 'limit', 'offset']);
      const { search, limit, offset } = pageArguments(args);
      if (args.mode !== undefined && !['read', 'write'].includes(args.mode)) throw new CliError('invalid_argument', 'Workflow mode must be read or write.');
      const words = (search ?? '').trim().toLowerCase().split(/\s+/).filter(Boolean);
      const matches = workflowDefinitions().filter(item => (!args.mode || (item.mutation === true ? 'write' : 'read') === args.mode) && words.every(word => item.command.toLowerCase().includes(word)));
      const commands = matches.slice(offset, offset + limit).map(workflowDefinition);
      const nextOffset = offset + commands.length < matches.length ? offset + commands.length : null;
      return toolResult({ commands, total: matches.length, limit, offset, nextOffset, availability: 'offline-command-catalog-only', rules: ['Read tools never dispatch a creative write; generation preparation can compute an existing quote preview.', 'Generation creates candidates; adoption is a separate authorized write.', 'Keep original caller IDs and the original request after unknown outcomes; no automatic retry.'] });
    }
    case 'orafo_workflow_read':
    case 'orafo_workflow_write':
      return toolResult(await callWorkflow(client, args, signal, name === 'orafo_workflow_write'));
    case 'orafo_read':
    case 'orafo_request': {
      const reading = name === 'orafo_read';
      validateArgs(args, reading ? ['path', 'query', 'headers', 'dryRun'] : ['method', 'path', 'body', 'query', 'headers', ...transferKeys]);
      const method = reading ? 'GET' : args.method;
      if (!METHODS.includes(method) || typeof args.path !== 'string' || !args.path.length) throw new CliError('invalid_argument', 'A supported uppercase HTTP method and API path are required.');
      return toolResult(publicResult(client, await client.request(method, args.path, await requestOptions(args, signal)), args.path, args));
    }
    case 'orafo_call': {
      validateArgs(args, ['operationId', 'pathParameters', 'query', 'headers', 'body', ...transferKeys]);
      if (typeof args.operationId !== 'string' || !args.operationId.trim() || args.pathParameters !== undefined && (!record(args.pathParameters) || Object.values(args.pathParameters).some(value => typeof value !== 'string')) || args.headers !== undefined && (!record(args.headers) || Object.values(args.headers).some(value => typeof value !== 'string')) || args.query !== undefined && !record(args.query)) throw new CliError('invalid_argument', 'Supply an operationId, string path parameters and headers, and a query object.');
      const options = await requestOptions(args, signal);
      const { method, path } = prepareOperationRequest(args.operationId, { ...options, pathParameters: args.pathParameters });
      return toolResult(publicResult(client, await client.request(method, path, options), path, args));
    }
    default: throw new RpcError(-32602, 'Unknown tool.');
  }
}

// A fixed-size byte buffer prevents an incomplete frame from growing without
// limit. Discard the entire oversized line, including its trailing JSON suffix.
async function* frames(input, maximum) {
  const storage = Buffer.allocUnsafe(maximum);
  const decoder = new TextDecoder('utf-8', { fatal: true });
  let length = 0;
  let oversized = false;
  const finish = () => {
    let value;
    try { value = oversized ? { error: -32600 } : { line: decoder.decode(storage.subarray(0, length)) }; }
    catch { value = { error: -32700 }; }
    length = 0;
    oversized = false;
    return value;
  };
  for await (const raw of input) {
    const bytes = Buffer.isBuffer(raw) ? raw : Buffer.from(raw);
    let start = 0;
    while (start < bytes.length) {
      const end = bytes.indexOf(10, start);
      const stop = end === -1 ? bytes.length : end;
      if (!oversized) {
        const part = bytes.subarray(start, stop);
        if (length + part.length > maximum) oversized = true;
        else { part.copy(storage, length); length += part.length; }
      }
      if (end === -1) break;
      yield finish();
      start = end + 1;
    }
  }
  if (length || oversized) yield finish();
}

// Keep HTTP calls independent so ping/cancellation remain responsive. Reject
// excess calls before sending HTTP instead of retaining a queue of paid writes.
export async function serveMcp({ client, input = process.stdin, output = process.stdout, maxConcurrent = 8, maxMessageBytes = 1_048_576 } = {}) {
  if (!client || typeof client.request !== 'function') throw new CliError('client_required', 'An ORAFO API client is required.');
  if (!Number.isSafeInteger(maxConcurrent) || maxConcurrent < 1 || maxConcurrent > 128 || !Number.isSafeInteger(maxMessageBytes) || maxMessageBytes < 256 || maxMessageBytes > 16_777_216) throw new CliError('invalid_argument', 'Invalid MCP concurrency or message byte limit.');
  let phase = 'new';
  let fatal;
  const pending = new Map();
  let writes = Promise.resolve();
  const fail = error => {
    fatal ??= error;
    for (const task of pending.values()) task.controller.abort();
    input.destroy?.(error);
  };
  const write = message => {
    const next = writes.then(() => new Promise((resolve, reject) => output.write(JSON.stringify(message) + '\n', error => error ? reject(error) : resolve())));
    writes = next.catch(fail);
    return next;
  };
  const outputError = error => fail(error);
  output.on('error', outputError);
  const rpcError = (id, code, message) => write({ jsonrpc: '2.0', id, error: { code, message } });
  try {
    for await (const frame of frames(input, maxMessageBytes)) {
      if (fatal) break;
      if (frame.error) { await rpcError(null, frame.error, frame.error === -32700 ? 'Parse error.' : 'Message exceeds the configured byte limit.'); continue; }
      if (!frame.line.trim()) continue;
      let request;
      try { request = JSON.parse(frame.line); }
      catch { await rpcError(null, -32700, 'Parse error.'); continue; }
      if (record(request) && request.jsonrpc === '2.0' && !Object.hasOwn(request, 'method') && (Object.hasOwn(request, 'result') || Object.hasOwn(request, 'error'))) continue;
      const hasId = record(request) && Object.hasOwn(request, 'id');
      const validId = hasId && (typeof request.id === 'string' || Number.isSafeInteger(request.id));
      if (!record(request) || request.jsonrpc !== '2.0' || typeof request.method !== 'string' || hasId && !validId || request.params !== undefined && !record(request.params)) {
        // Malformed notifications are still fire-and-forget.
        if (!record(request) || hasId || typeof request.method !== 'string') await rpcError(validId ? request.id : null, -32600, 'Invalid request.');
        continue;
      }
      if (!hasId) {
        if (request.method === 'notifications/initialized' && phase === 'initializing') phase = 'ready';
        if (request.method === 'notifications/cancelled') {
          const task = pending.get(request.params?.requestId);
          if (task) { task.cancelled = true; task.controller.abort(); }
        }
        continue;
      }
      if (pending.has(request.id)) { await rpcError(request.id, -32600, 'Request ID is already in use.'); continue; }
      try {
        if (request.method === 'initialize') {
          if (phase !== 'new') throw new RpcError(-32600, 'Already initialized.');
          const params = request.params;
          if (!params || typeof params.protocolVersion !== 'string' || !record(params.capabilities) || !record(params.clientInfo) || typeof params.clientInfo.name !== 'string' || typeof params.clientInfo.version !== 'string') throw new RpcError(-32602, 'Initialization requires protocolVersion, capabilities and clientInfo.');
          phase = 'initializing';
          await write({ jsonrpc: '2.0', id: request.id, result: { protocolVersion: PROTOCOLS.includes(params.protocolVersion) ? params.protocolVersion : PROTOCOLS[0], capabilities: { tools: { listChanged: false } }, serverInfo: { name: 'orafo-cli', version: CLI_VERSION }, instructions: 'Discover shared creative commands with orafo_workflows; use orafo_workflow_read/write for CLI-equivalent scope, candidate and original-Run recovery rules. Use orafo_operation_schema compact/references and orafo_schema to inspect a contract without returning its entire schema closure; orafo_call remains the validated generic API adapter. Files refer to this MCP server machine. Catalog entries do not prove live availability or account access. Writes may delete data or start paid generation and require caller authorization. Preserve stable IDs and the original request after uncertainty. Cancelling an MCP call stops waiting, not an accepted platform Run; query that original Run and explicitly submit its cancel input when authorized.' } });
        } else if (request.method === 'ping') await write({ jsonrpc: '2.0', id: request.id, result: {} });
        else {
          if (phase !== 'ready') throw new RpcError(-32000, 'Initialize the MCP session and send notifications/initialized first.');
          if (request.method === 'tools/list') {
            if (request.params?.cursor !== undefined) throw new RpcError(-32602, 'This fixed tool list does not accept a pagination cursor.');
            await write({ jsonrpc: '2.0', id: request.id, result: { tools: mcpTools } });
          } else if (request.method === 'tools/call') {
            const params = request.params;
            if (!params || typeof params.name !== 'string' || params.arguments !== undefined && !record(params.arguments)) throw new RpcError(-32602, 'A tool name and object arguments are required.');
            if (pending.size >= maxConcurrent) throw new RpcError(-32001, 'Too many in-flight calls. No HTTP request was sent; wait for an existing call to finish.');
            const task = { controller: new AbortController(), cancelled: false };
            pending.set(request.id, task);
            task.promise = (async () => {
              const reply = { jsonrpc: '2.0', id: request.id };
              try { reply.result = await callTool(client, params.name, params.arguments ?? {}, task.controller.signal); }
              catch (error) {
                if (error instanceof RpcError) reply.error = { code: error.code, message: error.message };
                else reply.result = toolResult(publicResult(client, publicError(error), '', params.arguments ?? {}), true);
              }
              if (!task.cancelled && !fatal) await write(reply);
            })().catch(fail).finally(() => pending.delete(request.id));
          } else throw new RpcError(-32601, 'Method not found.');
        }
      } catch (error) {
        if (fatal) throw fatal;
        await rpcError(request.id, error instanceof RpcError ? error.code : -32603, error instanceof RpcError ? error.message : 'Internal error.');
      }
    }
  } catch (error) { fail(error); }
  finally {
    for (const task of pending.values()) task.controller.abort();
    await Promise.allSettled([...pending.values()].map(task => task.promise));
    await writes;
    output.off('error', outputError);
  }
  if (fatal) throw fatal;
}

