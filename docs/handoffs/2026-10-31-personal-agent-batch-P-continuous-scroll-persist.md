# Batch P - continuous scroll-persist same-seq PUT thin slice

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo\.local\personal-agent-20261030`
- Branch: `codex/personal-agent-audit-20261030`
- Parent tip before P: `008159066` (Batch O)
- Feat SHA: 21ee7e784 (21ee7e7843096805914d77dd84308542e84a91e8)
- Docs tip: this handoff commit (`git log -1` / audit)
- **No push. No PR. No origin force.** Local commits only. Mig **159+160+161** remain local - do not push.
- Evidence: **isolation verified** (vitest helpers + workspace honesty). **Main desk unverified** / dual-account **WAITING**. No five-tier fake upgrade.
- **mig 162:** not needed (no schema change; `relative_offset` already exists).

## Choice

| Option | Decision | Why |
| --- | --- | --- |
| **Continuous scroll-persist same-seq PUT** (debounced scroll -> PUT relativeOffset) | **Shipped thin slice** | N residual; product thin slice with honest empty/error/conflict; no fake DeletionMarker cron / async full-chain / cross-device GREEN. |
| Fake-upgrade DeletionMarker cron / full-chain | **Refused** | Admin forbid. |
| Node fork product path | **Residual / other batch** | Admin: node fork 另批. |
| Dual-account / cross-device main-desk GREEN | **WAITING** | Do not fake GREEN. |

## Shipped thin slice

1. **`web/lib/orafo/personal-agent-runtime.ts`**: `shouldSkipSameSeqReadStatePut` + `ReportReadThroughResult` honesty envelope; `readReport` tracks `anchorItemId`/`relativeOffset`; same-seq PUT allowed when offset/anchor changes; true duplicates / local-ahead skip; conflict: remote_ahead honest stop, same-seq different offset retries CAS PUT.
2. **`web/lib/orafo/personal-hard-scroll.ts`**: Batch P continuous-persist honesty helpers (`CONTINUOUS_SCROLL_PERSIST_DEBOUNCE_MS=280`, `continuousScrollPersistHonestyFromPlan/FromResult`, data-attr + copy). Planner tip-ahead / followLatest emptiness unchanged.
3. **Workspace**: debounced onScroll uses honesty + result mapping; `data-continuous-scroll-persist=*` + light status note. Soft jump / unconditional paths unchanged.
4. Isolation tests: Batch P cases in `personal-agent-runtime.test.ts`, `personal-hard-scroll.test.ts`, `personal-agent-workspace.test.ts` (123 PASS across three files).
5. **No new migration**. Locked 159-161 untouched; mig **162 not needed / not created**.
6. Does **not** ship: DeletionMarker cron/full-chain, dual-account/main-desk sync GREEN, node fork, mem-2 UI, payment/G-04/Decision/GPU/image/Meter.

## Files

| Path | Change |
| --- | --- |
| `web/lib/orafo/personal-agent-runtime.ts` | same-seq PUT gate + honesty result |
| `web/lib/orafo/personal-agent-runtime.test.ts` | Batch P isolation unit |
| `web/lib/orafo/personal-hard-scroll.ts` | continuous-persist honesty helpers |
| `web/lib/orafo/personal-hard-scroll.test.ts` | Batch P honesty unit |
| `web/components/assistant/personal-agent-workspace.tsx` | debounce + data-attr honesty |
| `web/lib/orafo/personal-agent-workspace.test.ts` | Batch P tip honesty case |
| `docs/handoffs/2026-10-24-unfinished-tasks.md` | light §5 honesty A-P |
| `docs/handoffs/R-1021-16-product-wiring-status.md` | Batch P note |
| `docs/handoffs/2026-10-31-personal-agent-batch-P-continuous-scroll-persist.md` | this handoff |

## Verification

| Check | Result | Label |
| --- | --- | --- |
| vitest `personal-hard-scroll` + `personal-agent-runtime` + `personal-agent-workspace` | **PASS** (123) | **isolation verified** (unit) |
| Shared main desk / dual-account | not run | **main desk unverified** / **WAITING** |
| DeletionMarker cron / async full-chain | not claimed | residual |
| Cross-device / main-desk full hard sync | not claimed | residual |
| Node fork | not shipped | residual |
| mig 162 | **not needed** | no schema |

## Residuals after P

1. DeletionMarker cron dispatch / async full-chain (explicitly not claimed)
2. Cross-device / main-desk full hard sync; dual-account **WAITING**
3. Node fork product path (still refuse on personal surface)
4. mem-2 settings UI wiring (API ready since G; **勿碰**)
5. Payment / image / Meter / G-04 / Decision / GPU - out of scope
6. Mig 159+160+161 local only - **do not push**

## Tip text for @orafo管理员

Batch P local only (no push): shipped **continuous scroll-persist same-seq PUT** thin slice (`shouldSkipSameSeqReadStatePut` allows offset/anchor update on same lastReadSeq; honesty empty/skipped/applied/conflict/error; debounced 280ms + `data-continuous-scroll-persist=*`). No mig 162. DeletionMarker cron/full-chain / dual-account / 跨设备 sync still WAITING 勿假 GREEN. Node fork 另批. 勿碰 mem-2. Feat 21ee7e784; docs tip = git log -1 after docs commit. **隔离已验**; **主台 WAITING**.
