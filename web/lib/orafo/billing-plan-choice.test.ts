import { describe, expect, it } from "vitest";
import { membershipPlanChoice } from "./billing-plan-choice";

describe("membership plan choice", () => {
  it("explains an active membership without creating a tier-change order", () => {
    expect(membershipPlanChoice({ owner: true, active: true, subscribed: true, busy: false }).kind).toBe("current");
    const hold = membershipPlanChoice({ owner: true, active: false, subscribed: true, endsAt: "2026/11/28", busy: false });
    expect(hold.disabled).toBe(false);
    expect(hold.kind).toBe("hold");
    expect(hold.notice).toContain("2026/11/28");
    expect(hold.notice).toContain("不会创建换档订单");
  });

  it("lets an editor read why only the owner can buy", () => {
    const choice = membershipPlanChoice({ owner: false, active: false, subscribed: false, busy: false });
    expect(choice.disabled).toBe(false);
    expect(choice.kind).toBe("owner");
    expect(choice.notice).toContain("所有者");
  });

  it("keeps an unsubscribed owner on the existing purchase path", () => {
    expect(membershipPlanChoice({ owner: true, active: false, subscribed: false, busy: false })).toEqual({ disabled: false, kind: "select", notice: "" });
    expect(membershipPlanChoice({ owner: true, active: false, subscribed: false, busy: true }).disabled).toBe(true);
  });
});
