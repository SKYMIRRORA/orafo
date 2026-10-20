# 当前智能体底座与沙箱接入约束

2026-10-18，静态源码审计。本文为本轮沙箱与智能体设计提供现状和实施边界，仅新增设计文件；未修改业务、启动服务、执行测试、调用供应商或开放 Shell。代码行号来自本轮读取，并行会话仍会改动源码，实施时应按函数名再次定位。

## 1. 应复用的主干

当前项目已经有服务端智能体执行链，并非只有提示词和浏览器对话。重做沙箱应在以下链路增加受约束的执行能力。

```text
用户消息 / 领域制作请求
  → 持久意图与固定项目范围
  → Personal Turn 或 ProductionPlan / ProductionTask
  → Runtime Run + 输入 / 事件 / outbox
  → Temporal Creative / Production 工作流
  → 持久 Attempt + 请求 / PromptRender / 原供应商票据
  → 已登记候选 / 技术检查 / 领域命令回执
  → 用户采用与固定版本文件交付
```

Go 继续拥有授权、领域事实和执行准入，Temporal 继续拥有持久调度；沙箱进程只执行获准的一步并返回证据，不取得第二套长期任务状态。沙箱文件、模型答复、Run 成功、素材采用和成片交付必须分别判断。

| 已有底座 | 可核对源码 | 对本轮的约束 |
| --- | --- | --- |
| Run 状态、冻结 Scope、Budget、原身份 | `backend/internal/harness/types.go:13` 的 `State`、`:47` 的 `Scope`、`:66` 的 `Budget`、`:96` 的 `Run` | 沿用已有 Run，不把 sandbox session 再做成可独立批准制作的任务 |
| 创建与启动意图同事务 | `backend/internal/harness/repository.go:81` 的 `createRunTx`、`:116` 的 `insertRun` | sandbox admission 必须与所属 Run/效果身份相连，不能先启动进程后补记录 |
| 持久输入、暂停、继续、取消、转向 | `repository.go:281` 的 `AcceptInput`、`:400` 的 `ApplyInputs` | UI 和外部客户端提交持久控制输入，取消等待不替代业务取消 |
| outbox 运输已提交意图 | `backend/internal/harness/http.go:757` 的 `DispatchOnce` | 该函数运输 start/signal；不在这里新增自主规划、外部工具执行或第二调度器 |
| 确定性工作流与安全边界 | `backend/internal/workflows/creative.go:21` 的 `Creative`、`:136` 的 `controlActivityOptions` | 供应商 Activity 不自动重试，控制活动的排队不等于数据库执行失败；沙箱 Activity 重试语义必须按效果类型另定 |
| 原 Attempt、spool、原 ProviderJob 恢复 | `backend/internal/harness/activities.go:147` 的 `executeStep`、`:702` 的 `finalize`；`media_receipts.go:17` 的 `CheckpointProvider`、`:129` 的 `retrieveProvider` | unknown 时查询原操作，不因 worker、浏览器或沙箱重启换 ID 重发 |
| 派发前事务复核与预算预留 | `repository.go:521` 的 `PrepareAttempt`、`:877` 的 `Settle` | 复用范围、控制与修订保护；当前 Attempt 预算不是积分、供应商账单或完整父子预算托管 |
| 有界任务图 | `backend/internal/harness/production_types.go:160` 的 `ProductionSpec.Validate` | 当前 1–16 任务、并发 1–4、单任务预算与总预算求和、依赖检查是起点，不直接改成无限递归多 Agent |
| 任务代次、固定素材与结果归档 | `production_repository.go:58` 的 `productionChildRun`、`:179` 的 `createProductionTx`；`production_activities.go:67` 的 `ProductionReconcile`、`:242` 的 `ProductionFinish` | 复用 task/generation/child Run；沙箱返回结果继续走候选和对应领域采用 |

