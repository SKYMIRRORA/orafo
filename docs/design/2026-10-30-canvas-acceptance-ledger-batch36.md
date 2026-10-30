# Canvas acceptance ledger - Batch36 (o6)

AS_OF: 2026-10-31 ~00:46 Asia/Singapore - Batch36 docs-only ledger (new file; **not** Batch35 amend). Base HEAD: `88e22ad39` (Batch35 annotate SHA fill) / annotate `744aa70d7` / Batch35 ledger tip `0a0d4d9f1`. Local only - **do not push**. **merge/push still NOT authorized.**

Scope: verify listed Batch36 tip SHAs on disk; classify **OUT→WAITING** (or CLEAR/PARTIAL only when the tip honestly says so). **Parked honesty — do not invent CLEAR:** o11 brand tip `5c317dd1a` **parked**; feat-b honesty inventory tip `1f981ae70` / park `bfe8f23bc` **parked**. **33 carry (formal tip `9339f5e1d`)**: W06/E09 **PASS**; E16 **PARTIAL** → overall **PARTIAL / WAITING** — **not** fake GREEN. **mig 159 + 160 personal no-push** until sequencing authorized. **No product UI / mig edits.** Prefer skip vitest. No fake GREEN.

Hard avoid: poster/workbench export ownership (mod-5 owns export paths; this batch only ledgered mod-5 tip — did not edit those files); layer-animation* product rewrites from acceptance; G-04/Decision/DeepSeek/harness; fake mega / payment / GPU; never push; no history rewrite; **do NOT edit other tracks' migration files**; **do NOT amend Batch35**.

## Tips (acceptance branch)

| SHA | Role |
| --- | --- |
| b444a47fa | Batch36 ledger tip |
| `64592e5c3` | Batch36 annotate (tip SHA + Page 6a) |
| `88e22ad39` / `744aa70d7` / `0a0d4d9f1` | Batch35 annotate SHA fill + annotate + ledger |
| `e2741eadb` / `0bf419fc1` | Batch34 fixup + ledger |

## Mig lock (admin - MUST; Batch36: 159/160 both no-push)

Recorded for orafo admin. **o6 Batch36 notes only - does not create mig files.**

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
- **Batch36 disk check:** Acceptance HEAD still stops at **153** starred only (`150`–`153` present; **no** 154–160 on HEAD). HEAD `--ds-*` CSS hits still **0**.

## Admin board (Batch36 - write-in; still in force)

**Push still NOT authorized. Do not merge mainline.**

1. **personal mig 159**: continue **no-push**; not authorized. Batch H uses existing 159 schema only.
2. **personal mig 160**: sibling claim; **OUT of HEAD**; **no-push same as 159** until sequencing authorized.
3. **merge/push**: still **NOT authorized**; order unchanged: **design-std → rag-1 → rag-2 → AdminTask158 → brand shell**.
4. **33 (carry tip `9339f5e1d`)**: login max-depth **CLEAR** (`5b28f5131` + drawer `088d77dd3`); **W06 PASS**; **E09 PASS**; **E16 PARTIAL** (help/director/personal PASS; platform-console FAIL `developer:false`; o10 Ops honesty unrelated); listDenied **`f4a95cdd6`** (NOT `e865733ce`; not re-run); overall 33 **PARTIAL / WAITING** — **NOT** overall GREEN/PASS. Never fake GREEN/PASS from Playwright "3 passed".
5. **o11 brand parked** / **feat-b honesty parked**: note parked; **do not invent CLEAR**.

## Parallel tips (NOT ancestors of acceptance HEAD) - Batch36 reconcile

`git merge-base --is-ancestor <sha> HEAD` → **OUT** for all Batch36 key tips below. Do **not** mark Page canvas mega IDs done from OUT tips alone.

