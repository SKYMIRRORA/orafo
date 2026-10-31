/**
 * A20-N04 — 能力预检 → 现有 Production（thin honesty）。
 *
 * Before kicking existing Production:
 * - precheck required capabilities against a known snapshot
 * - any missing / unavailable item → honest block (not silent start)
 * - when allowed, RunID is associable to A20-N02 ScopeIdentity (or honest runId_pending)
 *
 * States are distinct: ready | blocked_missing | error.
 * Empty missing-list ≠ loading ≠ error (loading is the caller's concern; do not call while loading).
 * Do not invent fake runId / openInAgent / resultRef / payment / GPU / harness.
 */
import type { ScopeIdentity } from './agent-scope-first-request-honesty';
import type { Capability } from './runtime';

export const PRODUCTION_CAPABILITY_PRECHECK_ATTR = 'data-production-capability-precheck' as const;

export type ProductionCapabilityPrecheckState = 'ready' | 'blocked_missing' | 'error';

export type ProductionRunAssociation =
  | { kind: 'associated'; runId: string; scopeIdentity: ScopeIdentity }
  | { kind: 'runId_pending'; scopeIdentity: ScopeIdentity; message: string }
  | { kind: 'none' };

export type ProductionCapabilityPrecheck = {
  state: ProductionCapabilityPrecheckState;
  allowStart: boolean;
  /** Missing / unavailable required ids. Empty only when ready (or error — never pretend error is "no missing"). */
  missing: string[];
  message: string;
  dataAttr: typeof PRODUCTION_CAPABILITY_PRECHECK_ATTR;
  dataState: ProductionCapabilityPrecheckState;
  scopeIdentity: ScopeIdentity | null;
  runAssociation: ProductionRunAssociation;
};

const RUN_ID_PENDING_MESSAGE =
  '制作已通过能力预检，但 RunID 尚未返回；请等待原回执，不会 invent 假 RunID。';

function blockedMessage(missing: readonly string[]): string {
  const list = missing.join('、');
  return `制作所需能力未齐（缺：${list}）；已阻断启动，不会静默开 Production。`;
}

function errorMessage(detail?: string): string {
  return detail?.trim()
    ? detail.trim()
    : '能力快照不可用，无法预检；已阻断启动，不会静默开 Production。';
}

function result(
  state: ProductionCapabilityPrecheckState,
  missing: string[],
  scopeIdentity: ScopeIdentity | null,
  message: string,
  runAssociation: ProductionRunAssociation = { kind: 'none' },
): ProductionCapabilityPrecheck {
  return {
    state,
    allowStart: state === 'ready',
    missing,
    message,
    dataAttr: PRODUCTION_CAPABILITY_PRECHECK_ATTR,
    dataState: state,
    scopeIdentity,
    runAssociation,
  };
}

function cleanId(value: unknown): string | undefined {
  if (typeof value !== 'string') return undefined;
  const trimmed = value.trim();
  return trimmed ? trimmed : undefined;
}

/** Image Production required ids — mirrors generationBlocker surface, no silent invent. */
export function requiredImageProductionCapabilities(input: { references: number }): string[] {
  const required = ['image.generate'];
  if (Number.isFinite(input.references) && input.references > 0) {
    required.push('image.multireference');
  }
  return required;
}

/**
 * Precheck required capabilities against a known snapshot.
 * - capabilities null/undefined → error (cannot verify; not empty-missing, not loading)
 * - missing or available:false → blocked_missing with explicit list
 * - all present + available → ready (missing: [])
 */
export function precheckProductionCapabilities(input: {
  required: readonly string[];
  capabilities: readonly Capability[] | null | undefined;
  scopeIdentity?: ScopeIdentity | null;
  /** Optional error detail when capabilities snapshot failed to load. */
  snapshotError?: string | null;
}): ProductionCapabilityPrecheck {
  const scopeIdentity = input.scopeIdentity ?? null;
  const required = (input.required ?? [])
    .map((id) => cleanId(id))
    .filter((id): id is string => Boolean(id));

  if (input.snapshotError?.trim()) {
    return result('error', [], scopeIdentity, errorMessage(input.snapshotError));
  }

  if (input.capabilities === null || input.capabilities === undefined) {
    return result('error', [], scopeIdentity, errorMessage());
  }

  if (required.length === 0) {
    // No required items: ready with empty missing (explicit allow; not "loading").
    return result('ready', [], scopeIdentity, '');
  }

  const available = new Set(
    input.capabilities
      .filter((cap) => cap && typeof cap.id === 'string' && cap.available === true && cleanId(cap.id))
      .map((cap) => cleanId(cap.id)!),
  );

  const missing: string[] = [];
  for (const id of required) {
    if (!available.has(id) && !missing.includes(id)) missing.push(id);
  }

  if (missing.length > 0) {
    return result('blocked_missing', missing, scopeIdentity, blockedMessage(missing));
  }

  return result('ready', [], scopeIdentity, '');
}

/**
 * On the success (ready) path, associate a real RunID to the N02 scope identity.
 * - blank / whitespace runId → error (do not invent)
 * - null / undefined runId → honest runId_pending (async API)
 * - non-ready precheck → unchanged block/error (never associate)
 */
export function associateProductionRunId(
  precheck: ProductionCapabilityPrecheck,
  runId: string | null | undefined,
): ProductionCapabilityPrecheck {
  if (precheck.state !== 'ready' || !precheck.allowStart) {
    return {
      ...precheck,
      runAssociation: { kind: 'none' },
    };
  }

  const scopeIdentity = precheck.scopeIdentity;
  if (!scopeIdentity) {
    // Ready without N02 identity: start allowed; association not applicable → none.
    return { ...precheck, runAssociation: { kind: 'none' } };
  }

  if (runId === null || runId === undefined) {
    return {
      ...precheck,
      runAssociation: {
        kind: 'runId_pending',
        scopeIdentity,
        message: RUN_ID_PENDING_MESSAGE,
      },
    };
  }

  const id = cleanId(runId);
  if (!id) {
    return result('error', [], scopeIdentity, 'RunID 为空，无法关联；不会 invent 假 RunID。');
  }

  return {
    ...precheck,
    runAssociation: { kind: 'associated', runId: id, scopeIdentity },
  };
}

/** UI data-attr helper — empty missing ≠ loading ≠ error. */
export function productionCapabilityPrecheckDataProps(
  state: ProductionCapabilityPrecheckState,
): { [PRODUCTION_CAPABILITY_PRECHECK_ATTR]: ProductionCapabilityPrecheckState } {
  return { [PRODUCTION_CAPABILITY_PRECHECK_ATTR]: state };
}
