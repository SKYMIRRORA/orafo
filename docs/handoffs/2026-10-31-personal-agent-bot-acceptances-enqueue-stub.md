# Bot-acceptances enqueue/create entry — honest STUB (pending 从哪来)

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: `C:\\Users\\qianye\\Documents\\ChatGPT\\orafo\\.local\\personal-agent-bot-mode-p0a`
- Branch: `codex/personal-agent-bot-mode-p0a`
- Baseline HEAD before this slice: `cab268cae` (local-assistant CLEAR-by-inventory)
- Live API tip in history: `cbd352245` (mig 164 + GET/accept/reject + FE supervise consume)
- **Local only. No push. No PR. No GitHub #18. PARK bot↔bot / goals / WO-10 unchanged.**

## Wire vs stub decision

| Decision | **STUB (honest)** — no public create/enqueue API |
| --- | --- |
| Evidence | Mig `164_bot_acceptances.sql` comment: "No public create in v1 (producers/tests insert)". OpenAPI `/bot-acceptances` = **GET only**. HTTP routes: GET list, GET/:id, POST /:id/accept, POST /:id/reject. `InsertBotAcceptance` is **internal/test seed** only — not an HTTP contract. FE `botAcceptancesApi` keys: listPending/get/accept/reject only. |
| UI consequence | `#bot-admin/supervise` shows visible enqueue entry with `BOT_SUPERVISE_ENQUEUE_WIRING='not-wired'`; button **disabled**; copy **「暂无入队合同…不会假装已入队」**; **no** fake POST success / invented Decision/G-04. List+decide stay **live**. |
| Gap to close later | Admin product: public POST create fields? See questions below. Until then STUB entry is correct (list+decide was the prior拍板). |

## Product questions (handoff — do not invent schema)

1. Is a **public** `POST /api/v1/bot-acceptances` (or named enqueue) desired, or should producers stay internal-only forever?
2. If public create: required fields? (`title`, `botId`, optional `taskId`/`summary` match InsertBotAcceptanceInput?)
3. Who may enqueue — creator-owner only, or a bot runtime producer under owned bot?
4. Empty name / missing botId / foreign bot → 400 vs 404? 401≠403 stance already used elsewhere.
5. Or confirm **STUB is final** for v1: pending only via tests/internal Insert; FE entry stays not-wired.

## Scope shipped

| Item | Status |
| --- | --- |
| Inventory (mig/OpenAPI/store/FE) | Done — CLEAR: no public create |
| `BOT_SUPERVISE_ENQUEUE_WIRING='not-wired'` + resolve/gate | Done |
| Supervise list shell honest entry UI | Done — disabled 入队 + provenance note |
| Fake POST / Go create endpoint | **Out of scope** (would be BLOCKED if inventing fields) |
| Vitest | Done — enqueue honesty + api inventory |
| PARK / push / #18 | **Unchanged / no push** |

## Files

| Path | Change |
| --- | --- |
| `web/lib/orafo/bot-supervise.ts` | enqueue wiring + resolve + shouldSend gate |
| `web/lib/orafo/bot-supervise.test.ts` | enqueue honesty tests |
| `web/lib/orafo/bot-acceptances-api.test.ts` | no create/enqueue keys inventory |
| `web/components/bot-shell.tsx` | supervise list not-wired enqueue entry |
| `docs/handoffs/2026-10-31-personal-agent-bot-acceptances-enqueue-stub.md` | this handoff |

## Verify (desk)

```
cd web
npx vitest run lib/orafo/bot-supervise.test.ts lib/orafo/bot-acceptances-api.test.ts
```

## Tip text

STUB enqueue/create entry on supervise (pending 从哪来): inventory CLEAR — no public POST create (mig 164 / OpenAPI GET-only / InsertBotAcceptance internal). FE `BOT_SUPERVISE_ENQUEUE_WIRING=not-wired` + disabled 入队 + 「暂无入队合同」; list+decide stay live. No fake persist; no Go invent. Product Qs in handoff. Local tip only — **no push**. PARK unchanged.
