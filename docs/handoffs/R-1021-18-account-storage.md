# R-1021-18 个人中心与工作室存储实施交接

## 2026-10-25 总交接源码汇合候选（本节优先）

用户已对未完成总交接明确「请把所有任务完成，优化到最好，你全权处理」。本轮由总任务集成人分工，在独立 `codex/unfinished-late-source-20261024` 工作树，从 GitHub 主线 `086e2413` 接回本任务源码；原共享目录 `384f300d` 与 R12 既有合并保持只读。这里记录源码集成，不把它写成共享服务已更新或用户已认可视觉。

- 主线仅有 `/storage/files` 后端，缺少资产三页、资料、回收、复用及整理界面。本轮补入已验过的专用文件，再逐点接当前主线，未用旧 `page.tsx`、后端 Server、Runtime、会员界面或整个目录覆盖主线。
- `#assets` 为全工作室授权活动工程的资产入口；既有 `#assets/{projectID}` 工程素材库继续可用。`#account`、`#storage` 与 `#asset-management` 真实接回路由，头像使用显示名称，账户页使用现有账本、成员/密钥和订单入口。原帮助跳转的成员对话框及主线 BillingNavigationRequest 保留。
- 110 用户资料、111 可恢复回收、112 跨工程复用三份迁移补回主线原空号；本轮没有对共享数据库运行它们。存储后端及较新的素材所属工程读取 helper 保留主线实现。
- 前端相关 14 文件 213 项测试、完整 TypeScript 及 2654 模块 Vite 构建通过。后端采用本轮专用数据库 `orafo_late_source` 的真实 PostgreSQL/HTTP 与原 Runtime 测试，最终结果见同批 R22 交接和本机 `.local/late-source-integration/backend-final.jsonl`。
- 逐路径归属和规范化源码摘要见 [汇合清单](R-1021-22-source-integration-manifest.json)。生成 OpenAPI、全局需求登记、最终合入与发布由总任务集成人统一处理；本分工没有起停共享服务、改真实成员权益或产生模型费用。

原主台 51 份、24MiB 与各尺寸证据仍属于下文原时点；本轮未重新走浏览器，没有将旧证据改名作为本轮新验证。有效 viewer/bearer、主台 500MiB/503、用户视觉评阅仍须在实际发布版本上补验，免费档 400 不绕过，原未知任务不换 ID。

2026-10-21，America/Los_Angeles。接[三页研究](../design/2026-10-21-assets-account-storage-study.md)，与[资产页原交接](R-1021-18-assets-page.md)互补。

## 用户授权与现场

用户先要求参考LibTV重写资产、个人中心和存储空间，随后要求保留合并先研究；最新两次明确「开始开发」。据此继续本地实现，既有合并保持，不把开始开发解释成接管合并、共享服务部署、新收费或数据删除授权。

起点HEAD3084228c，MERGE_HEAD仍等于该HEAD，无unmerged条目。此前fetch成功而ff被合并挡住；本轮不重复结束合并。多人共享脏树，以实际文件和最新源码核对，不能用全树状态当本任务成果。

## 文件范围和分工

- 账号子任务：personal-center与新增account-center组件/样式；真实会话、账本、成员/密钥权限和保存后退出复用原合同。
- 存储前端子任务：storage-space组件/样式、容量格式与分页合同及专项。
- 存储后端子任务：新增只读data/httpapi storage_space，授权、同一快照统计、过滤与稳定分页、OpenAPI与专项。
- 主代理：主路由、BillingCenter显式打开请求、资产空间入口、侧栏视图类型、集成验证与需求/交接同步。侧栏既有工作室设置入口保持；资产视觉第二轮不被旧方案的内部侧栏覆盖。

禁止本轮自动删除、清空、跨工程复制、模型执行、候选采用或释放未知费用。分页明细统计为登记原件，不当物理磁盘占用或可安全清理量。

## 开发与验证

开发中，最终结果在本节续记。个人中心/空间页、后端新路由均须独立确认；原资产43专项、旧5173截图与研究文档检查不是本轮新功能验收。

## 待办和交付

核查真实接口/权限/游标及新旧服务边界；类型、构建、容量和分页专项；桌面/390/320与短屏真实控件；保留未验项目。完成后按明确路径审阅，既有合并由原负责人处理后才提交推送，不收走其他任务源码。当前未暂存、未提交、未推送。


