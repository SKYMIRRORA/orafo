# R14/R15 完整工程包回开交接

2026-10-21，America/Los_Angeles。用户在首批真实接线及`793e4b27`验收补丁后明确“继续”；本记录只覆盖后续ZIP回开及字幕镜像兼容，不重写旧整链/媒体证据。

## 范围与协作

专属树`C:/Users/qianye/.codex/worktrees/creation-process-implementation/orafo`，`codex/creation-process-implementation`，开始头`793e4b277b949d86c2a10f52c9a20698a9e8f977`。开始fetch后本地干净；origin/master仍`85e4d38f`，唯一集成人正在整合并行批次，本任务不自行合master，不碰原共享树MERGE_HEAD/index或共享服务。

主代理负责新ZIP服务/helper及Page/Workbench/CanvasProjectBar接线；design_review负责Dialog/样式与真实handler共用入口；audit_flow_editing负责固定ZIP跨空工作室真实回读和浏览器独立API；research_videos负责import.go字幕镜像兼容及新真实HTTP回归。archive.go/data helper不再改，保R12情绪单点。全局六账/Wolf/生成投影交“补全全能创作电影技巧”`01a15f35-f658-7be1-84d6-5c38f2f7acc8`串行消费本轮增量。

## 产品行为

[实施说明](../design/2026-10-21-creation-process/archive-reopen.md)为现行具体合同。普通ZIP上传必须明确确认；metadata先保存再POST，unknown只核原操作，不自动换身份。成功后显式打开；打开失败不重导，完成关闭只刷新列表，动态保留读取期间新加载/编辑的同步实例与Production。原JSON草稿另留并区分命名，持久化前剥离三项一次执行标记。含待复核字幕的合法工程可回开，仍不能正式导出字幕。

## 当前实际验证

- 前端ZIP helper/入口/渲染3文件19项专项及最终全Web150文件2218项通过、原2文件3项条件跳过、0失败；类型和生产构建通过。最终独立只读审查通过。命令在web：`node ../node_modules/vitest/vitest.mjs run --reporter=dot`、`node ../node_modules/typescript/bin/tsc --noEmit`、`node ../node_modules/vite/bin/vite.js build --logLevel error`。
- 最终正常Go编译（未禁vet）联合回归7顶层/11子例真实PG+ffprobe HTTP全部PASS/exit0/0skip，最终日志本机`.local/creation-process-verification/fixed-zip-reopen-primary-combined.log`。其中8个字幕篡改拒绝例；WAV为本轮合成PCM，转录为合法锚点夹具，不是ASR。
- 固定ZIP实际两个空schema/不同媒体root；源后改不影响固定包，新工作室身份/PNG hash与206/Take/四段时间线/编辑回读/原key幂等及Run0。最终测试更新模板原主script并断言仅一个script；先前`fixed-zip-reopen-regression.log`及`unreviewed-import-final.log`只保留历史，不代替最终联合日志。
- 实际UI（本轮Vite5198/API8896，非共享）：空列表导入ZIP→完成→新列表工程→打开→原PNG自然640×360→四段16秒时间线→名称改为“工程回开后继续编辑”→刷新保留。工程`4200754f-ce47-5376-aaa9-831f35922a6a`，独立HTTP/SQL回读revision2、工程/导入记录各1、Run0；非敏感回读`.local/creation-process-verification/reopen-browser/ui-reopen-readback-receipt.json`。
- V2固定包实际另导入并点“打开工程”，到工程`10df61e5-163a-57ea-8f5c-2a7063d75c1e`“完整工程多画布回开”；菜单显示主画布/第二画布，切第二后原图片完整解码640×360，4段16秒时间线可读。返回列表显示2份工程，V1原工程未改，V2不当空库验收。浏览器API无Runtime/模型/工人，最终独立持久化回读另见下段。
- 最终独立只读SQL回读在本机`ui-reopen-final-readback.json`：两工程/两导入/Run0，V2主script为第二画布、双画布/四段16000tick、640×360原资产和执行标记已清。根于2026-10-21 17:50 America/Los_Angeles再次只读核两工程/两导入/Run0/V2存在，回执`ui-reopen-final-counts.json`；数据未重建或删除。
- 真实390×720及320×680 viewport根无横滚，Dialog左右各10，370/300宽、523.61/571.69高，按钮字段可达。窄屏登录覆盖截图不当窗口视觉证据。最终改用本轮专属`http://orafo-reopen.localhost:5198`，实际1280×720成功截图在本机`.local/creation-process-verification/reopen-browser/import-dialog-final.png`及`imported-second-board-timeline.png`。会话失效可能与并行同IP跨端口cookie有关，属推断，未确证根因；未改正式cookie/认证/主机配置。

