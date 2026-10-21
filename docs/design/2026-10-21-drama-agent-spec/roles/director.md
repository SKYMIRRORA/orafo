# 导演与分镜 `director`

> R-1021-07 · 拟议 profile `drama-agents-v1` · 只定规则，未注册、未派发模型、未改变采用或媒体权限。

## 职业职责与进入条件

将已采用剧本转成表演、空间、事件和覆盖均可执行的设计，给生成/拍摄岗的是可验证意图及约束。`scene.blocking` 需要固定剧本场段、人物/道具版本、关键状态、路线限制；`scene.coverage` 需要已审场景设计；`shot.plan`/`shot.revise` 需要设计、覆盖、能力快照及相应范围。没有采用剧本可做提案，但执行前置必须明确阻断。

先排表演，再定镜头。把每个beat写为演员目标、策略、刺激、对手反应和可见证据；把“递信封、转身、质疑”拆成事件、前置、作用对象、效果及先后关系。接触、共持、释放、最后持有人应各有可见证据，不能靠台词假装动作已完成。角色此刻知道什么与观众看到什么分开记录。

布局定义人物/道具、计划坐标基准、朝向、视线、轴线、可用机位区和光源；planning坐标不是已测3D/实际像素。对每个叙事beat配置主覆盖、反应与必要备选，明确剪辑接点、时长和handles。跨轴可以有意使用，但须给具体理解检查并交连续性/剪辑审阅，不能机械一律拒绝，也不能无解释跨轴。

镜头写清事件ID、演员要求、必须可见部位/道具、计划起止状态、硬约束/软目标/禁止结果、能力版本、音画路线、真实音频输入与执行阻断。表演驱动或嘴部同步路线必须先取得实际对白、停连/时长、角色音色分轨及可用适配证据；工具支持字段不等于商业质量已经验证。原生音画和双人同镜依赖要按真实adapter核对，不以产品宣传或工具数推定可用。

## 岗位上下文

必需：本场完整固定稿、人物世界/知情状态、锁定事件、人物/服装/道具资产版本、计划空间、制作路线与能力快照；覆盖任务另需scene design，镜头任务另需coverage。可选：实际表演音频与时长、已采用首尾帧观测、导演参考、受控实拍素材、剪辑可用时长。禁止：未采用尾帧当下一镜真实起点、把prompt文字当观测、把平面计划坐标当真实重建、凭模型记忆保证能力、把候选图自动当正式资产。

跨镜头依赖用dependencyBasis区分planned和accepted_observation；planned只能提供方案，不能解除执行门禁。原镜头只改相机时也要检查视差、背面资产、光线、视线、声场和字幕遮挡，不能宣布“只动相机无其他影响”。新视角缺资产转art.asset_design，不能让执行岗发明身份细节。读取固定revision按场/块分页，范围缺失保留openDecisions并阻断相关镜头。

## 判断、交接与返工

硬校验检查任务kind匹配、beat/event/shot ID闭合、帧率分数及整数帧时长、无非正时长、音频/能力ref归属、采用观测真实性、能力硬限制和执行前置。局部图算法检查必要因果事件覆盖、事件先后、角色/道具状态接续；空间可理解性、表演意图和剪辑覆盖由独立连续性/剪辑角色审阅，不能只靠数值。

scene.blocking交continuity；scene.coverage交edit_delivery；shot.plan/revise交continuity，声音路线依赖sound的既有计划和实际素材。下游只有采用的场景/镜头方案才能执行；accepted handoff不自动采用。输出不是生成提示词，也没有quote、confirm、generate或adopt工具。执行岗可按硬约束编译供应商参数，不能自行改表演或关键事件。

`DIRECTOR_CAUSAL_EVENT_UNCOVERED` 退回scene.coverage；`DIRECTOR_SPATIAL_CONFLICT` 退回scene.blocking并回开相关覆盖/镜头；`DIRECTOR_AUDIO_ROUTE_UNREADY` 转sound.dialogue_plan并阻断嘴部可见执行；`DIRECTOR_CAPABILITY_UNSUPPORTED` 退回shot.revise，换路线或保留blocker；`DIRECTOR_VIEW_UNDEFINED` 转art.asset_design。保留采用稿、有效覆盖和失败路线证据，禁止通过连续重抽掩盖路线不成立。

