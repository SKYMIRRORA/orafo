# ORAFO 运行系统与方法工坊实现记录

## 当前实现入口（2026-09-21）

Prompt实验035的首个文字版本比较范围已接入共同输入原子接纳、实验隔离、持久盲评及明确转存，见 [035实现与边界](prompt-experiment-implementation.md)。当前partial，真实本机HTTPmock验证不能替代真实供应商创意质量或费用核验。

Prompt 作者工作台已按迁移 034 接入独立保存、不可变发布、默认指针、冻结编译和原 Run 回执恢复，见 [034 实现与边界](prompt-authoring-implementation.md)、[作者页验收](../evidence/prompt-authoring/README.md)及[实际隔离执行链](../evidence/prompt-authoring-live-runtime/README.md)。真实配音和开场视频的现有验证分别见 [配音证据](../evidence/real-voice/README.md)与[开场证据](../evidence/real-opening/README.md)。

以下 2026-09-15 章节保留为历史实现记录，其中“视频/TTS 未接入”等阶段性描述不代表当前状态；当前范围以对应实现文档和实际证据的明确边界为准。

更新于 2026-09-15。本文记录已经存在的代码与验证，不替代主规格的完整完成定义。

## 可运行能力

| 能力 | 实现与边界 |
|---|---|
| 耐久运行 | PostgreSQL 保存 Run、输入回执、事件、Attempt、数量预留、检查点与 outbox；Temporal 是唯一创作调度服务 |
| 用户控制 | pause / resume / cancel / steer / material，messageId 去重，expectedPlanRevision 校验，接纳与生效回执分开 |
| 停止守卫 | 控制意图与 outbox 同事务保存，真实请求准入检查当前意图与成员权限；取消轮询桥接到 HTTP context |
| 外部未知结果 | 已保存派发意图但无完整回执时进入 unknown_outcome；不自动重发、换渠道或释放未知预留 |
| 结果恢复 | 完整供应商结果先写受控 spool；接管失败只重试同一结果登记，Asset/Take 使用稳定 operation ID 去重 |
| 模型工具 | memory.search、skill.load 的结构化参数、项目范围、工具权限及完整结果校验；不执行任意代码 |
| 文本 / 图像网关 | 实际 Chat Completions 兼容文本 HTTP 与 Images 兼容 base64 HTTP；图像完整解码，限制响应体与像素量 |
| Prompt 作者页 | 项目版本、段落、文字/选项/数字单位/布尔变量、样例绑定、编译预览、source map、保存草稿及不可变发布修订 |
| Skill 作者页 | 项目命名空间、不可变版本、适用与不适用说明、输入、步骤依赖、输出契约、正反例、发布、撤销及预算受控调用 |
| 当前 Skill 执行契约 | 编译 → 单个模型候选 → 文件/文本验证与候选登记。全部步骤调用既有 harness；不支持的复杂契约在发布前拒绝 |
| 项目记忆 | 偏好、经验、资料引用，候选/确认/争议/停用/删除，修订校验、同级冲突拒绝、使用位置查询 |
| 删除传播 | 删除记忆后清除受控编译副本，保留非内容对账标记；持久 purge 记录清理 spool，不删已采纳作品 |
| 隐私边界 | Temporal Activity 返回编排状态、计量和产物引用；Prompt、记忆、模型正文保存在业务存储，不复制进新的 Temporal 历史 |

运行成功仅表示所约定的候选产物已登记。采纳、作品应用、审核和公开发布属于其他明确操作。没有供应商进度分母时展示不可测进度。

## 代码位置

