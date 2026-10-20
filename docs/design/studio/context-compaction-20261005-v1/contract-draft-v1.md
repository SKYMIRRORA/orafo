# G06：有界上下文压缩与恢复，后端合同草案

状态：待 Root 审批。本文没有授权产品实现，也不是已完成验收。

基线为 `.local/backend-build-core-method-memory-candidate-v1`，manifest SHA256 `6703812c48c887c5d02beaa8853c7a8ebc5d4fc85f559aa77cd5b46259462859`，729 个源文件。审计不修改需求矩阵。

## 1. 要解决的问题与第一片范围

目前普通 Run 每次把全部成功步骤的模型正文和工具结果重新附入请求。基础材料超过估计 24000 tokens 或完整消息超过 96000 UTF-8 bytes 就停止。安全停止已经存在，但没有受控压缩、质量检查记录或可固定的 ContextSnapshot。

第一片实现确定性结构压缩 `context-extractive-v1`：保留必需内容原文，把旧的、已完成且可精确回读的工具结果改成较小的类型化正文与原结果引用。无摘要模型调用，无新调度器，不生成长期记忆，不更改领域作品。它是受控派生投影，不是另一份作品正史。

这片只覆盖普通文本多步骤 Run。新建普通 Run 可明确选择版本化 `contextPolicy`；缺省保持旧行为。Film、story-outline、text-revision、protected-image、音视频/拼接、Prompt 实验、G01 Invocation 和冻结 Prompt 第一版明确不启用，不改变它们已经固定的来源/工具/预算。携带不支持的组合应在准入时 typed 拒绝，不能悄悄忽略 policy。原 Run 的 policy 不可用 resume 或 steer 改写。

模型自由正文、用户输入与不认识的工具输出不作语义摘要。即使本片完成，也不能声称任意长对话、所有创作决定簿、系列正史、跨会话 fork 已完成。大段自由文本无法安全缩减时给出具体阻塞和缩小资料/新建关联任务建议。

## 2. 必须保持的语义

| 内容 | 压缩规则 | 权威来源 |
|---|---|---|
| 当前目标、范围、允许工具、预算、当前 planRevision | 原值及版本；不让派生正文授权动作 | Run 与冻结准入 |
| 应用/未应用/拒绝/被替代的输入 | 保留 messageId、kind、原文、回执及适用 planRevision；未应用输入不是已生效要求 | runtime_inputs 与相应事件 |
| steer 的历史目标 | 保留原输入与顺序，明确旧目标被整段替换；不得推断某一个否决/纠正已撤销 | 现有 steer 语义 |
| 用户禁用项、硬约束、确认来源、否决方向、姓名/发音更正 | 当前有效来源的精确值及 pin 必须保留；不按关键词重要性删除 | 原冻结输入/G05 领域 source pin/实际词典来源 |
| 模型正文中的计划、待办或决定建议 | 原文保留且标记为模型输出；不能自动升格为已确认事实 | 对应成功 Attempt |
| ToolCall 与回复 | ID、顺序和配对完整；不能留下无回复的调用或伪造成功结果 | Attempt 的真实调用/结果 |
| 已发生动作、未知外部结果、产物 | 保存 operationId、原状态、去敏 job/receipt 引用、真实产物身份；unknown 不能摘要成失败或未执行 | Attempt、账务、原件与真实回执 |
| 记忆 | 所有实际消费历史的 retrieval pins 继续保留；压缩不获得免验证资格 | G05 MemoryRetrieval |

本文不新增通用 CreativeDecision 领域模型。没有结构化决定时只能保留可引用的原文和其来源，不能声称系统已经理解全部决定与否决。当前 `steer` 是替换整个 goal，不是字段级 Correction；压缩不得自行创造更精细的撤销语义。

## 3. 最小类型与存储

建议新增 `ContextPolicyV1`、`ContextSnapshotV1`、`ContextSnapshotPinV1`、`ContextResourceRefV1`；字段均严格解码，未知/重复字段拒绝。

`ContextPolicyV1` 固定 `schemaVersion:1, algorithm:"context-extractive-v1"`。第一版由服务端固定限额并写入准入，不允许客户端提高：每个不同输入最多一次派生；一个 Run 最多 8 次；单次本地计算最多 2 秒且受原 Run 剩余期限约束；至少保留最近两个完整成功步骤。数量/时限是本片提案，Root 可在实施前调整一次并固定版本。

