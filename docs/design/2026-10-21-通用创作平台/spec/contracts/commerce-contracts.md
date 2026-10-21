# 商品、图像、版式与变体命令合同

本页归属通用创作平台现行需求 **R-1021-13**。`commerce-operations.schema.json` 的 `/r11/` 标识保留初稿身份，避免只因需求编号更正而改变合同地址；它不是远程可调用接口。本轮状态为**只定规则**。

这份合同把 [02 商品与图层开发规格](../02-商品与图层开发规格.md) 中的请求载荷拆到可校验字段，补上可重复执行的正反例。它独立于现有 core13 合同，不扩展旧生成 profile、旧 renderer 或普通成片入口，也没有创建 API、迁移、报价、模型调用或真实商品资料。

## 1. 文件与校验边界

| 文件 | 作用 |
| --- | --- |
| `commerce-operations.schema.json` | Draft 2020-12，自包含 `$defs`，所有 `$ref` 均为文件内部引用；按 operation 判别完整公共命令 |
| `commerce-cases.json` | 合成完整命令，统一 `expected.stage=schema`，正例与反例逐项给出结构预期 |
| 本页 | 来源映射、初稿冲突、显式补充及仍须服务端实现的规则 |

`$schema` 和 `$id` 是标识符；验证不访问其网络地址。公共信封、载荷、Ref、图层、约束、补丁等对象均 `additionalProperties:false`。两个动态字典也闭合：CAS 键通过限定的 `patternProperties`，CSV 映射键通过列名规则、映射值通过可写目的字段规则，不能借字典写任意对象。

结构通过只说明“这份请求符合合同形状”。它不能证明账号有权限、资料真实、依赖最新、报价有效、资金已批准或候选可采用。反例里的“越权”是拒绝客户端携带服务端权威字段；跨租户、过期引用等需要数据库及权限上下文的实际越权仍属语义守卫。

## 2. 公共信封与并发

每个 operation 必须且只允许以下六项：

| 字段 | 合同 |
| --- | --- |
| `schemaVersion` | 固定 `orafo.creative.command/1`，与内部载荷版本分开 |
| `operation` | 本页列明的 25 个精确值之一 |
| `commandId` | UUID；服务端用于原命令重放，不能用新 ID 代替未知命令 |
| `scope` | `workspaceId/projectId/branchId` 三个 UUID，全填；真实归属与访问权限由服务端核对 |
| `expectedRevisions` | 键为 `对象命名空间:UUID`；值为整数 1–9007199254740991；最多 1024 项，允许空字典 |
| `payload` | 对应 operation 的闭合载荷，内部版本为 1；布局创建、补丁、换规格为 2 |

`actor`、`actorId`、审批状态、账本结算和客户端声称的执行状态均不属于该信封。身份由服务端从认证会话注入，不能放到 payload 绕过。

**不使用 revision=0 哨兵。** 新建对象尚无修订，不能放进 CAS 向量；以 commandId 的幂等记录、拟分配 ID 的唯一性和服务端“不存在”检查处理创建。已有父对象、读入资料、模板、输入引用须列入实际读写闭包的 CAS 集合。Schema 能检查每一项的形状和下限，不能推导完整闭包，也不能判定客户端漏填了哪个引用。

CAS 键里的命名空间是适配层对象注册名，例如 `product:<id>`；它不等同于 `Ref.kind=product-facts`。适配器须固定二者映射并核实 id/revision/scope，不能凭字符串前缀认定对象合法。所有 Ref 的 `revision` 同样从 1 开始，`kind` 在每个使用位置收窄。

## 3. 精确 operation 覆盖

来源标签：“请求例”表示原规格有完整或省略公共字段的请求 JSON；“命令说明”表示原规格写明命令/流程，但没有完整请求；“本次拟议补充”表示本合同首次明确名称与请求，尚待模块注册决定。来源标签不表示接口已经存在。

