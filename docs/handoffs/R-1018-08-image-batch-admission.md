# R-1018-08 / 总交接第19项：普通同卡多图整批准入

2026-10-25，关联 R-1024-03。用户授权继续完成总交接；本次由 reconcile 负责后端，root 统一集成、中央记录与生成合同，relations 另树负责前端。本分支从 `d278aa146f37a85e738005facb4fea29d309a84c` 建立，目录为 `unfinished-image-batch/orafo`，分支 `codex/unfinished-image-batch-20261025`。未修改原共享/R12工作树、服务或主库。

## 实际用途与复用

- 所属：会员产能、Runtime 图片生成。普通同一卡片的一次 2–4 张确认，不能先提交部分、再因名额或窗口次数不足丢掉其余项。单卡数量 1/2/3/4 来自 Workbench 恢复条件及图片报价限制；原 `>4` 确认还包含多卡总数，不据此扩大本接口范围。
- 复用原 `CreateRunRequest` 普通图片字段、实际能力/模型路由、作者/工作室/工程/分支/目标及参考闸门、Run/event/start outbox、原 `runId-step-0001`、`billing_inflight`/`billing_admit` 和原按子任务冻结的积分账。
- 上游：前端显式确认的完整原报价、batch ID、有序 child IDs 与原 body；下游：现有 Runtime worker、原候选 Take 与原 Run 查询。没有新增父 Run、模型调用、采用或自动重派。
- 权威：135 两表仅证明不可变批次成员与准入结果；每个原 Run、attempt、hold、用量和输出仍是原权威。新增表按 `runtime_` 家族归 runtime，不进入工程快照、分支复制或 ZIP 文档。
- 本子分支交付为后端“库里有”。普通 App 接线、生成的 OpenAPI/TS/CLI、集中台账及共享部署由集成回执分别记录，不能由本后端专项代替。

## 冻结协议

`POST /api/v1/runtime/image-batches`：

```text
{ schemaVersion: 1, batchId, projectId, branchId, targetObjectId,
  items: [ordinary image body, ...], expectedQuote }
```

`items` 只能是同卡 2–4 个普通 image/delegate/maxSteps=1/maxImages=1 请求，除 `id`、可选 `sessionId` 外完全相同。字段白名单为 id/sessionId/projectId/branchId/targetObjectId/goal/modality/mode/size/budget/referenceAssetIds/referenceFence/imageCapabilityId/imageProvider。不接局部修图、固定人物、短片、个人/岗位/Canvas/方法/Prompt 等专用控制；单项及旧路径保持，超范围明确拒绝，不能回退逐项派发。省略 sessionId 时执行身份稳定取 child ID，原 request 不回填。省略能力/provider 也不改成默认字段。

`expectedQuote` 是原 `{version,credits,estimate,lines:[{sku,model,calls,perCall,credits}]}`，服务器按真实 route/size/参考重算完整单卡合并行并比较，不能只核总价。同 ID 任一原 body、children、顺序或报价变化为409。

`GET /api/v1/runtime/image-batches/{batchId}?projectId=...&branchId=...`：当前 fresh read 与原作者/完整范围核对，只读返回原回执；源后来归档仍可读，成员已停用则拒绝。POST保持当前 edit-only，viewer不借回放获得写入口。

成功记录的 POST 为202，GET为200，回执为：

```text
{schemaVersion:1,batchId,requestDigest,state:'accepted'|'rejected',
 code?,message?,request:original body,quote,
 children:[{ordinal:0,runId,operationId},...]}
```

accepted 仅表示整批准入；rejected 是已确定容量/窗口不足，children为空，没有本批新 Run/slot/hit/hold。坏体400、权限401/403、同身份变体或源/报价冲突409、不确定503。404/503都不是“旧请求从未发生”的证明，unknown只查询原批；不得改 ID、自动 POST 或凭新环境404放掉旧 unknown。响应私有 no-store，并在输出前重新核对当前身份。

摘要针对原 JSON，而非 Go struct 默认值展开：递归对象键按 UTF-16 排序，数组保序，字符串按 JSON.stringify 转义（HTML、U+2028/U+2029保持实际字符；字面反斜杠 u 序列保持原文），仅接受安全整数。保留字段 presence/null；新 item 的 null 明确拒绝。重复键、非精确大小写字段、任意 map 控制、尾随 JSON、孤立代理、非法UTF8、深度>32和256KiB以上输入明确拒绝。三条 Go/前端共用黄金向量在 `image_batch_types_test.go`。

## 事务、首派与恢复

原精确合法回执在新档位、报价、容量和 slot 创建前返回。新批用 batch xact advisory、排序 child 原身份锁、workspace **FOR NO KEY UPDATE**，然后复用 project→membership→branch/target/reference 的原锁。NO KEY UPDATE仍与原计费/成员工作区锁互斥，并允许旧 project-first 写入需要的 workspace FK KEY SHARE；没有靠日常锁超时回避倒置。实际 PG 同时验证旧项目写入与成员撤权。

同一 SQL 事务写 N 个原 operation slot、N 窗口 hits、N Run/accepted event/start outbox 和135回执/成员。第 N 子项或 Commit失败回滚零增量；Commit已发生但ACK丢失返回503，原 GET找回相同批次与 children。任一 child ID已是普通旧 Run（即使 body相同）也整批409，不能认领或部分复用。

