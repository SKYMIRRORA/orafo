# Canvas acceptance ledger - Batch22 (o6)

AS_OF: 2026-10-30 Asia/Singapore — read-only acceptance reconcile of **updated sibling tips**. Base: Batch21 annotate tip `dd6862d83` (ledger `94daf69bf`); acceptance tip at Batch22 start `be6b983ff` (docs landed after Batch21 annotate). Local only — **do not push**. **merge/push still NOT authorized.**

Scope: reconcile latest tips for **mod-2** Batch10+ · **feat-a** batch-2/3 (no batch-4 tip found) · **o10 / o3 / o11** · **rag-1/2** Batch3–4 · **personal-agent** E/F. Update **C02–C06** rows to **assigned to 33/feat-c** (ledger only — no development). Carry Batch20/21 拍板. **No business/product UI code.** Never invent GREEN on acceptance HEAD. No workbench 图文/海报顶栏导出; no poster-*; no rewrite of `9e0afea4c`.

Hard avoid: poster/workbench 导出; layer-animation*; feat-b/c product rewrites; G-04/Decision/DeepSeek/harness; fake 制作卡 mega / payment / GPU; never push; no history rewrite. **C02–C06: o6 ledger note only — DO NOT develop.**

## Tips (acceptance branch)

| SHA | Role |
| --- | --- |
| `d0730136a` | Batch22 ledger tip |
| `be6b983ff` | tip at Batch22 start (post-Batch21 docs: K01/PF19.1) |
| `dd6862d83` / `94daf69bf` | Batch21 annotate + ledger |
| `e15cd9369` / `6dd151809` | Batch20 annotate + ledger |
| `67f7296cb` | Batch19 annotate (Batch20 base) |

## Admin 拍板 (still in force — from Batch21; Batch22 carries)

Recorded for orafo admin (禁空等). **Push still NOT authorized. Do not merge mainline.**

1. **AdminTask mig 153→158** (mod-1 ordered; **153 reserved** for HEAD `153_account_starred_skill_ids.sql`). Sibling already uses `158_admin_tasks.sql`.
2. **merge order** (when authorized):
   - rag-1 (**157** / `rag1/track-a-retrieve`) → rag-2 (`rag2/track-b-ui`);
   - AdminTask (**158**) **after** personal **154–156** (sibling also has `157_personal_conversation_deletion_marker.sql` — conflict-check vs rag **157**);
   - brand: **shell before icon** (icon still deferred / rules-only).
3. **design-std merges first** before mainline `--ds-*` GREEN.
4. **C02–C06 assigned to 33/feat-c** — o6 **ledger only**, no development (Batch22 update from Batch21 可派).

## Parallel tips (NOT ancestors of acceptance HEAD) — Batch22 reconcile

`git merge-base --is-ancestor <sha> HEAD` → **OUT** for all key tips below unless noted. Do **not** mark Page canvas mega IDs done from OUT tips alone.

