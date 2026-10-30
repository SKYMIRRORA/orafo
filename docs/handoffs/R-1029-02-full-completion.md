# R-1029-02 全面开发完整 — 执行交接

2026-10-29 建立。用户原话：把缺失、做的不够好的部分全面开发完整。执行队列＝[页面设计审计](../design/2026-10-28-page-design-audit.md)64项剩余（先P1后P2）＋[未完成任务总交接](2026-10-24-unfinished-tasks.md)32组。台账行 R-1029-02，分支 `codex/full-completion-20261029`。

## 边界（与总交接一致，不重复询问）

- 共享部署/迁移/发布仍唯一 CLI；付费模型、支付渠道、用户视觉与另一实体 ACK 按原门；费用/采用/unknown 原 ID 不改。
- 每项：先红后绿（vitest/Go 定向/普通 App 可行部分），同次登记台账/README/CLAUDE/AGENTS 清单，实际提交推送并双 ref 回读；不以文档、检查或静态 disabled 冒充已开发。

## 进度

### 已闭环（源码+测试通过，主站共享发布与视觉另验）

1. **G01 未知 hash 提示**：`web/app/page.tsx` 新增 `unknown-route-notice` 轻量说明（「链接 #xxx 无法识别，已回到首页。未发送的草稿和当前内容都保留」＋知道了关闭）。不 replaceState，后退与草稿保持。
2. **G02 未知开发者入口**：`resolveDeveloperRoute` 对不再匹配的 `developer/*` 返回 `{tool:null,hash:'#developer',unknown:true}`，页面提示「已不存在或已改名」并展示六工具总览；旧书签（`#transfers`、`#developer/agents/<id>` 等）映射不变。
3. **G05 开发者中心总览**：`DeveloperOverview`（六项名称/用途/真实入口卡片，不虚构运行统计），`#developer` 即总览；工具页保持六工具顶栏。

验证：`developer-navigation.test.ts` 6/6 通过（新增 unknown/总览断言）；全 Web vitest 5218 通过/1 原 skip；web typecheck 通过（顺带修复后到合并带入的 `personal-agent-workspace.tsx` `time(undefined)` 一行类型错误，机械修正）。

### 第二批（C12/W07，源码+测试通过）

4. **C12 剧本编辑器文稿内查找**：新增 `lib/orafo/script-editor-find.ts` 纯函数（字面/大小写、CRLF 原始偏移、上限、循环步进、钳制）＋工具栏查找入口＋查找条（Enter 下一处、Shift+Enter 上一处、Esc 关闭、命中计数）。查找只定位不改稿；编辑态关闭后回到打开前的光标；阅读态给全部块加锚点后可滚动命中。
5. **W07 传输台刷新保筛选**：`retainTransferProjectFilter` 保留仍在新列表中的项目筛选，仅切换账号/工作室或目标项目离开列表时回退「全部」。

验证：find 6 项与 transfers 筛选断言通过，全 Web vitest 5225 通过/1 原 skip，web typecheck 绿。

### 第三批（W05/W14 闭环＋W10 助手就绪，源码+测试通过）

6. **W05 存储页待核对导入直达核对**：`readArchiveImportOperationById`（GET-only、严格回执校验、不编造文件信息）＋存储页每行「核对原操作」按钮，回显状态/预留/原项目；续传仍须工程菜单重选原 ZIP。
7. **W14 本人反馈检索/折叠/继续读取**：后端 `/support/feedback?before=` keyset（created_at,id）游标＋`nextCursor`（openapi 同步，数据层 PG 分页/越界/隔离测试先红后绿：游标少返回一行反例已修）；前端 `filterSupportFeedback`＋折叠摘要＋「继续读取更早反馈」。
8. **W10 估算价目 pin**：`billing-estimate.ts` 固定 `api-cost-2026-10-19` 快照与 25/2310/4970/12390，billing-center 接线待并行会话账单改动落库后补。

验证：web typecheck 绿；support-feedback 18 项、billing-estimate、project-archive-import、transfers、script-editor-find 等定向测试通过；后端纯测试与 PG 定向（幂等/隔离/分页）通过；全 Web 5229 通过/1 原 skip/2 项失败归并行会话 skill-detail 文案改动（非本批引入，随其修复）。

### 第四批（W10 接线＋W11 闭环，源码+测试通过）

