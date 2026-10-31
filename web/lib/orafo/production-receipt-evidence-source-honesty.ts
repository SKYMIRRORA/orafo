/**
 * A21-N05 — 生产原回执 → P1-F 证据来源一致性（thin honesty）。
 *
 * Relate production original receipt (runId / artifact refs from A20-N04 associate
 * + local-production) to P1-F review evidence source (BotTask status='review',
 * optional resultRef). Mismatch → honest block; never silent accept.
 *
 * - Missing receipt ≠ invent from review UI (resultRef / openInAgent).
 * - Missing evidence ≠ pretend production complete.
 * - Optional openInAgent?/resultRef? consumed only when present; never invent wiring.
 * - Compose with A21-N02 allowAcceptance via gateAcceptanceWithEvidenceConsistency.
 */
import type { BotTask, BotTaskStatus } from './bot-agent-crosslink';

export const PRODUCTION_RECEIPT_EVIDENCE_SOURCE_ATTR =
  'data-production-receipt-evidence-source' as const;

/** Distinct honesty outcomes — never collapse missing_* into consistent. */
export type EvidenceSourceConsistencyOutcome =
  | 'consistent'
  | 'inconsistent'
  | 'missing_receipt'
  | 'missing_evidence'
  | 'not_assessable';

/** Production original receipt identity — from local-production / associate RunID. */
export type ProductionOriginalReceipt = {
  runId: string;
  /** Local production task id when known (links to BotTask.id when shared). */
  taskId?: string;
  planId?: string;
  /** Artifact ids from the original receipt. */
  artifactIds?: readonly string[];
  /** Artifact refs (e.g. asset:… / take:…) from the receipt. */
  refs?: readonly string[];
};

/**
 * P1-F aligned review evidence source.
 * taskId = BotTask.id; status should be 'review'.
 * openInAgent?/resultRef? optional — consume if present; do not invent.
 */
export type P1FReviewEvidenceSource = {
  taskId: string;
  status: BotTaskStatus | string;
  resultRef?: string;
  openInAgent?: string;
};

export type EvidenceSourceConsistency = {
  outcome: EvidenceSourceConsistencyOutcome;
  /**
   * true ONLY when outcome === 'consistent'.
   * missing / inconsistent / not_assessable NEVER auto-pass.
   */
  allowAcceptance: boolean;
  /** When false, both sides omitted — objective-only callers keep their own gate. */
  applicable: boolean;
  mismatches: string[];
  message: string;
  dataAttr: typeof PRODUCTION_RECEIPT_EVIDENCE_SOURCE_ATTR;
  dataState: EvidenceSourceConsistencyOutcome;
};

function clean(value: unknown): string | undefined {
  if (typeof value !== 'string') return undefined;
  const trimmed = value.trim();
  return trimmed ? trimmed : undefined;
}

function receiptIdentities(receipt: ProductionOriginalReceipt): Set<string> {
  const ids = new Set<string>();
  const runId = clean(receipt.runId);
  if (runId) {
    ids.add(runId);
    ids.add(`run:${runId}`);
  }
  for (const id of receipt.artifactIds ?? []) {
    const v = clean(id);
    if (v) {
      ids.add(v);
      ids.add(`artifact:${v}`);
    }
  }
  for (const ref of receipt.refs ?? []) {
    const v = clean(ref);
    if (v) ids.add(v);
  }
  return ids;
}

function result(
  outcome: EvidenceSourceConsistencyOutcome,
  mismatches: string[],
  message: string,
  applicable = true,
): EvidenceSourceConsistency {
  return {
    outcome,
    allowAcceptance: outcome === 'consistent',
    applicable,
    mismatches,
    message,
    dataAttr: PRODUCTION_RECEIPT_EVIDENCE_SOURCE_ATTR,
    dataState: outcome,
  };
}

/**
 * Cross-check production original receipt vs P1-F review evidence source.
 *
 * - both omitted → applicable:false, allowAcceptance:true (do not block objective-only path)
 * - receipt omitted, evidence present → missing_receipt (do not invent from UI)
 * - evidence omitted, receipt present → missing_evidence (do not pretend production complete for review)
 * - both present → identity/refs must match; status must be review
 */
