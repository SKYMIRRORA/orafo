import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { mkdtempSync, mkdirSync, readFileSync, realpathSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { evaluatePlan, formatDevelopmentPlan, inspectDevelopmentPlan, isFullBranchRef, isRepositoryPath, validatePlan } from './development-plan.mjs';

const A = 'a'.repeat(40), B = 'b'.repeat(40), C = 'c'.repeat(40);
const NOW = '2026-10-27T08:00:00+08:00';
const MASTER = 'refs/remotes/origin/master', BRANCH = 'refs/remotes/origin/codex/task';
const HANDOFF = 'docs/handoffs/task.md', REQUIREMENTS = 'docs/design/requirements.md';
const codes = values => values.map(value => value.code);
const script = fileURLToPath(new URL('./development-plan.mjs', import.meta.url));

function plan(extra = {}) {
  return { schemaVersion: 1, updatedAt: NOW, requirements: REQUIREMENTS, branchReviews: [], tasks: [], ...extra };
}
function task(extra = {}) {
  return { id: 'TASK-01', requirement: 'R-1026-07', state: 'active', owner: '集成人', machine: 'office', branch: BRANCH,
    handoff: HANDOFF, nextAction: '沿原任务核对后合入主线', updatedAt: NOW, ...extra };
}
function review(extra = {}) {
  return { ref: BRANCH, commit: B, disposition: 'superseded', reason: '旧实现已由主线的新实现替代，保留原历史',
    handoff: HANDOFF, reviewedAt: NOW, ...extra };
}
function snapshot(extra = {}) {
  return { refs: [{ ref: MASTER, commit: A }], masterCommit: A, machine: 'OFFICE', hasCommit: () => true,
    isAncestor: (ancestor, descendant) => ancestor === descendant, pathExists: () => true, requirementExists: () => true,
    hasTaskRecordAtCommit: () => true, ...extra };
}
function evaluate(value, state = snapshot()) { return evaluatePlan(value, state, { now: NOW }); }

test('aligned offline snapshot passes and leaves business progress in the authoritative requirements', () => {
  const value = plan(), state = snapshot(), before = JSON.stringify([value, state]);
  const report = evaluate(value, state);
  assert.equal(report.exitCode, 0); assert.equal(report.observedRefs, 1);
  assert.deepEqual(report.blockers, []); assert.deepEqual(report.tasks, []);
  assert.match(report.observation, /source ACK 是待外部校验的陈述记录/);
  assert.equal(JSON.stringify([value, state]), before);
});

test('new unmerged branch and a changed pinned branch block until reviewed at their actual tips', () => {
  const state = snapshot({ refs: [{ ref: MASTER, commit: A }, { ref: BRANCH, commit: B }] });
  assert.deepEqual(codes(evaluate(plan(), state).blockers), ['unreviewed-branch']);
  assert.equal(evaluate(plan({ branchReviews: [review()] }), state).exitCode, 0);
  state.refs[1].commit = C;
  const advanced = evaluate(plan({ branchReviews: [review()] }), state);
  assert.deepEqual(codes(advanced.blockers), ['branch-advanced-since-review']);
  assert.equal(advanced.branches[1].reviewed, false);
});

test('branch integration is computed by ancestry and cannot be asserted by a disposition', () => {
  const refs = [{ ref: MASTER, commit: A }, { ref: BRANCH, commit: B }];
  const integrated = snapshot({ refs, isAncestor: () => true });
  assert.equal(evaluate(plan(), integrated).exitCode, 0);
  assert.equal(evaluate(plan(), integrated).branches[1].integrated, true);
  const wrong = evaluate(plan({ branchReviews: [review({ disposition: 'integrated' })] }), snapshot({ refs }));
  assert.deepEqual(codes(wrong.blockers), ['branch-integration-not-proven']);
});

test('complete ref namespaces distinguish local and remote branches with ambiguous short labels', () => {
  const shadow = 'refs/heads/origin/master';
  const refs = [{ ref: MASTER, commit: A }, { ref: shadow, commit: B }];
  const report = evaluate(plan({ branchReviews: [review({ ref: shadow })] }), snapshot({ refs }));
  assert.equal(report.exitCode, 0); assert.equal(report.masterCommit, A);
  assert.equal(report.branches.find(value => value.ref === shadow).integrated, false);
  assert.equal(isFullBranchRef('origin/master'), false);
  assert.equal(isFullBranchRef(MASTER), true);
  assert.throws(() => validatePlan(plan({ tasks: [task({ branch: 'origin/master' })] })), /完整 Git 命名空间/);
});

test('same local master ref on two machines uses each actual pinned review and cannot attest the other machine', () => {
  const localMaster = 'refs/heads/master';
  const value = plan({ branchReviews: [review({ ref: localMaster, commit: B, machine: 'OFFICE' }), review({ ref: localMaster, commit: C, machine: 'HOME' })] });
  const office = snapshot({ refs: [{ ref: MASTER, commit: A }, { ref: localMaster, commit: B }], machine: 'OFFICE' });
  const home = snapshot({ refs: [{ ref: MASTER, commit: A }, { ref: localMaster, commit: C }], machine: 'HOME' });
  assert.equal(evaluate(value, office).exitCode, 0); assert.equal(evaluate(value, home).exitCode, 0);
  const wrongHome = evaluate(value, { ...home, refs: [{ ref: MASTER, commit: A }, { ref: localMaster, commit: B }] });
  assert.deepEqual(codes(wrongHome.blockers), ['branch-advanced-since-review']);
  const unknown = evaluate(value, { ...home, machine: 'UNREVIEWED' });
  assert.deepEqual(codes(unknown.blockers), ['unreviewed-branch']);
});

test('machine review takes precedence over a global fallback and other-machine refs do not become missing warnings', () => {
  const localMaster = 'refs/heads/master';
  const value = plan({ branchReviews: [review({ ref: localMaster, commit: B }), review({ ref: localMaster, commit: C, machine: 'HOME' }),
    review({ ref: 'refs/heads/office-only', machine: 'OFFICE' })] });
  const state = snapshot({ refs: [{ ref: MASTER, commit: A }, { ref: localMaster, commit: C }], machine: 'HOME' });
  const report = evaluate(value, state);
  assert.equal(report.exitCode, 0); assert.deepEqual(report.warnings, []);
  state.refs[1].commit = B;
  assert.deepEqual(codes(evaluate(value, state).blockers), ['branch-advanced-since-review']);
  assert.throws(() => validatePlan(plan({ branchReviews: [review({ machine: 'HOME' })] })), /origin 审阅使用全局/);
  assert.throws(() => validatePlan(plan({ branchReviews: [review({ ref: localMaster, machine: 'HOME' }), review({ ref: localMaster, machine: 'HOME' })] })), /同一机器范围内重复/);
});

test('an active pinned branch needs a named task while retained historic work invents no owner', () => {
  const state = snapshot({ refs: [{ ref: MASTER, commit: A }, { ref: BRANCH, commit: B }] });
  const current = plan({ branchReviews: [review({ disposition: 'active' })] });
  assert.deepEqual(codes(evaluate(current, state).blockers), ['active-branch-without-task']);
  current.tasks.push(task());
  assert.equal(evaluate(current, state).exitCode, 0);
  const retained = evaluate(plan({ branchReviews: [review({ disposition: 'retain' })] }), state);
  assert.equal(retained.exitCode, 0); assert.equal(retained.tasks.length, 0);
});

test('seven-day default reminders are separate from blockers and preserve the actionable next step', () => {
  const stale = task({ state: 'queued', updatedAt: '2026-10-19T00:00:00+08:00' });
  const report = evaluate(plan({ tasks: [stale] }));
  assert.equal(report.exitCode, 0);
  assert.deepEqual(codes(report.warnings), ['task-review-overdue']);
  assert.equal(report.tasks[0].reviewBy, '2026-10-25T16:00:00.000Z');
  assert.equal(report.tasks[0].nextAction, stale.nextAction);
});

test('active work has a daily reminder, blocked work keeps its explicit resumption condition without re-dispatch reminders', () => {
  const current = task({ updatedAt: '2026-10-25T00:00:00+08:00', owner: '待认领' });
  let report = evaluate(plan({ tasks: [current] }));
  assert.deepEqual(codes(report.warnings), ['task-owner-unassigned', 'task-review-overdue']);
  current.state = 'blocked'; current.blocker = '供应商原请求仍为 unknown'; current.resumeWhen = '取得原请求回执再继续';
  report = evaluate(plan({ tasks: [current] }));
  assert.deepEqual(codes(report.warnings), ['task-owner-unassigned']);
  assert.equal(report.tasks[0].resumeWhen, current.resumeWhen);
  assert.throws(() => validatePlan(plan({ tasks: [task({ state: 'blocked' })] })), /blocker/);
});

test('completed scheduling declarations never imply verified evidence and do not emit due reminders', () => {
  const report = evaluate(plan({ tasks: [task({ state: 'completed', updatedAt: '2026-10-01T00:00:00+08:00' })] }));
  assert.deepEqual(codes(report.warnings), ['completion-assertion-unverified']);
  assert.equal(report.tasks[0].recordedComplete, false);
});

test('a deliberate review deadline overrides the default interval', () => {
  const current = task({ updatedAt: '2026-10-01T00:00:00+08:00', reviewBy: '2026-10-28T00:00:00+08:00' });
  assert.deepEqual(evaluate(plan({ tasks: [current] })).warnings, []);
});

test('missing required handoffs block while missing local refs only report coverage limitations', () => {
  const state = snapshot({ pathExists: value => value !== HANDOFF });
  const report = evaluate(plan({ branchReviews: [review()], tasks: [task()] }), state);
  assert.equal(report.exitCode, 2);
  assert.equal(codes(report.blockers).filter(value => value === 'missing-document').length, 2);
  assert.deepEqual(codes(report.warnings), ['review-ref-not-observed']);
});

test('delivery must contain its source and exist on the observed GitHub master history', () => {
  const value = plan({ tasks: [task({ sourceCommit: B, deliveryCommit: C })] });
  const correct = snapshot({ isAncestor: (a, b) => a === b || (a === B && [A, C].includes(b)) || (a === C && b === A) });
  const report = evaluate(value, correct);
  assert.equal(report.exitCode, 0); assert.equal(report.tasks[0].sourceMerged, true);
  assert.equal(report.tasks[0].deliveryMerged, true); assert.equal(report.tasks[0].recordedComplete, true);
  assert.deepEqual(codes(evaluate(value).blockers), ['delivery-does-not-contain-source-on-master']);
  assert.equal(evaluate(value).tasks[0].recordedComplete, false);
});

test('delivery completion fails closed when the delivered task record cannot be verified', () => {
  const value = plan({ tasks: [task({ sourceCommit: A, deliveryCommit: A })] });
  for (const check of [undefined, () => false, () => 'true']) {
    const report = evaluate(value, snapshot({ hasTaskRecordAtCommit: check }));
    assert.deepEqual(codes(report.blockers), ['delivery-missing-task-record']);
    assert.equal(report.tasks[0].recordedComplete, false);
  }
});

test('wrong source acknowledgement blocks and source receipt never fulfills required visibility', () => {
  const current = task({ sourceCommit: A, deliveryCommit: A, requiredReceivers: ['home'],
    acknowledgements: [{ machine: 'home', commit: B, kind: 'source', receivedAt: NOW }], visibility: { required: true } });
  let report = evaluate(plan({ tasks: [current] }));
  assert.deepEqual(codes(report.blockers), ['receiver-ack-wrong-delivery']);
  assert.deepEqual(report.tasks[0].missingReceivers, ['home']);
  current.acknowledgements[0].commit = A;
  report = evaluate(plan({ tasks: [current] }));
  assert.equal(report.exitCode, 0); assert.equal(report.tasks[0].recordedComplete, false);
  assert.deepEqual(codes(report.warnings), ['awaiting-visibility-evidence']);
  assert.equal(report.tasks[0].visibilityRecorded, false);
  current.visibility = { required: true, evidence: HANDOFF, sourceCommit: A, observedAt: NOW };
  report = evaluate(plan({ tasks: [current] }));
  assert.equal(report.tasks[0].recordedComplete, true);
  assert.throws(() => validatePlan(plan({ tasks: [task({ acknowledgements: [{ machine: 'home', commit: A, receivedAt: NOW, kind: 'deployment' }] })] })), /只能登记 source/);
});

test('old or foreign visibility evidence cannot be assigned to a new source', () => {
  const current = task({ sourceCommit: A, deliveryCommit: A,
    visibility: { required: true, evidence: HANDOFF, sourceCommit: B, observedAt: NOW } });
  const report = evaluate(plan({ tasks: [current] }));
  assert.deepEqual(codes(report.blockers), ['visibility-source-mismatch']);
  assert.equal(report.tasks[0].recordedComplete, false);
});

test('ended tasks with proven source, delivery and receipt do not generate stale reminders', () => {
  const old = task({ updatedAt: '2026-10-01T00:00:00+08:00', sourceCommit: A, deliveryCommit: A,
    requiredReceivers: ['home'], acknowledgements: [{ machine: 'home', commit: A, kind: 'source', receivedAt: '2026-10-02T00:00:00+08:00' }] });
  const report = evaluate(plan({ tasks: [old] }));
  assert.equal(report.exitCode, 0); assert.equal(report.tasks[0].recordedComplete, true); assert.deepEqual(report.warnings, []);
});

test('future timestamps and unavailable commits cannot manufacture completed work', () => {
  const future = '2026-11-01T00:00:00Z';
  const value = plan({ tasks: [task({ sourceCommit: B, deliveryCommit: B,
    acknowledgements: [{ machine: 'home', commit: B, kind: 'source', receivedAt: future }] })] });
  const report = evaluate(value, snapshot({ hasCommit: value => value !== B }));
  assert.deepEqual(codes(report.blockers), ['source-commit-unavailable', 'delivery-commit-unavailable', 'future-receiver-ack']);
  assert.equal(report.tasks[0].recordedComplete, false);
});

test('plan validation rejects traversal, controls, duplicate IDs and command-like incomplete refs', () => {
  for (const unsafe of ['../outside.md', 'docs/../outside.md', 'C:/private.md', '\\\\host\\share', 'docs\\a.md', '/tmp/a.md', 'docs/a.md\n']) assert.equal(isRepositoryPath(unsafe), false, unsafe);
  assert.equal(isRepositoryPath('docs/交接.md'), true);
  for (const unsafe of ['--upload-pack=evil', 'refs/heads/a..b', 'refs/heads/a.lock', 'refs/heads/a\n', 'refs/heads/.hidden', 'refs/heads/a@{x}']) assert.equal(isFullBranchRef(unsafe), false, unsafe);
  assert.throws(() => validatePlan(plan({ tasks: [task(), task()] })), /id 无效或重复/);
  assert.throws(() => validatePlan(plan({ tasks: [task({ owner: '' })] })), /owner/);
  assert.throws(() => validatePlan(plan({ tasks: [task({ sourceCommit: 'abcd' })] })), /完整的小写/);
  assert.throws(() => validatePlan(plan({ tasks: [task({ handoff: '../outside.md' })] })), /Markdown 相对路径/);
  assert.throws(() => validatePlan(plan({ branchReviews: [review(), review()] })), /ref 在同一机器范围内重复/);
});

const git = (directory, ...args) => execFileSync('git', args, { cwd: directory, windowsHide: true, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] }).trim();
function fixture(t) {
  const root = realpathSync.native(mkdtempSync(path.join(tmpdir(), 'orafo-development-plan-'))), repo = path.join(root, 'repo');
  t.after(() => {
    const resolved = realpathSync.native(root);
    assert.equal(path.dirname(resolved), realpathSync.native(tmpdir()));
    assert.ok(path.basename(resolved).startsWith('orafo-development-plan-'));
    rmSync(resolved, { recursive: true, force: true });
  });
  mkdirSync(repo); git(repo, 'init', '-q', '-b', 'master');
  mkdirSync(path.join(repo, 'docs', 'development'), { recursive: true });
  mkdirSync(path.join(repo, 'docs', 'design'), { recursive: true });
  mkdirSync(path.join(repo, 'docs', 'handoffs'), { recursive: true });
  writeFileSync(path.join(repo, REQUIREMENTS), '# Original requirements\n| R-1026-07 | Original requirement |\n');
  writeFileSync(path.join(repo, HANDOFF), '# Original handoff\n');
  writeFileSync(path.join(repo, 'docs/development/plan.json'), JSON.stringify(plan()));
  git(repo, 'add', '--', 'docs'); git(repo, '-c', 'user.name=Plan Fixture', '-c', 'user.email=plan@example.invalid', '-c', 'core.hooksPath=', 'commit', '-qm', 'base');
  const base = git(repo, 'rev-parse', 'HEAD');
  git(repo, 'update-ref', MASTER, base);
  return { root, repo, base };
}

