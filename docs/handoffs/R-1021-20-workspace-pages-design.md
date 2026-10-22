# R-1021-20 五页视觉与阅读统一交接

## 目标与对话范围

2026-10-21，America/Los_Angeles。当前Codex可见用户原话「现在只改了skill页面 智能团 消息 传输台 帮助页面 还有工作室 都好好改一遍」。这是关键原话与任务摘要，不是完整聊天导出。用户随后确认「传输台」是文件上传、下载记录，并非参数台；最初暂按#console的代理假设没有实施，不标原需求被改口。

新增五页整页视觉范围现为「有边界」，新视觉待用户评阅；关联延续R-1020-38，不把旧稿当认可，不提升各页原业务五档。现行依据为[设计规范](../design/2026-10-21-workspace-pages-design.md)、[需求台账](../design/2026-10-需求台账.md)与[模块进度](../design/2026-10-20-module-progress.md)。

## 已接入口与文件范围

| 页面 | 当前入口与实现 | 本轮主要文件 |
| --- | --- | --- |
| 智囊团 | #council；报告与672正文、证据旁栏、行动前置，原讨论逐条展开；页头小拍沿原trigger | web/components/council.tsx、council.css；council-render.test.ts |
| 消息 | #messages；列表/阅读/编辑预览与空态重排，1100px以下单栏切换；原R04搜索、显式知道了、发布确认与草稿保护保留 | web/components/platform-messages.tsx、platform-messages.css |
| 传输台 | 新#transfers及侧栏入口，真实只读上传列表与本浏览器下载交付记录，查询/筛选/刷新/分支复核后回原项目 | transfer-center.tsx/css、web/lib/orafo/transfers.ts/test；asset-library.tsx及film-export.ts仅在既有下载入口记本地交付 |
| 帮助组 | #help、#help/文章、#feedback、#contact；搜索/主题/文章阅读与支持分流、目录收展和Enter定位 | support-center.tsx、support-center.css；帮助与反馈业务继续用原实现 |
| 工作室设置 | 侧栏工作室设置Dialog；账户/概览/模型用量分组、能力收展，Hooks与个人智能体原页签保留 | workspace-overview.tsx、workspace-settings.css，web/app/page.tsx仅对应设置分支与导入 |
| 共同接线 | 五页手机顶栏重复页名隐藏、两个套餐快捷入口在窄屏收起，头像菜单原入口保持；小拍页头44px/32图形 | web/app/page.tsx、web/app/workspace-reading.css；studio-sidebar.tsx只加传输台入口，保留并行R21侧栏设计 |

黑灰薄荷、局部正式OFL Noto、正文16/400/28、约672长文与44px触区统一。原解析、原文/代码复制与应用hash保持；600字/manual、费用批准、采用、unknown原ID、反馈/消息权限及共享部署门禁不变。并行R18个人中心与存储、R21侧栏和R04消息业务不归本轮重新实现或验收。

上传复用既有服务GET，按当前workspace/user/project/branch过滤，四并发读取已读取未归档项目当前方案，每项目最多200项；失败和上限单独提示。回原项目前再GET快照复核projectId/branchId，变化或失联只提示、不导航、不恢复上传。此页不直接继续、取消或重建原上传，不把读到的局部范围当全工作室/全部方案。

下载按workspace/user隔离存本浏览器最近200次已接入口交付，只接资产原件、已核MP4与固定字幕的既有点击入口，不存URL。状态「已交给浏览器」不能确认保存到磁盘，旧下载、其他入口与跨端记录不在范围；本地记录失败不影响原下载动作。本轮没有发起实际上传或下载，下载整链仍未验。

## 本轮验证

| 范围 | 实际环境与结果 | 保留边界 |
| --- | --- | --- |
| 帮助/文章 | 主站5173：首页、生成等待搜索仅1条、文章672px/16/28/24/34；390/320目录展开、Enter焦点与hash保持 | 不当本轮真实反馈提交或外联链验收；字体声明/样式量测不当逐字形命中 |
| 智囊团 | 5184完整壳：真实0报告、14席成员长文320、页头助手单入口开合；ReportReading实际组件静态样文桌面/320、证据下移及末尾 | 原创静态样文明确未运行模型，不当真实报告、模型质量或行动采用 |
| 消息 | 5184完整壳：真实0信空态、1280/1100/390/320前端未保存预览与末尾；退出保护后丢弃QA样文 | 零POST保存/发布，不当持久化收件详情、发布或自动已读验收 |
| 传输台 | GET实读3条原上传、reference搜索1条；点击前复核分支后回原验收工程93a7b72b-e35e-585a-ab04-5686e77708a4，未改内容或新传；下载0条空态和范围说明 | 未实际下载，不称入口到本地记录真实整链；局部读取不是跨端全量 |
| 工作室 | 桌面760px Dialog；320概览、能力展开、关闭与焦点、底部两46px按钮/内滚/页头左齐已核，打开项目仅ArrowLeft聚焦未点击 | 未保存配置、改角色/空间或验并行R18新页面 |
| 最终专项 | 根末次13文件111项，17:55:53开始、1.26s，全部通过 | 不是完整后端验收或用户视觉认可 |
| 类型 | 整仓tsc最后exit0 | 早前并行account/storage缺组件与类型错误为历史中途状态，不保留成最终仍失败 |
| 完整构建 | 标准Vite production build 2504模块exit0，evidence/workspace-pages-20261021/final-build.log | 资源构建不当共享部署；现有大chunk提示不是本轮已消除 |

