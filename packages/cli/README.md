ORAFO CLI 的发行号在 `src/version.mjs`，与仓库根 `VERSION` 相同，当前基线是 0.4.0，尚未打标签。它提供命令行、Node.js 客户端和 stdio MCP 三个入口，供 Claude、Codex、自有代理及其他 AI 工具调用同一个 ORAFO 平台。项目、素材、生成、编辑和采用经过平台认证、权限与版本校验。普通生成已有服务端费用准入/预留与账本；请求预算、模型可用性和实际费用要分别核实。CLI不自行扣费，后端原报价、批准与Meter规则决定预留和结算；budget、调用数和tokens都不能当作价格批准或货币硬保证。普通Run的报价预览既不批准也不锁定执行价。现行任务流程与未接边界见 [R-1018-14 设计](../../docs/design/2026-10-26-cli-mcp-workflows.md)。2026-10-18 的 [CLI 0.3.0](../../docs/design/2026-10-18-cli-complete.md)保留为历史契约记录，文件名不随这次发行号改。

需要 Node.js 22.13.0 或更新版本，以及可访问的 ORAFO Go 后端。包随本仓库提供，尚未发布到 npm。以下命令从仓库根目录执行，ID 和文件路径均替换为实际值。

```powershell
node packages/cli/bin/orafo.mjs --version
node packages/cli/bin/orafo.mjs --help --pretty
node packages/cli/bin/orafo.mjs generate image --help
node packages/cli/bin/orafo.mjs help api call
npm.cmd run test:cli
npm.cmd run cli:catalog -- --check
```

每条命令的 `--help` 列出它支持的参数、位置参数、布尔参数与可重复参数。未知选项、错用其他命令的选项、冲突 ID 和重复单值选项会在写请求前拒绝。完整 `--data` 正文不能再被零散生成参数覆盖；需要修改时直接修改 JSON。

| 用途 | 入口 |
| --- | --- |
| 离线目录与 schema | `operations list/show`、`schema list/show` |
| 当前服务能力 | `runtime capabilities/tools/skills/usage` |
| 项目与节点 | `projects list/create/get/receipt`、`entities list/get/create/update` |
| 生成 | `generate text/image/video/speech`；`audio`、`tts` 为 speech 别名 |
| 生成前准备 | `generate prepare image --project ID --prompt TEXT`，返回原请求与报价预览，不创建 Run |
| 原任务管理 | `runtime run/list/get/events/inputs/attempts/input/cancel/wait` |
| 候选与项目命令 | `candidates list/select/clear`、`commands send` |
| 通用 API | `api call` 按 operationId 校验调用；`api request` 为显式原始请求 |
| 外部 AI 与自有代理 | shell CLI、`mcp`、Node.js 客户端 |

离线目录覆盖全部当前已注册的 `/api/v1` 操作，统一来自后端 OpenAPI，包含普通 runtime、提示词、方法、记忆、实验、制作计划、个人会话、短剧知识库、社区、资产、订单和导出。没有 runtime/route 补项、undocumented 操作或 CLI 私有 schema 覆盖。`operations list --all` 的 total 和目录生成脚本输出的 catalogInfo 是当前统计依据；并行新增接口须重新生成后才能交付。社区非 GET 拒绝 Access key，须用 `auth login` 的 Cookie 会话，并且同一次请求不能带 `ORAFO_API_TOKEN`。社区展示文件下载使用 `output`，成功类型为 `image/png` 或 `video/mp4`。

目录更新采用严格门禁。脚本通过实际装配后的 Go Chi 路由树核对双向一致性，拒绝缺规范的已注册操作、无真实路由的规范项、不完整响应以及自动推断的路径参数。参数、JSON/multipart/二进制正文和响应契约由后端维护。路由与规范齐全不证明账户有权调用、供应商已配置、方法可执行、renderer 可用或积分限制已生效。

普通 Run 的 RuntimeCreateRun 必填项与预算默认行为已在后端 OpenAPI 统一表达。普通请求可省略对应默认字段，无需为旧反射规则编造 sessionId、prompt、skillRef 或预算；contextPolicy 和受保护图像准入仍要求各自完整、封闭的正文。CLI 和 MCP 使用同一份后端契约校验，不再另做源码覆盖。

