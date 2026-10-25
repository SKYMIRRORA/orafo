import { z } from 'zod';
import { composeSkillPrompt, type Project, type Skill } from '../studio';
import { api } from './http';
import { getSessionScope, sessionScopeMatches } from './session-scope';
import type { NewProjectInput } from './store';
import type { Session } from './types';

const requestSchema = z.object({ name: z.string().min(1), kind: z.enum(['narrative', 'visual', 'audio']), description: z.string().max(4000) }).strict();
const preparationSchema = z.object({ style: z.string(), ratio: z.string(), remake: z.boolean() }).strict();
const journalSchema = z.object({ version: z.literal(1), operationId: z.string().uuid(), actorId: z.string(), workspaceId: z.string(), skillId: z.string(), idea: z.string(), request: requestSchema, preparation: preparationSchema }).strict();
type Journal = z.infer<typeof journalSchema>;
const receiptSchema = z.object({ schemaVersion: z.literal(1), type: z.literal('project.create'), operationId: z.string(), actorId: z.string(), workspaceId: z.string(), projectId: z.string().uuid(), request: requestSchema, project: z.object({ id: z.string().uuid(), branchId: z.string().uuid() }).passthrough() }).passthrough();
const key = (session: Session) => `orafo:skill-manual-project:v1:${session.workspace.id}:${session.user.id}`;
const pending = () => new Error('原创建尚未核对，请保留要求并再次查询原操作；不会重新创建或启动模型。');

function read(session: Session, storage: Storage): Journal | null {
  const raw = storage.getItem(key(session));
  if (!raw) return null;
  try {
    const value = journalSchema.parse(JSON.parse(raw));
    if (value.actorId !== session.user.id || value.workspaceId !== session.workspace.id) throw pending();
    return value;
  } catch { throw new Error('原 Skill 创建记录无法核验，已保留，没有新建工程。'); }
}
export function pendingManualSkillIdea(session: Session, skillId: string): string | undefined {
  try { const value = read(session, localStorage); return value?.skillId === skillId ? value.idea : undefined; }
  catch { return undefined; }
}
export function manualSkillInput(skill: Skill, idea: string): NewProjectInput {
  return { title: Array.from(idea.trim() || skill.name).slice(0, 18).join(''), prompt: composeSkillPrompt(skill, idea), kind: skill.kind, style: skill.style, ratio: skill.ratio, remake: !!skill.remake };
}

// A pending journal always queries its original operation. Neither a missing
// receipt nor a refresh authorizes another POST or a continuation of planning.
export async function createManualSkillProject(session: Session, skillId: string, idea: string, input: NewProjectInput, deps: {
  create: (operationId: string) => Promise<Project>;
  load: (projectId: string) => Promise<Project>;
  isCurrent: () => boolean;
  storage?: Storage;
  http?: Pick<typeof api, 'request'>;
}): Promise<Project> {
  const storage = deps.storage ?? localStorage, http = deps.http ?? api;
  const scope = getSessionScope();
  const current = () => { if (!sessionScopeMatches(session) || getSessionScope().generation !== scope.generation || !deps.isCurrent()) throw new Error('账户或页面已变化，原创建记录已保留。'); };
  current();
  const request: Journal['request'] = { name: input.title.trim(), kind: input.kind === 'image' ? 'visual' : input.kind === 'audio' ? 'audio' : 'narrative', description: input.prompt.trim() };
  requestSchema.parse(request);
  const preparation = { style: input.style, ratio: input.ratio, remake: !!input.remake };
  const previous = read(session, storage);
  if (previous && (previous.skillId !== skillId || previous.idea !== idea || JSON.stringify(previous.request) !== JSON.stringify(request) || JSON.stringify(previous.preparation) !== JSON.stringify(preparation))) throw new Error('原创建绑定另一份 Skill 或要求，请先核对原操作；未创建新工程。');
  const journal: Journal = previous ?? { version: 1, operationId: crypto.randomUUID(), actorId: session.user.id, workspaceId: session.workspace.id, skillId, idea, request, preparation };
  if (!previous) {
    const raw = JSON.stringify(journal);
    try { storage.setItem(key(session), raw); if (storage.getItem(key(session)) !== raw) throw pending(); }
    catch { throw new Error('无法保存原创建标识，没有发送创建请求；请保留当前要求。'); }
  }
  const original = async () => {
    current();
    const receipt = receiptSchema.parse(await http.request('GET', `/project-creation-requests/${journal.operationId}`));
    current();
    if (receipt.operationId !== journal.operationId || receipt.actorId !== session.user.id || receipt.workspaceId !== session.workspace.id || receipt.projectId !== receipt.project.id || JSON.stringify(receipt.request) !== JSON.stringify(request)) throw new Error('原创建回执与 Skill 或账户不符，记录已保留。');
    return receipt;
  };
  let project: Project;
  try {
    if (previous) {
      const receipt = await original();
      project = await deps.load(receipt.projectId);
      current();
      if (project.id !== receipt.projectId) throw pending();
    } else {
      current();
      project = await deps.create(journal.operationId);
      current();
      const receipt = await original();
      if (project.id !== receipt.projectId) throw pending();
    }
  } catch (error) { current(); if (error instanceof Error && /不符/.test(error.message)) throw error; throw pending(); }
  current();
  if (storage.getItem(key(session)) !== JSON.stringify(journal)) throw pending();
  storage.removeItem(key(session));
  return project;
}
