# Canvas acceptance ledger - Batch24 (o6)

AS_OF: 2026-10-30 ~23:05 Asia/Singapore — read-only acceptance reconcile. Base: Batch23 annotate tip `07fc31f2b` (ledger `99fba1c70` / annotate `9da1a4c2d`). Local only — **do not push**. **merge/push still NOT authorized.**

Scope: refresh tips for **feat-a CLEAR (P0)** · **C02–C03** · **feat-c** · **design-std Site-5** · **personal F (mig 159)** · **rag-1** · **33 复验中** (was BLOCKED at `f1864cb9e`; fix tip `5b28f5131` available; no live CLEAR tip yet). Carry Batch20–23 拍板 + mig lock. **No business/product UI code. No mig file edits. No C02–C06 implementation.** Never invent GREEN on acceptance HEAD. No workbench 图文/海报顶栏导出; no poster-*; no rewrite of `9e0afea4c`.

Hard avoid: poster/workbench 导出 (mod-5); layer-animation*; feat-b/c product rewrites from acceptance; G-04/Decision/DeepSeek/harness; fake 制作卡 mega / payment / GPU; never push; no history rewrite; **do NOT edit other tracks' migration files**.

## Tips (acceptance branch)

| SHA | Role |
| --- | --- |
| *(this tip)* | Batch24 ledger tip |
| `07fc31f2b` / `9da1a4c2d` / `99fba1c70` | Batch23 BOM-strip + annotate + ledger |
| `5b4f59d38` / `d0730136a` | Batch22 annotate + ledger |
| `dd6862d83` / `94daf69bf` | Batch21 annotate + ledger |
| `e15cd9369` / `6dd151809` | Batch20 annotate + ledger |

## Mig lock (admin 裁定 — MUST; unchanged force)

Recorded for orafo admin (禁空等). **o6 Batch24 notes only — does not create mig files.**

| ID | Owner / meaning |
| --- | --- |
| **153** | **starred** — main-repo reserved (`153_account_starred_skill_ids.sql` on acceptance HEAD) |
| **154–156** | **personal-agent** (`154_personal_conversation_deletion.sql` · `155_personal_conversation_read_state.sql` · `156_personal_conversation_fork.sql`) |
| **157** | **rag knowledge** (`157_knowledge_retrieve_chunks.sql` on `rag1/track-a-retrieve`) |
| **158** | **admin_tasks** (`158_admin_tasks.sql` on mod-1 sibling) |
| **159** | **personal deletion_marker** (`159_personal_conversation_deletion_marker.sql` on personal Batch F tip `253997fd6`) — **≠157**. **personal 159 no-push** (admin). |

**Batch24 disk check:** personal tip `253997fd6` (+ handoff `9b5f04a7a`) **commits** mig **159** (aligns with lock). Acceptance HEAD still stops at **153** starred (no 154–159). Do **NOT** modify other tracks' mig files from this acceptance branch.

## Admin 拍板序 (unchanged; still in force)

**Push still NOT authorized. Do not merge mainline.**

1. **design-std** first (before mainline `--ds-*` GREEN)
2. **rag-1** (**157**) → **rag-2**
3. **AdminTask 158** after personal **154–156** (and personal **159** deletion_marker — **no-push** until admin authorizes)
4. **brand shell** (then **icon deferred** / rules-only)

**P0 this AS_OF (admin):** **feat-a CLEAR** (`5b28f5131`) + **33 复验中** (live W06/E09/E16 re-probe after fix; do **not** invent live GREEN).

C02–C06: assigned **33/feat-c** — o6 **ledger only**. C02–C03 sibling tip landed; C04–C06 on feat-c sibling; 33 live still **复验中**.

## Parallel tips (NOT ancestors of acceptance HEAD) — Batch24 reconcile

`git merge-base --is-ancestor <sha> HEAD` → **OUT** for all key tips below. Do **not** mark Page canvas mega IDs done from OUT tips alone.

