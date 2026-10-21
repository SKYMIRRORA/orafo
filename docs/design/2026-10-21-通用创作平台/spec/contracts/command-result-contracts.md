# 通用逻辑命令回执合同

2026-10-21，现行规范需求R-1021-13。本文和配套文件是新增逻辑响应的设计合同，未替换现行HTTP响应、原Run状态、原prepared记录或Meter账本。新Schema身份为`https://orafo.invalid/design/r13/command-result.schema.json`，版本为`orafo.creative.result/1`。

## 1. 文件和验证范围

| 文件 | 覆盖 |
| --- | --- |
| [command-result.schema.json](command-result.schema.json) | 自包含Draft 2020-12；公共信封、六类disposition、原身份、只读状态投影、错误和警告的闭合结构 |
| [command-result-cases.json](command-result-cases.json) | 88个合成结构案例，16正例、72反例；每例使用`expected.stage=schema`与`response`字段 |

已用隔离依赖中的jsonschema 4.26.0执行`Draft202012Validator.check_schema`和全部88例，结果符合预期。全部`$ref`指向本文件的`#/$defs`，无需网络。这里的“通过”只表示该合成对象符合结构；没有查询数据库、真实prepared/Run/Meter、供应商或用户权限，也没有产生收费、确认、采用或交付。

本批只写这三份文件；现行API、适配器、validator和注册表的接入由后续工作单独完成。现行请求Schema通过不能保证服务已经返回本回执格式，旧响应也不能在没有adapter时被当成新响应。

本合同从可识别commandId、operation、scope和规范化请求摘要的逻辑命令开始。坏JSON、超限入口、缺失命令身份或无法安全确认作用域的传输错误仍按原入口协议返回；不得为了凑齐本信封而伪造原commandId、scope或摘要，也不得先读取无权对象来生成更完整的错误。

## 2. 公共信封

所有记录对象均禁止额外字段；revisions是显式定义的ID→修订map，其键和值分别受ID和正整数约束。公共必填字段如下。

| 字段 | 结构 | 含义和边界 |
| --- | --- | --- |
| `schemaVersion` | 固定`orafo.creative.result/1` | 未知版本拒绝解析；不是现行API版本声明 |
| `commandId` | 1–128字符逻辑ID | 本次查询或重放所对应的原命令身份；不能为丢响应换一个ID |
| `operation` | 1–160字符，点或短横连接的小写命令名 | 原命令操作；语法不证明已登记或当前有权执行 |
| `scope` | `workspaceId/projectId/branchId` | 必须由实际会话和原记录核对；客户端不能自报actor |
| `requestDigest` | 64位小写十六进制摘要 | 对规范化语义请求的摘要，不是提示词摘要或媒体摘要；算法、规范化版本和原记录绑定须由adapter落实 |
| `disposition` | 以`kind`判别的闭合对象 | 见下一节；不是可任意组合的成功标记 |
| `revisions` | 对象ID→正安全整数，最多1000项 | 此原命令已提交的领域修订投影，不冒充最新全局对象头；拒绝/未知时为空 |
| `resultRefs` | 最多1000个唯一ObjectRef | 原回执可公开的结果对象，不表示内容合格、用户采用或交付完成 |
| `warnings` | 最多200项闭合Warning | 已知限制或待复核信息；不能借警告给出自动收费重试指令 |
| `errors` | 最多200项闭合Error | saved/prepared/submitted及其原结果快照必须为空；rejected/unknown必须非空 |

`ObjectRef={id,revision,kind}`，revision≥1且≤2^53−1。kind按本轮公共、商品、叙事请求及示例的70种逻辑类型闭合登记；这是本批设计的类型集合，不证明对应对象、工具或API已经实现。新增结果类型必须显式更新合同和案例，不能用任意JSON或未登记kind透传。

`RuntimeRef={kind,id}`按字段固定为`prepared/task/run/meter/command-receipt`之一，不虚构这些原记录必须有同一种revision列，也不建立平行ExecutionStatus表。现行系统不同ID/大小写/HTTP路径的编译由adapter完成；本回执不接受任意URL充当恢复地址。

## 3. 六种disposition

