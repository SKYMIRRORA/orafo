# R-1018-12 工作区、联网浏览与多智能体接线

## 2026-10-25 执行表单与持久草稿的接续修复

R-1024-03 汇合后只读审查发现：R12 的离线 Python、公开网页、文件工作区和协作准备表单仅保存已提交意图，未提交代码/地址/目标仍是 `useState`。在 `e97c6c68633bfb1464b91fe71cdb850ee7469b86` 的真实组件中输入后收起任务、重新打开，Python 内容明确退回示例；失败回执保留，不以随后通过覆盖。

本修复位于独立 `codex/execution-form-drafts-20261025` / `C:/Users/qianye/.codex/worktrees/unfinished-execution-drafts/orafo`。四类表单复用现有 `useEditorDraft` / `LocalEditorDraftStore` 与内容匹配的位置恢复；作用域为已经核对的服务/数据代际/工作室/作者 namespace、工程/分支、原个人对话/目标及表单类型。字段变更同步保存，保留代码和 URL 的原空白、主动清空、选定来源和展开状态；另一个窗口的不同稿保副本并由用户明确恢复。容量/内容/存储失败保当前 RAM 输入并显示未保存，不将失败虚报为保存。

新草稿只允许明确的表单字段，不存凭据字段、批准、报价、prepared、操作 ID 或执行状态，也不改原 immutable Python/Execution journal。重新打开仍须审阅、明确提交和重新核当前来源；恢复不会执行代码、联网读取、启动模型、采用、重派 unknown 或改写正式工程。切换账号/原对话后，旧回调不能写进新作用域；协作检查点首次回读不再清掉已经恢复的选择，用户换工作区仍清原检查点。

本轮最终真实组件 E2E 7/7、无重试：四类表单卸载/重开/刷新原值；清空不复活与 review 不恢复；账号 A/B、原对话 A/B 隔离及旧工程 GET 迟回；代码选区 17..29 回复；真实 `QuotaExceededError` 保 RAM 与未保存提示；1280/390/320 无横溢、0 写请求、0 pageerror，三张截图已目视。157 项相关专项、整仓类型、完整 Vitest 238 文件 / 3790 项通过，既有 2 文件 / 3 项跳过保持，完整 Vite 2719 模块构建通过。证据仅在该树 `.local/execution-form-drafts*`、`.local/execution-draft*`，不入 Git；静态 5295 测试通道单独收回。

这次是本浏览器未提交表单恢复，不当跨设备同步、真实主台账户/网络/runsc 整链或用户视觉认可。未启动 API/worker、未读写原工作室数据库、未派新收费调用，R12 原 12 次 / 3504 积分和旧 Canvas 回执边界保持。

## 2026-10-25 源码汇合与新基线验证

本节是 R-1024-03 总交接第 1/2 项的当前接续；后文保留的 10-22/10-24 主台、隔离运行和旧 Canvas 回执均为历史证据，不能当本轮共享部署或本轮完整链通过。

- 新隔离树 `C:/Users/qianye/.codex/worktrees/unfinished-r12-source/orafo`，分支 `codex/r12-source-reconciliation-20261025`，基线 `e531a05b`。原 R12 树仍为 `e9dcc2e2682598ed202024515681363bf9c27181` / `MERGE_HEAD 384f300dd7c32ea09f0e4b4ce9301e146d8e797d`；未接管原 index、未完成原 merge、未清理其工作区。原 HEAD、MERGE_HEAD、raw index、完整 porcelain 状态及 117 份源 SHA 均前后相同，详见[逐路径清单](R-1018-12-source-reconciliation-20261025.json)。
- 按共同基线三方补入 W3 文件检查点/租约、W4 明确公开网页读取、W5 复用 Production 的三岗工具循环及原 `send_suppressed` 证明。117 路径中 76 缺件补入，公共钩子逐处保留新团队/知识、人物、媒体、节点和持久草稿逻辑；API 壳、CLI 启动器和重复 schema/路由以新基线为准。没有整包回填 R18/R22。
- 新迁移名称为 `129_sandbox_workspaces.sql`、`130_sandbox_web_reads.sql`、`131_agent_collaboration.sql`。旧完整名称 `097_sandbox_workspaces.sql`、`098_sandbox_web_reads.sql`、`099_agent_collaboration.sql` 仅经 `migration_aliases` 的精确原 SQL checksum 识别，旧账行与应用时间不改；同数字的其他文件不作别名。新库、旧库升级、幂等回读和每项错误 checksum 的整体前置拒绝均在真实隔离 PG 验过。原 unknown 浏览 Run、operation、派发数、文件字节、工作区版本/租约代次及未批准报价回读完全不变。
- 本轮真实隔离 PG：harness 38 顶层 / 95 含子例，data 7 / 17，新增迁移保留专项 2 / 5；均无失败或跳过。纯 sandbox/webread 17 顶层 / 47 含子例通过，Windows 的唯一 Linux `O_NOFOLLOW` 导入项已用现存 Go 1.26.4 固定镜像、无网、只读源、无 API 的独立容器补测通过。这个补测不当真实 runsc 执行。
- 新合同路由与原件路径专项 4 顶层通过，前端 3 文件 151 项及启动器/容器合同脚本 82 项通过；最后完整 Vitest 为 236 文件 / 3780 项通过、既有 2 文件 / 3 项明确跳过，无失败。整仓 `tsc`、2714 模块完整 Vite 构建、Go API/worker/webreadd 构建与 `data:home:check` 通过。生成 OpenAPI/TS/CLI 目录交由总集成统一生成，不能以此源提交声称生成物已汇合。
- 新源真实组件只读夹具在 Chrome 155.0.8059.85 的 1280/390/320 三宽通过：原 unknown 只 GET 恢复、派发仍 1、检查点查看、原代码审阅门禁、三岗准备空态、清除/恢复工程范围，均 0 写请求、0 pageerror/console error、0 横溢；9 张截图已目视。该夹具只验组件交互与响应式，不是真实账户普通主台、浏览器网络/runsc 整链或视觉认可。证据位于该树 `.local/r12-ui-evidence/`，保留本机、不入 Git。自有 5292 静态服务已停止。
- 原固定发布资料 187 项在 `e531a05b` Git blob 按原 LF/CRLF 合同物化后逐项 exact；不改 Skill/旧 Character JSON、不重签摘要、不替换固定发布原字节。当前清单记录原回执 hash。

本轮未启动或重启共享 API/worker/主台，未新派商业模型、未采用任何候选、未重派 unknown。真实 12 次 / 3504 积分报价仍未批准；W6 登录外部效果、商业质量、用户视觉认可及共享部署仍守原闸门。旧 7 个 Canvas 缺件失败回执仍原样保留，本轮没有拿现存不同版本依赖替代旧固定依赖或声称其已通过。

本节之后的日期与证据按其原始版本阅读。

2026-10-22，America/Los_Angeles。W3/W4/W5已接入，按[验收记录](../testing/2026-10-21-execution-workbench-acceptance.md)逐层收口，承接[首批交接](R-1018-12-python-development.md)和[研究方案](../design/2026-10-21-sandbox-agent-research/README.md)。目录和证据中的20261021是首次建栈标识。

## 用户目标与授权

