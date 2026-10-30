# R-1021-16 产品接线状态（诚实审计）

时间：2026-10-30，Asia/Singapore。基线：`85040474`（origin/master）。工作树：`fix/finish-deferred-20261030`。

关联设计：[conversation-cache README](../design/2026-10-21-conversation-cache/README.md)、各 R-1021-16 交接、[B5 wave1 合并说明](B5-conversation-history-wave1-merge.md)。

## 已接线（勿再写成「只定规则 / 未实现」）

| 能力 | 证据位置 | 备注 |
| --- | --- | --- |
| 个人会话游标分页 / 搜索页 | `backend/internal/harness/personal_history.go` `PersonalConversationsPage`；`web/lib/orafo/personal-agent-runtime.ts` `nextConversationsCursor` / `olderTurnsCursor` | 旧 `PersonalConversations` LIMIT 100 仍为兼容辅助，不是唯一列表路径 |
| 节点会话归档 / 归档筛选列表 | `NodeConversationsArchivePage`、`node_conversation_history.go` archive_filter；迁移 134/137 等 | 归档 ≠ 删除 |
| 节点历史搜索 / 导出 | R-1021-16-node-transcript-export / node-conversation-archive 交接与对应实现 | 导出有轮数/体积上限 |
| 服务器草稿与冲突保留 | wave1 已验项；主线已有 G1/G2 语义 | PR5 全量合并按 B5 跳过 |
| 晚结算 / 目标删除后回执篱笆 | B5 cherry-pick `node_conversation_adversarial_test.go` | 非完整 PR5 |

## 未接线 / 大项（诚实剩余）

| 能力 | 现状 | 风险 |
| --- | --- | --- |
| 会话删除 + DeletionMarker / deletionEpoch | 设计有；`personal_agent_conversations` 无 status/deleted 列；无删除 API | 半成品会假完成；晚写复活风险见设计 §14 |
| 从已完成轮 fork | 设计有；无产品入口 | 需 sourceThreadId / forkThroughSeq |
| 阅读位置 / ConversationReadState | 设计有；未落库 | — |
| 跨设备附件原件同步 | 设计有；未实现 | — |
| 工程内嵌投影截断 | `web/lib/orafo/conversation-history.ts`：20 话题、每话题 40 条、每条 4000 字、合计 20 万字符 | 整话题丢弃；本轮增加 `reportSanitizeConversationMetadata` 暴露 `truncated` / `droppedTopics`，**不**宣称已迁独立存档 |

## PR5 / wave1

见 [B5](B5-conversation-history-wave1-merge.md)：仅安全测试挑入；全量合并不安全。勿要求「合完 PR5 才算 R16」。

## 本轮交付

- 本文档：接线 vs 剩余对照
- `conversation-history.ts`：导出限额常量 + sanitize 报告（截断可观测）
- 未完成清单 §3 / §26 与品牌交接同步

不冒充删除/fork/阅读位置已上线。
