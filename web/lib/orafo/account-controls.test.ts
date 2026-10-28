import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

function storage() {
  const values = new Map<string, string>();
  return { getItem: vi.fn((key: string) => values.get(key) ?? null), setItem: vi.fn((key: string, value: string) => { values.set(key, value); }), removeItem: vi.fn(), values };
}

describe("account controls", () => {
  beforeEach(() => { vi.resetModules(); vi.stubGlobal("localStorage", storage()); vi.stubGlobal("document", { documentElement: { dataset: {}, style: {} } }); });
  afterEach(() => { vi.unstubAllGlobals(); });

  it("keeps dark appearance, a visible watermark and manual generation until the person changes them", async () => {
    const controls = await import("./account-controls");
    expect(controls.readAccountControls()).toEqual(controls.DEFAULT_ACCOUNT_CONTROLS);
    expect(controls.readAccountControls()).toBe(controls.readAccountControls());
    expect(controls.saveAccountControls({ ...controls.readAccountControls(), appearance: "light", generation: "automatic", watermark: { show: false, text: "  " } })).toBe(true);
    expect(controls.readAccountControls().appearance).toBe("light");
    expect(controls.readAccountControls().generation).toBe("automatic");
    expect(controls.readAccountControls().watermark).toEqual({ show: false, text: "AI生成" });
    expect(document.documentElement.dataset.appearance).toBe("light");
  });

  it("drops unknown plugins and keeps the ledger spend order readable", async () => {
    localStorage.setItem("orafo:account-controls:v1", JSON.stringify({ version: 1, pluginIds: ["service-text", "remote-plugin", "service-text"], budget: { enabled: true, threshold: 2500 } }));
    vi.resetModules();
    const fresh = await import("./account-controls");
    expect(fresh.readAccountControls().pluginIds).toEqual(["service-text"]);
    expect(fresh.readAccountControls().budget).toEqual({ enabled: true, threshold: 2500 });
    expect(fresh.creditSpendOrder.map(item => item.id)).toEqual(["expiry", "daily", "trial", "subscription", "topup"]);
  });

  it("records a redemption code locally without granting credits", async () => {
    const controls = await import("./account-controls");
    expect(controls.recordRedemption("ab").ok).toBe(false);
    const saved = controls.recordRedemption(" welcome-1 ");
    expect(saved.ok).toBe(true);
    expect(saved.message).toContain("不会变成积分");
    expect(saved.message).not.toContain("ORAFO_REDEEM_CODES");
    expect(controls.readAccountControls().redemptionNotes.map(item => item.code)).toEqual(["WELCOME-1"]);
    expect(JSON.stringify(controls.readAccountControls())).not.toContain("credits");
  });

  it("describes a balance reminder without treating it as project spend", async () => {
    const { budgetNotice } = await import("./account-controls");
    expect(budgetNotice(null, 1000, false)).toContain("可以打开余额提醒");
    expect(budgetNotice(null, 1000, true)).toContain("正在读取工作室余额");
    expect(budgetNotice(800, 1000, true)).toContain("不高于提醒阈值");
    expect(budgetNotice(800, 1000, true)).toContain("单独确认报价");
    expect(budgetNotice(2400, 1000, true)).toContain("不是单个项目的累计消耗");
  });
});
