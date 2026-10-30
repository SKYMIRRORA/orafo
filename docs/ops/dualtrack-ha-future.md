# DualTrack HA / 受控 failover（G-01）— 未来项

当前生产仍是 **admit 时选轨，不是 HTTP failover**（见 `dualtrack-admit-not-failover.md`）。

## 本 follow-up 选择

**不**在本 PR 打开受控跨轨 failover（方案 b）：无法在不放松 `billing_production_boundary_test.go` 的前提下，用测试证明「无双计费 / 无静默跨轨泄漏」。

## 已加强

- 保持 admit-time selection
- 边界测试继续禁止生产调用 `runBillingFailover` 等
- readiness：见 `opsready` 对计费支付门与 DualTrack 文档交叉引用

## 未来若做方案 b

须同时：新 env 门（显式 opt-in）、无双 charge 证明、更新 boundary 测试仅允许 gated 路径、指标与 runbook。

审计：G-01 deferred-safe（2026-10-30）。
