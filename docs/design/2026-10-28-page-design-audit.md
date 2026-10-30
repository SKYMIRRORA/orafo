# 全页面设计完整性审计

2026-10-28，R-1028-09。用户原话：“记得同步最新的代码 检查所有页面 看看哪部分还没设计完善 帮我一一列出来不全的地方 可以优化的地方 更新进度文档”。

## 初始静态审计范围与证据

本节及基线行号是最初审计历史；当前实施与实页验证以“本轮源码修复与验收”和末尾接续为准。原建议不自动成为已实施或用户已选方案。

- 初查基线：实际fetch后的GitHub `origin/master`，`32ff61e8205fa7e4d78081d7ce4b1dfa706eb981`；交付前再次fetch并实际快进到 `b96d0bcdb9a10e917b9e3f8cd2315402275ac68b`，已逐文件复核15文件变更中的页面相关增量，本文行号按最终b96d版本。独立工作树 `C:/Users/qianye/.codex/worktrees/page-design-audit-20261028/orafo`，分支 `codex/page-design-audit-20261028`；原主目录 `384f300d` 起始与远端分叉1/569并有大量WIP，完整保留，没有覆盖或强行合并。
- 本轮逐页核对的是**最新源码、路由及现行任务回执**。三个审计分工覆盖创作链、工作室页面、专业工具；集中核对全局入口和记录。行号固定于上述基线，不能套到后来版本。
- **没有本轮实际页面视觉验收**：浏览器通道 `cua.getState()` 两次超时并重置，Windows检查通道初始化也超时；没有拿旧截图、隔离测试或前任务的通过冒充本轮实页通过。1440/390/320、键盘、慢网和大数据的条目均是下一轮验收方法。
- “现存缺口”指源码可定位的缺少行为；“优化建议”是代理提出的改进，尚未成为用户选定实现范围；“待验”表示功能存在，缺当前页面/部署/品质证据。三者不混记为未开发。
- P1：先处理数据范围、丢稿可见性、核心恢复/识别和关键待验；P2：随后改善检索、信息层次、可访问性与效率。优先级是审计建议，不是已批准排期。本轮只更新文档，不修改业务、共享服务、数据库或付费调用。

## 后续集成状态

原64项和原行号保留为b96d静态审计快照；它们不是64个漏洞或已批准改版。实际源码C7bef009f9ad2f384413af199f8d4b878dcc8a3ba正常保e510、71及14f原祖先，取回7条遗漏需求并保护R08/v2/7e。R-1027-11原要求恢复后，G04按developer浏览器会话在前后端统一关闭，owner/套餐/Bearer不替代；244当时沿旧owner API对齐只作历史，不是用户改口。

## 本轮源码修复与验收

