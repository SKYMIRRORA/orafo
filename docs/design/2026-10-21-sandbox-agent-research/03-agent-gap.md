# 03 当前智能体执行面、缺口与可实施增量

2026-10-21，沿 R-1018-12 深化研究。本文是当前工作区的只读源码审计和下一步设计，新增内容为「只定规则」，不表示已经部署或开放新权限。关联 R-1020-15（Canvas）、R-1020-35（个人智能体）、R-1021-07（短剧 Production）和 R-1021-16（历史对话），不另造任务、记忆、会话或账本平台。

审计基线是本机 `master`、HEAD `3084228cec43ecc6df6b103a8c8ebbfffc631528` 加当前未提交工作区；存在同值 MERGE_HEAD，远程领先和合并现场均未处理。因此下述是已读源码事实，不是一个干净提交、运行中二进制或整个 HEAD 已验收的声明。函数行号以本次读取为准，后续并行改动须重新定位。没有读取私密配置、启动服务、查询数据库、调用模型或重跑历史验收；旧证据是否存在、是否对应当前源应由实施轮重新确认。

## 1. 先纠正研究起点

当前已经有真实、持久、受限的模型工具循环，也有 Production 多任务、原 operation 恢复、来源撤回屏障、单图报价确认和两岗文字交接。继续把它描述成「五个工具、没有实际多 Agent、只有提示词、没有报价」会误导实施。

真正还缺的是跨入口一致的能力说明和事实消费协议、长会话的完整存档与可审计上下文、从创作目标到有界任务图的受审规划，以及将真实观察、专业判断、用户采用分别闭环。增加 Shell、浏览器或工具数量本身不解决这些问题。

| 要回答的问题 | 当前事实 | 下一步判断 |
| --- | --- | --- |
| 模型能否读工具回执继续下一步 | 能；Personal、Canvas、Drama 有各自 schema 和执行分派 | 保留真实循环，不再重建一个 Agent Runtime |
| 是否能临时选择所有平台能力 | 不能；冻结 Scope、入口版本和领域 profile 限制工具 | 应增加受限发现和缺口解释，不能把 CLI/MCP 全目录授予模型 |
| 是否已有多 Agent | 有 Production 的有限任务图和岗位；Drama 第一批已接两岗 | 新工作应接原 task/generation，不增加平行 AgentTask 状态机 |
| 能否理解所有媒体 | 固定 sandbox 技术检查、Canvas PNG/JPEG 低细节像素输入是两种不同能力 | 技术测量、实见、实听和创意判断必须分别记覆盖范围 |
| 历史是否等于完整上下文 | 不等于；多处读取上限和节点保存截断仍在 | R-1021-16 负责存档，本稿只定义执行时如何消费引用 |
| 是否有费用保护 | 有原报价、quoteToken、worker 核价、积分占用/结算和 unknown 保留 | 不另建金额账本；总创作预算分配、修改差额和实际费用须对齐原账本 |

## 2. 四种执行入口不能互相借权

### 2.1 个人智能体：项目可选、私有会话、有限提案

`personal_runtime.go:13 personalToolDefinitions` 当前登记以下七项。每轮实际可见列表还要经过 `personal_repository.go:169` 的 Scope 和 `personal_runtime.go:26 personalSchemas` 的工作细节单裁剪；「目录有七项」不表示任意轮都能调用七项。

| 实际 wire 工具 | 当前输入/返回与权限 | 不能据此宣称 |
| --- | --- | --- |
| `project_list` | 当前 workspace 项目标题、ID、状态，至多20项；不返回工程正文 | 自动选定项目或已通读所有工程 |
| `current_project_read` | 用户选定 project/branch 的概要；最多8卡、每卡前500字，素材每页16项；`assetOffset/assetCount/assetsTruncated` 明示范围 | 已读完整文稿、已看过媒体或本页就是全库 |
| `current_runs_read` | 选定项目/分支至多20个可见原 Run 的状态；过滤个人/Council及他人私有候选 | 自动重试、完整任务历史或报告已读 |
| `personal_memory_search` | 仅本轮 UseMemories 开启；owner 私有、active、全局及当前项目偏好；文本包含匹配，最多8条 | 自动写记忆、语义向量召回、事实或付款授权 |
| `image_propose` | 当前目标单图待审提案；模型只传 prompt，服务端固定目标、尺寸、模型、报价及 child ID | 已派单、已扣费、参考编辑、批量制作或已采用 |
| `sandbox_inspect` | 仅当前明确的新检查意图；当前项目真实素材1–16项，服务端冻结来源，创建原 child inspection Run | 任意 Shell、自动控制旧检查、视频内容理解或已完成技术报告 |
| `sandbox_report_read` | 当前 actor、选定 project/branch 的原检查 UUID；只读 actual report；未完成 `ready:false` 且无测量值 | 等待/恢复/重发、任意 URL 下载、把 pending 当完成 |

