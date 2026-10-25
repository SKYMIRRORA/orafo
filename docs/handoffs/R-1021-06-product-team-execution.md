# R-1021-06 产品团队开发执行交接

## 2026-10-25 PDT：同身份多Council实例的人工输入并发补验

根集成后只读复核发现 `web/app/page.tsx` 的帮助journey可保留origin/target两个developer frame：其Activity保持visible，以display/inert隐藏，不能假设只有一个Council活实例。独立修复树 `council-draft-concurrency/orafo`，分支 `codex/council-draft-concurrency-20261025`，基线根 `03632ac7`；不改社区、DeveloperCenter fresh核权、旧Council权限、后端/迁移或中央六账/生成物。

补了两个先红后绿的双Session反例：B已订阅时收不到A编辑通知；A旧edit/cancel/ACK可覆盖或删除B明确恢复后继续输入的新版本。现同完整verified scope共享journal的稳定元数据snapshot与通知，正文仍只有人工输入。每实例仅在本人成功编辑或原授权GET之后显式read取得当前version；收到元数据通知不获得覆盖/取消权。edit、取消和ACK清理都核本人持有的version，保存仅捕获本人ownedVersion；旧指针不能覆/删其它实例的新输入，也不能在其它实例取消后自动复活旧记录。用户明确重新打开无待恢复输入的行动后，才重置本实例旧指针。旧框出现本页输入版本冲突时保留当前文本、明确提示并禁存，不吞错或恢复旧权限。

本窄修相关6文件74项PASS（其中草稿7项）；完整tsc及标准Vite构建2728模块PASS，home-data和暂存diff检查通过。红例/最终专项与构建原日志留本树 `.local/council-draft-concurrency/`。本补验未运行浏览器、未启动静态/API/worker或使用PG，不把前批9项App回执冒称本delta新UI验收。只改草稿实现、Council接线、专项与本固定交接；根可合后串行复跑原9项App（尤其focus恢复）。

## 2026-10-25 PDT：总交接第22项只读历史与未发送输入收口

来源为用户对总交接的「所有任务完成、优化到最好、全权处理」及「继续」，本段只记录本批Council零费用闭环，不冒充总交接全部完成。独立树 `C:/Users/qianye/.codex/worktrees/unfinished-council-history/orafo`，分支 `codex/unfinished-council-history-20261025`，冻结基线 `e3bf9c9d`。全局六账、Wolf与生成合同由根集成人统一，本树不改。以下新增进度不改写下文历史时点。

### 已实现与使用

- 普通App `#developer/council` 的当前行动、跨日报接续快照及综合修订前 `repairReviews[].previousActions` 均可展开完整已存 `history[]`，按原数组顺序展示 `from/to/verification/actorId/changedAt`；相同时间不合并、不截条数。缺失历史明确「未记录」，不根据当前状态补造事件。后端已有字段、原GET和OpenAPI schema足够，本批不加迁移、不改后端产品接口。
- 接续行动明确标为「当时接续的历史快照」，不会被当作原行动当前状态。明确点击「读取原日报中的这项行动」或「读取这项历史行动的原记录」才GET原日报，按原report/action编号查当前行动或原修订前记录；找不到明确缺失，不替换成另一行动。独立只读对话框展示原日报摘要与该行动完整记录，返回保留当前所选报告、未发送输入、原DOM及选区；关闭、后发先回、账号/完整cache scope变化及401/403均阻止旧正文迟回覆盖。只读框没有提交决定、修订、Run或模型入口。
- 实测发现原DeveloperCenter窗口focus重新核权会 `setCheck(null)` 卸载Council，旧编辑框未发送输入丢失。本批保留该fresh权限闸与卸载；仅将人工真正改过的说明/拟选状态、原report/action ID及CAS修订号置于**本页面RAM**。不缓存服务器报告正文、初始决定说明、旧审批或执行授权；完整已核 `authorityId/dataEpoch/workspaceId/actorId/accessEpoch` 与当前会话代数隔离读写。重新核权只显示原ID/版本元数据，用户明确点「核对原记录并恢复输入」，再经原GET与原action核对后恢复人工字段。旧CAS基线保持，服务器已变化则保存禁用，不能覆盖新决定。旧A回调不能写B或删新输入。明确取消才清该草稿，正常卸载不清；刷新/关闭页面会丢失RAM，不称持久或跨设备草稿。
- 普通30秒后台GET更新不会再自动关闭当前编辑框；版本/操作变化时保留输入、展示核对提示并禁用保存。既有人工保存仍走原CAS接口，本轮验收没有发送PATCH/POST、修改状态/审批、派模型、重新派发unknown、启动API/worker或产生费用。