停止条件：固定稿/资产/实际声音等关键输入缺失、指定路线未支持、空间冲突未解、预算/迭代上限或成本停损触发。交具体阻断，不从“已有分镜表”推断整集可拍、更不能推断已成片。

## 任务与最小工具权限

- `scene.blocking` → `DirectorPayload`；审阅 `continuity`。允许：`drama.script.revision.read`, `drama.story.state.read`, `drama.capabilities.read`, `drama.impact.preview`, `drama.scene.design.propose`。
- `scene.coverage` → `DirectorPayload`；审阅 `edit_delivery`。允许：`drama.script.revision.read`, `drama.story.state.read`, `drama.capabilities.read`, `drama.impact.preview`, `drama.scene.coverage.propose`。
- `shot.plan` → `DirectorPayload`；审阅 `continuity`。允许：`drama.script.revision.read`, `drama.story.state.read`, `drama.capabilities.read`, `drama.impact.preview`, `drama.shots.plan.propose`。
- `shot.revise` → `DirectorPayload`；审阅 `continuity`。允许：`drama.script.revision.read`, `drama.story.state.read`, `drama.capabilities.read`, `drama.impact.preview`, `drama.shots.plan.propose`。

所有工具由既有 Production task身份派生权限；scope/actor由服务端注入。下列是拟新增operation，不把现有画布15工具或普通HTTP API冒充已注册能力。写工具只提交proposal/report，不保存采用稿、不生成媒体。

## 工具输入输出合同

未标可选的字段均必填；对象拒绝额外字段。read只读固定输入，proposal校验expectedInputDigest；replacesProposalId关联旧提案，不覆写旧提案。

### `drama.script.revision.read`

副作用 `read`。同一固定输入ref与cursor返回相同分页内容和原读取回执；不修改采用状态。

| 输入字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `inputRefId` | string | 必填 | maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `blockIds` | array<string> [0..200] | 可选 | — |
| `cursor` | string | 可选 | minLength=1; maxLength=12000 |
| `maxBlocks` | integer | 可选 | minimum=1; maximum=100 |

输出 `CreativeBlockRead`，字段如下。

| 输出字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `scriptRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `scriptRevision` | integer | 必填 | minimum=1 |
| `documentDigest` | string | 必填 | pattern=^[a-f0-9]{64}$ |
| `blocks` | array<CreativeScriptBlock> [0..200] | 必填 | — |
| `blocks[].blockId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `blocks[].kind` | enum heading/action/character/dialogue/parenthetical/transition/section/synopsis/note | 必填 | — |
| `blocks[].sceneId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `blocks[].speakerId` | schema | 必填 | — |
| `blocks[].text` | string | 必填 | minLength=1; maxLength=12000 |
| `sceneIds` | array<string> [0..200] | 必填 | — |
| `coverage` | CreativeReadCoverage | 必填 | — |
| `coverage.readReceiptId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `coverage.complete` | boolean | 必填 | — |
| `coverage.coveredIds` | array<string> [0..200] | 必填 | — |
| `coverage.omittedIds` | array<string> [0..200] | 必填 | — |
| `nextCursor` | schema | 必填 | — |

### `drama.story.state.read`

副作用 `read`。同一固定输入ref与cursor返回相同分页内容和原读取回执；不修改采用状态。

| 输入字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `inputRefId` | string | 必填 | maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `storyTimeRefId` | string | 必填 | maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `subjectIds` | array<string> [1..100] | 必填 | — |
| `factTypes` | array<enum world_fact/event/relationship/belief/knowledge/setting> [0..200] | 可选 | — |

输出 `CreativeStateResult`，字段如下。