## 本轮实施结果与验收

- 已接独立#account与#storage，头像快捷层缩为真实身份、会员/积分/空间与常用入口；原设置、成员密钥和购买确认复用。账户资源读取失败可重试，未知不补零，退出仍先flushAll保存。资产页只增空间直达，不覆盖另一任务的简洁第二稿。
- 新GET /storage/files按工作室成员权限、同一只读快照返回真实登记原件占用/上传预留/生效上限/筛选汇总，含归档，按大小/名称/时间稳定游标分页；不返回路径/SHA，不做删除、回收站或可清理推断。接口/OpenAPI源码已注册，checked-in OpenAPI只增本路由/schema。
- 本人上传列表限定所选活动工程分支，最多200条，明确非全工作室预留。恢复沿原会话与原文件SHA；确认取消必须明确操作，Escape/外点不关闭。POST失败只GET原会话确认终态，不自动重发或新建。已过期会话禁续传。

| 检查 | 结果与边界 |
| --- | --- |
| 完整前端TypeScript | node node_modules/typescript/bin/tsc --noEmit -p web/tsconfig.json 通过 |
| 前端4文件专项 | storage-space、asset-catalog、media-library、account-access共26项通过 |
| Go专项 | TestStorageCursorScopeAndInput / TestStorageFileQueryContract / TestStorageFilesHTTPAuthPagingAndSnapshotTotals共3项，零跳过，官方Go1.26.4+隔离PG18.6/真实HTTP；含三排序翻页、大小相同不重复、工作室/禁用成员隔离、归档、literal %_及预留计量 |
| 最终生产资源构建 | Vite2503模块通过，1m12s；已有chunk大于500kB提示保留，未以此扩大本轮性能结论 |
| 实际整壳UI | 独立5337/8907，1280x800与1920x855桌面、390x844、320x640真实viewport核对，无整页横滚；手机号不存在无伪造，长账户名/UUID已核，手机姓名挤压已修；账号页真正末尾可达 |
| 实际文件与路由 | 55份真实合成原件：50→55分页无重名重复，归档文件搜索、资产→空间、头像→个人中心→订单面板已核，未建订单/付费/模型 |
| 上传取消 | 独立测试2MiB原上传，确认框Escape仍保留；本人明确取消后回读原会话cancelled，预留从2168571回落到71419bytes；刷新及320界面仍保留原已取消行 |
| 上传续传 | 原71419bytes PNG、原上传278faad9-4e77-4387-b81b-e487a89921cb已准备，选择器等待超时并重置浏览器连接；Chrome扩展文件URL访问待用户启用，本轮UI重选续传未完成。未自动换ID或把失败冒充成功；500MB仍未验 |
| 文档投影 | features:build/check均实际执行exit1，被既有R-1021-17未同步README登记阻挡；本轮3细项/1依赖已补，生成投影未手改 |
| CLI目录 | 生成/check均exit1，被既有8条drama-agent路由缺OpenAPI描述阻挡；新storage路由已覆盖，CLI catalog未改写 |
| 数据留家/Git | home-data检查通过只针对空暂存；MERGE_HEAD仍3084228c，无暂存/提交/推送，不接管合并 |

证据与脚本只在.local/storage-space-validation，含最终桌面jpg、account-390、account-320-end、storage-320-uploads、后端/CLI收据、构建日志；凭据只在login.private.json，不入库。独立账号与55份合成材料不当用户真实作品或共享主库数据。新后端未部署共享8790，主站前端可读旧billing但完整文件明细需新后端。

## 接续

预览http://127.0.0.1:5337/__review-login，使用本轮独立测试工作室；保留本轮5337静态服务和8907独立API/PG供评阅，5338临时Vite已停止。用户视觉尚未认可；Chrome文件URL访问启用后，用原PNG继续原会话，核唯一新原件与配额，再做500MB。低权限UI、丢响应动态UI、大规模性能、资料编辑与删除/回收站/跨工程复用仍单独留界。原合并负责人处理现场后再按本轮路径审阅提交；不能将整棵脏树作为本任务提交。


### 最后独立审阅修正

