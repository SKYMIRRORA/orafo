/** Live bot-acceptances HTTP client — GET list/detail + POST accept/reject against real persist. */

import { api, OrafoApiError } from './http';

export type BotAcceptanceStatus = 'pending' | 'accepted' | 'rejected';

export type BotAcceptance = {
  id: string;
  botId: string;
  taskId?: string;
  title: string;
  summary?: string;
  createdAt: string;
  status: BotAcceptanceStatus;
  reason?: string;
};

export type BotAcceptanceListResponse = { items: BotAcceptance[] };

export type RejectBotAcceptanceBody = {
  reason?: string;
};

export type BotAcceptancesErrorKind =
  | 'unauthenticated'
  | 'forbidden'
  | 'missing'
  | 'conflict'
  | 'network'
  | 'service'
  | 'other';

function asString(value: unknown, fallback = ''): string {
  if (typeof value === 'string') return value;
  if (value instanceof Date) return value.toISOString();
  return fallback;
}

function asStatus(value: unknown): BotAcceptanceStatus {
  if (value === 'pending' || value === 'accepted' || value === 'rejected') return value;
  return 'pending';
}

export function normalizeBotAcceptance(raw: BotAcceptance): BotAcceptance {
  const out: BotAcceptance = {
    id: asString(raw.id),
    botId: asString(raw.botId),
    title: asString(raw.title),
    createdAt: asString(raw.createdAt),
    status: asStatus(raw.status),
  };
  if (raw.taskId) out.taskId = asString(raw.taskId);
  if (raw.summary) out.summary = asString(raw.summary);
  if (raw.reason) out.reason = asString(raw.reason);
  return out;
}

export function classifyBotAcceptancesError(error: unknown): BotAcceptancesErrorKind {
  if (error instanceof OrafoApiError) {
    if (error.status === 401 || error.code === 'authentication_required') return 'unauthenticated';
    if (error.status === 403 || error.code === 'forbidden') return 'forbidden';
    if (error.status === 404 || error.code === 'not_found') return 'missing';
    if (error.status === 409 || error.code === 'conflict') return 'conflict';
    if (error.status >= 500) return 'service';
    return 'other';
  }
  // Fetch / network failures typically are plain Error, not OrafoApiError.
  if (error instanceof TypeError) return 'network';
  return 'other';
}

/** Map API failure into supervise list/detail errorKind (401 ≠ 403 ≠ empty). */
export function botAcceptancesToSuperviseErrorKind(
  kind: BotAcceptancesErrorKind,
): 'unauthorized' | 'network' | 'service' | 'missing' | 'other' {
  if (kind === 'unauthenticated' || kind === 'forbidden') return 'unauthorized';
  if (kind === 'network') return 'network';
  if (kind === 'missing') return 'missing';
  if (kind === 'service') return 'service';
  return 'other';
}

export const botAcceptancesApi = {
  listPending: async (): Promise<BotAcceptanceListResponse> => {
    const out = await api.request<BotAcceptanceListResponse>('GET', '/bot-acceptances?status=pending');
    return { items: (out.items ?? []).map(normalizeBotAcceptance) };
  },
  get: async (id: string): Promise<BotAcceptance> => {
    return normalizeBotAcceptance(
      await api.request<BotAcceptance>('GET', `/bot-acceptances/${encodeURIComponent(id)}`),
    );
  },
  accept: async (id: string): Promise<BotAcceptance> => {
    return normalizeBotAcceptance(
      await api.request<BotAcceptance>('POST', `/bot-acceptances/${encodeURIComponent(id)}/accept`),
    );
  },
  reject: async (id: string, body?: RejectBotAcceptanceBody): Promise<BotAcceptance> => {
    const payload: RejectBotAcceptanceBody = {};
    if (body?.reason !== undefined) payload.reason = body.reason.trim();
    const hasBody = Object.keys(payload).length > 0;
    return normalizeBotAcceptance(
      await api.request<BotAcceptance>(
        'POST',
        `/bot-acceptances/${encodeURIComponent(id)}/reject`,
        hasBody ? payload : undefined,
      ),
    );
  },
};

/** Map acceptance row to supervise detail fields without inventing Decision/G-04. */
export function acceptanceToSuperviseDetailFields(row: BotAcceptance) {
  return {
    objectId: row.id,
    taskStatus: row.taskId ? `task:${row.taskId}` : '未知／未提供',
    taskComplete: row.status === 'pending' ? '未验收' : '任务侧未知／未提供',
    acceptanceStatus: row.status,
    evidenceRef: row.summary?.trim() || row.taskId || '未知／未提供',
  };
}
