# P1-D4 Bot mode personal-assistant cross?personal-agent?

- Date: 2026-10-31 (Asia/Singapore, UTC+8)
- Worktree: `C:\\Users\\qianye\\Documents\\ChatGPT\\orafo\\.local\\personal-agent-bot-mode-p0a`
- Branch: `codex/personal-agent-bot-mode-p0a`
- Baseline HEAD before this slice: `0e685eed3` (docs) atop feat `e8dd171b4` (P1-D3 list stub)
- **Local only. No push. No PR. No GitHub #18 merge. No preview cutover chase.**

## Wire vs stub decision

| Decision | **STUB (honest)** ? no hash-routable personal-agent conversation entry |
| --- | --- |
| Evidence | Desk search on tip `0e685eed3`: `PersonalAgentWorkspace` opens only via XiaopaiProvider dialog (`openPersonal`); no `#personal-agent` / `#assistant` / `#xiaopai` hash resolve in `page.tsx`. `/personal-agent` (+ profile/memories/preferences/commands) is **single-user PA state API**, not a conversation deep-link. AgentStudio member workspace ? local personal assistant entry. |
| UI consequence | `#bot/local-assistant` shows `data-empty-state=not-wired` / `data-local-assistant-state=not-wired` with????????????; **no** fake openPersonal / mounted workspace / invented bots API. |
| Gap to close later | Real hash-routable PA conversation entry (or explicit BotShell?Xiaopai bridge with shareable hash) ? flip `BOT_LOCAL_ASSISTANT_WIRING` to `live` and feed ready/loading/error; keep empty/loading/error distinction (already sketched in `resolveBotLocalAssistantState`). P1-D2/D3 create/list stubs stay ? **do not invent** list/create bots APIs. |

## Chinese UX copy (shipped)

- Not-wired title: ??????????
- Not-wired body: ?????????? hash ???????????????????????????????
- Reserved live empty: ???????? / ???????????????????????????
- Reserved live loading: ?????????
- Reserved live error: ?????????

## Scope shipped

| Item | Status |
| --- | --- |
| `#bot/local-assistant` route kind | Done ? `resolveBotRoute` ? `local-assistant` (not generic not-open) |
| Honest PA-cross wiring module | Done ? `BOT_LOCAL_ASSISTANT_WIRING='not-wired'` |
| empty / error / loading distinct | Done ? helper distinguishes; production path stays not-wired |
| `#bot` list CTA | Done ? ??????? `#bot/local-assistant` (no permanent tip banner) |
| Create/list stubs untouched | Done ? P1-D2/D3 stay not-wired; **no fake list/create** |
| Vitest | Done ? studio-shell-mode 8 + bot-admin-create 3 + bot-admin-list 3 + bot-local-assistant 3 = **17** |
| Fake PA open / push / #18 | **Out of scope** |

## Preview track note (D3)

Preview currently merging atop `ae5aeb399`. D3 tips for **separate** preview inclusion (do not assume already in that merge base):

- Feat: `e8dd171b4` ? P1-D3 honest bot-admin list/supervise stub
- Docs: `0e685eed3` ? P1-D3 handoff tip notes

## Files

| Path | Change |
| --- | --- |
| `web/lib/orafo/bot-local-assistant.ts` | wiring constant + resolve states |
| `web/lib/orafo/bot-local-assistant.test.ts` | 3 tests |
| `web/lib/orafo/studio-shell-mode.ts` | `local-assistant` BotRoute + resolve |
| `web/lib/orafo/studio-shell-mode.test.ts` | +1 route resolve test |
| `web/components/bot-shell.tsx` | LocalAssistant shell + `#bot` CTA |
| `docs/handoffs/2026-10-31-personal-agent-p1d4-bot-pa-cross.md` | this handoff |

## Verify (desk)

1. `#bot/local-assistant` ? ???? shows????????????; role=status; copy says not empty session / not read failure; `data-empty-state=not-wired`.
2. `#bot` ? ??????CTA navigates to `#bot/local-assistant`.
3. No permanent tip under Agent|Bot switch.
4. No call to invent `/bots` list/create; no fake openPersonal success from BotShell.
5. `#bot/uuid` still??????(not local-assistant).

## Vitest

```
cd web
npx vitest run lib/orafo/studio-shell-mode.test.ts lib/orafo/bot-admin-create.test.ts lib/orafo/bot-admin-list.test.ts lib/orafo/bot-local-assistant.test.ts
# expect 17 passed (8 route + 3 create + 3 list + 3 local-assistant)
```

## Tip text for orafo???

P1-D4 **FEAT** `#bot/local-assistant` PA cross?local WT only, **no push**?: atop P1-D3 `e8dd171b4`/`0e685eed3`. **Decision=STUB** ? repo ? PA conversation hash ??????=?? dialog `openPersonal`??`#bot/local-assistant` ? not-wired?????????????`resolveBotLocalAssistantState` ?? empty/not-wired/loading/error?`#bot` CTA???????**?**? list/create bots API / ??????? UI tip?vitest **17 pass**?#18 ???Preview ?? atop `ae5aeb399`?D3 tips `e8dd171b4`/`0e685eed3` ??????Feat tip = feat commit?docs tip = this handoff commit (branch tip; local no push).
