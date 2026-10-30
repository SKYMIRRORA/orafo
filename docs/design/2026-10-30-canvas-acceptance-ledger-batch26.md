# Canvas acceptance ledger - Batch26 (o6)

AS_OF: 2026-10-30 ~23:30 Asia/Singapore — Batch26 post-freeze FYI follow-up #3 (docs-only). Base: FYI `8eb80342a` / `2e11411ed` / annotate `8307f913d` / ledger `8ffdbd046`. Local only — **do not push**. **merge/push still NOT authorized.**

Scope (FYI amend): (1) **rag-1 Batch6** tip `1dee7127e` sibling GREEN+WAITING (not pushed). (2) **33 admin SUPERSEDE** — login max-depth **CLEAR** (`5b28f5131`+`088d77dd3`); W06/E09/E16 **PARTIAL** (real-page evidence; **NOT** fake PASS); listDenied tip **`f4a95cdd6`** (NOT `e865733ce`); docs tip `3ff63f3d9`; overall 33 **WAITING**; never fake GREEN/PASS from Playwright. (3) **mod-5 poster loading** tip `f789512ab` sibling GREEN+WAITING (baseline `61e97dd9c`; not pushed). Carry prior Batch26 rows. **No product UI / mig edits.** Prefer skip vitest.

Hard avoid: poster/workbench 导出 (mod-5 owns); layer-animation*; product rewrites from acceptance; G-04/Decision/DeepSeek/harness; fake 画布 mega / payment / GPU; never push; no history rewrite; **do NOT edit other tracks' migration files**.

## Tips (acceptance branch)

| SHA | Role |
| --- | --- |
| 8ffdbd046 | Batch26 ledger tip |
| `dcf5ea621` / `eeeb7e9ed` / `75619dd49` | Batch25 follow-up (mod-5) + annotate + ledger |
| `59db7702e` / `7f5f9dc80` | Batch24 annotate + ledger |
| `07fc31f2b` / `9da1a4c2d` / `99fba1c70` | Batch23 BOM-strip + annotate + ledger |
| `5b4f59d38` / `d0730136a` | Batch22 annotate + ledger |

## Mig lock (admin 拍板 — MUST; unchanged force)

Recorded for orafo admin (禁空等). **o6 Batch26 notes only — does not create mig files.**

| ID | Owner / meaning |
| --- | --- |
| **153** | **starred** — main-repo reserved (`153_account_starred_skill_ids.sql` on acceptance HEAD) |
| **154–156** | **personal-agent** (`154_personal_conversation_deletion.sql` · `155_personal_conversation_read_state.sql` · `156_personal_conversation_fork.sql`) |
| **157** | **rag knowledge** (`157_knowledge_retrieve_chunks.sql` on `rag1/track-a-retrieve`) |
| **158** | **admin_tasks** (`158_admin_tasks.sql` on mod-1 sibling) |
| **159** | **personal deletion_marker** (`159_personal_conversation_deletion_marker.sql` on personal Batch F tip `253997fd6`) — **≠157**. **personal 159 no-push** (admin; continue). |

**Batch26 disk check:** Acceptance HEAD still stops at **153** starred (no 154–159 on this tip). Do **NOT** modify other tracks' mig files from this acceptance branch.

## Admin 拍板 (Batch26 — write-in; still in force; unchanged)

**Push still NOT authorized. Do not merge mainline.**

1. **33 live 复验 (admin SUPERSEDE, post-freeze)**: split rows — **login max-depth CLEAR** (`5b28f5131` + drawer unblock `088d77dd3`); **W06/E09/E16 suite PARTIAL** (real-page evidence on docs tip `3ff63f3d9`; **NOT** fake PASS / **NOT** GREEN). listDenied tip **`f4a95cdd6`** (supersedes earlier `e865733ce` label) is inject/wiring only — **do NOT** mark product PASS. **Never fake GREEN/PASS** from Playwright line reporter. Overall 33 复验 stays **WAITING** (login CLEAR; suite PARTIAL ≠ CLEAR).
2. **personal mig 159**: continue **no-push**; not authorized.
3. **merge/push**: still **NOT authorized**; order unchanged: **design-std → rag-1 → rag-2 → AdminTask158 → brand shell**.

## Parallel tips (NOT ancestors of acceptance HEAD) — Batch26 reconcile

