# 十分钟作品执行与导出核验

本轮按用户明确目标支持 600 秒作品，采用 **60 镜 × 10 秒、10 段 × 6 镜**。以下区分已经验证的技术事实与仍需真实制作验收的内容。没有付费生成十分钟作品，没有起停共享服务。

## 1. 现状与选择

| 环节 | 源码事实 | 本轮处理 |
|---|---|---|
| 原起稿 | `web/lib/orafo/film.ts` 原仅 30/60/90 秒、固定镜数；`film-run.ts` 原按网格识别 | 主代理与创作代理增加 600 秒和分段范围，不把全部六十镜塞进一个文字结果 |
| 文字预算 | `backend/internal/harness/types.go:79` 默认 4096 token，硬上限 16384；默认 Run 期限 900 秒 | 每段一个独立原 Run ID，最多六镜；一个镜头生成 Run 的 900 秒不是整部片的总制作期限 |
| 长片范围 | `film-long.ts` 保存首段 source 中原 60 镜 ID，再生成十个冻结范围 | 后续不按用户当前显示顺序重配 ID，携带同一 Bible 与上一段末状态 |
| 实体与画布 | `studio.ts` / `mapping.ts` / `diff.ts` 没有六镜数组截断；原 `createProject` 输入类型未含 600 | 主代理接新类型与入口；普通实体命令和 board item 命令仍是后端持久化路径 |
| 计划存档 | `film-plan-journal.ts` 原 16 项/1MB 上限不适合十段及明确失败历史 | 主代理扩为 32 项/4MB，原 ID 在 POST 前保存，分段 plan 和 range 逐段冻结 |
| 状态恢复 | `harness/repository.go` 原列表只取最新 100 条 | 新可选 cursor 分页；前端 `listRuns` 串行读完，不把旧的在途/未知任务当作消失 |
| 制作批次 | 原制作面板可连续提交整个目标集合 | 主代理增加六镜窗口、单批容量、重新确认时复核在途；已受理票据等待取回也需占用窗口 |
| 视频能力 | `gateway/media_provider.go:88` H3 为整数 4–15 秒，H3-Max 为 5–15 秒 | 保持供应商规格；10 秒在本地实际 outbound JSON 被验证，不声称真实账号已生成 10 秒 |
| 图片与首帧 | 图片没有媒体时长；已采用关键帧是 PNG/JPEG，视频专用 fixed firstFrame | 首帧图片不能当作“10秒源视频”；视频源实际长度需足够覆盖时间线使用区间 |
| 时间线 | `timeline.ts:96` 新媒体可按实际视频长度取较小值；已有 placeholder 晋升会拒绝源不足 | 若真实源短于计划，应显示缺口并明确修镜长或重做，不得把静默截短的成片称为十分钟 |
| 渲染限制 | `media/plan.go:20` 上限 150 usages、1小时、4GiB 源、150次 probe、20秒编译；计划本体 ≤2MiB | 60 画面+60声音=120，保留30片段余量，不扩大既有资源边界 |
| 导出期限 | `render_plan.go` 实际编码 45 分钟；`workflow_plan.go:73` 活动 50 分钟、心跳30秒 | 600秒本身无需把所有活动期限全局延长；预览90秒期限也不等于成片最长90秒 |
| 调度/取消 | Creative worker 4 个活动槽；控制活动已取消纯排队180秒总期限 | 不预先创建六十个900秒 Run 等待；按窗口准入，原票据续取，取消仍是本地取消，不能承诺供应商撤回 |

`story-short` 方法另有 36 镜上限，已有 `long_video` 方法是已有长视频再剪。两者均没有在本轮被偷换成一句话十分钟生成路径。

## 2. 新运行分页契约

```http
GET /api/v1/runtime/runs?projectId=P&branchId=B&limit=100&cursor=C
```

```json
{"runs": [], "nextCursor": "opaque-server-cursor"}
```

- `limit` 可省略，默认 100，允许 1–100。旧调用仍收到 `runs`；没有下一页时省略 `nextCursor`。
- cursor 使用不可变 `created_at DESC, id DESC`，时间相同也不会漏条或重复。
- cursor 精确绑定当前 workspace/project/branch；它不是授权凭据，每页仍走原项目、个人子任务和专用运行可见性检查。
- 最终分页实现先应用原有可见性，再计数与发出游标。内部按 keyset 扫描隐藏行，但公开 cursor 只锚定已可见的 Run，防止 base64 解码泄漏私人子 Run 的 ID/时间；全隐藏历史返回空数组且无 cursor。此收敛由并行个人智能体审查代理补齐。
- 遍历开始后新增的更晚 Run 留待下一次首页刷新，不重排已有遍历。
- `listRunsPage(projectId, branchId, {cursor?, limit?})` 是单页纯 GET 接口。
- `listRuns(projectId, branchId)` 保留原签名，最多串行读100页；遇网络失败、重复ID、重复cursor、跨范围回执或超过上限，整次拒绝，调用方保留上一份状态，不能把半份列表当作已完成。
- 此接口不建 outbox、不发送 input、不创建供应商任务。

