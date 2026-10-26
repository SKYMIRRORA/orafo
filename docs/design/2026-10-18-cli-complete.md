# CLI 0.3.0 完整契约与文件调用

此为2026-10-18历史契约/验证记录。R-1018-14现行任务流程设计与新增实现看[2026-10-26接续](2026-10-26-cli-mcp-workflows.md)，不把本页旧费用/导出/工具数量描述当当前实现。

本轮将剩余接口的规范补到后端 OpenAPI，使 CLI、Node 客户端和 MCP 共用正式契约。按本轮开始时的实际源码重盘，有 54 个无完整规范操作和 1 个仅由 CLI 源码校正的操作，共 55 项；这些缺口已归入后端规范。并行新增的个人会话停止等接口也须通过相同门禁。上轮所列 48 项是当时的历史快照，不再代表当前缺口。

首次验收目录覆盖 **574 个已注册操作、534 条路径、1677 个 schema**，均来自后端 OpenAPI；后续并行新路由也进入同一正式目录，当前计数以目录生成检查的 `catalogInfo` 为准。2026-10-19 重新生成后的数字写在 [功能与进度](2026-10-19-features-and-progress.md) 第 11 节。runtime-supplement、route-supplement、undocumented 和 CLI schema 覆盖均须为零。路由存在、契约完整和一次真实业务执行成功是三项分别验证的事实。

## 统一契约与目录门禁

后端补齐了普通 runtime 方法、记忆、提示词、输入和尝试记录、配音及引用、实验与盲评、制作计划与输入、个人私有会话、资产使用、账单订单、支付回调、海报导出和 OpenAPI 自描述等契约。每项按实际 handler 描述路径/查询/请求头、正文媒体类型、业务必填、默认行为、成功状态与错误响应。JSON 请求提供具体示例；递归类型使用可闭合的引用，输出投影遵守公共 writer 的字段清理。

普通 `RuntimeCreateRun` 的可省略字段和预算默认行为已直接由后端 OpenAPI 表达。CLI 不再另读 Go 源码覆写 schema；完整 contextPolicy 和受保护图像准入继续使用各自严格规则。字段不再因 Go 非 omitempty 标签就被误写成必填，也不通过编造请求数据迎合错误规范。

`scripts/update-cli-catalog.mjs` 读取后端 OpenAPI，实际装配 Go Chi 路由树并双向核对。以下情况会阻断生成或一致性检查。

- 已注册 method/path 没有规范，或规范中存在未注册操作。
- 缺少声明的响应，正常操作没有成功响应，或路径参数仍需 CLI 自动推断。
- 规范、路由或运行时源码摘要变化而打包目录未更新。

目录读取离线完成。生成与 `--check` 需要 Go 工具链，但不会访问数据库、模型或支付服务。后端规范变化后运行 `npm.cmd run cli:catalog`，再运行 `npm.cmd run cli:catalog:check`。并行新增路由也遵守这一流程，不能继续自动填入无规范补项。

## CLI、SDK 与 MCP 的覆盖方式

`api call OPERATION_ID` 根据统一契约校验路径、查询、请求头及 JSON/multipart/二进制正文；不补默认值、不删除字段、不改写业务请求。便捷项目、节点、生成、等待和采用命令继续提供常用流程。完整覆盖由通用校验入口承接，不要求每个操作都有独立命令别名。`api request` 是显式原始入口，供核实过的其他版本或特殊调用使用。

MCP 维持五个工具。

| 工具 | 行为与边界 |
| --- | --- |
| orafo_operations | 离线分页发现全部目录操作 |
| orafo_operation_schema | 返回所选操作及引用 schema |
| orafo_read | 纯 GET JSON 只读，支持 path/query/headers/dryRun，不接受 output、不创建本机文件 |
| orafo_call | 按 operationId 校验调用，可写入平台及本机文件，可触发删除或付费生成 |
| orafo_request | 显式原始 HTTP 请求，保留同样的传输限制，跳过目录 schema 校验 |

call/request 支持 JSON body、multipart form/files、原始 bodyFile/contentType 三种正文形式，三者互斥。form/files 使用 name=value 数组；文件例子为 `file=@C:/work/project.zip`。output 指向父目录已存在的新文件，不覆盖文件或链接。所有路径位于 MCP 服务器机器，宿主另一台机器的本地路径不会自动转移。二进制以流写入临时文件，完整接收后原子落盘，结果只返回路径、字节数、媒体类型与 HTTP 状态。

dryRun 进行参数、契约和本地输入检查，不发 HTTP，也不创建输出文件；便捷 CLI 流程为读取真实能力、分支和版本可以先发 GET，但不会派发最终写入。MCP 初始化、每帧 1 MiB、最多 8 个在途调用、响应式 ping/取消与超额拒发均保留。取消 MCP HTTP 等待不会取消已接受的平台 Run，须通过原 Run 控制明确停止。

## 复核中修正的边界