用户原话：“继续按方案开发，把联网浏览、持久工作区和多智能体编排也真正接进项目，跑通完整链路并做好全面测试验收，不要只停在首批。”

沿R-1018-12实施W3/W4/W5，不能只补设计或再次停在首批。W6登录/发布/购买等外部效果、真实收费与共享部署仍守原门槛。免费公开URL读取、真实隔离计算及本地模型夹具属于本轮验证；夹具不能冒充商业模型质量。

## 现场与分工

开始master/HEAD3084228c，既有MERGE_HEAD同HEAD；fetch成功，ff-only拒绝未完成合并，本任务未接管或中止。期间外部操作者形成384f300d（Land the sandbox, workspace and collaboration work of this round.），当前MERGE_HEAD已不存在，不能继续称既有合并仍未完成。当前HEAD与origin/master已分叉；本任务不重置、rebase、合并、强推或收走他人差异，最终分叉数量另记于验收收口。384f300d并非本代理执行的提交，后续修复仍需集成。另一会话协调共享部署，本任务继续独立环境，不竞争重启或擅自跨会话发消息。

根代理负责公共接线、前端、独立全栈和验收；工作区代理负责sandbox/runner8814、checkpoint/lease/CAS及Python接线（迁移097）；浏览器代理负责受限Broker、独立Chromium与web-read原Run（098，服务8816）；协作代理复用Production/Run/计费实现角色工具循环/上下文/依赖返工（099）。旧runner8812、首批PG55444/API8798及其他任务环境保留，新业务栈另起owner/端口/namespace。

## 实施与验证合同

- 工作区采用显式文件检查点，不含secret/cookie/socket/支付状态；lease epoch和CAS逐次核。restore只改base，不重派原效果，失效来源不能复活。
- 网页Broker逐次核目标、DNS/IP/跳转，禁止未批准上传和私网/元数据；真实浏览器独立无网渲染冻结页面、禁脚本/子资源，回读实际DOM/文本/截图和来源摘要，准确说明容器隔离边界。
- 三角色通过现有Gateway/Meter独立决策并收到真实工具回执，计划冻结URL/代码/输出/来源/报价及总预算后才准入；复用Production/task/generation，不新造AgentJob。unknown原ID、取消屏障、按依赖返工，不自动采用。

模型的工具调用是真实Gateway HTTP请求，返回的回执来自实际网页与gVisor执行。模型端为本地协议夹具，并未调用商业供应商。三岗不共享一个叙述冒充独立执行；role Run、模型attempt、来源、context与工具child均可回读。

## 已核实的运行结果

- W3：工作区31项、扩展runner21项分别零失败零跳过；真实旧epoch guest成功封存但零产物发布。浏览器实页创建07ca0694-6a60-42e8-991b-b5345596d6ea，原Run 8a6ece82→1e79ada5 得41→42；恢复旧41后，新Run 145556f6再次得42。恢复操作自身未启动Run。当前检查点469fa130-a1e5-4fa9-953a-b4fd74dd9a55；报告实际contextInputs与输出字节/SHA已核。
- W4：Broker/Chromium10顶层、Harness真实PG三顶层分别通过；实际公开DNS/TLS、两页共九资源、脚本/子资源禁用、SSRF及取消终止证明已核。页面新原Run 5b42c5d6-21b4-4191-a1a4-8a0357d00491的五资源和报告下载1530字节/SHA均核，刷新dispatch仍1。资源URL修正为/api/v1/runtime，MIME核对使用不含charset的基本类型。
- W5：六组真实工具链完成三岗六次请求、检查点42→Python43；返工只换analyst/reviewer代次，researcher及网页child保持；call/token预算阻断、实际运行Python取消后有终止证明才结束，来源/Take/资产保持。首轮完整证据evidence/execution-collaboration-controls-20261021/summary-1792728838038.json；最终冻结版本重跑结果另补。
- 无spool重启：plan df923424-6200-45a5-a06e-b36edd838134，analyst Run ef9e0d52-b6a9-4414-8df4-ed8854af47f0的response_received已入DB，移走确切step0001 spool并保留私有备份，只重启原v2-worker；Pythonchild d049cca2-f18d-5b1e-a610-c5d16ce2331d与operation保持，dispatch1，三岗共六请求，显式finish成功。首次180秒等待短于旧Sandbox Activity四分钟超时而超时（summary-1792729284547.json），随后仅--resume-plan原ID，4.7秒完成（summary-1792729346262.json）；不隐去失败或冒称首次即通过，脚本等待已改360秒。证据在evidence/execution-collaboration-recovery-20261022。
- 页面发现并修复：prepare成功后刷新丢审阅入口、取得租约后到子请求登记之间刷新丢下一步。现从本浏览器history GET原准备/原command并核完整请求，批准重置false，租约需核当前revision/epoch/owner/期限；不自动重POST或新建ID。GET准备是历史档读取，准入时另核当前来源/配置/报价有效性。原准备268be11c-ab45-4d9b-a48a-c16e1a67ebf6的1860报价和代码98dbdac5…8b66已实页恢复。

最后冻结build1792730744244唯一一轮六组全部通过：evidence/execution-collaboration-controls-20261021/summary-1792730854121.json；新计划66bda852-df17-4026-a9f3-ccec4c63f111六请求后局部返工共十请求并显式finish，三预算/取消计划均Cancelled，dispatch≤1、零真实供应商调用和采用。原过期d9保留Cancelled/两请求，不当新计划恢复。最终四包54顶层/126子例、0失败/跳过：harness39+114、data7+12、httpapi5、workflows3；逐项evidence/execution-collaboration-final-20261022/go-regression-final.jsonl。

页面32KiB实测边界：原准备2b590b35-2b98-42d3-87f8-a1ff0abbe7aa已完成刷新GET同ID、批准重置及明确新准入；原计划108eba2c-0ce3-47b8-bfa6-427249a68a7e的网页0011bfc4…与Python7cec955b…真成功计算43。reviewer候选工具20872字节超过单工具半额16384，原第五请求后明确overflow，response_received与原claim留存，不暗改limits。根实际UI显式cancel后父与reviewer均Cancelled，两个已delivered历史及子终止证明保留。新表单默认改64KiB，总tokens另按新报价审；先前模型request约29KiB不足以证明32KiB能容纳单工具，不能用后端64KiB脚本冒充32KiB默认页面成功。专用reconcile保留挂起workflow为active，界面增加原角色Run真实state/reason旁注并保留权威task状态。

独立审阅另修两处：排队网页和已派发但无终止证明的失败/取消网页仍占并发容量；取消的Python状态本身不等终止证明，必须核原operation/requestHash/profile及真实封存/停止证明。新增PG反例和旧回归分别通过。研究24项仍全部保留planned_not_run，局部覆盖与未覆盖逐项列在验收记录。

## 独立环境与重放

第一业务栈四容器曾同时被外部中断为Exited255，其PG为tmpfs；没有将其新建当原库恢复。原容器和证据保留，第二栈改专用持久Docker volume。当前专用network/Temporal namespace为orafo-execution-extended-v2-20261021，PG55445/API8808/fixture8820/前端5194；PG、API、worker、fixture容器名分别orafo-execution-extended-{pg,api,worker,fixture}-v2-20261021。8814和8816独立数据面保持原owner；不更换共享5173/8790/55432。

