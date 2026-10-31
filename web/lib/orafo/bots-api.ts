/** P0 bots registry HTTP client — GET/POST /bots + GET/PATCH /bots/:id against real persist. */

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

/** Partial update of already-open fields only. At least one key required. */
export type PatchBotBody = {
  name?: string;
  summary?: string;
  instructions?: string;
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
  patchFailed: '保存失败，请检查名称/简介/说明后重试。',
  detailMissing: '未找到该助手；可返回列表查看现有项。不是未登录、不是无权限、也不是读取失败。',
  detailUnauthorized: '会话已失效，请先重新登录后打开该助手；不是未找到，也不是无权限。',
  detailForbidden: '当前没有权限读取该助手；不是未找到，也不是未登录或网络故障。',
  detailLoadFailed: '该助手暂时读不出来；不是未找到，也不是未登录或无权限。请稍后重试。',
  detailPatchUnauthorized: '请先登录后再编辑助手；未登录不会静默写入。',
  detailPatchForbidden: '当前无权修改此助手；不会伪装成已保存。',
  detailPatchMissing: '助手不存在或无权访问；不会假装写入成功。',
  detailPatchValidation: '名称、简介或说明无效；未写入。',
} as const;

export type BotsErrorKind =
  | 'unauthenticated'
  | 'forbidden'
  | 'missing'
  | 'create_failed'
  | 'patch_failed'
  | 'load_failed'
  | 'other';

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
    if (error.status === 404 || error.code === 'not_found') return 'missing';
    return error.status >= 500 ? 'load_failed' : 'other';
  }
  return 'other';
}

/** Map classified API failure to honest UX copy. 401 ≠ 403 ≠ 404 ≠ soft load/create fail. */
export function botsErrorCopy(kind: BotsErrorKind, surface: 'list' | 'create' | 'detail' | 'patch'): string {
  if (surface === 'patch') {
    if (kind === 'unauthenticated') return BOTS_UX_COPY.detailPatchUnauthorized;
    if (kind === 'forbidden') return BOTS_UX_COPY.detailPatchForbidden;
    if (kind === 'missing') return BOTS_UX_COPY.detailPatchMissing;
    if (kind === 'other') return BOTS_UX_COPY.detailPatchValidation;
    return BOTS_UX_COPY.patchFailed;
  }
  if (surface === 'detail') {
    if (kind === 'unauthenticated') return BOTS_UX_COPY.detailUnauthorized;
    if (kind === 'forbidden') return BOTS_UX_COPY.detailForbidden;
    if (kind === 'missing') return BOTS_UX_COPY.detailMissing;
    return BOTS_UX_COPY.detailLoadFailed;
  }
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
  get: async (id: string): Promise<Bot> => {
    return normalizeBot(await api.request<Bot>('GET', `/bots/${encodeURIComponent(id)}`));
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
  patch: async (id: string, body: PatchBotBody): Promise<Bot> => {
    const payload: PatchBotBody = {};
    if (body.name !== undefined) payload.name = body.name.trim();
    if (body.summary !== undefined) payload.summary = body.summary.trim();
    if (body.instructions !== undefined) payload.instructions = body.instructions.trim();
    return normalizeBot(await api.request<Bot>('PATCH', `/bots/${encodeURIComponent(id)}`, payload));
  },
};
