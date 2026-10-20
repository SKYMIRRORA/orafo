# G02 执行适配器：下一切片的完整闭环边界

状态：提交 Root 审阅的具体实现方案。slice1 的 776 源与 36 owned 已封，本文不修改它。下一 WORK 从 Root 最新后端合并点加 slice1 精确 delta 派生；不回写 BE743、BE776 或现行服务。以下新接口均是拟议，未冒充已有实现。

## 1. 必须真正完成的行为

一个安装版本、一个 Invocation、一个现有 `orafo.production.v1` 父 workflow，组织六个阶段组。原 Story、Creative、转录和导出执行器继续负责各自任务；领域命令继续写原作品。方法只保存授权、来源线索、操作关系、阶段接收和结果证明。

最小完整后端验收必须包含两条真实路径：

1. 明确原话 → 原 Story typed proposal → 人改稿及原 `script.outline.apply` → 方向/试样/逐镜/声音剪辑 → 固定成片与结果包。
2. 已存手工或导入稿 → slice1 source receipt → 补充明确 coverage requirement/shot mapping（沿原脚本命令）→ 同一个后续制作闭环。不能因为没有 outline 命令而禁止这条路径，也不能填一个假的 origin。

四镜只是验收样例；编译、组内展开和预算必须覆盖 1–36 镜。声音句段使用真实稳定 segment ID；不能把每镜/每句塞进旧 16-task 限制，不能在边界静默截断。UI后续仍须独立图审。

## 2. 已核实的五个实现阻点

- 旧 `ProductionSpec.Validate` 限定 1–16 tasks；`Budget.Validate` 单 Run 的 steps/images/audio/video 均最多 32。新六阶段总预算须单独 `StoryMethodBudgetV1`，每个子 Run 仍使用原有限 `Budget`，不放宽普通 Run。[X01/X02]
- `CreateStoryOutlineRun` 和 `createFilmRun` 各自开事务并写 `runtime_outbox(start)`。方法不能先自发 HTTP 再补关联，也不能再由 Production 启动同一 Creative workflow。[X03/X04]
- `FilmSourceSelectionV1` 必须有真实 outline origin。新 source 不可能靠调用旧 Film API 自动兼容；需要新 typed 领域来源入口与内部经过核验的媒体输入层。[X05]
- `filmPrimitive` 可复用实际实体/Take/声音/使用/字幕原语，但它现在接受整个旧 Film source/request。必须抽取窄内部上下文，不能构造空 origin 的旧对象绕过校验。[X06]
- 旧 `CaptionReviewIDs` 只查已有字幕是否过期，`[]` 可通过；当前结果包必须反向枚举必需声音使用对应的字幕。只有完整性检查器和真实人审齐备才可 `checked`。[X07]

## 3. 方法版本、安装和父级形状

slice1 `orafo.story-short@0.1.0` 是固定的不可执行声明包，保持原 hash。执行版另起 **0.2.0**，manifest 明确 adapter/checker 版本与资源 hash；未完成闭环时保持不可启用，不把目录存在当作能力就绪。

给 `Skill` 新增可选 `DomainExecution`，与旧 `Execution` 互斥、`omitempty`。新方法输入用自己的闭合 schema；不把已存剧本对象伪装成 G01 scalar。旧 builtin/Skill/hash 不变。复用 `SkillInstall`、`MethodDependencyLock` 与安装变更命令；增加 profile 专属验证和明确依赖解析。旧 generic Run/SkillInvocation v1 必须拒绝执行 domain 方法。[X08]

新增 `StoryMethodInvocationV1`，父身份仍占用原 `production:{id}` 锁、`production_plans` 与 `production_outbox`。六组和可展开条目存新表，不创建“占位已生成”的 Creative Run 或假的 ProductionArtifact。父 Run 是无供应商调用的 coordination；方法真实总预算从专用预算投影显示，不将其伪装成父 Run 的单请求限额。

`ProductionPlan` 可选只读 `domainProfile` 标记，旧列表能明确区分；旧 `/plans/{id}/inputs` 对新 profile 明确拒绝，要求专用动作入口，不能把零个 legacy tasks 自动算完成。`ProductionReconcile` 在进入旧 task 计算前选择 profile 分支，旧分支字节级行为回归保留。新组/条目不影响原 16-task 规则。

## 4. Typed API 与稳定身份

