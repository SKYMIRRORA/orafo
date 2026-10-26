# 缓存架构：后端现状与模块集成审计

2026-10-22，America/Los_Angeles。R-1021-16，同目标设计细化；本文件只读审计与架构建议，不是新接口、迁移、缓存服务或共享部署已实现的证明。

## 1. 取证基线与可信范围

本次同时核对两个源码身份，不能把它们合成一份已上线能力。

| 来源 | 实际身份 | 本次用途 |
| --- | --- | --- |
| 已获取公共主线 | `origin/master=9e1ea7f9`，通过 `git show origin/master:<path>` / `git grep ... origin/master` 只读 | 判断公共模块当前数据权威、写事务、缓存头、恢复合同与迁移方式 |
| 本任务节点/个人历史候选 | `codex/conversation-history-wave1=c5272e63` | 判断个人完整分页与节点私有独立日志这一候选实现 |
| 共享工作目录未提交改动、实际数据库和服务 | 未作为本次运行验收输入 | 不据聊天、STATUS、迁移最大数字或他任务通过数推断当前部署 |

两提交不是祖先关系。本次没有合并、切换分支、改 Git 配置、运行数据库迁移、请求业务接口或调用模型。引用的行号属于相应冻结源码身份；后续合并后须重新定位。

特别差别：主线 `personal_repository.go:65` 仍是列表 `LIMIT 100`；主线 `repository.go:79` 的普通 `createRunTx` 没有节点存档受理。主线没有本树 `095_personal_history.sql` 与 `096_node_conversations.sql`。因此「候选分支库里有」不能写成主线或共享工作台已接完整历史。

## 2. 已有基础可复用，不能另造第二套权威

1. **作品命令已经有事务内的版本与变更事实。** `backend/internal/data/commands.go:49` 入口校身份、工程与权限；`:76` 锁工程；取得锁后重新读当前成员；`:420-436` 同事务推进 project revision、branch head、写 `domain_events` 并写原 `outbox`。实体历史在 `:728` 的 `entity_revisions`。缓存只能派生这些事实，不能通过恢复旧 JSON 把它们回滚。
2. **执行已经有原 Run、输入身份与工作流发件箱。** 主线 `backend/internal/harness/repository.go:79-146` 将 Run、accepted event、`runtime_outbox(start)` 放在同一事务；`:311-400` 原 input 的 `message_id` 幂等与 signal 同事务。`backend/internal/harness/http.go:900-969` 的 `DispatchOnce` / loop 读取原 runtime outbox，驱动 Temporal；它不是通用缓存失效队列。
3. **工程变更流已具备原游标重读。** 主线 `backend/internal/httpapi/server.go:713-796` 的 project SSE 以 Last-Event-ID/cursor 继续读 `domain_events`，每轮重新 Authenticate 和 CheckProject。它覆盖工程命令，不等于已覆盖个人记忆、消息、反馈、账本、上传状态和全部 Runtime 变更。
4. **身份鉴权仍来自服务端。** 主线 `backend/internal/data/auth.go:181-191` 在会话/令牌查询中关联当前 memberships、过期与撤销状态；`members.go:71-153` 变更角色/停用时推进成员 revision。新缓存不能把存下来的 role 或 `isOwner` 当继续读写的批准。
5. **素材文件已核 SHA/size。** 主线 `backend/internal/assets/service.go:378-435` 先读有权 Asset，锁同一 materialization key，核本地内容与登记值；配置远端时能校验后 Materialize 替换损坏副本。存储模式不同，不能因此把整个 `.data` 称为可清缓存。

建议复用当前 PostgreSQL、既有服务接口与既有事务；第一阶段不以 Redis 或单独 BFF 服务为前提。统一的是投影描述、失效协议、恢复入口与验收要求，领域写 API 和权威表继续由原模块负责。

## 3. 跨模块集成矩阵

以下「失效事实」是应接入的领域变化分类，不声称存在同名事件 API。服务端可先通过已持久化 revision、原 GET、现有 domain events 适配；缺失的通知须按架构主文开发。

