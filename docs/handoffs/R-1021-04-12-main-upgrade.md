# R-1021-04 / R-1021-12 主工作台恢复与 e247 升级交接

更新时间：2026-10-21 PDT。本文记录本聊天集中集成、R12唯一运行操作人的已核事实与下一步，覆盖范围不是完整聊天。与[源码兼容交接](R-1021-04-12-compatible-release.md)、[R06原主台回执](R-1021-06-main-activation-attempt.md)并读。需求五档仍由集中台账负责，本文不把准备、隔离测试或源码提交升级成主台新功能已验。

## 当前交付与负责人

**e247 API、worker和主工作台已实际上线；四项实体文字正常入口及最终增量归因已完成；消息有界专项及最后增量归因已完成。** 原229恢复是之前的阶段，随后已按精确owned身份停全组，再执行本次升级。

| 范围 | 已核状态 |
| --- | --- |
| 集中源码 | `e247986bd5d3756d46236e6e7a7d5288edb9010d` 已推 `origin/codex/emotion-message-integration`，远端回读同值；本次源码已实际用于主台API/worker；master远端及本轮最终文档另按真实Git回执记录 |
| 文档集成树 | `C:/Users/qianye/.codex/worktrees/general-creation-integration/orafo` 已快进e247；六前端源与本批真实交接由集成人统一纳入；最终交付SHA按实际Git log回读，不预写自身SHA |
| 冻结源码树 | `C:/Users/qianye/.codex/worktrees/emotion-message-integration/orafo`，保持跟踪文件clean；升级辅助与证据只在ignored `.local/message-upgrade/` |
| 唯一主台操作人 | R12“研究情绪叙事与创作模块设计”；R06已交操作窗口，本聊天负责集成和独立审查，不并发启停、主库SQL或模型调用 |
| 原共享现场 | `C:/Users/qianye/Documents/ChatGPT/orafo` 的HEAD308 / MERGE保留，不在原index完成、覆盖或重置他人合并 |

人类已有授权：本聊天“由本聊天负责整合”；R04要求继续修完消息、部署后端并完整验证且允许协调后继续；R12要求更新主工作台、保留原任务和数据并从正常入口完整验证四项。新增收费、取消/结算/释放unknown、换ID重派、自动采用与扩大首帧/成片权限不在本轮范围。

## 原229恢复：实际完成与失败留痕

主机重启后原五进程已消失，旧supervisor状态没有正常stop完成证明。恢复没有编辑旧零unknown计划以强行放行，而是新建明确保护唯一原unknown的私有维护合同、全量只读备份和独立owned组。

1. v2先启动了API，实际健康就绪，但PowerShell把TCP State序列化为数字 `2/5`，adapter误按 `Listen/Established` 字符串比较，触发 `owned_listener_missing_api`。监督器已收回全部自有进程，`pendingPids=[]`、`cleanupComplete=true`；worker和Web均未启动。这次失败和旧v2源码/计划/日志保留，不写成一次成功恢复或自动重试。
2. v3用PowerShell显式 `State.ToString()`，adapter严格拒绝数字或未知状态，并用真实Windows元数据确认69条状态均为字符串；43项纯守卫通过。另固定实际 `council-development.json` 绑定，SHA为 `32441a365c2b052515be802cab8d29e0ffe967787bdae2d3db970ddc91f29e80`，API运行源与产品团队开发目标分别校验。
3. v2启动合法改变了原报告修订/更新时间/lease元字段。重新停服全备份后，294表/402行中仅该报告raw hash变化，其余401条原行、完整DDL、费用、媒体和保护汇总精确保持；报告内容稳定投影仍为 `6f180ee815129603f7d90a885a87f29e`。没有用旧整份row hash硬套新基线或忽略整份report/document/checkpoint。
4. v3按API→保护复核→worker→保护复核→Web→保护复核真实恢复。集成人亲自只读核ready、version返回229/096/dirty=false及5173 HTML 200；R12通过IAB既有会话实际看到首页。此项证明原主台可达，不证明R12新四项或R04新消息流程已在主台走完。

v3固定计划：`maintenance/plan-ready-v3.json`，SHA `3e8374d0ab2b54c2079bbc75a70f51db725e6b1fc6c286ba7aed1ce68bb46367`。目录位于 `C:/Users/qianye/.codex/worktrees/emotion-creation-wave1/orafo/.local/emotion-main-validation/`。该时点owned run为 `9f277fa8-403a-4fa0-8b83-06cf9a9a244d`：supervisor35244、API38848、worker42240、Web8764。**这些PID仅是当时回执，不能据数字停新进程。**

