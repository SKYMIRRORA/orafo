# ORAFO 执行协议详细设计

2026-10-18。状态为可评审协议草案，未实施。SQL、JSON 和伪代码用于规定实现约束，不是已执行的迁移。本轮重新核对了个人智能体 v1、CLI 0.2 和当前 Go 源码，未启动服务、测试或付费请求。

> 基线采样为 `source-baseline-v2.json` 的 2026-10-18 06:22:02 UTC（新加坡时间 14:22:02）。06:31 UTC 的并行变更已出现新的 Harness PersonalAgent、个人 owner 授权及 personalRun 编译分支；原 SavePersonalAgent 已转为 forbidden，GET 改为拼接新 profile/memory。下文个人整文 CAS 指兼容基线，不代表最新保存路径。该在建个人后端分支未在本轮运行验证；本稿不据此推断其全部实现状态，漂移以主文清单为准。

本文取代 [01](01-agent-harness.md) 中过于概括的“步骤固定先模型再工具”“增加 epoch 即可恢复”等表述。Go 是唯一后端，Temporal 是唯一持久调度；不新增任务主权。完整通用 Agent 平台仍属 R6，本协议不解冻 R1 的渲染、首帧视频、成片和扣分边界。

## 1. 对上一版方案的反证

| 上一版不足 | 可构造的反例 | 本版选择与代价 |
|---|---|---|
| 先编译再执行，未定义准入点 | 编译后用户删除来源，旧输入仍发送 | 编译只产生候选 ExecutionSpec；派发前事务重新准入。代价是重读与冲突重编译 |
| epoch 防止旧 worker 产生效果 | worker 获得发送许可后挂起，取消后恢复发包 | epoch 只约束本地准入/推进；已承诺发送列为在途。代价是必须向用户解释这段不确定窗口 |
| Step 统一经过 LLM 再工具 | 调整字号也要模型，模型提出重复工具后再次执行 | Step 按 kind 选择执行器，模型请求和工具效果分别计量。代价是显式规划/类型验证 |
| checkpoint 足以重建恢复 | 首次 unknown 快照不更新，后续 Attempt 已成功 | 以当前 Attempt、票据和领域命令结果折叠恢复；checkpoint 仅定位。代价是恢复读取更多记录 |
| 新 epoch、新 Workflow 就能接管旧运行 | 旧 v1 worker 不识别 epoch，仍能写 Run 或派发 | 新协议仅接管支持 fence 的执行；旧版本必须排空/维护迁移或建立关联核对任务 |
| 同一个事务写所有状态 | 文件落盘、远端生成、领域命令和 Run 属于不同提交点 | 每段显式 intent、稳定身份与结果重收；不声称跨网络原子性 |

## 2. 当前实现基线与硬约束

| 当前事实 | 当前路径与行 | 对设计的限制 |
|---|---|---|
| 兼容基线的个人资料与任务回执整份 CAS；新保存路径已在并行替换 | `backend/migrations/082_personal_agent.sql:1`，主键 `(workspace_id,user_id)`；基线 `backend/internal/data/personal_agent.go:140`、`:166` | 旧行号描述采样实现，不能据此调用当前已 forbidden 的保存方法。PersonalAgentTask 是个人工作日志，不能因其 completed 字段声称媒体已生成或用户已采用 |
| 刷新任务只转 unknown，不重派 | `web/lib/orafo/personal-agent.ts:128`、`:136` | 继续读取原 Run，不把日志变成第二执行器 |
| CLI 保留原身份、未知写入不重试 | `packages/cli/src/client.mjs:419`、`:435`、`:491`；`packages/cli/src/workflows.mjs:139`、`:158` | CLI 的 wait 是观察，不等于恢复执行；新接口必须返回原 command/run/effect 身份 |
| Run 12 态；终态受保护 | `backend/internal/harness/types.go:13`、`:31` | 新细状态属于 Step/Effect，不继续增加 UI 运行状态 |
| Attempt 主键和唯一步号 | `backend/migrations/002_runtime.sql:21`，`PRIMARY KEY(operation_id)`、`UNIQUE(run_id,step)` | 不能把多个 ModelAttempt 直接塞进旧 Attempt；旧记录需专用适配 |
| 输入/出箱/事件有去重约束 | 同迁移 `:9`、`:13`、`:17`，分别 `UNIQUE(run_id,seq)`、message_id 主键、`UNIQUE(run_id,kind,message_id)` | 不改变旧身份；新 epoch 出箱需扩展投递目标字段 |
| 预算与检查点绑定 Attempt | 同迁移 `:26`、`:30`，预算 operation_id 为外键主键，checkpoint 主键 `(run_id,step)` | 当前预算不是积分账本；不能据其状态直接退款 |
| plan/task/generation 有既有主权 | `backend/migrations/013_production_plans.sql:1`、`:8`、`:13` | plan.run_id 唯一；task `(plan_id,local_id)` 唯一；task_runs 主键 `(task_id,generation)` 且 run_id 唯一 |
| 每代产物最多一份归档结果 | 同迁移 `:20`，`UNIQUE(task_id,generation)` | 一个结果可含多个 refs；不能为每个文件再创建一个 task |
| 领域命令有持久请求与结果 | `backend/migrations/001_core.sql:31`；`backend/internal/data/commands.go:190` | commands.id 为 UUID 主键，request_hash 防同 ID 不同意图，result 是领域提交真源 |
| 接管与派发有特定锁顺序 | `backend/internal/harness/repository.go:502`；`backend/internal/harness/creative_decision_runtime.go:98`；`backend/internal/data/commands.go:66` | 不能在持 Run 锁时外调 CommandService 取得 project 锁 |
| 外部票据早于下载保存 | `backend/internal/harness/media_receipts.go:17`、`:63` | 保留原 provider job 与配置，不用新默认模型恢复旧请求 |
| checkpoint 首次写后不覆盖 | `backend/internal/harness/repository.go:894` 的 `ON CONFLICT DO NOTHING` | 新恢复不能把首次 accepted/unknown 快照当最新结算 |
| Workflow 有关闭恢复静态风险 | `backend/internal/workflows/creative.go:31`、`:124`；`backend/internal/harness/repository.go:330`、`:351`；`backend/internal/harness/http.go:741`、`:743` | 256 轮后 interrupted 并关闭，resume 仅 signal，NotFound 出队。此为待复现风险，未声称已确认故障 |

