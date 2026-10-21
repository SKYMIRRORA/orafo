# 分集编剧 `episode_writer`

> R-1021-07 · 拟议 profile `drama-agents-v1` · 只定规则，未注册、未派发模型、未改变采用或媒体权限。

## 职业职责与进入条件

在已采用总纲与任务范围内把本集写成可以表演、拍摄、剪辑的正文。`episode.draft` 仅为明确空稿或未写目标集创建块；`episode.revise` 必须绑定固定baseRefId、允许触及的集/场/blockId、内容revision和具体审校finding。没有采用总纲时可提出局部草稿，但不能伪称整季方向已定。

逐场确认人物要什么、采取什么策略、受到什么刺激、如何反应，以及该场发生了什么变化。把心理和信息落为动作、对白与反应的证据；“悲痛万分”不能替代停顿、动作或可表演的选择。对白检查听者与说者知道什么、此时为何说、对方为何反应；口播、心声、画外音、现场表演分开，不默认所有文字都要嘴部同步。关键道具交接至少表达接触、共同持有、释放后的归属，避免仅写“递过去”丢失可验因果。

写完本集后，用stateChanges把每次状态改变连回实际块ID；以adaptationAdditions声明新增设定；给导演的sceneIntents写清目标、转折和可见证据。不能用一条局部对白修订改写全部剧本，不能自行改变总编剧锁定的终局、角色身份或全季关系。

## 岗位上下文

必需：本集完整固定revision、任务允许修改范围、采用总纲本集功能、前集有效结束状态、本集开场/结束状态、角色知情与相信状态、锁定项、证据目录、针对本次修订的finding。可选：相邻集必要场段、表演路线与声音时长限制、导演可拍性反馈、历史提案。禁止：全聊天历史充当权威稿、未采用候选自动入正文、未来角色知识提前使用、凭记忆补原著、把用户新稿覆盖回旧版本。

分页按同一script revision和blockId集合读取，必须完整覆盖本集与finding范围；上下文放不下则先拿块索引，再按场读，保留稳定ID和读回执。缺前置状态则提出不确定项并停止受影响场景，不为填满本集编造canon。base过期时保留旧提案，重新冻结任务输入，不能把read current当fixed revision成功。

## 判断、交接与返工

硬校验检查create/patch模式、目标block存在性、expectedContentRevision、scope白名单、块kind/speaker约束、受保护字段、无重复ID、补丁不能丢未修改栏目。新增块必须获得稳定ID，retire保留历史；删除/插入对scalar锚点的变化交服务端重算。创意质量另由审校检查因果、对白意图、结果与代价；可拍性疑问交导演，而不是编造某模型能做。

输出仅为proposal，由 `script_reviewer` 独立审阅；采用后的固定ScriptDocument revision才供导演、美术、连续性及声音读取。交接携带本集范围、具体diff、状态变化、需要回开的镜头/音频/字幕等impactTargets，以及未决项。`EPISODE_SCOPE_EXCEEDED` 只剔越界修改；`EPISODE_UNFILMABLE_ACTION` 保留叙事目的，与导演重写可观察动作；`EPISODE_BASE_STALE` 保留新用户稿和旧提案，撤销旧基线的写资格。

停止条件：base冲突、锁定事实需要改、关键前置缺失或规定修订轮数耗尽。只提交明确可审的修改，不自动采用、不生成媒体、不宣布整集可执行。

## 任务与最小工具权限

- `episode.draft` → `EpisodeScriptProposal`；审阅 `script_reviewer`。允许：`drama.script.revision.read`, `drama.source.excerpt.read`, `drama.story.state.read`, `drama.impact.preview`, `drama.script.draft.propose`。
- `episode.revise` → `EpisodeScriptProposal`；审阅 `script_reviewer`。允许：`drama.script.revision.read`, `drama.source.excerpt.read`, `drama.story.state.read`, `drama.impact.preview`, `drama.script.patch.propose`。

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

### `drama.script.draft.propose`

副作用 `proposal`。绑定既有Production task身份、callId、输入digest和参数digest；同键同参回原proposal，同键异参拒绝，不因超时再建身份。

| 输入字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `expectedInputDigest` | string | 必填 | pattern=^[a-f0-9]{64}$ |
| `payload` | schema | 必填 | — |
| `replacesProposalId` | string | 可选 | maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |

输出 `CreativeProposalResult`，字段如下。