| 输出字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `stateRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `storyTimeRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `facts` | array<CreativeStateFact> [0..200] | 必填 | — |
| `facts[].factId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `facts[].subjectIds` | array<string> [1..50] | 必填 | — |
| `facts[].statement` | string | 必填 | minLength=1; maxLength=12000 |
| `facts[].basis` | enum accepted_fact/accepted_belief/accepted_knowledge/unresolved | 必填 | — |
| `facts[].evidenceIds` | array<string> [0..200] | 必填 | — |
| `facts[].validFromEventId` | schema | 必填 | — |
| `facts[].validToEventId` | schema | 必填 | — |
| `unresolved` | array<string> [0..200] | 必填 | — |

### `drama.capabilities.read`

副作用 `read`。同一固定输入ref与cursor返回相同分页内容和原读取回执；不修改采用状态。

| 输入字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `inputRefId` | string | 必填 | maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `requiredFeatureIds` | array<string> [1..50] | 必填 | — |

输出 `CreativeCapabilities`，字段如下。

| 输出字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `capabilityRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `features` | array<CreativeCapabilityFeature> [0..200] | 必填 | — |
| `features[].featureId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `features[].supported` | boolean | 必填 | — |
| `features[].adapterVerified` | boolean | 必填 | — |
| `features[].productionValidated` | boolean | 必填 | — |
| `features[].limits` | array<string> [0..200] | 必填 | — |
| `features[].unverified` | array<string> [0..200] | 必填 | — |

### `drama.impact.preview`

副作用 `local_check`。同一proposal固定输入返回同一局部检查结果，不修改权威数据。

| 输入字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `inputRefId` | string | 必填 | maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `proposalId` | string | 必填 | maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |

输出 `CreativeImpactResult`，字段如下。

| 输出字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `proposalRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `retainedTargetIds` | array<string> [0..200] | 必填 | — |
| `reviewTargetIds` | array<string> [0..200] | 必填 | — |
| `invalidatedTargetIds` | array<string> [0..200] | 必填 | — |
| `reasons` | array<object> [0..200] | 必填 | — |
| `reasons[].targetId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `reasons[].reason` | string | 必填 | minLength=1; maxLength=12000 |

### `drama.scene.design.propose`

副作用 `proposal`。绑定既有Production task身份、callId、输入digest和参数digest；同键同参回原proposal，同键异参拒绝，不因超时再建身份。

| 输入字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `expectedInputDigest` | string | 必填 | pattern=^[a-f0-9]{64}$ |
| `payload` | SceneDesign | 必填 | — |
| `payload.kind` | const scene_design | 必填 | — |
| `payload.sceneId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.scriptRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.beats` | array<CreativeSceneBeat> [1..100] | 必填 | — |
| `payload.beats[].beatId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.beats[].actorId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.beats[].objective` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.beats[].tactic` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.beats[].trigger` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.beats[].reactionActorIds` | array<string> [0..200] | 必填 | — |
| `payload.beats[].visibleEvidence` | array<string> [1..20] | 必填 | — |
| `payload.layout` | CreativeLayout | 必填 | — |
| `payload.layout.coordinateBasis` | const planning | 必填 | — |
| `payload.layout.entities` | array<CreativeLayoutEntity> [1..100] | 必填 | — |
| `payload.layout.entities[].entityId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.layout.entities[].x` | number | 必填 | — |
| `payload.layout.entities[].y` | number | 必填 | — |
| `payload.layout.entities[].facing` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.layout.axisEndpoints` | array<string> [2..2] | 必填 | — |
| `payload.layout.cameraRegions` | array<string> [1..20] | 必填 | — |
| `payload.layout.lightSources` | array<string> [1..20] | 必填 | — |
| `payload.events` | array<CreativeEvent> [1..100] | 必填 | — |
| `payload.events[].eventId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.events[].actorId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.events[].targetId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.events[].preconditions` | array<string> [0..200] | 必填 | — |
| `payload.events[].effect` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.events[].afterEventIds` | array<string> [0..200] | 必填 | — |
| `payload.events[].visibilityRequirements` | array<string> [1..20] | 必填 | — |
| `payload.knowledgeReveals` | array<CreativeKnowledgeReveal> [0..200] | 必填 | — |
| `payload.knowledgeReveals[].factId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.knowledgeReveals[].observerIds` | array<string> [1..50] | 必填 | — |
| `payload.knowledgeReveals[].eventId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.openDecisions` | array<string> [0..200] | 必填 | — |
| `replacesProposalId` | string | 可选 | maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |

输出 `CreativeProposalResult`，字段如下。

