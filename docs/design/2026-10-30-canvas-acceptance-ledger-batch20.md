# Canvas acceptance ledger — Batch20 (o6)

AS_OF: 2026-10-30 Asia/Singapore · read-only reconcile of parallel track tips against acceptance HEAD `67f7296cb` (Batch19 annotate). Local only — do not push.

Scope: **只读验收对账** for mod-1 AdminTask(/158), rag-1/2 retrieve, feat-a/c `--ds-*` / design-std, mod-2 CLEAR-pending-API, o11 brand, plus **C02–C06 ledger-only** (no product code). Cite real tip SHAs + branch/file paths. **Never invent GREEN on this acceptance tip.** No business feature changes; no workbench 图文/海报导出; no poster-*; no rewrite of `9e0afea4c`.

Hard avoid: poster/workbench 图文海报导出; layer-animation*; feat-b/c product rewrites; G-04/Decision/DeepSeek/harness; fake 制作卡 mega / payment / GPU; never push; no history rewrite.

## Tips (acceptance branch)

| SHA | Role |
| --- | --- |
| `67f7296cb` | tip at Batch20 start (Batch19 annotate tip-fix) |
| `ab2217a5e` / `e8af6c1b5` / `67f7296cb` | Batch19 ledger + annotates |
| `33ddd3122` | Batch18 annotate base (prior chain) |

## Parallel tips (NOT ancestors of acceptance HEAD)

All of the following `git merge-base --is-ancestor <sha> HEAD` → **OUT**. Evidence lives on sibling local branches / worktrees only. Do **not** mark Page IDs done from these alone.

| Track | Branch | Key tip(s) | On HEAD? |
| --- | --- | --- | --- |
| mod-1 AdminTask | `fix/mod1-council-r1020-31` | `554f66fcf` FE thin · `e7de9da39` persist/HTTP/OpenAPI/mig **153** · `10908715d` Batch4 handoff (isolated PG green) · docs `1de854ce6` | **No** |
| rag-1 retrieve | `rag1/track-a-retrieve` | `1787d9058` Batch1 keyword stand-in · `2a1f90887` Batch2 PG tsvector + 403 · handoff `cb819b3c9` | **No** |
| rag-2 retrieve UI | `rag2/track-b-ui` | `b0bcfe5cc` UI thin · `10ba01ce7` 403 copy · `c99d67937` Batch2 polish + design-tokens pilot · handoff `f69377271` / `92557e090` | **No** |
| feat-a ds | `feat-a/honesty-empty-error-20261030` | `9ba39e0e1` CSS `--ds-*` micro-pilot · CLEAR handoff `e3bda1a49` | **No** |
| feat-c ds | `feat-c/honesty-empty-error-20261030` | `a75f21385` CIP/PV/creative `--ds-*` pilot | **No** |
| design-std | `design/libtv-frontend-standard` | `628831db9` Batch3 workspace-settings `--ds-*` CLEAR; tokens under `.local/design-std-20261030` | **No** (HEAD has **0** `--ds-*` in `web/**/*.css`) |
| mod-2 | `mod2/r1021-22-creative-tools` | honesty `2b88d6985`…`e6e1177c7` · `--ds-*` map `4dd6d1626`…`48ebc68be` | **No** |
| o11 brand | `ui/brand-shell-copy-r1020-39` | `6c611cd99` shell copy somart / 梦绘星图 · docs `42ff43cb0` | **No** (`web/lib/brand.ts` absent on HEAD) |

## Sources (docs / code — read-only)

- `docs/handoffs/R-1030-creative-admin-P0.md` @ `10908715d` (Batch4 howToTry + residuals)
- `docs/handoffs/R-1030-rag-track-a.md` @ `2a1f90887` / `cb819b3c9`
- `docs/handoffs/R-1030-rag-track-b.md` @ `rag2/track-b-ui`
- `docs/handoffs/R-1030-feat-a-ds-css-pilot-CLEAR.md` @ `e3bda1a49`
- feat-c note `.tmp-feat-c-ds-pilot.md` @ `a75f21385`
- `docs/handoffs/R-1020-39-brand-icon.md` / `R-1020-39-brand-design.md` (icon 仍待评阅)
- Acceptance HEAD: `backend/migrations/153_account_starred_skill_ids.sql` present; **no** `153_admin_tasks.sql` / no `creative-admin.tsx` / no `knowledge_retrieve.go` / no `--ds-*` CSS / no `brand.ts`

## Matrix (reconcile IDs)