| Track | Branch / worktree | Key tip(s) | On HEAD? |
| --- | --- | --- | --- |
| **mod-2** | `mod2/r1021-22-creative-tools` · `orafo-wt-mod2-r1021-22` | Batch9 `--ds-*` `48ebc68be` · **Batch10** honesty `cfbc2657c` (+ `.tmp-mod2-batch10.md`) | **No** |
| **feat-a** | `feat-a/honesty-empty-error-20261030` · `orafo-feat-a-wt` | batch-1 `9ba39e0e1`/`e3bda1a49` · batch-2 `1014a0f8e`/`25cc67a8d` · **batch-3** `a58e03456`/`d5d7e566e` · handoffs `R-1030-feat-a-ds-css-pilot-batch{2,3}-CLEAR.md` | **No** |
| **o10** developer hollow | `fix/developer-hollow-states-clean-2026-10-30` · `orafo-wt-hollow-clean-20261030` | ops hollow `cfc2a3a56`/`89e2e6d35` · H-04 `147a379f7`/`de333d266` · login-security `ea5e59d3b`/`e311d5c42` · console/ds `26576ebf0`/`81a677fa8` · agent/models missing `e8e15bd99`/`05fd95316` · unknown-route `23026f78a`/`9a6e2b5fa` · residual docs `9e3853514` | **No** (HEAD has older `resolveDeveloperRoute` unknown flag only) |
| **o3** model desk | `fix/r1018-01-model-mgmt-honest-2026-10-30` · `.local/o3-models-20261030` | honesty `86b62ac08`/`cbd8c65e6` · `--ds-*` shell `cd5165724` · channel-keys/catalog `aa71c5a8c` | **No** |
| **o11** brand | `ui/brand-shell-copy-r1020-39` · `orafo-brand-copy-r1020-39` | shell `6c611cd99` · residual `1280adfc9` · remaining labels `4d31035b2` · `web/lib/brand.ts` | **No** |
| **rag-1** | `rag1/track-a-retrieve` · `.local/rag1-20261030` | Batch1 `1787d9058` · Batch2 `2a1f90887` · **157 mig** `a3b381e24` · handoff `R-1030-rag-track-a.md` | **No** |
| **rag-2** | `rag2/track-b-ui` · `.local/rag2-20261030` | B1–2 prior · **Batch3** `8a1652da4`/`f39f41d45` · **Batch4** `8a26ae514`/`61132af50` · handoff `R-1030-rag-track-b.md` | **No** |
| **personal-agent** | `codex/personal-agent-audit-20261030` · `.local/personal-agent-20261030` | A–D tips · **Batch E** ledger `4236f995b` · migs **154–156** (+ sibling `157_personal_conversation_deletion_marker.sql`) · **Batch F absent** | **No** |
| C02–C06 | assigned **33/feat-c** | ledger assignment only this batch | n/a (o6 no code) |

Carried (Batch21, still OUT unless noted): mem-1 `f741a901b` · mem-2 `39602bcb9` · mod-3 `5416e0445` · SoftImage `a4315fbed` · o8 `36d07b8fe`/`946c8f9c7` · design-std Site-2 `2013e756a` · mod-1 AdminTask `10908715d` · **o9 IN HEAD** `3010dc281`.

## Sources (docs / code — read-only)

- mod-2: `.tmp-mod2-batch10.md` @ `cfbc2657c`; `web/lib/orafo/creative-team-center.ts` `teamStateLabel` / `TEAM_STATE_LABELS` (sibling only)
- feat-a: `docs/handoffs/R-1030-feat-a-ds-css-pilot-batch2-CLEAR.md` · `R-1030-feat-a-ds-css-pilot-batch3-CLEAR.md` @ feat-a WT
- o10: `docs/handoffs/R-1030-developer-*-clear.md` / `R-1030-login-*-clear.md` @ hollow-clean WT tip `9e3853514`
- o3: `web/lib/orafo/model-management.ts` honesty helpers + `web/styles/design-tokens.css` on o3 WT `aa71c5a8c`
- o11: `web/lib/brand.ts` @ `4d31035b2`; icon still R-1020-39 rules-only
- rag-1: `backend/migrations/157_knowledge_retrieve_chunks.sql` + `backend/internal/knowledge/retrieve.go` @ `a3b381e24`
- rag-2: `web/lib/orafo/knowledge-retrieve.ts` + knowledge-library manage honesty @ `8a26ae514` / annotate `61132af50`
- personal: `docs/handoffs/2026-10-30-personal-agent-batch-{A..E}-*.md` @ `4236f995b`; **no Batch F file/commit**
- Acceptance HEAD probes: **no** `brand.ts` · **no** `knowledge/retrieve.go` · **no** `knowledge-retrieve.ts` · **no** `design-tokens.css` · **no** `personal-member-boundary.ts` · **no** `teamStateLabel` · **0** `--ds-*` in `web/**/*.css` · migs stop at **153** starred (no 154–158 on acceptance tip)

