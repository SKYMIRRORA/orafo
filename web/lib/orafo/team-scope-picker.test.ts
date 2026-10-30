import { describe, expect, it } from "vitest";
import { parseTeamScopeBranches, parseTeamScopeProjects, loadTeamScopeBranches, loadTeamScopeProjects } from "./team-scope-picker";

const id = "11111111-1111-4111-8111-111111111111";

describe("team scope picker parsing", () => {
  it("reads current workspace projects and skips archived rows", () => {
    const list = parseTeamScopeProjects({ projects: [
      { id, name: "正片工程", defaultBranchId: id, status: "active" },
      { id: "22222222-2222-4222-8222-222222222222", name: "旧工程", status: "archived" },
    ] });
    expect(list.map(row => row.name)).toEqual(["正片工程"]);
  });

  it("rejects malformed project rows instead of half-rendering", () => {
    expect(() => parseTeamScopeProjects({ projects: [{ id: "not-a-uuid", name: "x" }] })).toThrow();
    expect(() => parseTeamScopeProjects({ projects: [] })).not.toThrow();
    expect(() => parseTeamScopeBranches({ items: [{ id, name: "主线" }, { id: "bad", name: "y" }] })).toThrow();
  });

  it("loads projects and branches through the runtime api", async () => {
    const http = {
      request: async <T,>(method: string, path: string): Promise<T> => (method === "GET" && path === "/projects"
        ? { projects: [{ id, name: "正片工程", status: "active" }] }
        : method === "GET" && path === `/projects/${id}/branches`
          ? { items: [{ id, name: "主线" }, { id: "22222222-2222-4222-8222-222222222222", name: "分镜改稿" }] }
          : (() => { throw new Error(`unexpected ${method} ${path}`); })()) as T,
    };
    expect((await loadTeamScopeProjects(http)).map(row => row.name)).toEqual(["正片工程"]);
    expect((await loadTeamScopeBranches(id, http)).map(row => row.name)).toEqual(["主线", "分镜改稿"]);
  });
});