启动和更新入口scripts/execution-workbench-test-env.mjs；真实链scripts/verify-execution-workbench-chain.mjs、verify-execution-collaboration-controls.mjs与verify-execution-collaboration-recovery.mjs。参数与预检按各脚本--help或源码；私有身份和证书配置在.local/execution-workbench-20261021-v2，不复制到交接或Git。已配专用测试积分与订阅，不存在真实订单或收费调用。

前一轮API/worker冻结目录.local/execution-workbench-20261021-v2/builds/1792728861293；API SHA256为6879bb9df507c38f14989435f9f34d65b4b121e5aac18d14e8c4a89ab8e496ed，worker为8de68a672df8ae8c2f6457b8e554c8146053a035f1bc45c0a0f5ecaf74f1c9f1；此后故障修复的新冻结以最终回执为准。更新前核原容器身份、非终态0、全部mTLS配置与证书有效性、renderer/profile和冻结迁移checksum，先预检后停止；不得改账本checksum来绕过112等其它任务迁移漂移。仅本次两个原waiting_input计划允许显式ID列出的quiescent预检例外：无attempt后代/无provider在途/无外部Run或派发/无其它非终态逐项证明后更新，不提供通用跳过门禁。

迁移按完整basename记账（并行任务的098_platform_message_requests.sql是另一文件，不重命名已执行迁移）：

最后故障修复后的当前冻结为.local/execution-workbench-20261021-v2/builds/1792730744244，源码SHA256 6c01a658ef8f91c7001f043df884127a85c3a30e463d53e75a04f16f18e08659；实际/proc/1/exe的API SHA256 4c49e13e1b7cadf1d593711c40bfe514e023e36cf13bbc04dce06dd0f3269be7、worker 56457bf90e0795c696e624bcda000f32081e876d7e5b45050fb808309748ef91。两旧过期计划已显式cancel，此次默认严格nonterminal=0预检后只更新API/worker；原PG/fixture/8814/8816容器ID均保持。包括send_suppressed、transient原child恢复、Queued孤儿清理与unproven-child返工/结案门禁。

| 文件 | SHA256 |
| --- | --- |
| 097_sandbox_workspaces.sql | f97919d6cb377e4013a3449d7f7b2df4005482b6b3e4542477994cd1a2d20712 |
| 098_sandbox_web_reads.sql | 083394cfc4cafbee3c066b6712074ebb4c3aec106b8e77d25e5a2bb61db87bf6 |
| 099_agent_collaboration.sql | 54daf648843defa308ebcae0081188d00f946cdc3da65355c32896da7401e464 |

Python profile bce3b97678d399471e3880e8094d569ad313d151cad963f32861390cc5941282；web profile cf660dc8cd1dda4f5b3116aea00f7ae71fda77a916f003278d4955414851f29d。浏览器renderer image sha256:7d38a7ba4e280657738966e6867cda37bcd311491f923a6228ebce130c2bb2a5。浏览器使用Docker容器隔离，不声称gVisor浏览器。VPN合成198.18 DNS被拒后使用经证书验证的DoT，不放行私网或关闭TLS。

## 源码范围与剩余边界

主要源码：backend/internal/sandbox、webread、harness/{sandbox_workspace*,web_read*,collaboration*,execution_tool_bridge*}、data/membership_capacity*、privacy清理；cmd/{api,worker,webreadd}及原Temporal/Run钩子；httpapi/runtime_execution_workbench_openapi*；web/components/assistant/{execution-workbench,workspace-execution,collaboration-execution}与python-execution校验；deploy/{sandbox,webread}；上述脚本和迁移。其它任务的creative-tools、品牌、主站消息等差异不纳入本任务。

W3只恢复文件，不恢复进程/网络/整台电脑；W4只读显式公开URL，不提供登录、动态JS站点、上传或全网搜索；W5是固定三岗和固定工具profile，finish不采用。共享部署、商业模型质量/真实账单、跨机灾备与W6仍未验或未开放，不能称全部研究24项、整仓HEAD或超过Manus通过。

## 最终页面验收收口

根在实际5194页面新默认64KiB/2097152 tokens/单次2048下明确准备befb6fd1-8deb-4ccc-bd0e-8dd42b2dbce6并审阅新报价3504（每call292，api-cost-2026-10-19，专用模拟积分），准入计划647a31e2-36ad-4756-be8e-de09056a77ae。三岗六次独立Gateway请求交付后，显式保存Python成功43文件为7968cea9-4831-4a3f-9827-1475c7c924db，再显式恢复原42检查点469fa130；仅选择分析员返工，页面显示依赖闭包为分析/审阅两岗并真实换第二代，总十调用。研究员966f64e3-279e-4d45-8b49-74dea6d3c395及原网页099c3bee-6a63-5519-8677-e9e0117d415e保持。

作者明确finish后父Succeeded，五候选/五冻结上下文/十三原工具回执保留，未自动采用。完整刷新再选同计划，仍版本3、十调用，未发新请求。两Python child为7a19bf37-86a6-5182-89f0-c4adea7227a8与6f1c7abb-e93f-578a-8a78-08a7128af7a5，各dispatch1，实际55字节result-json同SHA c48855f6c218a98044871041ade1308f077d2545d63c40eb6c675e07d2c13556（value43/inputBytes75/checkpointReadtrue）；原op/requestHash/profile与sealed/terminationProven分别核对。数据库Take仍为原2026-10-22 04:20种子一条、asset一条；当前非终态Run为0，不能把原种子Take计为新采用。

真实页面1280×720、320×640、390×480通过，文档宽分别不超viewport；工作台320宽260/scroll260、390宽320/scroll320，短屏键盘焦点44px并完整可见。终态控制/返工字段已禁用，准备新计划与读取历史仍可用；视口已reset，预览tab保留为交付。证据evidence/execution-workbench-ui-20261022/receipt.json、database-after-refresh.json、source-after-browser.json及collaboration-complete-{desktop,320,390-short-focus}.png，旧W3/W4报告/下载截图同目录。九处本轮后端生产源与最终运行冻结逐SHA一致、零漂移。

新前端132项通过（旧32KiB准备保持、64KiB单工具/整请求/十二call预算分别核、原角色GET身份/原因/失败提示），旧sandbox-inspection24项另跑通过；最后低影响终态控制改动经实际页面、最终tsc与2525模块Vite通过。最终collaboration-execution.tsx SHA df0093108c16288d8a1de5d3780515281a5ef9d8fbe079e0874ad0ba5449034e。evidence/sandbox-extended-20261021/frontend-terminal-receipt-final.json记录该最后源与构建；不能把132计为最后控件改动后重跑的测试。

## 交付

六登记、D-SBX-004/005/006有边界与原话交接已更新，研究24项保持planned_not_run并逐项映射。OpenAPI生成和实际Chi执行路由专项通过；CLI目录仍因其它任务八条drama-agents合同缺失拒绝，features:build及check最终均因R-1021-17缺README登记拒绝，不冒全绿；研究静态检查6册/17链接/7操作通过，不能代业务测试。数据留家检查仅对当时空暂存通过，运行证据/私密/二进制不入Git。最终fetch成功，当前HEAD384f300d、无MERGE_HEAD，origin/master2041f1a5，与其分叉本地1/远程39；本代理未提交或推送后续修复，不强合并、不收他人差异。外部384f300d不是本代理的提交，后续集成人须先按CONTRIBUTING处理分叉并核本任务源/迁移及独立运行证据。

