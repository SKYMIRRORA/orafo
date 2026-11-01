import { describe, expect, it } from 'vitest';
import { createHttp, OrafoApiError } from './http';
import { KnowledgePermissionError } from './knowledge';
import {
  KNOWLEDGE_RETRIEVE_ENGINE,
  KNOWLEDGE_RETRIEVE_MATCH_STRATEGY,
  KNOWLEDGE_RETRIEVE_PURPOSE,
  createKnowledgeRetrieveClient,
  knowledgeLibraryListSurface,
  knowledgeManageCopy,
  knowledgeUploadFailureMessage,
  knowledgeIngestUploadProgress,
  knowledgeIngestUploadPhaseFromFailure,
  knowledgeGrantIngestProgress,
  knowledgeGrantIngestFailure,
  knowledgeDeleteFailureMessage,
  knowledgeRetrieveCopy,
  knowledgeRetrieveDeniedNote,
  knowledgeRetrieveEngineLabel,
  knowledgeRetrieveErrorSurface,
  knowledgeRetrieveIndexFailedNote,
  knowledgeRetrieveMatchStrategyNote,
  knowledgeRetrieveSurface,
  knowledgeSoftArchiveSurface,
  knowledgeCorpusEmptyHonesty,
  knowledgeUnimplementedManageNote,
  knowledgeRenameFailureMessage,
  knowledgeDetailSurface,
  knowledgeCitationCopy,
  knowledgeCitationSurface,
  knowledgeRetrieveHitCitationSurface,
  knowledgeRetrieveCitationChipSurface,
  knowledgeLibraryNamespaceScopeReset,
  knowledgeIsolationHonestyKinds,
  knowledgeManageListCatalogHonesty,
  knowledgeListIdsAfterManageHonesty,
  knowledgeManageOutcomeFromStubFailure,
  knowledgeDocumentIndexStatus,
  knowledgeDocumentIndexStatusBound,
  knowledgeIndexStatusFailureMessage,
  KNOWLEDGE_INDEX_STATUS_BACKEND_STATES,
  knowledgeManageIndexStatusBadge,
  knowledgeManageIndexVsListNote,
  knowledgeManageModelInputIndexBadge,
  knowledgeLibrariesFailureMessage,
  knowledgeLibrariesSelectorSurface,
  knowledgeReindexFailureMessage,
  knowledgeReindexEntrySurface,
  knowledgeChunksFailureMessage,
  knowledgeChunksListSurface,
  knowledgeRestoreSurface,
  knowledgeRestoreFailureMessage,
  KNOWLEDGE_SOFT_ARCHIVE_UI_MODE,
  KNOWLEDGE_RESTORE_UI_MODE,
  normalizeRetrieveQuery,
  validateRetrieveQuery,
  classifyRetrieveQuery,
  knowledgeRetrieveContractAttr,
  knowledgeAuthBranch,
  knowledgeListSearchBarSurface,
  type KnowledgeRetrieveResponse,
} from './knowledge-retrieve';

const hitResponse: KnowledgeRetrieveResponse = {
  status: 'ok',
  engine: KNOWLEDGE_RETRIEVE_ENGINE,
  matchStrategy: KNOWLEDGE_RETRIEVE_MATCH_STRATEGY,
  query: '职场 信息差',
  purpose: KNOWLEDGE_RETRIEVE_PURPOSE,
  hits: [{
    chunkId: 'k1:summary:1',
    field: 'summary',
    text: '上司和新人都理解错了任务',
    score: 3,
    reference: {
      knowledgeId: '11111111-1111-1111-1111-111111111111',
      revision: 2,
      documentDigest: 'a'.repeat(64),
      permissionRevision: 1,
      permissionDigest: 'b'.repeat(64),
    },
  }],
  matchedDocuments: 1,
  deniedOrUnknownMatched: 0,
  indexFailedMatched: 0,
};

describe('knowledge retrieve client contract', () => {
  it('POSTs purpose=model_input to /knowledge/retrieve with trimmed query', async () => {
    let request: RequestInit | undefined;
    let url = '';
    const client = createKnowledgeRetrieveClient(createHttp({
      fetchImpl: async (input, init) => {
        url = String(input);
        request = init;
        return new Response(JSON.stringify(hitResponse), { headers: { 'Content-Type': 'application/json' } });
      },
    }));
    const out = await client.retrieve({ query: '  职场   信息差  ', limit: 5 });
    expect(url).toBe('/api/v1/knowledge/retrieve');
    expect(request?.method).toBe('POST');
    expect(JSON.parse(String(request?.body))).toEqual({
      query: '职场 信息差',
      purpose: 'model_input',
      limit: 5,
    });
    expect(out.status).toBe('ok');
    expect(out.hits).toHaveLength(1);
  });
});

describe('PG8 retrieve response outcome honesty', () => {
  it.each([
    { name: 'unknown status with hits', body: { ...hitResponse, status: 'succeeded' } },
    { name: 'missing status with hits', body: { hits: hitResponse.hits } },
    { name: 'empty object', body: {} },
    { name: 'missing hits', body: { ...hitResponse, hits: undefined } },
    { name: 'null hits', body: { ...hitResponse, hits: null } },
    { name: 'string hits', body: { ...hitResponse, hits: 'unverified body' } },
    { name: 'object hits', body: { ...hitResponse, hits: { length: 1 } } },
    { name: 'no_hit without an array', body: { ...hitResponse, status: 'no_hit', hits: null } },
    { name: 'error envelope with HTTP 200', body: { code: 'internal', message: 'private upstream details' } },
  ])('shows a retryable read failure for HTTP 200 $name', async ({ body }) => {
    let requests = 0;
    const fetchImpl = async () => {
      requests++;
      return new Response(JSON.stringify(body), {
        headers: { 'Content-Type': 'application/json' },
      });
    };
    const client = createKnowledgeRetrieveClient(createHttp({ fetchImpl }));
    const response = await client.retrieve({ query: '职场' });
    // Exercise the actual HTTP decode -> retrieve presenter path, not a typed mock alone.
    const surface = knowledgeRetrieveSurface({
      query: '职场', loading: false, response, error: null, submitted: true,
    });
    expect(surface).toEqual({
      kind: 'load-error', message: knowledgeRetrieveCopy.loadError,
      showHits: false, showRetry: true, modelInputSucceeded: false,
    });
    expect(knowledgeRetrieveContractAttr(surface.kind)).toBe('load_error');
    expect(surface.message).not.toContain('private upstream details');
    expect(requests).toBe(1);
  });

  it('does not hide an unrecognized received outcome behind the local blank-input hint', () => {
    const response = { ...hitResponse, status: 'unknown' } as unknown as KnowledgeRetrieveResponse;
    expect(knowledgeRetrieveSurface({
      query: '', loading: false, response, error: null, submitted: true,
    })).toMatchObject({
      kind: 'load-error', message: knowledgeRetrieveCopy.loadError,
      showHits: false, showRetry: true, modelInputSucceeded: false,
    });
  });

  it.each([
    { name: 'allowed hits', response: hitResponse, kind: 'ok', succeeded: true },
    { name: 'no hit', response: { ...hitResponse, status: 'no_hit', hits: [] }, kind: 'no-hit', succeeded: false },
    { name: 'existing empty-hit fallback', response: { ...hitResponse, hits: [] }, kind: 'no-hit', succeeded: false },
    { name: 'index failure fallback', response: { ...hitResponse, hits: [], indexFailedMatched: 1 }, kind: 'unavailable', succeeded: false },
  ] as const)('preserves the sealed $name outcome', async ({ response: body, kind, succeeded }) => {
    const client = createKnowledgeRetrieveClient(createHttp({
      fetchImpl: async () => new Response(JSON.stringify(body), {
        headers: { 'Content-Type': 'application/json' },
      }),
    }));
    const response = await client.retrieve({ query: '职场' });
    expect(knowledgeRetrieveSurface({
      query: '职场', loading: false, response, error: null, submitted: true,
    })).toMatchObject({ kind, modelInputSucceeded: succeeded, showHits: succeeded });
  });
});

describe('knowledge retrieve surface honesty', () => {
  it('keeps idle copy before submit and validates empty / overlong query', () => {
    expect(normalizeRetrieveQuery('  a  b  ')).toBe('a b');
    expect(validateRetrieveQuery('')).toBe(knowledgeRetrieveCopy.emptyQuery);
    expect(validateRetrieveQuery('字'.repeat(201))).toContain('200');
    expect(knowledgeRetrieveSurface({
      query: '', loading: false, response: null, error: null, submitted: false,
    })).toMatchObject({ kind: 'idle', modelInputSucceeded: false, message: knowledgeRetrieveCopy.idle });
    expect(knowledgeRetrieveSurface({
      query: '   ', loading: false, response: null, error: null, submitted: true,
    }).kind).toBe('empty-query');
  });

  it('marks loading and never claims model_input success without hits', () => {
    expect(knowledgeRetrieveSurface({
      query: '职场', loading: true, response: null, error: null, submitted: true,
    })).toMatchObject({ kind: 'loading', modelInputSucceeded: false, message: knowledgeRetrieveCopy.loading });
    expect(knowledgeRetrieveSurface({
      query: '职场', loading: false, response: { ...hitResponse, status: 'no_hit', hits: [] }, error: null, submitted: true,
    })).toMatchObject({ kind: 'no-hit', modelInputSucceeded: false, showHits: false, message: knowledgeRetrieveCopy.noHit });
  });

  it('treats successful hits as the only model_input success path', () => {
    const surface = knowledgeRetrieveSurface({
      query: '职场', loading: false, response: hitResponse, error: null, submitted: true,
    });
    expect(surface.kind).toBe('ok');
    expect(surface.modelInputSucceeded).toBe(true);
    expect(surface.showHits).toBe(true);
    expect(surface.message).toContain(knowledgeRetrieveCopy.okPrefix);
    expect(surface.message).toContain(knowledgeRetrieveCopy.engineLabel);
    expect(surface.message).toContain(KNOWLEDGE_RETRIEVE_ENGINE);
    expect(surface.message).not.toMatch(/向量/);
    expect(knowledgeRetrieveEngineLabel()).toBe('关键词检索替身（local_keyword_standin）');
  });

  it('maps 404 unreachable, 403 permission_unavailable, and 400 knowledge_unavailable without fake success', () => {
    expect(knowledgeRetrieveErrorSurface(new OrafoApiError(404, { code: 'not_found', message: 'missing' }))).toMatchObject({
      kind: 'not-wired',
      message: knowledgeRetrieveCopy.notWired,
      modelInputSucceeded: false,
    });
    // Admin: knowledge_permission_unavailable is HTTP 403
    expect(knowledgeRetrieveErrorSurface(new OrafoApiError(403, { code: 'knowledge_permission_unavailable', message: 'denied' }))).toMatchObject({
      kind: 'permission-unavailable',
      message: knowledgeRetrieveCopy.permissionUnavailable,
      modelInputSucceeded: false,
      showHits: false,
    });
    expect(knowledgeRetrieveErrorSurface(new OrafoApiError(403, { code: 'forbidden', message: 'no' }))).toMatchObject({
      kind: 'no-permission',
      modelInputSucceeded: false,
    });
    // Track A Batch4: knowledge_unavailable is HTTP 400 (allowed match failed index build; no fake hits)
    expect(knowledgeRetrieveErrorSurface(new OrafoApiError(400, { code: 'knowledge_unavailable', message: 'index failed' }))).toMatchObject({
      kind: 'unavailable',
      message: knowledgeRetrieveCopy.unavailable,
      modelInputSucceeded: false,
      showHits: false,
      showRetry: true,
    });
    expect(knowledgeRetrieveErrorSurface(new OrafoApiError(0, { code: 'network', message: 'down' }))).toMatchObject({
      kind: 'load-error',
      modelInputSucceeded: false,
      showRetry: true,
    });
  });


  it('exposes deniedOrUnknownMatched note without claiming body success for denied rows', () => {
    expect(knowledgeRetrieveDeniedNote(0)).toBeNull();
    expect(knowledgeRetrieveDeniedNote(undefined)).toBeNull();
    const note = knowledgeRetrieveDeniedNote(2);
    expect(note).toContain(knowledgeRetrieveCopy.deniedPartial);
    expect(note).toContain('2');
    expect(note).not.toMatch(/vectors?\s*RAG|向量\s*RAG/i);
  });

  it('never claims vector RAG in engine label or copy', () => {
    expect(knowledgeRetrieveEngineLabel()).toContain('关键词检索替身');
    expect(knowledgeRetrieveEngineLabel()).toContain('local_keyword_standin');
    expect(knowledgeRetrieveEngineLabel()).not.toMatch(/向量\s*RAG|向量检索云|cloud vector/i);
    for (const value of Object.values(knowledgeRetrieveCopy)) {
      expect(value).not.toMatch(/向量\s*RAG/);
    }
  });

  it('keeps user-visible retrieve copy free of tip/worktree/SHA/agent jargon', () => {
    const banned = /tip|worktree|SHA|rag-?1|rag-?2|track-?[ab]|Batch\d|agent/i;
    for (const value of Object.values(knowledgeRetrieveCopy)) {
      expect(value).not.toMatch(banned);
    }
  });

  it('states purpose is fixed to model_input and does not invent a purpose switch', () => {
    expect(KNOWLEDGE_RETRIEVE_PURPOSE).toBe('model_input');
    expect(knowledgeRetrieveCopy.purposeFixedNote).toContain('模型输入');
    expect(knowledgeRetrieveCopy.purposeFixedNote).toMatch(/不提供.*用途切换|无用途切换/);
    expect(knowledgeRetrieveCopy.purposeFixedNote).not.toMatch(/向量\s*RAG|选择用途|切换用途控件/);
    // Idle still honest about keyword stand-in; purpose note is separate UI copy.
    expect(knowledgeRetrieveCopy.idle).toContain('关键词检索替身');
    expect(knowledgeRetrieveCopy.idle).not.toMatch(/向量\s*RAG/);
  });

  it('shows honest matchStrategy and indexFailedMatched without claiming NLP or vector RAG', () => {
    expect(KNOWLEDGE_RETRIEVE_MATCH_STRATEGY).toBe('strpos_and_tsvector_simple');
    const note = knowledgeRetrieveMatchStrategyNote(KNOWLEDGE_RETRIEVE_MATCH_STRATEGY);
    expect(note).toContain('strpos_and_tsvector_simple');
    expect(note).toMatch(/子串|strpos/);
    expect(note).toMatch(/不是分词|不是.*NLP/);
    expect(note).not.toMatch(/向量\s*RAG|中文分词引擎|segmentation engine/i);
    expect(knowledgeRetrieveIndexFailedNote(0)).toBeNull();
    expect(knowledgeRetrieveIndexFailedNote(undefined)).toBeNull();
    const failed = knowledgeRetrieveIndexFailedNote(3);
    expect(failed).toContain(knowledgeRetrieveCopy.indexFailedPartial);
    expect(failed).toContain('3');
    expect(failed).not.toMatch(/向量\s*RAG|已当作检索成功/);
  });

  it('keeps no_hit honest for empty corpus and never fakes success', () => {
    expect(knowledgeRetrieveCopy.noHit).toMatch(/空库|无命中/);
    expect(knowledgeRetrieveCopy.noHit).toMatch(/不是检索失败/);
    expect(knowledgeRetrieveCopy.noHit).not.toMatch(/向量\s*RAG|检索成功/);
    expect(knowledgeRetrieveSurface({
      query: '职场', loading: false, response: {
        ...hitResponse, status: 'no_hit', hits: [], matchedDocuments: 0, deniedOrUnknownMatched: 0, indexFailedMatched: 0,
      }, error: null, submitted: true,
    })).toMatchObject({ kind: 'no-hit', modelInputSucceeded: false, showHits: false, message: knowledgeRetrieveCopy.noHit });
  });
});

describe('knowledge library list surface honesty', () => {
  it('covers loading, load failure, empty corpus, filtered empty, and no-permission', () => {
    expect(knowledgeLibraryListSurface({
      loadState: 'loading', hasData: false, visibleCount: 0, query: '', filterAll: true,
    })).toMatchObject({ kind: 'loading', title: knowledgeManageCopy.listLoading });
    expect(knowledgeLibraryListSurface({
      loadState: 'error', hasData: false, visibleCount: 0, query: '', filterAll: true,
    })).toMatchObject({ kind: 'load-error', title: knowledgeManageCopy.listLoadError });
    expect(knowledgeLibraryListSurface({
      loadState: 'error', hasData: false, visibleCount: 0, query: '', filterAll: true,
      error: new OrafoApiError(403, { code: 'forbidden', message: 'no' }),
    })).toMatchObject({ kind: 'no-permission', title: knowledgeManageCopy.listNoPermission });
    expect(knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: true,
    })).toMatchObject({ kind: 'empty', title: knowledgeManageCopy.emptyCorpusTitle });
    expect(knowledgeManageCopy.emptyCorpusDetail).toMatch(/空库/);
    expect(knowledgeManageCopy.emptyCorpusDetail).not.toMatch(/向量\s*RAG|已加载成功/);
    expect(knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '不存在', filterAll: true,
    })).toMatchObject({ kind: 'filtered-empty', title: knowledgeManageCopy.filteredEmptyTitle });
    expect(knowledgeManageCopy.filteredEmptyDetail).toMatch(/不等于空库/);
    expect(knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: false,
    }).kind).toBe('filtered-empty');
    expect(knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 2, query: '', filterAll: true,
    }).kind).toBe('ready');
  });
});

describe('knowledge manage upload/delete failure honesty', () => {
  it('maps upload failures without faking success', () => {
    expect(knowledgeUploadFailureMessage(new OrafoApiError(403, { code: 'forbidden', message: 'x' }))).toMatchObject({
      kind: 'no-permission', message: knowledgeManageCopy.uploadCertainForbidden,
    });
    expect(knowledgeUploadFailureMessage(new OrafoApiError(409, { code: 'conflict', message: 'x' }))).toMatchObject({
      kind: 'conflict', message: knowledgeManageCopy.uploadCertainConflict,
    });
    expect(knowledgeUploadFailureMessage(new OrafoApiError(409, { code: 'revision_conflict', message: 'x' }))).toMatchObject({
      kind: 'conflict', message: knowledgeManageCopy.uploadCertainConflict,
    });
    expect(knowledgeUploadFailureMessage(new OrafoApiError(401, { code: 'unauthenticated', message: 'x' }))).toMatchObject({
      kind: 'no-permission', message: knowledgeManageCopy.uploadCertainForbidden,
    });
    expect(knowledgeUploadFailureMessage(new OrafoApiError(400, { code: 'invalid_argument', message: 'x' }))).toMatchObject({
      kind: 'invalid', message: knowledgeManageCopy.uploadCertainInvalid,
    });
    expect(knowledgeUploadFailureMessage(new Error('network'))).toMatchObject({
      kind: 'uncertain', message: knowledgeManageCopy.uploadUncertain,
    });
    expect(knowledgeManageCopy.uploadUncertain).toMatch(/不要把这次当作导入成功/);
    expect(knowledgeUploadFailureMessage(new OrafoApiError(404, { code: 'not_implemented', message: 'upload stub' }))).toMatchObject({
      kind: 'not-implemented', message: knowledgeManageCopy.uploadNotImplemented,
    });
    expect(knowledgeManageCopy.uploadNotImplemented).toMatch(/尚未实现|未实现/);
    expect(knowledgeManageCopy.uploadNotImplemented).toMatch(/不要把 404|不要把.*当作上传成功/);
    expect(knowledgeUnimplementedManageNote('dedicated-upload')).toBe(knowledgeManageCopy.uploadNotImplemented);
    expect(knowledgeUnimplementedManageNote('hard-delete')).toBe(knowledgeManageCopy.deleteNotImplemented);
  });

  it('maps archive/delete failures without claiming hard delete', () => {
    expect(knowledgeDeleteFailureMessage(new OrafoApiError(403, { code: 'forbidden', message: 'x' }))).toMatchObject({
      kind: 'no-permission', message: knowledgeManageCopy.deleteCertainForbidden,
    });
    expect(knowledgeDeleteFailureMessage(new OrafoApiError(409, { code: 'conflict', message: 'x' }))).toMatchObject({
      kind: 'conflict', message: knowledgeManageCopy.deleteCertainConflict,
    });
    expect(knowledgeDeleteFailureMessage(new OrafoApiError(409, { code: 'revision_conflict', message: 'x' }))).toMatchObject({
      kind: 'conflict', message: knowledgeManageCopy.deleteCertainConflict,
    });
    expect(knowledgeDeleteFailureMessage(new OrafoApiError(401, { code: 'unauthenticated', message: 'x' }))).toMatchObject({
      kind: 'no-permission', message: knowledgeManageCopy.deleteCertainForbidden,
    });
    expect(knowledgeDeleteFailureMessage(new OrafoApiError(500, { code: 'internal', message: 'x' }))).toMatchObject({
      kind: 'uncertain', message: knowledgeManageCopy.deleteUncertain,
    });
    expect(knowledgeManageCopy.deleteUncertain).toMatch(/不要把这次当作已删除/);
    expect(knowledgeManageCopy.deleteNotHard).toMatch(/软归档|archived/);
    expect(knowledgeManageCopy.deleteNotHard).not.toMatch(/硬删除成功|已彻底删除/);
  });
});