```powershell
node packages/cli/bin/orafo.mjs operations list --search 'runtime runs' --limit 20
node packages/cli/bin/orafo.mjs operations list --limit 50 --offset 50
node packages/cli/bin/orafo.mjs operations list --all
node packages/cli/bin/orafo.mjs operations show get.runtime.runs.by-runID.events --pretty
node packages/cli/bin/orafo.mjs schema list --search RuntimeInput
node packages/cli/bin/orafo.mjs schema show RuntimeInput --pretty
```

`operations list`、`schema list` 默认每页 50 项，返回 `items`、`total`、`offset`、`limit`、`nextOffset`。用 `--offset` 翻页，单页上限 1000；`--all` 取全量，不能与 limit/offset 同用。目录查询无需服务器或凭据。后端契约或路由变化后运行 `npm.cmd run cli:catalog`，再用 `--check` 验证。更新与检查需要 Go 工具链，使用已打包目录无需 Go。

`runtime list` 是服务端原任务游标分页，与离线目录分页不同。默认只取一页并保留 `nextCursor`；传 `--cursor CURSOR --limit 50` 继续原范围，或用 `--all --limit 100` 汇总。分支只固定一次，最多 100 页、10000 条、16 MiB；遇到超限、循环 cursor、重复 Run 或越界 scope 明确失败，不把截断列表描述为全部历史。

### 先准备原请求，再明确提交

```powershell
node packages/cli/bin/orafo.mjs generate prepare image --project 'PROJECT_UUID' --branch 'BRANCH_UUID' --run-id 'STABLE_RUN_UUID' --prompt '本次明确要求的画面' --size 1024x1024 --pretty
# 将输出 data.request 原样保存为 UTF-8 request.json；不要把整个 {ok,data} 外壳作为 Run 正文
node packages/cli/bin/orafo.mjs runtime run --data '@request.json' --wait
node packages/cli/bin/orafo.mjs runtime list --project 'PROJECT_UUID' --branch 'BRANCH_UUID' --all
```

准备会读取项目/分支/目标、live 能力和已固定引用。可等价映射的单步媒体请求取得真实 `/billing/quote` 预览；文字报价未支持时标明 unsupported，仍可能收费；`--dry-run` 标明未取价。专用 method、多步或无法等价报价的请求拒绝猜价，仍可按其原领域协议处理。结果保留 `request`、`runId`、`scope`、`quoteBinding:preview-only` 和恢复方式，没有创建 Run、预留费用、采用候选或写本机文件。

普通 Run 不接受 expectedQuote，本预览不是报价批准令牌。明确要求固定已审价格时，使用已有图片批次/提案等服务端核价协议，不能假称本地预览提供同样保证。调用者负责首次 POST 前保存原 request 与身份；客户端跨进程意图库尚未实现。提交回执缺少原 id、状态或请求 scope 时按 unknown 核对原 ID，不重派。既有直接 `generate` 命令保持兼容。

默认服务为 `http://127.0.0.1:8790`，可设 `ORAFO_BASE_URL` 或 `--base-url`，接受服务 origin 或其 `/api/v1` 前缀。HTTP 默认只允许 localhost、127/8 和 ::1 回环地址，远程服务使用 HTTPS；有意连接局域网明文服务时，显式设置 `--allow-insecure-http` 或 `ORAFO_CLI_ALLOW_INSECURE_HTTP=1`。`ORAFO_API_TOKEN` 使用平台个人中心签发的 Access key，有效期 30 天，按 read/write scope 与成员角色授权；生成和编辑需要 write。优先从私有进程环境提供凭据。

```powershell
$env:ORAFO_BASE_URL = 'http://127.0.0.1:8790'
$env:ORAFO_API_TOKEN = [System.Net.NetworkCredential]::new('', (Read-Host '平台 Access key' -AsSecureString)).Password
node packages/cli/bin/orafo.mjs auth status
```

