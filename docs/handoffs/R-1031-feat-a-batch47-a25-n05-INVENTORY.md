# R-1031 feat-a batch-47 — A25-N05 分页方向服从明确合同 INVENTORY

**Branch:** `feat-a/honesty-empty-error-20261030`
**Track:** **A25-N05** only — 分页方向服从明确导航合同
**Start tip:** `5e8c11999067f13f6312e7b5c2c307dc0e7b6405` (`5e8c11999`) — batch-46 A25-N01 CLEAR stamp
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835` · WT `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**Asia/Singapore:** 2026-10-31 ~23:23+08
**No push. No PR.**

## Goal
请求已完成且其他原前提满足时，上一页／下一页（及 cursor before/after）的可用态与合同明确提供的方向布尔量／游标一致；不得仅凭页码、条数、空页或总数静默推断或反转方向。Align with A23-N01 `listRunsPage` / runtime pagination honesty knife.

## Surfaces scanned

| Area | Paths | Finding |
|---|---|---|
| **listRunsPage / listRuns** | `runtime.ts` | **GAP** — OpenAPI `RuntimeRunList` only contracts forward `nextCursor` (may be present on an empty filtered page). Return type exposes `nextCursor?` only; no explicit `hasNext`. Callers could invent reverse (`prev`/`before`/`after`) or invent "has more" from `runs.length === limit` / non-empty. A23-N01 already gates missing `runs`; direction honesty still open. |
| runtime-pagination tests | `runtime-pagination.test.ts` | KEEP coverage for cursor progress / budget; no direction-contract assertions yet. |
| Message pagination | `messages.ts` / messages-pagination | KEEP — `nextCursor` + truncated echo contract; forward-only; not inventing reverse. |
| Knowledge continue | `knowledge-source-pages.ts` | KEEP — `knowledgeSourcesContinueAvailable` requires `hasMore && nextCursor` (explicit). |
| Node / PA older turns | `node-conversation-history.ts`, `personal-agent-runtime.ts` | KEEP — separate `nextCursor` (list) vs `olderCursor` (loadOlder); named fields, not silent invert. |
| Creative-team coverage | `creative-team-center.ts` | KEEP — schema has explicit `hasMore` boolean. |
| Asset organization local pages | `asset-organization-files.tsx` | soft PARK — client offset paging disables via `currentPage === 0` / `pageCount`; no server direction flags. Helper reusable; not wired this bat (would invent from totals). |
| Help-center article prev/next | `help-center.tsx` | KEEP — availability from neighbor article presence in ordered list (not cursor pagination). |
| UI shadcn Pagination | `components/ui/pagination.tsx` | KEEP — presentational; no direction contract. |
| Download expansion | prior | **PARK KEEP** |
| listProjectRows `??[]` / prior soft | A23 soft | **PARK** stay |

## Gap (actionable honesty thin slice)
No shared helper classifies whether a **named** pagination direction (`next` / `prev` / `before` / `after`) is contractually available. Runtime run list only offers forward `nextCursor`; empty page + nextCursor must still allow next; missing nextCursor must not invent next from row count; reverse directions must stay unavailable (do not invent/invert).

## Slice
1. Pure helper `web/lib/orafo/pagination-direction-contract.ts` — `paginationDirectionAvailable` / `runListDirectionContract`.
2. Wire `listRunsPage` to publish explicit `hasNext` from `nextCursor` only; `listRuns` continues only when helper says `next` available.
3. Vitest for helper + extend runtime-pagination.

## Out of scope / parked
- Download poster / conversation / workbench expansion — **PARK KEEP**
- Asset-organization offset invent-from-pageIndex — soft PARK (helper not wired there)
- Changing OpenAPI cursor shape / read scope / selection domain
- G-04/Decision, payments, GPU, deepseek-harness, o6 canvas, push/PR
- Do **not** start A26-N02, A26-N04, or A27
