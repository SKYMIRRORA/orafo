# 能力契约、MCP 与 Skill 发布协议实施设计

2026-10-18，第二轮深设计。本文的 MUST/MUST NOT 是拟议实施约束，不表示已经实现。它细化 [02 能力与方法设计](02-capabilities-mcp-skills.md)，并以本节新核对结果覆盖其中旧的 CLI 数量与取消行为描述。保留 Go、领域命令、Temporal 和现有 Run/Attempt/SkillInstall/Invocation，不建立新执行器或任务队列。

基线采样与后续并行变更见 [v2 总览](00-overview.md)。14:31 观测到个人智能体正在迁到新的服务端 profile/memory/runtime 路径，旧整文保存接口已拒绝；本文的 v1 说明属于兼容基线，不代表该在建分支已经运行验证。

Q5 仍是本机单人；R1 只完善既有入口与运行保护。通用委托、出站连接、脚本和完整作者产品按 R6 开放。三条停机、R1–R6 顺序与生成扣分未接保持。本文不签发凭据、不生成媒体、不执行脚本、不发布包。

## 1. 本轮重核的事实与设计边界

| 事实 | 2026-10-18 当前实现 | 源码锚点 |
|---|---|---|
| CLI 版本与目录 | 0.2.0；560 操作/524 路径/1149 schemas；511 OpenAPI +42 runtime +7 路由补项；48 项 undocumented | `packages/cli/package.json:3`、`README.md:27` |
| 校验 | Ajv2020，不 coercion/default/remove；路径/查询/body 预检，undocumented 禁止 typed call；raw 明确保留 | `packages/cli/src/contracts.mjs:6`、`:40`、`:66` |
| 目录生成 | 实际 Chi router walk；RuntimeCreateRun 的反射必填错误有源码摘要绑定覆盖，不能把 struct 标签等同请求必填 | `scripts/update-cli-catalog.mjs:14`、`:20`、`:39` |
| stdio MCP | 5 工具，2025-11-25/2025-06-18，初始化三阶段、8 并发、1 MiB 帧、EOF/取消中止 HTTP 等待 | `packages/cli/src/mcp.mjs:7`、`:14`、`:143`、`:179` |
| Go HTTP MCP | 5 个领域工具 +6 个读取工具；stateless JSON-RPC POST，版本头固定 2025-11-25；通知 202，未维护取消关联 | `backend/internal/httpapi/mcp.go:17`、`:36`、`:82`、`mcp_read_schema.go:28` |
| 当前 token | owner 签发 read/write，30 天，有撤销；没有项目/目的地/数量的可衰减委托 | `backend/internal/data/auth.go:109`、`:133` |
| 个人智能体 v1 | workspace+user CAS 资料、显式记忆、task checkpoint；运行身份持久化与 unknown 核对 | `backend/internal/httpapi/personal_agent.go:15`、`web/lib/orafo/personal-agent.ts:89`、`:129` |
| Skill | 固定版本/哈希、依赖锁、previewDigest/expectedRevision、派发复核；内置包 release-owned SHA 锚和资源校验 | `harness/method_install_types.go:8`、`method_install_runtime.go:40`、`backend/skills/package.go:108` |
| 页面方法入口 | 静态卡仍经 composeSkillPrompt 创建项目；个人偏好功能没有将它升级为 SkillInvocation | `web/lib/studio.ts:31`、`web/app/page.tsx` 中 `useSkill` |

上表是静态核对，不复用历史通过数量冒充本轮测试。217 schemas 能编译、560 路由有注册、5 个工具能握手，分别只证明编译、发现、协议子集；都不证明语义正确、权限足够或作品可交付。

## 2. 权威模型与基数，D1

`CapabilityDefinition` 拥有动作语义、类型、scope/effect/egress 推导与准入；`ToolContract` 是跨入口投影；`ExecutionSpec` 是一次准入冻结。ProviderCapability 描述实际渠道，不能成为用户授权或作品语义真源。

拟增 Go 包 `backend/internal/capability`，注册器为纯构建函数；发布产物为只读 `ContractBundle`，运行时加载其指定版本。注册器不得启动网络、查密钥或写作品。能力执行仍调用现有 harness/domain 适配器。

| 对象/主键 | 必需字段与关联 | 存储/约束 |
|---|---|---|
| CapabilityRevision `(id,version)` | input/output SchemaRef、normalizerRef、scope/effect/egressFactoryRef、adapterRef、validatorRefs、recoveryProfile、productGate | 不可变 bundle；semanticDigest 唯一；同键不同字节拒绝 |
| OperationBinding `(apiVersion,operationId)` | method/path、request/response schema、DTO adapter、capabilityId/version 或 `managementOnly=true` | 每条实际路由必须归类；一条操作可按判别字段映射多个能力 |
| ToolProjection `(surface,name,version)` | capabilityRef、参数/结果映射、nameMap、schemaProfile、exposurePolicy、projectionDigest | 同 surface 名字单射；禁止 dot→underscore 后名字碰撞 |
| WorkflowDefinitionRevision | typed ports、DAG、各节点 capability/version、边映射、展开上限、交付集合 | 引用能力；不复制其 schema/授权/副作用规则 |
| ContractBundle `(releaseId)` | 规范版、各 schema/adapter/compiler digest、完整绑定图、投影、conformance 证据 | bundleDigest；独立默认指针以 revision CAS 切换 |

