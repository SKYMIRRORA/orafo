# R-1023-04 会话防丢与素材同源实施交接

2026-10-23，Asia/Singapore。本聊天负责G1/G2实施、集成与验收；[系统整合方案](../design/2026-10-23-system-integration-review.md)为来源。原审计滞后树/UU已经R-1023-03整理，不套用为本轮现场。

## 用户原话与范围

> 按这个方案开始认真实施，先把会话防丢和素材同源做完整，接通真实流程并验证，再逐步推进后面的整合，不要只停在页面和文档上。

先交付真实持久化/分页/原任务恢复、草稿防丢，以及项目范围的真实素材上传/参考绑定/使用影响。原模型费用、候选采用、首帧、普通交付与共享部署门禁保持；本轮不调用付费模型或更新共享服务。

## 基线与唯一归属

- 工作树 `C:/Users/qianye/.codex/worktrees/conversation-assets-integration/orafo`；分支 `codex/conversation-assets-integration`，起点 `2041f1a5f3b4b7ee8b3d8c606bda5ed28b358214`，开始fetch/快进后与GitHub master一致。原目录当时tracked/index清洁，无UU。
- 复用远程`origin/codex/conversation-history-wave1`的个人/节点历史实现（`a0d626b9`、`c5272e63`），逐文件应用源码，不整分支带入旧集中台账。另参考`7c84648e`缓存架构，未把新增设计自动当可用能力。
- 后端代理独占会话harness、history专属OpenAPI、document_catalog私有表归属、迁移`114_personal_history.sql`/`115_node_conversations.sql`（原最大113，旧095/096有碰撞，不能覆盖）。
- 前端历史代理独占workbench历史窄改、节点/个人client和历史组件、小拍/剧本/节点草稿；素材代理独占page素材、media-library、mapping/Snapshot引用DTO和项目素材组件。root负责总OpenAPI/类型/CLI、公共集成、真实浏览器验收、集中账与Git。
- “整理智能体创作团队方案”聊天的用户已直接授权协调整合，已核原回复。另一聊天只读审阅本批，不写本工作树、不重复G1/G2；其创作团队设计和R06/R07编号由其自己的分支处理，本批不占用这两个号。共享入口、迁移、集中账和Git串行协调。

## 真实验证环境

全新PostgreSQL 17.11集群只绑定`127.0.0.1:55631`，本工作树`.local/integration-verification/pgdata`；会话测试库`orafo_integration`，浏览器API库`orafo_integration_api`。原数据库、服务与媒体未迁移或清理。API `127.0.0.1:8876`、Vite `127.0.0.1:5276`均为本任务独立实例；外部模型通道未配置，自动登录关闭，真实Cookie/CSRF登录。

二进制、日志、截图、测试原件留`.local/integration-verification`，不进Git。node_modules只复用原仓库依赖的本机junction，不提交该链接。服务启动/停止与实际冻结源码身份须在最终接续补记，不能把中间运行API当最终版本。

## 实施进展与验证

- 后端第一轮真实PG：`Test(PersonalHistory|NodeConversation)`共18顶层+2子例，20 PASS/0 FAIL/0 SKIP，38.375秒；覆盖143个人轮/137话题、113节点轮/话题、100k历史索引、并发/CAS/回滚、撤权、MaxConns1、旧长文、删节点读历史。补测旧entity.update短数组写回后43轮canonical与长回复仍在，原Run/outbox不增。此为中间阶段，后续poster兼容和最终源仍需复验。
- 图文编辑小拍旧专用planner也纳入防丢，继续原无工具/原费用/本地提案合同；服务端严校原scope和固定编译内容，不借存档开放任意目标。
- 素材源码校准：原分片上传合同会创建未选中的上传Take，保留其原身份；原审计“上传不强制生成Take”应理解为不伪造模型产物、不派模型、不自动采用，不删除真实已有上传合同。参考用途沿原fixed/confirmed reference.bind/delete，已采用关系分开。
- 前端草稿恢复、侧栏真实素材、浏览器整链与最终检查进行中。未验项目不写通过，未完成前不升普通可用档。

## 验收与交付收尾

必须完成真实登录/持久化/分页/刷新/原请求恢复、长文与旧客户端保护、草稿scope隔离及冲突保留、实际上传→绑定→画布可选→刷新→usage-impact→引用删除拒绝。上传与引用单独可结束，不要求生成或采用。

最终记录前后端检查、数据库零跳过结果、实际浏览器步骤/失败修复、未覆盖边界与服务清理。按路径暂存，data-home检查，提交并推送任务分支；与另一集成人核对master时点后正常集成，不强推或吞并他人改动。源码已冻结并通过下述验证；Git以文末实际回执为准。

## 最终接入与用户流程

G1归原Runtime/创作对话模块。提交的用户原话、原Run/结果和私有thread保存在PostgreSQL；个人、画布、剧本与图文小拍消费同一服务端历史合同。列表/轮次用固定快照游标，超40/100及长文可完整回读。旧版可见短数组不再是完整存档，未迁移原文在原entity.update CAS内受保护，普通正文仍可更新；无tag原生script也能按来源版本导入。删除节点历史使用原标题/类型的独立只读视图，撤权不返回正文，不混当前节点图片或提案。

