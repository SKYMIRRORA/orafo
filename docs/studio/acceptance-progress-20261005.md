# 2026-10-05 完整规格进度补记

完整产品仍在开发。主文档第 13.4 节全部 19 条方法、阶段 7/8 和三份深设计细则继续属于交付范围。本页补充当前证据；旧发布矩阵及其原始校验记录保留，不将方法入口或局部测试写成完整验收。

## 10月11日续作 · 恢复实际应用与图文联合版本

分镜网格已在原方法入口的独立完整应用完成保存规划、像素边界修改、七格原提取、单格失败重试、逐候选检查、原任务验收、单画格采用和本机新集合恢复。实际六个成功任务及全部原候选、素材逐项保持，只有失败格新增一次切片。采用后仅对应画格和候选各增加一次修订；同项目源ZIP连续两次原Import保持八份素材字节和明确映射。新草稿单次保存恰好创建一个集合、四个画格、五个画布位置，刷新不重复。桌面和390px实查发现并修复自己的成功保存被误当作外部改版的问题；又发现规划改版后原切片验收被服务器正确拒绝，但前端没有显示拒绝原因，正在补齐。以上均为明确合成项目的技术交互验证，尚未替代分镜完整创作、模型候选或最终视频验收。

商品目录原入口已实际读到20款、17份成图、3款缺料和0份已接受，能够恢复固定作者稿、原CSV与逐款商品/原图关联。丢失SKU字段对应会阻止继续，不可见商品特征不能判为通过，切换款式不继承另一款勾选；原画板可准确打开为独立可编辑图层。桌面和390px实查促成三处修复：恢复作者稿时为当前款显示独立空检查，缺料款留在目录呈现具体原因，图片大图改为完整弹层并能通过Escape返回。修正版69项前端检查、类型和构建通过，最后文案与新设备恢复路径继续实查；未把合成几何图作为真实商品视觉质量验收。

字体独立修复已经实际验证：旧V6计划在新默认配置下完整MP4字节重放一致；新600字重与独立固定400字体注册参考逐像素相同，400与600有5555个像素不同，600和900实际使用相同合成粗体。新渲染器与旧渲染器并存，旧字体文件和旧渲染模块不变。完整联合回归进行中，真实成片仍等待升级后的再渲染与目视核对。

- [分镜完整应用Root实查与待修项](../evidence/storyboard-grid-method-20261009-v1/root-project-browser-20261011-v1/root-review-v1.json)
- [分镜单格重试不变量](../evidence/storyboard-grid-method-20261009-v1/browser-retry-invariants-v1.json)
- [分镜新集合恰好一次创建](../evidence/storyboard-grid-method-20261009-v1/browser-new-grid-invariants-v1.json)
- [商品目录完整应用实查](../evidence/product-catalog-20261008-v1/root-project-browser-20261011-v1/root-review-v1.json)
- [固定字体实际像素与旧计划重放](../evidence/graphic-font-weight-20261011-v1/backend-v1/result.json)

实际作品导出暴露了字幕样式校验缺陷：相同样式分别来自 JSON 对象和 Go 结构体时，字段序列不同导致摘要比较误拒绝。已改成严格解析后的字段值比较，保留未知字段、缺字段与不同样式的拒绝，不修改历史计划摘要。第四轮34项顶层、91个通过事件、零失败/跳过，包含保存的「清晨开店」原始快照回归及V5/V6真实字幕路径。前端修正画板无障碍标题中的 undefined，第四轮292项、类型和生产构建通过；第三轮一次非零退出保留为失败观察，不计作通过。修复版1918/2841文件已冻结，私有应用已升级v31，226张业务表和7份等待制作保持。

真实《清晨开店》已输出10.24秒、1280×720、25fps的256帧MP4，完整解码通过；983040个交错音频采样与原声音及保存音量的相关系数0.999979。第一次音频检查脚本错误使用FFmpeg默认单声道转立体声系数，修正为作品已保存的双通道单位增益矩阵后按原阈值通过，产品音频未修改。原ZIP导入后7份素材逐字节保持，Root在实际页面把副标题改为“把清晨的第一份热气，送给每一位早来的客人。”并验证唯一原命令回执、其余时间线和素材保持。

实际画面比较又发现静态字体字重不一致：编辑器注册固定400字体后合成600粗体，而旧服务渲染器误注册为100–900可变范围；两份字体实际均无可变轴。正在增加保留旧执行能力的独立字体渲染修复，尚未同步v25规范源码，也未将此作品记为包装最终视觉验收。回开后改字重渲染和第二次回开在修复后继续。

- [字幕修复及实际保存样例回归](../evidence/graphic-release-union-20261011-v1/backend-v4/result.json)
- [修复后前端第四轮](../evidence/graphic-release-union-20261011-v1/frontend-final-v4/result.json)
- [MV关联和范围控件桌面/手机实查](../evidence/music-mv-method-20261009-v1/root-arrangement-review-20261011-v1/root-review-v1.json)
- [v31私有升级与原数据保持](../evidence/graphic-release-union-20261011-v1/private-upgrade-v31/result.json)
- [实际成片与原声音数值核验](../evidence/graphic-release-union-20261011-v1/real-project-v1/render-v2/native-inspection-v2/result.json)
- [实际源工程回开与页面再编辑](../evidence/graphic-release-union-20261011-v1/real-reopen-v1/graphic-persisted.json)
- [编辑器与成片字重差异](../evidence/graphic-release-union-20261011-v1/root-release-v2/graphic-font-weight-review-v1.json)

图文联合回归第三轮通过30项顶层检查、77个通过事件，覆盖原PG命令、HTTP、Temporal、Canvas、完整媒体、固定交付与Import再编辑。实际HTTP数据校验170正例、7反例通过；修正Snapshot中四组可省略空集合的OpenAPI约束。前端23套292项检查、TypeScript、生产构建与预缓存全部通过。第一次前端类型检查的3处可选轨道读取错误已修复，原失败记录保留。联合前后端已分别冻结1916和2841个源码文件。私有8811已升级至v30，225张原业务表记录与摘要保持，7份等待制作和18个轮询器核对通过；5283已提供对应前端。Root已从实际项目完成草稿恢复、首次包装保存、刷新和节目预览，最终导出实查发现下述字幕样式校验缺陷，因此尚未作为v25同步规范源码。

本轮另补首次使用缺口：只有声音轨道的项目通过原graphic.clip.apply命令明确创建第一条画面轨道，完整请求先保存，轨道、图文片段和设计同事务提交；并发版本冲突、轨道锁、重复提交、响应恢复、失败回滚与撤销均保留原媒体。真实「清晨开店」源工程已通过原Import建立独立实查副本，6份素材的实际字节摘要全部一致；仍使用此前确认的声音，不生成新的听感批准。

MV新增段落类型、内部精确分段和相邻合并控件经Root桌面及390px实查，拆分/合并保持歌词内容和时点，所有所测button/input/select高度至少44px，无横向溢出。分段等于端点时，错误现已就近显示并禁提交；改为内部时点立即恢复。此处仍是明确标注的合成布局检查，不代替真实MV保存和剪辑验收。运动曲线与多类锚点的下一轮包装控件已使用内置image_gen生成并经Root实际审图，尚未作为已实现功能。

- [图文联合后端第三轮](../evidence/graphic-release-union-20261011-v1/backend-v3/result.json)
- [图文实际数据合同校验](../evidence/graphic-release-union-20261011-v1/contracts-integrated-v1/actual-wire-validation.json)
- [图文前端最终回归](../evidence/graphic-release-union-20261011-v1/frontend-final-v2/result.json)
- [图文联合冻结源码](../evidence/graphic-release-union-20261011-v1/frozen-source-delivery-v1.json)
- [MV结构控件实查及边界修正](../evidence/music-mv-method-20261009-v1/root-structure-review-20261011-v1/boundary-followup.json)
- [包装运动与锚点设计审阅](../evidence/graphic-motion-anchors-20261011-v1/design/root-review-v1.json)

本次检查发现原私有运行容器已不存在，保留的 v29 协调快照与镜像仍可用。已在全新卷和网络恢复实际应用，入口为 `http://localhost:5283/`，服务接口仍为本机 8811。226 张表共 7206 行、6 个序列、186 个媒体卷文件和原 7 个等待工作流的 37669 条历史事件核验一致；worker 启动后原业务记录保持。73 个媒体文件全部完成完整内容核验，其中 70 个严格解码通过，3 个原流式 WAV 按完整 PCM 字节核验。15 个无关服务及 202 份正式控制文件保持。Root 已实际打开工作台，确认旧项目和素材可见。

