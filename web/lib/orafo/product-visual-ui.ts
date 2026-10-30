import type { ProductVisualReadiness } from "./product-visual";

/** Honest readonly copy from readiness.canEdit only — ready has no role/reason field. */
export function productVisualReadonlyNotice(
  ready: Pick<ProductVisualReadiness, "canEdit"> | null | undefined,
): string | null {
  if (!ready || ready.canEdit) return null;
  return "当前身份是只读：不能安装、预览背景、构图、检查或下载新工程包。需要编辑或 owner 权限才能制作；已有制作记录仍可在下方查看。";
}
