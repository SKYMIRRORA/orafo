import { openAsBlob } from 'node:fs';
import { stat } from 'node:fs/promises';
import { createClient, CliError, createMultipart, splitPair, readSession, saveSession, removeSession, defaultSessionPath, redact, sanitize } from './client.mjs';
import { catalogInfo, findOperation, listOperations, schemaRegistry } from './catalog.mjs';
import { workflowHelp } from './workflows.mjs';
import { createWorkflowClient, executeCreativeWorkflow } from './workflow-client.mjs';
import { booleanOptions, repeatableOptions, knownOptions, validateCommand, commandHelp } from './commands.mjs';
import { prepareOperationRequest } from './contracts.mjs';
import { createJSONReader, MAX_JSON_BYTES } from './input.mjs';
import { CLI_VERSION } from './version.mjs';
import { observeWorkspace } from './identity.mjs';
import { discoverWorkflows, workflowCoverage } from './workflow-registry.mjs';

export function parseArguments(argv) {
  const args = [], options = {};
  for (let i = 0; i < argv.length; i++) {
    let value = argv[i];
    if (value === '--') { args.push(...argv.slice(i + 1)); break; }
    if (value === '-h') value = '--help';
    if (value === '-V') value = '--version';
    if (value.startsWith('-') && !value.startsWith('--') && value !== '-') throw new CliError('invalid_argument', 'Unsupported short option. Use --help for the exact command syntax.', { exitCode: 2 });
    if (!value.startsWith('--')) { args.push(value); continue; }
    const equals = value.indexOf('=');
    const name = value.slice(2, equals < 0 ? undefined : equals);
    if (!knownOptions.has(name)) throw new CliError('invalid_argument', `Unknown option --${name}. Use --help for supported options.`, { exitCode: 2 });
    let item;
    if (booleanOptions.has(name)) {
      if (equals >= 0) throw new CliError('invalid_argument', `--${name} does not take a value.`, { exitCode: 2 });
      item = true;
    } else {
      item = equals >= 0 ? value.slice(equals + 1) : argv[++i];
      if (item === undefined || item.startsWith('--')) throw new CliError('invalid_argument', `--${name} requires a value.`, { exitCode: 2 });
    }
    if (repeatableOptions.has(name)) (options[name] ??= []).push(item);
    else {
      if (options[name] !== undefined) throw new CliError('invalid_argument', `--${name} can only be supplied once.`, { exitCode: 2 });
      options[name] = item;
    }
  }
  return { args, options };
}

function isMcpInvocation(argv) {
  for (let index = 0; index < argv.length; index++) {
    const value = argv[index];
    if (value === '--') return argv[index + 1] === 'mcp';
    if (!value.startsWith('-')) return value === 'mcp';
    if (value === '-h' || value === '-V') continue;
    if (!value.startsWith('--')) continue;
    const name = value.slice(2).split('=')[0];
    if (!knownOptions.has(name)) continue;
    if (!booleanOptions.has(name) && !value.includes('=')) index++;
  }
  return false;
}

function pairs(values = []) {
  const result = {};
  for (const value of values) {
    const [name, item] = splitPair(value);
    if (Object.hasOwn(result, name)) result[name] = [...(Array.isArray(result[name]) ? result[name] : [result[name]]), item];
    else Object.defineProperty(result, name, { value: item, writable: true, enumerable: true, configurable: true });
  }
  return result;
}

function headerPairs(values) {
  const headers = pairs(values), seen = new Set();
  for (const [name, value] of Object.entries(headers)) {
    const key = name.toLowerCase();
    if (Array.isArray(value) || seen.has(key)) throw new CliError('invalid_argument', 'Each header can be supplied only once, regardless of case.', { exitCode: 2 });
    seen.add(key);
  }
  return headers;
}

function positive(value, name, fallback) {
  if (value === undefined) return fallback;
  if (!/^\d+$/.test(value) || !Number.isSafeInteger(Number(value)) || Number(value) <= 0) throw new CliError('invalid_argument', `${name} must be a positive integer.`, { exitCode: 2 });
  return Number(value);
}

function page(items, options) {
  const offset = options.offset === undefined || options.offset === '0' ? 0 : positive(options.offset, '--offset', 0);
  const limit = options.all ? items.length : positive(options.limit, '--limit', 50);
  if (!options.all && limit > 1000) throw new CliError('invalid_argument', '--limit cannot exceed 1000; use pagination or --all.', { exitCode: 2 });
  return { total: items.length, offset, limit, items: items.slice(offset, offset + limit), nextOffset: offset + limit < items.length ? offset + limit : null };
}

