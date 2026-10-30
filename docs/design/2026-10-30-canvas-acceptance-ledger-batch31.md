# Canvas acceptance ledger — Batch31 (o6)

AS_OF: 2026-10-31 ~00:12 Asia/Singapore — Batch31 docs-only ledger (new file; **not** Batch30 amend). Base HEAD: `0f3e02cfa` (Batch30 annotate) / Batch30 ledger `1df4ce42a`. Local only — **do not push**. **merge/push still NOT authorized.**

Scope: verify listed Batch31 tip SHAs on disk; classify **OUT→WAITING** (or CLEAR/PARTIAL only when the tip honestly says so). Carry 33 SUPERSEDE briefly (login CLEAR; W06/E09/E16 PARTIAL; overall WAITING) — update only if a new formal tip appears. Record latest parked mem-1/mem-2/rag-1/rag-2 tips as parked WAITING. **No product UI / mig edits.** Prefer skip vitest. No fake GREEN.

Hard avoid: poster/workbench export ownership (mod-5 owns export paths); layer-animation* product rewrites from acceptance; G-04/Decision/DeepSeek/harness; fake mega / payment / GPU; never push; no history rewrite; **do NOT edit other tracks' migration files**; **do NOT amend Batch30**.

## Tips (acceptance branch)

| SHA | Role |
| --- | --- |
| 16cb8ccb | Batch31 ledger tip |
| `0f3e02cfa` / `1df4ce42a` | Batch30 annotate + ledger |
| `bf251ff35` / `90292a2e7` | Batch29 annotate + ledger |

## Mig lock (admin — MUST; unchanged force)

Recorded for orafo admin. **o6 Batch31 notes only — does not create mig files.**

| ID | Owner / meaning |
| --- | --- |
| **153** | **starred** — main-repo reserved (`153_account_starred_skill_ids.sql` on acceptance HEAD) |
| **154–156** | **personal-agent** (`154_personal_conversation_deletion.sql` · `155_personal_conversation_read_state.sql` · `156_personal_conversation_fork.sql`) |
| **157** | **rag knowledge** (`157_knowledge_retrieve_chunks.sql` on `rag1/track-a-retrieve`) |
| **158** | **admin_tasks** (`158_admin_tasks.sql` on mod-1 sibling) |
| **159** | **personal deletion_marker** (`159_personal_conversation_deletion_marker.sql` on personal Batch F tip `253997fd6`) — **≠157**. **personal 159 no-push** (admin; continue). |

**Batch31 disk check:** Acceptance HEAD still stops at **153** starred (`backend/migrations/153_account_starred_skill_ids.sql` only; no 154–159 on this tip). Do **NOT** modify other tracks' mig files from this acceptance branch.

## Admin board (Batch31 — write-in; still in force; unchanged)

**Push still NOT authorized. Do not merge mainline.**

1. **personal mig 159**: continue **no-push**; not authorized.
2. **merge/push**: still **NOT authorized**; order unchanged: **design-std → rag-1 → rag-2 → AdminTask158 → brand shell**.
3. **33 (carry briefly)**: login max-depth **CLEAR** (`5b28f5131` + drawer `088d77dd3`); W06/E09/E16 **PARTIAL** (real-page evidence; docs `3ff63f3d9`; **NOT** fake PASS); listDenied **`f4a95cdd6`** (NOT `e865733ce`); overall 33 **WAITING**. Update only if a new formal tip lands. Never fake GREEN/PASS from Playwright.

## Parallel tips (NOT ancestors of acceptance HEAD) — Batch31 reconcile

`git merge-base --is-ancestor <sha> HEAD` → **OUT** for all Batch31 key tips below. Do **not** mark Page canvas mega IDs done from OUT tips alone.

