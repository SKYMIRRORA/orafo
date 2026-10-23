# R-1021-06 当前新库主台启用交接

## 2026-10-21 PDT 后续实际状态与兼容候选

下文45路径/667合同仅为首轮准备时点。R06最终运行源码229、91迁移和主台保存/刷新回读随后已核；其一次获批试跑在529处保原unknown与held，最终文档提交c4d0e0e912941c35b7eeece46d0eb5398a2b94f5留有完整回执。本轮不把该21项文档或799启动适配未经合并地当本分支源码。此后OS于2026-10-21 20:52:57 PDT重启，旧五PID不在，旧状态不是正常stop回执；R12现唯一恢复操作人，先审新维护合同恢复原229/91迁移与现行UI，不复用零unknown旧计划、不等新功能或未知最终结算。

根新候选基线9920（229与f0普通合并，106路径/1724运行输入）现另接消息后端并补113，684操作/626路径/1822schema；验证和待部署边界见[兼容批次交接](R-1021-04-12-compatible-release.md)。该源码、独立PG与构建结果不代替主台恢复或升级回执；03:33保护数值仍是历史时点。


2026-10-21，本轮用户授权与执行准备摘要，非全文。沿同一需求进度前进，不新开需求编号、不回写历史时点。原实现与隔离验证见[执行交接](R-1021-06-product-team-execution.md)。

## 当前授权和目标

用户已明确授权使用当前新库启用产品团队主台，旧任务恢复单列未验。实施先采用最低值日开发档（v3、execution=true、27次、每次1500输出token），模型讨论与每日调度均关闭；部署和主台保存回读准备中，尚未部署；operator绑定文件已写，服务能力回读待重启后核对。新收费须先核实际模型、价目与本轮范围并获批准，不能因27次或输出token上限推断货币硬预算。

上述值日档是落实启用授权时采用的最小范围选择，不写成用户亲口选定全员或批准新收费。仅使用当前新库及其现有所有者；不创建账号/新工作室替代旧工作室，不恢复、导入或覆盖旧库。昨天的原任务与旧工作室恢复始终单列未验。

## 准备与实际运行分开

- 准备树：C:/Users/qianye/.codex/worktrees/product-team-runtime/orafo，codex/product-team-runtime，开始HEAD f979a2e255c4316a431a42adc4cbdc6621dac511。本轮主代理复制四个前端候选，回报其中三份与f979等同、仅Council.tsx有实际改动；另接R20原CouncilCSS快照与render专项新增两项，不改后端。主代理亲跑runtime完整类型检查exit0（chunk `98856c`）、61/61专项零跳过（chunk `7c3dd1`）。该检查只对应当前准备树，不当主台已更新。准备源码与文档将先由主代理统一提交，最终部署另记实际提交/tree、API/worker SHA256与前端manifest，不把dirty树名字当固定提交。
- R06原源码64018676、回执902ee4fb已在整合f979a2e2中；原任务树后续文档HEAD061bbc47不等于当前部署源。旧release.json中f979程序标deployed=false仅是历史构建证据，不能当live。
- 本轮只读当前 /health/version 回200：commit=3084228cec43、dirty=true、priceCatalog=api-cost-2026-10-19、migrationHead=094_drama_agents.sql。该回执只说明读取时的live版本，部署后须重新读；不是新版本已上线。
- 同次只读主PG事务观察runtime_runs=0、billing_holds=0，无持久化模型/价目目录；不据此宣称旧库为空或旧费用已清。历史备份、原库归属与恢复另行核实，不在本轮覆盖。
- operator正式绑定文件已由主代理安排写入共享树 `.local/council-development.json`，本子代理只读核SHA256 `32441A365C2B052515BE802CAB8D29E0FFE967787BDAE2D3DB970DDC91F29E80`。文件写入不等于旧进程已读取；服务能力回读仍待重启。部署、主台配置保存与回读尚未执行。本轮子代理未起停共享服务、未写主库、未调用模型，实际操作由主代理串行完成。

## 部署前审核修订（仍未部署）

主代理在正式替换前发现并纠正两项准备问题，均只修构建/启动准备，不声称线上已变更：

