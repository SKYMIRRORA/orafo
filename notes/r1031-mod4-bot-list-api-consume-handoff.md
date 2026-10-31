# R-1031 Track4 mod-4: Bot list/detail consume PA bots API

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: C:\\Users\\qianye\\Documents\\ChatGPT\\orafo-wt-mod4-bot-p0b
- Branch: mod4/bot-list-p0b
- Baseline tip: 340d134f8
- **Knife** (not idle): list/detail still forced local MOCK while PA real persist existed.
- Local only. **No push.**

## PA API contract consumed (tip 04bf09dc / PA WT tip 6a3f3a9c4)

| Item | Contract |
| --- | --- |
| List | GET /api/v1/bots → { items: Bot[] }; empty items:[] still **200** |
| Create | POST /api/v1/bots body { name, summary?, instructions?, clientRequestId? } → **201** Bot |
| Auth | Session required → **401**; CSRF/membership etc. → **403** (v1 no extra bot capability gate) |
| Client | web/lib/orafo/bots-api.ts (otsApi.list / otsApi.create, classifyBotsError) |
| Out of band | local-assistant never a bots row |

Track4 list CTA is 「新建目标」placeholder — **did not** wire POST create on list. Bot admin stays unavailable. Did **not** re-implement PA server / bot-shell live wire.

## Inventory → change

| Surface | Before | After |
| --- | --- | --- |
| ot-list-store.loadBotList | always MOCK | real otsApi.list(); mock only via setBotListDemoFallback(true) or setBotListLoadOverride |
| Goals | mock goals with list | real path → honest goals:[] (no invent goals board) |
| Detail | sync getMockBot | loadBotForDetail (cache → list fetch → missing); P1-F stubs unchanged when bot ok |
| Accept/reject / openInAgent / task-status / localMockResultRef | preserved | preserved |

## Files

- web/lib/orafo/bots-api.ts (+ test) — consumed from PA tip 04bf09dc
- web/lib/orafo/bot-list-store.ts (+ ot-list-store.test.ts)
- web/components/bot-mode/bot-detail-shell.tsx
- honesty kinds file unchanged (401≠403≠empty≠load-error)

## Verify

`ash
cd web && npx vitest run lib/orafo/bot-list-honesty.test.ts lib/orafo/bot-list-store.test.ts lib/orafo/bots-api.test.ts lib/orafo/bot-accept-reject-honesty.test.ts lib/orafo/bot-task-status-honesty.test.ts lib/orafo/bot-agent-crosslink.test.ts
# 6 files / 44 passed
`

## Preview note

preview/bot-integrate-20261031 already contains merge of Bot FINAL 340d134f8 + PA bots feat (322bf89a4 ≈ 04bf09dc) but **preview ot-list-store still forced MOCK** at scan time. Next preview integrate should take this knife tip; overlapping file is mainly ot-list-store.ts / detail shell — hand-resolve favoring API-first + demo flag, keep P1-F stubs.

## Forbidden untouched

payment / G-04 / Decision / GPU / harness / invent reject status / invent Bot admin / push
