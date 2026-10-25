# R-1024-03：固定参考来源核对复用调用方事务

2026-10-25。承接标准 Brief Tx 读取提交 `9896c2b719ba103491fedf240c634e539b6ac885`，在自有 `unfinished-image-batch/orafo` 树做第三个独立后端修复。整批图片135和上一轮Brief Tx实现、验证计数均冻结不改。root负责集成、中央记录及生成合同。

## 实际故障与修复

真实标准桥接、MaxConns=1、原8秒deadline下，`POST /runs` 的普通固定参考图受理确实失败。原调用链是 `Repository.Create → lockReferenceAdmission(tx) → checkPinnedReferences → PinReferenceInputs → validateBranch(Pool) → Pool.Acquire`；调用方已持唯一连接，参考核对又借Pool，尚未走到标准Brief resolver就已等待。旧HTTP边界回400及 `context deadline exceeded`，0 Run、0 attempt、0 hold、0供应商调用。原堆栈及回执保存在 `.local/pin-reference-tx/admission-max1-red.jsonl`，不是理论推断。

只把这条原参考核对接到已有显式Tx读取器：

- `pinReferenceInputsWith(query, load, ...)` 共用原逐句逻辑。普通公开 `PinReferenceInputs` 仍传Pool及原LoadBrief；私有Tx入口只在显式配置 `LoadBriefTx` 时传调用方tx及同tx读取器。未配置时精确走原Pool/custom路径。
- 复用上一轮生产标准 `ResolveBriefInputsAuthorizedTx`，保当前actor/project权限；不在事务内调用Pool版CheckProject。旧 `SetBriefLoader` 清除Tx hook的规则照用，自定义回调及其原错误不被标准实现替换。
- 三处已持tx的调用接 `checkPinnedReferencesTx`：ReferenceRuntime受理，以及Prompt预览保存、模板版本发布。它们原有project/member、branch/target/source锁及顺序保持；没有新增锁类型、扩大锁范围或新增Run/费用账本。
- binding ID/修订、role、版本策略、source entity/Take修订、asset ID/hash/MIME/字节数/尺寸、ProviderPath及完整DeepEqual均保原比较。固定历史不追随新selected Take；current策略变化仍拒绝。整图/裁剪、模型和用途限制未放宽。
- CharacterMethodMedia、StoryMethodMedia、FilmSelection的原专用检查分支不改；事务外的预检、真实二进制读取和发送末门仍走各自原路径。旧unknown先读原attempt，不重新钉来源、换operation或派发。

## 实际验证

专用PG55440独占，只使用并清理由fixture创建的schema。以下均为真实PG、Go handler或本机httptest供应商回环，没有启动API/worker持久服务，没有外部模型或新付费调用；本机测试账本不当真实供应商结算证据。

```powershell
# ORAFO_TEST_DATABASE_URL 仅指向本轮获准专用PG；不可用55432。
go -C backend test -p 1 -parallel 1 ./internal/harness -run '^TestPinReference|^TestReferenceHTTPFrozenSourceAndIdempotentCandidate$|^TestReferenceCurrentChangeAndUnsupportedRolesBlockBeforeDispatch$|^TestReferenceProjectLockSerializesDispatchWithSourceEdit$|^TestReferenceLateOutputRetainedButRevocationPreventsPublishing$|^TestReferenceUnknownOutcomeNeverReposts$|^TestReferenceVideoHTTPRecipeAndInjectionGuard$|^TestPromptAuthorPGFrozenPreviewSourcesAndMissingZeroCalls$|^TestPromptAuthorPGDefaultRollbackKeepsAcceptedVersion$|^TestBriefTxStandardSingleConnection$|^TestBriefTxStandardBatchSingleConnection$' -count=1
```

- 同一MaxConns=1受理、原8秒deadline首绿日志 `admission-max1-first-green.jsonl`。完整单项执行接收原PNG字节和原固定版本，一次原operation只调用本机供应商一次，重读不多扣；输出保候选、未selected。
- 两个真实事务占满MaxConns=2，显式标准Tx路径各用原连接完成相同参考投影；旧Pool/custom fallback保原8秒等待，取消后Pool可重新使用。用例不通过增大timeout或隐式替换自定义回调规避问题。
- 实际单连接Prompt编译保存和版本发布都完成，预览的reference及render hash回读相同，0供应商调用。
- 固定/当前版本策略、hash/尺寸不符、binding修订过期、unsupported role/crop、当前membership撤权的Pool/Tx错误分类一致；custom setter清旧Tx，原自定义错误保留。
- 首次派发已是unknown后，修改原素材并替换两种新读取器；再次执行只回原attempt，读取器不被调用，保原参考投影及一次原供应商调用。
- 首轮 `pin-first-suite.jsonl` 的三条reference.update反例缺少旧命令要求的source expectedRevisions，属于测试夹具错误；按原CAS补齐后 `contracts-second.jsonl` 六个子例全部通过，没有放宽产品校验。故障日志保留，不把首轮记为通过。

最终 `.local/pin-reference-tx/final-pin-and-compat.jsonl` **18顶层+10子例全通过，0fail/0skip**；其中新Pin **8顶层+10子例**，其余10顶层为已有Reference/Prompt/Brief兼容用例。按该最终日志去重，前面的红绿/夹具修正运行不重复计数；原135/BriefTx的冻结计数不并入本轮。

`go -C backend test -p 1 ./cmd/api ./cmd/worker ./cmd/creation-skill-worker -run '^$' -count=1` 只编译三个命令通过，日志 `commands-compile.jsonl`，未运行持久服务。55440已显式归还root，原容器只读审计 `test_schemas=0`、`other_connections=0`；55432/55439未使用。暂存diff与数据留家检查见实际提交回执。

## 边界

这是已证实固定参考路径的事务连接复用，不代表全部Runtime辅助查询均改造。只提供旧Pool/custom回调的调用者仍须自行明确提供等价Tx实现；本轮不会猜测或替代其授权语义。没有修改135、API DTO/生成物、普通队列/slot/hold/报价、原模型配置、裁剪支持、采用或共享部署。

root另行审查并修复HTTP依赖失败/提交结果未知的分类，本提交不改 `harness/http.go`，旧8秒400红日志继续按原版本留存。此分支不单独推送，交root按实际SHA整合；中央六账和.wolf不由本子任务修改。
