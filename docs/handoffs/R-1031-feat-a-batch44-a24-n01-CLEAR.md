# R-1031 feat-a batch-44 — A24-N01 首读 pending 不伪空态 CLEAR

**Branch:** `feat-a/honesty-empty-error-20261030`
**Track:** **A24-N01** only (not A24-N06 / A25-N01 / A25-N05)
**Parent tip:** `5f57c596d8b89caea58536029c3f3f64859f3890` (`5f57c596d`) — batch-43 A23-N05 CLEAR stamp
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835` · WT `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**Asia/Singapore:** 2026-10-31 ~22:51+08
**No push. No PR.**

## Goal
首读 pending 不伪空态 — on first read while still pending/loading, do **not** present a fake empty state. Honest: pending/loading ≠ empty success ≠ error.

## Done
1. **INVENTORY** — `docs/handoffs/R-1031-feat-a-batch44-a24-n01-INVENTORY.md` (GAPs: python-execution, sandbox-inspection, asset-management files; KEEP catalogs/CIP/PA/home/reuse/activity/read-auto-retry; PARK download + prior soft parks).
2. **Helper** — `web/lib/orafo/first-read-pending.ts`
   - `classifyFirstRead({settled,count,error,loading?})` → `pending | empty | error | ready`
   - `firstReadShowTrueEmpty(...)` → true only for settled idle zero-item success
3. **Wire**
   - `python-execution.tsx` — `settled` set in refresh finally; empty via `firstReadShowTrueEmpty`
   - `sandbox-inspection.tsx` — `runsSettled` / `assetsSettled`; both empty gates via helper
   - `asset-management.tsx` — files empty: `firstReadShowTrueEmpty({settled:!!snapshot||!!error,...})` (kills effect-lag flash)
4. **Vitest** — `web/lib/orafo/first-read-pending.test.ts` — **10 passed**

## KEEP / PARK
- Catalog phase / CIP / PA / home listPhase / creative hasSnapshot / reuse+mgmt projects loading:true / activity / read-auto-retry — **KEEP**
- Download expansion — **PARK KEEP**
- listProjectRows `??[]` / script-assistant cancel-on-abort — **PARK** (prior soft)
- Forbidden zones unchanged

## Tests
```
npx vitest run lib/orafo/first-read-pending.test.ts
→ Test Files 1 passed · Tests 10 passed
```

## Commits (local tip)
- 90a8486c56b07543a139c86d3210152b64e5bac7 feat(orafo): A24-N01 first-read pending != fake empty (helper + wire)
- docs stamp follows this file

## Blockers
None.
