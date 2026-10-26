# R-1026-06 页面整理与主页面交付

## 任务与分工

- 用户2026-10-26原话要求重做截图中的草率页面，并用新UI技能优化画布主页、订阅等；明确同步问题是多个Codex开发聊天代码没有进入主页面，并确认目标为当前电脑 `http://localhost:5173`。本文件为本轮对话摘要，不是完整聊天导出。
- 本任务现行编号统一为R-1026-06（页面与对应前端交付）；原任务分支临时R03/R04与主线架构咨询/工程审查撞号，安装则统一为R-1026-05。主线CodeGraph R01、harness R02、架构咨询R03和工程审查R04保持，编号校正不是用户改口。
- 根代理负责集成、工作室概况/侧栏/消息帮助兼容、公共文档、Git和最终实际页面；页面代理分别负责账户动态及首页/空画布/订阅，交付代理负责命令与测试。源分支 `codex/ai-design-skills-20261026` 从6e1770fd接续，安装记录06a356ac已推任务分支；fresh主线现ffbabe9a，最终正常集成另核。
- 原共享工作区为2041f1a5/dirty，原WIP不重置或清理。只对明确核对的本次前端UI做备份/哈希守卫更新；不启停API/worker/数据库，不部署到10.88.0.6，不派付费模型或新建订单。

## 系统关联与实际接入

| 项目 | 本轮接线 |
| --- | --- |
| 用处 | 创作者能清楚找到消息、帮助、设置和制作入口；用户能在同一本机主页面看到已验证的界面，不再只看各聊天候选 |
| 位置与复用 | 复用StudioHome、CanvasStart、PersonalCenter、AccountCenter、ActivityNotices、BillingCenter、原消息台与帮助文档；新CSS限制在所属组件，不重造生成/账户/账单 |
| 上游 | 现有session/工作室、项目、原GET能力/用量/账单与任务状态；所有价格、身份、容量均来自原输入 |
| 下游 | 原onStart/onProject/五空画布回调、原项目打开、账单choose→确认→purchase以及原消息/帮助操作；新的布局不自动生成或采用 |
| 接入 | canonical源码与actual旧API兼容候选分别验证；actual当前627路径、fresh main735路径，有108缺口，不能将最新整包Web直接挂旧API |
| 验收 | 沿真实当前服务/源码冻结、类型构建、隔离UI与实际localhost页面回读；候选、发布指针、实际运行与用户视觉认可分开记录 |

## 根因与本机现场

actual 5173为原共享目录Vite43332，父 `node scripts/dev.mjs`91656；API2072，HTTP身份2041f1a5f3b4.dirty、迁移136_project_collaboration.sql，live/ready均200。本机没有旧交接记载的静态冻结目录和controller/pin，不能用其他机器旧回执解释本机现状。

已在原目录忽略的 `.local/ui-main-sync-20261026/baseline` 固定666个前端/构建输入和原字节清单；candidate沿此源只移植本次UI。旧菜单缺新profile API，兼容版保原UUID/AccessKey/成员Dialog及原回调，删除未接占位；不会把canonical AccountCenter新增API强加旧后端。帮助兼容视图为本地只读指南，无新增后台服务。订阅完整带入已确认的五档白底简洁彩边，只重排视觉；原hooks/refresh/choose/purchase/cancel逐字保持。

## 已完成验证与实际边界

- 两份源码均已类型/生产构建通过：canonical2754模块，兼容candidate2523模块；兼容生产类型排除未复制的测试fixture，不能称冻结树全测试类型通过。
- 账户菜单/动态和账单隔离浏览器3项通过（48.1秒）；补齐当前缓存GET夹具、StrictMode多次读取后重试和隔离登录，使测试不碰共享账号数据。首次旧夹具失败保留，不写成首跑通过。
- 原账单/控制台定向10例通过。统一静态发布命令16项专用检查通过，后续补公开图片来源说明.md回归；路径、锁、CAS、API身份、旧assets和Cookie正文保全有独立覆盖。
- 新静态服务启动两次被自动审批拒绝，均未执行，返回仅blocked by policy；没有改命令继续启动该服务。prepare/publish可形成199文件、23147054字节的已核包指针，但该指针不是实际主站发布。改用已有Vite的受控UI源更新与可回读版本sidecar，不新起发布服务。
- 实际主页面、三宽目视与源更新已收口，见末节；Git按最后正常集成回读，用户视觉仍待评阅。

## 统一交付方式

后续聊天先读取同一主仓和本文件/CONTRIBUTING，分别交代源码是否合入、兼容UI是否构建、实际5173是否更新；不把工作树预览当已发布。静态包命令为 `npm run frontend:delivery -- prepare/status/publish/serve`，所有路径与API均显式；本机serve被审批阻断，本轮不用它启动。

已有Vite走新增live-source命令的plan→人工审阅文件清单→expected摘要apply→HTTP/浏览器回读，原件先完整备份，源有并发漂移即拒绝。具体命令和本轮计划/已应用摘要由根收口。公开版本记录只含版本/时间，不包含本机路径、登录或API秘密；页面检测更新只提示，不自动刷新未提交草稿。