test('real Git CLI uses exact tracking ref despite shadow tag/local branch and changes no HEAD/index/refs', t => {
  const { repo, base } = fixture(t);
  git(repo, 'tag', 'origin/master', base); git(repo, 'branch', 'origin/master', base);
  const before = { head: git(repo, 'rev-parse', 'HEAD'), tree: git(repo, 'write-tree'), refs: git(repo, 'show-ref'), status: git(repo, 'status', '--porcelain') };
  const child = spawnSync(process.execPath, [script, '--check', '--json'], { cwd: repo, encoding: 'utf8', windowsHide: true, timeout: 20_000 });
  assert.equal(child.status, 0, child.stderr);
  const report = JSON.parse(child.stdout);
  assert.equal(report.masterCommit, base); assert.equal(report.masterRef, MASTER); assert.equal(report.observedRefs, 3);
  assert.deepEqual({ head: git(repo, 'rev-parse', 'HEAD'), tree: git(repo, 'write-tree'), refs: git(repo, 'show-ref'), status: git(repo, 'status', '--porcelain') }, before);
});

test('real Git detects an unknown remote branch without fetching or merging', t => {
  const { repo } = fixture(t);
  writeFileSync(path.join(repo, 'new.txt'), 'new\n'); git(repo, 'add', '--', 'new.txt');
  git(repo, '-c', 'user.name=Plan Fixture', '-c', 'user.email=plan@example.invalid', '-c', 'core.hooksPath=', 'commit', '-qm', 'next');
  git(repo, 'update-ref', BRANCH, 'HEAD');
  const report = inspectDevelopmentPlan(repo, { now: NOW });
  assert.equal(report.exitCode, 2); assert.equal(codes(report.blockers).includes('unreviewed-branch'), true);
});

