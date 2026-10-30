# Canvas acceptance ledger - Batch37 (o6)

AS_OF: 2026-10-31 ~00:52 Asia/Singapore - Batch37 docs-only ledger (new file; **not** Batch36 amend). Base HEAD: `d72c57be0` (Batch36 annotate SHA fill) / annotate `64592e5c3` / Batch36 ledger tip `b444a47fa`. Local only - **do not push**. **merge/push still NOT authorized.**

Scope: verify listed Batch37 tip SHAs on disk; classify **OUT→WAITING** (or CLEAR/PARTIAL only when the tip honestly says so). **Parked honesty - do not invent CLEAR:** mem-2 B15 tip `3795560f5` **parked**; mod-5 leak inventory tip `4c32f5861` **parked**; carry o11 brand `5c317dd1a` parked + feat-b honesty `1f981ae70`/`bfe8f23bc` parked. **o9 B33**: tip found on disk `5242f654a` (was 进行中; status note → tip recorded; **no fake CLEAR**). **33 carry + E16 residual 中** (admin): formal tip still `9339f5e1d`; W06/E09 **PASS**; E16 **PARTIAL** → overall **PARTIAL / WAITING** - **not** fake GREEN / not fake CLEAR. **mig 159 + 160 personal no-push** until sequencing authorized. **No product UI / mig edits.** Prefer skip vitest. No fake GREEN.

Hard avoid: poster/workbench export ownership (mod-5 owns export paths; this batch only ledgered mod-5 inventory tip - did not edit those files); layer-animation* product rewrites from acceptance; G-04/Decision/DeepSeek/harness; fake mega / payment / GPU; never push; no history rewrite; **do NOT edit other tracks' migration files**; **do NOT amend Batch36**.

## Tips (acceptance branch)

| SHA | Role |
| --- | --- |
| `542e0a34c` | Batch37 ledger tip |
| `d1aa54d51` | Batch37 annotate (tip SHA + Page 6b) |
| `d72c57be0` / `64592e5c3` / `b444a47fa` | Batch36 annotate SHA fill + annotate + ledger |
| `88e22ad39` / `0a0d4d9f1` | Batch35 annotate SHA fill + ledger |

## Mig lock (admin - MUST; Batch37: 159/160 both no-push)

Recorded for orafo admin. **o6 Batch37 notes only - does not create mig files.**

| ID | Owner / meaning |
| --- | --- |
| **153** | **starred** - main-repo reserved (`153_account_starred_skill_ids.sql` on acceptance HEAD) |
| **154-156** | **personal-agent** (`154_personal_conversation_deletion.sql` · `155_personal_conversation_read_state.sql` · `156_personal_conversation_fork.sql`) |
| **157** | **rag knowledge** (`157_knowledge_retrieve_chunks.sql` on `rag1/track-a-retrieve`) |
| **158** | **admin_tasks** (`158_admin_tasks.sql` on mod-1 sibling) |
| **159** | **personal deletion_marker** (`159_personal_conversation_deletion_marker.sql` on personal Batch F / G / H / I) - **≠157**. **personal 159 no-push** (admin; continue). Batch I: **no new mig** (159 enough). |
| **160** | **personal-agent preferences** (`160_personal_agent_preferences.sql` on personal Batch G tip `0e6512522` / handoff `147ec20cf`) - **sibling claim / OUT of HEAD**. **160 no-push** - **same as 159** until sequencing authorized (admin). |

### Mig 159/160 note (flag for admin)

- **159**: continue **no-push**; not authorized. Batch I (`96217c360`) reuses 159 schema; does **not** add 161+.
- **160**: sibling claim recorded in Batch33; still **OUT of HEAD**; treat as **no-push** **same as 159** until admin authorizes sequencing. Do **not** invent HEAD GREEN for 160. Do **not** create/edit mig files from acceptance branch.
- **Batch37 disk check:** Acceptance HEAD still stops at **153** starred only (`150`-`153` present; **no** 154-160 on HEAD). HEAD `--ds-*` CSS hits still **0**.

## Admin board (Batch37 - write-in; still in force)

**Push still NOT authorized. Do not merge mainline.**

