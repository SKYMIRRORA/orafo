import Ajv2020 from 'ajv/dist/2020.js';
import addFormats from 'ajv-formats';
import { Buffer } from 'node:buffer';
import { CliError } from './client.mjs';
import { components, findOperation, operations } from './catalog.mjs';

// Validation never coerces, defaults, removes, or otherwise rewrites a request.
// The raw `api request` path remains available for a newer server contract.
function createValidator(binary) {
  const instance = new Ajv2020({ strict: false, allErrors: false, ownProperties: true, formats: { binary: true, password: true, int64: { type: 'number', validate: Number.isSafeInteger } } });
  addFormats(instance);
  // OpenAPI string lengths count characters; passwords follow the server's
  // UTF-8 byte limits. These validators inspect the exact value without edits.
  for (const [keyword, compare] of [
    ['x-orafo-min-utf8-bytes', (bytes, limit) => bytes >= limit],
    ['x-orafo-max-utf8-bytes', (bytes, limit) => bytes <= limit],
  ]) instance.addKeyword({
    keyword, type: 'string', schemaType: 'number',
    metaSchema: { type: 'integer', minimum: 0, maximum: 2 * 1024 * 1024 },
    errors: false, validate: (limit, value) => compare(Buffer.byteLength(value, 'utf8'), limit),
  });
  if (binary) {
    instance.addKeyword({ keyword: 'orafoBinary', schemaType: 'boolean', validate: (enabled, value) => !enabled || value instanceof Blob || binary === 'raw' && (value instanceof ArrayBuffer || ArrayBuffer.isView(value)) });
    instance.addKeyword({ keyword: 'orafoNonBinary', schemaType: 'boolean', validate: (enabled, value) => !enabled || !(value instanceof Blob || value instanceof ArrayBuffer || ArrayBuffer.isView(value)) });
  }
  return instance;
}
const ajv = createValidator();
const multipartAjv = createValidator('multipart');
const rawAjv = createValidator('raw');
const validators = new WeakMap();
const multipartValidators = new WeakMap();
const rawValidators = new WeakMap();
// Validate the actual file object at the exact binary schema branch. Replacing
// every file with an empty string loses the distinction between text and file
// parts and can select the wrong oneOf branch (for example mask uploads).
function binarySchema(value) {
  if (!value || typeof value !== 'object') return value;
  const output = { ...value };
  // Only schema-valued keywords are traversed. Property/$defs names, examples,
  // enum values and literal defaults are data, not schema keyword containers.
  for (const key of ['properties', 'patternProperties', '$defs', 'definitions', 'dependentSchemas']) {
    if (value[key] && typeof value[key] === 'object') output[key] = Object.fromEntries(Object.entries(value[key]).map(([name, item]) => [name, binarySchema(item)]));
  }
  for (const key of ['additionalProperties', 'unevaluatedProperties', 'propertyNames', 'items', 'contains', 'not', 'if', 'then', 'else']) {
    if (Object.hasOwn(value, key)) output[key] = Array.isArray(value[key]) ? value[key].map(binarySchema) : binarySchema(value[key]);
  }
  for (const key of ['anyOf', 'oneOf', 'allOf', 'prefixItems']) if (Array.isArray(value[key])) output[key] = value[key].map(binarySchema);
  if (output.format === 'binary') {
    delete output.type;
    delete output.format;
    output.orafoBinary = true;
  } else if (output.type === 'object' || !Object.hasOwn(output, '$ref') && !['anyOf', 'oneOf', 'allOf'].some(key => Object.hasOwn(output, key))) {
    // A File is a JavaScript object, but it is not JSON object data. Even an
    // unconstrained textual field must not silently accept a file part.
    output.orafoNonBinary = true;
  }
  return output;
}
const binaryComponents = { ...components, schemas: Object.fromEntries(Object.entries(components.schemas ?? {}).map(([name, schema]) => [name, binarySchema(schema)])) };
function invalid(message, details) { throw new CliError('contract_violation', message, { exitCode: 2, details }); }
function validateSchema(schema, value, location, binary) {
  if (schema === undefined) return;
  const compiler = binary === 'multipart' ? multipartAjv : binary === 'raw' ? rawAjv : ajv;
  const cache = binary === 'multipart' ? multipartValidators : binary === 'raw' ? rawValidators : validators;
  let validate;
  if (typeof schema === 'boolean') validate = compiler.compile(schema);
  else {
    validate = cache.get(schema);
    if (!validate) {
      try { validate = compiler.compile({ ...(binary ? binarySchema(schema) : schema), components: binary ? binaryComponents : components }); }
      catch { throw new CliError('schema_unavailable', 'This bundled schema cannot be compiled. Inspect the server contract and use api request explicitly.', { exitCode: 2, details: { location } }); }
      cache.set(schema, validate);
    }
  }
  if (!validate(value)) invalid(`The ${location} does not match the operation contract.`, { location, issues: (validate.errors ?? []).slice(0, 12).map(({ instancePath, keyword, message, params }) => ({ path: instancePath, keyword, message, params })) });
}

