# 前端缓存与跨模块集成源码审计

2026-10-22，America/Los_Angeles，R-1021-16同目标深化。本文是只读源码审计与设计建议，没有修改业务代码，没有运行浏览器、HTTP或模型验收。

## 取样范围与证据身份

- 公共模块基线为`origin/master = 9e1ea7f9`，通过`git show origin/master:<path>`读取；表中未另标的行号均属于这个提交，不是共享工作区的未提交改动。
- R16个人分页与节点完整存档基线为当前独立任务分支`c5272e63`。它与上述master分叉，不能把本分支已实现事项写成master已集成或主台已部署。
- 在master的`web`树中检索`indexedDB / IDBDatabase / CacheStorage / caches.open / serviceWorker / BroadcastChannel`没有命中。目前主要是组件状态、进程级Map以及localStorage/sessionStorage，尚无统一浏览器缓存服务。这是所检索源码的结论，不是浏览器运行环境的全量探测。
- 主工程中的素材、个人中心、传输台等并行未提交稿不在本审计的实现证据范围。若集成它们，应先固定其交付提交，再补adapter和验收，不从别的聊天状态推断已交付。

## 当前可核实现与接入建议

| 编号 | 模块与源码证据 | 当前行为 | 集成缺口与建议adapter |
| --- | --- | --- | --- |
| FE-01 | `web/app/main.tsx:27`；`web/app/page.tsx:81–115,373`；`web/components/auth-gate.tsx:167–184` | HomeContent在`useEffect([])`中创建ProjectStore并捕获当时session；session变化时调用`resumeAll`。重新认证期间AuthGate保留children，再把新session交给同一组件树；App/HomeContent没有以账号身份作key | 不可假设登录变更一定卸载组件。顶层`CacheScopeController`按workspace/user/authEpoch同步暂停读取、封住旧投影、dispose旧客户端，再为新scope创建store。旧用户未决写入不得在新用户登录后自动flush；同用户重新认证也须先核身份、权限与原请求 |
| FE-02 | `web/lib/orafo/auth.ts:21–33`；`http.ts:55–148` | session/CSRF在内存；登出清CSRF；GET对临时网络错误最多重试一次，普通写入不因网络错误重发。401及明确csrf_failed可恢复认证后重送一次 | HTTP层没有统一domain缓存/失效契约。增加`ScopedReadAdapter`与请求代次，返回前核scope；保留现有“明确认证拒绝才恢复重送”例外，禁止把通用缓存的retry/stale重验扩成任意POST重放。Blob和JSON读统一受scope生命周期管理 |
| FE-03 | `web/lib/orafo/store.ts:225–266,304–329,337–355,414–438,610–619` | 每Store保存syncs/snapshots/productions Map；list可保已载工程；普通命令ACK推进SyncIndex，snapshot等实际GET才更新；save强制flush/rebase/GET并拒未决编辑 | `ProjectSnapshotAdapter`缓存已确认server snapshot及revision，编辑overlay单列。不能把“Map内存在”当已保存；继续复用`save/saveCreationBasis`作为付费、生成、采用前置。列表缓存不得替换具有pending的同工程sync；失效只标记基础版本，不能丢输入 |
| FE-04 | `web/lib/orafo/sync.ts:74–189,208起` | pending/basis/state分开，500ms合并编辑；401/refused会阻塞，拒绝后的重试需明确保存；结构化正文有专用冲突守卫。pagehide flushNow并行发出命令，不等待回执 | `DraftOverlayAdapter`记录本地dirty/baseRevision/冲突，不接管领域命令重放。pagehide发出不代表保存成功；需要恢复记录与服务器GET收据。撤销/重做仅操作编辑overlay，不撤销聊天/Run/费用；统一缓存清理不能调用flushNow或触发领域写入 |
| FE-05 | `web/lib/orafo/store.ts:23–53,57–68` | 旧`orafo:chat:${projectId}:${cardId}`不含作者/工作室，兼容读取并截40条；复制重映射作品内话题/节点数组 | `LegacyConversationAdapter`只识别旧来源，不能自动归当前作者。新完整聊天独立读取，禁止rebase/undo/复制工程时整块迁移成新作者原话。迁移应确认真实来源、覆盖范围及原Run未知；本机旧副本只作待识别材料 |
| FE-06 | `web/components/workbench.tsx:103–150,210–240,702–705,3032` | 聊天开关/表单、视图、起步草稿按project存sessionStorage；assistantDrafts仅按nodeId内存；`orafo.ai.pending`是全局单键。普通节点输入并未统一持久化 | `DraftRepositoryAdapter`键至少包含workspace/user/project/branch/entry/target/thread；表单schema/baseRevision独立。恢复先验证当前scope，不以同节点名或同文本串题。页面切换可保草稿，账号切换隔离；来源被删后按仍有权范围及draft来源分类决定是否可导出，混合/未知受限稿隔离，不能暗换目标 |
| FE-07 | `web/lib/orafo/text-task-history.ts:19–29,72–96,120–146` | 全局`orafo:private:text-task-history:v1`最多60条，带原指令与240字reply预览；列表只按project过滤；GET原Run再核project/object。storage事件跨标签合并 | 需要迁移到带作者/工作室/方案的`OperationJournalAdapter`；旧条目无可靠作者时不能展示其私有正文。最多60条不能裁掉unknown/未决身份。任务状态必须从原Run读取；最近历史预览不是完整聊天或重新执行依据 |
| FE-08 | `web/lib/orafo/personal-agent-runtime.ts:122–167,185–240,332–400`；`use-personal-agent-runtime.ts:4–17` | master个人客户端按namespace重建；localStorage只保存会话与未决操作指针，正文从服务端读取；epoch/view/readVersion拒过时响应，保原Run/控制messageId | `ConversationReadAdapter`复用这个隔离思想，但master此处尚无R16完整分页。集成前先采用c527个人分页合同；统一缓存不能把原Run控制/报价确认变成列表重验副作用。运行、提案、费用、采用分别保权威 |
| FE-09 | c527：`node-conversation-history.ts:89–109,123–178,180–210`；`use-node-conversation-history.ts:4–9`；`node-conversation-context.ts:12–36`；`workbench.tsx:519–550,1672,1741–1824` | 独立节点client含epoch/view/read/list/older代次与原ID指针；401/403清私有投影，网络错误保旧内容；固定页与原turn精确恢复；上下文从原Run冻结prefix，提案hash从原轮raw reply算。完整记录与8条送模窗口分开 | 先解决与master的代码/迁移/合同集成，再注册为adapter；不可直接复制旧Workbench覆盖并行改动。统一层必须保留游标覆盖范围、原始文本与context compiler版本，不能用缓存最后8条替代完整存档，更不能用新tail重算旧Run的依据 |
| FE-10 | `web/lib/orafo/emotion-draft-cache.ts:19–72` | 当前页面内Map；owner切换清空；scope含project/branch/entity；草稿恢复保留原CAS基线并明确conflict，关闭页面后丢失 | 适合作为`DraftRepositoryAdapter`范本，保留原recordId/baseRevision与用户输入；持久化与跨设备是后续功能，不把已有内存草稿叫云同步。服务器新稿不得静默覆盖dirty；保存ACK丢失先核原record再判冲突 |
| FE-11 | `web/lib/orafo/image-request-journal.ts:10–50`；`production.ts:84,430–465` | 图片journal按user/workspace/project/branch保存完整原请求，写后回读验证；同scope内存队列并可用Web Locks。seen/dismissed仅按project保存，属于显示偏好 | 原请求journal是恢复必需数据，不是LRU缓存。迁移通用层时保持id、body、quote、scope及同目标锁；不能清缓存后失去unknown再开新Run。seen/dismissed迁移到用户scope，可降级/清理；锁只解决浏览器并发，不能代替服务端唯一约束 |
| FE-12 | `web/lib/orafo/workspace-anchors.ts:21–74` | 原操作键含工作室/作者/工程/方案；unknown等未决条目保留，60条容量优先保pending，持久化失败时拒新提交；GET和明确提交分开 | 复用为通用journal“未决不逐出/关键写失败拒派”的样板；分片上传、引用、音视频取回也由其原typed pointer恢复，不把任意id猜成Run。可清理终态显示副本，不能删除服务器回执 |
| FE-13 | `web/lib/orafo/media-library.ts:22,103–185,187–191`；`web/components/canvas/workspace-assets.tsx:320–328` | 上传从服务端读列表/原ID/已确认分片，重新选原文件核SHA/size/name，8MiB分片；complete或part掉响应先GET核对；Blob仅用于本次传输/预览；文字预览限定256KB并标truncated | `MediaPreviewAdapter`只缓存可重建缩略/文字预览，按assetId+SHA+访问scope+策略版本建键。`UploadReadAdapter`缓存进度，但服务端已确认分片和quota是权威；清预览不能cancel上传、释放预留或删原件。不能把浏览器上传进度当已存服务端字节 |
| FE-14 | `web/lib/orafo/workspace-assets.ts:68起,146起` | assets是project objects/takes/原件的投影，不另建第二资产库；同take去重、排除失效card，提案来源、选用与targetUpdated分开 | 素材列表query依赖当前branch、project snapshot revision、takes/metadata/useRevision。改变采用、删除引用、归档工程后精确失效列表/使用关系；旧生成媒体仍可在历史读，但“可采用”必须按最新前置重验。缓存命中不能写adopted或推断未使用 |
| FE-15 | `web/lib/orafo/novel-store.ts:26–42,55–105`；`novel-runtime.ts:108–129` | 小说资料/分析/阶段记录是普通版本化note实体，scope含project/branch/script，固定ID来自scope/kind/key；保存用CAS、真实快照回读。Run journal先落服务器note，再创建原Run，丢ACK不续派 | `NovelReadAdapter`缓存记录投影与解析产物，键加sourceHash/outlineHash/script revision/编译器版本；源正文和已确认分析note不是缓存。换原著/总纲/目标集时使派生读取过期，不删除旧证据或原Run。不能把隐藏画布note当不再存在 |
| FE-16 | `web/components/platform-messages.tsx:237–279,379–429`；`web/lib/orafo/messages.ts:274–283` | 管理写入journal按namespace放sessionStorage，含原requestId/正文与expectedRevision；收件/未读从服务端GET；已读是明确POST。草稿与写入待核对有独立dirty状态 | `MessagesReadAdapter`缓存列表和未读显示，服务器读状态权威；打开、缓存命中、预取均不自动已读。发布/归档/定时替换后失效列表/详情/未读；未决发布journal保留，清缓存不能变成重复发布或丢编辑草稿 |
| FE-17 | `web/components/council.tsx:158–159,195–222`；`web/lib/orafo/council.ts:23` | 原日报/修订ID按namespace保存sessionStorage；公开观察回执有fetchedAt、SHA、coverage及cached标识 | `CouncilReadAdapter`只缓存实际报告/成员投影；日报生成与修订原请求是journal。观察源缓存要保来源时间、限制及缺口，不能用本机命中推断新抓取，也不把报告未提及当项目未实现。旧报告归档不撤销已登记行动 |
| FE-18 | `web/components/knowledge-library.tsx:44–77,159,182–184`；`knowledge-import-intent.ts:52起`；`personal-memory-intent.ts:5–66` | 知识库30秒可见页轮询/聚焦刷新、查询防抖、namespace导入intent；个人记忆解析只开审阅卡，修改必须带原revision与明确scope | 知识卡缓存保revision/verifiedAt/expiresAt/source；分页列表未含归档项不代表精确详情消失。个人记忆不能由历史缓存自动晋升；forget/correct须使当前compiler、候选匹配列表和旧revision读取失效，历史事实如何保留遵从服务端删除合同 |
| FE-19 | `web/lib/orafo/project-archive-import.ts:10–45,56–65`；`store.ts:278–297` | 浏览器仅保存导入operationId及文件名/大小，不保存ZIP/media字节；重新选原件，服务器验证；打开已导入工程先读权限但保当前未保存sync | `ArchiveImportJournalAdapter`必须与可清ZIP预览分离，原operationId不因刷新/切页变更。导入/复制工程是新作品身份，不继承旧账号私有聊天、旧Run批准/unknown任务；打开结果不覆盖当前工程dirty状态 |
| FE-20 | `web/app/page.tsx:118–126,334–347`；`web/components/timeline/film-export-dialog.tsx:23–56` | 模型能力focus刷新，账户usage按页面读取；Billing key仅workspace。导出准备按actor/workspace/project/branch核对localStorage，引用实际准备请求 | `CatalogReadAdapter/BillingReadAdapter/DeliveryReadAdapter`分开。价目、余额、quota与批准不允许stale值作为写入前置；缓存可用于看旧单，但确认价格/生成/导出须走原服务端准备和核价。下载链接过期或浏览器触发不证明文件已落盘 |

