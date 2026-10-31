import { describe, expect, it } from "vitest";
import { OrafoApiError } from "./http";
import { botListErrorResult } from "./bot-list-store";
import {
  botDetailKindFromLoadStatus,
  botDetailMissingNote,
  botDetailShellKind,
  botDetailStatusNote,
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

  it("asserts 401 ≠ 403 ≠ empty ≠ load-error as a closed set", () => {
    const kinds = [
      botListKindFromResult({ status: "ok", bots: [], goals: [] }),
      botListKindFromResult({ status: "unauthorized" }),
      botListKindFromResult({ status: "forbidden" }),
      botListKindFromResult({ status: "load-error" }),
      botListKindFromError(new OrafoApiError(401, { code: "unauthorized", message: "x" })),
      botListKindFromError(new OrafoApiError(403, { code: "forbidden", message: "x" })),
      botListKindFromError(new TypeError("fetch failed")),
      botListErrorResult(new OrafoApiError(401, { code: "unauthorized", message: "x" })).status,
      botListErrorResult(new OrafoApiError(403, { code: "forbidden", message: "x" })).status,
      botListErrorResult(new Error("boom")).status,
    ] as const;
    expect(kinds).toEqual([
      "empty",
      "unauthorized",
      "forbidden",
      "load-error",
      "unauthorized",
      "forbidden",
      "load-error",
      "unauthorized",
      "forbidden",
      "load-error",
    ]);
    const uniqueFail = new Set(["unauthorized", "forbidden", "load-error", "empty"]);
    expect(uniqueFail.size).toBe(4);
    expect(botListKindFromResult({ status: "unauthorized" })).not.toBe("empty");
    expect(botListKindFromResult({ status: "forbidden" })).not.toBe("empty");
    expect(botListKindFromResult({ status: "load-error" })).not.toBe("empty");
    expect(botListKindFromResult({ status: "unauthorized" })).not.toBe(
      botListKindFromResult({ status: "forbidden" }),
    );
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

  it("detail missing ≠ shell; presence helper is not auth", () => {
    expect(botDetailShellKind(undefined)).toBe("missing");
    expect(botDetailShellKind(null)).toBe("missing");
    expect(
      botDetailShellKind({ id: "b1", name: "A", roleBrief: "x", inProgressCount: 0 }),
    ).toBe("shell");
    const missingNote = botDetailMissingNote();
    expect(missingNote).toContain("未找到");
    expect(missingNote).toContain("不是未登录");
    expect(missingNote).toContain("不是无权限");
    expect(missingNote).toContain("也不是列表加载失败");
    // Presence-only helper stays shell|missing (auth comes from load status mapper)
    expect(botDetailShellKind(undefined)).not.toBe("unauthorized" as never);
    expect(botDetailShellKind(undefined)).not.toBe("forbidden" as never);
    expect(botDetailShellKind(undefined)).not.toBe("empty" as never);
  });

  it("detail load kinds: missing ≠ unauthorized ≠ forbidden ≠ load-error ≠ shell", () => {
    expect(botDetailKindFromLoadStatus("ok")).toBe("shell");
    expect(botDetailKindFromLoadStatus("missing")).toBe("missing");
    expect(botDetailKindFromLoadStatus("unauthorized")).toBe("unauthorized");
    expect(botDetailKindFromLoadStatus("forbidden")).toBe("forbidden");
    expect(botDetailKindFromLoadStatus("load-error")).toBe("load-error");
    expect(botDetailKindFromLoadStatus("loading")).toBe("loading");
    const kinds = [
      botDetailKindFromLoadStatus("missing"),
      botDetailKindFromLoadStatus("unauthorized"),
      botDetailKindFromLoadStatus("forbidden"),
      botDetailKindFromLoadStatus("load-error"),
      botDetailKindFromLoadStatus("ok"),
    ] as const;
    expect(kinds).toEqual(["missing", "unauthorized", "forbidden", "load-error", "shell"]);
    expect(new Set(kinds).size).toBe(5);
    expect(botDetailKindFromLoadStatus("unauthorized")).not.toBe(
      botDetailKindFromLoadStatus("forbidden"),
    );
    expect(botDetailKindFromLoadStatus("missing")).not.toBe(
      botDetailKindFromLoadStatus("unauthorized"),
    );
  });

  it("detail status copy never claims the wrong kind", () => {
    expect(botDetailStatusNote("unauthorized")).toContain("重新登录");
    expect(botDetailStatusNote("unauthorized")).toContain("不是未找到");
    expect(botDetailStatusNote("unauthorized")).toContain("也不是无权限");
    expect(botDetailStatusNote("forbidden")).toContain("没有权限");
    expect(botDetailStatusNote("forbidden")).toContain("不是未找到");
    expect(botDetailStatusNote("forbidden")).toContain("不是未登录");
    expect(botDetailStatusNote("load-error")).toContain("暂时读不出来");
    expect(botDetailStatusNote("load-error")).toContain("不是未找到");
    expect(botDetailStatusNote("missing")).toContain("未找到");
    expect(botDetailStatusNote("missing")).toBe(botDetailMissingNote());
  });
});
