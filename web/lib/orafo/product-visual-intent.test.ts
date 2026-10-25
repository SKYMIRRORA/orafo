import { describe, expect, it, vi } from "vitest";
import { runProductVisualIntent } from "./product-visual-intent";

const deferred = () => { let resolve!: () => void; const promise = new Promise<void>(r => { resolve = r; }); return { promise, resolve }; };
describe("the actual product intent lifecycle", () => {
  it("does not dispatch after leaving while the original canvas is being saved", async () => {
    const save = deferred(), send = vi.fn(async () => {}); let current = true;
    const action = runProductVisualIntent({ current: () => current, before: () => save.promise, action: send });
    current = false; save.resolve(); await expect(action).rejects.toThrow("已离开"); expect(send).not.toHaveBeenCalled();
  });
  it("does not report a saved result into a different project after an accepted POST", async () => {
    const post = deferred(), show = vi.fn(); let current = true;
    const action = runProductVisualIntent({ current: () => current, action: async () => { await post.promise; } }).then(show);
    current = false; post.resolve(); await expect(action).rejects.toThrow("已离开"); expect(show).not.toHaveBeenCalled();
  });
  it("completes the still-current explicit action once", async () => {
    const send = vi.fn(async () => {}); await runProductVisualIntent({ current: () => true, action: send }); expect(send).toHaveBeenCalledTimes(1);
  });
});
