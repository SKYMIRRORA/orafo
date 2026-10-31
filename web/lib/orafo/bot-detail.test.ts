import { describe, expect, it } from 'vitest';
import { OrafoApiError } from './http';
import { BOTS_UX_COPY } from './bots-api';
import {
  botDetailKindFromErrorKind,
  botDetailKindFromUnknownError,
  botDetailStatusNote,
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
