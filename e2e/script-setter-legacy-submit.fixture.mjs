import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { createHash } from 'node:crypto';
import { build } from 'vite';
import ts from 'typescript';

export const repository = path.resolve(import.meta.dirname, '..');
export const baseline = path.join(repository, '.local/script-setter-confirm-20261029/build-candidate');
export const phase = process.env.ORAFO_LEGACY_SUBMIT_PHASE ?? 'green';
assert.ok(['red', 'green'].includes(phase));
export const source = path.resolve(process.env.ORAFO_LEGACY_SUBMIT_SOURCE ?? (phase === 'red' ? baseline : path.join(repository, '.local/script-setter-submit-20261029/candidate')));
assert.ok([baseline, path.join(repository, '.local/script-setter-submit-20261029/candidate')].includes(source), 'Only the owned frozen baseline/candidate may run');
export const output = path.join(repository, '.local/script-setter-submit-20261029', `test-${phase}`);
fs.mkdirSync(output, { recursive: true });
const sha = value => createHash('sha256').update(value).digest('hex');
const workbenchPath = path.join(source, 'web/components/workbench.tsx');
const promptPath = path.join(source, 'web/components/canvas/node-prompt.tsx');
const workbenchText = fs.readFileSync(workbenchPath, 'utf8');
const promptText = fs.readFileSync(promptPath, 'utf8');
const componentPins = {
  red: { workbench: '17bcff6bcc0a66f9919c4897be22da83189c237922c054c2f9491089da44f23a', prompt: 'e7e951b85514867caabc0ae2299a99d65731577ccf3c58068c6dcae7d09ce0e5' },
  green: { workbench: '2ab7a135acd6fda9537972052060cd32e0e63fec667beee64f681f3748ced289', prompt: '5912d0ff79a588b3c20aae0cd7bceb5262a1c7dae1685231f240875c355359d1' },
};
assert.equal(sha(workbenchText), componentPins[phase].workbench, 'Wrong immutable Workbench input for this phase');
assert.equal(sha(promptText), componentPins[phase].prompt, 'Wrong immutable NodePrompt input for this phase');
const baselineSealBytes = fs.readFileSync(path.join(repository, '.local/script-setter-confirm-20261029/candidate-seal.json'));
const baselineSeal = JSON.parse(baselineSealBytes);
assert.equal(baselineSeal.sourceDigest, '0cfb72a3205b4983071eb441d4a90fa325cef077332cff64c120218ebe4310eb');
assert.equal(path.resolve(baselineSeal.candidateRoot), baseline);
const baselinePins = new Map(baselineSeal.source.map(row => [row.path, row.sha256]));
const parsedWorkbench = ts.createSourceFile(workbenchPath, workbenchText, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
const parsedPrompt = ts.createSourceFile(promptPath, promptText, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
function nodes(tree, predicate) { const result = []; const visit = node => { if (predicate(node)) result.push(node); ts.forEachChild(node, visit); }; visit(tree); return result; }
function namedFunction(tree, name) { const found = nodes(tree, node => ts.isFunctionDeclaration(node) && node.name?.text === name); assert.equal(found.length, 1, name); return found[0].getText(tree); }
function attribute(tree, component, name) {
  const matches = nodes(tree, node => (ts.isJsxOpeningElement(node) || ts.isJsxSelfClosingElement(node)) && node.tagName.getText(tree) === component);
  const values = matches.flatMap(node => node.attributes.properties.filter(item => ts.isJsxAttribute(item) && item.name.text === name));
  assert.equal(values.length, 1, `${component}.${name}`); assert.ok(ts.isJsxExpression(values[0].initializer));
  return values[0].initializer.expression;
}
function expressionFactory(text, environment) {
  const javascript = ts.transpileModule(`const value = (${text});`, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.None } }).outputText;
  return new Function(...Object.keys(environment), `${javascript};return value;`)(...Object.values(environment));
}
function functionFactory(text, name, environment) {
  const javascript = ts.transpileModule(text.replace(/^export\s+/, ''), { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.None } }).outputText;
  return new Function(...Object.keys(environment), `${javascript};return ${name};`)(...Object.values(environment));
}
const historyHook = nodes(parsedWorkbench, node => ts.isCallExpression(node) && node.expression.getText(parsedWorkbench) === 'useNodeConversationHistory');
assert.equal(historyHook.length, 1);
const beforeCreateText = historyHook[0].arguments[4].getText(parsedWorkbench);
const confirmName = attribute(parsedPrompt, 'ScriptSetter', 'onConfirm').getText(parsedPrompt);
const confirmDeclaration = nodes(parsedPrompt, node => ts.isVariableDeclaration(node) && node.name.getText(parsedPrompt) === confirmName);
assert.equal(confirmDeclaration.length, 1);
const confirmText = confirmDeclaration[0].initializer.getText(parsedPrompt);
const forwardText = attribute(parsedWorkbench, 'NodePrompt', 'onScriptAsk').getText(parsedWorkbench);

