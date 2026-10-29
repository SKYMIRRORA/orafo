import path from 'node:path';
import { fileURLToPath } from 'node:url';

const METHODS = '/auth/methods';
const CONTACTS = '/auth/contacts';
const MAX_BYTES = 16 * 1024;
const reasons = {
  INVALID_ARGUMENTS: 'Use --base-url http://host:port/api/v1 and optionally --expect-disabled.',
  INVALID_BASE_URL: 'An explicit HTTP(S) /api/v1 base URL without credentials, query or fragment is required.',
  INVALID_TIMEOUT: 'The request timeout must be an integer between 1 and 10000 milliseconds.',
  REQUEST_FAILED: 'The anonymous GET request failed.',
  REQUEST_TIMEOUT: 'The anonymous GET request timed out.',
  UNEXPECTED_STATUS: 'The endpoint did not return its required status.',
  RESPONSE_TOO_LARGE: 'The response exceeded the bounded read limit.',
  INVALID_METHODS: 'The methods response must contain password:true and boolean email and phone fields.',
  METHODS_ENABLED: 'The requested default-disabled check found an enabled code-login method.',
};

export class ContactAuthCheckError extends Error {
  constructor(code, endpoint = '/api/v1', status = null) {
    // Never include URLs, response bodies, headers or the underlying fetch error.
    super(`${reasons[code]} Path: ${endpoint}; status: ${status ?? 'not_received'}.`);
    this.name = 'ContactAuthCheckError';
    this.code = code;
    this.path = endpoint;
    this.status = status;
  }
}

function baseURL(value) {
  let url;
  try { url = new URL(value); } catch { throw new ContactAuthCheckError('INVALID_BASE_URL'); }
  if (typeof value !== 'string' || value !== value.trim() || /[?#]/.test(value) || /^https?:\/\/[^/]*@/i.test(value)
    || !['http:', 'https:'].includes(url.protocol) || url.username || url.password || url.search || url.hash
    || !['/api/v1', '/api/v1/'].includes(url.pathname)) throw new ContactAuthCheckError('INVALID_BASE_URL');
  return url.origin + '/api/v1';
}

async function boundedBody(response, endpoint, collect) {
  const declared = response.headers.get('content-length');
  if (declared && /^\d+$/.test(declared) && Number(declared) > MAX_BYTES) {
    await response.body?.cancel().catch(() => {});
    throw new ContactAuthCheckError('RESPONSE_TOO_LARGE', endpoint, response.status);
  }
  if (!response.body) return '';
  const reader = response.body.getReader();
  const chunks = [];
  let length = 0;
  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;
      length += value.byteLength;
      if (length > MAX_BYTES) {
        await reader.cancel().catch(() => {});
        throw new ContactAuthCheckError('RESPONSE_TOO_LARGE', endpoint, response.status);
      }
      if (collect) chunks.push(value);
    }
  } finally { reader.releaseLock(); }
  return collect ? Buffer.concat(chunks).toString('utf8') : '';
}

async function readEndpoint(base, endpoint, expectedStatus, timeoutMs, collect) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  let status = null;
  try {
    const response = await fetch(base + endpoint, {
      method: 'GET', headers: { Accept: 'application/json' },
      credentials: 'omit', redirect: 'manual', signal: controller.signal,
    });
    status = response.status;
    if (status !== expectedStatus) {
      await response.body?.cancel().catch(() => {});
      throw new ContactAuthCheckError('UNEXPECTED_STATUS', endpoint, status);
    }
    return { status, body: await boundedBody(response, endpoint, collect) };
  } catch (error) {
    if (error instanceof ContactAuthCheckError) throw error;
    throw new ContactAuthCheckError(controller.signal.aborted ? 'REQUEST_TIMEOUT' : 'REQUEST_FAILED', endpoint, status);
  } finally { clearTimeout(timer); }
}

/** Reads only public methods and the anonymous contacts boundary; never authenticates or sends a code. */
export async function checkContactAuth({ baseUrl, expectDisabled = false, timeoutMs = 5000 } = {}) {
  const base = baseURL(baseUrl);
  if (typeof expectDisabled !== 'boolean') throw new ContactAuthCheckError('INVALID_ARGUMENTS');
  if (!Number.isInteger(timeoutMs) || timeoutMs < 1 || timeoutMs > 10000) throw new ContactAuthCheckError('INVALID_TIMEOUT');
  const methods = await readEndpoint(base, METHODS, 200, timeoutMs, true);
  let flags;
  try { flags = JSON.parse(methods.body); } catch { throw new ContactAuthCheckError('INVALID_METHODS', METHODS, methods.status); }
  if (!flags || typeof flags !== 'object' || Array.isArray(flags) || flags.password !== true
    || typeof flags.email !== 'boolean' || typeof flags.phone !== 'boolean') {
    throw new ContactAuthCheckError('INVALID_METHODS', METHODS, methods.status);
  }
  if (expectDisabled && (flags.email || flags.phone)) throw new ContactAuthCheckError('METHODS_ENABLED', METHODS, methods.status);
  const contacts = await readEndpoint(base, CONTACTS, 401, timeoutMs, false);
  return {
    methods: { path: METHODS, status: methods.status, password: true, email: flags.email, phone: flags.phone },
    contacts: { path: CONTACTS, status: contacts.status },
    authenticatedContacts: 'not_checked', codeSending: 'not_checked',
  };
}

export function parseArguments(argv) {
  let baseUrl;
  let expectDisabled = false;
  for (let index = 0; index < argv.length; index += 1) {
    if (argv[index] === '--base-url' && baseUrl === undefined && typeof argv[index + 1] === 'string' && !argv[index + 1].startsWith('--')) {
      baseUrl = argv[++index];
    } else if (argv[index] === '--expect-disabled' && !expectDisabled) expectDisabled = true;
    else throw new ContactAuthCheckError('INVALID_ARGUMENTS');
  }
  if (baseUrl === undefined) throw new ContactAuthCheckError('INVALID_ARGUMENTS');
  return { baseUrl, expectDisabled };
}

export async function main(argv = process.argv.slice(2)) {
  const result = await checkContactAuth(parseArguments(argv));
  process.stdout.write(JSON.stringify(result) + '\n');
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main().catch(error => {
    process.stderr.write((error instanceof ContactAuthCheckError ? error.message : 'Contact auth runtime check failed.') + '\n');
    process.exitCode = 1;
  });
}