## Matrix — Batch22 reconcile (updated tips)

| ID | Page / track status | classify | tip/docs vs code (honest) |
|----|---------------------|----------|---------------------------|
| **mod-2** Batch10+ | sibling | **sibling GREEN evidence (Batch10 honesty) + CLEAR-pending-API (CT01/API) + merge WAITING** | Tip `cfbc2657c`: `teamStateLabel` / Chinese failure·unknown·stuck labels; tool-directory unknown unified; vitest creative-team-center + tool-directory claimed on WT. Prior B6–9 `--ds-*` map @ `48ebc68be`. CT01 / real engines **still pending-API** (not fake-completed). **HEAD: no `teamStateLabel`** — do not invent HEAD GREEN. |
| **feat-a** batch-2/3 | sibling CSS pilot CLEAR | **sibling GREEN (CSS micro-pilot CLEAR) + merge WAITING**; **design-std-first** | batch-2 `1014a0f8e` asset/project/studio-library; batch-3 `a58e03456` asset-management/trash/reuse — `var(--ds-*, #hex)` only; tokens **not** copied. **No batch-4 tip** found on WT (HEAD of feat-a = `d5d7e566e` batch-3 annotate). **Not on HEAD** (0 `--ds-*` CSS). |
| **o10** developer hollow | sibling CLEAR chain | **sibling GREEN (CLEAR slices) + merge WAITING** | Hollow-clean tip `9e3853514` closes docs residual after FE tips (unknown-route `23026f78a`, missing agent/models, login-security, H-04 pause/cancel, ops hollow). Paths under sibling `developer-center*` / `developer-navigation` / login-security. **HEAD** already has baseline `resolveDeveloperRoute` `unknown?: boolean` from older history — **o10 CLEAR alert panels / missing-detail / `--ds-*` pilots are OUT** (not ancestors). Do not invent full o10 HEAD GREEN. |
| **o3** model desk | sibling | **sibling GREEN (honesty + `--ds-*` shell) + merge WAITING** | Tips `86b62ac08`→`aa71c5a8c`: `modelCatalogLoadFailedMessage` / access-denied / channel-keys empty honesty + model-management `--ds-*` + copied `design-tokens.css` on WT. **HEAD lacks** those helpers and tokens file. |
| **o11** brand | sibling shell expanded | **partial KEEP (shell sibling) + rules-only (icon)**; **shell before icon** | Tips `6c611cd99`→`4d31035b2`: `web/lib/brand.ts` routes remaining ORAFO display labels → somart / 梦绘星图. **HEAD: no `brand.ts`.** Icon still deferred per R-1020-39. |
| **rag-1** Batch3–4 window | sibling | **sibling GREEN (keyword stand-in) + 诚实阻断 (vector) + merge WAITING** | New tip `a3b381e24`: mig **154→157** + isolated PG keyword/tsvector test (154–156 reserved for personal). Prior `2a1f90887`/`1787d9058` stand-in API. Vector/cloud RAG still **blocked** (no embedding key). **Not on HEAD.** Merge **before** rag-2. |
| **rag-2** Batch3–4 | sibling | **sibling GREEN (UI thin Batch3–4) + merge WAITING** | Batch3 `8a1652da4`: `--ds-*` pilot + purpose-fixed (model_input only) copy. Batch4 `8a26ae514` / annotate `61132af50`: manage upload/list/archive honesty against existing meme APIs (no invented endpoints). E2E needs rag-1. **Not on HEAD.** |
| **personal-agent E/F** | sibling isolation | **sibling GREEN evidence (isolation unit A–E) + 主台未验 / 诚实阻断 leftovers + merge WAITING**; **Batch F absent** | Batch E tip `4236f995b` docs ledger only (no five-tier fake). D `2577f3479` member boundary fence; C delete+fork UI; A–B memory isolation. Migs **154–156** (+ sibling **157** deletion_marker — note vs rag **157**). **No Batch F commit/handoff** on WT. **HEAD: no `personal-member-boundary.ts` / no 154–157 migs.** |
| **C02–C06** | **assigned to 33/feat-c** | **ledger-only assignment** (o6 no development) | C02 home recent dedupe · C03 thumb broken-image · C04 project list sort/filter · C05 archive identity · C06 skill clear-all filters. (Sibling `fix/non-canvas-harden-20261030` has OUT tips touching some of these — **not** treated as HEAD GREEN; ownership now **33/feat-c**.) |