`ContextSnapshotV1` 至少包含：

```text
schemaVersion, id, algorithm, generatorVersion, policy
scope {workspaceId, projectId, branchId, actorId, objectIds, sessionId, runId}
planRevision, targetStep, sourceRange {fromSeq, throughSeq, throughStep}
sourceDigest, inputMessageDigest, baseRenderHash
sourcePins[] {kind, operationId/messageId/id, revision?, sha256, bytes}
memoryRetrievalPins[], memoryIds[]
requiredState {goal, scope, planRevision, inputReceipts[], operationFacts[], artifactRefs[]}
projectionMessages[], resources[]
measurements {beforeBytes, afterBytes, beforeEstimatedTokens, afterEstimatedTokens,
              estimatorVersion, outputReserve, toolReserve, elapsedMs, providerCalls:0}
checks[] {code, passed, reference?}
state: published | no_gain | blocked | payload_deleted
blockingCodes[], publishedAt?, createdAt, digest, payloadDeleted
```

公开 inspect 不返回 provider 私有 continuation/推理载荷、凭据或签名地址。内部协议 continuation 若不能在不破坏提供方要求的情况下保持，整个原消息组不改写；第一片不得把它当可自由摘要的普通文本。

新增一张 `runtime_context_snapshots`，保存固定派生请求/投影、唯一 `(run_id, target_step, plan_revision, source_digest, algorithm)`、作用域、memory_ids、payload_deleted、digest。内部 snapshot ID 可由上述身份确定性生成；同源重复得到同一记录。无需新队列/后台 scheduler。迁移编号由联合源当时的下一个空位分配，不占用未确认编号。

`PromptRender.contextSnapshot` 保存 `{id,digest}`；原 Attempt 已经冻结的 Request/Render 永不重写。新的 snapshot 只供尚未 PrepareAttempt 的下一步消费。准备结果、发布事件和后续 projection 的起点必须可追踪。

资源只保存元数据引用，不另复制原输出正文。引用精确指向本 Run 成功 Attempt 的某条工具回复、原 SHA/大小与类型；不允许 arbitrary SQL、路径、URL 或其他 Run ID。大文本分页位置以 Unicode codepoint 为单位，返回原内容 digest、区间和 nextCursor；不按未经说明的 UTF-16/UTF-8 混合偏移。

## 4. 确定性压缩算法与检索

1. 在现有 Activity 中、原 Attempt 恢复分支之后、PrepareAttempt 之前组装候选。先读固定源范围，记录事件边界、已应用输入集、成功 Attempt 源哈希和 G05 历史 pins。
2. 保持基础 Prompt、当前 goal、必需材料、全部有效硬来源值、模型正文和最新两个完整步骤。新鲜 mailbox 输入不并入正在压缩的固定范围。
3. 只处理已知只读工具的旧结果。第一片 adapter 为 `memory.search`、`skill.load`，以及本片自己的 `context.resource.read` 分页结果。
   - memory.search 保留检索身份/状态/阻塞、所有 selected 精确值及其 role/source pins；选排理由和非必需诊断移到原记录引用。不得删掉其他历史检索的值再假装它从未影响后续生成。
   - skill.load 保留实际方法身份、版本/锁摘要和完整 instructions；依赖描述等可回读字段转引用。若 adapter 无法判定某字段可以移出，保持整段。
   - 分页结果回指原始结果，不能每次构造一层新引用。不得形成无限 resource 链。
   - 未知 schema、纯错误结果或调用配对不完整时原样保留/明确阻断；不能伪造省略后的成功结构。
4. 全量重新计算消息 bytes 和估计 tokens，检查所有必需字段和引用、scope、ToolCall 配对、完整 pins、源仍可读。投影没有严格减少两项压力，或仍超限，记录 `no_gain/blocked`，不得发布。
5. 不对上一次摘要再摘要。每次派生以原始固定源范围为依据；范围最大仍受 Run.MaxSteps 和本片策略限制。同一个 sourceDigest 的失败派生不能通过 resume 重复尝试，次数/时限耗尽明确停下。

读取工具 `context.resource.read` 为只读且限当前原 Run。启用 policy 的新普通 Run 在 admission 明确固定此工具能力；不得暗改已有 Run、已安装 Skill 或已冻结 Prompt 的工具白名单。第一片因此排除具有专属工具合约的 G01/专用路径。工具页必须计入后续上下文预算，不能凭每页小就无限累加。

