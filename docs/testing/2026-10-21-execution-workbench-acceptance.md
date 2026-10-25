# R-1018-12 后续执行工作台验收

2026-10-22，America/Los_Angeles。最终结果以[本轮交接](../handoffs/R-1018-12-workspace-browser-collaboration.md)及本机冻结证据为准；文件名2026-10-21为最初建档日期。

用户要求联网浏览、持久工作区和多智能体真正接入项目，不能停在首批。本轮实现W3/W4/W5；W6登录/发布/购买/凭据效果、真实收费、共享主服务部署和采用权限保持原门槛。

## 验收对象与独立性

Python实际计算由独立8814的gVisor/runsc执行。网页由8816的Broker经证书验证DNS-over-TLS解析、地址检查、IP固定及HTTPS读取后，在独立无网Chromium容器生成真实DOM、正文与PNG；该容器隔离不冒充浏览器已在gVisor运行。

协作仍用现有Production/Creative/Gateway/Meter、task/generation与候选主权，研究员、分析员和独立审阅者分别走模型请求与工具循环。验收的模型端是显式本地HTTP协议夹具，不联商业供应商；工具必须读取真实8814/8816原Run及实际字节。夹具通过只证明编排、恢复和回执合同，不能证明商业内容质量。

测试记录分开，不将顶层与子例、专项与整链、旧证据与新版本计数相加。旧首批8798/8812与共享5173/8790不由本轮更新。

## 已完成的专项与链路

| 层 | 已核对范围 | 证据与边界 |
| --- | --- | --- |
| W3工作区 | 31项，含真实mTLS/runsc检查点读入、成功保存后的新owner租约移交、restore后的新任务、旧epoch真实成功但零artifact发布、CAS、撤源、损坏/过期与保留期清payload | `evidence/sandbox-extended-20261021/workspace-receipt.json`；31项零失败零跳过 |
| 扩展Python数据面 | 21项，含旧profile契约、只读workspace、原operation幂等、mTLS拒绝与独立输出验证 | 同上回执；零失败零跳过，不代替旧媒体profile当前实跑 |
| W4浏览器 | 公开两页真实DNS/TLS→Broker→Chromium；HTML/DOM/正文/PNG、敌意JS不执行、子资源阻断，URL/IP/DNS混合答案/重定向/协议/重启unknown反例 | `evidence/webread-20261021`与webread专项；最终profile及服务源码由交接固定 |
| 真实业务W3/W4 | API→Temporal→独立mTLS：41保存→新Run读取42→恢复41→新Run再次42；两URL共九资源逐字节SHA/MIME、原ID回读无新派单 | `evidence/execution-workbench-chain-20261021/summary-1792640842803.json`为第一独立库；后续发生外部容器退出，新库重验另记，不能冒充原库恢复 |
| W5编排专项 | 三岗六次本地HTTP模型请求及回执交接、局部返工、finish保留候选、报价/范围/预算、并发单派、原Run恢复、源失效、准入outbox崩溃和取消晚回执 | `collaboration_test.go`、`collaboration_controls_test.go`；首轮8顶层与12边界子例，不冒充实际工具整链最终通过 |
| 前端Python兼容 | 80项，新增optional workspace/epoch/manifest与实际contextInputs核对、撤源隐藏；旧请求不变 | 真实页面验收另记；不能由静态组件或类型通过推定UI通过 |
| 页面恢复与构建 | execution-workbench37、Python80、runtime分页5共122项通过；原sandbox-inspection24项另跑通过。整仓tsc与Vite2525模块通过，构建后仅增测试未改应用源 | evidence/sandbox-extended-20261021/frontend-refresh-recovery-*；prepare成功/lease成功后的刷新恢复、双标签页同ID防重、404/409/410保留原ID，无隐式重新报价 |
| 真实页面W3/W4 | 当前v2库，41→42→恢复41→42、三原Run dispatch1；新公开网页原Run五资源核验，报告实际下载1530字节SHA对库，刷新回读；桌面1280、320×640、390×480短屏无横溢，44px键盘焦点可达 | evidence/execution-workbench-ui-20261022；独立5194/API8808，未冒充共享主台 |
| W5真实六组 | 三岗6模型请求、真网页/检查点42/真实Python43；返工只analyst/reviewer、共10请求；call3阻第四次，token1024零外发，真实15秒Python取消/停止证明，来源/Take/资产不变 | evidence/execution-collaboration-controls-20261021/summary-1792728838038.json；模型是本地HTTP协议夹具，工具是真实数据面 |
| 重启无spool恢复 | response_received先落PG；移走精确analyst step0001原spool并留备份，重启唯一自有worker，保同原plan/Run/child/op，dispatch1，共6模型请求，显式finish | evidence/execution-collaboration-recovery-20261022/summary-1792729346262.json通过；先前180秒等待不够旧Activity四分钟超时的失败summary-1792729284547.json保留，随后仅resume-plan原ID，非新准入 |
| 负例回归 | 四包Collaboration/ExecutionTool/Workbench/Sandbox/Capacity通过；新容量五子例与错误operation/hash/profile/无真实停止证明反例；过期测试订阅拒准入、0Run/0外发 | evidence/execution-collaboration-final-20261022/handoff.md及W4专项；不同测试层不相加或冒称整仓测试全绿 |
| 最终冻结六组 | build1792730744244：真实三岗六请求→仅analyst/reviewer返工十请求→明确finish；calls/tokens、实际Python在途暂停取消、来源不变和dispatch≤1均通过 | evidence/execution-collaboration-controls-20261021/summary-1792730854121.json；原过期d9与新66bda852明确分开，未冒原计划恢复 |
| 最终四包 | harness39顶层+114子例、data7+12、httpapi5、workflows3，共54顶层/126子例，0失败/跳过 | evidence/execution-collaboration-final-20261022/go-regression-final.jsonl；含W3/W4明确Start前阻断、W5transient/Queued孤儿/unproven返工门禁，非整仓测试 |
| 最终64KiB页面 | 新报价3504→三岗6调用→显式存43/恢复42→仅分析/审阅返工总10调用→明确finish→完整刷新同计划；五候选/十三回执、原网页不重派，两Python各dispatch1/真实43同SHA；终态控件禁用而新准备可用 | evidence/execution-workbench-ui-20261022/receipt.json及database-after-refresh.json；plan647a31e2，原种子Take1/asset1保持、当前非终态0。1280/320/390短屏无横溢，44px焦点可见 |
| 最终前端 | 132专项通过；终态控件低影响收口后实际UI、最终tsc与Vite2525模块通过，collaboration组件SHA df009310…9034e | frontend-64k-role-runs-*与frontend-terminal-receipt-final.json；132在最后控件改动前跑，不宣称最后改动后又重跑132 |