只读审阅发现账号页在订单或成员窗口操作后可保留旧资源。已补显式「刷新账户信息」、focus与原BillingCenter读取完成事件更新，关闭成员/密钥窗口后重读；不存在新增购买或定时轮询。完整tsc再次通过，最终2503模块构建1m22s通过；最终320实点刷新后资源与按钮恢复正常、无横滚。最新截图account-final-320.jpg与storage-final-desktop.jpg；本轮源文件摘要和边界在.local/storage-space-validation/final-summary.json，仅用于本机接续，不当全树冻结。临时后端验收main已移入忽略的.local/storage-space-validation/acceptance-main.go，独立API仍ready200；5338停止，5337/8907留作评阅。


## 2026-10-22 续作收口（本节为现行状态）

用户最新原话「继续完善资产、个人中心和存储空间，把剩下的功能和验收补齐，现有合并先别动」，并对回收站、跨工程复用和资产批量整理明确回答「本轮一并补齐」。Chrome权限回复「可以了」后，已真实重选原PNG完成原ID续传；随后工具断连，10-22恢复并完成以下新页面验收。前文首批“禁止跨工程复制/资料编辑未开放”等为旧授权时点，本节明确覆盖已授权的扩展，不追改旧快照。

### 怎么使用及数据合同

- 个人中心 #account：独立显示名称1至40字，登录名不改。cookie本人+CSRF、修订CAS；冲突保留输入，未知只回读原结果，bearer不能写。头像与本人页更新同一资料，不增邮箱/密码等假字段。
- 存储空间 #storage：真实登记占用、有效上传预留和生效上限分开；含归档原件分页/搜索/媒体分类/排序，原件详情/原始下载/回原工程。本人上传先核原ID/工程/分支/SHA/大小，重选相同原文件续传或明确取消，未知只查原ID。缺失值保未知，回收站占用仍保留。
- 资产顶栏「整理与回收」→ #asset-management：选择一个活动工程及原件，名称前后缀/序号、标签增删替换和用途设置/清空先看逐项差异，再按冻结assetIds/rules/digest/revisions确认。原command持久恢复；旧unknown遇401/408/429或GET失败不能清ID，明确重试仍同ID/同范围。记录先预览撤销，字段写入身份和修订保护后来修改与ABA。
- 回收站：原件只做可恢复分类标记，保留字节、历史、原关联及配额；普通资产目录与管理列表按标记隐藏，工作室存储仍列登记占用。采用/时间线/结构化依赖/当前引用和活动或未知任务受保护，扫描超限保守拒绝；不提供永久清空/物理删除。旧服务404保可读原件并明确回收站分类未核，不静默当无回收站。原request/action/version回执绑定，坏本机恢复记录阻止新写，刷新不POST。
- 跨工程复用：同工作室可读未回收原件→另一可写活动工程。实际SHA/字节核验，沿asset.import域命令形成新参考对象和未采用候选；保源使用条件和旧audit。已登记来源复制为importedPending需目标人工确认，unknown仍unknown。按完整原件字节核used+reserved配额，共享物理字节不等于免登记；原请求重放只回同一receipt，不重复建目标、不生成、不采用。

### 本轮实际验证

