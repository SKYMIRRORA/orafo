# 协作 presence 与编辑租约契约

冻结接口版本：2026-09-15。以下 HTTP/JSON 合同已实现，隔离实库与真实 HTTP 验收见 [后端证据](../evidence/collaboration-backend/README.md)。它不是全文需求的完成证明。所有路径前缀 `/api/v1`，同现有 cookie + CSRF 或 bearer 身份；所有写操作重新检查数据库成员权限。暂态 presence 不进入作品修订或长期审计。

## 浏览器窗口身份

每个标签页生成一个 `clientId` UUID 与独立 `clientToken`（`crypto.getRandomValues` 32字节后base64url，32–128字符）。只在本机保存，不放URL。lease `token` 是另一个独立随机值。同用户多个标签页按clientId区分，不能合并成一个持有人。任何响应列表均不返回别人的 token。

浏览器 manager 的本机身份需按 workspace/user/project/branch 隔离。一个正在使用的 clientId 不能同时发布到另一个项目；旧 manager 的离开请求不得删除新方案的 presence，后台命令重放也不得把前台窗口切到旧方案。重新加载同一页面可以恢复同一身份，复制标签页必须生成另一身份。

`PUT /projects/{projectId}/presence/{clientId}` body为 `PresenceHeartbeat`，返回 `Participant`。sequence从1严格递增；相同序号相同内容为只读回执重放，不延长在线期；更旧序号409。真实心跳45秒有效，建议每10秒续期，光标/相机变化可合并发送。离线不得显示连接成功。

`DELETE /projects/{projectId}/presence/{clientId}` body `{clientToken}`，返回 `{left:true}`。离开不替用户释放尚有效的编辑租约，未释放租约按60秒到期。

`GET /projects/{projectId}/collaboration?branchId=...` 返回 `CollaborationSnapshot`。缺省主方案，参与者与租约仅此方案。`GET /projects/{projectId}/collaboration/events?branchId=...` 为 SSE，每次连接先发 `event: snapshot` 与完整同形数据，此后最多1秒刷新；断开重连重新读短暂快照，无永久事件cursor，不复用作品变更流。鉴权撤销发送 `event: access-revoked` 后关闭；临时依赖错误发送 `event: unavailable` 后关闭，数据均为 `{code,message}`，不得把依赖错误说成成员被撤销或继续显示连接成功。

```ts
type Surface = 'canvas'|'storyboard'|'timeline'|'overview'|'mask'|'text'|'design';
type Person = {id:string; name:string; role:'owner'|'editor'|'reviewer'|'viewer'};
type PresenceState = {
  surface:Surface; activity:'viewing'|'editing'; objectId?:string;
  selection:string[]; // 当前方案的实体ID，最多30项
  cursor?:{x:number;y:number}; camera?:{x:number;y:number;zoom:number};
  followingClientId?:string;
};
type PresenceHeartbeat = {clientToken:string;branchId:string;sequence:number;state:PresenceState};
type Participant = {clientId:string;branchId:string;user:Person;sequence:number;state:PresenceState;updatedAt:string;expiresAt:string};
type LeaseResource = {resourceKind:'timeline'|'mask';resourceId:string;branchId:string;title:string};
type EditLeaseProof = {resourceKind:'timeline'|'mask';resourceId:string;clientId:string;token:string;generation:number};
type TakeoverRequest = {
  id:string;generation:number;requester:Person;clientId:string;reason:string;
  status:'pending'|'declined'|'withdrawn'|'offered'|'claimed'|'superseded'|'expired'|'revoked';
  createdAt:string;expiresAt:string;
};
type EditLease = LeaseResource & {
  generation:number;status:'available'|'held'|'expired'|'reserved';
  holder?:Person;clientId?:string;expiresAt?:string;
  reservedFor?:Person;reservedClientId?:string;reservedUntil?:string;
  requests:TakeoverRequest[];
};
type CollaborationSnapshot = {
  projectId:string;branchId:string;serverTime:string;
  heartbeatEverySeconds:10;presenceTtlSeconds:45;leaseTtlSeconds:60;
  participants:Participant[];leases:EditLease[];
};
```

camera与cursor目前只接受canvas坐标；其他表面只分享表面和真实对象位置。跟随必须用户主动开启：发followingClientId并由本机应用对方真实camera。跟随目标消失、换方案或手动退出时清除followingClientId并停止跟随。服务端拒绝自跟随、循环跟随与跨方案跟随，不移动任何用户视口。没有播放头同步字段，不能表示“对方正在播放此帧”。

timeline/mask的activity只有窗口真正持有有效租约时才返回editing，否则归为viewing；viewer/reviewer不能声明editing。头像可用名字首字，在线来自实际心跳，不能从历史作者推导。

## 编辑租约与接管

`GET /projects/{projectId}/edit-leases/{resourceKind}/{resourceId}` 返回 `EditLease`。timeline的resourceId是当前方案独立timelineId；mask的resourceId是承载editRecipe的实体ID。