### 实际验证与边界

| 检查 | 本批实际结果 |
| --- | --- |
| 真实PG + httptest | 新 `TestCouncilActionHistoryOriginalGETPreservesCompleteEventsAndAuthority` 1顶层PASS、无skip，3.62s（包9.104s）。专用schema与真实SQL种入70条同时间/CRLF/Unicode事件，反复原GET后逐条一致，缺失历史未补造；原document字节投影及Run/attempt/outbox/commands计数不变。MaxConns=1可完成，no-store、匿名401、他工作室404、owner撤权403、旧Principal重新核会员均实测。只是测试数据，非用户真实历史或模型质量。 |
| 前端相关专项 | 6文件72项PASS，包括完整历史、修订前历史只读、原ID/乱序/关闭/撤权、纯人工字段与完整scope隔离、旧ACK不删新输入；全量tsc及标准生产构建PASS，2728模块，保留既有大chunk警告。末次专项曾从仓库根误启动导致alias解析失败，随后从web正确目录重跑72项PASS；失败日志保留。 |
| 普通App静态GET | 可复跑 `e2e/council-history.spec.ts` +专用config，最终9项PASS（21.7s），实际App整壳 `#developer/council`，严格GET fixture；1280×900、390×844、320×650核70条末尾、历史窗口/三按钮几何与返回原DOM/7..19选区。Playwright clock明确推进真实30秒轮询；另有真实focus事件核权卸载/明确恢复及旧CAS禁存、账号切换、authority/access变化、历史和草稿恢复GET晚回。全部写请求/未处理路由/pageerror/外部导航/弹窗0；正例consoleerror0，故意403仅保留一条Chrome原生403资源日志，不吞错。此为普通App GET夹具，不是共享业务HTTP部署或真实模型验收。 |
| 失败反例 | 初轮focus导致旧编辑DOM卸载并超时的红例保留；随后临时仅移除人工输入RAM记录回调再跑focus，恢复入口缺失而明确FAIL，最后原源码逐字恢复并全9项PASS。定时器用例未被用作替代focus通过。320px最初三按钮挤出屏幕已以footer换行/历史按钮独占一行修复，末次实际截图与几何通过。 |

原始本机证据位于本树 `.local/council-history/`：`pg-initial.jsonl`、`web-delivery-correct.log`、`build-delivery-scope.log`、`browser-delivery-scope.log`、`browser-initial.log`、`focus-negative.log`；最终浏览器JSON/原记录及编辑框截图在 `browser-delivery/`。这些运行产物不入Git，复跑源在上述e2e及相关Go/Vitest文件。浏览器正例并未读取剪贴板，也未启动持久API服务。

PG只在根与models明确出借的55440独占时段使用，完成后已核非系统schema0/其他连接0并明确交还；当前使用权不属于本树，复跑前须重新协调或自备专用测试库，不能直接抢共享库。静态Vite只用本树5198，交付前停止并核无监听。主分支整合、全局投影与共享部署由根集成人完成；本批不宣称共享部署、真实用户视觉认可、真实讨论质量、自动外部监测或总交接其它未实施能力已完成。

### 复跑入口

1. 先按根CONTRIBUTING/OpenWolf接手并确认测试库独占。使用现有Go工具链，在backend设置 `ORAFO_TEST_DATABASE_URL` 为专用库连接串，运行 `go test ./internal/httpapi -run '^TestCouncilActionHistoryOriginalGETPreservesCompleteEventsAndAuthority$' -count=1 -p=1 -parallel=1 -timeout=90s -json`；未配库会skip，不能据此写通过。
2. 在web运行 `node ../node_modules/vitest/vitest.mjs run lib/orafo/council.test.ts lib/orafo/council-render.test.ts lib/orafo/council-observation.test.ts lib/orafo/council-generated.test.ts lib/orafo/council-action-history.test.ts lib/orafo/council-action-draft.test.ts`，再 `npm run build`。
3. 单独终端在web以 `ORAFO_DEV_AUTO_LOGIN=false`、`ORAFO_API_TARGET=http://127.0.0.1:1` 启动Vite `--host 127.0.0.1 --port 5198 --strictPort`（仅静态App）。仓库根设置 `ORAFO_HISTORY_TEST_URL=http://127.0.0.1:5198`、`ORAFO_HELP_EVIDENCE=.local/council-history/browser-delivery` 及本机Chrome可执行路径 `ORAFO_TEST_BROWSER`，运行 `node node_modules/@playwright/test/cli.js test --config e2e/council-history.config.ts`。所有业务API由严格GET fixture拦截，未知路由继续失败；完成后停止自己的静态进程。


