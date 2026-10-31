# Track5 Bot desk 空错/流转邻接（非法流转 + 未绑 goal 回归加固）

- **日期**：2026-10-31 ~19:08 SGT（Asia/Singapore UTC+8）
- **分支**：`mod5/track5-bot-desk-err`
- **WT**：`C:\Users\qianye\.codex\worktrees\mod5-bot-desk-err-20261031\orafo`
- **base**：tip HEAD `cca6edc240256cf666fd098784ca1e98a4952e75` / code `9c2c592a01e3b7a68eb98800e0a8377d88e7e213`（Bot tip-stow，含 `dadbdda15`）
- **勿 push**；未 ping Kane；无 CloudAgent；无 PR
- **Outcome**：**FIX tip**（薄片：mock goalId 空/空白归一 + 回归测加固）

## 库存结论（Hunt → Verdict）

| 面 | 证据 | Verdict |
|---|---|---|
| Missing botId gate | `bot-desk.tsx` `data-empty-state="missing-bot-id"` | **CLEAR keep** |
| Empty board | `data-empty-state="empty-board"` | **CLEAR keep** |
| Illegal transition lib | `validateBotTaskTransition` → `不能从「…」转到「…」`；`transitionBotTask`/`transitionBotGoal` throw | **CLEAR keep**（产品诚实已有） |
| Illegal transition UI | `transitGoal`/`transitTask`/`applyBlocked` catch → `setError` / `data-bot-error` | **CLEAR keep** |
| Blocked without / whitespace reason | lib `受阻状态必须填写受阻原因` + UI 表单拒空 | **CLEAR keep** + **TEST strengthen**（空白 reason） |
| Unbound goal UI | `data-goal-bind-state=unbound` / `未绑定目标` / 空板 bind 列表诚实空 | **CLEAR keep** |
| Unknown goalId bind | `bindThreadGoalId` throw → UI `setError` | **CLEAR keep** |
| createMock empty/whitespace `goalId` | 曾 `goalId: ''` 半绑入库（UI 虽显示未绑定） | **FIX** 归一 `null` |
| 空消息摘要 | `summaryEmpty` / `0 条` | **CLEAR keep** + **TEST** |
| Silent catch → fake success | 全部 catch 走 `setError` | **CLEAR keep** |
| openInAgent / resultRef | 禁区（mod-4） | **未碰** |

## 交付

1. **薄 FIX**：`createMockBotBotThread` 将空/空白 `goalId` 归一为 `null`（诚实 unbound，非半绑 id）。
2. **Vitest 加固**（`bot-goal-task.test.ts`）：
   - 非法跳转/终态矩阵（draft→running、running→done、done→*、blocked→done 等）+ CN 文案合同
   - 空白 `blockedReason` 拒静默受阻
   - `transitionBotGoal` 非法边 throw（UI catch 合同）
   - done 无出边；failed/cancelled 仅回 draft
3. **Vitest 加固**（`bot-bot-thread.test.ts`）：
   - missing/empty/whitespace → unbound
   - createMock 空/空白 goalId → null
   - bind 空白/空 → 清为 null
   - 空消息摘要无假 last-text
   - 空 ownerBotId throw

## Vitest

```bash
cd web
node ./node_modules/vitest/vitest.mjs run lib/orafo/bot-goal-task.test.ts lib/orafo/bot-bot-thread.test.ts
```

结果：**25 passed**（2 files；既有 16 + 本片 +9）

## Tip 谱系（Track5 Bot 收纳）

| Tip | SHA（code / docs） | 内容 |
|---|---|---|
| P0-C BotDesk + 状态机 | code `312bf7560` / docs `7e26b99ab` | `#bot/:id`、Goal→Task、blocked 原因 |
| P0-C ds token | `dadbdda15` | Bot 壳 `--ds-*` + status chip（已并 tip-stow） |
| P1-E bot↔bot 线程 | code `0d836fad8` / docs tip `7d30e3514` | 收起摘要、演示管理员展开、mock、goalId |
| P1-E-adj 空标题诚实 | code `35c61fd57` / tip `d6cf3fd2a` | create/decompose 拒空标题假成功 |
| Bot tip stow | code `9c2c592a0` / tip `cca6edc24` | 常驻 tip → details；ds shell 并入 |
| **Bot desk err/流转邻接** | code `626c8abc4` / tip `8589acb9a` | 非法流转+未绑 goal 回归；mock goalId 归一 |

## 禁区 / 未做

- 勿 invent openInAgent / resultRef（mod-4 P1-F）
- 无假模型 / 无 live messaging / 无新 design token / 无常驻 tip 回潮
- 勿 push / 无 CloudAgent / 无 Kane ping
- UI 未改（TransitionButtons 已只暴露合法边；错误路径已有）

## Tip SHAs

- **tip HEAD**：`8589acb9af0921149a0e524d41341654c976d6c7`
- **code tip**：`626c8abc401ed4e77560cec368ede80bf8d51b45`
- **base**：tip `cca6edc24` / code `9c2c592a0`