以上是源码存在性审计，不代替运行验证。本轮没有重新跑 Harness 或整仓测试；STATUS 中其他会话的长测试和既存服务应继续由其所有者管理。

## 2. 个人智能体已经实现到哪里

### 2.1 服务端持久对话和有界工具循环

`backend/internal/harness/personal_repository.go:95` 的 `CreatePersonalTurn` 在一个事务中检查 owner、锁定对话、核对消息幂等身份、拒绝同对话未结束请求，解析明确选择的项目/分支/目标，再创建真实文字 Run。它将普通 Run 的项目 scope 留空，通过 `PersonalAgentBindingV1` 保存本轮选择，避免无项目讨论被误解释为任意项目授权。

当前每轮最多 6 个模型步骤，每步输出上限 4,000 tokens，处理时限 900 秒。`activities.go:762` 限制一次模型回执最多 8 个工具调用；`:769` 将个人工具分派到 `executePersonalTool`，普通工具进入 `ExecuteReadTool`。这是真实后端循环，但其工具面是有意收窄的。

`backend/internal/harness/personal_runtime.go:13` 的 `personalToolDefinitions` 只登记五项。

| 工具 | 当前效果 | 本轮扩展前不能声称具备的能力 |
| --- | --- | --- |
| `project_list` | 最多读取 20 个当前工作室项目名 | 任意项目正文读取或跨项目自主操作 |
| `current_project_read` | 明确选中项目/分支的有界概览 | 全工程自动装入上下文 |
| `current_runs_read` | 读取当前项目/分支的普通运行状态 | 重试、恢复、采用或启动任务 |
| `personal_memory_search` | 查询 owner 私有、适用范围内的活跃偏好 | 自动记忆写入、项目事实更正或授权扩大 |
| `image_propose` | 当前请求明确要图时准备一张待审提案 | 直接生成、批量自主制作或自动采用 |

当前个人智能体的系统约束写在 `personal_runtime.go:33` 的 `compilePersonal`，明确排除任意 Shell、浏览器和未登记供应商调用。重做沙箱必须提供新的可信契约和准入路径，不能仅删除这段提示词中的限制。

### 2.2 审批和实际制作已分离

`backend/internal/harness/personal_proposals.go:34` 的 `proposePersonalImage` 持久化提案和预定 child Run 身份；`personal_http.go:131` 的 `personalProposalInput` 使用 message ID 与 expected revision 检查用户输入。确认时还复核父轮成功、未停止、图片服务配置、目标修订与 Brief 修订。

`personal_http.go:262` 创建单图 child Run，提案确认、输入回执和 `createRunTx` 在同一事务提交。child Scope 仅包含该目标，图片预算为一张，工具列表为空；`personal_http.go:281` 的 `checkPersonalChildDispatch` 在派发前再次检查原提案和配置。结果首先是候选，不能由答复中的“完成了”推导采用。

这套协议可作为沙箱计划审阅与执行绑定的参考，但单图审批不是通用工具委托。不能将它直接复制成“批准整个 Shell 会话”，再让会话无限产生后续效果。

### 2.3 私有记忆已从旧整文 JSON 拆出

最新实现与早期 05–08 文档的采样不同。

- `backend/internal/data/personal_agent_memory.go:14` 已定义 owner 私有 `PersonalProfile` 和 `PersonalMemory`，`:267`、`:312`、`:377`、`:394` 分别处理资料保存、创建、更正与遗忘。
- `personal_agent_memory.go:232` 已有 `PersonalAgentContextTx`，使用调用方事务/连接；`:105` 的 `LockPersonalAgentContextTx` 用于派发和历史来源检查与记忆更改互斥。
- `backend/internal/harness/personal_repository.go:245` 的 `preparePersonalAttempt` 在写入 Attempt 前锁定并读取当前个人材料，检查实际引用记忆的活跃状态与 revision，之后检查 Run 控制、计划与固定个人绑定。
- `personal_runtime.go:33` 在续聊中最多读 12 个已成功历史轮、限制历史字节；受撤回记忆影响的旧 assistant 答复不继续复用，用户自己的原问题可保留。它还在当前轮来源失效时阻断继续发送。
- `backend/internal/data/personal_agent.go:155` 的 `SavePersonalAgent` 已拒绝旧保存方式，旧 GET 只聚合新 profile/memory 与兼容资料。不能沿旧入口建立双写。

