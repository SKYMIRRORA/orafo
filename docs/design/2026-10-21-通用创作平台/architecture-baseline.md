# ORAFO架构与能力基线核对

2026-10-21。本轮只读源码和现有进度文档，不运行数据库、服务、模型或收费任务，不做生产验收。文件行号为本轮工作树定位；模块五档以原台账为准，不凭源码存在升级。未核对部署二进制或当前运行环境。

## 2026-10-24 固定源码校准

本次接续固定 GitHub 源码 `3d3c78f26a1ee436933790351ef6440a9ee41bf5`，具体当前判断以 [spec/08](spec/08-源码差距与职责边界.md) 和 [spec/10](spec/10-五场景交付与实施决策.md) 为准；下文2026-10-21行号和数量保留为历史核查。新增专业团队/文字导演与专用记忆、原著道具来源已有受限实现；prop类型早由064迁移支持；Comic静态页导出和Graphic图形动效可复用。它们不等于通用计划编译、动态漫剧或受控媒体已接好。此次没有核对部署、访问主库、运行服务或调用模型。

## 结论

通用图片/视频平台应在现有领域对象、命令、Production、Runtime、资产、计费和渲染之上增加类型化创作合同及领域工作台。仓库已有商品视觉、漫画文档、确定性图层合成和短剧连续性模块，不能全当从零建设；但当前首页Skill入口不等于这些领域合同已向普通用户开放。

最有价值的复用是「作品对象与版本 → 固定输入 → 有界任务 → 原Run与费用 → 候选 → 审阅采用 → 确定性组合与交付」。新的通用CreativePlan应是这些对象的编排合同，不应复制成第二套任务状态、正文或钱包。

## 1. 真实技术与权威边界

| 层 | 本轮证据 | 设计约束 |
| --- | --- | --- |
| 前端 | web/package.json:7、:23、:34：Vite/TypeScript、React19、既有组件与样式依赖 | 沿现有前端模块增工作台，不把研究方案变成框架重写 |
| HTTP与持久化 | backend/go.mod:3、:6-10：Go1.26.4、chi、pgx、MinIO；backend/internal/data/store.go:33 | 模块化单体适合当前复杂权限与事务要求；媒体工人和网关可独立部署，无需先拆微服务 |
| 领域命令 | backend/internal/domain/types.go:24、:52，backend/internal/data/commands.go:38、:46 | CommandID/request hash、Actor、Scope、ExpectedRevisions、Correlation/Causation进入同一事务，沿现有CAS与撤销 |
| 作品数据 | backend/migrations/001_core.sql:23-36 | clip/track/caption、review、checkpoint、command、revision、domain event及outbox有既有身份，不另建相似平行真相 |
| Runtime | backend/migrations/002_runtime.sql:1-24；backend/internal/harness/types.go:14、:48、:67、:97 | Run状态、权限、预算、attempt和outbox共享；业务工作流状态不能冒充供应商结果已确定 |
| Production | backend/migrations/013_production_plans.sql；backend/internal/harness/production_types.go:30、:44、:63、:78、:92、:101 | Plan/task/run/artifact/handoff及generation已存在，复用依赖与返工代次 |
| Temporal | backend/internal/workflows/production.go:21、:29、:80 | 长任务调度、子流程原身份和确定性本地活动继续原流程，不将浏览器作为执行权威 |
| Provider网关 | backend/internal/gateway/gateway.go:1、:22、:37 | 网关只适配协议；不能授予采用权限。能力声明仅包含适配器实现控制，不按上游宣传假设可用 |
| 计费 | backend/internal/harness/billing_gate.go:15、:22、:47 | 报价、reserve、settled/released/held由现有Meter与操作身份处理；unknown不擅自释放 |

ProductionWorkflow子任务以原RunID形成WorkflowID，重试MaximumAttempts=1；本地活动另有有限重试。不能把「Temporal支持重试」理解为允许重新调用未知供应商（production.go:58、:89-95）。ContinueAsNew只在无附着子任务时发生，避免丢失外部请求关系。

计费代码允许Meter为空时直接返回（billing_gate.go:23）；这是现有可配置注入行为，不证明生产可省略计费。新媒体入口的准入必须明确运行档是否配置完整，验收不能只看domain单测。

