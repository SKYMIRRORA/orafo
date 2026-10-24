# R-1021-04 / R-1021-12 兼容批次交接

更新时间：2026-10-21 PDT（验证原件另标UTC）。本文是唯一集成人本轮可核对的源码集成与运行协调摘要，不是完整聊天导出。与 R-1021-13 集成交接并读；业务五档仍以集中台账、模块进度和操作细项为准。

## 任务与授权来源

| 字段 | 现行约定 |
| --- | --- |
| 关联需求 | R-1021-04 平台消息、R-1021-12 情绪创作首批四项；R-1021-13 仅承担集中整合，不新增需求编号 |
| 本批目标 | 在固定兼容基线上纳入消息后端修复，保留情绪、过程/剪辑、产品团队与原恢复语义，产出可追溯、可构建、待主台验收的兼容版本 |
| 唯一集成人 | 本聊天；用户直接回复“由本聊天负责整合” |
| 当前独立树 | `C:/Users/qianye/.codex/worktrees/emotion-message-integration/orafo` |
| 当前分支 | `codex/emotion-message-integration` |
| 开始基线 | `9920ad07df2f163285cb2296e461af13fbb2a32e`，已推送的 R12 兼容源码；包含父 `229a4aa30068a552803b2701491298074675be6f` 与 `f0ef10d1b41a3d9cdfa454ef432552464f3fb06e` |
| 原共享树 | `C:/Users/qianye/Documents/ChatGPT/orafo` 的原 HEAD308 / MERGE 现场保留；本批不操作其 Git、index 或他人源码 |
| 本批源码范围 | 消息 data/HTTP/OpenAPI 五个 Go 文件、098 与113 SQL、重新生成的 OpenAPI/双 TS/CLI 目录；集中记录由 root 串行更新 |
| 共享运行操作人 | R12“研究情绪叙事与创作模块设计”，任务 `01a15fee-a8d0-7cc0-9a47-00810eafb347`；R06已交接操作窗口，root不并发启停 |
| 未授权范围 | 新增收费调用、取消/结算/释放原 unknown、换 ID 重派、自动采用、放开首帧/成片/发布与其他业务门禁 |

本聊天可见的人类确认还包括命令级 Git 身份 `skymirrora <hrqqianye@163.com>`，只用于获准提交命令，不修改 Git 配置。正常提交推送仍按明确路径暂存，不收运行数据、证据、媒体、秘密、二进制或独立嵌套仓库。

R04原任务中人类要求“继续把消息功能剩下的问题处理完，后端修复也部署好，完整验证一遍”，并允许协调后继续部署。R12原任务中人类要求“把这版更新到主工作台，我要从正常入口体验。部署前跟另一个工具协调好，保留现有任务和数据，更新后把这四项完整验证一遍，做好进度记录。”这两项是各自任务已有部署授权；本批源码验证不等于已经执行部署或完成普通入口验收。

## 固定输入及基线核验

R04冻结目录为：

`C:/Users/qianye/Documents/Codex/2026-10-21/http-localhost-5173-messages-http-localhost/work/messages-complete/backend-compatible-source/backend`

其 `compatible-source-manifest.json` SHA-256为 `181a3ef7d6edc9a659650f9f2e12e95ef38821c8e2b2da478660ddc9ffbf602c`。只接五个消息 Go 文件与原098 SQL；不接 `cmd/api/main.go` 的默认迁移目录辅助修改，固定启动器已有显式迁移目录环境。

输入核验起初将冻结清单的原始 CRLF 散列与 Git 的 LF blob 比较，出现散列不同；随后发现冷229工作树也有混合换行，不能靠比较当前磁盘文件推断前像冲突。最终证明为：逐文件确认229与9920的旧 Git blob完全相同，再由相同 LF blob还原 CRLF，逐个命中冻结清单全部六个旧文件的原始 before SHA；六个纳入文件的 after 原始 SHA也全部匹配后才应用。该过程是精确前像验证，没有取消散列检查、放宽内容比较或修改冻结原件。

本机只读来源清单留在忽略的 `.local/message-integration/applied-inputs.json`。其中 before/after 是 R04冻结输入的散列；本批 data及其测试又加入下述两处修复，最终散列不能继续冒用冻结 after 值。

## 本批实际改动