| 模块 | operation | 主要载荷 | 来源 |
| --- | --- | --- | --- |
| M03 | `commerce.subject.view.add` | subjectRef、原媒体摘要、viewKind、allowedRoles、region | 请求例 |
| M03 | `commerce.subject.reference.bind` | targetRef、subject-view sourceRef、role、required、preserve、priority | 请求例 |
| M03 | `commerce.subject.reference.replace` | bindingId、newSourceRef、reason | 请求例 |
| M03 | `commerce.subject.reference.remove` | bindingId、reason | 命令说明 |
| M04 | `commerce.catalog.previewImport` | 原文件、encoding、delimiter、mapping、SKU规范化策略 | 请求例 |
| M04 | `commerce.catalog.commitImport` | previewId、digest、逐行 create/update/skip 决策 | 命令说明 |
| M04 | `commerce.product.freezeFacts` | productId、sourceDraftRevision、requiredFields、factDecisions | 两处请求例 |
| M04 | `commerce.offer.revise` | amount/currency、用途/价格种类、SKU、条件、时效、地区、证据 | 请求例 |
| M04 | `commerce.claim.recordReview` | claimId、decision、核对过的证据、适用SKU、reason | 请求例 |
| M04 | `commerce.brand.pin` | pinId、brandRef、reason | 请求例 |
| M09 | `commerce.image.mask.save` | maskId、原图摘要、坐标/语义、polygon、两组变换矩阵 | 请求例 |
| M09 | `commerce.image.edit.prepare` | target/subject/source、三路线、操作、蒙版、提示、能力引用、候选上限 | 请求例 |
| M09 | `commerce.image.edit.confirm` | preparedRef、quoteToken、manifestDigest | 请求例 |
| M10 | `commerce.layout.create` | layoutId、canvas、rendererRef、typed layers、typed constraints | 请求例 |
| M10 | `commerce.layout.patch` | layoutId、typed replace operations、reason | 请求例 |
| M10 | `commerce.layout.planResize` | sourceRef、targetSpecs、templateRef、allowGeneratedExpansion | 请求例 |
| M10 | `commerce.layout.acceptResize` | proposalRef、digest、selectedKeys | 请求例 |
| M19 | `commerce.variants.preview` | templateRef、fact/creative/delivery axes、排除表达式、限制 | 请求例 |
| M19 | `commerce.variants.freeze` | planId、previewRef、previewDigest、选中组合键 | 请求例 |
| M19 | `commerce.variants.prepareBatch` | planRef、itemIds、共享候选复用决策、请求并发数 | 请求例 |
| M19 | `commerce.variants.confirmBatch` | preparedRef、quoteToken、manifestDigest | 命令说明 |
| M19 | `commerce.variants.prepareRework` | planRef、findingRef、targetGroupId、消费者策略、选中项、reason | 请求例 |
| M10 | `commerce.template.save` | templateId、sourceLayoutRef、typed variables/constraints、reason | 本次拟议补充 |
| M19 | `commerce.variants.overrideItem` | itemRef、baseTemplateRef、typed layer patches、reason | 本次拟议补充 |
| M19 | `commerce.variants.mergeTemplate` | planRef、base/incomingTemplateRef、itemIds、three-way-preview | 本次拟议补充 |

原规格共 20 段请求 JSON、19 个不同 operation；本合同保留两段 freezeFacts 的不同载荷。额外三个命令说明和三个拟议补充形成 25 个分支。响应 JSON、数据库对象快照、工作单元状态以及原有 `command.undo` 不混入本文件的命令用例，也没有被声明为这 25 个接口的实现。

## 4. 事实、Offer 与 Claim 的具体约束

`factDecisions` 每项强制 key、valueType、value、knowledge、sourceRefs。`valueType` 只有 text/decimal/quantity/enum/bool/set；known 必有至少一条 SourceAnchor，value 按枚举分支核型，不能把对象随意塞进 text。unknown/conflicting 必须 value=null，conflicting 至少两个来源。quantity 固定 `{decimal,unit}`，小数用非负十进制字符串。虽然基础 `value` 声明留给条件分支决定类型，但所有 knowledge 值都被 `allOf` 穷尽，实际没有任意值逃逸分支。

命令提交的是资料决策，确认记录、factDigest、最终事实修订由服务端生成或核实。客户端不得发送 `approved:true` 或伪造 `confirmationRef`。已有草稿可以使用空 `factDecisions` 申请冻结；服务端仍须逐字段检查草稿、requiredFields、证据、确认和冲突，不能因为空数组通过结构校验就产生事实。

Offer 用途与计价种类分别声明：

| 判别 | 结构规则 |
| --- | --- |
| `offerPurpose` | base_price / promo / discount，必填，不从文案猜测 |
| `priceKind` | unit / starting / bundle / conditional，必填；conditional 要求 conditions 至少一项 |
| `validityMode=fixed_window` | validUntil 必须是有时区的日期时间字符串 |
| `validityMode=open_ended` | 只允许 base_price；validUntil 必须显式 null |
| `offerPurpose=promo/discount` | 只允许 fixed_window |
| `amount/currency` | amount 是非负十进制字符串；currency 为三个大写字母，拒绝浮点钱数和“$” |

