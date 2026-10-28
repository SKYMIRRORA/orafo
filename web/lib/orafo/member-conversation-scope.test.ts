import { describe, expect, it } from 'vitest';
import { MemberConversationScope } from './member-conversation-scope';
import type { PersonalConversationDetail } from './personal-agent-runtime';
const C = '11111111-1111-4111-8111-111111111111', OTHER = '22222222-2222-4222-8222-222222222222';
const P = '33333333-3333-4333-8333-333333333333', B = '44444444-4444-4444-8444-444444444444';
function detail(id = C, projectId: string | null = P): PersonalConversationDetail {
  return { conversation: { id, personaId: 'episode_writer', title: '讨论', revision: 1, createdAt: '', updatedAt: '' }, turns: [{ id: OTHER, text: '原请求', createdAt: '', proposals: [], run: { id: OTHER, state: 'succeeded', planRevision: 1, scope: {}, createdAt: '', updatedAt: '', personalAgent: { useMemories: false, profileRevision: 0, memoryRevisions: {}, memberPersonaId: 'episode_writer', ...(projectId ? { projectId, branchId: B } : {}) } } }] };
}
const input = (value: PersonalConversationDetail | null = detail()) => ({ conversationId: C, detail: value, loading: false, working: false, projectsReady: true, projectIds: [P] });
describe('member conversation project restoration', () => {
  it('restores only the original bound project and branch after both history and current projects load', () => {
    const scope = new MemberConversationScope('episode_writer');
    expect(scope.restore({ ...input(), projectsReady: false }).ready).toBe(false);
    expect(scope.restore(input())).toEqual({ conversationId: C, ready: true, scope: { projectId: P, branchId: B } });
  });
  it('preserves a deliberate workspace choice through later history polling', () => {
    const scope = new MemberConversationScope('episode_writer'); scope.restore(input());
    scope.choose(C);
    expect(scope.restore(input())).toEqual({ conversationId: C, ready: true });
  });
  it('resets for another conversation and ignores an old response, without overriding a subsequent explicit project choice', () => {
    const scope = new MemberConversationScope('episode_writer'); scope.restore(input());
    expect(scope.restore({ ...input(), conversationId: OTHER })).toEqual({ conversationId: OTHER, ready: false });
    scope.choose(OTHER, { projectId: P });
    expect(scope.restore({ ...input(detail(OTHER)), conversationId: OTHER }).scope).toEqual({ projectId: P });
  });
  it('blocks an unavailable original project until an explicit new choice, even if a later list includes it', () => {
    const scope = new MemberConversationScope('episode_writer');
    expect(scope.restore({ ...input(), projectIds: [] })).toMatchObject({ ready: true, error: expect.stringContaining('不可访问') });
    expect(scope.restore(input()).error).toContain('不可访问');
    scope.choose(C);
    expect(scope.restore(input())).toEqual({ conversationId: C, ready: true });
  });
  it('waits for the first accepted turn during implicit creation instead of prematurely choosing workspace', () => {
    const scope = new MemberConversationScope('episode_writer'), empty = detail(); empty.turns = [];
    expect(scope.restore({ ...input(empty), working: true }).ready).toBe(false);
    expect(scope.restore({ ...input(), working: true }).scope).toEqual({ projectId: P, branchId: B });
  });
  it('restores an explicitly workspace-scoped last turn and refuses a substituted member identity', () => {
    const scope = new MemberConversationScope('episode_writer');
    expect(scope.restore(input(detail(C, null)))).toEqual({ conversationId: C, ready: true });
    const wrong = detail(OTHER); wrong.conversation.personaId = 'director';
    expect(scope.restore({ ...input(wrong), conversationId: OTHER }).error).toContain('成员身份');
  });
});
