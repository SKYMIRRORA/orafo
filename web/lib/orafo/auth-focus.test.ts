import { describe, expect, it, vi } from "vitest";
import { captureSessionFocus, restoreSessionFocus } from "./auth-focus";

function fixture() {
  const dialogs: HTMLElement[] = [], mains: HTMLElement[] = [];
  const doc = { activeElement: null as HTMLElement | null, defaultView: { getComputedStyle: () => ({ visibility: "visible", display: "block" }) }, body: null as HTMLElement | null,
    querySelectorAll: (selector: string) => selector.startsWith('[role="dialog"]') ? dialogs : mains };
  function element(options: { disabled?: boolean; ariaDisabled?: boolean; visible?: boolean; connected?: boolean; hiddenAncestor?: boolean; children?: HTMLElement[] } = {}): HTMLElement {
    const attributes = new Map<string, string>();
    const result = { isConnected: options.connected ?? true, ownerDocument: doc,
      getClientRects: () => options.visible === false ? [] : [{}], matches: () => options.disabled ?? false,
      closest: () => options.hiddenAncestor ? {} : null, querySelectorAll: () => options.children ?? [],
      hasAttribute: (key: string) => attributes.has(key), getAttribute: (key: string) => key === "aria-disabled" && options.ariaDisabled ? "true" : attributes.get(key) ?? null, setAttribute: (key: string, value: string) => attributes.set(key, value), removeAttribute: (key: string) => attributes.delete(key),
      focus: vi.fn(() => { doc.activeElement = result as unknown as HTMLElement; }) };
    return result as unknown as HTMLElement;
  }
  return { doc: doc as unknown as Document, dialogs, mains, element, setActive: (element: HTMLElement) => { doc.activeElement = element; } };
}

describe("reauthentication focus restoration (DOM policy, not browser geometry)", () => {
  it("captures the previous control and restores it without scrolling", () => {
    const f = fixture(), button = f.element(); f.setActive(button);
    expect(captureSessionFocus(f.doc)).toBe(button);
    expect(restoreSessionFocus(button, f.doc)).toBe(button);
    expect(button.focus).toHaveBeenCalledWith({ preventScroll: true });
  });
  it.each([{ disabled: true }, { ariaDisabled: true }, { visible: false }, { connected: false }, { hiddenAncestor: true }])("skips an unusable original control: %j", options => {
    const f = fixture(), previous = f.element(options), firstDialogButton = f.element(), topDialogButton = f.element();
    f.dialogs.push(f.element({ children: [firstDialogButton] }), f.element({ children: [f.element({ disabled: true }), topDialogButton] }));
    expect(restoreSessionFocus(previous, f.doc)).toBe(topDialogButton);
    expect(previous.focus).not.toHaveBeenCalled();
    expect(firstDialogButton.focus).not.toHaveBeenCalled();
  });
  it("can focus the surviving modal itself when its controls are all disabled", () => {
    const f = fixture(), dialog = f.element({ children: [f.element({ disabled: true })] }); f.dialogs.push(dialog);
    expect(restoreSessionFocus(null, f.doc)).toBe(dialog);
    expect(dialog.hasAttribute("tabindex")).toBe(false);
  });
  it("falls back to the main workspace when the original modal has gone", () => {
    const f = fixture(), main = f.element(); f.mains.push(main);
    expect(restoreSessionFocus(f.element({ connected: false }), f.doc)).toBe(main);
    expect(main.hasAttribute("tabindex")).toBe(false);
  });
  it("does not treat a previously unfocused body as a return target ahead of a surviving modal", () => {
    const f = fixture(), body = f.element(), button = f.element();
    Object.assign(f.doc, { body }); f.setActive(body); f.dialogs.push(f.element({ children: [button] }));
    expect(captureSessionFocus(f.doc)).toBeNull();
    expect(restoreSessionFocus(body, f.doc)).toBe(button);
    expect(body.focus).not.toHaveBeenCalled();
  });
  it("does nothing without a browser document", () => {
    expect(captureSessionFocus()).toBeNull();
    expect(restoreSessionFocus(null)).toBeNull();
  });
});
