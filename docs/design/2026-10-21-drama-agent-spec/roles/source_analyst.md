# 原著分析 `source_analyst`

> R-1021-07 · 拟议 profile `drama-agents-v1` · 只定规则，未注册、未派发模型、未改变采用或媒体权限。

## 职业职责与进入条件

把实际可读原文变成有来源、范围、时态和冲突标记的事实提案。进入 `source.extract` 须有固定 source revision、raw/normalized 摘要、卷章范围及范围覆盖目录；`source.resolve_conflict` 另需明确冲突ID和原提案。只能分析进入清单的正文，原文、摘要、分析、改编新增分别存放。

先检查 sourceRefId 和 scopeId 对应的章段与规范化版本，再读取原文并生成精确引用。人名相同不足以合并实体，别名/身份揭示需证据；将可能同一人物保留为分离的 entityCandidates。提取每条事实时分别记录主体、谓词、值、显式或推断、证据及故事时间。世界事实、人物相信的事、人物知道的事分开，叙述者说过不自动等于角色知情。回忆、倒叙和预告采用事件关系，章序不等于故事时间。

每个引文必须由 `drama.source.citation.verify` 对同一摘录回执核对 Unicode scalar 范围与唯一命中。零命中或多命中时不得自动挑一处。冲突保留双方 claimId、差异与建议解释，不静默统一。改编新增只能交总编剧提出，不回写原著事实。

## 岗位上下文

必需：固定source版本、原文规范化约定、卷章/范围目录、证据ID命名空间、实体/事实已采用版本，以及本次是否局部分析。可选：前后章的授权范围、原著术语表、已有冲突及人工解歧决定。禁止：以模型回忆补正文、以书评/百科替原文、把短摘要当全书、把作者介绍或未来章的知识灌给当前角色。

分页必须沿同一sourceRefId/scopeId/cursor，最长每页4000 scalar；回执覆盖的是实际返回正文。结束时对照四层覆盖：已读范围、已提取范围、已有证据的claims、已处理冲突。`coverage.complete` 只能由服务端对清单计算，代理的 payload 只报实际读回执与未解范围。当前范围缺失时仍可提交部分提案，但交接状态必须blocked/partial，不能报“全书分析完成”。源版本改变时旧分析保留，旧引用不可迁移成新源的已验证引文。

## 判断、交接与返工

硬校验包括引用所在revision/摘要、scalar边界、唯一命中、claim/实体ID引用闭合、范围清单及无重复ID。语义审阅检查身份合并、显式/推断分类、时态关系和角色知情；人工可选择保留冲突或指定改编解释。引文对得上只证明文字出现，不证明推断成立。

交 `script_reviewer` 独立审证，再供总编剧读取已采用资料。交接附范围缺口、未解冲突、引用回执和可影响的事实ID。不得把 read complete 当提取 complete，也不得把已有小说前端workflow当作已具备全书工具执行能力。

`SOURCE_CITATION_INVALID` 退回 `source.extract`，保留其他合法claim；`SOURCE_ENTITY_AMBIGUOUS` 退回 `source.resolve_conflict`，保留分离实体；`SOURCE_COVERAGE_INCOMPLETE` 只补漏范围并撤销完整性主张。所有错误不得删掉原文或覆盖原采用事实。停止条件是正文缺失、版本不匹配、反复解歧无新证据或指定轮数耗尽；输出缺口而非编造答案。

## 任务与最小工具权限

- `source.extract` → `SourceAnalysisProposal`；审阅 `script_reviewer`。允许：`drama.source.excerpt.read`, `drama.source.coverage.read`, `drama.source.citation.verify`, `drama.story.state.read`, `drama.source.analysis.propose`。
- `source.resolve_conflict` → `SourceAnalysisProposal`；审阅 `script_reviewer`。允许：`drama.source.excerpt.read`, `drama.source.coverage.read`, `drama.source.citation.verify`, `drama.story.state.read`, `drama.source.analysis.propose`。

所有工具由既有 Production task身份派生权限；scope/actor由服务端注入。下列是拟新增operation，不把现有画布15工具或普通HTTP API冒充已注册能力。写工具只提交proposal/report，不保存采用稿、不生成媒体。

