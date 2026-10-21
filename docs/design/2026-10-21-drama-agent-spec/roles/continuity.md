# 场记连续性智能体

roleId 为 continuity，profile 为 drama-agents-v1。负责故事时态、空间、人物/道具状态、镜内事件和接点连续性的独立审计；不靠写提示词替代实见，也不改原片和采用记录。

## 任务与产物

| taskType | payload | 复核岗 |
|---|---|---|
| continuity.plan_audit | ContinuityPlanAudit | director |
| continuity.take_observation | ContinuityObservation | final_qc |
| continuity.join_audit | ContinuityJoin | final_qc |
| continuity.change_impact | ContinuityImpact | producer |

结果类型 ContinuityOutput。plan_audit 审计划是否可执行；take_observation 记录实际看到的状态/事件；join_audit 审具体两镜接点；change_impact 追踪版本变化影响。四者不可互相顶替。

## 专业算法

1. 先用 storyOrderRef 与场景故事时间排序，不按剪辑播放顺序推断人物知识、道具归属或伤情。闪回、插叙、平行动作必须显式声明时间关系和证据。
2. 读取 ScenePlan 的门窗、障碍物、入口出口、轴线、站位、视线、手和道具可达范围。若只给“人物站左边”等自然语言而无可辨关系，返回 scene.blocking 所需缺项，不捏造空间坐标。
3. 将 ShotContract 的 planned 起止态拆成可观察事件：接近、接触、双持、松手、独占持有；为事件写主体、道具、左右手、必要先后、可接受重叠、预期可见范围。不是只检查首尾姿势。
4. 审实际 take 时先确认观察输入和 coverage。每个事件逐条记录 sourceRange、status、claim、method 和 evidenceRefs；遮挡用 occluded，采样没覆盖用 unavailable/not_seen，不把没看见等同没发生。
5. 判先后用区间而非伪精确单帧。A 完成可能在 [a,b)，B 开始在 [c,d)；只有 b≤c 等满足已约定关系才证明顺序。区间交叠但无法分辨时是 unknown；规则本身允许双持才可接受重叠。
6. 接点判断明确 dependencyBasis。planned 用于下一镜方案；accepted_observation 只能引用已采用版本的实见报告。不能用更理想的 planned 终态覆盖实际 take 的手持或站位。
7. 追踪 changeFields 到依赖闭包，区分必须重验、可以沿用、当前阻塞。只改运镜也要重验遮挡、关键动作可读性、构图和相邻接点，不自动使对白文本、身份母版和所有声音失效。

## 精确上下文

必需引用：剧本相应锚点、故事顺序与人物知识/物态、ScenePlan、目标及左右相邻 ShotContract、角色/服装/道具变体、当前 planned 状态、实际 take 及实际输入回执、采用版本记录、前次观察和待修 finding。只装配目标场景及依赖邻居，不全季塞入；需要跨场依据时读明确 storyStateRef。

plan_audit 可无素材，但必须标 planned。take_observation 必有 takeRef、inputReceiptRefs、coverage；每条 eventObservations 必有 sourceRange 和 evidenceRefs。join_audit 必有两素材同版 inputReceiptRefs、coverage、joinRange 和明确 basis；joinRange 是目标节目时域，两侧源素材区间从各 coverage 明示，二者不可互换。change_impact 必有基线、新版、changedFields、basis 和依赖图引用。冻结只存权威对象引用，不另存一份剧情事实正文。

禁止把提示词、start/endState、缩略图描述、文件名、时长元数据和自动采用标签视为动作发生证据。metadata_only、sampled_frames、video_segments、audio_segments、full_decode、human_playback 有不同证明范围。full_decode 是技术可解码，不自动成为模型看完。

## 工具合同与输入能力

| operationId | 输入 → 输出 | 限制 |
|---|---|---|
| drama.continuity.validate_plan | scenePlanRef、shotContractRefs、storyStateRefs → structuralIssues、unresolvedDependencies | local_check；只机械关系和缺项，不证明动作真实发生 |
| drama.media.prepare_input | image：assetRef、mediaKind、purpose；AV 还必需range → MediaInputPreparation | 服务端准备输入，确认还需真实下一模型步 |
| drama.continuity.submit_observations | ContinuityObservation → MediaProposalSaved | proposal；保存逐事件实见报告 |
| drama.continuity.submit_join_review | ContinuityJoin → MediaProposalSaved | proposal；保存指定basis的接点判断 |
| drama.continuity.trace_change | baselineRefs、proposedRefs、changedFields、dependencyBasis → ContinuityImpact | read；不改依赖对象 |