后端修改仅 `harness/run_list_page.go`、原 `http.go` 的 GET handler、`httpapi/run_display_openapi.go`；未触碰本轮其它代理的实体 properties 一致性校验。

## 3. 真实 600 秒媒体专项

新增 `backend/internal/media/film_long_delivery_test.go`，显式 opt-in：

```powershell
$env:ORAFO_TEST_FILM_TEN_MINUTES='true'
$env:ORAFO_FILM_LONG_DELIVERY_EVIDENCE='<一个尚不存在的绝对目录>'
go test ./internal/media -run '^TestFilmDeliveryRealTenMinutes$' -count=1 -v -timeout 30m
```

实际执行 **PASS 83.58秒，package 90.304秒**。证据位于 `evidence/long-film-20261018/technical-600s/`。

| 检查 | 实际结果 |
|---|---|
| 编译输入 | 60个画面usage、60个独立声音usage、120个source身份、60条中文字幕 |
| 来源说明 | 6个10秒颜色卡视频和1个2秒测试音，被多个有独立身份的技术素材引用；不是120个独特生成文件，未衡量120个不同SHA的冷probe性能 |
| 编译输出 | 600000 tick、15000帧、28800000个立体声sample frame |
| 真实编码 | `RenderFromPlan`，1920×1080、H264/AAC |
| 完整视频读数 | `ffprobe -count_frames` 读取15000帧，video duration 600.000秒 |
| 片尾声音 | 590.75–591.75秒真实解码1秒，440Hz幅度超过阈值，最后一项声音未丢失 |
| 片尾字幕 | 591秒原视频抽帧 `last-caption-frame.png`；已实看“第60镜，十分钟技术验收。”完整可见 |
| 片段边界反例 | 追加到151 usage被拒绝 |
| 字幕越界反例 | 末字幕终点600001 tick被拒绝 |
| 模型/项目写入 | 0供应商调用、0业务项目写入、0服务生命周期操作 |

原 MP4 约600秒的技术证明不能代替：十分钟真实剧情完整、60次真实生成、角色场景一致性、对白节奏、口型或商业质量。下一次真实模型复验仍按用户已批准的30秒六镜及仅C3改动进行。

## 4. 分段 journal 的独立反证

新增 `web/lib/orafo/film-long.test.ts`，真实 journal、真实长片控制器和 v2 parser，仅 mock 每段 fill/recover，不调用 API 或模型。

十一项通过：

1. 全10段、每段6镜，原60个ID和600秒总长不变；每段 persist 完成前尚未 ack。
2. 后九段携带同一 Bible、十段大纲和前段的实际结束状态。
3. 第三段 POST 结果未知后刷新只读取原 ID，总 create 保持10，不出现第11次生成。
4. 第四段远端 flush 连续失败两次，即使页面已乐观应用、重放 `wrote=false` 也不能标为已落库；第三次成功后才继续。
5. 同范围并发双击只有一条完整 flush/ack 驱动链。
6. 修改 pending shot UUID 的反例被拒绝。
7. pending Bible 缺失或换角色的反例被拒绝。
8. 修改上一段末状态的反例被拒绝。
9. 只重排显示顺序仍使用首段原ID范围；换掉原镜实体ID则停止。
10. 第一段尚 pending 时重排显示，只从 journal 原 source 恢复原ID；`recoveryOnly` 恢复本段后停止，不 POST 下一段。
11. 没有原 Run 的 `recoveryOnly` 不创建首段任务。

审计发现的 flush/ack 问题由主代理修复：**ready 后必须重新得到成功的 persist，不能把 `changed/wrote=false` 当作远端已保存证明**。scope 级 promise 与可用的浏览器 Web Locks 负责串行控制器；这不是服务端通用计划主权系统。

## 5. 600 秒覆盖门禁

新增纯模块 `film-600-coverage.ts`，由 `film-export.ts` re-export。只有 agent 项目中严格60镜、每镜10秒时启用，普通手工短片保持原剪辑语义。

- `film600Coverage(project)` 冻结60个镜头ID及每镜10000 tick，`assertFilm600Assembly` 在生成装配命令前检查实际被使用 take 的 MIME、源入点、播放速率和已探测时长。
- 9.8秒真实视频不能静默缩成9.8秒，也不能延长末帧充当10秒；错误明确指出“第N镜不足200毫秒”。尚未制作的10秒 placeholder 与明确静态图片另有既有语义，不能伪称生成视频已到位。
- 时间线已有 usage 时检查该 usage 的实际旧 take，而非实体较新的已采用素材，避免误判。
- `assertFilm600Plan` 在 prepare 和 start 前核对真实 Go 计划中每镜对应 visual usages 的完整10秒区间、全片600000 tick/15000帧；其它实体叠加不能掩盖本镜缺口。没有编造或修补服务端计划。
- 8项独立 coverage 测试通过。与长片 journal11项、前端分页5项一起，最近三文件24项通过。此门禁接在本轮网页600 profile装配/导出；不是更改通用Go时间线允许用户制作短片的契约。

