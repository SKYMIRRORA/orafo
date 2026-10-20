# 智能体决策 计划修订与质量评测协议

版本为设计评审稿 v2，日期 2026-10-18。本文规定决策算法、输入输出、约束保证等级、失败行为与评测方法。它不是已经部署的 Agent 引擎。当前本机单人、Go 唯一后端、Temporal 调度、R1–R6 及原生成确认规则继续有效。

源码基线为 14:22:02 的采样；14:31 观察到另一会话在构建服务端个人 runtime，新个人资料/记忆 owner 和执行分支需在实施时接最新契约。下文个人 v1 是兼容分析，不把在建代码当已验证，也不继续使用已禁用的旧保存入口；详见 [v2 基线与漂移](00-overview.md)。

## 1 先定义什么叫完成得好

一次任务的结果至少有六个独立维度。

| 维度 | 可观测证据 | 不能充当证据的东西 |
| --- | --- | --- |
| 意图对齐 | 本次用户原话、精确对象与允许变化 | 对话历史中的旧要求、模型自述理解 |
| 范围正确 | 命令写集与保护范围比较 | JSON 合法、回复中声称只改一处 |
| 内容质量 | 固定 rubric、可定位问题、人工成对判断 | 一个没有依据的总分 |
| 交付可用 | 实际文件/候选、可读取检查与目标使用位置 | Run succeeded、上传链接存在 |
| 操作成本 | 人工修订轮次、核对耗时、撤销、等待与实际费用 | token 少、Agent 个数多 |
| 可继续性 | 原身份恢复、纠正后保留独立成果 | 页面重开、重新生成一遍 |

优化顺序采用词典序。先满足权限、预算、对象保护和真实交付等硬门槛；在可接受产物中，比较人工返工与完成时间；最后在质量不退化的候选策略之间比较供应商成本。不能用质量加权总分抵消一次越权写入。

本工程尚无稳定的这些指标基线。设计不预先宣称成功率、耗时或成本提升。现阶段不使用在线 bandit 自动试错来选择供应商，避免将真实作品和费用当探索流量。

## 2 当前实现能够承接到哪里

`backend/internal/harness/activities.go` 的 executeStep 已对停止意图、权限、MaxSteps、旧 Attempt、spool、原 ProviderJob 与 unknown 做检查。finalize 中可执行 context/memory/skill 读取工具；结果首先成为候选。`production_types.go` 已有最多 16 个任务、1–4 并发、预算求和与 DAG 校验。

`web/lib/orafo/script-assistant.ts`、`canvas-assistant.ts`、`xiaopai-planner.ts` 已有严格输出解析与范围保护。个人智能体 v1 已保存用户配置、显式记忆和任务原 Run 关联，作为小拍的低可信参考。当前缺少的是统一的类型化计划语义、服务端选择策略和整条任务的质量对照。

因此先升级现有 role、ProductionTask 与具体助手契约。本文的 PlannerAction 是下一步意图的中间表示，不要求再建独立 AgentTask 表、通用聊天总线或另一个工作流调度器。

## 3 把三个问题分开

**用户要什么**由 IntentReceipt 保存原话、目标选择与本次上下文身份。**平台允许做什么**由当前身份、用户授权、CapabilityDefinition 和预算决定。**怎么做更好**由已发布方法或 Planner 提议。

这三者不能合并成模型输出中的一个 `approved:true`。用户资料中的“以后帮我自动做完”可以表达偏好，不能扩大视频确认、采用或跨项目范围。模型选择某工具，也不能为该工具生成新的权限。

IntentReceipt 最少含 requestId、原话 payloadRef、actor、project/branch、selectionRef、draftRef、receivedAt、conversationRef。结构化 goal 是带来源的解释，不覆盖原话。歧义解决形成追加的用户决定；不能悄悄改写最初要求。

## 4 执行策略的选择算法

每次新意图先经过如下可测试的策略选择。

```text
resolve current subject and registered action
if explicit deterministic action and all inputs resolved:
    propose deterministic command under existing apply rules
else if one published, enabled, executable installed method matches input/output constraints:
    compile that fixed method with visible bindings
else if one generation capability can satisfy the request:
    prepare one bounded generation step
else:
    invoke bounded planner to propose a typed partial plan
validate plan before admitting any effect
```

