# Batch S.1 — dual-account desk blocker investigation (agent 33)

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo\.local\personal-agent-20261030`
- Branch: `codex/personal-agent-audit-20261030`
- Parent tip investigated: `f47058813` (Batch S)
- PR: **#18** (unchanged; no merge)
- Scope: docs (+ honesty only). **No feat.** No new migration. No browser steal from 33. No DeletionMarker cron/full-chain fake. No mem-2 / conversation-history*. No payment/G-04/Decision/GPU/image/Meter.

## Verdict map (do not invent GREEN)

| # | Item | 33 status | S.1 root cause (this tip) | Product code bug? |
| --- | --- | --- | --- | --- |
| 1a | memories POST 400 `invalid_argument` | BLOCKED | Client body/ID contract mismatch (required `id`+`messageId`+`text`; canonical UUID; text 1–500) | No — contract as designed |
| 1a cross-write | blocked cascade | BLOCKED | Same as 1a (create never succeeded) | No |
| 1c / 2a / 3 / 5a | personal conv create 403 `NO_PERMISSION` | BLOCKED | `NO_PERMISSION` is **developer/persona gate only**; private create without `personaId` must not emit it | No regression found for private owner create |
| 2b | deletion-marker inspect path 404 | PARTIAL → **EXPECTED** | Inspect is **harness-only** (`InspectPersonalDeletionMarkerMixedKindOnce`); **no HTTP mount**; admin: HTTP 404 = **EXPECTED** | No — 404 expected for any HTTP inspect URL |
| 4 | scroll | WAITING | Vite not on tip UI (out of S.1) | n/a |
| 5b / 6 | node list/create 400 | WAITING | Missing required UUID body/query (`projectId`/`branchId`/`targetObjectId`/`id`) | No — contract as designed |

## 1) Memory create — contract

**Route:** `POST /api/v1/personal-agent/memories`  
**Register:** `backend/internal/httpapi/personal_agent.go` → `r.Post("/personal-agent/memories", s.createPersonalMemory)`  
**Handler:** `Server.createPersonalMemory` (`personal_agent_memory.go`) → `personalDecode` → `Store.CreatePersonalMemory` (`data/personal_agent_memory.go`).

**Decode required fields** (`personalDecode` switch on `*data.CreatePersonalMemory`): `id`, `messageId`, `text`. Rejects nulls, unknown/duplicate keys, multi-value JSON, non-object, >16 KiB → `invalid_argument`.

**Store rules** (`CreatePersonalMemory` + `personalAgentID` / `personalAgentText`):
- `id`, `messageId`: canonical UUID (`uuid.Parse` + `id.String() == s`, not Nil). Uppercase / non-canonical / empty → `invalid_argument`.
- `text`: trim; non-empty; ≤500 runes; valid UTF-8; no NUL.
- Optional: `projectId` (must exist in workspace), `supersedesId` + `supersedesRevision`.
- Auth: session (cookie or bearer). Cookie mutations require header `X-CSRF-Token` matching session (else `csrf_failed` 403 — not `invalid_argument`).
- Live membership required (`personalAccess`). Prefs `personalMemoryEnabled` does **not** gate create.

**Owner success example** (from `personal_memory_lifecycle_test.go`):

```http
POST /api/v1/personal-agent/memories
Cookie: orafo_session=<owner token>
X-CSRF-Token: <owner CSRF>
Content-Type: application/json

{"id":"<new uuid>","messageId":"<new uuid>","text":"自然光与克制对白"}
```

Expect **201** with memory projection. OpenAPI schema: `CreatePersonalMemory` in `personal_agent_openapi.go`.

**33 retry:** regenerate two lowercase canonical UUIDs; send exactly those three required fields; include CSRF for cookie session; do not send null/`expectedRevision`/unknown keys.

## 2) Personal conversation create — 403 `NO_PERMISSION`

**Outer path:** `POST /api/v1/runtime/personal/conversations`  
**Mount:** `server.go` StripPrefix `/api/v1/runtime` → harness router.  
**Inner route:** `POST /personal/conversations` (`Service.personalRoutes` in `personal_http.go`).

**Body:** required `id` (canonical UUID via `personalID`); optional `title` (default `新对话`); optional `personaId` (built-in member enum).

**Write gate:** `personalAuthority(..., write=true)` → role must be `owner` or `editor`; else **`AUTH_REVOKED`** 403 (`personal_repository.go:personalAuthority`).

**Sole `NO_PERMISSION` source in backend:** `cmd/api/runtime.go` `SetDramaDeveloperAuthorize` — scoped token or `!ss.Developer`. Invoked from create **only when `personaId != ""`** (`personal_http.go` create handler lines ~94–98 via `requireProfessionalDeveloperHTTP`).

**OpenAPI 403 note** (`runtime_personal_openapi.go`): documents `AUTH_REVOKED` or CSRF — not `NO_PERMISSION` for private create.

**Root cause for 33 on this tip:**
1. Most likely: body included `personaId` (member path) without Developer session → exact `NO_PERMISSION`.
2. Or: mis-attributed `AUTH_REVOKED` / `csrf_failed` / `DRAMA_PROFESSIONAL_DEVELOPER_REQUIRED` (all HTTP 403) as `NO_PERMISSION` — check `error.code` string.
3. Ordinary private owner create **without** `personaId` should succeed (201/200) given owner|editor + CSRF.

**Correct private create example:**

```http
POST /api/v1/runtime/personal/conversations
Cookie: orafo_session=<owner token>
X-CSRF-Token: <owner CSRF>
Content-Type: application/json

