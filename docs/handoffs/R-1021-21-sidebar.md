# R-1021-21 侧边栏优化交接

## 当前接续：视觉第二轮有边界，待用户评阅

2026-10-21，用户新反馈原话：「侧边栏再简洁优雅一点，字号、图标和间距继续参考 LibTV 好好打磨一遍。」沿R-1021-21同一目标，不新编号、不标被改口；上一版未获用户视觉认可。本轮已重新实测LibTV公开字号/图标/间距并细化侧栏；减少底部卡框/重复说明和缩轻主导航字级/图标是代理实施选择，新稿仍待用户评阅。原入口/owner/手机关闭/当前项/onCanvas语义与业务门禁保持。

本轮起始HEAD/MERGE_HEAD仍3084228c、落后远程24提交，保留原合并；文档代理不改源码、STATUS或cerebrum，不暂存/提交/推送。以下旧尺寸、构建和UI结果仅首轮历史，不冒充新稿验证；本轮实际证据如下，首轮记录保留在后文。

### 第二轮实现与核查

仅studio-sidebar.tsx/css两文件：桌面13/20文字、32px行、18px图标、gap8/pad8，stroke1.5/当前1.8；LibTV对应button32/pad8/gap8/r6、内部span13/400/20、icon18，继承button16不当实际字16。品牌22图/18字，新建36px中性细框，创作/探索组间20px、组内2px；底部真实workspaceName+设置单行，无大卡框、图标底块、箭头和重复说明，消息/帮助固定。232/64保持，手机主14/44/18、底部13/16；原回调、owner、未读与手机关闭不变。

| 本轮验证 | 实际结果 | 边界 |
| --- | --- | --- |
| 侧栏专项类型与源码 | 通过；本轮2源码从source-before到source-after-final-build SHA完全零漂移 | 不称整个并行树冻结 |
| 独立真实组件生产构建 | 1944模块通过，2m13s；真实StudioSidebar与全局CSS、固定props、无API | 不替代整仓构建 |
| 最终整仓类型/资源 | tsc --noEmit退出0、typecheck-final.log为空；完整Vite2505模块通过，2m29s，输出refinement-v2/full-build-final与build-final.log，所引index-Bzj3O4oW.css实含font13/height32/gap8 | 其他任务修复自然进入共享树后按原标准复核；本轮未改其源码 |
| 中途整仓失败历史 | 曾因storage-space.tsx:11缺OriginalAssetDetail导出、204 always true、213 implicit id使tsc及2505转换后的Vite失败 | 后续已完整通过；历史失败保留，不作最终阻挡 |
| 主站1280×800 | 11项均13px/32px、唯一项目current，navclient=scroll582，footer702..800高98，无横滚 | 新视觉待用户评阅 |
| 主站图标栏 | 实际63px、Tab3D→技能焦点与tooltip已核 | 只核本轮实际状态 |
| 主站390DOM | drawer288、主14px/44行/18图，nav596/642/footer724..844 | 截图被asset-library重复libraryFileUrl/libraryError导入HMR覆盖，诊断图不当新手机验收 |
| 组件夹具390×844/320×480 | 无横滚、drawer288；非owner智囊团0、103未读99+、长工作室完整aria-label且client207<scroll221截断 | 固定props组件级UI，不当真实账户/消息业务 |
| 组件短屏滚动与动作 | 320content236/596、scrollTop360，参数台304..348/footer360..480；资产view=assets且drawer关；设置/新建夹具Dialog焦点在核查输入，drawer关，canvasCallbacks0 | 无API、设置保存、业务/收费或工程创建，不当主站真实Dialog链 |
| 本轮文档投影 | 按package.json等价入口顺序运行node scripts/feature-progress.mjs，再node scripts/feature-progress.mjs --check；两者exit1，均为R-1021-17 未同步到 README.md | 未生成投影，不修他任务登记、不降低校验 |