export const help = {
  name: 'orafo', version: CLI_VERSION, output: 'JSON: {ok:true,data} or {ok:false,error}; exit codes 0 success, 1 server/error or unsuccessful run, 2 usage, 3 unknown/unfinished write receipt',
  authentication: 'Set ORAFO_API_TOKEN to an existing platform read/write key, or use auth login with credentials from stdin/file/environment. ORAFO_BASE_URL defaults to http://127.0.0.1:8790.',
  commands: [
    'operations list [--search words] [--method GET] [--tag tag] [--limit N] [--offset N] [--all]',
    'operations show <operationId>',
    'schema list [--search words] [--limit N] [--offset N] [--all] | schema show <name>',
    'workflows list [--search words] [--mode read|write] | show "COMMAND ACTION" | coverage',
    'api call <operationId> [--path name=value] [--query name=value] [--data @request.json]',
    'api request <METHOD> </path> [--query name=value] [--data @request.json]',
    'auth login [--data -|@credentials.json] [--name-env ORAFO_LOGIN_NAME] [--password-env ORAFO_LOGIN_PASSWORD]',
    'auth status | auth logout',
    'mcp (stdio server for AI tools)',
    'help [command family] [action] (exact supported flags and positional arguments)',
  ],
  workflows: workflowHelp,
  options: { common: '--base-url URL --timeout-ms 30000 --session-file FILE --pretty --max-response-bytes N --max-download-bytes N --max-request-bytes N', body: `--data inline-json|@file|- (stdin), valid UTF-8, maximum ${MAX_JSON_BYTES} bytes`, upload: '--form name=value --file file=@path (repeatable); --body-file FILE [--content-type MIME] for raw upload chunks', download: '--output NEW_FILE (existing files are never overwritten)', parameters: '--path name=value --query name=value --header name=value (repeatable)', preview: '--dry-run on writing workflows reads current scope/capabilities but never dispatches the write; API previews are offline' },
  discovery: catalogInfo,
  rules: ['Discover current capabilities before generating.', 'Creation returns a run; query or wait for its completion.', 'Generated media remains a candidate until explicitly selected.', 'On unknown_outcome, query the original run/operation; never blindly submit again.'],
};

