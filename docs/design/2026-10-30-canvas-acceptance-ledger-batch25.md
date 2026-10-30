# Canvas acceptance ledger - Batch25 (o6)

AS_OF: 2026-10-30 ~23:16 Asia/Singapore — read-only acceptance reconcile (+ admin FYI post-freeze: **mod-5 poster 空错**). Base: Batch24 annotate tip `59db7702e` (ledger `7f5f9dc80`). Local only — **do not push**. **merge/push still NOT authorized.**

Scope: verify on disk + classify OUT/WAITING for **mod-4** · **mem-2 Batch6/7** · **mem-1** · **feat-b** · **o8** · **mod-2** · **33 home** · **33 复验** · **mod-5 poster 空错** (admin FYI after freeze). Carry Batch24 rows briefly + admin 拍板. **No business/product UI code. No mig file edits.** Never invent GREEN on acceptance HEAD. No workbench 图文/海报导出; no poster-*; no rewrite of `9e0afea4c`. Prefer skip vitest on acceptance HEAD.

Hard avoid: poster/workbench 导出 (mod-5); layer-animation*; product rewrites from acceptance; G-04/Decision/DeepSeek/harness; fake 画布 mega / payment / GPU; never push; no history rewrite; **do NOT edit other tracks' migration files**.

## Tips (acceptance branch)

| SHA | Role |
| --- | --- |
| 75619dd49 | Batch25 ledger tip (this commit) |
| `59db7702e` / `7f5f9dc80` | Batch24 annotate + ledger |
| `07fc31f2b` / `9da1a4c2d` / `99fba1c70` | Batch23 BOM-strip + annotate + ledger |
| `5b4f59d38` / `d0730136a` | Batch22 annotate + ledger |
| `dd6862d83` / `94daf69bf` | Batch21 annotate + ledger |

## Mig lock (admin 拍板 — MUST; unchanged force)

Recorded for orafo admin (禁空等). **o6 Batch25 notes only — does not create mig files.**

| ID | Owner / meaning |
| --- | --- |
| **153** | **starred** — main-repo reserved (`153_account_starred_skill_ids.sql` on acceptance HEAD) |
| **154–156** | **personal-agent** (`154_personal_conversation_deletion.sql` · `155_personal_conversation_read_state.sql` · `156_personal_conversation_fork.sql`) |
| **157** | **rag knowledge** (`157_knowledge_retrieve_chunks.sql` on `rag1/track-a-retrieve`) |
| **158** | **admin_tasks** (`158_admin_tasks.sql` on mod-1 sibling) |
| **159** | **personal deletion_marker** (`159_personal_conversation_deletion_marker.sql` on personal Batch F tip `253997fd6`) — **≠157**. **personal 159 no-push** (admin; continue). |

**Batch25 disk check:** Acceptance HEAD still stops at **153** starred (no 154–159 on this tip). Do **NOT** modify other tracks' mig files from this acceptance branch.

## Admin 拍板 (Batch25 — write-in; still in force)

**Push still NOT authorized. Do not merge mainline.**

1. **33 live 复验**: **in progress**. Flip ledger to CLEAR **only** if 33 reports live PASS/CLEAR before/during this batch — **otherwise keep WAITING**. Batch25 disk: **no** new live PASS/CLEAR tip after historical BLOCKED `f1864cb9e` → keep **WAITING**. **Never fake GREEN.**
2. **personal mig 159**: continue **no-push**; not authorized.
3. **merge/push**: still **NOT authorized**; order unchanged: **design-std → rag-1 → rag-2 → AdminTask158 → brand shell**.

## Parallel tips (NOT ancestors of acceptance HEAD) — Batch25 reconcile

`git merge-base --is-ancestor <sha> HEAD` → **OUT** for all Batch25 key tips below. Do **not** mark Page canvas mega IDs done from OUT tips alone.

| Track | Branch / worktree | Key tip(s) | On HEAD? |
| --- | --- | --- | --- |
| **mod-4** | `mod4/r1021-14-creation-process-share` | residual CLEAR tip-pointer `a2479ddb5` (full `a2479ddb57c3aae815558100df7f11517650031d`); prior drama/media CLEAR `b410eed82` / `b655c86a8` | **No** |
| **mod-5 poster 空错** | `mod5/poster-export-empty-error` | tip `61e97dd9c` (full `61e97dd9c438372a2b2e8f3e8b6d34b39a08b8f3`) poster export empty/error honesty; **local, not pushed** | **No** |
| **mem-2** | `mem2/track-b-ui` | Batch6 `b6566822d` + Batch7 feat `b5abcd59e` + handoff `6000ef9e4` | **No** |
| **mem-1** | `mem1/track-a-store` | Batch4 `6c6a33ab3dab26deed14c9e7408708ac3995e85b` (+ handoff record `35c446513`) | **No** |
| **feat-b** | `trackb/empty-loading-fail-2026-10-30` | requested `54e9846c0`; branch tip advanced to `27138832c` (load/fail honesty) | **No** |
| **o8** | `docs/o8-help-20261030` | requested batch8 `52460da38`; branch tip advanced to batch9 `ed2faede9` | **No** |
| **mod-2** | `mod2/r1021-22-creative-tools` | Batch14 `adf51c207` (preference toggle-fail honesty); prior B12 `8db6fea6b` | **No** |
| **33 home** | `fix/home-empty-error-20261030` | handoff tip `69010b946` records code `64feb622c`; push=否 | **No** |
| **33 复验** | `fix/live-verify-w06-e09-e16-20261030` · reverify WT `@5b28f5131` | historical BLOCKED `f1864cb9e`; **no** live CLEAR tip this AS_OF | **No** |

