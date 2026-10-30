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
- Preferred source development entry: `npm run dev` (uses `scripts/dev.mjs`).
  If `.local/dev-runtime-controller.json` exists, it delegates to the fixed
  managed supervisor. A repeated start may refuse; that is not an attach and
  does not authorize killing by process name or by port 8790.
- `npm run dev:web` is source preview only. Give it a separate preview port
  and the intended API target; it does not replace the managed actual 5173 site.

## SSE smoke

1. Open a 节点记录 / personal task view with an in-flight run.
2. Network: `events?stream=1` should be `text/event-stream`, heartbeats (`:`),
   and terminal `event: done` when the run finishes.
3. For an owned source preview, rebuild its matching API through that owned
   stack. For the managed main site, only the unique maintainer may update a
   qualified complete package and control plan in its release window; do not
   swap a standalone `sse-bin` into 8790. Writer-side wake is source capability
   (`pg_notify` + broker), not proof that the current deployed binary has it.

## Out of scope

- Do not rewrite platform supervisor / multi-service orchestration here.

The 2026-10-29 18:36 manual start has not been traced to this document or a
particular launcher. A concurrent manual start alone does not establish the
cause of the earlier managed process exits. Preserve the original failure and
follow the maintainer handoff instead of inferring a cause.