| 范围 | 结果与证据 |
| --- | --- |
| 前端 | 6文件57项专项通过；完整tsc通过；最终Vite2525模块完整构建通过（1m24s，final-frontend-build.log）。最终CSS修补把原件下载/回工程与本任务Dialog Close触区限定44px；缺失size保未知，不假0字节 |
| 后端 | 当前源码domain3/data11/HTTP7共21顶层+2子用例，零失败；含来源条件/旧audit、回收站NULLgraphic及超限保护、权限、CAS、并发幂等、整理/撤销与原件不变。go-feature-tests-54920.log |
| 真实HTTP | feature-live-acceptance.json四完整链：资料保存刷新/原登录不变；组织原command/receipt/undo保原件71419bytes SHA；trash/restore配额恒定且历史回执不改；登记禁止条件复用importedPending/selected=false、精确+71419bytes、同request重放无新增 |
| 浏览器业务 | 真实5341新显示名刷新保留；两文件前缀/中文逗号标签预览保存刷新后按原批次撤销；31.txt回收→隐藏→还原；PNG复用成功回执/目标刷新/未采用；真实下载PNG2429bytes SHA一致 |
| 500MiB | 新独立原上传38941867-1f18-45ce-8dba-f4bf826ebb35：真实浏览器传到192MiB/24parts后暂停，整页刷新重选同文件续余分片，最终63parts/524288000bytes、原upload/asset/take各1、未采用；完整下载SHA 2b090fc844606c2ba1b7c4ed66fdaa01551dd35dc597d287d72cd9270e395c7f，used精确+524288000/reserved0。旧跨日PNG会话过期不冒充恢复 |
| 视频与下载 | 真实UI新上传actual-video.mp4 57919bytes，320×180/2秒/readyState4；原生Play实点后currentTime前进并自然ended；浏览器下载与源SHA一致，HTTP200全量及206前4096bytes逐字节核对，候选未采用、配额精确+57919 |
| 窄屏与失败 | 390/320实读DOM viewport/scale1，无整页横滚；320原件末尾可达、下载/回工程及Close44px，复用Close44px；真实viewer管理勾选禁用/无写按钮、上传禁用，实际API上传403不增预留。独立proxy仅一工程GET503时保其余真实项并明示不完整，flagfalse后实点重试恢复 |
| 图像证据 | 原生截图不后期缩放；旧asset-management-390.png桌面缩图仅诊断，manager-390-final.png才是实际inner390×844/scale1/client385；原生JPEG后缀按新final.jpg交付。旧ui-transport-block.json保留，恢复与最后结论见ui-acceptance-recovered.json |

### 环境、边界与下一步

独立预览 http://127.0.0.1:5341/__review-login ，viewer http://localhost:5343 。API8908/专用PG只使用迁移<=096加110_user_profiles/111_asset_trash/112_asset_reuse，不当全仓迁移通过；运行二进制构建于2026-10-22T04:19:56Z，本任务runtime源早于该构建，之后有无关并行树更新，不能称部署了最新整棵树。当前源码21项另已独立验证，详见final-source-manifest.json及final-backend-receipt.json。无共享服务部署、模型调用、费用、自动采用、权限扩张或实际物理清理；LibTV登录内部仍未实见，用户视觉尚待评阅。

所有媒体、日志、截图、凭据、测试脚本和构建仅在ignored .local/storage-space-validation/continue与.local/account-storage-continue-build；凭据内容不入库。CLI generate/check仍exit1，原8条drama-agents路由缺OpenAPI；本任务7paths/6schemas已核与当前HEAD同，不收并行OpenAPI大diff。features:build/check最终均exit1，仍被R-1021-17缺README登记阻挡，未手改生成投影。6条本任务操作目录的source/line/anchor及有边界状态专项通过；home-data检查exit0但仅针对空暂存，不当全工作区可提交。最后57前端/完整tsc复跑均exit0，汇总final-root-receipt.json。

Git现场已改变：原3084228c/MERGE_HEAD由其他工作处理，续作实核HEAD384f300dd7c32ea09f0e4b4ce9301e146d8e797d、MERGE_HEAD不存在，本任务未完成该合并。git fetch origin成功；HEAD相对origin/master分叉1/35（远端b08d1bd9），依CONTRIBUTING无法快进即停的规则，不合并/强推/暂存/提交，保留他人auth/创作工具等未提交修改。本轮最终小修为原件详情44px与未知size、trash测试夹具start_tick=0，以及本交接/六账；待指定集成人处理分叉后按明确路径提交，不自动接管集成。普通共享主台仍需单独部署授权与上线后验收。

## 2026-10-22 主工作台更新与复验（当时进行中）

### 最新用户原话与授权

「继续，把资产、个人中心和存储空间更新到主工作台，再完整验证一遍，现有合并先别动。」沿R-1021-18同一目标进度前进，现已授权三页共享更新与上线后复验；原不接管Git合并的约束保持。上一节独立环境的已验结果保留，不回写成主台已经通过。

### 主台基线与本轮动作

本轮主代理初查主API8790已运行384f300dd7c3 dirty、迁移113，R18七条API路径已挂载，受检R18源码未漂移；前端19个受检源码SHA与final-root-receipt.json逐项一致，包含app/page及三页/整理/回收/复用接线。因此暂不重启服务或重跑迁移，继续核对主台实际入口、真实会话及功能行为，不冒称本任务新部署了整棵脏树。共享auth-gate/globals/vite另有并行修改，登录与实际API目标需随主壳核对。

