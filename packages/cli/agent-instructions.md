通过本仓库 ORAFO CLI、stdio MCP 或 Node.js 客户端调用平台。发行号在 `packages/cli/src/version.mjs`，与仓库根 `VERSION` 相同，当前基线是 0.4.0，尚未打标签。从仓库根目录运行 `node packages/cli/bin/orafo.mjs`，需要 Node.js 22.13.0 或更新版本。包未发布到 npm，不使用远程 npx 包替代本地代码。浏览器小拍仍走现有图片 runtime，尚未全面接入 CLI/MCP。

先确认目标与契约，再构造请求。

```powershell
node packages/cli/bin/orafo.mjs --version
node packages/cli/bin/orafo.mjs generate image --help
node packages/cli/bin/orafo.mjs help api call
node packages/cli/bin/orafo.mjs auth status
node packages/cli/bin/orafo.mjs runtime capabilities
node packages/cli/bin/orafo.mjs operations list --search '所需能力关键词' --limit 20
node packages/cli/bin/orafo.mjs operations show 'EXACT_OPERATION_ID'
node packages/cli/bin/orafo.mjs schema show 'REFERENCED_SCHEMA_NAME'
node packages/cli/bin/orafo.mjs projects list
node packages/cli/bin/orafo.mjs projects get 'YOUR_PROJECT_UUID'
```

每条命令的 help 是参数依据。未知参数、错用其他命令的参数、冲突 ID 或重复单值参数会被拒绝。完整 `--data` 不接受零散生成参数覆盖；身份、项目或分支出现在多个允许来源时必须一致。不要靠修改参数拼写、换 ID 或删除版本条件绕过拒绝。

离线目录覆盖全部当前已注册 `/api/v1` 操作，统一来自后端 OpenAPI，没有 runtime/route 补项、undocumented 或 CLI schema 覆盖。目录含短剧知识库与社区。目录更新门禁用实际装配的 Chi 路由树双向核对，缺规范、虚构路由、不完整响应或推断路径参数都会拒绝打包；并行新增接口须重新生成并检查。当前精确数量读取 operations list --all 的 total 或生成脚本 catalogInfo。注册情况和 OpenAPI security 都不证明当前账户权限、模型可用、renderer、预算或积分限制已生效。社区非 GET 的 security 只有 sessionCookie：先 `auth login`，并确保该进程没有 `ORAFO_API_TOKEN`，否则客户端只发 Bearer，服务端会拒绝写入。社区媒体 GET 返回 png 或 mp4，用 output 保存，不要当成 JSON。

RuntimeCreateRun 的普通请求必填项与预算缺省行为已在后端统一表达。不要为旧反射规则编造 sessionId、prompt、skillRef 或预算；CLI/MCP 不另打 schema 补丁。contextPolicy 和受保护图像准入仍须各自完整、封闭的正文。

`operations list`、`schema list` 返回 items/total/offset/limit/nextOffset，默认每页 50，最大 1000。按 nextOffset 继续读取，或用 `--all`，不能将 all 与 limit/offset 混用。目录查询无需服务器、凭据或 Go；修改目录的 `npm.cmd run cli:catalog` 和一致性检查需要 Go。

`ORAFO_BASE_URL` 默认 http://127.0.0.1:8790。HTTP 默认只允许 localhost、127/8 和 ::1 回环地址，远程使用 HTTPS；有意使用局域网明文服务时显式设置 allow-insecure-http，或 ORAFO_CLI_ALLOW_INSECURE_HTTP=1。`ORAFO_API_TOKEN` 是平台个人中心签发的 Access key，有效期 30 天，受 read/write scope 与成员角色约束。凭据由私有环境或 auth login 会话提供，不写进命令参数、产物、日志或对话。Cookie 会话仅用于绑定服务，客户端自动处理 CSRF、不跟随重定向，并校验私有会话文件权限，包括 Windows ACL。CLI/MCP 隐藏账户凭据；租约回执 proof.token 是后续编辑所需业务证明，可在内存中使用，不发布到无关记录。

