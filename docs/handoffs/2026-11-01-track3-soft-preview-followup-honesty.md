# R-1021-16 Track3: soft-preview follow-up honesty

## Status
CLEAR-slice. This is the layer after Batch47 save labels: what the page may still claim once a soft preview is loading, on screen, cancelled, stale, empty, or in error. Local tip only. **Zero push.**

## Tip base
- Parent `00012397bdf21b870c58a8e61f146c234b8402bd` on `preview/bot-integrate-20261031` (A37-N01..N05 + Batch19/32/33/47). Batch47 substance is already on this history as cherry `7ca116710`. Source commit `f55007eee` was not re-applied.
- Worktree `C:\Users\qianye\Documents\ChatGPT\orafo-wt-sp-follow`, branch `cursor/soft-preview-followup-honesty-5845`.
- The main workspace on `cursor/knowledge-list-empty-fail-honesty-4ccb` was not checked out and its dirty files were not touched.
- Settings/prefs, API empty-fail, and PG tip merge paths were not edited. Director notification prefs stay on the Batch47 save labels.

## What changed
| Surface | Follow-up | Left on the Batch47 / existing channel |
| --- | --- | --- |
| Share prepare | A version list is loading, then load-error, empty, or ready. The Batch47 empty sentence appears only after a finished read with zero rows. Not-ready appears only when that ready list has no selection; a failed detail read does not use it. Success stays visible only while an unpublished `prepared` preview still points at a listed version and the list read did not fail. Switching tabs no longer drops that sentence while the preview is still current. Changing mode, days, or assets, choosing another version, or a reload that drops the prepared version retires success to stale (or clears it when the new list is empty). A failed reload clears the success sentence and shows the load-error line. An unpublished preview has `取消这次预览`. | Publish `只读分享链接已发布，可在下方撤回。` and version save `已保存「…」` are not rewritten. Prepare failure, not-ready, and empty still use the Batch47 labels. |
| Film continuity | A dirty cancel with no prior page write says the edit was not written to the page. A dirty cancel while the page still matches the last page write says that page write remains. A dirty cancel after the page has moved is stale. A clean cancel leaves the note. After a page write, a later page value that is neither the written key nor the pre-apply baseline retires the success note to stale. A rejected write keeps the outside note only when the last page write still matches (`errorKept`); otherwise the outside note clears and the dialog keeps the specific check. | Success is still `约束已写入本页，工程尚未保存。` `onSave` is still the local `patch`. The button stays `写入本页约束`. The field label `脸与眼睛` was not changed. |
| Script-setter preview | A parse in flight shows loading and blocks confirm as loading, including over a previous success. A preview whose input no longer matches the form is stale in the result area and on the confirm gap. A failed reparse of the same attempt clears the preview before the Batch47 failure line. Closing the panel clears the preview before the parent close. | Empty and success still use the Batch47 labels. Server draft status `设定草稿已保存到服务器` stays. The catalog waiting screen was not changed. |
| Director notifications | No follow-up wiring. | Batch47 browser-local success / failure / not-ready / empty stay. |

## Sealed (KEEP)
- Batch46 `workbenchDetailSoftPreviewKeepPartial()` stays true. Share, film, script-setter, and director still do not use `detailSaveFailureToastLabel`.
- Batch47 save labels and the four save outcomes were not replaced.
- Home temp preview, creation-version hard save, share publish/revoke, and the script-setter server draft status stay on their own channels.
- TOP6 was not implemented. Payment, G-04, Decision fake-enable, GPU/Comfy lipsync, deepseek-harness, face track, and canvas-deep were not edited. WO-10, bot↔bot, and goals#18 stay parked.

## Vitest
From `web/` with vitest 5.0.4, one run:

- `lib/orafo/soft-preview-followup-honesty.test.ts`
- `lib/orafo/soft-preview-save-honesty.test.ts`
- `lib/orafo/workbench-detail-save-honesty.test.ts`
- `lib/orafo/independent-radio-groups.test.ts`
- `lib/orafo/label-for-unique-per-instance.test.ts`
- `lib/orafo/conversation-keep-residual-honesty.test.ts`
- `lib/orafo/creation-process-render.test.ts`

**7 files / 47 tests passed.** This pass did not open a logged-in canvas, so the share panel, film dialog, and script-setter preview were not clicked in a browser.
