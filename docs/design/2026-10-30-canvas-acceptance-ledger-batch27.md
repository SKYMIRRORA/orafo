# Canvas acceptance ledger — Batch27 (o6)

AS_OF: 2026-10-30 ~23:35 Asia/Singapore — Batch27 docs-only ledger (new file; **not** Batch26.1). Base HEAD: `66fd3e5a8` (Batch26 FYI #3) / Batch26 ledger `8ffdbd046`. Local only — **do not push**. **merge/push still NOT authorized.**

Scope: verify listed Batch27 tip SHAs on disk; classify **OUT→WAITING** (or CLEAR/PARTIAL only when the tip honestly says so). Carry 33 SUPERSEDE briefly (login CLEAR; W06/E09/E16 PARTIAL; overall WAITING) — update only if a new formal tip appears. **No product UI / mig edits.** Prefer skip vitest. No fake GREEN.

Hard avoid: poster/workbench export (mod-5 owns); layer-animation*; product rewrites from acceptance; G-04/Decision/DeepSeek/harness; fake mega / payment / GPU; never push; no history rewrite; **do NOT edit other tracks' migration files**; **do NOT do Batch26.1**.

## Tips (acceptance branch)

| SHA | Role |
| --- | --- |
| (this commit) | Batch27 ledger tip |
| `66fd3e5a8` / `8eb80342a` / `2e11411ed` / `8307f913d` / `8ffdbd046` | Batch26 FYI #3 + #2 + #1 + annotate + ledger |
| `dcf5ea621` / `eeeb7e9ed` / `75619dd49` | Batch25 follow-up (mod-5) + annotate + ledger |

## Mig lock (admin — MUST; unchanged force)

Recorded for orafo admin. **o6 Batch27 notes only — does not create mig files.**

| ID | Owner / meaning |
| --- | --- |
| **153** | **starred** — main-repo reserved (`153_account_starred_skill_ids.sql` on acceptance HEAD) |
| **154–156** | **personal-agent** (`154_personal_conversation_deletion.sql` · `155_personal_conversation_read_state.sql` · `156_personal_conversation_fork.sql`) |
| **157** | **rag knowledge** (`157_knowledge_retrieve_chunks.sql` on `rag1/track-a-retrieve`) |
| **158** | **admin_tasks** (`158_admin_tasks.sql` on mod-1 sibling) |
| **159** | **personal deletion_marker** (`159_personal_conversation_deletion_marker.sql` on personal Batch F tip `253997fd6`) — **≠157**. **personal 159 no-push** (admin; continue). |

**Batch27 disk check:** Acceptance HEAD still stops at **153** starred (150–153 present; no 154–159 on this tip). Do **NOT** modify other tracks' mig files from this acceptance branch.

## Admin board (Batch27 — write-in; still in force; unchanged)

**Push still NOT authorized. Do not merge mainline.**

1. **personal mig 159**: continue **no-push**; not authorized.
2. **merge/push**: still **NOT authorized**; order unchanged: **design-std → rag-1 → rag-2 → AdminTask158 → brand shell**.
3. **33 (carry briefly)**: login max-depth **CLEAR** (`5b28f5131` + drawer `088d77dd3`); W06/E09/E16 **PARTIAL** (real-page evidence; docs `3ff63f3d9`; **NOT** fake PASS); listDenied **`f4a95cdd6`** (NOT `e865733ce`); overall 33 **WAITING**. Update only if a new formal tip lands. Never fake GREEN/PASS from Playwright.

## Parallel tips (NOT ancestors of acceptance HEAD) — Batch27 reconcile

`git merge-base --is-ancestor <sha> HEAD` → **OUT** for all Batch27 key tips below. Do **not** mark Page canvas mega IDs done from OUT tips alone.

| Track | Branch / worktree | Key tip(s) | On HEAD? |
| --- | --- | --- | --- |
| **o10 deploy CLEAR** | `fix/developer-hollow-states-clean-2026-10-30` | tip `3319a26c7` (full `3319a26c76ce629789eb9d13ea1fec6a6ce68c31`) — handoff says **CLEAR** (no independent deploy shell; no FE) | **No** |
| **o10 Ops empty/fail** | `fix/platform-console-ops-runs-honesty-2026-10-30` | tip `e1950e7f6` (full `e1950e7f6a86763c79cd48896bbeba187aae8301`) Ops runs/tasks empty vs fail vs 401/403 | **No** |
| **mem-2 Batch9** | `mem2/track-b-ui` | tip `7d159cd39` (full `7d159cd39b1a1954411aca3c94d5a70818a78f34`) list/settings forbidden honesty + toggle-fail; docs tip `d4b67f6a1` records tip + settings toggle **WAITING**; prior B8 `a06d4a11f` | **No** |
| **rag-2 soft-archive B6** | `rag2/track-b-ui` | substantive `dba35b422` (full `dba35b42267615077fa2666541c736b369f476e2`) WIRE + error-code honesty; docs tip `8261c3209` (full `8261c3209d0cedec365ab6a913c36a880abe1fb5`) fills tip HEAD SHA | **No** |
| **feat-b** | `trackb/empty-loading-fail-2026-10-30` | tips `84417c86d` (script-document-card) + `a82c17859` (setter/classification/draft-status triad); prior `27138832c` | **No** |
| **mod-2 Batch16/17** | `mod2/r1021-22-creative-tools` | Batch16 `a5af20f1f` tools/plugins detail honesty; Batch17 tip `88ee81d79` **CLEAR inventory** + skill-library LIST loading; CT01 still pending-API | **No** |
| **o11** | `ui/studio-nav-honest-states-20261030` | tips `0539782b0` (asset-reuse) + `5be32cc2e` (workbench project lists); prior home `5b363f1ab` | **No** |
| **o3** | `fix/r1018-01-model-mgmt-honest-2026-10-30` | tip `84d7871b5` account/invite/developer overview honesty + invite `--ds-*` | **No** |
| **o8 batch10→11** | `docs/o8-help-20261030` | listed batch10 `e9f401188` / `2fc89de6f` verified OUT; tip-of-branch **`6949a2fe0`** (recovery probe **CLEAR** / suite **PARTIAL**) — use newer for classify | **No** |
| **o9 Batch19** | `fix/o9-batch13-docs-2026-10-30` | tip `24a29672f` (full `24a29672f8e4f878749f39b4937f207de039df43`); **no newer PARTIAL errata tip**; 33 suite for admin ledger remains SUPERSEDE **PARTIAL** | **No** |

Carried (still OUT unless noted): Batch26 FYI rag-1 `1dee7127e` · 33 SUPERSEDE tips · mod-5 `61e97dd9c`/`f789512ab` · mod-4 `a2479ddb5` · mem-1 `6c6a33ab3` · 33 home `69010b946` · feat-a P0 `5b28f5131` · C02–C03 `0b6ac433b` · feat-c `ed3584325` · design-std Site-5 `d0abbaa4c` · personal F `253997fd6` (159 no-push) · mod-1 AdminTask · SoftImage · **o9 wiring IN HEAD** `3010dc281`.

## Sources (docs / code — read-only)

- o10 deploy: `3319a26c7` + `docs/handoffs/R-1030-deploy-config-surface-clear.md` — tip **CLEAR**. **Not on HEAD.**
- o10 Ops: `e1950e7f6` — Ops empty vs fail vs 401/403. **Not on HEAD.**
- mem-2 Batch9: `7d159cd39` + docs `d4b67f6a1` — forbidden honesty; settings toggle **WAITING**. **Not on HEAD.**
- rag-2 Batch6: `dba35b422` + docs `8261c3209` — soft-archive WIRE + error-code. **Not on HEAD.**
- feat-b: `84417c86d` + `a82c17859` — honesty triad. **Not on HEAD.**
- mod-2: `a5af20f1f` + `88ee81d79` — Batch17 tip inventory **CLEAR**; CT01 pending-API. **Not on HEAD.**
- o11: `0539782b0` + `5be32cc2e` — project list honest phases. **Not on HEAD.**
- o3: `84d7871b5` — account/invite/dev overview honesty + invite `--ds-*`. **Not on HEAD.**
- o8: tip-of-branch `6949a2fe0` **probe CLEAR / suite PARTIAL**; listed batch10 are ancestors. **Not on HEAD.**
- o9: `24a29672f` — Batch19 matrix; no newer PARTIAL errata SHA. **Not on HEAD.**
- Acceptance HEAD probes: **0** `--ds-*` CSS hits · migs stop at **153** starred.

## Matrix — Batch27 reconcile (updated tips)

| ID | Page / track status | classify | tip/docs vs code (honest) |
|----|---------------------|----------|---------------------------|
| **o10** deploy | sibling | **sibling CLEAR (tip says CLEAR) + merge WAITING** | Tip `3319a26c7`. **Not on HEAD.** |
| **o10** Ops | sibling | **sibling GREEN (Ops empty/fail honesty) + merge WAITING** | Tip `e1950e7f6`. **Not on HEAD.** |
| **mem-2** Batch9 | sibling | **sibling GREEN (list/settings forbidden honesty) + settings toggle WAITING + merge WAITING** | Tip `7d159cd39`. **Not on HEAD.** |
| **rag-2** soft-archive B6 | sibling | **sibling GREEN (WIRE + error-code honesty) + merge WAITING** | Tips `dba35b422` / `8261c3209`. **Not on HEAD.** |
| **feat-b** | sibling | **sibling GREEN (document-card + triad honesty) + merge WAITING** | Tips `84417c86d` / `a82c17859`. **Not on HEAD.** |
| **mod-2** Batch16/17 | sibling | **sibling CLEAR-by-inventory (tip says) + CT01 pending-API + merge WAITING** | Tips `a5af20f1f` / `88ee81d79`. **Not on HEAD.** |
| **o11** | sibling | **sibling GREEN (project-list honesty shells) + merge WAITING** | Tips `0539782b0` / `5be32cc2e`. **Not on HEAD.** |
| **o3** | sibling | **sibling GREEN thin (account/invite/dev overview + invite --ds-*) + merge WAITING** | Tip `84d7871b5`. **Not on HEAD.** |
| **o8** batch11 | sibling docs | **sibling GREEN docs; recovery probe CLEAR / suite PARTIAL (tip says) + merge WAITING** | Tip `6949a2fe0` (listed batch10 ancestors). **Not on HEAD.** |
| **o9** Batch19 docs | sibling docs | **sibling GREEN docs (Batch19 matrix) + merge WAITING** | Tip `24a29672f`; no newer PARTIAL errata. Distinct from wiring **IN HEAD** `3010dc281`. |
| **33 login max-depth** | sibling | **CLEAR** (formal; carried) + merge WAITING | Tips `5b28f5131` + `088d77dd3`. |
| **33 W06/E09/E16** | sibling | **PARTIAL** (carried; docs `3ff63f3d9`) — **NOT** fake PASS | o9 tip BLOCKED label stale vs SUPERSEDE. |
| **33 listDenied** | sibling | **injected / wiring only — NOT product PASS** | Tip **`f4a95cdd6`** (NOT `e865733ce`). |
| **33 overall** | sibling | **WAITING** (login CLEAR; suite PARTIAL ≠ CLEAR) | Carry briefly. Never fake GREEN/PASS. |
| **rag-1** Batch6 (carried) | sibling | **sibling GREEN + merge WAITING** | Tip `1dee7127e`. |
| **mod-5** poster (carried) | sibling | **sibling GREEN + merge WAITING** | Tips `61e97dd9c` / `f789512ab`. |

## Mig ID table (refreshed)

| Mig # | Lock owner | Sibling evidence (OUT of acceptance HEAD) | On acceptance HEAD? |
| --- | --- | --- | --- |
| **153** | starred (main-repo) | HEAD `153_account_starred_skill_ids.sql` | **Yes** |
| **154** | personal-agent | personal WT | **No** |
| **155** | personal-agent | personal WT | **No** |
| **156** | personal-agent | personal WT | **No** |
| **157** | **rag knowledge** | rag1 WT `157_knowledge_retrieve_chunks.sql` | **No** |
| **158** | **admin_tasks** | mod1 WT `158_admin_tasks.sql` | **No** |
| **159** | **personal deletion_marker** | personal F tip `253997fd6` — **no-push** | **No** |

## Carried Batch26 rows (brief)

| ID | classify |
|----|----------|
| mem-2 B8 / feat-b prior / mod-2 B15 / o11 home / o8 batch9 / o9 B17 docs | carried; refreshed above where tip advanced |
| rag-1 Batch6 / mod-5 poster / loading | sibling GREEN + WAITING |
| mod-4 / mem-1 / SoftImage / design-std Site-5 / feat-a P0 / C02–C03 / feat-c / personal F | WAITING / 159 no-push |
| mod-1 AdminTask **158** | WAITING; after personal 154–156 |
| o9 wiring-integrity | **IN HEAD** (`3010dc281`) |
| M-production-card / DD-* | Batch19 — **no upgrade** |
| merge/push | **NOT authorized** |
| personal **159** | **no-push** |
| **33 overall** | **WAITING** — login CLEAR; suite PARTIAL; listDenied `f4a95cdd6` ≠ PASS |

## Part B note — `--ds-*` / design-std-first

**On acceptance HEAD: still SKIP** (0 `--ds-*` CSS hits). Mainline `--ds-*` GREEN blocked until design-std merges first. Batch27 documents only.

## Acceptance track

Batch27 is **read-only inventory**. No Page canvas mega upgrades. No product code. No mig edits. Vitest **skipped**. **Not Batch26.1** — new `batch27.md`.

### Status for admin

**CLEAR-验收待命** for o6 Batch27 deliverable (docs ledger + Page 5r). Parallel merges **WAITING** / push not authorized. **33 overall WAITING**. No fake HEAD GREEN for OUT tips. Honest tip CLEAR/PARTIAL: o10 deploy CLEAR; mod-2 CLEAR-by-inventory; o8 probe CLEAR / suite PARTIAL.

### Suggested next (admin)

1. Order when authorized: **design-std → rag-1 → rag-2 → AdminTask 158 → brand shell**. Personal **159** no-push.
2. **33**: continue until PARTIAL→CLEAR; never treat Playwright "passed"/PARTIAL as product GREEN/PASS.
3. Do not ask o6 to fake HEAD GREEN for OUT tips; do not edit other tracks' mig files.

## Notes

- 0 canvas mega downgrades; Batch19 open/partial unchanged.
- Did not stage `.tmp-*` / sibling product files.
- Prefer skip vitest. Page `c57ce0ae` order **5r** after commit.
- o8: used tip-of-branch `6949a2fe0` (PARTIAL newer than listed batch10).
- o9: no newer PARTIAL errata; kept `24a29672f`.

## Commit tip

- Ledger tip: (this commit) — `docs(canvas): Batch27 acceptance ledger — o10/mem-2/rag-2/feat-b/mod-2/o11/o3/o8/o9`
- Base HEAD: `66fd3e5a8` · Prior ledger `8ffdbd046`
- Local only — do not push.
