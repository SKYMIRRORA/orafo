# R-1031 feat-a batch-42 - A23-N01 structural contract break ≠ legal empty INVENTORY

**Branch:** feat-a/honesty-empty-error-20261030
**Track:** **A23-N01** - 结构违约响应 ≠ 合法空态
**Start tip:** 882b173cf8e3ad7c3228991b8eddfdbfebd560bf (882b173cf) - batch-41 A22-N06 CLEAR stamp
**Machine:** 583d2104-269e-477d-9cd5-7954f6caa835 · WT C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt
**Asia/Singapore:** 2026-10-31 ~22:20+08
**No push. No PR.**

## Goal
A structurally invalid / contract-violating 200 response must **not** be presented as a legitimate empty success. Honest distinction: empty vs error vs loading; schema/contract break → error (or blocked), not empty success. Download expansion **PARK KEEP**. Forbidden zones unchanged (G-04/Decision, payments, GPU, deepseek-harness, o6 canvas).

## Surfaces scanned

| Area | Paths | Finding |
|---|---|---|
| True-empty UI gate | runs-show-true-empty.ts (+ PAW / CIP / creative-source / asset-trash / collaboration) | KEEP - UI only; assumes caller already separated load error from zero-count |
| CIP load honesty | cip-load-honesty.ts / cip-select-honesty.ts | KEEP - 401≠403≠generic; true-empty gated; not top-level list shape |
| AgentStudio projects | agent-studio-projects-honesty.ts | KEEP - transport classify; list still depends on listProjectRows |
| Asset catalog load | asset-catalog-load-honesty.ts / asset-catalog.ts | KEEP for transport; trash path already !Array.isArray(page.items) throws |
| Personal agent parse | personal-agent-runtime.ts | KEEP - conversation list / detail throw PersonalRuntimeError when not array / wrong shape |
| A22-N06 late-reply | active-chat-reply-isolation.ts | KEEP - wrong-target drop, not payload shape |
| **listRunsPage** | runtime.ts | **GAP** - OpenAPI RuntimeRunList.required: ["runs"], but missing runs collapses via body.runs ?? [] to legal empty; non-array when defined already throws |
| **getCapabilities** | runtime.ts | **GAP** - OpenAPI required capabilities, but body.capabilities ?? [] treats missing/null as empty catalog; no Array.isArray gate |
| listProjectRows | projects.ts | Adjacent GAP - body.projects ?? [] vs ProjectPage required projects (park; same helper reusable) |
| platform-console | platform-console.ts | Adjacent - projects/runs/items ?? [] with null-on-transport-fail; leave (not this knife) |
| director loadBoxes | director-stage.ts | Adjacent localStorage - malformed → []; not HTTP 200 contract |
| starred skills parse | composer-picks.ts | Intentional prefs degrade to empty; not HTTP list contract |

## Gap (actionable honesty thin slice)
OpenAPI already requires top-level array fields (runs, capabilities). Parsers still treat **missing** required arrays as successful empty collections, so UI true-empty copy / "no capabilities" can flash for a contract-breaking 200. Need a pure helper that classifies required array fields: legal empty array vs contract break (missing / null / non-array), then wire the runtime list + capabilities readers.

## Slice
1. Pure helper `web/lib/orafo/structural-response-contract.ts` - `readRequiredArrayField` / `isContractArrayOk` (empty array ok).
2. Wire `listRunsPage` + `getCapabilities` in `runtime.ts` to throw on !ok (incomplete-receipt Chinese copy); legal [] still succeeds.
3. Vitest: helper unit + pagination extensions + runtime-wire smoke.

## Out of scope / parked
- Download poster/conversation/workbench entry expansion - PARK KEEP
- listProjectRows / platform-console adjacent ?? [] (helper reusable; not wired this bat)
- Enum fallback inside legal responses (A23-N03)
- G-04/Decision, payments, GPU, deepseek-harness, o6 canvas, push/PR
- Do **not** start A23-N05
