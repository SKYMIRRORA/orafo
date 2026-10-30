# Canvas acceptance ledger - Batch29 (o6)

AS_OF: 2026-10-30 ~23:57 Asia/Singapore - Batch29 docs-only ledger (new file; **not** Batch28 amend). Base HEAD: `84e3ff387` (Batch28 annotate) / Batch28 ledger `32b6992df`. Local only - **do not push**. **merge/push still NOT authorized.**

Scope: verify listed Batch29 tip SHAs on disk; classify **OUT→WAITING** (or CLEAR/PARTIAL only when the tip honestly says so). Carry 33 SUPERSEDE briefly (login CLEAR; W06/E09/E16 PARTIAL; overall WAITING) - update only if a new formal tip appears. **No product UI / mig edits.** Prefer skip vitest. No fake GREEN.

Hard avoid: poster/workbench export (mod-5 owns); layer-animation*; product rewrites from acceptance; G-04/Decision/DeepSeek/harness; fake mega / payment / GPU; never push; no history rewrite; **do NOT edit other tracks' migration files**; **do NOT amend Batch28**.

## Tips (acceptance branch)

| SHA | Role |
| --- | --- |
| `90292a2e7` | Batch29 ledger tip |
| `84e3ff387` / `32b6992df` | Batch28 annotate + ledger |
| `9a6a3115c` / `6ee7ab861` | Batch27 fixup + ledger |

## Mig lock (admin - MUST; unchanged force)

Recorded for orafo admin. **o6 Batch29 notes only - does not create mig files.**

| ID | Owner / meaning |
| --- | --- |
| **153** | **starred** - main-repo reserved (`153_account_starred_skill_ids.sql` on acceptance HEAD) |
| **154-156** | **personal-agent** (`154_personal_conversation_deletion.sql` · `155_personal_conversation_read_state.sql` · `156_personal_conversation_fork.sql`) |
| **157** | **rag knowledge** (`157_knowledge_retrieve_chunks.sql` on `rag1/track-a-retrieve`) |
| **158** | **admin_tasks** (`158_admin_tasks.sql` on mod-1 sibling) |
| **159** | **personal deletion_marker** (`159_personal_conversation_deletion_marker.sql` on personal Batch F tip `253997fd6`) - **≠157**. **personal 159 no-push** (admin; continue). |

**Batch29 disk check:** Acceptance HEAD still stops at **153** starred (150-153 present; no 154-159 on this tip). Do **NOT** modify other tracks' mig files from this acceptance branch.

## Admin board (Batch29 - write-in; still in force; unchanged)

**Push still NOT authorized. Do not merge mainline.**

1. **personal mig 159**: continue **no-push**; not authorized.
2. **merge/push**: still **NOT authorized**; order unchanged: **design-std → rag-1 → rag-2 → AdminTask158 → brand shell**.
3. **33 (carry briefly)**: login max-depth **CLEAR** (`5b28f5131` + drawer `088d77dd3`); W06/E09/E16 **PARTIAL** (real-page evidence; docs `3ff63f3d9`; **NOT** fake PASS); listDenied **`f4a95cdd6`** (NOT `e865733ce`); overall 33 **WAITING**. Update only if a new formal tip lands. Never fake GREEN/PASS from Playwright.

## Parallel tips (NOT ancestors of acceptance HEAD) - Batch29 reconcile

`git merge-base --is-ancestor <sha> HEAD` → **OUT** for all Batch29 key tips below. Do **not** mark Page canvas mega IDs done from OUT tips alone.

| Track | Branch / worktree | Key tip(s) | On HEAD? |
| --- | --- | --- | --- |
| **mem-1 Batch5** | `mem1/track-a-store` | tip `038bec698` (full `038bec698c63fe419b6b33dd595e38e63f6f5f7f`) - list empty-vs-error + update/forget residual + OpenAPI; handoff record marks **Track A CLEAR**; branch later Batch6 CLEAR-by-inventory `5c4f95923` / tip HEAD `9342ae3de` | **No** |
| **o3** | `fix/r1018-01-model-mgmt-honest-2026-10-30` | tips `497e50d59` (full `497e50d59994c512ea41fd9f07555c91ab089a51`) developer agents empty honesty + center type-nav `--ds-*`; `31320d3fd` (full `31320d3fdc55f3a1b0640243fb59a8fcd746547c`) directory.css `--ds-*`; branch tip later `cce4330d3` runner.css | **No** |
| **o10 residual** | `fix/platform-console-ops-runs-honesty-2026-10-30` | tip `c186fee31` (full `c186fee311afa6a8a0211512e2e27dfcb2952469`) audit 401 + Ops refresh honesty; handoff **壳内 residual CLEAR**; parent Logs `f1e773ea0` | **No** |
| **rag-2 Batch7** | `rag2/track-b-ui` | tip HEAD `afc721a9f` (full `afc721a9fa3f8220ff7bd8db2afab9f63bfd5252`) Batch7 CLEAR inventory vs Track A `e141fa47f`; 主台未验 **WAITING**; no UI code this tip | **No** |
| **feat-b** | `trackb/empty-loading-fail-2026-10-30` | tip `8f082fb18` (full `8f082fb1847bba54610789dbab02964684992069`) workspace-assets + input-draft honesty triad; vitest honesty-failure-banner 12; handoff CLEAR inventory for those surfaces | **No** |
| **o11** | `ui/studio-nav-honest-states-20261030` | tip `8f3fb2385` (full `8f3fb2385c216c30cf6880e47b270c3b4fdc6080`) scrub support env names + export error.code; prior CLEAR-by-inventory `a92910e52`; branch tip later `3084cad86` shownError | **No** |
| **o8 batch13** | `docs/o8-help-20261030` | tip `27e320845` (full `27e320845b4e979bf7df0f7acb2d457436323160`) sibling tips o10/mod-2/o11/mod-5/rag-1 gaps; prior probe CLEAR/suite PARTIAL `6949a2fe0`; branch tip later `7b87ce4b5` batch14 | **No** |