## 工具输入输出合同

表中未标可选的字段均必填；所有对象拒绝额外字段。read只读固定输入，proposal使用expectedInputDigest进行乐观并发校验，replacesProposalId仅用于关联修订，不覆写旧提案。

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

### `drama.source.citation.verify`

副作用 `local_check`。同一proposal固定输入返回同一局部检查结果，不修改权威数据。

| 输入字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `excerptReceiptId` | string | 必填 | maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `quote` | string | 必填 | minLength=1; maxLength=12000 |
| `startScalar` | integer | 可选 | minimum=0 |
| `endScalarExclusive` | integer | 可选 | minimum=0 |

输出 `CreativeCitationResult`，字段如下。

| 输出字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `status` | enum unique/not_found/ambiguous | 必填 | — |
| `evidenceIds` | array<string> [0..200] | 必填 | — |
| `matchRanges` | array<object> [0..200] | 必填 | — |
| `matchRanges[].scalarStart` | integer | 必填 | minimum=0 |
| `matchRanges[].scalarEndExclusive` | integer | 必填 | minimum=0 |
| `matchRanges[].digest` | string | 必填 | pattern=^[a-f0-9]{64}$ |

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

### `drama.source.analysis.propose`

副作用 `proposal`。绑定既有Production task身份、callId、输入digest和参数digest；同键同参回原proposal，同键异参拒绝，不因超时再建身份。

