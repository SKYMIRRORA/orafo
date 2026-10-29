import type { DramaFinding, DramaPlan, DramaWorkflowTaskType } from './drama-production';
import type { ProfessionalArtifactRead, WritingPlanContext } from './drama-professional';

function isProfessionalWriterFinding(finding: DramaFinding, plan: DramaPlan | null | undefined): boolean {
  const target = plan?.tasks?.find(task => task.id === finding.targetTaskId);
  return finding.finding.ownerTaskType === 'professional.episode_writer' || target?.spec.recipe === 'professional.episode_writer';
}

/** Findings eligible for the ordinary / professional rework checkboxes. Writing-plan context cannot combine with rework. */
export function dramaReworkFindingsForTask(
  findings: DramaFinding[],
  plan: DramaPlan | null | undefined,
  taskType: DramaWorkflowTaskType,
  options?: {
    professionalRead?: ProfessionalArtifactRead | null;
    writingPlanContext?: WritingPlanContext | null;
  },
): DramaFinding[] {
  if (options?.writingPlanContext) return [];
  if (taskType === 'professional.episode_writer') {
    const read = options?.professionalRead;
    if (!read || read.report.taskType !== 'professional.episode_writer') return [];
    return findings.filter(finding => {
      if (!isProfessionalWriterFinding(finding, plan)) return false;
      if (finding.targetTaskId !== read.artifact.taskId) return false;
      if (finding.targetGeneration != null && finding.targetGeneration !== read.artifact.generation) return false;
      return true;
    });
  }
  if (taskType === 'episode.revise') {
    return findings.filter(finding => !isProfessionalWriterFinding(finding, plan));
  }
  return [];
}

export function dramaReworkFindingsNote(taskType: DramaWorkflowTaskType): string {
  if (taskType === 'professional.episode_writer') {
    return '选中问题后沿同一专业写作任务建立下一代；须已打开对应方案候选。问题关闭由后续专业独审或复验决定。';
  }
  return '选中问题后沿同一编剧任务建立下一代；问题关闭由后续独立复验决定。不得与已审方案上下文同时选用。';
}

/** True when the opened professional writer artifact has at least one actionable unresolved finding. */
export function dramaProfessionalReworkReady(
  findings: DramaFinding[],
  plan: DramaPlan | null | undefined,
  professionalRead: ProfessionalArtifactRead | null | undefined,
): boolean {
  if (!professionalRead || professionalRead.report.taskType !== 'professional.episode_writer') return false;
  return dramaReworkFindingsForTask(findings, plan, 'professional.episode_writer', { professionalRead })
    .some(finding => !finding.resolved && !!finding.targetTaskId);
}