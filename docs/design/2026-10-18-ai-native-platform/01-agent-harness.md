# Agent 与 Harness 深设计

> 第一轮架构草案。取消、恢复与执行冻结的简化表述已由 [05 执行协议](05-execution-protocol.md)细化和修订，智能体决策以 [08](08-agent-planning-evaluation.md)为准；当前总入口为 [v3](00-overview.md)，作品流程、节点、工具和实施任务见09–12。

日期为 2026-10-18。本文件是基于当前工作区的架构审计与拟议方案，新增类型、表、接口和验收项均不表示已经实现。本轮仅读代码、写设计，未启动服务、测试或供应商生成。

## 1. 设计立场与交付边界

ORAFO 要形成一套能理解创作目标、保存工作依据、执行长任务、接受中途纠正并可靠恢复的平台执行内核。衡量标准是能否完成真实创作、保住用户编辑、解释每次付费操作和恢复失败现场。角色数量、提示词长度和模型轮数不作为能力指标。

保留以下既有决定。

- `backend/` 的 Go 服务是唯一后端。浏览器、CLI、SDK、MCP 都通过同一平台能力执行。
- Temporal 是唯一持久调度服务。数据库保存业务事实、执行记录与事务 outbox；后台协调只补投递、接收外部观测，不重新实现调度器。
- 候选生成、内容决定、采用、领域应用和公开发布分别记录。Agent 完成不自动代表作品通过验收。
- 产品仍按 R1 → R2 → R3 → R4 → R5 → R6 交付。跨卡规划、多 Agent 平台入口和专业作者工具属于 R6；当前可先设计契约、修补已有 R1 链路的恢复与一致性。
- 三条停机边界保持：不生成缺失的 `renderer-profile.json`，不单独提交 `adaptive`，不自行编译成片渲染计划或绕行 `POST /render`。预算接口设计不等于接通生成扣分。
- 保留用户现有未提交改动，不进行全仓重排或自动提交。

