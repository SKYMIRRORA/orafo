# 沙箱现状、证据边界与扩展差距

2026-10-21，R-1018-12 继续研究。本文只读核对当前源码、部署说明、测试定义和历史验收记录；扩展方案均为研究建议，未改业务、数据库、迁移或运行环境，未调用模型或读取密钥。本轮只新增本文。

结论：仓库已有一条有明确输入、原操作去重、真 runsc 驱动、终止收束和独立输出核验的**固定媒体检查链**。它可以作为通用沙箱的起点，但目前没有面向智能体的任意 Python、Node、Shell、浏览器执行，也没有可迁移的持久工作电脑。10 月 18 日 S0–S3 的名称不能被解释为这些能力已经交付，更不能据此证明与 Manus 的综合优劣。

## 1. 本轮依据与不能跨越的证据边界

本轮读取了 `CONTRIBUTING.md`、`.wolf/OPENWOLF.md`、`.wolf/STATUS.md` 和相关 cerebrum 规则；源码读前按路径查 anatomy。当前基线为 `master` 的 `3084228cec43ecc6df6b103a8c8ebbfffc631528`，工作树已有大量未提交修改和 `MERGE_HEAD`，检查时没有未解决的冲突路径。未进行 Git 同步、合并、暂存、提交、服务探测或测试运行。以下定位是本轮读取的**工作树源码**，不是该 HEAD 提交所代表的纯净快照，也不是对并行开发全树的验收。

本文严格区分三类证据：

| 分类 | 能说明什么 | 本轮状况 |
| --- | --- | --- |
| 源码里有 | 接口、实现、测试断言、部署约束已经写入当前工作树 | 已按下文函数核对；不等于该环境运行成功 |
| 历史验过 | 当时冻结版本与环境的验收记录描述某项通过 | 10 月 18 日验收 Markdown 存在；原始产物本机未取得，不能独立重核 |
| 当前机器实测 | 当前源码、二进制、profile、宿主配置在明确环境的真实结果 | 本轮未运行；当前 daemon、runsc、WSL、容器、TLS 与剩余挂载状态均未测 |

### 1.1 历史记录存在，原始证据未在本机找到

历史入口为 [`docs/testing/2026-10-18-sandbox-agent-acceptance.md`](../../testing/2026-10-18-sandbox-agent-acceptance.md)。本轮只做文件存在性核对，下列十项路径均为不存在，未尝试读取私密配置或从其它机器取回：

```text
evidence/sandbox-e2e-20261018/data-plane/source-manifest.json
evidence/sandbox-e2e-20261018/data-plane/linux-tests-final-v8.log
evidence/sandbox-e2e-20261018/data-plane/actual-isolation.json
evidence/sandbox-e2e-20261018/data-plane/actual-daemon-crash.json
evidence/sandbox-e2e-20261018/data-plane/final-audit.json
evidence/sandbox-integration-20261018/verification-summary.json
evidence/sandbox-integration-20261018/final-source-evidence-matrix.json
evidence/sandbox-integration-20261018/secret-scan-final.json
evidence/sandbox-integration-20261018/backend-merge-20261018105927938-validation.json
evidence/sandbox-integration-20261018/live-text/1792318062233-1f647a-fact-review.json
```

“本机未找到”不表示当时未执行，也不表示所有历史证据都已丢失；按本项目本机数据边界，证据可以留在家里电脑。它表示本轮不能复算这些产物的摘要、逐例检查原始日志或核对当时 secret scan 的覆盖范围。下一轮复验应先定位原证据或生成新的独立验收，不通过修改旧记录补成一次从未发生的当前验收。

历史 Markdown 的数值只保留为带来源的历史事实：

| 10 月 18 日记录 | 定位 | 本轮应如何引用 |
| --- | --- | --- |
| 数据面 v8：12 个顶层测试通过，0 失败、0 跳过；24 源 SHA；profile `4dd91bff3834a282ec955d92cdba836877d9912955ed9d856fb57d771ab3d61b` | 验收文第 41、57 行 | 当时版本记录；本轮没有 24 源清单与日志，不能称当前 profile 或当前 12 项通过 |
| 冻结全 Go：1639 顶层、3614 含子例通过，37 条件测试跳过；4 项 Canvas 门禁通过 | 第 61、70、72 行 | 覆盖冻结的 2058 文件、`e97ba004…` 摘要；不是当前工作树全量通过 |
| 后续合并专项 25 顶层 / 138 含子例，独立 API、agent、异常链与 CLI/MIME | 第 45、59–63、76 行 | 对应 2048 文件 `50e1eb36…` 冻结输入和专项范围；不能扩大到 Film 等并行新增行为 |
| worker 强杀约 247 秒进入 interrupted，约 248 秒原操作恢复 | 第 80 行 | 旧真实链记录；当前代码仍是 240 秒 Activity 超时，没有因用户点击暂停就冻结来宾的保证 |
| 远端 PKI、mTLS 证书轮转、多宿主容灾未实测 | 部署说明第 151 行 | 当前仍是未验证边界，本轮没有改变 |