## 2026-10-21 PDT 后续实际状态与兼容候选

下文45路径/667合同仅为首轮准备时点。R06最终运行源码229、91迁移和主台保存/刷新回读随后已核；其一次获批试跑在529处保原unknown与held，最终文档提交c4d0e0e912941c35b7eeece46d0eb5398a2b94f5留有完整回执。本轮不把该21项文档或799启动适配未经合并地当本分支源码。此后OS于2026-10-21 20:52:57 PDT重启，旧五PID不在，旧状态不是正常stop回执；R12现唯一恢复操作人，先审新维护合同恢复原229/91迁移与现行UI，不复用零unknown旧计划、不等新功能或未知最终结算。

根新候选基线9920（229与f0普通合并，106路径/1724运行输入）现另接消息后端并补113，684操作/626路径/1822schema；验证和待部署边界见[兼容批次交接](R-1021-04-12-compatible-release.md)。该源码、独立PG与构建结果不代替主台恢复或升级回执；03:33保护数值仍是历史时点。


## 目标、来源和分工

2026-10-21，本轮对话摘要，非全文导出。用户先问「产品团队设计的怎么样 好像还没起作用」，核查发现只有名册与讨论；随后明确要求继续实现真实改代码、检查、跨日报续做和设置修复。沿R-1021-06，不另造编号、不标改口。

根代理负责编排、Runtime准入、默认固定检查和集成；子代理分别实现前端与合同、`productdev` 执行器、行动执行数据。最新工作树为 `C:/Users/qianye/.codex/worktrees/product-team-execution/orafo`，分支 `codex/product-team-execution`，基于 `origin/master` 的 `8d0e680b`，仅本任务来源。共同规则见 [CONTRIBUTING](../../CONTRIBUTING.md)。

## 实施与权限

代码与使用入口详见[实施记录](../design/2026-10-21-product-team-execution.md)。新v3只读工具、21/44与执行27/50调用档、最高64、真实开发Run、源码摘要/已投喂片段、局部补丁、独立工作树、匹配检查、真实回执、原行动跨日和公开投影已接线。

未启动真实收费模型、保存主工作室新额度、替换共享API/worker或合入执行副本。旧报告、Run、unknown及原费用/采用/首帧/交付门禁不扩。

## 验证

六组后端回归、最后追加的超期恢复专项和API/worker构建均通过。本轮使用独立PG与HTTP回环，不以夹具推断真实商业模型质量。

| 检查 | 实际范围与结果 |
| --- | --- |
| 前端 | 新树59专项、全量类型检查、2481模块隔离构建已通过；含当前原行动暂缓/继续与受限表单。实际浏览器未验 |
| 执行器 | 真实Windows Git/检查子进程、CAS/脏目标/越界、同ID、unknown、语法正反例、检查覆盖与检查间暂停专项通过 |
| Council/Runtime/数据/API | 最终internal/council全部、data的Council/ProductTeam、harness的Council、httpapi的Council、cmd/api的Council和productdev全部回归通过；API/worker均构建成功。包括21步整链、中断/Paused同Run恢复、并发resume/ApplyInputs、暂缓后同scheduler继续、跨日先旧行动、unknown停止和HTTP设置/隐私 |
| 合同 | OpenAPI与仅Council生成类型、脱敏复制/生成一致性专项通过；非Council类型保持基线 |
| 全量CLI目录 | 基线八条drama-agents路由缺OpenAPI，生成被拦；未改校验器或自动补造合同 |
| 需求投影/数据留家 | features build/check通过：107模块/范围、86现行需求、645操作细项、245关系；既有47历史未关联、27父档/18细项待核定仍保留。56个精确任务路径暂存后，data:home:check和cached diff检查通过，无秘密/运行数据/测试产物入库 |

