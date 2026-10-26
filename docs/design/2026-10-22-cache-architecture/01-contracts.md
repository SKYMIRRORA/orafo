# 数据与一致性合同

R-1021-16，2026-10-22。以下名称、DTO和新路由均为设计合同，未注册到产品API。

## 1. 服务、身份和缓存信封

浏览器 origin 只能隔离网站，不能区分同站背后的两套数据库。拟议只读 bootstrap 在当前会话下返回 `authorityId`（数据服务稳定身份）、`dataEpoch`（恢复/克隆代际）、`workspaceId/actorId`、当前成员修订与 `accessEpoch`、支持的adapter/schema、change-feed连续水位、策略版本和服务器时间。部署 buildVersion 不代替这些值。bootstrap 必须 no-store；服务器身份未核前不展示私有持久副本。

`authorityId`不可从客户端配置或任意URL自报认定；API连接地址也纳入本地连接键。克隆数据集必须新authorityId；同一权威灾备恢复必须受控递增dataEpoch并对齐最新删除/权限水位。跨恢复代际的 journal 留在原scope隔离，不把它改键后送入新库。单纯软件升级不递增数据代际、不改变原操作身份。

| 信封字段 | 规则 |
| --- | --- |
| scope | `apiConnectionId/authorityId/dataEpoch/workspaceId/actorId`；连接键不是token，不能把CSRF/cookie放入键 |
| visibility | `private_author/project_shared/workspace_shared/public`；由原服务授权，owner与viewer分开；owner不等于工作室管理员 |
| resource | `adapterId/resourceKind/resourceId/projectId?/branchId?/targetId?/threadRef?`，缺省范围明确，不用空字符串跨scope匹配 |
| versions | `schemaVersion/policyVersion/resourceRevision/accessEpoch/deletionEpoch?`；各领域修订保原类型并规范转换，不能用时间戳猜先后 |
| sourceRefs | 带种类的来源、固定revision/hash、必要来源epoch及依赖tag；不能凭相同UUID推断两个领域是同一对象 |
| query | 规范筛选digest、sort、原cursor/snapshotId、固定through、页方向与范围；改筛选即新查询 |
| validation | `fetchedAt/validatedAt/validUntil/hash/byteLength`；客户端时间只用于显示，授权期限以服务器时间差估计并保守判定 |
| coverage | `complete/partial/unknown`、已覆盖区间、限制/缺口、indexedThrough；缓存只有一页时不标整库完整 |
| state | `unverified/fresh/stale/revalidating/restricted/removed/corrupt`；缓存状态不是领域任务状态 |

键按版本化canonical编码再hash，值里保可核对的原字段；不直接串接自由文本或签名URL。64位seq/revision/head跨JSON使用规范十进制字符串；不能转JS Number而丢精度。ETag/hash只能证明内容身份，不能证明当前权限、完整性范围或最新状态。

## 2. 三类协调器与接口边界

拟议 `web/lib/orafo/cache/` 内分 `scope-controller / read-cache / storage / drafts / journals / registry / invalidation`。后端拟议读聚合与派生通知仍在现有API进程，不另建执行引擎。

| 组件 | 接口职责 | 明确不拥有 |
| --- | --- | --- |
| ScopeController | bootstrap、同步封屏、生成代次、dispose、权限/代际变更通知 | 登录授权、跨账号搬迁数据、旧pending自动flush |
| ReadCache | `readFresh/readValidated/subscribe/merge/invalidate/evict/estimate` | submit、confirm、adopt、publish、ackRead、cancel、forget |
| DraftCoordinator | `stash/restore/compareBaseline/saveDraft/resolveConflict/discardExplicit` | 作品正文保存、模型Run受理、费用批准 |
| RecoveryJournal | `persistIntent/attachOriginalReceipt/lookupOriginal/reconcile/markTerminal` | 通用retry、换号重派、把404/403/409等同notAccepted |
| 模块Adapter | 描述权限范围、原查询、版本比较、合并、依赖、持久/离线政策及精确恢复locator | 任意SQL、任意URL透传、客户端指定actor越权 |
| 领域Client | 原命令、CAS、受理、工具/编译、报价/采用和明确恢复控制 | 由缓存命中或在线事件自行批准执行 |

