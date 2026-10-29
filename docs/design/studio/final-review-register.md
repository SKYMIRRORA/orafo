# 设计图与真实页面评审登记

更新于2026-09-16。本登记汇集本轮界面重做的设计、实现和验证证据。

## 结论与范围

[对照画廊](review-gallery.html)登记106条页面、控件和状态板，共46类别，覆盖19个原要求类别及追加的版本比较、片段替换、历史、资料、只读、对象字段冲突、协作、制作计划、上传、结构化简报/参考、转录、真实媒体制作、固定参考生成、交付版本、结构化剧本覆盖与文稿文件工作面。每条分别列出审过的生成图、真实浏览器截图、实施范围、具体差异、行为证据及未验证状态。

这106条不是106页完整验收。[完整清单](ui-inventory.md)仍有104个页面/工作面与51个控件家族。[登记JSON](implementation-gates.json)明确将`all104Implemented`和`allStatesVerified`设为false，保留所有104项的未完整验收状态。没有匹配实际截图的控件/异常状态板显示“暂无对应截图”，没有拿生成图补充成实际页面。

画布最终采用`01-canvas-v4`，设计编辑器采用`07-design-editor-v6`，首页采用`02-workspace-home-v3`与窄屏`09-workspace-responsive-v2`。旧门禁中的画布v3、设计v3已登记为被后续版本替代。各领域最终版本与独立问题详见[总视觉评审](visual-review.md)、[编辑器评审](editor-visual-review.md)、[领域面板评审](domain-visual-review.md)和[运行能力评审](runtime-visual-review.md)。本登记中的批准是有限实施范围的开发评审，不是用户研究或全部规格签收。

## 本轮最终证据复核

- 主画布、桌面及手机首页已改用 `evidence/ui-redesign-deployment-examples` 的最终Docker生产截图（20:55:51构建）。画布实际六对象包含16秒静态图片预演候选，未自动采用，无节点相互遮挡；全览缩放需要放大或聚焦操作。三个项目和全部素材均来自真实导入。`browser-results.json` 记录只读核验、素材哈希及快照不变。
- 早先 `evidence/canvas-review-2026-09-15T10-16-41-344Z` 的1440/1920/390布局与 `canvas-tools-2026-09-15T10-04-59-972Z` 的拖动/选择证据作为补图保留，不冒充最新候选媒体状态。项目集合、登录、创建对话框仍采用 `ui-redesign-workspace` 已等待过渡和解码的截图；390首页保留两个44像素创建/导入入口。
- 项目导入引用`evidence/ui-redesign-import/result.json`、`entry-progress-recheck.json`及`success-dismiss.json`。三次实际ZIP导入验证对象/资产/Take/clip数量及哈希、非法ZIP无残留、实际请求进行时关闭保护、成功关闭后首页立即刷新。桌面和390入口、进度、关闭保护最终均通过。进度测试延迟转发真实请求，未替换后端结果；新验收项目已归档。
- 分支、固定审核、交付和部分运行面板主截图保留旧外壳时期的复杂状态证据。画廊明确标注旧橙色导航/旧标识，不能用于证明当前外壳。分支、审核、交付另附更新外壳后的生产只读空态，成员主图换为生产只读新截图；空态截图没有替代真实冲突、固定版不可变或已完成导出的行为证据。
- Runtime/Prompt/Skill/Memory/Assistant证据覆盖本地编译、方法样例验证、记忆确认/争议/停用/删除，以及真实Temporal缺料、steer与cancel回执。请求attempts为0；没有将未配置模型时的禁用试用按钮当成模型效果、计费或外部服务可用性验收。状态板中的未知结果和权限变化也没有伪造UI终态。

## 仍待推进

presence与时间线/蒙版租约已有后续独立证据；文字CRDT、完整多对象Agent协调、专业波形/调色/多机/音频工作台、Brief全部交付与权限流程、剧本专业导入/外部修订匹配/批量拆镜和全面模型质量/费用核对仍待完成。现有截图只证明其实际状态；六类公共异常/权限状态没有明确证据的部分继续待验。

