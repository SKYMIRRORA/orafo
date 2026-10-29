import type { PersonalRuntimeScope } from './personal-agent-runtime';

export type MemberTargets = { projectId: string; branchId: string; entities: { id: string; type: string; title: string; revision: number }[] };
const record = (value: unknown): value is Record<string, unknown> => !!value && typeof value === 'object' && !Array.isArray(value);
const id = (value: unknown): value is string => typeof value === 'string' && /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/.test(value);

/** Read the actual project response; never substitute another project's targets. */
export function memberTargetsFromSnapshot(value: unknown, projectId: string): MemberTargets {
  if (!record(value) || !record(value.project) || value.project.id !== projectId || !id(projectId) || !id(value.project.branchId) || !Array.isArray(value.entities)) throw new Error('项目与对象列表的身份无法核对，请重新读取。');
  const seen = new Set<string>();
  const entities = value.entities.map(entity => {
    if (!record(entity) || !id(entity.id) || seen.has(entity.id) || typeof entity.type !== 'string' || typeof entity.title !== 'string' || !Number.isSafeInteger(entity.revision) || Number(entity.revision) < 1) throw new Error('项目对象列表不完整，请重新读取。');
    seen.add(entity.id);
    return { id: entity.id, type: entity.type, title: entity.title, revision: Number(entity.revision) };
  });
  return { projectId, branchId: value.project.branchId, entities };
}

export function memberTargetProblem(scope: PersonalRuntimeScope | undefined, targets: MemberTargets | null, loading: boolean, error = ''): string | null {
  if (!scope?.projectId) return null;
  if (!targets) return scope.targetObjectId ? loading ? '正在核对原目标对象，请稍候。' : error || '原目标对象尚未核对，请重新读取或改为只讨论项目。' : null;
  if (targets.projectId !== scope.projectId) return scope.targetObjectId ? '原项目与目标尚未核对，请重新读取。' : null;
  if (scope.branchId && scope.branchId !== targets.branchId) return '项目当前方案已变化，请明确选择当前方案或重新指定对象。';
  if (scope.targetObjectId && !targets.entities.some(entity => entity.id === scope.targetObjectId)) return '原目标对象已不可用，请重新选择对象或改为只讨论项目。';
  return null;
}
