# G04 商品视觉：原件保护与可编辑成品合同 v1（待 Root 评审）

## 1. 状态与首批边界

本文件是领域合同提案，不是已注册 Skill、可调用 API 或验收结果。基于 BE764 固定源 `e1aafc3c518302aa3afaa5a0eaae78fb1e26e7adc9cd5cadb513da06a594e915`、FE24 固定源 `6a00bdefe2ec1b3c5383bdc23c27361c0b7952fccdc57c9023d5f8e491e8f28c` 的实际代码审计。文件与行号、原件 SHA 另见 `code-evidence-v1.json`；正式已部署能力不因本合同提升。

首批只制作**一个商品、一个固定原图、一个明确用途、1–4 个背景候选、1–3 种尺寸**。主文 P03 的完整验收用四个真实候选，支持范围允许用户少做。商品事实取自已经保存且明确确认的产品资料；包装文字不能来自图像模型推测。商品原图、背景、外置文案、品牌 Logo 分层。最终逐尺寸检查并产生真实 PNG 与源工程 ZIP。

这里的“保护商品”有三种不同可验证事实，产品文案不得混用：

1. **原文件保留**：原资产 SHA、字节数不变，并随源包保存。
2. **原图独立层**：合成只使用原文件解码结果，允许声明过的等比缩放和平移；不生成、抠除、修补、重画商品。
3. **最终像素严格相等**：仅在没有缩放、整数平移、没有遮挡、原像素不透明等条件下，逐像素比对实际 PNG 后才能出具。等比缩放不能叫“像素原样不变”；透明边缘与背景混合后的像素也不能直接与原 RGBA 相等。

AI 只生成背景；“背景光线”不会给原商品重新打光。不透明 JPEG/PNG 保留完整矩形。透明通道被真实解码验证，并由作者确认边界适合合成，才允许表现为透明商品层；透明通道存在不等于机器证明抠图正确。本批不自动抠图。

后续而非首批：多 SKU / 多语言矩阵、自动检索包装事实、OCR 当作事实源、自动修改商品材质与包装、无来源功效推导、3D 转面、商品重新打光、生成式商品主体替换、自动一致性评分、全平台任意尺寸、印刷 CMYK、品牌合规认证。

## 2. 已有能力与明确缺口

| 领域 | 已有真实能力 | 本批需要补齐 |
|---|---|---|
| 产品资料 | `entityDetails.save/confirm/withdraw`；identity 和 productVariant 固定版本、来源与确认历史 | 固定 G04 所消费版本、逐字段来源和撤回检查；不能把 `known` 当 `confirmed` |
| 通用图文卡 | ProductCardRecipe 校验 PNG/JPEG 原件、方向与 SHA，生成三种尺寸的 image/text 图层、事务与撤销 | 背景候选、事实、保护规则、品牌、多尺寸联动、最终人工检查；旧配方不是 G04 的完成替身 |
| 设计画板 | `entity.create/update` 的 design，image/text/rect；同浏览器 Canvas 预览与 PNG 导出 | 方法专属冻结计划、关联图层清单、完整命令回执；通用更新本身没有这些保证 |
| BrandKit | 发布版本、项目固定引用、真实 Logo 原件、`brandRef` 保护、固定字体资产声明 | 选取现有固定版本并进入 G04 依赖；不得隐式发布、换版本、伪造许可或补字体 |
| 制作 | Production / Run / Attempt / outbox / Temporal，单图任务与有限预算、未知态恢复 | 本方法固定来源/背景请求的薄适配与最终 Attempt 门禁；不新增 scheduler |
| 局部修改 | 既有 protected image profile 保存原图与蒙版、完整准入和采用回执 | 只允许对当前背景候选做蒙版修改的来源桥；商品层永不作为编辑输入 |
| 导出 | 真实浏览器 PNG；校验资产 SHA 的 ZIP writer、导入、固定交付原语 | 固定画板版本及最终 PNG 的可靠绑定、依赖闭包源包、逐尺寸 QC 与不可变包回执 |

**渲染缺口必须先承认。** 当前没有服务端通用画板 PNG 栅格器。浏览器上传的任意 PNG 加一个客户端 hash 不能证明它等于声明的图层合成。合同不允许仅凭上传声明签发“像素保护通过”。第 8 节列出首批所需的可验证渲染边界，未实现前只能把产物称为“本地导出 / 待核验”，不能发布为本方法的已验证包。

