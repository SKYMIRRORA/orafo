# R-1031 Track4 mod-4 P0-B: #bot list handoff

## Tip scope
Minimal Bot mode list (P0-B). No session/task board (mod-5). No admin console. No push.

## Deep links (aligned with PA P0-A tip 35dbc9193)
- `#bot` — my bots list + recent goals + CTA「新建目标」(placeholder; **no** persistent tip)
- `#bot/:botId` — honest detail shell only（会话与任务板由后续切片提供）
- `#bot-admin` / `#bot-admin/...` — **尚未开放** (`BotAdminUnavailable`); PA P1-D owns real admin

## Honesty attrs
- Root: `data-bot-list-kind` / `data-list-kind` / `data-bots-kind`
- Values: `loading` | `empty` | `ok` | `load-error` | `unauthorized` | `forbidden`
- Goals empty ≠ list error (`data-goals-kind="empty"`)
- Injectable: `setBotListLoadOverride` in `bot-list-store.ts`

## Files
- `web/lib/orafo/bot-list-honesty.ts` (+ test)
- `web/lib/orafo/bot-list-store.ts` (mock 2 bots + goals)
- `web/components/bot-mode/bot-list.tsx` (+ css)
- `web/components/bot-mode/bot-detail-shell.tsx`
- `web/components/bot-mode/bot-admin-unavailable.tsx`
- `web/app/page.tsx` — View `bot` | `bot-detail` | `bot-admin`

## Design
Prefer `--ds-*` with fallbacks; clean layout; no tip banner. design-std Bot 壳 §20.3 **pending visual spot-check** when docs land in WT.

## Verify
```bash
cd web && npx vitest run lib/orafo/bot-list-honesty.test.ts
# -> 4 passed
```
Manual: `#bot` → click mock bot → `#bot/bot-demo-1` shell → back. `#bot-admin` → 尚未开放.

## Conflict note
PA P0-A tip `35dbc9193` also touches home/mode routing; this WT base is `3f8fe8c4b`. Integrate carefully if both land on same `page.tsx` — deep-link contract above is the merge rule.

## Forbidden untouched
payment / G-04 / Decision / GPU / harness / novel-script / knowledge / asset deep / archive / mod-5 board / full bot-admin / bot↔bot

## Mild polish (post design-std spot-check)
Local tip after P1-F: selected/disabled/sec20.5 tokens. See notes/r1031-mod4-p0b-mild-ds-polish.md. No push.

## Tip stash (post mild polish)
See notes/r1031-mod4-bot-tip-stash.md — teaching chrome → details/thin; honesty kinds kept; CLEAR-by-inventory parked. No push.