## 2. 核心对象到建议对象的映射

| 建议概念 | 当前权威/落点 | 增量设计 |
| --- | --- | --- |
| CreativeBrief | structured brief、creative_entities及保护约束；ProductionFrozen固定正文/brief | 加图片/视频公共目标、受众、交付规格和不可变项字段，领域子型保留，不复制一份正文 |
| CreativePlan | ProductionPlan/ProductionTaskSpec（production_types.go:30-51） | 作为有版本、可审阅的制作图与任务编译输入；编译到现有Production，不另设执行器 |
| SourceDocument | ScriptDocument（domain/script.go:14-99） | 沿块ID、锚点、修订和来源；不能把完整剧本塞进notes后另有两份权威 |
| Asset/Subject | domain/types.go:114起Asset、:131起Take；creative entities及参考绑定 | 角色/商品/场景/品牌是语义实体；具体图像视频字节是Asset，候选Take和采用关系独立 |
| StillLayout | product_visual_design.go:10-47；现有design domain、poster编辑 | 基于image/text/rect图层扩展可编辑排版；保留原件，价格Logo文字优先确定性层 |
| ShotPlan | FilmGeneration/FilmSource、film continuity与start/end状态 | 可补表演节拍、机位路径和覆盖；与原分镜实体关联，不能替换已冻结首帧 |
| Panel/Page | domain/comic_document.go、comic_graph.go、comic_render.go:14-58 | 漫画页/格/气泡已有模型；漫剧新增时间化动画及声音，不把静态漫画当漫剧 |
| Timeline | 现有timeline/track/clip/caption，data/timeline_edit.go:226 | 可加转场、可控音画关系和嵌套序列合同，但不能新造浏览器独立时间线 |
| Evidence/Finding | production_artifacts、drama_agent_findings与原媒体回执 | 新增实际图像/片段/音轨观察和时间码证据，结构通过、专业建议、用户采用分离 |
| Delivery | product visual package、comic render、media导出及source package | 交付清单记录文件hash、源版本、输出规格、工程投影、缺失依赖；下载JSON不能称已导出PNG或成片 |

## 3. 现有图片、电商和漫画能力，必须准确继承

### 商品视觉并非空白

backend/internal/harness/product_visual_method_builtin.go:7-18已有固定方法orafo.product-visual@1.0.0，显式安装、Verification=adapter_implemented_live_unverified。它固定真实商品原件、逐条确认资料、可选品牌、明确文案和背景方向；只把背景/光线交给图像服务，商品原件和文案不送模型。固定画板组合，逐尺寸人工检查后登记真实PNG和ORAFO源工程ZIP。不能据此声称支持任意PSD/AI或任意字体。

输入/规划：domain/product_visual_plan.go:37-96；来源：domain/product_visual_source.go:39、:107。构图：domain/product_visual_design.go:10-47、:78-120：图层仅image/text/rect，最多64层，尺寸最多4320，Rotation必须0，字体与文字长度等受约束。不是自由矢量编辑器。

执行与历史：harness/product_visual_background_*、product_visual_method_design/output/review/package系列已有实现；迁移060与061包含背景、design、render、review、package、actions、admissions等。后续电商工作台应暴露并增强这些合同，SKU矩阵与多语言广告版本是新增能力，不能先改写现有背景专用方法为可任意编辑商品。

backend/internal/artboard/renderer.go:1、:25-90是固定Node/浏览器/字体/模块digest的本地Canvas渲染器，并非公开任意代码绘制API；字体及授权原图要hash核对。通用StillLayout可复用它确定性合成路径，扩图层种类须版本化并验渲染一致性。

现行模块进度文档:52将排版列有边界：改字不重新生成，多尺寸可分别改；PNG/JPG/ZIP导出受本机画板配置阻挡。:149将商品视觉列库里有，首页Skill不走该方法。前端能排版与完整领域方法已经向用户开放是两件事。

### 漫画已有原文档与渲染，动画仍缺

harness/comic_method_types.go:12-22是一页六格的文字结构候选，经作者独立核对后创建可编辑Comic文档；明确awaiting-drawings，未完成绘制，也不做格转动画。其scope不允许媒体生成，不能因新通用目标自动扩大该profile。

