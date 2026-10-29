# C7 — Local Vite + SSE via api.bin

Date: 2026-10-29 (Asia/Singapore)

Short handoff only. Does **not** change `scripts/dev.mjs` / platform supervisor.

## Paths

- Vite proxy: `web/vite.config.ts` forwards `/api/v1` and `/health` to
  `ORAFO_API_TARGET` (default `http://127.0.0.1:8790`), `changeOrigin: false`,
  keep-alive agent — required so browser `EventSource`/`fetch` SSE to
  `/api/v1/runtime/runs/{id}/events?stream=1` stays same-origin and reaches Go.
- Common Windows API binaries (pick the one your local stack already runs):
  - `backend/.bin/dev/api.exe`
  - `backend/.bin/api.exe`
- Preferred full stack: `npm run dev` (uses `scripts/dev.mjs`). For a
  frontend-only attach: `npm run dev:web` with API already listening on 8790
  (or set `ORAFO_API_TARGET`).

## SSE smoke

1. Open a 节点记录 / personal task view with an in-flight run.
2. Network: `events?stream=1` should be `text/event-stream`, heartbeats (`:`),
   and terminal `event: done` when the run finishes.
3. If SSE stalls on an old binary, rebuild/restart the api.bin that serves 8790;
   writer-side wake landed on master (`pg_notify` + broker) — old poll-only
   binaries still work but wake slower.

## Out of scope

- Do not rewrite platform supervisor / multi-service orchestration here.