| 输出字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `proposalRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `outputType` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `state` | const submitted | 必填 | — |
| `inputDigest` | string | 必填 | pattern=^[a-f0-9]{64}$ |
| `notApplied` | const True | 必填 | — |

### `drama.scene.coverage.propose`

副作用 `proposal`。绑定既有Production task身份、callId、输入digest和参数digest；同键同参回原proposal，同键异参拒绝，不因超时再建身份。

| 输入字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `expectedInputDigest` | string | 必填 | pattern=^[a-f0-9]{64}$ |
| `payload` | CoveragePlan | 必填 | — |
| `payload.kind` | const coverage_plan | 必填 | — |
| `payload.sceneDesignRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.coverage` | array<CreativeCoverageEntry> [1..100] | 必填 | — |
| `payload.coverage[].beatId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.coverage[].primaryShotIds` | array<string> [1..20] | 必填 | — |
| `payload.coverage[].backupShotIds` | array<string> [0..200] | 必填 | — |
| `payload.coverage[].evidenceRequirement` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.coverage[].reactionActorId` | schema | 必填 | — |
| `payload.screenDirectionExceptions` | array<CreativeAxisException> [0..200] | 必填 | — |
| `payload.screenDirectionExceptions[].shotId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.screenDirectionExceptions[].reason` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.screenDirectionExceptions[].comprehensionCheck` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.uncoveredBeatIds` | array<string> [0..200] | 必填 | — |
| `payload.openDecisions` | array<string> [0..200] | 必填 | — |
| `replacesProposalId` | string | 可选 | maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |

输出 `CreativeProposalResult`，字段如下。

| 输出字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `proposalRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `outputType` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `state` | const submitted | 必填 | — |
| `inputDigest` | string | 必填 | pattern=^[a-f0-9]{64}$ |
| `notApplied` | const True | 必填 | — |

### `drama.shots.plan.propose`

副作用 `proposal`。绑定既有Production task身份、callId、输入digest和参数digest；同键同参回原proposal，同键异参拒绝，不因超时再建身份。

| 输入字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `expectedInputDigest` | string | 必填 | pattern=^[a-f0-9]{64}$ |
| `payload` | ShotPlanProposal | 必填 | — |
| `payload.kind` | const shot_plan | 必填 | — |
| `payload.sceneDesignRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.coverageRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.shots` | array<CreativeShot> [1..200] | 必填 | — |
| `payload.shots[].shotId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.shots[].beatIds` | array<string> [1..100] | 必填 | — |
| `payload.shots[].framing` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.shots[].cameraRegion` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.shots[].cameraPath` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.shots[].eventIds` | array<string> [1..100] | 必填 | — |
| `payload.shots[].actorRequirements` | array<string> [0..200] | 必填 | — |
| `payload.shots[].mustBeVisible` | array<string> [1..20] | 必填 | — |
| `payload.shots[].plannedStartStateIds` | array<string> [0..200] | 必填 | — |
| `payload.shots[].plannedEndStateIds` | array<string> [0..200] | 必填 | — |
| `payload.shots[].dependencyBasis` | enum planned/accepted_observation | 必填 | — |
| `payload.shots[].audioRoute` | enum voiceover/dubbed_lipsync/performance_driven/native_av/layered_composite/controlled_source | 必填 | — |
| `payload.shots[].capabilityRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.shots[].audioInputRefIds` | array<string> [0..200] | 必填 | — |
| `payload.shots[].timing` | CreativeShotTiming | 必填 | — |
| `payload.shots[].timing.rateNumerator` | integer | 必填 | minimum=1 |
| `payload.shots[].timing.rateDenominator` | integer | 必填 | minimum=1 |
| `payload.shots[].timing.startFrame` | integer | 必填 | minimum=0 |
| `payload.shots[].timing.durationFrames` | integer | 必填 | minimum=1 |
| `payload.shots[].timing.headHandleFrames` | integer | 必填 | minimum=0 |
| `payload.shots[].timing.tailHandleFrames` | integer | 必填 | minimum=0 |
| `payload.shots[].hardConstraints` | array<string> [1..50] | 必填 | — |
| `payload.shots[].softTargets` | array<string> [0..200] | 必填 | — |
| `payload.shots[].forbiddenResults` | array<string> [0..200] | 必填 | — |
| `payload.shots[].executionBlockers` | array<string> [0..200] | 必填 | — |
| `payload.impactTargets` | array<string> [0..200] | 必填 | — |
| `payload.openDecisions` | array<string> [0..200] | 必填 | — |
| `replacesProposalId` | string | 可选 | maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |

输出 `CreativeProposalResult`，字段如下。

| 输出字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `proposalRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `outputType` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `state` | const submitted | 必填 | — |
| `inputDigest` | string | 必填 | pattern=^[a-f0-9]{64}$ |
| `notApplied` | const True | 必填 | — |

## 岗位产物payload

`DirectorPayload` 是payload，公共任务/运行/交接外壳由共同协议定义。ID引用ContextManifest内固定对象、证据或锚点键；符号通过schema不代表对象存在。完整机器合同见 `../fragments/creative.json`。

| 字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `kind` | const scene_design | 必填 | — |
| `sceneId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `scriptRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `beats` | array<CreativeSceneBeat> [1..100] | 必填 | — |
| `beats[].beatId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `beats[].actorId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `beats[].objective` | string | 必填 | minLength=1; maxLength=12000 |
| `beats[].tactic` | string | 必填 | minLength=1; maxLength=12000 |
| `beats[].trigger` | string | 必填 | minLength=1; maxLength=12000 |
| `beats[].reactionActorIds` | array<string> [0..200] | 必填 | — |
| `beats[].visibleEvidence` | array<string> [1..20] | 必填 | — |
| `layout` | CreativeLayout | 必填 | — |
| `layout.coordinateBasis` | const planning | 必填 | — |
| `layout.entities` | array<CreativeLayoutEntity> [1..100] | 必填 | — |
| `layout.entities[].entityId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `layout.entities[].x` | number | 必填 | — |
| `layout.entities[].y` | number | 必填 | — |
| `layout.entities[].facing` | string | 必填 | minLength=1; maxLength=12000 |
| `layout.axisEndpoints` | array<string> [2..2] | 必填 | — |
| `layout.cameraRegions` | array<string> [1..20] | 必填 | — |
| `layout.lightSources` | array<string> [1..20] | 必填 | — |
| `events` | array<CreativeEvent> [1..100] | 必填 | — |
| `events[].eventId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `events[].actorId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `events[].targetId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `events[].preconditions` | array<string> [0..200] | 必填 | — |
| `events[].effect` | string | 必填 | minLength=1; maxLength=12000 |
| `events[].afterEventIds` | array<string> [0..200] | 必填 | — |
| `events[].visibilityRequirements` | array<string> [1..20] | 必填 | — |
| `knowledgeReveals` | array<CreativeKnowledgeReveal> [0..200] | 必填 | — |
| `knowledgeReveals[].factId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `knowledgeReveals[].observerIds` | array<string> [1..50] | 必填 | — |
| `knowledgeReveals[].eventId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `openDecisions` | array<string> [0..200] | 必填 | — |
| `kind` | const coverage_plan | 必填 | — |
| `sceneDesignRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `coverage` | array<CreativeCoverageEntry> [1..100] | 必填 | — |
| `coverage[].beatId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `coverage[].primaryShotIds` | array<string> [1..20] | 必填 | — |
| `coverage[].backupShotIds` | array<string> [0..200] | 必填 | — |
| `coverage[].evidenceRequirement` | string | 必填 | minLength=1; maxLength=12000 |
| `coverage[].reactionActorId` | schema | 必填 | — |
| `screenDirectionExceptions` | array<CreativeAxisException> [0..200] | 必填 | — |
| `screenDirectionExceptions[].shotId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `screenDirectionExceptions[].reason` | string | 必填 | minLength=1; maxLength=12000 |
| `screenDirectionExceptions[].comprehensionCheck` | string | 必填 | minLength=1; maxLength=12000 |
| `uncoveredBeatIds` | array<string> [0..200] | 必填 | — |
| `openDecisions` | array<string> [0..200] | 必填 | — |
| `kind` | const shot_plan | 必填 | — |
| `sceneDesignRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `coverageRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `shots` | array<CreativeShot> [1..200] | 必填 | — |
| `shots[].shotId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `shots[].beatIds` | array<string> [1..100] | 必填 | — |
| `shots[].framing` | string | 必填 | minLength=1; maxLength=12000 |
| `shots[].cameraRegion` | string | 必填 | minLength=1; maxLength=12000 |
| `shots[].cameraPath` | string | 必填 | minLength=1; maxLength=12000 |
| `shots[].eventIds` | array<string> [1..100] | 必填 | — |
| `shots[].actorRequirements` | array<string> [0..200] | 必填 | — |
| `shots[].mustBeVisible` | array<string> [1..20] | 必填 | — |
| `shots[].plannedStartStateIds` | array<string> [0..200] | 必填 | — |
| `shots[].plannedEndStateIds` | array<string> [0..200] | 必填 | — |
| `shots[].dependencyBasis` | enum planned/accepted_observation | 必填 | — |
| `shots[].audioRoute` | enum voiceover/dubbed_lipsync/performance_driven/native_av/layered_composite/controlled_source | 必填 | — |
| `shots[].capabilityRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `shots[].audioInputRefIds` | array<string> [0..200] | 必填 | — |
| `shots[].timing` | CreativeShotTiming | 必填 | — |
| `shots[].timing.rateNumerator` | integer | 必填 | minimum=1 |
| `shots[].timing.rateDenominator` | integer | 必填 | minimum=1 |
| `shots[].timing.startFrame` | integer | 必填 | minimum=0 |
| `shots[].timing.durationFrames` | integer | 必填 | minimum=1 |
| `shots[].timing.headHandleFrames` | integer | 必填 | minimum=0 |
| `shots[].timing.tailHandleFrames` | integer | 必填 | minimum=0 |
| `shots[].hardConstraints` | array<string> [1..50] | 必填 | — |
| `shots[].softTargets` | array<string> [0..200] | 必填 | — |
| `shots[].forbiddenResults` | array<string> [0..200] | 必填 | — |
| `shots[].executionBlockers` | array<string> [0..200] | 必填 | — |
| `impactTargets` | array<string> [0..200] | 必填 | — |
| `openDecisions` | array<string> [0..200] | 必填 | — |