## 6. 普通媒体 Run 的连续性执行门禁

`harness/film_continuity.go` 在 Run、event、start outbox 的同一准入事务中冻结当前 typed设计及实体/关系版本。`PrepareAttempt` 在新增 paid dispatch 之前复核，普通画布单目标 image/video 共用；未宣称所有专用方法工作流已经覆盖。

- 人物/场景图片消费各自完整设计；首帧仅消费起态、景别、轴向和人物场景身份，不消费动作、终态、运镜或旧混合 Goal/Brief。
- 首帧普通图片数组必须恰好等于本镜实际关联人物/场景的已采用图片集合，最多3张；缺少、多带、重复、旧 typed来源或关系不一致均不能新派发。
- 视频消费完整 from→to、单次动作和相机；必须本镜 confirmed fixed firstFrame。修改动作/终态/运镜可以复用同一符合起态的固定帧。
- 实体/relation版本用于本轮派发 fence；来源语义 fingerprint 保留身份、设计、构图与起态，忽略ZIP导入重映射的物理实体ID。完整物理来源与版本仍在冻结 Source 中审计。
- `provenance.requestGoal` 保留原客户端需求，`provenance.prompt` 保持实际发送文本，两者明确分开。实际 `referenceInputs` 也冻结供工程导入后按源身份/SHA核对。
- 原 accepted ProviderJob 在 `ExecuteStep` 的既有快路径先进入 `retrieveProvider`，不重编、不重派。实际专项在 accepted_pending 后改机器人设计，仍仅GET原票据、下载有效5秒本地H264、注册旧设计的未采用candidate；POST仍只有原1次。候选不自动替换现有 usage。

`film_continuity_runtime_test.go` 与独立 provenance 测试：真实随机schema PG、真实HTTP admission、实际本地Seedream/H3 outbound、FFmpeg有效视频归档，最终模板4顶层+4反例通过18.565秒，日志 `evidence/long-film-20261018/runtime-stage-final-tests.log`。人物单人全身/纯灰底、场景无人、不镜像、数据不画成文字等规则由服务端投影自身保留，不依赖被排除的TS Goal。没有付费模型，测试显式本地 DownloadClient 不冒充生产下载守卫验证；原loopback守卫另有既有专项。

另新增 opt-in `TestFilmStageReadOnlyPlannerReceiptAudit`，只读审查实际 M3 receipt：不改计划或项目、不发模型，先转换符号ID作 domain 校验，再输出完整首帧/视频字数。真实第二候选所有提示词均未超限，但camelCase灯具ID、缺失动作演员与4句对白等错误被如实拒绝，失败日志与JSON保留在 `evidence/continuity-chain-20261018/live/model-repair-stage-audit.*`；此失败不被其它绿项覆盖。

## 7. 其它已执行检查与交接

- `TestRunListHTTPRecovers245RunsWithStableTiesAndFilteredPages`：真实隔离PG/HTTP，245条同时间Run、隐藏空首屏、遍历中新插入、跨branch cursor和错误limit、零attempt/outbox/model，PASS4.24秒。
- `TestRunListCursorRejectsMalformedAndCrossScope` 与 `TestRuntimeRunPaginationOpenAPIPreservesOriginalCreate` 通过。
- `runtime-pagination.test.ts` 与旧 `runtime.test.ts` 18项通过；最新 long/coverage/pagination 三文件24项通过。
- `TestTenSecondFirstFrameVideoUsesExactProviderDuration`：H3和H3-Max两种本地HTTP outbound精确10秒、原PNG首帧/adaptive不变，取回只GET原票据，3秒/16秒在POST前拒绝；PASS，无付费调用。
- 初轮 typecheck 记录了并行在途 FilmPlan/studio 字段；本测试自身 Session fixture 缺role/csrf已修。最终全局typecheck由主代理在各方类型冻结后统一执行。
- 本轮故意没有抢先再生全局catalog，等待 Entity.properties 与公开契约冻结；新分页必须进入最终OpenAPI/TS generated/CLI source hash。

仍交主代理核对的页面入口：通用“核对原方案”长片入口应委托同一 long driver，避免绕开分段链校验；明确重做截断失败必须携带原 `range`；`PROVIDER_RETRIEVAL_PENDING` 的已受理票据仍占制作窗口。用户编辑后的真实时间线是导出的事实来源，计划600秒不授权私自补黑帧或拉长音视频。
