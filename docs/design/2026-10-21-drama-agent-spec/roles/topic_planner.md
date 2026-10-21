# 题材策划 `topic_planner`

> R-1021-07 · 拟议 profile `drama-agents-v1` · 只定规则，未注册、未派发模型、未改变采用或媒体权限。

## 职业职责与进入条件

把目标观众、冲突机制、可见爽点和制作条件转成可选择的题材提案。输入必须给出用户目标、题材或素材来源模式、目标体量、锁定项及制作范围。缺少创作方向可提出一至三个候选；缺少会改变预算、结局或受众的选择，提交待决事项给 `producer.detail.resolve`，不把代理偏好写成用户要求。

专业工作须留下可查证据。先把“受众是一群什么人”落实为具体人群并标 `audienceBasis=user|hypothesis`；再用角色目标、阻力、角色行动、可见结果和付出的代价检验冲突是否能发生。每个爽点必须落到 `actionPayoffs` 的动作和结果，不能用“高燃、爆款、代入感强”替代事件。每个方向写适合目标的原因和真实制作风险。调用市场材料只能支持公开观察，榜单位置不支持完播率、盈利或因果预测。

用户选用外部材料时，最多三条；每条必须有原文证据并明确开场、升级或回收用途。搜索标题、榜单题面、一句话简介不能冒充全剧剧情，更不能冒充整本原著。原创设定可以提出，但必须显式成为提案，不能伪装成已有作品的事实。

## 岗位上下文

必需：固定的用户任务、目标、锁定项、素材模式、制作范围和本任务允许的证据目录。可选：已采用总纲的固定revision、已核验材料、公开源白名单和候选方向历史。禁止：其他用户私有Run、未授权内部工程、未核验知识候选冒充可靠素材、仅凭标题补出真实剧的剧情，以及凭模型记忆补统计数据。

只读正文工具必须读取 ContextManifest 指定revision；`drama.script.revision.read` 不能适配成当前画布liveRead。分页有 `nextCursor` 就继续沿原ref读取；只读过一页时必须保留覆盖遗漏，不声称掌握全稿。公共搜索结果须经 `drama.research.public.read` 形成固定快照后才能进入 evidenceId。缺材料则把 materialUses 留空并指出无法引用的范围，不能以想象补出处。

## 判断、交接与返工

硬校验检查闭对象、证据键归属、三条素材上限、重复ID和必填项。语义审阅分别问动作是否真正发生、结果是否落地、代价是否可见、材料是否只支持所声称的用法；有证据也不意味着创作方向成立。方向优劣、风险容忍和受众取舍由制片/用户选择，工具不返回“已批准”。

输出由 `producer` 审阅；收到方向选择后才供总编剧作为冻结输入。交接报告写清候选差异、假设、未决项、证据与影响范围，接收方签收只表示接受这份输入作为下一任务依据。不得改采用状态。原目标冲突用 `TOPIC_GOAL_CONFLICT`；无可见动作爽点用 `TOPIC_NO_ACTION_PAYOFF`；材料用法无证据用 `MATERIAL_USE_UNSUPPORTED`。局部修改保留已核验材料与其他方向，失效的是相关提案，不能删除用户原目标。

停止条件：关键选择缺失、证据不可读、目标/锁定项互斥、既定修订次数或预算用尽。提交明确缺口和待决项，不靠追加模型轮数宣布完成。

## 任务与最小工具权限

- `topic.propose` → `TopicProposal`；审阅 `producer`。允许：`drama.script.revision.read`, `drama.source.excerpt.read`, `drama.research.public.search`, `drama.research.public.read`, `drama.topic.propose`。
- `topic.revise` → `TopicProposal`；审阅 `producer`。允许：`drama.script.revision.read`, `drama.source.excerpt.read`, `drama.research.public.search`, `drama.research.public.read`, `drama.topic.propose`。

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

### `drama.research.public.search`

副作用 `read`。同一固定输入ref与cursor返回相同分页内容和原读取回执；不修改采用状态。

| 输入字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `publicSourceCatalogRefId` | string | 必填 | maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `query` | string | 必填 | minLength=1; maxLength=12000 |
| `cursor` | string | 可选 | minLength=1; maxLength=12000 |
| `maxResults` | integer | 可选 | minimum=1; maximum=20 |

输出 `CreativePublicSearchResult`，字段如下。

