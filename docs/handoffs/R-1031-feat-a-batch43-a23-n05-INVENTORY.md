# R-1031 feat-a batch-43 — A23-N05 local stop-waiting ≠ remote cancel INVENTORY

**Branch:** `feat-a/honesty-empty-error-20261030`
**Track:** **A23-N05** — 本地停止等待 ≠ 远端取消
**Start tip:** `52c97b103f33dd21546bb0a45283b8e81c5c9738` (`52c97b103`) — batch-42 A23-N01 CLEAR stamp
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835` · WT `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**Asia/Singapore:** 2026-10-31 ~22:35+08
**No push. No PR.**

## Goal
Local stop-waiting (user stopped waiting / UI abort of wait state) must **not** be equated with remote cancel (server-side job cancel). Honest distinction in state, copy, and APIs/helpers. Download expansion **PARK KEEP**. Forbidden zones unchanged (G-04/Decision, payments, GPU, deepseek-harness, o6 canvas).

## Surfaces scanned

| Area | Paths | Finding |
|---|---|---|
| Creation skill wait abort | `creation-skill-run.ts` | **KEEP** — `aborted` copy: 已停止等待…没有取消或重新发送; `checkAbort` / `bounded` throw aborted only; no cancel POST |
| Creation skill panel UI | `creation-skill-panel.tsx` | **KEEP** — button「停止等待并关闭」while busy; closes wait, does not claim remote cancel |
| Novel wait abort | `novel-runtime.ts` / `novel-workflow.ts` | **KEEP** — AbortError「已停止等待…」; remote `cancelled` uses separate「已取消」path via `cancelNovelText` |
| Help contract | `docs/help/articles/scripts-and-skills.md` | **KEEP** — 「停止等待并关闭」只结束本次等待; 取消操作另走提交取消 |
| Explicit remote cancel API | `runtime.ts` `cancelRun` → POST `/runtime/runs/{id}/inputs` kind=cancel | **KEEP** — real remote cancel helper; callers (workbench cancelRuns / xiaopai cancel_run) intentional |
| Personal agent control | `personal-agent-runtime.ts` `controlRun(..., 'cancel')` | **KEEP** — explicit control kind; state `cancel_requested` / `cancelled` labeled separately from wait abort |
| Film / creative / export cancel | `film-export.ts` / `creative-tools.ts` / `layer-animation` / uploads | **KEEP** — explicit `/cancel` POSTs; not wait-abort paths |
| Film-long local stop | `film-long` + dispatch tests | **KEEP** — local stop retained through read-only recovery; not labeled as remote cancel |
| http transport abort | `http.ts` | Adjacent — `signal.aborted` → DOMException「请求已取消」; transport wording, park |
| Xiaopai planner abort | `xiaopai-planner.ts` | Adjacent GAP — abort copy「小拍已停止」ok-ish, but abort path still POSTs cancel + equates `state===cancelled` with abortError; park this bat |
| Script assistant abort | `script-assistant.ts` | Adjacent GAP — same pattern as canvas-assistant (`创作已取消` + cancel-on-abort); park this bat |
| Workbench AI job cancel | `workbench.tsx` `cancelJob` / `cancelRuns` | Mixed — script path already「已停止等待…」; generation cancelJob「已取消生成」is explicit cancel UI; park deeper copy audit |
| **Canvas assistant wait abort** | `canvas-assistant.ts` | **GAP** — `abortError()` message「创作已取消」used for (1) `signal.aborted` / stillCurrent leave, (2) `current.state === "cancelled"`, and (3) after auto POST cancel on local abort. Local stop-waiting is equated with remote cancel in copy + behavior; tests assert cancel-on-abort |

## Gap (actionable honesty thin slice)
No shared `web/lib/orafo/` helper names local stop-waiting vs remote cancel. Canvas assistant is the sharpest conflation: one AbortError string for both, and local wait abort auto-POSTs cancel. Align wait-abort with creation-skill / help: stop waiting ends local wait only; remote cancel stays on explicit cancel APIs.

## Slice
1. Pure helper `local-stop-vs-remote-cancel.ts` — kinds, distinct Chinese copy, `classifyWaitEnd`, factory errors.
2. Wire `canvas-assistant.ts`: signal/stillCurrent abort → local stop-waiting (no cancel POST); `run.state === "cancelled"` → remote cancel error/copy.
3. Vitest: helper unit + canvas-assistant wire (abort message; no `/inputs` cancel on local stop; remote cancelled distinct).

## Out of scope / parked
- Download poster / conversation / workbench entry expansion — PARK KEEP
- script-assistant / xiaopai-planner adjacent cancel-on-abort (same helper reusable; not wired this bat)
- http.ts「请求已取消」transport wording
- G-04/Decision, payments, GPU, deepseek-harness, o6 canvas, push/PR
- Do **not** start A24-N01 or A24-N06
