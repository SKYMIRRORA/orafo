# ORAFO 提示词、智能体、Skill、记忆与 Harness 深设计

> 路径校准（R-1021-09）：下文标出的历史来源路径未随当前源码交付，保留其原出处；不把旧宿主组件、私有任务记录或外部参考仓库当作现行可用入口。当前入口见 [项目说明](../../README.md)。

> 2026-10-18 已补充基于当前 Go、web、CLI/MCP 源码的[AI 原生平台总体设计与逐模块优化方案](2026-10-18-ai-native-platform/00-overview.md)，包含现状差距、统一契约、迁移路线与验收。下文保留长期规格；新方案不代表功能已经交付，也不解除 R1–R6 和三条停机边界。

修订日期为 2026-09-15。本文件补充主方案第 8—14 章，规定产品操作、编译数据、执行状态和完成证据，是后续实现必须遵守的规格，不声称功能已实现。本文中的示例 ID、预算数量与测试内容用于规格演示。

## 0. 设计结果与约束

这套系统必须让创作者回答五个问题。

1. 这次制作使用了哪些目标、设定、参考、专业参数与方法。
2. 哪些内容可以变化，哪些必须保留，当前能力如何验证。
3. 谁在决定下一步，什么需要本人选择，何时可以接管。
4. 修改提示词、事实或方向以后，哪些未执行工作改变，哪些已产出内容仍可用。
5. 失败或返回项目以后，如何继续，同时不重复制作、遗忘纠正或破坏已采纳内容。

共用主方案的 CommandService、冻结 AgentScope、Constraint、PlanRevision、RevisionPackage、Asset/Take、ChangeSet、BudgetLedger 与审批。Temporal 是唯一持久调度服务。本文件定义的 Invocation、Experiment、MemoryRetrieval、DraftBatch 等对象是业务记录或现有 Run 的关联，不能另外启动调度循环。

普通改标题、移动图层、已知参数的确定性修改直接走领域命令。不强制经过 Prompt 编辑、Skill 选择、多 Agent 讨论或计划审批。

## 1. 一条可追踪的数据链

### 1.1 使用既有实体，补足缺失字段

| 对象 | 权威与身份 | 必须补足的字段或关系 |
|---|---|---|
| ProductionTask | 用户要完成的工作 | deliverableRequirements、验收人、关联 RevisionPackage/Run；不以 Run 成功代替验收 |
| PlanRevision | 被选择的制作方案 | 目标/保护条件、EditRecipe 版本、读集、写集、使用位置、允许重做范围、用户决定点 |
| InputBundle | 统一输入编译结果，复用画布与工具设计 | 收集 PortSpec/Binding 对应的已解析文本、对象、素材、区域与时间输入；PlanRevision/PromptRender 引用同一 bundle 版本 |
| PromptDefinition / PromptRevision | Prompt 的稳定身份与不可变发布版本 | 用途、模态、section 引用、变量 schema、输出 schema、能力条件、作者、测试集 |
| PromptRender | 一次确定输入的编译结果 | 完整依赖清单、绑定值、source map、消息/工具 schema 引用、结构化控制、预算估算、内容 hash |
| AgentDefinition / AgentDefinitionRevision | 专业 Agent 的定义与版本 | 职责、触发/负例、能力要求、允许 EditRecipe、交付 schema、协作与升级规则 |
| AgentRun | 一次获授权执行 | definitionRevision、sessionId、planRevision、scopeSnapshot、controlProfileRevision、budgetRef、等待条件 |
| Skill / SkillVersion | 可复用专业方法 | 输入输出、步骤说明、引用资产/Prompt/EditRecipe/Workflow 版本、测试与适配条件 |
| SkillInvocation | 一次采用某版本方法的记录 | skillVersion、inputBindings、planRevision、runRefs、输出与检查；状态从这些事实投影 |
| ContextSnapshot | 某个 Step 的可见上下文 | 指令、资料、域事实、记忆检索和用户纠正的精确引用，隐藏/裁剪理由 |
| MemoryEntry | 偏好、候选经验等需独立维护的条目 | kind、owner/scope、来源、确认人、适用条件、有效区间、版本、状态；不复制项目正史成为第二真源 |
| MemoryRetrieval | 某个 Step 的检索解释 | 查询、访问范围、候选、选用/排除理由、冲突、最后确认的领域版本 |
| HandoffPackage | 人或 Agent 的交接材料 | 工作目标、已完成事实、产物、待决定项、保护条件、当前版本、下一位负责人 |
| EvaluationRecord | 针对某个版本的检查 | rubricVersion、targetRefs、checkerVersion、逐项证据、人工决定，不存空泛总分代替结果 |

这些名字允许采用主项目既有命名实现。不得因为表中有一个对象名，就机械地增加一个服务、一个数据库或一个 UI 页面。

### 1.2 冻结点

| 时点 | 固定的内容 | 可以后续变化的内容 |
|---|---|---|
| 用户提交任务 | 目标对象与版本、范围、原话、任务控制和预算授权 | 新输入可以形成修订，不能改写这条输入 |
| 计划被选择 | EditRecipe、步骤、保护规则、试样与采纳规则 | 新方向建立新的 PlanRevision |
| Step 准入 | Agent/Skill/Prompt 版本、检索结果、变量值、路由能力、工具目录 | 下一 Step 可编译新的快照 |
| 外部制作提交 | 实际请求、引用素材、参数、operationId、渠道、计量预留 | 只能取消、查询或形成新制作，不能编辑已提交请求 |
| 候选被采纳 | Take、检查记录、适用范围、采纳人 | 新采纳是新决定；旧记录保留 |
| 应用到作品 | 当前版本检查后的 ChangeSet 与 Clip 替换映射 | 用户继续编辑形成新版本 |

“固定引用”是事实固定，不是撤权例外。后续执行仍检查当前访问权限、停用状态与删除状态。

### 1.3 共同命令字段

所有写命令沿用主方案 CommandEnvelope，另按各命令 schema 提供 expectedRevision、reason 和必要的 artifactRefs。表中的命令名表示领域操作，不要求实现成同名 HTTP 路径。

命令返回 commandId、acceptedRevision 或 operationRef、applied/accepted/conflict/rejected 的明确结果。accepted 表示已保存并等待执行，不能在 UI 上显示成操作已经生效。查询与预览不写作品，付费试运行必须创建独立预算受控 Run。

## 2. Prompt 工作台与编译系统

### 2.1 用户实际编辑的内容

工作台提供“目标与表达、专业控制、参考绑定、变量、编译预览、试验结果”六个区域。它们是能力分区，不是要求每次制作打开的六个面板。对象现场只呈现本次制作需要的输入和继承；可复用定义、版本发布与实验放在作者页。第 12.5 节规定这两个入口的切换与冲突处理。普通用户看到作品术语，开发视图可检查最终请求。

| 内容 | 作者与编辑入口 | 示例 | 进入执行的方式 |
|---|---|---|---|
| 用户创作要求 | 对话、对象编辑器、Prompt 工作台 | 把服装改深蓝，保留原对白 | 任务输入与修改约束 |
| 专业控制 | 模态对应的结构化表单 | 衣服材质、口吻、镜头机位、发音、负面参考 | 先解析到领域参数，再由路由适配 |
| 项目事实 | 设定集、商品资料、正史 | 角色身份、产品规格、价格 | 经权限和版本校验的字段引用 |
| Agent 指令 | Agent 作者界面 | 何时提出方案、如何检查 | AgentDefinitionRevision 引用的 section |
| Skill 方法 | Skill 作者界面 | 先检查素材再试样 | SkillVersion 引用的指令与步骤 |
| 运行事实 | Harness 编译器 | 已否决方案、当前待处理项 | 有来源的 ContextSnapshot |
| 提供方参数 | 高级参数页 | 实际支持的尺寸、seed、音频格式 | capability schema 校验后发送 |

专业控制不等于往字符串尾部追加形容词。用户输入“脸不变”先落入保护约束；“衣服为深蓝棉布”落入可修改属性；“时长不变”落入时间条件。参数页说明哪个值是明确请求、哪个是默认、哪个来自项目继承。

原始文本编辑区可补充表达，但不能解锁已锁字段、覆盖权限或隐藏相冲突的专业控制。冲突时展示两者来源，并要求选择生效值或生成明确的例外。

### 2.2 PromptRevision 的具体数据

一个发布版本至少包含以下数据。

    id, definitionId, revision, purpose, supportedModalities
    sections[{ sectionId, revision, role, order, inclusionCondition }]
    variables[{ name, type, required, defaultRef, bindingKinds, validation }]
    controlsSchemaRef, outputSchemaRef, capabilityRequirements
    referenceSlots[{ name, acceptedTypes, minCount, maxCount, semanticRole }]
    exampleRefs, negativeExampleRefs, testSuiteRef
    compilerCompatibility, authorId, status, contentHash

变量类型包含 text、enum、number-with-unit、boolean、list、object-ref、asset-ref、time-range、region-ref、structured-data。尺寸、秒数、帧、预算等变量声明单位。引用变量保存资源身份与版本，不保存浏览器临时 URL。

禁止模板变量执行任意 JavaScript、访问环境变量或通过表达式读数据库。条件仅使用受限的声明式规则。需要计算或检索的值由授权 resolver 产生，并形成可审计来源。

### 2.3 引用、继承与变量绑定

同名变量使用命名空间，例如 task.targetColor、shot.sourceTake、brand.voice。变量来自明确绑定，不通过“扫描聊天找到像是这个值的文字”静默补全。

绑定顺序为本次显式输入 → 当前对象/使用位置的明确 override → 锁定项目设定 → 已确认适用偏好 → Prompt 默认值。权限与硬保护约束单独检查，不能被优先级覆盖。多个同级事实冲突时返回冲突，不按记录时间或向量分数自动决定。

对象引用可在编辑时选择“固定此版本”或“下次制作解析当前版本”。后一种在每次编译时解析并冻结，编译结果显示究竟用了哪个版本。现有 PromptRender 从不跟随最新值变化。

图片/视频参考必须标明身份、风格、构图、动作、首帧、尾帧、商品精确原件等角色。一个槽位的图不能在适配时悄悄挪到另一种参考语义。模型不支持某角色时编译失败或提出可检查转换。

### 2.4 编译步骤与产物

| 阶段 | 输入与操作 | 产物 | 明确失败 |
|---|---|---|---|
| P1 解析定义 | 固定 Prompt/Skill/Agent 及依赖版本，检查引用闭环 | DependencyLock | VERSION_MISSING、REFERENCE_CYCLE |
| P2 解析作用域 | 读取冻结 Scope 内对象、字段、源时间与保护项 | BoundScope | TARGET_DELETED、SCOPE_MISMATCH |
| P3 绑定变量 | 类型、单位、必填、范围、默认来源校验 | VariableBindings | VARIABLE_REQUIRED、UNIT_MISMATCH |
| P4 解析知识 | 读领域事实，运行记忆检索，合并有效纠正 | MemoryRetrieval、FactBindings | FACT_CONFLICT、SOURCE_UNAVAILABLE |
| P5 校验专业控制 | 匹配 EditRecipe 与提供方能力、保留保证 | CapabilityMatch | PRESERVATION_UNSUPPORTED、CONTROL_UNSUPPORTED |
| P6 组织上下文 | 按任务裁剪资料、加载所需 Skill 片段和工具 | ContextSnapshot | CONTEXT_TOO_LARGE、REQUIRED_CONTEXT_MISSING |
| P7 渲染 | 生成有序消息、结构化控制、工具 schema、附件引用 | PromptRender + source map | OUTPUT_SCHEMA_UNSUPPORTED |
| P8 最终准入 | 当前权限/版本、预算与计划仍有效才保存请求意图 | ModelAttempt 或 ToolInvocation | AUTH_REVOKED、BUDGET_BLOCKED、PLAN_SUPERSEDED |

P2—P5 的已解析输入进入共同 InputBundle，不再分别维护一份画布输入、一份 Skill 输入和一份 Prompt 附件列表。PortSpec 决定槽位接受什么，Binding 记录用户怎样绑定，InputBundle 记录本次实际解析结果；PromptRender 在此基础上组织模型消息并保留反向 source map。ToolRecipe 采用既有 EditRecipe/Capability/WorkflowDefinition 实现；ResultSet 引用 Take/结构化产物，不能自行改变采纳规则。

前七步不会产生作品修改；资料解析若需要付费模型分析，则单独显示分析任务与费用，不能藏在“预览”里。模态预处理产生的缩略图、转录、关键帧等具有独立 Asset/派生记录，并被 PromptRender 引用。

source map 指出最终消息中的一段、结构化控制中的一个字段或一个附件分别来自哪个 section、变量、项目字段、记忆条目和转换。它只证明平台如何编译与发送，不宣称供应商内部一定遵从某条参考。

### 2.5 修改与发布生命周期

PromptDefinition 始终保持稳定 ID；编辑建立新草稿。PromptRevision 状态为 draft、validating、ready、published、deprecated、revoked。

| 命令 | 行为 | 状态与完成标准 |
|---|---|---|
| prompt.createDraft / forkRevision | 从空白或固定版本开始，保留来源 | 返回 draft；不覆盖正在使用版本 |
| prompt.bindVariable / setControl | 修改草稿绑定或一次运行配置 | 显示变更来源，类型冲突可定位 |
| prompt.preview | 以明确测试输入编译 | ready 或 diagnostics；没有模型调用 |
| prompt.test | 运行确定校验或明确付费试样 | EvaluationRecord 引用具体输入、版本、模型 |
| prompt.publish | 发布不可变版本 | 必填测试通过，引用可访问，用户可在目录使用 |
| prompt.rollbackDefault | 把默认选择指向历史发布版本 | 只影响新任务；不能重写旧 Run |
| prompt.deprecate / revoke | 停止推荐或停止后续准入 | deprecated 允许显式历史复现；revoked 阻止新的派发并提示替代 |

