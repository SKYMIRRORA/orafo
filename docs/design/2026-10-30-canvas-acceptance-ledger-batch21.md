# Canvas acceptance ledger — Batch21 (o6)

AS_OF: 2026-10-30 Asia/Singapore · read-only acceptance. Base annotate tip `e15cd9369` (Batch20). Local only — **do not push**.

Scope: **admin拍板写入** + **只读对账** new sibling tips (mem-1/2 · mod-3 · orafo5 SoftImage · o8/o9 · design-std Site-2). Carry Batch20 honest rows updated by 拍板. **No business feature code.** Never invent GREEN on acceptance HEAD. No workbench 图文/海报导出; no poster-*; no rewrite of `9e0afea4c`.

Hard avoid: poster/workbench 顶栏导出; layer-animation*; feat-b/c product rewrites; G-04/Decision/DeepSeek/harness; fake 制作卡 mega / payment / GPU; never push; no history rewrite. C02–C06: ledger rows only — **o6 this batch only ledger, NO development**.

## Tips (acceptance branch)

| SHA | Role |
| --- | --- |
| `e15cd9369` | tip at Batch21 start (Batch20 annotate) |
| `6dd151809` / `e15cd9369` | Batch20 ledger + annotate |
| `67f7296cb` | Batch19 annotate (Batch20 reconcile base) |
| `afd3fb221` | HEAD immediately before Batch20 ledger |

## admin拍板 (2026-10-30)

Recorded for orafo admin (禁空等). **Push still NOT authorized.**

1. **AdminTask mig 153→158** (mod-1 ordered; **153 reserved for main-repo starred** = HEAD `153_account_starred_skill_ids.sql`). Sibling evidence: `.local/mod1-council-r1020-31` already has `backend/migrations/158_admin_tasks.sql` (no `153_admin_tasks.sql` on that tip).
2. **merge order** (push NOT authorized yet):
   - rag-1 (**157** intent / tip on `rag1/track-a-retrieve`) → rag-2 (`rag2/track-b-ui`);
   - AdminTask (**158**) **after** no conflict with personal **154–156** (personal-agent / mem worktrees: `154_personal_conversation_deletion.sql` · `155_personal_conversation_read_state.sql` · `156_personal_conversation_fork.sql`);
   - brand: **shell before icon** (icon still deferred / rules-only).
3. **design-std merges first** before mainline `--ds-*` GREEN; sibling CSS pilots stay **sibling GREEN / merge WAITING** until tokens land on acceptance.
4. **C02–C06：可派** product thin track — admin assigns elsewhere; **o6 this batch only ledger, NO development**.

## Parallel tips (NOT ancestors of acceptance HEAD) — Part B + carried

`git merge-base --is-ancestor <sha> HEAD` → **OUT** unless noted. Do **not** mark Page canvas mega IDs done from OUT tips alone.

| Track | Branch / worktree | Key tip(s) | On HEAD? |
| --- | --- | --- | --- |
| **mem-1** Track A | `mem1/track-a-store` · `.local/mem1-20261030` | `e2e761743` Batch1 · `f741a901b` Batch2 opaque cursors + error shapes · handoff `docs/handoffs/R-1030-memory-track-a.md` | **No** |
| **mem-2** Track B | `mem2/track-b-ui` · `.local/mem2-20261030` | `f3c7ec119` B1 · `c3a3f0942` B2 · `1835beae0`/`f056283c2` B3 · `396a6bc17`/`39602bcb9` B4 · handoff `R-1030-memory-track-b.md` | **No** |
| **mod-3** Track3 | `mod3/r1021-16-conversation-archive` · `.codex/worktrees/mod3-r1021-16-conversation-archive/orafo` | `7733e11f8` sanitize report · `91a470490` local draft resume · `5416e0445` archive list pending vs failed honesty | **No** |
| **orafo5 SoftImage** | `fix/softimage-notify-20261030` · `orafo-worktrees/softimage-notify-20261030` | `494e5e5cc` extract SoftImage · `15dd6df5a` migrate community+homepage · `a4315fbed` Batch3 CLEAR · handoffs `R-1030-softimage-notify*.md` | **No** |
| **o8 help** | `docs/o8-help-20261030` · `.local/o8-help-20261030` | `7c95fdd74` · `071d7bf9d` · `36d07b8fe` coverage/function-map | **No** |
| **o8 thin / N1 assets** | `docs/o8-thin-handoff-sync-20261030` · `.local/o8-thin-slices-20261030` | `7114f7458` hygiene · `946c8f9c7` N1 somart logos import | **No** |
| **o9 wiring-integrity** | already on acceptance chain | `40ad5cbb7` B1 · `1d793a49c` B2 · `3010dc281` B3 docs close stale Comfy「未接线」 | **Yes (IN)** |
| **design-std Site-2** | `design/libtv-frontend-standard` · `.local/design-std-20261030` | Site-1 `b55e671b6` · Site-2 `2013e756a` account/settings/login/developer · prior CLEAR `628831db9` · handoff `R-1030-frontend-design-standard.md` | **No** |
| mod-1 AdminTask | `fix/mod1-council-r1020-31` | `554f66fcf` / `e7de9da39` / `10908715d` · mig **`158_admin_tasks.sql`** (拍板 applied on sibling) | **No** |
| rag-1 / rag-2 | `rag1/track-a-retrieve` · `rag2/track-b-ui` | prior Batch20 tips (keyword stand-in / UI thin) | **No** |
| feat-a/c ds · mod-2 · o11 brand | prior Batch20 branches | prior Batch20 tips | **No** |

