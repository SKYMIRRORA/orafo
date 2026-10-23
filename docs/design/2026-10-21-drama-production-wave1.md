# 短剧智能体 Production 第一批实施

## R-1023-04 G3a文字回套接续（2026-10-23）

普通入口为剧本编辑器「文字返工」。原问题由服务端按原审校受审引用定位编剧任务，不用报告中的局部slug冒充持久finding ID；明确准入后沿同task新generation与原Run保存返工。候选读取从原artifact及原代冻结baseRefId确定性回套，保留原patch与baseView/完整view/来源摘要，不改写旧产物、不另存第二份权威稿。

独立script.recheck冻结候选和该返工代次的全部原问题，实际读全原稿与候选并引用对应回执；无新问题、遗漏和未决且全部标准得到正文支持，才在最终产物事务记录专业复验。按整组问题关闭，部分集合不准入；原锚点被合法替换/退休时核原任务的来源关系，不要求旧锚点在新稿复活。任务接收、专业处置与用户采用分别保留。

采用仅允许已有结构化ScriptDocument的episode.revise patch。人明确核对并点击采用后，服务端锁原计划/项目/成员/命令、核原Run/代次/候选/审校/实际读取和完整原稿修订摘要，在完整canonical文稿上按ID应用差异，再执行原script.save。空块、场次、lineage、主体关联和其他未改字段保留；新增块稳定映射UUID，未知场次/人物拒绝。采用来源、保存命令与结果同事务，失败一起回滚；丢响应只查原收据，同ID重放不重复改稿，异意图拒绝。

本轮真实隔离PG/HTTP/浏览器验证与最终Git回执见[固定交接](../handoffs/R-1023-04-conversation-assets-integration.md)。当前有边界，未更新共享服务/收费模型；纯实体稿、全文create候选采用、多报告部分复验聚合、后续岗位和视听生产不在本批。下文原第一批时点保留，不当作当前普通UI仍未接。

2026-10-21，R-1021-07。同目标进度前进。用户已经明确要求按逐岗规格开始实现，先完成共享协议、工具注册、固定上下文、交接与返工机制。本稿记录本批实际接线范围；[十四岗规格](2026-10-21-drama-agent-spec/README.md)仍是后续建设合同，不能把全部目录都当作已经可执行。

## 本批边界

首批实际接入 episode_writer 与 script_reviewer，任务类型为 episode.draft、episode.revise、script.audit、script.recheck。模型只得到 drama.script.revision.read、drama.script.draft.propose、drama.script.patch.propose、drama.review.findings.submit 中属于本任务的操作；其余目录项明确 unavailable，不向模型提供假工具。

这批只做文字候选和审阅报告，复用原 Production 计划、task、generation、Run、artifact、workflow 与 outbox。没有媒体生成或观察额度，没有正式正文保存、采用、公开发布、供应商取消或 unknown 换身份重派权限。普通 UI、共享服务部署和真实付费内容质量不包含在本批接线结果里。

本批源码、迁移、专用 HTTP 与隔离验收已经完成，当前为“库里有”。已跑通编剧候选、独立审校、角色交接、问题返工及第二代补丁交付；没有开放普通 UI 或更新共享主服务。完整验收及保留边界见文末。

## 共享协议与注册

backend/internal/drama 嵌入已经审阅的 common、roles、tasks、operations、rework 合同，并以来源逐字节一致性测试约束运行副本。Draft 2020-12 验证器只加载本机已登记 schema；角色输出、工具参数和工具结果必须通过对应合同，未知字段、重复 JSON 键、尾随数据、无效 Unicode、任务判别不一致均拒绝。字段合法不代替真实引用、权限或专业判断。

注册目录区分规划定义与可执行定义。十四岗、三十七种 taskType 和五十四项 operation 仍可查，但首批只有两岗、四种任务、四项工具可执行。工具名、岗位名、模型名和用户操作分开；原通用三角色的权限和单图限制不变。

固定输入摘要对安全整数范围、Unicode、对象键和数组顺序作确定性编码；不把原 JSON 空白、Go map 遍历顺序或模型提示词字符串当输入身份。原文和资源数据另固定真实版本及内容摘要。阶段状态正常增加 Production revision，不改写 admission 快照；控制及返工继续从当前列值做 CAS。

## 固定上下文与实际读取

