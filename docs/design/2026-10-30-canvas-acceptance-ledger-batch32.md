# Canvas acceptance ledger - Batch32 (o6)

AS_OF: 2026-10-31 ~00:18 Asia/Singapore - Batch32 docs-only ledger (new file; **not** Batch31 amend). Base HEAD: `29f95870d` (Batch31 annotate) / Batch31 ledger `16cb8ccb`. Local only - **do not push**. **merge/push still NOT authorized.**

Scope: verify listed Batch32 tip SHAs on disk; classify **OUT→WAITING** (or CLEAR/PARTIAL only when the tip honestly says so). Carry 33 SUPERSEDE briefly (login CLEAR; W06/E09/E16 PARTIAL; overall WAITING) - update only if a new formal tip appears. Rescan parked mem-1/mem-2/rag-1/rag-2 tips vs Batch31 (`b64687433`/`f69cce1fe`/`c345ebd5f`/`e86b97895`/`016ff635f`) and record any newer. **No product UI / mig edits.** Prefer skip vitest. No fake GREEN.

Hard avoid: poster/workbench export ownership (mod-5 owns export paths); layer-animation* product rewrites from acceptance; G-04/Decision/DeepSeek/harness; fake mega / payment / GPU; never push; no history rewrite; **do NOT edit other tracks' migration files**; **do NOT amend Batch31**.

## Tips (acceptance branch)

| SHA | Role |
| --- | --- |
| fd610e0b5 | Batch32 ledger tip |
| `29f95870d` / `16cb8ccb` | Batch31 annotate + ledger |
| `0f3e02cfa` / `1df4ce42a` | Batch30 annotate + ledger |

## Mig lock (admin - MUST; unchanged force)

Recorded for orafo admin. **o6 Batch32 notes only - does not create mig files.**

| ID | Owner / meaning |
| --- | --- |
| **153** | **starred** - main-repo reserved (`153_account_starred_skill_ids.sql` on acceptance HEAD) |
| **154-156** | **personal-agent** (`154_personal_conversation_deletion.sql` · `155_personal_conversation_read_state.sql` · `156_personal_conversation_fork.sql`) |
| **157** | **rag knowledge** (`157_knowledge_retrieve_chunks.sql` on `rag1/track-a-retrieve`) |
| **158** | **admin_tasks** (`158_admin_tasks.sql` on mod-1 sibling) |
| **159** | **personal deletion_marker** (`159_personal_conversation_deletion_marker.sql` on personal Batch F tip `253997fd6`) - **≠157**. **personal 159 no-push** (admin; continue). |

**Batch32 disk check:** Acceptance HEAD still stops at **153** starred (`backend/migrations/153_account_starred_skill_ids.sql` only; no 154-159 on this tip). Do **NOT** modify other tracks' mig files from this acceptance branch.

## Admin board (Batch32 - write-in; still in force; unchanged)

**Push still NOT authorized. Do not merge mainline.**

1. **personal mig 159**: continue **no-push**; not authorized.
2. **merge/push**: still **NOT authorized**; order unchanged: **design-std → rag-1 → rag-2 → AdminTask158 → brand shell**.
3. **33 (carry briefly)**: login max-depth **CLEAR** (`5b28f5131` + drawer `088d77dd3`); W06/E09/E16 **PARTIAL** (real-page evidence; docs `3ff63f3d9`; **NOT** fake PASS); listDenied **`f4a95cdd6`** (NOT `e865733ce`); overall 33 **WAITING**. Update only if a new formal tip lands. Never fake GREEN/PASS from Playwright.

## Parallel tips (NOT ancestors of acceptance HEAD) - Batch32 reconcile

`git merge-base --is-ancestor <sha> HEAD` → **OUT** for all Batch32 key tips below. Do **not** mark Page canvas mega IDs done from OUT tips alone.

