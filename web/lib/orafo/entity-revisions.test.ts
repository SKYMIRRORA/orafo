import { describe, expect, it, vi } from "vitest";
import { getEntityRevision, listEntityRevisions } from "./entity-revisions";

const scope = {
  projectId: "11111111-1111-4111-8111-111111111111",
  branchId: "22222222-2222-4222-8222-222222222222",
  entityId: "33333333-3333-4333-8333-333333333333",
};

describe("entity-revisions RO client", () => {
  it("lists metadata with branchId and never posts", async () => {
    const request = vi.fn(async (method: string, path: string) => {
      expect(method).toBe("GET");
      expect(path).toContain(`branchId=${scope.branchId}`);
      expect(path).toContain(`/entities/${scope.entityId}/revisions?`);
      expect(path).not.toMatch(/\/revisions\/\d+/);
      return {
        revisions: [{
          revision: 2,
          commandId: "44444444-4444-4444-8444-444444444444",
          createdAt: "2026-10-30T05:00:00.000Z",
          hasSnapshot: true,
          resourceType: "novel_record",
        }],
      };
    });
    const rows = await listEntityRevisions(scope, { request } as never);
    expect(rows).toHaveLength(1);
    expect(rows[0]?.revision).toBe(2);
    expect(request).toHaveBeenCalledTimes(1);
  });

  it("reads one revision snapshot without restore semantics", async () => {
    const request = vi.fn(async (method: string, path: string) => {
      expect(method).toBe("GET");
      expect(path).toContain(`/revisions/2?`);
      expect(path).toContain(`branchId=${scope.branchId}`);
      return {
        resourceId: scope.entityId,
        resourceType: "novel_record",
        revision: 2,
        commandId: "44444444-4444-4444-8444-444444444444",
        createdAt: "2026-10-30T05:00:00.000Z",
        branchId: scope.branchId,
        snapshot: { kind: "outline", key: "active", value: { title: "旧总纲" } },
      };
    });
    const view = await getEntityRevision(scope, 2, { request } as never);
    expect(view.revision).toBe(2);
    expect(view.snapshot).toMatchObject({ kind: "outline" });
  });
});