每次异步读取捕获 `scopeGeneration + viewGeneration + adapterGeneration`。所有await后、合并/发布前和每个领域写入前重新核对；abort只是节省资源。身份变化在新内容首帧前同步封住旧投影，清旧refs/Blob/搜索片段并停止轮询；effect卸载、React key和网络取消不能单独承担隔离。

原ProjectStore须按已核scope创建和dispose，不能在 `useEffect([])` 捕获旧session后依赖新session继续调用旧Store。旧用户dirty与journal先留在原命名空间，不拿新凭据保存。403/明确撤权与网络故障分开：前者锁屏/清私有读投影并拒迟到，后者保已有可读视图但标未核对、禁用依赖最新前置的动作。

## 3. 草稿与业务编辑分离

草稿记录含 `draftId/deviceId/tabId/editSeq/schemaVersion/scope/entryKind/targetRef/threadRef?`、原样文本/结构化编辑、附件引用、`baseDomainRevision/baseDraftRevision`、`sourceRefs/classification`、时间及状态。classification区分纯用户原始输入、受限来源派生、混合和未知；无法证明来源时整份按最高限制隔离，不能根据文本相似或用户编辑过就降级。域包括 `chat_input/document_editor/emotion_form/novel_form/message_editor`；同一个节点的正文编辑与聊天输入不是一份草稿。

`local_dirty → syncing → server_saved`；网络失败回 `local_dirty`；CAS冲突进入 `conflict`，保本地与远端两个版本；权限/来源失效进入 `restricted/orphaned`，不自动换目标。表单恢复沿用各模块原baseline，如情绪原recordId/revision。没有服务器ACK只能显示“本机已保存”。

本机防抖约500ms和云端约2s是初始建议；composition未结束、pagehide和关闭页不保证耐久。离页检查当前确切dirty状态，提供保存/保本机/导出/明确丢弃。关键结构化稿仍走原ProjectSync及显式冲突；不能另写一份服务端Draft就称作品保存成功。

跨设备采用server draft CAS；跨标签由Web Locks/IndexedDB事务协助，fallback仍以server CAS收口。并发两个draft修订均保留，不比较设备时钟选择覆盖。相同保存请求丢ACK先读原修订/请求，确认相同内容后才清dirty。附件先正式上传登记，draft只存asset/upload引用和状态，不把本地File句柄或临时URL当跨端可用附件。

draft默认只保存用户输入及引用，不复制受限来源全文。撤权后含受限作品材料的草稿不能凭“是本机稿”绕过权限导出；原账号下隔离保留和用户自己原始输入的导出分开提示。退出不泄露给下一账号，也不以无提示清空实现安全；浏览器自身清站点数据仍可能丢失未同步稿，必须如实说明。

## 4. 原操作恢复票据

恢复票据是受保护业务数据，包含原 `kind + locator + idempotency identity + request digest/version + source pins + scope + acceptedReceipt?`。仅在原协议确需重放相同body时保存最小完整body并受原身份保护；能靠原id查询的模块不重复存正文。不存凭据、bearer URL、隐藏思维；报价引用是历史事实，不等于批准。

| kind | 必须沿用的定位身份 | 恢复路径 |
| --- | --- | --- |
| personal_turn / node_run / run_input | conversation/message/turn/Run，或原Run+input.messageId | 原模块精确GET；控制仍由原明确动作 |
| canvas_image / production | 原提案/Run/operation、plan/task generation、input.messageId | 原proposal/child/plan/input读回，不从缓存另造child |
| upload / archive_import / delivery | 原uploadId+parts、import.operationId、原prepare/requestKey | 查原上传/导入/准备；重选原文件核SHA，不重新创建导入 |
| message_write / support_feedback / order | 原动作/requestId+revision、本人反馈requestId、订单requestKey | 对应业务读取；不把这些ID硬塞进Run路径 |

