import type { PersonalConversationDetail, PersonalRuntimeScope } from './personal-agent-runtime';

export type MemberScopeState = { conversationId: string | null; ready: boolean; scope?: PersonalRuntimeScope; error?: string };
type RestoreInput = { conversationId: string | null; detail: PersonalConversationDetail | null; loading: boolean; working: boolean; projectsReady: boolean; projectIds: readonly string[] };
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** Restore one verified conversation once; subsequent user choices outrank polling. */
export class MemberConversationScope {
  private selected: string | null | undefined;
  private initialized = false;
  private state: MemberScopeState = { conversationId: null, ready: false };
  constructor(private readonly personaId: string) {}
  private select(conversationId: string | null) {
    if (this.selected === conversationId) return;
    this.selected = conversationId; this.initialized = false;
    this.state = { conversationId, ready: false };
  }
  choose(conversationId: string | null, scope?: PersonalRuntimeScope): MemberScopeState {
    this.select(conversationId); this.initialized = true;
    return this.state = { conversationId, ready: true, ...(scope ? { scope: { ...scope } } : {}) };
  }
  restore(input: RestoreInput): MemberScopeState {
    this.select(input.conversationId);
    if (this.initialized) return this.state;
    if (!input.conversationId) return this.choose(null);
    const detail = input.detail;
    if (input.loading || !input.projectsReady || !detail || detail.conversation.id !== input.conversationId || input.working && !detail.turns.length) return this.state;
    const blocked = (error: string) => { this.initialized = true; return this.state = { conversationId: input.conversationId, ready: true, error }; };
    if (detail.conversation.personaId !== this.personaId) return blocked('原对话的成员身份尚未核对，请重新读取。');
    if (!detail.turns.length) return this.choose(input.conversationId);
    const original = detail.turns.at(-1)!.run.personalAgent;
    if (original?.memberPersonaId !== this.personaId) return blocked('原对话的成员运行范围尚未核对，请明确选择本次范围。');
    if (!original.projectId) return this.choose(input.conversationId);
    if (!input.projectIds.includes(original.projectId)) return blocked('原对话使用的项目当前不可访问。请明确选择本次范围后再发送。');
    if (!original.branchId || !UUID.test(original.branchId) || original.targetObjectId && !UUID.test(original.targetObjectId)) return blocked('原对话的项目范围尚未核对，请明确选择本次范围。');
    return this.choose(input.conversationId, { projectId: original.projectId, branchId: original.branchId, ...(original.targetObjectId ? { targetObjectId: original.targetObjectId } : {}) });
  }
}
