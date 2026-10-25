import { createHttp, OrafoApiError, type Http, type Method } from '../http';
import type { Session } from '../types';
import { getSessionScope, sessionIdentity } from '../session-scope';
import { cacheScopeKey, parseCacheScope, type CacheScope } from '../cache/scope';
import type { CommunityBookmark, CommunityComment, CommunityFeedback, CommunityFeedQuery, CommunityFolder, CommunityMutation, CommunityNotification, CommunityPage, CommunityPost, CommunityPreferences, CommunityProfile, CommunitySource } from './types';

export const communityPath = '/community';
export function queryString(input: Record<string, string | number | undefined>) {
  const params = new URLSearchParams();
  Object.entries(input).forEach(([key, value]) => { if (value !== undefined && value !== '') params.set(key, String(value)); });
  return params.size ? `?${params.toString()}` : '';
}
const enc = encodeURIComponent;
export type CommunityRealmProof = { scope: CacheScope | null; current: () => CacheScope | null };
const realmUnavailable = () => new OrafoApiError(0, { code: 'community_realm_unverified', message: '社区操作的数据服务尚未核对，请重新读取；原操作保留，没有发送新的操作。' });
export function createCommunityClient(session?: Session | null, transport?: Http, proof?: CommunityRealmProof) {
  // Do not replay a community write through the global automatic auth recovery.
  // A new account receives a new client and its own CSRF identity.
  const http = transport ?? createHttp({ guardSessionScope: !!session });
  http.setCsrf(session?.csrfToken ?? null);
  const scope = getSessionScope(), identity = session ? sessionIdentity(session) : null;
  const parseRealm = (value: CacheScope | null) => {
    if (!session || !value) throw realmUnavailable();
    try { return parseCacheScope(value, { workspaceId: session.workspace.id, userId: session.user.id }); } catch { throw realmUnavailable(); }
  };
  let boundRealm: CacheScope | null = null;
  try { if (proof) boundRealm = parseRealm(proof.scope); } catch { /* An unverified writer stays closed. */ }
  const assertRealm = () => {
    if (!boundRealm || !proof || cacheScopeKey(parseRealm(proof.current())) !== cacheScopeKey(boundRealm)) throw realmUnavailable();
    return boundRealm;
  };
  const assertCurrent = () => {
    const current = getSessionScope();
    if (current.generation !== scope.generation || current.phase === 'suspended' || identity && (current.phase !== 'active' || current.identity !== identity)) throw new OrafoApiError(401, { code: 'auth_scope_changed', message: '账号或工作室已变化，请回原账号核对原操作。' });
    if (proof) assertRealm();
  };
  const request = async <T,>(method: Method, path: string, body?: unknown): Promise<T> => {
    assertCurrent();
    if (!session && (/^\/me(?:\/|$)/.test(path) || method !== 'GET')) throw new OrafoApiError(401, { code: 'login_required', message: '请登录后读取或修改本人内容。' });
    if (session && (method !== 'GET' || path.startsWith('/me/mutations/'))) assertRealm();
    const result = await (body === undefined ? http.request<T>(method, communityPath + path) : http.request<T>(method, communityPath + path, body));
    assertCurrent(); return result;
  };
  const read = <T,>(path: string) => request<T>('GET', path);
  const tokenKey = `orafo:community:discovery:v1:${session?.user.id ?? 'anonymous'}`;
  const tokens = new Map<string, { token: string; at: number }>();
  try { const saved = JSON.parse(sessionStorage.getItem(tokenKey) || '{}') as Record<string, { token: string; at: number }>; Object.entries(saved).forEach(([id, item]) => { if (typeof item?.token === 'string' && item.at > Date.now() - 86_400_000) tokens.set(id, item); }); } catch {}
  const remember = (posts: CommunityPost[]) => { posts.forEach(post => { if (post.exposureToken) tokens.set(post.id, { token: post.exposureToken, at: Date.now() }); }); while (tokens.size > 400) tokens.delete(tokens.keys().next().value!); try { sessionStorage.setItem(tokenKey, JSON.stringify(Object.fromEntries(tokens))); } catch {} };
  return {
    request,
    journalScope: () => { assertCurrent(); return assertRealm(); },
    feed: async (query: CommunityFeedQuery = {}) => { const result = await read<CommunityPage<CommunityPost>>('/feed' + queryString(query)); remember(result.items); return result; },
    post: async (id: string) => { const result = await read<CommunityPost>(`/posts/${enc(id)}`); const token = tokens.get(id); return token && token.at > Date.now() - 86_400_000 ? { ...result, exposureToken: token.token } : result; },
    comments: (id: string, rootId?: string, cursor?: string) => read<CommunityPage<CommunityComment>>(`/posts/${enc(id)}/comments${queryString({ rootId, cursor })}`),
    profile: (handle: string) => read<CommunityProfile>(`/profiles/${enc(handle)}`),
    profilePosts: (handle: string, cursor?: string) => read<CommunityPage<CommunityPost>>(`/profiles/${enc(handle)}/posts${queryString({ cursor })}`),
    myProfile: () => read<CommunityProfile>('/me/profile'),
    sources: () => read<CommunityPage<CommunitySource>>('/me/sources'),
    myPosts: (cursor?: string) => read<CommunityPage<CommunityPost>>('/me/posts' + queryString({ cursor })),
    myPost: (id: string) => read<CommunityPost>(`/me/posts/${enc(id)}`),
    bookmarks: (folderId?: string, q?: string, cursor?: string) => read<CommunityPage<CommunityBookmark>>('/me/bookmarks' + queryString({ folderId, q, cursor })),
    folders: () => read<CommunityPage<CommunityFolder>>('/me/folders'),
    assignments: (id: string) => read<{ folderIds: string[]; assignmentRevision: number; bookmarkStateRevision: number }>(`/me/bookmarks/${enc(id)}/folders`),
    notifications: (cursor?: string) => read<CommunityPage<CommunityNotification> & { unreadCount?: number }>('/me/notifications' + queryString({ cursor })),
    preferences: () => read<CommunityPreferences>('/me/preferences'),
    feedback: () => read<CommunityPage<CommunityFeedback>>('/me/feedback'),
    receipt: (id: string) => read<CommunityMutation>(`/me/mutations/${enc(id)}`),
  };
}
export type CommunityClient = ReturnType<typeof createCommunityClient>;

