import { openAsBlob } from 'node:fs';
import { stat } from 'node:fs/promises';
import { CliError, createMultipart, redact, sanitize } from './client.mjs';
import { listOperations, findOperation, collectOperationSchemas } from './catalog.mjs';
import { CLI_VERSION } from './version.mjs';
import { prepareOperationRequest } from './contracts.mjs';
import { validateJSONValue } from './input.mjs';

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

export const mcpTools = [
  {
    name: 'orafo_operations',
    description: 'Discover the bundled ORAFO API catalog offline. Page with offset; inspect schemaStatus and the operation schema before invoking. Catalog presence is not proof of live availability, account permission, configured providers or generation credit enforcement.',
    inputSchema: object({ search: { type: 'string' }, method: { type: 'string', enum: METHODS }, limit: { type: 'integer', minimum: 1, maximum: 200, default: 50 }, offset: { type: 'integer', minimum: 0, default: 0 } }),
    annotations: { readOnlyHint: true, idempotentHint: true, openWorldHint: false },
  },
  {
    name: 'orafo_operation_schema',
    description: 'Read one offline operation and its referenced schemas. Undocumented operations require source inspection. OpenAPI security metadata describes the contract, not the current account permissions.',
    inputSchema: object({ operationId: { type: 'string', minLength: 1 } }, ['operationId']),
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
  return redact(Object.fromEntries(Object.entries({ code: error.code, message: error.message, status: error.status, requestId: error.requestId, currentRevision: error.currentRevision, details: error.details, outcome: error.outcome }).filter(([, value]) => value !== undefined)));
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
      validateArgs(args, ['search', 'method', 'limit', 'offset']);
      const { search, method, limit = 50, offset = 0 } = args;
      if (search !== undefined && typeof search !== 'string' || method !== undefined && !METHODS.includes(method) || !Number.isSafeInteger(limit) || limit < 1 || limit > 200 || !Number.isSafeInteger(offset) || offset < 0) throw new CliError('invalid_argument', 'Use an optional search string, supported HTTP method, integer limit between 1 and 200, and non-negative integer offset.');
      const matches = listOperations({ search, method });
      const operations = matches.slice(offset, offset + limit).map(({ operationId, method: verb, path, summary, description, tags, source, schemaStatus = 'openapi', registeredRoute }) => ({ operationId, method: verb, path, summary, description, tags, source, schemaStatus, registeredRoute }));
      const nextOffset = offset + operations.length < matches.length ? offset + operations.length : null;
      return toolResult({ operations, total: matches.length, limit, offset, nextOffset, truncated: nextOffset !== null, availability: 'offline-catalog-only' });
    }
    case 'orafo_operation_schema': {
      validateArgs(args, ['operationId']);
      if (typeof args.operationId !== 'string' || !args.operationId.trim()) throw new CliError('invalid_argument', 'operationId is required.');
      const operation = findOperation(args.operationId);
      if (!operation) throw new CliError('operation_not_found', 'No operation matches this ID. Search with orafo_operations.');
      return toolResult({ operation, schemas: collectOperationSchemas(operation), availability: 'offline-catalog-only' });
    }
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
          await write({ jsonrpc: '2.0', id: request.id, result: { protocolVersion: PROTOCOLS.includes(params.protocolVersion) ? params.protocolVersion : PROTOCOLS[0], capabilities: { tools: { listChanged: false } }, serverInfo: { name: 'orafo-cli', version: CLI_VERSION }, instructions: 'Discover the offline catalog and inspect schemas; prefer orafo_call for validated operations and orafo_read for GET. File paths refer to this MCP server machine. Live availability and account access are checked by ORAFO. Writes may delete data or start paid generation. Keep original run/operation IDs after uncertain outcomes. Cancelling an MCP call stops HTTP waiting and does not cancel an accepted platform run; query the original run and explicitly submit its cancel input if needed.' } });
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
                else reply.result = toolResult(sanitize(publicError(error), requestSecrets(params.arguments ?? {})), true);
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