Carried (still OUT unless noted): Batch28 tips rag-1 B7 `e141fa47f` · mod-5 remainder `3acd46b12` · o10 Logs `f1e773ea0` / deploy CLEAR `3319a26c7` · o11 prior `a92910e52` · mod-2 B18 `8bad9e5cb` · o8 `4f3e0e18a` · o9 B21 `49a74470e` · mem-2 B9 `7d159cd39` · rag-2 prior `dba35b422`/`8261c3209` · feat-b prior `84417c86d`/`a82c17859` · mod-2 B16/B17 · o3 prior `84d7871b5` · mod-5 `61e97dd9c`/`f789512ab` · rag-1 B6 `1dee7127e` · 33 SUPERSEDE · mod-4 `a2479ddb5` · mem-1 B4 `6c6a33ab3` · feat-a P0 `5b28f5131` · C02-C03 `0b6ac433b` · feat-c `ed3584325` · design-std Site-5 `d0abbaa4c` · personal F `253997fd6` (159 no-push) · mod-1 AdminTask · SoftImage · **o9 wiring IN HEAD** `3010dc281`.

## Sources (docs / code - read-only)

- mem-1 Batch5: `038bec698` + handoff tip record (Track A **CLEAR**); Batch6 inventory confirms CLEAR remains. **Not on HEAD.**
- o3: `497e50d59` / `31320d3fd` - developer agents empty honesty + `--ds-*` shell mapping (sibling only). **Not on HEAD.**
- o10 residual: `c186fee31` + `R-1030-platform-console-residual-audit-ops-refresh-honesty.md` - **壳内 residual CLEAR**; 主台未验. **Not on HEAD.**
- rag-2 Batch7: `afc721a9f` + `R-1030-rag-track-b.md` Batch7 CLEAR inventory; 主台 **WAITING**. **Not on HEAD.**
- feat-b: `8f082fb18` + workspace-assets/input-draft honesty handoff; CLEAR inventory for named surfaces. **Not on HEAD.**
- o11: `8f3fb2385` - brand scrub support env / export error.code. **Not on HEAD.**
- o8 batch13: `27e320845` - docs sibling gap notes; suite PARTIAL carried. **Not on HEAD.**
- Acceptance HEAD probes: **0** `--ds-*` CSS hits · migs stop at **153** starred.

## Matrix - Batch29 reconcile (updated tips)

| ID | Page / track status | classify | tip/docs vs code (honest) |
|----|---------------------|----------|---------------------------|
| **mem-1** Batch5 | sibling | **sibling CLEAR (Track A tip/handoff says CLEAR) + merge WAITING** | Tip `038bec698`. Later Batch6 CLEAR-by-inventory on same branch. **Not on HEAD.** |
| **o3** agents/ds | sibling | **sibling GREEN (empty honesty + `--ds-*` shell) + merge WAITING** | Tips `497e50d59` / `31320d3fd` (branch tip later `cce4330d3`). **Not on HEAD.** |
| **o10** residual | sibling | **sibling CLEAR (壳内 residual; tip says) + merge WAITING** | Tip `c186fee31` (parent Logs `f1e773ea0`). 主台未验. **Not on HEAD.** |
| **rag-2** Batch7 | sibling | **sibling CLEAR inventory (tip says) + 主台 WAITING + merge WAITING** | Tip `afc721a9f` vs Track A `e141fa47f`. **Not on HEAD.** |
| **feat-b** assets/draft | sibling | **sibling GREEN / CLEAR inventory (named surfaces; tip says) + merge WAITING** | Tip `8f082fb18`. **Not on HEAD.** |
| **o11** brand scrub | sibling | **sibling GREEN (env scrub) + prior CLEAR-by-inventory carried + merge WAITING** | Tip `8f3fb2385` (prior `a92910e52`; branch tip later `3084cad86`). **Not on HEAD.** |
| **o8** batch13 | sibling docs | **sibling GREEN docs; recovery probe CLEAR / suite PARTIAL (carried) + merge WAITING** | Tip `27e320845` (prior `6949a2fe0`; branch tip later `7b87ce4b5`). **Not on HEAD.** |
| **rag-1** Batch7 (carried) | sibling | **sibling CLEAR (Track A for rag-2) + vector blocked + merge WAITING** | Tip `e141fa47f`. |
| **33 login max-depth** | sibling | **CLEAR** (formal; carried) + merge WAITING | Tips `5b28f5131` + `088d77dd3`. |
| **33 W06/E09/E16** | sibling | **PARTIAL** (carried; docs `3ff63f3d9`) - **NOT** fake PASS | o9 errata / tip `3ff63f3d9`. |
| **33 listDenied** | sibling | **injected / wiring only - NOT product PASS** | Tip **`f4a95cdd6`** (NOT `e865733ce`). |
| **33 overall** | sibling | **WAITING** (login CLEAR; suite PARTIAL ≠ CLEAR) | Carry briefly. Never fake GREEN/PASS. |