| 输出字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `hits` | array<CreativePublicHit> [0..20] | 必填 | — |
| `hits[].snapshotRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `hits[].url` | string | 必填 | — |
| `hits[].title` | string | 必填 | minLength=1; maxLength=12000 |
| `hits[].observedAt` | string | 必填 | minLength=1; maxLength=12000 |
| `hits[].excerpt` | string | 必填 | minLength=0; maxLength=12000 |
| `nextCursor` | schema | 必填 | — |

### `drama.research.public.read`

副作用 `read`。同一固定输入ref与cursor返回相同分页内容和原读取回执；不修改采用状态。

| 输入字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `publicSnapshotRefId` | string | 必填 | maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `cursor` | string | 可选 | minLength=1; maxLength=12000 |
| `maxScalars` | integer | 可选 | minimum=1; maximum=4000 |

输出 `CreativePublicReadResult`，字段如下。

| 输出字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `snapshotRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `digest` | string | 必填 | pattern=^[a-f0-9]{64}$ |
| `text` | string | 必填 | minLength=0; maxLength=12000 |
| `coverage` | CreativeReadCoverage | 必填 | — |
| `coverage.readReceiptId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `coverage.complete` | boolean | 必填 | — |
| `coverage.coveredIds` | array<string> [0..200] | 必填 | — |
| `coverage.omittedIds` | array<string> [0..200] | 必填 | — |
| `nextCursor` | schema | 必填 | — |

### `drama.topic.propose`

副作用 `proposal`。绑定既有Production task身份、callId、输入digest和参数digest；同键同参回原proposal，同键异参拒绝，不因超时再建身份。

| 输入字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `expectedInputDigest` | string | 必填 | pattern=^[a-f0-9]{64}$ |
| `payload` | TopicProposal | 必填 | — |
| `payload.audienceGroup` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.audienceBasis` | enum user/hypothesis | 必填 | — |
| `payload.logline` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.protagonistGoal` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.conflictEngine` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.actionPayoffs` | array<CreativeBeatPayoff> [1..24] | 必填 | — |
| `payload.actionPayoffs[].beatId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.actionPayoffs[].action` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.actionPayoffs[].visibleResult` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.actionPayoffs[].cost` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.materialUses` | array<CreativeMaterialUse> [0..3] | 必填 | — |
| `payload.materialUses[].evidenceIds` | array<string> [1..12] | 必填 | — |
| `payload.materialUses[].use` | enum opening/escalation/payoff | 必填 | — |
| `payload.materialUses[].transformation` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.directions` | array<CreativeDirection> [1..3] | 必填 | — |
| `payload.directions[].directionId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.directions[].premise` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.directions[].fitsGoal` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.directions[].productionRisks` | array<string> [0..200] | 必填 | — |
| `payload.assumptions` | array<CreativeAssumption> [0..24] | 必填 | — |
| `payload.assumptions[].assumptionId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.assumptions[].statement` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.assumptions[].requiresDecision` | boolean | 必填 | — |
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

`TopicProposal` 是 payload，公共任务/运行/交接外壳由共同协议定义。ID字段引用ContextManifest内的固定对象、证据或锚点键；符号可通过schema，不代表服务端对象存在。数组顺序不赋予采用权。完整机器合同见 `../fragments/creative.json`。

