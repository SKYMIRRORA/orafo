# 沙箱执行与产物提交协议

2026-10-18 · 协议正文仍是拟议。固定媒体检查后来已接通，范围以 [架构文首](00-architecture.md) 和 [模块设计方案](../模块设计方案.md) 的「素材检查」为准。通用代码执行、浏览器和持续在线电脑仍按本文未实施。引用 [05 执行事务协议](../2026-10-18-ai-native-platform/05-execution-protocol.md) 的 Effect 身份、发送承诺和领域应用边界；本文不另造一套网络幂等保证。

## 1. 信任边界

控制层、最小 launcher、凭据 broker、可信产物导入器与验证器属于 TCB。模型、Skill、子 Agent、网页、工具输出、沙箱中的脚本与生成文件均不可信。若 launcher/隔离运行时本身被攻破，本协议的宿主隔离保证不成立；需要独立运维和补丁管理。

沙箱不能访问控制层数据库和平台 API。输入通过服务端解析 objectRef 和权限后复制为只读文件；输出留在本次私有区。只有 broker 可经当前授权调用生成服务。主机控制连接与 guest 的文件/网络连接分开，guest 不能用 metadata 地址或挂载 socket 获取控制身份。

攻击面至少覆盖路径穿越/符号链接、解压炸弹、恶意媒体解析、无限日志、fork/内存/磁盘耗尽、DNS 重绑定/内网探测、浏览器下载与 WebSocket、伪造回执、迟到结果、过期租约、污染验证器、快照中的凭据与跨用户缓存。

## 2. 最小记录与约束

字段示意是迁移设计，不是已经存在的表名或 API。

| 记录 | 最少字段与数据库约束 |
| --- | --- |
| sandbox_sessions | id、owner_user_id、workspace_id、project_id/branch_id 可空、task_id/generation 或独立 run_id、profile_digest、policy_digest、created_at、expires_at；归属不可改 |
| sandbox_incarnations | id、session_id、host_id/boot_id、runtime_instance_id、lease_epoch、state、capabilities_digest、input_manifest_hash；UNIQUE(session_id,lease_epoch) |
| sandbox_leases | session_id 主键、epoch、incarnation_id、holder_id、lease_until、revoked_at；续期 CAS 同一 holder/epoch，过期不能自行复活 |
| sandbox_operations | operation_id 主键、待实现的通用 effect_id 唯一、session/incarnation/epoch、request_hash、command_digest、dispatch/observation refs；UNIQUE(incarnation_id)，同 ID 不同 hash 拒绝 |
| sandbox_artifacts | id、operation_id、output_slot、immutable_object_ref、sha256、size、type、verification_ref、visibility；UNIQUE(operation_id,output_slot) |
| sandbox_snapshots | id、session_id、source_incarnation、manifest_hash、profile/policy/schema digests、quiescence_ref、compatibility、retention_until；引用完整后才可发布 |

这些记录属于现有 Run 的执行资源，不直接写其 succeeded。一个 Run 可有多步和多个会话；一个会话不能跨任务、主体或项目分支复用。长期项目文件由独立 manifest 版本保存，不能靠延长运行实例寿命保证持久。

Input/Output/SnapshotManifest 还须携带 sourcePins、sourceGenerations 和 contains 派生边；不可变内容 hash 不替代来源当前可用性。具体来源围栏继承 05/06 的拟议协议。未实现这些围栏前不能开放跨撤销来源的持久快照恢复。

资源账本覆盖 CPU-seconds、memory、pids、writable bytes、output bytes、wall time 和 egress bytes；父子原子划拨，未知消耗不释放。生成数量和供应商费用沿已有准入另计，不能把沙箱配额说成积分或扣费实现。

首版一个 incarnation 只执行一个有界 Exec operation，子进程均属于它；session 后续步骤以已冻结工作材料启动新 incarnation。状态查询/日志读取由 guest 外执行服务提供，不创建第二个 guest exec。由此可终止该实例全部 writer 并冻结输出，不会误杀同实例另一个任务。冷启动成本由真实基准记录，后续若要多 exec 复用环境，必须另行设计 operation 专属卷和进程/冻结隔离，不能取消此唯一约束直接复用。

## 3. Provision 与恢复租约