`git merge-base --is-ancestor <sha> HEAD` → **OUT** for all Batch26 key tips below. Do **not** mark Page canvas mega IDs done from OUT tips alone.

| Track | Branch / worktree | Key tip(s) | On HEAD? |
| --- | --- | --- | --- |
| **mem-2 Batch8** | `mem2/track-b-ui` | tip `a06d4a11f` (full `a06d4a11fff756bb34030366c7f37ccdfc82ca46`) detail/forget honesty + mem-1 tip pointer; prior B6/B7 `b6566822d`/`b5abcd59e` | **No** |
| **feat-b** | `trackb/empty-loading-fail-2026-10-30` | tip `27138832c` (full `27138832c122adbcc06f385d99ac4a1d8fc844ae`) script-editor load/fail + conversation list triad; prior empty `54e9846c0` | **No** |
| **mod-2 Batch15** | `mod2/r1021-22-creative-tools` | tip `ac9f78958` (full `ac9f78958d1bc080cebbaff504a897ec1316449c`) creative-tool-directory empty/loading/fail honesty; prior B14 `adf51c207` | **No** |
| **o11** | `ui/studio-nav-honest-states-20261030` | tip `5b363f1ab` (full `5b363f1abc33bac5400bd73aa09ce0bfe8807822`) studio-home honest project list states | **No** |
| **o8 batch9** | `docs/o8-help-20261030` | tip `ed2faede9` (full `ed2faede9c2b472fc1f5480f34a6231343541c34`) help reanchor memory/RAG-home empty/personal-agent + coverage; prior batch8 `52460da38` | **No** |
| **o9 Batch17** | `fix/o9-batch13-docs-2026-10-30` | tip `2a111ba64` (full `2a111ba641be791b05f01cd0aad5a0ae0a4a190c`) docs scan notes — getSnapshot fix tip + 待复验 + personal Batch F mig159 pointer (**≠** o9 wiring-integrity IN HEAD `3010dc281`) | **No** |
| **rag-1 Batch6** | `rag1/track-a-retrieve` · `.local/rag1-20261030` | tip `1dee7127e` (full `1dee7127e7d34bcc5c71514db989b7c50199aa0d`) archived exclusion regressions + error-code table; prior Batch5 `050c2b5e4`; **local, not pushed** | **No** |
| **33 login max-depth** | `fix/live-reverify-w06-e09-e16-5b28-20261030` · `.local/live-reverify-5b28-20261030` | **CLEAR** tips feat-a `5b28f5131` + drawer SPA unblock `088d77dd3` (handoff `2026-10-30n-…`) | **No** |
| **33 W06/E09/E16** | same reverify WT | suite **PARTIAL** (real-page evidence; docs tip `3ff63f3d9`; **NOT** fake PASS); prior 30m BLOCKED `f1864cb9e` | **No** |
| **33 listDenied inject** | (follow-on tip B) | tip **`f4a95cdd6`** (NOT `e865733ce`) wires listDenied/activeList → studio-home forbidden — **≠ product PASS** | **No** |
| **33 docs tip** | live-reverify handoff | docs tip `3ff63f3d9` — `2026-10-30n` live re-verify W06/E09/E16 on 5b28; push=NO | **No** |
| **mod-5 poster 空错** (carried) | `mod5/poster-export-empty-error` | tip `61e97dd9c` — **local, not pushed** | **No** |
| **mod-5 poster loading** | `mod5/poster-export-loading-honesty` | tip `f789512ab` (full `f789512abcc3693d034409fb1019deb7a412e6d4`) loading/success honesty on baseline `61e97dd9c`; **local, not pushed** | **No** |

Carried from Batch25 (still OUT unless noted): mod-4 `a2479ddb5` · mem-1 `6c6a33ab3` · 33 home `69010b946` · feat-a P0 CLEAR `5b28f5131` · C02–C03 `0b6ac433b` · feat-c `ed3584325` · design-std Site-5 `d0abbaa4c` · personal F `253997fd6` (159 no-push) · rag-1 Batch5 `050c2b5e4` (Batch6 refreshed above) · mod-1 AdminTask · rag-2 · o3 · SoftImage · **o9 wiring IN HEAD** `3010dc281`.

## Sources (docs / code — read-only)

