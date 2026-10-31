/** Knowledge retrieve client + honest UI surface (RAG Track B Batch1).
 * Contract aligned with Track A POST /knowledge/retrieve.
 * Denied/unknown must never present as model_input success.
 */

import { OrafoApiError, type Http, api } from './http';

export const KNOWLEDGE_RETRIEVE_PURPOSE = 'model_input' as const;
export const KNOWLEDGE_RETRIEVE_ENGINE = 'local_keyword_standin' as const;
export const KNOWLEDGE_RETRIEVE_MATCH_STRATEGY = 'strpos_and_tsvector_simple' as const;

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
  /** Additive Track A Batch4 honesty: CJK strpos + tsvector('simple') ranking scaffold — not a segmenter/NLP engine. */
  matchStrategy?: string;
  query: string;
  purpose: string;
  hits: KnowledgeRetrieveHit[];
  matchedDocuments: number;
  deniedOrUnknownMatched: number;
  /** Additive: allowed lexical matches that failed chunk/index build. */
  indexFailedMatched?: number;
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
  | 'unavailable'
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
  noHit: '没有找到匹配的知识片段（含空库或词面未命中）。这是诚实无命中（no_hit），不是索引不可用（unavailable），不是检索失败，也不是向量检索。可换关键词，或先在上方导入并核验条目。',
  notWired: '暂时连不上检索服务。知识列表与导入仍可用；这不是检索成功，也未使用向量检索。',
  noPermission: '当前账户无权检索知识库。这不是检索成功，也不会把内容当作已允许的模型输入。',
  permissionUnavailable: '有条目词面匹配，但缺少当前有效的模型输入许可，正文未返回，也未当作允许输入。请在详情中核对许可后再检索。',
  unavailable: '有允许模型输入的词面匹配，但分块或索引构建失败（indexFailed / knowledge_unavailable）。这不是无命中（no_hit），正文未返回，也未当作检索成功。请核对条目内容完整性后再试。',
  loadError: '检索暂时没有完成。请核对网络后重试；不要把这次当作检索成功。',
  okPrefix: '找到可引用的知识片段',
  deniedPartial: '另有词面匹配条目因缺少模型输入许可未返回正文。',
  indexFailedPartial: '另有词面匹配且许可可用的条目因分块或索引构建失败未返回正文。',
  engineLabel: '关键词检索替身',
  engineId: 'local_keyword_standin',
  matchStrategyId: 'strpos_and_tsvector_simple',
  matchStrategyNote: '匹配方式 strpos_and_tsvector_simple：中文按子串匹配（strpos）；tsvector(simple) 仅作排序脚手架，不是分词或 NLP 引擎。',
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

/** Honest CJK matchStrategy note. Never present as a segmentation/NLP engine. */
export function knowledgeRetrieveMatchStrategyNote(matchStrategy?: string | null): string {
  const strategy = (matchStrategy || '').trim() || KNOWLEDGE_RETRIEVE_MATCH_STRATEGY;
  if (strategy === KNOWLEDGE_RETRIEVE_MATCH_STRATEGY || strategy === knowledgeRetrieveCopy.matchStrategyId) {
    return knowledgeRetrieveCopy.matchStrategyNote;
  }
  return `匹配方式 ${strategy}：按服务端声明展示；仍是关键词检索替身，不是分词或 NLP 引擎，也不是向量检索。`;
}

