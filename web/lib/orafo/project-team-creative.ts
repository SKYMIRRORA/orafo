import { cacheScopeNamespace, type CacheScope } from './cache/scope';
import { teamReferenceOptions, teamRefKey, validTeamRef, type TeamExecutionRef, type TeamItem, type TeamRef, type TeamScope, type TeamSnapshot } from './project-collaboration';
import type { Snapshot } from './types';

/** A local navigation proposal. It contains no Run, approval, quote or private candidate payload. */
export type TeamCreativeNavigation = {
  version: 1; namespace: string; accessEpoch: string; workspaceId: string; actorId: string;
  projectId: string; branchId: string; itemId: string; itemRevision: number;
  title: string; goal: string; targets: TeamRef[]; protected: TeamRef[];
  returnTo: 'project-team';
};
export type TeamCreativeReturn = { id: string; navigation: TeamCreativeNavigation; execution?: TeamExecutionRef };
export type TeamCreativeDraft = { navigation: TeamCreativeNavigation; included: boolean };
const id = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const object = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v);
const positive = (v: unknown): v is number => Number.isSafeInteger(v) && Number(v) > 0;
const refs = (v: unknown): v is TeamRef[] => Array.isArray(v) && v.length <= 30 && v.every(validTeamRef);
const copyRefs = (values: TeamRef[]): TeamRef[] => values.map(({ kind, id, revision, sha256 }) => ({ kind, id, revision, ...(sha256 ? { sha256 } : {}) }));
const refIdentity = (value: TeamRef) => `${value.kind}:${value.id}`;
const sameRefs = (left: TeamRef[], right: TeamRef[]) => JSON.stringify(left.map(teamRefKey).sort()) === JSON.stringify(right.map(teamRefKey).sort());

export function parseTeamCreativeNavigation(value: unknown): TeamCreativeNavigation | null {
  if (!object(value) || value.version !== 1 || value.returnTo !== 'project-team' || typeof value.namespace !== 'string' || typeof value.accessEpoch !== 'string' || !value.accessEpoch ||
    !['workspaceId', 'actorId', 'projectId', 'branchId', 'itemId'].every(key => typeof value[key] === 'string' && id.test(value[key] as string)) ||
    !positive(value.itemRevision) || typeof value.title !== 'string' || value.title.length > 200 || typeof value.goal !== 'string' || !value.goal.trim() || value.goal.length > 2000 ||
    !refs(value.targets) || !value.targets.length || !refs(value.protected)) return null;
  const targetIds = value.targets.map(refIdentity), protectedIds = value.protected.map(refIdentity);
  if (new Set(targetIds).size !== targetIds.length || new Set(protectedIds).size !== protectedIds.length || targetIds.some(key => protectedIds.includes(key))) return null;
  return { version: 1, namespace: value.namespace, accessEpoch: value.accessEpoch, workspaceId: value.workspaceId as string, actorId: value.actorId as string,
    projectId: value.projectId as string, branchId: value.branchId as string, itemId: value.itemId as string, itemRevision: value.itemRevision,
    title: value.title, goal: value.goal, targets: copyRefs(value.targets), protected: copyRefs(value.protected), returnTo: 'project-team' };
}

export function parseTeamCreativeDraft(value: unknown): TeamCreativeDraft | null {
  if (!object(value) || typeof value.included !== 'boolean') return null;
  const navigation = parseTeamCreativeNavigation(value.navigation);
  return navigation ? { navigation, included: value.included } : null;
}

export const teamCreativeKey = (value: TeamCreativeNavigation) => JSON.stringify(value);

export function teamCreativeIdentityMatches(value: TeamCreativeNavigation, current: CacheScope | null, scope: TeamScope): boolean {
  return !!current && value.namespace === cacheScopeNamespace(current) && value.accessEpoch === current.accessEpoch && value.workspaceId === current.workspaceId && value.actorId === current.actorId &&
    value.projectId === scope.projectId && value.branchId === scope.branchId;
}

export function createTeamCreativeNavigation(current: CacheScope, scope: TeamScope, item: TeamItem): TeamCreativeNavigation {
  if (item.assigneeId !== current.actorId || item.acceptance !== 'accepted' || item.cancelled || item.state === 'completed') throw new Error('先接收本人负责的当前事项，再打开智能体协助。');
  const result = parseTeamCreativeNavigation({ version: 1, namespace: cacheScopeNamespace(current), accessEpoch: current.accessEpoch, workspaceId: current.workspaceId, actorId: current.actorId,
    ...scope, itemId: item.id, itemRevision: item.revision, title: item.title, goal: item.goal, targets: item.targets, protected: item.protected, returnTo: 'project-team' });
  if (!result) throw new Error('事项的固定范围无法核对，请重新读取原事项。');
  return result;
}

/** The existing rework contract operates on one script. Never silently retarget an arbitrary shot, take or clip. */
export function teamCreativeTargetProblem(item: Pick<TeamItem, 'targets'>, basis: Snapshot, targetId: string): string | null {
  const script = basis.entities.find(row => row.id === targetId && row.type === 'script');
  if (!script || !item.targets.length || item.targets.some(ref => ref.kind === 'entity' ? ref.id !== targetId :
    ref.kind === 'scriptDocument' ? !basis.scripts?.some(row => row.id === ref.id && row.entityId === targetId) : true))
    return '当前文字入口只处理这份剧本。此事项的目标包含其他对象，请回原对象的创作入口处理，不能改成整份剧本执行。';
  return null;
}

