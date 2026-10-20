# 系列内容适配 · 完整方法合同草案 v1

状态：待 Root 审阅。本文不是已实现声明；图稿只用于设计审阅。仅新增独立设计文件，没有产品代码、供应商请求、运行服务或正式部署。迁移 069 由 Root 预留。

## 1. 要交付的用户闭环

从一件已经存在的主作品固定原版本，列出本次明确需要的横版、竖版、封面、图文与语言版本，逐版决定保留什么、删减什么、如何重新排版、怎样处理声音和字幕；先看真实试样，再逐版制作和审看，最后得到保留原件、源版本、适配差异和可编辑资料的多版包。

这不是新的剧集创作器，也不把多次裁切、模板循环或字幕翻译称为完整适配。原作品的实体、采用 Take、原时间线、字幕和既有交付不被本方法覆盖。新版本使用明确的新对象、使用位置及稳定 variantKey；名称不是身份。

首个完整验收为同一 30 秒主片派生横版 30 秒、中文竖版 20 秒、英文竖版 20 秒、4:5 图文及 16:9 封面。五项只是验收样例，不写死产品模板。方法允许用户明确选 1–24 项，类型及数量在准入前固定，不能在已发任务后偷偷扩展。视频输入固定可读取区间，首版上限 500 秒；过长、字幕段数超限或资源不受支持时明确报缺项，绝不截断后假称完整。

## 2. 原文依据与本轮边界

- 主开发文档 13.3、13.4 / 系列内容适配：真实版本化方法包；已有主作品与交付规格；内容保护、安全区、重排/重构图、语言与时长取舍；横竖版、封面、图文和交付包；每版保留源版本与差异。
- PF10：可编辑图层、字体、锚点、安全区及可定位溢出。PF15：源文与译文、术语/禁改词、人审、多对多 AlignmentLink、跨语言时长与排版。PF22：规格来源、固定版本和 manifest、清单缺项可定位。
- 三份 deep specs 的精确路径、章节、行号及实际引用文件 SHA 见 citations.json。文档的 Series 是多集叙事对象，本方法不为一个主片派生多版而创建空 Series 表或伪剧集。

首版以已有项目固定 Render 快照或可编辑设计快照为主作品。独立导入的扁平媒体必须先有真实已保存的 Take/Asset 及可核对转录或作者提供的人审文稿；缺少字幕、分层文字、声音分轨等资料时仍可作为原件，但依赖这些资料的输出会明确被挡。不能凭 OCR 生成的文字声称恢复了原字幕或遮挡背景。

不包含自动发布到社交平台，不声称内置规格是平台最新官方要求。首版规格来源为本项目自定或作者明确录入的版本化外部规格；保存 sourceLabel/sourceURL/verifiedAt/版本。未核验外部来源显示“本项目自定 / 未核验”，不能显示平台合规绿灯。

## 3. 六阶段与真正的完成条件

| 阶段 | 输入 / 操作 | 持久产物 | 进入下一阶段的条件 |
|---|---|---|---|
| 固定主作品 | 选择实际已存版本；查看完整原件、时间范围、可编辑图层/声轨/字幕清单；指定需要保留的内容 | FrozenMaster、实际 bytes SHA、资源权限证明、范围/图层/正文锚点 | 原件实际可读、hash/尺寸/时间基准吻合；明确固定 |
| 规格矩阵 | 添加/删选稳定版本行，尺寸、语言、时长、字幕/声音策略、格式与安全区；逐类型额度 | MatrixRevision、每行 VariantSpec、母稿引用、完整预算 | 无重复键、无隐式交叉组合；每行依赖及能力明确；用户确认范围 |
| 差异与取舍 | 对照主稿编辑文字/译文、分段删减/重排、构图/图层、声音选择；查看受影响版本 | AdaptationPlan + 内容/时间/图层映射 + 人工决定 + 差异摘要 | 所有硬保护无冲突；必要人工决定已确认；文稿修改使相关确认失效 |
| 试样审看 | 选择代表版并生成实际试样；对照原片/本版播放与逐项审看 | 原 Run/实际 Asset、CheckerReport、HumanReview | 真实输出可读且检查通过；完整审看后明确接收试样。试样确认不替代其它版本人审 |
| 逐版制作 | 原 Production 派发每个明确版本；局部失败/不满意只重做对应版本或受影响环节 | 每行稳定 operation / generation、当前候选与已采用版本、独立检查/人审 | 每个必需版都检查通过并由人明确采用；未知任务不自动换 ID 或扩预算 |
| 多版交付 | 核对全部要求、试听/字幕/封面对应关系，生成并检查真实文件 | 不可变 PackageRevision、actual files、manifest、diffs、可编辑源资料、审看记录 | 每个必需项有实际 bytes 与版本；无缺项/未知/待复核。部分成果可下载，但明确“部分结果” |

