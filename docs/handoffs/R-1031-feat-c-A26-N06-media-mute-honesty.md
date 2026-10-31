# R-1031 feat-c A26-N06 — 静音模式不与零音量或暂停混同

## Slice
- Ticket: A26-N06
- Branch: feat-c/honesty-empty-error-20261030
- Prior tip: ef95fe324 (A26-N05)

## Inventory (CLEAR / N/A for current UI consumers)
- Timeline `track.muted` → `timelinePreviewFrame` sets **gain=0** (silence/gain contract), not `HTMLMediaElement.muted`. Per ticket: if "mute" means gain/silence generically → **N/A**. Left untouched.
- Static JSX `muted` on thumbnail/autoplay `<video>` (canvas-node, asset drawer, community cards, workspace-assets) has **no mute-mode UI/hint** that tracks actual `muted` vs volume/pause.
- No `.muted =` assignment on HTMLMediaElement; no `defaultMuted` consumer; no VolumeX/toggleMute mute-mode control conflating volume/pause.

Deps for a UI wire (fixed media element + `muted` as authoritative mute-mode contract + mute-mode hint) are **absent** as a conflating consumer. **CLEAR-by-inventory.** Do not invent playback/mute UI.

## What landed
- `web/lib/orafo/media-mute-honesty.ts`
  - `isMuteMode(media)` — `muted === true` only
  - `muteModePresentation(media)` — muteMode + ariaPressed from the same flag
  - Explicitly ignores volume / paused / defaultMuted lookalikes
- Pure helper + vitest only. **No play, source swap, audio processing, or audibility promise.**

## Tests
`cd web && npx vitest run lib/orafo/media-mute-honesty.test.ts`

## Out of slice / PARK
- Timeline track mute gain path: N/A (different contract); leave
- Element-switch races / async reply isolation: banned
- Task-status-axis / expand-collapse / media-delivery: banned
- WO-10 PARK KEEP; MIME false-map / Music2 / runCount-as-任务数 PARK KEEP
- No push / no PR