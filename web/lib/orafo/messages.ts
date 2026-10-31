import { api, OrafoApiError } from "./http";

export const MESSAGE_KINDS = ["model_update", "model_retire", "discount", "campaign", "notice"] as const;
export type MessageKind = (typeof MESSAGE_KINDS)[number];
export const MESSAGE_ACTIONS = ["none", "membership", "home", "projects", "skills", "knowledge", "explore", "director", "console"] as const;
export type MessageAction = (typeof MESSAGE_ACTIONS)[number];
export const MESSAGE_SUBJECTS = ["studio", "model", "membership"] as const;
export type MessageSubject = (typeof MESSAGE_SUBJECTS)[number];

export const messageKindLabel: Record<MessageKind, string> = {
  model_update: "上新",
  model_retire: "下架",
  discount: "折扣",
  campaign: "活动",
  notice: "公告",
};

export const messageActionLabel: Record<MessageAction, string> = {
  none: "不跳转",
  membership: "查看会员与积分",
  home: "回到首页",
  projects: "打开项目",
  skills: "打开技能",
  knowledge: "打开知识库",
  explore: "打开创意示例",
  director: "打开导演台",
  console: "打开参数台",
};

export type InboxMessage = {
  id: string;
  kind: MessageKind;
  title: string;
  summary: string;
  body: string;
  modelId: string;
  replacementModelId: string;
  subject: MessageSubject;
  action: MessageAction;
  pinned: boolean;
  startsAt?: string;
  endsAt?: string;
  publishedAt: string;
  read: boolean;
  revision: number;
};

export type ManagedMessage = InboxMessage & {
  status: "draft" | "published" | "archived";
  supersededBy?: string;
  readCount: number;
  createdAt: string;
  updatedAt: string;
};

export type MessageDraft = {
  kind: MessageKind;
  title: string;
  summary: string;
  body: string;
  modelId: string;
  replacementModelId: string;
  subject: MessageSubject;
  action: MessageAction;
  pinned: boolean;
  startsAt: string;
  endsAt: string;
  publish: boolean;
};

export type MessagePendingWrite = {
  kind: "create" | "update" | "publish" | "archive";
  draft: MessageDraft;
  id?: string;
  expectedRevision: number;
  clientRequestId?: string;
};

export function messageWriteUncertain(error: unknown) {
  return !(error instanceof OrafoApiError) || error.status === 0 || error.status >= 500 || error.code === "bad_response";
}

export function messageWriteRecoveryRequired(error: unknown) {
  return messageWriteUncertain(error) || error instanceof OrafoApiError && error.code === "revision_conflict";
}

export function parseMessagePendingWrite(value: string | null): MessagePendingWrite | null {
  if (!value) return null;
  try {
    const parsed = JSON.parse(value) as MessagePendingWrite;
    if (!["create", "update", "publish", "archive"].includes(parsed.kind) || !Number.isSafeInteger(parsed.expectedRevision)) return null;
    const draft = parsed.draft;
    if (!draft || typeof draft !== "object" || !MESSAGE_KINDS.includes(draft.kind) || !MESSAGE_ACTIONS.includes(draft.action) || !MESSAGE_SUBJECTS.includes(draft.subject)) return null;
    if (![draft.title, draft.summary, draft.body, draft.modelId, draft.replacementModelId, draft.startsAt, draft.endsAt].every(item => typeof item === "string") || typeof draft.pinned !== "boolean" || typeof draft.publish !== "boolean") return null;
    if (validateMessageDraft({ ...draft, publish: false })) return null;
    if (parsed.kind === "create") {
      if (!/^[0-9a-f-]{36}$/i.test(parsed.clientRequestId || "") || draft.publish || parsed.expectedRevision !== 0) return null;
    } else if (!/^[0-9a-f-]{36}$/i.test(parsed.id || "") || parsed.expectedRevision < 1) return null;
    return parsed;
  } catch { return null; }
}