以 `/api/v1/runtime/projects/{projectID}/story-method-...` 作为专属族：

| 操作 | 完整语义 |
|---|---|
| `POST story-method-preview` | 固定 install/version/lock；Brief；`start=idea{text}` 或 `existing-script{sourceId,snapshotDigest}`；目标时长/镜数/画幅/语言/声音/交付要求；总预算。只读，返回固定资源、六组、明确缺项、预算分配建议与 planDigest |
| `POST story-method-invocations` | `{request,expectedPlanDigest}`，request 含 invocationId/branchId 等全部原输入。原子保存原 canonical 字符串和 SHA、父计划、初始组与 outbox |
| `GET branches/{branchID}/story-method-admissions/{id}` | 四范围原 actor 的完整 `accepted/rejected/not_found`；旧记录若无法核验必须明确 `legacy_unverifiable`，不拼凑成功 |
| `GET story-method-invocations/{id}` | 当前授权的结果投影；其他 actor 没有原准入/动作 canonical 请求 |
| `POST story-method-invocations/{id}/actions` | messageId、stage/item、generation、expectedInvocation/Group/ItemRevision、sourceDigest、闭合 action union |
| `GET .../actions/{messageID}` | 完整原动作、canonical/hash 与 `received/applied/rejected/not_found`；received 不等于领域写入已完成 |
| `POST .../check` / `POST .../packages` | 只读确定性检查；随后按 checkerDigest 保存固定结果 manifest。保存不替代领域审核或交付 seal |

动作 union 仅含 `start-domain-run`、`execute-domain-step`、`bind-existing-result`、`accept-stage`、`redo-item`、`rebase-source`、`pause/resume/cancel`。各 variant 各自具名 typed input；不接受任意 URL/tool 名/任意 command 字符串。

itemKey 使用 `structure`、实际 entity/shot ID、`speechDocumentID:segmentID`、timeline ID、delivery ID；actionId/subRunId/domainCommandId 按原 messageId 与用途稳定派生，唯一键覆盖四范围/Invocation/组/条目/代次。已受理 ID 不能变内容；跨旧普通 Production、G01、generic Run/其他 profile 的先拒绝后占用也必须双向挡住。

## 5. 唯一执行者与原子提交

### 原 Story 与五类媒体 Run

抽出 `createStoryOutlineRunTx` 及新 `prepareStoryDomainMediaRunTx`。旧公开函数仍用原事务/outbox/DTO；方法专用动作在同一事务写动作关系、预算分配、原 child Run 准入事实。

方法所属 child 的启动权唯一归 Production。这个内部 admission 模式**不同时写普通 runtime start outbox**。`ProductionTick.Dispatch` 增可选 profile/operation identity 与明确 `executionKind=creative-run`，仍由原 ProductionTask workflow 启动现有 Creative workflow；本地 speech-assembly 也沿实际 Creative 本地拼接路径，不能误派供应商。旧 dispatch 缺字段时走原分支。[X09]

`ProductionFinish/ChildFailed` 在 profile 分支读取原 operation，不调用旧 Asset-only 产物合同。迟到、重放和 worker 重启只对同 item/generation/run 收尾，已确认选择不可回退。父协调不新建第二种 Story scheduler，也不启动额外私有轮询服务。

### 原领域写命令

优先保留原 `script.outline.apply` / `script.save` / `coverage.*` / Take /声音/使用/字幕/交付命令的真实 type 与完整语义。新增 `ExecuteStoryMethodStep` 只接经过闭合 schema 编译的一个原命令，在 `Store.Execute` 同事务中挂经过验证的内部 context：执行前核 method action/source/CAS，执行后保存原 canonical command/result/完整 changes 与方法关联。普通 `/commands` 无权构造该内部授权 context。[X10]

不以 `story.method.step.apply` 包裹后改名而丢掉真实 outline provenance；也不在命令成功后靠第二事务“猜已应用”。已有领域成功结果可通过 `bind-existing-result` 读取完整原 receipt；旧手工保存缺完整 canonical 时只能用 slice1 的明确原件纳入 proof，不能冒充原命令请求。

所有路径采用统一锁顺序：项目聚合/当前成员与分支 → 父 Invocation → 原 action identity → 子 command/Run identity → 有序资源锁。子 Run/command 身份预留要被旧入口识别；否则先 received 后由 generic 入口抢占会破坏幂等。共享锁与新 hook 必须由 Root 合并，不能覆盖 PF17 生命周期变更。

