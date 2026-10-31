# R-1031 feat-a batch-46 — A25-N01 刷新明确失败不新报成功 CLEAR

**Branch:** `feat-a/honesty-empty-error-20261030`
**Track:** **A25-N01** only (not A25-N05 / A26-N02 / A26-N04 / A27)
**Parent tip:** `f65d0331fba4395531d6a30545972012e94ff5fa` (`f65d0331f`) — batch-45 A24-N06 CLEAR stamp
**Feature tip:** `9cc9bfc478f3fff20df0ebd676f798b3f5ca1c10` (`9cc9bfc47`) — A25-N01 helper + wire
**CLEAR tip:** `290379886210180280cf2e3a27f696306a89c8da` (`290379886`) — batch-46 A25-N01 CLEAR stamp
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835` · WT `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**Asia/Singapore:** 2026-10-31 ~23:15+08
**No push. No PR.**

## Goal
刷新明确失败不新报成功 — when a refresh explicitly fails, do not report/show a new success (keep prior honest state or show error; no fake success toast / empty-success after failed refresh).

## Done
1. **INVENTORY** — `docs/handoffs/R-1031-feat-a-batch46-a25-n01-INVENTORY.md` (GAP: project-collaboration 读取 after swallow-fail `refreshExecutions`; KEEP knowledge/council/storage; soft PARK feature-progress wipe + asset-management wipe + truncated coverage; PARK KEEP download + prior soft).
2. **Helper** — `web/lib/orafo/refresh-fail-success.ts`
   - `classifyRefreshOutcome` → success | partial-fail | fail | empty
   - `refreshAllowsSuccessNotice` — every part ok only
   - `refreshSuccessNotice` — returns success copy or undefined
3. **Wire** — `project-collaboration.tsx`
   - `refreshExecutions` returns `boolean`; catch keeps prior plans (no wipe to empty beside error)
   - 读取 button gates `setNotice` via `refreshSuccessNotice`
   - empty-plans copy hidden when `executionError` is set
4. **Vitest** — `web/lib/orafo/refresh-fail-success.test.ts` — **11 passed**

## KEEP / PARK
- Knowledge library / council quiet / storage-space refresh honesty — **KEEP**
- Download expansion — **PARK KEEP**
- Feature-progress / asset-management wipe-on-refresh — soft **PARK**
- Truncation-with-success (coverage.truncated) — soft **PARK**
- listProjectRows `??[]` / script-assistant cancel-on-abort — **PARK** (prior soft)
- Forbidden zones unchanged

## Tests
```
npx vitest run lib/orafo/refresh-fail-success.test.ts
→ Test Files 1 passed · Tests 11 passed
```

## Commits (local tip)
- 9cc9bfc478f3fff20df0ebd676f798b3f5ca1c10 feat(orafo): A25-N01 refresh-fail blocks new success notice (helper + wire)
- 23e0a7e1e5b529a0660542621ffd2ce519a06f90 docs(feat-a): stamp batch-46 A25-N01 CLEAR tip SHA

- 290379886210180280cf2e3a27f696306a89c8da docs(feat-a): record A25-N01 CLEAR tip SHA in handoff

## Blockers
None.