describe('Batch6 soft-archive WIRE + empty-error honesty', () => {
  it('wires soft-archive UI to PATCH status=archived and keeps hard-delete unimplemented honesty', () => {
    expect(KNOWLEDGE_SOFT_ARCHIVE_UI_MODE).toBe('wired');
    const surface = knowledgeSoftArchiveSurface();
    expect(surface.mode).toBe('wired');
    expect(surface.canSubmit).toBe(true);
    expect(surface.buttonLabel).toBe('归档这条记录');
    expect(surface.note).toBe(knowledgeManageCopy.deleteNotHard);
    expect(surface.note).toMatch(/软归档|archived/);
    expect(surface.note).not.toMatch(/硬删除成功|已彻底删除/);
    const placeholder = knowledgeSoftArchiveSurface('placeholder');
    expect(placeholder.canSubmit).toBe(false);
    expect(placeholder.buttonLabel).toMatch(/待后端/);
    expect(placeholder.note).toMatch(/不会假装归档成功|不会把未接线或 404 当成已归档/);
  });

  it('maps hard-delete / not_implemented 404 without faking archive success', () => {
    expect(knowledgeDeleteFailureMessage(new OrafoApiError(404, { code: 'not_implemented', message: 'x' }))).toMatchObject({
      kind: 'not-implemented', message: knowledgeManageCopy.deleteNotImplemented,
    });
    expect(knowledgeDeleteFailureMessage(new OrafoApiError(404, { code: 'not_found', message: 'x' }))).toMatchObject({
      kind: 'not-implemented', message: knowledgeManageCopy.deleteNotImplemented,
    });
    expect(knowledgeManageCopy.deleteNotImplemented).toMatch(/待后端|尚未实现/);
    expect(knowledgeManageCopy.deleteNotImplemented).toMatch(/不要把 404 当作已删除成功/);
  });

  it('treats empty hits with indexFailedMatched as unavailable, not no_hit', () => {
    const surface = knowledgeRetrieveSurface({
      query: '职场',
      loading: false,
      response: {
        ...hitResponse,
        status: 'no_hit',
        hits: [],
        matchedDocuments: 0,
        deniedOrUnknownMatched: 0,
        indexFailedMatched: 2,
      },
      error: null,
      submitted: true,
    });
    expect(surface.kind).toBe('unavailable');
    expect(surface.modelInputSucceeded).toBe(false);
    expect(surface.showHits).toBe(false);
    expect(surface.showRetry).toBe(true);
    expect(surface.message).toBe(knowledgeRetrieveCopy.unavailable);
    expect(surface.message).toMatch(/不是无命中|indexFailed|knowledge_unavailable/);
    expect(knowledgeRetrieveCopy.noHit).toMatch(/不是索引不可用/);
    expect(knowledgeRetrieveCopy.unavailable).toMatch(/不是无命中/);
  });

  it('keeps pure no_hit distinct from unavailable when indexFailedMatched is 0', () => {
    const surface = knowledgeRetrieveSurface({
      query: '职场',
      loading: false,
      response: {
        ...hitResponse,
        status: 'no_hit',
        hits: [],
        matchedDocuments: 0,
        deniedOrUnknownMatched: 0,
        indexFailedMatched: 0,
      },
      error: null,
      submitted: true,
    });
    expect(surface.kind).toBe('no-hit');
    expect(surface.message).toBe(knowledgeRetrieveCopy.noHit);
    expect(surface.message).not.toBe(knowledgeRetrieveCopy.unavailable);
  });

  it('exposes corpus empty honesty labels for list/detail vs retrieve kinds', () => {
    const empty = knowledgeCorpusEmptyHonesty('empty-corpus');
    expect(empty.label).toBe('空库');
    expect(empty.detail).toMatch(/不等于检索无命中/);
    expect(empty.detail).toMatch(/不等于索引不可用/);
    const noHit = knowledgeCorpusEmptyHonesty('no_hit');
    expect(noHit.label).toBe('检索无命中');
    expect(noHit.detail).toBe(knowledgeRetrieveCopy.noHit);
    const unavailable = knowledgeCorpusEmptyHonesty('unavailable');
    expect(unavailable.label).toBe('索引不可用');
    expect(unavailable.detail).toBe(knowledgeRetrieveCopy.unavailable);
    expect(knowledgeManageCopy.detailEmptyPartsNote).toMatch(/不是检索无命中/);
    expect(knowledgeManageCopy.detailEmptyPartsNote).toMatch(/不是索引不可用/);
    expect(knowledgeManageCopy.emptyCorpusVsRetrieveDetail).toMatch(/空库不等于检索无命中/);
  });

  it('maps Track A error-code aliases revision_conflict and unauthenticated cheaply', () => {
    expect(knowledgeRetrieveErrorSurface(new OrafoApiError(401, { code: 'unauthenticated', message: 'x' }))).toMatchObject({
      kind: 'no-permission', showHits: false, modelInputSucceeded: false,
    });
    expect(knowledgeRetrieveErrorSurface(new OrafoApiError(409, { code: 'revision_conflict', message: 'x' }))).toMatchObject({
      kind: 'load-error', showHits: false, showRetry: true, modelInputSucceeded: false,
    });
  });

  it('treats archived filter empty as manage-view, not ordinary empty corpus', () => {
    const archivedEmpty = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: false, filterArchived: true,
    });
    expect(archivedEmpty.kind).toBe('archived-empty');
    expect(archivedEmpty.kind).not.toBe('filtered-empty');
    expect(archivedEmpty.title).toBe(knowledgeManageCopy.archivedFilterEmptyTitle);
    expect(archivedEmpty.detail).toMatch(/管理视图|不等于空库/);
    expect(archivedEmpty.detail).toMatch(/不是检索无命中|不等于检索/);
    const ordinaryEmpty = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: true,
    });
    expect(ordinaryEmpty.kind).toBe('empty');
    expect(ordinaryEmpty.title).toBe(knowledgeManageCopy.emptyCorpusTitle);
    expect(ordinaryEmpty.title).not.toBe(archivedEmpty.title);
  });

  it('keeps Batch6 user-visible manage/soft-archive copy free of tip/worktree/SHA jargon', () => {
    const banned = /tip|worktree|SHA|rag-?1|rag-?2|track-?[ab]|Batch\d|agent/i;
    for (const key of [
      'softArchivePlaceholderButton',
      'uploadNotImplemented',
      'softArchivePlaceholderNote',
      'softArchiveWaiting',
      'deleteNotImplemented',
      'emptyCorpusVsRetrieveDetail',
      'detailEmptyPartsNote',
      'emptyCorpusDetail',
      'archivedFilterEmptyTitle',
      'archivedFilterEmptyDetail',
    ] as const) {
      expect(knowledgeManageCopy[key]).not.toMatch(banned);
    }
  });
});


describe('Batch9 post-merge soft-archive list-refresh honesty', () => {
  it('keeps soft-archive WIRE and separates list-refresh uncertainty from archive failure', () => {
    expect(KNOWLEDGE_SOFT_ARCHIVE_UI_MODE).toBe('wired');
    expect(knowledgeSoftArchiveSurface().canSubmit).toBe(true);
    expect(knowledgeManageCopy.softArchiveListRefreshUncertain).toMatch(/软归档已成功/);
    expect(knowledgeManageCopy.softArchiveListRefreshUncertain).not.toMatch(/当作已删除成功/);
    expect(knowledgeManageCopy.softArchiveListRefreshUncertain).toMatch(/不要把列表未刷新当作归档失败/);
    expect(knowledgeManageCopy.deleteNotImplemented).toMatch(/已接线的软归档|PATCH status=archived/);
  });
});

describe('Batch10 listSurface mutation vs list-refresh honesty', () => {
  it('separates review/mutation success from list-refresh uncertainty without fake failure', () => {
    expect(knowledgeManageCopy.reviewListRefreshUncertain).toMatch(/核验状态已更新/);
    expect(knowledgeManageCopy.reviewListRefreshUncertain).toMatch(/不要把列表未刷新当作核验失败/);
    expect(knowledgeManageCopy.reviewListRefreshUncertain).not.toMatch(/当作已删除成功|硬删除成功/);
    expect(knowledgeManageCopy.mutationListRefreshUncertain).toMatch(/操作已成功/);
    expect(knowledgeManageCopy.mutationListRefreshUncertain).toMatch(/不要把列表未刷新当作操作失败/);
    expect(knowledgeManageCopy.softArchiveListRefreshUncertain).toMatch(/软归档已成功/);
    expect(KNOWLEDGE_SOFT_ARCHIVE_UI_MODE).toBe('wired');
    expect(knowledgeUnimplementedManageNote('hard-delete')).toBe(knowledgeManageCopy.deleteNotImplemented);
    expect(knowledgeUnimplementedManageNote('dedicated-upload')).toBe(knowledgeManageCopy.uploadNotImplemented);
  });
});


describe('Batch11 list + retrieve-chat entry empty/error honesty', () => {
  it('does not paint empty corpus / archived / filtered-empty while list reload is in flight', () => {
    const loadingArchived = knowledgeLibraryListSurface({
      loadState: 'loading', hasData: true, visibleCount: 0, query: '', filterAll: false, filterArchived: true,
    });
    expect(loadingArchived.kind).toBe('loading');
    expect(loadingArchived.title).not.toBe(knowledgeManageCopy.archivedFilterEmptyTitle);
    expect(loadingArchived.title).not.toBe(knowledgeManageCopy.emptyCorpusTitle);

    const loadingFiltered = knowledgeLibraryListSurface({
      loadState: 'loading', hasData: true, visibleCount: 0, query: 'xyz', filterAll: true,
    });
    expect(loadingFiltered.kind).toBe('loading');
    expect(loadingFiltered.title).not.toBe(knowledgeManageCopy.filteredEmptyTitle);

    // Ready empty claims remain honest after load completes
    expect(knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: false, filterArchived: true,
    }).title).toBe(knowledgeManageCopy.archivedFilterEmptyTitle);
    expect(knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: true,
    }).title).toBe(knowledgeManageCopy.emptyCorpusTitle);
  });

  it('keeps retrieve-chat entry idle/loading/error paths from claiming model_input success or empty-corpus confusion', () => {
    expect(knowledgeRetrieveSurface({
      query: '', loading: false, response: null, error: null, submitted: false,
    })).toMatchObject({ kind: 'idle', modelInputSucceeded: false });
    expect(knowledgeRetrieveSurface({
      query: '职场', loading: true, response: null, error: null, submitted: true,
    })).toMatchObject({ kind: 'loading', modelInputSucceeded: false, showHits: false });
    expect(knowledgeRetrieveErrorSurface(new OrafoApiError(401, { code: 'unauthenticated', message: 'x' }))).toMatchObject({
      kind: 'no-permission', modelInputSucceeded: false, showHits: false,
    });
    expect(knowledgeRetrieveErrorSurface(new OrafoApiError(409, { code: 'revision_conflict', message: 'x' }))).toMatchObject({
      kind: 'load-error', modelInputSucceeded: false, showRetry: true,
    });
    expect(knowledgeRetrieveErrorSurface(new Error('network down'))).toMatchObject({
      kind: 'load-error', modelInputSucceeded: false, showRetry: true,
    });
    // no_hit / unavailable remain distinct; neither is list empty-corpus
    const noHit = knowledgeRetrieveSurface({
      query: '职场', loading: false,
      response: { ...hitResponse, status: 'no_hit', hits: [], matchedDocuments: 0, deniedOrUnknownMatched: 0, indexFailedMatched: 0 },
      error: null, submitted: true,
    });
    expect(noHit.kind).toBe('no-hit');
    expect(noHit.message).not.toBe(knowledgeManageCopy.emptyCorpusDetail);
    const unavailable = knowledgeRetrieveSurface({
      query: '职场', loading: false,
      response: { ...hitResponse, status: 'no_hit', hits: [], matchedDocuments: 0, deniedOrUnknownMatched: 0, indexFailedMatched: 2 },
      error: null, submitted: true,
    });
    expect(unavailable.kind).toBe('unavailable');
    expect(unavailable.modelInputSucceeded).toBe(false);
    expect(knowledgeRetrieveMatchStrategyNote()).toMatch(/strpos/);
    expect(knowledgeRetrieveEngineLabel()).toContain('关键词检索替身');
  });
});

describe('Batch12 adjacent honesty empty vs filtered vs archived vs fail vs 401/403', () => {
  it('keeps empty / filtered-empty / archived-empty / load-error / no-permission mutually distinct', () => {
    const empty = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: true,
    });
    expect(empty.kind).toBe('empty');

    const queryFiltered = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '不存在的词', filterAll: true,
    });
    expect(queryFiltered.kind).toBe('filtered-empty');
    expect(queryFiltered.title).toBe(knowledgeManageCopy.filteredEmptyTitle);

    const statusFiltered = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: false,
    });
    expect(statusFiltered.kind).toBe('filtered-empty');
    expect(statusFiltered.title).toBe(knowledgeManageCopy.filteredStatusEmptyTitle);

    const archived = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: false, filterArchived: true,
    });
    expect(archived.kind).toBe('archived-empty');
    expect(archived.title).toBe(knowledgeManageCopy.archivedFilterEmptyTitle);
    expect(archived.kind).not.toBe(empty.kind);
    expect(archived.kind).not.toBe(queryFiltered.kind);

    // Source/date client filters must not collapse into empty-corpus when status=all and query empty.
    const clientFiltered = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: true, clientFiltersActive: true,
    });
    expect(clientFiltered.kind).toBe('filtered-empty');
    expect(clientFiltered.title).not.toBe(knowledgeManageCopy.emptyCorpusTitle);
    expect(clientFiltered.kind).not.toBe(empty.kind);

    const fail = knowledgeLibraryListSurface({
      loadState: 'error', hasData: false, visibleCount: 0, query: '', filterAll: true,
    });
    expect(fail.kind).toBe('load-error');

    const deny401 = knowledgeLibraryListSurface({
      loadState: 'error', hasData: false, visibleCount: 0, query: '', filterAll: true,
      error: new OrafoApiError(401, { code: 'unauthenticated', message: 'x' }),
    });
    expect(deny401.kind).toBe('no-permission');
    const deny403 = knowledgeLibraryListSurface({
      loadState: 'error', hasData: false, visibleCount: 0, query: '', filterAll: true,
      error: new OrafoApiError(403, { code: 'forbidden', message: 'x' }),
    });
    expect(deny403.kind).toBe('no-permission');

    const kinds = [empty.kind, queryFiltered.kind, archived.kind, fail.kind, deny401.kind];
    expect(new Set(kinds).size).toBe(5);
  });

  it('keeps retrieve no_hit / unavailable / permission-unavailable / no-permission / load-error adjacent-distinct', () => {
    const noHit = knowledgeRetrieveSurface({
      query: '职场', loading: false,
      response: { ...hitResponse, status: 'no_hit', hits: [], matchedDocuments: 0, deniedOrUnknownMatched: 0, indexFailedMatched: 0 },
      error: null, submitted: true,
    });
    expect(noHit.kind).toBe('no-hit');
    const unavailable = knowledgeRetrieveSurface({
      query: '职场', loading: false,
      response: { ...hitResponse, status: 'no_hit', hits: [], matchedDocuments: 0, deniedOrUnknownMatched: 0, indexFailedMatched: 2 },
      error: null, submitted: true,
    });
    expect(unavailable.kind).toBe('unavailable');
    expect(knowledgeRetrieveErrorSurface(new OrafoApiError(403, { code: 'knowledge_permission_unavailable', message: 'denied' })).kind).toBe('permission-unavailable');
    expect(knowledgeRetrieveErrorSurface(new OrafoApiError(401, { code: 'unauthenticated', message: 'x' })).kind).toBe('no-permission');
    expect(knowledgeRetrieveErrorSurface(new OrafoApiError(403, { code: 'forbidden', message: 'x' })).kind).toBe('no-permission');
    expect(knowledgeRetrieveErrorSurface(new Error('network')).kind).toBe('load-error');
    expect(noHit.kind).not.toBe(unavailable.kind);
    expect(noHit.message).not.toBe(knowledgeManageCopy.emptyCorpusDetail);
  });
});


describe('Batch13 import mutation vs list-refresh honesty', () => {
  it('separates import/save success from list-refresh uncertainty without fake failure', () => {
    expect(knowledgeManageCopy.importSaved).toMatch(/内容已保存/);
    expect(knowledgeManageCopy.importSaved).not.toMatch(/当作已删除成功|硬删除成功|上传成功/);
    expect(knowledgeManageCopy.importListRefreshUncertain).toMatch(/内容已保存/);
    expect(knowledgeManageCopy.importListRefreshUncertain).toMatch(/不要把列表未刷新当作保存失败/);
    expect(knowledgeManageCopy.importListRefreshUncertain).not.toMatch(/当作已删除成功|硬删除成功/);
    expect(knowledgeManageCopy.mutationListRefreshUncertain).toMatch(/操作已成功/);
    expect(knowledgeManageCopy.softArchiveListRefreshUncertain).toMatch(/软归档已成功/);
    expect(knowledgeManageCopy.reviewListRefreshUncertain).toMatch(/核验状态已更新/);
    expect(knowledgeUnimplementedManageNote('hard-delete')).toBe(knowledgeManageCopy.deleteNotImplemented);
    expect(knowledgeUnimplementedManageNote('dedicated-upload')).toBe(knowledgeManageCopy.uploadNotImplemented);
  });

  it('keeps Batch12 adjacent empty/filtered/archived/deny distinctions after Batch13', () => {
    const empty = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: true,
    });
    expect(empty.kind).toBe('empty');
    const archived = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: false, filterArchived: true,
    });
    expect(archived.kind).toBe('archived-empty');
    const clientFiltered = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: true, clientFiltersActive: true,
    });
    expect(clientFiltered.kind).toBe('filtered-empty');
    expect(empty.kind).not.toBe(archived.kind);
    expect(empty.kind).not.toBe(clientFiltered.kind);
  });
});

