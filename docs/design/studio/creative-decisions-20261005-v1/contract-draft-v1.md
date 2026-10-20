# 创作决定与决定权配置：首批合同草案 v1

状态：**待 Root 评审；本轮只有审计和设计，没有生产实现、迁移、界面或服务变更。**

## 1. 结论与基线

PF17 需要补的是有作用域、版本和消费记录的创作决定，不能把已有“采用”“确认”“接管”重新做一遍。建议首批增加有限选项的方向决定、对应的决定权配置和可追溯决定簿，先接既有 ProductionTask 的未派发阶段。

审计基线为 BE731 `.local/backend-build-setting-image-builtin-candidate-v3`，48 个迁移，manifest `26c40a141e2a7ff6b38324b2da11c6b10959bb74fb0c110509d70e65a984af30`；私有 FEv11 `.local/frontend-build-narrative-film-candidate-v11`，1293 个源文件，manifest `7b5eb5c087bf94eaac09b41316e24bf4732053876d12a8bfcd094bf463b8920f`。另审 A G01 WORK `.local/frontend-work-method-invocation-20261005-v1` 的方法制作入口和恢复逻辑，已核其封件 manifest `111c3f9ee03fa35237a5293ac7908ec6c8073a5d67c2880a0afd411517ae7b6c` 的全部 52 项与 WORK、owned 副本均相符。这个候选的能力不冒称已经部署。formal Story FE1128 只作为已封发布基线记录，不用它否定新候选已有能力。

证据编号、文件 SHA256、行号及摘录见 `source-evidence-v1.json`；逐项范围见 `gaps-v1.json`。本轮没有执行功能测试、浏览器验收、模型调用或服务检查；引用既有测试源码只说明已存在的断言，不能当作本轮重跑结果。

## 2. 规范依据

- 主文 PF17.1–PF17.5 要求按事项分配决定权、理解语义要求、改方向、决定簿与经验积累；主文 8.6/8.7 与深设计 3.4–3.6 要求使用同一 PlanRevision、产物、接管和交回机制。[S01, S02, S04]
- 候选选择、固定版本内容审核、外部副作用授权是三个不同决定。选深蓝色不等于批准生成 50 张图；采用 Take 不等于允许发布。[S02, S04]
- 用户旅程要求少量可判断选项、阻塞位置、原采用版本和全部候选保留；返回项目后能看见当前待决项。画布规范要求比较与导航不改采用，局部重新制作只生成候选，保护其他使用位置。[S05, S06]
- 创作决定作为项目权威来源被引用，不能靠聊天摘要或语义搜索猜测；记忆和压缩只引用原件。主体丧失权限后也不能借历史决定重新取得原资料。[S03, S04]

## 3. 当前已经做到什么

