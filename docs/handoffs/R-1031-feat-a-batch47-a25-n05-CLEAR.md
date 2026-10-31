# R-1031 feat-a batch-47 — A25-N05 分页方向服从明确合同 CLEAR

**Branch:** `feat-a/honesty-empty-error-20261030`
**Track:** **A25-N05** only (not A26-N02 / A26-N04 / A27)
**Parent tip:** `5e8c11999067f13f6312e7b5c2c307dc0e7b6405` (`5e8c11999`) — batch-46 A25-N01 CLEAR stamp
**Feature tip:** `74a1ee8af7ea1905a5abe565c905295cb86b07f9` (`74a1ee8af`) — A25-N05 helper + wire
**CLEAR tip:** `8f4b2322bd63c8a76d0c81551dace44c463f9a1a` (`8f4b2322b`) — batch-47 A25-N05 CLEAR stamp
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835` · WT `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**Asia/Singapore:** 2026-10-31 ~23:28+08
**No push. No PR.**

## Goal
分页方向服从明确导航合同 — next/prev/before/after availability follows explicit direction flags or matching cursor tokens; do not invent or invert direction from page index, item count, empty page, or totals. Align with A23-N01 `listRunsPage` honesty knife.

## Done
1. **INVENTORY** — `docs/handoffs/R-1031-feat-a-batch47-a25-n05-INVENTORY.md` (GAP: listRunsPage missing explicit hasNext / reverse invent risk; KEEP knowledge continue / messages / olderCursor named fields; soft PARK asset-organization offset; PARK KEEP download + prior soft).
2. **Helper** — `web/lib/orafo/pagination-direction-contract.ts`
   - `paginationDirectionAvailable(contract, direction)` — next|prev|before|after
   - `runListDirectionContract(page)` — forward-only from `nextCursor`
3. **Wire** — `runtime.ts`
   - `RunListPage.hasNext` published from `nextCursor` only
   - `listRuns` continues only when helper says `next` available
4. **Vitest** — helper + runtime-pagination + structural wire — **21 passed**

## KEEP / PARK
- Knowledge continue / messages nextCursor / node+PA olderCursor named fields — **KEEP**
- Download expansion — **PARK KEEP**
- Asset-organization offset invent-from-pageIndex — soft **PARK**
- listProjectRows `??[]` / prior soft — **PARK** stay
- Forbidden zones unchanged

## Tests
``
npx vitest run lib/orafo/pagination-direction-contract.test.ts lib/orafo/runtime-pagination.test.ts lib/orafo/structural-response-contract-runtime-wire.test.ts
→ Test Files 3 passed · Tests 21 passed
``

## Commits (local tip)
- 74a1ee8af7ea1905a5abe565c905295cb86b07f9 feat(orafo): A25-N05 pagination direction follows explicit contract (helper + wire)
- 8f4b2322bd63c8a76d0c81551dace44c463f9a1a docs(feat-a): stamp batch-47 A25-N05 CLEAR tip SHA

## Blockers
None.