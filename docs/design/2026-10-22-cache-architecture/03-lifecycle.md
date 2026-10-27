# 生命周期、清理与运行维护

R-1021-16，2026-10-22。本文数值是初始设计建议，尚未落地、压测或获逐项产品确认。

## 1. 浏览器与服务器存储边界

| 层 | 首期方案 | 禁止误用 |
| --- | --- | --- |
| L1进程内 | 当前scope的查询/实体读投影和请求去重，按逻辑序列化字节估算，建议16MiB | 不把估算当真实JS堆上限，不跨身份沿用Map |
| IndexedDB读库 | 后续按allowlist持久化可重建副本，建议50MiB预算与80%预警；默认先在线校权再显示 | 不宣称浏览器承诺耐久，不存token或自动缓存所有响应 |
| Draft库 | 用户输入与基线/冲突副本，独立protected store；请求持久存储只能提升保留概率 | 不做LRU逐出、不静默截断、不当服务器已保存 |
| Journal库 | 最小原身份/必要原body与receipt，写后验证；当前原模块journal先适配，不盲搬 | 不受普通缓存清理/60条历史限制；不成为自动重放队列 |
| local/sessionStorage | 仅小型scope指针、显示偏好及过渡期原模块票据 | 不把JSON工程/正文当长期新权威，不用无namespace键恢复作者 |
| HTTP/CDN/SW | 静态构建资源可长期immutable；私有API分类控制；首期不新增SW | 不用CacheFirst缓存私有响应，不把CDN当权限源 |
| 服务端派生层 | PG索引/查询快照、来源依赖、通知与水位；有测量再选热点缓存 | 不重复造Project/Run/账本状态，不把临时搜索快照当永久历史 |
| 素材磁盘/远端 | 原素材服务维护原件、副本和临时分片 | 唯一原件、活跃工作区和未核对上传不能当缓存删 |

预算按整个设备origin的压力保守处理；usage/quota只是估算，不是实际可用空间保证。QuotaExceeded、驱逐或private模式限制都走显式降级。先释放可重建读项/已释放Blob，再尝试保存受保护稿/票据；仍失败则显示未耐久状态并阻止依赖恢复身份的新不可逆提交。服务端历史数量不能为本机预算截断。“protected store”表示应用不可LRU淘汰及按身份隔离，不提供同一浏览器/磁盘使用者的加密保密，退出后本机明文不能被承诺物理不可读；需要可信密钥管理的加密另作实施前评审，不能把前端混淆或localStorage中存密钥当安全擦除。

## 2. HTTP策略与本地副本

主线素材当前`private,max-age=3600`，浏览器可能在fresh期不发请求；这是需要整改的具体风险推断。以下为目标策略，须逐handler/304/Range实测，不能只修改统一fetch。

| 响应类别 | 目标策略 | 应用内持久化 |
| --- | --- | --- |
| session/权限、Run指令/输入、memory、quote/余额准入与未知写回执 | `private,no-store`，不进SW/CDN | 正文deny；仅原恢复协议必要的最小journal另按保护政策保存，不作为HTTP读缓存 |
| 经allowlist允许持久的版本化阅读页 | `private,no-cache`，有ETag仍先鉴权再304 | online_gated；核authority/dataEpoch/当前权限/版本后才显示，默认不离线读 |
| 私有媒体/缩略图/Range | 首期`private,no-cache`；高敏感可no-store，撤回按来源规则 | 显式策略与访问期限，Blob引用计数/卸载及时释放；不可仅按SHA跨账号共享入口 |
| 公开帮助与公开脱敏目录 | 内容版本+有限TTL/到期再验证；撤回内容有清楚残余窗口 | 可离线公开静态内容，不能混入私有反馈/草稿 |
| 内容hash构建JS/CSS/font | `public,max-age=31536000,immutable`，主HTML重新验证 | 与用户身份独立，旧构建兼容期仍受协议门禁 |

HTTP no-store不等于安全擦除旧响应或已下载文件；304也必须有当前权限。需要立即可撤回的服务端内容应每次走有权代理，不发不可撤销长效URL。曾允许的fresh缓存无法靠新header瞬间删掉旧副本，迁移需版本化资源URL、注销后DOM/Blob清理并说明既有残余窗口。

应用持久化allowlist是独立显式政策，不手工把标deny/no-store的私有正文塞IndexedDB绕过策略。未来“此设备离线阅读”需单独授权包/缓存协议、到期和明示撤权残余风险；高敏感资料不允许离线。首期该开关保持关闭，不承诺断网后仍即时收到远端撤权。

