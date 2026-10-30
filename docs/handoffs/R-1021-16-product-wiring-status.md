# R-1021-16 产品接线状态（诚实审计）

时间：2026-10-30，Asia/Singapore。基线：origin/master 上续接；工作树 `fix/finish-deferred-20261030`（本批 tip 见 git log）。

关联设计：[conversation-cache README](../design/2026-10-21-conversation-cache/README.md)、各 R-1021-16 交接、[B5 wave1 合并说明](B5-conversation-history-wave1-merge.md)。

## 迁移编号和解（2026-10-30）

| 编号 | 归属 | 说明 |
| --- | --- | --- |
| 153 | **orafo5 / C-02 预留**（peer tip `8e264a102` on `fix/backend-module-defects-followup-2026-10-30`） | `153_account_starred_skill_ids.sql`：`account_preferences.starred_skill_ids`。**本分支不引入、不覆盖该文件** |
| 154 | 本流 R-1021-16 个人删除闸门 | 原误用 153 的 `personal_conversation_deletion.sql` 已 `git mv` → `154_personal_conversation_deletion.sql`，与 C-02 并存 |
| 155 | 本流 ConversationReadState | `155_personal_conversation_read_state.sql` |
| 156 | 本流 ConversationThread fork lineage | `156_personal_conversation_fork.sql`（见下） |

核对：origin/master 最高迁移为 152；本工作树磁盘仅有 154/155/156（无 153 文件）。peer stash/分支上的 C-02/D5-01 文件保持不动。

## 已接线（勿再写成「只定规则 / 未实现」）

| 能力 | 证据位置 | 备注 |
| --- | --- | --- |
| 个人会话游标分页 / 搜索页 | `backend/internal/harness/personal_history.go` `PersonalConversationsPage`；`web/lib/orafo/personal-agent-runtime.ts` `nextConversationsCursor` / `olderTurnsCursor` | 旧 `PersonalConversations` LIMIT 100 仍为兼容辅助，不是唯一列表路径 |
| 节点会话归档 / 归档筛选列表 | `NodeConversationsArchivePage`、`node_conversation_history.go` archive_filter；迁移 134/137 等 | 归档 ≠ 删除 |
| 节点历史搜索 / 导出 | R-1021-16-node-transcript-export / node-conversation-archive 交接与对应实现 | 导出有轮数/体积上限 |
| 服务器草稿与冲突保留 | wave1 已验项；主线已有 G1/G2 语义 | PR5 全量合并按 B5 跳过 |
| 晚结算 / 目标删除后回执篱笆 | B5 cherry-pick `node_conversation_adversarial_test.go` | 非完整 PR5 |
| 个人会话 fork（sourceThreadId / forkThroughSeq） | `156_personal_conversation_fork.sql`；`personal_fork.go`；`POST /personal/conversations/{id}/forks`；会话 JSON 暴露 lineage | 前缀引用不复制 turns；非节点 |
| 个人会话逻辑删除 + deletionEpoch 写入闸门 | `154_personal_conversation_deletion.sql`；`personal_deletion.go`；`DELETE /personal/conversations/{id}`；`CreatePersonalTurn` 拒删后新写 | 非 DeletionMarker 全链路；节点未接删除 |

## 未接线 / 大项（诚实剩余）

| 能力 | 现状 | 风险 / 本批结论 |
| --- | --- | --- |
| 会话删除 + deletionEpoch（个人同步闸门） | **本批已接**：迁移 `154_personal_conversation_deletion.sql`（`deleted`/`deletion_epoch`/`deleted_at`）；`DELETE /personal/conversations/{id}` + `expectedRevision` CAS；`CreatePersonalTurn` 同锁拒新写；列表/快照/`PersonalConversation` 过滤已删 | **未宣称**：DeletionMarker 异步清理、导出撤权、outbox 扫墓、节点会话删除、跨设备拒传。节点仍仅 `archived` |
| 从已完成轮 fork（服务端 ConversationThread） | **本批已接薄切片（个人）**：`156_personal_conversation_fork.sql`（`source_conversation_id`/`fork_through_turn_id`/`fork_through_seq`/`fork_source_digest`）；`POST /personal/conversations/{id}/forks`（requestId/throughTurnId/expectedSourceDigest）；服务端重算前缀 digest；进行中边界 409；**零新 Run**；不复制 turn 行（前缀引用，客户端可读来源 GET） | **未宣称**：节点 fork、历史页自动合并前缀、ContextManifest、可执行队列复制 |
| 从已完成轮 fork（工程内嵌投影） | **本批已接薄切片**：`forkConversationThrough(project, cardId, throughCount)` —— 归档当前头，新头复制至已完成 agent 轮前缀；无 lineage 字段、无服务端 API、不碰 canvas UI | 勿与设计 ConversationThread fork 混称为已上线 |
| 阅读位置 / ConversationReadState | **本批已接薄切片（个人）**：`155_personal_conversation_read_state.sql`；`PUT/GET /personal/conversations/{id}/read-state`；按 deviceId CAS；不碰会话 `updated_at`/`lastTurnAt`；跨设备 tip=`tipLastReadSeq`（各设备 max） | **未宣称**：客户端钩子、硬滚动同步、节点会话 read-state、ConversationThread 通用表 |
| 跨设备附件原件同步 | 设计有；代码无附件同步路径 | **无薄切片**：跳过 |
| 工程内嵌投影迁离 20/40/4000 | `LEGACY_PROJECT_HISTORY_LIMITS` + `reportSanitizeConversationMetadata` 可观测截断 | **无薄迁移切片**：独立存档/个人分页已是另一条路径；全量迁离需产品切流，非本批 |

## PR5 / wave1

见 [B5](B5-conversation-history-wave1-merge.md)：仅安全测试挑入；全量合并不安全。勿要求「合完 PR5 才算 R16」。

## 本轮交付

- 本文档：接线 vs 剩余对照（含本批 fork 薄切片与删除/阅读/附件/全量迁移 blocker）
- `conversation-history.ts`：`LEGACY_PROJECT_HISTORY_LIMITS` + `reportSanitizeConversationMetadata`；**本批** `forkConversationThrough`（仅工程内嵌）
- 未完成清单 §3 / §26 与品牌交接同步

本批另交：个人同步删除（154）、read-state（155）、个人 ConversationThread fork lineage（156 + POST forks）。不冒充：DeletionMarker 异步清理、节点删除/fork、历史自动合并前缀、客户端读位钩子、跨设备附件、迁离 20/40/4000。
