# R-1031 feat-a batch-42 — A23-N01 structural contract break ≠ legal empty CLEAR

**Branch:** `feat-a/honesty-empty-error-20261030`
**Track:** **A23-N01** — 结构违约响应 ≠ 合法空态
**Asia/Singapore:** 2026-10-31 ~22:30+08
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835` · WT `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**No push. No PR.** Local tip only.

## Tip (feat commit — filled after commit)
- short: 7fc386145
- full: `7fc386145f3baf034f22ac99f2f5faa5f5acdd25`

## Outcome
**CLEAR** — pure helper `readRequiredArrayField` / `isContractArrayOk` + wire `listRunsPage` + `getCapabilities` so missing/null/non-array required arrays throw (incomplete-receipt) instead of collapsing via `?? []` into legal empty; empty arrays still succeed. Adjacent listProjectRows / platform-console parked.

## Files
| Path | Change |
|---|---|
| `web/lib/orafo/structural-response-contract.ts` | NEW — `readRequiredArrayField` / `isContractArrayOk` (missing_field / null_field / not_array) |
| `web/lib/orafo/structural-response-contract.test.ts` | NEW — 7 Vitest cases |
| `web/lib/orafo/structural-response-contract-runtime-wire.test.ts` | NEW — 3 Vitest cases (getCapabilities + listRunsPage missing vs empty) |
| `web/lib/orafo/runtime.ts` | WIRE — listRunsPage / getCapabilities throw on !ok |
| `web/lib/orafo/runtime-pagination.test.ts` | EXTEND — 3 cases (missing / null|non-array / legal empty runs) |
| `docs/handoffs/R-1031-feat-a-batch42-a23-n01-INVENTORY.md` | NEW inventory |
| `docs/handoffs/R-1031-feat-a-batch42-a23-n01-CLEAR.md` | this CLEAR |

## Vitest
```
cd web; npx vitest run lib/orafo/structural-response-contract.test.ts lib/orafo/structural-response-contract-runtime-wire.test.ts lib/orafo/runtime-pagination.test.ts
```
- **PASS** — Test Files 3 passed (3); Tests **18 passed (18)**; Duration ~415ms
- Helper: empty ok; missing/null/non-array break; isContractArrayOk mirrors
- Pagination: missing runs reject; null/non-array reject; present empty accepted
- Wire: getCapabilities missing vs empty; listRunsPage missing vs empty

## PARK KEEP (unchanged)
- Download poster / conversation / workbench entry expansion — do not wire
- listProjectRows / platform-console adjacent `?? []` — helper reusable, not wired this bat
- G-04/Decision; payments; GPU; deepseek-harness; o6 canvas; push/PR
- A23-N05 (local stop ≠ remote cancel) — next bat; not started

## Blockers
None for A23-N01 thin slice.

## Commit subjects (expected)
1. `feat(feat-a): A23-N01 structural response contract break != empty (batch-42)`
2. `docs(feat-a): stamp batch-42 A23-N01 CLEAR tip SHA`
