import { CliError } from './client.mjs';
import { booleanOptions, commandDefinitions } from './commands.mjs';
import { operations } from './catalog.mjs';

const families = new Set(['projects', 'entities', 'runtime', 'generate', 'candidates', 'commands', 'tasks', 'image-batches', 'developer-media', 'uploads', 'assets', 'exports', 'events']);
const jsonOptions = new Set(['data', 'properties', 'payload', 'scope', 'expected-revisions', 'budget', 'reference-inputs', 'reference-asset-ids', 'image-edit']);
const arrayOptions = new Set(['reference-inputs', 'reference-asset-ids']);
const numericOptions = new Set(['x', 'y', 'after', 'limit', 'expected-plan-revision', 'duration', 'duration-seconds', 'max-steps', 'max-images', 'max-audio', 'max-videos', 'max-output-tokens', 'max-duration-seconds', 'wait-timeout', 'poll-interval', 'chunk-size', 'schema-version', 'width', 'height', 'expected-project-revision', 'expected-branch-revision', 'expected-timeline-revision', 'duration-ms']);

export const creativeCommandDefinitions = () => commandDefinitions.filter(item => families.has(item.command.split(' ')[0]) && item.mutation !== 'dynamic');
export const workflowOptionType = name => jsonOptions.has(name) ? arrayOptions.has(name) ? 'array' : 'object' : booleanOptions.has(name) ? 'boolean' : numericOptions.has(name) ? 'number' : 'string';

export function workflowIdentity(command) {
  const declared = commandDefinitions.find(item => item.command === command)?.identities;
  if (declared) return declared;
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

export function describeWorkflow(item) {
  return {
    command: item.command,
    tool: item.mutation === true ? 'orafo_workflow_write' : 'orafo_workflow_read',
    mutation: item.mutation === true,
    positional: item.positional,
    options: item.options.map(name => ({ name, type: workflowOptionType(name) })),
    requiredIdentity: item.mutation === true ? workflowIdentity(item.command) : [],
    ...(item.effects ? { effects: item.effects } : {}),
    availability: 'requires-live-permission-and-capability-checks',
  };
}

export function discoverWorkflows({ search, mode } = {}) {
  if (search !== undefined && typeof search !== 'string' || mode !== undefined && !['read', 'write'].includes(mode)) throw new CliError('invalid_argument', 'Workflow search must be a string and mode must be read or write.', { exitCode: 2 });
  const words = (search ?? '').toLowerCase().split(/\s+/).filter(Boolean);
  return creativeCommandDefinitions().filter(item => (!mode || (item.mutation === true ? 'write' : 'read') === mode) && words.every(word => item.command.toLowerCase().includes(word))).map(describeWorkflow);
}

export function workflowCoverage() {
  return {
    schemaVersion: 1,
    operations: operations.length,
    registered: operations.filter(item => item.registeredRoute).length,
    cli: { command: 'api call', operationIdParameter: true },
    mcp: { tool: 'orafo_call', operationIdParameter: true },
    streaming: { operations: operations.filter(item => Object.values(item.responses).some(response => response?.content?.['text/event-stream'])).map(item => item.operationId), cli: 'api call --event-limit N --event-duration-ms N', mcp: 'orafo_call.eventStream', workflow: 'events read', bounded: true },
    workflows: creativeCommandDefinitions().length,
    evidence: 'bundled-contract-coverage',
    liveAvailability: 'not-inferred',
    authentication: 'original-operation-security-and-current-server-permissions',
  };
}
