import type { ProductVisualCandidate, ProductVisualDesignRequest, ProductVisualOperation, ProductVisualView, ProductVisualDesignProperties } from "./product-visual";

export type ProductVisualStage = "source" | "backgrounds" | "designs" | "renders" | "reviews" | "package" | "saved";
export function productVisualStage(view: ProductVisualView): ProductVisualStage {
  if (!view.record.selectedBackground) return "backgrounds";
  const sizes = view.record.plan.input.outputs ?? [];
  if (sizes.some(size => !view.designs?.some(d => d.outputSize === size))) return "designs";
  if (sizes.some(size => !view.renders?.some(r => r.outputSize === size && r.currentDesign && r.output))) return "renders";
  const checked = (size: string) => view.renders?.some(r => r.outputSize === size && r.currentDesign && r.output && r.reviews?.some(review => review.decision === "accepted"));
  if (sizes.some(size => !checked(size))) return "reviews";
  return view.packages?.length ? "saved" : "package";
}
export const productVisualStageLabels: Record<ProductVisualStage, string> = { source: "来源与方法", backgrounds: "比较背景", designs: "保存三种构图", renders: "制作实际 PNG", reviews: "逐张人工检查", package: "登记工程包", saved: "已保存工程包" };
export function productVisualCanWrite(view: ProductVisualView | null, operations: ProductVisualOperation[]) {
  return !!view?.canAct && view.current.state === "current" && !operations.some(op => op.state === "pending");
}
/** Match the original generation, not just an Asset reused by a later candidate. */
export function productVisualCandidateSelected(left: ProductVisualCandidate | null | undefined, right: ProductVisualCandidate | null | undefined) {
  return !!left && !!right && left.itemId === right.itemId && left.generation === right.generation && left.operationId === right.operationId && left.runId === right.runId && left.takeId === right.takeId && left.assetId === right.assetId && left.sha256 === right.sha256;
}
/** Initial layers are a read-only server projection, never a second frontend compiler. */
export function productVisualInitialDesign(view: ProductVisualView, size: string): ProductVisualDesignProperties {
  const template = view.designTemplates.find(value => value.outputSize === size);
  if (!template?.initialProperties) throw new Error(template?.message || "当前尺寸没有可核对的初始构图，请读取原设计。");
  return structuredClone(template.initialProperties);
}
/** The review ID is the original domain UUIDv5 derived from this one author message. */
export async function productVisualReviewId(messageId: string): Promise<string> {
  const hex = messageId.replaceAll("-", "");
  if (!/^[a-f0-9]{32}$/i.test(hex)) throw new Error("原检查消息身份无效");
  const namespace = Uint8Array.from(hex.match(/../g)!.map(v => Number.parseInt(v, 16)));
  const name = new TextEncoder().encode("orafo/film-step/v1\0product-visual/review\0output");
  const bytes = new Uint8Array(namespace.length + name.length); bytes.set(namespace); bytes.set(name, namespace.length);
  const hash = new Uint8Array(await crypto.subtle.digest("SHA-1", bytes)).slice(0, 16);
  hash[6] = (hash[6] & 15) | 80; hash[8] = (hash[8] & 63) | 128;
  const value = [...hash].map(b => b.toString(16).padStart(2, "0")).join("");
  return `${value.slice(0, 8)}-${value.slice(8, 12)}-${value.slice(12, 16)}-${value.slice(16, 20)}-${value.slice(20)}`;
}
