/** Knowledge retrieve client + honest UI surface (RAG Track B Batch1).
 * Contract aligned with Track A POST /knowledge/retrieve.
 * Denied/unknown must never present as model_input success.
 */

import { OrafoApiError, type Http, api } from './http';

export const KNOWLEDGE_RETRIEVE_PURPOSE = 'model_input' as const;
export const KNOWLEDGE_RETRIEVE_ENGINE = 'local_keyword_standin' as const;

export type KnowledgeRetrieveRequest = {
  query: string;
  purpose?: typeof KNOWLEDGE_RETRIEVE_PURPOSE;
  limit?: number;
};

export type KnowledgeReference = {
  knowledgeId: string;
  revision: number;
  documentDigest: string;
  permissionRevision: number;
  permissionDigest: string;
};

export type KnowledgeRetrieveHit = {
  chunkId: string;
  field: string;
  text: string;
  score: number;
  reference: KnowledgeReference;
};

export type KnowledgeRetrieveResponse = {
  status: 'ok' | 'no_hit';
  engine: string;
  query: string;
  purpose: string;
  hits: KnowledgeRetrieveHit[];
  matchedDocuments: number;
  deniedOrUnknownMatched: number;
};

export type KnowledgeRetrieveSurfaceKind =
  | 'idle'
  | 'loading'
  | 'ok'
  | 'no-hit'
  | 'empty-query'
  | 'not-wired'
  | 'no-permission'
  | 'permission-unavailable'
  | 'load-error';

export type KnowledgeRetrieveSurface = {
  kind: KnowledgeRetrieveSurfaceKind;
  /** User-visible Chinese copy. Never mentions tip/worktree/SHA/agent names. */
  message: string;
  showHits: boolean;
  showRetry: boolean;
  /** True only when hits came from a successful allowed retrieve. */
  modelInputSucceeded: boolean;
};

export const knowledgeRetrieveCopy = {
  idle: '输入问题后用关键词检索替身查找已核验且允许模型输入的知识片段（不是向量检索）。',
  loading: '正在检索知识库…',
  emptyQuery: '请先输入检索内容（最多 200 字）。',
  noHit: '没有找到匹配的知识片段。可换关键词，或先在上方导入并核验条目。',
  notWired: '暂时连不上检索服务。知识列表与导入仍可用；这不是检索成功，也未使用向量检索。',
  noPermission: '当前账户无权检索知识库。这不是检索成功，也不会把内容当作已允许的模型输入。',
  permissionUnavailable: '有条目词面匹配，但缺少当前有效的模型输入许可，正文未返回，也未当作允许输入。请在详情中核对许可后再检索。',
  loadError: '检索暂时没有完成。请核对网络后重试；不要把这次当作检索成功。',
  okPrefix: '找到可引用的知识片段',
  deniedPartial: '另有词面匹配条目因缺少模型输入许可未返回正文。',
  engineLabel: '关键词检索替身',
  engineId: 'local_keyword_standin',
  /** Honest: UI does not offer a purpose switch; retrieve always uses model_input. */
  purposeFixedNote: '当前仅按模型输入用途检索；本页不提供其他用途切换。',
} as const;

/** User-facing engine label. Never call this 向量 RAG. */
export function knowledgeRetrieveEngineLabel(engine = KNOWLEDGE_RETRIEVE_ENGINE): string {
  if (engine === KNOWLEDGE_RETRIEVE_ENGINE || engine === knowledgeRetrieveCopy.engineId) {
    return `${knowledgeRetrieveCopy.engineLabel}（${KNOWLEDGE_RETRIEVE_ENGINE}）`;
  }
  return `${knowledgeRetrieveCopy.engineLabel}（${engine}）`;
}


/** Honest note when allowed hits exist but some matches were denied (no body shown). */
export function knowledgeRetrieveDeniedNote(deniedOrUnknownMatched: number | undefined | null): string | null {
  const n = Number(deniedOrUnknownMatched ?? 0);
  if (!Number.isFinite(n) || n <= 0) return null;
  return knowledgeRetrieveCopy.deniedPartial + "（" + String(Math.floor(n)) + "）";
}

export function normalizeRetrieveQuery(query: string): string {
  return query.trim().replace(/\s+/g, ' ');
}

export function validateRetrieveQuery(query: string): string | null {
  const q = normalizeRetrieveQuery(query);
  if (!q) return knowledgeRetrieveCopy.emptyQuery;
  if (Array.from(q).length > 200) return '检索内容最多 200 字。';
  return null;
}

/** Map HTTP / API failures into an honest retrieve surface.
 * Track A Batch2: knowledge_permission_unavailable is HTTP 403; invalid_argument stays 400;
 * engine remains local_keyword_standin. 404 / network → labeled unreachable fallback only (not a mock primary path).
 */
