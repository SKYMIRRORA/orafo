# R-1031 Track B A28-N04 — 关闭按钮的计算后读屏名忠于关闭动作

## Ticket
A28-N04 — 关闭按钮的计算后读屏名忠于关闭动作（after A28-N03 tip `2ffaa908ffdbc08f465d1e5ced4a60945991c20f`）

## Verdict
**THIN_SLICE**

## Tip
Local tip on `trackb/empty-loading-fail-2026-10-30` (base `2ffaa908ffdbc08f465d1e5ced4a60945991c20f`); resolve with `git rev-parse HEAD` after this handoff commit.

## Consumer chosen (ONE)
**Personal control dialog dismiss control** — `web/components/personal-controls.tsx` (`PersonalControlDialog` footer button with `onClick={close}`).

`close` only bumps lifetime epoch, clears busy, and calls `onClose()`. It does **not** save preferences, redeem, or delete. Preference writes stay on separate controls (`save(...)` /「保存水印文字」/ plugin checkboxes).

### Leak fixed
Dismiss button accessible name was visible text **「完成」** (no `aria-label`). Computed name claimed completion while the handler only closed the local dialog — including when watermark draft text was still unsaved. Thin slice: set `aria-label="关闭"` and visible text **「关闭」** so computed name is honest close. No new actions; handler unchanged.

## Neighbor inventory (not modified)
| Surface | Name↔action? | Note |
| --- | --- | --- |
| `ui/dialog.tsx` / `ui/sheet.tsx` default Primitive.Close | Honest `sr-only` **Close** | Left alone |
| Help / CTD / node-relations / director / etc. X closes | Already `aria-label` 关闭… | Left alone |
| `asset-reuse.tsx` receipt primary `onOpenChange(false)` **「完成」** | Post-success dismiss labeled Done | Same Done-as-close class after completed reuse. **PARK residual** |
| `project-archive-import.tsx` receipt `onClose` **「完成」** | Post-success dismiss | Same pattern. **PARK residual** |
| Missing-label icon closes | Out of ticket (ban: don't generalize missing labels) | Not entered |

## Scope done
- Personal-control dismiss name → honest 关闭 (aria-label + text).
- Vitest pin of computed accessible name + source pin of close-only pairing.
- Handoff file.
- Local commit only.

## Not done / PARK
- asset-reuse / project-archive-import receipt **「完成」** dismiss — PARK residual (post-success Done-to-dismiss; out of chosen consumer).
- A23-N02 duration/storage false-zero **PARK KEEP** — untouched.
- Did **not** change nav, read open/close, pagination, task cancel, create-send; no new actions; no missing-label sweep.
- payment / G-04 / Decision / GPU / harness / face / creation-shares / workspace-activity / feat-a CIP / o6 canvas-shell / mod-2 emotion WT untouched.
- No push / PR.

## Files
- `web/components/personal-controls.tsx`
- `web/lib/orafo/personal-control-close-a11y.test.ts`
- this handoff

## Vitest
```
cd web && npx vitest run lib/orafo/personal-control-close-a11y.test.ts
```
**2 passed** (1 file; computed name 关闭 + source pin close-only pairing).

## AC one-liner
对实际仅关闭局部界面的既有按钮，计算后的 accessible name 不得把动作陈述为保存、删除或其他未发生的操作 → PersonalControlDialog 关闭钮由「完成」改为诚实「关闭」→ THIN_SLICE。

## Bans respected
No nav / read open-close / pagination / task-cancel / create-send; no new actions; no missing-label generalization; duration/storage PARK KEEP; no payment/G-04/Decision/GPU/harness/face; no creation-shares/workspace-activity; no feat-a CIP / o6 canvas-shell / mod-2 emotion WT; no push/PR; local commit only; staged own A28-N04 files only.
