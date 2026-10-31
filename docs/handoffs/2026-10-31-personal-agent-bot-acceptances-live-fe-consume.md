# Live bot-acceptances API + FE supervise consume (WO-03 CLEAR follow-on)

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: `C:\\Users\\qianye\\Documents\\ChatGPT\\orafo\\.local\\personal-agent-bot-mode-p0a`
- Branch: `codex/personal-agent-bot-mode-p0a`
- Baseline HEAD before this slice: `fdc2a33d3` (WO-03 / P1-F lost-response tip notes)
- **Local only. No push. No PR. No GitHub #18. No WO-07.**
- Soft gap BotDetailShell edit form: **deferred** (steering); untouched.
- PA `153_account_starred_skill_ids.sql`: untouched.

## Wire vs stub decision

| Decision | **LIVE** — bot-acceptances API + FE supervise consume |
| --- | --- |
| Evidence | Mig `164_bot_acceptances.sql`; data + httpapi handlers; OpenAPI regenerated; FE client + shells call real paths. |
| Endpoints | `GET /api/v1/bot-acceptances?status=pending`, `GET /:id`, `POST /:id/accept`, `POST /:id/reject` (optional `reason`). Creator-private. Empty list ≠ load-error. 401 ≠ 403. Opposite terminal → 409. Foreign → 404. |
| FE wiring | `BOT_SUPERVISE_{LIST,DECISION,OUTCOME_QUERY}_WIRING = 'live'`. List empty honesty; detail GET + race guard; Accept/Reject only on explicit click; lost-response recovery = GET-by-id READ only (never auto-replay write). |
| Not invented | Decision/G-04, bot↔bot messaging, payment/GPU, public create product (InsertBotAcceptance test-seed only). |

## Scope shipped

| Item | Status |
| --- | --- |
| Migration `164_bot_acceptances.sql` | Done |
| `data/bot_acceptances.go` | Done — List/Get/Accept/Reject + test Insert |
| `httpapi/bot_acceptances.go` (+ test) | Done — routes + OpenAPI |
| `server.go` / `openapi.go` / `openapi.json` | Done |
| `web/lib/orafo/bot-acceptances-api.ts` (+ test) | Done |
| `bot-supervise.ts` wiring → live | Done |
| `bot-shell.tsx` list+detail+decide+outcome consume | Done |
| BotDetailShell edit | **Deferred** |
| WO-07 | **Not started** |

## Files

| Path | Change |
| --- | --- |
| `backend/migrations/164_bot_acceptances.sql` | NEW |
| `backend/internal/data/bot_acceptances.go` | NEW |
| `backend/internal/httpapi/bot_acceptances.go` | NEW |
| `backend/internal/httpapi/bot_acceptances_test.go` | NEW |
| `backend/internal/httpapi/server.go` | register routes |
| `backend/internal/httpapi/openapi.go` | register docs |
| `backend/openapi.json` | regenerated |
| `web/lib/orafo/bot-acceptances-api.ts` | NEW client |
| `web/lib/orafo/bot-acceptances-api.test.ts` | NEW |
| `web/lib/orafo/bot-supervise.ts` | wiring live + comment refresh |
| `web/lib/orafo/bot-supervise.test.ts` | production expects live |
| `web/components/bot-shell.tsx` | live list/detail/decide/outcome |
| `docs/handoffs/2026-10-31-personal-agent-bot-acceptances-live-fe-consume.md` | this handoff |

## Verify (desk)

Go (with `ORAFO_TEST_DATABASE_URL` → local 55432):

```
cd backend
go test ./internal/httpapi/ -count=1 -run "TestBotAcceptances|TestBots"
# → 7 PASS (3 acceptances + 4 bots)
```

Vitest:

```
cd web
npx vitest run lib/orafo/bot-supervise.test.ts lib/orafo/bot-acceptances-api.test.ts lib/orafo/bots-api.test.ts lib/orafo/bot-admin-list.test.ts
# → 4 files / 38 tests passed
```

## Tip text for orafo desk

Live bot-acceptances API + FE supervise consume (Admin CLEAR WO-03 follow-on): mig 164; GET list/detail + POST accept/reject; FE wiring live + shell honesty (empty≠error; enter≠decide; recovery READ-only). Local tip only — **no push**. BotDetailShell edit deferred. **WO-07 not started.**
