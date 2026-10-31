# R-1031 feat-c A22-N03 — production progress unit honesty

- **Track:** feat-c
- **Ticket:** A22-N03 — 一个汇总数字的计量单位核对
- **Branch:** `feat-c/honesty-empty-error-20261030`
- **Scope:** LOCAL only (no push / no PR)

## What

Fixed one cross-module summary number: the workspace assistant **制作进度** badge that previously did

`running + failed + waiting` → single `totalTasks` badge digit.

Existing `ProductionSummary` 口径 (unchanged):

- `running` / `failed` = **Run** counts
- `waiting` = unseen **candidate** (产物) counts (`runIds: []`)

Heterogeneous sum of Run + 产物 was shown as one generic total (implicit 任务数).

## Honesty

New helper `web/lib/orafo/production-progress-honesty.ts`:

- homogeneous runs → badge count + label `N 个运行`
- homogeneous candidates → badge count + label `N 张新候选`
- mixed → `not_comparable` (no single badge number; title spells both units; details panel still opens with split counts)
- empty → no badge / no panel

UI wire: `web/components/canvas/workspace-assistant.tsx` (badge + details gate). Details already listed split units; only the summed badge was dishonest.

## Tests

```
cd web && npx vitest run lib/orafo/production-progress-honesty.test.ts
# 4 passed
```

## Bans kept

- No new stats API / counting rules / product model
- Did not touch list-total / sample-coverage (feat-b), task-model (mod-4), WO-10, CIP/transfers, canvas-shell, platform-console, skill-library, I04
- Did not invent payment / G-04 / Decision / GPU / deepseek-harness

## Residuals / PARK

- Creation-process coverage UI still labels `runCount` as `个任务` in `workspace-activity.tsx` (separate unit-label issue; not this slice)
- Per-item `{count} 项` in production details remains generic per row (kind-scoped; not a cross-unit sum)
- WO-10 PARK KEEP unchanged