| Track | Branch / worktree | Key tip(s) | On HEAD? |
| --- | --- | --- | --- |
| **o11** brand **parked** | `ui/studio-nav-honest-states-20261030` (WT `orafo-brand-copy-r1020-39`) | tip `5c317dd1a` scrub leftover 灵感 search/empty chrome (chain: `d4b0aa8b3` → `e7632ce24` → `5c317dd1a`); admin: **brand parked** — note parked; **do not invent CLEAR** | **No** |
| **feat-b** honesty **parked** | `trackb/empty-loading-fail-2026-10-30` (WT `orafo-wt-trackb`) | park note `1f981ae70` (self-ref parked inventory tip `bfe8f23bc` at prior CLEAR-by-inventory `12a3366c4`); admin: honesty **parked** — note parked; **no fake CLEAR** | **No** |
| **mem-2** B14 | `mem2/track-b-ui` (WT `.local/mem2-20261030`) | feat `23a7a4608` prefs overview/race/intent honesty; handoff `54631982f` (B13 residual CLEAR inventory; **E2E still WAITING only**) | **No** |
| **mod-5** canvas-node thumbs | `mod5/track5-canvas-node-thumbs` (WT `mod5-poster-empty-error-20261030`) | fix `93d2141bd` honest onError for node media/candidate thumbs; docs `1f50fd681`; prior poster-layer `672f7bf18`/`438135933` carried | **No** |
| **o9** B32 matrix (+ after B31) | `fix/o9-batch13-docs-2026-10-30` (WT `orafo-o9-docs`) | **newer tip on disk** `1cee659ed` Batch32 honest matrix (peers WAITING + 33 W06/E09 PASS E16 PARTIAL); prior listed `6a96373f6` B31 is parent | **No** |
| **o8** batch21 | `docs/o8-help-20261030` (WT `.local/o8-help-20261030`) | tip `7b758ca04` batch21 sibling notes (feat-b/o11/mem-2/o9/o6/mod-5/o3); prior `94641ed2f` carried | **No** |
| **33** live-reverify 30o (carry) | `fix/live-reverify-w06-e09-e16-5b28-20261030` | tip `9339f5e1d` — W06/E09 **PASS**; E16 **PARTIAL**; overall **PARTIAL**; **SAME as Batch35** | **No** |
| **personal-agent** Batch H (carry) | `codex/personal-agent-audit-20261030` | `fede8413c`/`105950252` — **SAME as Batch35**; 主台未验; 159/160 no-push | **No** |
| **mem-1 parked** | `mem1/track-a-store` | park tip `b64687433` — **SAME** | **No** |
| **rag-1 parked** | `rag1/track-a-retrieve` | parked tip `c345ebd5f` — **SAME** | **No** |
| **rag-2 parked** | `rag2/track-b-ui` | tip `e86b97895` / body `016ff635f` — **SAME** | **No** |

Carried (still OUT unless noted): Batch35 feat-b workspace-text-tasks `12a3366c4` (now under parked inventory) · o11 创意示例/leftover `d4b0aa8b3`/`e7632ce24` · mod-5 poster-layer `672f7bf18` · o3 `c69361094` · o8 batch20 `94641ed2f` · o9 B31 `6a96373f6` · personal G `0e6512522`/`147ec20cf` (160 no-push) · personal F `253997fd6` (159 no-push) · design-std Site-5 `d0abbaa4c` · feat-a P0 `5b28f5131` · C02–C03 `0b6ac433b` · feat-c `ed3584325` · mod-1 AdminTask · SoftImage · **o9 wiring IN HEAD** `3010dc281`.

## Sources (docs / code - read-only)

- o11: `5c317dd1a` — scrub leftover 灵感 search/empty chrome. **Brand parked** (admin). **Not on HEAD.**
- feat-b: `1f981ae70` / `bfe8f23bc` — park honesty inventory at `12a3366c4`. **Honesty parked**. **Not on HEAD.**
- mem-2 B14: `23a7a4608` / `54631982f` — prefs overview/race/intent honesty; E2E WAITING. **Not on HEAD.**
- mod-5: `93d2141bd` / `1f50fd681` — canvas-node media/candidate thumbs onError honesty. **Not on HEAD.**
- o9 B32: `1cee659ed` (newer than listed `6a96373f6`) — honest matrix docs; peers WAITING; 33 W06/E09 PASS E16 PARTIAL noted. **Not on HEAD.**
- o8: `7b758ca04` — docs sibling batch21. **Not on HEAD.**
- 33 carry: `9339f5e1d` — W06/E09 PASS; E16 PARTIAL; overall PARTIAL. **Not on HEAD.**
- Acceptance HEAD probes: **0** `--ds-*` CSS hits · migs stop at **153** starred.

## Matrix - Batch36 reconcile (updated tips)

