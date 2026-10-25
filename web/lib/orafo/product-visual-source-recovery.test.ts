import { describe, expect, it, vi } from "vitest";
import { restoreProductVisualSourceOperation } from "./product-visual-source-recovery";
const deferred = () => { let resolve!: () => void; const promise = new Promise<void>(r => { resolve = r; }); return { promise, resolve }; };

describe("the actual source recovery continuation", () => {
  it("selects the original product only after its receipt and preserves the other product draft", async () => {
    const wait = deferred(), drafts = new Map<string, string>(); let selected = "B", input = "B 尚未保存的原文";
    const selectAndRead = vi.fn(async (id: string) => { selected = id; input = drafts.get(id) ?? "A 当前已保存资料"; });
    const task = restoreProductVisualSourceOperation({ productId: "A", current: () => true, preserveDraft: () => { drafts.set(selected, input); }, recover: () => wait.promise, selectAndRead });
    expect(selected).toBe("B"); expect(selectAndRead).not.toHaveBeenCalled(); wait.resolve(); await task;
    expect(selected).toBe("A"); expect(drafts.get("B")).toBe("B 尚未保存的原文");
  });
  it("does not select a product after leaving while the original receipt is loading", async () => {
    const wait = deferred(), select = vi.fn(async () => {}), preserve = vi.fn(); let current = true;
    const task = restoreProductVisualSourceOperation({ productId: "A", current: () => current, preserveDraft: preserve, recover: () => wait.promise, selectAndRead: select });
    current = false; wait.resolve(); await expect(task).rejects.toThrow("已离开"); expect(select).not.toHaveBeenCalled(); expect(preserve).toHaveBeenCalledOnce();
  });
  it("does not report recovered state after a project switch during the original product read", async () => {
    const wait = deferred(), success = vi.fn(); let current = true;
    const task = restoreProductVisualSourceOperation({ productId: "A", current: () => current, preserveDraft: () => {}, recover: async () => {}, selectAndRead: () => wait.promise }).then(success);
    await Promise.resolve(); current = false; wait.resolve(); await expect(task).rejects.toThrow("已离开"); expect(success).not.toHaveBeenCalled();
  });
  it("keeps the existing selection when the original receipt remains unknown", async () => {
    const select = vi.fn(async () => {});
    await expect(restoreProductVisualSourceOperation({ productId: "A", current: () => true, preserveDraft: () => {}, recover: async () => { throw Error("原ID仍待核对"); }, selectAndRead: select })).rejects.toThrow("待核对");
    expect(select).not.toHaveBeenCalled();
  });
});
