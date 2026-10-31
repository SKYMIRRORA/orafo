# R-1031 feat-c A24-N04 — 全选状态对应既定可选域

## Slice
- Ticket: A24-N04
- Branch: feat-c/honesty-empty-error-20261030
- Consumer: asset-organization `#assets` organization files select-all checkbox (current page visible domain)

## Fix
- Added `web/lib/orafo/select-all-honesty.ts`
  - `selectAllControlState(selectableKeys, selected)` → `none | unchecked | indeterminate | checked`
  - zero selectable → `none` (never established/checked)
  - selection outside the domain ignored for control state
- Wired `web/components/asset-organization-files.tsx`: checked/indeterminate derive from helper over current-page visible ids; deselect filter uses the same page id set. No change to writable/batchLimit/selectable rules or cross-page scope.

## Tests
`cd web && npx vitest run lib/orafo/select-all-honesty.test.ts` → 5 passed

## Out of slice / PARK
- Permission / selectable rules: unchanged
- Cross-page scope / hidden selection behavior beyond control honesty: unchanged
- Batch actions: not executed
- WO-10 PARK KEEP; MIME Music2 / runCount-as-任务数 PARK KEEP
- No push / no PR