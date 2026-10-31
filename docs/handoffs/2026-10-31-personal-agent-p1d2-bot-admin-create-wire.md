# P1-D2 bot-admin create 诚实接线（personal-agent）

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: `C:\\Users\\qianye\\Documents\\ChatGPT\\orafo\\.local\\personal-agent-bot-mode-p0a`
- Branch: `codex/personal-agent-bot-mode-p0a`
- Baseline HEAD before this slice: `f715a9698` (docs) atop feat `af3f92e9a` (P1-D shell)
- **Local only. No push. No PR. No GitHub #18 merge. No preview cutover chase.**

## Wire vs stub decision

| Decision | **STUB (honest)** — create API does **not** exist |
| --- | --- |
| Evidence | Desk search on tip `f715a9698`: no `backend/internal/httpapi` `/bots*` route/OpenAPI; no `CreateBot`/`createBot` handler; no backend file named `*bot*`. Existing `/personal-agent` (+ profile/memories/preferences/commands) is **single-user** PA state, not multi-bot admin create for `#bot-admin`. `/members` is workspace human members, not bots. |
| UI consequence | `#bot-admin/bots/new` keeps local draft fields; **submit disabled**; always-visible「尚未接线…不会假装创建成功」(`data-create-state=not-wired`); **no** fake success toast / bot id / POST. |
| Gap to close later | Real multi-bot create OpenAPI + handler → flip `BOT_ADMIN_CREATE_WIRING` to `live` and wire submit; keep empty/loading/error distinction (already sketched in `resolveBotAdminCreateState`). |

## Chinese UX copy (shipped)

- Status: 创建接口尚未接线。可本地填写草稿；提交已禁用，不会假装创建成功。

## Scope shipped

| Item | Status |
| --- | --- |
| Honest create wiring module | Done — `BOT_ADMIN_CREATE_WIRING='not-wired'` |
| Create form stub UX | Done — disabled submit + clear 未接线 copy; empty/error/loading helpers reserved |
| P0-A mild selected lift | Done — `.personal-mode-switch > button[aria-pressed=true]` using `--seal` / existing track; **no** new ModeSwitch CSS file / invented tokens |
| Vitest | Done — studio-shell-mode 7 + bot-admin-create 3 = **10** |
| Fake create / push / #18 | **Out of scope** |

## Files

| Path | Change |
| --- | --- |
| `web/lib/orafo/bot-admin-create.ts` | wiring constant + resolve states |
| `web/lib/orafo/bot-admin-create.test.ts` | 3 tests |
| `web/components/bot-shell.tsx` | create form uses stub; disabled submit; status copy |
| `web/components/personal-center.css` | mild aria-pressed lift/seal on mode-switch buttons |
| `docs/handoffs/2026-10-31-personal-agent-p1d2-bot-admin-create-wire.md` | this handoff |

## Verify (desk)

1. `#bot-admin/bots/new` → 提交按钮 disabled；文案「创建接口尚未接线…不会假装创建成功」。
2. Fill name/简介 → still disabled; no success toast / no navigation to fake bot.
3. Agent|Bot switch: selected `button[aria-pressed=true]` shows seal lift; **no** permanent tip under switch.
4. `#bot-admin` empty honesty unchanged.

## Vitest

```
cd web
npx vitest run lib/orafo/studio-shell-mode.test.ts lib/orafo/bot-admin-create.test.ts
# expect 10 passed (7 route + 3 create)
```

## Tip text for orafo管理员

P1-D2 **FEAT** `#bot-admin/bots/new` 诚实接线（local WT only, **no push**）: atop P1-D `af3f92e9a`/`f715a9698`. **Decision=STUB** — repo 无 bots create API（仅 `/personal-agent` 单用户态）；submit **disabled** + 常显「尚未接线…不会假装创建成功」；`resolveBotAdminCreateState` 区分 empty/not-wired/loading/error。Optional P0-A mild：`personal-mode-switch button[aria-pressed]` seal lift（reuse `--seal`，无新 ModeSwitch CSS/tokens）。vitest **10 pass**. #18 勿合. Feat tip `97dccfff6`; docs tip = this handoff commit (branch tip; local no push).