| Track | Branch / worktree | Key tip(s) | On HEAD? |
| --- | --- | --- | --- |
| **mod-2 B20/B21** | `mod2/r1021-22-creative-tools` (WT `orafo-wt-mod2-r1021-22`) | B20 `1d25dfc4f` (full `1d25dfc4f581528b74fcef213b04bec8d9b9d754`) **CLEAR inventory** + video/lipsync engine-strip honesty; B21 `5cd114e09` (full `5cd114e09f37ef3bb743e9914f566700731ae66a`) layer-animation capability-phase honesty; prior B18 `8bad9e5cb` carried | **No** |
| **o10 download** | `fix/transfer-uploads-honesty-2026-10-30` (WT `orafo-wt-transfer-uploads-honesty-20261030`) | tips `702684abb` (full `702684abb906eaf3e14e34ff43bd93c5bedd5d3d`) download journal unavailable vs true-empty; `a393738c3` (full `a393738c3c89323ee00f5a624ba3e86be0b1332b`) download handoff write-fail honesty; prior uploads `ee88a85ae` carried | **No** |
| **o11 shownError** | `ui/studio-nav-honest-states-20261030` (WT `orafo-brand-copy-r1020-39`) | tips `e17959a58` (full `e17959a58e70c8bca7e504a266ea762d79d8a735`) workbench shownError; `e2336a9e7` (full `e2336a9e73372435b3c7452c92416f89d9e62af6`) protocol shownError; `a2e45724d` (full `a2e45724db2a416b16ce2f0f071e456d0abd6cba`) draft/batch status shownError; prior `3084cad86`/`683def026` carried; branch tip later `26eef6295` | **No** |
| **o3 ds shell** | `fix/r1018-01-model-mgmt-honest-2026-10-30` (WT `.local/o3-models-20261030`) | tips `2f48e56e3` (full `2f48e56e34312b172f0d0a45e3c4cfadd3b4fe6f`) workspace-settings.css `--ds-*`; `e41238fef` (full `e41238feffd1e49838c2a00c17c7f90bca659963`) personal-center.css; `bc8806618` (full `bc88066181584928b9fb15c2dae4b4c3393d509e`) storage-space.css; `55a2693c9` (full `55a2693c979e512bcfa8825b0ae500397a97f004`) message-reading-polish.css; prior runner/media/account `cce4330d3`/`1ed244084`/`b32a4042e` carried; branch tip later `3b15c9d50` creative-team-center | **No** |
| **o9 B25** | `fix/o9-batch13-docs-2026-10-30` (WT `orafo-o9-docs`) | tip `1e5b5d127` (full `1e5b5d127041abea4c20cb3609e0e52a60504463`) Batch25 honest matrix — peer tips WAITING; prior B21 `49a74470e` / errata carried | **No** |
| **o8 batch16** | `docs/o8-help-20261030` (WT `.local/o8-help-20261030`) | tip `a8f848b19` (full `a8f848b193fb4850701cea6deaa97ebae3f830ea`) docs sibling tips feat-b/o10/o11/o3/mem/rag-1/o6-B29; prior batch14 `7b87ce4b5`; branch tip later `1b67ac78e` batch17 | **No** |
| **feat-b** (carry) | `trackb/empty-loading-fail-2026-10-30` (WT `orafo-wt-trackb`) | tip `4487df8cb` (full `4487df8cba0aeeee83a2427888de659afaf0d2d2`) editor-draft-status honesty triad + inventory CLEAR — **same tip as Batch30; re-verified on disk**; branch tip later `f7ea3a715` generation-history (not in Batch31 brief) | **No** |
| **mem-1 parked** | `mem1/track-a-store` (WT `.local/mem1-20261030`) | park tip `b64687433` (full `b646874332d29c62e1146eb81994da24f144f0ad`) Batch7 record park; park body `2f3256fd8` (full `2f3256fd82632a92984838a05e28d180e8c26e77`); prior CLEAR-by-inventory B6 `5c4f95923` | **No** |
| **mem-2 parked** | `mem2/track-b-ui` (WT `.local/mem2-20261030`) | park tip `f69cce1fe` (full `f69cce1fe36d51585b789fa997a476f52647abfe`) Batch12 parked — waiting prefs API + E2E; prior CLEAR-by-inventory B11 `5c29486e7` | **No** |
| **rag-1 parked** | `rag1/track-a-retrieve` (WT `.local/rag1-20261030`) | parked tip `c345ebd5f` (full `c345ebd5f97ff4d25ab1fa6a1836d66ac718e160`) Batch9 OpenAPI PATCH + Track A parked checklist; prior CLEAR-by-inventory B8 `08c924329` | **No** |
| **rag-2 parked** | `rag2/track-b-ui` (WT `.local/rag2-20261030`) | tip `e86b97895` (full `e86b978954dcaf475216723e335dcdd467cfa174`) Batch8 tip HEAD fill; park/WAITING body `016ff635f` (full `016ff635fd8bf99a065be8f03b81c304dea84c7c`) Batch8 main-desk smoke WAITING vs A tips e141/08c9/c345; prior CLEAR inventory B7 `afc721a9f` | **No** |