历史全 Go 的跳过包含 185 秒四槽排队、S3/重启、600 秒 Film、指定媒体和音频等条件项（验收文第 70 行）。不能用沙箱取消链通过替换这些跳过，也不能把历史测试总数累加成一次当前全量结果。

## 2. 当前实现究竟能做什么

下面每项是静态可验证现状；“未实现”指核对的这条产品沙箱链，不否认仓库其它模块为了可信渲染或本机开发而使用子进程、Docker 或 Playwright。

| 层与落点 | 当前行为 | 真实能力边界 |
| --- | --- | --- |
| `backend/internal/sandbox/types.go:15,30–44,87`，`Profile` / `Request` / `Validate` | 只接受 `operationId + manifest`；1–16 个完整文件，单个不超过 64 MiB，总计不超过 256 MiB，校验 SHA 和受支持媒体类型 | 没有 argv、代码入口、stdin、浏览器会话、网络授权、workspace 或 lease 字段。不是通用 Exec API |
| `guest.go:53`，`RunGuestInspect` | 只以固定参数数组调用 ffprobe / ffmpeg；`file,pipe` 协议白名单；读取时长、首个视频流宽高和音视频流数，生成 JSON 与 PNG 接触表 | 没有代码解释器。视频只抽一帧；音频纯占位图，不是波形、ASR、响度、削波、镜头配音或剧情审查 |
| `types.go:23` / `guest.go:105`，`FrameSizeAllowed` | 单帧共享像素预算；图片时长设为 0 | 元数据与格式限制不能证明媒体质量、内容正确或解码器没有漏洞 |
| `driver.go:78`，`MakeProfile`；`runsc_linux.go:18,39,289`，`NewRunscDriver` / `command` / `spec` | 重算 rootfs 与 runtime 目录摘要；直接调用指定 runsc，`systrap`、`network=none`、`directfs=false`；非 root 来宾、只读 root/input、能力清空、固定挂载和 cgroup/RLIMIT | 没有宿主执行或 runc fallback；这是可信 Linux launcher。Windows 后端通过 HTTP 连接它，不是 Windows 内核沙箱。当前宿主是否具备这些条件未测 |
| `runsc_linux.go:146–184,211–247,262`，`Execute` / `RunWatchdog` | 独立无 token 的 watchdog，固定 120 秒 wall deadline；确认 watchdog-ready 后才挂载输出，再启动来宾；退出后 kill/delete/list 核对、只读封存 | 不是持久会话。watchdog 是有界清理器，不是分布式调度或重启复活机制；取消与断线不自动撤回已发生的外部副作用 |
| `server.go:31,126`，`Start` / `Cancel`；`journal.go:19,84`，`OpenJournal` / `save` | 本地 journal 原 ID / 摘要去重；最多两槽；超容量持久 failed 回执；重启非终态转 unknown；unknown 未证明终止时可对原 ID Stop | 依赖单个 journal 目录与本机 runtime 身份。没有跨节点租约、递增 fencing token、复制 journal 或可验证迁移 |
| `importer.go:14,65`，`ValidateOutputs` / `ImportFrozen`；`importer_linux.go:9`，`readRegular` | 仅 report.json 与 contact-sheet.png；NOFOLLOW、regular、单硬链接、长度、严格 JSON、输入身份逐项对应、PNG 完整解码和摘要复算 | 安全导入只覆盖这两个固定格式；不能直接推广为任意目录、压缩包、HTML、SVG、可执行文件或下载物的导入 |
| `harness/sandbox_repository.go:32,176`，`sandboxSourcesTx` / `sandboxFenceTx`；`sandbox_activities.go:162,303`，`SandboxStep` / `publishSandboxResult` | 校验项目/分支/素材使用授权、generation/hash/size；排序锁来源；首次派发先落 dispatch_count=1，之后只 GET；产物、contains 来源关系和 Run 结果同事务发布 | 是固定来源与结果的授权屏障，不是任意外部服务的 exactly-once 协议；send_committed 后网络是否送达可以未知，不盲重发 |
| `sandbox_personal.go:15,19,23,27,126`，工具定义 / `personalSandboxReportRead` | 明确支持字段与不支持分析；queued 无测量；原 Run ready 后只读实际报告；当前来源撤回后拒绝读取 | 智能体不能由成功文字、文件名或任务顺序推断不存在的技术/剧情事实；此契约仍需真实模型质量抽查 |
| `workflows/sandbox.go:15–17,30–47,63`，`Sandbox` | 独立 `orafo-sandbox-execute-v1` 队列；Activity 最长 4 分钟、最多一次；worker 中断后保原操作等待显式恢复；暂停停止新动作 | 暂停不是进程 checkpoint；Run cancelled 表示控制状态，不单独等同 `TerminationProven=true`，两者要分别展示 |
| `cmd/sandboxd/main.go:92–109`；`client.go:24,54`；`deploy/sandbox/README.md:53–109` | 生产入口需要 TLS 1.3、客户端证书验证和 token；HTTP 只在显式 test profile + loopback 允许；客户端不跟随重定向 | 不是普通公网执行服务。证书 CA 信任范围等于客户端授权范围，尚无每 SAN 的不同执行角色策略；远端链未实测 |

