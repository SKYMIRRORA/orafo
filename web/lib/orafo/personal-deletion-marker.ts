/**
 * Honest DeletionMarker residual surfaces (Batch G/H/I/J/M).
 * Mig 159 pending marker already ships; Batch H async-cleanup for empty affected_refs; Batch I export-revoke for
 * export-kind refs; Batch J outbox-tombstone for outbox-kind refs. Batch M surfaces mixed-kind / unknown honesty
 * (empty / error / partial / refused / not_ready) without claiming full-chain / cron / complete deletion.
 */

export type DeletionMarkerProcessingState = 'pending' | 'processing' | 'done' | 'failed';

export type DeletionMarkerResidualKind = 'asyncCleanup' | 'exportRevoke' | 'outboxTombstone';

/** Residual honesty. `ran_empty` = Batch H; `ran_refs` = Batch I/J; `partial`/`refused`/`error`/`empty` = Batch M mixed/unknown. */
export type DeletionMarkerResidualStatus =
  | 'not_ready'
  | 'empty'
  | 'refused'
  | 'error'
  | 'ran_empty'
  | 'ran_refs'
  | 'partial';

/** Classification of affected_refs kinds for honesty (Batch M). */
export type AffectedRefsKindClass = 'empty' | 'export_only' | 'outbox_only' | 'mixed' | 'unknown' | 'error';

export type AffectedRefsClassification = {
  class: AffectedRefsKindClass;
  kinds: string[];
  count: number;
  hasExport: boolean;
  hasOutbox: boolean;
  hasUnknown: boolean;
};

export type PersonalDeletionMarkerHonesty = {
  processingState: DeletionMarkerProcessingState;
  asyncCleanup: DeletionMarkerResidualStatus;
  exportRevoke: DeletionMarkerResidualStatus;
  outboxTombstone: DeletionMarkerResidualStatus;
  note: string;
  /** Batch M: mixed/unknown class when honesty is derived from refs; omit for legacy envelopes. */
  mixedKindClass?: AffectedRefsKindClass;
  /** Batch M: `surfaced` when mixed honesty was computed without claiming done. */
  mixedDisposition?: 'surfaced' | 'idle' | 'n/a';
};

const KNOWN_KINDS = new Set(['export', 'outbox']);

/** Default honesty envelope after sync DELETE + pending marker write (before worker). */
export function pendingDeletionMarkerHonesty(): PersonalDeletionMarkerHonesty {
  return {
    processingState: 'pending',
    asyncCleanup: 'not_ready',
    exportRevoke: 'not_ready',
    outboxTombstone: 'not_ready',
    note: 'DeletionMarker 仅为 pending；异步清理 / 导出撤权 / outbox 扫墓尚未就绪，不宣称全链路完成。',
    mixedDisposition: 'n/a',
  };
}

/** Honesty after Batch H async-cleanup worker ran for empty affected_refs. */
export function asyncCleanupRanEmptyHonesty(): PersonalDeletionMarkerHonesty {
  return {
    processingState: 'done',
    asyncCleanup: 'ran_empty',
    exportRevoke: 'not_ready',
    outboxTombstone: 'not_ready',
    note: '异步清理已对空 affected_refs 跑完（pending→done）；导出撤权 / outbox 扫墓仍未就绪，不宣称全链路完成。',
    mixedKindClass: 'empty',
    mixedDisposition: 'n/a',
  };
}

/** Honesty after Batch I export-revoke worker ran for export-kind affected_refs. */
export function exportRevokeRanRefsHonesty(): PersonalDeletionMarkerHonesty {
  return {
    processingState: 'done',
    asyncCleanup: 'not_ready',
    exportRevoke: 'ran_refs',
    outboxTombstone: 'not_ready',
    note: '导出撤权已对 export 类 affected_refs 推进(pending→done，marker-local)；outbox 扫墓仍未就绪，不宣称全链路',
    mixedKindClass: 'export_only',
    mixedDisposition: 'n/a',
  };
}

/** Honesty after Batch J outbox-tombstone worker ran for outbox-kind affected_refs. */
export function outboxTombstoneRanRefsHonesty(): PersonalDeletionMarkerHonesty {
  return {
    processingState: 'done',
    asyncCleanup: 'not_ready',
    exportRevoke: 'not_ready',
    outboxTombstone: 'ran_refs',
    note: 'outbox 扫墓已对 outbox 类 affected_refs 推进(pending→done，marker-local)；导出撤权 / 异步清理仍未就绪，不宣称全链路',
    mixedKindClass: 'outbox_only',
    mixedDisposition: 'n/a',
  };
}

/**
 * Classify affected_refs for Batch M honesty.
 * - empty: [] / null / undefined
 * - export_only / outbox_only: every elem kind matches
 * - mixed: both export and outbox present (no unknown)
 * - unknown: any kind outside export|outbox
 * - error: unreadable / non-array payload
 */