9. **W10 页面接线完成**：billing-center 全部估算文案/aria/用量对比表/加油包卡片改用 `billing-estimate.ts` 固定快照（`api-cost-2026-10-19`，发布于 2026-10-19），旧「2026-10-16」参考日期已替换；实际生成仍按原报价。
10. **W11 订单检索/筛选/完整编号**：订单列表新增完整编号/方案名检索＋状态筛选（待支付/已到账/已取消）＋完整编号显示与一键复制；待支付原订单仍可前往支付/取消，不新建替代订单。

验证：web typecheck 绿；billing/billing-estimate 定向测试通过；全 Web 回归另跑。

### 第五批（对齐并行审计 R-1029-05 的三个 P0，源码+测试通过）

11. **B-01 P0 死路修复**：归档列表点卡片/「继续创作」先 `store.load` 再打开（`projectNeedsLoad` 助手＋测试）；`view==='editor'` 且 active 缺失时渲染「工程未载入或已归档」显式提示＋去已归档恢复入口，不再整块空白。
12. **D4-01 P0 不响应修复**：设定器「写一场分镜」确认按钮的禁用与提交前置同源——`confirmBlockedReason` 由 workspace 计算（已受理/未解析/预览失效/写作中/本机未确认/权限待核对），按钮 disabled＋`aria-describedby` 指向常驻缺口说明；submit 被拦时写入 error 而非静默 return。
13. **D5-01 P0 状态不一致修复（前端部分）**：保存改编设定/资料修改/章界前，若已有总纲则先弹确认条「总纲与已写分集将失联，正文保留在服务器原记录」；保存后分集页空态改为「总纲与当前设定已失联」并给回设定重新生成路径，不再谎报「还没有全剧总纲」。服务端保留旧总纲版本/旧集只读回看仍待接（记入剩余）。

验证：web typecheck 绿；`project-open` 测试通过；全 Web 回归另跑。

### 第六批（R-1029-05 首页 A 组三个 P1，源码+测试通过）

14. **A-01**：`resolveCreation` 新增 `explicitKind`——首页「图片/视频」按钮显式选择的类型在句子没有作品关键词时优先（不再静默建出图片工程）；关键词与故事启发仍优先于按钮。测试覆盖「无关键词+显式视频→video」「写短剧/画海报时关键词仍胜出」。
15. **A-02**：首页两处多窗口草稿恢复入口接线——`page.tsx` 与 `studio-home.tsx` 的 `EditorDraftStatus` 去掉 `snapshot.error &&` 门槛、不再清空 alternatives、传入 `onRestore`（`restoreHomeDraft`/`restoreOptions`），「另有 N 份窗口草稿 · 恢复这份草稿」真正可用。
16. **A-03**：首页项目列表三态接线——`StudioHome` 接收 `listPhase/onRetryProjects`，loading 显示「正在读取」，error 显示「项目暂时没有读出来 · 再试一次」（直接复用 `retryProjectList`），不再把读取失败渲染成「没有项目」。

验证：web typecheck 绿；creation-brief 测试 10/10；全 Web 回归另跑。

### 第七批（R-1029-05 B-04/B-05/C-01 三个 P1，源码+测试通过）

17. **B-04**：项目素材库接 `listError/onRetryList`——项目列表读取失败显示「项目列表没有读出来 · 重新读取项目」（复用 `retryProjectList`），不再渲染成「先选择一个作品项目」。
18. **B-05**：创建副本带 per-project pending（菜单项禁用＋「正在复制…」），`duplicateProjectRemote` 把同一副本的 operationId 放进 `Idempotency-Key`（后端 /projects/import 本就按该键去重），失败重试复用同一 key，不再多出同名副本；测试覆盖键复用/新键/缺编号报错。
19. **C-01**：工具「模型未配置」状态接线——目录卡片对创作工具用 `creativeToolCapabilityGaps(tool, capabilities)` 显示「缺少模型」（title 列缺口），详情「开始之前」与制作表单顶部常驻缺口说明（text.generate/image.generate/video.generate/audio.tts），仍可只建空工程；`capabilities` 经 LocalTools 传入目录。

验证：web typecheck 绿；creative-tools 73 项、projects-duplicate 3 项通过；全 Web 回归另跑。

### 第八批（R-1029-05 C-02 本机侧/C-04/C-05，源码+测试通过）

