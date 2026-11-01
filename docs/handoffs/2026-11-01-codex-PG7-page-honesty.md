# PG7 — share preparation version-list read honesty

FINAL local source handoff, 2026-11-01. Requirement: **R-1101-07**. One thin FE slice implemented; no remote push or publication.

## Ownership and base

- Sole owner: PG7 root; no delegated implementation or inventory dispatch.
- Worktree: `C:\Users\qianye\Documents\ChatGPT\orafo-wt-pg1-20261101` only.
- Branch: `pg/soft-preview-page-honesty-20261101`.
- Starting/base SHA: `9090ecddb42c3fc246e4fc1f3d6e2957a18f061c`, exactly the requested preview tip. No reset, fetch, merge, or cherry-pick was needed.
- Entry status contained only the untracked `docs/handoffs/2026-11-01-codex-PG1-soft-preview-page-honesty.md`. Its old BLOCKED account is historical and was preserved unchanged and excluded from this delivery.
- No A68 inventory-chain file, N1 main checkout, other worktree, session, shared service, account, database, or remote ref was modified.

## Selected residual and KEEP boundary

The only product change is **创作记录 → 分享 → 保存版本 list-read feedback** in `WorkspaceActivity`.

The [Batch47 handoff](2026-11-01-track3-batch47-soft-preview-save-honesty.md) provides the landed soft-preview labels and explicitly seals the Batch46 hard-save exclusion, home temporary preview, creation-version hard save, share publish/revoke, and server draft status. This fix uses the existing labels and changes only when list-based empty/not-ready feedback has evidence. It does not reopen those sealed paths, add a hard-save toast, change `workbenchDetailSoftPreviewKeepPartial()`, or change prepare/publish/revoke requests and their retained identities. A37-N01..N04 and Batch32/33 are not reopened. A37-N05 was not selected.

## Before and after

| API/read outcome | Before | After |
| --- | --- | --- |
| List unread or pending | Initial `versions=[]` claimed there were no saved versions | Local status says versions are being read and availability is not yet confirmed |
| Version list rejects, including 401/403/500 | Global partial-read error plus a contradictory confirmed-empty claim; a cached nonempty list still showed ordinary selection guidance | Local alert identifies the failed version read and points to the existing **刷新记录** action; cached options remain and current completeness is unconfirmed |
| Version list succeeds with `[]` | Original Batch47 empty guidance | Same original empty guidance, now gated by this list's successful read |
| Version list succeeds with versions and no selection | Original Batch47 not-ready guidance | Same guidance, gated by successful read |
| Process read fails while version list succeeds empty | Generic error existed alongside version feedback | Empty remains valid because evidence comes from the version-list result, independently of the other reads |

An independent `loading / ready / error` state follows `listCreationVersions` inside the existing scope/sequence guard. Failed reads never clear the prior version array. Retry uses the existing read-only refresh; no automatic write, model call, sharing action, adoption, or new operation is introduced.

System connection: the existing workbench page consumes the project/branch-scoped `listCreationVersions` API. Its returned versions remain the authority for selection and `getCreationVersion`, then the existing explicit preview and publish flow. The page only changes user feedback about the list read; it creates no second version authority or persistence mechanism.

## Files touched

Product and regression:

- `web/components/canvas/workspace-activity.tsx`
- `web/lib/orafo/share-version-read-honesty.test.ts`

Required records:

- `docs/handoffs/2026-11-01-codex-PG7-page-honesty.md`
- `docs/design/2026-10-需求台账.md`
- `docs/design/2026-10-20-module-progress.md`
- `README.md`, `AGENTS.md`, `CLAUDE.md`
- `.wolf/STATUS.md`, `.wolf/cerebrum.md`, `.wolf/buglog.json`

Regenerated projections:

- `docs/design/feature-progress/index.html`
- `docs/design/feature-progress/snapshot.json`
- `docs/design/feature-progress/工程脑图.md`
- `docs/design/feature-progress/功能细项.md`

All four come from the repository generator, including source-anchor refreshes; none is hand-edited. Private local verification scripts/logs under `.local/pg7` and installed `node_modules` are not source delivery. `npm ci` incidentally normalized the CLI launcher's shebang newline; the initially clean launcher was restored immediately, with no CLI diff or lockfile change retained.