导入文本不会自动成为系统层指令。分享 Prompt 时提供去除项目内容、用输入槽替代私有资料的检查；引用缺权限的版本不能发布成表面可用模板。

### 2.6 专业调试

“为什么这次没有保留衣服外的区域”检查器按实际执行链回答。

1. 用户保护要求是否进入 Constraint。
2. 选中的 EditRecipe 声明什么保证，是否有对应检查。
3. 使用的是哪个源 Take、区域、源时间和预处理结果。
4. 最终发送了哪些控制，哪些被拒绝或转换。
5. 候选的哪项检查未通过，是否仍等待人工确认。

提供当前与上次 PromptRender 的字段级对比、素材缩略图对比、变量来源、裁剪清单、用量及最终 Take 深链接。不用“模型随机”覆盖已知绑定错误；也不把模型未遵从误报为平台未发送。

重新编译、重放历史展示、重新运行是三个按钮。重新运行明确创建新 Attempt/GenerationJob 并预估费用，不把历史回放变成付费再制作。

### 2.7 Prompt 实验

PromptExperiment 保存研究问题、基线版本、候选版本、固定输入集、变化项、模型/能力版本、重复次数、预算与 QualityRubric。实验样本进入隔离候选区，不应用生产项目。

先用编译测试排除缺变量和错误引用，再用受控样本比较。若同时改 Prompt、模型和参考，界面标记无法单独归因。非确定性生成可重复取样；不以一次最好图作为整体效果证据。盲评隐藏候选版本标签，保留弃权与无法判断。

完成报告逐项显示保护通过率、用户选稿、可编辑性、时间、成本和失败类型。发布候选必须由有权作者选择，不让某个自评分数自动升级线上版本。

## 3. Agent 的具体协作、决定与接管

### 3.1 专业 Agent 的可执行定义

AgentDefinitionRevision 除角色文案外，必须指定 triggerExamples、negativeExamples、inputSchema、outputSchema、allowedRecipes、requiredCapabilities、promptRefs、skillSelectionPolicy、memoryProfile、handoffPolicy、completionChecks。

例如“影像修订 Agent”的完成输出必须是指定镜头的候选清单、保护检查和替换建议，不能只返回一段创作说明。“质量 Agent”只出检查记录和修复提案，没有默认采纳与发布权。“项目负责人 Agent”汇总 ProductionTask，不能从下属回复推断交付已通过。

允许编辑 Agent 的职责、样例和默认偏好，发布前需运行选择/拒绝样例与产物 schema 测试。普通用户改头像和名称无需新 Run；改变能力集合或执行方法产生定义新修订。

### 3.2 何时直接做、委派或请人决定

| 当前工作 | 默认处理 | 不采用的行为 |
|---|---|---|
| 确定性改文字、裁切、对齐 | 直接领域命令或已确认 EditRecipe | 为简单操作启动多人讨论 |
| 明确的单对象生成 | 单 Agent，必要时一次试样 | 每次固定经过研究/导演/审片全角色 |
| 多对象且可独立制作 | 按对象或能力拆任务，共享已确认约束 | 为增加并发拆开依赖同一未定方案的工作 |
| 未确定审美方向 | 少量可比较方案/试样，交给决定者 | 在猜测下批量付费制作 |
| 硬保护无法满足 | 给出具体差距与替代方法 | 让更多 Agent 表决后假定可行 |
| 同一作品意见冲突 | 形成 DecisionRequest，保留各方案证据 | 将评论多数票当作最终权限 |

委派请求写入 ProductionTask/Assignment，包括只读上下文引用、目标使用位置、保护条件、输入/输出 schema、预算划拨、截止条件和验收人。子 Agent 不能扩大父级 Scope，不能自动把其候选写入主作品。

### 3.3 协作消息与交付

agent.delegate 创建子任务关联及子 Run；agent.message 发送补充信息；agent.requestDecision 请求内容决定；agent.handoff 交接当前任务；agent.collect 读取已提交输出。命令都带目标任务的版本和稳定 messageId。

消息类型明确区分 facts、proposal、question、correction、handoff、result。facts 仍要包含依据；对方 Agent 的断言不自动成为项目事实。result 必须引用已登记产物或 ChangeSet，不复制媒体二进制。

生产任务使用主方案的任务状态。子 Run succeeded 只表示输出契约完成，父任务可能仍处于待选稿或待验收。角色不一致时返回 SCHEMA_MISMATCH/CONSTRAINT_FAILED 及具体条目，父任务只重派必要工作。

独立上下文为默认。继承上下文时由父任务指定引用集合与摘要，不直接复制所有会话、密钥、私有资料和历史否决细节。相同项目约束统一引用版本，避免多个子 Agent 各自总结出不同事实。

### 3.4 决定权与工具授权分开

CreativeControlProfile 为任务/阶段定义自主决定、提供选项、必须人选三种处理方式。每项 DecisionRequest 保存问题、候选、影响、推荐理由、决定者与对应 PlanRevision。

决定可回答、延期、委派或作废。计划被替代后旧决定标记 superseded，旧答复不能推进新计划。已有明确任务授权范围内的低风险步骤继续执行，不能把每个语义选择都转成安全审批。

决定“用深蓝”不等于批准增加五十个候选；选择一个 Take 不等于批准公开发布。工具授权 Approval 仍按主方案独立执行。

### 3.5 中途输入的四种处理

| 输入类型与入口 | 生效方式 | 作品与费用处理 |
|---|---|---|
| 补充材料 | mailbox 接纳，最近安全 Step 重新编译相关上下文 | 已提交制作不变；新材料进入新的输入版本 |
| 更正事实/约束 | 形成 Correction 与必要域字段修订，计算受影响的未派发步骤 | 不相关工作继续；受影响旧结果成为待复核候选 |
| 改方向 | 建立新 PlanRevision，展示复用/停止/重做范围 | 原计划停止准入新制作，外部已提交项独立对账 |
| 紧急停止/接管 | 立即记录停止准入意图，随后达成安全暂停/交接 | 不再新开付费制作；不可取消请求的迟到结果不自动采纳 |

UI 对每条中途输入显示已收到、已纳入下一步、影响哪些待办、哪些已提交任务无法更改。不能只显示一条聊天回声，让用户误以为正在生成的供应商请求已经换了参数。

### 3.6 人工接管与交回

agent.takeOver 指定 ProductionTask 或某个 PlanStep。系统产生 HandoffPackage，显示已做内容、候选、当前版本、保护条件、未决问题和建议下一步；只暂停与接管工作冲突的子任务。

接管者使用同一领域命令完成编辑。agent.returnWork 提交新的对象/素材版本与完成说明；系统验证输入槽、保护条件和下游适用性，再让后续步骤继续。人工“处理完了”但没有所需录音/蒙版/候选时仍保持 waiting_input，并定位缺项。

人工接管不会删除 Agent 已付费生成的产物，也不使旧 Agent 获得覆盖人工编辑的权力。Agent 按当前版本重新计算待应用 ChangeSet。

## 4. Skill 作者与使用者的完整生命周期

### 4.1 Skill 到底提供什么

Skill 描述一个适用条件明确的创作方法，引用已存在的工具、EditRecipe、Prompt、Workflow 和检查器。说明性步骤可以交给 Agent；可确定执行的步骤调用领域能力或 Workflow。SKILL.md 不能成为一门隐式编程语言，不能靠解析散文推断费用上限或权限。

SkillVersion 保存 methodSections、inputSchema、outputSchema、requiredCapabilities、recipeRefs、promptRefs、workflowRefs、memoryUsePolicy、decisionPoints、qualityChecks、sampleCases 和 resourceManifest。人类可调用与模型可调用分别设置。

### 4.2 作者从哪里开始

工具与方法目录的“新建制作方法”支持空白、从已验证模板开始、从一次 RevisionPackage 提炼。提炼向导列出反复使用的结构、真正固定的约束和任务特定资料。

用户也可直接描述“每次给你采访录音，先确认姓名和品牌发音，再做节目草稿、章节、字幕和封面”。skill.createFromDescription 将描述编译为可编辑草稿，标出推断的输入、待确认步骤、输出与预算，不在作者确认和测试前自行安装启用。自然语言继续改法与结构化编辑使用同一草稿，例如“加一个主持人串词试听关卡”生成可检查的方法差异。

作者需逐项选择保留为方法、变成输入槽、引用受限资源或移除。例如“品牌名发音先按词典试听”可成为方法；旧客户名称必须成为输入，不能默认带入下个项目。

作者可编辑结构化输入表单与 SKILL.md 方法说明，二者分别服务明确执行字段和可读指导。修改任一会形成草稿 revision，页面展示两者不一致的位置。

### 4.3 作者流程与退出条件

| 步骤 | 必须提供 | 检查与退出条件 |
|---|---|---|
| 定义适用性 | 正例、负例、所需材料、输出样例 | 能说明哪些相似任务不适用 |
| 定义输入 | 类型、必填、数量、单位、可接受素材与引用角色 | 缺项能定位输入槽，不补造数据 |
| 组合方法 | Prompt/EditRecipe/Workflow 固定版本，人工决定点 | 不重复实现已有生成、采纳、导出体系 |
| 定义保护与质量 | 强制项、主观项、检查器/审核人 | 每个必需输出有存在性与格式检查 |
| 定义资源 | 样例、脚本、字体、模板与外部连接器 | 来源、访问范围、执行隔离和缺资源处理可见 |
| 测试 | 正常、缺输入、拒绝范围、部分失败、旧版本、纠正案例 | 确定性测试通过，真实能力状态如实列出 |
| 试运行 | 测试项目、数量预算、产物目录 | 不写生产项目；费用与产物可查 |
| 发布 | 版本号、变化说明、兼容条件、测试记录 | 不可变 SkillVersion 可被明确引用 |

未有真实供应商验证的能力可以发布为实验版本，但目录与输出必须显示状态；它不能计入主方案的真实能力完成证据。

### 4.4 三组状态不可混用

| 对象 | 状态 | 原因 |
|---|---|---|
| SkillVersion | draft、validating、ready、published、deprecated、revoked | 作者维护的内容质量与可用性 |
| SkillInstall | installed_disabled、enabled、blocked_dependency、blocked_permission、update_available、disabled、removed | 某工作区的启用与依赖 |
| SkillInvocation | preparing、needs_input、ready、executing、waiting_decision、delivered、partial、blocked、cancelled | 从关联计划/Run/输出投影的一次使用进度 |

停用不删除已生成作品；移除不清除历史版本引用；deprecated 不强制迁移在途运行；revoked 阻止后续派发并产生可恢复阻塞。任何旧版本继续运行仍必须通过当前权限和撤销检查。

### 4.5 使用者入口与运行

用户可在工具与方法目录按目标找制作方法，也可在当前对象操作列表看“为何适用”。模型选中 Skill 时返回 skillId/version、适用理由、输入来源与缺项，实际执行前加载对应版本说明。

用户选择后依次看到适配检查、预填输入、计划/费用与必要选择。已知输入齐全且任务明确授权时可直接运行，不重复询问原请求已经决定的事情。缺输入时保存 Invocation 草稿，补材料后从该位置继续。

skill.invoke 解析输入并关联 ProductionTask/RevisionPackage；skill.provideInput 补槽；skill.choose 回答内容决定；skill.retryItem 仅重做指定不合格输出；skill.cancel 取消关联在途工作；skill.inspect 查询输入、方法版本、产物与检查。

成功页包含实际作品入口、哪些仍是候选、已应用的内容、检查、成本、可修改参数和复用入口。只返回“Skill 已运行”不算交付。

### 4.6 依赖、升级与适配

启用检查 Prompt/工具/EditRecipe/Workflow 的版本与能力，不只检查文件存在。依赖解析保存 lock；升级预览指出新增输入、改变的输出、权限/预算变化和不兼容的项目类型。

用户可以更新默认版本，历史 Invocation 继续引用原版本。输入 schema 变化有显式迁移结果与缺项，不能猜测旧字段含义。回退只改变未来选择，不撤销已发生制作。

同名 Skill 用 namespace/id 区分。目录可以推荐工作区版本，但一次 Invocation 解析后不得因为安装顺序变化而换到同名方法。引用丢失时显示缺失依赖，不静默改用“相似”Skill。

### 4.7 制作经验不能直接自动变 Skill

CreativeLesson 是有证据和适用条件的经验。只有用户选择提炼、作者补足输入输出和检查、在新样例中通过验证，才成为 SkillVersion。一次采纳不自动证明方法普适。

公开或跨工作区分享前，检测固定客户名、私有素材、项目 ID、用户记忆与密钥引用；允许以必填输入槽替换。可访问的图片不等于有权打包传播，用户提供的用途限制继续适用。

### 4.8 用户自己的 Skill 组织与可见调用

工具与方法目录提供“我的、项目启用、工作区共享、已安装来源”，支持收藏、标签、集合、搜索、最近使用、负责人、版本、草稿/发布筛选与归档。集合用于整理，不改变 Skill 的身份与权限。

一个 Skill 可以是包装单个工具的明确方法，也可以组合几个 EditRecipe 和一个 Workflow。用户可以查看方法依赖并单独使用有权限的底层工具，组合方法并不垄断工具入口；独立使用不伪造为执行了完整 Skill。

