# R-1031 feat-c A27-N02 — 文件像素尺寸不由页面布局尺寸冒名

## Slice
- Ticket: A27-N02
- Branch: feat-c/honesty-empty-error-20261030
- Prior tip: 8941a97f2 (A26-N06)

## Inventory
- `web/components/canvas/workspace-assets.tsx` preferred `dimensions[id]` from `naturalWidth`/`naturalHeight` over recorded `asset.width`/`height`, then labeled the pair as bare `像素` in rail meta and dialog description.
- Layout/`clientWidth` was not wired into that size field (scale anti-pattern partly absent), but `naturalWidth` alone is not encoded file size by default — ticket requires distinguishing recorded / orientation-corrected natural / layout display.
- Asset-library “画面尺寸” from recorded attrs is a weaker claim; left alone (not the bare file-pixel wording).

## What landed
- `web/lib/orafo/file-pixel-size-honesty.ts`
  - `classifyPixelSizeSource` — recorded > natural > layout > none
  - `honestPixelSizeClaim` — recorded → `登记像素` + `claimsFilePixels`; natural-only → `预览固有` (not file pixels); layout-only → `none`
  - `mayClaimFilePixels` — true only for recorded file attributes
- Thin wire in `workspace-assets.tsx`: `assetPixelClaim` prefers recorded attrs; rail `size`/`sizeLabel` and dialog `descriptionSuffix` from the claim (no bare `像素` for natural; layout never backs the claim).
- No media probing, transcoding, new size fields, or layout changes.

## Tests
`cd web && npx vitest run lib/orafo/file-pixel-size-honesty.test.ts` → 10 passed

## Out of slice / PARK
- WO-10 PARK KEEP; MIME false-map / Music2 / runCount / A26 fullscreen+mute helpers PARK KEEP
- Number-format / summary-unit / fullscreen tickets: out of slice
- No push / no PR