## 2026-10-24 中断恢复与主台交付继续

用户最新原话：“继续，把沙箱和智能体这批功能部署到主工作台，接真实模型跑完整链路，剩下的检查和Git分叉也处理好，验收后提交推送。”用户另明确“允许发送协调消息”，仅向资产三页、创作工具、对话缓存三条并行聊天协调共享服务起停与Git窗口。沿R-1018-12进度前进；前文共享部署未授权和不处理分叉是历史阶段，不作为本轮停止条件。W6登录/发布/购买、采用和unknown重派仍不扩权。

中断恢复时R18负责恢复Docker依赖、上次已核主API及5173；本任务不竞争起停。Git原目录master384f300d及全部脏改保持，在独立树`C:\Users\qianye\.codex\worktrees\r12-main-integration\orafo`整合。最新origin/master为3d3c78f2，与原384分叉1/167；旧2041+384的语义解析先保全为tree deb41e16，使用tree级三方整合最新远端后HEAD快进3d3c、MERGE_HEAD仍384。保双方历史且尚未形成提交，未推送；读取与恢复收据在本机`.local/r12-integration-resume-20261024/latest-origin-tree-integration.json`。本轮backend/http身份/原队列与开发者门禁、文档按id三方合并，不用旧整文件覆盖新记忆/来源/会话门禁。

费用状态：拟3504积分真实模型验收范围仍待用户明确批准，尚未派发。前文3504模拟积分及本地协议夹具不作本轮商业调用、真实账单或内容质量证据。任何原unknown继续只GET原身份；重试或追加商业调用不得从其他任务额度借用。

部署约束：原主head113不得随最新源码自动执行114–122；由根代理核当前实际程序/迁移、保护原业务和费用状态、制作显式scoped冻结后部署。本段仅记录授权与集成准备，主台上线、真实模型完整链路、余检、正式提交和推送均等待本轮后续真实回执。

### 本轮语义合并与通用私有Run回归

最新集成源保留R12 WebRead/Collaboration与主线NodeConversation、drama采用回调和developer/no-store；原专用WebRead workflow与新QueueForRun选择均保留。集中文档按JSON原id/name/sourceGroup三方合并，零标量冲突；脑图补齐原R22已登记默认项的分组归属，D-PROD-136重新核对合后素材同源正文锚点。features:build及features:check真实通过120模块/108现行需求、813细项/120覆盖、344依赖；40历史模块待关联、27模块待核档及14细项未逐项核定保持，不冒业务通过。

另补真实权限缺口：通用Run列表原未过滤WebRead/协作岗位作者，协作父coordination Run无ProductionDomain亦可能从通用读取暴露goal。现列表保NodeConversation并加WebRead/Collaboration；私有Run读取沿原权威Production父计划kind与作者/workspace核对，drama原规则不放宽、同伴拒绝仍404。新增测试使用真实Prepare/Admit的父/三岗和真实WebRead入库，作者、同工作室另一owner及editor分别核通用GET/events/inputs、分页与游标；普通协作Run仍可读，GET不增attempt/outbox。

- 最新集成源新增顶层1+作者三子例真实PG通过，3.691秒，零失败/跳过；证据`.local/r12-integration-resume-20261024/private-read-current-test-receipt.json`。
- 原主head113冻结仅改三个生产判断hunk及增同一测试，未搬入114以后功能/迁移；四个相关顶层加三子例fresh通过，12.531秒、零失败/跳过、三文件SHA前后全等，证据`private-read-head113-r2-receipt.json`。首轮同源四项中的两项曾在PG迁移/建表处报53200 out of shared memory，失败保留于`private-read-head113-test-receipt.json`；只读核测试PG max_locks=64，锁释放后同判据重跑通过，没有改配置、skip或业务源码来掩盖。
- 最窄冻结补丁前后SHA与备份在`.local/r12-main-deploy-20261024/r12-private-run-read-patch.json`和`private-run-read-before`。旧build/replay回执仍是补权限前历史，不能用于最终部署；总source manifest须刷新、另建新版程序并重放原unknown。

这组只有研发权限与结构检查，零商业请求、主库/主服务未由本代理改动；主台与真实模型验收仍沿本节授权及费用状态继续。当前文件已按所有权精确暂存，未commit/push，最终交付由根代理验收后统一执行。

### 原完整Go首轮的实际归因及补修

原Native Windows完整Go首轮已结束，原日志`evidence/r12-main-integration-20261024/go-all-latest-1.jsonl`保留63顶层/100含子失败事件，六个失败包；日志中没有53200。其中media41顶层、transcription3、HTTP音频/原包探测9与字幕1共54项是默认FFmpeg/ffprobe不可用或其包装错误；实际9.0.2程序已在WorkBuddy本地目录，仅未入该进程PATH。这54项交根代理用仅进程PATH补齐后重跑，当前不把它们记已通过，也不将之前独立PG53200归到此完整首轮。

另九个首轮失败顶层的根因已补修：固定包错误引起skills四项及catalog/Character两处，R18 NULL-graphic夹具缺start_tick一处，data漏16表分类及旧reference拒绝错误断言两处。两树各185发布原件逐SHA核对，实际仅恢复45件LF物化错误（story-short22/v020一件/v021三件/v025三件/series16），保其余140原件及原CRLF；固定常量和manifest内容未重签。45双树before/after及全部185最终批准SHA见`.local/r12-integration-resume-20261024/release-byte-restoration-receipt.json`，备份留release-bytes-before；Git批准原字节本已正确，恢复工作树原件不新造发布版本。

Asset夹具仅补start_tick=0，与原目录R18已有dirty修法一致，业务及schema不动。新分类把collaboration六表、creative_team四表、asset运行三表、drama两表归runtime，user_profiles归account，不加入portable工程文档；按根代理要求不搬新分类到旧head113。EntityDetails测试保原command ID，确认command_rejected后GET同ID验证rejected/constraint_violation并比较整个binding/detailPin不变，生产拒绝合同与全局errorCode不改。

Native目标首轮实际断言全pass却因Windows临时exe unlinkat清理锁退出1，记录为工具失败保留；官方-work保留临时目录重跑同判据后，skills全包7顶层38子、catalog1与HTTP Character/Asset2三组均0fail/skip且命令exit0（byte-fixture-targets-r2-work-receipt.json）。分类/原拒绝两项真实PG亦0fail/skip且exit0（byte-fixture-targets-r3-data-work-receipt.json）。仅子进程PATH设置实际FFmpeg/ffprobe，无全局PATH或主PG配置/服务更动。以上是九个已知失败及关联测试的补修复验，不冒称首轮全量或六包fresh全量已通过；根仍需接完整失败包与被panic截断部分的复验。

head113冻结本轮只按已批范围同步45发布字节和Asset夹具，新增数据平面分类不在该候选；其最终manifest、程序与原unknown重放须按根代理的完整新版冻结回执接续，不复用旧build。商业模型和主台验收状态仍由本轮正式范围决定。

