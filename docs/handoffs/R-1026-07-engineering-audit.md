# R-1026-07 工程审查、分支治理与修复

本轮源码审查和合并已完成，最终交付按末尾Git回读核对。初始134个引用/59工作树逐项分类，真实遗漏已窄接或正常合并；后续fresh主线fb3c3b0c与6137d4ac也已保双边整合。所有历史引用保留，原共享81份tracked WIP与R12的index/status/MERGE核对保持。本任务原未推临时R04已按正式主线编号校正为R07。

用户原话（本轮2026-10-26）：「审核合并各个分支 完善系统设计 好好管理整个工程代码 找出不合理地方好好优化 排查漏洞 交互设计逻辑 好好修复一遍」。本任务包括审查、必要合并、实际修复、验证与正常GitHub交付；不扩大原费用、采用、unknown重派或共享部署。

## 基线与分工

- fresh GitHub `origin/master=51f20b1e`，独立树 `C:/Users/qianye/.codex/worktrees/engineering-audit-20261026/orafo`，分支 `codex/engineering-audit-20261026`。
- 原共享目录 `master=384f300d`，81份tracked修改，保留原源码、index和数据；R12原合并与其他工作树归原任务。这里不复制旧目录完整文件覆盖最新主线。
- 主代理负责集中登记、系统设计、依赖/集成与最终交付；三个子代理分别负责分支/治理、后端安全、前端交互；源码路径按职责隔离，中央文档由主代理串行更新。
- 新树实际没有 `.codegraph/`，不自动建立索引；原目录的图不当新主线源码。读取按OpenWolf定向，已核最新交接和既有修复。

## 进行中的审计

1. 每个local/remote分支的祖先关系、独有提交、等价实现和工作树WIP；真正缺失的已完成成果再审查合入，已整合成果保历史引用。
2. 后端权限、输入/下载边界与智能体原ID恢复；前端异步、作用域切换、草稿及重复动作；工程同步与自动检查。
3. 实际修复和有意义的回归；编译、文档投影、数据留家和明确路径提交；交付后远端SHA回读。

覆盖范围、发现、修复、验证、剩余关口与提交回执随本轮节点补入。局部静态审查和回归不能证明全系统无漏洞；共享运行、第二实体电脑及商业/视觉品质单独验收。

## 第一批已完成修复

| 缺陷 | 修复和证据 | 边界 |
| --- | --- | --- |
| 同名tag/branch改变同步状态判断 | 完整refs比较、for-each-ref取精确上游，真实Git17项回归通过；保修前反例 | 检查不自动合并、清理或改配置 |
| 出站地址策略漂移 | 共用netpolicy，媒体/网页/知识/Council一致排除保留/转换/映射网段；五包140顶层251子例通过 | 13原条件skip列明；原TUN opt-in范围不扩大，未宣称漏洞已被利用 |
| 锁文件依赖公告 | Vite8.3.5、Zod4.6.7，修六处schema兼容；更新PostCSS/nanoid/source-map-js/fast-uri并约束旧可选peer | npm audit从6项命中到0；公告扫描不证明应用全系统无漏洞 |
| 只有文档CI | 新增Linux/Windows源码检查与后端构建/网络回归workflow | 本地4373Web/3原skip、Studio、typecheck、Vite构建通过；远端CI执行另核 |