1. **personal mig 159**: continue **no-push**; not authorized. Batch I uses existing 159 schema only.
2. **personal mig 160**: sibling claim; **OUT of HEAD**; **no-push same as 159** until sequencing authorized.
3. **merge/push**: still **NOT authorized**; order unchanged: **design-std → rag-1 → rag-2 → AdminTask158 → brand shell**.
4. **33 (carry tip `9339f5e1d`) + E16 residual 中**: login max-depth **CLEAR** (`5b28f5131` + drawer `088d77dd3`); **W06 PASS**; **E09 PASS**; **E16 PARTIAL** (help/director/personal PASS; platform-console FAIL `developer:false`; o10 Ops honesty unrelated); listDenied **`f4a95cdd6`** (NOT `e865733ce`; not re-run); overall 33 **PARTIAL / WAITING** - **NOT** overall GREEN/PASS. Admin: **E16 residual 中** — status note only; **no new E16 tip** on disk beyond `9339f5e1d`; **no fake CLEAR**. Never fake GREEN/PASS from Playwright "3 passed".
5. **Parked (no fake CLEAR)**: mem-2 B15 `3795560f5`; mod-5 inventory `4c32f5861`; o11 brand `5c317dd1a`; feat-b honesty `1f981ae70`/`bfe8f23bc`.

## Parallel tips (NOT ancestors of acceptance HEAD) - Batch37 reconcile

`git merge-base --is-ancestor <sha> HEAD` → **OUT** for all Batch37 key tips below. Do **not** mark Page canvas mega IDs done from OUT tips alone.

| Track | Branch / worktree | Key tip(s) | On HEAD? |
| --- | --- | --- | --- |
| **mem-2** B15 **parked** | `mem2/track-b-ui` (WT `.local/mem2-20261030`) | handoff `3795560f5` Track B Batch15 CLEAR-by-inventory **parked** — WAITING E2E only (no UI code; after B14 `23a7a4608`/`54631982f`); admin: **parked** - **do not invent CLEAR** | **No** |
| **mod-5** leak inventory **parked** | `mod5/track5-leak-inventory` (WT `mod5-poster-empty-error-20261030`) | tip `4c32f5861` CLEAR-by-inventory **parked** (AUDIT+CLEAR+handoff; no code tip; base thumbs `93d2141bd`/`1f50fd681`); admin: **parked** - **no fake CLEAR** | **No** |
| **personal-agent** Batch I | `codex/personal-agent-audit-20261030` (WT `.local/personal-agent-20261030`) | feat `96217c360` DeletionMarker export revoke (export-kind refs); handoff `24d6038d8` (**隔离已验**; **主台未验**; no new mig; outbox/hard-scroll residual) | **No** |
| **o8** batch22 (+ newer batch23) | `docs/o8-help-20261030` (WT `.local/o8-help-20261030`) | listed tip `c45a61c16` batch22 sibling notes; **newer tip on disk** `e99494ba1` batch23 (parent=`c45a61c16`; mem-2/mod-5/parked o11+feat-b/o6/o9/pa-H) | **No** |
| **o9** B33 matrix | `fix/o9-batch13-docs-2026-10-30` (WT `orafo-o9-docs`) | tip `5242f654a` Batch33 honest matrix (peers WAITING; 33 W06/E09 PASS E16 PARTIAL maintained; parent B32 `1cee659ed`); was 进行中 → **tip found**; docs-only; **no fake CLEAR** | **No** |
| **33** E16 residual 中 (carry) | `fix/live-reverify-w06-e09-e16-5b28-20261030` | formal tip still `9339f5e1d` - W06/E09 **PASS**; E16 **PARTIAL**; overall **PARTIAL**; admin residual **中** — status note; **no new tip** | **No** |
| **o11** brand **parked** (carry B36) | `ui/studio-nav-honest-states-20261030` | tip `5c317dd1a` - **SAME parked**; **no fake CLEAR** | **No** |
| **feat-b** honesty **parked** (carry B36) | `trackb/empty-loading-fail-2026-10-30` | tips `1f981ae70`/`bfe8f23bc` - **SAME parked**; **no fake CLEAR** | **No** |
| **mem-1 parked** | `mem1/track-a-store` | park tip `b64687433` - **SAME** | **No** |
| **rag-1 parked** | `rag1/track-a-retrieve` | parked tip `c345ebd5f` - **SAME** | **No** |
| **rag-2 parked** | `rag2/track-b-ui` | tip `e86b97895` / body `016ff635f` - **SAME** | **No** |

