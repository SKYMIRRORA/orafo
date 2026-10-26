# R-1020-35 个人智能体免费生命周期收口

2026-10-25，基线 `54a52319`，独立分支 `codex/personal-memory-closure-20261025`。承接总交接第 5 项；当前两批分别提交，不能以第一批称关闭/刷新后的未知 CRUD 已恢复。

## 第一批：提示与免费生命周期

个人记忆属于当前账号/工作室私有 authoring 数据。复用原 084 资料、记忆和 mutation digest 表及自然语句审阅入口，当前读取交给个人档案/下一轮检索说明；Runtime 和收费任务不写回这些资料。

- 修复真实普通 App 红例：同链启用的业务 409 没有 `currentRevision`，此前却显示“在别处更新”。只有实际安全整数 `currentRevision > 0` 才提示版本变化；同链/同范围拒绝按固定安全文案说明，未知诊断不回显。
- 读取失败与写入被拒分开。已读成功的档案不会因写入冲突变成未读；写入成功但随后 GET503 仍保留成功提示，当前读取标“待读取”，不显示可检索结论。显式刷新只读不再提交。
- 新真实 PG/HTTP 账号链覆盖新增、更正、停用/启用、同链业务冲突与实际 CAS 区别、遗忘清文、原创建回放不复活旧正文、同工作室 B 隔离和刷新。四张运行/费用表均 0。

实际隔离验证（非共享部署或真实模型读取质量）：

- 独占 PG55440 `orafo_root_final`，`go test -work -p 1 -parallel 1`，原四生命周期、上下文单连接、HTTP 新整链及两个本地 fake harness 编译/撤回专项：7 顶层 + 10 子例全 PASS，0 skip，实际 exit0。`.local/personal-memory/go-stage1.json` SHA256 `e79603488a0cfc31a122038abe93499356a13081621e034f9d7d26cc4fbb7590`。
- 三文件前端单元 28 PASS；整仓 TypeScript 与普通 App test-mode Vite 构建 exit0。
- 静态普通 App / httproute 明确夹具，5297、API target1、禁自动登录、headless Edge；7 UI 全 PASS，1280/390/320 自然记住→更正审阅→返回/取消→更正→遗忘→刷新，以及 A→B 迟到读取/写入和成功写入后读取503。只允许预期 private CRUD/草稿写；无 Runtime/provider/quote/采用。最终日志 `.local/personal-memory/ui-stage1-rerun.log` SHA256 `548bb6959e511333462d9b21d65ba65e5aeab4cd36b6de92133c505e293de377`。
- 原同链 UI 红例保 `.local/personal-memory/hints-before.log` / `results-before`；首轮夹具 4pass/3fail（notice 选择器/手机侧栏未展开）及中止的错误入口夹具日志均保，不冒充产品失败或最终通过。

没有启动 API/worker、供应商或用户浏览器，没有改现有迁移/模型价目/Run/unknown。关闭检索的实际编译使用本地 fake Gateway 专项；不声称模型实际读取或内容质量已获用户认可。

## 第二批：原编号持久恢复

原普通 App 红例已确认：服务端夹具已落一条记忆但 ACK 丢失，刷新后原 messageID 和查询入口丢失（`.local/personal-memory/lost-ack-before.log`、`results-lost-ack-before`）。新版 journal 在发送前成功写入并回读最小元数据：原 messageID、kind、目标 ID、请求摘要、已核服务 namespace 和完整 access key；没有记忆、偏好或请求正文副本。原 084 表只存 digest/指针，继续复用，不加迁移。

新只读 `GET /personal-agent/commands/{messageId}` 源合同字段为 `schemaVersion:1, workspaceId, actorId, messageId, kind, targetId?, requestDigest, appliedAt`；四种 kind 为 profile / memory.create / memory.patch / memory.delete，profile 不返回 targetId。只允许当前 cookie 会话，按当前成员权限及原 actor/workspace 查询，`private, no-store`；不返回旧或当前正文。资料与记忆当前值通过原 GET 另行读取。原 authenticate 的 TouchSession 续期仍允许；“只读/0写”只指个人操作、资料、记忆、命令、Run 与费用业务表，不声称全数据库零写。