最后期限补验没有另存独立run日志，原工具回执在子代理 `product_executor` 的聊天 `01a1600b-867f-7502-bd18-c9807f609bc6`：harness恢复组/八类拒绝/老化期限为session `90162`，最终chunk `38b36f`、exit0（期限3.28s、负例28.16s；中间chunk `169129`为正常恢复4.00s，启动 `7e1a79`）；controller期限反例及原完整整链为session `55085`，最终chunk `3e204d`、exit0（期限3.13s、整链5.62s，启动 `ab3abf`）。本聊天 `01a15ffd-fec0-7a10-b632-660b94b4c89d` 的chunk `018958`是最新API/worker构建exit0。早于Expired补丁的21:39六组JSON只证明当时版本，7.36s整链也是早版，均不代最后期限回执。以上为工具定位及摘要，原工具记录不随Git自动迁移，不冒充完整日志。

## 测试环境和发生过的问题

- Go工具链位于本机缓存 `C:/Users/qianye/.cache/orafo-tools/go1.26.4/go/bin/go.exe`，官方归档SHA已核。不是入库运行数据。当前工具PATH缺npm，用对应Node脚本本体验证。
- 首个独立PG `orafo-product-team-test-20261021` 原端口55436停止后被Windows拒绝重绑。已核专属label及持久卷，改用同一专属卷的 `orafo-product-team-test-20261021-port2` / 127.0.0.1:19036。连接串只在本树 `.local/product-team-test-pg.json`；不进Git，不触碰共享55432。
- 最终全部回归后已再次核专属label并停止port2测试容器，持久卷保留，共享服务未起停。
- Windows偶发已退出测试exe仍被文件锁占用，使go清理返回1。改为唯一文件名的 `go test -c` 后从包目录运行测试二进制，保存实际exit；不能把清理失败报成断言通过的最终exit0。
- 修正新测试中的旧时区日期比较与历史fixture租约时点；不修改真实报告日期。保存回执仅对修订冲突回读重试，其他存储故障保留原Run给重启恢复。
- 只读审核指出并修复检查不匹配、节选整文件覆盖、长日志和行动暂停四项问题；最终完整相关包回归已覆盖最后变动。
- 最后审核再发现未派发Run被门禁置Paused后重开只回读会卡死，以及恢复信号与工作线程并发可误收blocked。专用同ID恢复已补，六个并发恢复、Queued/Running/Succeeded幂等回读、八类拒绝和真实Paused整链通过；owner暂缓保持原scheduler，恢复accepted仍沿原Run，不封完成。前端新增SSR断言曾因测试正则转义解析失败，改字面markup断言后59项通过；测试启动目录users不存在已按包cwd纠正，不改迁移。
- 集中复核追加原300秒墙钟边界：复用Repo.Expired，超期原Run不写恢复input/outbox，保原CreatedAt/预算/身份并收blocked；unknown优先原身份核对，不延时或借次日绕过。老化CreatedAt真实PG反例、controller超期反例及原完整Paused整链通过，API/worker按最新业务源码重新构建exit0。新controller测试首跑因夹具未刷新Save后的revision未进入develop，已读新快照纠正；额外API定向测试断言输出ok但Windows temp exe清理exit1，保留该失败事实，不替代根的exit0构建与先前相关包通过记录。

## Git及原目录现场

开发初期在原目录已有大量其他修改和暂存，之后基线/暂存恢复使先前已验的前端改动不再存在。本轮保全源码并迁到独立管理树，重新恢复前端和重新验证；不把旧树结果冒充新树结果。

原目录 `C:/Users/qianye/Documents/ChatGPT/orafo` 仍可能留本任务早期后台片段与其他任务内容，不能整体提交或部署。根代理一次过宽的go fmt触及了原目录中一些其他Go文件的格式，未将这些无关文件带入本任务树或提交，也未用checkout清除别人的内容；原目录处置由唯一Git集成人按当前diff核对。新树仅复制明确R06路径；无关源文件未带入。

已向创作过程任务及唯一集成人说明本分支、源码范围、原目录片段和无共享部署，后续串行合入。56个精确任务路径已审阅暂存；首次commit被Git的 `Author identity unknown` 拒绝，新树和原目录均无user.name/user.email，保留索引与现场，未改config或重置。