Carried from Batch24 (still OUT unless noted): feat-a P0 CLEAR `5b28f5131` · C02–C03 `0b6ac433b` · feat-c `ed3584325` · design-std Site-5 `d0abbaa4c` · personal F `253997fd6` (159 no-push) · rag-1 `050c2b5e4` · mod-1 AdminTask · rag-2 · o3 · o11 · SoftImage · **o9 IN HEAD** `3010dc281`.

## Sources (docs / code — read-only)

- mod-4: `a2479ddb5` notes residual handoff — inventory CLEAR; **no code delta** this tip
- mod-5 poster: `61e97dd9c` — poster export empty/error honesty (assert download, forbidden copy, preview fail); branch `mod5/poster-export-empty-error`; local only / not pushed
- mem-2: Batch6 `b6566822d` filtered-empty + surfaces; Batch7 `b5abcd59e` write-error align to mem-1 `07481138`; handoff `6000ef9e4`; **E2E 未验**
- mem-1: `6c6a33ab3dab26deed14c9e7408708ac3995e85b` forget honesty + illegal cursor 400 + OpenAPI; handoff tip SHA record `35c446513`
- feat-b: `54e9846c0` script-editor `honestyEmptyCopy`; newer `27138832c` load/fail + conversation list triad (noted)
- o8: `52460da38` batch8 personal-agent paths + recovery white-screen note; newer `ed2faede9` batch9 reanchor
- mod-2: `adf51c207` Batch14 personal-controls preference toggle-fail honesty (+ tests)
- 33 home: `69010b946` / code `64feb622c` — home empty vs load-fail + recent no-permission; vitest 13 on sibling; push=否
- 33 复验: `f1864cb9e` docs BLOCKED remains last live-verify docs tip; reverify branch tip = feat-a fix only — **WAITING**, not CLEAR
- Acceptance HEAD probes (`59db7702e`): **no** `design-tokens.css` · **no** `brand.ts` · **no** `soft-image.tsx` · **0** `--ds-*` CSS hits · migs stop at **153** starred

## Matrix — Batch25 reconcile (updated tips)

| ID | Page / track status | classify | tip/docs vs code (honest) |
|----|---------------------|----------|---------------------------|
| **mod-4** | sibling residual | **sibling CLEAR (media-studio residual inventory) + merge WAITING** | Tip `a2479ddb5`: residual exhausted by inventory; no code delta; prior media/drama honesty kept. **Not on HEAD.** |
| **mod-5 poster 空错** | sibling poster-export | **sibling GREEN (poster export empty/error honesty) + merge WAITING** | Tip `61e97dd9c`: assert download / forbidden copy / preview fail honesty in poster-export + editor/preview surfaces. **Local, not pushed. Not on HEAD.** o6 docs-only note — does not touch poster-* product from acceptance.
| **mem-2** B6/B7 | sibling | **sibling GREEN thin (Batch6/7) + merge WAITING** | Tips `b6566822d` / `b5abcd59e` (+`6000ef9e4`): filtered-empty + write-error align to mem-1; E2E 未验. **Not on HEAD.** |
| **mem-1** | sibling | **sibling GREEN (Batch4 forget/cursor honesty) + merge WAITING** | Full SHA `6c6a33ab3dab26deed14c9e7408708ac3995e85b`; handoff record `35c446513`. **Not on HEAD.** |
| **feat-b** | sibling | **sibling GREEN (script-editor empty honesty) + merge WAITING** | Tip `54e9846c0`; branch advanced to `27138832c` (additional load/fail). **Not on HEAD.** |
| **o8** | sibling docs | **sibling GREEN docs (help batch8) + merge WAITING** | Tip `52460da38`; branch advanced to batch9 `ed2faede9`. **Not on HEAD.** |
| **mod-2** | sibling | **sibling GREEN (Batch14 preference toggle-fail honesty) + merge WAITING** | Tip `adf51c207`; CT01/pending-API stance from earlier batches unchanged. **Not on HEAD.** |
| **33 home** | sibling home-empty | **sibling GREEN thin (home empty/error/permission) + merge WAITING** | Handoff `69010b946` → code `64feb622c`; push=否. Separate from 33 live W06/E09/E16. **Not on HEAD.** |
| **33 复验** | sibling live-verify | **WAITING** (was **BLOCKED** @ `f1864cb9e` + Batch24 复验中) — **not** live CLEAR | No live PASS/CLEAR tip arrived this AS_OF. Fix available on feat-a `5b28f5131`; do **not** invent Playwright PASS / W06 GREEN. |

