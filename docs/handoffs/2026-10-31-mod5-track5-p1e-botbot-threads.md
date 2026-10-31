# Track5 P1-E Bot↔Bot 线程 UI（本地 mock 薄片）

- **日期**：2026-10-31 ~18:28 SGT
- **分支**：`mod5/track5-p1e-botbot-threads`
- **WT**：`C:\Users\qianye\.codex\worktrees\mod5-p1e-botbot-threads-20261031\orafo`
- **base**：P0-C tip `7e26b99ab7600c95a055fb425a04bcf9b5a7f7b1`（docs）/ code `312bf75608ecc982d9c931e421082b35d86e1b2d`
- **勿 push**；未 ping Kane；无 CloudAgent；无 PR

## 交付

1. BotDesk 底部 Bot↔Bot：**默认收起摘要**（终端用户）；**演示管理员展开**开关（本地 prop/toggle，**非真实鉴权**，UI 明示）
2. 展开后：本地 mock 消息列表（`fromBotId` / `toBotId` / `text` / `at`）——不声称网络或模型
3. 可选 `goalId` 绑定到任务板 Goal；未绑定显示「未绑定目标」；板无目标时绑定列表诚实为空
4. UI：P1-E 线程区使用 `--ds-surface` / `--ds-surface-2` / `--ds-line` / `--ds-libtv-divider` / `--ds-text`（无新 token、无常驻 tip；P0-C 壳 CSS 另 WT 修）
5. Vitest：标签 + 摘要 + goalId 绑定 + mock 规则

## 测点（点击）

1. 打开 `#bot/local-assistant` → 任务板底部见「Bot ↔ Bot 线程」**仅摘要**（默认未展开详情）
2. 勾选「演示：管理员展开（非真实鉴权）」→ 出现消息列表 + goal 绑定区；诚实文案可见
3. 取消勾选 → 详情收起，仅留摘要
4. 先「添加目标」再展开绑定下拉 → 可选该 goal；选「（未绑定）」回到未绑定态
5. 消息均为「（本地 mock）」文案，带 from→to 与时间戳

## Vitest

```bash
cd web
node ./node_modules/vitest/vitest.mjs run lib/orafo/bot-bot-thread.test.ts
```

预期：**7 passed**（连同 P0-C `bot-goal-task.test.ts` 合计 **13 passed**）

## 文件

- `web/lib/orafo/bot-bot-thread.ts` + `.test.ts`（新建）
- `web/components/bot/bot-desk.tsx` + `bot-desk.css`（替换 P1 占位）

## 诚实边界

- 无假模型 / 无 live bot messaging / 无假绿
- 管理员展开 = 本地演示开关，不假装已鉴权
- 未绑定 goalId ≠ 成功态

## Tip SHAs

- **tip HEAD**：`0d836fad8b13da21309402198e3201094eff0f3b`（ds-token CSS fix + handoff note）
- **code feat**：`9dd344b3c168aebb632934f9f954d1598340705a`
- **docs handoff**：`6ba139157734d812bb815636cbb4afa13fded935`