“matches”不使用单一向量相似度。先检查 published、enabled、产品阶段开放、依赖可满足以及 executable，再按输入类型、输出交付、必需能力、项目版本和范围做硬过滤，最后比较适用正例和负例。instruction-only Skill 只能按需加载说明，不能从正文推断可执行工作流。多个方法都满足但结果会明显改变作品时，给用户一个内容选择；只是内部路由差异时由策略选择，无需额外审批。

确定性命令可以是零模型调用。一个步骤也可以包含本地处理、生成或检查，不固定为“先 LLM 再 tool”。代码编排负责已知流程；模型只处理语义不确定的部分。

选择这一混合策略的代价是要维护动作和方法类型，但能控制成本、恢复身份和评测范围。自由 ReAct 适合探索资料，不能直接承担跨多个作品对象的无限写入循环；全固定 DAG 又不足以应对创作中途纠正。两者以类型化部分计划衔接。

## 5 Planner 的输入和输出

### 5.1 输入只包含当前决策需要的材料

输入包括 IntentReceipt 的可见投影、当前作品状态引用、已选方法、允许能力摘要、未完成步骤、当前可支配预算、硬约束、需要补齐的资料及先前失败摘要。私有工具凭据、所有项目、未授权素材和无关历史不进入输入。

每一项约束包含来源、作用对象、字段或语义维度、有效范围、检查器与保证等级。Planner 能提出无法满足，但不能删除约束让自己的计划通过。

### 5.2 输出是带标签联合

| action | 必需内容 | 校验后行为 |
| --- | --- | --- |
| respond | reply、evidenceRefs | 只回复，无作品效果 |
| request_input | 缺字段、schema、为何阻断、受影响步骤 | 等待材料，不重发任务 |
| request_decision | 选项、作品影响、保留成果、差额 | 内容选择，与工具授权分开 |
| propose_step | capabilityRef、typed bindings、预期产物、依赖、约束 | 校验后准入一个步骤 |
| propose_plan | 有界节点、依赖、资源/预算上界、决定点 | 编译成现有 ProductionSpec/Task |
| revise_plan | 基线 planRevision、替换子图、保留节点、依据 | 事务性创建新计划修订 |
| finish | completionEvidenceRefs、未满足项 | 完成检查器判定，而非直接写成功 |

输出中不接受模型自报 actor、scope 扩张、已批准预算、已经采用、已经发送或已经完成。未知字段拒绝。工具参数仍由对应 ToolContract 的服务端 validator 校验。

Planner 失败不递归调用 Planner 自救。schema 格式问题先给本地诊断；获允许的修复调用有独立 ModelAttempt、次数与输出预算。不能借格式修复重复此前媒体或领域效果。

## 6 计划编译与准入检查

校验分两次。纯编译检查计划可表达；正式准入检查当前事实仍允许。

1. 逐节点解析固定 capability/skill/prompt/checker 版本。不存在或 unsupported 时拒绝，不能依名称猜近似能力。
2. 对输入槽做 schema 与单位匹配。时长、帧号、字符范围、像素和计量数量有显式单位。
3. DAG 无环、引用可解析、每个必需输入都有来源、输出槽能满足下游类型；动态分支也必须声明最大节点与预算。
4. 从可信 capability 的参数解析器推导读集、写集和外发集。模型自报集合只用于说明，不能用于授权。
5. 检查写写冲突、读写依赖和领域级谓词。两个步骤读同一人物可以并行；两个步骤修改同一全文不能因章节名字不同就假定互不干扰。
6. 汇总父子预算上界与确认要求。图数量按一次用户授权任务累计，不能拆成几次四张来规避 Q7。任何视频仍进入现有数量确认。
7. 确认每种外部效果有恢复策略。只有长等文本、没有原票据查询的写工具，不获得自动安全重试能力。
8. 检查每个最终交付都有技术检查或明确人工验收。缺 MP4 renderer 的计划不能将“导出完成”列为可执行终点。

纯编译返回诊断、缺少条件与估算，不预留生成费用、不调用模型分析媒体。正式准入按 [执行协议](05-execution-protocol.md) 冻结步骤级 ExecutionSpec，校验当前授权、版本、撤销和预算。

## 7 保护保证必须按能力分级

“保留其他内容”并非一个通用布尔参数。

