# R-1031 Track B A24-N03 — sort label ↔ text order

## Ticket
A24-N03 — 排序标识对应实际文本顺序（既有只读排序；独立于 A22 value-kind / A23 number-format）

## Verdict
**CLEAR-by-inventory** (docs-only; no product code change)

## Tip
Local tip on `trackb/empty-loading-fail-2026-10-30` (base `33d0ea747`); resolve with `git rev-parse HEAD` after this handoff commit.

## Consumer chosen (ONE)
**资产整理 · 原件列表** — `web/components/asset-organization-files.tsx`  
Read-only local text sort with explicit direction (sort chips/select), clear comparator, distinguishable name samples. Preferred over inventing a new sort or touching time/size surfaces.

### Established contract (pre-existing; unchanged)
| Active value (`sort`) | UI label (select option) | Comparator |
| --- | --- | --- |
| `original` | 原件顺序 | no re-sort (registration / input order) |
| `name-asc` | 名称正序 | `(displayName \|\| name).localeCompare(..., 'zh-CN', { numeric: true }) \|\| id.localeCompare(id)` ascending |
| `name-desc` | 名称倒序 | same key, negated (`-order`) |

Primary row title uses the same key (`metadata?.displayName || name`). Select is controlled by `value={sort}` — the active option **is** the activity indicator (no separate chip that can drift).

### Evidence: no label↔order leak
1. Source lines 27–30 apply the comparator only when `sort !== 'original'`; direction branch is exactly `sort === 'name-desc' ? -order : order` (so `name-asc` stays ascending).
2. Option values/labels (line 47) map 1:1 to those branches; no second status string claims a different sort.
3. Spot-check with distinguishable zh samples under the same comparator (Node, zh-CN numeric):  
   - asc → `橙子,苹果,苹果2,香蕉`  
   - desc → `香蕉,苹果2,苹果,橙子`  
   Labels 正序/倒序 match these directions. Tie-break by `id` unchanged (ban: 不改变比较／并列规则).
4. e2e `e2e/asset-management-list.spec.ts` already selects `name-desc` and expects tip row `原件2101.txt` under numeric names — direction applied, not merely labeled.

## Neighbor inventory (not modified)
| Surface | Text sort? | Label ↔ comparator | Note |
| --- | --- | --- | --- |
| `asset-library` + `selectCatalogEntries` | `order=name` → `title.localeCompare(..., "zh-CN")` | select + active chip both say「名称排序」; ascending only | already covered by `asset-catalog.test.ts` name case |
| `page.tsx` 项目排序 | `projectSort=name` → `displayTitle(...).localeCompare(..., 'zh-CN')` | option「名称」; list uses that comparator | resume banner intentionally re-picks by `updatedAt` (“继续上次创作”), not claiming name-first |
| `storage-space` 「名称排序」 | server `ORDER BY a.name COLLATE "C" ASC` | label does not claim zh linguistic / 倒序 | **PARK KEEP** with A23-N02 storage/duration residual — not touched |
| `generation-history` 时间正序/倒序 | time groups | out of ticket (时间语义 ban) | left alone |
| platform-console | no user text-sort chip for ordinary name order | N/A | A21–A23 slices stay put |

No suitable consumer showed active text-sort label/direction disagreeing with its comparator, and no label claimed a name sort that was not applied. Comparator rules are already explicit — not BLOCKED.

## Scope done
- Inventory + evidence only.
- Handoff file.
- No product / test source edits (would be fake-complete without a leak).

## Not done / PARK
- **A23-N02 residual PARK KEEP:** `formatCreativeAssetDuration` tiny-positive → `"0.00 秒"`; `formatStorage` / media size small-positive rounding — untouched.
- No new sort modes, no comparator/tie changes, no numeric-format / time-semantic / late-response work.
- payment / G-04 / Decision / GPU / harness / face untouched.
- No push / PR.

## Files
- this handoff only

## Vitest
Neighbor (existing name-order coverage; not new):
```
cd web && npx vitest run lib/orafo/asset-catalog.test.ts
```
**8 passed** (includes `order: "name"` stable title order case).

No new A24-N03 test file (CLEAR; no leak to lock beyond inventory).

## AC one-liner
既有原件文本排序（名称正序／倒序／原件顺序）活动项与既有 zh-CN numeric comparator 实际顺序一致；盘点无标识漂移，故 CLEAR-by-inventory。

## Bans respected
No new sort ability; no comparator/tie change; no number-format / time / late-packet; A23-N02 storage/duration residual PARK KEEP; no payment/G-04/Decision/GPU/harness/face; no push/PR; local commit only.
