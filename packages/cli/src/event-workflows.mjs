import { CliError } from './client.mjs';

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const invalid = message => new CliError('invalid_argument', message, { exitCode: 2 });
function identity(options, first, second, required = true) {
  if (options[first] !== undefined && options[second] !== undefined && options[first] !== options[second]) throw invalid(`--${first} and --${second} must agree.`);
  const value = options[first] ?? options[second];
  if (value === undefined && !required) return undefined;
  if (typeof value !== 'string' || !UUID.test(value)) throw invalid(`--${first} must be an explicit UUID.`);
  return value;
}
function bounded(value, fallback, maximum, label) {
  if (value === undefined) return fallback;
  if (typeof value === 'boolean' || value === '' || !Number.isSafeInteger(Number(value)) || Number(value) < 1 || Number(value) > maximum) throw invalid(`${label} must be 1..${maximum}.`);
  return Number(value);
}
function cursor(value) {
  if (value === undefined) return undefined;
  if (typeof value !== 'string' || !/^\d{1,19}$/.test(value) || BigInt(value) > 9223372036854775807n) throw invalid('--cursor must be an exact nonnegative int64 decimal string.');
  return BigInt(value).toString();
}

export async function handleEventWorkflow(args, context) {
  if (args[0] !== 'events') return { handled: false };
  if (args[1] !== 'read' || args.length !== 2) throw invalid('Use events read with explicit project and stream options.');
  const options = context.options ?? {};
  if (options.after !== undefined) throw invalid('Use --cursor for exact event sequence strings.');
  const projectId = identity(options, 'project', 'project-id');
  const stream = options.stream;
  if (!['project', 'collaboration'].includes(stream)) throw invalid('--stream must explicitly be project or collaboration.');
  const branchId = identity(options, 'branch', 'branch-id', stream === 'collaboration');
  const after = cursor(options.cursor);
  if (stream === 'project' && branchId !== undefined) throw invalid('Project events cover the whole project and do not accept a branch filter.');
  if (stream === 'collaboration' && after !== undefined) throw invalid('Collaboration snapshots have no durable event cursor; --cursor is unavailable for this stream.');
  const eventStream = { maxEvents: bounded(options.limit, 100, 1000, '--limit'), durationMs: bounded(options['duration-ms'], 1000, 60000, '--duration-ms') };
  const saved = await context.client.request('GET', `/projects/${projectId}/${stream === 'project' ? 'events' : 'collaboration/events'}`, { ...(stream === 'collaboration' ? { query: { branchId } } : after === undefined ? {} : { headers: { 'Last-Event-ID': after } }), eventStream, ...(context.signal ? { signal: context.signal } : {}) });
  if (!saved || !Array.isArray(saved.events) || saved.coverage?.completeHistory !== false) throw new CliError('invalid_response', 'The bounded event adapter returned no valid coverage record.', { exitCode: 1 });
  let previous = after === undefined ? -1n : BigInt(after);
  for (const event of saved.events) {
    if (['access-revoked', 'unavailable'].includes(event.event)) throw new CliError(event.data?.code ?? 'event_stream_unavailable', event.data?.message ?? 'The server closed event access.', { exitCode: 1, details: { projectId, ...(branchId ? { branchId } : {}), stream, originalCursor: after, lastEventId: saved.lastEventId, permissionRecheckRequired: true } });
    if (stream === 'project') {
      if (event.event !== 'change' || typeof event.id !== 'string' || !/^\d{1,19}$/.test(event.id) || BigInt(event.id) > 9223372036854775807n || BigInt(event.id) <= previous) throw new CliError('invalid_response', 'Project events must contain strictly increasing exact durable sequence IDs.', { exitCode: 1 });
      previous = BigInt(event.id);
    } else if (event.event !== 'snapshot' || event.id !== '' || event.data?.projectId !== projectId || event.data?.branchId !== branchId) throw new CliError('scope_mismatch', 'The collaboration snapshot does not match the requested project and branch, or advertises an unsupported durable ID.', { exitCode: 1 });
  }
  if (stream === 'project' && saved.lastEventId !== (saved.events.at(-1)?.id ?? after ?? '')) throw new CliError('invalid_response', 'The project stream changed the durable cursor outside a complete change event.', { exitCode: 1 });
  const continuation = { ...saved.continuation, command: ['events', 'read'], options: { project: projectId, stream, ...(branchId ? { branch: branchId } : {}), ...(stream === 'project' && saved.lastEventId ? { cursor: saved.lastEventId } : {}), limit: eventStream.maxEvents, 'duration-ms': eventStream.durationMs }, semantics: stream === 'project' ? 'durable-project-sequence' : 'fresh-collaboration-snapshot; no event-history cursor' };
  return { handled: true, data: { ...saved, projectId, ...(branchId ? { branchId } : {}), stream, continuation } };
}
