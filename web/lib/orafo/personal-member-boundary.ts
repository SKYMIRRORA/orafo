/** Client fence between personal-private surfaces and member-persona preview. */
export function isMemberAgentNamespace(namespace: string | null | undefined): boolean {
  return typeof namespace === 'string' && namespace.includes(':member:');
}

export function personalPrivateMutationRefused(
  kind: 'delete' | 'fork' | 'profile' | 'memory',
): string {
  switch (kind) {
    case 'delete':
      return '成员对话预览不支持删除个人对话。';
    case 'fork':
      return '成员对话预览不支持从此处另开个人对话。';
    case 'profile':
      return '成员对话预览不能读写个人资料。';
    case 'memory':
      return '成员对话预览不能读写个人记忆。';
  }
}

/** True when a conversation row is bound to a member persona (not personal-private). */
export function conversationIsMemberBound(personaId: string | undefined | null): boolean {
  return typeof personaId === 'string' && personaId.length > 0;
}
