import { describe, expect, it } from "vitest";
import {
  decideActiveChatReply,
  shouldApplyActiveChatReply,
} from "./active-chat-reply-isolation";

const A1 = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
const B = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb";
const A2 = "cccccccc-cccc-4ccc-8ccc-cccccccccccc";
const AGENT_A = "screenwriter";
const AGENT_B = "director";
const AGENT_A2 = "editor";

describe("active-chat-reply-isolation A1→B→A2", () => {
  it("ignores a late A1 reply after switch to B then A2", () => {
    const active = { conversationId: A2, agentId: AGENT_A2, epoch: 3 };
    const lateA1 = { conversationId: A1, agentId: AGENT_A, epoch: 1 };
    expect(decideActiveChatReply(active, lateA1)).toEqual({
      apply: false,
      reason: "conversation_mismatch",
    });
    expect(shouldApplyActiveChatReply(active, lateA1)).toBe(false);
  });

  it("ignores a late B reply after switch B→A2", () => {
    const active = { conversationId: A2, agentId: AGENT_A2, epoch: 3 };
    const lateB = { conversationId: B, agentId: AGENT_B, epoch: 2 };
    expect(decideActiveChatReply(active, lateB)).toEqual({
      apply: false,
      reason: "conversation_mismatch",
    });
  });

  it("still applies a matching current A2 reply", () => {
    const active = { conversationId: A2, agentId: AGENT_A2, epoch: 3, requestId: "req-a2" };
    const current = { conversationId: A2, agentId: AGENT_A2, epoch: 3, requestId: "req-a2" };
    expect(decideActiveChatReply(active, current)).toEqual({ apply: true });
    expect(shouldApplyActiveChatReply(active, current)).toBe(true);
  });

  it("rejects epoch mismatch even when conversation and agent match", () => {
    const active = { conversationId: A2, agentId: AGENT_A2, epoch: 3 };
    const staleEpoch = { conversationId: A2, agentId: AGENT_A2, epoch: 1 };
    expect(decideActiveChatReply(active, staleEpoch)).toEqual({
      apply: false,
      reason: "epoch_mismatch",
    });
  });

  it("rejects agentId mismatch on the same conversation id", () => {
    const active = { conversationId: A2, agentId: AGENT_A2, epoch: 3 };
    const wrongAgent = { conversationId: A2, agentId: AGENT_A, epoch: 3 };
    expect(decideActiveChatReply(active, wrongAgent)).toEqual({
      apply: false,
      reason: "agent_mismatch",
    });
  });

  it("rejects requestId mismatch when both sides carry a request id", () => {
    const active = { conversationId: A2, agentId: AGENT_A2, epoch: 3, requestId: "req-new" };
    const lateReq = { conversationId: A2, agentId: AGENT_A2, epoch: 3, requestId: "req-old" };
    expect(decideActiveChatReply(active, lateReq)).toEqual({
      apply: false,
      reason: "request_mismatch",
    });
  });

  it("treats missing/empty requestId as unconstrained", () => {
    const active = { conversationId: A2, agentId: AGENT_A2, epoch: 3 };
    const incoming = { conversationId: A2, agentId: AGENT_A2, epoch: 3, requestId: "any" };
    expect(shouldApplyActiveChatReply(active, incoming)).toBe(true);
    expect(
      shouldApplyActiveChatReply(
        { ...active, requestId: "req" },
        { conversationId: A2, agentId: AGENT_A2, epoch: 3 },
      ),
    ).toBe(true);
  });

  it("drops when there is no active conversation target", () => {
    expect(
      decideActiveChatReply(
        { conversationId: null, agentId: AGENT_A2, epoch: 3 },
        { conversationId: A2, agentId: AGENT_A2, epoch: 3 },
      ),
    ).toEqual({ apply: false, reason: "no_active_target" });
  });

  it("treats null/undefined agentId as the same personal (non-member) agent", () => {
    expect(
      shouldApplyActiveChatReply(
        { conversationId: A2, agentId: null, epoch: 1 },
        { conversationId: A2, epoch: 1 },
      ),
    ).toBe(true);
  });
});