## 接续与Git

公共记录、模块与细项锚点同次更新，生成投影重建。原其他任务和独立仓库不夹入提交。最后根代理审阅、按路径暂存、检查数据边界，先推任务分支，再fresh主线正常集成并回读。实际SHA从Git历史核对，不改写06a356ac或CodeGraph已推历史。


## 2026-10-26 17:45 SGT 实际主页面收口

21个UI源按666文件完整字节基线和计划4277445b应用到原运行源，原件/inode均留在live-backups。随后按当前677文件基线只精修三文件c450e20f，再单独修订阅CSS后段覆盖的标题对齐cdadaace。最终HTTP `/frontend-delivery.json`为 `cdadaacee1b0acab8239a7416cfc40d5ba73a80128738cfad7d68efd38ec0c72`，source=R-1026-03/04，publishedAt=2026-10-26T09:45:07.238Z；sidecarMatches=true、locked=false。静态包8a543指针没有被启动上线。

实际主站已核首页、工作室概况、个人菜单、帮助指南与订阅五档。1440/390/320有界：320菜单范围12..308、五卡16..294，无卡内和整页横溢；帮助可搜索/分主题并复制问题说明，不新增反馈发送。主站实见“界面有更新”，只点稍后刷新，没有自动reload。精修后订阅标题中心714.8与弹窗中心720吻合（滚动条差）。验收图原根 `.local/ui-main-sync-20261026/main-subscription-final.png`不进Git。空画布保原五回调，本轮不为目视创建共享样本。

可审阅的兼容源补丁与原/新字节索引是 `deploy/frontend-overlays/R-1026-03-legacy-ui.patch` 和同名JSON，只表达旧API的有界UI移植。未来重新冻结actual，不能复用旧666清单冒充现状。canonical新AccountCenter布局保留，但本机旧API缺/auth/profile，兼容菜单继续原设置和成员/密钥Dialog，不冒充新接口已部署。

本机Vite8.0.13源码独审确认未导入public JSON本身不触发full-reload；其他模块热更新边界单列，不承诺任意代码变化都保留DOM。用量重试放WorkspaceUsage子组件，保持旧HomeContent hooks顺序。656个非本批基线源逐字不变，API2072、worker37060、原父91656及二进制hash复核保持；未重置Git/原WIP、未生成收费任务、订单或消息发布。

后续命令以 `npm run frontend:live -- status --target <actual原根>`核状态；plan显式target/baseline/candidate/backup-root/source，apply带已审plan-file与expected摘要。公共sidecar无路径和凭据，所有备份与计划位于原根.local，不随源码提交。

## 2026-10-26 工程审查集成

本轮从工程审查7d4b0dc8独立树正常合入c0fc72d4，保主线安全修复、CLI、依赖锁与overrides。上文实际页面/版本/源清单是原任务当时的部署回执，本轮没有重新更新共享页面或启动服务。旧文件名`R-1026-03-legacy-ui.patch/json`、补丁字节、原SHA以及公开sidecar的`source=R-1026-03/04`均作为历史部署身份逐字保留，不能因当前编号校正而改写。

本轮源码审查修复发布器的HTML来源校验：真实临时dist复现无引号外链script、重复src与外源base三条绕过，再以完整属性扫描、重复/实体歧义拒绝和base拒绝修复。发布/live-source合计30项测试全过，真实201文件候选包也在隔离mock API仓中prepare成功且published=false；未写任何共享发布指针。

Windows默认CRLF检出会破坏固定overlay的patchSHA256。两份原blob保持，目录内只为这两个固定文件设`-text`；实际`core.autocrlf=true checkout-index`后两份字节与原c0完全相等，patch仍为manifest的`cde3d31936162c25d7d945bb765f8945d8d114f56fc07022f0e6e026fa20b5ce`。

另仅恢复原3264d336漏合的两段CSS：消息正文带id目标保68px滚动留白；Skill头部在767px以下换行，正文仍沿700px边界。7项真实App静态HTTP测试全部通过（40.9秒）：新版提示不刷新、菜单/账户/支持三宽、动态读取失败恢复、五档账单/充值与取消、720px Skill控件分层、消息正文链接避开sticky工具栏、完整指令/原文逐字复制。API均为明确fixture，账单操作只写mock；未当真实付费或PG验收。4373 Web通过/3原条件skip、Studio、整仓Web类型及2817模块构建通过，生成检查121模块/115需求/830操作/361关系通过。证据只留本树`.local/engineering-ui`，测试5396已关闭；视觉仍待用户评阅。

随后fresh主线又由其他任务正式分配安装R04/UIR05/交付R06；本隔离合并的R05安装/R06页面属于尚未推送的临时校正，根集成人已接管与最新主线的最终编号规范化，并将工程审查另记R07。本树不重复合fresh或改写原部署身份，最终以集成人主线交付为准。
