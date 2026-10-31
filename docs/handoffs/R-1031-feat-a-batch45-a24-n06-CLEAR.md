# R-1031 feat-a batch-45 — A24-N06 同名只读对象选择前消歧 CLEAR

**Branch:** `feat-a/honesty-empty-error-20261030`
**Track:** **A24-N06** only (not A25-N01 / A25-N05 / A26-N02 / A26-N04)
**Parent tip:** `2209912f09ae6ef70fec8eaaeb54b28cb8e3862e` (`2209912f0`) — batch-44 A24-N01 CLEAR stamp
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835` · WT `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**Asia/Singapore:** 2026-10-31 ~23:00+08
**No push. No PR.**

## Goal
同名只读对象选择前消歧 — before selecting a same-named read-only object, require disambiguation (do not silently pick one of several identically named read-only targets).

## Done
1. **INVENTORY** — `docs/handoffs/R-1031-feat-a-batch45-a24-n06-INVENTORY.md` (GAPs: PAL silent first-of-many on colliding titles; CIP/reuse bare same-name labels; KEEP soleSelect/xiaopai/creative asset labels; PARK download + canvas novel/film + method-reuse A4 + page.tsx host defaults + model-catalog list[0]).
2. **Helper** — `web/lib/orafo/same-name-read-select.ts`
   - `classifyNamedReadSelect` / `resolveUniqueNamedReadId` → unique | ambiguous | missing
   - `sameNameBlocksSilentSelect` / `readOnlySelectDefaultId` (sole KEEP + optional preferFirstIfUniqueName)
   - `sameNameReadOptionLabel` — append short id when display name collides
3. **Wire**
   - `project-asset-library.tsx` — silent default via `readOnlySelectDefaultId({ preferFirstIfUniqueName: true })`; colliding first title no longer auto-selected; project option labels disambiguated
   - `character-identity-panel.tsx` — library / target-project / target-entity option labels via `sameNameReadOptionLabel`
   - `asset-reuse.tsx` — target project option labels via `sameNameReadOptionLabel`
4. **Vitest** — `web/lib/orafo/same-name-read-select.test.ts` — **10 passed** (+ sole-select-default KEEP 6 → 16/16 with both files)

## KEEP / PARK
- soleSelectDefaultId A1/A2/A3 — **KEEP**
- Xiaopai same-title open refuse — **KEEP** exemplar
- Creative asset option labels (already id-suffixed) — **KEEP**
- Download expansion — **PARK KEEP**
- listProjectRows `??[]` / script-assistant cancel-on-abort — **PARK** (prior soft)
- method-reuse A4 / canvas novel-film same-name / page.tsx `projects[0]` / model-catalog `list[0]` — **PARK**
- Forbidden zones unchanged

## Tests
```
npx vitest run lib/orafo/same-name-read-select.test.ts
→ Test Files 1 passed · Tests 10 passed

npx vitest run lib/orafo/sole-select-default.test.ts lib/orafo/same-name-read-select.test.ts
→ Test Files 2 passed · Tests 16 passed
```

## Commits (local tip)
- 977a8faa7a153169e6961898b7e48e300134eaa1 feat(orafo): A24-N06 same-name read-only select disambiguation (helper + wire)
- d5efb08165ef9cf25d9c988b8b37f5383b6026f3 docs(feat-a): stamp batch-45 A24-N06 CLEAR tip SHA
- 533f47b7d51802d38a50e2e67164eabc6feddb3b docs(feat-a): fix batch-45 A24-N06 CLEAR fence markers
- e794d48c57696da9ae0b06b082ce793f429c221b docs(feat-a): restore A24-N06 CLEAR triple-backtick fences
- 4c999945a076e215996b1ac537e8ba45bba6b9b3 docs(feat-a): stamp batch-45 A24-N06 CLEAR tip SHA

## Blockers
None.