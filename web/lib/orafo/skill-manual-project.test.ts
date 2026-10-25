import { beforeEach, expect, it, vi } from 'vitest';
import { skills, type Project } from '../studio';
import { createManualSkillProject, manualSkillInput, pendingManualSkillIdea } from './skill-manual-project';
import { activateSessionScope, clearSessionScope } from './session-scope';
import type { Session } from './types';

const skill = skills.find(value => value.id === 'story-short')!;
const session: Session = { role: 'owner', user: { id: 'actor-a', name: 'A', role: 'owner' }, workspace: { id: 'workspace-a', name: 'A', role: 'owner' }, csrfToken: 'a' };
const projectId = 'e7e98e16-c5db-49a9-8657-8c9d7cc3a536', branchId = 'aa4ecd40-d6fa-46a1-a848-7649eb730cb9';
const input = manualSkillInput(skill, '原输入🎬');
const project = { id: projectId } as Project;
function harness() {
  const values = new Map<string, string>();
  const storage = { getItem: (key: string) => values.get(key) ?? null, setItem: (key: string, value: string) => { values.set(key, value); }, removeItem: (key: string) => { values.delete(key); } } as Storage;
  let operationId = '';
  const create = vi.fn(async (id: string): Promise<Project> => { operationId = id; throw new Error('lost ACK'); });
  const load = vi.fn(async () => project);
  const request = vi.fn(async () => ({ schemaVersion: 1, type: 'project.create', operationId, actorId: session.user.id, workspaceId: session.workspace.id, projectId, project: { id: projectId, branchId }, request: { name: input.title, kind: 'narrative', description: input.prompt } }));
  const deps = { storage, http: { request: request as never }, create, load, isCurrent: () => true };
  return { values, storage, create, load, request, deps };
}
beforeEach(() => { clearSessionScope(); activateSessionScope(session); });
it('persists before POST and refresh recovers by original GET, without another create', async () => {
  const h = harness();
  h.create.mockImplementationOnce(async () => { expect(h.values.size).toBe(1); throw new Error('lost'); });
  await expect(createManualSkillProject(session, skill.id, '原输入🎬', input, h.deps)).rejects.toThrow('原创建尚未核对');
  const original = JSON.parse([...h.values.values()][0]);
  h.request.mockImplementationOnce(async () => ({ schemaVersion: 1, type: 'project.create', ...original, projectId, project: { id: projectId, branchId } }));
  await expect(createManualSkillProject(session, skill.id, '原输入🎬', input, h.deps)).resolves.toBe(project);
  expect(h.create).toHaveBeenCalledTimes(1); expect(h.request).toHaveBeenCalledWith('GET', `/project-creation-requests/${original.operationId}`); expect(h.load).toHaveBeenCalledWith(projectId); expect(h.values.size).toBe(0);
});
it.each(['not-found', 'timeout', 'wrong-actor', 'wrong-request', 'wrong-project'])('preserves pending identity on %s without a second POST', async fault => {
  const h = harness();
  await expect(createManualSkillProject(session, skill.id, '原输入🎬', input, h.deps)).rejects.toThrow();
  const before = [...h.values.values()][0], original = JSON.parse(before);
  h.request.mockImplementationOnce(async () => {
    if (fault === 'not-found' || fault === 'timeout') throw new Error(fault);
    return { schemaVersion: 1, type: 'project.create', ...original, actorId: fault === 'wrong-actor' ? 'B' : session.user.id, request: fault === 'wrong-request' ? { ...original.request, description: 'changed' } : original.request, projectId, project: { id: fault === 'wrong-project' ? branchId : projectId, branchId } };
  });
  await expect(createManualSkillProject(session, skill.id, '原输入🎬', input, h.deps)).rejects.toThrow();
  expect(h.create).toHaveBeenCalledTimes(1); expect([...h.values.values()][0]).toBe(before); expect(h.load).not.toHaveBeenCalled();
});
it('rejects a changed Skill, original text or request while the original is pending', async () => {
  const h = harness();
  await expect(createManualSkillProject(session, skill.id, '原输入🎬', input, h.deps)).rejects.toThrow();
  for (const [id, idea, draft] of [[skill.id, 'changed', input], ['another-skill', '原输入🎬', input], [skill.id, '原输入🎬', { ...input, ratio: '9:16' }]] as const) await expect(createManualSkillProject(session, id, idea, draft, h.deps)).rejects.toThrow('另一份');
  expect(h.create).toHaveBeenCalledTimes(1); expect(h.request).not.toHaveBeenCalled();
});
it('failed journal storage sends nothing', async () => {
  const h = harness(); h.storage.setItem = () => { throw new Error('quota'); };
  await expect(createManualSkillProject(session, skill.id, '原输入🎬', input, h.deps)).rejects.toThrow('没有发送'); expect(h.create).not.toHaveBeenCalled(); expect(h.request).not.toHaveBeenCalled();
});
it('late success across account or page scope cannot clear the old journal or load another project', async () => {
  const h = harness();
  let finish!: (project: Project) => void;
  h.create.mockImplementationOnce(() => new Promise(resolve => { finish = resolve; }));
  const pending = createManualSkillProject(session, skill.id, '原输入🎬', input, h.deps);
  const before = [...h.values.values()][0];
  activateSessionScope({ ...session, user: { ...session.user, id: 'actor-b' }, csrfToken: 'b' });
  finish(project); await expect(pending).rejects.toThrow('账户或页面');
  expect([...h.values.values()][0]).toBe(before); expect(h.request).not.toHaveBeenCalled(); expect(h.load).not.toHaveBeenCalled();
});
