# R-1031 Track B A22-N01 — param value kind honesty

## Ticket
A22-N01 — 单个参数值的配置／估算／实测类别诚实化（≠ A21-N01）

## Verdict
**THIN_SLICE**

## Tip
Local tip on `trackb/empty-loading-fail-2026-10-30` (base `e66c181cd`); resolve with `git rev-parse HEAD`.

## Parameter chosen
**参数台 Preview · 首次队列等待**（selected-run first queue wait）

Evidence leak before fix: Preview already received `observation` but never used it; call site collapsed observation **read_fail** (`data.observations == null`) and **missing-from-sample** into the same `observation === undefined`, so缺来源 vs 读取失败不可辨, and no kind tag prevented silent empty from looking like “no wait / measured zero”.

## Scope done
- Pure helper `web/lib/orafo/platform-console-value-kind.ts`: `ParamValueKind = configured|estimate|measured|unknown|read_fail` with Chinese labels; `selectedRunQueueWaitValue` classifies pending / read_fail / unknown (no row or no credible receipt) / measured (only with safe non-negative millis + known `queueKind`). Never labels 实测 without receipt; never invents measured zero.
- Wire Preview: pass `observationsStatus` (`pending` | `read_fail` | `ok`); render one `首次队列等待` line with `data-value-kind` + `【kind】` display. Existing chrome copy (打开项目 / empty) unchanged.
- Vitest for kind distinction + no false measured.

## Not done / PARK
- Did not expand A21-N01 sample-coverage files; no new observation source / collector.
- Other parameter surfaces (video duration request vs measured length, fee estimate vs ledger, ModelStatus usage) left alone — only this one Preview parameter.
- `configured` / `estimate` kinds exist on the shared type for reuse; this slice's queue-wait path only emits measured|unknown|read_fail.
- No push / PR.

## Files
- `web/lib/orafo/platform-console-value-kind.ts` (new)
- `web/lib/orafo/platform-console-value-kind.test.ts` (new)
- `web/components/platform-console.tsx` (wire)
- this handoff

## Vitest
```
cd web && npx vitest run lib/orafo/platform-console-value-kind.test.ts
```
**5 passed**. Neighbor smoke (sample-coverage + platform-console): 20 passed total.

## AC one-liner
参数台 Preview 的「首次队列等待」按可证明观测区分为实测／未知／读取失败；无可信观测不得显示实测或实测零；缺来源与读取失败可辨。

## Bans respected
No payment/G-04/Decision/GPU/Comfy/deepseek/face; no A21-N01 redo; no push/PR; local commit only.