日历合法性以启用 FormatChecker 的验证为准；结束晚于开始、币种真实存在及其精度、地区可用性、Offer有效期覆盖 dispatch/delivery 等由语义守卫执行。当前地区字符串首版只接受国家/分区代码形式；原规格允许的“项目定义范围”还需要显式 namespace 与注册合同，不能把任意名称当地区通过。

Claim review 只有 supported/unsupported/inconclusive 决策，证据列表和适用SKU均非空；不能写 `verified:true`。证据存在不等于证据支持主张，真实核对权限、证据可读性、主张/条件/时效及适用商品一致性仍必须服务端核。Claim 创建、修改、条件/时效的完整 typed 请求尚未在原文给出，不在本轮假造为已齐合同。

## 5. 图片、蒙版、布局与变量

媒体只接受 `{assetId,sha256}`，不接受临时 URL。摘要为 64 位小写十六进制；实际字节、资产权限、文件格式和摘要相符性仍须读取原文件验证。

蒙版固定 `source-normalized-pixels` 与 `editable-white`，本版只有 polygon，每点恰为两个 number，3–4096 个点；`sourceToProxy/proxyToCss` 各为 9 个 number。这里的坐标是规范化方向后的原图像素空间，示例 `[100,100]` 不表示 0–1。原图尺寸内裁切、有限矩阵/可逆性、自交规则和反算精度须图像守卫核对。

`LOCK_PIXELS` 在结构上限为 background 操作且要求 product-facts subjectRef；inpaint 在所有路线均要求 image-mask Ref。Schema 无法检查真实 provider 请求是否泄露商品字节，不能代替原 profile“背景模型不接商品/文案、合成引用原件”的请求审计。RESTRICTED_EDIT/RECONSTRUCT 可用操作仍受 capability/profile 核验，写对枚举不授予能力。

布局首版 canvas 为 1–4320 整数像素，sRGB、#RRGGBB；1–64 层，只接受 image/text/rect。image 使用原媒体；text 使用实际 fontRef、字号、行高、颜色、方向、对齐、overflow，文本 1–120 字符；rect 使用 typed fill。圆角、任意 CSS、远程 URL、group/vector 和服务端检查状态不接收。64/4320 等是本合同建议上限，旧 profile 的最少层数、真实字号/字体或输出尺寸限制可更严格，不能据此扩能力。

七类约束 anchor/minVisible/clearSpace/maxLines/minFont/safeArea/aspectLock 各有独立 value 对象；必须按 type 匹配，不能用 maxLines 的值冒充 anchor。是否引用现有图层、safeArea 是否越界、minFont 是否大于实际字号、可见区是否精确可测，都需要布局和检查器解释。

图层补丁只接受白名单字段的 `replace`，路径与值类型一一对应；不能给 `/checkState`、任意样式路径或原型路径写值。服务端还须核 layer 是否存在、type 是否允许目标字段、锁与事实绑定能否改，以及整批补丁是否原子成功。模板变量只接 quantity/money/exactText/imageRef，绑定固定来源 Ref、注册字段路径、formatterRef；不接 JS、字符串插值代码或客户端计算的事实值。

## 6. 变体、共享返工与覆盖

变体轴最多 8 个，每轴最多 100 个值；kind 为 fact/creative/delivery。fact 的每个值必须为 product-facts 引用，`key=sku` 必须 fact；不能用“蓝色” literal 伪造一个 SKU。其他轴的 typed literal 仍由轴注册表解释，delivery 的尺寸对象有明确 key/width/height。axis key/value id 唯一、引用归属、组合有效性与实际笛卡尔积计数须语义层核。

排除条件仅 eq/in/and/or typed 树；不接受 eval。语义解释器仍须设递归深度/总节点限制，验证轴存在和值属于该轴。本轮结构没有把“所有组合已展开并且在预算内”当可验证事实。

prepareBatch 只声明请求并发上限、选项及候选复用意图，不接受 held/settled/cost 状态。共享组能否跨SKU/画幅复用、候选是否已采用、裁切/照明适用证据、distinct operation 报价及共享只预留一次，都要原执行链核对。confirm 只提交 preparedRef/token/digest，金额和审批来源不能由客户端补写。

prepareRework 限为 fork-selected 或 replace-shared，且 selectedItemIds 非空且不重复。finding 与 targetGroupId 的关系、完整消费者集合、unknown 原任务不能重派、各代次不可变及新报价，均不是 Schema 能证明的规则。

overrideItem 保存 item 与 baseTemplate 的 typed 补丁意图。mergeTemplate 固定 three-way-preview，不提供覆盖冲突或 last-write-wins 开关；base/incoming/current 三方字段比较、来源Ref变更引发重新检查、同字段冲突与整事务拒绝继续由模块规格决定。当前合同只定义合并预览请求，尚未定义逐项冲突解决/接受合并的完整命令与响应。

