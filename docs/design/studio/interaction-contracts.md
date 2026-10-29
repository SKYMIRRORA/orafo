# 新 UI 的真实交互契约

审查日期 2026-09-15。依据当前 Go/PostgreSQL API、生成图与实库测试。这里区分可直接接线的行为和未实现的设计意图；图片中的示例作品、头像和数字不代表生产数据。

## 1. 审查结论与实现边界

已查看 [主画布 v2](generated/01-canvas-v2.png)、[工作台 v1](generated/02-workspace-home-v1.png)、[设计编辑器 v1](generated/07-design-editor-v1.png)、[控件规范 v2](generated/00-controls-foundation-v2.png)。布局方向可继续，但实现前必须处理以下差异。

| 图中控件或状态 | 实际契约 / 实现要求 |
|---|---|
| 顶部「主方案」 | 本机选择，不是项目全局开关。所有读、写、生成、导出携带同一 branchId；切换时不能把旧请求结果覆盖新分支。 |
| 顶部「已保存」 | 只有当前分支的命令获服务器确认且本机待提交队列为空时成立；离线草稿须显示「已保存在此设备」。 |
| 「查看」与「已采用」 | 查看只改本机预览。采用须提交 take.select；不能把 radio/选中边框同时用作预览和采用。 |
| 镜头「4.0 秒」 | 时长可能来自某一次 Clip 使用，也可能来自规划属性，二者不能混为一项全局时长。一次使用的实际时长 = durationTick / timebase。 |
| 「分镜 / 4 个镜头」 | 从真实实体/关系构造；叙事项目默认有四个 4 秒 placeholder Clip，不代表已有四段视频。 |
| 工作台进度条 | 当前没有可靠的整个作品完成百分比；不能从候选数或已经过时的 Run 百分比推导项目进度。 |
| 首页「需要你处理」 | 当前没有跨项目统一待办聚合 API。须明确加载各项目的候选、指定审核与真实 Run 状态，不能硬编码示例数字。 |
| 「最近打开的素材」 | assets.createdAt 是登记时间；目前没有服务端素材访问历史。若用本机最近打开记录，文案应体现本机范围。 |
| 音频波形与头像 | 波形应由真实音频解码计算；账户头像不得冒充在线协作者。没有实时 presence API。 |
| 设计器字重、字距、行距 | 已支持 fontWeight 100–900、letterSpacing -20–200 像素、lineHeight 0.5–4。 |
| 设计器斜体、下划线、文字对齐、图层锁、动画、模板目录 | 当前 design.elements 不接受这些持久字段。不得显示可用却只改 CSS 的控件；须先有对应设计与实现。已支持 hidden、位置尺寸、旋转、透明度、字体和颜色。 |
| 设计器撤销/重做 | 服务端支持条件撤销自己的命令；没有通用 redo 命令。图层编辑本机 undo 若存在，须清楚其作用范围。 |
| 审核人多选 | 只能选当前工作区未禁用的 owner/editor/reviewer，不能选 viewer 或纯示例头像。 |

当前核心合同见 [OpenAPI](../../../backend/openapi.json)，生成类型见 [api.d.ts](../../../backend/generated/api.d.ts)。运行与媒体模块另外有自己的接口，不能把 OpenAPI 的核心覆盖范围写成全系统已完整覆盖。

## 2. 所有写入共同规则

基础路径 `/api/v1`。会话 cookie 为 HttpOnly；cookie 写入带 `X-CSRF-Token`。令牌固定所属工作区，read 令牌不可写；浏览器不得保存或显示服务端模型密钥。

`POST /projects/{projectID}/commands` 统一命令格式：

```ts
{
  commandId: UUID, type: string, schemaVersion: 1,
  workspaceId: UUID, projectId: UUID, branchId: UUID,
  actor: {kind: 'user', id: authenticatedUserId},
  scope: {entityIds: UUID[], usageIds?: UUID[], boardItemIds?: UUID[]},
  expectedRevisions: Record<UUID, number>,
  payload: object, correlationId: string
}
```

同一次提交重试保留 commandId 和全部内容。改内容必须新 commandId。冲突不得偷偷将 expectedRevisions 改为最新值后重发。返回 `changes/revisions/eventId/projectRevision/branchId/branchHeadRevision`。数据库事务统一验证实际身份、当前成员权限、对象归属、版本和约束；UI 禁用只是提示，不是鉴权。

