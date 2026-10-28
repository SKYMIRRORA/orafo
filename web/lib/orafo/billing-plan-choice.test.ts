import { describe, expect, it } from "vitest";
import { membershipPlanChoice, resolvePlanIntentChoice } from "./billing-plan-choice";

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

describe('independent scheduled membership cycle', () => {
  const base = { plans: [{id:'chenghuai'},{id:'yishi'}], subscription: {tier:'chenghuai',cycle:'month'}, intent:null, draftTier:null, draftCycle:null };
  it('defaults to a different plan but allows the current tier on a different cycle', () => {
    expect(resolvePlanIntentChoice(base)).toEqual({tier:'yishi',cycle:'month',same:false});
    expect(resolvePlanIntentChoice({...base,draftTier:'chenghuai',draftCycle:'year'})).toEqual({tier:'chenghuai',cycle:'year',same:false});
    expect(resolvePlanIntentChoice({...base,draftTier:'chenghuai',draftCycle:'month'})).toEqual({tier:'chenghuai',cycle:'month',same:true});
  });
  it('preserves a newer local tier and cycle over later mutable server reads', () => {
    expect(resolvePlanIntentChoice({...base,intent:{tier:'chenghuai',cycle:'month'},draftTier:'yishi',draftCycle:'year'})).toEqual({tier:'yishi',cycle:'year',same:false});
  });
  it('recovers an existing reservation cycle without inventing a purchase or changing its tier', () => {
    expect(resolvePlanIntentChoice({...base,intent:{tier:'chenghuai',cycle:'year'}})).toEqual({tier:'chenghuai',cycle:'year',same:false});
  });
});