本轮曾用2501模块预览排除当时并行未完成的account/storage，仅作过渡。最终localhost:5184服务器已换标准完整构建，没有排除、stub或替换。预览入口可从[帮助中心](http://localhost:5184/#help)、[传输台](http://localhost:5184/#transfers)、[智囊团](http://localhost:5184/#council)与[消息](http://localhost:5184/#messages)进入；运行状态接手时需重核，不承诺永久在线。

证据仅本机evidence/workspace-pages-20261021/，包含逐页截图、measurements.json、council-reading-fixture.json、verification-summary.json、source-final-sha256.json与最终构建日志。部分早期量测保留为修复前历史，最终以final*与studioFooter320为准：320×568智囊团/消息/传输台/帮助四页page315、inline1/floating0，浮动按祖先区分；传输width100%加margin40的339px横溢已改calc(100%-40px)，finalTransfer320.rowRight299px，消息顶栏最右303px。工作室底部两个46px按钮可见、Dialog内滚/左齐已核；打开项目只ArrowLeft聚焦未点击。帮助最终桌面1280×720/page1275/scrollY0，h1为28/40/500/Noto、outline none，help-final-desktop.jpg是最终全屏。空font shorthand不作逐字形命中证据，也不泛化固定视口结果。证据/.local/构建、会话和运行数据不得随Git提交；不补造旧证据。

## 文档检查

R20六账、设计、交接、D-PGV-001～005五个独立操作及P2/M0规划已按本轮实际范围更新；R38→R20只为阅读规范复用顺序，不是业务硬前置。五项有边界由各自源码与UI/样文的明确范围判断，不照抄业务父模块。R20专项文档核查通过：六登记/五唯一来源锚点/六本地链接/唯一现行与进度行，差异空白检查通过。实际顺序执行node scripts/feature-progress.mjs及node scripts/feature-progress.mjs --check，均exit1：功能与进度：R-1021-17 未同步到 README.md。未修改他需求、降低检查或伪造投影，不能称全项目生成物已重建。

## Git、服务与下一步

| 字段 | 本轮结果 |
| --- | --- |
| 基线/当前HEAD | master / 3084228cec43ecc6df6b103a8c8ebbfffc631528 |
| 既有合并 | MERGE_HEAD仍同3084228c；fetch成功，ff-only被未结束合并拒绝，不接管、不abort |
| 远程最终观测 | origin/master为3dfcab92c3979195874788c3e60080090c3cf9a5；共享引用仍可能变化，不据旧SHA假定已同步 |
| 暂存/提交/推送 | 均未执行；没有本轮可供另一端拉取的交付SHA，不强推或收走其他任务修改 |
| 家里数据检查 | 等价node scripts/home-data.mjs check在空暂存下通过；提交前仍须对实际暂存重跑 |
| 服务 | 共享5173/8790未起停；5184为本轮专用完整静态预览，未新增费用、模型、消息保存发布或任务采用 |

后续先由用户评阅新视觉；如验真实模型报告、消息发布/收件或实际下载整链，需按各自真实环境与授权单独留证。原合并负责人处理现场后，再逐路径审阅R20与其依赖的并行未提交源码、运行实际暂存检查并提交推送。保持已有工作区，不重置、强推或夹带证据/运行产物。

## 接续记录

| 日期 | 负责人 | 基线 | 动作与状态 |
| --- | --- | --- | --- |
| 2026-10-21，America/Los_Angeles | Codex主代理及分工代理 | 3084228c | 五页整页视觉已实际接入，R20有边界、新视觉待评阅；111专项/最后tsc/完整2504构建通过，真实空态/未保存预览/静态报告与未验业务分开；既有合并保持，未暂存提交推送 |
| 2026-10-21，America/Los_Angeles | Codex主代理与分工代理 | 3084228c | 首次登记五页整页视觉范围并记录传输台=上传/下载，不改参数台；当时实施进行中，不将旧R38证据当五页新验收 |

共同协作规则见[CONTRIBUTING](../../CONTRIBUTING.md)，相关Markdown历史见[R38交接](R-1020-38-markdown-viewer.md)。本文件不是自动锁；接手先核真实分支、工作区、合并、端口和任务归属。
