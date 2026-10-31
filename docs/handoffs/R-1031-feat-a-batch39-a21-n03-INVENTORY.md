# R-1031 feat-a batch-39 — A21-N03 本浏览器产物清单与下载交接 INVENTORY

**Branch:** `feat-a/honesty-empty-error-20261030`
**Track:** **A21-N03** — this-browser artifact inventory + download handoff honesty
**Start tip:** `e4be9365cfc7c404d858d97bfdd970a222a1d3b9` (`e4be9365c`) — batch-38 PARK residual
**Prior CLEAR:** A18 WO-08 tip `7d0c54358` (dual-mode home)
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835` · WT `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**No push. No PR.**

## Surfaces scanned

| Area | Paths | Role |
|---|---|---|
| Download handoff journal | `web/lib/orafo/transfers.ts` (`DownloadHandoff`, `recordDownloadHandoff`, `readDownloadHandoffs`, `transferListEmptyCopy`, `transferDownloadProjectOptions`) | localStorage journal `orafo:download-handoffs:v1`; state locked to `handed_to_browser` |
| Transfer UI | `web/components/transfer-center.tsx` (`DownloadTransferRow`, downloads pane) | lists handoffs; copy "已交给浏览器" / "不提供重下"; empty copy denies disk save |
| Wired record sites | `film-export.ts` (film + subtitle, `blob.size`); `asset-library.tsx` (`item.fileSize` may be undefined) | only these three sources journal |
| Unwired downloads | `poster-export.ts`, `node-conversation-export.ts`, campaign/director/workbench/canvas blob downloads | createObjectURL + click; **not** journaled (out of N03 thin slice unless admin expands sources) |
| Prior W07–W09/W18 | page-design-audit + transfers tests | project filter retain, empty copy, download project options already CLEAR |
| Tip disclosure | `tip-disclosure.ts` | no download-handoff topic yet (scope details in transfer-center suffice for thin slice) |

## Honesty checklist

| Criterion | Finding at start tip | Decision |
|---|---|---|
| List/summary only with actual bytes (有字节才摘要) | `record` stores `size >= 0` (incl. **0**); `read` accepts `size >= 0` or undefined; UI lists **all** handoffs incl. missing/zero size; heading counts them; `transferBytes(0)` → "0 B" | **GAP** — inventory/list can claim zero-byte or unproven items |
| `handed_to_browser` ≠ disk saved | State enum only `handed_to_browser`; row + empty copy say 已交给浏览器 / 不确认落盘 / 不提供重下; tests reject invented `saved` state | **KEEP** — already honest; reinforce via inventory persistence label |
| empty ≠ error ≠ loading | Downloads are sync localStorage (no upload-style loading/error flash); uploads already split loading/error/empty | **KEEP** for downloads pane |
| Fake "已保存" | No download UI copy claims 已保存/下载完成 for handoffs | **KEEP** |
| 401 ≠ 403 | N/A for local handoff journal (no auth transport on downloads pane) | n/a |
| Forbidden zones | No G-04 / payments / GPU / harness / o6 canvas conflict | untouched |

## Gaps (actionable)

1. **Zero / missing size still inventoriable** — journal + list treat size 0 and size-less rows as first-class download deliveries; heading `${count} 条记录` summarizes them without byte proof.
2. **No dedicated browser-artifact inventory helper** — TransferCenter filters raw `readDownloadHandoffs` only by project/query; nothing enforces 有字节才摘要 before claim.
3. **Residual (park, not this knife):** unwired poster / conversation / workbench blob downloads do not enter the handoff journal — product question if N03 must expand sources.

## Slice (smallest honest)

1. New `web/lib/orafo/browser-download-artifact-inventory.ts` (+ vitest):
   - `downloadHandoffHasActualBytes` — safe integer **size > 0**
   - `inventoryBrowserDownloadArtifacts` — filters to byte-backed only; `totalBytes`; `empty`; never emits disk_saved
   - `downloadHandoffPersistenceLabel` / note — always handed_to_browser ≠ disk
2. Tighten `transfers.ts` record/read: store/accept size only when **> 0** (reject 0).
3. Wire TransferCenter downloads list + project options + count through inventory (byte-backed only).
4. Extend `transfers.test.ts` for size-0 rejection; inventory module tests cover empty/summary/persistence.

## Out of scope / parked

- Expanding journal sources to poster/conversation/workbench (product: 是否补记未接入入口?).
- tip-disclosure topic for download (scope `<details>` already covers).
- Standing PARK / batches 17–38 KEEP.
- Forbidden: G-04, payments, GPU/Comfy, deepseek-harness, o6 canvas conflict, push/PR.