Carried (still OUT unless noted): Batch36 mem-2 B14 `23a7a4608`/`54631982f` (now under B15 park) · mod-5 thumbs `93d2141bd`/`1f50fd681` (under inventory park) · o9 B32 `1cee659ed` · o8 batch21 `7b758ca04` · personal H `fede8413c`/`105950252` · personal G `0e6512522`/`147ec20cf` (160 no-push) · personal F `253997fd6` (159 no-push) · design-std Site-5 `d0abbaa4c` · feat-a P0 `5b28f5131` · C02-C03 `0b6ac433b` · feat-c `ed3584325` · mod-1 AdminTask · SoftImage · o3 `c69361094` · **o9 wiring IN HEAD** `3010dc281`.

## Sources (docs / code - read-only)

- mem-2 B15: `3795560f5` - CLEAR-by-inventory parked; WAITING E2E only. **Parked**. **Not on HEAD.**
- mod-5 inventory: `4c32f5861` - CLEAR-by-inventory parked (no code tip). **Parked**. **Not on HEAD.**
- personal-agent I: `96217c360` / `24d6038d8` - DeletionMarker export revoke; 隔离已验; 主台未验; no new mig. **Not on HEAD.**
- o8: listed `c45a61c16` + newer `e99494ba1` batch23. **Not on HEAD.**
- o9 B33: `5242f654a` (newer than B32 `1cee659ed`) - honest matrix docs; peers WAITING; 33 classification maintained. **Not on HEAD.**
- 33 carry + E16 residual 中: formal `9339f5e1d` only; no newer E16 tip. **Not on HEAD.**
- o11 / feat-b parked (carry): `5c317dd1a` / `1f981ae70`/`bfe8f23bc`. **Not on HEAD.**
- Acceptance HEAD probes: **0** `--ds-*` CSS hits · migs stop at **153** starred.

## Matrix - Batch37 reconcile (updated tips)

| ID | Page / track status | classify | tip/docs vs code (honest) |
|----|---------------------|----------|---------------------------|
| **mem-2** B15 CLEAR-by-inventory | sibling **parked** | **parked WAITING** - tip `3795560f5` handoff-only CLEAR-by-inventory parked after B14; E2E/main stack **WAITING only**; admin: **parked**; **do not invent CLEAR** | Tip `3795560f5` (prior B14 `23a7a4608`/`54631982f`). **Not on HEAD.** |
| **mod-5** leak inventory | sibling **parked** | **parked WAITING** - tip `4c32f5861` CLEAR-by-inventory parked (AUDIT+CLEAR; no code tip; prior thumbs/poster-layer carried); **no fake CLEAR** | Tip `4c32f5861` (prior `93d2141bd`/`1f50fd681`). **Not on HEAD.** |
| **personal-agent** Batch I export revoke | sibling | **sibling GREEN (export-kind DeletionMarker revoke worker + client ran_refs honesty; 隔离已验 harness+vitest) + 主台未验 + no new mig + outbox/hard-scroll residual + merge WAITING** | Tips `96217c360` / `24d6038d8` (prior H `fede8413c`). **Not on HEAD.** |
| **o8** batch22 (+23) | sibling docs | **sibling GREEN docs; recovery probe CLEAR / suite PARTIAL (carried) + merge WAITING** | Listed `c45a61c16`; newer `e99494ba1`. **Not on HEAD.** |
| **o9** B33 matrix | sibling docs | **sibling GREEN docs (Batch33 honest matrix; peers WAITING; notes 33 W06/E09 PASS E16 PARTIAL) + merge WAITING** - tip found (was 进行中); **no fake CLEAR** | Tip `5242f654a` (parent B32 `1cee659ed`). **Not on HEAD.** |
| **33** W06/E09/E16 + E16 residual 中 | sibling | **W06 PASS · E09 PASS · E16 PARTIAL · overall PARTIAL/WAITING** - admin **E16 residual 中** status note; **no new tip**; **NOT** overall GREEN - **carry** | Tip `9339f5e1d` handoff 30o. **Not on HEAD.** |
| **33 login max-depth** | sibling | **CLEAR** (formal; carried) + merge WAITING | Tips `5b28f5131` + `088d77dd3`. |
| **33 listDenied** | sibling | **injected / wiring only - NOT product PASS** | Tip **`f4a95cdd6`**. |
| **o11** brand leftover scrub | sibling **parked** | **parked WAITING** - **carry B36**; **no fake CLEAR** | Tip `5c317dd1a`. **Not on HEAD.** |
| **feat-b** honesty inventory | sibling **parked** | **parked WAITING** - **carry B36**; **no fake CLEAR** | Tips `1f981ae70` / `bfe8f23bc`. **Not on HEAD.** |
| **mem-1** park B7 | sibling parked | **parked WAITING** - unchanged | Tip `b64687433`. **Not on HEAD.** |
| **rag-1** park B9 | sibling parked | **parked WAITING** - unchanged | Tip `c345ebd5f`. **Not on HEAD.** |
| **rag-2** park B8 | sibling parked | **parked WAITING** - unchanged | Tips `e86b97895` / `016ff635f`. **Not on HEAD.** |
| **o3** ds shell | sibling | **sibling GREEN (`--ds-*` creation-resource-hub) + merge WAITING** (**carry**) | Tip `c69361094`. HEAD still **0** `--ds-*`. **Not on HEAD.** |