- `backend/internal/harness`：状态守卫、PostgreSQL Repository、编译器、类型工具、记忆、方法作者接口、Activities、隐私清理。
- `backend/internal/gateway`：提供方协议、能力状态、错误确定性、图片接收校验。
- `backend/internal/workflows`：确定性的 Temporal 创作编排与耐久等待。
- `backend/cmd/worker`：`orafo-creative` 队列最多 4 个 Activity；`orafo-media` 独立队列最多 2 个 Activity。
- `studio/src/MethodsStudio.tsx`：提示词、Skill 与项目记忆的实际作者界面。
- `backend/migrations/002_runtime.sql`、`004_runtime_privacy.sql`、`005_runtime_authoring.sql`：运行与作者数据表。迁移身份使用完整文件名。

## 运行环境

API 与 worker 使用相同的 `DATABASE_URL`、`ORAFO_DATA_DIR`、`TEMPORAL_ADDRESS`、`TEMPORAL_NAMESPACE`。`ORAFO_DATA_DIR` 是双方一致的素材根路径，worker 额外使用其下 `runtime-spool`。多 worker 主机需要共享且持久的对象存储/卷，不能将各自主机的临时目录当共享 spool。

提供方配置仅由后端环境读取。没有读取或复用 Codex 私有配置或认证文件。

| 环境变量 | 含义 |
|---|---|
| ORAFO_TEXT_ENDPOINT | 完整文本 POST URL，例如提供方的 `/v1/chat/completions` |
| ORAFO_TEXT_MODEL | 该端点实际可用的文本模型 ID |
| ORAFO_TEXT_API_KEY | 用户为本产品配置的提供方密钥 |
| ORAFO_TEXT_TOKEN_PARAMETER | 默认 `max_completion_tokens`；旧兼容端点可显式配置 `max_tokens` |
| ORAFO_IMAGE_ENDPOINT | 完整图像 POST URL，例如提供方的 `/v1/images/generations` |
| ORAFO_IMAGE_MODEL | 该端点实际可用的图像模型 ID |
| ORAFO_IMAGE_API_KEY | 用户为图像提供方配置的密钥 |
| ORAFO_IMAGE_RESPONSE_FORMAT | 默认不发送。GPT image 返回 base64；需要旧兼容协议时显式设置 `b64_json` |
| ORAFO_ALLOW_HTTP_PROVIDER | 仅本地测试端点需要时设 `true`；默认要求 HTTPS |

网关不跟随重定向，不记录认证头，不下载任意供应商 URL，不声称 X-Client-Request-Id 提供幂等保证。密钥与完整端点不会由能力接口回传。能力卡里的 available 表示配置可用于请求，verification 仍明确标记真实调用未验证。

### 持久 Temporal 本机部署

`deploy/temporal.yaml` 使用支持中的 `temporalio/server:1.31.0` 和 `temporalio/admin-tools:1.31.0`。schema 分别写入 PostgreSQL 的 `temporal` 与 `temporal_visibility` 数据库。

首次部署在已有 `orafo-rebuild-postgres` 本机容器准备好后执行。

```powershell
docker network create orafo-rebuild-runtime
docker network connect orafo-rebuild-runtime orafo-rebuild-postgres
docker compose -f rebuild/deploy/temporal.yaml up -d
```

已有网络或连接不应重复创建。Temporal gRPC 仅绑定 `127.0.0.1:7239`，命名空间为 `default`。本次实际创建并验证 SERVING；这些本机单节点服务不是经过验证的生产高可用、备份或 TLS 部署。

已拉取镜像摘要如下。

- server：`sha256:b021b3b58c3f169634cdbb0451fcc0e69e8190b40454323362c7c52bbd4ff7b9`
- admin-tools：`sha256:3e68adcd54195a7c1222e99f2dbc32a4fdbf44ad69e3bb48e21e85c4bf417c2e`

## API 契约

所有下列路径位于 `/api/v1/runtime`，受既有会话、CSRF、当前工作区和项目权限保护。

