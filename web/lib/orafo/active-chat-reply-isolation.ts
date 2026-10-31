/** Track A honesty: A₁→B→A₂ late/stale chat-reply isolation.
 *
 * When the active Agent/conversation target changes (A₁ → B → A₂, or B → A₂),
 * a late packet whose conversationId / agentId / epoch / requestId no longer
 * matches the active target must not apply into the wrong surface. Matching
 * current replies still apply. Callers that already gate on view/epoch keep
 * those checks; this helper names the apply contract for the shared sink.
 */
export type ActiveChatReplyTarget = {
  conversationId: string | null | undefined;
  agentId?: string | null;
  epoch: number;
  requestId?: string | null;
};

export type IncomingChatReply = {
  conversationId: string;
  agentId?: string | null;
  epoch: number;
  requestId?: string | null;
};

export type ActiveChatReplyRejectReason =
  | "no_active_target"
  | "conversation_mismatch"
  | "agent_mismatch"
  | "epoch_mismatch"
  | "request_mismatch";

export type ActiveChatReplyDecision =
  | { apply: true }
  | { apply: false; reason: ActiveChatReplyRejectReason };

function normAgent(id: string | null | undefined): string {
  return id ?? "";
}

/** Decide whether an incoming reply may apply to the current active target. */
export function decideActiveChatReply(
  active: ActiveChatReplyTarget,
  incoming: IncomingChatReply,
): ActiveChatReplyDecision {
  if (!active.conversationId) return { apply: false, reason: "no_active_target" };
  if (active.conversationId !== incoming.conversationId) {
    return { apply: false, reason: "conversation_mismatch" };
  }
  if (normAgent(active.agentId) !== normAgent(incoming.agentId)) {
    return { apply: false, reason: "agent_mismatch" };
  }
  if (active.epoch !== incoming.epoch) {
    return { apply: false, reason: "epoch_mismatch" };
  }
  if (
    active.requestId != null &&
    active.requestId !== "" &&
    incoming.requestId != null &&
    incoming.requestId !== "" &&
    active.requestId !== incoming.requestId
  ) {
    return { apply: false, reason: "request_mismatch" };
  }
  return { apply: true };
}

/** Convenience boolean for call sites that only need drop-vs-apply. */
export function shouldApplyActiveChatReply(
  active: ActiveChatReplyTarget,
  incoming: IncomingChatReply,
): boolean {
  return decideActiveChatReply(active, incoming).apply;
}
