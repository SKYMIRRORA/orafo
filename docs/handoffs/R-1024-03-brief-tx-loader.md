# R-1024-03：标准 Brief 读取复用调用方事务

2026-10-25。承接整批图片后端 `118acbd88045cf49ecf25c8c8c83760ebff8cec6` 暴露的通用简报读取自借连接问题。本轮为独立第二个后端提交，继续自有 `unfinished-image-batch/orafo` 树；135迁移、整批准入协议与前一批计数均不改。root负责集成及中央记录。

## 问题与实际修复

普通单项的 `PrepareAttempt` 已持事务连接、Run与项目锁，再经 `checkBrief → LoadBrief → Store.ResolveBriefInputs → Pool.Begin` 借另一连接。真实标准读取器、MaxConns=1、原8秒deadline的单项用例失败，供应商调用为0。只增加超时或换一个默认快照会掩盖问题。

本轮复用原 Brief/Run/attempt/operation/报价/hold，不增加接口、父Run、表或模型权限：

- 新增可选 `BriefTxLoader(context.Context, pgx.Tx, Scope)`、Repository/Service的 `SetBriefLoaderTx`。未配置Tx hook时仍调用原 `LoadBrief`，不猜测自定义函数等于标准Store读取器。
- `SetBriefLoader` 明确清除旧Tx hook。生产按“先普通、再Tx”成对安装；读取器替换不会继续悄悄使用旧标准回调。旧直接 `Repo.LoadBrief` 赋值的现有fixture没有预装Tx hook，保持原回调语义。
- `CheckProjectTx` 保原 `Store.CheckProject` 的读授权和 `not_found/项目不存在或无权访问` 分类：核当前project/workspace及原actor未停用membership。owner/editor/reviewer/viewer、归档可读、错actor/workspace与停用都与原Store方法实测一致；它不授予生成或编辑权。
- `ResolveBriefInputsAuthorizedTx` 先作该当前授权，再调用原快照实现 `ResolveBriefInputsTx`，全程只使用调用方tx；没有在tx里调用Pool版CheckProject。
- `PrepareAttempt` 在既有domain/invocation/creative parent锁之后、memory/Run锁之前按 project→membership持share。包括同operation并发准备，不能等拿到Run后再倒置去拿项目。原真正的attempt/unknown回读仍由Activities在此写路径前处理。
- 五个已持tx的Brief检查点接可选hook：普通PrepareAttempt、PromptRuntime、ReferenceRuntime，以及两处Prompt authoring。固定引用等其它原校验继续保留，不更改内容、采用、模型或费用规则。
- 标准生产桥接已成对接入 `cmd/api/runtime.go`、`cmd/worker/main.go`、`cmd/creation-skill-worker/main.go`。批次未配hook时保原118专用同tx检查；配标准hook时同样走当前授权的标准读取。

复用的上下游仍为当前作用域的正式简报/参考→原冻结Run输入→原attempt写入。现有源锁、production/method/model及发送末门保持；只读取新快照核对原版本，不用新正文覆盖原冻结输入。

## 实际验证

独占55440，只创建并删除自行命名的测试schema。无API/worker持久启动、无共享主库修改、无付费调用/采用/unknown重派。供应商仅httptest本机图片回环。

```powershell
# ORAFO_TEST_DATABASE_URL 需指向获准的专用PG；不能用55432。
go -C backend test -p 1 -parallel 1 ./internal/harness -run '^TestBriefTx|^TestPromptAuthorPGFrozenPreviewSourcesAndMissingZeroCalls$|^TestPromptAuthorPGDefaultRollbackKeepsAcceptedVersion$|^TestReferenceProjectLockSerializesDispatchWithSourceEdit$|^TestProtectedImageAdmissionCapabilityAndWorkerSourceFence$|^TestImageBatchUnknownRetainsAgedSlotsAndCancelWithSingleConnection$|^TestProviderGateRefusalSettlesAttemptWithoutDispatch$' -count=1
```

- 最终 `.local/brief-tx-loader/final-brief-and-compat.jsonl` **14顶层+18子例全部通过，0skip**；其中新增BriefTx **8顶层+18子例**，另6个原Prompt/Reference/Protected/Batch/Provider兼容顶层，不混前一批135的独立计数。
- `.local/brief-tx-loader/single-max1-red.jsonl` 保真实原8秒失败与0供应商调用；`single-max1-first-green.jsonl`保同8秒转绿。没有放大deadline。
- 两个事务真实占满2/2连接：标准Tx回调各用自己的连接完成；仅旧Pool回调保原8秒等待行为，取消后Pool可重新使用。自定义回调、原错误分类、setter清旧Tx均验证，未靠隐式标准fallback通过。
- 真实源writer先持project、修改Brief，再在新读取器等待期间取得同Run锁；新路径不持Run等待项目。实际membership撤权等待提交后按原not_found拒绝；源修订变化仍BRIEF_REVISION_CONFLICT。两者0attempt/0budget/0供应商，原冻结输入完整保留。
- 普通单项及批次均用真实标准Brief、MaxConns=1走通；原unknown在源和模型/读取器后来变化后仍只回原attempt，不调用新的读取器、不重派。普通旧unknown积分hold行为保持，未借本补丁改其slot政策。
- 新旧两条真实普通单项的实际Gateway.Request在扣除各自原operation ID差异后逐字段相同，原价25×2在隔离账本结算一次；不把本机回环记成真实付费供应商验收。
- api、worker、creation-skill-worker三个命令只编译通过，未启动它们。暂存diff检查与数据留家检查另见实际提交回执。

55440已归还root，原容器只读审计 `test_schemas=0`、`other_connections=0`。55432/55439未使用。

## 边界与交付

仅标准生产桥接显式使用新hook；旧自定义回调自行借Pool的行为没有被替换，需其调用方显式提供等价Tx实现。所有原Brief必需项、参考消费与版本比较共用原逻辑，错误分类不放宽。

这不是全部Runtime辅助读取的连接池改造。`checkPinnedReferences → PinReferenceInputs` 等独立旧路径仍需先以真实标准桥接/单连接建立自己的反例，不能从本轮普通单项/批次证据推断它们都已通过；下一步由root另派，不并入已冻结计数。

本子分支仅源码和隔离测试完成，尚未共享部署、未推单独任务分支；交付SHA以本轮Git实际提交及root集成回执为准。未更新中央六账、.wolf或生成合同。