20. **C-02（本机侧）**：技能收藏 key 改为按 `workspaceId:userId` 分账号（`orafo.skills.starred.v1.<scope>`），换账号不再共用同一份收藏；提示改为如实「已收藏到本机（当前跟随本机浏览器与账号）」。**服务端持久化（ServerPreferences 增字段＋列迁移＋CAS）需要 CLI 迁移窗口，已记为剩余缺口**：迁移后沿用 composerModels 的「旧客户端缺字段保现值」合并语义。
21. **C-04**：连接详情在状态未就绪/待核对时主按钮禁用并如实标「未就绪，本页不能开通／状态待核对」，侧栏补「开通与配置由本机服务管理员处理，本页不能开通」，不再把「准备创作工程」做成永不触发的假门。
22. **C-05**：视频引擎能力读取失败不再空 catch——并入 `engineError`，连接页出现「暂时无法读取连接状态 · 重新读取」复用现有错误条。

验证：web typecheck 绿；全 Web 回归另跑。

### 第九批（R-1029-05 B-02/C-03，源码+测试通过）

23. **B-02**：灵感「以此开始创作」现在把静态参考图 fetch 成真实图（data URL 走既有 `commitNew` 参考上传管线：`prepareReferenceImage`→`store.addReference`），创建后工程里有这张参考原件；读取失败时如实提示「将只按文字描述创建」，不再假装带入。
24. **C-03**：技能详情「需要准备哪些材料」从只读说明改为受控输入——必需项未填时提交禁用并列出缺项，填写后与创作要求合并（合计 600 字校验、计数器同步）一并带入工程。

验证：web typecheck 绿；全 Web 回归 5236 通过/1 原 skip（同 2 项并行 markdown 失败，非本批）。

### 第十批（R-1029-05 D4-02/D4-03，源码+测试通过）

25. **D4-02**：阅读态文稿查找现在定位到所属块——每个块带 `data-line`，`scriptFindAnchorLine` 选 ≤ 命中行的最近锚点，命中落在段落中间也能滚动到位；查找条显示「命中在第 N 行，已定位到所在段落（第 M 行起）」，找不到锚点时如实提示。7 项 find 测试覆盖锚点选择。
26. **D4-03**：文稿写满 24,000 字后加粗/斜体/列表/标题层级不再静默丢弃——`format()` 超限时 toast「这里已经写满了，格式没有写进去。原输入保持不变。」，与语音写入超限反馈一致。

验证：web typecheck 绿；find 测试 7/7；全 Web 回归 5237 通过/1 原 skip（同 2 项并行 markdown 失败，非本批）。

### 第十一批（R-1029-05 I4-06/H-05/I1-02，源码+测试通过）

27. **I4-06**：评论区输入上限与提交校验统一为 1000 字（`maxLength` 2000→1000），超过时发送按钮禁用并在表单内说明「已超过 1000 字，请缩短后再发」。
28. **H-05**：模型卡片「复制模型编号」有落地反馈——成功切成对勾并 aria-live 播报「已复制 <id>」，失败如实报「浏览器不允许写剪贴板，请手动选中复制」，不再吞异常。
29. **I1-02**：导演台位置 X/Y/Z 与朝向数字框改为字符串草稿态（`DirectorNumberInput`，text+inputMode=decimal）——允许「-」「2.」中间输入，失焦/回车解析提交，Esc 回到原值，小数点和负号不再被吞。

验证：web typecheck 绿；全 Web 回归 5237 通过/1 原 skip（同 2 项并行 markdown 失败，非本批）。

### 第十二批（R-1029-05 I4-04/I4-05/D4-04，源码+测试通过）

30. **I4-04**：社区点赞/收藏成功不再清空游标与已加载页——分页重置 effect 只随 tab/q/format/topic 变化，列表保持当前页不回跳第一页。
31. **I4-05**：举报提交成功在弹窗内给「举报已提交，待审核处理」回执，不再只关窗无反馈。
32. **D4-04**：折叠创作右栏后不再丢状态——折叠条常驻「正在阅读文稿…／失败：<原因>／有 N 项需要确认」aria-live 摘要，忙时提供「停止」按钮，取消不必先展开右栏。

验证：web typecheck 绿；全 Web 回归 5392 通过/1 原 skip（0 失败）。

### 第十三批（R-1029-05 G-01/I3-01/E-01，源码+测试通过）

33. **G-01**：小拍图文助手草稿不可提交（冲突/待核对）时发送按钮与 Enter 都按 `server.canSubmit` 禁用，send() 兜底把 `snapshot.error/server.error` 写入状态行（role=alert），不再静默 return。
34. **I3-01**：帮助「问题反馈/联系我们」在会话未核对时显示「登录状态待核对，恢复后可填写反馈」占位说明，不再点了什么都不出现。
35. **E-01**：资产页项目全部读取失败时不再伪装成「先创建一个项目」——空态改「所属项目未读到」＋「重新读取项目」按钮；上传按钮在 failures>0 且无项目时禁用并带 title 原因。