1. 原f979归档构建虽禁用了Go自动VCS标记，但没有注入本项目自己的 `buildinfo.Commit/Dirty`。该程序从共享cwd运行时仍会回退读取共享Git，误报308dirty。因此同一f979源码重新使用官方 `-X orafo/internal/buildinfo.Commit=f979a2e255c4316a431a42adc4cbdc6621dac511 -X orafo/internal/buildinfo.Dirty=false -X orafo/internal/buildinfo.Tagged=false` 构建到独立 `f979a2e2-stamped`，build exit0（主代理chunk `20aa66`）。该新manifest由本子代理只读核见sourceTree `357acfeb20d37a3c57882227ecb0e213f4de52bb`、deployed=false；API SHA256 `6EF16C4FE968E32CD1B5E5864F197F941EFF94A503ED17EE8383EE3F141FD53C`，worker `1174184EDAC8BF1FEDA526AA23ACBCFE8DA5D67ED00D13D5801D7FFD3BAE5025`。两批程序都未被本段当上线回执。
2. API和worker都会执行启动迁移，默认路径受cwd影响。共享树已有本任务未部署的 `095_sandbox_python` / `096_support_feedback`，当前live库为094。正式 `ORAFO_MIGRATIONS_DIR` 已选定并落盘为 `C:/Users/qianye/.codex/worktrees/product-team-execution/orafo/.local/f979-migrations`（operator.mjs第17行从其目录解析 `../f979-migrations`），不在r06-main-operator子目录内、不指向runtime tracked迁移目录或共享cwd。89个f979 Git blob按原始LF冻结，本子代理只读核实89个SQL、无CR字节，重算manifestSHA256 `bd7210262f079fbb8b4c61d950d13d4c506bdfb03efbaa167f86dd59eb3a20b0` 一致（chunk `5c289e`）。先前CRLF检出目录预演被严格校验正确拒绝，不能降低校验或改写已有数据库摘要；主代理回报DB89项checksum与Git blob LF相符、dryrun `11c258` exit0，只剩准备source commit未落。candidate与rollback同用该绝对目录并核blob哈希，避免回退时意外运行其他任务SQL；不降级或覆盖当前库。此时服务仍未停止，文件/预检完成不当部署或迁库已完成。

主台存储CSS缺失由原功能owner处理，未归入本任务业务源码修复。

## 先保存的配置和提示

| 配置 | 本轮最小准备值 | 含义 |
| --- | --- | --- |
| observationVersion / productTeamTier | 3 / duty | 值日档，旧日报不升级 |
| executionEnabled | true，仅operator可用后保存 | 执行权限预备；AI关闭时不派开发模型 |
| maxModelCalls / maxOutputTokens | 27 / 1500 | 本日报观察、讨论、最多两次综合修订及最多六步开发共用调用上限；不是金额上限 |
| aiEnabled / enabled | false / false | 模型讨论与每日调度均关闭，避免未批准收费或自动补跑规则日报 |
| dailyHour / timezone | 保留当前回读值；新库默认09:00 / Asia/Singapore | 不替用户改时区或启动时间 |
| expectedRevision | 使用刚取得的服务端revision | 冲突先回读，不覆盖或猜新revision |

保存前须fresh GET确认当前owner/workspace、automaticFixes=true和固定仓库/检查器；保存后GET与整页刷新回读同一工作室、同一配置revision。不能靠离线supported布尔值当operator已就绪。

适合给用户的实际提示：产品团队开发设置已准备，值日档最多27次、每次1500输出token；目前模型讨论和每日调度关闭，不产生新模型调用。批准本轮真实模型报价后，再手动发起一次值日开发验收。只有实际保存成功后才能把“已准备”改为“已保存”。

## 一次真实模型验收的报价准备

