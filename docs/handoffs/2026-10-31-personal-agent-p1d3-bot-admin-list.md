# P1-D3 bot-admin list/supervise 诚实薄片（personal-agent）

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: `C:\\Users\\qianye\\Documents\\ChatGPT\\orafo\\.local\\personal-agent-bot-mode-p0a`
- Branch: `codex/personal-agent-bot-mode-p0a`
- Baseline HEAD before this slice: `ae5aeb399` (docs) atop feat `97dccfff6` (P1-D2 create stub)
- **Local only. No push. No PR. No GitHub #18 merge. No preview cutover chase.**

## Wire vs stub decision

| Decision | **STUB (honest)** — bots **list** API does **not** exist |
| --- | --- |
| Evidence | Desk search on tip `ae5aeb399`: no `backend/internal/httpapi` `/bots*` route/OpenAPI; no `ListBot`/`listBots`/supervise handler; no backend file named `*bot*`. Existing `/personal-agent` (+ profile/memories/preferences/commands) is **single-user** PA state, not multi-bot admin list for `#bot-admin`. `/members` is workspace human members, not bots. |
| UI consequence | `#bot-admin` shows `data-empty-state=not-wired` / `data-list-state=not-wired` with「列表尚未接线…这不是空队列，也不是读取失败」; **no** fake listed success / empty-as-listed / GET stand-in. |
| Gap to close later | Real multi-bot list OpenAPI + handler → flip `BOT_ADMIN_LIST_WIRING` to `live` and feed count/loading/error; keep empty/loading/error distinction (already sketched in `resolveBotAdminListState`). Create remains P1-D2 `not-wired` stub — **do not invent** create API. |

## Chinese UX copy (shipped)

- Not-wired title: 列表尚未接线
- Not-wired body: 列表接口尚未接线。这不是空队列，也不是读取失败。
- Reserved live empty: 暂无助手 / 管理队列为空。这不是读取失败，也不是权限不足。
- Reserved live loading: 正在读取助手…
- Reserved live error: 助手列表暂时读不出来

## Scope shipped

| Item | Status |
| --- | --- |
| Honest list wiring module | Done — `BOT_ADMIN_LIST_WIRING='not-wired'` |
| `#bot-admin` supervise empty area | Done — not-wired empty-state (reuse `empty-state`); **no** permanent tip banner |
| empty / error / loading distinct | Done — helper distinguishes; production path stays not-wired |
| Create stub untouched | Done — P1-D2 `BOT_ADMIN_CREATE_WIRING` stays not-wired; **no fake create** |
| Vitest | Done — studio-shell-mode 7 + bot-admin-create 3 + bot-admin-list 3 = **13** |
| Fake list / push / #18 | **Out of scope** |

## Files

| Path | Change |
| --- | --- |
| `web/lib/orafo/bot-admin-list.ts` | wiring constant + resolve states |
| `web/lib/orafo/bot-admin-list.test.ts` | 3 tests |
| `web/components/bot-shell.tsx` | `BotAdminShell` uses list resolver; `data-list-wiring` / `data-list-state` |
| `docs/handoffs/2026-10-31-personal-agent-p1d3-bot-admin-list.md` | this handoff |

## Verify (desk)

1. `#bot-admin` → 助手管理 shows「列表尚未接线」; role=status; copy says not empty queue / not read failure; `data-empty-state=not-wired`.
2. No permanent tip under Agent|Bot switch.
3. 「新建助手」still goes to `#bot-admin/bots/new` create stub (submit disabled; P1-D2 unchanged).
4. No GET to an invented `/bots` path; no fake listed rows.

## Vitest

```
cd web
npx vitest run lib/orafo/studio-shell-mode.test.ts lib/orafo/bot-admin-create.test.ts lib/orafo/bot-admin-list.test.ts
# expect 13 passed (7 route + 3 create + 3 list)
```

## Tip text for orafo管理员

P1-D3 **FEAT** `#bot-admin` list/supervise 诚实薄片（local WT only, **no push**）: atop P1-D2 `97dccfff6`/`ae5aeb399`. **Decision=STUB** — repo 无 bots list API（仅 `/personal-agent` 单用户态）；`#bot-admin` 显示 not-wired「列表尚未接线…不是空队列」；`resolveBotAdminListState` 区分 empty/not-wired/loading/error；**无**假 list 成功 / 无假 create；无永久 tip。vitest **13 pass**. #18 勿合. Feat tip `e8dd171b4`; docs tip = this handoff commit (branch tip; local no push).
