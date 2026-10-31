# R-1031 feat-a batch-44 — A24-N01 首读 pending 不伪空态 INVENTORY

**Branch:** `feat-a/honesty-empty-error-20261030`
**Track:** **A24-N01** — 首读 pending ≠ 伪空态
**Start tip:** `5f57c596d8b89caea58536029c3f3f64859f3890` (`5f57c596d`) — batch-43 A23-N05 CLEAR stamp
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835` · WT `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**Asia/Singapore:** 2026-10-31 ~22:50+08
**No push. No PR.**

## Goal
On first read while still pending/loading, do **not** present a fake empty state. Honest: pending/loading ≠ empty success ≠ error. Download expansion **PARK KEEP**. Forbidden zones unchanged (G-04/Decision, payments, GPU, deepseek-harness, o6 canvas). Soft PARK from prior bats (listProjectRows/`??[]`, script-assistant cancel-on-abort) stay PARK unless clearly in scope.

## Surfaces scanned

| Area | Paths | Finding |
|---|---|---|
| True-empty UI gate | `runs-show-true-empty.ts` (+ CIP / PA welcome / trash / creative-source) | **KEEP** — gates on `!loading && !error`; assumes caller already set loading=true before first paint |
| read-auto-retry | `read-auto-retry.ts` | **KEEP** — `readClearsLoadingAfterCatch` already prevents fail→empty flash across scheduled retry |
| Asset catalog | `asset-catalog-load-honesty.ts` / `asset-library.tsx` | **KEEP** — `phase` init `loading`; `assetCatalogShowTrueEmpty` only when `ready` |
| CIP library / target | `cip-select-honesty.ts` / panel | **KEEP** — library `loading` init true; target empty requires snapshot; placeholders distinct |
| Personal-agent conversation | `personal-agent-conversation-empty.ts` / runtime / workspace | **KEEP** — runtime snapshot `loading: true` before initialize; welcome via `runsShowTrueEmpty` |
| Home projects | `home-projects-empty.ts` | **KEEP** — `listPhase === ready` only |
| Creative source / media | `creative-source-picker-empty.ts` / creative-tools / creative-media-source | **KEEP** for empty gate (`hasSnapshot`); loading init false is masked by snapshot requirement |
| Asset reuse / management projects | `asset-reuse-empty.ts` / `asset-management-projects-empty.ts` | **KEEP** — projects list loading init true |
| Activity notices | `activity-notices.tsx` | **KEEP** — loading init true; empty after settle |
| listProjectRows `?? []` | `projects.ts` | **PARK** — structural contract adjacent from A23-N01; not this knife |
| script-assistant cancel-on-abort | `script-assistant.ts` | **PARK** — A23-N05 soft park |
| **Python execution run list** | `python-execution.tsx` | **GAP** — `loading` init **false**; first paint `runsShowTrueEmpty({0,false,""})` → true before `refresh()` effect; fake empty before first read |
| **Sandbox inspection runs + assets** | `sandbox-inspection.tsx` | **GAP** — same `loading` init false; runs empty + asset-empty both flash before first refresh |
| **Asset-management files empty** | `asset-management.tsx` | **GAP** — files `loading` init false; after `projectId` set and before effect `setLoading(true)`, `!error && !!projectId` shows empty-originals copy (effect-lag pending flash); not via honesty helper |

## Gap (actionable honesty thin slice)
No shared helper names **first-read pending** vs settled empty vs error. `runsShowTrueEmpty` only sees the boolean `loading` flag — surfaces that start `loading=false` until an effect runs treat pre-first-read as legal empty. Need a pure helper that requires an explicit settled/pending signal, then wire the sharpest init-false first-read flashers (python + sandbox), plus asset-management files empty which uses a raw `!error&&projectId` gate.

## Slice
1. Pure helper `web/lib/orafo/first-read-pending.ts` — `classifyFirstRead` / `firstReadShowTrueEmpty` (pending | empty | error | ready).
2. Wire `python-execution.tsx` + `sandbox-inspection.tsx` with `settled` after first refresh completes; replace `runsShowTrueEmpty` on those first-read lists.
3. Wire `asset-management.tsx` files empty through `firstReadShowTrueEmpty` (`settled` when snapshot or error present, or no projectId).
4. Vitest: helper unit cases.

## Out of scope / parked
- Download poster / conversation / workbench entry expansion — PARK KEEP
- listProjectRows / platform-console `?? []` — PARK (A23-N01 soft park)
- script-assistant / xiaopai-planner cancel-on-abort — PARK (A23-N05 soft park)
- G-04/Decision, payments, GPU, deepseek-harness, o6 canvas, push/PR
- Do **not** start A24-N06, A25-N01, or A25-N05
