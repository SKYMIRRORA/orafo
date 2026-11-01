# PG8 — retrieve FE page honesty — FINAL

Date: 2026-11-01 (America/Los_Angeles). Sole owner: Codex PG8. Requirement: R-1101-08.

## Base and delivery boundary

- Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo-wt-pg2-20261101` only.
- Branch: `pg/retrieve-fe-page-honesty-20261101`.
- Required and actual starting HEAD: `9090ecddb42c3fc246e4fc1f3d6e2957a18f061c` (`9090ecddb`). No reset or baseline substitution was needed.
- Initial tracked worktree was clean. The pre-existing untracked `docs/handoffs/2026-11-01-codex-PG2-retrieve-fe-page-honesty.md` is preserved and excluded from PG8 delivery. Its old baseline blocker is historical; it does not block this correctly pinned task.
- Local commit only. Resolve the final commit with `git log -1 --format=%H` on this branch; its SHA is reported with delivery rather than embedded in its own content.
- First commit attempt failed because Git had no author configured. Per `CONTRIBUTING.md:69`, the retry uses command-scoped `user.name=skymirrora` / `user.email=hrqqianye@163.com`; repository/global configuration and credentials are not changed.
- **ZERO push**, publication, remote fetch, shared-service action, model call, or DB access. No remote configuration, A68 inventory-chain file, N1 checkout, or other session was operated on.

## One selected slice and why it is unsealed

The existing 知识检索 panel renders `knowledgeRetrieveSurface` in `web/lib/orafo/knowledge-retrieve.ts`; `web/components/knowledge-library.tsx` already uses its message, hit visibility, retry flag, success flag, and contract attribute.

Minimal inventory found that the older PG2 invalid/401 findings were already covered by [RAG Track B Batch33](R-1030-rag-track-b.md#batch33-2026-11-01-asiasingapore--fe-retrievesearch-honesty-vs-track-a-batch19-four-way). Batch33 explicitly preserves the combined 401/403 `no-permission` surface. It was **not reopened**. Page capabilities Batch33 and Batch32/47 surfaces were also left alone.

The residual is an **unrecognized HTTP 200 retrieve outcome**. `createHttp` checks HTTP and JSON decoding, but its TypeScript generic does not validate the decoded object. The presenter previously trusted any non-null response and `hits.length`.

| Received outcome | Before | After |
| --- | --- | --- |
| HTTP 200 with unknown or missing `status`, plus hits | Could claim `ok`, display hits, and set model-input success true | Existing `load-error` message, hits hidden, success false, retry shown |
| HTTP 200 with absent/null `hits` | Could throw while rendering | Same controlled, retryable read failure |
| HTTP 200 with string/object `hits` | Could claim success from a non-array `.length` | Same controlled read failure |
| HTTP 200 `no_hit` with non-array hits | Could silently display ordinary no-hit | Read failure; an invalid response is not a confirmed no-hit |
| Valid `ok`, `no_hit`, existing empty-hit/index-failed fallback | Existing outcomes | Unchanged |
| 400 invalid/unavailable; 401/403; local blank input | Batch33 outcomes | Unchanged |

The only production change checks for `ok`/`no_hit` and an actual hit array before success/no-hit presentation. Invalid received outcomes cannot be hidden by the local blank-input hint. It reuses existing Chinese failure copy and the panel's existing「重新检索」button; no raw payload/error message is displayed. This is an outcome-envelope check, not a new backend contract or a complete nested-hit schema validator.

System linkage: the knowledge-library page consumes the existing retrieve client and backend response; no new object, endpoint, permission, store, execution, or adoption path is introduced. The backend HTTP handler and `knowledge.RetrieveResponse` were inspected as the contract source and were not edited.

## Files touched

- Production: `web/lib/orafo/knowledge-retrieve.ts` — result-envelope gate in the existing presenter.
- Tests: `web/lib/orafo/knowledge-retrieve.test.ts` — 14 PG8 cases, including injected HTTP 200 JSON through the real HTTP decoder/client/presenter chain and preserved-outcome controls.
- This handoff: `docs/handoffs/2026-11-01-codex-PG8-page-honesty.md`.
- Required requirement/entry records: `docs/design/2026-10-需求台账.md`, `docs/design/2026-10-20-module-progress.md` (existing knowledge-library row; progress unchanged), `README.md`, `AGENTS.md`, `CLAUDE.md`.
- Required local-project bookkeeping: `.wolf/STATUS.md`, `.wolf/cerebrum.md`, `.wolf/buglog.json`, `.wolf/memory.md`.
- Regenerated feature projections: `docs/design/feature-progress/snapshot.json`, `index.html`, `工程脑图.md`, `功能细项.md`. Generated output is not hand-edited; line references move after the new ledger row.

Local evidence/scripts are under ignored `.local/pg8/`; dependencies are worktree-local ignored `node_modules`. Offline installation briefly normalized the CLI bin's hashbang line ending; its known installer-only change was restored to HEAD. CLI source and lockfiles are unchanged and excluded from delivery.

## Verification

Commands below ran from this worktree. Test filtering excludes unrelated tests explicitly; exclusions are not claimed as executed passes.

| Check | Result |
| --- | --- |
| `npm ci --offline --ignore-scripts --no-audit --no-fund` | Exit 0; 344 cached packages installed inside this worktree; no lifecycle scripts or remote install |
| New PG8 tests against unchanged production source | **10 behavioral failures / 4 preserved-outcome passes**; unknown/missing status falsely reported success, missing/null hits threw, invalid no-hit was silently accepted |
| `node_modules/.bin/vitest.cmd run lib/orafo/knowledge-retrieve.test.ts --root web --maxWorkers=1 -t 'PG8 retrieve response outcome honesty\|Batch33'` | **Exit 0: 15 passed**, 56 excluded by filter; 14 PG8 cases plus the existing Batch33 lock |
| Same entire retrieve test file before fix, corrected test fixture | Exit 1: **49 passed / 22 failed / 71 total** (10 PG8 negatives + 12 existing failures) |
| Same entire retrieve test file after fix | Exit 1: **59 passed / 12 failed / 71 total**, no skipped tests; the existing 12 failure names are exactly unchanged |
| `npm run typecheck` | Exit 2: **15 existing syntax diagnostics** in `personal-agent-settings.tsx` / `workbench.tsx`; no successful whole-repo typecheck/build claim |
| TypeScript 5.9.3 compiler-host comparison with the two touched files read from `git show HEAD:<path>` vs current source | Baseline/candidate syntax diagnostics **15/15, identical**; touched-file semantic diagnostics **32/32, identical by file/code/message multiset** (ignoring offsets shifted by insertion). No added diagnostic in this change; existing touched-file errors remain |
| `npm run features:build`, then `npm run features:check` | Both exit 0 after linking R-1101-08 on the existing knowledge-library module row; 127 module/range records, 145 current requirements. First generation correctly refused the missing module link; fixed in source docs, no manual projection edit |
| `npm run docs:check` after staging the PG8 handoff | Exit 1, **one baseline broken link**: `R-1030-memory-track-b.md:590` → missing `R-1030-memory-track-b-e2e-checklist.md`. Confirmed the link exists in HEAD and the target does not exist in HEAD; unrelated file left untouched. PG8 links resolve in the Git index |
| `git diff --check`; parse `.wolf/buglog.json` | Both pass |

Initial fixture-only mistake: nine cases first used an unimported `vi`. This was corrected to a local request counter **before** the behavioral negative-control run above. Those fixture failures are not counted as product reproduction. The first diagnostic-check wrapper also assumed the old touched files had zero errors; the saved baseline/candidate reports were then compared by diagnostic identity and both retain the same 32. Production code was not changed to hide baseline errors.

The 12 existing failed tests remain in Batch9/10 mutation-refresh copy, Batch11 loading, Batch12/13/24 filtered/archived empty states, Batch18/20/21/27 dedicated-upload stub classification, and Batch13/21 refresh copy. They were not fixed, skipped, or weakened. Full names and assertion evidence are preserved in `.local/pg8/before.json` and `after.json`.

No real backend request, browser session, shared main-page verification, production build, deployment, or user visual acceptance was performed. HTTP tests use injected `fetchImpl` responses and the actual decoder/presenter, not a running API. UI wiring remains unchanged.

## PARK / BLOCKED and next step

- **Slice complete locally:** no baseline blocker and no unresolved PG8 outcome-envelope case in the tested scope.
- **BLOCKED outside this slice:** whole-file green acceptance remains blocked by the 12 existing test failures; whole-repo type/build remains blocked by existing syntax errors (and existing semantic errors when queried); docs check retains the one baseline missing memory-track checklist link. These remain separate from the passing PG8/Batch33 and feature-projection checks.
- **PARK unchanged:** WO-10, bot↔bot, goals#18, all TOP6 HOLD tickets; none dispatched to any track.
- Payment, G-04, Decision fake-enable, GPU/Comfy lipsync, deepseek-harness, face track, and canvas-deep were not edited or exercised. A37-N05/video-form was not opened.
- Integration owner can review/cherry-pick the local PG8 commit. No remote delivery or main-site readiness is claimed or authorized here.

PG8: fixed unrecognized HTTP 200 retrieve outcomes as retryable read failures; Batch33 KEEP preserved; local candidate only, ZERO push.