| 模块与权威源 | 可缓存内容与键所需身份 | 失效事实 / 衔接方式 | 离线与写闸门 |
| --- | --- | --- | --- |
| 认证、工作室、成员：auth_sessions/access_tokens/memberships | 只保当前身份显示投影；API origin、数据集身份、workspace、user、session generation、成员 revision；不缓存令牌批准 | 登录/退出、换工作室、成员角色/停用、令牌撤销、401/403；先隔离旧作用域，再取消/拒迟到请求 | 无有效当前鉴权不能借离线缓存继续读取受限正文或写入；重新登录不复用前一身份未决操作 |
| 工程/方案、画布、文稿、undo：projects/branches/domain commands/entity_revisions/script documents | 快照/局部读投影，必须带 workspace/project/branch、project revision、branch head、资源 revision、查询条件 | 原 command ACK、project SSE、方案切换、归档/恢复、实体/文稿改变；旧页只标过期，不恢复旧作品压过新正文 | 未发草稿另存；作品命令沿原 CAS、edit lease、commandId。断网不能自动重放采用/生成/删除/发布 |
| 个人助手与节点历史：personal tables；节点候选 node_conversations/turns | 作者私有目录、已载页、稳定 turn/Run 指针与阅读锚点；thread、snapshot、head、查询与 schema version 都入键 | 新轮/原 Run 更新、重命名/归档、权限撤销、项目/方案失效、游标过期；完整显示与送模上下文分开 | 打开只读；继续明确发新消息。失响应按原 message/Run/turn ID GET。旧截断和作者未知不猜；不经作品 undo/rebase 恢复聊天 |
| Runtime/工具/提案：runtime_runs/events/inputs/attempts/原工具回执 | 原 Run 当前投影、工具回执与提案可读状态；原 Run/operation/call ID、revision、固定 scope/source pins | 原状态、控制回执、工具结果、source revision、确认/取消变化；不可只依赖页面轮询停止或 TTL 到期 | unknown、interrupted、waiting 状态保原身份；是否恢复原运行由既有语义 API 判定。缓存 miss 不能新建 Run、补确认、重付费或称任务完成 |
| 个人资料/个人记忆与工程记忆：personal_agent_profiles/memories、runtime_memories/retrievals | 经审阅状态、范围、revision、MemoryEpoch 和所用来源引用；owner/project/branch 权限投影必须分开 | 记住/更正/停用/遗忘、来源变化、active 链变化；清除检索、编译上下文和相关 payload 派生物 | 对话历史不自动成为长期记忆；旧 Run 已用版本可作历史事实，不能凭旧 active 缓存供新派发。遗忘沿原 purge，不删账本或已采用作品 |
| 素材/引用/候选：assets/takes/reference bindings/采用与来源记录 | 元数据、缩略图、原件副本；workspace+asset ID+SHA/size+引用/用途 revision，不能只以内容 hash 跨租户共享入口 | 原件登记/删除、采用/撤回、用途修订、关联实体/方案变化；失效预览及读投影，保持文件与候选来源 | 已下载文件不能承诺远程收回；受限预览重新校权限。离线原件副本不授权采用，原素材/Take 不是 LRU 可删项 |
| 上传/存储/传输：upload_sessions/chunks/assets、工作室 capacity | 分片接收进度、原上传指针、当前配额显示与分页文件列表；owner/project/branch/upload ID、文件 size/SHA/分片 hash | 分片受理、checking/completed/failed/cancelled/expired、Asset 登记、容量变化；通知上传列表/素材/存储三处 | 未决上传指针和待核对 complete 身份不可被普通 LRU 清掉；重新选文件须核 hash。清预览缓存不取消上传、不释放配额、不删除原件；下载交付仅记录浏览器交付事实 |
| 账单/模型报价/额度：billing orders/grants/holds/slices/admit、pricelist | 仅展示投影；workspace、账号、价目版本/报价固定参数、币种/积分单位、有效时点 | 充值/订单、hold 建立/结算/释放、套餐周期边界、模型能力/价格变化；显式显示 asOf | 余额缓存、套餐缓存或旧 quote 不参与最终准入；confirm/派发沿原服务端核价和 hold 事务。同 requestKey 读原订单，不凭失响应新建订单 |
| Production/多智能体：production_plans/revisions/tasks/task_runs/artifacts/inputs | 原计划、固定输入与任务代次投影；plan revision、task generation、Run/refs/reviewedRefId | 计划输入、暂停/恢复、返工、来源改变、原 child 结果、交接/审阅变化；缓存失效范围按依赖图定位 | 恢复 UI 不是执行编排；新一代必须由原 CAS/代次协议产生。角色收到缓存交接不代表人工采用或收费批准 |
| 小说/剧本/情绪：script documents/revisions、source hash/anchor、emotion notes | 阅读/定位和分析候选投影；原文与规范化 hash、稿 revision、章/集/段身份、offset 规范、设计 digest | 原文/章界/总纲/剧本变更、切换集数、锚点失效、情绪设计/审阅更新 | 不拿聊天/缓存 notes 当权威全文；旧候选可读但过期，重新采用要原文/锚点/CAS。断网不静默合并正文或跨稿复用 episode-N |
| 创作过程/工程版本/分享：creation_versions/shares、snapshot/coverage/source pins | 版本只读摘要、manifest、步骤页；固定 version/digest、作者/工程/方案、完整 coverage 与来源集合 | 保存版本/复制工程/分享发布撤回/到期/素材来源撤回；新工程产生新映射，私有历史默认不随 ZIP/公开分享复制 | 缓存不等于备份；公开 manifest 不含个人记忆/原始提示词/凭据。撤回阻止未来服务端读取，不能保证删除已导出的 ZIP/图片 |
| 平台消息/帮助/反馈：platform_messages/reads、support_feedback | 消息投影/未读计数、帮助公开内容、本人反馈回执；workspace/user、message revision、时间窗口与 requestId | 到点生效/过期/接替/归档、本人点已读、管理修改、反馈受理；未读不能由打开缓存自动清零 | 帮助静态可离线；私有消息与反馈随当前权限读取。收到缓存消息不改价目/模型。反馈 unknown 查原 requestId，received 不等于已人工处理 |
| 智囊团/知识库/Skill：council reports/config/Run、knowledge memes、Skill/方法版本 | 公开/工作室/个人范围分开；report/turn/Run、config revision、source version/observedAt/expiresAt、Skill版本与 digest | 日报/配置/评议变化、证据新观测/到期、候选核验/归档、Skill版本/权限变化 | 已载日报不代表新生成；旧v1/v2工具权限不可由缓存新目录扩大。模板内容/网页和缓存摘要只是材料，不能成为系统指令或执行批准 |