新增设计必须保留旧 `run-step-0001`、原领域回执和原请求摘要，不能根据当前配置补造历史 ExecutionSpec。

## 3. 聚合根、基数和身份

### 3.1 唯一事实主权

| 聚合/记录 | 拥有的事实 | 事务外只允许做什么 |
|---|---|---|
| ProductionPlan + ProductionTask | 目标、计划修订、分工、generation、依赖和接管 | UI/Agent 读取投影，TaskAssignment 只是该 task 的扩展契约 |
| Runtime Run | epoch、控制序号、当前执行状态与合法推进权 | Temporal 通过 Activity 提交转换，客户端不自行判完成 |
| StepExecution / EffectReceipt | 这一步的冻结输入、发送承诺、原票据、结果与登记进度 | 供应商观测可追加；不能直接修改作品 |
| Project + commands | 正文、关系、素材登记、采用、时间线、修订和领域结果 | 执行器以稳定 commandId 请求，不直接 UPDATE 作品表 |
| ExecutionBudgetRoot | 已授权数量的划拨、预留、未知与消耗 | 不冒充会员余额或供应商账单 |
| PersonalAgent | 用户配置、显式偏好和最近任务回执 | 引用 Run 事实，不批准或恢复执行 |

不新建另一种带 running/completed 的长期 TaskIntent 任务。`intentId` 是不可变意图回执身份，记录用户请求、主体、目标和处理结果；它关联已有任务/Run，而非取代它们。

### 3.2 基数必须可由数据库验证

| 关系 | 约束 |
|---|---|
| 用户意图 → 准入回执 | 1 → 0..1；回执为 rejected / new_execution / control / deterministic_command 之一 |
| new_execution 回执 → 根计划或独立 Run | 恰为一种；明确多目标先归入同一 ProductionPlan，不隐式创建多个无主根任务 |
| ProductionPlan → PlanRevision | 1 → 1..N；`(plan_id,revision)` 唯一，旧修订不可覆盖 |
| ProductionTask → generation → 子 Run | 1 → 1..N → 恰 1；复用 production_task_runs；一个 Run 不属于两个任务代次 |
| Run → ExecutionEpoch | 1 → 1..N；epoch 是协调执行代次，不是任务新意图或新的供应商请求 |
| Run → StepExecution | 1 → 0..N；协调 Run 可以没有模型 Step；旧 Step 只复用已提交结果，不改冻结输入 |
| StepExecution → ModelAttempt | 1 → 0..N；确定性 Step 为 0，纠错请求是新的 attempt，不覆写旧请求 |
| ModelAttempt → 模型提交 EffectReceipt | 1 → 恰 1；文字模型同样可能计费，模型请求不能逃出副作用记录 |
| ModelAttempt → ToolCallProposal | 1 → 0..K；完整响应结算后才解析；proposal 不等于工具准入 |
| StepExecution → 工具 EffectReceipt | 1 → 0..N；直接领域工具不需要先有 ModelAttempt |
| EffectReceipt → 观测/登记产物 | 1 → 0..N；同一观测去重；每个 outputSlot 的登记身份固定 |

`intentId`、`planId`、`taskId`、`runId`、`stepId`、`modelAttemptId`、`operationId`、`sendGrantId`、`receiptObservationId`、`applicationId`、`recoveryId` 各自独立，不互借字段名。Task generation 和 Run epoch 都为正整数，但不能代替任一个 UUID。

新 Step 使用唯一键 `(run_id,plan_revision,logical_step_key)`；已完成步骤跨计划复用用 `reused_from_step_id` 引用。Effect 使用 `(step_id,effect_slot)` 唯一，slot 来自冻结 recipe/工具提案身份，不能只用参数 hash，避免两张相同提示词的授权图片被错误合并。

选择独立身份而非把所有东西编码为 run-step-number，使纠错、并行工具与登记恢复可分别计量；代价是多表关联和 API 必须返回完整关联身份。

## 4. ExecutionSpec 与短事务边界

Run 固定 Assignment、DefinitionLock、最大 Scope、总预算和契约版本。ExecutionSpec 固定一个 Step 的 typed input、readSet、writeSet、目标修订、上下文/Prompt/工具版本、路由、策略、来源 digest 和预算子额。

