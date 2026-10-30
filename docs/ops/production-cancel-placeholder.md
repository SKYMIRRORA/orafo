# Production cancel placeholder 状态机（HA-03）

文件：`backend/internal/harness/production_cancel_placeholder.go`

## 做什么

在 **Production 锁 → Run 锁** 顺序下，对**已 cancelled + control=cancel** 且**从未登记外部 Attempt** 的占位 Run，补写结算事件 `production.cancel_placeholder_settled`，并将 Run 置为 `Cancelled`。

## 刻意不做

- **不是**完整 cancel 编排（不杀 Temporal、不撤回已登记 Attempt、不伪造「历史 workflow 不存在」证明）。
- 条件不满足时 **静默 no-op**（返回 nil），避免假成功编排。
- `historicalWorkflowAbsenceProven` 恒为 false。

## 错误硬化

调用方不得把「placeholder settle 返回 nil」解读为「外部工作已全部取消」。完整取消需独立编排（未来工作）。

审计：HA-03（2026-10-30 follow-up）。
