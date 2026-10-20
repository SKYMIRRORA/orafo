const focusable = 'button, a[href], input:not([type="hidden"]), select, textarea, [tabindex]:not([tabindex="-1"])';

export function captureSessionFocus(doc: Document | undefined = typeof document === "undefined" ? undefined : document): HTMLElement | null {
  const active = doc?.activeElement;
  return active && active !== doc?.body && active !== doc?.documentElement && "focus" in active ? active as HTMLElement : null;
}

function usable(element: HTMLElement): boolean {
  if (!element.isConnected || !element.getClientRects().length || element.matches(":disabled") || element.getAttribute("aria-disabled") === "true" || element.closest('[inert], [aria-hidden="true"]')) return false;
  const style = element.ownerDocument.defaultView?.getComputedStyle(element);
  return style?.visibility !== "hidden" && style?.visibility !== "collapse" && style?.display !== "none";
}

export function restoreSessionFocus(previous: HTMLElement | null, doc: Document | undefined = typeof document === "undefined" ? undefined : document): HTMLElement | null {
  if (!doc) return null;
  const focus = (element: HTMLElement, container = false) => {
    if (!usable(element)) return false;
    const temporaryTabIndex = container && !element.hasAttribute("tabindex");
    if (temporaryTabIndex) element.setAttribute("tabindex", "-1");
    try { element.focus({ preventScroll: true }); }
    finally { if (temporaryTabIndex) element.removeAttribute("tabindex"); }
    return doc.activeElement === element;
  };
  if (previous && previous !== doc.body && previous !== doc.documentElement && focus(previous)) return previous;
  // Prefer the surviving top modal. Do not move focus behind its focus trap.
  for (const dialog of [...doc.querySelectorAll<HTMLElement>('[role="dialog"][data-state="open"]')].reverse()) {
    if (!usable(dialog)) continue;
    for (const candidate of dialog.querySelectorAll<HTMLElement>(focusable)) if (focus(candidate)) return candidate;
    if (focus(dialog, true)) return dialog;
  }
  for (const main of doc.querySelectorAll<HTMLElement>('main, [role="main"]')) if (focus(main, true)) return main;
  return doc.body && focus(doc.body, true) ? doc.body : null;
}
