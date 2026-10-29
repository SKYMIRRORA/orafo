# R-1021-16 节点与剧本话题归档、恢复

2026-10-25主线汇合：GitHub `8500ebee` 已发布 `136_project_collaboration.sql`，其原SQL保持；本任务未发布的归档SQL现顺延为 `137_node_conversation_archive.sql`。原候选136的完整文件名及准确LF校验作为迁移别名保留，不能按数字把协作迁移误认作归档。下文独立验收中的136为当时文件名，原证据不改写；顺延后的最终组合与升级验收见R-1024-03执行交接。

2026-10-25，America/Los_Angeles。承接总交接第16组；本轮仅本人私有节点/剧本话题收纳。现行用户授权是继续完成未完成任务；以下范围由根代理明确分工批准，不把代理方案当作用户新增原话。

## 范围和权威

- 独立树 `C:/Users/qianye/.codex/worktrees/unfinished-node-conversation-archive/orafo`，分支 `codex/node-conversation-archive-20261025`。从根 `1ec9264a` 建树，随后普通快进包含原依赖错误分类的 `f4e2a780`；该已有提交不属于本功能新增改动。交付 SHA 由提交后的根回执记录，不自嵌 SHA。
- 复用原 `node_conversations`、完整 turn/Run 与原私有历史权限。136 只增加 `archived`、独立 `metadata_revision`、快照的归档筛选和纯元数据操作回执表。数据库 turn 顺序、Run/attempt/unknown 原身份、正文、未发送草稿和源工程不被归档修改。
- 默认活跃列表，明确点击“已归档”查询归档列表；列表、搜索、cursor 同时绑定原 workspace/project/branch/target/actor 和归档筛选。旧分页快照保留原身份集合，成员后来归档也不会悄悄漏页；刷新才按当前收纳状态重新选择。筛选失败保留并标明上次列表，不能当空归档。
- 归档、恢复均为显式动作。打开归档只 GET 原话题；恢复前原话题不能新发送。归档门复用原新发送只读检查，位于合法原 Run/notice 重放之后；原已接纳任务仍可完成、读取与按原请求重放。没有取消、重试、结算、退款、模型调用或自动采用。
- 私有组织只要求当前原作者和当前工作室/工程/分支**读**权限，因此 viewer、只读工程及目标已移除的历史仍可收纳；不因此授予写源工程权限。事务依次锁 project→membership→branch→thread→operation，所有 SQL 使用同一连接。操作表仍归既有 personal plane，不进入项目快照、分支复制或工程清理；分类测试已包含新表。

## 操作回执和浏览器协议

`POST /api/v1/runtime/node-conversations/{threadID}/archive-operations` 的严格 body 仅六项：`operationId, projectId, branchId, targetObjectId, expectedMetadataRevision, archived`。版本是十进制字符串，拒绝 null/重复/未知字段/数字版本/尾随对象，沿用 64,000 字节请求上限。

`GET .../archive-operations/{operationID}` 只返回十项：`schemaVersion, workspaceId, actorId, threadId, request, requestDigest, state, metadataRevision, archived, recordedAt`。不返回标题、消息、prompt、草稿或当前资源正文。两路仅 cookie，会话原 CSRF 规则保持；匿名、无 CSRF、其他作者/工作室、当前已撤权均拒绝。外层无效 bearer 为 401，harness 的任何 bearer 明确 403，不混称一种状态。GET 可沿原鉴权续期 auth session，不能宣称全库零 SQL/零写。

原操作 applied 或 CAS conflict 均在同事务持久记录；同 ID/原 body 先重放历史回执，改 body/thread 为冲突。metadata CAS 独立于 turn/head，最大 int64 不溢出。GET404/503 不证明原操作未应用。UI 不自动重 POST/换 ID；已知 CAS409 也先 GET 原 ID 证明冲突再清本机待核标识。

