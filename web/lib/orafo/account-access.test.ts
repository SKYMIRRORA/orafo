import { afterEach, describe, expect, it, vi } from "vitest";
import { api } from './http';
import { acceptInvitation, accessKeyNameError, accountFormError, createInvitation, invitationAccountFormError, issueAccessKey, readAccessKeyCreation, readAccessKeys, readCreatedInvitation, readInvitationPreview, readInviteToken, readIssuedAccessKey, readMembers, readOriginalAccessKey, readOriginalInvitation, readOriginalMember } from "./account-access";

const secret = "plain-token-value";
afterEach(() => vi.restoreAllMocks());

describe("account access readers", () => {
  it("lists keys without keeping a secret that should not be in the list", () => {
    const keys = readAccessKeys({ items: [{ id: "key", name: "画布", scope: "read", expiresAt: "2026-11-17T00:00:00Z", revokedAt: null, token: secret }] });
    expect(keys).toEqual([{ id: "key", name: "画布", scope: "read", expiresAt: "2026-11-17T00:00:00Z", revokedAt: null }]);
    expect(JSON.stringify(keys)).not.toContain(secret);
    expect(readAccessKeys({})).toBeNull();
  });

  it("keeps a newly issued secret only on the issue result", () => {
    expect(readIssuedAccessKey({ id: "key", name: "脚本", scope: "write", expiresAt: "2026-11-17T00:00:00Z", token: secret })?.token).toBe(secret);
    expect(readIssuedAccessKey({ id: "key", name: "脚本", scope: "write", expiresAt: "2026-11-17T00:00:00Z" })).toBeNull();
  });
  it('accepts metadata-only replay responses without resurrecting one-time secrets', () => {
    const key = { id: 'key', name: '脚本', scope: 'read', expiresAt: '2026-11-17T00:00:00Z', revokedAt: null };
    expect(readAccessKeyCreation({ ...key, replayed: true, token: secret })).toEqual({ ...key, replayed: true, token: null });
    expect(readAccessKeyCreation(key)).toBeNull();
    const invitation = { id: 'invite', role: 'viewer', status: 'active', expiresAt: '2026-11-17T00:00:00Z' };
    expect(readCreatedInvitation({ invitation, replayed: true, token: secret, acceptUrl: '/invite#token=secret' })).toEqual({ invitation, replayed: true, acceptPath: null });
  });
  it('does not silently hide invalid member rows or accept an unusable CAS version', () => {
    expect(readMembers({ items: [{ id: 'member', name: '可见', role: 'viewer', revision: 1 }, { id: 'broken', role: 'unknown', revision: 1 }] })).toBeNull();
    expect(readMembers({ items: [{ id: 'member', role: 'viewer', revision: 0 }] })).toBeNull();
    expect(readMembers({ items: [{ id: 'member', userId: 'user', name: '本人', role: 'owner', revision: 7, createdAt: '2026-10-26T00:00:00Z' }] })?.[0]).toMatchObject({ userId: 'user', revision: 7 });
  });

  it("reads members and drops an invitation token from the saved link", () => {
    expect(readMembers({ items: [{ id: "member", name: "工作室所有者", role: "owner", revision: 1, disabledAt: null }] })).toEqual([
      { id: "member", name: "工作室所有者", role: "owner", revision: 1, disabled: false },
    ]);
    const created = readCreatedInvitation({
      invitation: { id: "invite", role: "editor", status: "active", expiresAt: "2026-10-21T00:00:00Z", token: secret },
      token: secret,
      acceptUrl: `/invite#token=${secret}`,
    });
    expect(created?.acceptPath).toBe(`/invite#token=${secret}`);
    expect(created?.invitation).not.toHaveProperty("token");
    expect(readCreatedInvitation({ invitation: { id: "invite", role: "editor", status: "active", expiresAt: "2026-10-21T00:00:00Z" }, token: secret, acceptUrl: "https://example.com/invite" })).toBeNull();
  });

  it("reads a public invite and the local account form", () => {
    expect(readInvitationPreview({ workspaceName: "本机工作室", role: "viewer", status: "active", expiresAt: "2026-10-21T00:00:00Z", token: secret })).toEqual({
      workspaceName: "本机工作室", role: "viewer", status: "active", expiresAt: "2026-10-21T00:00:00Z",
    });
    const token = "a".repeat(43);
    expect(readInviteToken(`#token=${token}`)).toBe(token);
    expect(readInviteToken("#token=short")).toBe("");
    expect(accountFormError(" 创作者 ", "1234567890", "1234567890")).toBe("");
    expect(accountFormError("创作者", "short", "short")).toBe("密码需要 10 到 72 字节");
    expect(accessKeyNameError("  ")).toBe("先给密钥起个名字");
  });
});

