import { describe, expect, it } from "vitest";
import {
  classifyRefreshOutcome,
  refreshAllowsSuccessNotice,
  refreshSuccessNotice,
} from "./refresh-fail-success";

describe("classifyRefreshOutcome (A25-N01)", () => {
  it("is empty when no parts were attempted", () => {
    expect(classifyRefreshOutcome([])).toBe("empty");
  });

  it("is success when every part ok", () => {
    expect(classifyRefreshOutcome([{ ok: true }, { ok: true }])).toBe("success");
  });

  it("is fail when every part failed", () => {
    expect(classifyRefreshOutcome([{ ok: false }, { ok: false }])).toBe("fail");
  });

  it("is partial-fail when some parts failed", () => {
    expect(classifyRefreshOutcome([{ ok: true }, { ok: false }])).toBe("partial-fail");
  });
});

describe("refreshAllowsSuccessNotice (A25-N01)", () => {
  it("blocks success when parts are empty", () => {
    expect(refreshAllowsSuccessNotice([])).toBe(false);
  });

  it("blocks success after an explicit fail", () => {
    expect(refreshAllowsSuccessNotice([{ ok: false }])).toBe(false);
  });

  it("blocks success after a partial fail (primary ok, secondary fail)", () => {
    expect(refreshAllowsSuccessNotice([{ ok: true }, { ok: false }])).toBe(false);
  });

  it("allows success only when every part succeeded", () => {
    expect(refreshAllowsSuccessNotice([{ ok: true }, { ok: true }])).toBe(true);
  });
});

describe("refreshSuccessNotice (A25-N01)", () => {
  const copy = "已读取当前事项和原执行状态。";

  it("returns undefined after failed refresh (no fake success)", () => {
    expect(refreshSuccessNotice([{ ok: true }, { ok: false }], copy)).toBeUndefined();
  });

  it("returns the success copy only on full success", () => {
    expect(refreshSuccessNotice([{ ok: true }, { ok: true }], copy)).toBe(copy);
  });

  it("returns undefined for empty parts", () => {
    expect(refreshSuccessNotice([], copy)).toBeUndefined();
  });
});