追加的TakeCompare已完成7组真实主链、3组只读补验和3组针对P2的真实反馈复验。History/ProjectDetails/ReadOnly的5组生产前端验收使用真实数据、成员与一次真实提交后的丢回执故障。ClipReplacement记录3组真实项目主链和5组隔离组件fixture，画廊精度状态主图明确标为“实际组件隔离测试截图 · 非后端提交”。各项最终图、桌面/手机及关键异常实际截图都已独立查看；图中未实施的完整历史恢复、滑杆/同步缩放或AI对齐等保留限制。

History/ReadOnly另补2组真实归档检查点回归，修复桌面和手机嵌套Escape双关闭及返回焦点丢失，全程只读、零命令。4组隔离实际组件补验分别证明50,000个Unicode字符截断与完整下载、超过256KiB的明确不加载提示、真实空文件、当前设计图层与对象采用PNG区分；它们使用测试props与实际data URL/既有图片，不声称真实大文件上传或新实库对象验收。截图链接以“隔离组件截图（非后端提交）”明确标记。原有History补验没有增加完整页面完成计数。

ProjectConflict新增桌面与手机两条登记，真实双客户端六组验收覆盖匹配基线、选择性原子提交、再次冲突保留选择、同ID回执恢复、权限变化、队列剩余项显式继续与复杂操作不拆分。离线多字段输入用隔离输入器调用生产命令形成，处理发生在实际Workbench；网络延迟/丢回执有明确故障注入记录。390错误反馈聚焦及可见性、radio键盘操作、Escape返回和忙时关闭保护已验。实际图与生成图均已独立查看，104工作面与51控件总范围不变。

媒体卡片新增第41条状态登记：真实上传双图片、16秒静态图片预演、两秒测试WAV及UTF-8原件，五组主链、三组键盘/窄屏与四个函数fixture分别记录。候选预览不写命令、采用状态不变；错误重试、播放互斥和文字全文均真实验证。手机在约0.546缩放下动作名义44px，原生播放器与更小远景不据此全数通过。设计已有采用时仍显示采用原件，未采用设计候选才不替代图层。

升级壳补丁经过独立只读审查及实际浏览器验证：完整SHA静态壳成功后激活，保留上一代资源，不自动刷新或清IDB；失败安装不替换旧壳。旧活动页兼容补验使用捕获的上一版bundle在隔离容器复现，前镜像不可用的边界已明示。升级profile中的journal为空，不能据此宣称非空队列升级也实测，非空队列由独立Conflict主链覆盖。

[生成提示词与修订记录](prompt-register.md)保留逐页提示词及被否决的历史版本，画廊也提供入口。

2026-09-16增量独立查看了上传三张定稿与13张实际截图、结构化简报/参考四张设计与六张实图、转录三张设计与六张实图。上传通过真实PG/SeaweedFS四组集成与两套浏览器流程；唯一候选、101 MiB原件、S3恢复和状态写故障有独立证据。Brief主链六项与只读重截通过，但补充脚本因重复alert定位中止，未将冲突/撤权整组算成功。转录真实供应商主链与确定性PG fixture的人工校正/字幕采用分别登记。所有新增条目仍是有限覆盖，不扩大为PF18、纸上剪辑或完整字幕语言工作表完成。

2026-09-16追加ScriptCoverage四条。四张定稿逐张自审，root独立批准最终桌面v3、覆盖桌面v2、390手机v2与状态v2的有限布局/语义；随后root亲看实际1440剧本、固定Take覆盖及手机底栏。记录4组实库测试和8组真实浏览器主链/补验，涵盖原稿原样保存、稳定场块、独立要求与具体素材确认、单镜提案幂等、来源变化待复核、本机草稿、真实CAS、丢回执核验和真实reviewer历史读取。所有引用实图已亲看，原Script条目纠正为历史简版。主截图来自原生v7；最终sourceScriptId/sourceBranchId与整块hash强化已有实库证据，生产8089最小补验独立记录，不把旧截图倒签为最后部署验证。该批次后续已补直接文件入口和受检导出，见ScriptFiles；外部修订匹配、分合块、完整格式互通、批量拆镜、Clip源区间覆盖及跨项目来源审计历史UI仍待完成。详见[剧本评审](script-coverage-review.md)和[实际证据](../evidence/script-coverage/README.md)。

