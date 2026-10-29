# R-1019-06 社区发布到推荐隔离整链

## 2026-10-25 PDT：待核对操作绑定已验证的数据服务

承接用户总交接「全权处理」「继续」与根本次窄分工，从 `e8123ea1`（含账号b0、写前保存859、Council并发修复）新建 `community-verified-realm/orafo` / `codex/community-verified-realm-20261025`。本批只改社区前端/专项及本固定交接，不改后端、迁移、中央六账或生成物。

原actor-only pending sessionStorage确有跨数据服务误恢复：新增authorityId/dataEpoch两条实际红例均在旧实现加载原body/ID而失败，原件 `.local/community-realm/red.log`。现普通公共路由在登录后，复用当前session/generation下的 `useCacheBootstrap`/`readCacheScope`，先验证数据服务再挂可编辑社区；unknown只显示真正的核验等待，503/失败保留原记录、明确重读，不伪装匿名或空成功。初次等待时没有可编辑私有表单，验证完成后输入不被后续初始挂载重置。匿名公开GET不请求bootstrap；登录overlay取消仍保公开卡原DOM。

待核对记录改为v2 envelope，含 `version:2/authorityId/dataEpoch/actorId/items`，持久key为 `orafo:community:pending:v2:<authorityId>:<dataEpoch>:<actorId>`。社区profile与mutation receipt在服务端归user-global，同一用户换工作室或accessEpoch后经fresh核权仍可恢复同一原ID/body，不按workspace另造一份。当前完整verified scope（包括workspace/access）与原session代数是每次HTTP/队列读取、发送、回执await前后的live闸；旧client未dispose也不能按新proof发请求或接迟回。新realm只读自己的槽，不枚举、读取或清除其它v2槽；允许用户明确另写独立新操作，但不拿新realm的404推断旧unknown没有执行。

旧 `pending:v1:<actor>` 非空、损坏或无法读取时，保原字节，仅显示「待原环境人工核对」通用提示，当前新write暂停；不自动解析旧body用于编辑/发送，不迁移、不认领、不删除、不重POST。没有提供绕过或一键清除入口；原环境及身份仍须人工确认。当前v2的version/身份/行/ID或对象键不符也整批保留并挡新写。写前保存并逐字回读仍保留，新增对已读原raw的比较防另一存活queue或后来腐坏被覆盖；真正交给HTTP前再确认一次。存储失败、局部账号/proof变更和迟回只保原unknown ID，不借重建ID重新派发。此处存储仍是本浏览器sessionStorage，不能称跨设备或关闭浏览器后的持久化。

更正下文b0时点「原匿名事件仍可用」：那只是旧client对 `/events` 的例外，真实后端的anonymous optional middleware与events所在登录group始终未放开匿名POST。本批移除client例外，匿名所有非GET就地401、0 HTTP；带曝光token的访客卡也不向后台记伪曝光。已登录events仍须当前proof，后端权限不改。

验证：社区/路由相关6文件47项PASS；含原账号和存储专项、新realm双红转绿、跨workspace user-global、legacy隔离、未知proof不读journal、fullproof变更的旧client before/after、迟ACK原durable ID/body、并存queue/CAS与初始保存后记录消失仍0HTTP；原404后proof变化的显式retry也退回unknown保同ID，不保留可重试假象。完整tsc与标准静态构建2729模块PASS（保原chunk警告）。`e2e/community-realm.config.ts` 同跑原7App和新9App，实际普通App全壳静态GET/本机HTTP夹具16项PASS、0skip/retry/flaky；1280/390/320原账号、late A、登录503及QuotaExceededError仍核，新unknown/503重读、跨authority/dataEpoch不读旧槽、legacy阻写保输入、access/workspace晚回、匿名曝光0POST/bootstrap与取消overlay亦核。两个新realm用例各明确点击保存并仅向本机夹具发1次PUT，原ID不同且旧槽字节不变；其它14项0写，全部unhandled/pageerror/外部导航/弹窗0。刻意401/503网络响应未称console/network error为0。这些是普通App夹具，不是共享业务HTTP、真实发布/模型、PG或产品视觉认可。

可复跑源为 `web/lib/orafo/community/realm.test.ts`、现有client/storage专项、`e2e/community-realm.{config,spec}.ts`及原account.spec（quota匹配改v2）；运行产物留本树 `.local/community-realm/`，原红例、`units-delivery-final.log`、`build-delivery-final.log`与`browser-closed-final.log`及browser报告/HTTP ledger均不入库。复跑：web目录 `node ../node_modules/vitest/vitest.mjs run lib/orafo/community lib/orafo/community-routing.test.ts`，`npm run build -- --outDir ../.local/community-realm/dist`；仓库根 `node node_modules/@playwright/test/cli.js test --config e2e/community-realm.config.ts`，可用 `ORAFO_TEST_BROWSER` 指定本机Chrome。专用preview5199由Playwright起停，未知API仍失败，无API/worker/PG/费用操作；根统一整合与全局登记，未部署共享服务。

