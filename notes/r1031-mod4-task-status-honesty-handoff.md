# R-1031 Track4 mod-4: #bot task-status honesty thin slice

## Tip scope
Local on `mod4/bot-list-p0b` atop tip-stash `27dbf342e` / mild / P1-F / P0-B. **No push.**
Display honesty for task statuses **review / done / blocked**; writeback **success ≠ empty ≠ error**.
No real writeback API — honest local stub only (no fake backend success).

## Field alignment (mod-5 BotTask)
Statuses: `draft|planned|running|blocked|review|done|failed|cancelled`
- `blockedReason` required when `status=blocked` (UI flags missing)
- optional `openInAgent?` / `resultRef?` (P1-F kept)
- Do **not** invent a parallel status enum (`botTaskStatusKind` = status literal)

## Surfaces
- Labels: review →「待验收」≠ done →「已完成」; blocked →「受阻」+ blockedReason
- Detail shell: primary task row (P1-F openInAgent + review writeback preserved)
- Writeback stub buttons: 成功 / 空结果 / 失败 → `data-writeback-kind`
- Blocked sample row: local stub with blockedReason (not API)
- Tip discipline: scope stays in `<details>`; no permanent tip/banner

## Inventory → parked
| Item | Finding | Action |
|---|---|---|
| Status label/kind helpers | review≠done; blockedReason | **Done** this tip |
| Writeback empty/error | distinguishable from success | **Done** this tip |
| Real writeback API | none | **Honest stub** + this notes |
| Full mod-5 task board | out of scope | **Parked** |
| #bot-admin deep | out of scope | **Parked** |
| payment/G-04/Decision/GPU/harness | forbidden | **Untouched** |

**CLEAR-by-inventory parked** for further task-status honesty on #bot detail (do not invent tips/banners or a fake backend).

## Files
- `web/lib/orafo/bot-task-status-honesty.ts` (+ vitest)
- `web/components/bot-mode/bot-detail-shell.tsx`
- `web/components/bot-mode/bot-list.css`
- `notes/r1031-mod4-task-status-honesty-handoff.md`

## Verify
```bash
cd web && npx vitest run lib/orafo/bot-task-status-honesty.test.ts lib/orafo/bot-agent-crosslink.test.ts lib/orafo/bot-list-honesty.test.ts
```

## Forbidden untouched
payment / G-04 / Decision / GPU / harness / mod-5 full board / #bot-admin real UI / push / PR