preflight/预览/影子编译只产出候选 spec 与发现的版本，不预留预算、不颁发发送许可、不批准采用。准入须重查当前身份、停止意图、撤销、版本、范围和预算，成功后才持久化 admitted spec。长编译在事务外进行，事务内只比较观测的版本；发生变化就重新编译，禁止持数据库锁等待模型或下载。

| 事务 | 一次提交的完整写集 | 提交前禁止发生 |
|---|---|---|
| T0 AdmitStep | 步骤准入回执（引用原根意图）、Step、ExecutionSpec 引用、初始事件、需要的 outbox | 供应商提交、作品应用 |
| T1 PrepareEffect | 不变请求及 hash、Effect prepared、预算预留、资源申请引用、事件 | 网络写入 |
| T2 SendCommit | 唯一 send grant、epoch/controlSeq fence、send_committed、额度消耗转换、事件 | 由该 grant 发出的请求 |
| T3 ObserveReceipt | 原始观测去重、原票据或 resultRef、用量确定性、隔离标记、事件/outbox | 新效果、新采用 |
| T4 DomainApply | 当前 fence 检查、领域修改/修订、commands.result、domain_events、应用结果 outbox | 向 Run 宣称领域已提交 |
| T5 CollectDomainResult | commandId/result digest、application 登记、Step 可推进性、父级通知 outbox | 重复领域应用 |
| TC Cancel | 停止 barrier、controlSeq、取消回执、在途 grant 快照、通知 outbox | 承诺远端退款或停止 |

文件 bytes 不在上述数据库原子性内。先写临时文件、同步并验证摘要，再保存 resultRef；未被数据库引用的完整文件可作为孤儿清理。数据库已有 resultRef 却文件缺失时进入 result_lost，不允许把它当未生成再派发。

### 4.1 新路径的锁偏序

以下为新协议路径的强制偏序，不宣称旧适配器已经全量满足。锁集先确定、同级按规范化 ID 排序，读到新增依赖时放弃事务并重新收集，不能倒序补锁。

1. L0 执行预算根和资源配额，按 `(namespace,id)` 排序；没有数量变动的事务不取。
2. L1 已声明的领域父级/production advisory 锁，按 ID 排序；保留现有 domain bridge 的 parent-before-project。
3. L2 projects 按 ID；再 membership/credential；再 branch。禁止依赖 JOIN 的执行计划猜测多行锁顺序。
4. L3 definition/skill/prompt/撤销行，再 memory-project fence 和 memory 行；稳定来源依靠 project 锁与修订比较，必要来源锁排序。
5. L4 command identity（领域命令需要时）→ task → Run → Step → Effect/application，分别按 ID 排序。
6. L5 领域目标行和修订写入，按 `(resource_type,id)` 排序；事件/outbox 只追加。

领域普通命令不触达 Run，仍走其原有子序列。新内部 EffectApplicationBridge 在 CommandService 内按该顺序取得 Run fence；调用方不能先锁 Run 再调用 Execute。取消先只锁 task/Run 写 barrier，不在同事务倒取项目或配额；清理预留另用按完整偏序的幂等事务。

只记录旧回执的 T3 不回头取得项目锁，不调用 CommandService；如需根据当前权限决定展示，在事务外/后续投影读取。旧回执保存是审计事实，不代表允许向当前用户泄露私密内容。

个人资料继续 membership → personal_agents 的独立 CAS 事务。不能在持个人资料锁时执行模型、取得 Run/作品锁；执行结果通过引用异步进入最近任务投影。

选择显式偏序而非 SERIALIZABLE 自动解决全部问题，因为序列化隔离也不能撤销网络副作用。代价是新增 adapter 必须声明锁集，死锁/序列化重试仅限尚未提交副作用的数据库事务。

## 5. Dispatch 协议与幂等规则

Effect 包含两个正交状态，防止“网络成功”和“作品提交”被一个 succeeded 覆盖。

| dispatchState | 可确定事实 | 允许出口 |
|---|---|---|
| prepared | 完整请求已封存，未颁发 send grant | send_committed / not_sent |
| send_committed | 已颁发一次发送承诺，网络是否到达可能未知 | acknowledged / unknown / not_sent / resolved |
| acknowledged | 原供应商接单票据已持久化 | 原票据查询后 resolved / unknown |
| unknown | 无法确定是否接单或完成 | 查询/人工核对后 acknowledged / resolved；不颁发第二 grant |
| not_sent | 取消先于 grant，或有可信的未提交证明 | 终结该 operation，释放允许释放的预留 |
| resolved | 有完整结果或权威确定失败的证据 | 不再提交，commitState 独立表达登记进度 |

`commitState = none / result_durable / domain_registered / committed`。`visibility = current / quarantined`。只有 result_durable 证明内容已保存；只有 commands.result 证明领域应用已提交；只有 committed 及输出契约通过才可推进相应 Step。acknowledged 不是成功，unknown 不是失败。

拟议最小数据库约束示意，字段尚未迁移。