export function checkProductionReceiptEvidenceSourceConsistency(
  receipt: ProductionOriginalReceipt | null | undefined,
  evidence: P1FReviewEvidenceSource | null | undefined,
): EvidenceSourceConsistency {
  const hasReceipt = receipt != null;
  const hasEvidence = evidence != null;

  if (!hasReceipt && !hasEvidence) {
    return result(
      'not_assessable',
      [],
      '生产原回执与 P1-F 证据来源均未提供；一致性未适用（不阻断纯客观检查路径）。',
      false,
    );
  }

  if (!hasReceipt && hasEvidence) {
    return result(
      'missing_receipt',
      ['receipt'],
      '缺少生产原回执；不得从审核 UI 的 resultRef/openInAgent invent 回执。',
    );
  }

  if (hasReceipt && !hasEvidence) {
    return result(
      'missing_evidence',
      ['evidence'],
      '缺少 P1-F 审核证据来源；不得把生产原回执单独当作审核已完成。',
    );
  }

  const r = receipt!;
  const e = evidence!;
  const mismatches: string[] = [];

  const runId = clean(r.runId);
  if (!runId) {
    return result(
      'not_assessable',
      ['runId'],
      '生产原回执 RunID 空白，无法核对证据来源；not_assessable ≠ 一致，不自动验收。',
    );
  }

  const taskId = clean(e.taskId);
  if (!taskId) {
    return result(
      'not_assessable',
      ['taskId'],
      'P1-F 证据来源 taskId 空白，无法核对；not_assessable ≠ 一致，不自动验收。',
    );
  }

  if (e.status !== 'review') {
    mismatches.push('status');
  }

  const receiptTaskId = clean(r.taskId);
  if (receiptTaskId && receiptTaskId !== taskId) {
    mismatches.push('taskId');
  }

  const resultRef = clean(e.resultRef);
  if (resultRef) {
    const identities = receiptIdentities({ ...r, runId });
    if (!identities.has(resultRef)) {
      mismatches.push('resultRef');
    }
  } else if (!receiptTaskId) {
    // No shared taskId link and no resultRef to compare against receipt identities.
    return result(
      'not_assessable',
      ['shared_identity'],
      '无 resultRef 且原回执无 taskId，缺少可核对的共享身份；不 invent 关联，不自动验收。',
    );
  }

  // openInAgent is never used as proof of production identity — ignore if present.

  if (mismatches.length > 0) {
    return result(
      'inconsistent',
      mismatches,
      `生产原回执与 P1-F 证据来源不一致（${mismatches.join('、')}）；诚实阻断，不静默验收。`,
    );
  }

  return result('consistent', [], '');
}

/**
 * Build receipt from local-production task + artifact (A20/A21 local path).
 * Does not invent runId / refs.
 */
export function productionReceiptFromLocalArtifact(input: {
  runId: string;
  taskId?: string;
  planId?: string;
  artifactId?: string;
  refs?: readonly string[] | null;
}): ProductionOriginalReceipt | null {
  const runId = clean(input.runId);
  if (!runId) return null;
  const artifactIds = clean(input.artifactId) ? [clean(input.artifactId)!] : undefined;
  const refs = (input.refs ?? [])
    .map((ref) => clean(ref))
    .filter((ref): ref is string => Boolean(ref));
  return {
    runId,
    taskId: clean(input.taskId),
    planId: clean(input.planId),
    artifactIds,
    refs: refs.length ? refs : undefined,
  };
}

/**
 * Build P1-F evidence from BotTask — only when status==='review'.
 * Does not invent resultRef / openInAgent when absent.
 */
export function reviewEvidenceFromBotTask(
  task: Pick<BotTask, 'id' | 'status' | 'resultRef' | 'openInAgent'> | null | undefined,
): P1FReviewEvidenceSource | null {
  if (!task) return null;
  const taskId = clean(task.id);
  if (!taskId) return null;
  if (task.status !== 'review') return null;
  const evidence: P1FReviewEvidenceSource = { taskId, status: 'review' };
  const resultRef = clean(task.resultRef);
  if (resultRef) evidence.resultRef = resultRef;
  const openInAgent = clean(task.openInAgent);
  if (openInAgent) evidence.openInAgent = openInAgent;
  return evidence;
}

/**
 * Compose A21-N02 objective allowAcceptance with receipt↔evidence consistency.
 * When consistency is not applicable (both sides omitted), objective gate stands alone.
 */
export function gateAcceptanceWithEvidenceConsistency(input: {
  objectiveAllowAcceptance: boolean;
  receipt?: ProductionOriginalReceipt | null;
  evidence?: P1FReviewEvidenceSource | null;
}): {
  allowAcceptance: boolean;
  consistency: EvidenceSourceConsistency;
} {
  const consistency = checkProductionReceiptEvidenceSourceConsistency(
    input.receipt,
    input.evidence,
  );
  if (!consistency.applicable) {
    return {
      allowAcceptance: input.objectiveAllowAcceptance,
      consistency,
    };
  }
  return {
    allowAcceptance: input.objectiveAllowAcceptance && consistency.allowAcceptance,
    consistency,
  };
}

/** UI data-attr helper — outcomes stay distinct. */
export function productionReceiptEvidenceSourceDataProps(
  outcome: EvidenceSourceConsistencyOutcome,
): { [PRODUCTION_RECEIPT_EVIDENCE_SOURCE_ATTR]: EvidenceSourceConsistencyOutcome } {
  return { [PRODUCTION_RECEIPT_EVIDENCE_SOURCE_ATTR]: outcome };
}
