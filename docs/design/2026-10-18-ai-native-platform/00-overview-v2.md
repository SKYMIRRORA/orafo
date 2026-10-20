# ORAFO AI 原生平台架构设计 v2

日期 2026-10-18。状态为详细设计评审稿，未实施。本文确定数据主权、执行边界、系统不变量和实施依赖；05–08 规定具体算法、事务、失败协议和验收。当前本机单人、Go 唯一后端、PostgreSQL、Temporal、原领域命令及 R1–R6 顺序保持。

平台的长期资产是可寻址和持续修改的作品、能够恢复和核对的执行记录、经过验证的专业方法。模型负责推断与生成；平台负责事实、权限、执行与交付语义。质量要体现为目标对齐、局部修改准确、返工减少、费用可解释和中断后可继续。

## 1 当前基线与规格入口

第一轮 [v1 总览](00-overview-v1.md)及 01–04 是初步架构草案，不能直接作为实现规格。其旧 CLI 数字、单一执行快照口径、所有步骤先模型再工具及取消无竞态等简化表达，在本轮明确修订。

工程同时有其他会话推进，本轮以 2026-10-18 14:22:02 新加坡时间的采样建立基线，重新核对了个人智能体 v1 和 CLI 0.2。24 个关键源码/说明文件的内容摘要保存在 [source-baseline-v2.json](source-baseline-v2.json)。后续实现若 hash 改变，先核对受影响契约。

14:31 后续检查发现五个基线文件已变更，主要为另一会话正在加入的服务端个人 runtime：旧个人 GET 拼接新的 profile/memory 读取，旧整文 PUT 已改为拒绝，Harness 增加个人执行与图像子任务分支。记录在 [source-drift-v2.json](source-drift-v2.json)。下表描述采样基线，不能据此声称这些新增路径已经运行验收；联合 resolver 与执行适配须接最新 owner 存储，不能继续调用旧整文保存接口。

| 已有基础 | 当前事实 | 必须接住的约束 |
| --- | --- | --- |
| Runtime | 十二态、Attempt、outbox、spool、原票据恢复、unknown 不重发 | 保留原身份和历史结算 |
| Production | 有限角色、DAG、generation、父子预算、并发限制 | 复用任务主权，不另造 AgentTask |
| CLI 0.2 | 560 操作、48 项缺完整契约；Ajv preflight；stdio MCP 5 工具 | 发现、类型、业务执行与作品交付分别验证 |
| 个人智能体 v1 | workspace+user 的 profile、显式 memory、task journal 与整文 CAS | 已有私人记忆，不复制为第二个可写真源 |
| Memory/Prompt | scoped pin/检索/遗忘、typed compiler、source map、实验和部分压缩 | 联合来源与现用助手仍需接线 |
| 领域编辑 | 命令、revision、租约、候选采用与使用位置 | AI 不能绕过当前领域约束 |

这是静态基线，不复用历史测试数量冒充本轮通过。交付事实见[当前进度](../2026-10-18-progress.md)，产品规则见 [R1–R6 主规格](../../superpowers/specs/2026-10-13-orafo-v1-design.md)。

| 详细设计 | 规定的内容 |
| --- | --- |
| [05 执行与事务协议](05-execution-protocol.md) | 聚合根、基数、PK/UNIQUE、T0–T5、锁偏序、发送承诺、取消、旧 epoch、应用事务、关闭工作流恢复、预算守恒 |
| [06 上下文与记忆协议](06-context-memory-protocol.md) | 联合 resolver、MVCC read set/fence、检索公式、预算装箱、压缩 oracle、Prompt IR、撤权/删除与缓存时间失效 |
| [07 能力与方法发布协议](07-capability-skill-release-protocol.md) | 服务端语义 oracle、schema 方言、五类投影、权限衰减、审批绑定、MCP 兼容、完整包例、依赖锁与发布 CAS |
| [08 智能体决策与评测](08-agent-planning-evaluation.md) | 执行策略、部分计划、保护保证等级、可信 patch、最小重计划、委派、模型路由与质量统计 |
| [有限协议模型](protocol-model.mjs) | 有界枚举取消、恢复、未知结果、重复登记、过期应用和预算争抢，并对删保护变体找反例 |

01–04 的未修订交互建议可参考；与本版协议冲突时按本文及 05–08 处理。长期设计不等于用户已确认实施，也不解除当前生成与文件交付边界。

## 2 上一版缺少的关键论证

同一动作在 API、领域 command、工具和 Skill 中的粒度不同，统一目录必须先定义基数及映射。版本冻结和现时权限也不同，旧 Prompt 内容可保持不可变，但来源可能已删除，连接可能已撤销。

