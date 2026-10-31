# 2026-10-31b live-reverify dual-account S.1 / S.1b retest (private-only)

## Meta

| Field | Value |
| --- | --- |
| Batch | S.1b desk retest vs personal-agent tip (contract-aligned) |
| Agent | live-reverify / executor |
| Product tip under test | `bfd96d669f99616f9faeea49ef95cab0307bb331` (Batch S.1b docs; prior blockers were probe mistakes on `f47058813`) |
| Product WT / branch | `C:\Users\qianye\Documents\ChatGPT\orafo\.local\personal-agent-20261030` / `codex/personal-agent-audit-20261030` |
| Notes WT / branch | `C:\Users\qianye\Documents\ChatGPT\orafo\.local\live-reverify-5b28-20261030` / `fix/live-reverify-w06-e09-e16-5b28-20261030` |
| Prior notes tip | `67fb19df2` |
| machineId | `583d2104-269e-477d-9cd5-7954f6caa835` (DESKTOP-E66ZZ2F) |
| Stack | API `:8790` from PA `backend\.bin\live-dual\api.exe`; postgres `orafo-v1-postgres-1` `127.0.0.1:55432/orafo`; **mig 159–162 APPLIED** (2026-10-31 14:19:46 Asia/Singapore); Vite still live-reverify WT (scroll left WAITING) |
| Accounts | A = ORAFO 本地工作室 (owner); B = R09普通用户验收_20261023 (owner) — private-only main table (no personaId / member side-track) |
| Evidence JSON | `docs/handoffs/2026-10-31b-live-reverify-dual-account-S1-results.json` (+ synced `2026-10-31-live-reverify-dual-account-results.json`) |
| Probe | `.local/live-verify-20261030/dual-account-s1b-probe.mjs` |
| Product / PR #18 merge | **NO** |

## Contract applied (vs prior BLOCKEDs)

1. Memory create: `{id,messageId,text}` canonical UUIDs → **201** (prior used `content` → 400).
2. Personal conv create: `{id,title}` **omit personaId** → **201** (prior `personaId:"personal"` → 403 NO_PERMISSION Developer gate).
3. DeletionMarker inspect-HTTP: **404 EXPECTED** (harness-only) → PARTIAL, not FAIL.
4. Node create/list: real desk `projectId`+`branchId`+`targetObjectId` (+ `id`) → create **201**; list with both query params.
5. Main verdict table = **private-only**. Member+personaId not mixed in.
6. Mig 159–162 applied → no BLOCKED-mig; O/Q node tombstone/fork exercised.

## Dual-account verdict table (private-only)

| id | status | evidence (one line) |
| --- | --- | --- |
| 0-preflight | **PASS** | health 200 + login A/B 200 owner sessions; mig 159-162 APPLIED; tip bfd96d669 |
| 1a-isolation-memory | **PASS** | POST memories `{id,messageId,text}` → 201; aHasOwn=true leakToB=false |
| 1a-isolation-cross-write | **PASS** | B DELETE A mem (messageId+expectedRevision) → 404 `not_found`; leakToB=false |
| 1b-prefs-cas-isolation | **PASS** | PUT prefs A off + stale CAS → 409; B unaffected (no regression) |
| 1c-isolation-conversation-cross-get | **PASS** | POST private `{id,title}` no personaId → 201; getB → 404 |
| 2a-forget-personal-delete | **PASS** | DELETE conv → 200 honesty present; getAfter 404; zombie=false (cron/full-chain NOT claimed) |
| 2b-deletion-marker-inspect | **PARTIAL** | inspect-HTTP → 404 **EXPECTED** (harness-only; not a regression FAIL) |
| 3-history-read-state | **PASS** | createConv2 201; PUT read-state deviceId=UUID expectedRevision=0 → 200; getB/putB → 404 |
| 5a-personal-fork | **PASS** | forkA 400 `PERSONAL_FORK_TURN_NOT_FOUND` (empty-turn honesty); forkB 404 isolation |
| 5b-node-fork | **PASS** | createNode 201 (real fixture); forkA 400 `NODE_FORK_TURN_NOT_FOUND`; forkB 404 |
| 6-node-tombstone | **PASS** | DELETE node conv → 200 honesty; mig 161 applied (cron/full-chain NOT claimed) |
| 4-scroll-K-N-P | **WAITING** | Vite still on live-reverify WT not PA tip UI; scroll desk not exercised |

### Counts

**PASS 10 · PARTIAL 1 · WAITING 1 · BLOCKED 0 · FAIL 0**

## Remaining blockers / follow-ups

1. **4-scroll-K-N-P WAITING** — retarget Vite to PA tip UI (≥ `186214e9b` / `bfd96d669`) then desk DOM honesty for K/L/N/P.
2. **2b PARTIAL (EXPECTED)** — no HTTP inspect by design; harness-only. Do **not** claim cron/full-chain GREEN.
3. **Member+personaId** — optional side-track only; requires Developer session; not in main table.
4. **PR #18** — still **no merge** (admin/product).

## Honesty / bans honored

- No invent GREEN; prior BLOCKEDs were probe contract mistakes, not product regressions on private path
- No DeletionMarker cron / full-chain upgrade
- No payment/G-04/Decision/GPU/harness fake GREEN
- No product merge; **no PR #18 merge**
- Notes tip only on live-reverify branch

## Tip text for admin

Agent dual-account S.1b retest vs tip `bfd96d669` / PR #18: **PASS 10** (preflight, memory+cross-write, prefs, private conv+cross-get, DELETE honesty, read-state, personal fork, node fork, node tombstone); **PARTIAL 1** (inspect-HTTP 404 EXPECTED); **WAITING 1** (scroll Vite WT). Prior 400/403 were probe body mistakes (`content` vs `text`; `personaId` on private create). Mig 159–162 applied. Notes tip on live-reverify branch. **PR #18 no merge.**