验证：web typecheck 绿；全 Web 回归 5392 通过/1 原 skip（0 失败）。

### 第十四批（R-1029-05 D4-07/I1-03，源码+测试通过）

36. **D4-07**：分类面板不再自造成功文案——`onGenerate` 改为返回受理结果，父层被拦（historyBlocked 等）返回 false 时面板如实写「没有发出：当前不能生成，原因见右侧对话区」。面板与父层接线均已改；script-editor.tsx 的父层返回线因该文件正被并行会话编辑，随其下一次提交入库（面板可优雅降级）。
37. **I1-03**：导演台 `updateBoxes` 在范围断言失败时把「账号或存档范围已变化，编辑已暂停。本页修改仍保留」写入保存状态行（role=alert），新建/改名/删除/打组不再静默失效。

验证：web typecheck 绿；全 Web 回归 5392 通过/1 原 skip（0 失败）。

### 第十五批（R-1029-05 I4-01/I4-02，源码+测试通过）

38. **I4-01**：侧栏「探索」区新增「创作者社区」入口，走 `#community` hash（pushState+hashchange），社区不再是手改 URL 才能到达的死角。
39. **I4-02**：灵感广场挂载真实社区推荐 `CommunityRecommendations`（/community/feed · recommend，含失败重试与空态），首页灵感现场与社区真实作品并存展示。

验证：全 Web 回归 5405 通过/1 原 skip（0 失败）；web typecheck 除并行会话在改的 model-catalog.ts 一处 WIP 错误外无新增错误。

### 第十六批（R-1029-05 H-01，源码+测试通过）

40. **H-01**：通道钥匙弹窗不再把「读取失败」伪装成「正在读取」——新增弹窗内 `keysStatus`（error/ok）：读取失败显示原因＋「重新读取钥匙槽」重试（role=alert），保存成功/失败的回执也直接落在弹窗内，不再被 modal 盖在页面正文后面。

验证：全 Web 回归 5405 通过/1 原 skip（0 失败）；typecheck 除并行会话在改的 model-catalog.ts 一处 WIP 错误外无新增。

### 第十七批（R-1029-05 E-02/I1-01/D3-02/H-02，本机 vitest asset-management 5/5）

41. **E-02**：资产整理页 `recoveryBlocked` 可解除——损坏/范围不符时展示摘要；有 commandId+projectId 可「查询原批次回执」；「清除本机恢复记录并解除暂停」只清 sessionStorage，不宣称取消服务端批次。
42. **I1-01**：导演台机位视角禁用调度工具并说明只读预览；快捷键 V/R/S 在该视角不再切工具。
43. **D3-02**：商品视觉包只读身份在状态区明示，需编辑/owner；已有制作记录仍可查看。
44. **H-02**：同岗位媒体制作授权失败/未开通时不再整块消失——错误/未开通/读取中三态 +「重新读取媒体授权」。

验证：`asset-management.test.ts` 5/5；`tsc` 仅既有 `model-catalog.ts` WIP。

### 第十八批（R-1029-05 D4-06/I4-03，源码+测试通过）

45. **D4-06**：制作准备新增「这项不用」（skipped）——不建对象、不引用，只把决定写入准备文档（`entityId:""/state:skipped/revision:0` 并入 schema），写入分镜前置视其为已处理；「采用到这些已有分镜」旁列出未处理项名并说明可创建/引用/跳过。测试：跳过不产生 entity.create、重读后状态保持（script-preparation 22/22）。
46. **I4-03**：首页「灵感现场」如实标注为平台创意示例（每卡「· 示例」＋说明行「不是社区真实作品」）并给「去社区看真实作品」入口，不再把写死数据当真实作品。

验证：全 Web 回归 5406 通过/1 原 skip（0 失败）；typecheck 仅并行会话 model-catalog.ts 一处 WIP 错误。

### 第十八批（R-1029-05 H-04，已入主线）