精确边界：本批未新增community写入在服务器端原子核对authority/dataEpoch的合同；页面存活时后台热切/恢复且cookie仍有效、浏览器尚未重读bootstrap的未观测时隙，纯前端不能据此承诺跨库原子隔离。此批保证已验证realm下的journal恢复及已观测proof变化的前后闸，不能把前端核验写成服务器原子事务。原API/worker、数据库和unknown重派权限未扩大。

## 任务与分工

| 字段 | 本轮事实 |
| --- | --- |
| 需求与来源 | R-1019-06，承接被改口的 R-1018-22；用户已要求社区、评论、点赞、收藏、关注和推荐真实接入并验收。总交接第18项要求隔离账号核发布/撤回、权限、互动去重、屏蔽、刷新和推荐实际使用。 |
| 现行授权 | 用户“请把所有任务完成 优化到最好 你全权处理”“继续”；根代理分工限社区源码、测试及本页，允许专用 PG 与 HTTP handler，不启动持久 API/worker、用户浏览器或付费调用。 |
| 分支与基线 | `codex/community-chain-20261025`，`0b1b5582`，隔离树 `community-chain/orafo`。日期 2026-10-25，America/Los_Angeles。 |
| 协作 | 根代理统一集成和六账/OpenWolf；本树不编辑集成树、六账或生成合同，不接管原共享工作树。仅本任务按路径暂存提交，由根代理 cherry-pick 后统一推送。 |
| 进度 | 保留“有边界”：本轮真实 PG+HTTP handler 整链完成；独立页面、共享部署、运营效果、推荐内容质量与用户认可未验。首页灵感现场/原灵感广场不改。 |

## 系统关联与实际接入

| 六项检查 | 结果 |
| --- | --- |
| 用处 | 普通作者提交公开副本，平台审核后才可被其他账号浏览和互动；推荐真实使用合格的阅读/互动归因，避免只验静态示例或把空 DTO 当没有内容。 |
| 位置与能力 | 复用 `#community` 与既有社区 API/数据层、迁移089及后续推荐归因表；不复用私有项目审核评论、工作区收藏或本机收藏。 |
| 上游 | 真实注册账号与浏览器会话、公开资料、固定作品版本、审核决定、公开分发授权和独立展示文件；私有原件预览/准备不等于公开授权。 |
| 下游 | 公开 DTO、公开评论及媒体端点、个人收藏/关注、冻结推荐会话和原动作回执；DTO逐字段输出，不把工程快照/提示词/存储键或审核理由带入公开流。 |
| 接入 | 原 `/api/v1/community` 注册/登录鉴权、CSRF、浏览器写入限制、审核权限、状态CAS/稳定clientMutationId和原GET回执保持。屏蔽与撤回由详情、列表、评论、媒体及旧推荐游标重新核可见性。 |
| 验收 | 四独立账号从普通提交→审核→公开→阅读/互动→重新登录回读→第三方推荐消费→屏蔽/撤回；另验公开 PNG 和旧游标撤回、跨工作室私有原件隔离和未授权分发拒绝。 |

## 实质修复

原社区数据层有13处把 PostgreSQL JSON 原始 `[]byte` 传入 `domain.DecodeRow`。该通用函数先 marshal，字节被变成 base64 字符串，随后作为对象解码失败而静默得到空对象。真实结果是公开正文/作者为空、批准图片404、原动作回执字段丢失，以及偏好/评论更新/源权限投影错误。首轮新增 HTTP 反例实际失败；原4个推荐 PG 专项直接构造公开行并读取统计，不覆盖完整发布/DTO/媒体链，因此不能据其通过称完整社区已验。

仅社区局部读取统一为 raw JSON decoder，不修改全局 domain 解码行为。decoder 使用 `UseNumber`，避免修空对象后仍经 float64 把大版本原回执 `9007199254740993` 改为 `9007199254740992`；私有原件的大小另用 typed int64 解码，来源身份不经过浮点转换。公开输出仍走原白名单 DTO；没有放宽审核、授权、费用或采用权限，没有新增迁移或 API 合同。

## 本轮验证

证据仅保存在本机 `.local/community-chain/`，不入 Git。使用实际 `Server.ServeHTTP`/httptest 请求，不开启监听；所有账号和媒体在专用测试 schema，普通动作经真实注册/登录及中间件。无模型/Runtime/worker 真实调用。

