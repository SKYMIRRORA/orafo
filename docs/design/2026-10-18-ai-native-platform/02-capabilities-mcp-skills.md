# 能力目录、双向 MCP、CLI 与 Skill 详细设计

> 第一轮架构草案。本文 551 操作、3 工具等是旧基线；v2采样CLI 0.2为560操作、5个stdio工具，不覆盖之后的并行变更。类型校验、协议兼容和发布以 [07 详细协议](07-capability-skill-release-protocol.md)为准；当前入口为 [v3](00-overview.md)，真实创作工具接线见11。

日期为 2026-10-18。本文件是下一代架构设计与源码审计结果，新增契约、接口、数据表与界面均未在本轮实现。现有 Go 后端、领域命令、Temporal、生成候选与明确采用路径继续作为基础。

本文件不改变 R1–R6 顺序，不开放被冻结的产品入口。图文 renderer 配置、缺少首帧绑定的 adaptive 视频请求、自行编译成片渲染计划三条停机边界继续有效。接口存在、包可验证、内部适配器已编写、普通页面可交付，是四种不同事实。

Q5 继续本机单人。完整作者工作台、通用第三方安装与双向外部生态归入 R6；近期只完善既有 CLI/MCP、类型契约与运行保护。本文件提到远程连接和工作区来源，是长期契约的预留，不能转成近期云部署或多租户建设。

## 1. 源码结论与目标

当前工程已经具备一批相当扎实的底座，重点应放在跨入口统一与能力兑现。

| 审计对象 | 已具备的真实实现 | 需要补足的部分 | 关键源码 |
|---|---|---|---|
| CLI / Node SDK | 全量离线 API 发现、共享 HTTP 客户端、文字/图/视频/语音便捷命令、等待/输入/取消、上传下载、明确采用 | 551 个操作中 41 项 runtime 补项没有完整 schema；所有 API 被收录不等于都适合模型自主调用 | `packages/cli/README.md:29`、`packages/cli/src/catalog.mjs:58`、`packages/cli/src/workflows.mjs:15` |
| stdio MCP | 3 个工具，发现操作、读取 schema、执行 HTTP；stdout 仅逐行 JSON-RPC；错误与结果脱敏 | 通用请求工具缺少每项操作独立的输入/输出/副作用契约；取消通知当前被忽略，不等于业务任务已取消 | `packages/cli/src/mcp.mjs:10`、`:54`、`:105` |
| Go HTTP MCP | 身份、项目列表/快照/创建、领域命令，另有 6 类恢复/引用读取工具；严格参数解码；写入共用领域权限/版本/幂等 | 与 stdio MCP 的工具目录不同；尚无统一的工具注册投影；当前是 stateless JSON-RPC POST，不能宣称已交付完整远程连接生命周期 | `backend/internal/httpapi/mcp.go:17`、`:82`、`backend/internal/httpapi/mcp_read_schema.go:28` |
| Harness 工具 | `ToolDefinition` 有名字、版本、effectClass、参数、结果契约；Scope 逐工具允许；大结果上限与分页资源读取 | `ResultContract` 还是字符串；工具目录、网关 Capability、API 操作目录分别维护；工具作用域、读写集合、输出类型需成为可执行契约 | `backend/internal/harness/tools.go:11`、`:20`、`:38`、`backend/internal/harness/types.go:47` |
| 供应商能力 | 公开实际适配器支持的参数、可用性、验证状态、幂等/取消属性 | 缺少面向作品动作的统一身份，以及跨供应商语义和保留保证映射 | `backend/internal/gateway/gateway.go:22` |
| Skill 安装与派发 | sourceNamespace、明确版本、SkillHash、依赖 lock、previewDigest、commandId、expectedRevision；新派发重验启用、当前权限、配置一致性 | 通用依赖图、包来源治理、版本兼容与目录投影；跨项目/工作区使用和第三方分发应逐步扩展 | `backend/internal/harness/method_install_types.go:8`、`:33`、`:69`、`backend/internal/harness/method_install_runtime.go:40`、`:158` |
| SkillInvocation | 声明式 stages/targets/results、输入 digest、plan digest、固定来源、真实产物引用；复用 ProductionPlan | 长期规格中的 PortSpec/InputBundle、完整作者体验与统一 Registry 尚未全部接到当前普通路径 | `backend/internal/harness/skill_invocation_types.go:7`、`:47`、`:77`、`:99`、`skill_invocation_compile.go:239` |
| Skill 资源包 | 内置短片等有清单、固定 SHA 信任锚、资源逐项 bytes/SHA、禁止 symlink 与未列出资源、严格 JSON/YAML、schema 与阶段校验 | 校验器较多依赖特定方法与版本常量；还需通用包模型、作者发布流水线、来源级信任和撤销投影 | `backend/skills/package.go:108`、`:115`、`:133`、`:154`、`backend/skills/story_short_v025.go:11` |
| Skill 作者 API | 可保存草稿或经确定性检查的发布版；内置 namespace 保留；状态可 deprecated/revoked；发布标明 live unverified | 实验记录、真实验证、兼容策略、渠道发布与回滚默认版本等尚需产品化 | `backend/internal/harness/authoring.go:243`、`:253`、`:257`、`:282` |
| 普通页面 Skill | `web/lib/studio.ts` 静态方法卡、详情、收藏、预设 Prompt；使用时创建项目 | 这条路径没有固定 skillRef、安装 lock 或 SkillInvocation。不能在历史中显示为已执行后台发布方法 | `web/lib/studio.ts:31`、`:60`、`web/app/page.tsx:221`、`web/components/skill-detail.tsx:41` |