43. **H-04**：开发者「确认并运行此岗位」后可暂停/停止。实现（本会话写入 control/controlRun/测试后由并行会话在其提交中补齐 planRevision 缺失守卫与第 4 条测试）已随其 PR #12 合入 origin/master `3ca172ee`：`DeveloperAgentRunClient.control(admission, "pause"|"cancel")` 先读原运行核对 scope 与 planRevision 再发 `/runtime/runs/{id}/inputs`，已结束返回 false，缺 planRevision 拒绝；页面「原任务与结果」新增「暂停后续/停止后续」并立即按原回执刷新。定向测试 30/30。本会话本地收据 6299b548 因内容已被 #12 覆盖，不再重复推送。

验证：origin/master 精确回读 3ca172ee，control/planRevision 守卫与按钮均已在远端；定向 30/30。

### 第十九批（并发闭环核验，R-1029-05）

并行会话批次与本会话实现合并推进后，逐项在源树核验闭环事实（不再重复实现）：

- **B-03**：项目素材库三按钮已接真实定位通道——`setCanvasOpenIntent`（focus/script/poster）＋workbench 消费 `takeCanvasOpenIntent`（workbench.tsx），随 `c2a32d78` 合入其分支（尚未见推 master，待核）。
- **G-02**：小拍本地面板 localPanel，随 PR #12 入 master `3ca172ee`。
- **G-03**：消息深链补拉去掉 owner 短路，directFetch 四态（idle/loading/error/missing）+「重新读取」+ 仅在确实缺失时提示归档/筛选，已在 master `3ca172ee` 回读确认。
- **H-03**：运行与评价/版本比较的工程/分支手填 ID 已改选择器（ScopeFields 选择＋手动回退，creative-team-center.tsx），team-scope-picker lib 与测试入库。
- **H-04**：开发者运行暂停/停止（见第十八批）已入 master `3ca172ee`。
- **A-04/D1-01/D1-04**：并行批次 `c2a32d78`（新对话/图像模型/object_text 应用），本会话不重做。

验证：当前树全 Web 回归 5429 通过/1 原 skip/0 失败；typecheck 仅并行会话 model-catalog.ts(171) 一处既有错误，本会话相关文件零错误。

### 第十九批（R-1029-05 G-02/H-03/H-04；本批只交非画布，B-03/D1–D6 交给 o6）

47. **G-02**：小拍非图文场景也固定用 `localPanel`（快捷指令/草稿/语音/停止），不再在非海报场景切到 `personal-agent-compact` 空壳；个人智能体仍由标题栏入口打开。
48. **H-03**：核对已在 `team-scope-picker` 落地——真实 `GET /projects` + `GET /projects/{id}/branches`，本批未再改（库里有）。
49. **H-04**：开发者智能体运行 `control(admission, pause|cancel)` → `POST /runtime/runs/{id}/inputs`（`messageId/kind/expectedPlanRevision`）；读回执缺 `planRevision` 抛 invalid；终态返回 false；UI 提供「暂停后续／停止后续」+`.dar-run-controls`。测试含 pause/cancel 带 revision、终态拒绝、缺 revision 拒绝（developer-agent-runner 31/31）。

验证：`vitest lib/orafo/developer-agent-runner.test.ts` 31/31。画布相关 B-03/D1–D6 本批未动（Kane 交 o6）。

### 第二十批（o6 Batch1 画布 P0/P1，2026-10-30 Asia/Singapore）

50. **B-03**：项目素材库「定位画布 / 打开剧本 / 编辑图文」不再一律 `openProject()`——经 `canvas-open-intent` 写入 pending，Workbench 打开同项目后分别 `focusNode` / `openScript` / `setPosterEditId`；单测覆盖 intent 替换与跨项目隔离。
51. **D1-01**：`askOrGenerate` 把作曲器选中的 `quotedImageModel` 传入 `pendingImageGeneration` / `runImages`（与直出报价路径一致），不再只报价不带模型。
52. **D1-04**：助手 `object_text` 不再被滤掉；`onApplyText` → `applyCanvasTextAction` 核对工程/分支/节点与 snapshot `targetRevision` 后 `patch(title,prompt)`，失败如实 toast、不假写入；纯函数门闩单测。
53. **A-04**：侧栏「画布工作台」改为 `startNew('agent')` 打开新建对话框，不再静默 `commitNew(... blank:true)`；tip 同步。
54. **已核（本批未改码）**：D1-03 文本节点发送键诚实提示「输入即写入」；D2-02 `portNodeAt` 可点卡身 + `linkRefusal` 非法组合不再报「已连线」。D4-06 见第十七批。未动 gateway/pricelist/SoVITS。

