# R-1031 feat-a batch-43 — A23-N05 local stop-waiting ≠ remote cancel CLEAR

**Branch:** `feat-a/honesty-empty-error-20261030`
**Track:** **A23-N05** — 本地停止等待 ≠ 远端取消
**Asia/Singapore:** 2026-10-31 ~22:45+08
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835` · WT `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**No push. No PR.** Local tip only.

## Tip (feat commit — filled after commit)
- short: 875fd3a10
- full: `875fd3a1046fa5223abcd416a261cff4abbb5e5f`

## Outcome
**CLEAR** — pure helper `classifyWaitEnd` / `localStopWaitingError` / `remoteCancelError` + wire `canvas-assistant` so UI/signal stop-waiting uses stop-waiting copy and **does not** auto-POST cancel; remote `run.state === "cancelled"` uses distinct remote-cancel copy. Adjacent script-assistant / xiaopai-planner parked.

## Files
| Path | Change |
|---|---|
| `web/lib/orafo/local-stop-vs-remote-cancel.ts` | NEW — kinds, copy, `classifyWaitEnd`, factory errors |
| `web/lib/orafo/local-stop-vs-remote-cancel.test.ts` | NEW — 6 Vitest cases |
| `web/lib/orafo/canvas-assistant.ts` | WIRE — local abort ≠ cancel POST; remote cancelled distinct |
| `web/lib/orafo/canvas-assistant.test.ts` | UPDATE — stop-waiting asserts no `/inputs` cancel; remote cancel copy |
| `docs/handoffs/R-1031-feat-a-batch43-a23-n05-INVENTORY.md` | NEW inventory |
| `docs/handoffs/R-1031-feat-a-batch43-a23-n05-CLEAR.md` | this CLEAR |

## Vitest
```
cd web; npx vitest run lib/orafo/local-stop-vs-remote-cancel.test.ts lib/orafo/canvas-assistant.test.ts
```
- **PASS** — Test Files 2 passed (2); Tests **110 passed (110)**; Duration ~1.01s
- Helper: 6 — local stop vs remote cancel classification + distinct copy
- Canvas assistant: 104 — includes local-stop-no-cancel + remote-cancelled-copy wires

## PARK KEEP (unchanged)
- Download poster / conversation / workbench entry expansion — do not wire
- script-assistant / xiaopai-planner adjacent cancel-on-abort (helper reusable)
- http.ts「请求已取消」transport wording
- G-04/Decision; payments; GPU; deepseek-harness; o6 canvas; push/PR
- A24-N01 / A24-N06 — **not started** this task

## Blockers
None for A23-N05 thin slice. Note: a hung `npm install zod` briefly removed a non-directory `node_modules`; restored via `npm ci --prefer-offline` (no package.json/lock changes).

## Commit subjects (expected)
1. `feat(feat-a): A23-N05 local stop-waiting != remote cancel (batch-43)`
2. `docs(feat-a): stamp batch-43 A23-N05 CLEAR tip SHA`
