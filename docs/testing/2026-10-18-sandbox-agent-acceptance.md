# 沙箱和个人智能体实施验收

2026-10-18。固定媒体检查已接入项目、个人智能体、Temporal、真实 runsc 和结果界面。真实模型自主选工具、读取报告、worker 故障恢复和 CLI/MCP 原字节补验均已通过；全仓 Go 冻结回归已完成，后续修正另有精确源码专项和已测二进制真实链路补验。

## 实际可用的功能

画布右上打开个人智能体，选择「任务 → 选择素材」，或从项目素材进入检查。一次选择最多 16 项当前项目的图片、视频和音频，提交后得到持久 Run。个人智能体通过 `sandbox_inspect` 创建同样的检查子任务，通过只读的 `sandbox_report_read` 读取原任务完成后的真实测量值。未完成只返回原编号和状态，不阻塞等待或创建替代任务。

检查在独立 Linux runsc 中执行，只开放固定的媒体探测和接触表生成。输入只读，工作区和输出各有上限，来宾没有网络、控制 socket、供应商凭据或宿主目录。产物冻结后由可信服务重新检查身份、大小、哈希和来源 generation，再保存为有权限控制的 JSON/PNG 资源。检查本身不创建 Take，不改变采用或项目正文。

刷新、离页和状态未知均查询原 Run/operation。显式继续使用原 Run 和持久 input messageId。停止先阻止新派发，只有物理终止得到证明才显示环境已停止。来源被撤销后，原任务仍提供安全状态，报告和接触表拒绝读取，前端清除此前展示的内容。

个人对话的「停止后续」只控制本轮对话。已经受理的检查是独立任务，包括尚在排队的检查，需在任务页单独停止；停止对话不会自动终止它们。创建检查会锁定并校验对话状态，停止先提交后不能再准入新检查。当前没有级联取消，不能把父对话的停止回执当作沙箱物理终止证明。

新建检查的意图门槛在工具准入和实际创建两处一致校验。停止、暂停、继续、恢复原检查以及中英文否定请求均不授予新建权限；仍可读取原报告。混合控制请求保守拒绝新建，这个门槛不冒充通用语言理解或自动执行控制。

报告工具同时校验用户、项目、方案、来源和资源摘要。直接引用的报告依赖保存在 PromptRender 中，在模型派发事务重新锁定来源和检查资源；「编译报告 → 撤回来源 → 准备派发」会被拒绝。个人对话触发的共享检查使用独立 sessionId，旧格式记录的公开投影和重放也有兼容保护，避免暴露私人 conversation UUID。

## 实现位置

| 部分 | 实际入口 |
| --- | --- |
| Linux 数据面 | `backend/internal/sandbox/`、`backend/cmd/sandboxd/` |
| 控制与持久化 | `backend/internal/harness/sandbox_*.go`、`backend/migrations/085_sandbox_inspections.sql` |
| 工作流和独立队列 | `backend/internal/workflows/sandbox.go`、API/worker 接线 |
| 智能体工具 | `sandbox_personal.go`、现有个人智能体工具循环 |
| 前端 | `web/components/assistant/sandbox-inspection.tsx`、`web/lib/orafo/sandbox-inspection.ts` |
| 外部调用 | 三个真实 Go 路由、OpenAPI、CLI 和 MCP 共用目录 |
| 部署和复验 | [沙箱部署说明](../../deploy/sandbox/README.md)、`scripts/verify-sandbox-chain.mjs`、`scripts/verify-sandbox-agent-chain.mjs` |

## 已完成的真实链路

直接链使用 6 段视频和 3 段音频，实际上传后并行提交同一请求。相同 ID 和输入只受理一次，变更输入返回冲突。最终 JSON 中每项素材的 ID、SHA256、字节数、尺寸、时长和音轨均与输入核对；PNG 为真实 FFmpeg 生成的 3 列 2 行接触表。前后完整项目快照一致，原 Run 可重复读取。跨项目来源、任意命令字段、重复素材和未知资源槽均被拒绝。

