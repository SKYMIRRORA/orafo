# DualTrack：准入时选轨，不是生产 HTTP 故障转移

| 项 | 说明 |
|---|---|
| 含义 | `DualTrack` = 在 **admit（准入）前** 从订阅轨 / 按量轨中选出**一条**完整通道 |
| 不是 | 生产路径上的跨轨 HTTP failover / 自动重试另一轨 |
| 代码 | `Ordered` + billing selection 选轨；`runBillingFailover` 仅测试/库用 |
| 门禁 | `billing_production_boundary_test.go` 禁止生产调用图使用 `runBillingFailover` 等 |
| 审计 | G-01（2026-10-29） |

运维含义：单轨供应商故障时，业务会失败，直到重新配置或人工切换环境密钥；不要把「双轨」写成高可用 failover。
