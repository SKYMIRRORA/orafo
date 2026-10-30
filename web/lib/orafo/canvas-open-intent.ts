/** Pending locate/open intent when leaving the project asset library for the canvas. */
export type CanvasOpenIntent =
  | { kind: "focus"; projectId: string; cardId: string }
  | { kind: "script"; projectId: string }
  | { kind: "poster"; projectId: string; cardId: string };

let pending: CanvasOpenIntent | null = null;

export function setCanvasOpenIntent(next: CanvasOpenIntent): void {
  pending = next;
}

/** Returns and clears a pending intent only when it matches the opened project. */
export function takeCanvasOpenIntent(projectId: string): CanvasOpenIntent | null {
  if (!pending || pending.projectId !== projectId) return null;
  const out = pending;
  pending = null;
  return out;
}

/** Test helper: clear any leftover intent between cases. */
export function clearCanvasOpenIntent(): void {
  pending = null;
}

export function peekCanvasOpenIntent(): CanvasOpenIntent | null {
  return pending;
}