## 产物验证与更新

2026-09-16追加Pronunciation六条。官方Qwen/Adobe研究、内置imagegen逐图生成、自评和root独立有限审批先于UI。当前仅显式普通送读文字替换，未支持的音素/SSML/模型指令不伪造；9组领域、真实PG与包移植、真实Temporal独立OS worker kill/restart、实际双客户端桌面/390、原回执GET与停用/本机草稿恢复通过。root已亲看实际三栏、完整手机句、并发保留旧选择、三方基线与停用历史；放弃控件图仅底部动作及确认区批准，未照生成器添加200字计数。音频来自本地协议mock的测试不代表模型发音听感，真实供方词典小样另行登记。见[词典评审](pronunciation-review.md)与[验收](../evidence/pronunciation/README.md)。

`implementation-gates.json`记录每个源图、实际截图和证据文件的相对路径、修改时间、SHA256及图像尺寸。时间来自文件元数据，用来识别证据版本，不冒充独立浏览器采集时钟。

从仓库根目录运行：

```powershell
python rebuild/design/build-review-gallery.py
node rebuild/design/check-review-gallery.mjs
```

生成器会验证104/51清单计数及设计图、实际图、证据和评审文档存在，并自动补齐 `prompts/` 中尚未登记的实际提示词文件。新增提示词不代表该稿获准。类别筛选从真实登记补全，不会遗漏后续新类别。HTML使用本地相对路径，没有外部脚本、字体或图片请求；应保留`rebuild/design`与相邻`rebuild/evidence`目录关系一起查看。

[画廊检查结果](gallery-evidence/results.json)验证所有主图解码、46类筛选（包含原要求19类）、生成/实际/隔离组件标记区分、放大与Escape返回、全文搜索、空结果、1680与390无横向溢出；检查无页面错误和外部请求。检查截图[桌面](gallery-evidence/gallery-desktop.png)、[窄屏](gallery-evidence/gallery-mobile.png)、[上传](gallery-evidence/gallery-uploads.png)、[简报](gallery-evidence/gallery-brief.png)与[转录](gallery-evidence/gallery-transcript.png)均已实际查看。此检查只验证评审HTML，不是再次执行整个产品测试。

后续修改登记记录请编辑`build-review-gallery.py`，布局修改`review-gallery.template.html`；重新生成并检查。替换实际截图或新增页面后也应重建，以更新证据指纹与时间。


2026-09-16追加ScriptFiles三条。官方Fountain语法研究、内置imagegen桌面v2/手机v1/状态v1、自评和root独立有限批准先于UI。原生v10、真实PG/S3和Chrome七组验证严格UTF-8/BOM/CRLF、117字节原件下载、当前固定TXT/Fountain转义回读、已有稿件另建独立对象、两类未知同单恢复、原件已保存但CAS拒绝和390真实reviewer。十二张实际页面亲看，发现的禁用按钮灰态与状态信息色已修正。尚未将本次原生文件功能宣称为8089生产部署通过；完整格式互通及其它剧本剩余范围见[文件评审](script-file-import-review.md)。

2026-09-16追加CaptionLayout三条。官方字幕样式与安全线研究、四张内置imagegen图、自评及root独立有限审批先于UI。原生v13六组主链与v14四组控件/局部/裁切补证、真实PG项目ZIP、固定snapshot横竖MP4字形对照通过。root另亲看390全画幅与实际PNG局部并批准本批部署；实际画幅内外测量含描边，安全规则不是平台强制规范。既有83条/40类别全部保留。自动语义分行、多语言/RTL、批量及自动遮挡仍pending，正式8089 Linux API/Temporal worker补验已PASS，root亲看发布PNG与2秒成片帧，字体SHA/负坐标/完整解码/桌面390及静态哈希见production-release-2026-09-16-caption证据。见[字幕评审](caption-layout-review.md)和[证据](../evidence/caption-layout/README.md)。