```sql
-- 拟议表上的约束示意；不在本轮执行，现有 runtime_attempts 保留 legacy 语义。
CREATE UNIQUE INDEX step_identity ON execution_steps(run_id,plan_revision,logical_step_key);
CREATE UNIQUE INDEX effect_slot ON execution_effects(step_id,effect_slot);
ALTER TABLE execution_effects ADD PRIMARY KEY(operation_id);
CREATE UNIQUE INDEX one_send ON execution_send_grants(operation_id);
CREATE UNIQUE INDEX one_successor ON execution_effects(replacement_of_operation_id)
  WHERE replacement_of_operation_id IS NOT NULL;
CREATE UNIQUE INDEX one_observation ON receipt_observations(operation_id,key_kind,observation_key,stage);
CREATE UNIQUE INDEX one_provider_event ON receipt_observations(provider_binding_id,provider_event_id)
  WHERE provider_event_id IS NOT NULL;
CREATE UNIQUE INDEX one_application ON execution_applications(command_id);
CREATE UNIQUE INDEX one_epoch ON runtime_workflow_bindings(run_id,execution_epoch);
ALTER TABLE runtime_recoveries ADD PRIMARY KEY(recovery_id);
```

同一个 operationId 的 requestHash、routeBinding、effectClass 和输出槽一旦 prepared 便不可改变。hash 覆盖 schema/canonicalizer 版本、主体与范围、类型化参数、目标读写集、输入摘要、固定路由、预算和必要决定引用；不包含可续期认证 token、traceId 或签名下载 URL。

规范化规则必须固定：拒绝重复 JSON key、非有限数字和未知字段；区分 null/缺省/空数组；UUID 规范化；对象键排序；顺序有意义的数组不排序；文本不做偷偷 trim 或 Unicode 归一化。旧命令的 hash 算法保持原版本，尤其不能从 JSONB 重构 `051_runtime_admissions_command_receipts.sql` 保存的原字节。

同 ID 同 hash 返回原回执，不能再发请求；同 ID 不同 hash 返回 `IDEMPOTENCY_CONFLICT` 且零新效果。相同参数的新 operationId 可能是合法重抽，必须有新的意图/授权和预算，不靠 hash 去重掉用户明确要的第二张图。

### 5.1 发送前的唯一线性化点

```text
SendCommit(op, expectedEpoch, expectedControlSeq, expectedPlanFence, taskGeneration):
  begin; 按锁偏序取得需要的配额/父级/来源/Run/Effect
  require Run.epoch == expectedEpoch && Run.controlSeq == expectedControlSeq
  require 当前planFence == expectedPlanFence && 当前taskGeneration == taskGeneration
  require Step/spec仍属于当前计划的有效节点或有显式retained映射
  require admissionOpen && !terminal && 当前权限/来源/撤销/截止时间仍有效
  require Effect.dispatchState == prepared && immutable requestHash 匹配
  INSERT send_grant(op, ownerBootId, nonceHash); -- operationId UNIQUE
  UPDATE Effect SET dispatchState=send_committed, sendCommitSeq=...;
  append event; commit;
  仅确认本次 commit 成功的创建者取得一次性内存发送许可，然后发 HTTP
```

数据库提交响应未知时不得发送；重读到已有 grant 也不能再次领取许可。恢复进程只可查询结果。HTTP 适配器禁自动重试和隐式重定向；`X-Client-Request-Id` 只是追踪键，不能据此推断供应商幂等。

v1 保守选择每 operation 一次 grant。可证明未提交的失败可由明确恢复策略创建 `replacementOfOperationId` 的新 operation，分配新的 effect_slot 并保留相同 logicalOutputSlot，不能覆盖旧 slot。旧记录终态、唯一 successor、有限重试次数与新预算准入同事务；unknown 不能走该分支。未来要透明重发，须证明提供方 keyScope、keyRetention、参数绑定、重复响应和查询语义，不能只加一个 Idempotency=true。

### 5.2 取消与派发竞态

TC 在 Run 锁内登记不可由恢复清除的 cancel barrier、令 `controlSeq++`，记录 `cancelBarrierSeq` 与所有已 send_committed 的 operationId；`admissionOpen` 从活动 barrier 派生为 false，事务提交就是取消的线性化点。

- TC 先于 T2：T2 条件失败，prepared 可转 not_sent，不发网络。
- T2 先于 TC：该 operation 已属在途，即使 worker 在 TC 返回后才物理发包，也不能声称发生了新的未经准入派发。
- 取消返回后禁止新的 SendCommit；已承诺集合继续查询与结算，不自动重启 Run，不自动采用。

可在真正发包前再读 barrier 减少窗口，但不能把这次读与 socket 写入当原子操作。没有远端 fence/撤销协议时，“取消返回后绝不再出现网络提交或计费”无法由本地 CAS 保证。若产品要求这种更强语义，只能等待全部发送临界区退出再返回，承担取消响应阻塞；当前选择响应及时、明确披露在途集合。

### 5.3 回执与旧 epoch

receiptObservationId 标识一条接收记录，不假定供应商都有 event ID。每条观测必须有非空 `keyKind/observationKey/stage`，并保存原 provider binding、operationId、payloadHash、可信来源、规范化器版本与收到时间。

| 来源 | 观测身份 | 同一次接收的重入与新观测 |
|---|---|---|
| 有稳定 event ID 的回调 | provider binding + providerEventId，限定适配器已证明的事件唯一范围 | 回调重投保持原键；同键异 payloadHash 隔离并保留冲突证据，不覆盖原条目 |
| 同步 HTTP 提交响应 | keyKind=transport，observationKey=sendGrantId，stage=submission_response / transport_failure 等互斥接收阶段 | 响应处理重入复用原键；完整响应与本地失联诊断是不同阶段，不能互相吞掉 |
| 无 event ID 的轮询 | 每轮有 queryId；每次实际只读 HTTP 请求发出前登记新的 sampleId，observationKey=queryId/sampleId，stage=poll_snapshot / complete_result / usage_update | 同一响应重处理沿用 sampleId；重新执行 GET 即使同 queryId 也用新 sampleId，允许状态从 pending 变化到 succeeded |

