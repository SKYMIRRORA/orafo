import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';
import { ProjectTaskEvidence } from '@/components/project-task-evidence';
import { ProjectTeamCreativeContext } from '@/components/project-team-creative-context';
import { cacheScopeNamespace, type CacheScope } from './cache/scope';
import { createTeamCreativeNavigation, parseTeamCreativeDraft, parseTeamCreativeNavigation, teamCreativeIdentityMatches, teamCreativeInstruction, teamCreativeNavigationProblem, teamCreativeTargetProblem, teamCreativeTaskGoal, teamTaskEvidence } from './project-team-creative';
import type { TeamItem, TeamSnapshot } from './project-collaboration';
import type { Snapshot } from './types';

const id = (n: number) => `93000000-0000-4000-8000-${String(n).padStart(12, '0')}`;
const verified: CacheScope = { schemaVersion: 1, authorityId: id(1), dataEpoch: '1', accessEpoch: '2', workspaceId: id(2), actorId: id(3), serverTime: '2026-10-26T00:00:00Z' };
const scope = { projectId: id(4), branchId: id(5) }, targetId = id(6), protectedId = id(7);
function item(): TeamItem { return { id: id(8), revision: 3, cycle: 1, title: '核对原稿停顿', goal: '保留原情节，只补可见行动。', createdBy: verified.actorId, assigneeId: verified.actorId, reviewerIds: [verified.actorId], targets: [{ kind: 'entity', id: targetId, revision: 4 }], protected: [{ kind: 'entity', id: protectedId, revision: 2 }], dependsOn: [], dueDate: '', completion: 'used', acceptance: 'accepted', state: 'accepted', cancelled: false, executions: [] }; }
function basis(): Snapshot { return { project: { id: scope.projectId, branchId: scope.branchId }, entities: [{ id: targetId, type: 'script', title: '剧本', revision: 4 }, { id: protectedId, type: 'character', title: '人物', revision: 2 }], scripts: [], takes: [], assets: [], clips: [] } as unknown as Snapshot; }
function team(original = item()): TeamSnapshot { return { ...scope, items: [original], members: [{ id: verified.actorId, name: '本人', role: 'editor' }], coverage: { limit: 100, returned: 1, truncated: false }, sharingBoundary: 'workspace' }; }
const check = (navigation = createTeamCreativeNavigation(verified, scope, item()), current = team(), snapshot = basis(), identity: CacheScope | null = verified) => teamCreativeNavigationProblem(navigation, identity, scope, current, snapshot, targetId);

describe('project assignment to original creative navigation', () => {
  it('copies a fixed navigation proposal without approval, execution or private payload fields', () => {
    const original = item(), navigation = createTeamCreativeNavigation(verified, scope, original);
    expect(check(navigation)).toBeNull(); expect(navigation.namespace).toBe(cacheScopeNamespace(verified));
    original.goal = '后来要求'; original.targets[0].revision = 99;
    expect(navigation.goal).toContain('保留原情节'); expect(navigation.targets[0].revision).toBe(4);
    const parsed = parseTeamCreativeNavigation({ ...navigation, approved: true, runId: id(90), payload: { private: 'secret' } });
    expect(parsed).toEqual(navigation); expect(JSON.stringify(parsed)).not.toMatch(/approved|runId|private|payload/);
  });
  it.each(['assignee', 'not accepted', 'cancelled', 'completed'])('does not create navigation for an ineligible assignment: %s', reason => {
    const original = item();
    if (reason === 'assignee') original.assigneeId = id(99);
    if (reason === 'not accepted') original.acceptance = 'pending';
    if (reason === 'cancelled') original.cancelled = true;
    if (reason === 'completed') original.state = 'completed';
    expect(() => createTeamCreativeNavigation(verified, scope, original)).toThrow('先接收');
  });
  it('keeps local inclusion intent distinct from any execution confirmation', () => {
    const navigation = createTeamCreativeNavigation(verified, scope, item());
    expect(parseTeamCreativeDraft({ navigation, included: false, approved: true })).toEqual({ navigation, included: false });
    expect(parseTeamCreativeDraft({ navigation, included: 'yes' })).toBeNull();
    expect(parseTeamCreativeNavigation({ ...navigation, itemRevision: 0 })).toBeNull();
    expect(parseTeamCreativeNavigation({ ...navigation, protected: navigation.targets })).toBeNull();
  });
  it.each(['actorId', 'workspaceId', 'authorityId', 'accessEpoch', 'dataEpoch'])('cannot carry navigation across a changed %s', key => {
    const navigation = createTeamCreativeNavigation(verified, scope, item());
    const changed = { ...verified, [key]: key.endsWith('Id') ? id(99) : 'new' };
    expect(teamCreativeIdentityMatches(navigation, changed, scope)).toBe(false);
    expect(check(navigation, team(), basis(), changed)).toContain('已变化');
  });
  it('blocks a foreign project or branch and unverified scope', () => {
    const navigation = createTeamCreativeNavigation(verified, scope, item());
    expect(teamCreativeIdentityMatches(navigation, verified, { ...scope, branchId: id(99) })).toBe(false);
    expect(check(navigation, team(), basis(), null)).toContain('已变化');
    const snapshot = basis(); snapshot.project.branchId = id(99); expect(check(navigation, team(), snapshot)).toContain('工程分支');
  });
  it.each(['revision', 'goal', 'target', 'protected', 'reassign', 'decline', 'cancel', 'complete', 'role'])('rechecks the current assignment before another preparation: %s', change => {
    const navigation = createTeamCreativeNavigation(verified, scope, item()), latest = team();
    if (change === 'revision') latest.items[0].revision++;
    if (change === 'goal') latest.items[0].goal += 'changed';
    if (change === 'target') latest.items[0].targets[0].revision++;
    if (change === 'protected') latest.items[0].protected[0].revision++;
    if (change === 'reassign') latest.items[0].assigneeId = id(99);
    if (change === 'decline') latest.items[0].acceptance = 'declined';
    if (change === 'cancel') latest.items[0].cancelled = true;
    if (change === 'complete') latest.items[0].state = 'completed';
    if (change === 'role') latest.members[0].role = 'viewer';
    expect(check(navigation, latest)).toBeTypeOf('string');
  });
  it('does not turn missing coverage into proof that the original assignment is gone', () => {
    const latest = team(); latest.items = []; latest.coverage.truncated = true;
    expect(check(undefined, latest)).toContain('缺页');
  });
  it.each(['target', 'protected', 'asset'])('rechecks actual source versions and bytes for %s', changed => {
    const original = item(), snapshot = basis();
    if (changed === 'asset') { original.protected = [{ kind: 'asset', id: id(20), revision: 1, sha256: 'a'.repeat(64) }]; snapshot.assets = [{ id: id(20), sha256: 'b'.repeat(64) }]; }
    else snapshot.entities.find(row => row.id === (changed === 'target' ? targetId : protectedId))!.revision++;
    const navigation = createTeamCreativeNavigation(verified, scope, original);
    expect(check(navigation, team(original), snapshot)).toContain('改版');
  });
  it('accepts the matching canonical script document and refuses to remap another object', () => {
    const snapshot = basis(), original = item(); snapshot.scripts = [{ id: id(21), entityId: targetId, revision: 5 } as never];
    original.targets = [{ kind: 'scriptDocument', id: id(21), revision: 5 }];
    expect(teamCreativeTargetProblem(original, snapshot, targetId)).toBeNull();
    expect(check(createTeamCreativeNavigation(verified, scope, original), team(original), snapshot)).toBeNull();
    for (const kind of ['take', 'clip', 'asset'] as const) expect(teamCreativeTargetProblem({ targets: [{ kind, id: targetId, revision: 4 }] }, snapshot, targetId)).toContain('不能改成整份剧本');
    original.targets = [{ kind: 'entity', id: protectedId, revision: 2 }];
    expect(teamCreativeTargetProblem(original, snapshot, targetId)).toContain('其他对象');
  });
  it('composes fixed scope with the existing draft without silently truncating either', () => {
    const navigation = createTeamCreativeNavigation(verified, scope, item()), draft = '自己的未发送草稿🌊';
    const goal = teamCreativeTaskGoal(navigation, basis(), draft);
    for (const value of [navigation.goal, targetId, protectedId, '保持不变', draft, '不能自行采用']) expect(goal).toContain(value);
    expect(draft).toBe('自己的未发送草稿🌊');
    expect(() => teamCreativeTaskGoal(navigation, basis(), 'x'.repeat(4000))).toThrow('超过');
    expect(teamCreativeInstruction(navigation, basis())).not.toContain('approve');
  });
});

