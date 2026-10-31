# R-1030 RAG Track A Batch1 — retrieve thin slice (Asia/Singapore)

Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo\.local\rag1-20261030`  
Branch: `rag1/track-a-retrieve`  
Tip (land commit): `1787d9058c889034a37c0a2b11b61d2f6fd39406`  
Owner: Track A (API / data / retrieve / permissions)  
Out of scope: `web/components/knowledge-library*` (rag-2 UI), o6 canvas, mod-*, personal-agent, payment/G-04/Decision/GPU/deepseek-harness  
**NO push / NO PR**

## 1) Audit — existing ingest / retrieve / model_input

Baseline read: `docs/design/2026-10-23-创作团队系统/03-语料知识库与创作机制.md`, `backend/internal/knowledge/`, `data/knowledge_*`, `docs/help/articles/knowledge-and-inspiration.md`, `docs/testing/2026-10-26-knowledge-inspiration-permission.md`.

| Path | What exists today | Gap for RAG |
| --- | --- | --- |
| Trend ingest | `knowledge.Service` public feed refresh → curated `knowledge_memes` candidates | Not a corpus chunk index; no embeddings |
| Curated store | `knowledge_memes` + verify/status/expiry | No durable chunk / vector table |
| model_input rights | grant/withdraw commands + `KnowledgeModelInputPermission` on meme; `KnowledgeReferenceForMeme` gates body | Single axis only (`model_input`); design also has analyze/index/adapt/export/share |
| Drama knowledge-sources | Prepare/admit/send with pinned `KnowledgeReference` digests | Selection of known IDs, not query→retrieve |
| Retrieve API | **Missing before this batch** | Added thin keyword stand-in below |
| Vector / cloud RAG | None; no embedding provider key in-repo | **Blocked** — do not fake as shipped |

Honest conclusion: pre-Batch1 knowledge is meme feeds + explicit model_input grant + reference digests for drama send. It is **not** vector RAG. Batch1 lands a **permission-filtered keyword retrieve** over already-verified curated memes, labeled `engine=local_keyword_standin`.

## 2) What landed (thin slice)

| Piece | Location | Behavior |
| --- | --- | --- |
| Keyword retrieve core | `backend/internal/knowledge/retrieve.go` | `RetrieveFromCorpus` / `IndexModelInputChunks` / `Service.Retrieve` |
| Corpus list (no permission prefilter) | `backend/internal/data/knowledge_retrieve.go` | Verified + unexpired memes; retrieve loop distinguishes no-hit vs denied |
| HTTP | `POST /api/v1/knowledge/retrieve` via `registerKnowledgeRetrieve` | Session/bearer; `Cache-Control: private, no-store` |
| OpenAPI | `registerKnowledgeRetrieveOpenAPI` | Reuses existing `KnowledgeReference` schema (no duplicate def) |
| Unit tests | `knowledge/retrieve_test.go`, `httpapi/knowledge_retrieve_openapi_test.go` | empty / no_hit / denied-no-body / allowed hits / unsupported purpose |

Rules enforced:

- Denied / unknown / expired model_input → **never** emit chunk body; error `knowledge_permission_unavailable`.
- Lexical no match → HTTP 200, `status=no_hit`, empty `hits`.
- Empty query → `invalid_argument`.
- Purpose other than `model_input` → `invalid_argument` (not faked as allowed).
- No model dispatch, no payment, no GPU claim.

## 3) API contract for rag-2

### `POST /api/v1/knowledge/retrieve`

Auth: session cookie or bearer (same as other `/knowledge/*`).  
Body max: 64 KiB (OpenAPI `x-orafo-request-body-max-bytes`).

**Request**

```json
{
  "query": "information gap coworker",
  "purpose": "model_input",
  "limit": 8
}
```

| Field | Required | Notes |
| --- | --- | --- |
| `query` | yes | 1..200 runes after trim; whitespace/comma/semicolon/`|` split into terms; all terms must match document blob |
| `purpose` | no (default `model_input`) | Batch1 **only** `model_input` |
| `limit` | no (default 8) | 1..20 |

**Success 200**

```json
{
  "status": "ok",
  "engine": "local_keyword_standin",
  "query": "information gap coworker",
  "purpose": "model_input",
  "hits": [
    {
      "chunkId": "<knowledgeId>:summary:1",
      "field": "summary",
      "text": "...",
      "score": 3,
      "reference": {
        "knowledgeId": "...",
        "revision": 3,
        "documentDigest": "...",
        "permissionRevision": 1,
        "permissionDigest": "..."
      }
    }
  ],
  "matchedDocuments": 1,
  "deniedOrUnknownMatched": 0
}
```

| `status` | When |
| --- | --- |
| `ok` | ≥1 permission-allowed hit |
| `no_hit` | no lexical document match (`hits=[]`, HTTP 200) |

`engine` is always `local_keyword_standin` until a durable vector path + key exist. UI must not label this as cloud vector RAG.

**Errors (structured `Error` body, same as rest of API)**

| Code | Typical HTTP | Meaning for UI |
| --- | --- | --- |
| `invalid_argument` | 400 | empty/too-long query, bad limit, unsupported purpose |
| `forbidden` / auth | 401/403 | no session / workspace access |
| `knowledge_permission_unavailable` | 400 (default fail map) | lexical matches existed but **none** had current explicit model_input; **hits empty; never fake-send body** |
| store / DB unavailable | 5xx / as existing | do not invent hits |

Partial success: if some docs match and are allowed, response is `ok` with only allowed hits; denied matches increment `deniedOrUnknownMatched` but do not appear in `hits`.

## 4) Tests run

Commands (from worktree `backend/`):

```text
go test ./internal/knowledge/ -count=1 -run "Retrieve|IndexModelInput"
go test ./internal/httpapi/ -count=1 -run "KnowledgeRetrieveOpenAPI"
```

**GREEN** (Asia/Singapore 2026-10-30):

`	ext
ok  	orafo/internal/knowledge	(~3.8–8.1s)   # Retrieve|IndexModelInput
ok  	orafo/internal/httpapi	(~8.0s)         # KnowledgeRetrieveOpenAPI
`

Tip after land: 1787d9058c889034a37c0a2b11b61d2f6fd39406 (this handoff amend may bump tip).

## 5) Residual / blockers (honest)

| Item | Status |
| --- | --- |
| Durable chunk / vector table + embeddings | **Blocked** — no cloud vector key; stand-in only |
| Multi-axis rights (analyze/index/adapt/export/share) | Residual — Batch1 gates on existing `modelInputPermission` only |
| Payment / G-04 / Decision enablement | Out of scope — not faked |
| GPU / deepseek-harness | Out of scope — not faked |
| Knowledge library UI | Owned by **rag-2** — do not touch `web/components/knowledge-library*` |
| PG integration test for ListKnowledgeRetrieveCorpus | Needs `ORAFO_TEST_DATABASE_URL`; unit retrieve path is pure in-memory fixtures |
| Explicit HTTP status for `knowledge_permission_unavailable` | Currently default 400 via `fail()`; 管理员 may want dedicated 403 mapping without changing drama paths |

## 6) Decisions needed from orafo管理员

1. Confirm Batch1 UI may call `POST /knowledge/retrieve` and show `engine=local_keyword_standin` honesty copy (not “vector RAG”).
2. Whether `knowledge_permission_unavailable` on retrieve should stay default **400** or get an explicit **403** in `fail()` (shared with drama knowledge paths).
3. Next batch: durable local PG keyword/tsvector vs wait for embedding provider key — pick one before claiming “RAG index”.
4. Whether analyze/index axes must be separate grants before any non-`model_input` retrieve purpose is opened.

## 7) Files touched this batch

- `backend/internal/knowledge/retrieve.go`
- `backend/internal/knowledge/retrieve_test.go`
- `backend/internal/data/knowledge_retrieve.go`
- `backend/internal/httpapi/knowledge_retrieve.go`
- `backend/internal/httpapi/knowledge_retrieve_openapi.go`
- `backend/internal/httpapi/knowledge_retrieve_openapi_test.go`
- `backend/internal/httpapi/server.go` (wire register)
- `backend/internal/httpapi/openapi.go` (wire OpenAPI)
- `docs/handoffs/R-1030-rag-track-a.md`

---

## Batch2 (2026-10-30 Asia/Singapore) — approved follow-up

**Admin decisions applied**

1. UI must label `local_keyword_standin` / keyword stand-in — never "vector RAG".
2. `knowledge_permission_unavailable` → **HTTP 403** (code unchanged); empty/no-hit/bad args stay **400**.
3. Durable **PG keyword/tsvector** thin slice landed; embedding/cloud vector still **blocked**.
4. Non-`model_input` purposes still require per-axis grants — missing rights deny (Batch2 still only accepts `model_input`).

### Contract delta for rag-2

| Item | Change |
| --- | --- |
| Request/response field names | **Unchanged** (`status`, `engine`, `hits`, `matchedDocuments`, `deniedOrUnknownMatched`, …) |
| `engine` value | Still `local_keyword_standin` |
| `knowledge_permission_unavailable` | HTTP **403** (was default 400) |
| Storage | Chunks now durable in `knowledge_retrieve_chunks` (keyword `search_text` + `tsvector('simple')`) |

### Landed

- `fail()` maps `knowledge_permission_unavailable` → 403; unit test `TestKnowledgePermissionUnavailableHTTPStatus`
- Migration `157_knowledge_retrieve_chunks.sql`
- `data.BuildKnowledgeRetrieveChunks` / `SyncKnowledgeRetrieveIndexTx` / `SearchKnowledgeRetrieveChunksTx` / `SyncAndSearchKnowledgeRetrieve`
- `Service.Retrieve` syncs PG index then keyword-searches; grant/withdraw hooks upsert/delete chunks
- OpenAPI documents 403 for permission unavailable

### Residual

- No `ORAFO_TEST_DATABASE_URL` in this agent run → PG integration tests for index sync **not executed** here; pure unit tests cover builders + HTTP status + in-memory retrieve
- Cloud embeddings / vector similarity still blocked (no key)
- Multi-axis analyze/index/adapt/export/share grants not implemented
- Chinese FTS: `simple` tsvector is durable scaffolding; primary matcher remains `strpos` on `search_text` (same honesty as Batch1 keyword)

---

## Batch3 (2026-10-30 Asia/Singapore) — migration renumber + isolated PG

### Migration conflict fix

- Renamed **`154_knowledge_retrieve_chunks.sql` → `157_knowledge_retrieve_chunks.sql`**.
- Numbers **154–156 reserved for personal-agent** — do not reclaim.
- Table/index names unchanged (`knowledge_retrieve_chunks`).

### Isolated PG integration

Container (ephemeral; torn down after run; host port **55457** because 55432 was already allocated by unrelated orafo-v1-postgres-1):

```text
docker run -d --name orafo-rag1-pg-157 `
  -e POSTGRES_PASSWORD=orafo_test `
  -e POSTGRES_USER=orafo `
  -e POSTGRES_DB=orafo_test `
  -p 55457:5432 postgres:16-alpine

$env:ORAFO_TEST_DATABASE_URL = "postgres://orafo:orafo_test@127.0.0.1:55457/orafo_test?sslmode=disable"
go test ./internal/data/ -count=1 -run "TestKnowledgeRetrieveChunksPGKeywordTsvector|BuildKnowledgeRetrieveChunks|NormalizeKnowledgeRetrieveTerms|MigrationNumbering"
docker rm -f orafo-rag1-pg-157
```

Not the desktop app DB. `testStore` creates a throwaway schema per test.

### Contract

Unchanged for rag-2: fields + `engine=local_keyword_standin`; `knowledge_permission_unavailable` → HTTP 403.

### Residual

- Embedding/cloud vector still blocked.
- Multi-axis grants still not built.
- CJK: strpos on `search_text`; `tsvector('simple')` scaffolding only.

---

## Batch4 (2026-10-30 Asia/Singapore) — knowledge doc/chunk lifecycle honest thin slice

### Landed

1. **Ingest / index failure shapes (no fake success)**
   - `ReplaceKnowledgeRetrieveChunksTx` with empty rows → `invalid_argument` (must use `DeleteKnowledgeRetrieveChunksTx` to clear). Silent empty replace removed.
   - Retrieve distinguishes permission denial vs index/ingest failure:
     - `deniedOrUnknownMatched` ← `knowledge_permission_unavailable` only
     - `indexFailedMatched` (additive) ← `knowledge_unavailable` / other chunk-build failures
   - Empty hits + denied → `knowledge_permission_unavailable` (HTTP **403**)
   - Empty hits + indexFailed only → `knowledge_unavailable` (HTTP **400**, never fake `no_hit` / never invent hits)
   - Sync/search store errors propagate (no fake hits)

2. **Empty corpus retrieve** matches unit behavior: `RetrieveFromCorpus(nil|[])` and Service path with zero verified docs → HTTP 200 `status=no_hit`, empty `hits`, counters 0.

3. **Permission-change ↔ chunks consistency**
   - Grant upsert / withdraw delete (Batch2) retained
   - **Hardened**: `PatchKnowledgeMeme` deletes durable retrieve chunks in the same tx after `clearKnowledgePermission` (archive/content patch no longer leaves stale granted bodies until next retrieve)
   - Corner tests: patch clears index; withdraw→re-grant restores index; empty corpus honest no_hit; empty Replace fails

4. **CJK strategy documented (honest)**
   - Response + OpenAPI additive `matchStrategy=strpos_and_tsvector_simple`
   - Matcher = `strpos` on `search_text` (all terms AND); ranking scaffolding = `tsvector('simple')` / `ts_rank`
   - **Never** claim a Chinese tokenizer/segmenter engine

### Contract for rag-2 (stable + additive honesty)

| Field / code | Change |
| --- | --- |
| `engine` | unchanged `local_keyword_standin` |
| `knowledge_permission_unavailable` | still HTTP **403** |
| Existing field names | unchanged |
| `matchStrategy` | **additive** const `strpos_and_tsvector_simple` |
| `indexFailedMatched` | **additive** int counter |
| `knowledge_unavailable` on retrieve | when allowed matches failed chunk/index build; HTTP **400**; hits empty |

Still **forbidden**: embedding/cloud vectors; multi-axis grants beyond `model_input`.

### Tests (Asia/Singapore 2026-10-30)

```text
go test ./internal/knowledge/ -count=1 -run "Retrieve|IndexModelInput"   # GREEN
go test ./internal/data/ -count=1 -run "BuildKnowledgeRetrieveChunks|NormalizeKnowledgeRetrieveTerms|ReplaceKnowledgeRetrieveChunksTxEmpty"  # GREEN
go test ./internal/httpapi/ -count=1 -run "KnowledgeRetrieve|KnowledgePermission|KnowledgeUnavailable"  # GREEN

# Isolated PG (ephemeral docker host port 55458; torn down after):
$env:ORAFO_TEST_DATABASE_URL = "postgres://orafo:orafo_test@127.0.0.1:55458/orafo_test?sslmode=disable"
go test ./internal/data/ -count=1 -run "TestKnowledgeRetrieveChunksPGKeywordTsvector|TestKnowledgeRetrieveChunksPermissionPatchClearsIndex|TestKnowledgeRetrieveChunksRegrantRestoresIndex|TestKnowledgeRetrieveEmptyCorpusHonestNoHit|TestKnowledgeRetrieveGrantEmptyBodyFailsHonestly"
# GREEN
```

### Residual

- Embedding / cloud vector path still blocked (no key)
- Multi-axis analyze/index/adapt/export/share grants not built
- Allowed-but-empty-body memes are rare in practice (validate requires mechanism/uses/pitfalls for verify); shape + finalize path covered in unit tests
- No Chinese FTS config / segmenter planned in Track A

### Decisions needed

None blocking for Batch4 thin slice. Optional later: whether rag-2 UI should surface `indexFailedMatched` / `knowledge_unavailable` copy distinctly from permission-denied.


## Batch5 (2026-10-30 Asia/Singapore) — OpenAPI honesty + soft archive + upload stub

### Landed

1. **Documented retrieve honesty fields (OpenAPI + this handoff)**
   - `matchStrategy` const `strpos_and_tsvector_simple`: all terms via SQL `strpos` AND on lowercased `search_text`; ranking scaffold = `to_tsvector('simple')` / `ts_rank`. **CJK honesty**: Chinese matches as substring only — **no** Chinese tokenizer, segmenter, or zh FTS config. Never label as vector RAG.
   - `indexFailedMatched`: count of lexical matches that have `model_input` but failed chunk/index build; when hits empty and this >0 with `deniedOrUnknownMatched=0` → `knowledge_unavailable` (HTTP 400), never fake no_hit / invent hits.

2. **Soft archive aligned with rag-2 (extend Patch; no parallel archive API)**
   - Real backend already: `PATCH /api/v1/knowledge/memes/{id}` with `status=archived` retains the row, clears `model_input`, deletes durable retrieve chunks in the same tx (Batch4).
   - OpenAPI Patch / status enum descriptions now state soft-archive semantics and that archived docs are excluded from retrieve corpus (must not pretend to be live indexed content).
   - Corpus SQL remains `status='verified'` + unexpired only.
   - PG test `TestKnowledgeRetrieveArchivedExcludedFromCorpusAndIndex` asserts: pre-archive hit → archive → gone from corpus, chunks=0, no hit leak.

3. **Hard DELETE honesty**
   - `DELETE /api/v1/knowledge/memes/{id}` registered; returns `Error` `code=not_implemented` HTTP **404**. Never fakes a purge. Soft-archive via PATCH instead.
   - OpenAPI documents 404/`not_implemented` only (no 200 success for hard delete).

4. **Dedicated upload honesty**
   - No real dedicated knowledge file/document upload/storage path.
   - `POST /api/v1/knowledge/upload` registered; returns `Error` `code=not_implemented` HTTP **404**. Does **not** fake-complete upload/storage.
   - Curated text candidates remain `POST /knowledge/memes/import`.
   - Fail map: `not_implemented` → HTTP 404 (alongside `not_found` / `asset_missing`).

5. Still forbidden: embeddings/cloud vectors; multi-axis grants. Retrieve contract stable; archive/upload endpoints additive for rag-2.

### Contract for rag-2 (Batch5 deltas)

| Path / field | Behavior |
| --- | --- |
| `matchStrategy` | documented meaning + CJK honesty (additive; already in response) |
| `indexFailedMatched` | documented meaning (additive; already in response) |
| `PATCH /knowledge/memes/{id}` `status=archived` | **soft archive** (real): row kept, permission cleared, chunks deleted; excluded from retrieve corpus |
| `DELETE /knowledge/memes/{id}` | HTTP **404** `not_implemented` — use soft archive |
| `POST /knowledge/upload` | HTTP **404** `not_implemented` — no fake storage; use import for curated text |

Retrieve request/response field names unchanged. `engine=local_keyword_standin` unchanged. `knowledge_permission_unavailable` still HTTP **403**.

### Tests (Asia/Singapore 2026-10-30)

```text
go test ./internal/httpapi/ -count=1 -run "KnowledgeRetrieveOpenAPI|KnowledgeNotImplemented|KnowledgePermission|KnowledgeUnavailable|KnowledgeOpenAPI|KnowledgeRetrieveInvalid"
# GREEN
go test ./internal/knowledge/ -count=1 -run "Retrieve|IndexModelInput"   # GREEN
go test ./internal/data/ -count=1 -run "BuildKnowledgeRetrieveChunks|NormalizeKnowledgeRetrieveTerms|ReplaceKnowledgeRetrieveChunksTxEmpty"  # GREEN

# Isolated PG (ephemeral docker host port 55459; torn down after):
$env:ORAFO_TEST_DATABASE_URL = "postgres://orafo:orafo_test@127.0.0.1:55459/orafo_test?sslmode=disable"
go test ./internal/data/ -count=1 -run "TestKnowledgeRetrieveChunksPGKeywordTsvector|TestKnowledgeRetrieveChunksPermissionPatchClearsIndex|TestKnowledgeRetrieveChunksRegrantRestoresIndex|TestKnowledgeRetrieveEmptyCorpusHonestNoHit|TestKnowledgeRetrieveGrantEmptyBodyFailsHonestly|TestKnowledgeRetrieveArchivedExcludedFromCorpusAndIndex"
# GREEN
go test ./internal/httpapi/ -count=1 -run "TestKnowledgeUploadAndHardDeleteNotImplementedHTTP|TestKnowledgeOpenAPIHasAllRoutesAndClosedInputs|TestKnowledgeNotImplementedHTTPStatus|TestKnowledgeRetrieveOpenAPIMatchStrategy"
# GREEN
```

### Residual

- Embedding / cloud vector path still blocked
- Multi-axis grants still not built
- No Chinese FTS / segmenter in Track A
- Hard delete and dedicated binary upload remain intentionally unimplemented (honest 404)

### Decisions needed

None blocking. Optional: whether rag-2 UI should show a distinct empty-state when upload/DELETE return `not_implemented`, vs only exposing soft-archive + import flows.


## Batch6 (2026-10-30 Asia/Singapore) — Archived exclusion regressions + error-code table

### Landed

1. **Archived exclusion regressions (list + corpus agree)**
   - Extended PG `TestKnowledgeRetrieveArchivedExcludedFromCorpusAndIndex`: after soft-archive, `KnowledgeMemes` default list and `status=verified` exclude the id (and never leak `status=archived` as live); explicit `status=archived` still returns the management row; retrieve corpus + search remain free of the id/chunks/hits.
   - Complementary HTTP `TestKnowledgeHTTPArchivedExcludedFromDefaultAndVerifiedList`: import → verify → PATCH archived → default/`status=verified` list omit id; `status=archived` returns it.
   - List SQL already excluded archived when status filter empty; verified filter cannot match archived CASE mapping. No production list-path bug found; regressions lock the contract for rag-2.

2. **Track A knowledge error-code → HTTP status table**
   - Documented in OpenAPI via `x-orafo-knowledge-error-codes` on `POST /knowledge/retrieve`, `GET /knowledge/memes`, `DELETE /knowledge/memes/{id}`, `POST /knowledge/upload` (shared helper `knowledgeTrackAErrorCodeTable`).
   - Unit table `TestKnowledgeTrackAErrorCodeHTTPStatusTable` mirrors `fail()`/`server.go` for codes handlers actually emit (no invented codes).
   - OpenAPI test `TestKnowledgeOpenAPIErrorCodeTable` asserts the extension + archived list summary honesty.

### Error-code table (contract for rag-2)

| Error.code | HTTP | When |
| --- | --- | --- |
| `knowledge_permission_unavailable` | **403** | Retrieve: lexical matches exist but none have current `model_input`; hits empty; never fake-send body |
| `knowledge_unavailable` | **400** | Retrieve: allowed matches failed chunk/index build; no fake hits |
| `not_implemented` | **404** | `DELETE /knowledge/memes/{id}` hard delete; `POST /knowledge/upload` dedicated upload — never fake success |
| `invalid_argument` | **400** | Empty/bad retrieve query, unsupported purpose, bad limit, bad meme JSON/fields/status filter |
| `forbidden` | **403** | Invalid principal or insufficient membership/editor role |
| `not_found` | **404** | Meme id missing in workspace |
| `revision_conflict` | **409** | Meme/import/model-input CAS conflict or refresh lease takeover |
| `unauthenticated` | **401** | Missing/invalid session or bearer (middleware) |

Default `fail()` status is 400 unless listed above. Soft-archive remains `PATCH status=archived` (not an error).

### List / archive behavior (contract for rag-2)

| Surface | Archived behavior |
| --- | --- |
| Retrieve corpus (`ListKnowledgeRetrieveCorpus`) | `status='verified'` + unexpired only — archived never present |
| Durable chunks / retrieve hits | Cleared on archive; no hit leak |
| `GET /knowledge/memes` (empty status) | Excludes archived (SQL + post-filter) |
| `GET /knowledge/memes?status=verified` | Never returns archived as verified/live |
| `GET /knowledge/memes?status=archived` | Soft-archived management rows only — not live/indexable corpus |

### Tests (Asia/Singapore 2026-10-30)

```text
go test ./internal/httpapi/ -count=1 -run "KnowledgeRetrieve|KnowledgeNotImplemented|KnowledgePermission|KnowledgeUnavailable|KnowledgeOpenAPI|KnowledgeUpload|KnowledgeMemes|KnowledgeHTTPArchived|KnowledgeTrackAError"
# GREEN (plus focused unit suites)

# Isolated PG (ephemeral docker; torn down after):
go test ./internal/data/ -count=1 -run "TestKnowledgeRetrieveArchivedExcludedFromCorpusAndIndex|KnowledgeRetrieve"
# GREEN
```

### Residual

- Embedding / cloud vector path still blocked
- Multi-axis grants still not built
- No Chinese FTS / segmenter in Track A
- Hard delete and dedicated binary upload remain intentionally unimplemented (honest 404)

### Decisions needed

None blocking.


## Batch7 (2026-10-30 Asia/Singapore) — Boundary honesty + Track A CLEAR for rag-2

### Landed

1. **Retrieve/list residual boundary honesty**
   - Defense-in-depth: `liveRetrieveCorpusDoc` in `RetrieveFromCorpus` / `matchStats` skips non-verified or expired memes (aligned with `ListKnowledgeRetrieveCorpus` SQL). Archived/candidate/expired never become live hits or inflate match counters even if passed into the in-memory helper.
   - Unit matrix: empty query / bad purpose / bad limit → `invalid_argument`; empty corpus & no lexical match & archived-only → HTTP-shape `no_hit` (200 path); denied-only → `knowledge_permission_unavailable`; index-failed finalize → `knowledge_unavailable`.
   - HTTP PG: unauthenticated retrieve → 401; empty query / bad purpose / bad limit → 400 `invalid_argument`; empty corpus → 200 `no_hit` with engine/matchStrategy honesty.
   - OpenAPI additive `x-orafo-knowledge-retrieve-outcomes` on `POST /knowledge/retrieve` (ok / no_hit / error outcomes + HTTP). Error-code table from Batch6 unchanged.

2. **Hard delete / binary upload** remain honest **404** `not_implemented` (unchanged).

3. **Track A CLEAR for Track B (rag-2)** — no further Track A API gaps in scope.

### CLEAR inventory (Track A complete for handoff)

| Area | Status |
| --- | --- |
| `POST /knowledge/retrieve` | Stable contract; keyword/tsvector stand-in; permission + index failure honesty |
| Durable `knowledge_retrieve_chunks` + mig 157 | Landed; grant/withdraw/patch archive sync |
| Soft archive `PATCH status=archived` | Real; clears permission + chunks; excluded from corpus/list defaults |
| `GET /knowledge/memes` archived filtering | Default/verified exclude; `status=archived` management-only |
| `DELETE /knowledge/memes/{id}` | Honest 404 `not_implemented` |
| `POST /knowledge/upload` | Honest 404 `not_implemented` |
| OpenAPI error-code + retrieve-outcomes tables | Documented for rag-2 |
| Embeddings / multi-axis / zh FTS | Explicitly **out of scope** (forbidden in Track A) |

### Contract bullets to hand to Track B (rag-2)

- `engine=local_keyword_standin`; `matchStrategy=strpos_and_tsvector_simple` (CJK = substring `strpos` only — **no** Chinese tokenizer/segmenter/zh FTS; never label as vector RAG).
- Retrieve success: HTTP **200** `status=ok|no_hit`. `no_hit` = empty corpus, no lexical match, or only non-live (archived/expired/candidate) docs — **not** an error.
- `knowledge_permission_unavailable` → HTTP **403** (matches without `model_input`; never fake-send body).
- `knowledge_unavailable` → HTTP **400** (allowed match failed chunk/index; never fake `no_hit`).
- `invalid_argument` → HTTP **400** (empty query, purpose≠`model_input`, limit∉[1,20], bad meme inputs).
- `not_implemented` → HTTP **404** for hard DELETE and dedicated upload — use soft-archive + import.
- Soft archive: `PATCH /knowledge/memes/{id}` `status=archived` (row kept; not hard-delete).
- Live corpus = **verified + unexpired** only; default meme list excludes archived; `?status=archived` is management, not indexable corpus.
- Additive fields already present: `matchStrategy`, `indexFailedMatched`, OpenAPI `x-orafo-knowledge-error-codes`, `x-orafo-knowledge-retrieve-outcomes`.
- Still **not** provided by Track A: embeddings/cloud vectors; multi-axis grants; Chinese FTS/segmenter; successful hard delete; dedicated binary upload/storage.

### Tests (Asia/Singapore 2026-10-30)

```text
go test ./internal/knowledge/ -count=1 -run "Retrieve|IndexModelInput"   # GREEN
go test ./internal/httpapi/ -count=1 -run "KnowledgeRetrieveOpenAPI|KnowledgeOpenAPI|KnowledgeNotImplemented|KnowledgePermission|KnowledgeUnavailable|KnowledgeTrackAError|KnowledgeRetrieveInvalid"  # GREEN

# Isolated PG (ephemeral docker host port 55460; torn down after):
$env:ORAFO_TEST_DATABASE_URL = "postgres://orafo:orafo_test@127.0.0.1:55460/orafo_test?sslmode=disable"
go test ./internal/data/ -count=1 -run "TestKnowledgeRetrieveChunksPGKeywordTsvector|TestKnowledgeRetrieveChunksPermissionPatchClearsIndex|TestKnowledgeRetrieveChunksRegrantRestoresIndex|TestKnowledgeRetrieveEmptyCorpusHonestNoHit|TestKnowledgeRetrieveGrantEmptyBodyFailsHonestly|TestKnowledgeRetrieveArchivedExcludedFromCorpusAndIndex"
# GREEN
go test ./internal/httpapi/ -count=1 -run "TestKnowledgeRetrieveHTTPBoundaryEmptyAuthNoHit|TestKnowledgeHTTPArchivedExcludedFromDefaultAndVerifiedList|TestKnowledgeUploadAndHardDeleteNotImplementedHTTP"
# GREEN
```

### Residual / blockers

- None inside Track A retrieve/list API scope.
- Product/UI (rag-2) still to consume contract; embeddings/multi-axis/zh FTS deferred by binding decisions.

### Decisions needed

None blocking Track A close. Optional later (Track B+): whether to build embeddings, multi-axis grants, or zh segmentation under a new track — not Track A.


## Batch8 (2026-10-30 Asia/Singapore) — Track A CLEAR-by-inventory

### CLEAR-by-inventory (binding tip SHAs)

Track A retrieve/index/permission slice is **CLEAR** for Track B (rag-2) handoff at the tips below. Prefer this inventory over re-auditing Batches 1–4 narrative.

| Batch | Tip SHA (full) | Focus |
| --- | --- | --- |
| Batch5 | `050c2b5e44b7c6275d10296d8f6d60cffe5224e0` | OpenAPI honesty (`matchStrategy`, `indexFailedMatched`); soft archive; hard DELETE + dedicated upload honest 404 `not_implemented` |
| Batch6 | `1dee7127e7d34bcc5c71514db989b7c50199aa0d` | Archived exclusion regressions (list + corpus); `x-orafo-knowledge-error-codes` table |
| Batch7 | `e141fa47ff7bc3e6822e1d1cfb6a38db3971670f` | Boundary honesty matrix; `liveRetrieveCorpusDoc`; `x-orafo-knowledge-retrieve-outcomes`; Track A CLEAR declaration |

Batch8 tip (this commit) adds only CLEAR-by-inventory docs + thin grant-ingest OpenAPI honesty; no new retrieve field names.

### Explicitly out of scope (Track A — do not expect from these tips)

- **Embeddings / cloud vector RAG** — blocked; `engine=local_keyword_standin` only; do not fake-open embedding paths
- **Multi-axis grants** (analyze / index / adapt / export / share) — only `model_input`
- **Chinese FTS / segmenter / zh config** — CJK = `strpos` substring only
- **Hard delete** — `DELETE /knowledge/memes/{id}` remains HTTP **404** `not_implemented`
- **Dedicated upload/storage** — `POST /knowledge/upload` remains HTTP **404** `not_implemented`

### Index / ingest / chunk-status honesty audit (Batch8)

- **No dedicated** `/knowledge/index`, `/knowledge/ingest`, or chunk-status HTTP APIs exist in Track A.
- **Ingest path** = side-effect of `POST /knowledge/memes/{id}/model-input/commands` **grant** (Build + Replace durable `knowledge_retrieve_chunks`); **withdraw** deletes chunks.
- Behavior already locked by Batches 4–7 unit/PG tests (`Build…EmptyBodyUnavailable`, `Replace…EmptyIsHonestFailure`, `GrantEmptyBodyFailsHonestly`, retrieve `knowledge_unavailable` / permission / archive).
- **Thin fill this batch**: OpenAPI on model-input **grant** now documents durable keyword ingest side-effect, `knowledge_unavailable` on empty/unindexable body (never fake-succeed ingest), withdraw chunk delete, no embeddings, no dedicated chunk-status API; attaches `x-orafo-knowledge-error-codes`. Error-table row for `knowledge_unavailable` also names the grant path.
- **Did not** open embedding/vector endpoints or invent a chunk-status API.

### Track B (rag-2) contract bullets (unchanged core + Batch8 note)

Archived exclusion + error-code / retrieve-outcomes tables from Batch6–7 are **unchanged** and remain authoritative:

- `engine=local_keyword_standin`; `matchStrategy=strpos_and_tsvector_simple` (CJK substring only — never label vector RAG).
- Retrieve HTTP **200** `status=ok|no_hit`; `no_hit` is not an error.
- `knowledge_permission_unavailable` → **403**; `knowledge_unavailable` → **400** (retrieve **and** grant-ingest when Build fails); never fake hits / fake-succeed ingest.
- `invalid_argument` → **400**; `not_implemented` → **404** (hard DELETE + dedicated upload).
- Soft archive: `PATCH … status=archived` (row kept; clears `model_input` + chunks); live corpus = verified+unexpired only; default list excludes archived.
- OpenAPI: `x-orafo-knowledge-error-codes`, `x-orafo-knowledge-retrieve-outcomes`; grant path documents ingest honesty (Batch8).
- Still **not** provided: embeddings; multi-axis grants; Chinese FTS; successful hard delete; dedicated binary upload; dedicated chunk-status API.

### Tests (Asia/Singapore 2026-10-30)

```text
go test ./internal/httpapi/ -count=1 -run "KnowledgeModelInputOpenAPI|KnowledgeRetrieveOpenAPI|KnowledgeOpenAPI|KnowledgeTrackAError|KnowledgeNotImplemented"
# GREEN
go test ./internal/knowledge/ -count=1 -run "Retrieve|IndexModelInput"   # GREEN

# Isolated PG (ephemeral docker host port 55461; torn down after):
go test ./internal/data/ -count=1 -run "TestKnowledgeRetrieveChunksPGKeywordTsvector|TestKnowledgeRetrieveChunksPermissionPatchClearsIndex|TestKnowledgeRetrieveChunksRegrantRestoresIndex|TestKnowledgeRetrieveEmptyCorpusHonestNoHit|TestKnowledgeRetrieveGrantEmptyBodyFailsHonestly|TestKnowledgeRetrieveArchivedExcludedFromCorpusAndIndex"
# GREEN
```

### Residual / decisions

- None blocking Track A close.
- Optional Track B+: embeddings / multi-axis / zh segmentation under a **new** track — not Track A.
- No push / no PR from this worktree.


## Batch9 (2026-10-30 Asia/Singapore) — OpenAPI sync + Track A parked

### OpenAPI / `x-orafo-knowledge-*` re-check vs Track B mapping

Compared live `fail()`/`server.go` + OpenAPI extensions to Batch6–8 contract tables. **No HTTP mapping drift.**

| Extension / surface | Track B expectation | Status |
| --- | --- | --- |
| `x-orafo-knowledge-error-codes` | code→HTTP: permission 403, unavailable 400, not_implemented 404, invalid 400, forbidden 403, not_found 404, revision_conflict 409, unauthenticated 401 | Matches `server.go` (`knowledge_unavailable` = default 400) |
| `x-orafo-knowledge-retrieve-outcomes` | ok/no_hit 200; invalid/unavailable 400; permission 403; unauthenticated 401 | On `POST /knowledge/retrieve` only — correct |
| Archive | soft = `PATCH status=archived`; list default/verified exclude; `?status=archived` management | OpenAPI + PG/HTTP regressions unchanged |
| Upload / hard DELETE | HTTP **404** `not_implemented` | Unchanged |
| Grant ingest | `knowledge_unavailable` on empty body; never fake-succeed | Batch8 OpenAPI; unchanged |

**Thin sync this batch:** attach `x-orafo-knowledge-error-codes` to **`PATCH /knowledge/memes/{id}`** (soft-archive path Track B will call) and assert it (plus grant POST) in `TestKnowledgeOpenAPIErrorCodeTable`. No retrieve field / outcome changes. Still **no** embeddings / multi-axis / CJK FTS / hard-delete success / dedicated upload.

### 契约 checklist (rag-2 main-desk smoke)

Keyed to Track A CLEAR tips (do not require Batch9 for runtime behavior):

- Boundary / outcomes tip: `e141fa47ff7bc3e6822e1d1cfb6a38db3971670f` (Batch7)
- CLEAR-by-inventory + grant-ingest OpenAPI tip: `08c924329c63e82f49de6c868f03b79ed1b80b49` (Batch8)

Smoke against a workspace with session/bearer:

1. **Retrieve empty / no_hit** — `POST /api/v1/knowledge/retrieve` empty corpus or no lexical match → HTTP **200** `status=no_hit`, `engine=local_keyword_standin`, `matchStrategy=strpos_and_tsvector_simple`; hits `[]`. Not an error toast.
2. **Retrieve bad args** — empty query / `purpose`≠`model_input` / limit outside 1..20 → **400** `invalid_argument`.
3. **Retrieve denied** — lexical match without current `model_input` → **403** `knowledge_permission_unavailable`; never show fake body.
4. **Retrieve index-failed** — allowed match that cannot build chunks → **400** `knowledge_unavailable` (use `indexFailedMatched` honesty if UI surfaces counts); never fake `no_hit` hits.
5. **Soft archive** — `PATCH /api/v1/knowledge/memes/{id}` `status=archived` → row kept; default + `status=verified` list omit id; `status=archived` list still shows management row; subsequent retrieve corpus has no hit/chunks for id.
6. **Hard DELETE honesty** — `DELETE /api/v1/knowledge/memes/{id}` → **404** `not_implemented`; UI must route to soft-archive, not treat as purged.
7. **Upload honesty** — `POST /api/v1/knowledge/upload` → **404** `not_implemented`; curated text via import only.
8. **OpenAPI extensions present** — client/codegen may read `x-orafo-knowledge-error-codes` on retrieve, memes GET, memes PATCH, DELETE, upload, model-input grant; `x-orafo-knowledge-retrieve-outcomes` on retrieve.
9. **Forbidden expectations** — do **not** smoke embeddings, multi-axis grants, Chinese FTS, successful hard delete, or dedicated binary upload; those are out of scope until a new track.

### Track A status: **parked**

Track A API/data/retrieve/permissions slice is CLEAR and parked awaiting product schedule for out-of-scope items (embeddings / multi-axis / zh FTS / hard delete / dedicated upload). Further Track A commits only if Track B finds a contract bug.

### Tests (Asia/Singapore 2026-10-30)

```text
go test ./internal/httpapi/ -count=1 -run "KnowledgeOpenAPIErrorCode|KnowledgeRetrieveOpenAPI|KnowledgeModelInputOpenAPI|KnowledgeTrackAError|KnowledgeNotImplementedHTTPStatus|KnowledgeOpenAPIHasAllRoutes"
# GREEN (unit; no new PG required for OpenAPI-only sync)
```

### Residual / decisions

- None blocking. Track A parked.
- Product: schedule out-of-scope items under a new track when needed.
- No push / no PR.
