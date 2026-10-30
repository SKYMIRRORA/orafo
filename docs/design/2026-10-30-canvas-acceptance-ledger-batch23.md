# Canvas acceptance ledger - Batch23 (o6)

AS_OF: 2026-10-30 Asia/Singapore — read-only acceptance reconcile + **mig lock correction**. Base: Batch22 annotate tip `5b4f59d38` (ledger `d0730136a`). Local only — **do not push**. **merge/push still NOT authorized.**

Scope: refresh tips for **design-std Site-4** · **mod-2 Batch12** · **33 实页 BLOCKED** · **feat-a** (batch-4 park / 插队登录环) · **orafo5 SoftImage / mod-4 / o10** near tips. Correct Batch22 note that treated personal `deletion_marker` as competing for **157**. Mark **C02–C06 still in flight** (assigned 33/feat-c; 33 tip BLOCKED noted). Carry Batch20–22 拍板 briefly. **No business/product UI code. No mig file edits. No C02–C06 implementation.** Never invent GREEN on acceptance HEAD. No workbench 图文/海报顶栏导出; no poster-*; no rewrite of `9e0afea4c`.

Hard avoid: poster/workbench 导出; layer-animation*; feat-b/c product rewrites; G-04/Decision/DeepSeek/harness; fake 制作卡 mega / payment / GPU; never push; no history rewrite; **do NOT edit other tracks' migration files**.

## Tips (acceptance branch)

| SHA | Role |
| --- | --- |
| *(this tip)* | Batch23 ledger tip |
| `5b4f59d38` / `d0730136a` | Batch22 annotate + ledger |
| `dd6862d83` / `94daf69bf` | Batch21 annotate + ledger |
| `e15cd9369` / `6dd151809` | Batch20 annotate + ledger |
| `67f7296cb` | Batch19 annotate |

## Mig lock (admin 裁定 — MUST; corrects Batch22 157 tension)

Recorded for orafo admin (禁空等). **o6 Batch23 notes only — does not create mig files.**

| ID | Owner / meaning |
| --- | --- |
| **153** | **starred** — main-repo reserved (`153_account_starred_skill_ids.sql` on acceptance HEAD) |
| **154–156** | **personal-agent** (`154_personal_conversation_deletion.sql` · `155_personal_conversation_read_state.sql` · `156_personal_conversation_fork.sql`) |
| **157** | **rag knowledge** (`157_knowledge_retrieve_chunks.sql` on `rag1/track-a-retrieve`) |
| **158** | **admin_tasks** (`158_admin_tasks.sql` on mod-1 sibling) |
| **159** | **personal deletion_marker** if a new mig is needed — **register in ledger first, then write**. Personal **MUST NOT occupy 157**. |

**Correction vs Batch22:** Batch22 matrix/拍板 noted personal sibling `157_personal_conversation_deletion_marker.sql` as conflict-check vs rag **157**. That framing is **wrong under this lock**. Personal deletion_marker → **159**, never 157. Disk check this AS_OF: personal tip `4236f995b` has **154–156 only** (no 157 mig committed). Uncommitted personal Batch F WIP already drafts `159_personal_conversation_deletion_marker.sql` (aligns with lock; **not** a committed tip; o6 did not create/edit that file).

Do **NOT** modify other tracks' mig files from this acceptance branch.

## Admin 拍板序 (unchanged; still in force)

**Push still NOT authorized. Do not merge mainline.**

1. **design-std** first (before mainline `--ds-*` GREEN)
2. **rag-1** (**157**) → **rag-2**
3. **AdminTask 158** after personal **154–156** (and personal **159** deletion_marker if/when registered+landed — never 157)
4. **brand shell** (then **icon deferred** / rules-only)

C02–C06: assigned **33/feat-c** — o6 **ledger only**, no development. **Still in flight**; 33 tip currently **BLOCKED** (see matrix).

## Parallel tips (NOT ancestors of acceptance HEAD) — Batch23 reconcile

