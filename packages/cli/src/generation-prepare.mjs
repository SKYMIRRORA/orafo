import { CliError } from './client.mjs';
import { matchOperation, validateOperationRequest } from './contracts.mjs';
import { prepareGeneration } from './workflows.mjs';

// This adapter prepares the existing generic Run request. A billing preview is
// neither an admission receipt nor a server-bound price/approval token. Special
// methods, batches and professional jobs retain their dedicated protocols.
const specialized = ['methodSelection', 'promptSelection', 'promptPreviewId', 'contextPolicy', 'skillRef', 'speechSegment', 'nodeConversation'];
const nonempty = value => typeof value === 'string' && value.trim().length > 0;
const object = value => value !== null && typeof value === 'object' && !Array.isArray(value);
const normalizedModality = value => ['audio', 'tts'].includes(value) ? 'speech' : value;

function fail(code, message, details) {
  throw new CliError(code, message, { exitCode: code === 'invalid_argument' || code === 'generation_preparation_unsupported' ? 2 : 1, details });
}

function validateRequest(request) {
  const matched = matchOperation('POST', '/runtime/runs');
  if (!matched) fail('schema_unavailable', 'The bundled generic Run contract is unavailable.');
  validateOperationRequest(matched.operation, { body: request });
  if (!nonempty(request.id)) fail('invalid_argument', 'A stable Run id is required.');
  const unsupported = specialized.filter(field => request[field] !== undefined && request[field] !== null && request[field] !== '');
  if (unsupported.length) fail('generation_preparation_unsupported', 'Prepare the selected method, conversation or frozen context through its dedicated protocol.', { fields: unsupported });
}

async function readScope(context, request) {
  const input = request.branchId ? { query: { branchId: request.branchId } } : {};
  const snapshot = await context.client.request('GET', `/projects/${encodeURIComponent(request.projectId)}`, input);
  if (snapshot?.project?.id !== request.projectId || !nonempty(snapshot.project.branchId) || request.branchId && snapshot.project.branchId !== request.branchId) {
    fail('scope_mismatch', 'The project snapshot does not match the requested project and branch.');
  }
  request.branchId ??= snapshot.project.branchId;
  // An empty branch has the same default-branch semantics as omission on the
  // server. Pin the branch actually read, rather than leaving it mutable.
  if (!request.branchId) request.branchId = snapshot.project.branchId;
  let target;
  if (request.targetObjectId) {
    target = snapshot.entities?.find(entity => entity.id === request.targetObjectId);
    if (!target || !Number.isSafeInteger(target.revision) || target.revision < 1) fail('scope_mismatch', 'The target is not a current entity in the requested project branch.');
  }
  return {
    endpoint: `/projects/${encodeURIComponent(request.projectId)}`,
    projectId: request.projectId,
    branchId: request.branchId,
    ...(target ? { targetObjectId: target.id, targetRevision: target.revision } : {}),
    checkedAt: new Date().toISOString(),
    serverRevalidationRequired: true,
  };
}

function chooseCapability(live, request, modality) {
  if (!object(live) || !Array.isArray(live.capabilities)) fail('capabilities_unavailable', 'The platform capability response is incomplete.');
  let id = modality === 'speech' ? 'audio.tts' : `${modality}.generate`;
  let expectedModel;
  if (modality === 'image') {
    if (request.imageProvider) {
      const selected = Array.isArray(live.models) ? live.models.find(model => model.id === request.imageProvider && model.modality === 'image' && model.ready === true) : undefined;
      if (!selected || !nonempty(selected.capability)) fail('capability_unavailable', 'The selected image provider has no ready platform model binding.');
      id = selected.capability;
      expectedModel = selected.configuredModel;
    } else if (request.imageEdit) id = 'image.edit';
    else if (request.imageCapabilityId) id = request.imageCapabilityId;
    else if (request.referenceInputs?.length) id = 'image.reference';
    else if (request.referenceAssetIds?.length) id = 'image.multireference';
  } else if (modality === 'video' && request.referenceInputs?.length) id = 'video.first_frame';
  else if (modality === 'speech' && request.speech?.model) {
    const rows = live.capabilities.filter(capability => capability.available === true && capability.modality === 'speech' && capability.model === request.speech.model);
    if (rows.length !== 1) fail('capability_unavailable', 'The selected speech model has no unique available platform capability.');
    id = rows[0].id;
  }
  const rows = live.capabilities.filter(capability => capability.id === id && capability.available === true);
  if (rows.length !== 1 || rows[0].modality && rows[0].modality !== modality) fail('capability_unavailable', `${id} is not available on this platform.`);
  const capability = rows[0];
  if (expectedModel && capability.model !== expectedModel) fail('capability_unavailable', 'The model menu and capability disagree; refresh the original platform configuration.');
  if (modality !== 'text' && !nonempty(capability.model)) fail('capabilities_unavailable', 'The actual media model is missing from the capability response.');
  if (modality === 'video' && request.video?.model && request.video.model !== capability.model) fail('generation_preparation_unsupported', 'A non-default video model needs its dedicated model controls; this generic preview will not guess them.');
  return capability;
}