本方案细化既有 [深设计第 3、6 章](../ORAFO-提示词智能体Skill记忆Harness深设计.md)，不是另立一套任务系统。产品排期依据为 [R1–R6 规格](../../superpowers/specs/2026-10-13-orafo-v1-design.md#30-六个版本)。

## 2. 当前代码已经具备什么

以下行号来自本次实际 `backend/`，`.wolf/anatomy.md` 中旧 `.local` 索引仅作为定位线索。

| 事实 | 当前依据 | 判断 |
|---|---|---|
| Run 有 12 个状态，终态不可回到运行态 | `backend/internal/harness/types.go:13`、`:31` | 有真实状态机，应渐进补强 |
| Scope、工具白名单、数量与时限预算已存在 | `types.go:47`、`:66` | 需要扩展语义，不重建授权系统 |
| Run/Input/Event/Attempt/预算/检查点已持久化 | `backend/migrations/002_runtime.sql:1`、`:9`、`:13`、`:17`、`:21`、`:26`、`:30` | 不是纯进程内 Agent 循环 |
| Run 状态转换持有行锁并写事件，停止意图拦住后续准入 | `backend/internal/harness/repository.go:202`、`:248`、`:501` | 保留事务与锁顺序 |
| 输入 messageId 去重、planRevision 防旧输入、收到暂停/取消就写停止意图 | `repository.go:264`、`:333` | 基础交互控制可靠性已有实现 |
| outbox 提交后派发、`FOR UPDATE SKIP LOCKED`、稳定 WorkflowID 去重 | `backend/internal/harness/http.go:709`、`:723`、`:735` | API 和 worker 同时跑 dispatcher 不等于重复调度，当前数据库锁负责投递争用 |
| 供应商 Activity 不自动重试，数据库 Activity 有有限重试 | `backend/internal/workflows/creative.go:23`、`:24`、`:88` | 必须保留副作用重试边界 |
| 旧 Attempt 已成功就复用，有 spool 就登记，有 ProviderJob 就取原票据，其余未知不重发 | `backend/internal/harness/activities.go:186`、`:192`、`:196`、`:199` | 已有核心安全恢复策略 |
| spool 使用临时文件、Sync、Rename，结果登记失败保留原结果 | `activities.go:81`、`:112`、`:813` | 单机可用，磁盘故障与多 worker 搬迁仍需增强 |
| 接单票据在供应商取回前写数据库 | `backend/internal/harness/media_receipts.go:17`、`:130` | 接单与结果登记已经分离 |
| Temporal 历史仅接收运行状态/引用，正文与素材不进入 Inspect 投影 | `activities.go:50`、`backend/internal/harness/production_types.go:146` | 需要继续维持这个隐私边界 |
| 三个固定专业角色、Task DAG、并发上限、预算分配、人工交接和产物合约已有实现 | `production_types.go:13`、`:24`、`:30`、`:78`、`:92`、`:160` | 不能宣称项目没有 Agent 或 Handoff；目前是有限的专业执行契约 |
| 父级 Production 用子 Workflow，任务有 generation，旧代产物可保留 | `backend/internal/workflows/production.go:28`、`:63`、`:79`；`backend/internal/harness/production_activities.go:261`、`:310` | 升级时复用既有身份与产物归属 |
| 生成使用候选登记，采用与审查单独进行 | `activities.go:732`；`backend/cmd/worker/main.go:124` | 这是平台核心不变量 |
| 工具有版本、schema、effectClass，文字/故事提案独立于采用 | `backend/internal/harness/tools.go:11`；`text_revision_tools.go:16`；`story_outline_tools.go:12` | 还需要统一执行契约与结算记录 |
| 已有重启、unknown、暂停、取消、交接测试源码 | `backend/internal/workflows/durable_test.go:28`、`media_live_test.go:33`；`backend/internal/harness/repository_test.go:176`、`production_integration_test.go:192` | 本轮未运行，不能据此声称当前工作区全套验证通过 |

## 3. 需要优先解决的缺口

### 3.1 P0，关闭 Workflow 后的恢复需要显式协议

静态代码存在一个待验证的生命周期缝隙。

1. `workflows/creative.go:31` 将控制循环限制为 256 轮，`:124` 写 `interrupted` 后返回，Workflow 随之关闭。
2. `repository.go:329` 允许 `interrupted` 接受 resume，`:350` 只写 signal outbox。
3. `http.go:741–747` 将 SignalWorkflow 的 NotFound 作为该信号可出队处理。

这是静态高风险推断，未在本轮复现，不能写成已确认线上故障。当前的“关闭信号出队”规则对取消先于启动等情形有必要，不能简单删掉。目标方案必须区分“仍存活工作流的唤醒”和“已关闭工作流的合法新执行代次”，并保留原外部 operationId。验收必须覆盖该分支。

### 3.2 P1，通用 Run 聚合了太多领域分支

`types.go:96–147` 在同一 Run 放入大量可空的采访、长视频、漫画、翻译、故事、配音、商品、电影等选择。`activities.go:141` 与 `repository.go:501` 随领域增加继续添加检查分支。新领域需要同步改准入、编译、恢复、结算、隐私、对外投影，漏改一处即可破坏保护。

目标是拆“稳定执行内核”和“有版本的领域绑定”，不将保护逻辑改成随意的 map，也不在本轮移动所有文件。

### 3.3 P1，角色定义与协作协议需要成为一等契约

`ProductionRole` 已有职责、recipe 和输出说明，但为固定 Go 列表，`OutputContract` 为字符串。尚未发现与旧设计同等完整的 AgentDefinitionRevision、持久消息收集协议、结构化 HandoffPackage 与角色选择正负例发布门槛。

R6 要支持专业 Agent 作者和外部 Agent 时，应在现有 ProductionTask、ProductionHandoff 上扩展，避免再造独立 AgentTask/Job 状态机。

### 3.4 P1，Step、模型请求、外部效果的边界不够独立

当前 `runtime_attempts` 的 `UNIQUE(run_id,step)` 与 `run-step-0001` 将逻辑步骤、一次模型请求和一次付费效果强绑定。它适合现有短任务与保守恢复；以后引入 schema 修复请求、多个工具调用、只重试登记等场景，需要表达多个 ModelAttempt 与多个 EffectReceipt 的归属，不能用递增 step 掩盖重试或重复付费。

### 3.5 P1，等待原因和资源占用需要独立

`ProductionReconcile` 用 `MaxConcurrent - len(active)` 算容量，`production_activities.go:130`；活跃子任务等待用户或供应商时仍在 active 集合。worker 也使用固定并发值，`cmd/worker/main.go:148`。这不等于已经具备提供方速率、CPU/GPU、磁盘与交互优先级管理。

需要区分“在途任务数”“本地执行许可”“供应商在途额度”“费用预留”。等待用户不能一直占本地执行槽，供应商接单后也不能因本地许可过期被当作未开始。

### 3.6 P2，恢复结果与运维可解释性需要产品化

当前有 reason、事件、票据和 checkpoint，但未发现统一 WaitCondition、RecoveryReport、资源许可类型。用户需要知道“原片已生成，只差登记”“原供应商还没查清”“等待选择不会继续扣费”。恢复操作应返回结构化报告，而非让 UI 从英文 reason 猜下一步。

## 4. 目标模块边界

模块按 Go 包或现有包内接口渐进拆分。下面是职责，不要求一次性目录迁移。

```mermaid
flowchart TB
  UI[Web / CLI / SDK / MCP] --> Admission[统一准入与冻结]
  Admission --> Agent[Agent 定义与任务分配]
  Admission --> Run[Run 与执行事实]
  Agent --> Plan[现有 ProductionPlan / Task]
  Plan --> T[Temporal Workflow]
  T --> C[Context 与 Prompt 编译器]
  C --> E[受控 ToolExecutor]
  E --> G[Gateway / 本地处理]
  E --> D[领域 CommandService]
  G --> Receipt[外部票据与产物登记]
  D --> Receipt
  Receipt --> Run
  Run --> Projection[事件与运行投影]
  Projection --> UI
```

| 模块 | 拥有的事实 | 不拥有的决定 |
|---|---|---|
| Agent Catalog | AgentDefinitionRevision、适用样例、输出契约 | 不能定义实际用户授权 |
| Capability Registry | CapabilityDefinition 与 ToolContract，跨 UI/HTTP/CLI/MCP 的能力语义及类型投影 | 工具描述不能授予用户权限 |
| Admission | 身份、Scope、依赖锁、输入冻结、预算分配、可用能力，产出 ExecutionSpec | 不生成实际媒体 |
| Execution Store | Run、Step、ModelAttempt、EffectReceipt、WaitCondition、RecoveryReport | 不独立定时运行模型 |
| Temporal | 顺序、依赖、持久等待、计时、可安全重试 | 不直接修改作品正文与采用关系 |
| Context Compiler | 固定来源、检索结果、变量、工具目录、PromptRender | 不把记忆推断变成事实或授权 |
| ToolExecutor | schema、版本、权限、read/write set、效果结算 | 不绕过领域保护与当前修订 |
| Gateway | 外部能力协商、提交、查询、下载、确定性分类 | 不自动换渠道重做未知操作 |
| CommandService | 作品、引用、采用、ChangeSet、编辑租约 | 不从模型文本推断用户确认 |
| Runtime Projection | 用户可见进度、等待、保留结果、下一动作 | 不以客户端状态改服务端事实 |

## 5. 核心类型与持久化关系

### 5.1 AgentDefinitionRevision

复用当前 ProductionRole 的 ID，先为三个内建角色建立只读版本记录。

| 字段组 | 必需字段与语义 |
|---|---|
| 身份 | definitionId、revision、status、contentDigest、ownerScope |
| 适用性 | responsibility、triggerExamples、negativeExamples、inputSchemaRef、selectionPolicyRef |
| 能力 | allowedRecipes、toolCatalogRef、requiredCapabilities、modelPolicyRef |
| 上下文 | promptRefs、skillSelectionPolicyRef、memoryProfileRef、contextPolicyRef |
| 产物 | outputSchemaRef、artifactContracts、completionChecks、handoffPolicyRef |
| 决定 | controlProfileRef、escalationConditions、最大委派深度和子任务数 |

名称、头像等展示字段可单独修改；会改变选择、工具、上下文或输出语义的修改必须产生新修订。发布要求正例选中、负例拒绝、schema 合法、必要能力存在。停用阻止新准入，撤销阻止未派发步骤，历史引用保留可解释标记。

### 5.2 TaskAssignment

这是现有 `ProductionTask` 的扩展视图，taskId 不变，不创建第二个任务对象。字段包括 parentTaskId、definitionRevisionRef、assignee、inputBundleRef、scopeSnapshotRef、outputContractRef、budgetAllocationRef、deadline、generation、expectedObjectRevisions、acceptanceOwner、decisionOwner、cancellationPolicy。

父子权限求交集。子任务 Scope、工具、金额、数量和截止时间都不能超过父任务划拨。子任务无法自行批准父任务未授权的采用或发布。跨父任务资源借用必须是显式预算重分配命令。

### 5.3 Run 与领域绑定

稳定 Run 保留现有 id、sessionId、scope、state、revision、planRevision、control，并增加 executionSpecRef、executionEpoch、currentStepId、waitSetRevision、runtimeContractVersion。

ExecutionSpec 是一次准入的不可变冻结结果，统一包含 definitionRef、skillLock、contextSnapshotRef、promptRenderRef、scopeSnapshot、expectedRevisions、budgetAllocation、routeSnapshot、policySnapshot、toolCatalogRef 与 contentDigest。InputBundle 保存输入资料，ExecutionSpec 引用它并保存执行契约；后续 Step 可以编译新 ExecutionSpec，但已经提交的外部请求继续引用原快照。CapabilityDefinition 管能力语义与准入规则，ToolContract 是相同能力在各入口的有版本类型投影，不能每个入口另写一套授权解释。

领域字段以 `{kind, version, bindingRef, digest}` 引用不可变专用记录。领域适配器必须具备 ValidateAdmission、CompileInput、ValidateDispatch、ValidateOutput、Finalize、Redact、Recover 契约。注册时缺任一必要操作就不可准入。不得通过接口默认实现跳过旧领域检查。

旧 Run 使用 legacy adapter，原 JSON、原 operationId、固定模型/来源规则保持，不能批量重写成新语义。

### 5.4 StepExecution、ModelAttempt 与 EffectReceipt

| 对象 | 含义 | 关键字段 |
|---|---|---|
| StepExecution | 计划中一个可验收执行步骤 | stepId、runId、planRevision、taskGeneration、kind、inputDigest、contractRef、state、outputRefs |
| ModelAttempt | 对某个模型的一次完整请求与响应结算 | modelAttemptId、stepId、ordinal、routeSnapshotRef、requestDigest、renderRef、responseRef、usage、certainty |
| EffectReceipt | 一个可能有外部效果的工具操作及其恢复身份 | operationId、stepId、toolVersion、argumentsDigest、effectClass、providerTaskRef、dispatchState、settlementState、artifactRefs |
| WaitCondition | 一项明确等待 | waitId、stepId、kind、targetRef、requiredInputSchemaRef、resumePredicate、owner、expiresAt、resolutionRef |
| RecoveryReport | 一次恢复的可检查结果 | recoveryId、commandId、old/newEpoch、依据、保留产物、未知效果、阻塞、可继续步骤、所需动作 |

新表采用外键与唯一约束，不能只靠 JSON 内字段维持去重。EffectReceipt 的原始请求/外部票据与公开投影分离。敏感下载 URL、配置指纹、私密上下文不进入普通事件或 Temporal 历史。

## 6. 状态机与执行顺序

### 6.1 Run 继续使用现有十二态

不新增“思考中”“整理中”等持久状态。UI 可将 Step 阶段翻译成人话。

| 当前情况 | Run 状态 | 恢复条件 |
|---|---|---|
| 可以工作但暂无本地执行容量 | queued + 资源等待项 | Temporal 等待容量变化后重新 preflight |
| 有可运行 Step | running | 完成后推进依赖 |
| 需要用户材料或内容选择 | waiting_input | 相同目标、当前版本的材料/决定满足契约 |
| 明确操作等待授权 | waiting_approval | 有效且未过期的授权，参数与预览仍一致 |
| 外部工作已接单，无本地可运行 Step | waiting_external | 原任务观测或结果登记完成 |
| 用户暂停 | pausing → paused | 仅显式有效继续命令可清除暂停意图 |
| 取消 | cancel_requested → cancelled | 已阻止新准入、保存所有在途关系，迟到结果继续隔离结算 |
| worker/版本/恢复条件中断 | interrupted | 有针对 checkpoint 与执行代次的 RecoveryCommand |
| 执行完成 | succeeded / failed / cancelled | 只读；新意图建立关联新 Run |

Run 状态是当前执行投影，WaitCondition 是具体原因。存在多个等待时，仅当全部未完成工作均被阻挡才进入整体等待态；UI 仍展示每个待处理项。内容选择属于 DecisionRequest，工具权限属于 Approval，不能都塞进审批弹窗。

### 6.2 Step 顺序

`admitted → context_ready → request_prepared → model_running → model_settled → tools_running → checked → committed`，另有 skipped、failed、cancelled。

1. admitted 固定 Agent/Skill/Prompt/工具/路由版本、目标修订、预算。
2. context_ready 保存 InputBundle、来源映射和编译摘要。
3. request_prepared 事务写入完整请求意图与操作身份，事务失败不得发请求。
4. model_settled 只接受完整响应。流式 token 可即时显示，未完成 tool arguments 不得执行。
5. tools_running 对每项 tool call 再做 schema、当前权限、输入修订、预算和停止意图检查，生成独立 EffectReceipt。
6. checked 校验产物真实存在、格式、保护范围和交付 schema。
7. committed 保存产物/提案与领域回执，后续步骤才可引用。

格式错误先做本地诊断。必要的模型纠错是单独 ModelAttempt，最多按策略有限次执行并计量；不得重新执行此前已经完成的效果。LLM 建议不直接变成领域事实。

## 7. 幂等、恢复与执行代次

### 7.1 分清五种身份

- commandId/messageId 是用户或客户端一次意图；相同 ID + 相同规范化 payload 返回原回执，payload 不同返回冲突。
- RunID 是一次获授权执行；新意图或终态后继续使用关联新 Run。
- taskGeneration 标识更正/接管后当前任务产物代次；旧代回包只能登记到旧代。
- executionEpoch 标识同一 Run 的本地恢复协调代次，防旧 worker 回写推进状态。
- operationId 标识一次逻辑外部效果。重启、查询、登记、执行代次变化都不能换掉它。

执行代次 fence 只约束本地准入与推进权。旧 epoch 收到真实供应商回执仍应写入原 EffectReceipt 并隔离产物，不得因 fence 拒收而丢失付费结果。

### 7.2 不承诺全局 exactly-once

本地可做到 command、事件提交、产物登记和退款条目的幂等。供应商若没有可验证的幂等和查询契约，网络中断后无法同时保证不重复和一定完成。平台选择保存 unknown、保留原预留、提供查询/人工处理入口。

`X-Client-Request-Id` 可用于追踪，不能因发送了该 header 就声称供应商支持去重。当前 `gateway.go:291` 设置该 header，是否支持幂等必须来自适配器验证后的能力记录。

### 7.3 恢复动作矩阵

| 持久证据 | 允许动作 | 禁止动作 |
|---|---|---|
| 只有编译结果，能证明尚无 dispatch intent | 重新 preflight 后首次派发 | 用过期权限和删除的来源直接执行 |
| 有 dispatch intent，无外部回执 | 查原 provider/request；否则保留 unknown | 因超时创建新 operationId 自动重做 |
| 已有 ProviderJob | 查原票据、取结果 | 换模型/渠道重提生成 |
| 结果在 spool/对象存储，候选登记失败 | 仅校验/下载/登记 | 重新生成 |
| 已登记候选，领域应用失败 | 用当前修订重建应用预览 | 丢候选并重做媒体 |
| 有已完成子任务产物，父级尚未收集 | 用 taskId/generation 收集一次 | 新建等价子任务 |
| 原 Workflow 仍存活 | 写恢复输入 + signal，检查点保持 | 重开第二个同效果执行器 |
| 原 Workflow 已关闭但 Run 为可恢复中断 | 明确 RecoveryCommand，CAS 提升 epoch，启动新协调 Workflow | 将一次 NotFound 当恢复成功 |
| 权限撤销或来源已删除 | 展示缺口、保持结果隔离，按当前许可恢复 | 从旧摘要复活载荷或重发外部服务 |

RecoveryCommand 需 expectedRunRevision、expectedEpoch、checkpointRef、mode（reconcile/resume/finalize）、commandId。先生成恢复检查结果，合法情况下在一个事务中登记恢复意图、新 epoch 和 outbox。对关闭 Workflow 的恢复使用新协调身份，例如 `orafo-run-{runId}-epoch-{n}`，外部 operationId 保持原值。是否能用 Temporal Continue-As-New 透明续接，取决于安全边界与在途子任务关系；不能只改 WorkflowID 掩盖历史断链。

### 7.4 outbox 与协调器

保留事务 outbox。扩展投递状态为 pending、claimed、delivered、retry_wait、needs_reconciliation，并保存 nextAttemptAt 与有界错误分类，避免一个持续失败的头部行拖住全部任务。多实例通过数据库 claim/租约争用；租约只分配投递权。

signal 的 NotFound 需要结合意图分类处理。取消已关闭任务可以收敛为已观测终态；可恢复中断必须进入恢复检查；尚未投递 start 的信号不得吞掉 start。dispatcher 不推测作品完成，不直接调用供应商。

## 8. 多 Agent 协作与人工接管

### 8.1 默认先单 Agent

确定性编辑直接领域命令；单对象生成通常一个 Run；只有可独立验收的多目标工作才拆子任务。规划者给出的 DAG 必须通过循环检查、引用存在检查、预算总和、scope 求交与输出可连接检查后才准入。

三种角色逐步扩展即可。

| 角色 | 输入 | 输出 | 决定范围 |
|---|---|---|---|
| 规划/编导 | 当前目标、作品摘要、约束、可用能力 | PlanProposal 与必要 DecisionRequest | 不直接批准批量付费 |
| 专业制作 | 固定目标、输入包、预算、产物契约 | 候选与检查记录 | 不自动采用 |
| 校验/审片 | 原要求、真实候选与使用位置 | 结构化问题、证据、修复建议 | 技术检查可自动判，主观选择按控制策略交用户 |

不能通过“多个 Agent 都说通过”替代独立证据。审片者需要读真实产物；无视频能力时不能声称核对过表演连续性。

### 8.2 消息与交付

以现有 production input/event 为基础增加 AgentMessageEnvelope。字段包括 messageId、sourceTaskId、targetTaskId、targetGeneration、planRevision、kind、payloadRef、evidenceRefs、ackStatus、createdAt。kind 为 fact/proposal/question/correction/handoff/result；result 必须指向已登记产物。

消息接收与应用分离，状态为 received、applied、superseded、rejected。重复 messageId 返回同回执；旧代消息可阅读但不能推进新代。Mailbox 是持久业务记录，等待仍由 Temporal 管理，不新起轮询 Agent 的后台循环。

### 8.3 接管只停受影响范围

在现有 `ProductionHandoff` 上规范化 package schema，包含目标、基线/当前修订、已完成事实、候选、外部在途、硬保护、待决定、预算、下一步和可接受交回类型。

接管立即阻止冲突任务的新效果准入；无依赖的兄弟任务继续。交回必须有真实对象/素材版本并通过原输出契约。“我做完了”但没有录音或蒙版时仍等待输入。人工交回建立新 generation，旧 Agent 结果保留为旧代候选，禁止覆盖当前人工版本。

## 9. 资源、预算与取消

ResourcePermit 是短期执行许可，包含资源类别、单位、lease、generation/fence 和释放策略。费用预留是另一类持久记录。初期单机使用 Postgres 配额与 Temporal 队列即可，不为顶级平台目标预先引入 Kubernetes 或第二套任务中间件。

| 资源 | 占用时机 | 释放时机 |
|---|---|---|
| 交互模型并发 | 实际发送/等待模型响应 | 响应结算或本地等待结束 |
| 供应商在途额度 | 接单前准入，接单后关联原票据 | 原供应商任务确认结束；本地超时不自动释放其事实 |
| CPU/GPU/临时磁盘 | 本地处理前 | 处理完成或安全停止 |
| 费用/数量预留 | 外部效果准入前 | 按确定结算规则完成；unknown 保留待对账 |
| 人工决定等待 | 不占本地执行许可 | 相应决定有效应用后解除等待 |

预算保持按一张图、一段视频、一句配音、一次文本生成结算的 Q11 原则。未来扣分账本使用 operationId + charge/refund kind 唯一约束、原扣金额退款、未知不退款。现阶段 runtime 的 images/tokens/seconds 与积分余额不混用，不提前让 R1 自动扣分。

取消的成功含义是平台停止推进。收到取消先持久化 admission barrier，再在安全点停止；不能宣称远端一定停止或退款。迟到产物允许进入原票据与隔离候选，不自动恢复已取消 Run，也不触发采用。

## 10. 可靠性、观测与产品投影

- spool 先保留当前单机形式，新增内容摘要、大小、原始/标准化产物区分、保留策略、磁盘容量 preflight 和恢复索引。迁到共享对象存储后先验证写入完成与 digest，再推进状态。
- 恢复协调只处理明确登记的未结算记录。保存 unknown 的原操作，不能靠扫描“很久没动”重发。
- 事件最少关联 runId、stepId、taskId/generation、operationId、planRevision、epoch、schemaVersion；UI、CLI、MCP 用同一序号补读。
- tracing 不记录密钥、完整原始 Prompt 或带签名下载地址。内容调试是授权读取的单独入口。
- 展示已产出、已采用、待选择、等待供应商、只差登记、已取消但外部待对账等业务事实；后台内部步骤默认折叠。
- 指标优先记录准入拒绝原因、首个可用结果延迟、unknown 占比/年龄、重复效果拦截、登记恢复成功率、用户暂停后新增派发数、错误候选应用数。
- Agent 的完成条件必须是可读取的 ArtifactContract 与命令回执；聊天最后一句“完成了”不影响状态。

## 11. 分阶段落地与迁移方式

以下是架构实施顺序，不更改 R1–R6 产品先后。

| 阶段 | 可落地内容 | 验收出口 | 产品门槛 |
|---|---|---|---|
| A，R1 可靠性整理 | 契约盘点、只读影子验证；关闭工作流恢复路径审计；冻结运行身份约定；结构化错误/恢复投影；保留已有行为 | 已有 R1 链路原 ID 可恢复，unknown 无重复派发，取消先于 start 不挂队列 | 不解冻三条停机边界 |
| B，R1 完成后基础重构 | typed domain adapter、Step/Effect 分层、ResourcePermit、outbox 退避与观测 | 一条现有文字链路和一条媒体链路先迁移，旧 Run 可查可恢复 | 逐条迁移，不能批量改旧记录 |
| C，配合 R2–R5 的领域接入 | 各领域只注册契约、编译与检查适配器，复用执行内核 | 新领域不增加核心 executeStep 的领域 if 分支，旧领域保护测试保持 | 按各版本验收后开放 |
| D，R6 Agent 平台 | AgentDefinitionRevision、选择评测、TaskAssignment、Mailbox、Handoff schema、有限委派 | 跨三目标任务局部更正、局部接管、重启恢复，不重复付费或覆盖人工版本 | R6 专业入口才开放 |
| E，R6 规模与外部 Agent | 外部能力协商、资源隔离、扩展作者发布与回滚、SLO | 支持能力缺失明确拒绝，跨入口回执一致，版本撤销不伤历史 | 基于实际单机负载再决定扩容 |

迁移采用先增表/字段，再双读、单写新契约，最后按链路切换。双读不代表双执行。每次只切换一种经过验证的 run kind；旧 Workflow 名和 Activity 名保持兼容，Temporal 变更需要版本分支与历史回放。现有 `GetVersion` 与 Production 的安全 Continue-As-New 不能直接删除。

## 12. 必须具备的验收场景

这些是后续实施时的验收设计，本轮未执行。

| 场景 | 期望不变量 |
|---|---|
| 相同 Run/command/message ID 并发提交同载荷 | 一份执行、一份扣额、一份产物登记，回同回执 |
| 相同 ID、不同载荷 | 冲突且零新副作用 |
| 取消信号先出箱，start 后出箱 | 仍启动原 Workflow 收敛 cancelled，供应商调用为零 |
| provider 接单后杀 worker | 原票据恢复、原输入、原路由；不重新提交 |
| dispatch intent 落库后、拿到票据前失联 | unknown 保留，不能因重启自动补发 |
| 已拿到媒体、候选登记超时 | 只恢复登记，产物 digest 相同，供应商调用总量不增加 |
| 暂停期间迟到回包与信号 | 保存产物，暂停不被清除，未派发任务仍停止 |
| Workflow 已关闭但 Run 为 interrupted | 恢复明确区分 closed/live；不会吞掉 resume 后永久等待 |
| Continue-As-New 与 worker 版本升级 | 工作流可回放，原子任务和 operationId 可追踪，不丢等待项 |
| 三个 Agent 修改相互独立目标，用户只纠正一项 | 只替代受影响 generation，合格兄弟产物保留 |
| 人工接管后旧 Agent 返回 | 原代结果隔离，不覆盖人工作品，不推进新代依赖 |
| 四任务等待用户，第五任务可独立运行 | 不占本地执行许可；若业务在途配额有限，展示明确原因 |
| 子任务尝试扩大 scope、预算、工具集合 | 在模型调用和效果准入前拒绝 |
| 记忆删除、来源撤权、角色版本撤销 | 未派发项停止；历史公开投影去敏；不从旧摘要复活内容 |
| Schema 错误纠正 | 错误请求与修复请求分别计量，已完成效果不重做 |
| UI、CLI、MCP 查询同运行 | 状态、等待、候选引用和恢复动作完全来自同一事实 |

验收先使用独立项目与有故障注入的假提供方；禁止改共享样例。真实付费小样只在相应能力与阶段获授权后执行。报告区分“源码已有测试”“本轮运行通过”和“真实供应商验证通过”，不相互替代。
