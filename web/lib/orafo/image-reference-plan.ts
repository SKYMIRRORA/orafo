import type { NodeKind, ProjectReference } from "@/lib/studio";
import { imageQuoteItems } from "./generation-quote";

export type ImageReferencePlan = { assetIds: string[]; sourceSnapshot: ProjectReference[] };

export function imageReferencePlanQuoteItems(input: { ratio: string; count: number; cards: { id: string; kind: NodeKind }[]; plans: Record<string, ImageReferencePlan>; model?: string }) {
  if (!Number.isSafeInteger(input.count) || input.count < 1 || input.count > 9) throw new Error("出图张数还不能报价");
  return input.cards.flatMap(card => {
    const plan = input.plans[card.id];
    if (!plan || JSON.stringify(plan.assetIds) !== JSON.stringify(plan.sourceSnapshot.map(row => row.assetId))) throw new Error("参考计划无法核对，请重新确认。");
    const items = [];
    // The existing quantity confirmation supports at most nine images. Quote
    // the same calls in existing <=4-call rows; each Run remains one image.
    for (let left = input.count; left > 0; left -= 4) items.push(...imageQuoteItems({ ratio: input.ratio, count: Math.min(4, left), referenceImages: plan.assetIds.length, cards: [card], ...(input.model ? { model: input.model } : {}) }));
    return items;
  });
}

export function assertSameImageReferencePlan(expected: ImageReferencePlan, current: ImageReferencePlan) {
  if (JSON.stringify(expected) !== JSON.stringify(current)) throw new Error("实际参考或来源版本已改变，请重新确认；本次没有发送。");
}
