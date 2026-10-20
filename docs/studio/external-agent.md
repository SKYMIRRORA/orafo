# 外部 Agent 接入 ORAFO

> 本文说明 ORAFO 当前 HTTP 与 MCP 接入合同，适用于受控客户端和外部 Agent。部署版本与验收范围见文末。

ORAFO 提供鉴权 HTTP API 和 MCP 工具。MCP 适合查询项目、提交受控命令以及恢复原操作；上传文件、启动制作、取消任务和下载产物走 HTTP。两者使用同一账户、工作区和项目权限。

## 1. 准备地址和凭据

使用部署的 API origin，例如 `https://orafo.example.com`，不要包含 `/api/v1`、用户名、密码或查询参数。以下示例使用 Node.js 22 或更高版本，无需第三方依赖。

通过部署的账户管理取得 API token，由 secret manager 或当前进程环境注入 `ORAFO_API_BASE` 和 `ORAFO_API_TOKEN`，不要把 token 写进脚本、Git 或日志。API token 的签发者必须是当前工作区 owner，签发接口为 `POST /api/v1/auth/tokens`，请求形状为 `{ "name": "external-reader", "scope": "read" }`；`write` scope 才允许写入。签发响应只交给秘密存储。现有 token 有过期时间，可用 `DELETE /api/v1/auth/tokens/{tokenId}` 撤销。

当前 token scope 为 `read` 或 `write`，绑定签发账户与工作区；每次调用仍核对当前会员和项目权限。显式传 `projectId` / `branchId` 用于确定操作范围，不代表该 token 已具备独立的逐项目能力授权。只读 token 不能创建项目、上传或执行命令。

Bearer 示例使用 `Authorization: Bearer …`。使用浏览器会话的客户端需保留 `orafo_session` cookie，并在非 GET/HEAD 请求附 `X-CSRF-Token`。401 表示需要重新登录或更换有效凭据；不能用新凭据创建新操作来代替原操作恢复。403 表示当前权限不足，不自动提权。恢复原账户的导出时不能换成另一个 actor。

## 2. 最小 Node 客户端

将这一段保存为 `orafo-client.mjs`。它不自动重试、不建立任务队列，也不读取本地凭据文件。

```javascript
import { randomUUID } from 'node:crypto';

export function connect({ base, token, fetchImpl = fetch }) {
  const origin = new URL(base);
  if (!['https:', 'http:'].includes(origin.protocol) || origin.username ||
      origin.password || origin.pathname !== '/' || origin.search || origin.hash ||
      typeof token !== 'string' || !token || /[\r\n]/.test(token)) {
    throw new Error('Invalid API origin or missing token');
  }
  async function api(method, route, body, headers = {}) {
    const url = new URL(route, origin);
    if (url.origin !== origin.origin || !route.startsWith('/api/v1/')) {
      throw new Error('Expected a same-origin API route');
    }
    const binary = body instanceof Uint8Array;
    const response = await fetchImpl(url, {
      method, redirect: 'error', signal: AbortSignal.timeout(20000),
      headers: { ...headers, Authorization: `Bearer ${token}`,
        ...(body != null && !binary ? { 'Content-Type': 'application/json' } : {}) },
      body: body == null ? undefined : binary ? body : JSON.stringify(body),
    });
    if (!response.ok) {
      const error = new Error(`HTTP ${response.status}`);
      error.status = response.status;
      error.body = await response.json().catch(() => null);
      throw error; // Inspect privately; do not log credentials or whole private responses.
    }
    return response;
  }
  async function rpc(method, params = {}) {
    const id = randomUUID();
    const response = await api('POST', '/api/v1/mcp',
      { jsonrpc: '2.0', id, method, params }, { 'MCP-Protocol-Version': '2025-11-25' });
    const envelope = await response.json();
    if (envelope.jsonrpc !== '2.0' || envelope.id !== id || envelope.error || !envelope.result) {
      throw new Error('Invalid or failed JSON-RPC response');
    }
    const result = envelope.result;
    if (result.isError) {
      const error = new Error('ORAFO tool rejected the request');
      error.body = result.structuredContent;
      throw error;
    }
    return method === 'tools/call' ? result.structuredContent : result;
  }
  return { api, rpc, tool: (name, args = {}) => rpc('tools/call', { name, arguments: args }) };
}
```

