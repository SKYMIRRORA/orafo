# Batch S — dual-account desk checklist + push unlock

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo\.local\personal-agent-20261030`
- Branch: `codex/personal-agent-audit-20261030`
- Parent tip before S: `877492bc3` (Batch R parked)
- **Docs + local harness only this batch.** No feat. No new migration.
- Admin unlock (via @orafo管理员): (1) 主台 dual-account 联调 NOW; (2) push mig 159–162 + Series K–Q local tips; coordinate merge train; **no fake green**.
- Agent **33** owns live DESKTOP dual-account浏览器验收 (隔离/遗忘/history/scroll/fork/tombstone). **This Batch S does NOT fight for the same browser session.** Live verdict = WAITING-33-live until 33 returns.
- Evidence posture: isolation local harness re-verified this batch where runnable; dual-account desk = in progress with 33; **no** DeletionMarker cron/full-chain claim; **no** inventing dual-account GREEN.

## Scope

| In | Out |
| --- | --- |
| Checklist of shipped thin slices for 主台 dual-account verify | Fighting agent 33 for browser |
| Local `go test` / vitest we can run without stealing desk | Fake-upgrade DeletionMarker cron / async full-chain |
| Light §5 + R-1021-16 unlock note | mem-2 UI / conversation-history* (mod-3) |
| Push + PR of series (Goal B) | Payment / G-04 / Decision / GPU / image / Meter / deepseek-harness |
| Honest PASS / FAIL / WAITING-33-live / BLOCKED | Claiming desk GREEN without 33 evidence |

## Dual-account acceptance checklist (主台)

Status legend: **PASS** = this Batch S verified locally (isolation harness/unit). **WAITING-33-live** = desk dual-account owned by agent 33. **BLOCKED** = env/DB/tool missing for local re-run. **FAIL** = local command failed. Never upgrade WAITING-33-live → PASS without 33 return.

**Admin S.1b defaults:** checklist conversation rows are **private-only** (omit `personaId`). Member+`personaId` is an optional side track, not the main dual-account table. DeletionMarker HTTP inspect does not exist — **404 = EXPECTED** (harness-only). Desk mig 159–162 = **APPLIED** on `127.0.0.1:55432/orafo` (see S.1b); not BLOCKED-mig.

| # | Thin slice | Batches | Expected honesty / API outcomes | Local (Batch S) | Desk dual-account |
| --- | --- | --- | --- | --- | --- |
| 1 | Account isolation (cross-account refuse) | A–B | Other account cannot read/write personal threads; HTTP 403/404 boundary | PASS (prior A–B + httpapi suite green this batch) | WAITING-33-live |
| 2 | Forget / DeletionMarker workers H–J + mixed M honesty | F–J, M | DELETE writes pending marker (159); empty → `ran_empty`; export-kind → `ran_refs`/`export_refs_revoked`; outbox-kind → `ran_refs`/`outbox_refs_tombstoned`; mixed → `partial`/`refused`/`error`/`empty` stay pending; **full-chain/cron = not claimed** | PASS (harness deletion/process/inspect filters exit 0) | WAITING-33-live |
| 3 | History / read-state | R16 + F | GET/PUT `/personal/conversations/{id}/read-state`; CAS + deviceId; tip soft/restore paths | PASS (runtime vitest + prior harness) | WAITING-33-live |
| 4 | Hard-scroll K–N + continuous P | K–N, P | when-present tip-ahead; relativeOffset restore; unconditional open-path umbrella `data-unconditional-*`; same-seq PUT honesty empty/skipped/applied/conflict/error; **not** cross-device GREEN | PASS (vitest `personal-hard-scroll` + runtime) | WAITING-33-live |
| 5 | Node tombstone O | O | mig 161; DELETE honesty `syncTombstone=applied`; DeletionMarker/cron/fullChain=`not_ready`; list/GET refuse deleted | PASS (harness `TestNodeConversationDeletion*` in filter) | WAITING-33-live |
| 6 | Node fork Q | Q | mig 162; POST forks honesty `syncFork=applied|empty|error|refuse`; DeletionMarker/cron/fullChain=`not_ready`; `data-node-fork=thin-prefix` | PASS (harness fork + vitest `personal-node-boundary`) | WAITING-33-live |
| 7 | Prefs G | G | mig 160; GET/PUT `/api/v1/personal-agent/preferences` (`personalMemoryEnabled`); mem-2 UI **out of scope** | PASS (httpapi preferences filter + vitest `personal-memory-prefs`) | WAITING-33-live |
| 8 | Delete/fork UI C | C | Workspace delete confirm → DELETE CAS; completed-turn fork CTA → POST forks; member mode hidden | PASS (vitest member/node/runtime; UI desk still 33) | WAITING-33-live |
| 9 | Member boundary D | D | `personal-member-boundary` fence; personal private writes refused under member | PASS (vitest `personal-member-boundary`) | WAITING-33-live |

**Explicit:** live dual-account browser verdict is owned by **agent 33**. This doc records checklist + local harness only until 33 returns. Do **not** invent dual-account GREEN.

## Local harness evidence (Batch S, 2026-10-31 Asia/Singapore)

Commands run on DESKTOP-E66ZZ2F worktree only (no browser session stolen from 33):

| Command | Exit | Notes |
| --- | --- | --- |
| `go test ./internal/harness/ -count=1 -timeout 120s -run "TestPersonalDeletion\|TestPersonalFork\|TestNodeConversationDeletion\|TestNodeConversationFork\|TestNodeForkHonesty\|TestInspectPersonalDeletion\|TestProcessPersonalDeletion"` | **0** | `ok orafo/internal/harness 0.489s` |
| `go test ./internal/httpapi/ -count=1 -timeout 120s -run "TestPersonalAgentPreferences\|TestPersonalAgent"` | **0** | `ok orafo/internal/httpapi 0.994s` |
| `npx vitest run lib/orafo/personal-deletion-marker.test.ts lib/orafo/personal-hard-scroll.test.ts lib/orafo/personal-member-boundary.test.ts lib/orafo/personal-memory-prefs.test.ts lib/orafo/personal-node-boundary.test.ts lib/orafo/personal-agent-runtime.test.ts` | **0** | 6 files / **131** tests passed |

Label for the above: **隔离已验** (local re-run). Desk dual-account remains **WAITING-33-live** / **主台未验**.

If a future agent lacks PG/test env: mark those rows **BLOCKED** with reason — do not claim PASS from prior batches alone without re-run when env is available.

## Mig inventory (must be present for push)

| File | Present locally before push |
| --- | --- |
| `backend/migrations/159_personal_conversation_deletion_marker.sql` | yes |
| `backend/migrations/160_personal_agent_preferences.sql` | yes |
| `backend/migrations/161_node_conversation_deletion.sql` | yes |
| `backend/migrations/162_node_conversation_fork.sql` | yes |

## Push / PR unlock (Goal B)

- Admin authorized push of mig 159–162 + Series K–Q tips; merge-train careful (prefer rebase onto `origin/master`; no force onto master; no fake CI green).
- Dual-account desk = **in progress with agent 33** (not GREEN).
- Forbidden claims in PR body: DeletionMarker cron/async full-chain complete; mem-2 UI; conversation-history* edits; payment/G-04/Decision/GPU/image/Meter; dual-account PASS without 33.

## Files this batch

| Path | Change |
| --- | --- |
| `docs/handoffs/2026-10-31-personal-agent-batch-S-dual-account-desk.md` | this handoff |
| `docs/handoffs/2026-10-24-unfinished-tasks.md` | §5 Batch S note (push unlocked; dual-account with 33) |
| `docs/handoffs/R-1021-16-product-wiring-status.md` | Batch S note |

## Tip text for @orafo管理员 / agent 33

Batch S: dual-account **desk checklist** + local harness re-PASS (go harness/httpapi exit 0; vitest 131 PASS). Live dual-account verdict = **WAITING-33-live** (agent 33). Push unlocked for mig 159–162 + K–Q series. **No** DeletionMarker cron/full-chain claim. **No** fake dual-account GREEN. Docs tip = `git log -1` after this commit; branch tip after push = report SHA.

## Constraints honored

- No fight for agent 33 browser
- No fake DeletionMarker cron/full-chain
- No mem-2 UI / conversation-history*
- No payment/G-04/Decision/GPU/image/Meter
- No inventing dual-account GREEN
- Honest PASS / WAITING-33-live only

## Batch S.1 — agent-33 desk blocker findings (2026-10-31 Asia/Singapore)

Investigation tip: `f47058813`. Full write-up: [Batch S.1 desk blockers](2026-10-31-personal-agent-batch-S1-desk-blockers.md). **No invent GREEN.** PR still **#18**.

| Blocker | 33 | Root cause (file:symbol) | Correct call | Thin fix? |
| --- | --- | --- | --- | --- |
| memories POST 400 `invalid_argument` | BLOCKED | `personalDecode` requires `id,messageId,text`; `CreatePersonalMemory` + `personalAgentID`/`personalAgentText` (`personal_agent_memory.go` / `data/personal_agent_memory.go`) | `POST /api/v1/personal-agent/memories` + CSRF + `{"id":"<uuid>","messageId":"<uuid>","text":"…≤500"}` | Docs only — client contract |
| personal conv create 403 `NO_PERMISSION` | BLOCKED | Sole `NO_PERMISSION` = `SetDramaDeveloperAuthorize` (`cmd/api/runtime.go`); create invokes only if `personaId!=""` (`personal_http.go` POST `/personal/conversations`). Private owner/editor write uses `AUTH_REVOKED` otherwise | `POST /api/v1/runtime/personal/conversations` body `{"id":"<uuid>","title":"…"}` **omit personaId**; cookie + `X-CSRF-Token` | None — not a private-create regression |
| deletion-marker inspect 404 | PARTIAL | `InspectPersonalDeletionMarkerMixedKindOnce` harness-only (`personal_deletion.go`); **no HTTP route** | Do not HTTP-inspect; use DELETE honesty note + `go test` harness inspect/process | None — 404 expected |
| node list/create 400 | WAITING | Create requires `id,projectId,branchId,targetObjectId`; list requires `?projectId=&branchId=` (`node_conversation_http.go`) | Four-UUID create body; list query both IDs from real project | Docs only — fixture contract |

### Correct path / body cheat-sheet for 33 retry

```text
POST /api/v1/personal-agent/memories
  Cookie + X-CSRF-Token
  {"id":"<uuid>","messageId":"<uuid>","text":"自然光与克制对白"}  → 201

