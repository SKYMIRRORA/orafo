import { describe, expect, it } from "vitest";
import { canvasObjectTextApplyMessage, canvasObjectTextApplyRefusal } from "./canvas-object-text-apply";

const action = {
  projectId: "11111111-1111-4111-8111-111111111111",
  branchId: "22222222-2222-4222-8222-222222222222",
  targetObjectId: "33333333-3333-4333-8333-333333333333",
  targetRevision: 2,
};

describe("canvasObjectTextApplyRefusal", () => {
  it("allows a matching project/branch/node/revision", () => {
    expect(canvasObjectTextApplyRefusal({
      action,
      projectId: action.projectId,
      branchId: action.branchId,
      nodeExists: true,
      entity: { id: action.targetObjectId, revision: 2 },
    })).toBeNull();
  });

  it("refuses stale revisions and missing entities without writing", () => {
    expect(canvasObjectTextApplyRefusal({
      action,
      projectId: action.projectId,
      branchId: action.branchId,
      nodeExists: true,
      entity: { id: action.targetObjectId, revision: 3 },
    })).toBe("revision_mismatch");
    expect(canvasObjectTextApplyRefusal({
      action,
      projectId: action.projectId,
      branchId: action.branchId,
      nodeExists: true,
      entity: null,
    })).toBe("missing_revision");
    expect(canvasObjectTextApplyMessage("revision_mismatch")).toContain("重新提出");
    expect(canvasObjectTextApplyMessage("missing_revision")).toContain("没有写入");
  });
});