| 用户路径 | 实际事实与守卫 | 首批如何复用 | 尚不代表什么 |
|---|---|---|---|
| 素材版本比较 → 设为当前采用；Film 候选 → 明确采用；局部修图对比 → 采用/撤销 | `take.select` 变更本对象 selected Take；既有 Clip 保留固定引用。完整采用回执已有，undo 防后续 generic/Film 同 Take 再采用的 ABA | 决定簿只链接原 Command、完整 changes、目标和 Take，不再建一份采用真相 | 没有“其他未选项均被否决”，不表示外部发布获批 [B01, B02, F01, F02] |
| 简报 → 需求变更 → 逐项接受/拒绝/待定 | `requirement_changes` 保留 base/proposed/impact/decisions；接受逐字段 CAS，新 BriefRevision 保留来源 | 投影原提案与逐项决定，继续走 `brief.change.decide` | 没有通用问题/候选/决定者权限/重新讨论条件；改 Brief 不自动重做已有作品 [B03, F03] |
| 参考 → 确认、否认、解除；Film → 停用某条参考 | `reference.confirm` 对明确 binding 保存 confirmed/rejected；确认重核来源，否决保留原绑定 | 把该原件作为“此目标已否决参考”事实链接；重新启用仍走原命令 | rejected 某 binding 不等于否决所有类似风格或全项目人物；removed 也不能伪装 rejected [B04, F04] |
| 身份/状态资料 → 确认固定版、撤回；资料字段 → 锁定 | 版本确认与草稿分开；`constraint.set` 已支持实体 title/content/properties 和校验过的资料字段；实体更新实际拦截锁定字段 | 把确认/撤回/保护作为领域事实投影，保留原命令与锁版本 | 不新增同义 ContentLock 表；字段硬锁不意味着模型能可靠锁住像素/表演 [B05, F05] |
| 制作计划 → 人工接管 → 编辑同一对象 → 交回真实候选 | Production 保存 HandoffPackage、actor、generation；交回校验真实 refs/当前版本，缺料保留 human_owned；旧代次回调保留历史 | 原 takeOver/return 继续使用，不新增调度器 | 没有按事项的三态决定权配置；取得编辑租约也不是创作决定 [B06, B07, F06] |
| 原任务 → 暂停、继续、取消、补材料、改目标 | Run inputs 有 messageId/expectedPlanRevision/received/applied；旧版输入 superseded；固定媒体/提案入口限制改原语义 | 新决定复用安全边界和原任务导航，不以聊天消息代替回执 | `waiting_approval` 枚举不是可用的完整 Approval 产品；前端明确无网页批准动作 [B08, F07] |
| G01 方法 → 核对候选 → 确认阶段 / 只重做该阶段 | 固定方法、真实材料、stage/task/run/generation；accepted 上游不可变，unknown 不 redo/accept；完整 input GET；确认只加入结果包 | 决定簿链接 `skill_invocation_selected` 和原 input receipt | 无独立创意拒绝；新草稿不是旧任务终止证明；不能注入决定改变已冻结 bindings [B09, F08] |
| 固定交付 → 指定审核人审阅 | reviewDecision 校验指定审核人，绑定 reviewedRevision；交付封包另有固定文件/Brief 检查 | 决定簿只链接固定审核决定 | 不能把 CreativeControlProfile 或选择候选当作这次交付的审核/分发许可 [B10] |
| G05 来源记忆 → 绑定已否决参考 → 查询 | `rejected-reference` 必须真实当前 rejected、版本/hash/目标匹配；不能把自由 value 提升为正史 | 新决定将来可增一个明确来源 resolver；当前不捏造来源类型 | 现 G05 不是通用 CreativeDecision，sceneIds 也不是故事世界时钟 [B11] |

## 4. 真正缺口与首批范围

### 4.1 首批闭环

1. 在某个**尚未派发的 ProductionTask** 中建立一个有限选项问题，例如“这个画格用哪种配色”。用户看到目标对象、固定计划版本、2–8 个选项、引用的真实证据、每项影响及无可靠估价时的未知值。
2. 用户明确选择、逐项否决、稍后处理、转交给另一位当前有编辑权限的人，或作废这次问题。未被选中的选项默认为“未选”，不能自动登记为“否决”。
3. 选择只产出方向决定。若计划已经有合法生成授权、剩余预算与依赖，现有工作流可在下一安全边界继续；否则停在现有阻塞点。**答复不增加 budget，不改 AllowGeneration，不授予 tools，不自动采用、不发布。**
4. 决定被实际编译进哪次子 Run/Attempt 要有不可变 pin。当前计划、目标或相关保护条件变化时，不沿用旧答复。用户回到原任务能查同一问题、答复及生效范围。
5. 项目决定簿把新方向决定与既有采用/Brief/Reference/资料确认/阶段确认/审核按真实来源汇总。首批只提供这些受支持的来源，不把任意历史日志解释成决定。

### 4.2 明确留待后续的范围

- 自然语言“更纪录片一点”自动拆成维度、跨五镜的方向影响工作台、投入/追加费用完整预测、质量投票仲裁、CreativeLesson、跨项目 TasteProfile、故事世界时钟。
- 首批不改变 G01 Skill 的已冻结标量输入或上游已确认内容；想换其方向仍按新 Invocation 或已支持的未确认阶段 redo。将来要消费决定，必须在 Skill 定义中声明来源槽并固定新版预览。
- 首批不提供模型临时发起付费小试、自动选择 Take、改时间线、跨项目读资料或发布。已有业务路径照旧。

这些仍是产品承诺的待完成项，不能把此切片通过写成 PF17 完整交付。

## 5. 版本化模型草案

以下是待评审字段，不是当前 API。所有 ID 使用稳定 UUID；未知字段、重复键、非法 null、越界集合一律拒绝。不要把任意 JSON goal patch 作为执行载荷。

### 5.1 CreativeControlProfileV1