Carried (still OUT unless noted): Batch30 tips mod-5 `272bed9ba` · rag-1 B8 `08c924329` · mem-2 B10/B11 `f8b4c7782`/`5c29486e7` · mem-1 B6 `5c4f95923` · o3 prior `cce4330d3`/`1ed244084`/`b32a4042e` · o10 uploads `ee88a85ae` · o11 prior `3084cad86`/`683def026` · o8 batch14 `7b87ce4b5` · Batch29 mem-1 B5 `038bec698` · o10 residual `c186fee31` · rag-2 B7 `afc721a9f` · feat-b prior `8f082fb18` · o11 scrub `8f3fb2385` · Batch28 rag-1 B7 `e141fa47f` · mod-5 remainder `3acd46b12` / loading `f789512ab` / empty-error `61e97dd9c` · o10 Logs `f1e773ea0` / deploy CLEAR `3319a26c7` · mod-2 B18 `8bad9e5cb` · o9 B21 `49a74470e` · feat-a P0 `5b28f5131` · C02–C03 `0b6ac433b` · feat-c `ed3584325` · design-std Site-5 `d0abbaa4c` · personal F `253997fd6` (159 no-push) · mod-1 AdminTask · SoftImage · **o9 wiring IN HEAD** `3010dc281`.

## Sources (docs / code — read-only)

- mod-2: `1d25dfc4f` / `5cd114e09` — CLEAR inventory + engine-strip / capability-phase honesty. **Not on HEAD.**
- o10: `702684abb` / `a393738c3` — download journal + handoff write-fail honesty. **Not on HEAD.**
- o11: `e17959a58` / `e2336a9e7` / `a2e45724d` — shownError routing (workbench/protocol/draft-batch). **Not on HEAD.**
- o3: `2f48e56e3` / `e41238fef` / `bc8806618` / `55a2693c9` — more `--ds-*` shell CSS maps. **Not on HEAD.**
- o9 B25: `1e5b5d127` — honest matrix docs; peers WAITING. **Not on HEAD.**
- o8 batch16: `a8f848b19` — docs sibling gap notes. **Not on HEAD.**
- feat-b: `4487df8cb` — same tip as Batch30; re-verified. **Not on HEAD.**
- parked: mem-1 `b64687433` · mem-2 `f69cce1fe` · rag-1 `c345ebd5f` · rag-2 `e86b97895`/`016ff635f`. **Not on HEAD.**
- Acceptance HEAD probes: **0** `--ds-*` CSS hits · migs stop at **153** starred.

## Matrix — Batch31 reconcile (updated tips)

