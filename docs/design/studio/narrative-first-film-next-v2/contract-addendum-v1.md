# 首部叙事短片实施附录 v1

状态：待 Root 审阅的离线接口建议。2026-10-04。未实现、未注册正式 API、未启动下一批构建。

本文件追加于 `contract-draft.md`，不修改已封存合同、图稿或图审记录。视觉结构与交互不变，无须重新生图。Root 已同意两个原则：新短片单步命令按独立类型进入手动恢复；渲染选择真实功能所需的最低版本。下列完整路径、字段和操作清单仍待整份附录审阅后冻结。

产品继续支持起稿的 **1–36 镜**，作者逐项选择制作。四镜、约 15–30 秒只用于本批验收样例，不是产品上限，不得删除多余镜头或统一改成四秒占位。当前 story 候选不得充当正式父版本；必须等待实际发布、固定新的正式父身份后，由 Root 分配源码实施。

## 1. 为什么需要这份补充

固定候选代码审计发现两个明确边界。

1. `useProject.replay` 对旧 `take.select`、`clip.upsert`、`clip.replaceTake` 等普通命令会自动同 ID POST；现有通用 `/commands` 没有这些操作的完整原语义 GET 回执。不能将这条路径称为“关闭重开只查询”。仅在可损坏的本机草稿中标记来源，也不足以防止恢复时落回自动重发。
2. `ValidateRenderPlanIdentityV5` 要求至少一项图片运动。四个真实视频镜头不因此变成 V5；不能添加虚假图片运动、静帧或其他操作来满足版本条件。

审计依据为 `evidence/narrative-first-film-next-v2-code-map-v1/analysis-v2.json`，SHA-256 `a0893f99cb429ef9bcb5c9707408561a3fdcfca1c32de84ea78380cc96eb131c`。该报告是只读代码分析，不替代本批真实媒体、浏览器或恢复验收。

## 2. 共用身份与版本边界

所有新接口位于现有 `/api/v1` 前缀，使用原认证、成员权限、项目、分支和租约规则。下文路径省略该前缀。

`FilmSourceSelectionV1` 是客户端选择的现有对象版本，不是客户端自创的完整故事快照。

```ts
type FilmSourceSelectionV1 = {
  schemaVersion: 1;
  scriptDocumentId: UUID;
  scriptRevision: number;
  originOutlineCommandId: UUID;
  shot: { entityId: UUID; revision: number } | null;
  usage: { id: UUID; revision: number; takeId: UUID } | null;
};
```

服务器验证 script 属于当前 project/branch，起稿命令确实生成该 script；镜头来自当前脚本有效 link/proposal，不能按标题猜测。场次仍属于 ScriptDocument，不新增假 scene 实体。`usage` 仅局部返工等明确使用位置动作需要，必须属于本次 shot，固定 U1，不能扩展为同 Take 的所有使用。

Data 提供 `FrozenFilmSourceV1`。它包含经服务器读取的上述身份、当前来源块/锚点及摘要、源对象修订，以及本次实际消费的引用。Harness 复用此解析规则，不独立定义另一套 script/shot 归属逻辑。固定图像引用至少包含 binding ID/revision、Take ID/revision、Asset ID/SHA/尺寸/格式；声音引用包含 SpeechDocument、segment/content revision、VoiceVersion 和实际送读摘要。

只有本次依赖项进入摘要和预期修订。其他镜头无关更改不应凭空使本次失效；脚本来源、目标镜头、固定图像或对应声句发生相关变化时，明确要求重新核对，不更新旧 Run 的冻结来源。

## 3. Data：只读上下文与单步命令

### 3.1 上下文

建议新增：

```text
GET /projects/{projectID}/scripts/{scriptID}/film-context?branchId={branchID}
```

返回严格类型的 `{schemaVersion:1, identity, source, orderedShots, voice, usages, runs, deliveries, readiness}`。