describe('Batch17 list/manage adjacent honesty detail + rename', () => {
  it('keeps empty ≠ load-error ≠ 401/403 on list surface (retained)', () => {
    const empty = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: true,
    });
    const fail = knowledgeLibraryListSurface({
      loadState: 'error', hasData: false, visibleCount: 0, query: '', filterAll: true, error: new Error('network'),
    });
    const deny401 = knowledgeLibraryListSurface({
      loadState: 'error', hasData: false, visibleCount: 0, query: '', filterAll: true,
      error: new OrafoApiError(401, { code: 'unauthenticated', message: 'x' }),
    });
    const deny403 = knowledgeLibraryListSurface({
      loadState: 'error', hasData: false, visibleCount: 0, query: '', filterAll: true,
      error: new OrafoApiError(403, { code: 'forbidden', message: 'x' }),
    });
    expect(empty.kind).toBe('empty');
    expect(fail.kind).toBe('load-error');
    expect(deny401.kind).toBe('no-permission');
    expect(deny403.kind).toBe('no-permission');
    expect(new Set([empty.kind, fail.kind, deny401.kind]).size).toBe(3);
  });

  it('maps delete failures without fake success', () => {
    expect(knowledgeDeleteFailureMessage(new OrafoApiError(403, { code: 'forbidden', message: 'x' })).message)
      .toBe(knowledgeManageCopy.deleteCertainForbidden);
    expect(knowledgeDeleteFailureMessage(new Error('network')).message).toBe(knowledgeManageCopy.deleteUncertain);
    expect(knowledgeManageCopy.deleteUncertain).toMatch(/不要把这次当作已删除/);
    expect(knowledgeManageCopy.deleteCertainInvalid).toMatch(/不要把这次当作已删除/);
  });

  it('maps rename/edit failures without fake save success and distinct from import copy', () => {
    expect(knowledgeRenameFailureMessage(new OrafoApiError(403, { code: 'forbidden', message: 'x' }))).toMatchObject({
      kind: 'no-permission', message: knowledgeManageCopy.renameCertainForbidden,
    });
    expect(knowledgeRenameFailureMessage(new OrafoApiError(409, { code: 'revision_conflict', message: 'x' }))).toMatchObject({
      kind: 'conflict', message: knowledgeManageCopy.renameCertainConflict,
    });
    expect(knowledgeRenameFailureMessage(new OrafoApiError(422, { code: 'invalid_argument', message: 'x' }))).toMatchObject({
      kind: 'invalid', message: knowledgeManageCopy.renameCertainInvalid,
    });
    expect(knowledgeRenameFailureMessage(new Error('network'))).toMatchObject({
      kind: 'uncertain', message: knowledgeManageCopy.renameUncertain,
    });
    expect(knowledgeManageCopy.renameUncertain).toMatch(/不要把这次当作已保存成功/);
    expect(knowledgeManageCopy.renameCertainInvalid).toMatch(/不要把这次当作已保存成功/);
    expect(knowledgeManageCopy.renameUncertain).not.toMatch(/当作导入成功/);
    expect(knowledgeManageCopy.renameUncertain).not.toMatch(/当作已删除成功|硬删除成功/);
    expect(knowledgeRenameFailureMessage(new Error('network')).message)
      .not.toBe(knowledgeUploadFailureMessage(new Error('network')).message);
  });

  it('keeps detail load failure / missing / 401·403 ≠ empty corpus', () => {
    expect(knowledgeDetailSurface({ activeId: null }).kind).toBe('idle');
    expect(knowledgeDetailSurface({ activeId: 'm1', meme: { id: 'm1' } }).kind).toBe('ready');

    const loading = knowledgeDetailSurface({ activeId: 'm1', loadState: 'loading' });
    expect(loading.kind).toBe('loading');
    expect(loading.title).toBe(knowledgeManageCopy.detailLoading);

    const fail = knowledgeDetailSurface({ activeId: 'm1', loadState: 'error', error: new Error('network') });
    expect(fail.kind).toBe('load-error');
    expect(fail.title).toBe(knowledgeManageCopy.detailLoadError);
    expect(fail.detail).toMatch(/不是空库/);
    expect(fail.detail).not.toMatch(/知识库目前没有条目/);

    const deny = knowledgeDetailSurface({
      activeId: 'm1',
      error: new OrafoApiError(403, { code: 'forbidden', message: 'x' }),
    });
    expect(deny.kind).toBe('no-permission');
    expect(deny.detail).toMatch(/不是空库/);

    const missing = knowledgeDetailSurface({
      activeId: 'm1',
      error: new OrafoApiError(404, { code: 'not_found', message: 'x' }),
    });
    expect(missing.kind).toBe('missing');
    expect(missing.detail).toMatch(/不等于空库/);
    expect(missing.detail).toMatch(/不等于检索无命中/);

    const emptyList = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: true,
    });
    expect(fail.kind).not.toBe(emptyList.kind);
    expect(deny.kind).not.toBe(emptyList.kind);
    expect(missing.kind).not.toBe(emptyList.kind);
    expect(fail.title).not.toBe(emptyList.title);
    expect(deny.title).not.toBe(knowledgeManageCopy.emptyCorpusTitle);
    expect(missing.title).not.toBe(knowledgeManageCopy.emptyCorpusTitle);
  });
});

describe('Batch18 upload/retrieve entry adjacent honesty + citations', () => {
  it('keeps upload 401/403 permission failure distinct from not_implemented', () => {
    const deny401 = knowledgeUploadFailureMessage(new OrafoApiError(401, { code: 'unauthenticated', message: 'x' }));
    const deny403 = knowledgeUploadFailureMessage(new OrafoApiError(403, { code: 'forbidden', message: 'x' }));
    const stub = knowledgeUploadFailureMessage(new OrafoApiError(404, { code: 'not_implemented', message: 'upload stub' }));
    const ordinaryInvalid = knowledgeUploadFailureMessage(new OrafoApiError(400, { code: 'invalid_argument', message: 'x' }));

    expect(deny401.kind).toBe('no-permission');
    expect(deny403.kind).toBe('no-permission');
    expect(stub.kind).toBe('not-implemented');
    expect(ordinaryInvalid.kind).toBe('invalid');

    expect(deny401.message).toBe(knowledgeManageCopy.uploadCertainForbidden);
    expect(stub.message).toBe(knowledgeManageCopy.uploadNotImplemented);
    expect(deny401.message).not.toBe(stub.message);
    expect(deny403.message).not.toBe(stub.message);
    expect(stub.message).not.toBe(ordinaryInvalid.message);
    expect(stub.kind).not.toBe(deny401.kind);
    expect(stub.kind).not.toBe(ordinaryInvalid.kind);
    expect(knowledgeUnimplementedManageNote('dedicated-upload')).toBe(knowledgeManageCopy.uploadNotImplemented);
    expect(knowledgeManageCopy.uploadNotImplemented).toMatch(/未实现|尚未实现/);
    expect(knowledgeManageCopy.uploadCertainForbidden).toMatch(/无权|不能修改|管理员/);
  });

  it('keeps retrieve entry network/unavailable distinct from no_hit', () => {
    const noHit = knowledgeRetrieveSurface({
      query: '职场', loading: false,
      response: { ...hitResponse, status: 'no_hit', hits: [], matchedDocuments: 0, deniedOrUnknownMatched: 0, indexFailedMatched: 0 },
      error: null, submitted: true,
    });
    const network = knowledgeRetrieveSurface({
      query: '职场', loading: false, response: null, error: new Error('network down'), submitted: true,
    });
    const unavailable = knowledgeRetrieveSurface({
      query: '职场', loading: false,
      response: { ...hitResponse, status: 'no_hit', hits: [], matchedDocuments: 0, deniedOrUnknownMatched: 0, indexFailedMatched: 2 },
      error: null, submitted: true,
    });

    expect(noHit.kind).toBe('no-hit');
    expect(network.kind).toBe('load-error');
    expect(unavailable.kind).toBe('unavailable');
    expect(new Set([noHit.kind, network.kind, unavailable.kind]).size).toBe(3);
    expect(network.modelInputSucceeded).toBe(false);
    expect(noHit.modelInputSucceeded).toBe(false);
    expect(network.showHits).toBe(false);
    expect(noHit.showHits).toBe(false);
    expect(network.message).toBe(knowledgeRetrieveCopy.loadError);
    expect(noHit.message).toBe(knowledgeRetrieveCopy.noHit);
    expect(network.message).not.toBe(noHit.message);
  });

  it('keeps missing/empty citations honest without inventing success', () => {
    expect(knowledgeCitationSurface([])).toMatchObject({
      kind: 'missing', message: knowledgeCitationCopy.missing, showLinks: false,
    });
    expect(knowledgeCitationSurface(null)).toMatchObject({ kind: 'missing', showLinks: false });
    expect(knowledgeCitationSurface([{ url: 'not-a-url', title: 'x' }])).toMatchObject({
      kind: 'link-unavailable', message: knowledgeCitationCopy.linkUnavailable, showLinks: false,
    });
    expect(knowledgeCitationSurface([{ url: 'https://example.com/a', title: '示例' }])).toMatchObject({
      kind: 'ready', showLinks: true, message: '',
    });
    expect(knowledgeCitationCopy.missing).toMatch(/出处/);
    expect(knowledgeCitationCopy.linkUnavailable).toMatch(/暂不可用|链接/);
    expect(knowledgeCitationCopy.retrieveHitFragmentNote).toMatch(/出处|引用/);
    expect(knowledgeCitationCopy.retrieveHitFragmentNote).toMatch(/不要把检索成功当作已附带出处|不含引用/);

    const readyHit = knowledgeRetrieveHitCitationSurface(hitResponse.hits[0]);
    expect(readyHit).toMatchObject({ kind: 'ready', canOpenDetail: true, message: null });

    const incomplete = knowledgeRetrieveHitCitationSurface({
      reference: { knowledgeId: '' },
    });
    expect(incomplete).toMatchObject({
      kind: 'incomplete-reference', canOpenDetail: false, message: knowledgeCitationCopy.incompleteReference,
    });
    expect(incomplete.message).toMatch(/缺少|不要当作已引用/);

    // ok retrieve paints hits, but citation fragment note must stay non-success / non-invented
    const ok = knowledgeRetrieveSurface({
      query: '职场', loading: false, response: hitResponse, error: null, submitted: true,
    });
    expect(ok.kind).toBe('ok');
    expect(ok.modelInputSucceeded).toBe(true);
    expect(knowledgeCitationCopy.retrieveHitFragmentNote).not.toMatch(/已附带出处成功|引用完成/);
  });
});

describe('Batch19 cross-KB isolation + forbidden ≠ empty ≠ no_hit', () => {
  it('resets prior namespace visibility so foreign library content is not painted as owned', () => {
    expect(knowledgeLibraryNamespaceScopeReset({ previousNamespace: null, namespace: 'ws-a:user-a' })).toBeNull();
    expect(knowledgeLibraryNamespaceScopeReset({ previousNamespace: 'ws-a:user-a', namespace: 'ws-a:user-a' })).toBeNull();
    expect(knowledgeLibraryNamespaceScopeReset({ previousNamespace: '', namespace: 'ws-b:user-b' })).toBeNull();

    const reset = knowledgeLibraryNamespaceScopeReset({
      previousNamespace: 'ws-a:user-a',
      namespace: 'ws-b:user-b',
    });
    expect(reset).toEqual({
      clearListPayload: true,
      clearCatalog: true,
      clearRetrieve: true,
      clearDetail: true,
      clearSelection: true,
      nextListLoadState: 'loading',
      nextRetrieveSubmitted: false,
    });
    // After reset, list must not claim ready empty / retrieve must not keep prior hits as success.
    expect(reset?.nextListLoadState).toBe('loading');
    expect(reset?.nextRetrieveSubmitted).toBe(false);
    expect(knowledgeLibraryListSurface({
      loadState: 'loading', hasData: false, visibleCount: 0, query: '', filterAll: true,
    }).kind).toBe('loading');
    expect(knowledgeRetrieveSurface({
      query: '职场', loading: false, response: hitResponse, error: null, submitted: false,
    }).kind).toBe('idle');
  });

  it('keeps forbidden / no-permission distinct from empty corpus and retrieve no_hit', () => {
    const kinds = knowledgeIsolationHonestyKinds();
    expect(kinds.forbidden).toBe('no-permission');
    expect(kinds.empty).toBe('empty');
    expect(kinds.noHit).toBe('no-hit');
    expect(new Set([kinds.forbidden, kinds.empty, kinds.noHit]).size).toBe(3);
    expect(kinds.note).toBe(knowledgeManageCopy.isolationForbiddenVsEmptyVsNoHit);
    expect(kinds.note).toMatch(/forbidden|隔离|无权/);
    expect(kinds.note).toMatch(/空库/);
    expect(kinds.note).toMatch(/no_hit|无命中/);

    const empty = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: true,
    });
    const denyList = knowledgeLibraryListSurface({
      loadState: 'error', hasData: false, visibleCount: 0, query: '', filterAll: true,
      error: new OrafoApiError(403, { code: 'forbidden', message: 'cross' }),
    });
    const denyScope = knowledgeLibraryListSurface({
      loadState: 'error', hasData: false, visibleCount: 0, query: '', filterAll: true,
      error: new OrafoApiError(401, { code: 'auth_scope_changed', message: 'scope' }),
    });
    const noHit = knowledgeRetrieveSurface({
      query: '职场', loading: false,
      response: { ...hitResponse, status: 'no_hit', hits: [], matchedDocuments: 0, deniedOrUnknownMatched: 0, indexFailedMatched: 0 },
      error: null, submitted: true,
    });
    const denyRetrieve = knowledgeRetrieveErrorSurface(new OrafoApiError(403, { code: 'forbidden', message: 'cross' }));
    const denyRetrieveScope = knowledgeRetrieveErrorSurface(new OrafoApiError(401, { code: 'auth_scope_changed', message: 'scope' }));
    const denyDetail = knowledgeDetailSurface({
      activeId: '11111111-1111-1111-1111-111111111111',
      meme: null,
      loadState: 'error',
      error: new OrafoApiError(403, { code: 'forbidden', message: 'cross' }),
    });

    expect(empty.kind).toBe('empty');
    expect(denyList.kind).toBe('no-permission');
    expect(denyScope.kind).toBe('no-permission');
    expect(noHit.kind).toBe('no-hit');
    expect(denyRetrieve.kind).toBe('no-permission');
    expect(denyRetrieveScope.kind).toBe('no-permission');
    expect(denyDetail.kind).toBe('no-permission');

    expect(new Set([empty.kind, denyList.kind, noHit.kind]).size).toBe(3);
    expect(denyList.title).not.toBe(empty.title);
    expect(denyList.detail).toMatch(/不等于空库|不是空库/);
    expect(denyList.detail).toMatch(/no_hit|无命中/);
    expect(denyRetrieve.message).not.toBe(noHit.message);
    expect(denyRetrieve.message).toMatch(/无权|隔离/);
    expect(denyRetrieve.showHits).toBe(false);
    expect(denyRetrieve.modelInputSucceeded).toBe(false);
    expect(denyDetail.title).not.toBe(knowledgeManageCopy.emptyCorpusTitle);
    expect(denyDetail.detail).toMatch(/不等于检索无命中|no_hit/);
  });
});

describe('Batch20 hard DELETE + dedicated upload stub honesty', () => {
  it('keeps hard DELETE not_implemented distinct from permission and ordinary invalid', () => {
    const deny401 = knowledgeDeleteFailureMessage(new OrafoApiError(401, { code: 'unauthenticated', message: 'x' }));
    const deny403 = knowledgeDeleteFailureMessage(new OrafoApiError(403, { code: 'forbidden', message: 'x' }));
    const stub = knowledgeDeleteFailureMessage(new OrafoApiError(404, { code: 'not_implemented', message: 'delete stub' }));
    const bare404 = knowledgeDeleteFailureMessage(new OrafoApiError(404, { code: 'http_404', message: 'empty' }));
    const ordinaryInvalid = knowledgeDeleteFailureMessage(new OrafoApiError(400, { code: 'invalid_argument', message: 'x' }));
    const uncertain = knowledgeDeleteFailureMessage(new Error('network'));

    expect(deny401.kind).toBe('no-permission');
    expect(deny403.kind).toBe('no-permission');
    expect(stub.kind).toBe('not-implemented');
    expect(bare404.kind).toBe('not-implemented');
    expect(ordinaryInvalid.kind).toBe('invalid');
    expect(uncertain.kind).toBe('uncertain');

    expect(stub.message).toBe(knowledgeManageCopy.deleteNotImplemented);
    expect(bare404.message).toBe(knowledgeManageCopy.deleteNotImplemented);
    expect(ordinaryInvalid.message).toBe(knowledgeManageCopy.deleteCertainInvalid);
    expect(deny401.message).toBe(knowledgeManageCopy.deleteCertainForbidden);

    expect(stub.message).not.toBe(deny401.message);
    expect(stub.message).not.toBe(deny403.message);
    expect(stub.message).not.toBe(ordinaryInvalid.message);
    expect(stub.kind).not.toBe(deny401.kind);
    expect(stub.kind).not.toBe(ordinaryInvalid.kind);
    expect(stub.kind).not.toBe(uncertain.kind);

    // Never fake hard-delete success / permission denial for stub.
    expect(stub.message).toMatch(/尚未实现|not_implemented/);
    expect(stub.message).toMatch(/不要把 404 当作已删除成功/);
    expect(stub.message).not.toMatch(/已彻底删除|硬删除成功/);
    expect(deny401.message).toMatch(/不能归档|管理员/);
    expect(stub.message).not.toBe(knowledgeManageCopy.deleteCertainForbidden);
    expect(knowledgeUnimplementedManageNote('hard-delete')).toBe(knowledgeManageCopy.deleteNotImplemented);
    // Soft-archive stays wired separately — do not confuse with hard DELETE stub.
    expect(KNOWLEDGE_SOFT_ARCHIVE_UI_MODE).toBe('wired');
    expect(knowledgeSoftArchiveSurface().canSubmit).toBe(true);
    expect(knowledgeSoftArchiveSurface().note).toBe(knowledgeManageCopy.deleteNotHard);
  });

  it('keeps dedicated upload stub distinct from permission, ordinary invalid, and fake success (Batch18 retained)', () => {
    const deny401 = knowledgeUploadFailureMessage(new OrafoApiError(401, { code: 'unauthenticated', message: 'x' }));
    const deny403 = knowledgeUploadFailureMessage(new OrafoApiError(403, { code: 'forbidden', message: 'x' }));
    const stub = knowledgeUploadFailureMessage(new OrafoApiError(404, { code: 'not_implemented', message: 'upload stub' }));
    const ordinaryInvalid = knowledgeUploadFailureMessage(new OrafoApiError(400, { code: 'invalid_argument', message: 'x' }));
    const uncertain = knowledgeUploadFailureMessage(new Error('network'));

    expect(stub.kind).toBe('not-implemented');
    expect(deny401.kind).toBe('no-permission');
    expect(deny403.kind).toBe('no-permission');
    expect(ordinaryInvalid.kind).toBe('invalid');
    expect(uncertain.kind).toBe('uncertain');

    expect(stub.message).toBe(knowledgeManageCopy.uploadNotImplemented);
    expect(stub.message).not.toBe(deny401.message);
    expect(stub.message).not.toBe(ordinaryInvalid.message);
    expect(stub.message).toMatch(/不要把 404|不要把.*当作上传成功/);
    expect(stub.message).not.toBe(knowledgeManageCopy.uploadCertainForbidden);
    expect(deny401.message).toMatch(/不能修改|管理员/);
    expect(knowledgeUnimplementedManageNote('dedicated-upload')).toBe(knowledgeManageCopy.uploadNotImplemented);

    // stub ≠ fake success ≠ fake permission — kinds stay a distinct triple with uploadCertainForbidden / uploadCertainInvalid
    expect(new Set([stub.kind, deny401.kind, ordinaryInvalid.kind]).size).toBe(3);
  });
});



