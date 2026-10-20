# Story 多主体参考的最小适配方案

状态：只读技术提案，等待 Root 审查；没有修改产品、环境、旧方法或第五次制作计划，没有读取密钥或调用供应商。

## 结论与官方边界

可以复用现有独立 ARK 通道的配置来增加新的多参考生成适配，但不能把当前 P03 蒙版编辑请求直接当作多主体生成请求。当前正式快照 `doubao-seedream-5-0-pro-260628` 支持单图和多图输入、单图输出。Pro 的参考上限为10张，不能套用 Lite/4.5 的14张；Pro 不支持组图参数 `sequential_image_generation`。输入可采用 base64；返回可用 `b64_json`、PNG，显式像素输出需在921600–4624220像素及1:16–16:1比例范围内。[官方 API](https://docs.volcengine.com/docs/ark/image-generation-api?lang=zh&redirect=1)；[官方教程与版本表](https://docs.volcengine.com/docs/ark/seedream-4-0-5-0?lang=zh)。

这些是接口能力，不能证明它一定画对圆柱邮筒、圆窗或人物。必须保留逐张原图对照、人审拒绝与原预算，真实质量由新候选验收。

## 现有代码证据

基线为固定1399，manifest `28c3f6535c0e5657c46083abb3f52d515aa64bd45f53f79a93d0614fe0b0048a`。

| 位置 | 已有保证 / 不能直接复用的部分 |
| --- | --- |
| `gateway/seedream_edit.go` | 已有固定Pro模型、独立四项配置、base64 PNG、禁重定向、实际原返回与usage保存。ProviderPlan却明确是 `local-mask-composite-v1`，只有单原图和编辑包围框，不能用于多图生成。 |
| `gateway/reference_inputs.go`、`harness/film_runtime.go` | 当前 `image.reference` 只允许 MiniMax image-01、一个真实character；ProviderPath是 `subject_reference[0].image_file`。旧合同继续保留。 |
| `data/story_method_direction_reference.go` | 方向绑定已按真实entity映射identity/scene/object，能够提供所需角色分类，不需伪造另一套主体。 |
| `data/story_method_media_source.go`、`data/film_source.go` | 已有原稿/阶段/对象修订核对与未消费参考阻断；现只支持一个Image，必须新增固定集合分支而非忽略其它binding。 |
| `harness/story_method_media_runtime.go`、`repository.go` | preview、admit、worker及最后Attempt事务都核固定身份与预算；现有单引用的配置/字节路径不能直接接多图。 |
| `harness/story_visual_v3.go` | 原v3只将typed scene/action/parenthetical和本次作者goal作为正向画面材料；自由内容、旁白、字幕、历史方向goal只保留原件，不再次混入。 |

## 第一片闭合范围

新 Story 固定版本，建议 `orafo.story-short@0.2.5`，版本号由 Root 最终确认。旧0.2.4包、compiler、Run与所有既有计划保持原字节。新计划明确选择新适配；不能把第五计划剩余任务静默切供应商。

所有新版本图像任务固定同一个新adapter：无参考的方向任务走该通道文字生图，有参考的方向/样片/覆盖任务走该通道参考生图。视频、声音、旧Film、G03/G04和普通image.generate不变。

第一片产品上限为0–3份原件（低于供应商上限）：允许真实character、location、prop分别映射identity、scene、object；同角色可以有不同人物，但同一个来源entity不能重复占位。目标声明的有效include参考必须全部明确消费，超过3份或未确认的参考明确阻断，不能截取前3张。0份只允许确实没有应消费参考的任务。优先支持本次已存在的角色、场景、邮筒3份原件。

每份只接受原PNG/JPEG，单张≤10MB、总≤30MB、完整解码/尺寸/方向/SHA一致；第一片明确拒绝非1 EXIF方向，绝不默默旋转、裁切或重新编码后还称原字节。初始输出沿现有1024×1024、1536×1024、1024×1536三档，均合法，单次只输出1张。尺寸是本次固定计划的一部分，不自动改档。

## 固定输入与授权

新增严格 `StoryReferenceSetV1`，而非放宽原 `FrozenReferenceInput` 与单图referenceContract。客户端只提交有序binding ID/revision清单；真实role/entityType及asset信息由服务端解析，客户端不能给URL、base64或供应商配置。

每项冻结：数组序号、binding ID/revision、target identity、source entity ID/revision/type、role、confirmed/fixed决定、Take ID/revision、Asset ID/SHA/MIME/bytes/width/height/orientation、实际提交bytes SHA。顺序进入完整source和request digest，`image[i]`准确对应UI第i份原件。换图、换角色、交换顺序都要求新preview；来源/权限变化在admit、实际读bytes及最后Attempt事务重复核对。

新 `SeedreamReferenceProviderPlanV1` 固定adapter/model/脱敏路由配置digest/编译器版本/输出尺寸/单输出政策。复用目前 `ORAFO_IMAGE_EDIT_PROTOCOL/MODEL/ENDPOINT/API_KEY` 的服务端值，不新复制密钥；新adapter使用独立语义digest，不挪用包含蒙版合成规则的ImageEditProviderPlan。认证只检查可用性，不将密钥及其hash送客户端。普通MiniMax配置与旧依赖digest不变。

新provider数据可作为StoryMediaSelection的可选扩展，旧nil字段完全省略；新版本必须存在，旧版本禁止存在。新请求的referenceSet与旧imageBinding互斥，所有strict OpenAPI/Go/DTS同步。生产Run仍为原domain Production派生Run，原journal/GET receipt/父锁→权限→Run锁不变，不加调度器或第二套admission表。

## 真正发送的图像请求

新adapter在Gateway中单独分派：JSON的image数组由实际原件生成data URI，固定model/size、PNG、b64_json、watermark=false，不提交组图/拆层/透明背景/联网工具参数，不发蒙版。禁止重定向与URL下载，单一POST，超时/未知沿原Attempt核对，不自动换配置或重派。

新compiler保留v3视觉白名单，再增加少量明确的图号用途说明，例如图1用于人物外观、图2用于场景结构、图3用于道具形态。图号与真实索引一致；对象标题和旧自由内容仍只在审阅来源中显示。画面goal保持作者原文，不用正则清对白；不能复制旧方向prompt或把来源审计JSON发送给模型。UI预览展示完整实际prompt及每份真实图片。

响应完整解码，模型快照（如有）、单图数、真实PNG、SHA/尺寸必须核对；保存供应商原bytes和原usage。候选来源记录全部参考pins与实际provider path，表述为“多图语义参考”，不生成P03严格蒙版保护报告，不声称区域外逐像素不变。watermark=false也不能替代人工检查伪文字。

预算沿已修复的图片量纲：每次1provider operation＋1image，3份输入不伪计3次输出；兼容MaxOutputTokens不充当文字请求额度，也不写进本JSON图像请求。供应商上报的image token用量原样留在Attempt/usage，不能清零、偷改成文本实际消耗或宣称已知费用。旧allocation/旧预算/截止/unknown占额不改、不退款。

## 最小实现接点与验证

新增独立gateway seedream_reference、domain/story reference-set、data resolver、harness compiler/prepare辅助与各自tests。必要小hunk：Gateway Request与分派、DomainMethodConfiguration新增专属能力、Story media request/source和最后Attempt验证、Activities新profile优先分派、固定新版skill包/OpenAPI/DTS。旧P03源码可复用无副作用的HTTP/解码helper；若提取则做旧请求字节回归，不能顺手改其蒙版语义。

新能力只在新方法固定输入中声明；不把已有channel presence当任意Run外部授权。未完成wire/PG/worker验收前不公开可执行新版。前端多图选择是新控件组合，需要按已有流程完成设计评审，再实施；已有旧页面不突然变成多选。

必测：0/1/3实际图与顺序；三种真实entity、错类型、重复ID、遗漏有效binding、跨项目、撤权/源变化/资产篡改；provider输入只含实际3张原bytes与视觉材料；单POST、redirect、URL/多输出/错模型/坏PNG/未知恢复；临派发配置变化0POST；old image01/P03的wire、hash、预算与raw/final provenance保持；PG同ID并发只1Run/Attempt、耗尽/unknown仍阻断；父图片计数与provider image-token分别保存。最后由Root选择新明确计划做一次有限真实三图参考候选并亲自判定质量，不拿mock或接口支持当一致性验收。

本提案不需要迁移；若后续持久类型检查必须扩展，先列精确约束再与Root分配编号。