export function communityError(error: unknown) {
  if (!(error instanceof OrafoApiError)) return '暂时连不上社区，请保留输入后重试。';
  if (error.code === 'community_realm_unverified') return '社区操作的数据服务尚未核对，请重新读取；原操作保留，没有发送新的操作。';
  if (error.code === 'community_operation_not_stored') return '原操作编号尚未安全保存或核对。输入已保留，没有发送新的操作。';
  if (error.status === 401) return '登录已失效，请重新登录后核对原操作。';
  if (error.status === 403) return error.message.startsWith('请先建立公开资料') ? '请先建立公开资料，再发布或参与评论。输入已保留。' : '当前账号没有这项权限，内容和输入已保留。';
  if (error.status === 404) return '内容暂不可用，可能已撤回或无法访问。';
  if (error.status === 409) return '内容已在另一处更新，请重新读取后再操作。';
  if (error.status === 429) return '操作太快了，请稍后再试。';
  if (error.status === 400 || error.status === 422) return '内容未通过检查，请检查填写的信息后再提交。';
  return '暂时连不上社区，请保留输入后重试。';
}

export type PendingCommunityMutation = { key: string; id: string; method: Method; path: string; body: Record<string, unknown>; phase: 'sending' | 'unknown' | 'missing'; message: string };
export type MutationStorage = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>;
const unknownError = (error: unknown) => !(error instanceof OrafoApiError) || error.status === 0 || error.status === 408 || error.status >= 500 || error.code === 'bad_response' || error.code === 'auth_scope_changed';
const validPendingMutation = (item: unknown): item is PendingCommunityMutation => {
  if (!item || typeof item !== 'object') return false;
  const value = item as PendingCommunityMutation;
  return typeof value.id === 'string' && /^[a-f\d]{8}-(?:[a-f\d]{4}-){3}[a-f\d]{12}$/i.test(value.id) && typeof value.key === 'string' && typeof value.path === 'string' && value.path.startsWith('/') && ['POST', 'PUT', 'PATCH', 'DELETE'].includes(value.method) && !!value.body && typeof value.body === 'object' && !Array.isArray(value.body) && value.body.clientMutationId === value.id;
};
const notStored = () => new OrafoApiError(0, { code: 'community_operation_not_stored', message: '原操作编号尚未安全保存或核对，没有发送新的操作。' });