```ts
type CreativeControlProfileV1 = {
  schemaVersion: 1;
  id: UUID; revision: number;
  scope: { workspaceId: UUID; projectId: UUID; branchId: UUID;
    planId: UUID; taskId: UUID; entityId: UUID };
  matter: 'visual.palette' | 'visual.lighting'; // 首批闭合集合
  mode: 'autonomous' | 'offer-options' | 'human-required';
  deciderId: UUID;
  selector: null | { kind: 'declared-default'; optionSetDigest: SHA256; optionId: UUID };
  createdBy: UUID; createdAt: ISODate; supersedes: null | { id: UUID; revision: number };
};
```

- Profile 只定义谁处理这一事项。实体是否可编辑、任务是否可生产、预算、方法 grant、审核人资格由原规则决定。
- `human-required` 仅指定当前人可以选择/逐项否决；可暂缓/转交，但转交给算法须另作明确 Profile 新修订，不能普通“交给你”绕过必需人选。
- `offer-options` 只能给建议并等待明确选择或合法委托。首批不靠计时器自动挑推荐项，也不为展示选项调用 provider。
- `autonomous` 首批只支持**作者已声明并审阅的确定性默认选项**。必须同时匹配冻结的 optionSetDigest、当前约束、无有效否决；不支持则返回 `CONTROL_SELECTOR_UNSUPPORTED`。模型推荐/评分不是 selector。没有默认不偷偷取第一个。
- 首批不做项目/任务/对象多层继承，避免冲突优先级失真；只有上述精确 scope。无 Profile 的旧任务保持原执行行为。修改 Profile 不能追改在途请求，不移除原 RequiresReview。

### 5.2 CreativeDecisionRequestV1

核心字段：`id, schemaVersion, revision, scope, planRevision, taskGeneration, childRunId, targetRevision, profilePin, matter, question, options, recommendation, affectedTargets, protectionPins, createdBy, createdAt`。

- planRevision 明确属于 `production_plans.revision`；不能与 child Run 自己的 planRevision 混用。taskGeneration 和 childRunId 同时固定。
- 每个 option 为 `{id, label, description, value:{key,value}, evidenceRefs[], impact}`；值限闭合 matter 的字符串选项，没有 commands/tools/权限字段。evidenceRefs 为可解析的对象/资料版本、Asset+SHA、Take 或原决定引用；不能只交任意 URL，服务端不抓取它。
- impact 至少列出受影响未派发 task/目标、保持的兄弟对象、所需能力，以及 `additionalGeneration` 的确定值或 unknown。不能根据相同文字假定重做费用为零。首批所有方向答复本身 `providerCalls=0`。
- recommendation 可为空；非空包含 optionId、提出者身份（用户/方法声明/系统规则）、理由、证据；不成为人为已确认事实。不记录原始 reasoning chain。
- 一个 request 可有多个历史回答事件，但最多一个当前有效 resolution。请求一经发布，问题/候选/影响/固定 scope 不可原位改写；更改创建新 request，指向 supersedes。

### 5.3 CreativeDecisionV1 与回执

`CreativeDecisionV1` 保存 requestId/requestDigest、来源 Profile pin、actor、`human|declared-default`、选择 optionId、显式 rejectedOptionIds 与逐项理由、固定 scope/plan/task/target pins、生效状态、替代/撤回关系、消费 Run/Attempt 引用。

拒绝必须标明适用范围和重新讨论条件。首批范围仅本 branch/object/matter 和该固定选项集；不能扩张成所有相似颜色、所有镜头或其他项目的禁令。用户可以明确重新讨论，形成新事件及新 request，不删除旧否决。变更了选项集后只能说明需重核，不能把旧否决静默映射到“语义相似”的新项。

request 状态为 `pending | deferred | resolved | cancelled | superseded`。`delegated` 是带前后负责人及权限核验的事件，仍 pending；`resolved` 是决定已记录，另有消费状态 `not-consumed | consumed | invalidated`，不能冒称业务结果已采用。撤回只能影响尚未提交的新消费；已发 provider、已登记候选和已采用版本保持原来源，需要原业务命令另行处理。

答复命令携带 `messageId, requestId, expectedRequestRevision, expectedPlanRevision, expectedTaskRevision, expectedProfileRevision, action`。action 互斥为 `choose | reject-options | defer | delegate | cancel | reopen`，每种闭合字段。若 reject 完全部候选，保持 pending 并明确需新选项，不回退旧默认。