`providerEventId` 可为空，但非空的 observationKey 不可为空；不能依赖 PostgreSQL 对 NULL 的 UNIQUE 行为去重。一次采样内同键同 payloadHash 返回原观测，同键异 hash 记录冲突版本并隔离，不能借更新采样正文修改历史。

不同 sample 可观测同一个业务结果。另按 `(operationId,resultKind,resultHash)` 做幂等归并，resultHash 由固定版本规范化完整结果计算，覆盖原票据、确定 outcome、输出槽/内容摘要与本次确定用量，排除轮询时刻等传输元数据。pending 快照、完整结果与用量追加的 resultKind 不同，不按 operationId 一刀去重；相同完整结果只复用 resultRef，产物登记仍按固定 outputSlot，预算仍按结算版本去重。不同 hash 的后续结果追加为新观测/结果版本，按可信证据收敛或隔离矛盾，不覆盖既有确定成功。unknown 可被确定结果收敛，迟到 unknown 不回滚成功。

上述保存首先指去敏 descriptor。完整响应/文件的物化必须按 [06](06-context-memory-protocol.md) 复核 sourceGeneration，并与 contains 边/来源 pin 同事务发布；该物化事务走完整偏序，T3 已持 Run 锁时不补拿来源锁，只引用已发布 descriptor。来源已删除时只留允许的票据、用量和删除标记，清除返回载荷；不可读载荷不能通过输出契约，不从 spool/迟到回复复活被删除正文。取消和旧 epoch 不等于删除来源，二者不能混成同一种隔离策略。

旧 epoch 的真实回执允许登记到原 Effect，包含原用量与文件；但不能新建模型请求、发工具、清取消/暂停或推进当前 Step。当前 epoch 后续读取、验证并引用它才可推进。任务 generation 已变则保留为旧代隔离候选。

## 6. 领域应用、候选登记与跨事务结果重收

`application_intent` 只记录待应用的稳定 commandId、原 Effect、目标修订和决定依据，不授予不可撤回的应用权。用户采用、修改正文、替换片段等必须在实际领域事务中复核 barrier。

T4 的新内部 EffectApplicationBridge 在取得 parent/project/membership/command identity 后锁 Run 和 application，检查 epoch、controlSeq、planFence、taskGeneration、当前节点归属、授权/明确决定、expectedRevisions 与保护条件，再修改领域对象。commands.result、领域修订和事件同事务提交；可以同事务追加 domain-result outbox，但不要求直接更新 Runtime。

TC 仅锁 Run，因此没有 project↔Run 倒锁。TC 先提交，T4 复核失败且无领域写入；T4 先持 Run 锁直到提交，则应用先完成、随后取消合法。UI 文案必须符合这个顺序。持久 application_intent 或模型说“可以应用”都不能绕过该检查。

T5 读取原 commandId 的 result 并核对 requestHash，登记 domain_registered；推进 Step 仍需当前 epoch/controlSeq。旧 epoch、暂停或取消后仅登记已发生事实，不清控制意图。响应丢失时允许重查或重提同一 commandId；CommandService 返回原结果，不重复改作品。T5 崩溃或重复 outbox 只影响投影进度，不影响领域已提交事实。

候选登记使用独立 effectClass `candidate_register`：取消/旧 epoch 后可按原票据登记未采用产物，仍核验当前访问权、原绑定与 bytes digest；它无权改正文、selected 或时间线。每个 outputSlot 的登记 commandId 按固定命名空间由 workspace/project/operationId/slot 派生，与当前 `assets/service.go:244` 的稳定登记模式衔接。

选择两段幂等收集而非跨事务持锁调用，因为现有素材登记通过 CommandService 独立事务，网络与文件不可能加入 PG 原子提交。代价是允许“作品已提交但进度稍后收敛”，并必须提供按 commandId 查证的投影状态。

### 6.1 方向纠正与 ReplanCommit

只做 `PlanRevision++` 不足以阻止旧 prepared Step 在重计划期间派发。ReplanCommit 必须按父级→项目/来源→task/Run 的偏序，在同一事务中 CAS 基线计划修订、提升单调 planFence、替代受影响 generation/节点、登记 retained 映射和通知 outbox；SendCommit 与 DomainApply 都比较该 fence。受影响闭包的计算及 replacement 编译在事务外，提交时复核来源范围 generation，集合变化就重算。

SendCommit 先于 ReplanCommit 的效果属于旧计划在途集合，继续收据对账并按适用性隔离；ReplanCommit 先提交的 affected Step 不得获得 grant。不相关 Step 可在读取新 fence 并校验 retained 映射后继续使用原不可变 spec，不能通过改旧 spec.planRevision 冒充重编译。代价是保留计划成员关系，换来局部纠正不暂停全部独立工作。

## 7. 已关闭 Workflow 的恢复协议

### 7.1 绑定与前提

每个新协议 Run 保存 `workflowBinding(runId,epoch,workflowId,temporalRunId,firstExecutionRunId,runtimeContractVersion,workerBuildId)`。Temporal RunID、业务 RunID 和 epoch 三者不同；Continue-As-New 的 Temporal RunID 变化不增加业务 epoch。