也可用 `auth login` 保存 Cookie 会话。默认文件为用户主目录的 `.orafo/session.json`，可用 `ORAFO_SESSION_FILE` 或 `--session-file` 更改。客户端检查会话文件类型、大小及私有访问权限，Windows 使用原生 ACL，其他系统检查所有者与权限。权限不安全的文件会被拒绝。Cookie 仅用于保存时绑定的服务，写请求的 CSRF 自动处理；请求不跟随重定向。

```powershell
$env:ORAFO_LOGIN_NAME = Read-Host '账户名'
$env:ORAFO_LOGIN_PASSWORD = [System.Net.NetworkCredential]::new('', (Read-Host '密码' -AsSecureString)).Password
node packages/cli/bin/orafo.mjs auth login
Remove-Item Env:\ORAFO_LOGIN_PASSWORD
node packages/cli/bin/orafo.mjs auth logout
```

登录也接受 `--data @credentials.json` 或 `--data -`，正文为 name/password，可选 workspaceId。注销会清理对应本地会话，并尝试注销服务器会话。环境中的 Access key 仍优先使用，需在平台单独撤销。CLI/MCP 隐藏认证凭据；编辑租约回执中的业务 `proof.token` 保留，供后续命令使用。

JSON 可用 `--data @request.json`、`--data -` 或内联参数输入，内容直接作为请求正文，不含 CLI 的 `{ok,data}` 外壳。输入上限 **2 MiB**，必须是合法 UTF-8，可带 BOM；拒绝超过 100 层的嵌套和不安全整数。一次命令只允许一个 JSON 参数读取 stdin。Windows 优先使用 UTF-8 文件或 stdin，路径和 `name=value` 加引号。

```powershell
node packages/cli/bin/orafo.mjs projects create --data '@project-request.json'
Get-Content -Raw -Encoding utf8 -LiteralPath '.\run-request.json' | node packages/cli/bin/orafo.mjs runtime run --data -
node packages/cli/bin/orafo.mjs api call get.runtime.runs.by-runID.events --path 'runID=YOUR_RUN_UUID' --query 'after=0'
```

`api call` 使用 Ajv 校验所选契约的必填参数、参数名、类型、枚举、格式和引用 schema，并编码填入路径参数。它不补默认值、不删除字段、不改变提交正文。参数名保留原大小写，例如 runID、projectID。完整业务语义、权限、并发与预算仍由后端校验。调用前可用 `operations show` 查看 parameters/requestBody/responses，并用 `schema show` 查看引用。

`api request METHOD /path` 跳过目录契约校验，供已经核实的其他服务版本或特殊原始请求使用。当前目录内操作均可优先选择 `api call`。原始入口仍受客户端认证、路径、请求大小和响应限制约束。path 不能包含其他服务器、内嵌 query/fragment、控制字符或路径跳转；query 使用 `--query name=value`。普通请求头使用 `--header name=value`，认证与传输保留头不能覆盖。

写入前可加 `--dry-run` 查看脱敏后的方法、路径、正文与请求计划。通用 API 的预览不发 HTTP；生成、节点和候选等便捷流程可能读取当前能力、身份与快照，以得到真实 scope/revision，最终写请求不会发送。预览不证明后端会接受请求，也不会预留版本或生成资源。dry-run 不能与 wait 同用。

```powershell
node packages/cli/bin/orafo.mjs generate image --project 'YOUR_PROJECT_UUID' --entity 'YOUR_SHOT_UUID' --run-id 'YOUR_RUN_UUID' --prompt '夜色里的港口' --size 1024x1024 --dry-run
node packages/cli/bin/orafo.mjs api request POST /runtime/runs --data '@run-request.json' --dry-run
```

导入使用 multipart；`--form`、`--file` 可重复，文件字段名按契约填写，客户端生成 boundary。分块上传的 `--body-file` 使用文件 Blob 提交原始字节，须遵守真实 upload session 的分块大小、编号、哈希与完成流程。