固定源码价目为 api-cost-2026-10-19，精确模型 MiniMax-M3，输入2100积分/百万token（2.1/千）、输出8400积分/百万token（8.4/千）。pricelist按每笔输入/输出各自四舍五入后相加，有用量最低1积分。现行Runtime先按原请求文本每rune×2估输入、输出上限预留；成功默认结预留额，只有reported按同价目计算更低时下调，unknown保held，明确失败或未派发释放。最终以原任务计量/费用回执核对，不承诺全部按reported无上限结算。磁盘安全行已只读核 `ORAFO_TEXT_MODEL=MiniMax-M3`，但磁盘设置与旧价目记录不能单独证明更新后的live通道；批准前用当前会话fresh GET `/api/v1/runtime/capabilities` 核实际能力/模型及固定程序哈希。本子代理无会话请求返回401，未读取登录凭据或密钥。

拟请批准的最小普通入口范围：当前新库指定所有者/工作室的一份值日产品团队模型日报，v3+duty+execution=true，最多27次真实文字调用，每次最多1500输出token（含综合修订和最多六步开发），当天最多推进一件允许的源码行动；不出图/音视频、不采用、不自动合入或部署、不重派unknown、不恢复旧库任务、不开启每日日程。调用预算共享且不保证全部执行或内容合格；输入用量按真实冻结上下文计费，27次/40500输出token不是货币硬上限。新范围未获批准前保持AI和日程关闭。

已核普通HTTP入口只有原报告生成、处理决定和综合修订；无独立“跳过讨论直接付费开发”普通入口。本轮不造隐藏收费验收入口。若当天已有报告、任一步unknown或预算/身份不符，先回读原记录，不新建第二份绕过。

## 部署与主台证据模板（待实际回执，不预填成功）

| 项目 | 必须记录的原回执 | 当前状态 |
| --- | --- | --- |
| 人类授权来源 | 本轮原消息/问答回执定位、当前新库、部署/绑定/保存范围；收费另批 | 用户逐字授权已补本文件后段；旧恢复/新收费边界保持 |
| 固定源与程序 | source HEAD/tree/dirty清单、API/worker SHA256、前端manifest与入口资源SHA | ce85首轮准备版仅历史；当前45路径兼容源已apply，667合同/CLI29与web类型已过，最终SHA、Go/PG和stamp待根 |
| 保护基线与回退 | fresh PID/路径/创建时间、DB/Temporal目标、迁移、Run/attempt/unknown/hold/usage计数；当前程序备份SHA | 待主代理采集 |
| 部署与健康 | 串行起停/替换原回执、更新后PID/程序SHA、ready和health/version、受保护账本不变量 | 首轮短时f979/094后失败/本组全停；兼容候选仍准备中未启用 |
| operator绑定 | 当前workspace/owner（必要摘要）、固定repoRoot、已注册检查与automaticFixes fresh回读 | 绑定文件已写且SHA已核；服务回读未验，待重启 |
| 主台保存与刷新 | 真实入口/视口、保存前后revision、v3+duty+27+1500+execution真、AI/日程假，HTTP与刷新回读 | 未保存 |
| 零新调用核对 | 配置保存前后原Run/attempt/provider_usage/hold与余额变化；没有生成日报/模型请求 | 待保存后回执 |
| 收费单独批准 | 实际模型/价目、一次27调用范围、原用户批准定位 | 未批准，禁止启动 |
| 真实执行与恢复 | 原report/action/execution/run、路径/差异/检查/费用；旧库任务另记 | 新商业执行与旧恢复均未验 |

## 本轮文档验证和Git

当前只更新本runtime独立树R06的六账、操作细项和交接；不抄其他聊天尚未合入的WIP。未提交Git，不操作master。实际features build及check通过108模块/87现行需求/656操作/256关系，原45历史模块待关联、27父档与18细项待核定保留；Git diff检查通过，无本子代理web/backend源码改动。初次文档核对工具chunk `8a3ca0`；后续部署回执收口后需再生投影复核，模板不等于业务通过。

## 2026-10-22 UTC 首轮失败与兼容源码冻结准备

本段为后续实际进展；上文“未部署/旧094预检/旧PID”保留其历史时点，不当最终现场。用户最新明确原话为：

> 先用当前新库把产品团队接起来，旧任务恢复单独记着，继续把新版在主台启用，别卡在这里。

这授权继续当前新库接入，旧工作室/昨天任务恢复单列未验；不将该话扩成新收费批准。值日27/1500、execution=true仍为最小准备范围，AI和每日日程保持关闭，主台真实配置保存回读尚未完成。

