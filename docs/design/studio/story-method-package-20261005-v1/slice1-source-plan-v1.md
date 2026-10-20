# G02 第一切片：实际包与已存剧本来源桥

基于 BE743 `97cb6c270d7fd31d3831844907c82d5cef602b437ae760999dfb806ba8770311`，独立 WORK `.local/backend-work-story-method-source-20261005-v1`。只做包校验与来源原件，不安装/调度、不启动 Run、不做媒体或页面。

## 1. 不动旧协议

`FilmSourceSelectionV1`、`FrozenFilmSourceV1`、原 Film hash/路由/Run 排他验证保持原字节。新增 `StoryMethodSourceSelectionV1`，后续 domain adapter 才消费它；旧 Film 不接收这个新 source。没有伪造 outline ID 的转换函数。

闭合 source 联合（两种均选当前实际保存修订，禁止浏览器 snapshot）：

```text
{kind:"outline-script", scriptDocumentId, scriptRevision, originOutlineCommandId}
{kind:"saved-script",   scriptDocumentId, scriptRevision}
```

`saved-script` 表示明确采用当前已存剧本原件，不声称它由模型生成或保有原命令完整回执。无原始 outline 的手工原生稿和导入稿可进入；实际有 outline 来源的稿仍可使用此入口，但 proof 不会把来源洗成“人工原创”。

## 2. 只读预览及服务端固定凭据

新增仅项目 Data/httpapi 的 opt-in 路由：

- `POST /projects/{projectID}/story-method/source-preview`，body `{schemaVersion:1,branchId,source}`。只读 repeatable-read 事务，返回四范围身份、原 request、snapshot、snapshotDigest、missingItems 和 `readyForShotWork`。
- `POST /projects/{projectID}/story-method/sources`，body `{schemaVersion:1,sourceId,branchId,source,expectedSnapshotDigest}`。显式固化来源凭据；同项目聚合锁重读原件并比对摘要，再只写新增来源凭据表。旧作品/command/Run/预算表完全不变。
- `GET /projects/{projectID}/story-method/sources/{sourceID}?branchId=...`，原 actor 返回完整保存回执。状态 `accepted | rejected | not_found`、原完整 request/canonicalRequest/hash、原 snapshot/digest。只读协作者另取 `/projection`，只有同范围 snapshot，不暴露原 actor 请求 proof。普通 HTTP 404 不是 typed not_found。

迁移 **056**：独立 `story_method_sources`，同 stable ID + canonical hash 原子幂等，保存明确 source-changed 拒绝；原 sourceId 一经 accepted/rejected 不可换请求复活。actor/branch/workspace/project 隔离、编辑权限仅准入时需有；原 actor 后降 viewer 仍可 GET。允许缺镜头的原稿被保存为结构阶段来源，但回执和 projection 的 `readyForShotWork=false` 与完整 missingItems 不得被省略。

## 3. snapshot / proof 内容

服务端读取：ScriptDocument 完整原 document/original_document、真实修订历史行、script entity ID/revision；历史行实际 commandId/actor 仅标作历史 provenance，不升级为完整 command 语义证明。历史行与当前 document/identity/revision 不吻合则拒绝固定，不从浏览器补造。

outline 分支额外核真正 `script.outline.apply` 命令的 scope/plan、script/entity 匹配和未撤销；saved 分支只证明实际保存修订。两者均固定实际 SHA 及来源方式。独立 proof 是“本次明确纳入这个已存原件”的凭据，**不是**重建旧 `script.save` 原请求。

按 ScriptDocument blocks/requirements/links 的实际顺序解析 stable shot ID，固定每个 shot 的当前实体 revision、原文锚、requirement/link/可选固定 Take/Asset proof；没有 links 不返回空集成功。核同分支对象类型、引用身份、当前锚点和实际 speaker/location 关联。相同 shot 多条覆盖引用要合并映射，不能丢掉任一 requirement。

缺项明确列出无有效正文、无 active coverage、未关联 requirement、已过期 anchor、非法/缺失 shot、超过 36 镜、未审覆盖。`readyForShotWork` 只表示可进入镜头制作（正文、1–36 个实际 shot、全部 active requirement 有合法映射），**不要求候选或 coverage 人审已完成**；后者另列 `coverageReviewRequired`，不伪装交付完整。结构合法但未建立镜头的手工稿可固定，并返回这些明确缺项。

旧 revision 源被后续编辑后，原 GET 保留原凭据；新 preview / 准入使用当前 revision 并拒绝 stale 请求。后续 adapter 派发必须调用当前源重核，不能拿旧 proof 当永不过期授权。

## 4. 实际包与校验

`skills/story-short/` 包含真实 SKILL.md、skill.yaml、输入/输出/动作 JSON schema、四阶段提示资源、三个结构模板、制作规则、正/反/恢复/局部重做/旧稿案例。metadata 显示 `experimental`、`executionAvailable:false`、明确尚缺安装及 domain 调度适配器，不能出现在已可执行目录里冒充完成。

独立 Go 包读取这些实际资源并严格校验 manifest 的固定 skill/version、逐文件 SHA/size、唯一规范路径、无遗漏/多余资源、资源引用存在、six-stage/typed-domain 约束及 schema/case JSON；CLI 仅校验并返回清单摘要。嵌入资源与磁盘同字节；旧 builtin 内容和 published hash 不变。

## 5. 文件边界和测试

新增 `skills/story-short/**`、`internal/storymethod/**`（如需要）、`internal/domain/story_method_source*.go`、`internal/data/story_method_source*.go`、`internal/httpapi/story_method_source*.go`、`cmd/story-method-package/**`、`migrations/056_story_method_sources.sql`；共享只加 server register / OpenAPI register 调用。不改 Production/CreativeDecision/Attempt/生命周期，也不改旧 Film source。

目标回归：实际手工稿命令→原件预览/固定→丢答 GET；实际 outline 来源→固定；无镜头明确缺项；1/36 与 37 镜边界；Unicode 原锚、重复 shot 多映射；跨分支/权限/撤权/撤销/修订冲突；并发同 ID 单行；同 ID 异 payload 阻止；所有原业务表前后相同；旧 Film wire hash保持；包缺文件/路径穿越/改资源/错 schema/坏示例失败。无真实 provider、无服务升级。