## 应优先补齐的架构合同

1. **身份与生命周期控制。** 缓存owner必须至少为`workspaceId/userId`，资源范围再加project/branch/entry/target/thread；会话重新认证、切工作室、换用户、撤权分别产生代次。每次异步操作先捕获代次，所有await后、publish前与发写入前复核。AbortController只是节省资源，不能代替迟到结果守卫。组件React key可辅助重挂，但不能作为唯一隔离措施。
2. **四类客户端状态不混放。** 已确认领域投影可以重建；未发送草稿保exact text与base revision；未决操作journal保原身份/正文摘要/明确状态；显示偏好允许丢失。它们分别清理，不能靠一个`clearAll()`扫localStorage。服务端原作、聊天原文、Run/费用、已审记忆另有权威，不能叫浏览器缓存。
3. **统一adapter接口只管读取和生命周期。** `readFresh/readCached/subscribe/invalidate/dispose/estimateSize`可以共用。`send/confirm/adopt/ackRead/cancelUpload/forgetMemory`仍属于领域服务，缓存命中、重验、预取、迁移均不调用这些命令。确需恢复写入时，由各领域的typed原操作恢复器处理，不给通用层一个“自动重试所有POST”的接口。
4. **版本与覆盖范围明确。** cache envelope保存scope、schemaVersion、sourceRevision/sourceHash、策略/编译器版本、fetchedAt、freshness、coverage、cursor snapshot。只存“最近页”不能声称全部；精确GET补回某个Run也不证明两页之间已覆盖。打开旧历史只定位读取，继续发送要使用原thread/head和当前目标权限。
5. **已确认snapshot与dirty overlay协调。** 失效标记只表示基础投影待更新，不丢用户输入。fresh GET与dirty期间相遇要按字段rebase/CAS或显式冲突；不得一律“服务器覆盖本地”，也不得把local编辑整体写回覆盖其他模块刚生成的内容。采用/报价前保留现有`saveCreationBasis`真实GET门禁。
6. **失效是依赖图。** source/entity revision变化影响正文预览、派生提示、原目标可用性、素材使用关系和候选可采用性；旧Run及聊天事实不随此删改。take.select影响作品投影、时间线和使用关系；memory revision/status影响未来compiler；message read只影响该作者的read/unread查询；asset删除或使用权限变化使预览URL、详情及导出准备失效。
7. **多标签与多端。** 现有少量storage事件/Web Locks不能当全应用协作。未来跨标签通知只发typed scope+resource+revision，不广播正文或凭据；收到消息后标失效再按当前身份GET。服务端CAS/幂等仍解决并发。跨设备要有服务端草稿/阅读状态，不能靠浏览器键、Git或BroadcastChannel承诺。
8. **容量与清理。** 可重建预览使用按字节预算的LRU；草稿与未决journal单列保护，容量不足应先报告并清可重建项，关键身份仍存不下时拒新不可逆提交。不得裁剪unknown journal或完整已存档正文来凑容量。object URL需有引用计数与dispose回收；原媒体、上传分片、存储预留和云端历史均由原领域服务管理。

