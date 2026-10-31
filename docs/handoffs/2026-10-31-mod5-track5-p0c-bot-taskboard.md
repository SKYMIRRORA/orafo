# Track5 P0-C Bot 任务板（本地状态机薄片）

- **日期**：2026-10-31 ~18:19 SGT
- **分支**：`mod5/track5-p0c-bot-taskboard`
- **WT**：`C:\Users\qianye\.codex\worktrees\mod5-p0c-bot-taskboard-20261031\orafo`
- **base**：`gitea/master` = `9b304d8fd0e825d125f9e3e579120e557a9ffd73`
- **勿 push**；未 ping Kane

## 交付

1. 路由 `#bot/:id`（`#bot` 无 id = 诚实闸门，可点「打开演示 Bot」→ `#bot/local-assistant`）
2. 左对话占位 + 右 Goal→Task 任务板
3. 可点状态机：`draft → planned → running → blocked → review → done|failed|cancelled`
4. `blocked` 必须 `blockedReason`；面板展示 `successCriteria`
5. 「规则拆解」本地拆 2–3 子任务（不接模型）
6. Bot↔Bot 收起 `<details>` 占位（P1）
7. UI：复用 `currentColor` / `--foreground` mix，无新 token、无常驻 tip

## 测点（点击）

1. 侧栏「助手 Bot」或打开 `#bot` → 应见「未指定 Bot」（非成功态）
2. 点「打开演示 Bot」→ `#bot/local-assistant` 左右分栏
3. 右侧「添加目标」→ 空板消失；点状态按钮流转
4. 点「→ 受阻」必须填原因才能确认；缺原因报错
5. 「规则拆解」生成 2–3 条子任务；再次点击应拒绝重复拆解
6. 展开底部「Bot ↔ Bot」仅见占位说明

## Vitest

```bash
cd web
node ./node_modules/vitest/vitest.mjs run lib/orafo/bot-goal-task.test.ts
```

预期：**6 passed**

## 文件

- `web/lib/orafo/bot-goal-task.ts` + `.test.ts`
- `web/components/bot/bot-desk.tsx` + `bot-desk.css`
- `web/app/page.tsx`（View/`#bot/:id`/mount）
- `web/components/studio-sidebar.tsx`（助手 Bot 入口）

## 诚实边界

- 无真实 LLM 拆解、无 bot↔bot 消息、无假绿空板
- 空任务板 / 缺 bot id / 受阻无原因 → 明确非成功
