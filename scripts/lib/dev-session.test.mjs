import assert from "node:assert/strict";
import { mkdtemp, readFile, rm, stat, writeFile, mkdir } from "node:fs/promises";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";
import { createDevSessionMiddleware } from "./dev-session.mjs";

const credentials = { name: "本机测试创作者", password: "synthetic-password-only" };
const session = { role: "owner", user: { id: "user-id", name: "本机测试创作者", role: "owner" }, workspace: { id: "workspace-id", name: "本机工作室", role: "owner" }, csrfToken: "csrf-token-for-local-tests" };
const cookie = "orafo_session=synthetic-cookie-only; Path=/; Max-Age=604800; HttpOnly; SameSite=Lax";
const json = (body, status = 200, cookies = []) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json", ...(cookies.length ? { "Set-Cookie": cookies } : {}) } });

async function fixture(t, options = {}) {
  const directory = await mkdtemp(path.join(os.tmpdir(), "orafo-dev-session-"));
  const relative = path.relative(path.resolve(os.tmpdir()), path.resolve(directory));
  assert.ok(relative.startsWith("orafo-dev-session-") && !relative.includes(path.sep) && !path.isAbsolute(relative));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const credentialPath = path.join(directory, ".local", "development-login.json");
  if (options.credentials !== false) {
    await mkdir(path.dirname(credentialPath), { recursive: true });
    await writeFile(credentialPath, JSON.stringify(options.credentials ?? credentials));
  }
  const calls = [];
  const fetchImpl = async (url, init) => {
    calls.push({ url, ...init });
    if (options.fetchImpl) return options.fetchImpl(url, init);
    if (url.endsWith("/status")) return json({ needsSetup: false });
    return json(session, 200, [cookie]);
  };
  const middleware = createDevSessionMiddleware({ enabled: true, apiTarget: "http://127.0.0.1:8790", credentialPath, fetchImpl, ...options.middleware });
  return { middleware, calls, credentialPath };
}

async function invoke(middleware, options = {}) {
  let body = "";
  let nextCalls = 0;
  const headers = {};
  const req = { url: "/__orafo/dev-session", method: "POST", socket: { remoteAddress: "127.0.0.1" }, ...options, headers: { host: "localhost:5173", origin: "http://localhost:5173", ...options.headers } };
  const res = { statusCode: 0, setHeader: (key, value) => { headers[key.toLowerCase()] = value; }, end: value => { body = value; } };
  await middleware(req, res, () => { nextCalls++; });
  return { status: res.statusCode, body: body ? JSON.parse(body) : null, headers, nextCalls };
}

test("disabled middleware and unrelated routes pass through without filesystem or network work", async t => {
  const { middleware, calls } = await fixture(t, { credentials: false, middleware: { enabled: false, apiTarget: "https://remote.invalid" } });
  assert.equal((await invoke(middleware)).nextCalls, 1);
  assert.equal(calls.length, 0);
  const enabled = await fixture(t);
  assert.equal((await invoke(enabled.middleware, { url: "/api/v1/auth/session" })).nextCalls, 1);
  assert.equal(enabled.calls.length, 0);
});

test("only accepts POST and does not turn GET or preflight into a login", async t => {
  const { middleware, calls } = await fixture(t);
  for (const method of ["GET", "OPTIONS", "PUT"]) {
    const result = await invoke(middleware, { method });
    assert.equal(result.status, 405);
    assert.equal(result.headers.allow, "POST");
  }
  assert.equal(calls.length, 0);
});

test("rejects non-loopback sockets, remote hosts, missing origins and different origins", async t => {
  const { middleware, calls } = await fixture(t);
  const invalid = [
    { socket: { remoteAddress: "192.168.1.3" } },
    { socket: { remoteAddress: "::ffff:192.168.1.3" } },
    { socket: {} },
    { headers: { host: "remote.example:5173", origin: "http://remote.example:5173" } },
    { headers: { origin: undefined } },
    { headers: { origin: "null" } },
    { headers: { origin: "http://localhost:5174" } },
    { headers: { origin: "http://127.0.0.1:5173" } },
    { headers: { host: "evil@localhost:5173", origin: "http://localhost:5173" } },
    { headers: { host: "localhost:5173/anything", origin: "http://localhost:5173" } },
    { headers: { origin: "http://localhost:5173/" } },
    { socket: { remoteAddress: "203.0.113.1" }, headers: { "x-forwarded-for": "127.0.0.1", "x-forwarded-host": "localhost:5173" } },
  ];
  for (const request of invalid) assert.equal((await invoke(middleware, request)).status, 403);
  assert.equal(calls.length, 0);
});

