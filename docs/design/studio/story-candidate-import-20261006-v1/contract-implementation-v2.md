# 跨计划素材复用实现补充

本补充以已批准的 contract-v1 为基础，记录最终实现收紧与真实边界；旧文档保留。

## 当前计划与原运行

当前条目的 `runId` 保持 null。原运行仅保存在新结果的 `candidate.importedFrom`，投影的条目也提供同一 `importedFrom`。不会伪造当前计划派发记录；原样片导入后再走本计划 sample→coverage 的原复用入口，同样保持 null。未导入的旧流程完全不变。

新 `candidate.ready` 只表示技术检查具备接收条件。作者必须在 `candidate-imports` 显式给出本次理由；这不确认整个组，不自动选择 Take，不继承旧计划人审。后续沿原组检查、采用和固定引用操作。

## 精确入口

共同前缀 `/api/v1/projects/{projectID}/story-method`。

- `POST /candidate-import-options`：只读；请求为当前 action、beforeResultId 和 limit。返回同一实体的原结果元数据，不表示通过真实字节检查。分页按固定结果 ID，最多 50 项。
- `POST /candidate-import-check`：只读；当前 action 加原 invocationId/resultId/runId/takeId。完整解码原 PNG/JPEG，固定新目标修订和原 Take 修订。
- `POST /candidate-imports`：当前原请求、expectedCheckerDigest、明确 reason。只写原 actions/results/item/generation/group/invocation 表，不产生 Run、预算分配、任务或供应商请求。
- `GET /invocations/{invocationID}/imports/{messageID}?branchId=...`：原作者、当前项目读取权限下恢复完整原回执。状态仅 applied/not_found；权限错误、数据库错误不可当 not_found。

`applied` 绑定 scope+完整 Go JSON canonicalRequest，SHA256 不对 JSONB 重新序列化。特殊字符、中文和换行保留。相同原 ID 内容冲突拒绝；POST 丢响应后先 GET；not_found 仅证明当前可见快照无记录，人工重试仍需原身份原内容和服务端所有门禁。

## 事务与资源

两个父计划按稳定 ID 顺序加锁，再执行原项目/分支权限、当前源与修订校验。原图读取/完整解码在数据库锁外；写事务重新核对原计划结果、Run、Take/Asset、当前源和修订的同一摘要。核对期间 Take 变化的真实 PG 用例已证明无结果落库，只有重新检查可继续。

原历史预算、时限、Run/Take/Asset 和已结束计划均不改变。无新迁移。接收同一请求的并发只产生一条结果。

## 首批明确限制

仅同项目同分支、同实际人物/场景/道具或 Shot 的原始成功图像候选；不递归导入 importedFrom 结果。原图候选来源为 direction 或最终 sample/coverage，first-frame 不可冒充完整镜头。sample/coverage 新计划必须为 still 路线。

当前元数据列表对遇到不可核验的旧候选整页拒绝，不静默忽略或伪造可用；这是保守可用性限制。接收的错误沿既有候选接收语义，不新增 durable rejected。此切片未跑全量套件、未新增 Temporal 调度、未调用真实供应商、未部署；验证是独立合成 PG/HTTP、真实本地图片字节及原 FFmpeg 回归。

接口生成保留原有 paths 完全一致；仅新增四个路径、九个 schema，并为 candidate/item 添加可选 importedFrom、历史 kind 添加 import。Story/Narration 的 step.editLeases 均仍引用实际含 document 的共享 EditLeaseProof。