## 项目阶段摘要增量（2026-09-16）

新增ProjectStages两条，现94登记/43类别，104工作面与51控件并未因此变成已完成。桌面`project-list-lifecycle-v2`及390`project-list-lifecycle-mobile-v2`在根代理独审后实施，配对实际`evidence/project-list-lifecycle`截图。首页/列表/总览共用指定方案事实；阶段、负责人、日历截止与暂停筛选有4+2组真实浏览器证据。单项摘要失败明确为真实GET上的网络夹具，未知仍保留；离线缓存标明上次读取，v17实际打开缓存方案画布且不自动开覆盖检查器。生成封面和计数没有作为项目数据。

本轮图库检查94条图片均解码、43分类筛选、390无横溢，未调用API或模型。旧首页/列表图保留先前已部署布局，新阶段增量分别登记；完整客户接收确认与组织交接未完成。


## 品牌母版增量（2026-09-16）

新增BrandKits五条，保留此前94条，现99条/44类别。官方Frontify/Brandpad研究、内置imagegen五最终稿、开发代理自评与root独立有限批准先于新UI。实际原生17组及PG/HTTP验证不可变发布、两个项目独立pin/升级、真实原件与同渲染器精确PNG、SVG仅原件下载、当前workspace权限、未知同单GET/CAS、离线/390与独立本机草稿。root已独审四主图和放置错误/CAS图；双标签新实拍由开发代理亲看，root独审结果另补，不倒签。

独立代码审发现的跨标签共享草稿P1已修，回执只关联原表单ID/修订，另一表单完整输入与旧CAS仍保留；原13组重跑和新增4组通过。品牌PF06.1/06.5保持partial，完整Canon/自动规则、复杂格式/字体安装/客户ACL及其它未验状态保持待完成。见[评审](brand-kit-review.md)与[证据](../evidence/brand-kits/README.md)。本批未宣称8089品牌发布已验。

## 作品集合、独立本机草稿与声音补证（2026-09-16）

保留原99条/44类别，追加Collections四条、LocalDrafts共用控件一条和VoiceStudio草稿一条，当前105条/46类别。四张集合最终图与共享草稿图均先审后实施；集合16组原生主/补充、共用草稿8组（第8为503网络fixture）、声音两标签6组和原声音4组分别链接。root独立亲看集合四补图及声音390全文/unknown两图通过。回执只GET核验、404不自动POST；明确原身份重试是独立有权限动作，外来回执不清当前稿。

PF08.2/PF14.1/PF14.2继续partial。真实发音另有root执行的唯一一次TTS：原文ORAFO保持，冻结送读欧拉佛，1.36秒WAV哈希/完整解码/播放通过，仍未采用；不宣称人工声学或品牌批准。16组集合和本机草稿未调用模型，声音拼接只用明确确定性WAV fixture，证据不能合并成模型质量。正式8089与Service Worker部署复验待root统一执行。

全量矩阵保持313需求/440章节/verified1；104工作面和51控件仍未全部验收。生成器重新计算每个设计/实际/评审/行为证据的SHA256，HTML检查不访问产品API或模型。详见[集合](collections-review.md)、[共用草稿](local-drafts-review.md)、[声音草稿](voice-local-drafts-review.md)、[真实发音](../evidence/real-pronunciation/README.md)。

## 导入声音原件增量（2026-09-16）

保留原105条/46类别，追加VoiceStudio一条组合板，现106条/46类别。官方Adobe/Descript参考、内置imagegen、root自评和开发子代理独立有限图审；只实现既有声音工作区中的归档原件区，不照图新增壳和导航。独立再读去重／错误两处代码并逐张亲看四张实拍：归档来源不冒充当前制作回执，原文与送读完整可读，播放器无采用动作，404只影响播放。原生实际三组通过，独立项目归档，内容／制作写入0而presence另记。