项目安装保存 SkillInstall 的项目范围和版本选择策略。用户私有、工作区共享与项目固定版本可能同时存在，搜索结果标明来源；调用必须选择确定 namespace/id/version。项目复制导出带引用清单，可选择打包可分享内容或保留缺失槽位，不复制安装凭据。

Agent 每次使用 Skill 在对话和运行详情给出可展开方法卡，显示为什么选它、使用版本、输入槽/来源、将创建什么、必要选择、实际结果与费用。多次加载同一方法正文是同一 Invocation 内的上下文操作，不制造多个虚假的“已运行 Skill”。

### 4.9 完整 Skill 示例，拟议设计

下例是供实现者评审的拟议 manifest 与类型，不是已经存在的插件、文件或可执行实现。它展示从原始采访制作节目草稿的方法；语法和 API 版本需由 ORAFO 的 schema 正式实现后固定。

    id: personal.interview-episode
    version: 2.0.0
    apiVersion: orafo-skill-v1
    title: 采访转节目草稿
    description: 从采访录音制作保留原话的节目草稿、章节、字幕和封面候选
    invocable:
      user: true
      model: true
    whenToUse:
      - 已有可用采访录音，需要编辑成待审核节目
    whenNotToUse:
      - 只有主题、尚无录音，不满足该方法必需输入
      - 用户要求直接伪造受访者没有说过的原话
    inputs: ./schemas/input.json
    outputs: ./schemas/output.json
    instructions: ./SKILL.md
    dependencies:
      prompts:
        - episode.outline@2
        - host.bridge-lines@3
        - episode.cover-direction@1
      recipes:
        - audio.transcript-edit@2
        - audio.sentence-tts@1
        - timeline.caption-align@2
      workflows:
        - interview.episode-draft@2
      capabilities:
        required: [audio.probe, audio.asr, text.structured, audio.render, caption.export]
        conditional:
          hostNarration: [audio.tts]
          generatedCover: [image.generate]
    inputBindings:
      recording: media-source-binding
      pronunciation: pronunciation-resource-binding
      brand: brand-resource-binding
    memoryUse:
      requiredFacts: [project.goal]
      conditionalFacts:
        - fact: speaker.identity
          when: naming-confirmed-speakers-in-output
        - fact: brand.pronunciation
          when: generating-speech-containing-known-brand-term
      optionalPreferences: [project.episode-tone]
      lessons: applicable-confirmed-only
      writeBack: propose-only
    decisions:
      - confirm-low-confidence-names
      - approve-host-narration-sample-when-requested
      - select-cover-take-when-generated
    permissions:
      request: [project.read, production.generate, asset.create, timeline.write, changeset.propose]
      executionTarget: invocation-draft-scope
      timelineWriteScope: draft-only
      applyToCurrentWork: false
      directPublish: false
    limits:
      maxInputMinutes: 120
      maxGeneratedCoverCandidates: 2
      maxNarrationRedoPerSentence: 1
      inheritTaskBudget: true
    checks:
      - transcript-source-links-valid
      - interview-quotes-preserved
      - required-pronunciation-confirmed
      - captions-match-current-timeline
      - required-delivery-files-present
    resources:
      - path: templates/episode-outline.json
        purpose: 章节结构模板
      - path: examples/sample-case.json
        purpose: 经确认可用于测试的合成样例
    tests:
      - ./tests/normal-case.json
      - ./tests/missing-pronunciation.json
      - ./tests/speaker-correction-after-compaction.json
      - ./tests/no-old-client-content.json
    compatibility:
      inputBundle: orafo-input-bundle-v1
      outputKind: reviewable-delivery

文件路径是示例包内资源，资源载荷必须与发布版本一起校验和锁定。permissions.request 表示方法所需授权类别，不是安装后自动取得的权限，也不是对本次设计任务执行真实制作的授权。production.generate 是否允许及费用上限来自用户实际授权和 BudgetLedger；缺少授权不能因为 manifest 声明就执行。

Host 在 Invocation 准入时通过共同领域命令准备明确的 draftScopeRef，并检查其位于用户已授权范围内。timeline.write 只允许该隔离草稿中的时间线变更，asset.create 登记候选产物；产出的 timelineRef 指向这个真实存在的草稿版本。将草稿应用到当前作品仍需要单独 ChangeSet 与当前权限，方法本身不请求自动采纳或公开发布。

conditionalFacts 的条件是经 schema 注册的命名规则，由已解析输入与该步骤将执行的动作判定，不是任意可执行表达式。没有品牌术语的采访不强制要求品牌词典；只有相关语音步骤缺少必要读音时才等待确认。初次 ASR 可以先产生未确认的说话人标签，正式署名/字幕交付前才要求对应身份已确认。

以下为同一方法的拟议输入类型。引用类型由公共 contracts 包提供，不能在 Skill 私造平行的 Asset 或 InputBundle。

    type EpisodeDraftInput = {
      recording: SourceBindingDraft;
      goal: { audience: string; purpose: string; targetMinutes: number };
      speakers: Array<{ speakerId: string; displayName: string; confirmed: boolean }>;
      pronunciation?: SourceBindingDraft;
      hostNarration: { enabled: boolean; voice?: SourceBindingDraft };
      cover: { mode: 'existing' | 'template' | 'generate'; source?: SourceBindingDraft };
      output: { audioFormat: 'wav' | 'mp3'; captionFormats: Array<'srt' | 'vtt'> };
      constraints: { preserveInterviewQuotes: true; reviewRequired: true };
    };

EpisodeDraftInput 是编译前提交值，SourceBindingDraft 是用户选择的来源/角色/版本策略，尚未成为一次执行的实际输入。表单、自然语言草稿和 API 使用相同 schema；用户提交的 confirmed 只是待验证归因，不能冒充已有领域确认或审核人身份。

输入解析服务将草稿值、实际来源修订、预处理、坐标/时间变换和校验结果写入一个冻结 InputBundle，执行阶段只接受下面的引用。

    type ResolvedEpisodeInput = {
      inputBundleRef: InputBundleRef;
      inputSchemaVersion: 'EpisodeDraftInput@2';
    };

ResolvedEpisodeInput 不再携带另一份可修改的 goal、speakers 或参数字面量。运行中的值和素材都从该 bundle 的类型化字段/Binding 投影取得；已有 InputBundleRef 与独立覆盖值不能同时作为执行真源。用户修改一个值需要创建草稿修订、重新解析为新 InputBundle，再形成新的计划/Step 输入；历史 bundle 保持不变。

条件必填规则写入 schema 和适配检查：启用主持配音需要 voice，使用 existing 封面需要 source，相关步骤检测到未确认专名时产生决定请求。goal.targetMinutes 必须是带分钟语义的正数且不高于方法允许上限，不接受静默截断原录音。

完整交付输出使用下面结构。进行中与部分失败的状态通过 Invocation 查询，不能用 null 补齐必需产物来伪装完成输出。

    type EpisodeOutput = {
      status: 'ready_for_review';
      revisionPackageRef: RevisionPackageRef;
      sourceTranscriptRef: TranscriptRevisionRef;
      timelineRef: TimelineRevisionRef;
      draftAudioRef: AssetRef;
      chaptersRef: StructuredArtifactRef;
      captions: Array<{ format: 'srt' | 'vtt'; assetRef: AssetRef }>;
      coverResultSetRef: ResultSetRef;
      evaluations: EvaluationRecordRef[];
      unresolvedSubjectiveDecisions: DecisionRequestRef[];
      sourceRefs: AssetRef[];
      usageStatementRef: UsageStatementRef;
    };

输出验证除类型以外还检查文件存在、权限、实际解码、字幕与时间线版本匹配，以及输出字幕格式是否覆盖用户所选格式。ready_for_review 不能展示成已审核或已公开发布。

### 4.10 同一 Skill 的可见调用记录示例

以下是同一 Invocation 的展示投影；实际持久记录复用 SessionEvent、领域事件与 Job/Run 关系，时间只是顺序标识，不是伪造真实运行结果。

| 序号 | 可见记录 | 关联数据 | 用户可做的操作 |
|---|---|---|---|
| 1 | 选择“采访转节目草稿 v2”，原因是已有录音与节目目标 | Invocation si-24、AgentRun ar-18、SkillVersion 2.0.0 | 换方法、查看适用条件 |
| 2 | 输入已解析，录音 28 分钟、封面使用已有模板 | InputBundle ib-7、recordingBinding、TemplateRevision | 修正输入、查看读取范围 |
| 3 | 缺少品牌读音确认，转录可先继续 | DecisionRequest d-11、PlanRevision p-8 | 确认/试听、指定他人 |
| 4 | 章节 Prompt 已编译，采用节目口吻，不读取其他客户经验 | PromptRender pr-14、MemoryRetrieval mr-5 | 看变量/引用与排除理由 |
| 5 | 转录已完成，三处人名待确认 | GenerationJob j-asr-4、TranscriptRevision tr-2 | 跳转原音频、更正 |
| 6 | 用户更正姓名，已纳入后续章节和字幕 | Correction c-3、TranscriptRevision tr-3 | 查看影响；不把本次更正设全局偏好 |
| 7 | 草稿音频已渲染，字幕导出失败 | Asset a-draft-8、ExportJob j-cap-2 | 仅重试字幕，不重做转录/音频 |
| 8 | 所有必需文件齐全，等待内容审核 | EpisodeOutput、ReviewRound rr-2 | 播放/审阅、修改、创建交付包 |

## 5. 六类记忆、检索与更正

### 5.1 每类内容放在哪里

| 类别 | 权威来源 | 如何进入上下文 | 更新与保留 |
|---|---|---|---|
| 项目目标与决定 | BriefRevision、CreativeDecision、PlanRevision | 读取当前分支选择的版本，不依赖向量搜索猜测 | 明确修订/替代；否决决定保留适用范围 |
| 角色/品牌/商品事实 | CanonRevision、EntityState、BrandKitRevision、SKU | 按实体、剧情时间、项目基线和显式例外精确解析 | 写相应领域字段；不另建平行“记忆事实表” |
| 用户偏好 | 已确认的 TasteProfile/MemoryEntry | 先范围过滤，按任务维度选用 | 明确记住可直接确认，自动提取先候选 |
| 制作经验 | CreativeLesson + 作品前后对照 | 满足适用条件才提示方法，附证据与反例 | candidate、confirmed、contested、retired |
| 参考知识 | KnowledgeDocument/Chunk 与来源资料 | 权限内关键词/向量检索，再取原文定位 | 解析与索引版本化；资料不自动成为命令 |
| 会话工作状态 | Session 事件、检查点、压缩摘要 | 最近纠正、待办、调用结果与未决操作 | 为续聊服务，不能自动永久写入偏好 |

“角色失去背包”是剧情时点状态；“我不喜欢背包”是偏好；“这镜不要出现背包”是局部要求；“模型画错背包”是检查问题。四者不能由关键词归并为一条全局记忆。

### 5.2 记忆条目的最小字段

MemoryEntry 至少保存 entryId、kind、subjectRef、predicate、valueRef、scope、storyTimeRange、sourceRefs、createdBy、confirmedBy、confidence、validFrom/validUntil、revision、status、supersedes、usageConditions、lastReviewedAt。

对已由领域实体拥有的事实，MemoryEntry 只可作为引用索引或建议，value 的权威仍来自原对象。模型置信度不提高来源权限，也不使候选状态自动变 confirmed。

### 5.3 用户可做的管理操作

memory.propose 保存候选；memory.confirm 确认适用范围；memory.correct 更正并关联被替代条目；memory.restrictScope 缩小范围；memory.disable 停止未来使用；memory.forget 提出删除范围；memory.inspectUsage 显示哪些上下文/Prompt/方法用过它。

明确“只在这个项目记住”默认项目范围；“这个镜头衣服换蓝色”写镜头状态，不推断全局喜好。没有确定范围时保留本任务上下文并显示待确认，不擅自写入整个账户。

### 5.4 一次检索的实际步骤

1. 从任务、实体、选区、剧情时间和输入类型生成查询，不将整个聊天当向量问题。
2. 先限制身份、工作区、项目、分支可见范围及未删除状态，再访问索引。
3. 精确读取必要目标、锁定设定、ContentLock 与当前纠正；这些内容不参加“相关性不足被淘汰”的竞争。
4. 按 kind 检索偏好、经验与参考资料，区分语义相关和条件适用。
5. 合并同来源重复项，检查互斥值、有效期、被替代版本、故事时间和使用限制。
6. 保留所选内容与排除理由，生成 MemoryRetrieval；总量超限先裁剪低优先级资料。
7. 在 Step 准入前再次读取关键领域 revision 和删除/撤权标记；过期检索不得直接进入新请求。

界面“本次用到的知识”按确定事实、偏好、经验和参考分组，允许查看来源、纠正和排除。排除一条参考不自动删除原资料；更正领域事实必须调用相应领域命令。

### 5.5 冲突解析

| 冲突 | 必须采取的处理 |
|---|---|
| 本次局部要求与一般偏好不同 | 本次范围内采用显式要求，显示临时覆盖；不删除一般偏好 |
| 镜头要求与硬性品牌/商品事实冲突 | 暂停相关写入并请求有权者修订事实或确认允许例外 |
| 两条同级已确认事实不一致 | 展示来源/范围/时间差异，不按最新时间自动取胜 |
| 正史与剧情时点状态不同 | 按主方案正史基线→故事线变化→镜头显式例外解析 |
| 一条制作经验在新任务失败 | 保存反例、降低适用范围或置 contested，不抹去原成功证据 |
| 检索资料与用户事实冲突 | 标注待核查，资料不能直接覆盖 ProjectBible |

