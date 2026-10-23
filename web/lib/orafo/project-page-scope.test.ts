import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSession } from "@/components/auth-gate";
import Home from "@/app/page";
import type { Session } from "@/lib/orafo/types";

vi.mock("@/components/auth-gate", () => ({ useSession: vi.fn() }));
let session: Session;
beforeEach(() => {
  session = { workspace: { id: "workspace-a" }, user: { id: "user-a" }, csrfToken: "token-a" } as Session;
  vi.mocked(useSession).mockImplementation(() => ({ session, signOut: vi.fn() }));
});
describe("project page account boundary", () => {
  it("remounts project and assistant state when either the account or workspace changes", () => {
    const original = Home().key;
    session = { ...session, user: { ...session.user, id: "user-b" } };
    const anotherUser = Home().key;
    session = { ...session, workspace: { ...session.workspace, id: "workspace-b" } };
    expect(anotherUser).not.toBe(original);
    expect(Home().key).not.toBe(anotherUser);
  });
  it("keeps the original page state during ordinary renewal of the same session", () => {
    const original = Home().key;
    session = { ...session, csrfToken: "renewed-token" };
    expect(Home().key).toBe(original);
  });
});
