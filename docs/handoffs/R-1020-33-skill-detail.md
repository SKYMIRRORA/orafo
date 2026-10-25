# R-1020-33 Skill 详情 manual 路径补验

## 已核缓存身份补修（2026-10-25 Asia/Singapore）

根复审指出首批本机journal只绑定workspace/actor，会在同origin、相同账号ID但不同数据服务时恢复旧idea。本批独立 `codex/skill-manual-namespace-20261025` 从 `a535b7cd` 接续；只改R33客户端journal、普通App调用/极窄创建状态提示、关联测试及本交接，未改Go、迁移、六账或生成合同。

现复用 `useCacheScope` 已核bootstrap与既有 `cacheScopeNamespace`（authority/data/workspace/actor）分槽，v2 journal同时封存完整 `cacheScopeKey`（含accessEpoch）。namespace未知时不读旧storage原文、不发POST，页面明确待核并禁用普通Skill创建，公开指南/指令阅读仍可用。App只给当前已核槽恢复idea；完整scope变化会重置详情实例，原await返回前后及每条准备命令均重核live完整key、session代际和原页面。晚bootstrap不能把旧realm记录灌入当前表单，晚POST/GET不能继续准备或清除旧记录。

不同已核authority/data的v2槽互不读取idea、查询或重发原操作，允许在当前服务显式建立独立新op，旧槽原样保留。相同namespace但accessEpoch变化时，原文与op保持隔离并明确待人工核对，不灌旧文、不POST，也未实现跨权限代次的专门GET恢复。旧v1没有服务身份，存在时默认封锁该账号的新创建，原记录原样保留待人工核对，不自动判定“不是当前操作”、迁移、删除或换ID。本批没有把这两项人工边界称为已完成恢复。

创建前按现有输入草稿的Unicode scalar检查方式校验idea、原名称和description：无NUL、无孤立高/低surrogate，idea不超过600 code point；任何非法输入先拒绝，0journal/0POST。存储读取/配额失败不当空成功，原输入保留；正常CRLF/emoji不改写。未增加一般4xx恢复策略。

实质修复前 `.local/skill-manual-namespace/realm-before.log` 留5个失败反例（authority/data/access旧idea外泄、未核scope仍创建、namespace变化晚回执）；`invalid-text-before.log` 留10个失败反例（名称/description/idea各3种非法字符，以及601直接调用者），均非无测试跳过。最终10文件198 PASS，0FAIL/SKIP；整仓Web类型与test模式Vite2722模块通过。新增Zod字符串refine初轮链式min/max类型错误另保 `unit-zod-typing-first.log` / `type-zod-first.log`，修正后才计最终通过。

最终真实普通App静态HTTP13 PASS，0skip/retry/flaky，23.631134秒，runner exit0。保首批三宽正常创建/刷新、原ID lost GET、600与原生粘贴、HomeRef、A→B晚回执、同账号页面退出及已有工程入口；新增两种已核realm分槽新建、access/v1明确人工待核、未知scope与晚旧bootstrap、实际NUL表单保原且0journal/0POST。所有未知API/命令仍abort，无模型/quote/采用或上传写入。完整报告 `.local/skill-manual/results.json` SHA256 `01cac53125bfc2db608b6f23b366691ed07d1fd786984edf603e892c3d2eacde`；命令/类型/构建/前例原件在 `.local/skill-manual-namespace`，正常页面截图与逐项HTTP ledger在 `.local/skill-manual`。本轮未启动PG、API或worker；5296 preview已退出。首批真实PG回执仍沿下节独立原件，不冒称本补修重复跑PG；共享部署、商业质量和视觉认可仍未验。

2026-10-25（Asia/Singapore）。沿总交接第17项补旧 Skill 详情缺验；原第七版视觉仍待用户评阅。本批独立树 `codex/skill-manual-acceptance-20261025`，基线 `d3702072`；原共享目录、六账、生成合同、服务和用户数据均未操作。

## 现行行为与修复