`git merge-base --is-ancestor <sha> HEAD` → **OUT** for all key tips below unless noted. Do **not** mark Page canvas mega IDs done from OUT tips alone.

| Track | Branch / worktree | Key tip(s) | On HEAD? |
| --- | --- | --- | --- |
| **design-std Site-4** | `design/libtv-frontend-standard` · `.local/design-std-20261030` | Site-1 `b55e671b6` · Site-2 `2013e756a` · Site-3 `482e74ef9` · **Site-4** `43cbc7b3c` · near Site-5 checklist `d0abbaa4c` | **No** |
| **mod-2** Batch12 | `mod2/r1021-22-creative-tools` · `orafo-wt-mod2-r1021-22` | B10 `cfbc2657c` · B11 `69a0e4aa4` · **Batch12** `8db6fea6b` tools/plugins directory list honesty | **No** |
| **33** 实页 live | `fix/live-verify-w06-e09-e16-20261030` · `.local/live-verify-w06-e09-e16-20261030` | **BLOCKED** tip `f1864cb9e` (W06/E09/E16; SPA post-login crash) | **No** |
| **feat-a** | `feat-a/honesty-empty-error-20261030` · `orafo-feat-a-wt` | batch-3 `d5d7e566e` · **batch-4 park** `ce3428769` (parked for **P0 login loop**) | **No** |
| **orafo5 SoftImage** | `fix/softimage-notify-20261030` · `orafo-worktrees/softimage-notify-20261030` | B3 `a4315fbed` · B4 CLEAR `85dbaa53e` · near tip `be5b9fee8` community Feed login-gate polish | **No** |
| **mod-4** | `mod4/r1021-14-creation-process-share` · `orafo-wt-mod4` | near tip `b410eed82` drama production honest empty/error | **No** |
| **o10** hollow | `fix/developer-hollow-states-clean-2026-10-30` · `orafo-wt-hollow-clean-20261030` | prior `9e3853514` · near tip `72af32c86` console/overview ds residual CLEAR | **No** |
| C02–C06 | assigned **33/feat-c** | **in flight**; 33 tip BLOCKED | n/a (o6 no code) |

Carried (still OUT unless noted): mod-1 AdminTask `8a2cabd83`/`10908715d` · rag-1 `a3b381e24` · rag-2 `8a26ae514`/`61132af50` · personal-E `4236f995b` · o3 `aa71c5a8c`/`5149ade2e` · o11 `4d31035b2` · mem-1 `f741a901b` · mem-2 `39602bcb9` · mod-3 `5416e0445` · o8 `36d07b8fe`/`946c8f9c7`/`081a502e8` · **o9 IN HEAD** `3010dc281` · feat-c ds `a75f21385`.

## Sources (docs / code — read-only)

- design-std: Site-4 `43cbc7b3c` aliases+shells; Site-5 docs `d0abbaa4c` on design-std WT
- mod-2: Batch12 tip `8db6fea6b` @ mod2 WT (tools/plugins directory list honesty)
- 33: docs tip `f1864cb9e` — Vite 5175 + API 8790; login 200 then React Maximum update depth / empty `#root`; no fake Playwright PASS
- feat-a: `ce3428769` message parks batch-4 for **P0 login loop**; consumer wiring (ctd empty) not landed
- orafo5: SoftImage B4 `85dbaa53e` + near `be5b9fee8` on softimage WT
- mod-4: `b410eed82` drama production surface honesty @ mod4 WT
- o10: `72af32c86` residual CLEAR after `8ee586533` platform-console `--ds-*` bridge
- Acceptance HEAD probes: **no** `design-tokens.css` · **no** `brand.ts` · **no** `soft-image.tsx` · **0** `--ds-*` in `web/**/*.css` · migs stop at **153** starred (no 154–159 on acceptance tip)

## Matrix — Batch23 reconcile (updated tips)