## Sources (docs / code — read-only)

- `docs/handoffs/R-1030-memory-track-a.md` @ mem1 `f741a901b`
- `docs/handoffs/R-1030-memory-track-b.md` @ mem2 `39602bcb9`
- `docs/handoffs/R-1030-softimage-notify.md` / `R-1030-softimage-notify-batch2.md` / `R-1030-softimage-notify-batch3-CLEAR.md` @ SoftImage `a4315fbed`
- `docs/handoffs/R-1030-frontend-design-standard.md` @ design-std `2013e756a` (Site-2 section)
- o8: `docs/help/coverage.md` + `docs/help/function-map.json` @ `36d07b8fe` (diff vs HEAD large; not merged)
- o9: tips `40ad5cbb7` / `1d793a49c` / `3010dc281` **ancestors of HEAD**
- Acceptance HEAD checks: **no** `web/components/soft-image.tsx` · **no** `web/styles/design-tokens.css` · **0** `--ds-*` in `web/**/*.css` · **no** `web/components/assistant/personal-memory-manager.tsx` · **no** `backend/internal/httpapi/personal_memory_page_test.go` · **no** `archiveListScopeLabel` on `conversation-history.tsx` · HEAD migs stop at **153** starred (no 154–158 on acceptance tip)

## Matrix — Part B (new reconcile)

| ID | Page / track status | classify | tip/docs vs code (honest) |
|----|---------------------|----------|---------------------------|
| **mem-1** | sibling store | **sibling GREEN evidence + merge WAITING** | Tips `e2e761743`/`f741a901b`: list keyset pagination, GET-by-id, forget-confirm, **opaque** cursors, stable 400/403/404 shapes; handoff `R-1030-memory-track-a.md`. Files under sibling `backend/internal/data/personal_agent_memory.go` + `httpapi/personal_memory_page_test.go`. **HEAD**: base personal memory HTTP exists; **Track A page/opaque/confirm slice absent** (no `personal_memory_page_test.go`). Residuals: no hard-delete job; E2E unverified. |
| **mem-2** | sibling UI | **sibling GREEN / partial KEEP + merge WAITING** | Tips through `39602bcb9`: Manager surface + settings entry + `--ds-*` via copied tokens + mem-1 confirm header / list envelope / detail GET. Paths: `web/components/assistant/personal-memory-manager.tsx` (+css/tests), `web/lib/orafo/personal-memory-manager.ts`. E2E **未开**. Opaque cursor UI **未接** until mem-1 Batch2 merged. **Not on HEAD.** |
| **mod-3** Track3 | sibling honesty | **sibling GREEN evidence + merge WAITING** | `7733e11f8` sanitize report for legacy projection drops (`web/lib/orafo/conversation-history.ts`); `91a470490` honest local draft resume (`conversation-draft-status` / `local-conversation-draft`); `5416e0445` `archiveListScopeLabel` / `archiveListEmptyLabel` pending vs failed. **HEAD lacks** `archiveListScopeLabel` (0 hits). Do not invent HEAD GREEN. |
| **orafo5 SoftImage** | sibling CLEAR | **sibling GREEN (CLEAR) + merge WAITING** | `a4315fbed` Batch3 CLEAR: SoftImage shared component; studio-home / skill-library / creative-media-review migrated; vitest `soft-image*.test.tsx` claimed on WT. Paths: `web/components/soft-image.tsx` (+css/tests), handoffs CLEAR. **HEAD: soft-image.tsx / resilient-image.tsx absent.** design-tokens still sibling-dependent for `--ds-*` micro. |
| **o8** | sibling docs/assets | **rules-only / docs sibling + merge WAITING** (help) · **assets sibling** (N1) | Help tip `36d07b8fe`: `docs/help/coverage.md` + `function-map.json` (large diff vs HEAD). Thin tip `946c8f9c7`: `docs/design/assets/2026-10-28-somart-n1-logos/*`. **Neither on HEAD** (`2026-10-28-somart-n1-logos` absent). Not product UI GREEN. |
| **o9** | **on acceptance HEAD** | **HEAD landed (wiring-integrity)** — not a sibling-only claim | `40ad5cbb7` Comfy desk/size/unpriced tests + R-1029-04 close; `1d793a49c` desk wait OpenAPI + Sovits/Wait; `3010dc281` docs close stale「未接线」(+ poster honesty touch already in history). **IN** vs HEAD. Note: Batch3 touched `workbench.tsx` / `poster-export*` historically — Batch21 **did not** edit those (read-only). Residual product gaps outside o9 scope unchanged. |