domain/comic_render.go:14-58与comicrender/renderer.go:1、:28-66读原Page/Panel图，冻结Canvas profile，输出PNG结果。这能复用静态漫画输出，不等于分层动画、角色运动、表情、口型、配音和漫剧时序已具备。模块进度:159将漫画列库里有，:165明确分层动画口型无对应能力。

### 片场已有轻量原型，不是完整3D预演生产系统

模块进度:110：可摆素模、机位、姿势和轨迹，截图下载并可从画布放入项目参考；不进项目快照，模型上传与全景背景未接，也不是R6三维导演台。:176一带专业三维导演台仍为规格。LibTV风格3D预演需要增场景版本、人物/机位轨迹、时间化状态、可播放预演和GLB/外部往返；不可把已有片场演示说成等价实现。

## 4. 短剧/电影路径与普通通用生成的边界

Film已有连续性：domain/film_continuity.go:137、:345，FilmSources冻结来源，harness/film_image_reviews.go:21-50核实际候选与审阅，film_runtime.go:31准备Run，:142检查配置。

前端web/lib/orafo/film-production.ts:36把实体、takes、Run、首帧固定绑定与来源新鲜度投影为制作项。:107-119无当前已采用首帧或人物/场景已采用参考时阻断下游视频。应扩镜头合同与质量检查，不能借「通用视频」绕开Film profile既有门禁。单图节点可保持轻路径；电影工作流需要严格导演合同。

时间线已支持trim/split/move/volume/fade等命令（web/lib/orafo/timeline.ts:242-358），服务器data/timeline_edit.go:28、:61、:117、:226核来源范围/锁/版本并原子编辑。当前模块文档仍把专业剪辑列规格；不能因有剪切命令称专业NLE已完成。

backend/internal/media/film_delivery_test.go:20有真实30秒与第三镜局部返工验收测试，media/audio_delivery_*有独立声音渲染与响度检测代码。测试文件存在不等于本轮已跑；本轮没有执行这些测试，也未核其运行环境。

## 5. R-1021-07十四岗的当前真实边界

backend/internal/drama/catalog.go:91、:98、:106明确仅episode_writer/script_reviewer与首批任务/操作available；其余合同即使列在roles/tasks/operations.json也unavailable。十四岗规格数量不是十四岗已接线。

harness/drama_agents_runtime.go:14-24只许固定上下文的文字Run，排除session/memory、媒体参数及其他profile；固定资源被准备不等于模型实际读过。该文件:32起系统合同要求实际读取和原回执，严格JSON、inputDigest，不允许自动采用或请求其他Agent。专业岗位与平台多代理执行是不同权限。

Production接入在drama_agents_production.go:30起核Domain、Invocation、Task、Operation和generation；原WaitingExternal/Interrupted未解决时拒重派。:70-85结构/摘要通过只产出drama.role.result，checks明确candidate_only_not_adopted。source revision、候选、finding和已复验状态均在事务内核对，返工需要以实际被审候选为归责对象。

专用HTTP在drama_agents_http.go:111-112挂/drama-agents/v1；094_drama_agents.sql:2-71保存prepare、binding、tool calls、proposal、command、handoff events、finding、rework及复验记录。这是库里有的专用入口，不是普通制作UI或十四岗媒体执行链已开放。

## 6. 通用架构如何接入与迁移

1. 新建领域合同层之前先列对象所有权：源文稿归ScriptDocument、设计归design/Comic、媒体归Asset/Take、任务归Production、执行归Runtime、费用归Meter。CreativePlan仅持版本引用与任务拓扑。
2. 共用ReferenceBinding采用role（identity/product/scene/style/motion/firstFrame等）和固定版本；增加新role须适配器明确支持，不能原封转成任意referenceAssetIds。
3. 先将StillLayout与ShotPlan做带schemaVersion的旁挂合同，保旧profile原输入与历史Run解释；不得将历史未冻结引用迁成假冻结、或补造以前不存在的审批。
4. 每个领域配方编译到ProductionTaskSpec或现有专用profile，逐步接可用工具。严禁用通用模型tool permission吞掉专用prepare/admit/review。
5. 新UI通过领域命令和只读投影读写，画布、列表、故事板、图层与时间线是同一对象的不同视图；不在localStorage另写作品权威。刷新应从服务恢复同一任务。
6. 失效图是引用关系与来源digest的投影；原候选保留，当前视图标stale，重新生成只从明确失败/用户新增授权开始。改变文案不应自动让已生成背景失效，改变角色服装则影响相关镜头而非全片无差别重来。
7. 批量任务增加包级费用上限、并发和停损，但每个供应商操作仍有原OperationID/quote/hold。一次点击不能默许全部重试、自动采用或无限候选搜索。
8. 迁移用增量表/字段和feature flag、明确version adapter；旧任务与unknown只读恢复路径继续保留。具体迁移编号应开工时查远端，本文不预占。