冲突只阻止受影响步骤。不让一个发音冲突阻塞与之独立的封面布局，除非封面也使用同一未确定品牌名称。

### 5.6 压缩不能吞掉产品事实

压缩摘要包含目标、当前 PlanRevision、已确认与否决决定、有效纠正、产物引用、待办、交接和未知结果引用。原始精确事实仍从领域存储读取，不让摘要承担唯一存储。

每次压缩记录覆盖事件范围、版本、前后用量估算、保留引用和检查结果。工具输出先缩为可分页资源，近期必须项保持；摘要没有减少压力或丢失必需引用时不发布新 ContextSnapshot。限制追加摘要尝试，失败转为拆分任务、缩小资料或更换有能力的模型建议。

压缩进行时中途输入进入 mailbox，不改写摘要正在处理的范围。下一 Step 在固定摘要之上加入尚未消费的新输入；若更正使摘要某事实失效，该事实标记被替代并重新读取领域值。

系列内容采用每集/每个独立制作项目的任务上下文与项目包，按当前集的 Canon 时间切片和明确跨集引用读取资料；不把整季所有素材、历史对话与角色状态无限追加到同一请求。跨集通用设定引用共同正史版本，当前集的局部事件独立保存。压缩和检索不能保证任意长对话逐字、逐帧无损恢复；出处载荷缺失、身份消歧失败或摘要遗漏无法修复时显示具体缺失并请求材料，不根据推测补造历史。

### 5.7 失效与删除传播

失效事件来自源资料修改、领域版本切换、条目停用、撤权、删除或用途限制变化。它使检索缓存、相关编译缓存、经验适用判定和待派发上下文过期，不自动删除已交付作品或重新生成所有依赖。

memory.forget 先展示删除范围与使用位置，区分停止未来使用、删除条目载荷、删除源材料及清除派生副本。用户确认的删除计划列出具体对象及本平台控制的派生副本，执行只处理选定范围中的数据库载荷、搜索/向量索引、应用缓存和含该内容的摘要/PromptRender。无关已采纳作品和交付文件不能因为忘记一条偏好或删除一份参考而自动清除；删除作品或交付另走用户选定的领域删除操作。

若删除计划包含本平台控制的公开 Prompt/Skill 版本、分享文件或公开上下文副本，先撤销相应访问/调用入口，并按选定范围清理载荷与可控缓存，保留必要去敏撤销标记。平台无法保证收回他人已下载、另存或已转交外部服务的副本，结果明确列出未受控范围，不把本地删除显示成全球回收。不可立即清除的备份标明保留期限和恢复后重新执行的删除清单。

删除中的内容立即禁止进入新的模型请求。已在运行的请求无法被系统承诺从供应商处撤回；相关返回结果在接受与应用前重新检查，必要时隔离。未知外部操作的最小状态/费用记录可保留去敏标记用于对账，不能因删除载荷而再发一遍。

已清除载荷的历史显示“无法完整重建”，保留合法必要的去敏操作标记，不用旧摘要重新生成被删除记忆。停止记忆使用不会自动修改用户已明确采纳的作品；是否删除作品内容属于另一个可审阅领域操作。

## 6. Harness 具体执行模型

### 6.1 谁拥有状态

| 事实 | 写入者与存储 | 其他模块怎么使用 |
|---|---|---|
| 任务、计划、作品、内容决定 | CommandService 与领域事务 | Agent/Workflow 提交命令，UI 读投影 |
| Run/Step/Attempt 与等待记录 | 执行状态服务，数据库 CAS | Temporal Activity 提交合法转换，API 不任意改状态 |
| 何时运行、定时等待、Activity 重试 | Temporal Workflow 历史 | UI 不从 Temporal 内部细节推测作品已完成 |
| 外部请求与费用 | GenerationJob/ProviderAttempt、BudgetLedger | 回调/轮询提交观测，统一转换与结算 |
| Agent 会话 | Session 日志与可重建投影 | 模型输入编译器、回放、恢复共用 |
| SkillInvocation/RevisionPackage 进度 | 关联领域与 Run 事实的投影 | 不另起线程计时、轮询或独立任务队列 |

数据库状态转换和 outbox 同事务；Temporal 的稳定工作流身份用于派发去重。恢复协调只补投递与对账，不成为第二调度器。

### 6.2 Run 状态及允许动作

| 当前状态 | 进入条件 | 允许动作与出口 |
|---|---|---|
| queued | 已接纳任务，等待 Temporal 准入或执行容量 | 资源可用且准入通过→running；暂停→paused；未启动工作取消→cancelled |
| running | 有可执行 Step | 等用户→waiting_input；等工具授权→waiting_approval；等已提交工作→waiting_external；暂停→pausing；取消→cancel_requested；完成→succeeded；不可恢复→failed |
| waiting_input | 缺输入或内容决定 | 补齐并重新 preflight→queued；暂停→paused；取消→cancelled |
| waiting_approval | 存在未过期的具体操作审批 | 允许且条件未变→queued；拒绝→waiting_input 或 failed，按计划是否有合法替代；暂停/取消保留决定记录 |
| waiting_external | 已派发子任务/媒体/人工交接，当前无可执行 Step | 对应结果持久化→queued；暂停→paused；取消→cancel_requested |
| pausing | 停止新准入，正在完成本地安全结算 | 安全边界→paused；取消→cancel_requested |
| paused | 用户暂停或可恢复资源阻塞 | 显式继续并校验→queued；取消→cancel_requested 或 cancelled |
| cancel_requested | 已停止新准入，仍有已开始工作需处理 | 本地执行已停且外部关系已保留→cancelled；未确认外部费用继续对账 |
| interrupted | worker/版本/恢复条件导致当前无法继续 | 指定恢复命令、检查点和新执行代次→queued；不可恢复→failed；取消→cancelled |
| succeeded / failed / cancelled | 该 Run 已结算 | 只读检查；继续工作创建关联新 Run，不直接写回 running |

等待细节使用 WaitCondition，字段包括 reason、targetRef、requiredInputSchema、resumeCondition、expiresAt、ownerId 和是否阻塞全部步骤。正常容量等待使用 queued + resource reason，由 Temporal 在容量可用时继续；用户暂停、需补预算/授权或需处理依赖版本使用 paused + 明确 reason，不能把用户暂停当容量等待而自动恢复。一个 Run 可有多个等待项；只有所有当前可执行工作都被挡住时才进入相应等待态，界面仍显示每项等待。

表中的直接 cancelled 出口仅在本地活动已结算、子任务取消已处理且外部任务关系已持久保留时适用；否则先进入 cancel_requested。确定工作仍在执行但没有收到心跳时不得只改变 UI 状态后开始另一份重复工作。

cancelled 表示本平台停止推进，不代表供应商退款或远端一定停止；迟到产物和结算从关联 Job 查询。有限期限自动续跑必须在创建任务时有明确授权，不能用“目标未完成”默认无限唤醒。

### 6.3 Step、模型请求与工具结算

Step 顺序为 admitted → context_ready → request_prepared → model_running → model_settled → tools_running → checked → committed，另有 skipped、failed、cancelled。持久化失败不能跨过提交点继续产生新的外部副作用。

ModelAttempt 保存实际路由、PromptRender、请求意图、开始/结束、可用的 provider request ID、流式最终结算、usage certainty 和错误。assistant 的工具建议只有在完整消息/结构化输出结算并通过校验后才准入，不能从未完成的流片段执行危险半句。

模型响应存在格式错误时，先做不调用模型的 schema 诊断；允许有限的结构化纠错请求且独立计量。纠错不得把已经执行过的工具再次执行。输出缺失和供应商结果未知分别记录，不能将网络断线直接标成没有计费。

### 6.4 工具调用不是无类型文本

工具协议在现有 ToolDefinition 上增加 creator-facing preview、readSet/writeSet 计算器、preservationChecks、artifactContract 和 effectClass。工具解析必须固定版本，工具说明变化不能改变在途调用含义。

一次调用包含 toolCallId、toolVersion、agentRunId、stepId、operationId、frozenScopeRef、arguments、expectedRevisions、planStepRef、budgetAllocationRef。运行结果使用有标签的以下结果之一。

| 结果 | 必填内容 | Agent 下一步 |
|---|---|---|
| completed | 已提交输出引用、变更/检查、usage | 读取结果，检查该计划项完成条件 |
| accepted | Job/Run 句柄、当前状态、等待来源 | 将依赖交给 Temporal 等待，可做其他独立步骤 |
| requires_input | 缺项 schema、可定位对象、原因 | 请求必要输入，不编造默认素材 |
| requires_decision | 候选/方案、保护差异、决定者 | 等待内容选择 |
| denied | policy code、范围与可操作修复 | 收窄请求或报告，不换入口绕过 |
| failed | 错误分类、效果是否已发生、允许的恢复 | 仅按已知安全性重试 |
| unknown_outcome | 外部任务/请求引用、最后观测、对账入口 | 查询或人工处理，禁止换渠道盲重发 |

工具接受了请求不表示作品已改变。采纳工具与生成工具分开；apply_changeset 必须校验当前版本、保护检查和必要的内容决定。读取工具也执行权限检查，大文件与完整素材不因“只读”就自动允许发送外部服务。

### 6.5 资源调度与用户能看到的原因

Temporal Task Queue 区分交互 Agent、媒体生成/处理、导出和索引；具体资源准入由共享服务产生额度/许可，持久等待与重试仍由 Temporal 管理。

资源需求来自计划估算，至少包括提供方并发/速率、模型上下文、CPU/GPU、内存、磁盘临时空间和成本额度。工作区配额限制一项批量任务独占容量，等待项显示“等待视频制作容量”或“预算不足”等真实原因。

在等待人工决定、定时器或外部供应商运行时释放本地 CPU/GPU 与连接许可，保留对应费用预留及任务引用。先满足必要输入和授权，再申请短期执行许可；避免占着 GPU 等待用户选图。

启动前显示总量/费用区间与并发方案。用户降低并发只改变未派发工作；降低数量需要明确排除哪些计划项，不能悄悄少交付。

### 6.6 恢复点与恢复动作

| 中断位置 | 恢复读取 | 可以继续什么 | 不允许做什么 |
|---|---|---|---|
| 编译完成但请求未派发 | PromptRender、请求意图、准入记录 | 当前权限/版本/预算复核后派发 | 直接使用已过期记忆或旧授权 |
| 模型流未结算 | ModelAttempt、提供方查询能力 | 查询；如无法确认则保留不确定用量并由明确策略/用户决定是否新请求 | 把流片段中的 tool call 当作已完成决定 |
| 供应商接单后失联 | operationId、providerTaskId、账本 | 查询/回调对账、等待人工 | 自动换渠道重复制作 |
| 产物已生成但接管失败 | 外部产物引用、Asset 接管记录 | 重试下载/验证/登记 | 重新生成同一逻辑产物 |
| 候选已存但领域应用失败 | Take、检查、ChangeSet、当前作品 | 重建必要应用差异 | 丢弃候选并重新付费 |
| 人工决定等待中 | DecisionRequest/Approval、版本/有效期 | 重现同一可审阅内容并等待 | 因刷新或重启自动批准 |
| 子 Agent 已完成但父级未收集 | 已提交结果/交付引用、mailbox 去重 | 收集一次并继续未完成计划项 | 再启动一个相同子任务 |

每次恢复产生 RecoveryReport，列出恢复依据、保留产物、需要重新判断的项目、仍未知的外部操作和预算。它显示在运行详情，不要求用户阅读内部日志。

### 6.7 Hook 与外部 Agent 的限制

Hook 只在指定阶段读写声明字段。BeforeContext 可提议额外资料引用，BeforeApply 可增加检查，observer 只能记录。影响 PromptRender 或参数的修改必须进入 source map，并在最终执行守卫后不能再次改写。

外部 Agent/MCP 提供方需协商结构化输出、取消、状态查询、作用域限制和续聊能力。请求依赖不支持的能力时在启动前拒绝。MCP 工具名与描述仅作为能力描述，不能自己决定 ORAFO 的用户授权。

Prompt、Skill 和 hook 可以扩展方法与能力目录；它们不能卸载硬保护、账本、权限或操作记录。第三方脚本使用主方案受控执行隔离，本文不新增另一套脚本调度器。

## 7. 调试与评测要能解释产品失误

### 7.1 四层检查

| 层 | 检查问题 | 证据 |
|---|---|---|
| 选择 | 是否选了适用 Agent/Skill/EditRecipe | 正负例、适用条件、被拒绝方案与理由 |
| 编译 | 目标、参考、纠正和约束是否正确进入请求 | PromptRender source map、MemoryRetrieval、绑定与转换 |
| 制作 | 供应商输出是否达到明确条件 | Take、局部/时间检查、实际费用与错误 |
| 应用 | 是否只修改预定作品使用位置 | ChangeSet、Clip 映射、当前版本与撤销验证 |

产品失败分类使用 WRONG_SCOPE、WRONG_REFERENCE_ROLE、FACT_CONFLICT_MISSED、CORRECTION_LOST、METHOD_INAPPLICABLE、PRESERVATION_FAILED、OUTPUT_UNUSABLE、EDIT_MAPPING_INVALID、APPLICATION_CONFLICT、UNNECESSARY_REGENERATION、INCOMPLETE_DELIVERY。网络错误与制作质量问题不混成一类“AI 失败”。

