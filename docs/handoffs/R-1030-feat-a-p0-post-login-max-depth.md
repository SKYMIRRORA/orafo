# P0 fix: post-login Maximum update depth / blank #root

**Asia/Singapore:** 2026-10-30 ~17:55+08  
**Branch:** `feat-a/honesty-empty-error-20261030`  
**Worktree:** `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`  
**Evidence tip (agent 33):** `f1864cb9e` + `docs/handoffs/2026-10-30m-live-verify-w06-e09-e16.md`  
**push:** no

## Root cause

After `/api/v1/auth/login` **200**, `App` mounts `useStarredSkillIds` → `useSyncExternalStore(subscribeStarred, readStarredSkillIds, …)`.

`readStarredSkillIds` / `parseStarredSkillIds` returned a **new array every call**:
- post-login `session.phase === 'active'` with account controls still `unavailable` → bare `return []`
- authenticated path → `parsed.filter(...)` always allocates

React then logged `The result of getSnapshot should be cached to avoid an infinite loop` and hit **Maximum update depth exceeded**; `#root` emptied (`rootLen=0`). Blocks W06 `#storage`, E09, E16.

## Fix

- `composer-picks.ts`: `EMPTY_STARRED` + `cacheStarredSnapshot` so `readStarredSkillIds` is referentially stable when content unchanged
- `use-starred-skill-ids.ts`: stable `EMPTY_SERVER_STARRED` for getServerSnapshot; migrate legacy stars via `session.identity` (was wrongly reading non-existent `workspaceId`/`actorId` on SessionScope)

## Tests (honest)

`npx vitest run lib/orafo/composer-picks.test.ts lib/orafo/use-starred-skill-ids.test.ts` → **8 passed**  
Includes new snapshot-cache cases (localStorage path + post-login unavailable account path).

## Out of scope / not claimed

- No live Playwright re-probe this turn (no fake W06 green)
- No push; payment/G-04/GPU/harness untouched
- Batch-4 resource-tags remains parked at `ce3428769` + `docs/handoffs/R-1030-feat-a-batch4-PARK.md`

## Live re-verify 2026-10-30n

**CLEAR** on tip `5b28f5131` with local `canvas-asset-drawer.tsx` missing-`}` syntax fix (SPA unblock only). `probe-post-login.json`: login 200, dashboard `#home`, rootLen≫0, maxDepth=false. W06/E09/E16 live pages still BLOCKED (separate auth-suite flake).
