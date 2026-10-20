# 沙箱与执行边界现状审计

2026-10-18。本文依据本轮本地源码只读审计，供新沙箱设计接入现有 Go / Temporal 体系使用。代码处于大量已暂存、未暂存和未跟踪变更并存的工作区，其他会话正在回归；文中的行号对应审计时的工作副本，实施前应重新核对摘要和行号。

本轮仅新增本文，没有修改业务、配置或既有设计，没有启动、停止服务、创建容器、运行付费模型或声明全量测试通过。下文“已有测试”表示存在测试代码，不能据此推定该测试已在本轮执行。

## 1. 可验证的现状

现有工程具备可靠任务、领域授权和若干受控本地执行适配器，尚无供智能体运行不可信脚本的通用产品沙箱。公开工具目录中的平台 HTTP 操作、CLI / MCP 客户端、固定 Canvas renderer、隔离回归容器分别承担不同职责，不能合并计为通用沙箱交付。

| 层次 | 现有实现与定位 | 源码依据 |
| --- | --- | --- |
| 服务部署 | 开发 Go API、worker 和 Vite 运行在宿主机；Compose 只运行 PostgreSQL、Temporal | `deploy/compose.dev.yaml:2`；`scripts/dev.mjs:89`、`:121` |
| 持久任务调度 | `runtime_outbox` 事务取行，固定 `orafo-run-<runID>` 发往 `orafo-creative`；控制经 signal 传递 | `backend/internal/harness/http.go:748`、`:759`、`:775`、`:781` |
| 任务状态与预算 | Run / Scope / Budget 有既有定义，Scope 按 Workspace、Project、Branch、Actor、Object 和 AllowedTools 限定；预算有步数、媒体数量、token 与时长 | `backend/internal/harness/types.go:47`、`:57`、`:66`、`:86` |
| Temporal 编排 | `Creative` 负责 inspect / 执行步骤 / 终态；模型活动限时、心跳、单次调度，不把 DB 控制活动混入同一超时策略 | `backend/internal/workflows/creative.go:21`、`:24`、`:98`、`:136` |
| 执行前登记 | 外部请求先冻结 Attempt，重复步骤读取原 Attempt；丢失完整响应时记录 unknown，不盲目重发 | `backend/internal/harness/activities.go:174`、`:190`、`:208`、`:629`、`:665`、`:698` |
| 普通模型工具 | 定义包含文字提案、大纲提案、固定上下文资源读取、记忆检索、Skill 读取；`ExecuteReadTool` 只实现后三种读取 | `backend/internal/harness/tools.go:20`、`:38`、`:54` |
| 个人智能体工具 | 当前有 `project_list`、`current_project_read`、`current_runs_read`、`personal_memory_search`、`image_propose`，后者只生成待审批提案 | `backend/internal/harness/personal_runtime.go:13`、`:17`、`:21`、`:211` |
| 工具结算 | 一次响应最多 8 个调用；个人工具与普通读工具分别走既有受控路径；本地小拍冻结计划拒绝任意模型工具 | `backend/internal/harness/activities.go:759`、`:762`、`:766` |
| 固定 Canvas renderer | 固定 Node 和目录接收封闭 JSON，返回 PNG；固定 profile / 模块 / 字体 / 浏览器依赖校验，输出再校验 hash 与像素尺寸 | `backend/internal/artboard/renderer.go:141`、`:199`、`:238`；`backend/renderer/render.mjs:4` |
| Comic renderer | 同类固定结构化渲染适配器，最小环境、输出限制、固定身份验证 | `backend/internal/comicrender/renderer.go:75`、`:82`、`:207`、`:239` |
| 本地媒体工具 | 多个域内 FFmpeg / FFprobe 通过固定参数数组启动；参考视频分析额外有 Linux prlimit 与独立工作目录 | `backend/internal/media/reference_video_process.go:65`；`backend/internal/media/reference_video_process_linux.go:13` |
| 回归环境 | `renderer-test-env.mjs` 管理专属 runner / PG / Temporal / 对象存储、冻结源码和资源限制，用于复验现有能力 | `scripts/renderer-test-env.mjs:348`、`:372`、`:391`、`:454` |

审计范围内未发现产品层 SandboxSession / SandboxOperation 的持久实体、沙箱准入 API、通用文件 / Python / Node / shell 工具或沙箱结果发布链。这个结论限于本次审计范围，不把文件名搜索当成完整安全证明。

## 2. 已有保护应保留

### 2.1 授权和副作用边界

