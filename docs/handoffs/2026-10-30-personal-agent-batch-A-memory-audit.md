# Batch A — Personal-agent memory closed-loop audit

- Date: 2026-10-30 (Asia/Singapore, UTC+8)
- Scope: Batch A only (memory closed loop). No B/C/D/E. No push.
- Machine: DESKTOP-E66ZZ2F (`583d2104-269e-477d-9cd5-7954f6caa835`)

## Git

| Field | Value |
| --- | --- |
| Worktree | `C:\Users\qianye\Documents\ChatGPT\orafo\.local\personal-agent-20261030` |
| Branch | `codex/personal-agent-audit-20261030` |
| HEAD | `a02557c84` |
| Base | `origin/master` @ `e7865aad8` |
| Ahead | 8 commits (cherry-picked; not pushed) |

### Integrated from `fix/finish-deferred-20261030` @ `fc3f487fc` (items 154–156)

Cherry-picked cleanly onto the audit branch (do **not** reopen/redo 153–156; did **not** write on `fix/backend-module-defects-followup-*`):

| New SHA | Subject |
| --- | --- |
| `42ff43cb0` | docs(R-1021-16,R-1020-39): honest wiring status, legacy truncate report, somart icon feedback |
| `49664ce8f` | docs(harness): point legacy PersonalConversations at cursor Page API |
| `53bbceef8` | feat(R-1021-16): legacy forkConversationThrough + honest blockers |
| `dd0064a70` | feat(R-1021-16): personal conversation deletionEpoch write gate (+ mig 153) |
| `0c1fd936e` | chore(R-1021-16): renumber personal deletion mig 153 → **154** |
| `dd0e1f74d` | feat(R-1021-16): personal ConversationReadState PUT/GET (**mig 155**) |
| `460e076b7` | feat(R-1021-16): personal ConversationThread fork lineage + POST forks (**mig 156**) |
| `a02557c84` | feat(R-1021-16): client ConversationReadState hooks (deviceId + CAS) |

These are conversation deletion/read-state/fork wiring (154–156). Memory closed-loop code under audit is the pre-existing personal-agent path on master + these docs/wiring commits.

## Ephemeral isolation PG

- Container: `orafo-pa-audit-A-pg` (postgres:18.6-alpine)
- Bind: `127.0.0.1:55490` (not shared 55432 / not studio 8089)
- DSN: `ORAFO_TEST_DATABASE_URL=postgres://orafo:orafo_pa_audit_a@127.0.0.1:55490/orafo_pa_audit_a?sslmode=disable`
- Used only for this audit’s Go PG tests.

## Check results (Batch A four items)

### A1. `compilePersonal` / active memories actually enter the prompt

| Verdict | **隔离部分已验** · **主台未验** · design: memory *text* is tool-path, not auto-injected |
| --- | --- |

**Commands / exit**

```
# with ORAFO_TEST_DATABASE_URL → ephemeral :55490
go test ./internal/harness/ -count=1 -timeout 300s -p 1 -parallel 1 -v \
  -run "TestPersonalMemoryHistoryAndInFlightWithdrawal|TestPersonalRuntimeToolLoopOwnerControlAndReload|…"
# → PASS package, EXIT=0 (log: %TEMP%\pa-go-harness-pg-A.txt)
```

| Case | Result |
| --- | --- |
| `TestPersonalMemoryHistoryAndInFlightWithdrawal` | PASS (10.38s) |
| `TestPersonalRuntimeToolLoopOwnerControlAndReload` | PASS (11.62s) |
| Without DSN (earlier verbose) | same tests SKIP `real PostgreSQL required`; package still EXIT=0 |

**What the code does (file:line)**

- `backend/internal/harness/personal_runtime.go:14-22` — named bounds; recent-turn window is fallback; history via bounded read tools.
- `compilePersonal` fences active memories as `PersonalMemorySources` id→rev (binding / material loop in `personal_runtime.go` ~78 / `personal_repository.go` ~197,326).
- Profile instructions are compiled into a message; **memory body text is not auto-appended as a prompt message**.
- Live memory text is exposed through tool `personal_memory_search` (`personal_runtime.go` ~460-476): `PersonalAgentContext` → word-match ≤8, `trust: untrusted_personal_preferences`, gated by `UseMemories`.
- `data/personal_agent_memory.go:201-202,218-264` — `PersonalAgentContext` / `personalMemories(..., activeOnly)` only returns `status='active'` (and not `deleted`).

**Gaps**

| Gap | Label | file:line / note |
| --- | --- | --- |
| Memory text not auto-injected into prompt messages | by design, not a bug | `personal_runtime.go` tool path ~460-476; gap-matrix「模型实际读取记忆」半 |
| Real model actually called the tool and consumed returned text | **主台未验** / 真实模型未验 | unfinished §5; R-1020-35 explicitly does not claim model read quality |
| No vector/semantic recall | design takeaway | word-match ≤8 only |