export function classifyAffectedRefs(refs: unknown): AffectedRefsClassification {
  if (refs == null) {
    return { class: 'empty', kinds: [], count: 0, hasExport: false, hasOutbox: false, hasUnknown: false };
  }
  if (!Array.isArray(refs)) {
    return { class: 'error', kinds: [], count: 0, hasExport: false, hasOutbox: false, hasUnknown: false };
  }
  if (refs.length === 0) {
    return { class: 'empty', kinds: [], count: 0, hasExport: false, hasOutbox: false, hasUnknown: false };
  }
  const kinds: string[] = [];
  let hasExport = false;
  let hasOutbox = false;
  let hasUnknown = false;
  for (const raw of refs) {
    if (!raw || typeof raw !== 'object') {
      hasUnknown = true;
      kinds.push('');
      continue;
    }
    const kind = typeof (raw as { kind?: unknown }).kind === 'string' ? (raw as { kind: string }).kind : '';
    kinds.push(kind);
    if (kind === 'export') hasExport = true;
    else if (kind === 'outbox') hasOutbox = true;
    else {
      hasUnknown = true;
      if (!KNOWN_KINDS.has(kind)) {
        /* already unknown */
      }
    }
  }
  const unique = [...new Set(kinds.filter(Boolean))];
  if (hasUnknown) {
    return { class: 'unknown', kinds: unique, count: refs.length, hasExport, hasOutbox, hasUnknown: true };
  }
  if (hasExport && hasOutbox) {
    return { class: 'mixed', kinds: unique, count: refs.length, hasExport: true, hasOutbox: true, hasUnknown: false };
  }
  if (hasExport) {
    return { class: 'export_only', kinds: unique, count: refs.length, hasExport: true, hasOutbox: false, hasUnknown: false };
  }
  if (hasOutbox) {
    return { class: 'outbox_only', kinds: unique, count: refs.length, hasExport: false, hasOutbox: true, hasUnknown: false };
  }
  return { class: 'unknown', kinds: unique, count: refs.length, hasExport, hasOutbox, hasUnknown: true };
}

/**
 * Batch M: honesty from affected_refs without claiming worker completion.
 * Mixed/unknown stay pending with partial/refused/error; never done / never full-chain.
 */
export function honestyForAffectedRefs(refs: unknown): PersonalDeletionMarkerHonesty {
  const c = classifyAffectedRefs(refs);
  switch (c.class) {
    case 'empty':
      return {
        processingState: 'pending',
        asyncCleanup: 'empty',
        exportRevoke: 'not_ready',
        outboxTombstone: 'not_ready',
        note: 'affected_refs 为空：可走 Batch H async cleanup；导出撤权 / outbox 扫墓不适用，不宣称全链路。',
        mixedKindClass: 'empty',
        mixedDisposition: 'surfaced',
      };
    case 'export_only':
      return {
        processingState: 'pending',
        asyncCleanup: 'not_ready',
        exportRevoke: 'not_ready',
        outboxTombstone: 'not_ready',
        note: 'affected_refs 均为 export：可走 Batch I export revoke；未宣称已跑完，不宣称全链路。',
        mixedKindClass: 'export_only',
        mixedDisposition: 'surfaced',
      };
    case 'outbox_only':
      return {
        processingState: 'pending',
        asyncCleanup: 'not_ready',
        exportRevoke: 'not_ready',
        outboxTombstone: 'not_ready',
        note: 'affected_refs 均为 outbox：可走 Batch J outbox tombstone；未宣称已跑完，不宣称全链路。',
        mixedKindClass: 'outbox_only',
        mixedDisposition: 'surfaced',
      };
    case 'mixed':
      return mixedKindHonesty(c);
    case 'unknown':
      return unknownKindHonesty(c);
    case 'error':
    default:
      return {
        processingState: 'pending',
        asyncCleanup: 'error',
        exportRevoke: 'error',
        outboxTombstone: 'error',
        note: 'affected_refs 不可读：诚实标 error，拒绝假装完成或全链路。',
        mixedKindClass: 'error',
        mixedDisposition: 'surfaced',
      };
  }
}

/** Mixed export+outbox: stay pending; residual paths that appear are partial (not ran_*). */
export function mixedKindHonesty(classification?: Pick<AffectedRefsClassification, 'hasExport' | 'hasOutbox' | 'count'>): PersonalDeletionMarkerHonesty {
  const hasExport = classification?.hasExport !== false;
  const hasOutbox = classification?.hasOutbox !== false;
  return {
    processingState: 'pending',
    asyncCleanup: 'not_ready',
    exportRevoke: hasExport ? 'partial' : 'not_ready',
    outboxTombstone: hasOutbox ? 'partial' : 'not_ready',
    note: 'affected_refs mixed (混合) export+outbox：H/I/J 单 kind worker 均不认领；诚实 partial，不宣称全链路 / cron / 完整删除链。',
    mixedKindClass: 'mixed',
    mixedDisposition: 'surfaced',
  };
}