- mem-2 Batch8: `a06d4a11f` — personal-memory-manager detail/forget honesty + tests; aligns with mem-1 tip `6c6a33ab`; **Not on HEAD.**
- feat-b: `27138832c` + handoff `docs/handoffs/R-1030-trackb-script-editor-load-fail.md` — script-editor load/fail honesty + conversation-history triad; prior empty tip `54e9846c0`. **Not on HEAD.**
- mod-2 Batch15: `ac9f78958` — creative-tool-directory / local-tools empty/loading/fail honesty + `tool-directory-honesty` tests; prior B14 `adf51c207`. **Not on HEAD.**
- o11: `5b363f1ab` — `studio-home.tsx` honest project list states (empty vs fail). **Not on HEAD.**
- o8 batch9: `ed2faede9` — help articles/coverage/function-map reanchor (memory / RAG-home empty / personal-agent). **Not on HEAD.**
- o9 Batch17: `2a111ba64` — `docs/handoffs/R-1030-docs-drift-scan-notes.md` scan note (getSnapshot fix tip + 待复验 + mig159 pointer). Docs-only sibling; does **not** move o9 wiring tip. **Not on HEAD.**
- rag-1 Batch6: `1dee7127e` + handoff `docs/handoffs/R-1030-rag-track-a.md` Batch6 — archived exclusion regressions (list+corpus) + OpenAPI `x-orafo-knowledge-error-codes` table; vector still 诚实阻断; **not pushed**. **Not on HEAD.**
- 33 SUPERSEDE (admin): handoff `docs/handoffs/2026-10-30n-live-reverify-w06-e09-e16.md` + docs tip `3ff63f3d9`; login max-depth **CLEAR** (`5b28f5131` + drawer `088d77dd3`); W06/E09/E16 **PARTIAL** (real-page evidence; **NOT** fake PASS); listDenied tip **`f4a95cdd6`** (NOT `e865733ce`) inject/wiring only ≠ product PASS; Playwright literal "passed" ≠ GREEN. Overall 33 复验 → **WAITING**.
- mod-5 poster loading: `f789512ab` + handoff `docs/handoffs/R-1030-mod5-poster-loading-honesty.md` — busy label / cancel/timeout maps / no fake green; parent baseline `61e97dd9c`; **not pushed**. **Not on HEAD.**
- Acceptance HEAD probes (`8307f913d`): **0** `--ds-*` CSS hits · migs stop at **153** starred (150–153 present; no 154–159)

## Matrix — Batch26 reconcile (updated tips)