- `identity` 含当前授权 workspace/project/branch；`source` 为当前脚本修订与原起稿命令。
- `orderedShots` 按当前脚本链接和镜头编号列出真实对象 ID、来源锚、建议时长、候选、固定采用及引用状态。
- `voice/usages/runs/deliveries` 是已有持久对象的索引与当前事实，不产生第二套权威 Run 状态。
- `readiness` 给出有限枚举缺项及对应对象/使用位置，不把文件存在、模型成功或用户播放过解释为叙事满意。
- 未制作、来源变化、尚未审看、媒体不可读、真实时长不足、原结果未知、字幕版本待复核分别表示；不填假时长或假就绪。

该 GET 不生成模型内容、不写业务、不补建声音对象、不自动插入 Clip。

### 3.2 单步预览与提交

建议新增只读计算：

```text
POST /projects/{projectID}/film/step-preview
```

```ts
type FilmStepRequestV1 = {
  schemaVersion: 1;
  commandId: UUID;
  branchId: UUID;
  source: FilmSourceSelectionV1;
  operation: FilmStepOperationV1; // 判别联合，绝不是任意 command 字符串
};
type FilmStepPreviewV1 = {
  request: FilmStepRequestV1;
  plan: FilmStepPlanV1;
  commandScope: CommandScope;
  expectedRevisions: Record<UUID, number>;
};
```

计划固定原 request、服务器解析的来源、规范化后的**一个操作**、读写范围、完整变更资源集合、预期修订与 digest。生成计划不意味着接受业务命令，不调用供应商。编辑操作或来源后旧计划失效；已经提交且未知的原计划仍保留查询身份。

仍使用现有统一入口：

```text
POST /projects/{projectID}/commands
type = "film.step.apply"
payload = { request: FilmStepRequestV1, plan: FilmStepPlanV1 }
```

外层保持原 Command schemaVersion 1、commandId、workspaceId、projectId、branchId、actor、scope、expectedRevisions、correlationId、可选 causationId 和 EditLeases。commandId 必须与 request/plan 一致。服务器重编译并比对计划，在原事务中执行一个现有原语，不信任客户端计划或前端 scope。允许服务器审计、实体更新时间等既有伴随变更，但必须列入该操作完整变更组。

**POST 成功仍返回原 `CommandResult`，不是完整 receipt。** 前端保留 pending，随后 GET 原 commandId，验证完整原语义及结果才退役本机记录。不得再次复现将普通 POST Result 当 full receipt 的错误。

### 3.3 封闭操作清单

Data 先为下列有界动作定义逐项判别联合和独立校验器。表中的旧命令名称表示复用的事务原语，不表示客户端可以任意嵌套命令。

| 新操作语义 | 复用原语 | 必须限制的对象范围 |
| --- | --- | --- |
| 建立制作辅助对象 | `entity.create` | 仅本片明确命名的 audio/character/location；不创建 shot/script，不批量建对象 |
| 固定/确认制作参考 | `reference.bind`、`reference.confirm` | 每次一个绑定；批准图像的固定 Take/Asset，角色和首帧用途明确；不允许 `current` 悄悄转向视频 |
| 采用候选默认值 | `take.select` | 本次镜头或辅助对象的一个 Take；已有 Clip 不变化 |
| 初始化声音、建立声线、保存文稿、采用一句 | `speech.initialize`、`speech.voice.create`、`speech.save`、`speech.adopt` | 每次一个原语；锁定本片 audio entity/document；台词是作者输入，不从动作文字自动提交 |
| 插入或调整一次使用 | `clip.upsert` | 一个稳定 usage ID、明确 track/timeline、固定 Take、源范围和真实时长；新片段 expected revision 为 0；禁止 placeholder 和四秒回落 |
| 替换一次使用 | `clip.replaceTake` | 固定 U1 revision/old Take/new Take/source map；U2、原件、其他镜头/分支不在写范围 |
| 确认叙事覆盖 | `coverage.confirm` | 一个真实 requirement/link 与固定 Take/版本；记录作者决定，不由技术检测代确认 |
| 校正/采用字幕或编辑一条字幕 | `transcript.correct`、`transcript.applyCaptions`、`caption.upsert` | 已确认声音和明确 usage；应用字幕虽可产生多个 Caption，仍只执行一次既有采用原语及其完整变更组 |
| 撤销本流程的一次局部替换 | 现有受保护逆变更逻辑 | 仅此前已接受的 `film.step.apply` 替换操作；固定 originalCommandId/原变更组及当前修订；有后续修改先报冲突，不承诺覆盖撤销 |