## 3. 固定来源 `ProductVisualSourceSelectionV1`

以下为待实现领域类型，不是生成 DTS。所有对象严格拒绝未知键、重复键、非法 UUID、非小写 64 位 SHA、NaN/Infinity；可选对象只用省略，不接受含混的 `null`。数组顺序只有在语义有序时参与摘要，否则先由合同指定顺序规范化。

```ts
type ProductVisualSourceSelectionV1 = {
  schemaVersion: 1;
  branchId: UUID;
  product: { entityId: UUID; revision: number };
  identity: { documentId: UUID; versionId: UUID; contentHash: SHA256 };
  variant?: { documentId: UUID; versionId: UUID; contentHash: SHA256 };
  original: { takeId: UUID; takeRevision: number; assetId: UUID; sha256: SHA256 };
  brief?: { documentId: UUID; revision: number; factIds: UUID[] };
  brand?: { pinId: UUID; pinRevision: number; kitId: UUID; revisionId: UUID; revisionHash: SHA256 };
};
```

解析器从领域原件重读，而不是信任客户端给出的事实文本：

- product 必须是当前项目分支的 product 实体；固定 Take 必须确实属于该实体和分支，其资产原件需经授权读取、重算 SHA/尺寸、真实解码和 EXIF 方向校验。不能把同项目任意图悄悄当作该商品原图。
- identity 只含既有 `model/capacity/shape/dimensions/function`；variant 只含既有 `material/finish/packagingText`。选择的文档/版本必须确属同产品、已经确认且未撤回。资料 `sourceNature` 与 `sourceNote` 原样保留；`recorded` 是作者的来源声明，不自动代表外部认证。
- 不接受 DetailPin 的自由 overrides。事实冲突返回阻断诊断，作者需先编辑并确认领域资料新版本，再开或重新确认来源；提示词不能覆盖旧事实。
- 每个固定字段，包括 unknown/none，返回 `FactPin{key,documentId,versionId,contentHash,field,knowledge,value,sourceNature,sourceNote,sourceTake?,confirmationId}`。`key` 是服务器固定槽 ID，不能用自由 JSON pointer。原图来源与资料 sourceTake 不要求同一，但都必须单独解释和可读取。
- 可选 Brief 仅消费作者明确选择、`subjectEntityId` 为该商品且 `status=confirmed` 的事实。保留 research/setting/interpretation 分类与实际来源。不能把 interpretation 改称产品规格；与固定资料同字段矛盾时阻断，不用“最后一条赢”。
- 可选 Brand 只消费已有 project pin 的指定发布 revision 与本地资产映射。旧 pin 可以继续固定使用；不能因目录有新版静默替换。原件失效、权限撤销、字体缺失给明确阻断，不降级替换。
- FrozenSource 含完整 scope（actor/workspace/project/branch）、每项原件 pin、实际解码规格、字段清单、Brand 选用项与摘要。`sourceDigest` 来自明确类型的 Go `json.Marshal`，不依靠 FE 重排后的任意对象。

缺资料时返回可读诊断，允许回资料页补齐。**保存了草稿**、**确认了事实**、**在成品上逐项核对**是三个独立事实。

## 4. 输入与冻结计划

```ts
type ProductVisualInputV1 = {
  schemaVersion: 1;
  source: ProductVisualSourceSelectionV1;
  purpose: string;                         // 1–400 汉字，无隐式用途默认
  directions: { id: UUID; title: string; background: string; backgroundLighting: string }[]; // 1–4
  outputs: ("square"|"portrait"|"landscape")[]; // 1–3，不重复，顺序为用户所选顺序
  placement: {
    mode: "intact-rectangle"|"verified-alpha";
    sourceBoundaryConfirmed: boolean;
    scale: "contain"|"one-to-one";
    protection: ("shape"|"colour"|"surface"|"packaging-text"|"logo")[];
  };
  copy: { id: UUID; text: string; nature: "fact"|"marketing"; factKeys: string[] }[]; // 0–3
  brandUse?: { logoVariantId?: string; fontId?: string; colorIds: string[] };
  budget: { maxRedoImages: number; maxDurationSeconds: number }; // redo 0–4；时限 1–86400s
};
```

