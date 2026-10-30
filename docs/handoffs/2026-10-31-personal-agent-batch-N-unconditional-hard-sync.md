# Batch N — unconditional hard sync thin slice (when-present / tip-ahead honesty)

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo\.local\personal-agent-20261030`
- Branch: `codex/personal-agent-audit-20261030`
- Parent tip before N: `2506e5599` (Batch M)
- Feat SHA: 58ab476d2
- Docs tip: this handoff commit (`git log -1` / audit)
- **No push. No PR. No origin force.** Local commits only.
- Evidence: **隔离已验** (vitest helpers + workspace honesty). **主台未验** / dual-account **WAITING**. No five-tier fake upgrade.

## Choice

| Option | Decision | Why |
| --- | --- | --- |
| **Unconditional open-path hard sync** (unified tip-ahead OR relative-offset) | **Shipped thin slice** | Admin priority after M; advances K+L into one planner with when-present / tip-ahead boundary honesty; no fake cross-device / main-desk GREEN. |
| Full cross-device / main-desk hard sync complete | **Refused** | Would fake 主台; tip may lack DOM; dual-account still WAITING. |
| Continuous scroll-persist product-complete | **Helper + light debounce only** | Planner + debounced onScroll attempt shipped; same-seq PUT gate may still refuse offset-only updates — not claimed complete. |
| Node hard delete | **Residual / other batch** | Admin: 另批. |

## Shipped thin slice

1. **`web/lib/orafo/personal-hard-scroll.ts`**: `planUnconditionalHardSync`, `unconditionalHardSyncAttemptKey`, `unconditionalHardSyncDataSyncAttr`, `unconditionalHardSyncCopy`, `hardScrollPlanFromUnconditional`, `applyUnconditionalHardSyncWhenPresent`, `scheduleUnconditionalHardSyncWhenPresent`; optional `planContinuousScrollPersist` (planner; PUT gate honesty residual).
2. **Workspace**: one open-path effect via unconditional planner (tip-ahead → when-present tip scroll; !tip-ahead → relativeOffset restore + re-PUT measured); first paint uses unconditional plan (no steal via followLatest when armed/awaiting); umbrella attrs `data-unconditional-hard-sync` / `data-unconditional-path` / `data-unconditional-sync`; soft jump CTA kept on tip-ahead; light continuous scroll-persist debounce on scroll (may be refused by same-seq PUT).
3. Isolation tests: Batch N cases in `personal-hard-scroll.test.ts` + workspace honesty cases.
4. **No new migration**. Locked 157–160 untouched; next free ≥161 unused.
5. Does **not** ship: cross-device/main-desk sync complete, continuous persist product-complete (PUT gate), node hard delete, DeletionMarker cron/full-chain, payment/image/Meter/G-04/Decision/GPU.

## Files

| Path | Change |
| --- | --- |
| `web/lib/orafo/personal-hard-scroll.ts` | Batch N unconditional + continuous-persist planner |
| `web/lib/orafo/personal-hard-scroll.test.ts` | Batch N isolation unit |
| `web/components/assistant/personal-agent-workspace.tsx` | unified open-path effect + umbrella honesty + light continuous debounce |
| `web/lib/orafo/personal-agent-workspace.test.ts` | Batch N tip honesty cases |
| `docs/handoffs/2026-10-24-unfinished-tasks.md` | §5 light honesty A–N |
| `docs/handoffs/R-1021-16-product-wiring-status.md` | Batch N note |
| `docs/handoffs/2026-10-31-personal-agent-batch-N-unconditional-hard-sync.md` | this handoff |

## Verification

| Check | Result | Label |
| --- | --- | --- |
| vitest `personal-hard-scroll.test.ts` + `personal-agent-workspace.test.ts` + `personal-agent-runtime.test.ts` | **PASS** (114) | **隔离已验** (unit) |
| Shared main desk / dual-account | not run | **主台未验** / **WAITING** |
| Cross-device / main-desk full hard sync | not claimed | residual |
| Continuous scroll-persist product-complete (same-seq PUT) | helper + debounce only | residual |
| Node hard delete / DeletionMarker cron | not shipped | residual |
| Fake hard delete / payment / image / Meter | not touched | out of scope |

## Residuals after N

1. Cross-device / main-desk full hard sync (still not claimed; dual-account WAITING)
2. Continuous scroll-persist **product-complete** — runtime same-seq PUT gate may refuse offset-only updates
3. DeletionMarker **cron dispatch loop** / full deletion chain
4. Node conversation delete/fork product paths (另批)
5. 主台 dual-account for A–N (**WAITING** — do not fake GREEN)
6. mem-2 settings UI wiring to prefs (API ready since G)
7. Payment / image / Meter / G-04 / Decision / GPU — out of scope

## Tip text for @orafo管理员

Batch N local only (no push): shipped **unconditional open-path hard sync** thin slice (`planUnconditionalHardSync` — tip-ahead OR relative-offset; when-present apply; awaiting if DOM missing; umbrella `data-unconditional-*` honesty; soft jump CTA kept). Continuous scroll-persist = helper + light debounce only (same-seq PUT residual). No new mig. Node hard delete 另批. Feat SHA 58ab476d2; docs tip = this handoff. **隔离已验**; **主台未验** (dual-account WAITING). Ask before any push.
