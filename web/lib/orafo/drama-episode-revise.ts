import type { DramaPrepared } from './drama-production';
import type { WritingPlanContext } from './drama-professional';
import { writingPlanContextSchema } from './drama-professional';

export const DRAMA_WRITING_PLAN_READ = 'drama.writing_plan.read';
export const DRAMA_WRITING_PLAN_REF = 'writing-plan';
export const DRAMA_WRITING_PLAN_REVIEW_REF = 'writing-plan-review';

export const episodeReviseWritingPlanRequiredSources = [
  DRAMA_WRITING_PLAN_REF,
  DRAMA_WRITING_PLAN_REVIEW_REF,
] as const;

export type DramaEpisodeReviseEvidenceLists = {
  sourceRefIds: string[];
  readReceiptIds: string[];
};

function stringIds(value: unknown): string[] {
  return Array.isArray(value) ? value.filter((entry): entry is string => typeof entry === 'string' && entry.length > 0) : [];
}

function evidenceFrom(report: Record<string, unknown> | null | undefined): DramaEpisodeReviseEvidenceLists {
  if (!report || typeof report !== 'object') return { sourceRefIds: [], readReceiptIds: [] };
  const payload = report.payload;
  const root = payload && typeof payload === 'object'
    ? (payload as { evidence?: unknown }).evidence
    : (report as { evidence?: unknown }).evidence;
  if (!root || typeof root !== 'object') return { sourceRefIds: [], readReceiptIds: [] };
  return {
    sourceRefIds: stringIds((root as { sourceRefIds?: unknown }).sourceRefIds),
    readReceiptIds: stringIds((root as { readReceiptIds?: unknown }).readReceiptIds),
  };
}

/** Soft lists for panel display; empty when the result omitted evidence. */
export function dramaEpisodeReviseResultEvidenceLists(
  report: Record<string, unknown> | null | undefined,
  payload?: unknown,
): DramaEpisodeReviseEvidenceLists {
  const fromReport = evidenceFrom(report);
  if (fromReport.sourceRefIds.length || fromReport.readReceiptIds.length) return fromReport;
  if (payload && typeof payload === 'object') return evidenceFrom({ payload: payload as Record<string, unknown> });
  return fromReport;
}

/** Soft-check: writing-plan + writing-plan-review cited with at least one readReceiptId. */
export function dramaEpisodeReviseResultCitesWritingPlanRead(
  report: Record<string, unknown> | null | undefined,
  payload?: unknown,
): boolean {
  const lists = dramaEpisodeReviseResultEvidenceLists(report, payload);
  return episodeReviseWritingPlanRequiredSources.every(id => lists.sourceRefIds.includes(id))
    && lists.readReceiptIds.length > 0;
}

/** Soft panel note: binding/sign-off ≠ read; server tool receipts remain authoritative. */
export function dramaEpisodeReviseResultEvidenceNote(cites: boolean): string {
  const required = episodeReviseWritingPlanRequiredSources.join(' + ');
  if (cites) {
    return `面板软校验：结果已引用 ${required} 与读取回执。正式门禁仍以服务端 ${DRAMA_WRITING_PLAN_READ} 收据为准；不扩媒体或 DAG。`;
  }
  return `面板软校验：结果未同时引用 ${required} 与 readReceiptIds。签收或打开摘要不是已读；正式门禁仍以服务端实际 ${DRAMA_WRITING_PLAN_READ} 为准。不扩媒体或 DAG。`;
}

/** Adopt-time UX reminder when soft-check failed; never blocks the server gate. */
export function dramaEpisodeReviseAdoptEvidenceWarning(cites: boolean): string | null {
  if (cites) return null;
  return `采用前提示：面板软校验未同时引用 ${episodeReviseWritingPlanRequiredSources.join(' + ')} 与 readReceiptIds。这不是服务端门禁，仍可继续采用；正式结果以实际 ${DRAMA_WRITING_PLAN_READ} 为准。不扩媒体或 DAG。`;
}

function looksLikeWritingPlan(value: unknown): boolean {
  if (value === undefined || value === null) return false;
  if (typeof value !== 'object' || Array.isArray(value)) return false;
  const pin = value as Record<string, unknown>;
  return writingPlanContextSchema.safeParse({
    schemaVersion: pin.schemaVersion,
    artifactId: pin.artifactId,
    reviewArtifactId: pin.reviewArtifactId,
  }).success;
}

/** True when prepare/receipt or explicit context bound an reviewed writing-plan into episode.revise. */
export function dramaEpisodeReviseWritingPlanBound(
  writingPlanContext?: WritingPlanContext | null,
  prepared?: DramaPrepared | null,
): boolean {
  if (writingPlanContext) return true;
  if (!prepared) return false;
  if (prepared.request.taskType !== 'episode.revise') return false;
  return looksLikeWritingPlan(prepared.writingPlan) || looksLikeWritingPlan(prepared.request.writingPlanContext);
}

/** Prepare summary note: context pin ≠ actual writing-plan read. */
export function dramaEpisodeReviseWritingPlanReadGuidance(): string {
  return `已审方案上下文绑定不等于实际读取。执行中须通过 ${DRAMA_WRITING_PLAN_READ} 真实完整读取冻结的 ${DRAMA_WRITING_PLAN_REF} 与 ${DRAMA_WRITING_PLAN_REVIEW_REF}；签收、交接或仅打开摘要都不是证据。不扩媒体、DAG 或交接。`;
}