状态至少覆盖：本机修改、提交中、已保存、离线本机保存、版本冲突、权限已变化、依赖暂不可用。失败保存保留输入；成员撤权后不得继续自动重试写操作。

项目 SSE 为项目级事件流；持久序号用于恢复，事件带实际 command.branchId。它可触发重新读取当前所选分支；不能把其他分支 changes 直接混入当前画布。撤权后现有 SSE 连接会停止。

## 3. 创作分支

### 读取与身份

- `GET /projects/{id}?branchId=...` 返回该支 Snapshot。省略参数只选择主支。
- 同参数适用于 entities、board-items、relations、takes、timelines、clips、captions、checkpoints、reviews、history、constraints 等列表。Assets 属于项目共享的不可变库。
- `snapshot.project.branchId/boardId/timelineId/branchHeadRevision` 是所选支上下文；`defaultBranchId` 是主支。`project.revision` 是全项目提交序列，不等于任何分支的 head。
- 分支复制时创作对象、Take、布局、轨道和 Clip 获得新物理 UUID；不可变 Asset 保留同一 UUID 与字节。跨分支比较使用后端 logicalId，日常写入必须用当前支物理 UUID。
- `GET /projects/{id}/branches` 返回 items，包含 id/name/boardId/timelineId/headRevision/baseBranchId/baseHeadRevision/isDefault。不会返回巨大的基础快照。

本机选区、IndexedDB 草稿、待提交队列、未发送助手输入、预览 Take、视图位置按 workspace/project/branch 分隔。切换有待提交操作的分支时应保留其队列，不改写 queued command.branchId。

### 创建

`branch.create` 的 payload 为 `{id?: UUID, name}`。建议 UI 预先产生 id，成功后读取该支。命令 branchId 为源支，expectedRevisions[sourceBranchId] 为源 head；scope.entityIds 包含源支实体。创建固定基础快照，复制创作事实，不复制 Run、Attempt 或提供方调用。项目默认支不变。

### 比较与合并

`GET /projects/{id}/branches/{sourceBranchId}/diff?targetBranchId=...`：

```ts
{
 source:{id,name,headRevision}, target:{id,name,headRevision},
 sourceBranchId,targetBranchId,sourceHeadRevision,targetHeadRevision,
 baseBranchId,baseHeadRevision,scope:{entityIds,usageIds},
 items:[{resourceType,logicalId,title,sourceId?,targetId?,
   operation:'create'|'delete'|'update', conflict,
   fields:[{field,path,base,source,target,conflict}]}]
}
```

field 与 path 同值，使用顶层 camelCase 字段；properties 目前作为完整 JSON 字段比较。创建或删除使用 `'*'`，不存在一侧为 null。UI 显示基础、源、目标三栏，并将「保留目标」作为不提交该项处理。可以默认勾选非冲突项，但不能自动提交；冲突项须用户明确选择源内容。

`branch.merge` 在目标支提交：

```ts
payload: {sourceBranchId, selections:[{resourceType,logicalId,fields:['title']}]}
expectedRevisions: {[sourceBranchId]: sourceHead, [targetBranchId]: targetHead}
scope: diff.scope
```

后端重算差异并验证两支 head。必须补齐新增对象所需关系、Take、布局等选择；缺失引用、选入删除后仍被目标引用、多个已采用 Take、源媒体越界、现有字段约束或锁轨都可能拒绝整次合并。采用变化不会替换已有 Clip 的 Take。

**边界：** 当前按不可变 fork 基础做三方比较，没有通用提交 DAG 或每次合并后的字段级 merge-base 演进。因此“已经合并到目标后，源字段又改回最初基础值”的反向变更可能不会出现在下一次差异；必须直接编辑目标或另开方向处理，界面不能标示“所有分支变化均已同步”。branch.create 和 branch.merge 暂不支持 generic undo。分支重命名、删除、归档、从指定旧检查点创建分支没有对应命令。

## 4. 编辑租约与锁定

**实际状态：租约未落地。** 当前没有 edit-leases 路由、迁移或 Command.editLeases 字段。不要显示真实 holder、自动续租倒计时、强制接管成功等假状态。时间线实际已有 `track.update {id,locked?,muted?}`，它是持久轨道约束，不是成员租约。