| ID | Page / track status | classify | tip/docs vs code (honest) |
|----|---------------------|----------|---------------------------|
| **o11** brand leftover scrub | sibling **parked** | **parked WAITING** — tip `5c317dd1a` exists (灵感 search/empty scrub after `e7632ce24`); admin: brand **parked**; **do not invent CLEAR**; prior 创意示例/leftover/discover/shownError carried as OUT only | Tip `5c317dd1a` (prior `e7632ce24` / `d4b0aa8b3` / `7aa1d8acc` / `52d596e21`). **Not on HEAD.** |
| **feat-b** honesty inventory | sibling **parked** | **parked WAITING** — park tip `1f981ae70` notes parked inventory `bfe8f23bc` at prior CLEAR-by-inventory `12a3366c4`; residual activity/shares OOS; **no fake CLEAR** this batch | Tips `1f981ae70` / `bfe8f23bc` (prior `12a3366c4` / `efbe6c88e` / `51a78746b`). **Not on HEAD.** |
| **mem-2** B14 prefs overview/race/intent | sibling | **sibling GREEN (settings overview reacts to prefs-off; GET/PUT race gate; intent warn when prefs off) + B13 residual CLEAR inventory + E2E WAITING + merge WAITING** | Tips `23a7a4608` / `54631982f` (prior B13 `91ae84cd1`/`b5b328fbb`). **Not on HEAD.** |
| **mod-5** canvas-node thumbs onError | sibling | **sibling GREEN (node media/candidate thumbs blank-on-fail → 预览暂不可用; failedSrc clear) + prior poster-layer/ShotPlan CLEAR carried + merge WAITING** | Tips `93d2141bd` / `1f50fd681` (prior `672f7bf18`/`438135933`). **Not on HEAD.** |
| **o9** B32 matrix | sibling docs | **sibling GREEN docs (Batch32 honest matrix; peers WAITING; notes 33 W06/E09 PASS E16 PARTIAL) + merge WAITING** | Tip `1cee659ed` (parent B31 `6a96373f6`). **Not on HEAD.** |
| **o8** batch21 | sibling docs | **sibling GREEN docs; recovery probe CLEAR / suite PARTIAL (carried) + merge WAITING** | Tip `7b758ca04` (prior `94641ed2f`). **Not on HEAD.** |
| **33** W06/E09/E16 | sibling | **W06 PASS · E09 PASS · E16 PARTIAL · overall PARTIAL/WAITING** — **NOT** overall GREEN — **carry Batch35** | Tip `9339f5e1d` handoff 30o. **Not on HEAD.** |
| **33 login max-depth** | sibling | **CLEAR** (formal; carried) + merge WAITING | Tips `5b28f5131` + `088d77dd3`. |
| **33 listDenied** | sibling | **injected / wiring only - NOT product PASS** | Tip **`f4a95cdd6`**. |
| **personal-agent** Batch H | sibling | **sibling GREEN (DeletionMarker async) + no new mig + 主台未验 + mig 160 no-push + merge WAITING** — **carry** | Tips `fede8413c` / `105950252`. **Not on HEAD.** |
| **mem-1** park B7 | sibling parked | **parked WAITING** — unchanged | Tip `b64687433`. **Not on HEAD.** |
| **rag-1** park B9 | sibling parked | **parked WAITING** — unchanged | Tip `c345ebd5f`. **Not on HEAD.** |
| **rag-2** park B8 | sibling parked | **parked WAITING** — unchanged | Tips `e86b97895` / `016ff635f`. **Not on HEAD.** |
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
| **159** | **personal deletion_marker** | personal F/G/H tips — **no-push**; H reuses schema | **No** |
| **160** | **personal-agent preferences** | personal Batch G `0e6512522` — sibling / **no-push same as 159** until sequencing authorized | **No** |

## Carried Batch35 rows (brief)

