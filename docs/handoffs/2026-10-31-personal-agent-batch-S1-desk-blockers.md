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
| 2b | deletion-marker inspect path 404 | PARTIAL | Inspect is **harness-only** (`InspectPersonalDeletionMarkerMixedKindOnce`); **no HTTP mount** | No — 404 expected for any HTTP inspect URL |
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

**Kane/admin decision:** whether dual-account desk 1c/2a/3/5a should assert **private** personal conversations only, or also member (`personaId`) which product-gates on Developer.

## 3) DeletionMarker inspect — 404

**Symbol:** `Repository.InspectPersonalDeletionMarkerMixedKindOnce` (`personal_deletion.go`) — harness/PG honesty only.  
**Workers:** `ProcessPersonalDeletionMarkerOnce` / `…ExportRevokeOnce` / `…OutboxTombstoneOnce` — also harness-only.  
**HTTP:** none registered under `/api/v1/runtime` or elsewhere. DELETE personal conversation response **note** names these helpers; it does not expose an inspect URL.

Batch M/H/I/J handoffs already say harness inspect/process — **not** an HTTP path. Any desk GET/POST to a guessed `/…/deletion-marker…` URL → **404 expected**.

**Correct verify for 33:** do **not** HTTP-inspect. Use (a) personal DELETE honesty envelope + pending marker row, and/or (b) isolation `go test ./internal/harness/ -run TestInspectPersonalDeletion|TestProcessPersonalDeletion`. Full-chain/cron remains **not claimed**.

**Thin fix:** none (mounting HTTP inspect would be new product surface; forbidden fake chain).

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

## What 33 should retry exactly

1. **Memory create:** `POST /api/v1/personal-agent/memories` with `{id,messageId,text}` canonical UUIDs + CSRF → expect 201; then cross-account refuse.
2. **Personal conv create (private):** `POST /api/v1/runtime/personal/conversations` with `{id,title?}` **no personaId** + CSRF → expect 201/200; log `error.code` if 403.
3. **DeletionMarker:** skip HTTP inspect; verify via DELETE honesty / harness tests only; keep PARTIAL on inspect-HTTP (honest).
4. **Node fixture:** create with four UUIDs from a real project; list with `projectId`+`branchId`; then O/Q tombstone/fork if mig 161/162 applied on desk DB.
5. Re-confirm live tip ≥ `f47058813` (33 notes mentioned `67fb19df2` — notes only; audit tip is this series).

## Kane / admin product decisions

1. Dual-account checklist: **private-only** vs **member personaId** (Developer-gated) for conversation create.
2. Whether to ever expose DeletionMarker inspect/process over HTTP (currently harness-only by design; **no** S.1 mount).
3. Desk DB: confirm mig **159–162** applied before claiming O/Q delete/fork desk rows.

## Commits / PR

- Docs commits on same branch (this Batch S.1 + Batch S amendment). Feat: none.
- **PR remains #18.** Tip SHA after push = report from `git log -1`.
- **Do not merge PR #18.**

## Constraints honored

- No browser steal from 33; no SendToUser / no messaging other agents
- No fake DeletionMarker cron/full-chain; no mem-2 / conversation-history*
- No payment/G-04/Decision/GPU/image/Meter/harness creep beyond read
- No inventing GREEN; honest BLOCKED/PARTIAL/WAITING causes only