最终智能体夹具链经过 8 次模型协议请求，包括读取当前项目、检查素材、同 toolCall 重放、读取运行，以及原会话中的报告读取和答复。第 8 个模型请求确实包含 `ready:true` 的完整报告，逐字段与下载 JSON 相同。只产生一个 child Run、一个 operation 和一次 dispatch；实际经过 PostgreSQL、Temporal、runsc 后取回 JSON/PNG。项目快照完全相同，Take 基线 9 → 9，检查新增为 0。这条确定性协议验收使用本机模型夹具。

独立的真实 MiniMax-M3 复验使用相同首次用户请求，自主选择项目读取、检查及报告读取；完成后在同一会话再次读取原报告。6 次真实 TEXT 请求、27.110 秒，9 个文件的尺寸、时长、视频流和音轨数全部精确匹配实际 JSON。原 child/operation 和 dispatch 仍各一个。首轮 3 次真实 TEXT 曾暴露缺少报告读取工具和无依据承诺的问题；两轮共 9 次 TEXT 请求，图片、视频和 TTS 收费渠道均未启用，临时服务已精确清理。

真实模型最终逐文件数值答复通过，首条扩展解释仍有哈希推断过度及哈希前缀抄写错误，不能算自由解释质量全部通过。文件内容或编码不能由大小和 SHA 的关系推断；系统完整性判断和产品报告使用原始字节、完整 SHA256 及固定字段校验。完整的多轮间接推导来源图、语义质量和画面理解仍不在这一固定技术检查能力中。

两个最终链路开始、数据库冻结和服务结束的 profile 均为 `4dd91bff3834a282ec955d92cdba836877d9912955ed9d856fb57d771ab3d61b`。

| 验收 | 结果和证据 |
| --- | --- |
| 最终直接链 | 已测冻结二进制直接启动后再次 7 项通过，`evidence/sandbox-integration-20261018/api-chain-2026-10-18T11-02-59.950Z.json` |
| 最终智能体夹具链 | 同一冻结服务上 8 次请求、完整报告实际进入模型请求，`agent-chain-2026-10-18T11-03-11.703Z.json` |
| 真实模型链 | 自主检查及原会话报告读取通过，9 文件数值逐项准确；`live-text/1792318062233-1f647a-fact-review.json` 另列自由解释局限 |
| 最终后端合并专项 | 冻结输入下 25 顶层/138 含子例通过，0 失败、0 测试跳过；`backend-merge-20261018105927938-validation.json` 与同前缀 `launch-receipt.json`。`cmd/worker` 无测试文件的包级 skip、`cmd/api` 筛选无匹配另列，两者均实际构建 |
| 历史报告专项 | `report-read-validation.json` 记录 23 顶层/84 含子例通过、0 失败/测试跳过；历史 data 另补 4 顶层/33 含子例。与最终合并专项互补且重叠，不相加 |
| 历史意图误授权回归 | 红证据复现 18 个误授权子例；修后 5 顶层/67 含子例通过、0 失败/跳过，包括 PG 两层拒绝、0 检查/派发和原报告工具循环；`intent-gate-validation.json`。与历史报告及最终合并专项互补且重叠，不相加 |
| OpenAPI 差量 | 收敛后 40 顶层/61 含子例通过，0 失败、0 跳过，`openapi-settled-closure.jsonl` |
| 前端专项 | 最终 53 项，包含在 Web 全量中；迟到 GET、排队更新、A 撤回/B 悬挂和过期刷新均不能恢复旧结果或延误已知撤回清理 |
| npm 全量 | 收敛后 Node 支持测试 37、CLI 161 通过及 4 个条件跳过；Web 整包 88 文件 1485 项及独立 studio 检查全部通过，`npm-test-settled-closure.log` |
| 晚新增 CLI 契约 | 主机检查期间新增的图片通道契约文件另验 1/1 通过、0 跳过；`cli-image-capability-delta.log`，未混入先前 CLI 161 项计数 |
| 类型及构建 | 已记录收敛输入下 `tsc --noEmit && vite build` 通过，实际页面加载 `index-DlkAVOsD.js`；`build-settled-closure.log`。仅有现有大 bundle/本轮输出目录提示，之前并行 Film UI/store 接线导致的两次类型失败保留 |
| 真实界面 | 最终 bundle 的桌面、390×844 和 320×640 已复核；9 素材报告、下载、单独停止说明、撤回后零资源链接及刷新找回项目范围均通过，无稳定态横向溢出。实际截图为 `ui-settled-delivery-report.png`、`ui-settled-390.png`、`ui-settled-320.png`、`ui-settled-source-revoked.png`；对应状态记录为 `ui-settled-{desktop,390,320,source-revoked,restored}.json`。此前纯音频无伪波形及真实工具经过的实测证据保留 |
| runsc 隔离与故障 | 最终 v8 整包 12 通过、0 失败、0 跳过，其中 3 项实际 runsc 挑战/daemon 强杀/媒体检查，其余为 journal、传输及产物校验回归；24 数据面源摘要零漂移；`linux-tests-final-v8.log` |
| 运行中控制与撤回 | 最终冻结服务再次 3 组通过；`abnormal-chain-2026-10-18T11-03-25.096Z.json` |
| worker 真实强杀恢复 | 3 组通过，251.158 秒；同 Run/operation 经真实超时后仅一次 resume，dispatch/sendCommit/publication 各 1、资源 2、Take 增量 0 |
| MIME 边界 | PNG/JPEG 纯图片和 3WAV 纯音频两次真实检查，最终冻结服务上 3 组通过，`evidence/sandbox-mime-20261018/2026-10-18T11-03-33.801Z/result.json` |
| 全仓 Go | 冻结全量 1639 顶层、3614 含子例通过，0 测试失败、0 包失败；37 个条件测试跳过，另 7 个无测试文件包单列。四项强制实际 Canvas 均通过，进程和门禁 exit 0；`sandbox-full-go.result.json`、原始 JSONL 与 `full-go-progress.json` |
| CLI/MCP 原始产物 | 最终冻结服务上 11 组真实子进程通过，PNG/JSON 字节和 SHA 精确相同，非法字段 0 派发；`evidence/sandbox-cli-mcp-20261018/2026-10-18T11-03-33.823Z/result.json` |
| POSIX 补验 | 2 项真实 Linux 文件权限/符号链接安全测试通过、0 跳过；`evidence/sandbox-cli-posix-20261018/2026-10-18T09-51-25.312Z/result.json` |
| CLI 离线安装 | 仓库外离线安装、版本、目录和 MCP 导出等 6 组通过，`package-verification.json` |

