# R-1021-06 当前新库主台启用实际回执

本文件来源：R06已推送提交c4d0e0e912941c35b7eeece46d0eb5398a2b94f5，原历史回执按原时点保留。此后OS重启及R12单人恢复、新兼容候选见[当前批次](R-1021-04-12-compatible-release.md)；不以旧五PID和旧03:33快照当当前在线或静默证明。


2026-10-21本机日期，以下运行时间为2026-10-22 UTC。本文件接续同一R06，记录当前结果、两次失败及第三次接入；原实现见[执行交接](R-1021-06-product-team-execution.md)，早期目标核查见[早期准备及后续状态](R-1021-06-main-activation.md)。历史快照不冒充当前状态，原件在本机忽略目录，不随Git同步。

当前结论：固定版本主台接入、设置回读及电脑重启后的恢复已完成；一次获批M3在原529未知处保留，AI已关闭、日程false，execution配置保留true。真实商业自主改码/检查本次尚未进入，旧任务恢复另列未验。最新现场见末尾“电脑重启后恢复”；前文PID和维护状态只对应各自时点。

## 人类授权与当前范围

本聊天用户原话，由根代理核对原消息后逐字转交：

> 先用当前新库把产品团队接起来，旧任务恢复单独记着，继续把新版在主台启用，别卡在这里。

当前新库先接入，不以寻找旧工作室作为本轮部署前置。旧工作室/昨天任务恢复仍单列未验；未导入或覆盖旧数据，不把新库冒充旧恢复。

根代理随后通过异步选项取得人类明确批准：一次真实MiniMax-M3试运行，最多27次调用、每次1500输出token，按输入2.1/输出8.4积分每千token实际计量，最多一件隔离源码行动，每日日程保持false。这是本轮一次授权，不放开第二份日报、额外开发行动、媒体、自动合入/部署/采用或unknown重派。调用次数及40500输出token不是货币硬预算，输入长度影响实际积分；本次实际4Run/6attempt、45已结算另32held见后文；未知部分没有最终计费结论，不能写零费用或成功。

## 第三次接入与设置保存：已核

- 固定运行源码 `229a4aa30068a552803b2701491298074675be6f`，tree `1cab0bfb32f898d081749d7b4688e5d8e5c707f8`。最终文档只改原task树，不修改冻结runtime。启动适配另为 `799da62d89d0a32c9a819da3817efb1df9238ed9` 三文件提交并推送；shared按CAS只接两个启动源码文件，测试文件未覆盖shared，799不是后端版本。
- 当前计划SHA256 `791278450ae1db8fa1430d5ee9bbe0bc075744cec53b0b8280a5659c723c0d66`。第三次候选于02:34:04.550启动：wrapper46144 → supervisor45220 → worker62632/API30284/web67564；5173归67564，8790归30284。父子身份、程序哈希与监听归属均核对，不从共享脏树重编候选。
- 02:46:04只读验收：live/ready/version及web均200；版本229a4aa30068、dirty=false、迁移头 `096_support_feedback.sql`、价目版本 `api-cost-2026-10-19`。91项冻结Git迁移与DB checksum全部相等，无缺漏；不是忽略新增095/096或降库通过。
- API SHA256 `7085964b94780e051594f98db34d0e74482d8d00a9ff93fb341fa443acee66c3`，worker `c4eea0dc5b2aea7ff63dc635b9ee1094acccda81e2466d949f4905387889e36f`。worker注册与ready日志无错误只证明就绪，不当已完成开发。
- operator绑定SHA256 `32441a365c2b052515be802cab8d29e0ffe967787bdae2d3db970ddc91f29e80` 已由新进程读取。只读核profile dev、当前owner/workspace和固定runtime匹配，必需工具及文件存在；检查器为backend-compile/go-domain/source-syntax、requireCoverage=true。主台保存execution=true经过原服务端Ready门禁。
- 根在真实owner「本机创作者」、工作室尾号ff13ea9d、实际1920×855主台于02:47保存v3/duty/execution=true/27调用/1500输出、AI=false、日程false，UI显示已保存；02:49整页刷新同值。截图 `.local/r06-main-operator-compatible-20261021/main-settings-saved.png`。这是实际主台保存回读，先前5211离线控件验收不代替此项。
- 02:54:13只读DB回执：从无持久行的有效默认revision1变为持久revision2，updatedAt为02:47:12.914175+00:00；上述字段全部匹配，actor为当前active owner。此时余额2,403,025（订阅2,400,000+allowance3,025），Run/attempt/hold/usage及Council报告0，13类受保护账本摘要与切换前全部一致。仅Council配置新增一行；既有domain outbox20/pending20保留，不能概括全库outbox为0或承诺其他任务全库不变。

