/**
 * Honest DeletionMarker residual surfaces (Batch G/H/I/J).
 * Mig 159 pending marker already ships; Batch H async-cleanup for empty affected_refs; Batch I export-revoke for
 * export-kind refs; Batch J outbox-tombstone for outbox-kind refs. Mixed-kind chain / cron remain residual —
 * refuse or empty honestly, never pretend full chain done.
 */

export type DeletionMarkerProcessingState = 'pending' | 'processing' | 'done' | 'failed';

export type DeletionMarkerResidualKind = 'asyncCleanup' | 'exportRevoke' | 'outboxTombstone';

/** Residual honesty. `ran_empty` = Batch H empty-refs; `ran_refs` = Batch I export / Batch J outbox. */
export type DeletionMarkerResidualStatus = 'not_ready' | 'empty' | 'refused' | 'error' | 'ran_empty' | 'ran_refs';

export type PersonalDeletionMarkerHonesty = {
  processingState: DeletionMarkerProcessingState;
  asyncCleanup: DeletionMarkerResidualStatus;
  exportRevoke: DeletionMarkerResidualStatus;
  outboxTombstone: DeletionMarkerResidualStatus;
  note: string;
};

/** Default honesty envelope after sync DELETE + pending marker write (before worker). */
export function pendingDeletionMarkerHonesty(): PersonalDeletionMarkerHonesty {
  return {
    processingState: 'pending',
    asyncCleanup: 'not_ready',
    exportRevoke: 'not_ready',
    outboxTombstone: 'not_ready',
    note: 'DeletionMarker 仅为 pending；异步清理 / 导出撤权 / outbox 扫墓尚未就绪，不宣称全链路完成。',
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
  };
}

export function parseDeletionMarkerHonesty(value: unknown): PersonalDeletionMarkerHonesty | null {
  if (!value || typeof value !== 'object') return null;
  const row = value as Record<string, unknown>;
  const state = row.processingState;
  if (state !== 'pending' && state !== 'processing' && state !== 'done' && state !== 'failed') return null;
  const status = (v: unknown): DeletionMarkerResidualStatus =>
    v === 'not_ready' || v === 'empty' || v === 'refused' || v === 'error' || v === 'ran_empty' || v === 'ran_refs' ? v : 'not_ready';
  return {
    processingState: state,
    asyncCleanup: status(row.asyncCleanup),
    exportRevoke: status(row.exportRevoke),
    outboxTombstone: status(row.outboxTombstone),
    note: typeof row.note === 'string' && row.note ? row.note : pendingDeletionMarkerHonesty().note,
  };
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

export function deletionMarkerClaimsFullChain(honesty: PersonalDeletionMarkerHonesty | null | undefined): boolean {
  if (!honesty) return false;
  // Full chain requires all three residual paths past not_ready — ran_empty / ran_refs alone is not enough.
  return honesty.processingState === 'done'
    && honesty.asyncCleanup !== 'not_ready'
    && honesty.exportRevoke !== 'not_ready'
    && honesty.outboxTombstone !== 'not_ready';
}

/** Soft refuse copy when UI tries to treat residuals as done. */
export function deletionMarkerFullChainRefused(): string {
  return '删除标记异步全链路尚未就绪，不能当作已完成异步清理、导出撤权或 outbox 扫墓。';
}
