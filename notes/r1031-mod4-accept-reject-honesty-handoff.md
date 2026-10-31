# R-1031 Track4 mod-4: #bot ?????????accept/reject?

## Tip scope
Local on `mod4/bot-list-p0b` atop task-status honesty `bc3223ab6` / tip-stash / mild / P1-F / P0-B. **No push.**
User actions ????(approve) / ????(reject) on review tasks ? honesty only.

## Inventory
| Surface | Finding | Action |
|---|---|---|
| `bot-detail-shell` | writeback + openInAgent only; **no** ??/?? UI | **Extend** same task section |
| `bot-task-status-honesty` | review?done; writeback empty/error | Kept; do not regress |
| `bot-agent-crosslink` | no accept/reject API | Untouched |
| Real accept/reject HTTP | **none** | Buttons **disabled** + `data-accept-reject-kind=not-wired` |
| Parallel board / tips | forbidden | Not invented |

## Behavior
1. No real API ? `BOT_ACCEPT_REJECT_API_AVAILABLE=false`: ??/?? **disabled** + Chinese not-wired copy; click path returns `not-wired` and **never** changes status (no fake success / no silent success-looking no-op).
2. When API later exists: helper distinguishes `empty` ? `error` ? `success` via `data-accept-reject-kind` (same honesty pattern as writeback / list).
3. Visible only when `task.status === "review"` (???) ? after local writeback stub, not a parallel board.
4. Status alignment (mod-5):
   - approve ? **done** (product-clear; helper ready under `forceApiAvailable`)
   - reject ? blocked | failed | planned **not** product-clear in notes ? success path returns honest **empty** (no invented status) until product decides

## Files
- `web/lib/orafo/bot-accept-reject-honesty.ts` (+ vitest)
- `web/components/bot-mode/bot-detail-shell.tsx`
- `web/components/bot-mode/bot-list.css`
- `notes/r1031-mod4-accept-reject-honesty-handoff.md`

## Verify
```bash
cd web && npx vitest run lib/orafo/bot-accept-reject-honesty.test.ts lib/orafo/bot-task-status-honesty.test.ts lib/orafo/bot-agent-crosslink.test.ts lib/orafo/bot-list-honesty.test.ts
```

## CLEAR-by-inventory parked
Further accept/reject work on #bot detail is parked until a real API or product-clear reject target lands. Do not invent tips/banners, fake success, or a parallel board.

## Ancestors intact
- P1-F openInAgent + review writeback
- task-status honesty (review?done, blocked+blockedReason, writeback empty/error kinds)

## Forbidden untouched
payment / G-04 / Decision / GPU / harness / full mod-5 board / #bot-admin / invent tips/banners / push / PR