- 关闭/重开/刷新默认只查询原 messageID；GET404/503、不符摘要/身份或未知响应均保 ID，不推断未发，不换号或自动重 POST。已核不同 authority/data 分槽可独立显式新建；未知 realm 不读旧 journal 或发送；相同 namespace 的 access 变化保记录待人工核对，不假空重建。
- 每个 await 前后检查完整 cache key 和会话 generation；关闭组件后失活，A→B、同账号新 CSRF、A→B→A 迟回均不得清旧指针或 B 指针。清除按原 journal 完整值 CAS，业务/CAS 明确拒绝只清本次指针；本地 `auth_scope_changed`401 属未知，不当服务端已证实拒绝。500/408 也保未知。
- Go 原算法仍为 `Hash(json.Marshal(typed payload))`。前端严格按四种结构的字段次序、omitempty、安全整数、Go TrimSpace 和 HTML/U+2028/U+2029 转义生成摘要；四个独立实际 Go 黄金向量与 TS 对齐（CRLF/emoji/HTML、nil 省略、大整数）。不使用任意对象 JSON.stringify 作跨端绑定。
- 查询原操作成功不等于当前资料已读成功。只在本组件保存的原 messageID 匹配时清自己的原输入；另一个自然审阅/设置栏的未保存内容保留。原冻结包三个真实 App 红例及修复回执在 `draft-binding-before.log` / `results-draft-binding-before`。
- 顺带收口读取真红：503 旧列表此前仍显示“可检索”，初始503误报空，原冻结包两例失败保 `read-state-before.log` / `results-read-state-before`。现在显示上次读到、当前待核；初始失败不能判断空，审阅入口读失败禁保存，显式读回成功后才能保存。

前端最终同源验证：5 文件 91 单元 PASS（含本地401、原 op/摘要/目标/账号绑定、quota/readback-beforePOST、失活与 namespace 切换），整仓 TypeScript 与普通 App test-mode Vite exit0；26 普通 App UI 全 PASS，1.1m、0 skip/retry/flaky。覆盖 1280/390/320 自然生命周期和 lost ACK 原号恢复、四种 CRUD/profile、404/503 关闭刷新、quota0POST、未知 bootstrap、authority/data/access、A→B 原 POST/GET 迟回及查询旧 op 保其他草稿。`.local/personal-memory/ui-stage2-closure.log` SHA256 `9ad4b49a848661f272b304d11e865f97dfc20021646a55ba47c2d14c3e5e740a`；单元日志 SHA256 `7725cb8429b5f96580eaf76658671d9523243e229ecfd58cb46f246e9035c61e`。中间夹具失败（关闭后入口动画、可变 fixture 文本被删成空、账号切换须重开设置）和此前23项通过均保，不覆盖旧失败。

后端最终独占 PG55440 实测：`go test -work -json -p 1 -parallel 1`，新增 `TestPersonalAgentCommand*` 9 顶层/10 子例，另同源原 HTTP/CAS 与 OpenAPI 两顶层/10 子例，共 11 顶层 + 20 子例 = 31 全 PASS，0 fail/skip，实际 exit0；两批按 package/test 去重为 17 顶层 + 20 子例 = 37 PASS。新 GET 3s 预算，取消/数据库异常按既有 fail 返回5xx，保未知，不当404；60ms会员锁取消后同 MaxConns1 正常再读。原 ACK 丢弃后编辑/遗忘依然只返回原 metadata；同 actor 另 workspace/同 workspace 另 actor 404、匿名401/bearer403、认证前撤权401与已认证后当前权限复核403均实测。14业务表摘要不变，既有 auth_sessions 续期实际发生并单独验证。`.local/personal-memory/go-stage2.json` SHA256 `444e93193971acd3e6744eae561f552880507c1366fc6e1a52566a8d8cadfa4b`；去重摘要 `go-summary.json`。测试完成 docker psql 回读测试 schema0、其他连接0，55440已释放。额外现有纯合同验证 794 registered/794 documented 及个人旧语义合同均 PASS，证据 `.local/personal-command/contracts-pure.log`。

### 2026-10-25 跨标签页原编号准入增量

独立树 `personal-command-cross-tab/orafo`，基线 `ef93f425`。本增量没有改 Settings 编辑器所有权源码，也不把本树 UI 回执当作已覆盖根另合的 `f922` 编辑器修复。

原 ProtectedStorage 与 journal 只有同步 get/set/readback，无 WebLock/IndexedDB 外层事务。真实同 BrowserContext 两个独立 window 共享 localStorage，测试 runner 用 page.route 拦同源同步 XHR，分别在两个实际 prepare 的 getItem(null) 后停住；两者都读空后先放 A 保存并发送（ACK 仍 held），再放 B。原 `ef93` 冻结包实际两次 memory.create POST、两个不同 messageID，唯一槽只余 B，精确红例 exit1，非单 V8 Promise 假并发。原三源构建到独立 baseline dist 后按字节 finally 恢复，三个恢复摘要逐项一致。原件 `.local/personal-command-cross-tab/two-tabs-baseline-exact.log` / `two-tabs-baseline-exact.json`；首版屏障与一次测试自身等待均另存，未覆盖。

