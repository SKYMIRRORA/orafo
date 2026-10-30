import { describe, expect, it } from 'vitest';
import { parseAccountSecurityReceipt, parsePendingAccountSecurity } from './account-security';

const original = { requestId: '8dcbec6c-85f7-4217-8221-ab0ea3a561e9', kind: 'password' as const };
describe('private security recovery identities', () => {
  it('accepts only original metadata and refuses passwords or executable recovery data', () => {
    expect(parsePendingAccountSecurity(original)).toEqual(original);
    for (const extra of [{ currentPassword: 'never-retain' }, { newPassword: 'never-retain' }, { token: 'secret' }, { script: 'run' }]) {
      expect(parsePendingAccountSecurity({ ...original, ...extra })).toBeNull();
    }
    expect(parsePendingAccountSecurity({ ...original, requestId: 'new-id' })).toBeNull();
  });
  it('requires the original command kind and ID before accepting an acknowledgement', () => {
    expect(parseAccountSecurityReceipt({ ...original, revokedSessions: 2 }, original).revokedSessions).toBe(2);
    expect(() => parseAccountSecurityReceipt({ ...original, kind: 'revoke_sessions', revokedSessions: 2 }, original)).toThrow();
    expect(() => parseAccountSecurityReceipt({ ...original, requestId: 'dce9fcf7-c11e-49b9-8916-fd52b5dbe182', revokedSessions: 2 }, original)).toThrow();
    expect(() => parseAccountSecurityReceipt({ ...original, revokedSessions: -1 }, original)).toThrow();
    expect(() => parseAccountSecurityReceipt({ ...original, revokedSessions: 1, password: 'leaked' }, original)).toThrow();
  });
});
