# Track5 Bot desk/list empty≠err — tip handoff

- **日期**：2026-10-31 ~21:00 SGT（Asia/Singapore UTC+8）
- **分支**：`mod5/track5-bot-desk-bots-emptyerr`
- **WT**：`C:\Users\qianye\.codex\worktrees\mod5-bot-desk-bots-emptyerr-20261031\orafo`
- **base**：`3f1531cc4` (`preview/bot-integrate-20261031`；含 PA bots API + BotAdmin shell + BotDesk)
- **Outcome**：**FIX**
- **勿 push**

## Tip SHAs

| Tip | SHA |
|---|---|
| base | `3f1531cc4` |
| code+docs tip | _(filled after commit)_ |

## What changed

1. BotShell list/admin: `errorKind` → `data-list-state` / `data-bots-kind` discriminates **empty ≠ loading ≠ error ≠ unauthenticated ≠ forbidden**.
2. Reuses `bots-api` `classifyBotsError` + `BOTS_UX_COPY` (401≠403 copy).
3. BotDesk: thin `data-board-state` via `resolveBotDeskBoardState` (local board; auth stays on list shell).
4. Vitest **34/34** on focused bot suites (6 files); new/extended honesty **10/10** (3 files).

## PARK

- stub chat / mock botbot **untouched**
- no openInAgent invent
- 勿 push / no Kane / no CloudAgent / no PR