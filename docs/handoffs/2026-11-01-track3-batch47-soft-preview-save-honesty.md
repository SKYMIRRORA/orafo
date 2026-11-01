# R-1021-16 Track3 Batch47: soft-preview save honesty

## Status
Admin authorized **Batch47** from preview `65fa591f6` (Batch46 tip `d0e1f6a70` / preview cherry `f7a2872e3` already on this history). Domain: share prepare, film continuity local patch, director notification localStorage, and script-setter parse preview. Each soft outcome is success, failure, not-ready, or empty. None of those outcomes claim a hard project persist. Batch46 KEEP PARTIAL residuals stay sealed: these surfaces still do not use `detailSaveFailureToastLabel`, and `workbenchDetailSoftPreviewKeepPartial()` stays true. Local tip only. **Zero push.**

## Tip base
- Parent `65fa591f6bc93d847cfbb0b1d4e2b37ef71d4557` on `preview/bot-integrate-20261031`.
- Worktree `orafo-wt-track3-batch47`, branch `cursor/track3-batch47-soft-preview-save-honesty-ddc1`.
- `orafo-wt-trackb` / `trackb/empty-loading-fail-2026-10-30` was not moved.

## What changed
| Surface | Soft outcome | Hard persist |
| --- | --- | --- |
| Share prepare | Success notice says the public preview exists and the link is not published. Failure keeps the original “没有发布链接” fallback. No versions is empty. A version list with nothing selected is not-ready. | Version save `已保存「…」` and publish `只读分享链接已发布` stay on their own buttons. |
| Film continuity | Success status: written on this page, project not saved. Empty title and a missing scene link are empty / not-ready. Other refusals stay the existing Chinese check, or the fixed “工程没有变化” line. Button is `写入本页约束`. `onSave` is still the local `patch`. | No project.save, no `保存失败：` hard-save toast. |
| Director notifications | localStorage true → browser-only success. false → the existing page-only failure toast. In-flight permission is not-ready. A prefs object without booleans is empty. | Account-control / budget saves are untouched. |
| Script-setter preview | A preview with constraints says it was checked and the shot was not written. Zero constraints is empty. A blocked parse is not-ready. A thrown preview error keeps `scriptSetterErrorMessage` after the failure line. | Draft status `设定草稿已保存到服务器` stays. Submit / Run is still the confirm button. |

## Sealed (KEEP)
- Batch46 `workbenchDetailSoftPreviewKeepPartial()` and the ban on `detailSaveFailureToastLabel` in the four soft files.
- Home temp reference preview (`page.tsx` already says the image is a local draft until the project is created).
- Creation-version hard save, share publish/revoke, script-setter server draft status.
- Payment, G-04, Decision fake-enable, GPU/Comfy lipsync, deepseek-harness, face track, canvas-deep.

## Vitest
From `web/` with the worktree `node_modules` junction (`vitest` 5.0.4):
- `lib/orafo/soft-preview-save-honesty.test.ts`
- `lib/orafo/workbench-detail-save-honesty.test.ts`
- `lib/orafo/shown-error.test.ts`
- `lib/orafo/creation-version-save-entry.test.ts`

**4 files / 28 tests passed.** This pass did not open a logged-in canvas, so the four dialogs were not clicked in a browser.