这些能力不等于统一的个人/项目/素材/Skill 跨域 ReadView、完整派生载荷清除、长期语义记忆或自动知识图谱。当前 owner 边界应保留，联合解析器负责有权限的读取、来源和失效，不建立第三份可写“全平台记忆”。

## 3. 普通工具、CLI/MCP、上下文的实际边界

### 3.1 外部 AI 能调用平台，不等于平台已能调用所有外部工具

`backend/internal/harness/tools.go:20` 的普通工具目录包含文本修订、故事大纲提案，以及 `context.resource.read`、`memory.search`、`skill.load`。`:38` 的 `ExecuteReadTool` 检查冻结 Scope，返回有界结构结果。`skill.load` 读取固定方法说明，不因加载说明获得执行权限。

`packages/cli/src/mcp.mjs:27` 的 `mcpTools` 提供五个通用入口，包括离线目录、操作 schema、JSON 读取、typed 操作调用和显式 raw 请求；`backend/internal/httpapi/mcp.go:17` 是 Go 入站 MCP。它们让 Codex、Claude 等客户端调用 ORAFO API。它们没有把个人智能体接到任意 Node、浏览器或出站 MCP server。

CLI 的 API operation 数量、入站 MCP 的工具数量和模型可见的创作能力数量不是同一个指标。不能把 API 目录大直接当成智能体能完成复杂任务的证据；也不应把管理账户、签发 token、删除项目的 raw 能力整包注入沙箱内的模型。

### 3.2 当前上下文已经有确定性压缩和原文分页

`backend/internal/harness/compiler.go:60` 的 `PromptRender` 已保存来源、个人来源、检索 pin、context fence 与 snapshot pin；`:144` 的 `Compile` 对超限必需上下文返回错误，不截断约束。

`backend/internal/harness/context_compaction.go:146` 的 `ProjectContext` 有 2 秒处理期限、80% 阈值、稳定 snapshot 身份、已持久快照复用和压缩次数上限。压缩检查 tool-call/reply 配对、原用户输入、来源 pin、字节和估算 token；`:231` 的 `applyContextSnapshot` 拒绝已删除载荷。长工具正文保留可分页原始资源，通过 `context.resource.read` 取回。这比把历史统一摘要后丢原文更适合创作事实审计。

当前 token 计量仍是估算；确定性抽取压缩不证明任意长任务的语义记忆完整。个人续聊的专用编译路径也不能未经接线就宣称继承普通多步文本的全部压缩能力。沙箱终端日志、网页正文和二进制输出不能无限塞进消息，应按资源回执分页并保留摘要/原件关系。

`backend/internal/harness/memory_retrieval.go:46` 的 `memoryRelevance` 当前采用必需条目、显式 predicate 与词法匹配；`:73` 的 `RetrieveMemories` 有固定范围、幂等身份、事务、检索记录与来源验证。它没有实现 06 设计中的完整多通道 RRF、语义召回和确定性多槽装箱。

## 4. 尚未具备的通用智能体能力

下表描述本轮读取范围内的架构缺口，不将代码搜索未命中当作已复现缺陷。