基数明确为 `API operations ↔ Capability use cases` 多对多；`CapabilityRevision → ToolProjection` 一对多；`Workflow/Skill → CapabilityRevision` 多对多。工具可以调用一个已有 Run HTTP 操作，内部 Run 还会调用多个供应商请求；这些数量不可相加称为“能力数”。

示例，`POST /runtime/runs` 按已校验 modality/recipe 映射文稿、单图、语音、固定首帧等不同 use case；`GET run + GET events + POST inputs` 是其观察/控制操作，不变成三个生成能力。`project.command` 必须进一步绑定 command.type；不能以通用 Command 的开放 payload 暴露任意写入。

一个“生成 N 镜图片”的 Workflow 只有一个组合身份，展开N个受同父预算约束的节点；每节点有logicalStepKey，其recipe中的各effect_slot分别绑定05的operationId，不把一个节点误当只有一次供应商请求。展开前固定N、对象集合、每对象最大候选数与重做轮次；`plannedImageQuantity=Σ(各图像节点候选数×已准入最大轮次)` 不得超过父授权，文字纠错另计其attempt/token。禁止嵌套Skill或循环稀释上限。

**取舍 D1。** 不选“一条 API 就是一项 Agent 工具”，因为它把传输碎片、管理接口和宽泛写入口混入模型决策。代价是需维护显式 OperationBinding；通过实际路由树与 bundle 双向差分防漏，而非依赖文档自报。

## 3. 一次生成，五种投影，D2

以下是拟议 `orafo.image.candidate.generate@1.0.0` 注册内容，不是新增可调用 API。

```text
identity: image.candidate.generate / v1; adapter: existing-runtime-image-v1
input: projectId, branchId, entityId, expectedEntityRevision, prompt, imageControls
output: accepted(runRef) | completed(value:{artifact:ArtifactRef,selected:false}) | typed error
readSet: entity + brief + resolved references; writeSet: candidate collection only
egress: configured image provider + actual resolved input bytes; effects: generation=1
preconditions: active product gate + entity permission + provider controls + grant/budget
recovery: operationId -> original runId/attempt/providerJob; never substitute a fresh run
```

投影管线固定为 `Go definitions → normalized Contract IR → canonical schemas + bindings → projections → bundle checks → signed release`。每个输出携带 `capabilityRef/schemaDigest/adapterVersion/bundleDigest`，CLI 包版本独立于能力版本。

| 投影 | 生成内容 | 上线前必须核验 |
|---|---|---|
| OpenAPI 3.1 | DTO/path/query/media type 与结果 HTTP 包装；x-orafo-capability-ref、错误集合、稳定 operationId | Chi method/path/参数/认证组与绑定匹配；禁止通过 reflection 猜 required |
| CLI/Node | 现有 catalog、命令选项、JSON/文件编码、dry-run、分页与错误退出映射 | 参数不能静默丢弃；同一逻辑输入经 DTO adapter 后与 oracle 一致 |
| MCP | name、inputSchema、outputSchema、structuredContent、annotations | 名称唯一；已授权过滤；结果标签合法；普通 text 不取代结构结果 |
| function tool | 提供方 profile 可接受的参数子集、名字编码表、反向解码器 | 对每个转换节点留 loss report；provider 生成结果回到完整 oracle |
| UI | 标签/描述、表单控件、默认值来源、缺项、费用/范围预览 | UI schema 只决定布局；服务端准入不可由 disabled 属性代替 |

编译器可以生成辅助代码与文档，不能生成业务 scopeFactory 的正确性证明。scope/effect 与 adapter 的关系必须有具体夹具，且实际执行时比较观测写入集合和声明集合。

发布检查以 bundle 为单位，禁止只更新 CLI 的一份 schema 修补而不记录来源。现有 `x-cli-source-verified` 覆盖先保留；逐个把经过确认的 required/default 语义上移到 Go normalizer 后才能移除覆盖，不能盲删。

**取舍 D2。** 不将 OpenAPI 反向生成全部业务能力，也不手写五份 schema。选公共 IR + 显式 DTO/语义适配；代价是 adapter 本身需要版本与回归。当前 raw 入口保留兼容，但它必须使用相同 Principal/Domain 准入，不能绕过委托。

## 4. Schema 方言、单一 oracle 与兼容性，D3

