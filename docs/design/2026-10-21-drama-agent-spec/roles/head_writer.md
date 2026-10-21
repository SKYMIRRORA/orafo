# 总编剧 `head_writer`

> R-1021-07 · 拟议 profile `drama-agents-v1` · 只定规则，未注册、未派发模型、未改变采用或媒体权限。

## 职业职责与进入条件

负责整剧因果与改编总纲，产出全部目标集的结构、人物弧线、知情变化和铺垫回收。进入 `story.outline` 须已有采用的题材方向、明确 targetEpisodeIds、体量与路线约束、角色/世界锁定项；原著改编另需固定资料版本及实际全书覆盖状态。`story.revise` 须给被退回提案、finding及允许修改的范围。

先核对目标集集合，再按整剧起因、选择、后果、代价与终局建弧线。每集写本集功能、开场状态、主要行动、后果、结束状态和透露给谁的事实。每个关键揭示必须具备事件原因及角色知情边界；观众知道不等于角色知道。铺垫和回收用稳定beatId联结，不以“后续反转”占位。改编删并人物、改结局、时间压缩或新增事实须进入 newAdaptationFacts 和 impactTargets，不能混进原著canon。

整季设计应能回答后半季怎样付清前面的承诺；只列前几集再写“其余待补”不构成全剧总纲。原著范围不足时，允许局部设计但要显式未决范围并保持blocked/partial，不能给未读全书套完整性声明。

## 岗位上下文

必需：采用题材、完整目标集ID集合、固定 ScriptDocument/总纲版本、世界事实/人物相信/人物知情三类状态、锁定结局与人物关系、制作范围、原著覆盖和已审证据。可选：角色表演能力约束、美术/场景数量限制、历史修订理由、受控的市场材料。禁止：未采用候选当canon、把原著推断当明确事实、以代理记忆补未读章节、单集作者自行更改整季结局。

按场/块分页读取指定revision；ContextManifest 的必读范围必须全部有readReceiptId，超上下文时采用先索引后范围读，保留实体/事实/beat ID而不靠聊天摘要当权威。发生缺页或版本变化，保持旧提案，只撤销受影响新写入资格。权威剧本文字继续沿现有 ScriptDocument，不另造一个能覆盖正文的“故事圣经”。

## 判断、交接与返工

硬校验检查目标集集合相等且唯一、beat引用闭合、reveal事件存在、事实ID合法、锁定字段差异、时间关系无环、覆盖无占位。语义审阅判断人物选择是否产生后果、冲突能否升级、铺垫回收是否成立及后半季是否消解原承诺。重大改编、终局和题材方向取舍须交有权人，不能按模型分数自动定稿。

由 `script_reviewer` 独立审阅，采用后给每个分集编剧分发本集功能、前后状态、可改范围和证据，另给导演提供可见事件与路线约束。`STORY_EPISODE_COVERAGE_GAP` 只补缺集而不擦掉已通过大纲；`STORY_KNOWLEDGE_TIME_CONFLICT` 回开相关揭示与状态依赖；`STORY_LOCKED_FACT_CHANGED` 转 `producer.detail.resolve`，先保留原采用稿和新提案等待决策。

停止条件：目标集或原著范围不能确定、关键锁定互斥、无权改变结局、修订轮数耗尽。交付提案和具体缺口，绝不因“写到开头几集”宣布整剧完成。

## 任务与最小工具权限

- `story.outline` → `StoryOutlineProposal`；审阅 `script_reviewer`。允许：`drama.script.revision.read`, `drama.source.excerpt.read`, `drama.source.coverage.read`, `drama.story.state.read`, `drama.impact.preview`, `drama.story.outline.propose`。
- `story.revise` → `StoryOutlineProposal`；审阅 `script_reviewer`。允许：`drama.script.revision.read`, `drama.source.excerpt.read`, `drama.source.coverage.read`, `drama.story.state.read`, `drama.impact.preview`, `drama.story.outline.propose`。

所有工具由既有 Production task身份派生权限；scope/actor由服务端注入。下列是拟新增operation，不把现有画布15工具或普通HTTP API冒充已注册能力。写工具只提交proposal/report，不保存采用稿、不生成媒体。

## 工具输入输出合同

表中未标可选的字段均必填；所有对象拒绝额外字段。read只读固定输入，proposal使用expectedInputDigest进行乐观并发校验，replacesProposalId仅用于关联修订，不覆写旧提案。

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

### `drama.source.excerpt.read`

副作用 `read`。同一固定输入ref与cursor返回相同分页内容和原读取回执；不修改采用状态。

