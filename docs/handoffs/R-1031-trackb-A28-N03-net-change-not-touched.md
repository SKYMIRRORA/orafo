# R-1031 Track B A28-N03 — 净变更提示不把 touched 当 dirty

## Ticket
A28-N03 — 净变更提示不把 touched 当 dirty（after A28-N01 tip `f2900346c10e332d0c839c1bbc00db1086c29190`）

## Verdict
**THIN_SLICE**

## Tip
Local tip on `trackb/empty-loading-fail-2026-10-30` (base `f2900346c10e332d0c839c1bbc00db1086c29190`); resolve with `git rev-parse HEAD` after this handoff commit.

## Consumer chosen (ONE)
**Account controls preference client** — `web/lib/orafo/account-controls.ts` (`AccountControlsClient.stage` / `dirty` / `phase` / draft status message).

UI surfaces that read this dirty flag: `model-preference-sync.tsx`, `account-controls-status.tsx`, personal controls. Full multi-field compare already existed via `same(toServerPreferences(…))` on read/write paths; stage alone always forced `dirty:true` on any edit (touched/editVersion treated as net unsaved).

### Established compare + baseline (pre-existing; reused)
| Piece | Role |
| --- | --- |
| `toServerPreferences` / `preferencesOf` / `same` | Full server-preference equality (appearance, watermark, plugins, budget, generation, composerModels, starredSkillIds) — **not** a single visible field |
| Successful `load` / `useServerBaseline` / unchanged save | Now also freeze `readBaseline` (full ServerPreferences) |
| `editVersion` | Legal “曾编辑” counter — still increments on every stage; **no longer** implies dirty |

### Leak fixed
`stage()` previously set `dirty:true` unconditionally after any local edit. Sync A→B→A that restored the full read baseline still claimed net unsaved (`phase:'draft'` + draft retention message). Thin slice: `dirty = readBaseline===null || !same(toServerPreferences(next), readBaseline)`; clear phase/message/`hasConflict` when net-clean; still `persistDraft()` (no draft wipe); no new compare engine; no autosave / conflict-policy change.

## Neighbor inventory (not modified)
| Surface | Net-dirty vs touched? | Note |
| --- | --- | --- |
| `modelDraftIsDirty` / login-security / personal-tools / emotion draft-key | Already honest net compare | Left alone |
| `input-draft.ts` `setText` | Sticky `dirty=true` + `editSeq++` | Single text field; weaker “既有完整比较规则”. **PARK residual** |
| novel-workspace `setEpisodeDirty(true)` | Sticky episode dirty | Single body field; not multi-field preference compare. **PARK residual** |

## Scope done
- `readBaseline` freeze on successful read / useServerBaseline / unchanged write.
- `stage` net-dirty from full `same(toServerPreferences)` vs `readBaseline`.
- Vitest pin: sync A→B→A clears dirty while a different field edit stays dirty.
- Handoff file.
- Local commit only.

## Not done / PARK
- `input-draft.ts` setText sticky dirty — PARK (single-field; out of chosen consumer).
- novel `setEpisodeDirty` sticky — PARK (single body).
- A23-N02 duration/storage false-zero **PARK KEEP** — untouched.
- Did **not** save/reset user drafts, add compare engine, change config scope / autosave / async conflict policy.
- payment / G-04 / Decision / GPU / harness / face / creation-shares / workspace-activity / feat-a CIP / o6 canvas-shell / mod-2 emotion WT untouched.
- No push / PR.

## Files
- `web/lib/orafo/account-controls.ts`
- `web/lib/orafo/account-controls.test.ts`
- this handoff

## Vitest
```
cd web && npx vitest run lib/orafo/account-controls.test.ts
```
**15 passed** (1 file; includes new A→B→A net-dirty clear + multi-field restore, plus prior CAS/draft/conflict coverage).

## AC one-liner
无保存/异步更新的同步 A→B→A 回到完整已读基线后，account-controls 净 dirty 清除，不再把 editVersion/touched 当成仍有未保存净变更 → THIN_SLICE。

## Bans respected
No draft save/reset; no new compare engine; no autosave/conflict policy; duration/storage PARK KEEP; no payment/G-04/Decision/GPU/harness/face; no creation-shares/workspace-activity; no feat-a CIP / o6 canvas-shell / mod-2 emotion WT; no push/PR; local commit only; staged own A28-N03 files only.
