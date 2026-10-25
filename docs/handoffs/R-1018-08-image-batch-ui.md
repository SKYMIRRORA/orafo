# R-1018-08 单卡多图整批准入与原批恢复：前端交接

## 任务与分工

| 字段 | 本轮事实 |
| --- | --- |
| 来源 | 总交接第19项整批权限拦截；用户“所有任务完成，优化到最好，全权处理”“继续”的开发授权。本页是 root 明确分工后的前端实施摘要，不冒充用户逐条协议原话。 |
| 目标 | 普通单卡2–4张图一次整批准入；unknown 保留原 batch/全部 child/冻结正文/完整报价，只查原批次。 |
| 进度 | 有边界：前端普通 App 与静态 HTTP 夹具已接，真实服务接入依赖 backend135；不以夹具升成共享部署或真实内容质量验收。 |
| 时间 / 工具 | 2026-10-25，America/Los_Angeles（UTC−07），Codex relations_resume。 |
| 隔离树 / 分支 | `C:/Users/qianye/.codex/worktrees/unfinished-image-batch-ui/orafo`；`codex/image-batch-ui-20261025`。 |
| 基线 | `d278aa146f37a85e738005facb4fea29d309a84c`。共享事务 helper H0 来自 `01e6a354`，本树实际 cherry-pick 为 `ad2691e3f96c02677e008c7be3caa4456e100ead`；前端增量在其上正常提交。 |
| 分工 | 本树仅前端、专用测试及本页；backend135 由 reconcile_resume 独立负责，R35/R33 共用事务槽由 models_resume 负责；root 统一集成、合同投影与中央六账。 |
| Git | GitHub origin，Gitee 仅保留历史；本任务分支无上游，交给 root 集成，未推远端，未改 master、root 或旧 R12 合并现场。 |

## 系统位置与真实接入

1. 使用者在真实 Workbench 的普通图像卡片选择2–4张，沿原参考计划、目标版本、停用闸与全部图片报价进入；一次 POST 交给服务端判断整批准入。
2. 复用原 `ProjectProduction`、`buildImageGenerationRequest`、`quoteGeneration`、CacheScope/session 生命周期、原 Run 查询与候选展示。单图仍走原单项端点，保护编辑、专用 film/CanvasGeneration/personal 路线没有拼装成普通批。
3. 输入为同卡完整冻结请求，只有 child id/sessionId 可以不同；输出为完整父回执和有序原 child Run/operation，继续读每个原 Run，不自动采用。
4. 权威业务状态仍是后端父回执、原 Run 和费用记录。本机 IndexedDB 只持久保存恢复指针/冻结体/跟踪信息；localStorage 是投影或首次 legacy 来源，不能证明空槽、接受或未发生。
5. 接入点是 `workbench.tsx → store.ts → production.ts → runtime-image-batch.ts`。未知批次使用 `ImageBatchRecovery` 的“查询原批次”；存储跟踪满或持久容量不足时有显式下载与安全退休入口。
6. 后端协议和隔离 PG/HTTP 实证见 [backend135 专项交接](R-1018-08-image-batch-admission.md)，后端提交 `118acbd88045cf49ecf25c8c8c83760ebff8cec6`。本页前端夹具与该后端实证分开记录。

## 请求、回执与报价