其后已核实集中集成聊天的直接人类授权：聊天 `01a15f35-f658-7be1-84d6-5c38f2f7acc8`，turn `01a15fed-ffac-7f73-873a-b2a4744b565a`，questionItem `call_ce3ca6aa8e3041c5b92c23e9c39756c2`，人类回执 `01a16012-e468-7bd3-8fc1-1cb3126be21a` 对「最终集成提交是否沿用skymirrora <hrqqianye@163.com>，只用于本次命令、不修改全局配置」明确选择「沿用该身份（推荐）」。这是已读到的用户原回执，不是从历史作者猜身份。

用户在本聊天再次「继续」后，本聊天先告知集成人接回任务分支commit/push，确认HEAD仍8d0e680b、暂存tree仍60ab3bc40e8b951fdf5e49a3c128342c5a52e2d1，再用已批准命令级身份实际提交56路径。源码提交为 **64018676939dc3541373999f81f90de689b7a15f**，已成功推送 `origin/codex/product-team-execution`，ls-remote回读同SHA；commit内容与冻结tree逐字无差异。Git配置未改，原共享目录与未知运行未动。后续主分支合入与全局并账仍唯一集成人负责，不再次抢写master。Gitee本次推送成功，同时提示既有仓库超过80%配额（约997MB）；未改写历史或夹带清理。此后仅追加交付回执，业务源码冻结。

## 接续

1. 核对本分支交付提交，串行合入；不要用原目录早期片段代替。
2. 按原共享服务规则更新必要API/worker并保护在途原Run及账本，再只读回查原工作室绑定和能力。
3. 所有者明确保存档位/开发开关/上限后才开始实际收费讨论。商业模型内容质量和真实桌面/手机入口另验。
4. 每条成功执行保留工作树、差异与检查，人工评阅后决定合入；unknown只核原ID，不以新日报绕过。


## 集中合并复验（2026-10-21）

R06集中合并验证：固定任务902ee4fb（源码64018676）已按历史普通合并至本集成树，集中六账按字段保留R07/R16/R17，14细项为8库里有/4有边界/2只定规则，锚点按实际正文更新。全web类型检查及2481模块Vite、59/59专项0失败0跳过通过，原council229类型错已消除；首轮生成未完成导致2项失败保留，再生后同范围通过。根HTTP13组/79子例、API/worker构建、CLI29项通过，接口实际注册660/文档660，605路径/1800schema，双TS及CLI重新生成。features108模块/87需求/656细项/256关系及数据留家/暂存检查另以实际命令确认。无数据库/模型/媒体制作、共享服务或部署操作；主工作室当前运行目标差异由R06所有者另查，不能将源码合并当原线上运行接续。R12保稿补丁、R14/R15固定793随后串行处理，原shared308/MERGE保留。

前文CLI全量被八条drama路由拦住为任务分支当时结果，历史失败保留；集中树R07 d7ef8307已补齐，当前以本段及根交接复验为准。原专项数据库/HTTP回环与期限恢复证据仍对应640源码时点，本次没有重跑真实PG整链；不会以编译或合同测试替代该证据。

## 后续当前新库启用授权（不改写上文历史）

用户已明确授权使用当前新库启用产品团队主台，旧任务恢复单列未验。实施先采用最低值日开发档（v3、execution=true、27次、每次1500输出token），模型讨论与每日调度均关闭；部署和主台保存回读准备中，尚未部署；operator绑定文件已写，服务能力回读待重启后核对。新收费须先核实际模型、价目与本轮范围并获批准，不能因27次或输出token上限推断货币硬预算。 当前新库与旧工作室/昨天任务恢复分开，实际回执见[本轮启用交接](R-1021-06-main-activation.md)。本段仅授权与准备，不称部署或保存已完成。

## 后续兼容新库准备（2026-10-22 UTC）

2026-10-22 UTC首轮受控启用因外部WorkBuddy并行起共享服务抢8790而失败，本轮监督器fail-closed全停；外部已执行095sandbox/096support，旧094 guard失效。现从308基线、ce85准备版和shared真实差异冻结兼容源码，根已apply45路径，保R06最终29保护路径及price等master；667合同/CLI29和web类型已过，最终SHA、Go/PG及stamp程序/再次部署待根，仍准备中、未启用。 旧任务恢复仍单列未验，主台真实设置和新模型调用未完成；具体首轮失败、来源与兼容冻结见[主台交接](R-1021-06-main-activation.md)。本段不将本地兼容整合当新功能实施，后续终态由根在原task另记，不再回写届时锁定runtime。