顶级平台的判断标准为，同一个作品动作在画布、助手、CLI、SDK、MCP 与方法步骤中具有同一身份、同一输入输出语义、同一授权与成本边界、同一真实回执。提供方模型和连接方式可以改变，这些业务事实不能随入口改变。

## 2. 能力体系的四层分工

| 层 | 唯一责任 | 示例 | 禁止承担的责任 |
|---|---|---|---|
| Domain Command / Query | 作品状态、版本、约束与真实回执 | `take.select`、`clip.replaceTake`、项目快照 | 由自然语言推断用户目标 |
| CapabilityDefinition / ToolContract | 前者拥有作品动作语义与准入规则，后者提供跨入口的类型化投影 | 生成图片候选、读取素材引用、采用候选 | 自己维护第二套作品或账本 |
| Provider Adapter / Provider Capability | 某渠道实际支持的控制、限制、幂等/状态/取消能力 | 单图、固定首帧、透明背景、转录 | 授予用户权限、决定采用 |
| Skill / Workflow | 组织工具、Prompt、检查和必要决定的专业方法 | 故事短片、采访转节目草稿 | 通过说明正文绕过工具准入 |

API Operation 是 HTTP 寻址与线协议，Registry 保存其到 Domain/Tool 的映射；它不是第五种业务动作。一个 Tool 可调用多个已有 Query/Command，一项 API 也可以只用于管理或调试，不进入模型目录。

引入 `ToolRegistry` 的逻辑接口，先由当前 Go 模块实现，不建立独立微服务。注册表的静态部分来自类型与适配器声明，动态视图来自当前角色、安装、项目选择、可用渠道、冻结版本与发布阶段。

统一术语为 `CapabilityDefinition → ToolContract → ExecutionSpec`。CapabilityDefinition 是业务语义与准入的真源；ToolContract 是 UI/HTTP/CLI/MCP 所需的类型投影；ExecutionSpec 是一次已准入执行冻结的能力版本、输入、范围、模型路由、预算和恢复身份。模型按任务所需能力、质量与保留条件路由，提供方身份不能替代这些要求。Registry 仅组织与投影，不另建执行入口。

关键投影为 `CatalogEntry`，至少给出 `id`、`version`、`displayName`、`aliases`、`kind`、`inputSummary`、`outputSummary`、`requires`、`availability`、`verification`、`effect`、`entrypoints`。可用性需要区分未选择输入、当前无权限、渠道未配置、产品阶段未开放和已撤销。缺少能力不提供虚假可点入口。

## 3. Typed Tool Contract

下面是拟议字段清单。它扩展现有 `ToolDefinition`，不是要求重写所有领域类型。