用户可保存草稿、只读核对、暂停/继续、结束本次并保留成果、回看历史、明确新建适配。结束受理不等于已结束；未知/在途请求先收尾，不清除原记录。

## 4. 固定源与内容保护

`FrozenMasterV1` 为严格联合：`program`（原 render snapshot + plan + digest + asset/file hash + duration/timebase + 所用 clip/caption/audio refs）、`design`（原可编辑图层快照、字体与图片实际资产）、`media`（原 Take/Asset/明确区间 + 可选已审文稿）。只选一类，拒绝混合字段和未知属性。

保护项必须有稳定 anchor 和明确规则，不能只有一句“保持一致”：

- `literal-text`：固定原字串及段/图层/字幕范围。不可翻译的品牌词照原文；允许翻译的事实另存源译对与人审决定。
- `source-region`：固定图片/视频源坐标及适用时间范围。可检查裁切是否包含保护区域；可见性/可读性人审仍单独记录。完整静态商品/Logo 图层可复用现有实际字节/alpha 检测，不把几何包含称为像素未变。
- `source-interval`：固定原媒体区间和含义说明，取舍不得删除。需要改变的要求只能形成新的明确计划版本，不能悄悄取消硬保护。
- `editable-layer`：固定真实图层 ID、文字、资产、字体及允许变化的几何范围；不存在的隐藏图层不伪造。

时间映射保存原有有理数 rate、source timebase/PTS、目标区间以及实测音频 sample 数。重排/拆合是分段、多对多映射；不使用一个统一偏移替代。原件 head 前进不自动使冻结版本失效：原版本仍可读取、hash 相符且当前有权限即可继续；原件缺失、撤权或 hash 不符才阻断。

## 5. 语言、时长与安全区的实际取舍

每版单独声明 `textLanguage`、`captionLanguage`、`audioPolicy`，不能把“English”一列解释成全片已经英语化。

- 原声 + 译字幕：明确保留原声，译文逐段确认，重新分行/时序映射；不会虚称已配英文声。
- 换语配音：使用已确认译稿、固定发音词典版本和声音；复用原 speech / ASR / 本地拼接混音底层，实际长度与目标区间不符时需要重新取舍。原声与配音不会无意重叠。无干净音乐/音效分轨且无法安全去除原声时，只能明确选静音原声/保留原声或补原素材；不生成虚构的分离结果。
- 中英文一对多/多对一用 `AlignmentLinkV1` 固定源单元 revisions + 目标单元 revisions + 原/目标区间；修改一句仅使依赖其内容/时序的版本与声段待复核，不清空其它已采用版本；旧对齐仍留作历史。
- 短于主片：作者明确选择区间/改写文稿/延长版本，真实算术与保护检查先过。不能删掉必保事实来满足时长，不能静默加速到不可懂。
- 重构图、完整画面留边与图层重排为不同选项。视频静态构图复用 ClipVisual；需要随主体变化时先按真实区间分段或实现专用已审关键帧，不把图片运动 V5 当视频跟踪。
- 字体、方向、最小字号、行数/速度、安全区与实际溢出以固定字体和真实测量为准。用户可压缩文案或调整版式，不自动无限缩小字号。
- 可编辑字幕/标题可真实更新。扁平画面内原语言文字如果本次要求替换，必须给出实际局部处理与全出现区间检查；未具备此能力的版本显示具体阻断并允许重新选择保留原字的交付定义，不算全面本地化完成。

## 6. 可复用能力与确实要新增的内容

