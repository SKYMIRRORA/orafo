/** A26-N05: preview fullscreen marker must follow the browser's actual fullscreen target.
 * Marker is true only when document.fullscreenElement (or webkit equivalent) === the designated target.
 * Does not invent Fullscreen API capability, CSS fill, or expand/collapse.
 * Request intent / pending / denial alone must not drive the marker; a still-true actual
 * fullscreen of the target stays true even if a later request was denied.
 */

export type FullscreenDocumentLike = {
  fullscreenElement?: Element | null;
  webkitFullscreenElement?: Element | null;
};

/** Resolve the browser's actual fullscreen element, preferring the standard property. */
export function actualFullscreenElement(doc: FullscreenDocumentLike): Element | null {
  if (doc.fullscreenElement != null) return doc.fullscreenElement;
  if (doc.webkitFullscreenElement != null) return doc.webkitFullscreenElement;
  return null;
}

/**
 * Honest "already fullscreen" marker for a designated preview target.
 * Equality is referential (same Element instance the UI controls).
 */
export function isDesignatedTargetFullscreen(
  doc: FullscreenDocumentLike,
  target: Element | null | undefined,
): boolean {
  if (target == null) return false;
  return actualFullscreenElement(doc) === target;
}