# P1-D 管理员壳骨架（personal-agent）

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: `C:\\Users\\qianye\\Documents\\ChatGPT\\orafo\\.local\\personal-agent-bot-mode-p0a`
- Branch: `codex/personal-agent-bot-mode-p0a` (continues P0-A)
- Baseline HEAD before this slice: `efb846aba` (docs) atop feat `35dbc9193`
- **Local only. No push. No PR. No GitHub #18 merge. No preview cutover chase.**

## Scope shipped

| Item | Status |
| --- | --- |
| `#bot-admin` real admin shell | Done — honest empty queue（暂无助手；empty ≠ fail ≠ 401/403） |
| `#bot-admin/bots/new` create form placeholder | Done — local fields only; submit →「尚未接线」/核对中；**no fake create success** |
| Deep-link alignment with mod-4/5 | Done — `#bot` list · `#bot/:botId` not-open · `#bot-admin` / `#bot-admin/bots/new` admin · other `#bot-admin/*` →「尚未开放」 |
| design-std §20 / ModeSwitch | Done — reuse `personal-mode-switch` + existing `empty-state` / buttons; **no** new ModeSwitch CSS/tokens; **no** permanent tip copy |
| Vitest route resolve | Done — 7 passed |
| Full mod-4 list / mod-5 task board | **Out of scope** |

## Out of scope (unchanged)

- payment / G-04 / Decision / GPU / harness
- Fake bot create API
- Push / preview branch merge / GitHub #18

## Files

| Path | Change |
| --- | --- |
| `web/lib/orafo/studio-shell-mode.ts` | `BotRoute` += `admin` / `admin-new`; `resolveBotRoute` wires those hashes |
| `web/lib/orafo/studio-shell-mode.test.ts` | P1-D route cases; **7** tests |
| `web/components/bot-shell.tsx` | Admin empty shell + create form placeholder; list secondary link to `#bot-admin` |
| `docs/handoffs/2026-10-31-personal-agent-p1d-bot-admin-shell.md` | this handoff |

## Verify (desk)

1. Open `#bot-admin` → 助手管理 empty state「暂无助手」；role=status；文案写明不是失败/权限不足。
2. Click「新建助手」→ `#bot-admin/bots/new` form；fill name/简介 → 提交 →「尚未接线…不会假装创建成功」（无成功 toast / 无假 bot id）。
3. Open `#bot/any-id` or `#bot-admin/other` →「尚未开放」。
4. `#bot` still shows list placeholder + secondary「助手管理」link.
5. Agent|Bot switch still present; **no** permanent tip under switch.

## Vitest

```
cd web
npx vitest run lib/orafo/studio-shell-mode.test.ts
# 7 passed
```

## Tip text for orafo管理员

P1-D **FEAT** 管理员壳骨架（local WT only, **no push**）: atop P0-A `35dbc9193`/`efb846aba`. `#bot-admin` honest empty；`#bot-admin/bots/new` form placeholder（submit→尚未接线，无假成功）；deep-link 对齐 mod-4/5；reuse personal-mode-switch / empty-state，无新 ModeSwitch CSS、无永久 tip。vitest studio-shell-mode **7 pass**. No mod-4/5 full UI. #18 勿合. Feat tip `af3f92e9a`; docs tip = this commit SHA.