test('repository document symlinks cannot read through to external files', t => {
  const { root, repo } = fixture(t), outside = path.join(root, 'outside');
  mkdirSync(outside); writeFileSync(path.join(outside, 'task.md'), 'do not read\n');
  // Directory junctions are available without developer mode on Windows.
  symlinkSync(outside, path.join(repo, 'docs', 'linked'), process.platform === 'win32' ? 'junction' : 'dir');
  const value = plan({ tasks: [task({ handoff: 'docs/linked/task.md' })] });
  writeFileSync(path.join(repo, 'docs/development/plan.json'), JSON.stringify(value));
  assert.throws(() => inspectDevelopmentPlan(repo, { now: NOW }), /链接超出仓库/);
  assert.equal(readFileSync(path.join(outside, 'task.md'), 'utf8'), 'do not read\n');
});

test('CLI environment failures and invalid plan JSON return bounded diagnostics without leaking file text', t => {
  const { repo } = fixture(t);
  writeFileSync(path.join(repo, 'docs/development/plan.json'), '{SECRET-FIXTURE');
  const result = spawnSync(process.execPath, [script, '--check', '--json'], { cwd: repo, encoding: 'utf8', windowsHide: true, timeout: 20_000 });
  assert.equal(result.status, 1); assert.equal(JSON.parse(result.stdout).exitCode, 1);
  assert.doesNotMatch(result.stdout + result.stderr, /SECRET-FIXTURE/);
});