| ID | classify |
|----|----------|
| feat-b workspace-text-tasks / o11 创意示例 / mod-5 poster-layer / o3 / o8 batch20 / o9 B31 | carried; refreshed above where tip advanced or parked |
| parked mem-1 / rag-1 / rag-2 | **SAME tips as Batch35** |
| mem-2 B13 → B14 | advanced to B14; E2E still WAITING |
| personal Batch H / G / mig 160 | carried; **159/160 no-push** |
| mod-4 / SoftImage / design-std Site-5 / feat-a P0 / C02-C03 / feat-c / personal F | WAITING / 159 no-push |
| mod-1 AdminTask **158** | WAITING; after personal 154-156 |
| o9 wiring-integrity | **IN HEAD** (`3010dc281`) |
| M-production-card / DD-* | Batch19 - **no upgrade** |
| merge/push | **NOT authorized** |
| personal **159** / **160** | **no-push** (160 same as 159 until sequencing authorized) |
| **33 overall** | **PARTIAL / WAITING** - login CLEAR; W06/E09 PASS; E16 PARTIAL; listDenied `f4a95cdd6` ≠ PASS; **not** overall GREEN |

## Part B note - `--ds-*` / design-std-first

**On acceptance HEAD: still SKIP** (0 `--ds-*` CSS hits). Sibling o3 tip `c69361094` (carry) still maps `--ds-*` on creation-resource-hub (+ prior shells). Still sibling only, not mainline. Mainline `--ds-*` GREEN blocked until design-std merges first. Batch36 documents only.

## Acceptance track

Batch36 is **read-only inventory**. No Page canvas mega upgrades. No product code. No mig edits. Vitest **skipped**. **Not Batch35 amend** - new `batch36.md`.

### Status for admin

**CLEAR-验收待命** for o6 Batch36 deliverable (docs ledger + Page 6a). Parallel merges **WAITING** / push not authorized. **33 overall PARTIAL/WAITING** (W06/E09 PASS; E16 still PARTIAL → do not invent overall GREEN). **o11 brand parked** + **feat-b honesty parked** — noted; **no fake CLEAR**. No fake HEAD GREEN for OUT tips. Honest tip CLEAR/PARTIAL carried: feat-b prior CLEAR-by-inventory `12a3366c4` (now parked); 33 W06/E09 PASS + E16 PARTIAL; mod-2 B20 CLEAR inventory (carried); rag-1 Track A CLEAR-by-inventory + parked; mem-1 CLEAR-by-inventory + parked; rag-2 Batch7 CLEAR inventory + Batch8 parked WAITING; o8 probe CLEAR / suite PARTIAL. Sibling GREEN (not HEAD): mem-2 B14 prefs overview/race/intent; mod-5 canvas-node thumbs onError; o3 `--ds-*` shells; personal Batch H; o8/o9 docs; prior Batch35 slices under park where noted.

### Suggested next (admin)

1. Order when authorized: **design-std → rag-1 → rag-2 → AdminTask 158 → brand shell**. Personal **159** + **160** both **no-push** until sequencing authorized.
2. **33**: W06/E09 closed PASS; continue E16 until platform-console a11y lands; never treat Playwright "passed"/PARTIAL as product overall GREEN/PASS.
3. Do not ask o6 to fake HEAD GREEN for OUT tips; do not edit other tracks' mig files; do not invent CLEAR for **parked** o11 brand / feat-b honesty.
4. **mem-2**: B14 tip landed; E2E still WAITING — do not invent E2E CLEAR.
5. **o9**: disk tip advanced to B32 `1cee659ed` (after listed `6a96373f6`); still docs-only sibling.

## Notes

- 0 canvas mega downgrades; Batch19 open/partial unchanged.
- Did not stage `.tmp-*` / sibling product files.
- Prefer skip vitest. Page `c57ce0ae` order **6a** after commit.
- All Batch36 listed tips verified on disk; all **OUT** of acceptance HEAD. o9 newer tip `1cee659ed` verified on WT `orafo-o9-docs`.
- Mig **159/160**: both **no-push** (160 same as 159 until sequencing authorized).
- **33 honesty**: W06 PASS + E09 PASS + E16 PARTIAL → overall **PARTIAL/WAITING**, not GREEN.
- **Parked**: o11 brand `5c317dd1a`; feat-b honesty `1f981ae70`/`bfe8f23bc` — no fake CLEAR.

## Commit tip

- Ledger tip: b444a47fa (full b444a47fa495d5bfa678476f699b50e0bc0bb244) - docs(canvas): Batch36 acceptance ledger — o11/feat-b parked + mem-2 B14/mod-5/o9 B32/o8
- Annotate: 64592e5c3 fills tip SHA after Page order 6a
- Base HEAD: `88e22ad39` · Prior ledger `0a0d4d9f1` · annotate `744aa70d7`
- Local only - do not push.
