# G01 · 多阶段 Skill Invocation 内核合同 v1

状态：设计候选，待 Root 审阅。仅后端内核；不宣称 UI、真实供应商、三个核心领域方法或整产品完成。

## 1. 依据与当前缺口

- 原规格 `ORAFO-完全重构开发命令.md` 13.3–13.4（约 1889–1904 行）、K01（2579 行）、PF19.2（3046 行）。
- `docs/design/ORAFO-提示词智能体Skill记忆Harness深设计.md` AI09（729 行）：Invocation 局部失败应只重做目标产物。
- 审计 `evidence/narrative-first-film-20261004/core-skill-memory-audit-v2.json` G01。
- 精确父后端 `.local/backend-build-protected-image-candidate-v1`，700 文件，manifest SHA256 `94989b1b1c776de600a529a16eb814c69e0acc3972a392e7958c61be13c7049d`。
- 前端整合父为 FEv6，1270 文件，manifest `ea1f2a191cd8ededc104b31dc83ff6f3653f4a057e0eb1130358ce0d24f8331f`；本切片不修改前端。

已有固定安装、版本/依赖锁、候选 Run/Take/Asset、ProductionPlan DAG、人工验收、outbox 和 Temporal。现在 ProductionTaskSpec.DependsOn 只控制调度；productionChildRun 不读取依赖产物。方法验证器只接受一个 text/image 能力和固定 compile/generate/validate 三步。直接给普通计划贴 Skill 名称不能弥补这个缺口。

## 2. 最小真实闭环与非目标

本切片完成一个固定方法版本的两阶段执行：

1. 用户明确选择已安装版本，填写文字输入，指定两个允许的已有目标对象及其版本。
2. 只读编译获得实际 ProductionPlan、阶段预算、来源摘要和需人审的产物合同。
3. 同一稳定 Invocation 身份受理并原子登记计划、阶段 Run、outbox。
4. 阶段一通过真实 provider.text 路径登记文字候选；停在 delivered，等待用户核对当前代次及明确产物。
5. 接受该实际候选后，阶段二固定其 Take、Asset、SHA256 与实际文字内容，作为有来源的用户级输入进入 provider.image。
6. 阶段二候选登记、人审后，结果包引用两阶段的实际 Take/Asset/SHA。结果包不自动采用、不写作品、不冒称人物一致性或商品事实已验收。
7. 阶段二明确失败可以显式只重做阶段二；阶段一的 Run、Take、Asset、SHA 及已接受事实不变。未知外部结果只能核对原 Run，不创建新代次。

这个样例是执行协议的跨模态验证，不命名为故事短片、角色资产包或商品视觉，不把 G02/G03/G04 改成完成。后续领域方法仍需自己的输入、真实操作适配、人审与质量合同。v1 不支持自动创建对象、循环/动态扇出、任意工具、写入/采用、视频/声音/Film 领域操作或 image-ref 伪文字转换；未登记阶段类型明确拒绝。

## 3. 兼容的固定方法 schema

给 Skill 增加可选 `execution`。缺省仍走原有单候选方法校验与 /skills/invoke；旧内置方法序列化（omitempty）、依赖锁/hash、安装和派发行为保持。

```ts
type MethodExecutionV1 = {
  schemaVersion: 1
  kind: 'production-plan'
  targets: { key: string; allowedObjectTypes: string[] }[]
  stages: {
    id: string
    title: string
    target: string                 // exact declared target key
    roleId: 'script_editor' | 'media_producer'
    roleRevision: 1
    recipe: 'provider.text' | 'provider.image'
    instructions: string           // compiled against declared scalar input slots
    dependsOn: string[]
    textInputs: { stageId: string; output: 'text_candidate' }[]
    output: 'text_candidate' | 'image_candidate'
    requiresReview: true
    budget: Budget                 // actual existing one-operation stage allocation
  }[]
  results: { key: string; stageId: string; output: 'text_candidate' | 'image_candidate' }[]
}
```

- 2–16 阶段；DAG、unique IDs、完整 target/output/result 引用、role/recipe/output 与能力集合 exact 校验；阶段文字依赖必须是直接已声明依赖，不允许任意对象读入。
- v1 输入沿 Skill.Inputs / Binding 的已支持 scalar 类型（text/enum/number/boolean），模板缺槽和多余槽拒绝；用户填写是数据，不可提升 trusted/system 权限。
- 每个阶段恰好一个现有 provider 操作，image 恰好一图；plan 总预算涵盖所有初次阶段及显式预留的重做额度，历史失败代次计费不释放。
- 带 execution 的 Skill 不得经旧 /skills/invoke 或 generic CreateRunRequest.SkillRef 降级成单次 text Run；返回明确“须使用多阶段方法入口”。
- 安装复用现有 SkillInstall / MethodDependencyLock；两个真实能力按现有 gateway 配置解析，未配置即依赖不齐。方法发布校验不调用模型。
- 已受理 Invocation 固定原版本/原依赖；安装升级不替换它。后续阶段仍核查权限、项目/分支、原方法是否撤销、实际提供方配置与原锁、预算和原来源，不能静默切模型。

