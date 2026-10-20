# 参考视频拆解：持久本地执行切片

## 本片交付

基于 sealed1115，迁移065。真实 Store/Asset源预览与权限核对 → 固定准入 → 原Production/outbox/local Activity/Run → 原PNG及分析JSON持久化 → GET原回执/结果/逐帧证据 → 原pause/resume/cancel控制。所有实际内容只出自本地FFmpeg，不调用模型或ASR，不登记未闭合builtin。后续继续实际Shot采用：原asset.import/entity.create命令事务与lineage，不能将本片PNG链当完整方法交付。

## 请求与结果

POST /projects/{project}/reference-video-methods/source-preview：strict branch/entity/revision/take/revision以及显式preview预算，从真实行取得完整SourcePin，再用实际FFprobe逐帧PTS给出原范围、profile与音轨数。此读取需当前登录、项目读取权限与CSRF；本地处理消耗真实有界CPU，输出不包含存储路径。

POST .../analyses：{schemaVersion:1,operationId,request:ReferenceVideoAnalysisRequestV1,expectedProfileDigest,maxDurationSeconds}。请求scope由会话与路径复核，运行范围完整固定。分析wallSeconds必须<=90；原Production Activity两分钟限制不变，额外时间留给持久化/再核。deadline包含排队与暂停，不能暗中延长。provider预算为0；旧统一Budget必要字段只作本地兼容存储，不产生模型许可。

GET .../analyses/{id}/admission?branchId：原actor/scope下 accepted/rejected/not_found。canonicalRequest为Go原始字符串，hash绑定该准确UTF8；accepted只说明准入，不说明分析成功。SQL/临时依赖错误503不能当not_found；not_found仅当前可见快照无记录。同ID显式重试仍走数据库锁和全scope比对。历史accepted不因来源变化改写；真正权限撤销不泄露原文。降级为reader但保留项目读取权可查原回执。

GET .../analyses/{id}?branchId：完整原准入+原Production状态、原Run身份、已持久化analysis及结果hash，另外分列currentUseState。source_changed不篡改原结果；原Source读取权限/当前同项目授权必须仍存在。GET .../analyses/{id}/frames/{index}?branchId：验证同scope、结果manifest与真实PNG SHA/size，私有no-store，只有完整持久结果才可读，无内部文件名或路径。

POST .../analyses/{id}/controls：strict原messageId/branchId/expectedPlanRevision/expectedTaskRevision/kind=pause|resume|cancel。调用原acceptProductionInputTx，保留同ID原canonical/receipt。未知先GET .../controls/{messageId}；GET无写入。泛化correct/takeover/return/accept不得改冻结分析。人工边界重取在后续revision入口仍沿原local Run，不将用户确认冒充画面QC。

## 事务与恢复

准入锁production:<operationId> → project/member/source → 原Run，canonical TEXT与accepted/rejected记录和Production/outbox同一事务。只对完整且语义稳定的source/profile/request拒绝持久化；SQL/权限凭据/工具暂不可用不封永久rejected。跨scope同ID不可重绑，generic Production不得占用已durable拒绝ID。新表补原runtime-only测试fixture，真实领域测试使用完整Store.Migrate。

运行前、运行期间与settle都复核固定源、当前身份、父/子control、task/generation/Run、零外部Attempt/预算。不出现第二调度器或私有后台goroutine coordinator；仅Activity里的取消监视，跟随context结束。原Run不走provider派发，不写runtime_attempts。

计算结果先写私有原操作spool，含PNG原字节与完整hash，原Run+request/profile绑定，原子rename与读取验证。Activity失答或worker恢复复用该原spool，不能把重算结果冒充旧回执；若断在spool之前，本地确定性计算可按同一个Run重算，无外部请求。settle在原Production与Run锁中原子写分析JSON、受预算保护的PNG bytea、production_artifacts与终态。PNG为分析证据，尚不是用户采用的Shot或画布对象。scope/source/control变化在settle阻断，将已有spool保留作原任务受阻证据，不能公开成成功。已提交的同代次结果完整回读，绝不被迟到Activity覆盖。

原结果GET须当前项目读取权限，并重新核对原Asset可读。源内容修订只显示当前用途失效；删除原对象/素材或撤回读取权则不向响应放入原帧和源文。控制回执只查原actor；真正账号切换不能读取另一actor的原canonical。

## 限额与证据

继承100MiB源、30e9三遍像素、最大32段、JSON+PNG总64MiB、CPU<=120秒。每操作持久总量不超过相同64MiB；同ID只写一次。未有项目级长期配额制度不能声称提供全局库存配额，本片沿现有项目写权限及每操作预算。PG中存本片专用证据，无公有bucket、URL输入或明文目录。

真实PG/HTTP通过原setup/project/asset.import创建source，验证并发仅一parent/child/outbox、丢POST答后GET原字节、同ID语义冲突、跨账号/分支/失权、Asset篡改、源revision改变、generic绕过、临时故障不永久拒绝；实际Temporal按原Production注册，验证worker恢复/原spool/取消与零providerAttempt。所有日志、失败与实际PNG保留，后续OpenAPI/DTS从实际合同生成。
