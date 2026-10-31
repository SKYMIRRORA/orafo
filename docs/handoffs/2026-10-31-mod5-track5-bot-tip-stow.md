# Track5 Bot 壳 tip 收纳（§8.1 tip stowage）

- **日期**：2026-10-31 ~18:58 SGT（Asia/Singapore UTC+8）
- **分支**：`mod5/track5-bot-tip-stow`
- **WT**：`C:\Users\qianye\.codex\worktrees\mod5-bot-tip-stow-20261031\orafo`
- **base**：docs tip `d6cf3fd2a80b0be08329c4e81c16db0377292343` / code `35c61fd5781972b2f8dc1bcf21137fab47959400`（P1-E-adj）
- **并入**：ds tip `dadbdda15becb409ed9c4f75a1b7a454262e93f3`（P0-C bot-desk `--ds-*` shell + status chip）
- **勿 push**；未 ping Kane；无 CloudAgent；无 PR
- **Outcome**：**FIX tip**（常驻 tip → `<details>`；ds shell 已并）

## 库存（Hunt → Verdict）

| 面 | 证据 | Verdict |
|---|---|---|
| Header 常驻说明「左对话 / 右任务板 · 状态可点 · …」 | `bot-desk.tsx` ready `bot-desk-sub` | **STOW** → `<details data-tip-stow="desk-chrome">` |
| botbot `collapsedHint` 常驻 | 始终渲染的 `bot-desk-botbot-hint` | **STOW** → `<details data-tip-stow="botbot-chrome">` |
| Missing botId gate | `data-empty-state="missing-bot-id"` | **CLEAR keep** |
| Empty board | `data-empty-state="empty-board"` | **CLEAR keep** |
| `setError` / `data-bot-error` | 空标题、拆解失败、绑定失败等 | **CLEAR keep** |
| Blocked without reason | 表单 +「受阻状态必须填写受阻原因」 | **CLEAR keep** |
| blockedReason UI | `data-blocked-reason`（缺失诚实） | **CLEAR keep** |
| unbound goal / empty messages | `unboundGoal` / `data-empty-messages` | **CLEAR keep** |
| adminExpandHonesty | 演示开关诚实（非真实鉴权） | **CLEAR keep**（PREVIEW 式） |
| mockBadge / 线程摘要 | 产品态，非 tip banner | **CLEAR keep** |

## 交付

1. **ds 并入**：cherry-pick `dadbdda15` → 冲突只在 `bot-desk.css` botbot 段；壳层已用 `--ds-surface` / `--ds-line` / `--ds-text` / status chip；保留 P1-E `.bot-desk-botbot*`。
2. **tip 收纳**：工作台说明 + 线程 `collapsedHint` 收入用户 opt-in `<details>`；不再常驻。
3. Vitest 回归：`bot-goal-task` + `bot-bot-thread` → **16 passed**。

## Before / After（tip UI）

| Before | After |
|---|---|
| Header 副标题常驻「左对话 / 右任务板 · …（非模型）」 | 副标题仅「本地助手 `id`」；说明进 `<details summary=工作台说明>` |
| botbot 区常驻「默认收起摘要（终端用户）」 | 进 `<details summary=线程说明>` |
| 空/错/受阻/未绑定诚实文案常驻 | **不变** |

## Vitest

```bash
cd web
node ./node_modules/vitest/vitest.mjs run lib/orafo/bot-goal-task.test.ts lib/orafo/bot-bot-thread.test.ts
```

结果：**16 passed**（2 files）

## Tip 谱系（Track5 Bot 收纳）

| Tip | SHA（code / docs） | 内容 |
|---|---|---|
| P0-C BotDesk + 状态机 | code `312bf7560` / docs `7e26b99ab` | `#bot/:id`、Goal→Task、blocked 原因 |
| P0-C ds token | `dadbdda15` | Bot 壳 `--ds-*` + status chip（**本片已并入**） |
| P1-E bot↔bot 线程 | code `0d836fad8` / docs tip `7d30e3514` | 收起摘要、演示管理员展开、mock、goalId |
| P1-E-adj 空标题诚实 | code `35c61fd57` / tip `d6cf3fd2a` | create/decompose 拒空标题假成功 |
| **Bot tip stow** | code `9c2c592a0` / tip `ca17e1fff8b6f3bdfab8a2ae64e511fa8fe1954e` | 常驻 tip → details；ds shell 并入 | 常驻 tip → details；ds shell 并入 |

## 禁区 / 未做

- 勿 invent openInAgent / resultRef（mod-4 P1-F）
- 无假模型 / 无 live messaging / 无新 design token
- 勿 push / 无 CloudAgent / 无 Kane ping

## Tip SHAs

- **tip HEAD**：`ca17e1fff8b6f3bdfab8a2ae64e511fa8fe1954e`
- **code tip**：`9c2c592a01e3b7a68eb98800e0a8377d88e7e213`
- **base stack**：docs `d6cf3fd2a80b0be08329c4e81c16db0377292343` / code `35c61fd5781972b2f8dc1bcf21137fab47959400`
- **ds merged**：`dadbdda15becb409ed9c4f75a1b7a454262e93f3` → yes（shell CSS + handoff docs）