连接后先核对协议与身份。初始化请求是 POST JSON-RPC；HTTP 200 不等于工具成功，还需检查 JSON-RPC `error` 和工具 `isError`。上面的辅助函数保留错误 body 供调用者按协议判断，不据此自行重试写入。

```javascript
import { connect } from './orafo-client.mjs';
const client = connect({ base: process.env.ORAFO_API_BASE, token: process.env.ORAFO_API_TOKEN });
const initialized = await client.rpc('initialize', {
  protocolVersion: '2025-11-25', capabilities: {},
  clientInfo: { name: 'my-orafo-client', version: '1' },
});
if (initialized.protocolVersion !== '2025-11-25') throw new Error('Unsupported protocol');
const initializedNotice = await client.api('POST', '/api/v1/mcp', {
  jsonrpc: '2.0', method: 'notifications/initialized',
}, { 'MCP-Protocol-Version': '2025-11-25' });
if (initializedNotice.status !== 202) throw new Error('Initialization notification failed');
const catalog = await client.rpc('tools/list');
const identity = await client.tool('workspace.inspect');
const projects = await client.tool('project.list');
// Keep identity and selected project/branch IDs locally; do not print the token.
```

当前实现支持 MCP `2025-11-25` 的 stateless JSON-RPC 工具子集，后续请求带相同 `MCP-Protocol-Version`。它不提供完整 MCP Host、官方 SDK 集成、Tasks、resources、subscriptions 或持续事件流。`notifications/cancelled` 的接收不等于取消媒体任务，真实取消使用对应 HTTP 端点。

## 3. 工具与范围

| 工具 | 参数 | 行为 |
|---|---|---|
| `workspace.inspect` | `{}` | 当前账户及工作区，不返回凭据。 |
| `project.list` | `{}` | 当前可访问项目。 |
| `project.inspect` | `projectId`，建议明确 `branchId` | 当前方案快照。 |
| `project.create` | `operationId, name, kind`；可选 `description` | 写入。`kind` 为 blank/visual/narrative/audio。 |
| `project.command` | 完整 Command | 写入。原 scope、revision、租约与幂等规则都生效。 |
| `project.creation.inspect` | `operationId` | 只读原账户创建回执。 |
| `upload.inspect` | `projectId, branchId, uploadId` | 只读原上传状态、已验分片和 HTTP 路由。 |
| `run.inspect` | `projectId, branchId, runId` | 只读 Agent Run，不恢复执行。 |
| `export.inspect` | `projectId, branchId, exportId, kind` | `kind` 为 video/audio；只读对应固定导出回执。 |
| `artifact.inspect` | `projectId, branchId, assetId` | 只读该范围内有受支持引用的 ArtifactRef。 |

参数拒绝未知字段，不把整个快照塞进请求。除创建 operationId 外，资源 ID 使用规范的小写 UUID。工具错误可能以 HTTP 200 加 `result.isError=true` 返回；其 `structuredContent` 是错误主体。

## 4. 创建、上传、执行与恢复顺序

### 保存原始操作

在发送任何写入之前，把 operation/upload/command/run/export ID、actor/workspace/project/branch、完整请求、相关 revision 和 plan digest 持久化。使用写 token 的连接创建项目示例：

```javascript
import { readFile } from 'node:fs/promises';
// creation.json 在首次发送前已保存；重试读取同一文件，不生成新的 operationId。
const creation = JSON.parse(await readFile(process.env.ORAFO_CREATION_REQUEST, 'utf8'));
// { operationId: "用户已保存的幂等键", name: "作品名", kind: "blank", description: "" }
const project = await client.tool('project.create', creation); // This creates a project.
```

断线后先 `project.creation.inspect({operationId})`。回执中的 `operationId`、`actorId`、`workspaceId`、原 request 以及 project/command ID 都应与本地记录相符。`project.create` 成功返回 project，`project.creation.inspect` 返回含 project 的创建回执，两者形状不同。

### 二进制上传

