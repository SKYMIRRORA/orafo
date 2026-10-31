# R-1031 feat-a batch-48 — A26-N02 合法缺值不冒充零值 CLEAR

**Branch:** `feat-a/honesty-empty-error-20261030`
**Track:** **A26-N02** only (not A26-N04 / A27 / A28)
**Parent tip:** `75efa9e7630c6046e26c91a84c50cb387e39516e` (`75efa9e76`) — batch-47 A25-N05 CLEAR tip
**Feature tip:** `3b7eab9bee760679497a40d02be5c7d93b786f5b` (`3b7eab9be`) — A26-N02 helper + wire
**CLEAR tip:** `25931d39a3b7769583662be84295d77897891584` (`25931d39a`) — batch-48 A26-N02 CLEAR stamp
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835` · WT `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**Asia/Singapore:** 2026-10-31 ~23:37+08
**No push. No PR.**

## Goal
合法缺值不冒充零值 — a legitimate missing/absent value must **not** be presented as zero (`0` / `0%` / empty-as-zero). Honest: missing ≠ 0.

## Done
1. **INVENTORY** — `docs/handoffs/R-1031-feat-a-batch48-a26-n02-INVENTORY.md` (GAP: storage meter `?? 0` / platform-console `speechLength ?? 0`; KEEP storageCapacity null + ModelStatus measurements; soft PARK community popularity / Progress / drama restricted; PARK KEEP download + prior soft).
2. **Helper** — `web/lib/orafo/missing-not-zero.ts`
   - `classifyPresentNumber` / `presentNumber` / `presentSafeInteger`
   - `presentMeterWidthPercent` / `presentMeterWidthStyle` (absent → no fake 0%)
   - `formatPresentCount` (absentLabel; present 0 stays `0`)
3. **Wire**
   - `storage-space.tsx` meter used/reserved via `presentMeterWidthStyle` (keeps limit===0 → 100 known-over edge)
   - `platform-console.ts` speechLength via `formatPresentCount(..., { unit: " 字", absentLabel: "字数未记录" })`
4. **Vitest** — helper + platform-console speech absent case — **19 passed**

## KEEP / PARK
- storageCapacity null / storageBytes `—` / ModelStatus not_collected ≠ 0 — **KEEP**
- Download expansion — **PARK KEEP**
- Community popularity `?? 0` / shadcn Progress `value ?? 0` / drama `restrictedProfessionalPlans ?? 0` — soft **PARK**
- listProjectRows `??[]` / prior soft — **PARK** stay
- Forbidden zones unchanged

## Tests
```
npx vitest run lib/orafo/missing-not-zero.test.ts lib/orafo/platform-console.test.ts
→ Test Files 2 passed · Tests 19 passed
```

## Commits (local tip)
- 3b7eab9bee760679497a40d02be5c7d93b786f5b feat(orafo): A26-N02 legitimate missing value must not present as zero (helper + wire)
- 25931d39a3b7769583662be84295d77897891584 docs(feat-a): stamp batch-48 A26-N02 CLEAR tip SHA

## Blockers
None.