浏览器复用 H0 `browser-operation-slots.ts` 的短 IDB 事务权威与 native WebLock；锁仅持本机读/CAS/readback，不跨 HTTP/摘要计算。一个已核 authority/data/workspace/actor/project/branch 槽，记录原 ID、scope、版本/动作和 typed 摘要，不复制正文。完整 access key、session generation 和宿主关闭代际在 await 前后复核。LS 仅独立 projection；本功能没有旧版 legacy 槽，不改其他 journal。IDB/安全门不可用、abort、quota 时新 POST0；已有原 ID 仍可只 GET，不能安全清除则保留标识。两个新版协议页面即使各自 LS 视图陈旧，也以 IDB 唯一槽准入；未升级的旧包/外部删库不被纯前端证明为全平台原子。

历史 applied 回执只证明原操作，不替代当前 head。原 archive 后别人 restore，再恢复原 archive 回执时必须 fresh GET head/list，显示当前 active/metadata3，不把历史 archived=true 贴回当前 UI。操作成功与当前读取失败分别显示；归档其他话题不自动选择它或清当前输入。

## 实际验收

| 验证 | 本轮实际结果与证据 |
| --- | --- |
| 真实隔离 PG/httptest 交叉 | `go-final.json` actual exit0：harness28顶层/4子例、httpapi5顶层、data3顶层，共 **36顶层/4子例，0skip/fail**。包括新11归档顶层、真实 cookie/CSRF、全部原 NodeConversation、节点全文查询/超时、注册合同与 personal plane。注册/文档均799。 |
| 最后严格 body 与 typed 摘要 | `go-pure-final.json` actual exit0：重跑2个已有顶层，新增5个非法 body 子例全过，**去重合并仍36顶层，共9子例**；无 DB。Go typed JSON 与 TS 同一 SHA `be798c35572b735936aaaeaa0ab2bcee9a9aa00a9a4616f963a2a04ce187f370`，版本9007199254740993逐字保持。 |
| PG 故障与权限 | 原成功 ACK丢弃→原 GET/同 ID重放、异 body冲突、独立 CAS冲突落库、同 ID并发一次增量、不同 ID并发一胜一冲突、commit故障行与回执同时回滚、MaxConns1/会员锁60ms取消后连接可复用、跨作者404/撤权403和外层401、目标测试库物理移除后 viewer 收纳均过。 |
| 原任务兼容 | 已接纳 Run归档后原202重放、原结果完成读回；另一例仅在新测试 schema 模拟 waiting_external/reason=unknown_outcome，原 Run整行MD5与原ID不变、元数据版本9007199254740993→9007199254740994准确，attempt/hold/provider_usage0。**不是旧真实供应商unknown或held账本验收**。 |
| 单元、类型、构建 | 5文件 **123 unit PASS**（新journal39、client9及原75），完整 `npm run typecheck` actual0；Vite mode test禁自动登录、API target127.0.0.1:1，**2743模块 actual0**。原大chunk和静/动态import提示保留，不当性能验收。 |
| 普通 App 同包 | **28 PASS /0skip/retry/flaky/unexpected，57.165664秒，actual0**：新19归档＋原export8＋全文search1。三宽1280/390/320、活跃→归档→只GET打开→恢复、原输入/选区/滚动不变、其他行不选中、丢ACK整页刷新只查原op、404/503保ID、IDB missing/abort/quota0POST、两真实page/原生锁/强制陈旧LS仍唯一POST、关闭等锁0POST、POST/GET A→B晚回保原、workflow hidden/收起重开不清旧指针。全部明确fixture；除归档预期POST外无业务写、无 unhandled/pageErrors。 |
| 环境释放 | 只用已授权55440 `orafo_root_final`，结束真实核非系统schema0/其他连接0；已通知根释放。5316静态服务器和全部临时浏览器已退出。未开 API/worker、未触55432/55439、无供应商/新费用。 |