| 字段组 | 必需内容 | 运行时用途 |
|---|---|---|
| 身份 | namespace/id、语义版本、contractDigest、规范名称、别名、负责人 | 固定含义，避免同名冲突与说明热更新改变在途调用 |
| 类型 | inputSchemaRef、outputSchemaRef、ArtifactRef/Binding/PortSpec 引用、schema dialect | 服务端完整校验，CLI 与 MCP 生成相同 schema |
| 适用条件 | 允许对象类型、模态、必须引用角色、能力要求、保留保证 | 在生成前拒绝无首帧、无声线、错误格式与不支持控制 |
| 作用域 | 服务端 `deriveReadSet/deriveWriteSet/deriveEgressSet` | 由实际参数计算范围，模型不能提交一个假称更窄的集合 |
| 效果 | 本地读取、候选生成、草稿修改、作品应用、删除、外部发送/公开；可撤回性说明 | 决定版本、授权、预算、租约与确认要求 |
| 成本 | 数量/时长/token/实际货币或积分的估算来源、硬上限、未知费用规则 | 接已有 Budget，再接预算账本；用量不能冒充积分 |
| 执行 | sync/async、超时、取消语义、并发类别、rate limit、供应商 capability 快照 | Temporal 执行与队列调度 |
| 恢复 | 幂等域、effect identity、状态读取、允许重试条件、未知结果恢复入口 | 断线后查询原操作，不换 ID 或供应商重复制作 |
| 检查 | preservationChecks、artifactContract、业务后置条件 | 文件实际可解码，候选登记成功，实际写入范围符合承诺 |
| 展示 | preview renderer、主要输入来源、输出位置、成本摘要、结果卡模板 | UI 展示真实效果，不把工具描述当作完成证明 |

`effectClass` 不宜压成单一危险等级。读取私有原文后发送外部模型是有数据外发效果的动作，即便没有作品写入；生成候选有费用，采用候选有作品写入；删除和公开发送各有独立语义。准入使用效果向量与实际对象范围。

一次调用将 `invocationId/toolId/toolVersion/contractDigest/runId/stepId/effectId/frozenScopeRef/inputBundleRef/argumentsDigest/expectedRevisions/budgetAllocationRef` 固定到同一 `ExecutionSpec`。它复用已有 Run/Attempt/Admission 的冻结事实，不建立新的任务状态机。`effectId` 由可信执行器为一个逻辑副作用分配，不能把模型 toolCallId 当作幂等保证。HTTP/MCP 重传、Temporal Activity 重试、模型再次提出同一建议都要经过同一个 admission/receipt 查询。

结果沿用既有深设计的带标签联合。已接受异步任务返回 `accepted` 和原 Run/Job 句柄；`completed` 才附已提交结果与检查；`requires_input`、`requires_decision`、`denied`、`failed`、`unknown_outcome` 各有明确字段。未知结果必须包含原操作身份、最后观测与对账入口，缺查询能力时保留未知，不能推导为未执行。

工具调用的顺序固定为，完整参数解码、固定契约、解析输入、当前授权/撤销复核、范围与版本检查、预算预留、保存副作用意图、派发、保存回执、接管并验证产物、按真实用量结算。恢复首先查询既存意图与回执；写库失败不能继续产生新的外部副作用。

## 4. 工具发现与上下文加载

保留 CLI 的全量离线目录，增加面向任务的动态能力目录。全量 API 是精确的开发接口资产；助手默认只看当前任务能用的工具。

发现采用以下过程。

1. 初始只注入少量基础工具和当前目标范围，例如读取选择、检索可用动作、查询原任务。
2. 搜索按目标、输入类型、输出类型、作品范围、效果、能力要求过滤，再做文本/语义排序。必须先执行权限和阶段过滤。
3. 返回有上限的简卡与分页 cursor，明确 `total/hasMore/catalogRevision`；用户或模型可以继续查，不把前 N 项当作完整目录。
4. 选中工具后加载精确版本 schema、必需输入、示例、外发与恢复规则；选中 Skill 后才加载对应方法正文。
5. Run 的一个 Step 固定所选契约和已授权工具集；目录更新只影响下一次编译。工具撤销或权限收回仍在每次派发时生效。

拟议控制接口为 `catalog.search`、`catalog.describe`、`tool.invoke`、`operation.inspect`，它们是稳定投影名称，不要求在现有 MCP 中一次性增加四个平行执行器。对常见动作可投影为带精确 schema 的原生工具；长尾由“先查精确契约，再调用”的路径处理。所有调用最终走同一个 admission 服务。

前端菜单、快捷搜索、参数页、小拍卡片、Skill 输入槽与 SDK 文档从 Registry 投影。产品名称使用“生成配音”“裁剪画面”等作品动词，提供方型号出现在能力详情。禁止再为每个入口手写独立的能力可用判断。

