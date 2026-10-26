import { CliError } from './client.mjs';

export const globalOptions = ['help', 'version', 'pretty', 'base-url', 'session-file', 'intent-dir', 'timeout-ms', 'max-response-bytes', 'max-download-bytes', 'max-request-bytes', 'allow-insecure-http'];
const project = ['project', 'project-id'];
const branch = ['branch', 'branch-id'];
const entity = ['entity', 'entity-id', 'target', 'target-object-id'];
const run = ['run-id', 'id'];
const wait = ['wait', 'wait-timeout', 'poll-interval'];
const budgets = ['budget', 'max-steps', 'max-images', 'max-audio', 'max-videos', 'max-output-tokens', 'max-duration-seconds'];
const reference = ['reference-inputs', 'expected-reference-model', 'expected-brief-digest'];
const generation = [...project, ...branch, ...entity, ...run, ...wait, ...budgets, 'data', 'session-id', 'skill-ref', 'goal', 'prompt', 'text', 'mode', 'dry-run'];
const request = ['data', 'body-file', 'content-type', 'query', 'header', 'output', 'form', 'file', 'dry-run', 'event-limit', 'event-duration-ms'];
const definitions = [];
function command(path, options = [], minimum = 0, maximum = minimum, extra = {}) {
  const entry = { command: path, options, positional: { minimum, maximum: maximum === Infinity ? null : maximum }, ...extra };
  definitions.push(entry);
  return entry;
}

command('operations list', ['search', 'method', 'tag', 'limit', 'offset', 'all']);
command('operations show', [], 1);
command('schema list', ['search', 'limit', 'offset', 'all']);
command('schema show', [], 1);
command('workflows list', ['search', 'mode', 'limit', 'offset', 'all']);
command('workflows show', [], 1);
command('workflows coverage');
command('api call', [...request, 'path'], 1, 1, { mutation: 'dynamic' });
command('api request', request, 2, 2, { mutation: 'dynamic' });
command('auth login', ['data', 'name-env', 'password-env'], 0, 0, { mutation: true });
command('auth status');
command('auth logout', [], 0, 0, { mutation: true });
command('mcp');
command('projects list');
command('projects get', [...project, ...branch], 0, 1);
command('projects create', ['name', 'kind', 'description', 'data', 'operation-id', 'dry-run'], 0, 1, { mutation: true });
command('projects receipt', ['operation-id'], 0, 1);
command('entities list', [...project, ...branch, 'type']);
command('entities get', [...project, ...branch, ...entity], 0, 1);
command('entities create', [...project, ...branch, ...entity, 'id', 'type', 'title', 'content', 'properties', 'data', 'x', 'y', 'command-id', 'correlation-id', 'dry-run'], 0, 0, { mutation: true });
command('entities update', [...project, ...branch, ...entity, 'title', 'content', 'properties', 'data', 'command-id', 'correlation-id', 'dry-run'], 0, 1, { mutation: true });
for (const action of ['capabilities', 'tools', 'skills', 'usage']) command(`runtime ${action}`, ['skills', 'usage'].includes(action) ? [...project] : []);
command('runtime list', [...project, ...branch, 'limit', 'cursor', 'all']);
command('runtime run', [...generation, ...reference, 'modality', 'size', 'ratio', 'resolution', 'duration', 'duration-seconds', 'voice', 'language', 'reference-asset-ids', 'image-edit'], 0, 1, { mutation: true });
for (const action of ['get', 'events', 'inputs', 'attempts']) command(`runtime ${action}`, [...run, ...project, ...branch, ...(action === 'events' ? ['after'] : [])], 0, 1);
command('runtime wait', [...run, ...project, ...branch, 'wait-timeout', 'poll-interval'], 0, 1);
command('runtime input', [...run, ...project, ...branch, 'data', 'message-id', 'kind', 'text', 'expected-plan-revision', 'dry-run'], 0, 1, { mutation: true });
command('runtime cancel', [...run, ...project, ...branch, 'message-id', 'expected-plan-revision', 'dry-run'], 0, 1, { mutation: true });
for (const kind of ['text', 'image', 'video', 'speech']) {
  const controls = kind === 'image' ? ['size', 'reference-asset-ids', 'image-edit', ...reference]
    : kind === 'video' ? ['ratio', 'resolution', 'duration', 'duration-seconds', ...reference]
    : kind === 'speech' ? ['voice', 'language'] : [];
  command(`generate ${kind}`, [...generation, ...controls], 0, Infinity, { mutation: true });
}
command('generate prepare', [...generation.filter(name => !wait.includes(name)), ...reference, 'modality', 'size', 'ratio', 'resolution', 'duration', 'duration-seconds', 'voice', 'language', 'reference-asset-ids', 'image-edit'], 0, 1, { mutation: false });
command('candidates list', [...project, ...branch, ...entity, 'status']);
command('candidates select', [...project, ...branch, ...entity, 'take', 'take-id', 'replace-selected', 'command-id', 'correlation-id', 'dry-run'], 0, 1, { mutation: true });
command('candidates clear', [...project, ...branch, ...entity, 'command-id', 'correlation-id', 'dry-run'], 0, 1, { mutation: true });
command('commands send', [...project, ...branch, 'data', 'type', 'payload', 'scope', 'expected-revisions', 'command-id', 'correlation-id', 'dry-run'], 0, 0, { mutation: true });