| 方法 / 路径 | 用途 |
|---|---|
| GET capabilities | 模型配置状态及实时 Temporal 健康检查 |
| POST runs | 保存冻结范围、目标、预算与初始计划，返回 202 |
| GET runs?projectId=… | 项目运行记录 |
| GET runs/{id} | 业务状态、真实候选和用量 |
| GET runs/{id}/events?after=… | 按序增量读取持久事件 |
| POST / GET runs/{id}/inputs | 投递 / 查询持久控制回执 |
| GET runs/{id}/attempts | 请求编译、真实尝试、结果确定性与对账信息 |
| POST prompts/preview | 免费确定性编译，不调用模型 |
| POST / GET prompts | 保存不可变修订 / 项目版本列表 |
| POST skills/validate | 输入、步骤、输出契约及正反例回归 |
| POST / GET skills | 保存 / 查询项目方法版本与内置方法 |
| POST skills/invoke | 固定版本、类型化绑定与预算进入同一 Run |
| POST skills/{id}/status | 弃用或撤销后续调用，不清除已有候选 |
| POST / GET memories | 候选或明确确认的项目记忆 |
| PATCH memories/{id} | expectedRevision 下更正、确认、停用或删除 |
| GET memories/{id}/usage | 查询其进入过的已保存模型请求 |

控制消息使用 `messageId`、`kind`、`text`、`expectedPlanRevision`。可用 kind 为 `pause`、`resume`、`cancel`、`steer`、`material`。重复同 ID 同载荷返回原回执；同 ID 不同载荷冲突。已接纳不表示已生效。运行终态不能恢复为 running，新任务需要新 Run。

`POST runs` 的 budget 为 `maxSteps`、`maxImages`、`maxOutputTokens`、`maxDurationSeconds`。图像制作需要 `mode: delegate` 和显式图像数量上限。未知价格不展示假金额；当前账本实现 Run 级数量和输出 token 限额。

`POST runs` 与 `POST skills/invoke` 接受可选 `branchId`，省略时固定接纳时的主分支。Run 保存 `scope.branchId`，后续执行和候选登记不再读取项目默认指针；有目标时必须使用该分支的物理对象 ID。`GET runs?projectId=...&branchId=...` 只返回该支运行。分支复制不复制 Run。旧 Run 的分支由一次性迁移按原目标实体补齐，无目标时使用迁移时的主支。

## 已执行验证

测试使用真实 PostgreSQL 隔离 schema、真实 Temporal 服务，以及明确标记的本地 HTTP mock 供应商。mock 结果不算真实模型质量验证。

```powershell
$env:ORAFO_TEST_DATABASE_URL='postgres://orafo:orafo_local_dev@127.0.0.1:55438/orafo?sslmode=disable'
$env:ORAFO_TEST_TEMPORAL_ADDRESS='127.0.0.1:7239'
$env:ORAFO_TEST_PROCESS_RESTART='true'
go test ./internal/harness ./internal/gateway ./internal/workflows -count=1
```

已通过以下具体检查。

1. 必填变量、单位、保护字段、未信任系统段、上下文超限和记忆冲突的拒绝路径。
2. 完整 PNG 接收与解码，截断图片拒绝，HTTP 连接丢失只调用一次并分类为未知。
3. PostgreSQL 输入去重、事件单调序列、暂停意图不能被迟到成功覆盖。
4. 已派发但没有回执的 Attempt 恢复时不再次调用提供方，数量预留保持待对账。
5. 产物登记失败后重用 spool；第二次完成登记仍然只有一次提供方请求。
6. Temporal 测试时钟中的暂停、迟到信号、显式恢复、未知结果等待与取消。
7. 实际 Temporal + PostgreSQL 下暂停，强制结束独立子进程 worker，启动新进程，回放后仍暂停，显式继续后只调用一次 mock 并成功。记录示例 `orafo-test-7294a43c-f79b-4abc-b59f-281a68983bb1`。
8. 发布方法不可覆盖，跨项目版本读取拒绝，已撤销版本拒绝，必需输出检查不可省略。
9. 记忆删除后原编译载荷和 spool 被清除，未来检索不再返回；不删除素材和已采纳作品。
10. MethodsStudio 通过 TypeScript 编译。界面端到端走查由产品主任务统一记录。
11. [分支与图像端到端记录](../evidence/image-edit-20260915/branch-result.json)：真实 API / PostgreSQL / Temporal / S3、独立 worker 进程强杀恢复、本地 HTTP mock。候选只回原支，无目标文本也在原支创建对象，主支事实不变；未知任务在新进程回放 signal 后仍不重复付费请求。