所有证据路径相对仓库。产品链和前端证据位于 `evidence/sandbox-integration-20261018/`；数据面位于 `evidence/sandbox-e2e-20261018/data-plane/`；全仓 Go 位于 `evidence/renderer-tests-20261018/20261018092755-af699c55/`。失败轮次保留，不能拿较早的通过覆盖后来收紧的断言。

整仓回归实际开始于 2026-10-18T09:36:57.031Z，结束于 2026-10-18T11:13:43.933Z，历时 96.8 分钟；17 个有测试包通过。条件跳过不是通过，逐项名称及原始理由保存在 `full-go-progress.json` 的 `skipped` 和最终 `verification-summary.json` 中。付费模型、授权原始媒体及独立 opt-in 媒体环境等保留各自前提；本机 runsc 由另外的 v8 真实整包补验，不用通用 Go 环境中的跳过代替隔离证明。

37 个条件跳过由 27 个顶层和 10 个子例组成，包含 S3 存储/重启、600 秒成片、指定 MOV/JPEG、独立音频/Graphic/PictureMotion 环境，以及需要显式开启的 185 秒四槽排队测试。本轮完整回归没有启用该 185 秒测试；沙箱取消、暂停恢复和 worker 强杀的通过来自表中各自的真实链路，不替代这项通用排队测试。

全仓 Go 使用固定 `e97ba0046e62a3813ba60213542ef1561d105ca32f6c92d166aada48727e07cf`、2058 文件快照。快照后的 Sandbox、Personal、runsc 和 OpenAPI 修正按精确源码摘要另验，上表专项集合存在重叠，不相加。并行 Film 新功能、共享 memory 投影及后续修改不由这些沙箱专项代为验收，较早的 Film 3/7 通过也只属于当时摘要。运行中的二进制、最终前端构建和真实链路各有自己的时间与摘要边界，不能扩大为持续变化的整个工作区 HEAD；详见 `final-source-evidence-matrix.json` 与 `frontend-closure-validation.json`。