## Mig ID table (refreshed)

| Mig # | Lock owner | Sibling evidence (OUT of acceptance HEAD) | On acceptance HEAD? |
| --- | --- | --- | --- |
| **153** | starred (main-repo) | HEAD `153_account_starred_skill_ids.sql` | **Yes** |
| **154** | personal-agent | personal WT | **No** |
| **155** | personal-agent | personal WT | **No** |
| **156** | personal-agent | personal WT | **No** |
| **157** | **rag knowledge** | rag1 WT `157_knowledge_retrieve_chunks.sql` | **No** |
| **158** | **admin_tasks** | mod1 WT `158_admin_tasks.sql` | **No** |
| **159** | **personal deletion_marker** | personal F/G/H/I tips - **no-push**; I reuses schema | **No** |
| **160** | **personal-agent preferences** | personal Batch G `0e6512522` - sibling / **no-push same as 159** until sequencing authorized | **No** |

## Carried Batch36 rows (brief)

| ID | classify |
|----|----------|
| o11 brand parked / feat-b honesty parked | **SAME parked**; no fake CLEAR |
| mem-2 B14 → B15 parked | advanced to B15 park; E2E still WAITING |
| mod-5 thumbs → leak inventory parked | inventory seal parked; no fake CLEAR |
| o9 B32 → B33 tip `5242f654a` | tip found (was 进行中); docs WAITING |
| o8 batch21 → batch22 listed / batch23 newer | docs WAITING |
| parked mem-1 / rag-1 / rag-2 | **SAME tips as Batch36** |
| personal Batch H / G / mig 160 | carried under I; **159/160 no-push** |
| mod-4 / SoftImage / design-std Site-5 / feat-a P0 / C02-C03 / feat-c / personal F | WAITING / 159 no-push |
| mod-1 AdminTask **158** | WAITING; after personal 154-156 |
| o9 wiring-integrity | **IN HEAD** (`3010dc281`) |
| M-production-card / DD-* | Batch19 - **no upgrade** |
| merge/push | **NOT authorized** |
| personal **159** / **160** | **no-push** (160 same as 159 until sequencing authorized) |
| **33 overall** | **PARTIAL / WAITING** - login CLEAR; W06/E09 PASS; E16 PARTIAL (residual 中); listDenied `f4a95cdd6` ≠ PASS; **not** overall GREEN |

## Part B note - `--ds-*` / design-std-first