## Carried Batch20/21 decision rows (brief — self-contained)

| ID | classify (unchanged intent) |
|----|------------------------------|
| mod-1 AdminTask **158** | sibling GREEN + merge WAITING; after personal 154–156 |
| mem-1 / mem-2 | sibling GREEN/partial + merge WAITING (Batch21) |
| mod-3 | sibling GREEN + merge WAITING |
| SoftImage | sibling CLEAR + merge WAITING |
| o8 help/N1 | docs/assets sibling + merge WAITING |
| o9 wiring-integrity | **IN HEAD** (`3010dc281`) |
| design-std Site-2 | sibling GREEN + merge WAITING; **design-std-first** |
| feat-c ds pilot | sibling CSS pilot + merge WAITING (`a75f21385`) |
| M-制作卡 / DD-* canvas mega | Batch19 open/partial/rules-only/GPU — **no upgrade** |

## Part B note — `--ds-*` / design-std-first

**On acceptance HEAD: still SKIP** (0 `--ds-*` in `web/` CSS; no `design-tokens.css`).

Sibling pilots expanded (feat-a batch-2/3, mod-2 B6–9, rag-2 B2–3, o3, o10 shells, SoftImage micro, mem-2, Site-1/2). Mainline `--ds-*` GREEN still **blocked** until design-std merges first (拍板 #3). Batch22 **documents only**.

## Acceptance track

Batch22 is **read-only inventory** of updated sibling tips. No Page status upgrades for canvas mega IDs (制作卡/端口/五批 remain Batch19). No product code. Evidence vitest **skipped** (tracks absent on HEAD — asserting sibling strings on HEAD would fail or invent).

### Status for admin

**CLEAR-验收待命** for o6 Batch22 deliverable (updated tips reconciled + C02–C06 assignment noted + 拍板 carried). Parallel merges remain **WAITING** / push not authorized. No fake HEAD GREEN.

### Suggested next (admin / other tracks — not o6 Batch22 code)

1. Keep merge order when authorized: **design-std** → (optional `--ds-*` pilot land); **rag-1 → rag-2**; **AdminTask 158** after personal **154–156** (+ resolve personal sibling **157** deletion_marker vs rag **157**); brand **shell then icon**.
2. **33/feat-c** owns **C02–C06** (o6 does not implement).
3. personal-agent: Batch F **not started** — admin decides whether F is needed before merge; 主台未验 remains.
4. mod-2: Batch10 honesty accept vs still CLEAR-pending-API for CT01.
5. feat-a: no batch-4 tip — stop at batch-3 CLEAR unless admin opens new CSS scope.
6. Do **not** ask o6 to fake HEAD GREEN for OUT tips.

## Notes

- 0 downgrades of prior canvas done; M-制作卡 / DD-* remain as Batch19.
- Did not stage dirty `.tmp-*` / shared-tree product files / sibling checkouts.
- Did not touch `workbench.tsx` 图文/海报顶栏导出 or poster-* (mod-5).
- Did not rewrite `9e0afea4c`; no fake G-04/Decision/制作卡 mega/payment/GPU.
- Page `c57ce0ae` order **5m** + AS_OF after commit.

## Commit tip

- Ledger tip: `d0730136a` — `docs(canvas): Batch22 acceptance ledger — mod-2/feat-a/o10-o3-o11/rag/personal`
- Annotate: (this commit) tip SHA recorded after ledger land
- Base at Batch22 start: `be6b983ff` (post Batch21 annotate `dd6862d83`)
- Local only — do not push.