已讨论但未实施的候选合同是可选 `editLeases:[{resourceKind:'timeline'|'mask',resourceId,token,generation}]` 与 acquire/renew/release/takeover 接口。未来必须显示 holder、服务端 expiresAt、到期后重新获取、接管原因；旧 generation 的请求拒绝，并继续执行对象版本检查。设计图可探索这些状态，须标为待实现，不进入当前可操作页面。

## 5. 版本、局部图像编辑和原件蒙版

- 普通上传 `POST /projects/{id}/assets` multipart `{file,branchId?,entityId?}`，建议 `Idempotency-Key`。
- 有 entityId 时在同一对象添加 candidate；空 entityId 创建新对象与候选。上传成功不自动采用，查看也不采用。
- 采用命令 `take.select {id: takeId}`，expectedRevisions 必须同时包含 Take 和所属 Entity，scope 包含 Entity。采用后的 `selected/status` 从服务端刷新。
- 对已有媒体使用位置更换 Take 必须 `clip.replaceTake`：`{usageId,oldTakeId,newTakeId,sourceMap:{oldStartTick,oldEndTick,newStartTick,newEndTick,evidence}}`。UI 先显示旧/新源区间和这一次使用的预览，保留 start/duration/track/volume；普通 clip.upsert 不允许旁路换 Take。
- 非破坏性图像配方保存为 Entity.properties.editRecipe，固定 sourceTakeId/sourceAssetId/sourceRevision；裁剪与 mask 使用原件像素坐标。flipX/flipY、contrast/saturation 等字段范围由后端验证。
- 实际蒙版上传同路径 multipart `{purpose:'mask',sourceAssetId,branchId?,file}`，不得带 entityId。返回 `{asset,take:null,entityId:null}`；mask 是辅助 Asset，不出现在普通候选选择中。metadata 保留 purpose 与 sourceAssetId。
- 蒙版必须实际 PNG、与原图同尺寸；白色不透明区域表示可编辑，透明/黑色为保护。网关执行的输入上限比一般上传更小，当前 48 MiB、1600 万像素，不能把普通上传成功等同于可立即进行图像编辑。
- Run 显式传 branchId、targetObjectId 和 `imageEdit:{sourceAssetId,maskAssetId,sourceTakeId?}`；服务端固定输入哈希及修订。输出是新候选；严格未编辑区像素保护报告与 provenance 来自真实结果，不能在请求开始时就显示“保护已验证”。

候选来源中 sourceTakeRevisionChanged 只表示排队期间修订发生变化；不能用它悄悄重绑定到最新原图。提供方结果不确定的 unknown_outcome 不是普通失败，不能显示“重试不会重复扣费”；当前需外部对账，不能自动再发请求。

## 6. 固定版本审核与评论

- `review.openRound {title,reviewerIds}` 在当前 branchId 固定整个当前作品 Snapshot，审核修订不会跟随编辑更新。
- `GET /projects/{id}/reviews/{roundID}` 返回审核本身、snapshot、reviewers、decisions。UI 阅读 snapshot 内容与其绑定素材，不读取实时 Entity 来替代固定作品。
- `review.decide {roundId,decision:'approved'|'changes_requested'}` 要 expectedRevisions[roundID]；只有被指派且当前仍拥有 owner/editor/reviewer 权限的成员可决定。每人每轮一次；改作品后重新开轮，不覆盖原决定。
- 轮状态为 open / changes_requested / approved；需要全部指定审核通过才能 approved。旧轮通过不表示当前实时作品已通过。
- `comment.create` 可绑定 entityId、roundId、reviewedRevision 与 anchor；UI 从真实轮获取固定修订。reviewer 可评论和做自己的指定决定，不可改作品。当前 reviewer 无 comment.resolve 权限，owner/editor 可处理。
- `checkpoint.create {name}` 与 GET checkpoints/id 固定可读取版本；检查点名称与“自动保存成功”不等价。

审核圆点数字用真实 reviewer requirements 与 decisions 计算。没有邀请外部公开审阅链接 API，不把“评审”按钮画成匿名公开分享已实现。

## 7. 导出与交付

