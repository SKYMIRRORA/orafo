import { describe, expect, it } from "vitest";
import { OrafoApiError } from "./http";
import {
  botGoalsEmptyNote,
  botListEmptyNote,
  botListFailureMessage,
  botListKindFromError,
  botListKindFromResult,
} from "./bot-list-honesty";

describe("bot list honesty kinds", () => {
  it("maps ok empty vs ok list", () => {
    expect(botListKindFromResult({ status: "ok", bots: [], goals: [] })).toBe("empty");
    expect(
      botListKindFromResult({
        status: "ok",
        bots: [{ id: "b1", name: "A", roleBrief: "x", inProgressCount: 0 }],
        goals: [],
      }),
    ).toBe("ok");
  });

  it("keeps unauthorized / forbidden / load-error distinct from empty", () => {
    expect(botListKindFromResult({ status: "unauthorized" })).toBe("unauthorized");
    expect(botListKindFromResult({ status: "forbidden" })).toBe("forbidden");
    expect(botListKindFromResult({ status: "load-error" })).toBe("load-error");
    expect(botListKindFromError(new OrafoApiError(401, { code: "unauthorized", message: "x" }))).toBe("unauthorized");
    expect(botListKindFromError(new OrafoApiError(403, { code: "forbidden", message: "x" }))).toBe("forbidden");
    expect(botListKindFromError(new Error("network"))).toBe("load-error");
  });

  it("failure copy never claims empty list", () => {
    for (const kind of ["unauthorized", "forbidden", "load-error"] as const) {
      const message = botListFailureMessage(kind);
      expect(message).toContain("不是空列表");
      expect(message).toContain("没有新建");
    }
    expect(botListFailureMessage("unauthorized")).toContain("重新登录");
    expect(botListFailureMessage("forbidden")).toContain("没有权限");
    expect(botListFailureMessage("load-error")).toContain("暂时取不到");
  });

  it("honest empty notes do not blame fail or permission", () => {
    expect(botListEmptyNote()).toContain("不是读取失败");
    expect(botListEmptyNote()).toContain("不是权限不足");
    expect(botGoalsEmptyNote()).toContain("不是读取失败");
  });
});