必须落完整 Go canonical 原串及 SHA256，排除仅传输的 lease proof，不排除任何业务 scope、option、reason 或版本。GET 单条回执为 `accepted | rejected | not_found | legacy_unverifiable`（最后一种仅用于实际导入的旧记录），含原请求、原串、hash、当前记录身份、effects 和 errors。服务端暂时失败返回 503，不能持久化成业务拒绝。`not_found` 只证明这次可见快照没记录；显式重试仍用完全相同原 ID/原内容和数据库幂等锁。不能以最近 50 条 history 或画面状态代替回执。

## 6. 旧计划、竞态和调度边界

1. 使用现有 project/Production/Run 锁序，不新增后台轮询器。并发回答同 ID 同请求只落一次，不同原串为冲突。不同人同时答复由 revision CAS 产生唯一结果。
2. 每次读列表显示实际有效性；GET 不推进执行。新计划修订、任务改代次、目标或保护原件变更后，旧请求显示 superseded/invalidated。旧答复即便到达后台也不能推进新计划。
3. 唯一生产接入处是在原 `ProductionReconcile` 挑选未派发任务时核对新 opt-in 决定要求。缺答复只阻塞对应 task，不阻塞无依赖兄弟。用当前既有状态和明确原因表达待决定；恢复时只重新核验该原因，不能解除作者暂停、接管、预算耗尽等其他阻塞。
4. `PrepareAttempt` 仍是最终准入守卫：实际编译上下文与 decision/profile/source pins 一致，权限、Brief、预算、来源、unknown attempt 仍单独检查。不允许“显示通过但发出前过期”。已派发请求永不重写，迟到结果保留旧 generation、不能自动采用。
5. 决定的字符串放入受控用户输入段，记录来源；不能注入 system/tool 权限。事实、硬约束和字段锁优先；互相冲突时显示冲突，不用模型多数票覆盖。
6. Profile 调整、答复、改计划与忘记相关资料并发时，统一锁序并核 current epoch/revision。新 Attempt 不能带被撤回或来源已删除的决定 pin。

## 7. 权限、删除和可解释读取

- 每次创建/修改/回答/消费重核当前 membership、branch/目标可见性；首批只有 owner/editor 可写，普通查看者只读。答复人须等于当前 decider；代理人变更必须由合法主体明确登记，不能客户端填写别人的 actorId。
- 被移除成员不能查询原请求、决定中的私有证据或扩大读取范围；列表按实际 scope 过滤，不能“先取全部再前端隐藏”。历史系统归档保留审计必要元数据不等于对原用户继续开放。
- 决定簿引用领域原件，原件不存在/无权限/已遗忘时返回受限占位，不泄漏完整原文。来源删除/遗忘还要失效缓存、后续 Prompt/MemoryRetrieval/ContextSnapshot 的载荷，不能只删列表行。
- G05 如在后续接入 `creative-decision` source，必须解析实际当前有效的决定，包含 scope、version、hash、原证据，不允许自由 value 冒充；UseMemories 开关不被暗改。首批直接绑定任务决定的消费记录与可选长期记忆分开。
- 决定簿不重建旧人类意图。导入或分支复制保留历史来源并标记 historical，不自动把他项目的确认人、控制配置、否决范围或审核授权带入当前执行。

## 8. 最小用户路径与确认内容

| 场景 | 可见与建议 | 明确的人类动作 | 可自动执行的范围 |
|---|---|---|---|
| 开始这一步前有配色问题 | 当前对象、候选、推荐理由、保护项、阻塞步骤 | 选某项；逐项否决可另写理由 | 已配置合法 declared-default 时只写该有限方向决定 |
| 选择后原生产授权仍有效 | “方向已保存，将用于尚未发出的任务 X”；原采用保持 | 已合法授权的普通制作不重复弹审批 | 原授权 ∩当前权限 ∩剩余预算下继续原未派发阶段 |
| 想多做 20 个试样 | 标为超出本次预算；保留现选择 | 走现有新任务/预算准入 | 无隐式扩大 |
| 计划已变化才回答旧问题 | 原问题和回答历史，说明新旧 PlanRevision | 打开当前问题，重新核对 | 旧回答无执行效果 |
| 暂时没决定 | 显示本任务待处理和无依赖兄弟进度 | 稍后处理/明确转交当前有权成员 | 不按超时默认同意 |
| 接管后手工完成 | 使用原 HandoffPackage 与实际候选 | 原 takeOver/return 命令 | 保留旧产物，验证后只恢复原支持范围 |
| 否决参考或采用成品 | 指向原领域命令与结果 | 使用已有 Reference/Take/Review 操作 | 决定簿只建立可查投影，不再执行一次 |