`RecoveryCommand` 固定 recoveryId、requestHash、expectedRunRevision、expectedEpoch、checkpointRef、mode 与调用身份。mode 为 reconcile/resume/finalize；不得把新目标藏在恢复正文中。终态 Run 的新创作建立关联新 Run，不能恢复成 running。

新协议把 barrier 保存为 `(runId,reason,ownerId,barrierRevision,active)`；reason 至少区分 cancel、pause、recovery 和 policy，recovery 的 ownerId 必须为 recoveryId，pause 的 ownerId 为具体暂停决定。`admissionOpen = !terminal && 不存在活动的阻断barrier`，它是派生值，不能由恢复代码直接置 true。clear 某个 barrier 不代表重新批准新效果，reconcile/finalize 的 mode 仍只允许原票据查询/登记。

### 7.2 完整步骤

1. R0 只读检查当前 Run/Attempt/Effect、原票据、领域 command 结果、工作流绑定与可用旧契约，生成初步 RecoveryReport；它不是发送准入。
2. R1 短事务去重 recoveryId/hash，CAS expectedRevision/epoch，写 ownerId=recoveryId 的 recovery barrier、提升 controlSeq 并保存 activationControlSeq，记录请求和 `recovery.observe` outbox。若 mode=resume，同时冻结拟解除的 pause 决定 ID/版本与明确 resume 依据；不清已有 cancel/pause。失败不调用 Temporal。
3. 出箱只重驱这个已请求的有限修复操作，在事务外 Describe 原 Workflow 最新执行链。超时/不可达保留 checking，不创建新 epoch。观察结果带 bindingVersion 和 observedTemporalRunId。
4. 若链仍存活：CAS 复核 R1 的绑定/版本/控制意图，保存 input，向原 workflowId 发携带 recoveryId/epoch/activationControlSeq 的唤醒；不增加 epoch，也不预先清 barrier。原 Workflow 在安全边界调用下述 ActivateRecovery 后才继续对应动作。signal NotFound 时回到观察，不记成恢复成功。
5. 若返回 Continued-As-New 或存在 retry/new run：沿同一 workflowId 查最新链，不把某个历史 Temporal Run 的关闭当整个链已关闭。
6. 若最新链已终结：R2 按锁偏序再次核对 recoveryId、bindingVersion、epoch、controlSeq、taskGeneration、当前权限与契约，折叠所有未结算 effect。出现 unknown 仅允许 query/finalize，不能选择重新生成。
7. R2 在一个事务中 CAS epoch=e→e+1，插入新 binding、RecoveryReport 与唯一 `start_epoch` outbox，固定安全的 nextStepId、mode 和 activationEpoch=e+1；保持本次 recovery barrier，activationControlSeq 不因换 epoch 擅自改写。用户暂停未被明确 resume 时继续保留；取消从不清除。
8. dispatcher 对 `orafo-run-{runId}-epoch-{e+1}` 调用 ExecuteWorkflow，固定 workflow type `orafo.creative.v2` 和支持该契约的 task queue，设置重复 WorkflowID 拒绝复用。不得使用随机 ID 重试。
9. Start 响应未知只查同一 WorkflowID；AlreadyStarted 还须核对该 ID 绑定的 Run/epoch/contract，不是无条件当成功。绑定确认后才记出箱 delivered。
10. 新 Workflow 第一次 Activity 调用 ActivateRecovery，成功后读取持久 Step/Effect 重建工作，不依赖旧 Workflow 内存中的 completed/pendingStep。仅 resume 合法范围的未派发工作，原未知效果保持等待/核对。

`ActivateRecovery(recoveryId,expectedActivationEpoch,activationControlSeq)` 是短事务：按既有偏序锁 Run 与本次 recovery 记录；CAS 绑定的 epoch、controlSeq、bindingVersion、recovery phase 和 barrier owner/revision；存在 cancel 或更新的 steer/pause 时拒绝。通过后只解除 ownerId=recoveryId 的 recovery barrier。仅 mode=resume、明确 resume 依据仍有效且所冻结 pause 决定 ID/版本完全相同时，才可同时解除该 pause；其他 pause/policy barrier 保留。最后保存 activated 回执、合法 nextStep/frontier 与事件，admissionOpen 重新派生，不能统一写成 true。

并发 cancel/steer/新暂停导致 CAS 失败时，保留控制意图、刷新 RecoveryReport 并返回 blocked/superseded，不自动用最新 controlSeq 重试激活。同 recoveryId 的重复 ActivateRecovery 只回原 activated 回执，不再清任何 barrier；后续 SendCommit/DomainApply 仍检查当前 fence，因此激活后新到的取消不会被历史成功回执抹去。

`runtime_outbox` 的旧唯一键缺 epoch，不能靠复用原 start 行实现。新增投递键为 `(run_id,epoch,kind,message_id)`，目标 workflowId/type 写在行上；同 epoch 只允许一个 start_epoch。claim 有 lease，但 lease 到期仅重投同一目标，不产生新效果或新 epoch。

两个不同 recoveryId 同时请求 e→e+1，只有一个 CAS 成功，另一个返回冲突及已存在 RecoveryReport。同 recoveryId/hash 重试返回同一进度；同 recoveryId 不同 hash 拒绝。start outbox 未确认时不允许再次恢复增加 e+2，先查 e+1 的绑定。

