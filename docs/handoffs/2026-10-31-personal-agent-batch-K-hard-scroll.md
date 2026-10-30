# Batch K — hard-scroll auto sync thin slice (when-present)

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo\.local\personal-agent-20261030`
- Branch: `codex/personal-agent-audit-20261030`
- Parent tip before K: `022b891de` (Batch J)
- Feat SHA: `3c9ad83e7`
- **No push. No PR. No origin force.** Local commits only.
- Evidence: **隔离已验** (vitest helpers + workspace honesty). **主台未验**. No five-tier fake upgrade.

## Choice

| Option | Decision | Why |
| --- | --- | --- |
| Full unconditional auto hard sync on every open | **Not shipped** | Would force scroll against follow-latest and fight「提示非硬同步」product; tip may lack DOM node when older turns unloaded. |
| **Bounded when-present auto sync** | **Shipped thin slice** | After tip-ahead load, one-shot rAF scroll when `[data-turn-id]` is already in the DOM; soft jump CTA remains; `data-sync` advances only with real behavior. |
| Opt-in checkbox only | Residual / not needed for this slice | when-present already gates unsafe force-scroll; soft default remains when tip not ahead. |

## Shipped thin slice

1. **`web/lib/orafo/personal-hard-scroll.ts`**: `tipAheadOfLocal`, `planHardScrollAutoSync`, `applyHardScrollWhenPresent` (relativeOffset ∈ [0,1] as turn-height fraction), `scheduleHardScrollWhenPresent` (double rAF), honesty helpers `hardScrollDataSyncAttr` / `hardScrollTipCopy`.
2. **Workspace**: tip-ahead opens do not steal first paint via follow-latest; one-shot when-present hard-scroll; soft jump button kept; `data-sync` ∈ `hard-scroll-when-present` | `hard-scroll-awaiting-element` | `hard-scroll-applied` (never claim global「硬滚动同步已完成」).
3. Isolation tests: `personal-hard-scroll.test.ts` + workspace tip honesty cases.
4. **No new migration**. Locked 157–160 untouched; next free ≥161 unused.
5. Does **not** ship: fake hard delete, payment/image/Meter, mem-* fight, conversation-history*, mixed-kind/cron DeletionMarker full chain.

## Files

| Path | Change |
| --- | --- |
| `web/lib/orafo/personal-hard-scroll.ts` | new helpers |
| `web/lib/orafo/personal-hard-scroll.test.ts` | isolation unit |
| `web/components/assistant/personal-agent-workspace.tsx` | when-present auto sync + honesty attrs |
| `web/lib/orafo/personal-agent-workspace.test.ts` | Batch K tip honesty cases |
| `docs/handoffs/2026-10-24-unfinished-tasks.md` | §5 light honesty A–K |
| `docs/handoffs/R-1021-16-product-wiring-status.md` | Batch K note |
| `docs/handoffs/2026-10-31-personal-agent-batch-K-hard-scroll.md` | this handoff |

## Verification

| Check | Result | Label |
| --- | --- | --- |
| vitest `personal-hard-scroll.test.ts` + `personal-agent-workspace.test.ts` + `personal-agent-runtime.test.ts` | **PASS** (100) | **隔离已验** (unit) |
| Shared main desk / dual-account | not run | **主台未验** |
| Unconditional full hard sync / relativeOffset restore on every open | not shipped | residual |
| DeletionMarker mixed-kind / cron full chain | not shipped | residual |
| Fake hard delete / payment / image / Meter | not touched | out of scope |

## Residuals after K

1. Unconditional / cross-device full hard sync (still not claimed)
2. Persist / restore local `relativeOffset` on every reopen when tip not ahead (helper supports fraction; UI tip path uses 0)
3. DeletionMarker **mixed-kind** path / cron dispatch loop (H+I+J kind-only; not full chain)
4. Node conversation delete/fork product paths
5. 主台 dual-account for A–K
6. mem-2 settings UI wiring to prefs (API ready since G)
7. Payment / image / Meter — out of scope

## Tip text for @orafo管理员

Batch K local only (no push): shipped **bounded hard-scroll when-present** auto sync (tip-ahead + DOM element → one-shot rAF scroll; soft jump CTA kept; `data-sync` honesty advanced only with behavior). Not full unconditional hard sync; DeletionMarker mixed/cron full chain still residual. No new mig. Feat SHA `3c9ad83e7`; docs tip = this handoff commit (`git log -1` / audit). **隔离已验**; **主台未验**. Ask before any push.
