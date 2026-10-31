/**
 * #bot/:id detail honesty — GET /bots/:id + thin PATCH of open fields.
 * No messaging / goals invent. 401 ≠ 403 ≠ missing ≠ load-error ≠ shell.
 */

import { botsErrorCopy, classifyBotsError, type BotsErrorKind } from './bots-api';

export type BotDetailShellKind =
  | 'loading'
  | 'shell'
  | 'missing'
  | 'unauthorized'
  | 'forbidden'
  | 'load-error';

export function botDetailKindFromErrorKind(kind: BotsErrorKind): Exclude<BotDetailShellKind, 'loading' | 'shell'> {
  if (kind === 'unauthenticated') return 'unauthorized';
  if (kind === 'forbidden') return 'forbidden';
  if (kind === 'missing') return 'missing';
  return 'load-error';
}

export function botDetailStatusNote(kind: Exclude<BotDetailShellKind, 'shell' | 'loading'>): string {
  return botsErrorCopy(
    kind === 'unauthorized'
      ? 'unauthenticated'
      : kind === 'forbidden'
        ? 'forbidden'
        : kind === 'missing'
          ? 'missing'
          : 'load_failed',
    'detail',
  );
}

export function botDetailKindFromUnknownError(error: unknown): Exclude<BotDetailShellKind, 'loading' | 'shell'> {
  return botDetailKindFromErrorKind(classifyBotsError(error));
}

/** Sync gate for detail PATCH: blocks empty name, saving, and in-flight latch (double-submit). */
export function botDetailShouldSave(input: {
  name: string;
  saving?: boolean;
  inFlight?: boolean;
}): boolean {
  if (input.saving || input.inFlight) return false;
  if (!input.name.trim()) return false;
  return true;
}

/** Client empty-name validation copy — same honesty as create; no PATCH until name filled. */
export const BOT_DETAIL_EMPTY_NAME_COPY = '请填写名称。';

/** Resolve detail-edit submit affordance. Empty name / saving disable save; no fake success. */
export function resolveBotDetailSaveState(input: {
  name: string;
  saving?: boolean;
  saveError?: string | null;
}): { canSave: boolean; emptyName: boolean; copy: string } {
  if (input.saving) {
    return { canSave: false, emptyName: false, copy: '' };
  }
  if (!input.name.trim()) {
    return { canSave: false, emptyName: true, copy: BOT_DETAIL_EMPTY_NAME_COPY };
  }
  if (input.saveError) {
    return { canSave: true, emptyName: false, copy: input.saveError };
  }
  return { canSave: true, emptyName: false, copy: '' };
}
