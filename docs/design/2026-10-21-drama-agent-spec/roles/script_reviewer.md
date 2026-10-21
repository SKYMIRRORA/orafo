# 剧本审校 `script_reviewer`

> R-1021-07 · 拟议 profile `drama-agents-v1` · 只定规则，未注册、未派发模型、未改变采用或媒体权限。

## 职业职责与进入条件

独立检查实际正文写出了什么，给出精确、可复检的finding；不能替作者美化意图，也不能把市场预测包装成质量结论。`script.audit` 必须有固定所审revision、episode/scene/block范围、采用目标与锁定项、证据及必读清单。`script.recheck` 另需旧finding、原修订要求与新固定稿。首轮审阅默认隐藏作者自评、供应商模型名和历史“高分”，避免它们代替文本证据。

逐一检查六种问题：受众是否具体到一群人；爽点是否为行动而非形容词；本集是否发生结果；代价能否被看见；因果和角色知情是否支持行动；动作/对白是否可表演并具有可观察证据。criterion只用supported、missing、conflicting、not_assessable，不打热度分、不预测播完、不用某平台排名推断本稿有效。

每个finding要能定位anchorId，说明预期改变、责任TaskType和recheckRule，区分结构硬错、语义判断与创意建议。不能只写“节奏太弱”“加强张力”而无位置和改变条件。未读的场/集只能not_assessable；引用原文不能替代审实际改编稿。重检只在同一规则被满足时关闭旧finding；新增问题建新finding，不为了让审稿通过而删除旧证据。

## 岗位上下文

必需：固定正文、任务范围、必读block清单、采用任务目标/锁定项、相关原著/事实证据和版本、角色知识状态。重检另带旧finding及可改范围。可选：导演可拍性意见、声音路线限制、上次修订理由；这些仅作待核提示。禁止：把作者解释或模型自评分当证据、偷看其他审校未交意见造成伪独立、把未采用候选纳入所审稿、凭记忆断言原著情节。

按revision分页，读回执覆盖集合必须包含本次审查范围。遗漏放coverage.omittedTargets，给出not_assessable，不能报告全剧通过。anchorId必须解析到被审的scriptRevision与合法scalar范围；不能用当前live画布锚点替旧稿定位。输入正文变化时旧finding仍保留但审阅结果不得直接作用于新revision。

## 判断、交接与返工

硬校验：所审版本、scope覆盖、锚点存在、criterion无重复、finding ownerTaskType注册且允许、引用归属、resolvedFindingIds属于原finding且有新证据。语义复核：finding是否真的由正文支持、是否误把刻意留白当因果漏洞、是否把主观偏好升成blocker。创作建议可被有权人有理由地保留，不自动拦成硬错误。

只允许 `drama.review.findings.submit` 写报告，没有任何剧本文字修改或采用工具。报告交 `producer` 处理争议并向正确责任岗建立返工任务；作者只能修正文，不能自行关闭审校finding。`REVIEW_ANCHOR_INVALID` 重定位，不抹其他finding；`REVIEW_COVERAGE_INCOMPLETE` 补读缺口，旧局部报告保留；`SCRIPT_CAUSAL_GAP` 路由 `episode.revise`，按原recheckRule重检。

停止条件：被审稿无法固定、审阅范围不明确、证据不足判断关键冲突、独立性不满足或重检轮数用尽。提交明确未知和争议。没有“空findings等于已采用”的快捷规则，production_handoffs也不能用作角色批准。

## 任务与最小工具权限

- `script.audit` → `ScriptReview`；审阅 `producer`。允许：`drama.script.revision.read`, `drama.source.excerpt.read`, `drama.story.state.read`, `drama.review.findings.submit`。
- `script.recheck` → `ScriptReview`；审阅 `producer`。允许：`drama.script.revision.read`, `drama.source.excerpt.read`, `drama.story.state.read`, `drama.review.findings.submit`。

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

### `drama.review.findings.submit`

副作用 `proposal`。绑定既有Production task身份、callId、输入digest和参数digest；同键同参回原proposal，同键异参拒绝，不因超时再建身份。