async function readReferenceReview(context, request, capability, modality) {
  if (!request.referenceInputs?.length) return undefined;
  if (!['image', 'video'].includes(modality) || request.referenceInputs.length !== 1 || !request.targetObjectId || request.referenceAssetIds?.length || request.imageEdit || request.imageCapabilityId || request.imageProvider) {
    fail('generation_preparation_unsupported', 'Pinned generation requires one reviewed input and one target without another reference/image route.');
  }
  const review = await context.client.request('GET', '/runtime/reference-inputs', { query: { projectId: request.projectId, branchId: request.branchId, targetObjectId: request.targetObjectId, modality } });
  const selection = review?.references?.[0]?.selection;
  if (review?.projectId !== request.projectId || review.branchId !== request.branchId || review.targetObjectId !== request.targetObjectId || review.ready !== true || !Array.isArray(review.references) || review.references.length !== 1 || !Array.isArray(review.unsupported) || review.unsupported.length !== 0 || !Number.isSafeInteger(review.briefRevision) || review.briefRevision < 1 || !object(selection) || selection.bindingId !== request.referenceInputs[0].bindingId || selection.expectedRevision !== request.referenceInputs[0].expectedRevision || review.briefDigest !== request.expectedBriefDigest || !/^[a-f0-9]{64}$/.test(review.briefDigest ?? '') || review.capability?.id !== capability.id || review.capability?.available !== true || review.capability?.model !== capability.model || capability.model !== request.expectedReferenceModel) {
    fail('reference_review_changed', 'The original reference review no longer matches its exact scope, model, selection and Brief digest. Review the existing binding again.');
  }
  return { briefDigest: review.briefDigest, briefRevision: review.briefRevision, checkedAt: new Date().toISOString(), serverRevalidationRequired: true };
}

function checkControl(capability, key, value) {
  const control = capability.parameters?.[key];
  if (control?.options && (!Array.isArray(control.options) || !control.options.includes(value)) || control?.minimum !== undefined && value < control.minimum || control?.maximum !== undefined && value > control.maximum) fail('invalid_argument', `The prepared ${key} is outside the live capability controls.`);
}

function quoteItem(request, capability, modality) {
  if (request.mode !== 'delegate' || request.budget?.maxSteps !== 1) fail('generation_preparation_unsupported', 'Media quotation requires an explicit one-step delegate Run; multi-step or discussion work is not a single provider quote.');
  const budgetKey = { image: 'maxImages', speech: 'maxAudio', video: 'maxVideos' }[modality];
  if (request.budget[budgetKey] !== 1 || ['maxImages', 'maxAudio', 'maxVideos'].some(key => key !== budgetKey && (request.budget[key] ?? 0) !== 0)) fail('generation_preparation_unsupported', 'This preview covers exactly one output of the selected modality. Use the existing batch or Production protocol for other budgets.');
  const item = { modality, calls: 1, model: capability.model };
  if (modality === 'image') {
    if (request.speech || request.video || request.text) fail('generation_preparation_unsupported', 'Image preparation cannot include another modality control.');
    if (!/^\d+x\d+$/.test(request.size ?? '')) fail('invalid_argument', 'An explicit pixel size is required for an image quote.');
    item.size = request.size;
    if (request.imageEdit) {
      if (request.referenceAssetIds?.length || request.referenceInputs?.length || request.imageProvider || request.imageCapabilityId) fail('generation_preparation_unsupported', 'Protected image edit cannot be combined with another image route.');
      item.edit = true;
      // The edit price selects the configured edit adapter directly.
      delete item.model;
    } else {
      // A pinned MiniMax image.reference becomes Request.Reference on the
      // server, which retains the ordinary image-01 price. Only actual
      // multi-image inputs become Request.ImageReferences/Seedream pricing.
      const references = request.referenceAssetIds?.length || 0;
      if (references > 3) fail('invalid_argument', 'The quote supports at most three reference images.');
      if (references) item.referenceImages = references;
      if (request.imageProvider) item.model = request.imageProvider;
    }
  } else if (modality === 'speech') {
    if (!object(request.speech) || !nonempty(request.speech.text) || request.video || request.imageEdit || request.size || request.referenceInputs?.length || request.referenceAssetIds?.length || request.imageProvider || request.imageCapabilityId) fail('generation_preparation_unsupported', 'Speech preparation requires its exact text and speech controls without another modality.');
    item.characters = Array.from(request.speech.text).length;
    const maximum = capability.parameters?.text?.maxLength ?? (capability.id === 'audio.tts' ? 600 : 2000);
    if (item.characters > maximum) fail('invalid_argument', 'The speech text exceeds the live capability limit; it will not be truncated.');
    for (const key of ['voice', 'language', 'sampleRate', 'format']) if (request.speech[key] !== undefined) checkControl(capability, key, request.speech[key]);
  } else {
    if (!object(request.video) || request.speech || request.imageEdit || request.size || request.referenceAssetIds?.length || request.imageProvider || request.imageCapabilityId) fail('generation_preparation_unsupported', 'Video preparation requires exact video controls without another modality.');
    for (const key of ['durationSeconds', 'resolution', 'ratio']) {
      if (request.video[key] === undefined) fail('invalid_argument', `Video ${key} is required.`);
      checkControl(capability, key, request.video[key]);
    }
    if (request.video.ratio === 'adaptive' && !request.referenceInputs?.length) fail('invalid_argument', 'Adaptive video requires an existing reviewed first-frame binding.');
    item.durationSeconds = request.video.durationSeconds;
    item.resolution = request.video.resolution;
    if (request.referenceInputs?.length) item.firstFrame = true;
  }
  return item;
}