## 3. 清理对话框与删除区别

“本设备缓存”展示可统计读副本与预览大小、未同步稿数、待核对操作数、版本/估算时间。默认勾选只读副本/缩略图，显示“已保存服务器记录不受影响”。草稿、原操作票据和服务器空间另分入口，不以一个clearAll扫全origin数据。

| 操作 | 先检查 | 实际动作/回执 |
| --- | --- | --- |
| 清阅读/预览缓存 | 当前scope、Blob使用与可重建标记 | 停回填代次、删指定读副本/索引、回收不再使用Blob；返回实际项数/字节或未知 |
| 丢弃未发送稿 | 脏稿、服务器修订、来源权限、用户明确选择 | 按draftId/版本丢弃；未知保存先核对，不把另端稿一并删 |
| 管理未决记录 | 原typed identity、原服务状态、可导出的最小恢复清单 | 原模块核终态后才压缩/清终态显示副本；未决默认保留，不删原业务收据 |
| 退出/移除此设备数据 | 未同步稿/未决清单，原权限可否导出，跨页锁 | 先封屏隔离，允许明确处理本机数据；服务端仍须能按原身份/活动scope拒重复，不因丢本机票据放行第二任务 |
| 清服务器历史/删除对话 | 原作者、revision、分支/附件/派生影响、明确确认 | 原删除闸门与epoch、可核清理状态，不取消Run、不删作品/账本 |
| 释放工作室空间 | 原件引用、上传reserved、导出/分享/unknown operation | 原领域专用操作；不由本设备缓存按钮释放 |

清理与在途回填共用scope/cache generation；清理先递增generation，旧await即使成功也不能把刚删副本填回来。清理失败按scope/类别给结果，不称已释放全部字节。浏览器设置中的“清站点数据”无法被产品阻止，应提前解释未同步稿和只在本机的journal风险，不声称任何浏览器清理都绝不丢本机数据。

## 4. 升级、损坏与旧键迁移

IndexedDB使用双阶段schema迁移：旧库只读检查→新store校验/复制→完整标记→切换；versionchange要求旧页关闭读写连接，blocked时提示关闭其他页，不强删旧库。不能降级读取新schema后猜字段。软件回滚只能读兼容范围，不让旧客户端写回旧作品聊天数组复活新日志。

可重建副本校验失败直接隔离重取；草稿损坏保原字节/元信息供当前作者恢复，不在日志打印正文；journal损坏锁原scope新不可逆操作并进入人工核对，不能随机造ID。新数据库尚不可写时可读内存降级，明确本机未保存，不把write error吞成成功。

旧key按逐类迁移表处理：

| 旧来源 | 目标处理 |
| --- | --- |
| 无作者的`orafo:chat:*`、全局text-task预览 | 不自动认作当前作者；隐藏私有正文，凭服务器原身份/真实来源核对，用户明确保存旧记录时标作者未知/partial |
| 按project的视图/seen/dismissed偏好 | 可丢弃或按当前作者明确接收；不拿它们证明原操作已读/已采用 |
| 现有带scope的Run/image/anchor/message/ZIP票据 | 原字段/ID/digest逐字保留，先双读/校验，成功后才切；unknown不得先删旧键 |
| 当前情绪内存稿、聊天组件state | 当前scope明确stash并保原baseline；不能宣称能恢复以前已经关闭而没存的内容 |
| 服务端旧作品消息数组 | 用原Node显式真实来源导入；新日志独立，旧40/4000字已丢内容不能还原 |

数据库迁移按实际runner的完整basename排序和checksum检查；不同文件同095/096前缀不自动冲突。审计新库与升级库真实顺序、已应用集合和依赖，不改写已应用脚本、不凭最大数字头断言能力已部署。原运行数据库未知就标未知，不为架构设计运行迁移。

## 5. 删除、撤权、归档与备份

归档只是收纳，不停原任务归集；删除在同一来源闸门锁下提高epoch、标墓碑并登记派生清理，所有晚到正文/摘要/检索/导出同锁核epoch。原操作仍按原业务终结/计费，不能因聊天副本删除重派。来源映射缺口明确标unknown，不能把“列表没看见”当全量擦除。

摘要/搜索/预览/过程版本/分享/导出登记source→derived映射。删除提交后服务端读取与新授权先受限，异步清理有watermark、失败/重试与最小无正文审计；索引端有单调墓碑拒旧upsert。清对话和遗忘记忆各走原流程；已采用作品、必要账本/幂等事实按明示留存范围保留，不以保留作品为由继续公开全段聊天。

