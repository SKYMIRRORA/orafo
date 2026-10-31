import { describe, expect, it } from 'vitest';
import { OrafoApiError } from './http';
import { BOTS_UX_COPY } from './bots-api';
import {
  BOT_DETAIL_EMPTY_NAME_COPY,
  botDetailKindFromErrorKind,
  botDetailKindFromUnknownError,
  botDetailShouldSave,
  botDetailStatusNote,
  resolveBotDetailSaveState,
} from './bot-detail';

describe('bot-detail honesty', () => {
  it('maps 401≠403≠404≠load-error to distinct kinds and copy', () => {
    expect(botDetailKindFromErrorKind('unauthenticated')).toBe('unauthorized');
    expect(botDetailKindFromErrorKind('forbidden')).toBe('forbidden');
    expect(botDetailKindFromErrorKind('missing')).toBe('missing');
    expect(botDetailKindFromErrorKind('load_failed')).toBe('load-error');
    expect(botDetailKindFromErrorKind('other')).toBe('load-error');

    expect(botDetailStatusNote('unauthorized')).toBe(BOTS_UX_COPY.detailUnauthorized);
    expect(botDetailStatusNote('forbidden')).toBe(BOTS_UX_COPY.detailForbidden);
    expect(botDetailStatusNote('missing')).toBe(BOTS_UX_COPY.detailMissing);
    expect(botDetailStatusNote('load-error')).toBe(BOTS_UX_COPY.detailLoadFailed);

    expect(botDetailKindFromUnknownError(new OrafoApiError(401, { code: 'authentication_required', message: 'x' }))).toBe(
      'unauthorized',
    );
    expect(botDetailKindFromUnknownError(new OrafoApiError(403, { code: 'forbidden', message: 'x' }))).toBe('forbidden');
    expect(botDetailKindFromUnknownError(new OrafoApiError(404, { code: 'not_found', message: 'x' }))).toBe('missing');
    expect(botDetailKindFromUnknownError(new OrafoApiError(500, { code: 'unavailable', message: 'x' }))).toBe(
      'load-error',
    );
  });
});

describe('bot-detail save gate (create-pattern latch / empty name)', () => {
  it('botDetailShouldSave blocks empty/whitespace name, saving, and inFlight', () => {
    expect(botDetailShouldSave({ name: '' })).toBe(false);
    expect(botDetailShouldSave({ name: '   ' })).toBe(false);
    expect(botDetailShouldSave({ name: '助手', saving: true })).toBe(false);
    expect(botDetailShouldSave({ name: '助手', inFlight: true })).toBe(false);
    expect(botDetailShouldSave({ name: '助手', saving: true, inFlight: true })).toBe(false);
    expect(botDetailShouldSave({ name: '助手' })).toBe(true);
  });

  it('resolveBotDetailSaveState: empty name copy; saving disables; error keeps canSave', () => {
    expect(resolveBotDetailSaveState({ name: '' })).toEqual({
      canSave: false,
      emptyName: true,
      copy: BOT_DETAIL_EMPTY_NAME_COPY,
    });
    expect(BOT_DETAIL_EMPTY_NAME_COPY).toMatch(/请填写名称/);
    expect(resolveBotDetailSaveState({ name: '助手', saving: true })).toEqual({
      canSave: false,
      emptyName: false,
      copy: '',
    });
    expect(resolveBotDetailSaveState({ name: '助手', saveError: '保存失败' })).toEqual({
      canSave: true,
      emptyName: false,
      copy: '保存失败',
    });
    expect(resolveBotDetailSaveState({ name: '助手' }).canSave).toBe(true);
  });
});