| 缺口 | 对用户的实际影响 | 设计应给出的明确接口 |
| --- | --- | --- |
| 统一 typed PlannerAction 与计划编译 | 个人助手能讨论/单图提案，不能可靠拆解“查资料→制作→检查→交付”跨工具任务 | 意图、目标、已固定能力版本、读写/外发集、预算、依赖、交付集合与修订基线 |
| 统一 Step/Effect 及受控沙箱执行 | 旧 Attempt 是一个 run-step 请求，不足以表达一步内多个模型纠错/并行工具/本地进程 | 新身份与旧 adapter；纯本地、网络读取、平台写入分别记录 |
| 运行环境与效果隔离 | “在沙箱里执行”不自动限制 ORAFO token、网络外发、文件越界或本机服务访问 | workspace manifest、只读输入、输出配额、命令/网络 broker、短期衰减凭据、资源期限 |
| durable sandbox command receipt | 进程返回前 worker 掉线时，无法仅凭新 session 判断命令是否执行 | 已提交 command identity、输入 digest、执行状态、stdout/stderr resource、输出 manifest、未知核对 |
| 跨上下文修订的有界重计划 | 用户改第三镜后，粗粒度重跑会丢独立成果或重复计费 | affected/retained 子图、原 unknown 保留、预算差额、原子 ReplanCommit |
| 独立的完成判定 | Run succeeded 或文件存在会掩盖内容漂移、不可播放或没入片 | 交付 contract、技术检查、创作 rubric、保留无法判断、可定位证据 |
| 通用外部 Connector / MCP 委托 | 外部工具描述、凭据续期或浏览器登录容易被误当执行授权 | 固定 catalog revision、可信 adapter、audience/egress、原票据与当前读取授权 |
| 完整的断点恢复 epoch 与旧 worker 迁移 | 关闭 Workflow、旧版本在途和新沙箱接管不能只靠重开运行 | 支持 fence 的版本矩阵、原 operation 核对、不可恢复时保留证据与显式后续任务 |

`workflows/creative.go` 在控制历史上限后设置 interrupted 并返回，`http.go:757` 的普通 signal 分支将 NotFound 视作已运输。05 中把关闭后继续列为静态恢复风险是合理的；本轮未复现，不能写成已确认故障，也不能因已修复控制活动排队就认定通用关闭恢复完成。

## 5. 与现有 05–12 设计的关系

05–08 文首明确是未实施协议，09–12 是制作蓝图/实施设计。当前已完成的真实 30 秒链、固定首帧和成片接线可以证明其特定路径；不能反向证明通用协议已全部落地。以当前代码和对应验收报告判断每一项。

| 既有设计 | 本轮必须继承 | 必须校正或继续实施 |
| --- | --- | --- |
| [05 执行协议](../2026-10-18-ai-native-platform/05-execution-protocol.md) | 单一任务主权、T0–T5 短事务、SendCommit、原票据、控制 barrier、锁偏序、预算不冒充积分 | 新 Step/Effect/SendGrant、execution epoch、父子预算托管仍为设计；个人 v1 整文 CAS 只是历史采样 |
| [06 上下文记忆](../2026-10-18-ai-native-platform/06-context-memory-protocol.md) | 事实/偏好/指令分权、来源 pin/range fence、删除失效、必需上下文不截断 | 最新个人 owner 存储与 `PersonalAgentContextTx` 已实现；跨域一致读取、RRF/装箱、通用派生来源清理仍待实施 |
| [07 能力/Skill 发布](../2026-10-18-ai-native-platform/07-capability-skill-release-protocol.md) | 能力与 API 多对多、服务端 validator、outbound broker、固定 catalog、可衰减委托 | 旧 CLI 数量和缺项描述已经漂移；ContractBundle、DelegationGrant、通用出站 Connector/脚本协议不能标成现有能力 |
| [08 规划与评测](../2026-10-18-ai-native-platform/08-agent-planning-evaluation.md) | 确定性命令→固定方法→单步生成→有界 Planner；G0–G4 保证与原子 ReplanCommit | 当前有角色与任务图，不等于已部署统一 Planner、通用多 Agent 或成对质量基线 |
| [09 制作蓝图](../2026-10-18-ai-native-platform/09-creation-delivery-blueprints.md) | 从同一《点灯》任务核对角色、场景、动作、声音和实际素材 | 本轮沙箱应服务真实素材处理、证据收集和交付，不能另造一个脱离创作链的演示终端 |
| [10 节点与端口](../2026-10-18-ai-native-platform/10-node-graph-and-authoring.md) | 节点是真实领域对象/使用位置的投影；保留故事板与工作流 | 现有节点 UI 不证明统一 typed port 引擎已实现，沙箱临时文件也不能直接成为已采用节点 |
| [11 工具编排](../2026-10-18-ai-native-platform/11-creative-tool-use-and-orchestration.md) | 工具输入、回执、真实发送与采用分离；媒体/文本 typed binding | 从现有 provider 与命令 adapter 扩展，避免新增平行平台 SDK 和新的生成后端 |
| [12 需求/实施](../2026-10-18-ai-native-platform/12-project-requirements-and-build-plan.md) | 用真实对象/请求/文件逐项结案；本轮授权范围内更新进度 | 旧 R1 停机边界已被后续具体授权推进，不能机械复述；本次仍仅交付可实施设计与有限模型，不据此开放 Shell 产品入口 |