未发稿单独留在本人/工作室/工程/分支/目标/话题/设备的本机记录。首发UUID发布前同步保稿；发送捕获scope/writer/revision/manifest token，受理只消费该修订，后写同文和空白修改都保留。最低原请求ID不能落盘时阻POST；个人紧凑/完整面板共用controller准备锁，准备前冻结线程。原引用manifest变化时保原文字、显式提示核对，不把编号当已恢复附件。该核对比较当前已读production快照，不承诺所有文字入口每次重新获取全部服务端附件。

G2归原素材与Production模块。侧栏选项目→真实分片上传/校验→原Asset和未选中上传Take→fixed/confirmed项目参考→画布同源读取；usage-impact仍用原完整使用影响查询。新稳定source槽防重复，显式绑定优先于legacy投影；解除通过原reference/board命令CAS并回读，不删原件、不改采用。丢响应只GET完整原命令，即使后来修改或解除仍能确认原结果；缺完整原请求的旧命令保持legacy_unverifiable。

图片实际派发按每卡同一份参考计划报价、确认、发送，包含配方自有图、关联已采用图片和适用全局参考；数量5–9沿原数量确认拆只读报价行，单Run仍一张。确认后引用/版本变化拒绝继续，不默换或裁成3张；不用参考遇原镜头硬关联会明确拒绝。原件SHA、实体/Take、fixed binding或legacy board版本随原Run冻结，在准入和首次attempt事务核对；已派发unknown保原attempt查回执。专用referenceInputs/asset_use_records仍沿原合同，本批不替代其授权。

## 最终验证回执

本机证据根目录为本任务工作树的 `.local/integration-verification`，全部忽略、不入Git。以下均为真实执行结果，不把单元夹具当浏览器或商业质量。

| 层次 | 最终结果与证据 |
| --- | --- |
| 后端原链与对抗 | 47顶层+20子例，共67个最后结果PASS，0未解决FAIL、0 SKIP。原始 `backend-conversation-assets-complete.jsonl`、`backend-final-projection-native-unknown.jsonl`、`backend-reference-receipts-final.jsonl`保留中间fixture失败和修后回执；总汇按同名最后结果去重，不删除旧失败。另原Personal/Canvas/KeepTextDraft邻近124项已过 |
| 前端最终统一复验 | 26文件885 PASS，0 FAIL/0 pending，`frontend-final.json`；涵盖全历史、草稿、账号缓存、准备锁、固定来源计划、报价、原命令、原图片journal及相邻模块 |
| 真实浏览器/API | 编译后的实际页面、真实Cookie/CSRF与专属PostgreSQL，6 PASS、0 SKIP/0 flaky，14.0秒，原报告已另存`browser-initial-test-results.json`，截图在`browser-results/`。没有mock持久化、模型供应商或工具结果 |
| 编译与合同 | 全Web类型通过，Vite2515模块构建通过；API与worker均编译，未启动worker。OpenAPI/TS/CLI重建并检查694操作/635路径/1842schema；CLI166 PASS、4既有平台条件SKIP，0 FAIL |
| 项目账 | features build/check为111模块、95需求、737细项、298关系；旧43未关联/27待五档/14细项待核不改造成完成率。data-home与暂存检查在实际提交前再核 |

六条浏览器流程为：上传PNG→原字节/SHA→固定参考→画布→刷新→解除并保留Asset/Take→usage-impact；浏览器原ID存储配额失败阻POST且保稿；110轮服务端历史逐页读和刷新零Run；61条含长回复旧数组经短写后正文更新且完整导入；删B后原话题只读不带当前节点动作；首发真实thread创建后、messages尚未发送即打开新页/刷新，恢复原UUID草稿和待核对身份，零自动发送。第一条还实测解除来源后旧文字草稿恢复并显示来源变化，未核对时发送禁用。

原始失败分别归因并保留：最初PNG fixture校验失败、visual seed为design却被测试误当script、展开面板重复等“打开”按钮、Windows Move-Item未替换旧exe、测试命令cwd/嵌套依赖、PG53200并发DDL容量。修后使用真实PNG编码、显式script命令、等待launcher状态、严格等待/拷贝/SHA核二进制、正确web工作目录及原嵌套依赖junction、串行PG；不把这些失败误报产品通过。原生script资格已独立补测，不为错误design fixture放宽来源。

`verification-summary.json`汇总上述报告SHA、后端逐例最后状态、编译二进制/页面哈希及114个变更源码哈希，供独立只读复核；browser JSON附件含本任务project/thread/Asset/Take/SHA身份，不含登录凭据。最终浏览器使用的API SHA256为`3e5192594040a2972d65cbfbf9636ff71396510deaa1a96ecb97fcbaed664736`。

## 仍保留的边界与下一批

