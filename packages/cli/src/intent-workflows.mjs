import { CliError } from './client.mjs';
import { createIntentStore } from './intent-store.mjs';

const bad = message => { throw new CliError('invalid_argument', message, { exitCode: 2 }); };
function integer(value, fallback, label) {
  if (value === undefined) return fallback;
  if (!['string', 'number'].includes(typeof value) || value === '' || !Number.isSafeInteger(Number(value))) bad(`${label} must be an integer.`);
  return Number(value);
}
function identity(options, positional) {
  if (options['intent-id'] !== undefined && positional !== undefined && options['intent-id'] !== positional) bad('The positional intent id and --intent-id disagree.');
  return options['intent-id'] ?? positional;
}

// Local journal state never becomes a platform Run, quote approval or execution
// capability. Only explicit submit dispatches; recover performs original GETs.
export async function handleIntentWorkflow(args, context) {
  if (args[0] !== 'tasks') return { handled: false };
  const options = context.options ?? {}, action = args[1];
  const store = createIntentStore({ client: context.client, ...(context.intentDirectory ? { directory: context.intentDirectory } : {}) });
  const common = { signal: context.signal, ...(options.project ?? options['project-id'] ? { projectId: options.project ?? options['project-id'] } : {}), ...(options.branch ?? options['branch-id'] ? { branchId: options.branch ?? options['branch-id'] } : {}) };
  let data;
  if (action === 'list') data = await store.list({ ...common, limit: integer(options.limit, 25, '--limit'), ...(options.cursor !== undefined ? { cursor: options.cursor } : {}) });
  else {
    const intentId = identity(options, args[2]);
    if (action === 'prepare') {
      if (options.data === undefined) bad('tasks prepare requires the complete original Run request in --data.');
      data = await store.prepare({ intentId, request: await context.readJSON(options.data), dryRun: Boolean(options['dry-run']), signal: context.signal });
    } else if (action === 'inspect') data = await store.inspect({ ...common, intentId });
    else if (action === 'submit') data = await store.submit({ intentId, expectedRequestDigest: options['expected-request-digest'], dryRun: Boolean(options['dry-run']), signal: context.signal });
    else if (action === 'recover') data = await store.recover({ ...common, intentId, wait: Boolean(options.wait), waitTimeout: integer(options['wait-timeout'], 120000, '--wait-timeout'), pollInterval: integer(options['poll-interval'], 1000, '--poll-interval') });
    else bad('Use tasks prepare, submit, inspect, recover or list.');
  }
  return { handled: true, data };
}