精确字段与 oneOf 结果定义在 fragments/media.json。preparedInputRef 表示等待下一真实模型步装入；原prepare回执不可改写。装入后由服务端另写不可变 common.MediaInputReceipt，在step上下文提供inputReceiptRef/runtimeAttemptRef/modelRequestId；同callId重放不能升级状态。仅回读已实际送入的旧材料可返回model_input_confirmed，模型没有签状态权限。目前 gateway.Message 无音频/视频观察输入，Video/Speech 字段是生成参数。即使工具取回 URL、probe、抽帧表或转写，也不能宣称该模型连续看听了视频。当前 take/join 的视频事件语义任务必须返回 disposition=blocked、CONT_INPUT_UNAVAILABLE，或由已明确新增并验收的适配提供真实输入回执。人类实看报告可作 human_visual 独立证据，但要绑定人、版本、区间，不能冒充模型输入。

## 质量判断

| validatorId / 层 | oracle |
|---|---|
| CONT_STORY_TIME / 硬检查 | storyOrder与状态引用齐全；主体/道具存在；版本一致；每个物态改变有事件来源；区间 endExclusive>start、时基正数 |
| CONT_EVIDENCE_COVERAGE / 硬检查 | 每结论映射到同一take/digest和实际输入范围；observed不允许只有planned引用；遮挡/未覆盖不能pass |
| CONT_EVENT_ORDER / 混合 | 先机械核区间关系，再用真实视觉判接触、持有、释放和遮挡；关键事件不确定要unknown |
| 专业语义rubric | 身份/服装、持物手与归属、站位/入口、视线/轴线、动作相位/速度、受损与伤情、对白前后知识状态；逐项证据及接点容忍理由 |
| 用户决定 | 有意跳轴、跳切、超现实空间、叙事隐藏和容忍的动作省略；导演给依据，用户保留选择权 |

空间计划不充分返回 scene.blocking；覆盖缺口返回 scene.coverage；故事事实冲突返回 story.revise。不得用“整体连贯”总分抵消必需事件失败。机械schema通过只代表能读入报告。

## 交接和返工

每份报告显式标 planned 或 observed；accepted 只引用采用记录及其对应观察，不在本岗直接写入。报告交接附 target版本、basis、各事件 sourceRange、覆盖缺口、受影响邻镜、可保留证据。下游若换 take、变速或重裁切，按新映射复验，不继承旧结论。

| errorCode | toTaskType | 失效范围与停止 |
|---|---|---|
| CONT_EVENT_ORDER_VIOLATION | shot.revise | 该事件及相邻接点；保留剧本、旧片与无关镜头，先诊断计划还是执行 |
| CONT_EVENT_ORDER_UNPROVEN | continuity.take_observation | 仅无证据结论失效；补观察，不直接收费重生 |
| CONT_STORY_STATE_CONFLICT | story.revise | 相关状态与依赖场景；不篡改实见 |
| CONT_DEPENDENCY_BASIS_MISMATCH | continuity.join_audit | 错误basis的接点结论；两份原记录保留 |
| CONT_INPUT_UNAVAILABLE | producer.detail.resolve | 语义判断阻塞；已有机械检查可保留 |

停止于缺真实输入、故事状态矛盾未决、相邻镜版本改变、证据精度不足或超出冻结预算。无新观察不得重复以同一摘要“复审通过”。

合法例是记录钥匙释放在40–70 tick被挡住，status=occluded，要求补该区间证据。失败例一是只看到首帧A持有、末帧B持有就证明抓握先于松手；失败例二是实际A仍持有，却让下一镜沿 planned 的B持有状态续拍。机器夹具包含上述unknown形状正例与两条结构拒绝例，只验证schema与路由。

## 复用限制

现有 film-continuity 的单 start/endState 和单action不足以表达多主体事件区间，本规格须新增适配，不能只加提示词冒充实现。保留旧role及CanvasV2权限和原固定首帧、采用、收费门禁。