/** Honest note when allowed matches failed chunk/index build (no fake hits). */
export function knowledgeRetrieveIndexFailedNote(indexFailedMatched: number | undefined | null): string | null {
  const n = Number(indexFailedMatched ?? 0);
  if (!Number.isFinite(n) || n <= 0) return null;
  return knowledgeRetrieveCopy.indexFailedPartial + "（" + String(Math.floor(n)) + "）";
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
 * Align Track A tips 050c2b5e / 1dee7127 (x-orafo-knowledge-error-codes):
 * knowledge_permission_unavailable→403, knowledge_unavailable→400, not_implemented→404,
 * invalid_argument→400, forbidden→403, not_found→404, revision_conflict→409, unauthenticated→401.
 * Engine remains local_keyword_standin. 404 / network → labeled unreachable fallback only; never fake hits.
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
    if (error.code === 'knowledge_unavailable') {
      return {
        kind: 'unavailable',
        message: knowledgeRetrieveCopy.unavailable,
        showHits: false,
        showRetry: true,
        modelInputSucceeded: false,
      };
    }
    if ([401, 403].includes(error.status) || error.code === 'forbidden' || error.code === 'unauthorized' || error.code === 'unauthenticated') {
      return {
        kind: 'no-permission',
        message: knowledgeRetrieveCopy.noPermission,
        showHits: false,
        showRetry: false,
        modelInputSucceeded: false,
      };
    }
    if (error.status === 409 || error.code === 'revision_conflict' || error.code === 'conflict') {
      return {
        kind: 'load-error',
        message: knowledgeRetrieveCopy.loadError,
        showHits: false,
        showRetry: true,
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
    const indexFailed = Number(response.indexFailedMatched ?? 0);
    // Track A: empty hits + indexFailedMatched > 0 is knowledge_unavailable (not no_hit).
    // Client-side honesty if a 200 body still carries that count.
    if (Number.isFinite(indexFailed) && indexFailed > 0) {
      return {
        kind: 'unavailable',
        message: knowledgeRetrieveCopy.unavailable,
        showHits: false,
        showRetry: true,
        modelInputSucceeded: false,
      };
    }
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

/** Manage-face honesty for upload/list/delete against existing meme APIs (no invented endpoints).
 * Soft archive = PATCH /knowledge/memes/{id} status=archived (Track A Batch5 tip; real; clears retrieve chunks).
 * Curated text import = POST /knowledge/memes/import (still valid).
 * Dedicated POST /knowledge/upload and hard DELETE /knowledge/memes/{id} = not_implemented HTTP 404 — never fake success.
 */
export const knowledgeManageCopy = {
  listLoading: '正在读取知识库',
  listLoadError: '知识库暂时没有读出来',
  listLoadErrorDetail: '请重新读取；不要把这次当作列表已加载成功。',
  listNoPermission: '当前账户无权读取知识库列表',
  listNoPermissionDetail: '这不是列表已加载成功；请联系工作室管理员确认权限后再试。',
  emptyCorpusTitle: '知识库目前没有条目',
  emptyCorpusDetail: '这是空库，不是检索失败，也不是向量索引。空库不等于检索无命中（no_hit），也不等于索引不可用（unavailable）。可检查新梗、带来源导入，或先用下方常青机制写故事。',
  filteredEmptyTitle: '没有找到这个梗',
  filteredEmptyDetail: '试试人物类型或剧情机制。筛选结果为空不等于空库。',
  filteredStatusEmptyTitle: '这个状态下还没有记录',
  filteredStatusEmptyDetail: '切换筛选或导入有出处的条目。筛选结果为空不等于空库。',
  uploadCertainConflict: '记录已有更新，请关闭表单后重新打开再编辑。',
  uploadCertainForbidden: '当前账户不能修改知识库，请联系工作室管理员。',
  uploadCertainInvalid: '内容未保存，请核对字段限制、来源和有效期后重试。',
  uploadUncertain: '保存结果暂未确认。本次内容已保留，可核对记录或重试同一次保存。不要把这次当作导入成功。',
  uploadSessionBlocked: '浏览器暂时无法保留这次提交，尚未发送。请允许会话存储后重试。',
  uploadNotImplemented: '专用知识文件上传尚未实现（未实现）。请继续用带来源导入；不要把 404 或未接线当作上传成功。',
  deleteCertainForbidden: '当前账户不能归档知识记录，请联系工作室管理员。',
  deleteCertainConflict: '记录已有更新，归档未完成。请重新读取后再试。',
  deleteCertainInvalid: '归档未完成，请核对后再试。不要把这次当作已删除。',
  deleteUncertain: '归档结果暂未确认，列表保留原状态。可重新读取后再操作；不要把这次当作已删除。',
  deleteNotHard: '本页归档为软归档（PATCH status=archived），不是硬删除接口。',
  deleteNotImplemented: '硬删除尚未实现（待后端）。不要把 404 当作已删除成功；请改用软归档就绪后再操作。',
  softArchivePlaceholderButton: '归档这条记录（待后端）',
  softArchivePlaceholderNote: '软归档待后端就绪后再开放。本页不会假装归档成功，也不会把未接线或 404 当成已归档。',
  softArchiveWaiting: '待后端',
  emptyCorpusVsRetrieveDetail: '空库不等于检索无命中（no_hit），也不等于索引不可用（unavailable）。',
  detailEmptyPartsNote: '待补充项表示本条拆解尚未写全，不是检索无命中，也不是索引不可用。',
  archivedFilterEmptyTitle: '当前没有已归档记录',
  archivedFilterEmptyDetail: '已归档是管理视图，不等于空库，也不是检索无命中或索引不可用。默认/已核验列表与检索语料不展示已归档为可检索内容。',
} as const;

export type KnowledgeManageFailureKind = 'no-permission' | 'conflict' | 'invalid' | 'uncertain';

/** Map import/review upload failures. Certain 4xx never look like success; uncertain keep pending content. */
export function knowledgeUploadFailureMessage(error: unknown): { kind: KnowledgeManageFailureKind; message: string } {
  if (error instanceof OrafoApiError) {
    if ([401, 403].includes(error.status) || error.code === 'forbidden' || error.code === 'unauthorized' || error.code === 'unauthenticated') {
      return { kind: 'no-permission', message: knowledgeManageCopy.uploadCertainForbidden };
    }
    if (error.status === 409 || error.code === 'conflict' || error.code === 'revision_conflict') {
      return { kind: 'conflict', message: knowledgeManageCopy.uploadCertainConflict };
    }
    // Track A Batch5: POST /knowledge/upload → HTTP 404 code=not_implemented — never fake dedicated upload success.
    // Curated import (POST /knowledge/memes/import) keeps existing invalid mapping for ordinary 4xx.
    if (error.code === 'not_implemented') {
      return { kind: 'invalid', message: knowledgeManageCopy.uploadNotImplemented };
    }
    if ([400, 404, 413, 415, 422, 429].includes(error.status) || error.code === 'invalid_argument' || error.code === 'not_found' || error.code === 'http_404') {
      return { kind: 'invalid', message: knowledgeManageCopy.uploadCertainInvalid };
    }
  }
  return { kind: 'uncertain', message: knowledgeManageCopy.uploadUncertain };
}

/** Map archive (soft-delete) failures. Never claim hard-delete success or treat 404 as archived. */
export function knowledgeDeleteFailureMessage(error: unknown): { kind: KnowledgeManageFailureKind; message: string } {
  if (error instanceof OrafoApiError) {
    if ([401, 403].includes(error.status) || error.code === 'forbidden' || error.code === 'unauthorized' || error.code === 'unauthenticated') {
      return { kind: 'no-permission', message: knowledgeManageCopy.deleteCertainForbidden };
    }
    if (error.status === 409 || error.code === 'conflict' || error.code === 'revision_conflict') {
      return { kind: 'conflict', message: knowledgeManageCopy.deleteCertainConflict };
    }
    if (error.code === 'not_implemented' || error.status === 404 || error.code === 'not_found' || error.code === 'http_404') {
      return { kind: 'invalid', message: knowledgeManageCopy.deleteNotImplemented };
    }
    if ([400, 413, 415, 422, 429].includes(error.status) || error.code === 'invalid_argument') {
      return { kind: 'invalid', message: knowledgeManageCopy.deleteCertainInvalid };
    }
  }
  return { kind: 'uncertain', message: knowledgeManageCopy.deleteUncertain };
}

/**
 * Soft-archive UI gate for Track B.
 * Wired to Track A tips 050c2b5e (PATCH status=archived soft archive) + 1dee7127 (archived excluded from default/verified list + retrieve corpus; error-code table).
 * DELETE /knowledge/memes/{id} and POST /knowledge/upload remain not_implemented (HTTP 404) — never fake success.
 * Mode 'placeholder' retained only as a test/fallback path; default is 'wired'.
 */
export type KnowledgeSoftArchiveUiMode = 'placeholder' | 'wired';
export const KNOWLEDGE_SOFT_ARCHIVE_UI_MODE: KnowledgeSoftArchiveUiMode = 'wired';

export function knowledgeSoftArchiveSurface(mode: KnowledgeSoftArchiveUiMode = KNOWLEDGE_SOFT_ARCHIVE_UI_MODE): {
  mode: KnowledgeSoftArchiveUiMode;
  canSubmit: boolean;
  buttonLabel: string;
  note: string;
  waitingLabel: string;
} {
  if (mode === 'wired') {
    return {
      mode,
      canSubmit: true,
      buttonLabel: '归档这条记录',
      note: knowledgeManageCopy.deleteNotHard,
      waitingLabel: '',
    };
  }
  return {
    mode: 'placeholder',
    canSubmit: false,
    buttonLabel: knowledgeManageCopy.softArchivePlaceholderButton,
    note: knowledgeManageCopy.softArchivePlaceholderNote,
    waitingLabel: knowledgeManageCopy.softArchiveWaiting,
  };
}

/** Distinguish empty-corpus list vs retrieve no_hit vs unavailable for detail/list honesty. */
export function knowledgeCorpusEmptyHonesty(kind: 'empty-corpus' | 'no_hit' | 'unavailable'): { label: string; detail: string } {
  if (kind === 'no_hit') {
    return { label: '检索无命中', detail: knowledgeRetrieveCopy.noHit };
  }
  if (kind === 'unavailable') {
    return { label: '索引不可用', detail: knowledgeRetrieveCopy.unavailable };
  }
  return { label: '空库', detail: knowledgeManageCopy.emptyCorpusDetail };
}

/** Library list surface for empty / error honesty (existing meme list). */
export type KnowledgeLibraryListSurfaceKind = 'loading' | 'load-error' | 'no-permission' | 'empty' | 'filtered-empty' | 'ready';

export function knowledgeLibraryListSurface(input: {
  loadState: 'loading' | 'ready' | 'error' | 'no-permission';
  hasData: boolean;
  visibleCount: number;
  query: string;
  filterAll: boolean;
  /** When true, empty list is archived manage-view — not ordinary empty corpus / not retrieve no_hit. */
  filterArchived?: boolean;
  error?: unknown | null;
}): { kind: KnowledgeLibraryListSurfaceKind; title: string; detail: string } {
  if (input.loadState === 'loading' && !input.hasData) {
    return { kind: 'loading', title: knowledgeManageCopy.listLoading, detail: '' };
  }
  if (input.loadState === 'no-permission' || (input.loadState === 'error' && input.error instanceof OrafoApiError && ([401, 403].includes(input.error.status) || input.error.code === 'forbidden' || input.error.code === 'unauthorized' || input.error.code === 'unauthenticated'))) {
    return { kind: 'no-permission', title: knowledgeManageCopy.listNoPermission, detail: knowledgeManageCopy.listNoPermissionDetail };
  }
  if (input.loadState === 'error') {
    return { kind: 'load-error', title: knowledgeManageCopy.listLoadError, detail: knowledgeManageCopy.listLoadErrorDetail };
  }
  if (input.visibleCount === 0) {
    if (input.query.trim()) {
      return { kind: 'filtered-empty', title: knowledgeManageCopy.filteredEmptyTitle, detail: knowledgeManageCopy.filteredEmptyDetail };
    }
    if (input.filterArchived) {
      return { kind: 'filtered-empty', title: knowledgeManageCopy.archivedFilterEmptyTitle, detail: knowledgeManageCopy.archivedFilterEmptyDetail };
    }
    if (input.filterAll) {
      return { kind: 'empty', title: knowledgeManageCopy.emptyCorpusTitle, detail: knowledgeManageCopy.emptyCorpusDetail };
    }
    return { kind: 'filtered-empty', title: knowledgeManageCopy.filteredStatusEmptyTitle, detail: knowledgeManageCopy.filteredStatusEmptyDetail };
  }
  return { kind: 'ready', title: '', detail: '' };
}

/** Honest empty/unimplemented note for Track A Batch5 stubs (hard DELETE / dedicated upload). */
export function knowledgeUnimplementedManageNote(kind: 'hard-delete' | 'dedicated-upload'): string {
  if (kind === 'hard-delete') return knowledgeManageCopy.deleteNotImplemented;
  return knowledgeManageCopy.uploadNotImplemented;
}