| 操作 | 请求和真实状态 |
|---|---|
| JSON / ZIP / SRT / VTT | `GET /projects/{id}/export?format=...&branchId=...`，下载时创建一致快照。ZIP 包含编辑结构、真实原件与只读来源证据。 |
| 生成下载入口 | `POST /projects/{id}/exports {format,branchId}`，ready 仅代表下载入口准备好，未证明文件已检查或已下载。 |
| MP4 | `POST /projects/{id}/render {id?,branchId?,mode:'animatic'|'final',width?,height?}`，返回 202、固定 snapshotRevision 与 statusUrl。必须等 GET render/exportID 返回 succeeded 和 assetId/url 才显示“交付完成”。 |
| 视频状态 | queued/running/succeeded/failed 等以实际结果为准；当前没有精确帧进度回传，不显示虚构百分比。 |
| 占位片段 | final 导出必须具备实际媒体；animatic 可以按当前 renderer 规则生成有标识的占位预览。不能把占位预览叫成已完成成片。 |
| 可编辑包导入 | `POST /projects/import` multipart file/name?，Idempotency-Key；总是新项目和身份映射，不覆盖当前项目。旧审核、运行与命令作为只读历史证据，不恢复执行。 |

ZIP 当前导出所选支的编辑事实和项目共享素材；未提供完整多分支结构往返恢复。MP4 与 PNG 是渲染结果，不能称其本身保持图层可编辑。设计 PNG 导出后若登记作品版本，仍按 candidate 处理。

下载 URL 使用受鉴权的 `/api/v1/assets/{id}/file`，支持 Range；不要换成未签名公开 S3 URL。所有使用中的原件保留，当前没有可操作垃圾回收 API。

## 8. 成员、邀请、权限和模型连接

Session 返回实时 `role`、`user.role`、`workspace.role`。owner/editor 可编辑；reviewer 只读作品并可评论/做指派审核；viewer 只读。已有会话及令牌在成员被禁用后失效，页面刷新权限后应保留本机输入并停止写入。

- GET members：真实成员列表。PATCH members/id `{role?,disabled?,expectedRevision?}` owner 专用；不可移除最后一个活跃 owner。
- POST invitations `{role:'editor'|'reviewer'|'viewer',expiresInHours?}` 返回一次性 token 与 acceptUrl；仅展示复制链接，不自动发送消息。链接检查仅公开 workspaceName/role/expiresAt/status，不泄漏成员名单。
- DELETE invitations/id 撤销未用邀请；已使用邀请不可再次使用。接受者用账户名和密码加入；已有账户验证其原密码。过期、已撤销、已使用须独立解释。
- GET workspace/audit owner 专用持久审计。GET workspaces 和 POST workspaces/id/switch 使用真实可访问工作区；切换清空旧工作区敏感视图缓存。
- `GET /runtime/capabilities` 返回实际模型能力和 durableExecutionAvailable。已配置 key/model 与真正连通供应商是不同状态；当前配置主要来自服务端环境，不存在网页编辑模型 key 的通用保存 API。
- 诊断页可展示脱敏配置、依赖状态和可恢复错误，不提供虚假的「已连接」绿色状态。没有对应 API 的「保存密钥」「测试连接」按钮不能作为已实现操作。

## 9. 新页面接线验收清单

1. 用两个真实成员、两个分支切换和同时提交；旧分支异步返回不能覆盖新页，viewer/reviewer 改作品实际拒绝。
2. 从候选卡查看、采用、换 Clip 三种入口分别验证，没有点击预览就采用的副作用。
3. 蒙版辅助上传无 Take，导出/再导入保留其来源映射，生成候选回原支。
4. 审核页固定旧版本，实时作品继续修改后仍显示正确差异与审核修订。
5. 三方合并仅选正文时保留目标标题与时间线；删除仍被使用对象、晚加约束或锁轨时整笔回滚。
6. 离线刷新保留草稿与 commandId；冲突明确比较，恢复权限前不盲重试。
7. 成片状态以真实 worker 完成与可下载文件为准；缺素材、依赖不可用、未知提供方结果分别展示。

已执行的后端证据：`TestBranch*` 覆盖分支隔离、幂等、基础三方冲突、选择合并、引用删除回滚、源 head 并发冲突、权限撤销、锁轨、字段约束和采用不改 Clip；`TestHTTPBranchUploadExportAndMCPIsolation` 覆盖公共 API 真实 PNG 上传、下载字节、所选支 ZIP 与 MCP。运行生成的分支隔离证据见 [branch-result.json](../evidence/image-edit-20260915/branch-result.json)。这些检查不替代新 UI 的逐页真实浏览器验收。