// All draft, conversation and request implementations below come from the exact
// published legacy source. Only the two component functions vary red/green.
const modulePaths = {
  LocalConversationDraftStore: 'lib/orafo/local-conversation-draft.ts', conversationDraftScopeKey: 'lib/orafo/local-conversation-draft.ts',
  ConversationDraftSyncBridge: 'lib/orafo/cache/conversation-draft-sync.ts', InputDraftClient: 'lib/orafo/cache/input-draft.ts',
  cacheScopeNamespace: 'lib/orafo/cache/scope.ts', activateSessionScope: 'lib/orafo/session-scope.ts', clearSessionScope: 'lib/orafo/session-scope.ts',
  requestScriptReply: 'lib/orafo/script-assistant.ts', NodeConversationHistoryClient: 'lib/orafo/node-conversation-history.ts', nodeConversationContext: 'lib/orafo/node-conversation-history.ts',
  nodeConversationProject: 'lib/orafo/node-conversation-context.ts', scriptConversationFingerprint: 'lib/orafo/node-conversation-context.ts', originalNodeRunContext: 'lib/orafo/node-conversation-context.ts',
  emptySetterBrief: 'lib/orafo/script-setter-brief.ts', canvasSetterRequest: 'lib/orafo/script-setter-brief.ts', api: 'lib/orafo/http.ts', OrafoApiError: 'lib/orafo/http.ts', getRun: 'lib/orafo/runtime.ts',
  setterAudiences: 'lib/orafo/script-setter-brief.ts', setterRoles: 'lib/orafo/script-setter-brief.ts', setterEras: 'lib/orafo/script-setter-brief.ts', setterHooks: 'lib/orafo/script-setter-brief.ts', setterLooks: 'lib/orafo/script-setter-brief.ts', setterStructures: 'lib/orafo/script-setter-brief.ts', scriptCategories: 'lib/orafo/script-classification.ts',
  findNode: 'lib/studio.ts',
};
let entry = Object.entries(modulePaths).map(([symbol, relative]) => `export { ${symbol} } from ${JSON.stringify(path.join(baseline, 'web', relative))};`).join('\n');
for (const symbol of ['workspaceContextHash', 'workspaceContext']) {
  const declaration = parsedWorkbench.statements.find(node => ts.isImportDeclaration(node) && node.importClause?.namedBindings && ts.isNamedImports(node.importClause.namedBindings) && node.importClause.namedBindings.elements.some(item => item.name.text === symbol));
  assert.ok(declaration, symbol);
  const member = declaration.importClause.namedBindings.elements.find(item => item.name.text === symbol);
  entry += `\nexport { ${member.propertyName?.text ?? symbol} as ${symbol} } from ${JSON.stringify(declaration.moduleSpecifier.text)};`;
}
const result = await build({ configFile: false, envDir: false, root: repository, cacheDir: path.join(output, 'vite-cache'), logLevel: 'silent', resolve: { alias: { '@': path.join(baseline, 'web'), zod: path.join(repository, '.local/script-setter-confirm-20261029/dependencies/zod') } }, ssr: { noExternal: true }, plugins: [{ name: 'frozen-legacy-runtime', resolveId(id) { if (id === 'virtual:legacy-submit-runtime') return '\0legacy-submit-runtime.ts'; }, load(id) { if (id === '\0legacy-submit-runtime.ts') return entry; } }], build: { ssr: true, write: false, minify: false, rolldownOptions: { input: 'virtual:legacy-submit-runtime', output: { format: 'es' } } } });
const bundle = (Array.isArray(result) ? result : [result]).flatMap(item => item.output).find(item => item.type === 'chunk' && item.isEntry);
assert.ok(bundle, 'Vite must return one actual legacy runtime entry');
const moduleFile = path.join(output, 'actual-legacy-runtime.mjs');
fs.writeFileSync(moduleFile, bundle.code);
export const runtime = await import(pathToFileURL(moduleFile).href);
const proof = { phase, componentSource: source, frozenRuntimeSource: baseline, workbenchSHA256: sha(workbenchText), nodePromptSHA256: sha(promptText), runtimeSHA256: sha(bundle.code), runtimeInputs: Object.keys(bundle.modules).filter(file => fs.existsSync(file) && fs.statSync(file).isFile()).map(absolute => ({ path: absolute, sha256: sha(fs.readFileSync(absolute)) })), extracted: { sendScriptInstruction: sha(namedFunction(parsedWorkbench, 'sendScriptInstruction')), beforeCreate: sha(beforeCreateText), setterConfirm: sha(confirmText), onScriptAsk: sha(forwardText) } };
let pinnedRuntimeInputs = 0;
for (const input of proof.runtimeInputs) {
  const relative = path.relative(baseline, input.path).replaceAll('\\', '/');
  if (!relative.startsWith('../') && !path.isAbsolute(relative)) { assert.equal(input.sha256, baselinePins.get(relative), `Frozen runtime drift: ${relative}`); pinnedRuntimeInputs++; }
  else assert.ok(!input.path.replaceAll('\\', '/').includes('/orafo/web/'), 'Canonical product-source fallback is forbidden');
}
assert.ok(pinnedRuntimeInputs >= 8, 'The actual legacy bridge/request stack must be bundled');
proof.baselineSealSHA256 = sha(baselineSealBytes); proof.pinnedRuntimeInputs = pinnedRuntimeInputs;
fs.writeFileSync(path.join(output, 'source-proof.json'), JSON.stringify(proof, null, 2) + '\n');