证据均在本树 `.local/node-archive/`，不提交运行产物。`go-final.json` SHA256 `cf5f43724a5f8c654e5f6b97e280f72f360a1ac60f47580f2567c7800934241a`；`go-pure-final.json` `8232fa56cf4e86155cb6c6a3185bff87e8edcade9b9760af8e21cc697a474117`；`unit-final.log` `f2aea7d16be4ab2ae6986d09b3ddcf640880d80b5b107849459f9ad6e157fa96`；`app-final/results.json` `6584f82158087dd532a144ecc770863cf3371b42aa2a92b29f0895923c85dcef`。三宽归档列表截图也在同报告目录。

## 保留的失败与边界

第一 PG8例为6过2失败：测试触发器 `$$` 被 JS replace 转义为 `$`，以及搜索夹具把未形成 turn 的 note正文误当话题标题；均修夹具后真实补过，原 `go-first.json` 保留。后续 HTTP夹具最初误把外层无效 bearer 401期待为403，按实际分层更正，未放宽鉴权。追加 unknown测试初编译误引不存在的 Run.Error，改核真实 reason/state，原 build-fail 日志保留。

首13App为8过5失败：IDB abort/quota两例揭示一个真实提示缺口，prepare0POST失败后 finally 的空槽读清掉“没有发送”错误；已加client反例并修为保留操作错误，空槽读取不改写它。其余3为夹具 Popover Escape关闭整个宿主、刷新自动恢复已开编辑器后重复点击底层卡片、第二页安装明确route前已读共享指针；改为先首页装fixture、按实际宿主开合和等待真实 response.finished/两RAF。后续13例11过2失败均为夹具关闭/过早路由；修后19新例及最终28同包全绿。所有旧报告目录保留，不删除失败凑通过数。

本批只实现原节点/剧本私有话题收纳，不做删除/置顶/分支/外部分享/个人全量历史，不改计费、quote、采用或模型读取。3秒 context预算验证的是 SQL/锁取消与释放；沿用有界 body读取，未新增原生 socket慢请求体 wall-clock deadline，不能称完整HTTP体3秒保证。共享部署、旧真实unknown/held、跨机器/旧版热切换、用户内容与视觉认可仍未验。本机 headless Edge 静态fixture不替代真实账户材料或部署验收。

根统一六账、README/AGENTS/CLAUDE、`.wolf`、最终OpenAPI/TS/CLI生成及普通主线整合/推送；本分支只提交上述相关源、测试和此固定交接，未直接推远程或编辑中央生成物。接手后先合提交，重生声明的两路合同并按根集成包复验；无需恢复本机测试原件或再派任何旧任务。

## 后续窄修：真实 API 的 viewer/reviewer 准入

首批交付 `fa260d86fdd780c2744f6ff4a51877301c5881e6` 后，补核 `cmd/api/runtime.go` 的真实生产接线发现旧全局 authorize 会拒绝 viewer/reviewer 的所有非GET；首批 repo/HTTP fixture 证明的只读收纳权限尚未穿过该生产门。此处另交独立 delta，不把首批 fixture 冒称已验证真实 cmd 接线。

将原 SetAuthorize/SetProjectAccess 抽为 `configureHarnessAccess`，生产 `configureRuntime` 唯一调用相同配置；仅当内层 chi 已匹配的 RoutePattern **完全等于** `/node-conversations/{threadID}/archive-operations`、方法POST、cookie私有身份且无Authorization时，允许只读作者进入已有 Repo fresh membership/project/branch/原actor/Tx门。没有按URL前后缀、原始URL或伪造route context放行；其他 viewer/reviewer 非GET保持原拒绝。新路由自身的cookie/CSRF检查、完整scope、CAS和原回执协议均未改。