`executeStep` 在执行前重验当前权限，发现控制信号即停止推进，并检查步数预算；旧 Attempt 优先核对原操作。`ExecuteReadTool` 校验冻结的 AllowedTools、完整 toolCall 身份，并将输出限制为 24 KB。个人工具还重验当前权限与 Run 控制状态，不能从记忆内容获得授权。

普通产物登记失败保留原结果，恢复只重试登记，不再次生成；生成产物继续作为候选，采用仍是领域动作。新沙箱必须复用这一事实模型，不能让“进程返回 0”“已生成文件”自动变成“已采用、已发布或任务已完成”。依据为 `backend/internal/harness/activities.go:164`、`:169`、`:758`、`:845`、`:847` 及 `backend/internal/harness/personal_runtime.go:213`。

### 2.2 固定渲染器的多层校验

Canvas renderer 要求可执行文件与工作目录为绝对路径，子进程总时限 60 秒，stdout 上限 190 MiB，stderr 上限 8 KiB。默认环境只包含 PATH、HOME、TMPDIR、TMP、LANG、LC_ALL，隔离 provider key、DB URL、proxy 和 NODE_OPTIONS。Windows 海报适配器显式构造可启动 Node 的最小环境，没有直接继承整个 worker 环境。依据为 `backend/internal/artboard/renderer.go:142`、`:145`、`:153`、`:159` 和 `backend/internal/artboard/poster.go:88`、`:95`。

输入同时受图层数、图片数、总字节和像素上限约束，并核对图片实际格式、方向和摘要；Node 端核对 profile 及依赖字节，Go 端拒绝未知输出字段、尾随 JSON、错误身份与假 PNG。依据为 `backend/internal/artboard/renderer.go:201` 至 `:245` 和 `backend/renderer/render.mjs:4` 至 `:10`。

浏览器上下文禁 service worker、下载，拦截请求和 WebSocket，页面 CSP 禁连接、frame、worker、表单等；资源只通过受控 blob 和字体字节进入。依据为 `backend/renderer/browser-context.mjs:1` 至 `:8`。

### 2.3 专用 Linux 资源约束

参考视频分析通过 `prlimit` 设 CPU、1 GiB 地址空间、128 MiB 文件上限，使用进程组并在取消时 SIGKILL，设置 2 秒 WaitDelay。runner 另累计 CPU，用固定工作目录和精简环境执行。非 Linux 平台明确返回 `capability_unavailable`，没有静默退回 Windows 任意命令。依据为 `backend/internal/media/reference_video_process_linux.go:13`、`reference_video_process.go:43`、`:65` 和 `reference_video_process_other.go:11`。

## 3. 新沙箱必须补齐的边界

以下是静态差距与扩展风险，不是已复现的漏洞结论，也不意味着现有固定渲染器已被攻破。

| 差距 | 当前证据与适用范围 | 新设计要求 |
| --- | --- | --- |
| 普通子进程不是文件系统隔离 | `exec.CommandContext` 与最小 env 不阻止进程读取宿主可访问的绝对路径；当前代码执行的是可信固定程序 | 不可信代码进入独立隔离后端；不挂宿主项目根、用户目录、Docker socket、平台密钥或 DB 网络 |
| 浏览器路由不是 Node / OS 出网策略 | `restrictedContext` 约束页面层；Node 自身和别的子进程不受 Playwright route 统一控制 | 出网在隔离边界默认禁止；如需外网，用可信 broker 按 scheme、目的地、解析后地址、重定向与响应预算逐跳审核 |
| 缺通用沙箱资源预留 | 既有 Budget 计模型与媒体，没有租约化沙箱 CPU、RAM、磁盘、PID、文件数及网络字节配额 | 增加同父任务共享的资源分配；超额拒绝、排队或终止，不能只依赖 stdout 限制 |
| Windows 后代取消未实现 | artboard / comicrender 的 `process_other.go:9` 是空实现；注释限定正式验证 profile 为 Linux | 保留固定渲染支持边界；新沙箱禁止回退宿主 PowerShell / cmd；Job Object 可辅助清理但不能冒充文件/网络隔离 |
| Linux artboard 清理只发 SIGTERM | `process_linux.go:10` 至 `:12` 设进程组和 WaitDelay，没有显式整个组的 SIGKILL 升级 | 不可信进程清理由容器 / VM 生命周期保证，实测顽固后代、孤儿和超时；现有真实浏览器取消测试仍应保留 |
| worker 同时持有高权限依赖 | worker 构造 Gateway、DB / assetStore 并执行模型与领域结算，见 `backend/cmd/worker/main.go:49`、`:139` | 沙箱工作负载只拿某次允许的输入，不拿 worker token；broker、结果校验器和领域写入继续在可信侧 |
| 沙箱重启与效果未知尚无协议 | 既有 Attempt 保护付费模型请求，但通用脚本可能有多个本地或外部效果 | 冻结一次 operation / epoch / executionSpec；先登记再启动；未知只核对原执行，明确区分本地计算重做与有外部效果的恢复 |
| 产物目录不是可信输出 | 未来代码可创建路径穿越、软/硬链接、特殊文件、超大/伪格式或带主动内容的文件 | 宿主验证常规文件、路径归属、链接、总量、MIME、解码和 digest；验证后的不可变候选通过现有 asset admission 入库 |
| 缺 session 生命周期与隔离复用策略 | 现有固定 renderer 每次启动不承诺交互式浏览器或终端会话 | 明确创建、可用、暂停、过期、销毁、清理失败；不同用户 / 项目 / 分支不共享可写层、浏览器凭据和任务环境 |