## 7. 高风险的设计误判与验收要求

- CurrentView不能把「候选已生成」显示成「已采用/成片完成」；生成成功、技术可读、内容合格、用户采用、实际交付分别记录。
- 声音、时间、空间及商品文字不能用一个通用embedding相似度代替检查；商品事实与镜头叙事分别有领域判断。
- 「准备了模型上下文」不是「读过」，「引用预演」不是「执行遵循」，「结构测试通过」不是「电影感认可」。
- 大整包下载应包含固定版本素材清单、字体许可/依赖、命令/时间线或设计投影和文件hash；不导出密钥、私有运行payload或别人的素材。
- 服务状态、主库迁移、模板安装、真实供应商能力和商业质量未在本轮核对；本报告不能成为部署/付费调用授权。

建议本轮完整设计给每个模块列输入/输出、权威对象、命令或工具、状态、错误恢复、采用与计费关卡、细分验收、复用源码和新增范围。这样下一批可直接分工开发，而不是再追加一张模块名称表。

## 8. R-1021-13建议：WorkUnit多态，不将全平台塞进Shot

根任务编号R-1021-13。远端已前进而本地六账改动重叠，当前仅做独立设计，由主代理处理交付边界，不执行Git写操作。

建议CreativePlan含WorkUnit集合与类型化Dependency。WorkUnit不是新执行表，而是可版本化计划节点；编译后关联已有Production任务或领域命令。

| workUnit.kind | 核心对象与完成条件 | 不可误映射 |
| --- | --- | --- |
| still | 单张画面/图层设计与尺寸变体，检查商品/文字/构图后导出 | 电商图不需要人为造时长与镜头轨道 |
| layout-set | 同一SKU/文案组的多尺寸输出，逐输出审核 | 不是用一个已审正方形自动批准全尺寸 |
| panel | 漫画格与气泡/阅读顺序、静态画面 | Panel没有天然时间轴，格转动画必须新增timed-panel/sequence映射 |
| shot | 带空间、表演、机位、时长及前后连续性的镜头 | 一个供应商视频片段可能只覆盖shot的一部分，segment不能当shot权威 |
| audio-cue | 台词/旁白/拟音/音乐，sample级来源与时间 | 不能把一段TTS当完整声音设计 |
| sequence | 多shot或timed-panel与声轨的组合/嵌套剪辑 | 视频片段数组不能代替可编辑时间线 |
| delivery | 某版本的尺寸/语言/编码/字幕/源包交付 | 完成下载不等于五类专业质量已验 |

依赖区分hard-input（必须已有采用资产）、continuity（需保持状态）、style-lock（共享视觉规范）、timing（音画时序）、derived-output（图层/尺寸/编码派生）。依赖类型决定失效范围与是否能并发：改折扣文字仅让相应text-layer与导出失效，背景生成可保留；改人物动作影响该镜及连续性相邻镜，不能默认重做无关电商设计或整季。每个WorkUnit有inputRefs、planRevision、constraints、acceptance、budgetScope及compiledTaskRefs；候选与采用仍挂原资产/命令，不能加一个authoritative adopted布尔复制现有关系。

领域Recipe应决定必须经过哪些类型和闸门：图片可brief→still→delivery；电商可product-facts→layout-set→delivery；短剧可script→shot→sequence→delivery；漫剧可script→panel→timed-panel/shot→sequence；电影可从实拍素材或外部工程进入sequence，不强迫每镜先AI出图。创作路径与素材来源要正交，才算通用。
