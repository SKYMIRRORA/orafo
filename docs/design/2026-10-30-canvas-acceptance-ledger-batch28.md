# Canvas acceptance ledger — Batch28 (o6)

AS_OF: 2026-10-30 ~23:47 Asia/Singapore — Batch28 docs-only ledger (new file; **not** Batch27 amend). Base HEAD: `9a6a3115c` (Batch27 fixup) / Batch27 ledger `6ee7ab861`. Local only — **do not push**. **merge/push still NOT authorized.**

Scope: verify listed Batch28 tip SHAs on disk; classify **OUT→WAITING** (or CLEAR/PARTIAL only when the tip honestly says so). Carry 33 SUPERSEDE briefly (login CLEAR; W06/E09/E16 PARTIAL; overall WAITING) — update only if a new formal tip appears. **No product UI / mig edits.** Prefer skip vitest. No fake GREEN.

Hard avoid: poster/workbench export (mod-5 owns); layer-animation*; product rewrites from acceptance; G-04/Decision/DeepSeek/harness; fake mega / payment / GPU; never push; no history rewrite; **do NOT edit other tracks' migration files**; **do NOT amend Batch27**.

## Tips (acceptance branch)

| SHA | Role |
| --- | --- |
| `32b6992df` | Batch28 ledger tip |
| `9a6a3115c` / `d72ae49cb` / `6ee7ab861` | Batch27 fixup + annotate + ledger |
| `66fd3e5a8` / `8eb80342a` / `2e11411ed` / `8307f913d` / `8ffdbd046` | Batch26 FYI #3 + #2 + #1 + annotate + ledger |

## Mig lock (admin — MUST; unchanged force)

Recorded for orafo admin. **o6 Batch28 notes only — does not create mig files.**

| ID | Owner / meaning |
| --- | --- |
| **153** | **starred** — main-repo reserved (`153_account_starred_skill_ids.sql` on acceptance HEAD) |
| **154–156** | **personal-agent** (`154_personal_conversation_deletion.sql` · `155_personal_conversation_read_state.sql` · `156_personal_conversation_fork.sql`) |
| **157** | **rag knowledge** (`157_knowledge_retrieve_chunks.sql` on `rag1/track-a-retrieve`) |
| **158** | **admin_tasks** (`158_admin_tasks.sql` on mod-1 sibling) |
| **159** | **personal deletion_marker** (`159_personal_conversation_deletion_marker.sql` on personal Batch F tip `253997fd6`) — **≠157**. **personal 159 no-push** (admin; continue). |

**Batch28 disk check:** Acceptance HEAD still stops at **153** starred (150–153 present; no 154–159 on this tip). Do **NOT** modify other tracks' mig files from this acceptance branch.

## Admin board (Batch28 — write-in; still in force; unchanged)

**Push still NOT authorized. Do not merge mainline.**

1. **personal mig 159**: continue **no-push**; not authorized.
2. **merge/push**: still **NOT authorized**; order unchanged: **design-std → rag-1 → rag-2 → AdminTask158 → brand shell**.
3. **33 (carry briefly)**: login max-depth **CLEAR** (`5b28f5131` + drawer `088d77dd3`); W06/E09/E16 **PARTIAL** (real-page evidence; docs `3ff63f3d9`; **NOT** fake PASS); listDenied **`f4a95cdd6`** (NOT `e865733ce`); overall 33 **WAITING**. Update only if a new formal tip lands. Never fake GREEN/PASS from Playwright.

## Parallel tips (NOT ancestors of acceptance HEAD) — Batch28 reconcile

`git merge-base --is-ancestor <sha> HEAD` → **OUT** for all Batch28 key tips below. Do **not** mark Page canvas mega IDs done from OUT tips alone.