```powershell
node packages/cli/bin/orafo.mjs api call post.projects.import --form 'name=导入副本' --file 'file=@C:\work\project.zip' --header 'Idempotency-Key=YOUR_STABLE_IMPORT_UUID'
$partSha = (Get-FileHash -LiteralPath '.\chunk-000.bin' -Algorithm SHA256).Hash.ToLowerInvariant()
node packages/cli/bin/orafo.mjs api call put.uploads.by-uploadID.parts.by-part --path 'uploadID=YOUR_UPLOAD_UUID' --path 'part=0' --query "sha256=$partSha" --body-file '.\chunk-000.bin' --content-type 'application/octet-stream'
node packages/cli/bin/orafo.mjs api call get.projects.by-projectID.export --path 'projectID=YOUR_PROJECT_UUID' --query 'format=zip' --output 'C:\work\exports\project-new.zip'
```

JSON、multipart、raw body 每次只选一种。请求体默认上限 **256 MiB**。普通响应默认上限 **16 MiB**；下载默认上限 **2 GiB**，通过流写临时文件，完整接收后保存，失败会清理未完成文件。下载目标的父目录须存在，目标必须是新文件，已有文件或链接会在派发前拒绝。纯文件契约的校验调用需要先给 output。CLI 可用 `--max-request-bytes`、`--max-response-bytes`、`--max-download-bytes` 调整各自上限，`--timeout-ms` 默认 30000；后端自身的限制仍适用。

二进制文件及明确带 `Content-Disposition: attachment` 的 JSON 产物保留原始字节，供项目再导入和摘要校验。普通 JSON 控制响应写入 output 前，会执行 UTF-8、安全数字、大小检查与凭据脱敏；保存后的 bytes 是实际脱敏文件长度。认证、邀请和工作区切换等凭据生命周期路径始终执行控制响应策略，不能用附件声明绕过。原始产物中的作者内容应按用户要求保管。

生成前先读 `runtime capabilities`，确认能力 available、参数范围和目标。便捷生成会读取 live capabilities。省略 branch 时，会从项目快照读取并固定实际默认分支；任务列表也按项目与该分支查询。需要固定另一分支时显式给出 branch。已有原 run 的读取、事件、输入和取消，可附 project/branch 防止跨范围操作。

```powershell
node packages/cli/bin/orafo.mjs runtime capabilities --pretty
node packages/cli/bin/orafo.mjs projects list
node packages/cli/bin/orafo.mjs entities list --project 'YOUR_PROJECT_UUID'
$runId = [guid]::NewGuid().ToString()
node packages/cli/bin/orafo.mjs generate image --project 'YOUR_PROJECT_UUID' --branch 'YOUR_BRANCH_UUID' --entity 'YOUR_SHOT_UUID' --run-id $runId --prompt '夜色里的港口，远处有一盏灯' --size 1024x1024 --wait --wait-timeout 120000 --poll-interval 1000
node packages/cli/bin/orafo.mjs generate text --project 'YOUR_PROJECT_UUID' --prompt '为港口场景写三句开场白' --wait
node packages/cli/bin/orafo.mjs generate speech --project 'YOUR_PROJECT_UUID' --entity 'YOUR_SHOT_UUID' --text '夜色里的港口。' --language Chinese --wait
node packages/cli/bin/orafo.mjs generate video --project 'YOUR_PROJECT_UUID' --entity 'YOUR_SHOT_UUID' --prompt '港口镜头缓慢前推' --duration-seconds 4 --ratio '16:9' --resolution 768P --wait
```

语音正文 1–600 字符，voice 可覆盖 live capability 的默认声线。图片参考使用 `--reference-asset-ids @asset-ids.json`。已有固定引用的图片/视频请求使用 `--reference-inputs @reference-inputs.json`，同时显式提供 `--expected-reference-model` 与 `--expected-brief-digest`。先核对 `GET /runtime/reference-inputs` 返回的 target、模型和 brief 证明，原样使用其 64 字符小写十六进制 SHA-256 摘要；快捷命令不会刷新引用、重新绑定或编造证明。预算可通过 `--budget @budget.json` 或帮助列出的 max-* 控制传入；图像编辑走自己的固定配方，不接受混入预算覆盖。完整 `runtime run --data` 正文由调用方按契约构造。没有通用 model 选项。