| Track | Branch / worktree | Key tip(s) | On HEAD? |
| --- | --- | --- | --- |
| **feat-a** P0 | `feat-a/honesty-empty-error-20261030` · `orafo-feat-a-wt` | **CLEAR** tip `5b28f5131` (starred getSnapshot cache; stops post-login max update depth). Prior batch-4 park `ce3428769` / batch-3 `d5d7e566e` | **No** |
| **C02–C03** | `fix/c02-c03-home-ux-20261030` · `.local/c02-c03-home-ux-20261030` | code `40e810896` + handoff tip `0b6ac433b` (dedupe proof + ResilientImage thumbs; SoftImage not landed; `--ds-*` deferred) | **No** |
| **feat-c** | `feat-c/honesty-empty-error-20261030` · `orafo-feat-c` | tip `ed3584325` SkillInvocation honest entry shell + skill-detail `--ds-*`; prior C04–C06 `34da7d346` | **No** |
| **design-std Site-5** | `design/libtv-frontend-standard` · `.local/design-std-20261030` | Site-1..4 token batches + **Site-5** docs `d0abbaa4c` GREEN checklist/audits; WT has `web/styles/design-tokens.css` | **No** |
| **personal F** | `codex/personal-agent-audit-20261030` · `.local/personal-agent-20261030` | feat tip `253997fd6` + handoff `9b5f04a7a` (soft jump + DeletionMarker pending **mig 159**; 隔离已验 · 主台未验) | **No** |
| **rag-1** | `rag1/track-a-retrieve` · `.local/rag1-20261030` | tip `050c2b5e4` Batch5 OpenAPI honesty + soft archive + upload stub; mig **157** on branch | **No** |
| **33** 实页 | `fix/live-verify-w06-e09-e16-20261030` · `.local/live-verify-w06-e09-e16-20261030` | was **BLOCKED** tip `f1864cb9e`; reverify WT `.local/live-reverify-5b28-20261030` @ `5b28f5131` (**复验中** — no new live CLEAR docs tip) | **No** |
| C04–C06 | on feat-c sibling | `34da7d346` thin slices | **No** |

Carried (still OUT unless noted): mod-1 AdminTask `8a2cabd83`/`10908715d` · rag-2 `383174f1e`/`8a26ae514`/`61132af50` · personal-E `4236f995b` · o3 · o11 · mem-1 · mem-2 · mod-3 · o8 · **o9 IN HEAD** `3010dc281` · SoftImage near `f2b3d9e09`/`be5b9fee8` · mod-2 Batch12 `8db6fea6b` · o10 hollow.

## Sources (docs / code — read-only)

- feat-a: `5b28f5131` + `docs/handoffs/R-1030-feat-a-p0-post-login-max-depth.md` — vitest 8 pass; **no live Playwright re-probe claimed**
- C02–C03: `40e810896` / handoff tip `0b6ac433b` + `docs/handoffs/2026-10-30-c02-c03-home-ux.md` — vitest 3 files / 18 pass
- feat-c: `ed3584325` SkillInvocationEntry + gates; vitest skill-invocation-gates (6) + honesty suites
- design-std: Site-5 `d0abbaa4c` docs checklist; Site-4 `43cbc7b3c` aliases; WT `design-tokens.css` present (58 `--ds-*` lines)
- personal F: `253997fd6` + `9b5f04a7a` handoff — mig **159** committed; 隔离 PASS; 主台未验; **no-push**
- rag-1: `050c2b5e4` + `docs/handoffs/R-1030-rag-track-a.md` — OpenAPI honesty / soft archive / upload not_implemented
- 33: `f1864cb9e` docs BLOCKED (SPA post-login crash); reverify branch tip = feat-a fix only — **复验中**, not CLEAR
- Acceptance HEAD probes (`07fc31f2b`): **no** `design-tokens.css` · **no** `brand.ts` · **no** `soft-image.tsx` · **0** `--ds-*` in `web/**/*.css` · migs stop at **153** starred (no 154–159 on acceptance tip)

## Matrix — Batch24 reconcile (updated tips)