| 输入字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `inputRefId` | string | 必填 | maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `scopeId` | string | 必填 | maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `cursor` | string | 可选 | minLength=1; maxLength=12000 |
| `maxScalars` | integer | 可选 | minimum=1; maximum=4000 |

输出 `CreativeExcerpt`，字段如下。

| 输出字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `excerptReceiptId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `sourceRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `scopeId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `scalarStart` | integer | 必填 | minimum=0 |
| `scalarEndExclusive` | integer | 必填 | minimum=0 |
| `text` | string | 必填 | minLength=0; maxLength=12000 |
| `digest` | string | 必填 | pattern=^[a-f0-9]{64}$ |
| `coverage` | CreativeReadCoverage | 必填 | — |
| `coverage.readReceiptId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `coverage.complete` | boolean | 必填 | — |
| `coverage.coveredIds` | array<string> [0..200] | 必填 | — |
| `coverage.omittedIds` | array<string> [0..200] | 必填 | — |
| `nextCursor` | schema | 必填 | — |

### `drama.source.coverage.read`

副作用 `read`。同一固定输入ref与cursor返回相同分页内容和原读取回执；不修改采用状态。

| 输入字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `inputRefId` | string | 必填 | maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `scopeId` | string | 必填 | maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |

输出 `CreativeSourceCoverageResult`，字段如下。

| 输出字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `sourceRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `scopeId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `readRangeIds` | array<string> [0..200] | 必填 | — |
| `extractedRangeIds` | array<string> [0..200] | 必填 | — |
| `evidencedClaimIds` | array<string> [0..200] | 必填 | — |
| `resolvedConflictIds` | array<string> [0..200] | 必填 | — |
| `unresolvedRangeIds` | array<string> [0..200] | 必填 | — |
| `complete` | boolean | 必填 | — |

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

### `drama.story.outline.propose`

副作用 `proposal`。绑定既有Production task身份、callId、输入digest和参数digest；同键同参回原proposal，同键异参拒绝，不因超时再建身份。

| 输入字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `expectedInputDigest` | string | 必填 | pattern=^[a-f0-9]{64}$ |
| `payload` | StoryOutlineProposal | 必填 | — |
| `payload.baseRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.targetEpisodeIds` | array<string> [1..200] | 必填 | — |
| `payload.premise` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.characterArcs` | array<CreativeArc> [1..100] | 必填 | — |
| `payload.characterArcs[].characterId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.characterArcs[].initial` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.characterArcs[].goal` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.characterArcs[].turns` | array<string> [1..100] | 必填 | — |
| `payload.characterArcs[].ending` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.episodes` | array<CreativeOutlineEpisode> [1..200] | 必填 | — |
| `payload.episodes[].episodeId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.episodes[].function` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.episodes[].openingStateIds` | array<string> [0..200] | 必填 | — |
| `payload.episodes[].keyBeats` | array<CreativeOutlineBeat> [1..100] | 必填 | — |
| `payload.episodes[].keyBeats[].beatId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.episodes[].keyBeats[].action` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.episodes[].keyBeats[].consequence` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.episodes[].keyBeats[].factIds` | array<string> [0..200] | 必填 | — |
| `payload.episodes[].endingStateIds` | array<string> [0..200] | 必填 | — |
| `payload.episodes[].reveals` | array<CreativeReveal> [0..200] | 必填 | — |
| `payload.episodes[].reveals[].factId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.episodes[].reveals[].knowerIds` | array<string> [1..50] | 必填 | — |
| `payload.episodes[].reveals[].revealEventId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.episodes[].sourceEvidenceIds` | array<string> [0..200] | 必填 | — |
| `payload.payoffs` | array<CreativeSetupPayoff> [0..200] | 必填 | — |
| `payload.payoffs[].setupBeatId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.payoffs[].payoffBeatId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.payoffs[].required` | boolean | 必填 | — |
| `payload.newAdaptationFacts` | array<CreativeAdaptationFact> [0..200] | 必填 | — |
| `payload.newAdaptationFacts[].factId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.newAdaptationFacts[].statement` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.newAdaptationFacts[].reason` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.impactTargets` | array<string> [0..200] | 必填 | — |
| `payload.unresolved` | array<string> [0..200] | 必填 | — |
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

`StoryOutlineProposal` 是 payload，公共任务/运行/交接外壳由共同协议定义。ID字段引用ContextManifest内的固定对象、证据或锚点键；符号可通过schema，不代表服务端对象存在。数组顺序不赋予采用权。完整机器合同见 `../fragments/creative.json`。

| 字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `baseRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `targetEpisodeIds` | array<string> [1..200] | 必填 | — |
| `premise` | string | 必填 | minLength=1; maxLength=12000 |
| `characterArcs` | array<CreativeArc> [1..100] | 必填 | — |
| `characterArcs[].characterId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `characterArcs[].initial` | string | 必填 | minLength=1; maxLength=12000 |
| `characterArcs[].goal` | string | 必填 | minLength=1; maxLength=12000 |
| `characterArcs[].turns` | array<string> [1..100] | 必填 | — |
| `characterArcs[].ending` | string | 必填 | minLength=1; maxLength=12000 |
| `episodes` | array<CreativeOutlineEpisode> [1..200] | 必填 | — |
| `episodes[].episodeId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `episodes[].function` | string | 必填 | minLength=1; maxLength=12000 |
| `episodes[].openingStateIds` | array<string> [0..200] | 必填 | — |
| `episodes[].keyBeats` | array<CreativeOutlineBeat> [1..100] | 必填 | — |
| `episodes[].keyBeats[].beatId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `episodes[].keyBeats[].action` | string | 必填 | minLength=1; maxLength=12000 |
| `episodes[].keyBeats[].consequence` | string | 必填 | minLength=1; maxLength=12000 |
| `episodes[].keyBeats[].factIds` | array<string> [0..200] | 必填 | — |
| `episodes[].endingStateIds` | array<string> [0..200] | 必填 | — |
| `episodes[].reveals` | array<CreativeReveal> [0..200] | 必填 | — |
| `episodes[].reveals[].factId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `episodes[].reveals[].knowerIds` | array<string> [1..50] | 必填 | — |
| `episodes[].reveals[].revealEventId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `episodes[].sourceEvidenceIds` | array<string> [0..200] | 必填 | — |
| `payoffs` | array<CreativeSetupPayoff> [0..200] | 必填 | — |
| `payoffs[].setupBeatId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payoffs[].payoffBeatId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payoffs[].required` | boolean | 必填 | — |
| `newAdaptationFacts` | array<CreativeAdaptationFact> [0..200] | 必填 | — |
| `newAdaptationFacts[].factId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `newAdaptationFacts[].statement` | string | 必填 | minLength=1; maxLength=12000 |
| `newAdaptationFacts[].reason` | string | 必填 | minLength=1; maxLength=12000 |
| `impactTargets` | array<string> [0..200] | 必填 | — |
| `unresolved` | array<string> [0..200] | 必填 | — |

