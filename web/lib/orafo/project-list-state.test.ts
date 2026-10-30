import { describe, expect, it } from "vitest";
import { projectListPartialLoadNotice, projectListState } from "./project-list-state";

const leaked = "read failed http://127.0.0.1:8790 localhost token=secret";

describe("projectListState", () => {
  it("shows 正在读取项目 and no action while the list is loading", () => {
    const result = projectListState({ phase: "loading", count: 0, query: "" });
    expect(result).toEqual({ title: "正在读取项目" });
    expect(result).not.toHaveProperty("action");
  });

  it("keeps loading ahead of a search that has not settled", () => {
    expect(projectListState({ phase: "loading", count: 0, query: "雾" })).toEqual({ title: "正在读取项目" });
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

  it("returns no empty state when the list is ready and has projects", () => {
    expect(projectListState({ phase: "ready", count: 2, query: "" })).toBeNull();
    expect(projectListState({ phase: "ready", count: 1, query: "雾" })).toBeNull();
    expect(projectListState({ phase: "loading", count: 1, query: "" })).toBeNull();
    expect(projectListState({ phase: "error", count: 1, query: "", message: leaked })).toBeNull();
  });
});

describe("projectListPartialLoadNotice", () => {
  it("is silent when nothing failed", () => {
    expect(projectListPartialLoadNotice(0, 3)).toBeNull();
    expect(projectListPartialLoadNotice(-1, 3)).toBeNull();
  });

  it("names omitted failures without leaking secrets", () => {
    expect(projectListPartialLoadNotice(2, 5)).toBe("有 2 个工程暂时读不出，已从列表省略；可稍后刷新再试。");
    expect(projectListPartialLoadNotice(3, 3)).toBe("本页 3 个工程都暂时读不出，可以稍后刷新再试。");
  });
});
