# A18 WO-07 — #home Agent↔Bot mode/route contract (PA Bot WT)

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: C:\\Users\\qianye\\Documents\\ChatGPT\\orafo\\.local\\personal-agent-bot-mode-p0a
- Branch: codex/personal-agent-bot-mode-p0a
- Baseline HEAD before this slice: cbd352245 (bot-acceptances live)
- Align tip (feat-a WO-08 CLEAR stamp): 7d0c54358 → feat slice 413cdb3ea (home dual-mode consistency)
- PA contract source already on tip ancestry: prefs / hash / 
esolveBotRoute / switch / page wiring from P0-A+P1-D5 (bafe73d0+)
- **Local only. No push. No PR. No GitHub #18. No BotDetailShell edit. No Decision/G-04. No bot↔bot messaging.**

## Outcome: **FEAT** (thin fill; not CLEAR-by-inventory alone)

Inventory on cbd352245 already had the live route/mode wiring feat-a WO-08 ported from PA:
- studio-shell-mode.ts prefs + splitHashRoute / shellModeFromHash / homeHashForMode / 
esolveBotRoute (incl. PA supervise kinds)
- studio-shell-mode-switch.tsx, BotHomeEntry / BotShell, page.tsx #home / #bot* / pplyShellMode

**Gap vs feat-a 413cdb3ea / stamp 7d0c54358:** missing explicit consistency helpers 
esolveHomeDualModeSurface + homeDualModeIsConsistent and their vitest block. Thin FEAT added those **without** dual-editing against feat-a tip (kept PA supervise routes; did not rewrite feat-a files).

## Consistency contract (aligned feat-a WO-08 ↔ PA WO-07)

| selected | label | content | destination |
|----------|-------|---------|-------------|
| agent | Agent | agent-studio | #home |
| bot | Bot | bot-entry | #home?mode=bot |

Deep links #bot / #bot-admin / #bot-admin/supervise* remain via 
esolveBotRoute (unchanged).

## Files

- web/lib/orafo/studio-shell-mode.ts — add HomeDualMode surface helpers (extend; keep supervise)
- web/lib/orafo/studio-shell-mode.test.ts — +5 consistency / deep-route guard tests
- web/app/page.tsx — pplyShellMode + home content branch use 
esolveHomeDualModeSurface
- web/components/studio-shell-mode-switch.tsx — labels from surface helper
- docs/handoffs/2026-10-31-personal-agent-wo07-home-agent-bot-route-contract.md — this note

## Vitest

`
cd web; npx vitest run lib/orafo/studio-shell-mode.test.ts
`

**17 passed / 0 failed** (12 prior prefs/route + 5 WO-07/WO-08 consistency).

## Align note

- Read feat-a CLEAR 7d0c54358 / feat 413cdb3ea; reused their surface helpers verbatim in spirit; PA owns supervise + live bots wiring so helpers were **appended**, not a conflict rewrite of the same tip tree.
- 7d0c54358 is **not** an ancestor of this branch (feat-a parallel); alignment is by contract reuse, not merge.

## Out of scope

- Push / PR / #18
- BotDetailShell edit (deferred)
- Decision / G-04 / bot↔bot messaging
- Inventing new bot deep surfaces beyond existing resolveBotRoute

<details>
<summary>tip SHA</summary>

feat `5fe6b35d35a7a79a48ba83be48b964f2d4686689` · docs tip `34afea0576908fdd5f5e53ba60ad8a571e55c06f`

</details>