## 4. 输入、预览和受理

新增专用类型（下述是接口建议，最终 Go/OpenAPI/DTS 冻结后才允许 UI 接线）：

```ts
type SkillInvocationRequestV1 = {
  schemaVersion: 1
  invocationId: UUID
  branchId: UUID
  skillRef: string
  methodSelection: { installId: UUID; expectedRevision: number; dependencyLockId: UUID }
  goal: string
  bindings: Record<string, Binding>
  targets: Record<string, { objectId: UUID; expectedRevision: number }>
  budget: Budget
  maxConcurrent: number
}
```

API 都位于现有 /api/v1/runtime 授权边界：

- POST /projects/{projectID}/skill-invocation-preview
  - body = 原 request。
  - 返回固定 Skill/安装锁 identity、输入摘要、实际 ProductionSpec、target/Brief/constraint 来源摘要和 planDigest。
  - 只读，不创建 Invocation/Run/outbox，不调用供应商。
- POST /projects/{projectID}/skill-invocations
  - body = { request, expectedPlanDigest }。客户端必须先完整持久化并读回。
  - 服务端重算同一只读编译并比较 digest，锁定安装及实际来源，原子保存原语义受理、计划、阶段 Run、outbox。不允许先建普通计划再补 Invocation。
  - 202 = { admission, invocation }，只证明已受理，不证明阶段或作品完成。
- GET /projects/{projectID}/branches/{branchID}/skill-invocation-admissions/{invocationID}
  - 完整原 semantic receipt。scope = workspace/project/branch/原 actor。
  - accepted/rejected/not_found 明确联合；canonicalRequest 是原 Go canonical UTF-8 串，requestHash 为其 SHA256。
  - accepted 绑定原 request、expectedPlanDigest、planID 和原 Skill/dependency/source 摘要。
  - rejected 仅落盘且完整原意图吻合的确定性编译/来源/安装拒绝；权限、瞬时数据库错误、裸 HTTP404 不冒充确定拒绝。
  - not_found 仅已授权的同一 scope 查询未登记；不自动重发。显式重试必须原 ID、原完整 request/digest；不同原意图冲突。
- GET /projects/{projectID}/branches/{branchID}/skill-invocations/{invocationID}
  - 返回原固定方法、输入、计划、阶段/代次/Run/产物、待人审、失败与实际结果包投影；不触发 POST。
  - scope 外/foreign actor 不能通过换 ID 获取原用户的准入 proof；项目只读协作者能按已授权作品范围读运行结果，但不能据此获得原 actor 的重发权。

Invocation ID 同时用于其唯一 ProductionPlan ID；已有普通计划占用该 ID 且无对应原 admission 时拒绝，不事后冒领它。

## 5. 真实阶段产物交接

新增受限的 invocation-stage binding，保存 invocation/plan/task/generation/run/skillHash/dependencyLockHash/inputDigest；普通 ProductionPlan 行为不变。

- 阶段后继启动前，持有现有 plan advisory lock，核对前阶段当前代次 state=accepted 且产物 contractPassed、disposition=accepted。
- 接受一个阶段时必须指定当前 taskRevision/generation/runId/artifactId 和一个明确候选引用。v1 单产物；不凭 Result.Text 或最近一条 Take 猜来源。
- 被消费的绑定保存上游 task/generation/run/artifact、TakeID/AssetID、SHA256/MIME/size、原 source revision；跨项目/分支/对象或错误媒体类型均拒绝。
- provider 文字阶段的来源是已登记 Take/Asset 的实际 UTF-8 bytes。通过现有 AssetLoader 读取并核 SHA/size/MIME/非空与长度，不用前端传入文字替代；交接来源以独立 user message 和 source map 进入编译，不授予工具或系统权限。
- 固定绑定在首次后继 dispatch 前持久化，重复 reconcile 必须 exact；同一 Run 不能换上游。每次新实际 dispatch 再核实际 bytes 与固定 source。
- 缺失/篡改/过长真实文字明确 blocked，不截断、不重新生成上游、不降级成仅引用 ID 的假输入。
- Stage Run 继续使用原 Creative Workflow/attempt/spool/AssetSink。方法 binding 的检查是专门 profile，不放松原单 capability MethodRunBinding 检查。

## 6. 人审、暂停、失败与原身份恢复

专用阶段输入路由 POST /projects/{projectID}/branches/{branchID}/skill-invocations/{id}/inputs，稳定 messageId、完整原请求，受理与原 ProductionInput 原子绑定。GET 同路由 /{messageID} 返回原请求、received/applied/rejected 与实际 task result；202 只代表收到。