| ID | Page / track status | classify | tip/docs vs code (honest) |
|----|---------------------|----------|---------------------------|
| **design-std Site-4** | sibling | **sibling GREEN (Site-4 tokens) + merge WAITING**; **design-std-first** | Tip `43cbc7b3c`: site-wide `--ds-*` batch 4 aliases + next shells. Near tip Site-5 `d0abbaa4c` = docs GREEN checklist/audits (not a claim that acceptance HEAD has tokens). **HEAD: 0 `--ds-*`; no `design-tokens.css`.** |
| **mod-2** Batch12 | sibling | **sibling GREEN evidence (B12 honesty) + CLEAR-pending-API (CT01/API) + merge WAITING** | Tip `8db6fea6b` tools/plugins directory list honesty (extends B10 `cfbc2657c` / B11 skill-library). CT01 / real engines **still pending-API**. **Not on HEAD.** |
| **33** 实页 | sibling live-verify | **BLOCKED** | Tip `f1864cb9e`: W06/E09/E16 live BLOCKED after tip SPA **post-login crash** (login 200 → React max update depth / empty root). No fake Playwright PASS. Blocks honest live acceptance of those IDs until login loop fixed. |
| **feat-a** batch-4 / 登录环 | sibling park | **sibling partial KEEP (batch-4 parked) + P0 login-loop 插队 + merge WAITING** — **not** batch-4 CLEAR | Tip `ce3428769`: resource-tags `--ds-*` + discovery empty helpers **parked** because P0 login loop jumped the queue. Prior batch-3 `d5d7e566e` remains sibling CSS pilot CLEAR. **Do not invent batch-4 GREEN or login-loop Fixed.** **Not on HEAD.** |
| **orafo5 SoftImage** | sibling | **sibling GREEN (B3/B4 CLEAR slices) + near polish + merge WAITING** | B3 `a4315fbed` · B4 `85dbaa53e` SoftImage migrate unlocked bare img + hot-templates `--ds-*`. Near tip `be5b9fee8` community Feed following login-gate + submit/notify empty polish. **HEAD: no `soft-image.tsx`.** |
| **mod-4** | sibling | **sibling GREEN evidence (honest empty/error) + merge WAITING** | Near tip `b410eed82` drama production surface honesty (prior media-studio/film-production + `--ds-*` shells on same branch). **Not on HEAD.** |
| **o10** hollow | sibling CLEAR chain | **sibling GREEN (CLEAR residuals) + merge WAITING** | Near tip `72af32c86` console/overview ds residual CLEAR (chose A) after `8ee586533` map-only `--ds-*` bridge. Prior Batch22 tip `9e3853514` still valid residual CLEAR slice. **HEAD** baseline unknown-route only — full o10 CLEAR panels **OUT**. |
| **C02–C06** | **assigned 33/feat-c · in flight** | **ledger-only**; owner tip currently **BLOCKED** | C02 home recent dedupe · C03 thumb broken-image · C04 project list sort/filter · C05 archive identity · C06 skill clear-all filters. o6 **does not implement**. |

## Mig ID table (refreshed)

| Mig # | Lock owner | Sibling evidence (OUT of acceptance HEAD) | On acceptance HEAD? |
| --- | --- | --- | --- |
| **153** | starred (main-repo) | HEAD `153_account_starred_skill_ids.sql` | **Yes** |
| **154** | personal-agent | personal WT `154_personal_conversation_deletion.sql` | **No** |
| **155** | personal-agent | personal WT `155_personal_conversation_read_state.sql` | **No** |
| **156** | personal-agent | personal WT `156_personal_conversation_fork.sql` | **No** |
| **157** | **rag knowledge** | rag1 WT `157_knowledge_retrieve_chunks.sql` @ `a3b381e24` | **No** |
| **158** | **admin_tasks** | mod1 WT `158_admin_tasks.sql` @ `8a2cabd83` | **No** |
| **159** | **personal deletion_marker** (if needed) | register in ledger first; personal Batch F WIP drafts file locally — **not** a committed tip this AS_OF; o6 did not write it | **No** |