清单不含任意 `entity.update/delete`、branch/lease/权限操作、批量剪辑、任意 `command.undo` 或另一份嵌套 `film.step.apply`。需要新增操作时先扩充明确判别联合和真实 wire 测试，不引入通用字符串透传。

这是一条制作旅程中的小步骤，不是“一次生成粗剪”。多个按顺序提交的 clip 命令分别显示已完成、未知和未完成；不得把它们包装成全有全无的原子操作。

### 3.4 完整回执与精确查询

建议新增：

```text
GET /projects/{projectID}/film/commands/{commandID}?branchId={branchID}
```

只查询该路径 project/branch 与当前授权 workspace 下的 `film.step.apply`。不得按全局 commandId 返回其他项目、分支或任意命令的正文。原 actor 是不可变请求字段；客户端恢复要求它与本机原意图 actor 一致。读取不要求当前仍能写入；成员/项目读取权限仍须验证，写入权限变化不能证明原提交失败。

建议 HTTP 200 使用以下严格判别联合：

```ts
type FilmStepReceiptV1 =
  | { kind: 'film-step-command'; schemaVersion: 1; state: 'accepted';
      request: CanonicalCommand; requestHash: SHA256;
      result: CommandResult; recordedAt: string; undoneBy: UUID | null }
  | { kind: 'film-step-command'; schemaVersion: 1; state: 'rejected';
      request: CanonicalCommand; requestHash: SHA256;
      code: FilmDurableRejectionCode; message: string;
      retryable: false; recordedAt: string }
  | { kind: 'film-step-command'; schemaVersion: 1; state: 'not_found';
      identity: { workspaceId: UUID; projectId: UUID;
        branchId: UUID; commandId: UUID } };
```

accepted/rejected 返回完整原 Command，包含 type、ID、actor、scope、expectedRevisions、payload、correlation/causation。仅可排除可续期的 EditLeases；不得排除用户语义字段。GET accepted 返回首次保存的 canonical result，`replayed` 为 false 或按旧省略规则归一为 false；另一次 POST replay 的标志不能覆盖原结果。

前端检查 identity、requestHash、完整 request 和 operation plan；结果必须有正确 branch/head/project revision/event、精确资源集合与 Before/After，拒绝空组、重复、缺少或额外变更。读取 accepted 后本机 retain/cleanup/页面刷新失败仍是“已确认，本机收尾待完成”。

durable rejection 必须在同一 command 身份锁下保存原语义、合法拒绝码和终态，且无业务变更。建议初版拒绝枚举仅 `film_source_changed`、`film_step_conflict`、`film_step_invalid`，由严格 typed 计划验证产生；未知码、格式损坏、权限错误、普通 4xx/5xx 和网络错误均不能提升为耐久拒绝。POST 可返回既有错误包装中的同一 receipt；GET 为恢复权威。

`not_found` 是经过当前 scope 查询、能区分外域身份冲突后的精确查询结果，不是“任何 HTTP 404”。它不是发送许可，也不能导致自动重发。只有用户明确点按原内容重试，客户端再 GET 核对后才可用**同 commandId、同完整原语义** POST；服务器仍以身份锁和幂等语义比较防重复。外域存在、权限不可核验、查库失败分别返回普通 HTTP 错误，不伪造 `not_found`。

## 4. FE：manual queue，不改变旧 primitive

