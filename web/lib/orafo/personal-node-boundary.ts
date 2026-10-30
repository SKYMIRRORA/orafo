/**
 * Node conversation delete/fork honesty on personal-agent surfaces (Batch G).
 * 禁假硬删: personal-agent never claims node hard-delete or node fork completion.
 * Do not edit conversation-history* (mod-3).
 */

export type PersonalNodeAction = 'delete' | 'fork';

/** Confirm / refuse headers for node actions exposed near personal surfaces. */
export function personalNodeActionHeader(action: PersonalNodeAction): { kind: 'refuse'; title: string; body: string } {
  if (action === 'delete') {
    return {
      kind: 'refuse',
      title: '节点会话不提供硬删除',
      body: '个人智能体表面仅支持个人对话的逻辑删除确认。节点侧仍为归档；禁止假硬删，未宣称节点硬删除完成。',
    };
  }
  return {
    kind: 'refuse',
    title: '节点另开对话未在本表面提供',
    body: '个人智能体表面的「从此处另开对话」仅针对个人会话 fork。节点 fork 未接入本表面；禁止当作已完成节点 fork。',
  };
}

export function personalNodeHardDeleteRefused(): string {
  return personalNodeActionHeader('delete').body;
}

export function personalNodeForkRefused(): string {
  return personalNodeActionHeader('fork').body;
}

/** Personal delete confirm header (honest; not node hard-delete). */
export function personalDeleteConfirmHeader(): { title: string; body: string } {
  return {
    title: '确认删除这段个人对话',
    body: '确认删除这段个人对话？删除后不可从这里恢复。此为个人逻辑删除 + DeletionMarker pending，不是节点硬删除，也不宣称异步全链路完成。',
  };
}
