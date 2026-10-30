import { describe, expect, it } from "vitest";
import { composerInputLocked, titleTargetsForSelection } from "./canvas-composer-gates";
import { polishAudioDescription } from "./node-look";

describe("canvas composer gates (Batch6)", () => {
  it("locks edit and submit when history is read-only", () => {
    const locked = composerInputLocked({ readOnlyReason: "话题已归档，只读查看原记录；明确恢复后才可继续发送。" });
    expect(locked.editBlocked).toBe(true);
    expect(locked.submitBlocked).toBe(true);
    expect(locked.reason).toContain("归档");
  });

  it("locks submit when draft cannot submit even if editable", () => {
    const locked = composerInputLocked({ canEdit: true, canSubmit: false });
    expect(locked.editBlocked).toBe(false);
    expect(locked.submitBlocked).toBe(true);
    expect(locked.submitReason).toContain("不能发送");
  });

  it("renames every live id when multi-selected", () => {
    expect(titleTargetsForSelection(["a", "b", "c"], "a")).toEqual(["a", "b", "c"]);
    expect(titleTargetsForSelection(["a"], "a")).toEqual(["a"]);
    expect(titleTargetsForSelection([], "primary")).toEqual(["primary"]);
  });

  it("polishes audio description locally without inventing content", () => {
    const noisy = "请生成一段音频描述：  雨声  渐渐变大 。";
    const result = polishAudioDescription(noisy);
    expect(result.changed).toBe(true);
    expect(result.text).toContain("雨声");
    expect(result.text).not.toMatch(/^请生成/);
    expect(polishAudioDescription("清晰的雨声").changed).toBe(false);
    expect(polishAudioDescription("").changed).toBe(false);
  });
});