该02:54快照是后来AI开启与获批试跑之前的基线。后续一次M3批准不倒改旧设置快照；随后主台AI开启并实际开始一次原报告；03:19已关闭AI、revision4同值，见下节最终回执。

本机原件：`.local/r06-main-operator-compatible-20261021/acceptance-third-switch-2026-10-22T02-46-04-087Z.json`、`acceptance-owner-settings-2026-10-22T02-54-13-007Z.json`、`startup-promotion-receipt.json`、`switch-via-dev-receipt.json`。验收子代理只读脚本没有浏览器/付费调用；实页证据来自根实际点控。

## 两次失败与兼容修正：保留历史

1. 首次候选曾短暂health回f979/094。外部WorkBuddy60684从shared `scripts/dev.mjs`同时起组抢8790，candidate API48216退出1，supervisor62828按fail-closed全停自己的组。API日志在2026-10-21T18:03:40.7795642-07:00记bind失败；01:03:40.785Z监督器记code1、`child exited; no blind restart`。“API listening”先于真正bind，单条日志不能证明上线。
2. 外部API47404/worker67592/web70392随后运行并执行 `095_sandbox_python.sql`、`096_support_feedback.sql`，原094 guard失效。本轮没有重试旧094候选或降库。迁移按完整basename识别，095sandbox与尚未部署的095creation不是同一个账主键，未改名或删除旧迁移。
3. 兼容源码以3084228c为共同基线，在ce85准备树保留R06最终29个保护路径与price/master，核共享实际43差异并合入必要server/openapi注册，共45路径；保留已运行Python/support/storage差异不当新功能实施或验收。新源码固定229，91项Git blob迁移逐项核当前DB，计划SHA `0ea7b59df4f659f00afd3853f74faa2914735d08777afd56f2b4b0626bd6cc22`，2236项、45写、0删、2191保留、0冲突。旧plan因CRLF rawSHA不符被正确挡住0写后，改用实际rawSHA+LF双核，不绕守卫。
4. 第二次切换01:53:23.917Z开始，supervisor13448/worker41228/API29268；外部WorkBuddy45336/API39832/worker46004/web68664再次竞争。候选API退出1，01:54:33.259Z守卫停完本组，pendingPids=[]，reason为 `owned startup failed: spawned child identity could not be verified: api`。原件 `supervisor-state-confirmed-failed-second.json`；不是稳定上线。
5. 启动适配799为固定候选加入明确私有opt-in、实际父子进程/CAS与fail-closed接线，第三次才取得上述稳定接入回执。两次旧失败及各自日志/进程均保留，不抹去失败或将第三次写成未经核对的盲重启。

## 固定源码验证与实际边界