function parameterValue(parameter, value) {
  const type = parameter.schema?.type;
  if (typeof value !== 'string') return value;
  if (type === 'integer' || type === 'number') {
    if (!/^-?(?:0|[1-9]\d*)(?:\.\d+)?(?:e[+-]?\d+)?$/i.test(value)) return value;
    const parsed = Number(value);
    if (!Number.isFinite(parsed) || Number.isInteger(parsed) && !Number.isSafeInteger(parsed)) invalid(`Parameter ${parameter.name} must be represented without numeric precision loss.`);
    return parsed;
  }
  if (type === 'boolean') return value === 'true' ? true : value === 'false' ? false : value;
  return value;
}

function validateParameters(operation, { pathParameters = {}, query = {}, headers = {} }) {
  const parameters = operation.parameters ?? [];
  const headerEntries = Object.entries(headers);
  for (const [location, values] of [['path', pathParameters], ['query', query]]) {
    const declared = new Set(parameters.filter(item => item.in === location).map(item => item.name));
    for (const name of Object.keys(values)) if (!declared.has(name)) invalid(`Unknown ${location} parameter ${name}; use the exact names from operations show.`);
  }
  for (const parameter of parameters) {
    let value;
    if (parameter.in === 'path') value = pathParameters[parameter.name];
    else if (parameter.in === 'query') value = query[parameter.name];
    else if (parameter.in === 'header') value = headerEntries.find(([name]) => name.toLowerCase() === parameter.name.toLowerCase())?.[1];
    else continue;
    if (value === undefined) {
      if (parameter.required) invalid(`Missing required ${parameter.in} parameter ${parameter.name}.`);
      continue;
    }
    validateSchema(parameter.schema, Array.isArray(value) ? value.map(item => parameterValue(parameter, item)) : parameterValue(parameter, value), `${parameter.in} parameter ${parameter.name}`);
  }
}

export function requiresFileOutput(operation) {
  const contentTypes = Object.entries(operation.responses ?? {}).filter(([status]) => /^2\d\d$/.test(status)).flatMap(([, response]) => Object.keys(response.content ?? {}));
  return contentTypes.length > 0 && contentTypes.every(type => !type.includes('json'));
}

