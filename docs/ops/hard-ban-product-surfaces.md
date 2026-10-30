# 硬禁产品面回归锁（deferred bans）

以下行为 **禁止**作为新产品默认能力实现：

1. **自动 DAG / 无人确认媒体生产环** — 媒体须 `user_confirmed_media` + 独立 mediaLimits + 报价确认
2. **Experiment 自动 publish** — experiment 仅样本/接受路径，不自动发布定义
3. **跨作者 ACL 绕过** — 已有 PG 测拒绝 cross-author 读
4. **无合同全自动媒体闭环** — 见 `creativeteam-vs-media-factory.md`

CI / 包测：`creativeteam` media 校验、`drama` media_catalog Available+sideEffect、agent_media PG cross-author、experiment 接受路径既有测。本文件为 ops 权威声明；缺失时补回归而非实现禁面。

审计：hard-ban（2026-10-30 follow-up）。