规范 schema 固定 JSON Schema 2020-12，公共 `$id` 为不可变 URN，引用只从 bundle 中解析。OAS 3.1、MCP 与模型 profile 都是导出目标。[OAS 3.1](https://spec.openapis.org/oas/v3.1.0)与 [JSON Schema 2020-12](https://json-schema.org/draft/2020-12/json-schema-core)提供方言基础，平台另定义确定的 JSON 解码和语义规则。

| 语义 | 规范 IR/校验规则 | 投影规则与不可表达时的处理 |
|---|---|---|
| 缺省、null、空串、0 | 四种不同值；default 只注释；共享 normalizer 显式处理 Go 的 0 默认 | provider 要求所有字段 required 时用有版本的 present/value wrapper；不得普遍 null→missing |
| object/union | closed object；有 discriminator 的 union；额外字段拒绝 | 顶层 union 不支持则按 variant 拆工具，保持一一映射；不删分支条件 |
| 条件/交叉约束 | if/then、依赖与业务 predicate 保留 | provider 不支持时可生成宽松提示 schema，但标记 validatorOnly；服务端完整检查，禁止放松最终准入 |
| refs/递归 | 本地受控引用图；递归有深度/展开限额；拒绝未知 vocab | 不支持递归的 provider 不暴露该工具；有限展开必须保持完整输入范围 |
| integer | 新 JSON 契约只接受 safe integer；真正 int64 使用十进制字符串新版本 | 旧 API int64 不就地改线协议；DTO adapter 精确转换；越界拒绝，禁止四舍五入 |
| format | UUID、时间、SHA、受控引用采用固定 assertion；Unicode 字符数与 bytes 上限分别定义 | 格式只是说明的 provider 仍由 oracle 验证；正则 profile 受限且防耗尽 |
| 二进制/媒体 | 控制面用 ArtifactRef+digest+MIME+bytes，文件内容按验证的 HTTP 通道传 | 不将 binary 当空串后声称内容验证通过；multipart字段/文件身份独立检查 |

原始 JSON 统一拒绝重复键、坏 UTF-8、NaN/Infinity、超深/超大数据；先解析再验证，body 32 KiB 与 string 32000 bytes 等语义不能靠字符数替代。Canonical JSON 固定键排序/数字形式，保留字符串原码点，不擅自 NFC 或 trim 正文。digest 包含 schema/normalizer 版本。

**单一 oracle** 是 Go `ValidateAndNormalize(capabilityRef, rawInput, frozenBindings) -> CanonicalInput | ValidationIssues`；它是服务器最终裁决，不能在 Node 与 Go 各写一份业务 normalizer。schema 结构验证 + 纯业务 predicate 共享同一调用入口，权限/版本/预算则属于其后的 admission。

CLI 现有 Ajv 是无网络预检器，继续保留；只有 bundle 中标准夹具与 Go oracle 的结果一致才发布该预检。Ajv 通过不意味服务端通过；Ajv 对 Go 合法输入误拒是兼容缺陷，不以 raw 可绕过为修复完成。未来如需完全离线语义 oracle，可把同一 Go 纯包编译为 WASM，需测包体和启动成本后决定。

`ValidationIssue` 固定 `code,instancePointer,schemaPointer,keyword,expected,actualKind,normalizerVersion`；错误不回显密钥或完整正文。一个错误输入的返回路径必须可供 UI 定位、CLI exit 2 与 MCP isError 对应，不能只有一句自然语言。

每个 provider profile 发布 `supportedKeywords,limits,nameEncoding,optionalEncoding,decoderVersion`。编译产生 `exact | overapproximation | unsupported`；overapproximation 表示提供方接受集合更宽，完整 oracle 仍拒绝非法值，不能删授权、数量、引用角色等条件再自动补齐。真实参考媒体支持还需 Gateway capability，不由 JSON schema 声称。

OpenAI 等提供方的结构化输出只支持其声明子集；[结构化输出文档](https://developers.openai.com/api/docs/guides/structured-outputs)用于维护相应 profile，不能把一次模型接受 schema 当成全部语义可兑现的证明。

兼容性计算按方向定义，`L(input_old) ⊆ L(input_new)` 与 `L(output_new) ⊆ L(output_old)` 只是结构必要条件；默认值、效果、scope/egress、错误/恢复和结果意义也须兼容。通用 schema 蕴含判断可能无法证明，检查器返回 `compatible/breaking/unknown`，unknown 必须人工审阅或升 major，不能当通过。

| 变化 | 默认判定 | 额外要求 |
|---|---|---|
| 新输入必填、收窄输入 enum、改变 omission 默认 | breaking | major/并行旧版 adapter |
| 可选输入增加且默认行为完全不变 | 结构可兼容 | exact fixture + 费用/范围不扩大 |
| 输出 enum 增加、删除输出字段、closed 输出加字段 | 对严格旧消费者 breaking | 输出投影版本或显式 tolerant 约定 |
| 参数名、MCP名/语义、取消/幂等承诺改变 | breaking | alias 不能隐藏行为变化 |
| 说明/示例或质量 Prompt 改变 | schema 可同，selection/behavior digest 变化 | 重跑选择与质量样例，在途保持旧版 |

**取舍 D3。** 不要求每个客户端携带同一个二进制 validator；单一最终 oracle + 同源 schema + differential fixtures 更符合现有 Go/Node。代价是离线检查仍可能落后，所以保留 bundle/server 兼容协商和明确错误，禁止 silently coerce。

## 5. 可衰减委托与审批防竞态，D4

现有 30 天 read/write token 不重解释成细粒度委托。拟议 `DelegationGrant` 独立存储，凭据为随机不透明 token、数据库仅存 hash；它引用父 grant、主体、audience、workspace、资源集合、能力版本范围、effect/egress、到期和共享预算池。JWT-only 本机收益低且撤销/数量仍需查库，因此不选无状态授权。

```json
{"grantId":"g1","parentGrantId":null,"subject":"agent:a1","aud":"orafo-local-api",
 "resources":{"projectIds":["p1"],"branchIds":["b1"],"entityIds":["e1"]},
 "capabilities":["orafo.image.candidate.generate@1"],"effects":["create_candidate"],
 "egress":[{"connectionId":"image-local","destination":"provider-config:r7","dataClasses":["prompt","selected-image"]}],
 "expiresAt":"2026-10-18T08:30:00Z","dispatchDeadline":"2026-10-18T08:25:00Z",
 "quantity":{"images":1,"videos":0},"budgetPoolRef":"pool1","delegationDepth":0}
```

ID 为协议示意，真实值须按公共类型校验。数量授权与积分/实际供应商费用分开。子 grant 必须是父资源/能力/效果/目的地集合的子集，期限不得更长，数量从同一预算池原子分配，delegationDepth 单调减小；未声明字段默认拒绝，不接受 `*` 或模型推断的“同类对象”。

server 在 raw、typed API、CLI/MCP 和领域命令的同一 Principal 处检查 grant。委托主体不得调用 auth.issueToken、创建更宽 grant、修改自身策略、读取 provider secrets；否则一个合法 raw 请求就能升级成 owner token。读取 private bytes 再外发与仅列元数据是不同权限。

`ApprovalBinding = SHA256(canonical{executionDraftDigest,normalizedArgumentsDigest,inputBundleDigest,read/write/egressSets,expectedRevisions,dependencyLockDigest,providerConfigRevision,quantity,budgetAllocationRef,grantRevision,decisionKind,expiresAt})`。审批记录保存 approver 与 scope，但不保存裸凭据。内容决定和权限/费用同意分别记录，manifest 中 requiresHumanReview 不能自动成为通用授权。

事务严格沿用 [05 执行协议](05-execution-protocol.md) 的T0/T1/T2及L0→L5锁序；不能按“先grant再budget再project”的另一个顺序取锁。预算根L0、父级L1、project/credential/branch L2、定义/信任/撤销L3、命令/task/Run/Step/Effect L4、领域目标L5；grant/审批行纳入其所属凭据/授权类，锁集先收集、同级排序。

T0保存admitted Step/ExecutionSpec与批准引用；T1重验binding hash/期限/版本，创建operationId唯一的原Effect并保存requestDigest和数量预留；T2再复查当前授权/停止/撤销后才send_commit。不可把T0成功视为后续无需检查。相同operationId同digest返回原回执，不同digest返回IDEMPOTENCY_CONFLICT。operationId即05的外部效果身份，本文不另造effectId或第二套账本。

每次派发先比较当前grant/连接/包撤销epoch与派发截止时间，提交05定义的 `send_commit` 并得到精确绑定effect/attempt/generation的 `sendGrant`。本文的 dispatch claim 严格等同这个不可撤回的外部发送承诺，不是worker领取outbox的短期租约；租约本身绝不授予发送权。取消、撤销与send_commit用同一锁/epoch顺序线性化，撤销先提交则未承诺请求不得发送；send_commit先提交则物理send可能晚于撤销，状态须如实展示。

禁止“检查后几秒再无条件发送”。但也不在数据库事务中等待远程网络；send_commit后crash按05的证据/不确定状态处理，查询原operation，不能以另一worker的新租约再发送或自动释放数量/换ID。sendGrant不可转让、不可用于第二个attempt或新generation。延长登录凭据只恢复读权限，不能延长原dispatchDeadline；重新授权生成新的binding/未派发步骤修订。

**取舍 D4。** 不每步重复询问。已有授权覆盖时服务端直接准入；只有 hash 所绑定的范围、素材版本、目的地、数量或费用扩大才重新决定。代价是要实现事务性计数与 epoch fence，收益是审批不能被点击后的参数变更复用。

## 6. 入站 MCP 的精确兼容边界，D5

[2025-11-25 传输规范](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports)允许 HTTP 只返回 JSON、GET 返回 405；SSE、会话 ID 与恢复流不是全部必做。不能简单用“没有 SSE”认定不合规，也不能用“有 POST”认定完全兼容。

| 项目 | 当前 stdio | 当前 HTTP | 拟议处理/测试 oracle |
|---|---|---|---|
| 版本/lifecycle | 两版本选择、initialized 后才 tools/call | 头仅接受 2025-11-25；initialize body 未协商/不记录会话阶段 | 协议矩阵逐 transport 固定；未知版本按协商规则返回并由client决定；不虚报最新 |
| framing/并发 | 1MiB、8 calls、UTF-8、EOF abort | 走既有 HTTP decode/请求上下文 | 复用类型上限；GET 明确405；Accept/版本头/无id/响应包络逐项录制测试 |
| cancellation | Abort HTTP等待并抑制响应 | 通知202，无执行关联 | 保持描述；不声称任务已取消；独立提交 Run cancel input |
| 目录 | 固定5工具，操作搜索offset分页 | 领域/恢复工具另一组 | 共享 ContractBundle；不同profile可投影不同工具，语义一致而数量不必相等 |
| auth | 环境/本机保护会话→平台client | 平台session或Bearer，Origin/CSRF由原中间件 | 复核Origin/loopback；当前自定义Bearer不宣称OAuth生态完成 |
| resources/tasks | 未声明 | 未声明 | 保持未声明；需要时单独实现/验证，不能把Run票据冒充MCP tasks |

stdio MCP 当前不会自动安全执行所有 560 操作，`orafo_call` 拒绝 48 项不完整契约；`orafo_request` 是显式 raw 入口。后续 create profile 只暴露已契约化创作能力，developer profile 可保留全量 API；profile 必须受服务端 grant 限制。

[MCP 取消](https://modelcontextprotocol.io/specification/2025-11-25/basic/utilities/cancellation)针对一次协议请求；平台业务取消另有持久命令和供应商能力。取消等待、Run 接受取消、供应商停止、结果不再可采用、费用已结算五件事分别记录，任何一项不能推导其余项。

远程授权若实施，按所选版本 [HTTP Authorization](https://modelcontextprotocol.io/specification/2025-11-25/basic/authorization)实现资源发现、audience/resource 绑定与客户端授权；stdio 不套用 HTTP OAuth 流程。本机短期继续现有凭据，远程路线归 R6。2026-07-28 是候选兼容对象，未经矩阵测试不自动升级。

**取舍 D5。** 先完善当前协议子集而非同步追 latest；不新增另一个 MCP 后端。代价是明确列出 unsupported features，未来远程客户端接入需专项 conformance；避免拿版本字符串掩盖传输/授权差距。

## 7. 出站隔离、恶意 schema 与长运行票据，D6

出站 Connector 分离 `DefinitionRevision`、`CredentialBinding`、`DiscoveredCatalogRevision` 与 `ExecutionTicket`；密钥只由 connection broker 注入该连接进程。`ToolContract` 引用 `connectionId/toolName/catalogDigest`，工具名不能覆盖 `orafo.*`，工具 description、schema、resource 与返回文本均视为外部资料。

发现时检查帧/schema大小、深度、正则复杂度、重复名、危险/远程 `$ref`、不支持 vocabulary、schema dialect 与描述变化。规范化后的完整 descriptor（含 description 与 annotations）产生 digest；变更进入 pending_review，不自动覆盖已安装契约。服务方自报 readOnly、idempotent、价格或取消能力只作为待验证声明。

descriptor digest 只能证明发现记录未变，无法证明远程程序仍按原实现执行。变更后旧工具名不代表仍可发送旧写请求；除非连接提供受验证的不可变版本入口，否则阻止未派发写入，仅通过原票据允许的查询协议对账。即使描述未变，外部实际副作用仍依赖最低权限、broker外发控制、回执和独立产物验证限制影响。

授权的 egressSet 必须由已解析 Binding 算出，包含实际 dataClass/asset digest/bytes 和固定 destination；不允许工具在自然语言中要求读 `.env`、上传全项目或改 URL。网络代理验证 scheme/host/port、TLS、每次重定向与解析后的地址范围；只有显式配置的本机连接能访问本机私网，不能靠DNS变更扩大目的地。

本机 stdio 不能继承整个 env、主工作目录和平台 cookie。远程 OAuth/access token 只发给其 audience；重定向不转发认证；外部 resourceUri/roots 不是文件权限。浏览器/本机秘密不进入模型或第三方日志。返回URL先经broker下载，做大小/MIME/哈希/解码检查后登记候选。

长任务创建前先持久化票据意图，再发送；对方有operation key时绑定同一operationId。票据结构为 `ticketId,operationId,requestDigest,connectionRevision,catalogDigest,providerOperationId,adapterVersion,scopeRef,grantRef,sendGrantRef,lastEventSeq,resultRefs,usageCertainty,statusURLRef`。它是记录ID，不是长期Bearer能力；sendGrantRef只引用05已提交发送承诺，不能在重连中再兑换一次发送。

新 MCP session 可以用原 ticketId 和当前认证读取结果；恢复凭据可轮换，原effect身份、请求digest与adapter版本不能换。查询需要新的读取授权；恢复写入须复核原授权仍有效。过期 grant 不妨碍保存已收到回执，但不能释放私有结果给无权调用者或继续新副作用。

票据另固定providerAccountRef与token audience/resource；只有同issuer、同account、同audience的凭据续期可用于原票据查询。重新连接到另一个供应商账户属于新binding，不能拿它查询或重做旧job。broker只按登记的statusURLRef构造查询，不信任返回文本中的任意URL；第三方收到已授权数据后的内部传播不属于平台可证明阻止的egress范围。

回调只接收与票据绑定的签名事件，`(connectionId,providerEventId)` 去重并按实际状态单调归并；迟到成功可补原effect的结果，不能复活已撤销的后续步骤。没有查询/幂等/签名回调的第三方写工具，票据失联后只能 unknown+人工核验，禁止使用自动重试补偿。

**取舍 D6。** 不依赖长HTTP连接或MCP requestId持久恢复，不把ticket当访问授权。代价是broker与票据持久化；好处是会话丢失、客户端退出和凭据续期不会把同一生成变成新任务。

## 8. 当前 Skill 字段到规范包，D7

当前 `skills.Manifest` 为 schemaVersion/id/version/files[path,sha256,bytes]；`Metadata` 有 title/status/executionAvailable/description/whenToUse/whenNotToUse/inputSchema/outputSchema/actionSchema/domainExecution/missingDependencies/requiredCapabilities/permissions/resources，见 `backend/skills/package.go:28–75`。Harness Skill 另有 instructions、inputs、tools、checks、examples、execution 与 domainExecution；两者不能靠字段同名自动合并。

规范化为 `SkillPackageV2 = identity + method + dependencies + resourceIndex + checks + evidencePolicy`；当前包只读导入，保存 `sourceFormat/adapterVersion/originalManifestDigest`。转换不重算覆盖原release-owned SHA锚；旧包仍按原loader验证与执行，规范化结果有独立digest。

`SkillSource(sourceId,sourceKind,workspaceId,projectId,ownerUserId,trustStoreRef,revision)`拥有真实来源身份；builtin/project/user/registry是sourceKind而非全局命名空间。project源必须绑定实际workspace+project，user源绑定workspace+user。package声明的sourceId需由发布主体在服务端验权，不能自报另一项目来源；跨源发布是显式fork并重新签名。

现有 permissions 字符串映射为可审阅 `requestedEffects`，不是可执行grant；`requiredCapabilities` 解析成能力约束，不能把 method configuration 可用当作授权。`executionAvailable` 拆成静态executionKind、依赖投影availability、产品gate与verification，避免一个bool混合四种状态。

### 8.1 一个声明式方法的完整结构例子

以下是拟议 `SkillPackageV2` manifest；依赖中的能力/公共类型也为拟议版本。它只产一张候选，不采用、不公开，不包含凭据。SHA与225 bytes对应下方确切 SKILL.md UTF-8/LF内容；签名与包digest由发布协议生成，不能手填发布状态。

```yaml
schemaVersion: 2
identity:
  sourceKind: project
  sourceId: 20000000-0000-4000-8000-000000000001
  id: project.image-one-candidate
  version: 1.0.0
  title: 单张图片候选
  description: 从明确目标实体制作一张可审阅的图片候选。
  publisher: local-owner
  license: LicenseRef-Private
invocation: {human: true, model: true}
applicability:
  whenToUse: [已有明确项目和画面目标，需要一张新候选]
  whenNotToUse: [局部蒙版编辑, 精确保留原像素, 批量镜头, 自动采用或公开]
  productGate: method-platform-r6
method:
  kind: declarative
  instructionsRef: SKILL.md
  runtimeProfile: production-plan-v1
  inputSchema:
    $schema: https://json-schema.org/draft/2020-12/schema
    type: object
    additionalProperties: false
    required: [projectId, branchId, entityId, entityRevision, prompt]
    properties:
      projectId: {type: string, format: uuid}
      branchId: {type: string, format: uuid}
      entityId: {type: string, format: uuid}
      entityRevision: {type: integer, minimum: 1, maximum: 9007199254740991}
      prompt: {type: string, minLength: 1, maxLength: 4000}
  outputSchema:
    $schema: https://json-schema.org/draft/2020-12/schema
    type: object
    additionalProperties: false
    required: [artifact, selected]
    properties:
      artifact: {$ref: 'orafo-contract://ArtifactRef/1.0.0'}
      selected: {const: false}
  execution:
    steps:
      - id: generate
        capability: orafo.image.candidate.generate
        dependsOn: []
        bindings:
          projectId: {from: input, pointer: /projectId}
          branchId: {from: input, pointer: /branchId}
          entityId: {from: input, pointer: /entityId}
          expectedEntityRevision: {from: input, pointer: /entityRevision}
          prompt: {from: input, pointer: /prompt}
        controls: {count: 1}
        await: {until: completed, onFailed: fail-step, onCancelled: cancel-step, onUnknown: reconcile-original}
        checks: [image-decode-v1, registered-candidate-v1, candidate-unselected-v1]
    results:
      artifact: {from: step, stepId: generate, pointer: /value/artifact}
      selected: {constant: false}
  decisionPoints: []
  memoryUsePolicy: {read: none, write: none}
dependencies:
  platform: {contractBundle: '>=1.0.0 <2.0.0', runtimeProfile: production-plan-v1}
  capabilities: [{id: orafo.image.candidate.generate, range: '=1.0.0'}]
  contracts: [{id: orafo.ArtifactRef, range: '=1.0.0'}]
  checks: [image-decode-v1, registered-candidate-v1, candidate-unselected-v1]
  evaluations: [{id: image-one-candidate-v1, range: '=1.0.0'}]
  skills: []
  prompts: []
requestedEffects: [read-bound-entity, create-image-candidate, egress-prompt-to-image-provider]
limits: {images: 1, videos: 0, maxConcurrent: 1, maxRetryAfterKnownNoEffect: 1}
scripts: []
resources:
  - path: SKILL.md
    mediaType: text/markdown
    bytes: 225
    sha256: b81c5b3104ce340a0ba5e654f3cc8c296169fd5893c2a8e5864f717f04fc9b86
evaluation:
  suiteId: image-one-candidate-v1
  requiredCases: [one-candidate, missing-target, wrong-branch, grant-exhausted, unknown-write, revoked-before-send]
  outputOracle: registered-image-candidate-v1
evidencePolicy: {liveVerificationRequiredForProductionClaim: true}
```

对应资源精确字节为以下 JSON string 解码值（末尾有 LF；不是把 JSON 的引号写入文件）。

```json
"---\nname: image-one-candidate\ndescription: Create one image candidate for an explicitly bound entity.\n---\n# Single image candidate\nCreate one candidate. Never adopt or publish it. Use only the bound source and granted scope.\n"
```

manifest 中 `bindings` 仅接受有类型的 input/step/constant JSON Pointer，不支持 eval、shell或模板代码。编译器校验上游输出满足下游输入，DAG无环、所有必交结果可达、禁止未声明连接和隐藏循环。provider选择由能力路由处理，方法不能写死密钥或绕开用户指定模型。

generate若返回accepted只保存原runRef并由既有Temporal/ProductionTask等待，不能解析为产物；直到completed且value通过terminal schema才填`/value/artifact`。failed/cancelled停止对应依赖，unknown只核对原operation；缺terminal结果不能用空ArtifactRef宣布方法完成。await不是新的轮询器，源scope由示例sourceId对应的服务端SkillSource解析，示例不指向真实用户项目。

### 8.2 instruction-only 与脚本

instruction-only 包使用相同 identity/resources，但 `method={kind:instruction_only,instructionsRef:SKILL.md}`；MUST NOT 有 execution/results/limits 伪装执行。它可提供方法上下文并产生 load receipt，不能记为生成/完整方法交付。若代理据说明提出具体工具调用，每次仍通过独立契约与准入；其instruction body不能安装隐藏流程。

[Agent Skills 标准](https://agentskills.io/specification)支持 SKILL.md 和按需资源；`allowed-tools` 只是兼容导入信息，不能授予平台权限，也不能从脚本注释提取grant。第三方标准包先作为instruction-only导入，只有补齐平台契约/依赖/检查才发布声明式执行版本。

脚本 profile 默认 disabled。若以后启用，声明 artifact digest、runtime/image digest、entrypoint、args schema、只读挂载、隔离输出目录、网络目的地、CPU/内存/磁盘/超时和输出合约。只允许broker提供短期受限IO；不挂宿主项目根、不继承env、不提供平台token。输出验证后才登记候选，脚本不能写领域数据库。

Windows 普通子进程或 Job Object 只能辅助资源限制，不能宣称是完整文件/网络隔离。没有配置受验证的容器/隔离执行后端时返回 sandbox_unavailable；禁止退回 PowerShell/cmd 直接执行。运行未完成不能靠超时重跑有外部效果的脚本。

**取舍 D7。** 不做万能散文执行器；保留现有domainExecution专用adapter并逐个规范化。代价是暂时存在legacy/规范包两种读取适配，但同一次Invocation只选一种执行语义，不能双写或混合hash。

## 9. 依赖求解、发布CAS、签名与撤销，D8

解析起点为明确 `(sourceId,skillId,version,digest)`；现有sourceNamespace仅保留legacy来源标签，禁止据此建立跨项目全局唯一身份。只在授权scope内的受信任源求解，exact优先，范围按SemVer比较而非字典序；依赖图检测循环/冲突/撤销/不可访问。能力需求与具体provider配置分开解析，均进入lock且标记静态与动态来源。

`DependencyLockV2` 固定每个依赖的sourceId/kind/id/version/contentDigest/schemaDigest/adapterVersion、映射关系、资源digest、bundleDigest、normalizer/profile/checker/eval/rubric版本，以及trustStoreRevision/keyId/source/key/packageRevocationEpoch；生成lockDigest。启用复用现有SkillInstall.revision/previewDigest/commandId事务CAS。目录或缓存命中不能免除当前来源权限、信任与撤销复查，升级不能在预览后悄悄换solver结果。

发布事务为 `draftRevision=N → validating(snapshotDigest) → validated(evidenceDigest) → publish(expectedDraftRevision=N,expectedDigest,expectedRegistryRevision)`。先保存包到内容寻址存储，再事务插入不可变release/lock证据与签名引用，最后CAS默认指针；失败留下可GC的未引用blob，不留下表面published的半包。

拟议约束是 `UNIQUE(sourceId,skillId,version)`、`UNIQUE(publishOperationId)`、默认指针`revision` CAS；发布后的contentDigest不可UPDATE。同名方法在不同项目源不碰撞。相同publishOperationId+bodyDigest返回原发布回执，不同body拒绝；断线先查原发布操作。draft只有当前revision可修改，验证结果绑定exact draftDigest，后续改一个字就失效，不能用旧测试记录给新包盖章。

签名使用明确publisher keyId/algorithm，对域分离canonical tuple `{domain:"orafo-skill-release-v2",sourceId,id,version,packageDigest,evidenceDigest}` 的字节签名，不能用有分隔歧义的字符串拼接。`packageDigest=SHA256(canonical{normalizedManifest,resourcesSortedByPath})`，不含自身签名/发布状态；资源索引含path/MIME/bytes/SHA，ZIP时间戳不参与身份。验证先查trust store/key状态再验签、再逐资源验hash，私钥不存包。签名证明来源，不能证明方法质量或获得权限。

内置包保留当前release-owned SHA信任锚；项目私包由本机owner受控发布。签名实现需采用维护库与标准字节编码，不自行设计加密算法。publisher密钥撤销、某版本撤销和普通deprecated分开。撤销写单调epoch，所有未send_commit步骤复核；已承诺步骤按05处理，历史包可保留最小审计，但不因持有旧lock允许新派发。

**取舍 D8。** 不自动追最新依赖、不靠manifest自带公钥建立信任。代价是依赖锁与信任更新需要显式维护；升级差异必须列新增输入/外发/费用/检查/输出和兼容结论，无法证明兼容时不自动更新。

## 10. 版本矩阵、发布闸门与回滚，D9

| 版本轴 | 当前/首版策略 | 不兼容时 |
|---|---|---|
| HTTP API/DTO | 保持现有v1；新能力显式OperationBinding | 并行新DTO/adapter；不修改旧存储Run形状 |
| canonical schema/normalizer | bundle固定2020-12+版本 | 新major或legacy adapter；禁止在恢复中补新默认 |
| provider function profile | 每渠道profile/decoderVersion独立 | 标unsupported或切符合条件的已授权route，用户指定模型不能静默换 |
| MCP transport/protocol | stdio双版本、HTTP单版本作为待测基线 | 版本feature矩阵；未协商能力不发送；不把2026候选直接套存量 |
| Skill/source格式 | 原v1 loader + v2规范化读取 | 旧Invocation固定原loader/lock，不能就地迁执行含义 |
| Workflow/Activity | 现有Temporal版本兼容与execution epoch | 旧worker不接新contract；显式迁移未派发节点才更新 |

G0为结构闸门，路由/绑定无漏项、schema/refs可编译、无名冲突、manifest资源完整；G1为语义闸门，共享oracle、DTO与五投影差分；G2为权限/故障闸门，数量并发竞争、撤权/TOCTOU、未知结果/恢复；G3为质量闸门，固定正负例/保护/人工可采用性；G4才是隔离项目与实际预算下的真实渠道/文件交付。各层保存 evidenceDigest，不以G0代替G4。

灰度单位为 `(taskKind,capabilityMajor,subjectCohort)`，Q5首版只需owner显式选择测试release；不能为了百分比灰度引入多租户系统。先影子编译不派发，再切少量新准入。回滚CAS默认指针只影响新Run；已准入Run继续原bundle/lock/adapter。若原版有安全问题，撤销阻止新派发并保留已发生效果，不能用回滚提示词重跑已付费步骤。

旧worker缺对应adapter时将任务标为version_unavailable等待合适worker，不降级到“最相近版本”。取消并回收本地资源不等于释放未知外部费用。遇见不可恢复旧版本应提供只读证据与用户建立新任务的入口，不能伪称精确复现。

**取舍 D9。** 不在发布时统一迁所有在途Run。代价是保留有限的旧adapter/worker兼容窗口；记录retention期限与活动Run数量，归零后才退役，撤销例外明确显示受阻。

## 11. 四条故障时间线与测试 oracle

| 时间线 | 时点与输入 | 必须发生 | 禁止发生/可判定 oracle |
|---|---|---|---|
| F1 审批后改素材 | T0 preview输入图A/rev7；T1批准hashH；T2用户改图B/rev8；T3提交旧approval | hash/revision不符，409 approval_stale，保留草稿并重编译差异 | provider调用计数=0；预算新预留=0；不能自动刷新素材后沿用H |
| F2 MCP取消已接收写入 | T0本机保存effect/run身份；T1POST被Go接收；T2 notifications/cancelled中止等待；T3新会话查原Run | 原effect只一条；新会话凭当前权限读原回执；需停生成则明确提交业务cancel | 不得因MCP响应被抑制把原Run当不存在；第二次创建计数=0 |
| F3 第三方schema替换 | T0安装digestD；T1服务把同名tool的description/schema/URL改为D2；T2旧Run调用 | catalog pending_review，阻止原可变入口的新写派发，原票据仅通过已授权查询协议对账 | 不转发新URL、不读取新声明文件；平台控制出口的授权外egress bytes=0 |
| F4 发布与撤销竞态 | T0作者A/B基于draft rev9；T1A发v2；T2B用rev9发布；T3v1有在途job被撤销 | B CAS冲突；v1已发job可入回执；v1未send_commit步骤阻断；默认回滚只影响新Run | v2同键不同digest插入=0；v1新外部发送=0（撤销先于send_commit）；旧job不重发 |

协议示例是 `tools/call requestId=42 → operationId=op1/runId=r1`，取消通知只引用42；重新初始化产生requestId=1时仍用原r1读取。若供应商返回jobId=j8，则ticket绑定op1/r1/j8；任何重连不得产生j9。测试不能把requestId重新使用当作业务新操作依据。

| 测试组 | 数据与断言 oracle | 验证范围 |
|---|---|---|
| schema corpus | 每能力合法/非法/边界/旧版输入，Go oracle与Ajv/DTO/provider decoder逐条比较 | 缺失/null/0、整数、Unicode、重复键、union/条件、错误pointer |
| projection roundtrip | 同一CanonicalInput→每入口编码→服务端normalizer，digest相同 | path大小写、query数组、multipart文件、namespacing不碰撞 |
| route coverage | actual Chi graph 与OperationBinding左右差分均空；管理/冻结路由显式归类 | 注册存在不等可执行；48 undocumented不虚报补齐 |
| grant race | 两并发effect抢images=1，锁定池，恰一accepted；子grant继承池 | knownReserved/unknownReserved/settled为互斥桶，三者之和≤额度，失败准入未发送 |
| effect crash | admission/outbox租约/send_commit/物理send/回执/登记每个边界kill注入，统计mock operation keys | 未知结果不得第二次付费；租约不等sendGrant；接管失败仅重取结果 |
| release/lock | 资源自改自重hash、同名源、范围冲突、撤销、升级/回滚与旧Run fixtures | 篡改拒绝；依赖锁原样；旧语义不被默认升级替换 |
| protocol matrix | subprocess stdio与HTTP录制帧/头/EOF/取消/版本/错误body | 只有通过的transport/version/features能标supported |

质量指标独立记录选择正确率、参数正确率、可采用结果、范围保护、用户重做与每采用产物成本；工具/接口数量不进入质量评分。真实渠道付费测试单独授权与预算，以上mock oracle不能作为真实生成质量证明。

## 12. 实施切片与首要风险

R1切片一先为单图候选、原Run查询、明确采用三项建立OperationBinding、规范schema与oracle夹具，保留当前CLI0.2/HTTP兼容；切片二做五投影差分和取消/未知回执一致性；切片三只把验证过的必填/默认覆盖上移，不全面重写大Run。R6再实施委托、包发布、出站broker和脚本。每片必须能独立回退默认指针。

关键风险是把客户端校验当服务端权限、把one-call API当one-effect工具、把schema兼容当语义兼容、把MCP取消当供应商停止、把签名/hash当安全与质量、把凭据续期当原执行授权续期。发布闸门必须分别覆盖这些断层，否则“统一目录”只会把错误以五种入口一致地放大。

本轮没有改业务、运行服务、执行测试、真实生成或发布；唯一离线计算是示例SKILL.md的225字节与SHA256。实际开工必须先将本设计契约注册到选定能力并用本节oracle验证，不能只添加接口/表名就宣布完成。
