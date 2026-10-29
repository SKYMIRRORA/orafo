# R14 / R15 真实流程实施交接

## 2026-10-25：FFmpeg 9.0.2 文件参数窄兼容

接总交接第 11 项，从 `09432317` 建独立 `unfinished-ffmpeg902/orafo`、`codex/ffmpeg902-file-filters-20261025`。仅修 7 个生产渲染入口的滤镜文件参数选择及 4 个直调/参数捕获测试，新增共用能力选择与真实回归；以下旧记录保原时点。没有修改滤镜图、时基、映射、编码参数、计划身份或冻结协议，未启动 API/业务 worker、派收费、恢复 unknown 或使用用户原件。

真实红例是既有 `TestRealFFmpegRespectsIndependentUsageReferences` 的自制 PNG→短 MP4：指定 9.0.2 下报 `Unrecognized option 'filter_complex_script'` / `Option not found`，0.06 秒失败，原日志 `.local/r15-ffmpeg902/red-existing-render-r2.log` 保留。旧 10-21 记录已指出该问题；本轮没有找到其旧失败日志文件，未把新复现冒称旧原件。

官方 [弃用提交](https://ffmpeg.org/pipermail/ffmpeg-cvslog/2024-January/140522.html) 明确新文件形式为 `-/filter_complex`。但不能全局替换：`deploy/sandbox/Dockerfile` 的 Ubuntu 22.04 apt 线路仍对应 [Jammy 4.4](https://packages.ubuntu.com/jammy/ffmpeg)，`deploy/ugc-lipsync/Dockerfile` 的 bookworm 线路对应 [Debian 5.1](https://packages.debian.org/bookworm/ffmpeg)，不能仅据曾验 7.1/8.1 推断最低部署版本。

共用选择器先读取本地工具 full-help：仍广告旧文件选项时沿原参数；没有旧选项时，再以无业务输入、单帧 null 输出的有界探针确认新文件形式。成功能力按工具路径/文件大小/修改时间缓存；同工具并发只探测一次，工具身份变化重查，失败/取消不缓存，也不会在真实媒体渲染失败后换参数重渲染。始终传文件路径，不把大图拼入 argv；完整媒体源和计划仍走原验证。

实际工具与结果：

- Windows 固定 `C:/Users/qianye/.workbuddy/binaries/ffmpeg/ffmpeg-9.0.2-essentials_build/bin`，ffmpeg/ffprobe 均实读 `9.0.2-essentials_build-www.gyan.dev`。最终 **10 顶层 / 含子例 23 项通过，0 失败/跳过**：原独立 usage、样式字幕与预览/冻结快照、13 音频混合/静音/增益/源窗口/尾部子例、V3/V4/V5 真实图像/声音、能力缓存反例，以及新短 WAV 交付。
- 新长图含 1000 个命名 null 节点、40,029 字节，路径含中文与空格；真实 argv 选择 `-/filter_complex`，文件前后 SHA 不变，输出可解码 2 帧/3840 PCM 样本。WAV 直接调用既有 `RenderAudioDeliveryV1`，1001ms 为 48048 样本，双声道 PCM 与自制原件逐样本核对、延迟/填充均 0、原件字节保持。此为库函数合成测试，不当听感、普通 Runtime 或成片验收。
- 已存在的固定 image `8c2454b59ca9` 实读 FFmpeg 7.1.5，使用 `--network none --read-only`、只读测试二进制及自有 `/tmp`，入口仅为测试程序；同图/能力/WAV **4 项通过**，实际 argv 保留 `-filter_complex_script`。Linux 原逐输入解码线程参数捕获另 **1 项通过**；首轮 tmpfs 不可执行造成 shell helper permission denied，原失败保留，随后仅给自有测试 tmpfs 明确 exec 后通过。
- 现存 sandbox 扩展 image `eaa7babbed3a` 未安装 ffmpeg，不能按 tag 宣称版本或通过。本轮没有实测 4.4/5.1 或另找 8.1.2 二进制，不改 Dockerfile/镜像；旧环境仅在实际广告原选项时保持原传输，不宣称所有旧版本的全部滤镜都可用。不同 FFmpeg 构建的原执行 profile 与输出摘要仍独立，不能把文件形式等价写成跨版本输出字节相同。

证据、版本、完整 argv、滤镜文件 SHA、PCM/帧数及日志摘要均留本树 `.local/r15-ffmpeg902/`。Native Windows/交叉 Linux 媒体测试包均编译通过；没有补跑固定 Graphic Canvas 外部闭包，不能把通用文件加载证明冒充 V6 全链验收。帧准确/重采样、跨轨字幕/JL、新冻结协议、共享部署、用户作品/听感/品质与实体跨机仍按原关口分别处理。最终正常提交 SHA 随 Git 回执给集成人，不自指写入本提交。

---

2026-10-21，America/Los_Angeles。后续实施记录；[研究交接](R-1021-14-creation-process.md)保留原时点。

用户授权：“按这个方案开始实现，创作过程记录、保存分享和剪辑都要接到真实流程里，和其他工具协调好，验证通过后提交推送。”沿R14/R15进度前进，不另编号或标改口。

## 分支与协作

独立树`C:/Users/qianye/.codex/worktrees/creation-process-implementation/orafo`，分支`codex/creation-process-implementation`；起点b28eea9f，普通合至8d0e680b。未改原共享树HEAD/MERGE_HEAD/index或现有服务。唯一master/六账/Wolf/生成投影集成人为“补全全能创作电影技巧”（01a15f35-f658-7be1-84d6-5c38f2f7acc8）；迁移095由其分配。本任务只提交推送任务分支。R12独立emotion/ScriptEditor/Workbench挂载由集成人逐块合并，不互相覆盖。

`implementation-integration.json`是待消费增量，原`integration.json`是已消费设计载荷，均不另立权威。

## 真实接线

工作台“创作记录”提供过程/保存版本/分享。原作者命令、Run事件和Attempt允许字段完整分页，固定coverage/状态/原seq，缺口显式；保存前fresh回读/CAS，同事务冻结工程和过程。支持比较、固定可编辑ZIP、旧版本另开新身份工程。历史视图是固定对象/媒体/步骤，不能声称重建了历史画布。

分享明确选媒体，准备预览后按digest发布，可到期/撤回、匿名只读页/真实Range/离线包。原件SHA/size、membership、素材使用条件revision/digest及来源代次在发布/读取/下载均复核，unknown拒绝。使用条件表单接原assetUse权威，不默认许可或代确认导入；丢响应保原身份只查回执。聊天、提示词、工具原文和凭据不进公开页；快照剥legacy会话/历史评审/检查点与一次执行标记。

剪辑沿原命令/scope/CAS接选段、插入/覆盖预览确认、精确移动/滑移、本轨波纹、字幕修改删除、轨道锁定静音。打开改只读，按分镜补齐为明确操作，不复活删除usage；读错误不调用editFilm兜底。手机导航统一一排，故事板聊天不再隐藏剪辑面板。前端限已采用名单不冒充后端新采用规则；本轮不写take.select。

## 冻结验证

- Web全量145文件通过/2文件条件跳过，2173项通过/3项条件跳过，0失败；类型与2487模块生产构建通过。最后手机CSS修正后的10文件109项专项、类型与生产构建再次通过。
- R14最终PG五顶层及HTTP整链一顶层，exit0且无跳过：65+命令/620事件、跨作者、晚到/缺口、冻结时态、并发幂等、copy零Run、PNG/206/两类ZIP、损坏/撤权/撤回/到期/CSRF。
- R15 PG九顶层+八子例全过；前端timeline/plan/replace/caption四组31项全过。独立usage覆盖、波纹/撤销、scope变化拒绝、零部分写入。
- 新OpenAPI专项通过，含RFC3339时间、发布必需digest及私有字段隔离；Go包编译通过。Windows临时exe清理曾失败，最终从正确包cwd执行独立编译测试程序取得exit0，不抹首轮失败。
- 页面实际保存剪辑前后两版，比较新增usage/步骤；下载完整工程与分享ZIP；匿名PNG与撤回404；320像素许可未知→分享拒绝→恢复本轮自制素材条件→重新准备发布；copy→打开新工程Run0；390像素删除四个占位并把唯一media移至0–2秒，DB回读rev6。
- 窄屏为真实工作台同源iframe，根宽/滚动宽390/390、320/320；320许可Dialog宽288高660，长表单及保存可操作，390剪辑面板宽390高480可滚动。IAB顶层viewport设置未生效，不冒充完整设备验收。
- 实际DB文件：工程`364fa451-b51a-5847-adcf-e5afce54830e` project/branch rev6，usage`ef4d3437-cea2-5e05-9e7a-4052be588b20` start0/duration2000。只读SnapshotBranch→Compile→Recheck→RenderFromPlan→Recheck输出MP4 6919字节，2秒、320×180、25fps/50帧、H.264+AAC；SHA256`0af13cbc82bcc992a7e3e5c2d47a957d67b2caf794ae9868babf117c6707616f`。真实解码1秒帧目视为原渐变。DB仍rev6/clip rev2，Run/export均0。不当普通Runtime导出或用户作品验收。
- 原媒体专项实际通过2秒预览/成片50帧与PCM一致、30秒1080p/750帧第3镜独立替换及声音/三条字幕一致性。本轮所验FFmpeg8.1.2；9.0.2移除旧filter_complex_script导致现有renderer失败，未改生产源暗扩版本支持。8.1.2首轮探测器失败原因未确证，单项复验通过，原失败日志保留。

证据、媒体、ZIP、便携工具、数据库、夹具、可执行测试程序留本机，不提交。无模型、积分消耗、共享部署或公网发布。

## 合同与剩余关口

新API实际15路径/16操作，源码`backend/internal/httpapi/creation_process_openapi.go`，根openapi.go一处注册。全路由parity实际676注册/668文档，缺八项均为基线R07 drama-agents/v1，已交集成人补；静态contracts/TS/CLI须其串行再生。不能报全后端合同检查已过。

模块及多数操作建议「有边界」：隔离入口/真实链/文件已验，主服务部署和视觉评阅未做。公开方法复制、智能剪辑模型提案仍「只定规则」；逐事件历史画布、跨轨联动/JL、帧准确、新固定导出协议、跨机实操、R16删除水位/outbox派生撤回未接。已下载包不能召回。原费用/采用/unknown/首帧/交付门禁保持。

伴随最小修复：council-observation.ts第54行previousVersion从1|2拓为1|2|3，R06 owner已知；markdown-integration.test.ts仅两处旧SSR种子补readers和现行notice字段，无PlatformMessages业务变更。集成时消重。

## 文件与提交回执

正式源码/测试：data下creation_process三生产文件与对应测试、timeline_creation_process_test；httpapi下creation_process生产/OpenAPI及两测试、server/openapi各一注册；迁移095。Web为Page/Workbench/WorkspaceActivity及shell、AssetUseEditor、timeline两组件/helper、Store/类型/对应测试及上述两项最小修复。

正式verification源仅上述产品回归测试；排除backend/.local/creation-browser、临时Vite配置/phone HTML、所有.local、下载ZIP/工具/媒体。最终提交及远程回读实际完成后补记；本句不当已提交或master已合入。集成人按最终SHA合并后更新六账/Wolf/合同/投影，以其实际回执为准。

## 实际提交推送回执

业务源码与实施记录提交 `15c690e37119c9dc7cd39c13fad371c42f378962`，已推送 `origin/codex/creation-process-implementation`，`git ls-remote`回读逐字一致。提交40文件，4702新增/153删除；提交前暂存差异检查和data:home:check通过，没有夹带媒体、工具、数据、缓存或verification夹具。本回执为后续小文档提交，完整交付头以该任务分支Git记录和远程回读为准。

集中master、六账/Wolf/操作目录及合同再生交唯一集成人继续，尚未把本任务分支推送冒充master已合入或共享服务已部署。完整测试/真实文件与未完成边界见上文。

## 集成前草稿保留补丁

本补丁从已推送`7f76d943eea6e5d7d3f1c356acddfc6206d5d407`继续，不合并新的master。集成人指出原`sync.recover`在400/403/422时清pending并以服务器旧稿覆盖编辑器；原保存失败测试未覆盖此问题。已改为保留最新pending、阻断后台派发、`reload(false)`只更新服务器状态；不改401、409及重新鉴权后的原resume语义。版本冻结必须继续拒绝，初次及再次保存都不能拿旧服务器稿创建版本。

- 先新增回归，在旧代码准确复现7项失败，其中第二次保存实际到达版本POST；修复后新增8项全过。
- 4文件85项专项通过；全Web145文件2181项通过、原2文件3项条件跳过、0失败，类型与生产构建通过。
- 覆盖未存工程名/正文、在途新输入、回读失败、部分创建已成功后拒绝、后台flush/refresh/关页flush不重发、恢复仍须原服务器校验。
- 当前会话内存草稿保留，不称强制关闭后的持久存档；409冲突恢复保持原行为，不扩大此补丁合同。
- 阻断后继续编辑只更新保留稿，普通保存/刷新不重派；既有重新鉴权resume才重试且仍受服务端校验，未新增独立重试按钮。独立只读复核通过。
- 旧后端PG/HTTP、实际页面及MP4验证对应`15c690e3`，前次交付头`7f76d943`；此次未重启已清理环境、未重跑媒体链，也无模型/费用/共享部署。

本追加提交的准确冻结SHA以任务分支Git与实际远程回读为准，交唯一集成人串行消费。六账/Wolf增量附在`implementation-integration.json`的`draftRetentionFollowUp`及新增`wolfBugs`，旧记录不重放、不升级模块档位。

## 现行追加：用户可达的重新保存与Import/Copy

上节为`29874228930a1ead38a181c4227114c9d4e21fc2`中间补丁，已推且远程逐字回读；随后只读入口审阅指出普通400/422不应要求重新登录。现行实现区分auth/refused：session resume仅恢复认证，400/403/422只能在版本保存失败后的下一次明确“重新保存当前版本”点击尝试。真实链为WorkspaceActivity→CreationVersionSaveEntry→Page/Workbench透传→store.saveCreationBasis(options)→Sync.retryRefusedEdits；先fresh再规划，失败计数变化即结束本点击，权限未恢复仍拒绝。未知版本POST原ID核对、不重新preflight，409原规则保持。

- 6文件101项专项、全Web146文件2194项通过，原2文件3项跳过，类型/生产构建通过。
- 实际组件+Store+独立HTTP：422拒绝保正文/0版本POST，纠正后后台及会话刷新不重发，手点重新保存→revision10/第一版；403手点仍拒，夹具许可恢复后手点→revision11/第二版。截图`.local/creation-process-verification/explicit-save-retry.png`；临时页面和Vite已清理。浏览器关闭标签时传输中断，未确证关闭回执。
- ImportProject服务端净化手工/legacy ZIP的已识别envelope执行标记；固定Copy和通用导入精确重映多画布节点/连线身份。正文中的UUID、任意元数据、未识别格式、非字符串content均保原值；archive.go仅类型守卫内一处helper调用，不覆盖R12 emotion单点。
- 类型保护最终源码后data 4顶层+2别名子例、HTTP 4顶层+3旧ZIP反例全部PASS/exit0，无跳过；覆盖新增对象/数组及手工ZIP导入/固定Copy、原分享PNG/Range/ZIP、原ZIP roundtrip/unsafe paths/校验/事务失败。前端独立代理与另一工具只读入口审阅均未发现新阻断。
- 完整媒体/旧后端链仍引用`15c690e3`，不为本轮补丁重新宣称全媒体实测；没有模型/费用/共享部署。只重启本任务标记的隔离PG做新Import/Copy回归。

本节与`implementation-integration.json.explicitRetryAndImportFollowUp`为现行增量，上节中“仅重新鉴权才可恢复、没有独立重试入口”已由实际入口补齐，属于同目标进度前进，不标用户改口。最后冻结SHA交唯一集成人串行合并六账/Wolf，模块仍有边界。


## R14/R15集中合并复验（2026-10-21）

R06上批已实际push master `f979a2e255c4316a431a42adc4cbdc6621dac511`并远程回读同值。

固定793e4b277b949d86c2a10f52c9a20698a9e8f977按历史普通合入，不采后续活动ZIP UI。六账和原17细项已消费，15有边界/2只定规则；原R06/R07/R16/R17完整保留，非目标细项不变。根独立PG迁移至095，data17顶层/10子例、HTTP16顶层/79子例、harness原Run恢复3顶层/8子例均0失败0跳过，含并发保存/完整分页/固定版本/CAS/分享媒体Range与ZIP/撤回/两别名多画布安全导入及时间线九组/原300秒期限。PG仅本批自有容器，结束已stop，不改共享库。全web149文件2212通过/3原条件skip、studio/tsc与2488模块Vite通过；双TS再生后77项定向及全类型再过。API/worker编译通过，676注册/676文档、620路径/1809schema，规范/双TS/CLI再生且目录check与29项CLI通过。

集中复核发现publish/revoke及copy成功码多报，已按真实handler窄修schema和五动作精确集合回归，不改handler；save/prepare原200+201保持。最终再生后合同、类型与CLI复验结果随本批实际日志确认。

源分支101/2194专项及15c690e3媒体/页面旧证据按原时点保留，不冒充本批浏览器或媒体链重跑。三个Web跳过为两份本机历史证据缺失及NOVEL_LOCAL_CONTRACT未启，未记通过。固定793不含后续普通ZIP导入UI；公开方法复制、模型剪辑、R16派生删除水位、新固定导出协议、跨机实操和共享部署仍待接/待验；不扩费用、采用、首帧、unknown或普通成片。原shared308/MERGE未改，原Run不重派。

本批实际merge提交/推送以随后Git回读为准，不预报SHA。


最后状态码窄修后的实际复验：Go15顶层/84子例（含五动作成功码精确集合）0失败0跳过，API/worker按最后源码重建成功；Go规范/双TS/CLI顺序再生，676/676、620路径/1809schema，最终CLI29/29及全web类型exit0。规范SHA256 e3ff2a3ba82ba1981b971fd5c34d87d7ab18f4205a565484bc94a4a705935cc7，双TS同hash ff67a7de（完整值见本机日志）。生成尚未结束时首跑CLI28过1失败，来源hash旧c30与新e3不一致；原工具失败保留，等待生成check完成后原29项全过，不降低校验。features build/check与暂存data-home按实际执行通过。

## 2026-10-25 原工程 ZIP 发布与 SQL 故障恢复（R-1024-03 第 10 组，进度前进）

独立树 `archive-publication-recovery/orafo` 从 `e531a05b` 接续。普通 ZIP 导入已改用持久发布协议；旧聚合 Go helper 保持兼容。新增 `132_archive_publication_journal.sql` 的 operation/object 两表归 runtime，不进入项目快照或分支复制。全局六账、Wolf、合同生成由唯一集成人统一处理。

- 以工作室、原作者和原 operation 派生原 command ID，绑定原 ZIP SHA、名称和便携素材身份。先在原 Upload 工作室锁下预留完整新增素材字节，再逐件持久记录 `publishing` 意图、核验本机/远端实际 SHA 并发布；同原 operation 的 session 锁覆盖全过程。探测不可用不能当作未写；明确重选原 ZIP、按原 ID 提交才能继续。平台探测元数据和 Windows 分隔符不改变便携对象绑定。
- 素材、命令、事件、来源资料仍由原导入器处理；graph/commands 与 journal `committed`、预留归零位于同一 SQL 事务。Commit 错误先观察同原 ID 的 journal/commands；已经提交则回原工程。任何发布意图或外部结果未知均保留完整预留；确知尚未进入任何意图的失败可记 `not_published` 并释放本次预留。原合法回放先于新配额检查。
- 原件占用、普通 Upload、复用及其他 ZIP 准入和存储汇总均计入未结工程导入预留。既有共享 SHA 不删、不覆盖，临时文件清理仍只清本次 stage；没有补偿物理删除、到期自动释放或后台重新派发。
- `GET /projects/import-operations/{operationID}` 仅当前原作者且仍有编辑权限可读，`private, no-store`；也能从旧 `project_imports/commands` 读取迁移前成功回执，不伪造新 journal。POST 返回 `X-Archive-Operation-Id`，发布未知返回 503 `archive_import_unconfirmed`。对话框保留原 sessionStorage 元数据并提供独立 GET 查询，确认已提交可直接打开原工程；404/撤权/过期观察不会清掉原 ID 或自动 POST。存储页显示完整预留汇总及本人最近 50 条待核对导入的名称、原 ID、预留和下一步。
- 当前最小闭环是查询原操作、核对真实对象、明确重传同一 ZIP 后恢复原导入。原包或本浏览器核对记录丢失、对象永久不可核对或需要物理回收时仍须单独人工处理；本轮未实施安全回收，不宣称 PostgreSQL/S3 跨系统原子事务，也不改变源项目正文、Run、费用、采用或外部效果权限。

独立 PostgreSQL 数据库 `orafo_archive_recovery`、逐专项自有 schema，`-p 1 -parallel 1`。真实故障覆盖第 N 件素材失败、改变 ZIP/素材计划、同原 ID 并发、共享对象、撤权、SQL Commit 前失败、真实 Commit 后丢 ACK、单连接池和 unlock 时连接失效；本机 S3 HTTP 回环实际接收 PUT 字节后故意丢确认并阻断 HEAD，确认无 SQL 挂账但 CAS 存在且普通 Upload 被配额拦住，恢复后只核验不重复 PUT、DELETE 为 0，旧原件可读。前端 4 文件 39 项、完整类型和 2706 模块生产构建通过；SSR 仅界面结构与原 ID 入口核对，不冒充共享主台或用户视觉验收。最终 Go 数量、冻结源码与提交 SHA 随下一条实际回执追加。未启动 API 持久服务、未部署共享库或执行物理清理，原 8916 自动审批拒绝保持。

冻结实现后的实际专项为 data/HTTP **13 顶层、含子例 32 项通过，0 失败、0 跳过**（31.606/28.508 秒）；含实际 PG trigger 在预留事务提交时撤权，正数预留确知尚未进入意图后释放，恢复权限仍沿原 ID 完成。证据留本机 `.local/archive-recovery/summary.json`、`go-final.jsonl`、`web-build.log`。更早宽回归的 data 全过；HTTP 宽筛额外选入媒体/发布例，漏配 FFmpeg PATH 导致失败、Linux/Temporal 依赖例跳过，另有原资产测试强求精确 `no-store` 而收到合法 `private, no-store` 的基线断言失败，旧日志 `go-archive.jsonl` 保留，不冒充整包通过。最后专项已补正确 FFmpeg PATH，旧未审字幕 ZIP 回开也真实通过。132 两表的非快照/非分支复制专项通过；全表分类曾检出基线其他 9 表缺口，已交唯一集成人统一修复，合后须再跑完整 catalog 与最终生成合同。按路径暂存与 `data:home:check` 均通过；本批源码提交 SHA 以 Git 实际回读为准，不自指写入当前提交。