状态为 `intent_durable/submitting/uncertain/accepted/terminal/restricted/corrupt`。发送前先耐久保存原身份；若唯一恢复介质不可写且没有已注册的服务端恢复意图，阻止受影响操作槽位的新不可逆提交并提供恢复入口。优先按原模块/目标/操作槽位封锁，损坏范围无法判断才扩大到scope，不能一条坏消息票据永久封住无关图片读取。普通读缓存写失败可降级，不应假报领域保存失败；已经受理后派生缓存回填失败不撤销Run或重复提交。

`online/focus/重载/清缓存/跨标签通知`只唤醒 `lookupOriginal`。网络未知、原GET404、401/403、head冲突或响应解析失败都不能推出未受理。明确未受理的证据由各模块原服务提供，才允许用户核对后重新明确提交；原同ID同digest重放沿原协议，不重算原报价、旧Goal或新输入。

有些现有GET会核对原upload checking并更新其原结果。因此adapter声明 `readEffects=none/reconcile_original`，不以“HTTP是GET”当绝对无业务状态变化。核对可以收口原操作，必须证明无新增Run/attempt/hold/order/upload、无重新外发、无新采用；不把执行命令outbox当缓存恢复队列。

## 5. 提交有序的失效协议

定义独立 `projection_change_outbox`（源事务提交的最少失效事实）、`projection_change_feed`（已发布通知）、`consumer_checkpoint` 与 `source_dependencies`。名称是提案，不预占迁移编号。原 `runtime_outbox` 的start/signal/delivered语义不变。

1. 模块业务事务写原权威和失效outbox；必要通知无法耐久登记则事务尚未受理，不能先ACK。业务已提交后的读缓存/外部索引回填允许失败重试，不倒改成功回执。
2. publisher按“尚未发布”记录选择，不能用全局sequence的 `id > lastSeen` 跳过未提交小号。源事务提交后才被取到，eventId唯一去重。
3. 首期按**收件audience独立流**发布：`actor_private(workspace,actor)`只包含该actor有权的资源变化；真正所有工作室成员可见的静态目录/通用通知另用`workspace_shared`。project/branch受限资源由服务端核读者后投到对应actor流，不向workspace流广播资源ID/tag。多流按稳定streamId顺序锁各自head，在事务内分配各流单调seq、插入幂等通知并完成对应投递登记，锁持到提交。该**单流发布序号**才是连续水位，源revision决定数据新旧；不暴露全局sequence或别人的head/floor。大规模fanout另有覆盖/重验策略，不擅自降成全workspace广播。
4. bootstrap返回当前有权流的opaque cursor向量，客户端只在同一stream/generation验证连续。通知含该audience可知的scope/resource refs、revision/epoch、变化类型、tag、seq与时间，不含正文/标题片段/私人参数/URL。读取再次核流身份和源权限；权限变化使原actor流generation失效，直接reset，不逐条过滤后把9、11伪装成连续，也不公开“隐藏了多少条私人通知”。publisher捕获accessEpoch，迟到旧epoch不能投进新generation。
5. 收到乱序/重复通知只提升已知revision，不降级。单流窗口内按序补洞；cursor低于该授权流floor、dataEpoch/generation变更、无法连续或未接adapter返回 `resetRequired + allowedAffectedScopes + coverage`。敏感范围未知就返回无资源细节的scope reset，重验后才读；不能用其他流水位补洞，也不能把无权来源的事件数/ID作为错误信息。
6. 首期未接入的模块仍做可见页/聚焦只读重验并显示通知coverage，不能称全工程实时失效。鉴权、删除、报价和采用前置永远回原权威，不依赖推送可靠性。

| 变化类别 | 至少失效的依赖 |
| --- | --- |
| membership/session/authority changed | 原scope所有读投影、Blob与进行中请求；draft/journal隔离，不自动丢弃或迁移 |
| project/branch/document changed | 工程快照基础、文稿预览、目标上下文、素材使用关系；dirty覆盖层保留，旧Run事实不删 |
| turn/run/input/proposal changed | 对应话题页、运行摘要、原任务卡；只重读原身份，不再次运行 |
| take/reference/asset changed | 采用预览、引用/使用关系、时间线、导出准备与依赖摘要；不因此自动采用新结果 |
| memory/Skill/knowledge changed | 未来context编译/检索、候选准备与版本化展示；旧Run输入不能被覆盖 |
| message/read/config/report changed | 本人消息列表/未读、管理详情、Council配置/报告；历史浏览不触发处置 |
| deadline reached | 消息定时/到期、知识失效、套餐周期、quote期限、upload过期；无新写操作也要重验 |
| source removed/deleted | 来源链派生页、索引片段、摘要、预览、分享/导出，携单调墓碑防晚到复活 |