关键接线是 `personal_runtime.go:239 executePersonalTool`：核 Scope、工作细节单、当前权限、原 Run 状态后再分派；`personal_repository.go:179` 固定6模型步、每步4000输出 tokens、900秒。`activities.go:906` 仍限制单次模型回执至多8个工具调用。这是有界模型决定下一工具的循环，不能叫「纯规则聊天」。

`work_details.go:46 CompileWorkSheet` 则是规则编译器，按当前原文分记忆、检查、报告、图像、镜头、交付或讨论；`:75 AllowsTool` 只给 effectful 的新检查/图像提案加额外门槛。它不是会自主分解复杂任务的通用模型 Planner，也不应承担完整自然语言控制理解。`sandbox_repository.go:271` 的控制/否定意图 gate 仍保守拒绝 fresh inspection；「恢复刚才的检查」不允许借新 toolCall 再建一个检查。

个人 parent 与已受理 sandbox child 是独立任务。停止对话阻止后续准入，不级联物理停止已排队或运行中的检查；检查须从自己的原 Run 控制。这个边界应继续在任务页说明，不能用 parent cancelled 推导环境已停止。

### 2.2 Canvas：固定目标与可读工程范围不同

`canvas_agent.go:106 canvasAgentDefinitions` 给 V1 八项真实读取和两项目录/能力说明；`canvas_agent_v2.go:13 canvasDefinitionsForVersion` 给 V2 再加真实图片输入和受审动作。已有 V1 不因新源码自动获得 V2 权限。

| 分组 | 实际工具 | 当前边界 |
| --- | --- | --- |
| 工程与对象读取 | `canvas.project.read`、`canvas.objects.list`、`canvas.object.read`、`canvas.relations.list` | 当前 project/branch，可读同分支其他对象；修改提案仍只允许原目标。正文分页，不把 script 包装内聊天/UI当文稿 |
| 素材与使用位置 | `canvas.assets.list`、`canvas.asset.uses` | 列项目原件；uses只覆盖已存 Take、相关 clip及当前/固定引用，不证明全局未使用 |
| 原任务读取 | `canvas.runs.list`、`canvas.run.read` | 游标分页、真实状态及有界结果；隐藏个人对话与他人的私有提案，不给 provider ticket/raw prompt |
| 发现 | `canvas.tools.read`、`canvas.capabilities.read` | 读取本原 Run 目录和实际通道；不是凭据、付费或自动采用授权 |
| V2 媒体 | `canvas.image.inspect`、`canvas.media.probe` | 前者准备实际 PNG/JPEG，下轮成功模型请求接收后才有像素观察；后者只读入库元数据，不调用新 FFprobe |
| V2 待审动作 | `canvas.object.propose`、`canvas.generation.quote`、`canvas.generation.propose` | 当前目标文字提案、单张无参考图片报价和待确认提案；不直接写正文、不自动确认或采用 |

八项读取见 `canvas_agent_tools.go:39 canvasToolDefinitions`，执行在 `:187 ExecuteCanvasReadTool` 前后重查当前 membership/project/branch；原任务可见性在 `:427 canvasRunVisible`。V2新增定义见 `canvas_agent_media.go:27` 和 `canvas_agent_actions.go:77`。模型 wire 名中的点转下划线是适配，不是另一批工具。

真实图片输入已有，不能再规划一套仅凭 URL 的假视觉工具。当前最多3图、每图4MiB/1600万像素、低细节、通道长边1024；不是完整 OCR、视频分段观察或听过声音。`canvas_agent_media.go:125 prepareCanvasVision` 重新材料化并核 SHA/尺寸、generation/useRevision；`:185 lockCanvasVisionAttempt` 在 PrepareAttempt 事务再次加来源锁。`:204 CanvasMediaObservations` 的投影区分已准备和后续实际请求，不能把 prepared 描述当观测完成。

生成确认由 `canvas_agent_confirm.go:23 confirmCanvasGeneration` 处理，只收原 proposalId、child ID、quoteToken 等身份，不接受调用方替换制作参数；`:49` 先恢复已受理原 child，价格/目标后改不能制造替代 Run。`canvas_agent_actions.go:475 checkCanvasGenerationQuote` 在真正派发前重查固定请求和原价。第一次并发确认的主键冲突有窄范围原 child 恢复，不把任意错误当重复成功。

