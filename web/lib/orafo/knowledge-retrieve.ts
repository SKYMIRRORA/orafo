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
  | 'invalid'
  | 'not-wired'
  | 'no-permission'
  | 'permission-unavailable'
  | 'unavailable'
  | 'load-error'
  | 'stale';

/** Signed-out versus workspace denial. The shared no-permission sentence stays; this only names which one. */
export type KnowledgeAuthBranch = 'unauthenticated' | 'forbidden';

export type KnowledgeRetrieveSurface = {
  kind: KnowledgeRetrieveSurfaceKind;
  /** User-visible Chinese copy. Never mentions tip/worktree/SHA/agent names. */
  message: string;
  showHits: boolean;
  showRetry: boolean;
  /** True only when hits came from a successful allowed retrieve. */
  modelInputSucceeded: boolean;
  /** Set only for the shared no-permission kind, so 未登录 and 无权 stay distinct without rewriting that sentence. */
  authBranch?: KnowledgeAuthBranch;
};

export const knowledgeRetrieveCopy = {
  idle: '输入问题后用关键词检索替身查找已核验且允许模型输入的知识片段（不是向量检索）。',
  loading: '正在检索知识库…',
  emptyQuery: '请先输入检索内容。这一步还停在本页，尚未发出检索；空白输入不表示服务端拒绝了这次请求。空库和词面未命中会另显示为无命中。',
  noHit: '没有找到匹配的知识片段（含空库、空白查询、仅分隔符或词面未命中）。这是诚实无命中（no_hit），不是索引不可用（unavailable），不是检索失败，不是参数错误，也不是向量检索。字面特殊符号未命中同样是无命中。可换关键词，或先在上方导入并核验条目。',
  notWired: '暂时连不上检索服务。知识列表与导入仍可用；这不是检索成功，也未使用向量检索。',
  noPermission: '当前账户无权检索知识库（含未登录或跨工作室隔离禁止）。这不是检索成功，也不是空库或无命中（no_hit），不是词面匹配但缺少模型输入许可，也不是索引不可用。不会把其他库内容或其他无权内容当作已允许的模型输入。',
  permissionUnavailable: '有条目词面匹配，但缺少当前有效的模型输入许可，正文未返回，也未当作允许输入。这不是无命中（no_hit），也不是未登录或工作室无权。请在详情中核对许可后再检索。',
  unavailable: '有允许模型输入的词面匹配，但分块或索引构建失败（indexFailed / knowledge_unavailable）。这不是无命中（no_hit），不是参数错误，也不是未登录或无权。正文未返回，也未当作检索成功。请核对条目内容完整性后再试。',
  invalid: '检索条件不符合要求（用途须为模型输入、条数须在 1 到 20、正文最多 200 字）。这是参数错误，不是无命中（no_hit），不是索引不可用（unavailable），不是未登录或无权，也不是尚未填写的空白输入。',
  loadError: '检索暂时没有完成。请核对网络后重试；不要把这次当作检索成功。',
  stale: '检索问题已改，上一批结果不能当作这次的命中、无命中或失败。请重新检索。',
  unauthenticatedBranch: '这次是未登录。请先登录后再检索。',
  forbiddenBranch: '这次是无权或工作室隔离禁止，不是未登录。',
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

/** Local shape only. Blank is not a server invalid_argument; overlong matches that 400. */
export function classifyRetrieveQuery(query: string): 'empty' | 'overlong' | null {
  const q = normalizeRetrieveQuery(query);
  if (!q) return 'empty';
  if (Array.from(q).length > 200) return 'overlong';
  return null;
}

export function validateRetrieveQuery(query: string): string | null {
  const issue = classifyRetrieveQuery(query);
  if (issue === 'empty') return knowledgeRetrieveCopy.emptyQuery;
  if (issue === 'overlong') return knowledgeRetrieveCopy.invalid;
  return null;
}

function retrieveQueryIssueSurface(query: string): KnowledgeRetrieveSurface | null {
  const issue = classifyRetrieveQuery(query);
  if (issue === 'empty') {
    return {
      kind: 'empty-query',
      message: knowledgeRetrieveCopy.emptyQuery,
      showHits: false,
      showRetry: false,
      modelInputSucceeded: false,
    };
  }
  if (issue === 'overlong') {
    return {
      kind: 'invalid',
      message: knowledgeRetrieveCopy.invalid,
      showHits: false,
      showRetry: false,
      modelInputSucceeded: false,
    };
  }
  return null;
}

/** Wire outcome painted on the retrieve status node. Blank input is client_empty, not invalid_argument. */
export function knowledgeRetrieveContractAttr(kind: KnowledgeRetrieveSurfaceKind): string {
  switch (kind) {
    case 'no-hit': return 'no_hit';
    case 'unavailable': return 'knowledge_unavailable';
    case 'invalid': return 'invalid_argument';
    case 'empty-query': return 'client_empty';
    case 'permission-unavailable': return 'knowledge_permission_unavailable';
    case 'no-permission': return 'unauthenticated_or_forbidden';
    case 'ok': return 'ok';
    case 'idle': return 'idle';
    case 'loading': return 'loading';
    case 'not-wired': return 'not_wired';
    case 'load-error': return 'load_error';
    case 'stale': return 'client_stale';
    default: return kind;
  }
}

/** 401 signed-out versus 403/isolation denial. Model-input permission stays on its own retrieve kind. */
export function knowledgeAuthBranch(error: unknown): KnowledgeAuthBranch | null {
  if (!(error instanceof OrafoApiError)) return null;
  if (error.code === 'knowledge_permission_unavailable') return null;
  if (error.code === 'unauthenticated' || error.code === 'unauthorized') return 'unauthenticated';
  if (error.code === 'forbidden' || error.code === 'auth_scope_changed') return 'forbidden';
  if (error.status === 401) return 'unauthenticated';
  if (error.status === 403) return 'forbidden';
  return null;
}

/** Map HTTP / API failures into an honest retrieve surface.
 * Batch19: empty/whitespace/separator-only/metachar no-match/empty corpus is HTTP 200 status=no_hit, not invalid_argument.
 * invalid_argument (400) is bad purpose, bad limit, overlong, or malformed JSON — never the blank-input hint.
 * knowledge_permission_unavailable→403, knowledge_unavailable→400, not_implemented→404,
 * forbidden→403, not_found→404, revision_conflict→409, unauthenticated→401.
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
    if ([401, 403].includes(error.status) || error.code === 'forbidden' || error.code === 'unauthorized' || error.code === 'unauthenticated' || error.code === 'auth_scope_changed') {
      const authBranch = knowledgeAuthBranch(error);
      return {
        kind: 'no-permission',
        message: knowledgeRetrieveCopy.noPermission,
        showHits: false,
        showRetry: false,
        modelInputSucceeded: false,
        ...(authBranch ? { authBranch } : {}),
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
        kind: 'invalid',
        message: knowledgeRetrieveCopy.invalid,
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
  /** False only when the caller still holds a settled body for a different question. Omitted means the body belongs to this query. */
  responseCurrent?: boolean;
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
  const localIssue = retrieveQueryIssueSurface(input.query);
  if (input.loading) {
    if (localIssue) return localIssue;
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
  const settled = !!response && (response.status === 'ok' || response.status === 'no_hit') && Array.isArray(response.hits);
  // A settled body for another question is not this search's hit, miss, or failure.
  // Unrecognized envelopes stay on the existing read-failure path.
  if (input.responseCurrent === false && settled) {
    if (localIssue) return localIssue;
    return {
      kind: 'stale',
      message: knowledgeRetrieveCopy.stale,
      showHits: false,
      showRetry: true,
      modelInputSucceeded: false,
    };
  }
  // HTTP 200 alone does not establish a retrieve outcome. Untyped wire bodies
  // must declare a known status and an actual hit array before any success/no-hit copy.
  if (!response || (response.status !== 'ok' && response.status !== 'no_hit') || !Array.isArray(response.hits)) {
    if (!response && localIssue) return localIssue;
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

/** Manage-face honesty for upload/list/delete/libraries/reindex/chunks/restore against Track A meme APIs.
 * Soft archive = PATCH /knowledge/memes/{id} status=archived (Track A Batch5/17; real; clears retrieve chunks). Soft-archive ≠ hard DELETE.
 * Restore / un-archive = same PATCH status=verified|candidate (Track A Batch17 CLEAR tip 195e04201 / substantive 09b6c211d); clears permission+chunks; never fake reindex/queue/grant revive.
 * Curated text import = POST /knowledge/memes/import (still valid).
 * Dedicated POST /knowledge/upload, hard DELETE /knowledge/memes/{id}, and GET /knowledge/libraries
 * = not_implemented HTTP 404 (Track A Batch12 CLEAR) — client kind not-implemented; never fake success / multi-lib grants.
 * POST /knowledge/memes/{id}/reindex = not_implemented HTTP 404 (Track A Batch14 CLEAR) — never fake 202 queue/success.
 * GET /knowledge/memes/{id}/chunks = not_implemented HTTP 404 (Track A Batch15 CLEAR) — never invent chunk rows or fake pagination.
 */
export const knowledgeManageCopy = {
  listLoading: '正在读取知识库',
  listLoadError: '知识库暂时没有读出来',
  listLoadErrorDetail: '请重新读取；不要把这次当作列表已加载成功。',
  listNoPermission: '当前账户无权读取知识库列表',
  listNoPermissionDetail: '这不是列表已加载成功，也不是空库。无权或跨工作室隔离禁止（forbidden）不等于空库，也不等于检索无命中（no_hit）。请联系工作室管理员确认权限后再试。',
  emptyCorpusTitle: '知识库目前没有条目',
  emptyCorpusDetail: '这是空库，不是检索失败，也不是向量索引。空库不等于检索无命中（no_hit），也不等于索引不可用（unavailable）。可检查新梗、带来源导入，或先用下方常青机制写故事。',
  filteredEmptyTitle: '没有找到这个梗',
  filteredEmptyDetail: '试试人物类型或剧情机制。筛选结果为空不等于空库。',
  filteredStatusEmptyTitle: '这个状态下还没有记录',
  filteredStatusEmptyDetail: '切换筛选或导入有出处的条目。筛选结果为空不等于空库。',
  clientFilterEmptyTitle: '当前来源或日期下没有记录',
  clientFilterEmptyDetail: '来源或日期筛选为空不等于空库，也不是检索无命中。',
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
  deleteNotImplemented: '硬删除尚未实现（not_implemented，待后端）。不要把 404 当作已删除成功。已接线的软归档走 PATCH status=archived，与这条硬删除分开。',
  softArchivePlaceholderButton: '归档这条记录（待后端）',
  softArchivePlaceholderNote: '软归档待后端就绪后再开放。本页不会假装归档成功，也不会把未接线或 404 当成已归档。',
  softArchiveWaiting: '待后端',
  emptyCorpusVsRetrieveDetail: '空库不等于检索无命中（no_hit），也不等于索引不可用（unavailable）。',
  isolationForbiddenVsEmptyVsNoHit: '无权或跨工作室隔离禁止（forbidden）不等于空库，也不等于检索无命中（no_hit）。不要把其他库内容当作本库已加载或已命中。',
  detailEmptyPartsNote: '待补充项表示本条拆解尚未写全，不是检索无命中，也不是索引不可用。',
  archivedFilterEmptyTitle: '当前没有已归档记录',
  archivedFilterEmptyDetail: '已归档是管理视图，不等于空库，也不是检索无命中或索引不可用。默认/已核验列表与检索语料不展示已归档为可检索内容。',
  discoveryEntryNote: '入口在发现 › 创作资源 › 知识库。侧栏不再常驻「创作知识库」；直接打开 #knowledge 仍可用，空态/错误/无权限提示不变。',
  // Batch17: detail load failure ≠ empty corpus; rename/edit failure ≠ fake success
  detailLoading: '正在读取条目详情',
  detailLoadError: '条目详情暂时没有读出来',
  detailLoadErrorDetail: '这不是空库，也不是列表筛选为空。请重试打开原条目；不要把详情读取失败当作知识库没有内容。',
  detailNoPermission: '当前账户无权读取该条目详情',
  detailNoPermissionDetail: '这不是空库，也不是详情已加载成功，也不等于检索无命中（no_hit）。无权或跨工作室隔离禁止（forbidden）时不要把其他库内容当作本库可见。请联系工作室管理员确认权限后再试。',
  detailMissing: '当前找不到这条原条目详情',
  detailMissingDetail: '详情未打开，不等于空库，也不等于检索无命中或索引不可用。可切换筛选、重新读取列表，或确认该条目是否已归档/删除。',
  renameCertainForbidden: '当前账户不能修改或重命名知识记录，请联系工作室管理员。',
  renameCertainConflict: '记录已有更新，重命名或保存未完成。请关闭表单后重新打开再编辑。',
  renameCertainInvalid: '重命名或保存未完成，请核对字段后重试。不要把这次当作已保存成功。',
  renameUncertain: '重命名或保存结果暂未确认。本次内容已保留，可核对记录或重试。不要把这次当作已保存成功。',
  // Batch21: soft-archive failure / stub ops must not fake-remove rows from list/catalog
  softArchiveFailedListRetained: '软归档未完成，列表与目录保持原状。不要把这次当作已归档成功，也不要假消失。',
  // List refresh after a confirmed write is its own sentence. A blank notice must not stand in for success or for failure.
  softArchiveListRefreshUncertain: '软归档已成功，但列表刷新暂未确认。不要把列表未刷新当作归档失败。行仍留在管理记录里。',
  reviewListRefreshUncertain: '核验状态已更新，但列表刷新暂未确认。不要把列表未刷新当作核验失败。',
  mutationListRefreshUncertain: '操作已成功，但列表刷新暂未确认。不要把列表未刷新当作操作失败。',
  importSaved: '内容已保存。条目已写入知识库；专用文件上传仍未接线。',
  importListRefreshUncertain: '内容已保存，但列表刷新暂未确认。不要把列表未刷新当作保存失败。',
  // Batch31: Track A Batch17 CLEAR — restore/un-archive via PATCH status=verified|candidate; ≠ hard DELETE; ≠ fake reindex
  softArchiveSuccessNote: '软归档已成功（PATCH status=archived）。行仍保留为管理记录，不是硬删除成功；检索语料与默认列表不再把它当作可检索内容。',
  restoreButtonLabel: '恢复为待核验',
  restoreNote: '恢复走软归档反操作（PATCH status=candidate），不是硬删除撤销，也不会假触发重新入库或假恢复 model_input 许可。分块保持已清除；需重新授权后才可检索。',
  restoreListRefreshUncertain: '恢复已成功，但列表刷新暂未确认。详情已更新为待核验；可重新读取列表。不要把列表未刷新当作恢复失败，也不要把这次当作已重新入库。',
  restoreFailedListRetained: '恢复未完成，列表与目录保持原状。不要把这次当作已恢复成功，也不要假消失或假触发重新入库。',
  restoreNoPermission: '当前账户无权恢复该归档记录（401/403）。这不是 empty，也不是 not-implemented，也不等于恢复已成功。',
  restoreConflict: '记录已有更新，恢复未完成。请重新读取后再试。不要把这次当作已恢复或已重新入库。',
  restoreInvalid: '恢复未完成，请核对后再试。不要把这次当作已恢复成功，也不要假触发重新入库。',
  restoreUncertain: '恢复结果暂未确认，列表保留原状态。可重新读取后再操作；不要把这次当作已恢复或已重新入库成功。',
  restoreEmptyVsErrorNote: '空的已归档管理视图不等于恢复失败，也不等于无权（401/403）或 not-implemented。',
  restoreNoFakeReindexNote: '恢复成功不等于假触发重新入库（POST …/reindex 仍为 not_implemented），也不等于 model_input 许可已恢复或分块已重建。',
  // Batch25: document ingest/index status honesty (pending ? failed ? ready ? unknown; no dedicated chunk-status API)
  indexStatusPending: '入库/索引待确认',
  indexStatusFailed: '入库/索引失败',
  indexStatusReady: '可检索（已入库）',
  indexStatusUnknown: '入库/索引状态未知',
  indexStatusPendingNote: '导入意图未确认，或许可操作结果待核对。pending 不等于已入库成功（ready），也不要把未确认当作可检索。',
  indexStatusFailedNote: '分块或索引构建失败（indexFailed / knowledge_unavailable）。failed 不是 ready，也不要把失败隐藏成可检索成功。',
  indexStatusReadyNote: 'Track A GET /knowledge/memes/{id}/index-status 返回 ready：durable 关键词分块已入库（chunkCount>0）。这不是向量 RAG；ready 不等于模型输入许可字段 alone。',
  indexStatusUnknownNote: 'Track A index-status 为 unknown，或尚未读到 API 证据（例如未授权、已撤回、无许可、或陈旧分块）。unknown 不得显示成 ready；也不要把 index-status 读取失败（401/403/网络）假扮成 unknown 入库态本身。',
  stubManageListUnchanged: '硬删除或专用上传尚未实现。列表与目录保持原状；不要假消失，也不要把未实现当作已删除或已上传成功。',
  // Batch28: bind Track A Batch13 GET /knowledge/memes/{id}/index-status (ready|failed|unknown; pending never emitted)
  indexStatusApiLoadingNote: '正在读取 Track A 入库/索引状态。读取中不等于 pending 队列，也不要轮询假异步入库。',
  indexStatusFetchNoPermission: '当前账户无权读取该条目入库/索引状态（401/403）。这不是 empty 列表，也不是 index unknown/failed 本体，也不等于 not-implemented。',
  indexStatusFetchNotImplemented: '入库/索引状态接口返回 not_implemented。这不是 empty，也不是 index unknown/failed；不要假轮询队列或假 pending。',
  indexStatusFetchMissing: '找不到该条目的入库/索引状态（404 not_found）。这不是 empty 列表，也不是 index failed；不要当作已入库 ready。',
  indexStatusFetchLoadError: '入库/索引状态暂时没有读出来（网络或其他错误）。这不是 empty，也不是 index unknown/failed 本体；请重试，不要假 pending 轮询。',
  indexStatusFetchInvalid: '入库/索引状态请求无效。这不是 empty，也不要把错误当成 ready 或 failed 入库结论。',
  indexStatusBoundPendingNote: '客户端导入意图或许可操作待确认（client-owned pending）。Track A index-status API 永不发出 pending，也无异步入库队列可轮询。pending ≠ ready ≠ failed ≠ unknown。',
  // Batch32: management surface — backend index-status is ready|failed|unknown only. pending is not a backend state.
  // Index failure ≠ empty library ≠ list load-error ≠ 401/403.
  indexStatusFetchNoPermissionLabel: '无权读取入库状态',
  indexStatusFetchNotImplementedLabel: '入库状态接口未实现',
  indexStatusFetchMissingLabel: '找不到这条入库状态',
  indexStatusFetchLoadErrorLabel: '入库状态暂时没有读出来',
  indexStatusFetchInvalidLabel: '入库状态请求无效',
  indexStatusVsEmptyLibrary: '空库不等于某条文档入库失败（failed），也不等于列表读取失败或无权（401/403）。后端入库状态只有 ready、failed、unknown；pending 不是后端状态。',
  indexStatusVsListLoadError: '列表读取失败不等于空库，也不等于某条文档入库失败（failed）或未知（unknown），也不等于无权（401/403）。',
  indexStatusVsListNoPermission: '无权读取知识库列表（401/403）不等于空库，也不等于入库失败（failed）或未知（unknown）。pending 不是后端入库状态。',
  indexStatusVsFilteredEmpty: '筛选结果为空不等于空库，也不等于入库失败（failed）、列表读取失败或无权（401/403）。',
  indexStatusVsArchivedEmpty: '已归档管理视图为空不等于空库，也不等于筛选无结果、入库失败（failed）、列表读取失败或无权（401/403）。',
  indexStatusClientPendingNotBackend: '本机导入或许可操作仍待核对。这不是后端入库状态（后端只有 ready、failed、unknown），也不等于空库或列表无权（401/403）。',
  modelInputIndexUnboundNote: '还没有读到这条的入库状态。不要把模型输入许可当成已入库（ready）或入库失败（failed），也不要把许可待核对当成后端 pending。这不是空库，也不是列表无权（401/403）。',
  indexStatusFailedKeepsRowNote: '这条入库失败（failed）仍留在列表里。入库失败不等于空库，也不等于列表读取失败或无权（401/403）。',
  // Batch27: Track A Batch12 CLEAR — GET /knowledge/libraries → 404 not_implemented → client kind not-implemented
  librariesNotImplemented: '多知识库选择器尚未实现（HTTP 404 not_implemented）。当前隔离仍是工作室会话命名空间；不要把 404 当作已切换知识库，也不要假启用多库选择或假授权。',
  librariesNoPermission: '当前账户无权读取知识库目录列表。这不是多库选择器已加载，也不是空目录；无权不等于未实现。',
  librariesLoadError: '知识库目录列表暂时没有读出来。请重试；不要把这次当作多库选择器已可用或已切换成功。',
  librariesEmpty: '知识库目录列表为空。空目录不等于未实现（not-implemented），也不等于无权（401/403）或读取失败。',
  librariesSelectorDisabled: '多知识库选择暂不可用',
  librariesStubListUnchanged: '多知识库选择器尚未实现。当前库视图与目录保持原状；不要假切换，也不要把未实现当作已加载其他库。',
  // Batch29: Track A Batch14 CLEAR — POST /knowledge/memes/{id}/reindex → 404 not_implemented → client kind not-implemented
  reindexNotImplemented: '单条重新入库/重建索引尚未实现（HTTP 404 not_implemented）。不要把 404 当作已排队或重建成功，也不要假启用重新入库按钮或假异步队列。',
  reindexNoPermission: '当前账户无权触发该条目重新入库（401/403）。这不是 empty，也不是 not-implemented，也不等于 index-status ready/failed/unknown。',
  reindexLoadError: '重新入库请求暂时没有确认结果。请重试；不要把这次当作已排队或重建成功。',
  reindexUncertain: '重新入库结果暂未确认。列表与索引状态保持原状；不要把这次当作已排队成功。',
  reindexButtonDisabled: '重新入库（未实现）',
  reindexStubListUnchanged: '重新入库尚未实现。列表与目录、index-status 保持原状；不要假排队，也不要把未实现当作重建成功。',
  reindexEmptyVsStubNote: '空库不等于重新入库未实现（not-implemented），也不等于无权（401/403）或请求失败。',
  // Batch30: Track A Batch15 CLEAR — GET /knowledge/memes/{id}/chunks → 404 not_implemented → client kind not-implemented
  chunksNotImplemented: '条目分块列表/详情/预览尚未实现（HTTP 404 not_implemented）。不要把 404 当作空分块列表，也不要假造分块行或假分页。',
  chunksNoPermission: '当前账户无权读取该条目分块列表（401/403）。这不是 empty，也不是 not-implemented，也不等于 index-status ready/failed/unknown。',
  chunksLoadError: '分块列表暂时没有读出来。请重试；不要把这次当作空列表，也不要假分页。',
  chunksUncertain: '分块列表读取结果暂未确认。不要假造分块行，也不要把这次当作已加载成功。',
  chunksEmpty: '分块列表为空。空列表不等于未实现（not-implemented），也不等于无权（401/403）或读取失败。',
  chunksListDisabled: '分块列表（未实现）',
  chunksStubListUnchanged: '分块列表尚未实现。列表与目录、index-status 保持原状；不要假造分块行或假分页，也不要把未实现当作已加载分块。',
  chunksEmptyVsStubNote: '空库或不空列表不等于分块接口未实现（not-implemented），也不等于无权（401/403）或读取失败。',
  chunksPreviewDisabled: '分块预览（未实现）',
  listStaleTitle: '搜索栏和这份列表还不是同一批',
  listStaleDetail: '看得到的条目是上一次读取留下的。现在还不能当成这次的搜索结果，也不能当成空库或没有命中。',
  searchBarLoading: '正在按搜索栏读取知识列表。',
  searchBarStale: '搜索栏已经变了。列表还是上一批，空白也不表示这次没有结果。',
  searchBarFail: '知识列表没有读出来。搜索栏不能把这次显示成空库或没有搜到。',
  searchBarUnauthenticated: '请先登录后再搜索。未登录不是空库，也不是没有搜到，也不是工作室无权。',
  searchBarForbidden: '当前账户无权搜索这份知识列表。这不是未登录，也不是空库或没有搜到。',
  // R-1101-14: curated import / dedicated-upload progress, and grant-side keyword ingest.
  // Saving a meme is not durable retrieve ingest. Grant is the ingest. There is no upload percent and no ingest queue.
  ingestEmpty: '还没发送。请补全名称、出处和有效期后再保存。空表单不是入库失败，也不是上传进度，也没有入库队列。',
  ingestLoading: '正在保存带来源导入。这不是专用文件上传进度，也没有入库队列。保存完成不等于可检索入库（ready）。',
  ingestReconcileLoading: '正在核对这次有没有写入。核对中不是已入库，也不是上传进度，也没有入库队列。',
  ingestStale: '上次导入还没核对完，内容留在表单里。这不是已入库，也不是上传失败，也没有入库队列。',
  ingestSavedNotIndexed: '条目已保存，还不是可检索入库（ready）。专用文件上传仍未接线，也没有入库队列。',
  ingestReconcileConflict: '记录已有更新，请关闭表单后重新打开再编辑。这次没有入库成功。',
  ingestReconcileMismatch: '目前没有读到本次更改，可以重试同一次保存。不要把这次当作已入库。',
  ingestReconcileMissing: '目前没有读到这次记录，可以重试同一次保存。这不是已入库，也不是无权。',
  ingestReconcileUncertain: '暂时无法核对记录，本次内容继续保留。不要把这次当作已入库或上传失败，也没有入库队列。',
  ingestFailTail: '这不是无权，不是专用上传未实现，也不是已入库。',
  grantIngestLoading: '正在提交模型输入许可。允许会在同一次请求里尝试写入关键词分块。这不是专用文件上传进度，也没有异步入库队列。',
  grantIngestAccepted: '许可回执已核对，关键词分块随这次允许写入。这不是专用文件上传，也没有入库队列。入库徽章要等 index-status 读回来，回执本身不是 ready。',
  grantWithdrawAccepted: '撤回回执已核对，这条的检索分块已清除。这不是重新入库，也不是上传完成，也没有入库队列。',
  grantCardRereadUncertain: '许可回执已核对，但原卡片暂时没有重新读出来。不要把这次当成许可没受理或入库失败。允许会写入关键词分块，撤回会清除分块。可以查询原操作或重新打开。',
  grantIngestFailed: '允许没有完成，关键词分块没有写入（knowledge_unavailable）。这不是无权，不是空库，不是普通字段错误，也不是已排队。',
  grantNoPermission: '当前账户不能改这条模型输入许可（401/403）。许可未改，分块未因这次写入。这不是入库构建失败，也不是未实现。',
  grantConflict: '记录或许可已变化，这次没有写入。请重新读取后再试。不要把这次当作已入库。',
  grantInvalid: '许可请求无效，没有写入分块。请核对核验状态、依据和有效期。这不是入库构建失败，也不是无权。',
  grantMissingCard: '找不到原卡片，许可未授予，分块未写入。这不是入库构建失败，也不是无权，也没有入库队列。',
  grantUncertain: '许可结果暂未确认。请查询原操作，不要另发一次。这不是已入库，也没有入库队列。',
  grantNotImplemented: '这条许可或入库路径返回未实现。不要把未实现当作已允许或已入库，也不要假排队。',
  grantScopeChanged: '登录身份已经变了，这次许可结果不能在当前账户结案。请查询原操作，不要另发一次。这不是已入库。',
} as const;

export type KnowledgeManageFailureKind = 'no-permission' | 'conflict' | 'invalid' | 'uncertain' | 'not-implemented';

/** Map import/review upload failures. Certain 4xx never look like success; uncertain keep pending content. */
export function knowledgeUploadFailureMessage(error: unknown): { kind: KnowledgeManageFailureKind; message: string } {
  if (error instanceof OrafoApiError) {
    if ([401, 403].includes(error.status) || error.code === 'forbidden' || error.code === 'unauthorized' || error.code === 'unauthenticated' || error.code === 'auth_scope_changed') {
      return { kind: 'no-permission', message: knowledgeManageCopy.uploadCertainForbidden };
    }
    if (error.status === 409 || error.code === 'conflict' || error.code === 'revision_conflict') {
      return { kind: 'conflict', message: knowledgeManageCopy.uploadCertainConflict };
    }
    // Track A Batch5: POST /knowledge/upload → HTTP 404 code=not_implemented — never fake dedicated upload success.
    // Curated import (POST /knowledge/memes/import) keeps existing invalid mapping for ordinary 4xx.
    // R-1101-07: dedicated upload stub is kind not-implemented, distinct from ordinary 400 invalid.
    if (error.code === 'not_implemented') {
      return { kind: 'not-implemented', message: knowledgeManageCopy.uploadNotImplemented };
    }
    if ([400, 404, 413, 415, 422, 429].includes(error.status) || error.code === 'invalid_argument' || error.code === 'not_found' || error.code === 'http_404') {
      return { kind: 'invalid', message: knowledgeManageCopy.uploadCertainInvalid };
    }
  }
  return { kind: 'uncertain', message: knowledgeManageCopy.uploadUncertain };
}

/** Curated import form and dedicated-upload stub. Empty, loading, stale, permission, fail, and not-implemented stay apart. No file-upload percent and no ingest queue. */
export type KnowledgeIngestUploadPhase =
  | 'idle'
  | 'empty'
  | 'loading'
  | 'stale'
  | 'session-blocked'
  | 'no-permission'
  | 'fail'
  | 'uncertain'
  | 'not-implemented';

export type KnowledgeIngestUploadProgress = {
  phase: KnowledgeIngestUploadPhase;
  message: string;
  failed: boolean;
  sent: boolean;
  claimsIngestReady: false;
  claimsDedicatedUpload: false;
  claimsQueue: false;
  reason: 'none' | 'local' | 'storage' | 'permission' | 'conflict' | 'invalid' | 'network' | 'not-implemented';
};

const ingestUploadFlags = {
  claimsIngestReady: false as const,
  claimsDedicatedUpload: false as const,
  claimsQueue: false as const,
};

export function knowledgeIngestUploadPhaseFromFailure(failure: { kind: KnowledgeManageFailureKind }): KnowledgeIngestUploadPhase {
  if (failure.kind === 'no-permission') return 'no-permission';
  if (failure.kind === 'not-implemented') return 'not-implemented';
  if (failure.kind === 'uncertain') return 'uncertain';
  return 'fail';
}

export function knowledgeIngestUploadProgress(input: {
  phase: KnowledgeIngestUploadPhase;
  detail?: string;
  failureKind?: KnowledgeManageFailureKind | null;
}): KnowledgeIngestUploadProgress {
  const detail = (input.detail || '').trim();
  const row = (
    message: string,
    failed: boolean,
    sent: boolean,
    reason: KnowledgeIngestUploadProgress['reason'],
  ): KnowledgeIngestUploadProgress => ({
    phase: input.phase,
    message,
    failed,
    sent,
    reason,
    ...ingestUploadFlags,
  });
  switch (input.phase) {
    case 'idle':
      return row('', false, false, 'none');
    case 'empty':
      return row(
        detail
          ? `${detail} 还没发送。这不是入库失败，也不是上传进度，也没有入库队列。`
          : knowledgeManageCopy.ingestEmpty,
        false,
        false,
        'local',
      );
    case 'loading':
      return row(detail || knowledgeManageCopy.ingestLoading, false, true, 'none');
    case 'stale':
      return row(
        detail
          ? `${detail} 这不是已入库，也不是上传失败，也没有入库队列。`
          : knowledgeManageCopy.ingestStale,
        false,
        true,
        'local',
      );
    case 'session-blocked':
      return row(
        `${knowledgeManageCopy.uploadSessionBlocked} 这不是入库失败，也没有入库队列。`,
        false,
        false,
        'storage',
      );
    case 'no-permission':
      return row(
        `${knowledgeManageCopy.uploadCertainForbidden} 这不是空表单，也不是专用上传未实现，也不是已入库。`,
        true,
        true,
        'permission',
      );
    case 'not-implemented':
      return row(knowledgeManageCopy.uploadNotImplemented, false, true, 'not-implemented');
    case 'uncertain':
      return row(
        detail
          ? (detail.includes('没有入库队列') ? detail : `${detail} 也没有入库队列，不是已入库。`)
          : `${knowledgeManageCopy.uploadUncertain} 也没有入库队列，不是已入库。`,
        false,
        true,
        'network',
      );
    case 'fail': {
      const conflict = input.failureKind === 'conflict';
      const base = detail || (conflict ? knowledgeManageCopy.uploadCertainConflict : knowledgeManageCopy.uploadCertainInvalid);
      const message = base.includes(knowledgeManageCopy.ingestFailTail) ? base : `${base} ${knowledgeManageCopy.ingestFailTail}`;
      return row(message, true, true, conflict ? 'conflict' : 'invalid');
    }
    default:
      return row(knowledgeManageCopy.ingestEmpty, false, false, 'local');
  }
}

/** Model-input grant is the durable keyword ingest. Receipt accepted is not an index-status ready badge, not a file upload, and not a queue. */
export type KnowledgeGrantIngestPhase =
  | 'idle'
  | 'loading'
  | 'grant-accepted'
  | 'withdraw-accepted'
  | 'card-reread-uncertain'
  | 'ingest-failed'
  | 'no-permission'
  | 'conflict'
  | 'invalid'
  | 'uncertain'
  | 'not-implemented';

export type KnowledgeGrantIngestProgress = {
  phase: KnowledgeGrantIngestPhase;
  message: string;
  failed: boolean;
  sent: boolean;
  claimsIndexReady: false;
  claimsDedicatedUpload: false;
  claimsQueue: false;
};

const grantIngestFlags = {
  claimsIndexReady: false as const,
  claimsDedicatedUpload: false as const,
  claimsQueue: false as const,
};

export function knowledgeGrantIngestProgress(input: {
  phase: KnowledgeGrantIngestPhase;
  detail?: string;
  failed?: boolean;
  sent?: boolean;
}): KnowledgeGrantIngestProgress {
  const defaults: Record<KnowledgeGrantIngestPhase, { message: string; failed: boolean; sent: boolean }> = {
    idle: { message: '', failed: false, sent: false },
    loading: { message: knowledgeManageCopy.grantIngestLoading, failed: false, sent: true },
    'grant-accepted': { message: knowledgeManageCopy.grantIngestAccepted, failed: false, sent: true },
    'withdraw-accepted': { message: knowledgeManageCopy.grantWithdrawAccepted, failed: false, sent: true },
    'card-reread-uncertain': { message: knowledgeManageCopy.grantCardRereadUncertain, failed: false, sent: true },
    'ingest-failed': { message: knowledgeManageCopy.grantIngestFailed, failed: true, sent: true },
    'no-permission': { message: knowledgeManageCopy.grantNoPermission, failed: true, sent: true },
    conflict: { message: knowledgeManageCopy.grantConflict, failed: true, sent: true },
    invalid: { message: knowledgeManageCopy.grantInvalid, failed: true, sent: true },
    uncertain: { message: knowledgeManageCopy.grantUncertain, failed: false, sent: true },
    'not-implemented': { message: knowledgeManageCopy.grantNotImplemented, failed: false, sent: true },
  };
  const base = defaults[input.phase];
  const detail = (input.detail || '').trim();
  return {
    phase: input.phase,
    message: detail || base.message,
    failed: input.failed ?? base.failed,
    sent: input.sent ?? base.sent,
    ...grantIngestFlags,
  };
}

function knowledgePermissionClientError(error: unknown): { code: string; message: string } | null {
  if (!(error instanceof Error) || error.name !== 'KnowledgePermissionError') return null;
  const code = (error as Error & { code?: unknown }).code;
  if (typeof code !== 'string') return null;
  return { code, message: error.message };
}

/** Map grant/withdraw/recover failures. knowledge_unavailable is ingest failure, not a field error and not 401/403. 408/425/429 and network stay unconfirmed. */
export function knowledgeGrantIngestFailure(error: unknown): KnowledgeGrantIngestProgress {
  const local = knowledgePermissionClientError(error);
  if (local) {
    if (local.code === 'pending' || local.code === 'storage' || local.code === 'scope') {
      return knowledgeGrantIngestProgress({
        phase: 'uncertain',
        detail: `${local.message} 没有新的入库队列，也不要把这次当作已入库。`,
        failed: false,
        sent: false,
      });
    }
    if (local.code === 'invalid') {
      return knowledgeGrantIngestProgress({
        phase: 'invalid',
        detail: `${local.message} 还没发送。这不是入库构建失败，也不是无权。`,
        failed: false,
        sent: false,
      });
    }
  }
  if (error instanceof OrafoApiError) {
    if (error.code === 'auth_scope_changed') {
      return knowledgeGrantIngestProgress({
        phase: 'uncertain',
        detail: knowledgeManageCopy.grantScopeChanged,
        failed: false,
        sent: true,
      });
    }
    if ([401, 403].includes(error.status) || error.code === 'forbidden' || error.code === 'unauthorized' || error.code === 'unauthenticated') {
      return knowledgeGrantIngestProgress({ phase: 'no-permission' });
    }
    if (error.code === 'knowledge_unavailable') {
      return knowledgeGrantIngestProgress({ phase: 'ingest-failed' });
    }
    if (error.status === 409 || error.code === 'conflict' || error.code === 'revision_conflict') {
      return knowledgeGrantIngestProgress({ phase: 'conflict' });
    }
    if (error.code === 'not_implemented') {
      return knowledgeGrantIngestProgress({ phase: 'not-implemented' });
    }
    if ([408, 425, 429].includes(error.status) || error.status >= 500) {
      return knowledgeGrantIngestProgress({ phase: 'uncertain' });
    }
    if (error.status === 404 || error.code === 'not_found' || error.code === 'http_404') {
      return knowledgeGrantIngestProgress({ phase: 'invalid', detail: knowledgeManageCopy.grantMissingCard });
    }
    if ([400, 413, 415, 422].includes(error.status) || error.code === 'invalid_argument') {
      return knowledgeGrantIngestProgress({ phase: 'invalid' });
    }
  }
  return knowledgeGrantIngestProgress({ phase: 'uncertain' });
}

/** Map archive (soft-delete) failures + hard-DELETE stub honesty.
 * Soft-archive uses PATCH; hard DELETE remains not_implemented.
 * Batch20: stub not_implemented / 404 must use kind not-implemented — never fake success, never collapse into ordinary invalid, never map stub to 401/403 permission denial unless the server returned that.
 */
export function knowledgeDeleteFailureMessage(error: unknown): { kind: KnowledgeManageFailureKind; message: string } {
  if (error instanceof OrafoApiError) {
    if ([401, 403].includes(error.status) || error.code === 'forbidden' || error.code === 'unauthorized' || error.code === 'unauthenticated' || error.code === 'auth_scope_changed') {
      return { kind: 'no-permission', message: knowledgeManageCopy.deleteCertainForbidden };
    }
    if (error.status === 409 || error.code === 'conflict' || error.code === 'revision_conflict') {
      return { kind: 'conflict', message: knowledgeManageCopy.deleteCertainConflict };
    }
    // Hard DELETE stub (Track A): HTTP 404 code=not_implemented — and bare 404/not_found on delete/archive path must not look like archived/deleted success or ordinary field validation.
    if (error.code === 'not_implemented' || error.status === 404 || error.code === 'not_found' || error.code === 'http_404') {
      return { kind: 'not-implemented', message: knowledgeManageCopy.deleteNotImplemented };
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
 * Track A Batch17 CLEAR: soft-archive ≠ hard DELETE; restore is separate PATCH status=verified|candidate (see knowledgeRestoreSurface).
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

/**
 * Restore / un-archive UI gate for Track B (Track A Batch17 CLEAR tip 195e04201 / substantive 09b6c211d).
 * Same wired PATCH as soft-archive, target status=candidate (honest default: permission+chunks stay cleared; needs re-verify/re-grant).
 * Never pretends reindex queued/ran; never invents dedicated /restore path; soft-archive success ≠ hard DELETE.
 */
export type KnowledgeRestoreUiMode = 'wired';
export const KNOWLEDGE_RESTORE_UI_MODE: KnowledgeRestoreUiMode = 'wired';

export function knowledgeRestoreSurface(mode: KnowledgeRestoreUiMode = KNOWLEDGE_RESTORE_UI_MODE): {
  mode: KnowledgeRestoreUiMode;
  canSubmit: boolean;
  targetStatus: 'candidate';
  buttonLabel: string;
  note: string;
  noFakeReindexNote: string;
} {
  return {
    mode,
    canSubmit: true,
    targetStatus: 'candidate',
    buttonLabel: knowledgeManageCopy.restoreButtonLabel,
    note: knowledgeManageCopy.restoreNote,
    noFakeReindexNote: knowledgeManageCopy.restoreNoFakeReindexNote,
  };
}

/** Map restore PATCH failures. empty ≠ error ≠ 401/403 ≠ not-implemented; never claim fake reindex. */
export function knowledgeRestoreFailureMessage(error: unknown): { kind: KnowledgeManageFailureKind; message: string } {
  if (error instanceof OrafoApiError) {
    if (error.status === 401 || error.status === 403 || error.code === 'forbidden' || error.code === 'unauthorized' || error.code === 'unauthenticated' || error.code === 'auth_scope_changed') {
      return { kind: 'no-permission', message: knowledgeManageCopy.restoreNoPermission };
    }
    if (error.status === 409 || error.code === 'conflict' || error.code === 'revision_conflict') {
      return { kind: 'conflict', message: knowledgeManageCopy.restoreConflict };
    }
    if (error.status === 404 || error.code === 'not_implemented') {
      // Restore itself is wired; a not_implemented here must not be painted as restore success or fake reindex.
      return { kind: 'not-implemented', message: knowledgeManageCopy.restoreNoFakeReindexNote };
    }
    if (error.status >= 400 && error.status < 500) {
      return { kind: 'invalid', message: knowledgeManageCopy.restoreInvalid };
    }
  }
  return { kind: 'uncertain', message: knowledgeManageCopy.restoreUncertain };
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
export type KnowledgeLibraryListSurfaceKind = 'loading' | 'load-error' | 'no-permission' | 'empty' | 'filtered-empty' | 'archived-empty' | 'stale' | 'ready';

export type KnowledgeLibraryListSurface = {
  kind: KnowledgeLibraryListSurfaceKind;
  title: string;
  detail: string;
  authBranch: KnowledgeAuthBranch | null;
};

export function knowledgeLibraryListSurface(input: {
  loadState: 'loading' | 'ready' | 'error' | 'no-permission';
  hasData: boolean;
  visibleCount: number;
  query: string;
  filterAll: boolean;
  /** When true, empty list is archived manage-view — not ordinary empty corpus / not retrieve no_hit. */
  filterArchived?: boolean;
  /** Source or date filters on the current page. Zero rows here are not an empty corpus. */
  clientFiltersActive?: boolean;
  error?: unknown | null;
  /** False when the loaded batch is not the search bar's current query, status, or cursor. Omitted means the batch matches. */
  responseCurrent?: boolean;
}): KnowledgeLibraryListSurface {
  const authBranch = knowledgeAuthBranch(input.error);
  // A reload that already has a payload but zero visible rows is still in flight.
  // Do not paint empty, filtered-empty, or archived-empty until the read settles.
  if (input.loadState === 'loading' && (!input.hasData || input.visibleCount === 0)) {
    return { kind: 'loading', title: knowledgeManageCopy.listLoading, detail: '', authBranch: null };
  }
  if (input.loadState === 'no-permission' || (input.loadState === 'error' && input.error instanceof OrafoApiError && ([401, 403].includes(input.error.status) || input.error.code === 'forbidden' || input.error.code === 'unauthorized' || input.error.code === 'unauthenticated' || input.error.code === 'auth_scope_changed'))) {
    return { kind: 'no-permission', title: knowledgeManageCopy.listNoPermission, detail: knowledgeManageCopy.listNoPermissionDetail, authBranch };
  }
  if (input.loadState === 'error') {
    return { kind: 'load-error', title: knowledgeManageCopy.listLoadError, detail: knowledgeManageCopy.listLoadErrorDetail, authBranch: null };
  }
  // Previous rows or a blank client filter are not this search until the matching batch arrives.
  if (input.responseCurrent === false) {
    return { kind: 'stale', title: knowledgeManageCopy.listStaleTitle, detail: knowledgeManageCopy.listStaleDetail, authBranch: null };
  }
  if (input.visibleCount === 0) {
    if (input.query.trim()) {
      return { kind: 'filtered-empty', title: knowledgeManageCopy.filteredEmptyTitle, detail: knowledgeManageCopy.filteredEmptyDetail, authBranch: null };
    }
    if (input.clientFiltersActive) {
      return { kind: 'filtered-empty', title: knowledgeManageCopy.clientFilterEmptyTitle, detail: knowledgeManageCopy.clientFilterEmptyDetail, authBranch: null };
    }
    if (input.filterArchived) {
      return { kind: 'archived-empty', title: knowledgeManageCopy.archivedFilterEmptyTitle, detail: knowledgeManageCopy.archivedFilterEmptyDetail, authBranch: null };
    }
    if (input.filterAll) {
      return { kind: 'empty', title: knowledgeManageCopy.emptyCorpusTitle, detail: knowledgeManageCopy.emptyCorpusDetail, authBranch: null };
    }
    return { kind: 'filtered-empty', title: knowledgeManageCopy.filteredStatusEmptyTitle, detail: knowledgeManageCopy.filteredStatusEmptyDetail, authBranch: null };
  }
  return { kind: 'ready', title: '', detail: '', authBranch: null };
}

export type KnowledgeSearchBarState = 'settled' | 'loading' | 'stale' | 'empty' | 'fail' | 'no-permission' | 'unauthenticated';

/** Search bar follows the list, and splits signed-out from workspace denial without changing the list title. */
export function knowledgeListSearchBarSurface(list: Pick<KnowledgeLibraryListSurface, 'kind' | 'authBranch'>): {
  state: KnowledgeSearchBarState;
  note: string;
} {
  if (list.kind === 'no-permission' && list.authBranch === 'unauthenticated') {
    return { state: 'unauthenticated', note: knowledgeManageCopy.searchBarUnauthenticated };
  }
  if (list.kind === 'no-permission') {
    return { state: 'no-permission', note: knowledgeManageCopy.searchBarForbidden };
  }
  if (list.kind === 'load-error') return { state: 'fail', note: knowledgeManageCopy.searchBarFail };
  if (list.kind === 'loading') return { state: 'loading', note: knowledgeManageCopy.searchBarLoading };
  if (list.kind === 'stale') return { state: 'stale', note: knowledgeManageCopy.searchBarStale };
  if (list.kind === 'empty' || list.kind === 'filtered-empty' || list.kind === 'archived-empty') {
    return { state: 'empty', note: '' };
  }
  return { state: 'settled', note: '' };
}
/** Batch18: detail/retrieve citation honesty — missing/empty citations must not look like cited success. */
export const knowledgeCitationCopy = {
  missing: '还没有可核验的出处',
  linkUnavailable: '来源链接暂不可用',
  retrieveHitFragmentNote: '检索命中是允许模型输入的关键词片段；完整出处与核验链接只在原条目详情中。命中本身不含引用列表，不要把检索成功当作已附带出处。',
  incompleteReference: '该命中缺少可用的原条目引用，无法打开出处；不要当作已引用成功。',
  /** Batch26: open attempted but detail failed — ≠ missing citation ≠ successful open. */
  openUnavailable: '原条目暂时打不开（出处打开失败或不可用）。这不等于缺少引用，也不等于已成功打开预览。',
  opening: '正在打开原条目出处…',
  opened: '原条目出处已打开（详情面板）。不要把检索命中本身当作已附带可点击外链。',
} as const;

export type KnowledgeCitationSurfaceKind = 'missing' | 'ready' | 'link-unavailable';

/** Detail sources list: empty ≠ cited; unsafe/missing URL ≠ invent a link. */
export function knowledgeCitationSurface(sources: Array<{ url?: string | null; title?: string | null }> | null | undefined): {
  kind: KnowledgeCitationSurfaceKind;
  message: string;
  showLinks: boolean;
} {
  const list = Array.isArray(sources) ? sources : [];
  if (list.length === 0) {
    return { kind: 'missing', message: knowledgeCitationCopy.missing, showLinks: false };
  }
  const usable = list.some((source) => {
    const url = (source?.url || '').trim();
    if (!url) return false;
    try {
      const parsed = new URL(url);
      return ['http:', 'https:'].includes(parsed.protocol) && !parsed.username && !parsed.password;
    } catch {
      return false;
    }
  });
  if (!usable) {
    return { kind: 'link-unavailable', message: knowledgeCitationCopy.linkUnavailable, showLinks: false };
  }
  return { kind: 'ready', message: '', showLinks: true };
}

/** Retrieve hit reference must be openable; incomplete reference ≠ cited success. */
export function knowledgeRetrieveHitCitationSurface(hit: { reference?: { knowledgeId?: string | null } | null } | null | undefined): {
  kind: 'ready' | 'incomplete-reference';
  canOpenDetail: boolean;
  message: string | null;
} {
  const id = (hit?.reference?.knowledgeId || '').trim();
  if (!id) {
    return { kind: 'incomplete-reference', canOpenDetail: false, message: knowledgeCitationCopy.incompleteReference };
  }
  return { kind: 'ready', canOpenDetail: true, message: null };
}

/**
 * Batch26 retrieve-chat citation/source chip honesty.
 * missing/incomplete citation ≠ broken/unavailable open ≠ successful open.
 * Never invent URLs; never paint a clickable fake link; never pretend open succeeded.
 */
export type KnowledgeRetrieveCitationChipKind =
  | 'incomplete-reference'
  | 'openable'
  | 'opening'
  | 'opened'
  | 'open-unavailable';

export type KnowledgeRetrieveCitationChipOpenContext = {
  activeId?: string | null;
  /** UI detailLoadState: idle|loading|ready|error|no-permission|missing */
  detailLoadState?: 'idle' | 'loading' | 'ready' | 'error' | 'no-permission' | 'missing' | string | null;
};

export function knowledgeRetrieveCitationChipSurface(
  hit: { reference?: { knowledgeId?: string | null } | null } | null | undefined,
  open: KnowledgeRetrieveCitationChipOpenContext = {},
): {
  kind: KnowledgeRetrieveCitationChipKind;
  canOpenDetail: boolean;
  showOpenButton: boolean;
  message: string | null;
} {
  const base = knowledgeRetrieveHitCitationSurface(hit);
  if (base.kind === 'incomplete-reference') {
    return {
      kind: 'incomplete-reference',
      canOpenDetail: false,
      showOpenButton: false,
      message: base.message,
    };
  }
  const id = (hit?.reference?.knowledgeId || '').trim();
  const active = (open.activeId || '').trim();
  const state = open.detailLoadState || 'idle';
  if (id && active && id === active) {
    if (state === 'loading') {
      return { kind: 'opening', canOpenDetail: true, showOpenButton: false, message: knowledgeCitationCopy.opening };
    }
    if (state === 'ready') {
      return { kind: 'opened', canOpenDetail: true, showOpenButton: true, message: knowledgeCitationCopy.opened };
    }
    if (state === 'error' || state === 'missing' || state === 'no-permission') {
      return {
        kind: 'open-unavailable',
        canOpenDetail: true,
        showOpenButton: true,
        message: knowledgeCitationCopy.openUnavailable,
      };
    }
  }
  return { kind: 'openable', canOpenDetail: true, showOpenButton: true, message: null };
}

export function knowledgeUnimplementedManageNote(kind: 'hard-delete' | 'dedicated-upload' | 'multi-library' | 'document-reindex' | 'document-chunks'): string {
  if (kind === 'hard-delete') return knowledgeManageCopy.deleteNotImplemented;
  if (kind === 'dedicated-upload') return knowledgeManageCopy.uploadNotImplemented;
  if (kind === 'document-reindex') return knowledgeManageCopy.reindexNotImplemented;
  if (kind === 'document-chunks') return knowledgeManageCopy.chunksNotImplemented;
  return knowledgeManageCopy.librariesNotImplemented;
}

/** Map edit/rename (PATCH review with content) failures. Never paint fake save/rename success. */
export function knowledgeRenameFailureMessage(error: unknown): { kind: KnowledgeManageFailureKind; message: string } {
  if (error instanceof OrafoApiError) {
    if ([401, 403].includes(error.status) || error.code === 'forbidden' || error.code === 'unauthorized' || error.code === 'unauthenticated' || error.code === 'auth_scope_changed') {
      return { kind: 'no-permission', message: knowledgeManageCopy.renameCertainForbidden };
    }
    if (error.status === 409 || error.code === 'conflict' || error.code === 'revision_conflict') {
      return { kind: 'conflict', message: knowledgeManageCopy.renameCertainConflict };
    }
    if (error.code === 'not_implemented') {
      return { kind: 'invalid', message: knowledgeManageCopy.uploadNotImplemented };
    }
    if ([400, 404, 413, 415, 422, 429].includes(error.status) || error.code === 'invalid_argument' || error.code === 'not_found' || error.code === 'http_404') {
      return { kind: 'invalid', message: knowledgeManageCopy.renameCertainInvalid };
    }
  }
  return { kind: 'uncertain', message: knowledgeManageCopy.renameUncertain };
}

/**
 * Batch17 detail surface: detail load failure / missing / 401·403 ≠ empty corpus / ≠ list filtered-empty / ≠ retrieve no_hit.
 * Ready only when the meme payload is present; activeId alone never paints empty-corpus.
 */
export type KnowledgeDetailSurfaceKind = 'idle' | 'loading' | 'ready' | 'load-error' | 'no-permission' | 'missing';


/** Batch19: namespace/workspace switch must not leave prior library list/retrieve/detail painted as visible/owned. */
export type KnowledgeLibraryNamespaceScopeReset = {
  clearListPayload: true;
  clearCatalog: true;
  clearRetrieve: true;
  clearDetail: true;
  clearSelection: true;
  nextListLoadState: 'loading';
  nextRetrieveSubmitted: false;
};

export function knowledgeLibraryNamespaceScopeReset(input: {
  previousNamespace: string | null;
  namespace: string;
}): KnowledgeLibraryNamespaceScopeReset | null {
  const previous = (input.previousNamespace || '').trim();
  const next = (input.namespace || '').trim();
  if (!previous || !next || previous === next) return null;
  return {
    clearListPayload: true,
    clearCatalog: true,
    clearRetrieve: true,
    clearDetail: true,
    clearSelection: true,
    nextListLoadState: 'loading',
    nextRetrieveSubmitted: false,
  };
}

/** Batch19 lock: forbidden / empty / no_hit stay mutually distinct kinds for list+retrieve honesty. */
export function knowledgeIsolationHonestyKinds(): {
  forbidden: 'no-permission';
  empty: 'empty';
  noHit: 'no-hit';
  note: string;
} {
  return {
    forbidden: 'no-permission',
    empty: 'empty',
    noHit: 'no-hit',
    note: knowledgeManageCopy.isolationForbiddenVsEmptyVsNoHit,
  };
}


/** Batch21 (+Batch27 libraries + Batch31 restore): soft-archive/restore + stub post-mutation list/catalog honesty.
 * Soft-archive success → apply archived so active list drops the row (not 假仍在); may appear in archived manage-view.
 * Restore success → apply restored candidate/verified; archived manage-view drops row; never claim fake reindex (Track A B17).
 * Soft-archive/restore failure / hard-DELETE stub / dedicated-upload stub / libraries stub → list+catalog unchanged (not 假消失); never claim success.
 * Aligns with Batch9–10 mutation-vs-list-refresh; Batch27 consumes Track A Batch12 CLEAR not_implemented for DELETE/upload/libraries.
 */
export type KnowledgeManageMutationOutcome =
  | 'soft-archive-success'
  | 'soft-archive-failure'
  | 'restore-success'
  | 'restore-failure'
  | 'hard-delete-stub'
  | 'dedicated-upload-stub'
  | 'libraries-stub'
  | 'reindex-stub'
  | 'chunks-stub';

export type KnowledgeManageListCatalogHonesty = {
  outcome: KnowledgeManageMutationOutcome;
  applyCatalogArchived: boolean;
  removeFromActiveList: boolean;
  listUnchanged: boolean;
  catalogUnchanged: boolean;
  claimSuccess: boolean;
  note: string;
};

export function knowledgeManageListCatalogHonesty(outcome: KnowledgeManageMutationOutcome): KnowledgeManageListCatalogHonesty {
  if (outcome === 'soft-archive-success') {
    return {
      outcome,
      applyCatalogArchived: true,
      removeFromActiveList: true,
      listUnchanged: false,
      catalogUnchanged: false,
      claimSuccess: true,
      note: knowledgeManageCopy.softArchiveListRefreshUncertain,
    };
  }
  if (outcome === 'soft-archive-failure') {
    return {
      outcome,
      applyCatalogArchived: false,
      removeFromActiveList: false,
      listUnchanged: true,
      catalogUnchanged: true,
      claimSuccess: false,
      note: knowledgeManageCopy.softArchiveFailedListRetained,
    };
  }
  if (outcome === 'restore-success') {
    return {
      outcome,
      applyCatalogArchived: false,
      removeFromActiveList: false,
      listUnchanged: false,
      catalogUnchanged: false,
      claimSuccess: true,
      note: knowledgeManageCopy.restoreListRefreshUncertain,
    };
  }
  if (outcome === 'restore-failure') {
    return {
      outcome,
      applyCatalogArchived: false,
      removeFromActiveList: false,
      listUnchanged: true,
      catalogUnchanged: true,
      claimSuccess: false,
      note: knowledgeManageCopy.restoreFailedListRetained,
    };
  }
  return {
    outcome,
    applyCatalogArchived: false,
    removeFromActiveList: false,
    listUnchanged: true,
    catalogUnchanged: true,
    claimSuccess: false,
    note: outcome === 'libraries-stub'
      ? knowledgeManageCopy.librariesStubListUnchanged
      : outcome === 'reindex-stub'
        ? knowledgeManageCopy.reindexStubListUnchanged
        : outcome === 'chunks-stub'
          ? knowledgeManageCopy.chunksStubListUnchanged
          : knowledgeManageCopy.stubManageListUnchanged,
  };
}

/** Apply active-list id honesty after manage outcome. Stub/failure keep ids identical (no 假消失). Soft-archive success drops id from active view (no 假仍在). */
export function knowledgeListIdsAfterManageHonesty(
  ids: readonly string[],
  memeId: string,
  honesty: KnowledgeManageListCatalogHonesty,
  view: 'active' | 'archived' = 'active',
): string[] {
  // Batch31: restore success drops archived manage-view id; may reappear on active — never claim fake reindex.
  if (honesty.outcome === 'restore-success') {
    if (view === 'archived') return ids.filter((id) => id !== memeId);
    return ids.includes(memeId) ? ids.slice() : [...ids, memeId];
  }
  if (honesty.listUnchanged || !honesty.removeFromActiveList) return ids.slice();
  if (view === 'archived') {
    return ids.includes(memeId) ? ids.slice() : [...ids, memeId];
  }
  return ids.filter((id) => id !== memeId);
}

/** Map stub failure kinds onto list/catalog honesty outcomes. not-implemented → stub unchanged; other failures stay null (caller uses soft-archive-failure / upload paths). */
export function knowledgeManageOutcomeFromStubFailure(
  kind: 'hard-delete' | 'dedicated-upload' | 'multi-library' | 'document-reindex' | 'document-chunks',
  failure: { kind: KnowledgeManageFailureKind },
): KnowledgeManageMutationOutcome | null {
  if (failure.kind !== 'not-implemented') return null;
  if (kind === 'hard-delete') return 'hard-delete-stub';
  if (kind === 'dedicated-upload') return 'dedicated-upload-stub';
  if (kind === 'document-reindex') return 'reindex-stub';
  if (kind === 'document-chunks') return 'chunks-stub';
  return 'libraries-stub';
}

export function knowledgeDetailSurface(input: {
  activeId: string | null;
  meme?: { id: string } | null;
  loadState?: 'idle' | 'loading' | 'ready' | 'error' | 'no-permission' | 'missing';
  error?: unknown | null;
}): { kind: KnowledgeDetailSurfaceKind; title: string; detail: string } {
  if (!input.activeId) {
    return { kind: 'idle', title: '', detail: '' };
  }
  if (input.meme) {
    return { kind: 'ready', title: '', detail: '' };
  }
  const denied = input.loadState === 'no-permission'
    || (input.error instanceof OrafoApiError && ([401, 403].includes(input.error.status) || input.error.code === 'forbidden' || input.error.code === 'unauthorized' || input.error.code === 'unauthenticated' || input.error.code === 'auth_scope_changed'));
  if (denied) {
    return { kind: 'no-permission', title: knowledgeManageCopy.detailNoPermission, detail: knowledgeManageCopy.detailNoPermissionDetail };
  }
  if (input.loadState === 'missing'
    || (input.error instanceof OrafoApiError && (input.error.status === 404 || input.error.code === 'not_found' || input.error.code === 'http_404'))) {
    return { kind: 'missing', title: knowledgeManageCopy.detailMissing, detail: knowledgeManageCopy.detailMissingDetail };
  }
  if (input.loadState === 'error' || input.error) {
    return { kind: 'load-error', title: knowledgeManageCopy.detailLoadError, detail: knowledgeManageCopy.detailLoadErrorDetail };
  }
  if (input.loadState === 'loading' || input.loadState === 'idle' || input.loadState === undefined) {
    return { kind: 'loading', title: knowledgeManageCopy.detailLoading, detail: '' };
  }
  return { kind: 'loading', title: knowledgeManageCopy.detailLoading, detail: '' };
}

/** Batch25 KEEP / Batch28: derived fallback when index-status API not yet bound.
 * Batch28 prefers Track A GET /knowledge/memes/{id}/index-status via knowledgeDocumentIndexStatusBound.
 * Batch25 derived mapper retained for client-owned pending + fallback.
 * Track A has no dedicated chunk-status API — derive honestly from import-intent / permission-op / model_input / known index-build failure.
 * pending 
eq failed 
eq ready 
eq unknown; never fake success (pending/unknown must not look like ready; failed must not hide as ready).
 */
export type KnowledgeDocumentIndexStatusKind = 'pending' | 'failed' | 'ready' | 'unknown';

export type KnowledgeDocumentIndexStatus = {
  kind: KnowledgeDocumentIndexStatusKind;
  label: string;
  note: string;
};

export function knowledgeDocumentIndexStatus(input: {
  importIntentPending?: boolean;
  permissionOpPending?: boolean;
  modelInputStatus?: 'allowed' | 'revoked' | 'unknown' | null;
  indexBuildFailed?: boolean;
  modelInputValidUntil?: string | null;
}): KnowledgeDocumentIndexStatus {
  if (input.importIntentPending || input.permissionOpPending) {
    return {
      kind: 'pending',
      label: knowledgeManageCopy.indexStatusPending,
      note: knowledgeManageCopy.indexStatusPendingNote,
    };
  }
  if (input.indexBuildFailed) {
    return {
      kind: 'failed',
      label: knowledgeManageCopy.indexStatusFailed,
      note: knowledgeManageCopy.indexStatusFailedNote,
    };
  }
  const status = input.modelInputStatus ?? null;
  if (status === 'allowed') {
    const until = input.modelInputValidUntil;
    if (until && Number.isFinite(Date.parse(until)) && Date.parse(until) <= Date.now()) {
      return {
        kind: 'unknown',
        label: knowledgeManageCopy.indexStatusUnknown,
        note: knowledgeManageCopy.indexStatusUnknownNote,
      };
    }
    return {
      kind: 'ready',
      label: knowledgeManageCopy.indexStatusReady,
      note: knowledgeManageCopy.indexStatusReadyNote,
    };
  }
  return {
    kind: 'unknown',
    label: knowledgeManageCopy.indexStatusUnknown,
    note: knowledgeManageCopy.indexStatusUnknownNote,
  };
}


/** Batch28: map GET /knowledge/memes/{id}/index-status fetch failures.
 * empty list ≠ fetch error ≠ 401/403 ≠ not-implemented ≠ index unknown/failed.
 * Never invent pending queue from these failures.
 */
export type KnowledgeIndexStatusFetchFailureKind =
  | 'no-permission'
  | 'not-implemented'
  | 'missing'
  | 'invalid'
  | 'uncertain';

export function knowledgeIndexStatusFailureMessage(error: unknown): { kind: KnowledgeIndexStatusFetchFailureKind; message: string } {
  if (error instanceof OrafoApiError) {
    if ([401, 403].includes(error.status) || error.code === 'forbidden' || error.code === 'unauthorized' || error.code === 'unauthenticated' || error.code === 'auth_scope_changed') {
      return { kind: 'no-permission', message: knowledgeManageCopy.indexStatusFetchNoPermission };
    }
    if (error.code === 'not_implemented') {
      return { kind: 'not-implemented', message: knowledgeManageCopy.indexStatusFetchNotImplemented };
    }
    if (error.status === 404 || error.code === 'not_found' || error.code === 'http_404') {
      return { kind: 'missing', message: knowledgeManageCopy.indexStatusFetchMissing };
    }
    if ([400, 413, 415, 422, 429].includes(error.status) || error.code === 'invalid_argument') {
      return { kind: 'invalid', message: knowledgeManageCopy.indexStatusFetchInvalid };
    }
  }
  return { kind: 'uncertain', message: knowledgeManageCopy.indexStatusFetchLoadError };
}

export type KnowledgeDocumentIndexStatusBoundSource =
  | 'api'
  | 'client-pending'
  | 'fetch-failure'
  | 'loading'
  | 'derived-fallback';

export type KnowledgeDocumentIndexStatusBound = KnowledgeDocumentIndexStatus & {
  source: KnowledgeDocumentIndexStatusBoundSource;
  /** Distinct from badge kind: network/401/403/not-implemented/missing vs index unknown|failed. */
  fetchFailureKind?: KnowledgeIndexStatusFetchFailureKind | null;
  evidence?: string | null;
  chunkCount?: number | null;
};

/**
 * Batch28: bind UI badges to Track A Batch13 index-status API.
 * Prefer API ready|failed|unknown. Client import/op pending stays client-owned (never from API; API never emits pending; no queue poll).
 * Fetch failures map distinctly and must not paint as index failed or invent pending.
 */
export function knowledgeDocumentIndexStatusBound(input: {
  api?: { status?: string | null; kind?: string | null; evidence?: string | null; chunkCount?: number | null } | null;
  apiLoadState?: 'idle' | 'loading' | 'ready' | 'error';
  apiError?: unknown | null;
  importIntentPending?: boolean;
  permissionOpPending?: boolean;
  derived?: {
    importIntentPending?: boolean;
    permissionOpPending?: boolean;
    modelInputStatus?: 'allowed' | 'revoked' | 'unknown' | null;
    indexBuildFailed?: boolean;
    modelInputValidUntil?: string | null;
  };
}): KnowledgeDocumentIndexStatusBound {
  if (input.importIntentPending || input.permissionOpPending) {
    return {
      kind: 'pending',
      label: knowledgeManageCopy.indexStatusPending,
      note: knowledgeManageCopy.indexStatusBoundPendingNote,
      source: 'client-pending',
      fetchFailureKind: null,
      evidence: null,
      chunkCount: null,
    };
  }

  const state = input.apiLoadState ?? 'idle';
  if (state === 'loading') {
    return {
      kind: 'unknown',
      label: knowledgeManageCopy.indexStatusUnknown,
      note: knowledgeManageCopy.indexStatusApiLoadingNote,
      source: 'loading',
      fetchFailureKind: null,
      evidence: null,
      chunkCount: null,
    };
  }

  if (state === 'error' || (state !== 'ready' && input.apiError)) {
    const failure = knowledgeIndexStatusFailureMessage(input.apiError ?? new Error('index-status load error'));
    const label =
      failure.kind === 'no-permission' ? knowledgeManageCopy.indexStatusFetchNoPermissionLabel
      : failure.kind === 'not-implemented' ? knowledgeManageCopy.indexStatusFetchNotImplementedLabel
      : failure.kind === 'missing' ? knowledgeManageCopy.indexStatusFetchMissingLabel
      : failure.kind === 'invalid' ? knowledgeManageCopy.indexStatusFetchInvalidLabel
      : knowledgeManageCopy.indexStatusFetchLoadErrorLabel;
    return {
      kind: 'unknown',
      label,
      note: failure.message,
      source: 'fetch-failure',
      fetchFailureKind: failure.kind,
      evidence: null,
      chunkCount: null,
    };
  }

  if (state === 'ready' && input.api) {
    const raw = (input.api.kind || input.api.status || 'unknown').toLowerCase();
    // Backend never emits pending; if a payload claims it, do not invent pending UX / queue poll — coerce to unknown.
    const kind: KnowledgeDocumentIndexStatusKind =
      raw === 'ready' || raw === 'failed' || raw === 'unknown' ? raw : 'unknown';
    const label =
      kind === 'ready' ? knowledgeManageCopy.indexStatusReady
      : kind === 'failed' ? knowledgeManageCopy.indexStatusFailed
      : knowledgeManageCopy.indexStatusUnknown;
    const note =
      kind === 'ready' ? knowledgeManageCopy.indexStatusReadyNote
      : kind === 'failed' ? knowledgeManageCopy.indexStatusFailedNote
      : knowledgeManageCopy.indexStatusUnknownNote;
    return {
      kind,
      label,
      note,
      source: 'api',
      fetchFailureKind: null,
      evidence: input.api.evidence ?? null,
      chunkCount: typeof input.api.chunkCount === 'number' ? input.api.chunkCount : null,
    };
  }

  const derived = knowledgeDocumentIndexStatus(input.derived ?? {});
  return {
    ...derived,
    source: 'derived-fallback',
    fetchFailureKind: null,
    evidence: null,
    chunkCount: null,
  };
}

/** Backend index-status vocabulary. pending is not a backend state. */
export const KNOWLEDGE_INDEX_STATUS_BACKEND_STATES = ['ready', 'failed', 'unknown'] as const;
export type KnowledgeIndexStatusBackendState = (typeof KNOWLEDGE_INDEX_STATUS_BACKEND_STATES)[number];

export type KnowledgeManageIndexStatusBadge = {
  kind: KnowledgeIndexStatusBackendState;
  label: string;
  note: string;
  source: KnowledgeDocumentIndexStatusBoundSource;
  fetchFailureKind: KnowledgeIndexStatusFetchFailureKind | null;
  /** Client import/permission op still unresolved. Does not change kind to pending. */
  clientPending: boolean;
};

function isBackendIndexStatus(kind: string): kind is KnowledgeIndexStatusBackendState {
  return kind === 'ready' || kind === 'failed' || kind === 'unknown';
}

/**
 * Batch32 management-surface badge.
 * Visible kind is only ready|failed|unknown. Client pending stays a flag, never a backend status.
 * Fetch 401/403 keeps its own label (not index failed, not empty library).
 */
export function knowledgeManageIndexStatusBadge(input: {
  bound: KnowledgeDocumentIndexStatusBound;
  clientPending?: boolean;
}): KnowledgeManageIndexStatusBadge {
  const clientPending = input.clientPending === true || input.bound.source === 'client-pending' || input.bound.kind === 'pending';
  if (input.bound.source === 'client-pending' || input.bound.kind === 'pending') {
    return {
      kind: 'unknown',
      label: knowledgeManageCopy.indexStatusUnknown,
      note: knowledgeManageCopy.indexStatusClientPendingNotBackend,
      source: 'client-pending',
      fetchFailureKind: null,
      clientPending: true,
    };
  }
  const kind: KnowledgeIndexStatusBackendState = isBackendIndexStatus(input.bound.kind) ? input.bound.kind : 'unknown';
  let note = clientPending
    ? `${input.bound.note} ${knowledgeManageCopy.indexStatusClientPendingNotBackend}`
    : input.bound.note;
  if (kind === 'failed') note = `${note} ${knowledgeManageCopy.indexStatusFailedKeepsRowNote}`;
  return {
    kind,
    label: input.bound.label,
    note,
    source: input.bound.source,
    fetchFailureKind: input.bound.fetchFailureKind ?? null,
    clientPending,
  };
}

/** List empty / load-error / 401/403 notes. Null when the list is showing rows (per-doc badges apply). */
export function knowledgeManageIndexVsListNote(listKind: KnowledgeLibraryListSurfaceKind): string | null {
  if (listKind === 'empty') return knowledgeManageCopy.indexStatusVsEmptyLibrary;
  if (listKind === 'load-error') return knowledgeManageCopy.indexStatusVsListLoadError;
  if (listKind === 'no-permission') return knowledgeManageCopy.indexStatusVsListNoPermission;
  if (listKind === 'filtered-empty') return knowledgeManageCopy.indexStatusVsFilteredEmpty;
  if (listKind === 'archived-empty') return knowledgeManageCopy.indexStatusVsArchivedEmpty;
  return null;
}

/**
 * Model-input panel must not invent index ready/failed from the permission field,
 * and must not paint a permission op as backend pending.
 */
export function knowledgeManageModelInputIndexBadge(input: {
  permissionOpPending?: boolean;
  badge?: KnowledgeManageIndexStatusBadge | null;
}): KnowledgeManageIndexStatusBadge {
  if (input.badge) {
    if (input.permissionOpPending && !input.badge.clientPending) {
      const extra = knowledgeManageCopy.indexStatusClientPendingNotBackend;
      return {
        ...input.badge,
        clientPending: true,
        note: input.badge.note.includes(extra) ? input.badge.note : `${input.badge.note} ${extra}`,
      };
    }
    return input.badge;
  }
  return {
    kind: 'unknown',
    label: knowledgeManageCopy.indexStatusUnknown,
    note: knowledgeManageCopy.modelInputIndexUnboundNote,
    source: 'derived-fallback',
    fetchFailureKind: null,
    clientPending: !!input.permissionOpPending,
  };
}

/** Batch27: map GET /knowledge/libraries failures.
 * Track A Batch12 CLEAR tip 4b29a5878: HTTP 404 code=not_implemented → client kind not-implemented.
 * empty ≠ load-error ≠ no-permission (401/403) ≠ not-implemented; never fake multi-lib grants.
 */
export function knowledgeLibrariesFailureMessage(error: unknown): { kind: KnowledgeManageFailureKind; message: string } {
  if (error instanceof OrafoApiError) {
    if ([401, 403].includes(error.status) || error.code === 'forbidden' || error.code === 'unauthorized' || error.code === 'unauthenticated' || error.code === 'auth_scope_changed') {
      return { kind: 'no-permission', message: knowledgeManageCopy.librariesNoPermission };
    }
    if (error.code === 'not_implemented' || error.status === 404 || error.code === 'not_found' || error.code === 'http_404') {
      return { kind: 'not-implemented', message: knowledgeManageCopy.librariesNotImplemented };
    }
    if ([400, 413, 415, 422, 429].includes(error.status) || error.code === 'invalid_argument') {
      return { kind: 'invalid', message: knowledgeManageCopy.librariesLoadError };
    }
  }
  return { kind: 'uncertain', message: knowledgeManageCopy.librariesLoadError };
}

export type KnowledgeLibrariesSelectorSurfaceKind =
  | 'idle'
  | 'loading'
  | 'not-implemented'
  | 'no-permission'
  | 'load-error'
  | 'empty'
  | 'ready';

/**
 * Batch27 multi-library selector honesty surface.
 * Never enable a working multi-lib picker when API returns not-implemented / deny / load-error.
 * empty ≠ load-error ≠ no-permission ≠ not-implemented; ready only when items exist (Track A stub never yields ready today).
 */
export function knowledgeLibrariesSelectorSurface(input: {
  loadState?: 'idle' | 'loading' | 'ready' | 'error' | 'no-permission' | 'not-implemented';
  items?: unknown[] | null;
  error?: unknown | null;
}): {
  kind: KnowledgeLibrariesSelectorSurfaceKind;
  title: string;
  detail: string;
  /** Always false for not-implemented / deny / load-error / idle / loading / empty — never fake-enable. */
  canSelect: boolean;
  showSelector: boolean;
} {
  const state = input.loadState ?? 'idle';
  if (state === 'loading') {
    return {
      kind: 'loading',
      title: knowledgeManageCopy.listLoading,
      detail: '',
      canSelect: false,
      showSelector: false,
    };
  }
  const denied = state === 'no-permission'
    || (input.error instanceof OrafoApiError && ([401, 403].includes(input.error.status) || input.error.code === 'forbidden' || input.error.code === 'unauthorized' || input.error.code === 'unauthenticated' || input.error.code === 'auth_scope_changed'));
  if (denied) {
    return {
      kind: 'no-permission',
      title: knowledgeManageCopy.librariesSelectorDisabled,
      detail: knowledgeManageCopy.librariesNoPermission,
      canSelect: false,
      showSelector: false,
    };
  }
  const stub = state === 'not-implemented'
    || (input.error instanceof OrafoApiError && (input.error.code === 'not_implemented' || input.error.status === 404 || input.error.code === 'not_found' || input.error.code === 'http_404'));
  if (stub) {
    const failure = knowledgeLibrariesFailureMessage(input.error ?? new OrafoApiError(404, { code: 'not_implemented', message: 'libraries stub' }));
    return {
      kind: 'not-implemented',
      title: knowledgeManageCopy.librariesSelectorDisabled,
      detail: failure.message,
      canSelect: false,
      showSelector: false,
    };
  }
  if (state === 'error' || input.error) {
    return {
      kind: 'load-error',
      title: knowledgeManageCopy.librariesSelectorDisabled,
      detail: knowledgeManageCopy.librariesLoadError,
      canSelect: false,
      showSelector: false,
    };
  }
  if (state === 'idle') {
    // Default entry before any probe: honest not-implemented tip (Track A stub; do not pretend selector works).
    return {
      kind: 'not-implemented',
      title: knowledgeManageCopy.librariesSelectorDisabled,
      detail: knowledgeManageCopy.librariesNotImplemented,
      canSelect: false,
      showSelector: false,
    };
  }
  const items = Array.isArray(input.items) ? input.items : [];
  if (items.length === 0) {
    return {
      kind: 'empty',
      title: knowledgeManageCopy.librariesSelectorDisabled,
      detail: knowledgeManageCopy.librariesEmpty,
      canSelect: false,
      showSelector: false,
    };
  }
  // Richer DTO not yet provided by Track A — even with items, Track B must not invent grants. Ready only signals payload present.
  return {
    kind: 'ready',
    title: '',
    detail: '',
    canSelect: true,
    showSelector: true,
  };
}

/** Batch29: map POST /knowledge/memes/{id}/reindex failures.
 * Track A Batch14 CLEAR tip bb36d6d7c (substantive 607038b34): HTTP 404 code=not_implemented → client kind not-implemented.
 * Never invent 202 Accepted / queue / job id / success. empty ≠ load-error ≠ 401/403 ≠ not-implemented; ≠ index-status ready|failed|unknown.
 */
export function knowledgeReindexFailureMessage(error: unknown): { kind: KnowledgeManageFailureKind; message: string } {
  if (error instanceof OrafoApiError) {
    if ([401, 403].includes(error.status) || error.code === 'forbidden' || error.code === 'unauthorized' || error.code === 'unauthenticated' || error.code === 'auth_scope_changed') {
      return { kind: 'no-permission', message: knowledgeManageCopy.reindexNoPermission };
    }
    if (error.code === 'not_implemented' || error.status === 404 || error.code === 'not_found' || error.code === 'http_404') {
      return { kind: 'not-implemented', message: knowledgeManageCopy.reindexNotImplemented };
    }
    if ([400, 413, 415, 422, 429].includes(error.status) || error.code === 'invalid_argument') {
      return { kind: 'invalid', message: knowledgeManageCopy.reindexLoadError };
    }
  }
  return { kind: 'uncertain', message: knowledgeManageCopy.reindexUncertain };
}

export type KnowledgeReindexEntrySurfaceKind =
  | 'idle'
  | 'loading'
  | 'not-implemented'
  | 'no-permission'
  | 'load-error'
  | 'ready';

/**
 * Batch29 reindex entry honesty surface.
 * Never enable a working reindex button when API returns not-implemented / deny / load-error.
 * Idle default = not-implemented (Track A Batch14 stub); never fake-queue or fake success.
 */
export function knowledgeReindexEntrySurface(input: {
  loadState?: 'idle' | 'loading' | 'ready' | 'error' | 'no-permission' | 'not-implemented';
  error?: unknown | null;
}): {
  kind: KnowledgeReindexEntrySurfaceKind;
  title: string;
  detail: string;
  /** Always false for not-implemented / deny / load-error / idle / loading — never fake-enable. */
  canSubmit: boolean;
  buttonLabel: string;
} {
  const state = input.loadState ?? 'idle';
  if (state === 'loading') {
    return {
      kind: 'loading',
      title: knowledgeManageCopy.reindexButtonDisabled,
      detail: knowledgeManageCopy.reindexLoadError,
      canSubmit: false,
      buttonLabel: knowledgeManageCopy.reindexButtonDisabled,
    };
  }
  const denied = state === 'no-permission'
    || (input.error instanceof OrafoApiError && ([401, 403].includes(input.error.status) || input.error.code === 'forbidden' || input.error.code === 'unauthorized' || input.error.code === 'unauthenticated' || input.error.code === 'auth_scope_changed'));
  if (denied) {
    return {
      kind: 'no-permission',
      title: knowledgeManageCopy.reindexButtonDisabled,
      detail: knowledgeManageCopy.reindexNoPermission,
      canSubmit: false,
      buttonLabel: knowledgeManageCopy.reindexButtonDisabled,
    };
  }
  const stub = state === 'not-implemented'
    || (input.error instanceof OrafoApiError && (input.error.code === 'not_implemented' || input.error.status === 404 || input.error.code === 'not_found' || input.error.code === 'http_404'));
  if (stub) {
    const failure = knowledgeReindexFailureMessage(input.error ?? new OrafoApiError(404, { code: 'not_implemented', message: 'reindex stub' }));
    return {
      kind: 'not-implemented',
      title: knowledgeManageCopy.reindexButtonDisabled,
      detail: failure.message,
      canSubmit: false,
      buttonLabel: knowledgeManageCopy.reindexButtonDisabled,
    };
  }
  if (state === 'error' || input.error) {
    return {
      kind: 'load-error',
      title: knowledgeManageCopy.reindexButtonDisabled,
      detail: knowledgeManageCopy.reindexLoadError,
      canSubmit: false,
      buttonLabel: knowledgeManageCopy.reindexButtonDisabled,
    };
  }
  if (state === 'idle') {
    // Default entry before any probe: honest not-implemented tip (Track A stub; do not pretend reindex works / queues).
    return {
      kind: 'not-implemented',
      title: knowledgeManageCopy.reindexButtonDisabled,
      detail: knowledgeManageCopy.reindexNotImplemented,
      canSubmit: false,
      buttonLabel: knowledgeManageCopy.reindexButtonDisabled,
    };
  }
  // Track A stub never yields ready today — keep canSubmit false even if future payload arrives until implementation lands.
  return {
    kind: 'ready',
    title: '',
    detail: '',
    canSubmit: false,
    buttonLabel: knowledgeManageCopy.reindexButtonDisabled,
  };
}


/** Batch30: map GET /knowledge/memes/{id}/chunks failures.
 * Track A Batch15 CLEAR tip 8f1b071e1 (substantive ~65338a45e): HTTP 404 code=not_implemented → client kind not-implemented.
 * Never invent chunk rows or fake pagination. empty ≠ load-error ≠ 401/403 ≠ not-implemented; ≠ index-status ready|failed|unknown.
 */
export function knowledgeChunksFailureMessage(error: unknown): { kind: KnowledgeManageFailureKind; message: string } {
  if (error instanceof OrafoApiError) {
    if ([401, 403].includes(error.status) || error.code === 'forbidden' || error.code === 'unauthorized' || error.code === 'unauthenticated' || error.code === 'auth_scope_changed') {
      return { kind: 'no-permission', message: knowledgeManageCopy.chunksNoPermission };
    }
    if (error.code === 'not_implemented' || error.status === 404 || error.code === 'not_found' || error.code === 'http_404') {
      return { kind: 'not-implemented', message: knowledgeManageCopy.chunksNotImplemented };
    }
    if ([400, 413, 415, 422, 429].includes(error.status) || error.code === 'invalid_argument') {
      return { kind: 'invalid', message: knowledgeManageCopy.chunksLoadError };
    }
  }
  return { kind: 'uncertain', message: knowledgeManageCopy.chunksUncertain };
}

export type KnowledgeChunksListSurfaceKind =
  | 'idle'
  | 'loading'
  | 'not-implemented'
  | 'no-permission'
  | 'load-error'
  | 'empty'
  | 'ready';

/**
 * Batch30 chunks list/detail/preview honesty surface.
 * Never invent chunk rows or fake pagination when API returns not-implemented / deny / load-error.
 * Idle default = not-implemented (Track A Batch15 stub); empty ≠ load-error ≠ 401/403 ≠ not-implemented.
 */
export function knowledgeChunksListSurface(input: {
  loadState?: 'idle' | 'loading' | 'ready' | 'error' | 'no-permission' | 'not-implemented' | 'empty';
  error?: unknown | null;
  items?: unknown[] | null;
  nextCursor?: string | null;
}): {
  kind: KnowledgeChunksListSurfaceKind;
  title: string;
  detail: string;
  /** Always false for not-implemented / deny / load-error / idle / loading / empty — never fake-enable browse. */
  canBrowse: boolean;
  /** Always false while stub — never fake paging controls. */
  canPage: boolean;
  /** Never expose invented rows; empty array unless kind ready with real items (Track A stub never yields ready today). */
  items: unknown[];
  showList: boolean;
  buttonLabel: string;
  previewLabel: string;
} {
  const state = input.loadState ?? 'idle';
  if (state === 'loading') {
    return {
      kind: 'loading',
      title: knowledgeManageCopy.chunksListDisabled,
      detail: knowledgeManageCopy.chunksLoadError,
      canBrowse: false,
      canPage: false,
      items: [],
      showList: false,
      buttonLabel: knowledgeManageCopy.chunksListDisabled,
      previewLabel: knowledgeManageCopy.chunksPreviewDisabled,
    };
  }
  const denied = state === 'no-permission'
    || (input.error instanceof OrafoApiError && ([401, 403].includes(input.error.status) || input.error.code === 'forbidden' || input.error.code === 'unauthorized' || input.error.code === 'unauthenticated' || input.error.code === 'auth_scope_changed'));
  if (denied) {
    return {
      kind: 'no-permission',
      title: knowledgeManageCopy.chunksListDisabled,
      detail: knowledgeManageCopy.chunksNoPermission,
      canBrowse: false,
      canPage: false,
      items: [],
      showList: false,
      buttonLabel: knowledgeManageCopy.chunksListDisabled,
      previewLabel: knowledgeManageCopy.chunksPreviewDisabled,
    };
  }
  const stub = state === 'not-implemented'
    || (input.error instanceof OrafoApiError && (input.error.code === 'not_implemented' || input.error.status === 404 || input.error.code === 'not_found' || input.error.code === 'http_404'));
  if (stub) {
    const failure = knowledgeChunksFailureMessage(input.error ?? new OrafoApiError(404, { code: 'not_implemented', message: 'chunks stub' }));
    return {
      kind: 'not-implemented',
      title: knowledgeManageCopy.chunksListDisabled,
      detail: failure.message,
      canBrowse: false,
      canPage: false,
      items: [],
      showList: false,
      buttonLabel: knowledgeManageCopy.chunksListDisabled,
      previewLabel: knowledgeManageCopy.chunksPreviewDisabled,
    };
  }
  if (state === 'error' || input.error) {
    return {
      kind: 'load-error',
      title: knowledgeManageCopy.chunksListDisabled,
      detail: knowledgeManageCopy.chunksLoadError,
      canBrowse: false,
      canPage: false,
      items: [],
      showList: false,
      buttonLabel: knowledgeManageCopy.chunksListDisabled,
      previewLabel: knowledgeManageCopy.chunksPreviewDisabled,
    };
  }
  if (state === 'idle') {
    // Default entry before any probe: honest not-implemented tip (Track A stub; do not pretend chunk list/paging works).
    return {
      kind: 'not-implemented',
      title: knowledgeManageCopy.chunksListDisabled,
      detail: knowledgeManageCopy.chunksNotImplemented,
      canBrowse: false,
      canPage: false,
      items: [],
      showList: false,
      buttonLabel: knowledgeManageCopy.chunksListDisabled,
      previewLabel: knowledgeManageCopy.chunksPreviewDisabled,
    };
  }
  const items = Array.isArray(input.items) ? input.items : [];
  if (state === 'empty' || items.length === 0) {
    return {
      kind: 'empty',
      title: knowledgeManageCopy.chunksListDisabled,
      detail: knowledgeManageCopy.chunksEmpty,
      canBrowse: false,
      canPage: false,
      items: [],
      showList: false,
      buttonLabel: knowledgeManageCopy.chunksListDisabled,
      previewLabel: knowledgeManageCopy.chunksPreviewDisabled,
    };
  }
  // Track A stub never yields ready today — keep canBrowse/canPage false even if future payload arrives until implementation lands.
  // Do not surface nextCursor as working pagination while contract remains not-implemented.
  return {
    kind: 'ready',
    title: '',
    detail: '',
    canBrowse: false,
    canPage: false,
    items: [],
    showList: false,
    buttonLabel: knowledgeManageCopy.chunksListDisabled,
    previewLabel: knowledgeManageCopy.chunksPreviewDisabled,
  };
}