建议共用缓存 envelope 至少包括：来源模块、资源身份、作用域、schemaVersion、resourceVersion、checkedAt、freshness、coverage、dependencyRefs、权限/数据集世代。实际字段与 API 命名由主设计统一；这不是新增后端 DTO。

## 4. 关键源码定位与本次推断

### 4.1 权限变化不是只换一个 key

- 主线 `data/auth.go:181-191` 是当前鉴权；`data/members.go:153` 变更 membership revision。身份键只能减少串读，无法让服务端已撤回的内容自动从旧页面、JS refs、浏览器 HTTP 缓存、IndexedDB、Blob URL 或在途 Promise 中消失。
- 主线 `httpapi/server.go:601-648` 的 assetFile 先做有权 Asset/Resolve，再返回 `Cache-Control: private, max-age=3600` 与 SHA ETag。**架构风险推断：** 即使每次到达服务端都校权，浏览器对尚 fresh 的本地响应仍可能不发请求；不能据服务端鉴权代码承诺「撤权后所有预览立即失效」。
- 建议私有敏感数据保持 no-store 或每次服务端重新验证的策略；素材若保留短期本地缓存，必须明确授权租约、断网策略、账号切换清理和媒体撤回承诺。304 也须先完成当前鉴权，不能只比较 ETag；静态构建 hash 资源可另外长期缓存。
- 退出/换身份应先提升本地 scope generation、关闭受限视图/释放 Blob、取消并拒迟到，再进入新身份；删除已发出的网络请求或下载文件不是可保证能力。

### 4.2 Cache change log 与执行 outbox 分离

- 领域事务可在同一提交中写「哪类投影失效」元数据；现有 project domain_events 可由适配器消费。
- `runtime_outbox` 的 start/signal 和 delivered_at 已用于执行，不能把 invalidate 当 start 消费，更不能在重建缓存时重放这些业务命令。
- 新增缓存日志时，推荐独立事件身份、source transaction/version、scope、变更的资源/ref、最小 tombstone；消费者有自己的 checkpoint、重试/幂等和保留策略。不复制用户全文、模型输入或令牌到失效总线。
- **提交顺序约束：** PostgreSQL全局 sequence 分配顺序不等于跨聚合事务提交顺序。现有命令持同一工程锁到提交，可利用单工程版本；统一跨工程/feed不能把看到较大 seq 就当所有较小 seq 已提交并跳过。
- 可选实现是按 workspace/owner shard 的事务内世代锁与持久 head，或明确处理迟提交/补洞的日志协议。只有已证明提交有序的游标才可推进；连接中断、日志保留到期、epoch 改变、来源过期都返回 resetRequired，客户端重读整个受影响 scope。
- 失效日志只通知重验；最后读写权限及源 revision/CAS 仍由原事务检查，不能把失效事件来不来当安全基础。