export async function execute(args, options, { input = process.stdin, output = process.stdout, env = process.env, fetchImpl, rememberSecrets = () => {}, setResultPolicy = () => {} } = {}) {
  const reader = createJSONReader(input);
  async function readJSON(value) { const body = await reader(value); rememberSecrets(body); return body; }
  if (options.version) {
    const seen = observeWorkspace();
    const body = { name: 'orafo', version: help.version };
    if (seen.inRepo) return { ...body, release: seen.release, commit: seen.commit, dirty: seen.dirty, display: seen.display };
    return body;
  }
  if (!args.length) return help;
  if (args[0] === 'help') return args.length === 1 ? help : commandHelp(args.slice(1));
  if (options.help) return commandHelp(args);
  args = validateCommand(args, options).args;
  const [family, action, name] = args;
  if (family === 'workflows') {
    if (action === 'coverage') return workflowCoverage();
    if (action === 'list') return page(discoverWorkflows(options), options);
    const match = discoverWorkflows().find(item => item.command === name);
    if (!match) throw new CliError('unknown_command', 'Unknown creative workflow. Use workflows list.', { exitCode: 2 });
    return match;
  }
  if (family === 'operations' && ['list', 'show'].includes(action)) {
    if (action === 'show') {
      const operation = findOperation(name);
      if (!operation) throw new CliError('operation_not_found', 'Unknown operation. Search with operations list --search.', { exitCode: 2 });
      return operation;
    }
    const matches = listOperations({ search: options.search, method: options.method, tag: options.tag });
    return page(matches.map(({ operationId, method, path, summary, schemaStatus, registeredRoute }) => ({ operationId, method, path, summary, schemaStatus, registeredRoute })), options);
  }
  if (family === 'schema' && ['list', 'show'].includes(action)) {
    if (action === 'list') return page(Object.keys(schemaRegistry).filter(key => !options.search || key.toLowerCase().includes(options.search.toLowerCase())), options);
    if (!Object.hasOwn(schemaRegistry, name)) throw new CliError('schema_not_found', 'Unknown schema. Use schema list.', { exitCode: 2 });
    return schemaRegistry[name];
  }
  const sessionFile = options['session-file'] ?? defaultSessionPath(env);
  let session;
  if ((!env.ORAFO_API_TOKEN || family === 'auth' && action === 'logout') && !(family === 'auth' && action === 'login')) {
    try { session = await readSession(sessionFile); }
    catch (error) { if (!(family === 'auth' && action === 'logout')) throw error; }
  }
  const baseUrl = options['base-url'] ?? env.ORAFO_BASE_URL ?? 'http://127.0.0.1:8790';
  const allowInsecureHttp = Boolean(options['allow-insecure-http'] || env.ORAFO_CLI_ALLOW_INSECURE_HTTP === '1');
  const clientOptions = { baseUrl, token: env.ORAFO_API_TOKEN ?? '', session, fetchImpl, allowInsecureHttp, timeoutMs: positive(options['timeout-ms'], '--timeout-ms', 30_000), maxResponseBytes: positive(options['max-response-bytes'], '--max-response-bytes', undefined), maxDownloadBytes: positive(options['max-download-bytes'], '--max-download-bytes', undefined), maxRequestBytes: positive(options['max-request-bytes'], '--max-request-bytes', undefined) };
  const client = createClient(clientOptions);
  setResultPolicy(value => client.sanitizeResult(value, ''));
  if (family === 'mcp' && args.length === 1) {
    const { serveMcp } = await import('./mcp.mjs');
    await serveMcp({ client, input, output, intentDirectory: options['intent-dir'] ?? env.ORAFO_INTENT_DIR });
    return undefined;
  }
  if (family === 'auth') {
    if (action === 'login') {
      const credentials = options.data !== undefined ? await readJSON(options.data) : { name: env[options['name-env'] ?? 'ORAFO_LOGIN_NAME'], password: env[options['password-env'] ?? 'ORAFO_LOGIN_PASSWORD'] };
      if (!credentials || Array.isArray(credentials) || typeof credentials !== 'object' || typeof credentials.name !== 'string' || !credentials.name.trim() || typeof credentials.password !== 'string' || !credentials.password || Object.keys(credentials).some(name => !['name', 'password', 'workspaceId'].includes(name)) || credentials.workspaceId !== undefined && typeof credentials.workspaceId !== 'string') throw new CliError('credentials_required', 'Supply name/password strings and optional workspaceId through --data, stdin, or the configured environment.', { exitCode: 2 });
      rememberSecrets(credentials);
      const loginClient = createClient({ ...clientOptions, token: '', session: undefined });
      const response = await loginClient.request('POST', '/auth/login', { body: credentials, raw: true });
      const cookie = response.headers.getSetCookie().map(item => item.split(';')[0]).find(item => item.startsWith('orafo_session='));
      if (!cookie || !response.data?.csrfToken) throw new CliError('login_failed', 'ORAFO did not return a valid session.');
      await saveSession({ base: client.base, cookie, csrfToken: response.data.csrfToken }, sessionFile);
      return { authenticated: true, user: redact(response.data.user), workspaceId: response.data.workspace?.id, sessionFile };
    }
    if (action === 'status') return { mode: client.authMode, session: redact(await client.request('GET', '/auth/session')) };
    if (action === 'logout') {
      let serverSessionRevoked = false, serverError, localSessionRemoved = false;
      const logoutClient = session ? createClient({ ...clientOptions, token: '' }) : client;
      try { if (logoutClient.authMode === 'session') { await logoutClient.request('POST', '/auth/logout'); serverSessionRevoked = true; } }
      catch (error) { serverError = error.code; }
      finally { localSessionRemoved = await removeSession(sessionFile, session ?? null); }
      const current = await readSession(sessionFile);
      return { loggedOut: !current, localSessionRemoved, sessionChanged: Boolean(current && (!session || current.base !== session.base || current.cookie !== session.cookie)), serverSessionRevoked, serverError, tokenFromEnvironment: client.authMode === 'bearer' };
    }
  }
  if (family === 'api' && ['call', 'request'].includes(action)) {
    let rawBody;
    if (options['body-file']) {
      if (!(await stat(options['body-file'])).isFile()) throw new CliError('invalid_argument', '--body-file must name a regular file.', { exitCode: 2 });
      rawBody = await openAsBlob(options['body-file']);
    }
    const eventStream = options['event-limit'] !== undefined || options['event-duration-ms'] !== undefined ? { maxEvents: positive(options['event-limit'], '--event-limit', 100), durationMs: positive(options['event-duration-ms'], '--event-duration-ms', 1000) } : undefined;
    const request = { body: await readJSON(options.data), query: pairs(options.query), headers: headerPairs(options.header), output: options.output, dryRun: Boolean(options['dry-run']), rawBody, contentType: options['content-type'], eventStream, form: options.form || options.file ? await createMultipart(options.form, options.file) : undefined };
    rememberSecrets(request);
    if (request.form) for (const [field, value] of request.form) if (typeof value === 'string') rememberSecrets({ [field]: value });
    let method = name, path = args[3];
    if (action === 'call') {
      ({ method, path } = prepareOperationRequest(name, { ...request, pathParameters: pairs(options.path) }));
    }
    if (!method || !path) throw new CliError('invalid_argument', 'Use api request METHOD /path or api call operationId.', { exitCode: 2 });
    let credentialPath = path;
    try { credentialPath = decodeURIComponent(path); } catch { /* The transport still rejects malformed paths. */ }
    if (/^(?:\/api\/v1)?\/(?:auth|invitations)(?:\/|$)/.test(credentialPath)) rememberSecrets(request, true);
    if (client.sanitizeResult) setResultPolicy(value => client.sanitizeResult(value, path));
    return client.request(method, path, request);
  }
  const workflowClient = createWorkflowClient(client, { dryRun: Boolean(options['dry-run']) });
  const result = await executeCreativeWorkflow(args, { client: workflowClient, options, readJSON, intentDirectory: options['intent-dir'] ?? env.ORAFO_INTENT_DIR });
  if (result.handled) return result.data;
  throw new CliError('unknown_command', 'Unknown command. Run orafo --help.', { exitCode: 2 });
}