- 文案每条 1–120 字；fact 文案必须引用冻结 factKeys，全文由作者明确确认。机器只证明来源指向，不自动证明自然语言蕴含关系。marketing 文案清楚标识为创作文案，不能让它解除事实/硬约束检查。包装上现有文字始终来自原图像素；外置文字不被称为“修复了包装文字”。
- 首批图片请求固定 `1024x1024`、每次 1 张。最终画板继承已支持的 1080×1080、1080×1350、1920×1080。背景可以按逐尺寸明确的 cover 裁切；商品层只 contain 或 one-to-one，不裁切。不能承诺背景为每种尺寸独立生成高清原图。
- 服务端生成并预览真实背景 prompt。prompt 输入仅是明确的背景/背景光线/构图留白要求及已选择的品牌视觉约束；不注入目标实体正文、商品原图、包装文案、隐式 Memory 或其他商品资料。明确要求不画商品、Logo 和文字，但该要求不是机器质量保证，成品仍需人工检查。
- `PlanV1` 固定 sourceDigest、inputDigest、compilerVersion、gateway configuration digest、输出规格、每个方向槽/初代 Run 身份、预算、商品保留区、copy 图层文字与引用、Brand 使用项、每种尺寸的确定性摆放计划。
- 计划冻结后不能增删方向、增加尺寸、更换原图、改事实或加预算。新目标开新 Invocation；已有成功与失败 Run 不改写。局部重做只消费原预算中的 redo，固定同一个背景槽与新 generation。
- `one-to-one` 放不下的尺寸直接预览阻断；不能自动改为缩小再显示“像素不变”。verified-alpha 需要真实 alpha 检测和作者明确确认，缺一个都不启用。
- 一个方向可以完成真实生成后等待选择，不采用商品实体的 Take，也不覆盖其他设计。其他背景候选保留，选中不等于通过检查。

## 5. 准确预算和执行边界

令 B=方向数（1–4），R=预授权重做图数（0–4），S=输出尺寸数（1–3）。首批不调用文本模型。

| 项目 | 上限/含义 |
|---|---|
| 外部图像操作 | B+R，每操作只有一张；生成与背景蒙版编辑共用 R，不能分别再领一份 |
| `Budget.maxImages` | B+R |
| `Budget.maxSteps` | B+R；仅这些实际 provider Run 步骤。普通领域命令不冒充 Run 步骤 |
| `Budget.maxOutputTokens` | (B+R)×1000；每个 image Run 固定1000，与当前 Production 正数 token allocation 兼容。是运行时分配字段，不声称图像接口实际消耗1000token或报价 |
| `maxAudio/maxVideos` | 0 |
| 时限 | 作者明确输入的整批时限；等待/审看也计时。所有任务使用相同已声明计划上限并受父 deadline 限制，不暗压300秒或在 redo时重置 |
| 图像/ZIP本地产物 | 最终登记 S 个真实 PNG + 1 个源 ZIP；不计成额外 provider图片。不宣称每次本地预览都占用生成额度 |
| 本地动作 | source核验、选择、画板事务、人工检查、包准备/登记有各自审计记录；数量随作者修订变化，不把“最少操作数”伪装成用户已授权的模型调用数 |

例：四方向、两次重做、三尺寸，上限 6 次外部图像操作 / 6 images / 6 steps / 6000 runtime token allocation；最终 3 PNG + 1 ZIP。只做初始四图实际4次，未用2次余量不产生费用。真实服务收费与tokenusage以各原始 Attempt receipt为准；无usage时不推算。

复用既有 ProductionPlan、子 Run、Attempt、outbox、Temporal。每个背景槽由固定 role=`media_producer`、recipe=`provider.image` 单步单图执行。方法适配层负责来源固定、显式阶段与原 Run 绑定，不另建 scheduler。新增选择和合成只是现有命令事务上的薄层，不把 G01 普通任意 stage 的能力误称为已有商品保护。

创建 Invocation 的权限、启用方法及 grant、provider能力与预算逐项检查；创作模式/自动选项不能授予 provider 权限。单个 Run `unknown_outcome`、dispatching、accepted_pending 时只恢复同 Operation，不开始其替代 generation。首批采用保守门禁：整批有未明外部操作时暂停新的外部派发；已完成槽的本地查看与草稿不丢失。

## 6. 领域写入、原件和幂等回执

拟新增文件以 `product_visual_*` 为前缀，迁移060仅预留；本合同不注册任何路由。预计需要一种方法实例投影、一种按原请求ID的 durable receipt、一种固定包记录；现有 Run/Attempt/assets/commands 继续是真实执行和素材来源。数据库形态须实现前再次对照联合父源，不能复制 G03 未冻结 DTO。

