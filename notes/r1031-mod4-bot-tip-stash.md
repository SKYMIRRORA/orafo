# R-1031 Track4 mod-4: #bot tip stash / adjacent honesty

## Tip
Local on `mod4/bot-list-p0b` atop mild polish `4fac451e0` / P1-F `e3f859aae` / P0-B `e69253aba`. **No push.** Decision via orafo管理员.

## Inventory (bot-mode only)
| Surface | Finding | Action |
|---|---|---|
| `bot-list.tsx` header subtitle | Product identity「派发、监督与验收…」 | **Kept** (not tip banner) |
| `bot-list` empty / fail / loading | `data-bot-list-kind` / `data-list-kind` / `data-bots-kind` + goals empty | **Kept** honesty |
| `bot-list` admin link | 「Bot 管理（尚未开放）」 | **Kept** honesty label |
| `bot-detail-shell` persistent p | mod-5 / P1-F teaching chrome | **Stashed** → `<details class="bot-detail-scope">` summary「本页范围」 |
| `bot-detail-shell` missing | `data-bot-detail-kind=missing` + status copy | **Kept** |
| `bot-detail-shell` task h2 | 「示范任务」teaching label | **Thinned** →「任务」(P1-F CTAs unchanged) |
| `bot-admin-unavailable` | PA P1-D roadmap teaching | **Thinned** →「尚未开放。」; `data-bot-admin-kind=unavailable` **Kept** |
| CSS tip/banner classes | none beyond comment | n/a |

## Adjacent honesty
No further bot-mode honesty gap with evidence (kinds already cover loading/empty/ok/load-error/401/403; detail missing; admin unavailable). **CLEAR-by-inventory parked** — do not invent.

## Forbidden untouched
payment / G-04 / Decision / GPU / harness / mod-5 board / #bot-admin real UI / push

## Verify
```bash
cd web && npx vitest run lib/orafo/bot-list-honesty.test.ts lib/orafo/bot-agent-crosslink.test.ts
```

## Files
- `web/components/bot-mode/bot-detail-shell.tsx`
- `web/components/bot-mode/bot-admin-unavailable.tsx`
- `web/components/bot-mode/bot-list.css`
- `notes/r1031-mod4-bot-tip-stash.md`