| 问题 | 本轮处理 |
| --- | --- |
| 补项能发现操作却不能按正式 schema 调用 | 全部进入后端 OpenAPI；CLI/MCP 共用契约与媒体类型校验 |
| 只读工具增加 output 后仍声明 readOnlyHint | orafo_read 保持纯 GET JSON；文件下载交给明确声明写副作用的 call/request |
| output 直接保存控制 JSON，绕过凭据过滤 | 按普通响应检查 UTF-8、安全数字和大小后脱敏保存；凭据生命周期路径不能以附件头或错误媒体类型绕过 |
| 导出的项目 JSON 可能因通用脱敏损坏 | 明确 attachment 的 JSON 产物与二进制保留原始字节，支持再导入与摘要校验；产物内容按用户范围保管 |
| 新域未知写入丢失稳定身份 | 按明确路由保留个人 conversation/message/run/proposal、制作 request/plan、订单 requestKey/order、实验与提示词预览身份，不把任意 id 误当 Run |
| Windows 并发会话锁偶发 EPERM | 对 delete-pending 的 EPERM/EBUSY 按有界竞争处理，仍需真实取得排他锁，保留锁形状检查和超时 |
| 支付认证或业务租约被错误过滤 | 精确保护 X-Billing-Signature；编辑租约 proof.token 在相应路径保留，同值若也是账户或密码秘密则仍脱敏 |

支付回调按实际实现使用时间戳加原始请求字节的 HMAC；它独立于用户 session/bearer。无效签名返回 text/plain，领域错误返回结构化 JSON。规范不授权购买或入账。海报导出按实际 CheckProject 鉴权记录，不凭文档编造额外角色守卫；renderer、字体和像素限制继续在服务端检查。

## 验证与实际范围

新增契约进行源码字段、状态、默认值、示例、引用闭合、公共响应投影及路由一致性检查。CLI/MCP 针对本轮 55 项契约执行校验和 dry-run；这证明适配器可发现、构造和验证请求，不代表逐项执行生产写入。

CLI 与 MCP 两个真实子进程闭环最终一起通过，2/2，总计154.67秒（CLI135.75秒、MCP18.37秒，受本机并发校验负载影响）。MCP此前也分别通过41.39秒和45.77秒的独立运行。测试使用独立测试档和模拟供应商，覆盖协议握手、目录、新补读取接口、真实平台文字/图片生成、明确采用及文件传输，包含1024² PNG下载、ZIP导出与真实multipart重新导入。没有调用真实付费模型或真实支付；临时会话、令牌与文件已清理，带随机验收标记的自建项目保留。

最终`npm test`退出0：Node支持测试26项、CLI159通过/4跳过（共163，2项POSIX与2项opt-in）、前端70文件1187项，以及standalone studio脚本全部通过。上述2项opt-in已经独立运行且2/2通过。250个请求媒体schema（246个JSON正文）和1242处响应媒体schema完成编译与本地引用闭合检查；本轮55项逐项通过CLI和MCP规范校验及dry-run，错拼参数在HTTP前拒绝。

`go test ./internal/httpapi -count=1`整包、`go build ./...`、前端类型检查和生产构建通过。目录一致性检查通过，打包后在仓库外临时目录离线安装并验证版本、完整目录、原缺规范的账单dry-run和MCP文件契约，未发HTTP；可用`npm.cmd run cli:package:check`复验。包为0.3.0、204245字节、13个文件，尚未发布。详见[验证记录](../../evidence/cli-complete-20261018/verification.json)和[独立安装记录](../../evidence/cli-complete-20261018/package-verification.json)。生产构建仍有既有的大chunk提示。

首次全量 Go 扩展回归没有全绿：HTTP API整包通过，媒体包两项失败 `TestPictureMotionV5ScaleSharingPixelsAndWindows` 和 `TestPictureMotionV5ScaleSharingMixedAudioUnchanged` 当时均单独复现。本机FFmpeg8.1.2的动态尺寸scale→split→copy最小三帧图在尺寸变化时报-22；删除copy会改变26帧中24帧MD5，不能作为修复。原始诊断保留于[隔离记录](../../evidence/cli-audit-20261018/media-scale-isolation-20261018/isolation-report.json)。后续已修正动态尺寸组执行策略，两项在Windows和Linux实际通过，392个RGBA帧与独立参考完全一致，混合视频/音频+PTS摘要一致；完整复验范围与原始日志见[后续回归报告](../testing/2026-10-18-cli-media-regression.md)。不推断该问题为Windows独占或上游版本回归。

另有4项真实Canvas测试在首轮缺少`ORAFO_ARTBOARD_RENDERER_DIR`专用环境。后续已建立独占Linux renderer/PG/Temporal/S3环境，四项在专项和完整基线均实际通过、无跳过；三张真实PNG逐张查看，原尺寸、文字、回放、并发和取消断言保留。测试profile只存在于独立镜像，生产renderer配置未创建。首轮失败和后续环境修复分别保留，其他原件/付费门禁按实际执行记录报告。

## 保留的产品边界

完整契约覆盖不证明当前账户权限、供应商配置、方法可执行、renderer 或积分规则已就绪。首帧视频仍须现有且核实固定的引用，普通视频不能单独传 adaptive；生产目录缺 renderer-profile.json 仍应保留导出失败，测试专用副本按明确环境流程建立，不能用截图替代。MP4 不自行编造 render plan，生成积分扣除和 R1 后续排期保持现有边界。

浏览器小拍继续使用现有图片 runtime。CLI/MCP/SDK 可供自有 AI 代理接入，本轮没有将浏览器小拍改成任意 CLI 执行器。改动留在工作区供审阅，不据测试结果自动发布或提交。

实际操作见 [CLI 文档](../../packages/cli/README.md)和 [Agent 调用说明](../../packages/cli/agent-instructions.md)；旧 [0.2.0 复核](2026-10-18-cli-audit.md)保留为历史记录。