## 与研究24项的覆盖对应

[原规格](../design/2026-10-21-sandbox-agent-research/acceptance-cases.json)仍全部保留`planned_not_run`，避免把一个近似场景等同完整故障集合。下表记录本批局部覆盖，未覆盖项保持未验。

| 用例 | 本批覆盖 | 尚未覆盖 |
| --- | --- | --- |
| E01旧契约 | 旧Python/媒体JSON和输出权限的Go/HTTP回归，旧媒体不能带代码/workspace | 原库历史媒体Run和当前旧媒体真实profile未重跑 |
| E02幂等/丢响应 | 原ID/载荷冲突、并发准入、服务journal、工作区command回执、协作本地准入outbox | 不扩为所有连接器的重放保证 |
| E03隔离 | 真实runsc计算及网络、挂载、凭据、身份反例；真实浏览容器无网无脚本 | 浏览器不在gVisor，任意代码/任意网络不开放 |
| E04资源 | 当前Python内存/PID/目录/输出/日志上限与受限浏览器页面/时限专项 | 原规格全部主机计数及每个io.Copy变体未逐项重做 |
| E05初始化崩溃 | daemon强杀/重启原操作与本轮已列真实点 | watchdog-ready前后全部初始化切点仍未逐一全覆盖 |
| E06旧epoch | 旧writer发送/发布拒绝，真实guest成功但无旧epoch产物，写租约移交/CAS | 凭据grant/外部已受理效果与跨机器接管未做 |
| E07产物 | 独立封存、类型/字节/SHA、额外文件/链接/不安全输出验证 | 任意归档展开能力未开放 |
| E08授权 | 原素材代次与cp来源继承、撤源拒发/发布/读，作者工程分支隔离 | 全部外部连接器的grant版本未做 |
| E09前端乱序 | 旧Python的撤源锁存、异步选择、结果隐藏及新增cp读取检查 | 新三工具真实页面乱序与低权限最终结果见交接，未验前不推定 |
| E10出口 | HTTPS/规范URL、私网/元数据/混合DNS/IP重绑定与逐跳显式目标检查 | 泛化网络代理和任意端口未开放 |
| E11同域泄露 | 只允许显式公开GET，无cookie/上传/body；子资源全阻断 | 双账号登录上传场景属于W6未实现 |
| E12浏览器凭据 | 无登录状态，浏览器不挂宿主目录/用户Chrome，导出仅固定资源 | vault、双账号storageState和已登录checkpoint未做 |
| E13动作批准 | 网页仅只读；Python/协作冻结代码、来源、报价与版本 | 人工接管后外部网页动作批准未做 |
| E14外部效果 | 原sandbox/web operation的unknown只GET；内部DB准入同原IDoutbox可恢复 | 发布/购买等不可重放效果未开放 |
| E15检查点 | 真文件读入/restore、profile/CAS/撤源/过期/损坏阻断，不自动重派原Run | 整台电脑/内存/socket恢复与跨机缺镜像场景未做 |
| E16上下文 | 冻结原来源/依赖candidate代次、实际模型request/render摘要与撤源闸门 | 通用长期记忆删除、双用户缓存全部变体未做 |
| E17压缩 | 原响应DB持久化、原工具Run及预算身份恢复 | 长会话压缩消融与所有关键事实保留评测未做 |
| E18工具发现 | 新三岗只允许固定工具/冻结参数，模型不能改程序或URL范围 | 同模型全工具/动态发现成功率对照未做 |
| E19协作 | 原task/generation单派、依赖快照、暂停/取消屏障，不写权威正文 | 两岗同时写权威稿因本profile不提供而不适用 |
| E20返工 | analyst/reviewer按依赖换代、researcher原Run/候选保持 | 通用finding对象绑定和跨生产岗位全图未验 |
| E21预算 | 固定目录报价批准、聚合call/token/credit预留及未知保留、并发拒超额 | 真实供应商价变/账单、商业质量与全故障账务未验 |
| E22媒体语义 | PNG只作文件摘要；音视频有限测量边界保持 | 整片视觉、对话听辨和音视频语义未做 |
| E23成片 | 本profile不采用或导出作品 | 六镜头C3/C4保护、真实MP4/PCM/字幕整链不在本批 |
| E24发布回滚 | 原身份/配置不可用拒绝，独立栈与版本证据；中断后新库另记 | 多机器、原历史库缺件恢复、主服务开关回滚未验 |