| Track | Branch / worktree | Key tip(s) | On HEAD? |
| --- | --- | --- | --- |
| **rag-1 Batch7** | `rag1/track-a-retrieve` | tip `e141fa47f` (full `e141fa47ff7bc3e6822e1d1cfb6a38db3971670f`) — boundary honesty + **Track A CLEAR for rag-2**; vector/cloud still blocked; prior B6 `1dee7127e` | **No** |
| **mod-5 remainder** | `mod5/poster-remainder-honesty` | tip `3acd46b12` (full `3acd46b12894ee141e58d8d443e8dbbec11ea6ba`) editor base fail / empty layout review / fonts empty; baseline loading `f789512ab` | **No** |
| **o10 Logs** | `fix/platform-console-ops-runs-honesty-2026-10-30` | tip `f1e773ea0` (full `f1e773ea0aa657b3f74f6f61f16e421d342dfe77`) Logs 诊断账 runsLoad; parent Ops `e1950e7f6`; prior deploy CLEAR `3319a26c7` | **No** |
| **o11** | `ui/studio-nav-honest-states-20261030` | tip `a92910e52` (full `a92910e524ed05595ccaf7f4c04cafcab9f7cb6e`) brand scrub ORAFO_ hints — **CLEAR-by-inventory** (commit says); prior `5be32cc2e`/`0539782b0` | **No** |
| **mod-2 Batch18** | `mod2/r1021-22-creative-tools` | tip `8bad9e5cb` (full `8bad9e5cb2eceb8cbf425d9284a4d5974921a9e0`) skill-library LIST unauth/forbidden honesty; prior B17 CLEAR inventory `88ee81d79` | **No** |
| **o8 batch12** | `docs/o8-help-20261030` | tip `4f3e0e18a` (full `4f3e0e18ac78b23e724d73f43ce5a730b7ad1c7a`) sibling-honest listDenied + tip gap notes; prior probe CLEAR/suite PARTIAL `6949a2fe0` | **No** |
| **o9 Batch21** | `fix/o9-batch13-docs-2026-10-30` | tip `49a74470e` (full `49a74470e5d38419830ae11590fc9a077bcc5a44`) honest matrix peer WAITING; ancestry includes B20 `e7cb7d9dd` + B19 errata `b4196fa01` (already cross-referenced in tip tree) | **No** |

Carried (still OUT unless noted): Batch27 tips o10 deploy `3319a26c7` · mem-2 B9 `7d159cd39` · rag-2 `dba35b422`/`8261c3209` · feat-b `84417c86d`/`a82c17859` · mod-2 B16/B17 `a5af20f1f`/`88ee81d79` · o11 prior · o3 `84d7871b5` · mod-5 `61e97dd9c`/`f789512ab` · rag-1 B6 `1dee7127e` · 33 SUPERSEDE · mod-4 `a2479ddb5` · mem-1 `6c6a33ab3` · feat-a P0 `5b28f5131` · C02–C03 `0b6ac433b` · feat-c `ed3584325` · design-std Site-5 `d0abbaa4c` · personal F `253997fd6` (159 no-push) · mod-1 AdminTask · SoftImage · **o9 wiring IN HEAD** `3010dc281`.

## Sources (docs / code — read-only)

- rag-1 Batch7: `e141fa47f` + `docs/handoffs/R-1030-rag-track-a.md` — tip **Track A CLEAR for rag-2**; vector blocked. **Not on HEAD.**
- mod-5 remainder: `3acd46b12` + `docs/handoffs/R-1030-mod5-poster-remainder.md` (baseline `f789512ab`). **Not on HEAD.**
- o10 Logs: `f1e773ea0` + diagnostic honesty handoff; parent Ops `e1950e7f6`; 主台未验. **Not on HEAD.**
- o11: `a92910e52` — CLEAR-by-inventory brand scrub (commit body). **Not on HEAD.**
- mod-2 Batch18: `8bad9e5cb` — LIST unauth/forbidden honesty; CT01 still pending-API. **Not on HEAD.**
- o8 batch12: `4f3e0e18a` — docs sibling-honest; suite PARTIAL carried via `6949a2fe0`. **Not on HEAD.**
- o9 Batch21: `49a74470e` — matrix + B20/errata already in ancestry (`e7cb7d9dd` / `b4196fa01`). **Not on HEAD.**
- Acceptance HEAD probes: **0** `--ds-*` CSS hits · migs stop at **153** starred.

## Matrix — Batch28 reconcile (updated tips)