初始触发为完整候选超过版本化 policy 输入预算，或达到其 80% 预警阈值。仍保留 96000 bytes 的独立硬闸；输入估计加原 MaxOutputTokens 和明确 toolReserve 必须落入固定 policy 总额。当前网关未提供真实上下文容量，此处只称安全的应用上限与估计，不冒称供应商 token 精确值。记录实际返回 tokens 可用于误差观测，但不得事后伪造当时预算。

## 5. 事务、输入竞态与原任务恢复

沿现有 G05 锁顺序：权限与项目记忆锁在 Run 行锁之前；然后按既有生产/领域依赖锁顺序核验。派生计算可在锁外完成，发布事务必须重读源 digest、PlanRevision、applied input 集与 control，避免长期持锁。

- 新 material 可以不增加 PlanRevision，因此必须比较完整 applied-input digest，不能只比 planRevision。
- 压缩期间新增输入仍为 mailbox 的 received 记录。暂停/取消/steer 按现有 control 闸立刻阻止新副作用。只有下一安全边界实际应用的输入才能改变有效上下文；发布时若已应用输入/目标变化，旧候选失效，下一次以新源派生，不修改旧 snapshot。
- `PrepareAttempt` 在同一准入事务中验证 snapshot 精确 digest/作用域/targetStep/原源依赖和 G05 pins，再保存冻结 Request/Render 与原预算预留。传入缺 pin、篡改内容或旧源时无新 Attempt/provider 调用。
- worker 在发布后、PrepareAttempt 前崩溃：恢复用同 snapshot 身份；PrepareAttempt 后崩溃：先走既有原 Attempt/spool/provider job 恢复，不重新压缩、不新建 generation。
- unknown_outcome、accepted_pending、dispatching 的原操作只能按当前真实状态核对。ContextSnapshot 可以记录去敏引用，但不能据此改变账务、判定未执行、跳过原操作或触发重新提交。
- 不可缩小/必需内容超限属于 `CONTEXT_REDUCTION_REQUIRED`，提供材料范围与明确下一步，不显示“重试将成功”。重复相同输入的 resume 不重新派生。同 G05 的来源丢失/遗忘错误仍为 `MEMORY_NEW_RUN_REQUIRED` 终态，不能为了恢复同 Run 自动换 retrieval ID。

已有 Temporal Workflow、RuntimeExecuteStep、原 /inputs 控制路径继续使用；不把内容/摘要写入 Temporal history，不增加第二个执行循环。若只需映射新的明确失败码，窄改现有 StepResult 分支并回归旧行为。

## 6. G05 交互与遗忘传播

`BindHistoryMemoryRetrievals` 当前从真实 settled render 与 ToolMessages 提取 pins。压缩后必须继续使用原源或 snapshot 中经过校验的完整集合，不能只扫描缩小后的 tool JSON。`validateAttemptMemoryRetrievalTx` 的 scope、actor、selected revision、ScopeDigest、实际领域 source 校验全部保留。

任何 snapshot 含有某 memory 的直接值、工具结果或经过该值生成的历史材料，都记录其依赖；不能因为压缩正文不含文字就删掉 pin。为匹配 G05 的保守 Run 级清理，先实现受影响 Run 的全部 snapshot 载荷清理，不尝试不可靠的语义级“只删一句”。

`memory.forget` 同事务清除相关 snapshot.projectionMessages、requiredState 中的敏感副本与资源标题/摘录，置 `payload_deleted`，只保留最小 ID、hash、操作与账务元数据。原 resources 没有独立正文副本；原 Attempt/检索/Prompt/spool 仍按 G05 清理。已经采用的领域 Asset 与交付文件不受本动作删除。

未派发步骤不得读取已删除 snapshot；历史 inspect 显示无法完整重建，不能自动从老 snapshot 或旧 tool page 恢复。停用/更正/领域源变化沿 G05 现有新 Run 要求；不暗中在原 step 再检索。权限撤销时 read/分页和最后准入均再次拒绝。新增 HTTP 原生 SQL/存储失败为 503，不能伪装 404。

## 7. 后端 inspect 契约与实现落点

本片不新增 public 生成 POST。`ContextCompiler.compact` 在已授权的普通 Run 的下一步内部执行；这不等于用户已经有压缩 UI。