describe('invitation account form password policy', () => {
  it('validates existing credentials by UTF8 bytes without confirming or normalizing the password', () => {
    for (const password of ['q', 'abcdefghi', '密'.repeat(3), '密'.repeat(24), ' ']) {
      expect(invitationAccountFormError(' 原登录名 ', password, 'unused-confirmation', 'existing') === '').toBe(true);
    }
    for (const password of ['', 'a'.repeat(73), '密'.repeat(25)]) {
      expect(invitationAccountFormError('原登录名', password, password, 'existing')).toBe('密码需要 1 到 72 字节');
    }
  });
  it('keeps new, omitted and general account forms on the original creation and confirmation policy', () => {
    for (const mode of ['new', undefined] as const) {
      expect(invitationAccountFormError('新账号', '密'.repeat(3), '密'.repeat(3), mode)).toBe('密码需要 10 到 72 字节');
      expect(invitationAccountFormError('新账号', '密密密a', 'different-confirmation', mode)).toBe('两次密码不一致');
      expect(invitationAccountFormError('新账号', '密密密a', '密密密a', mode)).toBe('');
    }
    expect(accountFormError('原登录名', 'q', 'q')).toBe('密码需要 10 到 72 字节');
  });
  it('keeps the original trimmed-name byte limit in every invitation mode', () => {
    for (const mode of ['existing', 'new', undefined] as const) {
      expect(invitationAccountFormError(' ', 'synthetic-password', 'synthetic-password', mode)).toBe('先写下名称');
      expect(invitationAccountFormError('名'.repeat(34), 'synthetic-password', 'synthetic-password', mode)).toBe('名称太长了');
      expect(invitationAccountFormError(` ${'名'.repeat(33)}a `, 'synthetic-password', 'synthetic-password', mode)).toBe('');
    }
  });
});