建议闭合动作（严格 tagged union，不接受任意 command 列表）：

1. `background.select`：itemId/generation/runId/takeId/assetId/sha256/reason，固定确有的成功候选。
2. `background.redo`：同槽原 generation、redoNote、明确方式 `generate` 或 `mask-edit`。后者固定旧背景 Take/Asset/hash、真实尺寸相同 maskAsset/hash；仅画板背景，绝不传商品合成图。先创建待执行 generation，需明确预览/派发，不自动POST。
3. `design.compose`：固定 plan、所选背景、指定一个输出尺寸及服务器派生输出ID；调用原 `entity.create`、board item与品牌原语，同一事务写完整变更组。
4. `design.update`：只对方法拥有的单画板中允许的背景位置、外置文字内容/位置、商品等比位置、Brand合法位置进行严格字段更新；重新核验事实保护和约束。完整 before/after 进入回执。通用 DesignEditor 仍可编辑，但其改动也会让已保存 review 与 package readiness失效，不存在“改了却沿用绿勾”。
5. `output.review`：第7节的完整人工检查。
6. `package.prepare` / `package.register`：第8节固定输出版本并核验真实文件，不把开始准备称作已完成。
7. `command.undo`：仅该方法实际写入的 compose/update；同actor/scope，完整变更组与后续修订护栏，不撤回已发布原包、不取消provider已经发生的事实。

动作共用 envelope：`schemaVersion, messageId, invocationId, branchId, expectedRevision, sourceDigest, action`。actor/workspace来自认证。画板写入另带该画板和完整相关行的 expectedRevisions；edit lease凭据走既有临时字段，不进入业务canonical。生产任务和画板版本不因 GET 改写。

准入 POST 与后续写 POST 都保存精确 Go canonical 字节及 SHA。GET receipt 返回原 request/canonicalRequest/requestHash/scope/state/recordedAt/result（完整changes或真实Run binding）；状态只为 accepted、rejected、not_found，历史无完整串只能legacy_unverifiable。历史 accepted 与当前 source_changed/review_stale/permission 状态分开显示。

同ID/同canonical返回原回执；同ID异义拒绝。not_found只说明该可见快照无记录，显式重试仍用原ID+原canonical并依赖服务端唯一键与锁，不能换ID猜成功。临时数据库/对象存储/能力/lease错误503且保持未知，不durable reject。格式、固定源冲突等确定业务拒绝可写typed rejection；不得将瞬时凭据失败封死原请求。

新来源检索、Attempt 与包登记都重验真实权限和来源状态。采用既有锁序，Production→project/member authority→memory（若原路径要求）→Run；不反转锁。事务外读原件后，事务内再核完整原件身份与版本，防止 preview/apply TOCTOU。未知 Attempt 优先原Operation恢复，不能因新sourceFence另发provider。

## 7. 人工检查与失效

没有默认 pass，没有机器“一致性评分”。每个最终尺寸都在实际 PNG 和原图并排显示后单独提交检查，绑定 `sourceDigest, planDigest, designId, designRevision, selectedBackground{itemId,generation,takeId,assetId,sha256}, renderDigest, pngSHA256` 与检查人/时刻。

固定检查分组：

- `product.original`：原商品仍为指定独立层，原文件/解码尺寸与视图可核对。
- `product.features`：逐条列出本次选定的形状、颜色、表面、型号等相关事实；可视特征逐项检查，非视觉事实不能通过图像假验证。
- `product.packagingText`：包装上的实际文字与已确认 packagingText 对照。未知/不可见清楚记录；只有原资料明确 none 且原图确实没有包装文字时，才允许有具体理由的 not_applicable。
- `copy.literal`：每条外置文案逐字符确认，并检查引用事实/营销性质；不因它有来源就自动pass。
- `brand.rules`：只在选择 Brand 时检查真实Logo/字体/颜色/禁用规则；未选择 Brand 可明确not_applicable，不能显示“品牌认证通过”。
- `composition`：产品可见、无裁切遮挡、背景未产生第二个假商品/伪文字、外置文字不被裁切、逐尺寸可读与尺寸正确。

每条 `{key, state:pass|fail|unknown|not_applicable, visibility:visible|not_visible|not_visual, reason}`。开始没有答案；已知可见的受保护项禁止N/A，未知不自动变成pass，源确实none/未选Brand等有限规则才允许N/A。所有引用键服务器从冻结Source/Plan生成，不能客户端少交一条就算完成。

