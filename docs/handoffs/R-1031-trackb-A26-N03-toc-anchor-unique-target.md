# R-1031 Track B A26-N03 — TOC anchor unique target

## Ticket
A26-N03 — 目录锚点绑定唯一实有目标：既有目录项按原定位机制解析到其关联的已渲染标题及唯一目标 ID；缺失、串绑或重复目标 ID 不被当作准确可定位。

## Verdict
**THIN_SLICE**

## Tip
Local tip on `trackb/empty-loading-fail-2026-10-30` (base `b12ed782f`); resolve with `git rev-parse HEAD` after this handoff commit.

## Consumer chosen (ONE)
**Help center article TOC（本文目录）** — `web/components/help-center.tsx`  
Same outline bind helper also wired into sibling **MarkdownViewer** outline (`web/components/markdown-viewer.tsx`) because it shares `extractMarkdownHeadings` / jump-by-id. No new TOC/route/hash contract.

### Evidence leak (pre-edit)
1. TOC `followHeading` / MarkdownViewer `jump` used `document`/`ownerDocument.getElementById(id)` (first match only) then `contains` — **duplicate rendered ids** could 串绑 to the first hit and still `setActiveHeading` / `aria-current="location"` as if accurately locatable.
2. Help `scrollReader` fallback `active?.id ?? headings[0]?.id` marked the first outline item current **without** verifying a unique in-reader target — missing id still looked like 可定位.
3. Direct-entry restore used `headings.find` by **text** then `getElementById` — ambiguous same-title sections could bind the first id and claim location (title 重名 itself is not a defect; claiming unique locate from an ambiguous text match is).

### Thin slice
- Pure bind: `bindOutlineAnchorId` + DOM `queryUniqueOutlineTarget` in `web/lib/orafo/markdown.ts` — only **exactly one** rendered id under the reader counts as locatable; missing / ambiguous → refuse.
- Wire help-center TOC jump, scroll active/fallback, and direct-entry restore through unique-target query; MarkdownViewer `jump` same.
- Vitest: missing / duplicate / uniquified extract ids / DOM mock refuse.

## Scope done
- Honesty bind helper + TOC consumers above.
- Vitest in `markdown.test.ts`.
- Handoff.

## Not done / PARK
- **A23-N02 residual PARK KEEP:** `formatCreativeAssetDuration` tiny-positive / `formatStorage` small-positive — untouched.
- Did **not** start A27-N03 (字符改写不仍称逐字原样).
- No new body/TOC/route capability; app hash contract unchanged; no excerpt→full-text demand.
- ≠ A25 open-mode / A23 body-range.
- payment / G-04 / Decision / GPU / harness / face untouched.
- No push / PR.

## Files
- `web/lib/orafo/markdown.ts`
- `web/lib/orafo/markdown.test.ts`
- `web/components/help-center.tsx`
- `web/components/markdown-viewer.tsx`
- this handoff

## Vitest
```
cd web && npx vitest run lib/orafo/markdown.test.ts
```
**28 passed** (1 file; prior suite + 3 unique-target bind cases).

## AC one-liner
Help/Markdown 本文目录项仅在读者根下存在唯一已渲染标题 id 时才跳转并标 `aria-current`；缺失或重复目标 id 不当作准确可定位。

## Bans respected
No new TOC/body/route; no hash contract change; no excerpt→full; ≠ A25 open-mode / A23 body-range; duration/storage PARK KEEP; no payment/G-04/Decision/GPU/harness/face; A27-N03 not started; no push/PR; local commit only.