describe('Batch21 soft-archive + stub list/catalog refresh honesty', () => {
  it('soft-archive success drops active list ids; failure keeps list/catalog (no 假消失 / 假仍在)', () => {
    expect(KNOWLEDGE_SOFT_ARCHIVE_UI_MODE).toBe('wired');
    expect(knowledgeSoftArchiveSurface().canSubmit).toBe(true);

    const ok = knowledgeManageListCatalogHonesty('soft-archive-success');
    expect(ok.applyCatalogArchived).toBe(true);
    expect(ok.removeFromActiveList).toBe(true);
    expect(ok.listUnchanged).toBe(false);
    expect(ok.catalogUnchanged).toBe(false);
    expect(ok.claimSuccess).toBe(true);
    expect(ok.note).toBe(knowledgeManageCopy.softArchiveListRefreshUncertain);
    expect(ok.note).toMatch(/软归档已成功/);
    expect(ok.note).toMatch(/不要把列表未刷新当作归档失败/);

    const fail = knowledgeManageListCatalogHonesty('soft-archive-failure');
    expect(fail.applyCatalogArchived).toBe(false);
    expect(fail.removeFromActiveList).toBe(false);
    expect(fail.listUnchanged).toBe(true);
    expect(fail.catalogUnchanged).toBe(true);
    expect(fail.claimSuccess).toBe(false);
    expect(fail.note).toBe(knowledgeManageCopy.softArchiveFailedListRetained);
    expect(fail.note).toMatch(/保持原状/);
    expect(fail.note).toMatch(/假消失|不要把这次当作已归档成功/);

    const ids = ['a', 'b', 'c'];
    expect(knowledgeListIdsAfterManageHonesty(ids, 'b', ok, 'active')).toEqual(['a', 'c']);
    expect(knowledgeListIdsAfterManageHonesty(ids, 'b', fail, 'active')).toEqual(['a', 'b', 'c']);
    // Archived manage-view may show the soft-archived row after success.
    expect(knowledgeListIdsAfterManageHonesty(['a'], 'b', ok, 'archived')).toEqual(['a', 'b']);
    expect(knowledgeListIdsAfterManageHonesty(ids, 'b', fail, 'archived')).toEqual(ids);

    // Batch9–10 refresh-uncertain copy retained; mutation success ≠ list failure.
    expect(knowledgeManageCopy.softArchiveListRefreshUncertain).not.toMatch(/当作已删除成功|硬删除成功/);
    expect(knowledgeManageCopy.mutationListRefreshUncertain).toMatch(/不要把列表未刷新当作操作失败/);
  });

  it('hard DELETE / dedicated-upload stub outcomes leave list/catalog unchanged (no optimistic 假消失)', () => {
    const deleteStub = knowledgeDeleteFailureMessage(new OrafoApiError(404, { code: 'not_implemented', message: 'delete stub' }));
    const uploadStub = knowledgeUploadFailureMessage(new OrafoApiError(404, { code: 'not_implemented', message: 'upload stub' }));
    expect(deleteStub.kind).toBe('not-implemented');
    expect(uploadStub.kind).toBe('not-implemented');

    expect(knowledgeManageOutcomeFromStubFailure('hard-delete', deleteStub)).toBe('hard-delete-stub');
    expect(knowledgeManageOutcomeFromStubFailure('dedicated-upload', uploadStub)).toBe('dedicated-upload-stub');
    expect(knowledgeManageOutcomeFromStubFailure('hard-delete', { kind: 'no-permission' })).toBeNull();
    expect(knowledgeManageOutcomeFromStubFailure('dedicated-upload', { kind: 'invalid' })).toBeNull();

    const hard = knowledgeManageListCatalogHonesty('hard-delete-stub');
    const upload = knowledgeManageListCatalogHonesty('dedicated-upload-stub');
    for (const honesty of [hard, upload]) {
      expect(honesty.listUnchanged).toBe(true);
      expect(honesty.catalogUnchanged).toBe(true);
      expect(honesty.applyCatalogArchived).toBe(false);
      expect(honesty.removeFromActiveList).toBe(false);
      expect(honesty.claimSuccess).toBe(false);
      expect(honesty.note).toBe(knowledgeManageCopy.stubManageListUnchanged);
      expect(honesty.note).toMatch(/保持原状/);
      expect(honesty.note).toMatch(/假消失|不要假消失/);
      expect(honesty.note).toMatch(/已删除|已上传/);
    }

    const ids = ['keep-1', 'keep-2'];
    expect(knowledgeListIdsAfterManageHonesty(ids, 'keep-1', hard, 'active')).toEqual(ids);
    expect(knowledgeListIdsAfterManageHonesty(ids, 'keep-1', upload, 'active')).toEqual(ids);
    expect(knowledgeListIdsAfterManageHonesty(ids, 'keep-1', hard, 'archived')).toEqual(ids);

    // Stub kind honesty from Batch20 retained; soft-archive stays wired separately.
    expect(knowledgeUnimplementedManageNote('hard-delete')).toBe(knowledgeManageCopy.deleteNotImplemented);
    expect(knowledgeUnimplementedManageNote('dedicated-upload')).toBe(knowledgeManageCopy.uploadNotImplemented);
    expect(KNOWLEDGE_SOFT_ARCHIVE_UI_MODE).toBe('wired');
    expect(knowledgeSoftArchiveSurface().canSubmit).toBe(true);
  });
});

describe('Batch22 retrieve-chat entry honesty no_hit ≠ empty ≠ error ≠ 401/403', () => {
  it('keeps retrieve-chat no_hit / list empty / load-error / 401·403 mutually distinct (CLEAR-by-inventory lock)', () => {
    const noHit = knowledgeRetrieveSurface({
      query: '职场', loading: false,
      response: { ...hitResponse, status: 'no_hit', hits: [], matchedDocuments: 0, deniedOrUnknownMatched: 0, indexFailedMatched: 0 },
      error: null, submitted: true,
    });
    const empty = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: true,
    });
    const network = knowledgeRetrieveSurface({
      query: '职场', loading: false, response: null, error: new Error('network down'), submitted: true,
    });
    const deny401 = knowledgeRetrieveErrorSurface(new OrafoApiError(401, { code: 'unauthenticated', message: 'x' }));
    const deny403 = knowledgeRetrieveErrorSurface(new OrafoApiError(403, { code: 'forbidden', message: 'x' }));

    expect(noHit.kind).toBe('no-hit');
    expect(empty.kind).toBe('empty');
    expect(network.kind).toBe('load-error');
    expect(deny401.kind).toBe('no-permission');
    expect(deny403.kind).toBe('no-permission');
    expect(new Set([noHit.kind, empty.kind, network.kind, deny401.kind]).size).toBe(4);

    expect(noHit.message).toBe(knowledgeRetrieveCopy.noHit);
    expect(noHit.message).not.toBe(empty.detail);
    expect(noHit.message).not.toBe(network.message);
    expect(noHit.message).not.toBe(deny401.message);
    expect(network.message).toBe(knowledgeRetrieveCopy.loadError);
    expect(deny401.message).toBe(knowledgeRetrieveCopy.noPermission);
    expect(deny403.message).toBe(knowledgeRetrieveCopy.noPermission);

    expect(noHit.modelInputSucceeded).toBe(false);
    expect(network.modelInputSucceeded).toBe(false);
    expect(deny401.modelInputSucceeded).toBe(false);
    expect(noHit.showHits).toBe(false);
    expect(network.showHits).toBe(false);
    expect(deny401.showHits).toBe(false);

    // Cross-surface honesty retained from Batch6/16/19 — empty corpus ≠ retrieve no_hit ≠ deny.
    const corpusEmpty = knowledgeCorpusEmptyHonesty('empty-corpus');
    const corpusNoHit = knowledgeCorpusEmptyHonesty('no_hit');
    expect(corpusEmpty.label).toBe('空库');
    expect(corpusNoHit.label).toBe('检索无命中');
    expect(corpusEmpty.detail).not.toBe(corpusNoHit.detail);
    expect(knowledgeManageCopy.emptyCorpusVsRetrieveDetail).toMatch(/空库不等于检索无命中/);
    expect(knowledgeManageCopy.isolationForbiddenVsEmptyVsNoHit).toMatch(/forbidden|隔离|无权/);
    expect(knowledgeIsolationHonestyKinds()).toMatchObject({
      forbidden: 'no-permission', empty: 'empty', noHit: 'no-hit',
    });

    // B15–21 KEEP: network≠unavailable≠no_hit (B16/18); forbidden≠empty≠no_hit (B19).
    const unavailable = knowledgeRetrieveSurface({
      query: '职场', loading: false,
      response: { ...hitResponse, status: 'no_hit', hits: [], matchedDocuments: 0, deniedOrUnknownMatched: 0, indexFailedMatched: 2 },
      error: null, submitted: true,
    });
    expect(unavailable.kind).toBe('unavailable');
    expect(unavailable.kind).not.toBe(noHit.kind);
    expect(unavailable.kind).not.toBe(network.kind);
  });
});

describe('Batch23 knowledge detail/preview honesty + tip §8.1 KEEP', () => {
  it('keeps detail/preview empty ≠ load-error ≠ 401·403 mutually distinct (CLEAR-by-inventory lock)', () => {
    const empty = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: true,
    });
    const fail = knowledgeDetailSurface({
      activeId: 'm1', loadState: 'error', error: new Error('network down'),
    });
    const deny401 = knowledgeDetailSurface({
      activeId: 'm1',
      error: new OrafoApiError(401, { code: 'unauthenticated', message: 'x' }),
    });
    const deny403 = knowledgeDetailSurface({
      activeId: 'm1',
      error: new OrafoApiError(403, { code: 'forbidden', message: 'x' }),
    });
    const denyScope = knowledgeDetailSurface({
      activeId: 'm1',
      error: new OrafoApiError(401, { code: 'auth_scope_changed', message: 'scope' }),
    });
    const missing = knowledgeDetailSurface({
      activeId: 'm1',
      error: new OrafoApiError(404, { code: 'not_found', message: 'x' }),
    });
    const ready = knowledgeDetailSurface({ activeId: 'm1', meme: { id: 'm1' } });
    const loading = knowledgeDetailSurface({ activeId: 'm1', loadState: 'loading' });

    expect(empty.kind).toBe('empty');
    expect(fail.kind).toBe('load-error');
    expect(deny401.kind).toBe('no-permission');
    expect(deny403.kind).toBe('no-permission');
    expect(denyScope.kind).toBe('no-permission');
    expect(missing.kind).toBe('missing');
    expect(ready.kind).toBe('ready');
    expect(loading.kind).toBe('loading');
    expect(new Set([empty.kind, fail.kind, deny401.kind, missing.kind]).size).toBe(4);

    expect(fail.title).toBe(knowledgeManageCopy.detailLoadError);
    expect(deny401.title).toBe(knowledgeManageCopy.detailNoPermission);
    expect(deny403.title).toBe(knowledgeManageCopy.detailNoPermission);
    expect(fail.title).not.toBe(empty.title);
    expect(deny401.title).not.toBe(empty.title);
    expect(fail.title).not.toBe(knowledgeManageCopy.emptyCorpusTitle);
    expect(deny401.title).not.toBe(knowledgeManageCopy.emptyCorpusTitle);
    expect(fail.detail).toMatch(/不是空库/);
    expect(deny401.detail).toMatch(/不是空库/);
    expect(fail.detail).not.toBe(deny401.detail);
    expect(missing.detail).toMatch(/不等于空库|不是空库|不等于检索无命中/);

    // Preview pane must not collapse ready detail into empty-corpus or deny copy.
    expect(ready.title).toBe('');
    expect(ready.kind).not.toBe(empty.kind);
    expect(ready.kind).not.toBe(fail.kind);
    expect(ready.kind).not.toBe(deny401.kind);

    // B6/17/19 KEEP adjacency: empty parts honesty ≠ load-error ≠ no-permission.
    expect(knowledgeManageCopy.detailEmptyPartsNote).toMatch(/待补充|不是检索无命中/);
    expect(knowledgeManageCopy.detailEmptyPartsNote).not.toBe(fail.detail);
    expect(knowledgeManageCopy.detailEmptyPartsNote).not.toBe(deny401.detail);
  });

  it('KEEPs Batch15 tip §8.1 stow for KL #11 + CRH #19 (no always-on residual)', () => {
    const fs = require('node:fs') as typeof import('node:fs');
    const path = require('node:path') as typeof import('node:path');
    const root = path.resolve(__dirname, '../../components');
    const kl = fs.readFileSync(path.join(root, 'knowledge-library.tsx'), 'utf8');
    const crh = fs.readFileSync(path.join(root, 'creation-resource-hub.tsx'), 'utf8');

    for (const tip of [
      'knowledge-heading-tip',
      'knowledge-upload-tip',
      'knowledge-retrieve-purpose-tip',
      'knowledge-create-tip',
    ]) {
      expect(kl).toContain(`details className="${tip}"`);
    }
    expect(kl).toMatch(/details className="knowledge-heading-tip"[\s\S]*knowledge-entry-note/);
    expect(kl).toMatch(/details className="knowledge-upload-tip"[\s\S]*knowledge-upload-unimplemented-note/);
    expect(kl).toMatch(/details className="knowledge-retrieve-purpose-tip"[\s\S]*knowledge-retrieve-purpose-note/);
    expect(crh).toContain('details className="crh-entry-tip"');
    expect(crh).toMatch(/details className="crh-entry-tip"[\s\S]*crh-entry-note/);

    // Always-on process tips must stay inside details — no bare heading subtitle chrome.
    expect(kl).not.toMatch(/<h1>[^<]*<\/h1>\s*<p className="knowledge-entry-note"/);
  });
});


describe('Batch24 list filter/search empty honesty filter-empty ≠ empty ≠ load-error ≠ 401/403', () => {
  it('keeps filter-empty / search-empty ≠ true empty ≠ load-error ≠ no-permission (CLEAR-by-inventory lock)', () => {
    const empty = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: true,
    });
    const searchFiltered = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '不存在的搜索词', filterAll: true,
    });
    const statusFiltered = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: false,
    });
    const clientFiltered = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: true, clientFiltersActive: true,
    });
    const archived = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: false, filterArchived: true,
    });
    const fail = knowledgeLibraryListSurface({
      loadState: 'error', hasData: false, visibleCount: 0, query: '仍在搜索框', filterAll: true, error: new Error('network'),
    });
    const deny401 = knowledgeLibraryListSurface({
      loadState: 'error', hasData: false, visibleCount: 0, query: '仍在搜索框', filterAll: true,
      error: new OrafoApiError(401, { code: 'unauthenticated', message: 'x' }),
    });
    const deny403 = knowledgeLibraryListSurface({
      loadState: 'error', hasData: false, visibleCount: 0, query: '', filterAll: true, clientFiltersActive: true,
      error: new OrafoApiError(403, { code: 'forbidden', message: 'x' }),
    });
    const denyScope = knowledgeLibraryListSurface({
      loadState: 'no-permission', hasData: false, visibleCount: 0, query: 'x', filterAll: true,
      error: new OrafoApiError(401, { code: 'auth_scope_changed', message: 'scope' }),
    });

    // Goal 1: filter/search empty ≠ true empty library
    expect(empty.kind).toBe('empty');
    expect(searchFiltered.kind).toBe('filtered-empty');
    expect(statusFiltered.kind).toBe('filtered-empty');
    expect(clientFiltered.kind).toBe('filtered-empty');
    expect(searchFiltered.kind).not.toBe(empty.kind);
    expect(statusFiltered.kind).not.toBe(empty.kind);
    expect(clientFiltered.kind).not.toBe(empty.kind);
    expect(searchFiltered.title).not.toBe(knowledgeManageCopy.emptyCorpusTitle);
    expect(statusFiltered.title).not.toBe(knowledgeManageCopy.emptyCorpusTitle);
    expect(clientFiltered.title).not.toBe(knowledgeManageCopy.emptyCorpusTitle);

    // Search-empty is not a separate kind from filter-empty; it must still ≠ fail/deny.
    expect(searchFiltered.kind).toBe(statusFiltered.kind);
    expect(searchFiltered.title).toBe(knowledgeManageCopy.filteredEmptyTitle);
    expect(statusFiltered.title).toBe(knowledgeManageCopy.filteredStatusEmptyTitle);
    expect(knowledgeManageCopy.filteredEmptyDetail).toMatch(/不等于空库/);
    expect(knowledgeManageCopy.filteredStatusEmptyDetail).toMatch(/不等于空库/);

    // Goals 2–3: filter-empty ≠ load-error / network ≠ 401/403 no-permission
    expect(fail.kind).toBe('load-error');
    expect(deny401.kind).toBe('no-permission');
    expect(deny403.kind).toBe('no-permission');
    expect(denyScope.kind).toBe('no-permission');
    expect(searchFiltered.kind).not.toBe(fail.kind);
    expect(searchFiltered.kind).not.toBe(deny401.kind);
    expect(clientFiltered.kind).not.toBe(fail.kind);
    expect(clientFiltered.kind).not.toBe(deny403.kind);
    expect(searchFiltered.title).not.toBe(knowledgeManageCopy.listLoadError);
    expect(searchFiltered.title).not.toBe(knowledgeManageCopy.listNoPermission);
    expect(clientFiltered.title).not.toBe(knowledgeManageCopy.listLoadError);
    expect(clientFiltered.title).not.toBe(knowledgeManageCopy.listNoPermission);
    expect(fail.title).toBe(knowledgeManageCopy.listLoadError);
    expect(deny401.title).toBe(knowledgeManageCopy.listNoPermission);

    // Active query/client filters must not mask deny/load-error when loadState is error/no-permission.
    expect(fail.kind).not.toBe('filtered-empty');
    expect(deny401.kind).not.toBe('filtered-empty');
    expect(deny403.kind).not.toBe('filtered-empty');

    // Archived manage-view stays its own kind (Batch12 KEEP); still ≠ fail/deny.
    expect(archived.kind).toBe('archived-empty');
    expect(archived.kind).not.toBe(searchFiltered.kind);
    expect(archived.kind).not.toBe(fail.kind);
    expect(archived.kind).not.toBe(deny401.kind);

    const kinds = [empty.kind, searchFiltered.kind, archived.kind, fail.kind, deny401.kind];
    expect(new Set(kinds).size).toBe(5);
  });
});