## 必须纳入整链验收的前端场景

| 场景 | 必须观察到的结果 | 禁止混作完成的证据 |
| --- | --- | --- |
| A用户会话过期，重登录B用户，旧GET/Hash/Blob解析随后完成 | 在B首帧前屏蔽A私有投影；旧回调不publish、不POST、不flush；B的新Store与缓存scope独立 | 只有登出后重新挂载的单元测试 |
| 同作者同工程不同方案/同节点两话题来回切换 | 草稿、历史游标、Run待核对、最近上下文分别隔离；打开只读，明确发送才追加原thread | 只比节点标题或合成消息数组 |
| 工程已有dirty，模型Run回执或另一端更新到达 | 基础snapshot可前进，用户输入保留；采用前真实保存/回读；冲突可核对 | 只得到命令ACK或旧Map snapshot |
| POST已受理但响应丢失后刷新，再点清理缓存 | 原Run/operationId仍可查；不会因为清缓存新派任务；未决journal受保护 | GET404后直接换ID重发 |
| 打开更早页时新轮到达、游标过期、同页重回 | 不漏重、稳定锚点、coverage真实；过期保已载页并显式刷新 | 仅SSR快照或“最多100条”的fixture |
| 原节点被删/工程归档/权限撤销 | 删除来源仍有权时只读原历史；撤权立即隐去旧投影并拒迟到；禁止暗换节点继续执行 | 把403当离线错误继续显示私有缓存 |
| 草稿恢复时服务器内容已变，或保存ACK曾丢失 | 先查原记录；同内容确认保存，不同内容保两个版本并显示CAS冲突 | last-write-wins或静默覆盖dirty |
| 上传中刷新、重选错误文件、完成ACK丢失、清缩略缓存 | 查原上传ID与已确认parts；错SHA拒绝；清预览不影响上传、quota或原件 | 本地进度100%或相同文件名 |
| 余额、模型价目、素材使用权限在缓存后变化 | 可看旧事实；任何新生成/采用/导出按服务端最新前置拒绝或重新准备 | 旧缓存价目、旧quote或旧预览URL命中 |
| 清浏览器数据、存储配额耗尽、schema升级中断 | 已存云端历史可重新GET；未存草稿与本机journal缺口明确；迁移保旧记录且不触发业务写 | 声称清缓存绝不会丢任何本机未提交内容 |

本次仅形成这些源码证据和设计输入；上述新增控制器、adapter、跨端状态、失效总线及整链用例均需由主架构进一步定义和实施，不能据本文升为已实现。