“我已按原图逐项核对”明确确认是写入必要条件。任何相关设计修改、候选 generation替换、源撤回、Brand pin变化、实际渲染/font变化，都让旧 review有效性失效；保留旧人工记录。无关商品 U2、未消费Brief事实或其他背景候选变化不应误伤 U1 当前结果。写操作锁定所需依赖并CAS，GET readiness只计算、不写历史状态。

## 8. 渲染、PNG与源 ZIP

### 8.1 首批必须补的真实能力

推荐补一个**固定画板合成 profile**，保留既有 design image/text/rect 的数据与命令，不新造第二套画板对象：

1. 从冻结画板及原件生成明确 `RenderPlanV1`，列出图层次序、实际资产SHA、方向、几何、字体文件与hash、字形覆盖检查、文本布局规则、rendererVersion与渲染环境identity。
2. 最终 PNG 来自同一固定 renderer产生的可审看预览字节；最终登记时复读实际字节、解码规格并计算PNG SHA。不能把普通浏览器upload当服务端复现证明。
3. 推荐抽出既有 `renderArtboard/artboardTextLayout` 成共享、可确定输入的渲染模块，在受控本地渲染 Activity内执行（固定浏览器/字体，禁外网、资产仅由授权绑定注入），产品预览也读取这份结果。新增运行时依赖与镜像体积是实在工作项，Root需审后实现。**本合同尚未声称该 Activity 已存在。** 不另造Go文字排版后声称与Canvas完全一致，也不滥用现有字幕ASS渲染器。
4. 渲染 Activity 是本地任务、无provider；沿既有Temporal/job恢复与对象存储，不增加scheduler。重复同renderId/同plan只拿原结果；同ID异义拒绝，失败不登记成功文件。
5. 固定部署字体无法满足文字时明确阻断或由作者改为已支持的固定字体；不静默fallback。品牌字体许可声明保留，不替用户判断许可证。输出包是否附带字体遵循已有许可/分发约束，不自动复制整台机器字体。

原文件SHA和渲染inputDigest分别保存。商品图层opacity1、rotation0、完整源范围、等比缩放、无滤镜/生成替换；原图区域不能被后续text/Logo/rect遮挡。整幅透明层按实际alpha合成。`pixelExact=true`仅用于1:1且实际可比的不透明像素集合；否则出具 `originalBytesPreserved=true, placement=deterministic-scaled` 等真实事实，不出全像素相等证明。

原图几何标识保存在方法 RenderPlan/绑定清单中，首批不必向通用层 allowlist添加productRef。通用编辑可以改变图层，但下次方法核验/导出将明确失效；不能伪称通用编辑器已经具备类似brandRef的全局禁止修改守卫。

### 8.2 固定包

`PackageV1{name,version,sourceDigest,planDigest,entries[],digest}`只是领域清单，不是文件已经发布。entry绑定实际 designRevision、renderId/inputDigest、PNG资产/hash/bytes/dimensions、有效reviewId和源包路径。

prepare先冻结已审设计与依赖闭包；通过既有ZIP writer生成真正可导入的 `project.orafo.json`、原商品图、所选背景、实际Brand资产、可编辑文字/图层、使用的产品资料来源及检查清单。包内容确认页列出实际包含项，不隐式把整个项目的无关剧本、其他商品或私人资料放进去。未知跨项目依赖、无法闭合的品牌映射、缺资产、SHA不符阻断；不偷换为另一个“看起来一样”的文件。

register只有在 S份PNG + 真实源ZIP全部存在、解码/SHA/CRC/清单绑定通过，且全部当前检查有效时才接受；随后产生不可变包回执与下载入口。源码ZIP需独立导入到新项目后可以打开、编辑一层、保存/撤销，无provider生成。PNG和ZIP来自同一冻结设计版本，不能下载时读取当前画板偷偷变化。

修改后保留旧包，产生新版本；旧包仍是当时的原件，不显示为当前新稿已通过。发布回执未知时只查询原包操作，accepted但本机保存失败提供查询/补存原记录，不再打包一份。

## 9. 拟接入点与最小阶段

第一交付只做纯合同与领域验证（不公开注册）：`internal/domain/product_visual_{source,plan,review,package}.go`、strict JSON和针对负例测试。本目录机器可读模型用于Root审阅，不复制成可调用假API。