### Data累计超时与条件用例续验

原完整Go首轮于2026-10-24 07:11:49 -07结束，data包实际1205.099秒；panic是包累计20分钟预算，当时`TestPaperExistingPGAtomicReplayCandidateAndUndo`仅运行1秒，栈在普通fixture的迁移`store.go:122`，不是已证明的Paper业务死锁。精确Native `-list`共472顶层，原轮启动320、终结319（316 pass、上述两项已修fail、ledger条件skip1），中断1和未启动152共153按原名字冻结成60/60/33三批，不借换正则漏掉后续用例。原轮日志和SHA保留，清单在本机`data-remaining-coverage-plan.json`。

根代理仅将owned测试容器`orafo-r12-integration-pg-20261023`（604567cdd9ff…/127.0.0.1:55446）重启一次，把max_locks_per_transaction由64设为1024，pg_isready及SHOW已核；初次尚未ready的SHOW失败也保留。续验使用此专用PG、随机schema、Native `-work`和仅进程FFmpeg PATH，三批单并发，根另包回归总计最多二包。2440件Go/迁移/固定Skill文本的source SHA冻结为`2fcc4a84af9afe2efc33bf6a363ead3709188faae74ab20392578bbd100c6ea7`，各批前后核同源。

首批60项已终结：59 pass、78子pass、图形条件skip1，0fail、exit0，210.514秒；其中原中断Paper fresh通过4.28秒。图形skip要求原UI保存快照和原拒绝plan，已找回10/11原源、旧fixture、10/18fixture三方共6件，snapshot SHA `f75e724468546e70d49a819d29ab0f5a0638de1787aed956b5ad422e86420a5f`及plan SHA `808b8758c82748a6f8a5dabdf959cc1668b980660f9e42d4d2e3dafea9accf5a`完全相同；当前源码专项尚待fresh执行，历史通过不代本轮。原ledger skip用例会显式DROP schema_migrations，根已授权只在同专用容器新建`r12_ledger_<timestamp/random>`、TEMPLATE template0的唯一空DB，先核无表，再只把该DB设入ORAFO_LEDGER_DATABASE_URL，库与回执保留；不得直指既有测试或主业务DB。后两批与两项条件专项完成后补结果，当前不冒称Data全量通过。

### 主台WebMCP创建工程意外派发（根代理处理中）

主台WebMCP `create_local_project`描述不调用生成，但原调用未传创建模式，`commitNew`默认automatic。根代理本轮建专用工程0d05…时意外排普通text Run 4de63a14…，当时delivered start、step0、attempt0、hold0，未有worker执行且无费用。原Run保留，由根/deploy只沿该ID取消并以不注册Execute/Gateway的cancel-only worker收终态；不动原unknown。根已在主台源码及集成树只给该WebMCP调用补`undefined, undefined, 'manual'`，原创建/Skill/自动按钮语义保持；待根接实际主台fresh创建零新Run和取消终态回执，静态源码检查不当该实页验收。

### Data余量及条件专项最终结果

Data三批依次完成：第一批59顶层/78子通过并保图形条件skip1、210.514秒；第二批60/19通过、245.375秒；第三批33/53通过、153.066秒，均exit0、0fail且2440源码前后同SHA。三批共152顶层/150子通过，原153清单的唯一skip由下述图形专项补齐。Ledger在新唯一空DB `r12_ledger_20261024_0061210fbb40`执行0.07秒、exit0、0fail/skip；TEMPLATE template0且执行前publicTablesBefore=0，库与回执保留。

原件图形专项第一轮真实失败在`ValidateRenderSnapshotV6`，不能抹成历史通过：原plan自身Identity有效，但原scope摘要`76b98eb4b992097c9c6d7ce6f1b89345f80bd1e3e1c661590943c89ab72e8de7`不等当前canonical `91c6dae302c504ff580fe9a542b13224d910813c34ef75fe353470b88d78331a`。主线`RenderSnapshotDigestVersion`明确既有plan不得重绑定到新算法；完整旧plan已经不满足当前快照身份，原测试还要求旧stored request可执行已过时。经根明确批准，仅改`render_caption_projection_test.go`：保原plan身份及原件，确认snapshot以`render_plan_unsupported`、stored以`render_plan_unavailable`拒绝；独立原样字幕来源投影仍须通过、改fontSizeBP=600仍须拒绝。没有生产兼容放宽、原件改写或旧plan重签，也不是FFmpeg/renderer执行测试。fresh通过0.01秒、exit0、0fail/skip，原失败回执保留。2440源逐文件manifest确认唯一变化是该测试SHA `954c398a…`→`c2d166cf…`；新测试快照SHA `c7aa739f…`，其余生产源码不变，不要求根其他包因测试文件变化重跑。

最终精确清单472唯一顶层均有通过证据：首轮316个已知通过，本轮156个fresh（原两修复+三批152+两条件专项），没有尚未执行、未终结、失败或条件skip的清单项。`data-complete-coverage-summary.json`逐名映射原日志和最新结果，明确`singleFreshFullPackageRun=false`；这是完整清单补齐验收，不能说472项在同一次fresh全包跑通过，更不能据此宣称所有Go包或主台模型链已验。原首轮63失败/累计timeout、Windows清理退出、图形原测试fresh fail和全部skip均保留。Data进程现已结束；零模型、主服务和主库操作。

### 同批前端与部署工具补验（检查代理回执）

R18主台manifest四个窄前端文件`asset-library.css/tsx`、`asset-management.tsx`、`storage-space.tsx`及page两个精确入口锚点已纳本集成，保根另补WebMCP manual行。受影响12文件229/229、非增量整仓tsc、test-studio和Vite2656通过；独立mirror与集成树810源检查期间零漂移。证据`evidence/r12-main-integration-20261024/web-merge/r18-narrow-webmcp-final-checks.json`，此前完整Vitest3359是本轮窄补前基线，不冒称补后全套。

部署工具草稿的三类安全拒绝均保原日志：迁移最初rawSHA不等Go的BOM/CRLF规范后按Go规范校验，SQL未改；unknown初拼字串后改原`unknown_outcome`并护完整Run/attempt/held32；Windows drive正则误命中Linux `sbin:/usr`后v4只按PATH段起点核，保preview-v3与失败日志。v4三个方案只读preflight和33离线守卫通过，检查代理没有启停服务、模型或主配置写入。根选择保持已核v4 hash，prepare其它文件的变量扫描仍unanchored是工具未来边界，实际Linux值已过，不擅造v5。根随后发现Native FFmpeg9删除旧参数，原媒体失败保留，正以固定Linux媒体镜像补验；本Data语义专项不代替那批真实媒体验收。

### 10-24 本轮主台免费回归与集成漏件修复

此前WebMCP待验段落是修复前阶段，现已接根/deploy真实主台回执：14:36:38.410Z到14:36:49.868Z仅新建工程`be2b9848-6d07-5783-a243-55de776bf4a9`，Run5、attempt6、hold6、provider_usage5及pending outbox0全不变；`webmcp-manual-create-before/after.json`证明manual入口本次零派发。误排原Run `4de63a14-76e6-4bf8-a438-d311d92d622f`仅一次cancel POST、零resume POST后已cancelled，专用worker不注册Execute、不构建Gateway/Meter，attempt0/hold0/provider0且正常退出，原unknown完整行及38事件逐字不变。`cancel-cleanup-final-receipt.json`与首轮worker失败均保留。这是实际创建/取消专项，不当本批完整共享部署或真实模型验收。

