import { describe, expect, it } from "vitest";
import { assetLibraryActiveScopeHint, assetLibraryResultsScopeNote } from "./asset-library-scope";

describe("assetLibraryScope (W01)", () => {
  it("explains active vs archived scope on empty catalog", () => {
    const hint = assetLibraryActiveScopeHint();
    expect(hint).toContain("未归档");
    expect(hint).toContain("存储页");
  });

  it("keeps results footer pointing at storage for archives", () => {
    expect(assetLibraryResultsScopeNote(3, false)).toBe(
      "3 项资产 · 当前可访问的未归档项目。已归档文件请到存储页查看与导入。",
    );
    expect(assetLibraryResultsScopeNote(2, true)).toContain("已读取资产");
  });
});
