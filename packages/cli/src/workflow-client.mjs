import { CliError } from './client.mjs';
import { matchOperation, validateOperationRequest } from './contracts.mjs';
import { validateCommand } from './commands.mjs';
import { handleWorkflow } from './workflows.mjs';
import { prepareGenerationPlan } from './generation-prepare.mjs';

const adapters = new WeakMap();
const mergeSignals = (first, second) => first && second && first !== second ? AbortSignal.any([first, second]) : first ?? second;

// CLI and stdio MCP must use the same platform contracts and cancellation scope.
// Cancelling this HTTP wait never submits a platform cancel input.
export function createWorkflowClient(client, { dryRun = false, signal } = {}) {
  const prior = adapters.get(client);
  dryRun = Boolean(dryRun || prior?.dryRun);
  signal = mergeSignals(signal, prior?.signal);
  client = prior?.client ?? client;
  const adapter = {
    ...client,
    async request(method, path, request = {}) {
      const verb = method.toUpperCase();
      const combinedSignal = mergeSignals(signal, request.signal);
      const writing = !['GET', 'HEAD', 'OPTIONS'].includes(verb);
      if (writing) {
        const matched = matchOperation(verb, path);
        if (!matched) throw new CliError('operation_not_found', 'The workflow write has no matching platform contract.', { exitCode: 2 });
        validateOperationRequest(matched.operation, { ...request, pathParameters: matched.pathParameters });
      }
      // QuotePreview only calculates an estimate. It neither dispatches a Run
      // nor reserves funds; returning a dry-run envelope would invent a quote.
      const quotePreview = verb === 'POST' && path === '/billing/quote';
      return client.request(verb, path, {
        ...request,
        ...(writing ? { dryRun: quotePreview ? false : Boolean(dryRun) } : {}),
        ...(combinedSignal ? { signal: combinedSignal } : {}),
      });
    },
  };
  adapters.set(adapter, { client, dryRun, signal });
  return adapter;
}

export async function executeCreativeWorkflow(args, context) {
  const original = validateCommand(args, context.options ?? {});
  const client = createWorkflowClient(context.client, { dryRun: Boolean(context.options?.['dry-run']), signal: context.signal });
  const effective = adapters.get(client);
  const previewOption = effective.dryRun && original.specification.options.includes('dry-run');
  context = { ...context, client, ...(effective.signal ? { signal: effective.signal } : {}), options: { ...(context.options ?? {}), ...(previewOption ? { 'dry-run': true } : {}) } };
  const checked = validateCommand(args, context.options);
  if (checked.args[0] === 'generate' && checked.args[1] === 'prepare') {
    const positionalModality = checked.args[2];
    const optionModality = context.options?.modality;
    const normalized = value => ['audio', 'tts'].includes(value) ? 'speech' : value;
    if (positionalModality && optionModality && normalized(positionalModality) !== normalized(optionModality)) {
      throw new CliError('invalid_argument', 'The preparation modality and --modality disagree.', { exitCode: 2 });
    }
    return { handled: true, data: await prepareGenerationPlan(context, positionalModality ?? optionModality) };
  }
  return handleWorkflow(checked.args, context);
}