1. 编译 profile、输入 manifest、资源和网络需求；做权限及对象完整性检查，无外部效果。
2. 短事务按既有锁偏序分配资源，创建 session/incarnation、operation、outbox。session/lease 作为 L4 执行资源，位于 Run/Step/Effect 之后，不能持它们再倒取项目或配额锁；更改配额的事务先取 L0。
3. 受信 launcher 以稳定 provisioning identity 创建唯一实例，重复请求只返回同一实例。实例持 `owner/session/incarnation/profile` 标签；只允许精确匹配身份的回收，不按模糊进程名清理。
4. 返回由执行服务签名的配置测量记录，核对镜像 digest、runsc、非 root、mount/net/limits。测量记录只证明服务所报告配置，不是硬件远程证明；镜像上线还须真实越界挑战测试。
5. 控制层提交 ready 并颁发短期 lease/token。无人确认的 provisioning 实例由同身份 reconciliation 接管或回收，不创建第二实例补位。

L4 的固定后缀为 Run → Step → Effect/application → session → incarnation → lease → sandbox operation → import → artifact → snapshot，各表同级按规范化 ID 排序。续租、stop、seal、导入和 GC 先声明完整锁集，只取需要的子序列；发现新增父依赖则退出重取，不能拿 lease 后补 incarnation。需要 L0 资源回收或 L3 来源检查时必须从完整前缀开始。只追加旧回执的 T3 不回头取 session/来源锁，后续发布事务再按完整顺序处理。

lease epoch 只负责控制层 fencing。租约超时不能证明旧进程已死，也不能收回已经读出的字节。控制层使旧 token 在 broker 失效、拒收旧实例的项目提交，并关闭旧路由；隔离服务无法核实旧实例已停时标为 lost/quarantined。若需新 incarnation，只能在权限独立、资源有预留且旧网络/提交已 fence 的条件下创建；外部效果仍按原 operation 查询，不能重发。

ready/active → quiescing → stopped 是有停止证明的本地路径；连接中断进入 lost，不能伪装成 stopped。destroyed 要求资源移除证明和清理回执。过期/取消与产物可用性分别记录。

## 4. ExecSpec 与工具边界

```json
{
  "schemaVersion": "sandbox-exec/1",
  "operationId": "由服务端绑定现有Effect身份",
  "profileRef": "media-inspect@sha256:<fixed-digest>",
  "inputManifestRef": "object:<immutable-manifest>",
  "programRef": "object:<code-digest>",
  "entrypoint": "/opt/orafo/inspect",
  "argv": ["--manifest", "/input/manifest.json", "--out", "/output"],
  "cwd": "/work",
  "env": {"LANG": "C.UTF-8"},
  "networkPolicyRef": "deny-all/1",
  "limits": {"cpuMillis": 2000, "memoryBytes": 1073741824, "pids": 64,
    "scratchBytes": 2147483648, "outputBytes": 134217728, "wallSeconds": 120},
  "outputs": [{"slot": "contact-sheet", "path": "contact-sheet.png", "mediaType": "image/png"}],
  "checkerRef": "trusted-contact-sheet/1"
}
```

示例参数是首个试点的配置候选，需实测调优，不是服务性能承诺。programRef 对应入库、摘要固定的脚本；entrypoint 由 profile 允许列表解析，模型不能指定宿主 binary 或本地路径。argv 保持数组，不拼宿主 shell 字符串；需要 shell 语义的程序也只能在已隔离 guest 内运行。env 使用封闭键表，绝不继承宿主环境。

模型可见的稳定入口建议为 sandbox.inspect、sandbox.run、sandbox.files、sandbox.result。名称不等于权限；control layer 根据已登记能力推导输入读集、输出槽和允许的网络能力。provision/destroy/lease 由内部编排控制，不暴露给模型自选主机或镜像。

有外部效果的调用必须拆为平台 broker operation，不能藏在脚本 curl 中。首版 network=deny-all，没有包管理器在线安装。镜像构建与依赖更新走单独受控构建阶段，运行时不因 import error 临时放开外网。

## 5. 发送、回执、重试和取消

所有 Exec 都要先持久化冻结请求和 Effect；按 05 拟议协议实现的 SendCommit 成功后才发给执行服务，当前源码尚无这套通用发送承诺。操作 journal 由 guest 之外的受信执行服务保存，重复 exec(operationId,sameHash) 返回原状态，不能再次启动；不同 hash 返回冲突。服务重启仍需保留唯一记录和终态 tombstone；清理期限晚于控制层恢复期限。