首轮曾执行受控切换：原组停止后候选短暂回f979版本、迁移094；外部WorkBuddy60684同时运行共享scripts/dev.mjs并抢8790，candidate API48216退出1，supervisor62828按fail-closed全组停止。原件candidate-api.stdout.log记录端口bind失败，supervisor-events.jsonl在2026-10-22T01:03:40.785Z记录api exit/code1，state为“child exited; no blind restart”。根随后核外部API47404/worker67592/web70392及095_sandbox_python.sql、096_support_feedback.sql已执行。原094 guard已不适用，未盲重试、未降库或改checksum、未报稳定启用成功；短时health与“API listening”日志不等于成功上线。上述PID仅是该失败回执时点，下一次须fresh核归属，不接管未知进程。

因此根另准备兼容当前库的固定源码，避免回退正在共享树运行的Python/support/storage等已有改动。本次是运行兼容整合，不是新功能实施或这些功能的业务验收，也不提升其需求五档：

- 三方基线为shared Git `3084228cec43ecc6df6b103a8c8ebbfffc631528`、runtime固定准备版 `ce85b11bd52ad75875f22f0fbdada667f237f3b3` 及shared实际本地差异快照。根回报已向runtime真实apply45路径，shared源码保留未改；43份真实本地差异加server/openapi两处明确合并，不泛拷共享脏树。
- `server.go`保留R06最终内容并仅接storage/support两处注册；`openapi.go`按三方合并保留两边合同。R06最终29个保护路径及price等master结果保持，不以308或早期本地片段覆盖最终R06。
- 本机方案原件 `.local/r06-compatible-source/plans/2026-10-22T01-26-09-844Z/plan.json`，plan SHA256 `0ea7b59df4f659f00afd3853f74faa2914735d08777afd56f2b4b0626bd6cc22`；原件统计2236文件、45写/0删/2191保留/0冲突。子代理只读核见这些metadata，实际apply由根执行。metadata不代源码测试或部署。
- 根已串行再生OpenAPI、两份TS和CLI四个合同文件，并回报667条实际路由合同生成通过、CLI29/29及web类型检查exit0（根工具回执b796af/7bae99/84c85f）；本子代理不写这些合同文件、后端或前端源码。固定sourceCommit/tree尚待根提交，随后才并行执行Go八组真实PG回归和新双程序stamp构建；本段不把尚未执行项标pass。原ce85的61专项只对应旧准备版，不代兼容树完整验证。
- 第二版operator私有包已准备明确空参数，最终sourceCommit、新release与完整迁移清单必须在根固定源码后填入；预计91个Git原始blob须含完整095sandbox/096support basename，并与DB条数、basename、逐checksum严格相等，不能忽略新增SQL或沿旧f979 stamp。迁移按完整basename作账键，另一个尚未部署的095 creation迁移不因数字前缀而与sandbox撞主键。

当前兼容准备仍未启用；不得将源码apply、合同生成或静态检查冒充新双程序已部署、operator能力已回读或设置已保存。再次启用须根串行核独占窗口、实际进程/端口、当前新库和迁移、保护账本、原件备份及兼容回退；不跑共享scripts/dev.mjs重编、不强停未知组、不降库或恢复旧DB。其他任务可新增工程/记录，保护的是明确原Run/attempt/unknown/hold/provider_usage等，不承诺全库字节不变。

本机准备中三项失败及修正保持真实：旧merge plan因CRLF实际rawSHA变化被正确拒绝、零写入，换新plan后同时核actual rawSHA和LF摘要才apply；CLI初次缺ajv-formats为本树安装路径问题，用本树packages/cli/node_modules独立junction复用已锁依赖后29项通过，未改shared依赖；tsc初从根无tsconfig调用失败，改用web/tsconfig后通过。它们是准备工具/路径纠正，不当新增功能或共享部署。

本次文档在新源码commit前一次补齐，最终SHA由根提交后用原task另行终态回执记录，届时不再改锁定runtime HEAD。实际新模型/价目和一次付费范围另核另批，旧恢复继续未验。
