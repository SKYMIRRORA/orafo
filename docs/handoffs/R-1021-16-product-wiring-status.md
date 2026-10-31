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
| 159 | 本流 DeletionMarker pending（Batch F） | 159_personal_conversation_deletion_marker.sql（**勿用 157**：157 锁定 rag knowledge；158=admin_tasks） |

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
| 阅读位置 / ConversationReadState | **本批已接薄切片（个人服务端+客户端）**：`155_…sql`；`PUT/GET /personal/conversations/{id}/read-state`；客户端 `PersonalAgentRuntimeClient.syncReadState`/`reportReadThrough`（deviceId + CAS，跟随时推进 tip）；工作区 tip「上次读到」+ Batch F soft jump + **Batch K when-present**；PUT 可带 relativeOffset——**仍非无条件全量硬同步** | **未宣称**：无条件全量硬同步、节点 read-state、列表未读角标、OpenAPI/generated 同步 |
| 跨设备附件原件同步 | 设计有；代码无附件同步路径 | **无薄切片**：跳过 |
| 工程内嵌投影迁离 20/40/4000 | `LEGACY_PROJECT_HISTORY_LIMITS` + `reportSanitizeConversationMetadata` 可观测截断 | **无薄迁移切片**：独立存档/个人分页已是另一条路径；全量迁离需产品切流，非本批 |

## PR5 / wave1

见 [B5](B5-conversation-history-wave1-merge.md)：仅安全测试挑入；全量合并不安全。勿要求「合完 PR5 才算 R16」。



## 客户端接线补充（2026-10-30，本批；Batch C/E/F 更新）

| 能力 | 结论 |
| --- | --- |
| 个人 read-state 钩子 | **已接**：`web/lib/orafo/personal-agent-runtime.ts` GET/PUT；`use-personal-agent-runtime` 暴露 `reportReadThrough`；`personal-agent-workspace` 在 followLatest 时上报，并展示 tip 文案。 vitest：`personal conversation read-state hooks` |
| 工程 `forkConversationThrough` → `POST …/forks` | **停**：工程内嵌投影 fork ≠ 个人 ConversationThread lineage；两边各自薄切片，不混称 |
| 个人 DELETE / fork 客户端 UI | **已接（Batch C，`090f8dd3f`）**：工作区删除确认 → `DELETE …/conversations/{id}` + CAS；已完成轮 fork CTA → `POST …/forks`（`personal_fork_prefix_v1`，零新 Run）；member 模式隐藏且 runtime 拒写。**隔离已验 (unit/mock)**；**主台未验**。见 [Batch C](2026-10-30-personal-agent-batch-C-delete-fork-ui.md) |
| member vs personal 边界 | **已接（Batch D，`2577f3479`）**：`personal-member-boundary` 围栏；个人私写拒写。**隔离已验 (unit/mock)**；**主台未验** |
| 硬滚动同步 / relativeOffset 恢复 | **Batch K+L+N**：when-present tip-ahead + tip-not-ahead restore + **Batch N unconditional open-path planner**（tip-ahead OR relative-offset；umbrella `data-unconditional-*`）；**Batch P** continuous same-seq PUT + honesty.**仍非**跨设备/主台全量硬同步完成；DeletionMarker cron 仍 residual |
| DeletionMarker pending 写入 | **已接薄切片（Batch F，mig 159）**：DELETE 同事务写 `personal_conversation_deletion_markers`（`processing_state=pending`）；客户端 `knownDeletions` 会话内 soft refuse。**隔离已验**（harness PG + unit）。**未宣称**异步清理 / 导出撤权 / outbox 扫墓 |
| 跨设备附件 / 20·40·4000 迁离 / DeletionMarker 异步 / 节点删·fork | **Batch H+I+J+M**：async cleanup 空 refs（`ran_empty`）+ export revoke export-kind（`ran_refs`）+ outbox tombstone outbox-kind（`ran_refs`）+ **mixed-kind 诚实态**（`partial`/`refused`/`error`/`empty`，inspect 不 done）。**仍非** cron 全链路；**仍非**节点删·fork。**Batch K+L+N**：when-present + tip-not-ahead restore + unconditional open-path（隔离 unit）；跨设备/主台全量仍 residual；连续 persist product-complete 仍 residual |

