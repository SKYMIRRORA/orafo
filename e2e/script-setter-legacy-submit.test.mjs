import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import test from 'node:test';
import { harness, output, phase, ids, runtime } from './script-setter-legacy-submit.fixture.mjs';

const observations = [];
async function runCase(name, options, verify) {
  test(name, { concurrency: false }, async () => {
    const fixture = await harness(options);
    try { await verify(fixture); }
    finally { observations.push({ name, ...fixture.diagnostics() }); await fixture.close(); }
  });
}
test.after(() => fs.writeFileSync(path.join(output, 'observations.json'), JSON.stringify({ phase, observations, network: 'strict in-memory fetch only; no server, DB, authenticated request or provider call' }, null, 2) + '\n'));

await runCase('actual NodePrompt setter marker reaches Workbench; first new thread may replace current draft with a loading bridge', { firstThread: true, canvas: false, rebindLoading: true }, async fixture => {
  await fixture.submitSetter();
  assert.equal(fixture.topicPosts.length, 1, 'prepare must create the original topic before the submit boundary');
  assert.equal(fixture.scriptDraftStore.current.getState().server.canSubmit, false, 'the new ordinary draft bridge is really not ready');
  assert.equal(fixture.runPosts.length, 1, 'setter must not assert an unrelated new ordinary bridge at onRunPrepared');
  assert.equal(fixture.captures.length, 0, 'setter instruction is not ordinary composer input');
  assert.equal(fixture.clears.length, 0);
  assert.equal(fixture.submittedArguments[0][4], 'setter', 'both real callbacks must forward setter origin');
  assert.equal(fixture.runPosts[0].body.nodeConversation.threadId, fixture.topicPosts[0].body.id);
  assert.ok(fixture.errors.every(message => message === ''), 'successful isolated submission must not be mapped to a generic failure');
});

await runCase('two empty same-scope draft views do not create synthetic submissions or collide before the first topic', { firstThread: true, canvas: true }, async fixture => {
  await fixture.submitSetter();
  assert.equal(fixture.topicPosts.length, 1);
  assert.equal(fixture.runPosts.length, 1);
  assert.equal(fixture.captures.length, 0);
  assert.equal(fixture.copies.length, 1, 'beforeCreate copies one full original scope once');
  assert.equal([...fixture.localStorage.rows.values()].filter(value => { try { return JSON.parse(value).submission; } catch { return false; } }).length, 0);
  assert.ok(fixture.views.every(view => view.local.getSnapshot().text === ''));
});

await runCase('setter success preserves unrelated ordinary text and never ACK-clears either ordinary view', { ordinary: '仍需保留的普通未发送输入🙂\n第二行' }, async fixture => {
  await fixture.submitSetter();
  assert.equal(fixture.runPosts.length, 1);
  assert.equal(fixture.captures.length, 0);
  assert.equal(fixture.clears.length, 0);
  assert.ok(fixture.views.every(view => view.local.getSnapshot().text === '仍需保留的普通未发送输入🙂\n第二行'));
});

await runCase('first topic keeps nonempty ordinary text during a real loading-bridge transition', { firstThread: true, ordinary: '原普通稿绝不作为设定器submission消费', rebindLoading: true }, async fixture => {
  await fixture.submitSetter();
  assert.equal(fixture.topicPosts.length, 1);
  assert.equal(fixture.runPosts.length, 1);
  assert.ok(fixture.views.every(view => view.local.getSnapshot().text === '原普通稿绝不作为设定器submission消费'));
  assert.equal(fixture.clears.length, 0);
});

await runCase('ordinary writing still captures and clears only its accepted input', { ordinary: '请写一场隔离普通写作' }, async fixture => {
  await fixture.submitOrdinary('请写一场隔离普通写作');
  assert.equal(fixture.runPosts.length, 1);
  assert.ok(fixture.captures.length > 0);
  assert.ok(fixture.clears.length > 0);
  assert.ok(fixture.views.every(view => view.local.getSnapshot().text === ''));
});

await runCase('ordinary writing keeps its source guard when current draft manifest changes before onRunPrepared', { ordinary: '请写一场仍由原来源保护的普通稿' }, async fixture => {
  fixture.setCapabilitiesHook(() => fixture.changeCurrentDraftManifest());
  await fixture.submitOrdinary('请写一场仍由原来源保护的普通稿');
  assert.equal(fixture.runPosts.length, 0, 'ordinary source rejection must still happen before POST');
  assert.ok(fixture.captures.length > 0);
  assert.equal(fixture.clears.length, 0);
  assert.equal(fixture.scriptDraftStore.current.local.getSnapshot().text, '请写一场仍由原来源保护的普通稿');
  assert.ok(fixture.diagnostics().bridgeErrors.some(error => error.method === 'assertSubmissionSources'), 'The real bridge source assertion must be the refusal boundary');
  assert.ok(fixture.errors.some(Boolean));
});

await runCase('ordinary same-scope views do not collide when creating their first topic', { firstThread: true, ordinary: '请写一场普通首发', canvas: true }, async fixture => {
  await fixture.submitOrdinary('请写一场普通首发');
  assert.equal(fixture.topicPosts.length, 1);
  assert.equal(fixture.runPosts.length, 1);
  assert.equal(fixture.copies.length, 1, 'full scope deduplication also applies to ordinary first messages');
});