开发 Compose 的 PG / Temporal 之间有网络连接，回归 runner 使用 `--network container:<postgres>`；这是测试依赖接线，不应直接复制为执行不可信代码的产品网络模型。`scripts/renderer-test-env.mjs:391` 的 CPU / memory / PID 限制也不能单独证明文件、身份或出网隔离。

## 4. Go / Temporal 的具体接入位置

建议引入 `backend/internal/sandbox` 的可信控制适配器与独立 runner 边界，类型名称和包路径是拟议实施项。保留 `backend/` 为唯一后端，不在浏览器或 CLI 启动宿主命令。

| 接入点 | 可复用职责 | 拟议增量 |
| --- | --- | --- |
| `backend/internal/harness/types.go:47` | Scope、Run、Budget | ExecutionSpec 引用、沙箱资源分配、输入资产 pin、输出契约；不能由客户端任意指定 host mount / network |
| `backend/internal/harness/tools.go:20` 和 `personal_runtime.go:13` | 稳定工具定义与按 Scope 投影 | 先增加少量具名能力，例如受限 Python 计算 / 文件转换；每种有独立 schema、效果类别和可用性；不要直接授予任意 shell |
| `backend/internal/harness/activities.go:629` / `:665` | PrepareAttempt 和唯一操作登记 | 在可信侧冻结 sandbox operation、规格摘要和资源租约，然后提交 runner；模型 toolCallId 不能取代可信 effectId |
| `backend/internal/harness/http.go:748` | outbox 与原 Run 调度 | 沙箱 admission / 原执行恢复由相同持久任务事实协调；session 表只管理环境生命周期，不能再造第二套作品任务状态机 |
| `backend/internal/workflows/creative.go:98` | durable Step 编排与控制 | 为沙箱执行、只读 inspect、cancel / cleanup 设明确活动契约；长运行通过心跳 / 原 operation 查询恢复，避免占用控制活动全部槽位 |
| `backend/cmd/worker/main.go:148` / `:152` | worker 注册及已有并发限制 | 可信控制与不可信工作负载分开；必要时独立 sandbox task queue / worker pool，不能把现有“4 活动槽”当全局沙箱配额 |
| `backend/internal/harness/activities.go:845` | 原结果持久化、候选资产 Sink | 只有校验通过的沙箱输出进入现有资产登记；采用、改稿、发布仍走当前领域命令与 revision 检查 |
| `backend/cmd/api/runtime.go:21` | 服务、权限检查和资产端接线 | 配置可信 backend adapter 与能力可用性；未安装隔离执行后端返回 `sandbox_unavailable` |
| `packages/cli/src/` 与 `web/lib/orafo/` | 同一 HTTP 契约的客户端 | 操作原 ID 续取、状态、可取消性和真实产物预览；不让客户端 shell 成为产品执行路径 |

`backend/go.mod` 当前使用 Go 1.26.4、Temporal SDK v1.49.0 / API v1.63.5、pgx v5.11.0 和现有对象存储依赖。本轮只依据文件读取，不推断这些版本等同官方最新版本，也没有新增云沙箱 SDK。Windows 可作为可信控制面宿主连接已验证的 Linux 隔离后端；Docker Desktop 是否就绪与隔离后端是否满足契约需要分别检查。

既有平台设计已经声明脚本 profile 默认 disabled、未配置隔离后端必须返回 `sandbox_unavailable`、禁止退回宿主 shell，见 `docs/design/2026-10-18-ai-native-platform/07-capability-skill-release-protocol.md:292` 至 `:300`。本次新设计应细化该约定；不能把旧文的拟议协议写成当前代码已实现。

## 5. 可实施分期