**R-1021-16 诚实状态（Batch F）**：服务端个人删除 / read-state / fork、客户端 read-state 钩子、**个人删+fork UI**、member 边界、**soft jump + relativeOffset PUT**、**DeletionMarker pending（159）** 已齐（隔离/unit/PG）。余下明确大项：硬滚动 auto sync、DeletionMarker 异步全链路、节点删/fork、附件同步、迁离 20/40/4000、主台双账号验收。见 [Batch F](2026-10-30-personal-agent-batch-F-soft-jump-deletion-marker.md) / [Batch E ledger](2026-10-30-personal-agent-batch-E-ledger.md)。

## 本轮交付

- 本文档：接线 vs 剩余对照（含本批 fork 薄切片与删除/阅读/附件/全量迁移 blocker）
- `conversation-history.ts`：`LEGACY_PROJECT_HISTORY_LIMITS` + `reportSanitizeConversationMetadata`；**本批** `forkConversationThrough`（仅工程内嵌）
- 未完成清单 §3 / §26 与品牌交接同步

本批另交：个人同步删除（154）、read-state（155）、个人 ConversationThread fork lineage（156 + POST forks）、**客户端 read-state 钩子**（GET/PUT + tip 提示）。Batch C/D 另交：**个人删确认+fork UI**、member 边界（隔离 unit；主台未验）。不冒充：DeletionMarker 异步清理、节点删除/fork、历史自动合并前缀、硬滚动同步、主台验收、跨设备附件、迁离 20/40/4000、工程 forkConversationThrough 冒充 POST forks。

## Personal-agent Batch G note (2026-10-31 Asia/Singapore)

- Hard-scroll: soft-jump copy honesty only — **自动硬滚动未就绪**; do not claim hard sync.
- DeletionMarker: mig **159** pending retained; async/export/outbox honesty states only (not workers).
- Node delete/fork: refuse/confirm headers on personal surfaces only — **禁假硬删**; no `conversation-history*` edits.
- Prefs: mig **160** + GET/PUT `/api/v1/personal-agent/preferences` (`personalMemoryEnabled`) for mem-2; see Batch G handoff.
- Labels: **隔离已验** vs **主台未验**. No five-tier fake upgrade.

## Personal-agent Batch H note (2026-10-31 Asia/Singapore)

- Chose **B** DeletionMarker async cleanup thin worker over **A** hard-scroll (product still soft-only tip; auto hard sync residual).
- `ProcessPersonalDeletionMarkerOnce`: claim pending empty `affected_refs` with `FOR UPDATE SKIP LOCKED` → processing → done (`ran_empty`). No new mig (159 schema enough; next free ≥161 unused).
- Export revoke / outbox tombstone remain `not_ready`. Full chain not claimed.
- Labels: **隔离已验** vs **主台未验**. No five-tier fake upgrade.

## Personal-agent Batch I note (2026-10-31 Asia/Singapore)

- Chose **B** DeletionMarker **export revoke** thin worker over **A** hard-scroll (product still soft-only tip; auto hard sync residual).
- `ProcessPersonalDeletionMarkerExportRevokeOnce`: claim pending export-kind-only `affected_refs` with `FOR UPDATE SKIP LOCKED` → processing → done (`ran_refs`, `backup_expiry_status=export_refs_revoked`). No new mig (159 schema enough; next free ≥161 unused).
- Outbox tombstone remains `not_ready` (outbox/mixed refs stay pending). Full chain not claimed.
- Labels: **隔离已验** vs **主台未验**. No five-tier fake upgrade.
- Feat `96217c360`; handoff `2026-10-31-personal-agent-batch-I-export-revoke.md`.

## Personal-agent Batch J note (2026-10-31 Asia/Singapore)

- Chose **B** DeletionMarker **outbox tombstone** thin worker over **A** hard-scroll (product still soft-only tip; auto hard sync residual).
- `ProcessPersonalDeletionMarkerOutboxTombstoneOnce`: claim pending outbox-kind-only `affected_refs` with `FOR UPDATE SKIP LOCKED` → processing → done (`ran_refs`, `backup_expiry_status=outbox_refs_tombstoned`). No new mig (159 schema enough; next free ≥161 unused).
- Mixed refs stay pending. Full chain / cron dispatch not claimed. Hard-scroll auto sync residual (A).
- Labels: **隔离已验** vs **主台未验**. No five-tier fake upgrade.
- Feat `6814b6a57`; handoff `2026-10-31-personal-agent-batch-J-outbox-tombstone.md`.

## Personal-agent Batch K note (2026-10-31 Asia/Singapore)