const stable = (name, ...sources) => ({ name, sources });
const taskIdentity = [stable('intentId', 'options.intent-id', 'arguments.0')];
command('tasks prepare', ['intent-id', 'data', 'dry-run'], 0, 0, { mutation: true, effects: ['private-local-intent'], identities: [stable('intentId', 'options.intent-id'), stable('runId', 'options.data.id')] });
command('tasks submit', ['intent-id', 'expected-request-digest', 'dry-run'], 0, 1, { mutation: true, effects: ['private-local-intent', 'platform-run'], identities: taskIdentity });
for (const action of ['inspect', 'recover']) command(`tasks ${action}`, ['intent-id', ...project, ...branch, ...(action === 'recover' ? ['wait', 'wait-timeout', 'poll-interval'] : [])], 0, 1);
command('tasks list', [...project, ...branch, 'limit', 'cursor']);

command('image-batches prepare', ['data', 'dry-run'], 0, 0, { mutation: false, effects: ['quote-preview'] });
command('image-batches submit', ['data', 'dry-run'], 0, 0, { mutation: true, effects: ['platform-image-batch'], identities: [stable('batchId', 'options.data.request.batchId'), { name: 'childRunIds', sources: ['options.data.request.items[].id'], many: true }] });
command('image-batches get', ['batch-id', ...project, ...branch], 0, 1);
command('developer-media policy', [...project, ...branch, 'persona']);
command('developer-media prepare', ['data', 'dry-run'], 0, 0, { mutation: true, effects: ['platform-preparation'], identities: [stable('commandId', 'options.data.commandId'), stable('runId', 'options.data.runId')] });
command('developer-media get', ['command-id', ...project, ...branch], 0, 1);
command('developer-media admit', ['data', 'dry-run'], 0, 0, { mutation: true, effects: ['platform-media-admission'], identities: [stable('commandId', 'options.data.prepared.commandId'), stable('runId', 'options.data.prepared.runId')] });
command('developer-media run', ['run-id', ...project, ...branch], 0, 1);

command('uploads list', [...project, ...branch]);
command('uploads get', ['upload-id', ...project, ...branch], 0, 1);
command('uploads cancel', ['upload-id', ...project, ...branch, 'dry-run'], 0, 1, { mutation: true, effects: ['platform-upload-cancellation'], identities: [stable('uploadId', 'options.upload-id', 'arguments.0')] });
for (const action of ['upload', 'resume']) command(`uploads ${action}`, ['upload-id', ...project, ...branch, ...entity, 'source-file', 'kind', 'content-type', 'name', 'dry-run'], 0, 0, { mutation: true, effects: ['local-file-read', 'platform-upload'], identities: [stable('uploadId', 'options.upload-id')] });
command('assets download', ['asset-id', ...project, ...branch, 'output', 'dry-run'], 0, 1, { mutation: true, effects: ['local-file-write'] });
command('exports project', [...project, ...branch, 'format', 'output', 'dry-run'], 0, 0, { mutation: true, effects: ['local-file-write'] });
const exportScope = [...project, ...branch, 'schema-version'];
const renderOptions = ['mode', 'width', 'height'];
const exportIdentity = [stable('exportId', 'options.export-id', 'arguments.0')];
command('exports plan', [...exportScope, ...renderOptions, 'expected-project-revision', 'expected-branch-revision', 'expected-timeline-revision']);
command('exports create', ['export-id', ...exportScope, ...renderOptions, 'expected-plan-digest', 'dry-run'], 0, 1, { mutation: true, effects: ['platform-export'], identities: exportIdentity });
command('exports get', ['export-id', ...exportScope, 'expected-plan-digest'], 0, 1);
command('events read', [...project, ...branch, 'stream', 'cursor', 'limit', 'duration-ms']);
command('exports cancel', ['export-id', ...exportScope, 'expected-plan-digest', 'actor', 'workspace', 'dry-run'], 0, 1, { mutation: true, effects: ['platform-export-cancellation'], identities: exportIdentity });
for (const action of ['download', 'subtitles']) command(`exports ${action}`, ['export-id', ...exportScope, 'expected-plan-digest', 'output', 'dry-run'], 0, 1, { mutation: true, effects: ['local-file-write'] });