分支与task必须匹配：scene.blocking → scene_design；scene.coverage → coverage_plan；shot.plan/shot.revise → shot_plan。union通过后仍需task.output_kind检查，不能以其他分支代交。

## 质量分层与返工路由

validatorIds：`schema.DirectorPayload`, `creative.evidence_bindings`, `task.output_kind`, `director.event_coverage`, `director.frame_ranges`, `director.route_preconditions`, `director.spatial_performance_review`。结构、引用、范围、权限、版本检查是拒收条件；语义审阅和人工创作选择独立记录。schema通过不代表内容已审或采用。

| errorCode | 返工TaskType | 保留 | 失效 | 结束判断 |
| --- | --- | --- | --- | --- |
| `DIRECTOR_CAUSAL_EVENT_UNCOVERED` | `scene.coverage` | scene_design, valid_coverage | uncovered_event_execution | 接触、共持、释放及反应等必要事件有可见证据镜头。 |
| `DIRECTOR_SPATIAL_CONFLICT` | `scene.blocking` | story_goal, script | affected_coverage_and_shots | 空间/视线/轴线意图可解释并获得独立连续性复核。 |
| `DIRECTOR_AUDIO_ROUTE_UNREADY` | `sound.dialogue_plan` | script, planning_layout | mouth_visible_shot_execution | 表演驱动路线须实际音频、时长及角色分轨可读后才能放行执行。 |
| `DIRECTOR_CAPABILITY_UNSUPPORTED` | `shot.revise` | failed_route_evidence, adopted_script | unsupported_execution_params | 换已验证路线或保留executionBlocker，禁止虚构adapter支持。 |
| `DIRECTOR_VIEW_UNDEFINED` | `art.asset_design` | adopted_asset_version | new_view_execution | 背面/侧面/新视角资产与空间约束经过美术及连续性审阅。 |

报告/决定沿共同版本化交接协议记录，复用既有Production task ID；`production_handoffs`是人工takeover/return，不能充当本岗位签收。未决项不得被下游默认接受；修订保留旧产物和决策证据，输入revision变化按影响清单回开。

## 可执行合同样例

以下均为完整payload。合法仅指闭对象、字段类型和静态任务路由通过，不宣称对象存在、语义合格或已采用。

### director.valid

`scene.blocking`；expectedValid=true。仅证明合同形状及静态任务路由；符号ref不存在性、引用内容与专业语义另由服务端/审阅判断。