数据库提交、物理发包、供应商接单、结果落盘和作品应用发生在不同时间。没有线性化点，幂等、取消和恢复都只是口号。一个 epoch 只能阻止旧协调者推进，不能撤回已经交给进程的发送许可。

作品保护也有不同强度。未选文字逐字不变可由可信 patch 保证；人物动机、叙事和视觉一致性需要语义检查及审阅。统一的 preservation=true 会给出不真实的承诺。

此外，一次采用不证明方法优越，一次失败不能自动变成长期禁令。运行执行与改进发布必须分开，改进候选通过固定任务评测后才更新默认版本。

## 3 总体架构

按职责划分四个逻辑平面，仍由现有 Go 服务与 worker 承载。

```mermaid
flowchart TB
  UI[Web 小拍 剧本 节点 CLI MCP] --> Intent[原始意图与作用范围]
  subgraph Control[控制平面]
    Intent --> Plan[策略选择与部分计划]
    Catalog[能力 定义 依赖锁] --> Plan
    Policy[权限 来源 预算复核]
  end
  subgraph Intelligence[上下文与智能编译]
    Resolve[领域事实与私人记忆联合读取] --> Compile[预算 Prompt IR 来源映射]
  end
  subgraph Execution[执行平面]
    Steps[步骤与效果账本] --> Temporal[Temporal 持久编排]
    Temporal --> Gateway[模型 本地处理 可选出站连接]
    Apply[领域应用事务]
  end
  subgraph Evidence[作品与证据]
    Receipt[原回执 事件 用量] --> Candidate[候选与检查]
    Work[已采用作品]
    Eval[固定任务与质量评测]
  end
  Plan --> Resolve
  Compile --> Policy
  Policy -->|步骤准入冻结| Steps
  Gateway --> Receipt
  Candidate -->|明确应用| Apply
  Apply --> Work
  Work --> Resolve
  Receipt --> Eval
  Candidate --> Eval
  Eval -->|版本候选与晋升| Catalog
```

数据库拥有业务状态与效果事实；Temporal 拥有编排历史，两者以事务 outbox 和回执协议衔接。Activity 返回不能代替数据库提交；另一个定时 Agent 也不能扫描任务后重调供应商。

当前部署继续为 Web、Go API、Go worker、PostgreSQL、Temporal 和本机文件存储。云、多租户、协作与远程发布需要独立产品决定。模块边界先体现为 Go 接口、数据约束和测试，不直接拆微服务。

## 4 数据主权与冻结粒度

| 聚合 | 唯一写入主权 | 其他层持有什么 |
| --- | --- | --- |
| 项目/分支/实体/采用/Clip | 原领域命令 | 带修订的来源引用 |
| 个人资料与私人显式记忆 | personal_agents owner 聚合 | 选中 projection hash/source generation |
| 计划与专业任务 | ProductionPlan/Task/generation | TaskAssignment 契约视图 |
| 执行及外部效果 | Run/Step/Attempt/Effect | UI journal 记关联，不自判最终执行状态 |
| 定义和方法 | 发布版本/精确 DependencyLock | 默认指针不改旧版本 |
| 产物与作品应用 | Artifact/领域 commands.result | Runtime 按原 commandId 重收 |

单步 Run 不强制创建 ProductionPlan。个人 task journal 记录会话经过，ProductionTask 负责专业制作分工，两者不因名称相近而合表。

Run 固定最大范围、DefinitionLock 和总预算；PlanRevision 固定当时的拓扑；每步 ExecutionSpec 固定本步 typed input、读写/外发集、来源、Prompt、工具、路由和子预算。Step 可有零次模型调用，或多次独立计量请求与工具效果。

operationId 固定一个逻辑效果，prepared 后 requestHash 不变。executionEpoch 防止旧协调者推进；taskGeneration 区分纠正前后产物，两者均不能代替供应商幂等身份。

默认回退只影响新 Assignment/Run。已有 Run 的后续步骤继续使用原 DefinitionLock；未承诺步骤换锁须显式计划修订、CAS、依赖重解和重新准入。

## 5 系统不变量

