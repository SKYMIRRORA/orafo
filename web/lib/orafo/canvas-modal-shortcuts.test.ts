import { describe, expect, it } from "vitest";
import { createCanvasShortcutGuard } from "./canvas-shortcuts";

function environment() {
  let modal = false;
  const guard = createCanvasShortcutGuard({ querySelector: () => modal ? {} as Element : null });
  return { guard, open: () => { modal = true; }, close: () => { modal = false; } };
}

describe("modal ownership of global canvas shortcuts", () => {
  it("allows native Escape dismissal but preserves the timeline for that same event after unmount", () => {
    const { guard, open, close } = environment();
    let dialogClosed = 0, timelineClosed = 0;
    const escape = new Event("keydown", { cancelable: true });
    open();
    // Window capture precedes the modal's document Escape handler.
    guard.capture(escape);
    expect(escape.defaultPrevented).toBe(false);
    dialogClosed++; close();
    // Radix may already have unmounted the entire portal before window bubble.
    if (!guard.blocked(escape)) timelineClosed++;
    expect([dialogClosed, timelineClosed]).toEqual([1, 0]);
    expect(escape.defaultPrevented).toBe(false);
    const nextEscape = new Event("keydown");
    guard.capture(nextEscape);
    if (!guard.blocked(nextEscape)) timelineClosed++;
    expect(timelineClosed).toBe(1);
  });

  it.each(["G", "N", "ArrowRight", "Delete", "Space", "Ctrl+Enter", "Ctrl+Z"])("does not dispatch the underlying %s action while a modal owns the key", () => {
    const { guard, open } = environment();
    const event = new Event("keydown", { cancelable: true });
    open(); guard.capture(event);
    expect(guard.blocked(event)).toBe(true);
    expect(event.defaultPrevented).toBe(false);
  });

  it("respects an already handled event and a detached dialog target without requiring an open overlay", () => {
    const { guard } = environment();
    const handled = new Event("keydown", { cancelable: true });
    handled.preventDefault();
    expect(guard.blocked(handled)).toBe(true);
    const detached = new Event("keydown");
    Object.defineProperty(detached, "target", { value: { closest: (selector: string) => selector.includes('[role="dialog"]') ? {} : null } });
    expect(guard.blocked(detached)).toBe(true);
  });

  it("also blocks image paste into the background and leaves normal workspace events available", () => {
    const { guard, open, close } = environment();
    open();
    expect(guard.blocked(new Event("paste"))).toBe(true);
    close();
    const event = new Event("keydown");
    guard.capture(event);
    expect(guard.blocked(event)).toBe(false);
  });
});