describe('Batch25 document ingest/index status honesty pending ≠ failed ≠ ready ≠ unknown', () => {
  it('maps pending/failed/ready/unknown distinctly and never fakes ready', () => {
    const pendingImport = knowledgeDocumentIndexStatus({ importIntentPending: true, modelInputStatus: 'allowed' });
    const pendingOp = knowledgeDocumentIndexStatus({ permissionOpPending: true, modelInputStatus: 'allowed' });
    const failed = knowledgeDocumentIndexStatus({ indexBuildFailed: true, modelInputStatus: 'allowed' });
    const ready = knowledgeDocumentIndexStatus({ modelInputStatus: 'allowed', modelInputValidUntil: '2099-01-01T00:00:00.000Z' });
    const unknownNull = knowledgeDocumentIndexStatus({});
    const unknownRevoked = knowledgeDocumentIndexStatus({ modelInputStatus: 'revoked' });
    const unknownPerm = knowledgeDocumentIndexStatus({ modelInputStatus: 'unknown' });
    const expiredAllowed = knowledgeDocumentIndexStatus({ modelInputStatus: 'allowed', modelInputValidUntil: '2000-01-01T00:00:00.000Z' });

    expect(pendingImport.kind).toBe('pending');
    expect(pendingOp.kind).toBe('pending');
    expect(failed.kind).toBe('failed');
    expect(ready.kind).toBe('ready');
    expect(unknownNull.kind).toBe('unknown');
    expect(unknownRevoked.kind).toBe('unknown');
    expect(unknownPerm.kind).toBe('unknown');
    expect(expiredAllowed.kind).toBe('unknown');

    // pending wins over allowed (never fake ready while import/op unresolved)
    expect(pendingImport.kind).not.toBe('ready');
    expect(pendingOp.kind).not.toBe('ready');
    // failed never hides as ready
    expect(failed.kind).not.toBe('ready');
    expect(failed.label).not.toBe(ready.label);
    // unknown never looks like ready
    expect(unknownNull.kind).not.toBe('ready');
    expect(unknownRevoked.label).not.toBe(ready.label);
    expect(expiredAllowed.kind).not.toBe('ready');

    const kinds = [pendingImport.kind, failed.kind, ready.kind, unknownNull.kind];
    expect(new Set(kinds).size).toBe(4);
    expect(pendingImport.label).toBe(knowledgeManageCopy.indexStatusPending);
    expect(failed.label).toBe(knowledgeManageCopy.indexStatusFailed);
    expect(ready.label).toBe(knowledgeManageCopy.indexStatusReady);
    expect(unknownNull.label).toBe(knowledgeManageCopy.indexStatusUnknown);
    expect(pendingImport.note).toMatch(/pending|待确认|不等于已入库成功/);
    expect(failed.note).toMatch(/failed|knowledge_unavailable|不是 ready/);
    expect(ready.note).toMatch(/Track A|durable|不是向量/);
    expect(unknownNull.note).toMatch(/unknown|不得显示成 ready|index-status|401\/403|读取失败/);

    // Labels mutually distinct
    expect(new Set([pendingImport.label, failed.label, ready.label, unknownNull.label]).size).toBe(4);

    // Priority: pending over failed when both signaled? pending first by design (unresolved op)
    expect(knowledgeDocumentIndexStatus({ importIntentPending: true, indexBuildFailed: true }).kind).toBe('pending');
    // failed over ready claim
    expect(knowledgeDocumentIndexStatus({ indexBuildFailed: true, modelInputStatus: 'allowed' }).kind).toBe('failed');
  });
});

describe('Batch26 retrieve-chat citation/source chip honesty missing ≠ open-unavailable ≠ opened', () => {
  it('distinguishes missing citations, broken/unavailable open, and successful open without inventing links', () => {
    // Detail source chips (Batch18 KEEP): missing ≠ link-unavailable ≠ ready; never invent URLs.
    expect(knowledgeCitationSurface([])).toMatchObject({ kind: 'missing', showLinks: false });
    expect(knowledgeCitationSurface([{ url: 'javascript:alert(1)', title: 'x' }])).toMatchObject({
      kind: 'link-unavailable', showLinks: false,
    });
    expect(knowledgeCitationSurface([{ url: 'https://example.com/a', title: '示例' }])).toMatchObject({
      kind: 'ready', showLinks: true,
    });
    expect(knowledgeCitationCopy.openUnavailable).toMatch(/不等于缺少引用|不等于已成功打开/);
    expect(knowledgeCitationCopy.opened).toMatch(/已打开|详情/);
    expect(knowledgeCitationCopy.opening).toMatch(/正在打开/);

    const incomplete = knowledgeRetrieveCitationChipSurface({ reference: { knowledgeId: '   ' } });
    expect(incomplete).toMatchObject({
      kind: 'incomplete-reference', canOpenDetail: false, showOpenButton: false,
      message: knowledgeCitationCopy.incompleteReference,
    });

    const openable = knowledgeRetrieveCitationChipSurface(hitResponse.hits[0], { activeId: null, detailLoadState: 'idle' });
    expect(openable).toMatchObject({ kind: 'openable', canOpenDetail: true, showOpenButton: true, message: null });

    const kid = hitResponse.hits[0].reference.knowledgeId;
    const opening = knowledgeRetrieveCitationChipSurface(hitResponse.hits[0], { activeId: kid, detailLoadState: 'loading' });
    const opened = knowledgeRetrieveCitationChipSurface(hitResponse.hits[0], { activeId: kid, detailLoadState: 'ready' });
    const openFailMissing = knowledgeRetrieveCitationChipSurface(hitResponse.hits[0], { activeId: kid, detailLoadState: 'missing' });
    const openFailError = knowledgeRetrieveCitationChipSurface(hitResponse.hits[0], { activeId: kid, detailLoadState: 'error' });
    const openFailDeny = knowledgeRetrieveCitationChipSurface(hitResponse.hits[0], { activeId: kid, detailLoadState: 'no-permission' });

    expect(opening.kind).toBe('opening');
    expect(opening.showOpenButton).toBe(false);
    expect(opening.message).toBe(knowledgeCitationCopy.opening);
    expect(opened.kind).toBe('opened');
    expect(opened.showOpenButton).toBe(true);
    expect(opened.message).toBe(knowledgeCitationCopy.opened);
    expect(openFailMissing.kind).toBe('open-unavailable');
    expect(openFailError.kind).toBe('open-unavailable');
    expect(openFailDeny.kind).toBe('open-unavailable');
    expect(openFailMissing.message).toBe(knowledgeCitationCopy.openUnavailable);
    expect(openFailMissing.showOpenButton).toBe(true);

    // Goal: missing citations ≠ broken/unavailable open ≠ successful open
    expect(new Set([incomplete.kind, openFailMissing.kind, opened.kind]).size).toBe(3);
    expect(incomplete.kind).not.toBe(openFailMissing.kind);
    expect(incomplete.kind).not.toBe(opened.kind);
    expect(openFailMissing.kind).not.toBe(opened.kind);
    expect(incomplete.message).not.toBe(openFailMissing.message);
    expect(openFailMissing.message).not.toBe(opened.message);

    // Never invent success for incomplete or failed open
    expect(incomplete.showOpenButton).toBe(false);
    expect(openFailMissing.kind).not.toBe('opened');
    expect(opening.kind).not.toBe('opened');
    expect(openable.kind).not.toBe('opened');

    // Unrelated active detail must not mark another hit as opened/failed
    const otherActive = knowledgeRetrieveCitationChipSurface(hitResponse.hits[0], {
      activeId: 'other-id', detailLoadState: 'ready',
    });
    expect(otherActive.kind).toBe('openable');

    // Batch18 base helper KEEP
    expect(knowledgeRetrieveHitCitationSurface(hitResponse.hits[0]).kind).toBe('ready');
    expect(knowledgeRetrieveHitCitationSurface({ reference: { knowledgeId: '' } }).kind).toBe('incomplete-reference');
  });
});

describe('Batch27 Track A not-implemented consume DELETE / upload / libraries', () => {
  it('maps hard DELETE / dedicated upload / libraries 404 not_implemented to kind not-implemented; empty ≠ load-error ≠ no-permission ≠ not-implemented', () => {
    const deleteStub = knowledgeDeleteFailureMessage(new OrafoApiError(404, { code: 'not_implemented', message: 'delete stub' }));
    const uploadStub = knowledgeUploadFailureMessage(new OrafoApiError(404, { code: 'not_implemented', message: 'upload stub' }));
    const librariesStub = knowledgeLibrariesFailureMessage(new OrafoApiError(404, { code: 'not_implemented', message: 'libraries stub' }));

    expect(deleteStub.kind).toBe('not-implemented');
    expect(uploadStub.kind).toBe('not-implemented');
    expect(librariesStub.kind).toBe('not-implemented');
    expect(deleteStub.message).toBe(knowledgeManageCopy.deleteNotImplemented);
    expect(uploadStub.message).toBe(knowledgeManageCopy.uploadNotImplemented);
    expect(librariesStub.message).toBe(knowledgeManageCopy.librariesNotImplemented);

    const librariesDeny401 = knowledgeLibrariesFailureMessage(new OrafoApiError(401, { code: 'unauthenticated', message: 'x' }));
    const librariesDeny403 = knowledgeLibrariesFailureMessage(new OrafoApiError(403, { code: 'forbidden', message: 'x' }));
    const librariesNetwork = knowledgeLibrariesFailureMessage(new Error('network'));
    expect(librariesDeny401.kind).toBe('no-permission');
    expect(librariesDeny403.kind).toBe('no-permission');
    expect(librariesNetwork.kind).toBe('uncertain');
    expect(librariesStub.kind).not.toBe(librariesDeny401.kind);
    expect(librariesStub.message).not.toBe(librariesDeny401.message);
    expect(librariesStub.message).not.toBe(librariesNetwork.message);

    // Selector surface: idle default = not-implemented (Track A stub); never fake-enable
    const idle = knowledgeLibrariesSelectorSurface({ loadState: 'idle' });
    expect(idle.kind).toBe('not-implemented');
    expect(idle.canSelect).toBe(false);
    expect(idle.showSelector).toBe(false);

    const stubSurface = knowledgeLibrariesSelectorSurface({
      loadState: 'error',
      error: new OrafoApiError(404, { code: 'not_implemented', message: 'libraries stub' }),
    });
    expect(stubSurface.kind).toBe('not-implemented');
    expect(stubSurface.canSelect).toBe(false);
    expect(stubSurface.showSelector).toBe(false);
    expect(stubSurface.detail).toBe(knowledgeManageCopy.librariesNotImplemented);

    const denySurface = knowledgeLibrariesSelectorSurface({
      loadState: 'error',
      error: new OrafoApiError(403, { code: 'forbidden', message: 'x' }),
    });
    expect(denySurface.kind).toBe('no-permission');
    expect(denySurface.canSelect).toBe(false);
    expect(denySurface.detail).toBe(knowledgeManageCopy.librariesNoPermission);

    const loadErrorSurface = knowledgeLibrariesSelectorSurface({
      loadState: 'error',
      error: new Error('network'),
    });
    expect(loadErrorSurface.kind).toBe('load-error');
    expect(loadErrorSurface.canSelect).toBe(false);
    expect(loadErrorSurface.detail).toBe(knowledgeManageCopy.librariesLoadError);

    const emptySurface = knowledgeLibrariesSelectorSurface({ loadState: 'ready', items: [] });
    expect(emptySurface.kind).toBe('empty');
    expect(emptySurface.canSelect).toBe(false);
    expect(emptySurface.detail).toBe(knowledgeManageCopy.librariesEmpty);

    // Goal distinctions: empty ≠ load-error ≠ no-permission ≠ not-implemented
    expect(new Set([emptySurface.kind, loadErrorSurface.kind, denySurface.kind, stubSurface.kind]).size).toBe(4);
    expect(emptySurface.detail).not.toBe(stubSurface.detail);
    expect(emptySurface.detail).not.toBe(denySurface.detail);
    expect(emptySurface.detail).not.toBe(loadErrorSurface.detail);
    expect(stubSurface.detail).not.toBe(denySurface.detail);
    expect(stubSurface.detail).toMatch(/not_implemented|尚未实现/);
    expect(stubSurface.detail).toMatch(/不要把 404 当作已切换|不要.*假启用/);

    // Notes + stub outcomes leave list/catalog unchanged; never claim success
    expect(knowledgeUnimplementedManageNote('hard-delete')).toBe(knowledgeManageCopy.deleteNotImplemented);
    expect(knowledgeUnimplementedManageNote('dedicated-upload')).toBe(knowledgeManageCopy.uploadNotImplemented);
    expect(knowledgeUnimplementedManageNote('multi-library')).toBe(knowledgeManageCopy.librariesNotImplemented);

    expect(knowledgeManageOutcomeFromStubFailure('hard-delete', deleteStub)).toBe('hard-delete-stub');
    expect(knowledgeManageOutcomeFromStubFailure('dedicated-upload', uploadStub)).toBe('dedicated-upload-stub');
    expect(knowledgeManageOutcomeFromStubFailure('multi-library', librariesStub)).toBe('libraries-stub');
    expect(knowledgeManageOutcomeFromStubFailure('multi-library', { kind: 'no-permission' })).toBeNull();

    const librariesHonesty = knowledgeManageListCatalogHonesty('libraries-stub');
    expect(librariesHonesty.listUnchanged).toBe(true);
    expect(librariesHonesty.catalogUnchanged).toBe(true);
    expect(librariesHonesty.claimSuccess).toBe(false);
    expect(librariesHonesty.note).toBe(knowledgeManageCopy.librariesStubListUnchanged);

    // Soft-archive stays WIRE separately; B20 DELETE/upload stub kinds KEEP
    expect(KNOWLEDGE_SOFT_ARCHIVE_UI_MODE).toBe('wired');
    expect(knowledgeSoftArchiveSurface().canSubmit).toBe(true);
    expect(knowledgeDeleteFailureMessage(new OrafoApiError(401, { code: 'unauthenticated', message: 'x' })).kind).toBe('no-permission');
    expect(knowledgeUploadFailureMessage(new OrafoApiError(403, { code: 'forbidden', message: 'x' })).kind).toBe('no-permission');

    // UI entry must expose libraries honesty strip + stub tips (never enabled selector)
    const fs = require('node:fs') as typeof import('node:fs');
    const path = require('node:path') as typeof import('node:path');
    const kl = fs.readFileSync(path.resolve(__dirname, '../../components/knowledge-library.tsx'), 'utf8');
    expect(kl).toMatch(/knowledge-libraries-selector-honesty/);
    expect(kl).toMatch(/data-libraries-kind=\{librariesSurface\.kind\}/);
    expect(kl).toMatch(/data-manage-stub="multi-library"/);
    expect(kl).toMatch(/knowledgeLibrariesSelectorSurface/);
    expect(kl).toMatch(/切换知识库（未实现）/);
    expect(kl).toMatch(/disabled aria-disabled="true"/);
  });
});

describe('Batch28 bind Track A index-status API ready ≠ failed ≠ unknown (no fake pending queue)', () => {
  it('binds API ready|failed|unknown; client pending stays client-owned; fetch failures ≠ index unknown/failed ≠ empty; never invents pending from API', () => {
    const ready = knowledgeDocumentIndexStatusBound({
      apiLoadState: 'ready',
      api: { status: 'ready', kind: 'ready', evidence: 'durable_chunks', chunkCount: 2 },
    });
    const failed = knowledgeDocumentIndexStatusBound({
      apiLoadState: 'ready',
      api: { status: 'failed', kind: 'failed', evidence: 'allowed_without_chunks', chunkCount: 0 },
    });
    const unknown = knowledgeDocumentIndexStatusBound({
      apiLoadState: 'ready',
      api: { status: 'unknown', kind: 'unknown', evidence: 'no_current_model_input', chunkCount: 0 },
    });
    expect(ready.kind).toBe('ready');
    expect(failed.kind).toBe('failed');
    expect(unknown.kind).toBe('unknown');
    expect(ready.source).toBe('api');
    expect(failed.source).toBe('api');
    expect(unknown.source).toBe('api');
    expect(ready.note).toMatch(/durable|chunkCount|index-status/);
    expect(new Set([ready.kind, failed.kind, unknown.kind]).size).toBe(3);
    expect(ready.label).not.toBe(failed.label);
    expect(failed.label).not.toBe(unknown.label);
    expect(ready.kind).not.toBe('pending');
    expect(failed.kind).not.toBe('pending');
    expect(unknown.kind).not.toBe('pending');

    // API claiming pending must NOT invent pending UX / queue poll — coerce unknown
    const apiPendingCoerced = knowledgeDocumentIndexStatusBound({
      apiLoadState: 'ready',
      api: { status: 'pending', kind: 'pending', evidence: 'x', chunkCount: 0 },
    });
    expect(apiPendingCoerced.kind).toBe('unknown');
    expect(apiPendingCoerced.kind).not.toBe('pending');
    expect(apiPendingCoerced.source).toBe('api');

    // Client-owned pending still allowed (import/op); not from API queue
    const clientPending = knowledgeDocumentIndexStatusBound({
      importIntentPending: true,
      apiLoadState: 'ready',
      api: { status: 'ready', kind: 'ready', evidence: 'durable_chunks', chunkCount: 3 },
    });
    expect(clientPending.kind).toBe('pending');
    expect(clientPending.source).toBe('client-pending');
    expect(clientPending.note).toMatch(/client-owned|永不发出 pending|无异步入库队列/);

    const loading = knowledgeDocumentIndexStatusBound({ apiLoadState: 'loading' });
    expect(loading.kind).toBe('unknown');
    expect(loading.source).toBe('loading');
    expect(loading.kind).not.toBe('pending');
    expect(loading.note).toMatch(/不等于 pending|不要轮询/);

    const deny = knowledgeIndexStatusFailureMessage(new OrafoApiError(403, { code: 'forbidden', message: 'x' }));
    const unauth = knowledgeIndexStatusFailureMessage(new OrafoApiError(401, { code: 'unauthenticated', message: 'x' }));
    const missing = knowledgeIndexStatusFailureMessage(new OrafoApiError(404, { code: 'not_found', message: 'x' }));
    const stub = knowledgeIndexStatusFailureMessage(new OrafoApiError(404, { code: 'not_implemented', message: 'x' }));
    const network = knowledgeIndexStatusFailureMessage(new Error('network'));
    expect(deny.kind).toBe('no-permission');
    expect(unauth.kind).toBe('no-permission');
    expect(missing.kind).toBe('missing');
    expect(stub.kind).toBe('not-implemented');
    expect(network.kind).toBe('uncertain');
    // empty≠错≠401/403≠not-implemented — and ≠ index unknown/failed
    expect(new Set([deny.kind, missing.kind, stub.kind, network.kind]).size).toBe(4);
    expect(deny.message).not.toBe(stub.message);
    expect(deny.message).not.toBe(network.message);
    expect(deny.message).toMatch(/401\/403|无权/);
    expect(stub.message).toMatch(/not_implemented/);
    expect(network.message).toMatch(/网络|暂时没有读出来/);
    expect(deny.message).toMatch(/不是 empty|不是 index unknown\/failed/);
    expect(failed.note).not.toBe(deny.message);
    expect(unknown.note).not.toBe(deny.message);

    const fetchDeny = knowledgeDocumentIndexStatusBound({
      apiLoadState: 'error',
      apiError: new OrafoApiError(403, { code: 'forbidden', message: 'x' }),
    });
    expect(fetchDeny.kind).toBe('unknown'); // badge stays unknown — not index failed
    expect(fetchDeny.kind).not.toBe('failed');
    expect(fetchDeny.kind).not.toBe('pending');
    expect(fetchDeny.source).toBe('fetch-failure');
    expect(fetchDeny.fetchFailureKind).toBe('no-permission');
    expect(fetchDeny.note).toBe(deny.message);

    const fetchStub = knowledgeDocumentIndexStatusBound({
      apiLoadState: 'error',
      apiError: new OrafoApiError(404, { code: 'not_implemented', message: 'x' }),
    });
    expect(fetchStub.fetchFailureKind).toBe('not-implemented');
    expect(fetchStub.kind).not.toBe('failed');
    expect(fetchStub.kind).not.toBe('pending');

    // B25 derived KEEP as fallback when idle
    const derivedReady = knowledgeDocumentIndexStatusBound({
      apiLoadState: 'idle',
      derived: { modelInputStatus: 'allowed', modelInputValidUntil: '2099-01-01T00:00:00.000Z' },
    });
    expect(derivedReady.source).toBe('derived-fallback');
    expect(derivedReady.kind).toBe('ready');
    expect(knowledgeDocumentIndexStatus({ modelInputStatus: 'allowed', modelInputValidUntil: '2099-01-01T00:00:00.000Z' }).kind).toBe('ready');

    // UI fs locks: list/detail bind API + no queue poll markers
    const fs = require('node:fs') as typeof import('node:fs');
    const path = require('node:path') as typeof import('node:path');
    const kl = fs.readFileSync(path.resolve(__dirname, '../../components/knowledge-library.tsx'), 'utf8');
    expect(kl).toMatch(/knowledge\.indexStatus/);
    expect(kl).toMatch(/knowledgeDocumentIndexStatusBound/);
    expect(kl).toMatch(/data-index-status-source/);
    expect(kl).toMatch(/data-index-status-fetch/);
    expect(kl).toMatch(/No pending-queue polling|never poll a fake pending queue|one-shot/);
    expect(kl).not.toMatch(/setInterval\([^\)]*indexStatus/);
  });
});