| ID | Page / track status | classify | tip/docs vs code (honest) |
|----|---------------------|----------|---------------------------|
| **mod-2** B20/B21 | sibling | **sibling CLEAR inventory (B20 tip says) + GREEN honesty (engine-strip / capability-phase) + merge WAITING** | Tips `1d25dfc4f` / `5cd114e09`. Prior B18 `8bad9e5cb` carried. **Not on HEAD.** |
| **o10** download honesty | sibling | **sibling GREEN (unavailable vs true-empty + write-fail honesty) + prior uploads GREEN carried + merge WAITING** | Tips `702684abb` / `a393738c3` (prior `ee88a85ae`). **Not on HEAD.** |
| **o11** shownError | sibling | **sibling GREEN (shownError routing expand) + prior scrub/CLEAR-by-inventory carried + merge WAITING** | Tips `e17959a58` / `e2336a9e7` / `a2e45724d`. Branch later `26eef6295` noted only. **Not on HEAD.** |
| **o3** ds shell | sibling | **sibling GREEN (`--ds-*` workspace/personal/storage/message shells) + prior runner/media/account carried + merge WAITING** | Tips `2f48e56e3` / `e41238fef` / `bc8806618` / `55a2693c9`. HEAD still **0** `--ds-*`. Branch later `3b15c9d50` noted. **Not on HEAD.** |
| **o9** B25 matrix | sibling docs | **sibling GREEN docs (honest matrix; peers WAITING) + merge WAITING** | Tip `1e5b5d127`. **Not on HEAD.** |
| **o8** batch16 | sibling docs | **sibling GREEN docs; recovery probe CLEAR / suite PARTIAL (carried) + merge WAITING** | Tip `a8f848b19` (prior `7b87ce4b5` / `6949a2fe0`). Branch later `1b67ac78e` noted. **Not on HEAD.** |
| **feat-b** editor-draft | sibling | **sibling CLEAR inventory + GREEN honesty triad (same tip as Batch30) + merge WAITING** | Tip `4487df8cb` re-verified. Branch later `f7ea3a715` not ledgered this batch. **Not on HEAD.** |
| **mem-1** park B7 | sibling parked | **parked WAITING** (Batch7 park after Track A CLEAR-by-inventory) | Tips `b64687433` / `2f3256fd8`; prior CLEAR `5c4f95923`. **Not on HEAD.** |
| **mem-2** park B12 | sibling parked | **parked WAITING** (prefs API + E2E) | Tip `f69cce1fe`; prior CLEAR-by-inventory `5c29486e7`. **Not on HEAD.** |
| **rag-1** park B9 | sibling parked | **parked WAITING** (Track A parked checklist; prior CLEAR-by-inventory B8) | Tip `c345ebd5f`; prior `08c924329`. Vector/embeddings still out. **Not on HEAD.** |
| **rag-2** park B8 | sibling parked | **parked WAITING** (main-desk smoke WAITING vs A tips) + prior B7 CLEAR inventory carried | Tips `e86b97895` / `016ff635f`; prior `afc721a9f`. **Not on HEAD.** |
| **mod-5** (carried) | sibling | **sibling GREEN (candidate-preview) + merge WAITING** | Tip `272bed9ba`. |
| **33 login max-depth** | sibling | **CLEAR** (formal; carried) + merge WAITING | Tips `5b28f5131` + `088d77dd3`. |
| **33 W06/E09/E16** | sibling | **PARTIAL** (carried; docs `3ff63f3d9`) — **NOT** fake PASS | o9 errata / tip `3ff63f3d9`. |
| **33 listDenied** | sibling | **injected / wiring only — NOT product PASS** | Tip **`f4a95cdd6`** (NOT `e865733ce`). |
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
| **159** | **personal deletion_marker** | personal F tip `253997fd6` — **no-push** | **No** |

## Carried Batch30 rows (brief)

