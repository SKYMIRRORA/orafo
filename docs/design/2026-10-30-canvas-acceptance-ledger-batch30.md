# Canvas acceptance ledger - Batch30 (o6)

AS_OF: 2026-10-31 ~00:05 Asia/Singapore - Batch30 docs-only ledger (new file; **not** Batch29 amend). Base HEAD: `bf251ff35` (Batch29 annotate) / Batch29 ledger `90292a2e7`. Local only - **do not push**. **merge/push still NOT authorized.**

Scope: verify listed Batch30 tip SHAs on disk; classify **OUT→WAITING** (or CLEAR/PARTIAL only when the tip honestly says so). Carry 33 SUPERSEDE briefly (login CLEAR; W06/E09/E16 PARTIAL; overall WAITING) - update only if a new formal tip appears. **No product UI / mig edits.** Prefer skip vitest. No fake GREEN.

Hard avoid: poster/workbench export ownership beyond documenting mod-5 tip (mod-5 owns export paths); layer-animation*; product rewrites from acceptance; G-04/Decision/DeepSeek/harness; fake mega / payment / GPU; never push; no history rewrite; **do NOT edit other tracks' migration files**; **do NOT amend Batch29**.

## Tips (acceptance branch)

| SHA | Role |
| --- | --- |
| `1df4ce42a` | Batch30 ledger tip |
| `bf251ff35` / `90292a2e7` | Batch29 annotate + ledger |
| `84e3ff387` / `32b6992df` | Batch28 annotate + ledger |

## Mig lock (admin - MUST; unchanged force)

Recorded for orafo admin. **o6 Batch30 notes only - does not create mig files.**

| ID | Owner / meaning |
| --- | --- |
| **153** | **starred** - main-repo reserved (`153_account_starred_skill_ids.sql` on acceptance HEAD) |
| **154-156** | **personal-agent** (`154_personal_conversation_deletion.sql` · `155_personal_conversation_read_state.sql` · `156_personal_conversation_fork.sql`) |
| **157** | **rag knowledge** (`157_knowledge_retrieve_chunks.sql` on `rag1/track-a-retrieve`) |
| **158** | **admin_tasks** (`158_admin_tasks.sql` on mod-1 sibling) |
| **159** | **personal deletion_marker** (`159_personal_conversation_deletion_marker.sql` on personal Batch F tip `253997fd6`) - **≠157**. **personal 159 no-push** (admin; continue). |

**Batch30 disk check:** Acceptance HEAD still stops at **153** starred (`backend/migrations/153_account_starred_skill_ids.sql` only; no 154-159 on this tip). Do **NOT** modify other tracks' mig files from this acceptance branch.

## Admin board (Batch30 - write-in; still in force; unchanged)

**Push still NOT authorized. Do not merge mainline.**

1. **personal mig 159**: continue **no-push**; not authorized.
2. **merge/push**: still **NOT authorized**; order unchanged: **design-std → rag-1 → rag-2 → AdminTask158 → brand shell**.
3. **33 (carry briefly)**: login max-depth **CLEAR** (`5b28f5131` + drawer `088d77dd3`); W06/E09/E16 **PARTIAL** (real-page evidence; docs `3ff63f3d9`; **NOT** fake PASS); listDenied **`f4a95cdd6`** (NOT `e865733ce`); overall 33 **WAITING**. Update only if a new formal tip lands. Never fake GREEN/PASS from Playwright.

## Parallel tips (NOT ancestors of acceptance HEAD) - Batch30 reconcile

`git merge-base --is-ancestor <sha> HEAD` → **OUT** for all Batch30 key tips below. Do **not** mark Page canvas mega IDs done from OUT tips alone.