新设计不是第九套并列架构。它应将上述协议具体化到沙箱命令、网络请求、平台调用和产物接管，并明确兼容 adapter、事务写集与故障 oracle。

## 6. 应带来的创作增益

优于通用智能体的可验证目标，是更少返工、更准的修改范围和更可靠的真实交付。当前没有与 Manus 同输入、同预算的对照实验，不能宣称综合能力已超过它。

| 用户任务 | 沙箱/智能体应承担的工作 | 必须留给可信平台的工作 | 可衡量增益 |
| --- | --- | --- | --- |
| 把一段资料做成 30 秒短剧 | 解析授权资料、建立证据清单、核对 6 镜约束、执行获准的派生处理、输出检查报告 | 创建领域计划、生成准入、候选归档/采用、时间线和固定版本渲染 | 人工补缺次数、漏项、真实完成时间、返工数量 |
| 只改第三镜节奏 | 读取固定使用位置和版本、提出局部方案、检查替换源长/时码、列出保持集合 | 可信 `clip.replaceTake` / 领域 patch、expected revisions、原导出保留 | 非目标对象/用量/字幕是否变化，是否只增加获准的一次制作 |
| 人物/场景连续性检查 | 按场景和剧情时点比较真实参考与候选，定位换型、道具/灯光状态与声线问题 | 项目事实裁决和用户决定，不自动改已采用作品 | 人工盲评定位精度、弃权比例、漏检与误报 |
| 已授权任务离页后继续 | 查原 ticket、完成技术检查、登记允许的候选和文件 | 当前权限、原身份恢复、来源撤销与预算 | 重连后重复 POST=0，独立成果保留，原产物可找回 |
| 交付 MP4/PNG/ZIP/SRT | 对获准输出做解码、时长、尺寸、音轨/字幕、哈希与 manifest 检查 | 正式 renderer、资产注册、固定版本导出 | 文件可打开、版本一致、无缺文件、无伪完成 |

图片像素、时间线精确范围和文件技术属性可以确定性检查。人物动机、视觉连续性和审美需要有证据的评审与人工盲评，不能让执行 Agent 的自评分成为唯一成功标准。

## 7. 建议的实施文件任务

本表是后续实施任务，不表示本轮已经创建对应模块。新增模块名以主设计最终定稿为准，先做一个纵向可恢复切片。