### 4.3 素材副本、原件与空间数字必须各算各的

- `assets/service.go:378-435` 的本地 SHA/size 检查及远端修复可复用，不另做以文件名判断内容有效的缓存。
- 本地权威模式下 `.data` 中原件是唯一已登记业务数据；即使配置了远端，也要证明该对象已完整复制并可恢复，不能仅凭存在 S3 endpoint 就清本地原件。
- `data/storage_space.go:84-166` 在同一次 RepeatableRead 中取本页/占用/预留，返回 `coverage.pageSnapshotOnly=true`。这不等于整个跨页浏览被冻结；缓存不得把后续页统计拼成「同一时点全量」。若产品需要固定全量导出或全页快照，须增加明确 snapshot identity。
- `uploads/service.go:145` 的 reserved 按 uploading/checking 且未过期计算；`:433-528` complete 沿原上传注册 Asset；`:554-636` cleanup 只清终态/过期上传临时分片。现有 Get 在 checking 时还可核对已登记结果，因此不能在通用层把所有 GET 都当永远无状态变化的可复用响应。
- 清缩略图/预览缓存、取消上传、移除作品引用、删除原件、释放工作室空间，应是不同操作，各有预览与原回执；「未被当前页引用」不能推出原件无用。

### 4.4 遗忘、来源撤回与派生副本

- `data/personal_agent_memory.go:150-163` 对突变 message ID 留幂等记录，避免重试遗忘前的创建重新复活数据；`:232-248` 读取 profile/memories 并形成 MemoryEpoch；`:394-448` 删除清正文并推进 revision。
- 工程记忆另有 `harness/memory_scope_write.go:99-115`：purgeContext、runtime_payload_purge、清受影响 attempt 的 request/render/result 及检索 payload，保留 adopted domain assets 和 accounting facts。
- 缓存架构必须登记 dependencyRefs 以定位全文检索、会话摘要、编译上下文、工具回执副本、离线包和本地页；不能仅删除列表行。不存在的来源关系应标 coverage gap，不宣称全量遗忘完成。
- 普通清缓存不调用遗忘；删除会话不等于删记忆；删除用户可读副本和保留最小账本/幂等事实必须分合同说明。

### 4.5 过程、消息与知识库不能统一为一个无语义 TTL

- `data/creation_process.go:451-515` 在当前权限下读取版本或动态过程，游标绑定 project/branch/actor/version/limit、asOf/revision/digest；来源集合改变可拒后页。不能把动态过程 cursor 当永久归档。
- `data/creation_process_shares.go:290-351` 发布/撤回与源校验；`:408-424` 公开读取校 published/expiry。私有版本、公开脱敏 manifest、已导出包使用不同 cache policy。
- `data/platform_messages.go:360-370` 在业务时钟下接替到点消息；`:425-462` 读取收件箱与未读；`:476` 明确本人批量已读；`:641-704` 管理修订 CAS。即使没有用户写操作，时间到点也会使旧列表/未读失效。
- `data/support_feedback.go:84-130` 将 workspace/user/requestId 同原请求内容幂等；`:168-180` 仅本人恢复原 request。客户端丢响应时应恢复这类原业务身份，不能全部塞成 `runId`。
- `data/knowledge_memes.go:175` 按时钟求有效状态，`:257-302` 核验/归档带 revision，`:312-385` 列表过滤可排归档；详情缓存必须接受新修订/墓碑，不因默认列表没有条目而复活旧 verified 内容。
- `harness/production_inputs.go:61-206` 固定原 message/hash 和 plan revision；`:281-506` 返工推进 task generation/Run/spec。持久计划/编排是业务状态，不能当可丢弃缓存；已有缓存投影不代替交接签收、角色 review 或采用。

## 5. 最小后端落地边界

**推荐顺序：** 先正确隔离与失效，再做本地持久缓存，最后在有负载证据时优化服务器热点。