test('offline validate-only works without remote refs and still rejects absent authoritative requirements', t => {
  const { repo } = fixture(t);
  git(repo, 'update-ref', '-d', MASTER);
  writeFileSync(path.join(repo, 'docs/development/plan.json'), JSON.stringify(plan({ tasks: [task()] })));
  const result = spawnSync(process.execPath, [script, '--validate-only', '--json'], { cwd: repo, encoding: 'utf8', windowsHide: true, timeout: 20_000 });
  assert.equal(result.status, 0, result.stderr);
  assert.equal(JSON.parse(result.stdout).mode, 'validate-only');
  assert.throws(() => inspectDevelopmentPlan(repo), /缺少准确/);
  writeFileSync(path.join(repo, REQUIREMENTS), '# No registered requirements\n');
  const report = inspectDevelopmentPlan(repo, { validateOnly: true });
  assert.deepEqual(codes(report.blockers), ['missing-authoritative-requirement']);
});

test('safe output redacts URL credentials and query values in scheduling prose', t => {
  const { repo } = fixture(t);
  writeFileSync(path.join(repo, 'docs/development/plan.json'), JSON.stringify(plan({ tasks: [task({ nextAction: '核对 https://user:SECRET_FIXTURE@example.invalid/task?token=PRIVATE_FIXTURE' })] })));
  const result = spawnSync(process.execPath, [script, '--check', '--json'], { cwd: repo, encoding: 'utf8', windowsHide: true, timeout: 20_000 });
  assert.equal(result.status, 0, result.stderr);
  assert.doesNotMatch(result.stdout, /SECRET_FIXTURE|PRIVATE_FIXTURE/);
  assert.match(result.stdout, /redacted/);
});

