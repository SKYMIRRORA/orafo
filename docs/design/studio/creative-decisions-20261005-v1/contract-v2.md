# 创作决定首批固定合同 v2

Root 已批准 v1 第 4.1 节，未完成范围仍为 v1 第 4.2 节。本版冻结实现边界，保留 v1 原文。本轮实施从 BE731 独立派生，迁移 **055**；G06 的 054 和已封源码不变。

## 1. 准入与互不干扰

既有 `ProductionTaskSpec` 可显式声明 `creativeMatters?: ('visual.palette'|'visual.lighting')[]`，无重复，最多两项，仅 `provider.text/provider.image` 任务支持。旧任务省略该字段，行为不变。G01 Skill Invocation 拒绝这一扩展，不暗改冻结 Skill 输入。声明本身会让该任务在派发前等待对应决定；问题可以在创建计划后逐项建立，不能让计划抢先派发。

每个 task/generation/matter 只有一个问题原件，稳定 UUID。建立第二个 task 的问题不改 planRevision，也不改第一个 task 或问题修订。Profile 内嵌问题原件，独立 profileRevision；回答修改 requestRevision，**不增加 production planRevision/taskRevision**。原 Production `correct` 才改变计划/代次，所有固定旧计划的问题据此失效。未实际发出的旧问题可 `reopen` 原候选集，清除明确指定的否决并保留历史事件；不能对新计划沿用旧 request 身份。

## 2. 固定路由

路由位于现有 Harness 挂载点（实际完整 URL 带 `/runtime`）：

- `POST /runtime/projects/{projectID}/creative-decision-commands`：唯一闭合写入入口。
- `GET /runtime/projects/{projectID}/creative-decision-receipts/{messageID}?branchId=...`：只读完整原命令回执。
- `GET /runtime/projects/{projectID}/creative-decisions/{requestID}?branchId=...`：原件与非持久化有效性投影。
- `GET /runtime/projects/{projectID}/creative-decisions?branchId=...&after=...&limit=...`：按 UUID 游标列问题；每页最多 50。
- `GET /runtime/projects/{projectID}/creative-decision-sources?branchId=...&afterEvent=...&limit=...`：原领域 Command 投影，每页最多 50；显式完整来源列表见第 7 节。G01 阶段决定仍链接现有 Invocation GET，不伪装成 Command。

workspace/actor 从认证读取；project/branch 必填并实际验证。所有写/读均重核成员资格，写限 owner/editor。指定 decider 必须是同项目当前 owner/editor。创建/配置/转交/作废/重开限原计划 actor 或当前 owner；选择、否决、暂缓限当前 decider。获取别人的消息回执不开放原 canonical，仅消息 actor 可查；项目内可见决定原件不因此泄露其他范围数据。

## 3. 固定 wire

命令必填 `schemaVersion:1, messageId, branchId, requestId, expectedRevision, action`，动作闭合为：

- `create`：expectedRevision=0；`create:{planId,expectedPlanRevision,taskId,expectedTaskRevision,matter,question,options,profile}`。
- `choose`：`optionId,reason`（reason 可空），仅选未明确否决项。
- `reject-options`：`rejections:[{optionId,reason,reopenCondition}]`，每项非空理由/重新讨论条件。
- `defer`：`reason`，不默认同意。
- `delegate`：`deciderId,reason`，重新核权限，当前问题保持 pending。
- `configure`：`profile,reason`；Profile 新修订，不改变候选集或授权。
- `cancel`：`reason`；该声明事项继续阻塞，不能借取消移除必需决定。
- `reopen`：`reason`；仅原同代次/计划且从未消费，明确清除原 resolution/rejections、恢复 pending，历史事件保存。已派发后需原 Production correct/新计划。

非 create 写命令另必填 `expectedPlanRevision,expectedTaskRevision,expectedProfileRevision`，与当前真实对象和原件同时 CAS。创建/回答后所有仍未派发任务的实际 taskRevision 不动，所以无关任务问题互不失效。问题内容和 options 创建后不可修改，只有该固定候选集的回答历史变化。

`options` 为 2–8 项，每项 `id,label,description,value,evidenceTakeIds`；id UUID 不重复，文本有界，evidenceTakeIds 最多 8 且只允许该 task 同 branch/target 的真实 Take。服务端固定 Take revision、asset ID/SHA 及 entity/source revision，不能任意 URL 或命令。没有证据允许空集合，并标明人类声明选项；没有 provider 推荐伪称。`value` 是该 matter 的有限字符串，禁止额外 tool/command/authority 键。

Profile 为 `{mode,deciderId,selector}`，selector 必须显式 null 或 `{kind:'declared-default',optionSetDigest,optionId}`。`offer-options/human-required` 必须 selector=null；`autonomous` 必须 selector 且真实 canonical options SHA 相符、默认存在、无有效否决。自主模式仅确定性消费已声明默认，不新调用 provider。configure 不能把已派发任务换策略。