原保护项保持：4 Run / 6 attempt / 6 hold / 5 usage；唯一供应商529留下的原waiting_external / unknown_outcome，无可查询provider job/request ID；45已结算、32held分开；AI和日程关闭、config4保持；generic domain outbox20条原行不清理；Runtime/Production/Community待派发0；原Temporal唯一执行、history38、无pending、原spool与tmp不存在。没有新增收费、结算、退款、重派或采用。

## e247升级包和精确差量：离线完成

e247兼容源码包含消息预约接上、原创建身份回读/CAS以及两处归档修复；原098校验和保留，113前向修无开始时间草稿归档，归档后同事务重新核未来置顶。源码专项、合同、类型/构建的分层回执见[兼容交接](R-1021-04-12-compatible-release.md)。

| 准备项 | 已核范围与边界 |
| --- | --- |
| e247发布包 | R12 `release-e247/` 共115文件，双程序和94份Git LF迁移；根逐文件hash命中，旧91迁移完整保持。API PE来源e247/dirty=false/tagged=false；worker未链接runtime buildinfo，只能以源、构建收据、程序路径与hash确认 |
| 私有Web | `web-release/frozen-v2-20261022T052631Z`，现行共享页面+R12+Council共662文件及依赖闭包已冻结。完整hash命中不代表整个Web来自e247；其混合源header仍是308/dirty，不能把API版本当整壳版本 |
| 数据差量合同 | `.local/message-upgrade/contracts/`，68项纯测试通过、零失败零跳过；没有真实SQL、HTTP、spawn或服务控制 |
| 升级runner | `.local/message-upgrade/runner/` 已形成明确draft/capture/prepare/validate/run流程，13项纯编排及文件闭包检查有离线回执；根独立复验13项编排与5046产物闭包；加68合同共81项通过。实际ready plan独立审阅后已仅执行一次，见下节 |
| 独立PG预演 | 用与API相同的 `data.Store.Migrate` 从完整备份恢复后执行94份迁移；幂等再执行无数据或结构变化。两个自有克隆均已stop，未访问主业务库或启动API/worker |

独立PG18恢复把 `community_follows` 四个隐式NOT NULL约束名恢复成suffix1。预演仅在自有clone将四个名称精确对齐，完整迁前DDL先命中原库后才执行生产迁移。第一次失败、诊断和第二次成功保留；**这四次名称对齐不是主库许可SQL**，不能在主库执行或泛放DDL变化。

冻结的独立预演入口在 `.local/message-upgrade/expected-schema/`：

| 对象 | SHA-256 |
| --- | --- |
| `expected-schema-report.json` | `a00d4e80faad4a5588c0044becc55e2b4f8534aed9a9a54429fdc08bc38d12b7` |
| `expected-contract.json` | `fe34edcf6b17e40da775b3d5056d4ed85cc37dd46141f48f161c00a2557246b3` |
| 迁前完整normalized DDL | `3174ad45777af5b46ab131517c69846fe98ed78af871ab6a2e3cd0e2aeb56d55` |
| 迁后完整normalized DDL | `256103ae7f3778291e6ee6a477c7e0ec064615047971a733f083250002da831f` |

主库升级只允许以下变化：

- 原91份加 `095_creation_process.sql`、`098_platform_message_requests.sql`、`113_platform_message_archive_time.sql`；完整94 basename与Git LF checksum每次启动前重新核，不以最大编号判迁移状态。
- 294表/402行→298表/405行：新增creation_versions、creation_shares、creation_share_commands、platform_message_requests四张空表；只新增三条schema_migrations记录，旧91条ledger行每个原hash保持，不预造新ledger的实际时间/hash。
- 原platform_messages为0行，098修复语句因此应0业务行变化。其它旧行保持；仅原报告已枚举revision/更新时间/lease元字段可变，并必须保完整内容稳定投影。新schema必须精确命中上表，不能只写“允许schemaChanged”。
- 原unknown、费用、采用、20领域outbox、原媒体及Temporal/spool保持；四类真实后台动作（热梗到期刷新、上传待清理、payload purge、sandbox stopping）零准入，Runtime/Production/Community待派发均0。

如果fresh停服备份中有合法新增业务行、旧消息或其它差异，当前402行单次合同应拒绝并重新明确范围；不得删数据、修改冻结证据或降低检查使它通过。

## e247升级：实际执行完成