| `disposition.kind` | 必填内容及限定 | 客户端可得出的结论 |
| --- | --- | --- |
| `saved` | 原`receiptRef`、`nextAction=NO_ACTION`；resultRefs及revisions均非空，errors为空 | 原命令已保存权威修订或独立提案；不触发执行或自动采用 |
| `prepared` | 原`preparedRef`、`quoteDigest`、`nextAction=WAIT_APPROVAL`；errors为空 | 存在待确认的固定准备对象及原报价绑定；仍需按现行权限确认原prepared |
| `submitted` | `original`至少含taskRef或runRef，`nextAction=QUERY_ORIGINAL`；errors为空 | 原命令已关联原执行身份；不能据此断言供应商已执行、费用已结算或内容可用 |
| `original_result` | `retrieval=replay/query-original`、`originalReceiptRef`、`original`、`originalKind` | 读回原回执的受权投影；不产生新命令、Run、task、hold或采用 |
| `rejected` | errors非空；resultRefs与revisions为空 | 该命令没有可公开的成功写入结果；这不证明别的原任务未执行，也不允许释放未知费用 |
| `unknown` | 强制`original`、`nextAction=QUERY_ORIGINAL`；errors只能为三种未知码；resultRefs与revisions为空 | 原结果尚不能确定；保留原身份和原账本状态，继续按原身份查询 |

`original_result.originalKind`只有saved/prepared/submitted/rejected四种，分别有独立闭合结构，不允许递归包装original_result或把unknown包成已取回结果。原结果仍未知时保持顶层unknown。

- 原saved仍要求非空resultRefs/revisions，nextAction固定NO_ACTION。
- 原prepared必须带original.preparedRef和原quoteDigest，nextAction固定WAIT_APPROVAL。回读不是批准。
- 原submitted必须带原taskRef或runRef，nextAction仅QUERY_ORIGINAL或RETRIEVE_ORIGINAL；取回失败不能改为再次生成。
- 原rejected仍必须保留原错误；不允许借重放删除错误、升级为saved或新增结果引用。

`quoteDigest`绑定原prepared内已存的报价投影；响应不自行给出货币、积分金额、扣费成功、held释放或settled标记。报价内容由原prepared的受权读取路径展示。确认逻辑先查原已确认回执及原Run，再决定是否进行新确认的报价/输入检查：已确认的同语义重放必须读原结果，不能因今天换价而重派；未确认的失效报价需要重新准备与明确确认。

## 4. 原身份与只读status

`OriginalIdentity`必含`commandId/requestDigest/meterRefs`；可含原preparedRef/taskRef/runRef/receiptRef。scope和operation继承公共信封。即使任务身份尚未确定，unknown也必须保留可按作用域和operation查询的原commandId及摘要，不能只返回一句“稍后再试”。已知的原执行和Meter引用应按当前权限返回；`meterRefs=[]`仅表示这个投影没有列出可返回的Meter引用，绝不表示零费用、未派发或可以释放hold。

`status`可选，严格为：`{sourceRef,rawState,observedAtUnixMs,sourceRevision?}`。sourceRef只能是原prepared/task/run引用；rawState是该源记录原状态的有界文字，观测时间为非负安全整数。它既不是第二套状态机，也不能覆盖原记录。例如原Run的rawState为succeeded只说明该Run的原运行状态；费用仍查原Meter、内容仍查原检查、采用仍查原采用记录、交付仍查真实文件与交付审阅。根级`status:"succeeded"`、`succeeded:true`、`approved:true`、`charged:true`和`adopted:true`均不在合同内。

## 5. errors、warnings与下一步动作

Error必填`code/fieldPath/stage/retryAction/message`，可带原身份和目标Ref。fieldPath是指向原命令的RFC 6901 JSON Pointer，空串表示命令整体；语法通过不证明该路径在实际原请求中存在。stage是本次失败所在校验阶段，不是Run生命周期。Warning只含`code/fieldPath/message/targetRef?`，不拥有执行权限。

retryAction沿公共约定限定为EDIT_INPUT、RELOAD_AND_MERGE、PREPARE_AGAIN、QUERY_ORIGINAL、RETRIEVE_ORIGINAL、WAIT_APPROVAL、CONTACT_OPERATOR、NO_ACTION，没有AUTO_RETRY/RESUBMIT/AUTO_CONFIRM，也没有笼统retryable布尔。