图文剪辑候选已完成 14 项实际 PG/HTTP/Temporal/固定包及原 Import 再编辑检查、3 项 Canvas 与视频完整帧/PCM 检查、207 项前端检查。Root 实查桌面与手机后修复空标题提示、弹窗透底和手机状态标记裁切。已建立基于当前长视频历史版本的独立联合工作副本，接入图文变化和此前封存的 4 份旁白重生成测试；尚未升级实际服务或同步规范源码。正在执行联合合同生成、回归与构建，不能将独立候选视为已上线功能。

音乐 MV 的 5 张生图均已由 Root 审阅。音乐基准编辑加入段落、自由节拍及独立歌词时点，未填完的时间可保留为草稿；预览期间继续编辑会丢弃旧响应。24 项检查和桌面/390 像素手机实查通过。当前布局页使用明确标注的合成音乐结构，没有实际音频、真实影响预览或项目保存；原 Sequence 命令、实际源音频核验与回执正在接入。SKU 批量出图、分镜网格的实际 Production/完整包往返也继续开发，未计入完整方法验收。

- [实际 v29 恢复记录](../evidence/private-recovery-20261011-v1/result.json)
- [恢复后的工作台截图](../evidence/private-recovery-20261011-v1/browser/home.png)
- [图文剪辑独立候选及验证记录](../evidence/graphic-clip-design-20261008-v1/candidate-v1/manifest.json)
- [图文联合源码准备记录](../evidence/graphic-release-union-20261011-v1/prepared-union-v1.json)
- [音乐 MV 生图审阅](../evidence/music-mv-method-20261009-v1/root-design-review-v1.json)
- [音乐基准编辑 24 项检查](../evidence/music-mv-method-20261009-v1/frontend-v3/result.json)

## 10月9日上午续作 · 当前版本恢复演练与分镜切分

私有v29完成一次协调快照及空环境恢复：暂停API、让worker停在安全边界、确认所有进行中请求与未投递outbox为零，再停止Temporal；共同保存业务库、完整媒体卷和Temporal SQLite。原服务已恢复，225张业务表及迁移表共7206行、6个序列、20个项目、2个会话、151个素材的记录与权限数据保持。202份正式控制文件没有改变。

恢复使用新的内部网络、全新数据库与媒体/Temporal卷，不开放端口、不启动API或worker、不携带供应商凭据派发请求。226张表逐行SHA-256、序列、数据库角色/对象权限、项目和时间线引用全部匹配；186个卷文件的字节、大小、所有者和权限一致。恢复后的Temporal为SERVING，原7个等待工作流及37669条原历史事件验证通过。核验后只停止这两项演练服务释放资源，容器与卷保留，原8811服务继续运行。

73个唯一媒体文件中70个通过FFmpeg严格完整解码。另3个原有WAV使用流式RIFF/data长度标记，严格模式拒绝这些原文件头；原件未改写，常规解码后的每一个PCM字节均与独立解析的完整原采样一致。这是源格式例外，未描述成“全部严格解码通过”。三份私有配置已单独加密、解密并核对字节；密钥与bundle分开暂存在本机，异地保管、正式流量切换和未知供应商对账不属于本次已完成项。第一次未压缩SQLite传输超时、隔离网络/目录和Temporal启动参数的演练失败记录均保留，成功结果引用同一份通过的协调快照。

旁白单句重生成的封件已由Root核对1867份测试源码，原1863份父本逐字节不变，仅新增4份验证代码。合成供应商的实际HTTP/Temporal/媒体/完整包/原Import再编辑链通过；另一次真实配音和一次真实识别返回2560ms新候选，识别文本与提交文稿一致。新候选未采用、未获人工试听认可、未生成真实交付包，原三句配音和字幕/混音认可保持。4份测试待随下一次联合源码合并，本次没有重发真实模型请求。

分镜网格6张桌面/手机/控件生图已由Root逐张审阅，切分使用统一原像素几何，保留、留空、排除、阅读顺序与镜头身份各自独立；生成图示例不进入项目。独立几何与真实PNG切片7项顶层检查通过：不等宽3×3保留7格，逐像素匹配；仅改一格后其余6份PNG字节不变。方法的完整Production/采用/源工程回开仍在实现。图文剪辑已通过13项原PG检查，实际视频检查发现固定包未识别画板片段的缺口，正在修复并重跑；SKU原样稿渲染尚未通过，未将20行静态预览当作已完成批量制作。

- [v29协调备份及原服务恢复](../evidence/private-recovery-20261009-v1/backup-result-v2.json)
- [新环境恢复与原等待历史核验](../evidence/private-recovery-20261009-v1/restore-completed-v6.json)
- [完整媒体解码及3份流式WAV例外](../evidence/private-recovery-20261009-v1/full-media-audit-v4.json)
- [演练资源停止并保留](../evidence/private-recovery-20261009-v1/restored-services-retained-offline-v1.json)
- [旁白重生成Root封件核验](../evidence/narration-regeneration-20261008-v1/root-review-v1.json)
- [分镜网格6张设计图Root审阅](../evidence/storyboard-grid-method-20261009-v1/root-design-review-v1.json)
- [分镜切分真实像素检查](../evidence/storyboard-grid-method-20261009-v1/geometry-linux-v1/result.json)

## 10月8日傍晚续作 · 长视频历史上线与下一批制作能力

长视频服务器历史已接入实际方法入口，并作为v24同步规范源码。39份文件变更（25替换、14新增），4662份联合文件逐项核验通过，202份正式控制文件保持既定有效摘要。历史区分服务端保存与本机记录；原作者通过原接口恢复完整请求，其他授权成员只读摘要。打开旧稿前保留当前输入；未知提交继续保留原身份并提供查询入口；归档项目不可继续制作。

联合版本通过43项后端历史、权限和领域契约检查，74项前端检查、类型检查、生产构建与离线文件清单。实际历史/六版制作HTTP数据159项正例、6项反例通过；原有1115个数据结构和所有原接口操作逐项保持兼容。六版实际Temporal/媒体/源工程回开的证据来自前一轮精确封存的同源生产实现，本轮没有冒称重新执行整条媒体流程。

私有8811后端已升级至v29，71份迁移文件不变。225张业务表的记录数量与逐行摘要完全一致，原7份等待输入制作和7个工作流保留，16个worker轮询器就绪。升级前创建并检查数据库备份，原API/worker容器停止保留。正式8089环境没有变化。