## Validation

- Installed this worktree's lockfile dependencies using `npm ci --ignore-scripts --no-audit --no-fund --no-update-notifier`: 344 packages; no service started.
- New Vitest handler regression against unchanged product source: **5 failed / 1 passed**, reproducing unread/failed-list false-empty and stale-list ordinary guidance. An earlier test-harness snapshot omitted `entities / boardItems / assets`; that fixture error was corrected before this product red run and is not counted as product evidence.
- After the fix: **7 files / 54 tests passed, zero skipped**, with one worker:

  ```powershell
  # From web/
  npx --no-install vitest run lib/orafo/share-version-read-honesty.test.ts lib/orafo/soft-preview-save-honesty.test.ts lib/orafo/workbench-detail-save-honesty.test.ts lib/orafo/shown-error.test.ts lib/orafo/creation-version-save-entry.test.ts lib/orafo/creation-process-render.test.ts lib/orafo/creation-process.test.ts --maxWorkers=1
  ```

- New coverage runs the real page's refresh/tab handlers and resulting element tree with deterministic React hooks and mocked API promises: initial/pending reads, failed 401/403/500 reads, refresh recovery, successful empty reads despite unrelated process failure, and cached options after failed refresh. The failure/retry cases assert no prepare/publish/revoke calls. This is local component-handler evidence, not live HTTP or browser QA.
- `npm run typecheck`: **blocked / exit 2**, 15 existing syntax diagnostics in `personal-agent-settings.tsx`, `workbench.tsx`, and `developer-navigation.test.ts`. A TypeScript compiler-host overlay of the exact base product source, excluding the new test, confirms **baseline 15 / candidate 15, identical diagnostics**. Separate semantic diagnostics for the touched page are **2 / 2 identical existing TS2559 actor-attribution errors**; the new test has none. No full typecheck or production-build success is claimed. The overlay only reads Git blobs and never swaps the working source.
- `npm run features:build`, then `npm run features:check`: **passed** (127 module/range records, 145 requirements, 899 operation details). Existing 32 historical unassociated modules / 26 unrated records remain; these are source-document checks only.
- `npm run docs:check` after staging the new handoff: **exit 1**, one pre-existing missing target `docs/handoffs/R-1030-memory-track-b-e2e-checklist.md`, linked from `R-1030-memory-track-b.md:590`. The target is absent in the exact base tree; the referring file is unchanged. No PG7 link is broken. The initial unstaged check also counted the new handoff links because this checker intentionally uses the Git index; those resolved when the handoff was staged.
- `git diff --check` and `git diff --cached --check`: **passed**. Delivery consists of 15 intentional files; the entry PG1 handoff remains untracked and excluded. Local commit only; its SHA is read back from this branch after committing, without a self-referential SHA edit.
- `npm run data:home:check`: **passed** for this worktree's staged files. The shared Git `pre-commit` hook changes directory relative to the common `.git/hooks` directory, which would enter the main checkout. To honor the N1 exclusion, the equivalent checker was run here, and only this commit uses an empty worktree-local `.local/pg7/hooks` override. No shared hook or Git configuration is changed.
- The first local commit attempt stopped with `Author identity unknown` and created no commit. The retry uses command-scoped `user.name=skymirrora` and `user.email=hrqqianye@163.com`, the existing identity specified by `CONTRIBUTING.md`; shared/global Git settings remain untouched.
- No browser, live API, production build, deployment, CI, paid-model, or user visual acceptance was performed.

## PARK / BLOCKED

- **PARK unchanged:** WO-10, bot↔bot, goals#18; TOP6 HOLD tickets were not dispatched.
- **Excluded unchanged:** payment, G-04, Decision fake-enable, GPU/Comfy lipsync, deepseek-harness, face track, canvas-deep.
- **BLOCKED outside this slice:** whole-tree typecheck has the base diagnostics above. This handoff does not authorize repairing those other surfaces.
- **BLOCKED outside this slice:** repository-wide documentation link check retains the one baseline missing target above; no unrelated checklist is fabricated.
- No implementation blocker remains for this selected slice. Integration, any shared deployment, and browser review remain separate future work. **ZERO push** remains binding.

PG7: fixed share-preparation false-empty feedback for pending/failed version reads; 54 tests passed; local source only, zero push.