R12作为唯一主服务操作人，先精确停止原229组。停止完成回执时间为2026-10-22T05:58:12.065Z，四个自有进程全部退出、pending为空。停机备份首次因四个官方CUA工具进程携带工作区路径而被误判为业务进程；保留失败记录，没有杀这些工具。新adapter-v3仅允许精确冻结的四个PID/父PID/创建时间/exe路径/exe SHA/命令SHA，仍先拒绝主监听、数据库客户端和任意不符身份；23项纯用例及14文件封审通过，不按目录泛放行。

2026-10-22T06:05:55.575Z的新停机备份成功：同一只读导出快照含294表402行、custom dump、完整schema、133媒体/92,523,027bytes及3原件对应关系。备份receipt SHA `3334da26eeb9cbaf6549e7021bb4b09668aae37b0cadcacdded2c37cf71b4b68`。目录为R12私有 `protection-stopped-v2/captures/before-e247-main-upgrade`；原文件、数据库正文和媒体不入Git。

| 实际冻结对象 | SHA-256 / 身份 |
| --- | --- |
| runner `runner-manifest-v1.json` | `c496030e589115090bf83a7d421512e967371f47d015c5bc14868a4c5a57f38f` |
| runner离线validation | `f464f0ab061fc42ec9e3bb0018b4431290bc562115b9ee607a87677fdb996eb5` |
| `main-upgrade-ready-20261022.json` | `0e225b1c859a00d15a3dd5463e311adaecef9a114c24a5e2448322dbdda3b3b0` |
| 根独立ready审阅 | 2026-10-22T06:07:46.732Z；assertPlan/verifyArtifacts、5046产物原始SHA、94迁移/662Web、新backup关联及计划前后hash通过；没有执行主库SQL或collect |
| 新owned run | `664d05ba-883f-45a6-b304-b6c7a1e97dd8`，supervisor42396、API27508、worker34184、Web31672；此为当时身份，不能只凭PID操作 |
| 实际执行结果 | `main-upgrade-explicit-20261022.stdout.log` 为 `upgraded:true`；API→完整DDL/旧行保护→worker→旧行保护→Web→旧行保护均成功，controller pin未改 |
| 实际API | `e247986bd5d3`、dirty=false、head=`113_platform_message_archive_time.sql`、price=`api-cost-2026-10-19` |
| 根独立公共HTTP | 2026-10-22T06:12:16.693Z，`/health/live`、`/health/ready`、`/health/version`及localhost5173 HTML均200；非认证业务或功能验收 |
| UI前完整只读样本 | `runtime-observation/e247-before-ui.private.json`，SHA `d75411da345c9daa6735b12c298136f7f34c480b89c359f034eac3fbf1369ea7`，由R12采集；主库完整schema精确命中独立预演，298表405行，旧数据/原unknown保护通过 |

actual state与三个`*-verified.json`位于冻结源码树 `.local/message-upgrade/runner/`。发布包115文件、94 Git LF迁移及私有Web662文件由根独立原始hash复核。私有Web为混合来源冻结快照，页面旧308/dirty标记不能当API e247版本不符，也不能声称整个UI属于e247提交。

### R12四项正常入口：实际完成