- POST `/runtime/image-batches`：`schemaVersion:1 / batchId / projectId / branchId / targetObjectId / items[2..4] / expectedQuote`。
- 每个 item 是当前 UI 真实生成的普通 image/delegate 原体，预算 `{maxSteps:1,maxImages:1}`，保 goal/size/ordered refs/fence/provider/capability 的 presence。当前 UI 省略 sessionId；没有把服务端可兼容的额外零预算字段或空 sessionId 填进自己的请求。
- 完整报价绑定 version、credits、estimate 和所有 line 的 sku/model/calls/perCall/credits；张数与行合计均验证。Workbench 比较全 N 的完整新旧报价，变动会回原数量确认，不只比较 total。
- 202 accepted/rejected 回执均验证原 request canonical 内容、SHA256、全部报价、状态、完整 child 顺序、ordinal 从0、runId 和 `${runId}-step-0001`。accepted 缺一个 child、换序、错 op 或任一正文/报价差异均不能清指针。
- rejected 是明确0 child 的服务端拒绝；UI 写明“本批未提交任何图片任务”，保留当前未发输入。unknown/403/404/409/503 不换 batch/child、不重 POST、不回退逐项发送。GET `/runtime/image-batches/{原batchId}?projectId&branchId` 是唯一原批恢复路线。
- 单卡>4张明确0生成 POST；原>4总量确认和报价仍在，多卡各自按卡准入，本轮不保证整个多卡总量原子性。
- 没有父 Run；原 hold 仍由原 worker ReserveProvider 时点处理。本机接受回执不保证所有供应商成功、不证明已采用或已成片。

## Canonical 与跨语言依据

规范是递归对象键 UTF-16 排序、数组原序、JSON.stringify 字符串语义、safe integer；保 null 与缺省区别，拒 NaN/Infinity/小数/unsafe integer/孤立代理、稀疏数组及未知业务字段。后端还负责 raw JSON 重复键/数字 token/深度/大小检查。

三个独立真实 Go 向量已在 TS 回归中逐一核到同值：

| 覆盖 | SHA256 |
| --- | --- |
| `<>&`、中英 emoji 与 literal U+2028/U+2029 | `1397951b3eeb6bee1382a99e94037e58e2ad03c18d8c12e19a3a9d158eeb482c` |
| BMP/astral 特殊键 UTF-16 排序、null/empty/嵌套数组 | `e85096f0402590ab7609394689b4138ae544eb9eba4cea85d97ffc53d157209f` |
| 实际分隔符与字面 `\\u003c\\u2028\\n` 不混淆 | `28ccd308a5e966bf15bbe049102ed4f957af7bb723c9421c44c430f4d21a4aed` |

Go 向量权威源码在 backend135 `image_batch_types_test.go`。其 `.local/image-batch/accepted-receipt-example.json` 是真实隔离 PG/HTTP 原回执（digest `8621949850795f8cae448415188e65454167c1e59c3f85fbfb0754ed805d98f8`），使用 Go native 兼容字段形状，不是 UI build 产物；没有删字段后冒充原 PG 回执，也未声称该扩展形状通过本 UI 子集 validator。

## 持久化、账号与关闭围栏

- 槽绑定完整 CacheScope（authority/dataEpoch/workspace/actor/accessEpoch）、session generation、工程/分支/卡片；异步旧账号、同 actor 新 CSRF、A→B→A、换 realm/access、关闭或 lifetime abort 均不能发送新批、清原指针或写当前 UI。
- 新生成先核原槽和当前身份，再在锁外完成 `ensure(cardId)`；确定目标保存失败不占 pending，0 runtime 请求，用户修复后可再次显式生成。之后才创建并持久保存全部原 ID/正文/报价，再跨生成 POST 边界。
- 使用 H0 IndexedDB readwrite 事务 CAS 与同事务回读，等待 transaction complete 后才能 POST。事务中无 HTTP/crypto。native WebLock 仍是准入前置，IDB 或事务不可用时不发新生成；没有内存降级槽。
- 只有 IDB 未初始化时才在 native 门内严格核对并导入当前 scope legacy。已初始化的空槽/tombstone 不再从陈旧 localStorage 复活。IDB 保存完整原 request/digest/quote/child；投影丢失或 quota 不会丢掉 DB 原编号。
- 原 legacy key 只读保原字节，新投影另用 `:idb-projection:v1` 后缀。已初始化 DB 不覆盖旧包后来写入的未知记录；无法保证旧包的协调，但不会毁其原件。DB 不可读且新投影与 legacy 不同，保留两串并封锁等待核对，不猜哪份可 GET/清理/重发。
- localStorage 投影失败不再被当作权威事务失败；该情况有“真实 IDB 已提交且刷新恢复原编号”的正例。零生成提交的失败例改为真实 IDB 事务 abort/不可用，而不是继续把投影失败称为权威存储失败。
- accepted 先持久跟踪完整回执和所有 child，仍保 pending；回读成功后再以同 fullscope/exact-pointer CAS 清 pending。门或 DB 后续失效，原 GET 仍可确认，原 pointer 保留；同次会话已确认的信息不会被异步 restore 覆盖成 generic 未知。
- count1 的请求路线与冻结正文未改，但真实 App 新单项须先只读该卡权威 batch 槽，避免异步启动时旁路未知多图批。权威槽不可读时暂拒新生成；这是一项新增浏览器存储安全依赖，旧 Run GET 不因此受阻。无 product batchScope 的旧纯库适配器不是实际 App 证明。
- 当前输入/选区由既有草稿机制保留；本批接受、拒绝、GET、退休均没有清创作助手当前输入。

