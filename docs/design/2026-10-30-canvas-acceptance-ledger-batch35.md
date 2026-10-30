# Canvas acceptance ledger - Batch35 (o6)

AS_OF: 2026-10-31 ~00:38 Asia/Singapore - Batch35 docs-only ledger (new file; **not** Batch34 amend). Base HEAD: `e2741eadb` (Batch34 encoding fixup) / annotate `87cf7f1c2` / Batch34 ledger tip `0bf419fc1`. Local only - **do not push**. **merge/push still NOT authorized.**

Scope: verify listed Batch35 tip SHAs on disk; classify **OUT→WAITING** (or CLEAR/PARTIAL only when the tip honestly says so). **33 update (formal tip `9339f5e1d`)**: admin cites W06/E09 **PASS**; E16 **PARTIAL** — verified on disk via handoff `2026-10-30o-live-reverify-w06-e09-e16.md` + tip message. **Do not invent overall GREEN** while E16 remains PARTIAL (platform-console FAIL under `developer:false`). Overall 33 stays **PARTIAL / WAITING**. **mig 159 + 160 personal no-push** until sequencing authorized. personal-agent Batch H: **no new mig** (159 schema enough). **No product UI / mig edits.** Prefer skip vitest. No fake GREEN.

Hard avoid: poster/workbench export ownership (mod-5 owns export paths; this batch only ledgered mod-5 tip — did not edit those files); layer-animation* product rewrites from acceptance; G-04/Decision/DeepSeek/harness; fake mega / payment / GPU; never push; no history rewrite; **do NOT edit other tracks' migration files**; **do NOT amend Batch34**.

## Tips (acceptance branch)

| SHA | Role |
| --- | --- |
| 0a0d4d9f1 | Batch35 ledger tip |
| `e2741eadb` / `87cf7f1c2` / `0bf419fc1` | Batch34 fixup + annotate + ledger |
| `eb4bbd8eb` / `b02780e26` | Batch33 annotate + ledger |

## Mig lock (admin - MUST; Batch35: 159/160 both no-push)

Recorded for orafo admin. **o6 Batch35 notes only - does not create mig files.**

| ID | Owner / meaning |
| --- | --- |
| **153** | **starred** - main-repo reserved (`153_account_starred_skill_ids.sql` on acceptance HEAD) |
| **154-156** | **personal-agent** (`154_personal_conversation_deletion.sql` · `155_personal_conversation_read_state.sql` · `156_personal_conversation_fork.sql`) |
| **157** | **rag knowledge** (`157_knowledge_retrieve_chunks.sql` on `rag1/track-a-retrieve`) |
| **158** | **admin_tasks** (`158_admin_tasks.sql` on mod-1 sibling) |
| **159** | **personal deletion_marker** (`159_personal_conversation_deletion_marker.sql` on personal Batch F / G / H) - **≠157**. **personal 159 no-push** (admin; continue). Batch H: **no new mig** (159 enough). |
| **160** | **personal-agent preferences** (`160_personal_agent_preferences.sql` on personal Batch G tip `0e6512522` / handoff `147ec20cf`) — **sibling claim / OUT of HEAD**. **160 no-push** — **same as 159** until sequencing authorized (admin). |

### Mig 159/160 note (flag for admin)

- **159**: continue **no-push**; not authorized. Batch H (`fede8413c`) reuses 159 schema; does **not** add 161+.
- **160**: sibling claim recorded in Batch33; still **OUT of HEAD**; treat as **no-push** **same as 159** until admin authorizes sequencing. Do **not** invent HEAD GREEN for 160. Do **not** create/edit mig files from acceptance branch.
- **Batch35 disk check:** Acceptance HEAD still stops at **153** starred only (`150`–`153` present; **no** 154–160 on HEAD). HEAD `--ds-*` CSS hits still **0**.

## Admin board (Batch35 - write-in; still in force)

