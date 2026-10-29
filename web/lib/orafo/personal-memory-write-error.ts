type MemoryConflict = { code: string; message: string; currentRevision?: number };

// revision_conflict covers both CAS and a domain invariant. Only a supplied
// currentRevision proves a version mismatch; never infer an external editor.
export function memoryWriteConflictMessage(error: MemoryConflict): string {
  if (error.code === 'revision_conflict' && Number.isSafeInteger(error.currentRevision) && error.currentRevision! > 0) return '这条记忆的版本已变化。输入仍保留，请核对当前记录后再保存。';
  if (error.code === 'revision_conflict' && error.message === '同一更正链中已有启用的记忆，请先核对并停用当前值') return '同一更正链已有启用的记忆。请先核对并停用当前值，再决定是否启用这一条。输入仍保留。';
  if (error.code === 'revision_conflict' && error.message === '只能替代相同适用范围内当前启用的记忆，请重新读取后核对') return '只能更正同一范围内当前启用的记忆。输入仍保留，请重新选择并核对原记录。';
  return '这次记忆操作未被接受。输入仍保留，请核对当前记录后再决定。';
}