| ID | Page / track status | classify | tip/docs vs code (honest) |
|----|---------------------|----------|---------------------------|
| **feat-a** P0 | sibling CLEAR | **sibling CLEAR (P0 post-login fix) + merge WAITING**; batch-4 remains parked | Tip `5b28f5131`: cache starred `getSnapshot` to stop max update depth / blank `#root`. Admin P0 = CLEAR. Handoff explicitly **no live Playwright re-probe**. Batch-4 park `ce3428769` unchanged. **Not on HEAD.** |
| **C02–C03** | sibling thin | **sibling GREEN (honest thin slices) + merge WAITING** | Tip `0b6ac433b` records code `40e810896`: C02 dedupe proof/tests; C03 ResilientImage for remaining bare thumbs. SoftImage **not** landed. `--ds-*` deferred. **Not on HEAD.** |
| **feat-c** | sibling | **sibling GREEN (SkillInvocation honest shell + --ds-* finish) + merge WAITING** | Tip `ed3584325`: SkillInvocationEntry + blocked-reason gates (no fake invoke). Prior `34da7d346` C04–C06 thin. skill-library* untouched. **Not on HEAD.** |
| **design-std Site-5** | sibling | **sibling GREEN (Site-5 docs checklist) + merge WAITING**; **design-std-first** | Tip `d0abbaa4c`: site-wide `--ds-*` batch 5 GREEN checklist + audits (docs). Does **not** mean acceptance HEAD has tokens. **HEAD: 0 `--ds-*`; no `design-tokens.css`.** |
| **personal F** | sibling | **sibling GREEN thin (soft jump + DeletionMarker pending) + 主台未验 + merge WAITING**; **159 no-push** | Tip `253997fd6` (+ handoff `9b5f04a7a`): mig **159** committed; isolation unit+harness PASS; main desk unverified. Residuals: hard-scroll auto, async cleanup, node delete/fork. **Not on HEAD.** |
| **rag-1** | sibling | **sibling GREEN (Batch5 OpenAPI/archive honesty) + vector 诚实阻断 + merge WAITING** | Tip `050c2b5e4`: matchStrategy honesty; soft archive via PATCH; hard DELETE/upload honest 404. mig **157** on rag1 WT. **rag-1 before rag-2**. **Not on HEAD.** |
| **33** 实页 | sibling live-verify | **复验中** (was **BLOCKED** @ `f1864cb9e`) — **not** live CLEAR | Prior tip: login 200 → React max depth / empty `#root`. Fix available on feat-a `5b28f5131`; reverify WT checked out at that tip but **no new CLEAR live-verify docs tip**. Do **not** invent Playwright PASS / W06 GREEN. |
| **C04–C06** | on feat-c | **sibling GREEN thin + merge WAITING**; live acceptance still gated by 33 复验 | `34da7d346` on feat-c. o6 does not implement. |

## Mig ID table (refreshed)

| Mig # | Lock owner | Sibling evidence (OUT of acceptance HEAD) | On acceptance HEAD? |
| --- | --- | --- | --- |
| **153** | starred (main-repo) | HEAD `153_account_starred_skill_ids.sql` | **Yes** |
| **154** | personal-agent | personal WT `154_personal_conversation_deletion.sql` | **No** |
| **155** | personal-agent | personal WT `155_personal_conversation_read_state.sql` | **No** |
| **156** | personal-agent | personal WT `156_personal_conversation_fork.sql` | **No** |
| **157** | **rag knowledge** | rag1 WT `157_knowledge_retrieve_chunks.sql` @ branch containing `050c2b5e4` | **No** |
| **158** | **admin_tasks** | mod1 WT `158_admin_tasks.sql` @ `8a2cabd83` | **No** |
| **159** | **personal deletion_marker** | personal F tip `253997fd6` `159_personal_conversation_deletion_marker.sql` — **no-push** | **No** |

## Carried Batch20–23 decision / 拍板 rows (brief — self-contained)