export function sameMessageDraft(item: ManagedMessage, draft: MessageDraft) {
  const line = (value: string) => value.trim();
  const body = (value: string) => value.replace(/\r\n/g, "\n").trim();
  const sameClock = (a: string | undefined, b: string) => !a && !b || Boolean(a && b && Date.parse(a) === Date.parse(b));
  return item.kind === draft.kind && item.title === line(draft.title) && item.summary === line(draft.summary) && item.body === body(draft.body)
    && item.subject === draft.subject && item.action === draft.action && item.pinned === draft.pinned
    && item.modelId === (draft.subject === "membership" ? "" : line(draft.modelId))
    && item.replacementModelId === (draft.kind === "model_retire" ? line(draft.replacementModelId) : "")
    && (!draft.startsAt && item.status === "published" || sameClock(item.startsAt, draft.startsAt) || item.status === "published" && Boolean(item.startsAt && draft.startsAt && toMessageInputValue(item.startsAt) === toMessageInputValue(draft.startsAt))) && sameClock(item.endsAt, draft.endsAt);
}

export type MessageFilter = "all" | "unread" | MessageKind;

const kindSet = new Set<string>(MESSAGE_KINDS);
const actionSet = new Set<string>(MESSAGE_ACTIONS);

function text(value: unknown) {
  return typeof value === "string" ? value : "";
}

function clock(value: unknown) {
  return typeof value === "string" && !Number.isNaN(Date.parse(value)) ? value : "";
}

export function readInboxMessage(value: unknown): InboxMessage | null {
  if (!value || typeof value !== "object") return null;
  const row = value as Record<string, unknown>;
  const kind = text(row.kind);
  const action = text(row.action) || "none";
  const subject = text(row.subject) || "studio";
  const id = text(row.id);
  const revision = row.revision;
  if (!/^[0-9a-f-]{36}$/i.test(id) || !kindSet.has(kind) || !actionSet.has(action) || !["studio", "model", "membership"].includes(subject) || typeof revision !== "number" || revision < 1) return null;
  const title = text(row.title).trim();
  const summary = text(row.summary).trim();
  const body = text(row.body).trim();
  if (!title || !summary || !body) return null;
  const publishedAt = clock(row.publishedAt);
  if (!publishedAt) return null;
  return {
    id,
    kind: kind as MessageKind,
    title,
    summary,
    body,
    modelId: text(row.modelId),
    replacementModelId: text(row.replacementModelId),
    subject: subject as MessageSubject,
    action: action as MessageAction,
    pinned: row.pinned === true,
    ...(clock(row.startsAt) ? { startsAt: clock(row.startsAt) } : {}),
    ...(clock(row.endsAt) ? { endsAt: clock(row.endsAt) } : {}),
    publishedAt,
    read: row.read === true,
    revision,
  };
}

export function readManagedMessage(value: unknown): ManagedMessage | null {
  const base = readInboxMessage({ ...(value as object), publishedAt: text((value as { publishedAt?: unknown })?.publishedAt) || "1970-01-01T00:00:00.000Z" });
  if (!value || typeof value !== "object" || !base) return null;
  const row = value as Record<string, unknown>;
  const status = text(row.status);
  if (status !== "draft" && status !== "published" && status !== "archived") return null;
  const readCount = row.readCount;
  if (typeof readCount !== "number" || readCount < 0 || !clock(row.createdAt) || !clock(row.updatedAt)) return null;
  const publishedAt = clock(row.publishedAt);
  const supersededBy = text(row.supersededBy);
  return { ...base, publishedAt, status, readCount, ...(supersededBy ? { supersededBy } : {}), createdAt: clock(row.createdAt), updatedAt: clock(row.updatedAt) };
}

export function filterInbox(items: InboxMessage[], filter: MessageFilter) {
  if (filter === "all") return items;
  if (filter === "unread") return items.filter(item => !item.read);
  return items.filter(item => item.kind === filter);
}

export function messagePhase(item: Pick<ManagedMessage, "status" | "startsAt" | "endsAt">, now = Date.now()) {
  if (item.status === "draft") return "草稿";
  if (item.status === "archived") return "已归档";
  const starts = item.startsAt ? Date.parse(item.startsAt) : now;
  const ends = item.endsAt ? Date.parse(item.endsAt) : Number.POSITIVE_INFINITY;
  if (starts > now) return "待发出";
  if (ends <= now) return "已结束";
  return "发出中";
}

