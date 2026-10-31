# R-1031 Track B — A20 WO-09 home read-phase honesty + mode list isolation

**Date:** 2026-10-31 (Asia/Singapore)
**Branch:** `trackb/empty-loading-fail-2026-10-30`
**Worktree:** `C:\\Users\\qianye\\Documents\\ChatGPT\\orafo-wt-trackb`
**Prior tip:** `76645459f` (stale-view + establish reloadError honesty CLEAR)
**Outcome:** **THIN_SLICE|CLEAR**
**No push / no PR.**

## Scope

Home projects **read-phase honesty** (load / has / empty / fail / forbidden / refreshing-with-stale) + **Agent↔Bot mode list ticket isolation** helpers, aligned to PA WO-07 / feat-a WO-08 mode contract values (`agent` | `bot`) without inventing a selector or stomping feat-a shell surfaces.

## What shipped

### Pure helpers (new)

- `web/lib/orafo/home-mode-list-isolation.ts` (+test)
  - `HomeProjectsReadPhase` = loading | refreshing | error | forbidden | ready
  - `HomeModeListTicket` + `shouldAcceptHomeModeListResult` (mode+epoch gate)
  - `beginHomeProjectsReload` → refreshing when itemCount>0 else loading
  - `homeProjectsShowsItems` / `homeProjectsBlankLoadingHero` / `homeProjectsRefreshStatus`
  - `homeProjectsPhaseFromError` → 401/403 forbidden else error
  - `homeModeListScopeKey` for future per-mode buckets
- `web/lib/orafo/home-inspiration-state.ts` (+test)
  - `inspirationSurfaceState`: loading | error | empty | filter-empty (never treats load-fail as empty)

### Wiring

- `web/components/studio-home.tsx`
  - listPhase accepts HomeProjectsReadPhase; optional `listDenied` → forbidden
  - refreshing maps to ready for projectListState empty helper; items stay visible
  - blankLoadingHero only on first-load loading; refresh status banner while refreshing
  - inspiration gallery uses inspirationSurfaceState (error CTA / filter-empty / empty)
- `web/app/page.tsx`
  - `homeListTicket` + `homeShellModeRef` (default agent; Bot list sync PARK until WO-07/08 merge)
  - initial load + retry: `beginHomeProjectsReload`, accept gate, `homeProjectsPhaseFromError`
  - `loadingProjects` includes refreshing; StudioHome gets `listPhase={activeList}`

## Vitest

```
cd web
npx vitest run lib/orafo/home-inspiration-state.test.ts lib/orafo/home-mode-list-isolation.test.ts lib/orafo/project-list-state.test.ts
```

Result: **3 files, 24 tests passed.**

## AC (one-line)

Home list read phases honest (no blank wipe on refresh; forbidden≠empty; inspiration load-fail≠empty) + Agent list gated by mode+epoch ticket; Bot list consumer PARK.

## PARK / residual / align

- **PARK:** Bot home list consumer + live `homeShellModeRef` sync to WO-07/08 shellMode (trackb lacks studio-shell-mode; default agent ticket only). No new mode selector.
- **Align:** feat-a WO-08 tip ~`7d0c54358` CLEAR — do not stomp `studio-shell-mode` / bot-shell / page shellMode when merging.
- **Not started:** A21-N01 (参数台采样覆盖/水位/部分读取诚实) — parent dispatches separately.
- Scratch `_patch_wo09.*` / `_inspect_wo09.*` / `_verify_wo09*.cjs` untracked — do not commit.

## Hard avoid honored

No push/PR/CloudAgent. No feat-a shell surface edits. Stage own files only. Forbidden zones (film/canvas mod-4/payment/G-04) untouched.
