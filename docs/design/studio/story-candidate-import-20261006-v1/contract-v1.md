# Story 跨计划真实候选复用

父源是已封 Comic 基础 1393（ea83a04a352dad47b33579bcda2788f03523f35c1536333daaabf57dd8494c88）。只在新独立 WORK 实现。旧 Story 方法、旧 Run、已接收 proof 和同计划 sample-reuse 均保持原义。

## 用户动作

1. 当前 direction/sample/coverage 的未派发条目可查看同项目、同分支、同实际主体/Shot 的历史已接收图像。列表来源是原 results、生产计划、Run、Take、Asset，不是前端猜测的素材池。
2. 选择某一原结果并执行只读 `candidate-import-check`。原 invocation/result/Run/Take 全 ID 必须明确。服务器校验旧完整接收证明、旧固定 plan digest、Run 成功且无未明 Attempt、原生成 provenance、实际 PNG/JPEG 的完整解码与 SHA。旧计划结束不使真实资产失效；不要求旧 plan 的旧源快照仍是当前 head。
3. 检查同时固定新计划 source digest、目标 item/generation 和三层修订。人工明确说明本次是否适合当前原稿，再以 checker digest 提交 `candidate-imports`。这是新计划的人审接收，旧计划审核只证明来源曾被接收，不继承质量结论。
4. 新建当前计划自己的 result 与原 actions 的 canonical 完整回执。后续仍走已有 take-select、reference-direction、group-check/group accept 和覆盖审查。这里不自动采用、不自动确认整个组。

## 持久与兼容

- 首批仅真实 PNG/JPEG 图像，来源阶段 direction 或 sample/coverage 且角色 direction/shot；不把 first-frame、声音或结构结果混入。不跨分支、不换主体/Shot、不接任意外部 Take，不递归导入导入结果。
- 当前 `StoryMethodCandidateCheckV1` 新增 optional `importedFrom`，空时 `omitempty` 保留旧 JSON/hash。当前 proof 的 Action 指向新计划，原 Run/Take 仍真实原 ID；importedFrom 保留旧作用域、invocation/plan/result/checker/Run/input/Take/Asset 完整固定来源。
- 原 story_method_actions/results 即为权威记录，无新调度器/新 head/迁移。item 可引用已完成的原 Run 作来源，但不写入新 story_method_operations 或 runtime_outbox，不把它变为当前计划子运行。投影明确导入来源。
- 新动作只支持 applied/not_found 的真实回执，沿已有候选接收语义。错误不是伪造 durable rejected；网络不明先 GET 原 ID，只有明确同 ID 原内容重试。临时权限/读错不换 ID 重派。
- 原 request/canonical/hash/RecordedAt 原样恢复；新 actor 需当前项目写权限；只读恢复需项目读取及原操作 actor。原资产和历史记录不可改。

## 事务与并发

所有涉及两计划的写入先按稳定 ID 次序取得原 production advisory locks，再项目权限/分支、原 action ID 锁。真实文件解码在数据库锁外，随后同事务重新核对完全相同 proof/source/revisions。

只允许新 item 为 waiting_input、当前 generation 无 Run、无原 operations 或未明外部请求；不覆盖已派发/正在核对/已接收条目。原旧预算、分配、时限全部不动；新计划不计图像/provider 使用、不退款、不扩容。显式本地接收不会触发任何外部请求。

## 验证

真实 PG 创建原方向/样片、真实本地 HTTP 图片供应商产生原 Take，原接收后新计划重新检查与人工接收；实际新组检查及原 take-select/reference 使用通过。核旧计划/Run/Take/Asset/分配不变，新增无 provider/outbox/Run。覆盖旧证明篡改、不同主体/分支/项目、权限撤销、旧 unknown、当前 stale、同 ID 冲突/并发、丢响应 GET、当前 review 不继承、原同计划 sample-reuse 回归。旧失败日志与后续修复证据保留。