- 根的最终Node启动适配13/13、CLI29/29、完整web类型与构建、667实际路由合同生成通过。Node原stdout工具49c541；799三文件适配测试与后端229分开标识。CLI初missing ajv-formats由本树独立node_modules junction复用锁依赖解决，未改shared依赖；根目录无tsconfig的调用改为web/tsconfig。
- 229源码八组Go实际PG回归108个顶层测试通过（含子例247个pass事件）、3个顶层条件跳过：external fixed sources未opt-in、main v2 prompt preflight未opt-in、Windows FrozenImport符号链接权限。八组退出均0；247包含139个子例，不是247个独立顶层测试或250全过，也不是零跳过。原件 `.local/r06-compatible-source/checks-2026-10-22T01-42-48-852Z/receipt.json`，该验证无真实模型，不证明商业内容质量。
- 原行动/Run、源码读取、局部补丁、匹配检查与跨日报接续已有独立PG/Runtime及离线组件证据。当前主台部署与设置已实际回读；本次真实M3在原529未知处停留，尚未进入自主改码/检查，无可交付的开发行动或代码差异；不提前将执行细项升档，商业判断质量也未验。
- 用户的旧工作室/昨天任务恢复仍未验。当前新库部署不解决旧数据连续性，不找不到就重派unknown；不自动合入、采用、改价目、降库或覆盖他人服务/账本。

## 一次获批M3试跑：03:07在途未知

- 原报告02:59:47.418387+00:00创建，03:07:06.650233+00:00只读进展仍running；冻结v3/duty/execution=true/AI=true/日程false/27调用/1500输出。4个Run中3succeeded、1waiting_external；6个attempt中5succeeded、1unknown_outcome，原上限未超。
- 该时点已reported输入14,924、输出1,476 token，5条provider_usage；已结算45积分，另一个hold保留32积分、pending_reconciliation。45不是最终整轮费用，32不是已结算，不能将77写总价、未收费或可免费重试。actionCount0、developmentExecutionState为null，尚未进入自主改码/检查阶段。
- 未知operation尾号cad0d68f-step-0001，03:01:09.122有意图、03:01:11.764收到PROVIDER_HTTP_529，Retryable=false、无providerJobID、tokens0、无usage。当前源码M3是同步POST，529按>=500保unknown；没有text的原providerJob GET取回实现。原Council GET只回读持久报告，不替供应商确认，不重派/取消/resolve/refund。
- 页面业务状态counter的SQL排除了data含councilReportId的Council自身Run；页面0不等于DB无在途。本轮代理signal只是登记‘执行已开但标题仍在边界内持续观察’的建议，不是用户新需求或已完成改码。signal内误写web/src/components/council.tsx，真实路径应为web/components/council.tsx；原冻结报告不改写，只在此纠正引用。
- 本机进展原件 `.local/r06-main-operator-compatible-20261021/trial-original-progress-2026-10-22T03-07-06-780Z.json`，reportIdentitySHA256为96e892e705f08ad2aedf352a08a11f86aa69a8ee707e9d26599a0ff0e2f8a3e4。未知原operation的凭据/正文不入Git。

## 03:33最终设置与原未知保留：已核

- 03:19:50.910964+00:00主台保存关闭AI，03:21整页刷新同值；DB持久revision4，v3/duty/execution=true/27调用/1500输出、AI=false、日程false。03:23原Council GET仍可读3/4进度，按钮禁用、文案“模型已暂停”；截图原件 .local/r06-main-operator-compatible-20261021/main-settings-final.png。这里的有效暂停不改写DB报告state。
- 03:33:12.862Z最终只读原件 .local/r06-main-operator-compatible-20261021/trial-final-frozen-unknown-2026-10-22T03-33-12-863Z.json，SHA256 0987303e583bf06cb8eb831a7bd27bb4d7d1f3b6b3157264f6c4b35107cfa8ab。仍为原4Run/6attempt/6holds/5usage，45已结算另32held，billingInflight0；可用2,402,948比试跑前少77，这个可用差值包含32预留，绝不是最终费用77。没有新派发、取消、resolve、reconcile或refund。
- 原未知operation没有providerJobID或providerRequestID，本机原spool.json及.tmp均不存在；没有可证的原响应可补入，529保持unknown_outcome及32held/pending_reconciliation，不视作失败可重试或未收费。
- 原Temporal workflow仍RUNNING，共38条history，无pending Activity/WorkflowTask，最后任务03:01:11.912401493Z完成；workflow在waiting_external等待原控制信号。本机无pending Activity/WorkflowTask；不能据此断言上游未处理或未收费。报告持久state仍running、revision436，AIoff后no-op claim/checkpoint仍可变更报告元行；不能写DB report paused或整份report hash不变。
- 最终原件精确核原4Runs/6attempts/6holds/5usage、unknownBudget/一个hold slice、14grants、一个outbox、5events及一个checkpoint的核心行摘要，未改原身份/费用。报告、配置及读取时点的元信息与核心保护分开；全快照摘要4c1c555f814852f36ea8f137cfe5662a669e58cee7c6ffff1b48ba2ef3602926只标本时点，不承诺整份报告后续不变。
- wrapper46144/supervisor45220/worker62632/API30284/web67564五PID及程序身份稳定，runtime229 tracked clean。AI关闭不挡原owner的Council GET或已派发结果归属；它会停止继续编排及新派发，不制造供应商回执。

