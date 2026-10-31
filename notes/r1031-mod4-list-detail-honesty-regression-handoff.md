# R-1031 Track4 mod-4: #bot list+detail empty/error honesty regression

## Tip scope
Local on branch mod4/bot-list-p0b atop accept-reject df193f36c / task-status bc3223ab6 / tip-stash / mild / P1-F / P0-B. **No push.**
Regression / honesty pass on list + detail empty/error surfaces.

## Inventory
| Surface | Finding | Action |
|---|---|---|
| bot-list-honesty | 401 != 403 != empty != load-error via data-bot-list-kind / data-list-kind / data-bots-kind | **Kept**; tests strengthened (closed-set distinctness + store map) |
| bot-list-store | botListErrorResult 401/403/other | **Kept** |
| bot-list.tsx | fail banner != empty; data-goals-kind=empty != list error | **Kept** |
| bot-detail-shell | data-bot-detail-kind=shell|missing; accept-reject tip UTF-8 copy mangled to ??? | **Restored** Chinese; wired botDetailShellKind / botDetailMissingNote |
| Detail async load-error / auth | no async detail load | **PARK** — do not invent |
| Detail empty goals/tasks | list goals empty already; detail always demo task when bot present | **PARK** — do not invent empty-tasks board |
| P1-F / task-status / accept-reject | openInAgent+writeback; review!=done/blockedReason; not-wired disabled; reject target not invented; BOT_ACCEPT_REJECT_API_AVAILABLE=false | **Intact** (not regress) |

## Behavior
1. List: unauthorized / forbidden / load-error / empty / ok remain distinct; fail copy never claims empty.
2. Detail missing uses data-bot-detail-kind=missing + note that explicitly denies login/permission/list-load-fail confusion.
3. No new tips/banners; no invented reject status; no parallel board.

## Files
- web/lib/orafo/bot-list-honesty.ts (+ test)
- web/components/bot-mode/bot-detail-shell.tsx
- notes/r1031-mod4-list-detail-honesty-regression-handoff.md

## Verify
`
cd web && npx vitest run lib/orafo/bot-list-honesty.test.ts lib/orafo/bot-agent-crosslink.test.ts lib/orafo/bot-task-status-honesty.test.ts lib/orafo/bot-accept-reject-honesty.test.ts
# -> 32 passed (4 files)
`

## CLEAR-by-inventory parked
Further list/detail empty-error honesty on #bot is parked until async detail load or product-clear empty-tasks surface exists. Do not invent tips/banners, fake auth kinds on detail, or a parallel board.

## Ancestors intact
- P1-F openInAgent + review writeback (e3f859aae)
- tip-stash / mild / P0-B
- task-status honesty (bc3223ab6)
- accept-reject not-wired (df193f36c) — logic kept; UTF-8 copy restored

## Forbidden untouched
payment / G-04 / Decision / GPU / harness / invent tips/banners / invent reject status / push / parallel boards