PF14.1/14.2继续partial，正式8089仅前端小补已补真实原件导入三组及缓存profile的SW升级结果；root与独立子代理亲看正式桌面／390两图。音频SHA及bytes保留，无模型调用／隐式确认或采用，历史送读仍需重新核对；此前四域工作区生产验收不改判。未保存删除句段的去重交集仅代码审，不扩大为实测覆盖；无文稿媒体库、嵌套归档历史、自动重关联和声学质量仍不在已验范围。见[评审](voice-imported-originals-review.md)与[验收](../evidence/voice-imported-originals/README.md)。

## 实体身份、状态与明确引用增量（2026-09-21）

保留原 106 条 / 46 类别，追加 EntityDetails 六条，现 112 条 / 47 类别。六张生成最终稿已先审后实现；实际原生 7 组主链、2 组补充与最后的 390 未保存稿/1920 引用差异补拍分别登记。root 亲看本机稿撤回对象与精确选择，要求去除差异正文的内部路径；已复用中文字段定义，冻结正文与摘要保持。

PF06.2 登记 partial。仅当前项目方案的明确 Binding 更新，身份/状态/确认/采用分开；真实固定 Take、原回执只 GET、Brief/字段锁/CAS 和旧引用保持有证据。完整 Canon/剧情时间/跨项目升级、动态详情跟随、全部维度/设备/辅助技术及同实体多标签草稿并发矩阵仍待完成。原生截图不冒充 8089 发布验收；高 1900px 同屏图明确为补充，普通 1080px 图按滚动读取。所有本轮补拍无供应商调用， fixture 重归档。详见 [评审](entity-details-review.md)、[证据](../evidence/entity-details/README.md) 与 [实现边界](../../studio/entity-details-implementation.md)。

## 画布关系缩放与只读记录增量（2026-09-21）

保留112条/47类别，新增Canvas两条，现114条/47类别。官方ReactFlow参考、内置imagegen五轮桌面修订和既有手机图、自审、根代理亲看批准后实施。根代理已复核桌面选中关系/未放到画布禁用，以及390查看层/末行说明。实际标签阈值、14屏幕px、保留全部开启路径、只读定位不改选择/正文、44px命中/焦点返回、真实viewer和归档项目0命令POST有原生证据。缺失端点明确标为GET快照fixture；所有实体与记录操作前后完整Snapshot SHA保持，临时成员禁用。

保存视口与异步fit竞争有复现后修复，六种非法/无保存值恢复正常fit、四次重载和真实同文档项目切换已验；原选择3+6组、拖动4组继续通过。C08保持partial，8089关系版本部署与生产性能由根代理后续执行，未宣称全关系平移已过33ms或固定资源资格通过。见[设计合同](canvas-relations-contract.md)、[实机证据](../evidence/canvas-relations/README.md)、[相机回归](../evidence/canvas-camera/README.md)。


## Prompt 作者工作台 034（2026-09-21）

保留此前114条，新增PromptAuthoring五条，现119条/48类别。五张最终生成图经过作者自审与根代理亲看；真实桌面、390定位、确认、原回执及最终Runtime来源/完整候选名再次独审通过。初版手机焦点被底栏挡住、英文网络异常、draft-UUID候选标题均经过实际修复再评审，不把淘汰状态当通过。

AI01/AI03/PF19.2/PF19.3均partial；PF19.3仅项目版本/default子集，安装来源/依赖/权限/启停/升级管理没有实现。原生4组作者UI与8项Go、隔离3组实际Temporal执行分别登记；后者仅2次loopback HTTP mock，不加载供应商配置，不代表真人模型质量。生产部署验收另有独立目录，不把原生图冒充生产。参见[设计评审](prompt-authoring-review.md)、[作者验收](../evidence/prompt-authoring/README.md)、[实际执行链](../evidence/prompt-authoring-live-runtime/README.md)与[实现边界](../../studio/prompt-authoring-implementation.md)。


