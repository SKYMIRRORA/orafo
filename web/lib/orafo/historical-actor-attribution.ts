/** A22-N04: historical activity attribution must not borrow the current viewer.
 * Proven actor comes only from the original receipt/contract field.
 * Missing actor => explicit unknown — never silent fallback to viewer identity.
 * Switching viewers must not change the resolved attribution.
 * Thin honesty knife only — not an identity/ACL/audit product; no Decision/G-04.
 */

export type HistoricalActorProven = {
  kind: "proven";
  /** Original-contract actor id — never invented from the viewer. */
  actorId: string;
  label: string;
};

export type HistoricalActorUnknown = {
  kind: "unknown";
  actorId: null;
  label: string;
  /** Honesty: missing history actor is not the current viewer. */
  borrowedViewer: false;
};

export type HistoricalActorAttribution = HistoricalActorProven | HistoricalActorUnknown;

export type HistoricalActorInput = {
  /** Actor id recorded on the original receipt when present. */
  provenActorId?: string | null;
  /**
   * Current session viewer — accepted only to prove it is NOT used as fallback.
   * Resolve output must be identical for any viewer when the proven field is fixed.
   */
  currentViewerId?: string | null;
};

const UNKNOWN_LABEL = "行为主体未知（不借用当前查看者）";

function trimId(value: unknown): string {
  return typeof value === "string" ? value.trim() : "";
}

/** Contract marker: A22-N04 never substitutes the viewer for a missing actor. */
export function historicalActorNeverBorrowsViewer(): true {
  return true;
}

/**
 * Resolve historical attribution from the original receipt field only.
 * Viewer id is ignored for the subject — presence of a viewer must not mint a proven actor.
 */
export function resolveHistoricalActorAttribution(input: HistoricalActorInput = {}): HistoricalActorAttribution {
  const proven = trimId(input.provenActorId);
  if (proven) {
    return {
      kind: "proven",
      actorId: proven,
      label: `行为主体 ${proven}`,
    };
  }
  // Explicit unknown — currentViewerId is intentionally unused.
  void input.currentViewerId;
  return {
    kind: "unknown",
    actorId: null,
    label: UNKNOWN_LABEL,
    borrowedViewer: false,
  };
}

/** Display label for a resolved attribution (UI / share preview). */
export function historicalActorLabel(attribution: HistoricalActorAttribution): string {
  return attribution.label;
}

/**
 * Same original receipt + different viewers => identical attribution identity.
 * Used by tests and UI to lock "切换查看者不改变原署名".
 */
export function historicalAttributionStableAcrossViewers(
  provenActorId: string | null | undefined,
  viewerA: string | null | undefined,
  viewerB: string | null | undefined,
): boolean {
  const left = resolveHistoricalActorAttribution({ provenActorId, currentViewerId: viewerA });
  const right = resolveHistoricalActorAttribution({ provenActorId, currentViewerId: viewerB });
  return left.kind === right.kind && left.actorId === right.actorId && left.label === right.label;
}

/** Convenience for ProcessStep / HistoryRow shaped records. */
export function attributionForHistoricalActivity(
  record: { actorId?: string | null } | null | undefined,
  currentViewerId?: string | null,
): HistoricalActorAttribution {
  return resolveHistoricalActorAttribution({
    provenActorId: record?.actorId,
    currentViewerId,
  });
}