v1 allowlist：accept、pause、resume、cancel、redo。每次仅一个 stage。保留 expectedPlanRevision/expectedTaskRevision、原 stageId/taskId/generation/runId；accept 再带 exact artifactId/ref。redo 复用 existing correct 新代次，只能原 target/recipe/输出合同，明确提供该阶段修订说明及当前目标 revision。

- 正常确认先固定原输入，再受理；失去回执只 GET 同 messageID，不自动重 POST。
- Invocation 的计划不允许通过普通 /plans/{id}/inputs 绕过此严格 profile；普通计划 API 保持原行为。
- unknown_outcome、dispatching、accepted_pending 或取消后外部仍未知，阻止 redo 和新 Run；先显示原 Run/Attempt 待核对。pause/cancel 只表达控制请求，不声称撤回外部请求或退还成本。
- 一阶段 accepted 后，原结果不可由 redo 偷换；v1 的局部重做目标为未接受且已知终止的失败/待人审阶段。要改变已接受方向，明确创建另一个 Invocation，旧包保留。
- 阶段二 redo 不改变阶段一及其他兄弟的任何 Run/Take/Asset/SHA；旧阶段二失败产物和 attempt 保留，新 generation 明确显示。
- 技术不合格或人审未确认时结果包标 partial/needs_review；只有 results 声明的所有当前产物通过技术检查且明确 accepted 才是 complete。完整包只读引用真实作品来源，不等于采用或最终交付。
- GET/刷新或列表打开只投影原记录，不新建计划、补发 provider、自动接受阶段。

## 7. 低耦合落点与归属

私有 work 计划：`.local/backend-work-skill-invocation-20261004-v1`，仅从 protected700 manifest 逐字节派生。

新增主文件：
- internal/harness/skill_invocation_types.go（execution schema、typed 请求/receipt/projection）
- skill_invocation_compile.go（纯校验与实际 plan 编译、摘要）
- skill_invocation_repository.go / skill_invocation_inputs.go（原子受理/恢复/严格原输入）
- skill_invocation_runtime.go（固定产物交接与阶段派发门禁）
- skill_invocation_http.go / skill_invocation_openapi.go
- 有意义的纯 compiler、真实 PG/HTTP 与现有 Temporal coordinator 集成测试
- migrations/052_skill_invocations.sql；B 已确认其 transcript.correct 本轮无迁移，不占 052。

有限现有文件 glue：
- compiler.go：Skill 可选字段；旧 builtin bytes/hash 保持。
- authoring.go / method_install.go / method_install_runtime.go：可选 execution 校验及旧入口拒绝，依赖锁仍真实解析。
- production_repository.go：抽取已存在的 transaction 创建原语，公共 CreateProduction 旧行为回归；添加可选 invocation bound 检查。
- production_activities.go / production_inputs.go：只对绑定 Invocation 的阶段调用新门禁/输入适配；普通 ProductionPlan 不增加假约束。
- activities.go / repository.go：原 provider dispatch 前核固定阶段与交接，record-then-dispatch 内仍拒绝 stale/unknown；不另造 runner。
- http route / OpenAPI 注册按现有位置增量。

不碰 B 的 transcript、Film caption 或 data/domain Film 文件，不改 FEv6/正式源/服务/供应商配置。任何超出上述范围的领域适配另报 Root，不暗加 pipeline kind。

## 8. 本轮验收与声明

1. 旧 builtin method hash、旧 validation、install/单 Run/ProductionPlan 回归。
2. scalar 缺槽、非法 ref、循环、错媒体、stage/预算越权拒绝；正确两阶段编译确实跨对象 text→image。
3. 真实 private PG/HTTP：安装固定方法→preview 零写→创建原子一个 invocation/plan/outbox→故意丢回应→GET 原语义恢复；同 ID 并发只一组 Run。
4. 实际 AssetSink/AssetLoader：第一阶段候选真实 bytes/SHA，未人审后继零 dispatch；人审消息丢回执恢复只 GET；后继实际 request 带原 bytes 的源映射。
5. 第二阶段模拟外部失败再显式 redo 只增自己的代次；第一阶段及 sibling 字节保持；unknown 禁止新代次。
6. 第二阶段真实测试候选登记后，需要人工 accept 才形成 complete 结果引用包；篡改上游 asset/ref、撤权、来源版本变化均不派发。
7. 不使用外部 provider；若测试需要 provider 行为，仅本地 synthetic httptest transport，明确记录 synthetic，不把测试图当真实生成质量验收。
8. 复用现有 workflow 测试环境，证明同一 ProductionWorkflow 协调两阶段，不另起调度器。独立数据库/测试进程，禁止改 active 8811/5210。
9. UI 及真实用户旅程仍待后续 imagegen 图审、前端接线、Root 浏览器与真实 provider 验收。本轮 handoff 明确 G01 backend kernel 范围，wholeProductComplete=false。
