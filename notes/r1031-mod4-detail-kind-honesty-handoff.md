# R-1031 Track4 mod-4: detail load kinds honesty (401≠403≠missing)

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: C:\Users\qianye\Documents\ChatGPT\orafo-wt-mod4-bot-p0b
- Branch: mod4/bot-list-p0b
- Baseline tip: 3daee93c0
- **Knife**: detail (not admin-create, not idle)
- Local only. **No push.**

## Inventory

| Surface | Finding | Action |
| --- | --- | --- |
| `#bot-admin` / `bot-admin-unavailable.tsx` | Honest「尚未开放」; PA P1-D owns real admin | **Kept** — do not duplicate PA bot-admin |
| page View `bot-admin` | routes to `BotAdminUnavailable` | **Kept** |
| List CTA「新建目标」 | placeholder `onCreateGoal={()=>{}}`; invent goals board forbidden | **Not** createBot wire |
| `botsApi.create` POST | exists in bots-api.ts | Track4 has **no** create-bot CTA on admin/list → skip admin-create knife |
| `loadBotForDetail` | already returns missing / unauthorized / forbidden / load-error | **Kept** |
| `bot-detail-shell` | collapsed all non-ok → missing copy | **Wired** thin honesty |
| P1-F / accept-reject / localMockResultRef / list API-first | intact | **Kept** |

## Behavior

1. `data-bot-detail-kind`: `loading` | `shell` | `missing` | `unauthorized` | `forbidden` | `load-error`
2. Status copy via `botDetailStatusNote` — 401 ≠ 403 ≠ missing ≠ load-error
3. Presence helper `botDetailShellKind(bot)` remains shell|missing only (auth from load mapper)
4. No fake create success; no invent reject API; no invent goals/admin UI

## Files

- `web/lib/orafo/bot-list-honesty.ts` (+ test) — `botDetailKindFromLoadStatus` / `botDetailStatusNote`
- `web/components/bot-mode/bot-detail-shell.tsx` — surface load kinds
- `web/lib/orafo/bot-list-store.test.ts` — loadBotForDetail 401≠403≠load-error≠missing
- `notes/r1031-mod4-detail-kind-honesty-handoff.md`

## Verify

```
cd web && npx vitest run lib/orafo/bot-list-honesty.test.ts lib/orafo/bot-list-store.test.ts lib/orafo/bots-api.test.ts lib/orafo/bot-accept-reject-honesty.test.ts lib/orafo/bot-task-status-honesty.test.ts lib/orafo/bot-agent-crosslink.test.ts
# 6 files / 47 passed
```

## Next / parked

- Admin-create CTA: still no Track4-owned create-bot surface (PA owns `#bot-admin`); list「新建目标」≠ createBot
- Idle until product-clear create-bot CTA on Track4 or further honesty gap
- Assist preview integrate if asked

## Forbidden untouched

payment / G-04 / Decision / GPU / harness / fake create success / invent reject API / invent goals board / full bot-admin / push