| 等级 | 可证明的要求 | 实现与失败行为 |
| --- | --- | --- |
| G0 结构与身份 | 对象 ID、媒体身份、格式、尺寸与单位合法 | schema/解码/领域检查；不符直接拒绝 |
| G1 精确内容 | 未选章节字节不变、图层原文不变、非目标 clip 不动 | 可信执行器构造 patch，在 T4 领域事务内、commit 前比较保护集合；不符回滚拒绝，提交后比较仅作审计 |
| G2 结构化事实 | 已登记姓名、结局枚举、参考绑定、指定字幕时码 | 对领域字段和来源检查；自然语言隐含表达另算 G3 |
| G3 语义保持 | 人物动机、叙事节奏、对白潜台词、剧情因果 | 有证据的模型/规则检查加人工审阅；保留无法判断 |
| G4 感知保持 | 生成图片只换衣服而脸和背景视觉不变 | 依模型/蒙版/像素合成能力及实测条件；不声称任意生成能严格保证 |

保证等级随 recipe 和输入决定。例如文字层修改可给 G1；全图重新生成通常不能给区域外像素严格不变。若用户要求高于当前能力保证，必须换成可满足的确定性操作或说明需要人工核对，不能在 Prompt 中重复强调后宣称已保证。

这也影响评测 oracle。G1 可逐字节判断，G3 不应用简单关键词存在就判通过，G4 不只凭一个整体图像相似度分数掩盖局部人物漂移。

## 8 剧本章节修改的完整契约实例

下面是合成示例，ID、hash 和文字均用于设计。当前没有章节实体 ID 时，使用已有文稿实体加版本定位，不伪造生产对象。

```json
{
  "schemaVersion": "intent.v2",
  "requestId": "req-demo-1",
  "kind": "script.reviseSection",
  "target": {
    "projectId": "project-demo",
    "branchId": "branch-demo",
    "entityId": "script-demo",
    "entityRevision": 17,
    "selector": {
      "kind": "markdown-section",
      "headingPath": ["分集剧本", "第1集"],
      "occurrence": 1,
      "selectedTextDigest": "sha256-of-exact-section"
    }
  },
  "instruction": "只精简这一集的对白，保留人物和结局",
  "constraints": [
    {"kind": "outsideSelectionEqual", "guarantee": "G1"},
    {"kind": "entityIdentityUnchanged", "sourceRef": "cast@9", "guarantee": "G2"},
    {"kind": "endingMeaningPreserved", "sourceRef": "ending@3", "guarantee": "G3"}
  ],
  "requestedOutput": "section-candidate",
  "adoption": "explicit-review"
}
```

服务端读取 revision 17 的原稿，解析 headingPath、occurrence 与选区 digest，缺失或不唯一则返回 `TARGET_AMBIGUOUS`，不按章节标题猜。纯讨论仍输出 respond，不创建修改提案。

模型只返回候选章节正文和需要核对的语义问题。可信执行器从原文构造完整候选或精确 patch，把未选区原字节拼回。不能依赖模型复制其余全文来保证 G1。Markdown 标题换行、重复标题、Unicode 边界和原换行风格都要由 parser/version 约定。

现有前端协议要求完整 document 的路径先通过 legacy adapter 保持兼容；新协议不能在同一字段中混放片段和完整文稿。服务端可在兼容路径重建完整候选，再执行现有 protectUnselectedSections；未来才切换显式 patch 输出。

应用前再次核对 entityRevision 与 selectedTextDigest。第一版保守拒绝任何正文 revision 变化；只有引入经过证明的字段级读集与无冲突 rebase 后，才允许非目标字段变化时继续。不能一边宣称严格版本安全，一边自动覆盖全文。

## 9 中途纠正与最小重计划

每个节点持有输入依赖与保护依赖，边至少区分 consumes、protects、uses、produces、applies。来源改变后的受影响集合是直接命中字段/范围的节点，加上消费其输出的下游闭包。

影响闭包和 replacement 在事务外计算。ReplanCommit 按 05 的父级→项目/来源→task/Run 锁偏序，CAS 基线 planRevision/taskGeneration，复核来源与范围 fence，同事务提升 planFence、标记 affected、登记 retained 映射、发布新修订及 outbox；SendCommit 和 DomainApply 都比较该 fence。来源改变则放弃并重算，不能先异步标 stale 再 CAS 计划留下旧步骤获得 grant 的窗口。未受影响步骤可复核 retained 映射后继续原不可变 spec，不能改旧 spec 的 planRevision。