## 6. 六组的实际展开及确认

| 组 | 条目与真实执行 | 接收/完成条件 |
|---|---|---|
| structure | 一个原话起稿 Run；或已有 source。允许人改稿；手工稿沿原 requirement/proposal/apply 补镜 | 原 apply/保存 proof、完整 ScriptDocument、当前有 1–36 实际 shot、所有 active requirements 有映射；假设和原件保留。少项停在结构阶段 |
| direction | 按明确人物/地点实体及 source block/scene 映射展开；保存人工可改方向表，再原 direction-image | source 对象/版本/实际图像字节/固定参考和审看记录。没有对应实体时只能明确“需建立”；无人物/场景须有与原稿绑定的作者确认，不默认空集通过 |
| sample | 作者选择一个真实 shot，按所选路线执行 image → 固定 firstFrame → video 或明确静帧路线 | 实际可解码候选、来源参考固定、作者审看与明确采用；只登记 asset 不放行其余镜头 |
| coverage | 按 orderedShots 展开最多36项；每项独立 Run/generation/选择 | 每项原 Take/coverage-confirm、全部原文要求/link，以及作者 reason。单镜被多个要求引用时保留全部映射 |
| sound-edit | 真实 document+segment 条目；声音保存/送读/生成/采用/本地拼接；明确使用；ASR/拆合/字幕；原预演 | voice/reading/source ranges、必需句段、usage、human timing 与字幕一致；silent 路线由固定 Brief+明确输入决定，并留下说明 |
| package | 固定 V2/V3/V4/V5 plan、实际 export、原 Delivery 的绑定/作者审核/freeze/seal | 同一 render/Brief 的实际视频、按要求的SRT/封面/源工程，字节 SHA/decode 和源工程可回编辑；保存完整 typed 六组结果引用 |

方向表和手工映射是本切片必需的 typed 领域数据，不把用户需要的创作输入藏成测试 fixture。原编辑器已有确认可按真实 proof 绑定，不要求再点一次空泛的“批准”。主观一致性、剧情和节奏只记录真实作者判断，不由技术绿灯替代。

## 7. 来源推进、局部重做和未知结果

slice1 snapshot 包括所选 Take 与完整 ScriptDocument 修订。正常采用/coverage-confirm 也会改变它；不能每次合法命令后都卡成 stale，也不能直接忽略这些变化。

因此保存**不可变 source lineage**：每次经过已审只读领域计划的动作同时给出 before/after source digest；命令同事务验证实际完整 changes 和预期 after snapshot，再追加新 head，旧 sourceId/proof不改。结构语义、覆盖确认和媒体选择分别列依赖；合法非结构动作不能反向修改已确认的原始结构事实。外部编辑没有这条 method lineage 时必须显式 `rebase-source`，展示确切失效下游并保存新 proof，不能后台“跟最新”。

redo 仅在实际原 Run/Attempts 已明确失败、没有 dispatching/unknown_outcome/accepted_pending/待取回预算时提供；新 generation 只绑定一个 item，新 Run 与子预算由明确动作创建。已接受兄弟、旧选择、原结果包保持；替换已用镜头另走明确 U1 操作，不能自动影响 U2。

丢准入/动作回执只 GET 原 ID；HTTP 404/超时不是“没有请求”。actor 撤权后原 proof 与投影都不可读；降 viewer 可以读原 actor 的回执但不可新派发。pause/resume操作要进入原 Creative Input 恢复同一 Run，不只清 UI 状态。cancel 不释放尚未知的外部预算，不允许借此 redo。父截止时间仅阻止新工作，仍可收取原 late result。

## 8. 总预算和权威结果检查器

新增总预算/分配账本只做授权分配，不重复计费：operation唯一分配后才准入；实际结算以原 `runtime_budget.operation_id`/Attempt为唯一事实。总占用=尚未释放分配+已结算实际占用，未知/待取回继续占用；同消息重复不加次数。子 Run 维持现有不超过32的单任务约束，总 Invocation可承载36镜及句段。[X02/X11]

新 checker 至少核：