**Push still NOT authorized. Do not merge mainline.**

1. **personal mig 159**: continue **no-push**; not authorized. Batch H uses existing 159 schema only.
2. **personal mig 160**: sibling claim; **OUT of HEAD**; **no-push same as 159** until sequencing authorized.
3. **merge/push**: still **NOT authorized**; order unchanged: **design-std → rag-1 → rag-2 → AdminTask158 → brand shell**.
4. **33 (updated tip `9339f5e1d`)**: login max-depth **CLEAR** (`5b28f5131` + drawer `088d77dd3`); **W06 PASS**; **E09 PASS**; **E16 PARTIAL** (help/director/personal PASS; platform-console FAIL `developer:false`; o10 Ops honesty unrelated); listDenied **`f4a95cdd6`** (NOT `e865733ce`; not re-run); overall 33 **PARTIAL / WAITING** — **NOT** overall GREEN/PASS. Never fake GREEN/PASS from Playwright "3 passed".

## Parallel tips (NOT ancestors of acceptance HEAD) - Batch35 reconcile

`git merge-base --is-ancestor <sha> HEAD` → **OUT** for all Batch35 key tips below. Do **not** mark Page canvas mega IDs done from OUT tips alone.

| Track | Branch / worktree | Key tip(s) | On HEAD? |
| --- | --- | --- | --- |
| **feat-b** workspace-text-tasks | `trackb/empty-loading-fail-2026-10-30` (WT `orafo-wt-trackb`) | tip `12a3366c4` workspace-text-tasks empty honesty (parent workspace-anchors `efbe6c88e`); inventory CLEAR-by-inventory this triad slice; residual workspace-activity OOS | **No** |
| **o11** brand | `ui/studio-nav-honest-states-20261030` (WT `orafo-brand-copy-r1020-39`) | tips `d4b0aa8b3` 创意示例 rename; `e7632ce24` leftover auth/community/explore chrome (chain: `4541fed3f` → `52d596e21` → `7aa1d8acc` → `d4b0aa8b3` → `e7632ce24`) | **No** |
| **personal-agent** Batch H | `codex/personal-agent-audit-20261030` (WT `.local/personal-agent-20261030`) | feat `fede8413c` DeletionMarker async empty-refs cleanup; docs `105950252`; **no new mig** (159 enough); isolation PG+vitest; **主台未验**; prior G `0e6512522`/`147ec20cf` + mig 160 carried | **No** |
| **33** live-reverify 30o | `fix/live-reverify-w06-e09-e16-5b28-20261030` (WT `.local/live-reverify-5b28-20261030`) | tip `9339f5e1d` close W06/E09/E16 PARTIAL gaps — W06/E09 **PASS**; E16 **PARTIAL**; overall **PARTIAL**; handoff `docs/handoffs/2026-10-30o-live-reverify-w06-e09-e16.md`; prior PARTIAL docs `3ff63f3d9` | **No** |
| **mod-5** poster-layer | `mod5/track5-poster-layer-onerror` | tip `672f7bf18` poster layer img onError honesty; docs fill `438135933`; prior ShotPlan `8d321ec7c`/`4a7e2e6f9` carried | **No** |
| **o9** B31 matrix | `fix/o9-batch13-docs-2026-10-30` (WT `orafo-o9-docs`) | tip `6a96373f6` Batch31 honest matrix — peer tips WAITING (advances past B29 `a3f0a63e2`) | **No** |
| **o8** batch20 | `docs/o8-help-20261030` (WT `.local/o8-help-20261030`) | tip `94641ed2f` batch20 sibling notes (feat-b/o3/o11/personal/o9-B27/mod-5); prior `3fe6de6eb` carried | **No** |
| **mem-2** B13 (carry) | `mem2/track-b-ui` | tips `91ae84cd1`/`b5b328fbb` prefs toggle — **SAME as Batch34**; E2E WAITING | **No** |
| **mem-1 parked** | `mem1/track-a-store` | park tip `b64687433` — **SAME as Batch34** | **No** |
| **rag-1 parked** | `rag1/track-a-retrieve` | parked tip `c345ebd5f` — **SAME as Batch34** | **No** |
| **rag-2 parked** | `rag2/track-b-ui` | tip `e86b97895` / body `016ff635f` — **SAME as Batch34** | **No** |