| 验证 | 实际覆盖 |
| --- | --- |
| `TestCommunityHTTPPGPublishingRecommendationAccountChain` | 四账号和不同工作室；匿名/缺CSRF拒绝、未知私有字段拒绝、草稿和他人管理隔离、普通提交仅reviewing、非审核员拒绝、审核后固定正文/作者可读；点赞/收藏/关注同ID重放、不同ID同最终状态不多计数、陈旧CAS拒绝、原GET回执与外人404；公开评论去重及本人更正/他人拒绝；重建HTTP handler并重新登录后回读。 |
| 同一账号链的真实推荐消费 | 合格曝光与阅读等待实际时间，重复事件不多计，别的账号不能借用token；第三方推荐会话保存的候选实际含1曝光/1阅读/1点赞/1收藏和有效分值。该证据证明现有推荐消费原信号，不证明内容质量或权重已校准。 |
| 同一账号链的屏蔽/撤回 | 双向资料/作品/评论404，feed排除，收藏只留不可用占位且不带原正文；解除屏蔽不偷偷恢复关注；撤回后公开详情、评论与新feed不可读，原动作只回原receipt不新增；最终原互动表各一行、Runtime/provider_usage为0。 |
| `TestCommunityHTTPPGMediaAndFrozenFeedRecheckWithdrawal` | 真实PNG上传及同动作重放同mediaID、完整DTO、他人私有预览404；不同作者保证旧游标第二页撤回前实际能返回作品，撤回后同一游标为空；屏蔽账号媒体404、匿名公开媒体原先200，撤回后原URL404。 |
| `TestCommunityHTTPPGPrivateSourcePreparationDoesNotGrantPublicDistribution` | 真私有项目与真实原件上传；另一工作室准备原件时404且源列表为空，已准备展示副本的私有预览仍按账号隔离；原件尚无公开分发使用条件时提交403，匿名详情/媒体均404。 |
| 数字与原回执 | 原JSON大小/代次/记录版本分别保留超2^53和int64上界整数；真实PG将资料版本推进至大版本，后续再修改后同动作重放和原GET仍保持精确原版本与mutationId。补例在旧读法下均实际失败。 |
| 复用回归 | 原4个 `TestCommunityRecommendationPG*` 覆盖同scene质量队列、固定内容、真实后续编辑才计复用、偏好重置和跨scene唯一归因；`internal/community` 原19个策略例覆盖质量/兴趣/多样性/曝光与归因边界。 |

最终命令：`go test -work -json -p 1 -parallel 1 -count 1 ./internal/httpapi ./internal/data -run TestCommunity`，3个HTTP+6个数据顶层例全部通过、exit 0；策略包 `go test -work -json -p 1 -count 1 ./internal/community` 的19个原策略例全部通过、exit 0。合计28顶层例、无skip/fail。精确回执为 `final-exact.jsonl`、`final-exact.stderr` 和 `final-policy.jsonl`，不能把旧失败/中断批次改记成功。最终专用库测试schema查询为0。

保留历史失败：`first.jsonl` 是空DTO/媒体404反例；`r2` 有移除旧import后的未使用import编译失败，已修；`r3` 过宽正则误匹配 SupportFeedback 后中断，不算整组通过；私有素材的陌生人状态原误期望403，实际404是在隐藏存在性，已改断言而未放宽服务；`http-complete.jsonl` 两例通过但首例迁移001出现共享PG `53200 out of shared memory`，该环境失败保留。之后另起独占 `orafo-community-chain-pg`、127.0.0.1:55441、`max_locks_per_transaction=512` 运行，未改原或共享PG配置。`numbers-before.jsonl` 保留大整数确切改变的反例。

## 交付与剩余边界

本任务提交SHA随消息提供，不自指写入本提交。测试源只在本树；本轮未独立推送，由根代理集成。独占测试PG在核对完整容器ID后已停止，原/共享PG未改。根代理需按真实结果同步 R-1019-06 与总交接第18项；完整HTTP handler链不冒充真实浏览器页面、部署、运营质量或用户验收。无需新增收费，权重内容质量和商业运营继续独立验收。

## 根集成追加：精确推荐版本

根将69b00f2a正常合入03c6561e。复审又在实际PG复现社区feed将9007199254740993的偏好版本和曝光作品版本变成9007199254740992；根因两处经domain.Number(float64)中转。现从SQL构造的int64直接写原快照和曝光，类型不精确则拒绝，不修改通用domain helper。新PG反例同时核原版本、偏好改变使旧cursor失效、恢复确切原版本可继续原cursor。根最终data/httpapi十顶层PASS、0skip/fail、exit0；原失败日志community-revisions-before.log保留，最终community-root-final.jsonl在本机.local，非共享部署或浏览器证据。

## 2026-10-25 公共路由的当前账号绑定