| 阶段 | 后端交付 | 退出标准 |
| --- | --- | --- |
| A，基线与权威边界 | 明确主线/候选集成、完整 migration manifest、API data epoch/schema version、缓存资源注册表；默认私有响应策略 | 新库和已有库升级到同一目标；已应用文件 checksum 未变；来源缺口可见；不增 Run/hold/采用 |
| B，统一读投影合同 | 模块 adapter 保原权限/分页；统一 freshness/coverage/dependency 元信息、固定查询快照及 typed recovery locator | 无权限 read/304 都拒；同 ID 的跨用户/分支隔离；错误和部分返回不污染完整缓存 |
| C，事务失效与客户端订阅 | 独立缓存失效日志/世代、来源引用变更、墓碑、保留/重连/resetRequired；原 outbox 不改执行意义 | 提交倒序、重复/延迟/丢失事件、撤权、数据回滚与日志到期均能重验，不永久漏失效 |
| D，用户能力闭环 | 服务端草稿 revision CAS、全文检索定位、阅读锚点、统一清理影响预览、归档/删除/导出合同 | 双端冲突不吞草稿；删除晚到输出不复活；断网未知不重派；清缓存不删权威资料 |
| E，规模优化 | 基于测量决定PG派生索引/独立热点缓存；再评估Redis，仍以版本和当前鉴权校准 | 一万/十万历史、多人/多页/大媒体负载下记录实际p95/峰值内存/容量；不靠改变旧预算或降低权限来过测试 |

统一 BFF 如需要，先作为现有 API 进程中的类型化只读组合层，返回各模块的独立状态/coverage/checkedAt；一个模块失败不编造别的模块已全量。不能暴露任意 SQL、通用 GET/SET JSON 权威或透传客户端 actor/scope 的接口。Redis 不解决私有权限、草稿冲突、删除链、unknown 或已截断历史，故不作为首期依赖。

## 6. 迁移与跨分支集成的实际规则

主线现有 `095_creation_process.sql`、`095_sandbox_python.sql`、`096_support_feedback.sql`，以及 `113_platform_message_archive_time.sql`；候选另有个人095/节点096。

`backend/internal/data/store.go:43-130` 已证实：

1. Glob 所有 SQL，按**完整文件名**排序。
2. `schema_migrations.version` 主键是完整 basename，另记文件 checksum。
3. 对已应用文件内容不一致会拒后续迁移；老无 checksum 记录有单独 baseline 决策。

因此相同数字前缀、不同 basename **不是自动冲突或必然无法运行**。真正要检查的是完整顺序、表/触发器依赖、是否已在任一库应用、内容 checksum、新库/已有库两种路径，以及部署二进制对新 schema 的依赖。不能为了号码整齐重命名/改写已应用脚本，不能只读最大迁移头数字就判断本功能存在。

建议缓存集成前先生成只读 manifest：源码SHA、完整文件名+checksum、数据库实际已应用集合与缺口、所需功能探测；没有原数据库证据时显示未知。数据库恢复后还须提升 data epoch，使旧浏览器、旧搜索索引和旧回执投影失效；最新删除墓碑/权限状态的恢复要求由主设计另定，不能从回滚数据库推断未发生过删除。

## 7. 必须进入整体验收的反例

1. 同账号同资源 ID，但 API origin 或恢复后的 data epoch 不同，旧正文/未决操作不能命中。
2. 同 project 两个 branch、同 thread 两个作者，缓存键正确且服务端每次拒串读；撤权与 late Promise 同时发生不得回填。
3. 作品已改正文，旧对话继续可读；新生成/采用必须重验目标，聊天恢复不得恢复旧作品快照。
4. 原 Run 已受理、响应丢失、刷新后找到 original ID；缓存 miss、清缓存和网络重连均不增派发、扣费或采用。
5. 账号换出时 Asset HTTP 响应尚 fresh、Blob URL 仍挂DOM，或权限通知失联；明确能保证的阻断边界，不把服务端再次鉴权当本地清除证明。
6. 上传 checking/complete 丢响应，清预览缓存后仍能按原上传身份找回，分片/原件/配额各自一致。
7. 删除记忆/撤回素材与检索/编译/工人终结并发，派生缓存不能复活，被允许保留的账本/已采用资料仍正确。
8. 跨事务先分配小 seq 后提交大 seq，订阅者先见大值，迟提交的失效仍不得丢失；日志到期要整scope重验。
9. 到点消息接替、过期知识项、套餐周期跨界，没有任何前端写操作也使旧投影过期；打开不自动已读、收费或生成。
10. 创作过程分页与源资料改变并发，固定版本/动态过程/公开分享各守自己的 digest/coverage；撤回不会伪称已删除用户下载的文件。
11. 新库全量迁移、当前主库增量升级、旧客户端连新schema、回滚后二次启动分别留证，不能用一条 health/head 数字代替。

本次只完成源码审计与设计输入。上述新合同、失效日志、权限租约、跨设备草稿、统一搜索、删除与性能指标都需要后续实现与运行验收，保持「只定规则」。