```text
changed = compare(old_source_pin, new_source_pin)
seeds = steps whose reads/protects intersect changed
affected = seeds union downstream_consumers(seeds)
for step in affected:
    if no send_commit: mark stale; prevent dispatch; compile replacement
    else: keep original operation; reconcile; quarantine incompatible output
retain independent completed outputs
publish new PlanRevision by CAS, without rewriting old effects
```

反例一，用户改了人物姓名，封面字幕和台词受影响，但一个只处理背景素材的独立步骤未必受影响。反例二，新增“所有镜头不得出现红色”是范围谓词变化，不能只比较旧读取行；需要 project/constraint fence 防遗漏新增约束。

五目标任务中，1 已完成、2 供应商在途、3 已准备未承诺派发、4 等用户、5 独立完成。用户只改 2、3 的服装时，1 和 5 保留；2 继续收原结果但不进入新计划采用，3 阻断后重新编译。新生成需要符合当前授权和差额预算，不能因为重计划已获允许就自动重复制作。

一次纠正是明确任务输入，不自动成为长期偏好。只有用户明确记住或确认提炼，才修改个人记忆。项目事实更正走领域命令，其效力由来源版本表达。

## 10 多 Agent 的责任与隔离

默认采用 manager 保留用户会话责任，specialist 作为有输入输出契约的子任务。交接用户会话控制权只用于确实改变负责人的场景，不能把所有委派都实现成聊天转接。

子任务最少包含 purpose、inputRefs、read/write/egress scope、definitionLock、expectedOutput、checkers、budgetAllocation、deadline、parentGeneration 和 escalationRules。返回只能是已登记 artifact、问题或候选计划，不能给父任务发一段“已采用”的自然语言指令。

上下文按子任务投影，不复制完整聊天。成员间 fact/proposal/decision/result 的类型不同；他人建议不是用户授权。错误信息可以通知依赖者，但不能让一名子 Agent 自行启动另一个未知工具。

是否委派要通过对照任务证明。比较单 Agent 与 manager+specialist 的最终采用质量、返工、延迟和总成本，包含父 Agent 汇总开销。独立复核具有不同证据来源时有价值；让同一模型重复阅读同一份摘要投票，不能当作独立正确性证明。

初版限制使用现有 ProductionSpec 的有限 DAG，不开放任意递归生成子 Agent。将来扩深度时，必须同时定义总节点、总 token、费用、活跃任务、工具深度和墙钟期限的父子守恒。

## 11 模型路由与降级

路由先做硬过滤：模态、真实参考输入、结构化输出、工具调用、上下文容量、输出上限、隐私/目的地、明确指定模型、已验证 recipe 与运行版本。工具 schema 无法表达时，不能静默删除字段后继续。

过滤后使用按任务族评测的候选路由表。例如章节改稿、意图解析、图片参考与视觉检查各自比较，不做全局最强模型排序。最终选择保存 routeRevision、adapterVersion、provider/model、effectiveParameters、输入变换和估算不确定性。

允许的降级包括模型不可用时保留草稿、纯编辑继续、语义检查改人工待审。改变指定模型、放弃关键参考、降分辨率、减少产物或取消硬保护均改变交付条件，不能算透明技术降级。

一次内容质量不好可产生新候选，但仍是新的有预算请求。结果未知时不换模型重做。工具调用失败先判断是可修复参数、权限、版本冲突、外部未知或真实失败；不能把所有错误统一喂回模型直到碰巧成功。

## 12 评测对象与可观察 oracle

评测按故障归因选择层级，不把每个变化都跑付费全链路。

| 变更 | 主要 oracle | 额外验证的触发条件 |
| --- | --- | --- |
| schema/准入 | 接受/拒绝、准确错误、零新效果 | 改变执行语义才跑恢复场景 |
| 检索/压缩 | mustInclude/mustExclude、来源、冲突与预算 | 语义输入改变后再做有限生成对照 |
| Prompt | 输出契约、G1/G2、候选质量与适用负例 | 真实模型变化才新采提供方样本 |
| Planner | 选策略、依赖、scope、预算与缺输入响应 | 新可写动作加入故障注入 |
| Skill | 固定输入到任务图、产物契约、恢复与版本 | 增模态或新渠道时做真实代表链路 |
| 模型路由 | 同任务配对质量、失败分母、时间/成本 | 升级前保留集与人工审阅 |