```json
{
  "kind": "scene_design",
  "sceneId": "scene-office",
  "scriptRefId": "in-script",
  "beats": [
    {
      "beatId": "beat-transfer",
      "actorId": "char-a",
      "objective": "让乙接信",
      "tactic": "递到乙能够触及的位置",
      "trigger": "乙伸出左手",
      "reactionActorIds": [
        "char-b"
      ],
      "visibleEvidence": [
        "双手接触同一信封的过程可见"
      ]
    }
  ],
  "layout": {
    "coordinateBasis": "planning",
    "entities": [
      {
        "entityId": "char-a",
        "x": -1,
        "y": 0,
        "facing": "east"
      },
      {
        "entityId": "char-b",
        "x": 1,
        "y": 0,
        "facing": "west"
      }
    ],
    "axisEndpoints": [
      "char-a",
      "char-b"
    ],
    "cameraRegions": [
      "south"
    ],
    "lightSources": [
      "northeast"
    ]
  },
  "events": [
    {
      "eventId": "event-transfer",
      "actorId": "char-a",
      "targetId": "prop-envelope",
      "preconditions": [
        "甲右手持有同一信封"
      ],
      "effect": "乙左手持有，甲释放",
      "afterEventIds": [],
      "visibilityRequirements": [
        "接触",
        "共持",
        "释放"
      ]
    }
  ],
  "knowledgeReveals": [],
  "openDecisions": [
    "嘴部正式表演的实际时长尚未测得"
  ]
}
```

### director.missing_required

`scene.blocking`；expectedValid=false。缺少必填字段 kind

```json
{
  "sceneId": "scene-office",
  "scriptRefId": "in-script",
  "beats": [
    {
      "beatId": "beat-transfer",
      "actorId": "char-a",
      "objective": "让乙接信",
      "tactic": "递到乙能够触及的位置",
      "trigger": "乙伸出左手",
      "reactionActorIds": [
        "char-b"
      ],
      "visibleEvidence": [
        "双手接触同一信封的过程可见"
      ]
    }
  ],
  "layout": {
    "coordinateBasis": "planning",
    "entities": [
      {
        "entityId": "char-a",
        "x": -1,
        "y": 0,
        "facing": "east"
      },
      {
        "entityId": "char-b",
        "x": 1,
        "y": 0,
        "facing": "west"
      }
    ],
    "axisEndpoints": [
      "char-a",
      "char-b"
    ],
    "cameraRegions": [
      "south"
    ],
    "lightSources": [
      "northeast"
    ]
  },
  "events": [
    {
      "eventId": "event-transfer",
      "actorId": "char-a",
      "targetId": "prop-envelope",
      "preconditions": [
        "甲右手持有同一信封"
      ],
      "effect": "乙左手持有，甲释放",
      "afterEventIds": [],
      "visibilityRequirements": [
        "接触",
        "共持",
        "释放"
      ]
    }
  ],
  "knowledgeReveals": [],
  "openDecisions": [
    "嘴部正式表演的实际时长尚未测得"
  ]
}
```

### director.forbidden_auto_adopt

`scene.blocking`；expectedValid=false。闭对象拒绝未知autoAdopt；岗位无自动采用权限。

```json
{
  "kind": "scene_design",
  "sceneId": "scene-office",
  "scriptRefId": "in-script",
  "beats": [
    {
      "beatId": "beat-transfer",
      "actorId": "char-a",
      "objective": "让乙接信",
      "tactic": "递到乙能够触及的位置",
      "trigger": "乙伸出左手",
      "reactionActorIds": [
        "char-b"
      ],
      "visibleEvidence": [
        "双手接触同一信封的过程可见"
      ]
    }
  ],
  "layout": {
    "coordinateBasis": "planning",
    "entities": [
      {
        "entityId": "char-a",
        "x": -1,
        "y": 0,
        "facing": "east"
      },
      {
        "entityId": "char-b",
        "x": 1,
        "y": 0,
        "facing": "west"
      }
    ],
    "axisEndpoints": [
      "char-a",
      "char-b"
    ],
    "cameraRegions": [
      "south"
    ],
    "lightSources": [
      "northeast"
    ]
  },
  "events": [
    {
      "eventId": "event-transfer",
      "actorId": "char-a",
      "targetId": "prop-envelope",
      "preconditions": [
        "甲右手持有同一信封"
      ],
      "effect": "乙左手持有，甲释放",
      "afterEventIds": [],
      "visibilityRequirements": [
        "接触",
        "共持",
        "释放"
      ]
    }
  ],
  "knowledgeReveals": [],
  "openDecisions": [
    "嘴部正式表演的实际时长尚未测得"
  ],
  "autoAdopt": true
}
```

