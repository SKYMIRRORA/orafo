/** Shared gates for the canvas bottom composer (D1-07). */
export function composerInputLocked(opts: {
  readOnlyReason?: string | null;
  canEdit?: boolean;
  canSubmit?: boolean;
}) {
  const reason =
    opts.readOnlyReason?.trim() ||
    (opts.canEdit === false ? "当前草稿不可编辑。" : undefined);
  const editBlocked = !!reason || opts.canEdit === false;
  const submitBlocked = editBlocked || opts.canSubmit === false;
  const submitReason = reason || (opts.canSubmit === false ? "当前草稿还不能发送。" : undefined);
  return { editBlocked, submitBlocked, reason, submitReason };
}

/** Multi-select rename applies the same title to every live id (D1-09). */
export function titleTargetsForSelection(selectedIds: string[], primaryId: string) {
  const ids = selectedIds.length > 1 ? selectedIds : selectedIds.length === 1 ? selectedIds : [primaryId];
  return [...new Set(ids.filter(Boolean))];
}