`runtime wait` 只发 GET。succeeded 返回完成；failed/cancelled 返回错误并退出 **1**，保留原 run 和恢复信息。暂停、待输入、待审批、外部等待或中断返回 `needsAttention: true`。等待超时不取消任务，可继续查询同一个 ID。实际取消须提交 `runtime cancel`，它读取当前 planRevision，并使用稳定 messageId 提交原任务输入。

```powershell
node packages/cli/bin/orafo.mjs runtime wait 'YOUR_RUN_UUID' --wait-timeout 120000
node packages/cli/bin/orafo.mjs runtime get 'YOUR_RUN_UUID'
node packages/cli/bin/orafo.mjs runtime events 'YOUR_RUN_UUID' --after 0
node packages/cli/bin/orafo.mjs runtime cancel 'YOUR_RUN_UUID' --message-id 'YOUR_STABLE_MESSAGE_UUID'
node packages/cli/bin/orafo.mjs candidates list --project 'YOUR_PROJECT_UUID' --entity 'YOUR_SHOT_UUID'
node packages/cli/bin/orafo.mjs candidates select 'YOUR_TAKE_UUID' --project 'YOUR_PROJECT_UUID'
node packages/cli/bin/orafo.mjs entities update --project 'YOUR_PROJECT_UUID' --entity 'YOUR_SHOT_UUID' --properties '@properties-patch.json'
node packages/cli/bin/orafo.mjs commands send --project 'YOUR_PROJECT_UUID' --data '@command.json'
```

生成媒体先成为候选，采用是独立写操作。select 可能清除同节点其他候选的采用状态；跨媒体或未知媒体类型替换会被拒绝。只有明确要替换原已采用内容时，使用 `--replace-selected`，例如用配音覆盖已采用画面前须明确这个后果。

节点和候选便捷流程读取当前快照并携带真实 revision。`entities update --properties` 和 data.properties 都对现有 properties 做一层浅合并，保留其他顶层字段；嵌套值整体替换。需要原生整体替换语义时，通过 `commands send` 明确提交 `entity.update`。通用命令需提供 type、payload、scope、expectedRevisions，时间线写入还需有效 edit lease。版本冲突先重读，不自动覆盖或重发。

CLI 输出为一行 `{ok:true,data}` 或 `{ok:false,error}`，pretty 仅改变缩进。退出码 0 表示命令完成，1 表示服务错误或运行未成功，2 表示参数/契约错误，3 表示写入回执需要核实。queued、running、needsAttention 和 unknown 都不能描述为生成成功。

写请求网络/响应中断、坏成功 JSON、服务端 5xx 或结果文件未能完整交付时，须读取 error.outcome 与原身份。`unknown_outcome` 不会自动重发；先查原 run/message/command/operation 的回执。个人消息还保留原 conversation/message/run 身份，制作计划保留 request/plan 身份，订单保留 requestKey/order 身份。项目创建可用 `projects receipt OPERATION_UUID`。保留同一个 ID 和原正文；单次 404 不能证明在途请求没有到达。`outcome: succeeded` 表示已知服务端完成，也不能因本地文件失败再次派发写入。

stdio MCP 使用 Node 和 CLI 的绝对路径启动，参数为 mcp，凭据放在宿主的私有环境配置。外层配置结构以宿主客户端为准。

```json
{
  "command": "C:\\Program Files\\nodejs\\node.exe",
  "args": ["C:\\Users\\qianye\\Documents\\ChatGPT\\orafo\\packages\\cli\\bin\\orafo.mjs", "mcp"],
  "env": {
    "ORAFO_BASE_URL": "http://127.0.0.1:8790",
    "ORAFO_API_TOKEN": "YOUR_ORAFO_PLATFORM_ACCESS_KEY"
  }
}
```