准备和准入从原作者当前工程、分支及真实对象读取文稿，固定目标版本、ScriptDocument 或可见正文、资源键、角色任务、模型配置和完整限额。prepare 只登记私有准备收据；独立批准后才建立真实 Production 任务及 Run，并在同一准入事务保存 task binding 和 outbox。页面或网络丢响应沿原命令回读，不另建运行。

DramaTaskBinding 保存不可变 manifest 与真实资源数据，不建立第二套任务状态。模型编译只使用该任务固定资源和原 Run 已持久化工具/助手回执，不混入当前 live 对象、全库记忆或其他会话。源码保留的普通 ContextPolicy 拒绝条件不被本 profile 借用为更大上下文权限。

正文工具读取固定 CreativeBlockRead 视图，逐页返回真实 block、source revision/digest、readReceiptId、覆盖范围和 nextCursor。cursor 必须由同 task/generation 的实际旧读取回执签发且范围一致；仅知道其编码字段不能自造 offset。固定资源被列在 manifest 里不等于已经读取，未读全本任务必需正文不能提交完整结论。

候选审阅的原 production_artifact 保留来源引用；待审正文另以实际候选 block 构造独立固定视图。原稿和候选即使复用了 blockId，也按 scriptRefId、revision、digest 分组核实际读取，不能用原稿的回执顶替新候选。不能安全回套成正文视图的候选须阻塞，不让审校凭作者自述签通过。

上下文检查覆盖完整 messages、工具 schema、历史回执与预留输出，超过已保存限额明确返回阻塞，不静默截断锁定材料或证据。首批不支持音视频观察；URL、probe 或转写文本不能生成实见/实听通过证明。

## 工具调用与候选落库

执行工具前从原 Run 回读真实绑定、当前权限、任务代次和具体白名单，再验证参数与 inputDigest。工具请求、参数摘要和回执沿 task/generation/callId 持久化；同身份同参数回原结果，异参数拒绝。提案工具只保存不可变候选，不能触发正式采用或扩出新的收费子任务。

读取和提案的结构化结果继续进入原 runtime_attempts、工具历史和生产产物引用。最终回复必须是精确 RoleResult，并匹配当前 taskType、inputDigest 和实际读取证据。模型不能设置 contractPassed、用户批准或采用状态；机器合同通过仍只表示可审阅的候选/报告。

编剧提案只能引用固定基稿，局部修改必须落在实际读取的目标 block 和指定 revision 内。剧本审校引用真实正文锚点与读取回执，不能凭空生成视觉/音频证据，也不能把自己输出的肯定判断当成已采用事实。

## 角色交接

角色交接使用独立 DramaHandoff 事件，执行 offer、validate、accept_for_context、reject，不复用原 production_handoffs 的人接管/归还状态。每次命令核原作者、同计划双方 task/generation、真实 artifact、固定 digest、当前 CAS 和未决控制；重复命令返回原收据，旧 generation 不能冒充新候选。

首批只接受 candidate_for_review 和 diagnostic_reference。accept_for_context 只准许当前任务按指定用途消费资料，不代表任务 accepted、用户采用或专业质量通过。adopted_input 尚未开放，不能由模型换 purpose 绕过原采用流程。

## 问题与局部返工

审校 finding 保存原报告、问题身份、错误码、锚点、证据与复验要求；原 finding 不改写。返工命令只接受已登记错误路由，核审阅来源是否实际覆盖目标，并按原任务依赖和候选使用关系计算 retainTaskIds、invalidateTaskIds。模型自行列出的影响范围不能替代服务端引用图。

返工准备只登记范围与原收据，返回 requiresAdmission；不启动新收费任务。实际修订必须另经 prepare、准入和原限额/报价确认建立新 generation，旧 Run、候选、工具回执和费用保留；未受影响任务不会被整批覆盖。超限、版本冲突、无证据或不支持的专业任务都保留明确阻塞。

本批不把作者自行提交 resolvedFindingIds 当问题已解决。复验、复验引用和正式采用分别有来源，不能为了跑通一条链删掉旧问题、伪造原票据恢复或把审阅建议变成自动采纳。

## 代码与迁移