批准后实施顺序：

1. **Source + Plan**：新 data resolver复用entity details/Brief/Brand/asset verifier；read-only source/plan preview；真实字段、未知事实、像素模式、预算与完整JSON wire。此时不声称可执行完整G04。
2. **Run + receipt + editable design**：新 harness薄适配，复用原生产Run和protected-background编辑；严格逐槽generation和真实准入；060事务元数据；原语组合完整回执。完成四真实候选与一处背景局部修改/文字编辑才覆盖P03制作部分。
3. **Render + review + package**：共享固定画板 renderer、本地Activity、逐尺寸人工检查、真实PNG与依赖闭包ZIP；独立导入。该阶段完成才允许公开为可运行核心方法。

拟路由命名 `.../product-visuals/source-preview`、`.../plan-preview`、创建/GET Invocation、按原IDGET admissions/actions、原包GET/download。具体HTTP路径/响应枚举在真实实现+wire后锁定；UI不依据本草案猜路由。权限延用当前项目read/edit与方法安装grant，GET历史权限和当前写权限分开。

共享影响点仅在实现批准后做精确diff：data command dispatch/事务校验、harness recipe/Attempt source fence、HTTP/OpenAPI注册、archive依赖闭包与source import恢复。普通ProductCardRecipe版本、Generic Run、现有BrandLayer语义、Film/G01/G02/G03均不改写。

## 10. 必须通过的验证

### 纯模型 / 实际PG与HTTP

- 所有未知/重复键、null、超长文案/非有限值、错scope/伪来源/非product/未确认/撤回/跨产品detail拒绝；字段key固定且未知不补值。
- identity+variant+确认决定+原asset逐项pin；只修改U2或未消费事实不误伤U1；修改已消费字段/Brand/source在preview后apply前被阻断。
- 四方向+两redo+三尺寸预算严格6图片/6外部操作/6000运行时token上限；同槽并发重做只一个generation，超额度拒绝，unknown不走新POST。image.generate和image.edit能力分别检查，无编辑能力不假受理。
- 1024源背景与三最终尺寸区分；不透明source只能完整矩形；单纯有alpha不能自动确认抠图；one-to-one过大拒绝，contain只声明缩放；产品正文、原图、包装文字未进入provider mock请求。
- 掉POST回执→GET exact original；not_found explicit sameID retry；特殊 `<>&`/中文/换行 Go canonical golden；accepted本机失败；同ID跨入口防重；临时lease/503不持久拒绝；原拒绝和legacy不伪补。
- compose/update完整changes，undo修订护栏与ABA；只改U1画板不碰U2；Brand原语合法性保持；普通画板后续编辑使当前review失效、旧receipt保留。

### 原模型 / 本地媒体 / Temporal

- 本地mock HTTP真实请求断言一张、无商品图输入、正确原Operation恢复；真实Temporal重启/晚到Activity不追加外部调用，cancel与Attempt竞争沿既有锁保障。
- 真实PNG读取与受控renderer固定输入；1:1 opaque逐像素、透明混合、缩放不能假报equal、EXIF、错尺寸、缺字体、遮挡与源SHA篡改负例。
- 每一项未回答/unknown/错误N/A都不能假过；Review只针对实际PNG，改一处文案/设计/字体使其失效。
- 真正源ZIP解包CRC+SHA+依赖闭包；缺文件/同名冲突/变更asset阻断；独立导入编辑+撤销；不包含未列出的U2素材。

### 后续由Root安排的真实用户验收

四候选实际生成→明确选一张→背景蒙版局部修改一次（商品原层不动）→改外置文案→三尺寸逐项人工核对→下载PNG+源包→新项目独立导入/编辑/撤销。UI各页/控件先生成设计图并自审、Root逐张审；已批输入/方向图仅覆盖起点，不等于剩余状态和流程已经通过。

## 11. 评审决定点

请求Root评审的是本领域边界和实施次序：固定一个商品；以确认资料为事实；AI仅背景；4候选验收；有限共用redo；三尺寸；方法侧失效核验而非新增通用productRef；固定受控Canvas渲染器是公开包前的必要补项。渲染运行时方案若Root选择另一路径，必须单独修订第8节并补等价证明，不能在实现时默默降低为客户端自证。

无生产源修改、无migration运行、无公开注册、无真实provider请求、无live/formal操作。060未创建，本批也不把PF11全矩阵或整个产品需求标为完成。