- Shipped **bounded hard-scroll when-present** auto sync (tip-ahead + DOM element -> one-shot rAF); soft jump CTA kept.
- `data-sync` honesty advances only with behavior (`hard-scroll-when-present` / `awaiting-element` / `applied`); never claim global hard sync complete.
- Not unconditional full hard sync. DeletionMarker mixed/cron full chain still residual. No new mig (157-160 locked; >=161 unused).
- Labels: **隔离已验** vs **主台未验**. No five-tier fake upgrade.
- Feat SHA / handoff `2026-10-31-personal-agent-batch-K-hard-scroll.md` (confirm `git log -1`).

## Personal-agent Batch L note (2026-10-31 Asia/Singapore)

- Chose **A** relativeOffset restore when tip NOT ahead over **B** DeletionMarker mixed-kind honesty.
- Helpers: `planRelativeOffsetRestore` / `scheduleRelativeOffsetRestore` / `measureTurnRelativeOffset`; workspace restore effect + honesty banner; tip-ahead path still `relativeOffset:0`.
- `data-sync` honesty: `relative-offset-restore` / `relative-offset-restore-awaiting` / `relative-offset-restore-applied`. Never claim global hard sync complete.
- Mixed-kind DeletionMarker honesty shipped in Batch M (was Option B residual). No new mig (157-160 locked; >=161 unused).
- Labels: **隔离已验** vs **主台未验**. No five-tier fake upgrade.
- Feat SHA `5b9a51238`; handoff `2026-10-31-personal-agent-batch-L-relative-offset-restore.md` (confirm `git log -1`).

## Personal-agent Batch M note (2026-10-31 Asia/Singapore)

- Shipped DeletionMarker **mixed-kind honesty** thin slice (L residual Option B): classify + client honesty envelopes + harness `InspectPersonalDeletionMarkerMixedKindOnce`.
- Mixed export+outbox → `partial` residuals, stay `pending`; unknown → `refused`; unreadable → `error`; empty → `empty`. Never advances to done / full-chain / cron.
- H/I/J kind-only workers still skip mixed. `deletionMarkerClaimsFullChain` requires `ran_*` on all three paths (partial does not count).
- No new mig (157-160 locked; >=161 unused). Bypass residuals: unconditional hard sync / continuous scroll-persist / node hard delete.
- Labels: **隔离已验** vs **主台未验** (主台 dual-account WAITING). No five-tier fake upgrade.
- Feat SHA / handoff `2026-10-31-personal-agent-batch-M-mixed-kind-honesty.md` (confirm `git log -1`).

## Personal-agent Batch N note (2026-10-31 Asia/Singapore)

- Shipped **unconditional open-path hard sync** thin slice: `planUnconditionalHardSync` unifies tip-ahead (K) and relative-offset restore (L); when-present apply; awaiting if DOM missing; soft jump CTA kept.
- Umbrella honesty: `data-unconditional-hard-sync` / `data-unconditional-path` / `data-unconditional-sync` (`unconditional-hard-sync` | `…-awaiting` | `…-applied`). Never claim cross-device / main-desk sync complete.
- Continuous scroll-persist: `planContinuousScrollPersist` + light onScroll debounce only; same-seq PUT gate may refuse — not product-complete.
- No new mig (157-160 locked; >=161 unused). Node hard delete 另批. DeletionMarker cron / full-chain still residual.
- Labels: **隔离已验** vs **主台未验** (dual-account WAITING). No five-tier fake upgrade.
- Feat SHA / handoff `2026-10-31-personal-agent-batch-N-unconditional-hard-sync.md` (confirm `git log -1`).

Batch O note (2026-10-31 Asia/Singapore)

- Shipped **node conversation sync-tombstone hard-delete thin slice**: mig **161** (`deleted` / `deletion_epoch` / `deleted_at`); harness `DeleteNodeConversation` CAS on `revision`; HTTP DELETE returns honesty envelope (`syncTombstone=applied`; DeletionMarker / async / export / outbox / cron / fullChain = `not_ready`).
- Gates: ReadOnly includes `c.deleted`; list snapshot `deleted=false`; archive/GET/original refuse `NODE_CONVERSATION_DELETED` (409).
- Client honesty: `personal-node-boundary` kind=`thin` + `data-node-hard-delete=sync-tombstone`. Fork still refuse. Do **not** edit conversation-history* (mod-3).
- **Not claimed:** node DeletionMarker table/cron, async full-chain, dual-account / 主台 cross-device sync (WAITING).
- No payment / G-04 / Decision / GPU / image / Meter / mem-2 UI. No push.
- Labels: **隔离已验** vs **主台未验** (dual-account WAITING). No five-tier fake upgrade.
- Feat SHA / handoff `2026-10-31-personal-agent-batch-O-node-hard-delete.md` (confirm `git log -1`).