| 已限定错误码 | 强制动作与原身份约束 | 执行边界 |
| --- | --- | --- |
| `QUOTE_STALE/PREPARE_EXPIRED/INPUT_FENCE_CHANGED` | PREPARE_AGAIN，须含原身份及preparedRef | 查看变化后产生新的受审准备；不自动confirm，不复用旧批准，也不盲目重发原收费任务 |
| `IDEMPOTENCY_CONFLICT` | stage=idempotency，NO_ACTION，须含原身份 | 同ID异参拒绝；保留原记录，不能“替换原参数”或自动另造ID |
| `REVISION_CONFLICT` | stage=revision，RELOAD_AND_MERGE | 回读真实新稿、展示差异；不能最后写入覆盖 |
| `APPROVAL_SCOPE_MISMATCH` | stage=approval，WAIT_APPROVAL，须含preparedRef | 重新核对真实批准范围；响应本身不作批准 |
| `BUDGET_EXCEEDED` | EDIT_INPUT | 调整计划或等待有权用户决定，不自动加预算 |
| `METER_UNAVAILABLE` | CONTACT_OPERATOR | 暂停新收费行动；不自造结算状态 |
| `CONFIRMATION_UNKNOWN/ORIGINAL_UNRESOLVED/OUTCOME_UNKNOWN` | 顶层unknown、QUERY_ORIGINAL，每条错误须含original | 按原身份查询，保留held和原外部票据，不换ID、重派或重新准备 |
| `RESULT_RETRIEVAL_FAILED` | stage=retrieval，RETRIEVE_ORIGINAL，须含原taskRef或runRef | 只重取原产物，不能变成新生成 |

其他业务错误码仍须使用这些动作和闭合字段，并由领域适配器登记码义；Schema能验证码的形状，不能靠一个未登记码自己获得自动执行权。同一响应多条错误的动作若冲突，界面只展示，领域流程必须先确定阻断项，不能自动挑可继续的动作。

## 6. Schema不能证明的可信语义

以下规则必须由原记录、当前权限和真实事务证明。结构案例不能为这些规则作验收。

1. **原身份真实性。** original.commandId、prepared/task/run/meter/receipt引用必须真实存在、属于该scope与operation并可由当前用户读取；不能接受模型或客户端自报的“原任务”。Schema只检查字段和类型，伪造一个语法正确ID也可能通过。
2. **同ID同语义重放。** 正常重放、查询、unknown中的original.commandId和requestDigest必须与原命令一致；originalReceiptRef和返回结果须来自同一原回执。同ID异参必须IDEMPOTENCY_CONFLICT，此时公共requestDigest代表本次被拒的请求，错误original.requestDigest代表已存原请求，二者应不同。JSON Schema不能比较这些字段值或证明摘要对应请求，更不能证明一次派发。
3. **重放与权限。** original_result.retrieval=replay表示按原ID查到同摘要结果，不表示已执行一次新的POST。重放仍核当前读取权限，不能因过去有权而泄露现在无权的结果。禁止从响应“建议”自动生成新ID。
4. **派发、费用与准备。** 收费执行的submitted必须与真实prepared批准范围、原派发意图及Meter/票据完整关联；结构上允许只有taskRef是为了兼容不收费的本地任务，不能被收费路径借用。unknown不释放held；原Run完成也不直接证明账本已settled。
5. **保存和引用。** saved引用、revisions、receipt之间须与已提交事务吻合；非空不能证明事务真实提交、CAS成功或写入完整。status.sourceRef也必须属于本回执原链，不能投影另一个Run。
6. **实际结果和采用。** resultRefs只表示可读引用；需另查真实媒体字节、摘要、检查覆盖、内容质量、当前采用、首帧和交付门禁。响应没有通用“成功”来替代这些事实。
7. **错误与错误后的动作。** code/stage/fieldPath/retryAction的实际原因须由服务端检查给出；映射正确不证明检查发生。PREPARE_AGAIN是受审流程建议，不是自动收费授权；QUERY_ORIGINAL也不代表已成功恢复。

88例覆盖闭合字段、六类disposition及original_result四种子类、未知身份缺失、错误动作冲突、报价/幂等条件、Ref和修订基础类型、状态投影、非法金额/批准/采用字段等。它们没有验证真实原ID匹配、摘要规范化、读取权限、并发首次确认、外部票据、结算、真实内容或用户认可。后续集成必须另补这些有证据的领域、事务和端到端测试。