export const commandDefinitions = definitions;
export const repeatableOptions = new Set(['path', 'query', 'form', 'file', 'header']);
export const booleanOptions = new Set(['help', 'version', 'pretty', 'wait', 'replace-selected', 'dry-run', 'all', 'allow-insecure-http']);
export const knownOptions = new Set([...globalOptions, ...definitions.flatMap(item => item.options)]);
const familyAliases = { project: 'projects', entity: 'entities', run: 'runtime', runs: 'runtime', takes: 'candidates', command: 'commands' };
const actionAliases = { 'projects inspect': 'get', 'runtime inspect': 'get', 'runtime create': 'run', 'candidates adopt': 'select', 'generate audio': 'speech', 'generate tts': 'speech' };
const defaults = new Set(['operations', 'schema', 'workflows', 'projects', 'entities', 'candidates']);

export function canonicalArguments(args) {
  const result = [...args];
  result[0] = familyAliases[result[0]] ?? result[0];
  if (defaults.has(result[0]) && result.length === 1) result.push('list');
  const alternate = actionAliases[`${result[0]} ${result[1]}`];
  if (alternate) result[1] = alternate;
  return result;
}

function invalid(message) { throw new CliError('invalid_argument', message, { exitCode: 2 }); }
function mutuallyExclusive(options, names) {
  const present = names.filter(name => options[name] !== undefined);
  if (present.length > 1) invalid(`Choose one of ${present.map(name => `--${name}`).join(', ')}.`);
}