新静态前端在 [5283本地预览](http://localhost:5283/) 提供。61份静态文件通过实际HTTP字节核对，许可附件继续对应实际81个前端依赖。Root通过原“查看原制作”入口实查桌面与390像素手机；两次真实历史GET均返回200，当前项目确实没有长视频历史。切换本机记录、返回当前稿、重新打开和关闭均正常，7个可见控件至少44像素，未横向溢出，关闭后滚动锁清除。此次空列表实查不能替代已有真实长视频作品的恢复与创意验收；非空、未知、他人摘要及归档恢复另有实际后端检查与已审组件记录。

旁白单句重生成在独立环境完成原HTTP→实际Temporal→合成供应商→交付包→原Import→改字幕再导出→第二次Import的端到端检查（1条完整用例及2个子场景通过）。中句1200ms变为2100ms，后续字幕顺延900ms，其余两句PCM和转录不变；相同输入再次明确重做会产生新候选且不自动采用。真实供应商候选另行验证，原用户对三句声音、字幕时点及最终混音的认可不套用到新音频。

图文剪辑的独立原命令/PG检查10项、实际Canvas/MP4检查2项已通过，透明像素、17ms非整帧入点、完整预览/导出RGB与PCM一致性有实际文件证据。HTTP→Temporal→固定交付包→原Import尚在接线，未同步或宣称功能完成。商品目录的6张页面与控件生图已由Root实际审阅，正在实现20款资料映射、代表样稿、仅阻塞缺料行、逐款核对与可追溯交付；设计稿中的照片、主张及计数不进入真实项目。

- [联合43项后端检查](../evidence/production-completion-union-20261008-v1/backend-integrated-v1/result.json)
- [联合74项前端及构建](../evidence/production-completion-union-20261008-v1/frontend-final-v1/result.json)
- [159项实际HTTP数据与6项反例](../evidence/production-completion-union-20261008-v1/contracts-integrated-v1/actual-wire-validation.json)
- [v29私有升级与原数据保留](../evidence/production-completion-union-20261008-v1/private-runtime-upgrade-v29/result.json)
- [v24规范源码同步](../evidence/production-completion-union-20261008-v1/canonical-source-promotion-v24.json)
- [新页面桌面与手机实际审阅](../evidence/production-completion-union-20261008-v1/root-release-v1/root-browser-review.json)
- [单句重生成与源包回开证据](../evidence/narration-regeneration-20261008-v1/synthetic-summary-v2.json)
- [商品目录6张设计图审阅](../evidence/product-catalog-20261008-v1/root-design-review-v1.json)

## 10月8日下午续作 · 长视频完整包与三方法联合

长视频 v16 在实际 PostgreSQL、Temporal、Canvas 和 FFmpeg 上完成三条短片各横竖两版的导出、原文件核对、固定交付和完整包下载。六份源工程分别通过原 Import 回开，修改字幕、原画板封面和片段音量后再次导出、再次回开；原始音频逐采样一致，半音量允许一位采样舍入差，再次回开的音频一致。14项定向检查通过，无跳过。该证据使用受控输入与供应商替身，不等同于六版真实创意质量或新的人工试听认可。

实际链路发现并修复三个问题：封包前租约试算误检查尚未生成的文件；历史交付包的素材库描述被误当作当前制作依赖；成片导出自动登记的输出卡片被误当作源工程改稿。第三项仅排除由原导出回执证明、且未改动或采用的输出对象；字幕、音量、其他对象以及对输出的新引用仍参与改稿检测。

系列改编补充字幕通过12项真实后端检查和177项前端检查。原规格未要求字幕时可以显式添加，暂时关闭不会丢失本机未完成输入；固定规格要求的字幕不能关闭或改成另一语言。访谈的已保存制作、原审核和交付历史已增加授权查询、设备间读取以及保留当前草稿后切换。明确失效的交付提交保留拒绝记录，响应未知时继续查询原身份。

三组已完成联合验证并作为v22同步规范源码。最终受影响前端699项、后端260项、实际HTTP数据的556项正例与14项反例均通过；类型检查、构建和离线文件清单通过。源码变更248份，4648份联合文件逐项核验。所有202份正式控制文件按既定有效基线核对，包括此前明确记录的3份需求跟踪文档更新。

隔离8811后端已升级到v28。迁移记录67→71，206张原业务表逐行摘要与数量一致，19张新表为空；原7份等待输入的制作、7个运行中的工作流和PG/Temporal实例保留。16个worker轮询器就绪。首次预查发现打开的页面仍在更新在线协作心跳，升级脚本在停止服务前拒绝执行；退出该已保存页面后重新取得稳定指纹，未放宽校验。旧API和worker容器停止并保留，旧8089服务未变。

随后v23只同步3份前端文件：固定有完整许可溯源的滚动锁依赖版本，并修正访谈手机按钮高度。170项弹窗/抽屉回归、5项实际运行边界、类型检查和最终构建通过。Root在桌面及390像素手机实际检查三层弹窗/抽屉开闭与滚动恢复；新5282页面10个访谈按钮实测均为44像素，页面无横向溢出。访谈历史入口读取真实服务器的当前项目空列表，本次页面检查不代表已有访谈作品全流程完成。

前端实际产物中的81个第三方依赖、构建虚拟运行代码和字体许可已附入398929字节下载包，并以旁侧绑定文件对应最终源码、静态文件和模块清单；下载字节摘要核验通过。离线许可下载、后端完整源码与许可分发仍待完成。长视频服务器历史恢复、动态图形片段、单句声音第二代重做及其余规格继续开发，完整产品尚未验收完成。

- [长视频六版完整包和源工程再编辑](../evidence/long-video-recut-20261008-v1/linux-v16/result.json)
- [三方法联合变更记录](../evidence/production-methods-union-20261008-v1/series-optional-and-long-video-merge-v1.json)
- [联合649项前端检查](../evidence/production-methods-union-20261008-v1/frontend-integrated-v1/tests.json)
- [系列补充字幕封存清单](../evidence/series-adaptation-real-20261008-v1/optional-delivery-manifest-v1.json)
- [私有运行环境只读升级预查](../evidence/production-methods-union-20261008-v1/private-upgrade-readonly-v1/result.json)
- [最终699项前端检查](../evidence/production-methods-union-20261008-v1/frontend-final-v1/result.json)
- [联合后端260项检查](../evidence/production-methods-union-20261008-v1/backend-integrated-v1/result.json)
- [最终接口契约与实际数据验证](../evidence/production-methods-union-20261008-v1/contracts-integrated-v1/result.json)
- [v28运行升级与数据保留](../evidence/production-methods-union-20261008-v1/private-runtime-upgrade-v28/result.json)
- [v22源码同步](../evidence/production-methods-union-20261008-v1/canonical-source-promotion-v22.json)
- [v23三文件源码同步](../evidence/scroll237-license-repair-20261008-v1/canonical-source-promotion-v23.json)
- [新前端桌面与手机实查](../evidence/scroll237-license-repair-20261008-v1/root-release-v1/root-browser-review.json)
- [最终前端及许可附件绑定](../evidence/scroll237-license-repair-20261008-v1/root-release-v1/result.json)

## 10月8日下午续作 · 漫画图层调整与源工程再编辑

v21已同步规范源码，7份文件变更（3替换、4新增），4458份联合文件逐项校验通过。漫画图片层增加位置、尺寸和旋转输入，默认不移动气泡尾线；作者明确勾选后，按原图像素与图片/气泡几何换算尾线端点。只调整端点，曲线控制点、文字、人物版本和图片来源保持。换图后旧绑定不会自动改绑。此功能移动整张图片，不分割扁平图片中的人物。

先完成生图和Root自审，再实现并核对236项漫画测试、类型检查、构建及离线文件清单。真实页面完成24/18/500/500/3°调整、未勾与勾选差异、不完整数字拦截、刷新恢复和单图层重置。390像素手机无横向溢出，所有编辑控件至少44像素。

实际保存后，其余16个对象、素材、Take和时间线保持。真实整页合成与17,099,839字节完整包通过文件摘要、CRC及原图字节核验；Root审看尾线仍指向小猫嘴边。源工程经原Import建立独立副本，再通过页面将图片X从24改为28并显式跟随，端点X相应增加4，其余几何与来源保持。再次保存、合成、导出17,107,632字节完整包，17个对象和6张原图核验通过，Root再次审看实际成图。

v21同时明确记录3份需求跟踪文档的更新基线，199份其他正式控制文件保持；全部202份控制文件按这次明确记录的有效摘要核验。没有升级正式运行环境或数据库。人物生成换图后的真实失效链、完整AI漫画和动画仍未完成。访谈与长视频正合入独立联合工作副本，尚未作为通过版本同步。

- [图层调整及源包再编辑验收](../evidence/comic-image-transform-20261008-v1/root-roundtrip-acceptance.json)
- [回开再编辑后的完整包](../evidence/comic-image-transform-20261008-v1/roundtrip-v1/comic-page.orafo-package.zip)
- [236项专项及构建结果](../evidence/comic-image-transform-20261008-v1/frontend-v1/result.json)
- [v21源码同步记录](../evidence/comic-image-transform-20261008-v1/canonical-source-promotion-v21.json)
- [需求跟踪文档基线变更](../evidence/comic-image-transform-20261008-v1/requirements-tracking-update-v1.json)

## 10月8日下午续作 · 尾线、人物绑定与草稿恢复

尾线与系列草稿恢复已作为v20同步规范源码：13份文件变更（8替换、5新增），先备份，再逐项核验4454份联合文件。202项正式发布控制文件保持；本次没有运行环境或数据库升级。见[源码同步记录](../evidence/comic-balloon-tail-20261008-v1/canonical-source-promotion-v20.json)。

气泡尾线先完成两版生图与Root自审，再加入直线、单控制点曲线、双控制点曲线、明确人物/原图片选择和原图坐标对齐。编辑预览补画与原合成一致的单线尾线；坐标相对于气泡，人物位置相对于原图。换图与人物版本变化不会悄悄迁移旧绑定。原气泡、共享锚点、文字关联和未编辑图层保持；不完整数字可保留在草稿，但不能保存到项目。首轮实际操作发现未填完绑定时底图消失、换算坐标过长，两处已经修正。自动对齐的新坐标保留3位小数，原存坐标不自动改写。

实际8811独立漫画副本通过原页面创建人物、编辑对话、选择原图位置722/620、校准尾线、完整变更预览及原命令保存。只改变1个画格，其余16个对象、6份素材、Take和画布位置一致。实际700×760整页与透明文字/气泡层均带正确尾线，Root审看文字可读、尾线指向小猫嘴边且未遮挡眼睛。17,227,698字节完整包全部文件摘要和CRC通过，无字底板与前版逐字节一致。

该源包经原Import建立独立项目，人物、Asset、Take引用正确重映射，人物锚点版本对应新项目真实人物版本；原尾线与原图像素坐标完整保留。再次通过实际页面只把曲线控制点160/240改为145/225，保存后其余16个对象、所有其他图层和原人物锚点保持。重新合成并下载17,234,953字节完整包，画面变化范围仅194,201—397,378的尾线区域；无字底板、六张原图字节不变，嵌套源工程全部17个对象与保存快照一致。核对均由Root进行，不冒充新的用户审稿。

系列改编增加“保留的未提交草稿”入口，恢复前完整保留当前输入，处理跨窗口变化、未知提交和本机存储失败。原历史打开期间停止当前制作轮询，避免历史与当前稿互相覆盖。实际React/浏览器存储的受控传输验收通过两次编辑/切换/恢复及刷新，仅38次GET，0次业务POST；这部分不等同于真实五版制作完成。尾线226项专项与系列/方法邻接联合394项、类型检查、构建、离线文件清单通过；390像素手机无横向溢出，尾线所有控件至少44像素。

实际五版制作已在独立项目继续。源片已有中文烙字幕，英文版必须明确保留原画内文字并单独核对新增语言，不能声明原片无字；双语范围合同与控件正在补齐。访谈、长视频继续补全真实Temporal工作流、固定包和实际入口，不把单独Activities测试当作整条制作完成。完整AI漫画生成、人物图层移动联动、格转动画及其余规格继续在范围内。

- [尾线实际保存、合成、源包导入改稿再导出](../evidence/comic-balloon-tail-20261008-v1/root-roundtrip-acceptance.json)
- [实际尾线成图](../evidence/comic-balloon-tail-20261008-v1/roundtrip-v1/composite.png)
- [回开改稿后的完整可编辑包](../evidence/comic-balloon-tail-20261008-v1/roundtrip-v1/comic-page.orafo-package.zip)
- [联合394项前端与构建检查](../evidence/comic-balloon-tail-20261008-v1/frontend-union-v1/result.json)
- [系列本机草稿恢复浏览器证据](../evidence/series-adaptation-real-20261008-v1/browser-v4/result.json)

## 10月8日午间续作 · 历史、转录复用与联合版本

### 六格结构的真实提案、改稿与源包回开

漫画结构方法 `orafo.comic-structure@0.1.0` 已在实际页面完成安装启用、原文选择、明确单次文字预算、真实 MiniMax-M3 提案、作者改稿、独立核对及原 `comic.document.apply` 采用。实际只有1次文字请求，供应商报告1177输入/1237输出tokens，0次媒体请求。Root逐格修正了水流方向、落叶挡船的因果、额外音效和结尾；核对第1版后再改一句，页面与服务端均要求重新核对第2版，原模型提案保持不变。

采用只新增1个作品、1页、6个画格及8个画布位置，原始故事与原有对象保持；刷新后回开第6格，独立文字层与视觉动作均正确。真实浏览器下载205,987字节源ZIP，经原导入接口建立独立副本，9个对象和页序/画格引用正确重映射。再通过页面只给第6格旁白增加“道别”，独立检查其余8个对象和全部使用位置不变，透明背景保留；重新导出459,687字节源ZIP，6文件CRC与完整编辑结构通过。此项核对由Root在用户授权开发范围内完成，不冒充新的用户确认。

回开暴露透明画格黑字透出深色工作台的问题，已单独修正为白纸底编辑预览，实际文档仍为透明。211项漫画专项、类型检查、构建与离线清单通过，桌面及390像素手机实际审看通过，手机无横向溢出。修复已作为独立v19变更同步规范源码；4449份联合文件摘要通过，另外4448份保持，202项正式发布控制文件未动。六幅图生成、定向重做、角色连续性及漫画完整交付仍待继续，不能把文字结构采用写成完整漫画完成。

- [真实模型、原命令、源包导入改稿再导出证据](../evidence/comic-structure-real-20261008-v1/real-roundtrip-proof.json)
- [导入后修改的可编辑源包](../evidence/comic-structure-real-20261008-v1/comic-structure-edited-source-r2.zip)
- [透明预览修复的211项专项与构建结果](../evidence/comic-structure-real-20261008-v1/preview-fix-v1/result.json)

旁白历史已在实际5265页面连接升级后的8811服务验收。服务器列出3份原制作，已完成与已到期制作分别展示原混音、原文和字幕；实际浏览器下载7,160,584字节的固定包，与先前发布包SHA256完全一致，12个文件CRC通过。进入两份历史后返回，未提交的转录复用草稿完整保留；此次历史查看没有业务写请求。已结束制作只读，活动制作的继续操作仍由集成和组件测试覆盖，本次不将只读场景算为活动制作接续验收。

新增“使用已有转录”控件，依次完成生图、自审、实现和实际页面检查。明确固定原声及校正稿第6版后，三句原文与用户已认可时点均正确显示；0次TTS、0次ASR额度通过原计划预览。换成不匹配Take或超出原转录范围时阻止提交，不自动重新识别。刷新保留草稿。首轮发现继承样式把圆点放到文字上方，保留失败截图后修正；390像素手机无横向溢出，选项和下拉框均至少44像素。最终2708文件冻结候选通过4402项完整前端、37项编辑核心、219项旁白专项、类型检查、构建与离线清单。

联合后端1743文件已升级到隔离8811的v27，原195张业务表逐行摘要/数量一致，11张新增表为空，16个新worker轮询器就绪，原PG/Temporal未重启，正式202文件及9个服务未改。迁移记录实际64→67，最高编号070→072；新增仅069系列、071漫画和072系列拼接。原封件把“最高编号72”误记为文件数，并多计新增表，已单列更正报告；64份旧SQL逐字节未变。原错误元数据、第一次镜像打包失败和更正证据均保留。最终联合后端又补过74项此前未覆盖的新增/修改测试及16项必要邻接测试，90个顶层检查、154个通过事件，0失败0跳过，使用真实PG/Temporal及实际媒体。规范源码v18同步627新增、65替换共692文件，先备份再逐项核验4449份文件；无源码删除、无服务或数据库操作。上述是有界补测，不宣称完整后端重测或完整产品已验收。

- [实际历史下载与草稿保留](../evidence/narration-history-20261008-v1/root-browser-review-v27.json)
- [转录复用实际桌面和手机审查](../evidence/narration-transcript-source-20261008-v1/root-browser-review-v4.json)
- [冻结2708文件完整前端检查](../evidence/narration-transcript-source-20261008-v1/full-v1/result.json)
- [联合版本迁移统计更正及精确差量](../evidence/series-adaptation-method-20261005-v1/methods-union-v3/migration-metadata-correction-v1.json)
- [Root独立核对真实数据库与迁移文件](../evidence/series-adaptation-method-20261005-v1/methods-union-v3/root-migration-correction-review-v1.json)
- [v27实际升级与原数据保护](../evidence/series-adaptation-method-20261005-v1/methods-union-v3/private-runtime-upgrade-v27/result.json)
- [最终联合后端90项补测](../evidence/series-adaptation-method-20261005-v1/methods-union-v3/supplement-v1/result.json)
- [规范源码v18同步](../evidence/series-adaptation-method-20261005-v1/methods-union-v3/canonical-source-promotion-v18.json)
- [透明画格预览v19同步](../evidence/comic-structure-real-20261008-v1/canonical-source-promotion-v19.json)

## 10月8日午间续作

旁白最终交付已完成一条真实闭环。用户已确认三句声音、三段字幕时点和最终混音；原已到期计划保留，新计划固定同一原声 Take 和人工校正转录第6版，预算为0次TTS、0次ASR和1次本地混音。原API、Production/worker实际生成的10.24秒WAV与用户认可文件逐字节完全一致（SHA256 32d5eef0…2d4ee），全部983040个24bit声道采样一致。因此沿用已有用户确认，没有让助手冒充实际听音。通过原采用/打包步骤保存7,160,584字节、12文件的音频字幕包，原父制作以 succeeded 结束。实际下载逐一核验包内所有文件字节摘要，含完整 source.orafo.zip。

从包内实际源工程通过原导入API创建独立副本，30个身份重映射、5份原WAV字节与3段字幕内容/时点均保持，原批准不作为副本的新批准。随后在真实浏览器时间线将音量1改为0.8，并由音频成品页面发起实际导出。全部983040个声道采样与预期0.8增益的最大差为1个24bit最低有效位，时长保持10.24秒，三段字幕及原工程/原方法包不变。再次下载的7,506,903字节源工程ZIP通过CRC、6素材摘要与保存音量验证。此副本是技术复用验证，没有新增用户听感批准。旁白的“改一句只更新该句及关联对齐”真实模型返工场景仍待完成，不以音量修改替代。

旁白制作历史新候选已先生成设计并由Root审图，新增服务器分页历史、原回执读取、显式继续制作和本机未提交稿找回。3项真实PostgreSQL测试与445项相关前端测试、类型检查、构建和离线清单通过；服务器不允许通过历史入口继续已到期或无权限的制作。候选2703文件已交联合版本整合，尚未将候选测试写成正式运行页面验收。

- [实际旁白完整结果包](../evidence/narration-real-20261005-v1/final-delivery-v1/清晨开店-音频字幕与可编辑工程.zip)
- [原用户确认与新文件逐字节复核](../evidence/narration-real-20261005-v1/final-delivery-v1/root-final-mix-review.json)
- [工程导入、真实页面改音量与全部采样复核](../evidence/narration-real-20261005-v1/final-delivery-v1/source-roundtrip-proof.json)
- [实际导出页面](../evidence/narration-real-20261005-v1/final-delivery-v1/reedited-audio-browser.png)
- [重新导出源工程CRC与素材检查](../evidence/narration-real-20261005-v1/final-delivery-v1/reexported-source-proof.json)
- [旁白历史候选445项检查](../evidence/narration-history-20261008-v1/frontend-v1/result.json)

## 10月8日续作

已继续原漫画源工程的重新导出核对。实际下载的第二份包为24,323,501字节，六张原图保持原字节，无字底板与首份完全一致；第六格文字改为“这一次，小船驶向了阳光。”，成图变化边界仅为该格文字区域（767,1245—973,1272）。独立CRC、清单摘要、源工程保存内容及图层重合检查通过。

随后通过真实产品给原作品增加一页，并复用第一格。明确选择修改全部使用位置后，保存同一Panel的文字；再选择仅此处副本时，只新增一个Panel并重绑定第二页。原命令回执和刷新后的服务快照分别核对，原页结构、另五格、六份原图均保持，原画格与副本显示不同文字。

气泡首次实际成图因文字贴近圆角被Root拒绝，文件与费用记录保留。通过真实历史入口撤回原气泡命令，核对原回执的undoneBy和新撤回回执，另外15个对象、全部画布位置、素材、Take及6份实际文件摘要一致。新气泡控件给文字框增加21像素留白，作者明确将文字框高度138改为50，保存后实际700×760成图通过审看；未添加尾线或说话人。再次通过真实“导入项目”入口恢复气泡源包为独立项目，修改一句为“另一页，小船向阳光出发。”，刷新保留，再次合成并下载17,205,669字节完整包。独立检查16对象引用重映射、6份原图字节、Take来源、原气泡关联、另外15对象不变和新源工程全部通过；成图变化仅在改字区域（285,121—452,152），底板与前份字节相同。完整AI漫画方法、气泡尾线和格转动画仍继续开发。

电脑重启后，已恢复原隔离验收的四个容器。最终核对195张业务表前后摘要一致、64项迁移、16个轮询器就绪，配置和runtime原件未改。首轮恢复辅助脚本的psql参数错误、过早打开实际页面触发协作心跳、Docker挂载枚举顺序差异均保留检查记录；通过正常退出编辑现场与修正辅助比较后核对，无业务SQL修复。正式环境202项保护文件和当前服务配置通过核对。

漫画预览初版通过完整4192项前端和37项编辑核心检查后，实际1280×720审看仍发现底栏遮住最后两格；失败记录保留。后续候选已根据实际头部、底栏和可用高度修正，桌面与390×844手机都显示完整图且无横向溢出。新增撤回预览先经图片生成与Root审查，再覆盖单格、完整页面、共享使用位置和作品页序；v5通过202项漫画/历史专项、类型检查、构建和离线清单，实际桌面和手机撤回前后图均可完整查看。真实单格撤回已通过，完整Book/Page撤回的浏览器矩阵仍待继续。最新2276文件候选及漫画结构方法2288文件候选尚未同步规范源码，正在准备与系列适配的联合版本。

系列适配新增五版技术完整链已在独立候选中通过，包含原中文配音与识别、通过原CreativeRun产生英文翻译并配音校正、保留原声横版视频、静态封面和图文板；实际28文件ZIP、5份源工程导入、3版RGB/PCM与2版PNG检查、4份原句WAV保留、原父制作Succeeded和禁用安装后读取原历史均通过。公开历史HTTP也已校验，最终11项检查0失败0跳过。供应商与人工声明来自明确的技术测试夹具，不能写成真实供应商或用户听感终验。

- [改稿后的完整漫画包](../evidence/comic-real-20261006-v1/reopened-package/comic-page.orafo-package.zip)
- [改稿、原图和变化范围独立检查](../evidence/comic-real-20261006-v1/reopened-package/root-package-verification.json)
- [共享修改与仅此处副本的实际保存检查](../evidence/comic-real-20261006-v1/shared-edit/root-shared-edit-verification.json)
- [真实原命令撤回与原件不变检查](../evidence/comic-undo-20261008-v1/browser-v5/root-undo-verification.json)
- [气泡源工程导入、改字、刷新与重新导出验收](../evidence/comic-real-20261006-v1/bubble-source-reopen/root-roundtrip-acceptance.json)
- [重新导出的气泡页完整包](../evidence/comic-real-20261006-v1/bubble-source-reopen/comic-page.orafo-package.zip)
- [撤回候选202项专项与精确源码验证](../evidence/comic-undo-20261008-v1/frozen-v5/result.json)
- [重启后恢复与195表一致性核对](../evidence/runtime-resume-20261008-v1/verify-v4/result.json)
- [漫画预览候选完整验证](../evidence/comic-saved-preview-20261006-v1/full-v2/result.json)
- [实际页面高度未通过的测量](../evidence/comic-saved-preview-20261006-v1/root-browser-v1/desktop-geometry.json)
- [精确Node与Go版本的官方许可补充及仍缺原文项](../evidence/dependency-license-supplement-20261008-v1/result.json)

## 已跑通的新增真实操作链

商品视觉 G04 已在独立验收工作室完成商品原件与身份核对、明确无包装状态、真实背景生成、三尺寸可编辑排版、逐项人工审图和固定结果包。三个 PNG 分别为 1080×1080、1080×1350、1920×1080。每份输出保留 11 项审核回答，不可见或不适用的项目有明确理由。

随后通过页面导入包中的 `source.orafo.zip` 为新项目，编辑文字、保存、刷新核对，再恢复原文并重新生成 PNG。修复了导入画板只有素材 ID 时图片无法加载和保存、固定字体没有正确加载的问题。重新出图与原图视觉一致，平均单通道像素差小于 1/255；浏览器与服务端渲染文件不声称逐字节相同。

- [三尺寸 PNG 与源工程交付 ZIP](../evidence/product-visual-real-20261005-v1/third-output-package-registered/MOSS-three-sizes-1.0.0.zip)
- [已登记输出及真实素材摘要](../evidence/product-visual-real-20261005-v1/third-output-package-registered/result.json)
- [源工程导入、编辑、刷新与重新出图验收](../evidence/product-source-reopen-20261005-v1/source-package-acceptance-v1.json)
- [前端完整回归：3441 通过、0 失败、0 待执行](../evidence/creative-methods-union-20261005-v1/frontend-private-build-v47/result.json)
- [最新同源代码同步记录](../evidence/creative-methods-union-20261006-v1/canonical-source-promotion-v9.json)

以上只覆盖明确记录的 G04 操作链。主文档 P03 中四候选比较及定向局部修改等其他场景仍须分别对应验收，不能用三尺寸交付替代。

## P03 局部编辑的真实检查

已用原 MOSS 方形商品图实际调用专用 Seedream 编辑三次。供应商不原生接收蒙版，返回图经本地按原蒙版合成；前两份输出分别有1,126,020和1,118,190个受保护像素，使用独立解码逐像素比较，变化均为0。两份图仍未采用：首份苔藓被硬边截断，第二份物体完整但阴影接缝仍可见。技术保护通过不代表创意质量通过。

实际返回还暴露前端仅接受16位保护报告的问题；后端正确返回8位PNG报告。已修为接受经过原件、尺寸、输出摘要和保护验证的8/16位报告，49项相关检查及生产构建通过。该修复与参考采用时忙碌误报“版本变化”的修复均已同步规范源码（v10、v11）。

软边控制先经图片生成和Root评审，再实现“只向涂色区域内部过渡、只影响新笔迹”，57项专项通过。第三次真实蒙版含13,480个过渡像素；独立检查1,121,011个受保护像素全部未变。原尺寸审图确认苔藓及阴影自然、无硬切边，通过页面采用并读取原命令回执，刷新后保留采用结果。供应商未精确遵循请求中的苔藓坐标框，实际成图仍位于涂色范围内的左下空白桌面；不声称坐标指令精确执行。

手机稿另经生成与评审，实际390×844页面无横向溢出，操作按钮至少44像素高；画布从首屏下方移至约583像素处。桌面编辑及对比画布均至少320像素高。FE57构建和桌面/手机三个面板检查完成，7个变更文件已同步规范源码v12，其余1844个前端文件保持原样。完整P03的四候选等其它验收仍分别保留。

- [首次原任务、真实原图和返回文件](../evidence/seedream-protected-edit-20261005-v1/real-moss-v1/candidate-returned/capture.json)
- [首次独立像素检查及质量拒绝](../evidence/seedream-protected-edit-20261005-v1/real-moss-v1/candidate-returned/root-pixel-and-quality-proof.json)
- [第二份独立像素检查及质量拒绝](../evidence/seedream-protected-edit-20261005-v1/real-moss-v1/second-candidate-returned/root-pixel-and-quality-proof.json)
- [8位保护报告修复验证](../evidence/seedream-protected-edit-20261005-v1/depth-fix-v1/validation-v1.json)
- [规范源码v11同步](../evidence/seedream-protected-edit-20261005-v1/depth-fix-v1/canonical-source-promotion-v11.json)
- [软边控件生成设计与评审](../evidence/protected-feather-20261006-v1/root-design-review-v1.json)
- [第三张实际像素与画面检查](../evidence/seedream-protected-edit-20261005-v1/real-moss-v1/third-candidate-returned/root-pixel-and-quality-proof.json)
- [第三张采用原回执及刷新恢复](../evidence/seedream-protected-edit-20261005-v1/real-moss-v1/third-candidate-adopted/root-adoption-proof.json)
- [实际桌面与手机页面验收](../evidence/protected-feather-20261006-v1/root-browser-review-v57.json)
- [规范源码v12同步](../evidence/protected-feather-20261006-v1/canonical-source-promotion-v12.json)

## 第 13.4 节逐项状态

| 方法 | 当前状态与剩余工作 |
|---|---|
| 故事短片 | 六阶段实现已接通；前轮部分成果与质量拒绝全部保留。第五轮通过新界面全屏核对并明确导入原角色、场景、道具，确认结构与视觉方向两组。两份新样片仍改变角色短鼻圆脸及场景细节，均通过原质量流程拒绝，保留原图与费用。目前样片第3代等待输入，未完成有声三镜成片；继续解决多主体参考能力。 |
| 角色资产包 | 专用链已接通，独立封件覆盖合成供应商的HTTP/Temporal/固定包与复用测试，明确没有真实供应商调用；真实转面、表情、姿态与身份一致性仍待逐图审查，不能把合成测试写成质量终验。 |
| 商品视觉 | 上述三尺寸真实操作链已通过；其他完整层场景按各自条款继续验收。 |
| 参考视频分析 | 已通过真实页面完成20秒原片导入、4段原帧核验、明确边界、4份观察、自写改稿及采用，生成4个实际Shot、4份原帧素材和参考候选。已修复镜号保存和分镜顺序；通过原操作撤回旧四镜并重新采用，实际分镜页按01—04正确显示。原视频、分析、观察、ASR与旧回执保留。原声音疑似错词和人工校时尚未核对，未用它冒充已确认的声音观察。完整终验仍待完成；当前音轨识别适配明确限单音轨、零起始PTS。 |
| 旁白与字幕 | 三句真实WAV、三段字幕时点和最终混音均已获用户确认；原完整包、父制作succeeded和源工程调音量再导出通过。制作历史已随联合版本接入。单句重生成的合成供应商实际HTTP/Temporal/包/原Import链通过：中句增加900ms，只顺延后续字幕，另两句PCM保持；主动再次重做产生独立候选。真实供应商另有1次配音及1次ASR通过，新2560ms候选未采用；完整真实候选采用、同步与交付尚未验收，不套用原声音认可。 |
| 系列内容适配 | 五版技术完整链与服务器历史已随v22源码/v28后端部署；实际5源导入、3视频画面/PCM、2静态PNG、原翻译Run、配音/识别/校正流程和原父制作Succeeded有受控技术证据。补充字幕12项后端与177项前端检查通过，固定规格字幕不可擅自关闭或换语言。原v18非零PTS取帧与重编子链保留；真实供应商及逐版创作/听感验收仍待完成。 |
| 资料型长文与脚本 | 2.0.0 已在1521/2214联合版本完成真实来源→论断→大纲→621字正文→150字口播→三镜要求/提案/实际Shot→固定包。原制作以succeeded结束，8次模型调用中的3次结构失败及人工修订全部保留。13文件ZIP已从实际页面下载，独立CRC/摘要与原回执逐字节一致。模型内容有过无依据修饰和错误推断，均保留原候选并显式修订。新镜头画布叠放缺口正在窄修；再编辑/复用场景仍待验收。2.0.1改善新计划的坐标说明，独立封件未替换旧制作。 |
| 漫画与视觉故事 | 真实六格完整包、源导入改字重导出、共享修改与仅此处副本、原命令撤回及气泡源工程再编辑通过；漫画结构方法完成真实提案、作者改稿、原命令采用与源包回开。尾线及人物/图源绑定、整张图片层移动/旋转和明确勾选尾线跟随已在v21通过实际保存、合成、原Import再编辑；不分割扁平图中的人物。完整AI漫画生成、完整Book/Page撤回矩阵和格转动画仍待完成。 |
| 访谈与播客 | 原ASR、校正/说话人确认、节目分支paper edit及原命令已有技术证据；制作、审核和固定交付历史已随v22源码/v28后端接入服务器授权查询。Root实际检查当前项目空历史、桌面/手机控件及弹窗恢复；非空恢复另有受控后端/组件证据。真实节目内容、听画与删改语境终审仍待完成。 |
| 商品目录批量制作 | 6张设计已Root审阅。独立后端第8轮33个通过事件，覆盖原CSV、17+3行恢复、20张实际PNG、逐款检查、24文件包、原Import改字重出图和第二次Import；素材缓存与项目锁顺序缺陷已修复，旧失败保留。正式Studio前端63项、类型和构建通过；完整应用浏览器走查、联合上线及真实商品创意质量尚待完成。PF11.4创意矩阵继续独立开发。 |
| 音乐 MV | 音乐基准已接原Sequence命令，独立第2轮真实WAV/PG/HTTP/ZIP检查通过；结构拆分合并、镜头关联和范围核对设计及桌面/390px布局已Root实查。原采样位置精确保留，旧渲染器无法表达的范围明确禁止写入Clip。编排与完整Method正在实现，原曲精确输出、母题、可复用副歌、循环和多版交付未完成。 |
| 分镜网格与故事板 | 6张设计已Root审阅；独立几何和7份实际PNG逐像素、单格修改保留其他6份、原Production失败恢复和两次源包导入已有检查证据。完整后端第2轮44通过、1项冲突回执断言失败，已修正测试并待第3轮，不计作通过版。前端52项通过，原范围控件明确禁用未接入的仅此使用位置采用；完整应用浏览器走查、联合上线及AI图源输入方法继续开发。 |
| 场面调度与多机位 | 尚缺空间、轴线、机位及确定性预演完整链。 |
| 表演参考与片段重拍 | 尚缺控制信号、源时间映射、边界保护及明确替换链。 |
| 长视频转短与再剪辑 | 六版实际PG/Temporal/Canvas/FFmpeg技术完整链、固定包、六份源工程原Import再编辑再导出已通过，连续禁删范围保留句间停顿；模型和审稿使用受控夹具，不代表真实创意质量。服务器历史已随v24源码/v29后端上线，联合43项后端、74项前端及159正/6反实际HTTP数据检查通过。Root在5283实查原入口及桌面/390手机空历史；真实长节目内容和听画终审仍待完成。 |
| 口播与课程内容 | 尚缺教学对象、专业内容核对及课程配套包完整链。 |
| 游戏图集与循环动作 | 尚缺动作帧、支点、透明边缘、循环检查与图集打包链。 |
| 品牌广告与 TVC | 尚缺主张与事实逐镜对应、产品保护、渠道矩阵与终审链。 |
| 分集生产与系列接续 | 尚缺时间点正史、状态提案、前情伏笔与跨集交接链。 |

## 联合版本与发布边界

10月6日最新补记：规范源码已同步v17，后端1562文件、前端2262文件，共3822个源文件逐一核对；89项新增与41项替换均有精确来源，替换前备份保留。前端完整4162项/537套与时间线核心37项通过，类型检查、构建和离线清单通过。新增后端分别为Story92项、资料新编译46项、新对象防叠放30项专项，不声称最终联合后端已全量重跑。

隔离验收服务升级到v26，64个迁移不变，195张业务表前后摘要一致，五个Story原计划预算、截止和分配未改；16个工作轮询器就绪。第一次升级前检查发现已保存分镜页的协作心跳仍在更新，流程在任何备份/停服务前拒绝；通过页面正常退出该编辑现场、重新检查后完成升级，没有跳过保护或修改数据库。新UI位于5255，正式8089仍未随本轮升级。

漫画六格首份完整包24,316,694字节，包含整页PNG、无字底板、透明文字层、阅读映射、可编辑源工程和清单。独立检查6张1254×1254原图在源工程内逐字节保持，6句文字与实际保存预览对应；底板叠加文字层与整页最大单通道差为1。Root已查看整幅1200×1800实际成图。当前样例不含气泡、尾线或动画，这些能力仍须分别验收。

阶段8新增固定版本依赖许可清单，覆盖pnpm、实际Go依赖、运行镜像Debian组件和两套字体。仍有交付NOTICE、系统FFmpeg GPL对应源码安排及缺失原文等具体缺项，尚不能标为许可验收完成。

- [v17规范源码与备份记录](../evidence/research-story-runtime-20261006-v1/canonical-source-promotion-v17.json)
- [v26运行升级与原数据保护](../evidence/research-story-runtime-20261006-v1/private-runtime-upgrade-v26/result.json)
- [漫画前端4162＋37项完整验证](../evidence/comic-create-manual-20261006-v1/union-v1/full-v1/result.json)
- [六格漫画首份整页图片](../evidence/comic-real-20261006-v1/first-package/composite.png)
- [六格漫画首份完整包](../evidence/comic-real-20261006-v1/first-package/comic-page.orafo-package.zip)
- [真实文件、图层与源工程独立检查](../evidence/comic-real-20261006-v1/first-package/root-package-verification.json)
- [固定版本依赖许可审查与缺项](../evidence/dependency-license-audit-20261006-v1/handoff.json)

10月6日08:13补记：资料写作真实样例已保存1.0.0固定版，共89,878字节、13个文件。原制作修订25、succeeded，实际8次模型调用、33次本地操作、2次明确重做。三镜分别为9/5/16秒规划，含3份要求、3份提案、3项实际采用关联；不包含已生成音视频。实际页面下载后独立核对ZIP CRC、每个文件长度/SHA256以及文章、转译JSON与保存投影完全一致。来源仍明确为两条作者阅读笔记，不冒充论文全文。验收脚本最初把段落分隔写成单换行，实际产品使用双换行；修正验证脚本后通过，产品文件没有因此修改。画布新镜头同置原点的缺口已定位，正在独立修复，历史固定包不回写。

- [资料写作实际交付ZIP](../evidence/research-real-20261006-v1/package-saved-v1/雨后的气味-1.0.0.zip)
- [原固定包回执与下载核对](../evidence/research-real-20261006-v1/package-saved-v1/download-verification.json)
- [完整文件及保存内容独立核对](../evidence/research-real-20261006-v1/package-saved-v1/independent-package-verification.json)
- [全部八次真实运行记录](../evidence/research-real-20261006-v1/package-saved-v1/result.json)

最新补记：规范源码已同步v16，后端1521文件、64迁移，前端2214文件；同步前后核对3733个源文件，512处增量均有原件备份，202个正式发布保护文件保持原样。前端完整4090项/525套通过，0失败、0待执行，类型检查、生产构建和离线清单通过。后端本轮仍为48项Go加14项Node专项，不冒称最终全量重跑。私有5241已使用该前端连接v25的8811 API，正式8089未因此升级。

Root实际检查了紧凑写作界面：1280桌面有三列论断/编辑/固定原文，工作内容起点约377px，较前版约504px提前；390宽度改用原生论断选择，文档无横向溢出，已量取按钮与选择框至少44 CSS像素。移动截图工具仍有多余深色画布区域，原图如实保存，不写成像素级手机全验收。真实口播150字已保存第二修订并单独审核，保留从“并非唯一”改为“尚不能认定为唯一”的明确语义修正；镜头稿删除模型虚构瓶具，三个规划镜头为9/5/16秒，文字没有冒充已生成音视频。

- [规范源码v16与备份清单](../evidence/research-comic-runtime-20261006-v1/canonical-source-promotion-v16.json)
- [前端4090项完整运行](../evidence/research-comic-runtime-20261006-v1/editor-union-full-v1/result.json)
- [实际写作页面检查及限制](../evidence/research-comic-runtime-20261006-v1/root-browser-review-editor-v1.json)
- [真实口播保存与独立核对](../evidence/research-real-20261006-v1/spoken-reviewed-v1/result.json)
- [漫画新建及手动填格设计评审](../design/studio/comic-creation-manual-20261006-v1/root-design-review-v1.json)

以下为此前各次运行记录，版本数字按当时事实保留。

10月6日07:05补记：规范源码当前仍为v15；私有验收运行环境已升级至v25，使用1521文件后端（64迁移）与2156文件前端候选。G05资料型写作2.0.0和Comic真实渲染服务已在同一后端运行；旧187张业务表逐表核对，8张新表迁移时为空，五份Story制作原预算、时限、分配均保留。两套实际渲染配置摘要已从镜像内生成核对；16个工作轮询器就绪。正式8089环境与受保护202个文件保持原样。此轮48项后端、14项Node渲染检查及401项前端相关检查通过，不声称重跑最终完整测试。

资料写作真实验收已通过页面创建两条固定作者阅读笔记并准入明确预算。首份真实模型论断因错误字段结构及引文位置被拒收，原输出和用量保留；经明确修订说明、限定精确引用位置后，第二份候选通过结构校验。Root逐项对照MIT原报道与已固定笔记，保存两条事实判断和一条有边界推断。后续两节大纲已完整审阅保存，正文生成正在进行。该进度不等于全文、口播、镜头或固定包已完成。

真实流程暴露的失败结果不可见和顶部占用过高问题，已先生成桌面/手机设计稿并由Root评审，再在独立候选中实现。新候选另修复暂停状态检测；专项9项和类型检查通过，联合构建与实际像素检查仍待完成，不把设计稿当作页面验收。

- [v25运行环境升级记录](../evidence/research-comic-runtime-20261006-v1/private-runtime-upgrade-v25/result.json)
- [1521后端精确增量](../evidence/research-comic-union-20261006-v1/owned-v1/handoff.json)
- [资料写作第一份真实失败记录](../evidence/research-real-20261006-v1/first-claims-returned-v1/result.json)
- [写作工作区设计评审](../design/studio/research-live-workspace-20261006-v1/root-design-review-v1.json)

10月6日补记：规范源码已同步v14，后端1382文件、62迁移，前端60候选1857文件。旁白固定包新增通过原项目归档器写出的`source.orafo.zip`，真实HTTP导入后修改一条字幕、刷新和重新导出均通过；原WAV和其他字幕保持，旧11文件包仍按原摘要核对。修复了已接收成包操作重试同ID被误判为另一个待决操作的问题，保存旧实现复现失败及修复后的16项后端通过结果。前端相关160项与编辑权提示18项专项通过；FE60类型检查、构建和离线清单通过，静态产物与已实际查看的FE59逐文件一致。未声称最终1382/FE60再次完整回归，也未替代尚待用户试听的最终混音终审。

第23次验收环境升级完成，187张业务表、4个Story制作的预算/时限/分配和原回执均未变化，16个工作轮询器就绪。原API/worker保留供回退。正式8089环境本次未升级；受保护202个文件保持。

开发盘曾因Go缓存占满触发Docker存储只读。使用官方`go clean -cache`释放约45.7GB，只隔离失效的零字节运行套接字并重启Docker原容器，没有重建库或删除素材。恢复后187张验收业务表共4852行全读、API/worker启动前后逐表摘要一致；17个真实素材逐字节摘要、22项最新采用/字幕/镜序/回执检查通过。正式两套PostgreSQL的8个库也完成全部公开表逻辑读取，8089与8811就绪。此证据不声称全库与故障前每字节相同，也不冒充物理索引检查。

- [源码v14与前后端合同同步](../evidence/narration-editable-package-20261006-v1/canonical-source-promotion-v14.json)
- [旁白源工程最终专项](../evidence/narration-editable-package-20261006-v1/validation-v2.json)
- [第23次升级结果](../evidence/narration-editable-package-20261006-v1/private-runtime-upgrade-v23/result.json)
- [编辑权续租提示修复](../evidence/edit-ownership-banner-20261006-v1/handoff-v1.json)
- [磁盘故障恢复与原件检查](../evidence/disk-runtime-recovery-20261006-v1/root-recovery-attestation.json)

规范源码同步记录v9对应后端1376文件、62次迁移及前端53候选；该次同步核对3221个文件、应用91处变化。前端53完整回归为3717通过、0失败、0待执行，类型检查、生产构建与离线清单均通过。后端1340文件联合全量为2699通过、0失败，保留原有同名21项跳过；其后的专项为图片预算修复18项、明确预览错误与语音额度修复16项、耗尽预算后的质量拒绝修复19项、1376联合变化68项通过，不声称最终1376源码再次全量运行。1376包含专用Seedream保护性编辑、新版故事视觉输入和参考镜号保存。

第18次升级保留165张原业务表全部内容并新增22张空表；第19—22次升级分别核对全部187张业务表，内容完全一致。第22次仅接通用户已授权复用的专用图片编辑配置，未调用供应商；产品镜像、其他配置与容器安全设置不变。四份故事制作的预算、时限及分配记录保持不变，没有为质量返工退还旧额度。16个工作轮询器已注册。前次心跳差异、无序表序列化和Docker未启动网络编号问题均保留失败及恢复记录。

样片媒体预览异常已定位为实际提示词 1663 字超过供应商 1500 字上限，被错误包装为通用 503；新版本返回明确的未派发参数错误。旧失败没有创建 Run、Attempt 或消耗额度。人工改写为较短的明确输入后，第四代样片正常返回。第二、三镜的真实原图与审看结论均保存；第三镜不合格不能算作创意质量通过。

- [后端联合全量结果](../evidence/narration-reference-union-20261005-v1/linux-full-v1/result.json)
- [前端 48 完整结果](../evidence/creative-methods-union-20261005-v1/frontend-private-build-v48/result.json)
- [验收环境升级结果](../evidence/narration-reference-budget-20261005-v1/private-runtime-upgrade-v18-r3/result.json)
- [升级拒绝及恢复记录](../evidence/narration-reference-budget-20261005-v1/upgrade-rejections-and-recovery.json)
- [第 19 次验收环境升级：187 张表无差异](../evidence/story-preview-speech-20261005-v1/private-runtime-upgrade-v19/result.json)
- [预览错误与语音预算专项结果](../evidence/story-preview-speech-20261005-v1/validation-v1.json)
- [前端 49 来源、专项依据及构建](../evidence/narration-speech-save-fix-20261005-v1/frontend-private-build-v49/result.json)
- [前端 50 来源、专项依据及构建](../evidence/narration-sound-preview-fix-20261005-v1/frontend-private-build-v50/result.json)
- [第 20 次验收环境升级：187 张表无差异](../evidence/story-quality-budget-20261005-v1/private-runtime-upgrade-v20/result.json)
- [耗尽预算后的质量拒绝专项结果](../evidence/story-quality-budget-20261005-v1/linux-green-v2/result.json)
- [第二、三镜原图与实际质量结论](../evidence/story-quality-redo-20261005-v1/real-story-third-plan-v1/coverage-quality-rejected-review/root-quality-proof.json)
- [第三轮故事制作结束后的原始记录](../evidence/story-quality-redo-20261005-v1/real-story-third-plan-v1/third-plan-ended-partial/result.json)
- [结束后的部分成果与原记录完整性证明](../evidence/story-quality-redo-20261005-v1/real-story-third-plan-v1/third-plan-partial-outcome-v1.json)
- [首句旁白原音频与采样证据](../evidence/narration-real-20261005-v1/first-sentence-dispatched/sentence-1-audio-proof.json)
- [三句配音返回后的实际制作记录](../evidence/narration-real-20261005-v1/three-sentences-returned/capture.json)
- [用户对三份确切音频的试听认可](../evidence/narration-real-20261005-v1/user-audition-confirmation-v1.json)
- [三句采用及真实转录后的原记录](../evidence/narration-real-20261005-v1/three-sentences-adopted/capture.json)
- [10.24秒实际拼接与原采样一致性验证](../evidence/narration-real-20261005-v1/adopted-assembly-requested/assembly-proof.json)
- [原旁白计划结束后保留的全部资料](../evidence/narration-real-20261005-v1/original-plan-ended-preserved/capture.json)
- [前端51的专项依据及生产构建](../evidence/narration-external-audition-fix-20261005-v1/frontend-private-build-v51/result.json)
- [前端52的专项依据及生产构建](../evidence/narration-stage-audition-fix-20261006-v1/frontend-private-build-v52/result.json)
- [参考视频四镜实际采用后的资料](../evidence/reference-video-real-20261005-v1/four-shots-adopted/capture.json)
- [参考四镜撤回、按序重新采用及原件保留证明](../evidence/reference-video-real-20261005-v1/ordered-adoption-proof-v2.json)
- [用户对字幕时点的明确确认](../evidence/narration-real-20261005-v1/user-timing-confirmation-v1.json)
- [实际三句校时和说话人保存记录](../evidence/narration-real-20261005-v1/timing-user-confirmed/capture.json)
- [实际混音与原采样比较](../evidence/narration-real-20261005-v1/unity-mix-requested/mix-audio-proof.json)
- [前端53完整回归与生产构建](../evidence/creative-methods-union-20261006-v1/frontend-private-build-v53/result.json)
- [后端1376联合变化验证](../evidence/protected-story-reference-union-20261005-v1/validation-v1.json)
- [第21次代码升级](../evidence/creative-methods-union-20261006-v1/private-runtime-upgrade-v21/result.json)
- [第22次专用图片编辑配置接通](../evidence/creative-methods-union-20261006-v1/private-runtime-upgrade-v22/result.json)

本页记录的 G04 真实操作在独立验收服务完成，不能据此声称旧 8089 发布环境已经包含全部新方法。阶段 7 的专业创作、协作和持续使用能力，以及阶段 8 的可靠性与完整发布检查仍继续推进。

## 10月6日继续实现的独立工作

漫画基础已形成原 Book/Page/Panel、可编辑文字与气泡参数、独立使用位置和原命令预览/回执。后端首片22项定向及29份实际JSON校验通过，真实PNG源工程可导入改字再导出。漫画成品渲染、制作方法、格转动画与完整作品验收尚未完成。

页格组件先经图片生成和Root审图，再在实际浏览器检查桌面及390px手机布局。重排保留使用位置身份，同Panel的两处裁切互不覆盖；空白/越界数字不误存为旧值，修正其他字段不会解除错误状态。25项相关检查通过。保存基础使用原项目命令队列，41项定向检查覆盖原回执、失答查询、双击、权限变化和存储失败；先前取自不同操作的预览/回执被正确拒绝，已补取同操作真实文件验证，原红件保留。当前编辑组件和命令接口尚待完整编辑器接线，未部署为新正式功能。

- [漫画设计与完整未完成分支](../design/studio/comic-visual-story-20261006-v1.md)
- [后端漫画基础交接](../evidence/comic-visual-story-20261006-v1/owned-v1/handoff.json)
- [页格和裁切25项检查](../evidence/comic-visual-story-20261006-v1/frontend-layout-crop-tests-v1.json)
- [原命令与恢复41项检查](../evidence/comic-visual-story-20261006-v1/frontend-command-queue-tests-v2.json)

资料型长文与脚本的独立前端候选完成3970项检查、类型检查及构建，Root另检查真实浏览器中的移动确认、原文选区与存储失败。原文 `😀` 按完整字符选择，不拆成半个编码；本机保存失败时原输入保留且提交禁用。后续数字控件/说明文字小修正单独记录，后端正在重放到现有1382源并验证旁白和参考资料的引用保护，仍未与正式服务整体合并。

- [资料方法同源3970项及生产构建](../evidence/research-method-20261005-v1/frontend-full-v2/result.json)
- [Root原文范围实际界面](../evidence/research-method-20261005-v1/root-cua-v1/source-mobile-light.png)
- [Root存储失败实际界面](../evidence/research-method-20261005-v1/root-cua-v1/storage-failure-mobile-light.png)

故事方法新增跨计划复用正在实现：新计划明确选择同项目、同分支、同实际主体或镜头的历史已接收原件，重新核对文件与当前适用性，再走原采用和整组审阅。旧生成运行、费用和审核记录保留，旧人审不直接变成新计划通过。当前第五轮真实故事首张角色候选因画中出现伪字已拒绝，未计通过；设计与本地PG验证不代替这轮真实作品验收。

- [旧画面复用合同](../design/studio/story-candidate-import-20261006-v1/contract-v1.md)
- [复用页生成稿与Root评审](../design/studio/story-candidate-import-20261006-v1/root-review-v1.json)

