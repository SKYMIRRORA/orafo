# G03 角色资产包 · 页面与控件合同草案 v1

状态：设计稿，未实现。2026-10-05。B 编制，等待 Root 逐张审图；接口路由、持久化回执、运行投影、包发布及复用最终 DTO 尚未交付，不自行推定。

## 依据和固定边界

- Root 已审 `identity-review-desktop-v1.png`、`consistency-review-desktop-v3.png`，保留各旧图和退回理由。
- `evidence/character-package-20261005-v1/contract-v1.json` 六组流程；C 的未封纯域模型 `character_method_source.go` / `character_method_plan.go` / `character_method_review.go` 为字段依据。
- 本次读到的三文件 SHA256 依次为 `c5cb0a8f9fab00c339ee96197346d469fd9b2904f2da88bce840d399223499a0`、`e124324150403592977eb0d0c71490217ed06c83c3f8af049a5077eddeb74ab3`、`610e77defa193710e05802b390f845583d5f3db17a7079e2e13d0ac327fedfea`。这些是观测版本，不代表后端封件。
- 遵循 `design/libtv-oiioii-reference-20260922.md` 的内容优先、窄导航、炭黑背景和单一薄荷强调。公开参考的设计风格不代表已经进入第三方私有编辑器。
- 图片中的刺猬邮差、项目名、图像和文本是设计样例。没有真实 wire 的百分比、耗时、金额、色分、一致性分数、发布成功或文件数一律不画。
- 六个真实阶段映射现有四组 UI：①识别特征(identity)；②选择方向(direction)；③制作视图(view-plan / images)；④检查与登记(consistency / package)。分组导航不另建真相或推断已完成。

## 全局交互与版式

- 延用 ORAFO 项目/制作方法入口与原任务、来源和操作历史。显示项目、角色、已固定版本；账号、分支变化立即使本页写操作停用，保留原草稿与原操作身份。
- 正文至少 15px，辅助文字至少 13px；主要文字 `#F2F4F6`，辅助文字 `#ABB3BE`，底色 `#101214/#171A1D`。待实现时实际浏览器检验 AA、200% 缩放和 44px 最小点击区，图片本身不作为合规证明。
- 桌面以作品/表单为主，最多一个当前主操作；手机单列，分段呈现原件与表单，48px 控件，粘底动作须预留滚动底部空间。SHA 与长来源可折行/复制，不靠横向滚动才能恢复。
- 开合来源、查看原图、切换候选仅只读；任何选择/确认/重做/登记必须明确区分本地草稿与服务器已接收。未收到回执不得推断成功。
- 新流程草稿保存不得依赖离开页面才发生。本地保存失败显示可见错误，不假称草稿已保存；已接收但本地记录失败须保留原回执并提供查询/补存。具体 journal/schema 等最终接口。
- 不画不存在的回执枚举。界面语义可说“结果待核实/原操作已接收/未找到原操作”，最终严格绑定真实类型，不把一次 404 等同从未准入。

## 1. 输入、空状态与识别特征

