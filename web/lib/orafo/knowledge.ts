import { api, OrafoApiError, type Http } from './http';
import type { DramaMemeSelection } from './drama-creative';

export type MemeStatus = 'candidate' | 'verified' | 'expired' | 'archived';
export type MemeSource = { title: string; url: string; publishedAt?: string; checkedAt?: string };
export type KnowledgeMeme = {
 id: string; title: string; summary: string; status: MemeStatus;
 observedAt: string; lastObservedAt?: string; verifiedAt?: string; expiresAt: string; revision: number;
 tags: string[]; mechanism: string; characters: string[]; uses: string[]; pitfalls: string[]; sources: MemeSource[];
};
export type KnowledgeLibrary = {
 items: KnowledgeMeme[]; updatedAt: string;
 refresh: { state: 'idle' | 'running' | 'failed' | 'completed'; lastAttemptAt?: string; lastSuccessAt?: string; message: string };
 sources: { id: string; title: string; url: string; enabled: boolean; intervalMinutes: number; lastAttemptAt?: string; lastSuccessAt?: string; lastError?: string; sourceUpdatedAt?: string; freshness?: 'current' | 'observed_only' | 'stale' | 'unavailable' }[];
 automation: { enabled: boolean; intervalMinutes: number; nextRefreshAt?: string };
 truncated?: boolean;
};
export type MemeImport = Omit<KnowledgeMeme, 'status' | 'revision' | 'verifiedAt' | 'lastObservedAt'>;
export type MemeFilter = 'all' | 'verified' | 'candidate' | 'expired' | 'archived';

export function createKnowledgeClient(http: Http = api) {
 return {
  list: (query: { q?: string; status?: MemeFilter } = {}) => {
   const params = new URLSearchParams();
   if (query.q?.trim()) params.set('q', query.q.trim());
   if (query.status && query.status !== 'all') params.set('status', query.status);
   return http.request<KnowledgeLibrary>('GET', `/knowledge/memes${params.size ? `?${params}` : ''}`);
  },
  get: (id: string) => http.request<KnowledgeMeme>('GET', `/knowledge/memes/${encodeURIComponent(id)}`),
  refresh: () => http.request<KnowledgeLibrary>('POST', '/knowledge/memes/refresh', {}),
  automation: (enabled: boolean) => http.request<KnowledgeLibrary>('POST', '/knowledge/memes/automation', { enabled }),
  import: (meme: MemeImport) => http.request<KnowledgeMeme>('POST', '/knowledge/memes/import', meme),
  review: (meme: KnowledgeMeme, status: 'candidate' | 'verified' | 'archived', content?: MemeImport) => http.request<KnowledgeMeme>('PATCH', `/knowledge/memes/${encodeURIComponent(meme.id)}`, { expectedRevision: meme.revision, status, ...(content ? { content } : {}) }),
 };
}
export const knowledge = createKnowledgeClient();

export function effectiveMemeStatus(meme: Pick<KnowledgeMeme, 'status' | 'expiresAt'>, now = Date.now()): MemeStatus {
 if (meme.status === 'archived') return 'archived';
 const expiry = Date.parse(meme.expiresAt);
 return meme.status === 'expired' || !Number.isFinite(expiry) || expiry <= now ? 'expired' : meme.status;
}
export const memeStatusNames: Record<MemeStatus, string> = { candidate: '待核验', verified: '已核验', expired: '已过期', archived: '已归档' };

export function knowledgeSingleLineList(values: string[]): string { return values.join('，'); }
export function parseKnowledgeSingleLineList(value: string): string[] { return value.split(/[\n，,]/).map(item => item.trim()).filter(Boolean); }

export function mergeKnowledgeCatalog(current: Record<string, KnowledgeMeme>, incoming: KnowledgeMeme[]): Record<string, KnowledgeMeme> {
 let next = current;
 const statusFence = (status: MemeStatus) => status === 'archived' ? 2 : status === 'expired' ? 1 : 0;
 for (const item of incoming) {
  const previous = next[item.id];
  if (previous && (item.revision < previous.revision || item.revision === previous.revision && statusFence(item.status) <= statusFence(previous.status))) continue;
  if (next === current) next = { ...current };
  next[item.id] = item;
 }
 return next;
}

