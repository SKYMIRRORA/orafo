# R-1031 Track B A23-N02 — number format fidelity

## Ticket
A23-N02 — 数字格式遵守既定精度与舍入语义（≠ A22-N01 value-kind；≠ A22-N03 unit；≠ A21 coverage）

## Verdict
**THIN_SLICE**

## Tip
Local tip on `trackb/empty-loading-fail-2026-10-30` (base `faa375119`); resolve with `git rev-parse HEAD`.

## Number chosen
**平台控制台首次队列等待 `queueWaitMillis`（非汇总）** — displayed by `queueObservationText` (console observations list + Preview measured path from A22-N01).

### Established format rule (pre-existing)
- Source field / original unit: integer `queueWaitMillis` (ms).
- Display rule locked by `console-observations.test.ts`: `(ms / 1000).toFixed(1)` + `秒`, e.g. 1250 → `1.3 秒`.
- Legitimate measured zero (0 ms with credible receipt) remains `0.0 秒` (A22-N01 allows measured zero only with receipt).

### Evidence leak
`(ms / 1000).toFixed(1)` maps **1–49 ms → `"0.0"`**, so a positive wait was shown as an exact-zero second claim the receipt does not support.

## Scope done
- Pure helper `web/lib/orafo/platform-console-number-format.ts`: `formatQueueWaitMillisDisplay(ms)` keeps the established one-decimal second rule; when that rounding would print `0.0` while `ms > 0`, falls back to the original integer millisecond unit (`N 毫秒`) so the UI cannot claim exact zero.
- Wire: `queueObservationText` uses the helper (covers `web/components/console-observations.tsx` and A22-N01 Preview measured body without reworking value-kind).
- Vitest for established 1250→1.3s, legitimate 0.0s, and positive sub-0.1s → ms unit.

## Not done / PARK
- Did not invent a new precision policy (no global ms-always, no `< 0.1 秒` copy policy).
- Did not touch A22-N01 kind tags / read_fail / unknown classification.
- Did not add metrics, observations, unit-conversion product policy, or aggregate unit checks.
- **Residual:** `formatCreativeAssetDuration` still maps tiny positive `durationMs` via `toFixed(2)` to `"0.00 秒"`; `formatStorage` / media size paths may still round small positive bytes toward `0 MiB` / similar — out of this one-number lock.
- payment / G-04 / Decision / GPU / harness / face untouched.
- No push / PR.

## Files
- `web/lib/orafo/platform-console-number-format.ts` (new)
- `web/lib/orafo/platform-console-number-format.test.ts` (new)
- `web/lib/orafo/console-observations.ts` (wire)
- this handoff

## Vitest
```
cd web && npx vitest run lib/orafo/platform-console-number-format.test.ts lib/orafo/console-observations.test.ts lib/orafo/platform-console-value-kind.test.ts
```
**11 passed** (3 new + 3 console-observations neighbor + 5 A22-N01 value-kind neighbor).

## AC one-liner
既有非汇总数值「首次队列等待」按原单位 ms 与既定一位小数秒规则显示；正毫秒不再被舍入成合同不允许的精确零秒结论，合法 0 ms 仍显示 `0.0 秒`。

## Bans respected
No payment/G-04/Decision/GPU/Comfy/deepseek/face; no new metrics/observations/precision policy; no A22-N01 value-kind redo; no A22-N03 aggregate unit; no A21 coverage redo; no push/PR; local commit only.