import type { DramaPrepared } from './drama-production';
import { DRAMA_SCRIPT_REVISION_READ } from './drama-script-recheck';

export const DRAMA_SCRIPT_SOURCE_REF = 'script-source';

/** Text tasks that freeze script-source and must call drama.script.revision.read (panel soft UX). */
export const dramaScriptSourcePrepareTasks = [
  'shot.plan',
  'episode.draft',
  'episode.revise',
  'shot.revise',
] as const;

export function dramaScriptSourcePrepareApplies(taskType: string | null | undefined): boolean {
  return !!taskType && (dramaScriptSourcePrepareTasks as readonly string[]).includes(taskType);
}

/** Prepare UX: frozen basis ≠ actual revision read of script-source. */
export function dramaScriptSourcePrepareNote(taskType: string): string {
  const label =
    taskType === 'shot.plan' ? '导演分镜规划'
      : taskType === 'shot.revise' ? '导演分镜修订'
        : taskType === 'episode.draft' ? '草拟全文候选'
          : taskType === 'episode.revise' ? '局部返工'
            : '文字任务';
  return `准备 ${label} 时会冻结原稿 ${DRAMA_SCRIPT_SOURCE_REF}。绑定不等于实际读取——执行中须通过 ${DRAMA_SCRIPT_REVISION_READ} 真实读取冻结正文；打开摘要、选入或仅可提交采用都不是证据。不扩媒体、DAG 或交接。`;
}

/** Prepare/confirm reminder after freeze: binding ≠ read; server tool receipts remain authoritative. */
export function dramaScriptSourceInputReadGuidance(): string {
  return `准备绑定不等于实际读取。执行中须通过 ${DRAMA_SCRIPT_REVISION_READ} 真实读取冻结的 ${DRAMA_SCRIPT_SOURCE_REF}；打开原稿、选入摘要或仅可提交采用都不是证据。不扩媒体、DAG 或交接。`;
}

/** True when prepare receipt is a script-source soft task (optionally with script-source resource). */
export function dramaScriptSourceRequiresRead(prepared: DramaPrepared | null | undefined): boolean {
  if (!prepared) return false;
  if (!dramaScriptSourcePrepareApplies(prepared.request.taskType)) return false;
  const resources = prepared.resources;
  if (!Array.isArray(resources) || resources.length === 0) return true;
  return resources.some(row => row && typeof row === 'object' && (row as { inputRefId?: unknown }).inputRefId === DRAMA_SCRIPT_SOURCE_REF);
}