export function formatMessageWhen(value?: string, now = new Date()) {
  if (!value) return "";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  const sameDay = date.getFullYear() === now.getFullYear() && date.getMonth() === now.getMonth() && date.getDate() === now.getDate();
  const time = `${date.getHours()}:${String(date.getMinutes()).padStart(2, "0")}`;
  if (sameDay) return `今天 ${time}`;
  if (date.getFullYear() === now.getFullYear()) return `${date.getMonth() + 1}月${date.getDate()}日`;
  return `${date.getFullYear()}年${date.getMonth() + 1}月${date.getDate()}日`;
}

export function toMessageInputValue(value?: string) {
  if (!value) return "";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  const pad = (part: number) => String(part).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
}

export function fromMessageInputValue(value: string) {
  if (!value) return "";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? "" : date.toISOString();
}

export function messageFields(kind: MessageKind, subject: MessageSubject = "studio") {
  return {
    model: kind === "model_update" || kind === "model_retire" || (kind === "discount" && subject === "model"),
    replacement: kind === "model_retire",
    ends: kind === "discount" || kind === "campaign",
    discountSubject: kind === "discount",
  };
}

const attentionRank: Record<MessageKind, number> = { model_retire: 0, discount: 1, campaign: 2, model_update: 3, notice: 4 };

export function attentionMessage(items: InboxMessage[]) {
  return items.filter(item => !item.read).sort((a, b) => Number(b.pinned) - Number(a.pinned) || attentionRank[a.kind] - attentionRank[b.kind] || b.publishedAt.localeCompare(a.publishedAt))[0] ?? null;
}

export function suggestMessageAction(kind: MessageKind, action: MessageAction): MessageAction {
  if ((kind === "discount" || kind === "campaign") && action === "none") return "membership";
  return action;
}

export function messageEndInput(days: number, now = new Date()) {
  return toMessageInputValue(new Date(now.getTime() + days * 24 * 60 * 60 * 1000).toISOString());
}

export const messageBodyHint: Record<MessageKind, string> = {
  model_update: "写清楚现在能做什么，以及从哪里选到它。",
  model_retire: "写清楚哪天起不再发出，以及改用哪一个。",
  discount: "写清楚谁能用、折多少、到哪天。",
  campaign: "写清楚什么时候开始、做什么、到哪天结束。",
  notice: "写给正在创作的人。",
};

export function validateMessageDraft(draft: MessageDraft) {
  const title = draft.title.trim();
  const summary = draft.summary.trim();
  const body = draft.body.trim();
  if (!kindSet.has(draft.kind)) return "类型只能是上新、下架、折扣、活动或公告";
  if (!title || [...title].length > 80 || /[\r\n]/.test(title)) return "标题用一行字，80 字以内";
  if (!summary || [...summary].length > 160 || /[\r\n]/.test(summary)) return "摘要用一行字，160 字以内";
  if (!body || [...body].length > 4000) return "正文用 4000 字以内，不要放控制符";
  if (draft.modelId && !/^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/.test(draft.modelId)) return "模型编号只能用字母、数字、点、下划线和连字符";
  if (draft.publish && (draft.kind === "model_update" || draft.kind === "model_retire") && !draft.modelId.trim()) return "上新和下架要写模型编号";
  if (draft.publish && draft.kind === "model_retire" && (!draft.replacementModelId.trim() || draft.replacementModelId.trim() === draft.modelId.trim())) return "下架要写一个不同的改用模型";
  if (draft.publish && draft.kind === "discount" && draft.subject === "model" && !draft.modelId.trim()) return "针对模型的折扣要写模型编号";
  if (draft.publish && draft.kind === "campaign" && draft.action === "none") return "活动要选择打开的位置";
  if (draft.publish && (draft.kind === "discount" || draft.kind === "campaign") && !draft.endsAt) return "折扣和活动要写结束时间";
  if (draft.startsAt && draft.endsAt && Date.parse(draft.endsAt) <= Date.parse(draft.startsAt)) return "结束时间要晚于开始时间";
  return "";
}