## 2026-09-21 EntityDetails 8089 生产复验

新版 8089 独立 7 主链、2 补充、390 本机草稿及 1920 中文真实前后差异补拍通过，全部 pageErrors 为空。根代理已审主链桌面和 390 viewer 回执；后续展开差异/禁用撤回图独立保存，主代理可按链接复核。EntityDetails 六条画廊改为生产证据目录，原生历史保留。只计既有批准范围，PF06.2 继续 partial；无模型调用，测试项目归档、临时成员停用，详见 [生产证据](../evidence/entity-details-production/README.md)。

## Prompt实验 AI02 / 035（2026-09-21）

追加5条PromptExperiments，保留既有登记。十二轮imagegen修订留下五张最终批准图；先官方参考、自审和根审，再实现原子后端与UI。根代理亲看5张主实机图通过，要求0待派发时禁用停止及已知单位显示中文；已只读原4份完成结果定点修复，冻结Plan/Experiment完整不变，0新增模型请求，根代理已亲看两张补图并通过最后定点根审。

AI02登记partial。同一定义两个文字发布版、固定输入、隔离产物、持久盲评/揭盲、五种人工判断与明确转存已实测。4组真实PG合同、完整harness PG、8个恢复单测、4组隔离Temporal链、2组离线/撤权和最终桌面390定点分别留证。实际模型请求仅loopback HTTP mock，不宣称供应商质量/真实货币费用/严格双盲。跨模型、多因素、媒体、独立输入集与量表资源、完整报告仍未完成；生产8089另待部署验证。详见[评审](prompt-experiment-review.md)、[隔离实机](../evidence/prompt-experiments-live/README.md)、[最终补拍](../evidence/prompt-experiments-review/README.md)。

## 素材整理与目录导入036（2026-09-21）

保留124条，新增AssetOrganization六条，现130条/50类别。12张imagegen原图逐份SHA匹配、11份已存提示词，首桌面稿原prompt缺失明确记null；最终六张先自审/根审，五张另有Canvas独审。真实资料预览/字段撤销/原回执、目录100文件和手机完整双决定分别配图，不用设计图替代页面。

PF18.1保持partial。资料/集合真实PG12项、导入真实PG8项、native六原件主链及100文件5组/手机补充2组分开登记。原件及作品结构保持、字段/成员ABA、整批冲突、跨方案刷新、未知回执/撤权有限证据有效；100文件的一次hash错误显式恢复如实保留。旧黄底白字失效徽章不算通过，新的7.4997对比及桌面/390中文未知回执均已根亲审。

导入新版8089另有[四文件四组定点PASS](../evidence/import-batch-layout-production-2026-09-21T06-06-31-740Z/README.md)，画廊两条导入主图取自此生产目录；native100文件长链继续标明原环境。生产重载先关闭默认检查器再打开更多，前三轮脚本入口/就绪失败保留且项目归档；无force/付费模型或产品源码变更。basename直接API边界已验，不冒充Windows文件picker。完整收件箱、动态素材规则、OCR/代理/波形/跨项目替换影响及完整设备/无障碍继续待完成，不增加verified。参见[实施边界](../../studio/asset-organization-implementation.md)和[设计来源](asset-organization-generation-record.json)。

## AI02 8089无模型调用生产复验（2026-09-21）

035/036发布后两组生产复验通过，根代理已亲看桌面设置/撤权恢复、390离线/撤权恢复四图。普通Run与实验accept均在测试层阻断，0模型调用；真实编译原回执可在viewer权限GET恢复，新编译服务端403。两个专属fixture归档、临时成员禁用。5条PromptExperiments保留，设置主图更新生产，异常补图改生产；盲评/转存/实际Temporal链仍准确链接隔离loopback mock，不能混作生产供应商质量。AI02继续partial，不增加verified。