| Track | Branch / worktree | Key tip(s) | On HEAD? |
| --- | --- | --- | --- |
| **o11 shownError** | `ui/studio-nav-honest-states-20261030` (WT `orafo-brand-copy-r1020-39`) | tip `26eef6295` (full `26eef6295984a026089bbc4309293a76a33bab73`) conversation/delivery/preview + journals/runtime/film-timeline shownError; prior Batch31 `e17959a58`/`e2336a9e7`/`a2e45724d` carried; WT tip matches brief | **No** |
| **o3 ds shell** | `fix/r1018-01-model-mgmt-honest-2026-10-30` (WT `.local/o3-models-20261030`) | tips `3b15c9d50` (full `3b15c9d506f7b9a98426ad6842d939b3772814d8`) creative-team-center.css `--ds-*`; `8ba7a6c3c` (full `8ba7a6c3ceb0cb4dc3434c7500997bd4f6469ddc`) knowledge-library.css `--ds-*`; prior Batch31 shells carried; **branch tip later** `ee251366e` platform-messages.css (not in Batch32 brief) | **No** |
| **feat-b** gen-history | `trackb/empty-loading-fail-2026-10-30` (WT `orafo-wt-trackb`) | tip `f7ea3a715` (full `f7ea3a715c7b8cc3550dd467fcae73094a2767ce`) generation-history honesty triad + inventory CLEAR (workspace-assets adjacency); prior editor-draft `4487df8cb` carried; WT tip matches brief | **No** |
| **o8 batch17** | `docs/o8-help-20261030` (WT `.local/o8-help-20261030`) | tip `1b67ac78e` (full `1b67ac78e91c112d997966dea3c61ed700e6a0c0`) docs sibling tips mod-2/o10/o11/o3/o9-B24/feat-b/rag-2; prior batch16 `a8f848b19` carried; **branch tip later** `cc9ebdb3c` batch18 (not in Batch32 brief) | **No** |
| **o9 B25** (re-verify/carry) | `fix/o9-batch13-docs-2026-10-30` (WT `orafo-o9-docs`) | tip `1e5b5d127` (full `1e5b5d127041abea4c20cb3609e0e52a60504463`) Batch25 honest matrix - peer tips WAITING; **same tip as Batch31; re-verified on disk**; **branch tip later** `7f1d9b727` Batch26 (not in Batch32 brief) | **No** |
| **mem-1 parked** | `mem1/track-a-store` (WT `.local/mem1-20261030`) | park tip `b64687433` - **SAME as Batch31** (rescan: no newer) | **No** |
| **mem-2 parked** | `mem2/track-b-ui` (WT `.local/mem2-20261030`) | park tip `f69cce1fe` - **SAME as Batch31** (rescan: no newer) | **No** |
| **rag-1 parked** | `rag1/track-a-retrieve` (WT `.local/rag1-20261030`) | parked tip `c345ebd5f` - **SAME as Batch31** (rescan: no newer) | **No** |
| **rag-2 parked** | `rag2/track-b-ui` (WT `.local/rag2-20261030`) | tip `e86b97895` / body `016ff635f` - **SAME as Batch31** (rescan: no newer) | **No** |

Carried (still OUT unless noted): Batch31 tips mod-2 B20/B21 `1d25dfc4f`/`5cd114e09` · o10 download `702684abb`/`a393738c3` · o11 prior shownError `e17959a58`/`e2336a9e7`/`a2e45724d` · o3 prior `--ds-*` `2f48e56e3`/`e41238fef`/`bc8806618`/`55a2693c9` · o8 batch16 `a8f848b19` · feat-b editor-draft `4487df8cb` · Batch30 mod-5 `272bed9ba` · rag-1 B8 `08c924329` · mem-2 B10/B11 `f8b4c7782`/`5c29486e7` · mem-1 B6 `5c4f95923` · o10 uploads `ee88a85ae` · Batch28 rag-1 B7 `e141fa47f` · mod-5 remainder/loading/empty `3acd46b12`/`f789512ab`/`61e97dd9c` · o10 Logs/deploy `f1e773ea0`/`3319a26c7` · mod-2 B18 `8bad9e5cb` · o9 B21 `49a74470e` · feat-a P0 `5b28f5131` · C02-C03 `0b6ac433b` · feat-c `ed3584325` · design-std Site-5 `d0abbaa4c` · personal F `253997fd6` (159 no-push) · mod-1 AdminTask · SoftImage · **o9 wiring IN HEAD** `3010dc281`.

## Sources (docs / code - read-only)