- 普通旧 Skill 的“创建项目并使用”沿原 `store.create` 保存工程及准备草稿，随后在 `manual` 分支返回；不进入 poster/film 自动规划。对白、角色、导演三项已有工程技能和商品方法保持原入口。
- 旧创建只有临时随机 Idempotency-Key。新增按当前工作室/本人隔离的一份待核对记录，先成功保存原 operationId、Skill、完整原输入/请求及样式/比例/复刻范围，再发送原创建；POST 绑定当前 actor/workspace。保存失败不发送。成功后核原 project-creation receipt 才清记录；丢响应/刷新后按钮明确改为“查询原创建并打开”，只 GET 原 ID，404/超时/错回执保留原记录，改 Skill/原文/范围拒绝，不换 ID、不重新 POST。成功查询后明确打开当前原工程，不继续旧准备或规划，也不覆盖后来编辑。
- 600 限制按 Unicode code point 计数。浏览器整段输入或原生粘贴超限时保留完整原输入并拒绝创建；不通过 maxlength 截成半个字符。原指令与需求合计4000字符保护保持。未保存首页要求和本机图片保留，普通 Skill 不隐式携带首页图片上传。
- 页面、原 store、账户/工作室与会话代际在等待后复核。真实反例曾证明：仅在整体 store.create 返回后检查页面，会在离开 Skill 后继续写准备草稿。现在原 POST 等待后、快照后和每条准备命令前均核当前页面；离开后不继续写入或补 archive。原创建 ID 保留，可回原 Skill 明确查询。账号切换晚回执不进入 B、不清 A 原待核对记录或 B 草稿。

## 实际验证

| 范围 | 本轮结果 |
| --- | --- |
| 真实 PG + 原 HTTP handler | `TestSkillManualHTTPCreateStopsAndRecoversOriginalOperation` 两场景及原 project-creation HTTP 回归：3顶层/13子例，共16 PASS，0 FAIL/SKIP，15.929秒。新专用 schema 中真实 POST 创建、丢成功响应、原 key GET/刷新/重放、改原请求409；仅1个工程/1条 project.create，Run/attempt/billing_holds/provider_usage/Take/Asset/采用均0，完整600 Unicode要求持久读回。未启动独立API/worker或供应商 |
| 真实普通 App 静态 HTTP | 最终8 PASS，0 skip/retry/flaky，15.236273秒，runner exit0。故事短片在1280/390/320从真实页面建工程、600/601字保护、首页未发送文字/本机图片保持、打开与刷新原工程；每宽仅1次 project-create与24条明确准备草稿写。unknown刷新只GET、404不重建、200打开原工程且0准备命令；A→B晚回执、同账号离开页面后的晚回执、对白已有工程只打开均通过。已知允许HTTP逐条响应，未知API/命令仍 abort；无runtime/quote/采用/上传写入 |
| 原生复制与粘贴 | 独立 headless Edge 临时context，点击复制已成功写入本次已知指令后才读剪贴板；完整指令与原文两模式均核全文。Windows原生剪贴板将LF转CRLF，严格匹配这一平台换行形式，其余字符逐字相同；原文DOM严格等于原LF字符串，不冒称剪贴板UTF-8字节与LF源相同。再原生Ctrl+V粘入本轮已复制的已知长指令，超600保全文并拒绝，0写入；未读取用户原有剪贴板或操作用户Chrome |
| 相关源码回归 | 6文件114 PASS，包含新journal/key/Unicode、原store和Markdown；整仓Web类型检查、test模式Vite2722模块构建通过。三宽实际截图均已目视，页面无横溢；截图和专项不当用户视觉认可 |

PG回执 `.local/skill-manual/http-pg-ready.jsonl` SHA256 `c3cfcea08e2ad543b31f0ec6af040226f3a6002d8e4da20026403b4f194aae3e`；UI `.local/skill-manual/results.json` SHA256 `526426658ab7a5ba9ffc33ce6b6edadd3d394c3bca1a41336fa0742899695adf`。其他原件见同目录的 unit-regression/type-final/build-final/ui-proof-final 日志及三宽截图、逐项HTTP ledger。证据均只在本机，不随Git。

实质修复前回执保留：`unicode-before.log` 的601 Unicode未拒、`key-before.log` 的原key被随机替换、`page-scope-before.log` 的离开后继续准备写入。夹具首轮误类名、漏relation.create/board.move以及假定切账号会自动回首页，均保原失败报告/trace后只修精确夹具；复制首轮发现Windows CRLF差异，保原差异，不以trim或空白折叠掩盖。PG首轮在容器未ready时57P03，保 `http-pg.jsonl`，确认ready后才算实际通过。

## 接续与边界

自有55442精确容器 `a02019694a57` 的测试 schema 最终0且已停止；独立5296 preview已退出，无监听。无迁移、报价批准、真实收费、模型/媒体质量、自动采用或共享部署。三项已接Runtime的真实质量沿R-1023-10原回执，本批仅验证已有工程入口不自动派发，不替它们复验商业模型。

