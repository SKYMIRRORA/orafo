import type { ApiErrorBody } from "./types";
import { getSessionScope, suspendSessionScope } from './session-scope';

export type Method = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";

export class OrafoApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly requestId?: string;
  readonly retryable: boolean;
  readonly details?: unknown;
  readonly currentRevision?: number;

  constructor(status: number, body: ApiErrorBody) {
    super(body.message);
    this.name = "OrafoApiError";
    this.status = status;
    this.code = body.code;
    this.requestId = body.requestId;
    this.retryable = body.retryable ?? false;
    this.details = body.details;
    this.currentRevision = body.currentRevision;
  }
}

export type Http = {
  request<T>(method: Method, path: string, body?: unknown, headers?: Record<string, string>, options?: { keepalive?: boolean; signal?: AbortSignal; assertCurrent?: () => void }): Promise<T>;
  requestBlob(method: Method, path: string, body?: unknown): Promise<Blob>;
  setCsrf(token: string | null): void;
};

const unreadable: ApiErrorBody = { code: "bad_response", message: "服务返回了无法识别的内容" };
// Browsers reject keepalive requests whose bodies exceed 64 KiB in total, so larger ones go out as normal requests.
const KEEPALIVE_LIMIT = 60_000;

const isErrorBody = (value: unknown): value is ApiErrorBody => !!value && typeof value === "object" && typeof (value as ApiErrorBody).code === "string" && typeof (value as ApiErrorBody).message === "string";

// take.select and take.clear refuse permanently as command_rejected; the reason the sync layer can replay is the inner code.
function admissionCode(body: ApiErrorBody): ApiErrorBody {
  if (body.code !== "command_rejected" || !body.details || typeof body.details !== "object") return body;
  const code = (body.details as { commandAdmission?: { code?: unknown } }).commandAdmission?.code;
  if (typeof code !== "string") return body;
  return { ...body, code };
}

function errorBody(value: unknown, status: number): ApiErrorBody {
  if (isErrorBody(value)) return admissionCode(value);
  // Runtime routes nest the error and repeat its code in front of the message.
  const nested = (value as { error?: unknown } | null | undefined)?.error;
  if (isErrorBody(nested)) return { ...nested, message: nested.message.startsWith(`${nested.code}: `) ? nested.message.slice(nested.code.length + 2) : nested.message };
  return status === 0 ? { code: "network", message: "无法连接本机服务，请确认已运行 npm run dev" } : { code: `http_${status}`, message: `请求失败（${status}）` };
}

const TRANSIENT = [0, 502, 503, 504];