export function validateCommand(args, options) {
  args = canonicalArguments(args);
  const key = args[0] === 'mcp' ? 'mcp' : `${args[0]} ${args[1]}`;
  const specification = definitions.find(item => item.command === key);
  if (!specification) throw new CliError('unknown_command', 'Unknown command. Run orafo --help to discover valid commands.', { exitCode: 2 });
  const allowed = new Set([...globalOptions, ...specification.options]);
  for (const key of Object.keys(options)) if (!allowed.has(key)) invalid(`--${key} does not apply to ${specification.command}. Run that command with --help.`);
  const positional = args.slice(specification.command.split(' ').length);
  if (positional.length < specification.positional.minimum || specification.positional.maximum !== null && positional.length > specification.positional.maximum) invalid(`Unexpected or missing positional arguments for ${specification.command}. Run that command with --help.`);
  for (const aliases of [project, branch, entity, run, ['take', 'take-id'], ['goal', 'prompt'], ['duration', 'duration-seconds']]) mutuallyExclusive(options, aliases);
  for (const name of ['base-url', 'session-file', 'output', 'body-file', 'content-type', 'name-env', 'password-env', 'image-edit', 'budget', 'properties', 'scope', 'payload', 'expected-revisions']) if (options[name] === '') invalid(`--${name} cannot be empty.`);
  mutuallyExclusive(options, ['data', 'body-file']);
  if (options.data !== undefined && (options.form || options.file) || options['body-file'] !== undefined && (options.form || options.file)) invalid('Choose JSON --data, multipart --form/--file, or --body-file.');
  if (options['content-type'] !== undefined && options['body-file'] === undefined && !['uploads upload', 'uploads resume'].includes(key)) invalid('--content-type requires --body-file; JSON and multipart manage their content type.');
  if (options['dry-run'] && options.wait) invalid('--dry-run cannot be combined with --wait.');
  if (key !== 'runtime list' && options.all && (options.limit !== undefined || options.offset !== undefined)) invalid('--all cannot be combined with --limit or --offset.');
  if (key === 'generate prepare' && positional.length && !['text', 'image', 'video', 'speech', 'audio', 'tts'].includes(positional[0])) invalid('Generation preparation accepts one modality, not positional prompt text. Use --prompt or --data.');
  if ((options['wait-timeout'] !== undefined || options['poll-interval'] !== undefined) && !options.wait && key !== 'runtime wait') invalid('Wait controls require --wait or runtime wait.');
  if (options['image-edit'] !== undefined && budgets.some(name => options[name] !== undefined)) invalid('Image edit uses a fixed backend recipe; do not supply budget overrides.');
  if (key === 'auth login' && options.data !== undefined && (options['name-env'] !== undefined || options['password-env'] !== undefined)) invalid('Choose credentials JSON or credential environment names.');
  if ((options['expected-reference-model'] !== undefined || options['expected-brief-digest'] !== undefined) && options['reference-inputs'] === undefined) invalid('Reference verification fields require --reference-inputs.');
  mutuallyExclusive(options, ['reference-inputs', 'reference-asset-ids']);
  if (key === 'runtime run' && options.data === undefined) {
    const modality = options.modality === 'audio' || options.modality === 'tts' ? 'speech' : options.modality ?? 'text';
    const controls = modality === 'image' ? ['size', 'reference-asset-ids', 'image-edit', ...reference] : modality === 'video' ? ['ratio', 'resolution', 'duration', 'duration-seconds', ...reference] : modality === 'speech' ? ['voice', 'language'] : [];
    for (const name of ['size', 'reference-asset-ids', 'image-edit', 'ratio', 'resolution', 'duration', 'duration-seconds', 'voice', 'language', ...reference]) if (options[name] !== undefined && !controls.includes(name)) invalid(`--${name} does not apply to ${modality} generation.`);
  }
  if (key === 'mcp' && options.pretty) invalid('--pretty is for CLI JSON output; MCP stdout is protocol only.');
  if (options.data !== undefined) {
    let dataAllowed;
    if (key === 'runtime run' || key.startsWith('generate ')) dataAllowed = ['data', ...wait, 'dry-run'];
    else if (key === 'commands send') dataAllowed = ['data', ...project, 'dry-run'];
    else if (key === 'projects create') dataAllowed = ['data', 'operation-id', 'dry-run'];
    else if (key.startsWith('entities ')) dataAllowed = ['data', ...project, ...branch, ...entity, 'id', 'command-id', 'correlation-id', 'dry-run'];
    if (dataAllowed) {
      for (const name of Object.keys(options)) if (!globalOptions.includes(name) && !dataAllowed.includes(name)) invalid(`--${name} cannot override --data for ${key}; put the complete field in the JSON body.`);
      if (positional.length && (key === 'runtime run' || key.startsWith('generate ') && key !== 'generate prepare' || key === 'projects create')) invalid('Positional content cannot be combined with --data.');
    }
  }
  if (key === 'projects create' && positional.length && options.name !== undefined) invalid('Provide the project name once, positionally or with --name.');
  if ((key.startsWith('generate ') && key !== 'generate prepare' || key === 'runtime run') && positional.length && ['goal', 'prompt', 'text'].some(name => options[name] !== undefined)) invalid('Provide generation content once, positionally or using its text option.');
  if ((key === 'projects get' || key === 'projects receipt' || key.startsWith('runtime ')) && positional.length) {
    const identities = key === 'projects get' ? project : key === 'projects receipt' ? ['operation-id'] : key === 'runtime run' ? [] : run;
    if (identities.some(name => options[name] !== undefined)) invalid('Provide the target identity once, positionally or as an option.');
  }
  if (key.startsWith('entities ') && positional.length && entity.some(name => options[name] !== undefined)) invalid('Provide the entity identity once.');
  if (key === 'candidates select' && positional.length && ['take', 'take-id'].some(name => options[name] !== undefined)) invalid('Provide the take identity once.');
  if (key === 'candidates clear' && positional.length && entity.some(name => options[name] !== undefined)) invalid('Provide the entity identity once.');
  const stdinFields = Object.entries(options).filter(([name, value]) => value === '-' && ['data', 'properties', 'scope', 'payload', 'expected-revisions', 'budget', 'reference-inputs', 'reference-asset-ids', 'image-edit'].includes(name));
  if (stdinFields.length > 1) invalid('Only one JSON option may read stdin; put other JSON values in files.');
  return { args, specification };
}

export function commandHelp(args) {
  args = canonicalArguments(args);
  const exact = definitions.find(item => item.command === args.join(' '));
  const target = exact ?? definitions.find(item => {
    const parts = item.command.split(' '), positionalCount = args.length - parts.length;
    return positionalCount > 0 && parts.every((part, index) => part === args[index]) && (item.positional.maximum === null || positionalCount <= item.positional.maximum);
  });
  if (target) return { ...target, globalOptions, booleanOptions: [...booleanOptions].filter(name => target.options.includes(name) || globalOptions.includes(name)), repeatableOptions: [...repeatableOptions].filter(name => target.options.includes(name)) };
  const prefix = args.join(' ');
  const matches = definitions.filter(item => !prefix || item.command.startsWith(`${prefix} `));
  if (!matches.length) throw new CliError('unknown_command', 'No help exists for this command.', { exitCode: 2 });
  return { commands: matches, globalOptions };
}
