# A22-N04 - 历史行为署名不借用当前查看者

## Status: CLEAR (local tip only; no push).

Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo-wt-mod4`
Branch: `mod4/r1021-14-creation-process-share`
Prior tip: `a9eb7b05f03c0b883970d16214b37c6f15349436` (A21-N04 - kept; A20-N03 `19b377796` / A20-N01 `597c8bd05` kept)

Bot WT (read/align only; **not modified**): `C:\Users\qianye\Documents\ChatGPT\orafo-wt-mod4-bot-p0b` tip `4347c269e`
P1-F decision PARK intact - no accept/reject wiring, no Decision/G-04, no bot↔bot.

## Goal
历史活动/署名不得把当前查看者显示成原行为主体：
- 原署名只使用原回执可证明的 actor
- 切换查看者不改变原署名
- 缺历史 actor 时明确未知（不静默回落为 viewer）

## Done

### Lib
- `web/lib/orafo/historical-actor-attribution.ts` (+ vitest)
  - `resolveHistoricalActorAttribution({ provenActorId?, currentViewerId? })` → `proven` | `unknown`
  - `currentViewerId` accepted only to prove it is **never** used as fallback
  - `historicalAttributionStableAcrossViewers` / `historicalActorNeverBorrowsViewer`
  - `attributionForHistoricalActivity(record, viewer?)` for ProcessStep-shaped rows

### Creation process consumer
- `ProcessStep.actorId?` — optional original-receipt field; `isStep` accepts legacy without it
- `CreationProcessList` shows attribution label; `currentViewerId` prop never becomes the subject
- Share public step list shows the same attribution (missing → unknown)
- CSS `.workspace-activity-actor`

## Acceptance
| Point | How |
| --- | --- |
| Proven only | `provenActorId` non-empty → `kind: proven` + that id; viewer absent from label |
| No borrow viewer | Missing/blank proven + any viewer → `kind: unknown`, `borrowedViewer: false`, label 行为主体未知（不借用当前查看者） |
| Viewer switch stable | Same proven field + viewer A/B → identical attribution |
| UI honesty | CreationProcessList / share preview render `data-attribution-kind` + label; viewer id not in markup |

## Tests
`npx vitest run lib/orafo/historical-actor-attribution.test.ts lib/orafo/creation-process-render.test.ts lib/orafo/creation-p1f-readonly-handoff.test.ts lib/orafo/home-studio-paw-handoff.test.ts lib/orafo/minimal-task-graph.test.ts` (from `web/`)

## Avoided (untouched)
- Bot WT / P1-F decision surface / accept-reject
- payment / G-04 / Decision / GPU / harness / bot↔bot
- invent full identity / ACL / audit product; no backend actor projection expansion
- push / PR