| 编号 | 不变量 | 必需机制 |
| --- | --- | --- |
| I1 | 同 operationId 不接受不同语义 | 唯一身份、canonical hash、冲突回执 |
| I2 | unknown 不自动变成未发送 | 单向 dispatch 状态、原票据查询、禁止第二 grant |
| I3 | 取消后不承诺新外部效果 | Cancel/send_commit 同一 barrier 线性化 |
| I4 | 已承诺效果可在取消后物理发送 | 如实保留在途集合，不能假称远端停止 |
| I5 | 旧 epoch 回执不丢且不获推进权 | 观察追加与当前执行分离 |
| I6 | 应用与取消/版本检查同事务 | CommandService 内部 project→Run 应用桥接 |
| I7 | 登记候选不等于采用 | candidate-only、明确采用、领域回执 |
| I8 | 父子数量/费用守恒 | 原子 escrow、互斥结算桶、幂等回收 |
| I9 | 必需事实不被相似度淘汰 | 精确来源、集合 fence、缺失阻断 |
| I10 | 删除后不能用派生副本新准入 | generation、tombstone、contains 图、物化发布屏障 |
| I11 | 更新定义不改在途语义 | DefinitionLock、单步 spec、版本化 adapter |
| I12 | 技术成功不伪装交付 | 分开返回、检查、采用、应用和真实文件 |

固定测试中的零违规不是对全部未来输入的数学保证。外部服务无幂等/查询能力时，平台不能承诺远端 exactly-once，只能保留 unknown 与可核对证据。

## 6 六个模块的具体决定

### 6.1 智能体

按确定动作、已发布可执行方法、单步生成、有限部分规划逐级选择。模型产出 typed action，服务端验证能力、依赖、scope、预算和检查器后才执行。manager 保有用户目标，specialist 返回产物或问题；只在独立验收、上下文可切分或复核证据独立时委派。

中途纠正计算字段/范围依赖闭包。ReplanCommit 与 send_commit 共享版本 fence，同事务发布计划、标记失效和保留节点；replacement 编译在事务外。旧在途结果按原身份核对，独立成果保留。算法与完整章节实例见 08。

### 6.2 MCP 与能力

CapabilityDefinition 拥有业务语义，ToolContract 是跨入口投影，API operation 与工具可以多对多。Go ValidateAndNormalize 是纯类型/语义 oracle；CLI Ajv 做本机 preflight，OpenAPI、MCP、function schema、UI 来自受控 IR。

方言不能表达的限制保留服务端 predicate，不静默删字段。stdio 与 HTTP 按实际宣称版本验证，协议取消与 Run 取消分开。HTTP 无 SSE 本身不能判不合规。出站连接保存真实身份、schema digest、票据、外发目的地与撤销 epoch。详见 07。

### 6.3 Skill

区分 instruction-only、声明式方法和隔离脚本。说明文件不能自动编译付费步骤。包身份包含 sourceKind/sourceId/version/digest，依赖解析为精确锁；签名证明来源，不证明质量或用户权限。

发布使用默认指针 CAS，升级比较类型、外发、预算与恢复变化。异步 accepted 只产生原 Run 引用，等待真实终态后才能绑定产物槽。07 给出完整 manifest 与失败时序；作者产品仍在 R6。

### 6.4 记忆

私人资料、项目记忆和领域事实保留 owner，用一个共享 ReadView 联合读取。几个独立 Pool/事务调用不能冒充一致快照。整文 CAS 中 task 变更不应令未变化的偏好投影无效，需投影 hash/source generation。

权限、事实权威、偏好适用分别裁决。v1 自由文本 note 不是模型可自证的结构化正史。精确事实与 optional 检索分流，后者才排序/装箱；中文、媒体区域和时间范围有版本化定位。删除先阻断资格，再按派生图清理；已承诺发送不能承诺撤回。详见 06。

### 6.5 提示词

AST→类型/单位→来源绑定→约束求解→预算→模型 IR→adapter→封存。source map 证明发送内容来源，不证明供应商内部遵从。cache key 包含用途、scope、删除/授权代次及时间有效边界，缓存命中仍复核权限。

先为当前完整 document 协议建兼容 adapter，再由可信执行器构造局部 patch。精确内容、结构化事实、语义与视觉保持分级承诺；G1 可逐字比较，G3/G4 保留真实检查与人工判断。详见 06、08。

### 6.6 Harness

纯编译不准入、不占费预算。准入、准备、send_commit、回执、领域应用、回执收集拆为短事务，网络不放在数据库锁内。不能外部持 Run 锁调用现有 CommandService 而制造反序死锁。

闭工作流恢复需确认执行链、CAS epoch、唯一 start-outbox 和固定 workflow binding。旧 v1 worker 不认识新 fence，必须排空、隔离或维护迁移。checkpoint 只是线索，恢复需折叠最新 Attempt、票据与 commands.result。详见 05。

## 7 成本 资源与用户交互

数量、计算资源、供应商费用与未来积分分别记录。父子划拨是 escrow 转移；knownReserved、unknownReserved、settled 为互斥桶。未知占额不能因超时释放后让另一个任务再花一次。Q11 仍按图、视频段、配音句和文本请求结算；当前生成积分扣还未接。