| ID | Page / track status | classify | tip/docs vs code (honest) |
|----|---------------------|----------|---------------------------|
| **rag-1** Batch7 | sibling | **sibling CLEAR (Track A tip says CLEAR for rag-2) + vector blocked + merge WAITING** | Tip `e141fa47f`. Keyword stand-in; **Not on HEAD.** |
| **mod-5** remainder | sibling | **sibling GREEN (remainder honesty) + merge WAITING** | Tip `3acd46b12` / baseline `f789512ab`. **Not on HEAD.** |
| **o10** Logs | sibling | **sibling GREEN (Logs diagnostic runsLoad) + merge WAITING** | Tip `f1e773ea0` (parent Ops `e1950e7f6`). 主台未验. **Not on HEAD.** |
| **o10** deploy (carried) | sibling | **sibling CLEAR (tip says CLEAR) + merge WAITING** | Tip `3319a26c7`. |
| **o11** brand scrub | sibling | **sibling CLEAR-by-inventory (tip says) + merge WAITING** | Tip `a92910e52`. **Not on HEAD.** |
| **mod-2** Batch18 | sibling | **sibling GREEN (LIST unauth/forbidden) + CT01 pending-API + merge WAITING** | Tip `8bad9e5cb` (prior inventory CLEAR `88ee81d79`). **Not on HEAD.** |
| **o8** batch12 | sibling docs | **sibling GREEN docs; recovery probe CLEAR / suite PARTIAL (carried) + merge WAITING** | Tip `4f3e0e18a` (prior `6949a2fe0`). **Not on HEAD.** |
| **o9** Batch21 docs | sibling docs | **sibling GREEN docs (Batch21 matrix; B20+errata in ancestry) + merge WAITING** | Tip `49a74470e`; errata/B20 already cross-ref'd. Distinct from wiring **IN HEAD** `3010dc281`. |
| **33 login max-depth** | sibling | **CLEAR** (formal; carried) + merge WAITING | Tips `5b28f5131` + `088d77dd3`. |
| **33 W06/E09/E16** | sibling | **PARTIAL** (carried; docs `3ff63f3d9`) — **NOT** fake PASS | o9 errata `b4196fa01` / tip `3ff63f3d9`. |
| **33 listDenied** | sibling | **injected / wiring only — NOT product PASS** | Tip **`f4a95cdd6`** (NOT `e865733ce`). |
| **33 overall** | sibling | **WAITING** (login CLEAR; suite PARTIAL ≠ CLEAR) | Carry briefly. Never fake GREEN/PASS. |
| **rag-2** / **mem-2** / **feat-b** / **o3** (carried) | sibling | **sibling GREEN + merge WAITING** | Batch27 tips unchanged. |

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

## Carried Batch27 rows (brief)

| ID | classify |
|----|----------|
| o10 Ops / mem-2 B9 / rag-2 soft-archive / feat-b / mod-2 B16–17 / o11 prior / o3 / o8 batch11 | carried; refreshed above where tip advanced |
| rag-1 Batch6 / mod-5 empty+loading | sibling GREEN + WAITING (Batch7/remainder supersede tip pointers) |
| mod-4 / mem-1 / SoftImage / design-std Site-5 / feat-a P0 / C02–C03 / feat-c / personal F | WAITING / 159 no-push |
| mod-1 AdminTask **158** | WAITING; after personal 154–156 |
| o9 wiring-integrity | **IN HEAD** (`3010dc281`) |
| M-production-card / DD-* | Batch19 — **no upgrade** |
| merge/push | **NOT authorized** |
| personal **159** | **no-push** |
| **33 overall** | **WAITING** — login CLEAR; suite PARTIAL; listDenied `f4a95cdd6` ≠ PASS |

## Part B note — `--ds-*` / design-std-first

**On acceptance HEAD: still SKIP** (0 `--ds-*` CSS hits). Mainline `--ds-*` GREEN blocked until design-std merges first. Batch28 documents only.

## Acceptance track

Batch28 is **read-only inventory**. No Page canvas mega upgrades. No product code. No mig edits. Vitest **skipped**. **Not Batch27 amend** — new `batch28.md`.

### Status for admin

**CLEAR-验收待命** for o6 Batch28 deliverable (docs ledger + Page 5s). Parallel merges **WAITING** / push not authorized. **33 overall WAITING**. No fake HEAD GREEN for OUT tips. Honest tip CLEAR/PARTIAL: rag-1 Track A CLEAR; o11 CLEAR-by-inventory; o10 deploy CLEAR (carried); o8 probe CLEAR / suite PARTIAL; 33 suite PARTIAL.

### Suggested next (admin)

1. Order when authorized: **design-std → rag-1 → rag-2 → AdminTask 158 → brand shell**. Personal **159** no-push.
2. **33**: continue until PARTIAL→CLEAR; never treat Playwright "passed"/PARTIAL as product GREEN/PASS.
3. Do not ask o6 to fake HEAD GREEN for OUT tips; do not edit other tracks' mig files.

## Notes

- 0 canvas mega downgrades; Batch19 open/partial unchanged.
- Did not stage `.tmp-*` / sibling product files.
- Prefer skip vitest. Page `c57ce0ae` order **5s** after commit.
- All Batch28 tips verified on disk; all **OUT** of acceptance HEAD.
- o9: tip `49a74470e` already includes errata (`b4196fa01`) + B20 (`e7cb7d9dd`) in ancestry — no separate missing cross-ref.

## Commit tip

- Ledger tip: `32b6992df` (full `32b6992dfaafc32655e3e1f3d27c67e93c37e9fb`) — `docs(canvas): Batch28 acceptance ledger — rag-1/mod-5/o10/o11/mod-2/o8/o9`
- Base HEAD: `9a6a3115c` · Prior ledger `6ee7ab861`
- Local only — do not push.