## 质量分层与返工路由

任务声明的validatorIds：`schema.StoryOutlineProposal`, `creative.evidence_bindings`, `story.target_episode_coverage`, `story.temporal_graph`, `story.locked_fact_review`。`schema.*`/引用/权限/版本/集合检查失败必须拒收；语义finding交独立角色复核；创作选择保留有权人的决定。不得用schema通过替代专业质量。

| errorCode | 返工TaskType | 保留 | 失效 | 结束判断 |
| --- | --- | --- | --- | --- |
| `STORY_EPISODE_COVERAGE_GAP` | `story.revise` | valid_episode_outlines | coverage_completion | 目标集ID集合与产出集合相等且无占位内容。 |
| `STORY_KNOWLEDGE_TIME_CONFLICT` | `story.revise` | source_evidence, world_facts | affected_reveal_and_episode_states | 故事时间与角色知情时点闭合。 |
| `STORY_LOCKED_FACT_CHANGED` | `producer.detail.resolve` | adopted_outline, original_proposal | unapproved_change | 等待锁定项决策；既有采用内容不直接改写。 |

报告/决定沿共同版本化交接协议记录，复用既有Production task ID；`production_handoffs`是人工takeover/return，不能充当本岗位签收。未决项不得被下游默认接受；修订保留旧产物与决策证据，输入revision变化由影响清单回开受影响项。

## 可执行合同样例

以下均为完整payload。合法仅指闭对象、字段类型和静态任务路由通过，不宣称真实对象存在、语义合格或已获得采用。

### head_writer.valid

`story.outline`；expectedValid=true。仅证明合同形状及静态任务路由；符号ref不存在性、引用内容与专业语义另由服务端/审阅判断。