await runCase('distinct full draft scopes retain separate ordinary capture, source and acceptance handling', { firstThread: true, ordinary: '请写一场独立来源正控', canvasSurface: 'script' }, async fixture => {
  await fixture.submitOrdinary('请写一场独立来源正控');
  assert.equal(fixture.topicPosts.length, 1);
  assert.equal(fixture.runPosts.length, 1);
  assert.equal(fixture.captures.length, 2, 'different surface scopes cannot share a submission receipt');
  assert.equal(fixture.copies.length, 2);
  assert.ok(fixture.views.every(view => view.local.getSnapshot().text === ''));
});

await runCase('accepted unknown Run retains its original ID; repeats are refused and explicit recovery is GET-only', { ordinary: 'unknown时保留这份普通输入', outcome: 'waiting_external' }, async fixture => {
  await fixture.submitSetter();
  assert.equal(fixture.runPosts.length, 1);
  const original = fixture.runPosts[0].body.id;
  assert.deepEqual(fixture.pending.map(row => row.runId), [original]);
  await fixture.submitSetter();
  assert.equal(fixture.runPosts.length, 1, 'pending original Run forbids another dispatch');
  const boundary = fixture.calls.length;
  await assert.rejects(() => fixture.resumeOriginal(), /未知|没有明确回应/);
  assert.ok(fixture.calls.slice(boundary).some(call => call.method === 'GET' && call.path === `/runtime/runs/${original}`));
  assert.ok(fixture.calls.slice(boundary).every(call => call.method === 'GET'));
  assert.equal(fixture.runPosts.length, 1);
  assert.equal(fixture.calls.filter(call => /\/inputs$/.test(call.path)).length, 0, 'no automatic cancellation, resume input or additional approval');
  assert.ok(fixture.views.every(view => view.local.getSnapshot().text === 'unknown时保留这份普通输入'));
  assert.deepEqual(fixture.runPosts[0].body.budget, { maxSteps: 1, maxImages: 0, maxAudio: 0, maxVideos: 0, maxOutputTokens: 12000, maxDurationSeconds: 300 });
  assert.equal(fixture.runPosts[0].body.targetObjectId, ids.script);
});

// Resolve every screenshot choice against the actual frozen v1 catalogs. IDs
// are not copied from the current canonical/v2 implementation.
function idByName(catalog, name) {
  const matches = catalog.filter(choice => choice.name === name);
  assert.equal(matches.length, 1, `Exactly one frozen v1 choice must be named ${name}`);
  return matches[0].id;
}
const categoryId = idByName(runtime.scriptCategories, '男频规则');
const keywords = ['玄幻', '战神'];
assert.ok(keywords.every(word => runtime.scriptCategories.find(category => category.id === categoryId).keywords.includes(word)));
const screenshotRecipe = {
  categoryId, picked: keywords, ask: '',
  brief: {
    ...runtime.emptySetterBrief(),
    audience: ['男频'].map(name => idByName(runtime.setterAudiences, name)),
    roles: ['忠犬', '小人物'].map(name => idByName(runtime.setterRoles, name)),
    era: ['末世', '多时空穿越'].map(name => idByName(runtime.setterEras, name)),
    hooks: ['器物金手指', '专业碾压'].map(name => idByName(runtime.setterHooks, name)),
    look: idByName(runtime.setterLooks, '冷峻宫廷权谋'),
    structure: idByName(runtime.setterStructures, '三幕式'), span: 10,
  },
};
for (const mode of ['general', 'screenwriter']) {
  const ordinary = `设定器完整配方测试保留原普通输入🙂 ${mode}\n这份稿仍未发送`;
  await runCase(`screenshot full v1 recipe submits one scene in ${mode} despite 10-episode scale and a new loading draft bridge`, { firstThread: true, ordinary, rebindLoading: true, mode, recipe: screenshotRecipe }, async fixture => {
    await fixture.submitSetter();
    assert.equal(fixture.topicPosts.length, 1, 'one first topic is prepared');
    assert.equal(fixture.runPosts.length, 1, '10-episode scale is one scene in one Run, not ten calls or a prerequisite refusal');
    const run = fixture.runPosts[0].body;
    assert.equal(run.nodeConversation.creativeMode, mode);
    assert.equal(run.nodeConversation.threadId, fixture.topicPosts[0].body.id);
    assert.deepEqual(run.budget, { maxSteps: 1, maxImages: 0, maxAudio: 0, maxVideos: 0, maxOutputTokens: 12000, maxDurationSeconds: 300 });
    for (const name of ['男频规则', '玄幻、战神', '男频', '忠犬', '小人物', '末世', '多时空穿越', '器物金手指', '专业碾压', '冷峻宫廷权谋', '三幕式', '篇幅尺度是 10 集', '这一次只写一场可拍的分镜']) assert.ok(run.nodeConversation.instruction.includes(name), `actual request must retain ${name}`);
    assert.equal(run.nodeConversation.instruction.includes('补充：'), false, 'the actual screenshot has an empty extra note');
    assert.equal(fixture.captures.length, 0);
    assert.equal(fixture.clears.length, 0);
    assert.equal(fixture.copies.length, 1);
    assert.equal(fixture.scriptDraftStore.current.getState().server.canSubmit, false);
    assert.ok(fixture.views.every(view => view.local.getSnapshot().text === ordinary));
    const diagnostic = fixture.diagnostics();
    assert.deepEqual(diagnostic.bridgeErrors, []);
    assert.deepEqual(diagnostic.stageErrors, []);
    assert.ok(diagnostic.errors.every(message => message === ''));
    assert.ok(diagnostic.setterErrors.every(message => message === ''));
  });
}