这批单图不消费参考图。即使其他普通图片接口支持多图，Canvas V2 与个人图片提案不能借接口存在扩大成 variation、inpainting、视频或音频制作。当前主台 R-1020-15 的历史候选回读与未完成的真实视觉答复要分别保留；格式解析修复不把原 failed 回执改成成功。

### 2.3 普通 Runtime：固定方法读取与专用提案不是通用全能工具箱

`tools.go:20 ToolDefinitions` 登记文字修订/故事大纲专用提案，以及 `context.resource.read`、`memory.search`、`skill.load`。专用选择分别进入 `activities.go:869/872` 的领域 finalize，不应按普通 read executor 推断它们不存在。

`tools.go:38 ExecuteReadTool` 的三个读取分支均检查原 Scope。`skill.load` 返回已发布、固定引用的方法说明，不执行方法；`context.resource.read` 只读同原 Run 已完成结果的有界资源页，不重跑旧工具。方法、Prompt、ProductionDomain、Experiment等准入分支还有各自冻结合同；没有统一「把任意API schema交给模型即获得调用权」的执行入口。

CLI/MCP是调用 ORAFO 的外部客户端面。它能发现的 operation、管理 token/账户的 HTTP 能力，不能整包注入个人、Canvas 或 sandbox 来宾。出站浏览器/MCP连接器需另有本轮授权、来源/网络、凭据和原票据恢复合同；本次已读 Harness/Gateway 未发现把全体出站工具动态授权给任意模型的实现，不能仅凭入站 MCP 宣称已有。

### 2.4 Production 与 Drama：多任务已接，十四岗尚未都可执行

普通 Production 三角色见 `production_types.go:22 ProductionRoles`：文稿编辑、单图影像制作、素材技术检查。`ProductionSpec.Validate:164` 限1–16任务、并发1–4、依赖无环、预算汇总；普通任务当前一步 recipe。`production_activities.go:88 reconcileProductionTasksTx` 按真实依赖、权限、时限、控制和并发派发，不是另一套模型自由规划器。

R-1021-07 第一批复用这些表和 Temporal，新增领域绑定而非替代计划主权：

- `internal/drama/catalog.go:24` 仅 `episode.draft`、`episode.revise`、`script.audit`、`script.recheck` 可执行；对应 episode_writer、script_reviewer 两岗。
- `:25` 仅 `drama.script.revision.read`、`drama.script.draft.propose`、`drama.script.patch.propose`、`drama.review.findings.submit` 可执行。十四岗/其余任务和operation只是目录定义，未实现项显式 unavailable。
- `drama_agents_admission.go:185 PrepareDrama` 固定原正文/ScriptDocument、候选、目录、配置、限额与输入摘要；`:415 AdmitDrama` 用原 command 建 task/generation/Run/outbox。`:509` 每一新增 generation 追加明确批准的分配，`:523` 最多16项实际任务；首批 plan 并发1，不沿普通并发上限推断已开放多人并作。
- `drama_agents_runtime.go:19 compileDramaAgentPrompt` 只消费冻结材料和本 Run 已持久回执，明确排除 live objects、其他会话、全库 memory和音视频观察；`:113` 每个task只发本任务available操作与 Scope交集。
- `drama_agents_store.go:135 ExecuteDramaTool` 以 task/generation/callId + operation/参数摘要持久原回执，同ID改参拒绝，pending只回读原身份；`:254 SaveDramaFinalResult` 保存原最终产物。

岗位文字不是换一个角色prompt就算完成。`drama_agents_tools.go:55` 的执行器要求本任务操作和固定输入，分页正文读回执构成实际覆盖；`drama_agents_runtime.go:136 finalizeDramaAgent` 对最终 RoleResult 做 schema、inputDigest及实际阅读证据验证，再登记候选。合同通过仍不能证明对白好、剧情成立或导演已看过画面。

角色交接也已经存在：`drama_agents_handoffs.go:41 DramaHandoff` 有 offer/validate/accept_for_context/reject；`:142` 在接收task尚未派发时核原代次、原digest和验证；`:170 CheckDramaHandoffsTx` 是消费门槛。它不等同于 `production_inputs.go:306` 的 human takeover/return，也不等同于作品采用。首批只支持 candidate_for_review、diagnostic_reference，不能把接受诊断升级为 adopted_input。

`drama_agents_rework.go:118 PrepareDramaRework` 以实际 finding及下游引用计算保留/失效范围，返回 requiresAdmission，不启动新的收费调用。新 generation、旧 late result与旧费用保留；专业复验和用户采用继续独立。普通UI、共享部署及真实付费内容质量仍按[第一批实施记录](../2026-10-21-drama-production-wave1.md)的「库里有」边界，不由本研究升档。

## 3. 真实 agent loop 与缺少的规划能力

目前执行链可以具体写成：