优先使用 `api call OPERATION_ID`。它按 bundled schema 用 Ajv 校验必填项、参数名、类型、枚举、格式和引用，不补默认值、不删字段、不改正文。`--path` 按契约保留大小写，例如 runID/projectID；query 与普通 header 分别传入。服务端继续校验业务、权限、版本和预算。`api request METHOD /path` 是明确的原始请求入口，供已经核实的其他服务版本或特殊请求使用；它不做目录 schema 校验，仍限制路径、认证与字节大小。当前目录内操作都应优先走校验入口；遇到 schema_unavailable 时检查版本与目录，不能据此猜正文。

```powershell
node packages/cli/bin/orafo.mjs api call get.runtime.runs.by-runID.events --path 'runID=YOUR_RUN_UUID' --query 'after=0'
node packages/cli/bin/orafo.mjs api request POST /runtime/runs --data '@run-request.json' --dry-run
```

JSON 使用 `--data @request.json` 或 `--data -`，正文不含 CLI 的 {ok,data} 外壳。合法 UTF-8 可带 BOM，输入最大 2 MiB、嵌套不超过 100 层；整数必须安全，ID 用字符串。一次仅一个 JSON 参数读 stdin。PowerShell 路径和 name=value 加引号，npm 脚本使用 npm.cmd，不更改系统执行策略。

写前可用 dry-run 审阅脱敏计划。通用 API 预览不发 HTTP；便捷生成、节点和候选流程可读取真实能力/身份/快照，最终写请求不会发出。预览不保留 revision，不保证后端接受，不与 wait 同用。

生成和编辑遵守以下顺序。

1. 选择用户实际要求的项目、分支、节点与素材，读取真实 ID、revision、采用状态和权限。便捷流程省略 branch 时读取并固定项目的实际默认分支；任务列表也按项目与该分支查询。原任务读/事件/输入/取消可附 project/branch 限定范围，范围不符会拒绝。
2. 先用 generate prepare 或 MCP工作流读入口核真实目标/能力与可报价的单步媒体预览，保存返回的原 request/runId。只用 live capabilities 中 available 的能力及允许参数；runtime run --data 和原始请求的完整正文仍由调用方按契约构造。普通Run已有服务端费用准入/预留与账本；CLI不自行扣费，后端原报价、批准与Meter规则决定预留和结算。预算字段、调用数或tokens不是价格批准或货币硬上限；本地quoteBinding:preview-only既不批准也不锁执行价。文字预览unsupported不等于免费，dry-run未请求报价明确标注。需要已审价格绑定时沿图片批次/提案等原服务端核价协议，不冒用普通Run。
3. 写前保存稳定 run/command/message/operation ID。需要跨进程恢复时显式传 run-id、command-id、message-id 或 projects create 的 operation-id。不要将自动生成 ID 的第二次调用当作重试。
4. 提交后查询同一个 runtime get/wait。wait 只发 GET；succeeded 才是成功，failed/cancelled 返回错误并退出 1，保留原 run 及恢复信息。needsAttention 表示按原任务状态继续处理。超时不取消任务，继续等待原 ID。
5. 写请求网络/响应中断、坏成功 JSON、服务端 5xx 或结果文件未交付时，保留原身份并检查 outcome。unknown_outcome 退出 3，不自动重发，先查原 run、input、command 或创建回执；projects receipt OPERATION_UUID 可查项目创建。单次 404 不能证明请求未到达；outcome:succeeded 也不能因本地交付失败重新生成。
6. 生成媒体先成为候选，只有用户授权采用后才 select。同节点 select 会清除其他采用状态。跨媒体或未知媒体类型替换需显式 replace-selected；尤其配音不能顺带清除原画面。确实需要该替换时先确认它属于用户当前授权范围。
7. 节点/候选便捷流程读取当前快照并附真实 revision。entities update 的 properties 参数及 data.properties 对现有值做顶层浅合并，嵌套值整体替换。需要完整替换 properties 时，明确用 commands send 提交原生 entity.update。通用命令提供 type/payload/scope/expectedRevisions，时间线还需有效 edit lease。冲突先重读，不盲目覆盖。
8. 删除、付费生成、采用与其他有后果的动作遵守用户授权范围与宿主工具的审批机制。CLI/MCP 可以真实写数据，不能因工具可调用就扩大授权。