复验：从本提交 `npm run typecheck`；`npm exec -w orafo-web -- vitest run lib/orafo/skill-content.test.ts lib/orafo/projects-manual-key.test.ts lib/orafo/skill-manual-project.test.ts lib/orafo/store.test.ts lib/orafo/markdown.test.ts lib/orafo/markdown-integration.test.ts`；以独立测试PG的 `ORAFO_TEST_DATABASE_URL` 运行 `go test -work -p 1 -parallel 1 ./internal/httpapi -run '^(TestSkillManualHTTP|TestProjectCreationHTTP)' -count=1 -json`。页面先以test模式、禁自动登录、API target `http://127.0.0.1:1` 构建到 `.local/skill-manual/dist`，再运行 `npm exec -- playwright test -c e2e/skill-manual.config.ts`；5296须先空闲。根负责整合六账、统一合同、提交推送与后续共享部署证据。

## 2026-10-25 手动创建跨标签页原编号闸门

基线 `e0302553`，独立树 `skill-manual-cross-tab/orafo`。原 read/set/readback 与 compare/remove 均非跨 tab 原子操作；SkillDetail 的 using 仅本组件状态，App/store 的 guards 仅检查会话，后端幂等按原 operationId，两个不同编号不会合为一次创建。真实同 BrowserContext 双页在 `createManualSkillProject` 的两个实际空槽读取后由 runner 同源 XHR 屏障逐一放行：旧源实际两次不同 Idempotency-Key 的 project POST，单槽只余 B。旧 baseline 为保留函数栈断点使用 test-mode 未 minify 构建，未改业务源码；修复后按标准 Vite 构建。红例 `.local/skill-manual-cross-tab/two-tabs-before.log` / `two-tabs-before.json`（后者 SHA256 `89e77c8a34a31d85f16d5cf5dad54138907e8638d57fd155cc0955356cbec025`）保留。

仅 R33 与 R35 共用小 `browser-slot-lock.ts`，只接受这两个原 slot 前缀，不改其他 journals。重读 legacy/v2 pending、核原 Skill/idea/request/preparation、空槽生成原 ID 与持久回读在短 native exclusive 锁内；后续项目 POST、原 receipt GET、项目 load 均锁外，清原指针用同锁并比较完整原 journal。等待前封存的完整 namespace/access key、session generation 与原页面绑定在 callback 中再核，不能改绑新 scope。已有 pending 只查询原 ID，404/超时不重建。缺安全门时没有新 POST；原 pending 仍可 GET/load 已核原工程，本机指针无法安全清除就保留，通过唯一新增本地通知说明后打开原工程，不把本机清理失败当未创建。600 Unicode、NUL/孤立 surrogate、旧v1阻断、authority/data/access、HomeDraft/本机参考图和 manual 停点保持。

本轮实际验收：R33 原13 App + 新5 App + R35 原5 cross-tab App 共23 PASS，40.4s、0 skip/retry/flaky、实际 exit0。新例涵盖原双页竞争修后唯一 POST/B只GET原op、缺门0新POST、缺门查询并打开原工程且保指针、另页持 native 锁时关闭 prepare/clear 排队页仍0晚发/保原。38 R33 + 40 R35 + 37 cache 共115 单元 PASS，整仓类型和标准 test-mode Vite exit0。首单元3个旧夹具未等真实异步调用即 finish 及首 UI 22pass/1夹具锁定错阶段均保；只修等待真实调用、先 hold原GET 再持锁并确认实际clear排队，没有放松业务断言。旧13 HTTP夹具逻辑抽到 `skill-manual-fixture.ts` 复用，未增加允许的业务路径。

