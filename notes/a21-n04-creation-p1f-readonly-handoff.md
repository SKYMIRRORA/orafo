# A21-N04 — 创作上下文→既有 P1-F 入口只读交接

## Status: CLEAR (local tip only; no push).

Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo-wt-mod4`
Branch: `mod4/r1021-14-creation-process-share`
Prior tip: `19b377796e476ca080dfe39ea2e8f22dbe539ab3` (A20-N03 — kept; N01 `597c8bd05` kept)

Bot WT (read/align only; **not modified**): `C:\Users\qianye\Documents\ChatGPT\orafo-wt-mod4-bot-p0b` tip `4347c269e`
P1-F decision PARK intact — no accept/reject wiring, no Decision/G-04, no bot↔bot.

## Goal
创作上下文 → 既有 P1-F `openInAgent` / `#projects?taskId=` **只读交接**：
- 真实关联 only（explicit taskId / task-scoped openInAgent / resultRef）
- **不猜配**（chainId 绝不当作 taskId）
- **不发决定**（no approve/reject）

## Done

### Lib
- `web/lib/orafo/creation-p1f-readonly-handoff.ts` (+ vitest)
  - Deep-link contract aligned with Bot `bot-agent-crosslink` (`#projects?taskId=`, prefer `openInAgent` when task-scoped)
  - `resolveCreationP1FReadonlyHandoff` → `linked` | `missing` | `not-wired`
  - Explicit association store `orafo:creation-p1f-assoc:v1` (write refuses empty / not-wired)
  - `creationP1FDecisionsParked()` / `creationP1FMissingIsNotFakeLink()`

### PAW
- `web/components/assistant/personal-agent-workspace.tsx` `WorkSheetNote`
  - Reads association for `chainId`; shows read-only deep link when `linked`
  - `not-wired` honesty note; `missing` stays quiet (≠ fake link)
  - No accept/reject UI

### page.tsx
- Strip `?query` from hash path so `#projects?taskId=` still opens projects (same P1-F contract as Bot WT)

## Acceptance
| Point | How |
| --- | --- |
| Real link | Explicit taskId or task-scoped openInAgent → `#projects?taskId=` |
| No guess-match | `resolveCreationP1FHandoffForChain(chainId)` with empty store → `missing`; chainId never auto-used as taskId |
| No decisions | Lib parks accept/reject; PAW has no decision send |
| Honesty | missing / not-wired → `href: null` + copy; missing ≠ fake link |

## Tests
`npx vitest run lib/orafo/creation-p1f-readonly-handoff.test.ts lib/orafo/home-studio-paw-handoff.test.ts lib/orafo/minimal-task-graph.test.ts` (from `web/`)

## Avoided (untouched)
- Bot WT / P1-F decision surface / accept-reject
- payment / G-04 / Decision / GPU / harness / bot↔bot
- invent matching unrelated ids
- push / PR
