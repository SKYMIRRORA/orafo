# Story 方法历史、恢复、结束与新片

状态：提交 Root 设计和接口审阅；不修改已封 30 文件，不写本批产品实现。

路径校准（R-1021-09）：下列四份源码来自原本机隔离工作树，未随Git交付；保留历史路径作来源记录，不能据链接推定当前机器可回读或这些旧行为仍为现行实现。

## 1. 已有事实与缺项

- Production 历史（原隔离树路径：`../../.local/backend-work-method-story-character-image-union-20261005-v1/internal/harness/production_http.go`）的 `GET /api/v1/runtime/plans?projectId&branchId` 只返回当前分支最近 100 项、包含所有类型，无游标与方法过滤。不能充当完整 Story 历史。
- Story 投影（原隔离树路径：`../../.local/backend-work-method-story-character-image-union-20261005-v1/internal/harness/story_method_projection.go`）已按当前项目/分支访问权返回真实六组、来源和结果包。原 actor 获得完整 admission，其他 actor 为 null；本包保留这个区别。
- 原控制（原隔离树路径：`../../.local/backend-work-method-story-character-image-union-20261005-v1/internal/harness/story_method_controls.go`）只控制一个 item/Run。`cancel` 不是整片终止。
- 父协调器（原隔离树路径：`../../.local/backend-work-method-story-character-image-union-20261005-v1/internal/harness/story_method_activities.go`）目前只有 waiting_input/running/succeeded，没有 Story 父 cancelled 出口。新片不能只凭某子项 cancelled 或 GET 失败放行。
- 当前 FE 已有完整原意图、canonical/hash 回执、手动 GET 恢复、终态归档与跨标签页锁。本包复用这些原语，不新建 scheduler、不改六组制作能力、不改已发布包哈希。

## 2. 用户路径

故事工作室头部新增“选择原制作”。按当前项目与分支读取服务端分页记录，显示实际目标/固定版本/时间/已确认组数和状态。原 actor 选择后仅 GET 原 admission、投影及操作证明；全部证明足够时可继续同一 Invocation，不因换设备永久只读。其他 actor 可按权限查看真实结果，不借用原提交证明。

完成后的“新建影片”，或未完成时的“结束本次制作，保留已有成果”，都保留旧原稿、操作历史、成功组和文件。结束是一个明确父域控制，先停止新派发，再等待原活动和未知结果核对。只有真实父 ended/cancelled 或完整已确认结果包，且本机无 pending/unknown，才可建立新空白草稿。建立草稿本身不调用模型或提交新 Invocation。

## 3. 最小只读历史接口

`GET /api/v1/projects/{projectID}/story-method/invocations?branchId=...&cursor=...&limit=20`

拟定 `StoryMethodHistoryPageV1`：schemaVersion、identity（workspace/project/branch）、items、nextCursor。item 为 invocationId、skillRef、goal、createdAt、parentState、lifecycle、confirmedGroups、totalGroups=6、hasAcceptedPackage、isOriginalActor。全部来自真实 accepted admission/父计划/组/包，不能由列表条数或 localStorage 推导。列表不返回 canonical、scalar 原请求或他人的 actor 恢复证明。

以 `(created_at, invocation_id)` 稳定 keyset 分页；游标绑定 identity 和过滤条件，限制 1–50 项。每页先校验当前 workspace/project/branch 访问权。无当前权限仍不可读历史。范围切换中止旧 GET，错误与空页区别显示。

## 4. 跨设备同 actor 恢复

仅凭初始 admission 不足以重建本片声音 context、已接受样片、首帧、采用与交付原操作。增加只读 `GET /.../invocations/{id}/records?cursor=...&expectedRevision=...` 原 actor 专用索引，返回 `{kind,id,state,recordedAt}` 与分页/固定 revision。kind 仅允许已实现的 source/admission/idea/media/sound/step/structure/candidate/group/control/reuse/package/end；不是任意 URL。

客户端逐项 GET 已有完整原回执，核 canonical、hash、scope、kind、完整 result 后恢复归档；received step 保留为原 pending，不能自动执行。索引中间发生 revision 变化则 GET 重读，不将半份记录当恢复完成。结果校验失败、缺失、HTTP 错误、原待决证据不足时保留原身份并说明具体缺项；不制造新 ID 绕开。