describe('Batch29 Track A not-implemented consume POST reindex', () => {
  it('maps reindex 404 not_implemented to kind not-implemented; empty ≠ load-error ≠ no-permission ≠ not-implemented; never canSubmit', () => {
    const stub = knowledgeReindexFailureMessage(new OrafoApiError(404, { code: 'not_implemented', message: 'reindex stub' }));
    const deny401 = knowledgeReindexFailureMessage(new OrafoApiError(401, { code: 'unauthenticated', message: 'x' }));
    const deny403 = knowledgeReindexFailureMessage(new OrafoApiError(403, { code: 'forbidden', message: 'x' }));
    const network = knowledgeReindexFailureMessage(new Error('network'));
    const invalid = knowledgeReindexFailureMessage(new OrafoApiError(422, { code: 'invalid_argument', message: 'x' }));

    expect(stub.kind).toBe('not-implemented');
    expect(stub.message).toBe(knowledgeManageCopy.reindexNotImplemented);
    expect(deny401.kind).toBe('no-permission');
    expect(deny403.kind).toBe('no-permission');
    expect(deny401.message).toBe(knowledgeManageCopy.reindexNoPermission);
    expect(network.kind).toBe('uncertain');
    expect(network.message).toBe(knowledgeManageCopy.reindexUncertain);
    expect(invalid.kind).toBe('invalid');
    expect(invalid.message).toBe(knowledgeManageCopy.reindexLoadError);

    expect(stub.kind).not.toBe(deny401.kind);
    expect(stub.message).not.toBe(deny401.message);
    expect(stub.message).not.toBe(network.message);
    expect(stub.message).toMatch(/not_implemented|未实现/);
    expect(stub.message).toMatch(/不要把 404 当作已排队|假启用|假异步队列/);

    // Entry surface: idle default = not-implemented (Track A stub); never fake-enable / fake-queue
    const idle = knowledgeReindexEntrySurface({ loadState: 'idle' });
    expect(idle.kind).toBe('not-implemented');
    expect(idle.canSubmit).toBe(false);
    expect(idle.buttonLabel).toBe(knowledgeManageCopy.reindexButtonDisabled);
    expect(idle.detail).toBe(knowledgeManageCopy.reindexNotImplemented);

    const stubSurface = knowledgeReindexEntrySurface({
      loadState: 'error',
      error: new OrafoApiError(404, { code: 'not_implemented', message: 'reindex stub' }),
    });
    expect(stubSurface.kind).toBe('not-implemented');
    expect(stubSurface.canSubmit).toBe(false);
    expect(stubSurface.detail).toBe(knowledgeManageCopy.reindexNotImplemented);

    const denySurface = knowledgeReindexEntrySurface({
      loadState: 'error',
      error: new OrafoApiError(403, { code: 'forbidden', message: 'x' }),
    });
    expect(denySurface.kind).toBe('no-permission');
    expect(denySurface.canSubmit).toBe(false);
    expect(denySurface.detail).toBe(knowledgeManageCopy.reindexNoPermission);

    const loadErrorSurface = knowledgeReindexEntrySurface({
      loadState: 'error',
      error: new Error('network'),
    });
    expect(loadErrorSurface.kind).toBe('load-error');
    expect(loadErrorSurface.canSubmit).toBe(false);
    expect(loadErrorSurface.detail).toBe(knowledgeManageCopy.reindexLoadError);

    const loading = knowledgeReindexEntrySurface({ loadState: 'loading' });
    expect(loading.kind).toBe('loading');
    expect(loading.canSubmit).toBe(false);

    // ready state still canSubmit false until Track A implements
    const readyLocked = knowledgeReindexEntrySurface({ loadState: 'ready' });
    expect(readyLocked.canSubmit).toBe(false);

    // Goal distinctions: load-error ≠ no-permission ≠ not-implemented (empty list is catalog, not reindex entry)
    expect(new Set([loadErrorSurface.kind, denySurface.kind, stubSurface.kind, idle.kind]).size).toBe(3); // idle+stub share not-implemented
    expect(stubSurface.detail).not.toBe(denySurface.detail);
    expect(stubSurface.detail).not.toBe(loadErrorSurface.detail);
    expect(denySurface.detail).not.toBe(loadErrorSurface.detail);

    expect(knowledgeUnimplementedManageNote('document-reindex')).toBe(knowledgeManageCopy.reindexNotImplemented);
    expect(knowledgeManageOutcomeFromStubFailure('document-reindex', stub)).toBe('reindex-stub');

    // empty catalog honesty remains distinct from reindex stub copy
    expect(knowledgeManageCopy.reindexEmptyVsStubNote).toMatch(/空库|empty|不等于|not-implemented/);
    expect(knowledgeManageCopy.reindexStubListUnchanged).toMatch(/列表|index-status|假排队|未实现/);

    // UI fs locks: disabled reindex entry + manage tip; no fake queue success
    const fs = require('node:fs') as typeof import('node:fs');
    const path = require('node:path') as typeof import('node:path');
    const kl = fs.readFileSync(path.resolve(__dirname, '../../components/knowledge-library.tsx'), 'utf8');
    expect(kl).toMatch(/knowledgeReindexEntrySurface/);
    expect(kl).toMatch(/data-manage-stub="document-reindex"/);
    expect(kl).toMatch(/data-reindex-kind/);
    expect(kl).toMatch(/data-reindex-can-submit/);
    expect(kl).toMatch(/knowledge-reindex-entry-disabled/);
    expect(kl).not.toMatch(/reindexQueued|reindexSuccess|setInterval\([^\)]*reindex/);

    const clientSrc = fs.readFileSync(path.resolve(__dirname, './knowledge.ts'), 'utf8');
    expect(clientSrc).toMatch(/reindex:\s*\(id:\s*string\)\s*=>\s*http\.request/);
    expect(clientSrc).toMatch(/\/knowledge\/memes\/\$\{encodeURIComponent\(id\)\}\/reindex/);
  });
});


describe('Batch30 Track A not-implemented consume GET chunks', () => {
  it('maps chunks 404 not_implemented to kind not-implemented; empty ≠ load-error ≠ no-permission ≠ not-implemented; never invent rows/paging', () => {
    const stub = knowledgeChunksFailureMessage(new OrafoApiError(404, { code: 'not_implemented', message: 'chunks stub' }));
    const deny401 = knowledgeChunksFailureMessage(new OrafoApiError(401, { code: 'unauthenticated', message: 'x' }));
    const deny403 = knowledgeChunksFailureMessage(new OrafoApiError(403, { code: 'forbidden', message: 'x' }));
    const network = knowledgeChunksFailureMessage(new Error('network'));
    const invalid = knowledgeChunksFailureMessage(new OrafoApiError(422, { code: 'invalid_argument', message: 'x' }));

    expect(stub.kind).toBe('not-implemented');
    expect(stub.message).toBe(knowledgeManageCopy.chunksNotImplemented);
    expect(deny401.kind).toBe('no-permission');
    expect(deny403.kind).toBe('no-permission');
    expect(deny401.message).toBe(knowledgeManageCopy.chunksNoPermission);
    expect(network.kind).toBe('uncertain');
    expect(network.message).toBe(knowledgeManageCopy.chunksUncertain);
    expect(invalid.kind).toBe('invalid');
    expect(invalid.message).toBe(knowledgeManageCopy.chunksLoadError);

    expect(stub.kind).not.toBe(deny401.kind);
    expect(stub.message).not.toBe(deny401.message);
    expect(stub.message).not.toBe(network.message);
    expect(stub.message).toMatch(/not_implemented|未实现/);
    expect(stub.message).toMatch(/不要把 404 当作空分块|假造分块行|假分页/);

    const idle = knowledgeChunksListSurface({ loadState: 'idle' });
    expect(idle.kind).toBe('not-implemented');
    expect(idle.canBrowse).toBe(false);
    expect(idle.canPage).toBe(false);
    expect(idle.items).toEqual([]);
    expect(idle.showList).toBe(false);
    expect(idle.buttonLabel).toBe(knowledgeManageCopy.chunksListDisabled);
    expect(idle.previewLabel).toBe(knowledgeManageCopy.chunksPreviewDisabled);
    expect(idle.detail).toBe(knowledgeManageCopy.chunksNotImplemented);

    const stubSurface = knowledgeChunksListSurface({
      loadState: 'error',
      error: new OrafoApiError(404, { code: 'not_implemented', message: 'chunks stub' }),
    });
    expect(stubSurface.kind).toBe('not-implemented');
    expect(stubSurface.canBrowse).toBe(false);
    expect(stubSurface.canPage).toBe(false);
    expect(stubSurface.items).toEqual([]);
    expect(stubSurface.detail).toBe(knowledgeManageCopy.chunksNotImplemented);

    const denySurface = knowledgeChunksListSurface({
      loadState: 'error',
      error: new OrafoApiError(403, { code: 'forbidden', message: 'x' }),
    });
    expect(denySurface.kind).toBe('no-permission');
    expect(denySurface.canBrowse).toBe(false);
    expect(denySurface.canPage).toBe(false);
    expect(denySurface.detail).toBe(knowledgeManageCopy.chunksNoPermission);

    const loadErrorSurface = knowledgeChunksListSurface({
      loadState: 'error',
      error: new Error('network'),
    });
    expect(loadErrorSurface.kind).toBe('load-error');
    expect(loadErrorSurface.canBrowse).toBe(false);
    expect(loadErrorSurface.canPage).toBe(false);
    expect(loadErrorSurface.detail).toBe(knowledgeManageCopy.chunksLoadError);

    const emptySurface = knowledgeChunksListSurface({ loadState: 'empty', items: [] });
    expect(emptySurface.kind).toBe('empty');
    expect(emptySurface.canBrowse).toBe(false);
    expect(emptySurface.canPage).toBe(false);
    expect(emptySurface.items).toEqual([]);
    expect(emptySurface.detail).toBe(knowledgeManageCopy.chunksEmpty);

    const loading = knowledgeChunksListSurface({ loadState: 'loading' });
    expect(loading.kind).toBe('loading');
    expect(loading.canBrowse).toBe(false);
    expect(loading.canPage).toBe(false);

    // Even if future payload arrives, keep browse/page locked and do not invent rows while contract stub remains.
    const readyLocked = knowledgeChunksListSurface({
      loadState: 'ready',
      items: [{ id: 'fake-chunk' }],
      nextCursor: 'page-2',
    });
    expect(readyLocked.canBrowse).toBe(false);
    expect(readyLocked.canPage).toBe(false);
    expect(readyLocked.items).toEqual([]);
    expect(readyLocked.showList).toBe(false);

    expect(new Set([loadErrorSurface.kind, denySurface.kind, stubSurface.kind, emptySurface.kind]).size).toBe(4);
    expect(stubSurface.detail).not.toBe(denySurface.detail);
    expect(stubSurface.detail).not.toBe(loadErrorSurface.detail);
    expect(stubSurface.detail).not.toBe(emptySurface.detail);
    expect(denySurface.detail).not.toBe(loadErrorSurface.detail);
    expect(emptySurface.detail).not.toBe(denySurface.detail);

    expect(knowledgeUnimplementedManageNote('document-chunks')).toBe(knowledgeManageCopy.chunksNotImplemented);
    expect(knowledgeManageOutcomeFromStubFailure('document-chunks', stub)).toBe('chunks-stub');
    expect(knowledgeManageListCatalogHonesty('chunks-stub').listUnchanged).toBe(true);
    expect(knowledgeManageListCatalogHonesty('chunks-stub').claimSuccess).toBe(false);

    expect(knowledgeManageCopy.chunksEmptyVsStubNote).toMatch(/空库|empty|不等于|not-implemented/);
    expect(knowledgeManageCopy.chunksStubListUnchanged).toMatch(/列表|假造|假分页|未实现/);

    const fs = require('node:fs') as typeof import('node:fs');
    const path = require('node:path') as typeof import('node:path');
    const kl = fs.readFileSync(path.resolve(__dirname, '../../components/knowledge-library.tsx'), 'utf8');
    expect(kl).toMatch(/knowledgeChunksListSurface/);
    expect(kl).toMatch(/data-manage-stub="document-chunks"/);
    expect(kl).toMatch(/data-chunks-kind/);
    expect(kl).toMatch(/data-chunks-can-browse/);
    expect(kl).toMatch(/data-chunks-can-page/);
    expect(kl).toMatch(/knowledge-chunks-entry-disabled/);
    expect(kl).toMatch(/knowledge-chunks-preview-disabled/);
    expect(kl).toMatch(/never render invented chunk rows|never invent/);
    expect(kl).not.toMatch(/fakeChunkRows|chunksPaginationEnabled|setInterval\([^\)]*chunks/);

    const clientSrc = fs.readFileSync(path.resolve(__dirname, './knowledge.ts'), 'utf8');
    expect(clientSrc).toMatch(/listChunks:\s*\(id:\s*string\)\s*=>\s*http\.request/);
    expect(clientSrc).toMatch(/\/knowledge\/memes\/\$\{encodeURIComponent\(id\)\}\/chunks/);
  });
});