function checkedQuote(value, model) {
  const line = value?.lines?.[0];
  if (!object(value) || !nonempty(value.version) || typeof value.estimate !== 'boolean' || !Number.isSafeInteger(value.credits) || value.credits < 1 || !Array.isArray(value.lines) || value.lines.length !== 1 || !object(line) || !nonempty(line.sku) || line.model !== model || line.calls !== 1 || !Number.isSafeInteger(line.perCall) || line.perCall < 1 || !Number.isSafeInteger(line.credits) || line.credits !== line.perCall || line.credits !== value.credits) {
    fail('quote_invalid', 'The platform did not return a complete, consistent quote for this exact one-output model. No generation was submitted.');
  }
  return { version: value.version, credits: value.credits, estimate: value.estimate, lines: [{ sku: line.sku, model: line.model, calls: line.calls, perCall: line.perCall, credits: line.credits }] };
}

export async function prepareGenerationPlan(context, modality, prompt) {
  let request;
  try {
    const prepared = await prepareGeneration(context, normalizedModality(modality), prompt);
    request = structuredClone(prepared.request);
    validateRequest(request);
    const effectiveModality = request.modality || 'text';
    const snapshot = await readScope(context, request);
    validateRequest(request);
    const live = await context.client.request('GET', '/runtime/capabilities');
    const capability = chooseCapability(live, request, effectiveModality);
    const referenceReview = await readReferenceReview(context, request, capability, effectiveModality);
    let quote;
    if (effectiveModality === 'text') {
      quote = { status: 'unsupported', reason: 'The platform billing quote endpoint does not support text. Text generation can still incur usage charges; unsupported does not mean free.' };
    } else {
      const item = quoteItem(request, capability, effectiveModality);
      if (context.options?.['dry-run']) quote = { status: 'not-requested', reason: 'dry-run does not send the quote POST; no price has been obtained.' };
      else {
        let preview;
        try { preview = await context.client.request('POST', '/billing/quote', { body: { items: [item] } }); }
        catch (error) { fail('quote_unavailable', 'The platform quote preview could not be verified. No generation was submitted.', { causeCode: error?.code ?? 'request_failed', ...(Number.isInteger(error?.status) ? { status: error.status } : {}) }); }
        quote = { status: 'quoted', preview: checkedQuote(preview, capability.model), items: [item], checkedAt: new Date().toISOString() };
      }
    }
    const scope = { projectId: request.projectId, branchId: request.branchId, ...(request.targetObjectId ? { targetObjectId: request.targetObjectId } : {}) };
    const scopeArgs = `--project ${scope.projectId} --branch ${scope.branchId}`;
    return {
      kind: 'orafo-generation-plan', schemaVersion: 1, preparedAt: new Date().toISOString(),
      runId: request.id, request, scope, snapshot,
      capability: { id: capability.id, ...(capability.model ? { model: capability.model } : {}), available: true },
      ...(referenceReview ? { referenceReview } : {}),
      execution: { ...(typeof live.durableExecutionAvailable === 'boolean' ? { durableExecutionAvailable: live.durableExecutionAvailable } : {}), recoveryScope: 'server-run-id-only', localIntentPersisted: false },
      quoteBinding: 'preview-only', quote,
      effects: { runCreated: false, creditsReserved: false, candidateAdopted: false },
      serverValidationPending: true,
      resumeCommands: [`orafo runtime get ${request.id} ${scopeArgs}`, `orafo runtime wait ${request.id} ${scopeArgs}`],
      next: { command: 'orafo runtime run --data -', stdin: structuredClone(request), requiresExplicitSubmission: true, note: 'Review and retain this exact request before explicit submission. The generic Run endpoint does not bind this preview price. No client intent file has been created.' },
    };
  } catch (error) {
    if (request?.id && error && typeof error === 'object') error.details = { ...(error.details ?? {}), runId: request.id, generationSubmitted: false, localIntentPersisted: false };
    throw error;
  }
}