export async function runCli(argv, { stdout = process.stdout, stderr = process.stderr, ...dependencies } = {}) {
  let options = {};
  let mcpMode = isMcpInvocation(argv);
  const environment = dependencies.env ?? process.env;
  let resultPolicy;
  const secrets = [environment.ORAFO_API_TOKEN, environment.ORAFO_LOGIN_PASSWORD].filter(Boolean);
  function rememberSecrets(value, includeTokens = false) {
    if (Array.isArray(value)) { for (const item of value) rememberSecrets(item, includeTokens); }
    else if (value && typeof value === 'object') for (const [key, item] of Object.entries(value)) {
      if ((/^(?:password|csrf[-_]?token|cookie|authorization|x-billing-signature|(?:x[-_])?api[-_]?key|api[-_]?token|access[-_]?token|refresh[-_]?token|client[-_]?secret)$/i.test(key) || includeTokens && /^token$/i.test(key)) && typeof item === 'string') secrets.push(item);
      else if (typeof item === 'object') rememberSecrets(item, includeTokens);
    }
  }
  try {
    const parsed = parseArguments(argv);
    options = parsed.options;
    if (options['password-env'] && environment[options['password-env']]) secrets.push(environment[options['password-env']]);
    mcpMode = parsed.args[0] === 'mcp';
    const data = await execute(parsed.args, options, { ...dependencies, output: stdout, rememberSecrets, setResultPolicy: value => { resultPolicy = value; } });
    const offline = ['operations', 'schema', 'workflows', 'help'].includes(parsed.args[0]) || options.help || options.version || !parsed.args.length;
    if (data !== undefined) stdout.write(`${JSON.stringify({ ok: true, data: offline ? data : resultPolicy ? sanitize(resultPolicy(data), secrets) : redact(data, secrets) }, null, options.pretty ? 2 : undefined)}\n`);
    return 0;
  } catch (error) {
    const body = redact({ code: error.code ?? 'cli_error', message: error.message, status: error.status, details: error.details, requestId: error.requestId, currentRevision: error.currentRevision, outcome: error.outcome }, secrets);
    (mcpMode ? stderr : stdout).write(`${JSON.stringify({ ok: false, error: body }, null, options.pretty ? 2 : undefined)}\n`);
    return error.exitCode ?? 1;
  }
}
