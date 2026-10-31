# R-1031 Track4 mod-4 P1-F: Agent cross-link handoff

## Tip scope
Bot → Agent deep link + local mock writeback (`status=review` + `resultRef`). No push. No full task board (mod-5). No #bot-admin. No fake LLM/backend API.

## Field alignment (mod-5 tip 312bf7560 `bot-goal-task.ts`)
BotTask: `{ id, title, status: draft|planned|running|blocked|review|done|failed|cancelled, blockedReason?, successCriteria[], parentGoalId, createdAt, updatedAt }`
P1-F adds optional: `openInAgent?: string`, `resultRef?: string`
- `taskId` = `BotTask.id`
- writeback status literal `'review'`
- Do **not** invent a parallel status enum

## Deep links
- Builder: `buildAgentDeepLink(task)` → prefers `openInAgent`; else `#projects?taskId=` (default). Optional `target:'editor'` → `#editor?taskId=` (honest: plain `#editor` is not routable without project uuid in page.tsx).
- `page.tsx` strips `?query` from hash path so `#projects?taskId=` still opens projects (existing router; no parallel hash router).
- Contract unchanged: `#bot`, `#bot/:botId`, `#bot-admin` → 尚未开放

## Surfaces
- `#bot/:id` detail shell: demo task row with CTA「在 Agent 中打开」(when `openInAgent` set) +「模拟创作完成回写」
- Query mock: `#bot/:id?taskId=…&mockAgentComplete=1` also applies local writeback once

## Files
- `web/lib/orafo/bot-agent-crosslink.ts` (+ vitest)
- `web/components/bot-mode/bot-detail-shell.tsx`
- `web/components/bot-mode/bot-list.css` (§20 `--ds-*`, no tip/banner)
- `web/app/page.tsx` — hash query strip only

## Verify
```bash
cd web && npx vitest run lib/orafo/bot-agent-crosslink.test.ts lib/orafo/bot-list-honesty.test.ts
# -> 13 passed
```
Manual:
1. `#bot` → open `bot-demo-1`
2. Click「在 Agent 中打开」→ `#projects?taskId=bot-demo-1-task-demo-1`
3. Back to `#bot/bot-demo-1` →「模拟创作完成回写」→ status `review` + resultRef shown
4. Optional: `#bot/bot-demo-1?taskId=bot-demo-1-task-demo-1&mockAgentComplete=1`

## Conflict note (PA page.tsx)
Only change: strip `?…` before existing hash matching. Bot routes and Mode/home wiring untouched. Merge rule: keep deep-link contract; re-apply query strip if PA rewrites `handleHash`.

## Forbidden untouched
payment / G-04 / Decision / GPU / harness / mod-5 full board / bot-admin real UI / push / PR