export class MemoryStorage {
  rows = new Map();
  get length() { return this.rows.size; }
  key(index) { return [...this.rows.keys()][index] ?? null; }
  getItem(key) { return this.rows.get(key) ?? null; }
  setItem(key, value) { this.rows.set(key, String(value)); }
  removeItem(key) { this.rows.delete(key); }
}
const id = number => `10000000-0000-4000-8000-${String(number).padStart(12, '0')}`;
const now = '2026-10-29T00:00:00.000Z';
export const ids = { authority: id(1), workspace: id(2), actor: id(3), project: id(4), branch: id(5), script: id(6), thread: id(7) };
const scope = { schemaVersion: 1, authorityId: ids.authority, dataEpoch: '1', workspaceId: ids.workspace, actorId: ids.actor, accessEpoch: '1', serverTime: now };
const textManifest = { kind: 'text-only', references: [], attachments: [] };
const tick = () => new Promise(resolve => setTimeout(resolve, 0));

export async function harness({ firstThread = false, ordinary = '', canvas = true, canvasSurface = 'canvas', rebindLoading = false, outcome = 'succeeded', capabilities, mode = 'general', recipe = { categoryId: 'guofeng', picked: [], ask: '请写一场隔离练习', brief: runtime.emptySetterBrief() } } = {}) {
  assert.ok(['general', 'screenwriter'].includes(mode));
  runtime.clearSessionScope();
  runtime.activateSessionScope({ role: 'owner', csrfToken: 'synthetic-only', workspace: { id: ids.workspace, name: '隔离', role: 'owner' }, user: { id: ids.actor, name: '隔离', role: 'owner' } });
  const originalFetch = globalThis.fetch;
  const calls = [], draftCalls = [], errors = [], busy = [], jobs = [], commits = [], views = [], runs = new Map(), captures = [], clears = [], copies = [], submittedArguments = [], bridgeErrors = [], ensureCalls = [], stageErrors = [];
  const localStorage = new MemoryStorage(), pointerStorage = new MemoryStorage(), setterErrors = [];
  let currentHead = firstThread ? null : head(ids.thread), captured = null, capabilitiesHook = capabilities, serial = 100, sendPending;
  function head(thread) { return { id: thread, workspaceId: ids.workspace, projectId: ids.project, branchId: ids.branch, targetObjectId: ids.script, targetTitle: '隔离文稿', targetKind: 'script', title: '隔离话题', headOrder: '0', sourceAvailable: true, readOnly: false, coverage: 'complete', createdAt: now, updatedAt: now }; }
  const response = (body, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
  globalThis.fetch = async (input, init = {}) => {
    const url = new URL(String(input), 'http://offline.invalid');
    assert.equal(url.origin, 'http://offline.invalid', 'No network origin is allowed');
    assert.ok(url.pathname.startsWith('/api/v1/'), 'Unexpected transport prefix');
    const pathname = url.pathname.slice('/api/v1'.length), method = init.method ?? 'GET', body = init.body ? JSON.parse(init.body) : undefined;
    calls.push({ method, path: pathname, query: url.search, ...(body ? { body } : {}) });
    if (method === 'GET' && pathname === '/runtime/capabilities') { await capabilitiesHook?.(); return response({ capabilities: [{ id: 'text.generate', available: true }] }); }
    if (pathname === '/runtime/node-conversations' && method === 'GET') return response({ conversations: currentHead ? [currentHead] : [], nextCursor: null });
    if (pathname === '/runtime/node-conversations' && method === 'POST') { assert.equal(body.projectId, ids.project); assert.equal(body.branchId, ids.branch); assert.equal(body.targetObjectId, ids.script); currentHead = head(body.id); return response({ conversation: currentHead }); }
    if (method === 'GET' && currentHead && pathname === `/runtime/node-conversations/${currentHead.id}`) return response({ conversation: currentHead, turns: [], olderCursor: null });
    if (method === 'GET' && /\/turns\/by-run\//.test(pathname)) return response({ code: 'not_found', message: 'synthetic missing receipt' }, 404);
    if (pathname === '/runtime/runs' && method === 'POST') {
      assert.equal(body.projectId, ids.project); assert.equal(body.branchId, ids.branch); assert.equal(body.targetObjectId, ids.script); assert.equal(body.modality, 'text');
      assert.deepEqual(body.budget, { maxSteps: 1, maxImages: 0, maxAudio: 0, maxVideos: 0, maxOutputTokens: 12000, maxDurationSeconds: 300 });
      assert.equal(Object.hasOwn(body, 'origin'), false); assert.equal(Object.hasOwn(body, 'scriptSetter'), false);
      const run = { id: body.id, state: outcome, planRevision: 1, modality: 'text', goal: body.goal, scope: { projectId: ids.project, branchId: ids.branch, objectIds: [ids.script] }, nodeConversation: { threadId: body.nodeConversation.threadId, turnId: body.id }, result: outcome === 'succeeded' ? { text: JSON.stringify({ reply: '隔离零模型回执', document: null, issues: [] }) } : null, createdAt: now, updatedAt: now };
      runs.set(run.id, run); return response(run);
    }
    if (method === 'GET' && /^\/runtime\/runs\/[0-9a-f-]+$/.test(pathname)) { const run = runs.get(pathname.split('/').at(-1)); assert.ok(run, 'Only the original fixture Run can be read'); return response(run); }
    throw new Error(`Unrecognized offline API: ${method} ${pathname}`);
  };
  const cacheNamespace = runtime.cacheScopeNamespace(scope);
  const project = { id: ids.project, title: '隔离工程', kind: 'agent', prompt: '', ratio: '16:9', style: '', cover: '', favorite: false, characters: [], scenes: [], shots: [], script: { id: ids.script, title: '文稿', prompt: '', image: '', messages: [], scriptStudio: { mode, section: 'outline' } }, updatedAt: 0 };
  assert.equal(runtime.findNode(project, ids.script)?.kind, 'script', 'The fixture must satisfy the actual legacy story-card contract');
  const scriptDraftStore = { current: null }, assistantDraftStores = { current: new Map() };
  const draftRows = new Map();
  async function makeView(threadId, input, { loading = false, manifest = textManifest, surface = 'canvas' } = {}) {
    const localScope = { namespace: cacheNamespace, projectId: ids.project, branchId: ids.branch, targetId: ids.script, threadId, surface };
    const local = new runtime.LocalConversationDraftStore(localScope, localStorage, 'same-document-writer', Date.now, manifest);
    if (input && !local.getSnapshot().text) local.setText(input);
    const target = { kind: 'node', projectId: ids.project, branchId: ids.branch, targetObjectId: ids.script, ...(threadId === 'new' ? {} : { threadId }) }, key = JSON.stringify(target);
    if (!draftRows.has(key)) draftRows.set(key, input ? { id: id(serial++), ...scope, scope: target, text: input, revision: '1', classification: 'user_input', sourceRefs: [], deviceId: id(50), updatedAt: now } : null);
    const http = { request: async (method, route, body) => {
      assert.match(route, /^\/cache\/drafts(?:\?|$)/); assert.ok(['GET', 'PUT'].includes(method)); draftCalls.push({ method, path: route, body });
      if (method === 'GET') return { draft: draftRows.get(key) };
      const old = draftRows.get(key), row = { id: old?.id ?? id(serial++), ...scope, scope: target, text: body.text, revision: String(Number(old?.revision ?? 0) + 1), classification: body.classification, sourceRefs: body.sourceRefs, deviceId: body.deviceId, updatedAt: now }; draftRows.set(key, row); return { draft: row };
    } };
    const remote = new runtime.InputDraftClient(scope, target, { http, storage: new MemoryStorage(), deviceId: id(50), debounceMs: -1, pollMs: -1 });
    remote.activate(); const bridge = new runtime.ConversationDraftSyncBridge(local, remote, true); bridge.activate();
    for (const [method, log] of [['captureSubmission', captures], ['clearAccepted', clears], ['copyToThread', copies], ['assertSubmissionSources', []]]) { const original = bridge[method]; bridge[method] = (...args) => { log.push({ scope: { ...bridge.scope }, args }); try { return original(...args); } catch (error) { bridgeErrors.push({ method, message: error.message }); throw error; } }; }
    const view = { local, remote, bridge }; views.push(view); if (!loading) { await remote.initialize(); await tick(); assert.equal(bridge.getState().server.canSubmit, true, 'The synthetic initial server draft must be genuinely ready: ' + JSON.stringify(remote.getSnapshot())); } return view;
  }
  const initialThread = firstThread ? 'new' : ids.thread;
  const scriptView = await makeView(initialThread, ordinary); scriptDraftStore.current = scriptView.bridge;
  if (canvas) assistantDraftStores.current.set(ids.script, (await makeView(initialThread, ordinary, { surface: canvasSurface })).bridge);
  await tick();
  const beforeCreate = expressionFactory(beforeCreateText, { assistantDraftStores, scriptDraftStore, draft: project, cacheNamespace, branchId: ids.branch, conversationDraftScopeKey: runtime.conversationDraftScopeKey });
  const history = new runtime.NodeConversationHistoryClient(ids.project, ids.branch, cacheNamespace, runtime.api, pointerStorage, 2 ** 30, beforeCreate);
  await history.initialize(ids.script);
  const realPrepare = history.prepare; history.prepare = async (...args) => { try { return await realPrepare(...args); } catch (error) { stageErrors.push({ stage: 'prepare', message: error.message }); throw error; } };
  let rebind;
  history.subscribe(() => {
    if (!firstThread || !rebindLoading || rebind || !history.getSnapshot().detail) return;
    rebind = (async () => {
      for (const view of views) { view.bridge.dispose(); view.remote.dispose(); }
      const threadId = history.getSnapshot().detail.conversation.id;
      const left = await makeView(threadId, ordinary, { loading: true }); scriptDraftStore.current = left.bridge;
      if (canvas) assistantDraftStores.current.set(ids.script, (await makeView(threadId, ordinary, { loading: true, surface: canvasSurface })).bridge);
    })();
  });
  const projectRef = { current: project }, controllerRef = { current: null }, frozenConversationMessages = { current: new Map() };
  const env = { scriptTask: controllerRef, lifetimeSignal: undefined, selectedLegacy: null, projectRef, scriptDraftStore, assistantDraftStores, conversationDraftScopeKey: runtime.conversationDraftScopeKey,
    textTaskHistory: { list: () => [], put() {}, update() {}, refresh: async () => {} }, isTextTaskActive: () => true, toast: { info() {} }, setScriptError: message => errors.push(message), setScriptBusy: value => busy.push(value), setJob: (...args) => jobs.push(args),
    bindWorkbenchLifetime: functionFactory(namedFunction(parsedWorkbench, 'bindWorkbenchLifetime'), 'bindWorkbenchLifetime', {}),
    conversationScopeCurrent: () => true, nodeHistory: { client: history }, frozenConversationMessages, cachedConversationThreads: { current: new Map() },
    nodeConversationContext: runtime.nodeConversationContext, nodeConversationProject: runtime.nodeConversationProject, workspaceContext: runtime.workspaceContext, scriptContextFingerprint: runtime.scriptConversationFingerprint, workspaceContextHash: runtime.workspaceContextHash,
    requestScriptReply: runtime.requestScriptReply, branchId: ids.branch, getRun: runtime.getRun, originalNodeRunContext: runtime.originalNodeRunContext, onEnsureCard: async cardId => { assert.equal(cardId, ids.script); ensureCalls.push(cardId); },
    commit: value => { commits.push(value); projectRef.current = value; },
  };
  env.conversationContext = functionFactory(namedFunction(parsedWorkbench, 'conversationContext'), 'conversationContext', env);
  for (const name of ['conversationContext', 'scriptContextFingerprint', 'workspaceContextHash', 'requestScriptReply']) {
    const actual = env[name]; env[name] = (...args) => { try { const value = actual(...args); return value?.then ? value.catch(error => { stageErrors.push({ stage: name, message: error.message }); throw error; }) : value; } catch (error) { stageErrors.push({ stage: name, message: error.message }); throw error; } };
  }
  const send = functionFactory(namedFunction(parsedWorkbench, 'sendScriptInstruction'), 'sendScriptInstruction', env);
  const forwarded = expressionFactory(forwardText, { sendScriptInstruction: (...args) => { submittedArguments.push(args); sendPending = send(...args); return sendPending; } });
  const submit = expressionFactory(confirmText, { props: { scriptBusy: false, onScriptAsk: forwarded }, ...recipe, canvasSetterRequest: runtime.canvasSetterRequest, toast: { info() {} }, setSetterError: message => setterErrors.push(message) });
  return {
    calls, draftCalls, errors, busy, jobs, commits, views, captures, clears, copies, submittedArguments, history, project, scriptDraftStore, assistantDraftStores, localStorage, runs,
    get runPosts() { return calls.filter(call => call.method === 'POST' && call.path === '/runtime/runs'); },
    get topicPosts() { return calls.filter(call => call.method === 'POST' && call.path === '/runtime/node-conversations'); },
    get pending() { return history.getSnapshot().pending; },
    async submitSetter() { submit(); await sendPending; await rebind; await tick(); },
    submitOrdinary: instruction => send(instruction, 'general'),
    async changeCurrentDraftManifest() { const next = await makeView(history.getSnapshot().detail.conversation.id, ordinary, { manifest: { kind: 'node', targetId: ids.script, targetAvailable: true, references: [], attachments: [] } }); scriptDraftStore.current = next.bridge; },
    setCapabilitiesHook: callback => { capabilitiesHook = callback; },
    async resumeOriginal() { const run = this.runPosts[0]?.body; assert.ok(run); return runtime.requestScriptReply({ project, branchId: ids.branch, instruction: run.nodeConversation.instruction, mode: 'general', section: 'outline', signal: new AbortController().signal, resumeId: run.id, nodeConversation: { threadId: run.nodeConversation.threadId, baseHead: '0' } }); },
    async close() { history.dispose(); for (const view of views) { view.bridge.dispose(); view.remote.dispose(); } globalThis.fetch = originalFetch; runtime.clearSessionScope(); await tick(); },
    diagnostics() { return { mode, recipe, topicPosts: this.topicPosts.length, runPosts: this.runPosts.length, captures: captures.length, clears: clears.length, ensureCalls, bridgeErrors, stageErrors, copyScopes: copies.map(row => runtime.conversationDraftScopeKey(row.scope)), currentDraftReady: scriptDraftStore.current.getState().server.canSubmit, ordinaryTexts: views.map(view => view.local.getSnapshot().text), pendingIds: this.pending.map(row => row.runId), errors, setterErrors, transport: calls.map(({ method, path }) => ({ method, path })) }; },
  };
}