- `GET /runtime/runs/{runID}/context-snapshots/{snapshotID}?projectId=…&branchId=…`：读取原固定记录及去敏检查结果，不重做派生；严格原 actor/workspace/project/branch/run，当前可读权限。未命中/不可见、禁止、临时失败分开处理，不输出 foreign payload。
- `GET …/context-snapshots/{snapshotID}/resources/{resourceID}?cursor=…`：只读原结果的一页，验证原 SHA 和删除状态，不更新 source、不查询新记忆、不调用模型。
- 现有 Run/Attempt 的 Render pin 和 compaction 发布/拒绝事件可定位上面的固定记录；必要的新 schema 由 OpenAPI/DTS 同步生成。

| 文件 | 最小变化 |
|---|---|
| 新 context_compaction_types.go / context_compaction.go | 严格类型、已知 adapter、必需字段/工具配对/压力与零收益检查 |
| 新 context_compaction_repository.go / context_compaction_http.go | 固定范围与派生记录、幂等发布、只读恢复与资源页 |
| compiler.go | PromptRender 增加 snapshot pin，刷新完整来源与估计 |
| activities.go | 原恢复路径之后接有界派生，不触碰已存在 Attempt 的请求 |
| repository.go | PrepareAttempt 最终验证；明确范围读 helper，不改历史正文 |
| types.go / http.go / run_admission.go | 新普通 Run 可选不可变 contextPolicy；严格组合与 canonical admission |
| tools.go | 显式 grant 下的原结果 read-only page；旧工具结果类型 adapters |
| memory_scope_write.go / memory.go | 同现有遗忘事务清 snapshot 载荷及引用副本 |
| 一份新增迁移 + OpenAPI/生成 DTS | 独立投影表、版本化字段与精确 GET response |
| 对应单元/PG/HTTP/Temporal 测试 | 以下验收，复用现有测试基础设施 |

实现前先按最终联合 source 再确认 next migration 与共享文件归属。第一片不修改 PromptStudio/Runtime UI，不扩 Session 平台、不实现 generic Session fork。

## 8. 最小验收与不通过规则

1. 确定性 fixture：超过原限制的多步真实工具 schema，压缩后严格变小且低于上限；目标、否决原文、姓名/发音修正、硬来源、selected memory 值、ToolCall ID/配对及全部 pins 精确保留。
2. 最新两个步骤、模型自由正文及 unknown 工具不误删；无收益/仍超限不发布；同输入恢复不再次派生；每 Run 次数及 deadline 有效。
3. 隔离 PostgreSQL 并发同 source 发布只有一条固定 snapshot；完整 source digest、planRevision、material 输入集、scope/actor/branch 不能篡改。
4. 压缩时收到 material/steer/pause/cancel：mailbox 回执正确；不吞新输入、不改原范围、不在 control 闸后发模型；下步消费最新实际输入。
5. 实际 HTTP handler：inspect 响应丢失后同 GET 得相同记录；外 scope/撤权/损坏/SQL故障正确拒绝；分页恢复原 SHA/区间，不产生新 retrieval 或 provider 调用。
6. 真实隔离 Temporal + 本地 mock provider：已有长历史 → 压缩 → 下一步完成；worker 在发布后重启仍一个 snapshot、一个新 step Attempt、一次该 step provider 调用。保留父步骤原件与回执。
7. 已存在 unknown/provider job/spool 三条恢复路径：先核对原 operation，压缩不产生第二 POST，不释放 unknown 预算，不改变已采用作品。
8. G05：历史 memory.search 经压缩仍 pin；source 变更/停用/forget 阻断后续 Attempt；forget 与发布/准入并发只能产生一个合法排序，无内容残留；显式新 Run 可重新检索，原 Run 不换 ID。
9. 原件缺失、payloadDeleted、错误 schema、断裂 ToolCall、不可访问引用均不发布/不发送；绝不根据摘要补造源事实。
10. 旧未启用 policy Run、Film/Story/Text/Invocation/FrozenPrompt 的现有源码和相关回归不变；没有压缩 UI 或真实供应商验收时分别标未完成，不能据后端测试把 A03/AI12 全产品矩阵改为完成。

Root 审批点：同意先实现这份有界确定性后端切片，且保留自由语义摘要、完整 Session fork、通用创作决定模型及 UI/真实验收为后续明确工作。数量与阈值在审批后固定；不得让实现过程中扩大为自动长期记忆或自动重试生成。