**On acceptance HEAD: still SKIP** (0 `--ds-*` CSS hits). Sibling o3 tip `c69361094` (carry) still maps `--ds-*` on creation-resource-hub (+ prior shells). Still sibling only, not mainline. Mainline `--ds-*` GREEN blocked until design-std merges first. Batch37 documents only.

## Acceptance track

Batch37 is **read-only inventory**. No Page canvas mega upgrades. No product code. No mig edits. Vitest **skipped**. **Not Batch36 amend** - new `batch37.md`.

### Status for admin

**CLEAR-验收待命** for o6 Batch37 deliverable (docs ledger + Page 6b). Parallel merges **WAITING** / push not authorized. **33 overall PARTIAL/WAITING** (W06/E09 PASS; E16 residual **中** / still PARTIAL → do not invent overall GREEN). **Parked** mem-2 B15 + mod-5 inventory + o11 brand + feat-b honesty - noted; **no fake CLEAR**. o9 B33 tip `5242f654a` found (was 进行中) - docs-only WAITING; **no fake CLEAR**. No fake HEAD GREEN for OUT tips. Honest tip CLEAR/PARTIAL carried: 33 W06/E09 PASS + E16 PARTIAL; o8 probe CLEAR / suite PARTIAL; prior CLEAR-by-inventory under park where noted (mem-2 B15, mod-5 inventory, feat-b, mem-1, rag-1, rag-2). Sibling GREEN (not HEAD): personal-agent Batch I export revoke (隔离已验 / 主台未验); o8/o9 docs; o3 `--ds-*` shells.

### Suggested next (admin)

1. Order when authorized: **design-std → rag-1 → rag-2 → AdminTask 158 → brand shell**. Personal **159** + **160** both **no-push** until sequencing authorized.
2. **33**: W06/E09 closed PASS; **E16 residual 中** — continue until platform-console a11y lands; never treat Playwright "passed"/PARTIAL as product overall GREEN/PASS; no fake CLEAR.
3. Do not ask o6 to fake HEAD GREEN for OUT tips; do not edit other tracks' mig files; do not invent CLEAR for **parked** mem-2 B15 / mod-5 inventory / o11 brand / feat-b honesty.
4. **mem-2**: B15 parked; E2E still WAITING only - do not invent E2E CLEAR.
5. **o9**: disk tip advanced to B33 `5242f654a` (after B32 `1cee659ed`); still docs-only sibling.
6. **o8**: listed `c45a61c16`; disk also has newer batch23 `e99494ba1`.
7. **personal-agent I**: export revoke thin slice landed; 主台未验; outbox tombstone / hard-scroll residual; 159/160 no-push.

## Notes

- 0 canvas mega downgrades; Batch19 open/partial unchanged.
- Did not stage `.tmp-*` / sibling product files.
- Prefer skip vitest. Page `c57ce0ae` order **6b** after commit.
- All Batch37 listed tips verified on disk; all **OUT** of acceptance HEAD. o9 B33 tip `5242f654a` verified on WT `orafo-o9-docs`. o8 newer tip `e99494ba1` verified on `docs/o8-help-20261030`.
- Mig **159/160**: both **no-push** (160 same as 159 until sequencing authorized).
- **33 honesty**: W06 PASS + E09 PASS + E16 PARTIAL (residual 中) → overall **PARTIAL/WAITING**, not GREEN.
- **Parked**: mem-2 B15 `3795560f5`; mod-5 inventory `4c32f5861`; o11 brand `5c317dd1a`; feat-b honesty `1f981ae70`/`bfe8f23bc` - no fake CLEAR.

## Commit tip

- Ledger tip: 542e0a34c (full 542e0a34cb56063ce270d7c546c7f853bb16bb16) - docs(canvas): Batch37 acceptance ledger - mem-2 B15/mod-5 parked + personal-I/o9 B33/o8 + E16 residual
- Annotate: d1aa54d51 (full d1aa54d51ac70baa33ea8063e048f441716deae0) fills tip SHA after Page order 6b
- Base HEAD: `d72c57be0` · Prior ledger `b444a47fa` · annotate `64592e5c3`
- Local only - do not push.