### 7.2 必需测试集合

Prompt 测试必须有变量/单位错误、引用删除、专业控制冲突、能力不支持、截断必需信息和渲染版本对照。Skill 测试必须有适用/不适用、缺输入、依赖变更、子任务部分失败、人工接管与升级回退。记忆测试必须有同名实体、剧情时间、局部覆盖、否决方向、删除后不再引用和摘要更正。

协作测试验证子任务产物 schema、决定者、同对象冲突、中途纠正范围和人工交回。Harness 测试使用真实组合的假提供方注入故障，另对已经接通的真实能力做小样；mock 不能证明视频保留表演。

主观检查使用用户提供的标准、固定作品对照与人工选择。结果保留“不确定”和“证据不足”；不把多个 Agent 同意当成独立证据。

### 7.3 统一验收记录

每条测试记录保存 taskInputRef、baseProjectRevision、frozenScope、Agent/Skill/Prompt/Recipe 版本、预期保护条件、允许变化、执行/产物引用、应用后版本、用量和判断人。失败能直接打开出错的变量、记忆、候选或 Clip 使用位置。

定义升级先跑受影响样例，再对比质量、范围正确性、重做数量、延迟与成本。不要以 token 更少或模型自评分更高单独决定发布。

## 8. 运行示例 A：12 镜短片只改 5 镜服装

### 8.1 输入与冻结

项目 film-07 当前分支有 TimelineRevision tl-r42，12 个 Shot 已完成，目标 shot-02/04/05/08/10 被用户选择。用户要求“衣服改深蓝棉布，脸、原表演、对白和已有剪辑保留”。

revision.request 从该选择创建 RevisionPackage rp-18，固定 5 个 Shot、对应已采纳 Take、实际 Clip 使用位置及源时间。其余 7 镜、全部声音轨、字幕和已有剪辑参数进入硬保护读/写检查。身份与表演保留分别列为语义目标和时间条件，不混同像素不变。

### 8.2 六个模块怎样配合

| 顺序 | 命令与数据 | 产品状态 | 输出与失败处理 |
|---|---|---|---|
| 1 | agent.start 关联 rp-18、影像修订 Agent v3、冻结 Scope | 方案待定 | Agent 读取衣服状态和源视频，不改变角色全局正史 |
| 2 | skill.resolve 选择源视频局部改装方法 v2；memory.retrieve 读角色身份与当前镜头例外 | 适配检查 | 新要求覆盖这 5 镜服装，其他项目/镜头偏好不扩散 |
| 3 | prompt.preview 绑定 targetColor、material、sourceTake、sourceRanges、maskTrack | 可试样或受阻 | 若只有整段重生成能力，返回 PRESERVATION_UNSUPPORTED，给可选方法，不开始五镜批量 |
| 4 | recipe.plan 计算 5 镜使用段与转场余量，选择一个风险最高镜头试样 | 待试样决定 | PlanRevision p6 说明原动作不能完全保证的部分及检查方法 |
| 5 | 用户选用真实可用局部编辑路径，批准最多 5 个目标候选和 1 次不合格重做 | 制作中 | 预算是数量限制示例；实际费用估算单独展示 |
| 6 | 每镜编译独立 PromptRender，子 Agent 按共享身份与局部服装约束协调 | 候选制作 | 同一人设引用固定；每镜源素材、时间和蒙版各自绑定 |
| 7 | shot-05 接单后超时，shot-08 面部动作检查未通过，其余完成 | 部分待检查 | 05 为 unknown_outcome，查询不重发；08 保留失败证据并只申请一次新候选 |
| 8 | 用户中途说“深蓝再灰一点，已经通过的三镜先保留” | 方向修订 | correction 创建 p7；只影响未派发/明确选择重做项，旧已接受值不偷偷改写 |
| 9 | 检查候选、确认语义目标、生成 Clip 替换映射 | 待应用 | 时长相同但动作时间不对应的镜头需人工对齐，不能自动拉伸全片 |
| 10 | 用户在此期间修改音乐音量；changeset.preview 读取当前 tl-r43 | 待应用 | 重建画面替换差异，保留音乐修改，不把整条旧时间线覆盖回来 |
| 11 | changeset.apply 固定目标 Clip 并生成 tl-r44 | 已应用待验收 | 其他 7 镜引用不变；原对白、字幕、关键帧与转场按已验证映射保留 |
| 12 | evaluation.run 检查应用后短片；用户确认 | 修订完成 | 记录实际作品检查与未承诺的语义限制；撤销生成新 tl-r45，费用事实不撤销 |

### 8.3 完成证据

五个目标的原/新 Take、引用范围、PromptRender 与保护检查可逐一定位；另外七镜的源引用和剪辑参数完全未变。合格候选不会因另两镜失败重新制作；05 对账成功后接管同一供应商结果。音乐人工修改保留。任何当前能力做不到的表演保留要求都必须在试样前或检查时明确暴露，不能因 Job succeeded 而自动通过。

如果用户只采纳三镜，RevisionPackage 显示部分应用并列出剩余两镜；不能把“已提交的请求都结束”说成五镜修改完成。

## 9. 运行示例 B：采访变播客、纠正发音、沉淀方法再复用

### 9.1 首次任务

用户导入一段采访，要求形成节目草稿、章节、字幕和封面。真实受访者原话要保留，主持人串词可改写，品牌名称有指定发音。任务关联录音 asset-interview-11、ProjectBible pb-9 和发布前必须人审规则。

| 顺序 | 命令与数据 | 状态及决定 | 完成与失败处理 |
|---|---|---|---|
| 1 | skill.invoke 采用访谈播客 v1，输入录音、节目目标、品牌词典 | preparing → ready | 缺少说话人确认时只等待对应槽位，原录音先做可用性检查 |
| 2 | agent.delegate 拆为转录/章节、封面、主持串词草稿 | 三项独立制作 | 分享同一节目目标；封面 Agent 不需要完整私密采访内容 |
| 3 | memory.retrieve 读取品牌发音精确词条、节目口吻偏好与资料引用 | ContextSnapshot c1 | 词典是领域事实，不能被向量检索的旧发音经验覆盖 |
| 4 | PromptRender 生成章节方案与串词；ASR 返回低置信片段 | waiting_input 仅针对转录确认 | HandoffPackage 定位原音频时间码；用户听后更正姓名与句子 |
| 5 | agent.returnWork 提交 TranscriptRevision tr-3 | 后续文本/字幕继续 | 更正进入当前事实与纠正记录，其他原话不被摘要替换 |
| 6 | 用户发现品牌串词读音不对，pronunciation.correct 更新词条 | 只重做受影响串词 | 精确定位两句 TTS 和字幕引用；受访者原声不重生成，不修改内容事实 |
| 7 | 长会话发生压缩，ContextSnapshot c4 使用摘要与当前词典 | 继续制作 | 摘要保留“原话不可重写”和已纠正姓名，读音仍从新词条精确读取 |
| 8 | 用户接管剪辑，把一段回答提前；agent.takeOver/returnWork | 原关联编辑暂停/交回 | 以新时间线为基线生成章节、字幕映射，不用旧时间码覆盖 |
| 9 | evaluation.run 检查词句/音频对齐、发音、原话与封面文字 | 待人审 | 缺字幕或原话被改写则硬性项失败；封面评分高不抵消 |
| 10 | delivery.prepare 形成固定版本节目包 | 待审核/可交付 | AgentRun 输出齐全可 succeeded，审核批准和公开发布分别完成 |

### 9.2 提炼 Skill

用户选择这次已验收制作，skill.createFromRevision 提出方法草稿。保留“先确认人名/术语、逐句试听串词、原声不重生成、按源时间修订字幕”的方法；删除该受访者隐私，把录音、节目受众、品牌词典和封面资料变成输入槽。

作者添加一份不同录音和一个缺少词典的负例。测试验证新资料不会带入旧受访者名字，缺词典时请求确认，ASR 部分失败仅阻塞对应段。通过后发布访谈播客 v2，原任务仍引用 v1。

“本次客户喜欢简短串词”先成为项目 CreativeLesson 候选；只有用户明确确认适用范围后才能成为节目偏好。它不自动写成所有用户的默认风格。

### 9.3 自动化复用

用户明确配置“每次采访导入完成后按访谈播客 v2 做转录和章节草稿”，限定来源集合、目标项目、每次时长、周期数量/费用预算和待审收件箱。模拟显示读取内容与输出位置，再启用。

重复导入完成事件只创建一个 AutomationRun 及关联 WorkflowRun。该运行固定 Skill v2、输入资产版本与预算。v3 发布不改变它；采用 v3 需要更新自动化定义、检查新输入/权限并重新模拟。

客户要求忘掉旧采访私人信息时，memory.forget 覆盖相关条目、摘要和检索派生；新运行不能通过 Skill 样例再次带回内容。仍待对账的媒体任务保留去敏操作记录。自动化暂停后不接纳新制作，现有草稿和审核关系保留。

### 9.4 完成证据

一项品牌发音更正只重做相关串词，原采访 Asset 与不相关 TTS 不变；转录人工纠正跨压缩继续生效；手动剪辑后的字幕按新时间线映射。新 Skill 不包含旧客户资料；自动化确实使用固定版本并按预算生成可审稿件，未被授权公开发布。

## 10. 必需命令与失败验收索引

| ID | 命令族 | 必须可运行的验收 |
|---|---|---|
| AI01 | prompt.createDraft / preview / publish | 未绑定必填变量时无模型调用，定位到输入槽；修复后 source map 正确 |
| AI02 | prompt.test / experiment | 固定输入比较两版本，产物隔离；实验失败不改变默认版本 |
| AI03 | prompt.rollbackDefault | 新任务使用旧发布版，在途任务继续原版本且可追溯 |
| AI04 | agent.start / delegate / collect | 子任务交付结构错误时父级不假定完成，其他合格输出保留 |
| AI05 | agent.correct / revisePlan | 修改五镜时只影响选择范围，已提交请求显示旧版本，待派发使用新计划 |
| AI06 | agent.takeOver / returnWork | 人工交回缺产物时仍等待；齐全后使用新对象版本继续 |
| AI07 | skill.create / validate / publish | 未删除旧客户固定内容的复用样例失败，修正后新输入可用 |
| AI08 | skill.enable / upgrade / rollback | 依赖不兼容不能假启用，历史 Invocation 版本保持 |
| AI09 | skill.invoke / retryItem | 局部失败仅重做选定项，Invocation 的交付状态与作品一致 |
| AI10 | memory.retrieve / correct | 同名角色与不同故事时点不串，局部服装例外不改全局正史 |
| AI11 | memory.disable / forget | 停用后不被新编译选用；删除传播到摘要与索引，历史标记不可重建 |
| AI12 | context.compact | 品牌发音、姓名更正、否决方案、待处理操作在压缩后仍有效 |
| AI13 | run.pause / resume / cancel | 资源许可释放，预留按真实在途状态保留；恢复显示具体检查结果 |
| AI14 | tool.execute / reconcile | 接单失联不重复提交；产物接管失败只重试接管 |
| AI15 | changeset.preview / apply | 同期音乐人工修改保留；旧图像候选不能覆盖新时间线 |
| AI16 | evaluation.run / accept | 任务成功但保护失败时修订未完成，部分应用明确剩余目标 |
| AI17 | automation.simulate / activate | 固定 Skill 与输入版本、周期预算、触发去重有效，产物进入待审 |

这些是补充验收，不替代主文档现有故障、媒体和产品旅程测试。可以让一个场景证明多个约束，但每个约束有独立可查看结果。

## 11. 与主规格的对应关系

主规格规定共同领域机制、产品入口和发布范围，本细则给出相应字段、命令、状态和失败处理。下表记录规范之间的对应关系，实现同一能力时共用类型与执行路径。