灾备恢复先隔离。最新删除/权限水位必须来自不随旧备份回滚的当前权威日志或在线对账，并证明连续；只有旧PG备份内另一张表不够。对齐后推进dataEpoch、失效设备scope和派生索引，核来源/权限后才开放。控制面日志缺洞、签发authority不可信或无法取得最新墓碑时保持restricted；不根据“库里找不到”认为原请求未受理或不存在后续删除。

跨电脑运行数据与媒体需要原授权备份/恢复，不通过Git缓存同步。Git只交付源码/规格/必要交接，.env、运行库、媒体、截图、缓存与测试产物不进提交。

## 6. 多页、时间和观测

跨标签BroadcastChannel/storage事件只传最小scope/ref/版本失效通知，不传正文或凭据；收到后按当前权威核对，不把同origin消息当授权。Web Locks用于浏览器内竞争优化，缺失时IDB事务/本地generation加server CAS兜底；都不替代服务端唯一约束/事务。多设备只靠服务端草稿/水位，不能用BroadcastChannel或Git承诺同步。

后台页暂停轮询，focus先核scope和过期状态。时间驱动资源记录nextTransitionAt，按服务器时间安排重新校验，设备时间跳动不延长quote或权限。可以合并同scope相同只读请求、限制预取当前页/相邻页，原GET有reconcile语义时按adapter明确策略处理，不能统一以HTTP缓存吞掉核对。

| 指标 | 用途/报警条件建议 |
| --- | --- |
| hit/miss/revalidate/evict和逻辑字节 | 验性能与容量，不把命中率当正确性；区分L1、IDB、HTTP、原素材副本 |
| stale/restricted publish计数 | 非当前scope发布必须0；epoch回退必须0，发现立即隔离adapter |
| draft dirty/conflict/save-failed | 保护用户输入；按匿名计数/等待时长报警，不上报正文 |
| journal uncertain/corrupt/oldest-age | 原操作长期未核对提醒；不能为告警自动取消或重派 |
| feed lag/gap/reset/outbox backlog | 失效覆盖/延迟与重验频率，不能把日志掉线当权限仍有效 |
| search indexedThrough/knownGaps | 全文覆盖与来源清理水位；未全量不给全量结论 |
| duplicate dispatch/hold/adopt | 恢复场景必须0新增；按原Run/operation权限下审计 |

诊断只记录不可逆标识摘要、adapter/code/版本/计数，默认不含正文、文件名、私有查询词或签名URL。人工诊断导出前可预览范围。缓存出错时故障开关按adapter关闭持久副本或聚合，仍允许原服务安全读取；不回退到无namespace旧键或旧执行逻辑。

## 7. 一手技术依据与设计取舍

- [RFC 9111 §5.2](https://www.rfc-editor.org/rfc/rfc9111.html#name-cache-control)：private允许私有缓存，no-store也不是可靠擦除或全部隐私保障。因此本方案另有身份封屏/清理和304鉴权。
- [MDN存储配额与驱逐](https://developer.mozilla.org/en-US/docs/Web/API/Storage_API/Storage_quotas_and_eviction_criteria)：配额/保留因浏览器而异，写入可能QuotaExceeded。预算和持久请求不能被描述为耐久保证。
- [MDN IndexedDB](https://developer.mozilla.org/en-US/docs/Web/API/IndexedDB_API/Using_IndexedDB)：事务、版本升级和多连接需要处理，故定义blocked/versionchange降级，而非清库重建全部用户数据。
- [MDN Web Locks](https://developer.mozilla.org/en-US/docs/Web/API/Web_Locks_API)、[Broadcast Channel](https://developer.mozilla.org/en-US/docs/Web/API/Broadcast_Channel_API)：用于同origin协调/消息，不提供服务器权限或跨设备同步保证。
- [PostgreSQL显式锁](https://www.postgresql.org/docs/current/explicit-locking.html)、[全文搜索](https://www.postgresql.org/docs/current/textsearch-intro.html)：原子闸门、锁顺序与索引有官方机制；本方案的feed/中文检索选择仍须实测，不把文档当本工程已接线。

上述公开一手资料于本轮实际打开；只用于技术约束，具体架构选择是本项目设计判断。原DeepSeek/Codex研究保留旧日期/公开合同边界，本轮没有重做登录态竞品验收。