export function knowledgeRetrieveErrorSurface(error: unknown): KnowledgeRetrieveSurface {
  if (error instanceof OrafoApiError) {
    if (error.status === 404 || error.code === 'not_found' || error.code === 'http_404') {
      return {
        kind: 'not-wired',
        message: knowledgeRetrieveCopy.notWired,
        showHits: false,
        showRetry: true,
        modelInputSucceeded: false,
      };
    }
    if (error.code === 'knowledge_permission_unavailable') {
      return {
        kind: 'permission-unavailable',
        message: knowledgeRetrieveCopy.permissionUnavailable,
        showHits: false,
        showRetry: false,
        modelInputSucceeded: false,
      };
    }
    if ([401, 403].includes(error.status) || error.code === 'forbidden' || error.code === 'unauthorized') {
      return {
        kind: 'no-permission',
        message: knowledgeRetrieveCopy.noPermission,
        showHits: false,
        showRetry: false,
        modelInputSucceeded: false,
      };
    }
    if (error.status === 400 || error.code === 'invalid_argument') {
      return {
        kind: 'empty-query',
        message: error.message?.trim() || knowledgeRetrieveCopy.emptyQuery,
        showHits: false,
        showRetry: false,
        modelInputSucceeded: false,
      };
    }
  }
  return {
    kind: 'load-error',
    message: knowledgeRetrieveCopy.loadError,
    showHits: false,
    showRetry: true,
    modelInputSucceeded: false,
  };
}

export function knowledgeRetrieveSurface(input: {
  query: string;
  loading: boolean;
  response: KnowledgeRetrieveResponse | null;
  error: unknown | null;
  submitted: boolean;
}): KnowledgeRetrieveSurface {
  if (!input.submitted) {
    return {
      kind: 'idle',
      message: knowledgeRetrieveCopy.idle,
      showHits: false,
      showRetry: false,
      modelInputSucceeded: false,
    };
  }
  const validation = validateRetrieveQuery(input.query);
  if (validation) {
    return {
      kind: 'empty-query',
      message: validation,
      showHits: false,
      showRetry: false,
      modelInputSucceeded: false,
    };
  }
  if (input.loading) {
    return {
      kind: 'loading',
      message: knowledgeRetrieveCopy.loading,
      showHits: false,
      showRetry: false,
      modelInputSucceeded: false,
    };
  }
  if (input.error != null) {
    return knowledgeRetrieveErrorSurface(input.error);
  }
  const response = input.response;
  if (!response) {
    return {
      kind: 'load-error',
      message: knowledgeRetrieveCopy.loadError,
      showHits: false,
      showRetry: true,
      modelInputSucceeded: false,
    };
  }
  if (response.status === 'no_hit' || response.hits.length === 0) {
    return {
      kind: 'no-hit',
      message: knowledgeRetrieveCopy.noHit,
      showHits: false,
      showRetry: false,
      modelInputSucceeded: false,
    };
  }
  return {
    kind: 'ok',
    message: `${knowledgeRetrieveCopy.okPrefix}（${response.hits.length}）· ${knowledgeRetrieveEngineLabel(response.engine)}`,
    showHits: true,
    showRetry: false,
    modelInputSucceeded: true,
  };
}

export function createKnowledgeRetrieveClient(http: Http = api) {
  return {
    retrieve: (request: KnowledgeRetrieveRequest) => {
      const query = normalizeRetrieveQuery(request.query);
      const body: KnowledgeRetrieveRequest = {
        query,
        purpose: request.purpose ?? KNOWLEDGE_RETRIEVE_PURPOSE,
      };
      if (request.limit != null) body.limit = request.limit;
      return http.request<KnowledgeRetrieveResponse>('POST', '/knowledge/retrieve', body);
    },
  };
}

export const knowledgeRetrieve = createKnowledgeRetrieveClient();

/** Library list surface for empty / error honesty (existing meme list). */
export type KnowledgeLibraryListSurfaceKind = 'loading' | 'load-error' | 'empty' | 'filtered-empty' | 'ready';

export function knowledgeLibraryListSurface(input: {
  loadState: 'loading' | 'ready' | 'error';
  hasData: boolean;
  visibleCount: number;
  query: string;
  filterAll: boolean;
}): { kind: KnowledgeLibraryListSurfaceKind; title: string; detail: string } {
  if (input.loadState === 'loading' && !input.hasData) {
    return { kind: 'loading', title: '正在读取知识库', detail: '' };
  }
  if (input.loadState === 'error') {
    return { kind: 'load-error', title: '知识库暂时没有读出来', detail: '请重新读取；不要把这次当作列表已加载成功。' };
  }
  if (input.visibleCount === 0) {
    if (input.query.trim()) {
      return { kind: 'filtered-empty', title: '没有找到这个梗', detail: '试试人物类型或剧情机制。' };
    }
    if (input.filterAll) {
      return { kind: 'empty', title: '先把有出处的灵感放进来', detail: '可以检查新梗、带来源导入，也可以先用下面的常青机制写故事。' };
    }
    return { kind: 'filtered-empty', title: '这个状态下还没有记录', detail: '切换筛选或导入有出处的条目。' };
  }
  return { kind: 'ready', title: '', detail: '' };
}
