import { describe, expect, it } from "vitest";
import { productVisualReadonlyNotice } from "./product-visual-ui";

describe("product visual readonly notice", () => {
  it("returns null when readiness is missing or editable", () => {
    expect(productVisualReadonlyNotice(null)).toBeNull();
    expect(productVisualReadonlyNotice(undefined)).toBeNull();
    expect(productVisualReadonlyNotice({ canEdit: true })).toBeNull();
  });

  it("derives readonly copy from canEdit=false without inventing role fields", () => {
    const notice = productVisualReadonlyNotice({ canEdit: false });
    expect(notice).toMatch(/只读/);
    expect(notice).toMatch(/编辑或 owner/);
    expect(notice).not.toMatch(/GPU|MuseTalk|已上/);
  });
});