{"id":"11111111-1111-4111-8111-111111111111","title":"创作讨论"}
```

**Member create** (needs Developer grant on session):

```json
{"id":"<uuid>","title":"成员讨论","personaId":"<catalog personaId>"}
```

**33 retry:** omit `personaId` for private isolation tests; confirm `error.code`; ensure role owner|editor + CSRF; only use personaId when intentionally testing member/Developer path.

### Admin decision (S.1b) — checklist default **private-only**

- Dual-account desk checklist rows for personal conversation create (1c / 2a / 3 / 5a) **default to private-only**: omit `personaId`.
- `member` + `personaId` (Developer-gated) is an **optional side track**, not part of the main dual-account table.
- Do not treat `NO_PERMISSION` on a personaId body as a private-create product bug.

## 3) DeletionMarker inspect — 404

**Symbol:** `Repository.InspectPersonalDeletionMarkerMixedKindOnce` (`personal_deletion.go`) — harness/PG honesty only.  
**Workers:** `ProcessPersonalDeletionMarkerOnce` / `…ExportRevokeOnce` / `…OutboxTombstoneOnce` — also harness-only.  
**HTTP:** none registered under `/api/v1/runtime` or elsewhere. DELETE personal conversation response **note** names these helpers; it does not expose an inspect URL.

Batch M/H/I/J handoffs already say harness inspect/process — **not** an HTTP path. Any desk GET/POST to a guessed `/…/deletion-marker…` URL → **404 expected**.

**Correct verify for 33:** do **not** HTTP-inspect. Use (a) personal DELETE honesty envelope + pending marker row, and/or (b) isolation `go test ./internal/harness/ -run TestInspectPersonalDeletion|TestProcessPersonalDeletion`. Full-chain/cron remains **not claimed**.

**Thin fix:** none (mounting HTTP inspect would be new product surface; forbidden fake chain).

### Admin decision (S.1b) — no public HTTP inspect; 404 = EXPECTED

- **No** public HTTP DeletionMarker inspect surface.
- Inspect/process remain **harness-only**.
- Desk HTTP 404 on any guessed inspect URL is **EXPECTED** (not PARTIAL product gap; not a bug to “fix” with an HTTP mount in S.1).

## 4) Node conversation list/create — 400

**Routes** (`node_conversation_http.go` `nodeConversationRoutes`):
- `POST /api/v1/runtime/node-conversations` → `createNodeConversation`
- `GET /api/v1/runtime/node-conversations` → `listNodeConversations`

**Create body required:** `id`, `projectId`, `branchId`, `targetObjectId` — all canonical UUIDs (`nodeDecode` + `personalID`). Missing/invalid → `NODE_CONVERSATION_REQUEST_INVALID` → **400**. Project must pass `access`.

**List query required:** `projectId` + `branchId` (canonical UUIDs). Optional: `targetObjectId`, `cursor`, `limit` (1–100), `q`, `archived`. Bad query → `NODE_CONVERSATION_PAGE_INVALID` → **400**.

**Minimal fixture** (from `node_conversation_test.go` / `runtime_archive_test.go`):

```http
POST /api/v1/runtime/node-conversations
Cookie: orafo_session=...
X-CSRF-Token: ...
{"id":"<uuid>","projectId":"<workspace project uuid>","branchId":"<branch uuid>","targetObjectId":"<node/object uuid>"}