**Fixes this batch:** none (closing the loop does not require auto-inject; documenting tool-path is the honest reading).

---

### A2. Natural-language remember → review → POST

| Verdict | **隔离单元已验** · **本轮未复跑 e2e/浏览器** · **主台未验** |
| --- | --- |

**Commands / exit**

```
npx vitest run lib/orafo/personal-memory-intent.test.ts lib/orafo/personal-memory-write-error.test.ts
# → Test Files 2 passed; Tests 24 passed; EXIT=0 (%TEMP%\pa-vitest-A2.txt)

npx vitest run … personal-agent-runtime.test.ts …
# → FAIL suite: Cannot find package 'zod' from member-tools.ts (EXIT=1)
#   → worktree web deps not installed; not treated as product RED
```

**Wiring (file:line)**

- `web/lib/orafo/personal-memory-intent.ts:1-20,37+` — `parsePersonalMemoryIntent` (记住/忘掉…) + `reviewedPersonalMemoryMutation`.
- `web/components/assistant/personal-memory-intent.tsx:7,15,38,77,88` — review card `aria-label="个人记忆审阅"` → mutation → POST/DELETE path.
- `web/components/assistant/xiaopai.tsx:32,148,231,466+` — `memoryReview` state + open path from NL.
- e2e present: `e2e/personal-memory.spec.ts`, `e2e/personal-memory-editor-owner.spec.ts` (fixture App, not shared desk).
- Historical R-1020-35 stage1/2 fixture UI claimed NL remember→review→CRUD PASS on isolated ports — **not re-executed this session**.

**Gaps**

| Gap | Label | file:line / note |
| --- | --- | --- |
| Shared main-desk NL→review→POST against live API | **主台未验** | unfinished-tasks §5; gap-matrix「自然语记住/更正可审阅」半 |
| `personal-agent-runtime.test.ts` blocked by missing `zod` | env | need `npm ci`/`npm install` in worktree `web/` before claiming runtime unit green |
| Browser e2e not re-run this session | 隔离夹具未本轮复跑 | e2e specs exist |

**Fixes this batch:** none (unit path green; main-desk gap is acceptance, not a missing intent parser).

---

### A3. After forget, subsequent Runs have NO old memory text

| Verdict | **隔离已验 (harness PG)** · **HTTP lifecycle this-session result unread** · **主台未验** |
| --- | --- |

**Commands / exit (confirmed)**

```
ORAFO_TEST_DATABASE_URL=…:55490…
go test ./internal/harness/ … -run "TestPersonalMemoryHistoryAndInFlightWithdrawal|TestPersonalContextPGHistoryPrefixUnicodeRolesAndWithdrawal|…"
# TestPersonalMemoryHistoryAndInFlightWithdrawal — PASS (10.38s)
# TestPersonalContextPGHistoryPrefixUnicodeRolesAndWithdrawal — PASS (10.53s)
# package EXIT=0
```

**What PASS proves (from `personal_runtime_test.go` ~245-335)**

- After forget: tainted assistant history that carried memory tool text is withdrawn; user turns preserved.
- In-flight / inherited `PersonalMemorySources` → `compilePersonal` errors with `PERSONAL_MEMORY_REVOKED` (not silently replayed).
- Stale PrepareAttempt with forgotten render is refused.

**HTTP source contract (`personal_memory_lifecycle_test.go:14-90`)**

- Reviewed create → correct → disable(inactive) → delete(deleted); `PersonalAgentContext` length follows active-only; same-workspace account B sees 0; DELETE by B → 404; forgotten text not in context; replay of forgotten receipt stays deleted/empty text; no runtime/billing rows.

**This session incomplete**

```
go test ./internal/httpapi/ -run "TestPersonalMemoryHTTPReviewedLifecycleAndAccountIsolation|TestPersonalAgentCommandHTTPLostACKForget"
go test ./internal/data/ -run "TestPersonalAgent|TestPersonalMemory"
# Shell 479084 started with DSN :55490 then DESKTOP-E66ZZ2F became unreachable;
# %TEMP%\pa-go-httpapi-A.txt / pa-go-data-A.txt results NOT read this session.

TestPostgresMemoryForgetPurgesCompilerAndSpool
# Without DSN: SKIP. With DSN re-run: not confirmed (spawn failed after disconnect).
```

**Gaps**

