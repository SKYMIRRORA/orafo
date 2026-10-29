import type { DramaPrepared, DramaReview } from './drama-production';

export const DRAMA_SCRIPT_REVISION_READ = 'drama.script.revision.read';
export const DRAMA_CANDIDATE_SCRIPT_REF = 'candidate-script';
export const DRAMA_SCRIPT_RECHECK_TASK = 'script.recheck';
export const DRAMA_SCRIPT_AUDIT_TASK = 'script.audit';
/** ScriptReview soft-check applies to independent audit and recheck alike. */
export const dramaScriptReviewSoftTasks = [DRAMA_SCRIPT_RECHECK_TASK, DRAMA_SCRIPT_AUDIT_TASK] as const;

export type DramaScriptRecheckEvidenceLists = {
  reviewedRefId: string | null;
  readReceiptIds: string[];
};

function stringIds(value: unknown): string[] {
  return Array.isArray(value) ? value.filter((entry): entry is string => typeof entry === 'string' && entry.length > 0) : [];
}

function listsFromPayload(payload: unknown): DramaScriptRecheckEvidenceLists {
  if (!payload || typeof payload !== 'object' || Array.isArray(payload)) {
    return { reviewedRefId: null, readReceiptIds: [] };
  }
  const root = payload as { reviewedRefId?: unknown; coverage?: unknown };
  const reviewedRefId = typeof root.reviewedRefId === 'string' && root.reviewedRefId.length > 0
    ? root.reviewedRefId
    : null;
  const coverage = root.coverage;
  const readReceiptIds = coverage && typeof coverage === 'object' && !Array.isArray(coverage)
    ? stringIds((coverage as { readReceiptIds?: unknown }).readReceiptIds)
    : [];
  return { reviewedRefId, readReceiptIds };
}

/** Soft lists from a ScriptReview-shaped RoleResult; empty when coverage/reviewedRef omitted. */
export function dramaScriptRecheckResultEvidenceLists(
  report: Record<string, unknown> | null | undefined,
  payload?: unknown,
): DramaScriptRecheckEvidenceLists {
  if (report && typeof report === 'object') {
    const fromReportPayload = listsFromPayload(report.payload);
    if (fromReportPayload.reviewedRefId || fromReportPayload.readReceiptIds.length) return fromReportPayload;
    const fromReportRoot = listsFromPayload(report);
    if (fromReportRoot.reviewedRefId || fromReportRoot.readReceiptIds.length) return fromReportRoot;
  }
  if (payload !== undefined) return listsFromPayload(payload);
  return { reviewedRefId: null, readReceiptIds: [] };
}

/** Soft-check: reviewedRefId is candidate-script with at least one coverage readReceiptId. */
export function dramaScriptRecheckResultCitesCandidateRead(
  report: Record<string, unknown> | null | undefined,
  payload?: unknown,
): boolean {
  const lists = dramaScriptRecheckResultEvidenceLists(report, payload);
  return lists.reviewedRefId === DRAMA_CANDIDATE_SCRIPT_REF && lists.readReceiptIds.length > 0;
}

export function dramaScriptRecheckReportIsRecheck(report: Record<string, unknown> | null | undefined): boolean {
  return !!report && typeof report === 'object' && report.taskType === DRAMA_SCRIPT_RECHECK_TASK;
}

export function dramaScriptRecheckReviewIsRecheck(review: Pick<DramaReview, 'report'> | null | undefined): boolean {
  return !!review && dramaScriptRecheckReportIsRecheck(review.report);
}

/** True for script.recheck or script.audit RoleResult reports (shared ScriptReview soft UX). */
export function dramaScriptReviewSoftApplies(report: Record<string, unknown> | null | undefined): boolean {
  return !!report && typeof report === 'object'
    && (dramaScriptReviewSoftTasks as readonly string[]).includes(String(report.taskType));
}

export function dramaScriptReviewSoftAppliesToReview(review: Pick<DramaReview, 'report'> | null | undefined): boolean {
  return !!review && dramaScriptReviewSoftApplies(review.report);
}

/** Soft panel note: eligibility ≠ read; server tool receipts remain authoritative. */
export function dramaScriptRecheckResultEvidenceNote(cites: boolean): string {
  if (cites) {
    return `面板软校验（script.audit / script.recheck）：结果已将 reviewedRefId 标为 ${DRAMA_CANDIDATE_SCRIPT_REF} 并带 coverage.readReceiptIds。正式门禁仍以服务端 ${DRAMA_SCRIPT_REVISION_READ} 收据为准；不扩媒体或 DAG。`;
  }
  return `面板软校验（script.audit / script.recheck）：结果未同时标示 reviewedRefId=${DRAMA_CANDIDATE_SCRIPT_REF} 与 coverage.readReceiptIds。可提交采用不等于已读；正式门禁仍以服务端实际 ${DRAMA_SCRIPT_REVISION_READ} 为准。不扩媒体或 DAG。`;
}

/** Adopt-time UX reminder when soft-check failed; never blocks the server gate. */
export function dramaScriptRecheckAdoptEvidenceWarning(cites: boolean): string | null {
  if (cites) return null;
  return `采用前提示（script.audit / script.recheck）：面板软校验未同时标示 reviewedRefId=${DRAMA_CANDIDATE_SCRIPT_REF} 与 coverage.readReceiptIds。这不是服务端门禁，仍可继续采用；正式结果以实际 ${DRAMA_SCRIPT_REVISION_READ} 为准。不扩媒体或 DAG。`;
}


/** Prepare UX: opened candidate pin ≠ actual revision read. */
export function dramaScriptReviewPrepareNote(hasOpenedCandidate: boolean): string {
  if (!hasOpenedCandidate) {
    return `请先打开受审候选，再准备 script.audit / script.recheck；没有打开固定候选不能按候选复验准备。绑定后执行中须实际调用 ${DRAMA_SCRIPT_REVISION_READ} 读取 ${DRAMA_CANDIDATE_SCRIPT_REF}。`;
  }
  return `受审对象为已打开的固定候选。打开或选入不等于实际读取——执行中须通过 ${DRAMA_SCRIPT_REVISION_READ} 真实读取冻结的 ${DRAMA_CANDIDATE_SCRIPT_REF}；不扩媒体、DAG 或交接。`;
}

/** Prepare/confirm reminder: binding ≠ read; server tool receipts remain authoritative. */
export function dramaScriptReviewInputReadGuidance(): string {
  return `准备绑定不等于实际读取。执行中须通过 ${DRAMA_SCRIPT_REVISION_READ} 真实读取冻结的 ${DRAMA_CANDIDATE_SCRIPT_REF}；选入、打开摘要或仅可提交采用都不是证据。不扩媒体、DAG 或交接。`;
}

/** True when prepare receipt is script.audit / script.recheck with a candidate pin. */
export function dramaScriptReviewRequiresCandidateRead(prepared: DramaPrepared | null | undefined): boolean {
  if (!prepared) return false;
  if (!dramaScriptReviewSoftApplies({ taskType: prepared.request.taskType })) return false;
  return typeof prepared.request.candidateArtifactId === 'string' && prepared.request.candidateArtifactId.length > 0;
}