### 本轮验收范围与结果位置

主台复验进行中：#assets/#account/#storage与#asset-management入口和刷新、资产筛选/原件/下载与播放、工作室used/reserved/limit及文件分页、本人原ID上传暂停/刷新/重选续传或明确取消、批量差异确认/原批次撤销、回收隐藏/原件保留/还原、跨工程复用未采用候选、权限与窄屏弹层。尚未完成的主台链不记通过，最终收据和明确未验项在本节继续补充；旧500MiB、viewer与单工程503证据仍属于独立5341/8908。

真实用户现有资料与作品只读核查；可逆写入限明确命名的专用验收工程/账号与任务素材，保留原请求、修订及恢复记录。回收站不减配额，不物理清理；复用不自动采用，不派模型或新增收费；不改变真实成员权限，不以故障注入中断共享主台。视觉仍待用户评阅，既有Git合并、分叉和他人未提交修改保留。

## 2026-10-24 主工作台收口（现行，有边界）

### 主服务恢复与实际生效

用户已授权把三页更新到主工作台并完整验证，保留现有合并。10-24接续时宿主服务全停，主代理恢复Docker Desktop原卷、原API二进制与当前Vite5173，未重编后端、未启worker、未执行新迁移。原api.exe SHA256为a0782fc1e24b6591bf45099f67d9af11f1162f4aa2875eb675fb9690c94ecf9e，服务标识仍为384f300dd7c3 dirty。ORAFO_MIGRATIONS_DIR指向任务本机空hold目录，启动只核原ledger；110–112校验与既有113_platform_message_archive_time.sql一致，没有运行并行新增113_character_identities。清空DEV_MEMBERSHIP_USER避免重复grant。媒体探测因恢复环境漏带原FFPROBE/PATH曾失败，补回原工具路径后沿原二进制恢复，失败原记录保留，不当新源码修复或自动重派。

用户明确批准R12服务协调消息，已发送且R12确认避开起停窗口；本轮Git未动。三页及本轮前端修复已在http://localhost:5173生效，生产构建输出仅放任务.local目录，没有改web/dist。

### 主台正常路径与修复后的证据

| 范围 | 本轮实际结果与本机收据 |
| --- | --- |
| 账户 | 专用验收账号显示名称「三页主台验收」登录与整页刷新保留，原登录名不变；真实用户现有资料不改。ui-business-http-proof.json |
| 文件与空间 | 主台实点加载更多，50→51份，含归档；最终登记used25371513bytes、reserved0、生效上限5368709120bytes。44份专用分页材料共4752bytes，精确计量，不伪装用户作品。final-main-backend-proof.json、pagination-fixture.json |
| 原上传 | 新24MiB原会话5db64b71-9704-468e-98f5-596e2a99b525经主台重选续传后3分片完成，完整下载SHA与源ef1943f9c38bcc10ddd721d959c327f1c92c9a1fdf50023efa7d4dcfec7200de一致，upload/asset/take各1且未采用；55560665-0f90-4789-882f-bab05b17b420明确取消后原GET为cancelled。两条旧expired与一条probe-failed原ID保留，未重派。ui-resume-http-proof.json、upload-audit-20261024.json |
| 原件、筛选与播放 | 主台资产搜索/清除、工程与未采用筛选、排序和列表实核；空间页归档搜索1条、图片/名称排序2条、清除搜索已核。2秒MP4以实际Space播放至ended，浏览器下载57919bytes与源SHA一致；PNG实际320×200、71419bytes，浏览器下载SHA4de1b148f0a0d0a4fae23e4d4dbef80888b371d1c57ec2532bc489ef7d66b74d与源一致，回所属项目再返回#storage已核。ui-proof-20261024.json、ui-business-http-proof.json |
| 资料整理 | 两份专用原件的前缀、中文逗号标签和用途先看差异再确认；整页刷新保留，原批次6dc64392-4293-46a0-8dcb-ff821fb4f93a预览撤销后恢复原资料，撤销command为cac4801a-ea52-4c3a-9b2f-c5d70cb00a36。ui-business-http-proof.json |
| 回收与复用 | notes原件移入/还原保原回执与字节；复用aab14862-de0b-4dd5-b1b8-e56948db0542后目标工程总计恰2asset/2take且均未采用，源再移入因结构化引用被拒。回收不释放登记配额，不物理删除。ui-business-http-proof.json、ui-proof-20261024.json |
| 两处UI修复 | 「整理与回收」从窄屏受遮顶栏移到资产主体存储旁；1280/390/320中心命中、实点到#asset-management及44px高度均核。还原后旧“已移入”提示在刷新时清除，以MP4移入/还原复核obsolete0/restored1。assets-narrow-toolbar-receipt.json |
| 搜索读屏名修复 | 存储搜索框原label含清除按钮，输入后读屏名会变长；input补稳定aria-label，实页填值与清除后精确标签均只有1个，清除后input为空。最新属性已核入最终构建bundle，原筛选行为保持 |
| 最终源码验证 | 最后搜索标签修复后7文件79项专项、整仓tsc及完整Vite2532模块构建均exit0；566个web源从验证至构建SHA无漂移，aria-label已核入bundle。最终收据为final-r18-frontend-receipt.json和final-r18-source-manifest.json。前批4文件48项与更早6文件71项只作各自阶段记录；旧57项为前轮隔离源码收据，均不混称最终计数 |
| 最终主台展示 | 验收后退出专用会话、恢复原用户，实际1280桌面三页截图为main-account-final-20261024.jpg、main-storage-final-20261024.jpg、main-assets-final-20261024.jpg；最终视口1280×720/scale1，内置tab1停主台#assets。ui-proof-20261024.json记录真实尺寸，不后期缩放当窄屏证据 |
| 原数据保护 | 87表226条原行changed0/missing0；原4Run/6attempt/6hold/7slice/5provider_usage保持。专用验收51asset/51take、selected0、Run0/attempt0。保护摘要不含upload_sessions/upload_chunks旧行，上传身份与最终状态另有原ID核查，不扩大成全库逐行无变。protected-delta-final.json、final-main-backend-proof.json |