GET /api/v1/runtime/node-conversations?projectId=<project uuid>&branchId=<branch uuid>
```

Then fork: `POST …/node-conversations/{id}/forks` (needs mig **162**). Delete: `DELETE …/{id}` with `{expectedRevision}` (needs mig **161**). Basic create/list does **not** require 161/162; delete/fork honesty does.

**33 retry:** pick real project/branch/targetObject UUIDs from the desk workspace; send all four create fields; list with both query params. Do not treat empty `{}` / missing query as server bug.

## Desk DB mig 159–162 verification (S.1b)

**Tracking:** custom `schema_migrations` table; `version` = **full filename** (not numeric prefix). Applied by `Store.Migrate` / `cmd/migrate` (see `backend/migrations/README.md`).

**Desk/runtime target discovered (not invented):**
- Container: `orafo-v1-postgres-1` → `127.0.0.1:55432`
- Database: `orafo` (from `backend/.env.local` `DATABASE_URL` host/port/db; live dual API `backend/.bin/live-dual/api.exe` on :8790)
- No PG on 55440 at verification time; dual-account desk uses compose.dev desk DB above.

**Query (docker exec, read-only):**
`SELECT version, checksum, applied_at FROM schema_migrations WHERE version LIKE '159_%' OR version LIKE '160_%' OR version LIKE '161_%' OR version LIKE '162_%' ORDER BY version;`

| File | Status | Evidence |
| --- | --- | --- |
| `159_personal_conversation_deletion_marker.sql` | **APPLIED** | row present; checksum `e8feec851ad9eca9d356beaef3d9d04bc255ece1ea17ab54d50764a88e7e09b8`; applied_at `2026-10-31 06:19:46.783861+00` (= **2026-10-31 14:19:46 Asia/Singapore**); table `personal_conversation_deletion_markers` exists |
| `160_personal_agent_preferences.sql` | **APPLIED** | row present; checksum `52f93e94fb50d867142da0e4061f5594db17eee4b54a1bee68dbb35be5b7997b`; applied_at `2026-10-31 06:19:46.807477+00` (= **14:19:46 Asia/Singapore**); table `personal_agent_preferences` exists |
| `161_node_conversation_deletion.sql` | **APPLIED** | row present; checksum `63fb2a0ca99169801731e18b3fd72cfc2fb4f4427e05a0d364e637e487669786`; applied_at `2026-10-31 06:19:46.831012+00` (= **14:19:46 Asia/Singapore**); columns `deleted`, `deletion_epoch`, `deleted_at` on `node_conversations` |
| `162_node_conversation_fork.sql` | **APPLIED** | row present; checksum `d7fd550dd84a843c7e905e883743e52f782f9f6cfa17b1c7bf56897ccca477c2`; applied_at `2026-10-31 06:19:46.851996+00` (= **14:19:46 Asia/Singapore**); columns `source_conversation_id`, `fork_through_turn_id`, `fork_through_seq`, `fork_source_digest`, `fork_request_id` on `node_conversations` |

**Verdict:** **APPLIED** (all four). Not **BLOCKED-mig**. O/Q delete/fork desk claims may proceed pending agent-33 live evidence (still no invent GREEN).

## What 33 should retry exactly

1. **Memory create:** `POST /api/v1/personal-agent/memories` with `{id,messageId,text}` canonical UUIDs + CSRF → expect 201; then cross-account refuse.
2. **Personal conv create (private):** `POST /api/v1/runtime/personal/conversations` with `{id,title?}` **no personaId** + CSRF → expect 201/200; log `error.code` if 403. Member+personaId = optional side track only.
3. **DeletionMarker:** skip HTTP inspect; HTTP 404 = **EXPECTED**; verify via DELETE honesty / harness tests only.
4. **Node fixture:** create with four UUIDs from a real project; list with `projectId`+`branchId`; then O/Q tombstone/fork — mig **161/162 APPLIED** on desk DB.
5. Re-confirm live tip ≥ `186214e9b` on `codex/personal-agent-audit-20261030`.

## Kane / admin product decisions (S.1b resolved)

1. Checklist default **private-only** (omit `personaId`); member+personaId = optional side track, not main dual-account table. **DECIDED.**
2. **No** public HTTP DeletionMarker inspect; harness-only; HTTP 404 = **EXPECTED**. **DECIDED.**
3. Desk DB mig **159–162**: verified **APPLIED** on `127.0.0.1:55432/orafo` (see evidence above). **DECIDED / APPLIED** — not BLOCKED-mig.

## Admin tip text (exact)

```
Batch S.1b admin: dual-account checklist default private-only (omit personaId; member+personaId = optional side track). DeletionMarker inspect stays harness-only — HTTP 404 EXPECTED (no public inspect). Desk DB 127.0.0.1:55432/orafo schema_migrations: 159–162 ALL APPLIED (159_personal_conversation_deletion_marker.sql, 160_personal_agent_preferences.sql, 161_node_conversation_deletion.sql, 162_node_conversation_fork.sql; applied 2026-10-31 14:19:46 Asia/Singapore). Not BLOCKED-mig. PR #18 unmerged. Tip = git log -1 after this docs commit.
```

## Commits / PR

- Docs commits on same branch (this Batch S.1b + Batch S amendment). Feat: none.
- **PR remains #18.** Tip SHA after push = report from `git log -1`.
- **Do not merge PR #18.**
- Leave untracked stray `backend/migrations/153_account_starred_skill_ids.sql` alone.

## Constraints honored

- No browser steal from 33; no SendToUser / no messaging other agents
- No fake DeletionMarker cron/full-chain; no mem-2 / conversation-history*
- No payment/G-04/Decision/GPU/image/Meter/harness creep beyond read
- No inventing GREEN; honest APPLIED evidence for mig 159–162 (not fake green)