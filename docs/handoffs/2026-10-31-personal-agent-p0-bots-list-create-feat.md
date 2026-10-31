# P0 bots list + create — FEAT (admin product lock)

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo\.local\personal-agent-bot-mode-p0a`
- Branch: `codex/personal-agent-bot-mode-p0a`
- Baseline: BLOCKED docs tip `c16ae654c` atop `2cc054fc8`
- **Decision: FEAT** — Option A `bots` registry + GET/POST `/bots` real persist + honest FE live wire
- **Local only. No push. No PR. No GitHub #18.**
- WAITING (DeletionMarker / cross-device) still **PARK** — untouched
- Left alone: untracked `153_account_starred_skill_ids.sql` (if present)

## Product lock followed

1. **Entity:** new table `bots` (migration `163_bots.sql`). Not `personal_agents` / `members` / `persona_id`.
2. **Fields:** `name` required; `summary` / `instructions` optional. No slug/avatar/model/visibility. Optional `clientRequestId` → idempotent per owner; absent → new row each time.
3. **`#bot/:id`:** server-minted UUID (`domain.ID()`).
4. **Ownership:** creator-private (`workspace_id` + `owner_user_id`). `#bot` list = current user; `#bot-admin` = same list + create (admin shell; no cross-user ACL).
5. **Auth:** session required → **401** when unauthenticated. v1 **no extra bot capability gate** (do not fake 403 for missing bot-admin). Read-token / CSRF / membership denials remain normal existing 403 paths.
6. **Response:** GET `{ "items": [] }` empty still **200**; POST **201** full bot (`id`/`name`/`summary?`/`instructions?`/`createdAt`); create immediately visible on list.
7. **local-assistant:** out of band — not a `bots` row; empty list honest empty; `#bot/local-assistant` stays not-wired sentinel.
8. **Same tip:** migration + OpenAPI + handler + FE live stubs.

## What landed

| Surface | Change |
| --- | --- |
| Migration | `backend/migrations/163_bots.sql` — `bots` + owner list index + unique `(workspace, owner, client_request_id)` where not null |
| Data | `backend/internal/data/bots.go` — `ListBots` / `CreateBot` |
| HTTP | `GET/POST /api/v1/bots` via `registerBots` (beside personal-agent, authenticated group) |
| OpenAPI | paths `/bots`; schemas `Bot`, `BotList`, `CreateBot` (name required only) |
| Contracts | `go run ./cmd/contracts` → `backend/openapi.json`; `openapi-typescript@7.13.0` → `backend/generated/api.d.ts` + `web/lib/orafo/generated/api.d.ts` |
| FE API | `web/lib/orafo/bots-api.ts` (+ vitest) |
| FE wire | `BOT_ADMIN_LIST_WIRING='live'`; `BOT_ADMIN_CREATE_WIRING='live'`; `#bot` list fetches real API (no `pending-list`); `#bot/local-assistant` still not-wired |
| Hygiene | one pre-existing CP1252 `\x97` in `knowledge_memes_openapi.go` → UTF-8 em dash so `httpapi` package compiles under Go UTF-8 source rules |

## Verification

```text
go test -p 1 ./internal/httpapi/ -run 'TestBotsListCreateAuthEmptyAndVisibility|TestBotsOpenAPIDocumentsListCreate' -count=1
# ok  (empty 200, 401, create+list visibility, idempotency, OpenAPI schemas)

npx vitest run lib/orafo/studio-shell-mode.test.ts lib/orafo/bot-admin-create.test.ts lib/orafo/bot-admin-list.test.ts lib/orafo/bot-local-assistant.test.ts lib/orafo/bots-api.test.ts
# 5 files / 22 passed
```

## Tip text for orafo管理员

P0 **bots list+create FEAT**（local WT only, **no push**）：atop BLOCKED `c16ae654c`。按管理员产品锁落地 Option A：`163_bots.sql` 新表 `bots`（非 personal_agents/members/persona_id）；`GET/POST /api/v1/bots` 真持久化；未登录 **401**；空 `items:[]` 仍 **200**；POST **201** 立刻可见；可选 `clientRequestId` 幂等；**无**额外 bot 能力门（不假 403）；`#bot` / `#bot-admin` list+create 接线 **live**；`#bot/local-assistant` 仍 out-of-band not-wired；DeletionMarker/cross-device 仍 PARK；#18 未碰。验证：Go bots HTTP+OpenAPI ok；vitest 22 pass。本 tip = feat(+docs) local commits，**未 push**。