Carried (still OUT unless noted): Batch34 feat-b workspace-anchors `efbe6c88e` · o11 discover/leftover `52d596e21`/`7aa1d8acc` · mod-5 ShotPlan `8d321ec7c` · o3 `c69361094` · o8 batch19 `3fe6de6eb` · o9 B29 `a3f0a63e2` · personal G `0e6512522`/`147ec20cf` (160 no-push) · personal F `253997fd6` (159 no-push) · design-std Site-5 `d0abbaa4c` · feat-a P0 `5b28f5131` · C02–C03 `0b6ac433b` · feat-c `ed3584325` · mod-1 AdminTask · SoftImage · **o9 wiring IN HEAD** `3010dc281`.

## Sources (docs / code - read-only)

- feat-b: `12a3366c4` — workspace-text-tasks empty honesty; CLEAR-by-inventory triad. **Not on HEAD.**
- o11: `d4b0aa8b3` / `e7632ce24` — 创意示例 rename + leftover auth/community/explore chrome. **Not on HEAD.**
- personal-agent H: `fede8413c` / `105950252` — DeletionMarker async empty-refs; no new mig; 隔离已验 / 主台未验. **Not on HEAD.**
- 33: `9339f5e1d` — W06/E09 PASS; E16 PARTIAL (platform-console developer:false); overall PARTIAL. **Not on HEAD.**
- mod-5: `438135933` / `672f7bf18` — poster layer onError honesty. **Not on HEAD.**
- o9 B31: `6a96373f6` — honest matrix docs; peers WAITING. **Not on HEAD.**
- o8: `94641ed2f` — docs sibling batch20. **Not on HEAD.**
- Acceptance HEAD probes: **0** `--ds-*` CSS hits · migs stop at **153** starred.

## Matrix - Batch35 reconcile (updated tips)

