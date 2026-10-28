export type MembershipPlanKind = "current" | "owner" | "hold" | "select";
export type MembershipPlanChoice = { disabled: boolean; kind: MembershipPlanKind; notice: string };

const ownerNotice = "只有工作室所有者可以购买会员。编辑可以查看方案，不能创建订单。";

export function membershipPlanChoice(input: { owner: boolean; active: boolean; subscribed: boolean; endsAt?: string; busy: boolean }): MembershipPlanChoice {
  if (input.active) return { disabled: true, kind: "current", notice: "" };
  if (input.busy) return { disabled: true, kind: !input.owner ? "owner" : input.subscribed ? "hold" : "select", notice: "" };
  if (!input.owner) return { disabled: false, kind: "owner", notice: ownerNotice };
  if (input.subscribed) return { disabled: false, kind: "hold", notice: `当前会员到 ${input.endsAt || "到期日"} 到期。有效期内不会创建换档订单，也不会扣新的会员费。到期后可以在这里选择新方案。` };
  return { disabled: false, kind: "select", notice: "" };
}