重新读取实际源/Run/提案后恢复编辑。未提交的旧设备本机文字不在服务器上，不能声称已找回；已保存原话/目标/业务结构从真实 admission/source 恢复。原设备已有 pending 优先保留并核对，不被历史加载覆盖。其他 actor 只读投影且不得请求或存入原 actor canonical。

## 5. 真正结束父 Invocation

拟定 `POST /.../invocations/{id}/endings`，严格 body `{schemaVersion:1,messageId,branchId,expectedInvocationRevision,reason}`。仅原 actor 且当前具备编辑权限受理。`GET /.../endings/{messageId}?branchId` 返回该原请求不可变 accepted/rejected/not_found 回执，包括 scope、request、canonicalRequest、requestHash、recordedAt。通用 403/404/transport error 不等价于 durable rejection。

接受只表示结束请求持久受理，不表示已经结束。动态状态单独放投影 lifecycle=`open|ending|ended`，保持原回执原字节不变。锁序维持 parent Production → project/member → branch → original Run/operation，不能反向。受理时固定原 scope/revision，持久 ending 请求和停止派发标记，并通过原 runtime outbox 唤醒原父协调器。

父处于 ending 后所有新增 idea/media/sound/step/group/redo/package 写入拒绝，只允许读取和既有原结果收尾。协调器在派发查询之前看到标记，禁止后续派发。原活跃 Creative Run 用既有控制/取消/ApplyInputs 路径，不制造第二控制循环、不产生新 provider POST。结果未知继续等原核验，不能靠 cancelled 标签抹去 unknown。

只有实际无 active child、无 prepared/running/unknown operation、所有已派发 Attempt 都有明确结果且原预算预留已按现规则结算，才在同父锁下提交 lifecycle=ended 与父 Run.Cancelled。已接受组、候选、交付包与所有旧 receipt 保持原字节；未确认候选保留为部分结果，不自动接收。尚未派发的原操作只能记录明确未使用并按原预算规则释放，不能把已派发费用清零。晚到 finish/retry 不能让 ended 再次 running 或派发；原结果可读。

完整 succeeded package 不需要结束操作，入口直接保留并新建。单项 cancelled 仍不满足新片条件。

## 6. 本机新片切换

同 scope/method 的 navigator.locks + CAS。写入并读回旧 draft/原 Invocation 归档，写入带稳定 newDraft/newInvocationId 的 fork 过渡记录，最后写并读回 active 指针，完成后清过渡标记。每次重新挂载先完成同一过渡，不再分配新 ID。任何写入失败保留旧制作及过渡，明确“新草稿尚未切换”。新旧全部原 journal 各以 Invocation ID 隔离，旧标签页不得复活 prepared POST。

新表单标题/原话/目标为空，选用当前明确安装版本；不复制旧 scalar 或悄悄升级原制作。用户重新填写并确认计划才受理新 Invocation。

## 7. 控件和状态

新增控件仅：选择原制作、加载更多、查看结果、继续这次制作、来源与记录、结束本次制作/原因输入/确认结束/返回、核对原结束请求或原结果、新建影片/建立空白草稿、完成草稿切换、返回当前制作。未知/ending 时新片禁用并解释；confirmed 与 partial 区分；协作者不呈现可写控件。

视觉沿已批准 ORAFO 深色/薄荷系统。390 宽按单列真实布局，字体至少 13px、交互至少 44px；不机械缩小桌面，不使用虚构封面，不在主流程展示 profile/UUID。

## 8. Owned 与验证

后端新增 history/record-index/end types、repo/http 和必要迁移；仅受限胶合 Story 投影、原协调器派发前 end guard、原注册。迁移号待 Root 统一预留，不动 C 的 definition/source/image material 文件。FE 在独立新 WORK 增历史/切换控件与模型，窄接 StoryMethodEntry/Studio/Journal；不改 sealed30。

实际 PG/HTTP：分页同时间戳/跨 branch/撤权/actor-null；索引→原回执全证明；丢 end POST 回答后 GET 不再POST；结束与制作并发、active/unknown 保留、真实 settle 后 ended、旧成功组和 receipt exact、late finish 不复活。实际 Temporal 一次原父等待→end→原子任务停派发→known completion→父 Cancelled。组件：跨设备同 actor 恢复后继续原 ID、其他 actor 只读、原 pending 不被覆盖、fork 各窗口失败重新挂载只生成一新 ID、旧 tab 不能复活、完成/ended 后第二部影片空表。真正供应商/正式环境不在本包测试范围。