| 崩溃位置 | 恢复动作 | 禁止事项 |
| --- | --- | --- |
| effect prepared，尚未 SendCommit | 重查 fence，仍合法才可发送 | 先执行后补记录 |
| SendCommit 提交回执未知 | 原 ID 查询 grant 与执行服务 journal | 看到 grant 就由新进程再次发送 |
| exec 已收到但 HTTP 回执丢失 | 查询原 operation；结果按原身份回收 | 同 script/参数创建新 operation 偷重跑 |
| journal 无法读取或丢失 | unknown，隔离旧实例并保留证据 | 把 NotFound 当作确定没执行 |
| 输出完整但 DB 未引用 | 校验原输出摘要后幂等导入 | 重新跑脚本代替导入恢复 |
| 已登记候选但父 Run 未收集 | 读 command/artifact 原回执并补收集 | 再登记一张候选或重发生成 |

只有无外部网络、只改本次 scratch、旧实例已获得终止证明且输出已隔离的确定性任务，可以按显式 replacement 策略创建新 operation 重算；新旧关联、次数和资源要原子记录。不能将这一优化扩展到生成、连接器或浏览器写操作。

停止先在 Run 写 barrier/controlSeq，阻断新 SendCommit 与新领域应用，然后向执行服务发幂等 stop。stop 超时显示 stopping/unknown；进程树退出、资源统计及运行时实例终止核对后才写 stopped。已外发的请求可能继续，继续保存回执但设 quarantined，不自动采用或导出。用户已提交的领域修改不能在取消时倒回。

## 6. 输出导入与领域应用

1. 结束 exec 后停止该实例的新写入，终止全部 writer/descendant，卸下输出卷并取得不可变快照或只读副本。仅 chmod 目录不构成冻结；已有 fd 仍可能写。
2. 受信导入器在 guest 外读取冻结视图。拒绝绝对路径、父目录、symlink/hardlink、设备、FIFO、socket、重复规范化名称与超出数量/总大小的树；用锚定 dirfd 与 no-follow 语义防遍历竞态。跨平台文件名、Unicode 和大小写冲突均按固定规则拒绝，不偷偷改名。
3. 复制到内容寻址临时对象，计算 hash/size，完成持久化与原子发布。raw 输出不因脚本自报 hash 而可信；未经冻结的树不得验完再读。
4. 在另一个低权限、无网络的验证进程解析媒体，检查实际格式、尺寸、时长、帧覆盖、音轨和输出 schema。检查器/基准输入从只读可信镜像加载，沙箱不能修改；解析器本身也需资源和隔离限制。
5. 对已发布 object digest 写 VerificationReceipt，包含 checker 版本、实际输入摘要、结果、测量和证据。模型视觉审查与确定性验证分开，不能拿 LLM 自评替代解码或保护集合检查。
6. 领域桥接重新校验当前 Run epoch/controlSeq、task generation、plan/read/write fences、权限和目标 revisions。验证通过的结果以稳定 outputSlot 幂等登记候选；旧代次或取消结果只保存隔离引用。采用仍走现有显式命令，不由沙箱自行 `take.select`。

文件持久化和 DB 提交不原子。顺序固定为发布不可变文件 → DB 引用 → 原任务收集；无引用对象由带保留期限的 GC 回收。DB 引用了缺失对象则 result_lost，不把它当成未执行。导入失败保留诊断与原 output 身份，不能为“补文件”重新调用模型。

这里“发布文件”只指私有暂存对象持久化，不代表用户/模型可读。输出物化、快照发布和候选登记必须在有完整来源锁前缀的短事务内重查 sourceGeneration、撤销与 read view，并同事务登记 contains/清单可见性；不能验完来源再异步补派生边。若复制后来源先被删除或撤销，事务拒绝发布 payload；只保留政策允许的描述符、计量和事件。来源撤销按 contains 使派生清单及访问失效，并通过删除或加密密钥回收处理保留字节；必要审计保留须独立授权且不可通过恢复路径回读。文件冻结只解决写入竞态，不解决来源撤销竞态。