| ID | classify |
|----|----------|
| mod-5 candidate-preview / rag-1 B8 CLEAR / mem CLEAR-by-inventory / o3 prior shells / o10 uploads / o11 prior shownError / o8 batch14 | carried; refreshed above where tip advanced |
| mod-2 B18 / o9 B21 / o10 Logs+deploy / rag-2 B7 | sibling CLEAR/GREEN + WAITING as prior |
| mod-4 / SoftImage / design-std Site-5 / feat-a P0 / C02–C03 / feat-c / personal F | WAITING / 159 no-push |
| mod-1 AdminTask **158** | WAITING; after personal 154–156 |
| o9 wiring-integrity | **IN HEAD** (`3010dc281`) |
| M-production-card / DD-* | Batch19 — **no upgrade** |
| merge/push | **NOT authorized** |
| personal **159** | **no-push** |
| **33 overall** | **WAITING** — login CLEAR; suite PARTIAL; listDenied `f4a95cdd6` ≠ PASS |

## Part B note — `--ds-*` / design-std-first

**On acceptance HEAD: still SKIP** (0 `--ds-*` CSS hits). Sibling o3 tips now also map `--ds-*` on workspace-settings / personal-center / storage-space / message-reading-polish (plus prior runner/media/account) — still sibling only, not mainline. Mainline `--ds-*` GREEN blocked until design-std merges first. Batch31 documents only.

## Acceptance track

Batch31 is **read-only inventory**. No Page canvas mega upgrades. No product code. No mig edits. Vitest **skipped**. **Not Batch30 amend** — new `batch31.md`.

### Status for admin

**CLEAR-验收待命** for o6 Batch31 deliverable (docs ledger + Page 5v). Parallel merges **WAITING** / push not authorized. **33 overall WAITING**. No fake HEAD GREEN for OUT tips. Honest tip CLEAR/PARTIAL: mod-2 B20 CLEAR inventory; feat-b CLEAR inventory (carried same tip); rag-1 Track A CLEAR-by-inventory + parked; mem-1/mem-2 CLEAR-by-inventory + parked; rag-2 Batch7 CLEAR inventory + Batch8 parked WAITING; o8 probe CLEAR / suite PARTIAL; 33 suite PARTIAL. Sibling GREEN (not HEAD): mod-2 honesty slices; o10 download honesty; o11 shownError expand; o3 `--ds-*` shells; o9/o8 docs; mod-5 candidate-preview (carried).

### Suggested next (admin)

1. Order when authorized: **design-std → rag-1 → rag-2 → AdminTask 158 → brand shell**. Personal **159** no-push.
2. **33**: continue until PARTIAL→CLEAR; never treat Playwright "passed"/PARTIAL as product GREEN/PASS.
3. Do not ask o6 to fake HEAD GREEN for OUT tips; do not edit other tracks' mig files.
4. Optional note: branch tips ahead of listed SHAs (o11 `26eef6295`, o3 `3b15c9d50`, o8 `1b67ac78e`, feat-b `f7ea3a715`) — Batch31 ledgered the brief-listed tips only; parked tips recorded as found on disk.

## Notes

- 0 canvas mega downgrades; Batch19 open/partial unchanged.
- Did not stage `.tmp-*` / sibling product files.
- Prefer skip vitest. Page `c57ce0ae` order **5v** after commit.
- All Batch31 listed tips verified on disk; all **OUT** of acceptance HEAD.
- feat-b `4487df8cb` identical to Batch30 tip — carry / re-verify OK.
- Parked tips cited: mem-1 `b64687433`, mem-2 `f69cce1fe`, rag-1 `c345ebd5f`, rag-2 `e86b97895`/`016ff635f`.

## Commit tip

- Ledger tip: 16cb8ccb (full 16cb8ccb8dcd5ecdf39e36a1b13079aacf2231a2) — docs(canvas): Batch31 acceptance ledger — mod-2/o10/o11/o3/o9/o8/feat-b + parked mem/rag
- Base HEAD: `0f3e02cfa` · Prior ledger `1df4ce42a`
- Local only — do not push.