| 主规格 | 本细则对应部分 | 完成证据 |
|---|---|---|
| [3.5 进入项目](../../ORAFO-完全重构开发命令.md#35-按任务进入可工作的项目)、[3.6 结果位置](../../ORAFO-完全重构开发命令.md#36-结果必须回到明确的作品位置)、[3.7 播放与编辑](../../ORAFO-完全重构开发命令.md#37-关系播放与编辑的可见规则)、[3.8 现场状态](../../ORAFO-完全重构开发命令.md#38-统一的现场状态与下一动作)、[3.9 用户语言](../../ORAFO-完全重构开发命令.md#39-一套用户语言与渐进呈现) | 第 12 章出现时机、上下文/焦点、工具与方法、步骤卡及两条 UI 时间序列 | UIAI01—UIAI12；六系统可从作品现场操作，下一点击明确，候选/采纳/应用不混淆 |
| [4.8 共同事实](../../ORAFO-完全重构开发命令.md#48-六大系统之间必须保存的共同事实) | 第 1 章对象/冻结点、第 2.4 节 InputBundle 编译 | AI01、AI05、AI15；同一输入在 UI/Skill/Agent/API 中引用相同 bundle 与作品版本 |
| [4.9 系列与上下文边界](../../ORAFO-完全重构开发命令.md#49-系列项目会话与上下文的边界) | 第 5.1、5.5、5.6 节正史、时点、系列隔离与压缩限制 | AI10、AI12；不同剧情时点不串，缺失出处不补造 |
| [7.5 六系统协作协议](../../ORAFO-完全重构开发命令.md#75-画布promptagentskill记忆和-harness-的协作协议) | 第 1 章交接事实、第 2.4/6.4 节编译与工具结果、第 8—9 章运行示例 | AI01、AI09、AI15、AI16；候选、采纳和应用各自有证据 |
| [8.1 AgentDefinition](../../ORAFO-完全重构开发命令.md#81-agentdefinition) | 第 3.1—3.3 节定义、处理选择与交付 schema | AI04；不适用任务拒绝，子任务错误输出不被当完成 |
| [8.6 团队协作](../../ORAFO-完全重构开发命令.md#86-团队协作必须体现在产物与决定上)、[8.7 交接包](../../ORAFO-完全重构开发命令.md#87-工作上下文与交接包) | 第 3.4—3.6 节决定权、中途输入、接管与交回 | AI05、AI06；过期决定不推进新计划，人工版本被保留 |
| [9.16 状态与控制面](../../ORAFO-完全重构开发命令.md#916-可观察的执行状态与控制面) | 第 6.1—6.4 节状态权威、转换、Step 与工具协议 | AI13、AI14；命令接纳与生效可分别查询 |
| [9.17 资源与预算](../../ORAFO-完全重构开发命令.md#917-资源上下文与循环预算) | 第 6.5 节资源许可、等待和数量影响 | AI13；正常排队可续行，用户暂停不会被资源到达取消 |
| [9.18 回放与恢复](../../ORAFO-完全重构开发命令.md#918-回放重试分支与演化) | 第 6.6 节恢复动作表与 RecoveryReport | AI14、AI15；未知结果不重发，候选接管失败不重新制作 |
| [9.19 评估与调试](../../ORAFO-完全重构开发命令.md#919-评估与调试成为产品的一部分) | 第 2.6—2.7、7.1—7.3 节来源调试与四层评测 | AI02、AI04、AI16；定位选择/编译/制作/应用失误 |
| [13.1 Prompt](../../ORAFO-完全重构开发命令.md#131-prompt-一等资源) | 第 2 章专业控制、变量引用、编译、发布与实验 | AI01—AI03；硬保护不被默认值或模型切换吞掉 |
| [13.6 记忆](../../ORAFO-完全重构开发命令.md#136-记忆与项目知识) | 第 5 章权威、检索、纠正、压缩与删除传播 | AI10—AI12；停用/删除后新请求不再引用旧内容 |
| [13.7 作者工作台](../../ORAFO-完全重构开发命令.md#137-prompt-与-skill-的作者工作台) | 第 4 章自然语言创建、提炼、编辑、组织、发布、manifest 与调用记录 | AI07—AI09；依赖、权限、升级与输入适配可验证 |
| [13.8 联动验收](../../ORAFO-完全重构开发命令.md#138-promptagentskill-与记忆的验收关系) | 第 8—10 章两个运行示例与 AI01—AI17 | 与主规格 SYS 场景交叉关联，采用真实输入、产物和应用后版本 |
| [17.5 可操作 API](../../ORAFO-完全重构开发命令.md#175-六大系统的可操作-api-与外部-agent-接续) | 第 1.3、2.5、3.3、4.5、5.3 节命令族与第 6.7 节外部能力 | 同一身份/范围下外部调用与 UI 产生相同领域行为，实际命令命名以公共 contracts 为准 |

主规格第 13.4 节的全部必做制作 Skill 使用这些共同契约。本文件的播客 manifest 只提供完整示例，不缩减制作目录；AI 验收项用于逐条定位本细则义务，不替代主规格 SYS、PF 和产品旅程验收。

## 12. 创作者交互协议

本章规定六个系统怎样出现在一次真实创作中。作品编辑面、项目助手和按需展开的过程详情共用 WorkContext、PlanRevision、InputBundle、ResultSet 与领域事件。卡片是这些事实的可操作投影，不引入卡片自己的运行状态或第二套命令。用户无需理解 Harness、Step 或编译器，才能完成制作。

### 12.1 界面分工与主动开口的边界

默认工作区只保留作品现场、项目助手入口和紧凑任务摘要。专业参数在目标对象旁编辑；计划、方法、任务组在助手区按需展开；长期定义进入作者页。关闭助手区仍能在画布或时间线上查看进度、处理卡点和打开结果。

| 发生的事情 | 界面出现什么 | 用户动作与系统反馈 | 何时不出现 |
|---|---|---|---|
| 用户明确修改标题、图层位置等已授权确定性内容 | 就地修改及简短操作回执 | 回执列出目标与已生效版本，支持适用的撤销 | 不派角色，不弹计划卡，不要求确认原话 |
| 用户明确要求一次生成，输入与授权齐全 | 紧凑制作单，列目标、数量、引用与费用界限 | 提交后固定本次输入，制作单变为同一任务的进度入口 | 不为已确定方向列虚假的三个方案 |
| 要做多步骤作品，关键方向尚未确定，或存在影响交付的取舍 | 计划卡，最多先呈现当前要决定的 2—3 个有实际区别的方案 | 选方案或编辑目标；显示产物、保留内容、试样、费用与需要本人选择的节点 | 不把每个内部 Step 变成用户审批 |
| 方法确实需要一名专业角色承担独立产物 | 计划/过程卡中的负责人徽标和交付行 | 可查看职责、当前交付、替换或接管；委派完成才显示结果 | 不因调用一次模型就创建一个“专家”；不以角色间寒暄刷屏 |
| 发现会使当前方案失效的新事实、范围扩大或费用越界 | 在原计划/任务卡上出现待处理项，助手给一次摘要 | 用户看差异后调整、缩小或停止；新决定绑定新版本 | 不对无行动价值的内部检查主动发消息 |
| 有候选可比较、必需人工决定、执行卡住或全部交付 | 结果卡、决定卡或阻塞卡；与对象徽标联动 | 一个明确主要动作；多人多任务通知合并 | 无变化不重复播报，不把每个工具回调当新消息 |

这里的“指挥者”是项目助手对目标、分工与交付的统一责任入口，不是持续旁白。它在用户需要理解取舍、提供材料、接手决定、处理障碍或收取交付时开口。专业角色只有在真实委派后，或用户明确选择该角色时出现；用户选角色仍不能扩大其权限、写入范围或预算。

计划卡不是新的授权入口。已获授权且目标明确的多步骤任务可自动生成并执行计划，过程卡标明执行依据；只有缺少必要内容决定或现实授权时才等待。日常明确动作无需额外审批；公开发布、付费超限、扩大写入范围等仍按现有权限与决定规则处理。

同一计划的可操作卡都引用一个当前 PlanRevision，多个入口呈现同一事实的投影。修改方向后原卡保留历史摘要和“已被新版替代”，跳转到当前卡；过期卡的按钮不能继续派发旧任务。长方案先显示交付、保护、成本与待决定项，其余步骤可展开。两种方案若只是换一种措辞，不构成可比较选项。

### 12.2 项目对话、对象对话与注意力位置

| 场景 | 作用域协议 | 具体组件与操作 |
|---|---|---|
| 从项目首页打开助手 | 使用该项目当前会话，可选择已有会话或明确新建 | 标题显示项目/分支；输入框上方可见目标范围，不默认代表项目全部可写 |
| 在一个镜头、角色或音频片段上点“与助手讨论” | 默认是同一项目会话的对象视图，并为下一次提交固定对象范围 | 输入框范围条显示对象、使用位置/时间段、版本；“转为项目问题”与“固定此对象”可切换 |
| 用户只是在画布选择了别的对象 | 改变 WorkContext 的当前选择，不改变正在运行的冻结 Scope，也不偷偷替换已经填好的素材槽 | 未固定的新输入可显示选择建议；已固定范围继续显示原对象，并提示“当前查看其他对象” |
| 用户输入尚未发送便切换对象 | 保存未发送内容与其原范围 | 继续原范围或明确改绑；改绑后展示受影响的引用和输入槽，不无声清空草稿 |
| 用户需要独立探索另一方向 | 显式“另开讨论/基于此方向分支”，建立对应会话/分支关系 | 选择携带目标与资料，显示继承清单；不用复制整个项目聊天作为新上下文 |
| 用户从消息跳到作品后继续创作 | 卡片引用 PlanRevision/Job 的 ResultPlacement 和相应返回定位，不另外保存可变的制作目标；导航定位对象、对应版本、区域或时间码 | 结果准备好只点亮入口；用户点击才跳回，不抢播放头、选区或当前输入焦点 |

对象视图是相关内容筛选，不是隐私或上下文隔离保证。界面提供“只看此对象”和“查看项目讨论”，同时在“本次使用内容”列出执行真正读取的来源；隐藏消息不等于停止读取。系列的其他集数仍按第 5 章的权限、时点与引用规则检索，不能因为属于同一系列便全部带入。

PlayContext 只表达正在播放的时间线/版本、时间、实际使用及范围，与 WorkContext 选择和视口独立。播放点亮当前实际使用，不把同源候选都标为播放中；点击对象不自动跳播放头，跟随播放须由用户明确开启。返回定位可以建议定位播放位置，不能借导航修改制作 Scope。

每次用户更正、暂停、改方向或接管，回执必须显示“收到”与“生效”区别。例如“改为冷色已保存，将作用于尚未提交的图 3；图 1、2 已有候选，是否重做可在结果中选择”。不能只回复“好的”让用户猜测影响。命令被拒绝、版本冲突或仅排队时，保留原文及目标，提供修正入口。

### 12.3 创作者控制台的消息类型与卡点处理

助手区支持对话，但以真正可操作的事件组织内容。下面的类型是 SessionEvent/领域记录的展示类型，不另建消息驱动的执行器。

| 消息/卡片 | 最小可见内容 | 主要下一动作 | 展开后可见 |
|---|---|---|---|
| 用户任务与修改回执 | 原意、当前作用域、接纳/生效状态 | 查看影响或撤销可撤销操作 | commandId、实际版本、未影响/已提交项 |
| 缺材料卡 | 缺哪个输入、接受什么、影响哪项交付 | 选取/拖入材料 | 来源限制、类型/时长/数量错误、可继续的独立工作 |
| 澄清卡 | 不能从现有材料判定的一个具体问题 | 选值或给值 | 采用默认值会改变什么；允许暂存草稿 |
| 计划/内容决定卡 | 决定对象、选项差异、样例、影响和有效版本 | 选择方案/候选 | 费用、保护结果、依据、剩余决定；不混入权限授予 |
| 权限/预算卡 | 尚缺的实际权限或资源、当前已用与仍需部分 | 调整范围或按实际授权流程继续 | 计费预留、未知费用、授权失效原因；不以选中内容方案视作付费同意 |
| 方法/专业分工卡 | 使用的方法版本、负责人、交付项和目前阶段 | 查看进度或打开待处理项 | 步骤、输入来源、调用记录与验证 |
| 进度摘要 | 哪些在制作、已可看、需要本人、受阻 | 处理最有行动价值的一项 | 具体子任务与资源等待原因；无可靠分母不显示假百分比 |
| 结果卡 | 真实可预览产物、候选/已采纳/已应用标记、必需检查 | 比较、采纳或查看作品 | 原始输入、参数、费用、使用位置和检查依据 |
| 纠正/记忆建议卡 | 纠正在哪些地方生效，是否只是本次；候选记忆的内容与范围 | 查看影响；确需复用时选择记住 | 来源、更正对象、过期步骤；不自动写入全局偏好 |
| 阻塞/恢复卡 | 当前确定事实、未确定事实、保留的进度和一种可行下一步 | 依据原因查询、补充、比较版本或继续 | 取消的局限、需重新制作的准确范围 |

卡片主按钮的对象和范围必须可读，例如“补齐图 2 的产品参考”“仅重试字幕导出”“比较镜头 08 的版本”；避免统一写“重试”或“继续”。不存在有效动作时明确显示等待原因与可返回位置，不能留下空转按钮。技术日志、原始请求与诊断默认折叠。

专业角色可以给简短方案理由、引用证据和检查结论，不展示或伪造模型内心独白。界面展示“正在转录录音”必须有已派发工具或实际步骤事实；尚在组织请求时不能假装正在渲染。

键盘能够依次到达范围条、待补槽、主要动作、结果与返回位置。色彩以外须有状态词和图标；通知聚合后仍能逐项展开。低频辅助技术播报阶段与需操作事件，不逐 token、逐百分比打断用户。

### 12.4 并行任务怎样在画布上扫视

任务栏、对象徽标、助手进度卡和 Skill 步骤卡查询同一 Run/Job/Invocation/ResultSet 投影。父任务显示“3 项可看、1 项等你、2 项制作中”，数量来自实际交付项；一个产物有多个内部 Job 时不能重复计数。

对象附近只显示一个合并徽标，点开列出针对该对象的任务与版本。批量任务提供按交付项排列的小图/波形/文本摘要，可筛“需要我处理”“有候选”“受阻”“全部”，并通过选中行定位画布。点击“下一待处理项”先聚焦卡点，再提供回到原视图的位置。

| 扫视状态 | 卡片事实与下一点击 |
|---|---|
| 正在排队 | 显示资源类别与可用的等待/缩小范围动作；不能假称用户暂停 |
| 同一对象有多个任务 | 分别标明源版本与目标；默认展开当前分支相关任务，不覆盖彼此进度 |
| 一些结果先完成 | 先开放预览和比较；部分采纳须采用显式逐项模式，默认批次采纳仍原子提交 |
| 一个子任务受阻 | 定位该项的具体缺口；独立且已授权的项可继续，依赖该项的下游显示等待对象 |
| 用户手动编辑了目标 | 显示“作品有新修改”，保留候选；应用时比较版本及变更位置 |
| 用户暂停后结果回调到达 | 可以更新“已有结果”，暂停标记继续保留；仅用户有效继续命令恢复派发 |
| 离开后重回项目 | 显示自上次查看以来的完成/卡点摘要，并恢复用户保存的视图 |

“清除通知”“收起任务”“归档对话”不会取消任务或删除产物。取消必须给出目标任务和影响；已提交外部制作可能仍有费用和结果，界面继续接收结算与隔离结果，但不自动恢复创作派发。

### 12.5 就地 Prompt 与作者页的分工

就地制作面板回答“这次怎样做”。Prompt 作者页回答“以后怎样复用这个定义”。二者引用相同 PromptRevision/Binding schema，不能分别保有一份实际请求。

| 就地组件 | 具体行为与反馈 |
|---|---|
| 目标栏 | 显示当前对象、数量、使用位置和版本；修改目标先重做绑定/兼容检查 |
| 本次要求 | 编辑本次表达；提出保护要求转为结构化 Constraint，并显示是否有能力验证 |
| 专业控制 | 只列该模态/能力支持的控制；展示默认/继承/本次覆盖与单位，无法支持时有可行替代入口 |
| 引用条 | 素材缩略图/波形、引用角色、版本、选取区域/时间与顺序；拖入后先分配槽，歧义时让用户选 |
| 继承条 | 按本次输入、对象/使用位置、角色、项目的可适用来源展开；显示最终生效值与锁定原因 |
| 冲突条 | 同屏列出字段、两个来源、影响项；在原字段上解决，不送用户去读长配置文件 |
| 本次使用内容 | 可选记忆与必须事实分区，显示采用/排除理由，链接第 12.6 节动作 |
| 制作按钮与简短汇总 | 显示目标数量、费用界限、候选产物位置与待解决事项；缺项直接定位 |
| 查看实际输入 | 折叠查看 PromptRender 的实际消息、媒体顺序、参数与来源图；不在 InputBundle 存第二份渲染结果 |

继承条是解释来源，不额外设立一条“角色总比镜头优先”的规则。最终值仍由第 2.3 节绑定优先级、字段适用条件与硬约束检查决定。跨对象批量编辑先显示共同值和差异值；“多值”不是空白，不允许一次无意提交覆盖所有差异。

例如项目风格为暖色，角色参考要求服装深蓝，镜头本次要求冷色室内，三者可以各自生效；界面不制造不存在的冲突。若用户在文字里要求红衣，而该镜头锁定服装深蓝，则显示“服装颜色：深蓝，来源为镜头保护”。有权者可以明确修改该领域约束并预览涉及哪些使用位置；无权者可提出调整请求或保留深蓝。删掉 Prompt 中的词、换 Agent、选择另一个默认值均不能绕过锁定。

对可覆盖的风格偏好，“仅本次用冷色”只创建本次覆盖；“将项目风格改为冷色”才修改项目设定，必须显示影响范围。恢复继承删除本次覆盖，不删除来源。继承变化不改写已提交的生成请求，面板告知将作用于哪些后续步骤、哪些候选需要用户决定是否重做。

作者页提供段落/变量/引用槽的结构视图、版本差异、样例、检查、发布与实验。现场点击“编辑可复用 Prompt”携带选中的定义、相关输入样例和返回位置；默认新建草稿。保存草稿不会改变当前制作；发布或选择新版本后，需要显式“本次采用此版本”并重新编译。反向从作者页试用时选择隔离测试输入、实际预算与产物位置，不静默修改原项目。

### 12.6 记忆在做活时出现在哪里

提供三个入口：作品现场的“教给项目/更正设定”，助手的“本次使用内容”，项目资料区的“项目知道什么”。不把所有上下文都叫记忆，也不要求每次聊天后出现记忆确认弹窗。

| 用户意图 | 操作入口与实际作用 | 不能混淆的情况 |
|---|---|---|
| 只纠正当前素材或一次制作 | 在转录、画面批注或助手中更正；回执指明当前对象与后续影响 | 更正姓名先修转录/角色事实，不自动成为个人偏好 |
| 以后在本项目也这样做 | 从更正回执选择“记为项目偏好/更正项目设定”，预览具体内容、范围、来源 | 事实更正写回对应领域对象；不复制一条更高优先级记忆压住旧事实 |
| 我习惯这种风格 | 明确“记为我的偏好”；可选择适用媒体、项目类型和例外 | 用户对一张候选的采纳不足以推定长期习惯 |
| 这句话不要记住 | 输入时“此次不形成长期记忆”，或对候选记忆选择“不记” | 不提炼新偏好/经验、不创建相应长期记忆；本任务必需输入和执行记录仍按保存规则存在，不能宣传成无痕模式 |
| 这次别用以前的偏好/资料 | 在本次使用内容排除指定可选条目，显示影响步骤与后果 | 重编译尚未派发步骤；已提交请求不能收回。该操作不全局停用、不删除其他项目记录 |
| 这条事实不对、锁定条件要改 | 点击“更正来源”或“调整约束”进入原事实/约束操作 | 必需事实、授权与硬保护没有“本次移除”按钮；需要实际权限与当前版本校验 |
| 今后别再用、或彻底删除 | 项目资料/个人偏好管理中的停用与删除计划 | 停用与删除分开；删除传播、公开副本及无法回收范围按第 5.7 节展示 |

“本次使用内容”对当前待派发步骤展示草稿来源；提交后切换到该步骤冻结 ContextSnapshot/MemoryRetrieval 的实际使用记录，两者有清晰标签。候选完成后点击“移除并重做”是新制作，有新 InputBundle、版本与费用，不篡改历史列表让用户误以为先前没读取过。

“项目知道什么”按目标/决定、角色和品牌设定、偏好、方法经验、来源资料组织。每项可看来源、适用范围、生效时点、确认情况、使用记录和冲突；可搜索“为什么用了这个称呼”。缺少来源的摘要显示“原材料不可用”，不能提供看似完整的出处。删除请求进入可预览范围的删除计划，不连带删除无关已采纳作品。

只有用户明确要求复用，或一项高价值、可表述、有来源的纠正适合复用时，才在操作回执中提供一次轻量记忆建议。连续多个建议合并在待整理列表，可忽略、不记或批量审核；忽略不妨碍继续制作。自动摘要属于会话维护，不能借此偷偷升级为跨项目事实。

### 12.7 统一工具目录与命名

顶层入口统一称“工具与方法”。普通界面使用“工具、预设、制作方法（Skill）、项目模板”：工具完成具体动作，预设保存工具参数/引用槽默认，制作方法组织步骤和判断/检查，项目模板初始化结构。工具与制作方法采用作品动词命名，例如“裁剪画面”“替换局部内容”“转录音频”“生成配音”“采访转节目草稿”。提供方名称、模型版本与内部 Capability ID 放在能力/路由详情中。同一个注册工具的画布菜单、搜索、助手卡、Skill 步骤和 API 文档使用同一规范名称与稳定 ID，旧称作为搜索别名。

目录条目显示能接受的输入、产出、适用对象、保护能力、当前是否可用、费用类别和一个主入口。搜索先匹配用户目标与当前对象，保留“查看全部”避免上下文过滤把能力彻底藏掉。多提供方支持同一动作时进入该动作的制作选项，不制造数张几乎同名的工具卡。

ToolRecipe 仍是底层 Capability/EditRecipe/WorkflowDefinition 的组合视图。“采访转节目草稿”用可复用方法卡展示步骤；“转录音频”可以独立运行。二者互相可达，但运行一个底层工具不能在历史中标成完整方法交付。用户可以收藏工具或方法，并按个人集合整理；收藏不复制定义、不额外安装、不授予权限。

不兼容或不可用条目保留说明并提供实际可行的下一动作，例如“先选音频”“此格式需转码”“选择支持透明通道的制作方式”。没有可用渠道就说明当前不可执行，不能允许点击后才用不支持的能力偷偷降级。工具目录的内容、兼容状态与权限由注册信息投影，禁止前端手写另一份清单。

### 12.8 Skill 的步骤作者与运行过程

Skill 作者页以步骤卡为主，专业方法正文作为可编辑的说明区。自然语言创建和从成功过程提炼都先生成同一结构化草稿，作者可在可视步骤与文本差异之间切换。采用声明式流程定义表示执行条件，不能把任意散文中的“然后”解析成隐形分支。

| 作者组件 | 必须能完成的编辑与检查 |
|---|---|
| 方法概览 | 用途/负例、名称、来源、适用对象、必交产物；名称不冒充底层工具 |
| 输入槽卡 | 类型、必填/条件必填、数量/单位、允许来源与示例；输入从 PortSpec/schema 投影 |
| 步骤卡 | 目的、所用工具/Prompt/方法、输入连线、输出、前置条件、负责人、是否可选、失败处理、人工决定点 |
| 依赖视图 | 重排只在依赖合法时成立；断开的必需输入定位到槽，不保存成可发布的正常流程 |
| 输出与检查卡 | 必交/可选产物、可接受替代物、必须检查与主观选择；必需检查不得作为普通可删步骤 |
| 调试带 | 选择样例，预演解析/校验；实际制作另列费用与隔离草稿，逐步看输入/输出/检查 |
| 差异与发布 | 自然语言修改生成步骤/输入/权限/产物差异，作者确认草稿；测试、版本、安装/更新按第 4 章执行 |

步骤卡不是要求复杂流程只能排成单列。并行组、条件分支与人工决定在清晰的展开视图中表达，但底层仍引用一个受支持的 WorkflowDefinition；不为可视编辑器另造浏览器或服务器流程引擎。只允许作者组合已授权且契约匹配的能力。

在作品现场选用 Skill 后显示方法卡和输入槽。唯一、类型兼容、范围明确的当前选择可预填为可见引用；多个可用对象、时间范围或引用角色有歧义时，只给建议候选。改变画布选择不会替换已填槽。点“用当前选择替换”才改变草稿，并立即标出输出/费用影响。用户可以拖素材、选择对象或用自然语言补槽，最后都解析为同一个 InputBundle。

运行方法时保留步骤卡，状态显示“等待素材、待开始、正在制作、等你选择、已产出、已复用、已替代、已跳过、受阻”等用户文案。这些是 Run/Job/Decision/步骤执行事实的显示词，不能与第 4.4、6.2 节另起一套持久状态机。每步的产物可定位到画布/时间线，整体任务摘要与第 12.4 节一致。

用户中途操作必须区分以下情况。

| 中途动作 | 允许条件与实际变更 | 不能采用的行为 |
|---|---|---|
| 跳过可选步骤 | 该步骤尚未提交且无需执行，所有保留的下游输入仍可满足；显示省去的产物/费用并修订计划 | 用“可选”标签覆盖真实下游依赖 |
| 用已有素材替代生成步骤 | 替代素材通过该步骤输出的类型、范围、权限和必需检查；记录新 Binding 和来源 | 标“已生成”，或因为有一个同类型文件就跳过内容/版本检查 |
| 去掉某项交付及其下游 | 当前方法支持可选交付；明确变更交付目标，计算受影响子图，新 PlanRevision 生效 | 删除 Skill 契约必交产物却仍显示原方法完整交付；不支持时需换方法/编辑新版本 |
| 复用已完成步骤 | 输入、依赖版本与必需检查仍有效；显示复用依据 | 更正来源后仍把旧字幕、旧口型或旧检查标为最新 |
| 跳过必需事实/权限/保护/检查 | 不允许；提供补材料、纠正来源、缩小任务或取消入口 | “我知道风险”按钮绕过无权写入、预算、身份确认或必须验证的保护 |
| 跳过正在调用的外部制作 | 转为取消/隔离输出流程；未确认的外部结果保留查询与费用状态 | 直接涂成“已跳过”，释放未知计费预留后重发 |
| 暂停、自己完成某一步、交回 | 暂停派发，展示接管范围；人工产物通过原输出契约后形成 HandoffPackage 和新输入 | Agent 继续改同一对象，或仅凭用户说完成就伪造输出 |

“编辑方法”影响可复用版本；“调整这次运行”只修改当前允许的参数、可选步骤和输入。运行中结构性改变超出已发布方法契约时，必须分支成新的草稿方法/计划并重新验证；不能在后台偷偷改写 SkillVersion。预算只释放已确认未发生的部分，已发生成本和未知结算继续保留。

### 12.9 常见卡点与唯一主要下一点击

| 卡点 | 当场显示 | 主要动作与完成反馈 |
|---|---|---|
| 选错对象或误把整段录音当片段 | 冻结范围与当前查看范围并列 | “修改下一次输入”；已提交部分另选取消/隔离，不能重新解释历史请求 |
| 人名/品牌读音不确定 | 原音频时间点、转录候选与影响项 | “播放并确认”；保存来源修订，相关未派发步骤重新编译 |
| 必需保护能力不支持 | 不支持的具体保留项、已有候选和可行方法差异 | “选择可验证的方法”；没有方法则缩小任务或保存草稿 |
| 供应商结果未知 | 已提交的项目、仍不确定的结果/费用、最后查询事实 | “查询提交结果”；查不到不能以新生成冒充查询 |
| 预算不足/权限已撤销 | 受阻范围与可继续部分，已花/预留/未知分开 | “调整范围”或按实际授权继续；获得许可后仅有效继续命令恢复 |
| 作品版本已改变 | 用户修改与拟应用内容的位置差异 | “比较并选择应用范围”；生成新版 ChangeSet，旧卡作废 |
| 可选记忆不适用 | 来源、适用条件和当前影响步骤 | “本次不用”；显示尚未发送步骤的新编译结果，已发请求另处理 |
| 已用资料被删除或撤权 | 缺失来源、影响步骤与保留的有效产物 | “替换来源”；不能从旧摘要恢复被删除内容继续发送 |
| 部分产物失败 | 已有产物、具体失败项、是否还需制作/仅需登记 | “仅处理失败项”；不将成功项重复提交 |
| 暂停后重新进入 | 暂停人/原因、已到达的结果、待派发项 | “查看后继续”；用户暂停不会由回调或重新打开页面解除 |

### 12.10 UI 时间序列 A：从一句想法开始制作三张社媒图

以下为拟议产品验收剧本，预算与产物数量属于测试输入，不代表真实调用已发生。用户只有一句想法“给新开的山雀咖啡做三张开业图，周末来店送一杯”，随后上传 logo 和三张店内照片。

| 顺序 | 用户看到与操作 | 系统具体反应与数据 | 完成此步的判断 |
|---|---|---|---|
| 1 | 在新项目输入想法、拖入四个素材 | 创建任务草稿；范围条为当前项目草稿，材料显示 logo/店内照角色建议 | 无输入被偷偷赋为产品身份参考；用户可改角色 |
| 2 | 一张澄清卡询问活动日期与赠送条件，已有信息不重复问 | 未确认的商家承诺标为待确认字段；可同时整理参考，不把猜测写成广告事实 | 用户补“9 月 19—20 日，到店任意消费送小杯美式”后事实带来源 |
| 3 | 查看两个方向的简短计划卡：照片排版、插画氛围；产物与文案相同 | 卡片列保留 logo、准确活动信息、三张规格、试样与总额上限；方案差异来自可见构图样例/模板，不假称已有付费成品 | 用户选照片排版并将暖色确认为项目基础风格；实际生成权限/预算不足时另走权限卡，未获授权不派发 |
| 4 | 第一张图现场打开制作面板，选标题与副文案位置 | 看见项目暖色偏好、logo 固定引用、照片来源；本次改为冷色，选择“仅本次”，活动日期是事实引用 | 只创建本次风格覆盖，项目偏好不被改变；文字准确性检查保留 |
| 5 | 按已有授权开始试样，助手卡出现“视觉排版”负责人 | PlanRevision/InputBundle/PromptRender 固定；专业角色承担三张图的视觉交付，文案校对承担独立检查，过程卡合并进度 | 不生成一串角色自我介绍；作品任务徽标可跳到试样 |
| 6 | 比较首张候选，选“保留这个布局，继续其余两张” | 内容决定固定候选与有效计划；允许范围内继续另外两张，不重复问已授权费用 | 决定不被解释为公开发布、扩大张数或无限重做授权 |
| 7 | 画布上三张位置可扫视，一张已可看、一张制作中、一张缺清晰参考 | 缺素材卡精确指向图 3，主按钮“替换图 3 的照片”；其他独立工作继续 | 用户拖入清晰照片后只重编译图 3；不改变图 1、2 的冻结输入 |
| 8 | 用户暂离后回来，看到两项结果和一项待处理摘要 | 恢复原视图，结果不自动抢焦点；点“下一待处理项”定位图 3 的日期校对问题 | 卡片链接到文字区域和原活动事实，而非要求用户读原始请求 |
| 9 | 三张通过必需检查后打开结果比较，采纳整组 | 形成 TakeSelection 与当前版本 ChangeSet；默认整组原子应用 | 出现版本冲突时先比较；应用成功才显示三张已在作品中 |
| 10 | 直接点选标题把字号改小两级 | 确定性领域命令立即生效，回执提供撤销；不调用 Agent、不出现新计划 | logo、其他图层和活动文案保持各自版本关系 |
| 11 | 在作品上导出图片，并把图 1 的风格标为项目偏好候选 | 导出按实际作品版本；记忆建议只包含可复述的风格和适用范围，用户可以不记 | 导出成功、候选/已应用区分明确；记偏好不等于允许对外发布 |

此剧本必须同时覆盖无复杂计划的最后一次小编辑与首次创作的必要方向协商。不能为了体现六个模块，强迫用户打开六个页面。

### 12.11 UI 时间序列 B：从采访素材开始，半程接管并复用方法

使用第 4.9 节“采访转节目草稿”既有版本。用户上传 28 分钟采访、已有品牌封面和声音参考，要求制作 12 分钟待审核节目、章节与字幕；初始封面模式为生成，随后改为使用已有封面。

| 顺序 | 用户看到与操作 | 系统具体反应与数据 | 完成此步的判断 |
|---|---|---|---|
| 1 | 选中录音，在统一目录找到“采访转节目草稿”，类型为方法 | 方法卡说明为什么适用、输入输出与版本；录音槽可见预填，声音参考和封面仍需明确角色/模式 | 当前画布选择改变不会替换录音槽 |
| 2 | 用户填写受众、时长、主持配音，查看步骤卡 | 卡片列转录、结构草稿、配音、音频编辑、字幕、封面、交付检查；显示并行关系、必要选择与费用 | 缺声音授权/预算时精确卡住对应制作；已有授权不再索要重复许可 |
| 3 | 在“本次使用内容”排除个人通用的轻松口吻偏好 | 只排除本次适用的可选偏好；目标、原话保护、身份与读音确认仍有来源且不可直接移除 | 待派发 PromptRender 采用本次口吻；旧读取记录不被改写 |
| 4 | 开始后，转录进度在音频对象和步骤卡同步显示 | 一个 Invocation 关联既有 Run；声音/封面任务仅按依赖与已授权范围派发 | 控制台不把每段 ASR 回调都变成聊天消息 |
| 5 | 三个人名待确认卡出现，点第一项播放原时间段并更正 | 写入转录/说话人来源修订，标出字幕与章节受影响；其他不依赖身份的工作可继续 | 必需署名检查不能用“跳过这一步”绕过 |
| 6 | 用户说“封面不要再生成，用这张”，拖入已有封面 | 尚未提交的生成步骤改为已有素材路径；检查尺寸、来源权限和内容，更新 cover.mode/source 与新 InputBundle | 步骤显示“已替代”，封面 ResultSet 仍必交；不把必需产物从契约删掉 |
| 7 | 若封面请求实际上已提交，用户看到“已提交，正在确认结果” | 取消/隔离旧结果、保留查询与计费，再按当前授权使用已有封面；只释放确定未发生的预留 | 不把旧请求伪装成已跳过；结果未知不能盲目重发 |
| 8 | 用户觉得访谈节奏不对，点击“暂停并接管转录剪辑” | 暂停未来派发，显示可编辑草稿与待完成项；已外发请求继续结算，但不自动唤醒 | 用户能剪掉一段并移动两句话，系统保存真实草稿修订 |
| 9 | 用户交回并说“这是最后结构；品牌读音用第二版，这次不用记我的剪法” | HandoffPackage 包含人工变更；品牌读音修订进领域资料，本次不提炼剪法长期偏好 | 回执显示仅哪些配音句/时间线/字幕受影响；读音事实不因“不记剪法”丢失 |
| 10 | 查看继续卡，决定保留已合格配音，仅修两句并重新对齐字幕 | 当前版本检查后续行，新的 InputBundle 引用人工结构；复用检查决定哪些产物有效 | 旧音频、旧字幕的版本不能被标为新结构已验证 |
| 11 | 字幕导出失败，主按钮为“仅重试字幕导出” | 沿第 6.6 节恢复，保留转录、已合格配音和音频草稿，不重复制作 | 存在真实字幕文件且匹配当前时间线后才通过交付检查 |
| 12 | 在结果卡播放节目，检查章节、字幕和已有封面，创建待审核交付包 | EpisodeOutput 的全部必需产物齐全，标明 ready_for_review；人工审核/发布是独立操作 | 没有生成封面也能有合法已有封面 ResultSet；待审核不显示为已发布 |
| 13 | 从本次成功过程选择“提炼为我的方法” | 打开步骤作者草稿，保留可复用步骤和约束，将采访、品牌名、声音和封面变为输入槽 | 不带入“不记”的个人剪法偏好；私有素材不自动打包 |
| 14 | 用户在步骤卡把默认封面设为已有素材，添加适用说明，再用另一段录音测试 | 展示输入/步骤差异，检查输出契约，付费试做明确预算且进入隔离草稿；无实际试做不能标真实验证通过 | 发布新版本后可安装到项目；旧 Invocation 仍引用原版本，新任务选择版本后才使用 |

### 12.12 交互验收记录

本章 UI 项补充 AI01—AI17。验收使用真实 UI 命令、事件与产物引用，录屏中的动画或静态样机不代替执行证据。

| 编号 | 必须通过的验证 |
|---|---|
| UIAI01 | 同一用户先做复杂创作再改一个字号；前者有有效方向决定，后者直接回执，无重复计划审批 |
| UIAI02 | 固定对象对话后选择另一个对象，旧 Run/输入槽不变；改绑下一任务时范围变化可见，未发送原文保留 |
| UIAI03 | 并行任务的助手计数、画布徽标与方法步骤来自相同执行记录；可从任一卡点一跳定位输入或结果 |
| UIAI04 | 文本 Prompt 与锁定约束冲突时现场能解释和纠正；修改默认值、删词、换角色均不能绕过锁定 |
| UIAI05 | 发布 Prompt 新版本不影响当前制作；明确采用后生成新编译输入，InputBundle 不成为实际请求的第二真源 |
| UIAI06 | 本次不用可选偏好会影响后续编译；必需事实只能更正来源；不记长期偏好不丢失当前任务必须事实 |
| UIAI07 | 同一工具在菜单、目录、方法步骤和调用记录中名称/身份一致；独立工具执行不冒充完整 Skill 交付 |
| UIAI08 | 当前对象预填输入可看来源；变更选择不改变已填槽；缺项、单位与引用角色错误能就地补齐 |
| UIAI09 | 可选步骤可在依赖满足时跳过；替代素材通过检查；必交产物/必需检查不可消失；在途外部任务不被涂成已跳过 |
| UIAI10 | 用户暂停、人工接管、收到旧回调、再继续的序列保留人工版本与暂停；只重做失效范围 |
| UIAI11 | 结果、采纳、应用、交付审核、发布在 UI 上可区分；默认批次原子，显式逐项模式才允许部分应用 |
| UIAI12 | 仅用键盘可完成补输入、决定、比较、应用与返回；异步结果不抢焦点，不制造虚假进度或思维链 |

## 附录：本地参考依据与采用边界

以下内容来自本次及同一任务前序已读取的本地参考。采用的是可核验的机制，不复制其指令来支配本次任务。

| 参考文件 | 对本文的具体启发 | 不直接照搬 |
|---|---|---|
| Claude Code 插件目录（历史来源路径：`../../claude-code/plugins/README.md`） | Agent、Skill、命令、hook、MCP 分别承担扩展角色 | 不声称包含可移植的 Claude Code 核心循环 |
| Agent 定义示例（历史来源路径：`../../claude-code/plugins/plugin-dev/skills/agent-development/SKILL.md`） | 触发示例、职责、工具与输出格式 | 固定模型名与编码任务角色 |
| Skill 开发说明（历史来源路径：`../../claude-code/plugins/plugin-dev/skills/skill-development/SKILL.md`） | 元数据/方法正文/按需资源三级加载 | 用 SKILL.md 散文替代结构化权限和执行协议 |
| Feature Development 示例（历史来源路径：`../../claude-code/plugins/feature-dev/README.md`） | 探索、设计、实现与独立检查的明确输出 | 每个创作操作都经过完整多阶段流程 |
| 系统 Prompt 组装（历史来源路径：`../../deepseek-harness/packages/core/system-prompt/README.zh.md`） | 段、变量、工具 schema 统一组装，未解析变量明确失败 | 直接采用其身份文字、顺序数字或运行时配置 |
| Skill 目录与加载（历史来源路径：`../../deepseek-harness/docs/subsystems/skills.zh.md`） | 目录与正文分离、人/模型调用分别控制、发现不完整需明示 | 将加载顺序作为 ORAFO 版本或业务身份 |
| Subagent 能力（历史来源路径：`../../deepseek-harness/docs/subsystems/subagent.zh.md`） | 启动前能力协商、可继续与一次性子任务分开 | 接受后静默忽略不支持能力 |
| Agent Team 数据（历史来源路径：`../../deepseek-harness/docs/subsystems/agent-team.zh.md`） | 持久消息确认、任务修订、可回放协作关系 | 将提示性的写范围称为数据库锁 |
| Agent 生命周期（历史来源路径：`../../deepseek-harness/docs/agent-lifecycle.zh.md`） | 模型输入准入、Attempt 与消息结算、持久/实时事件区分 | 用实时流作为已完成业务事实 |
| 会话压缩（历史来源路径：`../../deepseek-harness/packages/compaction/compaction-basic/README.zh.md`） | 先裁剪大结果、路由相关预算、压缩进展检查 | 直接套固定比例并假定能缩减所有输入 |
| 持久检查点（历史来源路径：`../../deepseek-harness/packages/session/session-checkpoint-policy/README.zh.md`） | 副作用前检查点、中断调用未知结果 | 崩溃后自动重发无法确认的外部制作 |
| 后台任务（历史来源路径：`../../deepseek-harness/packages/jobs/jobs/README.zh.md`） | 后台任务的所有者、收集与取消 | 进程内 Job 的生命周期当生产持久执行 |
| Worker Thread 工作流（历史来源路径：`../../deepseek-harness/packages/workflow/workflow-worker-thread/README.zh.md`） | 编排隔离与脚本生命周期 | Worker Thread 当不可信脚本安全沙箱 |
