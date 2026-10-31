# A20-N03 — 最小任务链持久合同与恢复

## Status: CLEAR (local tip only; no push). A21-N04 not started.

Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo-wt-mod4`
Branch: `mod4/r1021-14-creation-process-share`
Prior tip: `597c8bd050267d9182576cd16682a43c0096d772` (A20-N01 — kept)

## Goal
Thin honesty knife for minimal task-graph persist + restore (A14-03 / A20-N03):
- Persist a **readable** minimal task graph for one existing work type (`image`)
- Restore with **original chain + node IDs** (never mint new random IDs pretending same chain)
- Distinguish 要求 / 推断 / 默认 / 待问 / 缺材料; do not invent missing materials
- empty ≠ fail; persist failure must not fake success; **no dispatch**

## Done

### Lib
- `web/lib/orafo/minimal-task-graph.ts` (+ vitest)
  - `buildMinimalTaskGraph` — from `WorkSheet` (image only); clarify→deliver when asks/missing
  - `persistMinimalTaskGraph` / `restoreMinimalTaskGraph` — localStorage `orafo:minimal-task-graph:v1`
  - `syncImageMinimalTaskGraph` — upsert keeping prior role IDs on same `chainId`
  - Provenance: `requirement` | `inferred` | `default` | `ask` | `missing`
  - `dispatched: false` always; forged dispatch rejected by parse
  - empty restore `{ ok:true, empty:true }`; corrupt ≠ empty; persist fail returns `saved:false`

### PAW wire
- `web/components/assistant/personal-agent-workspace.tsx`
  - `WorkSheetNote` takes `chainId={turn.id}`
  - For `image` sheets, syncs minimal graph; shows honesty note only on persist/corrupt failure
  - Does not trigger prepare/admit/Production

## Acceptance
| Point | How |
| --- | --- |
| Graph readable | Persist → restore returns same `chainId`, nodes, inputVersion, details, checks |
| Original IDs | Re-sync / rebuild with `previous` reuses clarify/deliver UUIDs |
| Provenance | locked user_turn→requirement; policy→inferred; defaults→default; ask/missing separate |
| empty ≠ fail | Missing chain → empty success; corrupt → explicit fail |
| No fake persist | Quota/storage fail → `persist_failed` + message; UI note; no dispatch |

## Tests
`npx vitest run lib/orafo/minimal-task-graph.test.ts` (from `web/`)

## Avoided (untouched)
- payment / G-04 / Decision / GPU / harness
- Bot P1-F / bot↔bot PARK
- push / invent full orchestration or generic task platform
- A21-N04 (parent dispatches next)
- Non-image work kinds (unsupported, not invented)

## Bot PARK
Do not open Bot worktrees for this wake.