## 5. 双向 MCP

### 5.1 入站，外部 AI 使用 ORAFO

入站 MCP 让 Claude、Codex 和其他客户端使用平台。身份来自平台受控凭据，所有业务权限、项目范围、候选/采用语义和费用仍由 Go 服务决定。

现有 stdio 与 HTTP MCP 均保留。先统一它们引用的 Registry 与回执，继续共用现有 SDK HTTP 客户端；不为了两种传输建立两套领域执行器。stdio 适用于本机受信任调用；远程 HTTP 在实际需要连接其他设备或团队时补足协议生命周期、授权发现、会话/资源限制和 conformance，不因有一个 `/mcp` POST 就宣布远程托管完成。

当前代码固定 `2025-11-25`。协议升级需要协商、固定版本与兼容矩阵，逐项核验 stdio/HTTP、初始化、工具分页与稳定排序、取消、输出 schema、资源、授权；不能把官方 latest 直接替换成配置字符串。主设计研究时官方 latest 指向 `2026-07-28`，其中 [Tools 规范](https://modelcontextprotocol.io/specification/2026-07-28/server/tools)说明 input/output schema、结构化内容与授权过滤，[Authorization 规范](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization)用于未来远程传输设计。本轮未执行这些版本的兼容或合规测试。

三种暴露 profile 应明确分开。

| Profile | 默认目录 | 执行能力 | 使用场景 |
|---|---|---|---|
| inspect | 授权范围内的读取/发现/原任务查询 | 无创作写入 | 研究、查看进度、核验交付 |
| create | 经类型化的创作工具和明确领域动作 | 受项目/分支/效果/数量与预算限制 | 日常外部 Agent 协作 |
| developer | 全量 API 发现与通用请求 | 按凭据已有权限执行 | 调试、自动化开发与兼容长尾 |

profile 是服务端能力约束，不能只在工具描述中提醒。现有 `orafo_request` 保留为 developer 兼容工具；新增 create profile 后不把未文档化写入自动注册成可自主执行工具。对 undocumented 仍可查询其存在与来源，正式模型调用必须先补齐类型与效果契约。

当前 access token 的 read/write 粗粒度权限逐步补充项目/分支、允许工具或效果、外发目的地、期限与预算委托。存量凭据继续按原权限解释，不自动升级委托。不要让外部工具收到 Cookie/CSRF 或供应商密钥；二进制数据仍走经过当前鉴权的上传/下载路线，MCP 返回 ArtifactRef 和传输说明。

MCP 的 readOnlyHint/destructiveHint/idempotentHint 仅用于客户端理解，不是平台授权依据。`notifications/cancelled` 只取消协议等待时，不能冒充业务取消；明确取消原 Run 应通过现有带 messageId/planRevision 的业务接口，并显示取消请求是否已接受、供应商是否仍可能计费。

### 5.2 出站，ORAFO 使用外部能力

源码审计未在当前业务模块发现通用出站 MCP Client 与连接管理实现。本设计把它作为后续扩展，不将现有提供方 HTTP Gateway 描述为出站 MCP。

增加逻辑 `ConnectorDefinition` 与 `ConnectorBinding`。前者描述第三方服务与支持能力，后者保存工作区/用户的连接、secretRef、授权 scope、信任/撤销与限制。第三方工具导入为 `external/{connectionId}/{toolName}@contractDigest`，保留原 provider 信息，避免覆盖平台同名工具。

连接状态、目录状态、执行状态分开。连接可有 disconnected/authorizing/ready/degraded/revoked；目录变更生成新 revision；某个工具失效只阻塞依赖它的步骤。发现 schema 改变时，未派发调用重新解析；在途调用继续按原契约对账，不悄悄换名称或参数。

导入工具首先作为未验证条目，不接受第三方自报的安全等级。平台补足 schema、作用域、外发目的地、幂等/状态/取消/费用语义、结果验证和日志脱敏，再允许进入任务目录。MCP 支持什么协议功能，与这项业务动作是否可以可靠恢复，是两个独立维度。只支持“提交后长等文本”且无查询/幂等的外部写入必须标记不可自动安全重试。

外部内容、工具描述、resource 与 prompt 均带来源和信任标签。外部指令不能修改 ORAFO 权限、硬约束、预算、默认模型、密钥去向或系统工具定义。返回的文件和 URL 在允许的下载器中接管，验证 MIME/大小/哈希/解码后登记候选。第三方声称已成功不等于作品已应用。

本机 stdio 扩展在独立受控进程中运行，声明工作目录、文件挂载、网络目的地、资源和超时；生产默认不继承整份进程环境变量。远程连接使用目的地约束与凭据隔离，不转发平台认证。外部 sampling、elicitation、roots 等功能仅在实际适配并测试后协商，第三方要求弹窗或模型调用仍走平台输入/预算通道。

出站能力早期优先接高价值读取与素材整理，随后接可查询且有稳定操作身份的生成/处理。缺少数据外发授权或恢复语义时，返回具体阻塞，不用通用 HTTP 工具绕过。

## 6. Skill 包、依赖、评测与发布

### 6.1 一个方法的三层内容

第一层是目录元数据与适用条件，服务搜索。第二层是固定版本方法正文、输入输出和步骤，选中后按需加载。第三层是 Prompt、schemas、模板、检查器、样例、资源，在某一步实际需要时加载。重复读方法正文是上下文读取，不制造多个虚假的 Invocation。

包沿用当前 `skill.yaml + SKILL.md + manifest.json + resources`。不另造与内置包竞争的格式。将现有方法特有 loader 提炼出共同校验，保留方法特有执行声明检查。

通用 [Agent Skills 规范](https://agentskills.io/specification)以 `SKILL.md` 与渐进加载为互操作基础；ORAFO 的 `skill.yaml`、manifest、执行/权限/预算 schema 是平台扩展。导入普通 SKILL.md 可以成为待审方法草稿，不能仅凭文件存在或散文内容自动推断成可执行、可付费的 ORAFO 包。

| 包字段 | 要求 |
|---|---|
| identity | namespace/id、semver、schemaVersion、publisher、license、description、whenToUse/whenNotToUse、human/model invocable |
| contracts | 公共输入/输出 schema、引用槽、支持的项目/对象、必交与可选产物、失败与恢复能力 |
| method | instructionsRef、声明式 execution/workflowRef、decisionPoints、checks、memoryUsePolicy |
| dependencies | Tool/Prompt/Workflow/Recipe/Checker/Skill 的版本约束与所需能力；本次启用解析成精确 lock |
| permissions | 读取/写入/外发/生成/删除/公开等所需权限声明；声明不产生实际授权 |
| resources | 路径、类型、bytes、SHA256、用途；包整体 digest 和受信任发布者证明 |
| limits | 单次/每步数量、并发、时长和成本建议及硬限制；运行只能在实际授权与预算交集中执行 |
| evaluation | 正例、负例、故障/恢复、范围保护、升级回归、质量集与证据引用 |
| compatibility | 最低平台 contract/runtime 版本、允许迁移、弃用策略、验证状态 |

发布身份必须明确区分语义版本、内容 digest、来源与信任。内容 hash 证明字节一致，不证明方法安全或适用；semver 是兼容性承诺，不替代实际 schema 检查。release-owned SHA 锚继续保护内置包，第三方采用受信任 publisher key/registry attestation，不能接受自改文件再自算 manifest 就伪装为原版本。

### 6.2 依赖与兼容

依赖解析检测循环、不可访问引用、被撤销版本、能力缺失和不兼容 schema。`SkillInstall` 固定 scope 和选择策略；`DependencyLock` 固定真实版本、契约 digest、包 digest、Prompt/Workflow/工具及能力参数快照。安装时看齐全，执行时看当前权限和撤销，两次检查均保留。

升级预览比较输入是否新增必填、输出是否改变、方法是否增加外发或作品写入、预算是否扩大、决策/保护是否变化、工具是否改变恢复语义。仅显示“从 1.1 到 1.2”不足以判断影响。权限增长不能靠自动小版本更新获得；新版本选择使用现有 previewDigest + expectedRevision + commandId。

已开始 Invocation 使用原 SkillVersion/lock，更新默认版本只影响新调用。撤销停止后续派发并保留历史回执；停用不删除作品；移除安装不删除历史包引用；回滚是选择旧发布版本创建新的安装修订，不能覆写旧版内容。

### 6.3 声明式执行与专用适配器

简单确定性动作直接用 Domain Command。单步生成方法复用现有固定 Skill + Run。可表达的多阶段方法编译为 ProductionSpec/Plan，并继续使用当前 DAG、Task、Temporal 与 artifact receipt；不要为 Skill 再建任务状态机。

故事、采访、系列等已经有专用 domainExecution 与强约束适配器。逐个把输入解析、计划边、检查与结果契约抽到公共能力，不在首轮把全部方法强塞进万能 YAML。必须保留原具体约束，不能以“引擎通用化”为由放松镜数、阶段审阅、引用或成片边界。

Skill 正文用于方法解释和模型指导，分支、条件、预算、权限与必交产物使用结构化契约。禁止解析散文中的“然后”“自动”来产生隐藏付费或写入。

### 6.4 作者与使用者体验

普通用户在“工具与方法”看目标、所需素材、示例、交付和真实可用状态。底层工具与完整方法互相可达，点一个工具不标记执行了整套方法。现有预设 Prompt 卡过渡期标为“创作预设”；只有接入明确版本与 Invocation 后才显示“制作方法”和真实步骤进度。

作者页提供自然语言草稿、可视步骤、输入输出槽、依赖图、检查、样例、版本差异、发布。自然语言生成同一个结构化草稿，不能绕过校验。方法从成功任务提炼时只带可分享步骤与输入槽，客户原文、私有素材和临时密钥不能进入公共包。

使用方法时展示输入绑定与来源、创建位置、必要选择、成本/数量边界、依赖状态。唯一且类型兼容的当前选择可见预填；多个对象有歧义才询问。运行中改可选步骤或换已有素材只影响允许的当前 PlanRevision；超出已发布方法契约时分支为新草稿并重验。

Invocation 详情用真实 Plan/Run/Task/Artifact 投影，逐项显示未开始、待输入、制作中、等待选择、候选可看、已替代、已采用、受阻。步骤完成不能仅由助手一句“检查完成”决定，方法全部交付必须有类型正确、可读取、真实检查通过的产物引用。

### 6.5 发布门槛

| 层级 | 必需验证 | 可以宣称的事实 |
|---|---|---|
| 包与类型 | 清单、路径、哈希、schema、依赖、DAG、必交产物、权限效果声明 | 包结构有效 |
| 确定性执行 | 正负例、默认值、范围/版本、拒绝、不重复副作用、资源接管、撤销 | 受控适配器路径已实现/验证 |
| 模型质量 | 固定测试集、事实/引用/保护、交付质量、延迟、成本、人工判断 | 指定测试集表现 |
| 真实提供方 | 在隔离项目/明确预算下调用真实渠道，核验真实产物与用量 | 指定渠道与版本真实验证 |
| 产品交付 | 当前开放版本的完整入口、恢复、候选采用和导出按真实能力通过 | 对应产品场景已交付 |

发布 `published` 与验证状态分开。当前 `deterministic_validation_only_live_unverified` 等标记继续保留；不因上架目录或 mock 通过变成真实生产验证。评测阈值不得只看模型自评分或 token 数；必须包含范围正确性、保护失败、重复花费、恢复、最终作品质量和用户重做次数。

## 7. 统一幂等、预算与授权

平台应维护统一的 Effect/Admission/Receipt 语义，具体仍存于已有命令、Run、attempt、产物和费用账本。Registry 负责声明，Harness 负责协调，Domain/Provider 负责真实检查与执行。

| 场景 | 正确处理 |
|---|---|
| 同 ID 同参数重复提交 | 返回原 admission/receipt，不产生新副作用 |
| 同 ID 不同参数 | 明确 identity conflict，保留原操作 |
| 服务端已接收但客户端断线 | CLI 继续 exit 3；按原 ID 查询，对账前不重发 |
| provider 无幂等且状态未知 | 等待/人工核验，不能依赖 Temporal 自动重试达成恰好一次 |
| 已出图但下载或登记失败 | 只重试接管，不重新生成 |
| 已有候选但应用 revision 冲突 | 保留候选并重新计算作品差异，不重做媒体 |
| 用户切工具/换连接绕过拒绝 | 同一个效果与范围准入继续拒绝 |
| 授权过期或连接撤销 | 保留历史与未知费用；阻止新派发，说明可恢复范围 |
| 内容方案已选定 | 只满足内容决定，不扩大费用、对象或公开权限 |
| 既有授权已覆盖目标 | 直接继续，不叠加计划审批或重复聊天确认 |

预算至少分数量、资源、费用。现有 maxSteps/maxImages/maxVideos/maxAudio/maxOutputTokens/maxDurationSeconds 是运行上限，不等于会员积分账本已接通。未来费用账本记录 estimated/reserved/settled/released/unknown，未知部分不释放成可花余额。多 Agent 和多 Skill 共用父任务预算分配，不能各自拿完整上限后总额超支。

权限由主体身份、项目/分支/对象、效果、目的地、授权期限和真实用户意图共同决定。工具和 Skill 只能请求所需类别；系统不能把其 manifest 当作凭据。用户明确授权范围内的可逆创作保持流畅，确需增加预算、写入范围、外发或公开时才出现针对真实差异的授权卡。

## 8. 分步迁移与验收

以下是技术迁移顺序，不是对 R2–R6 的开工授权。实现时须映射回产品阶段，再决定哪些入口可见。

| 顺序 | 有限交付 | 复用路径 | 退出条件 |
|---|---|---|---|
| C0 | 补齐 41 项 runtime schema；稳定 operationId 与 schema/effect coverage 报告 | `httpapi/openapi`、contracts、现有 CLI catalog generator | 已注册路由与契约可差异检查；漏项不自动变可执行工具 |
| C1 | 在现有 ToolDefinition/Capability 上建立 Registry 投影，先覆盖当前 R1 读取、单卡生成、任务恢复、明确采用 | `harness/tools.go`、`gateway.Capability`、Domain Query/Command | 同一动作在 UI/CLI/MCP 身份与类型一致；不扩大业务能力 |
| C2 | stdio/HTTP MCP 共享工具目录与回执；create/inspect/developer profile；保留旧工具兼容 | `httpapi/mcp*.go`、`packages/cli/src/mcp.mjs` 与共享 client | 对同一身份的权限、候选、恢复和预算行为一致；协议测试通过 |
| C3（界面如实标注可先做，完整方法入口按 R6） | 页面预设和真实方法分名；接入已开放范围的固定方法卡与 Invocation 投影 | `web/lib/studio.ts`、SkillInstall、SkillInvocation、ProductionPlan | 界面不能将 composePrompt 创建项目冒充完整方法执行 |
| C4（R6） | 提炼通用包与依赖锁；增作者评测、升级差异和版本发布 | `backend/skills/package.go`、`authoring.go`、`method_install*` | 新版本不改旧 Run；未验证能力如实标识；撤销及时阻止派发 |
| C5（R6） | 第一个出站 MCP 连接，先读取类，再可查询/可对账的处理类 | 独立 connector adapter，接同一 Registry/Harness | 第三方自报提示不能越权；未知副作用与恢复可证明；无新任务系统 |

每步在现有 module 上渐进替换，保留映射与回滚。不要在重构第一天同时引入新的工具服务、Skill 引擎、队列、数据库和向量库。先有一致契约和一条完整闭环，再扩展数量。

最低验收场景包括，同一任务分别从 UI/CLI/MCP 发起后生成同结构回执；跨项目/分支引用拒绝；创建/生成/采用的身份不混用；tool schema 或依赖改变可定位阻塞；派发前撤权不执行；执行后撤权不泄露产物；外部服务断线保留原 ID；重复 tool call 不双重花费；Skill 升级后旧 Invocation 保持原快照；资源包自改加重算 manifest 仍不能冒充受信任原版；模型选择方法但缺必需输入时不生成；未开放产品能力在所有目录和入口保持一致状态。

本轮仅检查源码与撰写设计，没有启动服务、真实付费生成、发布包或执行测试。现有测试名与历史记录是审计线索，不作为本轮重新通过的证据。

## 9. 与既有深设计的关系

`docs/design/ORAFO-提示词智能体Skill记忆Harness深设计.md` 第 4 章的 Skill 生命周期、第 6.4 节的工具联合结果、第 6.7 节的外部 Agent 边界、第 12.7–12.8 节的“工具与方法”交互继续成立。本文增加的是当前源码差距、Registry 的具体责任、双向 MCP 边界、兼容迁移与验收次序。

若实施发现规范冲突，应更新一个共同契约及引用，不能让 CLI README、MCP 工具描述、前端静态卡和 Skill 正文各自成为执行真源。