| 任务 | 建议接线位置 | 完成定义 |
| --- | --- | --- |
| S01 统一准入和效果身份 | 新 `backend/internal/harness/sandbox_types.go`、`sandbox_repository.go`、迁移；扩展现有 Run/事件投影 | sandbox session/command/effect 都关联原 Run；相同身份不同输入拒绝；未准入零进程/网络写入 |
| S02 可信本地执行适配 | 新 `backend/internal/sandbox/` driver/broker/manifest；worker 注册处；复用现有 Activity 分派 | driver 只接冻结 spec；输入只读、输出有界、进程与子进程可回收；平台凭据不进通用环境 |
| S03 原回执恢复与产物接管 | `harness/activities.go`、`media_receipts.go` 的模式；新增 sandbox receipt/asset adapter | worker 在接单前后崩溃均按原身份核对；partial/unknown 不新发；输出经哈希/解码后登记候选 |
| S04 typed 创作工具切片 | `harness/tools.go`、`personal_runtime.go`、`production_types.go` 与具体领域命令 adapter | 仅暴露本次任务允许能力；沙箱不能 raw 签发 token 或绕过 expected revision；固定工具版 |
| S05 上下文资源和来源 | `compiler.go`、`context_compaction.go`、`personal_repository.go`、现有 memory source/fence | 日志/网页正文按 bounded resource 读取；个人、项目和 Skill 源可核对；删除后新准入失败 |
| S06 有界计划与局部重计划 | 复用 `production_*`，新增纯 planner IR/compiler 与 replan transaction | 读写/外发集由可信 adapter 推导；任务和预算有上界；保留独立成果、隔离旧结果、原 unknown 不丢 |
| S07 UI 可继续任务 | 复用现有个人对话/制作任务/Run 投影；展示 sandbox command 和产物回执 | 用户能看到正在做什么、准确状态、原任务查询与局部纠正；不让终端日志取代真实作品结果 |
| S08 CLI/MCP 投影 | 现有 OpenAPI/CLI catalog/MCP schema 管线 | 查询/控制/结果指向同一效果身份；取消协议等待与业务停止分别呈现；客户端校验不替代 Go 准入 |

第一个真实切片宜采用“不调用付费模型、读取用户选中素材→沙箱生成技术 manifest/接触表→平台校验并保存报告候选”。通过后接入一个受控创作工具，再扩展浏览器和外部 Connector。先证明恢复与产物链，避免一开始就把全量 CLI 和任意 Shell 暴露给模型。

## 8. 可信验收门槛

1. **静态与有限模型**。验证身份基数、准入/取消/发送/回执/登记偏序，去掉关键保护时确实找到反例。有限模型不证明 Go、OS、网络和活性。
2. **真实隔离环境**。采用独立测试库、独立工作目录和明确 owner 的进程；只读用户原项目。测试进程实际尝试越界路径、符号链接、私网/重定向、子进程逃逸、超时/输出/磁盘配额，不能仅验证配置 JSON。
3. **崩溃矩阵**。覆盖 command intent 前后、发送许可前后、接单票据前后、文件发布前后、领域提交后但回执丢失。每个点都统计原操作、真实 dispatch、候选注册和命令结果，不能只断言最终绿色状态。
4. **取消与来源竞态**。暂停/取消/遗忘/版本变更分别与执行准入并发。先提交 barrier 的步骤不得获新发送许可；已承诺在途如实显示，未知费用不自动释放。来源旧结果不得自动采用。
5. **创作完整链**。固定同一 30 秒任务，真实核对对象、素材、首帧、配音、字幕、使用位置、渲染计划与文件；再只改第三镜，逐项验证非目标保护。模拟供应商只证明接线，技术色卡只证明渲染。
6. **比较试验**。内部消融固定模型；Manus 对照固定同任务、工具权限、费用上限和人工介入规则，披露可观察产品版本与内部路由不可控。与当前 ORAFO 和可实际获得的 Manus 版本做盲评，报告成功定义、人工操作/返工、完成时间、费用、断点恢复、范围违规和失败样本；未运行比较前只说设计目标。

本轮交付到设计与有限协议模型。真正产品开放的退出条件是上述切片的真实集成验收完成，而不是新增文档、工具数变多或模型能显示一段终端输出。
