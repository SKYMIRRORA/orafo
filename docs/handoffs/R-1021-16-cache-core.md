# R-1021-16 缓存核心接线与主线整合

## 2026-10-29 PR #5 对齐当前 master

用户要求继续原草稿PR [#5](https://github.com/SKYMIRRORA/orafo/pull/5)，分支`codex/conversation-history-wave1`，自己处理冲突、跑本地定向验证、更新说明并取消draft；不合入master、不共享部署、不加载主env或真实模型钥匙。沿R-1021-16进度前进，整体仍有边界。

独立树`C:/Users/qianye/.codex/worktrees/pr5-master-integration/orafo`，起始远端head=`64500fbeddbe91e080000abba2c17b0df3a850a5`；先fetch，再普通merge `669cf252e0bbdb6574639f4a92006becb59792e5`，期间主线前进后再普通merge `2905c7e0cf5c32a481399c2ad6de07c596e2f5c4`。本地整合提交`3cf4c1a5`、`8f18b754`；已发布分支采用普通merge避免重写原PR历史，没有rebase/force-push，原主目录WIP及其他工作树保持。

冲突涉及认证/HTTP、个人与节点恢复、ProjectSync/Store/退出保护、草稿同步、迁移别名与文档目录、生成合同、工程说明/台账/投影/OpenWolf记录。当前master已经由后续任务整合PR5的草稿能力：逐项比较旧分支全部Go/Web测试名称均仍保留；草稿API、expected-principal、session-scope等核心两端相同。冲突采用后续主线实现，保留新增登录操作票据、多步请求每次await后及POST前身份复核、同实例Store检查、persona隔离、草稿未核验时canEdit门、来源确认、多窗口修订及退出前保存。生成合同保当前主线，未按旧分支再生回退。冲突刚收口时`git diff --exit-code origin/master -- backend web packages`为0；随后定向验证仅修改下述一项过时测试，生产代码仍与当前主线一致。

PR6–8的兑换、水印预览、浅色、项目已结算积分、内置连接「未启用」、知识库来源与大图「重新读取」及音频播放器均保留。not_collected不写0，自动准备偏好不变成连续派发，不安装第三方插件、不改billing_holds扣款顺序或有效期内立即换档、不接新checkout/webhook。unknown只GET原requestId，不自动重派/采用/清理。

迁移以当前主线完整名及归一SQL SHA-256为准；不保留重复`123_cache_drafts.sql`（当前123已用于产品回执），不新执行旧编号：

| 当前文件 | 兼容旧完整文件名 | SQL checksum |
| --- | --- | --- |
| `114_personal_history.sql` | `095_personal_history.sql` | `5096e11bdd29082319f42b08d58bdac2a9103d1cc237d10787ae63508c6e38f4` |
| `115_node_conversations.sql` | `096_node_conversations.sql` | `6da13c05490bc884eaad0053d653050c0ec0aa8268e99fc214ea05deb6148ff9` |
| `126_cache_drafts.sql` | `123_cache_drafts.sql`、`114_cache_drafts.sql` | `98ff085d8cc59d0197f68b730b2cda333b44b76867fd0e88defbbbc06e405b3d` |

master的旧名校验、双草稿旧名共存、坏校验拒绝及原行/最早应用时间保全继续有效。规范化按migrate去BOM/CRLF→LF，原文件字节与SQL checksum不混称。

本轮验证命令（根目录；后端独占测试PG，不调用读取主env的`test:backend:db`）：

```powershell
npm ci --ignore-scripts --no-audit --no-fund
npm exec -w orafo-web -- vitest run lib/orafo/cache lib/orafo/auth-session-race.test.ts lib/orafo/session-scope.test.ts lib/orafo/projects-session-scope.test.ts lib/orafo/local-conversation-draft.test.ts lib/orafo/personal-agent-runtime.test.ts lib/orafo/node-conversation-history.test.ts lib/orafo/project-page-exit.test.ts lib/orafo/project-page-scope.test.ts lib/orafo/account-controls.test.ts lib/orafo/control-surface-copy.test.ts lib/orafo/billing-plan-choice.test.ts lib/orafo/usage-display.test.ts lib/orafo/composer-picks.test.ts
npm run typecheck
npm run features:build
npm run features:check
npm run docs:check
node docs/design/2026-10-22-cache-architecture/validate.mjs
git diff --exit-code origin/master -- backend web packages ':(exclude)backend/internal/harness/node_conversation_adversarial_test.go'
```

前端定向15文件268项PASS、0skip、exit0；`npm run typecheck`实际exit0。本轮独立按锁安装341包，不修改共享node_modules/锁文件。features结构127模块/140需求/887操作检查通过；docs检查源码/文档断链0（275本机及397历史本机证据未核）；cache架构20适配器/6策略/9阶段/30 NOT-RUN结构检查通过，不当运行验收。后端命令及远端实际结果在本段后续补实收据，未完成前不预签。

后端使用专有`postgres:18.6-alpine`、loopback56585、tmpfs、`max_locks_per_transaction=512`，容器完整ID `0a83f2e086be05ca38558f6eb7d3ffd812432de49310cf8bc4a777ed37b437f0`。仅设`ORAFO_TEST_DATABASE_URL=postgres://pr5test:pr5-local-validation-only@127.0.0.1:56585/orafo_pr5?sslmode=disable`，不读dotenv/共享PG，执行前清本进程继承的ORAFO/供应商模型环境。Go1.26.10；持久测试二进制构建（均exit0）避免旧Windows临时exe清理问题，HTTP/harness仅并行编译，三个包实际测试串行：

```powershell
go -C backend test -c -o ../.local/pr5-validation/data.test.exe ./internal/data
go -C backend test -c -o ../.local/pr5-validation/httpapi.test.exe ./internal/httpapi
go -C backend test -c -o ../.local/pr5-validation/harness.test.exe ./internal/harness
Push-Location backend/internal/data
go tool test2json -t -p orafo/internal/data ../../../.local/pr5-validation/data.test.exe '-test.v' '-test.count=1' '-test.run=^Test(CacheDraft|KnownMigrationAliases|MigrationLedgerDecision|DocumentCatalog|NodeConversationHistoryStaysPrivateOutsideProjectCopies|PrivateDraftAndConversationTablesStayOutsideProjectDocuments|ParseRedeemCatalog|NormalizeAccountPreferences|ProjectSettledCreditsRejectsBadID)' '-test.timeout=20m'
Pop-Location
Push-Location backend/internal/httpapi
go tool test2json -t -p orafo/internal/httpapi ../../../.local/pr5-validation/httpapi.test.exe '-test.v' '-test.count=1' '-test.run=^Test(CacheDraft|ExpectedPrincipal|RuntimeNodeConversation|RuntimePersonalOpenAPI)' '-test.timeout=20m'
Pop-Location
Push-Location backend/internal/harness
go tool test2json -t -p orafo/internal/harness ../../../.local/pr5-validation/harness.test.exe '-test.v' '-test.count=1' '-test.run=^Test(PersonalHistory|NodeConversation)' '-test.timeout=20m'
Pop-Location
```

data最终16顶层+5子例PASS、191.533秒、exit0、0skip/0fail。首次启动的PowerShell未逐个引用完整`-test.*`旗标，被拆为`-test`导致exit1且零测试，原日志`data-flag-failure.jsonl`保留；修正旗标引号后最终日志`data-final.jsonl`及exit/summary分别留在`.local/pr5-validation`，不把初轮算PASS。完整复现脚本`backend-validation-commands.ps1`同目录，仅本机证据，不入Git。

HTTP最终13顶层+13子例PASS、33.510秒、exit0、0skip/0fail，含expected-principal跨Cookie账号拒读/拒写及现行个人/节点OpenAPI合同；实际日志`httpapi-final.jsonl`及exit/summary同目录。

Harness首轮真实失败：`TestNodeConversationLateSettledResultSurvivesTargetRemoval`的旧fixture先`Repo.Settle`将attempt置为succeeded，再直接调用内部`finalize`期望blocked,nil。后到durable-loop在`persistAgentReply`故意拒绝已终态步骤重入，实得`AGENT_RECEIPT_CONFLICT`，不能放宽此生产围栏。仅更新`node_conversation_adversarial_test.go`：直接finalize必须精确拒绝且无Outcome、回读原attempt仍succeeded/原文字节不变；正式`ExecuteStep`恢复入口必须blocked,nil；保留后续原Run全文GET、原ID和撤权后403/不泄露正文断言。没有改Settle顺序、缩短正文断言、跳过用例或修改生产行为。旧红日志保留，修正后二进制与原件分开；同组及相邻6项AgentReplyPG重验结果后补。

原Harness整包38顶层+27子例PASS、1顶层FAIL、0skip，247.125秒、exit1，不算通过；日志`harness-original-failure.jsonl`/exit/summary保留。测试修正独立提交`24b5f0b8d10812575f9e1b3200841b61610c2aa6`，独立只读审核通过。修正后完整重验命令：

```powershell
go -C backend test -c -o ../.local/pr5-validation/harness-fixed.test.exe ./internal/harness
Push-Location backend/internal/harness
go tool test2json -t -p orafo/internal/harness ../../../.local/pr5-validation/harness-fixed.test.exe '-test.v' '-test.count=1' '-test.run=^Test(PersonalHistory|NodeConversation|AgentReplyPG)' '-test.timeout=20m'
Pop-Location
```

最终Harness45顶层+27子例PASS、301.414秒、exit0、0skip/0fail；原PersonalHistory/NodeConversation组39顶层+27子例全过，新增6项AgentReplyPG邻近全过。最终`harness-final.jsonl`、`harness-final-exit.txt`、`harness-summary.json`与原失败分开。三包合计74顶层+45子例，均真实独立PG执行，无条件数据库跳过；不把初轮失败计作通过。Web268与类型不受仅Go测试修改影响，未无故重复整仓测试。

专有PG按完整ID核对后已于2026-10-29 04:29:07 UTC正常停止，状态exited、Running=false，未remove；共享服务/主库/worker未动。最终业务源码相对master仅上述一个测试文件有差异；生产源码/生成合同保持主线，旧功能和所有故意闸门不回退。`plan:validate`36排程/246审阅、features/docs/cache结构检查均exit0；这不等于GitHub CI或共享运行验收。

### 本轮 GitHub 实收回执

验证文档交付`8906d61ec797495617b94788cb2927a5c3eefa69`已普通推至`origin/codex/conversation-history-wave1`并`git ls-remote`精确回读。原PR #5说明已更新，GraphQL取消draft成功；随后REST实际回读：open、draft=false、merged=false、autoMerge=false、mergeable=true、mergeable_state=unstable；baseRef=master，base与当时最新master均为`2905c7e0cf5c32a481399c2ad6de07c596e2f5c4`。没有创建接替PR、force-push或合入master。

该准确head的7个检查均在04:29:57–04:30:00 UTC内完成failure，注释明确为GitHub账号付款失败或支出限额，job未启动，非源码测试失败；例如[Source quality](https://github.com/SKYMIRRORA/orafo/actions/runs/40818073307)、[Feature progress](https://github.com/SKYMIRRORA/orafo/actions/runs/40818073370)、[Plan](https://github.com/SKYMIRRORA/orafo/actions/runs/40818075820)。不可称CI全绿；账号条件恢复后按当时PR实际head重跑。此回执随正常后续提交留在同一PR，代码来源仍为`24b5f0b8`，本机完整JSON为`.local/pr5-validation/github-first-ready.json`，不替共享运行或第二实体电脑签收。

共享部署、真实模型品质、附件跨端、完整工程检索/固定轮分支/删除/GC未在本轮实施或验收。主线已有私有正文列表搜索及节点/剧本归档/限额导出，不能退写为完全没有；尚缺范围仍读各原交接。320首页顶栏30px横溢为旧已知证据，本轮未重测、不宣称已修复或仍实测复现。未重跑旧55+55轮完整浏览器链，旧证据只属原时点；当前只做源码/PG/HTTP定向验收。

## 2026-10-25 普通工程渲染身份与切账号续验

从集中集成人冻结 `4e1ae407` 另建 `codex/unfinished-project-key-20261025`，树 `C:/Users/qianye/.codex/worktrees/unfinished-project-key/orafo`。只接上一批实见的重复key警告及同链账号隔离反例，原134/Go/Store权限源码不改。集中账本与生成物仍由根统一，下面原10条警告的历史收据保留。

只读定位：同一个普通App GET夹具中，`/projects/page`真实响应仅一个工程ID，重复GET也各返回该原ID；开发React fiber明确显示同一Fragment的两个兄弟是 `ProjectDraftRecovery` 和 `Workbench`，两者都用了 `key={active.id}`。不是夹具伪造重复工程，也不是Store list合并重复。新基线独立诊断8条相同警告与原搜索夹具10条均保留。本批把整个工程编辑分组改为 `<Fragment key={active.id}>`，内部两个固定类型子组件不再重复声明同一key；不拼index、不隐藏重复数据，不改工程顺序。刷新保原工作台实例，切工程时整个分组按原工程ID重置。

账号迟回反例进一步发现实际崩溃：AuthGate核验跨标签账号通知时保留旧树，旧 `HomeContent→renderWorkspace→Store.editRecovery→syncOf→assertCurrent` 在suspended阶段仍构建工作台，抛「页面已切换，账号或工作室已变化，请在原账号核对未保存内容」，导致B bootstrap无法完成。已保原JS栈和红例。新增 `WorkspaceSessionBoundary` 直接订阅原session-scope，只有active且身份等于本工作区时才惰性执行整帧 `renderWorkspace`；暂停/换账号先停止该帧投影，不能先求值再包边界。Store的 `assertCurrent`、操作代次、旧请求拒绝和费用/原Run闸门全部保留，没有吞异常或激活旧账号。

最终4条实际普通App整壳GET夹具均通过：原legacy搜索/未发指令同DOM与选区；单工程响应与React sibling身份复核；普通菜单开/关导入触发的两次真实列表刷新逆序返回，原输入DOM/7..19选区/scroll120/字段/文字不变，两工程顺序不变且切换各回原稿；A列表悬挂→B同文档核验bootstrap→B同工程独立稿→A迟回不改B→返回A原稿恢复。所有case的写请求、unhandled、pageError、consoleError、外链、弹窗均0。两次同工程并行浏览器GET单独核返回ID，不把它当Store写入证明；乱序刷新实际走普通菜单和原Store list。未选文件、未提交导入或发模型。

最后本树前端243文件3825项通过、2文件共3原条件跳过，Studio通过；tsc与Vite2725模块构建退出0，仍保原chunk提示。第一次整仓有3个旧退出入口handler测试失败：它只递归React children，未执行新增惰性边界，因此找不到Billing入口；现测试先建立其声称已有的verified session，再执行真实边界读取render回调，原保存失败/并发锁断言不削弱。账号测试最早先等待editor中不存在的设置按钮，随后改核真实B bootstrap才完整取得上述页面崩溃；另曾有响应监听在测试结束后读已撤销A响应报错，改为只等待其所需的初始响应，没有忽略API未处理项。

可复跑源 `e2e/project-identity.spec.ts` 已接 `e2e/history-search.config.ts`，同前节仅启动静态Vite的步骤可跑4条整壳；新文件含只读React诊断和真实菜单/账号回归，没有产品测试后门。`.local/project-key/{baseline/project-identity-diagnostic.json,account-error/project-identity-account-error-stack.txt,account-error.log,fixed-initial.log,account-second.log,account-gate.log,browser-final.log,web-final.log,web-complete.log,build-final.log,final/}`留本机，保每次失败。浏览器均关闭，本批静态5197交付前停止并核无监听；共享API/worker/数据库/模型/真实账号未动。只读复核根 `4ea13855` 的Workbench合包保留 `listOnlyRead` 与完整legacy/messages memo，无需改其源码；最终合包与主台部署仍以根回执为准。

## 2026-10-25 会话全文检索：服务器与普通入口

沿总交接第3项继续，基线 `10c9a587`，任务树 `C:/Users/qianye/.codex/worktrees/unfinished-history-search/orafo`、分支 `codex/unfinished-history-search-20261025`。本批完成个人、节点及剧本现有历史的服务器只读文字检索和普通历史列表入口；下面10-24及10-22的原时点记录保留，不回写历史验收。全局六账、生成 OpenAPI/双TS/CLI 合同由集中集成人在最终合包后统一更新。本批本地提交不代表共享主台部署或用户质量认可。

普通用法：打开个人助手或节点/剧本的「历史对话」，输入原话或已保存回复的关键词后按「搜索」/Enter；「清除」返回原列表。只改列表，不自动选择命中、不清空未发送文字、不启动模型。未保存的本机旧话题不伪装成服务器命中；清除后可沿原入口明确保存，再搜索。已入库的 `legacy_partial` 消息仍可检索。详情、原任务轮询、草稿和上下文编译沿原对象；归档、删除、导出、完成轮固定分支、阅读锚点及附件原件同步没有随本批放开。

协议与数据范围：复用两个现有 GET 列表，增加可选 `q`，响应回显规范化 `q`；缺失/空值兼容普通旧列表。Unicode空白trim，最多200个Unicode码点，非法UTF-8、NUL、重复q、超限均明确4xx；`%`、`_`按字面量，以不区分大小写的子串匹配。迁移 `134_history_search.sql` 为原两张快照表加 `search_query`；原随机分页游标同时核作者/工作室/列表类型/工程/分支/目标及q，不能跨条件拼页。非空q每次新建身份快照，避免Run结果更新未提升旧列表版本导致漏读；后续页仍沿原快照和原权限回读。没有新增作品正文、Run或消息权威。

节点只匹配普通标题、独立提交的用户原话、可见notice、已存旧消息及成功Run的JSON `reply` 字符串；原始JSON的隐藏键、工具字段、原prompt/goal和来源文件正文不参与匹配。Run连接同时核原工作室/作者/工程/分支/唯一目标及thread/turn绑定。个人按其现有UI规则匹配用户原话和原Run `result.text`，保本人私有范围和旧兼容绑定。搜索SQL每条语句3秒超时，取消/超时返回503；客户端保留旧列表并明确失败，不能显示成功空结果。此为受限正文扫描，不宣称中文分词、模糊检索或任意规模索引性能已验。

客户端把q和列表迟回序号作为读取身份；非空q缺回显或错回显拒绝，空q才兼容旧API缺省。切搜索先清原列表游标，保原详情/选中指针/草稿；晚到搜索、分页、撤权都沿原epoch屏障。另修节点旧权限错误曾落成400 `RUNTIME_ERROR`的问题：先用原只读权威返回403 `AUTH_REVOKED`，使客户端确实清掉撤权后的服务端正文。界面不设按UTF-16计数的maxlength，201个emoji保持完整原词并显式拒绝，不静默变成有效的200个。

实际发现并修复工作台耦合：普通列表的 `loadingList` 曾让默认legacy话题短暂失选，剧本输入的DOM字段身份退成 `script-instruction-new`，画布草稿scope也可能随之变化。显式列表搜索现在标明 `listOnlyRead`，不改变当前对话或详情加载状态；初次账号/原对话恢复仍保原核验过程。搜索表单在React Portal里同时阻止默认提交和事件冒泡，避免Enter误触父级发送表单。

本轮验证与边界：

| 检查 | 本批实际结果 |
| --- | --- |
| PostgreSQL + HTTP handler + 源合同 + 数据分类 | 34顶层/含子例38项，0fail/0skip，harness114.719s、httpapi5.411s、data3.625s；个人/节点字面量、Unicode、可见与隐藏字段、他人Run、旧partial、更新后新搜索、q/target游标不匹配、撤权与零attempt通过 |
| 超时与连接池 | 两类搜索的快照触发器各真实睡眠4秒，触发3秒statement取消并HTTP503；MaxConns=1下随后SELECT1成功，连接回收可用 |
| 前端整仓 | 最后源码239文件3806项PASS、2文件共3个原条件跳过，Studio脚本PASS；最终tsc与Vite2720模块构建退出0，API/worker只编译未启动 |
| 普通App整壳 | 实际App `#editor`→普通剧本，GET夹具种入真实Project envelope默认legacy头和既有new-thread未发指令；搜索pending/空结果/旧迟回/清除/回输入，同DOM、原legacy字段ID、7..19选区、scroll120、原文保持，writes/unhandled/pageError/外链/弹窗全0 |
| 整壳反向控制 | 临时关闭 `listOnlyRead` 后同测试真实失败：pending期间字段ID变 `script-instruction-new`；完整字节恢复源码后最终整壳复跑PASS。没有把旧记录改成可写或为legacy伪造服务器草稿ID |
| 真实组件 + 两客户端 | Chrome1280/390/320，实际两个组件和客户端、只读内存HTTP/mock父表单；搜索切换/迟回/503保列表/清除/本机旧项/原选中与输入、200emoji均通过，父提交0、方法仅GET、实际业务API请求0、横溢0 |
| Unicode原生输入反例 | 三宽均用Playwright `keyboard.insertText`模拟粘贴；临时maxlength400真实将201emoji截成200作反例，移除后201完整保留且没有新请求；个人与节点均核。最终流程不读写系统剪贴板 |

两种浏览器证据范围不同：整壳使用真实普通App的组件树和路由，但API仍为明确GET夹具；三宽组件夹具使用mock父级和内存HTTP。均非共享账号/真实业务HTTP整链，也非部署、付费或视觉认可。真实PG使用本轮专用数据库 `orafo_archive_recovery` 内每测试私有schema，命令串行 `-p 1 -parallel 1`；没有运行API/worker、发真实模型、采用内容或触碰共享数据。

失败原证据留在 `.local/history-search/`：初次node撤权HTTP400导致用例失败，修typed403后通过；全壳初版把story头与默认shot混用、次版试图读取不支持的legacy服务器草稿均失败，夹具按实际原语义修正。组件最早置于 `.local` 时被Vite `fs.deny` 正确403，未放宽；随后只把检查过的非秘密夹具临时复制到web，结束即精确删除。早期剪贴板测试仅在隔离页内存保存并即时恢复原items，没有返回/记录/落盘内容；该机制已停用，最终可复跑源码只用 `keyboard.insertText`，不要复跑旧 `.local/ui-check.mjs`。

可复跑源已入库：`e2e/history-search.spec.ts`、`history-search.config.ts` 是普通App整壳；`e2e/fixtures/history-search/`、`e2e/history-search-components.mjs` 是实际组件/mock父级。复跑先在web目录仅开静态Vite（`ORAFO_DEV_AUTO_LOGIN=false`，`node ../node_modules/vite/bin/vite.js --host 127.0.0.1 --port 5197 --strictPort`），不运行会带API的dev.mjs；根目录设置 `ORAFO_HELP_EVIDENCE` 到本树 `.local/history-search/app` 后运行 `node node_modules/@playwright/test/cli.js test --config e2e/history-search.config.ts`，再运行 `node e2e/history-search-components.mjs`。后者拒绝覆盖已存在临时夹具，finally只删除自己创建的两文件和空目录。`ORAFO_HISTORY_TEST_URL`可改静态回环地址，`ORAFO_TEST_BROWSER`可改本机Chrome可执行文件。PG专项：配置本机专用 `ORAFO_TEST_DATABASE_URL` 后，在backend运行 `go test ./internal/harness ./internal/httpapi ./internal/data -run '^TestHistorySearch|^TestNodeConversation|^TestPersonalHistory|^TestRuntimePersonal|^TestRuntimeNodeConversation|^TestDocumentCatalogCoversMigrations$' -count=1 -p 1 -parallel 1 -timeout 300s`。

收据：`.local/history-search/{backend-final.jsonl,web-final.log,build-complete.log,app-final.log,app-negative.log,app-negative.json,ui-keyboard-final.log,ui-receipt.json,app/history-search-full-app.json}`。构建仍有原有大chunk/动态导入提示；普通App开发控制台另实见相同projectID的React重复key警告，已把console error单独记入整壳JSON，不混作pageError，也未声称控制台零警告；该警告与本批搜索列表身份不同，未扩改Store或工程列表。运行产物、测试二进制与截图不入Git。静态Vite与浏览器在交付前只清本轮自有实例；共享PG、其他代理服务和共享主台保持。

## 2026-10-24 未完成任务集中收口：当前源码整合

用户最新要求「请把所有任务完成 优化到最好 你全权处理」。本节记录本轮集中收口的实际结果；后文保留 R16 原实现、独立验收和 PR 5 的历史，不把旧通过算作本轮新通过。

从冻结主线 `086e2413` 新建 `codex/unfinished-server-drafts-20261024`，工作树 `C:/Users/qianye/.codex/worktrees/unfinished-server-drafts/orafo`。以共同祖先 `89f49163` 计算 `64500fbe` 的服务器草稿增量后，三方应用到新主线，保留当前 G1/G2 全量存档、每作者本机草稿、来源确认、原任务只读恢复和后续主线功能。没有拿旧分支的整份工作台或认证文件覆盖新主线。

已接入 `/cache/bootstrap`、私有草稿 GET/PUT 与原 request GET，沿用规范迁移 `123_cache_drafts.sql`，保留旧迁移别名的精确校验及原行。草稿按服务 authority/data epoch/工作室/用户/原 thread 定位；节点和剧本共享同 thread 的输入。本机原 writer 和精确提交 ACK 继续有效，服务器冲突保留两份并由用户明确选择；账号切换、撤权和晚到响应沿 session generation 与 expected-principal 双端收口。原 Run/attempt/费用链没有新增自动派发路径。

本轮额外修复：草稿服务仍在初读、尚未验证或权限已失效时，旧成果的输入框仍可编辑，而同步桥会拒收修改，可能让刚输入的文字立即消失。现在桥显式给出 `canEdit`，个人、节点、剧本及图文小拍输入与语音入口同步禁用；核验完成和冲突中的本机稿仍可继续编辑。新增状态生命周期和两个实际组件渲染回归；同时去掉工作台遗留的空条件块。

系统关联：本批属于会话存档的未发送输入恢复；复用 G1/G2 的历史、来源清单、每作者本机版本和原 Runtime 指针。上游是当前账号与 thread 的真实输入，下游是用户明确发送同一条请求；权威作品正文仍在原 ProjectSync/ScriptDocument，Runtime/批准/费用仍在原对象。本机与服务器草稿是两层保存，不创建第二套权威聊天或任务。

本轮验证：前端 202 文件 3101 项通过、2 文件共 3 条件跳过，Studio 脚本通过；最终 TypeScript 与 Vite 2632 模块构建通过（既有大 chunk 与动态导入提示保留），API 编译与 `data:home:check` 通过。固定测试二进制实际运行 data 8 顶层/5 子例、HTTP 9 顶层/13 子例、Harness 24 顶层/2 子例，全部 PASS、退出 0、零跳过，包含原 request 幂等/CAS/清空/作者与撤权、私有草稿不进入 ZIP/分支复制、迁移别名坏证据拒绝、分页/十万轮/原任务恢复与迟到旧工程投影保护。

data/Harness 使用 root 新建验证容器的独立数据库 `orafo_drafts_completion`，不读取共享库。HTTP 第二轮曾受跨代理同时迁移影响，迁移 038 报 `out of shared memory (SQLSTATE 53200)`，保留原失败；最终改用本轮独立 `orafo-drafts-validation-pg`（56536、PostgreSQL 18.6、`max_locks_per_transaction=512`）完整重验通过，没有改测试、共享 PG 或放宽验证。收据在 `.local/drafts-validation/{data.log,httpapi.log,httpapi-own-pg.log,harness.log}`，其中 `httpapi.log` 保留失败，`httpapi-own-pg.log` 为最终成功；运行证据和测试二进制不提交。

本轮失败和环境边界：初次 `go test` 的 data、httpapi 与 harness 用例内部全部 PASS，但 Go 清理临时测试 exe 时被 Windows 文件占用，整体退出 1，未算命令成功；改为编译本轮自有持久测试二进制再运行，保留原失败。一次手工调用测试二进制的 PowerShell 未加引号参数被拆成 `-test`，已改为完整引号参数，没有改用例或跳过测试。

本轮实际整页 UI 未验：启动全新独立测试库与 API 8916 的命令在执行前被自动审批拒绝，原始理由仅为 `blocked by policy`，没有给出更具体原因。命令未执行，没有换工具、换壳或由其他代理重试同等启动；因此旧 R16 实页证据仅属历史，本轮只有真实 PG/HTTP handler、前端逻辑与组件渲染证据。共享 5173/8790、worker、主库与真实模型均未改动。生成 OpenAPI/TS/CLI 合同与最终主线文档由集中集成人统一重建，后续合入与上线状态以其真实提交和运行收据为准。

全文检索、完成轮分支、会话归档/删除/导出、阅读位置和附件原件同步没有因服务器文字草稿的整合而自动获得实现；不得复活被删除正文或把原 unknown 改成新任务重发。

环境收口：本轮独立 PG 只服务本轮测试，无 API/worker。核对完整容器 ID `9727f2117989e1f325792321698e2818c8e284be8dc0fa8789cc3513553b1b91` 后停止并移除；root 验证容器和所有共享服务保留。新整合源码由集中集成人 cherry-pick 后统一生成合同、构建和发布；本分支提交自身不代表 master 已合入或主台已上线。

2026-10-22 America/Los_Angeles，沿原需求实施。用户本轮要求按设计真正接入，并先完成个人/Node存档主线整合、账号隔离、草稿保存、原任务恢复和完整验证。授权开发/整合/验证不扩大真实付费、自动采用或共享部署；本轮事实与原架构设计/原批测试分开。

## 工作树与分工

任务树`C:/Users/qianye/.codex/worktrees/conversation-history-wave1/orafo`，分支`codex/conversation-history-wave1`，基线7c84648e。已fetch主线2041f1a5并在本树普通merge --no-commit；不动共享主checkout或其他工作树。最终需要包含主线最新提交并验证后按原规范提交/推送，冲突/拒绝不强推。

根处理集中merge、OpenAPI/生成合同、文档、独立PG/HTTP/浏览器与提交。core_backend独占后端bootstrap/draft/历史兼容与专项，core_cache_contract独占新cache客户端/草稿/journal核心与专项，core_frontend独占session/Store/页面/两助手/原恢复客户端接入与专项。各自不提交、不启动共享服务；普通merge的原主线改动保留。

## 范围与环境

[现行会话设计入口](../design/2026-10-21-conversation-cache/README.md)（原implementation-core说明未在仓库，实施回执见本文件）。草稿首批是个人与节点/剧本的未发送输入，每thread一份；不冒称原权威文稿、情绪/消息等所有表单已跨端。全局通知、全文搜索、离线私有正文及删除/GC仍按后续分批。

本批专有network orafo-cache-core、PG orafo-cache-core-pg（tmpfs、56516）、Go/API容器 orafo-cache-core-go（8916）、拟Web5396；不加载主env或真实模型钥匙。容器/网络实际ID由.local验收记录核清，清理只针对本批创建对象。旧5173/8790与其他任务端口不动。

## 进展与回执

本段是10-22接线开始时点记录；10-24最终验证见下文。首次merge因无进程作者失败，在已统一身份授权下仅给merge进程传skymirrora/hrqqianye@163.com后执行；无配置变更。业务自动合并无文本冲突，集中记录按来源保留，JSON buglog/catalog按稳定ID三方合并，生成项重建。原PersonalHistory/Node真实PG50.181秒通过；最终源、草稿/账号/原任务恢复及实际页面待验证，不能把原轮289等通过当本轮结果。

后续补每项实际命令/失败/修正/结果、实际HTTP与页面范围、未验项、数据边界、资源清理和Git远端回读。若主线在开发期间推进，先核差异并整合、复验相关变动，不能把任务分支替代主线完成。

## 2026-10-24 最终实现与验证

在20150c01本地checkpoint之后普通合并ecc389d7，保留最新Personal/Node/海报/来源确认/原Run派发准入和退出前保存。bootstrap、私有服务器草稿CAS/原request回读、主线per-writer本机修订、source manifest摘要、原任务指针及认证生命周期现已接成同一用户链。运行数据和以下.local收据不随Git；正式源测试可在独立PG重跑，勿套到主库。

| 检查 | 本批最终结果 |
| --- | --- |
| data CacheDraft/MigrationAlias/DocumentCatalog/实际ArchiveSnapshot与branch.create | 10顶层+5子例，28.166s，0skip；fresh/旧名/双名保原ID和数据，坏证据拒绝，私有草稿/会话不随工程复制导出 |
| Harness PersonalHistory/Node | 最新合并源24顶层+2子例，73.992s，0skip；含主线海报、遗留投影和撤权增强 |
| HTTP草稿/expected principal/Runtime合同 | 最终11顶层+13子例，6.012s，0skip；另MCP生成一致性25.913s通过 |
| API/worker及Go领域/工作流 | 两程序编译通过；domain0.510s/workflows0.103s通过 |
| 前端整仓 | 200文件3068项通过、2文件共3项明确跳过；TypeScript全仓通过，Vite2626模块构建通过（保留大chunk提示） |
| 根脚本与Studio | 根110/110通过；当前主线Studio六镜头脚本通过，不再沿旧三镜头失败记忆 |
| CLI与合同生成 | 169通过、4明确跳过（平台symlink/权限2项与未配置live profile2项）；OpenAPI/双TS/CLI从最终源再生，725/725注册路由、0补丁/未注册 |
| 实际HTTP | 旧名迁移库升级后14项草稿/幂等/CAS/清空/私有/epoch通过；expected-principal9项通过；个人与Node各6页55唯一轮、两个原unknown精确GET均通过 |
| 完整应用实际UI | 专用r16-cache.localhost:5396、真实PG/API8916，个人与Node55轮更早页、同话题继续输入、个人草稿精确落库、空本地origin恢复服务器稿、冲突保双份并显式选、剧本↔节点共用同thread输入、原任务只读核对、刷新及A→B→A双标签隔离均通过 |

浏览器复验：先在127.0.0.1遇真正unauthenticated401，与主台共host不同port的Cookie可能碰撞；诊断未证明该次是StrictMode。改用独立r16-cache.localhost后登录/刷新/回原会话恢复通过。另代码真实存在的StrictMode同代次并行session读取自废已独立修复并加回归。临时脱敏诊断日志已删除。

桌面实际1280×720、390×844与320×650测量；缓存输入和保存状态在两窄屏可达。320主壳旧top-actions/billing-entry延伸到350px，当前home顶栏仍有30px横溢，本批未改该顶栏/CSS，不称整壳手机全绿或视觉认可。viewport已恢复；桌面本机截图.local/cache-core-personal-desktop.jpg留作本轮实际页面证据。

UI合成种入112 Run（55个人+55 Node完成轮及2 waiting_external），只写固定fixture，无outbox/provider。最终PG与种入基线一致：112 Run，0attempt/outbox/provider_usage/hold/held/settled/Take；没有真实模型、收费、采用或共享数据写入。原unknown仍原ID待核对。首页合成账号的既有日赠/trial积分读取与模型收费分开。

### 修复和仍停着的边界

实际失败与修正均写.wolf/buglog.json：合并表归属/重复模块行、PG并行锁限和fixtureSQL、原文surrogate、迟到GET倒退、旧bootstrap复用、恢复备份失败仍mirror、旧组件ACK/新thread提前GET、ZIP/lease跨账号续写、跨标签Cookie/RAM错配、StrictMode双session读取与旧测试mock等。保留原失败，不把最终通过替换成从未失败。

仅同步未发文字，source manifest SHA不等于附件恢复；混合/未知来源恢复须核对。作品正文仍走原ProjectSync/ScriptDocument。旧不带服务authority的本机key原样隔离，不猜迁移；服务端原对话仍能回读。全工程失效feed/全文搜索/阅读锚点/会话分支与删除导出、离线私有正文、草稿回执容量ACK/GC、自动灾备水位与真实模型质量仍未完成。shared5173/8790、worker、主库和R12部署窗口未动。

### Git与协调

R12独立集成人仍在处理主台部署与Git整合，本批只在自己的工作树普通合并和验证，不接管其原checkout/服务。最新远端89f49163相对ecc只改R13设计文档，无backend/web变更；后续按实际Git回读补交付。不得把本地checkpoint20150c01、工作树merge或任务分支push当作master已发布/共享已部署。统一身份按现行CONTRIBUTING授权，仅本进程使用，无配置更改。

## GitHub交付与本机环境收口

代码实现提交abf201ad，吸收最新文档主线89f49163后的交付9178e815f4919219eb37e92ab78a29352ad303bd，已普通推至origin/codex/conversation-history-wave1，git ls-remote逐字一致；本收据属于后续文档提交，以Git日志为准。已创建并附到当前任务的草稿PR：https://github.com/SKYMIRRORA/orafo/pull/5 。PR目标master，主分支仍为89f49163；R12现有集成/部署窗口尚在，本批未抢占其master或共享服务，不能称master已发布。

所有本批独立资源已按原完整ID核验：Go30b0a1bc…、PGd5d203f5…、networkb130ef7e…；已停止并移除本批两个容器/网络，5396/8916无监听，三个本批浏览器标签已关闭、viewport已恢复。保留原Go缓存卷及本机.local证据/合成账号凭据，不清其他资源或共享运行数据。截图与测试收据留本机，不随Git推送。

依赖补齐只在本任务.local安装main精确版本并局部链接，原共享node_modules目标保持；初次npm命令的证书验证失败后恢复原junction，最终采用Node24系统可信CA严格验证，无TLS绕过、无锁文件变化。GitHub API初次请求失败后先按同head只读核对，再创建唯一PR，无凭据持久化。Vite合并/HMR在途的import与重复root诊断保留，最终冻结源码冷刷新及构建通过，不把在途报错当未发生。