test('working tree handoff and plan statements cannot prove they were included in an older delivery', t => {
  const { repo, base } = fixture(t);
  const newHandoff = 'docs/handoffs/uncommitted-task.md';
  writeFileSync(path.join(repo, newHandoff), '# Only in working tree\n');
  const value = plan({ tasks: [task({ handoff: newHandoff, sourceCommit: base, deliveryCommit: base,
    requiredReceivers: ['home'], acknowledgements: [{ machine: 'home', commit: base, receivedAt: NOW, kind: 'source' }] })] });
  writeFileSync(path.join(repo, 'docs/development/plan.json'), JSON.stringify(value));
  const report = inspectDevelopmentPlan(repo, { now: NOW });
  assert.deepEqual(codes(report.blockers), ['delivery-missing-task-record']);
  assert.equal(report.tasks[0].recordedComplete, false);
});

test('source C then document delivery D then receipt E completes without any commit referring to itself', t => {
  const { repo, base: source } = fixture(t);
  const newHandoff = 'docs/handoffs/delivered-task.md';
  writeFileSync(path.join(repo, newHandoff), '# Handoff shipped with the source identity\n');
  const deliveredTask = task({ handoff: newHandoff, sourceCommit: source, requiredReceivers: ['home'] });
  const value = plan({ tasks: [deliveredTask] });
  writeFileSync(path.join(repo, 'docs/development/plan.json'), JSON.stringify(value));
  git(repo, 'add', '--', 'docs');
  git(repo, '-c', 'user.name=Plan Fixture', '-c', 'user.email=plan@example.invalid', '-c', 'core.hooksPath=', 'commit', '-qm', 'document delivery D');
  const delivery = git(repo, 'rev-parse', 'HEAD');
  assert.equal(JSON.parse(git(repo, 'show', `${delivery}:docs/development/plan.json`)).tasks[0].deliveryCommit, undefined);
  value.tasks[0] = { ...deliveredTask, state: 'completed', deliveryCommit: delivery,
    acknowledgements: [{ machine: 'home', commit: delivery, receivedAt: NOW, kind: 'source' }] };
  writeFileSync(path.join(repo, 'docs/development/plan.json'), JSON.stringify(value));
  git(repo, 'add', '--', 'docs/development/plan.json');
  git(repo, '-c', 'user.name=Plan Fixture', '-c', 'user.email=plan@example.invalid', '-c', 'core.hooksPath=', 'commit', '-qm', 'receipt E');
  const receipt = git(repo, 'rev-parse', 'HEAD'); git(repo, 'update-ref', MASTER, receipt);
  const report = inspectDevelopmentPlan(repo, { now: NOW });
  assert.equal(report.exitCode, 0); assert.equal(report.tasks[0].recordedComplete, true);
  assert.equal(value.tasks[0].deliveryCommit, delivery); assert.notEqual(delivery, receipt);
  value.tasks[0].sourceCommit = delivery;
  writeFileSync(path.join(repo, 'docs/development/plan.json'), JSON.stringify(value));
  const wrongSource = inspectDevelopmentPlan(repo, { now: NOW });
  assert.deepEqual(codes(wrongSource.blockers), ['delivery-missing-task-record']);
  assert.equal(wrongSource.tasks[0].recordedComplete, false);
});

test('text output names scheduling state and a blocked task resumption condition', () => {
  const report = evaluate(plan({ tasks: [task({ state: 'blocked', blocker: '原请求 unknown', resumeWhen: '原请求取得可信回执' })] }));
  const output = formatDevelopmentPlan({ ...report, planFile: 'docs/development/plan.json' });
  assert.match(output, /排程 blocked/); assert.match(output, /阻碍：原请求 unknown/); assert.match(output, /恢复条件：原请求取得可信回执/);
});