describe('Batch31 Track A B17 soft-archive/restore honesty (soft-archive ≠ hard DELETE; restore ≠ fake reindex)', () => {
  it('wires restore to PATCH status=candidate; soft-archive success ≠ hard DELETE; restore success never claims reindex', () => {
    expect(KNOWLEDGE_SOFT_ARCHIVE_UI_MODE).toBe('wired');
    expect(KNOWLEDGE_RESTORE_UI_MODE).toBe('wired');

    const soft = knowledgeSoftArchiveSurface();
    expect(soft.canSubmit).toBe(true);
    expect(soft.note).toBe(knowledgeManageCopy.deleteNotHard);
    expect(soft.note).toMatch(/PATCH status=archived/);
    expect(soft.note).toMatch(/硬删除|hard DELETE|不是硬删除/);

    const restore = knowledgeRestoreSurface();
    expect(restore.canSubmit).toBe(true);
    expect(restore.targetStatus).toBe('candidate');
    expect(restore.buttonLabel).toBe(knowledgeManageCopy.restoreButtonLabel);
    expect(restore.note).toBe(knowledgeManageCopy.restoreNote);
    expect(restore.noFakeReindexNote).toBe(knowledgeManageCopy.restoreNoFakeReindexNote);
    expect(restore.note).toMatch(/PATCH status=candidate/);
    expect(restore.note).toMatch(/软归档|硬删除|重新入库|model_input/);
    expect(restore.noFakeReindexNote).toMatch(/reindex|重新入库|not_implemented/);
    expect(restore.noFakeReindexNote).not.toMatch(/已重新入库成功|reindexQueued|假绿/);

    // Soft-archive success copy must not look like hard DELETE success
    expect(knowledgeManageCopy.softArchiveSuccessNote).toMatch(/PATCH status=archived/);
    expect(knowledgeManageCopy.softArchiveSuccessNote).toMatch(/不是硬删除|硬删除/);
    expect(knowledgeManageCopy.softArchiveSuccessNote).toMatch(/不是硬删除成功/);
    expect(knowledgeManageCopy.softArchiveSuccessNote).not.toMatch(/已永久删除|hard DELETE success|永久清除成功/);

    // Failure mapper: empty ≠ error ≠ 401/403 ≠ not-implemented
    const deny401 = knowledgeRestoreFailureMessage(new OrafoApiError(401, { code: 'unauthenticated', message: 'x' }));
    const deny403 = knowledgeRestoreFailureMessage(new OrafoApiError(403, { code: 'forbidden', message: 'x' }));
    const conflict = knowledgeRestoreFailureMessage(new OrafoApiError(409, { code: 'conflict', message: 'x' }));
    const invalid = knowledgeRestoreFailureMessage(new OrafoApiError(422, { code: 'invalid_argument', message: 'x' }));
    const stub404 = knowledgeRestoreFailureMessage(new OrafoApiError(404, { code: 'not_implemented', message: 'x' }));
    const network = knowledgeRestoreFailureMessage(new Error('network'));

    expect(deny401.kind).toBe('no-permission');
    expect(deny403.kind).toBe('no-permission');
    expect(deny401.message).toBe(knowledgeManageCopy.restoreNoPermission);
    expect(deny401.message).toMatch(/401\/403|无权/);
    expect(deny401.message).toMatch(/empty|not-implemented/);
    expect(conflict.kind).toBe('conflict');
    expect(conflict.message).toBe(knowledgeManageCopy.restoreConflict);
    expect(invalid.kind).toBe('invalid');
    expect(invalid.message).toBe(knowledgeManageCopy.restoreInvalid);
    expect(stub404.kind).toBe('not-implemented');
    expect(stub404.message).toBe(knowledgeManageCopy.restoreNoFakeReindexNote);
    expect(network.kind).toBe('uncertain');
    expect(network.message).toBe(knowledgeManageCopy.restoreUncertain);

    expect(new Set([deny401.kind, conflict.kind, invalid.kind, stub404.kind, network.kind]).size).toBe(5);
    expect(deny401.message).not.toBe(stub404.message);
    expect(deny401.message).not.toBe(network.message);
    expect(stub404.message).not.toBe(invalid.message);
    expect(knowledgeManageCopy.restoreEmptyVsErrorNote).toMatch(/empty|401\/403|not-implemented/);

    // List/catalog honesty: restore-success drops archived view id; never claim fake reindex
    const ok = knowledgeManageListCatalogHonesty('restore-success');
    expect(ok.applyCatalogArchived).toBe(false);
    expect(ok.removeFromActiveList).toBe(false);
    expect(ok.listUnchanged).toBe(false);
    expect(ok.catalogUnchanged).toBe(false);
    expect(ok.claimSuccess).toBe(true);
    expect(ok.note).toBe(knowledgeManageCopy.restoreListRefreshUncertain);
    expect(ok.note).toMatch(/恢复已成功|列表刷新/);
    expect(ok.note).toMatch(/重新入库/);

    const fail = knowledgeManageListCatalogHonesty('restore-failure');
    expect(fail.listUnchanged).toBe(true);
    expect(fail.catalogUnchanged).toBe(true);
    expect(fail.claimSuccess).toBe(false);
    expect(fail.note).toBe(knowledgeManageCopy.restoreFailedListRetained);

    const ids = ['a', 'b', 'c'];
    expect(knowledgeListIdsAfterManageHonesty(ids, 'b', ok, 'archived')).toEqual(['a', 'c']);
    expect(knowledgeListIdsAfterManageHonesty(['a'], 'b', ok, 'active')).toEqual(['a', 'b']);
    expect(knowledgeListIdsAfterManageHonesty(ids, 'b', fail, 'archived')).toEqual(ids);
    expect(knowledgeListIdsAfterManageHonesty(ids, 'b', fail, 'active')).toEqual(ids);

    // Soft-archive KEEP distinct from restore
    const softOk = knowledgeManageListCatalogHonesty('soft-archive-success');
    expect(softOk.applyCatalogArchived).toBe(true);
    expect(softOk.removeFromActiveList).toBe(true);
    expect(knowledgeListIdsAfterManageHonesty(ids, 'b', softOk, 'active')).toEqual(['a', 'c']);

    // B29 reindex stub KEEP — restore must never fake-enable reindex
    const reindexIdle = knowledgeReindexEntrySurface({ loadState: 'idle' });
    expect(reindexIdle.canSubmit).toBe(false);
    expect(reindexIdle.kind).toBe('not-implemented');

    const fs = require('node:fs') as typeof import('node:fs');
    const path = require('node:path') as typeof import('node:path');
    const kl = fs.readFileSync(path.resolve(__dirname, '../../components/knowledge-library.tsx'), 'utf8');
    expect(kl).toMatch(/knowledgeRestoreSurface/);
    expect(kl).toMatch(/knowledgeRestoreFailureMessage/);
    expect(kl).toMatch(/knowledge-restore-entry/);
    expect(kl).toMatch(/data-restore-mode/);
    expect(kl).toMatch(/data-restore-target/);
    expect(kl).toMatch(/isRestore/);
    expect(kl).toMatch(/NEVER call knowledge\.reindex|never calls knowledge\.reindex/);
    expect(kl).not.toMatch(/knowledge\.reindex\(/);
    expect(kl).toMatch(/restoreUi\.targetStatus/);
    expect(kl).toMatch(/restore-success|restore-failure/);

    const css = fs.readFileSync(path.resolve(__dirname, '../../components/knowledge-library.css'), 'utf8');
    expect(css).toMatch(/knowledge-restore-entry-honesty|knowledge-restore-entry-disabled/);

    const clientSrc = fs.readFileSync(path.resolve(__dirname, './knowledge.ts'), 'utf8');
    expect(clientSrc).toMatch(/review:\s*\(meme:\s*KnowledgeMeme,\s*status:\s*'candidate'\s*\|\s*'verified'\s*\|\s*'archived'/);
    expect(clientSrc).toMatch(/PATCH.*\/knowledge\/memes\/\$\{encodeURIComponent\(meme\.id\)\}/);
    // soft-archive WIRE remains; hard DELETE / reindex remain stubs
    expect(clientSrc).toMatch(/hardDelete:/);
    expect(clientSrc).toMatch(/reindex:/);
  });

  it('keeps Batch15-30 honesty stubs; restore copy free of tip/worktree/SHA jargon', () => {
    for (const key of [
      'restoreButtonLabel',
      'restoreNote',
      'restoreListRefreshUncertain',
      'restoreFailedListRetained',
      'restoreNoPermission',
      'restoreConflict',
      'restoreInvalid',
      'restoreUncertain',
      'restoreEmptyVsErrorNote',
      'restoreNoFakeReindexNote',
      'softArchiveSuccessNote',
    ] as const) {
      const value = knowledgeManageCopy[key];
      expect(value).not.toMatch(/tip SHA|worktree|gitea\/master|Batch3[01]|195e04201|09b6c211d|e820973/);
      expect(value.length).toBeGreaterThan(4);
    }

    // Prior stub surfaces retained
    expect(knowledgeUnimplementedManageNote('hard-delete')).toBe(knowledgeManageCopy.deleteNotImplemented);
    expect(knowledgeUnimplementedManageNote('dedicated-upload')).toBe(knowledgeManageCopy.uploadNotImplemented);
    expect(knowledgeUnimplementedManageNote('document-reindex')).toBe(knowledgeManageCopy.reindexNotImplemented);
    expect(knowledgeUnimplementedManageNote('document-chunks')).toBe(knowledgeManageCopy.chunksNotImplemented);
    expect(knowledgeManageListCatalogHonesty('reindex-stub').claimSuccess).toBe(false);
    expect(knowledgeManageListCatalogHonesty('chunks-stub').listUnchanged).toBe(true);
  });
});

describe('Batch32 management surface index-status ready|failed|unknown vs list empty/error', () => {
  it('keeps pending off the backend vocabulary; index failure ≠ empty library ≠ 401/403', () => {
    expect([...KNOWLEDGE_INDEX_STATUS_BACKEND_STATES]).toEqual(['ready', 'failed', 'unknown']);
    expect(KNOWLEDGE_INDEX_STATUS_BACKEND_STATES).not.toContain('pending');

    const ready = knowledgeDocumentIndexStatusBound({
      apiLoadState: 'ready',
      api: { status: 'ready', kind: 'ready', evidence: 'durable_chunks', chunkCount: 2 },
    });
    const failed = knowledgeDocumentIndexStatusBound({
      apiLoadState: 'ready',
      api: { status: 'failed', kind: 'failed', evidence: 'allowed_without_chunks', chunkCount: 0 },
    });
    const unknown = knowledgeDocumentIndexStatusBound({
      apiLoadState: 'ready',
      api: { status: 'unknown', kind: 'unknown', evidence: 'no_current_model_input', chunkCount: 0 },
    });
    const badgeReady = knowledgeManageIndexStatusBadge({ bound: ready, clientPending: true });
    const badgeFailed = knowledgeManageIndexStatusBadge({ bound: failed });
    const badgeUnknown = knowledgeManageIndexStatusBadge({ bound: unknown });
    expect(badgeReady.kind).toBe('ready');
    expect(badgeFailed.kind).toBe('failed');
    expect(badgeUnknown.kind).toBe('unknown');
    expect(badgeReady.kind).not.toBe('pending');
    expect(badgeReady.clientPending).toBe(true);
    expect(badgeReady.note).toMatch(/不是后端入库状态/);
    expect(badgeFailed.note).toMatch(/仍留在列表里/);
    expect(badgeFailed.note).toMatch(/不等于空库/);
    expect(new Set([badgeReady.label, badgeFailed.label, badgeUnknown.label]).size).toBe(3);

    const apiPending = knowledgeDocumentIndexStatusBound({
      apiLoadState: 'ready',
      api: { status: 'pending', kind: 'pending', evidence: 'x', chunkCount: 0 },
    });
    expect(apiPending.kind).toBe('unknown');
    expect(knowledgeManageIndexStatusBadge({ bound: apiPending }).kind).not.toBe('pending');

    const clientOnly = knowledgeDocumentIndexStatusBound({
      importIntentPending: true,
      apiLoadState: 'ready',
      api: { status: 'ready', kind: 'ready', evidence: 'durable_chunks', chunkCount: 1 },
    });
    const hiddenPending = knowledgeManageIndexStatusBadge({ bound: clientOnly });
    expect(clientOnly.kind).toBe('pending');
    expect(hiddenPending.kind).toBe('unknown');
    expect(hiddenPending.kind).not.toBe('pending');
    expect(hiddenPending.clientPending).toBe(true);
    expect(hiddenPending.note).toBe(knowledgeManageCopy.indexStatusClientPendingNotBackend);

    const empty = knowledgeLibraryListSurface({ loadState: 'ready', hasData: true, visibleCount: 0, query: '', filterAll: true });
    const loadError = knowledgeLibraryListSurface({ loadState: 'error', hasData: false, visibleCount: 0, query: '', filterAll: true, error: new Error('network') });
    const deny = knowledgeLibraryListSurface({ loadState: 'no-permission', hasData: false, visibleCount: 0, query: '', filterAll: true, error: new OrafoApiError(403, { code: 'forbidden', message: 'x' }) });
    const rows = knowledgeLibraryListSurface({ loadState: 'ready', hasData: true, visibleCount: 2, query: '', filterAll: true });
    expect(empty.kind).toBe('empty');
    expect(loadError.kind).toBe('load-error');
    expect(deny.kind).toBe('no-permission');
    expect(rows.kind).toBe('ready');
    expect(rows.kind).not.toBe('empty');
    expect(badgeFailed.kind).toBe('failed');

    const emptyNote = knowledgeManageIndexVsListNote('empty');
    const errorNote = knowledgeManageIndexVsListNote('load-error');
    const denyNote = knowledgeManageIndexVsListNote('no-permission');
    const filteredNote = knowledgeManageIndexVsListNote('filtered-empty');
    expect(knowledgeManageIndexVsListNote('ready')).toBeNull();
    expect(knowledgeManageIndexVsListNote('loading')).toBeNull();
    expect(new Set([emptyNote, errorNote, denyNote, filteredNote]).size).toBe(4);
    expect(emptyNote).toMatch(/空库/);
    expect(emptyNote).toMatch(/401\/403/);
    expect(emptyNote).toMatch(/pending 不是后端状态/);
    expect(errorNote).toMatch(/列表读取失败/);
    expect(denyNote).toMatch(/401\/403/);
    expect(emptyNote).not.toBe(errorNote);
    expect(emptyNote).not.toBe(denyNote);
    expect(errorNote).not.toBe(denyNote);
    expect(emptyNote).not.toBe(knowledgeManageCopy.indexStatusFailedNote);
    expect(errorNote).not.toBe(knowledgeManageCopy.indexStatusFetchNoPermission);
    expect(denyNote).not.toBe(knowledgeManageCopy.emptyCorpusDetail);
    expect(denyNote).not.toBe(badgeFailed.label);

    const fetchDeny = knowledgeDocumentIndexStatusBound({
      apiLoadState: 'error',
      apiError: new OrafoApiError(401, { code: 'unauthenticated', message: 'x' }),
    });
    const fetchForbidden = knowledgeDocumentIndexStatusBound({
      apiLoadState: 'error',
      apiError: new OrafoApiError(403, { code: 'forbidden', message: 'x' }),
    });
    const fetchNet = knowledgeDocumentIndexStatusBound({
      apiLoadState: 'error',
      apiError: new Error('network'),
    });
    expect(fetchDeny.fetchFailureKind).toBe('no-permission');
    expect(fetchForbidden.fetchFailureKind).toBe('no-permission');
    expect(fetchDeny.label).toBe(knowledgeManageCopy.indexStatusFetchNoPermissionLabel);
    expect(fetchDeny.label).not.toBe(knowledgeManageCopy.indexStatusUnknown);
    expect(fetchDeny.label).not.toBe(knowledgeManageCopy.indexStatusFailed);
    expect(fetchDeny.label).not.toBe(knowledgeManageCopy.emptyCorpusTitle);
    expect(fetchNet.label).toBe(knowledgeManageCopy.indexStatusFetchLoadErrorLabel);
    expect(fetchNet.label).not.toBe(fetchDeny.label);
    expect(fetchNet.label).not.toBe(knowledgeManageCopy.indexStatusFailed);
    expect(fetchNet.note).not.toBe(emptyNote);

    const unbound = knowledgeManageModelInputIndexBadge({ permissionOpPending: false });
    const unboundPending = knowledgeManageModelInputIndexBadge({ permissionOpPending: true });
    expect(unbound.kind).toBe('unknown');
    expect(unbound.kind).not.toBe('ready');
    expect(unbound.kind).not.toBe('failed');
    expect(unbound.kind).not.toBe('pending');
    expect(unbound.note).toMatch(/不要把模型输入许可当成已入库/);
    expect(unbound.note).toMatch(/401\/403/);
    expect(unboundPending.kind).toBe('unknown');
    expect(unboundPending.kind).not.toBe('pending');
    expect(unboundPending.clientPending).toBe(true);
    const withApi = knowledgeManageModelInputIndexBadge({ permissionOpPending: true, badge: badgeReady });
    expect(withApi.kind).toBe('ready');
    expect(withApi.clientPending).toBe(true);
    expect(withApi.kind).not.toBe('pending');

    const fs = require('node:fs') as typeof import('node:fs');
    const path = require('node:path') as typeof import('node:path');
    const kl = fs.readFileSync(path.resolve(__dirname, '../../components/knowledge-library.tsx'), 'utf8');
    const clientSrc = fs.readFileSync(path.resolve(__dirname, './knowledge.ts'), 'utf8');
    expect(kl).toMatch(/knowledgeManageIndexStatusBadge/);
    expect(kl).toMatch(/knowledgeManageIndexVsListNote/);
    expect(kl).toMatch(/knowledgeManageModelInputIndexBadge/);
    expect(kl).toMatch(/data-index-vs-list/);
    expect(kl).toMatch(/data-client-pending/);
    expect(kl).toMatch(/index-status failed stays on the row/);
    expect(kl).not.toMatch(/apiLoadState:\s*'idle'/);
    expect(kl).not.toMatch(/pageItems\.filter\([\s\S]{0,80}failed/);
    expect(clientSrc).toMatch(/KnowledgeDocumentIndexBackendStatus = 'ready' \| 'failed' \| 'unknown'/);
    expect(clientSrc).not.toMatch(/status: 'pending' \| 'failed' \| 'ready' \| 'unknown'/);

    const css = fs.readFileSync(path.resolve(__dirname, '../../components/knowledge-library.css'), 'utf8');
    expect(css).toMatch(/data-index-status-fetch=no-permission/);
    expect(css).toMatch(/knowledge-index-vs-list/);
  });
});

describe('Batch33 retrieve/search honesty vs Track A Batch19 four-way', () => {
  const noHitBody = (query: string): KnowledgeRetrieveResponse => ({
    ...hitResponse,
    status: 'no_hit',
    query,
    hits: [],
    matchedDocuments: 0,
    deniedOrUnknownMatched: 0,
    indexFailedMatched: 0,
  });

  it('keeps no_hit, unavailable, invalid/empty-query, and permission kinds distinct', () => {
    const blanks = ['', '   ', '\n\t'];
    for (const query of blanks) {
      expect(classifyRetrieveQuery(query)).toBe('empty');
      const local = knowledgeRetrieveSurface({
        query, loading: false, response: null, error: null, submitted: true,
      });
      expect(local.kind).toBe('empty-query');
      expect(local.message).toBe(knowledgeRetrieveCopy.emptyQuery);
      expect(local.message).not.toMatch(/invalid_argument|参数错误/);
      expect(local.modelInputSucceeded).toBe(false);
      expect(local.showHits).toBe(false);
      expect(knowledgeRetrieveContractAttr(local.kind)).toBe('client_empty');

      const fromServer = knowledgeRetrieveSurface({
        query, loading: false, response: noHitBody(query), error: null, submitted: true,
      });
      expect(fromServer.kind).toBe('no-hit');
      expect(fromServer.kind).not.toBe(local.kind);
      expect(fromServer.message).toBe(knowledgeRetrieveCopy.noHit);
      expect(knowledgeRetrieveContractAttr(fromServer.kind)).toBe('no_hit');
    }

    for (const query of ['---', '，，', '%_', '*?[]()|&;']) {
      expect(classifyRetrieveQuery(query)).toBeNull();
      const surface = knowledgeRetrieveSurface({
        query, loading: false, response: noHitBody(query), error: null, submitted: true,
      });
      expect(surface.kind).toBe('no-hit');
      expect(surface.message).not.toBe(knowledgeRetrieveCopy.invalid);
      expect(surface.message).not.toBe(knowledgeRetrieveCopy.emptyQuery);
      expect(surface.message).not.toBe(knowledgeRetrieveCopy.unavailable);
    }

    const emptyCorpus = knowledgeRetrieveSurface({
      query: '职场', loading: false, response: noHitBody('职场'), error: null, submitted: true,
    });
    expect(emptyCorpus.kind).toBe('no-hit');
    expect(emptyCorpus.message).toMatch(/空库/);
    expect(emptyCorpus.message).toMatch(/不是参数错误/);
    expect(emptyCorpus.message).toMatch(/不是索引不可用/);

    const overlong = '字'.repeat(201);
    expect(classifyRetrieveQuery(overlong)).toBe('overlong');
    expect(validateRetrieveQuery(overlong)).toBe(knowledgeRetrieveCopy.invalid);
    const localOverlong = knowledgeRetrieveSurface({
      query: overlong, loading: false, response: null, error: null, submitted: true,
    });
    expect(localOverlong.kind).toBe('invalid');
    expect(localOverlong.kind).not.toBe('empty-query');

    const badPurpose = knowledgeRetrieveErrorSurface(new OrafoApiError(400, { code: 'invalid_argument', message: 'purpose' }));
    const badLimit = knowledgeRetrieveErrorSurface(new OrafoApiError(400, { code: 'invalid_argument', message: 'limit' }));
    const badLength = knowledgeRetrieveErrorSurface(new OrafoApiError(400, { code: 'invalid_argument', message: 'overlong secret detail' }));
    for (const surface of [badPurpose, badLimit, badLength, localOverlong]) {
      expect(surface.kind).toBe('invalid');
      expect(surface.message).toBe(knowledgeRetrieveCopy.invalid);
      expect(surface.message).not.toContain('secret');
      expect(surface.message).not.toBe(knowledgeRetrieveCopy.emptyQuery);
      expect(surface.message).not.toBe(knowledgeRetrieveCopy.noHit);
      expect(surface.modelInputSucceeded).toBe(false);
      expect(surface.showHits).toBe(false);
      expect(knowledgeRetrieveContractAttr(surface.kind)).toBe('invalid_argument');
    }

    const unavailable = knowledgeRetrieveErrorSurface(new OrafoApiError(400, { code: 'knowledge_unavailable', message: 'index failed' }));
    const unavailableBody = knowledgeRetrieveSurface({
      query: '职场', loading: false,
      response: { ...noHitBody('职场'), indexFailedMatched: 2 },
      error: null, submitted: true,
    });
    expect(unavailable.kind).toBe('unavailable');
    expect(unavailableBody.kind).toBe('unavailable');
    expect(unavailable.message).toBe(knowledgeRetrieveCopy.unavailable);
    expect(unavailable.message).not.toBe(knowledgeRetrieveCopy.noHit);
    expect(unavailable.message).not.toBe(knowledgeRetrieveCopy.invalid);
    expect(knowledgeRetrieveContractAttr(unavailable.kind)).toBe('knowledge_unavailable');

    const permission = knowledgeRetrieveErrorSurface(new OrafoApiError(403, { code: 'knowledge_permission_unavailable', message: 'denied' }));
    const unauthenticated = knowledgeRetrieveErrorSurface(new OrafoApiError(401, { code: 'unauthenticated', message: 'x' }));
    const forbidden = knowledgeRetrieveErrorSurface(new OrafoApiError(403, { code: 'forbidden', message: 'x' }));
    expect(permission.kind).toBe('permission-unavailable');
    expect(unauthenticated.kind).toBe('no-permission');
    expect(forbidden.kind).toBe('no-permission');
    expect(permission.message).toBe(knowledgeRetrieveCopy.permissionUnavailable);
    expect(unauthenticated.message).toBe(knowledgeRetrieveCopy.noPermission);
    expect(permission.message).toMatch(/不是无命中/);
    expect(unauthenticated.message).toMatch(/不是空库或无命中/);
    expect(permission.message).not.toBe(unauthenticated.message);
    expect(knowledgeRetrieveContractAttr(permission.kind)).toBe('knowledge_permission_unavailable');
    expect(knowledgeRetrieveContractAttr(unauthenticated.kind)).toBe('unauthenticated_or_forbidden');
    expect(knowledgeRetrieveContractAttr(forbidden.kind)).toBe('unauthenticated_or_forbidden');

    const kinds = new Set([
      emptyCorpus.kind,
      unavailable.kind,
      badPurpose.kind,
      knowledgeRetrieveSurface({ query: '  ', loading: false, response: null, error: null, submitted: true }).kind,
      permission.kind,
      unauthenticated.kind,
    ]);
    expect(kinds.has('no-hit')).toBe(true);
    expect(kinds.has('unavailable')).toBe(true);
    expect(kinds.has('invalid')).toBe(true);
    expect(kinds.has('empty-query')).toBe(true);
    expect(kinds.has('permission-unavailable')).toBe(true);
    expect(kinds.has('no-permission')).toBe(true);
    expect(kinds.size).toBe(6);

    const paintedOnBlank = knowledgeRetrieveSurface({
      query: '   ', loading: false, response: null,
      error: new OrafoApiError(400, { code: 'invalid_argument', message: 'bad purpose' }),
      submitted: true,
    });
    expect(paintedOnBlank.kind).toBe('invalid');
    expect(paintedOnBlank.kind).not.toBe('empty-query');
    expect(paintedOnBlank.kind).not.toBe('no-hit');

    const fs = require('node:fs') as typeof import('node:fs');
    const path = require('node:path') as typeof import('node:path');
    const kl = fs.readFileSync(path.resolve(__dirname, '../../components/knowledge-library.tsx'), 'utf8');
    const css = fs.readFileSync(path.resolve(__dirname, '../../components/knowledge-library.css'), 'utf8');
    expect(kl).toMatch(/data-retrieve-contract=\{knowledgeRetrieveContractAttr/);
    expect(kl).toMatch(/classifyRetrieveQuery\(retrieveQuery\)/);
    expect(kl).toMatch(/data-empty-distinction=\{retrieveSurface\.kind === 'no-hit' \? 'no_hit'/);
    expect(css).toMatch(/\.knowledge-retrieve-status\.is-invalid/);
    expect(css).toMatch(/\.knowledge-retrieve-status\.is-no-hit,\.knowledge-retrieve-status\.is-empty-query/);
    expect(css).not.toMatch(/\.is-invalid\{[^}]*line-strong/);
  });
});

describe('retrieve search bar stale and signed-out split', () => {
  it('does not paint a previous list batch as empty, filtered-empty, or ready', () => {
    const previousRows = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 3, query: '新关键词', filterAll: true, responseCurrent: false,
    });
    const previousBlank = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '新关键词', filterAll: true, responseCurrent: false,
    });
    const inFlightBlank = knowledgeLibraryListSurface({
      loadState: 'loading', hasData: false, visibleCount: 0, query: '新关键词', filterAll: true, responseCurrent: false,
    });
    const settledMiss = knowledgeLibraryListSurface({
      loadState: 'ready', hasData: true, visibleCount: 0, query: '新关键词', filterAll: true, responseCurrent: true,
    });
    const failed = knowledgeLibraryListSurface({
      loadState: 'error', hasData: true, visibleCount: 3, query: '新关键词', filterAll: true, responseCurrent: false,
      error: new Error('network'),
    });
    expect(previousRows.kind).toBe('stale');
    expect(previousRows.title).toBe(knowledgeManageCopy.listStaleTitle);
    expect(previousRows.title).not.toBe(knowledgeManageCopy.filteredEmptyTitle);
    expect(previousRows.title).not.toBe(knowledgeManageCopy.emptyCorpusTitle);
    expect(previousBlank.kind).toBe('stale');
    expect(previousBlank.kind).not.toBe('filtered-empty');
    expect(previousBlank.kind).not.toBe('empty');
    expect(inFlightBlank.kind).toBe('loading');
    expect(settledMiss.kind).toBe('filtered-empty');
    expect(failed.kind).toBe('load-error');
    expect(knowledgeListSearchBarSurface(previousRows).state).toBe('stale');
    expect(knowledgeListSearchBarSurface(previousRows).note).toBe(knowledgeManageCopy.searchBarStale);
    expect(knowledgeListSearchBarSurface(inFlightBlank).state).toBe('loading');
    expect(knowledgeListSearchBarSurface(failed).state).toBe('fail');
    expect(knowledgeListSearchBarSurface(settledMiss).state).toBe('empty');
    expect(knowledgeManageIndexVsListNote('stale')).toBeNull();
  });

  it('splits search-bar signed-out from workspace denial while the list title stays shared', () => {
    const signedOut = knowledgeLibraryListSurface({
      loadState: 'error', hasData: false, visibleCount: 0, query: '职场', filterAll: true,
      error: new OrafoApiError(401, { code: 'unauthenticated', message: 'x' }),
    });
    const denied = knowledgeLibraryListSurface({
      loadState: 'error', hasData: false, visibleCount: 0, query: '职场', filterAll: true,
      error: new OrafoApiError(403, { code: 'forbidden', message: 'x' }),
    });
    const scope = knowledgeLibraryListSurface({
      loadState: 'no-permission', hasData: false, visibleCount: 0, query: '', filterAll: true,
      error: new OrafoApiError(401, { code: 'auth_scope_changed', message: 'scope' }),
    });
    expect(signedOut.kind).toBe('no-permission');
    expect(denied.kind).toBe('no-permission');
    expect(signedOut.title).toBe(knowledgeManageCopy.listNoPermission);
    expect(denied.title).toBe(knowledgeManageCopy.listNoPermission);
    expect(signedOut.authBranch).toBe('unauthenticated');
    expect(denied.authBranch).toBe('forbidden');
    expect(scope.authBranch).toBe('forbidden');
    expect(knowledgeAuthBranch(new OrafoApiError(403, { code: 'knowledge_permission_unavailable', message: 'x' }))).toBeNull();
    const signedOutBar = knowledgeListSearchBarSurface(signedOut);
    const deniedBar = knowledgeListSearchBarSurface(denied);
    expect(signedOutBar.state).toBe('unauthenticated');
    expect(deniedBar.state).toBe('no-permission');
    expect(signedOutBar.note).toBe(knowledgeManageCopy.searchBarUnauthenticated);
    expect(deniedBar.note).toBe(knowledgeManageCopy.searchBarForbidden);
    expect(signedOutBar.note).not.toBe(deniedBar.note);
    expect(signedOutBar.note).toContain('请先登录');
    expect(signedOutBar.note).toContain('不是工作室无权');
    expect(deniedBar.note).toMatch(/不是未登录/);
  });

  it('keeps a retrieve body for another question off hit, miss, and failure', () => {
    const stale = knowledgeRetrieveSurface({
      query: '新问题', loading: false, response: hitResponse, error: null, submitted: true, responseCurrent: false,
    });
    expect(stale.kind).toBe('stale');
    expect(stale.showHits).toBe(false);
    expect(stale.modelInputSucceeded).toBe(false);
    expect(stale.showRetry).toBe(true);
    expect(stale.message).toBe(knowledgeRetrieveCopy.stale);
    expect(knowledgeRetrieveContractAttr(stale.kind)).toBe('client_stale');
    expect(stale.kind).not.toBe('ok');
    expect(stale.kind).not.toBe('no-hit');
    expect(stale.kind).not.toBe('load-error');

    const blank = knowledgeRetrieveSurface({
      query: '   ', loading: false, response: hitResponse, error: null, submitted: true, responseCurrent: false,
    });
    expect(blank.kind).toBe('empty-query');

    const loading = knowledgeRetrieveSurface({
      query: '新问题', loading: true, response: hitResponse, error: null, submitted: true, responseCurrent: false,
    });
    expect(loading.kind).toBe('loading');

    const sameQuestion = knowledgeRetrieveSurface({
      query: '职场', loading: false, response: hitResponse, error: null, submitted: true,
    });
    expect(sameQuestion.kind).toBe('ok');
    expect(sameQuestion.showHits).toBe(true);

    const unrecognized = knowledgeRetrieveSurface({
      query: '新问题', loading: false,
      response: { ...hitResponse, status: 'unknown' } as unknown as KnowledgeRetrieveResponse,
      error: null, submitted: true, responseCurrent: false,
    });
    expect(unrecognized.kind).toBe('load-error');

    const signedOut = knowledgeRetrieveErrorSurface(new OrafoApiError(401, { code: 'unauthenticated', message: 'x' }));
    const denied = knowledgeRetrieveErrorSurface(new OrafoApiError(403, { code: 'forbidden', message: 'x' }));
    expect(signedOut.kind).toBe('no-permission');
    expect(denied.kind).toBe('no-permission');
    expect(signedOut.message).toBe(knowledgeRetrieveCopy.noPermission);
    expect(denied.message).toBe(knowledgeRetrieveCopy.noPermission);
    expect(signedOut.authBranch).toBe('unauthenticated');
    expect(denied.authBranch).toBe('forbidden');
    expect(knowledgeRetrieveCopy.unauthenticatedBranch).not.toBe(knowledgeRetrieveCopy.forbiddenBranch);

    const fs = require('node:fs') as typeof import('node:fs');
    const path = require('node:path') as typeof import('node:path');
    const kl = fs.readFileSync(path.resolve(__dirname, '../../components/knowledge-library.tsx'), 'utf8');
    expect(kl).toMatch(/responseCurrent: currentResponse/);
    expect(kl).toMatch(/responseCurrent: retrieveResponseCurrent/);
    expect(kl).toMatch(/data-search-state=\{searchBar\.state\}/);
    expect(kl).toMatch(/data-search-state=\{retrieveSurface\.kind\}/);
    expect(kl).toMatch(/data-auth-branch="unauthenticated"/);
    expect(kl).toMatch(/data-results-kind=\{listSurface\.kind\}/);
    expect(kl).toMatch(/if \(retrieveSubmitted\) setRetrieveError\(null\)/);
    expect(kl).not.toMatch(/onChange=\{event => \{ setRetrieveQuery\(event\.target\.value\); setRetrieveSubmitted\(false\)/);
  });
});

describe('R-1101-14 knowledge ingest and grant progress honesty', () => {
  const uploadPhases = ['idle', 'empty', 'loading', 'stale', 'session-blocked', 'no-permission', 'fail', 'uncertain', 'not-implemented'] as const;

  it('keeps curated import progress off ready, dedicated upload, and any ingest queue', () => {
    for (const phase of uploadPhases) {
      const row = knowledgeIngestUploadProgress({ phase, failureKind: phase === 'fail' ? 'conflict' : null });
      expect(row.claimsIngestReady).toBe(false);
      expect(row.claimsDedicatedUpload).toBe(false);
      expect(row.claimsQueue).toBe(false);
      if (phase !== 'not-implemented') expect(row.message).not.toMatch(/上传成功/);
    }
    expect(knowledgeIngestUploadProgress({ phase: 'not-implemented' }).message).toBe(knowledgeManageCopy.uploadNotImplemented);
    expect(knowledgeIngestUploadProgress({ phase: 'idle' }).message).toBe('');
  });

  it('splits empty, loading, stale, session-blocked, and a real save failure', () => {
    const empty = knowledgeIngestUploadProgress({ phase: 'empty', detail: '请填写完整的发现时间和有效期。' });
    const loading = knowledgeIngestUploadProgress({ phase: 'loading' });
    const stale = knowledgeIngestUploadProgress({ phase: 'stale', detail: '已恢复上次未确认的导入。内容与编号保持原样，请先核对保存记录。' });
    const blocked = knowledgeIngestUploadProgress({ phase: 'session-blocked' });
    const failed = knowledgeIngestUploadProgress({ phase: 'fail', failureKind: 'invalid', detail: knowledgeManageCopy.uploadCertainInvalid });
    expect(empty.failed).toBe(false);
    expect(empty.sent).toBe(false);
    expect(empty.reason).toBe('local');
    expect(empty.message).toContain('还没发送');
    expect(empty.message).toContain('没有入库队列');
    expect(loading.failed).toBe(false);
    expect(loading.sent).toBe(true);
    expect(loading.message).toBe(knowledgeManageCopy.ingestLoading);
    expect(stale.failed).toBe(false);
    expect(stale.message).toContain('不是已入库');
    expect(stale.message).toContain('也不是上传失败');
    expect(blocked.failed).toBe(false);
    expect(blocked.sent).toBe(false);
    expect(blocked.reason).toBe('storage');
    expect(blocked.message).toContain(knowledgeManageCopy.uploadSessionBlocked);
    expect(failed.failed).toBe(true);
    expect(failed.sent).toBe(true);
    expect(failed.reason).toBe('invalid');
    expect(failed.message).toContain(knowledgeManageCopy.ingestFailTail);
    expect(new Set([empty.message, loading.message, stale.message, blocked.message, failed.message]).size).toBe(5);
  });

  it('maps import failures so not-implemented is not a failed upload and conflict stays apart from invalid', () => {
    expect(knowledgeIngestUploadPhaseFromFailure(knowledgeUploadFailureMessage(new OrafoApiError(403, { code: 'forbidden', message: 'x' })))).toBe('no-permission');
    expect(knowledgeIngestUploadPhaseFromFailure(knowledgeUploadFailureMessage(new OrafoApiError(404, { code: 'not_implemented', message: 'upload stub' })))).toBe('not-implemented');
    expect(knowledgeIngestUploadPhaseFromFailure(knowledgeUploadFailureMessage(new Error('network')))).toBe('uncertain');
    const stub = knowledgeIngestUploadProgress({ phase: 'not-implemented' });
    expect(stub.failed).toBe(false);
    expect(stub.sent).toBe(true);
    expect(stub.reason).toBe('not-implemented');
    expect(stub.message).toBe(knowledgeManageCopy.uploadNotImplemented);
    const denied = knowledgeIngestUploadProgress({ phase: 'no-permission' });
    expect(denied.failed).toBe(true);
    expect(denied.reason).toBe('permission');
    expect(denied.message).toContain('这不是空表单');
    const conflict = knowledgeIngestUploadProgress({ phase: 'fail', failureKind: 'conflict', detail: knowledgeManageCopy.uploadCertainConflict });
    const invalid = knowledgeIngestUploadProgress({ phase: 'fail', failureKind: 'invalid', detail: knowledgeManageCopy.uploadCertainInvalid });
    expect(conflict.reason).toBe('conflict');
    expect(invalid.reason).toBe('invalid');
    expect(conflict.message).not.toBe(invalid.message);
    const reconcile = knowledgeIngestUploadProgress({ phase: 'uncertain', detail: knowledgeManageCopy.ingestReconcileUncertain });
    expect(reconcile.message).toBe(knowledgeManageCopy.ingestReconcileUncertain);
    expect(reconcile.failed).toBe(false);
  });

  it('splits grant keyword ingest from permission, field errors, conflict, rate limit, and not-implemented', () => {
    const unavailable = knowledgeGrantIngestFailure(new OrafoApiError(400, { code: 'knowledge_unavailable', message: 'no chunks' }));
    const field = knowledgeGrantIngestFailure(new OrafoApiError(400, { code: 'invalid_argument', message: 'bad' }));
    const deny = knowledgeGrantIngestFailure(new OrafoApiError(403, { code: 'forbidden', message: 'no' }));
    const signedOut = knowledgeGrantIngestFailure(new OrafoApiError(401, { code: 'unauthenticated', message: 'no' }));
    const conflict = knowledgeGrantIngestFailure(new OrafoApiError(409, { code: 'revision_conflict', message: 'rev' }));
    const limited = knowledgeGrantIngestFailure(new OrafoApiError(429, { code: 'rate_limited', message: 'slow' }));
    const down = knowledgeGrantIngestFailure(new OrafoApiError(503, { code: 'unavailable', message: 'down' }));
    const network = knowledgeGrantIngestFailure(new Error('network'));
    const stub = knowledgeGrantIngestFailure(new OrafoApiError(404, { code: 'not_implemented', message: 'stub' }));
    const missing = knowledgeGrantIngestFailure(new OrafoApiError(404, { code: 'not_found', message: 'gone' }));
    const scope = knowledgeGrantIngestFailure(new OrafoApiError(401, { code: 'auth_scope_changed', message: 'changed' }));
    const local = knowledgeGrantIngestFailure(new KnowledgePermissionError('invalid', '允许模型输入前，请核验条目。'));
    const pending = knowledgeGrantIngestFailure(new KnowledgePermissionError('pending', '原许可操作结果待核对，请先查询原 ID；没有发送新操作。'));
    expect(unavailable.phase).toBe('ingest-failed');
    expect(unavailable.failed).toBe(true);
    expect(unavailable.message).toBe(knowledgeManageCopy.grantIngestFailed);
    expect(field.phase).toBe('invalid');
    expect(field.message).toBe(knowledgeManageCopy.grantInvalid);
    expect(deny.phase).toBe('no-permission');
    expect(deny.message).toBe(knowledgeManageCopy.grantNoPermission);
    expect(signedOut.phase).toBe('no-permission');
    expect(conflict.phase).toBe('conflict');
    expect(conflict.message).toBe(knowledgeManageCopy.grantConflict);
    expect(limited.phase).toBe('uncertain');
    expect(limited.failed).toBe(false);
    expect(limited.message).toBe(knowledgeManageCopy.grantUncertain);
    expect(down.phase).toBe('uncertain');
    expect(network.phase).toBe('uncertain');
    expect(stub.phase).toBe('not-implemented');
    expect(stub.failed).toBe(false);
    expect(stub.message).toBe(knowledgeManageCopy.grantNotImplemented);
    expect(missing.phase).toBe('invalid');
    expect(missing.message).toBe(knowledgeManageCopy.grantMissingCard);
    expect(scope.phase).toBe('uncertain');
    expect(scope.failed).toBe(false);
    expect(scope.sent).toBe(true);
    expect(scope.message).toBe(knowledgeManageCopy.grantScopeChanged);
    expect(local.phase).toBe('invalid');
    expect(local.sent).toBe(false);
    expect(local.failed).toBe(false);
    expect(local.message).toContain('还没发送');
    expect(pending.phase).toBe('uncertain');
    expect(pending.sent).toBe(false);
    expect(pending.failed).toBe(false);
    const rows = [unavailable, field, deny, conflict, limited, stub, missing, scope, local, pending];
    for (const row of rows) {
      expect(row.claimsIndexReady).toBe(false);
      expect(row.claimsDedicatedUpload).toBe(false);
      expect(row.claimsQueue).toBe(false);
      expect(row.message).not.toMatch(/上传成功/);
    }
    expect(new Set(rows.map(row => row.message)).size).toBe(rows.length);
    expect(knowledgeUploadFailureMessage(new OrafoApiError(429, { code: 'rate_limited', message: 'x' })).kind).toBe('invalid');
  });

  it('treats an accepted grant or withdraw receipt as ingest progress, not an index-status ready badge', () => {
    const grant = knowledgeGrantIngestProgress({ phase: 'grant-accepted' });
    const withdraw = knowledgeGrantIngestProgress({ phase: 'withdraw-accepted' });
    const reread = knowledgeGrantIngestProgress({ phase: 'card-reread-uncertain' });
    const loading = knowledgeGrantIngestProgress({ phase: 'loading' });
    expect(grant.failed).toBe(false);
    expect(grant.claimsIndexReady).toBe(false);
    expect(grant.claimsQueue).toBe(false);
    expect(grant.message).toContain('回执本身不是 ready');
    expect(withdraw.message).toContain('不是重新入库');
    expect(withdraw.message).toContain('也不是上传完成');
    expect(reread.failed).toBe(false);
    expect(reread.sent).toBe(true);
    expect(reread.message).toContain('不要把这次当成许可没受理或入库失败');
    expect(loading.message).toBe(knowledgeManageCopy.grantIngestLoading);
    expect(loading.claimsDedicatedUpload).toBe(false);
    expect(knowledgeManageCopy.importSaved).toMatch(/内容已保存/);
    expect(knowledgeManageCopy.importSaved).not.toMatch(/上传成功/);
    expect(knowledgeManageCopy.ingestSavedNotIndexed).toContain('还不是可检索入库');
    expect(`${knowledgeManageCopy.importSaved} ${knowledgeManageCopy.ingestSavedNotIndexed}`).not.toMatch(/上传成功/);
  });

  it('wires the import form and the grant panel to those phases', () => {
    const fs = require('node:fs') as typeof import('node:fs');
    const path = require('node:path') as typeof import('node:path');
    const kl = fs.readFileSync(path.resolve(__dirname, '../../components/knowledge-library.tsx'), 'utf8');
    expect(kl).toContain('data-ingest-phase={progress.phase}');
    expect(kl).toContain('data-grant-ingest-phase={grantProgress.phase}');
    expect(kl).toContain('data-ingest-queue="false"');
    expect(kl).toContain('data-grant-ingest-queue="false"');
    expect(kl).toContain('data-ingest-file-upload="false"');
    expect(kl).toContain('data-grant-ingest-file-upload="false"');
    expect(kl).toContain('data-ingest-ready="false"');
    expect(kl).toContain('data-grant-ingest-ready="false"');
    expect(kl).toContain('ingestSavedNotIndexed');
    expect(kl).not.toContain('data-failed={message');
    expect(kl).not.toContain('已核对原许可回执并重新读取原卡片');
  });
});