R12从既有会话正常首页→项目列表→体验工程→故事（或更多创作入口→打开剧本）→“创作意图”完成四项。可打开[主台体验工程](http://localhost:5173/#editor/2ce120fb-2de1-58cb-b80f-0683731d7caa)，URL只到工程，不保证自动重开Dialog。

- 第一专用工程手工120字含emoji，保存意图/3节拍/1揭示、只选1节拍结构审校，版本2整页刷新回读一致，原文逐字保持。
- 第二专用工程验证RAM导航恢复、双窗口旧稿连续两次CAS拒覆盖且保草稿、继续编辑/明确放弃、离开再回无旧稿；改稿失效旧锚阻止直接保存，明确重新选段后v6局部审校通过。没有新模型/媒体/费用或采用。
- 实际1280×720、390×844、320×720的情绪Dialog宽度与真正末尾已核；不当整站所有320旧顶栏已无横溢。视觉仍待用户评阅，结构审校不当语义/情绪或观众效果。
- 本轮真实来源为creative_entities的orafo-script-v1 text envelope，source.kind=entity，含emoji与多段空行，textarea规范化LF；raw CRLF字节、专用ScriptDocument多块主台路径本轮未复验，原隔离/协议证据另列。

完整[四项实际主台交接](R-1021-12-emotion-main.md)由R12冻结稿校验纳入；该稿的“根”指R12聊天主代理，集成人没有执行主SQL/服务操作。UI后样本06:16:59.824Z SHA `452374ed36348e75934fa793fc2f925dbd478ada55a51561e375e85718af954a`；差量SHA `bd2ebd5df14dad7f463981f4caa9280438c5691731723f1d0d77939c53220dad`。

405旧行在已审报告元字段稳定投影下全部保持，新增134行恰落两手工工程（59/75行）、14项目域表；22命令/22事件/22outbox逐键、hash和关联核对，现539行，领域待发布20→42，原20行完整保持，没有发布或清理。精确SQL回读JSONL SHA `1095fc5b275e2ca5a3fc23178a1117e946ac270ebf7f449b581a4796980dfc0e`；新独立归因结论SHA `5dba31e1f6f4d3439aebe6a483ce9c8323ea8df090afa39d4bf8e6d7dcc6bb2b`。原差量报告manualDeltaApproved=false原样保留，新结论单独证明归因完成；不是回写旧证据。133媒体SHA、原Run/attempt/hold/usage/余额/unknown/Temporal/采用不变。

### R04消息验收：有界完成，原费用保护已核

R04从539行基线开始完成主API44项/211请求，覆盖真实等待10.246秒的预约接替、113结束时间草稿归档、未来三置顶/归档事务回滚、原键/ID恢复与CAS、成员/异工作室及停用权限。16条API消息和2条真实UI消息，最终18条均按精确ID回读archived，审计保留。

真实页面验证create/PATCH/publish丢响应原身份恢复、刷新后恢复入口、未保存离开保稿、owner/viewer分别已读、打开不自动已读、管理确认归档及390/320长文末尾。首条create被浏览器透明同键重试，原“未实际手动恢复create”记录保留；第二专用create以成功响应截断确实进入unknown冻结，刷新后显式同键找回同ID，弥补该项，不换身份替代。85条分批已读失败后重试来自另一个无DB真实组件HTTP fixture，不当主库85条已验。

**证据边界：**5173是冻结snapshot的Vite dev；5231是同冻结源码生成的生产dist+真实8790+独立测试登录/origin，窄屏为390/320 iframe。不是原5173既有owner会话、实体手机或本轮窄屏编辑器全链。用户视觉认可仍待做。所有者可从主台侧栏“消息”或`#messages`进入；本次源码追补包括真实宿主绑定，但不靠这些专项把全部普通细项统一升档。

最终保护原始comparison仍为false，因billing_grants真实14→16，未改原回执或删账消差。新增两行都属于专用fixture工作室，source=allowance、order_id=NULL：daily25/period20261022，starts是上海日界；trial3000/period0、06:25:23.22475Z起七天。正常App首GET billing完成于06:25:23.240Z；已核e247 `BillingAccount→ensureAllowances`按workspace唯一键只INSERT的既有规则。grant无created_at，不把daily日界伪作插入时间，也不只靠GET日志推断因果。

以R12最终全行样本（SHA452374…954a）同算法`md5(to_jsonb(row)::text)`逐原key桥接：原14grant、6hold、7hold_slice、5usage、4Run、6attempt全同，无新增收费执行；原余额2402948、held32/settled45与原unknown身份状态保持。其它10保护表（含项目/资产/事件/outbox）count+整表聚合及94迁移相同。新3025是测试工作室allowance积分，不是付费消费；全库不是零变化。这些独立查询不当全库同事务快照、媒体全量或供应商状态的新证明。 集成人另核同算法审计代码、baseline SHA与冻结结果；审计JSON未保存全部current14行key/hash数组，因此不能仅凭该JSON再独立重算旧14行，不能称集成人亲自查库重验。

- 完整[消息部署与验证交接](R-1021-04-message-main.md)已按冻结原稿SHA `e9096e6284949b3211846fc6c7798f3b2682f8e7d4976d7bc07d5415fb23a609`纳入。
- 最终11项证据集合SHA `657ae8718ba93f57e74811e9c6fbc56746e82d0737bf544ddbcdd0fabb87b061`；原件位于R04任务目录，不进Git。
- 新归因收据SHA `144548128122c9d657184ec86f6599ba99f841d01954c5ed8f3e2f83912e05d1`；逐原行费用审计SHA `c6a5c028b9f24d786269d68723e46f11f1d3e7600ed8774d9efe2efab3f29839`；真实页面收据SHA `60243a7cd3f7971eea95802c417138dbfcdd9b838e1d5a308e862b8c28a86c06`。
- R04已按fresh身份停自有5231/5227 helper并释放写窗，主5173/8790保持原owned身份和e247/113健康；集成人没有操作主服务。

### R04前端源码追补：本次集中提交范围

独立核对发现e247已提交后端，实际冻结运行的消息新前端尚未完整入Git。本次从已核Web manifest原字节补四件：`web/components/platform-messages.tsx`、`platform-messages.css`、`web/lib/orafo/messages.ts`及`messages.test.ts`，均逐bytes/raw SHA命中冻结输入；Git LF hash另列在本机ignored `frontend-inputs.json`，不是把全部混合Web报为同一提交。

同时只窄补`web/app/page.tsx`唯一消息调用的workspace:user `key`/`namespace`，避免原请求journal因缺namespace失去刷新持久恢复或身份隔离。去掉两props后冻结调用行与原canonical整行精确相同才应用；没有整页覆盖。另复用冻结的8行`web/app/workspace-reading.css`（原SHA `60f9664b47a464b1329e7104511d7960e597b436946df8fe530c38ea0d0cfdd7`），只对messages启用手机顶栏收缩，不顺带启用其它五页。除这些六路径，不收其它账户/存储/帮助/侧栏WIP；已有HTTP、模型目录、AlertDialog和MarkdownContent运行依赖足够。

最终canonical离线整web类型、三文件39项消息/Markdown专项和2498模块Vite均通过，无跳过；构建大chunk警告保留。未重启或更换活服务，冻结e247源码树保持clean。此检查只证明源码集成与编译，不替代上述实际运行/GUI/额度归因，也不宣称canonical全部外壳与混合冻结Web字节相同。

### 当前组停止身份

只有R12可依据fresh身份核验后请求本owned组停止。state为冻结源码树 `.local/message-upgrade/runner/owned-upgrade-664d05ba-883f-45a6-b304-b6c7a1e97dd8.json`，stopFile从该state读取，要求runId与上表planSHA同时匹配，使用独占新建marker。写入成功只代表请求停止，仍须核完整进程身份、pending为空、真实端口和停止完成回执；不复用旧229 marker或裸PID盲停。本聊天未执行主服务启停。

## 停止、重启和自动启动边界

共享 `.local/dev-runtime-controller.json` 仍指向旧229零unknown计划，未改。即使e247升级成功，也不能把旧默认 `npm run dev` 当94库的安全恢复入口。本升级plan仅处理一次91→94；已经94、有新表业务行、升级中断或主机再次重启，都不能拿它当restart计划。

当前没有实现自动启动、开机恢复或新的94库维护恢复合同。需要重启时须先保新现状和原未知，重新冻结94迁移、当前完整数据/媒体与实际程序，再形成并审新的恢复合同；本文不提供一条会重复升级或套旧基线的假安全重启命令。不得降库、复用旧PID盲停或用退款/取消/重派释放维护窗口。

e247升级已完成；R12实体文字真实页面/134增量与R04有界消息专项/费用增量归因均已完成，Git集中交付另核。R06恢复文档的本地提交e73曾被Gitee1033.254MB>1024MB实际拒绝，根已只消费两文件事实；e247源码任务分支此前推送成功。后续正常push如仍被拒，保本地提交并记录，不自动GC、删远程历史或把本地提交称为另一台可拉取。

## 最终集中交付

本轮在general-creation-integration树集中六前端源/测试、三份主台任务交接与权威进度记录；运行e247树、原共享工作区、媒体/数据库/凭据/证据和独立仓库均不暂存。源码进度不因文档/测试数量升档；通用创作R13的24模块/73操作/41任务/12迁移包仍只定规则、新规格待评阅。

最终提交前运行对应前端39专项/整web类型/2498模块Vite、进度build/check、显式暂存diff及home-data检查；后端此前43顶层/44子例、完整CLI166过/4原条件skip等历史通过范围不改成整仓全绿。提交身份沿用户已确认skymirrora <hrqqianye@163.com>，仅命令参数，不改全局配置。最终Git SHA在提交后由实际Git回读/交付消息报告，不为将自身SHA塞回同一提交而再push。

远端普通master推送只尝试一次；已有Gitee容量实际拒绝的外部条件，若本次仍被拒保留本地commit/worktree并如实报告，不重试强推、GC、删历史或搬运行数据。不能把先前e247任务分支成功当本轮新前端/文档已同步。

最后只读Git观察：原共享目录已由外部推进至`384f300dd7c32ea09f0e4b4ce9301e146d8e797d`（父3084228，消息“Land the sandbox, workspace and collaboration work of this round.”），MERGE_HEAD现已不存在；本聊天没有执行该目录的commit/合并/重置或清理，不认定变化由谁操作，也未把这个未经本批审阅的新提交暗中合入。前文308/MERGE为更早恢复/验收时点的历史事实，不能再当最新现场。最后fetch远端master仍f0ef；本批只在独立canonical提交并正常FF推送已审链，不移动或覆盖原本地master384。
