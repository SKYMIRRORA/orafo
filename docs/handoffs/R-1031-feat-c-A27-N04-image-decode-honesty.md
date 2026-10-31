# R-1031 feat-c A27-N04 — “已解码”须有解码完成证据

## Slice
- Ticket: A27-N04
- Branch: feat-c/honesty-empty-error-20261030
- Prior tip: 4c852ca54 (A27-N02)

## Inventory (CLEAR / N/A for current UI consumers)
- No `web/components` or `web/lib/orafo` UI string claims “已解码” / decode-completed for a fixed image.
- Design/docs mentions (canvas-surfaces-audit, comic architecture “已解码并校正方向”) are not live UI promises.
- `layer-animation-workbench.tsx` uses `img.decode()` only as image-cache warmup — no UI decode claim or decision path.
- Audio `decodeAudioData` paths (composer-mic / voice-input / media-studio waveform) are unrelated audio decode, not an image “已解码” claim.
- Ordinary `complete` / onLoad / load-success tips exist in places but are **not** an explicit decoded promise — per ticket: do not stretch; N/A.

Deps for a UI wire (fixed image + explicit “已解码” promise + decision path backed by decode-complete) are **absent**. **CLEAR-by-inventory.** Do not invent a decode status UI or fall back to general load success.

## What landed
- `web/lib/orafo/image-decode-honesty.ts`
  - `isDecodeComplete(evidence)` — `decodeComplete === true` only
  - `mayClaimDecoded(evidence)` — same gate for “已解码” wording
  - `decodedClaimPresentation(evidence)` — label `已解码` only when decodeComplete; else null
  - Explicitly ignores `complete` / `loadSuccess` / `naturalWidth` / `readyState` lookalikes
- Pure helper + vitest only. **No new decode() flows, play/swap, or generic success/fail expansion.**

## Tests
`cd web && npx vitest run lib/orafo/image-decode-honesty.test.ts`

## Out of slice / PARK
- WO-10 PARK KEEP; MIME false-map / Music2 / runCount / A26 fullscreen+mute helpers PARK KEEP
- First-pending / refresh / async object-switch: banned
- No push / no PR