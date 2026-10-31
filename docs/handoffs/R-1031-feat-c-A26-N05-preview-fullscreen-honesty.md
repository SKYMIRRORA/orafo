# R-1031 feat-c A26-N05 — 已全屏标记服从浏览器实际目标

## Slice
- Ticket: A26-N05
- Branch: feat-c/honesty-empty-error-20261030
- Prior tip: bdbdba894 (A25-N04)

## Inventory (CLEAR)
Repo search over `web/`, `packages/`, `e2e/` (excl. generated/node_modules) found **zero** Fullscreen API consumers:
- no `requestFullscreen` / `exitFullscreen` / `fullscreenElement` / `webkitFullscreenElement` / `fullscreenchange`
- only unrelated test title wording "fullscreen script settings" in `workspace-sessions.test.ts` (scriptStudio persistence, not browser Fullscreen API)

Deps for a UI wire (existing Fullscreen API entry + marker + controlled preview target) are **absent**. Per A26 entry rules: do not manufacture a Fullscreen capability to make the ticket apply. **CLEAR-by-inventory.**

## What landed
- `web/lib/orafo/preview-fullscreen-honesty.ts`
  - `actualFullscreenElement(doc)` — standard then webkit
  - `isDesignatedTargetFullscreen(doc, target)` — marker true iff actual element === designated target
- Pure helper + vitest only. **No new fullscreen UI / button / CSS fill / expand-collapse.**

## Tests
`cd web && npx vitest run lib/orafo/preview-fullscreen-honesty.test.ts`

## Out of slice / PARK
- A25-N04 expand-collapse: leave
- CSS fill / component expand: banned
- WO-10 PARK KEEP; MIME false-map / Music2 / runCount-as-任务数 PARK KEEP
- No push / no PR