test("permits IPv6 and mapped loopback while retaining exact same-origin checks", async t => {
  const { middleware } = await fixture(t);
  assert.equal((await invoke(middleware, { socket: { remoteAddress: "::1" }, headers: { host: "[::1]:5173", origin: "http://[::1]:5173" } })).status, 200);
  assert.equal((await invoke(middleware, { socket: { remoteAddress: "::ffff:127.0.0.1" } })).status, 200);
});

test("rejects remote, HTTPS, authenticated and path-bearing API targets without sending credentials", async t => {
  for (const apiTarget of ["https://127.0.0.1:8790", "http://remote.example:8790", "http://127.0.0.1.remote.example", "http://name:password@localhost:8790", "http://localhost:8790/other", "http://localhost:8790?key=secret"]) {
    const { middleware, calls } = await fixture(t, { middleware: { apiTarget } });
    assert.equal((await invoke(middleware)).status, 503);
    assert.equal(calls.length, 0);
  }
});

test("logs in with server-side credentials and forwards only the public session and session cookie", async t => {
  const grantedSession = { ...session, developer: true };
  const { middleware, calls, credentialPath } = await fixture(t, { fetchImpl: (url) => url.endsWith("/status") ? json({ needsSetup: false }) : json({ ...grantedSession, password: credentials.password, token: "must-not-reach-browser", user: { ...session.user, privateField: "must-not-reach-browser" } }, 200, [cookie]) });
  const result = await invoke(middleware);
  assert.equal(result.status, 200);
  assert.deepEqual(result.body, grantedSession);
  assert.deepEqual(result.headers["set-cookie"], [cookie]);
  assert.equal(result.headers["cache-control"], "no-store");
  assert.equal(calls.length, 2);
  assert.equal(calls[0].url, "http://127.0.0.1:8790/api/v1/auth/status");
  assert.equal(calls[1].url, "http://127.0.0.1:8790/api/v1/auth/login");
  assert.deepEqual(JSON.parse(calls[1].body), credentials);
  assert.equal(calls[1].headers.Origin, "http://localhost:5173");
  assert.equal(calls[1].redirect, "error");
  assert.equal(JSON.stringify(result.body).includes(credentials.password), false);
  assert.deepEqual(JSON.parse(await readFile(credentialPath, "utf8")), credentials);
});

test("developer permission is false without an explicit boolean grant from the API", async t => {
  const ungrantedSession = {
    ...session,
    role: "developer",
    user: { ...session.user, name: "ORAFO 本地工作室", role: "developer" },
    workspace: { ...session.workspace, name: "ORAFO 本地工作室" },
    plan: "developer",
  };
  for (const developer of [undefined, false, null, 0, 1, "", "true", "false", [], {}]) {
    await t.test(`API developer=${JSON.stringify(developer)}`, async t => {
      const { middleware } = await fixture(t, { fetchImpl: url => url.endsWith("/status") ? json({ needsSetup: false }) : json({ ...ungrantedSession, developer }, 200, [cookie]) });
      const result = await invoke(middleware);
      assert.equal(result.status, 200);
      assert.deepEqual(result.body, {
        role: ungrantedSession.role,
        developer: false,
        user: ungrantedSession.user,
        workspace: ungrantedSession.workspace,
        csrfToken: ungrantedSession.csrfToken,
      });
    });
  }
});

test("never creates credentials or resets an existing owner when the credentials file is missing", async t => {
  const { middleware, calls, credentialPath } = await fixture(t, { credentials: false });
  const result = await invoke(middleware);
  assert.equal(result.status, 409);
  assert.equal(result.body.message, "本机已有账户，但没有找到本机登录资料，请使用原账户登录。");
  assert.equal(calls.length, 1);
  assert.equal(calls[0].method, "GET");
  await assert.rejects(stat(credentialPath), { code: "ENOENT" });
});

