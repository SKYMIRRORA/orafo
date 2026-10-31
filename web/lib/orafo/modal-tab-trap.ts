const MODAL_FOCUSABLE_SELECTOR =
  'button:not(:disabled),input:not([type="hidden"]):not(:disabled),textarea:not(:disabled),select:not(:disabled),a[href],[tabindex]:not([tabindex="-1"])';

/** Visible, tabbable controls inside a declared modal root. */
export function listModalFocusables(root: ParentNode): HTMLElement[] {
  return [...root.querySelectorAll<HTMLElement>(MODAL_FOCUSABLE_SELECTOR)].filter(
    (el) => el.getClientRects().length > 0,
  );
}

type TabEvent = Pick<KeyboardEvent, "key" | "shiftKey"> & { preventDefault(): void };

/**
 * When Tab / Shift+Tab would leave the modal's first/last focusable, wrap inside.
 * Returns true when the event was handled (caller should stop further leak).
 * Does not open/close, Escape, or restore focus — tab wrap only.
 */
export function wrapModalTab(
  root: ParentNode & { focus?: () => void },
  event: TabEvent,
  active: Element | null,
): boolean {
  if (event.key !== "Tab") return false;
  const focusable = listModalFocusables(root);
  const first = focusable[0];
  const last = focusable[focusable.length - 1];
  if (!first || !last) return false;
  if (event.shiftKey && (active === first || active === root)) {
    event.preventDefault();
    last.focus();
    return true;
  }
  if (!event.shiftKey && (active === last || active === root)) {
    event.preventDefault();
    first.focus();
    return true;
  }
  return false;
}

export { MODAL_FOCUSABLE_SELECTOR };