现在由同 namespace 的原 slot key 获取 native exclusive WebLock，只有“检查原 pending→保存并回读原 ID”与“比较原完整指针→删除”两段短同步临界区持锁，HTTP POST/GET 在锁外。锁等待前封存的完整 cache key / session generation 在 callback 内再核，不改绑新 scope；关闭、权限代次变化、新 CSRF、A→B→A 迟回不能写新槽或删旧槽。没有安全上下文/可用 API、getter 拒绝或请求取消时，新 POST 前明确未发，且在可能缺失的 crypto.subtle 前先核门。原 GET 仍能确认原 metadata；无安全门时不执行假 CAS 清除，保留原编号并明确显示“原操作已查询确认完成，但当前浏览器无法安全协调恢复标识”。不重放未知 POST，不存额外正文。

依据 [W3C Web Locks API 编辑草案](https://w3c.github.io/web-locks/#api)：同 storage bucket 的独立 contexts 共用锁管理器，exclusive 同名互斥，callback 完成后释放，接口限定 SecureContext。本机 headless msedge 实测版本 `156.0.4314.42`、`isSecureContext=true`；修复后 native query 实见 A held/B pending，B 未读空、未 POST，A 原未知 ID 保留。锁是当前代码参与的跨 context 协作，不声称阻止旧包或手工改写 localStorage，也不声称所有浏览器已验。

当前 40 journal 单元（单元即时锁 fake 只用于 scope/异常，不能替代双页证明）、五文件 105 单元、整仓类型与普通 App test-mode Vite 均 exit0。新五项真实 App 专项已通过：原双页竞争、无门0新POST、无门原GET保标识，以及另一个真实页持锁时 prepare/clear 排队中关闭仍0晚发/保原。最终原26项+新5项同包31 UI 全 PASS，1.3m，0 skip/retry/flaky，实际 exit0；首轮30pass/1夹具错误已保，原因是未等 B 的异步 HTTP 实际到达就读取 commands[1]，只补实际请求计数等待，没有放松断言。最终 `.local/personal-command-cross-tab/ui-closure.log` SHA256 `d5730dd8b3d2126cf3d8f03b1dbf546dc65149f28b3c0b79d5586885008f253a`；native双页原件 `browser-evidence/0-two-tabs.json` SHA256 `b75cf177509351fadfe0d089ab1b80d80353bb5292a0e8d563f74c5e90659f63`。本轮0DB/0模型/0费用/0持久服务；仅静态自有5308，普通主台和用户 Chrome 未动。

R33 最后相邻收口已将同一短锁实现抽到 `browser-slot-lock.ts`，只接受 R35/R33 两种原 slot 前缀；本 journal 仅委托该 helper，schema/原 ID/typed digest/unknown 与 retained 行为不变。基线 `e0302553` 本轮 R35 40 单元及原5 native双页/unsupported/queued-close App 全过，并与 R33 原13+新5组成23 App 同包通过；完整回执与协作锁/未刷新旧包限制见 `R-1020-33-skill-detail.md` 10-25跨标签页段。不将此替代根整合后全部 Settings 编辑器所有权/读写生命周期验收。

新 GET 源声明由根统一生成合同/CLI；本树不改中央六账或 generated。没有启动持久 API/worker、供应商或用户浏览器，不变 Run/quote/图片 unknown 或付费恢复。此前已经关闭且未留编号的历史请求不能凭空重建；本次只保证新版发送前持久化的原编号恢复。实际模型读取质量、旧收费任务恢复、共享部署与用户内容验收仍未验。

## 第三批：列表动作不消费另一份记忆草稿

独立复核基线为根 `ef93f425`。第二批的跨 profile/memory、不同自然审阅保护仍有遗漏：先在新增记忆框留下另一份未提交草稿，再停用或遗忘列表中的已有记忆，普通成功 ACK 和丢 ACK 后查询原操作都会无条件清掉编辑框。冻结基线普通 App 四个真实红例全部收到空串，保存在 `.local/personal-memory-editor-owner/ui-before.log`、`results-before.json` 与 `results-before/`，不改旧回执或将旧26项通过当成此边界已验。

本批只修 `PersonalAgentSettings`。文字、范围、编辑目标组成一个随编辑变化的 RAM 指针；表单提交按原 messageId 捕获它，只有仍是当前指针才消费输入。列表停用/启用及无关目标遗忘没有编辑器所有权，ACK/原 GET 均保其未提交正文、编辑目标、原选区方向及滚动位置。遗忘的确是当前编辑目标时，按明确目标和同一指针清除正文/编辑状态，不能恢复已遗忘原文或悄悄转新建。已有范围选择保留。捕获只在组件 RAM，不往 minimal journal、草稿服务或其他存储再存正文；关闭与权限/账号切换仍清本组件指针，原操作恢复仍用第二批完整 scope/session/原ID与摘要核验。

实际验证均为普通生产构建 App 加明确 HTTP 夹具，不是共享主台或真实用户数据：

- 自有5307、禁自动登录、API target1、headless Edge；26项原 App 加8项新边界同包34 PASS/0skip/retry/flaky，再补2项原表单 ACK/原 GET 仍能消费自己的输入，去重36项全 PASS。新10项覆盖列表toggle/delete×ACK/原GET、别目标编辑稿、同目标遗忘以及自己的表单提交。新保留用例逐项核 `selectionStart`、`selectionEnd`、`selectionDirection`、`scrollTop`；只有专用 private CRUD/原GET 与输入草稿夹具写，无 Runtime/provider/quote/采用，`unhandled`/`pageErrors`均0。
- 整仓 TypeScript 与同源 test-mode 普通 Vite 构建 exit0；五个相关纯单元文件58 PASS。未重跑 PostgreSQL，不改后端、鉴权、合同生成、中央六账或原业务表。
- `.local/personal-memory-editor-owner/ui-all.log` SHA256 `ef44222e0c486f927344129bfcb9716330241c32ad5059ee68dfb37c5c7f54eb`；`ui-submitted.log` SHA256 `f556403482a7afbf4c27de61d3c813eb183c8e1aca2a2900962b815078fa12ca`；四红 `ui-before.log` SHA256 `8658911347c6230844700541ac612a33a8dfe6dd7683a847be7d14678ddd556d`。采样、截图与trace留家，不入库。5307测试服务已随runner停止。

独立源审没有发现其余已列 journal/hook/Intent 围栏的另一确定错误：四个实际 Go typed digest、HTML/分隔符转义、省略字段/安全整数、发送前持久化回读、GET404/503保原ID、本地 `auth_scope_changed` 不按服务端4xx清除，以及完整 scope/session generation 和卸载检查仍在。新 metadata GET 仅 cookie、当前本人/工作室与当前成员权限；这是比旧私有 profile/memory CRUD 更窄的查询能力，旧CRUD本人 bearer 读与 write/read区分未改变，不能据此给 CLI 扩私有 command 可见范围。共享部署、旧 held/unknown 的收费恢复与用户作品质量仍另验。

### 2026-10-25 IndexedDB 原子权威增量（取代 native 锁加 localStorage 的安全结论）

本轮从 `9a373b64` 建独立 `codex/browser-operation-slots-20261025` / `unfinished-browser-operation-slots/orafo`。原已发布短锁方案的验收只证明当时浏览器读取，不能保证跨 renderer 的 localStorage 缓存立即一致。新真实反例保留 native LockManager、不改后端：第二个独立页面故意保持初始空 LS 视图且自己的写入可回读；A 的 POST 仍 unknown 时 B 在同名 native 锁内实际读空，又发出另一个 memory.create。旧包两次 POST、两个 messageID 与 B 覆盖旧槽均实见；同法手动 Skill 也两次 project POST。基线 `red-native-app.log`、两份 `browser-evidence/red-native-*.json` 和 trace 均保本机，实际 exit1；非单 V8 Promise 并发模拟。早先两轮屏障/选择器夹具失败与首绿失败均保留，不作为已修业务通过。

共享原始槽模块单独提交 `01e6a354b0c11121734af8cd757054c0ba55eeb1`，仅 `browser-operation-slots.ts` 与其8纯单元；共享 helper SHA256 `21f76dcf167da89cb6e8d6c22152bee647a1fddbe6e424e001d9c8c0c1d9f9d1`。relations 的批量 journal 消费相同字节，批量协议本身不属本增量。新 DB `orafo:browser-operation-slots:v1` / store `slots`，每个原 namespace key 只存 `{version:1,raw:string|null}`。首次缺行与已初始化 null 严格分开；清除只写永久 tombstone，不 delete。原始 readwrite 事务内同步 get/比较/put/读回，只有 transaction complete 后再核原 scope 才成功返回；回调不 await 网络或 crypto。native 短锁仍限 prepare/clear，HTTP 与摘要运算在锁外；IDB 是跨页面唯一权威，localStorage 不再决定新操作准入。

R35 原 LS `orafo:personal-command:v1:<namespace>` 永远只读，迁移也不删、不覆盖；新可选投影另用 `旧key:idb-projection:v1`。未初始化槽仅在当前已核 authority/data/workspace/actor、完整 access key 和原 metadata schema 校验后认领旧原 ID，不能把未知/异域/错权限记录当空；原 metadata GET 仍核 kind/目标/摘要/原账号与工作室。已初始化槽（包括 null）不再导入旧缓存。投影 quota 失败不撤销已完成的 IDB commit，也不因此换 ID；IDB 失败/abort/quota/缺安全门则零新 POST。IDB 不可用时，完整旧指针或投影只供原 ID GET；不能清 pointer。两串矛盾则保两串并明确待核，0 GET/0 POST，不猜哪一个有效。没有额外保存记忆正文，原四种 typed digest、404/503 保原 ID、本地 auth_scope_changed401 保未知、当前资料读取与原操作完成分离及编辑器所有权均保持。

journal 读取改成异步。个人 hook 按每次读取 epoch、当前完整 cache key、原 session generation 与 mounted owner 丢弃旧结果；prepare/clear 等锁后和 IDB 请求/提交后再次核原绑定，不改取新 scope。真实关页、A→B、同 actor 新 CSRF、A→B→A 与晚 clear 的原用例继续核原指针，不自动恢复模型或重发 CRUD。

同源普通 test-mode App、自有5313、API target1、禁自动登录、独立 headless Edge `156.0.4314.42`：73项（新增14事务/迁移/陈旧缓存边界 + R35个人36 + R35/R33原争锁/关页/无门10 + 手动 Skill13）已整组实际通过；最终冻结源复跑回执和日志摘要在下方。覆盖三宽1280/390/320、真实两页陈旧 LS 唯一新 POST/另一页原 GET、native 两等待者、IDB missing/实际 transaction abort/quota 零发送、IDB失效退化GET保指针、legacy原串保留和 tombstone 后刷新不复活、矛盾旧renderer原ID保留、自然记住/更正/取消/遗忘/资料修改、lost ACK、读503与原输入所有权。5文件122纯单元、整仓类型及标准Vite2738模块构建实际 exit0；纯单元不冒称原生跨renderer证明。原剪贴板例只读本轮点击刚写入的已知 Skill 文本，未访问用户既有剪贴板或用户Chrome。

[IndexedDB 事务生命周期与调度规范](https://w3c.github.io/IndexedDB/#transaction-scheduling-and-lifetime) 与前节 Web Locks 条件是机制依据。本轮只证明使用新 IDB 协议的同 origin/storage bucket contexts；旧包未刷新仍可只写旧 LS，首次迁移若其 unknown 对新 renderer 不可见，纯前端无法证明不存在或完成跨版本去重。本轮不覆盖/删除已观测旧串，不加 ServiceWorker、强制热切换、后端闸门或新私有权限；浏览器存储被用户清除、不可见旧包与跨设备不是已证协调范围。0 PostgreSQL/Go/新合同/持久API或worker/供应商/收费/采用；旧 held/unknown 与真实模型读取质量未扩验。根统一最终合包、中央账、生成合同与发布。

最终冻结同包回执：`frozen-exit.txt=0`，Playwright JSON 实际73个 unique spec ID，73 PASS / 0 skipped / 0 unexpected / 0 flaky，146.790秒；`frozen-app.log` SHA256 `7e99499e483d71d6fbd83c649caa7a79beeac2899bd5fa19c32cc6e131697421`，`frozen-results.json` SHA256 `fb8b8ee36996c6d50f9d77f18ed1fa46ec17b7e83c713f39dc652545eca35915`。前一同包71与随后73通过日志分别保 `green-final-app.log` / `closure-app.log`，本最终回执是修复 privacy getter 后的 `frozen-dist` 全量73重跑，不混算去重次数。`unit-sealed.log` 5文件122 PASS、0skip，SHA256 `4a9dc8d30d5d43b787eabd2f83fc50cd2394c3712ac3c2c1514cc464d27f2b33`；`type-sealed.log` SHA256 `d70e471e4f29415a5a3dd680c31cf3de992544d99f4ef6885214fe46c17be640`；标准2738模块 `build-frozen.log` SHA256 `0940fa40a5b5142f3371a77ce088651d0a7ae5be513e59c52c5aff0ab237d12d`，三项实际exit0。旧native完整两红 `red-native-app.log` SHA256 `bc9b17f73f9b35308ce551cf7a3855f643ad0eaf43901020f99808694d19c621`；红绿双页原件摘要与实际统计在 `.local/operation-slots/sealed-summary.json`。所有证据留家、不入Git。自有5313无监听、runner及其临时浏览器均已退出。