R22原受检源码与本集成8件存在非EOL缺失，原`source-sha-final.json`仍逐SHA精确。经根批准只恢复必要ready/recovery/SAR及其HTTP/test门禁，不整文件回退远端：最终编码明确setsar=1，严格probe仍须SAR1:1；真实RIFE模型目录/权重/启动探测、unknown GET不建目录、原ID崩溃后导入恢复、execute.lock和专用videoEnhancementSource均保留。三引擎修前分别实际产生32/64/128像素正确帧率/时长/AAC但SAR缺失，JSON事实及失败未覆盖；恢复后新冻结source2443 SHA`f8ebadf0…`的media12顶层+5子、HTTP2顶层+2子fresh全pass/0skip，含实际RIFE60fps和ESRGAN2×/4×以及真实PG/HTTP同ID恢复。证据`.local/r12-integration-resume-20261024/media-linux-r22-restored-v2-20261024`；无商业调用，不将该后续源整体搬入主head113候选。

旧Character canonical失败另有两件harness JSON被物化CRLF，不能归入原185 Skill发布件：仅恢复`character_method_package_v1.json`为LF SHA`bf32a01d…`、v101为`d5646d4c…`；只换PackageSHA的只读计算恰好命中原固定canonical`8936fd51…`，不改pin/manifest或原内容。两件已同步新head113-v4，v3原2365字节不动。最终187件（185 Skill+2 legacy JSON）工作树raw与Git index按明确eol物化后的SHA全精确，见`published-release-final-index-byte-audit.json`；未整体暂存发布目录。

主台免费Python原`6fcc…`曾prepared/dispatch0/attempt0因source_unavailable阻断：DB Windows storage_key含反斜杠，Linux把它当单文件名，但/data/assets分目录原件字节与SHA正确。检查代理窄修Service.Path规范既有分隔符并保绝对/Rel containment拒绝，新key ToSlash；原DB key/原件/Run身份不改。新v4源2366件冻结，真实Linux资产2顶层+14子全pass/0skip（`assets-key-v4-receipt.json`）；实际原Run恢复与完整主台链由根另记，不能用专项冒充已恢复成功。

FilmFixedFrame旧负例误用必须ready=true的正例helper。现先保合法selection，再改设计；GET必须ready=false/refs0且原binding明确FILM_CONTINUITY_INVALID/已过期，admission用当前briefDigest+原selection须400同码，worker须blocked且精确“FILM_CONTINUITY_INVALID: 镜头设计在准入前已改变，请重新核对”，并保持0新Run/attempt/provider与原正式selection。生产逻辑未改。首修错误强求worker使用GET晚阶段“已过期”字样导致两子失败，原失败保留；最终仅测试SHA`c99d2f4a…`在新Linuxsource2513 SHA`3378f543…`fresh1顶层3子全pass，两个legacy专项2顶层也全pass/0skip，源前后零漂移，目录`harness-linux-final-v2-20261024`。

Native harness累计20分钟后279顶层/511子pass、7顶层fail、3skip及1中断，其余476未启动；中断InterviewVideo仅4秒，不称业务死锁。当前Linux实际-list766，减原279pass与上述3fresh目标后484项精确分60×8+4九批串行PG1补验，三项Film原回执条件也只读实跑。归档六件rawSHA全命中10/20 provenance，snapshot原路径仍同SHA、另5旧.local原路径现缺失；不回连旧API。固定Canvas renderer镜像/Node/模块当前缺件的用例如实保未验，不造pin。当前批次仍在跑，未称766通过，见`harness-remaining-linux-20261024/coverage-plan.json`。

Native HTTP实际JSONL精确376顶层终结=287pass/25fail/64skip，无timeout/中断；Linux新清单377另1项ResearchUnion未启动，需补差集。25失败中12直接报FFmpeg9移除filter_complex_script、3LongVideo明确缺fixed Canvas、1入口render_plan_unavailable，另9只给render_failed包装须由根LinuxPG2复验归因，不一概宣环境。逐项源码行、skip条件和清单差集见`httpapi-native-rerun-failure-audit.json`。费用、来源、unknown、采用及W6闸门未扩大；主台全链/真实模型、最终Git整合和提交推送仍由根正式回执收口。

### 固定Canvas条件的精确恢复前提

本轮只读复核原product `orafo-graphic-release-union:20261011-v2` / `sha256:8dff6dd019327cfdd570aed507b6786f26ffd7cb27d43cf4beb61c8c87ed00e5` 与原deps底座 `orafo-product-visual-renderer-deps:20261005-v2` / `sha256:8a80839e8d2b90b800e50f5599cc91fc60263e0be1473becec2b107b99464f3c` 均实际不存在，不只是tag丢失。来源为10/11 `backend-image-v2/result.json` / `context.json`；其构建脚本只生成本地tag，当前这些受检配方/回执没有可用受信registry地址或RepoDigest，因此不猜仓库名拉取。也没有从现有目录找到完整离线runtime manifest、playwright-core、browsers、fonts manifest及renderer-profile，普通固定FFmpeg镜像无Node/renderer。

历史实际Canvas profile为 `1dff2502592694e44cb55b00792515686942403363f2684a54a2fa685f14fd02`，Node v24.16.0、Chromium153.0.8010.12、bundle SHA `46a39cf7ede84ed2ac0921ff76eb29b5dd6352c6e0a077c30387d4f67ae5cfc5`，两字库noto-sans-sc-v1 `b07cb6254950e5aebb5d2c313126f6387fcd5c3a919c460b05e26b62d777c87a` 与noto-serif-sc-v1 `0a26fa535ed693f3719390ab1e36db87146b2bbc74bfdc8e989aca3949a295d5`。Comic原pin `90c32412fb48e325b6ea383da7d63f8aafe405da642d441b4bd4ab9caf144f6e`、Graphic原pin `58984327e9d8e4a659e420dd36b4f64e43232302d1b0f91435deb403a63b6f7e` 独立，不能拿其他profile充数。

可恢复路线是找回该精确镜像，或原runtime依赖树及完整所有profile输入后按既有固定摘要验证；`build-image-v2.mjs` / `production-completion-v29-guard-lib.mjs` 保原构建配方，`scripts/renderer-test-env.mjs` 的prepare在原image内复制/opt/orafo-renderer到/opt/orafo-renderer-test、仅叠当前renderer源码并逐profile验证，另接专用PG/Temporal/storage。不要直接执行历史部署脚本或替换固定pin。Interview/LongVideo四项当前明确fail及ProductVisual/Narration union等条件skip均待该环境真正恢复后fresh验，不计通过。只读审计 `canvas-runtime-fixed-dependencies-blocker.json` 保exact检查、原proof/profile SHA与缺件清单；本轮未pull/build/更改主服务或模型。

### 10-24 免费主台链与最终差集收口（16:30 UTC，收费与交付未完成）