/** Unknown kinds: refuse pretend-complete. */
export function unknownKindHonesty(classification?: Pick<AffectedRefsClassification, 'hasExport' | 'hasOutbox'>): PersonalDeletionMarkerHonesty {
  return {
    processingState: 'pending',
    asyncCleanup: 'not_ready',
    exportRevoke: classification?.hasExport ? 'refused' : 'refused',
    outboxTombstone: classification?.hasOutbox ? 'refused' : 'refused',
    note: 'affected_refs 含未知 kind：拒绝假装完成；不宣称全链路 / cron。',
    mixedKindClass: 'unknown',
    mixedDisposition: 'surfaced',
  };
}

export function parseDeletionMarkerHonesty(value: unknown): PersonalDeletionMarkerHonesty | null {
  if (!value || typeof value !== 'object') return null;
  const row = value as Record<string, unknown>;
  const state = row.processingState;
  if (state !== 'pending' && state !== 'processing' && state !== 'done' && state !== 'failed') return null;
  const status = (v: unknown): DeletionMarkerResidualStatus =>
    v === 'not_ready' || v === 'empty' || v === 'refused' || v === 'error' || v === 'ran_empty' || v === 'ran_refs' || v === 'partial'
      ? v
      : 'not_ready';
  const mixedClass = row.mixedKindClass;
  const mixedDisposition = row.mixedDisposition;
  const out: PersonalDeletionMarkerHonesty = {
    processingState: state,
    asyncCleanup: status(row.asyncCleanup),
    exportRevoke: status(row.exportRevoke),
    outboxTombstone: status(row.outboxTombstone),
    note: typeof row.note === 'string' && row.note ? row.note : pendingDeletionMarkerHonesty().note,
  };
  if (
    mixedClass === 'empty' ||
    mixedClass === 'export_only' ||
    mixedClass === 'outbox_only' ||
    mixedClass === 'mixed' ||
    mixedClass === 'unknown' ||
    mixedClass === 'error'
  ) {
    out.mixedKindClass = mixedClass;
  }
  if (mixedDisposition === 'surfaced' || mixedDisposition === 'idle' || mixedDisposition === 'n/a') {
    out.mixedDisposition = mixedDisposition;
  }
  return out;
}

export function deletionMarkerResidualMessage(kind: DeletionMarkerResidualKind, status: DeletionMarkerResidualStatus = 'not_ready'): string {
  const label =
    kind === 'asyncCleanup' ? '异步清理' : kind === 'exportRevoke' ? '导出撤权' : 'outbox 扫墓';
  switch (status) {
    case 'ran_refs':
      return kind === 'outboxTombstone'
        ? `${label}已对 outbox 类 refs 推进(ran_refs)；导出撤权 / 异步清理仍未就绪，不宣称全链路`
        : `${label}已对 export 类 refs 推进(ran_refs)；outbox 扫墓仍未就绪，不宣称全链路`;
    case 'ran_empty':
      return `${label}已对空 affected_refs 执行（ran_empty）；不表示导出撤权或 outbox 扫墓已完成。`;
    case 'partial':
      return `${label}仅为混合 kind 下的部分态（partial）：单 kind worker 未认领，不宣称已完成或全链路。`;
    case 'empty':
      return `${label}路径为空：尚未接入，没有可展示的完成项。`;
    case 'refused':
      return `${label}已拒绝假装完成：当前仅有 pending 标记，不宣称已执行。`;
    case 'error':
      return `${label}状态读取失败；不会当作已完成。`;
    default:
      return `${label}尚未就绪（not_ready）；DeletionMarker 全链路未宣称完成。`;
  }
}

function residualCountsAsChainProgress(status: DeletionMarkerResidualStatus): boolean {
  return status === 'ran_empty' || status === 'ran_refs';
}

export function deletionMarkerClaimsFullChain(honesty: PersonalDeletionMarkerHonesty | null | undefined): boolean {
  if (!honesty) return false;
  // Full chain requires done + all three residual paths actually progressed (ran_*),
  // not partial / refused / error / empty / not_ready. Mixed honesty never qualifies.
  return (
    honesty.processingState === 'done' &&
    residualCountsAsChainProgress(honesty.asyncCleanup) &&
    residualCountsAsChainProgress(honesty.exportRevoke) &&
    residualCountsAsChainProgress(honesty.outboxTombstone)
  );
}

/** Soft refuse copy when UI tries to treat residuals as done. */
export function deletionMarkerFullChainRefused(): string {
  return '删除标记异步全链路尚未就绪，不能当作已完成异步清理、导出撤权或 outbox 扫墓。';
}