| ID | classify (unchanged intent) |
|----|------------------------------|
| mod-1 AdminTask **158** | sibling GREEN + merge WAITING; after personal 154–156 (+159 when push authorized) |
| rag-1 / rag-2 | sibling GREEN (keyword/UI thin) + vector 诚实阻断 + merge WAITING; **rag-1 before rag-2**; rag uses **157** |
| personal-agent E→F | E sibling GREEN isolation; **F tip landed** (159) but **no-push** + 主台未验 |
| mem-1 / mem-2 | sibling GREEN/partial + merge WAITING |
| mod-2 Batch12 | sibling GREEN honesty + CT01 pending-API + merge WAITING |
| mod-3 | sibling GREEN + merge WAITING |
| SoftImage (orafo5) | sibling CLEAR/GREEN + near polish + merge WAITING (C03 used ResilientImage instead) |
| o8 help/N1 | docs/assets sibling + merge WAITING |
| o9 wiring-integrity | **IN HEAD** (`3010dc281`) |
| o3 / o11 / o10 | sibling GREEN/partial + WAITING; brand shell before icon |
| feat-c ds / C04–C06 | sibling + merge WAITING (Batch24 refreshed tip) |
| M-制作卡 / DD-* canvas mega | Batch19 open/partial/rules-only/GPU — **no upgrade** |
| merge/push | **NOT authorized** |
| personal **159** | **no-push** (admin) |

## Part B note — `--ds-*` / design-std-first

**On acceptance HEAD: still SKIP** (0 `--ds-*` in `web/` CSS; no `design-tokens.css`).

Site-5 sibling is docs GREEN checklist on design-std WT (tokens file exists there). Mainline `--ds-*` GREEN still **blocked** until design-std merges first (拍板序 #1). Batch24 **documents only**.

## Acceptance track

Batch24 is **read-only inventory**. No Page status upgrades for canvas mega IDs (制作卡/端口/五批 remain Batch19). No product code. No mig file creation/edits. Evidence vitest **skipped on acceptance HEAD** (tracks absent — asserting sibling strings on HEAD would fail or invent).

### Status for admin

**CLEAR-验收待命** for o6 Batch24 deliverable (tips reconciled + mig lock carried + P0 feat-a CLEAR recorded + 33 复验中 honest + personal 159 no-push noted + 拍板序 carried). Parallel merges remain **WAITING** / push not authorized. **33 is 复验中 — not fake GREEN.** No fake HEAD GREEN for OUT tips.

### Suggested next (admin / other tracks — not o6 Batch24 code)

1. Keep 拍板序 when authorized: **design-std** → **rag-1 → rag-2** → **AdminTask 158** → brand **shell** (icon deferred). Personal **159** stays **no-push** until admin says otherwise.
2. **Finish 33 live re-verify** of W06/E09/E16 against feat-a tip `5b28f5131` (or cherry-pick onto live-verify) — only then can 33 flip BLOCKED→CLEAR; o6 will not invent PASS.
3. After 33 live CLEAR: continue any remaining C0x live acceptance (C02–C06 code on siblings).
4. personal-agent: 主台未验 remains; push of 159 needs admin authorize.
5. Do **not** ask o6 to fake HEAD GREEN for OUT tips; do **not** edit other tracks' mig files from acceptance.

## Notes

- 0 downgrades of prior canvas done; M-制作卡 / DD-* remain as Batch19.
- Did not stage dirty `.tmp-*` / shared-tree product files / sibling checkouts.
- Did not touch `workbench.tsx` 图文/海报顶栏导出 or poster-* (mod-5).
- Did not rewrite `9e0afea4c`; no fake G-04/Decision/制作卡 mega/payment/GPU.
- Did **not** create or edit any `backend/migrations/*` file.
- Page `c57ce0ae` order **5o** + AS_OF after commit (parent EditCanvas).

## Commit tip

- Ledger tip: (this commit) — `docs(canvas): Batch24 read-only acceptance ledger`
- Base at Batch24 start: `07fc31f2b` (Batch23 BOM-strip annotate)
- Local only — do not push.