| 控件 | 实际依据 / 行为 |
|---|---|
| 角色原件选择 | 现有项目和分支内 `character` 实体，显示 title + revision；不是创建新人物的隐藏快捷方式。暂无角色时显示空状态与返回角色素材入口，尚不能继续。 |
| 原始描述 | Source.description，1–4000 Unicode 字符，原始描述可见并可本地编辑；不以旧目标正文充当已确认身份。 |
| 来源性质 | Source.sourceNature `recorded / creative / unspecified`，人类文案“已有记载 / 创作设定 / 尚未说明”。输入期可未说明；确认身份前须明确来源性质和 sourceNote。 |
| 身份参考 | 可选一张实际 confirmed + fixed + identity 绑定，显示实际原图、来源和版本；Take/Asset/hash/尺寸由后端实际解析。未提供参考仍可继续；已声明绑定失效或读不到原图时必须显式修复/重新选定，不能静默变为无图。 |
| 查看原图 | 实际解码原图；加载失败不算看过。输入图约束 PNG/JPEG、<10,000,000 bytes、实际面积≤16,777,216px；没有新上传 API 时只用已有素材选择。 |
| 三个身份字段 | 固定 `distinctiveTraits / bodyDescription / identityDescription`，分别“识别特征 / 体貌说明 / 身份说明”；每项 `known / unknown / none` 与 value。未知不能生成已知事实，明确无也不是空字符串。 |
| 来源说明 | 原 `DetailBody.sourceNote`；人工说明事实/创作来源，确认前必填。原始未说明不被模型自动补为已确认。 |
| 服装/表情/姿态 | 与固定身份分开，仅在真实状态 DTO 支持后接控件。Root 首张图“道具”是版式示例，不新增持久化字段；纯域模型未定义的状态编辑不先实现。 |
| 可选模型草拟 | 消耗明确 identityProposalTokens 与一次 provider operation；只产建议，保持未确认。当前输入图不放未接通的生成按钮。 |
| 人工确认 | 初始 unchecked，绑定实际编辑后的身份原件与来源；保存/确认顺序复用既有 entityDetails。返回修改导致受影响计划/检查失效，不能继承原确认勾选。 |

## 2. 方向比较与固定基准

- 用户声明 1–3 个 `Direction{id,title,instructions}`。title 1–100 字，instructions 1–600 字；增/删草稿方向在预算预览同步反映，运行后不得静默改已固定请求。
- 比较页并排实际候选，手机逐张切换并保留名称/差异说明。每张可查看原图；不放机器评分、推荐星标或默认选中。
- “作为本次方向”必须由用户明确选择实际 decoded image；固定 `sourceDigest + identityVersion/contentHash + candidate pins + selectionId/selectedBy`。未成功取得原图不得确认。
- 1–3 方向控制与执行按钮分开；数量/进度由真实投影计算。按钮不能承诺未知运行接口已经存在。
- 更换基准是显式行为，旧图/历史保留，下游未封检查需重新核对；不能把新缩略图替换进旧回执。

## 3. 稳定图槽、计划与预算

| 控件 | 行为 |
|---|---|
| 基础图槽列表 | 5–12 槽，每槽稳定 key；至少正面/侧面/背面各一，加至少一表情和一姿态。每个 title/intent/protectedTraits 必填。 |
| 新增表情 / 姿态 | 仅增加声明类型；满 12 停用并说明上限；三必需转面不出现删除成功假象。 |
| 编辑 / 调整顺序 | 草稿阶段可编辑；顺序改变不更换稳定 slot ID。表单真实区分“画什么(intent)”和“保持什么(protectedTraits)”。 |
| 尺寸 | 只读 1024×1024；无未实现的任意尺寸选择。 |
| 重做预留 | maxRedoImages 0–12，明确预留不是自动重试次数。 |
| 预算明细 | directionImages + requiredViewImages + redoImages = totalImages；providerOperations 再加可选身份草拟一次。总图片/调用/输出 token/本地操作/时长各自独立上限。 |
| 数字样例 | 2 个方向 + 5 个视图 + 2 次重做预留 = 9 张图片；未选身份草拟时 9 次 provider 操作。展示“额度上限，不代表已花费”，不编造价格或令牌用量。 |
| 计划确认 | 用户检查范围与预算后明确提交。预算不足阻塞、原草稿保留；不能自动增加上限或删图满足条件。 |

## 4. 逐图制作、恢复与局部重做

