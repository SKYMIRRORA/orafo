import type { EntityRow } from "./types";
import type { CanvasObjectTextAction } from "./canvas-agent-actions";

export type CanvasTextApplyRefusal =
  | "project_mismatch"
  | "branch_mismatch"
  | "missing_node"
  | "missing_revision"
  | "revision_mismatch";

/** Pure gate for adopting an object_text suggestion onto a canvas node. */
export function canvasObjectTextApplyRefusal(input: {
  action: Pick<CanvasObjectTextAction, "projectId" | "branchId" | "targetObjectId" | "targetRevision">;
  projectId: string;
  branchId: string | null | undefined;
  nodeExists: boolean;
  entity: Pick<EntityRow, "id" | "revision"> | null | undefined;
}): CanvasTextApplyRefusal | null {
  if (input.projectId !== input.action.projectId) return "project_mismatch";
  if (!input.branchId || input.branchId !== input.action.branchId) return "branch_mismatch";
  if (!input.nodeExists) return "missing_node";
  if (!input.entity || input.entity.id !== input.action.targetObjectId || !Number.isSafeInteger(input.entity.revision) || input.entity.revision < 1) {
    return "missing_revision";
  }
  if (input.entity.revision !== input.action.targetRevision) return "revision_mismatch";
  return null;
}

export function canvasObjectTextApplyMessage(reason: CanvasTextApplyRefusal): string {
  if (reason === "project_mismatch" || reason === "branch_mismatch") return "工程已切换，请重新提出修改建议";
  if (reason === "missing_node") return "目标节点已不在画布上，请重新提出修改建议";
  if (reason === "revision_mismatch") return "节点内容已更新，请重新提出修改建议";
  return "暂时无法核对节点版本，没有写入";
}
