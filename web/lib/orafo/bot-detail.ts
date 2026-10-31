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