| 文件 | 当前职责 |
| --- | --- |
| backend/internal/drama/ | 强类型合同、可用目录、严格 JSON、schema、摘要与路由 |
| backend/internal/harness/drama_agents_admission.go | prepare、逐项准入、固定资源、真实 Production/Run 绑定 |
| backend/internal/harness/drama_agents_runtime.go | 固定上下文编译、工具 schema、RoleResult 收尾 |
| backend/internal/harness/drama_agents_tools.go | 固定正文分页、实际读取证据、受限提案 |
| backend/internal/harness/drama_agents_store.go | 原身份校验、工具回执、候选/结果、命令幂等 |
| backend/internal/harness/drama_agents_handoffs.go | 角色交接和签收门禁 |
| backend/internal/harness/drama_agents_rework.go | 问题、复验记录与依赖范围返工 |
| backend/migrations/094_drama_agents.sql | 私有准备、领域绑定、调用、候选、交接、问题与返工元数据 |

这些领域表引用已有 Production task/generation 和 Runtime，不能承担第二套主任务状态或费用账本。迁移在隔离库执行的结果、共享库是否更新分别记录；磁盘存在迁移不代表共享库已执行。

## 使用与验收

专用 HTTP 位于现有已认证 Runtime Handler 的 drama-agents/v1 分支，使用顺序为查可用目录、准备固定输入、核本次文字调用范围并准入、查询原计划/任务、交接签收、按原 finding 准备局部返工。操作需要当前项目写权限和原作者身份；只有同工作室成员身份不足以读取他人上下文、prepare 或工具 request/result。

所有下列路径均在 `/api/v1/runtime/drama-agents/v1` 下。写请求严格拒绝未知/重复字段，最大 256 KiB；actor/workspace 从认证和工程取得，不接受模型代填。

| 方法与路径 | 作用与必要身份 |
| --- | --- |
| GET /catalog | 查询全部规划定义与本批 available 标记；只有可执行项可进入模型工具面 |
| POST /plans/prepare | projectId、branchId 加 DramaPrepareRequest，固定目标版本/材料/配置/任务/限额；无收费派发 |
| POST /plans | projectId、branchId、原 prepareCommandId、expectedInputDigest 及明确 approveTextCalls/approveOutputTokensPerCall，准入原项；202 不表示作品完成 |
| GET /prepares/{commandID} | 带 projectId/branchId 查询参数，原作者读取原准备收据；丢响应不重新准备或确认 |
| GET /plans/{planID} | 原作者读取真实 Production 计划、任务、generation、产物和领域记录 |
| POST /plans/{planID}/handoffs | DramaHandoffCommand；Action 受限为 offer/validate/accept_for_context/reject |
| POST /plans/{planID}/reworks/prepare | DramaReworkCommand；只计算并保存原问题的返工范围，不派新运行 |
| POST /plans/{planID}/inputs | 原 messageId 和当前计划/任务 CAS；首批只允许 pause/resume/cancel/accept，accept 是任务合同接收 |

请求 DTO 以已接线 Go 类型为准。准备返工后，仍通过原 prepare/admission 流程携带 replaceTaskId、reworkReceiptId 和当前版本生成新的受批代次；没有另一个能绕过准入的“重做”工具。

已完成目录/来源一致性、角色和工具白名单、严格 JSON/Schema、固定摘要、分页与证据反例检查。数据库和 Runtime 验收使用真实 PostgreSQL 表、原 Production 活动、实际 Runtime attempt/工具回执，以及本地 HTTP provider 协议回环；没有调用收费供应商，也没有宣称共享 worker/Temporal 集群已经部署。

最终验收在独立源码快照完成。`go test ./internal/harness -run '^TestDrama|^TestProduction' -count=1 -timeout=180s -v` 共 **29 项顶层测试通过、零失败、零跳过**，包含本批真实数据库检查及相邻 Production 回归。各数据库夹具新建并清理自己的 schema，未改共享业务记录。`go test ./internal/drama ./internal/workflows ./skills -count=1` 和 `go build ./cmd/...` 通过。完整包 `go vet` 仍有六处本批未修改的既有警告，未报成全包静态检查通过；本批纯协议包 vet 通过。既有 Skill 包按当前固定清单取原始注册字节，未修改清单或校验哈希；其 Git 原始行尾与当前注册字节的历史差异另记，不当跨平台包发布通过。

