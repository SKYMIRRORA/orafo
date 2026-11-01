import { describe, expect, it } from "vitest";
import { projectListPhaseFromError, projectListState } from "./project-list-state";

const leaked = "read failed http://127.0.0.1:8790 localhost token=secret";

describe("projectListState", () => {
  it("shows 正在读取项目 and no action while the list is loading", () => {
    const result = projectListState({ phase: "loading", count: 0, query: "" });
    expect(result).toEqual({ title: "正在读取项目" });
    expect(result).not.toHaveProperty("action");
  });

  it("keeps loading ahead of a search that has not settled", () => {
    expect(projectListState({ phase: "loading", count: 0, query: "影" })).toEqual({ title: "正在读取项目" });
  });

  it("shows the retry copy on error and drops the caught message", () => {
    const result = projectListState({ phase: "error", count: 0, query: "", message: leaked });
    expect(result).toEqual({ title: "项目暂时没有读出来，可以再试一次", action: "再试一次" });
    const text = JSON.stringify(result);
    expect(text).not.toContain(leaked);
    expect(text).not.toContain("http://");
    expect(text).not.toContain("localhost");
    expect(text).not.toContain("token=");
  });

  it("uses the error title when a failed list is also an empty search", () => {
    const result = projectListState({ phase: "error", count: 0, query: "http://localhost/?token=abc", message: leaked });
    expect(result).toEqual({ title: "项目暂时没有读出来，可以再试一次", action: "再试一次" });
    expect(JSON.stringify(result)).not.toMatch(/http:\/\/|localhost|token=/);
  });

  it("shows 还没有项目 and 新建 only after a successful empty list", () => {
    expect(projectListState({ phase: "ready", count: 0, query: "" })).toEqual({ title: "还没有项目", action: "新建" });
  });

  it("shows 没有找到匹配的项目 and 清除搜索 when a search matches nothing", () => {
    const result = projectListState({ phase: "ready", count: 0, query: "http://localhost/?token=abc" });
    expect(result).toEqual({ title: "没有找到匹配的项目", action: "清除搜索" });
    expect(JSON.stringify(result)).not.toMatch(/http:\/\/|localhost|token=/);
  });

  it("shows forbidden copy with no retry or create action", () => {
    const result = projectListState({ phase: "forbidden", count: 0, query: "", message: leaked });
    expect(result?.title).toContain("403");
    expect(result?.title).toContain("这不是空列表");
    expect(result).not.toHaveProperty("action");
    const text = JSON.stringify(result);
    expect(text).not.toContain(leaked);
    expect(text).not.toContain("再试一次");
    expect(text).not.toContain("新建");
    expect(text).not.toContain("还没有项目");
    expect(text).not.toContain("401");
  });

  it("shows unauthorized copy with no retry or create action", () => {
    const result = projectListState({ phase: "unauthorized", count: 0, query: "", message: leaked });
    expect(result?.title).toContain("401");
    expect(result?.title).toContain("这不是空列表");
    expect(result).not.toHaveProperty("action");
    const text = JSON.stringify(result);
    expect(text).not.toContain(leaked);
    expect(text).not.toContain("403");
    expect(text).not.toContain("再试一次");
    expect(text).not.toContain("新建");
    expect(text).not.toContain("还没有项目");
  });

  it("keeps forbidden and unauthorized ahead of a non-empty search query", () => {
    expect(projectListState({ phase: "forbidden", count: 0, query: "影" })?.title).toContain("403");
    expect(projectListState({ phase: "unauthorized", count: 0, query: "雾" })?.title).toContain("401");
    expect(projectListState({ phase: "unauthorized", count: 0, query: "雾" })?.title).not.toContain("没有找到匹配");
  });

  it("returns no empty state when the list is ready and has projects", () => {
    expect(projectListState({ phase: "ready", count: 2, query: "" })).toBeNull();
    expect(projectListState({ phase: "ready", count: 1, query: "影" })).toBeNull();
    expect(projectListState({ phase: "loading", count: 1, query: "" })).toBeNull();
    expect(projectListState({ phase: "error", count: 1, query: "", message: leaked })).toBeNull();
    expect(projectListState({ phase: "forbidden", count: 1, query: "" })).toBeNull();
    expect(projectListState({ phase: "unauthorized", count: 1, query: "" })).toBeNull();
  });
});

describe("projectListPhaseFromError", () => {
  it("maps 401 to unauthorized and 403 to forbidden", () => {
    expect(projectListPhaseFromError({ status: 401 })).toBe("unauthorized");
    expect(projectListPhaseFromError({ status: 403 })).toBe("forbidden");
  });

  it("maps other failures to error", () => {
    expect(projectListPhaseFromError({ status: 500 })).toBe("error");
    expect(projectListPhaseFromError({ status: 404 })).toBe("error");
    expect(projectListPhaseFromError(new Error("offline"))).toBe("error");
    expect(projectListPhaseFromError(null)).toBe("error");
  });
});
