import { describe, expect, it } from 'vitest';
import { memberTargetProblem, memberTargetsFromSnapshot } from './member-targets';

const projectId = '10000000-0000-4000-8000-000000000001';
const branchId = '20000000-0000-4000-8000-000000000001';
const targetId = '30000000-0000-4000-8000-000000000001';
const snapshot = { project: { id: projectId, branchId }, entities: [{ id: targetId, type: 'design', title: '原图文', revision: 4 }] };

describe('member target authority and explicit range changes', () => {
  it('keeps the real branch, target identity and revision from this project', () => {
    expect(memberTargetsFromSnapshot(snapshot, projectId)).toEqual({ projectId, branchId, entities: snapshot.entities });
    expect(() => memberTargetsFromSnapshot(snapshot, branchId)).toThrow('身份');
    expect(() => memberTargetsFromSnapshot({ ...snapshot, entities: [snapshot.entities[0], snapshot.entities[0]] }, projectId)).toThrow('不完整');
    expect(() => memberTargetsFromSnapshot({ ...snapshot, project: { ...snapshot.project, branchId: '' } }, projectId)).toThrow('身份');
  });
  it('blocks a restored target until it is verified and rejects branch drift or a removed object', () => {
    const scope = { projectId, branchId, targetObjectId: targetId };
    expect(memberTargetProblem(scope, null, true)).toContain('正在核对');
    const targets = memberTargetsFromSnapshot(snapshot, projectId);
    expect(memberTargetProblem(scope, targets, false)).toBeNull();
    expect(memberTargetProblem({ ...scope, branchId: targetId }, targets, false)).toContain('方案已变化');
    expect(memberTargetProblem(scope, { ...targets, entities: [] }, false)).toContain('原目标对象已不可用');
    expect(memberTargetProblem(scope, null, false, '读取失败')).toBe('读取失败');
  });
  it('allows project-only discussion after an object-list read failure without silently switching an existing branch', () => {
    expect(memberTargetProblem({ projectId, branchId }, null, false, '读取失败')).toBeNull();
    expect(memberTargetProblem(undefined, null, false)).toBeNull();
    const targets = memberTargetsFromSnapshot(snapshot, projectId);
    expect(memberTargetProblem({ projectId, branchId: targetId }, targets, false)).toContain('明确选择');
  });
});