## 本机跟踪容量与安全退休

每卡最多200批；H0 原始槽另有2MiB资源界线。达到200或新持久写入失败且有既有跟踪时，显示下载原记录的入口，不自动 slice/drop。

用户先下载完整当前 scope JSON，并明确勾选“已保存下载的批次记录”，再点“核对并清理已完成的本机跟踪”。此动作：

1. 对每个父 batch 都 fresh GET 原回执并完整比对；rejected/0child 也不能只信无签名本机 JSON。
2. accepted 逐个 GET 所有原 child，核完整 scope/冻结正文/refs/fence/provider/ID，并只接受 succeeded/failed/cancelled。interrupted、waiting_external、queued、unknown reason、错体/错 realm/撤权/404/503/读取失败均保留。
3. 只在原导出 slot 全量 exact-CAS 仍成立时退休已核批次的本机跟踪；pending 永不因此清除。服务器父回执、原 Run、费用、候选与原件不删除。
4. 没有可安全退休者时明确保留，并提示等原任务核对后再处理；不会伪称清理成功。下载是本机提供文件，不冒称用户已在实体设备保存或完成跨端备份。

## 红例、修正与验证

所有下列原件留在本树 `.local/image-batch-ui/`，不提交媒体、截图、trace、构建包或运行日志。

- `app-before.log / results-before.json / helper-before/`：冻结 d278 普通 App，单卡2张实际2次 child POST、0 batch POST，是真红。
- `late-poll-red-real.log`：同 actor 切 authority 后旧 child 轮询重新灌回2行；现以 epoch/session/ingest 围栏拒迟回。
- `ensure-before-claim-red.log`：ensure503确定0 runtime，却留 pending；现目标保存前置，503/409后可明确再生成。
- `results-24-before-parent-proof/` 与 `app-final24.log`：旧 native锁+localStorage 方案出现实际2个 batch POST；失败保留，不能沿用此前22绿称完成。
- `race-native-diagnostics.json`：同名锁串行，A锁内写A后B仍读到陈旧空并写B；原第一失败网络证据在 `race-network-original.json`。IDB 权威据此补入，未靠延时、减少竞争或放宽1batch断言。
- 旧矩阵中的 toast/横幅多匹配、前台键盘菜单并发等夹具失败及原单卡5张旧测试失配均保留。单卡5张报价与参考计划仍验，分发断言按现行拒绝>4改为0逐项回退，并保单图原参考路由例。
- `app-atomic-final26.log` 的25过1红是已确认 accepted 提示被异步 restore 覆盖；原指针未清、没有重派。对应窄修后 `closure-two-app.log` 两例通过（缺门原GET、离开工程迟ACK原批回开）。