- 一个槽的一代对应一个原 operation。列表把当前候选、运行结果和人审结果分开，不以生成完成等同一致性通过。
- 待核实/丢失响应只提供“查询原操作”；刷新沿同一 operation，未知期间不显示可点击“重新生成”。实际后端 terminal/unknown 枚举就绪后映射，不根据计时器推断。
- 已明确失败或已知候选不合意的局部重做需要原槽、原代次、明确说明和新代次，检查剩余 maxRedoImages；其余已接受槽不重发、不清除旧原图/检查历史。
- 人工拒绝须绑定当前图原件和具体检查理由；“继续检查”不是接受。可单独查看已拒绝图与旧代次。
- 权限撤销、源/基准/计划变化、未知的外部尝试均有显著停用说明。查询是否可继续依实际读权限，不把失去写权限等同丢弃原回执。

## 5. 人工一致性检查

六项固定键与标签：identity.distinctiveTraits 识别特征；identity.bodyDescription 体貌比例；identity.identityDescription 身份说明；direction.visualLanguage 方向语言；view.intent 本图要求；continuity 跨图连续性。

- 每项均须人类选择 state 与具体 reason；初始 neutral 未回答。通用状态 `pass / fail / unknown / not_applicable`，可见性 `visible / not_visible / not_visual / undeclared`。
- 已知且可见的识别特征/体貌不能 N/A；确实不可见才可给具体理由。身份说明可以非视觉可验证，须明确可见性与原因。
- 原身份 unknown/none 字段不能改成“已验证符合”；只能保留原记录，使用 undeclared + not_applicable 并说明。UI 不让此操作改写身份内容。
- 方向语言、本图要求、连续性永不可 N/A。任何 fail/unknown 都不能接受；rejected 仍需完整六项说明。N/A 理由至少四 Unicode 字符，其余 reason 也非空（≤1000）。
- 原图与基准必须真实可见；确认勾选不可预选。当前选中行与历史已接受标记独立，保持 Root v3 审图要求。
- 回执绑定 identityVersion/contentHash、baseline、source/plan digest、slot/generation/operation、Take/Asset/hash/尺寸。任一变更就显示“需要重新核对”，比历史已接受更显眼。
- 数量仅说明覆盖“已核对 n / N”，不得变成“n% 一致”。固定槽全部实际接受后才可进入登记。

## 6. 名称、固定版本、真实清单与复用

- Package.name 1–100 字；version 为三段非负数字 semver（每段≤6位，不含 prerelease）。不是“最新版”可变链接。
- 纯 manifest 已具备 source、固定 baseline、每个 slot/candidate/review 和 digest。每个图片 path 由槽 key 与真实 MIME 产生 `images/<key>.png|jpg`，界面不让任意输入路径。
- 必须每槽不同 Take、SHA、operation、review，不能同图复制凑数；不得将方向基准当成所需视图。
- 清单页展示每张实际原图、用途、固定代次、人工检查、尺寸、bytes、SHA 可展开。没有真实 wire 的示例图不配假 SHA/bytes。
- **当前模型只生成 manifest，不代表真实 ZIP 已发布。** 设计图的“登记”展示最终流程意图；Root 要求工程进度只记稿件元数据，不进入产品文案。产品显示“待登记”，登记取得真实包回执后才可下载，不出现假成功或假 ZIP 大小。下载控件待实际 archive 回执/权限/CRC/SHA 验证合同就绪再激活。
- 固定引用复用方案须选目标对象与实际固定 image + DetailPin，通过既有引用命令完整预览/确认。读取旧版本明确标记，不自动换 latest。现阶段设计为控件草案，不声称已有新端点。

## 7. 错误状态矩阵

| 状态 | 可见处理 | 禁止 |
|---|---|---|
| 无角色 / 描述空 | 明确输入需求，回现有角色入口/保留草稿 | 假创建角色或生成示例充数 |
| 可选参考未提供 | 说明将仅使用文字与已确认身份 | 把可选项当必填 |
| 声明参考缺失/无权限/字节变 | 停用确认，查询或显式重新选定 | 静默丢引用继续 |
| 身份/方向/图代次变更 | 当前失效醒目，原接受回执只读保留 | 用历史 accepted 给当前标绿 |
| 响应丢失 | 保存原身份、只 GET 原操作 | 自动重复生成或新 ID |
| 权限变化 | 停用写，保留原记录，能读才查询 | 切账号继承另一人的草稿 |
| 预算不够 | 明细指向超限项，修改新草稿 | 自动提高预算或删必需槽 |
| 本地存储失败 | 显示未保存；若服务器已接受保留回执 | 误称服务端失败并重发 |
| 原图加载失败 | 重试读取，不允许宣称看过 | 只见占位图也可人审确认 |

