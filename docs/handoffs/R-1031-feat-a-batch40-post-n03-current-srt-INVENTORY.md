# R-1031 feat-a batch-40 — post-N03 residual download handoff inventory

**Branch:** `feat-a/honesty-empty-error-20261030`
**Track:** A — adjacent residual after A21-N03 CLEAR (`597a4f59a`)
**Start tip:** `597a4f59a794fbad1773282e39113d4b2f07b034` (`597a4f59a`) — Admin confirmed A21-N03 CLEAR (24 PASS)
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835` · WT `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**Asia/Singapore:** 2026-10-31 ~21:50+08
**No push. No PR.**

## Standing decisions (Admin)
- poster / conversation / workbench download **entry expansion PARK** — do **not** wire new entries this round.
- Only thin-slice if some entry **already hands downloads but bypasses** `browser-download-artifact-inventory` / transfers record with size>0.
- TransferCenter main path **KEEP**.
- Status: idle wait A22 TOP6, OR scan adjacent residual → park if none.

## Surfaces scanned

| Area | Paths | Finding |
|---|---|---|
| Inventory module | `web/lib/orafo/browser-download-artifact-inventory.ts` (+test) | KEEP — byte-backed only; persistence handed_to_browser ≠ disk |
| Journal | `web/lib/orafo/transfers.ts` record/read | KEEP — size stored/accepted only when >0 |
| TransferCenter | `web/components/transfer-center.tsx` | KEEP — list/count/project options via `inventoryBrowserDownloadArtifacts` |
| Wired film MP4 | `downloadFilmExport` | KEEP — records size=blob.size, source film |
| Wired fixed SRT | `downloadFixedFilmSubtitles` | KEEP — records size=blob.size, source subtitle |
| Asset library | `asset-library.tsx` 下载原件 | KEEP — already records; size may be undefined → inventory excludes (honest) |
| **Current SRT** | `downloadFilmSubtitles` (film-export-dialog 下载当前字幕SRT + workbench FilmTimeline 下载字幕) | **BYPASS** — already createObjectURL+click handoff; **no** `recordDownloadHandoff` (sibling Fixed path journals) |
| Parked unwired | `poster-export.ts`, `node-conversation-export.ts`, campaign/director/workbench JSON, canvas share/batch, local-utility, product-visual, director-console | PARK — entry expansion forbidden this round |

## Gap (actionable, already-wired)
`downloadFilmSubtitles` already triggers browser download handoff but skips transfers journal → never enters byte-backed inventory. Not poster/conversation/workbench *new entry* expansion — film-export residual beside already-CLEAR Fixed SRT path.

## Slice
1. Require `workspaceId`+`userId` on `downloadFilmSubtitles`; optional injectable `http`.
2. After verified cue-count handoff, `recordDownloadHandoff` with delivery blob size, source `subtitle`, name `字幕.srt`.
3. Pass scope from film-export-dialog + workbench callers (session already present).
4. Vitest: journal on success; no journal on cue mismatch.

## Out of scope / parked
- poster / conversation / workbench / campaign / director / canvas blob entry expansion
- tip-disclosure download topic
- A22 TOP6 (idle wait)
- Forbidden: G-04, payments, GPU/Comfy, deepseek-harness, o6 canvas conflict, push/PR