1. 先计算原件 size/SHA256，持久化 uploadId 和完整请求。`POST /api/v1/uploads` JSON 为 `{id,projectId,branchId,name,kind,mimeType,size,sha256}`。
2. `upload.inspect` 读取 `session.chunkSize`、已验分片及 `transport` 路由。按响应的分片大小发送 `PUT /api/v1/uploads/{uploadId}/parts/{part}?sha256={partSHA256}`，分片从 0 开始，body 为原始字节，`Content-Type: application/octet-stream`。
3. 已验分片只复用相同位置与字节，发送缺失分片。SHA 不符或原文件变更时先处理冲突，不能静默修改同一 uploadId 的文件身份。
4. 全部分片齐后 `POST /api/v1/uploads/{uploadId}/complete`。完成响应不确定时先只读 inspect；只有按该上传契约核实后的显式继续才重发原 complete。既有 HTTP GET 上传状态可执行中断登记恢复，不能把它当作与 MCP inspect 等价的纯读取。
5. 以 `status === 'completed'` 及 `session.result.asset` / `take` 为准，再核对原件 SHA 和 scope。原件不可用前不提交使用它的生产计划。

### 命令与 Agent Run

`project.command` 需要原 `commandId`、`schemaVersion:1`、`workspaceId/projectId/branchId`、`actor`、`scope`、`expectedRevisions`、`type`、`payload`、`correlationId`。素材登记不能通过 `asset.*` 命令绕过上传核验。

写时间线等操作前，用同一 Command 调 `POST /api/v1/projects/{projectId}/commands/lease-requirements`；若有租约要求，按 presence/edit-leases 协议取得有效 proof，并放入 `editLeases`。不要重发过期 proof，也不要自动覆盖他人的新修订。完整字段以当前 OpenAPI/CommandSchema 为准。

Agent Run 使用 `POST /api/v1/runtime/runs`，先保存完整请求与原 runId。用 `run.inspect` 查询原状态、`planRevision`、固定来源及 `resultRefs`；`waiting_input` 需要明确补输入，查询本身不执行 Run。取消由 `POST /api/v1/runtime/runs/{runId}/inputs` 提交 `{messageId,kind:'cancel',expectedPlanRevision}`；保留原 messageId 处理不确定回复。真实模型制作可能计费，提交前由客户端按任务授权和预算决定。

### 视频与独立音频

先读取固定计划，再保存原 exportId 和完整请求，最后只提交一次；网络异常后查原 ID。协议版本由计划确定，不将 V5 请求降级成 V2/V3/V4。

| 类型 | 计划读取 | 生产请求 |
|---|---|---|
| 图片运动 V5 | `GET /api/v1/projects/{projectId}/render-plan/v5?branchId={branchId}&mode=final&width={w}&height={h}` | `POST /api/v1/projects/{projectId}/render`，`{id,schemaVersion:5,branchId,mode,width,height,expectedPlanDigest}`。mode 为 final 或 animatic，须与计划一致。 |
| 独立 WAV | `GET /api/v1/projects/{projectId}/audio-render-plan?branchId={branchId}` | `POST /api/v1/projects/{projectId}/audio-renders`，固定请求字段见下。 |

音频请求为 `{id,actorId,workspaceId,branchId,expectedPlanDigest,expectedProfileDigest,projectRevision,branchHeadRevision,timelineRevision,targets}`。三个 `targets` 字段为 `integratedLufs`、`toleranceLu`、`maxTruePeakDbtp`；未配置目标可全部为 null。绑定固定简报要求时可传 `targetSource:{kind:'brief',briefId,briefRevision,requirementId}`，按对应固定要求原值提交，不自行变更目标。计划响应给出的 digest/revision 来自同一份计划。

`export.inspect` 使用原 project/branch/exportId 和 video/audio kind。正常结果包含外层 `scope/status/receipt/statusURL`，不要混淆 V5 POST 简化回执中的 `statusUrl` 大小写。排队/执行期间只轮询原 ID；成功后从 receipt 的 `assetId` 读取 ArtifactRef。失败或取消不伪装成成功产物。

V5 取消使用 `POST /api/v1/projects/{projectId}/render/{exportId}/cancel`，body 严格为 `{actorId,workspaceId,branchId,expectedPlanDigest}`；音频取消使用 `POST /api/v1/projects/{projectId}/audio-renders/{exportId}/cancel`，body 严格为 `{actorId,workspaceId,expectedPlanDigest}`，不接受 V5 的 branchId 或额外 profile 字段。取消可能仍需工作流清理，以原终态为准。

