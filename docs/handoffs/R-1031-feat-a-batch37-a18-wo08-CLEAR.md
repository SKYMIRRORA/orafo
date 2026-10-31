# R-1031 feat-a batch-37 — A18 WO-08 home dual-mode selector CLEAR

**Branch:** `feat-a/honesty-empty-error-20261030`
**Track:** **A18 WO-08** — homepage dual-mode selector; tabs / selected / content / destination consistent
**Start tip:** `2f250ef13d7ecb2b0e6bdacd67f58ed545a9cb97` (`2f250ef13`)
**Result tip (feat slice):** `413cdb3ea8ac706c67c10477a6573664f28f405e` (`413cdb3ea`)
**PA tip (WO-07 contract source):** `abafe73d014b6791bb6601c2188866f935d40fd6` (`abafe73d0`) + PA WT `personal-agent-bot-mode-p0a`
**Contract cite:** `docs/handoffs/2026-10-31-personal-agent-p0a-bot-mode-switch.md` + PA `web/lib/orafo/studio-shell-mode.ts` (P0-A / P1-D5)
**Inventory:** docs/handoffs/R-1031-feat-a-batch37-a18-wo08-INVENTORY.md
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835` · WT `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**Outcome:** **CLEAR** (thin slice landed)
**No push. No PR. No rebase onto PA/Comfy.**

## Summary
feat-a had no Agent|Bot home dual-mode; bare `hash === 'home'` missed `#home?mode=bot` (unknown → Agent content). Ported PA WO-07 routing contract helpers + Agent|Bot switch; wired home/bot views so label / selected / content / destination agree. Bot deep surfaces stay honest-pending (PA owns bots API — not invented on feat-a).

### Fixed / landed
1. **`studio-shell-mode.ts`** — PA WO-07 prefs/hash/`resolveBotRoute` + A18 `resolveHomeDualModeSurface` / `homeDualModeIsConsistent`.
2. **`studio-shell-mode-switch.tsx`** — Agent|Bot `aria-pressed` switch + persist fail-only note (P1-D5).
3. **`bot-shell.tsx`** — thin `BotHomeEntry` + `BotShell` (list/admin/detail/local-assistant → pending honesty; `not-open` → 尚未开通). No bots-api.
4. **`page.tsx`** — View `bot`; hash uses `splitHashRoute` + `resolveBotRoute` / `shellModeFromHash` / `homeHashForMode`; `applyShellMode`; home renders BotHomeEntry vs StudioHome+switch; `#bot*` → BotShell.
5. **`personal-center.css`** — P0-A seal selected + P1-D5 persist-note wrap.
6. **`studio-sidebar.tsx`** — StudioView includes `bot`.

### Consistency contract (aligned PA WO-07)
| selected | label | content | destination |
|----------|-------|---------|-------------|
| agent | Agent | agent-studio | `#home` |
| bot | Bot | bot-entry | `#home?mode=bot` |

## Files
- web/lib/orafo/studio-shell-mode.ts
- web/lib/orafo/studio-shell-mode.test.ts
- web/components/studio-shell-mode-switch.tsx
- web/components/bot-shell.tsx
- web/components/personal-center.css
- web/components/studio-sidebar.tsx
- web/app/page.tsx
- docs/handoffs/R-1031-feat-a-batch37-a18-wo08-INVENTORY.md
- docs/handoffs/R-1031-feat-a-batch37-a18-wo08-CLEAR.md

## Vitest
```
cd web; npx vitest run lib/orafo/studio-shell-mode.test.ts
```
**15 passed / 0 failed** (11 PA WO-07 prefs/route + 4 A18 WO-08 consistency).

## KEEP / parked
- PA bots API / Bot Admin real shell / bot-chat-workspace — PA ownership; feat-a shows pending honesty only.
- Batches 17–36 KEEP; Standing PARK; forbidden (G-04, payments, GPU, deepseek-harness, o6 canvas conflict).
- Full Bot list/detail UX waits PA merge — not a Track A invent.

## Blockers
None for WO-08 consistency slice. Residual: live Bot list needs PA bots-api merge (out of scope; honesty pending is intentional).

<details>
<summary>tip SHA</summary>

413cdb3ea8ac706c67c10477a6573664f28f405e

</details>
