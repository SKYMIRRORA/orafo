/** Accept the token itself or either invitation-link format already used by ORAFO. */
export function invitationTokenFromInput(value: string): string {
  const raw = value.trim();
  if (!raw) return "";
  try {
    const url = new URL(raw, "https://orafo.invalid");
    const hash = new URLSearchParams(url.hash.replace(/^#/, ""));
    const token = url.searchParams.get("invite") ?? url.searchParams.get("token") ?? hash.get("invite") ?? hash.get("token");
    // A nonempty but malformed link must never turn into invitation-free registration.
    return token?.trim() || raw;
  } catch {
    return raw;
  }
}

export function invitationInputProblem(token: string): string {
  if (!token) return "";
  if (token.length < 32) return "邀请码可以留空。这一串还不完整，清空后即可创建自己的账号；要加入工作室请粘贴完整邀请码。";
  if (token.length > 100 || /[\s#]/.test(token)) return "邀请码格式不完整，请清空后创建自己的账号，或粘贴完整邀请链接。";
  return "";
}