## 中断、失败与恢复记录

第一隔离业务栈曾四容器一起外部退出255，tmpfs数据库不能当已恢复。保留原容器/证据后另建有持久volume的v2；不能把新库测试算旧库恢复。旧112等其它任务SQL漂移会触发预检拒绝，冻结原迁移完整basename/checksum继续沿用，不重写账本。

最终版本复跑于UTC10-23 04:25遇到合成开发者订阅在04:20到期，web child未创建、dispatch0，计划进入等待核对。仅延专用fixture的原订阅和原developer grant至10-30，credits/starts/其它grant/订单均未变（developer-fixture-extension-1792729678077.json）。失败保留，继续需显式返工原计划；已有fixture无自动续订。此分支另补queued无attempt旧岗位返工取消与未知错误保原child的回归。

实页原计划108eba2c-0ce3-47b8-bfa6-427249a68a7e的32KiB冻结上下文被正确阻断：reviewer候选工具完整JSON20872字节超过单工具半额16384；停在原第五请求，未偷偷增限或重派模型。根显式取消原计划，原child实际网页/计算43成功及失败历史保留。先前“29KiB请求可装32KiB”没有考虑单工具半额上限，不能据此称32KiB默认UI已跑通；新表单改64KiB并重新准备/报价，旧批准不变。专用Production将挂起workflow仍列active；界面额外读取原角色Run的真实state/reason，不以task.running标签声称仍在计算。整模型请求和工具回执的字节预算需分别验证。

## 最终收口与独立边界

W5最后故障修复后的冻结六组与四包回归，以及页面新64KiB批准/依赖返工/结案/刷新和手机均已通过。原过期/超限失败与最终新计划分别留证；九处本任务后端生产源和运行冻结逐SHA一致，不把新库当旧库恢复。当前OpenAPI已生成，实际Chi路由覆盖专项包含W3/W4/W5；CLI目录生成仍被不属本任务的八条drama-agents合同缺失拒绝，新增执行路由无缺失。features:build目前被R-1021-17未同步README拒绝；不改他任务登记来声称全绿。data:home:check通过时暂存为空，只证明当时未暂存运行数据。

Git现场已变为HEAD384f300d、无MERGE_HEAD，本任务未执行该外部提交；当前与origin/master分叉，保留现场，不强合并、提交他人差异或声称已推送。共享迁移按完整basename与checksum核账。W6、商业质量、跨机接管、共享部署和原24项未覆盖范围仍按上表，不因本批专项通过而升档。