### 7.3 v1 迁移不能靠 fence 假装兼容

当前 v1 Activity 不读取新 epoch，`Settle` 可写 Run.result/step。因此不能只加数据库 epoch 字段便允许新旧 worker 同写。

选择方案为保留 `orafo.creative.v1` 和旧队列消费至排空，新准入只进 v2。对关闭的旧 Run，必须确认旧 dispatcher 的 start 调用已收敛、旧 worker 已排空或进程确已退出、所有旧 dispatching 已登记为已知票据/unknown；完成维护迁移后才允许同 Run 的新协议恢复。

不能证明上述条件时，保持旧 Run 的停止 barrier，建立关联核对 Run，只收集旧 operation/command 的结果，不给相同逻辑效果第二次生成授权。替代方案是为所有旧写入口补兼容数据库 fence；成本是全面审计旧 SQL 与触发器兼容，本期不选隐式触发器拦截。

新 Workflow 的确定性代码变更继续用 GetVersion/版本化 Workflow type 与 replay 夹具。旧历史重放走原 Activity 名称，不读取可变配置改变旧决策。时间、网络、随机数不直接用于确定性编排分支。

## 8. 资源许可、父子预算与重复回收

资源许可和预算是两个聚合。ResourcePermit 管本地 CPU/GPU/并发/临时磁盘，费用/数量预留绑定 operation，不能因本地许可过期便释放 unknown 外部任务的预算。

预算按整数量纲保存向量，例如请求次数、图片项、视频秒数、输出 token 上限。供应商费用和积分另记；没有可信最大报价时只能提供估算及越界暂停策略，不能宣称强费用上限。每个根账户有固定授权总额，每个子账户只有被转入的额度。

```text
Allocate(parent, child, vector, allocationId):
  按根/账户ID排序锁定；相同allocationId核对hash并返回原结果
  require parent.free >= vector && child属于同一root且范围不扩大
  parent.free -= vector; child.free += vector
  INSERT budget_entry(allocationId, transfer, vector); commit
Reserve(child, op, vector): free -= vector; reserved += vector; 唯一(op,reserve)
Unknown(op): reserved -= unresolved; unknown += unresolved; 不返还父级
Settle(op, evidence): 移到 consumed 或释放确定未用额；唯一(op,settlementVersion)
Return(child,parent,id): 仅转移child.free；唯一(id,return)，spent/unknown不可回收
```

守恒式为 `Σ账户(free + reserved + consumed + unknown) = 根授权额度 + 明确追加授权`；账户转移不改变总和。Effect reservation 明细是相应账户余额的解释，校验时不能再次加总导致双计。

取消先写 barrier，再以独立短事务将尚未 SendCommit 的预留回 free；只有全部 outstanding effect 已归类后才能回收子账户 free。已承诺请求的调用次数可计入 consumed 防无限失败循环，媒体费用未知额留 unknown；规则按量纲固定，不能用退款增加模型请求上限。

一个 return/settlement 消息重复十次只允许一条账项。差额结算使用版本与原结算引用，不重复累加全额。确认失败退款未来必须引用原扣分条目与原金额，`UNIQUE(original_charge_id,refund_kind)`；本协议不启用当前未接通的积分扣还。

ResourcePermit 的 acquire/release 按 `(permitId,generation)` CAS，超时后旧 release 不能释放已发给另一代的容量。等待用户释放本地许可；供应商在途上限独立保留票据，避免四个等待用户的子任务占满本地 worker。配额获取不可持锁等资源，失败进入 queued 等待，由 Temporal 定时/信号重试。

选择父子 escrow 而非每次 SUM 全部历史 Task budget，使分配与回收有清楚的线性化点；代价是账户/明细双重核对和一次转移必须原子更新双方。现有 `production_inputs.go:367` 的历史代次总和仍由 legacy adapter 保留，不能与新 escrow 同时扣同一笔额度。

## 9. 故障时间线与可证伪条件

### A. 取消返回后 worker 才发包

| 时点 | 发生的事 | 必须保留的事实 |
|---|---|---|
| t1 | T1 prepared，预留一张图 | 尚无 grant，可安全阻止 |
| t2 | T2 commit 唯一 grant，worker 暂停 | op 已属在途，不能重新发 grant |
| t3 | TC 提交，界面显示已停止后续并列出 op | 禁止新 SendCommit；不能声称远端未提交 |
| t4 | 原 worker 发包并收到结果 | 原 op 观测和用量可保存，Run 不恢复 |
| t5 | 尝试自动采用 | T4 的 barrier 检查拒绝；仅允许登记未采用候选 |

注入点为 grant 提交后、HTTP 前的进程暂停。若实现为了“让任务完成”另发新 op，或把迟到结果自动采用，即推翻实现正确性。

### B. 供应商接单后，本机未拿到票据便崩溃

| 时点 | 发生的事 | 允许恢复 |
|---|---|---|
| t1 | 供应商记下一次提交，响应被故障代理丢弃 | 本机 Effect 为 send_committed/unknown |
| t2 | 杀 worker，重启原任务 | 禁止 Generate；按原 request/provider key 查询 |
| t3 | 供应商不支持按 key 查询 | 保持 unknown 和预算；请求人工核对，不换渠道 |
| t4 | 后续得到可验证原票据/结果 | 收敛同 op；provider 计数始终 1 |