| MCP 工具 | 行为 |
| --- | --- |
| orafo_operations | 离线搜索；search/method/tag/limit/offset，默认 50，最多 200，返回 nextOffset |
| orafo_operation_schema | 按 operationId 返回契约；view=compact/references 可减少一次闭包输出，默认兼容旧完整模式 |
| orafo_schema | 按 name 读取一个原 schema，不一次展开全部引用 |
| orafo_workflows | 离线发现共同工作流、参数类型和写入所需稳定身份 |
| orafo_workflow_read | `command`、`arguments`、结构化 `options`；只读工作流及生成准备，不提交生成 |
| orafo_workflow_write | 同一工作流实现；写前必须提供原 Run/message/command/operation UUID，命令另需 correlation UUID |
| orafo_read | 纯 GET JSON 只读；接收 path/query/headers/dryRun，不接受 output，不写本机文件 |
| orafo_call | 按 operationId 校验调用；支持 JSON、multipart、原始字节和文件输出 |
| orafo_request | 明确的原始 HTTP 请求；支持与 call 相同的文件传输字段，跳过目录 schema 校验 |

`orafo_call` 的基本字段是 operationId/pathParameters/query/headers/body，`orafo_request` 使用 method/path/query/headers/body。两者均支持 form、files、bodyFile、contentType、output、dryRun。form/files 是 name=value 字符串数组，文件写作 `file=@C:/work/project.zip`；JSON body、multipart form/files、bodyFile 三选一。bodyFile 表示原始文件字节，contentType 默认 application/octet-stream。输入与输出路径均指 **MCP 服务器所在机器**，不能直接使用另一台宿主机器的路径。output 流式保存后只返回文件路径、字节数、类型与状态，二进制不会塞入 JSON-RPC。dryRun 检查本地输入并预览，不发 HTTP、不创建输出文件。

工作流示例为 `orafo_workflow_read` 的 `{ "command":"generate prepare", "arguments":["image"], "options":{"project":"PROJECT_UUID","prompt":"明确画面要求","run-id":"STABLE_RUN_UUID"} }`。保存返回的 request 后，用 `orafo_workflow_write` 的 `{ "command":"runtime run", "options":{"data":原request对象} }` 明确提交。恢复用 read 工具的 `{ "command":"runtime wait", "arguments":["原RUN_UUID"], "options":{"project":"原PROJECT_UUID","branch":"原BRANCH_UUID"} }`，不能换新 ID。

工作流 options 的 data/budget/properties/引用等 JSON 参数直接传对象或数组，不传 `@file` 或 `-`。工作流不接受 auth、api、mcp、任意 shell 或覆盖服务/凭据的全局 flags。读工具的报价 POST 仅计算预览，不派发模型；写工具可触发费用/采用，必须属于用户授权。MCP取消只停止等待，平台任务继续沿原 ID 核对。HTTP `/mcp` 仍是服务端既有工具集，与本 stdio 九工具分别验证；浏览器小拍继续原专用提案与准入。

Node 调用者也可复用相同工作流，而非重写 HTTP 编排：

```js
import { createClient } from '@orafo/cli';
import { executeCreativeWorkflow } from '@orafo/cli/workflow-client';
const client = createClient({ baseUrl: process.env.ORAFO_BASE_URL, token: process.env.ORAFO_API_TOKEN });
const result = await executeCreativeWorkflow(['runtime', 'list'], {
  client,
  options: { project: projectId, branch: branchId, all: true },
  readJSON: async value => value,
});
// 对外展示前仍使用 client.sanitizeResult(result.data, '')，不要公开账号凭据。
```

共享执行器自动套用原契约与取消范围。SDK 的结构化 JSON 参数搭配 `readJSON` 原值返回；CLI 的文件/stdin解析由 CLI 自己处理。复用预包装客户端时 dryRun 只能加强，父/子取消信号共同有效；不会因包装层级失去无派发限制。

下面是 `orafo_call` 的 arguments 示例，外层 tools/call 由宿主提供。

```json
{
  "operationId": "post.projects.import",
  "form": ["name=导入副本"],
  "files": ["file=@C:/work/project.zip"],
  "headers": {"Idempotency-Key": "YOUR_STABLE_IMPORT_UUID"},
  "dryRun": true
}
```

