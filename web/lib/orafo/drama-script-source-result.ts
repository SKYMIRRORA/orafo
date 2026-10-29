import { DRAMA_SCRIPT_REVISION_READ } from './drama-script-recheck';
import { DRAMA_SCRIPT_SOURCE_REF, dramaScriptSourcePrepareApplies } from './drama-script-source-prepare';

export type DramaScriptSourceEvidenceLists = {
  sourceRefIds: string[];
  readReceiptIds: string[];
};

function stringIds(value: unknown): string[] {
  return Array.isArray(value) ? value.filter((entry): entry is string => typeof entry === 'string' && entry.length > 0) : [];
}

function evidenceFrom(report: Record<string, unknown> | null | undefined): DramaScriptSourceEvidenceLists {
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
export function dramaScriptSourceResultEvidenceLists(
  report: Record<string, unknown> | null | undefined,
  payload?: unknown,
): DramaScriptSourceEvidenceLists {
  const fromReport = evidenceFrom(report);
  if (fromReport.sourceRefIds.length || fromReport.readReceiptIds.length) return fromReport;
  if (payload && typeof payload === 'object') return evidenceFrom({ payload: payload as Record<string, unknown> });
  return fromReport;
}

/** Soft-check: script-source cited with at least one readReceiptId. */
export function dramaScriptSourceResultCitesRead(
  report: Record<string, unknown> | null | undefined,
  payload?: unknown,
): boolean {
  const lists = dramaScriptSourceResultEvidenceLists(report, payload);
  return lists.sourceRefIds.includes(DRAMA_SCRIPT_SOURCE_REF) && lists.readReceiptIds.length > 0;
}

/** Soft panel note: binding/sign-off ≠ read; server tool receipts remain authoritative. */
export function dramaScriptSourceResultEvidenceNote(cites: boolean): string {
  if (cites) {
    return `面板软校验：结果已引用 ${DRAMA_SCRIPT_SOURCE_REF} 与读取回执。正式门禁仍以服务端 ${DRAMA_SCRIPT_REVISION_READ} 收据为准；不扩媒体或 DAG。`;
  }
  return `面板软校验：结果未同时引用 ${DRAMA_SCRIPT_SOURCE_REF} 与 readReceiptIds。签收或打开摘要不是已读；正式门禁仍以服务端实际 ${DRAMA_SCRIPT_REVISION_READ} 为准。不扩媒体或 DAG。`;
}

/** Adopt-time UX reminder when soft-check failed; never blocks the server gate. */
export function dramaScriptSourceAdoptEvidenceWarning(cites: boolean): string | null {
  if (cites) return null;
  return `采用前提示：面板软校验未同时引用 ${DRAMA_SCRIPT_SOURCE_REF} 与 readReceiptIds。这不是服务端门禁，仍可继续采用；正式结果以实际 ${DRAMA_SCRIPT_REVISION_READ} 为准。不扩媒体或 DAG。`;
}

/** Result soft-check applies to script-source prepare tasks (draft/plan/revise). */
export function dramaScriptSourceResultSoftApplies(taskType: string | null | undefined): boolean {
  return dramaScriptSourcePrepareApplies(taskType);
}