| 验证 | 环境 / 实际结果 |
| --- | --- |
| 单批专项 + H0 单元 | 78新批量单元 + H0原8单元 =86通过；涵盖全体字段/3Go向量、IDB跨投影陈旧读、原ID/迟回、真实target拒绝、父fresh proof、假rejected/子终态、exact-CAS、quota、200/提前容量恢复、legacy保原与冲突封锁。 |
| 全 Web | `web-final-projection.log`：252文件通过/2原跳过，4028通过/3原跳过，exit0；跳过没有当通过。 |
| 标准构建 | `final-projection-build.log`：根 `npm run build`，含 tsc --noEmit 与 production Vite，2738模块，exit0；保原 chunk 警告。 |
| 原生双窗口 | 最终分键包 `final-projection-race4.log / results-final-race4.json`：同 context 两真实页，摘要准备屏障后释放，不包装原生锁，等双方摘要结束及锁队列清空；4轮通过（20.5秒），每轮1batch/0child POST。中间包 `atomic-race-unwrapped4.log` 另4轮保留，不混成同一源码。 |
| 最终普通 App | `app-projection-final27.log / results-final27.json`：27通过、0skip/retry/flaky、78.39068秒、exit0；自有5309/单worker/retries0，Edge156.0.4314.42。此前同源协调/关闭包 `app-final27.log` 的27通过另留，不替代分键后的最终结果。 |

三宽1280/390/320涵盖实际2/3/4张完整 N 报价、原输入、丢ACK刷新/原GET与恢复横幅边界，200批记录下载/确认/退休/再次显式生成也三宽验证。其它包括拒绝0合成 Run、404/503原指针、IDB真实 tx abort/缺门/禁DB、投影失效原ID恢复、真正双页、账号迟GET/迟POST、关闭工程迟ACK、authority/data/access隔离、bootstrap未核和count1原端点。

HTTP只由严格本地夹具提供；所有未列请求阻断，逐例断言 unhandled/pageerror=0。这里的 Run/0child 是夹具状态，不当数据库0写、worker发派、供应商成功或用户原媒体验收。真实后端 PG 证据由 backend135 单列。

最终27例对应28份 ledger（含第二真实页）均 unhandled/pageerror/外部导航/popup=0。三宽截图在 `results-final27/`；self preview 5309 已结束且无监听。最终201文件包与最后标准构建逐字节一致、0漂移；原 d278 冻结包与全部旧失败证据保留。

| 原始字节清单 / 回执 | SHA256 |
| --- | --- |
| `source-manifest.raw.json`，1064份 web/e2e 源文件（不含本地依赖/证据） | `61beebdec8688efc84ede0ae3cf6283720c5eef8c217c16df53f743d883d3269` |
| `bundle-manifest.raw.json`，最终201文件 production 包 | `9a80d4db5904d988854d2189161fdb26f51cbb2c5c908f262bef71e63005645a` |
| `baseline-dist-manifest.raw.json`，原 d278 production 包 | `8e49fd4b0010ef0e55cfe30f16ed8bbb5902e62ce9c9bcfa938d81803133c04e` |
| `final-receipt.json`，原件哈希、27终态、28ledger与0漂移 | `807c70ae14101312ca6887d3cecb7c04014adbd16dc2129d5e756064083cb2c9` |

上述为文件系统 raw bytes，不把 Windows CRLF 与 canonical LF 混算；H0 helper在原提交与本树父提交的 Git blob 同为 `e7ee4716c6909e5cf90bd00a787beba6a13259f9`，检出换行差异不冒充源码变化。

## 交付与下一步

- root 先合 H0，再合 backend135 与此前端增量；本树只按显式路径提交。没有 API/worker、8916等效服务、PG55440、模型/原 unknown 重派、费用、采用、支付或共享发布操作。
- root 的对话导出只接 Workbench 原 nodeHistory hook第6参及 historyControls 两 prop，当前旧基线没有该 client 方法，本分支没有重复接线；集成时须保 root 对应导出签名和本批 scope/lifetime 闸。
- 中央六账、生成 OpenAPI/CLI 投影、最终合包验证与主线推送由 root 统一。真实普通账号连接新服务、共享部署、实际收费准入、供应商结果与专业质量仍须各自获权/留证。
- 本机证据 SHA 与构建全文件 manifest 在 `.local/image-batch-ui/` 收口，不将未运行或此前通过替换成最终通过；交付 commit SHA 由提交后回执给 root，不为自嵌 SHA 改写历史。