根在已交付54a52319后继续实查公共CommunityEntry。普通工作台的AuthGate绑定并未自动覆盖该独立公共入口：CommunityEntry原先只在挂载时读会话，未订阅跨标签账号通知；community客户端原先仅设CSRF，不封原session generation/预期本人header。新4个实际客户端红例全部失败，见`.local/community-account-red.log`：A读取迟回、同用户换工作室后旧client、suspended期间新读写、匿名private me读取。它们为本机真实client/受控HTTP红例，不冒称已发生生产泄漏。

已对默认community HTTP启当前session guard并封原identity/generation，在请求前后重核；本人请求发送预期actor/workspace，旧client不能按新账号代发。匿名公开GET可用（原此处匿名事件说法已在本页最新段更正：真实后端从未放开匿名POST），本人me与修改不由匿名client放行。CommunityEntry直接订阅session与external notice，待核先卸旧私有树，fresh当前账号后重新挂载；迟到A响应不能进入B，A→B→A保持各次真实本人回读。读取失败保持待核/显式重新读取，不把503当退出或继续展示旧本人资料。没有自动登录开发账号、自动重放写入或改后端社区的user-global资料/回执归属。

19项community相关单元通过；整仓类型及当前App静态构建通过。`e2e/community-account.spec.ts`实际普通App共6项、0skip/retry/flaky、actual exit0（约6秒）：1280/390/320本人资料/预期身份headers/无横溢，A私有GET悬挂→外部账号通知→B会话刻意延迟时旧私有DOM消失→B回读→A迟回不覆盖→返回A回读；匿名公开阅读/本人页登录门；503待核后明确重读恢复。未知API/业务写入均abort，实际writes/unhandled/pageerror=0；匿名401与受控503为刻意响应，未称浏览器网络错误数为0。报告`.local/community-account/r3/results.json` SHA256 `6fa490b7ff6511f7514179b295e63cbfb76022ad2d7e6c21f576f11c17e19625`，trace/HTTP ledger在同目录。

首UI轮4失败/1通过也保留：3例用了不匹配的getByLabel简介精确DOM标签，实际读屏树名称仍正确，已用真实textbox角色名；1例猜错空态文字，改等待真正feed GET与旧表单退出。没有为此修改产品数据或放宽超时，原`.local/community-account/results`及首日志保留。一次旧client单元的HTTP两参数断言因显式undefined第三参失败，修调用保持原形后才记最终19通过。

此批补当前账号读取闭环，不当真实共享API运营/推荐作品质量/真实发布新回归；原多账号PG/HTTP发布到推荐等证据仍为前节独立原件。community原未决mutation sessionStorage仍按全局user组织，数据realm/epoch恢复未在本小批另作改造或验收，不能用本次账号guard推定其已按R33同口径证明；原ID、明确原回执与人工重试规则保持。根负责最终合包、中央进度、合同及主线交付。

## 2026-10-25 社区写入前原身份落存

根继续补同一恢复链。8个实际红例均失败：存储不存在/配额不足/回读不一致仍发写、旧原记录损坏仍被新写覆盖、未决原操作在storage失效后仍重试、局部auth_scope_changed被误当已证实拒绝而删除原ID。新准入要求会话存储setItem后逐字回读原操作列表成功，才把新操作交给HTTP；媒体上传也在发送文件前保存原ID/原摘要，原文件字节不变。旧JSON/行损坏、重复ID或重复对象键整批保留不覆盖，未发送时保用户输入并显示确切提示；重试仍须明确原404/原身份/原内容且重新确保原ID可保存。局部账号变化不证明原远端操作未执行，保原unknown ID供原账号查询。后台状态写或确认后清除失败也不重新派发，原发送前记录仍可查询。

最终community相关5文件28单元PASS；原无storage的旧纯fixture改用其声称需要的真实测试storage，另加不可用storage明确0HTTP反例，未削旧原ID/原回执/不重发断言。原4红与8红日志分别`.local/community-account-red.log`/`.local/community-storage-red-complete.log`；最终`.local/community-storage-unit-complete.log`，整仓类型及新App静态构建通过。普通App7项PASS、actual exit0、0skip/retry/flaky/errors、7.122秒，新增真实QuotaExceededError下保存公开资料前0写且人工新名字仍在表单；旧6项账号/匿名/503/三宽一起保。`.local/community-account/storage-final/results.json` SHA256 `b27866a7775c087b1c0a55122b34160d54fc0b26e6c8bc473c52f48ee387a205`。此前r2/r3/初轮失败原件不覆盖。

会话存储的范围保持原浏览器会话，不把它称跨设备、关浏览器后或全realm的durable journal。原community mutation按user-global组织，跨authority/dataEpoch恢复仍单列未验，不能把本次quota准入与账号guard冒称已重构该边界。未共享部署或发新模型、费用、采用。
