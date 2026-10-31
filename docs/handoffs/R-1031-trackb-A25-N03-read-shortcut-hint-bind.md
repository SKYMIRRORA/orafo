# R-1031 Track B A25-N03 ? read shortcut hint ? established binding

## Ticket
A25-N03 ? ??????????????????????????????????

## Verdict
**THIN_SLICE** (copy honesty for help-center search-open kbd)

## Tip
Local tip on `trackb/empty-loading-fail-2026-10-30` (base `607f2c12a`); resolve with `git rev-parse HEAD` after this handoff commit.

## Consumer chosen (ONE)
**???? ? ???????** ? `web/components/help-center.tsx`  
Visible search trigger kbd + document `keydown` that opens the help search dialog (??????). Preferred over canvas `?` (already Mac-adaptive + e2e) and model-management Ctrl K (admin catalog, not reading docs).

### Established contract (pre-existing; binding unchanged)
| Surface | Hint (before) | Binding | Scope |
| --- | --- | --- | --- |
| Search trigger kbd | hardcoded `Ctrl K` | `(ctrlKey \|\| metaKey) && key==='k'` ? `setSearchOpen(true)` | help `open` and **not** `support` |
| Search footer `?`/`?` | always shown | ArrowUp/Down move `activeResult` when `results.length` | search input focus |
| Search footer `Enter` | always shown | open selected article | search with active result |
| Search footer `Esc` | button + Dialog dismiss | close search | search open (cancel; out of ticket bans) |

### Leak found
1. UI kbd always said `Ctrl K` while the listener already accepts **metaKey**, and help articles (`preferences-and-shortcuts.md`, `getting-started.md`) already document Mac as Command/⌘+K. Canvas shortcut panel already remaps Ctrl?⌘.
2. While support tabs own the help shell, the same kbd stayed visible but the listener is intentionally gated off (`if (!open \|\| support) return`) ? excluded input scenario (ban: ??????????????). Hint must not claim the chord there.

### Thin fix
- New pure helper `helpSearchOpenHint(platform, supportActive)` in `web/lib/orafo/help-shortcuts.ts`.
- Apple platforms ? `⌘ K`; else `Ctrl K`; `supportActive` ? `null` (hide kbd).
- `help-center.tsx` renders that label only; **no new keydown / no scope expansion**.

## Neighbor inventory (not modified)
| Surface | Note |
| --- | --- |
| CanvasShortcutPanel `?` / workbench toggle | reading shortcut panel; chords Mac-adaptive; panel `onKeyDown` closes on `?`; e2e presses `?` ? CLEAR neighbor |
| canvas-chrome menu `<Kbd>?</Kbd>` | same toggle ? left alone |
| model-management `<kbd>Ctrl K</kbd>` | focuses catalog search (not help reading) ? left alone |
| help search footer ??/Enter/Esc | match bindings in search scope; Esc = cancel ban ? left alone |
| canvas-node context menu ?C/V/D | not reading panel; out of ticket |

## Scope done
- Platform-honest search-open kbd + hide when support owns shell.
- Vitest for helper.
- Handoff.
- No new bindings; support exclusion kept; no stop/cancel/select/business-exec work.

## Not done / PARK
- **duration/storage PARK KEEP** (A23-N02 residual) ? untouched.
- model-management Ctrl K Mac label ? not this consumer.
- payment / G-04 / Decision / GPU / harness / face untouched.
- **A25-N06 not started** (parent dispatches later).
- No push / PR.

## Files
- `web/lib/orafo/help-shortcuts.ts` (new)
- `web/lib/orafo/help-shortcuts.test.ts` (new)
- `web/components/help-center.tsx` (kbd label only)
- this handoff

## Vitest
```
cd web && npx vitest run lib/orafo/help-shortcuts.test.ts
```
**6 passed** (5 platform label cases + support-hidden).

## AC one-liner
?????????? kbd ?????????????? ctrl/meta+K ????????Apple ?? ⌘ K?support ??????????????

## Bans respected
No new binding; no excluded input scenarios forced; no stop/cancel/select/business exec; duration/storage PARK KEEP; no payment/G-04/Decision/GPU/harness/face; no push/PR; local commit only.
