import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { OrafoApiError } from "./http";
import {
  creationDraftRetainedOnFailure,
  creationHandoffScopeAligned,
  homeStudioCreateFailureMessage,
  isRealProjectId,
  nextCreationHandoffScope,
  pawFirstSendFailureMessage,
} from "./home-studio-paw-handoff";

const REAL = "a1b2c3d4-e5f6-7890-abcd-ef1234567890";
const REAL_B = "b2c3d4e5-f6a7-8901-bcde-f12345678901";

describe("isRealProjectId", () => {
  it("accepts server UUID and rejects empty/local fakes", () => {
    expect(isRealProjectId(REAL)).toBe(true);
    expect(isRealProjectId("")).toBe(false);
    expect(isRealProjectId("local-only")).toBe(false);
    expect(isRealProjectId(undefined)).toBe(false);
    expect(isRealProjectId(null)).toBe(false);
  });
});

describe("creationHandoffScopeAligned", () => {
  it("requires matching project; branch only when both set", () => {
    expect(creationHandoffScopeAligned({ projectId: REAL }, { projectId: REAL })).toBe(true);
    expect(creationHandoffScopeAligned({ projectId: REAL, branchId: "b1" }, { projectId: REAL, branchId: "b1" })).toBe(true);
    expect(creationHandoffScopeAligned({ projectId: REAL, branchId: "b1" }, { projectId: REAL, branchId: "b2" })).toBe(false);
    expect(creationHandoffScopeAligned({ projectId: REAL }, { projectId: REAL_B })).toBe(false);
    expect(creationHandoffScopeAligned({ projectId: REAL }, undefined)).toBe(false);
    expect(creationHandoffScopeAligned({ projectId: REAL, branchId: "b1" }, { projectId: REAL })).toBe(true);
  });
});

describe("nextCreationHandoffScope", () => {
  it("adopts live Studio after create when PAW had none or still tracked prior Studio", () => {
    const next = { projectId: REAL_B, branchId: "nb" };
    expect(nextCreationHandoffScope({ previousChosen: undefined, priorStudio: undefined, nextStudio: next })).toEqual(next);
    expect(
      nextCreationHandoffScope({
        previousChosen: { projectId: REAL, branchId: "ob" },
        priorStudio: { projectId: REAL, branchId: "ob" },
        nextStudio: next,
      }),
    ).toEqual(next);
  });

  it("keeps a manually chosen different project", () => {
    const manual = { projectId: REAL, branchId: "m" };
    const next = { projectId: REAL_B, branchId: "nb" };
    expect(
      nextCreationHandoffScope({
        previousChosen: manual,
        priorStudio: { projectId: REAL_B, branchId: "other" },
        nextStudio: next,
      }),
    ).toEqual(manual);
  });
});

describe("homeStudioCreateFailureMessage", () => {
  it("distinguishes 401, 403, network; always retains draft and denies new project", () => {
    const s401 = homeStudioCreateFailureMessage(new OrafoApiError(401, { code: "unauthorized", message: "x" }));
    expect(s401).toContain("会话已失效");
    expect(s401).toContain("草稿已保留");
    expect(s401).toContain("没有新项目");

    const s403 = homeStudioCreateFailureMessage(new OrafoApiError(403, { code: "forbidden", message: "x" }));
    expect(s403).toContain("没有权限创建");
    expect(s403).toContain("不是网络故障");
    expect(s403).toContain("没有新项目");
    expect(s403).not.toContain("会话已失效");

    const net = homeStudioCreateFailureMessage(new TypeError("Failed to fetch"));
    expect(net).toContain("网络暂时不可用");
    expect(net).toContain("不是权限不足");
    expect(net).toContain("草稿已保留");

    const generic = homeStudioCreateFailureMessage(new Error("boom"));
    expect(generic).toContain("创建失败");
    expect(generic).toContain("草稿已保留");
    expect(generic).toContain("没有新项目");
  });
});

describe("pawFirstSendFailureMessage", () => {
  it("distinguishes 401, 403, network; always retains request content", () => {
    const s401 = pawFirstSendFailureMessage(new OrafoApiError(401, { code: "unauthorized", message: "x" }));
    expect(s401).toContain("会话已失效");
    expect(s401).toContain("请求内容已保留");

    const s403 = pawFirstSendFailureMessage(new OrafoApiError(403, { code: "forbidden", message: "x" }));
    expect(s403).toContain("没有权限发送");
    expect(s403).toContain("不是网络故障");
    expect(s403).toContain("请求内容已保留");

    const net = pawFirstSendFailureMessage(new TypeError("Failed to fetch"));
    expect(net).toContain("网络暂时不可用");
    expect(net).toContain("请求内容已保留");

    expect(pawFirstSendFailureMessage(new Error("x"))).toContain("请求内容已保留");
  });
});

describe("creation draft-on-fail contract + wiring", () => {
  it("exposes retain-on-failure contract", () => {
    expect(creationDraftRetainedOnFailure()).toBe(true);
  });

  it("wires create honesty into Home/Studio page and PAW first-send", () => {
    const page = readFileSync(new URL("../../app/page.tsx", import.meta.url), "utf8");
    expect(page).toContain("homeStudioCreateFailureMessage");
    expect(page).toContain("isRealProjectId");
    expect(page).toContain("home-studio-paw-handoff");

    const paw = readFileSync(new URL("../../components/assistant/personal-agent-workspace.tsx", import.meta.url), "utf8");
    expect(paw).toContain("pawFirstSendFailureMessage");
    expect(paw).toContain("nextCreationHandoffScope");
    expect(paw).toContain("home-studio-paw-handoff");
    // send catch must pass error into honesty helper (not swallow as empty catch)
    expect(paw).toMatch(/catch\s*\(\s*error\s*\)\s*\{\s*setLocalNotice\(\s*pawFirstSendFailureMessage\(\s*error\s*\)\s*\)/);
  });
});