验证：`vitest` canvas-open-intent + canvas-object-text-apply 通过；未 push。

### 第二十一批（o6 Batch2 画布 P0/P1，2026-10-30 Asia/Singapore）

55. **D2-03**：`fitCanvas` 只适应当前画板 `nodeOnCanvas` 节点（辅节点仍计入）；不再把其它画板节点算进视野。
56. **D2-04**：`focusNode`（含 Ctrl+F 查找与生成历史定位）若目标在其它画板，先 `selectCanvas` 再取景，避免空白视野。
57. **D1-05**：历史定位带 `takeId` 时打开候选预览或原任务；音视频预览改为可播 `controls`（诚实：无 URL 仍占位）。
58. **D4-05**：角色设定「移除这位人物」。
59. **A-05**：`commitNew` `createInFlightRef` 连点提示「正在创建项目，请稍候」。
60. **D3-01**：媒体发送无模型时 toast 说明，不再静默。
61. **D1-02**：`filterComposerSkills(mine)` 仍无自建源；空态改为说明原因。
62. **已核（本批未改码）**：D2-01 语种/采样率/格式经 `audioOutput` → `createSpeechRun.speech`；非 speech 音频卡保持诚实未接提示。

验证：`vitest` canvas-boards / canvas-open-intent / canvas-object-text-apply / composer-picks 相关通过；未 push。

### 下一项（按队列）

- D2-05/09、D1-06～09、D3 其余 P2；D5/D6 与制作卡体系另排。
- G-03；D5-01 服务端部分；C-02 服务端持久化（待 CLI 迁移窗口）。
- 旧 64 项审计剩余与 32 组总交接继续。

## 交付记录

- 2026-10-29 第一批（G01/G02/G05）：提交 `21bbc9261429fc221dafd165055039108cfb7856` 已 atomic 推 GitHub master 与 `codex/full-completion-20261029`，两 ref ls-remote 精确回读同 SHA。合包验证：web typecheck 绿、vitest 5218 通过/1 原 skip、features:check 通过（143 现行需求）、plan:validate 0 阻断；docs:check 断链 5 条全部指向并行会话 R-1029-03 尚未入库的[智能体模块全面分析](../design/2026-10-29-智能体模块全面分析.md)，与本批无关，随其登记入库后消除。并行会话在共享清单/台账/README 的 R-1029-03 行按原文保留，未接管其三个新文档。


## 10-29 source E并行源码整合复核

2026-10-29，R-1026-02 source E 固定635整合：正常合入635317f9136145d8475c7ff69f5deb954f31b598，保双方作者及C2邀请兼容、时间与未知路由修复；E另含C2冻结后新增的查找、传输筛选及各页功能文案，不是pure-doc或C2同字节候选。四处P2已窄修：错误保持caller的原任务恢复指引、字面查找保原UTF16索引、阅读命中定位最近前置块、Enter保持查找框焦点不改正文。pure16、既有8组78项、studio、完整类型及Vite2899模块/20.82秒均exit0；同一隔离夹具四case原源全部失败（exit1），最终源4/4通过（exit0）：连续Enter保查找焦点/正文0改写，Esc只关查找、保整体与原光标，三类多行块锚均定位；API/程序传输0、原源/夹具零漂移，自有浏览器和服务器均已关闭。 后端/CLI/脚本/锁文件严格同C2，目录845/2289/767及手写排名不变，不重跑Go或重生catalog。C2 e91da7f826ee0ac2597ddc39667e32c142e0517b仍是R08唯一冻结运行候选，E只待主root正常Git发布及双ref回读。

C12原源复现Enter两次改稿、Esc落到整体关闭及段落/列表/代码第二行不定位；查找工具函数Unicode偏移和通用错误丢失原任务恢复指引亦有原红。原源pure16中3失败/13通过（exit1），窄修后16通过（exit0）；上述组件反例来自自有离线夹具，不是actual主站复现。既有78项、studio与最终type/build各自范围分列，全Web历史5225/1skip不借作E全量证明。

D此前atomic发布被non-FF拒、两个远端ref均未变，旧C0/C2/D证据保原时点。最新已获12:02Z运行回执为actual82017 dirty/head145、364表/129账本，非本源集成/CLI所apply；R3旧稳定后失败，q窗与邀请已关闭撤回，恢复仅方案未授权reset，本轮收费0，后续actual以唯一CLI新回执为准。源码检查不替专业模型、原生修稿/复验/CAS采用、视觉及另一机ACK。
