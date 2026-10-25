import { expect, it } from 'vitest';
import { memoryWriteConflictMessage } from './personal-memory-write-error';
it('distinguishes a correction-chain refusal from a supplied CAS revision', () => {
  expect(memoryWriteConflictMessage({ code: 'revision_conflict', message: '同一更正链中已有启用的记忆，请先核对并停用当前值' })).toContain('更正链已有启用');
  expect(memoryWriteConflictMessage({ code: 'revision_conflict', currentRevision: 3, message: '同一更正链中已有启用的记忆，请先核对并停用当前值' })).toContain('版本已变化');
});
it('preserves the reviewed scope boundary without inventing an external writer', () => {
  const message = memoryWriteConflictMessage({ code: 'revision_conflict', message: '只能替代相同适用范围内当前启用的记忆，请重新读取后核对' });
  expect(message).toContain('同一范围'); expect(message).not.toContain('别处');
});
it('does not display arbitrary server diagnostics or trust another error code', () => {
  expect(memoryWriteConflictMessage({ code: 'revision_conflict', message: 'PRIVATE_DIAGNOSTIC' })).not.toContain('PRIVATE');
  expect(memoryWriteConflictMessage({ code: 'another', currentRevision: 3, message: '同一更正链中已有启用的记忆，请先核对并停用当前值' })).toContain('未被接受');
});