export function validateOperationRequest(operation, { pathParameters, query, headers, body, form, rawBody, contentType, output, dryRun, eventStream } = {}) {
  if (operation.schemaStatus === 'undocumented') throw new CliError('schema_unavailable', 'This operation has no complete request contract. Inspect its source and use api request explicitly.', { exitCode: 2, details: { operationId: operation.operationId, sourceFile: operation.sourceFile } });
  validateParameters(operation, { pathParameters, query, headers });
  const eventResponse = Object.entries(operation.responses ?? {}).some(([status, response]) => /^2\d\d$/.test(status) && Object.hasOwn(response.content ?? {}, 'text/event-stream'));
  if (eventStream !== undefined) {
    if (operation.method !== 'GET' || !eventResponse) invalid('eventStream requires a GET operation with a declared text/event-stream response.');
    if (output !== undefined) invalid('Bounded event reads return structured events; do not supply output.');
    validateSchema({ type: 'object', properties: { maxEvents: { type: 'integer', minimum: 1, maximum: 1000 }, durationMs: { type: 'integer', minimum: 1, maximum: 60000 } }, additionalProperties: false }, eventStream, 'eventStream');
  }
  if (form !== undefined && !(form instanceof FormData)) invalid('Multipart fields must be a FormData object.');
  const bodies = [body !== undefined, form !== undefined, rawBody !== undefined].filter(Boolean).length;
  if (bodies > 1) invalid('Choose JSON, multipart fields, or raw bytes.');
  const contract = operation.requestBody;
  if (!bodies) {
    if (contract?.required) invalid('This operation requires a request body.');
  } else {
    if (!contract) invalid('This operation does not accept a request body.');
    const mediaType = form !== undefined ? 'multipart/form-data' : rawBody !== undefined ? (contentType || 'application/octet-stream').split(';')[0].trim().toLowerCase() : 'application/json';
    const media = contract.content?.[mediaType];
    if (!media) invalid(`This operation does not accept ${mediaType}.`, { acceptedContentTypes: Object.keys(contract.content ?? {}) });
    let value = body;
    let binary;
    if (form !== undefined) {
      binary = 'multipart';
      value = {};
      for (const [name, item] of form) {
        if (Object.hasOwn(value, name)) invalid(`Duplicate multipart field ${name}.`);
        Object.defineProperty(value, name, { value: item, enumerable: true });
      }
    } else if (rawBody !== undefined) {
      if (mediaType.includes('json')) invalid('Use --data for structured JSON. Use api request explicitly for an exact raw text body.');
      // The binary keyword is resolved through $ref/oneOf along with the rest
      // of the contract, and it accepts bytes/Blob without reading file data.
      if (rawBody instanceof Blob || rawBody instanceof ArrayBuffer || ArrayBuffer.isView(rawBody)) {
        value = rawBody;
        binary = 'raw';
      }
      else {
        if (typeof rawBody !== 'string') invalid('Raw request bodies must be bytes, a Blob, or text.');
        value = rawBody;
        binary = 'raw';
      }
    }
    validateSchema(media.schema, value, 'request body', binary);
  }
  if (!output && !dryRun && !eventStream && requiresFileOutput(operation)) throw new CliError('output_required', 'This operation returns a file. Specify --output before dispatch.', { exitCode: 2 });
  return operation;
}

export function prepareOperationRequest(operationId, options = {}) {
  const operation = findOperation(operationId);
  if (!operation) throw new CliError('operation_not_found', 'Unknown operation. Search with operations list.', { exitCode: 2 });
  if (operation.schemaStatus === 'undocumented') validateOperationRequest(operation, options);
  const pathParameters = options.pathParameters ?? {};
  let path = operation.path;
  path = path.replace(/\{([^}]+)\}/g, (_, name) => {
    const value = pathParameters[name];
    if (value === undefined || value === '' || Array.isArray(value)) invalid(`Supply one non-empty path parameter ${name}.`);
    return encodeURIComponent(String(value));
  });
  validateOperationRequest(operation, options);
  return { operation, method: operation.method, path };
}

const routes = operations.map(operation => ({
  operation,
  names: [...operation.path.matchAll(/\{([^}]+)\}/g)].map(match => match[1]),
  pattern: new RegExp(`^${operation.path.split(/(\{[^}]+\})/).map(part => part.startsWith('{') ? '([^/]+)' : part.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('')}$`),
  specificity: operation.path.replace(/\{[^}]+\}/g, '').length,
})).sort((left, right) => right.specificity - left.specificity);

export function matchOperation(method, path) {
  const full = path.startsWith('/api/v1/') ? path : `/api/v1${path}`;
  for (const route of routes) {
    if (route.operation.method !== method.toUpperCase()) continue;
    const match = route.pattern.exec(full);
    if (!match) continue;
    return { operation: route.operation, pathParameters: Object.fromEntries(route.names.map((name, index) => [name, decodeURIComponent(match[index + 1])])) };
  }
  return undefined;
}
