# R-1021-16 缓存核心接线与主线整合

2026-10-22 America/Los_Angeles，沿原需求实施。用户本轮要求按设计真正接入，并先完成个人/Node存档主线整合、账号隔离、草稿保存、原任务恢复和完整验证。授权开发/整合/验证不扩大真实付费、自动采用或共享部署；本轮事实与原架构设计/原批测试分开。

## 工作树与分工

任务树`C:/Users/qianye/.codex/worktrees/conversation-history-wave1/orafo`，分支`codex/conversation-history-wave1`，基线7c84648e。已fetch主线2041f1a5并在本树普通merge --no-commit；不动共享主checkout或其他工作树。最终需要包含主线最新提交并验证后按原规范提交/推送，冲突/拒绝不强推。

根处理集中merge、OpenAPI/生成合同、文档、独立PG/HTTP/浏览器与提交。core_backend独占后端bootstrap/draft/历史兼容与专项，core_cache_contract独占新cache客户端/草稿/journal核心与专项，core_frontend独占session/Store/页面/两助手/原恢复客户端接入与专项。各自不提交、不启动共享服务；普通merge的原主线改动保留。

## 范围与环境

[实施说明](../design/2026-10-22-cache-architecture/implementation-core.md)。草稿首批是个人与节点/剧本的未发送输入，每thread一份；不冒称原权威文稿、情绪/消息等所有表单已跨端。全局通知、全文搜索、离线私有正文及删除/GC仍按后续分批。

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