本轮证据.local/sidebar-20261021/refinement-v2/desktop-1280.png与rail-keyboard.png为主站，fixture-mobile-390.png与fixture-mobile-320-short.png为独立组件；browser-checks.json为DOM原记录，log和source-before/after留本机。main-mobile-390-hmr-error.png仅诊断。自己5331preview已停、视口已reset；共享5173/8790未动，无API/业务/收费/设置保存。既有MERGE_HEAD继续保留，未暂存、提交或推送。

2026-10-21，America/Los_Angeles。本文件是本轮可见对话和实际工作的摘要，不是完整聊天导出。协作规则见 [CONTRIBUTING](../../CONTRIBUTING.md)，现行要求见[台账](../design/2026-10-需求台账.md)，设计见[侧边栏规范](../design/2026-10-21-sidebar-redesign.md)。

## 目标与授权

用户原话：「侧边栏参考libtv优化一遍」。本轮授权范围为主站导航的研究、设计、开发和验证。黑灰薄荷、导航分层、收起、底部账户及手机抽屉为代理依据现有产品规则提出的实施安排，尚无用户对新视觉的认可。保持原路由、权限、余额、费用确认、采用、首帧和 unknown 原 ID 门禁，不增加收费调用或共享部署。

## 分工与现场

根代理负责公开 LibTV 观察、`web/components/studio-sidebar.tsx`、新增 `web/components/studio-sidebar.css` 及 `web/components/ui/sidebar.tsx`、真实浏览器与源码验证。文档代理负责本需求登记、方案、操作目录和交接；不修改业务源码。共享文档采用局部追加，保留 R-1021-20 五页及其他并行任务。

起始基线 `master` / `3084228c`，既有 `MERGE_HEAD` 指向同一提交。按现场约定保留原合并，不暂存、不提交、不推送，不收走他人修改。证据与产物留本机，不随 Git 提交。

## 首轮进展与证据（历史）

当前「有边界」，视觉待用户评阅。已重写侧栏与专用sn样式：232px文字栏/64px图标栏、四组导航、薄荷新建、底部消息帮助双列及真实工作室名/设置。手机宽min(18rem,100vw-32px)，中文菜单与触发器，显式showCloseButton=false保证仅一个关闭按钮；act先关闭Sheet再执行原回调，原props/owner/onCanvas语义保持，帮助三页和Skill两页正确标当前项。内收焦点轮廓避免滚动区裁切。

并行R20在侧栏新增传输台入口，已保留但其业务链路不归本轮。最终桌面导航行36px、手机min44px/图标42px，11行在1280×800完整可见；组gap12px、section底2px。最终2498模块构建包内实际包含这些CSS规则，不以较早构建冒充最后改动已入包。

