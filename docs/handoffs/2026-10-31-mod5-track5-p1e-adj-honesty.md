# Track5 P1-E-adjacent Bot honesty（空标题拆解/创建拒假成功）

- **日期**：2026-10-31 ~18:47 SGT（Asia/Singapore UTC+8）
- **分支**：`mod5/track5-p1e-adj-honesty`
- **WT**：`C:\Users\qianye\.codex\worktrees\mod5-p1e-adj-honesty-20261031\orafo`
- **base**：P1-E tip HEAD `7d30e3514d28d63d6e563896582bd0efb7fbd0ed`
- **勿 push**；未 ping Kane；无 CloudAgent；无 PR
- **Outcome**：**FIX tip**（薄片）

## 库存结论（Hunt → Verdict）

| 面 | 证据 | Verdict |
|---|---|---|
| Missing botId gate | `bot-desk.tsx` `data-bot-desk="missing-id"` / `data-empty-state="missing-bot-id"` | **CLEAR keep**（P0-C） |
| Empty board | `data-empty-state="empty-board"`「任务板为空…不是成功态」 | **CLEAR keep**（P0-C） |
| Empty chat vs gate | stub 始终播种；无 id 走 gate 非空聊 | **CLEAR keep** |
| Blocked without reason | `validateBotTaskTransition` + UI 表单 + `setError` | **CLEAR keep** |
| Illegal transition | `不能从「…」转到「…」` throw → `setError` | **CLEAR keep** |
| Thread unbound / empty mock | `unboundGoal` / `emptyMessages` / bind 未知 id throw | **CLEAR keep**（P1-E） |
| Silent catch → fake success | 全部 catch 走 `setError`，无吞错 | **CLEAR keep** |
| **Decompose / create 空标题** | `createBotGoal` 曾接受 `title:''`；`decomposeGoalToTasks` 用「未命名目标」软成功 | **FIX** |

## 交付（薄 FIX）

1. `createBotGoal`：空/空白标题 → throw `目标标题为空，无法创建`
2. `validateBotGoal`：与 `validateBotTask` 对称的目标校验
3. `decomposeGoalToTasks` / `applyDecompose`：空标题 → throw `目标标题为空，无法拆解`（去掉「未命名目标」软成功）
4. Vitest：空标题 create / validate / decompose 拒假成功

## Vitest

```bash
cd web
node ./node_modules/vitest/vitest.mjs run lib/orafo/bot-goal-task.test.ts lib/orafo/bot-bot-thread.test.ts
```

预期：**16 passed**（P0-C 6 + P1-E 7 + 本片 3）

## Tip 谱系（Track5 Bot 收纳）

| Tip | SHA（code / docs） | 内容 |
|---|---|---|
| P0-C BotDesk + 状态机 | code `312bf7560` / docs `7e26b99ab` | `#bot/:id`、Goal→Task、blocked 原因、规则拆解 |
| P0-C ds token | `dadbdda15` | Bot 壳 `--ds-*` + status chip（sibling，未强并） |
| P1-E bot↔bot 线程 | code `0d836fad8`/`9dd344b3c` / docs tip `7d30e3514` | 收起摘要、演示管理员展开、mock、goalId |
| **P1-E-adj 空标题诚实** | code `35c61fd57` / tip `31172cc21` | create/decompose 拒空标题假成功 |

## 禁区 / 未做

- 勿 invent openInAgent / resultRef（mod-4 P1-F）
- 无假模型 / 无 live messaging / 无新 design token / 无常驻 tip
- 未强并 `dadbdda15` CSS（P1-E 线程区已有 `--ds-*`）
- 勿 push

## Tip SHAs

- **tip HEAD**：`31172cc21f2e4efa6b9857cb615601d48b234c9c`
- **code tip**：`35c61fd5781972b2f8dc1bcf21137fab47959400`
- **docs handoff body**：`a2758932001c9c8653a3fe282c4b4087c408655a`