## 5. 未知结果与持久拒绝

网络失败、超时、404/not_found、503、一般 400/409 均不足以证明原请求永远未接纳。保留原 ID 和全部参数，先查询原回执。只在用户明确继续且契约允许时，按原 ID、原参数重发；不要因当前作品已经改变而替换原 digest 后继续使用旧 ID。

HTTP 持久拒绝为 409，MCP 对应 `result.isError=true`。两种拒绝结构不同：

| 类型 | 错误码与 details | 原身份位置 |
|---|---|---|
| V5 | `code:'render_plan_rejected'`，`retryable:false`，`details.renderAdmission` | admission 顶层 `id,actorId,workspaceId,projectId`；`kind:'render-plan-v5',schemaVersion:5,state:'rejected'`。`request` 仅含 `branchId,mode,width,height,expectedPlanDigest`。 |
| 音频 | `code:'audio_render_rejected'`，`retryable:false`，`details.audioAdmission` | admission 顶层 `projectId`；`kind:'audio-render',schemaVersion:1,state:'rejected'`。`request` 是完整 AudioDeliveryRequest，含 `id,actorId,workspaceId` 及其他固定参数。 |

必须逐项验证 kind/schema/state、原 actor/workspace/project/branch/id、完整 request、允许的拒绝 code 和合法 `recordedAt`。HTTP 错误还含 transport `requestId`；MCP 工具错误不保证保留该 HTTP transport 字段，不能把它当业务 ID。只有结构完整且对应原请求的持久拒绝，才可将原请求记为明确拒绝，再对当前作品重新预检并使用新 ID。保留旧记录供审计和再次 GET 恢复。

## 6. 产物访问

成功 export 后调用 `artifact.inspect({projectId,branchId,assetId})`。先核对资产身份、`version:{sha256,size}` 和 references 中的固定 export ID/digest，再使用 `access.href` 下载。

```javascript
const scope = { projectId: process.env.ORAFO_PROJECT_ID, branchId: process.env.ORAFO_BRANCH_ID };
const artifact = await client.tool('artifact.inspect', { ...scope, assetId: process.env.ORAFO_ASSET_ID });
// Validate the original scope, asset ID and fixed export reference before downloading.
const response = await client.api('GET', artifact.access.href);
// Stream response.body to a local file while computing SHA256 and byte count.
// Compare both with artifact.version before treating the file as a complete download.
```

`access.href` 是同源 `/api/v1/assets/{assetId}/file` 鉴权路由，支持 HTTP Range。`public:false`、`expiresAt:null` 不表示公开或永不过期；每次访问依赖有效凭据和当前权限，客户端不能把 token 拼进 URL 分享给第三方。下载失败或 401 时保留文件身份，重新认证后核对再恢复，不重新生成成品。

ArtifactRef 最多报告 100 条受支持的当前 take/clip 或成功 export 引用，`referencesComplete:false` 表示被截断。它没有完整扫描历史 checkpoint/delivery，不能据此决定素材 GC。`checks.contentCheckedNow:false` 表示此次只读注册元数据，不等于重新验完所有文件或完整解码。

## 验证与发布边界

E04 原独立验收覆盖真实 Node JSON-RPC 客户端、创建/上传/Run/视频/WAV 的原编号查询、鉴权下载 SHA 和完整解码；供应商调用为 0。客户端主动丢弃已确认响应体的用例不等同网络丢包模拟。当前文档辅助代码另以离线传输测试核对，不向正式服务发请求。

V5 顶层 admission id 与音频 request.id 已分别按各自合同验证。实际 MCP 只读验收涵盖成功成片、原持久拒绝、ArtifactRef、完整下载校验及当前权限检查。详见[本批发布记录](../evidence/picture-motion-20260927/RELEASE.md)和[实际接口验收](../evidence/picture-motion-20260927/mcp-readonly-final573-v1/result.json)。

MCP Host、第三方插件、官方 SDK 全量集成、历史全量引用及付费生产旅程仍需继续完成。