| 输入字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `expectedInputDigest` | string | 必填 | pattern=^[a-f0-9]{64}$ |
| `payload` | SourceAnalysisProposal | 必填 | — |
| `payload.sourceRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.scopeId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.claims` | array<CreativeSourceClaim> [0..200] | 必填 | — |
| `payload.claims[].claimId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.claims[].claimType` | enum world_fact/event/relationship/belief/knowledge/setting | 必填 | — |
| `payload.claims[].subjectIds` | array<string> [1..12] | 必填 | — |
| `payload.claims[].predicate` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.claims[].value` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.claims[].basis` | enum explicit/inferred | 必填 | — |
| `payload.claims[].evidenceIds` | array<string> [1..12] | 必填 | — |
| `payload.claims[].storyTime` | CreativeStoryTime | 必填 | — |
| `payload.claims[].storyTime.beforeEventIds` | array<string> [0..200] | 必填 | — |
| `payload.claims[].storyTime.afterEventIds` | array<string> [0..200] | 必填 | — |
| `payload.claims[].storyTime.unresolved` | boolean | 必填 | — |
| `payload.entityCandidates` | array<CreativeEntityCandidate> [0..200] | 必填 | — |
| `payload.entityCandidates[].candidateId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.entityCandidates[].names` | array<string> [1..20] | 必填 | — |
| `payload.entityCandidates[].evidenceIds` | array<string> [1..20] | 必填 | — |
| `payload.conflicts` | array<CreativeSourceConflict> [0..200] | 必填 | — |
| `payload.conflicts[].conflictId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `payload.conflicts[].claimIds` | array<string> [2..20] | 必填 | — |
| `payload.conflicts[].reason` | string | 必填 | minLength=1; maxLength=12000 |
| `payload.conflicts[].proposedResolution` | schema | 必填 | — |
| `payload.coverage` | CreativeCoverage | 必填 | — |
| `payload.coverage.readReceiptIds` | array<string> [1..100] | 必填 | — |
| `payload.coverage.extractedRangeIds` | array<string> [1..100] | 必填 | — |
| `payload.coverage.unresolvedRangeIds` | array<string> [0..200] | 必填 | — |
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

`SourceAnalysisProposal` 是 payload，公共任务/运行/交接外壳由共同协议定义。ID字段引用ContextManifest内的固定对象、证据或锚点键；符号可通过schema，不代表服务端对象存在。数组顺序不赋予采用权。完整机器合同见 `../fragments/creative.json`。

| 字段 | 类型 | 要求 | 约束 |
| --- | --- | --- | --- |
| `sourceRefId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `scopeId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `claims` | array<CreativeSourceClaim> [0..200] | 必填 | — |
| `claims[].claimId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `claims[].claimType` | enum world_fact/event/relationship/belief/knowledge/setting | 必填 | — |
| `claims[].subjectIds` | array<string> [1..12] | 必填 | — |
| `claims[].predicate` | string | 必填 | minLength=1; maxLength=12000 |
| `claims[].value` | string | 必填 | minLength=1; maxLength=12000 |
| `claims[].basis` | enum explicit/inferred | 必填 | — |
| `claims[].evidenceIds` | array<string> [1..12] | 必填 | — |
| `claims[].storyTime` | CreativeStoryTime | 必填 | — |
| `claims[].storyTime.beforeEventIds` | array<string> [0..200] | 必填 | — |
| `claims[].storyTime.afterEventIds` | array<string> [0..200] | 必填 | — |
| `claims[].storyTime.unresolved` | boolean | 必填 | — |
| `entityCandidates` | array<CreativeEntityCandidate> [0..200] | 必填 | — |
| `entityCandidates[].candidateId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `entityCandidates[].names` | array<string> [1..20] | 必填 | — |
| `entityCandidates[].evidenceIds` | array<string> [1..20] | 必填 | — |
| `conflicts` | array<CreativeSourceConflict> [0..200] | 必填 | — |
| `conflicts[].conflictId` | string | 必填 | minLength=1; maxLength=96; pattern=^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,95}$ |
| `conflicts[].claimIds` | array<string> [2..20] | 必填 | — |
| `conflicts[].reason` | string | 必填 | minLength=1; maxLength=12000 |
| `conflicts[].proposedResolution` | schema | 必填 | — |
| `coverage` | CreativeCoverage | 必填 | — |
| `coverage.readReceiptIds` | array<string> [1..100] | 必填 | — |
| `coverage.extractedRangeIds` | array<string> [1..100] | 必填 | — |
| `coverage.unresolvedRangeIds` | array<string> [0..200] | 必填 | — |
| `unresolved` | array<string> [0..200] | 必填 | — |

## 质量分层与返工路由

任务声明的validatorIds：`schema.SourceAnalysisProposal`, `creative.evidence_bindings`, `source.exact_citation`, `source.coverage_claims`, `source.identity_temporal_review`。`schema.*`/引用/权限/版本/集合检查失败必须拒收；语义finding交独立角色复核；创作选择保留有权人的决定。不得用schema通过替代专业质量。

| errorCode | 返工TaskType | 保留 | 失效 | 结束判断 |
| --- | --- | --- | --- | --- |
| `SOURCE_CITATION_INVALID` | `source.extract` | other_valid_claims | invalid_citation_claim | 唯一引文命中并绑定同一source revision和scalar范围。 |
| `SOURCE_ENTITY_AMBIGUOUS` | `source.resolve_conflict` | separate_entity_candidates | merge_proposal | 保持候选分离，直到证据或人工决定能解歧。 |
| `SOURCE_COVERAGE_INCOMPLETE` | `source.extract` | completed_ranges | completion_claim | 范围阅读、提取、证据、冲突四层覆盖均声明清楚，未完成不得报全书完成。 |

报告/决定沿共同版本化交接协议记录，复用既有Production task ID；`production_handoffs`是人工takeover/return，不能充当本岗位签收。未决项不得被下游默认接受；修订保留旧产物与决策证据，输入revision变化由影响清单回开受影响项。

## 可执行合同样例

以下均为完整payload。合法仅指闭对象、字段类型和静态任务路由通过，不宣称真实对象存在、语义合格或已获得采用。

### source_analyst.valid

`source.extract`；expectedValid=true。仅证明合同形状及静态任务路由；符号ref不存在性、引用内容与专业语义另由服务端/审阅判断。

```json
{
  "sourceRefId": "in-source",
  "scopeId": "chapter-1",
  "claims": [
    {
      "claimId": "claim-transfer",
      "claimType": "event",
      "subjectIds": [
        "char-a",
        "char-b",
        "prop-envelope"
      ],
      "predicate": "transfer",
      "value": "甲右手把信封交给乙左手",
      "basis": "explicit",
      "evidenceIds": [
        "ev-1"
      ],
      "storyTime": {
        "beforeEventIds": [
          "event-open-check"
        ],
        "afterEventIds": [],
        "unresolved": false
      }
    }
  ],
  "entityCandidates": [
    {
      "candidateId": "char-a",
      "names": [
        "甲"
      ],
      "evidenceIds": [
        "ev-1"
      ]
    }
  ],
  "conflicts": [],
  "coverage": {
    "readReceiptIds": [
      "read-1"
    ],
    "extractedRangeIds": [
      "range-1"
    ],
    "unresolvedRangeIds": []
  },
  "unresolved": []
}
```

### source_analyst.missing_required

`source.extract`；expectedValid=false。缺少必填字段 sourceRefId

```json
{
  "scopeId": "chapter-1",
  "claims": [
    {
      "claimId": "claim-transfer",
      "claimType": "event",
      "subjectIds": [
        "char-a",
        "char-b",
        "prop-envelope"
      ],
      "predicate": "transfer",
      "value": "甲右手把信封交给乙左手",
      "basis": "explicit",
      "evidenceIds": [
        "ev-1"
      ],
      "storyTime": {
        "beforeEventIds": [
          "event-open-check"
        ],
        "afterEventIds": [],
        "unresolved": false
      }
    }
  ],
  "entityCandidates": [
    {
      "candidateId": "char-a",
      "names": [
        "甲"
      ],
      "evidenceIds": [
        "ev-1"
      ]
    }
  ],
  "conflicts": [],
  "coverage": {
    "readReceiptIds": [
      "read-1"
    ],
    "extractedRangeIds": [
      "range-1"
    ],
    "unresolvedRangeIds": []
  },
  "unresolved": []
}
```

### source_analyst.forbidden_auto_adopt

`source.extract`；expectedValid=false。闭对象拒绝未知autoAdopt；岗位无自动采用权限。

```json
{
  "sourceRefId": "in-source",
  "scopeId": "chapter-1",
  "claims": [
    {
      "claimId": "claim-transfer",
      "claimType": "event",
      "subjectIds": [
        "char-a",
        "char-b",
        "prop-envelope"
      ],
      "predicate": "transfer",
      "value": "甲右手把信封交给乙左手",
      "basis": "explicit",
      "evidenceIds": [
        "ev-1"
      ],
      "storyTime": {
        "beforeEventIds": [
          "event-open-check"
        ],
        "afterEventIds": [],
        "unresolved": false
      }
    }
  ],
  "entityCandidates": [
    {
      "candidateId": "char-a",
      "names": [
        "甲"
      ],
      "evidenceIds": [
        "ev-1"
      ]
    }
  ],
  "conflicts": [],
  "coverage": {
    "readReceiptIds": [
      "read-1"
    ],
    "extractedRangeIds": [
      "range-1"
    ],
    "unresolvedRangeIds": []
  },
  "unresolved": [],
  "autoAdopt": true
}
```

## 专业失败例与验收用例

1. 原文前面有emoji，调用方按UTF-16 code unit计算scalarStart，截到错误的引文。引文字面相同也须SOURCE_CITATION_INVALID；重新按规范化原文的Unicode scalar偏移定位，保留其他已核claim。不能用浏览器selection索引直接填scalar。
2. 两章出现同名“阿青”，没有身份互证就合为一个实体，并宣称全书人脉已梳理。身份合并退SOURCE_ENTITY_AMBIGUOUS；只读两章却声称全书覆盖另退SOURCE_COVERAGE_INCOMPLETE。两项保留各自证据和缺口，不以人工选一个名字替代范围处理。

source.citation.verify先核excerptReceiptId仍属于同一task固定源，再逐字匹配quote；有start/end时还须范围与quote完全相等。unique仅证明精确文字出现一次，不能批准claim推断。source.coverage.read的complete根据所声明scope计算：局部chapter complete绝不等于whole_book complete。readRangeIds与extractedRangeIds只能由已存在回执及已提交分析计算，不接受模型空口累计。