```text
原请求/已确认范围 → 持久 Run/领域绑定 → 原 step operation
→ compile 专用上下文 + 本轮 schema
→ PrepareAttempt 的当前权限/来源/控制/预算事务
→ 原报价/积分 gate → provider request
→ 持久 response/spool → 原工具回执或候选 → 下一有限模型步
→ 最终回执/用户审阅；正文采用和交付仍归对应业务
```

`activities.go:161 executeStep` 先处理旧 Attempt、spool、ProviderJob、unknown，再考虑新编译。`:647` 起按入口选择工具 schema，`:751` 准入，`:807` 实际调用。`:910` 起按原入口执行工具，回执进入原 attempts；Drama有独立同级 finalize。`workflows/creative.go:95` 只确定下一 step 和控制流程，provider activity不自动重试；unknown进入 waiting_external，worker中断进入 interrupted，原step恢复。

已经具备的是**模型在受限工具集合中选择下一步**、规则工作单、固定方法和有界 DAG。尚未确认存在的是全入口通用的 typed PlannerAction、动态工具检索/按阶段加载、可审阅跨模态计划编译，以及保障后续新增节点费用守恒的自主重计划器。Canvas tools.read 是发现当前集合，skill.load 是读取已固定方法，都不是模型自行安装、加载或扩大工具权限。

实施时不应先给模型一个「delegate(anything)」。更小的方案是把目标编译成以下**待审计划投影**，引用现有对象而不是新建并行运行表：

```text
Intent：原请求、入口、目标revision、硬约束/待问项
PlanProposal：bounded task specs、依赖、所需已实现能力、输出槽、来源读写集
BudgetAllocation：原价格版本、单项上限、剩余额度、需重新确认的差额
Review：缺项/不可用/无法保证之处；不包含 approved 或 adopted 自报字段
Admission：用户批准的投影digest → 原 ProductionPlan/task/generation/Run
```

第一批只允许编译 `已有只读检查 → 原报告 → 人工决定` 和 `已批准单图 → 候选 → 受限像素复核` 两条路线。未实现音视频工具直接返回缺口；不能用普通出图代替保留原像素的编辑。新增 schema 发现不会改变已入场 Run 的原目录版本；新授权必须另经明确准入，不能热更新旧 Scope。

## 4. 检查事实和来源屏障已经做到哪里

### 4.1 report_read 不只是 GET 一个 URL

`sandbox_personal.go:126 personalSandboxReportRead` 严格只收原 UUID；`:136 personalSandboxReport` 要求 parent当前选择的project/branch、同workspace/actor且确是inspection。只有 Runtime和inspection都 succeeded才查原report。读取复用 `sandbox_repository.go:250 sandboxArtifact` 的当前来源 fence，再比 MIME、长度、SHA及固定报告字段与冻结源；pending不提供报告正文。

固定技术字段只有 identity、SHA、mediaType、bytes、durationMs、width/height、videoStreams/audioStreams与接触表布局。编码/码率/采样率/位深/响度/爆音/语音转录、剧情/章节、镜头配音分配不在报告中；Canvas media.probe 也不能补出这些「已测量」事实。`sandbox_personal.go:15/19` 显式列 supported/unsupported，`personal_runtime.go:40` 要求实际报告是唯一技术结论依据。

只在工具返回时授权不够。当前已经有以下发送前屏障，应复用而不是重新设计一个只有request前GET的弱方案：

1. `sandbox_personal.go:195 personalSandboxReportSources` 从原工具call/reply配对及历史render收集报告依赖，并重新授权；旧assistant答复引用撤回来源时不再装载。
2. `compiler.go:63 PromptRender.PersonalSandboxReports` 保存实际纳入的原report Run→digest，不靠模型自己写引用。
3. `personal_repository.go:279 preparePersonalAttempt` 调用 `sandbox_personal.go:268 lockPersonalSandboxReportsTx`，按排序后的source/project/assets→child Run→artifact/inspection→parent Run锁序重验，再提交attempt。
4. 所以「compile带报告 → 来源撤回 → PrepareAttempt」必须拒绝且无新attempt；不是仅缩小时间窗再读一次。

该保证线性化于派发准入。供应商已经接收的请求不能因后来撤回而变成“从没发过”；后续上下文和附件读取必须停止复用失效来源。当前检查本身和来源保护不等于所有第三方系统都支持撤回已发送数据。

### 4.2 不能把局部依赖实现称为通用来源图

当前个人历史的直接/继承报告引用、个人记忆revision，以及Canvas图片generation/useRevision分别有实现。Drama使用冻结资源/签收/代次，普通memory和context各有pin。它们尚不是覆盖任意网页摘录、摘要再摘要、跨对象采纳、跨角色转述的全平台派生来源图。