## 2026-10-25 单项待核不能切多图旁路：窄增量

本段基于前端提交 `1bf2e32504f9d4b36e74b0dd5130cb7ce9b259dc`，root 已合为 `15a896b5` 后复审提出同目标交集。只改 production 的 batch 入口、窄测试/夹具及本页；没有改 root H1 的 R35/R33/helper、Go 或中央投影。

真实缺口：旧单项待核 guard 在 `launch` 的 count>1 分支之后，多图分支会先 execute 并 return。构造器原本就同步读旧 `image-requests:v1` 并把非终态原 ID 装入 runs/unlisted，故“尚未 start/poll”不能免责。

- `single-to-batch-red.log`：原单项实际失败后形成 waiting_external/unknown，随后带新完整报价选择2/3/4，各出现1次新 batch 调用，3个真实单元红例。
- `single-to-batch-app-red.log / results-single-guard-red.json / results-single-guard-red/`：冻结1bf原201文件 production App，合法原单项 unknown 指针仍在，普通节点菜单选择2张并读取新报价，实际发了1次新 batch POST、0 child POST；这是实页可达红例。
- 修复在多图入口任何异步/claim之前检查既有单项 pending，并在非 runtime 的目标准备前后再核。额外同步读取 exact 旧 key，只用原 card/ID/scope/非终态元数据封锁，覆盖本实例启动后才被另一实例保存的指针；旧 body/provider/id/报价/重试规则不改变。
- 旧 key 没有 authority/data/access 证明；它只能阻新批，不授权本轮迁入新 IDB、回查或向当前 realm 派发。本轮没有写删该旧 key，也没有把 LS absence 当成跨 renderer 原子协调保证。
- 6项窄回归覆盖2/3/4张、构造后尚未start的同步原指针、当前实例启动后外写、ensure期间外写；后3例同时断言0新增旧 Run GET/list、0新 batch/child POST，旧 raw 保持。`single-to-batch-green-first.log` 的84项批量专项全过。
- `single-to-batch-app-green.log` 同一实页反例修复后通过，0新 batch/child POST、原 single 指针逐字节一致、无新 batch IDB槽，当前未发输入保留；没有靠 UI busy 状态跳过 controller。

本增量标准 `single-guard-build.log`（含 tsc/2738模块）exit0；同一子树 `web-single-guard-final.log` 全Web4034通过/3原跳过，H0八项在内。最后补充断言后 `single-guard-unit-final.log` 84通过，`single-guard-type-final.log` 再次类型exit0。

最后冻结包 `single-guard-dist`：`single-guard-final28.log / results-single-guard-final28.json` 28App全部通过、75.429269秒、0skip/retry/flaky，29份对应ledger全部 unhandled/pageerror/外部/popup=0；5309已无监听。201文件实测包与最后标准build逐字节相同、0漂移。前述27App、2POST旧红与本次single→batch红例全部保留，不用新绿覆盖旧失败。

增量原始字节清单：`single-guard-source-manifest.raw.json`（1064源）SHA256 `6377fdebca395ccd62458dde1fccc1682309172d8416f5741bde556b2a41cb9b`；`single-guard-bundle-manifest.raw.json`（201包）`477944d74e5d4d0bdd9628dedb028e181c20c7569f3ab77bfeb3fb503e0cd24f`；原件/终态汇总 `single-guard-final-receipt.json` `92d220dbb689eb0bd430834c830dafc1e730a7150c062ba18a2c910bf454c1ca`。仍是当前子树的静态夹具证据，未启动API/worker/PG、未做真实费用或unknown重派。