## 7. 原稿对齐与明确待修项

以下问题不通过删掉正文规则处理；用例采用显式修正后的请求，主规格由整合者同步。

| 原稿差异 | 本合同处理 | 后续要求 |
| --- | --- | --- |
| mask/layout/pin/plan 等新对象示例将 revision=0 放进 CAS | 删除新对象 CAS 项，所有已有项 >=1 | 原稿示例同步；服务端以幂等与唯一性核创建 |
| Offer 请求例缺 validityMode，细则已要求必填 | 正例补 fixed_window | 原稿示例同步，不自动补生产请求 |
| 细则提 promo/discount/base_price，但原字段只有 priceKind | 增加独立 offerPurpose，正例为 promo；保留原 priceKind=unit | 原稿字段表和例子同步，用途与计价维度分开 |
| 公共信封在模块例子中省略 | 用例补 schemaVersion/commandId/scope；保留原业务 payload 及已有 CAS | 生产请求须完整；模块阅读例可明确注明省略 |
| 模板保存、override、三方合并有规则但缺精确请求 | 增加本页标明的三个拟议 operation | 模块命令注册/错误/响应/落点仍待评审，不冒充已有端点 |
| 项目自定义地区范围、RGBA/其他图层能力未定 profile | 首版收窄为国家/分区代码、sRGB #RRGGBB、三种图层 | 另立有版本扩展；不能宽放任意字符串/对象 |

CSV preview 的列名是可控动态字典，目标只可 skuCode/displayName/familyCode/facts.* /packagingText.*。实际表头、列存在、重复映射、SKU唯一性、重复行与差异定位由导入器核。commit 的 update 行在结构上必须带 existingSkuRef；create/skip 是否引用了不适当原对象仍由逐行动作守卫判定。

## 8. 可重复验证结果

本轮使用本机 `.local/r11-design-validator/vendor` 中 jsonschema 4.26.0，不安装业务依赖、不启动服务。以 Draft202012Validator.check_schema 检查 schema 后，启用 FormatChecker 对每条命令逐项比较实际有效性与 expected.valid。

结果：**136 条，31 正例、105 反例，25/25 operation 均有正例，预期差异 0**。正例含原稿 20 段请求的完整信封、unknown事实、开放基础价、有蒙版的局部编辑、text/rect 图层、七类约束和嵌套排除表达式。每个 operation 都有额外 payload 字段及客户端 actorId 反例，另覆盖枚举/下限/范围/引用类别/事实核型/价格与时效判别/蒙版矩阵/图层路径/重复选项/伪造执行或审批状态。

复验核心逻辑如下；`schema` 与 `cases` 分别读本目录两个 JSON。`PYTHONPATH` 指向上述 vendor 时即可复用现有本机验证环境：

```python
from jsonschema import Draft202012Validator, FormatChecker

Draft202012Validator.check_schema(schema)
validator = Draft202012Validator(schema, format_checker=FormatChecker())
for case in cases["cases"]:
    assert validator.is_valid(case["command"]) == case["expected"]["valid"], case["id"]
```

这些数字只表示设计合同与样例覆盖，不表示生产代码、真实费用、真实资料、权限、视觉质量或25个已开放按钮。真实证据真实性不能靠把字符串写成“known”来完成。

## 9. 后续开发前仍须补齐的合同

1. 逐 operation 的成功/失败响应 schema、错误 detail、changedRefs/impact/nextActions，以及与既有公共回执的注册关系。
2. permission、scope、CAS 闭包、实际文件读取、事实确认和引用可读性等语义守卫的表驱动用例；结构用例不能冒充此类验收。
3. 模板发布/安装、Claim新增修改/条件时效、逐项解决并接受三方合并、引用与事实失效后的修复命令。私有模板保存不等于作者发布市场。
4. 新 kind 与命名空间在实际实体注册中的映射、命令适配到 core13 及旧 profile 的转换合同；不把 commerce.layout.patch 当 core layout.patch 可直接执行。
5. 精确层类型/能力的 profile 发现、依赖图及 override 生命周期、受控排除表达式的复杂度上限、币种与地区注册表。
6. prepare/confirm/dispatch 的固定清单、核价、停止/unknown恢复、共享返工闭包、候选及采用/交付的状态与账本原子性合同。

本轮仅交付三个独立设计文件，未改原 core13、业务代码或集中需求记录，未提交、推送或操作共享服务。