延迟拆为解析、读取/编译、排队、模型、验证和文件接管，人工审阅另计。截止时间逐层传播，资源等待不持数据库锁、不占本地执行槽。无基线前不许诺固定 p95；初次测量使用现有 1/4 并发、1/16 任务边界与有界项目规模，记录硬件/输入大小/供应商耗时。

UI 显示真实等待与下一操作。取消显示已阻止的新承诺与仍在途效果；unknown 提供原身份核对；候选审阅、应用冲突和无文件交付分别呈现。专业检查器默认折叠，但能展开本次依据、版本和检查结果。

## 8 设计验证与质量评测

运行 `node docs/design/2026-10-18-ai-native-platform/protocol-model.mjs`，在一项效果、两代次、一次并发改稿、两预算消费者的抽象中，执行模型枚举 282 状态/574 边，预算模型 53 状态/82 边，规定不变量未发现反例。[完整结果](protocol-model-report.json)保留各变体反例与可达序列。

五个删保护变体均找到反例：发送 fence 遗漏、unknown 重发、候选唯一约束遗漏、应用复核遗漏、预算检查与预留分离。模型还验证 send_commit→取消→物理发送及旧 epoch 回执仍可登记是合法可达序列。

这是有限协议检查，不是生产 Go、PostgreSQL、Temporal、真实网络或删除传播测试，也未证明故障下活性。实现阶段必须用独立测试档和可计数供应商验证相应假设。

质量评测另分契约集、并发故障集与模型质量集。事实/保护违规是硬门槛，叙事审美用成对盲评，保留弃权与分歧；按故事/项目族隔离调参与留出任务，超时、失败和 unknown 都在分母。shadow 只编译，不偷偷复制付费调用。默认晋升依据真实任务与返工，不由模型自评决定。

## 9 关键取舍

| 决策 | 替代方案 | 原因与代价 |
| --- | --- | --- |
| 保留 Go/Temporal | 换框架平行调度 | 复用真实约束；需维护自己的协议适配 |
| 联合 memory resolver | 单一可写记忆大表 | 保留隐私/事实主权；需读集与删除图 |
| 本地事务/outbox | 跨供应商分布式原子提交 | 外部不参与事务；承认 unknown 与人工核对 |
| send_commit 线性化 | 点击取消撤回所有网络 | 与现实一致；需解释已承诺在途集合 |
| 混合策略/部分计划 | 无限自由 loop/全固定 DAG | 兼顾变化与恢复；需验证计划和影响图 |
| 精确事实+可选召回 | 全向量决定上下文 | 约束不能漏；需结构化来源与排序基线 |
| IR+Go oracle | 五入口各解释 schema | 语义可核对；需方言编译和差分语料 |
| 固定锁/显式修订 | 在途跟随最新默认 | 保住授权与可解释性；更新有额外验证成本 |

## 10 实施依赖与退出条件

| 批次 | 内容 | 必须交付的可观察结果 |
| --- | --- | --- |
| A 当前可靠性 | 六条既有核心能力语义覆盖、隔离验证 interrupted 恢复、取消/发送/应用竞态 | 原 ID 恢复，不重复外部效果，现有领域保护不退化 |
| B 影子编译 | 三助手输入、联合只读 resolver、定义锁、旧全文协议兼容 | 零新增供应商调用，来源/保护/错误可对照，CAS/删除竞态有夹具 |
| C 一条文字链路 | 剧本选章修改、可信 G1 patch、G3 审阅、应用 fence | 改稿、取消、旧回执不覆盖新正文，候选保留 |
| D R2–R5 | 逐领域 typed adapter | 对应阶段验收，不增加平行执行主权 |
| E R6 | Skill/角色委派/作者台/记忆管理/外部连接/受控自动化 | 输入→固定版本→运行→检查→采用→发布/回退完整闭环 |

A 不全面重写 Run、不建设微服务群或新向量服务。图文配置、首帧视频和 MP4 仍按原任务处理，平台协议不代替 R1 文件交付。每次只做一个纵向结果，按影响选择测试，不恢复逐条证据包制度。

## 11 尚需实现验证的风险

1. 新锁偏序必须和现有 domain bridge、成员/租约、预算路径逐个核对。
2. 闭工作流不等于旧进程必然退出，legacy 发送权须证实已隔离。
3. 删除后迟到 compiler/indexer 物化必须验证 generation 和 contains 原子发布。
4. schema 与 Go 默认值仍需差分语料；规范可编译不等语义正确。
5. 语义和视觉质量有模型上限，协议正确不能代替真实作品评议。
6. 无供应商查询能力的 unknown 可能无法自动收敛，需要明确人工结论与最小保留策略。

这些风险有对应协议和验证出口；设计交叉审阅通过不等于实现已经可靠。