| ID | Page / track status | classify | tip/docs vs code (honest) |
|----|---------------------|----------|---------------------------|
| **mod-1 AdminTask** (将改号 **158**) | **not on Page canvas checklist** · sibling **partial** | **sibling GREEN evidence + merge WAITING** | Tips `554f66fcf` / `e7de9da39` / `10908715d` on `fix/mod1-council-r1020-31`: entry + four states + store/HTTP/OpenAPI + labeled local fallback; Batch4 isolated PG store/HTTP tests PASS per handoff. **Acceptance HEAD lacks files.** Migration on tip is **`153_admin_tasks.sql`** but HEAD already owns **`153_account_starred_skill_ids.sql`** → admin note **将改号 158** before any merge. Residuals (handoff): demo transition ≠ real agent dispatch; sessionStorage fallback when API down; shared/prod DB **not** migrated. |
| **rag-1 retrieve** | sibling **partial** (stand-in) | **sibling GREEN (keyword stand-in) + 诚实阻断 (vector)** | `1787d9058` + `2a1f90887` + handoff `cb819b3c9`: `POST /knowledge/retrieve`, `engine=local_keyword_standin`, PG keyword/tsvector, `knowledge_permission_unavailable`→403. **Not** cloud/vector RAG (no embedding key — blocked). **Not on HEAD.** |
| **rag-2 retrieve UI** | sibling **partial** | **sibling GREEN evidence (UI thin) + merge WAITING** | `b0bcfe5cc` / `10ba01ce7` / `c99d67937`: KnowledgeLibrary retrieve panel + honesty copy; vitest `knowledge-retrieve.test.ts` claimed on branch. End-to-end needs rag-1 merge. **Not on HEAD.** |
| **feat-a ds** | sibling CSS pilot CLEAR | **已有文档/规则 + sibling CSS pilot** | `9ba39e0e1` + `e3bda1a49`: storage/transfer/drawer `var(--ds-*, #hex)` micro-pilot; design-tokens.css **not** copied into tip. |
| **feat-c ds** | sibling CSS pilot | **已有文档/规则 + sibling CSS pilot** | `a75f21385`: CIP/PV/creative-tools `--ds-*` with hex fallbacks; tokens sheet not on tip. |
| **design-std / `--ds-*` (HEAD)** | acceptance | **Batch19 SKIP still true on HEAD** | `rg --ds-` in `web/**/*.css` on HEAD → **0 hits**. Tokens exist under `.local/design-std-20261030` + tip `628831db9` on `design/libtv-frontend-standard`. |
| **mod-2** | sibling | **CLEAR-pending-API** (admin label) | Honesty B1–4 + `--ds-*` B6–9 tip `48ebc68be` on `mod2/r1021-22-creative-tools`. Literal string `CLEAR-pending-API` **not** found in repo greps; treat as admin classify bucket: product/CSS CLEAR on sibling, **API/merge onto acceptance tip still pending**. **Not ancestor of HEAD** — do not invent HEAD GREEN. |
| **o11 brand** | sibling shell **partial** · icon open | **partial KEEP (shell sibling) + 已有文档/规则-only (icon)** | `6c611cd99`: `web/lib/brand.ts` + shell copy → somart / 梦绘星图 / 创造你眼中的世界. HEAD has **no** those strings / no `brand.ts`. Icon candidates still 待评阅 per R-1020-39 handoffs — **not** SVG/UI favicon land. |
| **C02** | **open / suggested** | **建议薄片 · 未做 (本批只记账)** | Batch19: home recent vs 接续 dedupe (`studio-home`). **No code this batch.** (Note: non-canvas handoff 「C-02 starred skills」 is a **different** ID — do not conflate.) |
| **C03** | **open / suggested** | **建议薄片 · 未做** | thumb broken-image fallback parity — ledger only |
| **C04** | **open / suggested** | **建议薄片 · 未做** | project list sort/filter — ledger only |
| **C05** | **open / suggested** | **建议薄片 · 未做** | archive collection identity copy — ledger only |
| **C06** | **open / suggested** | **建议薄片 · 未做** | skill library clear-all filters — ledger only |

## Part B — `--ds-*` CSS pilot (Batch20 note)

**On acceptance HEAD: still SKIP** (same as Batch19 — zero `--ds-*` in `web/` CSS).

**Sibling reality changed:** feat-a / feat-c / mod-2 / trackb / design-std tips now carry `var(--ds-*, <hex>)` pilots. **CSS pilot is now possible** after admin merges design-std tokens (`design-tokens.css` + globals `@import`) **and** chooses which surface pilots to land. Batch20 **只记账** — **does not** implement product UI or copy tokens onto this tip.

## Acceptance track

Batch20 is **read-only inventory**. No Page status upgrades for canvas mega IDs. No product code. Optional evidence vitest **skipped** (tracks absent on HEAD — asserting product strings would fail or invent; ledger-only assertion adds no value beyond this file).

### Status for admin

**WAITING** — reconcile ledger complete; parallel tips have local evidence but are **not** on acceptance HEAD. Admin must decide merge order, AdminTask migration **153→158**, design-std token land, brand shell vs icon, and whether mod-2 / rag / AdminTask enter this branch.

### Suggested next (orafo管理员)

1. Renumber AdminTask migration **153 → 158** (or next free) before any merge — collision with HEAD `153_account_starred_skill_ids.sql`.
2. Pick merge order: rag-1 API → rag-2 UI; AdminTask after mig renumber; brand shell `6c611cd99` vs icon still rules-only.
3. design-std: land `web/styles/design-tokens.css` + globals import **before** treating feat-a/c/mod-2 `--ds-*` pilots as mainline GREEN.
4. Assign C02–C06 (home/skill UX) to a non-canvas thin track if desired — still open/suggested.
5. Do **not** ask o6 to fake HEAD GREEN for sibling tips.

## Notes

- 0 downgrades of prior canvas done; M-制作卡 / DD-* remain as Batch19 (open/partial/rules-only/GPU).
- Did not stage dirty `.tmp-*` / shared-tree product files / sibling branch checkouts.
- Did not touch `workbench.tsx` 图文/海报导出 or poster-* paths (mod-5).
- Page `c57ce0ae` order **5k** + AS_OF after commit.

## Commit tip

- Ledger: `6dd151809` (`docs(canvas): Batch20 acceptance ledger — …`)
- Base at Batch20 start intent: `67f7296cb` (Batch19 annotate); HEAD immediately before ledger commit: `afd3fb221`
- Local only — do not push.