| ID | Page / track status | classify | tip/docs vs code (honest) |
|----|---------------------|----------|---------------------------|
| **mem-2** Batch8 | sibling | **sibling GREEN (Batch8 detail/forget honesty) + merge WAITING** | Tip `a06d4a11f`: personal-memory-manager detail/forget honesty + tests; mem-1 tip pointer. Prior B6/B7 carried. E2E 未验 stance unchanged. **Not on HEAD.** |
| **feat-b** | sibling | **sibling GREEN (script-editor load/fail + list triad) + merge WAITING** | Tip `27138832c` (advances Batch25's `54e9846c0` empty tip). Handoff present. **Not on HEAD.** |
| **mod-2** Batch15 | sibling | **sibling GREEN (Batch15 tool-directory empty/loading/fail honesty) + merge WAITING** | Tip `ac9f78958`; CT01/pending-API stance from earlier batches unchanged. Prior B14 `adf51c207` carried. **Not on HEAD.** |
| **o11** | sibling | **sibling GREEN thin (studio-home project list honesty) + merge WAITING** | Tip `5b363f1ab`: honest project list states on studio-home. Brand shell / icon rules-only order unchanged. **Not on HEAD.** |
| **o8** batch9 | sibling docs | **sibling GREEN docs (help batch9 reanchor) + merge WAITING** | Tip `ed2faede9`; prior batch8 `52460da38` carried. **Not on HEAD.** |
| **o9** Batch17 docs | sibling docs | **sibling GREEN docs (Batch17 scan notes) + merge WAITING** | Tip `2a111ba64` docs-only. **Distinct from** o9 wiring-integrity **IN HEAD** `3010dc281`. **Not on HEAD.** |
| **rag-1** Batch6 | sibling | **sibling GREEN (Batch6 archived exclude + error-code table) + merge WAITING**; vector 诚实阻断 | Tip `1dee7127e` advances Batch5 `050c2b5e4`. Handoff Batch6 section. **Local, not pushed. Not on HEAD.** |
| **33 login max-depth** | sibling live-reverify | **CLEAR** (formal) + merge WAITING for related code | Tips `5b28f5131` + drawer `088d77dd3` (30n probe-post-login: `#home`, maxDepth=false). **Not on HEAD.** |
| **33 W06/E09/E16** | sibling live-reverify | **PARTIAL** (real-page evidence; docs `3ff63f3d9`) — **NOT** fake PASS / **NOT** GREEN | Real-page evidence recorded; do **not** upgrade to PASS/GREEN. Prior 30m BLOCKED `f1864cb9e`. Playwright line `passed` **≠** GREEN. |
| **33 listDenied** | sibling inject | **injected / wiring only — NOT product PASS** + merge WAITING | Tip **`f4a95cdd6`** (NOT `e865733ce`; o11 `5b363f1ab` + `604b` path). Do not upgrade home/product rows from this tip alone. |
| **33 复验 (overall)** | sibling live-verify | **WAITING** (login CLEAR; suite PARTIAL ≠ CLEAR) | Admin SUPERSEDE split rows above. Do **not** flip overall CLEAR while W06/E09/E16 is only PARTIAL. Never fake GREEN/PASS from Playwright literal "passed". |
| **mod-5** poster 空错 (carried) | sibling poster-export | **sibling GREEN + merge WAITING** (local not pushed) | Tip `61e97dd9c` carried from Batch25 FYI. o6 docs-only — does not touch poster-* from acceptance. |
| **mod-5** poster loading | sibling poster-export | **sibling GREEN (loading/success honesty) + merge WAITING** (local not pushed) | Tip `f789512ab` on baseline `61e97dd9c` (busy label, cancel/timeout maps, no fake green). o6 docs-only — does not touch poster-* from acceptance. |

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

## Carried Batch25 rows (brief) + prior decision

| ID | classify (Batch25 → carried) |
|----|------------------------------|
| mod-4 | sibling CLEAR residual `a2479ddb5` + merge WAITING |
| mem-2 B6/B7 | sibling GREEN thin `b6566822d`/`b5abcd59e` + merge WAITING (Batch8 refreshed above) |
| mem-1 | sibling GREEN `6c6a33ab3` + merge WAITING |
| 33 home | sibling GREEN thin `69010b946` + merge WAITING (push=否) |
| feat-a P0 | sibling CLEAR `5b28f5131` + merge WAITING |
| C02–C03 | sibling GREEN thin `0b6ac433b` + merge WAITING |
| feat-c | sibling GREEN `ed3584325` + merge WAITING |
| design-std Site-5 | sibling GREEN docs `d0abbaa4c` + merge WAITING; **design-std-first** |
| personal F | sibling GREEN thin `253997fd6` + 主台未验 + **159 no-push** + merge WAITING |
| rag-1 | sibling GREEN Batch5 `050c2b5e4` → Batch6 `1dee7127e` + vector 诚实阻断 + merge WAITING (local not pushed) |
| mod-1 AdminTask **158** | sibling GREEN + merge WAITING; after personal 154–156 (+159 when push authorized) |
| rag-2 | sibling GREEN thin + merge WAITING; **after rag-1** |
| SoftImage / o3 / o10 | sibling CLEAR/GREEN/partial + WAITING; brand shell before icon |
| o9 wiring-integrity | **IN HEAD** (`3010dc281`) |
| **mod-5 poster 空错** | sibling GREEN `61e97dd9c` + merge WAITING (local, not pushed) |
| **mod-5 poster loading** | sibling GREEN `f789512ab` (baseline `61e97dd9c`) + merge WAITING (local, not pushed) |
| M-制作卡 / DD-* canvas mega | Batch19 open/partial/rules-only/GPU — **no upgrade** |
| merge/push | **NOT authorized** |
| personal **159** | **no-push** (admin; Batch26 continue) |
| **33 复验** | **WAITING** overall — login max-depth **CLEAR** (`5b28f5131`+`088d77dd3`); W06/E09/E16 **PARTIAL** (docs `3ff63f3d9`; NOT fake PASS); listDenied **`f4a95cdd6`** ≠ PASS |

## Part B note — `--ds-*` / design-std-first

**On acceptance HEAD: still SKIP** (0 `--ds-*` CSS hits; no `design-tokens.css` on this tip).

Mainline `--ds-*` GREEN still **blocked** until design-std merges first (拍板 order #1). Batch26 **documents only**.

## Acceptance track

Batch26 is **read-only inventory**. No Page status upgrades for canvas mega IDs (制作卡/深设计 remain Batch19). No product code. No mig file creation/edits. Evidence vitest **skipped on acceptance HEAD** (prefer skip; tracks absent).

### Status for admin

**CLEAR-验收待命** for o6 Batch26 deliverable + post-freeze FYI (rag-1 Batch6 + 33 SUPERSEDE + mod-5 loading). Parallel merges remain **WAITING** / push not authorized. **33 overall WAITING** (login CLEAR; suite PARTIAL ≠ CLEAR) — **not fake GREEN/PASS.** No fake HEAD GREEN for OUT tips.

### Suggested next (admin / other tracks — not o6 Batch26 code)

1. Keep 拍板 when authorized: **design-std → rag-1 → rag-2 → AdminTask 158 → brand shell**. Personal **159** stays **no-push** until admin says otherwise.
2. **33**: continue real-page matrix until W06/E09/E16 can move PARTIAL→CLEAR (and overall WAITING→CLEAR); do **not** treat Playwright literal "passed" or PARTIAL as product GREEN/PASS.
3. After suite CLEAR: continue any remaining C0x live acceptance.
4. Do **not** ask o6 to fake HEAD GREEN for OUT tips; do **not** edit other tracks' mig files from acceptance.

## Notes

- 0 downgrades of prior canvas done; M-制作卡 / DD-* remain as Batch19.
- Did not stage dirty `.tmp-*` / shared-tree product files / sibling checkouts.
- Did not touch `workbench.tsx` 图文/海报导出 or poster-* product from acceptance (mod-5 owns); **ledger-only** carry of sibling tip `61e97dd9c`.
- Did not rewrite `9e0afea4c`; no fake G-04/Decision/制作卡 mega/payment/GPU.
- Did **not** create or edit any `backend/migrations/*` file.
- Prefer skip vitest on acceptance HEAD (Batch26).
- Page `c57ce0ae` order **5q** + AS_OF after commit (EditCanvas).

### Post-freeze FYI (admin formal)

- **rag-1 Batch6** `1dee7127e` verified OUT on disk (`rag1/track-a-retrieve`); sibling GREEN+WAITING; not pushed. (FYI commit `2e11411ed`)
- **33 SUPERSEDE** (admin): login max-depth **CLEAR** (`5b28f5131` + `088d77dd3`); W06/E09/E16 **PARTIAL** (real-page evidence; docs tip `3ff63f3d9`; **NOT** fake PASS); listDenied tip **`f4a95cdd6`** (NOT `e865733ce`); overall 33 **WAITING**; never fake GREEN/PASS. (this FYI commit; supersedes BLOCKED/`e865733ce` wording in `2e11411ed`)
- **mod-5 poster loading** `f789512ab` verified OUT on disk (`mod5/poster-export-loading-honesty`); parent/baseline `61e97dd9c`; sibling GREEN+WAITING; not pushed. (FYI commit `8eb80342a`)

## Commit tip

- Ledger tip: 8ffdbd046 — `docs(canvas): Batch26 acceptance ledger — mem-2/feat-b/mod-2/o11/o8/o9/33`
- Annotate: `8307f913d`
- Follow-up FYI #1: `2e11411ed` — rag-1 Batch6 `1dee7127e` + 33 formal (later SUPERSEDE)
- Follow-up FYI #2: `8eb80342a` — mod-5 poster loading `f789512ab` (baseline `61e97dd9c`)
- Follow-up FYI #3 (this commit): 33 SUPERSEDE — W06/E09/E16 PARTIAL; listDenied `f4a95cdd6`; docs `3ff63f3d9`
- Base at Batch26 start: `dcf5ea621` (Batch25 follow-up / mod-5 FYI)
- Prior: Batch25 ledger `75619dd49` · annotate `eeeb7e9ed` · mod-5 follow-up `dcf5ea621`
- Local only — do not push.