export function messageError(error: unknown) {
  return error instanceof OrafoApiError ? error.message : "消息没有保存，可以再试一次";
}

export type MessagePageQuery = { q?: string; kind?: MessageKind | 'all'; read?: 'all' | 'read' | 'unread'; status?: ManagedMessage['status'] | 'all'; limit?: number; cursor?: string };
export type MessagePageScope = { q: string; kind: MessageKind | 'all'; read: 'all' | 'read' | 'unread'; status: ManagedMessage['status'] | 'all'; limit: number };
export type MessagePage<T> = { items: T[]; truncated: boolean; nextCursor: string; pageScope: MessagePageScope; scopeVerified: boolean };
export function messagePageScope(query: MessagePageQuery = {}): MessagePageScope {
  const scope = { q: (query.q ?? '').trim(), kind: query.kind ?? 'all', read: query.read ?? 'all', status: query.status ?? 'all', limit: query.limit ?? 100 };
  if (Array.from(scope.q).length > 200 || /[\x00-\x1f\x7f]/.test(scope.q) || !['all', ...MESSAGE_KINDS].includes(scope.kind) || !['all', 'read', 'unread'].includes(scope.read) || !['all', 'draft', 'published', 'archived'].includes(scope.status) || !Number.isInteger(scope.limit) || scope.limit < 1 || scope.limit > 100) throw new Error('消息搜索或分页范围无效。');
  return scope;
}
export function messagePagePath(pane: 'inbox' | 'manage', query: MessagePageQuery = {}) {
  const scope = messagePageScope(query), params = new URLSearchParams();
  if (pane === 'inbox' && scope.status !== 'all' && scope.status !== 'published') throw new Error('收件箱不能读取管理状态。');
  if (scope.q) params.set('q', scope.q);
  if (scope.kind !== 'all') params.set('kind', scope.kind);
  if (scope.read !== 'all') params.set('read', scope.read);
  if (scope.status !== 'all') params.set('status', scope.status);
  if (scope.limit !== 100) params.set('limit', String(scope.limit));
  if (query.cursor) { if (query.cursor.length > 1024 || !/^[A-Za-z0-9_-]+$/.test(query.cursor)) throw new Error('消息游标无效，请重新读取。'); params.set('cursor', query.cursor); }
  return (pane === 'inbox' ? '/messages' : '/messages/manage') + (params.size ? '?' + params.toString() : '');
}
export function readMessagePage<T>(value: unknown, query: MessagePageQuery, read: (item: unknown) => T | null): MessagePage<T> {
  const data = value as { items?: unknown; truncated?: unknown; nextCursor?: unknown; pageScope?: unknown } | null;
  const scope = messagePageScope(query);
  if (!data || !Array.isArray(data.items) || data.items.length > scope.limit || typeof data.truncated !== 'boolean') throw new Error('消息列表响应无法核对，已保留原列表。');
  const items = data.items.map(read);
  if (items.some(item => item === null) || new Set(items.map(item => (item as { id: string }).id)).size !== items.length) throw new Error('消息列表含无法核对或重复的记录，已保留原列表。');
  const echo = data.pageScope as MessagePageScope | undefined;
  const scoped = Boolean(query.cursor || scope.q || scope.kind !== 'all' || scope.read !== 'all' || scope.status !== 'all' || scope.limit !== 100);
  if (echo && (Object.keys(echo).length !== 5 || ['q', 'kind', 'read', 'status', 'limit'].some(key => echo[key as keyof MessagePageScope] !== scope[key as keyof MessagePageScope])) || !echo && scoped) throw new Error('当前消息服务尚未核对完整搜索或续读范围，已保留原列表，请更新服务后重试。');
  const nextCursor = data.nextCursor === undefined ? '' : data.nextCursor;
  if (typeof nextCursor !== 'string' || nextCursor.length > 1024 || nextCursor && !/^[A-Za-z0-9_-]+$/.test(nextCursor) || echo && Boolean(nextCursor) !== data.truncated) throw new Error('消息续读位置无法核对，已保留原列表。');
  return { items: items as T[], truncated: data.truncated, nextCursor, pageScope: scope, scopeVerified: Boolean(echo) };
}
export function appendMessagePage<T extends { id: string }>(current: T[], incoming: T[]): T[] {
  const ids = new Set(current.map(item => item.id));
  return [...current, ...incoming.filter(item => { if (ids.has(item.id)) return false; ids.add(item.id); return true; })];
}

