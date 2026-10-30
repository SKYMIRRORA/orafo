# Batch H — DeletionMarker async cleanup thin worker (Option B)

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo\.local\personal-agent-20261030`
- Branch: `codex/personal-agent-audit-20261030`
- Parent tip before H: `147ec20cf` (Batch G)
- Feat SHA: `fede8413c`
- **No push. No PR. No origin force.** Local commits only.
- Evidence: **隔离已验** (harness PG async worker + vitest honesty). **主台未验**. No five-tier fake upgrade.

## Choice: B over A

| Option | Decision | Why |
| --- | --- | --- |
| **A hard-scroll worker** | **Residual** | Product still「提示非硬同步」/ soft-only tip (F/G). Auto hard sync would fight design; no clear personal-agent ownership for a fake-hard advance. |
| **B DeletionMarker async** | **Shipped thin slice** | Mig 159 pending + honesty stubs already owned by personal-agent. Clear one-path advance: empty `affected_refs` async cleanup worker with isolation tests. Export revoke / outbox stay residual — do not claim full chain. |

## Shipped thin slice

1. **`ProcessPersonalDeletionMarkerOnce`** (harness): `FOR UPDATE SKIP LOCKED` claim of one `pending` marker with empty `affected_refs` → `processing` → `done`; receipt `asyncCleanup=ran_empty`, `exportRevoke=not_ready`, `outboxTombstone=not_ready`.
2. Non-empty `affected_refs` rows are **not** claimed (left pending) — honest residual for export/outbox.
3. Client honesty: `ran_empty` status + `asyncCleanupRanEmptyHonesty()`; `deletionMarkerClaimsFullChain` still false when export/outbox are `not_ready`.
4. DELETE HTTP note clarifies worker is separate; envelope at DELETE time remains pending + residual `not_ready`.
5. **No new migration** (159 schema enough). Locked 157/158/159/160 untouched; next free ≥161 unused.

## Files

| Path | Change |
| --- | --- |
| `backend/internal/harness/personal_deletion.go` | `ProcessPersonalDeletionMarkerOnce` + async result type |
| `backend/internal/harness/personal_deletion_test.go` | empty-refs done + non-empty skip tests |
| `backend/internal/harness/personal_http.go` | DELETE `deletionMarker.note` honesty |
| `web/lib/orafo/personal-deletion-marker.ts` | `ran_empty` + `asyncCleanupRanEmptyHonesty` |
| `web/lib/orafo/personal-deletion-marker.test.ts` | Batch H honesty cases |
| `docs/handoffs/2026-10-24-unfinished-tasks.md` | §5 light honesty A–H |
| `docs/handoffs/R-1021-16-product-wiring-status.md` | Batch H note |
| `docs/handoffs/2026-10-31-personal-agent-batch-H-deletion-marker-async.md` | this handoff |

## Verification

| Check | Result | Label |
| --- | --- | --- |
| `go test ./internal/harness/ -run TestPersonalConversationDeletionGate\|TestPersonalDeletionMarkerAsync` | **PASS** | **隔离已验** (harness PG) |
| vitest `personal-deletion-marker.test.ts` | **PASS** (4) | **隔离已验** (unit) |
| Shared main desk / dual-account | not run | **主台未验** |
| Hard-scroll auto sync | not shipped | residual (chose B) |
| Export revoke / outbox tombstone workers | not shipped | residual |
| Full DeletionMarker chain | not claimed | residual |

## Residuals after H

1. Hard-scroll auto sync worker (Option A; soft-only by design)
2. DeletionMarker **export revoke** / **outbox tombstone** workers
3. DeletionMarker full chain / cron dispatch loop wiring
4. Node conversation delete/fork product paths
5. 主台 dual-account for A–H
6. mem-2 settings UI wiring to prefs (API ready since G)
7. Payment / image / Meter — out of scope

## Tip text for @orafo管理员

Batch H local only (no push): chose **B** DeletionMarker async cleanup thin worker (`ProcessPersonalDeletionMarkerOnce`, empty `affected_refs` → `ran_empty`/`done`); export/outbox still not_ready; hard-scroll auto sync stays residual (A). No new mig. Feat `fede8413c` / docs tip = this handoff commit (`git log -1` / audit). **隔离已验**; **主台未验**. Ask before any push.