`POST` 同路径，body `LeaseAction`，返回 `LeaseReceipt`。租约60秒，建议每15秒续期。每次动作使用新的operationId，同次未知结果必须重用相同operationId与相同body查询/重试。服务器只保存令牌哈希，审计不写令牌。重放回执重新读取当前有效租约，不能凭旧成功回执认为仍持有。

```ts
type LeaseAction = {
  operationId:string;
  action:'acquire'|'renew'|'release'|'requestTakeover'|'deny'|'requestWithdraw'|'takeover';
  clientId:string;clientToken:string;
  expectedGeneration:number;
  token?:string;requestId?:string;reason?:string;
};
type LeaseReceipt = {
  operationId:string;action:LeaseAction['action'];replayed:boolean;
  lease:EditLease;proof?:EditLeaseProof;requestId?:string;serverTime:string;
};
```

| 动作 | 条件与字段 | 结果 |
|---|---|---|
| acquire | owner/editor；真实在线窗口；当前代次；本机新token | 空闲/过期可取得，generation增加；返回proof |
| renew | 此窗口已有token和当前代次 | 延长60秒，generation不变；不能复活到期/撤权/被接管租约 |
| release | 此窗口已有token和当前代次 | 立即停止持有并增加generation |
| requestTakeover | 其他窗口持有；当前代次；reason | pending申请，有效2分钟；requestId等于本次operationId |
| deny | 持有者token、代次、requestId | 明确declined，不释放编辑权 |
| requestWithdraw | 申请者同窗口、requestId、当前代次 | pending/offered可撤回；解除给自己的领取保留 |
| release + requestId | 持有者token、代次、有效pending申请 | 让出给指定申请者，offered/reserved，有效30秒；原proof立即失效 |
| takeover + requestId | 被让出的窗口；当前代次；新token；reason | 领取保留的编辑权，申请claimed，返回新proof |
| takeover（强制） | 仅当前owner；当前代次；新token；reason | 可接管有效的他人租约，有持久审计；旧窗口不能再提交 |

编辑者可以正常取得已经过期的租约，不得强制接管仍有效的他人租约。领取窗口/持有人失权后不能续期或领取。租约固定取得时的membership revision，权限撤销再恢复也不能让旧proof复活。所有失败与并发变化返回结构化409/403，lease冲突的 `details.lease` 可直接更新占用面板。

## 普通命令提交与预检

`POST /projects/{projectId}/commands/lease-requirements` body为完整现有Command。服务端在同一授权/版本验证路径试算实际changes后整体回滚；不提交作品、不产生外部副作用。返回：

```ts
type LeaseRequirements = {commandId:string;branchId:string;required:LeaseResource[];replayed:boolean};
// 现有Command增加：editLeases?:EditLeaseProof[]
```

在线时先预检，取得required每一项的有效proof，附到原命令后正常POST commands。对方占用时保留编辑器草稿，打开协作面板；不要把未获得提交资格的动作当作未知命令加入同步队列。真正提交后未知回执仍遵守原有幂等重试。

实际提交在项目事务锁内重新检查真实变化、成员角色、client/branch、令牌、generation和到期时间，预检本身不是授权。proof不属于语义命令内容，不计入语义请求hash；同commandId的同一作品修改可在重新取得proof后重试，已提交命令先重放原回执，无需重新取得当时租约。

保护范围包括所有clip、timeline、track、caption修改，editRecipe修改，以及相关实体删除/条件撤销/分支合并实际触及的受保护资源。只新增独立分支结构、新项目初始化或项目包导入不要求锁尚未存在的资源；不可变素材与候选登记不锁、不自动采用。客户端以服务端required为准，不能只按命令type猜测。

到期、续期失败、断网或被接管后，保留草稿并禁止后续提交。重获租约仍须提交原基础revision；不能替用户把草稿基线自动换成最新版本。普通文本/画布仍是现有CAS机制，此域不伪称已实现富文本CRDT。

## 存储、权限与适用范围

`010_collaboration.sql` 创建 UNLOGGED 的短暂心跳表及持久的租约、操作回执、接管请求、生命周期审计。所有过期判断以 PostgreSQL 时钟为准。lease token/clientToken 仅存 hash；命令 payload、result、语义 hash、长期审计均不包含 proof 明文。续期有幂等回执，不产生作品修订或高频生命周期审计。

成员权限变化会终止其待处理/已让出的领取请求。每次持有权固定当前 membership revision，撤销后再启用不能复活旧 proof。viewer/reviewer 可以查看协作现场并报告浏览状态，不能取得或接管编辑权；只读 API token 不能发心跳或修改租约。MCP project.command 共用严格命令服务，API 客户端需通过这些 HTTP 入口先完成预检与领取。

心跳服务最多准入一个项目128个有效窗口；该数是服务端边界，未作为承载能力基准。SSE读取当前短暂快照，不承担逐像素绘制或共享播放头的实时协议。选区对象删除后会从响应中清除，跟随目标离开或失权后不继续输出跟随关系。无心跳的运行任务不伪造为在线参与者。
