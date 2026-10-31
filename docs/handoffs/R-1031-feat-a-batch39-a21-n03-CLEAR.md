# R-1031 feat-a batch-39 — A21-N03 本浏览器产物清单与下载交接 CLEAR

**Branch:** `feat-a/honesty-empty-error-20261030`
**Track:** **A21-N03** — this-browser artifact inventory + download handoff honesty
**Start tip:** `e4be9365cfc7c404d858d97bfdd970a222a1d3b9` (`e4be9365c`)
**Result tip:** `97f422d1392e9e2f340c8ed036f2f3eb628b94d2` (`97f422d13`)
**Inventory:** docs/handoffs/R-1031-feat-a-batch39-a21-n03-INVENTORY.md
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835` · WT `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**Outcome:** **CLEAR** (thin slice landed)
**No push. No PR.**

## Summary
Download handoff journal + TransferCenter downloads pane could list/summarize size-less and size-0 rows as first-class deliveries (`transferBytes(0)` → "0 B"; heading counted them). A21-N03 adds a byte-backed browser-artifact inventory, tightens record/read to store/accept size only when **> 0**, and wires the downloads list/count/project options through that inventory. Persistence remains `handed_to_browser` only — never claims disk save.

### Fixed / landed
1. **`browser-download-artifact-inventory.ts`** — `downloadHandoffHasActualBytes`, `inventoryBrowserDownloadArtifacts`, persistence label/note/claimsDiskSaved=false, `summarizeBrowserDownloadArtifactInventory` (null when empty).
2. **`transfers.ts`** — record/read size gate `> 0` (was `>= 0`).
3. **`transfer-center.tsx`** — downloads pane uses inventory for list/count/filter options; row shows bytes only when size>0; persistence title note.
4. **Tests** — inventory module + transfers size-0 / zero-byte display honesty.

## Files
- web/lib/orafo/browser-download-artifact-inventory.ts
- web/lib/orafo/browser-download-artifact-inventory.test.ts
- web/lib/orafo/transfers.ts
- web/lib/orafo/transfers.test.ts
- web/components/transfer-center.tsx
- docs/handoffs/R-1031-feat-a-batch39-a21-n03-INVENTORY.md
- docs/handoffs/R-1031-feat-a-batch39-a21-n03-CLEAR.md

## Vitest
```
cd web; npx vitest run lib/orafo/browser-download-artifact-inventory.test.ts lib/orafo/transfers.test.ts
```
**24 passed / 0 failed** (5 inventory + 19 transfers).

Adjacent: `lib/orafo/film-render.test.ts` — **16 passed** (no regression).

## KEEP / parked
- Unwired blob downloads (poster-export, node-conversation-export, campaign/director/workbench/canvas) still do not journal — product question for orafo管理员: 是否把未接入入口补记进本浏览器下载交接？
- tip-disclosure download topic not added (transfer-scope details already cover).
- Batches 17–38 KEEP; Standing PARK; forbidden (G-04, payments, GPU, deepseek-harness, o6 canvas conflict).

## Blockers
None for A21-N03 thin slice. Residual source-expansion is product PARK (question above), not a Track A knife without admin call.

<details>
<summary>tip SHA</summary>

97f422d1392e9e2f340c8ed036f2f3eb628b94d2

</details>