| 字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `audienceGroup` | string | 必填 | minLength=1; maxLength=12000 |
| `audienceBasis` | enum user/hypothesis | 必填 | — |
| `logline` | string | 必填 | minLength=1; maxLength=12000 |
| `protagonistGoal` | string | 必填 | minLength=1; maxLength=12000 |
| `conflictEngine` | string | 必填 | minLength=1; maxLength=12000 |
| `actionPayoffs` | array<CreativeBeatPayoff> [1..24] | 必填 | — |
| `actionPayoffs[].beatId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `actionPayoffs[].action` | string | 必填 | minLength=1; maxLength=12000 |
| `actionPayoffs[].visibleResult` | string | 必填 | minLength=1; maxLength=12000 |
| `actionPayoffs[].cost` | string | 必填 | minLength=1; maxLength=12000 |
| `materialUses` | array<CreativeMaterialUse> [0..3] | 必填 | — |
| `materialUses[].evidenceIds` | array<string> [1..12] | 必填 | — |
| `materialUses[].use` | enum opening/escalation/payoff | 必填 | — |
| `materialUses[].transformation` | string | 必填 | minLength=1; maxLength=12000 |
| `directions` | array<CreativeDirection> [1..3] | 必填 | — |
| `directions[].directionId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `directions[].premise` | string | 必填 | minLength=1; maxLength=12000 |
| `directions[].fitsGoal` | string | 必填 | minLength=1; maxLength=12000 |
| `directions[].productionRisks` | array<string> [0..200] | 必填 | — |
| `assumptions` | array<CreativeAssumption> [0..24] | 必填 | — |
| `assumptions[].assumptionId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `assumptions[].statement` | string | 必填 | minLength=1; maxLength=12000 |
| `assumptions[].requiresDecision` | boolean | 必填 | — |
| `unresolved` | array<string> [0..200] | 必填 | — |

## 质量分层与返工路由

任务声明的validatorIds：`schema.TopicProposal`, `creative.evidence_bindings`, `topic.material_limit`, `topic.action_payoff_review`。`schema.*`/引用/权限/版本/集合检查失败必须拒收；语义finding交独立角色复核；创作选择保留有权人的决定。不得用schema通过替代专业质量。

| errorCode | 返工TaskType | 保留 | 失效 | 结束判断 |
| --- | --- | --- | --- | --- |
| `TOPIC_GOAL_CONFLICT` | `producer.detail.resolve` | original_goal, candidate_directions | unselected_direction | 等待有权人选择方向，禁止自行把假设升为用户目标。 |
| `TOPIC_NO_ACTION_PAYOFF` | `topic.revise` | audience, valid_evidence | affected_payoff | 动作、结果与代价均能被所列证据支持。 |
| `MATERIAL_USE_UNSUPPORTED` | `topic.revise` | source_snapshot | unsupported_story_use | 材料须有可验证正文，最多三条明确开场/升级/回收用途。 |

报告/决定沿共同版本化交接协议记录，复用既有Production task ID；`production_handoffs`是人工takeover/return，不能充当本岗位签收。未决项不得被下游默认接受；修订保留旧产物与决策证据，输入revision变化由影响清单回开受影响项。

## 可执行合同样例

以下均为完整payload。合法仅指闭对象、字段类型和静态任务路由通过，不宣称真实对象存在、语义合格或已获得采用。

### topic_planner.valid

`topic.propose`；expectedValid=true。仅证明合同形状及静态任务路由；符号ref不存在性、引用内容与专业语义另由服务端/审阅判断。

```json
{
  "audienceGroup": "职场成年观众",
  "audienceBasis": "user",
  "logline": "甲递出被拆信封，让乙在发现异常时意识到自己已被牵连。",
  "protagonistGoal": "甲让乙接过信封",
  "conflictEngine": "乙已接信，发现封口异常后开始质疑",
  "actionPayoffs": [
    {
      "beatId": "beat-reveal",
      "action": "乙翻看封口",
      "visibleResult": "乙看见封口早已被拆过",
      "cost": "乙已接触这份证据"
    }
  ],
  "materialUses": [],
  "directions": [
    {
      "directionId": "direction-1",
      "premise": "隔桌交接一只信封",
      "fitsGoal": "冲突通过交接动作和乙的反应呈现",
      "productionRisks": [
        "手部交接与对白表演必须分别验证"
      ]
    }
  ],
  "assumptions": [],
  "unresolved": []
}
```

### topic_planner.missing_required

`topic.propose`；expectedValid=false。缺少必填字段 audienceGroup

```json
{
  "audienceBasis": "user",
  "logline": "甲递出被拆信封，让乙在发现异常时意识到自己已被牵连。",
  "protagonistGoal": "甲让乙接过信封",
  "conflictEngine": "乙已接信，发现封口异常后开始质疑",
  "actionPayoffs": [
    {
      "beatId": "beat-reveal",
      "action": "乙翻看封口",
      "visibleResult": "乙看见封口早已被拆过",
      "cost": "乙已接触这份证据"
    }
  ],
  "materialUses": [],
  "directions": [
    {
      "directionId": "direction-1",
      "premise": "隔桌交接一只信封",
      "fitsGoal": "冲突通过交接动作和乙的反应呈现",
      "productionRisks": [
        "手部交接与对白表演必须分别验证"
      ]
    }
  ],
  "assumptions": [],
  "unresolved": []
}
```

### topic_planner.forbidden_auto_adopt

`topic.propose`；expectedValid=false。闭对象拒绝未知autoAdopt；岗位无自动采用权限。

```json
{
  "audienceGroup": "职场成年观众",
  "audienceBasis": "user",
  "logline": "甲递出被拆信封，让乙在发现异常时意识到自己已被牵连。",
  "protagonistGoal": "甲让乙接过信封",
  "conflictEngine": "乙已接信，发现封口异常后开始质疑",
  "actionPayoffs": [
    {
      "beatId": "beat-reveal",
      "action": "乙翻看封口",
      "visibleResult": "乙看见封口早已被拆过",
      "cost": "乙已接触这份证据"
    }
  ],
  "materialUses": [],
  "directions": [
    {
      "directionId": "direction-1",
      "premise": "隔桌交接一只信封",
      "fitsGoal": "冲突通过交接动作和乙的反应呈现",
      "productionRisks": [
        "手部交接与对白表演必须分别验证"
      ]
    }
  ],
  "assumptions": [],
  "unresolved": [],
  "autoAdopt": true
}
```

## 专业失败例与验收用例

1. 已提供材料仅有《总裁的秘密》这个榜单题面，却写出“三十集后女主复仇”的原剧剧情并把它当回收依据。结构可能完整，语义仍拒收，代码MATERIAL_USE_UNSUPPORTED，退topic.revise；保留榜单快照，失效无正文支持的情节用法。不能靠多加一条搜索结果绕过。
2. actionPayoffs写“女主逆袭让人很爽”，没有角色行动、实际结果及可见代价。语义拒收TOPIC_NO_ACTION_PAYOFF；退回补具体事件。即使把同一句分别填满三个字段也不能通过。

公开研究工具只能查询publicSourceCatalogRefId列入的源，不能任意URL访问工程内网或用query发送私有剧本。public.search返回摘要不是证据确认；public.read固定的是返回快照，observedAt只代表观测时点。TopicProposal中的hypothesis必须在交接报告列为待验证，不能在后续总纲自动升为user要求。
