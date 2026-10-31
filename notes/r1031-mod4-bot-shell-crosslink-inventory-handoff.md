# R-1031 Track4 mod-4: #bot Agent crosslink honesty knife + Bot shell inventory

## Tip scope
Local on branch mod4/bot-list-p0b atop list/detail honesty 45a2bb7dc. **No push.**
ONE thin honesty fix for P1-F writeback regression introduced while restoring UTF-8 copy; then **Track4 Bot 壳 parked** by inventory.

## Knife (real gap)
Tip 45a2bb7dc restored Chinese copy but stripped template literals in `bot-detail-shell.tsx`:
- `` `local:mock-result:${task.id}` `` → bare `local:mock-result:` (syntax break / no resultRef)
- same for `current.id` on mock success writeback

That regresses P1-F openInAgent+review writeback (success path must supply non-empty resultRef; empty≠success already enforced in `attemptAgentCreativeWriteback`).

### Fix
- Add `localMockResultRef(taskId)` in `bot-agent-crosslink.ts`
- Detail shell uses helper for query-mock + 模拟创作完成回写 success path
- Vitest covers helper + documents openInAgent pass-through without taskId (taskIdFromHash null — callers must not claim task-scoped Agent open)

## Inventory (done vs PARK)

| Surface | Finding | Status |
|---|---|---|
| `bot-agent-crosslink.ts` | deep link prefers openInAgent; else `#projects?taskId=`; hashPathOnly / taskIdFromHash / mockAgentComplete | **Done** (P1-F) |
| `localMockResultRef` | restores non-empty mock resultRef after 45a2bb7dc mangling | **Done** (this tip) |
| bot-detail-shell openInAgent CTA | gated on `task.openInAgent`; navigates `buildAgentDeepLink`; no toast claiming Agent opened | **Done** / honest |
| Writeback success / empty / error | `attemptAgentCreativeWriteback`; success needs resultRef; empty≠error≠success; UI `data-writeback-kind` | **Done** (task-status) |
| `#projects?taskId=` deep link | page strips query → opens projects; taskId retained in hash for round-trip / mock return | **Done** (documented P1-F) |
| openInAgent custom without taskId | pass-through as-is; `taskIdFromHash` null — do not invent toast/banner or rewrite product deep-link policy this tip | **PARK** (documented; demo always wires taskId) |
| Crosslink 401/403 | local helpers only; no network crosslink auth surface | **N/A** (list 401≠403≠empty intact elsewhere) |
| accept-reject | not-wired disabled; reject target not invented | **Intact** |
| task-status review≠done / blockedReason | intact | **Intact** |
| Detail async load-error / empty-tasks | no async detail load; demo task when bot present | **PARK** (confirmed; do not invent) |
| #bot-admin real UI / mod-5 full board / payment/G-04/Decision/GPU/harness | out of scope | **PARK / forbidden** |

## Bot shell stack (ancestors)
1. e69253aba P0-B #bot list + empty/401/403/fail kinds
2. e3f859aae P1-F openInAgent + review writeback
3. 4fac451e0 P0-B mild sec20.5 tokens
4. 27dbf342e tip/teaching chrome stash
5. bc3223ab6 task-status honesty + writeback kinds
6. df193f36c accept/reject not-wired
7. 45a2bb7dc list/detail empty-error honesty regression
8. **this tip** restore writeback resultRef helper after mangling

## Files
- web/lib/orafo/bot-agent-crosslink.ts (+ test)
- web/components/bot-mode/bot-detail-shell.tsx
- notes/r1031-mod4-bot-shell-crosslink-inventory-handoff.md

## Verify
```
cd web && npx vitest run lib/orafo/bot-agent-crosslink.test.ts lib/orafo/bot-task-status-honesty.test.ts lib/orafo/bot-accept-reject-honesty.test.ts lib/orafo/bot-list-honesty.test.ts
# -> 34 passed (4 files)
```

## CLEAR-by-inventory parked
**Track4 Bot 壳 parked.** Further Bot-shell / Agent-crosslink honesty tips only if a new product-clear gap appears (e.g. policy to refuse custom openInAgent without taskId, async detail load, empty-tasks board). Do not invent PARK items into code. No push.

## Forbidden untouched
payment / G-04 / Decision / GPU / harness / invent PARK into code / invent reject status / full mod-5 board / #bot-admin real UI / push / PR