1. **预约接上按生效时间转换。** 同工作室锁与事务内，使收件箱、未读、标记已读、管理列表及写入观察同一转换。未来的新消息不会在创建当下提前隐藏当前信；已接上的旧信不会因后信过期或归档自动复活。
2. **置顶按已知可见边界复核。** 当前及未来开始边界逐项计算，同对象未来接上共用一个时段位置，过期置顶不占当前名额；创建、发布、编辑及本批补充的归档均在事务内守住同时最多三条。
3. **可找回原创建身份。** 可选 `clientRequestId` 沿工作室、作者与请求编号保存规范化请求 hash；相同内容回原消息，内容不同返回 `idempotency_conflict`，不创建第二封。新增所有者 `GET /messages/{id}`，可按原 ID读取超出管理列表上限的旧记录，成员和其他工作室不能借此读取。
4. **编辑保留权威开始时刻。** 已开始的消息不能被文字编辑重新定时；分钟精度输入回环保留原权威时刻。未定开始的草稿可保留结束时间；草稿发布仍做完整校验。
5. **补齐两处归档缺口。** 下述113与归档后复核由本批集成审查发现、修复并以真实 PG回归；归档失败回滚消息与审计，没有只拒绝响应却留下写入。

五类消息的对象、改用、活动去处、工作室与作者权限、修订 CAS及正文变化清除旧已读等原合同保留。成员仍须本人点“知道了”；打开或停留不代表已读。本批没有修改模型目录、价目、定向发送或关页推送能力。

本分支没有接入 R04另一个活动目录的整页前端改动；本批 Web来自固定9920。运行发布若使用现行共享 Web与 R12七模块 overlay，应有单独冻结清单和整壳回执，不能将这个分支的构建当成共享混合壳全部通过。

## 迁移清单与两处 P2修复

| 文件 | 本批用途 | 校验及运行边界 |
| --- | --- | --- |
| `backend/migrations/098_platform_message_requests.sql` | 草稿结束时间约束、修复旧提前接上链接、增加创建请求映射表 | 保留 R04冻结原件，SHA-256 `d2f20c8243ee1f6ec8ddd55ed563d78ff3d7c156b1efe3eccceea8bd307ceef9`；不改已经执行过的文件及账本 |
| `backend/migrations/113_platform_message_archive_time.sql` | 前向允许无开始时间的草稿归档时保留原结束时间；已发布消息仍须合法有序区间 | SHA-256 `7109680280c2c551e1e50ea0a1de53bfbccf8a6bed03be15e1be31900dd085ab`；仅在本批专用 PG执行验证，未在主库执行 |

当前固定候选目录含94个 SQL文件，来自9920的92个加本批098、113；不混入其他任务尚未冻结的097/098/099或110–112。迁移应用须按**完整文件名与校验和**对照真实账本，不能用最大数字、同前缀存在或目录数量判定已经执行。共享目录的 `098_sandbox_web_reads.sql` 与消息098前缀碰撞，文件名和归属必须分别记录；不得为了排号改写已执行迁移。

P2一：原098仅允许 `draft` 保留“无 starts_at、有 ends_at”，直接归档后变为 `archived` 会违反约束。113前向允许 draft/archived这两种未定开始状态，保留原结束时间，不补造开始时间、不修改098。

P2二：已置顶 A/B/C，预约非置顶 A′接上 A，再预约未来置顶 D时，A′原定会腾出名额；若归档 A′，A可能继续置顶并使未来出现四条。归档 UPDATE后、审计前调用同事务的 `messagePinRoom`，超限则全事务回滚；用户先取消 D置顶后可合法归档 A′。

最终只读复核未发现新增 P1/P2。保留一项政策边界：若旧库原先已经存在超过三条的坏排期，全局复核也可能拒绝一封无关消息的归档；本修没有绕过该检查或自动清理旧数据。主台升级前仍须核真实排期，不能把专项干净库覆盖视作旧脏数据修复完成。

## 本批根验证

根在本树启动自己的 Docker PG容器 `orafo-message-union-pg-1792642907`，随机本机端口，独立库；复用已有 PG镜像，未连接主库。只在进程环境传数据库口令，日志脱敏。用 Go1.26.4正常默认 vet编译唯一命名测试程序，在各包正确工作目录执行；媒体相关回归固定 ffprobe8.1.2。测试结束已停止本批自有 PG，未操作共享 PG、Temporal或主服务。