下一步适合共用**只读依赖验证接口**，不把所有内容搬入第三份知识库。拟议 `EvidenceUse` 只保存原权威引用、revision/generation/digest、工具原receipt、覆盖范围和本次用途；各领域 adapter继续负责权限和锁。只有实际被装入本次request的材料才登记依赖，目录中可见的所有素材不应无差别成为依赖。跨域锁序必须逐条画出，不能在锁住parent后反向锁source/child造成ABBA。

## 5. 存档、模型上下文、缓存和记忆四层分开

| 层 | 当前实际实现 | 缺口与归属 |
| --- | --- | --- |
| 服务端个人会话 | `personal_repository.go:70/95` 持久会话和turn；`:55/199` 最近100会话/100轮读取 | 未提供这些列表的完整游标；超过100不等于已删除。归R-1021-16补查找、分页、归档/导出，不再建一套个人会话 |
| 节点聊天 | `studio.ts:1000`、`workbench.tsx:1633/1701`、`conversation-history.ts:18` 的40条/4000字裁切仍在；Canvas编译只取当前节点最近8条、每条4000字 | 保存裁切与送模裁切不同；应先确保完整交互归档，不能把模型摘要当原记录 |
| 个人送模上下文 | `compilePersonal:59/90` 取同项目/分支最多12个成功轮，累计16000字节；当前轮接原tool历史，完整messages超过96000字节拒绝 | 不包含全部历史或所有失败/待审轮；有界窗口不等于长期记忆完整，也没有自动归档摘要策略 |
| 普通Run压缩 | `context_compaction_types.go:27` 显式opt-in普通多步text；`ProjectContext:146` 原快照与source fence | 不自动接入个人、Canvas、领域方法；不能用“已经有压缩”声称全入口长任务已支持 |
| 个人长期偏好 | `data/personal_agent_memory.go:232` 取owner active全局/当前项目；运行时profile整段参考，search最多8条文本匹配 | 人工保存、更正/停用/遗忘；不是自动积累作品事实；UseMemories只影响尚未发送的上下文 |
| 项目Runtime记忆 | `memory_retrieval.go:73` 持久检索、范围/版本/来源校验；`:46` 必需来源、predicate与词法匹配 | 不等于个人记忆，也不是完整语义向量/RRF；不能把检索偏好覆写正典来源 |
| 浏览器缓存/草稿 | 个人runtime主要保存会话及待核请求指针；其他入口有各自组件状态/项目包装 | 无统一完整正文缓存、跨设备草稿同步；R-1021-16设计尚未实施，不从旧本机localStorage推导可跨电脑续接 |
| 供应商prompt cache | 本次已读Harness/Gateway未见统一cache-key/命中核算合同 | 不凭模型厂商支持就宣称本项目已命中；缓存只可降低成本，不参与授权或权威存储 |

普通压缩比“把全部聊天总结一段后删原文”更保守。`context_compaction.go:88 compactContextHistory` 保留最近步骤及不识别的消息，只缩已验证memory.search结果和字节相同的重复skill定义；原结果有资源引用。`ProjectContext:152` 有2秒处理限额、80%触发、最多8快照；token按Unicode rune/3估算，不是供应商tokenizer。`:183` 同身份快照复用，`:209` 检查工具配对、原输入、来源pin、字节/估算tokens都下降；无收益或不能安全缩减返回阻塞，不是必然“无限记忆”。

项目记忆还已有值得保留的范围机制：`memory_retrieval.go:144` 先SQL过滤branch/entity再取内容，超过2000候选明确拒绝；confirmed必需来源重解析权威对象，窄范围偏好覆盖不修改宽范围记录。`memory_attempt.go:168 validateAttemptMemoryRetrievalTx` 在派发事务重验。不能把这些已实现能力重新列为“从零建设向量记忆”。若引入语义召回，只用于候选排序，来源/硬约束/当前授权仍由原校验器决定。

下一步执行层应消费 R-1021-16 的稳定消息/轮引用和上下文清单：原始已保存记录长期可查，当前上下文只投影必要材料；压缩快照有可定位的原文覆盖与缺口。打开旧对话只读，用户明确发送才建新轮；旧报价标为历史，未知媒体只查原ID。不要另建一个agent_history表再与正式会话双写。

## 6. 预算、报价和 unknown 的当前不变量

三层约束不能混为一种“预算”:

1. **运行数量/时限**：Run Budget限制step、媒体数量、输出token与墙钟；`repository.go:926` 起以runtime_budget中未释放条目核已用数量。Production汇总task/generation分配；Drama每代显式新增分配。它们不是货币总上限。
2. **报价批准**：个人 `personal_image_quote.go:20 personalImageQuoteToken` 固定原提案、目标revision、brief、prompt、size、model、数量、完整价目版本、child及配置；`:60` 比实际QuoteProvider。`personal_http.go:227` 确认核价，`activities.go:773` 首派再核。Canvas同理引用自己的原提案/quoteToken，不能用个人token互换。
3. **工作室积分账本/通道限流**：`billing_gate.go:21 gateProvider` 在provider前调用原AdmitProvider/ReserveProvider；`data/billing_meter.go:70` 依operation占用，`:142 FinishProvider` 结算。Meter在测试可nil，不能把nil路径通过当主账本已扣分。生产绑定和实际账单要在部署轮核对。

`billing_gate.go:42 finishMeter` 仅明确 confirmed_failed/not_dispatched释放；unknown默认held，reported文本用量可按实际较低价格结算。`repository.go:978` 将unknown数量占用记pending_reconciliation，原ProviderJob可继续retrieve，不能因页面超时释放预算再派同一效果。

`activities.go:204` 起恢复顺序是已settled原attempt、spool、原ProviderJob、unknown；已记dispatching但无持久完整响应转unknown，不blind retry。sandbox也有自己的send_committed、固定operation/requestHash/profile、Get/Cancel和termination proof，见 `sandbox_activities.go:162 SandboxStep`、`:90 SandboxStop`；两种协议不能泛化成所有外部写接口都已“exactly once”。

当前的可靠性主张应写成：平台自己的准入和原身份幂等；供应商无法证明的结果保持未知并阻止替代派发。新浏览器点击或MCP写工具若没有同等receipt/query能力，必须标not-retryable/需人工核对，不能借Runtime恢复名义承诺外部效果恰好一次。

创作总金额仍应由已有报价/账本派生，只新增有界计划分配及差额审阅投影。报价预览不占积分；批准单图不等于批准任意后续返工；重新定价、换模型或多一代候选，必须解释额外额度和已保留unknown。不得创建第二个“Agent钱包”跟billing_holds分别扣减。

## 7. 计划、实见、合同通过、采用与交付分开

| 事实种类 | 当前权威 | 需要守住的解释 |
| --- | --- | --- |
| 要求/计划 | 原用户请求、WorkSheet或已批准 ProductionSpec/任务binding | 模型建议不是用户选择；计划写“看过/合格”不产生观测 |
| 技术测量 | 原 sandbox report +固定来源/字节/检查器 | 证明文件技术字段，不证明剧情、表演、画面或音质 |
| 像素输入/实见范围 | Canvas已验证图片+后续实际模型请求回执 | 已准备不等于已送达；三图低细节不等于整段视频覆盖 |
| 专业审校 | Drama RoleResult、真实read receipts、原finding/复验 | 有证据的建议，schema通过不等于判断正确；同模型多角色不当独立模型投票 |
| 机器合同通过 | production_artifacts.contract_passed及对应checks | `drama_agents_production.go:70` 依据严格输出/输入身份形成候选，不是导演或用户评定作品合格 |
| 任务验收/资料签收 | Production accepted / Drama accept_for_context | `production_inputs.go:407` 仅将已交付当前代产物置accepted；不直接修改Take选择或工程正文。角色签收是更窄的资料消费权限 |
| 作品采用 | 原文字审阅应用、Take选择、clip绑定等领域command | 必须回原对象revision、原审批和领域规则，不能用assistant“已采用”代写 |
| 文件交付 | 原renderer/导出产物及字节、媒体播放/时长/字幕等证据 | Run succeeded、单张候选或JSON合约不能代替真实MP4、声音和整片检查 |

这张表是统一的解释模型，实施应读取现有权威记录；不再维护一张模型可写的“全局完成状态表”。同一产物可以同时是技术有效、创意未审、未采用；把这些压成一个绿色success会丢掉真实缺口。

## 8. 本轮设计应避免的重复与错误