## Mig ID table (refreshed)

| Mig # | Lock owner | Sibling evidence (OUT of acceptance HEAD) | On acceptance HEAD? |
| --- | --- | --- | --- |
| **153** | starred (main-repo) | HEAD `153_account_starred_skill_ids.sql` | **Yes** |
| **154** | personal-agent | personal WT | **No** |
| **155** | personal-agent | personal WT | **No** |
| **156** | personal-agent | personal WT | **No** |
| **157** | **rag knowledge** | rag1 WT `157_knowledge_retrieve_chunks.sql` | **No** |
| **158** | **admin_tasks** | mod1 WT `158_admin_tasks.sql` | **No** |
| **159** | **personal deletion_marker** | personal F tip `253997fd6` - **no-push** | **No** |

## Carried Batch28 rows (brief)

| ID | classify |
|----|----------|
| rag-1 B7 / mod-5 remainder / o10 Logs+deploy / o11 prior / mod-2 B18 / o8 batch12 / o9 B21 | carried; refreshed above where tip advanced |
| mem-2 B9 / feat-b prior / mod-2 B16-17 / o3 prior | sibling GREEN + WAITING |
| mod-4 / SoftImage / design-std Site-5 / feat-a P0 / C02-C03 / feat-c / personal F | WAITING / 159 no-push |
| mod-1 AdminTask **158** | WAITING; after personal 154-156 |
| o9 wiring-integrity | **IN HEAD** (`3010dc281`) |
| M-production-card / DD-* | Batch19 - **no upgrade** |
| merge/push | **NOT authorized** |
| personal **159** | **no-push** |
| **33 overall** | **WAITING** - login CLEAR; suite PARTIAL; listDenied `f4a95cdd6` ≠ PASS |

## Part B note - `--ds-*` / design-std-first

**On acceptance HEAD: still SKIP** (0 `--ds-*` CSS hits). Sibling o3 tips map `--ds-*` on developer-agent surfaces only - not mainline. Mainline `--ds-*` GREEN blocked until design-std merges first. Batch29 documents only.

## Acceptance track

Batch29 is **read-only inventory**. No Page canvas mega upgrades. No product code. No mig edits. Vitest **skipped**. **Not Batch28 amend** - new `batch29.md`.

### Status for admin

**CLEAR-验收待命** for o6 Batch29 deliverable (docs ledger + Page 5t). Parallel merges **WAITING** / push not authorized. **33 overall WAITING**. No fake HEAD GREEN for OUT tips. Honest tip CLEAR/PARTIAL: mem-1 Track A CLEAR; o10 residual CLEAR; rag-2 Batch7 CLEAR inventory; feat-b CLEAR inventory (named); rag-1 Track A CLEAR (carried); o10 deploy CLEAR (carried); o8 probe CLEAR / suite PARTIAL; 33 suite PARTIAL.

### Suggested next (admin)

1. Order when authorized: **design-std → rag-1 → rag-2 → AdminTask 158 → brand shell**. Personal **159** no-push.
2. **33**: continue until PARTIAL→CLEAR; never treat Playwright "passed"/PARTIAL as product GREEN/PASS.
3. Do not ask o6 to fake HEAD GREEN for OUT tips; do not edit other tracks' mig files.
4. Optional: note branch tips ahead of listed SHAs (mem-1 Batch6 `9342ae3de`, o3 `cce4330d3`, o11 `3084cad86`, o8 `7b87ce4b5`) — Batch29 ledgered the brief-listed tips only.

## Notes

- 0 canvas mega downgrades; Batch19 open/partial unchanged.
- Did not stage `.tmp-*` / sibling product files.
- Prefer skip vitest. Page `c57ce0ae` order **5t** after commit.
- All Batch29 listed tips verified on disk; all **OUT** of acceptance HEAD.
- mem-1: brief tip `038bec698` is Batch5 feature tip; handoff marks Track A CLEAR; Batch6 on same branch is CLEAR-by-inventory confirm (not amending brief tip).

## Commit tip

- Ledger tip: `90292a2e7` (full `90292a2e7078d35b340f6574f0e920f8851717ca`) - `docs(canvas): Batch29 acceptance ledger - mem-1/o3/o10/rag-2/feat-b/o11/o8`
- Base HEAD: `84e3ff387` · Prior ledger `32b6992df`
- Local only - do not push.