| 已有实现 | 复用方式 | 不能冒称已具备 |
|---|---|---|
| `ProjectRecipe` 固定商品图 + image/text 图层、1:1/4:5/16:9 | 可参考输出 ID 派生/原图几何与受限命令事务 | 它只是 product-card 模板，不是系列适配、语言版本或视频删减 |
| `ClipVisual` / 时间线 V2–V5 render/export | 从实际片段/画面特性编译最低适用版，固定 schemaVersion + digest；V5 仅真实图片运动 | 不含通用视频运动跟踪、跨语言编辑决策或保护语义 |
| 固定本地 Canvas renderer | 真字体/图片 bytes、可编辑层、溢出与保护验证、PNG | 不自动判断品牌含义/事实保真；不跨过其支持图层与边界 |
| Narration063 的 speech/ASR、人工校时、拼接/混音/包原语 | 通过当前实际父 Production profile 绑定的窄适配复用同一底层服务与原回执；不套假的 Narration Invocation | 缺少 Series 的多对多翻译/时长取舍与各版本依赖，需要新类型 |
| 原 Production + `productionDomainAdapter`、私有 command bridge | 新真实 profile `series-adaptation-v1`，同一父/子调度、预算、outbox、人审、未知结果恢复 | 不新增 scheduler、不把普通 G01 text+image 协议伪装成领域执行 |
| Delivery 固定 render/SRT/cover/source 包 + actual byte 校验 | 每行固定导出、最后多版包的来源/文件校验策略 | 仍需新的跨版本总清单、适配差异与可编辑源 manifest |

只读检索在本次 sealed1283 中未发现可直接承担本方法的持久 ChannelProfile / DeliveryProfile / AlignmentLink / 多版适配 domain；这是本轮查阅结论，不是只凭名称搜索宣称全仓无相关功能。上表已实际阅读具体实现。原有通用 Studio 行为不改。

## 7. 最小真实包及后端改动归属

新包拟为 `skills/series-adaptation/`：SKILL.md、skill.yaml、严格输入/输出/plan/AlignmentLink schema、内容保护和翻译提示、版式/交付模板、样例资源、完整 immutable manifest + 原 hash 校验。内置 ID 拟为 `orafo.series-adaptation@1.0.0`，真实可安装/启用/预览/执行。新包未实现前不能列为已可运行。

独立 `internal/domain/series_adaptation_*` 定义 source、matrix、protection、plan、alignment、checker、review、package。独立 `internal/data/series_adaptation_*` 负责只读资源解析/固定使用位置/受限命令完整回执；独立 `internal/harness/series_adaptation_*` 负责准入、原 Production adapter、各版本 Run、预算、projection、control/history；独立 HTTP/OpenAPI 注册及 Assets 包验证；迁移 069 只承载本方法表。

共享小补丁仅 single DomainExecution 联合/真实 profile 注册、原 Run source 选择、完整 scanner、双向 invocation/command ID 占用、history 计一次、API 注册。保留 B Reference060/065/066、C Research068 和所有已发布包/hash。不提前登记未完成 adapter。

## 8. 建议 typed API / 收据边界（待实现并由实际 wire 固定）

项目分支权限沿现有 middleware。建议统一 `/projects/{projectID}/branches/{branchID}/series-adaptations` 域入口；具体最终路径由真实 OpenAPI 固定，前端不得按本草案猜请求。

- source-preview / invocation-preview 是只读，返回完整固定源与 planDigest；不派发也不收取额度。
- admission POST 保存完整 `{scope,request}` canonical 字符串与 SHA、安装版本锁、固定 master/matrix/预算、稳定 invocationId。专用 GET 原准入返回严格 accepted/rejected/not_found；HTTP404不是同义的 not_found。
- 每个编辑/明确人审/候选采用/局部重做/控制都有稳定 operationId 与完整 originalRequest，严格 per-kind typed payload。POST受理≠业务完成；GET原操作返回 received/applied/rejected 及完整事实变化。不可用 selected 状态、近期 history 或 provider成功推断采用已完成。
- 原 actor 可通过完整 proof GET 恢复；协作者按当前权限读投影，不取得别人的 canonical输入，也不能借别人原身份写入。
- history分页游标绑定 scope，所有异步响应核 generation/scope；导入完整原记录需同一 projection revision，防列表/最后GET竞态。
- 本机 persist + readback 后才POST；相同资源 navigator lock。GET恢复零POST；显式 retry 先核对原完整请求，只有严谨 not_found 才可用同ID同body提交。受理已知但本机写失败仍是已受理，保留修复入口。旧标签页归档 tombstone 防重生。
- 先父 Production 锁，再 project/member/branch，再原 command/Run 锁；无项目→父锁反向路径。所有方法 accepted/rejected ID 占用双向检查，生成子身份也不得与原命令命名空间碰撞。