真实新 `TestRuntimeArchiveProductionWiringViewerPrivateMetadata` 走生产同一配置、`httpapi.New` cookie/CSRF→StripPrefix→实际内层 chi→Repo/新隔离PG schema，MaxConns1，无fake Principal/route context、无进程/dispatch生命周期。原权限先留下403红例；第一次红例的测试断言错误捕获父t，随后改为子t再复验红，未以测试框架错误冒证业务失败。修后首轮唯一剩余失败为邻近GET-only回执路径的POST实际405而夹具期待404，更正该router状态后全过，没有放宽路由。

最终 `.local/node-archive/go-runtime-viewer-final.json` **2顶层/11子例全PASS、0skip/fail、actual exit0**：新增1顶层/6子例核本人viewer归档/恢复200、别人thread404、CSRF403/无效bearer与匿名401、邻近已注册创建/notice/canvas POST仍403及GET-only路径POST405、reviewer仅同一私有例外、当前撤权401；Run/attempt/hold/provider_usage/turn均0。另原5个quote配置子例实际通过，供应商请求数0，保持原报价配置。SHA256 `6e3fc21f33e26f23676c0713295c4a55e0ea16f0769e5f9563a7dc5f1368d1aa`。未重复前端或旧宽套；没有更改模型、价目、Run、记忆或其他权限。

本轮临时接回55440，只建 `runtime_archive_*` 测试schema；结束再次SQL核非系统schema0/其他连接0，已释放，无持久API/worker或新费用。仅cmd/API源、新定向test和此交接三路径为后续delta，父提交为fa260；根统一接收和整合。

## 后续窄修：归档入口的精确 JSON 字段

根/独立复核者发现原 `nodeDecode→StrictFilmJSON→encoding/json` 并未真正闭合字段大小写：完整合法六键旁附 `Archived:false`、`OperationID`、`ExpectedMetadataRevision` 等别名，会被大小写不敏感的 struct 解码接受并覆盖值；同值别名也从 typed 摘要中消失。此前“未知字段严格拒绝”只覆盖未知名称及同拼写重复，不能当大小写别名已经封住。此为归档 wire/body/digest闭合缺口，原作者/权限锁仍生效，**不是鉴权绕过**，不改写已保存的原回执。

仅 `node_conversation_archive_http.go` 新增 bounded raw入口检查：仍64,000字节、有效UTF-8、无附加query；先 token校验解码后的字段名称精确为六项、各出现一次且非null、无尾随对象，再调用原 `domain.StrictFilmJSON` 完成原 typed值校验。`archived:false` 算真实必填值。没有修改全局 StrictFilmJSON、旧 Run/notice或其他请求解码，也没有改变已核scope、CAS、原operation GET、费用或生成流程。

`.local/node-archive/go-exact-json-red.json` 是真实反例 actual1：8个大小写alias均在 nil-Pool真实handler越过原decode到authorize；新测试PG中四个完整body附alias实际200/409，原metadata从1变3、产生4个原operation，原费用/Run仍0。这些仅新隔离测试行，随后清除测试schema，不涉及原数据库或用户正文。

最终 `.local/node-archive/go-exact-json-sealed.json` actual exit0：**6顶层/31子例，0skip/fail**（harness5顶层/25子例，cmd/api1顶层/6子例），SHA256 `c4a5a03e349dc77902b8f6fbd9f000989ae778d212db2cab50b86b21c0b2c2ee`。包含8种alias、六键分别missing/null共12例、原duplicate/未知字段/null/尾随对象5例、纯false合法保存、typed摘要/原lostACK重放，以及真实生产cookie/CSRF/inner-chi权限链。非法入口的nil-Pool/authorize0证明在harness解码边界0SQL；PG再证原metadata/revision不变、0operation/turn/Run/attempt/hold/provider_usage。外层真实鉴权本来可查询/续期session，不能把边界0SQL扩成完整API所有SQL0。

本轮仍只临时用55440新测试schema；结束SQL核非系统schema0/其他连接0并再次释放，未启动循环/API/worker。源码、窄测试、此固定交接为独立delta，父为 `480a8c6e`；未重复无关宽套或前端，不改中央/生成合同。