主机收敛门禁详见 `host-settled-closure-validation.json`，最终前端源码摘要、构建产物和浏览器记录详见 `frontend-closure-validation.json`。主机检查前后记录窗口为 10:51:08.816Z 至 10:52:21.378Z，只有两处差异：并行的 `backend/internal/data/film_image_review_archive.go` 改变，以及晚新增 `packages/cli/test/image-capability-contracts.test.mjs`。后者已另验通过；前者的功能行为不由本轮主机门禁代为证明。沙箱焦点源码保持稳定，这组结果对应所记录输入与实际 bundle，不能写成整个工作区 HEAD 全部通过。

最终服务直接启动 `backend-merge-20261018105927938-launch-receipt.json` 所记录、已完成合并专项和构建的二进制。其冻结输入含全部 2048 个文件，摘要为 `50e1eb3600e7e68e568c6f7f3811a06a5621c232af8c58ba338b7bb9bb0d09ae`，测试与构建期间无漂移。同期 canonical 源只有 `backend/internal/harness/film_control_projection_test.go` 和 `backend/internal/harness/film_projection_v2.go` 两处变化；这些后续变化不包含在冻结输入或本条验收中。该局部专项与已完成的全仓冻结基线互补，不能合称当前全部 HEAD 已验。

`final-service-identity.json` 记录 API PID 59736、SHA256 `d3f6dbf0851d2233c01a511772cbcf8e0998d09447d9c2dc9ce5c5762c7deb84`，worker PID 53232、SHA256 `0789fd5fa78bdb995f73440ca8d42d184d3993463195d58c29461dc6463d21e8`，均与上述已测二进制一致。浏览器在这组服务上重新加载原 9 素材报告成功，保留单独停止说明、真实 PNG/JSON 入口和实际 `index-DlkAVOsD.js`，证据为 `ui-frozen-service-report.png` 与 `.json`。表中最新直接链、智能体链、异常控制、CLI/MCP 和 MIME 检查均在这组服务上再次通过；真实付费模型与 worker 强杀保留此前各自的时间、源码和二进制边界，本次没有重复执行。

worker 故障验收位于 `evidence/sandbox-worker-recovery-20261018/2026-10-18T10-08-22.554Z/`。当前产品 activity 没有 heartbeat，真实 StartToCloseTimeout 为 240 秒，恢复不是立即发生；约 247 秒进入 interrupted，原 messageId 只提交一次 resume，约 248 秒原任务成功。原始脚本最后一次轮询只见 received，追加数据库证据确认其唯一且 applied。没有缩短产品超时来满足验收。

npm 的 4 个常规条件跳过中，两项 POSIX 已另在 Linux 实际通过；两个完整媒体 live CLI/MCP 套件仍未由本轮沙箱读取测试替代。并行图片通道新增后曾出现 Node 环境的存储构造保护和两处回执/参考夹具问题，原失败保留为 `npm-parallel-image-initial-failure.log`；对应 owner 修复存储保护及完整夹具后，定点复验和上述 npm 全量通过。另有 ReadOnly schema 源在先前生成后 22 秒变化，造成目录/规范生成时序失败，保留 `catalog-parallel-image-compile-failure.log` 与 `openapi-closure-late.jsonl`。最终按规范生成、CLI 目录生成与校验、完整 npm、构建的顺序重跑成功。这些失败属于并行图片通道与生成输入漂移，未据此修改沙箱业务或放宽其保护。离线包检查仅调整了根路径和本轮输出目的地，原检查断言不变，未覆盖其它聊天的包或验收记录。

前端终审复现了「撤回先返回、旧刷新后返回」的竞态，旧代码会恢复两个附件入口，后端下载仍拒绝。修复后网络观察、状态合并和渲染均识别同 Run 的单调撤回标记，按 Run 隔离读取版本；实际延迟 transport 回归同时覆盖排队更新、另一 Run 不受影响，以及撤回后仍可更新安全取消状态。红、绿日志分别保留在产品证据目录的 `latch-race-red.log` 和 `latch-race-green.log`。

