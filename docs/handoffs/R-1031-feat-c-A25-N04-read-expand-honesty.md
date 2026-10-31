# R-1031 feat-c A25-N04 — 阅读开合状态对应正文显隐

## Slice
- Ticket: A25-N04
- Branch: feat-c/honesty-empty-error-20261030
- Consumer: knowledge-library `#knowledge` brief preview `<details>`

## Fix
- Added `web/lib/orafo/read-expand-honesty.ts`
  - `readExpandPresentation(expanded, copy)` — one source for stateCopy / ariaExpanded / panelExpanded
- Wired `web/components/knowledge-library.tsx` knowledge-brief-preview:
  - summary copy was always「查看完整创作要求」even when open
  - now collapsed →「查看完整创作要求」, expanded →「收起创作要求」
  - `aria-expanded` on summary + `open` on details both follow the same boolean
- Did NOT touch brief body completeness / excerpt-vs-full / content selection

## Tests
`cd web && npx vitest run lib/orafo/read-expand-honesty.test.ts` → 4 passed

## Out of slice / PARK
- Filter/sort/select-all/picker/confirm: banned; leave
- Body completeness / A23 excerpt tickets: not this ticket
- WO-10 PARK KEEP; MIME Music2 / runCount-as-任务数 PARK KEEP
- No push / no PR