```json
{
  "operationId": "get.assets.by-assetID.file",
  "pathParameters": {"assetID": "YOUR_ASSET_UUID"},
  "output": "C:/work/exports/new-image.png"
}
```

MCP 先完成 initialize，再发 `notifications/initialized`，宿主 SDK 通常代办。支持协议 2025-11-25 和 2025-06-18；stdout 只输出逐行 JSON-RPC，启动错误写 stderr。默认最多 8 个在途工具调用，单帧上限 1 MiB；超额调用在 HTTP 发送前拒绝，等待中的调用不阻塞 ping 与取消。

MCP `notifications/cancelled` 中止对应 HTTP 等待，不会取消已接受的平台 run。查询原 run，再按需要明确提交其 cancel input。取消、断连和未知结果都不能当作平台任务已停止。orafo_call/request 的写入、删除与生成能力由工具注解明确呈现，用户授权和宿主审批仍适用。

Node.js 客户端可在本仓库直接导入；它保留原始服务端数据，应用自行决定哪些信息可展示。

```javascript
import { createClient } from './packages/cli/src/client.mjs';
import { findOperation, collectOperationSchemas } from './packages/cli/src/catalog.mjs';

const client = createClient({
  baseUrl: process.env.ORAFO_BASE_URL,
  token: process.env.ORAFO_API_TOKEN,
  timeoutMs: 30_000,
});
const capabilities = await client.request('GET', '/runtime/capabilities');
const operation = findOperation('post.runtime.runs');
const schemas = collectOperationSchemas(operation);
// 按 operation、schemas 和 live capabilities 构造真实正文，再提交。
// const result = await client.request('POST', operation.path, { body, signal });
// const file = await client.request('GET', '/projects/PROJECT_UUID/export', {
//   query: { format: 'zip' }, output: 'C:/work/exports/new-project.zip',
// });
console.log({ capabilities, operationId: operation.operationId });
```

SDK 支持 body/query/headers/FormData/rawBody/contentType/output/dryRun/signal，以及可配置的请求、响应和下载上限。Cookie 会话需显式 `readSession()` 后传入 `createClient({session})`。展示响应可调用 `client.sanitizeResult(value, path)`，它隐藏账户凭据并保留明确租约路径中的 proof.token。包的 workspace 名为 `@orafo/cli`，另有 `@orafo/cli/catalog`、`@orafo/cli/workflows`、`@orafo/cli/contracts`、`@orafo/cli/commands` 和 `@orafo/cli/mcp` 导出。

当前产品边界仍适用。首帧视频需要已有、核实且固定的 referenceInputs，普通视频不能单独发送 adaptive。图文导出需要真实可用的 renderer，缺少 renderer-profile.json 时保留失败。时间线的固定 render plan 与 MP4 交付沿平台原接口，不能自行拼接计划。浏览器小拍继续原专用提案与准入；外部 AI 工具可使用这些 CLI、SDK 和 stdio MCP 入口。

将 [agent-instructions.md](./agent-instructions.md) 加入 AI 工具的项目说明，可统一发现、范围、恢复和采用约定。

### 完整任务与交付

`workflows list --all` 和 MCP `orafo_workflows` 来自同一命令表，提供参数类型、稳定身份和副作用。`workflows show "tasks submit"` 查看一条任务，`workflows coverage` 核对全部原 HTTP 操作与 CLI/MCP 的映射。目录反映合同；当前权限、模型配置和版本仍按实际服务回执核验。SDK 的 `executeCreativeWorkflow(args, {client, options})` 可直接接 JSON 对象，无需自定义 parser。

本机持久任务使用 `tasks prepare/submit/inspect/recover/list`。先把 `generate prepare` 返回的 `request` 交给 `tasks prepare --intent-id UUID --data JSON`，保存原 Run 身份与请求摘要；用户明确决定提交后，再用 `tasks submit INTENT_UUID --expected-request-digest SHA256`。`tasks recover INTENT_UUID [--wait]` 只查原 Run，不重新 POST；服务器没找到原 Run 也不会自动重发。首次发送前先落盘发送标记，多进程只允许一个进程发送；崩溃后标记仍在时只读恢复。

