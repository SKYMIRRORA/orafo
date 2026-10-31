# P0-A Bot 模式开关（personal-agent）

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: C:\\Users\\qianye\\Documents\\ChatGPT\\orafo\\.local\\personal-agent-bot-mode-p0a
- Branch: codex/personal-agent-bot-mode-p0a tracking gitea/master
- Baseline HEAD: 9b304d8fd
- **Local only. No push. No PR. No GitHub #18 merge.**

## Scope shipped

| Item | Status |
| --- | --- |
| #home Agent|Bot switch (clean, no tip/banner) | Done — StudioShellModeSwitch reuses personal-mode-switch (personal-center.css / design-std §20) |
| Prefs survive refresh | Done — orafo:studio-shell-mode:v1 localStorage via studio-shell-mode.ts |
| Hash mode= | Done — #home?mode=bot / #home for agent; deep-link + stored prefs |
| #bot honest shell | Done — placeholder「列表即将接入」(not P0-B list) |
| Unimplemented deep links | Done — #bot/:id, #bot-admin… →「尚未开放」, no white screen |
| Vitest prefs | Done — 6 passed |
| Invented ModeSwitch CSS | **Deleted** — no studio-shell-mode.css / no new tokens |

## Out of scope (unchanged)

- P0-B bot list / P0-C task board / P1 admin
- payment / G-04 / Decision / GPU / harness
- DeletionMarker / cross-device (WAITING)
- GitHub #18 merge / any push

## Files

| Path | Change |
| --- | --- |
| web/lib/orafo/studio-shell-mode.ts | prefs + hash/route helpers |
| web/lib/orafo/studio-shell-mode.test.ts | 6 unit tests |
| web/components/studio-shell-mode-switch.tsx | switch UI on personal-mode-switch |
| web/components/bot-shell.tsx | #bot shell + not-open + BotHomeEntry |
| web/app/page.tsx | hash wiring, shellMode state, home/bot render |
| web/components/studio-sidebar.tsx | View union includes ot |
| docs/handoffs/2026-10-31-personal-agent-p0a-bot-mode-switch.md | this handoff |

## Verify (desk)

1. Open studio → #home → Agent|Bot switch clickable; **no** persistent tip under switch.
2. Select Bot → refresh → still Bot (#home?mode=bot or stored prefs).
3. Bot home →「进入助手」→ #bot shell with「列表即将接入」.
4. Open #bot/any-id or #bot-admin →「尚未开放」page, not blank/404 fail.
5. Switch back to Agent → creation home restored.

## Vitest

`
cd web
npx vitest run lib/orafo/studio-shell-mode.test.ts
# 6 passed
`

## Tip text for orafo管理员

P0-A **FEAT** Bot 模式开关（local only, **no push**）: baseline 9b304d8fd. #home Agent|Bot switch (reuse personal-mode-switch, no invented CSS/tokens, no tip banner); localStorage prefs survive refresh; #bot honest shell; #bot/:id / #bot-admin →「尚未开放」. vitest studio-shell-mode **6 pass**. No P0-B/P0-C. #18 勿合. Tip SHA = git log -1 --format=%H after commits.