describe('task evidence and navigation presentation', () => {
  it('keeps execution, formal submission, local review and actual use separate', () => {
    const original = item();
    original.executions = [{ planId: id(30), taskId: id(31), generation: 2, actorId: verified.actorId, profile: 'drama-agents-v1', role: 'episode_writer', name: '编剧', state: 'succeeded', available: true }];
    const evidence = teamTaskEvidence(original);
    expect(evidence.execution).toContain('不表示成果已采用'); expect(evidence.submission).toContain('尚未提交'); expect(evidence.usage).toContain('尚未回读');
    const html = renderToStaticMarkup(createElement(ProjectTaskEvidence, { item: original }));
    for (const value of ['原执行', '正式成果', '局部审核', '作品使用']) expect(html).toContain(value);
    expect(html).not.toContain('已交付'); expect(html).not.toContain('已人工采用');
  });
  it('keeps unknown requests, inaccessible details and changed submitted sources explicit', () => {
    const original = item();
    original.executions = [{ planId: id(30), taskId: id(31), generation: 1, actorId: id(32), profile: '', role: '', name: '', state: 'unknown', available: false }];
    original.submission = { id: id(40), submittedBy: verified.actorId, refs: original.targets, note: '', roundId: id(41), reviewStatus: 'approved', decisions: [], current: false, used: false, usageIds: [] };
    const evidence = teamTaskEvidence(original);
    expect(evidence.execution).toContain('不可读'); expect(evidence.submission).toContain('已变化'); expect(evidence.review).toContain('不替代项目正式审核');
    expect(evidence.blockers.join(' ')).toContain('旧审核不能替代'); expect(evidence.usage).not.toContain('已入片');
    original.executions[0].available = true; expect(teamTaskEvidence(original).blockers.join(' ')).toContain('不重新派发');
  });
  it('shows escaped navigation and explicit material inclusion without invoking actions during display', () => {
    const navigation = createTeamCreativeNavigation(verified, scope, item()); navigation.title = '<script>原事项</script>';
    const onInclude = vi.fn(), onClear = vi.fn(), onReturn = vi.fn();
    const html = renderToStaticMarkup(createElement(ProjectTeamCreativeContext, { navigation, included: false, problem: '原事项需核对', busy: false, saved: true, onInclude, onClear, onReturn }));
    expect(html).toContain('&lt;script&gt;'); expect(html).not.toContain('<script>');
    for (const value of ['核对并加入这次准备', '本页原有要求', '打开这里不会执行', '返回项目协作', '原事项需核对']) expect(html).toContain(value);
    expect(onInclude).not.toHaveBeenCalled(); expect(onReturn).not.toHaveBeenCalled(); expect(onClear).not.toHaveBeenCalled();
  });
});