```powershell
node packages/cli/bin/orafo.mjs generate image --project 'YOUR_PROJECT_UUID' --branch 'YOUR_BRANCH_UUID' --entity 'YOUR_SHOT_UUID' --run-id 'YOUR_STABLE_RUN_UUID' --prompt '用户授权的画面要求' --size 1024x1024 --dry-run
node packages/cli/bin/orafo.mjs runtime wait 'YOUR_RUN_UUID' --wait-timeout 120000 --poll-interval 1000
node packages/cli/bin/orafo.mjs runtime events 'YOUR_RUN_UUID' --after 0
node packages/cli/bin/orafo.mjs runtime inputs 'YOUR_RUN_UUID'
node packages/cli/bin/orafo.mjs runtime cancel 'YOUR_RUN_UUID' --message-id 'YOUR_STABLE_MESSAGE_UUID'
node packages/cli/bin/orafo.mjs candidates list --project 'YOUR_PROJECT_UUID' --entity 'YOUR_SHOT_UUID'
```

输出为 {ok:true,data} 或 {ok:false,error}。退出码 0 是命令完成，1 是服务错误或运行未成功，2 是用法/契约错误，3 是写入回执需要核实。queued/running/needsAttention/unknown 都不能向用户描述为已生成完成。

multipart 使用 form/file，原始上传块使用 body-file/content-type，JSON、multipart 与 raw body 每次选一种。文件字段、上传 session、分块编号与 SHA-256 以真实契约为准。原始文件由 Blob 提交，请求默认上限 256 MiB。普通响应默认最多 16 MiB，下载默认最多 2 GiB，可用 max-request-bytes/max-response-bytes/max-download-bytes 分别调整。下载用 output 指向父目录已存在的新文件，流式保存，失败清理未完成文件，不覆盖已有文件或链接。文件操作从开始就指定 output，不把二进制当作 JSON。

普通 JSON 控制响应写入 output 前执行正常响应的 UTF-8、安全数字、大小检查及凭据脱敏。二进制和明确 Content-Disposition:attachment 的 JSON 产物保留原字节，以支持再导入和摘要。认证、邀请、工作区切换等凭据生命周期路径始终按 JSON 控制响应处理，附件头也不能绕过。支付回调 X-Billing-Signature 是短时认证证明，按秘密传入，不发布到对话或产物。

MCP 使用 Node 及 CLI 的绝对路径，参数 mcp，私有环境提供认证。先 initialize，再 notifications/initialized，宿主 SDK 通常代办。支持 2025-11-25/2025-06-18，stdout 仅逐行 JSON-RPC。默认最多 8 个在途工具调用、每帧最多 1 MiB；超额在 HTTP 前拒绝，ping/取消不被慢请求阻塞。

| 工具 | 选择方式 |
| --- | --- |
| orafo_operations | 离线发现，支持tag，默认50/最多200，用offset/nextOffset翻页 |
| orafo_operation_schema | 读取契约；显式view=compact/references避免一次大闭包，旧完整模式保留 |
| orafo_schema | 按name读取一个schema，继续沿其引用核对 |
| orafo_workflows | 离线列共同命令、参数类型和必须预先保存的稳定身份 |
| orafo_workflow_read | command/arguments/options，读工作流或generate prepare，不生成、不采用 |
| orafo_workflow_write | 明确原Run/message/command/operation UUID；command还需correlation UUID。使用与CLI相同的scope与契约校验 |
| orafo_read | 纯 GET JSON 只读，传 path/query/headers/dryRun；不支持 output |
| orafo_call | 优先使用，传 operationId/pathParameters/query/headers/body，校验 JSON/multipart/二进制契约，支持文件输出 |
| orafo_request | 经过明确核实后的原始 HTTP 请求，传 method/path/query/headers/body，支持同样的文件传输字段 |

MCP call/request 还接收 form/files/bodyFile/contentType/output/dryRun。form/files 是 name=value 字符串数组，files 的例子为 file=@C:/work/project.zip；JSON body、multipart form/files、bodyFile 三选一。bodyFile 发送原始字节，contentType 默认 application/octet-stream。全部文件路径位于 MCP 服务器机器，远程宿主的本地路径不会自动传过去。下载返回路径、字节数、类型与状态，二进制不进入 JSON-RPC。dryRun 可检查输入文件，既不发 HTTP，也不创建输出文件。