意图默认存入当前系统用户的 `~/.orafo/intents`，绑定服务地址、fresh 账号/工作室和原 project/branch。CLI 可使用全局 `--intent-dir` 或 `ORAFO_INTENT_DIR`；MCP 只接受启动进程固定的目录，工具调用不能更换目录。文件包含私人创作正文，应保留在私有本机目录；不保存凭据、不恢复费用批准，也不替代服务端 Run 权威。

| 工作流 | 实际用途与恢复 |
| --- | --- |
| `image-batches prepare/submit/get` | 同卡 2–4 张普通图片，全批原 child Run UUID、完整 ExpectedQuote 与请求摘要；只明确提交一次，失联查原 batch ID。accepted 表示已准入，不能据此宣布供应商已发送或成片完成。 |
| `developer-media policy/prepare/get/admit/run` | 沿真实开发者 Cookie、角色配置与独立限额；prepare 记录准备而不建 Run，get 返回可用于明确 admit 的原计划，admit 绑定原 input/quote digest。owner 或 write key 不能替代开发者身份。 |
| `uploads upload/resume` | 显式 upload UUID、project/branch、`--source-file`、kind 与 content-type；8MiB 分片逐片 SHA，核原上传已确认进度。丢响应先 get 原 ID，再以同一未修改文件明确 resume。 |
| `uploads list/get/cancel` | 读取原进度或明确取消；list 是服务端最近 200 项，不自称完整历史，已知原 ID 可直接 get。上传完成只得到原 Asset/Take 候选，不自动采用。 |
| `assets download` | 固定项目/分支内的原 Asset 下载到 `--output NEW_FILE`，核完整字节长度与 SHA；已有文件不覆盖。 |
| `exports plan/create/get/cancel/download/subtitles` | 显式版本 2–6、原 export UUID、review 后的 planDigest，沿原时间线/权限/renderer。download 只取原成功产物并核 SHA；字幕仅 2–5，版本 6 不回退到当前分支字幕。 |
| `exports project` | 下载当前一致快照的 zip/json/srt/vtt；与固定历史 render 回执分开。 |
| `events read` | 有界读取项目持久 change 或分支协作 snapshot，返回游标/覆盖窗口，不后台运行或自动重连。 |

上述命令可用 `--help` 查看精确字段。计划 JSON 指返回值的 `data`，不能将 CLI 的整个 `{ok,data}` 外壳作为下一次请求。MCP 工作流直接传结构化 JSON；所有本机文件读取或写入使用 `orafo_workflow_write`，输出路径位于 MCP 服务器机器。pure image-batches prepare 属于读工具；会写服务端准备记录的 developer-media prepare 属于写工具。

持续 SSE 接口需指定有限窗口：原始 API 使用 `--event-limit 100 --event-duration-ms 1000`，MCP 使用 `eventStream: {maxEvents:100,durationMs:1000}`。事件不进入本机输出文件；外部取消仍报告取消。项目流的 cursor 是完整十进制 int64 字符串；协作 snapshot 没有持久事件 ID，不将其作为历史续读。`--dry-run` 保留零生成、零上传、零本机输出写入。

密码长度按原始 UTF-8 字节校验。新账号、初始化和省略邀请模式保持 10–72 字节；既有账号登录、显式 existing 邀请和原密码复核保持 1–72 字节，不裁剪空白或做 Unicode 归一化。正式契约的 `x-orafo-min-utf8-bytes` / `x-orafo-max-utf8-bytes` 由 CLI、SDK 和 MCP 的共用校验器执行；JSON Schema 的 `minLength` / `maxLength` 仍按字符计数，不能单独代替字节限制。仅适用于字符串密码字段，登录方式中的布尔 `password` 不变。详见 [密码字节契约修复](../../docs/handoffs/R-1018-14-password-byte-contract-20261030.md)。