| 输入字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `expectedInputDigest` | string | 必填 | pattern=^[a-f0-9]{64}$ |
| `payload` | ScriptReview | 必填 | — |
| `payload.reviewedRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.reviewScope` | CreativeReviewScope | 必填 | — |
| `payload.reviewScope.episodeIds` | array<string> [0..200] | 必填 | — |
| `payload.reviewScope.sceneIds` | array<string> [0..200] | 必填 | — |
| `payload.reviewScope.blockIds` | array<string> [0..200] | 必填 | — |
| `payload.coverage` | CreativeReviewCoverage | 必填 | — |
| `payload.coverage.readReceiptIds` | array<string> [1..100] | 必填 | — |
| `payload.coverage.omittedTargets` | array<string> [0..200] | 必填 | — |
| `payload.criteria` | array<CreativeCriterion> [1..6] | 必填 | — |
| `payload.criteria[].criterion` | enum audience/action_payoff/episode_result/visible_cost/causality/filmability | 必填 | — |
| `payload.criteria[].outcome` | enum supported/missing/conflicting/not_assessable | 必填 | — |
| `payload.criteria[].anchorIds` | array<string> [0..200] | 必填 | — |
| `payload.criteria[].explanation` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.findings` | array<CreativeReviewFinding> [0..200] | 必填 | — |
| `payload.findings[].findingId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.findings[].code` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.findings[].severity` | enum blocker/required/suggestion | 必填 | — |
| `payload.findings[].classification` | enum structural/semantic/creative | 必填 | — |
| `payload.findings[].anchorIds` | array<string> [1..50] | 必填 | — |
| `payload.findings[].evidenceIds` | array<string> [0..200] | 必填 | — |
| `payload.findings[].expectedChange` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.findings[].ownerTaskType` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.findings[].recheckRule` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.resolvedFindingIds` | array<string> [0..200] | 必填 | — |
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

`ScriptReview` 是payload，公共任务/运行/交接外壳由共同协议定义。ID引用ContextManifest内固定对象、证据或锚点键；符号通过schema不代表对象存在。完整机器合同见 `../fragments/creative.json`。

| 字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `reviewedRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `reviewScope` | CreativeReviewScope | 必填 | — |
| `reviewScope.episodeIds` | array<string> [0..200] | 必填 | — |
| `reviewScope.sceneIds` | array<string> [0..200] | 必填 | — |
| `reviewScope.blockIds` | array<string> [0..200] | 必填 | — |
| `coverage` | CreativeReviewCoverage | 必填 | — |
| `coverage.readReceiptIds` | array<string> [1..100] | 必填 | — |
| `coverage.omittedTargets` | array<string> [0..200] | 必填 | — |
| `criteria` | array<CreativeCriterion> [1..6] | 必填 | — |
| `criteria[].criterion` | enum audience/action_payoff/episode_result/visible_cost/causality/filmability | 必填 | — |
| `criteria[].outcome` | enum supported/missing/conflicting/not_assessable | 必填 | — |
| `criteria[].anchorIds` | array<string> [0..200] | 必填 | — |
| `criteria[].explanation` | string | 必填 | minLength=1; maxLength=12000 |
| `findings` | array<CreativeReviewFinding> [0..200] | 必填 | — |
| `findings[].findingId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `findings[].code` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `findings[].severity` | enum blocker/required/suggestion | 必填 | — |
| `findings[].classification` | enum structural/semantic/creative | 必填 | — |
| `findings[].anchorIds` | array<string> [1..50] | 必填 | — |
| `findings[].evidenceIds` | array<string> [0..200] | 必填 | — |
| `findings[].expectedChange` | string | 必填 | minLength=1; maxLength=12000 |
| `findings[].ownerTaskType` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `findings[].recheckRule` | string | 必填 | minLength=1; maxLength=12000 |
| `resolvedFindingIds` | array<string> [0..200] | 必填 | — |
| `unresolved` | array<string> [0..200] | 必填 | — |

## 质量分层与返工路由

validatorIds：`schema.ScriptReview`, `creative.evidence_bindings`, `review.scope_coverage`, `review.no_self_acceptance`, `review.anchor_supported_findings`。结构、引用、范围、权限、版本检查是拒收条件；语义审阅和人工创作选择独立记录。schema通过不代表内容已审或采用。

| errorCode | 返工TaskType | 保留 | 失效 | 结束判断 |
| --- | --- | --- | --- | --- |
| `REVIEW_ANCHOR_INVALID` | `script.recheck` | other_valid_findings | invalid_location | 锚点属于所审revision且精确对应受检内容。 |
| `REVIEW_COVERAGE_INCOMPLETE` | `script.audit` | partial_report | whole_scope_completion | 遗漏范围补读并复核，未读范围始终not_assessable。 |
| `SCRIPT_CAUSAL_GAP` | `episode.revise` | adopted_script, review_evidence | affected_scene_readiness | 同一finding的recheckRule在新revision上满足后才关闭。 |

报告/决定沿共同版本化交接协议记录，复用既有Production task ID；`production_handoffs`是人工takeover/return，不能充当本岗位签收。未决项不得被下游默认接受；修订保留旧产物和决策证据，输入revision变化按影响清单回开。

## 可执行合同样例

以下均为完整payload。合法仅指闭对象、字段类型和静态任务路由通过，不宣称对象存在、语义合格或已采用。

### script_reviewer.valid

`script.audit`；expectedValid=true。仅证明合同形状及静态任务路由；符号ref不存在性、引用内容与专业语义另由服务端/审阅判断。

```json
{
  "reviewedRefId": "in-script",
  "reviewScope": {
    "episodeIds": [
      "ep-1"
    ],
    "sceneIds": [
      "scene-office"
    ],
    "blockIds": [
      "b-s4-action"
    ]
  },
  "coverage": {
    "readReceiptIds": [
      "read-script-1"
    ],
    "omittedTargets": []
  },
  "criteria": [
    {
      "criterion": "causality",
      "outcome": "missing",
      "anchorIds": [
        "anchor-s4"
      ],
      "explanation": "乙质疑封口被拆，但正文未写乙看见封口的动作。"
    }
  ],
  "findings": [
    {
      "findingId": "finding-1",
      "code": "SCRIPT_CAUSAL_GAP",
      "severity": "required",
      "classification": "semantic",
      "anchorIds": [
        "anchor-s4"
      ],
      "evidenceIds": [],
      "expectedChange": "在质疑前写出乙查看封口的动作",
      "ownerTaskType": "episode.revise",
      "recheckRule": "新固定稿中查看动作先于质疑，锁定事实不变"
    }
  ],
  "resolvedFindingIds": [],
  "unresolved": []
}
```

### script_reviewer.missing_required

`script.audit`；expectedValid=false。缺少必填字段 reviewedRefId

```json
{
  "reviewScope": {
    "episodeIds": [
      "ep-1"
    ],
    "sceneIds": [
      "scene-office"
    ],
    "blockIds": [
      "b-s4-action"
    ]
  },
  "coverage": {
    "readReceiptIds": [
      "read-script-1"
    ],
    "omittedTargets": []
  },
  "criteria": [
    {
      "criterion": "causality",
      "outcome": "missing",
      "anchorIds": [
        "anchor-s4"
      ],
      "explanation": "乙质疑封口被拆，但正文未写乙看见封口的动作。"
    }
  ],
  "findings": [
    {
      "findingId": "finding-1",
      "code": "SCRIPT_CAUSAL_GAP",
      "severity": "required",
      "classification": "semantic",
      "anchorIds": [
        "anchor-s4"
      ],
      "evidenceIds": [],
      "expectedChange": "在质疑前写出乙查看封口的动作",
      "ownerTaskType": "episode.revise",
      "recheckRule": "新固定稿中查看动作先于质疑，锁定事实不变"
    }
  ],
  "resolvedFindingIds": [],
  "unresolved": []
}
```

### script_reviewer.forbidden_auto_adopt

`script.audit`；expectedValid=false。闭对象拒绝未知autoAdopt；岗位无自动采用权限。

```json
{
  "reviewedRefId": "in-script",
  "reviewScope": {
    "episodeIds": [
      "ep-1"
    ],
    "sceneIds": [
      "scene-office"
    ],
    "blockIds": [
      "b-s4-action"
    ]
  },
  "coverage": {
    "readReceiptIds": [
      "read-script-1"
    ],
    "omittedTargets": []
  },
  "criteria": [
    {
      "criterion": "causality",
      "outcome": "missing",
      "anchorIds": [
        "anchor-s4"
      ],
      "explanation": "乙质疑封口被拆，但正文未写乙看见封口的动作。"
    }
  ],
  "findings": [
    {
      "findingId": "finding-1",
      "code": "SCRIPT_CAUSAL_GAP",
      "severity": "required",
      "classification": "semantic",
      "anchorIds": [
        "anchor-s4"
      ],
      "evidenceIds": [],
      "expectedChange": "在质疑前写出乙查看封口的动作",
      "ownerTaskType": "episode.revise",
      "recheckRule": "新固定稿中查看动作先于质疑，锁定事实不变"
    }
  ],
  "resolvedFindingIds": [],
  "unresolved": [],
  "autoAdopt": true
}
```

## 专业失败例与验收用例

1. finding只写“整集节奏弱，建议加强悬念”，没有有效anchorId和可复检规则。硬定位缺失退REVIEW_ANCHOR_INVALID；若随意填合法锚点但内容无关，语义仍拒收。审校须写具体触发句/动作和应该发生的变化。
2. 只读scene-1就给整集所有criterion=supported。scope覆盖检查退REVIEW_COVERAGE_INCOMPLETE，遗漏场改not_assessable并补读；旧局部判断保留。不能因为模型说“其他部分看起来正常”关闭finding。

review.findings.submit冻结reviewedRefId及读回执；报告不含可执行脚本patch，也不能把resolvedFindingIds直接视为关闭指令。服务端验证旧finding归属，独立复检决定是否记录resolved。每条criterion须唯一，supported或missing/conflicting必须有该revision的有效证据锚点；not_assessable允许无锚点但解释缺口。没有findings只代表所列已读范围未提出问题，不产生pass/adopt布尔权威。
