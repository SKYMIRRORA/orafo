# AUDIT — Track5 Bot desk/list empty≠loading≠error; 401≠403

| Field | Value |
|---|---|
| Date | 2026-10-31 ~21:00 SGT (Asia/Singapore UTC+8) |
| Machine | DESKTOP-E66ZZ2F (`583d2104-269e-477d-9cd5-7954f6caa835`) |
| WT | `C:\Users\qianye\.codex\worktrees\mod5-bot-desk-bots-emptyerr-20261031\orafo` |
| Branch | `mod5/track5-bot-desk-bots-emptyerr` |
| Base | `preview/bot-integrate-20261031` HEAD `3f1531cc4` (contains PA GET/POST `/bots` client + BotAdmin shell lineage + BotDesk module + BotDetailShell) |
| PA bots API tip | `f04bf09dc` (ancestor via integrate) |
| BotAdmin shell tip | `abafe73d0` / integrate cherry `41b2aa89b` |
| Prior idle docs | `1f50f3f85` (PA-align CLEAR) |
| Protocol | LOCAL tip only — **勿 push** / no CloudAgent / no PR / no Kane ping |
| Outcome | **FIX** |

## Gap found (vs prior IDLE inventory)

Prior PA-align IDLE (`1f50f3f85`) correctly kept BotDesk stub chat / mock botbot PARK and noted live list+create on BotShell. Residual honesty gap on the **live list surface that feeds desk/detail**:

| Surface | Before | After |
|---|---|---|
| `resolveBotAdminListState` | `error` collapsed 401+403 (copy-only diff) | `unauthenticated` ≠ `forbidden` ≠ `error` ≠ `empty` ≠ `loading` |
| `useBotsList` | stored copy string only | tracks `errorKind` via `classifyBotsError`; clears rows on fail |
| BotShell list/admin | `data-list-state="error"` for both auth fails | `data-list-state` + `data-bots-kind` carry distinct kinds |
| BotDesk taskboard | empty / missing-id / local error present; no single board-state hook | `resolveBotDeskBoardState` + `data-board-state` / `data-board-error-kind="local"` |

## Files touched

| Path | Change |
|---|---|
| `web/lib/orafo/bot-admin-list.ts` | UI states + `errorKind` discrimination; reuse `BOTS_UX_COPY` |
| `web/lib/orafo/bot-admin-list.test.ts` | empty/loading/error + 401≠403 + precedence |
| `web/components/bot-shell.tsx` | `errorKind` plumbing; `data-bots-kind` |
| `web/lib/orafo/bot-desk-board-state.ts` | thin local board phase helper |
| `web/lib/orafo/bot-desk-board-state.test.ts` | missing-id≠empty≠ready≠error |
| `web/components/bot/bot-desk.tsx` | `data-board-state` / local error kind attrs |

## Vitest

Focused bot honesty suites (node vitest 5.0.4):

- **6 files / 34 passed** — `bot-admin-list`, `bot-desk-board-state`, `bots-api`, `bot-list-honesty`, `bot-goal-task`, `bot-admin-create`

Narrow new/extended only: admin-list + desk-board-state + bots-api = **10 passed / 3 files**.

## PARK KEEP (untouched)

- stub chat / `createMockBotBotThread` / botbot messaging — **no invent**
- openInAgent / resultRef — **no invent** (mod-4)
- payment / G-04 / Decision / GPU / harness / xiaopai — out of scope
- no push / no PR / no CloudAgent / no Kane ping

## Confirm

勿 push.