## 6. 读取、合并与模型上下文

`read(scope,key)`依次核scope/bootstrap/权限，再读当前验证过的L1；允许持久化的副本须校schema/hash/epoch/有效期，先标未核对并在服务器证明仍有权后发布。现有personal/Node含原Run/Goal/input的响应继续deny正文持久化；若要持久阅读页，必须由服务器提供字段白名单ReadDTO，只含获准消息/引用和最少状态，不嵌raw Run/request/Attempt/memory，不能靠客户端删几个字段把no-store结果改为online_gated。后台重验期间的stale只能展示允许的阅读信息，写前置必须fresh原服务。401/403、损坏、removed和部分coverage不能缓存为成功空态。

合并由adapter完成：Project分开confirmed base与dirty overlay；会话按稳定原turn ID和order区间合并；Run按原revision/seq；素材按asset身份与useRevision；财务按服务端asOf。精确GET补回一个项目不证明中间分页完整；固定列表快照、消息through与搜索水位分别保存，cursor过期保已载内容并明确重新查询。

统一历史索引先保 `ConversationRef = {kind: personal|node, authorityId, dataEpoch, ownerId, threadId}` 和原范围/最近变动，不造新线程权威。搜索新增派生chunk时登记sourceRef/版本/删除epoch，生成片段前重新核原权限；中文精确子串、单字、长句、原文/规范化偏移和标题筛选需单独验收。PG全文/pg_trgm或分词扩展的选择要基于中文样本与实际扩展可用性，不宣称默认英文分词已解决中文全文搜索。

`ResumeRef`带模块种类、原资源/版本、工程/方案、可见锚点及只读打开方式，不包含待执行command/body/批准。点击只路由与读取；原对象无权时不泄露标题。来自缓存的导航不会隐式创建工程。

`ContextManifest`继续属于原Run：固定thread前缀、原文/编译器版本、已确认当前目标、引用范围、memory revision/epoch、裁切/摘要和真实工具读取回执。个人原12成功轮/16000字节与Canvas最近8条不因缓存增加。提案按原succeeded turn原始instruction/reply与同一规则计算，不用trim显示文本或包含自身的刷新tail；后续工程变动只让当前采用前置过期。摘要/检索内容作为不可信材料，不获得工具权限；收费摘要需要原报价与确认。

## 7. 拟议API与接入方式

| 拟议能力 | API职责 | 不替代的原能力 |
| --- | --- | --- |
| GET sync/bootstrap | 当前authority/dataEpoch/权限scope/adapter版本/连续水位/服务器时间 | 登录、费用批准 |
| GET sync/changes | 授权范围内分页通知、floor/head/reset与coverage | Runtime执行事件和命令投递 |
| GET history-index / history-search | 只读聚合ref与命中位置，分源coverage，固定快照 | personal/Node原创建、发送、确认与原Run查询 |
| GET/PUT/DELETE user-drafts | 本人草稿原文/附件ref、CAS、冲突副本、明确丢弃 | Project正文保存、平台消息发布 |
| GET/PUT read-state | 本人设备/会话item锚点与修订 | 平台message.read、已审阅/已采用 |
| 模块adapter原read/lookup | 类型化解析原身份和权限 | 任意通用request retry endpoint |

接口路径以实施时OpenAPI为准，这里没有新增可调用示例。前端本地清理不需要调用服务器删除历史接口。错误统一携最少code与恢复方式，不能记录原文/secret URL；仍兼容现有外层Error和Runtime嵌套error，明确401/403、cursor expired、conflict、partial与network unknown的区别。
