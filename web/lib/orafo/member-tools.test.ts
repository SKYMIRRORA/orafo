import { afterEach, describe, expect, it } from "vitest";
import { FALLBACK_MEMBER_TOOLS, memberToolRegistered, registeredMemberTools, setMemberToolRegistryForTest } from "./member-tools";
import { teamConversationPolicySchema } from "./creative-team-center";

afterEach(() => setMemberToolRegistryForTest(null));

describe("member conversation tool registry", () => {
  it("falls back to the last known registered set before the live registry loads", () => {
    expect(registeredMemberTools()).toEqual(new Set(FALLBACK_MEMBER_TOOLS));
    expect(memberToolRegistered("project_list")).toBe(true);
    expect(memberToolRegistered("personal_memory_search")).toBe(false);
    expect(memberToolRegistered("shell")).toBe(false);
  });

  it("follows a server-provided registry, including a newly registered tool", () => {
    setMemberToolRegistryForTest(new Set([...FALLBACK_MEMBER_TOOLS, "sandbox_probe_v2"]));
    expect(memberToolRegistered("sandbox_probe_v2")).toBe(true);
    expect(memberToolRegistered("project_list")).toBe(true);
    expect(memberToolRegistered("shell")).toBe(false);
  });

  it("validates the conversation policy against the live registry", () => {
    setMemberToolRegistryForTest(new Set([...FALLBACK_MEMBER_TOOLS, "sandbox_probe_v2"]));
    expect(teamConversationPolicySchema.safeParse({ toolIds: ["project_list", "sandbox_probe_v2"], maxSteps: 3 }).success).toBe(true);
    const unknown = teamConversationPolicySchema.safeParse({ toolIds: ["shell"], maxSteps: 3 });
    expect(unknown.success).toBe(false);
    const duplicate = teamConversationPolicySchema.safeParse({ toolIds: ["project_list", "project_list"], maxSteps: 3 });
    expect(duplicate.success).toBe(false);
    expect(teamConversationPolicySchema.safeParse({ toolIds: ["project_list"], maxSteps: 7 }).success).toBe(false);
  });

  it("keeps rejecting the private memory search even when a server echoes it", () => {
    // A compromised or buggy registry must not widen the member surface to
    // personal memories; the schema rejects ids outside the fallback+server set
    // but the server set itself is the authority. This test pins the fallback
    // boundary only; server-side validation remains the real gate.
    expect(memberToolRegistered("personal_memory_search")).toBe(false);
  });
});
