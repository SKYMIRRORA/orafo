# R-1031 feat-a batch-40 — post-N03 current-SRT download handoff honesty CLEAR

**Branch:** `feat-a/honesty-empty-error-20261030`
**Track:** A — adjacent residual after A21-N03
**Start tip:** `597a4f59a794fbad1773282e39113d4b2f07b034` (`597a4f59a`)
**Result tip:** `6c6e74dbfc2610d8921c0d970f85bc36f59f18b0` (`6c6e74dbf`)
**Inventory:** docs/handoffs/R-1031-feat-a-batch40-post-n03-current-srt-INVENTORY.md
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835` · WT `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**Asia/Singapore:** 2026-10-31 ~21:50+08
**Outcome:** **CLEAR** (thin slice landed)
**No push. No PR.**

## Summary
Inventory scan after A21-N03 found one already-wired bypass: `downloadFilmSubtitles` (下载当前字幕SRT / timeline 下载字幕) already handed files to the browser via createObjectURL+click but never called `recordDownloadHandoff`, so TransferCenter's byte-backed inventory could not see those handoffs. Sibling `downloadFixedFilmSubtitles` already journaled. Thin slice journals the current-SRT path with delivery size>0; TransferCenter path untouched (KEEP). Poster/conversation/workbench entry expansion remains PARK.

### Fixed / landed
1. `film-export.ts` `downloadFilmSubtitles` — requires workspace/user scope; records subtitle handoff after verified delivery.
2. Callers — `film-export-dialog.tsx`, `workbench.tsx` pass session scope.
3. Tests — success journals size>0; cue mismatch does not journal / does not click.

## Files
- web/lib/orafo/film-export.ts
- web/lib/orafo/film-render.test.ts
- web/components/timeline/film-export-dialog.tsx
- web/components/workbench.tsx
- docs/handoffs/R-1031-feat-a-batch40-post-n03-current-srt-INVENTORY.md
- docs/handoffs/R-1031-feat-a-batch40-post-n03-current-srt-CLEAR.md

## Vitest
```
cd web; npx vitest run lib/orafo/film-render.test.ts lib/orafo/browser-download-artifact-inventory.test.ts lib/orafo/transfers.test.ts
```
**42 passed / 0 failed** (prior 24 inventory+transfers + prior 16 film-render + 2 new current-SRT journal tests).

## KEEP / parked
- TransferCenter + browser-download-artifact-inventory — KEEP
- poster / conversation / workbench / campaign / director / canvas unwired blob downloads — PARK (no new entries)
- Idle wait A22 TOP6
- Forbidden zones unchanged

## Blockers
None for this residual. Further source expansion needs admin un-PARK.

<details>
<summary>tip SHA</summary>

6c6e74dbfc2610d8921c0d970f85bc36f59f18b0

</details>