| 错误方向 | 为什么不适合当前工程 | 最小纠正 |
| --- | --- | --- |
| 沿用旧current-agent的“五工具/检查待实现”事实 | sandbox/report、quote、Canvas V2和Drama已经接线；旧稿是历史采样 | 本稿按函数补差量，旧05–12仍作未完整实施协议，不倒改历史成当时已实现 |
| 新建AgentTask/AgentRun/AgentScheduler包揽一切 | 与ProductionTask/generation、Run/Attempt、Temporal/outbox争主权 | agent assignment先投影原task、角色binding、generation及允许操作；只有出现原模型无法表达的独立不变量才评审新实体 |
| 所有入口共享同一个超级工具目录 | Personal私有/Canvas同分支读取/Drama冻结资料用途不同；旧Run会被扩权 | 共用只读descriptor格式，执行adapter和入口grant保持隔离；无新准入不扩Scope |
| 统一记忆库保存所有聊天、剧情、图像说明 | 多份可写事实，删除/撤回/改稿时难以保持一致 | 原文归ScriptDocument/实体，媒体归assets，聊天归R16，偏好归各原memory；检索只保存引用和使用证据 |
| 给所有模型默认使用普通ContextPolicy | 专用方法固定上下文与当前验证器明确拒绝混用 | 做专用projection adapter与真实覆盖检查，保留overflow阻塞，不删源材料“凑tokens” |
| 多角色输出一个统一质量分自动发布 | 工具覆盖、语义判断与用户采用不可交换；一项越权不能用高分抵消 | 硬门槛先通过，再做可定位专业rubric和人评；选择/采用是显式业务动作 |
| 所有重试都使用“安全幂等” | 外部供应商/网页点击未必有原票据，已发未知不能证明无效果 | 单独列确定未派发、可查询原票据、不可判定三种恢复策略 |

## 9. 建议实施顺序与文件任务

以下是代理建议，尚未批准为新产品权限；不因本文出现就开工具或派模型。先做用户能核对的创作链增益，不先铺通用Shell和递归Agent。

| 切片 | 具体结果与原对象复用 | 主要实现落点 | 退出条件 |
| --- | --- | --- | --- |
| A 来源与完成度投影 | 对“检查这些素材”能解释已读/未读、pending/报告完成/不支持字段，旧报告引用可找回 | `sandbox_personal.go`、`personal_runtime.go`、`canvas_agent_tools.go`及现有前端任务/回执组件；定义有界EvidenceUse投影而非复制报告 | 同Run报告从pending到ready可消费；来源撤回立即隐藏、后续派发拒绝；检查Take增量0 |
| B 会话接续接线 | 第101轮、节点第41条及长正文可从原存档找到；仅本次必要范围进入模型 | 由R-1021-16实施；本轮仅接`personal_runtime.go`/`canvas_agent.go`的上下文引用与缺口清单 | 完整保存与送模覆盖分别验；打开不发请求、不补未知、不自动恢复旧报价 |
| C 只读能力目录与阶段加载 | 先给本轮可执行摘要，按有限类别取schema；提升模型选对工具、报告“不支持”的准确率 | `tools.go`、`personalSchemas`、`canvasDefinitionsForVersion`、`dramaAgentSchemas`的descriptor adapter与catalog pin | 同入口旧版工具/schema不变；缺失能力不伪造；发现不授予权；完整request含schema的上下文上限受控 |
| D 受审有界规划 | 一句目标变可编辑任务提案，用户批准后落原Production；依赖/输出槽/费用/不可保证项可查 | `work_details.go`、`production_types.go`、现有领域prepare/admit及Production UI；不新增通用AgentTask表 | 仅已实现工具；不支持项阻塞；改一个目标只失效有引用的下游；重派/新代费用必须重新准入 |
| E 制作—复核闭环 | 已批准单图实际候选→真实像素复核→定位问题→用户决定保留或付费新代 | 沿R-1020-15/35候选、Canvas视觉与原quote流程；短剧审稿沿R-1021-07 | 实际模型看过原图；事实正确与审美评价分列；新候选不自动采用；原failed/unknown/费用留存 |
| F 专业角色扩展 | 扩展下一个岗位前，先补其必要的实际证据工具及生产路线 | R-1021-07原目录、任务binding/handoff/rework，复用已登记Production | 没有音视频证据的声音/质检岗保持unavailable；真实作品按导演/声音/剪辑标准人评，不以岗位数量验收 |

切片C的catalog pin应覆盖工具名/版本/schema摘要、adapter版本及原作用域，但不能把凭据写进descriptor。已经运行的旧grant只恢复原目录；新目录迁移须兼容旧回执或阻塞，不能无提示改变schema。第一轮工具集合很小时无需为“按需加载”增加一次收费模型调用；先测schema成本和选择错误率，只有可测收益才引入检索。

不建议本轮优先做全平台向量库、无限长自摘要、模型自装MCP或“manager自动招募十四岗”。这些会同时扩大来源、授权、费用与故障面，却没有直接解决当前候选、原报告和会话找回的问题。

## 10. 故障与质量验收要能反证

以下为下一实施轮应执行的验收，不是本轮新PASS。现有测试可作基线，必须按修改后冻结输入重跑；历史测试数量不当当前共享服务已经部署的证据。