## 明确保留的未完成范围

以下内容仍属于主规格必做项，没有用上述基础能力替代其验收。

- 真实用户提供方调用与质量验证；视频、TTS、ASR、音乐等尚未接入。单图蒙版编辑的 HTTP 适配、确定性保护与候选回收已实现，验收模型为本地 mock，见[图像编辑实现](image-edit-implementation.md)。外部 URL 产物接管与异步提供方查询/验签 Webhook 尚未实现。
- 共享多租户资源公平性、项目/组织级预算、子预算划拨、精确价格表、账单修正及自动提供方对账。
- 完整 AgentDefinition 编辑、真实多 Agent 任务树/父子合约、人工交接包、内容决定、领域 ChangeSet 工具和沙箱脚本能力。
- 会话分支、保真摘要、系列时点正史检索、向量索引、原始媒体引用解析、区域和源时间绑定。当前运行会明确拒绝尚无 resolver 的媒体/区域/时间引用。
- Prompt 实验、默认版本回滚、完整依赖锁、专业多模态控制和审美评测；Skill 安装/升级状态与多步骤流程编辑、公开方法分享、旧客户材料的自动清理验证。
- 完整工作室长期自动化与全部 13.4 制作 Skill。

### 主规格 13.4 制作方法追踪

当前实际内置方法为“资料整理与文稿草稿”和“单张视觉候选”，它们是可验证的通用基础方法，不能计为下面的完整制作 Skill 已完成。

| 主规格要求 | 当前状态 |
|---|---|
| 故事短片、角色资产包、商品视觉 | 待贯通各自完整领域对象、试样、检查与交付 |
| 参考视频分析、旁白与字幕、系列内容适配 | 待真实模态能力及源时间/语言/交付整合 |
| 资料型长文与脚本、漫画与视觉故事 | 文稿基础方法可复用；完整来源、结构与编辑交付待验收 |
| 访谈与播客、商品目录批量制作 | 待专用输入、部分失败隔离与真实交付 |
| 音乐 MV、分镜网格与故事板、场面调度与多机位 | 待专业时间/空间/镜头对象与制作工作流 |
| 表演参考与片段重拍、长视频转短与再剪辑 | 待保留保证、控制参考、源时间映射与结果验收 |
| 口播与课程内容、游戏图集与循环动作 | 待专用可编辑工程及交付文件 |
| 品牌广告与 TVC、分集生产与系列接续 | 待品牌事实、系列时点、审核与完整制作交接 |

## 核验来源

- [Temporal Go SDK 官方模块](https://pkg.go.dev/go.temporal.io/sdk)：本机 Go proxy 核验并锁定 SDK v1.49.0，Go 1.26.4。
- [Temporal 官方 PostgreSQL 部署示例](https://github.com/temporalio/samples-server/blob/main/compose/docker-compose-postgres.yml)及[固定版本配置](https://github.com/temporalio/samples-server/blob/main/compose/.env)：采用 server + admin-tools，未将已弃用的 auto-setup 当最终部署。
- [Temporal 消息传递文档](https://github.com/temporalio/documentation/blob/main/docs/develop/go/workflows/message-passing.mdx)：耐久 signal 与工作流边界。
- [OpenAI Images API](https://developers.openai.com/api/reference/resources/images)：GPT image 默认 base64，旧图像接口的 response_format 需显式适配。
- [OpenAI Chat API](https://developers.openai.com/api/reference/resources/chat)：结构化工具调用与完整消息结果。
