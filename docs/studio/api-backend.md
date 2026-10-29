# ORAFO 新后端实现与验证

本说明对应 `rebuild/backend`。核心数据存储为 PostgreSQL；API 默认监听 `127.0.0.1:8789/api/v1`。旧实现没有参与新后端的数据写入。

## 运行与生成契约

在 `rebuild/backend` 设置 `DATABASE_URL`、绝对路径 `ORAFO_DATA_DIR` 后运行 `go run ./cmd/api`。API 与 worker 必须使用同一个数据目录。启动顺序是迁移数据库、配置运行系统与媒体处理、启动 HTTP。

`go run ./cmd/contracts` 从服务端有限命令定义生成 `openapi.json`。`npx --yes openapi-typescript@7.13.0 openapi.json -o generated/api.d.ts` 生成浏览器 TypeScript 类型。`TestOpenAPIGenerationDeterministicAndCurrent` 检查生成结果与服务端一致。运行系统与媒体仍有单独模块契约，当前 OpenAPI 不是全文需求的完成证明。

SQL 查询生成使用 sqlc 1.31.1，配置见 `backend/sqlc.yaml`。SSE 的提交事件查询已使用生成代码。安装的 Go 1.26.4 已完成编译测试；关键依赖通过 `go.mod`、`go.sum` 固定，包括 pgx 5.11.0、chi 5.3.2、Temporal SDK 1.49.0、minio-go 7.3.0。

依赖依据为 [Go 发布记录](https://go.dev/doc/devel/release)、[pgx](https://github.com/jackc/pgx/releases)、[chi](https://github.com/go-chi/chi/releases)、[sqlc 1.31.1](https://github.com/sqlc-dev/sqlc/releases/tag/v1.31.1)、[minio-go](https://github.com/minio/minio-go/releases)、[Temporal Go SDK](https://github.com/temporalio/sdk-go/releases)。

## 身份、版本与命令

首次设置本地账号后，密码经 bcrypt 散列保存，浏览器获得 HttpOnly、SameSite=Lax 会话 Cookie。Cookie 写操作需要 `X-CSRF-Token`。API Token 只返回一次明文，数据库仅存散列，绑定真实用户、工作区、读写范围和 30 天到期时间。

命令入口为 `POST /projects/{projectID}/commands`。命令必须包含真实 actor、明确作用域、`expectedRevisions` 和唯一 `commandId`。服务端重新检查当前成员资格，锁定项目，在同一事务中提交业务行、版本、命令结果、事件与 outbox。相同内容重试返回此前结果，不同内容复用幂等键返回冲突。撤销按修改字段验证后继版本，保留其他人对无关字段的修改。

项目创建会原子建立 Brief、画布、时间线与轨道。视觉项目有可编辑设计画板；叙事项目有脚本、四个镜头与四个 4 秒占位片段；音频项目有文稿与空参考对象。这些初始结构不创建媒体资产。

实体、画布位置、资产、Take、片段使用位置是独立事实。上传始终产生候选 Take；明确 `take.select` 才改变选用状态。已存在的媒体片段不能用 `clip.upsert` 偷换 Take。`clip.replaceTake` 必须提供旧新源区间及对应说明，检查当前 Take、使用位置版本、素材实际时长，并用精确有理数换算源入点和速率；时间线位置、长度、轨道、音量保持原值。

## 审核与 MCP

审核轮次冻结目标项目版本与完整快照。只有被指定的实际审核人可以作出决定。评论解决不会自动批准；历史审核结果不改变当前内容。单个审核详情包含 `snapshot`、`reviewers`、`decisions`。

`POST /api/v1/mcp` 提供有身份校验的 MCP JSON-RPC 入口，工具为 `workspace.inspect`、`project.list`、`project.inspect`、`project.create`、`project.command`。工具共用同一命令服务、scope、幂等与版本检查。只读凭据不能通过 MCP 执行写操作。

## 工作区成员与邀请

`GET /members` 返回当前工作区成员。所有者使用 `PATCH /members/{membershipID}` 修改 `role` 或 `disabled`，可附 `expectedRevision` 防止覆盖其他所有者刚改的设置。成员变化、邀请创建/接收/撤销都保存到 `workspace_audit`，所有者可用 `GET /workspace/audit` 阅读。

| 角色 | 权限 |
| --- | --- |
| owner | 编辑作品、审核、管理成员与邀请 |
| editor | 编辑作品、评论及指定审核 |
| reviewer | 阅读、评论、被指定的审核决定 |
| viewer | 只读 |

角色来自数据库实时成员关系，位于 Session 的 `role`、`user.role`、`workspace.role`。修改作品再次检查成员资格。停用成员会撤销当前工作区的会话与 Token；重新启用需要重新登录。所有者变更按工作区串行提交，并发降级也不能移除最后一位启用所有者。

所有者使用 `POST /invitations {role,expiresInHours}` 创建 1–168 小时有效的一次性邀请，默认 72 小时。响应只在创建时给出明文 token 和 `/invite#token=...` 链接，数据库仅保存 token 散列。界面由用户自行复制链接，没有外发消息行为。`GET /invitations` 不返回令牌，`DELETE /invitations/{id}` 撤销未使用邀请。

公开 `GET /invitations/inspect?token=...` 仅返回工作区名称、角色、有效期和状态。`POST /invitations/accept {token,name,password}` 在一个事务中消费邀请、创建或验证账号、加入成员及创建会话。已有账号必须提供原密码；不存在同名账号时建立新账号。并发接收只能成功一次。`GET /workspaces` 列出本人启用的工作区，浏览器会话可用 `POST /workspaces/{id}/switch` 切换；API Token 的工作区固定。

## 实测范围与仍存在的边界

设置 `ORAFO_TEST_DATABASE_URL` 后，Go 集成测试使用独立随机数据库 schema，验证 HTTP 身份/CSRF、演员伪装、跨工作区隔离、撤销并发、幂等冲突、字段锁定、审核冻结、模板初始化、源时间映射与 ZIP 往返。测试清理只处理其自己创建的 schema。

当前已实现分支固定基础快照、独立对象/时间线、按项三方合并与权限/引用/约束验证，具体合同及边界见 [interaction-contracts.md](../design/studio/interaction-contracts.md)。尚无通用提交 DAG、合并后字段基础演进、从任意旧检查点创建分支、部分 ChangeSet 采纳、账户恢复/OIDC和公开环境认证限流。项目列表最多 100 条；每类快照最多 5000 条，超限明确返回错误，避免导出截断的项目。存在归档历史源引用而对应旧版不在当前快照时，导入明确拒绝，未静默替换为最新版。以上边界不能据此标记全文需求全部完成。