## 仍未验与后续维护边界

本轮商业自主改码/检查未进入，原529无最终供应商结果/计费结论；旧工作室/昨天任务恢复是另一项未验，不能混成本次新529。不得重开原报告、换ID、追加第二次收费或用新行动绕过未知。

旧部署guard/plan的零历史与unknown/held守卫继续严格，试跑后不能原样复用。仅可评估“唯一原未知且同核心冻结”的独立维护合同；本轮未写例外、未切下一批、未停止本组或改变未知费用。private refresh只有纯fixture验证，不是生产dryrun/prepare或启用，当前unknown+held32及原RUNNING workflow仍应被严格拒绝。不能因只读诊断通过就去取消、退款或清空历史。

## 电脑重启后恢复：2026-10-21 22:43 PDT（10-22 05:43 UTC）

- Windows于10-21 20:52:57 PDT重启，前文五个PID消失，旧监督器状态未完成正常停止；这不是本任务发起停止。04:19 UTC先核持久原件，原任务/费用核心行及配置未变；原报告元行revision436→476单列，不声称整份报告字节不变。
- 唯一集成人把恢复窗口交给R12维护方；根只读复核和转交问题，未并行启动/停止。R12独立计划v3恢复同一229固定API/worker及原前端覆盖，不复用试跑前的零历史guard、不改旧plan或controller pin、不追加迁移。先备份294表/402行、91迁移、3资产及133媒体；逐段启动API、核原数据，再启动worker、核原数据，再启动web、核原数据。
- 根复核发现Windows TCP State数值/名称差异与operator绑定缺少必需核验两项，维护方在v3修正。旧失败日志保留；v3 `restore-v3.stdout.log` 返回 `restored:true`、`controllerPinChanged:false`。新组ID为 `9f277fa8-403a-4fa0-8b83-06cf9a9a244d`，supervisor35244/API38848/worker42240/web8764；8790和5173监听归属已核。API版本仍229a4aa30068、dirty=false、迁移头096_support_feedback.sql；worker进程存活并连接本地Temporal，不以此冒充商业执行成功。
- R12只读原件 `emotion-creation-wave1/orafo/.local/emotion-main-validation/runtime-observation/post-restore-v3.private.json`（05:45:08.140Z）仍为原4Runs/6attempts/6holds/5usage、45已结算另32held；配置revision4、v3/duty/execution=true/27/1500、AI=false、日程false。原Temporal仍RUNNING、38条history、无pending Activity/WorkflowTask；没有新调用、改码行动、采用或核账处置。
- Temporal旧摘要算法是原CLI stdout UTF-8去首尾空白后SHA256；根用相同只读命令重算为 `e434ed8d189d67a38b17814d1d9018a491fc26be6212d53a467967b1004e1bf4`，与03:33及重启后原件完全相同。R12 parsed JSON摘要 `abcda55e2cbef8f79c0af7b88bc28d16083ce33c33aa6a94f095c36a4b1e6119` 是另一表示，不能互相比作历史变化。原PG摘要按服务端UTC、原SQL行投影和原jsonb键序核对；客户端日期显示不是SQL时区证据。
- 根在恢复后的真实1280×720主台读取原报告3/4进度与等待原回执，设置页再次核值日/开发检查true/27/1500/AI及每日false、保存按钮禁用。截图 `.local/r06-main-operator-compatible-20261021/main-after-reboot-settings.png` 留本机。页面顶部“正在讨论”仍是持久报告state，正文“模型讨论已暂停”是当前有效开关；未把DB state改成paused。
- 恢复不扩大一次M3批准，不重开模型、每日任务或原unknown，不把当前新库当昨天旧工作室恢复。旧运行controller pin未改，后续维护须沿唯一集成人和当前R12新组的身份/状态协调，不能直接再次执行旧启动计划。
- 唯一集成人已确认收到R12恢复闭环及根的实页证据，维护窗口仍由R12独占到后续候选升级/消息验收；本任务不接管下一批部署。中央六账及Wolf总状态由唯一集成人在canonical树统一整合，本次跟进只提交独立R06交接与本任务文档检查的bug记录，不覆盖共享或canonical文件。任务树的功能投影生成/检查通过；本节不新增功能或提升商业改码/旧恢复进度。

