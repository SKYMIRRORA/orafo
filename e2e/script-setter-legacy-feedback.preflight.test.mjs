import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';
import path from 'node:path';
import { loadLegacyFixture } from './script-setter-legacy-feedback.build.mjs';
const fixtureConfig = loadLegacyFixture({ phase: 'green' });
const source = fs.readFileSync(path.join(fixtureConfig.candidate, 'web/components/workbench.tsx'), 'utf8');
const at = source.indexOf('async function sendScriptInstruction('), body = source.indexOf('{', at), end = source.indexOf('const controller = new AbortController();', body);
assert.ok(at >= 0 && body > at && end > body);
// Execute the actual production preflight statements, stopping before an AbortController or request can be created.
const preflight = new Function('state', `const {instruction,scriptTask,lifetimeSignal,selectedLegacy,resumedTask,setScriptError,projectRef,scriptDraftStore,assistantDraftStores,textTaskHistory,isTextTaskActive,toast}=state;${source.slice(body + 1, end)};return 'would_start';`);
function fixture(patch = {}) {
  const errors = [], notices = [];
  return { errors, notices, instruction: '原设定正文', scriptTask: { current: null }, lifetimeSignal: undefined, selectedLegacy: null, resumedTask: undefined,
    setScriptError: message => errors.push(message), projectRef: { current: { id: 'project', script: { id: 'script' } } }, scriptDraftStore: { current: null }, assistantDraftStores: { current: new Map() },
    textTaskHistory: { list: () => [] }, isTextTaskActive: () => true, toast: { info: message => notices.push(message) }, ...patch };
}
for (const [name, patch] of [['empty instruction', { instruction: '  ' }], ['pending controller despite a stale idle prop', { scriptTask: { current: { original: true } } }], ['expired page lifetime', { lifetimeSignal: { aborted: true } }]]) {
  test(name + ' stops before requests and sets an explicit inline error', () => {
    const state = fixture(patch), original = state.scriptTask.current;
    assert.equal(preflight(state), undefined); assert.equal(state.errors.length, 1); assert.ok(state.errors[0].length > 0); assert.equal(state.scriptTask.current, original);
  });
}
test('an active original Run is retained and directs the user to its existing record without re-dispatch', () => {
  const task = { runId: 'synthetic-original-run', cardId: 'script', state: 'waiting_external' };
  const state = fixture({ textTaskHistory: { list: () => [task] } });
  assert.equal(preflight(state), undefined); assert.equal(state.errors.length, 1); assert.match(state.errors[0], /原任务/); assert.equal(task.runId, 'synthetic-original-run'); assert.equal(task.state, 'waiting_external');
});
test('an ordinary valid request still reaches the unchanged controller boundary', () => {
  const state = fixture(); assert.equal(preflight(state), 'would_start'); assert.deepEqual(state.errors, []); assert.deepEqual(state.notices, []);
});
