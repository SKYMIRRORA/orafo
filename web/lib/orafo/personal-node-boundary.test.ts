import { describe, expect, it } from 'vitest';
import {
  personalDeleteConfirmHeader,
  personalNodeActionHeader,
  personalNodeForkRefused,
  personalNodeHardDeleteRefused,
} from './personal-node-boundary';

describe('personal-node-boundary (Batch G)', () => {
  it('refuses fake node hard-delete and node fork claims', () => {
    const del = personalNodeActionHeader('delete');
    expect(del.kind).toBe('refuse');
    expect(del.title).toContain('硬删除');
    expect(personalNodeHardDeleteRefused()).toContain('禁止假硬删');
    expect(personalNodeForkRefused()).toContain('节点 fork 未接入');
  });

  it('personal delete confirm header stays logical-delete honest', () => {
    const h = personalDeleteConfirmHeader();
    expect(h.title).toContain('确认删除这段个人对话');
    expect(h.body).toContain('逻辑删除');
    expect(h.body).not.toContain('硬删除已完成');
  });
});