1. **先冻结边界与验收用例。** 定义 session / operation 身份、ExecutionSpec、输入/输出、资源租约、出网、broker、原操作恢复、清理终态和事件证据。用有限状态模型覆盖重复提交、丢回执、旧 worker 迟到、取消、配额竞争、清理失败及跨项目访问；模型通过只证明抽象约束。
2. **先建无外网计算后端。** Linux 隔离 runner 只接验证过的字节输入和固定 runtime digest，根文件系统只读、任务临时工作层、受限 UID、无宿主挂载和平台凭据、CPU/RAM/PID/磁盘硬限制。独立测试验证文件与网络边界，再接一项具名计算能力。此期不需要外部网站登录和任意 shell。
3. **接已有 durable Run 和候选发布。** 完成 PG admission / outbox、Temporal 观察/取消、同原操作恢复和校验后资产登记；真实杀 runner / 断网络 / 取消竞争检查没有第二次外部副作用。所有回归复制样本并使用专属 PG、namespace、资源标签，不修改共享样本或清理其他会话容器。
4. **再增浏览器和外网 broker。** 独立浏览器 session、域名及数据最小化规则、下载检疫、受限凭据注入、页面提示注入测试；高风险外部提交复用明确授权和原效果回执。浏览器访问能力与 Python 离线计算不要共用默认网络权限。
5. **最后扩协作与隔离等级。** 多智能体共享任务预算，显式传递不可变文件引用；session 与 operation 按租户隔离。需要运行第三方任意代码或多租户时重新评估更强内核 / VM 边界，不能把本机单人容器试点直接宣传为互联网多租户安全结论。

第一轮交付门槛应是一个完整任务产生真实可解码候选，状态可解释、刷新可恢复、取消可清理、越权被实际拒绝。增加工具数量或展示一个终端组件不能代替这条链。

## 6. 现有测试与后续验收

| 已有测试 | 当前覆盖 | 前置与限制 |
| --- | --- | --- |
| `backend/internal/artboard/environment_test.go:12` | 实际 Node 不继承合成 provider key / DB / proxy / NODE_OPTIONS | 调用固定 Linux runtime fixture；未配置 `ORAFO_ARTBOARD_RENDERER_DIR` 会 skip |
| `backend/internal/artboard/renderer_test.go:81`、`:119`、`:141`、`:189`、`:243`、`:372` | PNG 确定性与保护像素、多尺寸、资源篡改、JPEG 方向、URL / 未知字段、固定 runtime 篡改 | 需要固定 browser、字体、Node 与 renderer profile；skip 不可计为通过 |
| `backend/internal/artboard/renderer_test.go:262` | 真实浏览器网络 probe，要求接收端请求数为 0、至少两个 blockedKinds | 验证对应页面请求 / WebSocket 路径，不证明 Node / 容器全流量被阻止 |
| `backend/internal/artboard/renderer_test.go:278` | 先观察真实浏览器再取消，检查时限及后代进程消失 | 要求独占测试环境；不能在共享服务上冒然枚举后杀进程 |
| `backend/internal/comicrender/renderer_test.go:101`、`:133`、`:200`、`:223`、`:274` | 固定输入、真实 PNG、图文溢出、取消、环境隔离 | Linux / 固定 runtime 条件明确；不是任意脚本攻击验收 |
| `backend/internal/media/reference_video_process_test.go:23` | CPU / wall 取消与子进程环境 | Linux 与 prlimit；只覆盖该专用 runner |
| `backend/internal/workflows/control_queue_test.go`、`control_queue_live_test.go` | 控制活动队列与长占槽后的原 Run 恢复回归 | 真实 Temporal 专项有独立 opt-in / 环境要求，本轮不运行 |
| `scripts/renderer-test-env.test.mjs` | 测试环境工具的身份 / 私密配置 / 源码快照与资源管理约定 | 工具测试通过不能替代真实隔离后端穿透测试 |

根 `npm test` 包括 Node 脚本、CLI 与 Web 测试，没有等价运行整仓 Go 或通用沙箱攻击验收。`test:backend` 只跑 domain 包；`test:backend:db` 走现有 Go 包装器。依据为 `package.json:21` 至 `:30`。本轮没有运行这些测试，当前并行长回归结果以各自 owner 的报告为准。

新沙箱至少补真实黑盒用例：宿主路径和秘密不可读；私网 / metadata / DNS 与重定向限制；软硬链接和路径穿越输出拒绝；超大输出、fork / CPU / RAM / 磁盘耗尽；取消后无后代；清理失败不复用；旧 epoch 结果不可发布；同 operation 重复提交不重复效果；产物校验失败不入库；领域 revision 变化拒绝应用；服务重启沿原身份恢复。协议模型、mock、固定 renderer 测试、真实隔离测试和真实模型质量应分别报告。
