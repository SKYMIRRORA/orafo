# Batch I - DeletionMarker export revoke thin worker (Option B)

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo\.local\personal-agent-20261030`
- Branch: `codex/personal-agent-audit-20261030`
- Parent tip before I: `105950252` (Batch H)
- Feat SHA: `96217c360`
- **No push. No PR. No origin force.** Local commits only.
- Evidence: **隔离已验** (harness PG export-revoke worker + vitest honesty). **主台未验**. No five-tier fake upgrade.

## Choice: B over A

| Option | Decision | Why |
| --- | --- | --- |
| **A hard-scroll worker** | **Residual** | Product still soft-only tip (F/G/H). Auto hard sync would fight design; no personal-agent ownership for fake-hard advance. Soft-jump already ships. |
| **B export revoke** | **Shipped thin slice** | H left non-empty `affected_refs` pending with `exportRevoke=not_ready`. Clear personal-agent-owned one-path: export-kind-only marker worker. Outbox tombstone stays residual — do not claim full chain. |

## Shipped thin slice

1. **`ProcessPersonalDeletionMarkerExportRevokeOnce`** (harness): `FOR UPDATE SKIP LOCKED` claim of one `pending` marker whose non-empty `affected_refs` are **all** `kind=export` → `processing` → `done`; stamps `backup_expiry_status=export_refs_revoked` (marker-local revoke receipt; no external personal export store invented); receipt `exportRevoke=ran_refs`, `asyncCleanup=not_ready`, `outboxTombstone=not_ready`.
2. Outbox-kind / mixed refs are **not** claimed (SQL `NOT EXISTS` non-export filter) — honest residual for outbox tombstone.
3. Client honesty: `ran_refs` status + `exportRevokeRanRefsHonesty()`; `deletionMarkerClaimsFullChain` still false when outbox is `not_ready`.
4. DELETE HTTP note names both workers; envelope at DELETE time remains pending + residual `not_ready`.
5. **No new migration** (159 schema enough). Locked 157/158/159/160 untouched; next free ≥161 unused.

## Files

| Path | Change |
| --- | --- |
| `backend/internal/harness/personal_deletion.go` | `ProcessPersonalDeletionMarkerExportRevokeOnce` + receipt fields |
| `backend/internal/harness/personal_deletion_test.go` | export-only done + outbox/mixed skip tests |
| `backend/internal/harness/personal_http.go` | DELETE `deletionMarker.note` honesty |
| `web/lib/orafo/personal-deletion-marker.ts` | `ran_refs` + `exportRevokeRanRefsHonesty` |
| `web/lib/orafo/personal-deletion-marker.test.ts` | Batch I honesty cases |
| `docs/handoffs/2026-10-24-unfinished-tasks.md` | §5 light honesty A–I |
| `docs/handoffs/R-1021-16-product-wiring-status.md` | Batch I note |
| `docs/handoffs/2026-10-31-personal-agent-batch-I-export-revoke.md` | this handoff |

## Verification

| Check | Result | Label |
| --- | --- | --- |
| `go test ./internal/harness/ -run TestPersonalConversationDeletionGate\|TestPersonalDeletionMarkerAsync\|TestPersonalDeletionMarkerExportRevoke` | **PASS** | **隔离已验** (harness PG) |
| vitest `personal-deletion-marker.test.ts` | **PASS** (5) | **隔离已验** (unit) |
| Shared main desk / dual-account | not run | **主台未验** |
| Hard-scroll auto sync | not shipped | residual (chose B; A) |
| Outbox tombstone worker | not shipped | residual |
| Full DeletionMarker chain | not claimed | residual |

## Residuals after I

1. Hard-scroll auto sync worker (Option A; soft-only by design)
2. DeletionMarker **outbox tombstone** worker (export revoke thin slice done; outbox/mixed still pending)
3. DeletionMarker full chain / cron dispatch loop wiring
4. Node conversation delete/fork product paths
5. 主台 dual-account for A–I
6. mem-2 settings UI wiring to prefs (API ready since G)
7. Payment / image / Meter — out of scope

## Tip text for @orafo管理员

Batch I local only (no push): chose **B** DeletionMarker **export revoke** thin worker (`ProcessPersonalDeletionMarkerExportRevokeOnce`, export-kind `affected_refs` → `ran_refs`/`done` / `export_refs_revoked`); outbox tombstone still not_ready; hard-scroll auto sync stays residual (A). No new mig. Feat `96217c360` / docs tip = this handoff commit (`git log -1` / audit). **隔离已验**; **主台未验**. Ask before any push.