以下为本轮当前事实；前文15:25的“九批在跑/HTTP待补”以及更早未部署段落保留为历史。用户本轮已授权部署、真实模型整链、剩余检查和Git分叉处理、验收后提交推送；新增收费仍须实际范围获批。本轮原三岗 command `b7f835c4…`，模型MiniMax-M3、最多12次、每次292/最多3504积分、价目api-cost-2026-10-19，原quote/input/code/CP41/target均冻结；GET与DB相同、整页刷新逐字不变、admit按钮disabled，admittedPlan/reservations/outbox/contexts均0。未收到费用批准，不能声称完整真实模型、多岗商业质量或总目标已验收。

受控主台免费链已经实际完成：公开网页 `ee19977d…` 单次dispatch1成功并证明终止，五原产物SHA核同；主代理实际点下载link取得17972B PNG，SHA d93c0024…匹配。最初将异步link当button造成CUA超时仅属UI自动化诊断，无业务重派。390×640/320×568在history显式返回后结果可读，document宽390/320、dialog366/296、320截图260px，无横溢。后续整页刷新找回原六脚本状态、两CP与baseCP41；原42结果可键盘Tab聚焦44px下载按钮，稳定短屏截图已目视。390首次过渡中的572px仅诊断，采用stable截图。证据在本机evidence/r12-main-acceptance-20261024。

无网Python先前 `15c73618…` 真实send_committed1后python_failed，失败原ID/日志保留；真正根因是daemon umask0077将driver输入目录0755/文件0444削成0700/0400，guest降65532后无法读program.py，隔离同509B代码+163B输入实际PermissionDenied已证。生产只改runsc_linux.go明确输入目录Chmod0755及固定只读输入排他fd.Chmod0444，并加input_permissions_linux_test.go；未改全局umask/guest/rootfs/profile，五文件guest诊断增强只在owned诊断，不入产品/不部署。真实原profile runsc5顶层5子、非Real17顶层5子均pass/0skip；主台同CID仅旧outer PID306 TERM一次换新1248/bin e310bc14…，未重启容器，657原rootfs/元数据/runsc/profilebce3/PKI及35旧journal不变。

修后主页面一次新 `c337c20b…` 读取163B输入得41，CP41=680568eb…/57B SHA d85f0357…；一次新6c568…从CP41得42并存CP42=0e6758…/56B SHA e19e8335…；restore CP41后一次新69bad…再得相同42/SHA，主代理实际下载新JSON核同。三项均dispatch1、termination/sealedtrue；stop新627a…仅一次cancel，主代理先实见running，后cancelled/dispatch1/terminationtrue/sealedfalse/0产物/runscnull，独立检查代理未采running现场不冒作第二份实见。原6fcc因900秒deadline届满先拒绝resume、后显式stop，没有重派原Run。旧35journal加四新=39；原unknown完整3行/38事件、held32/usage5、原资产未采用均同。69bad曾有到15:52:44的既定5min保护租约，未SQL清理；不凭时间推称已释放。总回执python-main-free-chain-readonly-2026-10-24T15-50-19.349Z/receipt.json SHA b228e259…，检查点重复GET原hash同。

普通node scripts/dev.mjs已实际接管固定v6controller：旧proxy37800按marker停止一次，新parent41852/proxy14660，API/worker ID/PID/StartedAt同，非重启后端。新55项临时目录/fakeNode边界与完整根Node192项pass/0skip；noWeb与未知/缺值profile均不能绕过固定config，bad config failclosed，原运行配置6094与服务不改。原根既有HOST通用转发漏件仅同一行补入integration，Vite host仅补同一process.env规则，保fs/helpFontRoot安全代码；55复验通过。Norton为用户明确批准的专用信任，原web同CID仅stop/start各一次后strictTLS/DNS及14GET通过，不关闭校验。

最终源码补验保留每个版本：3378f543…旧2513backend做766清单九批；9f8d3dbd…仅两sandbox文件的2514源做47受影响+隐私；3f5e877e…仅两Story fixture scope修复；最终22f986fe…2515源再补严格Story道具兼容/费用后末门。Story正例正式take.select后再freeze，普通entity.create只scope新entity，binding保双方expectedRevisions；生产不得自动采用。旧私有Run原ReferenceFence/ReferenceAssetIDs/ExecutionDigest不回写，只从校验通过的原Source.Target与完整prop冻结ID/rev/Take/SHA/Binding派生局部校验视图，同现PG完整集合核对；父Production→project→prop→Run顺序在Meter后发送前再核完整三图和权限。新3顶层15子pass，旧8+全部普通ReferenceFence/ShotProp共33顶层69子pass/0skip；未知原attempt恢复/不重发也通过。只退回旧late谓词的负控1顶层4子全部fail，前三实际越门禁到本地provider completed、撤权在provider后才被发现；修复版同原op not_dispatched/released/End和零新增provider全核。v1两子仅误期望错误码而失败，按既有GENERATION_NOT_ADMITTED+exact story_reference_invalid中文更正测试，原失败未覆盖。两审后仅八批准路径copy/stage，main113不回灌Story新修复。

逐实际JSONL与新binary-list去重：Harness原766+新增2=768，742顶层pass/4fail/22条件skip、1077子pass/0子fail/16子skip，pending0。原九批484=453pass/7fail/24skip；三旧Story fail现已修、两WorkspaceRealHTTP条件已在独立mTLS/原bce3/e310真实runsc实际补跑2pass/0skip（41/42/恢复42/旧writer+stale epoch拒产物），旧skip保留。该union不是单次最终源全768fresh；新8与47/隐私及其他不受影响证据分别有SHA/来源桥接。harness-combined-final-coverage.json与各raw JSONL保留。

HTTP旧377联合覆盖310pass/3Canvas fail/64skip仍绑定旧3378/efcdd源与新补验；最新e9dcc新增两HTTP测试后，对最终2517backend SHA542cf7ad…重新编HTTP二进制364fd1f7…，实际-list379。真实Cookie管理生命周期/普通owner拒绝/撤开发者/CAS/原GET回执专项fresh通过、0Runtime/provider；新BrowserFixture opt-in未启明确skip，不将20分钟长驻fixture冒本轮UI通过。最终实际联合379=311pass/3fail/65条件skip、pending0，非全379最终源fresh。先前六Linux失败是只读/root/.cache/orafo，XDG_CACHE_HOME=/tmp/orafo-cache后同源同bin六项新pass/4子；原失败留。httpapi-combined-e9d-final-coverage.json逐名对应。

固定Canvas仍是7个明确fail（Harness4、HTTP3），另21个Harness Canvas条件和1个原JPEG可选样本未验；不能报整仓Go零失败。恢复须原镜像8dff6d…及8a8083…、原Node24.16.0/Chromium153.0.8010.12/renderer与字体profile pin。Docker image inspect及全部现存/停止容器均无这两原ID，受信registry地址/RepoDigest和五份离线依赖清单未找到；官方Playwright现有Node24.21.0/Chromium156.0.8078.4实际不同，不能替代。精确recipe/字体/profile恢复前提见前节和canvas-runtime-fixed-dependencies-blocker.json，不猜构建或放宽hash。

