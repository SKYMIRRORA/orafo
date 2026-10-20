# Brief / Script 专业页面：公共 API 夹具清单

2026-09-22。此文仅从实际公开路由、组件和领域测试整理。没有执行登录、创建、上传、命令或浏览器操作。Root 负责在一个全新专用项目中调用实际 API，然后用 CUA 检查页面；不要运行旧 Playwright 脚本，也不需要 SQL 或模型调用。

## 1. 作用域与公共命令

通过现有正常登录取得 cookie、`session.user.id`、`session.workspace.id` 和 CSRF；不将凭据写入证据。

1. `POST /api/v1/projects`，正文 `{name:'[专业页面验收] 简报与剧本',kind:'blank',description:'独立合成夹具；无模型调用'}`。
2. 保存返回的 `id / workspaceId / branchId` 为唯一允许写入的身份。
3. `GET /api/v1/projects/{id}?branchId={branchId}` 获取当前实体、剧本及修订。
4. `GET /api/v1/projects/{id}/brief-context?branchId={branchId}` 获取简报、历史和提案。

命令统一发送至 `POST /api/v1/projects/{id}/commands`。每一笔操作先持久记下固定 commandId，丢回包后核验原命令；不可换 ID 重发。

```js
const command = {
  commandId: crypto.randomUUID(), type, schemaVersion: 1,
  workspaceId: project.workspaceId, projectId: project.id, branchId: project.branchId,
  actor: {kind: 'user', id: session.user.id},
  scope: {entityIds}, expectedRevisions, payload,
  correlationId: crypto.randomUUID()
};
```

写请求带实际 CSRF。应用现有 `prepareCommand` 会先 `POST /projects/{id}/commands/lease-requirements`，再仅为服务器实际要求的资源获取编辑权。原始 HTTP 夹具也先提交完全相同命令体核验该 endpoint，只有返回 `required:[]` 才可附 `editLeases:[]` 发送本清单命令；若出现非空 requirements，停下交给现有编辑权流程，不伪造 token/证明。本文的简报和剧本对象命令不预设需要时间线租约，但以真实预检为准。

每笔成功后重新 GET；下文 `revision` 均指新响应中的实际修订，不按固定数字推算。无需调用任何生成接口。

## 2. 最小实体与简报

先用 `entity.create` 分别创建一份文字来源、一份剧本和一个镜头，`scope.entityIds=[]`、`expectedRevisions={}`。所有 ID 由本夹具实际创建并保存：

```js
{id: sourceEntityId, type:'text', title:'渡口项目原始说明',
 content:'合成验收原话：清晨渡口，阿岚将钥匙交给阿哲。', properties:{}}
{id: scriptEntityId, type:'script', title:'渡口清晨 · 剧本',
 content:'外景·渡口·清晨\r\n\r\n阿岚把钥匙放进阿哲掌心。\r\n\r\n阿岚\r\n天亮前回来。', properties:{}}
{id: shotEntityId, type:'shot', title:'01 渡口交接', content:'中景表现钥匙交接。', properties:{shotNumber:1}}
```

保存新鲜 `sourceEntity.revision`。构造下面完整 document，所有子 ID 为 UUID，`confirmedBy` 不从夹具伪造：

```js
const document = {
  schemaVersion:1,
  originalStatement:'希望做一段清晨渡口交接钥匙的短片，保留克制的情绪。',
  goal:'用一个清楚的交接动作建立人物关系', audience:'短片观众',
  keyMessage:'一次暂别与承诺', channel:'作品展示', aspectRatio:'16:9',
  durationSeconds:30, style:'自然光，克制的对白和动作',
  facts:[{id:factId,field:'交接动作',value:'阿岚把钥匙交给阿哲',
    kind:'setting',status:'assumed',source:{kind:'entity',label:'原始说明',
      entityId:sourceEntityId,revision:sourceEntity.revision,
      quote:'合成验收原话：清晨渡口，阿岚将钥匙交给阿哲。'}}],
  constraints:[{id:constraintId,field:'画幅',value:'16:9',level:'hard',
    entityIds:[],reason:'本次交付规格',source:{kind:'user',label:'夹具人工输入'},status:'active'}],
  questions:[{id:questionId,question:'是否保留环境声？',severity:'quality',
    status:'open',answer:'',entityIds:[]}],
  deliverables:[{id:deliverableId,title:'渡口短片',format:'mp4',role:'video',
    required:true,quantity:1,quality:'动作和对白清楚',aspectRatio:'16:9',
    durationSeconds:30,assetIds:[]}]
};
```

`brief.updateDocument`：payload `{id:context.brief.id,document,source:'合成夹具初始简报'}`；expected `{[context.brief.id]:context.brief.revision}`；scope `[]`。

CUA 进入“项目简报”，检查原话、输入字段、事实与解释、来源弹层、约束、待决和交付要求。添加来源弹层的“加入简报草稿”只改本机输入，关闭未加入的弹层不应被描述为已保存。

### 可选提案和冲突