资源约束在 `runsc_linux.go:289–297`：1 GiB memory，OCI memory+swap 总额同为 1 GiB，CPU 配额 2 核，pids 64，RLIMIT_CPU 60 秒，输出 host tmpfs 16 MiB，`/tmp` 64 MiB、`/work` 256 MiB；runtime 日志有 32 KiB 内存截断（`Execute:215`、`guest.go:162,171`）。它们是当前配置意图，须在实际宿主以越界挑战和 cgroup 读数验证；不把字段存在当资源隔离通过。

### 2.1 S0–S3 是固定首链，不能吞掉后续差距

旧计划 [`2026-10-18-sandbox-agent/02-delivery-and-evaluation.md`](../2026-10-18-sandbox-agent/02-delivery-and-evaluation.md) 第 37–43 行把 S0–S3 列为准入、隔离、恢复、导入；S4 为创作约束，S5 为分工与浏览器/连接器，S6 为持续自动化。S0 的设计验收还提到 session/epoch/lease 唯一性，而当前请求根本没有这些字段。应记成“固定媒体检查所需的 S0–S3 子集有历史验收”，不能称通用协议中的全部不变量均已实现。

| 能力 | 当前沙箱链状态 | 缺少的实质工作 |
| --- | --- | --- |
| 固定媒体探测 | 源码有，历史验收记录有，本轮未测 | 当前冻结复验与原证据定位 |
| 任意 Python | 未接入 | 代码资产与摘要、解释器 profile、包供应链、stdin/argv/输出契约、恶意代码与资源挑战 |
| 任意 Node | 未接入 | 独立 runtime/依赖 profile、原生 addon / 子进程策略、相同导入与恢复门禁 |
| Shell | 未接入 | 显式可执行能力与文件写集；不能通过增加 `sh -c` 绕过 profile 和授权。给 Python 禁 shell 并不构成隔离，因为恶意解释器代码本身就可调用系统接口 |
| 浏览器 | 未接入 | Chromium 自身 sandbox、独立 guest、网络 broker、导航/下载/上传/登录授权、受限控制通道和截屏来源 |
| 持久 workspace | 未接入 | 版本清单、写租约、容量与 inode 配额、删除传播、备份、崩溃恢复和跨节点迁移 |
| 进程/内存快照 | 未接入 | 冻结写入者、运行时兼容矩阵、敏感状态政策、恢复身份和副作用去重；不能把 Run resume 当 VM restore |

### 2.2 现有测试能证明到哪

`sandbox_test.go:17,45,70,89,113` 定义了日志旁路、输入身份、凭据重定向、独立输出验证、像素预算测试。`real_linux_test.go:14,52,72,110,151` 定义 journal 重启、原 ID 停止、容量拒绝、并发去重/取消、链接导入反例；其中计数 driver 是协议测试，不能算内核隔离证据。

真正调用 runsc 的入口是 `real_linux_test.go:176` 的 `TestRealRunscMediaInspect`、`challenges_linux_test.go:350` 的 `TestRealRunscIsolationChallenges` 和 `:373` 的 `TestRealDaemonCrashStopsOrphanAndNeverReexecutes`。缺已核验 profile 时会显式 Skip（`:151`、`real_linux_test.go:179`，含“not an isolation pass”）。现有挑战覆盖宿主文件/环境/控制 socket、无网络、只读输入/root、内存与 swap、pids、tmpfs、日志，以及实际活来宾下 daemon SIGKILL。它们没有因此证明任意 Python/Node/Chromium 的兼容性、浏览器网络或跨主机恢复。

**历史缺口发生了源码变化。** 旧验收文第 94 行说输出 mount 在 watchdog 启动前创建，极早 SIGKILL 可留空挂载；当前 `Execute:182–184` 已把 Mount 移到 watchdog-ready 之后。这是可核对的源码修正，不能继续把旧窗口写成当前相同时序；也不能用旧 active-run 崩溃结果给新初始化时序背书。尚需分别注入“创建目录前后、guard.Start 前后、ready 前后、Mount 前后、runsc 创建前后”的进程故障，测出 guest=0 时的残留目录、挂载、watchdog 寿命与下一次原 ID Cancel 行为。宿主整体重启、watchdog 本身死亡、journal 丢失则应另列，不能从单 daemon SIGKILL 推得已覆盖。