本机原始日志与汇总在忽略的 `.local/message-integration/`。`backend-checks.json` 完成时刻为2026-10-22 04:25:35 UTC。

| 实际验证 | 结果 | 范围与局限 |
| --- | --- | --- |
| data定向回归 | 24顶层、12子例通过，0失败、0跳过 | 所有 `TestPlatformMessage*`，加 canonical情绪/分支/归档、CreationImport、ArchiveStorageQuota、ArchiveMediaPublisher；不等于全data包所有测试 |
| HTTP定向回归 | 13顶层、21子例通过，0失败、0跳过 | 消息、ArchiveHTTP、Emotion、未审归档、成功状态合同、路由 parity及确定性当前 OpenAPI；不等于主台整壳/真实账户验收 |
| harness原任务恢复回归 | 6顶层、11子例通过，0失败、0跳过 | DispatchOnce、CouncilDevelopment拒绝错误续接、CanvasAgent unknown保原操作、ContextCompaction先unknown/spool、AI关闭后晚到回执沿原任务结算 |
| `go build ./cmd/api` / `./cmd/worker` | 均通过 | 使用 `-buildvcs=false` 仅做本树编译检查；产物是本机检查用，不当最终带stamp发布包 |
| Go contracts / 双 TS / CLI目录再生及 catalog check | 已执行并校验通过 | 当前684注册操作/684文档操作、626路径、1822schemas；OpenAPI SHA-256 `07a74b606b2eda5adfd28feee5dfdd37c5852b6f99171040f74029dae06f0a20` |
| `node --test packages/cli/test/*.test.mjs` | 总170，166通过、4条件跳过、0失败 | 两条真实profile未opt-in、两条Windows符号链接/权限条件跳过；4跳过不记通过，不沿用9920或旧兼容包的29项专项回执 |
| 当前固定分支 Web类型/生产构建 | 全tsc exit0、Vite2497模块 exit0 | 与 R12活动共享壳 overlay 的构建和两个未挂载WIP import错误分开记录 |
| features build/check、数据留家与暂存差异检查 | build/check已过108模块/87需求/656细项/256关系；数据留家与cached检查按最终暂存回执核对 | 生成投影不手改，明确路径暂存，运行资料不入Git |

两条新增真实 PG测试：`TestPlatformMessageArchiveEndOnlyDraft` 覆盖 discount/campaign、归档保留原结束时间、原 ID回读及重复归档不增审计；`TestPlatformMessageArchiveScheduledReplacementPinBoundary` 覆盖未来超限归档拒绝、全消息/审计JSON未变、先取消D置顶后归档成功及到期实际收件箱四封/三置顶。

Web核验最初遇到本机命令定位问题：当前shell无 npm PATH，直接用 `web/node_modules` 下的 tsc又因依赖实际提升到根目录而 `MODULE_NOT_FOUND`；root已改用根 `node_modules/typescript/bin/tsc`。两次命令失败不是产品代码通过证据，也不据此修改业务源码；按正确路径执行后完整类型exit0、生产构建2497模块exit0。

R04原所有者使用同PG实例内独立验收库orafo_messages_candidate_20261021的8807回执仍是其原时点证据：35检查/174请求、9创建/9归档及实际预约接上。它不是本批根重跑，不是重启后8807仍活着，也不是主台普通入口已验。HTTP40批次原证据使用不存在 ID；105真实已读分块是PG用例，前端部分失败夹具另算，不把三者合成一条真实全链。

## 主工作台恢复与后续升级

当前首要事项是重启后的主工作台恢复。重启后首次检查时root独立核过操作系统 `LastBootUpTime = 2026-10-21 20:52:57.5 -07:00` 晚于原五个服务进程启动；原五 PID已不存在，5173/8790没有监听。后续stopped元数据发现R04候选API有55432连接，不能仅据端口断言主业务库活跃；R06随后以pg_stat_activity确认五连接属于同实例的独立验收库orafo_messages_candidate_20261021，主orafo无client backend。根fresh复查该PID已不存在，owner已停止并承诺不重起；新完整静默/备份检查另由R12执行。旧 supervisor状态文件缺 `stoppedAt`、旧 stop标记不存在，不能把陈旧记录补写成正常停机或据旧 PID控制新进程。