- `isManualProjectCommand` 按 `type === 'film.step.apply'` 识别。即使 film 本机描述丢失、损坏或不完整，这个 type 也不能被自动 replay。
- 复用原 project command journal、sequence、scope/authority 与 prepareCommand 租约；不另建第二个业务命令队列。辅助草稿可以保存显示状态和完整 receipt，不能反向覆盖原 journal 身份。
- 写入前稳定 ID/full request/plan/scope 必须持久保存并读回核对。保存失败禁止 POST；并发标签页按原队列/锁串行，不能各自产生第二份 ID。
- 启动、刷新、重连、关闭重开和“核对原提交”全部只 GET。需要读结果时不获取写租约；拒绝或 unknown 不自动新建命令。
- 如果 pending 和 saved receipt 同时存在，核对完整语义再保留已知 accepted；不能因为 journal cleanup 失败将其降为 unknown。
- 上一步未定时禁止下一步覆盖它。来源失效保留人稿，用户重新核对后产生新的计划；原未知提交仍独立可查。
- 不修改旧 `take.select/clip.upsert/...` 的默认同步策略。制作页复用既有组件时，必须由适配后的单步入口派发，不能表面接入 FilmStudio、内部仍调用旧 generic CommandFn。
- 清除、归档或转交跨 journal 时按已验证的 story 空稿 fork 边界处理。页面标题、阶段 focus、手机 44px 控件沿已图审方案，不增加技术术语到正常创作流程。

## 5. Harness：来源冻结复用原 Run，保留明确准入身份

### 5.1 新的薄入口建议

为避免改变旧 `/runtime/runs` 返回封套，建议专用薄入口：

```text
POST /runtime/projects/{projectID}/film-runs
GET  /runtime/projects/{projectID}/branches/{branchID}/film-run-admissions/{runID}
```

创建请求为 `{schemaVersion:1, runId, sessionId, branchId, source, generation, budget}`。`source` 消费 Data 的同一 source resolver；`generation` 是严格判别联合：

- `direction-image`：一个明确辅助对象，最多一次一个图像输出；首轮两方向是两个明确请求，不暗中倍增。
- `shot-image`：一个已确认 shot，实际支持的单张角色图/其他已实现输入规则。
- `shot-video`：一个 shot、一个批准首帧、实际模型支持的时长/尺寸参数；局部返工还绑定 U1。
- `speech-segment`：一个本片 SpeechDocument 的已保存句段、内容修订、固定 VoiceVersion 和送读摘要。
- `speech-assembly`：已有逐句采用的明确固定顺序与停顿，复用原组装 Run；没有供应商预算支出时如实标注。

具体 media 参数复用现有 adapter 约束，不增加未实现的情绪、重音、多参考、镜头批量输出。旁白文本由作者保存确认。单独视频/声音 Run 的自然异步结果进入候选，不自动选择 Take、插入 Clip 或修改字幕。

POST 202 返回 `{run, admission}`；admission 保存完整原创建请求、requestHash、workspace/project/branch/actor、runId 和 accepted/rejected 状态。GET admission 返回严格 accepted/rejected/not_found，遵守第 3.4 节相同的 scope、HTTP 错误与显式同 ID 重试边界。准确结构和有限 durable rejection 枚举由 Harness 与 Data 在 OpenAPI 联合冻结，不把原通用 RuntimeError 的全部 4xx 都归为终态。

这个入口只做授权、来源/参数冻结、耐久 admission，然后调用现有 Repository.Create/outbox/Temporal。**不创建 film 任务调度器、不扩展 ProductionRoles 为整片自动 video/speech recipe。** 原 Run 的查询、attempts、inputs、取消和结果仍使用既有路由。

### 5.2 结果与来源事实

- 来源冻结包含脚本/镜头/必要引用的真实版本、完整生成参数与预算；同 ID 重试要求完整语义一致。Data 与 Harness 不以客户端传来的摘要代替服务器验证。
- Run 受理后结果 GET 失败，只能显示“已接收，结果暂不可读”，不能降为受理未知。local cleanup 失败亦同。
- provider outcome unknown 依据原 Attempt 的明确 certainty/status；保留原 Run，不换 ID 再调用模型。业务 admission accepted 与供应商结果已知是两件事。
- 旧 Run 未明时禁止“换一个 ID 试试”。用户明确再制作须基于已经明确的旧运行语义；新结果仍是候选，旧资产不删。
- worker 执行前核固定来源与预算，记录所消费输入和候选 provenance。相关来源变化不得静默替换；不需要依赖的其他镜头变化不能扩大失效范围。
- 既有 `/runtime/capabilities` 仍如实代表配置事实。先核 API/worker 同 channel 媒体执行配置，Temporal 健康不能等价于图/视频/语音可用。是否需要最小能力桥必须由实际证据决定，不能为私有环境另建能力系统。