## Personal-agent Batch P note (2026-10-31 Asia/Singapore)

- Shipped **continuous scroll-persist same-seq PUT** thin slice: `shouldSkipSameSeqReadStatePut` allows relativeOffset/anchor update when lastReadSeq unchanged; true duplicates / local-ahead skip; `ReportReadThroughResult` honesty (`empty`/`skipped`/`applied`/`conflict`/`error`).
- Workspace: 280ms debounce + `data-continuous-scroll-persist=*`; light status note. Tip-ahead / followLatest still empty (planner).
- Conflict: remote_ahead stops without overwrite; same-seq different offset retries CAS PUT.
- **Not claimed:** DeletionMarker cron/full-chain, dual-account / desk cross-device sync (WAITING), node fork, mem-2 UI.
- **No mig 162** (relative_offset schema already present). No payment / G-04 / Decision / GPU / image / Meter. No push.
- Labels: **isolation verified** vs **desk not verified** (dual-account WAITING). No five-tier fake upgrade.
- Feat SHA / handoff `2026-10-31-personal-agent-batch-P-continuous-scroll-persist.md` (confirm `git log -1`).

## Personal-agent Batch Q note (2026-10-31 Asia/Singapore)

- Shipped **node conversation sync-fork thin slice**: mig **162** (`source_conversation_id` uuid FK + fork_through_* + digest + request_id); harness `ForkNodeConversation` idempotent; digest `node_fork_prefix_v1`; HTTP POST `/node-conversations/{threadID}/forks` returns honesty (`syncFork=applied`; DeletionMarker / async / export / outbox / cron / fullChain = `not_ready`).
- Client honesty: `personal-node-boundary` fork kind=`thin` + `data-node-fork=thin-prefix`. Residual refuse string for full-chain pretend. Do **not** edit conversation-history* (mod-3) / mem-2.
- **Not claimed:** node DeletionMarker table/cron, async full-chain, dual-account / 主台 cross-device sync (WAITING).
- No payment / G-04 / Decision / GPU / image / Meter. No push of 159+160+161+162.
- Labels: **隔离已验** vs **主台未验** (dual-account WAITING). No five-tier fake upgrade.
- Feat SHA / handoff `2026-10-31-personal-agent-batch-Q-node-fork.md` (confirm `git log -1`).

## Personal-agent Batch R note (2026-10-31 Asia/Singapore)

- **PARKED CLEAR-by-inventory** (docs-only). No feat / no new mig / no push.
- Scanned post-Q honest reds: no personal-agent-owned local thin slice outside 禁区 / WAITING.
- **CLEAR K–Q** (isolation; 主台未验): K `edfeb7772` · L `dfa15c925` · M `2506e5599` · N `4689858cc` · O `008159066` · P `e77a15c78` · Q `daf67b42b`.
- **Blockers parked:** DeletionMarker cron/async full-chain 禁假升; dual-account / 跨设备 / 主台 full hard sync **WAITING** (**no** agent-33 tip/steps fabricated); mem-2 UI / conversation-history* 勿碰; 跨设备附件 WAITING; 20/40/4000 无薄切片; payment/G-04/Decision/GPU/image/Meter out of scope; mig 159–162 do not push.
- Labels: K–Q **隔离已验** vs **主台未验** (dual-account WAITING). No five-tier fake upgrade.
- Handoff `2026-10-31-personal-agent-batch-R-parked-clear-inventory.md` (confirm `git log -1`).

## Personal-agent Batch S note (2026-10-31 Asia/Singapore)

- **Dual-account desk checklist** + local harness re-PASS; **push unlocked** (admin) for mig **159–162** + Series K–Q tips; merge-train careful.
- Live dual-account browser verdict owned by **agent 33** → status **WAITING-33-live** / 主台未验 until 33 returns. This note does **not** claim dual-account GREEN.
- Local Batch S evidence: `go test` harness (deletion/fork/node) exit 0; httpapi preferences/personal exit 0; vitest 6 files / 131 PASS (deletion-marker, hard-scroll, member-boundary, memory-prefs, node-boundary, runtime).
- **Still not claimed:** DeletionMarker cron / async full-chain; mem-2 UI; conversation-history*; payment/G-04/Decision/GPU/image/Meter; desk GREEN without 33.
- Labels: K–Q + S local **隔离已验**; dual-account **WAITING-33-live**. No five-tier fake upgrade.
- Handoff `2026-10-31-personal-agent-batch-S-dual-account-desk.md` (confirm `git log -1`).