test("creates random local credentials and sets up only after needsSetup is explicitly true", async t => {
  const { middleware, calls, credentialPath } = await fixture(t, { credentials: false, fetchImpl: (url) => url.endsWith("/status") ? json({ needsSetup: true }) : json(session, 201, [cookie]) });
  const result = await invoke(middleware);
  assert.equal(result.status, 200);
  assert.deepEqual(result.body, { ...session, developer: false });
  const stored = JSON.parse(await readFile(credentialPath, "utf8"));
  assert.equal(stored.name, "本机创作者");
  assert.match(stored.password, /^[A-Za-z0-9_-]{43}$/);
  assert.equal(calls[1].url.endsWith("/setup"), true);
  assert.deepEqual(JSON.parse(calls[1].body), stored);
  assert.equal(JSON.stringify(result.body).includes(stored.password), false);
  if (process.platform !== "win32") assert.equal((await stat(credentialPath)).mode & 0o777, 0o600);
});

test("reuses existing credentials for a new empty database rather than replacing the file", async t => {
  const { middleware, calls, credentialPath } = await fixture(t, { fetchImpl: url => url.endsWith("/status") ? json({ needsSetup: true }) : json(session, 201, [cookie]) });
  assert.equal((await invoke(middleware)).status, 200);
  assert.equal(calls[1].url.endsWith("/setup"), true);
  assert.deepEqual(JSON.parse(calls[1].body), credentials);
  assert.deepEqual(JSON.parse(await readFile(credentialPath, "utf8")), credentials);
});

test("serializes simultaneous first-time logins and preserves one generated credential file", async t => {
  let configured = false;
  const used = [];
  const { middleware, credentialPath } = await fixture(t, { credentials: false, fetchImpl: (url, init) => {
    if (url.endsWith("/status")) return json({ needsSetup: !configured });
    used.push(JSON.parse(init.body));
    configured = true;
    return json(session, 200, [cookie]);
  } });
  const results = await Promise.all([invoke(middleware), invoke(middleware)]);
  assert.deepEqual(results.map(result => result.status), [200, 200]);
  const stored = JSON.parse(await readFile(credentialPath, "utf8"));
  assert.deepEqual(used, [stored, stored]);
});

test("login failure, malformed responses and provider errors never expose upstream details", async t => {
  const privateMessage = "http://private-provider.invalid/password=must-not-expose";
  const variants = [
    { response: () => json({ message: privateMessage }, 401), status: 409 },
    { response: () => { throw new Error(privateMessage); }, status: 503 },
    { response: () => { throw Object.assign(new Error(privateMessage), { safeStatus: 200, safeMessage: privateMessage }); }, status: 503 },
    { response: () => json({ ...session, csrfToken: undefined }, 200, [cookie]), status: 502 },
    { response: () => json(session), status: 502 },
    { response: () => new Response(privateMessage, { status: 200 }), status: 503 },
  ];
  for (const variant of variants) {
    const { middleware, calls } = await fixture(t, { fetchImpl: url => url.endsWith("/status") ? json({ needsSetup: false }) : variant.response() });
    const result = await invoke(middleware);
    assert.equal(result.status, variant.status);
    assert.equal(JSON.stringify(result).includes(privateMessage), false);
    assert.equal(result.headers["set-cookie"], undefined);
    assert.equal(calls.length, 2);
  }
});

test("invalid credentials and ambiguous setup status are held without writes", async t => {
  const invalid = await fixture(t, { credentials: { name: "Name", password: "short" } });
  assert.equal((await invoke(invalid.middleware)).status, 503);
  assert.equal(invalid.calls.length, 0);
  const ambiguous = await fixture(t, { credentials: false, fetchImpl: () => json({ needsSetup: "true" }) });
  assert.equal((await invoke(ambiguous.middleware)).status, 502);
  await assert.rejects(stat(ambiguous.credentialPath), { code: "ENOENT" });
});

test("a setup race falls back to one login with the same credentials and never replaces them", async t => {
  const { middleware, calls, credentialPath } = await fixture(t, { fetchImpl: url => {
    if (url.endsWith("/status")) return json({ needsSetup: true });
    if (url.endsWith("/setup")) return json({ code: "already_configured" }, 409);
    return json(session, 200, [cookie]);
  } });
  assert.equal((await invoke(middleware)).status, 200);
  assert.deepEqual(calls.map(call => call.url.split("/").at(-1)), ["status", "setup", "login"]);
  assert.deepEqual(JSON.parse(calls[1].body), credentials);
  assert.deepEqual(JSON.parse(calls[2].body), credentials);
  assert.deepEqual(JSON.parse(await readFile(credentialPath, "utf8")), credentials);
});
