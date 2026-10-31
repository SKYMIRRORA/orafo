# R-1031 Track B A28-N06 — 已声明模态的界面不让 Tab 落入背景

## Ticket
A28-N06 — 已声明模态的界面不让 Tab／Shift+Tab 跨越内部首尾后落入背景（after A28-N04 tip `e7b0af1f37296cebe8948ae9bead344fe0df0b19`）

## Verdict
**THIN_SLICE**

## Tip
Local tip on `trackb/empty-loading-fail-2026-10-30` (base `e7b0af1f37296cebe8948ae9bead344fe0df0b19`); resolve with `git rev-parse HEAD` after this handoff commit.

## Consumer chosen (ONE)
**Canvas node finder** — `web/components/canvas/canvas-finder.tsx` (`role="dialog" aria-modal="true"` over workbench canvas).

### Leak proven
Declared modal with internal focusables (search input, optional「查找更多」, backdrop close) and focusable canvas/chrome behind it. No Tab wrap; search input `stopPropagation` would also block a bubble-phase trap. Tab from last / Shift+Tab from first escaped into background. Attribute alone was not enough.

### Thin slice
- Pure helper `wrapModalTab` / `listModalFocusables` (`web/lib/orafo/modal-tab-trap.ts`) — Tab edge wrap only.
- Finder root `onKeyDownCapture` calls wrap so trap runs before input stopPropagation.
- **Unchanged:** Escape, backdrop click close, open/close, focus-return, arrows/Enter list nav. No new dialog.

## Neighbor inventory (not modified)
| Surface | Tab trap? | Note |
| --- | --- | --- |
| Radix `ui/dialog` / alert-dialog / sheet / drawer | YES (`FocusScope` loop+trapped) | CLEAR — left alone |
| `script-setter.tsx` (waiting + main) | YES (existing keydown Tab wrap) | CLEAR — left alone |
| `node-relations.tsx` | N/A (`aria-modal="false"`) | Not a declared modal contract |
| `poster-editor.tsx` aria-modal | LEAK residual | PARK — out of chosen consumer |
| `model-management.tsx` missing/keys dialogs | LEAK residual | PARK — out of chosen consumer |
| `community-entry.tsx` login overlay | LEAK residual | PARK — out of chosen consumer |

## Scope done
- CanvasFinder Tab／Shift+Tab wrap within modal.
- Bidirectional focus-trail vitest + source pin (trap wired, not attribute-only).
- Handoff file.
- Local commit only.

## Not done / PARK
- poster-editor / model-management / community-login Tab leak — **PARK residual**.
- A23-N02 duration/storage false-zero **PARK KEEP** — untouched.
- Did **not** add dialogs; did **not** change Escape / outside-click / focus-return; no sitewide a11y rewrite.
- payment / G-04 / Decision / GPU / harness / face / creation-shares / workspace-activity / feat-a CIP / o6 canvas-shell / mod-2 emotion WT untouched.
- No push / PR.

## Files
- `web/lib/orafo/modal-tab-trap.ts`
- `web/lib/orafo/modal-tab-trap.test.ts`
- `web/components/canvas/canvas-finder.tsx`
- this handoff

## Vitest
```
cd web && npx vitest run lib/orafo/modal-tab-trap.test.ts
```
**4 passed** (1 file; Tab wrap last→first, Shift+Tab first→last, middle no-op, source pin capture trap).

## AC one-liner
现有已声明模态打开时，Tab／Shift+Tab 在内部首尾跨越后不得进入背景 → CanvasFinder 增加 capture Tab wrap → THIN_SLICE。

## Bans respected
No new dialogs; no Escape/outside-click/focus-return changes; no sitewide a11y; duration/storage PARK KEEP; no payment/G-04/Decision/GPU/harness/face; no creation-shares/workspace-activity; no feat-a CIP / o6 canvas-shell / mod-2 emotion WT; no push/PR; local commit only; staged own A28-N06 files only.
