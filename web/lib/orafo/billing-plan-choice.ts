export type MembershipPlanKind = "current" | "owner" | "hold" | "select";
export type MembershipPlanChoice = { disabled: boolean; kind: MembershipPlanKind; notice: string };

type PlanCycle = 'month' | 'year';
export function resolvePlanIntentChoice(input: { plans: readonly { id: string }[]; subscription: { tier: string; cycle: string } | null; intent: { tier: string; cycle: PlanCycle } | null; draftTier: string | null; draftCycle: PlanCycle | null }) {
  const cycle = input.draftCycle ?? input.intent?.cycle ?? 'month';
  const tier = input.draftTier ?? input.intent?.tier ?? input.plans.find(plan => plan.id !== input.subscription?.tier || cycle !== input.subscription?.cycle)?.id ?? '';
  return { tier, cycle, same: tier === input.subscription?.tier && cycle === input.subscription?.cycle };
}

const ownerNotice = "只有工作室所有者可以购买会员。编辑可以查看方案，不能创建订单。";

export function membershipPlanChoice(input: { owner: boolean; active: boolean; subscribed: boolean; endsAt?: string; busy: boolean }): MembershipPlanChoice {
  if (input.active) return { disabled: true, kind: "current", notice: "" };
  if (input.busy) return { disabled: true, kind: !input.owner ? "owner" : input.subscribed ? "hold" : "select", notice: "" };
  if (!input.owner) return { disabled: false, kind: "owner", notice: ownerNotice };
  if (input.subscribed) return { disabled: false, kind: "hold", notice: `当前会员到 ${input.endsAt || "到期日"} 到期。有效期内不会创建换档订单，也不会扣新的会员费。到期后可以在这里选择新方案。` };
  return { disabled: false, kind: "select", notice: "" };
}