- o11: `26eef6295` - shownError on conversation history/archive, delivery + image-batch journals, runtime readiness, film-timeline preview. **Not on HEAD.**
- o3: `3b15c9d50` / `8ba7a6c3c` - more `--ds-*` shell CSS maps (creative-team-center / knowledge-library). **Not on HEAD.**
- feat-b: `f7ea3a715` - generation-history honesty triad + inventory CLEAR. **Not on HEAD.**
- o8 batch17: `1b67ac78e` - docs sibling gap notes. **Not on HEAD.**
- o9 B25: `1e5b5d127` - honest matrix docs (re-verify/carry); peers WAITING. **Not on HEAD.**
- parked rescan: mem-1 `b64687433` · mem-2 `f69cce1fe` · rag-1 `c345ebd5f` · rag-2 `e86b97895`/`016ff635f` - **no newer than Batch31**. **Not on HEAD.**
- Acceptance HEAD probes: **0** `--ds-*` CSS hits · migs stop at **153** starred.

## Matrix - Batch32 reconcile (updated tips)

| ID | Page / track status | classify | tip/docs vs code (honest) |
|----|---------------------|----------|---------------------------|
| **o11** shownError expand | sibling | **sibling GREEN (conversation/delivery/preview + journals/runtime/film shownError) + prior shownError/scrub carried + merge WAITING** | Tip `26eef6295` (prior `e17959a58`/`e2336a9e7`/`a2e45724d`). WT tip matches. **Not on HEAD.** |
| **o3** ds shell | sibling | **sibling GREEN (`--ds-*` creative-team-center + knowledge-library) + prior shells carried + merge WAITING** | Tips `3b15c9d50` / `8ba7a6c3c`. HEAD still **0** `--ds-*`. Branch later `ee251366e` noted. **Not on HEAD.** |
| **feat-b** generation-history | sibling | **sibling CLEAR inventory + GREEN honesty triad (loading≠empty≠fail) + prior editor-draft CLEAR carried + merge WAITING** | Tip `f7ea3a715` (prior `4487df8cb`). Inventory claims generation-history CLEAR this batch. **Not on HEAD.** |
| **o8** batch17 | sibling docs | **sibling GREEN docs; recovery probe CLEAR / suite PARTIAL (carried) + merge WAITING** | Tip `1b67ac78e` (prior `a8f848b19` / `6949a2fe0`). Branch later `cc9ebdb3c` noted. **Not on HEAD.** |
| **o9** B25 matrix | sibling docs | **sibling GREEN docs (honest matrix; peers WAITING) + merge WAITING** (same tip as Batch31; re-verified) | Tip `1e5b5d127`. Branch later `7f1d9b727` noted. **Not on HEAD.** |
| **mem-1** park B7 | sibling parked | **parked WAITING** - **unchanged vs Batch31** (rescan no newer) | Tip `b64687433`; prior CLEAR `5c4f95923`. **Not on HEAD.** |
| **mem-2** park B12 | sibling parked | **parked WAITING** - **unchanged vs Batch31** (rescan no newer) | Tip `f69cce1fe`; prior CLEAR-by-inventory `5c29486e7`. **Not on HEAD.** |
| **rag-1** park B9 | sibling parked | **parked WAITING** - **unchanged vs Batch31** (rescan no newer) | Tip `c345ebd5f`; prior `08c924329`. Vector/embeddings still out. **Not on HEAD.** |
| **rag-2** park B8 | sibling parked | **parked WAITING** - **unchanged vs Batch31** (rescan no newer) + prior B7 CLEAR inventory carried | Tips `e86b97895` / `016ff635f`; prior `afc721a9f`. **Not on HEAD.** |
| **mod-2** (carried) | sibling | **sibling CLEAR inventory (B20) + GREEN honesty + merge WAITING** | Tips `1d25dfc4f` / `5cd114e09`. |
| **o10** (carried) | sibling | **sibling GREEN download honesty + merge WAITING** | Tips `702684abb` / `a393738c3`. |
| **mod-5** (carried) | sibling | **sibling GREEN (candidate-preview) + merge WAITING** | Tip `272bed9ba`. |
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

## Carried Batch31 rows (brief)

