# R-1031 feat-c A24-N02 — 筛选标识对应实际生效条件

## Slice
- Ticket: A24-N02
- Branch: feat-c/honesty-empty-error-20261030
- Consumer: `#assets` asset-library active-filter chips / panel badge

## Fix
- Added `web/lib/orafo/asset-library-filter-honesty.ts`
  - `assetLibraryFilterIsActive` — from conditions only, never result emptiness
  - `assetLibraryFilterChips` — chips for every active predicate field (query/media/project/kind/adoption/order)
  - `assetLibraryPanelFilterCount` — panel badge (project/kind/adoption/order)
  - `emptyAssetLibraryFilterConditions` — clear resets conditions + indicator together
- Wired `web/components/asset-library.tsx`: chips previously omitted media/query while predicate applied them; strip now lists all active conditions. Clear uses empty defaults.

## Tests
`cd web && npx vitest run lib/orafo/asset-library-filter-honesty.test.ts` → 5 passed

## Out of slice / PARK
- Empty-state / full-coverage / count water-level / structural validation: banned; leave
- A24-N01 pending≠empty: not this ticket
- Remote search / new filters: not added
- WO-10 PARK KEEP; MIME Music2 / runCount-as-任务数 PARK KEEP
- No push / no PR