export function createHttp(options: { base?: string; fetchImpl?: typeof fetch; onUnauthorized?: () => void; recoverUnauthorized?: () => Promise<boolean>; retryDelayMs?: number; guardSessionScope?: boolean } = {}): Http {
  const base = options.base ?? "/api/v1";
  const guard = (path: string) => {
    const initial = getSessionScope();
    const publicAuth=['/auth/status','/auth/setup','/auth/register','/auth/login','/auth/session','/auth/logout','/auth/methods','/auth/code/request','/auth/code/login'].includes(path)||path==='/invitations/accept'||path.startsWith('/invitations/inspect?');
    const parts=initial.identity?.split(':');
    const principalHeaders:Record<string,string>=options.guardSessionScope&&!publicAuth&&initial.phase==='active'&&parts?.length===2?{'X-ORAFO-Workspace-ID':parts[0],'X-ORAFO-Actor-ID':parts[1]}:{};
    const assertCurrent = () => {
      if (!options.guardSessionScope || publicAuth) return;
      const latest = getSessionScope();
      if (latest.generation !== initial.generation || latest.phase === 'suspended' || latest.phase === 'anonymous') throw new OrafoApiError(401, { code: 'auth_scope_changed', message: '账号或工作室已变化，请在原账号核对原请求。' });
    };
    return {assertCurrent,principalHeaders};
  };
  let csrf: string | null = null;
  const http: Http = {
    setCsrf(token) {
      csrf = token;
    },
    // Reads are retried once on a transient gateway failure; writes never are, because they may already have taken effect.
    async requestBlob(method: Method, path: string, body?: unknown) {
      const {assertCurrent,principalHeaders} = guard(path); assertCurrent();
      const doFetch = options.fetchImpl ?? fetch;
      const headers: Record<string, string> = { Accept: "image/png, application/zip",...principalHeaders };
      const init: RequestInit = { method, headers, credentials: "same-origin" };
      if (method !== "GET") {
        if (csrf) headers["X-CSRF-Token"] = csrf;
        if (body !== undefined) {
          headers["Content-Type"] = "application/json";
          init.body = JSON.stringify(body);
        }
      }
      const response = await fetchAuthenticated(path, doFetch, init, assertCurrent);
      if (!response.ok) {
        if (!options.guardSessionScope && response.status === 401) options.onUnauthorized?.();
        const isJson = (response.headers.get("content-type") ?? "").includes("application/json");
        const data: unknown = isJson ? await response.json().catch(() => undefined) : undefined;
        assertCurrent();
        if (options.guardSessionScope && response.status === 401) options.onUnauthorized?.();
        throw new OrafoApiError(response.status, data === undefined && isJson ? unreadable : errorBody(data, response.status));
      }
      const blob = await response.blob(); assertCurrent(); return blob;
    },
    async request<T>(method: Method, path: string, body?: unknown, headers: Record<string, string> = {}, extra: { keepalive?: boolean; signal?: AbortSignal; assertCurrent?: () => void } = {}) {
      const {assertCurrent: scopeCurrent,principalHeaders} = guard(path);
      const assertCurrent = () => { scopeCurrent(); extra.assertCurrent?.(); extra.signal?.throwIfAborted(); }; assertCurrent();
      try {
        return await send<T>(method, path, body, {...headers,...principalHeaders}, extra, assertCurrent);
      } catch (error) {
        if (method !== "GET" || !(error instanceof OrafoApiError) || !TRANSIENT.includes(error.status)) throw error;
        await new Promise((resolve) => setTimeout(resolve, options.retryDelayMs ?? 300));
        assertCurrent(); return send<T>(method, path, body, {...headers,...principalHeaders}, extra, assertCurrent);
      }
    },
  };
  return http;

  async function send<T>(method: Method, path: string, body: unknown, headers: Record<string, string>, extra: { keepalive?: boolean; signal?: AbortSignal }, assertCurrent: () => void): Promise<T> {
    assertCurrent(); extra.signal?.throwIfAborted();
    const doFetch = options.fetchImpl ?? fetch;
    const init: RequestInit = { method, headers: { Accept: "application/json", ...headers }, credentials: "same-origin", signal: extra.signal };
    const h = init.headers as Record<string, string>;
    if (method !== "GET") {
      if (csrf) h["X-CSRF-Token"] = csrf;
      if (body !== undefined && !(body instanceof FormData) && !(body instanceof Blob)) {
        h["Content-Type"] = "application/json";
        const json = JSON.stringify(body);
        init.body = json;
        if (extra.keepalive) init.keepalive = new TextEncoder().encode(json).length <= KEEPALIVE_LIMIT;
      } else if (body !== undefined) {
        init.body = body as BodyInit;
      }
    }
    const response = await fetchAuthenticated(path, doFetch, init, assertCurrent);
    if (response.status === 204) return undefined as T;
    const isJson = (response.headers.get("content-type") ?? "").includes("application/json");
    const data: unknown = isJson ? await response.json().catch(() => undefined) : undefined;
    assertCurrent(); extra.signal?.throwIfAborted();
    if (!response.ok) {
      if (response.status === 401) options.onUnauthorized?.();
      throw new OrafoApiError(response.status, data === undefined && isJson ? unreadable : errorBody(data, response.status));
    }
    if (data === undefined) throw new OrafoApiError(response.status, unreadable);
    return data as T;
  }

  async function fetchAuthenticated(path: string, doFetch: typeof fetch, init: RequestInit, assertCurrent: () => void): Promise<Response> {
    try {
      assertCurrent();
      let response = await doFetch(`${base}${path}`, init);
      assertCurrent();
      // A 401 comes from authentication before any business action. Recover only
      // that refusal, once; never replay a write after an ambiguous network error.
      const csrfExpired = response.status === 403 && await response.clone().json().then(body => body?.code === 'csrf_failed').catch(() => false);
      assertCurrent();
      if ((response.status === 401 || csrfExpired) && !path.startsWith('/auth/') && options.recoverUnauthorized) {
        const recovered = await options.recoverUnauthorized().catch(() => false);
        assertCurrent();
        if (recovered) {
          if (init.method !== 'GET' && csrf) (init.headers as Record<string, string>)['X-CSRF-Token'] = csrf;
          response = await doFetch(`${base}${path}`, init);
          assertCurrent();
        }
      }
      return response;
    } catch (error) {
      if (init.signal?.aborted) throw new DOMException("请求已取消", "AbortError");
      if (error instanceof OrafoApiError) throw error;
      throw new OrafoApiError(0, errorBody(null, 0));
    }
  }
}

const unauthorizedListeners = new Set<() => void>();
export function onUnauthorized(listener: () => void) {
  unauthorizedListeners.add(listener);
  return () => {
    unauthorizedListeners.delete(listener);
  };
}

let unauthorizedRecovery: (() => Promise<boolean>) | null = null;
export function setUnauthorizedRecovery(recover: (() => Promise<boolean>) | null) { unauthorizedRecovery = recover; }
export const api = createHttp({ guardSessionScope: true, recoverUnauthorized: () => unauthorizedRecovery?.() ?? Promise.resolve(false), onUnauthorized: () => { suspendSessionScope(); unauthorizedListeners.forEach((listener) => listener()); } });
