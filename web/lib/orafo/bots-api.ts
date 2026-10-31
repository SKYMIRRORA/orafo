/** P0 bots registry HTTP client — GET/POST /bots against real persist. */

import { api, OrafoApiError } from './http';

export type Bot = {
  id: string;
  name: string;
  summary?: string;
  instructions?: string;
  createdAt: string;
};

export type BotListResponse = { items: Bot[] };

export type CreateBotBody = {
  name: string;
  summary?: string;
  instructions?: string;
  clientRequestId?: string;
};

export const BOTS_UX_COPY = {
  notLoggedIn: {
    title: '请先登录',
    body: '助手列表需要已登录的浏览器会话。未登录时不会假装已列出或已创建。',
  },
  forbidden: {
    title: '当前无权访问',
    body: '当前会话无权访问助手接口（不是未登录）。不会假装已列出或已创建。',
  },
  emptyList: '还没有助手。这不是读取失败，也不是权限不足。',
  loadFailed: '助手列表暂时读不出来。未改动本机已有记录。',
  createFailed: '创建助手失败，原内容未写入。不会假装已创建成功。',
} as const;

export type BotsErrorKind = 'unauthenticated' | 'forbidden' | 'create_failed' | 'load_failed' | 'other';

function asString(value: unknown, fallback = ''): string {
  if (typeof value === 'string') return value;
  if (value instanceof Date) return value.toISOString();
  return fallback;
}

export function normalizeBot(raw: Bot): Bot {
  return {
    id: asString(raw.id),
    name: asString(raw.name),
    summary: raw.summary ? asString(raw.summary) : undefined,
    instructions: raw.instructions ? asString(raw.instructions) : undefined,
    createdAt: asString(raw.createdAt),
  };
}

export function classifyBotsError(error: unknown): BotsErrorKind {
  if (error instanceof OrafoApiError) {
    if (error.status === 401 || error.code === 'authentication_required') return 'unauthenticated';
    if (error.status === 403 || error.code === 'forbidden') return 'forbidden';
    return error.status >= 500 ? 'load_failed' : 'other';
  }
  return 'other';
}

/** Map classified API failure to honest UX copy. 401 ≠ 403 ≠ soft load/create fail. */
export function botsErrorCopy(kind: BotsErrorKind, surface: 'list' | 'create'): string {
  if (kind === 'unauthenticated') return BOTS_UX_COPY.notLoggedIn.body;
  if (kind === 'forbidden') return BOTS_UX_COPY.forbidden.body;
  if (surface === 'create') return BOTS_UX_COPY.createFailed;
  return BOTS_UX_COPY.loadFailed;
}

export const botsApi = {
  list: async (): Promise<BotListResponse> => {
    const out = await api.request<BotListResponse>('GET', '/bots');
    return { items: (out.items ?? []).map(normalizeBot) };
  },
  create: async (body: CreateBotBody): Promise<Bot> => {
    const payload: CreateBotBody = { name: body.name.trim() };
    const summary = body.summary?.trim();
    const instructions = body.instructions?.trim();
    if (summary) payload.summary = summary;
    if (instructions) payload.instructions = instructions;
    if (body.clientRequestId?.trim()) payload.clientRequestId = body.clientRequestId.trim();
    return normalizeBot(await api.request<Bot>('POST', '/bots', payload));
  },
};