新远端e9dcc2e的5提交/46路径已保双方整合，11冲突仅七登记与四生成；Git HEAD快进e9dcc、MERGE_HEAD原384保留，未commit/push。savedTree e60926c7…、结果tree e1bfa949…以及HEAD/MERGE/index、33821路径manifest和187固定raw副本均留。write-tree更新cache-tree扩展导致index二进制hash变化，前后stage entries实际同8a53f6…，不当stage/blob漂移；187原bytes仍精确。远端5web生产源与新2HTTPtests保原管理权限/确认/取消。最新810web/881输入冻结f04e8320…新整仓tsc、test-studio、Vite2656及旧默认lib范围Vitest3351pass/3条件skip/0fail（当时组件8项未纳入），source/mirror前后零漂移；不能用旧3359或229冒新源。Node192及HOST55为各自精确后续源回归。

最新备份在本机backups/2026-10-24T16-17-06.419Z：三个数据库各自exported snapshot实际network-none新PG恢复，356表/19857行逐严格hash相等；183媒体117823213B、两CP、39Python+15web原journal/unknown38/usage5/held32/原b7f准入0/主CID与6094配置保全。首live守卫拒收原证据保留，唯一Council五字段心跳由部署源确认，正文/行动/四旧child同，补充85106e…；恢复回执96ee1c…。这是三份各自一致快照的实际恢复，不称跨库全局原子或重启恢复。全部运行证据/原件/备份只留本机；最终secret/home/diff和Git验收后再由主代理决定交付，3504未批继续保零商业派发。

最终默认前端覆盖补核（16:34 UTC）：原3351少8并非测试删除，Vite test.include当时只有lib；旧3359曾用独立dual-glob配置。现最窄将components/**/*.test.tsx正式纳入默认配置，默认完整3359pass/3原条件skip/0fail，逐测试名多重集合与旧3359清单完全相等；210passFiles/2skip，最终tsc与Vite2656通过且201产物SHA全同前次。最新881输入a05e5404…、Vite raw2d9dc7ae…/GitLF9ecf685c…前后零漂移，host/fs规则保持；旧3351及漏测归因保留，最新回执frontend-final-e9dcc-default-coverage-v2-20261024/completion-receipt.json SHA db746c6e…。本轮root Node192与HOST55仍是各自精确受影响回归，不因加入默认组件改变根Node业务范围。

固定Canvas精确依赖恢复窗口（16:35 UTC）：主代理已另行核到官方精确Node、Playwright1.63/Chromium1243及Debian归档的可取得来源，并授权部署代理仅在新clean4a804派生候选恢复闭包；原镜像缺失事实保留，新候选不冒原imageID。须先逐项核原124profile、287browser、44linked及offline smoke全一致再审核补跑剩7；不改固定profile/hash/pin、不动主服务。目前恢复准备中，7个旧fail/条件skip仍按各原receipt保留，未获得新运行结果前不标通过。

## 2026-10-25 R12 协作文字任务的最后派发闸门

独立 `unfinished-collab-send-fence/orafo` 树从根已合包 `f5ebc31b`（含 R12 `1d012888` 与 ZIP 132）接续。发现 `CheckProductionAdmission` 只在 PrepareAttempt 前执行；随后 Meter 预留可能等待，父任务/原 Run 在此期间暂停、取消、撤权或来源变化后，原路径仍可能调用 Gateway。`providerContext` 的按秒 cancel 观察不能代替首派前的 pause/source 闸门。

新检查仅放在已 owned 的新 attempt、Meter/模型准入之后、Generate 之前；原成功/失败/response_received、原供应商票据和 unknown 回执路径不挪动。先重核冻结配置、价目、checkpoint 和历史，并只比较原 render hash，不替换原 prompt/model/request；随后短 SQL 事务按 parent→Run 顺序读取当前 control、完整 Scope/协作代次/冻结输入，并复用原任务、依赖、素材代次与当前项目权限检查。checkpoint 外部核对可能等待，因此最终来源/control 事务放在它之后，Provider I/O 之前即释放全部 SQL 锁。不宣称数据库与外部请求为原子事务，也不把迟到的未知回执改成“未派发”。

拒绝沿既有 `finishProviderResponse` 保存同原 operation 的 `not_dispatched` 失败回执，释放 Meter 原预留并结束并发槽；协作的原 attempt/调用准入记录仍保留，不新建代次或自动重试。故障注入都在本机假 Meter 的 ReserveProvider 回调中执行真实 PG 写入及原 pause/cancel 接口，供应商仅本机 httptest 文本协议：正常冻结请求恰好 1 次；pause/cancel/仅 child control/source 更改/原件撤回标记/撤权/task generation/绑定或配置更改必须为 0 次。原件撤回只改原 source generation/tombstone，不物理删除；首轮夹具误删有 FK 保护的 assets 被 PostgreSQL 拒绝，该失败日志保留，未放松 FK 或源检查。原 unknown 在来源变化或 pause 后不得新增 Meter/HTTP、释放或重写原 Request/Render/Certainty。

当前实现只改 activities、新 guard、新专项和本交接，不改六账、Wolf、合同、共享服务或付费权限。固定合包已实际通过完整 `TestDocumentCatalogCoversMigrations` 和 132 非快照/非分支复制专项；API/worker 编译通过。最终协作专项数量和实际 Git 回执随后追加，本机日志位于 `.local/collaboration-send-gate/`；旧媒体、Manus 比较、共享部署和商业质量仍保各自原门槛。

实际冻结复验：完整 `TestCollaboration` **14 顶层、含子例 41 项通过，0 失败、0 跳过，80.998 秒**。含原三岗独立循环、返工/取消/预算、工具原 ID 丢回执恢复，以及新增 Meter 等待后 10 场景和 unknown 两场景；正常恰好一次本机请求，其余新反例全部 `not_dispatched`、Meter released/End。仅撤掉最后 tx 门的负控中 pause/cancel/source-changed 三例均实际多出 1 次本机模型请求且假 Meter 已 settled，直到发布才被拒，按预期三子例全失败；这证明原缺口在发送前，不能只靠发布端拦截。负控后源码原字节恢复，guard SHA256 `605f9642f46a6863c53bd1755a69d09bee076264cf951643f7ceca0b3c9ac64e`；正例 `final.jsonl`、预期负例 `negative-control.jsonl` 与恢复版回执分别保留，不混称全绿。提交 SHA 以随后的 Git 回读为准；所有运行证据只留本机。

恢复版同三子例已明确重跑 PASS/0fail/0skip，12.913 秒（`restored-control.jsonl`），每例重新守住零本机 provider、原 `not_dispatched`、Meter released/End；恢复前后 raw SHA 完全相同。最后限定 diff 检查与暂存 `data:home:check` 均退出 0。

## 2026-10-26 canonical WebMCP manual遗漏补回

原10-24真实兼容运行源曾修manual并验零Run；最新canonical81ee1f20却漏了该参数，不能拿原部署回执证明主线已有。此轮在原call显式manual，保其他创建/Skill/自动按钮。旧冻结包普通App注册callback真实多1个POST /runtime/runs，所有网络由隔离fixture阻断，零真实模型调用；新包四种创建+非法参数5/5通过，只允许原工程建图命令、无Runtime/报价/采用请求。浏览器注册桥为测试注入document.modelContext，不当原生WebMCP浏览器发现已验。证据.local/webmcp-create/before-fix-runtime、final，原稿与原unknown不动。