export const platformMessages = {
  inbox: async (query: MessagePageQuery = {}, assertCurrent?: () => void) => {
    assertCurrent?.();
    const data = await api.request<{ unread?: unknown }>('GET', messagePagePath('inbox', query), undefined, undefined, { assertCurrent });
    assertCurrent?.();
    if (!Number.isSafeInteger(data.unread) || (data.unread as number) < 0) throw new Error('消息未读总数无法核对。');
    return { ...readMessagePage(data, query, readInboxMessage), unread: data.unread as number };
  },
  unread: async () => {
    const data = await api.request<{ count?: unknown }>("GET", "/messages/unread");
    return typeof data.count === "number" ? data.count : 0;
  },
  read: (ids: string[], assertCurrent?: () => void) => api.request<{ unread: number }>('POST', '/messages/read', { ids }, undefined, { assertCurrent }),
  manage: async (query: MessagePageQuery = {}, assertCurrent?: () => void) => {
    assertCurrent?.();
    const data = await api.request<{ readers?: unknown }>('GET', messagePagePath('manage', query), undefined, undefined, { assertCurrent });
    assertCurrent?.();
    if (!Number.isSafeInteger(data.readers) || (data.readers as number) < 0) throw new Error('消息成员总数无法核对。');
    return { ...readMessagePage(data, query, readManagedMessage), readers: data.readers as number };
  },
  recover: async (clientRequestId:string) => readManagedMessage(await api.request("GET",`/messages/requests/${encodeURIComponent(clientRequestId)}`)),
  recoverOriginal: async (id:string) => readManagedMessage(await api.request("GET",`/messages/${encodeURIComponent(id)}/recovery`)),
  get: async (id: string) => readManagedMessage(await api.request("GET", `/messages/${id}`)),
  create: async (draft: MessageDraft, clientRequestId?: string) => readManagedMessage(await api.request("POST", "/messages", { ...wireDraft(draft), ...(clientRequestId ? { clientRequestId } : {}) })),
  update: async (id: string, expectedRevision: number, draft: MessageDraft) => {
    const body = wireDraft(draft);
    return readManagedMessage(await api.request("PATCH", `/messages/${id}`, { kind: body.kind, title: body.title, summary: body.summary, body: body.body, modelId: body.modelId, replacementModelId: body.replacementModelId, subject: body.subject, action: body.action, pinned: body.pinned, startsAt: body.startsAt, endsAt: body.endsAt, expectedRevision }));
  },
  publish: async (id: string, expectedRevision: number) => readManagedMessage(await api.request("POST", `/messages/${id}/publish`, { expectedRevision })),
  archive: async (id: string, expectedRevision: number) => readManagedMessage(await api.request("POST", `/messages/${id}/archive`, { expectedRevision })),
};

function wireDraft(draft: MessageDraft) {
  return {
    kind: draft.kind,
    title: draft.title.trim(),
    summary: draft.summary.trim(),
    body: draft.body.trim(),
    modelId: draft.modelId.trim(),
    replacementModelId: draft.replacementModelId.trim(),
    subject: draft.subject,
    action: draft.action,
    pinned: draft.pinned,
    startsAt: draft.startsAt,
    endsAt: draft.endsAt,
    publish: draft.publish,
  };
}

export const MESSAGES_CHANGED = "orafo:messages-changed";

export function notifyMessagesChanged() {
  window.dispatchEvent(new Event(MESSAGES_CHANGED));
}