| ID | classify |
|----|----------|
| mod-2 B20/B21 CLEAR inventory + honesty / o10 download / o11 prior shownError / o3 prior shells / o8 batch16 / feat-b editor-draft | carried; refreshed above where tip advanced |
| parked mem-1/mem-2/rag-1/rag-2 | **SAME tips as Batch31** (rescan no newer) |
| mod-5 candidate-preview / rag-1 B8 CLEAR / mem CLEAR-by-inventory | carried |
| mod-4 / SoftImage / design-std Site-5 / feat-a P0 / C02-C03 / feat-c / personal F | WAITING / 159 no-push |
| mod-1 AdminTask **158** | WAITING; after personal 154-156 |
| o9 wiring-integrity | **IN HEAD** (`3010dc281`) |
| M-production-card / DD-* | Batch19 - **no upgrade** |
| merge/push | **NOT authorized** |
| personal **159** | **no-push** |
| **33 overall** | **WAITING** - login CLEAR; suite PARTIAL; listDenied `f4a95cdd6` ≠ PASS |

## Part B note - `--ds-*` / design-std-first

**On acceptance HEAD: still SKIP** (0 `--ds-*` CSS hits). Sibling o3 tips now also map `--ds-*` on creative-team-center / knowledge-library (plus prior workspace/personal/storage/message/runner/media/account) - still sibling only, not mainline. Branch tip later `ee251366e` platform-messages.css noted only. Mainline `--ds-*` GREEN blocked until design-std merges first. Batch32 documents only.

## Acceptance track

Batch32 is **read-only inventory**. No Page canvas mega upgrades. No product code. No mig edits. Vitest **skipped**. **Not Batch31 amend** - new `batch32.md`.

### Status for admin

**CLEAR-验收待命** for o6 Batch32 deliverable (docs ledger + Page 5w). Parallel merges **WAITING** / push not authorized. **33 overall WAITING**. No fake HEAD GREEN for OUT tips. Honest tip CLEAR/PARTIAL: feat-b generation-history CLEAR inventory; feat-b prior editor-draft CLEAR inventory; mod-2 B20 CLEAR inventory (carried); rag-1 Track A CLEAR-by-inventory + parked; mem-1/mem-2 CLEAR-by-inventory + parked; rag-2 Batch7 CLEAR inventory + Batch8 parked WAITING; o8 probe CLEAR / suite PARTIAL; 33 suite PARTIAL. Sibling GREEN (not HEAD): o11 shownError expand; o3 `--ds-*` creative-team/knowledge shells; o8/o9 docs; mod-2 honesty slices; o10 download; mod-5 candidate-preview (carried).

### Suggested next (admin)

1. Order when authorized: **design-std → rag-1 → rag-2 → AdminTask 158 → brand shell**. Personal **159** no-push.
2. **33**: continue until PARTIAL→CLEAR; never treat Playwright "passed"/PARTIAL as product GREEN/PASS.
3. Do not ask o6 to fake HEAD GREEN for OUT tips; do not edit other tracks' mig files.
4. Optional note: branch tips ahead of listed SHAs (o3 `ee251366e`, o8 `cc9ebdb3c`, o9 `7f1d9b727`) - Batch32 ledgered the brief-listed tips only; parked tips unchanged vs Batch31.

## Notes

- 0 canvas mega downgrades; Batch19 open/partial unchanged.
- Did not stage `.tmp-*` / sibling product files.
- Prefer skip vitest. Page `c57ce0ae` order **5w** after commit.
- All Batch32 listed tips verified on disk; all **OUT** of acceptance HEAD.
- o9 `1e5b5d127` identical to Batch31 tip - carry / re-verify OK.
- Parked rescan: no newer than Batch31 (`b64687433`/`f69cce1fe`/`c345ebd5f`/`e86b97895`/`016ff635f`).

## Commit tip

- Ledger tip: fd610e0b5 (full fd610e0b5f2bd87d43de0df707617cda37cf48c5) - docs(canvas): Batch32 acceptance ledger - o11/o3/feat-b/o8/o9 + parked mem/rag
- Base HEAD: `29f95870d` · Prior ledger `16cb8ccb`
- Local only - do not push.
