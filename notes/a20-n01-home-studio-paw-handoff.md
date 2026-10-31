# A20-N01 — Home→Studio→PAW shortest create + first-send handoff

## Status: CLEAR (local tip only; no push). N03 not started.

Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo-wt-mod4`
Branch: `mod4/r1021-14-creation-process-share`
Prior tip: `f9cc2bbda2b09463e2393ab3521c7c5d770c4af3`

## Goal
Thin honesty knife for Home→Studio create + PAW first-send:
- Explicit create yields a **real server project id** (never fake local-only success)
- Home / Studio / PAW **scope aligned** after create/open
- Create / first-send **failure retains draft** (empty ≠ fail ≠ 401 ≠ 403)

## Done

### Lib
- `web/lib/orafo/home-studio-paw-handoff.ts` (+ vitest)
  - `isRealProjectId` — UUID gate before treating create as success
  - `creationHandoffScopeAligned` / `nextCreationHandoffScope` — Studio live vs PAW chosen
  - `homeStudioCreateFailureMessage` — 401 / 403 / network / generic; draft retained; no new project
  - `pawFirstSendFailureMessage` — 401 / 403 / network / generic; request content retained
  - `creationDraftRetainedOnFailure` — contract marker

### Home/Studio create (`web/app/page.tsx` `commitNew`)
- After `store.create`, refuse non-UUID `p.id` (toast create-failure honesty; return without clearing home draft / without `openCreated`)
- Catch uses `homeStudioCreateFailureMessage` (not generic `shownError` alone)
- Success path still clears draft only after real open; catch never clears prompt/reference

### PAW (`web/components/assistant/personal-agent-workspace.tsx`)
- Non-member: sync `chosenScope` via `nextCreationHandoffScope` when Studio `context` changes (adopt after create/open; keep manual other-project pick)
- First-send catch: `pawFirstSendFailureMessage(error)` — keeps input (clear only on success path)

## Acceptance
| Point | How |
| --- | --- |
| Real project id | `build`→`createProjectRow` server `row.id`; UI gate `isRealProjectId` before open/success |
| Scope aligned | PAW adopts live Studio context after create when not manually on another project |
| Draft on fail | Create catch / fake-id / send catch retain draft; copy says so; 401≠403≠network |

## Tests
`npx vitest run lib/orafo/home-studio-paw-handoff.test.ts` (from `web/`)

## Avoided (untouched)
- payment / G-04 / Decision / GPU / harness
- Bot P1-F / bot↔bot PARK (`4347c269e` / `31b3463e5`)
- push / invent full PAW product
- A20-N03 (next baton after this tip report)

## Bot PARK
Do not open Bot worktrees for this wake.
