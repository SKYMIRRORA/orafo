import { SYSTEM_AGENT_CATALOG } from './developer-agent-catalog';

export const LEGACY_CONTEXT_TASKS = ['episode.draft', 'episode.revise', 'script.audit', 'script.recheck', 'shot.plan', 'shot.revise'] as const;
export type LegacyContextTaskType = typeof LEGACY_CONTEXT_TASKS[number];
export type ProjectContextTaskType = LegacyContextTaskType | `professional.${string}`;
const legacy = new Set<string>(LEGACY_CONTEXT_TASKS);
const professional = new Set(SYSTEM_AGENT_CATALOG.map(persona => `professional.${persona.personaId}`));
export function isLegacyContextTask(value: string): value is LegacyContextTaskType { return legacy.has(value); }
/** A prefix is never registration. Recovery accepts only the original six or an exact built-in professional task. */
export function requireProjectContextTask(value: string): ProjectContextTaskType {
  if (!legacy.has(value) && !professional.has(value)) throw new Error('当前任务不在已注册的知识与制作记忆文字任务中。');
  return value as ProjectContextTaskType;
}
type ContextCatalog = { personas: { personaId: string; definition: { roleId: string | null } }[]; runtime: { roles: { roleId: string; available: boolean }[]; tasks: { taskType: string; roleId: string; available: boolean; executionKind?: string; targetKinds?: string[]; requiredInputs?: string[] }[] } };
/** New professional selection also requires the actual server catalog, not the static directory alone. */
export function registeredProfessionalContextTask(catalog: ContextCatalog, personaId: string): ProjectContextTaskType {
  const taskType = requireProjectContextTask(`professional.${personaId}`);
  const persona = catalog.personas.find(row => row.personaId === personaId && row.definition.roleId === personaId);
  const role = catalog.runtime.roles.find(row => row.roleId === personaId && row.available);
  const task = catalog.runtime.tasks.find(row => row.taskType === taskType && row.roleId === personaId && row.available && row.executionKind === 'professional_text' && row.targetKinds?.includes('entity') && row.requiredInputs?.includes('frozen-source') && row.requiredInputs.includes('task-instruction'));
  if (!persona || !role || !task) throw new Error('当前服务尚未注册此岗位的知识与制作记忆文字任务。');
  return taskType;
}
export type ProjectContextPolicy = {
  memoryPolicy?: { mode: 'disabled' | 'confirmed_project'; maxEntries?: number; maxCharacters?: number };
  knowledgePolicy?: { mode: 'disabled' | 'confirmed_workspace'; maxEntries?: number; maxCharacters?: number };
};
export type ProjectContextPolicyReader = (taskType: ProjectContextTaskType) => Promise<ProjectContextPolicy>;
export async function readProjectContextPolicy(taskType: ProjectContextTaskType, reader: ProjectContextPolicyReader | undefined, original: (taskType: LegacyContextTaskType) => Promise<ProjectContextPolicy>) {
  requireProjectContextTask(taskType);
  if (reader) return reader(taskType);
  if (!isLegacyContextTask(taskType)) throw new Error('专业文字任务须先核对原岗位的当前选用策略。');
  return original(taskType);
}