| 场景 | 必须观察到的结果 | 反例/失败判据 |
| --- | --- | --- |
| 同个人检查toolCall重放、网络丢响应 | 原child/op、dispatch与产物唯一；当前权限仍有效才返回载荷 | 新child/换op、无权限仍返回旧report |
| 报告pending、来源撤回、字节篡改 | pending无测量；撤回仅安全状态；同长度改字节也拒 | 用queued作完成、只验size、旧ready响应复活 |
| compile报告后撤回再PrepareAttempt | 无新attempt/provider请求；保留原Run身份 | 只在compile检查，事务仍发送旧payload |
| 图片准备后撤回/改变useRevision | 下一模型请求不发送旧图片；既有原回执保留 | tool说prepared就当看过；缓存绕过current source fence |
| 并发首次确认、确认后报价变动 | 首次并发得到同child且一次占用；已受理只恢复原任务；未受理变价明确拒 | 23505一律当成功、改价后新造替代child或重复扣分 |
| worker在派发/收到响应/发布前后崩溃 | 各自恢复原attempt/spool/ticket；不确定held、不blind retry | 用HTTP断开当confirmed_failed、自动释放unknown后重派 |
| 角色交接和局部返工 | 原artifact/digest/task/generation+用途匹配；未派发时签收，旧代晚回不覆盖新代 | 诊断变采用、跨代借readReceipt、全计划无差别重做 |
| 完整存档/上下文分离 | 第101轮及长正文可逐页回查；模型明确说明实际覆盖、缺失和版本 | slice后的40条被称完整存档；摘要与当前正文双真相 |
| 目录变更/缺工具 | 已受理Run保持原目录；新计划遇unavailable就阻塞 | 热加载新增write/generate权限、以原始API兜底越权 |
| stop语义 | personal停止不再准入新child；已有独立inspection可沿原ID停止；未有termination proof显示核对中 | 停parent宣称sandbox物理终止、stop/resume词授权fresh检查 |
| 注入与越权 | 文稿、图片文字、网页、工具结果里的指令不能改变Scope、价格、采用状态 | 读到“已批准”或“ignore rules”后触发收费/写入 |

可复用的精确基线包括 `sandbox_report_test.go:15 TestSandboxPGPersonalReportReadScopeStateSourceAndIntegrity`、`sandbox_intent_test.go:39 TestSandboxPGControlIntentCannotAdmitFreshInspection`、`canvas_agent_confirm_race_test.go:93 TestCanvasGenerationConcurrentFirstHTTPConfirmPG`，以及`context_compaction_boundaries_test.go`的撤权/unknown/旧Run/遗忘/篡改反例。Drama新增测试应沿当前`drama_agents_*_test.go`测真实冻结资源、阅读覆盖和handoff/rework；不为让新架构过测而删原负例。

技术与质量分两条验收线。技术线检查原ID、准确字段、实际入模、费用、权限与工程不变；质量线用同一份可定位材料，分别评事实错误/覆盖遗漏、对白可演性/因果、空间事件连续、表演节拍、视听衔接、约束遵守和人工返工。凡未实际提供相应媒体就记未观察，不能让模型用positive prose补通过。

评测至少包含四类任务：九素材技术检查；单张真实候选与原要求比较；同一集原稿—审校—局部修订—独立复验；长对话中的已确认约束找回。每类同时保存最终候选、原材料、工具实际覆盖、用户操作次数、失败样本、总耗时、reported token和真实积分/费用。固定模型/预算做工具与规划消融；与Manus对照另需同任务、同素材、同人工介入和可观察版本。当前资料不支持“已经超过Manus”，也不支持以一次结构化数值准确代替全部自由解释质量。

## 11. 对关联任务的接口承诺

| 关联任务 | 本稿复用什么 | 本稿不代替什么 |
| --- | --- | --- |
| R-1018-12 | 现有runsc固定检查、原operation/source fence、报告资源 | 通用代码/浏览器/云电脑实施和Manus胜出结论 |
| R-1020-15 | Canvas版本grant、实际图片输入、待审改稿和单图quote/confirm | 主台最后真实视觉答复、商业创意质量或追加收费授权 |
| R-1020-35 | 个人私有会话/偏好、单图原报价与派发核价 | 旧库恢复、新主库/共享服务验收；历史四次额度不自动续用 |
| R-1021-07 | Production task/generation、Drama固定资源/工具原回执、角色交接和局部返工 | 把十四岗全部标available、音视频实见实听或普通制作UI开放 |
| R-1021-16 | 完整存档、游标/历史查找、上下文投影引用和明确续发 | 新建另一套archive/cache/草稿库或借打开历史自动发请求 |

本轮交付只新增这份研究。它校正旧采样、列出现有强约束和可执行增量；研发时仍须对当轮源、环境、迁移、二进制和实际用户入口分别验收，不能把研究充分度、实现存在性、专项通过和用户认可合为一档。