| Track | Branch / worktree | Key tip(s) | On HEAD? |
| --- | --- | --- | --- |
| **mod-5** | `mod5/track5-next-honesty` | tip `272bed9ba` (full `272bed9ba69440d1c5ee6f7ec3d2e5c950e822b0`) - CandidatePreview blank-on-fail →「预览暂不可用」; vitest candidate-preview-honesty+failure-source-display **11 passed** (sibling); baseline prior remainder `3acd46b12` | **No** |
| **rag-1 B8/B9** | `rag1/track-a-retrieve` | B8 `08c924329` (full `08c924329c63e82f49de6c868f03b79ed1b80b49`) Track A **CLEAR-by-inventory** + grant ingest OpenAPI; B9 `c345ebd5f` (full `c345ebd5f97ff4d25ab1fa6a1836d66ac718e160`) OpenAPI PATCH sync + Track A **parked** checklist (rag-2 main-desk smoke keyed to B7/B8); embeddings/multi-axis/zh FTS/hard delete/dedicated upload still out | **No** |
| **mem-2 B10/B11** | `mem2/track-b-ui` | B10 `f8b4c7782` (full `f8b4c778287898a2821d0c7d55c58868fe6e91dc`) empty-page + pager leftovers (align mem-1 `038bec69`); B11 `5c29486e7` (full `5c29486e7dcc781d26339de23b8aa49ef9980e7b`) Track B **CLEAR-by-inventory** (B6–B10) + prefs/E2E **WAITING**; branch tip later `f69cce1fe` Batch12 parked | **No** |
| **mem-1 B6** | `mem1/track-a-store` | tip `5c4f95923` (brief `5c4f9592` → full `5c4f9592375b81270ce45cc07127cc6dff52075d`) Track A **CLEAR-by-inventory** + thin residual edge tests; prior B5 CLEAR `038bec698`; branch tip later `b64687433` Batch7 park | **No** |
| **o3** | `fix/r1018-01-model-mgmt-honest-2026-10-30` | tips `cce4330d3` (full `cce4330d31cc77cf313f5a41e1844229c4e67060`) runner.css `--ds-*`; `1ed244084` (full `1ed244084260f35e09175693dd5359f326cd923c`) media.css `--ds-*`; `b32a4042e` (full `b32a4042ef1839b8c15e2902de2745d8397c5fde`) account-center.css `--ds-*`; prior honesty CLEAR-by-inventory B7–B9 carried; branch tip later `2f48e56e3` workspace-settings | **No** |
| **feat-b** | `trackb/empty-loading-fail-2026-10-30` | tip `4487df8cb` (full `4487df8cba0aeeee83a2427888de659afaf0d2d2`) editor-draft-status honesty triad + inventory CLEAR; base prior `8f082fb18` | **No** |
| **o10** | `fix/transfer-uploads-honesty-2026-10-30` | tip `ee88a85ae` (full `ee88a85aeb5dfa4cd0e6fd72f6c4a4cdf848de42`) transfer-center uploads all-fail vs true-empty honesty; inventory cleared update-notice/backup/preview (no FE); branch tip later `702684abb` download journal | **No** |
| **o11** | `ui/studio-nav-honest-states-20261030` | tips `3084cad86` (full `3084cad8660b1ae287dceb53b6f07f156932a290`) studio/specialty/asset/support/film shownError; `683def026` (full `683def02632cffd2ce0b5d6ce46380975cfb32b9`) utility/messages/timeline-recovery shownError; prior scrub `8f3fb2385` / CLEAR-by-inventory `a92910e52`; branch tip later `e17959a58` | **No** |
| **o8 batch14** | `docs/o8-help-20261030` | tip `7b87ce4b5` (full `7b87ce4b5f16fab158578a783b72ef9ec64c886d`) docs sibling tips o10/feat-b/o11/o3/mem-1 gaps; prior probe CLEAR/suite PARTIAL `6949a2fe0`; branch tip later `c4ca548ed` batch15 | **No** |

Carried (still OUT unless noted): Batch29 tips mem-1 B5 `038bec698` · o3 prior `497e50d59`/`31320d3fd` · o10 residual `c186fee31` · rag-2 B7 `afc721a9f` · feat-b prior `8f082fb18` · o11 prior `8f3fb2385` · o8 batch13 `27e320845` · Batch28 rag-1 B7 `e141fa47f` · mod-5 remainder `3acd46b12` / loading `f789512ab` / empty-error `61e97dd9c` · o10 Logs `f1e773ea0` / deploy CLEAR `3319a26c7` · mod-2 B18 `8bad9e5cb` · o9 B21 `49a74470e` · mem-2 B9 `7d159cd39` · rag-2 prior soft-archive · feat-a P0 `5b28f5131` · C02–C03 `0b6ac433b` · feat-c `ed3584325` · design-std Site-5 `d0abbaa4c` · personal F `253997fd6` (159 no-push) · mod-1 AdminTask · SoftImage · **o9 wiring IN HEAD** `3010dc281`.