/** One unresolved write per object; only explicit retries reuse the original ID and bytes. */
export class CommunityMutationQueue {
  private items: PendingCommunityMutation[] = [];
  private listeners = new Set<() => void>();
  private disposed = false;
  private storageKey: string;
  private storageReadable = true;
  private storedRaw: string | null = null;
  private realm: Pick<CacheScope, 'authorityId' | 'dataEpoch' | 'actorId'> | null = null;
  private legacyBlocked = false;
  private readonly legacyKey: string;
  notice = '';
  private files = new Map<string, File>();
  constructor(private client: CommunityClient, actor: string, private storage?: MutationStorage) {
    this.storageKey = '';
    this.legacyKey = `orafo:community:pending:v1:${actor}`;
    if (actor === 'anonymous') return;
    try {
      const realm = client.journalScope();
      if (realm.actorId !== actor) throw realmUnavailable();
      this.realm = { authorityId: realm.authorityId, dataEpoch: realm.dataEpoch, actorId: realm.actorId };
      this.storageKey = `orafo:community:pending:v2:${realm.authorityId}:${realm.dataEpoch}:${realm.actorId}`;
      if (!storage) throw notStored();
      const legacy = storage?.getItem(this.legacyKey);
      this.legacyBlocked = legacy != null && !/^\s*\[\s*\]\s*$/.test(legacy);
      if (this.legacyBlocked) this.notice = '有旧版待核对操作尚未绑定数据服务。原记录已保留，请回原环境人工核对；当前新操作暂停，没有迁移、认领或重新提交。';
      this.storedRaw = storage?.getItem(this.storageKey) ?? null;
      if (this.storedRaw === null) return;
      const envelope = JSON.parse(this.storedRaw);
      if (!envelope || envelope.version !== 2 || envelope.authorityId !== realm.authorityId || envelope.dataEpoch !== realm.dataEpoch || envelope.actorId !== actor || !Array.isArray(envelope.items)) throw notStored();
      const raw: unknown[] = envelope.items;
      if (!raw.every(validPendingMutation) || new Set(raw.map(item => item.id)).size !== raw.length || new Set(raw.map(item => item.key)).size !== raw.length) throw notStored();
      this.items = raw.map(item => ({ ...item, phase: 'unknown', message: '上次操作的结果尚未核实，请查询原回执。' }));
    } catch { this.storageReadable = false; this.notice = '原操作记录的数据服务或内容尚未核对。记录已保留，新操作暂停；请恢复原环境后重新读取。'; }
  }
  snapshot = () => this.items;
  subscribe = (listener: () => void) => { this.listeners.add(listener); return () => { this.listeners.delete(listener); }; };
  activate() { this.disposed = false; }
  dispose() { this.disposed = true; this.listeners.clear(); }
  private emit() { if (this.disposed) return; try { this.persist(this.items); } catch { /* Original durable identity remains; never clear an unverified slot. */ } this.listeners.forEach(listener => listener()); }
  private remove(id: string) { this.items = this.items.filter(item => item.id !== id); this.emit(); }
  private markUnknown(id: string) { this.items = this.items.map(old => old.id === id ? { ...old, phase: 'unknown', message: '结果尚未核实，请查询原回执，暂不重复提交。' } : old); this.emit(); }
  private assertRealm() {
    const realm = this.client.journalScope();
    if (!this.realm || realm.authorityId !== this.realm.authorityId || realm.dataEpoch !== this.realm.dataEpoch || realm.actorId !== this.realm.actorId) throw realmUnavailable();
  }
  private persist(items: PendingCommunityMutation[]) {
    this.assertRealm();
    if (!this.storage || !this.storageReadable) throw notStored();
    const raw = items.length ? JSON.stringify({ version: 2, ...this.realm, items }) : null;
    try {
      if (this.storage.getItem(this.storageKey) !== this.storedRaw) { this.storageReadable = false; throw notStored(); }
      if (raw === null) this.storage.removeItem(this.storageKey); else this.storage.setItem(this.storageKey, raw);
      if (this.storage.getItem(this.storageKey) !== raw) throw notStored();
      this.storedRaw = raw;
    } catch { this.notice = '原操作编号尚未安全保存或核对。记录保留，新操作暂停，请重新读取。'; throw notStored(); }
  }
  private storeBeforeSend(items: PendingCommunityMutation[]) {
    this.assertRealm();
    try {
      const legacy = this.storage?.getItem(this.legacyKey);
      if (legacy != null && !/^\s*\[\s*\]\s*$/.test(legacy)) this.legacyBlocked = true;
    } catch { throw notStored(); }
    if (this.legacyBlocked) throw notStored();
    this.persist(items);
  }
  private async send(item: PendingCommunityMutation): Promise<CommunityMutation> {
    this.items = this.items.map(old => old.id === item.id ? { ...old, phase: 'sending', message: '正在保存…' } : old);
    try {
      this.storeBeforeSend(this.items); this.listeners.forEach(listener => listener());
      let body: unknown = item.body;
      if (item.body.uploadDigest) {
        const file = this.files.get(item.id);
        if (!file) throw new Error('community_upload_file_required');
        const form = new FormData(); form.set('file', file); form.set('clientMutationId', item.id); body = form;
      } else if (item.path === '/media' && typeof item.body.assetId === 'string') {
        const form = new FormData(); form.set('assetId', item.body.assetId); form.set('clientMutationId', item.id); body = form;
      }
      const result = await this.client.request<CommunityMutation>(item.method, item.path, body); if (this.disposed) throw new Error('community_session_changed'); this.assertRealm();
      if (!result || result.mutationId !== item.id) throw new OrafoApiError(200, { code: 'bad_response', message: '操作回执身份不一致' });
      this.files.delete(item.id); this.remove(item.id); return result;
    }
    catch (error) { if (this.disposed) throw error; if (unknownError(error)) this.markUnknown(item.id); else this.remove(item.id); throw error; }
  }
  async run(key: string, method: Method, path: string, body: Record<string, unknown>) {
    if (this.disposed) throw new Error('community_session_changed');
    if (this.items.some(item => item.key === key)) throw new Error('community_mutation_pending');
    const id = globalThis.crypto.randomUUID();
    const item: PendingCommunityMutation = { key, id, method, path, body: structuredClone({ ...body, clientMutationId: id }), phase: 'sending', message: '正在保存…' };
    this.storeBeforeSend([...this.items, item]);
    this.items = [...this.items, item]; this.emit(); return this.send(item);
  }
  async upload(key: string, file: File) {
    if (this.items.some(item => item.key === key)) throw new Error('community_mutation_pending');
    const digest = [...new Uint8Array(await crypto.subtle.digest('SHA-256', await file.arrayBuffer()))].map(value => value.toString(16).padStart(2, '0')).join('');
    if (this.disposed) throw new Error('community_session_changed');
    const id = crypto.randomUUID();
    const item: PendingCommunityMutation = { key, id, method: 'POST', path: '/media', body: { clientMutationId: id, uploadDigest: digest, uploadName: file.name }, phase: 'sending', message: '正在上传…' };
    this.storeBeforeSend([...this.items, item]);
    this.files.set(id, file); this.items = [...this.items, item]; this.emit(); return this.send(item);
  }
  async attachFile(id: string, file: File) {
    const item = this.items.find(value => value.id === id); if (!item?.body.uploadDigest) return false;
    const digest = [...new Uint8Array(await crypto.subtle.digest('SHA-256', await file.arrayBuffer()))].map(value => value.toString(16).padStart(2, '0')).join('');
    if (digest !== item.body.uploadDigest || file.name !== item.body.uploadName) return false;
    this.files.set(id, file); return true;
  }
  async check(id: string) {
    const item = this.items.find(value => value.id === id); if (!item || this.disposed) return null;
    try { this.assertRealm(); const result = await this.client.receipt(id); if (this.disposed) return null; this.assertRealm(); if (!result || result.mutationId !== id) throw new OrafoApiError(200, { code: 'bad_response', message: '操作回执身份不一致' }); this.remove(id); return result; }
    catch (error) { if (this.disposed) return null; if (error instanceof OrafoApiError && error.status === 404) { this.items = this.items.map(old => old.id === id ? { ...old, phase: 'missing', message: '暂未找到原回执，可以用原身份和原内容重试。' } : old); this.emit(); return null; } if (unknownError(error)) this.markUnknown(id); throw error; }
  }
  retry(id: string) { const item = this.items.find(value => value.id === id); if (!item || item.phase !== 'missing' || this.disposed) throw new Error('community_retry_not_ready'); try { this.storeBeforeSend(this.items); } catch (error) { if (unknownError(error)) this.markUnknown(id); return Promise.reject(error); } return this.send(item); }
}