| Gap | Label | file:line / note |
| --- | --- | --- |
| Re-confirm HTTP lifecycle + data package with DSN this worktree | 隔离待复读 | `personal_memory_lifecycle_test.go:14`; shell 479084 unread |
| `TestPostgresMemoryForgetPurgesCompilerAndSpool` with DSN | 隔离待复跑 | `authoring_test.go:70` |
| Zero-fee main-desk: disable/forget then new Run, assert no old text | **主台未验** | unfinished §5; gap-matrix row |

**Fixes this batch:** none pending unread HTTP result; harness PG already green for revoke/withdrawal.

---

### A4. History backfill preferred over 12-turn short array

| Verdict | **隔离部分已验** · **主台未验** |
| --- | --- |

**Evidence**

- `personal_runtime.go:14-22`: `personalRecentTurnLimit = 12` is **fallback assembly**; comment: unbounded history via bounded read tools, never silently truncated.
- Tool `conversation_history_read` (loopPolicy v1) + history object / prefix tests.
- PASS: `TestPersonalContextPGHistoryPrefixUnicodeRolesAndWithdrawal`, `TestPersonalHistoryObjectPGTransitiveSourcesWithheldAndMeterFenced` (11.50s), `TestPersonalContextToolsAreReadOnlyAndKeepLegacyScope`.

**Gaps**

| Gap | Label | file:line / note |
| --- | --- | --- |
| Explicit “prefer backfill over short array” product assertion beyond tool+fallback design | 半 | design doc magic-number note (`LIMIT 12` called out in 2026-10-29 analysis) |
| Main-desk long-thread backfill UX | **主台未验** | mod-3 owns archive list/search/draft/export — not edited |

**Fixes this batch:** none (behavior matches documented fallback+tool design).

---

## Summary table

| Check | Isolation (this worktree) | Main desk |
| --- | --- | --- |
| A1 compilePersonal / memories in prompt | **隔离部分已验** (fence + tool path PASS; text not auto-inject by design) | **主台未验** |
| A2 NL remember → review → POST | **隔离单元已验** (24 vitest PASS); e2e/browser not re-run | **主台未验** |
| A3 forget → no old memory in later Runs | **隔离已验** (harness PG revoke/withdrawal PASS); HTTP/data unread mid-disconnect | **主台未验** |
| A4 history backfill vs 12-turn | **隔离部分已验** (fallback+history tool PG PASS) | **主台未验** |

## Commands cheat-sheet (exit codes recorded)

| Command | EXIT | Notes |
| --- | --- | --- |
| cherry-pick 8 commits from finish-deferred | 0 | HEAD `a02557c84` |
| `go test ./internal/harness/ …` no DSN (focused) | 0 | many PG SKIP |
| `go test ./internal/harness/ … -v` no DSN | 0 | SKIP ForgetPurges + PG memory tests |
| `go test ./internal/harness/ …` **with** `:55490` DSN (MemoryHistory, HistoryPrefix, HistoryObjectPG, RuntimeToolLoop, ContextTools, Admission) | **0** | all listed PASS |
| vitest intent + write-error | **0** | 24/24 |
| vitest + personal-agent-runtime | 1 | missing `zod` |
| httpapi + data with DSN | **unknown** | machine unreachable mid-run |

## Boundaries respected

- No push.
- No edits on mod-3 conversation-history / archive list/search/draft/export.
- No Meter/fees/auto-adopt; no payment; no shared migrate/8089; no cloud PC/Routines/connectors; no GPU/commercial-quality-as-done; did not ask Kane.
- No write on `fix/backend-module-defects-followup-*`.
- No Batch A product code fixes (gaps documented; isolation loop closed enough without auto-inject redesign).

## Blocker at report write time

DESKTOP-E66ZZ2F was **disconnected** after harness PG + vitest completed. Remaining: re-read/finish httpapi+data logs, optionally ForgetPurges with DSN, write this file to `C:\Users\qianye\AppData\Local\Temp\pa-audit-A.md`. Box copy also at store `pa/pa-audit-A.md` and `/workspace/pa-audit/pa-audit-A.md`.

## FINAL STATUS (executor)

- Batch A audit evidence drafted 2026-10-30 ~15:30 Asia/Singapore.
- Windows deliverable path `C:\Users\qianye\AppData\Local\Temp\pa-audit-A.md` **not written**: DESKTOP-E66ZZ2F disconnected after harness PG + vitest; httpapi/data shell 479084 results unread.
- Box copies for parent: `/workspace/pa-audit/pa-audit-A.md` and store `pa/pa-audit-A.md`.
- No code fixes applied; no push; Batch B–E not started.
- On reconnect: (1) copy this md to `%TEMP%\pa-audit-A.md`; (2) re-read/finish httpapi+data with DSN `:55490`; (3) optional `TestPostgresMemoryForgetPurgesCompilerAndSpool`.