完整正向链实际执行了准备与明确准入、ProductionReconcile、固定原稿读取、draft.propose、RoleResult、ProductionFinish、候选交接 offer/validate/accept_for_context、审校实读原稿与候选、问题落库、返工准备与独立准入，再由同一编剧任务的 generation 2 实读原稿、patch.propose、交出补丁并完成 ProductionFinish。合计 **8 次本地 HTTP 模型回环、8 条真实 attempt**。三个修订请求逐一核对原问题和返工计划的固定诊断数据。旧候选、原问题和无关任务逐项保持；正式正文、采用记录与媒体 Sink 没有新增写入。这证明执行协议可用，不能证明真实商业模型的创作质量。

负向与恢复检查覆盖同命令及步骤重放、并发准入只产生原 child/outbox、响应丢失后的原身份回读、错参拒绝、其他成员 404/列表隔离、重复字段和尾随 JSON、伪造分页 cursor、未读全必需正文、原稿回执冒充候选、用原稿锚点评判候选、用途偷换、旧 generation、源文稿或独立 ScriptDocument 换版、accept 排队后到 apply 前换版、当前 Brief 干扰专用快照、协调期限追加超上限、自身旧候选造成自依赖，以及“上下文含候选但实际审阅原稿”的错误返工归属。最后一类须由 finding 对应的原审阅产物及实际 reviewedRefId 证明目标，不能只看资料是否在上下文中。

返工只针对原固定基稿建立局部补丁。本批尚未实现把任意 patch 候选物化成下一份待审正文；传自身旧候选建立返工依赖、不可物化的候选审校均明确拒绝。作者提交 resolvedFindingIds 也不能关闭问题。后续要补补丁回套、独立复验关闭、普通 UI 和共享部署；后续十二岗及音视频工具继续 unavailable。真实付费模型、专业成片质量和十四岗整链未验，用户采用仍走原流程。

台账、模块、对象闸门、README/CLAUDE/AGENTS 和 D-DRTEAM-030–034 已同步，生成脑图及细项检查通过；本轮没有用专项测试把普通按钮升档。原始日志保存在本机 `.local/drama-production-wave1-20261021/`，不进入提交。


## 后续接口发现修复（2026-10-21）

集中集成在`85e4d38f`基线实跑发现660条实际operation仅652条有OpenAPI，缺的恰是本节上方已实现八条专用HTTP。新增`httpapi/drama_production_openapi.go`及专项，主OpenAPI真实注册，不增加处理器或能力；`backend/openapi.json`、两份generated/api.d.ts和CLI目录均由实际源再生。

合同沿原严格DTO、256KiB、项目/分支/原作者范围和公开writer投影，未反射完整私有Run。准备和回执200、原准入和inputs202；body可选空值按Go解码的真实零值/default语义，查询参数另型。非offer动作必须带原非空offerId；新source绑定必须携当前版本。无参数操作省略parameters，不能写null。媒体、泛化控制、采用及权限字段仍拒。

实际根复验：唯一源hash命名binary先编译再从包cwd执行，12顶层/79子例、0失败0跳过、exit0，含660实际/660文档、规范确定且与磁盘一致、全部引用闭合及8组专用合同。CLI catalog check为660operation/605path/1796schema，无route/runtime supplement或未注册项；29项CLI测试全过，覆盖离线请求校验和MCP预览零HTTP。旧literal regex将嵌套路由误认/runtime/catalog的测试失败保留；以实际Go router walk作全量覆盖证据，改为验证真实嵌套前缀及无虚构根目录，不降低全路由门。

生成工具沿仓库固定openapi-typescript7.13.0，两份TS逐字相同。初次dlx缓存缺@babel/code-frame，独立工具安装又遇TLS证书链错误；最终只为本命令启用系统信任CA，保持TLS校验，用隔离.local依赖完成。依据[Node官方命令说明](https://nodejs.org/download/release/v24.20.0/docs/api/cli.html#node_use_system_ca1)，未关闭证书检查或改全局配置。初轮go test断言通过但Windows清理exe占用exit1，另有PowerShell参数和旧binary覆盖占用；最终独立binary实跑exit0，与这些失败分开记。

日志、binary、工具和包依赖留本机.local，不进Git。无数据库或供应商调用，无真实费用、共享服务更新或普通UI验收；原本节上方全部业务/采用/首帧/unknown边界保持。实际集成提交/推送回执见R13主交接，不把本规范修复当十四岗可用。