MCP call/request 可写本机文件、写入平台、删除和生成，宿主应按工具注解呈现；纯只读查询选择 orafo_read。notifications/cancelled 只停止该 HTTP 等待，不取消已接受的平台 run。取消 MCP 后仍查原 run，需要停止平台任务时明确提交该 run 的 cancel input。未知写入还应保留个人会话/消息/Run、制作请求/计划、订单请求号/订单及实验的原身份，按对应读接口核对，不换 ID 重发。

Node 代理可导入 packages/cli/src/client.mjs 的 createClient，调用 client.request(method,path,{body,query,signal})；需要 Cookie 时显式 readSession 后传 session。目录提供 findOperation/listOperations/collectOperationSchemas/schemaRegistry。SDK 返回原始服务端数据，展示前可用 client.sanitizeResult(value,path)，保留对应编辑租约 proof.token 并隐藏账户凭据。共享客户端约束目标路径、超时和大小，不自动重发写请求。

以下产品边界继续适用。

- 已固定 referenceInputs 的图片/视频快捷请求还需显式给出 expected-reference-model 与 expected-brief-digest。先核对 GET /runtime/reference-inputs 返回的引用、target、模型和 brief 证明，再原样传入其中的 64 字符小写十六进制 SHA-256 摘要；不自动刷新、重新绑定或编造证明。
- 首帧视频仅用已有、核实且固定的引用。普通视频不能单独传 adaptive，不为绕过拒绝创建 reference.bind。本轮没有证明真实首帧视频链路已经交付。
- 图文导出依赖真实 renderer。缺少 renderer-profile.json 时保留失败，不生成配置、不用截图或替代图冒充。
- 当前平台已有时间线、固定RenderPlan、受限MP4及SRT导出链；仍不能自行编译或拼猜计划，或把通用render接口存在当成全部交付链已接通。沿当前API合同、真实快照、原固定计划/导出ID与实际回执处理，未知结果查原ID，不重导出。本CLI批次没有增加高级成片编排器，适配层测试不当当前账户成片或商业质量验收。
- 参数、模型、采用结果、实际文件和费用均根据服务端事实；目录覆盖率不能替代真实可用性验证。

任务历史不能只看第一屏：runtime list默认保nextCursor，显式all在同一project/branch按100页/10000条/16MiB上限读取。超限、错scope、重复Run或循环游标拒绝，不据此断言原任务不存在。Run成功回执必须含原id及已指定scope；缺失或错身份按原ID核对，不能合成成功。MCP恢复用orafo_workflow_read的command=runtime wait、arguments=[原runId]、options.project/branch=原范围；工作流JSON参数直接给值，不给@file/-，文件传输仍用原call/request。取消等待不取消平台Run。

stdio与HTTP /mcp、个人助手、小拍和专业岗保留各自授权/报价/来源/原ID协议。专业岗需要真实developer会话，owner或write Access key不能替代。

完整任务先用workflows list/show发现共享命令。跨进程恢复用tasks prepare保存完整原request、稳定intent/Run UUID与摘要，明确submit前核expected-request-digest。首次发送标记持久化后永不自动重POST；崩溃、unknown或GET not_found都只查原Run。账号、工作室、origin或scope变化不能读取旧意图，不恢复批准。目录由进程启动配置，MCP工具不能覆盖intent-dir。

同卡普通2–4图用image-batches prepare/submit/get，沿完整ExpectedQuote与原child IDs；accepted只代表准入。专业岗用developer-media policy/prepare/get/admit/run，get返回原可admit计划，不切generic Run绕门。上传用uploads upload/resume --source-file，保原upload UUID和原文件SHA，丢响应先get再明确resume；完成仍是未采用候选。下载/导出显式新output，核原Asset长度与SHA；exports plan/create/get沿原版本2–6和planDigest，字幕仅2–5。exports project取当前一致快照。所有本机写入与文件读入口归MCP workflow_write。

SSE使用events read的有限条数和时间窗；项目cursor保int64字符串，协作snapshot不冒历史游标。原api call/request可给event-limit/event-duration-ms；MCP read/call/request可给eventStream对象。原事件窗口结束不代表完整历史，取消不重连、不取消平台Run。本批设计与验证见docs/design/2026-10-26-cli-mcp-workflows.md。

