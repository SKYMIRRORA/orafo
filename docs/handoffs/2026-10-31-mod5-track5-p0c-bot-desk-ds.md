# Track5 P0-C Bot desk design-std 抽检修

- **时间**: 2026-10-31 ~18:33 SGT (Asia/Singapore)
- **分支**: `mod5/track5-p0c-bot-desk-ds`
- **WT**: `C:\Users\qianye\.codex\worktrees\mod5-p0c-ds-fix-20261031\orafo`
- **base (code tip)**: `312bf75608ecc982d9c931e421082b35d86e1b2d`
- **范围**: design-std §20.3–20.5 卡片/列面语言；status semantic chip；`#e8eaed` → `--ds-text`
- **勿 push**；无 CloudAgent / PR / Kane ping；禁区照旧；无 §8.1 tip 回潮；无新 tokens/globals

## 改动

1. `web/components/bot/bot-desk.css`
   - 卡片/列面/空态/输入边框：去掉 `color-mix(… currentColor / --foreground …)`，改用已有 `--ds-surface` / `--ds-surface-2` / `--ds-line` / `--ds-libtv-divider`
   - 根色 `#e8eaed` / `--foreground` 锚 → `var(--ds-text)`（纯 token，无 hex 回落）
   - `.bot-desk-status` → 语义 chip（对齐 `model-management-status`）：`--ds-surface-2` + `--ds-line` 底；`running/done`→`--ds-accent/--ds-success`，`blocked`→`--ds-warning`，`failed`→`--ds-danger`，`cancelled`→`--ds-text-4`
2. `bot-desk.tsx` StatusBadge：类名已是 `bot-desk-status is-${status}`，**无需改 TSX**

## before / after（`bot-desk.css`）

| 模式 | before | after |
|---|---:|---:|
| `color-mix(… currentColor/--foreground …)` | 18 | **0** |
| 全部 `color-mix`（仅剩 chip 语义边，用 `--ds-*`） | 18 | 5 |
| `--ds-surface` | 0 | 3 |
| `--ds-surface-2` | 0 | 5 |
| `--ds-line` | 0 | 8 |
| `--ds-libtv-divider` | 0 | 3 |
| `#e8eaed` | 1 | 0 |

## Vitest

```bash
cd web
node ./node_modules/vitest/vitest.mjs run lib/orafo/bot-goal-task.test.ts
```

结果：**6 passed**（无 desk 专项测试文件）

## 给 orafo管理员

P0-C 设计抽检已修：bot-desk 卡片/列面改用既有 ds token；status 为语义 chip；无新 token、无 tip banner、未 push。请按 tip 复检 design-std。P1-E 不在本 tip 范围。