| 验证或操作 | 实际结果 | 尚未覆盖 |
| --- | --- | --- |
| LibTV 官方公开界面研究 | 实见https://www.liblib.tv/公开首页主入口首页/项目/资产/插件，创作组画布/Agent、社区组学院/创作精选/挑战赛及底部版本更新；参考低对比当前行、单色图标与分组留白 | 登录内部不冒充已核 |
| 侧栏展开/收起、路由当前项、偏好恢复 | 真实5173/1280×800左齐、项目唯一当前项、无横滚；手动收起后整页刷新保持collapsed；1024×700恢复手动展开偏好、实际约231px，1023px自动collapsed | 视觉待用户评阅 |
| 桌面键盘与短屏可达 | 1280×800项目Tab到资产显示rgb(229,238,234)的2px内收焦点；图标栏实际约63px，3D到技能有焦点/提示。最终含传输台11行导航clientHeight=scrollHeight=539，全入口无需滚动，参数台626..662/footerTop673 | 非零未读/非owner真实UI未验 |
| 390×844手机 | 实际抽屉288px、单关闭；点资产和帮助URL变化且drawerOpen=false | 非零未读/非owner真实UI未验，视觉待用户评阅 |
| 320×600较早帮助页短屏 | 抽屉288px、正文320px无横滚；实滚scrollTop249，参数台409..453可见，footer465..600可达 | 此精确状态无保留截图，不当最终含传输台状态；非零未读/非owner真实UI未验 |
| 320×600最后主站工程页 | 抽屉288px仍在320内，原工程topbar tabs/actions使document.scrollWidth=360；随后HMR重置抽屉 | 不能报最新全页面无横滚，重置截图仅诊断 |
| 反馈与联系当前项 | 真实桌面分别点击feedback/contact，唯一current均为帮助 | 未提交反馈或外发消息 |
| 手机设置/新建原Dialog | 工作室设置打开焦点tab；新建打开焦点项目名，两者抽屉均已关闭，仅打开/关闭未提交 | 未创建工程或更改设置；画布工作台原onCanvas可能创建工程，未实点当只读 |
| 专项及完整类型 | 侧栏专项通过；整仓初次受并行WorkspaceOverview缺import阻挡，修复后一度通过，最终又被page.tsx336/346的assistantTrigger props及canvas-agent-recovery.ts90的recoveredFromServer类型错误阻断 | 未改他任务源码，不称最终整仓通过 |
| Vite资源构建 | 最终current-build2498模块通过，1m16s；index.html所引index-FayHNyrq.css实含36px行/gap12/section底2px | 首轮2492、2495及2497仅作当时历史；最终样式已入2498包 |
| 文档专项 | 六处登记、四细项精确来源、两前置关系及脑图归属通过；一次性检查脚本配置字段错误已修 | 不以专项当全项目投影生成通过 |
| 全项目文档投影 | shell无npm；按package.json等价入口先node scripts/feature-progress.mjs，再--check，均exit1：R-1021-17 未同步到 README.md | 保留他任务登记和原投影，不降低检查、不报重建成功 |
| R21自身目录对应 | 当前脚本按parentName匹配，无moduleId字段；四个D-SIDEBAR项与模块及override均严格为侧边栏导航 R-1021-21。最终再次顺序build/check仍仅报上述R17 | 他任务历史sidebar-navigation缺细项诊断当前不复现，不凭旧诊断改无关目录 |
| home-data | 等价node检查通过 | 仅空暂存范围，不当本轮源码交付已审 |
| 非owner/103未读独立组件 | 浏览器导航/回接超时，未形成UI通过证据 | 隔离夹具构建或静态断言不能当主站验收，非owner/非零未读UI仍未验 |

本机最终桌面截图 `.local/sidebar-20261021/desktop-1280.png`有效并含传输台11行，`desktop-rail.png`及`mobile-390.png`为较早有效状态；`mobile-320-short.png`已改名`mobile-320-hmr-reset.png`，此图仅HMR重置诊断，不作抽屉验收。摘要 `verification-summary.json`、current-build与build-current.log均留本机不提交。无真实模型、购买、消息发布/已读、反馈提交、设置保存或工程创建，不改共享服务。最后手机复核曾受并行storage-space导入缺件/HMR重置阻挡，不修他任务源码。

## 接续与交付

本轮独立组件夹具保存在 `.local/sidebar-20261021/offline`；浏览器回接超时，未补成UI验收。本轮临时5329服务已关闭且无监听，浏览器视口覆盖已重置；未停止共享5173/8790。无需依赖该临时服务接续。

先核实际侧栏源码与目标 tab，补齐本轮真实验证，逐条更新台账、模块、README、AGENTS、CLAUDE 与操作目录。文档投影须按顺序生成、检查，不手改生成物；失败保留具体原因，不补造证据。下一工具先核原合并是否由负责人处理，再按本任务明确路径审阅暂存与提交，不能结束其他任务合并。

本轮尚未提交或推送；交付提交与接收端取到的版本待实际 Git 结果记录。

最后同一侧栏文件被并行R18扩展StudioView的account/storage类型，已保留且最新侧栏专项类型再次通过；本任务视觉/回调未因此改变。最终2498资源包包含本轮36px规则已核，不能称整个并行工作树或同文件摘要冻结。