| ID | Page / track status | classify | tip/docs vs code (honest) |
|----|---------------------|----------|---------------------------|
| **feat-b** workspace-text-tasks | sibling | **sibling CLEAR-by-inventory (triad this slice) + GREEN honesty (empty-list role) + prior workspace-anchors/canvas-asset-drawer/gen-history/editor-draft CLEAR carried + merge WAITING** | Tip `12a3366c4` (prior `efbe6c88e` / `51a78746b` / `f7ea3a715` / `4487df8cb`). Residual workspace-activity OOS. **Not on HEAD.** |
| **o11** 创意示例 + leftover chrome | sibling | **sibling GREEN (explore rename 灵感→创意示例 + auth/community/explore leftover scrub) + prior discover/empty/shownError carried + merge WAITING** | Tips `d4b0aa8b3` / `e7632ce24` (prior `7aa1d8acc` / `52d596e21` / `4541fed3f` / `26eef6295`). **Not on HEAD.** |
| **personal-agent** Batch H | sibling | **sibling GREEN (DeletionMarker async empty-refs worker; isolation PG+vitest) + no new mig + 主台未验 + prior G prefs + mig 160 no-push + merge WAITING** | Tips `fede8413c` / `105950252`. Export/outbox/hard-scroll residual. **159/160 no-push**. **Not on HEAD.** |
| **33** W06/E09/E16 | sibling | **W06 PASS · E09 PASS · E16 PARTIAL · overall PARTIAL/WAITING** — **NOT** overall GREEN | Tip `9339f5e1d` handoff 30o. platform-console FAIL `developer:false`. Playwright "3 passed" ≠ product PASS. **Not on HEAD.** |
| **33 login max-depth** | sibling | **CLEAR** (formal; carried) + merge WAITING | Tips `5b28f5131` + `088d77dd3`. |
| **33 listDenied** | sibling | **injected / wiring only - NOT product PASS** | Tip **`f4a95cdd6`** (NOT `e865733ce`; not re-run in 30o). |
| **mod-5** poster-layer onError | sibling | **sibling GREEN (poster layer img onError honesty) + prior ShotPlan/auxiliary/candidate-preview CLEAR carried + merge WAITING** | Tips `672f7bf18` / `438135933` (prior `8d321ec7c`). **Not on HEAD.** |
| **o9** B31 matrix | sibling docs | **sibling GREEN docs (honest matrix; peers WAITING) + merge WAITING** | Tip `6a96373f6` (prior B29 `a3f0a63e2`). **Not on HEAD.** |
| **o8** batch20 | sibling docs | **sibling GREEN docs; recovery probe CLEAR / suite PARTIAL (carried) + merge WAITING** | Tip `94641ed2f` (prior `3fe6de6eb`). **Not on HEAD.** |
| **mem-2** B13 prefs toggle | sibling | **sibling GREEN (settings GET/PUT + honesty) + E2E WAITING + merge WAITING** — **carry Batch34** | Tips `91ae84cd1` / `b5b328fbb`. **Not on HEAD.** |
| **mem-1** park B7 | sibling parked | **parked WAITING** — unchanged vs Batch34 | Tip `b64687433`. **Not on HEAD.** |
| **rag-1** park B9 | sibling parked | **parked WAITING** — unchanged vs Batch34 | Tip `c345ebd5f`. **Not on HEAD.** |
| **rag-2** park B8 | sibling parked | **parked WAITING** — unchanged vs Batch34 | Tips `e86b97895` / `016ff635f`. **Not on HEAD.** |
| **o3** ds shell | sibling | **sibling GREEN (`--ds-*` creation-resource-hub) + prior shells carried + merge WAITING** (**carry**; same tip as B34) | Tip `c69361094`. HEAD still **0** `--ds-*`. **Not on HEAD.** |

## Mig ID table (refreshed)

| Mig # | Lock owner | Sibling evidence (OUT of acceptance HEAD) | On acceptance HEAD? |
| --- | --- | --- | --- |
| **153** | starred (main-repo) | HEAD `153_account_starred_skill_ids.sql` | **Yes** |
| **154** | personal-agent | personal WT | **No** |
| **155** | personal-agent | personal WT | **No** |
| **156** | personal-agent | personal WT | **No** |
| **157** | **rag knowledge** | rag1 WT `157_knowledge_retrieve_chunks.sql` | **No** |
| **158** | **admin_tasks** | mod1 WT `158_admin_tasks.sql` | **No** |
| **159** | **personal deletion_marker** | personal F/G/H tips — **no-push**; H reuses schema | **No** |
| **160** | **personal-agent preferences** | personal Batch G `0e6512522` — sibling / **no-push same as 159** until sequencing authorized | **No** |

## Carried Batch34 rows (brief)

| ID | classify |
|----|----------|
| feat-b workspace-anchors / o11 discover / mod-5 ShotPlan / o3 / o8 batch19 / o9 B29 | carried; refreshed above where tip advanced |
| parked mem-1 / rag-1 / rag-2 | **SAME tips as Batch34** |
| mem-2 B13 | carried; E2E WAITING |
| personal Batch G / mig 160 | carried; **160 no-push**; Batch H advances DeletionMarker async on 159 |
| mod-4 / SoftImage / design-std Site-5 / feat-a P0 / C02-C03 / feat-c / personal F | WAITING / 159 no-push |
| mod-1 AdminTask **158** | WAITING; after personal 154-156 |
| o9 wiring-integrity | **IN HEAD** (`3010dc281`) |
| M-production-card / DD-* | Batch19 - **no upgrade** |
| merge/push | **NOT authorized** |
| personal **159** / **160** | **no-push** (160 same as 159 until sequencing authorized) |
| **33 overall** | **PARTIAL / WAITING** - login CLEAR; W06/E09 PASS; E16 PARTIAL; listDenied `f4a95cdd6` ≠ PASS; **not** overall GREEN |