## 9. 实际制作、预算、失败和新版本

预算在准入时按类型分别固定：文本/翻译请求、配音句段、ASR、画板渲染、视频渲染、人工命令及各自局部重做上限；输出 token / 媒体时长 / wall time 单独记录，不把不同单位加成虚假总量。禁用图像生成时不偷用文字供应商生成图。

每版先有可审的确定计划，再通过原 Production 执行实际 Creative Run / 本地 renderer / export 等现有操作。真实媒体依赖必须固定原 source/Take/Asset/bytes/plan。新增适配层不从客户端任意 Run JSON 执行。未知外部结果阻止同一步新 generation；已确认失败或明确拒绝实际候选才能局部重做，原成功组及其它版本不重发。

更改已采用版本形成新 revision 与 diff，旧采用/旧包保留。上游计划或译文变化按 input digest 只标相关后代待复核；已明确接收的旧版本不被异步 Finish/ChildFailed 降级。包只有所有 required variants actual adopted 才完整；允许明确导出“部分结果”并列缺项，不复用绿色完成卡。

## 10. 实际交付文件

每个版本至少有原始版本身份、规格 provenance、source-to-variant 时间/层/文字映射、保护项与决定、checker、人审、输出真实 MIME/宽高/帧率/时长/音频信息/SHA。视频按实际需要附 SRT/VTT、样式清单与编辑源；SRT只保存文字和时间，不能暗示携带字体/位置。静态版保存 actual PNG/JPEG 及可编辑图层/固定字体资源引用。总包保存 matrix.json、master-source.json、adaptation-diffs.json、alignment-links.json、各版文件清单、可编辑源数据和 SHA manifest。

所有 ZIP 路径、字节数及每文件 hash 校验；无未实现空文件凑清单。主作品字节/业务快照在整个派生/局部返工/交付后保持。下载/已导出与已发布分开。

## 11. UI 控件与设计验收

六阶段工作区 + 稳定版本侧栏，主体空间优先给实际内容；桌面独立内滚动，390px纵向展示/步骤折叠，最小13px正文与44px触控。原件与本版双轴 contain；100%允许局部内滚动，绝不全页挤出。显示实际候选、未生成占位、原采用三种互斥内容；不使用设计示例波形/时间/缩略图作为产品数据。

草稿切换阶段只在切换时定位标题，不随输入重置滚动。深浅两套对比度。每个新增控件及 unknown/partial/dirty/readonly 状态在 controls-v1.json 对应实际 imagegen 图。图稿先自审再由Root亲审，图审通过不等于真实媒体/产品已验收。

Root 已看 matrix-v3 并准入视觉方向，实施必须：窄桌面三栏堆叠；“纳入交付”复选框与“正在编辑”的行高亮分开，总数只计实际纳入版本；菜单项全部真实可用；待决数量来自实际决定；图稿假招牌/图片不入产品；保护检查不能仅勾选。记录见 root-review-matrix-v1.json。

## 12. 有意义的验收与完成声明

1. 真实固定源：head 前进可读旧版本；撤权/缺bytes/hash错确阻断；源图/时间基准/字体不伪造。
2. 五版完整链实际输出：中文30秒横版、20秒竖版、英语竖版、海报、封面；每版实际探测、完整人工检查记录和源差异，主作品前后exact。
3. 英语两目标句对应一中文源句；修改其一源文本仅相应翻译/声音/字幕待复核；不沿用旧词时间。
4. 保护冲突不能过：竖版裁掉招牌、删掉必留结尾、翻译禁改词、文字溢出安全区；分别能定位并经明确调整解决。
5. 真语音长度不合需取舍、原声混入被检出；无分轨不假称替换；扁平画内字未处理则相关全面本地化版本不可完成。
6. 多版本同ID/并发/丢POST响应/worker重启/已接受后本机失败/跨设备GET恢复；未知不重发、局部redo只一版，finish重放不撤销审看。
7. 实际ZIP字节/图层/字幕/样式/版本文件齐全，缺任一required输出不是complete。
8. Root实际桌面与390深浅主链、声音独占A/B、长文/长列表/所有动作可达；合成layout截图只算布局证据。最终真实供应商验收另行由Root组织，本设计与内核测试不冒充该验收。

当前交付仅本合同、只读引用和图稿。实现与全产品剩余项分别记账。