- 本批是源码和专属隔离环境验收，普通共享API/worker/页面未升级。部署需按原备份、在途Run与账本保护规范单独执行，不能直接重启共享服务。
- 没有真实收费模型调用、付费制作或自动采用；文字质量、商业图像质量、普通首帧和交付不据此通过。物理Asset删除没有普通API；500MB续传唯一素材未新验。
- 草稿本机保留并明确未跨设备同步；附件原件、阅读位置锚点、跨设备草稿、全量正文检索、固定完成轮分支及会话归档/删除/导出仍待相应实现。旧缺失内容不补造，原费用批准不复制。
- G3a文字返工回套与G3b道具引用各接原权威、各自验收，不互当前置；其后领域方法等按原工作卡接续。本批未将这些后续模块记为完成。
- OpenWolf默认max_files=500重扫会裁索引，临时全扫会纳入.local；本任务已精确恢复自行生成的anatomy/config输出，保留基线索引，不提交运行数据索引。新路径以本交接与rg定位，未手改整张anatomy。

## 合并最新主分支后的最终复验

首批业务冻结`0701582cd97e7e6c3988e0501ea514bf1e4925de`已正常推送GitHub任务分支。其后正常合入`origin/master`的`9c098f4933faba53cfd4f3639c810f07addbdea3`，保留R-1023-05固定包/真实Chi路由复查、R-1023-08工具目录、R-1023-09开发者中心；不覆盖并行创作团队设计或原目录活动改动。公共台账/日志按双方内容合并，投影重新生成，未重写历史。

合并页同时保留开发者hash/传输台门禁、G1私有历史与草稿、G2项目素材及账号scope；新增核对个人中心和设置两处退出都先保存真实待同步工程，保存失败不退出，跨入口同步锁不重复保存。后端真实PG复验发现旧`TouchSession`将时间参数推断为interval，已在SET与比较两处显式`::timestamptz`，未过期/不足29天规则不改，实际跨pool重启、剩余两天续满和过期不复活通过。该修正未部署共享服务，失败原日志`backend-merged-pre-touch-session.jsonl`保留。

| 最终集成层次 | 实际回执 |
| --- | --- |
| 追加真实PG/API专项 | 33顶层+125子例，共158 PASS、0 FAIL、0 SKIP，`backend-merged-final.jsonl`；覆盖认证/开发者权限、30天会话、私有历史、参考准入/首次派发/unknown。前述67项和邻近124项为先前冻结结果，分版本保留，不相加冒充一轮全量 |
| 前端统一复验 | 31文件930 PASS、0 FAIL、0 pending，`frontend-page-merge.json`；含开发者导航、账号scope、原双入口退出和本批历史/来源合同。全Web类型通过 |
| 最终程序真实浏览器 | 最终API二进制与2522模块Web编译产物重跑前述六流程，6 PASS、0 SKIP/0 flaky，17.3秒；`browser-test-results.json`及`browser-merged-results/`。API SHA256=`73d0dfddc229c8a244a8e4bdc0c4d85f2709fd2b307e5c80dc2c02a61cccd7f5`，worker仅编译未启动 |
| 合同/CLI | 用合并后的真实Chi路由遍历器生成并检查694操作/635路径/1842schema，两份TS类型完全同源；CLI169 PASS、4既有条件SKIP、0 FAIL，`cli-merged-final.log`。OpenAPI SHA256=`2b032e8d27b16287895c4270ed86fabd3065bd89cd9464c11d0e91746b8cc694` |
| 集中账/独立审阅 | features build/check为112模块/98需求/742细项/298关系，旧41未关联/27模块与14细项待核保留。只读审阅发现README、对象表和D-PROD-147仍写旧设计/20段上限，已按服务端权威校准并再生，不升后续搜索/分支/跨设备档位 |

`.local/integration-verification/verification-merged-summary.json`固定上述报告SHA、154项合并源码SHA及API/worker/页面身份；初版`verification-summary.json`继续指向070冻结证据。Windows终止后曾遇exe暂时占用，未继续启动旧程序，确认旧进程/端口已退出后重新复制并核对SHA才做最终浏览器验证。本机服务按原PID、绝对路径与命令行核身份后清理，数据和证据保留，`service-cleanup.json`记录结果；没有启动worker、调用收费模型或启停共享服务。

最终按路径暂存、data-home和差异检查后普通提交推送。最终合并提交及远端回读由Git记录与本轮交付回执定位；原目录不自动reset或清理，接手从GitHub正常拉取后按本交接部署规范继续。

本地完整业务集成提交为`20a37322`（父070/9c）。推送前master另增`cda707738455d4814a611b3e2cb671ae0e113071`，仅R09部署授权/管理通道阻断记录及生成投影；继续普通合并并完整保双方日志/台账，再生检查。与20a相比业务源码无变化，最终程序和测试证据继续对应同一源码，不因纯文档变更重复派发或扩大验收。实际清理回执确认API27140、preview32640、PostgreSQL56392退出，8876/5276/55631无监听；数据未删，共享服务未动。