同一 outputSlot 首次绑定 immutable digest 后不能替换成另一个内容。修复产物应创建新的受准入操作/槽并保留来源链。领域事务按 G1 保护集在提交前比较其它对象，提交后再跑审计用于发现实现错误，不能只靠提交后发现再回滚用户的新编辑。

## 7. 工作目录快照与分支

首版仅支持文件快照，明确不恢复正在运行的进程、内存、TCP、浏览器登录或工具发送许可。快照前停止 writer，收集文件清单和对象摘要，再原子发布 SnapshotManifest；失败时保留上一完整版本。manifest 保存 profile/policy/tool/checker/schema digests 与输入 read view。

恢复创建新 incarnation、lease epoch 和随机身份，重新执行权限、撤销、兼容性及预算检查。旧 operation 先对账，不能因目录恢复成功把 unknown 改成未发送。只允许恢复无 secret 的工作材料；token、cookies、连接器凭据和临时下载地址不得写入快照。依赖清单可持久化，不能把整个运行实例不加筛选地打包。

恢复与 materialize 同样重查 source pins/generations 并原子登记新的 contains；旧快照摘要正确也不能复活已失效来源。来源在旧实例已执行期间撤销，不能撤回已读字节，但可阻断后续 broker 调用、payload 发布和恢复读取，并隔离在途结果。

这条限制由 profile 和导出通道落实，不能依赖扫描器证明目录“没有 secret”。首版 guest 不接收任何凭据；后续带登录态、浏览器 cookies 或 secret 的 profile 禁止通用快照/克隆，只允许经服务端允许列表和来源分类导出明确工作文件。扫描与脱敏只是额外防护，无法保证识别脚本任意编码后的秘密。

分支以不可变 manifest 为起点，各有私有 overlay 和输出命名空间。合并对象是 typed patch，需基线 revisions 和保护集；不能 copy 整个目录覆盖项目。两个 Agent 同改一个字段产生冲突，交主控制器解决，不能按最后完成者获胜。

## 8. 后续网络与浏览器 profile 的准入条件

默认无网络之外，后续仅走强制出口代理或 broker；guest 无直连/自选 DNS/host network。解析和连接同时检查目标，拒绝私网、loopback、link-local、metadata、IPv6 等价地址及重定向绕过；域名允许列表不等于完整数据防泄漏，获准域也可能接收恶意上传，必须再约束请求类型、数据范围和用量。

代理不应只有客户端可绕过的 HTTP_PROXY 环境变量。TLS 透传仅能控制连接目标，无法证明 body 或方法合规；需要语义限制的服务应经专用 API broker。普通公开浏览器浏览也可能发生服务端效果，GET/页面“看起来只读”不构成可安全重放证明。

浏览器独立 profile，禁任意 CDP 外露、宿主文件、下载执行、扩展安装；导出文件走同一冻结导入。登录态与 cookies 置于专用账号边界，默认不跨 Agent/分支/快照共享；给网页内容附来源，不让其修改控制层政策。凭据填充与外部写操作需动作级授权，浏览器文字不能批准自己。

## 9. 资源、保留和运维失败

资源 enforce 在 guest 之外，覆盖所有子进程及文件/日志。日志以 bounded stream 输出，持续压制后的 droppedBytes 可观测；stderr 不能因出现 token 就永久原样归档，使用白名单字段和脱敏。配额耗尽终止当前操作并保留已完整产物，不能假称成功。

清理器只处理本服务 owner+session+incarnation 的对象，先核对 DB 租约和保留引用。GC 以 manifest/operation/ticket 引用为根，未知结果、未完成导入和审计保留期内内容不可删除；回收和查询并发由 tombstone/引用 fence 控制。磁盘紧张先拒新任务，不删除仍被使用的原件。

执行服务不可达时控制层仍能显示原任务、发停止意图、查询已持久化文件；不能回退到本机执行。镜像撤销后禁止新 exec，原结果是否可读与是否允许再次执行分别判断。运行时升级先过相同挑战/兼容性测试，不原地改变正在运行的 profile digest。

## 10. 协议的可证伪边界

配套有限模型只枚举部分状态，检查单次发送、当前代次提交、停止 barrier、冻结输出、独立验证与当前 lease。它不包含真实操作系统、网络、数据库、验证器实现、权限系统和活性证明。模型通过只能说明抽象规则未在有限状态内找到反例，真实实现仍必须按验收文档注入故障。
