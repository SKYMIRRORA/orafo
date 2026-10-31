import { describe, expect, it } from "vitest";
import {
  classifyNamedReadSelect,
  readOnlySelectDefaultId,
  resolveUniqueNamedReadId,
  sameNameBlocksSilentSelect,
  sameNameReadOptionLabel,
  selectDisplayName,
} from "./same-name-read-select";
import { soleSelectDefaultId } from "./sole-select-default";

describe("selectDisplayName / classifyNamedReadSelect (A24-N06)", () => {
  it("trims display names and applies empty fallback", () => {
    expect(selectDisplayName("  雨夜  ")).toBe("雨夜");
    expect(selectDisplayName("   ", "未命名")).toBe("未命名");
    expect(selectDisplayName(null, "未命名")).toBe("未命名");
  });

  it("classifies unique / ambiguous / missing by display name", () => {
    const options = [
      { id: "a", name: "雨夜来信" },
      { id: "b", name: "雨夜来信" },
      { id: "c", name: "别处" },
    ];
    expect(classifyNamedReadSelect({ options, name: "别处" })).toBe("unique");
    expect(classifyNamedReadSelect({ options, name: "雨夜来信" })).toBe("ambiguous");
    expect(classifyNamedReadSelect({ options, name: "没有" })).toBe("missing");
  });

  it("treats blank names via emptyFallback as a shared display key", () => {
    const options = [
      { id: "a", name: "  " },
      { id: "b", name: "" },
    ];
    expect(classifyNamedReadSelect({ options, name: "", emptyFallback: "未命名" })).toBe("ambiguous");
  });
});

describe("resolveUniqueNamedReadId (A24-N06)", () => {
  it("returns the sole matching id and refuses ambiguous or missing names", () => {
    const options = [
      { id: "a", name: "同名" },
      { id: "b", name: "同名" },
      { id: "c", name: "独一" },
    ];
    expect(resolveUniqueNamedReadId({ options, name: "独一" })).toBe("c");
    expect(resolveUniqueNamedReadId({ options, name: "同名" })).toBe("");
    expect(resolveUniqueNamedReadId({ options, name: "没有" })).toBe("");
  });
});

describe("sameNameBlocksSilentSelect / readOnlySelectDefaultId (A24-N06)", () => {
  it("blocks silent pick when the candidate display name collides", () => {
    const options = [
      { id: "a", name: "同名项目" },
      { id: "b", name: "同名项目" },
      { id: "c", name: "其他" },
    ];
    expect(sameNameBlocksSilentSelect({ options, candidateId: "a" })).toBe(true);
    expect(sameNameBlocksSilentSelect({ options, candidateId: "c" })).toBe(false);
    expect(sameNameBlocksSilentSelect({ options, candidateId: "missing" })).toBe(true);
  });

  it("keeps selected and sole-selects like soleSelectDefaultId", () => {
    expect(readOnlySelectDefaultId({ options: [{ id: "only", name: "x" }], selectedId: "" })).toBe("only");
    expect(readOnlySelectDefaultId({ options: [{ id: "a" }, { id: "b" }], selectedId: "pending" })).toBe("pending");
    expect(readOnlySelectDefaultId({ options: [{ id: "a", name: "一" }, { id: "b", name: "二" }], selectedId: "" })).toBe("");
  });

  it("preferFirstIfUniqueName allows first only when its name is unique", () => {
    const unique = [
      { id: "a", name: "甲" },
      { id: "b", name: "乙" },
    ];
    const collision = [
      { id: "a", name: "同名" },
      { id: "b", name: "同名" },
    ];
    expect(readOnlySelectDefaultId({ options: unique, selectedId: "", preferFirstIfUniqueName: true })).toBe("a");
    expect(readOnlySelectDefaultId({ options: collision, selectedId: "", preferFirstIfUniqueName: true })).toBe("");
  });

  it("soleSelectDefaultId KEEP — many ids still refuse silent pick", () => {
    expect(soleSelectDefaultId({ options: [{ id: "a" }, { id: "b" }], selectedId: "" })).toBe("");
    expect(soleSelectDefaultId({ options: [{ id: "only" }], selectedId: "" })).toBe("only");
  });
});

describe("sameNameReadOptionLabel (A24-N06)", () => {
  it("appends a short id only when the display name collides", () => {
    const options = [
      { id: "aaaaaaaa-1111", name: "张三" },
      { id: "bbbbbbbb-2222", name: "张三" },
      { id: "cccccccc-3333", name: "李四" },
    ];
    expect(sameNameReadOptionLabel({ options, id: "aaaaaaaa-1111", name: "张三" })).toBe("张三 · aaaaaaaa");
    expect(sameNameReadOptionLabel({ options, id: "cccccccc-3333", name: "李四" })).toBe("李四");
  });

  it("disambiguates emptyFallback collisions", () => {
    const options = [
      { id: "aaaaaaaa-1111", name: "" },
      { id: "bbbbbbbb-2222", name: "  " },
    ];
    expect(sameNameReadOptionLabel({ options, id: "aaaaaaaa-1111", name: "", emptyFallback: "未命名" })).toBe(
      "未命名 · aaaaaaaa",
    );
  });
});