export function filterKnowledgeMemes(items: KnowledgeMeme[], query: string, filter: MemeFilter, now = Date.now()) {
 const terms = query.trim().toLocaleLowerCase().split(/\s+/).filter(Boolean);
 return items.filter(item => {
  const status = effectiveMemeStatus(item, now);
  if (filter === 'all' ? status === 'archived' : status !== filter) return false;
  const text = [item.title, item.summary, item.mechanism, ...item.tags, ...item.characters, ...item.uses, ...item.pitfalls].join(' ').toLocaleLowerCase();
  return terms.every(term => text.includes(term));
 });
}

export function safeKnowledgeSourceUrl(value: string): string | undefined {
 try {
  const url = new URL(value);
  if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password) return undefined;
  return url.href;
 } catch { return undefined; }
}

export function knowledgeMemeSelection(meme: KnowledgeMeme, now = Date.now()): DramaMemeSelection | null {
 const status = effectiveMemeStatus(meme, now);
 if (status === 'expired' || status === 'archived') return null;
 return { id: meme.id, title: meme.title, mechanism: meme.mechanism, uses: meme.uses, pitfalls: meme.pitfalls,
  sourceUrls: meme.sources.flatMap(source => { const url = safeKnowledgeSourceUrl(source.url); return url ? [url] : []; }), status, verifiedAt: meme.verifiedAt, expiresAt: meme.expiresAt, revision: meme.revision, observedAt: meme.observedAt };
}

export function knowledgeContentMatches(meme: KnowledgeMeme, input: MemeImport, status?: MemeStatus): boolean {
 if (status && meme.status !== status) return false;
 const project = (value: MemeImport) => ({ id: value.id, title: value.title, summary: value.summary, observedAt: Date.parse(value.observedAt), expiresAt: Date.parse(value.expiresAt), tags: value.tags, mechanism: value.mechanism, characters: value.characters, uses: value.uses, pitfalls: value.pitfalls, sources: value.sources.map(source => ({ title: source.title, url: source.url, publishedAt: source.publishedAt ? Date.parse(source.publishedAt) : null })) });
 return JSON.stringify(project(meme)) === JSON.stringify(project(input));
}

export function isCertainKnowledgeRejection(error: unknown): error is OrafoApiError {
 return error instanceof OrafoApiError && [400, 401, 403, 404, 409, 413, 415, 422, 429].includes(error.status);
}

export function validateKnowledgeInput(input: MemeImport, now = Date.now(), serverLastObservedAt?: string): string | null {
 const count = (value: string) => Array.from(value).length;
 if (!input.title.trim() || count(input.title) > 120) return '名称需填写，最多 120 字。';
 if (count(input.summary) > 2000 || count(input.mechanism) > 1000) return '简述最多 2000 字，剧情机制最多 1000 字。';
 for (const entries of [input.tags, input.characters, input.uses, input.pitfalls]) {
  if (entries.length > 16 || entries.some(value => !value.trim() || count(value) > 500)) return '每组最多 16 项，每项最多 500 字，请用换行分隔。';
 }
 if (input.sources.length < 1 || input.sources.length > 8 || input.sources.some(source => !safeKnowledgeSourceUrl(source.url) || source.url.length > 2048 || count(source.title) > 200)) return '需提供 1 至 8 个完整的出处链接，每个不超过 2048 字。';
 const observed = Date.parse(input.observedAt); const expires = Date.parse(input.expiresAt);
 if (!Number.isFinite(observed) || observed > now + 300_000) return '发现时间不能超过当前时间 5 分钟。';
 const serverObserved = serverLastObservedAt ? Date.parse(serverLastObservedAt) : observed;
 const anchor = Number.isFinite(serverObserved) ? Math.max(observed, serverObserved) : observed;
 if (!Number.isFinite(expires) || expires <= observed || expires > anchor + 7 * 86400_000) return '有效期需晚于发现时间，最长为最近一次真实发现后的 7 天。';
 return null;
}

export function formatKnowledgeTime(value?: string): string {
 if (!value || !Number.isFinite(Date.parse(value))) return '未记录';
 return new Intl.DateTimeFormat('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false }).format(new Date(value));
}
