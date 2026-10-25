import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSession } from "@/components/auth-gate";
import Home from "@/app/page";
import type { Session } from "@/lib/orafo/types";
import type { ReactElement, ReactNode } from 'react';

vi.mock("@/components/auth-gate", () => ({ useSession: vi.fn() }));
vi.mock('@/lib/orafo/cache', () => ({
 useCacheScope: () => null,
 cacheScopeKey: () => '',
 CacheScopeProvider: ({children}: {children: ReactNode}) => children,
 useCacheBootstrap: ({workspaceId,userId}: {workspaceId:string;userId:string}) => ({scope:{schemaVersion:1,authorityId:'11111111-1111-4111-8111-111111111111',dataEpoch:'1',workspaceId,actorId:userId,accessEpoch:'1',serverTime:'2026-10-24T00:00:00Z'},loading:false,error:null,refresh:vi.fn(async()=>undefined)}),
}));
function privatePageBoundary(){
 const bootstrap=Home() as ReactElement<{value:{workspaceId:string;actorId:string};children:ReactElement}>;
 expect(bootstrap.props.value.workspaceId).toBe(session.workspace.id);
 expect(bootstrap.props.value.actorId).toBe(session.user.id);
 return bootstrap.props.children;
}
let session: Session;
beforeEach(() => {
  session = { workspace: { id: "workspace-a" }, user: { id: "user-a" }, csrfToken: "token-a" } as Session;
  vi.mocked(useSession).mockImplementation(() => ({ session, signOut: vi.fn(), refreshDeveloperAccess: vi.fn(async () => false) }));
});
describe("project page account boundary", () => {
  it("remounts project and assistant state when either the account or workspace changes", () => {
    const original = privatePageBoundary().key;
    session = { ...session, user: { ...session.user, id: "user-b" } };
    const anotherUser = privatePageBoundary().key;
    session = { ...session, workspace: { ...session.workspace, id: "workspace-b" } };
    expect(anotherUser).not.toBe(original);
    expect(privatePageBoundary().key).not.toBe(anotherUser);
  });
  it("keeps the original page state during ordinary renewal of the same session", () => {
    const original = privatePageBoundary().key;
    session = { ...session, csrfToken: "renewed-token" };
    expect(privatePageBoundary().key).toBe(original);
  });
  it('keeps private page and draft scope when only the developer grant changes or expires', () => {
    session = { ...session, developer: true }; const original = privatePageBoundary().key;
    session = { ...session, developer: false }; expect(privatePageBoundary().key).toBe(original);
    session = { ...session, developer: undefined }; expect(privatePageBoundary().key).toBe(original);
  });
});