UI `.local/skill-manual-cross-tab/ui-final.log` SHA256 `f51fc3cc7c2ccf2052b718e1c6bdeb9c755627b092f91bd3d1da1f3e39338c0d`；单元 `unit-final.log` SHA256 `5c72ff6291c037ecd7836d816b08299cb8d03c6fff8cf9548b9eb751c0a371de`；修后双页 `browser-evidence/0-two-tabs.json` SHA256 `342bce3a05b85f1346e3017a436ba1c84ce19df270acadf5869530696dd14672`。本机 headless msedge `156.0.4314.42`，当前安全 origin 实见原锁 held/另一页 pending。依据 [W3C Web Locks API](https://w3c.github.io/web-locks/#api) 的同 storage bucket/context 协作与 SecureContext 条件；只保证采用本版本协议的 contexts，未刷新旧包不取锁、后端未观测 hotSwitch 均不能由纯前端证明原子，不强制重载或改旧 Run。

本轮0DB/0Go改动/0新合同/0模型/0费用/0持久服务，自有5308 runner已退出；未访问用户 Chrome 或已有剪贴板内容。原13复制例仍只在独立临时context点击写入本次已知文本后回读，未加新权限。后端与794合同继续由根统一冻结；最终合包/quiet性能窗口/全体Settings验收由根另记，不以本23项替代。

## 2026-10-25 手动创建 IndexedDB 原子槽增量

承接本文件旧 native 锁段，现已真实证明同名 WebLock 串行后，另一 renderer 的 localStorage 仍可能是旧空视图。旧 `9a373b64` 冻结包在完整 native 锁保留、B旧视图/自己写入可回读的真实双页里发出两个不同 project Idempotency-Key，单槽被B覆盖；红例及原始旧回执保 `.local/operation-slots/red-native-*` 和 `browser-evidence/red-native-skill.json`，实际 exit1。故旧短锁验收不能继续当跨renderer原子权威结论。

本增量从 `9a373b64` 独立树实施。仅 R33/R35 和并行批量消费者共用 `01e6a354` 的 `browser-operation-slots.ts` 原始事务机制；手动 Skill 仍独立 schema/原请求与原 project-creation receipt。新 IDB 单槽同步 get/CAS/put/读回后等待完整 commit，清指针写永久 null tombstone。prepare/clear 的 native 短锁包含这些事务，不跨 project POST、receipt GET、load 或 crypto。等待前的原 cache namespace/full access key、session generation、页面与原 store 在所有 await/事务回调前后重核；不把当前新绑定偷换给旧调用。原 GET404/超时/错回执均保原 ID，不换号或重 POST，不继续规划/Run/模型。

旧 `orafo:skill-manual-project:v2:<namespace>` 只读 legacy 来源，原串永保不覆盖/删除。新投影独立 `旧key:idb-projection:v1`，非权威；IDB缺行才在原 scope、Skill/idea/request/preparation 严格绑定下迁移原 ID。初始化 null 不再读旧 LS 复活；IDB不可用/abort/quota/缺 native 安全门时零新创建，已有完整原ID仍可只GET并打开已核原工程，清除不安全时保指针并显示原有保留提示。投影与旧串矛盾则保两者、明确待核，0 GET/0 POST。缺身份的旧v1仍阻断、原文不自动灌入；access变更仍人工边界，不假空新建。原600 Unicode、NUL/孤立surrogate、CRLF/emoji、manual零Run停点、HomeDraft与首页未上传参考材料均保持。额外空字符串损坏旧记录也按待核，不能判空覆盖。

页面状态改用异步已核读取 hook；初次当前scope读取完成才装载对应 SkillDetail，旧账号/服务代次/卸载后的结果不回填当前详情。隐私模式 localStorage getter 拒绝转 blocked，未知namespace在触及存储前拒绝。没有新恢复端点、迁移、模型、Go改动或新浏览器权限。

实际同源验证见 [R35本增量](R-1020-35-personal-agent-main.md#2026-10-25-indexeddb-原子权威增量取代-native-锁加-localstorage-的安全结论)：5文件122纯单元、类型与Vite2738模块构建 exit0；普通App 73项含本原13全部、双页 native 排队、强制陈旧视图、两类真实IDB拒绝/abort/quota、原GET退化保留、legacy/tombstone与冲突旧ID保护。实际新双页只有一次 project POST，B只GET原 operationId；0 Runtime/provider/quote/Take采用。夹具明确记录所有允许写入，unhandled/pageErrors为0；最终冻结同包与摘要追加在下方。自有5313随runner退出，无持久API/worker/PG。只保证采用新IDB协议的contexts，旧包未刷新与首次不可见旧LS unknown不保证协调去重，但已观测原串不破坏；不为此扩大服务端/强制刷新或旧Run权限。视觉与真实作品质量仍待用户，本轮静态夹具不当共享部署。

最终冻结 `frozen-dist` 全73普通App实际 exit0、146.790秒、73 unique/0skip/retry/flaky；`frozen-results.json` SHA256 `fb8b8ee36996c6d50f9d77f18ed1fa46ec17b7e83c713f39dc652545eca35915`。5文件122单元/整仓类型/标准2738模块构建均exit0，精确日志摘要见R35本增量末段与 `.local/operation-slots/sealed-summary.json`。旧红两次projectPOST和最终新唯一POST/B原GET的原始trace与JSON均保，不删旧失败；5313与本轮临时浏览器已退出。本轮只修两日志与共享事务门，未扩其他journal、Go、合同或服务。