## Carried Batch20–22 decision / 拍板 rows (brief — self-contained)

| ID | classify (unchanged intent) |
|----|------------------------------|
| mod-1 AdminTask **158** | sibling GREEN + merge WAITING; after personal 154–156 (+159 if landed) |
| rag-1 / rag-2 | sibling GREEN (keyword/UI thin) + vector 诚实阻断 + merge WAITING; **rag-1 before rag-2**; rag uses **157** |
| personal-agent E | sibling GREEN isolation unit + 主台未验 + merge WAITING; Batch F **not committed** (WIP toward **159**) |
| mem-1 / mem-2 | sibling GREEN/partial + merge WAITING |
| mod-3 | sibling GREEN + merge WAITING |
| SoftImage (orafo5) | sibling CLEAR/GREEN + merge WAITING (Batch23 refreshed) |
| o8 help/N1 | docs/assets sibling + merge WAITING |
| o9 wiring-integrity | **IN HEAD** (`3010dc281`) |
| o3 / o11 | sibling GREEN/partial + WAITING; brand shell before icon |
| feat-c ds pilot | sibling CSS pilot + merge WAITING |
| M-制作卡 / DD-* canvas mega | Batch19 open/partial/rules-only/GPU — **no upgrade** |
| merge/push | **NOT authorized** |

## Part B note — `--ds-*` / design-std-first

**On acceptance HEAD: still SKIP** (0 `--ds-*` in `web/` CSS; no `design-tokens.css`).

Site-4 sibling expanded aliases; Site-5 is checklist/docs on design-std WT. Mainline `--ds-*` GREEN still **blocked** until design-std merges first (拍板序 #1). Batch23 **documents only**.

## Acceptance track

Batch23 is **read-only inventory** + **mig lock correction**. No Page status upgrades for canvas mega IDs (制作卡/端口/五批 remain Batch19). No product code. No mig file creation/edits. Evidence vitest **skipped** (tracks absent on HEAD — asserting sibling strings on HEAD would fail or invent).

### Status for admin

**CLEAR-验收待命** for o6 Batch23 deliverable (tips reconciled + mig lock recorded + C02–C06 in-flight/BLOCKED noted + 拍板序 carried). Parallel merges remain **WAITING** / push not authorized. **33 实页 tip is BLOCKED** (login SPA crash) — not a fake GREEN. No fake HEAD GREEN.

### Suggested next (admin / other tracks — not o6 Batch23 code)

1. Keep 拍板序 when authorized: **design-std** → **rag-1 → rag-2** → **AdminTask 158** → brand **shell** (icon deferred). Personal new marker mig = **159** only (never 157).
2. **Unblock login loop / SPA post-login crash** so 33 can re-run W06/E09/E16 live (feat-a parked on this P0).
3. **33/feat-c** continues **C02–C06** after login unblocked (o6 does not implement).
4. personal-agent: decide whether to commit Batch F (**159**) before merge; 主台未验 remains.
5. Do **not** ask o6 to fake HEAD GREEN for OUT tips; do **not** edit other tracks' mig files from acceptance.

## Notes

- 0 downgrades of prior canvas done; M-制作卡 / DD-* remain as Batch19.
- Did not stage dirty `.tmp-*` / shared-tree product files / sibling checkouts.
- Did not touch `workbench.tsx` 图文/海报顶栏导出 or poster-* (mod-5).
- Did not rewrite `9e0afea4c`; no fake G-04/Decision/制作卡 mega/payment/GPU.
- Did **not** create or edit any `backend/migrations/*` file.
- Page `c57ce0ae` order **5n** + AS_OF after commit.

## Commit tip

- Ledger tip: (this commit) — `docs(canvas): Batch23 acceptance ledger — mig lock + Site-4/mod-2/33/feat-a`
- Base at Batch23 start: `5b4f59d38` (Batch22 annotate)
- Local only — do not push.