## Mig ID table (refreshed)

| Mig # | Lock owner | Sibling evidence (OUT of acceptance HEAD) | On acceptance HEAD? |
| --- | --- | --- | --- |
| **153** | starred (main-repo) | HEAD `153_account_starred_skill_ids.sql` | **Yes** |
| **154** | personal-agent | personal WT `154_…deletion.sql` | **No** |
| **155** | personal-agent | personal WT `155_…read_state.sql` | **No** |
| **156** | personal-agent | personal WT `156_…fork.sql` | **No** |
| **157** | **rag knowledge** | rag1 WT `157_knowledge_retrieve_chunks.sql` | **No** |
| **158** | **admin_tasks** | mod1 WT `158_admin_tasks.sql` | **No** |
| **159** | **personal deletion_marker** | personal F tip `253997fd6` — **no-push** (continue) | **No** |

## Carried Batch24 rows (brief) + prior decision

| ID | classify (Batch24 → carried) |
|----|------------------------------|
| feat-a P0 | sibling CLEAR `5b28f5131` + merge WAITING |
| C02–C03 | sibling GREEN thin `0b6ac433b` + merge WAITING |
| feat-c | sibling GREEN `ed3584325` + merge WAITING |
| design-std Site-5 | sibling GREEN docs `d0abbaa4c` + merge WAITING; **design-std-first** |
| personal F | sibling GREEN thin `253997fd6` + 主桌未验 + **159 no-push** + merge WAITING |
| rag-1 | sibling GREEN `050c2b5e4` + vector 诚实阻断 + merge WAITING |
| mod-1 AdminTask **158** | sibling GREEN + merge WAITING; after personal 154–156 (+159 when push authorized) |
| rag-2 | sibling GREEN thin + merge WAITING; **after rag-1** |
| SoftImage / o3 / o11 / o10 | sibling CLEAR/GREEN/partial + WAITING; brand shell before icon |
| o9 wiring-integrity | **IN HEAD** (`3010dc281`) |
| M-制作卡 / DD-* canvas mega | Batch19 open/partial/rules-only/GPU — **no upgrade** |
| merge/push | **NOT authorized** |
| personal **159** | **no-push** (admin; Batch25 continue) |
| **33 复验** | **WAITING** (no live CLEAR) |
| **mod-5 poster 空错** | sibling GREEN `61e97dd9c` + merge WAITING (local, not pushed; admin FYI post-Batch25-freeze) |

## Part B note — `--ds-*` / design-std-first

**On acceptance HEAD: still SKIP** (0 `--ds-*` CSS hits; no `design-tokens.css`).

Mainline `--ds-*` GREEN still **blocked** until design-std merges first (拍板 order #1). Batch25 **documents only**.

## Acceptance track

Batch25 is **read-only inventory**. No Page status upgrades for canvas mega IDs (制作卡/深设计 remain Batch19). No product code. No mig file creation/edits. Evidence vitest **skipped on acceptance HEAD** (prefer skip; tracks absent).

### Status for admin

**CLEAR-验收待命** for o6 Batch25 deliverable (tips verified on disk + OUT/WAITING honest + 拍板 recorded + mig lock carried). Parallel merges remain **WAITING** / push not authorized. **33 复验 is WAITING — not fake GREEN.** No fake HEAD GREEN for OUT tips.

### Suggested next (admin / other tracks — not o6 Batch25 code)

1. Keep 拍板 when authorized: **design-std → rag-1 → rag-2 → AdminTask 158 → brand shell**. Personal **159** stays **no-push** until admin says otherwise.
2. **Finish 33 live re-verify** of W06/E09/E16 against feat-a tip `5b28f5131` — only then flip 33 WAITING→CLEAR; o6 will not invent PASS.
3. After 33 live CLEAR: continue any remaining C0x live acceptance.
4. Do **not** ask o6 to fake HEAD GREEN for OUT tips; do **not** edit other tracks' mig files from acceptance.

## Notes

- 0 downgrades of prior canvas done; M-制作卡 / DD-* remain as Batch19.
- Did not stage dirty `.tmp-*` / shared-tree product files / sibling checkouts.
- Did not touch `workbench.tsx` 图文/海报导出 or poster-* product from acceptance (mod-5 owns); **ledger-only** record of sibling tip `61e97dd9c`.
- Did not rewrite `9e0afea4c`; no fake G-04/Decision/制作卡 mega/payment/GPU.
- Did **not** create or edit any `backend/migrations/*` file.
- Page `c57ce0ae` order **5p** + AS_OF after commit (EditCanvas).

## Commit tip

- Ledger tip: 75619dd49 — `docs(canvas): Batch25 acceptance ledger — mod-4/mem/feat-b/o8/mod-2/33`
- Annotate: `eeeb7e9ed`
- Follow-up (admin FYI mod-5): this commit — add poster 空错 `61e97dd9c` sibling GREEN+WAITING
- Base at Batch25 start: `59db7702e` (Batch24 annotate)
- Local only — do not push.