```json
{
  "baseRefId": "in-outline",
  "targetEpisodeIds": [
    "ep-1"
  ],
  "premise": "一次信封交接改变乙的处境",
  "characterArcs": [
    {
      "characterId": "char-b",
      "initial": "不知道封口被拆",
      "goal": "弄清甲为什么交信",
      "turns": [
        "接过信封",
        "发现封口破损"
      ],
      "ending": "意识到自己被牵连"
    }
  ],
  "episodes": [
    {
      "episodeId": "ep-1",
      "function": "完成交接并揭示异常",
      "openingStateIds": [
        "state-a-holds"
      ],
      "keyBeats": [
        {
          "beatId": "beat-reveal",
          "action": "乙查看封口",
          "consequence": "乙知道信封已被拆开",
          "factIds": [
            "fact-broken-seal"
          ]
        }
      ],
      "endingStateIds": [
        "state-b-knows"
      ],
      "reveals": [
        {
          "factId": "fact-broken-seal",
          "knowerIds": [
            "char-b"
          ],
          "revealEventId": "event-open-check"
        }
      ],
      "sourceEvidenceIds": []
    }
  ],
  "payoffs": [],
  "newAdaptationFacts": [],
  "impactTargets": [],
  "unresolved": []
}
```

### head_writer.missing_required

`story.outline`；expectedValid=false。缺少必填字段 baseRefId

```json
{
  "targetEpisodeIds": [
    "ep-1"
  ],
  "premise": "一次信封交接改变乙的处境",
  "characterArcs": [
    {
      "characterId": "char-b",
      "initial": "不知道封口被拆",
      "goal": "弄清甲为什么交信",
      "turns": [
        "接过信封",
        "发现封口破损"
      ],
      "ending": "意识到自己被牵连"
    }
  ],
  "episodes": [
    {
      "episodeId": "ep-1",
      "function": "完成交接并揭示异常",
      "openingStateIds": [
        "state-a-holds"
      ],
      "keyBeats": [
        {
          "beatId": "beat-reveal",
          "action": "乙查看封口",
          "consequence": "乙知道信封已被拆开",
          "factIds": [
            "fact-broken-seal"
          ]
        }
      ],
      "endingStateIds": [
        "state-b-knows"
      ],
      "reveals": [
        {
          "factId": "fact-broken-seal",
          "knowerIds": [
            "char-b"
          ],
          "revealEventId": "event-open-check"
        }
      ],
      "sourceEvidenceIds": []
    }
  ],
  "payoffs": [],
  "newAdaptationFacts": [],
  "impactTargets": [],
  "unresolved": []
}
```

### head_writer.forbidden_auto_adopt

`story.outline`；expectedValid=false。闭对象拒绝未知autoAdopt；岗位无自动采用权限。

```json
{
  "baseRefId": "in-outline",
  "targetEpisodeIds": [
    "ep-1"
  ],
  "premise": "一次信封交接改变乙的处境",
  "characterArcs": [
    {
      "characterId": "char-b",
      "initial": "不知道封口被拆",
      "goal": "弄清甲为什么交信",
      "turns": [
        "接过信封",
        "发现封口破损"
      ],
      "ending": "意识到自己被牵连"
    }
  ],
  "episodes": [
    {
      "episodeId": "ep-1",
      "function": "完成交接并揭示异常",
      "openingStateIds": [
        "state-a-holds"
      ],
      "keyBeats": [
        {
          "beatId": "beat-reveal",
          "action": "乙查看封口",
          "consequence": "乙知道信封已被拆开",
          "factIds": [
            "fact-broken-seal"
          ]
        }
      ],
      "endingStateIds": [
        "state-b-knows"
      ],
      "reveals": [
        {
          "factId": "fact-broken-seal",
          "knowerIds": [
            "char-b"
          ],
          "revealEventId": "event-open-check"
        }
      ],
      "sourceEvidenceIds": []
    }
  ],
  "payoffs": [],
  "newAdaptationFacts": [],
  "impactTargets": [],
  "unresolved": [],
  "autoAdopt": true
}
```

## 专业失败例与验收用例

1. targetEpisodeIds给ep-1至ep-60，输出只有ep-1至ep-3，其他用“后续展开”。本地集合检查拒STORY_EPISODE_COVERAGE_GAP；只补缺集，已通过三集保留。即使episodes数组补齐六十个空泛占位，也须语义拒收。
2. 第三集角色质疑信封被拆，但第七集回忆才第一次让该角色看见破损；叙述顺序变化掩盖了角色无来源的知情。退STORY_KNOWLEDGE_TIME_CONFLICT；检查故事时刻与revealEventId，不机械按集序拒绝合法倒叙。

story.state.read要求storyTimeRefId解析到任务固定时间图；返回belief/knowledge不得转写为world_fact。impact.preview仅计算固定proposal的依赖闭包，reviewTargetIds表示必须复核，invalidatedTargetIds表示无法继续沿旧输入执行，两者都不授权删候选或新建付费Run。提交的新outline须与baseRefId和expectedInputDigest一致；旧采用稿在决策前持续权威。