### 剩余边界与交付状态

免费档真实邀请viewer和签发read-token均被400 membership_capacity挡住；保留套餐门槛，没有改套餐或伪造权限，本轮主台有效viewer会话与有效bearer写拒绝未验。此前隔离viewer与合同专项仍保留自己的范围。500MiB完整下载/续传与单工程503故障恢复仍是旧独立5341/8908证据，本轮主台只重验24MiB原上传及正常恢复，不冒称主台重测500MiB或故障注入。LibTV登录内部仍未实见，视觉待用户评阅。

本节最终79专项、类型、构建与主台链不等于整仓全部feature/CLI检查通过。Git只读核到HEAD384f300d、无MERGE_HEAD、空暂存，此时HEAD...origin为1/168（远端持续变化，仅是读取时点）；本轮无fetch/merge/stage/commit/push。home-data检查exit0只覆盖空暂存，不当全工作区可提交。媒体、凭据、日志、脚本和构建仍只在ignored .local/storage-space-validation/main，不入Git；本任务不处理合并、分叉、提交或推送，不调用模型或扩大费用/采用/物理清理权限。

- 本轮features:build及其--check均exit1，仍被R-1021-17未同步README登记阻断；不改并行需求或手修生成投影，不称全仓文档检查通过。
- 本轮CLI仅检查：`node .local/storage-space-validation/update-cli-via-docker.mjs --check`以无网络Docker Go路由探针执行，exit1；15条已注册路由缺OpenAPI（7条character-identities及8条runtime/drama-agents/v1），incomplete0、unregistered0。没有生成或覆盖catalog，不修其他任务合同，不当R18路由缺失或整仓CLI通过。home-data检查exit0仅空暂存，限定源码/文档diff--check为0；均不改变上述Git合并、未知任务和共享数据边界。

最终根收据：`.local/storage-space-validation/main/final-main-root-receipt.json` 已核79项/类型/构建收据、当前566web源零漂移、8个R18后端实现SHA与受检源一致、6个操作原文锚点及主API7路径。后端二进制的完整逐文件来源仍不凭该哈希比较推定；主台业务以本轮真实HTTP/UI证明为准。原用户三页最终截图及所有本机证据的SHA列入根收据；本任务未提交推送，服务恢复/验收窗口收口后交还已获用户授权的R12集成人，后续部署由其独立负责。
