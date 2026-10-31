# Batch M — DeletionMarker mixed-kind honesty thin slice

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo\.local\personal-agent-20261030`
- Branch: `codex/personal-agent-audit-20261030`
- Parent tip before M: `dfa15c925` (Batch L docs)
- Feat SHA: `70de144c7`
- Docs tip: this handoff commit (`git log -1` / audit)
- **No push. No PR. No origin force.** Local commits only.
- Evidence: **隔离已验** (harness PG mixed inspect + vitest honesty). **主台未验** / dual-account **WAITING**. No five-tier fake upgrade.

## Choice

| Option | Decision | Why |
| --- | --- | --- |
| **Mixed-kind honesty surface** | **Shipped thin slice** | L residual Option B; H+I+J kind-only leave mixed pending silently — need visible empty/error/partial/refused/not_ready without fake full-chain/cron. |
| Fake mixed worker → done | **Refused** | Would pretend completeness; brief forbids full-chain / cron / 完整删除链. |
| Bypass: unconditional hard sync / continuous scroll-persist / node hard delete | **Residual (next batch)** | Out of M focus; documented below. |

## Shipped thin slice

1. **Client** `web/lib/orafo/personal-deletion-marker.ts`: `classifyAffectedRefs`, `honestyForAffectedRefs`, `mixedKindHonesty`, `unknownKindHonesty`; residual status adds `partial`; `deletionMarkerClaimsFullChain` requires `ran_empty`/`ran_refs` on all three paths (partial/refused/error/empty do not count).
2. **Harness** `backend/internal/harness/personal_deletion.go`: `ClassifyPersonalAffectedRefs`, `HonestyFromPersonalAffectedRefs`, `InspectPersonalDeletionMarkerMixedKindOnce` — finds pending mixed/unknown markers, returns honesty, **does not** advance `processing_state` to done.
3. Honesty map: empty→`empty`; export+outbox mixed→`partial`/`partial` stay pending; unknown→`refused`; unreadable→`error`.
4. DELETE HTTP note names mixed inspect; H/I/J still skip mixed.
5. **No new migration**. Locked 157–160 untouched; next free ≥161 unused.
6. Does **not** ship: cron dispatch, fake mixed→done worker, unconditional hard sync, continuous scroll-persist, node hard delete, payment/image/Meter/G-04/Decision/GPU.

## Files

| Path | Change |
| --- | --- |
| `web/lib/orafo/personal-deletion-marker.ts` | Batch M classify + honesty + tightened full-chain gate |
| `web/lib/orafo/personal-deletion-marker.test.ts` | Batch M isolation unit |
| `backend/internal/harness/personal_deletion.go` | classify / honesty / InspectMixedKindOnce |
| `backend/internal/harness/personal_deletion_test.go` | classify + inspect + workers-still-skip-mixed |
| `backend/internal/harness/personal_http.go` | DELETE note names mixed inspect |
| `docs/handoffs/2026-10-24-unfinished-tasks.md` | §5 light honesty A–M |
| `docs/handoffs/R-1021-16-product-wiring-status.md` | Batch M note |
| `docs/handoffs/2026-10-31-personal-agent-batch-M-mixed-kind-honesty.md` | this handoff |

## Verification

| Check | Result | Label |
| --- | --- | --- |
| vitest `personal-deletion-marker.test.ts` | **PASS** (10) | **隔离已验** (unit) |
| `go test ./internal/harness/ -run …DeletionMarker…\|Classify…\|MixedKind…` | **PASS** | **隔离已验** (harness PG) |
| Shared main desk / dual-account | not run | **主台未验** / **WAITING** |
| Cron full chain / mixed→done worker | not shipped | residual |
| Unconditional hard sync / continuous scroll-persist / node hard delete | not shipped | residual (bypass) |
| Fake hard delete / payment / image / Meter | not touched | out of scope |

## Residuals after M

1. Unconditional / cross-device full hard sync
2. Continuous scroll-persist of `relativeOffset` while user scrolls
3. DeletionMarker **cron dispatch loop** / full deletion chain
4. Node conversation delete/fork product paths (硬删)
5. 主台 dual-account for A–M (**WAITING** — do not fake GREEN)
6. mem-2 settings UI wiring to prefs (API ready since G)
7. Payment / image / Meter / G-04 / Decision / GPU — out of scope

## Tip text for @orafo管理员

Batch M local only (no push): shipped DeletionMarker **mixed-kind honesty** thin slice (`classifyAffectedRefs` / `honestyForAffectedRefs` + harness `InspectPersonalDeletionMarkerMixedKindOnce`); mixed export+outbox → partial stay pending; unknown → refused; unreadable → error; **never** claim done / full-chain / cron. H/I/J still kind-only. No new mig. Feat SHA 70de144c7; docs tip = this handoff commit. **隔离已验**; **主台未验** (dual-account WAITING). Ask before any push.