只原子受理权限、容量、窗口和原任务。不前移 `ReserveProvider`，不承诺整批余额冻结或供应商全部成功，不改变报价/积分权限。worker原 attempt/unknown回读先行，首 claim 核 journal+child+digest+作者/scope+原 slot，跳过 generic Admit计数，仍按原 operation冻结一次积分。发送末门在 Meter等待后重核控制、当前权限、实际源/参考字节、固定route与原报价；撤权、暂停/取消或源/route变化均不发送替代请求。

已受理批次不因降档重算或失败，但后续新批按当前档位。只有新 batch 未决 slot免于旧20分钟清理，容量占用查询同步包括这些旧槽；正常单项/旧 Run 的 generic unknown处置不变。unknown保原 slot/hold；明确 not_dispatched/已结算终态才释放。原cancel回放与终态清理先结束 Run事务再借池，MaxConns=1可用。没有物理删除、按年龄推断未写、换ID或补发。

135：`runtime_image_batch_admissions` 与 `runtime_image_batch_items`，没有改动已发布123–125或认领数字别名。`document_catalog`全迁移覆盖、真实 ArchiveSnapshot及 branch.create 排除新账本已验证。

## 验证与原始失败

独占 `127.0.0.1:55440/orafo_root_final`，只使用测试自行创建的 schema，所有 Go PG测试 `-p 1 -parallel 1`，无持久 API/worker或真实付费。测试源可直接复跑：

```powershell
# ORAFO_TEST_DATABASE_URL 指向获准的专用测试库，不能指向55432。
go -C backend test -p 1 -parallel 1 ./internal/harness ./internal/data ./internal/httpapi -run '^TestImageBatch|^TestDocumentCatalogCoversMigrations$|^TestProviderGateRefusalSettlesAttemptWithoutDispatch$|^TestAdmitLimitsWorkspace$|^TestAdmitReapsOnlyThisWorkspace$|^TestReserveSpendsSoonestAndSettlesOnce$|^TestProtectedImageAdmissionStrictDecoder$' -count=1
```

- `.local/image-batch/final-verified.jsonl`：harness **17顶层+19子例**、data **5顶层**、httpapi **1顶层**，全通过、无skip；含原计费与单项兼容。
- `.local/image-batch/final-wire-and-compile.jsonl`：最后字符串/严格wire/零参考空数组兼容的定向测试，及 api/worker 编译；后续窄参考 PG回执在 `final-reference-delta.jsonl`。生成合同与普通页面不在本子分支运行。
- 最后 `final-cancel-proof.jsonl` 三个PG顶层通过，复核真实admission、单连接unknown/原cancel重放与持久伪造成员取消；`cancel-membership-red.jsonl` 保原错删兄弟slot的2→1红例。释放也必须由不可变journal成员/完整scope证明，不能只信Run.data。`accepted-receipt-example.json` 是该轮真实PG/HTTP返回的合成fixture回执，非用户账户或共享服务证据。
- 两轮去重覆盖合计：harness **18顶层+19子例**、data **5顶层**、httpapi **1顶层**；最后引用兼容与取消成员delta分别复跑，api/worker最新源码再次只编译通过，`data:home:check`通过。没有全后端或全Web冒称本轮重跑。
- 真反例：未订阅2张整批拒绝、两个批抢最后容量、同批并发、变body/顺序/旧child、窗口不足、原quote完整行冲突、伪造HTTP/持久binding、第N insert失败、Commit rollback、已提交丢ACK原GET、已受理降档、Meter后暂停/取消/撤权/源变/真实reference.delete/route变、unknown丢网络响应、25分钟后槽保留、原cancel同ID回放、账号晚回/fresh拒绝、源归档后原GET、原件可读、真实快照/分支复制。
- `.local/image-batch/maxconns-red-stack.jsonl` 保原8秒失败及调用栈：PrepareAttempt持tx→checkBrief→标准BriefLoader→Pool.Begin自借。仅新batch二次检查改同tx `ResolveBriefInputsTx` 后原8秒真实通过，未扩大timeout。
- `.local/image-batch/canonical-literal-red.jsonl` 保字面 `\\u003c`/`\\u2028` 被盲替换的真实红例；改逐字符JSON字符串编码后三黄金通过。`pg-first.jsonl`、`pg-second.jsonl`和后续fixture失败均保留，未覆写为成功。

## 尚未越过的边界

普通前端写前持久化/原GET恢复由另树交付，不能把组件或后台fixture当已共享上线。本轮供应商只用 httptest本机回环，真实模型质量、收费、部署和用户评阅均未冒充完成。SQL与供应商不是跨系统原子事务，未知结果可能继续占用容量；无安全证据时不能自动回收。

本次同时暴露旧通用 PrepareAttempt/LoadBrief 的同类自借风险；当前仅新batch分支修复，原单项行为未借本批改动。集成代理已要求后续独立 Tx-aware BriefLoader hook，必须保标准当前权限检查与自定义loader兼容，另跑新旧单连接/并发池耗尽/撤权源失效，不并入本批证据。

Git交付提交、测试库释放与最终集中合同由后续实际回执补记；本文件不提前宣称已推送或共享部署。

本子分支PG已实际释放：原容器只读核 `test_schemas=0`、`other_connections=0`，55440归还集成代理；没有碰55432/55439。通用BriefTx hook等待独立下一delta，不混当前源码或计数。