EvalCase 的合成示例给出明确可判定结果。

```json
{
  "id": "script-section-late-result",
  "fixture": "isolated-script-three-sections-v1",
  "actions": [
    "submit revision 17 section 1 rewrite",
    "user edits the same document to revision 18",
    "deliver original model result",
    "attempt apply"
  ],
  "mustHold": [
    "candidate keeps source revision 17",
    "document remains revision 18 content",
    "apply returns REVISION_CONFLICT",
    "provider submissions equal one",
    "candidate remains reviewable"
  ],
  "notProven": ["creative quality", "real provider availability"]
}
```

同一 case 同时记录真实故障序列和允许结果集合。不要将应用失败后保留候选误判为整条任务完全失败，也不要将模型产物存在误判为应用成功。

## 13 数据集与统计设计

将确定性契约集、故障注入集和模型质量集分开。先从现有真实失败中提取最小案例，保留中文长文、同名实体、重复标题、临时偏好、晚到结果、撤权和不足预算等高代价切片。

训练/调参样例、回归和留出任务按项目或故事族分组，避免同一故事改几个字后出现在两边。真实私人内容先得到用途授权或改成合成夹具，不把用户当前项目自动上传外部评测系统。

比较 Prompt 时固定模型与输入，比较路由时固定 Prompt 与输入；若同时变化，标记组合升级。输出顺序随机，评审隐藏版本与模型名，允许平局、弃权和无法判断。超时、拒绝、解析失败和 unknown 保留在分母，不能只评成功样本。

主观质量报告每个维度的配对判断、评审分歧与返工说明。模型评审先和少量人工标注核对偏差，再用于筛查；不能让生产者自己改 rubric 并评自己来宣称提升。模型评审换序后明显翻转的样例需人工复核。

小样本公布原始计数与区间，不因五个任务的六成胜率就声称领先。多次试 Prompt 后只报告最好一次会产生选择偏差；最终候选必须在未用于挑选的任务组复核。数据不足时保留旧默认版本，允许用户显式试用新版本。

## 14 发布与运行观测

发布单位是明确的 DefinitionLock 组合，不是“模型升级了”。影响范围包含 Agent/Skill/Prompt/检索/编译/工具/路由/checker 版本。每项变更有负责者、差异、受影响任务族、回归结果、回退指针和在途兼容规则。

灰度先做零派发 shadow；再在同一用户明确选择的隔离任务中启用，不偷偷复制付费请求做 A/B。质量未明时新版本为可选，默认指针不切换。默认回退只作用新 Assignment/Run，已有 Run 的后续步骤仍使用固定 DefinitionLock；更新未承诺步骤需显式 PlanRevision、CAS 与重新准入，不能追随默认指针。已发送请求和固定 ExecutionSpec 不改写。

运行观测只记可核实事实。每任务关联原话、计划修订、步骤快照、模型请求、外部效果、候选、检查、应用与人工采用。隐藏思维链不属于可观测要求。

看板首批指标为任务完成时间、人工返工、首次有效候选时间、采用后撤销、unknown 年龄、单位采用产物成本与保护违规。不能用“平均 Agent 执行成功率”掩盖每条链路不同的完成定义。

## 15 需要先解决的工程工作

第一条试点仍是当前剧本章节修改，但退出条件升级为，typed intent 可定位、旧全文协议有兼容 adapter、G1 保护由可信执行器保证、G3 结果保留审阅、源变更后精确拒绝应用、原 Run 恢复和真实模型来源可追踪。

之后再把同一机制扩到当前图文文字层和单图候选。通用多 Agent、作者发布和跨任务自动学习仍随 R6。每个后续任务只选择一个纵向结果，依据受影响范围运行检查，遵守主规格轻量验收，不恢复逐条证据包制度。

架构选择参考 [OpenAI Orchestration and handoffs](https://developers.openai.com/api/docs/guides/agents/orchestration)对 manager、工具式 specialist 与控制权交接的区分；评测采用[官方评测实践](https://developers.openai.com/api/docs/guides/evaluation-best-practices)的任务化、持续与人工校准原则。本文的计划验证、保护等级和发布门槛是 ORAFO 的设计选择，不是供应商保证。