若永久无法查询，这条任务可能永久不能自动完成。这是选择不重复付费的代价，不能用“恢复成功率 100%”掩盖。

### C. 领域已提交，Runtime 尚未收集，随后用户取消

| 时点 | 发生的事 | 允许恢复 |
|---|---|---|
| t1 | T4 锁 project→Run，复核有效，提交 commandId=c 的正文变更 | 领域结果已发生 |
| t2 | 响应/应用出箱暂时丢失，TC 提交 | 取消不回滚已经提交的正文 |
| t3 | T5 重查 commands[c] 两次 | 仅登记同一 result digest，不再改正文 |
| 对照 | TC 在 t1 取得 Run 锁前已提交 | T4 拒绝，commands 不出现该成功变更 |

注入点为领域 commit 后、T5 前。若恢复使用新 commandId 或声称 TC 会撤回 t1，则协议不成立。

### D. 关闭 Workflow 与两个并发恢复

e=4 的链确认关闭；两个请求同时观察。R2 只有一个将 e 改为 5 并创建同一个固定目标，另一个 CAS 冲突。ExecuteWorkflow 已接受但响应丢失时，dispatcher 只查 e=5 的目标。期间收到 e=4 的原回执可追加，e=4 的 Step 推进被拒绝；出现 unknown 则 e=5 只能核对原效果。

注入点为观察关闭后/R2 前、Start 接受后/outbox ack 前。若出现两个 e=5 WorkflowID、e=6 自动越级，或原 op 第二次提交，均为失败。

## 10. 不变量、证明方式与故障注入

| 不变量 | 约束/归纳依据 | 必须观察的证据 |
|---|---|---|
| I1 一个 operation 的语义不可变 | 主键/slot 唯一与 hash 比较；prepared 后不可改 | 不同 payload 并发请求均为冲突且 provider 计数不增 |
| I2 取消 barrier 后没有新 SendCommit | TC/T2 争用同 Run 行，比较 controlSeq | 数据库提交顺序及 grant 清单，不能只看 UI |
| I3 unknown 不产生第二提交许可 | grant 唯一；恢复只能 query/finalize | provider 收到的真实 operationId/请求次数 |
| I4 旧 epoch 无当前推进权 | 所有推进事务 CAS epoch，观测入口无派发能力 | 迟到回执保存但 Run/Step/作品未被旧代推进 |
| I5 领域应用不越过取消 | T4 在 project→Run 锁内检查并持锁到提交 | 两种锁获得顺序，各自正文/commands 结果 |
| I6 领域提交不因投影重试重复发生 | 稳定 commandId、commands.result 真源、T5 幂等 | 重复收集后领域 revision 只增加一次 |
| I7 预算守恒与未知保留 | 双账户事务、账项唯一、结算版本 CAS | 并发分配/回收后全树守恒且无负 free |
| I8 恢复不凭空重编已提交请求 | 原 spec/hash/票据固定，epoch 不参与外部身份 | 新旧默认路由变化后仍取原结果 |

先用有限状态模型枚举 TC/T2/T3/T4/T5/恢复并发，证明在规定状态空间内无反例；它不能证明真实 HTTP、SQL 锁和旧适配器实现满足假设。再在独立测试项目与可计数假供应商上注入上述崩溃窗口、重复消息、DB commit 响应丢失、文件损坏和双 worker 竞争。

Postgres 测试需断言唯一约束/提交结果，保留 lock timeout 与死锁样例；死锁重试不应越过外部发送点。Temporal 测试需回放旧历史与进程级重启，不能只 mock 一个 Future 返回成功。真实付费验证仅在相应阶段获授权后做一条小样，不隐式混入本协议验证。

## 11. 截止时间、GC 与实现退出条件

deadline 分开保存：准入截止时间、发送超时、供应商查询期限、人工等待期限、payload 保留期限。Run deadline 到期阻止新 SendCommit，不丢已在途回执；HTTP timeout 只结束本地等待；查询期限到期进入 needs_attention，不转 confirmed_failed 或自动退款。

建议初始 prepared 最长 60 秒，过期后需重新复核 spec/预算；send_committed 和 unknown 永不因 TTL 回到 prepared。恢复观察失败采用有界退避，长等待由 Temporal 管理；dispatcher 的 claim lease 仅管理投递权，不能成为重新提交模型的理由。具体时限作为版本化策略，基线测量后调整。

GC 必须先证明无 pending outbox、活动 Step、未决 application、unknown effect、在途票据或预算负债。正常终态可在保留期后删除正文/请求载荷，但操作身份、hash 版本、必要结果墓碑与预算去重条目在工作区存续期间保留，防迟到请求再次变成新效果。

显式遗忘/撤权可以先于普通 GC 清除载荷与可控缓存，保留去敏不可执行墓碑；恢复不得从旧摘要复活。低熵敏感正文的普通 hash 也可能泄漏，应按策略改为受控 HMAC/删除值；不能以审计为名无限保留原文。工作区销毁后凭据同步失效，不能继续接受旧请求。

一个纵向实施包的退出条件是：选定一个当前能力，给出 T0–T5/TC 的真实事务实现、所有 fence 入口覆盖、固定 canonicalizer、五个崩溃窗口和两种应用取消顺序通过、旧 Run 兼容可读、恢复明确可继续或阻塞。没有满足这些条件时，不因新增类型或文档齐全标为平台执行协议已交付。