POST /api/v1/runtime/personal/conversations
  Cookie + X-CSRF-Token
  {"id":"<uuid>","title":"创作讨论"}   # NO personaId for private
  → 201/200; if 403 read error.code (NO_PERMISSION ⇒ personaId/Developer; AUTH_REVOKED ⇒ role)

DeletionMarker inspect HTTP: DOES NOT EXIST on this tip (harness-only).

POST /api/v1/runtime/node-conversations
  {"id":"<uuid>","projectId":"<uuid>","branchId":"<uuid>","targetObjectId":"<uuid>"}
GET  /api/v1/runtime/node-conversations?projectId=<uuid>&branchId=<uuid>
```

### Kane/admin decisions (S.1b resolved)

1. Checklist default **private-only** (omit `personaId`); member+personaId = optional side track, not main dual-account table.
2. **No** public HTTP DeletionMarker inspect; harness-only; HTTP 404 = **EXPECTED**.
3. Desk DB mig **159–162**: **APPLIED** on desk/runtime `127.0.0.1:55432/orafo` (`schema_migrations` full filenames; verified 2026-10-31 Asia/Singapore). Not **BLOCKED-mig**. Evidence in [Batch S.1 desk blockers](2026-10-31-personal-agent-batch-S1-desk-blockers.md).

### Admin tip text (exact)

```
Batch S.1b admin: dual-account checklist default private-only (omit personaId; member+personaId = optional side track). DeletionMarker inspect stays harness-only — HTTP 404 EXPECTED (no public inspect). Desk DB 127.0.0.1:55432/orafo schema_migrations: 159–162 ALL APPLIED (159_personal_conversation_deletion_marker.sql, 160_personal_agent_preferences.sql, 161_node_conversation_deletion.sql, 162_node_conversation_fork.sql; applied 2026-10-31 14:19:46 Asia/Singapore). Not BLOCKED-mig. PR #18 unmerged. Tip = git log -1 after this docs commit.
```

### S.1 / S.1b commits

Docs-only on this branch; feat none; **do not merge #18**. Leave untracked `backend/migrations/153_account_starred_skill_ids.sql` alone. Tip after push = `git log -1`.


## Rebase onto gitea/master (2026-10-31 Asia/Singapore)

- Rebased codex/personal-agent-audit-20261030 onto **gitea/master** `688d62f6e` (design/libtv-frontend-standard `--ds-*` merge). Conflicts: **none** (clean replay of 43 commits).
- S.1b inspect EXPECTED retained (DeletionMarker HTTP 404 = EXPECTED / harness-only).
- **No merge yet** (PR #18 unmerged; did not push `origin/master`).
- Pre-rebase tip: `bfd96d669`; post-rebase tip = `git log -1` after this note commit.

## Rebase onto 3ac333837 (+rag-1) (2026-10-31 Asia/Singapore)

- Rebased onto **gitea/master** `3ac333837` (rag1/track-a-retrieve landed). Conflicts: **none** (clean replay of 44 commits). S.1b inspect **EXPECTED** retained. **No merge** (#18 unmerged; no `origin/master` push). Pre-rebase tip: `25841c44d`.

## Rebase onto b27572511 (+rag-2) (2026-10-31 Asia/Singapore)

- Rebased onto **gitea/master** `b27572511` (+rag-2 / rag2 Track B UI merge). Conflicts: **none** (clean replay of 45 commits). S.1b inspect **EXPECTED** retained. **No merge** (#18 unmerged; no `origin/master` push). Pre-rebase tip: `06229eda7`.

## Rebase onto a14a73254 (+mod-1) (2026-10-31 Asia/Singapore)

- Rebased onto **gitea/master** `a14a73254` (+mod-1 / AdminTask158 creative-admin merge). Conflicts: **none** (clean replay of 46 commits). S.1b / 2b inspect **EXPECTED** retained. **No merge** (#18 unmerged; no `origin/master` push). Pre-rebase tip: `c1f8d25c4`. Note: o11 may advance master again.
