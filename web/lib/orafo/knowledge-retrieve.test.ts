import { describe, expect, it } from 'vitest';
import { createHttp, OrafoApiError } from './http';
import {
  KNOWLEDGE_RETRIEVE_ENGINE,
  KNOWLEDGE_RETRIEVE_MATCH_STRATEGY,
  KNOWLEDGE_RETRIEVE_PURPOSE,
  createKnowledgeRetrieveClient,
  knowledgeLibraryListSurface,
  knowledgeManageCopy,
  knowledgeUploadFailureMessage,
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
  KNOWLEDGE_SOFT_ARCHIVE_UI_MODE,
  normalizeRetrieveQuery,
  validateRetrieveQuery,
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
      kind: 'invalid', message: knowledgeManageCopy.deleteNotImplemented,
    });
    expect(knowledgeDeleteFailureMessage(new OrafoApiError(404, { code: 'not_found', message: 'x' }))).toMatchObject({
      kind: 'invalid', message: knowledgeManageCopy.deleteNotImplemented,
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
