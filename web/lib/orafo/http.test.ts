import { describe, expect, it, vi } from "vitest";
import { createHttp, OrafoApiError } from "./http";

type Call = { url: string; init: RequestInit };

function fakeFetch(status: number, body: string, contentType = "application/json") {
  const calls: Call[] = [];
  const impl = vi.fn(async (url: string, init: RequestInit) => {
    calls.push({ url, init });
    return new Response(body, { status, headers: { "content-type": contentType } });
  });
  return { calls, impl: impl as unknown as typeof fetch };
}

describe("createHttp", () => {
  it('recovers one authentication refusal and resends the same write with fresh CSRF', async () => {
    const calls: RequestInit[] = [];
    const fetchImpl = vi.fn(async (_url, init) => { calls.push({ ...init, headers: { ...(init?.headers as Record<string, string>) } }); return new Response(JSON.stringify(calls.length === 1 ? { code: 'unauthenticated', message: 'login' } : { saved: true }), { status: calls.length === 1 ? 401 : 200, headers: { 'Content-Type': 'application/json' } }); });
    const onUnauthorized = vi.fn();
    const recoverUnauthorized = vi.fn(async () => { http.setCsrf('new'); return true; });
    const http = createHttp({ fetchImpl, onUnauthorized, recoverUnauthorized });
    http.setCsrf('old');
    await expect(http.request('POST', '/projects/p/commands', { id: 'same-command' }, { 'Idempotency-Key': 'same-key' })).resolves.toEqual({ saved: true });
    expect(calls).toHaveLength(2);
    expect(calls[0].body).toBe(calls[1].body);
    expect(new Headers(calls[1].headers).get('X-CSRF-Token')).toBe('new');
    expect(new Headers(calls[1].headers).get('Idempotency-Key')).toBe('same-key');
    expect(recoverUnauthorized).toHaveBeenCalledTimes(1);
    expect(onUnauthorized).not.toHaveBeenCalled();
  });
  it('does not loop after a second401 or recover authentication endpoints', async () => {
    const { impl } = fakeFetch(401, JSON.stringify({ code: 'unauthenticated', message: 'login' }));
    const recoverUnauthorized = vi.fn(async () => true);
    const onUnauthorized = vi.fn();
    const http = createHttp({ fetchImpl: impl, recoverUnauthorized, onUnauthorized });
    await expect(http.request('POST', '/projects/p/commands', {})).rejects.toMatchObject({ status: 401 });
    expect(impl).toHaveBeenCalledTimes(2);
    expect(recoverUnauthorized).toHaveBeenCalledTimes(1);
    expect(onUnauthorized).toHaveBeenCalledTimes(1);
    await expect(http.request('POST', '/auth/login', {})).rejects.toMatchObject({ status: 401 });
    expect(recoverUnauthorized).toHaveBeenCalledTimes(1);
  });
  it('recovers blob downloads using the same bounded authentication path', async () => {
    const fetchImpl = vi.fn().mockResolvedValueOnce(new Response('{}', { status: 401 })).mockResolvedValueOnce(new Response('png'));
    const http = createHttp({ fetchImpl, recoverUnauthorized: async () => true });
    expect(await (await http.requestBlob('GET', '/projects/p/export')).text()).toBe('png');
    expect(fetchImpl).toHaveBeenCalledTimes(2);
  });
  it('recovers only a confirmed pre-action csrf_failed refusal, never other403 failures', async () => {
    const fetchImpl = vi.fn().mockResolvedValueOnce(new Response(JSON.stringify({ code: 'csrf_failed', message: 'csrf' }), { status: 403, headers: { 'Content-Type': 'application/json' } })).mockResolvedValueOnce(new Response('{"ok":true}', { headers: { 'Content-Type': 'application/json' } }));
    const recoverUnauthorized = vi.fn(async () => true);
    await expect(createHttp({ fetchImpl, recoverUnauthorized }).request('POST', '/projects/p/commands', {})).resolves.toEqual({ ok: true });
    expect(recoverUnauthorized).toHaveBeenCalledTimes(1);
    const forbidden = fakeFetch(403, JSON.stringify({ code: 'forbidden', message: 'denied' }));
    await expect(createHttp({ fetchImpl: forbidden.impl, recoverUnauthorized }).request('POST', '/projects/p/commands', {})).rejects.toMatchObject({ status: 403, code: 'forbidden' });
    expect(recoverUnauthorized).toHaveBeenCalledTimes(1);
  });
  it("sends the CSRF token and JSON content type on writes only", async () => {
    const { calls, impl } = fakeFetch(200, "{}");
    const http = createHttp({ fetchImpl: impl });
    http.setCsrf("tok");
    await http.request("POST", "/projects", { name: "a" });
    await http.request("GET", "/projects");
    const post = new Headers(calls[0].init.headers);
    const get = new Headers(calls[1].init.headers);
    expect(calls[0].url).toBe("/api/v1/projects");
    expect(post.get("X-CSRF-Token")).toBe("tok");
    expect(post.get("Content-Type")).toBe("application/json");
    expect(calls[0].init.body).toBe(JSON.stringify({ name: "a" }));
    expect(get.get("X-CSRF-Token")).toBeNull();
  });

  it("turns error bodies into OrafoApiError", async () => {
    const { impl } = fakeFetch(409, JSON.stringify({ code: "revision_conflict", message: "x", requestId: "r1", retryable: false }));
    const http = createHttp({ fetchImpl: impl });
    const error = await http.request("POST", "/projects/p/commands", {}).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(OrafoApiError);
    expect(error).toMatchObject({ status: 409, code: "revision_conflict", message: "x", requestId: "r1", retryable: false });
  });

  it("uses the inner command admission code when a command is rejected", async () => {
    const details = { commandAdmission: { code: "revision_conflict" } };
    const { impl } = fakeFetch(409, JSON.stringify({ code: "command_rejected", message: "rejected", requestId: "r2", details }));
    const error = await createHttp({ fetchImpl: impl }).request("POST", "/projects/p/commands", {}).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(OrafoApiError);
    expect(error).toMatchObject({ status: 409, code: "revision_conflict", message: "rejected", requestId: "r2", details });
    for (const code of ["undo_conflict", "invalid_argument", "scope_mismatch"]) {
      const body = { code: "command_rejected", message: "rejected", details: { commandAdmission: { code } } };
      const inner = fakeFetch(409, JSON.stringify(body));
      await expect(createHttp({ fetchImpl: inner.impl }).request("POST", "/projects/p/commands", {})).rejects.toMatchObject({ code, details: body.details });
    }
  });

  it("leaves revision_required and a command rejection without an admission code unchanged", async () => {
    const required = fakeFetch(409, JSON.stringify({ code: "revision_required", message: "need revision" }));
    await expect(createHttp({ fetchImpl: required.impl }).request("POST", "/x", {})).rejects.toMatchObject({ code: "revision_required", message: "need revision" });
    const bare = fakeFetch(409, JSON.stringify({ code: "command_rejected", message: "no", details: { commandAdmission: { commandId: "c" } } }));
    await expect(createHttp({ fetchImpl: bare.impl }).request("POST", "/x", {})).rejects.toMatchObject({ code: "command_rejected", message: "no", details: { commandAdmission: { commandId: "c" } } });
  });

  it("reads the runtime error envelope and drops the code repeated in front of its message", async () => {
    const prefixed = fakeFetch(400, JSON.stringify({ error: { code: "CONTROL_UNSUPPORTED", message: "CONTROL_UNSUPPORTED: 这个画幅暂不支持出图" } }));
    const error = await createHttp({ fetchImpl: prefixed.impl }).request("POST", "/runtime/runs", {}).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(OrafoApiError);
    expect(error).toMatchObject({ status: 400, code: "CONTROL_UNSUPPORTED", message: "这个画幅暂不支持出图" });
    const plain = fakeFetch(409, JSON.stringify({ error: { code: "CAPABILITY_UNAVAILABLE", message: "参考图出图还没有配置" } }));
    await expect(createHttp({ fetchImpl: plain.impl }).request("POST", "/runtime/runs", {})).rejects.toMatchObject({ status: 409, code: "CAPABILITY_UNAVAILABLE", message: "参考图出图还没有配置" });
  });

  it("reports 401 once to the unauthorized handler before throwing", async () => {
    const { impl } = fakeFetch(401, JSON.stringify({ code: "unauthenticated", message: "请登录" }));
    const onUnauthorized = vi.fn();
    const http = createHttp({ fetchImpl: impl, onUnauthorized });
    await expect(http.request("GET", "/auth/session")).rejects.toMatchObject({ status: 401, code: "unauthenticated" });
    expect(onUnauthorized).toHaveBeenCalledTimes(1);
  });

  it("asks for keepalive only when the body fits the browser's 64 KiB limit", async () => {
    const { calls, impl } = fakeFetch(200, "{}");
    const http = createHttp({ fetchImpl: impl });
    await http.request("POST", "/x", { text: "短" }, {}, { keepalive: true });
    await http.request("POST", "/x", { text: "长".repeat(30000) }, {}, { keepalive: true });
    expect(calls[0].init.keepalive).toBe(true);
    expect(calls[1].init.keepalive).toBe(false);
  });

  it("retries a read once after a gateway error but never retries a write", async () => {
    const statuses = [502, 200, 502];
    const calls: string[] = [];
    const impl = (async (_url: string, init: RequestInit) => {
      calls.push(init.method ?? "GET");
      const status = statuses.shift() ?? 200;
      return new Response(status === 200 ? '{"ok":true}' : "Bad Gateway", { status, headers: { "content-type": status === 200 ? "application/json" : "text/plain" } });
    }) as unknown as typeof fetch;
    const http = createHttp({ fetchImpl: impl, retryDelayMs: 0 });
    await expect(http.request("GET", "/projects/p")).resolves.toEqual({ ok: true });
    await expect(http.request("POST", "/projects/p/commands", {})).rejects.toMatchObject({ status: 502 });
    expect(calls).toEqual(["GET", "GET", "POST"]);
  });

  it("rejects responses that are not JSON", async () => {
    const { impl } = fakeFetch(200, "<!doctype html>", "text/html");
    const http = createHttp({ fetchImpl: impl });
    await expect(http.request("GET", "/projects")).rejects.toMatchObject({ code: "bad_response", message: "服务返回了无法识别的内容" });
  });
});