来源回执：上述恢复跟进来自R06本地提交`e73bafe232600ab89eb56eb86f49c5f5a89a64e4`，只消费该交接与其新增bug记录，未合799启动适配或覆盖其余业务。R06对此次正常push已被Gitee容量1033.254MB>1024MB拒绝，远端该task仍c4d；根未把本地e73报为远端可拉取，也不重写历史。

## 本次文档工作

子代理只在原task树维护本轮21项文档/OpenWolf和features投影，业务源码、固定runtime229及服务不改；不新增模型、DB写入、测试或Git提交。root负责最终串行实页与费用回执、显式stage/commit/push。features生成检查与文档差异检查按本轮实际结果收口。

## 2026-10-25 原529与账本只读复核

R-1024-03根按原来源给定后缀/工作室定位，未另建任务。通过现存`orafo-v1-postgres-1`的`orafo/public`、强制`PGOPTIONS default_transaction_read_only=on`与显式`BEGIN READ ONLY`查询；helper调用3次actual exit0，只取已知Run/operation、错误code、固定结果键存在与原账本关联，不读prompt/render/request/供应商正文或凭据。没有启动API/worker、供应商查询/POST、迁移、结算、释放、取消、reconcile或refund。

2026-10-25T13:07:40.754841Z，同工作室`48dfc4bb-9125-4c8f-be80-465fff13ea9d`、原报告`3b34c930-a5dc-4cb2-b278-cc74d2ff8e77`仍为4Run（3succeeded/1waiting_external）、6attempt（5succeeded/1unknown）、6hold（5settled/1held）、5provider_usage。已结算45，另预留32，不能合称最终费用77。原Run `1af9ef37-6a30-531b-8ef5-26d9cad0d68f` / operation同ID`-step-0001`仍waiting_external/unknown_outcome、`PROVIDER_HTTP_529`；结果没有text/providerJobID/providerRequestID键。原hold `5a2b988f-3c93-46b5-9f13-eae8dc4bb3b3`仍held、reserved32、settledNULL，该Run关联usage0。无reported用量不等于可确认供应商未计费，不能自动退款或重派。

完整SQL/只读原件仅根独立树`.local/original-known-holds-models-20261025.sql/.log`（日志SHA256 `9a435cb3e672c45450bbc29cac853f62cfea4a01a2ebb781e5aeeb18566496ee`）及`.local/original-r06-report-known-metadata-20261025.sql/.log`（`35f8fb1e8779d6c2d313dccd5548535ebc0949d49ae797125d529dfc2b86b3ab`）。只记录原冻结现状，不证明真实自主改码/检查已发生或unknown已解决；仍无text job GET可凭原票据回取的实现证据。