依赖修复依据：[Vite官方Windows路径公告](https://github.com/vitejs/vite/security/advisories/GHSA-fx2h-pf6j-xcff)、[PostCSS官方公告](https://github.com/postcss/postcss/security/advisories/GHSA-fxqj-rqcc-2cmp)、[Zod实际修复](https://github.com/colinhacks/zod/commit/a0ebf97)。使用Zod4正式入口，不能退回未修的v3兼容实现。公告以本轮实时audit为准。

首轮调查时CLI/MCP、G5原结果溯源、专业知识/记忆三条尚待整合，现均已有主线交付与后续固定证据，不能继续列成当前缺失。旧professional实现仍不得覆盖R02原问题/完整复验语义；后到迁移/依赖/投递与会话修复按最新交接和实际提交分开核。系统设计见[工程质量规则](../design/2026-10-26-engineering-quality.md)。

## 历史分支补查

逐hunk复查发现，不能只依赖patch等价判断：旧UUID分支的安全随机数兼容入口确实未进入主线，现按原a17487ac三文件窄接，6项原回归通过；HTTP内网缺randomUUID时复用getRandomValues，保UUIDv4版本/variant和无安全随机源拒绝，未使用Math.random。

旧7c84648e的全工程缓存架构9文件及固定交接也确实缺失，现恢复并加10-26现况说明，8条原设计操作按既有R16登记；20适配器/6政策/9无环阶段/30明确NOT-RUN结构校验通过，不升级成30场景运行通过。当前服务器草稿、搜索、持久表单与trace的后续能力不受旧基线降级。原94费用的较新人工核账回执将按来源补齐，不因此触发新客服消息或账本写入。

本机验证环境错误单列保留：PowerShell原生管道编码曾破坏本机脚本文字，改用UTF-8文件执行；初次features登记ID不合既有格式已改D-ENG-001；依赖重装遇被测试加载的native模块锁，停止本轮测试后完成；原全npm test因新增文档后投影未重生而拒绝，先重生再复验，不当产品反例。

## 交互修复收口

网页与工作区任务面板的显式/背景读取均固定原Run和请求代次，旧成功、旧失败及卸载后的响应不再污染新任务。原Python任务撤回只拒绝该原Run；暂未成功的状态不再永久加入拒绝集。保原命令journal、权限、费用和采用语义，无自动重派。

最终同一真实React组件静态构建的12条Playwright回归通过（10.6秒），包含三宽保稿、身份隔离、旧网页成功/失败、旧工作区撤回/running和卸载后旧显式失败；API均本轮隔离fixture，零真实业务写入。另133定向单元和整仓类型通过。最初fixture envelope、共享React缓存和冷Vite发现超时均保留为环境失败；最终测试服务器限定入口、独立构建产物后才报告ready，没有抬超时或放开重复提交来掩盖问题。

G5原结果溯源已正常合入2c3d9965（其审查merge35ff9a6c）：23真实PG/HTTP、65Web、2条真实App+隔离PG/API与整仓构建通过；合后已按实际Go注册重生805操作/737路径/2150schema，未注册与supplement均0。最终专业/页面合后回归另记。

## 最终结果与工程管理

- CLI/MCP正常合b8f7cdd5，G5正常合2c3d9965，专业知识/记忆与R02审核返工正常合5875749a；旧UUID三文件窄接c0658986，缓存9文件/8操作及原94人工核账回执同批恢复。
- 最新UI已随6137d4ac保入；独立UI审查5e396cb7再正常合708c78e1，修发布器无引号/重复属性/base三类HTML引用校验绕过，补消息68px锚点与Skill767px头部、固定overlay原字节。源码是校验生成的入口文件，不是任意HTML/JS网络沙箱。
- 网络策略统一四客户端，后续按IANA精确补6个IPv6特殊用途段，12个原放行反例已修；保公网anycast/AMT/AS112与原TUN边界。[IANA注册](https://www.iana.org/assignments/iana-ipv6-special-registry/)与RFC7343/9637/9602/9780按原证据复核，ORCHIDv2的Globally Reachable标志并未被误写为False。
- 新增源码CI覆盖Linux/Windows的锁文件安装、类型、全Node/CLI/Web、30项发布/live-source脚本、构建和高危依赖公告；后端全包构建、领域/网络回归与实际Chi路由/catalog完整性独立执行。远端实际执行情况另核，不复用旧文档CI当源码CI成功。
- 系统规则见[工程质量设计](../design/2026-10-26-engineering-quality.md)，全部初始引用与逐组依据见[分支处理清单](2026-10-26-branch-review.md)。新到的G5/UI远端集成引用已沿fresh master保入，不让初始快照阻止后来已完成成果。

## 最终验证

| 验证 | 本轮实测结果 | 保留的边界 |
| --- | --- | --- |
| 合后完整npm test | 最终合包127 Node、368 CLI、4477 Web通过，Studio通过；首批246 CLI留历史 | CLI4/Web3原条件skip分别保留 |
| 发布和live-source | 30/30通过；独立复审再核7条checker反例/正控 | 仅临时dist/mock API，无共享publish/apply |
| 类型/生产构建 | 最终npm run build含整仓类型与Vite通过 | 既有chunk体积与无效dynamic import提示保留，不称性能验收 |
| 后端 | 全包build通过；最后领域+网络六包1150PASS/0FAIL | 13原外部条件skip；Go构建与后续仅两网段源修改的联验分时点保留 |
| 专业与G5隔离整链 | 专业194、额外原返工读取1、撤回墓碑17、G5真实PG/HTTP23及2条真实App通过 | 新PG分别专用55883/55884，已停止且保卷，非共享主库/商业模型 |
| 交互 | 12条执行面板真实React浏览器、133定向单元通过；最终合包7项App UI通过40.5秒，1004源/201产物前后摘要同 | 隔离fixture，不当共享账户写入、真实支付或用户视觉认可；5396已关闭 |
| 合同/依赖 | 805操作/737路径/2150schema、0supplement/未注册；独立包外安装通过；npm audit报告0项 | 公告扫描只针对当前锁文件，不是全系统无漏洞证明 |
| 文档与原现场 | 121模块/116需求/840操作/369关系、帮助14篇、data-home及diff检查通过；原HEAD/index/status/MERGE与81文件字节复核一致 | R12以index/status/MERGE核对，不冒称本轮对全部运行数据做了字节快照 |

普通源码开发、审查和主线交付范围已处理。本轮没有共享部署、真实收费调用或正文/媒体采用；共享运行、第二实体电脑接收、原unknown供应商回执、商业/视觉品质仍按各原任务关口，不能因本轮审查被自动放开。

Git交付SHA及远端CI回执采用后续实际回读补记，不为了把提交号写进自身而改写历史。

最后新增恢复分支dcb50eb1已逐亲/逐blob审查：无应再合业务，保当前R02/任务计划/Zod4；只补原任务时点恢复回执与4条bug记录，明确不当本轮DB或实时主站证据。该新引用不改变初始134的冻结盘点计数。

## 首次主线交付与远端路径修复

47575b47ffd24f0a0278afd63a7991d8224e705e已普通atomic推GitHub master及工程分支，两ref精确回读；原shared/R12保护再次通过。文档CI40309468036成功，新增源码CI40309468010的Backend与Ubuntu成功，Windows失败两项：同一真实目录的RUNNER~1短名和runneradmin长名被不同realpath实现比较成不同仓库。

本轮保留原隔离根检查，只将check-product-sources两处与sync测试期望改用realpathSync.native。32个既有测试在正常路径全过，再以真实8.3短名作为TMP/TEMP复跑同32项0fail/0skip；根目录仍通过、真实web子目录仍拒绝。旧Windows失败不改写为成功，最终合包后新精确CI另核。

同次最后fetch的CLI分支又前进7cce739e，含590731fd/356e0850的真实持久意图、媒体/文件交付与有界事件流，不当仅文档回执略过；独立新树从47575正常接续审查，最终合入与验证按下一段实际回执记录，原已交付基线保留。

## 晚到CLI真实业务追加收口

7daf7f8d为从已交付47575正常合7cce的独立审查，随后本工程树正常保留合入。新增私有intent-store/intent-workflows、media-workflows、delivery-workflows、event-workflows和统一registry；MCP/SDK同源分派，原持久marker先于POST、unknown查原Run且不换ID重派，媒体仍沿原报价/明确准入，分块上传/下载校验SHA与原导出，SSE有字节/条数/时限和取消水位。SDK原布尔元数据保持精确兼容。

独立只读复审未发现新确定缺陷；Go只改上传brand-svg与SSE游标/header等既有路由合同和两测试，不新增执行服务。最终冻结60输入后完整CLI372项中368PASS/4原skip、整仓类型、Go全包build、3纯合同、22文件仓库外离线包、805真实目录与进度检查通过。首轮错误并行目录重生导致5失败原样保留，最终同套冻结复验通过，未改断言。无数据库、服务、生成/收费或共享部署操作。root合包最终npm与新精确CI另记，不用首批47575的失败Windows回执冒充新版本成功。

root最终正常合包后已再跑完整npm：127 Node/368 CLI/4477 Web全部通过，4CLI/3Web原条件skip保持，Studio通过；类型+生产构建、805/737/2150实际目录、22文件仓库外安装与npm audit0再次通过。此次仅CLI/Go合同和Windows路径检查变化，既有7UI/12执行交互的未变输入不重复冒充新案例；原证据与未验关口继续分列。

## 新Windows私有意图文件权限修复

a5ef7e1d已atomic推master/工程分支并精确回读。该提交Features40311807713、Source40311807696的Backend和Ubuntu均成功；Windows的127项Node已全过，证实原8.3修复，但晚到CLI有346PASS/22FAIL/4SKIP，集中于intent_permissions。原子JSON/锁/回收声明仅open0600，Windows不按该模式设置私有ACL，管理员token还可能令新文件owner为Administrators；严格读取拒绝它，不能以放宽owner白名单解决。

本轮仅在新文件写入前统一保护currentUser owner与独立DACL，并在保护前后复核同handle/path、单链接及仍为空文件。旧owner/无链接/unknown和FD清理保持；受控dead-owned-lock夹具复制已核私有record的OS ACL，不让夹具自己成为foreign owner。OS原生读回证明旧新文件DACL未protected的实际红例1FAIL，修后同例1PASS；专项26/26、默认并发完整CLI372中368PASS/4原skip，60输入零漂移。本机token非admin，未冒称本机复现管理员默认owner；最终管理员环境以新精确CI为准，旧失败完整保留。未动数据库、共享服务、费用或原运行数据。

## Windows管理员CI剩余夹具修复

ab3a961e1f31b43c6a92f61a70a4501d34579341已普通atomic推master/工程分支并精确回读。Features40314443465成功，Source40314443230的Backend与Ubuntu成功；Windows121543390026为366PASS/2FAIL/4原SKIP，原22项中的20项已过，剩余两项均为受控dead-owned-lock正向夹具，不能把该结果写成全平台通过。

实际独立文件探针证明，直接把GetAccessControl返回的未修改FileSecurity传给SetAccessControl，不会写回owner/DACL；DACL protected从false仍为false。现仅修测试夹具：向新FileSecurity显式导入Access|Owner二进制段，再写目标；写锁payload与READY前重新从OS验证current-user owner、protected且非空DACL和无外来Allow权限。该探针修后protected为true、owner匹配；原两例精确复验2PASS/0FAIL/0SKIP，16.8秒。产品源码相对ab3零差异，严格owner/链接/unknown恢复规则不变，未增加skip、放宽断言或抬超时。新的精确提交和完整管理员CI另按实际回读核对，旧失败记录保留。

## 用户「继续」：第二轮深入修复

用户本轮原话：「继续」。沿R-1026-07同一目标继续，不另立编号。fresh GitHub主线仍为2b18ba789cf671121b59a041fd09ed12c344de01；该基线Source40317997662的后端、Linux、Windows及Features40317997595已实际成功，原Windows取消与前几轮失败保留。当前仍在原独立工程树工作，原shared/R12保护再次全过，无新远端tip或待接真实业务。

本轮按实际使用链深入上传、原件下载、站内编辑和CLI恢复：已复现文本上传暂停后仍创建卡/上传及checking回调暂停后仍complete的三处窗口，CLI等待参数超过Node计时器范围会退化成约1ms轮询，私有原件缓存可令同浏览器切账号/撤权后绕过下一次网络鉴权；消息未提交编辑在SPA切页后丢失的普通App红例正在核。旧版直接上传是否绕配额正以新专用PG/HTTP实证，不用静态推测当最终结论。

修复复用原上传/恢复协议、配额权威和本地草稿存储。原件/草稿不新造权威；已发写入与unknown仍按原ID核对，暂停不删除原卡或已确认分片，不自动重派、发布、采用或扩费用。仅专用loopback PG/HTTP/browser夹具，原共享服务和真实业务数据保持。各修复的红绿、范围与最终合包验证随后补入本节，当前不提前写全部通过或交付。

### 第二轮已完成的源码与专项

| 范围 | 真实反例与修复 | 最终专项与边界 |
| --- | --- | --- |
| 上传暂停 | snapshot/原reference命令晚回后及checking回调暂停时仍有后续写入；三处写前复核AbortSignal | 修前3红；上传/存储/目录39项通过。保原卡、原upload与已确认parts，显式恢复不重传，不自动删除/complete |
| CLI等待 | 超过2147483647ms的有效整数退化成约1ms，7ms内原Run3GET；recover先做身份读再发现非法参数 | 共享timer上限并在首次请求前拒绝；修前2红，两个直接专项文件62PASS/0SKIP，正常最大值与原ID保持 |
| 私有原件缓存 | 真实A先取80B原件，换B/撤A权限后默认GET仍缓存200，强制联网分别404/401 | 所有最终状态no-store/nosniff，200/206/304/416与错误均覆盖；真实新context换号/撤权默认GET现404/401、server hits增加，SHA/Range保持。新头不追溯抹旧下载/缓存 |
| 旧上传配额 | 80B已用/80B额度时旧普通入口再传81B仍201，资产1→2、占用80→161；mask同缺口 | HTTP专用bridge复用原命令回执和finish，workspace→project→CAS锁序；先配额/全部SQL再正式发布与重hash。并发、满额同op重放、SQL/S3失败回滚、mask和原resumable预留均有实PG例；不新造journal/迁移或扩provider准入 |
| 消息编辑 | 新建/原版本编辑在SPA切页后无草稿；首版补丁又错误用update临时clientId匹配清稿 | 复用原LocalEditorDraftStore与按服务/namespace缓存的RAM，保初始基线/原rev/clientId，pending优先、owner失权同步隐藏、旧回复不清新稿/不续publish。修前2条普通App红；最后14App/0SKIP/0retry、13.687s，889前端输入0漂移；直接51专项与类型通过 |

后端最终针对性结果是跨明确日志的26顶层+13子例=39PASS/0FAIL/0SKIP，并非单次全后端。包括新配额/缓存14项、final-SQL发布故障及原archive/reuse3项、邻近原上传/原件/暂存与两条WAV。原两WAV因子进程缺ffprobe曾失败，仅给该子进程加已安装9.0.2路径后同两条PASS；无降断言、改媒体协议或扩大跳过。后端全包build已通过，11份owned源码最终hash一致。

消息第一轮App11PASS/2FAIL止于手机夹具试点本来就隐藏的刷新按钮，未进入保稿断言；改为初始manage GET种入原记录，保原timeout/断言/布局。SSR旧useState序号种子亦只适配真实initializer frame，原Markdown/4000字安全断言不改。pending清稿修复另有helper和冻结首版App实际红，最后第14条同原update核对通过；这些构造失败与产品红分别留证。

新增CI精确9顶层用独占PG18.6，仅该步启用测试数据库、去掉S3环境，覆盖两个纯暂存/取消与七个PG配额/缓存/回滚；原六包不全开PG。最终合包、主线新个人菜单6a599的正常接续及准确新CI仍待后续实际回读，不拿2b18旧绿当这些新源码通过。

全部媒体验收只用独占PG55885/API8898、随机schema与受控S3拒绝。API已exit0；PG最初10秒stop实际137/OOM=false保原记录，随后同ID/原卷单次恢复ready，确认无其他client后60秒正常stop，最终exit0/OOM=false、两端口无监听。独立卷和红绿证据保留，原shared/R12与共享服务不动。

用户随后明确「好好优化用户管理模块 并提交到主分支」，作为当前继续工作的模块重点；前述已修源码先按明确路径检查点保留，再正常接续fresh主线和用户管理开发，最终共同验证和主线交付，不丢弃已授权成果或冒称当前已经推送。

## 2026-10-27 用户管理合包时的启动迁移核验

R08两修源7573379ab7c70a73377d0ae13c42134492ea7cc4已检查点，正常保后到954的显式迁移启动拆分为6196ffe2749cfedbe11c0dcdca4ecd0857c5e0ca；未推中间检查点或改共享运行。审阅新只读head门发现确定缺口：账本最高140正确但少139实际purpose约束仍放行；同号alpha已执行而beta物理表缺失也放行。owned PG两真红，非仅猜账本可能损坏。

窄修在一次read-only/repeatable-read事务读完整ledger，逐当前完整文件/BOM-CRLF规范checksum复用原decideMigration，只允许migrationSkip。固定knownMigrationAliases只按实际发布hash证明legacy-only，不按数字猜139/140别名；好canonical不能掩盖坏/null legacy，缺checksum/列、未知项、缺完整文件均拒绝并要求操作者明确核历史/迁移。检查不调用会写库的Migrate/ensureLedger/reconcile，不补账、不执行DDL；显式PrepareSchema(true)保原授权行为，AUTO_MIGRATE默认false。这里证明账本与对应SQL，不声称检查任意外部手工破坏的全部物理对象。

pure6顶层/10子9.161s、真实PG1顶层/10子31.561s与Go1.26.10全build17.096s通过、0skip。物理139洞/同号漏文件修复后拒绝且前后ledger全文/hash不变；正常/精确alias只读过，坏hash/null/未知/无checksum列拒，显式迁移可修两种洞后只读过。R08原两后端源及前端冻结值无漂移。原PG仅public/0其他连接/0advisory锁，60秒正常stop/exit0保卷；未共享部署/真实迁移。

CI保所有已有分段PG名单，并追加Ensure PG和邀请expiry，现33必跑顶层、任何缺项/skip失败；5个既有startup纯例和新Verify纯证明已接migration检查。独立逐hunk/哈希与红绿复核无阻断，最末GitHub master/准确CI仍由root实际回读。后到789仅订阅订单卡片保留合入，不用本节Go/PG证据冒其页面验收。

本轮最终保789的合包：R08 App17/35.8秒与局部账单3三宽/13.2秒、4629Web/3旧skip+Studio/type/2835build已过；后到954脚本/release49检查过。runtime/API共享服务与真实迁移未切换。最终源码c5e及R08源757的GitHub交付、准确33必跑PG/双平台CI以本轮回读为准，写此段时未推送，不冒终态。

### 本轮真实Git交付

2026-10-27，普通atomic推GitHub master与codex/user-management-followup-20261027，两个ls-remote均精确回读71460578fb7bce46ff022628b0d04a6aefe47099。R08源757、迁移证明源c5e及后到789均为此D祖先；无force/无Gitee推送/无原shared或R12写入。随后的文档回执沿Git历史保存，不让文件自引未来自身SHA。写此回执时最后Source/Feature CI尚未完成，最终结果必须按最后回执提交逐job/逐step实查；33必跑PG与Linux生产App须success，不借各轮历史通过冒新终态。共享部署、另一机ACK/视觉与R19queued边界保持。

## 2026-10-27 新公告阻断与依赖修复

已发布回执E=eaf3af1ef6e5dfd8586bd7a5e13d7c8e7349eeab的Source40626100386真实失败，backend122611623537在govulncheck报告GO-2026-6860/CVE-2026-78661：council/external.go:390的html.Parse可达x/net0.60文本节点二次拼接复杂度。全Go编译/新startup纯例/目录已过，但Cookie、领域网络、PG33和contact delivery均skipped，不能据旧本地绿当E整链已过。Features40626100545与本次plan watch40626100660成功；这些状态与Source失败分别保留。

官方Go漏洞DB记录2026-10-27T21:16:18Z发布，fixed0.62.0（https://vuln.go.dev/ID/GO-2026-6860.json）；官方net0.62.mod要求Go1.26.0与crypto0.58/sys0.49/text0.43，text0.43再要求sync0.24。只改go.mod/go.sum这五项必要版本，Go仍1.26.10，未以-u扩大升级、未跳过或降级漏洞门。新Parse API形状不变；原R08/迁移六源无漂移，不改API/SQL/前端或配置。

本地govulncheck@v1.9.0 -show verbose ./... exit0：43根包/47模块，0可达、0已导入包漏洞；未导入的OpenPGP模块GO-2026-5932公告仍在，未称全模块零公告。全Go build25.974秒、网络策略/网页/实际council HTML路径15top97sub及上游bcrypt/blowfish既有16top全过、0skip；0.57旧静态hash在0.58正确密码通过/错误密码拒绝，两版bcrypt/blowfish目录逐字无差异。未新启PG，先前PG证据仍标各自冻结源，最终新提交必须真实完成PG33及所有后续step，不能重跑旧失败冒新修复。

旧C4源c91f0523也固定x/net0.60并含同一Parse390/467，旧通过只属公告前时点。私有候选/现运行二进制本轮未重采，不冒其已升级；若仍使用该旧候选，必须由原唯一维护窗口重新准备0.62候选/核实际buildinfo和新manifest，不沿旧安全通过标签直接签收。原manifest/数据/unknown保持，不由本源码补丁自动部署。

### F失败回执与PG分段

F=eec2d815 的Source40627293989终态失败：Windows成功，Ubuntu生产App16/17（保存后重开窗口不可见），后端33项中32项完成，httpapi包180.053秒整体超时，最后expiry顶层未完成、contact delivery未跑。Features40627294005与最新watch40627294142成功；govuln、Cookie、领域/网络和新Ensure PG确实在F通过。失败日志、Go JSON和分项回执保留，不能称F整链通过。

PG到期专项在原httpapi包第149.619秒才开始，new_account_expires已过，existing子例第14秒被包预算终止；没有单独测试断言fail。CI将此真实截止专项独立调用，两个调用仍各保3分钟包上限，原其余32项和该项拼接同一JSON，原33必跑/任何skip失败的检查保持。没有缩短真实截止等待、加重试、放宽断言或增加原超时。Linux浏览器失败时上传合成夹具截图/trace回执7天，便于保留远程失败现场。

此次调整只改验证编排，未改Go邀请截止测试/业务源/依赖，也未重启原PG或共享服务。窗口生命周期源与受控红绿见R08固定交接。最后新head的33项和后续contact delivery须真实完成，不能合并各轮旧结果冒充。

窗口正式回归固定F为4失败/2正控通过，新源6/6（root独立24秒）；生产App19项Chromium/Edge均通过，npm171/385CLI/4629Web及type/build再次过。提交前8517f8f0仅文档后到正常保留，Go源/依赖未再变；准确33 PG/后续contact delivery与双平台新CI仍待实查。

2026-10-28合后回执：生命周期窄修与正式6例源9c49f2276859226ee080689cc0833f0138a963c6，正常保origin/master的8517f8f005f37499371b4eb4683bbc03fade9cc1仅文档回执。memory追加记录两边均保，plan仅顶层updatedAt冲突取当前时刻，R05任务字段与R08任务独立保留；四份投影按合后原需求/模块/源码重新生成，不任选旧生成物。两后端业务、迁移证明与依赖源均无变化，前端两冻结源与正式五文件hash无漂移，故不借此合文档声称重跑产品或Go；精确新master/任务分支和CI仍在最后交付时实查。

2026-10-28，H=0061beae已正常双ref交付；进度CI40648139699成功，watch40648139628因新并行部署文档分支5f94744d未审而失败，未冒全绿。审阅确认5f94744d仅R02协调/边界与排程文档，无产品/Go/SQL/e2e变化，现正常整合其最新进行中记录，保CLI唯一共享维护权和用户原授权来源；本R08集成未启停共享服务、迁移或调用模型。R02与R05/R1028记录按各自现行行同时保留，生成投影重生；产品13源/正式测试hash保持。最后新提交的源码、进度与watch必须完整实查终态。

2026-10-28，I=3eb1a759已正常推master/任务分支并精确双ref回读。Source40648625550的backend122683630091真实通过PG33顶层/61含子项/0skip和漏洞门，但contact delivery随后TestSMTPContextCancellationInterruptsConnection失败；Linux122683629871整组成功，生产App19与正式生命周期6实过。Windows在发现后端失败时仍在全量回归，按最终官方状态另记，不冒整条Source绿。

真实机制：SMTP socket deadline可先到，而context取消计时器回调尚未调度，旧Send只看ctx.Err，仍会进入发送transport。两确定性email/phone反例保Err为nil而Deadline已过去，旧源都触transport一次；修复源4ff20972f557ab1f401ba4e2a028fcfecaf492ea在入口及派发前兼核实际deadline，过期一律在发出前拒绝，不改已提交DATA后的unknown/accepted分类、TLS/目的/单次发送或默认关闭规则。原取消测试逐字保持，没有加sleep/重试或放宽超时。

全联系投递包10顶层/48子例、0fail/skip，旧取消与新截止各100次共200顶层/200子例10.617秒均过，Go1.26.10全build成功。测试仅自有loopback/合成配置，不使用真实验证码通道或共享数据。最终新源码/准确CI仍须完整实跑；此前33 PG和Linux通过分别保为I时点证据。

R02准备中的eec候选尚不含此发送截止窄修，本轮没有操作其候选或共享服务，是否纳入统一窗口由原唯一维护人按实际冻结版本复核。

## 2026-10-30 密码入口可信来源与共享节流

沿R-1026-07进度前进。密码登录、注册、首次设置与接受邀请在bcrypt前共用数据库持久预算：每来源40次、全局400次/15分钟；这是代理选择的实施默认值，原用户名8次/15分钟不变，成功不清网络预算。复用迁移140已有auth_contact_limits和显式ORAFO_AUTH_TRUSTED_PROXY_CIDRS，未新增迁移；不配代理时只信传输peer，未知源共用保守桶，IPv6按/64聚合、地址hash入桶。

额外实证修复：原零cooldown桶在跨pool排锁时把早取now当冷却，48并发只允许10；仅让正cooldown检查last_hit，修后精确40/48，原联系人60秒冷却保持。重复X-Forwarded-For字段先合并后从右侧穿可信链，不能按首字段接受客户端伪造。guard错误拒绝，不因数据库故障跳过。

自有PG localhost55468，默认max_connections64，随机schema隔离；41顶层/85含子通过、0失败/跳过，覆盖新增7顶层、原联系人/邀请码短密码/用户名门/改密竞态/会话与认证上传。原件.local/password-network-validation/。远程Temporal TLS/mTLS未由本切片完成，共享主服务本轮无5173/8790监听，未部署或写主库。