## 4. 状态、GET 失效与写入一致性

存储 state 为 `pending|deferred|resolved|cancelled`，profileRevision/requestRevision 分开。读模型另返回 `effectiveState`，可为存储状态或 `superseded|invalidated`，以及有限 invalidationCode。GET 在一致只读事务中解析当前 plan/task/generation/run/source/保护条件/当前 decider资格，**不写 state、不增加 revision、不触发工作流**。

每次写操作在原 Production 锁内调用同一有效性解析器并核实际 CAS；不能接受“GET 尚有效”作为写入授权。旧 plan/generation 显示 superseded，当前来源/保护/成员变化显示 invalidated。历史 receipt 保留提交当时结果，不根据新状态改写原 accepted；当前 record 投影独立展示失效。

`resolved` 表示有限方向已选择，不表示结果采用。消费者 pin 记录 requestRevision/profileRevision/optionId/optionSetDigest/完整冻结来源 digest。首次消费后禁止修改该原件，保留已发送请求原文。迟到输出沿旧 generation 保留，不自动采用。

## 5. 幂等和 canonical

canonical 是 Go marshal 的 `{scope:{workspaceId,projectId,branchId,actorId},command:<严格命令>}` 原 UTF-8 串。完整保存原串与 SHA256；除未受支持的传输字段外无删除业务字段，原始 JSON 的空格/键顺序不定义身份，但 Go 规范值完全固定。相同 ID/相同 canonical 返回原回执；不同 canonical 为冲突。账号/作用域不匹配不可枚举原内容。

回执 `kind:'creative-decision-command',schemaVersion:1,state:'accepted'|'rejected'|'not_found',scope,messageId,requestId,command,canonicalRequest,requestHash,record,code,message,recordedAt`，not_found 的原请求字段为 null。首批全新表无可回填 legacy；来源投影明确 `legacy_unverifiable` 仅表示没有完整 canonical，不能当失败或成功完整证明。

语法/无权限/数据库暂时错误不写 durable rejection。已验证原 scope 后的明确业务 stale/conflict 写入完整 rejected，后续同 ID 不变。接收丢回包仅 GET；not_found 是本次可见快照无记录，显式重试仍用原 ID/原内容、服务端事务锁防重。权限撤销、数据库故障和 503 不能被客户端当成 not_found。

## 6. 原工作流与最终 Attempt

决定表不增加 scheduler。ProductionReconcile 对声明的每个 matter 逐项核对有效 resolved；缺失、deferred、cancelled、stale 均只阻塞当前 task。既有 workflow 的下一次 tick 重核，不能自动清作者 pause/takeover/cancel 或预算/权限阻塞。所有 ready 之后以固定 pin 编译到 user 内容段；状态转换保持原 Production 状态机。

PrepareAttempt 最终在 Production 锁（先于 Run）、当前 project/source 锁与原预算门禁中核同一决定和实际消息内容；没 pin、丢方向、伪造 pin/内容、source/profile/answer变化均拒绝。实际 Attempt render 留固定 pin、消费记录留 operationID；无付费额外授权、无 tool 授权、无 adoption。原 RequiresReview 不受 profile 影响。G01 固定阶段不消费任何此新来源。

G06 当前另封，Root 合并时必须把本真实 user 来源加入 trustedContextBase/sourceDigest 重建，不能仅信 caller 附加消息；G06 的 054 不在本731实现父中。本轮交准确共享 patch 与集成限制。

## 7. 首批原件投影

只支持实际存在 Command：`take.select`、`brief.change.decide`、`reference.confirm`、`entityDetails.confirm`、`entityDetails.withdraw`、`constraint.set`、`review.decide`，以及 `film.step.apply` 中明确的 `take-select/reference-confirm`。投影含原 commandId/type/actor/eventId、实际 payload/changes 与 undoneBy（若有）；不能凭“未选”推断否决，也不能推断审核原因。

仅 take.select/对应 undo 具有现有通用完整 canonical；其余投影指向真实原件和变化，`canonicalAvailability:'legacy_unverifiable'`，不补造完整命令。G01 决定按已有 Invocation selected + input 路径读取，不在本 sources 路由复刻另一份历史。列表不执行命令、不申请 provider，也不遍历其他 branch/project。

## 8. 验收固定

真实隔离 PG/HTTP：两task各问题不改变planRevision/彼此revision、同ID并发与canonical冲突、丢POST后GET、reject/defer/delegate/configure/reopen、GET只读失效与写CAS一致、旧plan/generation和当前对象/Take/锁变化、权限撤销、不扩大生成/预算/工具、U1不动U2、G01明确拒绝扩展、原件投影边界。

真实隔离 Temporal 使用现有 Production workflow：先看到缺决定不dispatch，无关兄弟正常；选择后仅原任务一次实际 mock provider调用/原预算，不重发、不采用；返回/重启同原任务。全部 provider 为本机 mock。只运行新增相关回归，不把旧 full 结果作为此新增功能覆盖。