## Matrix — design-std Site-2 + carried Batch20 (拍板-updated)

| ID | Page / track status | classify | tip/docs vs code (honest) |
|----|---------------------|----------|---------------------------|
| **design-std Site-2** | sibling CLEAR (WT) | **sibling GREEN (Site-2 CSS) + merge WAITING**; **design-std-first** per 拍板 | Tip `2013e756a`: account-access/center/security, login-security, legacy-account-pages, developer-* shells → `var(--ds-*, …)`. Site-1 `b55e671b6`. Tokens + `design-system.md` on WT. **HEAD: 0 `--ds-*` CSS; no `design-tokens.css`.** Mainline `--ds-*` GREEN **blocked** until design-std merges first (拍板 #3). |
| **mod-1 AdminTask** (**158**) | sibling | **sibling GREEN evidence + merge WAITING** (拍板 #1/#2) | Tips `554f66fcf`/`e7de9da39`/`10908715d`; mig file **`158_admin_tasks.sql`** already on sibling (153→158 done there). Merge **after** personal **154–156** conflict check. **Not on HEAD.** |
| **rag-1 retrieve** | sibling | **sibling GREEN (keyword stand-in) + 诚实阻断 (vector) + merge WAITING** | Batch20 tips unchanged; merge **before** rag-2 per 拍板 #2. **Not on HEAD.** |
| **rag-2 retrieve UI** | sibling | **sibling GREEN (UI thin) + merge WAITING** | Needs rag-1 first. **Not on HEAD.** |
| **feat-a / feat-c ds** | sibling pilots | **sibling CSS pilot + merge WAITING** (not mainline GREEN) | Per 拍板: stay sibling until design-std lands. |
| **mod-2** | sibling | **CLEAR-pending-API** | Unchanged vs Batch20; not HEAD ancestor. |
| **o11 brand** | sibling shell partial | **partial KEEP (shell) + rules-only (icon)**; **shell before icon** (拍板 #2) | Icon deferred. **Not on HEAD.** |
| **C02–C06** | **open / 可派** | **ledger-only — admin assigns elsewhere** (拍板 #4) | o6 **no development** this batch. C02 home recent dedupe · C03 thumb broken-image · C04 project list sort/filter · C05 archive identity · C06 skill clear-all filters. |

## Part B note — `--ds-*` / design-std-first

**On acceptance HEAD: still SKIP** (0 `--ds-*` in `web/` CSS; no `design-tokens.css`).

**拍板 #3**: design-std merges **first**; then sibling pilots (feat-a/c, mod-2, SoftImage micro, mem-2 tokens copy, Site-1/2) may be evaluated for mainline GREEN. Batch21 **documents only** — no CSS pilot implementation on this tip.

## Acceptance track

Batch21 is **read-only inventory + 拍板 ledger**. No Page status upgrades for canvas mega IDs (制作卡/端口/五批 remain Batch19). No product code. Evidence vitest **skipped** (Part B tracks absent on HEAD except o9 already landed; asserting SoftImage/mem/mod-3 strings on HEAD would fail or invent).

### Status for admin

**CLEAR-验收待命** for o6 Batch21 deliverable (拍板 recorded + Part B reconciled). Parallel merges remain **WAITING** / push not authorized. o9 wiring-integrity already on HEAD.

### Suggested next (admin / other tracks — not o6 Batch21 code)

1. Execute merge order when authorized: **design-std** → (optional `--ds-*` pilot land) ; **rag-1 → rag-2** ; **AdminTask 158** after personal **154–156** conflict check ; brand **shell then icon**.
2. Assign **C02–C06** to product thin track owner (可派).
3. mem-1 → mem-2 merge sequencing (opaque cursor UI still open on mem-2).
4. SoftImage / mod-3 merge when admin schedules (sibling CLEAR/GREEN only).
5. o8 help/function-map + N1 assets: docs/assets merge decision (not product GREEN).
6. Do **not** ask o6 to fake HEAD GREEN for OUT tips.

## Notes

- 0 downgrades of prior canvas done; M-制作卡 / DD-* remain as Batch19.
- Did not stage dirty `.tmp-*` / shared-tree product files / sibling checkouts.
- Did not touch `workbench.tsx` 图文/海报顶栏导出 or poster-* (mod-5).
- Did not rewrite `9e0afea4c`; no fake G-04/Decision/制作卡 mega/payment/GPU.
- Page `c57ce0ae` order **5l** + AS_OF after commit.

## Commit tip

- Ledger: _(this commit)_ (`docs(canvas): Batch21 acceptance ledger — 拍板 + mem/mod-3/SoftImage/o8-o9/design-std`)
- Base at Batch21 start: `e15cd9369` (Batch20 annotate)
- Local only — do not push.