| 原项 | 当前行为 | 实际证据与边界 |
| --- | --- | --- |
| C01 | 慢读保真实技能标题、状态和键盘返回；完整详情等读取结束再挂载，保原pending草稿 | 旧r7原生IDB等待实红；新同r8六App正反通过，未读取旧身份私文、未发模型 |
| C13 | Windows/Linux显示Ctrl，Mac显示⌘，执行沿原快捷键 | 原组件平台回归通过，不新增快捷键权限 |
| C16 | 已挂节点定位、未挂项现有缩略图、原Run/Take去向分别说明 | 真实组件区分通过，既有点击/采用动作未扩 |
| E01/E02 | 片场按已核authority/dataEpoch/workspace/actor分域；严格整份读取，坏JSON/未知字段不清洗覆盖；保存锁后fresh核身份+原字节CAS，失败保本页稿 | 旧实际App把raw{覆盖成空库实红；新App两原件case及26纯/9原生组件通过；旧global仅原样备份，无自动归属或导入 |
| E03 | 撤销本页最后一次片场/物体删除，保后来编辑、拒ID冲突 | 按钮/键盘、scope、关闭/刷新边界已验；不冒后端回收或跨身份RAM迁移 |
| E20 | 模型广场无结果区分搜索/筛选/真空；仅清query，保其他筛选、原pendingID/回执 | 上游广场完整保留；同包普通App3与独立组件2通过，不造价目/通道配置 |
| G01 | 未知hash不再静默回首页：轻量说明「链接 #xxx 无法识别，已回到首页。未发送的草稿和当前内容都保留」，地址不改、后退与原草稿保持 | R-1029-02同号实现：`unknown-route-notice`提示＋知道了关闭；不replaceState、不触草稿；实页视觉另验 |
| G02 | 未知开发者子路径不再静默落传输台：`resolveDeveloperRoute`返回`unknown`标记，回`#developer`六工具总览并提示「已不存在或已改名」 | 同号导航测试新断言：`#developer/unknown`、`#developer/agents/extra/segment`均回总览且unknown=true；旧有效书签映射保持 |
| G05 | 开发者中心默认总览：六项工具各列名称、用途与真实入口卡片，`#developer`即总览，工具页仍六工具顶栏，不虚构运行统计 | 同号`DeveloperOverview`组件测试：六名称/六用途齐全、不挂载任何工具组件；导航测试`#developer`→总览 |
| C12 | 剧本编辑器新增文稿内查找：按人物/台词定位、下一处/上一处循环、命中计数、Esc 关闭；编辑态关闭后回到打开前的光标，查找不改稿 | 同号`script-editor-find.ts`纯函数6项测试（字面/大小写/CRLF原始偏移/上限/循环/钳制）；阅读态给全部块锚点后可滚动命中；web typecheck 绿；实页视觉另验 |
| W07 | 传输台刷新不再重置项目筛选：`retainTransferProjectFilter`保留仍在新列表中的项目，目标项目离开列表或切换账号/工作室时才回退「全部」 | 同号 transfers 测试新增筛选保留/回退断言；全 Web 回归另跑 |
| W05 | 存储页待核对导入直达只读核对：每行「核对原操作」按服务端 operationId+name GET，回显状态/预留/原项目；不编造文件信息，不自动续传或重派 | 同号`readArchiveImportOperationById`（GET-only）测试通过；**30u live PASS**（pending-import fixture + 仍待核对 status） |
| W14 | 本人反馈：标题/编号/类型检索、折叠摘要、服务端游标「继续读取」；仍限本人 | 同号后端`/support/feedback?before=`keyset（created_at,id）游标＋`nextCursor`、openapi 同步；数据层 PG 分页/越界/隔离测试先红后绿（游标少返回一行反例已修）；前端`filterSupportFeedback`与 list 校验测试通过；实页视觉另验 |
| W10 | 会员/加油包估算固定值收进`billing-estimate.ts`，pin 到 `api-cost-2026-10-19`（2026-10-19 发布）；billing-center 全部文案/aria/对比表/加油包接线完成，旧「2026-10-16」已替换 | 同号纯函数测试通过；页面实测另验 |
| W11 | 订单列表检索（完整编号/方案名）＋状态筛选（待支付/已到账/已取消）＋完整编号显示与复制；待支付原订单仍可前往支付/取消，不新建替代订单 | 同号`filterBillingOrders`测试通过；web typecheck 绿；全 Web 回归另跑 |
| W02/W03 | 原件按已读取名称检索/排序、每页50、本页选择；显示筛选外选择并守住每批2000，预览仍冻结原集合 | 旧r7实2101DOM行红，新同r8四App通过，三宽及52份精确预览/2000上限正反；不声称已读全工作室 |

当前原64项中22项闭环（上表所列19项及G04、W12、W17；其中G01/G02/G05、C12、W07、W05、W14、W10、W11十项由R-1029-02闭环）；E10/E11已接原Run参数、attempt、原账及事件的有边界诊断，配置层来源/HTTP细粒度跨度仍未采集。其余5范围/已知边界、7待验与28建议保持。原件仅备份而未开放导入、共享141/142/143、Temporal、商业质量及另一实体ACK另列，不写全项目已完成。

R-1027-10已把首页/项目/灵感重复帮助收为侧栏当前说明；R-1028-07首页收默认本机/其他窗口提示但保失败和原草稿，新建Dialog完整状态保持。R06文件分类上传保持图片原显式填空合同，音视频仅候选/原预览，不自动take.select；新异步等待退休后阻新增上传/目标写，已预排普通immutable command沿原actor/原ID保存，不因页面导航丢稿。

新r8完整4903Web/3原条件skip+Studio/type/2863构建；同生产包47帮助/上传/读取、7成员、14反馈、2恢复、3模型全通过；208Node与385CLI/4原条件skip独立完整通过。26导演纯与9原生组件、模型2、上传独立155纯分源；旧红/夹具修正与所有原件留本机，实际准确GitHub CI与共享发布分别核。

## 页面覆盖表

以 [page.tsx](../../web/app/page.tsx) 的16个View取值为顶级覆盖范围；`tools/skills`为同宿主，不重复算成独立产品。弹窗、子页另列，不能把只查顶级壳说成所有状态已验。

| 页面/子页 | 当前核对范围 | 对应问题 |
| --- | --- | --- |
| 全局导航、侧栏、无效链接 | 普通/开发者/所有者门槛、当前页、旧hash映射 | G01–G05 |
| 首页 `#home` | 开始创作、接续、最近工程与参考图 | C02–C03 |
| 项目 `#projects` | 活动/归档、检索、继续创作、导入恢复关联 | C04–C05、W05 |
| 灵感广场 `#explore`，含项目素材 | 参考卡片与工程资产分支 | C03、W01 |
| 创作资源 `#tools/#skills` | 分类、用途、搜索、收藏、专用工具 | C06–C08、E06–E09、E19 |
| 技能详情 `#skill/<id>` | 读取、完整指令、模板、使用与自定义边界 | C01、C08 |
| 画布 `#editor/<id>` | 对话/工作流/资产/锚点/活动、节点与历史、制作面板 | C13、C16–C18 |
| 小说工作区 | 来源、章节、核对、分集及交接 | C09–C11 |
| 剧本工作区及设定器 | 长稿编辑、普通/专业制作入口；新设定器发布顺序沿原任务 | C12、V02 |
| 剪辑/时间线与导出 | 短片段命中、音量新实现、导出事实 | C14–C15 |
| 素材库 `#assets`、原件详情 | 活动范围、预览、引用、上传/复用入口 | W01、W04、W18 |
| 整理与回收 `#asset-management` | 原件选择、批量规则/差异预览、回收恢复 | W02–W03 |
| 存储 `#storage` | 占用/预留、归档文件、分页、导入待核对 | W05–W06、W18 |
| 个人中心 `#account` | 资料、登录绑定、安全与其他页面入口 | W15、V01 |
| 会员/充值/订阅订单弹窗 | 参考估算、最近订单、真实报价边界 | W10–W11 |
| 消息 `#messages[/id]` | 列表检索、历史范围、管理与本人已读 | W12 |
| 帮助/文章、反馈、联系我们窗口 | 实际HelpCenter/HelpSupport入口、受理与原ID恢复 | W13–W14、V01 |
| 工作室设置/成员/邀请/密钥/Hook/小拍偏好 | 分区导航、已有搜索/CAS与草稿 | W17、E16 |
| 知识库 `#knowledge` | 最近500条匹配、来源/版本/许可及使用入口 | E13 |
| 3D导演台 `#director`及嵌入窗口 | 本机片场、存储、删除、操控与导入边界 | E01–E05 |
| 开发者中心 `#developer/<tool>` | 六工具入口及旧书签映射 | G02、G05 |
| 传输台 `#developer/transfers` | 上传/下载、本浏览器交付、筛选及范围 | W07–W09、W18 |
| 智囊团 `#developer/council` | 日报历史、人工决定的保存范围 | E14–E15 |
| 智能体/创作团队及成员详情 | 岗位配置、persona历史、多轮与真实资源工具 | E17–E18、V03 |
| 模型管理 `#developer/models` | 检索、CAS编辑、原请求/回执恢复 | E20–E21 |
| 参数台 `#developer/console` | 参数与费用来源、调用跨度、采样范围 | E10–E12、E16 |
| 功能与进度 `#features` | 权限、过滤、原文与过期摘要核对 | G04 |
| 个人智能体/设置/记忆、执行工作台 | 对话/历史/报价、记忆分组/更正/启停/遗忘、网页/工作区/三岗页面接线 | E16、E18、E23、V04 |
| 登录页及绑定窗口 | 密码/按配置验证码、绑定/解绑与账号恢复范围 | W15、V01 |

## 逐项问题与可优化处

### G：全局与导航（5项）

| ID / 优先级 / 性质 | 不完整或可优化处 | 当前源码证据（基线路径:行） | 完成判断 |
| --- | --- | --- | --- |
| G01 / P2 / 优化 | 未知hash静默显示首页，地址仍保留无效hash，用户不知链接是否失效 | `web/app/page.tsx:249` | 提供轻量无法识别说明、返回入口；后退和原草稿保持 |
| G02 / P2 / 优化 | 未知开发者子路径落传输台，没有“旧工具已迁移/不存在”的说明 | `web/lib/orafo/developer-navigation.ts:47` | 识别无效工具，给真实六工具入口；旧有效书签仍按原门槛映射 |
| G03 / P2 / 信息架构建议 | “画布工作台”实际创建新空白工程而非导航；新版已补用途提示，仍需核点击前用户能否理解会新建及与“新建创作”的区别 | `web/components/studio-sidebar.tsx:152`；`web/app/page.tsx:606` | 名称/说明与实际动作一致；不能把缺active当缺陷，也不暗改成复用旧工程 |
| G04 / P2 / 冻结待核，现已修复 | 功能进度入口按developer开放，页面再限制owner，developer非owner可能见入口后被拒绝 | `web/lib/orafo/developer-navigation.ts:29`；`web/components/feature-progress.tsx:10` | 核developer×owner四种组合，统一可见性与解释；不直接放宽权限 |
| G05 / P2 / 优化 | 开发者中心默认直接进入传输台，缺六工具用途的轻量总览 | `web/components/developer-center.tsx:47-55` | 可快速了解每项职责、使用对象和真实入口，不虚构运行统计 |

### C：创作页面与工作链（18项）

| ID / 优先级 / 性质 | 不完整或可优化处 | 当前源码证据（基线路径:行） | 完成判断 |
| --- | --- | --- | --- |
| C01 / P1 / 冻结缺口，现已修复 | 技能详情在manualSkillState.loading时不渲染正文，没有对应读取占位分支 | `web/app/page.tsx:642` | 慢读保标题、状态和退出入口；失败可恢复，避免空壳 |
| C02 / P2 / 剩余优化 | 新首页已分主接续、“其他未完成”和“最近项目”，但recent仍从全部项目取前4，可能与接续重复 | `web/components/studio-home.tsx:61,99-109,139-141` | 是否去重按实际页面评阅；不再报旧“双继续轨道主次不突出” |
| C03 / P2 / 优化 | 首页/灵感/技能缩略图缺少与生成历史同等的断图替代 | `web/components/studio-home.tsx:139-141,164`；`web/app/page.tsx:543`；`web/components/skill-library.tsx:35` | 断图、慢图、长名仍有名称、层级与有效入口 |
| C04 / P2 / 优化 | 项目仅标题检索、固定更新时间倒序，大量项目缺可选排序与更细定位 | `web/app/page.tsx:534,602` | 大量项目能组合检索、排序和归档范围；保留筛选 |
| C05 / P2 / 优化 | 归档非空集合仍用通用“继续上次创作/全部项目”，集合身份不突出 | `web/app/page.tsx:647` | 标明已归档及可做动作，不把打开说成恢复 |
| C06 / P2 / 优化 | 技能查询/分类/收藏组合为空时，缺同级一步清除全部条件的动作 | `web/components/skill-library.tsx:49-54` | 分别和组合为空时都能理解并快速恢复 |
| C07 / P2 / 范围待设计 | 技能收藏用全局orafo.skills.starred，本机不同账号/工作室共用偏好 | `web/app/page.tsx:286-287` | 明确收藏属于个人还是设备；分域及旧数据迁移不丢失 |
| C08 / P2 / 已知范围 | 自定义编写规范与模板有了，保存/文件导入/发布尚未接入口 | `web/components/skill-detail.tsx:137` | 若扩范围先定私有保存、修订及调用关系；不把可读规范写成可发布 |
| C09 / P2 / 优化 | 百万字符原著目录全量章节map，缺章名检索与章号跳转 | `web/components/canvas/novel-workspace.tsx:370,379` | 数百章节可快速定位，320/390及键盘下可恢复阅读位置 |
| C10 / P2 / 优化 | 最多100集仍长下拉/全量交接列表，缺待写/已有稿/已交接/来源异常筛选 | `web/components/canvas/novel-workspace.tsx:399,410,418` | 100集混合状态能找待办；保原ID、版本和交接证据 |
| C11 / P2 / 优化 | 小说首次空态将格式、体积、字符和拒绝条件集中长段，下一步不够突出 | `web/components/canvas/novel-workspace.tsx:370-372` | 选择文件/粘贴为主层，详情渐进展开且限制始终可查 |
| C12 / P2 / 优化 | 剧本长稿有栏目导航，无编辑器内全文查找/下一命中入口 | `web/components/canvas/script-editor.tsx:352-358` | 24,000字按人物/台词定位、下一命中与回原光标；不改稿 |
| C13 / P2 / 冻结缺口，现已修复 | 画布菜单快捷键固定显示⌘Z/⇧⌘Z，与Windows提示不匹配 | `web/components/canvas/canvas-chrome.tsx:53-54` | 两平台显示和执行一致 |
| C14 / P1待实测定级 / 风险 | 时间线按全长百分比压缩片段，最小8px、20px高，无时间轴缩放；密集短片段存在难命中风险（待实测） | `web/components/timeline/film-timeline.tsx:53-69`；`web/components/timeline/film-timeline.css:59-74` | 60镜/十分钟及短字幕、390/320准确选片；局部放大或列表定位。不是所有手机工具按钮过小 |
| C15 / P2 / 优化 | 导出仅说明“按当前画幅1080p”，确认区不显式展示实际宽×高 | `web/components/timeline/film-export-dialog.tsx:15-19,80-82` | 显示当前格式的真实宽高、时长、固定版本、字幕范围；不暗扩4K |
| C16 / P2 / 冻结缺口，现已修复 | 生成历史允许未挂节点，页脚却统称“点击素材回到所属节点” | `web/components/canvas/generation-history.tsx:180-189` | 未挂载项提示实际预览/原任务去向，文案覆盖所有条目 |
| C17 / P2 / 优化 | 节点关系已有一/两跳分页，但不可定位项仅显示未在当前画布，缺可用去向 | `web/components/canvas/node-relations.tsx:24,43-56` | 有已知工程/对象去向则提供，未知解释原因；不冒称全局影响分析 |
| C18 / P2 / 优化 | 制作面板并列方案修复、缺项生成、容量、审阅和采用，当前下一关不够突出 | `web/components/canvas/film-production.tsx:288-301` | 用真实四阶段分别评阅主次；保最多4项、报价和人工采用 |

### W：资产、账号与工作室（18项）

| ID / 优先级 / 性质 | 不完整或可优化处 | 当前源码证据（基线路径:行） | 完成判断 |
| --- | --- | --- | --- |
| W01 / P2 / 优化 | 资产仅未归档工程，归档文件需转存储页，缺连贯范围切换 | `web/components/asset-library.tsx:95` | 查找流程能解释/切换范围，保权限和部分读取提示 |
| W02 / P1 / 冻结缺口，现已修复 | 整理原件全量files.map，无名称搜索、排序、分页，大工程选择困难 | `web/components/asset-management.tsx:92-93` | 2,000+原件可检索分批选，明确本页/筛选范围，预览与执行一致 |
| W03 / P2 / 冻结缺口，现已修复 | 超2,000份直接禁用全选，没有原因与替代路径 | `web/components/asset-management.tsx:92` | 禁用原因可读，提供分批，不能扩大选择范围 |
| W04 / P2 / 优化 | 使用记录只回项目，未定位对应候选、片段或卡片 | `web/components/asset-library.tsx:122` | 原引用可定位到对象，撤回/不可见有安全回退 |
| W05 / P1 / **PASS**(30u live) | 30u live: `#storage` 待核对导入 fixture 行 +「核对原操作」GET-only 回显「仍待核对」；不自动续传。代码+vitest 原已接线；SoT `.local/live-verify-20261030/results-30u-w05-pending-import.json`；handoff `2026-10-30u` | `web/components/storage-space.tsx` + `readArchiveImportOperationById` | 直达原操作核对保持原 ID/只 GET；实页已验；勿假 Fixed 续传 |
| W06 / P1 / 实页 kit PASS(30p)+ return-keep **PASS**(30v) | 30p kit PASS:容量/页签/归档点击/回 `#storage`/筛选控件; 30v live: archive-row fixture → open project leave `#storage` → return keeps search/media/order; SoT `results-30p.json` + `results-30v-w06-return-keep.json`; handoff `2026-10-30v` | `web/components/storage-space.tsx` + `storage-space-filters.ts` | **W06-return-keep = PASS**(30v; 30r PARTIAL superseded); 勿假 Fixed 新产品 tip |
| W07 / P2 / 优化 | 刷新传输记录会重置项目筛选为全部 | `web/components/transfer-center.tsx:44-47` | 刷新保留有效范围，仅身份变化或不可见时回退 |
| W08 / P2 / 范围优化 | 上传记录只活动工程当前方案、每工程200条，没有更早/归档/旧方案继续读取 | `web/components/transfer-center.tsx:62` | 口径持续清楚，提供日期/范围或原历史入口 |
| W09 / P2 / 优化 | 下载仅浏览器交接与回工程，缺原交付/重下直达；项目筛选依赖上传项目列表 | `web/components/transfer-center.tsx:25-26,60,62` | 可核原文件版本与重下，归档项目可筛；不声称浏览器已落盘 |
| W10 / P1 / 信息维护 | 约可生成数量按组件固定25/2310/4970/12390积分估算，参考日期仍10-16，需与当前价目核对 | `web/components/billing-center.tsx:49,93-94,103` | 同一已发布价目快照出估算，显模型/参数/时间；实际仍按原报价。不直接断言本轮已发生错扣 |
| W11 / P2 / 优化 | 订单全量渲染，无状态日期检索分页，列表仅ID前8位 | `web/components/billing-center.tsx:110` | 100+订单检索、复制完整ID和查原待付订单；不新建替代订单 |
| W12 / P2 / 冻结缺口，现已修复 | 原首100兼容，已补服务端范围全文搜索及keyset继续读取，保存模型改名同步检索 | 原基线 `web/components/platform-messages.tsx:600`；当前 `web/lib/orafo/messages.ts` 与后端分页测试 | 真实组件/GoHTTP/PG7及后端7顶层27含子例；批量只显式已加载ID、40/40/20，游标不替权限 |
| W13 / P2 / 后续建议 | 反馈有真实受理，但处理状态、回复、补充材料未接 | `web/components/help-support.tsx:97,100-109` | 先定状态与操作者权限，保旧回执；不虚构回复时限 |
| W14 / P2 / 优化 | 本人反馈仅最近100条且全文展开，无检索分页，更早须原请求ID | `web/components/help-support.tsx:66,109` | 标题/编号检索、折叠摘要和继续读取，仍限本人 |
| W15 / P1 / 范围待设计 | 登录/绑定已有，普通用户找回密码、改密码、会话管理未见对应产品路径 | `web/components/auth-gate.tsx:268-343`；`web/components/login-security.tsx:198-217` | 先补恢复/安全规格及管理员边界；不以验证码登录冒充密码找回 |
| W16 / P2 / 待评阅 | 会员、个人中心、知识库等已做主页统一，仍缺用户视觉认可 | `docs/design/2026-10-20-module-progress.md`中的R-1026-05现行记录 | 本人比较同一版本主页和各页，评阅用途布局及状态；不是重新造六套皮肤 |
| W17 / P2 / 冻结缺口，现已修复 | 设置/成员已复用Radix手动激活tab、游动焦点和真实面板关联 | 原基线 `web/app/page.tsx:670-672`；当前 `e2e/settings-member-tabs.spec.ts` | 普通App三宽/两身份12项完整键盘、草稿与不自动读取；320姓名竖排另已修复并留红绿几何 |
| W18 / P2 / 视觉优化 | 会员已有结构骨架，资产/存储用旋转图标、传输用文字，加载节奏不一致 | `web/components/billing-center.tsx:88`；`web/components/asset-library.tsx:95`；`web/components/storage-space.tsx:207,213`；`web/components/transfer-center.tsx:66` | 统一对应内容骨架，慢网少跳动，遵守减少动效偏好 |

### E：专业工具与开发者页面（23项）

| ID / 优先级 / 性质 | 不完整或可优化处 | 当前源码证据（基线路径:行） | 完成判断 |
| --- | --- | --- | --- |
| E01 / P1 / 冻结缺口，现已修复 | 3D片场使用全局orafo.director.boxes.v1，未按账号/工作室分域 | `web/lib/orafo/director-stage.ts:44`；`web/components/director/director-console.tsx:25-26,85` | 两账号×两工作室同浏览器隔离；旧片场显式迁移/取回，不丢原稿 |
| E02 / P1 / 冻结缺口，现已修复 | 片场读失败直接空列表、写失败静默，无“只在本页有效”提示 | `web/components/director/director-console.tsx:26,85` | 禁存储/配额满/坏JSON时可见失败且不覆盖原值，提供恢复/导出 |
| E03 / P2 / 冻结缺口，现已修复 | 删除片场/物体直接执行，无撤销或回收 | `web/components/director/director-console.tsx:329,389` | 误删有明确撤销；刷新后的保存边界可读 |
| E04 / P2 / 已知范围 | 模型及全景背景上传明确未接，当前为素模/几何体站位参考 | `web/components/director/director-console.tsx:375` | 若继续，定格式大小、资产来源与恢复，不称完整3D制作 |
| E05 / P2 / 无障碍优化 | 主画布只指针操控，无tabIndex和完整键盘路径，已有属性数值可替代部分操作 | `web/components/director/director-console.tsx:396` | 仅键盘选物/调位/切机位/截图，焦点和说明清楚 |
| E06 / P2 / 优化 | 视频/动漫化选素材主要是工程与原件下拉，缺原片预览、时长格式及同名区分 | `web/components/creative-tools.tsx:101-106` | 运行前核选中来源、名称/ID和事实，减少错选 |
| E07 / P2 / 优化 | 视频增强只有结果播放器和事实，缺原片/候选并排同步对比 | `web/components/creative-video-form.tsx:102-110` | 同一时间对比运动、细节、音轨；仍为未采用候选 |
| E08 / P2 / 优化 | 口型有双来源检查和结果播放，缺原音频/原片/候选对照审阅 | `web/components/ugc-lipsync-form.tsx:139-147` | 可原音试听和同时间对比，人工核嘴型/延迟/面部稳定 |
| E09 / P1 / 实页 PASS（30p kit） | 目录 @1440/390/320 可见；tool checks=36 missing=0；strong 标签@1440(20)；ai-animation 诚实「能力」三宽。商业品质/逐项报价矩阵仍独立。 | tip `957c379df`；SoT `results-30p.json`；handoffs 30o/30p | 勿用 Playwright soft「3 passed」代替 JSON SoT |
| E10 / P2 / 已接，有边界 | 已读原Run存在且类型正确的参数、冻结attempt与原operation账本；未采集配置默认/覆盖层 | `backend/internal/harness/run_diagnostics.go`；`web/components/run-diagnostics.tsx` | 费用原int64十进制文本，held/缺账不猜结算；Go真Cookie/PG10与普通App4分列，缺字段不变0 |
| E11 / P2 / 已接，有边界 | 已接原attempt/事件/provider编号时间线；尚无HTTP细粒度跨度或分布式trace | `backend/internal/harness/run_diagnostics_http.go`；`web/components/run-diagnostics.tsx` | 独立fresh developer Cookie前后核范围，最多32attempt/200events；原unknown只读、不重派，缺跨度明确未采集 |
| E12 / P2 / 优化 | 仅最近24工程/200运行，虽有口径提示，但无更早记录与服务端日期检索 | `web/lib/orafo/platform-console.ts:7-8,547-576` | 超范围仍能定位指定旧Run，统计不冒全量 |
| E13 / P2 / 优化 | 知识库最多500匹配，已有诚实提示，API无cursor，大库导航仍受限 | `web/components/knowledge-library.tsx:197`；`web/lib/orafo/knowledge.ts:26-32` | 分页或服务端时间/来源检索，选择版本/许可保持 |
| E14 / P2 / 优化 | 智囊团历史集中原生下拉，缺日期/引擎/状态筛选与跨日报待办概览 | `web/components/council.tsx:363` | 可定位某日失败/某行动，沿原报告读取，不复制权威正文 |
| E15 / P2 / 已知边界 | 人工处理说明只在RAM，刷新关闭丢失；页面已明确说明，但可改善离页提示/草稿 | `web/components/council.tsx:362` | 写说明后离页清楚保存范围；恢复先查原GET，不恢复审批或自动提交 |
| E16 / P2 / 实页 PASS（30p kit） | help(4)/director(3)/personal-agent(2)：aria-controls+panels+roving+arrowMoved；platform-console 在 developer:false 下诚实空态（无假 tablist）。developer:true 深参台 / E10–E12 另列。 | tip `957c379df`；SoT `results-30p.json`；handoff 30p | 勿把 soft pass 当 Fixed；developer:true 账户未验 |
| E17 / P1 / 待上线评阅 | 新团队/成员详情已有配置、persona历史、多轮及9资源工具，shared fresh兼容发布、视觉和商业品质仍分列 | `docs/handoffs/R-1028-08-team-agent-studio.md:36,38,52,62` | 按唯一共享窗口后核实际版本、两目录同成员历史、刷新范围、未启用及失权保稿；不重复开发 |
| E18 / P2 / 待实页判定 | agent studio/执行/导演台有较多局部硬编码色板字号，是否可见不统一需同主页对比 | `web/components/agent-studio.css:1`；`web/components/assistant/execution-workbench.css:1`；`web/components/director/director-console.css:5-23` | 以主页为权威核字体/面层/文字/线/按钮各状态；不机械换字体或另造皮肤 |
| E19 / P2 / **PASS (30s)** | 六项本机工具填示例可撤销；空输入下仅改参数也会保留可撤销；结果随填/撤清空 | `web/lib/orafo/example-fill-undo.ts`;`web/components/local-utility-workbench.tsx` | 编辑过的输入与参数可找回，结果绑定当前输入。证据：`docs/handoffs/2026-10-30s-e19-fill-example-undo.md` |
| E20 / P2 / 冻结缺口，现已修复 | 模型管理搜索零匹配只剩空ul，没有无结果/清除搜索视图 | `web/components/model-management.tsx:68,83-84` | 空查询结果有原因及一步恢复，保已提交回执 |
| E21 / P2 / 优化 | 模型未提交编辑仅useState，返回列表/刷新无未保存提示，原请求持久化不等于编辑草稿已保 | `web/components/model-management.tsx:14,46-51,74-81` | 离页前保留/舍弃可理解，恢复不自动写服务端配置 |
| E22 / P2 / 优化 | 团队管理运行追踪需手填工程/分支ID，普通成员对话的对象选择已做，两者体验不一致 | `web/components/creative-team-center.tsx:288,320-321` | 提供真实可访问工程/分支选择，保精确ID高级入口与原权限 |
| E23 / P2 / 优化 | 个人记忆最多256条仅分组展开，无文本/启用状态筛选，长列表难定位更正 | `web/components/assistant/personal-agent-settings.tsx:176,185` | 搜索/启用停用筛选，保个人/项目范围、更正链、版本和原ID |

共64项（G5+C18+W18+E23）。其中待验、范围建议与已知边界均保留各自性质，不能把64项统称64个故障。

### 18项工具逐项核对边界

原12项已核`web/lib/orafo/creative-tools.ts:39-50`定义及`web/components/creative-tools.tsx:82-198`接线；六项本机工具已核`web/lib/orafo/local-utility-catalog.ts:29-74`和共享`web/components/local-utility-workbench.tsx`。逐项核查不等于逐项执行。

| 工具 | 本轮实际核对 | 尚未完成的本轮核验 |
| --- | --- | --- |
| AI动画 | 定义、共享准备表单、原请求恢复与步骤回执 | 动画后续制作、三宽、商业品质 |
| 剧本转动画 | 原剧本字段、共享表单与回执边界 | 原文逐字落库、完整动画链 |
| 图片动漫化 | 源图选择与专用图像表单接线 | 图像表单内部未完整逐行审；真实结果品质 |
| Q版人物 | 参数及专用图像制作接线 | 真实图像品质、完整派发链 |
| 种草口播视频 | 产品/受众/CTA、人物/口型续接 | 后续完整视频链及效果 |
| AI广告 | 材料准备、配置、原回执 | 广告制作与产品保真 |
| AI电影短片 | 材料准备、配置、原回执 | 电影制作全链及品质 |
| 虚拟网红 | 人物/受众/首条内容、人物/口型续接 | 跨镜一致性及成片 |
| 视频补帧 | 专用表单、原片检查、原ID恢复和候选 | 推理/播放/对照实测，见E06/E07 |
| 视频超分 | 专用表单、倍率、原片检查、原ID恢复 | 推理/播放/清晰度对照，见E06/E07 |
| 长期人物 | 保存/绑定回执、人工核对、固定版本和跨工程配额（`web/components/character-identity-panel.tsx:29-64,92-105,145-225`） | 仅抽查，未完整逐行/跨镜品质验收 |
| UGC口型 | 专用表单原请求/恢复/执行/取消/结果渲染与双来源事实已抽查 | 动态口型与对照品质，见E08 |
| 文本分块 | 定义、参数、字符边界、结果UI合同 | 本轮未重跑算法与长输入 |
| JSON字段提取 | 受限路径定义、共享执行UI | 未审算法或重跑；不把非完整JSONPath当缺陷 |
| 正则提取 | Worker、1.5秒终止、错误提示 | 本轮未重跑超时/结果 |
| 数学表达式 | 受限运算与浮点说明、结果UI | 未审算法/重算 |
| 数据柱状图 | SVG结果预览与下载接线 | SVG安全/实际视觉本轮未验 |
| 二维码 | QRCode生成代码与PNG下载 | 本轮未生成/解码复验 |

开发者模型页已经有读取、搜索、编辑CAS、提交前原ID及原ID查询；团队`#developer/creative-team/manage`已经有岗位/配方、运行评价、版本比较、修订/预览/校验/试装配/启用和原操作记录。个人对话已核范围、原报价、候选、事件、历史全文搜索及更早轮次。公开网页执行已核WebExecution完整组件；持久工作区与多岗已核页面/材料/报价接线但没有完整审计所有控制器，更没有本轮实际执行或还原。不能把这些已存在能力列为未接。

个人设置/记忆另补读`web/components/assistant/personal-agent-settings.tsx:22-192`和`web/components/assistant/personal-memory-intent.tsx:13-100`，已核资料CAS/原ID恢复、三类范围、更正链、启停/遗忘确认和自然语言人工审阅；未操作真实记忆。

## 已有实现，不应按旧状态重复开发

1. 参数台/智囊团/传输已迁开发者中心，旧hash按同门槛映射，普通创作者不见不是缺页；3D仍为普通入口。
2. 六页已共用主页配色/字体；10-28现行回执保留。品牌梦绘星图/somart固定，候选图形未获定稿，不借审计换品牌。
3. 登录绑定404有10-28静态切换后本人回执，帮助/反馈/联系已有窗口、真实受理、本人100回执及原ID恢复；真实外部投递另验。
4. 存储原件与整理历史已有分页；资产体系已有筛选、预览、上传原ID恢复、取消、差异预览/撤销、回收与跨工程复用，不代表整理原件列表也有分页；成员/密钥已有搜索、状态筛选、CAS及一次性秘密保护。
5. 小说已有五阶段、DOCX/严格EPUB、原文件处理证据和逐集交接；PDF仍保qualification边界。技能已有分类/用途同排、完整指令与600字保护。
6. 画布已有节点搜索、关系一/两跳、原Run去向与历史断图替代；新加号创建/连线及空白草稿安静状态不能误报未做。
7. 时间线已接TimelineAudioPreview，旧0–4音量记忆不足以证明当前仍坏；手机工具按钮已有44px规则，C14仅指轨道片段。
8. 团队详情已接真实岗位和多轮；六项本机工具已有自动草稿、输入变化失效、正则Worker超时与复制下载/QR/SVG预览。
9. 功能进度已有搜索/五档筛选、原文SHA、旧快照警告与原文行定位；本轮投影检查不能替另一实体ACK或用户视觉认可。
10. b96d新增首页主接续/其他未完成/最近项目与折叠发现、侧栏用途说明、素材库/项目素材名称区分、个人中心“即将推出”及会员FAQ折叠/订单次入口。已经复核增量并修正C02与相关行号，不能继续照旧首页评价主次。顶栏提取保持原控件逻辑，本轮未证实新的功能缺陷。

## 后续实施与验收顺序（建议，尚未执行）

1. 先保输入和范围：E01/E02片场分域与失败恢复；C01详情读取；W05原操作恢复路径；W10价目来源核对。W15先补安全规格，不在本轮暗加账户操作。
2. 处理密集数据：W02/W03整理、C09/C10小说、W11/W12/W14历史、E12/E13/E14专业检索；C14先用真实长时间线确定严重度再选缩放方案。
3. 统一交互与视觉：G01–G05、W17/E16键盘，C03/W18状态，C05/C16文案与E18主页token；同一版本下评阅，不回用旧截图。
4. 在原唯一CLI维护窗口后核新团队/设定器与12工具的普通真实入口。每页至少1440/390/320、空/载入/失败/无权限/长内容，核心动作加返回/刷新/原ID恢复；收费链只在原批准范围内进行。

## 当前未验清单

| ID | 必须保留的未验边界 |
| --- | --- |
| V01 | 本轮没有新的真实账号/浏览器回执；已存在的R09/R19/R05回执只代表其固定版本与时间，真实外部验证码/反馈处理不能冒通过 |
| V02 | 新设定器实际141/v2页面发布继续遵守“先完成当前维护”顺序，不因本审计接管共享生命周期 |
| V03 | 新成员工作台主站发布、商业模型质量、用户视觉及另一实体接收分别待核 |
| V04 | 执行工作区/多岗控制器与部分图像/人物内部处理器并非本轮全量代码审计；本轮无浏览器实测，不能宣称所有工具状态逐项验完 |

本报告只归纳已有对象和流程：输入来自原工程/Run/Asset/ScriptDocument/身份范围；输出是设计缺口及可复核验收项，交给原模块负责人接续，不新建业务权威账本、不自动采用/生成/重派unknown。审计五档为“有边界”；业务模块不因文档完成升档。

## 后到决策协议的真实边界

当前最终源码C082正常保523/cc/284实现，但原Run/Meter/调用数/operation/unknown未接的生产辅助派发保持关闭，SDK只库里有。新增决策只读类型不进入普通媒体选择；r9模型4/search2、4904Web/type/2863通过。旧r8九修复及47/7/14/2仍属原冻结，最终准确CI按新提交全验；不是新增用户批准的真实模型调用或永久免费。

## r11接续：两项闭环与两项有边界接线

原64项保持历史：既有10项闭环后，W12消息续读/服务端检索与W17设置成员键盘本轮再关闭。E10/E11已实际接入原Run/attempt冻结元字段、原账本与原事件时间线，属于有边界实现；配置默认/覆盖层与HTTP细粒度跨度仍未记录，不凭此升成全参数溯源或完整分布式追踪。因而为12项闭环、2项有边界接线、5项范围/已知边界、7项待验和38项建议；不是64个故障都已解决。

本轮r12网页4954/3原skip、Studio/type/2872、同包help89/model8/诊断4通过，搜索2为未改组件源的分列证据。后端原账/真实Cookie/PG与消息真实组件分别见完整交接。原r8/r9及b96d的行号/无实页声明为当时历史，不套本轮新包；当前共享页和用户视觉仍未签。未开启连续生成、双轨回退或新的模型费用。

## 状态更新（2026-10-30d）

- X11（历史 30d）：当时 W06/E09 待验、E16 部分推进。**已被 30o/30p 实页 supersede** — 见下方 30q；W06-return-keep 曾 PARTIAL（30r；无归档工程行），**已由 30v live PASS supersede**（archive-row fixture）。
- X10：探活路径见 `docs/ops/health-probes.md` 与 `web/lib/orafo/health-probes.ts`。
- 不把「待验」改成 Fixed。

## 2026-10-30n live re-verify (agent 33)

- **login / post-auth max-depth:** CLEAR on base tip `5b28f5131` after local JSX brace unblock in `canvas-asset-drawer.tsx` (syntax only). Evidence: `.local/live-reverify-20261030/probe-post-login.json` (login 200, `#home`, rootLen≫0, maxDepth=false). Contrast 30m BLOCKED.
- **W06 / E09 / E16 (30n only):** reached PARTIAL after JSX unblock; **superseded** by 30o/30p — do not keep quoting 30n as final BLOCKED.

## 2026-10-30o / 30p live re-verify (agent 33)

- Tip `957c379dff8f6c3c9ebec6993805166b9c369249` branch `fix/live-reverify-w06-e09-e16-5b28-20261030`.
- SoT: `.local/live-verify-20261030/results-30p.json` (at 2026-10-30T16:52:22.919Z → 2026-10-31T00:52:22 Asia/Singapore).
- **W06 kit PASS** (capacity/tabs/archive click/return); **W06-return-keep residual** was PARTIAL in 30r; **PASS in 30v** (archive-row fixture + round-trip keep).
- **E09 kit PASS** (1440/390/320 + labels + honesty cues).
- **E16 kit PASS** (help/director/PAW roving; platform-console honest developer:false empty).
- Playwright soft 「3 passed」≠ product PASS. **Do not Fixed** full W06 return-keep or developer:true console.

## 2026-10-30q leftovers inventory (agent 33)

- Docs-only tip: `docs/handoffs/2026-10-30q-live-reverify-leftovers-inventory.md`.
- 30r closed **W06-return-keep** as honest **PARTIAL** (no archive project row) — **superseded by 30v PASS** (`2026-10-30v-live-reverify-w06-return-keep.md`).
- **30w CLEAR-by-inventory parked** — no further thin fixture+live tip under batch rules (`2026-10-30w-live-reverify-clear-by-inventory.md`).
- **30s E19 PASS** — fill-example undo live+unit; options-only prior fixed (`docs/handoffs/2026-10-30s-e19-fill-example-undo.md`). Forbidden unchanged (payment / G-04 / MuseTalk / MiniMax / shared deploy / Drama fake-complete / canvas big redesign / DeepSeek / channel-keys/o3 / fake green). Push=NO.
