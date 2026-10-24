import { randomBytes } from "node:crypto";
import { mkdir, readFile, stat, writeFile } from "node:fs/promises";
import { isIP } from "node:net";
import path from "node:path";

const ROUTE = "/__orafo/dev-session";
const UNAVAILABLE = "本机自动登录暂时没有完成，请稍后再试。";
const MISSING = "本机已有账户，但没有找到本机登录资料，请使用原账户登录。";
const MISMATCH = "本机登录资料与现有账户不匹配，请使用原账户登录。";

class DevSessionError extends Error {
  constructor(status, message) { super(message); this.safeStatus = status; this.safeMessage = message; }
}

function loopback(value) {
  const host = value.toLowerCase().replace(/^\[|\]$/g, "");
  return host === "localhost" || host === "::1" || isIP(host) === 4 && host.split(".")[0] === "127";
}

function remoteLoopback(value) {
  if (typeof value !== "string") return false;
  const address = value.toLowerCase().replace(/^::ffff:/, "");
  return address === "::1" || isIP(address) === 4 && address.split(".")[0] === "127";
}

function localOrigin(raw, protocol) {
  if (typeof raw !== "string" || !raw || /[\s,\\]/.test(raw)) return null;
  try {
    const url = new URL(protocol ? `${protocol}//${raw}` : raw);
    if (!["http:", "https:"].includes(url.protocol) || !loopback(url.hostname) || url.username || url.password || url.pathname !== "/" || url.search || url.hash) return null;
    return url.origin;
  } catch { return null; }
}

function targetOrigin(raw) {
  const origin = localOrigin(raw);
  return origin?.startsWith("http://") ? origin : null;
}

function reply(res, status, body, cookies) {
  res.statusCode = status;
  res.setHeader("Content-Type", "application/json; charset=utf-8");
  res.setHeader("Cache-Control", "no-store");
  res.setHeader("Pragma", "no-cache");
  res.setHeader("X-Content-Type-Options", "nosniff");
  if (cookies?.length) res.setHeader("Set-Cookie", cookies);
  res.end(JSON.stringify(body));
}

function fail(status = 503, message = UNAVAILABLE) {
  return new DevSessionError(status, message);
}

async function readCredentials(credentialPath) {
  try {
    const info = await stat(credentialPath);
    if (!info.isFile() || info.size > 16_384) throw fail();
    const value = JSON.parse(await readFile(credentialPath, "utf8"));
    if (!value || typeof value.name !== "string" || !value.name.trim() || Buffer.byteLength(value.name.trim()) > 100 || typeof value.password !== "string" || Buffer.byteLength(value.password) < 10 || Buffer.byteLength(value.password) > 72) throw fail();
    return { name: value.name.trim(), password: value.password };
  } catch (error) {
    if (error?.code === "ENOENT") return null;
    throw fail();
  }
}

async function createCredentials(credentialPath) {
  const value = { name: "本机创作者", password: randomBytes(32).toString("base64url") };
  await mkdir(path.dirname(credentialPath), { recursive: true, mode: 0o700 });
  try {
    await writeFile(credentialPath, `${JSON.stringify(value, null, 2)}\n`, { flag: "wx", mode: 0o600 });
    return value;
  } catch (error) {
    if (error?.code === "EEXIST") return readCredentials(credentialPath);
    throw fail();
  }
}

function publicSession(value) {
  const principal = (entry) => {
    if (!entry || !["id", "name", "role"].every(key => typeof entry[key] === "string" && entry[key].length > 0 && entry[key].length <= 512)) throw fail(502);
    return { id: entry.id, name: entry.name, role: entry.role };
  };
  if (!value || typeof value.role !== "string" || !value.role || typeof value.csrfToken !== "string" || !/^[A-Za-z0-9_-]{16,512}$/.test(value.csrfToken)) throw fail(502);
  return { role: value.role, developer: value.developer === true, user: principal(value.user), workspace: principal(value.workspace), csrfToken: value.csrfToken };
}

function sessionCookies(headers) {
  const values = typeof headers.getSetCookie === "function" ? headers.getSetCookie() : [headers.get("set-cookie")].filter(Boolean);
  const cookies = values.filter(value => /^orafo_session=[^;\s]+(?:;|$)/.test(value) && !/[\r\n]/.test(value) && /;\s*HttpOnly(?:;|$)/i.test(value));
  if (!cookies.length) throw fail(502);
  return cookies;
}

/**
 * Server-only Vite middleware. credentialPath should point into the caller's
 * gitignored .local directory; credentials never enter a Vite define or payload.
 * @param {{enabled: boolean, apiTarget: string, credentialPath: string, fetchImpl?: typeof fetch}} options
 * @returns {import('connect').NextHandleFunction}
 */
export function createDevSessionMiddleware({ enabled, apiTarget, credentialPath, fetchImpl = globalThis.fetch }) {
  const target = enabled ? targetOrigin(apiTarget) : null;
  let queue = Promise.resolve();

  async function authenticate(origin) {
    if (!target || typeof credentialPath !== "string" || !credentialPath) throw fail();
    const credentials = await readCredentials(credentialPath);
    const call = (endpoint, body) => fetchImpl(`${target}/api/v1/auth/${endpoint}`, {
      method: body ? "POST" : "GET", redirect: "error", signal: AbortSignal.timeout(10_000),
      headers: { Accept: "application/json", Origin: origin, ...(body ? { "Content-Type": "application/json" } : {}) },
      ...(body ? { body: JSON.stringify(body) } : {}),
    });
    const statusResponse = await call("status");
    if (!statusResponse.ok) throw fail(502);
    const status = await statusResponse.json();
    if (typeof status?.needsSetup !== "boolean") throw fail(502);
    if (!credentials && !status.needsSetup) throw fail(409, MISSING);
    const local = credentials ?? await createCredentials(credentialPath);
    if (!local) throw fail();
    let response = await call(status.needsSetup ? "setup" : "login", local);
    // Another local server may have completed setup after the status read.
    // Login reuses the saved credentials; it never changes an existing owner.
    if (status.needsSetup && response.status === 409) response = await call("login", local);
    if (!response.ok) throw fail(response.status === 401 || response.status === 403 ? 409 : 502, response.status === 401 || response.status === 403 ? MISMATCH : UNAVAILABLE);
    return { session: publicSession(await response.json()), cookies: sessionCookies(response.headers) };
  }

  return async function devSession(req, res, next) {
    if (!enabled || req.url?.split("?")[0] !== ROUTE) { next(); return; }
    if (req.method !== "POST") { res.setHeader("Allow", "POST"); reply(res, 405, { code: "dev_session_method", message: "请从本机页面发起自动登录。" }); return; }
    const host = localOrigin(req.headers.host, req.socket?.encrypted ? "https:" : "http:");
    const origin = localOrigin(req.headers.origin);
    if (!remoteLoopback(req.socket?.remoteAddress) || !host || !origin || host !== origin || req.headers.origin !== origin) {
      reply(res, 403, { code: "dev_session_forbidden", message: "自动登录仅供本机同源页面使用。" }); return;
    }
    try {
      // Separate sessions are issued serially, including the first-time file
      // creation and setup check, to avoid clobbering credentials across tabs.
      const pending = queue.then(() => authenticate(origin));
      queue = pending.then(() => undefined, () => undefined);
      const result = await pending;
      reply(res, 200, result.session, result.cookies);
    } catch (error) {
      reply(res, error instanceof DevSessionError ? error.safeStatus : 503, { code: "dev_session_unavailable", message: error instanceof DevSessionError ? error.safeMessage : UNAVAILABLE });
    }
  };
}