- `brief.change.propose`：payload `{id:changeId,briefId:brief.id,document:{...freshDocument,durationSeconds:15,aspectRatio:'9:16'},source:'夹具提出时长与画幅变更'}`；expected 当前 brief 修订。提案不得直接改变当前简报。
- `brief.change.decide`：payload `{id:changeId,decisions:{durationSeconds:'accepted',aspectRatio:'rejected'}}`；expected 同时包含 fresh change 和 brief 修订。Root 可留给 CUA 逐项操作；不要预先接受再伪称 UI 接受。
- 简报冲突：先 CUA 编辑未保存目标，再用同一新夹具的当前 brief 修订提交另一个真实 `brief.updateDocument`；UI 保存应保留本机文本并提示新修订。该状态只能在 Root 已有本机草稿后构造。
- `brief.restore`：payload `{id:brief.id,revisionId:真实历史ID,source:'恢复夹具简报修订'}`，expected 当前 brief 修订。它新增修订，旧历史保留。

## 3. 结构化剧本与覆盖

使用实际新鲜 script entity 修订，`script.initialize` 严格只收 `id/entityId/blocks/scenes`，不要夹带 document、原文或额外字段：

```js
const blocks = [
 {id:headingId,kind:'scene',text:'外景·渡口·清晨',sceneId},
 {id:actionId,kind:'action',text:'阿岚把钥匙放进阿哲掌心。',sceneId},
 {id:characterBlockId,kind:'character',text:'阿岚',sceneId},
 {id:dialogueId,kind:'dialogue',text:'天亮前回来。',sceneId,cueBlockId:characterBlockId}
];
const payload = {id:scriptId,entityId:scriptEntityId,blocks,
  scenes:[{id:sceneId,headingBlockId:headingId,number:'1'}]};
```

Expected `{[scriptEntityId]:freshEntity.revision}`，scope `[scriptEntityId]`。服务端固定原始原文/富文本、设置块修订，并投影新正文；不要另用 entity.update 伪造结构。CUA 如需测首次建立，应保留该步骤给 UI 完成，公共清单是备用直接建稿路径。

建立一条已规划和一条未规划覆盖，可用真实命令逐笔提交：

| 类型 | payload | expectedRevisions / scope |
|---|---|---|
| `coverage.requirement.upsert` | `{id:scriptId,requirementId:reqId,text:'观众看清交接',blockId:actionId,start:0,end:Array.from(actionText).length,disposition:'active',reason:''}` | 当前 script 修订；`[scriptEntityId]` |
| `coverage.link.upsert` | `{id:scriptId,linkId,requirementId:reqId,targetEntityId:shotEntityId}` | 当前 script 修订；`[scriptEntityId,shotEntityId]` |
| `coverage.requirement.upsert` | `{id:scriptId,requirementId:secondReqId,text:'听清返回期限',blockId:dialogueId,start:0,end:Array.from(dialogueText).length,disposition:'active',reason:''}` | 当前 script 修订；`[scriptEntityId]` |

区间是 Unicode 码点，不能使用 UTF-16 的 `text.length`。后续 `script.save` payload `{id:scriptId,blocks:fresh.document.blocks,scenes:fresh.document.scenes}`，expected 同时为当前 script 与 script entity 修订，scope 包含 script entity。

若需固定素材核对，正常 `POST /api/v1/projects/{id}/assets` multipart 包含 `branchId`、`entityId:shotEntityId` 和一份真实本地图片。保存实际响应 asset/take ID，再以 `coverage.link.upsert` 加实际 `takeId`。Root 必须在 CUA 实际看到该素材，然后勾“我已查看这个具体素材版本”并写理由确认。不得盲用 API 制造“人工确认”。关联覆盖不会自动采用 Take、建立 Clip 或 SequenceItem。

剧本冲突可在 CUA 未保存对白后，用新鲜 GET 的结构拷贝，仅改对应 block.text，经真实 `script.save` 提交；原 UI 保存应保留草稿并显示服务器/本机对照。显示场号改变应不改变块内容修订；原文内容改变应令相关覆盖待复核。

## 4. 最小 CUA 验收矩阵与收尾

- 1440 宽 Brief 正文/检查、来源弹层/变更；Script 场次/正文/覆盖与原始文件导出入口。
- 390 与 320 宽：完整头部/长正文/底部；真实按钮、Select 下拉、Checkbox/Radio label 点击区域至少44px，不能只量外层容器。长字段自然换行且不横溢出。
- 浅色/深色，键盘焦点，Portal 下拉 option。照片与导出内容不通过图稿替代。
- 已保存、未保存、只读、冲突、本机草稿与断线按真实状态验收；未知回执保留原 commandId，不制造响应。
- 读取前后项目快照，明确素材采用/Clip/Sequence 数量未因本轮样式改变。
- 完成后正常 `project.archive`，payload `{archived:true}`、expected 当前 project 修订，只归档本次新项目。保存返回身份和实际截图证据。

依据：`studio/src/{BriefStudio,ScriptStudio,ReferenceBindings}.tsx`、`studio/src/collaborationClient.ts`、`packages/editor-core/src/brief.ts`、`backend/internal/data/{brief_test,script,script_test}.go`。旧 e2e 文件只作已存在调用形状参考，未执行也未将其历史结果当本次验证。
