# Track5 A22-N02 审阅状态 ≠ 生产执行完成（thin honesty）

- **时间**：2026-10-31 Asia/Singapore（UTC+8）
- **分支**：`mod5/a22-n02-review-vs-production`
- **WT**：`C:\Users\qianye\.codex\worktrees\mod5-a22-n02-20261031\orafo`
- **base**：A21-N05 docs/HEAD `fe623dde730f4518901bd87ba56c6bfa66ffd05f`（code tip `0012ba753`）
- **勿 push**；勿 ping Kane；勿 CloudAgent；勿 PR
- **Outcome**：**FIX tip**（本地）
- **STOP**：未启动 A22-N05 / A23

## 语义（诚实；双轴正交）

| 轴 | 状态 | 行为 |
|---|---|---|
| production_* | `production_idle` / `production_running` / `production_done` / `production_failed` / `production_unknown` | 仅来自 local-production / run task.state |
| review_* | `review_none` / `review_pending` / `review_accepted` / `review_rejected` / `review_unknown` | 仅来自 BotTask / P1-F status |
| BotTask `status=review` | → `review_pending` | **永不** `production_done` |
| local `delivered`/`accepted` | → `production_done` | **永不** `review_accepted` |
| `allowClaimProductionComplete` | true 仅当 `production === production_done` | review_pending / review_accepted 不置位 |
| `allowClaimReviewAccepted` | true 仅当 `review === review_accepted` | production_done  alone 不置位 |
| outcome `review_as_production_done` | 把审阅当作生产完成 | 诚实阻断 / 文案 |
| outcome `production_as_review_accepted` | 把运行终态反填审阅已处理 | 诚实阻断 / 文案 |
| `openInAgent` | 只消费、不 invent | **永不**作为生产证明 |

## 验收

| 项 | 位置 | Verdict |
|---|---|---|
| 双轴映射 | `reviewStateFromBotTaskStatus` / `productionStateFromLocalTaskState` | **FIX** |
| 合流评估 / gate | `assessReviewVsProductionAxes` / `gateProductionCompleteClaim` | **FIX** |
| BotTask display | `botTaskStatusDisplay.reviewState` + `productionCompleteFromStatus:false` | **FIX** |
| bot-detail-shell 薄接线 | `data-review-state` / `data-production-complete-from-status` / `data-review-vs-production` | **FIX** |
| workbench 薄接线 | axes + `review_as_production_done` 文案 | **FIX** |
| stub chat / mock botbot | - | **PARK KEEP** |

## 改动

1. `web/lib/orafo/review-vs-production-status-honesty.ts` + `.test.ts`（纯 lib）
2. `web/lib/orafo/bot-task-status-honesty.ts`：reviewState / productionCompleteFromStatus / botTaskReviewVsProductionAxes
3. `web/components/bot-mode/bot-detail-shell.tsx`：TaskStatusBlock data attrs
4. `web/components/local-production-workbench.tsx`：axes assess + honesty message
5. 本 handoff + AUDIT + TIP + R

## Vitest

```bash
cd web
node ./node_modules/vitest/vitest.mjs run lib/orafo/review-vs-production-status-honesty.test.ts
```

**27 passed**（N02）

连带：bot-task-status-honesty + production-receipt-evidence-source-honesty → **58 passed**（3 files）

## 约束 / PARK

- 勿 invent openInAgent 作为 production proof；勿 payment / G-04 / Decision / GPU
- stub chat / botbot PARK KEEP
- 独立 WT 自 A21-N05 docs HEAD；未改 N05 tip
- **未启动 A22-N05 / A23**
- 勿 push

## Tip SHA

`3b7fd7781da802fa805057551439ea0b73c71424` (short `3b7fd7781`)

- **code tip**: `3b7fd7781da802fa805057551439ea0b73c71424`
- **base**: `fe623dde730f4518901bd87ba56c6bfa66ffd05f` (A21-N05 docs; code `0012ba753`)
- **docs tip / HEAD**: cf729807e02040c56facbc497293c4977198b68b (short cf729807e)
