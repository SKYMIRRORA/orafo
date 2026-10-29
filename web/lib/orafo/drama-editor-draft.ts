import { draftObject, draftString } from './editor-draft';
import type { DramaWorkflowTaskType } from './drama-production';

const tasks = ['episode.revise', 'episode.draft', 'script.audit', 'script.recheck', 'shot.plan', 'shot.revise', 'professional.episode_writer', 'professional.script_reviewer'] as const;
export type DramaEditorDraft = { taskType: DramaWorkflowTaskType; instruction: string };
export function parseDramaEditorDraft(value: unknown): DramaEditorDraft | null {
  if (!draftObject(value) || !tasks.includes(value.taskType as typeof tasks[number]) || !draftString(value.instruction, 4000)) return null;
  return { taskType: value.taskType as DramaWorkflowTaskType, instruction: value.instruction };
}
