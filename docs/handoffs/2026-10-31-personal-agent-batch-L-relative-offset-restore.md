# Batch L — relativeOffset restore when tip NOT ahead

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo\.local\personal-agent-20261030`
- Branch: `codex/personal-agent-audit-20261030`
- Parent tip before L: `edfeb7772` (Batch K docs)
- Feat SHA: `5b9a51238`
- Docs tip: this handoff commit (`git log -1` / audit)
- **No push. No PR. No origin force.** Local commits only.
- Evidence: **隔离已验** (vitest helpers + workspace honesty). **主台未验**. No five-tier fake upgrade.

## Choice

| Option | Decision | Why |
| --- | --- | --- |
| **A) relativeOffset restore when tip NOT ahead** | **Shipped thin slice** | K residual #2; helper fraction ready but tip path used 0; clear web-owned honesty path (data-sync / copy) + isolation tests; no fake-complete risk. |
| B) DeletionMarker mixed-kind honest state | **Residual / not shipped** | H+I+J remain kind-only; mixed export+outbox / unknown still need not_ready/refused/partial honesty without claiming full-chain/cron. Documented below. |

## Shipped thin slice

1. **`web/lib/orafo/personal-hard-scroll.ts`**: `planRelativeOffsetRestore`, `relativeOffsetRestoreAttemptKey`, `relativeOffsetRestoreDataSyncAttr`, `relativeOffsetRestoreCopy`, `hardScrollPlanFromRelativeOffsetRestore`, `measureTurnRelativeOffset`, `applyRelativeOffsetRestore`, `scheduleRelativeOffsetRestore`. Plans only when `!tipAhead` + finite offset + anchor in turns; maps onto when-present apply/schedule.
2. **Workspace**: tip-ahead path unchanged (`relativeOffset: 0`); when tip NOT ahead + persisted anchor, do not steal first paint via followLatest; one-shot restore; re-PUT measured offset; `data-sync` ∈ `relative-offset-restore` | `relative-offset-restore-awaiting` | `relative-offset-restore-applied` (never claim global hard sync / full restore complete).
3. Isolation tests: Batch L cases in `personal-hard-scroll.test.ts` + workspace honesty cases.
4. **No new migration**. Locked 157–160 untouched; next free ≥161 unused.
5. Does **not** ship: DeletionMarker mixed-kind honesty (Option B), fake hard delete, payment/image/Meter, mem-* fight, conversation-history*, unconditional full hard sync, continuous scroll-persist.

## Files

| Path | Change |
| --- | --- |
| `web/lib/orafo/personal-hard-scroll.ts` | Batch L restore helpers |
| `web/lib/orafo/personal-hard-scroll.test.ts` | Batch L isolation unit |
| `web/components/assistant/personal-agent-workspace.tsx` | restore effect + honesty banner |
| `web/lib/orafo/personal-agent-workspace.test.ts` | Batch L tip honesty cases |
| `docs/handoffs/2026-10-24-unfinished-tasks.md` | §5 light honesty A–L |
| `docs/handoffs/R-1021-16-product-wiring-status.md` | Batch L note |
| `docs/handoffs/2026-10-31-personal-agent-batch-L-relative-offset-restore.md` | this handoff |

## Verification

| Check | Result | Label |
| --- | --- | --- |
| vitest `personal-hard-scroll.test.ts` + `personal-agent-workspace.test.ts` + `personal-agent-runtime.test.ts` | **PASS** (see audit) | **隔离已验** (unit) |
| Shared main desk / dual-account | not run | **主台未验** |
| Unconditional full hard sync / continuous scroll-persist | not shipped | residual |
| DeletionMarker mixed-kind / cron full chain (Option B) | not shipped | residual |
| Fake hard delete / payment / image / Meter | not touched | out of scope |

## Residuals after L

1. Unconditional / cross-device full hard sync (still not claimed)
2. Continuous scroll-persist of `relativeOffset` while user scrolls (restore reads persisted; live persist still soft-jump / tip paths)
3. **Option B**: DeletionMarker **mixed-kind** honest state — when `affected_refs` mix export+outbox (or unknown kinds), expose clear `not_ready` / refused / partial honesty; do **not** claim full-chain or cron done; do **not** fake-complete mixed markers (H+I+J remain kind-only)
4. DeletionMarker cron dispatch loop
5. Node conversation delete/fork product paths
6. 主台 dual-account for A–L
7. mem-2 settings UI wiring to prefs (API ready since G)
8. Payment / image / Meter — out of scope

## Tip text for @orafo管理员

Batch L local only (no push): chose **A** — shipped **bounded relativeOffset restore** when tip is NOT ahead (persisted anchor + fraction → one-shot when-present scroll; tip-ahead path still relativeOffset:0; `data-sync` honesty only with behavior; re-PUT measured offset). Option B DeletionMarker mixed-kind honesty still residual (no fake full-chain/cron). No new mig. Feat SHA `5b9a51238`; docs tip = this handoff commit. **隔离已验**; **主台未验**. Ask before any push.