UI 后续须先图像设计、Root 评审再开发。优先嵌入原 ProductionStudio 的任务详情和项目决定簿入口，不在每个工具旁增加平行聊天面板。主操作用“选择这个方向”“稍后决定”“转交决定”，来源/版本在展开信息中；未知状态主操作为“核对原决定”。

## 9. 建议实现接入点

| 区域 | 最小改动 | 明确边界 |
|---|---|---|
| `internal/domain` / `internal/harness` 新 creative_decision types、validation、repository、http | Profile/Request/Decision 严格类型、原串回执、投影列表和范围 resolver | 不修改现有原件的身份模型，不用聊天消息表充当决定库 |
| 一个增量 migration（编号实施前确认，054 已由 G06 使用） | profile修订、request/decision事件、完整receipt；可合表，不要求每个概念独立表 | 不在本设计阶段占号，不回填伪造老 canonical |
| `production_types.go` / `production_repository.go` | 新 opt-in 有限问题声明，原 create preview 固定目标与选项 | 老任务和 Skill Invocation 不自动加入 |
| `production_activities.go` / `repository.go` / `activities.go` | 原安全边界与最终 Attempt guard、来源 pin、受控内容段 | 无新 scheduler，无额外 provider 请求；与 G06 锁序逐片合并 |
| `internal/httpapi/*openapi.go` +统一生成 DTS | 新路由、闭合 union、真实 JSON wire | 不覆盖 legacy route schema，不让 FE 手抄类型 |
| 新 `creativeDecisionProjection` | 只读引用 Take/Brief/Reference/details/stage/review 原件 | 无作用域不明的全项目日志拼接，不回填“拒绝理由” |
| FE 后续独立 WORK | 原任务内待决定/历史/原ID恢复；决定簿 | 设计先评审；本轮不写 UI |

建议 HTTP 路径族为 scoped `/projects/{projectID}/creative-decisions?...branchId`、单 request、单 receipt；所有路径是草案，Root 评审后再冻结。命令处理可复用现有 Command 事务，但必须显式增加该新族的完整 canonical 持久化与 GET，不能误以为 `command_request_json` 现在支持全部 command。

## 10. 首批必须通过的验收

1. 两个不同问题、不同 branch、不同 object 不串；viewer/已撤权 actor 不能写或看到私有证据。
2. Choose/reject/defer/delegate 各 action 的严格字段、选项集合、理由、作用域与固定版本有真实 PG+HTTP wire。
3. 同 ID 并发只落一次；同 ID 改内容拒绝；成功 POST 丢回包后 GET 恢复原串、hash、effects；临时数据库故障无 durable reject。
4. 同问题两人抢答只有一个有效结果；Profile/task/PlanRevision 在答复前后变化均无法推进错误版本。
5. 旧 plan superseded 后答复、旧 generation 迟到回调、已采用后的旧默认选择都不覆盖新工作；无关 U2/兄弟 task 完全保持。
6. autonomous 仅实际声明默认可用；无默认、默认已否决、选项集或保护变更阻断。Profile 对已锁定文案无写权限，对模型费用、tools、跨项目读取、发布无授权作用。
7. 当前合法普通制作在选择后可继续原阶段；超预算/无权限/unknown external 仍被原准入阻断；不额外询问已授予的同一普通权限。
8. 被拒方向只影响精确适用范围；未选不等于拒绝；重开有明确新事件；branch导入只带历史证据。
9. 原领域采用/Brief/Reference/资料锁/Review/G01通过原入口产生后，决定簿与原件身份和状态精确对应；无原回执不能编造完整成功证明。
10. 忘记/删除证据与准备 Attempt 并发；新调用不能使用已失效载荷；历史记录可解释但无权限者不可读。若 G06 已合入，实际验证压缩/恢复引用同一决定 pin，不重复授权。

## 11. Root 评审建议

建议批准第 4.1 节的 Production 有限方向选择闭环与决定簿投影作为首批，保留第 4.2 节为明确未完成。具体 matter allowlist、默认选择规则和存储路由在编码前冻结。合同通过仅允许进入实现，不提升 PF17 为完成，也不改变 formal 发布证明。