## 工具与首次失败

Go1.26.4缓存缺vet.exe，连-vet=off也在test启动解析前失败；从同版本本机ZIP仅提取缺失vet并核与包内hash一致，不下载、不改版本/配置，最终正常编译含vet。字幕首夹具缺完整transcript/usage锚点，被ValidateArchiveGraph正确拒绝，已改完整WAV+锚点再实测。回开首夹具scope漏script被拒、PS未引用-test.v参数错误，均保旧日志后修正，不抹首失败。

根首次File/FormData测试错误假定同一File对象，实际append(filename)可克隆包装；改核文件名及完整字节，未改产品。首次Store净化用例继承上一用例持久拒绝mock，改为本例显式成功ACK，未改产品。首次读取privatefixture误用web cwd下.local路径，无凭据输出；后从正确绝对目录读取。默认Vite的**/.codex/** deny误挡managed worktree整目录，本轮仅在忽略.local配置复用应用源码/代理并限定本机允许路径，不修改生产Vite配置。首次浏览器登录因本轮runner未允许5198 Origin被拒，后只改本轮runner来源名单复用原库/账号，实际登录200。

夹具误建第二主script造成页面取空主script是验收不足；最终PG测试已修正，浏览器源仅更新原主script，误加历史对象保留、目标V1不改。V2最终UI已核，不改产品全局选择规则。工具/媒体/ZIP/登录信息/测试exe/证据全部留.local，不暂存；不把隔离账号输出到聊天。

最终验收标签页已关闭，视口先前已恢复默认1280×720。结束核5198/8896无监听、原API PID不存在，原Vite工具会话也已结束；没有按旧PID杀其他进程。专属Docker标签核对后停止`orafo-creation-test-20261021`，Exited0，保留数据和容器。共享5173/8790及其他服务未操作。

提交前逐路径暂存20个源码/测试/交接文件，`git diff --cached --check`通过。当前工具上下文无npm命令，直接执行原检查脚本`node scripts/home-data.mjs check`通过，确认无运行数据/证据/媒体/测试产物入暂存。首次本机psql误用默认postgres角色被拒，随后从本轮容器元数据读取实际角色执行只读查询，不改DB角色/认证。

## 最终回执与后续边界

本批源码与UI验证已完成；准确SHA以任务分支Git及远程回读为准。集中六账/Wolf/操作目录/投影增量为[archive-reopen-integration.json](../design/2026-10-21-creation-process/archive-reopen-integration.json)，不得重放上一批已消费载荷。主服务未部署，非真实跨物理机，也不扩大费用/采用/unknown/首帧/普通交付；智能剪辑模型提案、公开方法复制、R16删除水位及导出/导入体积预检仍保留原缺口。

业务与交接载荷提交`f3cbaed2fff1383952c6da1f872482606f89f7e0`已推送至`origin/codex/creation-process-implementation`，远程`ls-remote`全SHA一致、当时工作树干净。已向唯一集成人发送该SHA、增量路径、最终测试/SQL回执和Page/Workbench/Store/import.go合并注意事项，请其在当前冻结合并后串行接入；未自称master已合入。本段为后续纯文档回执，不改变业务源码或验证结论。


## 集中补修与最终复验（2026-10-21）

完整ZIP回开冻结f3cbaed2fff1383952c6da1f872482606f89f7e0及纯回执3749c873d684971e2679ce5c25d9a958ed0162c3按历史普通合入；前一R12主提交3dfcab92c3979195874788c3e60080090c3cf9a5已实际push/master回读同。只消费archive-reopen-integration.json，旧793实施载荷不重放。中央仅CPROC005/CEDIT007补最新依据/边界/来源，原17项仍15有边界2规则，R12仍4有边界8规则，R06/R07/R16/R17及原排期保留。

集中预审另外修三组真实缺口，均在整合树补修，不改f3/3749历史：字幕source_anchor在decode后、所有图/镜像/素材校验之前统一为sourceAnchor，同值双字段可兼容，冲突/非法类型/foreign transcript或usage拒，真实导入保needsReview且SRT/VTT正式导出仍拦；重开先fresh核权限、实际用户/工作室和路由epoch，读取后复用最新同ID/branch sync与Production，保存POST未决时保当前UI稿，不自动flush/重导，普通load语义不变；完整ZIP/Copy在实际导入事务中复用当前会员有效空间及上传同锁，按workspace已用asset行＋未过期uploading/checking预留＋新增asset行字节准入，同SHA不去重，原合法幂等回放先行、满额不重复计入。HTTP素材拆为临时Stage校验/显式Publish；全部SQL语句与receipt写入成功后、Commit前且仍持quota锁才发布正式CAS/remote，配额/图/权限及Publish前SQL失败、原合法重放均不调用Publish。最终Commit失败仍可能发生在发布之后。

最后源码针对集成树的独立PostgreSQL与本机ffprobe8.1.2专项37顶层/39子例0失败0跳过，API/worker构建通过，自有测试PG已停止；含R12/R14导入交叉及新quota并发/重放/拒绝原子性回归。最终assets/data/HTTP及双构建由R14任务另一聊天在根冻结集成树只读执行，本聊天逐项核回执及2022份backend Go/SQL/OpenAPI当前hash，两阶段只改一个HTTP夹具；此前根data14/8子例与alias修补版data5/2子例+HTTP11/21子例另保其时点，不叠加充数。最终前端153文件通过/2条件skip，2276通过/3原条件skip，Store+入口69专项、studio、全tsc和2497模块Vite全部通过；前端源码/合同hash冻结不变，本次未重跑浏览器。676操作/620路径/1809schema、双TS同hash和CLI目录check保持通过，没有新增接口合同需再生。features108/87/656/256及data-home/显式路径暂存检查以实际命令为准。

原f3/3749的2218前端/7顶层11子例PG-HTTP与真实双画布/640×360/四段16秒UI是源任务对应证据，不冒充根新三修已做实页；本次结构/HTTP/Store回归不当创意质量或用户认可。物理跨机、公网、公开方法复制、智能模型剪辑、R16删除水位、全体积预检和普通Runtime交付仍待接或待验。Stage仍需临时磁盘校验，返回时仅清本次临时文件；配额拒绝保证无部分project/import/asset/Run及无新正式本地/远端对象，不能承诺过程零临时占用。准入后部分素材已发布而后续远端发布或最终Commit失败时，数据库可回滚但正式CAS/远端可能留孤儿对象，物理占用不等于数据库记账用量；本批没有完整发布预留/回收协议，不能宣称该故障边界已闭合。不能擅删可能被旧资产共享的同hash文件，Commit结果未知沿原operationId核结果，不假称跨数据库/对象存储原子事务。本机S3协议回环和远端零请求trap只证明受测路径，不当生产云存储或跨物理机验收。

额外vet=all尝试因既有story_method_source_test.go的20处外部struct非具名初始化退出1，该文件相对3df未改；日志和失败容器停止回执保留，未绕过或把全选vet记绿。代理默认compile-only虽两包输出ok，Windows临时exe清理失败仍exit1，未混计通过；根唯一test-c程序实际执行确认。quota首轮11顶层/8子例过、仅累计overflow夹具先被原有素材使用图引用校验拒绝，尚未测到预期quota分支；补完整夹具后重编同全组，原graph门禁和quota断言不降级，失败日志保留。最后正常启用Go默认vet的编译及相关PG/HTTP通过，没有-vet=off。R12提交前一次索引末尾空行被cached whitespace拦住，修为单换行后通过；手工只更新任务索引增量，旧795键均保，非全扫描。

本聊天不改共享服务/部署/生产数据库。R06另一聊天已获当前新库启用授权，随后报告外部WorkBuddy dev.mjs同时起主台导致其受控f979 API端口冲突并整组退出；该部署不能报成功。其报告现主库另有095_sandbox_python.sql/096_support_feedback.sql，与已推R14的095_creation_process出现数字前缀预约碰撞。根只读核store.go/migration_ledger.go：账以完整basename（含.sql）为key而非数字，文本去BOM/统一换行后校checksum，三份DDL对象/约束未见覆盖；不据同095推断数据损坏。096最高号不证明creation已执行，已执行文件不能改名/改账/倒迁，否则当新迁移重跑。保三原名与内容，095/096不再分配；Python与support业务/原迁移/合同测试待各自冻结后整批接，不只拷SQL或接shared活动片段。两种旧账集合升级路径与实际主库filename/checksum全量另待部署负责者验证，本轮未连共享库。最新运行源不假定仍094/f979；原shared308/MERGE保留，源码集成不当这些批次已在主台。

本批实际merge/push SHA由随后Git回读确认，不提前报告；不为写入自身SHA而改写历史。