独立交叉审阅又发现，仅写 ref 并等待整批刷新会让「A 已撤回、B 仍悬挂」保留旧 DOM；过期刷新还可能丢失清理。最终改为每个验证过的撤回响应立即提交安全状态并删除该 Run 报告，再读下一 Run。两种反例先红后绿，日志为 `latch-eager-revocation-{red,green}.log`。这是受控 transport 并发回归加实际组件接线审阅；最终构建另由真实浏览器核对原报告、撤回后零资源链接及 390/320 布局，不冒称浏览器内注入了该延迟竞态。

## 隔离验收和修正

真实挑战覆盖非 root、无 capabilities、根和输入只读、无宿主文件/凭据/Windows home/控制 socket，拒绝公网、loopback 控制服务和云元数据地址，另验证 tmpfs、输出、日志、内存、PID、停止和 daemon 崩溃恢复。

日志上限曾被 Go 匿名嵌入 `bytes.Buffer` 提升的 `ReadFrom` 绕过，现改为私有组合并验证 `io.Copy` 和真实无限日志。内存限制曾因 swap 仍可用而没有触发真实 OOM，现禁用 swap 并观察 cgroup OOM 事件。PID 测试要求实际 `pids.events.max` 或明确 EAGAIN，不能把任意 fork 错误当作通过。文件空间测试跨多个文件耗尽总 tmpfs，避免只碰到单文件上限。

daemon 被 SIGKILL 时由独立、无 token 的清理 watchdog 按原 operation 收束进程，并由重启后的原 ID 查询/取消验证终止。容量拒绝也写入 durable failed 回执，避免永远 unknown。输出挂载创建后、watchdog 启动前的极早初始化崩溃可能遗留空挂载；没有来宾运行，重启后的原 operation Cancel 可以清理，这一极早窗口尚未证明全自动回收。

## 本机复核入口

验收环境与用户开发环境隔离，当前保留供复核。

完整回归结束后，仅删除本轮独占 runner、PostgreSQL、Temporal 和 S3 四个临时容器，逐个确认不存在，源码和原始证据保留。`cleanup-final.json` 记录精确环境与清理结果；下列业务复核环境保持运行。最终机器可读汇总为 `verification-summary.json`，公开证据已知敏感值扫描记录为 `secret-scan-final.json`，扫描范围与限制均单列。

- Web `http://sandbox.localhost:5192/`，独立合成账号，实际项目和报告已保存。
- Go API `127.0.0.1:8797`，模型夹具 `127.0.0.1:8806`，WSL 沙箱 `127.0.0.1:8810`。
- 独立 PostgreSQL 容器 `orafo-sandbox-e2e-20261018`，端口 55443；Temporal 使用独立 namespace `orafo-sandbox-e2e-20261018`。
- 精确进程身份在 `.local/sandbox-e2e-20261018/processes.json`，私密配置和 token 不进入报告或 Git。并行会话服务均保留。

已部署数据面时，重新准备和启动独立环境后运行：

```powershell
node scripts/sandbox-chain-fixtures.mjs
node scripts/sandbox-test-env.mjs
# 另一个终端，在服务就绪后
node scripts/verify-sandbox-chain.mjs
node scripts/verify-sandbox-agent-chain.mjs
node scripts/verify-sandbox-abnormal-chain.mjs
node scripts/verify-sandbox-cli-mcp.mjs
node scripts/verify-sandbox-mime.mjs
npm test
npm run typecheck
npm run cli:catalog:check
```

Linux 实际沙箱测试需要已安装并测量的 runsc profile，步骤见部署说明。普通未配置环境里的跳过不等于隔离通过。生产部署须使用 HTTPS/mTLS 和受保护的 token 文件，不能照搬本机显式 test-loopback 配置。

`scripts/verify-sandbox-live-text.mjs --live` 是显式付费 TEXT 验收，最多 8 次请求和 120 秒，仅复用已经配置的 MiniMax HTTPS 通道。`scripts/verify-sandbox-worker-recovery.mjs` 会对本轮隔离 worker 做真实强杀与恢复，执行前先看其 prepare-only/所有权检查；不要对用户开发服务或其它会话运行。

## 交付范围

本轮提供固定媒体检查及其可靠恢复和产品接入。任意 Shell/代码执行、浏览器自动化、持续在线云电脑、通用多智能体制作和跨镜创作质量闭环仍需后续实现。当前证据不支持宣称已经全面超过 Manus；尚未执行同条件任务成功率、质量、耗时和成本对照。
