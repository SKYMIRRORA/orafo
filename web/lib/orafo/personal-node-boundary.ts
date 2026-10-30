/**
 * Node conversation delete/fork honesty on personal-agent surfaces (Batch O).
 * Thin sync-tombstone slice authorized for node logical delete; DeletionMarker
 * cron / async cleanup / export revoke / outbox / full-chain NOT claimed.
 * Do not edit conversation-history* (mod-3).
 */

export type PersonalNodeAction = 'delete' | 'fork';

/** data-node-hard-delete attr values (never claim full-chain done). */
export type NodeHardDeleteDataAttr = 'sync-tombstone' | 'empty' | 'error' | 'partial';

export type PersonalNodeActionHeader =
  | { kind: 'thin'; title: string; body: string }
  | { kind: 'refuse'; title: string; body: string };

/** Confirm / honesty headers for node actions exposed near personal surfaces. */
export function personalNodeActionHeader(action: PersonalNodeAction): PersonalNodeActionHeader {
  if (action === 'delete') {
    return {
      kind: 'thin',
      title: '节点会话同步墓碑删除（薄片）',
      body: '节点会话提供同步逻辑删除/墓碑（CAS revision + deletion_epoch）。DeletionMarker cron / 异步清理 / 导出撤权 / outbox / 全链路仍未就绪；禁止假升完成。',
    };
  }
  return {
    kind: 'refuse',
    title: '节点另开对话未在本表面提供',
    body: '个人智能体表面的「从此处另开对话」仅针对个人会话 fork。节点 fork 未接入本表面；禁止当作已完成节点 fork。',
  };
}

/** Honesty envelope mirroring harness NodeDeletionHonestyEnvelope residuals. */
export function personalNodeHardDeleteHonesty(sync: 'applied' | 'empty' | 'error' | 'partial' = 'applied'): {
  syncTombstone: string;
  deletionMarker: string;
  asyncCleanup: string;
  exportRevoke: string;
  outboxTombstone: string;
  cronDispatch: string;
  fullChain: string;
  note: string;
} {
  const base = {
    syncTombstone: sync,
    deletionMarker: 'not_ready',
    asyncCleanup: 'not_ready',
    exportRevoke: 'not_ready',
    outboxTombstone: 'not_ready',
    cronDispatch: 'not_ready',
    fullChain: 'not_ready',
    note: 'Batch O node sync tombstone only; DeletionMarker cron / async cleanup / export revoke / outbox / full-chain not claimed',
  };
  if (sync === 'empty') {
    return { ...base, deletionMarker: 'empty', note: 'Batch O: no node conversation delete target; DeletionMarker cron / full-chain not claimed' };
  }
  if (sync === 'error') {
    return { ...base, deletionMarker: 'error', asyncCleanup: 'error', fullChain: 'refused', note: 'Batch O: node delete error residual; refuse pretend DeletionMarker cron / full-chain complete' };
  }
  if (sync === 'partial') {
    return { ...base, deletionMarker: 'partial', note: 'Batch O: node sync tombstone partial honesty; DeletionMarker cron / full-chain still residual' };
  }
  return base;
}

/** Workspace data-node-hard-delete attr for the thin sync-tombstone slice. */
export function personalNodeHardDeleteDataAttr(): NodeHardDeleteDataAttr {
  return 'sync-tombstone';
}

/** Visible/sr-only honesty note for the thin slice (not full-chain done). */
export function personalNodeHardDeleteHonestyNote(): string {
  return personalNodeActionHeader('delete').body;
}

/**
 * Residual: full hard-delete product / DeletionMarker cron still refused.
 * Prefer personalNodeHardDeleteHonestyNote for the thin-slice surface.
 */
export function personalNodeHardDeleteRefused(): string {
  return '节点硬删除全链路未完成：DeletionMarker cron / 异步清理 / 导出撤权 / outbox 扫墓仍未就绪；禁止假升完成。';
}

export function personalNodeForkRefused(): string {
  return personalNodeActionHeader('fork').body;
}

/** Personal delete confirm header (honest; not node hard-delete full-chain). */
export function personalDeleteConfirmHeader(): { title: string; body: string } {
  return {
    title: '确认删除这段个人对话',
    body: '确认删除这段个人对话？删除后不可从这里恢复。此为个人逻辑删除 + DeletionMarker pending，不是节点硬删除全链路，也不宣称异步全链路完成。',
  };
}