describe('account access original request wire', () => {
  for (const fixture of [
    { name: 'one ASCII byte', password: 'q' },
    { name: 'nine ASCII bytes', password: 'abcdefghi' },
    { name: 'nine UTF8 bytes', password: '密'.repeat(3) },
    { name: 'seventy-two UTF8 bytes', password: '密'.repeat(24) },
    { name: 'one whitespace byte without normalization', password: ' ' },
  ]) {
    it(`passes an existing account's original ${fixture.name} password to invitation acceptance once`, async () => {
      const request = vi.spyOn(api, 'request').mockResolvedValue({ csrfToken: 'synthetic-csrf', user: { id: 'original-user' } });
      const setCsrf = vi.spyOn(api, 'setCsrf');
      const session = await acceptInvitation({ token: 'synthetic-invitation', name: ' 原登录名 ', password: fixture.password, accountMode: 'existing' });
      expect(request.mock.calls.length).toBe(1);
      const [method, path, body] = request.mock.calls[0];
      const submitted = body as Record<string, unknown>;
      expect(method === 'POST' && path === '/invitations/accept' && submitted.name === '原登录名' && submitted.password === fixture.password && submitted.accountMode === 'existing').toBe(true);
      expect(session.user.id === 'original-user' && setCsrf.mock.calls.length === 1).toBe(true);
    });
  }
  it('keeps the ten-byte minimum for new and omitted invitation modes before any request', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue({ csrfToken: 'synthetic-csrf', user: { id: 'synthetic-user' } });
    for (const accountMode of ['new', undefined] as const) {
      for (const password of [...Array.from({ length: 9 }, (_, index) => 'a'.repeat(index + 1)), '密'.repeat(3)]) {
        let rejected = false;
        try { await acceptInvitation({ token: 'synthetic-invitation', name: '新账号', password, accountMode }); }
        catch (error) { rejected = error instanceof Error && error.message === '密码需要 10 到 72 字节'; }
        expect(rejected).toBe(true);
      }
    }
    expect(request.mock.calls.length).toBe(0);
  });
  it('rejects empty and over-seventy-two-byte passwords in every invitation mode without a request', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue({ csrfToken: 'synthetic-csrf', user: { id: 'synthetic-user' } });
    for (const accountMode of ['existing', 'new', undefined] as const) {
      for (const password of ['', 'a'.repeat(73), '密'.repeat(25)]) {
        let rejected = false;
        try { await acceptInvitation({ token: 'synthetic-invitation', name: '账号', password, accountMode }); }
        catch (error) { rejected = error instanceof Error && error.message.includes('密码需要'); }
        expect(rejected).toBe(true);
      }
    }
    expect(request.mock.calls.length).toBe(0);
  });
  it('keeps new and omitted mode creation valid at ten and seventy-two UTF8 bytes', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue({ csrfToken: 'synthetic-csrf', user: { id: 'synthetic-user' } });
    for (const accountMode of ['new', undefined] as const) {
      for (const password of ['密密密a', '密'.repeat(24)]) {
        await acceptInvitation({ token: 'synthetic-invitation', name: '新账号', password, accountMode });
        const body = request.mock.calls.at(-1)?.[2] as Record<string, unknown>;
        expect(body.password === password && body.accountMode === accountMode).toBe(true);
      }
    }
    expect(request.mock.calls.length).toBe(4);
  });
  it('explicitly binds existing or new account mode at acceptance rather than relying on autocomplete', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue({ csrfToken: 'test-csrf', user: { id: 'test-user' } });
    for (const accountMode of ['existing', 'new'] as const) await acceptInvitation({ token: 'original-invite', name: ' 原登录名 ', password: 'test-password-only', accountMode });
    expect(request.mock.calls).toEqual(['existing', 'new'].map(accountMode => ['POST', '/invitations/accept', { token: 'original-invite', name: '原登录名', password: 'test-password-only', accountMode }]));
  });
  it('leaves a lost acceptance response unknown without automatically registering or joining again', async () => {
    const request = vi.spyOn(api, 'request').mockRejectedValue(new Error('lost acceptance'));
    await expect(acceptInvitation({ token: 'original-invite', name: '原登录名', password: 'test-password-only', accountMode: 'existing' })).rejects.toThrow('lost acceptance');
    expect(request).toHaveBeenCalledOnce();
  });
  it('does not publish the CSRF token from a late acceptance for a superseded invitation', async () => {
    let finish!: (value: unknown) => void;
    vi.spyOn(api, 'request').mockImplementation(() => new Promise(resolve => { finish = resolve; }) as never);
    const setCsrf = vi.spyOn(api, 'setCsrf'); let current = true;
    const accepting = acceptInvitation({ token: 'original-invite', name: '原登录名', password: 'test-password-only', accountMode: 'existing' }, () => current);
    current = false; finish({ csrfToken: 'old-target-csrf', user: { id: 'old-user' } });
    expect(await accepting).toMatchObject({ user: { id: 'old-user' } });
    expect(setCsrf).not.toHaveBeenCalled();
  });
  it('posts the caller frozen request identity once and accepts metadata replay', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValue({ id: 'original', name: '脚本', scope: 'read', expiresAt: '2026-11-17T00:00:00Z', replayed: true });
    expect(await issueAccessKey(' 脚本 ', 'read', 'original')).toMatchObject({ id: 'original', token: null, replayed: true });
    expect(request).toHaveBeenCalledExactlyOnceWith('POST', '/auth/tokens', { name: '脚本', scope: 'read', clientRequestId: 'original' });
  });
  it('sends invitation identity and fixed expiry but never retries a lost response', async () => {
    const request = vi.spyOn(api, 'request').mockRejectedValue(new Error('response lost'));
    await expect(createInvitation('viewer', 'original')).rejects.toThrow('response lost');
    expect(request).toHaveBeenCalledExactlyOnceWith('POST', '/invitations', { role: 'viewer', expiresInHours: 72, clientRequestId: 'original' });
  });
  it('recovers only the requested metadata identity through exact GETs and drops a returned secret', async () => {
    const request = vi.spyOn(api, 'request').mockResolvedValueOnce({ id: 'original', name: '脚本', scope: 'read', expiresAt: '2026-11-17T00:00:00Z', token: secret }).mockResolvedValueOnce({ id: 'invite', role: 'viewer', status: 'active', expiresAt: '2026-11-17T00:00:00Z' }).mockResolvedValueOnce({ id: 'member', name: '本人', role: 'viewer', revision: 9 });
    expect(await readOriginalAccessKey('original')).not.toHaveProperty('token');
    expect((await readOriginalInvitation('invite')).id).toBe('invite');
    expect((await readOriginalMember('member')).revision).toBe(9);
    expect(request.mock.calls.map(call => call.slice(0, 2))).toEqual([['GET', '/auth/tokens/original'], ['GET', '/invitations/invite'], ['GET', '/members/member']]);
    request.mockResolvedValue({ id: 'other', name: '其他', scope: 'read', expiresAt: '2026-11-17T00:00:00Z' });
    await expect(readOriginalAccessKey('original')).rejects.toThrow('原密钥身份');
  });
});
