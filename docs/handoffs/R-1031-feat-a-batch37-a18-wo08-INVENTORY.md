# R-1031 feat-a batch-37 — A18 WO-08 home dual-mode selector INVENTORY

**Branch:** `feat-a/honesty-empty-error-20261030`
**Start tip:** `2f250ef13d7ecb2b0e6bdacd67f58ed545a9cb97` (`2f250ef13`) — batch-36 CLEAR-by-inventory
**PA tip (WO-07 routing contract source):** `abafe73d014b6791bb6601c2188866f935d40fd6` (`abafe73d0`) + PA WT `personal-agent-bot-mode-p0a` P0-A/P1-D5 (`studio-shell-mode.ts`)
**Contract cite:** `docs/handoffs/2026-10-31-personal-agent-p0a-bot-mode-switch.md` + `web/lib/orafo/studio-shell-mode.ts` (PA) — **PA WO-07 routing contract**
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835`
**WT:** `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**Track:** **A18 WO-08** — homepage dual-mode selector; tabs / selected / content / destination consistent; align PA WO-07
**No push. No PR. No rebase onto PA/Comfy.**

## How scanned
- feat-a tip: no `studio-shell-mode.ts` / `studio-shell-mode-switch.tsx` / `bot-shell.tsx`; View union has no `bot`.
- `web/app/page.tsx` home is Agent-only `StudioHome`; hash match uses bare path list (`home`…), so `#home?mode=bot` would miss and fall to unknown-link → home Agent content (label/selected/content/destination diverge if any bot deep-link arrives).
- PA WO-07 contract (P0-A + P1-D5): `StudioShellMode` agent|bot; `#home` vs `#home?mode=bot`; prefs `orafo:studio-shell-mode:v1`; `resolveBotRoute`; switch reuses `personal-mode-switch`; BotHomeEntry → `#bot`; unimplemented bot deep links →「尚未开放」.
- feat-a `personal-center.css` has track styles but **no** `button[aria-pressed]` seal / persist-note wrap from PA P1-D2/D5.

## Gaps (real)

| Surface | Finding on feat-a `2f250ef13` | Decision |
|---|---|---|
| Dual-mode tabs Agent\|Bot | Absent | **FIX** port switch aligned to PA WO-07 |
| Selected ↔ content | N/A (no switch); home always StudioHome | **FIX** Bot selected → BotHomeEntry; Agent → StudioHome |
| Content ↔ destination | `#home?mode=bot` not parsed; `#bot` → unknown-link | **FIX** hash split + resolveBotRoute + homeHashForMode |
| Consistency contract test | None | **FIX** `resolveHomeDualModeSurface` + vitest |
| PA bots API / live bot-admin | Absent on tip (batch-36 KEEP) | **do not invent** — `#bot-admin` / deeper → honest「尚未开放」on this tip |
| Labels Agent/Bot vs 全能创作/个人助手 | PA WO-07 uses Agent\|Bot on switch | **KEEP PA labels** (no divergent product invent) |

## Slice
1. Port PA WO-07 `studio-shell-mode` helpers (+ P1-D5 inspect/persist honesty; BotRoute kinds aligned; admin/local-assistant resolve kinds kept for contract, shell maps non-list → not-open UI on this tip).
2. Add `resolveHomeDualModeSurface` — tab === selected === content-mode === destination-mode.
3. `StudioShellModeSwitch` + minimal `BotShell` / `BotHomeEntry` (P0-A honesty; no bots-api).
4. Wire `page.tsx` + sidebar View `bot` + CSS seal/persist-note.
5. Vitest under `web/lib/orafo/studio-shell-mode.test.ts`.

## Out of scope / parked
- PA bots list/create/admin live API (PA ownership; batch-36).
- Payment / G-04 / Decision / GPU / harness / o6 canvas-shell.
- Push / PR / merge PA branch onto feat-a.