## 6. 渲染联合与固定交付

预演与正式成片均根据当前真实功能选择既有最小适用版本：

| 时间线功能 | renderVersion | previewKind |
| --- | --- | --- |
| 有真实图片运动 | 5 | `program-v5` |
| 无图片运动，有音量包络/淡变 | 4 | `program-v4` |
| 无前两者，有 V3 画面变换/速率等功能 | 3 | `program-v3` |
| 普通真实视频/图片/声音编排 | 2 | `program` |

版本必须是严格联合，不能 `renderVersion:2` 搭配 `program-v5`。重用现有各版编译器和响应，不靠 FE 猜一个版本后自动降级掩盖错误。建议 Data context 给出由实际时间线功能推导的版本提示；读取 render plan 后再以返回的固定版本、完整 planDigest 和来源身份作为实际执行依据。

```text
GET  /projects/{projectID}/render-plan[/v3|/v4|/v5]
POST /projects/{projectID}/render-preview/{previewKind}/prepare
GET  /projects/{projectID}/render-preview/{previewKind}/requests/{requestID}
GET  /projects/{projectID}/render-preview/{previewKind}/tickets/{ticketID}/file
POST /projects/{projectID}/render
GET  /projects/{projectID}/render/{exportID}
```

采用真实图片和试听声音组成的预演必须标明预演；正式可交付检查拒绝 placeholder，不要求通过加假图片运动才能使用播放器。实际视频比计划短、声音比原使用长，必须让作者明确改时长、裁剪或重做，不自动拉伸、定格或截断对白。

继续复用 DeliveryContext/Binding、固定 render source、freeze/seal、原件 SHA/大小检查及可编辑 ZIP。MP4、字幕、封面原图、工程媒体清单都固定到作者核对的版本。普通当前快照 `/export` URL 不能冒充固定交付；整片需要的镜头、人审、声音/字幕版本和未知任务检查补在制作 readiness，不新造导出系统。

## 7. 并行归属与交接门槛

| 负责人 | 最小产物 | 不负责扩展 |
| --- | --- | --- |
| Data/API | 同一 source resolver；film-context、step-preview；`film.step.apply` 单步编译/事务/完整回执；OpenAPI/DTS；真实 PG/HTTP apply/GET/拒绝样例 | 不执行模型；不把多个 Clip 原子批量插入；不新造导出 |
| Harness | 消费上述 source types；film Run 薄入口与 admission；冻结媒体输入/预算；复用 outbox/Temporal/spool；真实创建/GET/unknown wire | 不自动采用/替换/加字幕；不扩展整片计划调度器 |
| FE | 图审各页连续入口；film manual queue、Run client、本机草稿；复用媒体/声音/预览/替换/交付呈现；原身份恢复与真实父组件导航测试 | 不在本机决定权威 Run 状态；不猜来源有效性；不改旧 primitive 自动同步策略 |
| Root/集成 | 固定正式父版本；接口冻结后分配 work 根；真实一镜一句→四镜样例→U1/U2返工→固定交付与重开；记录调用与未成功证据 | 不以模型调用200、单截图或旧样片替代完整实际验收 |

先共同冻结 source/operation/receipt/Run admission/渲染联合的 OpenAPI、DTS 和真实 POST/GET 封套样例，再并行对接。预览变更集合、durable 拒绝和 not_found 的判定须由服务器测试锁定；不能先靠 FE mock 猜合同。

首条纵向闭环只需一个真实镜头和一句声音，但必须包括持久化前失败禁止派发、成功回应丢失后重开只 GET、scope 变更、已接受后本机收尾失败和实际播放。随后扩到四镜验收样例及 1–36 镜数据边界、时长差异、局部返工、字幕与固定交付。

本附录只新增离线文档。Root 完整过审且 story 正式父版本成立之前，不修改产品源码、不迁移、不构建、不调用模型、不执行正式操作。
