# Batch J - DeletionMarker outbox tombstone thin worker (Option B)

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo\.local\personal-agent-20261030`
- Branch: `codex/personal-agent-audit-20261030`
- Parent tip before J: `24d6038d8` (Batch I)
- Feat SHA: `6814b6a57`
- **No push. No PR. No origin force.** Local commits only.
- Evidence: **隔离已验** (harness PG outbox-tombstone worker + vitest honesty). **主台未验**. No five-tier fake upgrade.

## Choice: B over A

| Option | Decision | Why |
| --- | --- | --- |
| **A hard-scroll worker** | **Residual** | Product still soft-only tip (F/G/H/I). Auto hard sync would fight design; no personal-agent ownership for fake-hard advance. Soft-jump already ships. |
| **B outbox tombstone** | **Shipped thin slice** | I left outbox/mixed `affected_refs` pending with `outboxTombstone=not_ready`. Clear personal-agent-owned one-path: outbox-kind-only marker worker. Mixed/cron full chain stays residual — do not claim full chain. |

## Shipped thin slice

1. **`ProcessPersonalDeletionMarkerOutboxTombstoneOnce`** (harness): `FOR UPDATE SKIP LOCKED` claim of one `pending` marker whose non-empty `affected_refs` are **all** `kind=outbox` → `processing` → `done`; stamps `backup_expiry_status=outbox_refs_tombstoned` (marker-local tombstone receipt; no personal outbox store invented; no fake hard delete); receipt `outboxTombstone=ran_refs`, `asyncCleanup=not_ready`, `exportRevoke=not_ready`.
2. Export-kind / mixed refs are **not** claimed (SQL `NOT EXISTS` non-outbox filter) — honest residual for mixed / other workers.
3. Client honesty: `ran_refs` status for outbox + `outboxTombstoneRanRefsHonesty()`; `deletionMarkerClaimsFullChain` still false when async/export are `not_ready`.
4. DELETE HTTP note names all three workers; envelope at DELETE time remains pending + residual `not_ready`.
5. **No new migration** (159 schema enough). Locked 157/158/159/160 untouched; next free ≥161 unused.

## Files

| Path | Change |
| --- | --- |
| `backend/internal/harness/personal_deletion.go` | `ProcessPersonalDeletionMarkerOutboxTombstoneOnce` + receipt fields |
| `backend/internal/harness/personal_deletion_test.go` | outbox-only done + export/mixed skip tests |
| `backend/internal/harness/personal_http.go` | DELETE `deletionMarker.note` honesty |
| `web/lib/orafo/personal-deletion-marker.ts` | outbox `ran_refs` + `outboxTombstoneRanRefsHonesty` |
| `web/lib/orafo/personal-deletion-marker.test.ts` | Batch J honesty cases |
| `docs/handoffs/2026-10-24-unfinished-tasks.md` | §5 light honesty A–J |
| `docs/handoffs/R-1021-16-product-wiring-status.md` | Batch J note |
| `docs/handoffs/2026-10-31-personal-agent-batch-J-outbox-tombstone.md` | this handoff |

## Verification

| Check | Result | Label |
| --- | --- | --- |
| `go test ./internal/harness/ -run TestPersonalConversationDeletionGate\|TestPersonalDeletionMarkerAsync\|TestPersonalDeletionMarkerExportRevoke\|TestPersonalDeletionMarkerOutboxTombstone` | **PASS** | **隔离已验** (harness PG) |
| vitest `personal-deletion-marker.test.ts` | **PASS** (6) | **隔离已验** (unit) |
| Shared main desk / dual-account | not run | **主台未验** |
| Hard-scroll auto sync | not shipped | residual (chose B; A) |
| Mixed-kind / cron full chain | not shipped | residual |
| Full DeletionMarker chain | not claimed | residual |

## Residuals after J

1. Hard-scroll auto sync worker (Option A; soft-only by design)
2. DeletionMarker **mixed-kind** path / cron dispatch loop wiring (H+I+J kind-only workers do not claim mixed or full chain)
3. Node conversation delete/fork product paths
4. 主台 dual-account for A–J
5. mem-2 settings UI wiring to prefs (API ready since G)
6. Payment / image / Meter — out of scope

## Tip text for @orafo管理员

Batch J local only (no push): chose **B** DeletionMarker **outbox tombstone** thin worker (`ProcessPersonalDeletionMarkerOutboxTombstoneOnce`, outbox-kind `affected_refs` → `ran_refs`/`done` / `outbox_refs_tombstoned`); mixed/cron full chain still not claimed; hard-scroll auto sync stays residual (A). No new mig. Feat `6814b6a57` / docs tip = this handoff commit (`git log -1` / audit). **隔离已验**; **主台未验**. Ask before any push.