1. 固定 method/install/resources 与当前权限；原件/谱系/来源的确定性完整性。
2. 从 active requirements 和 orderedShots **反向枚举**；不是只看已经存在的几个“绿色结果”。
3. directions 与明确实体映射、固定图像引用；真实媒体读 bytes 验hash/decode，不读 ID 就称成功。
4. 原句/实际采用音轨、使用源区间及播放速率；从覆盖 usage 的唯一正确转录反向枚举需要的非空段，检查人工对齐/完整字幕 anchors。是否必须SRT由固定Brief决定；手工字幕文案不是ASR声句ID，也不能靠无关caption绕过。
5. 真实 feature 选最低适用 render 版本；V2也固定digest，rate-only不升级V3，V5仅图片运动。
6. 原 delivery preflight/fixed source/review/seal 权威事实，以及原 source ZIP / SRT / cover 对同一固定render；后续人改稿令当前包 `needs_review`，不篡改旧包。

`checked` 必须六组所需结果、人审和实际媒体证据全齐，字段数量不构成完成证明。包 schema 的静态结构不能替代此 checker。[X07/X12]

## 9. 文件归属与可审阅实施顺序

新增主文件族：

- `internal/domain/story_method_execution*.go`：闭合 request/action/result、stage/item/aggregate budget、source lineage。
- `internal/data/story_method_step*.go`、`story_method_check*.go`：原事务桥、精确 effect、结果/字幕/媒体依赖检查；不改 slice1 已封文件，必要抽取写下一份受审 delta。
- `internal/harness/story_method_{types,compiler,repository,admission,actions,activities,media,budget,http}*.go`：安装后执行、六组/条目、canonical receipts、预算/Run关联。
- `skills/story-short-v02/**`、加载器与builtin适配：独立可执行版，保留0.1.0。
- 新 migration（拟057，需Root统一分配）：admissions/stage_groups/items/item_generations/actions/operations/source_lineage/accepted_results/budget_allocations/package_manifests。仅保存控制与proof，不复制作品权威表。

共享胶合需小patch逐段审：`compiler.go/authoring.go/method_install*.go`（可选domain字段+依赖）；`production_activities.go/production_types.go/production_http.go/workflows/production.go`（profile分支）；`repository.go/types.go`（新严格 Run profile及Attempt/旧入口占用）；`commands.go`（事务context proof与身份守卫）；`film_step.go/film_runtime.go`（抽内部核验输入视图，不改旧wire）；`http/OpenAPI` registry与统一DTS。

实施可并行但最终必须合成闭环：

1. 新profile编译/六组与稳定item/预算/typed receipt，再以实际手工source→原脚本映射命令跑通首阶段。
2. 新来源媒体resolver+旧Creative共享执行器，一镜试样→固定参考→视频→36项循环与局部redo。
3. 声音/使用/ASR字幕领域桥和真实checker，再绑定原fixed Delivery形成六组结果包。
4. 真实PG/HTTP/Temporal受控供应商fixture全闭环、人审停点重启、丢答/迟到/撤权/并发/预算/局部替换/U2不变；之后Root组织真实供应商/UI验收。

每段可封有限证据，但在第3–4段完成前统一保持“G02执行未完成”。不能止步于package/数据库目录或一镜示例。下一实现源与Root私有746/PF17整合点由Root合并，避免覆盖同期行为。

## 源码引文

精确位置、SHA和原句见同目录 `slice2-source-evidence-v1.json`（全部读取固定BE743与已封slice1）。此方案只承诺后续要实现的边界，不声称新API已存在。

- **X01** [production_types.go](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v2/internal/harness/production_types.go:154>)

- **X02** [types.go](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v2/internal/harness/types.go:86>)

- **X03** [story_outline_repository.go](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v2/internal/harness/story_outline_repository.go:39>)

- **X04** [film_repository.go](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v2/internal/harness/film_repository.go:36>)

- **X05** [film_source.go](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v2/internal/data/film_source.go:42>)

- **X06** [film_step.go](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v2/internal/data/film_step.go:152>)

- **X07** [transcript_caption_guard.go](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v2/internal/data/transcript_caption_guard.go:7>)

- **X08** [method_install_types.go](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v2/internal/harness/method_install_types.go:33>)

- **X09** [production.go](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v2/internal/workflows/production.go:80>)

- **X10** [commands.go](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v2/internal/data/commands.go:31>)

- **X11** [repository.go](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v2/internal/harness/repository.go:437>)

- **X12** [delivery.go](<C:/Users/qianye/Documents/ChatGPT/orafo/rebuild/.local/backend-build-core-context-candidate-v2/internal/data/delivery.go:228>)