export function teamCreativeNavigationProblem(navigation: TeamCreativeNavigation, current: CacheScope | null, scope: TeamScope, team: TeamSnapshot, basis: Snapshot, targetId: string): string | null {
  const parsed = parseTeamCreativeNavigation(navigation);
  if (!parsed || !teamCreativeIdentityMatches(parsed, current, scope)) return '账号、工作室、权限范围或工程已变化，请回原事项重新打开；原输入保留。';
  if (team.projectId !== scope.projectId || team.branchId !== scope.branchId || basis.project.id !== scope.projectId || basis.project.branchId !== scope.branchId) return '原事项与当前工程分支无法核对。';
  const item = team.items.find(row => row.id === parsed.itemId);
  if (!item) return team.coverage.truncated ? '当前读取范围未包含原事项，请回协作核对；不能把缺页当作原事项已不存在。' : '当前未能读取原事项，请回协作核对权限和范围。';
  if (item.revision !== parsed.itemRevision || item.goal !== parsed.goal || !sameRefs(item.targets, parsed.targets) || !sameRefs(item.protected, parsed.protected))
    return '事项或目标/保护版本已变化，请回原事项核对后重新打开；没有使用新范围替换旧要求。';
  if (item.cancelled || item.state === 'completed' || item.assigneeId !== parsed.actorId || item.acceptance !== 'accepted') return '事项已取消、结束、改派或尚未接收，不能沿旧安排准备新任务。';
  const member = team.members.find(row => row.id === parsed.actorId);
  if (!member || !['owner', 'editor'].includes(member.role)) return '当前成员不能执行这件创作工作，请回协作核对；原输入保留。';
  const targetProblem = teamCreativeTargetProblem(item, basis, targetId);
  if (targetProblem) return targetProblem;
  const available = new Set(teamReferenceOptions(basis).map(row => row.key));
  if ([...parsed.targets, ...parsed.protected].some(ref => !available.has(teamRefKey(ref)))) return '事项的目标或保护对象已改版、移除或不可读，请回原事项重新核对固定范围。';
  return null;
}

export function teamCreativeInstruction(navigation: TeamCreativeNavigation, basis: Snapshot): string {
  const options = new Map(teamReferenceOptions(basis).map(row => [row.key, row.label]));
  const describe = (ref: TeamRef) => `${options.get(teamRefKey(ref)) || ref.kind}（${ref.kind} ${ref.id} v${ref.revision}）`;
  const result = [navigation.goal, `本次目标：${navigation.targets.map(describe).join('；')}`,
    navigation.protected.length ? `保持不变：${navigation.protected.map(describe).join('；')}` : '',
    '只提交待审文字候选。逐项说明变更与保护范围，不能自行采用或制作媒体。'].filter(Boolean).join('\n\n');
  if (result.length > 4000) throw new Error('事项要求与固定范围超过文字任务上限，请先收窄事项；现有草稿没有替换。');
  return result;
}

export function teamCreativeTaskGoal(navigation: TeamCreativeNavigation, basis: Snapshot, instruction: string): string {
  const goal = `${teamCreativeInstruction(navigation, basis)}\n\n补充要求（本页原有草稿）：\n${instruction}`;
  if (goal.length > 4000) throw new Error('事项范围与补充要求超过文字任务上限，请收窄后再准备；原草稿保留。');
  return goal;
}

/** Separate facts from their original objects; absence of a usage record is never an invented delivery state. */
export function teamTaskEvidence(item: TeamItem) {
  const inaccessible = item.executions.filter(row => !row.available).length;
  const waiting = item.executions.filter(row => row.available && ['waiting_external', 'interrupted', 'unknown'].includes(row.state)).length;
  const submission = item.submission;
  return {
    execution: item.executions.length ? `已关联 ${item.executions.length} 项原执行${inaccessible ? `，其中 ${inaccessible} 项详情当前不可读` : ''}${waiting ? `，${waiting} 项结果仍待核对` : ''}。执行完成不表示成果已采用。` : '还没有关联原任务；查看或关联不会启动模型。',
    submission: submission ? `${submission.current ? '已提交固定正式成果' : '提交来源已变化，旧提交保留'}，共 ${submission.refs.length} 项。` : '正式成果尚未提交；私人候选须先沿原入口采用保存。',
    review: submission ? `本事项局部审核：${({ approved: '已通过本轮审核', changes_requested: '需要修改', open: '等待指定审核人', pending: '等待指定审核人' } as Record<string, string>)[submission.reviewStatus] || '请核对本轮原决定'}。不替代项目正式审核。` : '还没有本次正式提交对应的局部审核。',
    usage: submission?.used ? `本次提交已有 ${submission.usageIds.length} 条实际使用引用，请到原作品核对。` : '尚未回读到本次提交的实际使用证据；审核通过不等于入片或交付。',
    blockers: [item.blockedReason, inaccessible ? '部分原执行详情不可读，请在自己的原任务中核对。' : '', waiting ? '保留原请求编号，先查询原结果，不重新派发。' : '', submission && !submission.current ? '成果来源已变化，旧审核不能替代新一版。' : ''].filter((value): value is string => !!value),
  };
}