## 8. 图片计划与后续门禁

沿用 Root 的身份桌面和一致性桌面 v3，新增：输入桌面；输入空/缺参考状态；方向对比；计划预算；逐图进度/局部重做；命名清单；固定引用复用；手机身份；手机一致性；失效/权限/未知状态。

每幅生成后由 B 实际看图，记录正确/需修/实现限制并保留失败版本。Root 逐张批准后仍须等 C 的真实 wire 与冻结 backend 才能实现。图片不会充当测试或发布证明。

## 9. 后端来源检查点与最新输入约束（设计期间增补）

- C 已封 source-only 检查点 `evidence/character-package-20261005-v1/source-owned-v1/handoff.json`，SHA `486078d647c97be8f7fa39abf412777a51775965e0803a69c7c5d06dd2d130ba`。实际 wire `source-pg-v3/wire/actual-source-preview.json` SHA `1191624ca77b136182cf43730394b6ea5a2c2fb73f00f5fb40749eb0f09b0533` 已阅读。
- 唯一已冻结新接口是只读 `POST /api/v1/projects/{projectID}/character-methods/source-preview`，需要 CSRF。请求为 schemaVersion、branchId、entityId、expectedRevision、description、sourceNature，可选 identityVersionId、reference{bindingId,expectedRevision}。响应包含真实 source/sourceDigest/byteChecks/identityConfirmed；已保存并不自动等于已确认。无引用与声明引用失效要区别处理。
- `CharacterMethodInputV1` 最新纯模型要求首次准入前已经收集 directions、slots、identityProposalTokens、maxRedoImages、size、budget、maxConcurrent。**四组阶段导航是执行与人审的分组，不允许先提交不完整请求，执行到后面再暗中补图槽或提高预算。** 首次本地草稿向导收集完整范围并预览；对应 `initial-plan-desktop-v1`。运行后查看/编辑草稿不是改写冻结输入。
- maxConcurrent 1–3，新增“同时制作上限”控件，默认本地草稿可为 1；不会提高总预算。已经有确认身份时 identityProposalTokens 必须为 0，不能再草拟覆盖原身份。
- 新 cost 包含 localOperations 与 identityActions/candidateRegistrations/viewReviews/redoRequests/stageActions。显示后端实际 cost，不把图中本地操作上限 32 当成真实使用量或所需量。C 的示例 2 方向＋5 图槽＋2 重做＋身份提案，对应 9 图、10 次外部操作和 24 次本地动作；没有实际 wire 的细分不在图中编造消费记录。
- 当前新增输入/预算文件仍处于 C 的运行集成工作中：本次观测 input.go SHA `f3abcdb765822001239be49e8c0b64b8040c331431fcd6fbd22ffa4a28645214`、plan.go SHA `1870651f504e3bcfe85f51ecfbf264ec2390e23263a39904428fd86df0d32024`，不当作最终封件。
- Root 已审第一批 10 图中的 9 幅；手机一致性 v2 因预选“可见”退回，v3 取消全部可见性答案后已获 Root 审图通过。实施时中性字段标签使用“可见性”；未回答时判断与理由分支不展开。所有画面中的光影/渐变不覆盖现有 flat surfaces 主题。
- Root 补充实施要求：运行后方向数量/列表冻结；首末移动按钮按边界禁用；未知操作对其他槽的门控依真实后端范围；样例图、日期、版本等不得硬编码。首次输入以外的执行/人审/发布/复用路由与回执仍等待 C。