R06已把运行操作窗口交给 R12；root与只读协调者不并发启停。R12应先按**单独审阅的新维护合同**恢复原229兼容程序、原91迁移集与现行共享 Web/Council4，再处理本批新功能升级；原功能恢复不等待113、本批commit或供应商unknown最终结算。不得修改旧零unknown控制器/hash使它强行通过，也不得用新功能发布取代恢复旧服务。

原已批准试跑留下的一项 `unknown_outcome` 必须原样保护：报告 `3b34c930-a5dc-4cb2-b278-cc74d2ff8e77`，供应商529且无可查询 job/request ID；旧冻结时点4 Run中3成功/1 waiting_external、6 attempt中5成功/1 unknown，settled45/held32。旧03:33数据行与03:27 Temporal/spool证据不是同一瞬间，更不是重启后当前idle证据。R06另给04:19:33 UTC fresh boot只读回执，SHA-256 f9e5f80ffad7a93b141998120280ca56ceea1c7eda4cbd8fe782cb307a7ca34b（根独立核原件hash）；其精确原账本/Run/attempt/config4保持、报告元信息另列，原91迁移/096、45已结算另32held及Temporal history38/noPending均分别记录。它不代后续操作时点的维护保护检查。

新维护合同必须重新冻结实际数据库身份、精确保护行、Workflow/Execution/history、spool及全局可派发状态，证明不会新增派发；运行前后比较稳定语义投影。只允许逐字段列明服务元数据变化，不能忽略整份report/document/checkpoint。保留原正文、summary、配置、facts、discussion、turn、action与金额/attempt身份；已经停机状态须有独立保护备份适配器，不用伪造旧 `stoppedAt` 绕过原辅助程序。

新兼容候选源、API/worker、完整迁移目录与 Web overlay都需重新冻结到最终提交及散列。共享现行 Web含别的页面工作，不能直接替换成完整9920 Web导致页面回退。启动后用正常入口实看 R12四项与消息功能，分别记录API/worker实际路径和stamp、健康检查、真实账户范围、刷新回读、原unknown与费用保护行、失败/回滚边界；旧截图和隔离夹具不补成新主台验收。

R12真实只读备份已于2026-10-22 05:24:36.648 UTC完成：294表/402行，同一RR READ ONLY exported snapshot生成逐行清单、custom dump与完整schema，133媒体原件/92,523,027字节逐份复制核SHA、3个asset原件核对；custom dump为965,351字节，SHA-256 `2c50bbf680b1c11dcf2d6692a63cac7d3acd8129f7a98f8fcd8004d4cfb41f6e`（根独立核文件与complete receipt）。v2保护包只改重启后的StartedAt pin，独立审11项hash/29纯guard均过；首尾观测不当持续互斥，TOC可列不当恢复演练。真实备份操作由R12执行，本聊天仅只读文件复核。

原generic领域outbox有20条未发布，须精确冻结原行；固定229生产Go仅三个INSERT，没有generic outbox消费者。API和worker的DispatchLoop消费runtime_outbox，Production另表；不能统称全部outbox为0或擅改published_at。新恢复控制器仍待最终固定源码/负例和plan审阅，不能凭备份complete直接启动。

## 待接手清单与交付状态

1. root已核CLI与固定分支全类型/构建，继续补生成检查及集中账回执；若失败，保留原失败、定位范围后再验证，不改成“全绿”。
2. root明确路径暂存、审核数据留家与cached diff，使用已批准命令级身份正常提交、推送任务分支；记录实际SHA与远程回读。不要为把SHA写进自身提交另做纯回执推送。
3. root/只读协调者审阅 R12新维护合同固定路径与hash、负例与当前保护证据；R12单人执行原229恢复，留恢复回执。
4. 随后才将最终兼容提交交 R12重建发布包、核迁移账本、执行已授权升级与主台验收。新DDL未执行和主台未验部分保持明确，不将本批代码集成升级为普通入口“能走”。

本批交付身份以包含本文和源码的实际Git提交为准，远端回读之前不称已推送；不为补自身SHA另做纯回执提交。主台备份已核，服务恢复、兼容版本部署与普通UI验收尚无本批完成回执；由运行操作人分别留证。原共享308/MERGE现场、原任务与数据保持。