## Sources (docs / code - read-only)

- mod-5: `272bed9ba` + `R-1030-mod5-track5-next.md` - candidate-preview honesty; sibling vitest 11. **Not on HEAD.**
- rag-1: `08c924329` / `c345ebd5f` + `R-1030-rag-track-a.md` - Track A CLEAR-by-inventory + parked. **Not on HEAD.**
- mem-2: `f8b4c7782` / `5c29486e7` + `R-1030-memory-track-b.md` - B11 CLEAR-by-inventory; prefs/E2E WAITING. **Not on HEAD.**
- mem-1: `5c4f95923` + `R-1030-memory-track-a-clear-inventory.md` - Track A CLEAR-by-inventory. **Not on HEAD.**
- o3: `cce4330d3` / `1ed244084` / `b32a4042e` - developer/account `--ds-*` shell mapping (sibling only). **Not on HEAD.**
- feat-b: `4487df8cb` + trackb honesty inventory / editor-draft-status handoff. **Not on HEAD.**
- o10: `ee88a85ae` + `R-1030-transfer-uploads-all-fail-honesty.md`. **Not on HEAD.**
- o11: `3084cad86` / `683def026` - shownError routing. **Not on HEAD.**
- o8 batch14: `7b87ce4b5` - docs sibling gap notes; suite PARTIAL carried. **Not on HEAD.**
- Acceptance HEAD probes: **0** `--ds-*` CSS hits · migs stop at **153** starred.

## Matrix - Batch30 reconcile (updated tips)

| ID | Page / track status | classify | tip/docs vs code (honest) |
|----|---------------------|----------|---------------------------|
| **mod-5** candidate-preview | sibling | **sibling GREEN (honesty slice; tip vitest 11) + merge WAITING** | Tip `272bed9ba`. Poster-adjacent blank-on-fail closed on sibling. **Not on HEAD.** |
| **rag-1** B8/B9 | sibling | **sibling CLEAR-by-inventory (B8 tip says) + parked (B9) + merge WAITING**; vector/embeddings still blocked/out | Tips `08c924329` / `c345ebd5f`. Prior B7 `e141fa47f` carried. **Not on HEAD.** |
| **mem-2** B10/B11 | sibling | **sibling CLEAR-by-inventory (B11 tip says for B6–B10) + prefs/E2E WAITING + merge WAITING** | Tips `f8b4c7782` / `5c29486e7`. **Not on HEAD.** |
| **mem-1** B6 | sibling | **sibling CLEAR-by-inventory (Track A tip says) + merge WAITING** | Tip `5c4f95923` (expanded from `5c4f9592`). Prior B5 `038bec698` carried. **Not on HEAD.** |
| **o3** ds shell | sibling | **sibling GREEN (`--ds-*` runner/media/account-center) + prior honesty CLEAR-by-inventory carried + merge WAITING** | Tips `cce4330d3` / `1ed244084` / `b32a4042e`. HEAD still **0** `--ds-*`. **Not on HEAD.** |
| **feat-b** editor-draft | sibling | **sibling CLEAR inventory + GREEN honesty triad (tip says) + merge WAITING** | Tip `4487df8cb` (prior `8f082fb18`). **Not on HEAD.** |
| **o10** uploads honesty | sibling | **sibling GREEN (all-fail vs true-empty) + inventory CLEAR for named non-FE areas + merge WAITING** | Tip `ee88a85ae` (residual prior `c186fee31` carried). **Not on HEAD.** |
| **o11** shownError | sibling | **sibling GREEN (shownError routing) + prior scrub/CLEAR-by-inventory carried + merge WAITING** | Tips `3084cad86` / `683def026` (prior `8f3fb2385` / `a92910e52`). **Not on HEAD.** |
| **o8** batch14 | sibling docs | **sibling GREEN docs; recovery probe CLEAR / suite PARTIAL (carried) + merge WAITING** | Tip `7b87ce4b5` (prior `6949a2fe0` / `27e320845`). **Not on HEAD.** |
| **rag-2** B7 (carried) | sibling | **sibling CLEAR inventory + 主台 WAITING + merge WAITING** | Tip `afc721a9f`. |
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

