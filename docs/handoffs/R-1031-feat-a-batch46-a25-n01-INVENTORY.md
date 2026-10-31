# R-1031 feat-a batch-46 — A25-N01 刷新明确失败不新报成功 INVENTORY

**Branch:** `feat-a/honesty-empty-error-20261030`
**Track:** **A25-N01** only — 刷新明确失败不新报成功
**Start tip:** `f65d0331fba4395531d6a30545972012e94ff5fa` (`f65d0331f`) — batch-45 A24-N06 CLEAR stamp
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835` · WT `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**Asia/Singapore:** 2026-10-31 ~23:05+08
**No push. No PR.**

## Goal
When a refresh **explicitly fails**, do **not** report/show a new success (keep prior honest state or show error; no fake success toast / empty-success after failed refresh).

## Surfaces scanned

| Area | Paths | Finding |
|---|---|---|
| Project collaboration read | `project-collaboration.tsx` L77–80, L131 | **GAP** — 读取 button `await refresh(); await refreshExecutions(); setNotice(...)`. `refresh()` rethrows (perform → error). `refreshExecutions()` **swallows** catch, clears `plans` to `[]`, sets `executionError`, then success notice still fires. Explicit fail → new success. |
| Knowledge library quiet refresh | `knowledge-library.tsx` | **KEEP** — fail keeps list; refresh fail notice is check-unconfirmed (not empty success) |
| Council quiet refresh | `council.tsx` `load(quiet)` | **KEEP** — quiet fail sets `refreshError`, retains prior records; no success toast |
| Storage space | `storage-space.tsx` | **KEEP** — fail shows alert; prior rows retained |
| Feature progress wipe-on-refresh | `feature-progress.tsx` | **soft PARK** — clears data then reload; UI shows loading/error, not success toast |
| Asset management clear-then-reload | `asset-management.tsx` | **soft PARK** wipe-on-refresh; empty gated by `firstReadShowTrueEmpty` (A24-N01 KEEP); no success toast on load fail |
| Workspace text tasks | `canvas/workspace-text-tasks.tsx` | **KEEP** — refresh via parent; no local success-after-fail |
| Workspace anchors | `canvas/workspace-anchors.tsx` | **KEEP** — no refresh→success toast pattern |
| Collaboration execution / workbench | assistant surfaces | **KEEP** — notice is about command receipt, then refresh; not a refresh-succeeded claim |
| Truncation warning as executionError | collaboration coverage.truncated | **soft PARK** — not an explicit fail; success notice still allowed |
| Download expansion | prior | **PARK KEEP** |
| listProjectRows `??[]` / script-assistant cancel-on-abort | A23 soft | **PARK** stay |
| soleSelect / same-name / first-read | A24 | **KEEP** prior honesty |

## Gap (actionable honesty thin slice)
No shared helper gates a multi-part refresh success notice when any part **explicitly failed**. Sharp knife: project-collaboration 读取 after `refreshExecutions` swallow-fail still `setNotice` success, and clears prior plans to empty beside the error.

## Slice
1. Pure helper `web/lib/orafo/refresh-fail-success.ts` — `classifyRefreshOutcome` / `refreshAllowsSuccessNotice` / `refreshSuccessNotice`.
2. Wire `project-collaboration.tsx`: `refreshExecutions` returns `boolean`; keep prior plans on catch; 读取 button only sets success notice when helper allows; hide empty-plans copy when `executionError` is set.
3. Vitest for helper.

## Out of scope / parked
- Download poster / conversation / workbench expansion — **PARK KEEP**
- Feature-progress / asset-management wipe-on-refresh — soft PARK
- Truncation-with-success (coverage.truncated) — soft PARK
- G-04/Decision, payments, GPU, deepseek-harness, o6 canvas, push/PR
- Do **not** start A25-N05, A26-N02, A26-N04, or A27
