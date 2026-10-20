import { describe, expect, it } from "vitest";
import { accessKeyNameError, accountFormError, readAccessKeys, readCreatedInvitation, readInvitationPreview, readInviteToken, readIssuedAccessKey, readMembers } from "./account-access";

const secret = "plain-token-value";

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