## Part B note - `--ds-*` / design-std-first

**On acceptance HEAD: still SKIP** (0 `--ds-*` CSS hits). Sibling o3 tip `c69361094` (carry) still maps `--ds-*` on creation-resource-hub (+ prior shells). Still sibling only, not mainline. Mainline `--ds-*` GREEN blocked until design-std merges first. Batch35 documents only.

## Acceptance track

Batch35 is **read-only inventory**. No Page canvas mega upgrades. No product code. No mig edits. Vitest **skipped**. **Not Batch34 amend** - new `batch35.md`.

### Status for admin

**CLEAR-验收待命** for o6 Batch35 deliverable (docs ledger + Page 5z). Parallel merges **WAITING** / push not authorized. **33 overall PARTIAL/WAITING** (W06/E09 PASS advanced; E16 still PARTIAL → do not invent overall GREEN). No fake HEAD GREEN for OUT tips. Honest tip CLEAR/PARTIAL: feat-b workspace-text-tasks CLEAR-by-inventory; feat-b prior CLEAR inventory slices; 33 W06/E09 PASS + E16 PARTIAL; mod-2 B20 CLEAR inventory (carried); rag-1 Track A CLEAR-by-inventory + parked; mem-1 CLEAR-by-inventory + parked; rag-2 Batch7 CLEAR inventory + Batch8 parked WAITING; o8 probe CLEAR / suite PARTIAL. Sibling GREEN (not HEAD): feat-b text-tasks; o11 创意示例 + leftover chrome; personal Batch H DeletionMarker async; o3 `--ds-*` shells; personal Batch G + mig 160 claim; o8/o9 docs; mod-5 poster-layer onError; mem-2 B13 prefs toggle (E2E WAITING).

### Suggested next (admin)

1. Order when authorized: **design-std → rag-1 → rag-2 → AdminTask 158 → brand shell**. Personal **159** + **160** both **no-push** until sequencing authorized.
2. **33**: W06/E09 closed PASS; continue E16 until platform-console a11y lands (needs developer:true account or o10 a11y tablist — currently gated); never treat Playwright "passed"/PARTIAL as product overall GREEN/PASS.
3. Do not ask o6 to fake HEAD GREEN for OUT tips; do not edit other tracks' mig files.
4. **personal-agent H**: DeletionMarker async empty-refs landed isolation-only; export/outbox/hard-scroll residual; 主台未验; no new mig.
5. **mem-2**: B13 settings tip carried; E2E still WAITING — do not invent E2E CLEAR.

## Notes

- 0 canvas mega downgrades; Batch19 open/partial unchanged.
- Did not stage `.tmp-*` / sibling product files.
- Prefer skip vitest. Page `c57ce0ae` order **5z** after commit.
- All Batch35 listed tips verified on disk; all **OUT** of acceptance HEAD.
- Mig **159/160**: both **no-push** (160 same as 159 until sequencing authorized). Batch H: no new mig.
- **33 honesty**: W06 PASS + E09 PASS + E16 PARTIAL → overall **PARTIAL/WAITING**, not GREEN.

## Commit tip

- Ledger tip: 0a0d4d9f1 (full 0a0d4d9f1d0c010b69bd2e03a47cefb316878b13) - docs(canvas): Batch35 acceptance ledger — feat-b/o11/personal-H/33/mod-5/o9/o8
- Annotate: (this commit) fills tip SHA after Page order 5z
- Base HEAD: `e2741eadb` · Prior ledger `0bf419fc1` · annotate `87cf7f1c2`
- Local only - do not push.