# R-1031 feat-a batch-48 — A26-N02 合法缺值不冒充零值 INVENTORY

**Branch:** `feat-a/honesty-empty-error-20261030`
**Track:** **A26-N02** only — 合法缺值不冒充零值 (missing ≠ fake 0 / 0%)
**Start tip:** `75efa9e7630c6046e26c91a84c50cb387e39516e` (`75efa9e76`) — batch-47 A25-N05 CLEAR tip
**Machine:** `583d2104-269e-477d-9cd5-7954f6caa835` · WT `C:\Users\qianye\Documents\ChatGPT\orafo-feat-a-wt`
**Asia/Singapore:** 2026-10-31 ~23:32+08
**No push. No PR.**

## Goal
A legitimate missing/absent numeric value must **not** be presented as zero (`0` / `0%` / empty-as-zero). Honest: missing ≠ 0. Align with storageCapacity null honesty and model-status measurement honesty knives.

## Surfaces scanned

| Area | Paths | Finding |
|---|---|---|
| Storage capacity lib | `storage-space.ts` `storageCapacity` / `storageBytes` | **KEEP** — absent quota stays `null` / display `—`; explicit `0` stays `0 MiB`. |
| **Storage meter UI** | `storage-space.tsx` meter spans | **GAP** — `usedPercent ?? (… : 0)` and `reservedPercent ?? 0` coerce unknown meters to **0%** while aria already says quota incomplete. Lib honest; UI undoes it. |
| Usage / ModelStatus | `model-status.tsx` / `usage-display.test.ts` | **KEEP** — `not_collected` / missing measurement ≠ claimed 0; copy already warns. |
| Platform console detail | `platform-console.ts` speech line | **GAP** — when voice/language present but `speechLength` absent, `speechLength ?? 0` fakes **0 字**. Voice/language already use 「未记录」. |
| Community popularity | `community-app.tsx` | soft **PARK** — `popularity ?? 0` / `recentPopularity ?? 0` display fake zero; out of this thin slice (community surface). |
| shadcn Progress | `components/ui/progress.tsx` | soft **PARK** — `value ?? 0`; shared primitive; Radix indeterminate separate. |
| Drama restricted plans | `drama-production.ts` | soft **PARK** — `restrictedProfessionalPlans ?? 0` then + local omissions; invents server-absent as 0 before local gap math. |
| Model metadata revision | `model-management.ts` `editableModel` | **KEEP/PARK** — `revision ?? 0` is edit-form domain default for unsynced row, not a user-facing metric claim. |
| Sort / geometry / ticks | `diff.ts` / `film-export` / `timeline` `?? 0` | **KEEP** — operational defaults (sort keys, positions), not presented metrics. |
| Download expansion | prior | **PARK KEEP** |
| listProjectRows `??[]` / prior soft | A23+ | **PARK** stay |

## Gap (actionable honesty thin slice)
No shared helper distinguishes **present zero** from **absent**. UI coalesce (`?? 0`, `|| 0`) invents zero for null/undefined on user-facing meters and counts. Sharpest: storage meter (lib already null) + platform-console speechLength (siblings already 「未记录」).

## Slice
1. Pure helper `web/lib/orafo/missing-not-zero.ts` — classify present vs absent; meter width / count format that never invent 0 for absent.
2. Wire `storage-space.tsx` meter bars through helper (absent → no fake 0% width).
3. Wire `platform-console.ts` speechLength through helper (absent → 「字数未记录」, present 0 stays 0).
4. Vitest for helper (+ platform-console speech case if cheap).

## Out of scope / parked
- Download poster / conversation / workbench expansion — **PARK KEEP**
- Community popularity `?? 0` — soft PARK
- shadcn Progress `value ?? 0` — soft PARK
- Drama `restrictedProfessionalPlans ?? 0` — soft PARK
- listProjectRows / script-assistant cancel-on-abort — prior soft PARK stay
- G-04/Decision, payments, GPU, deepseek-harness, o6 canvas, push/PR
- Do **not** start A26-N04, A27, or A28