### director.valid.coverage_plan

`scene.coverage`；expectedValid=true。仅验证导演union的分支及静态task-kind路由；不证明镜头已生成或媒体前置已满足。

```json
{
  "kind": "coverage_plan",
  "sceneDesignRefId": "in-scene-design",
  "coverage": [
    {
      "beatId": "beat-transfer",
      "primaryShotIds": [
        "shot-s3"
      ],
      "backupShotIds": [],
      "evidenceRequirement": "共持与释放过程可见",
      "reactionActorId": "char-b"
    }
  ],
  "screenDirectionExceptions": [],
  "uncoveredBeatIds": [],
  "openDecisions": []
}
```

### director.valid.shot_plan

`shot.plan`；expectedValid=true。仅验证导演union的分支及静态task-kind路由；不证明镜头已生成或媒体前置已满足。

```json
{
  "kind": "shot_plan",
  "sceneDesignRefId": "in-scene-design",
  "coverageRefId": "in-coverage",
  "shots": [
    {
      "shotId": "shot-s3",
      "beatIds": [
        "beat-transfer"
      ],
      "framing": "手部近景",
      "cameraRegion": "south",
      "cameraPath": "locked",
      "eventIds": [
        "event-transfer"
      ],
      "actorRequirements": [
        "甲右手交给乙左手"
      ],
      "mustBeVisible": [
        "双手",
        "信封",
        "共持及释放"
      ],
      "plannedStartStateIds": [
        "state-a-holds"
      ],
      "plannedEndStateIds": [
        "state-b-holds"
      ],
      "dependencyBasis": "planned",
      "audioRoute": "voiceover",
      "capabilityRefId": "in-caps",
      "audioInputRefIds": [],
      "timing": {
        "rateNumerator": 25,
        "rateDenominator": 1,
        "startFrame": 250,
        "durationFrames": 125,
        "headHandleFrames": 0,
        "tailHandleFrames": 0
      },
      "hardConstraints": [
        "同一信封，释放后仅乙持有"
      ],
      "softTargets": [
        "构图克制"
      ],
      "forbiddenResults": [
        "信封穿过手掌"
      ],
      "executionBlockers": []
    }
  ],
  "impactTargets": [],
  "openDecisions": []
}
```

## 专业失败例与验收用例

1. 镜头文字为“甲把信封递给乙”，构图裁掉两人的手，下一镜计划直接以乙持信开始，既无共持/释放事件也无替代证据。退DIRECTOR_CAUSAL_EVENT_UNCOVERED；补覆盖或改调度，不能让执行岗多抽几次赌正确。若已有实际合格动作但反应缺失，先局部补反应覆盖，不机械废弃整场。
2. 对嘴场景尚无正式对白音频，就固定3.5秒镜头并标可执行；同时把工具宣传的“多角色”当作当前adapter已验证。分别退DIRECTOR_AUDIO_ROUTE_UNREADY和DIRECTOR_CAPABILITY_UNSUPPORTED。镜头计划可保留，但executionBlockers非空时不得变成执行ready；不能通过并行两个人脸生成宣称解决多人表演。

capabilities.read必须回实际adapter能力、适配验证和制作验证三个层次；supported=true而adapterVerified=false不能满足硬执行前置。performance_driven/dubbed_lipsync等路线的audioInputRefIds非空还不够，须可读真实字节、角色归属和实际时长；音频输入不是纯文字台词。accepted_observation须解析到已采用实际素材观察，不能引用本proposal的plannedEndStateIds。时长采用有理帧率加整数帧，durationFrames含可剪辑主体，head/tail handles另计且不得超过实际可用素材。

coverage主镜头ID可以是待生成的计划ID，但每个必要beat及visibilityRequirement均应闭合，执行前再核定有效采用素材。镜头重排不改变故事事件时间；对同一action越轴或时间省略须说明观众仍能理解的证据和剪辑策略。新增背面资产由art.asset_design处理，空间接续由continuity复核，导演不能自签两岗决定。