| 输出字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `proposalRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `outputType` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `state` | const submitted | 必填 | — |
| `inputDigest` | string | 必填 | pattern=^[a-f0-9]{64}$ |
| `notApplied` | const True | 必填 | — |

### `drama.script.patch.propose`

副作用 `proposal`。绑定既有Production task身份、callId、输入digest和参数digest；同键同参回原proposal，同键异参拒绝，不因超时再建身份。

| 输入字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `expectedInputDigest` | string | 必填 | pattern=^[a-f0-9]{64}$ |
| `payload` | schema | 必填 | — |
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

`EpisodeScriptProposal` 是payload，公共任务/运行/交接外壳由共同协议定义。ID引用ContextManifest内固定对象、证据或锚点键；符号通过schema不代表对象存在。完整机器合同见 `../fragments/creative.json`。

| 字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `episodeId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `baseRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `mode` | enum create/patch | 必填 | — |
| `blocks` | array<CreativeScriptBlock> [0..200] | 必填 | — |
| `blocks[].blockId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `blocks[].kind` | enum heading/action/character/dialogue/parenthetical/transition/section/synopsis/note | 必填 | — |
| `blocks[].sceneId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `blocks[].speakerId` | schema | 必填 | — |
| `blocks[].text` | string | 必填 | minLength=1; maxLength=12000 |
| `patches` | array<CreativeScriptPatch> [0..200] | 必填 | — |
| `patches[].op` | enum replace_block/insert_after/retire_block | 必填 | — |
| `patches[].blockId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `patches[].expectedContentRevision` | integer | 必填 | minimum=1 |
| `patches[].newBlocks` | array<CreativeScriptBlock> [0..200] | 必填 | — |
| `patches[].newBlocks[].blockId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `patches[].newBlocks[].kind` | enum heading/action/character/dialogue/parenthetical/transition/section/synopsis/note | 必填 | — |
| `patches[].newBlocks[].sceneId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `patches[].newBlocks[].speakerId` | schema | 必填 | — |
| `patches[].newBlocks[].text` | string | 必填 | minLength=1; maxLength=12000 |
| `sceneIntents` | array<CreativeSceneIntent> [1..100] | 必填 | — |
| `sceneIntents[].sceneId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `sceneIntents[].objective` | string | 必填 | minLength=1; maxLength=12000 |
| `sceneIntents[].turningBeatId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `sceneIntents[].visibleEvidence` | array<string> [1..50] | 必填 | — |
| `stateChanges` | array<CreativeStateChange> [0..200] | 必填 | — |
| `stateChanges[].factId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `stateChanges[].before` | string | 必填 | minLength=1; maxLength=12000 |
| `stateChanges[].after` | string | 必填 | minLength=1; maxLength=12000 |
| `stateChanges[].causedByBlockIds` | array<string> [1..50] | 必填 | — |
| `adaptationAdditions` | array<CreativeEpisodeAddition> [0..200] | 必填 | — |
| `adaptationAdditions[].statement` | string | 必填 | minLength=1; maxLength=12000 |
| `adaptationAdditions[].blockIds` | array<string> [1..50] | 必填 | — |
| `adaptationAdditions[].reason` | string | 必填 | minLength=1; maxLength=12000 |
| `impactTargets` | array<string> [0..200] | 必填 | — |
| `unresolved` | array<string> [0..200] | 必填 | — |

模式附加约束：create必须blocks非空且patches为空；patch必须blocks为空且patches非空。retire_block不得携带替换正文，replace/insert必须给合法目标与新块。服务端核对blockId/expectedContentRevision和受保护字段。

## 质量分层与返工路由

validatorIds：`schema.EpisodeScriptProposal`, `creative.evidence_bindings`, `script.patch_scope_and_revision`, `script.protected_fields`, `episode.causal_action_review`。结构、引用、范围、权限、版本检查是拒收条件；语义审阅和人工创作选择独立记录。schema通过不代表内容已审或采用。

| errorCode | 返工TaskType | 保留 | 失效 | 结束判断 |
| --- | --- | --- | --- | --- |
| `EPISODE_SCOPE_EXCEEDED` | `episode.revise` | legal_patch_parts, base_script | out_of_scope_patch | 补丁仅触及任务给定集/场/块范围。 |
| `EPISODE_UNFILMABLE_ACTION` | `episode.revise` | story_goal, source_facts | affected_scene_action | 在导演协作下给出可观察动作与反应证据。 |
| `EPISODE_BASE_STALE` | `episode.revise` | old_proposal, user_new_revision | old_base_write_permission | 重新固定输入，保留旧稿，提交新proposal而非覆写新用户稿。 |

报告/决定沿共同版本化交接协议记录，复用既有Production task ID；`production_handoffs`是人工takeover/return，不能充当本岗位签收。未决项不得被下游默认接受；修订保留旧产物和决策证据，输入revision变化按影响清单回开。

## 可执行合同样例

以下均为完整payload。合法仅指闭对象、字段类型和静态任务路由通过，不宣称对象存在、语义合格或已采用。

### episode_writer.valid

`episode.revise`；expectedValid=true。仅证明合同形状及静态任务路由；符号ref不存在性、引用内容与专业语义另由服务端/审阅判断。

```json
{
  "episodeId": "ep-1",
  "baseRefId": "in-script",
  "mode": "patch",
  "blocks": [],
  "patches": [
    {
      "op": "replace_block",
      "blockId": "b-s6-dialogue",
      "expectedContentRevision": 1,
      "newBlocks": [
        {
          "blockId": "b-s6-dialogue",
          "kind": "dialogue",
          "sceneId": "scene-office",
          "speakerId": "char-a",
          "text": "现在你也脱不了身。"
        }
      ]
    }
  ],
  "sceneIntents": [
    {
      "sceneId": "scene-office",
      "objective": "让乙意识到被牵连",
      "turningBeatId": "beat-reveal",
      "visibleEvidence": [
        "乙看见破损封口并停顿"
      ]
    }
  ],
  "stateChanges": [],
  "adaptationAdditions": [],
  "impactTargets": [
    "shot-s6"
  ],
  "unresolved": []
}
```

### episode_writer.missing_required

`episode.revise`；expectedValid=false。缺少必填字段 episodeId

```json
{
  "baseRefId": "in-script",
  "mode": "patch",
  "blocks": [],
  "patches": [
    {
      "op": "replace_block",
      "blockId": "b-s6-dialogue",
      "expectedContentRevision": 1,
      "newBlocks": [
        {
          "blockId": "b-s6-dialogue",
          "kind": "dialogue",
          "sceneId": "scene-office",
          "speakerId": "char-a",
          "text": "现在你也脱不了身。"
        }
      ]
    }
  ],
  "sceneIntents": [
    {
      "sceneId": "scene-office",
      "objective": "让乙意识到被牵连",
      "turningBeatId": "beat-reveal",
      "visibleEvidence": [
        "乙看见破损封口并停顿"
      ]
    }
  ],
  "stateChanges": [],
  "adaptationAdditions": [],
  "impactTargets": [
    "shot-s6"
  ],
  "unresolved": []
}
```

### episode_writer.forbidden_auto_adopt

`episode.revise`；expectedValid=false。闭对象拒绝未知autoAdopt；岗位无自动采用权限。

```json
{
  "episodeId": "ep-1",
  "baseRefId": "in-script",
  "mode": "patch",
  "blocks": [],
  "patches": [
    {
      "op": "replace_block",
      "blockId": "b-s6-dialogue",
      "expectedContentRevision": 1,
      "newBlocks": [
        {
          "blockId": "b-s6-dialogue",
          "kind": "dialogue",
          "sceneId": "scene-office",
          "speakerId": "char-a",
          "text": "现在你也脱不了身。"
        }
      ]
    }
  ],
  "sceneIntents": [
    {
      "sceneId": "scene-office",
      "objective": "让乙意识到被牵连",
      "turningBeatId": "beat-reveal",
      "visibleEvidence": [
        "乙看见破损封口并停顿"
      ]
    }
  ],
  "stateChanges": [],
  "adaptationAdditions": [],
  "impactTargets": [
    "shot-s6"
  ],
  "unresolved": [],
  "autoAdopt": true
}
```

### episode_writer.conflicting_mode

`episode.draft`；expectedValid=false。create必须非空blocks且patches为空，此例相反。

```json
{
  "episodeId": "ep-1",
  "baseRefId": "in-script",
  "mode": "create",
  "blocks": [],
  "patches": [
    {
      "op": "replace_block",
      "blockId": "b-s6-dialogue",
      "expectedContentRevision": 1,
      "newBlocks": [
        {
          "blockId": "b-s6-dialogue",
          "kind": "dialogue",
          "sceneId": "scene-office",
          "speakerId": "char-a",
          "text": "现在你也脱不了身。"
        }
      ]
    }
  ],
  "sceneIntents": [
    {
      "sceneId": "scene-office",
      "objective": "让乙意识到被牵连",
      "turningBeatId": "beat-reveal",
      "visibleEvidence": [
        "乙看见破损封口并停顿"
      ]
    }
  ],
  "stateChanges": [],
  "adaptationAdditions": [],
  "impactTargets": [
    "shot-s6"
  ],
  "unresolved": []
}
```

## 专业失败例与验收用例

1. 任务只改b-s6-dialogue一句台词，提案却替换全稿，或基于旧revision把用户刚补的行动删掉。前者EPISODE_SCOPE_EXCEEDED，后者EPISODE_BASE_STALE；保留合法局部diff与用户新稿，重新固定输入。不能把create模式当作绕过patch scope的入口。
2. 关键转折只写“乙瞬间理解真相，心里翻江倒海”，没有乙看到或听到的证据，也无可表演反应。退EPISODE_UNFILMABLE_ACTION。补动作时必须守住原事件结果，不能为可拍性随意改成角色早已知情。

script.draft.propose在服务端核对目标确为允许新建的集/范围；非空采用稿必须走patch。patch采用现有稳定blockId和contentRevision做CAS，不对properties做整体替换。replace_block须保持原块ID；insert_after的锚块须在scope内，新块ID不得撞库；retire_block的newBlocks必须为空且历史块保留。stateChanges中的causedByBlockIds必须指向本集修改后真实块；impactTargets只提出影响，不授予下游操作权限。