## Carried Batch29 rows (brief)

| ID | classify |
|----|----------|
| mem-1 B5 / o3 prior agents / o10 residual / rag-2 B7 / feat-b assets / o11 scrub / o8 batch13 | carried; refreshed above where tip advanced |
| rag-1 B7 / mod-5 remainder+loading / o10 Logs+deploy / mod-2 B18 / o9 B21 | sibling CLEAR/GREEN + WAITING as prior |
| mod-4 / SoftImage / design-std Site-5 / feat-a P0 / C02-C03 / feat-c / personal F | WAITING / 159 no-push |
| mod-1 AdminTask **158** | WAITING; after personal 154-156 |
| o9 wiring-integrity | **IN HEAD** (`3010dc281`) |
| M-production-card / DD-* | Batch19 - **no upgrade** |
| merge/push | **NOT authorized** |
| personal **159** | **no-push** |
| **33 overall** | **WAITING** - login CLEAR; suite PARTIAL; listDenied `f4a95cdd6` ≠ PASS |

## Part B note - `--ds-*` / design-std-first

**On acceptance HEAD: still SKIP** (0 `--ds-*` CSS hits). Sibling o3 tips map `--ds-*` on developer-agent runner/media + account-center only - not mainline. Mainline `--ds-*` GREEN blocked until design-std merges first. Batch30 documents only.

## Acceptance track

Batch30 is **read-only inventory**. No Page canvas mega upgrades. No product code. No mig edits. Vitest **skipped**. **Not Batch29 amend** - new `batch30.md`.

### Status for admin

**CLEAR-验收待命** for o6 Batch30 deliverable (docs ledger + Page 5u). Parallel merges **WAITING** / push not authorized. **33 overall WAITING**. No fake HEAD GREEN for OUT tips. Honest tip CLEAR/PARTIAL: rag-1 Track A CLEAR-by-inventory + parked; mem-1 Track A CLEAR-by-inventory; mem-2 Track B CLEAR-by-inventory (prefs/E2E WAITING); feat-b CLEAR inventory (editor-draft); rag-2 Batch7 CLEAR inventory (carried); o10 residual CLEAR (carried); o10 deploy CLEAR (carried); o8 probe CLEAR / suite PARTIAL; 33 suite PARTIAL. Sibling GREEN (not HEAD): mod-5 candidate-preview; o3 `--ds-*` shells; o10 uploads honesty; o11 shownError; o8 docs.

### Suggested next (admin)

1. Order when authorized: **design-std → rag-1 → rag-2 → AdminTask 158 → brand shell**. Personal **159** no-push.
2. **33**: continue until PARTIAL→CLEAR; never treat Playwright "passed"/PARTIAL as product GREEN/PASS.
3. Do not ask o6 to fake HEAD GREEN for OUT tips; do not edit other tracks' mig files.
4. Optional: note branch tips ahead of listed SHAs (mem-2 Batch12 `f69cce1fe`, mem-1 Batch7 `b64687433`, o3 `2f48e56e3`, o10 `702684abb`, o11 `e17959a58`, o8 `c4ca548ed`) — Batch30 ledgered the brief-listed tips only.

## Notes

- 0 canvas mega downgrades; Batch19 open/partial unchanged.
- Did not stage `.tmp-*` / sibling product files.
- Prefer skip vitest. Page `c57ce0ae` order **5u** after commit.
- All Batch30 listed tips verified on disk; all **OUT** of acceptance HEAD.
- mem-1: brief prefix `5c4f9592` expands uniquely to `5c4f95923` (Batch6 CLEAR-by-inventory).

## Commit tip

- Ledger tip: `1df4ce42a` (full `1df4ce42abb316ca3017f2275b13aa83ee5515b5`) - `docs(canvas): Batch30 acceptance ledger — mod-5/rag-1/mem/o3/feat-b/o10/o11/o8`
- Base HEAD: `bf251ff35` · Prior ledger `90292a2e7`
- Local only - do not push.
