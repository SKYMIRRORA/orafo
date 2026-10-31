import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it, vi } from "vitest";
import { listModalFocusables, wrapModalTab } from "./modal-tab-trap";

function focusable(label: string) {
  const rects = [{}];
  const el = {
    label,
    getClientRects: () => rects,
    focus: vi.fn(),
  };
  return el as unknown as HTMLElement & { label: string; focus: ReturnType<typeof vi.fn> };
}

function rootWith(children: HTMLElement[]) {
  return {
    querySelectorAll: () => children,
    focus: vi.fn(),
  } as unknown as ParentNode & { focus: ReturnType<typeof vi.fn> };
}

describe("A28-N06 modal Tab wrap (bidirectional trail)", () => {
  it("Tab from last wraps to first; Shift+Tab from first wraps to last", () => {
    const first = focusable("first");
    const mid = focusable("mid");
    const last = focusable("last");
    const root = rootWith([first, mid, last]);
    expect(listModalFocusables(root).map((el) => (el as typeof first).label)).toEqual([
      "first",
      "mid",
      "last",
    ]);

    const tabForward = { key: "Tab", shiftKey: false, preventDefault: vi.fn() };
    expect(wrapModalTab(root, tabForward, last)).toBe(true);
    expect(tabForward.preventDefault).toHaveBeenCalledOnce();
    expect(first.focus).toHaveBeenCalledOnce();
    expect(mid.focus).not.toHaveBeenCalled();
    expect(last.focus).not.toHaveBeenCalled();

    const tabBack = { key: "Tab", shiftKey: true, preventDefault: vi.fn() };
    expect(wrapModalTab(root, tabBack, first)).toBe(true);
    expect(tabBack.preventDefault).toHaveBeenCalledOnce();
    expect(last.focus).toHaveBeenCalledOnce();
  });

  it("Tab in the middle does not steal focus (no leak prevention needed)", () => {
    const first = focusable("first");
    const mid = focusable("mid");
    const last = focusable("last");
    const root = rootWith([first, mid, last]);
    const event = { key: "Tab", shiftKey: false, preventDefault: vi.fn() };
    expect(wrapModalTab(root, event, mid)).toBe(false);
    expect(event.preventDefault).not.toHaveBeenCalled();
    expect(first.focus).not.toHaveBeenCalled();
    expect(last.focus).not.toHaveBeenCalled();
  });

  it("ignores non-Tab keys and empty focusable sets", () => {
    const only = focusable("only");
    const root = rootWith([only]);
    expect(wrapModalTab(root, { key: "Escape", shiftKey: false, preventDefault: vi.fn() }, only)).toBe(
      false,
    );
    const empty = rootWith([]);
    expect(wrapModalTab(empty, { key: "Tab", shiftKey: false, preventDefault: vi.fn() }, null)).toBe(
      false,
    );
  });

  it("source pin: CanvasFinder declares aria-modal and capture-wraps Tab", () => {
    const src = readFileSync(
      join(dirname(fileURLToPath(import.meta.url)), "../../components/canvas/canvas-finder.tsx"),
      "utf8",
    );
    expect(src).toContain('role="dialog"');
    expect(src).toContain('aria-modal="true"');
    expect(src).toContain('from "@/lib/orafo/modal-tab-trap"');
    expect(src).toContain("wrapModalTab");
    expect(src).toContain("onKeyDownCapture");
    // Must not rely on attribute alone — trap call required.
    expect(src).toMatch(/wrapModalTab\(\s*event\.currentTarget/);
  });
});