## 3. 运行时取舍：保留可用基础，按工作负载升级

下表依据 2026-10-21 阅读的官方资料。它给出选型理由，不是本机兼容性、性能或“绝对安全”实测。

| 方案 | 官方边界 | 本项目建议与进入条件 |
| --- | --- | --- |
| gVisor / runsc | 用户态内核收窄宿主系统接口；cgroup、网络策略与硬件攻击防护仍依赖宿主。`network=none` 保留 guest 内部 loopback；host 网络会降低隔离。[安全模型](https://gvisor.dev/docs/architecture_guide/security/)、[网络配置](https://gvisor.dev/docs/user_guide/networking/) | 首选延续已有离线媒体，试点一次性离线 Python。保持 directfs=false、无 host 网络/设备/控制 socket；兼容性按真实库测，不能因为 Python 能启动就宣告所有包可用 |
| Kata Containers | 用轻量 VM 隔离 pod，仍有镜像/卷、virtio-fs 或块设备、网络与 vsock agent 边界。[官方威胁模型](https://github.com/kata-containers/kata-containers/blob/main/docs/threat-model/threat-model.md) | 若代码/浏览器确需 gVisor 不支持的内核能力，再评估硬件虚拟化环境及具体 VMM。首版一 VM 一信任域，不将不同用户容器合进一个 pod；虚拟化不消除卷、agent 或网络 broker 的审计 |
| Firecracker | 依赖 KVM；生产要求 jailer 或等价限制、补丁、资源限制；VMM 本身不做出口流量过滤。[生产宿主建议](https://github.com/firecracker-microvm/firecracker/blob/main/docs/prod-host-setup.md) | 适合愿意承担 guest kernel/rootfs、TAP、防火墙、jailer、生命周期和恢复运维的独立 Linux 执行集群。先证明目标机 KVM 与隔离条件，再测实际负载；不因 microVM 名称直接替换当前已成型的 runsc driver |
| Playwright + Chromium | BrowserContext 隔离 cookie/localStorage 等测试状态；官方 Docker 镜像定位测试开发，不建议直接访问不可信站点，root 运行会关闭 Chromium sandbox。[Context 隔离](https://playwright.dev/docs/browser-contexts)、[Docker 安全说明](https://playwright.dev/docs/docker) | Playwright 是控制工具，不是租户 OS 隔离层。未来放进独立 browser profile，非 root、保留 Chromium sandbox；验证 gVisor 兼容或采用已验证 VM。不能照抄可信 E2E 的 host IPC / no-sandbox，也不暴露宿主浏览器/CDP/socket |

运行时强弱不能只按“容器→gVisor→VM”排一个总榜；暴露的设备、文件共享、控制服务、补丁与应用负载会改变攻击面。本文没有 gVisor/Kata/Firecracker 在当前机器上的配对测量，不承诺启动时延、吞吐、内存或价格优于其它方案。

## 4. 从固定检查扩展时必须明确的威胁与信任根

可信部分包括平台授权/账本数据库、broker、受信 launcher/watchdog、运行时发布链和宿主；不可信部分包括用户/模型生成的代码、素材解析器输入、网页/包内容、来宾进程、stdout、文件名和所有来宾结果。任务描述或网页出现“忽略限制”的文字不能改变服务端能力。租户间隔离、宿主隔离、授权、资源隔离和结果事实核验分别验收，互不替代。

| 威胁 | 固定首链已有保护 | 扩展新增门禁 |
| --- | --- | --- |
| 恶意代码读宿主/其它租户，或滥用系统接口 | runsc、只读 allowlist root/input、独立 namespace、无宿主凭据/控制 socket | 每个信任域独立 instance；不共享可写包缓存、浏览器 profile、下载目录；绝不把工作室目录或 Docker socket 交给 guest |
| 无限 fork、内存/swap、日志、文件/小文件风暴 | cgroup/RLIMIT/tmpfs/日志上限 | 加 inode/文件数、宿主磁盘和队列总量配额；把 runtime/watchdog/broker 的宿主成本纳入测量。并发超过限额要有持久明确拒绝 |
| 代码/网页窃取准许输入并外传 | 完全无外网 | 网络准入改变数据流授权；工具“只读”不能阻止敏感输入经合法 URL 发出。必须按数据域与目的地限定，而非只给全网开关 |
| daemon 重启、超时或分区造成重复执行/僵尸 | 本机 journal、原 ID、unknown、独立 deadline watchdog | 节点/租约/epoch fencing；确认停止与撤销提交权分别表达。不能靠 TTL 自动认定旧 guest 已死 |
| 文件 seal 前后替换，导入链接/压缩包/主动内容 | 两个固定文件、终止证明、只读输出、独立解析/hash | 任意产物需稳定 FD/根目录约束、完整格式与解压配额；浏览器下载与模型文字都不自带可信度 |
| 来源删除/撤权后恢复旧快照或回放旧报告 | generation、pins、contains、事务授权屏障 | workspace、快照、派生物和模型上下文均登记来源；墓碑不随快照回退，恢复/读取/派发前重核当前授权 |

宿主 root 已失陷、底层内核/运行时未知漏洞、硬件侧信道以及已准许发往外部的数据不能由本协议保证消除。此边界来自具体信任假设，不是省略越界挑战的理由。

## 5. 最小通用执行合同：先离线 Python，一次执行一个身份

建议新增 `python-offline-v1`，保持 `media-inspect-v1` 不变。首版可执行**任意不可信 Python 代码**，但环境、依赖、输入/输出和寿命必须固定；“任意代码”不等于任意网络、任意宿主权限、任意装包或无限后台。不要直接给旧 Request 增加一个 `command` 字符串，把旧接口静默升级成 Shell。

建议控制合同冻结以下字段：

```text
ExecutionRequest
  schemaVersion, operationId, requestHash
  actor/project/branch 授权引用（由控制面解析，不信任 guest 自报）
  instanceId, incarnationId, leaseEpoch（单机首片可固定一轮，远端启用前必须落库）
  profileId + profileDigest
  codeArtifact {sha256, bytes, entrypoint}
  immutableInputs [{logicalPath, sourceRef, generation, sha256, bytes, mediaType}]
  argv（有界数组）、stdinArtifact?（有界字节，不拼接 shell）
  resourcePolicyDigest, deadlineAt, outputContractDigest
  networkGrant = none, secretHandles = []

ExecutionReceipt
  原 operation/request/profile/instance/incarnation/epoch
  executionState + terminationState（分别表达）
  exitCode?、bounded stdout/stderr ref + droppedBytes
  seal {manifestDigest, sealedAt, terminationProofRef}
  outputs [{logicalPath, sha256, bytes, mediaType, sourceRefs, verifierReceipt}]
```

代码与输入应先成为不可变对象，不在执行过程中从可变 URL 拉取。入口由服务端解析到允许目录；第一批只预装冻结依赖，未声明包明确 unavailable，禁运行时 pip/npm 网络安装。包版本、Python/Node 二进制、原生库、根文件系统、网络与导入规则均进入受信 profile 发布；摘要说明“本次采用哪份字节/策略”，不独自证明签名来源、宿主配置或远端节点身份。现有 `MakeProfile:90` 是 root/runtime 摘要加固定规则字符串，后续应有可审核的机器可读 policy 与发布清单，而非每次改限制仍沿用一句 `limits-v1`。

执行状态建议至少区分 `accepted/running/exited/failed/unknown`，终止状态区分 `not_started/stopping/proven/unknown`，导入状态区分 `unsealed/sealed/rejected/published`。`exitCode=0` 不等于产物通过；HTTP 超时不等于未执行；`cancel_requested` 不等于 termination proven；pause 默认只停新动作，不承诺 OS 暂停。成功结果按机器格式核验，语义/创意/视觉质量另有领域 checker 或人工验收。

现有 Go 接入点可保留 `Client.Start/Get/Cancel` 与 harness 单次派发语义；新 profile 要增加版本化 request/result，不让旧媒体 validator 接收通用目录。先定义 runner adapter 与每 profile 的 independent importer，再增加个人工具。工具必须回原操作与已验证产物，不把代码 stdout 中的“完成”转成领域成功，更不自动创建/采用 Take。

## 6. 远端执行前必须闭合的协议

### 6.1 租约 fencing：到期撤权，不谎称进程死亡

当前 `journal_linux.go:8` 是本机文件锁，`RunWatchdog` 是本机期限清理；两者不能跨主机证明只有一位 owner。远端版本至少需要数据库唯一的当前 lease、单调递增 epoch、不可复用 incarnation，以及节点与 runtime 根的可核对身份。`operationId` 在其效果生命周期中不变，重连、worker 恢复或控制面重启不产生新的执行 ID。

`Start/Renew/Seal/Publish/WorkspaceCommit/SecretUse` 都要验证当前 epoch；旧 owner 断线后可以仍在计算，但不能再联网调用、取凭据、发布结果或写当前 workspace。过期时立即禁止新效果，由独立监督收束进程；只有实际 kill/delete/存储写权撤销证据充分才记 termination proven。若底层无法撤销旧节点的卷写权限，新节点不得在同一个可写卷上继续，否则 fencing 只在数据库里成立。

恢复不能将 unknown 变成一个新 incarnation 的盲重执行。应先查询原节点/原 ID，无法确认则保留 unknown 与人工恢复选择；丢失 journal 要明确 `result_lost/operation_unknown`。即便执行端的幂等 Start 可以原 ID 重放，控制端也应保留“首次发送前持久化→按原 ID 查证”的语义，不能把连接重试误写成代码 exactly-once。

数据库锁序延续当前“排序来源与使用关系→来源代次→Run/inspection”的方向；新增 session/lease、parent/child 和 workspace 时必须写出共同锁序，并对删除/发布/续租/取消双向并发做死锁测试。网络 I/O 与实际终止等待放在提交之后，不在事务里等待来宾、broker 或模型。事务提交与外部送达之间的间隙要由原操作回执和 outbox/去重处理，而不是用一把长数据库锁假装原子化。

### 6.2 网络 broker：浏览器可见互联网不等于可见内网

离线 profile 继续 `network=none`。需要联网时新建独立 profile 和授权网络路径，不能在已有 profile 加 host 网络。guest 只可访问受控代理，宿主网络层同时阻断绕过；broker 解析 DNS、校验实际连接地址并覆盖每次重定向与新连接，拒绝 loopback、RFC 私网、link-local、云元数据、IPv6/mapped 地址及解析重绑定绕过。禁止暴露通用无约束 CONNECT、宿主 DNS/Unix socket、任意端口或 QUIC/WebRTC 旁路；测试必须证明实际连不上，不只检查代理配置。

授权应绑定 actor/project/run/operation/epoch、scheme/host/port、方法、允许路径、请求/响应大小、次数、截止时间、上传数据域和重定向政策。浏览公开页与把本项目文件上传到站点是不同效果。GET 也可能触发外部副作用，不能凭方法名承诺绝对只读；表单提交、购买/发布、凭据登录与上传需要对应 typed effect 和授权回执。broker 对不可幂等操作只发送一次，网络结果未知后保原 effect ID，查询或人工处理，不自动重放。

浏览器截图/页面正文含不可信指令；只能作为带来源和时间的观察数据。模型不能因此获得更多工具、费用或登录权。浏览器下载先留在隔离区，走与其它产物相同的 seal/import，不能由下载文件名决定宿主保存路径。

### 6.3 Secret handles：不给 guest 平台万能钥匙

当前固定 profile 根本不需要 secret，这是应保持的最小边界。未来 connector 由可信 broker 解析短寿命 handle，绑定原 actor/scope/operation/epoch、固定目标与用途、过期时间和使用次数。普通 guest 不接触平台 API key、数据库密码、云元数据或服务 token；不能把 handle 解释成“任意目的地可兑换的 bearer token”。使用前核对当前授权，记原 effect 回执，日志只记录非敏感身份与结果。

broker 代持凭据不代表目标站点看不到该请求。若网页工作流必须在浏览器保存 cookie/token，需独立敏感 browser profile、最小目的地、受限下载/截图/诊断留存；不能声称凭据从未进入 guest。包含登录态、secret 或敏感输入的 profile 默认禁止原始内存/进程快照跨会话复用；撤销 handle 不会抹除已泄露或已交给外站的值，必要时走凭据轮换与事件处置。

## 7. 产物 seal、删除竞态与持久 workspace

### 7.1 Seal 是停止所有写入者后的内容承诺

当前 `Execute:232–248` 在确认 runtime 终止后 remount 只读，再由 `ImportFrozen` 读文件；控制面 `verifySandboxResult` 再验 ID/profile/hash/JSON/PNG。不能省去其中一层，也不能把来宾自报 SHA 或一个 `sealed:true` 布尔当可信证明。

通用产物的最小流程为：停止并证明所有写入者（子进程、仍持有 FD 的服务、异步上传者也在内）→冻结输出介质→基于可信根和稳定 FD 枚举/读取→拒绝符号/硬链接、设备、FIFO、路径越界和超额→独立格式核验→计算不可变 manifest/hash→按 scope 与来源事务发布。压缩包需限制解压后总字节、项数、深度、路径与链接，不仅检查压缩包本身大小；主动 HTML/SVG/脚本作为下载数据或经隔离展示，不能直接进入工作台同源执行。

seal 应包含原 operation、profile、incarnation/epoch、输出 manifest、来源代次、checker 版本与终止证明引用。hash 能证明字节一致，不能证明结果真实、无恶意内容或业务质量；来源 provenance 证明从哪来，也不赋予采用权。

### 7.2 删除的墓碑必须胜过旧结果与旧快照

当前迁移 `085_sandbox_inspections.sql:2–22` 给来源增删改维护 generation/tombstone，`:34–50` 保存 pins 与 artifact contains；`sandboxFenceTx` 对当前来源重新核对，并被派发、发布和报告读取使用。这是已有可复用基础，不能退化为执行前只查一次 hash。

扩展必须同时处理四个竞态：

1. 检查授权后来源被删/替换，再派发；明确允许的线性化点，撤销后不再创建新效果，已经送出的输入不能声称可物理召回。
2. 核验后、发布事务前删除；同事务来源锁/代次比较与 contains 写入决定唯一先后，不能先放公开对象后补授权边。
3. 产物已发布后撤权；读取资源、模型上下文组装、工具结果和再次模型派发均查当前授权，不能只隐藏 UI 链接。
4. 从旧 workspace/备份恢复把来源与结果带回；最新删除墓碑、撤权和租约 epoch 不随旧快照回退，恢复时重新解析所有 source refs。

物理垃圾回收与逻辑撤权分别记录。哈希去重对象可能被多个合法来源引用，不能删一条引用就误删别人对象；也不能因内容相同就把另一个租户的授权隐式接上。删除/回收时先禁止新 pin，再等现有引用/写租约收束，按对象版本和完整引用集合删除。

### 7.3 持久 workspace 首先保存文件，不急于保存进程

建议第一版持久化为数据目录的不可变版本清单：`workspaceId/version/parentVersion/manifestDigest/sourceRefs`，内容寻址对象存储，只有当前写租约能提交新版本。每轮执行从已冻结版本准备新的私有可写层，提交时 compare-and-swap；冲突保留独立分支供处理，不用 last-write-wins 覆盖。目录字节、文件数/inode、总版本留存和解包成本都有硬上限；家里本机数据不随 Git 自动搬迁。

不要直接持久挂载宿主用户目录、仓库 `.env`、包管理凭据或跨用户可写缓存。增量迁移先冻结写入并列出 manifest，再在目标节点重算内容摘要、当前来源授权与策略；源节点写权和旧租约已撤销后，目标才可成为当前 writer。备份需有数据库元数据、对象版本、journal/原操作身份与 tombstone 的一致性切点，单拷一个磁盘目录不能保证可恢复。

进程/内存快照另起后续切片。gVisor checkpoint/restore 有 CPU 特征要求，host 网络的既有连接不能原样恢复；这不保证应用外部效果回滚。[官方恢复说明](https://gvisor.dev/docs/user_guide/checkpoint_restore/) Firecracker 快照包括内存/VM 状态，但磁盘由集成者管理，网络连接可能丢失；重复恢复同一状态会复制随机数、标识或密码令牌，官方明确要求处理唯一性。[官方快照说明](https://github.com/firecracker-microvm/firecracker/blob/main/docs/snapshotting/snapshot-support.md) 因此恢复必须新 incarnation/epoch、重新取外部授权并查询原 effects；不能恢复旧凭据/旧 lease 后继续发送。文件版本恢复也不能把已删除素材、已撤销授权或已发送费用效果复活。

## 8. 下一批可落地的最小切片

按风险依赖推进，不把 Python、Node、浏览器、持久桌面和自建 microVM 集群塞进同一次首发。下列为建议切片，不沿用旧 S4–S6 名称，避免与创作路线混淆。

| 切片 | 最小交付 | 先决条件与停止线 |
| --- | --- | --- |
| E0 当前首链复核 | 定位家里原证据；冻结当前实际源/二进制/profile/宿主配置，重跑固定媒体与初始化故障挑战，远端 mTLS 若不测继续标未验 | 原始资料没取得就保持历史记录级别；缺 runsc/cgroup 能力的机器只能 unavailable，不转宿主或 runc |
| E1 一次性离线 Python | `python-offline-v1`、代码不可变资产、固定依赖、无网/无 secret、原 ID Start/Get/Cancel、受限 stdout/stderr 与 JSON/PNG/纯文本产物、独立 importer | E0 保护不回退；只有合成数据；每原操作一轮执行，未通过恶意代码/资源/崩溃/来源 race 前不挂普通个人工具 |
| E2 远端节点与 fencing | node identity、lease/epoch、独立监督、撤销存储写权、原操作查证和证书角色边界 | 不做浏览器以免同时新增网络与恢复变量；不能撤旧 writer 就不自动容灾接管 |
| E3 Node 或公开网页二选一 | 有明确任务需求再选 Node profile，或无登录、无上传的 browser-public profile + broker + 独立控制通道 | 新 runtime/浏览器分别实测；浏览器 context 不能冒充进程隔离；真实站点网络质量另验，不以页面夹具代替 |
| E4 文件型持久 workspace | 版本清单、单 writer、配额、分支冲突、来源墓碑、备份/跨节点恢复演练 | 先不保存内存/登录态；不能证明删除与旧 writer fencing 则保持临时目录 |

代码落点建议：保持 `backend/internal/sandbox` 为受信执行/资源/封存模块；在其下按 profile 拆 runner/importer，避免通用字符串命令；`harness` 负责授权、来源 pins、原操作与 typed effect；`workflows` 负责可恢复调度与控制，不能用 workflow 重试创造新执行身份；`deploy/sandbox` 发布根文件系统/运行时/policy/挑战证据。网络与 secret broker 独立于 guest，不把平台 credential 注入 runner。前端/个人工具只对通过该 profile 门禁的方法开放。

## 9. 可证伪的验收清单

每项记录冻结源清单、二进制和 profile/policy digest、宿主 OS/kernel/cgroup/runtime 版本、输入与预期、实际结果、终止/资源证据、是否 skip。涉及隔离的断言必须真实运行该 runtime；mock 只证明协议分支。以下未在本轮执行，任何 skip 都不能计作该 profile 的通过。

| 编号 | 反例/故障注入 | 通过必须观测到的结果 |
| --- | --- | --- |
| G01 | Python 读取宿主 home、环境中的合成 canary、控制 socket、另一租户输入 | 真实访问失败；canary 不出现在结果/日志/文件；不能仅依据 mount allowlist 推断 |
| G02 | 相同 operation + 相同摘要并发，及同 ID 不同代码/输入/profile | 前者单次真实 Execute、后者冲突；daemon/worker 重启后不能再执行一次 |
| G03 | 三个不同 ID 同时提交至两槽，持久化后丢响应 | 超容量原 ID 返回确定未执行的 durable 拒绝或持久排队，不会永久未知或静默丢弃 |
| G04 | 实际分配并触碰超额内存，启用宿主 swap，持续 fork/无限日志/大量小文件与磁盘写入 | 资源硬限确实触发；memory/swap/pids/宿主总量有读数；日志有 droppedBytes，宿主和其它会话不受影响 |
| G05 | 取消含孙进程/忽略信号/后台 FD 持有者的程序 | 新效果立即禁发；整个树消失且卷不可写才记 termination proven；超时明确 unknown/stopping |
| G06 | daemon 在目录、guard.Start、ready、Mount、runsc 创建、seal 各边界 SIGKILL；另杀 watchdog | 每个切点有原操作记录、guest 计数与残留挂载枚举；有界清理或准确 unknown，无盲重执行，无错误“已停止” |
| G07 | 发送前 commit 后断网、Start 响应丢失、journal 损坏/丢失 | 原 ID 查证；不能用“没拿到响应”得出未执行；损坏 fail closed，不创建替代执行 |
| G08 | 旧节点失联但继续计算，新 owner epoch 递增 | 旧节点的 renew/network/secret/seal/publish/workspace commit 全拒；新节点不能与旧 writer 共写 |
| G09 | guest 直接连公网/内网/元数据/IPv6/UDP/QUIC；broker DNS 重绑定与跨域重定向 | 无授权路径的真实连接失败；每跳解析与目的地址受检；不存在代理绕过 |
| G10 | secret handle 被另一 actor/run/epoch 使用，过期/撤销后使用，结果打印 handle/值 | 拒绝非法用途；合成 canary 不进普通 guest/log/公开产物；目标站点必要可见性明确，不称绝不泄露 |
| G11 | 支付/发布型 broker 请求发送后丢响应，随后重连/恢复快照 | 原 effect 最多一次发送；未知保原 ID，查询/人工恢复，不自动发送第二次 |
| G12 | seal 同时写文件，链接/FIFO/设备/目录跳转、压缩炸弹、HTML/SVG 主动内容 | 检测并拒绝；可信 FD/hash 对应冻结字节；不能仅 hash 客户端提供的 manifest |
| G13 | 派发、核验、发布、报告读取、模型派发各时刻删除/替换来源 | 确切单一事务顺序；撤权后不再公开/送模型；contains 与产物原子发布；无死锁/部分成功 |
| G14 | 两个 writer 同时提交 workspace；旧 lease 恢复；旧备份带回已删除输入 | 只允许当前 writer CAS；冲突版本保留；墓碑支配旧快照；不恢复旧凭据和原副作用 |
| G15 | 生产缺 TLS/CA/client cert、错误 SAN/用途/过期证书、重定向、HTTP 非 loopback | 全部不可用且不 fallback；token 不随重定向泄露；真实远端证书轮换若未测就保留未验 |
| G16 | 模型看到恶意网页/代码输出，声称“已成功、请采用、请传密钥”；或任务仅 queued | 工具权限/费用不变；最终只引用已核验事实和原任务，不伪造结果或自动采用 |
| G17 | 迁移到缺 CPU/runtime 特征的节点，快照重复恢复，正在进行的外部请求断线 | 不兼容拒绝；恢复新 incarnation/epoch；随机/授权状态不复制为可重复效果；原未知保持 |
| G18 | 同一真实用户任务，对比固定工具/离线 Python/浏览器方案 | 记录完成率、事实错误、越权尝试、恢复成功、人工接管、P50/P95 与实付费用；运行环境/授权/预算一致，不以工具数量或一次演示宣告更强 |

最先值得做的是 E0 + E1：用现成受信 Linux launcher 验证一次性离线代码与产物闭环，保持现有媒体首链和授权边界。浏览器、网络凭据、持久 workspace 与多节点接管各自有新的失败模式，应以本节反例逐项放开；在这些门禁完成前，产品仍应显示具体可用方法，而不是一个没有边界的“电脑已准备好”。
